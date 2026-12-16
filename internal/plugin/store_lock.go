/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"os"
	"path/filepath"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/dirlock"
)

// WithStoreLock protects a plugin inventory read or a short filesystem mutation.
// The lock uses the directory identity, so aliases share it. Missing stores have
// no installed bundles and can be inspected without creating a directory.
func WithStoreLock(root string, exclusive bool, action func() error) (err error) {
	info, err := StatStore(root, os.Stat)
	if os.IsNotExist(err) {
		return action()
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		// Discovery can ignore an inaccessible inventory by path, while management
		// commands still report the localised reason.
		return &os.PathError{Op: "open", Path: root, Err: diagnostic.New("error.plugin_root_not_directory", root)}
	}
	return dirlock.With(root, exclusive, action)
}

// StatStore distinguishes a missing store from a path blocked by a regular file.
// Windows can report either case as a missing path. Check ancestors only after
// a failed lookup, stopping at the first existing directory.
func StatStore(root string, stat func(string) (os.FileInfo, error)) (os.FileInfo, error) {
	info, err := stat(root)
	if !os.IsNotExist(err) {
		return info, err
	}
	for path, parent := root, filepath.Dir(root); parent != path; path, parent = parent, filepath.Dir(parent) {
		entry, parentErr := stat(parent)
		if os.IsNotExist(parentErr) {
			continue
		}
		if parentErr != nil {
			return nil, parentErr
		}
		if !entry.IsDir() {
			return nil, &os.PathError{Op: "open", Path: root, Err: diagnostic.New("error.plugin_root_not_directory", parent)}
		}
		break
	}
	return nil, err
}
