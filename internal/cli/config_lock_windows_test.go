/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// TestWindowsRootedConfigLink checks the first save through a link whose
// target starts at the root of the same volume but omits the drive letter.
func TestWindowsRootedConfigLink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "settings.json")
	target := filepath.Join(dir, "target")
	rooted := target[len(filepath.VolumeName(target)):]
	if err := os.Symlink(rooted, link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir+rooted), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := createConfigFile(link, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, target} {
		if data, err := os.ReadFile(path); err != nil || string(data) != "{}" {
			t.Errorf("first save through %q: %q, %v", path, data, err)
		}
	}
	if _, err := os.Lstat(dir + rooted); !os.IsNotExist(err) {
		t.Errorf("published a configuration under the link directory: %v", err)
	}
}

// TestWindowsConfigPublication rejects device handles and invalid paths
// without moving the completed file or invoking a configuration update.
func TestWindowsConfigPublication(t *testing.T) {
	err := withLockedConfig(os.DevNull, configCheckReadFlags, true, func(*os.File) error { t.Fatal("accepted the null device"); return nil })
	if cause, ok := errors.AsType[diagnostic.Error](err); !ok || cause.Key != "error.config_changed" {
		t.Fatalf("unexpected device error: %v", err)
	}
	source := filepath.Join(t.TempDir(), "complete")
	mustWrite(t, source, "unchanged")
	if err := renameConfigNoReplace(source+"\x00", source); err == nil {
		t.Fatal("accepted a malformed source")
	}
	if err := renameConfigNoReplace(source, source+"\x00"); err == nil {
		t.Fatal("accepted a malformed destination")
	}
	if data, err := os.ReadFile(source); err != nil || string(data) != "unchanged" {
		t.Fatalf("source changed: %q, %v", data, err)
	}
}
