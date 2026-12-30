//go:build unix

/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"golang.org/x/sys/unix"
)

// TestPluginInputsRejectPipes bounds the wait even if a metadata or fixture
// reader starts blocking on a named pipe before checking its file type.
func TestPluginInputsRejectPipes(t *testing.T) {
	const child = "CTYUN_TEST_PLUGIN_PIPES"
	if os.Getenv(child) == "" {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPluginInputsRejectPipes$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1", "TMPDIR="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("plugin input check: %v (%v)\n%s", err, ctx.Err(), out)
		}
		return
	}

	for _, name := range []string{"plugin.json", "waiters.json", "i18n/en-GB.json", "fixtures/list.json"} {
		t.Run(name, func(t *testing.T) {
			root := writeSyntheticHelpBundles(t)
			path := filepath.Join(root, "region", name)
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := unix.Mkfifo(path, 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"plugin", "list"}
			if name == "fixtures/list.json" {
				args = []string{"region", "list", "--offline"}
			}
			err := Run(Config{Args: args, PluginRoot: root, Config: []byte("{}"), Stdout: io.Discard, Stderr: io.Discard})
			if issue, ok := errors.AsType[diagnostic.Error](err); !ok || issue.Key != "error.unsupported_bundle_entry" {
				t.Fatalf("%v with %s: %v", args, name, err)
			}
		})
	}

	bundle, command := transportFixture(t, "text", "example", 200)
	command.FixtureResponse = "pipe.json"
	if err := unix.Mkfifo(filepath.Join(bundle.Dir, command.FixtureResponse), 0600); err != nil {
		t.Fatal(err)
	}
	err := runTransportCommand(io.Discard, io.Discard, bundle, command, nil, commandInputs{}, globalOptions{Fixture: true}, coreconfig.Profile{}, nil, nil, nil, "")
	requireDiagnosticKey(t, err, "error.unsupported_bundle_entry")
}
