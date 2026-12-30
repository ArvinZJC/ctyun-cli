//go:build windows

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// getUserDefaultLocaleName resolves the procedure once so repeated locale
// lookups share the same system library reference.
var getUserDefaultLocaleName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")

// readWindowsUserLocale reads the Windows user locale through the system API.
func readWindowsUserLocale() string {
	const localeNameMaxLength = 85
	var buffer [localeNameMaxLength]uint16
	return windowsLocaleName(buffer[:])
}

// windowsLocaleName decodes only the units returned by GetUserDefaultLocaleName.
// The count includes the terminator on success and is zero on failure.
func windowsLocaleName(buffer []uint16) string {
	ret, _, _ := getUserDefaultLocaleName.Call(
		uintptr(unsafe.Pointer(unsafe.SliceData(buffer))),
		uintptr(len(buffer)),
	)
	return windows.UTF16ToString(buffer[:ret])
}
