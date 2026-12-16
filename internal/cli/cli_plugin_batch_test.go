/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestPluginUpdateOutputControls checks explicit output requests against a signed registry.
func TestPluginUpdateOutputControls(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"one", "two", "current"} {
		writeVersionedBundle(t, filepath.Join(root, name), name, "1.0.0")
	}
	index := []byte(`{"plugins":[
		{"name":"one","version":"1.1.0","channel":"stable","quality":"reviewed","url":"one.tar.gz"},
		{"name":"two","version":"1.4.0","channel":"stable","quality":"curated","url":"two.tar.gz"},
		{"name":"current","version":"1.0.0","channel":"stable","quality":"reviewed","url":"current.tar.gz"},
		{"name":"absent","version":"2.0.0","channel":"stable","quality":"reviewed","url":"absent.tar.gz"}
	]}`)
	key, transport := hostedPluginRegistry(t, index, nil)
	run := func(t *testing.T, options ...string) string {
		t.Helper()
		var out bytes.Buffer
		err := Run(Config{
			Args:   append([]string{"plugins", "list", "--updates", "--source", "github"}, options...),
			Config: []byte("{}"), Stdout: &out, PluginRoot: root,
			Env: hostedPluginEnv(key), HTTPTransport: transport,
		})
		if err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	t.Run("JSON", func(t *testing.T) {
		got := run(t, "-o", "json", "--sort", "-plugin")
		var rows []map[string]string
		if err := json.Unmarshal([]byte(got), &rows); err != nil || len(rows) != 2 {
			t.Errorf("update rows = %q, error = %v", got, err)
		} else if rows[0]["plugin"] != "two" || rows[1]["plugin"] != "one" || rows[0]["installed_version"] != "1.0.0" || rows[0]["version"] != "1.4.0" {
			t.Errorf("unexpected update order or versions: %v", rows)
		}
	})
	t.Run("explicit table", func(t *testing.T) {
		got := run(t, "--lang", "en-GB", "--output", "table")
		if !strings.Contains(got, "Installed Version") || !strings.Contains(got, "1.4.0") {
			t.Errorf("explicit update table = %q", got)
		}
	})
	t.Run("empty result", func(t *testing.T) {
		if got := run(t, "--output=json", "--filter", "plugin=current"); strings.TrimSpace(got) != "[]" {
			t.Errorf("filtered updates = %q", got)
		}
	})
	t.Run("localised table", func(t *testing.T) {
		got := run(t, "--lang", "zh-CN", "--filter", "插件=two", "--cols", "插件,已安装版本,版本", "--no-header", "--table", "compact")
		if strings.Join(strings.Fields(got), " ") != "two 1.0.0 1.4.0" {
			t.Errorf("update table = %q", got)
		}
	})
}

// TestPluginUpdateCompletion checks that list modes expose only compatible flags and columns.
func TestPluginUpdateCompletion(t *testing.T) {
	root := t.TempDir()
	disableDevelopmentBundledPluginsForTest(t)
	for _, prefix := range []string{"", "--"} {
		assertNoCompletions(t, completeArgs([]string{"plugin", "list", "--updates", prefix}, root), "--available")
		assertNoCompletions(t, completeArgs([]string{"plugins", "list", "--available", prefix}, root), "--updates")
	}
	assertNoCompletions(t, completeArgs([]string{"plugin", "list", "--updates", "--channel", ""}, root), "all")
	assertNoCompletions(t, completeArgs([]string{"plugin", "list", "--channel=all", "--u"}, root), "--updates")
	assertHasCompletions(t, completeArgs([]string{"plugin", "list", "--channel", "all", "--"}, root), "--available")
	assertHasCompletions(t, completeArgs([]string{"plugin", "list", "--updates", "--cols", ""}, root), "installed_version", "version", "plugin")
	assertHasCompletions(t, completeArgs([]string{"plugin", "list", "--available", "--filter=ins"}, root), "--filter=installed_version=")
	assertHasCompletions(t, completeArgs([]string{"plugin", "search", "one", "--sort", "-ins"}, root), "-installed_version")
	assertHasCompletions(t, completeArgs([]string{"plugin", "list", "--cols", ""}, root), "commands", "operations")
}

