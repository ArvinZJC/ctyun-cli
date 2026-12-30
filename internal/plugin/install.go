/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// openArchiveOutput isolates archive destination writes for deterministic storage-failure tests.
var openArchiveOutput = func(path string, flag int, mode os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(path, flag, mode)
}

// workDirPrefix limits the plugin name in private directories to leave room
// for the staging or backup suffix even when the installed name barely fits.
const workDirPrefix = ".%.64s-"

// installWorkDirName matches the private staging and rollback directories created next to installed bundles.
var installWorkDirName = regexp.MustCompile(`^\..+-(tmp|old)-[0-9]+$`)

// IsBundleDir reports whether a directory entry can be inspected as a plugin, skipping installation work in progress.
func IsBundleDir(entry os.DirEntry) bool {
	return entry.IsDir() && !installWorkDirName.MatchString(entry.Name())
}

// InstallLocalBundle installs a local plugin directory or archive after basic
// manifest name validation.
func InstallLocalBundle(srcDir, destRoot string) (string, error) {
	bundleRoot, cleanup, err := prepareLocalBundleSource(srcDir)
	if err != nil {
		return "", err
	}
	defer cleanup()

	manifest := Manifest{}
	if err := readJSON(filepath.Join(bundleRoot, "plugin.json"), &manifest); err != nil {
		return "", err
	}
	if manifest.Name == "" {
		return "", diagnostic.New("error.plugin_manifest_missing_name")
	}
	if !ValidName(manifest.Name) {
		return "", diagnostic.New("error.plugin_name", manifest.Name)
	}

	return copyBundleIntoPlace(bundleRoot, destRoot, manifest.Name, replaceDir)
}

// InstallVerifiedLocalBundle installs or replaces a bundle after full validation against coreVersion.
func InstallVerifiedLocalBundle(srcDir, destRoot, coreVersion string) (string, error) {
	return installVerifiedBundle(srcDir, destRoot, coreVersion, replaceDir)
}

// ReplaceInstalledBundle publishes a validated replacement only if its destination
// still contains the installed version observed when the operation began.
func ReplaceInstalledBundle(source, root, coreVersion, expectedVersion string) (string, error) {
	return installVerifiedBundle(source, root, coreVersion, func(src, dest string) error {
		var current Manifest
		if err := readJSON(filepath.Join(dest, "plugin.json"), &current); err != nil {
			return err
		}
		if current.Version != expectedVersion || current.Name != filepath.Base(dest) {
			return diagnostic.New("error.plugin_changed", filepath.Base(dest))
		}
		return replaceDir(src, dest)
	})
}

// ErrAlreadyInstalled indicates another installation has already published a valid bundle at the destination.
var ErrAlreadyInstalled = errors.New("plugin already installed")

// InstallNewVerifiedLocalBundle publishes a validated bundle only if the target is still absent.
func InstallNewVerifiedLocalBundle(srcDir, destRoot, coreVersion string) (string, error) {
	return installVerifiedBundle(srcDir, destRoot, coreVersion, func(src, dest string) error {
		// Renaming a directory cannot overwrite a populated bundle. Never move the winner aside.
		err := renameBundlePath(src, dest)
		if err != nil {
			if current, loadErr := LoadBundle(dest, coreVersion); loadErr == nil {
				if err := current.Manifest.ValidateDirectoryName(filepath.Base(dest)); err != nil {
					return err
				}
				return ErrAlreadyInstalled
			}
		}
		return err
	})
}

// installVerifiedBundle normalizes and validates a bundle before applying the selected installation policy.
func installVerifiedBundle(srcDir, destRoot, coreVersion string, publish func(src, dest string) error) (string, error) {
	bundleRoot, cleanup, err := prepareLocalBundleSource(srcDir)
	if err != nil {
		return "", err
	}
	defer cleanup()

	bundle, err := LoadBundle(bundleRoot, coreVersion)
	if err != nil {
		return "", err
	}
	return copyBundleIntoPlace(bundleRoot, destRoot, bundle.Manifest.Name, publish)
}

