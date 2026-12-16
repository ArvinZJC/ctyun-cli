/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/output"
)

// TestMainHelpShowsDescriptionCommandsAndGlobalOptions keeps root help focused on core commands, aligned descriptions, and shared global options.
func TestMainHelpShowsDescriptionCommandsAndGlobalOptions(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "en-US", "help"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{
		"ctyun is an unofficial, plugin-based CLI for CTyun.",
		"It remains an unofficial alternative to CTyun's official ctyun-cli while prioritizing terminal-friendly cloud workflows.",
		"Core Commands:",
		"Plugin Discovery:",
		"ctyun plugin list",
		"ctyun plugins list",
		"ctyun help <plugin>",
		"plugin|plugins",
		"update|upgrade",
		"Global Options:",
		"-o, --output <table|json>",
		"-l, --lang, --language <locale>",
		"-t, --table <bordered|compact|plain>",
		"-C, --config <path>",
		"-P, --profile <name>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("help output missing %q:\n%s", want, got)
		}
	}
	coreDescriptionColumn := -1
	inCoreCommands := false
	for line := range strings.SplitSeq(got, "\n") {
		if line == "Core Commands:" {
			inCoreCommands = true
			continue
		}
		if inCoreCommands && line == "" {
			break
		}
		if !inCoreCommands || !strings.HasPrefix(line, "  ") {
			continue
		}
		column := helpDescriptionColumn(line)
		if column < 0 {
			t.Fatalf("core help line has no description column: %q", line)
		}
		if coreDescriptionColumn < 0 {
			coreDescriptionColumn = column
			continue
		}
		if column != coreDescriptionColumn {
			t.Fatalf("core help descriptions are not aligned:\n%s", got)
		}
	}
	if first := firstNonEmptyLine(got); first != "ctyun is an unofficial, plugin-based CLI for CTyun." {
		t.Fatalf("main help first line = %q", first)
	}
	for _, unwanted := range []string{"ctyun - plugin-based CTyun CLI", "Description:", "Plugin Commands:", "Product Commands:", "Available Plugins:", "Elastic Cloud Server", "region  Region", "ecs instance list", "O&M", "live retrieval", "--offline", "--fixture", "plugin and plugins are equivalent", "plugin, plugins", "upgrade, update"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("help output contains %q:\n%s", unwanted, got)
		}
	}
}

// TestMainHelpUsesI18N renders root help entirely in the requested language.
func TestMainHelpUsesI18N(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "zh-CN", "help"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"官方 ctyun-cli 之外的非官方选择", "核心命令:", "插件发现:", "全局选项:", "选择帮助和输出语言"} {
		if !strings.Contains(got, want) {
			t.Fatalf("localized help output missing %q:\n%s", want, got)
		}
	}
	if first := firstNonEmptyLine(got); first != "ctyun 是非官方插件化天翼云 CLI。" {
		t.Fatalf("localized main help first line = %q", first)
	}
	if strings.Contains(got, "Global Options") || strings.Contains(got, "Description:") || strings.Contains(got, "产品命令:") || strings.Contains(got, "可用插件:") || strings.Contains(got, "描述:") {
		t.Fatalf("localized help output still contains English section text:\n%s", got)
	}
}

// TestHelpFlagShowsCommandHelp renders metadata descriptions, options, and examples without leaking internal IDs.
func TestHelpFlagShowsCommandHelp(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "en-US", "ecs", "instance", "list", "--help"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("command help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"List ECS instances", "Product: Elastic Cloud Server", "Command Options:", "--name <value>", "Global Options:", "ctyun ecs instance list --name api-test01"} {
		if !strings.Contains(got, want) {
			t.Fatalf("command help output missing %q:\n%s", want, got)
		}
	}
	if first := firstNonEmptyLine(got); first != "List ECS instances." {
		t.Fatalf("command help first line = %q", first)
	}
	for _, unwanted := range []string{"ecs.instance.list", "Description:", "--offline", "--fixture", "--cols instance_id,name,status"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("command help output contains %q:\n%s", unwanted, got)
		}
	}
}

