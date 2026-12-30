//go:build unix && !aix

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package staging

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// TestRetainClosedFile checks that losing the descriptor prevents publication.
func TestRetainClosedFile(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), ".tmp-")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if release, err := retainIdentity(file); !errors.Is(err, unix.EBADF) || release != nil {
		t.Fatalf("retained a closed file: %v", err)
	}
}
