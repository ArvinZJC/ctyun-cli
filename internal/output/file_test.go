/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package output

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestDownloadRechecksTemporary rejects a different file at the same name
// after closing the completed download. Cleanup must leave the replacement intact.
func TestDownloadRechecksTemporary(t *testing.T) {
	original := closeDownloadFile
	t.Cleanup(func() { closeDownloadFile = original })
	dir := t.TempDir()
	path := filepath.Join(dir, "destination")
	if err := WriteFile(path+"\x00", false, func(io.Writer) error { t.Fatal("wrote to an invalid path"); return nil }); err == nil || os.IsNotExist(err) {
		t.Fatalf("invalid path: %v", err)
	}
	var replacement string
	closeDownloadFile = func(file *os.File) error {
		if err := file.Close(); err != nil {
			return err
		}
		replacement = file.Name()
		if err := os.Rename(replacement, filepath.Join(dir, "saved")); err != nil {
			return err
		}
		return os.WriteFile(replacement, []byte("other"), 0600)
	}
	if err := WriteFile(path, true, func(w io.Writer) error { _, err := io.WriteString(w, "finished"); return err }); err == nil {
		t.Fatal("published another file")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected destination: %v", err)
	}
	for name, want := range map[string]string{replacement: "other", filepath.Join(dir, "saved"): "finished"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatalf("file %q = %q, %v", name, data, err)
		}
	}
}

// TestDownloadThroughDirectoryLink checks staging and publication in the requested directory.
func TestDownloadThroughDirectoryLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves parent segments before following directory links")
	}
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	for _, subdir := range []string{"child", "downloads"} {
		if err := os.MkdirAll(filepath.Join(realDir, subdir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink(filepath.Join(realDir, "child"), link); err != nil {
		t.Fatal(err)
	}
	for _, overwrite := range []bool{false, true} {
		path := link + "/../downloads/file"
		err := WriteFile(path, overwrite, func(w io.Writer) error {
			_, err := io.WriteString(w, "complete")
			return err
		})
		if err != nil {
			t.Errorf("overwrite=%t: %v", overwrite, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(realDir, "downloads", "file")); err != nil || string(data) != "complete" {
		t.Fatalf("download = %q, %v", data, err)
	}
}

// TestDownloadRejectsCopiedTemporary simulates a directory being copied into
// place before the original download has finished.
func TestDownloadRejectsCopiedTemporary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can prevent moving a directory with an open file")
	}
	for _, overwrite := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "downloads")
		moved := dir + "-moved"
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "file")
		var copied string
		err := WriteFile(path, overwrite, func(w io.Writer) error {
			copied = w.(*os.File).Name()
			if _, err := io.WriteString(w, "partial"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(dir, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.CopyFS(dir, os.DirFS(moved)); err != nil {
				t.Fatal(err)
			}
			_, err := io.WriteString(w, " remainder")
			return err
		})
		if err == nil {
			t.Fatal("reported a partial copy as a completed download")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("partial copy published: %v", err)
		}
		if data, err := os.ReadFile(copied); err != nil || string(data) != "partial" {
			t.Fatalf("other copy changed: %q, %v", data, err)
		}
		if entries, err := os.ReadDir(moved); err != nil || len(entries) != 0 {
			t.Fatalf("abandoned download files: %v, %v", entries, err)
		}
	}
}

// TestWriteFilePreservesRacingDestination pins no-clobber publication.
func TestWriteFilePreservesRacingDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "download")
	err := WriteFile(path, false, func(w io.Writer) error {
		if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
			return err
		}
		_, err := io.WriteString(w, "download")
		return err
	})
	if err == nil {
		t.Fatal("overwrote racing destination")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "other" {
		t.Fatalf("%q %v", got, err)
	}
}

// TestWriteFilePublicationAndFailures preserves existing files and cleans incomplete downloads.
func TestWriteFilePublicationAndFailures(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	write := func(w io.Writer) error { _, err := io.WriteString(w, "complete"); return err }
	if err := WriteFile(path, false, write); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, false, write); err == nil {
		t.Fatal("existing destination accepted")
	}
	if err := WriteFile(path, true, write); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(dir, true, write); err == nil {
		t.Fatal("directory accepted")
	}
	if err := WriteFile(filepath.Join(dir, "missing", "file"), false, write); err == nil {
		t.Fatal("missing parent accepted")
	}
	if err := WriteFile(filepath.Join(path, "file"), false, write); err == nil {
		t.Fatal("invalid parent accepted")
	}
	link := filepath.Join(dir, "symlink")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(link, true, write); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := WriteFile(path, true, func(io.Writer) error { return io.ErrUnexpectedEOF }); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "complete" {
		t.Fatalf("%q %v", got, err)
	}
	if err := WriteFile(filepath.Join(dir, "closed"), false, func(w io.Writer) error { return w.(*os.File).Close() }); err == nil {
		t.Fatal("sync of closed file succeeded")
	}
	race := filepath.Join(dir, "race")
	if err := WriteFile(race, true, func(w io.Writer) error { return os.Mkdir(race, 0700) }); err == nil {
		t.Fatal("racing directory accepted")
	}
	files, err := fs.Glob(os.DirFS(dir), ".ctyun-download-*")
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary files %v %v", files, err)
	}
}

// TestWriteFileCloseAndRecheckFailures preserves incomplete and racing destinations.
func TestWriteFileCloseAndRecheckFailures(t *testing.T) {
	original := closeDownloadFile
	defer func() { closeDownloadFile = original }()
	closeDownloadFile = func(file *os.File) error {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
		return io.ErrClosedPipe
	}
	path := filepath.Join(t.TempDir(), "destination")
	if err := WriteFile(path, false, func(io.Writer) error { return nil }); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("incomplete result published")
	}
	closeDownloadFile = original
	dir := t.TempDir()
	parent := filepath.Join(dir, "parent")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(parent, "destination")
	err := WriteFile(path, true, func(io.Writer) error {
		if err := os.Rename(parent, parent+"-moved"); err != nil {
			return err
		}
		return os.WriteFile(parent, []byte("replacement"), 0600)
	})
	if err == nil {
		t.Fatal("invalid destination parent accepted")
	}
}
