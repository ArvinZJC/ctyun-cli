/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/distribution"
	"github.com/ArvinZJC/ctyun-cli/internal/output"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/registry"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestHostedStorefrontNames checks signed localized discovery and compatibility with old indexes.
func TestHostedStorefrontNames(t *testing.T) {
	t.Cleanup(patchVersion(testCoreVersion()))
	index := []byte(`{"plugins":[
		{"name":"demo","product":"paint","display_name":"Color Service","display_names":{"en-US":"Color Service","en-GB":"Colour Service","zh-CN":"色彩服务"},"version":"1.0.0","channel":"stable","quality":"reviewed","url":"demo.tar.gz"},
		{"name":"legacy","display_name":"Legacy Title","version":"1.0.0","channel":"stable","quality":"reviewed","url":"legacy.tar.gz"},
		{"name":"unnamed","version":"1.0.0","channel":"stable","quality":"reviewed","url":"unnamed.tar.gz"}
	]}`)
	key, transport := hostedPluginRegistry(t, index, nil)
	store := t.TempDir()
	for _, test := range []struct {
		language, title, name string
		args                  []string
	}{
		{"zh-CN", "色彩服务", "demo", []string{"list", "--available", "--filter", "名称=色彩服务"}},
		{"en-GB", "Colour Service", "demo", []string{"list", "--available", "--filter", "name=Colour Service"}},
		{"en-US", "Color Service", "demo", []string{"search", "色服"}},
		{"zh-CN", "色彩服务", "demo", []string{"search", "COLOUR"}},
		{"zh-CN", "Legacy Title", "legacy", []string{"search", "Legacy Title"}},
		{"en-GB", "unnamed", "unnamed", []string{"search", "unnamed"}},
	} {
		t.Run(test.language+"/"+strings.Join(test.args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			args := append([]string{"--lang", test.language, "--output", "json", "plugin"}, test.args...)
			cfg := Config{Args: args, Config: []byte("{}"), Stdout: &stdout, PluginRoot: store, HTTPTransport: transport, Env: hostedPluginEnv(key)}
			if err := Run(cfg); err != nil {
				t.Fatal(err)
			}
			var rows []map[string]string
			if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0]["name"] != test.title || rows[0]["plugin"] != test.name {
				t.Errorf("storefront rows = %v, want %q with title %q", rows, test.name, test.title)
			}
		})
	}
}

// TestPluginDiscoveryDuringInstall keeps staging directories out of readers and batch targets.
func TestPluginDiscoveryDuringInstall(t *testing.T) {
	root := t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "demo"), "demo", "0.1.0")
	if _, err := os.MkdirTemp(root, ".demo-tmp-*"); err != nil {
		t.Fatal(err)
	}
	writeVersionedBundle(t, filepath.Join(root, ".demo-old-1"), "demo", "0.0.1")
	bundles, err := loadInstalledBundles(root)
	if err != nil || len(bundles) != 1 {
		t.Errorf("installed bundles: count=%d, error=%v", len(bundles), err)
	}
	targets, err := installedPluginTargets(root, nil, true)
	if err != nil || len(targets) != 1 || targets[0].Name != "demo" {
		t.Errorf("batch targets: %d, want just demo", len(targets))
	}
	if err := listPluginUpdatesFromIndex(io.Discard, root, registry.Index{}, "stable", globalOptions{Language: "en-US"}); err != nil {
		t.Errorf("update check: %v", err)
	}
}

// TestRegistryArtifactHelpersAndHTTPUtilities distinguishes invalid registry inputs
// from HTTP status errors and transport failures.
func TestRegistryArtifactHelpersAndHTTPUtilities(t *testing.T) {
	registryRoot := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.1.0","channel":"stable","quality":"reviewed","url":"ecs.tar.gz"}]}`)
	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := searchPlugins(io.Discard, t.TempDir(), "", "", "ecs", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("searchPlugins returned nil error without registry")
	}
	if err := searchPlugins(io.Discard, t.TempDir(), filepath.Join(t.TempDir(), "missing"), "", "ecs", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("searchPlugins returned nil error for missing registry")
	}
	if err := searchPlugins(io.Discard, t.TempDir(), badRegistry, "", "ecs", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("searchPlugins returned nil error for malformed registry")
	}
	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := searchPlugins(io.Discard, rootFile, registryRoot, "", "ecs", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("searchPlugins returned nil error for invalid plugin root")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/ecs.tar.gz" {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL.Path)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	artifact := registry.Artifact{Name: "ecs", URL: server.URL + "/ecs.tar.gz"}
	_, cleanup, err := prepareRegistryArtifact("", artifact, nil)
	cleanup()
	requireDiagnosticKey(t, err, "error.artifact_requires_sha256")
	artifact.URL = "ecs.tar.gz"
	_, cleanup, err = prepareRegistryArtifact(server.URL, artifact, nil)
	cleanup()
	requireDiagnosticKey(t, err, "error.artifact_requires_sha256")

	artifact.SHA256 = strings.Repeat("0", sha256.Size*2)
	_, cleanup, err = prepareRegistryArtifact(server.URL, artifact, nil)
	cleanup()
	requireDiagnosticKey(t, err, "error.http_get_status")

	offline := errors.New("network unavailable")
	_, cleanup, err = prepareRegistryArtifact(server.URL, artifact, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, offline
	}))
	cleanup()
	if !errors.Is(err, offline) {
		t.Fatalf("expected the transport error, got %v", err)
	}
	if err := verifyArtifact(filepath.Join(t.TempDir(), "missing"), registry.Artifact{SHA256: "bad"}); err == nil {
		t.Fatal("verifyArtifact returned nil error for missing path")
	}
}

