/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
)

// TestConfigEditsRetainMetadata checks the saved file independently of the
// settings exposed by config show, including numbers too large for float64.
func TestConfigEditsRetainMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	mustWrite(t, path, `{
		"active_profile": "old",
		"AK": "saved",
		"notes": ["review", null, {"ticket": 9007199254740993}],
		"profiles": {
			"old": {"region": "west", "owner": "retired"},
			"prod": {"Region": "east", "metadata": [{"measurement": 1e400}, false]}
		}
	}`)

	runConfigForTest(t, path, nil, "config", "profile", "reset", "old", "--yes")
	runConfigForTest(t, path, nil, "config", "unset", "ak")
	runConfigForTest(t, path, nil, "config", "profile", "unset", "prod", "region")
	runConfigForTest(t, path, nil, "config", "profile", "set", "prod", "language", "en-GB")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jsonvalue.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := jsonvalue.Decode([]byte(`{
		"notes": ["review", null, {"ticket": 9007199254740993}],
		"profiles": {"prod": {"language": "en-GB", "metadata": [{"measurement": 1e400}, false]}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !jsonvalue.Equal(got, want) {
		t.Errorf("unexpected configuration after editing:\n%s", data)
	}

	var shown bytes.Buffer
	if err := Run(Config{Args: []string{"config", "show"}, ConfigPath: path, Stdout: &shown}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(shown.String(), "notes") || strings.Contains(shown.String(), "metadata") {
		t.Errorf("config show included unrelated fields: %s", shown.String())
	}
}

// TestConfigEditRejectsUnsupportedSecrets prevents a settings change from
// dropping unrecognised credentials, even alongside large JSON numbers.
func TestConfigEditRejectsUnsupportedSecrets(t *testing.T) {
	for name, raw := range map[string]string{
		"large number": `{"profiles":{"prod":{"metadata":{"measurement":1e400,"secret_token":"sample"}}}}`,
		"global key":   `{"a_k":"sample"}`,
		"profile key":  `{"sk":"fallback","profiles":{"prod":{"s_k":"sample"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			mustWrite(t, path, raw)
			err := Run(Config{ConfigPath: path, Args: []string{"config", "set", "warn_deprecated", "false"}, Stdout: io.Discard})
			if data, readErr := os.ReadFile(path); readErr != nil || string(data) != raw {
				t.Errorf("rejected configuration changed: %q, %v", data, readErr)
			}
			requireDiagnosticKey(t, err, "error.config_unsupported_secret")
		})
	}
}

// TestInvalidConfigInputsPreserveSettings checks that missing or malformed
// inputs cannot redirect a write or replace a profile or credential.
func TestInvalidConfigInputsPreserveSettings(t *testing.T) {
	const original = `{"ak":"global-key","sk":"global-secret","profiles":{"prod":{"ak":"saved-key","sk":"saved-secret"},"\ufffd":{"region":"original"}}}`
	for _, tc := range []struct {
		name  string
		args  []string
		input string
		key   string
	}{
		{"empty path", []string{"--config=", "config", "reset", "--yes"}, "", "error.requires_value"},
		{"empty short path", []string{"config", "reset", "-C", "", "-y"}, "", "error.requires_value"},
		{"empty profile", []string{"config", "unset", "ak", "--profile="}, "", "error.requires_value"},
		{"empty short profile", []string{"-P", "", "config", "set", "warn_deprecated", "false"}, "", "error.requires_value"},
		{"no input", []string{"config", "profile", "set-secret", "prod", "ak", "--from-stdin"}, "", "error.empty_stdin_credential"},
		{"line endings only", []string{"config", "profile", "set-secret", "prod", "sk", "--from-stdin"}, "\r\n\n", "error.empty_stdin_credential"},
		{"invalid global key", []string{"config", "set", "ak", "sample\xff"}, "", "error.config_invalid_unicode"},
		{"invalid profile name", []string{"config", "profile", "set", "\xff", "region", "new"}, "", "error.config_invalid_unicode"},
		{"invalid region", []string{"config", "profile", "set", "prod", "region", "test\xc0"}, "", "error.config_invalid_unicode"},
		{"invalid secret", []string{"config", "profile", "set-secret", "prod", "sk", "--from-stdin"}, "sample\xff\n", "error.config_invalid_unicode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			mustWrite(t, path, original)
			var stdout bytes.Buffer
			err := Run(Config{Args: tc.args, ConfigPath: path, Stdin: strings.NewReader(tc.input), Stdout: &stdout, Stderr: io.Discard})
			data, readErr := os.ReadFile(path)
			if readErr != nil || string(data) != original || stdout.Len() != 0 {
				t.Errorf("unexpected config change or success message, read error = %v, stdout = %q", readErr, stdout.String())
			}
			requireDiagnosticKey(t, err, tc.key)
		})
	}
}

