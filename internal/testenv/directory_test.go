/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDirectoryRestrictions verifies that files in a protected directory cannot
// be changed through creation, and that listing and creation work after restoration.
func TestDirectoryRestrictions(t *testing.T) {
	dir := t.TempDir()
	if _, err := RestrictDirectory(filepath.Join(dir, "missing"), 0o500); err == nil {
		t.Fatal("restricted a missing directory")
	}
	for _, mode := range []os.FileMode{0o500, 0o300} {
		restore, err := RestrictDirectory(dir, mode)
		if err != nil {
			t.Fatal(err)
		}
		_, readErr := os.ReadDir(dir)
		path := filepath.Join(dir, "child")
		writeErr := os.Mkdir(path, 0700)
		if err := restore(); err != nil {
			t.Fatal(err)
		}
		if mode == 0o500 && (readErr != nil || !os.IsPermission(writeErr)) || mode == 0o300 && (!os.IsPermission(readErr) || writeErr != nil) {
			t.Fatalf("mode %o: listing %v, creation %v", mode, readErr, writeErr)
		}
		if writeErr == nil {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.ReadDir(dir); err != nil {
			t.Fatalf("restored listing: %v", err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatalf("restored creation: %v", err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