// TestPluginListAvailableShowsInstallStatusAndOutputOptions joins registry versions with installation state before applying output controls.
func TestPluginListAvailableShowsInstallStatusAndOutputOptions(t *testing.T) {
	pluginRoot := t.TempDir()
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.1.0")
	index := []byte(`{
  "plugins": [
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.2.0", "channel": "stable", "quality": "reviewed", "url": "ecs.tar.gz"},
    {"name": "vpc", "product": "vpc", "display_name": "Virtual Private Cloud", "version": "0.1.0", "channel": "stable", "quality": "curated", "url": "vpc.tar.gz"}
  ]
}`)
	publicKey, transport := hostedPluginRegistry(t, index, nil)

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"--lang", "en-US", "--table", "plain", "--cols", "plugin,status,quality,installed_version,version", "--filter", "status=available", "--no-header", "plugin", "list", "--available", "--source", "github"},
		Stdout:        &stdout,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("plugin list --available returned error: %v", err)
	}
	got := stdout.String()
	if strings.Contains(got, "Plugin") || strings.Contains(got, "Status") {
		t.Fatalf("available list ignored output controls:\n%s", got)
	}
	if !strings.Contains(got, "vpc") || !strings.Contains(got, "available") || !strings.Contains(got, "curated") || !strings.Contains(got, "0.1.0") {
		t.Fatalf("available list missing vpc status:\n%s", got)
	}
	if strings.Contains(got, "maintained") {
		t.Fatalf("available list changed English quality label:\n%s", got)
	}
	if strings.Contains(got, "ecs") || strings.Contains(got, "outdated") {
		t.Fatalf("available list was not filtered by status:\n%s", got)
	}
}

// TestPluginListAvailableLocalizesQualityAndStatusAfterFiltering accepts displayed localized values in storefront filters.
func TestPluginListAvailableLocalizesQualityAndStatusAfterFiltering(t *testing.T) {
	index := []byte(`{
  "plugins": [
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.2.0", "channel": "stable", "quality": "reviewed", "url": "ecs.tar.gz"},
    {"name": "vpc", "product": "vpc", "display_name": "Virtual Private Cloud", "version": "0.1.0", "channel": "stable", "quality": "curated", "url": "vpc.tar.gz"}
  ]
}`)
	publicKey, transport := hostedPluginRegistry(t, index, nil)

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"--lang", "zh-CN", "--table", "plain", "--cols", "插件,质量,状态", "--filter", "状态=可安装", "--sort", "质量", "--no-header", "plugin", "list", "--available", "--source", "github"},
		Stdout:        &stdout,
		PluginRoot:    t.TempDir(),
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("plugin list --available returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"ecs", "vpc", "已复核", "持续维护", "可安装"} {
		if !strings.Contains(got, want) {
			t.Fatalf("localized available list missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"reviewed", "curated", "available", "not-installed"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("localized available list leaked raw value %q:\n%s", unwanted, got)
		}
	}
}

// TestPluginListAvailableCanShowAllChannels retains artifacts from every channel when all is requested.
func TestPluginListAvailableCanShowAllChannels(t *testing.T) {
	index := []byte(`{
  "plugins": [
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.2.0", "channel": "stable", "quality": "reviewed", "url": "ecs-stable.tar.gz"},
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.3.0", "channel": "beta", "quality": "generated", "url": "ecs-beta-old.tar.gz"},
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.4.0", "channel": "beta", "quality": "generated", "url": "ecs-beta-new.tar.gz"},
    {"name": "region", "product": "region", "display_name": "Region", "version": "0.1.0", "channel": "alpha", "quality": "generated", "url": "region-alpha.tar.gz"}
  ]
}`)
	publicKey, transport := hostedPluginRegistry(t, index, nil)

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"--lang", "en-US", "--table", "plain", "--cols", "plugin,channel,version", "--no-header", "plugin", "list", "--available", "--source", "github", "--channel", "all"},
		Stdout:        &stdout,
		PluginRoot:    t.TempDir(),
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("plugin list --available --channel all returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range [][]string{
		{"ecs", "stable", "0.2.0"},
		{"ecs", "beta", "0.4.0"},
		{"region", "alpha", "0.1.0"},
	} {
		if !tableOutputHasCells(got, want...) {
			t.Fatalf("available all-channel list missing %v:\n%s", want, got)
		}
	}
	if strings.Contains(got, "0.3.0") {
		t.Fatalf("available all-channel list included old beta version:\n%s", got)
	}
}