// TestPluginReinstallRegistryErrorPaths propagates registry preparation and reinstall failures.
func TestPluginReinstallRegistryErrorPaths(t *testing.T) {
	if err := reinstallPluginsFromHostedSource(io.Discard, t.TempDir(), distribution.Source{Name: "test", URL: filepath.Join(t.TempDir(), "missing")}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("reinstallPluginsFromHostedSource returned nil error for missing registry")
	}

	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := reinstallPluginsFromHostedSource(io.Discard, t.TempDir(), distribution.Source{Name: "test", URL: badRegistry}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("reinstallPluginsFromHostedSource returned nil error for malformed registry")
	}

	registryRoot := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[]}`)
	if err := reinstallPluginsFromHostedSource(io.Discard, t.TempDir(), distribution.Source{Name: "test", URL: registryRoot}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("reinstallPluginsFromHostedSource returned nil error for missing installed plugin")
	}

	pluginRoot := t.TempDir()
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.2.0")
	if err := reinstallPluginsFromHostedSource(io.Discard, pluginRoot, distribution.Source{Name: "test", URL: registryRoot}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("reinstallPluginsFromHostedSource returned nil error for missing registry artifact")
	}
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"ecs.tar.gz","sha256":"bad"}]}`)
	mustWrite(t, filepath.Join(registryRoot, "ecs.tar.gz"), "not the expected artifact")
	if err := reinstallPluginsFromHostedSource(io.Discard, pluginRoot, distribution.Source{Name: "test", URL: registryRoot}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("reinstallPluginsFromHostedSource returned nil error for artifact reinstall failure")
	}

}

// TestPluginReinstallBundledErrorPaths rejects unavailable or malformed bundled reinstall sources.
func TestPluginReinstallBundledErrorPaths(t *testing.T) {
	pluginRoot := t.TempDir()
	if err := reinstallBundledPlugins(io.Discard, pluginRoot, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstallBundledPlugins returned nil error for missing installed plugin")
	}

	badRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(badRoot, "broken"), 0o755); err != nil {
		t.Fatalf("create broken plugin dir: %v", err)
	}
	writeVersionedBundle(t, filepath.Join(pluginRoot, "ecs"), "ecs", "0.2.0")
	restoreRelease := patchVersion("0.1.0")
	if err := reinstallBundledPlugins(io.Discard, pluginRoot, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstallBundledPlugins returned nil error in released build")
	}
	restoreRelease()

	originalCaller := runtimeCaller
	t.Cleanup(func() { runtimeCaller = originalCaller })
	t.Cleanup(patchVersion(testCoreVersion() + "-dev"))
	missingRepoRoot := t.TempDir()
	runtimeCaller = func(int) (uintptr, string, int, bool) {
		return 0, filepath.Join(missingRepoRoot, "internal", "cli", "cli.go"), 1, true
	}
	if err := reinstallBundledPlugins(io.Discard, pluginRoot, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstallBundledPlugins returned nil error for missing bundled source")
	}

	repoRoot := t.TempDir()
	bundledRoot := filepath.Join(repoRoot, "plugins")
	if err := os.MkdirAll(filepath.Join(bundledRoot, "ecs"), 0o755); err != nil {
		t.Fatalf("create bundled plugin dir: %v", err)
	}
	mustWrite(t, filepath.Join(bundledRoot, "ecs", "plugin.json"), `{`)
	runtimeCaller = func(int) (uintptr, string, int, bool) {
		return 0, filepath.Join(repoRoot, "internal", "cli", "cli.go"), 1, true
	}
	if err := reinstallBundledPlugins(io.Discard, pluginRoot, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstallBundledPlugins returned nil error for invalid bundled plugin")
	}
	writeVersionedBundle(t, filepath.Join(bundledRoot, "ecs"), "ecs", "0.3.0")
	mustWrite(t, filepath.Join(bundledRoot, "ecs", "commands.json"), "{")
	if err := reinstallBundledPlugins(io.Discard, pluginRoot, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstall accepted a selectable manifest with malformed commands")
	}
	if got, err := loadInstalledPluginForTest(pluginRoot, "ecs"); err != nil || got != "0.2.0" {
		t.Fatalf("failed reinstall changed original version: %q, %v", got, err)
	}
}

