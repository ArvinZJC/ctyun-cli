/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestReplacementWithLongName checks that private staging and backup names
// still fit when the installed name fills a 255-byte directory entry.
func TestReplacementWithLongName(t *testing.T) {
	name := strings.Repeat("p", 255)
	source := writeBundle(t, name, testCompatibleCoreConstraint())
	root := t.TempDir()
	if _, err := InstallNewVerifiedLocalBundle(source, root, testCoreVersion()); err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceInstalledBundle(source, root, testCoreVersion(), "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBundle(filepath.Join(root, name), testCoreVersion()); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("unexpected plugin inventory after replacement: %v, %v", entries, err)
	}
}

// TestBundleCleanupMovedDirectory checks that the last removal cannot delete
// a different empty directory that now occupies the discarded bundle's path.
func TestBundleCleanupMovedDirectory(t *testing.T) {
	parent := t.TempDir()
	dir, moved := filepath.Join(parent, "old"), filepath.Join(parent, "moved")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := root.Stat(".")
	if err := errors.Join(err, root.Close()); err != nil {
		t.Fatal(err)
	}
	if !sameBundleDirectory(dir, opened) {
		t.Fatal("original directory did not match")
	}
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := removeClearedDirectory(dir, opened); !errors.Is(err, os.ErrExist) {
		t.Errorf("expected a conflict with the replacement: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("replacement missing: %v", err)
	}
}

// TestBundleCleanupDescriptorLimit exercises recursive cleanup after part of
// an old bundle has already gone and the OS refuses another directory handle.
func TestBundleCleanupDescriptorLimit(t *testing.T) {
	root := t.TempDir()
	source := writeBundle(t, "demo", testCompatibleCoreConstraint())
	installed, err := InstallNewVerifiedLocalBundle(source, root, testCoreVersion())
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(installed, "fixtures", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(nested, "old.json"), "{}")
	original := removeTree
	t.Cleanup(func() { removeTree = original })
	var retired string
	removeTree = func(path string) error {
		retired = path
		if err := os.Remove(filepath.Join(path, "plugin.json")); err != nil {
			t.Fatal(err)
		}
		return &os.PathError{Op: "open", Path: path, Err: syscall.EMFILE}
	}
	if _, err := ReplaceInstalledBundle(source, root, testCoreVersion(), "0.1.0"); err != nil {
		t.Fatalf("replacement failed after publication: %v", err)
	}
	if retired == "" || filepath.Dir(retired) != root || retired == installed {
		t.Fatalf("expected a private backup, got %q", retired)
	}
	if _, err := os.Lstat(retired); !os.IsNotExist(err) {
		t.Fatalf("discarded files remain after retry: %v", err)
	}
	if _, err := LoadBundle(installed, testCoreVersion()); err != nil {
		t.Fatalf("replacement was damaged: %v", err)
	}
}

// TestBundleCleanupErrors preserves failures when the retry cannot finish.
func TestBundleCleanupErrors(t *testing.T) {
	original := removeTree
	t.Cleanup(func() { removeTree = original })
	removeTree = func(string) error { return syscall.ENFILE }
	missing := filepath.Join(t.TempDir(), "missing")
	if err := RemoveBundleTree(missing); !errors.Is(err, syscall.ENFILE) {
		t.Fatalf("missing directory lost the original error: %v", err)
	}
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "file"), "data")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if err := clearBundleTree(root); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("walking a closed root: %v", err)
	}
	originalRemove := removeBundleEntry
	t.Cleanup(func() { removeBundleEntry = originalRemove })
	removeBundleEntry = func(*os.Root, string) error { return os.ErrPermission }
	if err := RemoveBundleTree(dir); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("entry removal error: %v", err)
	}
}

// TestBundleCleanupLinks keeps cleanup inside the discarded directory, even
// when the top-level name or a child points at another installation.
func TestBundleCleanupLinks(t *testing.T) {
	other := t.TempDir()
	marker := filepath.Join(other, "keep")
	mustWrite(t, marker, "data")
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(other, link); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	original := removeTree
	t.Cleanup(func() { removeTree = original })
	removeTree = func(string) error { return syscall.EMFILE }
	if err := RemoveBundleTree(link); !errors.Is(err, syscall.EMFILE) {
		t.Fatalf("unexpected link retry result: %v", err)
	}
	if err := RemoveBundleTree(dir); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "data" {
		t.Fatalf("cleanup changed the linked directory: %q, %v", data, err)
	}
}

