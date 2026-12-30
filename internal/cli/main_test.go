/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"os"
	"os/exec"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/testenv"
)

// TestMain keeps CLI invocations independent of the developer's settings.
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m.Run))
}

// setTestHome sets the home directory used by os.UserHomeDir on Unix and Windows.
func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// TestCLIEnvironmentIsolation runs the test binary with overrides that would
// otherwise change the selected configuration and trusted release key.
func TestCLIEnvironmentIsolation(t *testing.T) {
	const child = "TEST_CTYUN_ENVIRONMENT"
	if os.Getenv(child) != "" {
		for _, key := range []string{"CTYUN_CONFIG", "CTYUN_RELEASE_PUBLIC_KEY", "CTYUN_AK", "CTYUN_PLUGIN_SOURCE"} {
			if _, exists := os.LookupEnv(key); exists {
				t.Errorf("inherited %s from the calling shell", key)
			}
		}
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCLIEnvironmentIsolation$")
	cmd.Env = append(os.Environ(), child+"=1", "CTYUN_CONFIG=other.json", "CTYUN_RELEASE_PUBLIC_KEY=test", "CTYUN_AK=sample", "CTYUN_PLUGIN_SOURCE=gitee")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("test environment: %v\n%s", err, out)
	}
}