// TestCommandHelpOmitsRedundantExamplesAndLocalizesColumnLabels renders an example-free command with localized table selectors.
func TestCommandHelpOmitsRedundantExamplesAndLocalizesColumnLabels(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, tc := range []struct {
		name     string
		args     []string
		wants    []string
		unwanted []string
	}{
		{
			name:     "english",
			args:     []string{"--lang", "en-US", "help", "region", "list"},
			wants:    []string{"Usage:", "Region ID"},
			unwanted: []string{"Examples:", "--cols region_id,region_name,region_code"},
		},
		{
			name:     "chinese",
			args:     []string{"--lang", "zh-CN", "help", "region", "list"},
			wants:    []string{"用法:", "资源池 ID"},
			unwanted: []string{"示例:", "--cols region_id,region_name,region_code"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot, Args: tc.args, Stdout: &stdout}); err != nil {
				t.Fatalf("command help returned error: %v", err)
			}
			got := stdout.String()
			for _, want := range tc.wants {
				if !strings.Contains(got, want) {
					t.Fatalf("command help output missing %q:\n%s", want, got)
				}
			}
			for _, unwanted := range tc.unwanted {
				if strings.Contains(got, unwanted) {
					t.Fatalf("command help output contains redundant example text %q:\n%s", unwanted, got)
				}
			}
		})
	}
}

// TestLocalizedExampleSelectorsCoversTableControlForms translates stable selector keys without changing option syntax.
func TestLocalizedExampleSelectorsCoversTableControlForms(t *testing.T) {
	columns := []output.Column{
		{Key: "instance_id", Label: "Instance ID"},
		{Key: "status", Label: "Status"},
	}
	for _, tc := range []struct {
		name    string
		example string
		columns []output.Column
		want    string
	}{
		{name: "no columns", example: "ctyun ecs instance list --cols instance_id", want: "ctyun ecs instance list --cols instance_id"},
		{name: "quoted payload", example: "ctyun demo --value 'first  line\n  --sort status' --cols status", columns: columns, want: "ctyun demo --value 'first  line\n  --sort status' --cols Status"},
		{name: "multiline document", example: "ctyun demo --document 'a:\n  b: c'", columns: columns, want: "ctyun demo --document 'a:\n  b: c'"},
		{name: "unfinished quote", example: "ctyun demo --filter 'a  b", columns: columns, want: "ctyun demo --filter 'a  b"},
		{name: "quoted comparison", example: "ctyun demo --filter 'instance_id=North  Zone'", columns: columns, want: `ctyun demo --filter "Instance ID=North  Zone"`},
		{name: "quoted inline value", example: "ctyun demo --filter=instance_id='North  Zone'", columns: columns, want: `ctyun demo --filter="Instance ID=North  Zone"`},
		{name: "quoted list and sort", example: "ctyun demo --cols='instance_id,status' -s '-instance_id'", columns: columns, want: `ctyun demo --cols="Instance ID,Status" -s "-Instance ID"`},
		{name: "quoted literal", example: "ctyun demo -f 'status=$HOME*'", columns: columns, want: "ctyun demo -f 'Status=$HOME*'"},
		{name: "quoted visible label", example: "ctyun demo --filter 'Instance ID=North Zone'", columns: columns, want: "ctyun demo --filter 'Instance ID=North Zone'"},
		{name: "escaped spaces", example: `ctyun demo --filter status=in\ progress`, columns: columns, want: `ctyun demo --filter "Status=in progress"`},
		{name: "missing comparison", example: "ctyun demo --filter", columns: columns, want: "ctyun demo --filter"},
		{name: "short cols", example: "ctyun ecs instance list -c instance_id,status", columns: columns, want: `ctyun ecs instance list -c "Instance ID,Status"`},
		{name: "filter", example: "ctyun ecs instance list --filter status=running", columns: columns, want: "ctyun ecs instance list --filter Status=running"},
		{name: "inline inequality", example: "ctyun ecs instance list --filter=instance_id!=a=b", columns: columns, want: `ctyun ecs instance list --filter="Instance ID!=a=b"`},
		{name: "sort descending", example: "ctyun ecs instance list --sort -instance_id", columns: columns, want: `ctyun ecs instance list --sort "-Instance ID"`},
		{name: "cols equals", example: "ctyun ecs instance list --cols=instance_id,status", columns: columns, want: `ctyun ecs instance list --cols="Instance ID,Status"`},
		{name: "filter equals", example: "ctyun ecs instance list --filter=instance_id=ins-demo-1", columns: columns, want: `ctyun ecs instance list --filter="Instance ID=ins-demo-1"`},
		{name: "sort equals", example: "ctyun ecs instance list --sort=status", columns: columns, want: "ctyun ecs instance list --sort=Status"},
		{name: "filter without operator", example: "ctyun ecs instance list --filter status", columns: columns, want: "ctyun ecs instance list --filter status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := localizedExampleSelectors(tc.example, tc.columns); got != tc.want {
				t.Fatalf("localizedExampleSelectors() = %q, want %q", got, tc.want)
			}
		})
	}
}