// TestConfigEditPreservesUnicode prevents JSON decoding from silently replacing
// invalid text with U+FFFD and merging distinct profile names.
func TestConfigEditPreservesUnicode(t *testing.T) {
	for name, raw := range map[string]string{
		"invalid byte":   "{\"sk\":\"sample\xff\"}",
		"high surrogate": `{"profiles":{"\ufffd":{"region":"safe"},"\ud800":{"region":"other"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			mustWrite(t, path, raw)
			err := Run(Config{ConfigPath: path, Args: []string{"config", "set", "warn_deprecated", "false"}, Stdout: io.Discard})
			if data, readErr := os.ReadFile(path); readErr != nil || string(data) != raw {
				t.Errorf("malformed configuration changed, read error = %v", readErr)
			}
			requireDiagnosticKey(t, err, "error.config_invalid_unicode")
		})
	}
	path := filepath.Join(t.TempDir(), "config.json")
	mustWrite(t, path, `{"profiles":{"\ufffd":{"region":"原值"},"\uD83D\ude00":{"region":"\\ud800"}}}`)
	runConfigForTest(t, path, strings.NewReader("clé\ufffd\n"), "config", "profile", "set-secret", "测试", "sk", "--from-stdin")
	profiles := readConfigForTest(t, path).Profiles
	if len(profiles) != 3 || profiles["\ufffd"].Region != "原值" || profiles["😀"].Region != `\ud800` || profiles["测试"].SecretKey != "clé\ufffd" {
		t.Fatal("valid Unicode or literal backslashes did not round-trip")
	}
}

// TestConfigPathThroughDirectoryLink keeps saves and diagnostics on the same path as reads.
func TestConfigPathThroughDirectoryLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves parent segments before following directory links")
	}
	home := t.TempDir()
	setTestHome(t, home)
	child := filepath.Join(home, "real", "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(home, "alias")); err != nil {
		t.Fatal(err)
	}
	const suffix = "/alias/../settings/config.json"
	path := home + suffix
	if got := abbreviateHomePath(path); got != "~"+suffix {
		t.Errorf("diagnostic points to %q", got)
	}
	save := func(region string) error {
		return Run(Config{ConfigPath: path, Stdout: io.Discard, Args: []string{"config", "profile", "set", "prod", "region", region}})
	}
	if err := save("first"); err != nil {
		t.Errorf("first save: %v", err)
	}
	unrelated := filepath.Join(home, "settings")
	if _, err := os.Stat(unrelated); !os.IsNotExist(err) {
		t.Fatalf("created an unrelated directory: %v", err)
	}
	mustWrite(t, unrelated, "unrelated")
	if err := save("second"); err != nil {
		t.Fatal(err)
	}
	actual := filepath.Join(home, "real", "settings", "config.json")
	if got := readConfigForTest(t, actual).Profiles["prod"].Region; got != "second" {
		t.Fatalf("saved region = %q", got)
	}
}

// TestLinkedHome keeps the default configuration and plugin store in the
// selected home even when its final directories do not exist yet.
func TestLinkedHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves parent segments before following directory links")
	}
	base := t.TempDir()
	child := filepath.Join(base, "actual", "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(base, "new", ".ctyun")
	selected := filepath.Join(base, "actual", "new", ".ctyun")
	writeVersionedBundle(t, filepath.Join(decoy, "plugins", "sample"), "sample", "0.1.0")
	mustWrite(t, filepath.Join(decoy, "config.json"), "{}")
	setTestHome(t, base+"/link/../new")
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := Run(Config{Args: args, Stdout: &out, Stderr: io.Discard})
		return out.String(), err
	}
	if _, err := run("config", "profile", "set", "prod", "region", "chosen"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(decoy, "config.json")); err != nil || string(data) != "{}" {
		t.Errorf("unrelated configuration changed: %s, %v", data, err)
	}
	if value, err := run("config", "show"); err != nil || !strings.Contains(value, "chosen") {
		t.Errorf("stored settings: %s, %v", value, err)
	}
	if path, err := run("config", "path"); err != nil || abbreviateHomePath(strings.TrimSpace(path)) != "~/.ctyun/config.json" {
		t.Errorf("configuration path: %s, %v", path, err)
	}
	writeVersionedBundle(t, filepath.Join(selected, "plugins", "sample"), "sample", "0.2.0")
	if value, err := run("plugin", "list", "--output", "json"); err != nil || !strings.Contains(value, "0.2.0") {
		t.Errorf("plugin inventory: %s, %v", value, err)
	}
	var out bytes.Buffer
	if err := Run(Config{Args: []string{"plugin", "list", "--output", "json"}, PluginRoot: base + "/link/../new/.ctyun/plugins", Stdout: &out}); err != nil || !strings.Contains(out.String(), "0.2.0") {
		t.Errorf("explicit plugin inventory: %s, %v", out.String(), err)
	}
	if _, err := run("plugin", "remove", "sample", "--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(selected, "plugins", "sample")); !os.IsNotExist(err) {
		t.Errorf("selected plugin still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(decoy, "plugins", "sample")); err != nil {
		t.Errorf("unrelated plugin was removed: %v", err)
	}
}

// TestBlockedHome rejects a parent traversal through a regular file before
// either a configuration save or a plugin removal can change another directory.
func TestBlockedHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves parent segments before opening the path")
	}
	base := t.TempDir()
	setTestHome(t, base+"/file/..")
	mustWrite(t, filepath.Join(base, "file"), "not a directory")
	writeVersionedBundle(t, filepath.Join(base, ".ctyun", "plugins", "sample"), "sample", "0.1.0")
	// Give removal a separate config path so only the plugin store is inaccessible.
	for _, args := range [][]string{
		{"config", "set", "warn_deprecated", "false"},
		{"--config", filepath.Join(base, "other.json"), "plugin", "remove", "sample", "--yes"},
	} {
		if err := Run(Config{Args: args, Stdout: io.Discard, Stderr: io.Discard}); err == nil {
			t.Errorf("accepted inaccessible home for %q", args)
		}
	}
	if _, err := os.Stat(filepath.Join(base, ".ctyun", "config.json")); !os.IsNotExist(err) {
		t.Errorf("unexpected configuration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, ".ctyun", "plugins", "sample")); err != nil {
		t.Errorf("unrelated plugin was removed: %v", err)
	}
}

// TestHomePathPolicy checks which paths can be cleaned before opening them.
// A Unix path must retain its parent segments until directory links have been resolved.
func TestHomePathPolicy(t *testing.T) {
	host := runtimeGOOS
	t.Cleanup(func() { runtimeGOOS = host })
	base := filepath.ToSlash(t.TempDir())
	home := base + "/child/.."
	if err := os.Mkdir(base+"/child", 0700); err != nil {
		t.Fatal(err)
	}
	runtimeGOOS = "windows"
	if got := homeStatePath(home, "config.json"); got != filepath.Join(base, ".ctyun", "config.json") {
		t.Fatalf("Windows config path = %q", got)
	}
	runtimeGOOS = "linux"
	if got := homeStatePath(home, "config.json"); got != home+"/.ctyun/config.json" {
		t.Fatalf("Unix config path = %q", got)
	}
	physical, err := filepath.EvalSymlinks(filepath.FromSlash(base))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pluginRoot(home + "/plugins"); err != nil || got != filepath.Join(physical, "plugins") {
		t.Fatalf("resolved store = %q, %v", got, err)
	}
	blocked := base + "/absent/../plugins"
	err = Run(Config{Args: []string{"plugin", "list"}, PluginRoot: blocked, Stdout: io.Discard, Stderr: io.Discard})
	if !os.IsNotExist(err) {
		t.Fatalf("missing parent traversal: %v", err)
	}
}

// TestFirstConfigSaveCleansMovedDirectory checks that a failed save leaves no credential copy.
func TestFirstConfigSaveCleansMovedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can prevent moving a directory with an open file")
	}
	dir := filepath.Join(t.TempDir(), "settings")
	moved := dir + "-moved"
	original := writeConfigAt
	t.Cleanup(func() { writeConfigAt = original })
	writeConfigAt = func(file *os.File, data []byte, offset int64) (int, error) {
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		return original(file, data, offset)
	}
	err := writeConfigFile(filepath.Join(dir, "config.json"), coreconfig.Config{AccessKey: "sample"}, nil)
	if err == nil {
		t.Fatal("published config after its parent moved")
	}
	if entries, err := os.ReadDir(moved); err != nil || len(entries) != 0 {
		t.Fatalf("abandoned config files: %v, %v", entries, err)
	}
}

// TestFirstConfigSavePublishesOnlyCompletedData checks readers, partial write failures, and a competing creator.
func TestFirstConfigSavePublishesOnlyCompletedData(t *testing.T) {
	for _, outcome := range []string{"save", "partial write", "competing save"} {
		t.Run(outcome, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.json")
			realWrite := writeConfigAt
			t.Cleanup(func() { writeConfigAt = realWrite })
			writeConfigAt = func(file *os.File, data []byte, offset int64) (int, error) {
				writeConfigAt = realWrite
				raw, err := loadConfigBytes(nil, path)
				if err != nil || raw != nil {
					t.Errorf("reader before first publication: bytes=%q, err=%v", raw, err)
				}
				if outcome == "partial write" {
					n, err := realWrite(file, data[:4], offset)
					return n, errors.Join(err, io.ErrShortWrite)
				}
				if outcome == "competing save" {
					err := Run(Config{ConfigPath: path, Stdout: io.Discard, Args: []string{"config", "profile", "set", "winner", "region", "other"}})
					if err != nil {
						t.Errorf("competing creator: %v", err)
					}
				}
				return realWrite(file, data, offset)
			}
			err := Run(Config{ConfigPath: path, Stdout: io.Discard, Args: []string{"config", "profile", "set", "initial", "region", "first"}})
			switch outcome {
			case "partial write":
				if !errors.Is(err, io.ErrShortWrite) {
					t.Errorf("save error = %v, want short write", err)
				}
				entries, readErr := os.ReadDir(dir)
				if readErr != nil || len(entries) != 0 {
					t.Errorf("failed first save left files: %v, %v", entries, readErr)
				}
			case "competing save":
				if err == nil || !strings.Contains(err.Error(), errConfigChanged.Error()) {
					t.Errorf("stale first creation = %v, want conflict", err)
				}
				cfg := readConfigForTest(t, path)
				if len(cfg.Profiles) != 1 || cfg.Profiles["winner"].Region != "other" {
					t.Errorf("lost competing save: %#v", cfg.Profiles)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if cfg := readConfigForTest(t, path); cfg.Profiles["initial"].Region != "first" {
					t.Error("published config lacks the selected profile")
				}
			}
		})
	}
}

// TestFirstConfigSaveWithoutExclusiveRename checks no-overwrite publication on a filesystem using hard links.
func TestFirstConfigSaveWithoutExclusiveRename(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	oldMove := moveNewConfig
	t.Cleanup(func() { moveNewConfig = oldMove })
	moveNewConfig = func(string, string) error { return errors.ErrUnsupported }
	if err := writeConfigFile("settings.json", coreconfig.Config{}, nil); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, "settings.json", "concurrent")
	err := writeConfigFile("settings.json", coreconfig.Config{}, nil)
	if err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("concurrent creation = %v, want a conflict", err)
	}
	data, err := os.ReadFile("settings.json")
	if err != nil || string(data) != "concurrent" {
		t.Fatalf("concurrent file = %q, %v", data, err)
	}
}

// TestFirstConfigSaveTracksDanglingLinks checks that failure or retargeting preserves the selected symlink.
func TestFirstConfigSaveTracksDanglingLinks(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "settings.json")
	target := filepath.Join(dir, "target")
	if err := os.Symlink(filepath.Base(target), link); err != nil {
		t.Fatal(err)
	}
	oldWrite := writeConfigAt
	t.Cleanup(func() { writeConfigAt = oldWrite })
	writeConfigAt = func(*os.File, []byte, int64) (int, error) { return 0, io.ErrShortWrite }
	if err := writeConfigFile(link, coreconfig.Config{}, nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("failed first save: %v", err)
	}
	if actual, err := os.Readlink(link); err != nil || actual != filepath.Base(target) {
		t.Fatalf("selected link = %q, %v", actual, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("failed save published a target: %v", err)
	}
	mustWrite(t, target, "existing")
	if path := newConfigTarget(link); path != link {
		t.Fatalf("resolved an existing file for first publication: %q", path)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	writeConfigAt = func(file *os.File, data []byte, offset int64) (int, error) {
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, link); err != nil {
			t.Fatal(err)
		}
		return oldWrite(file, data, offset)
	}
	err := writeConfigFile(link, coreconfig.Config{}, nil)
	if err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("redirected first save = %v, want a conflict", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(link) {
		t.Fatalf("redirected creation left files: %v, %v", entries, err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-parent/target", link); err != nil {
		t.Fatal(err)
	}
	if err := writeConfigFile(link, coreconfig.Config{}, nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing target directory = %v", err)
	}
}

// TestConfigSetPreservesOriginalAfterPartialWrite simulates a disk filling during an update.
func TestConfigSetPreservesOriginalAfterPartialWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := `{"profiles":{"test":{"region":"before"}}}` + "\n"
	mustWrite(t, path, original)
	oldWrite := writeConfigAt
	t.Cleanup(func() { writeConfigAt = oldWrite })
	failure := errors.New("injected partial write")
	for _, limit := range []int{10, len(original) + 4} {
		writeConfigAt = func(file *os.File, data []byte, offset int64) (int, error) {
			writeConfigAt = oldWrite
			_, err := file.WriteAt(data[:limit], offset)
			return 0, errors.Join(err, failure)
		}
		var stdout bytes.Buffer
		err := Run(Config{ConfigPath: path, Stdout: &stdout, Args: []string{"config", "profile", "set", "test", "region", strings.Repeat("new", 30)}})
		if !errors.Is(err, failure) || stdout.Len() != 0 {
			t.Fatalf("config set after %d bytes = %v, stdout %q", limit, err, stdout.String())
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != original {
			t.Fatalf("config after %d bytes = %q, %v", limit, got, err)
		}
	}
}

// TestReplaceConfigContentsReportsRecoveryErrors retains both the save failure and any rollback failure.
func TestReplaceConfigContentsReportsRecoveryErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "config")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteAt([]byte("original"), 0); err != nil {
		t.Fatal(err)
	}
	oldWrite := writeConfigAt
	t.Cleanup(func() { writeConfigAt = oldWrite })
	restoreFailure := errors.New("restore failed")
	writeConfigAt = func(f *os.File, data []byte, offset int64) (int, error) {
		n, err := f.WriteAt(data, offset)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		writeConfigAt = func(*os.File, []byte, int64) (int, error) { return 0, restoreFailure }
		return n, nil
	}
	if err := replaceConfigContents(file, []byte("{}"), []byte("original")); !errors.Is(err, os.ErrClosed) || !errors.Is(err, restoreFailure) {
		t.Fatalf("failed truncate and restore = %v", err)
	}

}

// TestConfigSetRetainsFileIdentity verifies links, file permissions, and write protection.
func TestConfigSetRetainsFileIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes and unprivileged symlink creation")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	runConfigForTest(t, path, nil, "config", "profile", "set", "work", "region", "before")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("new config mode = %v, %v", info, err)
	}
	link := filepath.Join(dir, "selected.json")
	alias := filepath.Join(dir, "other.json")
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	runConfigForTest(t, link, nil, "config", "profile", "set", "work", "region", "ok")
	if readConfigForTest(t, alias).Profiles["work"].Region != "ok" {
		t.Fatal("hard link did not see the shorter config written via the symlink")
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	probe, openErr := os.OpenFile(link, os.O_RDWR, 0)
	if openErr == nil {
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
	}
	err = Run(Config{ConfigPath: link, Args: []string{"config", "profile", "set", "work", "region", "new"}})
	if (err == nil) != (openErr == nil) {
		t.Fatalf("config update through read-only link: %v; opening target for writing: %v", err, openErr)
	}
}

// TestConfigSetWritesOnlyConfiguredProfileValues checks that implicit defaults stay out of the saved file.
func TestConfigSetWritesOnlyConfiguredProfileValues(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	runConfigForTest(t, configPath, nil, "config", "set", "region", "bb9fdb42056f11eda1610242ac110002", "--profile", "huadong1")

	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "profiles": {
    "huadong1": {
      "region": "bb9fdb42056f11eda1610242ac110002"
    }
  }
}
`
	if string(raw) != want {
		t.Fatalf("config JSON =\n%s\nwant:\n%s", raw, want)
	}
}

// TestConfigMutationKeepsInterveningProfile rejects stale changes after another command succeeds during input.
func TestConfigMutationKeepsInterveningProfile(t *testing.T) {
	for _, args := range [][]string{{"config", "profile", "set-secret", "old", "ak", "--from-stdin"}, {"config", "reset"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			mustWrite(t, path, `{}`)
			input := configInputAction(func() {
				runConfigForTest(t, path, nil, "config", "profile", "set", "other", "region", "new")
			})
			err := Run(Config{Args: args, ConfigPath: path, Stdin: &input, Stdout: io.Discard, Stderr: io.Discard})
			if err == nil || !strings.Contains(err.Error(), "error.config_changed") {
				t.Fatalf("stale mutation returned %v", err)
			}
			if profile := readConfigForTest(t, path).Profiles["other"]; profile.Region != "new" {
				t.Fatalf("independent profile was lost: %#v", profile)
			}
		})
	}
}

