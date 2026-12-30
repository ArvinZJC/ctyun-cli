/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/distribution"
)

// TestRuntimePluginColumnsUseMessageCatalog keeps runtime table labels outside help-only copy.
func TestRuntimePluginColumnsUseMessageCatalog(t *testing.T) {
	for _, language := range []string{"en-US", "en-GB", "zh-CN"} {
		for _, column := range availablePluginColumns(language) {
			key := "plugin.column." + column.Key
			if _, exists := helpCatalog[key]; exists {
				t.Fatalf("runtime table label %q is in helpCatalog", key)
			}
			if got := messageText(key, language); got == key || got != column.Label {
				t.Fatalf("runtime label %q = %q, table label = %q", key, got, column.Label)
			}
		}
	}
}

// TestRedirectDiagnosticLocalizesThroughHTTPWrapper covers the error wrapping used by net/http.
func TestRedirectDiagnosticLocalizesThroughHTTPWrapper(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://example.test", Err: distribution.ErrUnsafeRedirect}
	if got := localizedError(err, "zh-CN"); got != "HTTP 重定向不安全或次数过多" {
		t.Fatalf("redirect error = %q, want localized safety diagnostic", got)
	}
}

// TestRuntimeMessagesQuoteUserValues prevents names and paths from creating misleading output lines.
func TestRuntimeMessagesQuoteUserValues(t *testing.T) {
	value := "name\n\"with quotes\""
	quoted := fmt.Sprintf("%q", value)
	for _, language := range []string{"en-US", "en-GB", "zh-CN"} {
		for _, key := range []string{"config.active_profile", "config.profile_reset", "config.reset", "error.plugin_root_not_directory", "error.plugin_not_installed"} {
			got := messagef(key, language, value)
			if !strings.Contains(got, quoted) || strings.Contains(got, "\n") {
				t.Errorf("%s %s did not quote the user value: %q", language, key, got)
			}
		}
		for _, key := range []string{"warning.config_credentials", "warning.deprecated_command"} {
			got := messageText(key, language)
			if !strings.Contains(got, "\n  ctyun config set ") {
				t.Errorf("%s %s does not put its suggested command on a separate line", language, key)
			}
		}
	}
}

