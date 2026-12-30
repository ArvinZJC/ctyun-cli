/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package staging manages private files for configuration changes and transfers.
package staging

import (
	"crypto/rand"
	"os"
	"path/filepath"
)

// Directory retains parent segments after symbolic links so the filesystem
// resolves them in the same order as it does when opening the destination.
func Directory(path string) string {
	dir, _ := filepath.Split(path)
	if dir == filepath.VolumeName(path) {
		return dir + "."
	}
	return dir
}

// File records the temporary file's identity and original directory until cleanup.
type File struct {
	*os.File
	info    os.FileInfo
	root    *os.Root
	release func()
}

// WithFile prepares a private sibling and discards it after use. The callback
// checks for close errors before publication.
func WithFile(path, prefix string, use func(File) error) error {
	file, err := Create(Directory(path), prefix, "")
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
		file.Remove()
	}()
	return use(*file)
}

// Create retains the original directory where possible, so cleanup can find
// the file even if the directory moves. The caller must close the file after
// writing and call Remove when it has finished with the path.
func Create(dir, prefix, suffix string) (*File, error) {
	staged := new(File)
	var err error
	staged.root, err = os.OpenRoot(dir)
	if err != nil && !os.IsPermission(err) {
		return nil, err
	}
	if staged.root == nil {
		// A directory can allow creating files without allowing directory reads.
		staged.File, err = os.CreateTemp(dir, prefix+"*"+suffix)
	} else {
		staged.File, err = staged.root.OpenFile(prefix+rand.Text()+suffix, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	}
	if err != nil {
		if staged.root != nil {
			_ = staged.root.Close()
		}
		return nil, err
	}
	return staged.track()
}

// track captures the open handle's identity before handing data to the writer.
func (f *File) track() (*File, error) {
	var err error
	f.info, err = f.Stat()
	if err == nil {
		f.release, err = retainIdentity(f.File)
	}
	if err != nil {
		_ = f.Close()
		f.Remove()
		return nil, err
	}
	return f, nil
}

// Current checks that the name still refers to the file that received the data.
func (f *File) Current() bool {
	current, err := os.Lstat(f.Name())
	return err == nil && os.SameFile(f.info, current)
}

// Published checks the final name against the open handle's identity and the
// completed file's metadata. On Windows a lookup by the old name can fail
// after the rename, even if the lookup began before publication.
func (f *File) Published(path string, completed os.FileInfo) bool {
	current, err := os.Lstat(path)
	return err == nil && os.SameFile(f.info, current) &&
		current.Size() == completed.Size() && current.ModTime().Equal(completed.ModTime())
}

// Remove checks the temporary name before releasing the file and directory handles.
// A failed initial stat means the file was never handed to a writer.
func (f *File) Remove() {
	if f.release != nil {
		defer f.release()
	}
	if f.root == nil {
		if f.info == nil || f.Current() {
			_ = os.Remove(f.Name())
		}
		return
	}
	name := filepath.Base(f.Name())
	if current, err := f.root.Lstat(name); f.info == nil || err == nil && os.SameFile(f.info, current) {
		_ = f.root.Remove(name)
	}
	_ = f.root.Close()
}