// TestPluginUpdateHelpersCoverNoopAndErrorPaths distinguishes no-op updates from invalid registry or installation state.
func TestPluginUpdateHelpersCoverNoopAndErrorPaths(t *testing.T) {
	root := t.TempDir()
	registryRoot := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[]}`)

	if err := updateAllPlugins(io.Discard, filepath.Join(t.TempDir(), "missing"), registryRoot, "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateAllPlugins missing root returned error: %v", err)
	}
	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := updateAllPlugins(io.Discard, rootFile, registryRoot, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for file root")
	}
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := updateAllPlugins(io.Discard, root, filepath.Join(t.TempDir(), "missing-registry"), "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for missing registry")
	}
	if err := updateAllPlugins(io.Discard, root, "", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error without registry")
	}
	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := updateAllPlugins(io.Discard, root, badRegistry, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for malformed registry")
	}

	mustWrite(t, filepath.Join(root, "note.txt"), "ignore")
	if err := updateAllPlugins(io.Discard, root, registryRoot, "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateAllPlugins non-dir entry returned error: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "bad"), 0o755); err != nil {
		t.Fatalf("create bad plugin dir: %v", err)
	}
	if err := updateAllPlugins(io.Discard, root, registryRoot, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for invalid installed bundle")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.2.0")
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.1.0","channel":"stable","quality":"reviewed","url":"ecs-0.1.0"}]}`)
	var stdout bytes.Buffer
	if err := updateAllPlugins(&stdout, root, registryRoot, "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateAllPlugins up-to-date returned error: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Plugin update complete: updated 0; already current 1; failed 0." {
		t.Fatalf("updateAllPlugins no-op summary = %q", got)
	}

	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.3.0","channel":"stable","quality":"reviewed","url":"missing-artifact"}]}`)
	if err := updateAllPlugins(io.Discard, root, registryRoot, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for missing artifact source")
	}
	artifactDir := filepath.Join(registryRoot, "ecs-0.3.0")
	writeVersionedBundle(t, artifactDir, "ecs", "0.3.0")
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.3.0","channel":"stable","quality":"reviewed","url":"ecs-0.3.0","sha256":"bad"}]}`)
	if err := updateAllPlugins(io.Discard, root, registryRoot, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for bad checksum")
	}

	if err := updateOnePlugin(io.Discard, root, "", "ecs", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error without registry")
	}
	if err := updateOnePlugin(io.Discard, root, registryRoot, "missing", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error for missing installed plugin")
	}
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"ecs-0.2.0"}]}`)
	stdout.Reset()
	if err := updateOnePlugin(&stdout, root, registryRoot, "ecs", "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateOnePlugin up-to-date returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "already current 1") {
		t.Fatalf("updateOnePlugin output = %q, want current summary", stdout.String())
	}
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.3.0","channel":"stable","quality":"reviewed","url":"missing-artifact"}]}`)
	if err := updateOnePlugin(io.Discard, root, registryRoot, "ecs", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error for missing update artifact")
	}
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.3.0","channel":"stable","quality":"reviewed","url":"ecs-0.3.0","sha256":"bad"}]}`)
	if err := updateOnePlugin(io.Discard, root, registryRoot, "ecs", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error for bad checksum")
	}
}