// TestStageBundleSource checks both registry sources after the original files
// have changed or the downloaded archive has been released.
func TestStageBundleSource(t *testing.T) {
	source := writeBundle(t, "demo", testCompatibleCoreConstraint())
	archive := filepath.Join(t.TempDir(), "download.tar.gz")
	writeTarGzWithPrefix(t, archive, source, "wrapped.tgz")
	for _, input := range []string{source, archive} {
		stage := t.TempDir()
		bundle, err := StageBundleSource(input, stage)
		if err != nil {
			t.Fatal(err)
		}
		if input == source {
			mustWrite(t, filepath.Join(source, "plugin.json"), "changed")
		} else if err := os.Remove(archive); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadBundle(bundle, testCoreVersion())
		if err != nil {
			t.Fatalf("loading staged bundle: %v", err)
		}
		if loaded.Manifest.Name != "demo" {
			t.Fatalf("staged bundle name = %q, want demo", loaded.Manifest.Name)
		}
		if err := RemoveBundleTree(stage); err != nil {
			t.Fatal(err)
		}
	}
}

// TestArchiveSuffixDirectory checks that a valid plugin name cannot make the
// installer try to unpack an already extracted directory a second time.
func TestArchiveSuffixDirectory(t *testing.T) {
	for _, name := range []string{"demo.tgz", "demo.tar.gz"} {
		t.Run(name, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), name)
			if err := copyDir(writeBundle(t, name, testCompatibleCoreConstraint()), source); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadBundle(source, testCoreVersion()); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			installed, err := InstallNewVerifiedLocalBundle(source, root, testCoreVersion())
			if err != nil || installed != filepath.Join(root, name) {
				t.Fatalf("installing %q: got %q, %v", name, installed, err)
			}
		})
	}
}

// TestInvalidBundlePaths treats an invalid path as a lookup error, never as an
// absent manifest or permission to move the source.
func TestInvalidBundlePaths(t *testing.T) {
	source := t.TempDir()
	bad := filepath.Join(t.TempDir(), "invalid\x00name")
	_, err := findExtractedBundleRoot(bad)
	if cause, ok := errors.AsType[*os.PathError](err); !ok || cause.Path != filepath.Join(bad, "plugin.json") || os.IsNotExist(err) {
		t.Fatalf("manifest lookup: %v", err)
	}
	err = replaceDir(source, bad)
	if cause, ok := errors.AsType[*os.PathError](err); !ok || cause.Path != bad || os.IsNotExist(err) {
		t.Fatalf("destination lookup: %v", err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("source moved: %v", err)
	}
}

// TestNewInstallRejectsUnrelatedWinner keeps a different manifest from satisfying a pending installation.
func TestNewInstallRejectsUnrelatedWinner(t *testing.T) {
	root := t.TempDir()
	requested := writeBundle(t, "requested", testCompatibleCoreConstraint())
	other := writeBundle(t, "other", testCompatibleCoreConstraint())
	target := filepath.Join(root, "requested")
	if err := os.Rename(other, target); err != nil {
		t.Fatal(err)
	}
	_, err := InstallNewVerifiedLocalBundle(requested, root, testCoreVersion())
	if err == nil || errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("unrelated bundle was accepted as the installed target: %v", err)
	}
	manifest, err := LoadManifest(target)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "other" {
		t.Fatalf("existing bundle was changed: %q", manifest.Name)
	}
}

// archiveCloseFailure closes the real destination while reporting a storage error.
type archiveCloseFailure struct {
	io.WriteCloser
	err error
}

// Close releases its destination before returning the injected failure.
func (f archiveCloseFailure) Close() error { _ = f.WriteCloser.Close(); return f.err }

