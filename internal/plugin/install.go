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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// openArchiveOutput isolates archive destination writes for deterministic storage-failure tests.
var openArchiveOutput = func(path string, flag int, mode os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(path, flag, mode)
}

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

// prepareLocalBundleSource returns the directory containing plugin.json for a
// plugin source path.
func prepareLocalBundleSource(srcDir string) (string, func(), error) {
	if strings.HasSuffix(srcDir, ".tar.gz") || strings.HasSuffix(srcDir, ".tgz") {
		tmpDir, err := os.MkdirTemp("", "ctyun-plugin-*")
		if err != nil {
			return "", func() {}, err
		}
		cleanup := func() {
			_ = os.RemoveAll(tmpDir)
		}
		if err := extractTarGz(srcDir, tmpDir); err != nil {
			cleanup()
			return "", func() {}, err
		}
		// Archives may wrap the bundle in one top-level directory; normalize to
		// the directory that actually contains plugin.json before validation.
		bundleRoot, err := findExtractedBundleRoot(tmpDir)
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
	tmpDir, err := os.MkdirTemp(destRoot, "."+name+"-tmp-*")
	if err != nil {
		return "", err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()
	if err := copyDir(srcDir, tmpDir); err != nil {
		return "", err
	}
	// Copy into a sibling temp directory first so a failed installation does not
	// leave a partially replaced plugin.
	if err := WithStoreLock(destRoot, true, func() error { return publish(tmpDir, destDir) }); err != nil {
		return "", err
	}
	cleanupTmp = false
	return destDir, nil
}

// renameBundlePath is the filesystem boundary for bundle replacement and rollback.
var renameBundlePath = os.Rename

// replaceDir stages the existing bundle in a backup and attempts to restore it if replacement fails.
func replaceDir(src, dest string) error {
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return renameBundlePath(src, dest)
	} else if err != nil {
		return err
	}

	backup := filepath.Join(filepath.Dir(dest), "."+filepath.Base(dest)+"-old-"+fmt.Sprint(time.Now().UnixNano()))
	if err := renameBundlePath(dest, backup); err != nil {
		return err
	}
	if err := renameBundlePath(src, dest); err != nil {
		return errors.Join(err, renameBundlePath(backup, dest))
	}
	return os.RemoveAll(backup)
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