// firstNonEmptyLine returns the first visible line used to check standalone help descriptions.
func firstNonEmptyLine(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

// helpUsageLines extracts usage rows until the next section boundary.
func helpUsageLines(text string) []string {
	lines := strings.Split(text, "\n")
	var usageLines []string
	inUsage := false
	for _, line := range lines {
		if line == "Usage:" || line == "用法:" {
			inUsage = true
			continue
		}
		if inUsage && line == "" {
			break
		}
		if inUsage {
			usageLines = append(usageLines, strings.TrimSpace(line))
		}
	}
	return usageLines
}

// TestHelpPageLeadDescriptionsEndWithPunctuation requires sentence punctuation on core and plugin page descriptions.
func TestHelpPageLeadDescriptionsEndWithPunctuation(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, tc := range []struct {
		name     string
		args     []string
		language string
	}{
		{name: "completion", args: []string{"help", "completion"}, language: "en-US"},
		{name: "help", args: []string{"help", "help"}, language: "en-US"},
		{name: "version", args: []string{"help", "version"}, language: "en-US"},
		{name: "update", args: []string{"help", "update"}, language: "en-US"},
		{name: "config", args: []string{"help", "config"}, language: "en-US"},
		{name: "config-show", args: []string{"help", "config", "show"}, language: "en-US"},
		{name: "config-profile", args: []string{"help", "config", "profile"}, language: "en-US"},
		{name: "config-profile-set-secret", args: []string{"help", "config", "profile", "set-secret"}, language: "en-US"},
		{name: "doctor", args: []string{"help", "doctor"}, language: "en-US"},
		{name: "doctor-network", args: []string{"help", "doctor", "network"}, language: "en-US"},
		{name: "plugin", args: []string{"help", "plugin"}, language: "en-US"},
		{name: "plugin-install", args: []string{"help", "plugin", "install"}, language: "en-US"},
		{name: "plugin-reinstall", args: []string{"help", "plugin", "reinstall"}, language: "en-US"},
		{name: "product-command", args: []string{"ecs", "instance", "list", "--help"}, language: "en-US"},
		{name: "config-zh", args: []string{"help", "config"}, language: "zh-CN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			args := append([]string{"--lang", tc.language}, tc.args...)
			if err := Run(Config{
				PluginRoot: pluginRoot, Args: args, Stdout: &stdout}); err != nil {
				t.Fatalf("help returned error: %v", err)
			}
			first := firstNonEmptyLine(stdout.String())
			if !strings.ContainsRune(".。!?！？", lastHelpRune(first)) {
				t.Fatalf("help first line has no sentence punctuation: %q\n%s", first, stdout.String())
			}
		})
	}
}

// TestHelpPageDescriptionFormatsSentencePunctuation normalizes standalone description endings without duplicating punctuation.
func TestHelpPageDescriptionFormatsSentencePunctuation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		text     string
		language string
		want     string
	}{
		{name: "empty", text: "  ", language: "en-US", want: ""},
		{name: "english", text: "Show command help", language: "en-US", want: "Show command help."},
		{name: "english-existing", text: "Show command help.", language: "en-US", want: "Show command help."},
		{name: "chinese", text: "显示命令帮助", language: "zh-CN", want: "显示命令帮助。"},
		{name: "chinese-existing", text: "显示命令帮助。", language: "zh-CN", want: "显示命令帮助。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := helpPageDescription(tc.text, tc.language); got != tc.want {
				t.Fatalf("helpPageDescription() = %q, want %q", got, tc.want)
			}
		})
	}
}