// TestInstallRejectsMissingGzipTrailer covers a complete tar stream with a truncated gzip footer.
func TestInstallRejectsMissingGzipTrailer(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "bundle.tar.gz")
	writeTarGz(t, archive, writeBundle(t, "demo", testCompatibleCoreConstraint()))
	info, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(archive, info.Size()-8); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if _, err := InstallNewVerifiedLocalBundle(archive, root, testCoreVersion()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("expected a truncated gzip stream, got %v", err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("plugin store after failed installation = %v, %v", entries, err)
	}
}

// TestArchiveCloseFailure rejects an archive whose extracted file did not close cleanly.
func TestArchiveCloseFailure(t *testing.T) {
	original := openArchiveOutput
	t.Cleanup(func() { openArchiveOutput = original })
	failure := errors.New("close failure")
	openArchiveOutput = func(path string, flag int, mode os.FileMode) (io.WriteCloser, error) {
		f, err := os.OpenFile(path, flag, mode)
		if err != nil {
			return nil, err
		}
		return archiveCloseFailure{f, failure}, nil
	}
	archive := filepath.Join(t.TempDir(), "plugin.tar.gz")
	writeCustomTarGz(t, archive, []tarEntry{{name: "plugin.json", body: minimalManifest("ecs")}})
	root := t.TempDir()
	if _, err := InstallLocalBundle(archive, root); !errors.Is(err, failure) {
		t.Fatalf("install error=%v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed extraction installed files: %v, %v", entries, err)
	}
}

// TestCopyBundleReplacementFailureCleansStaging preserves a broken destination link on failure.
func TestCopyBundleReplacementFailureCleansStaging(t *testing.T) {
	source := writeBundle(t, "ecs", testCompatibleCoreConstraint())
	root := t.TempDir()
	dest := filepath.Join(root, "ecs")
	if err := os.Symlink(filepath.Join(root, "missing"), dest); err != nil {
		t.Fatal(err)
	}
	if _, err := copyBundleIntoPlace(source, root, "ecs", replaceDir); err == nil {
		t.Fatal("replacement succeeded over broken link")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "ecs" {
		t.Fatalf("staging remains: %v, %v", entries, err)
	}
	if target, err := os.Readlink(dest); err != nil || target != filepath.Join(root, "missing") {
		t.Fatalf("destination changed: %q, %v", target, err)
	}
}

// TestConcurrentNewBundleInstall publishes one complete bundle and leaves the winner in place.
func TestConcurrentNewBundleInstall(t *testing.T) {
	source, root := writeBundle(t, "demo", testCompatibleCoreConstraint()), t.TempDir()
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := InstallNewVerifiedLocalBundle(source, root, testCoreVersion())
			results <- err
		}()
	}
	installed, skipped := 0, 0
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			installed++
		case errors.Is(err, ErrAlreadyInstalled):
			skipped++
		default:
			t.Errorf("install error: %v", err)
		}
	}
	if installed != 1 || skipped != 1 {
		t.Fatalf("installed=%d skipped=%d", installed, skipped)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "demo" {
		t.Fatalf("unexpected remaining entries: %v, %v", entries, err)
	}
}

// TestReplaceDirReportsRollbackFailure verifies both filesystem errors are visible when restoration fails.
func TestReplaceDirReportsRollbackFailure(t *testing.T) {
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "installed")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	original := renameBundlePath
	t.Cleanup(func() { renameBundlePath = original })
	replaceErr, restoreErr := errors.New("replacement failed"), errors.New("rollback failed")
	renameBundlePath = func(from, to string) error {
		if from == dest {
			if ValidName(filepath.Base(to)) {
				t.Errorf("backup %q can be mistaken for an installed plugin", filepath.Base(to))
			}
			return os.Rename(from, to)
		}
		if from == src {
			return replaceErr
		}
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: restoreErr}
	}
	err := replaceDir(src, dest)
	if !errors.Is(err, replaceErr) || !errors.Is(err, restoreErr) {
		t.Fatalf("missing replacement or rollback cause: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil || len(entries) != 1 || IsBundleDir(entries[0]) {
		t.Fatalf("expected one recoverable backup outside plugin discovery, got %v, %v", entries, err)
	}
}

