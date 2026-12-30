/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/doctor"
	"github.com/ArvinZJC/ctyun-cli/internal/localdoctor"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestPluginLintThroughDirectoryLink keeps lint on the requested bundle even
// when a different, valid bundle exists at the lexically simplified path.
func TestPluginLintThroughDirectoryLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves parent segments before following directory links")
	}
	dir := t.TempDir()
	child := filepath.Join(dir, "real", "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink(child, link); err != nil {
		t.Fatal(err)
	}
	writeVersionedBundle(t, filepath.Join(dir, "bundle"), "unrelated", "0.1.0")
	lint := func() error {
		return Run(Config{Args: []string{"plugin", "lint", link + "/../bundle"}, Stdout: io.Discard})
	}
	if err := lint(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing bundle: %v", err)
	}
	target := filepath.Join(dir, "real", "bundle")
	writeVersionedBundle(t, target, "sample", "0.1.0")
	if err := lint(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(target, "commands.json"), "{")
	if err := lint(); err == nil {
		t.Error("lint passed for a malformed bundle")
	}
}

// TestPluginInventoryRejectsMismatchedDirectory checks the installed layout separately from standalone bundle validity.
func TestPluginInventoryRejectsMismatchedDirectory(t *testing.T) {
	t.Cleanup(patchVersion(testCoreVersion()))
	root := t.TempDir()
	dir := filepath.Join(root, "renamed")
	writeVersionedBundle(t, dir, "sample", "0.1.0")
	if _, err := plugin.LoadBundle(dir, testCoreVersion()); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"plugin", "list"}, {"sample", "--help"}} {
		err := Run(Config{Args: args, Config: []byte("{}"), PluginRoot: root, Stdout: io.Discard, Stderr: io.Discard})
		if finding, ok := errors.AsType[diagnostic.Error](err); !ok || finding.Key != "error.registry_bundle_mismatch" {
			t.Errorf("%v returned %v for a mismatched installed directory", args, err)
		}
	}
	report := localdoctor.Run(localdoctor.Input{PluginRoot: root, CoreVersion: testCoreVersion(), UseInjectedConfig: true}, localdoctor.DefaultDependencies())
	for _, finding := range report.Findings {
		if finding.Key == localdoctor.CheckPlugin && finding.Target == "renamed" {
			if finding.Status != doctor.StatusFailed || finding.Category != localdoctor.FailurePlugin {
				t.Fatalf("installed identity finding: %+v", finding)
			}
			return
		}
	}
	t.Fatal("renamed bundle absent from local diagnostics")
}

// TestBundledDiscoveryRejectsMisplacedPlugin prevents advertising a plugin
// that cannot be installed by its advertised name.
func TestBundledDiscoveryRejectsMisplacedPlugin(t *testing.T) {
	bundledRoot, pluginRoot := prepareBundledPluginRoots(t)
	writeVersionedBundle(t, filepath.Join(bundledRoot, "other"), "demo", "1.0.0")
	var stdout bytes.Buffer
	err := Run(Config{
		Args:       []string{"plugin", "list", "--available", "--bundled"},
		Stdout:     &stdout,
		PluginRoot: pluginRoot,
	})
	if finding, ok := errors.AsType[diagnostic.Error](err); !ok || finding.Key != "error.registry_bundle_mismatch" || stdout.Len() != 0 {
		t.Fatalf("misplaced plugin: error=%v, output=%q", err, stdout.String())
	}
}