// configInputAction runs one concurrent command after the first command has loaded its configuration.
type configInputAction func()

// Read supplies input and EOF after the intervening change has completed.
func (action *configInputAction) Read(p []byte) (int, error) {
	(*action)()
	return copy(p, "yes\n"), io.EOF
}

// TestConfigLocksProtectAliasesAndReleaseOnClose checks shared reads, write contention,
// dangling-link creation, and conflicts through different names for the same config.
func TestConfigLocksProtectAliasesAndReleaseOnClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	alias := filepath.Join(dir, "alias.json")
	mustWrite(t, path, "{}")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	checkContended := func(file *os.File) error {
		if _, err := loadConfigBytes(nil, alias); err != nil {
			t.Fatal(err)
		}
		if err := writeConfigFile(alias, coreconfig.Config{}, []byte("{}")); err == nil || err.Error() != errConfigChanged.Error() {
			t.Fatalf("write through an alias with a shared lock: %v", err)
		}
		return nil
	}
	if err := withLockedConfig(path, os.O_RDONLY, false, checkContended); err != nil {
		t.Fatal(err)
	}
	if err := writeConfigFile(alias, coreconfig.Config{}, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	link := filepath.Join(dir, "link.json")
	missing := filepath.Join(dir, "new.json")
	if err := os.Symlink(filepath.Base(missing), link); err != nil {
		t.Fatal(err)
	}
	if err := writeConfigFile(link, coreconfig.Config{}, nil); err != nil {
		t.Fatalf("write through dangling link: %v", err)
	}
	if err := writeConfigFile(link, coreconfig.Config{}, nil); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("stale creation through a link: %v", err)
	}
}

