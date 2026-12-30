/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package testenv

import (
	"os"
	"os/exec"
)

// RestrictDirectory sets a disposable test directory to read-only (0500)
// or prevents listing it (0300 or 0000). Call restore before test cleanup.
// Windows ignores Unix directory mode bits, so restrict only the relevant rights.
func RestrictDirectory(path string, mode os.FileMode) (restore func() error, err error) {
	const everyone = "*S-1-1-0"
	rights := "(OI)(CI)(WD,AD,DE,DC)"
	if mode&0o400 == 0 {
		rights = "(RD)"
	}
	if err := exec.Command("icacls.exe", path, "/deny", everyone+":"+rights).Run(); err != nil {
		return nil, err
	}
	return func() error { return exec.Command("icacls.exe", path, "/remove:d", everyone).Run() }, nil
}