// TestPluginUpdateHelpersInstallSuccessfulUpdates installs newer synthetic registry artifacts.
func TestPluginUpdateHelpersInstallSuccessfulUpdates(t *testing.T) {
	root := t.TempDir()
	registryRoot := t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	writeVersionedBundle(t, filepath.Join(registryRoot, "ecs-0.2.0"), "ecs", "0.2.0")
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"ecs-0.2.0"}]}`)

	var stdout bytes.Buffer
	if err := updateAllPlugins(&stdout, root, registryRoot, "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateAllPlugins install returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Plugin update complete: updated 1; already current 0; failed 0.") {
		t.Fatalf("updateAllPlugins output = %q", stdout.String())
	}
	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := updateAllPlugins(failingWriter{}, root, registryRoot, "", nil, "", "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for writer failure")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	stdout.Reset()
	if err := updateOnePlugin(&stdout, root, registryRoot, "ecs", "", nil, "", "en-US"); err != nil {
		t.Fatalf("updateOnePlugin install returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Plugin update complete: updated 1; already current 0; failed 0.") {
		t.Fatalf("updateOnePlugin output = %q", stdout.String())
	}
}

// TestPluginUpdateHelpersCoverSignedHTTPPrepareErrors propagates signed HTTP artifact preparation failures.
func TestPluginUpdateHelpersCoverSignedHTTPPrepareErrors(t *testing.T) {
	root := t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	index := []byte(`{"plugins":[{"name":"ecs","version":"0.2.0","channel":"stable","quality":"reviewed","url":"ecs-0.2.0"}]}`)
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate registry key: %v", err)
	}
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, index)))
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := index
		if strings.HasSuffix(req.URL.Path, "index.sig") {
			body = signature
		}
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	publicKeyText := base64.StdEncoding.EncodeToString(publicKey)

	if err := updateAllPlugins(io.Discard, root, "https://registry.example.test/root", "", transport, publicKeyText, "en-US"); err == nil {
		t.Fatal("updateAllPlugins returned nil error for HTTP artifact without sha256")
	}
	if err := updateOnePlugin(io.Discard, root, t.TempDir(), "ecs", "", nil, "", "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error for missing registry artifact")
	}
	if err := updateOnePlugin(io.Discard, root, "https://registry.example.test/root", "ecs", "", transport, publicKeyText, "en-US"); err == nil {
		t.Fatal("updateOnePlugin returned nil error for HTTP artifact without sha256")
	}
}

// TestPluginRegistrySourceEdges validates registry source selection and unsupported inputs.
func TestPluginRegistrySourceEdges(t *testing.T) {
	if _, err := registrySource(distribution.Source{}); err == nil {
		t.Fatal("registrySource returned nil error for empty distribution source")
	}
	if _, err := registrySource(123); err == nil {
		t.Fatal("registrySource returned nil error for unsupported source type")
	}
	if err := updateAllBundledPlugins(io.Discard, filepath.Join(t.TempDir(), "missing"), "en-US"); err != nil {
		t.Fatalf("updateAllBundledPlugins missing root returned error: %v", err)
	}
	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := updateAllBundledPlugins(io.Discard, rootFile, "en-US"); err == nil {
		t.Fatal("updateAllBundledPlugins returned nil error for file root")
	}

	restore := patchVersion(testCoreVersion() + "-dev")
	defer restore()
	if _, err := bundledPluginSource("../bad"); err == nil {
		t.Fatal("bundledPluginSource returned nil error for invalid name")
	}
	if _, err := bundledPluginSource("missing"); err == nil {
		t.Fatal("bundledPluginSource returned nil error for missing bundled plugin")
	}
}

// TestPluginHostedInstallReportsInstallFailure reports failure when a hosted artifact cannot be installed.
func TestPluginHostedInstallReportsInstallFailure(t *testing.T) {
	registryRoot := t.TempDir()
	root := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "broken"), "not a plugin bundle")
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.1.0","channel":"stable","quality":"reviewed","url":"broken"}]}`)

	if err := installPluginsFromHostedSource(io.Discard, root, distribution.Source{Name: "test", URL: registryRoot}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("installPluginsFromHostedSource returned nil error for invalid artifact bundle")
	}

	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := installPluginsFromHostedSource(io.Discard, root, distribution.Source{Name: "test", URL: badRegistry}, []string{"ecs"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("installPluginsFromHostedSource returned nil error for malformed registry")
	}
	emptyRegistry := t.TempDir()
	mustWrite(t, filepath.Join(emptyRegistry, "index.json"), `{"plugins":[]}`)
	if err := installPluginsFromHostedSource(io.Discard, root, distribution.Source{Name: "test", URL: emptyRegistry}, []string{"missing"}, false, "", nil, "", "en-US"); err == nil {
		t.Fatal("installPluginsFromHostedSource returned nil error for missing named plugin")
	}
}

