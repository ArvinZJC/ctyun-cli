/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package main

import (
	"archive/tar"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// TestWindowsInstallerLiteralPaths checks UTF-8 archive URLs, literal PowerShell
// paths, retry after a locked installation and preservation of unrelated files.
func TestWindowsInstallerLiteralPaths(t *testing.T) {
	root := t.TempDir()
	temp := filepath.Join(root, "temporary [1]")
	install := filepath.Join(root, "install [1]")
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "source.exe")
	if err := os.WriteFile(fixture, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "core.tar.gz")
	if err := writeTarGzArchive(archive, func(w *tar.Writer) error {
		return addFileToArchive(w, fixture, "ctyun.exe", 0o755)
	}); err != nil {
		t.Fatal(err)
	}
	sum, _, err := checksumAndSize(archive)
	if err != nil {
		t.Fatal(err)
	}
	index := fmt.Sprintf(`{"releases":[{"channel":"stable","version":"1.0.0","artifacts":[{"os":"windows","arch":%q,"url":"core.tar.gz","sha256":%q}]}]}`, runtime.GOARCH, sum)
	if err := os.WriteFile(filepath.Join(root, "core-index.json"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(root)))
	defer server.Close()
	for _, name := range []string{"TEMP", "TMP", "SystemTemp"} {
		t.Setenv(name, temp)
	}
	t.Setenv("CTYUN_INSTALL_BASE_URL", server.URL)
	t.Setenv("CTYUN_INSTALL_CHANNEL", "stable")
	t.Setenv("CTYUN_INSTALL_SOURCE", "auto")
	t.Setenv("PROCESSOR_ARCHITEW6432", runtime.GOARCH)
	script, err := projectFilePath("install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, dir string) ([]byte, error) {
		t.Helper()
		t.Setenv("CTYUN_INSTALL_DIR", dir)
		cmd := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script)
		return cmd.CombinedOutput()
	}
	checkInstall := func(t *testing.T, dir string) string {
		t.Helper()
		out, err := run(t, dir)
		if err != nil {
			t.Fatalf("install.ps1: %v\n%s", err, out)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "ctyun.exe")); err != nil || string(data) != "fixture" {
			t.Fatalf("installed binary = %q, %v", data, err)
		}
		return string(out)
	}
	t.Run("unsupported channel", func(t *testing.T) {
		var requests atomic.Int32
		mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.URL.Path == "/core-index.json" {
				if _, err := fmt.Fprint(w, strings.Replace(index, "stable", "nightly", 1)); err != nil {
					t.Error(err)
				}
				return
			}
			http.ServeFile(w, r, archive)
		}))
		defer mirror.Close()
		t.Setenv("CTYUN_INSTALL_CHANNEL", "nightly")
		t.Setenv("CTYUN_INSTALL_BASE_URL", mirror.URL)
		dir := filepath.Join(root, "unsupported")
		out, err := run(t, dir)
		if err == nil || !strings.Contains(string(out), "CTYUN_INSTALL_CHANNEL") || requests.Load() != 0 {
			t.Errorf("invalid channel made %d requests and returned %v:\n%s", requests.Load(), err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "ctyun.exe")); !os.IsNotExist(err) {
			t.Errorf("unexpected installation: %v", err)
		}
	})
	checkInstall(t, install)
	t.Run("locked destination", func(t *testing.T) {
		target := filepath.Join(install, "ctyun.exe")
		if err := os.WriteFile(target, []byte("previous"), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(target)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := f.Close(); err != nil {
				t.Errorf("release the destination lock: %v", err)
			}
		})
		if out, err := run(t, install); err == nil {
			t.Fatalf("replaced a locked file:\n%s", out)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "previous" {
			t.Fatalf("lost previous executable: %q, %v", data, err)
		}
		if entries, err := os.ReadDir(install); err != nil || len(entries) != 1 {
			t.Fatalf("files after failed installation = %v, %v", entries, err)
		}
	})
	checkInstall(t, install)
	t.Run("path separator", func(t *testing.T) {
		dir := filepath.Join(root, "local;bin")
		if out := checkInstall(t, dir); strings.Contains(out, "$env:PATH =") || !strings.Contains(out, "ctyun.exe' --version") {
			t.Fatalf("expected full path instead of a split PATH entry:\n%s", out)
		}
	})
	for _, kind := range []string{"hard link", "symbolic link", "dangling link"} {
		t.Run(kind, func(t *testing.T) {
			dir := filepath.Join(root, kind)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(dir, "other.exe")
			if kind != "dangling link" {
				if err := os.WriteFile(other, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			target := filepath.Join(dir, "ctyun.exe")
			if kind == "hard link" {
				if err := os.Link(other, target); err != nil {
					t.Fatal(err)
				}
				checkInstall(t, dir)
			} else {
				if err := os.Symlink(other, target); err != nil {
					t.Skipf("cannot create a symbolic link: %v", err)
				}
				if out, err := run(t, dir); err == nil || !strings.Contains(string(out), "install target is a symbolic link") {
					t.Errorf("expected a link diagnostic: %v\n%s", err, out)
				}
				if dest, err := os.Readlink(target); err != nil || dest != other {
					t.Errorf("link destination = %q, %v", dest, err)
				}
			}
			if kind == "dangling link" {
				if _, err := os.Stat(other); !os.IsNotExist(err) {
					t.Errorf("dangling link destination changed: %v", err)
				}
				return
			}
			if data, err := os.ReadFile(other); err != nil || string(data) != "original" {
				t.Fatalf("unrelated file changed: %q, %v", data, err)
			}
		})
	}
	t.Run("UTF-8 index", func(t *testing.T) {
		// The index has no byte order mark. Its archive name must survive a
		// Windows default code page that differs from UTF-8.
		const name = "版本-Δ.tar.gz"
		if err := os.Rename(archive, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
		utf8Index := strings.Replace(index, "core.tar.gz", name, 1)
		if err := os.WriteFile(filepath.Join(root, "core-index.json"), []byte(utf8Index), 0o600); err != nil {
			t.Fatal(err)
		}
		checkInstall(t, install)
	})
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatalf("temporary files after installation = %v, %v", entries, err)
	}
}
