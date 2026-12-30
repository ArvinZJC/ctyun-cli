//go:build !unix || aix

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package staging

import "os"

// retainIdentity leaves the checks to os.SameFile on systems without
// F_DUPFD_CLOEXEC. On Windows a duplicate writer would prevent publication.
func retainIdentity(_ *os.File) (func(), error) {
	return func() {}, nil
}
