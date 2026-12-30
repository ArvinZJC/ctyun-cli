/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package dirlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// TestWindowsDirectoryLock checks failure before opening, a lost directory
// handle, and release after a callback error.
func TestWindowsDirectoryLock(t *testing.T) {
	root := t.TempDir()
	never := func() error { t.Fatal("callback ran without the lock"); return nil }
	if err := With(filepath.Join(root, "absent"), true, never); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing root: %v", err)
	}
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := dir.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lockDirectory(dir, true, never); !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		t.Fatalf("closed directory: %v", err)
	}
	failure := errors.New("aborted mutation")
	if err := With(root, true, func() error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("lost callback failure: %v", err)
	}
	if err := With(root, false, func() error { return nil }); err != nil {
		t.Fatalf("lock after failure: %v", err)
	}
}

// TestWindowsMutexErrors uses real kernel objects that cannot serve as locks.
// Neither a name collision nor a handle without wait rights may admit a writer.
func TestWindowsMutexErrors(t *testing.T) {
	root := t.TempDir()
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	name, err := directoryMutexName(dir)
	if err := errors.Join(err, dir.Close()); err != nil {
		t.Fatal(err)
	}
	event, err := windows.CreateEvent(nil, 0, 0, name)
	if err != nil {
		t.Fatal(err)
	}
	never := func() error { t.Error("mutation ran after a mutex failure"); return nil }
	err = With(root, true, never)
	if closeErr := windows.CloseHandle(event); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		t.Fatalf("name belongs to an event: %v", err)
	}
	mutex, err := windows.CreateMutexEx(nil, nil, 0, windows.MUTEX_MODIFY_STATE)
	if err != nil {
		t.Fatal(err)
	}
	err = withDirectoryMutex(mutex, never)
	if closeErr := windows.CloseHandle(mutex); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("wait without synchronisation rights: %v", err)
	}
}
