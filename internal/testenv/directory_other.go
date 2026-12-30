//go:build !windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package testenv

import "os"

// RestrictDirectory applies a temporary mode to a private test directory.
// Call restore to reinstate owner access before test cleanup.
func RestrictDirectory(path string, mode os.FileMode) (restore func() error, err error) {
	if err := os.Chmod(path, mode); err != nil {
		return nil, err
	}
	return func() error { return os.Chmod(path, 0o700) }, nil
}
