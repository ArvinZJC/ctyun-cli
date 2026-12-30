//go:build unix && !aix

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package staging

import (
	"os"
	"runtime"
	"sync"

	"golang.org/x/sys/unix"
)

// retainIdentity keeps the inode allocated after the writer closes. Otherwise
// a new file at the same path can reuse the inode and pass os.SameFile.
func retainIdentity(file *os.File) (func(), error) {
	fd, err := unix.FcntlInt(file.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	runtime.KeepAlive(file)
	if err != nil {
		return nil, &os.PathError{Op: "dup", Path: file.Name(), Err: err}
	}
	return sync.OnceFunc(func() { _ = unix.Close(fd) }), nil
}