// TestConfigSnapshotChecksFileIdentity rejects a closed handle and a path redirected to identical bytes.
func TestConfigSnapshotChecksFileIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	other := filepath.Join(dir, "other.json")
	mustWrite(t, path, "{}")
	mustWrite(t, other, "{}")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkConfigSnapshot(file, other, []byte("{}")); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("replaced config path: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	// Windows can report an invalid handle instead of os.ErrClosed.
	_, statErr := file.Stat()
	if _, err := checkConfigSnapshot(file, path, []byte("{}")); err == nil || !errors.Is(err, errors.Unwrap(statErr)) {
		t.Fatalf("closed config handle: %v", err)
	}
	err = withConfigHandleLock(file, false, func(closed *os.File) error {
		_, statErr := closed.Stat()
		return statErr
	})
	if err == nil {
		t.Fatal("locked a closed file")
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := checkConfigSnapshot(writer, path, []byte("{}"))
	if err := writer.Close(); err != nil || readErr == nil || readErr.Error() == errConfigChanged.Error() {
		t.Fatalf("write-only snapshot: read = %v, close = %v", readErr, err)
	}
}

// TestResetKeepsChangesDuringBackup checks path removal, empty-file creation, and
// an external edit made after a successful backup and before removal.
func TestResetKeepsChangesDuringBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	reset := func(expected []byte) error {
		return runConfigReset(io.Discard, io.Discard, nil, expected, path, globalOptions{Yes: true})
	}
	if err := writeConfigFile(path, coreconfig.Config{}, []byte("{}")); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("write after reset: %v", err)
	}
	if err := reset([]byte("{}")); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("concurrently removed config: %v", err)
	}
	mustWrite(t, path, "")
	if err := reset(nil); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("new empty config: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Fatalf("new empty config changed: %v %v", info, err)
	}
	oldBackup := writeConfigBackup
	t.Cleanup(func() { writeConfigBackup = oldBackup })
	writeConfigBackup = func(file *os.File, data []byte) error {
		return errors.Join(io.ErrShortWrite, file.Close())
	}
	if err := reset([]byte{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("failed reset backup: %v", err)
	}
	writeConfigBackup = func(file *os.File, data []byte) error {
		mustWrite(t, path, "{}")
		return oldBackup(file, data)
	}
	if err := reset([]byte{}); err == nil || err.Error() != errConfigChanged.Error() {
		t.Fatalf("edit during backup: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "{}" {
		t.Fatalf("edited file = %q, %v", raw, err)
	}
}

// TestResetPublishesOnlyCompleteBackups protects an independent backup made while
// a reset is writing its copy, even if the write subsequently fails.
func TestResetPublishesOnlyCompleteBackups(t *testing.T) {
	for _, outcome := range []string{"success", "write failure"} {
		t.Run(outcome, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			const original = "{\"profiles\":{}}\n"
			mustWrite(t, path, original)
			write := writeConfigBackup
			t.Cleanup(func() { writeConfigBackup = write })
			writeConfigBackup = func(file *os.File, data []byte) error {
				if _, err := os.Lstat(path + ".bak"); !os.IsNotExist(err) {
					t.Errorf("backup visible before the write completed: %v", err)
				}
				if err := write(file, data); err != nil {
					return err
				}
				other := filepath.Join(dir, "other")
				mustWrite(t, other, "independent")
				if err := os.Rename(other, path+".bak"); err != nil {
					t.Fatal(err)
				}
				if outcome == "write failure" {
					return io.ErrShortWrite
				}
				return nil
			}
			var stdout bytes.Buffer
			err := runConfigReset(&stdout, io.Discard, nil, []byte(original), path, globalOptions{Yes: true, Language: "en-GB"})
			if data, readErr := os.ReadFile(path + ".bak"); readErr != nil || string(data) != "independent" {
				t.Errorf("other writer's backup = %q, %v", data, readErr)
			}
			saved := path + ".bak.2"
			if outcome == "write failure" {
				if !errors.Is(err, io.ErrShortWrite) || stdout.Len() != 0 {
					t.Errorf("failed reset = %v, output = %q", err, stdout.String())
				}
				saved = path
			} else if err != nil || !strings.Contains(stdout.String(), "config.json.bak.2") {
				t.Errorf("successful reset = %v, output = %q", err, stdout.String())
			}
			if data, readErr := os.ReadFile(saved); readErr != nil || string(data) != original {
				t.Errorf("original contents at %q = %q, %v", saved, data, readErr)
			}
			if entries, readErr := os.ReadDir(dir); readErr != nil || len(entries) != 2 {
				t.Errorf("files remaining after reset: %v, %v", entries, readErr)
			}
		})
	}
}

