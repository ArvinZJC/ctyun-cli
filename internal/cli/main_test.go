/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"os"
	"testing"
)

// setTestHome sets the home directory used by os.UserHomeDir on Unix and Windows.
func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// TestMain isolates tests from the host configuration, plugin installations and language settings.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "ctyun-cli-test-home-*")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	if err := os.Setenv("USERPROFILE", home); err != nil {
		panic(err)
	}
	if err := os.Unsetenv("CTYUN_LANGUAGE"); err != nil {
		panic(err)
	}
	if err := os.Setenv("LC_ALL", "en_GB.UTF-8"); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