// TestInvalidPluginDiagnostics checks the same broken metadata during installed
// plugin discovery and lint. Both should identify the visible command.
func TestInvalidPluginDiagnostics(t *testing.T) {
	disableDevelopmentBundledPluginsForTest(t)
	conditional := func(rule string) string {
		return fmt.Sprintf(`{"commands":[{
			"id":"private.command", "path":["sample-network","subnet","list"],
			"table":"sample-network.subnet.list", "operation":"v4.sample-network.subnet.list",
			"parameters":[{"name":"mode","flag":"mode","target":"mode"}],
			"conditional_requirements":[%s]
		}]}`, rule)
	}
	statusRule := func(code, path string) string {
		return fmt.Sprintf(`{"operations":{"v4.sample-network.subnet.list":{
			"method":"GET", "path":"/v1/subnets", "accepted_statuses":[{"code":%q,"required_path":%q}]
		}}}`, code, path)
	}
	for _, tc := range []struct {
		name, file, data, english, chinese string
	}{
		{"missing operation", "apis.json", `{"operations":{}}`, "missing operation", "操作不存在"},
		{"missing table", "tables.json", `{"tables":{}}`, "missing table", "表格不存在"},
		{"empty table", "tables.json", `{"tables":{"sample-network.subnet.list":{"row_path":"items"}}}`, "no columns", "未定义列"},
		{"missing parameter", "commands.json", conditional(`{"when":{},"required":["mode"]}`), "no parameter", "未指定参数"},
		{"invalid option name", "commands.json", strings.Replace(conditional(`{"when":{"always":true},"required":["mode"]}`), `"flag":"mode"`, `"flag":"mode=x"`, 1), `option "--mode=x" contains`, `选项 "--mode=x" 包含`},
		{"unreachable command", "commands.json", `{"commands":[
			{"id":"private.fallback","path":["sample-network","subnet","{id}"],"table":"sample-network.subnet.list"},
			{"id":"private.command","path":["sample-network","subnet","list"],"table":"sample-network.subnet.list"}
		]}`, `"sample-network subnet {id}" already matches`, `先声明的命令 "sample-network subnet {id}"`},
		{"reserved command", "commands.json", `{"commands":[{"id":"private.command","path":["config","sample-network","subnet","list"]}]}`, `built-in command "config"`, `内置命令 "config"`},
		{"unknown parameter", "commands.json", conditional(`{"when":{"parameter":"unknown","equals":"x"},"required":["mode"]}`), `unknown parameter "unknown"`, `未知参数 "unknown"`},
		{"missing match", "commands.json", conditional(`{"when":{"parameter":"mode"},"required":["mode"]}`), "equals or in", "equals 或 in"},
		{"duplicate match", "commands.json", conditional(`{"when":{"parameter":"mode","equals":"x","in":["y"]},"required":["mode"]}`), "both equals and in", "同时指定了 equals 和 in"},
		{"mixed modes", "commands.json", conditional(`{"when":{"always":true,"parameter":"mode"},"required":["mode"]}`), "mixes condition modes", "混用了条件模式"},
		{"missing requirement", "commands.json", conditional(`{"when":{"always":true}}`), "no required parameters", "未指定必填参数"},
		{"unknown requirement", "commands.json", conditional(`{"when":{"parameter":"mode","equals":"x"},"any_of":["unknown"]}`), `unknown parameter "unknown"`, `未知参数 "unknown"`},
		{"unsupported code", "apis.json", statusRule("901", "returnObj.items"), `status "901"`, `状态码 "901"`},
		{"invalid result path", "apis.json", statusRule("900", "error"), `path "error"`, `路径 "error"`},
		{"status as result", "apis.json", statusRule("900", "statusCode"), `path "statusCode"`, `路径 "statusCode"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "sample-network")
			writeSyntheticNetworkBundle(t, dir)
			mustWrite(t, filepath.Join(dir, tc.file), tc.data)
			for language, want := range map[string]string{"en-GB": tc.english, "en-US": tc.english, "zh-CN": tc.chinese} {
				for _, args := range [][]string{{"plugin", "list"}, {"plugin", "lint", dir}} {
					var stdout, stderr bytes.Buffer
					code := Execute(Config{Args: append([]string{"--lang", language}, args...), PluginRoot: root, Stdout: &stdout, Stderr: &stderr})
					got := stderr.String()
					if code != 1 || stdout.Len() != 0 || !strings.Contains(got, want) || !strings.Contains(got, "sample-network subnet list") {
						t.Errorf("%s %v: exit %d, stdout %q, stderr %q, want %q and the command path", language, args, code, stdout.String(), got, want)
					}
					for _, forbidden := range []string{"%!", "error.", "private.command", "sample-network.subnet.list"} {
						if strings.Contains(got, forbidden) {
							t.Errorf("unexpected %q in %q", forbidden, got)
						}
					}
				}
			}
		})
	}
}

// TestUnboundPluginDiagnostics avoids blaming an unrelated command when no
// command refers to the faulty definition or a waiter names an unknown command.
func TestUnboundPluginDiagnostics(t *testing.T) {
	disableDevelopmentBundledPluginsForTest(t)
	for _, tc := range []struct {
		file, data, subject string
	}{
		{"apis.json", `{"operations":{"private.operation":{"method":"GET"}}}`, "apis.json"},
		{"tables.json", `{"tables":{"private.table":{"row_path":"items"}}}`, "tables.json"},
		{"waiters.json", `{"waiters":{"ready":{"commands":["private.command"],"path":"state","success":"done"}}}`, "ready"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "sample-network")
			writeSyntheticNetworkBundle(t, dir)
			mustWrite(t, filepath.Join(dir, tc.file), tc.data)
			var stderr bytes.Buffer
			code := Execute(Config{Args: []string{"--lang", "en-GB", "plugin", "list"}, PluginRoot: root, Stdout: io.Discard, Stderr: &stderr})
			got := stderr.String()
			if code != 1 || !strings.Contains(got, tc.subject) || strings.Contains(got, "private.") || strings.Contains(got, "sample-network subnet list") {
				t.Fatalf("exit %d, stderr %q, want a reference to %q", code, got, tc.subject)
			}
		})
	}
}
