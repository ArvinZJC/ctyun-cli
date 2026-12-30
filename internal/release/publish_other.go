//go:build !windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package release

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// statExecutable captures the file identity even for an execute-only binary.
var statExecutable = os.Stat

// publishExecutable unlinks the previous executable after a successful replacement.
func publishExecutable(current, staged string, renamePath func(string, string) error) error {
	backup := current + ".old-" + fmt.Sprint(time.Now().UnixNano())
	if len(filepath.Base(backup)) > maxBackupName {
		dir, _ := filepath.Split(current)
		backup = dir + ".ctyun-old-" + rand.Text()
	}
	if err := replaceWithBackup(current, staged, backup, renamePath); err != nil {
		return err
	}
	return os.Remove(backup)
}