// isBundleArchive distinguishes a compressed file from a directory whose
// plugin name happens to end in an archive suffix.
func isBundleArchive(source string) bool {
	if !strings.HasSuffix(source, ".tar.gz") && !strings.HasSuffix(source, ".tgz") {
		return false
	}
	info, err := os.Stat(source)
	return err != nil || !info.IsDir()
}

// StageBundleSource places a private copy in an empty staging directory.
// The caller must validate the returned bundle before publishing it.
func StageBundleSource(source, stage string) (string, error) {
	if !isBundleArchive(source) {
		return stage, copyDir(source, stage)
	}
	return unpackBundle(source, stage)
}

// unpackBundle accepts either a flat archive or a single enclosing directory.
func unpackBundle(source, stage string) (string, error) {
	if err := extractTarGz(source, stage); err != nil {
		return "", err
	}
	return findExtractedBundleRoot(stage)
}

// prepareLocalBundleSource returns the directory containing plugin.json for a
// plugin source path.
func prepareLocalBundleSource(srcDir string) (string, func(), error) {
	if isBundleArchive(srcDir) {
		tmpDir, err := os.MkdirTemp("", "ctyun-plugin-*")
		if err != nil {
			return "", func() {}, err
		}
		cleanup := func() {
			_ = RemoveBundleTree(tmpDir)
		}
		bundleRoot, err := unpackBundle(srcDir, tmpDir)
		if err != nil {
			cleanup()
			return "", func() {}, err
		}
		return bundleRoot, cleanup, nil
	}

	return srcDir, func() {}, nil
}

// findExtractedBundleRoot locates plugin.json after an archive has been
// unpacked.
func findExtractedBundleRoot(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "plugin.json")); err == nil {
		return root, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var candidates []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(candidate, "plugin.json")); err == nil {
			candidates = append(candidates, candidate)
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if len(candidates) > 1 {
		return "", diagnostic.New("error.archive_multiple_plugin_roots")
	}
	return "", diagnostic.New("error.archive_missing_plugin_json")
}

// copyBundleIntoPlace copies a validated bundle into its final plugin
// directory.
func copyBundleIntoPlace(srcDir, destRoot, name string, publish func(src, dest string) error) (string, error) {
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return "", err
	}
	destDir := filepath.Join(destRoot, name)
	tmpDir, err := os.MkdirTemp(destRoot, fmt.Sprintf(workDirPrefix+"tmp-*", name))
	if err != nil {
		return "", err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = RemoveBundleTree(tmpDir)
		}
	}()
	if err := copyDir(srcDir, tmpDir); err != nil {
		return "", err
	}
	// Copy into a sibling temp directory first so a failed installation does not
	// leave a partially replaced plugin.
	if err := WithStoreLock(destRoot, true, func() error {
		if _, err := BundleDirExists(destDir); err != nil {
			return err
		}
		return publish(tmpDir, destDir)
	}); err != nil {
		return "", err
	}
	cleanupTmp = false
	return destDir, nil
}

// BundleDirExists checks a named entry under the store lock. Only a missing
// entry is available for installation. Files and links are not bundle directories.
func BundleDirExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err == nil && !info.IsDir() {
		return false, diagnostic.New("error.plugin_invalid_destination", path)
	}
	return err == nil, err
}

// renameBundlePath is the filesystem boundary for bundle replacement and rollback.
var renameBundlePath = os.Rename

// DetachBundle moves an installed bundle to a private sibling under the store
// lock. The caller owns the returned directory until deletion or rollback.
func DetachBundle(path string) (string, error) {
	name := fmt.Sprintf(workDirPrefix+"old-%d", filepath.Base(path), time.Now().UnixNano())
	backup := filepath.Join(filepath.Dir(path), name)
	if err := renameBundlePath(path, backup); err != nil {
		return "", err
	}
	return backup, nil
}