// TestResetChecksPublication keeps the source when publishing a backup fails
// or either name changes immediately before the source would be removed.
func TestResetChecksPublication(t *testing.T) {
	for _, change := range []string{"failure", "source", "backup", "truncation", "edit source", "edit backup"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			mustWrite(t, path, "{}")
			move := moveNewConfig
			t.Cleanup(func() { moveNewConfig = move })
			moveNewConfig = func(from, to string) error {
				if change == "failure" {
					return os.ErrPermission
				}
				if err := move(from, to); err != nil {
					return err
				}
				switch change {
				case "truncation":
					return os.Truncate(to, 0)
				case "edit source", "edit backup":
					if change == "edit source" {
						to = path
					}
					mustWrite(t, to, "[]")
					earlier := time.Unix(1700000000, 0)
					return os.Chtimes(to, earlier, earlier)
				}
				other := filepath.Join(dir, "other")
				mustWrite(t, other, "[]")
				if change == "source" {
					if err := os.Rename(path, filepath.Join(dir, "moved")); err != nil {
						return err
					}
					to = path
				}
				return os.Rename(other, to)
			}
			var stdout bytes.Buffer
			err := runConfigReset(&stdout, io.Discard, nil, []byte("{}"), path, globalOptions{Yes: true})
			if change == "failure" {
				if !errors.Is(err, os.ErrPermission) {
					t.Errorf("publication failure = %v", err)
				}
			} else if cause, ok := errors.AsType[diagnostic.Error](err); !ok || cause.Key != "error.config_changed" {
				t.Errorf("publication conflict = %v", err)
			}
			if stdout.Len() != 0 {
				t.Errorf("unexpected success message: %q", stdout.String())
			}
			want := "{}"
			if change == "source" || change == "edit source" {
				want = "[]"
			}
			if data, readErr := os.ReadFile(path); readErr != nil || string(data) != want {
				t.Errorf("configuration after conflict = %q, %v", data, readErr)
			}
		})
	}
}

