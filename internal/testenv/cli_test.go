/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRun verifies environment isolation, failure status and home removal.
func TestRun(t *testing.T) {
	t.Setenv("CTYUN_CONFIG", "external.json")
	t.Setenv("CTYUN_TEST_CHILD", "1")
	var home string
	code := Run(func() int {
		home = os.Getenv("HOME")
		if home == "" || home != os.Getenv("USERPROFILE") || os.Getenv("CTYUN_CONFIG") != "" || os.Getenv("CTYUN_TEST_CHILD") != "1" {
			t.Error("test settings were not isolated")
		}
		if err := os.Mkdir(filepath.Join(home, ".ctyun"), 0700); err != nil {
			t.Fatal(err)
		}
		return 7
	})
	if _, err := os.Stat(home); code != 7 || !os.IsNotExist(err) {
		t.Fatalf("exit code %d, home after cleanup: %v", code, err)
	}
}

// TestMissingTemporaryDirectory verifies that isolation failure prevents a run.
func TestMissingTemporaryDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP", "SystemTemp"} {
		t.Setenv(name, missing)
	}
	defer func() {
		if err, ok := recover().(error); !ok || !os.IsNotExist(err) {
			t.Fatalf("home creation failure: %v", err)
		}
	}()
	Run(func() int { t.Fatal("ran tests without an isolated home"); return 0 })
}
