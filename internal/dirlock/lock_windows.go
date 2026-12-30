/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package dirlock

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/windows"
)

// directoryMutexName identifies a directory by volume and file ID so that
// different paths to it share a single kernel object.
func directoryMutexName(dir *os.File) (*uint16, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(dir.Fd()), &info); err != nil {
		return nil, err
	}
	return windows.UTF16PtrFromString(fmt.Sprintf(`Global\ctyun-directory-%08x-%08x%08x`, info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow))
}

// lockDirectory serialises readers and writers and closes the mutex handle
// even when the wait or the protected operation fails.
func lockDirectory(dir *os.File, _ bool, action func() error) (err error) {
	name, err := directoryMutexName(dir)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutexEx(nil, name, 0, windows.SYNCHRONIZE|windows.MUTEX_MODIFY_STATE)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(mutex)) }()
	return withDirectoryMutex(mutex, action)
}

// withDirectoryMutex keeps acquisition and release on the same OS thread.
// A wait on an abandoned mutex also grants ownership to the waiting thread.
func withDirectoryMutex(mutex windows.Handle, action func() error) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if _, err := windows.WaitForSingleObject(mutex, windows.INFINITE); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, windows.ReleaseMutex(mutex)) }()
	return action()
}
