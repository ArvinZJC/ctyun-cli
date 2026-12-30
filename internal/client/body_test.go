/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestPreparedFileSnapshotsSource pins stable signing and replay after source mutation.
func TestPreparedFileSnapshotsSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	body := prepareTestFileBody(t, path, []byte("original"))
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		reader, err := body.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(reader)
		if closeErr := reader.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if err != nil || string(got) != "original" {
			t.Fatalf("%q %v", got, err)
		}
	}
}

// TestSnapshotCleanupWithPendingReader simulates a transport that closes its
// request body asynchronously, after the command has finished with the upload.
func TestSnapshotCleanupWithPendingReader(t *testing.T) {
	body := prepareTestFileBody(t, filepath.Join(t.TempDir(), "input"), []byte("upload"))
	reader, err := body.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := body.Close(); err != nil {
		t.Errorf("remove snapshot with a pending request reader: %v", err)
	}
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "upload" {
		t.Errorf("pending reader returned %q, %v", data, err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := body.file.Stat(); err == nil {
		t.Error("snapshot handle remains open after the last reader closed")
	}
	if _, err := os.Stat(body.file.Name()); !os.IsNotExist(err) {
		t.Errorf("snapshot remains after the last reader closed: %v", err)
	}
}

// TestOverlappingSnapshotReaders checks independent offsets and repeated closes
// while a second HTTP attempt still owns the shared file.
func TestOverlappingSnapshotReaders(t *testing.T) {
	body := prepareTestFileBody(t, filepath.Join(t.TempDir(), "input"), []byte("payload"))
	first, err := body.Open()
	if err != nil {
		t.Fatal(err)
	}
	second, err := body.Open()
	if err != nil {
		t.Fatal(err)
	}
	var prefix [3]byte
	if _, err := io.ReadFull(first, prefix[:]); err != nil || string(prefix[:]) != "pay" {
		t.Errorf("first prefix = %q, %v", prefix, err)
	}
	if err := body.Close(); err != nil {
		t.Error(err)
	}
	if extra, err := body.Open(); err == nil {
		_ = extra.Close()
		t.Error("opened a retired upload")
	}
	for range 2 {
		if err := first.Close(); err != nil {
			t.Error(err)
		}
	}
	data, err := io.ReadAll(second)
	if closeErr := second.Close(); err != nil || closeErr != nil || string(data) != "payload" {
		t.Errorf("second read = %q, %v, close = %v", data, err, closeErr)
	}
	if _, err := body.file.Stat(); err == nil {
		t.Error("retired upload still open")
	}
}

// TestSnapshotOpenErrors preserves the failing path for both invalid file
// names and snapshots removed before the reader is acquired.
func TestSnapshotOpenErrors(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"invalid\x00name", "missing"} {
		path := filepath.Join(dir, name)
		reader, err := openSnapshotReader(path)
		if err == nil {
			_ = reader.Close()
			t.Fatalf("unexpectedly opened %q", path)
		}
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) || pathErr.Path != path || pathErr.Op != "open" {
			t.Errorf("open %q returned %v", path, err)
		}
	}
}

// prepareTestBody registers snapshot cleanup before a test can fail.
func prepareTestBody(t *testing.T, input BodyInput) *PreparedBody {
	t.Helper()
	body, err := PrepareBody(input)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := body.Close(); err != nil {
			t.Error(err)
		}
	})
	return body
}

// prepareTestFileBody snapshots controlled input while retaining its source for mutation tests.
func prepareTestFileBody(t *testing.T, path string, data []byte) *PreparedBody {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return prepareTestBody(t, BodyInput{Encoding: "file", Document: path})
}

// readPreparedTestBody verifies both reading and closing a fresh snapshot reader.
func readPreparedTestBody(t *testing.T, body *PreparedBody) []byte {
	t.Helper()
	reader, err := body.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestUploadIgnoresReusedSnapshotName keeps an unrelated file out of both the
// outgoing request and cleanup when a temporary filename becomes available.
func TestUploadIgnoresReusedSnapshotName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	body := prepareTestFileBody(t, path, []byte("original"))
	name := body.file.Name()
	if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	other, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(name) })
	_, err = other.WriteString("external")
	if closeErr := other.Close(); err != nil || closeErr != nil {
		t.Fatalf("create replacement: %v, %v", err, closeErr)
	}
	for range 2 {
		if got := readPreparedTestBody(t, body); string(got) != "original" {
			t.Errorf("upload read %q from another file", got)
		}
	}
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "external" {
		t.Errorf("replacement after cleanup = %q, %v", data, err)
	}
}