// tableOutputHasCells reports whether one rendered table row contains cells.
func tableOutputHasCells(output string, cells ...string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		missing := false
		for _, cell := range cells {
			if !strings.Contains(line, cell) {
				missing = true
				break
			}
		}
		if !missing {
			return true
		}
	}
	return false
}

// TestPluginListLocalizesQualityAfterFiltering filters installed plugin rows using their displayed quality labels.
func TestPluginListLocalizesQualityAfterFiltering(t *testing.T) {
	pluginRoot := t.TempDir()
	if _, err := plugin.InstallVerifiedLocalBundle(testBundleDir(t), pluginRoot, version.Version); err != nil {
		t.Fatalf("install ecs bundle: %v", err)
	}

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:       []string{"--lang", "zh-CN", "--table", "plain", "--cols", "插件,质量", "--filter", "质量=工具生成", "--no-header", "plugin", "list"},
		Stdout:     &stdout,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin list returned error: %v", err)
	}
	got := stdout.String()
	if !strings.Contains(got, "ecs") || !strings.Contains(got, "工具生成") {
		t.Fatalf("localized plugin list missing quality:\n%s", got)
	}
	if strings.Contains(got, "generated") {
		t.Fatalf("localized plugin list leaked raw quality:\n%s", got)
	}
}

