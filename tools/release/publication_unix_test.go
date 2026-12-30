//go:build unix

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestProjectLookupFromDeletedDirectory exercises a working directory that
// another process could remove on Unix. Windows locks the current directory.
func TestProjectLookupFromDeletedDirectory(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PWD", "")
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := projectFilePath("anything"); err == nil {
		t.Fatal("deleted working directory accepted")
	}
}

// TestPublicationRejectsSpecialInputs checks that reusing an output directory
// neither blocks the publisher on a pipe nor signs a link to an external archive.
func TestPublicationRejectsSpecialInputs(t *testing.T) {
	const child = "CTYUN_TEST_PUBLICATION_FILES"
	if os.Getenv(child) == "" {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPublicationRejectsSpecialInputs$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1", "TMPDIR="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("publication check: %v (%v)\n%s", err, ctx.Err(), out)
		}
		return
	}

	setUpRetentionRelease(t)
	releaseTestFile(t, "plugins/demo/plugin.json", `{"name":"demo","version":"0.1.0","channel":"stable","quality":"reviewed","requires":{"ctyun":">=0.1.0 <1.0.0"},"api":{"product":"demo","ctyun_product_id":1}}`)
	releaseTestFile(t, "plugins/demo/commands.json", `{"commands":[]}`)
	releaseTestFile(t, "plugins/demo/tables.json", `{"tables":{}}`)
	const archive = "ctyun_plugin_demo_0.1.0.tar.gz"
	for _, name := range []string{"link", "core-index.json", "core-index.sig", "index.json", "index.sig", archive} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			opts := releaseOptions{OutDir: dir, Version: "0.5.3", Channel: "stable", Platforms: []string{"linux/amd64"}}
			if err := writeRelease(opts, releaseTestKey()); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, name)
			if name == "link" {
				target = filepath.Join(dir, archive)
			}
			original := filepath.Join(t.TempDir(), "original")
			if err := os.Rename(target, original); err != nil {
				t.Fatal(err)
			}
			if name == "link" {
				if err := os.Symlink(original, target); err != nil {
					t.Fatal(err)
				}
			} else if err := unix.Mkfifo(target, 0600); err != nil {
				t.Fatal(err)
			}
			opts.Version = "0.5.4"
			if err := writeRelease(opts, releaseTestKey()); err == nil {
				t.Error("published using a non-regular input")
			}
			if info, err := os.Lstat(target); err != nil || info.Mode().IsRegular() {
				t.Errorf("replaced the special file: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "ctyun_0.5.3_linux_amd64.tar.gz")); err != nil {
				t.Errorf("lost previous archive: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "ctyun_0.5.4_linux_amd64.tar.gz")); !os.IsNotExist(err) {
				t.Errorf("unexpected replacement: %v", err)
			}
		})
	}
}
