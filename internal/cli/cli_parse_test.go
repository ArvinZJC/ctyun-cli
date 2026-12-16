/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"testing"
)

// TestRawOutputDiagnosticOrder keeps the effective output selection in argument order.
func TestRawOutputDiagnosticOrder(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "show", "-y", "--output=raw"}, `unknown option "-y"`},
		{[]string{"-o", "raw", "config", "show", "-y"}, `unsupported output "raw"`},
		{[]string{"plugin", "list", "-o", "json", "--debug", "--output=raw"}, `unknown option "--debug"`},
		{[]string{"plugin", "list", "--output=raw", "--debug", "-o", "json"}, `unknown option "--debug"`},
	} {
		var stderr bytes.Buffer
		status := Execute(Config{Args: append([]string{"--lang=en-GB"}, tc.args...), Stderr: &stderr, Config: []byte("{}"), Env: func(string) string { return "" }})
		if status != 1 || stderr.String() != "Error: "+tc.want+"\n" {
			t.Errorf("%q returned %d, %q, want error %q", tc.args, status, stderr.String(), tc.want)
		}
	}
}

// TestParseScopedOptionValues verifies finite-value option parsing.
func TestParseScopedOptionValues(t *testing.T) {
	if _, _, err := parseGlobalOptions([]string{"--output", "yaml"}); err == nil {
		t.Fatal("parseGlobalOptions returned nil error for bad output")
	} else {
		requireDiagnosticKey(t, err, "error.unsupported_output")
	}
	if _, _, err := parseGlobalOptions([]string{"--table", "grid"}); err == nil {
		t.Fatal("parseGlobalOptions returned nil error for bad table style")
	} else {
		requireDiagnosticKey(t, err, "error.unsupported_table_style")
	}
	if opts, _, err := parseGlobalOptions([]string{"--output", "json", "--table", "compact", "version"}); err != nil || opts.Output != "json" || opts.Table != "compact" {
		t.Fatalf("parseGlobalOptions scoped values = %+v, %v", opts, err)
	}
	if _, err := parseUpgradeOptions([]string{"--source", "bad"}); err == nil {
		t.Fatal("parseUpgradeOptions returned nil error for bad source")
	} else {
		requireDiagnosticKey(t, err, "error.unsupported_source")
	}
	if _, err := parseUpgradeOptions([]string{"--channel", "all"}); err == nil {
		t.Fatal("parseUpgradeOptions returned nil error for all channel")
	} else {
		requireDiagnosticKey(t, err, "error.unsupported_channel")
	}
	if opts, err := parseUpgradeOptions([]string{"--source", "gitee", "--channel", "beta"}); err != nil || opts.Source != "gitee" || opts.Channel != "beta" {
		t.Fatalf("parseUpgradeOptions scoped values = %+v, %v", opts, err)
	}
}

// TestResolvePluginSourceRejectsBadEnvSource covers env-based source errors.
func TestResolvePluginSourceRejectsBadEnvSource(t *testing.T) {
	getenv := func(key string) string {
		if key == "CTYUN_PLUGIN_SOURCE" {
			return "bad"
		}
		return ""
	}
	if _, err := resolvePluginSource("", getenv); err == nil {
		t.Fatal("resolvePluginSource returned nil error for bad env source")
	} else {
		requireDiagnosticKey(t, err, "error.unsupported_source")
	}
}
