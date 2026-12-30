/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package regularfile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// TestRead checks that a missing path, a directory and an empty file are distinct.
func TestRead(t *testing.T) {
	dir := t.TempDir()
	if _, err := Read(dir); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("directory: %v", err)
	}
	path := filepath.Join(dir, "data")
	if _, err := Read(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing input: %v", err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := Read(path); err != nil || len(data) != 0 {
		t.Fatalf("empty input: %q, %v", data, err)
	}
}

// TestOpenFlags checks the actual platform flags passed to the operating system.
func TestOpenFlags(t *testing.T) {
	original := openFile
	t.Cleanup(func() { openFile = original })
	var flags int
	openFile = func(path string, flag int, mode os.FileMode) (*os.File, error) {
		flags = flag
		return original(path, flag, mode)
	}
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("read"), 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := Read(path); err != nil || string(data) != "read" {
		t.Fatalf("read %q: %v", data, err)
	}
	want := os.O_RDONLY
	if runtime.GOOS != "windows" {
		want |= syscall.O_NONBLOCK
	}
	if flags != want {
		t.Fatalf("read flags %#x, want %#x", flags, want)
	}
}

// TestOpenStatFailure preserves the original descriptor error.
func TestOpenStatFailure(t *testing.T) {
	closed, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	// Windows can report an invalid handle instead of os.ErrClosed.
	_, statErr := closed.Stat()
	original := openFile
	t.Cleanup(func() { openFile = original })
	openFile = func(string, int, os.FileMode) (*os.File, error) {
		return closed, nil
	}
	if file, _, err := Open("source"); file != nil || err == nil || !errors.Is(err, errors.Unwrap(statErr)) {
		t.Fatalf("closed descriptor: %v, %v", file, err)
	}
}