// TestPluginStorefrontHelperEdges covers storefront filtering and registry helper edge cases.
func TestPluginStorefrontHelperEdges(t *testing.T) {
	registryRoot := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.1.0","channel":"stable","quality":"reviewed","url":"ecs.tar.gz"}]}`)
	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := listAvailablePlugins(io.Discard, rootFile, registryRoot, "", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("listAvailablePlugins returned nil error for file plugin root")
	}
	if err := listAvailablePlugins(io.Discard, t.TempDir(), filepath.Join(t.TempDir(), "missing"), "", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("listAvailablePlugins returned nil error for missing registry")
	}
	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := listAvailablePlugins(io.Discard, t.TempDir(), badRegistry, "", nil, "", globalOptions{Output: "table", Language: "en-US"}); err == nil {
		t.Fatal("listAvailablePlugins returned nil error for malformed registry")
	}

	root := t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	badRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(badRoot, "broken"), 0o755); err != nil {
		t.Fatalf("create broken plugin dir: %v", err)
	}
	if _, err := availablePluginRows(badRoot, []registry.Artifact{{Name: "ecs", Version: "0.1.0", Channel: "stable", Quality: "reviewed"}}, "en-US"); err == nil {
		t.Fatal("availablePluginRows returned nil error for invalid installed bundle")
	}
	rows, err := availablePluginRows(root, []registry.Artifact{{Name: "ecs", Version: "0.1.0", Channel: "stable", Quality: "reviewed"}, {Name: "vpc", Version: "0.2.0", Channel: "stable", Quality: "reviewed"}}, "en-US")
	if err != nil {
		t.Fatalf("availablePluginRows returned error: %v", err)
	}
	if rows[0]["status"] != "installed" || rows[1]["status"] != "available" {
		t.Fatalf("available rows status = %#v", rows)
	}
	if got := pluginInstallStatus("0.1.0", "0.2.0"); got != "outdated" {
		t.Fatalf("pluginInstallStatus outdated = %q", got)
	}
}

// TestRenderPluginRowsPropagatesOutputErrors preserves renderer failures for plugin listing output.
func TestRenderPluginRowsPropagatesOutputErrors(t *testing.T) {
	columns := []output.Column{{Key: "plugin", Label: "Plugin"}}
	rows := []map[string]string{{"plugin": "ecs"}}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "table", Language: "en-US", Filter: "missing=value"}); err == nil {
		t.Fatal("renderPluginRows returned nil error for invalid filter key")
	}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "table", Language: "en-US", Filter: "plugin"}); err == nil {
		t.Fatal("renderPluginRows returned nil error for invalid filter expression")
	}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "table", Language: "en-US", Sort: "-"}); err == nil {
		t.Fatal("renderPluginRows returned nil error for invalid sort expression")
	}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "yaml", Language: "en-US"}); err == nil {
		t.Fatal("renderPluginRows returned nil error for unsupported output")
	}

	originalRenderOutputTable := renderOutputTable
	t.Cleanup(func() { renderOutputTable = originalRenderOutputTable })
	renderOutputTable = func([]map[string]string, []output.Column, output.TableOptions) (string, error) {
		return "", errors.New("render failed")
	}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "table", Language: "en-US"}); err == nil || !strings.Contains(err.Error(), "render failed") {
		t.Fatalf("renderPluginRows table error = %v, want render failed", err)
	}

	renderOutputTable = originalRenderOutputTable
	originalRenderOutputJSON := renderOutputJSON
	t.Cleanup(func() { renderOutputJSON = originalRenderOutputJSON })
	renderOutputJSON = func(any) (string, error) {
		return "", errors.New("json failed")
	}
	if err := renderPluginRows(io.Discard, rows, columns, globalOptions{Output: "json", Language: "en-US"}); err == nil || !strings.Contains(err.Error(), "json failed") {
		t.Fatalf("renderPluginRows json error = %v, want json failed", err)
	}
}

// TestPluginRemoveHelperEdges checks removal failure and empty-selection behavior.
func TestPluginRemoveHelperEdges(t *testing.T) {
	if _, err := parsePluginRemoveOptions([]string{"--all", "ecs"}); err == nil {
		t.Fatal("parsePluginRemoveOptions returned nil error for all/name conflict")
	}

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".hidden"), 0o755); err != nil {
		t.Fatalf("create hidden plugin dir: %v", err)
	}
	if err := removePlugins(io.Discard, io.Discard, strings.NewReader(""), root, pluginRemoveOptions{All: true}, globalOptions{Yes: true, Language: "en-US"}); err == nil {
		t.Fatal("removePlugins returned nil error for invalid discovered plugin name")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := removePlugins(failingWriter{}, io.Discard, strings.NewReader(""), root, pluginRemoveOptions{Names: []string{"ecs"}}, globalOptions{Yes: true, Language: "en-US"}); err == nil {
		t.Fatal("removePlugins returned nil error for writer failure")
	}
}