// replaceDir stages the existing bundle in a backup and attempts to restore it if replacement fails.
func replaceDir(src, dest string) error {
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return renameBundlePath(src, dest)
	} else if err != nil {
		return err
	}

	backup, err := DetachBundle(dest)
	if err != nil {
		return err
	}
	if err := renameBundlePath(src, dest); err != nil {
		return errors.Join(err, renameBundlePath(backup, dest))
	}
	return RemoveBundleTree(backup)
}

// removeTree isolates a descriptor limit reached partway through recursive deletion.
var removeTree = os.RemoveAll

// RemoveBundleTree deletes a private staging or retired directory. On systems
// where recursive removal holds a descriptor for each ancestor, retry with
// one open root and close each directory before descending into the next.
func RemoveBundleTree(path string) error {
	err := removeTree(path)
	if !errors.Is(err, syscall.EMFILE) && !errors.Is(err, syscall.ENFILE) {
		return err
	}
	root, openErr := os.OpenRoot(path)
	if openErr != nil {
		return err
	}
	// A retry must never traverse a link in place of the discarded directory.
	opened, statErr := root.Stat(".")
	if statErr != nil || !sameBundleDirectory(path, opened) {
		_ = root.Close()
		return err
	}
	if err := errors.Join(clearBundleTree(root), root.Close()); err != nil {
		return err
	}
	return removeClearedDirectory(path, opened)
}

// sameBundleDirectory compares the name itself with the opened directory.
func sameBundleDirectory(path string, opened os.FileInfo) bool {
	current, err := os.Lstat(path)
	return err == nil && os.SameFile(opened, current)
}

// removeClearedDirectory checks the name again after closing the directory.
// Some systems prevent a rename only while the handle is open.
func removeClearedDirectory(path string, opened os.FileInfo) error {
	if !sameBundleDirectory(path, opened) {
		return &os.PathError{Op: "remove", Path: path, Err: os.ErrExist}
	}
	return os.Remove(path)
}

// removeBundleEntry lets tests fail a single removal after a successful walk.
var removeBundleEntry = (*os.Root).Remove

// clearBundleTree visits directories before their children, then removes the
// entries in reverse order. The root itself must stay open until the last entry.
func clearBundleTree(root *os.Root) error {
	var entries []string
	if err := fs.WalkDir(root.FS(), ".", func(name string, _ fs.DirEntry, err error) error {
		if name != "." {
			entries = append(entries, name)
		}
		return err
	}); err != nil {
		return err
	}
	for _, name := range slices.Backward(entries) {
		if err := removeBundleEntry(root, name); err != nil {
			return err
		}
	}
	return nil
}

// extractTarGz extracts a plugin archive while rejecting unsafe entry types and
// paths.
func extractTarGz(archivePath, destDir string) (err error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() {
		err = closeWithError(err, file.Close)
	}()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() {
		err = closeWithError(err, gzipReader.Close)
	}()

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			// Read past the tar end marker so gzip checks the trailer before installation.
			_, err = io.Copy(io.Discard, gzipReader)
			return err
		}
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, filepath.Clean(header.Name))
		// filepath.Join cleans the path, so check the final location instead of
		// trusting the archive entry name.
		if !strings.HasPrefix(target, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return diagnostic.New("error.archive_path_escapes_destination", header.Name)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := openArchiveOutput(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tarReader); err != nil {
				return closeWithError(err, out.Close)
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return diagnostic.New("error.unsupported_archive_entry", header.Name)
		}
	}
}

// copyDir recursively copies regular files and directories from src to dest.
func copyDir(src, dest string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if entry.Type() != 0 {
			return diagnostic.New("error.unsupported_bundle_entry", rel)
		}
		return copyFile(path, target)
	})
}

// copyFile copies one regular file to dest with plugin-bundle permissions.
func copyFile(src, dest string) (err error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		err = closeWithError(err, in.Close)
	}()

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		err = closeWithError(err, out.Close)
	}()

	_, err = io.Copy(out, in)
	return err
}

// closeWithError preserves the primary error unless closing also fails.
func closeWithError(err error, close func() error) error {
	closeErr := close()
	if closeErr == nil {
		return err
	}
	if err == nil {
		return closeErr
	}
	return errors.Join(err, closeErr)
}
