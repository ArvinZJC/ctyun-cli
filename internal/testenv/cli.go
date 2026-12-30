/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package testenv isolates test processes that execute the CTyun CLI.
package testenv

import (
	"os"
	"strings"
)

// Run prepares a private home for the lifetime of a test binary. Only
// subprocess controls may pass CTyun settings between test processes.
func Run(run func() int) int {
	home, err := os.MkdirTemp("", "ctyun-test-home-*")
	check(err)
	defer func() { check(os.RemoveAll(home)) }()
	check(os.Setenv("HOME", home))
	check(os.Setenv("USERPROFILE", home))
	check(os.Setenv("LC_ALL", "en_GB.UTF-8"))
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		name := strings.ToUpper(key)
		if strings.HasPrefix(name, "CTYUN_") && !strings.HasPrefix(name, "CTYUN_TEST_") {
			check(os.Unsetenv(key))
		}
	}
	return run()
}

// check stops the test binary if isolation or cleanup fails.
func check(err error) {
	if err != nil {
		panic(err)
	}
}
