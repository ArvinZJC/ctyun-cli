/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/cli"
	"github.com/ArvinZJC/ctyun-cli/internal/client"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/testenv"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestMain isolates the developer's settings and runs beside the nearest
// plugins directory. This also works for fixture trees without go.mod and
// for builds where -trimpath removes the CLI's source paths.
func TestMain(m *testing.M) {
	plugins, err := findRepoPath("plugins")
	if err == nil {
		if err := os.Chdir(filepath.Dir(plugins)); err != nil {
			panic(err)
		}
	} else if !os.IsNotExist(err) {
		panic(err)
	}
	os.Exit(testenv.Run(m.Run))
}

// TestRepoPluginsLoadAndRunOfflineFixtures verifies that every repository
// plugin can load and render its fixture-backed commands through the CLI.
func TestRepoPluginsLoadAndRunOfflineFixtures(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		if len(bundle.Commands.Commands) == 0 {
			t.Fatalf("plugin %s has no commands", bundle.Manifest.Name)
		}

		t.Run(bundle.Manifest.Name, func(t *testing.T) {
			workspace := t.TempDir()
			bundlePath := filepath.Join(workspace, "plugins", bundle.Manifest.Name)
			if err := os.CopyFS(bundlePath, os.DirFS(pluginDir)); err != nil {
				t.Fatalf("copy fixture bundle: %v", err)
			}
			// Each fixture exercises its distributed bundle without repeatedly
			// parsing every unrelated product in the repository.
			t.Chdir(workspace)
			runBundleOfflineFixtures(t, bundle)
		})
	}
}

// runBundleOfflineFixtures executes every captured response through the public
// command engine with the selected bundle available for development discovery.
func runBundleOfflineFixtures(t *testing.T, bundle plugin.Bundle) {
	t.Helper()
	for _, command := range bundle.Commands.Commands {
		if command.FixtureResponse == "" {
			continue
		}
		t.Run(command.ID, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := []string{"--lang", "en-US", "--table", "plain"}
			if plugin.BinaryOnly(bundle.APIs.Operations[command.Operation]) {
				args = []string{"--lang", "en-US", "--output", "raw"}
			}
			if command.Dangerous.Confirm != "" {
				args = append(args, "--yes")
			}
			args = append(args, commandSmokeArgs(t, command)...)
			args = append(args, "--offline")
			if err := cli.Run(cli.Config{
				Args:       args,
				Stdout:     &stdout,
				Stderr:     &stderr,
				PluginRoot: t.TempDir(),
			}); err != nil {
				t.Fatalf("offline command %q returned error: %v\nstderr:\n%s", strings.Join(args, " "), err, stderr.String())
			}
			if strings.TrimSpace(stdout.String()) == "" {
				t.Fatalf("offline command %q produced empty output", strings.Join(args, " "))
			}
		})
	}
}

// TestRepoPluginExamplesMatchCommandDeclarations verifies that every promoted
// generated example is a structurally executable instance of its visible
// command. Curated examples with core-global options are covered by CLI smoke.
func TestRepoPluginExamplesMatchCommandDeclarations(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		if bundle.Manifest.Quality == "curated" {
			continue
		}
		for _, command := range bundle.Commands.Commands {
			if len(command.Examples) == 0 && commandNeedsPublishedExample(command) {
				t.Errorf("plugin %s command %s has no example", bundle.Manifest.Name, command.ID)
				continue
			}
			for _, example := range command.Examples {
				if err := plugin.ValidateCommandExample(command, example); err != nil {
					t.Errorf("plugin %s command %s example %q: %v", bundle.Manifest.Name, command.ID, example, err)
				}
			}
		}
	}
}

