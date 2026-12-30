//go:build !windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

// openSnapshotReader rejects a replacement pipe without waiting for a writer.
var openSnapshotReader = OpenRegularFile
