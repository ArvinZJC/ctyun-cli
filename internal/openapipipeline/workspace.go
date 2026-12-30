/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ArvinZJC/ctyun-cli/internal/regularfile"
)

// Workspace resolves repo-local OpenAPI catalog pipeline paths.
type Workspace struct {
	Root string
}

// ProductPath returns a path under openapi-catalogs/<product>.
func (workspace Workspace) ProductPath(product string, parts ...string) string {
	base := filepath.Join(workspace.Root, "openapi-catalogs", product)
	all := append([]string{base}, parts...)
	return filepath.Join(all...)
}

// HarvestFromFile validates a normalised catalogue and stores it as
// openapi-catalogs/<product>/source.json.
func (workspace Workspace) HarvestFromFile(product, inputPath string) error {
	// An explicit input may be a stream, unlike files managed by the workspace.
	catalog, err := readProductCatalog(product, inputPath, os.ReadFile)
	if err != nil {
		return err
	}
	return workspace.WriteCatalog(workspace.ProductPath(product, "source.json"), catalog)
}

// ReadSource loads the current source evidence for the requested product.
func (workspace Workspace) ReadSource(product string) (Catalog, error) {
	if err := workspace.checkCatalogDir(product); err != nil {
		return Catalog{}, err
	}
	return readProductCatalog(product, workspace.ProductPath(product, "source.json"), regularfile.Read)
}

// ReadBaseline loads the accepted evidence for the requested product.
func (workspace Workspace) ReadBaseline(product string) (Catalog, error) {
	return readProductCatalog(product, workspace.ProductPath(product, "baseline.json"), regularfile.Read)
}

// checkCatalogDir checks the two managed directories before generating
// reports, replacing evidence or clearing an old draft.
func (workspace Workspace) checkCatalogDir(product string) error {
	if err := checkDirectory(filepath.Join(workspace.Root, "openapi-catalogs")); err != nil {
		return err
	}
	return checkDirectory(workspace.ProductPath(product))
}

// checkDirectory allows a directory to be created but never follows a link.
func checkDirectory(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil && !info.IsDir() {
		return fmt.Errorf("expected a directory at %q", path)
	}
	return err
}

// WriteCatalog writes the validated catalogue as stable, indented JSON.
func (workspace Workspace) WriteCatalog(path string, catalog Catalog) error {
	if err := catalog.Validate(); err != nil {
		return err
	}
	if err := workspace.checkCatalogDir(catalog.Product.PluginName); err != nil {
		return err
	}
	return writeJSON(path, catalog)
}

// readProductCatalog validates the evidence and checks that it belongs to
// the product whose draft, plugin and baseline it can replace.
func readProductCatalog(product, path string, read func(string) ([]byte, error)) (Catalog, error) {
	var catalog Catalog
	data, err := read(path)
	if err != nil {
		return Catalog{}, err
	}
	if err := decodeJSON(data, &catalog); err != nil {
		return Catalog{}, fmt.Errorf("decode %s: %w", path, err)
	}
	if err := catalog.Validate(); err != nil {
		return Catalog{}, err
	}
	if catalog.Product.PluginName != product {
		return Catalog{}, fmt.Errorf("input product %s does not match requested product %s", catalog.Product.PluginName, product)
	}
	return catalog, nil
}

// writeJSON writes value as stable, indented JSON.
func writeJSON(path string, value any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return writeWorkspaceFile(path, buffer.Bytes())
}

// writeWorkspaceFile creates the parent directories for generated files and
// checks whether an existing catalogue or report may be replaced.
func writeWorkspaceFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode, err := workspaceFileMode(path)
	if err != nil {
		return err
	}
	return replaceWorkspaceFile(path, data, mode)
}

// workspaceFileMode preserves private modes and checks write access without
// truncation. Directory write permission alone could bypass a read-only file.
func workspaceFileMode(path string) (os.FileMode, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return 0o644, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("cannot replace non-regular catalogue file %q", path)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0, err
	}
	return info.Mode().Perm(), file.Close()
}

// replaceWorkspaceFile publishes a complete sibling file so that writing a
// catalogue never truncates the accepted data or any of its other hard links.
func replaceWorkspaceFile(path string, data []byte, mode os.FileMode) error {
	name := filepath.Join(filepath.Dir(path), ".ctyun-"+rand.Text())
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err = errors.Join(err, closeErr); err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(name))
	}
	return nil
}

// compactRawMessage removes insignificant JSON whitespace from raw fixtures.
func compactRawMessage(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err != nil {
		return raw
	}
	return buffer.Bytes()
}