// TestPluginRemovalChecksDirectoryIdentity keeps unrelated directories out
// of both removal modes while allowing damaged command files to be removed.
func TestPluginRemovalChecksDirectoryIdentity(t *testing.T) {
	for _, mode := range []string{"named", "all"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"notes", "invalid", "saved", "damaged", "healthy"} {
				if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
					t.Fatal(err)
				}
				mustWrite(t, filepath.Join(root, name, "marker"), name)
			}
			mustWrite(t, filepath.Join(root, "invalid", "plugin.json"), "{")
			writeVersionedBundle(t, filepath.Join(root, "saved"), "healthy", "0.1.0")
			writeVersionedBundle(t, filepath.Join(root, "damaged"), "damaged", "0.1.0")
			mustWrite(t, filepath.Join(root, "damaged", "commands.json"), "{")
			writeVersionedBundle(t, filepath.Join(root, "healthy"), "healthy", "0.1.0")
			args := []string{"--lang", "en-GB", "plugin", "remove", "--yes"}
			if mode == "all" {
				args = append(args, "--all")
			} else {
				args = append(args, "saved", "notes", "damaged", "invalid", "absent", "healthy")
			}
			var stdout, stderr bytes.Buffer
			code := Execute(Config{Args: args, PluginRoot: root, Stdout: &stdout, Stderr: &stderr})
			if code != 1 || !strings.Contains(stdout.String(), "removed 2; failed 3") {
				t.Errorf("removal status = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
			}
			for _, name := range []string{"notes", "invalid", "saved"} {
				if data, err := os.ReadFile(filepath.Join(root, name, "marker")); err != nil || string(data) != name {
					t.Errorf("unrecognised directory %q changed: %q, %v", name, data, err)
				}
				if !strings.Contains(stderr.String(), name) {
					t.Errorf("missing failure for %q in %q", name, stderr.String())
				}
			}
			for _, name := range []string{"healthy", "damaged"} {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Errorf("plugin %q still present: %v", name, err)
				}
			}
		})
	}
}

// TestPluginRemoveCountsOnlyExistingTargets preserves idempotent removal and reports actual changes.
func TestPluginRemoveCountsOnlyExistingTargets(t *testing.T) {
	root := t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "sample"), "sample", "0.1.0")
	var stdout bytes.Buffer
	err := removePlugins(&stdout, io.Discard, strings.NewReader(""), root,
		pluginRemoveOptions{Names: []string{"sample", "sample", "absent"}}, globalOptions{Yes: true, Language: "en-US"})
	if err != nil || stdout.String() != "Plugin removal complete: removed 1; failed 0.\n" {
		t.Fatalf("summary %q, error %v", stdout.String(), err)
	}
}

// TestNamedPluginOperationsPreserveNonDirectories checks the same entries
// that directory discovery omits, including a link to a valid bundle.
func TestNamedPluginOperationsPreserveNonDirectories(t *testing.T) {
	for _, kind := range []string{"file", "link", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "sample")
			target := filepath.Join(t.TempDir(), "sample")
			if kind == "file" {
				mustWrite(t, path, "keep me")
			} else {
				if kind == "link" {
					writeVersionedBundle(t, target, "sample", "0.1.0")
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("cannot create symbolic link: %v", err)
				}
			}
			if bundles, err := loadInstalledBundles(root); err != nil || len(bundles) != 0 {
				t.Fatalf("unexpected inventory: %d bundles, %v", len(bundles), err)
			}
			if _, installed, err := loadInstalledPlugin(root, "sample"); installed || err == nil {
				t.Errorf("named lookup returned installed=%v, error=%v", installed, err)
			}
			writeVersionedBundle(t, filepath.Join(root, "other"), "other", "0.1.0")
			var stdout, stderr bytes.Buffer
			err := removePlugins(&stdout, &stderr, nil, root,
				pluginRemoveOptions{Names: []string{"sample", "other"}}, globalOptions{Yes: true, Language: "en-GB"})
			if err == nil || !strings.Contains(stderr.String(), "occupied by a file or link") ||
				!strings.Contains(stdout.String(), "removed 1; failed 1") {
				t.Errorf("removal returned %v, stdout=%q, stderr=%q", err, stdout.String(), stderr.String())
			}
			if _, err := os.Lstat(filepath.Join(root, "other")); !os.IsNotExist(err) {
				t.Errorf("the independent plugin was not removed: %v", err)
			}
			if kind == "file" {
				if data, err := os.ReadFile(path); err != nil || string(data) != "keep me" {
					t.Errorf("file changed: %q, %v", data, err)
				}
			} else if got, err := os.Readlink(path); err != nil || got != target {
				t.Errorf("link changed: %q, %v", got, err)
			}
		})
	}
}