// TestInlineJSONOptionExamples checks the JSON shown in Chinese option help
// separately from the complete command examples. Some form fields accept
// arbitrary text locally but require a serialised JSON object at the service.
func TestInlineJSONOptionExamples(t *testing.T) {
	for _, tc := range []struct{ product, flag, open, close string }{
		{"api-gateway", "", "{", "}"},
		{"cce", "taints", "[", "]"},
		{"rds-mysql", "group-white-list", "[", "]"},
		{"sdwan", "edge-ids", "[", "]"},
	} {
		t.Run(tc.product, func(t *testing.T) {
			bundle, err := plugin.LoadBundle(repoPath(t, "plugins/"+tc.product), version.Version)
			if err != nil {
				t.Fatal(err)
			}
			checked := 0
			for _, command := range bundle.Commands.Commands {
				for _, param := range command.Parameters {
					if tc.flag != "" && param.Flag != tc.flag {
						continue
					}
					text := bundle.I18N["zh-CN"]["parameter."+command.ID+"."+param.Name+".description"]
					start := strings.Index(text, tc.open)
					if start < 0 {
						continue
					}
					checked++
					end := strings.LastIndex(text, tc.close)
					if end < start || !json.Valid([]byte(text[start:end+1])) {
						t.Errorf("%s --%s shows invalid JSON", command.ID, param.Flag)
						continue
					}
					if _, err := plugin.ParseParameterValue(param, text[start:end+1]); err != nil {
						t.Errorf("%s --%s rejects its example: %v", command.ID, param.Flag, err)
					}
				}
			}
			if checked == 0 {
				t.Error("no inline JSON examples checked")
			}
		})
	}
}

// TestRepoPluginExamplesAddInformation rejects examples that only repeat the
// visible command path already rendered by Usage.
func TestRepoPluginExamplesAddInformation(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		for _, command := range bundle.Commands.Commands {
			bare := "ctyun " + strings.Join(command.Path, " ")
			for _, example := range command.Examples {
				if strings.TrimSpace(example) == bare {
					t.Errorf("plugin %s command %s has redundant bare example %q", bundle.Manifest.Name, command.ID, example)
				}
			}
		}
	}
}

// TestRepoPluginCommandOptionsDoNotShadowGlobalOptions rejects command flags
// that the shared global parser would consume before plugin dispatch.
func TestRepoPluginCommandOptionsDoNotShadowGlobalOptions(t *testing.T) {
	var stdout bytes.Buffer
	if err := cli.Run(cli.Config{Args: []string{"--lang", "en-US", "help"}, Stdout: &stdout, PluginRoot: t.TempDir()}); err != nil {
		t.Fatalf("render global help: %v", err)
	}
	global := globalLongOptionsFromHelp(stdout.String())
	if len(global) == 0 {
		t.Fatal("global help exposed no long options")
	}

	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		for _, command := range bundle.Commands.Commands {
			for _, parameter := range command.Parameters {
				if global["--"+parameter.Flag] {
					t.Errorf("plugin %s command %s option --%s shadows a global option", bundle.Manifest.Name, strings.Join(command.Path, " "), parameter.Flag)
				}
			}
		}
	}
}

// globalLongOptionsFromHelp extracts the shared long-option spellings from
// rendered CLI help so release checks do not maintain a parallel declaration.
func globalLongOptionsFromHelp(help string) map[string]bool {
	options := make(map[string]bool)
	for field := range strings.FieldsSeq(help) {
		field = strings.TrimRight(field, ",")
		if strings.HasPrefix(field, "--") {
			options[strings.SplitN(field, "<", 2)[0]] = true
		}
	}
	return options
}

// TestRegionPluginCoversResourcePoolAPIs keeps the region plugin aligned with
// the ECS public resource-pool APIs that use /v4/region paths.
func TestRegionPluginCoversResourcePoolAPIs(t *testing.T) {
	bundle, err := plugin.LoadBundle(repoPath(t, filepath.Join("plugins", "region")), version.Version)
	if err != nil {
		t.Fatalf("load region plugin: %v", err)
	}

	operations := make(map[string]bool, len(bundle.APIs.Operations))
	for id := range bundle.APIs.Operations {
		operations[id] = true
	}
	commands := make(map[string]bool, len(bundle.Commands.Commands))
	for _, command := range bundle.Commands.Commands {
		commands[command.ID] = true
	}

	for _, expected := range []struct {
		command   string
		operation string
	}{
		{command: "region.list", operation: "v4.region.list"},
		{command: "region.show", operation: "v4.region.show"},
		{command: "region.zone.list", operation: "v4.region.zone.list"},
		{command: "region.product.show", operation: "v4.region.product.show"},
		{command: "region.demand.check", operation: "v4.region.demand.check"},
		{command: "region.resource.show", operation: "v4.region.resource.show"},
		{command: "region.quota.show", operation: "v4.region.quota.show"},
	} {
		if !commands[expected.command] {
			t.Fatalf("region plugin missing command %s", expected.command)
		}
		if !operations[expected.operation] {
			t.Fatalf("region plugin missing operation %s", expected.operation)
		}
	}
}

