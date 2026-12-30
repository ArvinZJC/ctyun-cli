/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package staging

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/testenv"
)

// TestInterruptedWrite checks that cleanup closes and removes an unfinished file.
func TestInterruptedWrite(t *testing.T) {
	dir := t.TempDir()
	var opened *os.File
	err := WithFile(filepath.Join(dir, "result"), ".tmp-", func(file File) error {
		opened = file.File
		if _, err := file.WriteString("incomplete"); err != nil {
			t.Fatal(err)
		}
		return io.ErrShortWrite
	})
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("write failed with %v", err)
	}
	if _, err := opened.Stat(); err == nil {
		t.Fatal("file is still open")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("incomplete file left behind: %v, %v", entries, err)
	}
}

// TestPrivateSibling checks publication and cleanup when another writer
// takes over the temporary name in the current directory.
func TestPrivateSibling(t *testing.T) {
	t.Chdir(t.TempDir())
	var name string
	err := WithFile("result", ".tmp-", func(file File) error {
		name = file.Name()
		if !file.Current() || filepath.Dir(name) != "." {
			t.Fatalf("missing sibling: %q", name)
		}
		if _, err := file.WriteString("saved"); err != nil {
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
		completed, err := os.Lstat(name)
		if err != nil {
			return err
		}
		if err := os.Rename(name, "other"); err != nil {
			return err
		}
		if !file.Published("other", completed) || file.Published(name, completed) {
			t.Fatal("wrong publication path after rename")
		}
		if err := os.WriteFile(name, []byte("new"), 0600); err != nil {
			return err
		}
		if file.Current() || file.Published(name, completed) {
			t.Fatal("accepted replacement")
		}
		if err := os.Truncate("other", 0); err != nil {
			return err
		}
		if file.Published("other", completed) {
			t.Fatal("accepted truncated file")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "new" {
		t.Fatalf("replacement = %q, %v", data, err)
	}
}

// TestSiblingPermissions preserves creation in directories that permit writes
// and traversal but deny listing. Failed creation must release the directory.
func TestSiblingPermissions(t *testing.T) {
	dir := t.TempDir()
	var name string
	write := func(file File) error {
		name = file.Name()
		return file.Close()
	}
	if err := WithFile(filepath.Join(dir, "absent", "file"), ".tmp-", write); !os.IsNotExist(err) {
		t.Fatalf("missing directory: %v", err)
	}
	for _, mode := range []os.FileMode{0o500, 0o300} {
		restore, err := testenv.RestrictDirectory(dir, mode)
		if err != nil {
			t.Fatal(err)
		}
		name = ""
		writeErr := WithFile(filepath.Join(dir, "file"), ".tmp-", write)
		if err := restore(); err != nil {
			t.Fatal(err)
		}
		if mode == 0o500 {
			if !os.IsPermission(writeErr) || name != "" {
				t.Fatalf("read-only directory: %q, %v", name, writeErr)
			}
			continue
		}
		if writeErr != nil || name == "" {
			t.Fatalf("create without listing: %q, %v", name, writeErr)
		}
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("temporary file left behind: %v", err)
		}
	}
}

// TestTrackClosedFile checks that an unidentified file cannot reach the writer.
func TestTrackClosedFile(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), ".tmp-")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	staged := File{File: file}
	if stage, err := staged.track(); err == nil || stage != nil {
		t.Fatal("tracked a closed file")
	}
	if _, err := os.Stat(file.Name()); !os.IsNotExist(err) {
		t.Fatalf("temporary file left behind: %v", err)
	}
}

// TestRecreatedSibling checks that deleting and recreating a name cannot
// make a new file look like the staged one, even on filesystems that
// immediately reuse the inode of the last file removed.
func TestRecreatedSibling(t *testing.T) {
	dir := t.TempDir()
	var name string
	err := WithFile(filepath.Join(dir, "target"), ".tmp-", func(file File) error {
		name = file.Name()
		if _, err := file.WriteString("initial"); err != nil {
			return err
		}
		completed, err := file.Stat()
		if err != nil {
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
		if err := os.Remove(name); err != nil {
			return err
		}
		if err := os.WriteFile(name, []byte("changed"), 0600); err != nil {
			return err
		}
		if err := os.Chtimes(name, completed.ModTime(), completed.ModTime()); err != nil {
			return err
		}
		if file.Current() || file.Published(name, completed) {
			t.Error("accepted a new file with the same name, size and modification time")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "changed" {
		t.Fatalf("replacement = %q, %v", data, err)
	}
}
