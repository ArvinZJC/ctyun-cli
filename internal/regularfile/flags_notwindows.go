//go:build !windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package regularfile

import (
	"os"
	"syscall"
)

// readFlags lets Open check the type of a pipe without waiting for a writer.
const readFlags = os.O_RDONLY | syscall.O_NONBLOCK