// TestRegionPluginCoversDocumentedSummaryObjects keeps wide single-object
// region tables complete by exposing documented top-level response objects as
// selectable fields while default_columns can keep the normal view compact.
func TestRegionPluginCoversDocumentedSummaryObjects(t *testing.T) {
	bundle, err := plugin.LoadBundle(repoPath(t, filepath.Join("plugins", "region")), version.Version)
	if err != nil {
		t.Fatalf("load region plugin: %v", err)
	}

	assertTableKeys(t, bundle.Tables.Tables["region.product.show"], []string{
		"ebs", "ecs", "pm", "image", "monitor", "oss", "paas", "saas", "caas", "hpc", "sdwan", "order", "lb",
		"scaling", "eip", "sfs", "dec", "ch", "vpc", "cnssl", "security_safe", "rds", "kms", "acl", "cda", "efs", "other", "az_list",
	})
	assertTableKeys(t, bundle.Tables.Tables["region.resource.show"], []string{
		"vm", "volume", "volume_snapshot", "vpc", "public_ip", "bms", "nat", "disk_backup", "vm_group", "snapshot", "acl_list",
		"ip_pool", "image", "lb_listener", "loadbalancer", "os_backup", "traffic_mirror_flow", "traffic_mirror_filter", "cbr", "cert", "cbr_vbs",
	})
	assertTableKeys(t, bundle.Tables.Tables["region.quota.show"], []string{"quotas", "global_quota"})
}

// TestRegionPluginUsesReadableFieldSummaries protects the default single-row
// views from regressing to long object cells while keeping object selectors
// available through explicit --cols.
func TestRegionPluginUsesReadableFieldSummaries(t *testing.T) {
	bundle, err := plugin.LoadBundle(repoPath(t, filepath.Join("plugins", "region")), version.Version)
	if err != nil {
		t.Fatalf("load region plugin: %v", err)
	}

	product := bundle.Tables.Tables["region.product.show"]
	assertTableDefaultKeys(t, product, []string{
		"ecs_flavor_types",
		"ebs_storage_types",
		"ebs_share",
		"ebs_auto_snapshot_policy",
		"monitor_available",
		"paas_pay_as_you_go",
		"paas_upgrade",
		"az_names",
	})
	for _, key := range []string{"ecs", "ebs", "monitor", "az_list"} {
		if slices.Contains(product.DefaultColumns, key) {
			t.Fatalf("product default columns include long object selector %s", key)
		}
	}

	resource := bundle.Tables.Tables["region.resource.show"]
	assertTableColumnLabel(t, resource, "cbr", "Cloud Backup (CBR) Summary")
	assertTableColumnLabel(t, resource, "cbr_vbs", "Volume Backup (VBS) Summary")
	assertTableColumnLabel(t, resource, "ecs_backup_total", "Cloud Backup (CBR) Total")
	assertTableColumnLabel(t, resource, "ip_pool", "Shared Bandwidth Summary")
	assertTableColumnLabel(t, resource, "ip_pool_total", "Shared Bandwidth Total")
	assertUniqueTableLabels(t, resource)
}

