/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package regularfile opens disk inputs without waiting for a named pipe's writer.
package regularfile

import (
	"bytes"
	"errors"
	"os"
)

// ErrNotRegular distinguishes unsupported file types from filesystem errors.
var ErrNotRegular = errors.New("not a regular file")

// openFile allows tests to exercise a descriptor failure after opening.
var openFile = os.OpenFile

// Open checks the opened descriptor, so replacing the path during a lookup
// cannot turn the subsequent read into a wait on a pipe. The caller owns
// the file on success. The reported size is an allocation hint only.
func Open(path string) (*os.File, int64, error) {
	file, err := openFile(path, readFlags, 0)
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &os.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	if err != nil {
		// Preserve the primary failure when releasing the descriptor.
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

// Read loads a regular file and closes it on success or failure.
func Read(path string) ([]byte, error) {
	file, size, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	// Bound the initial allocation and leave room for the final EOF check
	// without doubling the buffer for ordinary metadata.
	var data bytes.Buffer
	data.Grow(int(min(size, 1<<20)) + bytes.MinRead)
	_, err = data.ReadFrom(file)
	return data.Bytes(), err
}
