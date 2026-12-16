/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package localdoctor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/doctor"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestPluginChecksInspectBundlesIndependentlyInStableOrder keeps installation scratch directories out of the report.
func TestPluginChecksInspectBundlesIndependentlyInStableOrder(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"healthy", "broken", ".healthy-tmp-1245", ".healthy-old-1234"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "README"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	deps := DefaultDependencies()
	deps.LoadBundle = func(dir, coreVersion string) (plugin.Bundle, error) {
		if filepath.Base(dir) == "broken" {
			return plugin.Bundle{}, errors.New("broken metadata")
		}
		return plugin.Bundle{Manifest: plugin.Manifest{Name: filepath.Base(dir), Version: "1.0.0"}}, nil
	}
	report := Run(Input{UseInjectedConfig: true, Getenv: completeEnvironment, PluginRoot: root, CoreVersion: "1.0.0"}, deps)
	assertFindingStatus(t, report, CheckPluginDirectory, doctor.StatusPassed)
	plugins := pluginFindings(report.Findings)
	if len(plugins) != 2 {
		t.Fatalf("expected only installed plugin findings; got %v", plugins)
	}
	if got := []string{plugins[0].Target, plugins[1].Target}; !slices.Equal(got, []string{"broken", "healthy"}) {
		t.Fatalf("plugin targets = %v", got)
	}
	if plugins[0].Status != doctor.StatusFailed || plugins[1].Status != doctor.StatusPassed {
		t.Fatalf("plugin findings = %#v", plugins)
	}
}

func TestPluginChecksHandleMissingAndEmptyRoots(t *testing.T) {
	missing := Run(Input{UseInjectedConfig: true, Getenv: completeEnvironment, PluginRoot: filepath.Join(t.TempDir(), "missing")}, DefaultDependencies())
	assertFindingStatus(t, missing, CheckPluginDirectory, doctor.StatusSkipped)
	if got := pluginFindings(missing.Findings); len(got) != 0 {
		t.Fatalf("missing-root plugins = %#v", got)
	}
	empty := Run(Input{UseInjectedConfig: true, Getenv: completeEnvironment, PluginRoot: t.TempDir()}, DefaultDependencies())
	assertFindingStatus(t, empty, CheckPluginDirectory, doctor.StatusPassed)
}

// TestPluginChecksCoverUnusableRoots distinguishes an invalid store path from an inaccessible directory.
func TestPluginChecksCoverUnusableRoots(t *testing.T) {
	statError := DefaultDependencies()
	statError.Stat = func(string) (fs.FileInfo, error) { return nil, errors.New("stat") }
	assertFindingStatus(t, Run(Input{UseInjectedConfig: true, Getenv: completeEnvironment, PluginRoot: "/plugins"}, statError), CheckPluginDirectory, doctor.StatusFailed)

	file := filepath.Join(t.TempDir(), "plugins")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	findings := evaluatePlugins(Input{PluginRoot: file}, DefaultDependencies())
	if len(findings) != 1 || findings[0].Status != doctor.StatusFailed || findings[0].DetailKey != "doctor.local.detail.plugin_directory_not_directory" {
		t.Fatalf("regular file at the plugin path: %+v", findings)
	}

	root := t.TempDir()
	readError := DefaultDependencies()
	readError.ReadDir = func(string) ([]os.DirEntry, error) { return nil, errors.New("read") }
	assertFindingStatus(t, Run(Input{UseInjectedConfig: true, Getenv: completeEnvironment, PluginRoot: root}, readError), CheckPluginDirectory, doctor.StatusFailed)
}

// completeEnvironment supplies a complete non-secret test credential pair.
func completeEnvironment(key string) string {
	if key == "CTYUN_AK" || key == "CTYUN_SK" {
		return "configured"
	}
	return ""
}

// pluginFindings selects per-bundle rows from a complete local report.
func pluginFindings(findings []Finding) []Finding {
	var plugins []Finding
	for _, finding := range findings {
		if finding.Key == CheckPlugin {
			plugins = append(plugins, finding)
		}
	}
	return plugins
}

// TestPluginStoreInspectionFailure reports a filesystem failure if a parent prevents opening the directory.
func TestPluginStoreInspectionFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	findings := evaluatePlugins(Input{PluginRoot: filepath.Join(path, "child")}, DefaultDependencies())
	if len(findings) != 1 || findings[0].Category != FailureFilesystem || findings[0].Status != doctor.StatusFailed {
		t.Fatalf("unexpected findings: %+v", findings)
	}
}