// TestJobPluginUsesProfileRegionAndReadableColumns keeps the generic Job
// command aligned with profile-scoped region handling while avoiding raw
// response-object selectors as table columns.
func TestJobPluginUsesProfileRegionAndReadableColumns(t *testing.T) {
	bundle, err := plugin.LoadBundle(repoPath(t, filepath.Join("plugins", "job")), version.Version)
	if err != nil {
		t.Fatalf("load job plugin: %v", err)
	}

	command, ok := plugin.FindCommand(bundle, []string{"job", "info", "job-demo-1"})
	if !ok {
		t.Fatal("job info command does not accept job_id argument")
	}
	if !slices.Equal(command.Path, []string{"job", "info", "{job_id}"}) {
		t.Fatalf("job command path = %#v", command.Path)
	}
	if len(command.Parameters) != 1 || command.Parameters[0].Name != "region" || command.Parameters[0].Flag != "region" || command.Parameters[0].Target != "regionID" || command.Parameters[0].Required {
		t.Fatalf("job region option = %#v", command.Parameters)
	}
	operation := bundle.APIs.Operations[command.Operation]
	if operation.Query["regionID"] != "$profile.region" || operation.Query["jobID"] != "$arg.job_id" {
		t.Fatalf("job query bindings = %#v", operation.Query)
	}

	table := bundle.Tables.Tables[command.Table]
	assertTableKeys(t, table, []string{"job_id", "status", "job_status", "resource_id", "task_name"})
	for _, column := range table.Columns {
		if column.Key == "fields" || column.Path == "fields" || column.Labels["en-US"] == "Fields" {
			t.Fatalf("job table exposes raw fields object: %#v", column)
		}
	}
}

// TestProfileRegionOperationsExposeRegionOption keeps generated API plugins
// consistent: profile-sourced regionID can come from config, or from a visible
// optional --region command override when profiles are not configured.
func TestProfileRegionOperationsExposeRegionOption(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		for _, command := range bundle.Commands.Commands {
			operation, ok := bundle.APIs.Operations[command.Operation]
			if !ok {
				continue
			}
			for _, target := range profileRegionTargets(operation) {
				if !commandHasOptionalRegionOption(command, target) {
					t.Fatalf("%s command %s maps %s from profile region but does not expose optional --region", bundle.Manifest.Name, command.ID, target)
				}
			}
		}
	}
}

// TestRegionArgumentCommandsDoNotAlsoExposeRegionOption keeps the command
// surface unambiguous: commands with a region_id argument can fall back to the
// active profile, but they must not also expose a duplicate --region option.
func TestRegionArgumentCommandsDoNotAlsoExposeRegionOption(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		bundle, err := plugin.LoadBundle(pluginDir, version.Version)
		if err != nil {
			t.Fatalf("load plugin %s: %v", filepath.Base(pluginDir), err)
		}
		for _, command := range bundle.Commands.Commands {
			if !commandPathHasArgument(command, "region_id") {
				continue
			}
			if commandHasOptionalRegionOption(command, "regionID") {
				t.Fatalf("%s command %s exposes both {region_id} and --region", bundle.Manifest.Name, command.ID)
			}
		}
	}
}

// assertTableKeys checks that table exposes all stable keys.
func assertTableKeys(t *testing.T, table plugin.Table, keys []string) {
	t.Helper()
	seen := make(map[string]bool, len(table.Columns))
	for _, column := range table.Columns {
		seen[column.Key] = true
	}
	for _, key := range keys {
		if !seen[key] {
			t.Fatalf("table missing documented key %s", key)
		}
	}
}

// assertTableDefaultKeys checks a table's exact default selector order.
func assertTableDefaultKeys(t *testing.T, table plugin.Table, keys []string) {
	t.Helper()
	if !slices.Equal(table.DefaultColumns, keys) {
		t.Fatalf("default columns = %#v, want %#v", table.DefaultColumns, keys)
	}
}

// assertTableColumnLabel checks the English label for a table selector.
func assertTableColumnLabel(t *testing.T, table plugin.Table, key, label string) {
	t.Helper()
	for _, column := range table.Columns {
		if column.Key == key {
			if got := column.Labels["en-US"]; got != label {
				t.Fatalf("label for %s = %q, want %q", key, got, label)
			}
			return
		}
	}
	t.Fatalf("table missing key %s", key)
}

// assertUniqueTableLabels checks that visible English labels are not ambiguous.
func assertUniqueTableLabels(t *testing.T, table plugin.Table) {
	t.Helper()
	seen := map[string]string{}
	for _, column := range table.Columns {
		label := column.Labels["en-US"]
		if previous := seen[label]; previous != "" {
			t.Fatalf("duplicate label %q for %s and %s", label, previous, column.Key)
		}
		seen[label] = column.Key
	}
}