// TestPluginListAndSearchUseBundledRegistryInDevelopmentBuild checks bundled release discovery and update notices.
func TestPluginListAndSearchUseBundledRegistryInDevelopmentBuild(t *testing.T) {
	bundledRoot, pluginRoot := prepareBundledPluginRoots(t)
	writeVersionedBundle(t, filepath.Join(bundledRoot, "ecs"), "ecs", "0.2.0-beta.1")
	writeVersionedBundle(t, filepath.Join(bundledRoot, "region"), "region", "0.4.0")
	manifestPath := filepath.Join(bundledRoot, "ecs", "plugin.json")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, manifestPath, strings.Replace(string(manifest), `"channel": "stable"`, `"channel": "beta"`, 1))
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.0.1")

	var listOut bytes.Buffer
	if err := Run(Config{
		Args:       []string{"--table", "plain", "--cols", "plugin,status,installed_version,version", "--no-header", "plugin", "list", "--available", "--bundled", "--channel", "beta"},
		Stdout:     &listOut,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin list --available --bundled returned error: %v", err)
	}
	gotList := listOut.String()
	if !strings.Contains(gotList, "ecs") || !strings.Contains(gotList, "outdated") || !strings.Contains(gotList, "0.0.1") {
		t.Fatalf("bundled available list missing ecs status:\n%s", gotList)
	}

	var stableListOut bytes.Buffer
	if err := Run(Config{
		Args:       []string{"--table", "plain", "--cols", "plugin,status,version", "--no-header", "plugin", "list", "--available", "--bundled", "--channel", "stable"},
		Stdout:     &stableListOut,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin list --available --bundled --channel stable returned error: %v", err)
	}
	if got := stableListOut.String(); !strings.Contains(got, "region") || !strings.Contains(got, "available") || !strings.Contains(got, "0.4.0") {
		t.Fatalf("bundled available list missing region status:\n%s", got)
	}

	var searchOut bytes.Buffer
	if err := Run(Config{
		Args:       []string{"--output", "json", "plugin", "search", "reg", "--bundled", "--channel", "stable"},
		Stdout:     &searchOut,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin search --bundled returned error: %v", err)
	}
	gotSearch := searchOut.String()
	if !strings.Contains(gotSearch, `"plugin": "region"`) || strings.Contains(gotSearch, `"plugin": "ecs"`) {
		t.Fatalf("bundled search output mismatch:\n%s", gotSearch)
	}

	var updatesOut bytes.Buffer
	if err := Run(Config{
		Args:       []string{"plugin", "list", "--updates", "--bundled", "--channel", "beta"},
		Stdout:     &updatesOut,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin list --updates --bundled returned error: %v", err)
	}
	if got := updatesOut.String(); !strings.Contains(got, "Update available for \"ecs\": \"0.0.1\" -> \"0.2.0-beta.1\".") {
		t.Fatalf("bundled updates output mismatch:\n%s", got)
	}
	updatesOut.Reset()
	if err := Run(Config{Args: []string{"plugin", "list", "--updates", "--bundled", "--output", "json"}, Stdout: &updatesOut, PluginRoot: pluginRoot}); err != nil || strings.TrimSpace(updatesOut.String()) != "[]" {
		t.Fatalf("empty stable updates = %q, error = %v", updatesOut.String(), err)
	}

	var betaOut bytes.Buffer
	if err := Run(Config{
		Args:       []string{"--output", "json", "plugin", "search", "ecs", "--bundled", "--channel", "beta"},
		Stdout:     &betaOut,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin search --bundled --channel beta returned error: %v", err)
	}
	if got := betaOut.String(); !strings.Contains(got, `"plugin": "ecs"`) {
		t.Fatalf("bundled search with explicit channel output mismatch:\n%s", got)
	}
}

// TestPluginBundledDiscoveryValidationErrors rejects conflicting discovery options before accessing bundles.
func TestPluginBundledDiscoveryValidationErrors(t *testing.T) {
	rootFile := filepath.Join(t.TempDir(), "plugins")
	if err := os.WriteFile(rootFile, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write plugin root file: %v", err)
	}
	if err := Run(Config{Args: []string{"plugin", "list", "--available", "--bundled"}, Stdout: io.Discard, PluginRoot: rootFile}); err == nil {
		t.Fatal("plugin list --available --bundled returned nil error for file root")
	}
	if err := Run(Config{Args: []string{"plugin", "search", "ecs", "--bundled"}, Stdout: io.Discard, PluginRoot: rootFile}); err == nil {
		t.Fatal("plugin search --bundled returned nil error for file root")
	}

	restoreVersion := patchVersion("0.1.0")
	defer restoreVersion()
	if err := Run(Config{Args: []string{"plugin", "search", "ecs", "--bundled"}, Stdout: io.Discard, PluginRoot: t.TempDir()}); err == nil {
		t.Fatal("released build accepted bundled plugin search")
	}
	if err := Run(Config{Args: []string{"plugin", "list", "--available", "--bundled"}, Stdout: io.Discard, PluginRoot: t.TempDir()}); err == nil {
		t.Fatal("released build accepted bundled plugin list")
	}
	if err := Run(Config{Args: []string{"plugin", "list", "--updates", "--bundled"}, Stdout: io.Discard, PluginRoot: t.TempDir()}); err == nil {
		t.Fatal("released build accepted bundled plugin update listing")
	}
	restoreVersion()

	repoRoot := t.TempDir()
	bundledRoot := filepath.Join(repoRoot, "plugins")
	if err := os.MkdirAll(filepath.Join(bundledRoot, "ecs"), 0o755); err != nil {
		t.Fatalf("create malformed bundled plugin dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bundledRoot, "ecs", "plugin.json"), []byte(`{"name":"ecs"}`), 0o644); err != nil {
		t.Fatalf("write malformed bundled manifest: %v", err)
	}
	t.Chdir(repoRoot)
	originalCaller := runtimeCaller
	t.Cleanup(func() { runtimeCaller = originalCaller })
	runtimeCaller = func(int) (uintptr, string, int, bool) {
		return 0, filepath.Join(repoRoot, "internal", "cli", "cli.go"), 1, true
	}
	if err := Run(Config{Args: []string{"plugin", "search", "ecs", "--bundled"}, Stdout: io.Discard, PluginRoot: t.TempDir()}); err == nil {
		t.Fatal("plugin search --bundled returned nil error for malformed bundled plugin")
	}

	if _, err := parsePluginSearchOptions([]string{"ecs", "--bundled", "--source", "auto"}); err == nil {
		t.Fatal("parsePluginSearchOptions returned nil error for bundled/source conflict")
	}
	if _, err := parsePluginListOptions([]string{"--available", "--bundled", "--source", "auto"}); err == nil {
		t.Fatal("parsePluginListOptions returned nil error for bundled/source conflict")
	}
}

// TestPluginRemoveMultiple removes each explicitly selected installed plugin.
func TestPluginRemoveMultiple(t *testing.T) {
	pluginRoot := t.TempDir()
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.1.0")
	writeVersionedBundle(t, filepath.Join(pluginRoot, "vpc"), "vpc", "0.1.0")

	var stderr bytes.Buffer
	if err := Run(Config{
		Args:       []string{"plugin", "remove", "ecs", "vpc"},
		Stdout:     io.Discard,
		Stderr:     &stderr,
		Stdin:      strings.NewReader("n\n"),
		PluginRoot: pluginRoot,
	}); err == nil {
		t.Fatal("declined remove multiple returned nil error")
	}
	if !strings.Contains(stderr.String(), "Continue? [y/N]:") {
		t.Fatalf("confirmation prompt missing from stderr:\n%s", stderr.String())
	}
	for _, name := range []string{"ecs", "vpc"} {
		if _, err := os.Stat(filepath.Join(pluginRoot, name)); err != nil {
			t.Fatalf("%s was removed after declined confirmation: %v", name, err)
		}
	}

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:       []string{"plugin", "remove", "ecs", "vpc"},
		Stdout:     &stdout,
		Stdin:      strings.NewReader("yes\n"),
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("remove multiple returned error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Plugin removal complete: removed 2; failed 0." {
		t.Fatalf("remove summary = %q", got)
	}
	for _, name := range []string{"ecs", "vpc"} {
		if _, err := os.Stat(filepath.Join(pluginRoot, name)); !os.IsNotExist(err) {
			t.Fatalf("%s dir still exists or unexpected stat error: %v", name, err)
		}
	}
}

// TestPluginRemoveAllRequiresYes requires confirmation before removing every installed bundle.
func TestPluginRemoveAllRequiresYes(t *testing.T) {
	pluginRoot := t.TempDir()
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.1.0")
	writeVersionedBundle(t, filepath.Join(pluginRoot, "vpc"), "vpc", "0.1.0")

	var stderr bytes.Buffer
	if err := Run(Config{
		Args:       []string{"plugin", "remove", "--all"},
		Stdout:     io.Discard,
		Stderr:     &stderr,
		Stdin:      strings.NewReader("n\n"),
		PluginRoot: pluginRoot,
	}); err == nil {
		t.Fatal("declined plugin remove --all returned nil error")
	}
	if !strings.Contains(stderr.String(), "Continue? [y/N]:") {
		t.Fatalf("confirmation prompt missing from stderr:\n%s", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "ecs")); err != nil {
		t.Fatalf("ecs was removed after declined confirmation: %v", err)
	}

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:       []string{"plugin", "remove", "--all", "--yes"},
		Stdout:     &stdout,
		PluginRoot: pluginRoot,
	}); err != nil {
		t.Fatalf("plugin remove --all --yes returned error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Plugin removal complete: removed 2; failed 0." {
		t.Fatalf("remove all summary = %q", got)
	}
}

// TestPluginSearchUsesFuzzyMatchingAndOutputOptions applies fuzzy registry matching before table output controls.
func TestPluginSearchUsesFuzzyMatchingAndOutputOptions(t *testing.T) {
	index := []byte(`{
  "plugins": [
    {"name": "ecs", "product": "ecs", "display_name": "Elastic Cloud Server", "version": "0.2.0", "channel": "stable", "quality": "reviewed", "url": "ecs.tar.gz"},
    {"name": "vpc", "product": "vpc", "display_name": "Virtual Private Cloud", "version": "0.1.0", "channel": "stable", "quality": "curated", "url": "vpc.tar.gz"}
  ]
}`)
	publicKey, transport := hostedPluginRegistry(t, index, nil)

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"--lang", "en-US", "--output", "json", "--filter", "plugin=ecs", "plugin", "search", "--source", "github", "elc"},
		Stdout:        &stdout,
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("plugin search returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{`"name": "Elastic Cloud Server"`, `"plugin": "ecs"`, `"product": "ecs"`, `"version": "0.2.0"`, `"status": "available"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("search json output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"plugin": "vpc"`) {
		t.Fatalf("search output included unrelated plugin:\n%s", got)
	}
}

// TestPluginInstallMultipleFromRegistry installs every requested artifact from verified registry metadata.
func TestPluginInstallMultipleFromRegistry(t *testing.T) {
	pluginRoot := t.TempDir()
	ecsArtifact, ecsBytes, ecsChecksum := hostedPluginArtifact(t, "ecs", "0.2.0")
	vpcArtifact, vpcBytes, vpcChecksum := hostedPluginArtifact(t, "vpc", "0.1.0")
	index := []byte(`{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"` + ecsArtifact + `","sha256":"` + ecsChecksum + `"},{"name":"vpc","version":"0.1.0","channel":"stable","quality":"reviewed","url":"` + vpcArtifact + `","sha256":"` + vpcChecksum + `"}]}`)
	publicKey, transport := hostedPluginRegistry(t, index, map[string][]byte{ecsArtifact: ecsBytes, vpcArtifact: vpcBytes})

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"plugin", "install", "ecs", "vpc", "--source", "github"},
		Stdout:        &stdout,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("install multiple returned error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Plugin install complete: installed 2; already installed 0; failed 0." {
		t.Fatalf("install summary = %q", got)
	}
	for _, name := range []string{"ecs", "vpc"} {
		if _, err := plugin.LoadBundle(filepath.Join(pluginRoot, name), testCoreVersion()); err != nil {
			t.Fatalf("load installed %s bundle: %v", name, err)
		}
	}
}

// TestPluginInstallAllFromRegistry selects all eligible registry artifacts when no names are supplied.
func TestPluginInstallAllFromRegistry(t *testing.T) {
	pluginRoot := t.TempDir()
	ecsArtifact, ecsBytes, ecsChecksum := hostedPluginArtifact(t, "ecs", "0.2.0")
	vpcArtifact, vpcBytes, vpcChecksum := hostedPluginArtifact(t, "vpc", "0.1.0", "stable", "curated")
	index := []byte(`{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"` + ecsArtifact + `","sha256":"` + ecsChecksum + `"},{"name":"vpc","version":"0.1.0","channel":"stable","quality":"curated","url":"` + vpcArtifact + `","sha256":"` + vpcChecksum + `"}]}`)
	publicKey, transport := hostedPluginRegistry(t, index, map[string][]byte{ecsArtifact: ecsBytes, vpcArtifact: vpcBytes})

	var stdout bytes.Buffer
	if err := Run(Config{
		Args:          []string{"plugin", "install", "--all", "--source", "github"},
		Stdout:        &stdout,
		PluginRoot:    pluginRoot,
		HTTPTransport: transport,
		Env:           hostedPluginEnv(publicKey),
	}); err != nil {
		t.Fatalf("install --all returned error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Plugin install complete: installed 2; already installed 0; failed 0." {
		t.Fatalf("install all summary = %q", got)
	}
}
