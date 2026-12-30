/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"

	"github.com/ArvinZJC/ctyun-cli/internal/client"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/regularfile"
)

// promotion keeps displaced entries until the accepted baseline is in place.
type promotion struct {
	backup  string
	changes []promotionChange
	checks  map[string]func([]byte, []byte) bool
}

// promotionChange records a replacement or removal. An empty backup marks
// a newly created file or directory that must be removed on rollback.
type promotionChange struct {
	path   string
	backup string
}

// PromoteDraft installs reviewed metadata and advances the baseline. A failed
// copy or baseline update restores the previously accepted plugin.
func (workspace Workspace) PromoteDraft(product, targetDir string) (err error) {
	source, err := workspace.ReadSource(product)
	if err != nil {
		return err
	}
	report, err := workspace.reviewDraft(product, source)
	if err != nil {
		return err
	}
	if !report.Ready {
		return fmt.Errorf("review is not ready for %s", product)
	}
	parent := filepath.Dir(targetDir)
	if err := checkDirectory(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	backup, err := os.MkdirTemp(parent, ".ctyun-previous-*")
	if err != nil {
		return err
	}
	p := promotion{backup: backup, checks: make(map[string]func([]byte, []byte) bool)}
	defer func() { err = p.finish(err) }()
	if err := p.ensureDir(targetDir); err != nil {
		return err
	}
	draftDir := workspace.ProductPath(product, "draft")
	for _, file := range []struct {
		name  string
		check func([]byte, []byte) bool
	}{
		{"plugin.json", sameDecodedJSON[plugin.Manifest]},
		{"apis.json", sameDecodedJSON[plugin.APIs]},
		{"commands.json", sameDecodedJSON[plugin.Commands]},
		{"tables.json", sameDecodedJSON[plugin.Tables]},
		{"waiters.json", sameDecodedJSON[plugin.Waiters]},
	} {
		path := filepath.Join(draftDir, file.name)
		p.checks[path] = file.check
		if err := p.copyJSONFileIfChanged(path, filepath.Join(targetDir, file.name)); err != nil {
			return err
		}
	}
	for _, language := range []string{"en-US", "en-GB", "zh-CN"} {
		p.checks[filepath.Join(draftDir, "i18n", language+".json")] = sameDecodedJSON[map[string]string]
	}
	for _, op := range source.Operations {
		if op.Fixture != nil {
			p.checks[filepath.Join(draftDir, fixturePath(op))] = sameDecodedJSON[client.HTTPFixture]
		}
	}
	for _, dir := range []string{"fixtures", "i18n"} {
		if err := p.syncJSONTree(filepath.Join(draftDir, dir), filepath.Join(targetDir, dir)); err != nil {
			return err
		}
	}
	return workspace.WriteCatalog(workspace.ProductPath(product, "baseline.json"), source)
}

// ensureDir visits parents before children so a linked subtree cannot
// redirect writes. Only directories created by this promotion are recorded.
func (p *promotion) ensureDir(path string) error {
	if err := os.Mkdir(path, 0o755); err != nil {
		if os.IsExist(err) {
			return checkDirectory(path)
		}
		return err
	}
	p.changes = append(p.changes, promotionChange{path: path})
	return nil
}

// save moves the original entry aside without truncating hard-linked files.
func (p *promotion) save(path string) error {
	backup := filepath.Join(p.backup, strconv.Itoa(len(p.changes)))
	if err := os.Rename(path, backup); err != nil {
		return err
	}
	p.changes = append(p.changes, promotionChange{path: path, backup: backup})
	return nil
}

// finish restores entries in reverse order on failure, preserving the backup
// directory for manual recovery if the filesystem also rejects a restore.
func (p *promotion) finish(err error) error {
	if err != nil {
		var recovery error
		for _, change := range slices.Backward(p.changes) {
			if change.backup == "" {
				recovery = errors.Join(recovery, os.Remove(change.path))
			} else {
				recovery = errors.Join(recovery, os.Rename(change.backup, change.path))
			}
		}
		if recovery != nil {
			return errors.Join(err, fmt.Errorf("restore plugin files from %q: %w", p.backup, recovery))
		}
	}
	return errors.Join(err, os.RemoveAll(p.backup))
}

// syncJSONTree retires obsolete spellings before copying the draft. Otherwise
// a case-only rename can reuse an equivalent file and then remove it as stale
// on a case-insensitive file system. Keep parents ahead of their children.
func (p *promotion) syncJSONTree(sourceDir, destinationDir string) error {
	isDir := make(map[string]bool)
	var paths []string
	if err := filepath.WalkDir(sourceDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(sourceDir, path)
		isDir[rel] = entry.IsDir()
		if rel == "." {
			if !entry.IsDir() {
				return fmt.Errorf("expected a directory at %q", path)
			}
			return p.ensureDir(destinationDir)
		}
		paths = append(paths, rel)
		return nil
	}); err != nil {
		return err
	}
	var stale []string
	if err := filepath.WalkDir(destinationDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(destinationDir, path)
		if _, present := isDir[rel]; !present {
			stale = append(stale, path)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, path := range slices.Backward(stale) {
		if err := p.save(path); err != nil {
			return err
		}
	}
	for _, rel := range paths {
		target := filepath.Join(destinationDir, rel)
		var err error
		if isDir[rel] {
			err = p.ensureDir(target)
		} else {
			err = p.copyJSONFileIfChanged(filepath.Join(sourceDir, rel), target)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// copyJSONFileIfChanged preserves equivalent response data and checks that
// structured files also decode to the values accepted during draft review.
func (p *promotion) copyJSONFileIfChanged(sourcePath, destinationPath string) error {
	source, err := readPromotionFile(sourcePath)
	if err != nil {
		return err
	}
	target, err := readPromotionFile(destinationPath)
	created := os.IsNotExist(err)
	if err != nil && !created {
		return err
	}
	if !created && bytes.Equal(source, target) {
		return nil
	}
	if !created && equivalentJSON(source, target) {
		if check := p.checks[sourcePath]; check == nil || check(source, target) {
			return nil
		}
	}
	mode, err := workspaceFileMode(destinationPath)
	if err != nil {
		return err
	}
	if !created {
		if err := p.save(destinationPath); err != nil {
			return err
		}
	}
	if err := replaceWorkspaceFile(destinationPath, source, mode); err != nil {
		return err
	}
	if created {
		p.changes = append(p.changes, promotionChange{path: destinationPath})
	}
	return nil
}

// sameDecodedJSON catches differences hidden by generic JSON comparison.
// Integer fields reject decimal spellings, and duplicate object members
// can merge into an existing map when decoded into a struct.
func sameDecodedJSON[T any](left, right []byte) bool {
	var a, b T
	return decodeJSON(left, &a) == nil && decodeJSON(right, &b) == nil && reflect.DeepEqual(a, b)
}

// readPromotionFile requires ordinary files during review and on both sides of the copy.
// Following a link here could package unrelated data as a regular fixture.
func readPromotionFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("plugin file %q: %w", path, regularfile.ErrNotRegular)
	}
	return regularfile.Read(path)
}

// equivalentJSON reports whether two JSON documents decode to the same value.
func equivalentJSON(left, right []byte) bool {
	leftValue, err := jsonvalue.Decode(left)
	if err != nil {
		return false
	}
	rightValue, err := jsonvalue.Decode(right)
	if err != nil {
		return false
	}
	return jsonvalue.Equal(leftValue, rightValue)
}