// helpDescriptionColumn locates the description after a help row's separating spaces.
func helpDescriptionColumn(line string) int {
	spaceRun := 0
	for i := 2; i < len(line); i++ {
		if line[i] == ' ' {
			spaceRun++
			continue
		}
		if spaceRun >= 2 {
			return i
		}
		spaceRun = 0
	}
	return -1
}

// TestHelpFlagShowsCoreSubcommandHelp checks shared usage declarations and hides development-only install options.
func TestHelpFlagShowsCoreSubcommandHelp(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "en-US", "plugin", "install", "--help"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("core subcommand help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"Install a plugin from a hosted source", "ctyun [global options] plugin install {name...}", "ctyun [global options] plugin install --all", "ctyun [global options] plugins install {name...}", "ctyun [global options] plugins install --all", "[--source <auto|github|gitee>]", "[--channel <stable|beta|alpha>]", "Arguments:", "{name...}", "Command Options:", "--all", "--source <auto|github|gitee>", "--channel <stable|beta|alpha>", "Global Options:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("core subcommand help output missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"ctyun plugin install <name...|--all>", "--bundled", "--source name", "--channel name", "Use auto, github, or gitee"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("core subcommand help output contains %q:\n%s", unwanted, got)
		}
	}
}

// TestExecutableHelpUsageUsesGlobalOptionsPrefix requires consistent global-option placement across executable command pages.
func TestExecutableHelpUsageUsesGlobalOptionsPrefix(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, args := range [][]string{
		{"help", "completion"},
		{"help", "version"},
		{"help", "update"},
		{"help", "doctor", "network"},
		{"help", "config", "path"},
		{"help", "config", "show"},
		{"help", "config", "set"},
		{"help", "config", "unset"},
		{"help", "config", "reset"},
		{"help", "config", "profile", "list"},
		{"help", "config", "profile", "use"},
		{"help", "config", "profile", "set"},
		{"help", "config", "profile", "unset"},
		{"help", "config", "profile", "set-secret"},
		{"help", "config", "profile", "reset"},
		{"help", "plugin", "list"},
		{"help", "plugin", "search"},
		{"help", "plugin", "install"},
		{"help", "plugin", "remove"},
		{"help", "plugin", "reinstall"},
		{"help", "plugin", "update"},
		{"help", "region", "resource", "show"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot,
				Args:       append([]string{"--lang", "en-US"}, args...),
				Stdout:     &stdout,
			}); err != nil {
				t.Fatalf("help returned error: %v", err)
			}
			for _, line := range helpUsageLines(stdout.String()) {
				if !strings.HasPrefix(line, "ctyun [global options] ") {
					t.Fatalf("executable help usage line lacks global options prefix: %q\n%s", line, stdout.String())
				}
			}
		})
	}
}

// TestCommandGroupHelpUsageIncludesGlobalOptions checks core and metadata group usage prefixes.
func TestCommandGroupHelpUsageIncludesGlobalOptions(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, args := range [][]string{
		{"help", "config"},
		{"help", "config", "profile"},
		{"help", "doctor"},
		{"help", "plugin"},
		{"help", "region"},
		{"help", "region", "resource"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot,
				Args:       append([]string{"--lang", "en-US"}, args...),
				Stdout:     &stdout,
			}); err != nil {
				t.Fatalf("help returned error: %v", err)
			}
			got := stdout.String()
			for _, line := range helpUsageLines(got) {
				if strings.Contains(line, "ctyun help ") {
					continue
				}
				if !strings.HasPrefix(line, "ctyun [global options] ") {
					t.Fatalf("group executable usage lacks global options: %q\n%s", line, got)
				}
			}
		})
	}
}