// TestInstallBundledPluginsAllRequiresDevelopmentBuild rejects bundled installation in released builds.
func TestInstallBundledPluginsAllRequiresDevelopmentBuild(t *testing.T) {
	restoreVersion := patchVersion("0.1.0")
	defer restoreVersion()
	if err := installBundledPlugins(io.Discard, t.TempDir(), nil, true, "en-US"); err == nil {
		t.Fatal("installBundledPlugins --all returned nil error for released build")
	}
}

// TestInstallBundledPluginsAllInstallsDevelopmentBundles installs every synthetic development bundle and reports output failures.
func TestInstallBundledPluginsAllInstallsDevelopmentBundles(t *testing.T) {
	restoreVersion := patchVersion(testCoreVersion() + "-dev")
	defer restoreVersion()
	repository := t.TempDir()
	for _, name := range []string{"ecs", "region"} {
		writeVersionedBundle(t, filepath.Join(repository, "plugins", name), name, "0.1.0")
	}
	t.Chdir(repository)

	root := t.TempDir()
	var stdout bytes.Buffer
	if err := installBundledPlugins(&stdout, root, nil, true, "en-US"); err != nil {
		t.Fatalf("installBundledPlugins --all returned error: %v", err)
	}
	got := stdout.String()
	if !strings.Contains(got, "Plugin install complete: installed ") {
		t.Fatalf("install bundled all summary mismatch:\n%s", got)
	}
	for _, name := range []string{"ecs", "region"} {
		if _, err := plugin.LoadBundle(filepath.Join(root, name), version.Version); err != nil {
			t.Fatalf("load installed bundled %s: %v", name, err)
		}
	}
	if err := installBundledPlugins(failingWriter{}, t.TempDir(), nil, true, "en-US"); err == nil {
		t.Fatal("installBundledPlugins --all returned nil error for writer failure")
	}
	if err := installBundledPlugins(failingWriter{}, t.TempDir(), []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("installBundledPlugins single returned nil error for writer failure")
	}
}

// TestInstallBundledPluginsAllReportsBundleAndInstallErrors distinguishes invalid source metadata from destination failures.
func TestInstallBundledPluginsAllReportsBundleAndInstallErrors(t *testing.T) {
	restoreVersion := patchVersion(testCoreVersion() + "-dev")
	defer restoreVersion()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	tempRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tempRoot, "plugins", "broken"), 0o755); err != nil {
		t.Fatalf("create broken bundled plugin: %v", err)
	}
	if err := os.Chdir(tempRoot); err != nil {
		t.Fatalf("chdir temp root: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(cwd)
	})
	if err := installBundledPlugins(io.Discard, t.TempDir(), nil, true, "en-US"); err == nil {
		t.Fatal("installBundledPlugins --all returned nil error for malformed bundled plugin")
	}
	if err := os.RemoveAll(filepath.Join(tempRoot, "plugins", "broken")); err != nil {
		t.Fatalf("remove broken fixture: %v", err)
	}
	writeVersionedBundle(t, filepath.Join(tempRoot, "plugins", "ecs"), "ecs", "0.1.0")

	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := installBundledPlugins(io.Discard, rootFile, nil, true, "en-US"); err == nil {
		t.Fatal("installBundledPlugins --all returned nil error for file plugin root")
	}
}