// TestResetRejectsMissingCopy checks that a lost temporary file leaves the source intact.
func TestResetRejectsMissingCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	mustWrite(t, path, "{}")
	write := writeConfigBackup
	t.Cleanup(func() { writeConfigBackup = write })
	writeConfigBackup = func(file *os.File, data []byte) error {
		if err := write(file, data); err != nil {
			return err
		}
		return os.Remove(file.Name())
	}
	err := runConfigReset(io.Discard, io.Discard, nil, []byte("{}"), path, globalOptions{Yes: true})
	if cause, ok := errors.AsType[diagnostic.Error](err); !ok || cause.Key != "error.config_changed" {
		t.Fatalf("missing backup = %v", err)
	}
	if data, readErr := os.ReadFile(path); readErr != nil || string(data) != "{}" {
		t.Fatalf("configuration after lost temporary file = %q, %v", data, readErr)
	}
}

// TestResetRejectsReplacedCopy checks that a same-size replacement remains
// at the temporary path and is never published as the user's backup.
func TestResetRejectsReplacedCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	other := filepath.Join(dir, "other")
	mustWrite(t, path, "{}")
	mustWrite(t, other, "[]")
	var temporary string
	write := writeConfigBackup
	t.Cleanup(func() { writeConfigBackup = write })
	writeConfigBackup = func(file *os.File, data []byte) error {
		if err := write(file, data); err != nil {
			return err
		}
		temporary = file.Name()
		return os.Rename(other, temporary)
	}
	var stdout bytes.Buffer
	err := runConfigReset(&stdout, io.Discard, nil, []byte("{}"), path, globalOptions{Yes: true})
	if cause, ok := errors.AsType[diagnostic.Error](err); !ok || cause.Key != "error.config_changed" || stdout.Len() != 0 {
		t.Fatalf("reset after replacement = %v, output = %q", err, stdout.String())
	}
	if _, err := os.Lstat(path + ".bak"); !os.IsNotExist(err) {
		t.Errorf("published the replacement as a backup: %v", err)
	}
	for name, want := range map[string]string{path: "{}", temporary: "[]"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Errorf("contents of %q after conflict = %q, %v", name, data, err)
		}
	}
}