// TestHelpShowsPluginManagementSubcommands keeps management aliases, positional arguments, defaults, and option usage consistent.
func TestHelpShowsPluginManagementSubcommands(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, tc := range []struct {
		args     []string
		want     []string
		unwanted []string
	}{
		{args: []string{"help", "plugin"}, want: []string{"Manage plugin bundles and discover metadata-defined product commands.", "Usage:", "ctyun [global options] plugin <subcommand>", "ctyun [global options] plugins <subcommand>", "ctyun help plugin <subcommand>", "ctyun help plugins <subcommand>", "Subcommands:", "install", "Install a plugin from a hosted source", "reinstall", "Reinstall one or all installed plugins", "update|upgrade", "Update or upgrade one or all installed plugins", "Global Options:"}, unwanted: []string{"Description:", "Plugin Commands:", "ctyun [global options] plugin <subcommand> [options]", "ctyun plugin install <name...|--all>", "ctyun plugin list [--available|--updates]", "plugin and plugins are equivalent", "update, upgrade", "--bundled", "lint"}},
		{args: []string{"help", "plugins"}, want: []string{"Manage plugin bundles and discover metadata-defined product commands.", "Usage:", "ctyun [global options] plugin <subcommand>", "ctyun [global options] plugins <subcommand>", "ctyun help plugin <subcommand>", "ctyun help plugins <subcommand>", "Subcommands:", "reinstall", "Reinstall one or all installed plugins", "update|upgrade", "Update or upgrade one or all installed plugins", "Global Options:"}, unwanted: []string{"Description:", "Plugin Commands:", "ctyun [global options] plugin <subcommand> [options]", "ctyun plugin install <name...|--all>", "ctyun plugin list [--available|--updates]", "plugin and plugins are equivalent", "update, upgrade", "lint"}},
		{
			args: []string{"help", "plugin", "list"},
			want: []string{
				"List installed or available plugins.",
				"ctyun [global options] plugin list\n",
				"ctyun [global options] plugin list --available [--source <auto|github|gitee>] [--channel <stable|beta|alpha|all>]\n",
				"ctyun [global options] plugin list --updates [--source <auto|github|gitee>] [--channel <stable|beta|alpha>]\n",
				"ctyun [global options] plugins list\n",
				"ctyun [global options] plugins list --available [--source <auto|github|gitee>] [--channel <stable|beta|alpha|all>]\n",
				"ctyun [global options] plugins list --updates [--source <auto|github|gitee>] [--channel <stable|beta|alpha>]\n",
				"--available", "--updates", "--source <auto|github|gitee>", "--channel <stable|beta|alpha|all>", "default: auto", "default: stable",
			},
			unwanted: []string{"[--available|--updates]", "Description:", "--source auto|github|gitee", "--channel name", "Use auto, github, or gitee"},
		},
		{args: []string{"help", "plugin", "remove"}, want: []string{"Remove installed plugins.", "ctyun [global options] plugin remove {name...}", "ctyun [global options] plugin remove --all", "ctyun [global options] plugins remove {name...}", "ctyun [global options] plugins remove --all", "Arguments:", "{name...}", "--all"}, unwanted: []string{"ctyun plugin remove <name...|--all>", "plugin remove\n", "Description:"}},
		{args: []string{"help", "plugin", "search"}, want: []string{"Search hosted plugin metadata.", "ctyun [global options] plugin search {query}", "ctyun [global options] plugins search {query}", "Arguments:", "{query}", "--source <auto|github|gitee>", "--channel <stable|beta|alpha|all>", "default: auto", "default: stable"}, unwanted: []string{"ctyun plugin search <query>", "plugin search\n", "Description:", "--source auto|github|gitee", "--channel name", "Use auto, github, or gitee"}},
		{args: []string{"help", "plugin", "reinstall"}, want: []string{"Reinstall one or all installed plugins.", "ctyun [global options] plugin reinstall {name...}", "ctyun [global options] plugin reinstall --all", "ctyun [global options] plugins reinstall {name...}", "ctyun [global options] plugins reinstall --all", "Arguments:", "{name...}", "Command Options:", "--all", "--source <auto|github|gitee>", "--channel <stable|beta|alpha>", "default: auto", "default: stable"}, unwanted: []string{"ctyun plugin reinstall <name...|--all>", "plugin reinstall\n", "Description:", "--bundled", "--source name", "--channel name", "Use auto, github, or gitee"}},
		{args: []string{"help", "plugin", "update"}, want: []string{"Update or upgrade one or all installed plugins.", "ctyun [global options] plugin update {name}", "ctyun [global options] plugin update --all", "ctyun [global options] plugin upgrade {name}", "ctyun [global options] plugins update {name}", "ctyun [global options] plugins upgrade --all", "Arguments:", "{name}", "Command Options:", "--all"}, unwanted: []string{"ctyun plugin update <name|--all>", "plugin update|upgrade\n", "Description:", "Plugin Options:", "update|upgrade <name|--all>", "update, upgrade"}},
		{args: []string{"help", "plugins", "upgrade"}, want: []string{"Update or upgrade one or all installed plugins.", "ctyun [global options] plugin update {name}", "ctyun [global options] plugin update --all", "ctyun [global options] plugin upgrade {name}", "ctyun [global options] plugins update {name}", "ctyun [global options] plugins upgrade --all", "Arguments:", "{name}", "Command Options:", "--all"}, unwanted: []string{"ctyun plugin update <name|--all>", "plugin update|upgrade\n", "Description:", "Plugin Options:", "update|upgrade <name|--all>", "update, upgrade"}},
	} {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot,
				Args:       append([]string{"--lang", "en-US"}, tc.args...),
				Stdout:     &stdout,
			}); err != nil {
				t.Fatalf("help returned error: %v", err)
			}
			got := stdout.String()
			if len(tc.want) > 0 {
				if first := firstNonEmptyLine(got); first != tc.want[0] {
					t.Fatalf("plugin help first line = %q, want %q\n%s", first, tc.want[0], got)
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("plugin help output missing %q:\n%s", want, got)
				}
			}
			for _, unwanted := range tc.unwanted {
				if strings.Contains(got, unwanted) {
					t.Fatalf("plugin help output contains %q:\n%s", unwanted, got)
				}
			}
		})
	}
}