// TestReplacementChecksInstalledManifest rejects missing or changed targets under the store lock.
func TestReplacementChecksInstalledManifest(t *testing.T) {
	source, root := writeBundle(t, "demo", testCompatibleCoreConstraint()), t.TempDir()
	replace := func(expected string) error {
		_, err := ReplaceInstalledBundle(source, root, testCoreVersion(), expected)
		return err
	}
	if err := replace("0.1.0"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing installation: %v", err)
	}
	if _, err := InstallNewVerifiedLocalBundle(source, root, testCoreVersion()); err != nil {
		t.Fatal(err)
	}
	if err := replace("0.0.1"); err == nil {
		t.Fatal("replaced an installation whose version had changed")
	}
	if err := replace("0.1.0"); err != nil {
		t.Fatalf("matching install: %v", err)
	}
	if err := WithStoreLock(filepath.Join(root, "demo", "plugin.json", "invalid"), false, func() error { return nil }); err == nil {
		t.Fatal("accepted non-directory parent")
	}
	if err := WithStoreLock(filepath.Join(root, "absent"), false, func() error { return os.ErrNotExist }); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty inventory: %v", err)
	}
}

// TestStoreRejectsFileRoot prevents a regular file from appearing to be an empty plugin store.
func TestStoreRejectsFileRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	if err := os.WriteFile(root, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, exclusive := range []bool{false, true} {
		err := WithStoreLock(root, exclusive, func() error {
			t.Error("ran a store operation against a file")
			return nil
		})
		if cause, ok := errors.AsType[*os.PathError](err); !ok || cause.Path != root || cause.Err.Error() != "error.plugin_root_not_directory" {
			t.Errorf("exclusive=%t: %v", exclusive, err)
		}
	}
}

// TestMissingStoreAncestors simulates Windows reporting a missing path below a file.
func TestMissingStoreAncestors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing", "plugins")
	if _, err := StatStore(missing, os.Stat); !os.IsNotExist(err) {
		t.Fatalf("missing parent: %v", err)
	}
	root := filepath.Join(file, "nested", "plugins")
	for _, cause := range []error{nil, os.ErrPermission} {
		_, err := StatStore(root, func(path string) (os.FileInfo, error) {
			if path != file {
				return nil, os.ErrNotExist
			}
			if cause != nil {
				return nil, cause
			}
			return os.Stat(path)
		})
		if cause != nil {
			if !errors.Is(err, cause) {
				t.Fatalf("parent error: %v", err)
			}
		} else if pathErr, ok := errors.AsType[*os.PathError](err); !ok || pathErr.Path != root {
			t.Fatalf("invalid parent treated as a missing store: %v", err)
		}
	}
}

// TestInstallationPreservesNonDirectoryTargets checks that publishing a
// staged directory cannot displace a file or link with the plugin's name.
func TestInstallationPreservesNonDirectoryTargets(t *testing.T) {
	source := writeBundle(t, "demo", testCompatibleCoreConstraint())
	for _, install := range []struct {
		name string
		run  func(string, string, string) (string, error)
	}{{"new", InstallNewVerifiedLocalBundle}, {"replace", InstallVerifiedLocalBundle}} {
		for _, link := range []bool{false, true} {
			kind := "file"
			if link {
				kind = "link"
			}
			t.Run(install.name+"/"+kind, func(t *testing.T) {
				root := t.TempDir()
				dest := filepath.Join(root, "demo")
				if link {
					if err := os.Symlink(source, dest); err != nil {
						t.Fatal(err)
					}
				} else {
					mustWrite(t, dest, "unrelated")
				}
				_, err := install.run(source, root, testCoreVersion())
				if err == nil || errors.Is(err, ErrAlreadyInstalled) {
					t.Errorf("accepted a %s as an installation target: %v", kind, err)
				}
				if link {
					if target, err := os.Readlink(dest); err != nil || target != source {
						t.Fatalf("changed destination link: %q, %v", target, err)
					}
				} else if data, err := os.ReadFile(dest); err != nil || string(data) != "unrelated" {
					t.Fatalf("changed destination file: %q, %v", data, err)
				}
				if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
					t.Fatalf("staging remains: %v, %v", entries, err)
				}
			})
		}
	}
}
