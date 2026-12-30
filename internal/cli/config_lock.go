/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/staging"
)

// errConfigChanged asks callers to repeat a mutation against the current snapshot.
var errConfigChanged = diagnostic.New("error.config_changed")

// withLockedConfig locks the file itself so symbolic and hard links share one lock.
// Closing the handle releases the lock, including when the process exits unexpectedly.
func withLockedConfig(path string, flags int, exclusive bool, action func(*os.File) error) error {
	file, err := openConfigHandle(path, flags, 0)
	if err != nil {
		return err
	}
	// A replacement pipe may not support file locks. Report the conflict
	// before locking it or reading from it during a save or reset.
	if exclusive {
		if info, statErr := file.Stat(); statErr != nil || !info.Mode().IsRegular() {
			return errors.Join(errConfigChanged, statErr, file.Close())
		}
	}
	err = withConfigHandleLock(file, exclusive, action)
	return errors.Join(err, file.Close())
}

// createConfigFile prepares a private sibling before publishing it without replacing a concurrent creator.
func createConfigFile(path string, data []byte) error {
	target := newConfigTarget(path)
	return staging.WithFile(target, ".ctyun-config-", func(file staging.File) error {
		_, writeErr := writeConfigAt(file.File, data, 0)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
		if newConfigTarget(path) != target {
			return errConfigChanged
		}
		err := publishNewConfig(file, target)
		if errors.Is(err, os.ErrExist) {
			return errConfigChanged
		}
		return err
	})
}

// publishNewConfig gives a completed configuration or backup its final name
// without overwriting a file created while the snapshot was being written.
func publishNewConfig(file staging.File, target string) error {
	if !file.Current() {
		return errConfigChanged
	}
	err := moveNewConfig(file.Name(), target)
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EINVAL) {
		// Filesystems may reject an unsupported rename flag with EINVAL.
		err = os.Link(file.Name(), target)
	}
	return err
}

// newConfigTarget follows dangling final symlinks while preserving relative traversal through directory links.
// An existing file, working link or symlink loop is left for no-replace publication to reject.
func newConfigTarget(path string) string {
	for {
		link, err := os.Readlink(path)
		if err != nil {
			return path
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return path
		}
		if len(link) > 0 && os.IsPathSeparator(link[0]) && filepath.VolumeName(link) == "" {
			// A rooted target without a drive letter starts at the root of
			// the link's volume. On Unix the volume name is empty.
			link = filepath.VolumeName(path) + link
		} else if !filepath.IsAbs(link) {
			dir, _ := filepath.Split(path)
			link = dir + link
		}
		path = link
	}
}

// moveNewConfig is the no-replace publication boundary for a fully written sibling config.
var moveNewConfig = renameConfigNoReplace

// readLockedConfig opens the path without waiting for a FIFO writer. Connected
// pipes can still supply a configuration on systems that support locking them.
func readLockedConfig(path string) ([]byte, error) {
	var data []byte
	err := withLockedConfig(path, configCheckReadFlags, false, func(file *os.File) error {
		var readErr error
		data, readErr = readConfigSnapshot(file)
		return readErr
	})
	return data, err
}

// readConfigSnapshot distinguishes an empty file from EOF on a pipe with no
// writer. Treating the latter as empty could silently select default settings.
func readConfigSnapshot(file *os.File) ([]byte, error) {
	data, err := io.ReadAll(file)
	if err != nil || len(data) != 0 {
		return data, err
	}
	info, err := file.Stat()
	if err == nil && info.Mode()&os.ModeNamedPipe != 0 {
		return nil, diagnostic.New("error.config_pipe_empty", file.Name())
	}
	return data, err
}

// diagnosticConfigBytes prefers the command's snapshot. For early errors, only a regular file
// may supply language and redaction settings; opening a FIFO must not wait for a writer.
func diagnosticConfigBytes(snapshot []byte, path string) ([]byte, error) {
	if snapshot != nil {
		return snapshot, nil
	}
	var raw []byte
	err := withLockedConfig(path, configCheckReadFlags, false, func(file *os.File) error {
		info, err := file.Stat()
		if err == nil && info.Mode().IsRegular() {
			raw, err = io.ReadAll(file)
		}
		return err
	})
	return raw, err
}

// checkConfigSnapshot checks the name after reading the locked file so that a
// replacement during the read also counts as a conflict.
func checkConfigSnapshot(file *os.File, path string, expected []byte) (os.FileInfo, error) {
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.NewSectionReader(file, 0, math.MaxInt64))
	if err != nil {
		return nil, err
	}
	current, err := os.Stat(path)
	if err != nil || !sameConfigSnapshot(opened, current) || !bytes.Equal(data, expected) {
		return nil, errConfigChanged
	}
	return opened, nil
}

// sameConfigSnapshot detects a replacement or an observable edit without a
// further full read between publishing the backup and removing the original.
func sameConfigSnapshot(before, after os.FileInfo) bool {
	return os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}