// TestPluginAllOptionHelpDescribesCommandScope distinguishes the target scope of each management command's all option.
func TestPluginAllOptionHelpDescribesCommandScope(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "install", args: []string{"help", "plugin", "install"}, want: "Install every available plugin"},
		{name: "remove", args: []string{"help", "plugin", "remove"}, want: "Remove every installed plugin"},
		{name: "reinstall", args: []string{"help", "plugin", "reinstall"}, want: "Reinstall every installed plugin"},
		{name: "update", args: []string{"help", "plugin", "update"}, want: "Update every installed plugin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot,
				Args:       append([]string{"--lang", "en-US"}, tc.args...),
				Stdout:     &stdout,
			}); err != nil {
				t.Fatalf("help returned error: %v", err)
			}
			if got := stdout.String(); !strings.Contains(got, tc.want) {
				t.Fatalf("plugin --all help missing %q:\n%s", tc.want, got)
			}
		})
	}

	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "zh-CN", "help", "plugin", "install"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("Chinese help returned error: %v", err)
	}
	if got := stdout.String(); !strings.Contains(got, "安装全部可用插件") {
		t.Fatalf("Chinese plugin install --all help missing localized scope:\n%s", got)
	}
}

// TestHelpShowsCoreUpdateGuidance separates core update usage from plugin update guidance.
func TestHelpShowsCoreUpdateGuidance(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	for _, command := range []string{"update", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := Run(Config{
				PluginRoot: pluginRoot,
				Args:       []string{"--lang", "en-US", "help", command},
				Stdout:     &stdout,
			}); err != nil {
				t.Fatalf("help %s returned error: %v", command, err)
			}
			got := stdout.String()
			for _, want := range []string{"Update or upgrade the core ctyun binary.", "For plugin updates, run ctyun plugin|plugins update|upgrade.", "ctyun [global options] update [--check] [--source <auto|github|gitee>] [--channel <stable|beta|alpha>]", "ctyun [global options] upgrade [--check] [--source <auto|github|gitee>] [--channel <stable|beta|alpha>]", "Command Options:", "--check", "--source <auto|github|gitee>", "--channel <stable|beta|alpha>", "default: auto", "default: stable"} {
				if !strings.Contains(got, want) {
					t.Fatalf("core update help output missing %q:\n%s", want, got)
				}
			}
			for _, unwanted := range []string{"--source auto|github|gitee", "--source value", "--channel name", "Use auto, github, or gitee"} {
				if strings.Contains(got, unwanted) {
					t.Fatalf("core update help output contains %q:\n%s", unwanted, got)
				}
			}
			if first := firstNonEmptyLine(got); first != "Update or upgrade the core ctyun binary." {
				t.Fatalf("core update help first line = %q\n%s", first, got)
			}
			for _, unwanted := range []string{"Description:", "URL|path", "path-or-url", "ctyun plugin update|upgrade <name|--all>", "ctyun plugins update|upgrade <name|--all>", "upgrade, update"} {
				if strings.Contains(got, unwanted) {
					t.Fatalf("core update help output contains %q:\n%s", unwanted, got)
				}
			}
		})
	}
}