// TestResetChecksBackupNames checks collisions both before and during publication.
func TestResetChecksBackupNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	mustWrite(t, path, "{}")
	if err := os.Mkdir(path+".bak", 0700); err != nil {
		t.Fatal(err)
	}
	move := moveNewConfig
	t.Cleanup(func() { moveNewConfig = move })
	moveNewConfig = func(from, to string) error {
		if to == path+".bak.2" {
			mustWrite(t, to, "other")
		}
		return move(from, to)
	}
	if err := runConfigReset(io.Discard, io.Discard, nil, []byte("{}"), path, globalOptions{Yes: true}); err != nil {
		t.Fatal(err)
	}
	for suffix, want := range map[string]string{".bak.2": "other", ".bak.3": "{}"} {
		if data, err := os.ReadFile(path + suffix); err != nil || string(data) != want {
			t.Errorf("backup %q = %q, %v", suffix, data, err)
		}
	}
}

// TestResetRejectsOversizedBackupName keeps a readable configuration when its
// name already uses all the space available for a filename.
func TestResetRejectsOversizedBackupName(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("x", 255))
	mustWrite(t, path, "{}")
	if err := runConfigReset(io.Discard, io.Discard, nil, []byte("{}"), path, globalOptions{Yes: true}); err == nil {
		t.Fatal("accepted a backup name longer than the filesystem limit")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{}" {
		t.Fatalf("configuration after failed backup = %q, %v", data, err)
	}
}