// TestPluginBundledUpdateErrorPaths propagates invalid source, destination, and update failures.
func TestPluginBundledUpdateErrorPaths(t *testing.T) {
	restore := patchVersion(testCoreVersion() + "-dev")
	defer restore()

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "bad"), 0o755); err != nil {
		t.Fatalf("create bad installed plugin dir: %v", err)
	}
	if err := updateOneBundledPlugin(io.Discard, root, "bad", "en-US"); err == nil {
		t.Fatal("updateOneBundledPlugin returned nil error for invalid installed bundle")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "missing"), "missing", "0.1.0")
	if err := updateOneBundledPlugin(io.Discard, root, "missing", "en-US"); err == nil {
		t.Fatal("updateOneBundledPlugin returned nil error for missing bundled source")
	}

	root = t.TempDir()
	fixtureRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(fixtureRoot, "plugins", "ecs"), 0o755); err != nil {
		t.Fatalf("create invalid bundled plugin: %v", err)
	}
	t.Chdir(fixtureRoot)
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := updateOneBundledPlugin(io.Discard, root, "ecs", "en-US"); err == nil {
		t.Fatal("updateOneBundledPlugin returned nil error for invalid bundled source")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := os.RemoveAll(filepath.Join(fixtureRoot, "plugins", "ecs")); err != nil {
		t.Fatalf("remove invalid bundled plugin: %v", err)
	}
	writeVersionedBundle(t, filepath.Join(fixtureRoot, "plugins", "ecs"), "ecs", "0.2.0")
	// Windows directory permissions are independent of Unix mode bits.
	if runtime.GOOS == "windows" {
		// A valid manifest selects the upgrade, but the replacement must fail validation.
		mustWrite(t, filepath.Join(fixtureRoot, "plugins", "ecs", "commands.json"), "{")
		if err := updateOneBundledPlugin(io.Discard, root, "ecs", "en-US"); err == nil {
			t.Fatal("installed an invalid replacement")
		}
		writeVersionedBundle(t, filepath.Join(fixtureRoot, "plugins", "ecs"), "ecs", "0.2.0")
	} else {
		if err := os.Chmod(root, 0o500); err != nil {
			t.Fatalf("chmod plugin root: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
		if err := updateOneBundledPlugin(io.Discard, root, "ecs", "en-US"); err == nil {
			t.Fatal("updateOneBundledPlugin returned nil error for unwritable plugin root")
		}
		if err := os.Chmod(root, 0o700); err != nil {
			t.Fatalf("restore plugin root permissions: %v", err)
		}
	}

	root = t.TempDir()
	mustWrite(t, filepath.Join(root, "note.txt"), "ignore")
	if err := updateAllBundledPlugins(io.Discard, root, "en-US"); err != nil {
		t.Fatalf("updateAllBundledPlugins non-dir entry returned error: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "bad"), 0o755); err != nil {
		t.Fatalf("create bad plugin dir: %v", err)
	}
	if err := updateAllBundledPlugins(io.Discard, root, "en-US"); err == nil {
		t.Fatal("updateAllBundledPlugins returned nil error for invalid installed bundle")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
	if err := reinstallBundledPlugins(failingWriter{}, root, []string{"ecs"}, false, "en-US"); err == nil {
		t.Fatal("reinstallBundledPlugins returned nil error for writer failure")
	}
}

// TestListPluginUpdatesCoverNoopAndErrorPaths handles empty inventories and update-listing errors.
func TestListPluginUpdatesCoverNoopAndErrorPaths(t *testing.T) {
	registryRoot := t.TempDir()
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[]}`)
	if err := listPluginUpdates(io.Discard, filepath.Join(t.TempDir(), "missing"), registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err != nil {
		t.Fatalf("listPluginUpdates missing root returned error: %v", err)
	}
	rootFile := filepath.Join(t.TempDir(), "plugins")
	mustWrite(t, rootFile, "not a directory")
	if err := listPluginUpdates(io.Discard, rootFile, registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err == nil {
		t.Fatal("listPluginUpdates returned nil error for file root")
	}
	if err := listPluginUpdates(io.Discard, t.TempDir(), filepath.Join(t.TempDir(), "missing-registry"), "", nil, "", globalOptions{Language: "en-US"}); err == nil {
		t.Fatal("listPluginUpdates returned nil error for missing registry")
	}
	badRegistry := t.TempDir()
	mustWrite(t, filepath.Join(badRegistry, "index.json"), `{`)
	if err := listPluginUpdates(io.Discard, t.TempDir(), badRegistry, "", nil, "", globalOptions{Language: "en-US"}); err == nil {
		t.Fatal("listPluginUpdates returned nil error for malformed registry")
	}

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "note.txt"), "ignore")
	if err := listPluginUpdates(io.Discard, root, registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err != nil {
		t.Fatalf("listPluginUpdates non-dir entry returned error: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "bad"), 0o755); err != nil {
		t.Fatalf("create bad plugin dir: %v", err)
	}
	if err := listPluginUpdates(io.Discard, root, registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err == nil {
		t.Fatal("listPluginUpdates returned nil error for invalid installed bundle")
	}

	root = t.TempDir()
	writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.2.0")
	var stdout bytes.Buffer
	if err := listPluginUpdates(&stdout, root, registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err != nil {
		t.Fatalf("listPluginUpdates no update returned error: %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("listPluginUpdates no-op output = %q, want empty", stdout.String())
	}
	mustWrite(t, filepath.Join(registryRoot, "index.json"), `{"plugins":[{"name":"ecs","version":"0.3.0","channel":"stable","quality":"reviewed","url":"unused"}]}`)
	if err := listPluginUpdates(failingWriter{}, root, registryRoot, "", nil, "", globalOptions{Language: "en-US"}); err == nil {
		t.Fatal("listPluginUpdates returned nil error for writer failure")
	}
}

// TestHTTPRegistryIndexAndDownloadHelpers checks HTTP registry fetching and artifact download failures.
func TestHTTPRegistryIndexAndDownloadHelpers(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate registry key: %v", err)
	}
	index := []byte(`{"plugins":[]}`)
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, index)))
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := index
		if strings.HasSuffix(req.URL.Path, "index.sig") {
			body = signature
		}
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	if _, got, err := readRegistryIndex("https://registry.example.test/root", transport, base64.StdEncoding.EncodeToString(publicKey)); err != nil || string(got) != string(index) {
		t.Fatalf("readRegistryIndex HTTP = %q, %v", string(got), err)
	}
	if _, _, err := readRegistryIndex("https://registry.example.test/root", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "index.sig") {
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("missing"))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(bytes.NewReader(index))}, nil
	}), "key"); err == nil {
		t.Fatal("readRegistryIndex returned nil error for missing signature")
	}
	if _, _, err := readRegistryIndex("https://registry.example.test/root", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network")
	}), "key"); err == nil {
		t.Fatal("readRegistryIndex returned nil error for index fetch failure")
	}
	if _, _, err := readRegistryIndex("https://registry.example.test/root", transport, "bad-key"); err == nil {
		t.Fatal("readRegistryIndex returned nil error for bad signature key")
	}

	sum := sha256.Sum256([]byte("artifact"))
	path, cleanup, err := prepareRegistryArtifact("https://registry.example.test/root", registry.Artifact{Name: "ecs", URL: "ecs.tar.gz", SHA256: hex.EncodeToString(sum[:])}, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader("artifact"))}, nil
	}))
	if err != nil {
		t.Fatalf("prepareRegistryArtifact HTTP download returned error: %v", err)
	}
	cleanup()
	if path == "" {
		t.Fatal("prepareRegistryArtifact returned empty path")
	}
}

// TestRegistryBundleIdentityMismatchPreservesInstallation rejects inconsistent index claims before replacement.
func TestRegistryBundleIdentityMismatchPreservesInstallation(t *testing.T) {
	for _, field := range []string{"name", "version", "channel", "quality"} {
		t.Run(field, func(t *testing.T) {
			source, root := t.TempDir(), t.TempDir()
			writeVersionedBundle(t, filepath.Join(source, "bundle"), "ecs", "0.2.0")
			writeVersionedBundle(t, filepath.Join(root, "ecs"), "ecs", "0.1.0")
			original, err := os.ReadFile(filepath.Join(root, "ecs", "plugin.json"))
			if err != nil {
				t.Fatal(err)
			}
			artifact := registry.Artifact{Name: "ecs", Version: "0.2.0", Channel: "stable", Quality: "reviewed", URL: "bundle"}
			switch field {
			case "name":
				artifact.Name = "other"
			case "version":
				artifact.Version = "9.0.0"
			case "channel":
				artifact.Channel = "beta"
			case "quality":
				artifact.Quality = "curated"
			}
			err = installVerifiedRegistryArtifact(root, distribution.Source{URL: source}, artifact, nil, "")
			if err == nil || !strings.Contains(localizedError(err, "en-US"), "mismatch") {
				t.Fatalf("mismatch error = %v", err)
			}
			current, err := os.ReadFile(filepath.Join(root, "ecs", "plugin.json"))
			if err != nil {
				t.Fatal(err)
			}
			if string(original) != string(current) {
				t.Fatal("existing installation changed")
			}
			if _, err := os.Stat(filepath.Join(root, "other")); !os.IsNotExist(err) {
				t.Fatalf("unexpected other installation: %v", err)
			}
		})
	}
}

// TestRegistryVerificationStagingFailurePreservesRoot handles unavailable temporary storage.
func TestRegistryVerificationStagingFailurePreservesRoot(t *testing.T) {
	source, root := t.TempDir(), t.TempDir()
	writeVersionedBundle(t, filepath.Join(source, "bundle"), "ecs", "0.2.0")
	for _, key := range []string{"TMPDIR", "TMP", "SystemTemp"} {
		t.Setenv(key, filepath.Join(source, "missing"))
	}
	err := installVerifiedRegistryArtifact(root, distribution.Source{URL: source}, registry.Artifact{Name: "ecs", Version: "0.2.0", Channel: "stable", Quality: "reviewed", URL: "bundle"}, nil, "")
	if err == nil {
		t.Fatal("installation succeeded without staging storage")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("destination changed: %v, %v", entries, err)
	}
}

// TestRegistryIdentityRejectsInvalidBundles ensures identity checks cannot trust missing metadata.
func TestRegistryIdentityRejectsInvalidBundles(t *testing.T) {
	if err := verifyRegistryBundleIdentity(t.TempDir(), registry.Artifact{Name: "ecs", Version: "0.2.0", Channel: "stable", Quality: "reviewed"}); err == nil {
		t.Fatal("identity validation accepted a directory without a valid bundle")
	}
}
