/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package release

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/dirlock"
)

// maxBackupName limits each backup path component to 255 bytes on Unix
// or 255 UTF-16 code units on Windows.
const maxBackupName = 255

// openArchiveOutput isolates archive destination writes for deterministic storage-failure tests.
var openArchiveOutput = func(path string, flag int, mode os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(path, flag, mode)
}

// chmodInstalledBinary isolates executable permission changes for installation-failure tests.
var chmodInstalledBinary = os.Chmod

// InstallOptions controls replacement of the current ctyun executable.
type InstallOptions struct {
	CurrentExecutable string
	// ExpectedExecutable records the image observed before fetching a release.
	// Local callers can leave it unset to take the snapshot before extraction.
	ExpectedExecutable os.FileInfo
	ArchivePath        string
	BinaryName         string
	TempDir            string
	// Rename overrides os.Rename for installation tests.
	Rename func(oldPath, newPath string) error
}

// ExtractBinary extracts binaryName from archivePath into destDir while
// rejecting unsafe archive entries.
func ExtractBinary(archivePath, destDir, binaryName string) (binaryPath string, err error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer func() {
		err = closeWithError(err, file.Close)
	}()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return "", err
	}
	defer func() {
		err = closeWithError(err, gzipReader.Close)
	}()

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		target := filepath.Join(destDir, filepath.Clean(header.Name))
		if !strings.HasPrefix(target, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return "", diagnostic.New("error.archive_path_escapes_destination", header.Name)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return "", err
			}
			if err := func() (err error) {
				out, err := openArchiveOutput(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
				if err != nil {
					return err
				}
				defer func() {
					err = closeWithError(err, out.Close)
				}()

				_, err = io.Copy(out, tarReader)
				return err
			}(); err != nil {
				return "", err
			}
			if filepath.Base(target) == binaryName {
				binaryPath = target
			}
		default:
			return "", diagnostic.New("error.unsupported_archive_entry", header.Name)
		}
	}
	if binaryPath == "" {
		return "", diagnostic.New("error.archive_missing_binary", binaryName)
	}
	// The tar end marker can precede the gzip checksum. Close alone does not verify it.
	if _, err := io.Copy(io.Discard, gzipReader); err != nil {
		return "", err
	}
	return binaryPath, nil
}

// ExecutableSnapshot records a regular executable's identity and metadata
// without keeping the file open during a network request.
func ExecutableSnapshot(path string) (os.FileInfo, error) {
	info, err := statExecutable(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, diagnostic.New("error.upgrade_executable_changed")
	}
	return info, nil
}

// InstallArtifact extracts the archive and replaces the original executable
// only if it is still current. Failed publication attempts restore the backup
// and report any restoration error.
func InstallArtifact(opts InstallOptions) error {
	if opts.CurrentExecutable == "" {
		return diagnostic.New("error.current_executable_required")
	}
	if opts.ArchivePath == "" {
		return diagnostic.New("error.archive_path_required")
	}
	if opts.BinaryName == "" {
		opts.BinaryName = filepath.Base(opts.CurrentExecutable)
	}
	expected := opts.ExpectedExecutable
	if expected == nil {
		var err error
		expected, err = ExecutableSnapshot(opts.CurrentExecutable)
		if err != nil {
			return err
		}
	}

	tempParent := opts.TempDir
	if tempParent == "" {
		tempParent = filepath.Dir(opts.CurrentExecutable)
	}
	extractDir, err := os.MkdirTemp(tempParent, ".ctyun-upgrade-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = os.RemoveAll(extractDir)
	}()

	newBinary, err := ExtractBinary(opts.ArchivePath, extractDir, opts.BinaryName)
	if err != nil {
		return err
	}
	if err := chmodInstalledBinary(newBinary, 0o755); err != nil {
		return err
	}

	renamePath := opts.Rename
	if renamePath == nil {
		renamePath = os.Rename
	}
	return dirlock.With(filepath.Dir(opts.CurrentExecutable), true, func() error {
		current, err := ExecutableSnapshot(opts.CurrentExecutable)
		if err != nil {
			return err
		}
		if !os.SameFile(expected, current) || expected.Size() != current.Size() || !expected.ModTime().Equal(current.ModTime()) {
			return diagnostic.New("error.upgrade_executable_changed")
		}
		return publishExecutable(opts.CurrentExecutable, newBinary, renamePath)
	})
}

// replaceWithBackup moves the current image aside and restores it if publication fails.
func replaceWithBackup(current, staged, backup string, renamePath func(string, string) error) error {
	if err := renamePath(current, backup); err != nil {
		return err
	}
	if err := renamePath(staged, current); err != nil {
		return errors.Join(err, renamePath(backup, current))
	}
	return nil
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