// profileRegionTargets returns request fields sourced from profile region.
func profileRegionTargets(operation plugin.Operation) []string {
	var targets []string
	for _, values := range []map[string]string{operation.Body, operation.Query, operation.Headers} {
		for target, source := range values {
			if source == "$profile.region" {
				targets = append(targets, target)
			}
		}
	}
	return targets
}

// commandHasOptionalRegionOption reports whether command exposes target as an
// optional --region override.
func commandHasOptionalRegionOption(command plugin.Command, target string) bool {
	for _, parameter := range command.Parameters {
		if parameter.Name == "region" && parameter.Flag == "region" && parameter.Target == target && !parameter.Required {
			return true
		}
	}
	return false
}

// commandPathHasArgument reports whether command path declares argument.
func commandPathHasArgument(command plugin.Command, argument string) bool {
	return slices.Contains(command.Path, "{"+argument+"}")
}

// TestRealPluginCommandSmokesStayOutOfCore enforces that real plugin release
// checks live under tools/plugincheck instead of internal/cli.
func TestRealPluginCommandSmokesStayOutOfCore(t *testing.T) {
	pluginsRoot := repoPath(t, "plugins")
	pluginNames := make(map[string]bool)
	for _, pluginDir := range pluginDirs(t, pluginsRoot) {
		pluginNames[filepath.Base(pluginDir)] = true
	}

	entries, err := os.ReadDir(repoPath(t, filepath.Join("internal", "cli")))
	if err != nil {
		t.Fatalf("read internal/cli: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "cli_command_") || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		product := strings.TrimSuffix(strings.TrimPrefix(name, "cli_command_"), "_test.go")
		if pluginNames[product] {
			t.Fatalf("%s contains a real-plugin smoke test; keep plugin release checks under tools/plugincheck", filepath.Join("internal", "cli", name))
		}
	}
}

// commandSmokeArgs returns a minimal command line for one fixture-backed
// plugin command.
func commandSmokeArgs(t *testing.T, command plugin.Command) []string {
	t.Helper()
	if len(command.Examples) == 0 {
		if commandNeedsPublishedExample(command) {
			t.Fatalf("command %s has no example", command.ID)
		}
		return append([]string(nil), command.Path...)
	}
	return exampleSmokeArgs(t, command.Examples[0])
}

// commandNeedsPublishedExample reports whether required command options must
// be demonstrated by a structurally executable example. A path placeholder
// alone is already visible in Usage and does not justify a redundant example.
func commandNeedsPublishedExample(command plugin.Command) bool {
	for _, parameter := range command.Parameters {
		if parameter.Required {
			return true
		}
	}
	return false
}

// exampleSmokeArgs returns a smoke command from a curated ctyun example.
func exampleSmokeArgs(t *testing.T, example string) []string {
	t.Helper()
	fields, err := plugin.ParseCommandExample(example)
	if err != nil {
		t.Fatalf("parse command example %q: %v", example, err)
	}
	if len(fields) > 0 && fields[0] == "ctyun" {
		return fields[1:]
	}
	return fields
}

// pluginDirs lists plugin bundle directories under root.
func pluginDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read plugins root: %v", err)
	}
	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(root, entry.Name()))
		}
	}
	return dirs
}

// repoPath requires a repository file or directory for the current test.
func repoPath(t *testing.T, name string) string {
	t.Helper()
	path, err := findRepoPath(name)
	if err != nil {
		t.Fatalf("find %s: %v", name, err)
	}
	return path
}

// findRepoPath searches the working directory and its parents for name.
func findRepoPath(name string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, name)
		_, err := os.Stat(candidate)
		if err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if !os.IsNotExist(err) || parent == dir {
			return "", err
		}
		dir = parent
	}
}

// assertCommandFixtureResponse checks the captured response against the
// command contract and returns the decoded result.
func assertCommandFixtureResponse(t *testing.T, bundle plugin.Bundle, command plugin.Command) *client.Result {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle.Dir, command.FixtureResponse))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.DecodeFixture(data)
	if err != nil {
		t.Fatal(err)
	}
	operation := bundle.APIs.Operations[command.Operation]
	result, err := client.DecodeHTTPResponse(response, client.RequestSpec{Method: operation.Method, Response: operation.Response})
	if err != nil {
		t.Fatalf("%s: %v", command.ID, err)
	}
	return result
}
