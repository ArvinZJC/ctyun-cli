//go:build windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"strings"
	"testing"
)

// TestReadWindowsUserLocale checks the system result and the unsuccessful
// lookup path using a buffer too small for a locale name.
func TestReadWindowsUserLocale(t *testing.T) {
	if locale := readWindowsUserLocale(); strings.ContainsRune(locale, 0) || locale == "" {
		t.Fatalf("invalid Windows locale %q", locale)
	}
	if locale := windowsLocaleName([]uint16{'x'}); locale != "" {
		t.Fatalf("partial Windows locale %q", locale)
	}
}