// TestHelpShowsDoctorSubcommands renders the diagnostic group with shared help sections.
func TestHelpShowsDoctorSubcommands(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "en-US", "help", "doctor"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("doctor help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"Inspect local environment details that affect ctyun connectivity.", "Usage:", "ctyun [global options] doctor <subcommand>", "Subcommands:", "network", "Diagnose core and plugin sources and CTyun network reachability", "Global Options:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("doctor help output missing %q:\n%s", want, got)
		}
	}
	if first := firstNonEmptyLine(got); first != "Inspect local environment details that affect ctyun connectivity." {
		t.Fatalf("doctor help first line = %q", first)
	}
	if strings.Contains(got, "doctor\n") || strings.Contains(got, "Description:") || strings.Contains(got, "Core Commands:") {
		t.Fatalf("doctor help output contains redundant title or description heading:\n%s", got)
	}
}

// TestCoreHelpPagesRenderOneGlobalOptionsSection prevents duplicated global options on nested core help pages.
func TestCoreHelpPagesRenderOneGlobalOptionsSection(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	commands := [][]string{
		{"help", "config"},
		{"help", "config", "path"},
		{"help", "config", "explain"},
		{"help", "doctor"},
		{"help", "doctor", "local"},
		{"help", "doctor", "network"},
		{"help", "plugin"},
		{"help", "plugin", "list"},
		{"help", "update"},
		{"help", "version"},
	}
	for _, args := range commands {
		var stdout bytes.Buffer
		if err := Run(Config{
			PluginRoot: pluginRoot,
			Args:       append([]string{"--lang", "en-US"}, args...), Stdout: &stdout,
			Config: []byte(`{}`), Env: func(string) string { return "" },
		}); err != nil {
			t.Fatalf("Run(%v) = %v", args, err)
		}
		if count := strings.Count(stdout.String(), "Global Options:"); count != 1 {
			t.Fatalf("Run(%v) rendered %d Global Options sections:\n%s", args, count, stdout.String())
		}
	}
}

// TestHelpShowsDoctorNetworkDetailAndRejectsUnknownSubcommands checks diagnostic help details and extra-argument classification.
func TestHelpShowsDoctorNetworkDetailAndRejectsUnknownSubcommands(t *testing.T) {
	pluginRoot := writeSyntheticHelpBundles(t)
	var stdout bytes.Buffer
	if err := Run(Config{
		PluginRoot: pluginRoot,
		Args:       []string{"--lang", "en-US", "help", "doctor", "network"},
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("doctor network help returned error: %v", err)
	}
	got := stdout.String()
	for _, want := range []string{"Diagnose core and plugin sources and CTyun network reachability.", "Usage:", "ctyun [global options] doctor network [--source <auto|github|gitee>]", "Command Options:", "--source <auto|github|gitee>", "Global Options:", "--timeout <seconds>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("doctor network help output missing %q:\n%s", want, got)
		}
	}
	if first := firstNonEmptyLine(got); first != "Diagnose core and plugin sources and CTyun network reachability." {
		t.Fatalf("doctor network help first line = %q", first)
	}
	if strings.HasPrefix(got, "doctor network\n") || strings.Contains(got, "Description:") {
		t.Fatalf("doctor network help output contains redundant title or description heading:\n%s", got)
	}
	for _, unwanted := range []string{"--offline", "--fixture", "-O", "[global output options]"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("doctor network help contains %q:\n%s", unwanted, got)
		}
	}
	handled, err := printCoreHelp(io.Discard, []string{"doctor", "unknown"}, "en-US")
	if !handled {
		t.Fatal("core help did not diagnose its unknown subcommand")
	}
	requireDiagnosticKey(t, err, "error.unknown_command")
	handled, err = printCoreHelp(io.Discard, []string{"doctor", "network", "extra"}, "en-US")
	if !handled {
		t.Fatal("printCoreHelp did not classify extra doctor help argument")
	}
	requireDiagnosticKey(t, err, "error.unexpected_argument")
}
