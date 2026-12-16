/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package cli coordinates command-line parsing, profile loading, plugin
// dispatch, and output rendering for the ctyun command.
package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ArvinZJC/ctyun-cli/internal/client"
	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/durationlimit"
	"github.com/ArvinZJC/ctyun-cli/internal/i18n"
	"github.com/ArvinZJC/ctyun-cli/internal/localdoctor"
	"github.com/ArvinZJC/ctyun-cli/internal/output"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// Config provides the process boundary for running the CLI from tests or main.
type Config struct {
	Args          []string
	Stdout        io.Writer
	Stderr        io.Writer
	Stdin         io.Reader
	PluginRoot    string
	Env           func(string) string
	Config        []byte
	ConfigPath    string
	HTTPTransport http.RoundTripper
	// CurrentExecutable overrides os.Executable for upgrade tests.
	CurrentExecutable func() (string, error)
}

// silentExitError requests a non-zero process status after a command has
// already emitted its complete result.
type silentExitError struct{}

// Error returns a stable internal fallback for direct Run callers.
func (silentExitError) Error() string {
	return "command result requires a non-zero exit status"
}

// silentExit marks an error whose message must not be printed by Execute.
func (silentExitError) silentExit() {}

// globalOptionUse preserves argument order and the spelling used in diagnostics.
type globalOptionUse struct {
	name     string
	spelling string
}

// globalOptions carries parsed shared options plus command-owned execution
// state after command resolution.
type globalOptions struct {
	Output   string
	Columns  []string
	NoHeader bool
	Language string
	Filter   string
	Sort     string
	Fixture  bool
	Yes      bool
	Waiter   string
	Table    string
	Config   string
	Profile  string
	Debug    bool
	Timeout  int
	Version  bool
	Help     bool
	Seen     []globalOptionUse
}

// hasOption distinguishes an explicit global option from its default value.
func (opts globalOptions) hasOption(name string) bool {
	return slices.ContainsFunc(opts.Seen, func(option globalOptionUse) bool { return option.name == name })
}

// globalOptionHelp describes one global flag for help and completion output.
type globalOptionHelp struct {
	Short   string
	Long    string
	Aliases []string
	Value   string
	Key     string
	Default string
}

// globalOptionsHelp is the shared global flag catalog.
var globalOptionsHelp = []globalOptionHelp{
	{Short: "-o", Long: "--output", Value: "table|json", Key: "option.output", Default: "table"},
	{Short: "-c", Long: "--cols", Value: "keys", Key: "option.cols"},
	{Short: "-H", Long: "--no-header", Key: "option.no_header"},
	{Short: "-f", Long: "--filter", Value: "key=value", Key: "option.filter"},
	{Short: "-s", Long: "--sort", Value: "key|-key", Key: "option.sort"},
	{Short: "-l", Long: "--lang", Aliases: []string{"--language"}, Value: "locale", Key: "option.lang"},
	{Short: "-y", Long: "--yes", Key: "option.yes"},
	{Short: "-w", Long: "--wait", Value: "waiter", Key: "option.wait"},
	{Short: "-t", Long: "--table", Value: "bordered|compact|plain", Key: "option.table", Default: "bordered"},
	{Short: "-T", Long: "--timeout", Value: "seconds", Key: "option.timeout"},
	{Short: "-C", Long: "--config", Value: "path", Key: "option.config"},
	{Short: "-P", Long: "--profile", Value: "name", Key: "option.profile"},
	{Short: "-d", Long: "--debug", Key: "option.debug"},
	{Short: "-v", Long: "--version", Key: "option.version"},
	{Short: "-h", Long: "--help", Key: "option.help"},
}

// Run executes one CLI invocation and returns a user-facing error on failure.
func Run(cfg Config) error {
	return cfg.run()
}

// run preserves the configuration snapshot used by this invocation for any subsequent diagnostic.
func (cfg *Config) run() error {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	stdin := cfg.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	getenv := cfg.Env
	if getenv == nil {
		getenv = os.Getenv
	}

	if len(cfg.Args) > 0 && cfg.Args[0] == "__complete" {
		return runComplete(stdout, cfg.Args[1:], pluginRoot(cfg.PluginRoot))
	}

	opts, args, err := parseGlobalOptions(cfg.Args)
	if err != nil {
		return err
	}
	if err := validateGlobalOptionScope(args, opts); err != nil {
		return err
	}
	if opts.Version {
		return printVersion(stdout)
	}
	if opts.Output == "" {
		opts.Output = "table"
	}
	languageOption := opts.Language
	resolvedConfigPath, configPathSource := coreconfig.ResolvePath(coreconfig.PathInput{
		Option:      opts.Config,
		Process:     cfg.ConfigPath,
		Environment: getenv("CTYUN_CONFIG"),
		Default:     defaultConfigPath(),
	})
	// Reporting the location requires no config contents, including when the path is a pipe.
	if !opts.Help && len(args) >= 2 && args[0] == "config" && args[1] == "path" {
		return runConfigCommand(stdout, stderr, stdin, args[1:], opts, configCommandInput{Path: resolvedConfigPath})
	}
	if (opts.Help && isDoctorLocalCommand(args)) || isDoctorLocalHelpTarget(args) {
		helpArgs := args
		if isDoctorLocalHelpTarget(args) {
			helpArgs = args[1:]
		}
		language := doctorLocalHelpLanguage(*cfg, opts, resolvedConfigPath, configPathSource, getenv)
		return runHelp(stdout, helpArgs, pluginRoot(cfg.PluginRoot), language, false)
	}
	if isDoctorLocalCommand(args) {
		return runDoctorLocalCommand(stdout, args[2:], localdoctor.Input{
			ConfigPath: resolvedConfigPath, ConfigPathSource: configPathSource,
			InjectedConfig: cfg.Config, UseInjectedConfig: cfg.Config != nil,
			ProfileOption: opts.Profile, LanguageOption: opts.Language,
			Getenv: getenv, OSLocale: detectOSLocale(getenv),
			PluginRoot: pluginRoot(cfg.PluginRoot), CoreVersion: version.Version,
		}, opts)
	}
	configBytes, err := loadConfigBytes(cfg.Config, resolvedConfigPath)
	cfg.Config = configBytes
	if cfg.Config == nil {
		// An empty snapshot also records a missing or unreadable config so diagnostics do not reopen it.
		cfg.Config = []byte{}
	}
	if err != nil {
		return err
	}
	var profile coreconfig.Profile
	resolutionGetenv := configResolutionGetenv(args, getenv)
	resolutionInput := coreconfig.ResolveInput{
		Raw:              configBytes,
		ConfigPath:       resolvedConfigPath,
		ConfigPathSource: configPathSource,
		ProfileOption:    opts.Profile,
		LanguageOption:   opts.Language,
		Getenv:           resolutionGetenv,
		OSLocale:         detectOSLocale(getenv),
	}
	if len(args) == 0 || args[0] != "config" {
		resolution, resolveErr := coreconfig.Resolve(resolutionInput)
		err = resolveErr
		if err != nil {
			return err
		}
		profile = resolution.Profile()
		language, _ := resolution.Setting("language")
		opts.Language = language.Value
	} else {
		inspection := coreconfig.Inspect(resolutionInput)
		language, _ := inspection.Resolution.Setting("language")
		opts.Language = language.Value
	}

	if opts.Help {
		return runHelp(stdout, args, pluginRoot(cfg.PluginRoot), opts.Language, true)
	}

	if len(args) == 0 {
		if _, err = fmt.Fprintln(stderr, missingCommandUsageLine(opts.Language)); err != nil {
			return err
		}
		return diagnostic.New("error.missing_command")
	}

	switch args[0] {
	case "version":
		if err := validatePositionalArguments(args[1:], nil, 0, 0); err != nil {
			return err
		}
		return printVersion(stdout)
	case "help":
		return runHelp(stdout, args[1:], pluginRoot(cfg.PluginRoot), opts.Language, false)
	case "completion":
		return runCompletion(stdout, args[1:])
	case "doctor":
		return runDoctor(stdout, stderr, args[1:], pluginRoot(cfg.PluginRoot), profile, getenv, cfg.HTTPTransport, opts)
	case "config":
		return runConfigCommand(stdout, stderr, stdin, args[1:], opts, configCommandInput{
			Raw: configBytes, Path: resolvedConfigPath, PathSource: configPathSource,
			LanguageOption: languageOption, Getenv: getenv, OSLocale: detectOSLocale(getenv),
		})
	case "upgrade", "update":
		currentExecutable := cfg.CurrentExecutable
		if currentExecutable == nil {
			currentExecutable = os.Executable
		}
		return runUpgrade(stdout, stderr, args[1:], getenv, cfg.HTTPTransport, opts.Language, currentExecutable)
	case "plugin", "plugins":
		return runPluginWithOptions(stdout, stderr, stdin, pluginRoot(cfg.PluginRoot), args[0], args[1:], profile, getenv, cfg.HTTPTransport, opts)
	default:
		return runPluginCommand(stdout, stderr, stdin, opts, args, pluginRoot(cfg.PluginRoot), profile, getenv, cfg.HTTPTransport)
	}
}

// printVersion writes the core CLI name and version.
func printVersion(stdout io.Writer) error {
	_, err := fmt.Fprintf(stdout, "%s %s\n", version.Name, version.Version)
	return err
}

// Execute runs the CLI, writes formatted errors to stderr, and returns a process
// exit code.
func Execute(cfg Config) int {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	getenv := cfg.Env
	if getenv == nil {
		getenv = os.Getenv
	}
	cfg.Stdout = stdout
	cfg.Stderr = stderr
	cfg.Env = getenv

	if err := cfg.run(); err != nil {
		if _, ok := errors.AsType[interface {
			error
			silentExit()
		}](err); ok {
			return 1
		}
		language := errorLanguage(cfg, getenv)
		message := formatError(err, language)
		message = client.RedactHTTPDetails(message, errorCredentials(cfg, getenv), "")
		_, _ = fmt.Fprintln(stderr, message)
		return 1
	}
	return 0
}

// errorLanguage honors language and profile options parsed before a command failed.
func errorLanguage(cfg Config, getenv func(string) string) string {
	// A later parse error preserves options already consumed, including the diagnostic language.
	opts, _, _ := parseGlobalOptions(cfg.Args)
	for _, hint := range []string{opts.Language, getenv("CTYUN_LANGUAGE")} {
		if language := i18n.MatchLanguage(hint); language != "" {
			return language
		}
	}
	osLocale := detectOSLocale(getenv)
	path, pathSource := coreconfig.ResolvePath(coreconfig.PathInput{Option: opts.Config, Process: cfg.ConfigPath, Environment: getenv("CTYUN_CONFIG"), Default: defaultConfigPath()})
	configBytes, err := diagnosticConfigBytes(cfg.Config, path)
	if err != nil {
		return i18n.ResolveLanguage(i18n.LanguageOptions{OSLocale: osLocale})
	}
	inspection := coreconfig.Inspect(coreconfig.ResolveInput{
		Raw: configBytes, ConfigPath: path, ConfigPathSource: pathSource,
		ProfileOption: opts.Profile, OSLocale: osLocale,
	})
	language, _ := inspection.Resolution.Setting("language")
	return language.Value
}

// configResolutionGetenv preserves commands that intentionally avoid reading credentials.
func configResolutionGetenv(args []string, getenv func(string) string) func(string) string {
	if len(args) < 2 || args[0] != "doctor" || args[1] != "network" {
		return getenv
	}
	return func(key string) string {
		if key == "CTYUN_AK" || key == "CTYUN_SK" {
			return ""
		}
		return getenv(key)
	}
}

// errorCredentials resolves best-effort credentials for error redaction.
func errorCredentials(cfg Config, getenv func(string) string) coreconfig.Credentials {
	_, args, parseErr := parseGlobalOptions(cfg.Args)
	if parseErr == nil && len(args) >= 2 && args[0] == "doctor" && args[1] == "network" {
		return coreconfig.Credentials{}
	}
	fallback := coreconfig.Credentials{
		AccessKey: getenv("CTYUN_AK"),
		SecretKey: getenv("CTYUN_SK"),
	}
	opts, _, err := parseGlobalOptions(cfg.Args)
	if err != nil {
		return fallback
	}
	path, pathSource := coreconfig.ResolvePath(coreconfig.PathInput{Option: opts.Config, Process: cfg.ConfigPath, Environment: getenv("CTYUN_CONFIG"), Default: defaultConfigPath()})
	configBytes, err := diagnosticConfigBytes(cfg.Config, path)
	if err != nil {
		return fallback
	}
	resolution, err := coreconfig.Resolve(coreconfig.ResolveInput{
		Raw: configBytes, ConfigPath: path, ConfigPathSource: pathSource,
		ProfileOption: opts.Profile, LanguageOption: opts.Language,
		Getenv: getenv, OSLocale: detectOSLocale(getenv),
	})
	if err != nil {
		return fallback
	}
	creds, err := coreconfig.ResolveCredentials(getenv, resolution.Profile())
	if err != nil {
		return fallback
	}
	return creds
}

// osLocaleReaders contains platform-specific locale readers.
type osLocaleReaders struct {
	darwin  func() string
	windows func() string
}

// platformLocaleReaders is replaceable in tests for locale branch coverage.
var platformLocaleReaders = osLocaleReaders{
	darwin:  readDarwinAppleLocale,
	windows: readWindowsUserLocale,
}

// detectOSLocale returns the most specific locale available from environment or
// platform helpers.
func detectOSLocale(getenv func(string) string) string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(getenv(key)); value != "" && !isCLocale(value) {
			return value
		}
	}
	if runtimeGOOS == "darwin" {
		return platformLocaleReaders.darwin()
	}
	if runtimeGOOS == "windows" {
		return platformLocaleReaders.windows()
	}
	return getenv("LANG")
}

// isCLocale reports whether value is the unlocalized C/POSIX locale.
func isCLocale(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if base, _, ok := strings.Cut(normalized, "."); ok {
		normalized = base
	}
	return normalized == "C" || normalized == "POSIX"
}

// readDarwinAppleLocale reads the macOS user locale when environment variables
// are not useful.
func readDarwinAppleLocale() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// runtimeGOOS is replaceable in tests for locale branch coverage.
var runtimeGOOS = runtime.GOOS

// runtimeCaller is replaceable in tests for bundled plugin root discovery.
var runtimeCaller = runtime.Caller

// osStat is replaceable in tests for filesystem branch coverage.
var osStat = os.Stat

// renderOutputTable is replaceable in tests for output error paths.
var renderOutputTable = output.RenderTable

// renderOutputJSON is replaceable in tests for output error paths.
var renderOutputJSON = output.RenderJSON

// formatError applies language-specific CLI error prefixes and translations.
func formatError(err error, language string) string {
	return messagef("error.prefix", language, localizedError(err, language))
}

// exactErrorMessageKeys maps internal stable errors to localized catalog keys.
var exactErrorMessageKeys = map[string]string{
	"missing command":                                                             "error.missing_command",
	"plugin install requires a plugin name":                                       "error.plugin_install_name",
	"plugin remove requires a plugin name":                                        "error.plugin_remove_name",
	"plugin lint is only available in development builds":                         "error.plugin_lint_dev_only",
	"plugin update/upgrade --bundled requires a plugin name or --all":             "error.plugin_bundled_update_target",
	"plugin update/upgrade requires a plugin name or --all":                       "error.plugin_update_target",
	"hosted plugin metadata is unavailable for development builds; use --bundled": "error.hosted_plugin_dev",
	"plugin install accepts one plugin name":                                      "error.plugin_install_one_name",
	"plugin install accepts either --all or plugin names":                         "error.plugin_install_all_or_names",
	"plugin install accepts either --bundled or --source":                         "error.plugin_install_source_choice",
	"plugin search accepts one query":                                             "error.plugin_search_one_query",
	"plugin search accepts either --bundled or --source":                          "error.plugin_search_source_choice",
	"plugin list accepts either --available or --updates":                         "error.plugin_list_available_updates",
	"plugin list accepts either --bundled or --source":                            "error.plugin_list_source_choice",
	"plugin remove accepts either --all or plugin names":                          "error.plugin_remove_all_or_names",
	"confirmation required for plugin remove: rerun with --yes":                   "error.plugin_remove_confirm",
	"plugin remove confirmation required":                                         "error.plugin_remove_confirm",
	"plugin update accepts one plugin name":                                       "error.plugin_update_one_name",
	"plugin update accepts either --all or one plugin name":                       "error.plugin_update_all_or_one",
	"plugin update accepts either --bundled or --source":                          "error.plugin_update_source_choice",
	"plugin source is empty":                                                      "error.plugin_source_empty",
	"--source requires a value":                                                   "error.source_requires_value",
	"--channel requires a value":                                                  "error.channel_requires_value",
	"--bundled is only available in development builds":                           "error.bundled_dev_only",
	"config path is unavailable":                                                  "error.config_path_unavailable",
	"config profile reset requires --yes":                                         "error.config_profile_reset_confirm",
	"config reset requires --yes":                                                 "error.config_reset_confirm",
	"config profile reset confirmation required":                                  "error.config_profile_reset_confirm",
	"config reset confirmation required":                                          "error.config_reset_confirm",
	"profile name cannot be empty":                                                "error.profile_name_empty",
	"ctyun API request failed":                                                    "error.api_request_failed",
}

// localizedErrorText translates selected internal error strings for users.
func localizedErrorText(message, language string) string {
	if key := exactErrorMessageKeys[message]; key != "" {
		text := messageText(key, language)
		if isAPIErrorKey(key) {
			return withAPIErrorHint(text, language)
		}
		return text
	}
	if match := regexp.MustCompile(`^(.+) requires a value$`).FindStringSubmatch(message); match != nil {
		return messagef("error.requires_value", language, match[1])
	}
	if match := regexp.MustCompile(`^invalid plugin name "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.plugin_name", language, match[1])
	}
	if match := regexp.MustCompile(`^plugin ([^ ]+) requires ctyun (.+), current version is (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.plugin_version", language, match[1], match[2], match[3])
	}
	if match := regexp.MustCompile(`^unknown command "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unknown_command", language, match[1])
	}
	if match := regexp.MustCompile(`^unsupported output "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_output", language, match[1])
	}
	if match := regexp.MustCompile(`^unknown filter key "(.+)"; use (?:stable column keys|a visible column label or stable key|a visible column or field label or stable key)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unknown_filter_key", language, match[1])
	}
	if match := regexp.MustCompile(`^unknown sort key "(.+)"; use (?:stable column keys|a visible column label or stable key|a visible column or field label or stable key)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unknown_sort_key", language, match[1])
	}
	if match := regexp.MustCompile(`^unknown waiter "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unknown_waiter", language, match[1])
	}
	if match := regexp.MustCompile(`^plugin root (.+) is not a directory$`).FindStringSubmatch(message); match != nil {
		return messagef("error.plugin_root_not_directory", language, match[1])
	}
	if match := regexp.MustCompile(`^plugin ([^ ]+) not found in registry$`).FindStringSubmatch(message); match != nil {
		return messagef("error.plugin_not_found_registry", language, match[1])
	}
	if match := regexp.MustCompile(`^unsupported shell "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_shell", language, match[1])
	}
	if match := regexp.MustCompile(`^profile "(.+)" not found$`).FindStringSubmatch(message); match != nil {
		return messagef("error.profile_not_found", language, match[1])
	}
	if match := regexp.MustCompile(`^unsupported secret key "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_secret_key", language, match[1])
	}
	if match := regexp.MustCompile(`^active_profile "(.+)" does not exist$`).FindStringSubmatch(message); match != nil {
		return messagef("error.active_profile_missing", language, match[1])
	}
	if match := regexp.MustCompile(`^profile "(.+)" timeout_seconds cannot be negative$`).FindStringSubmatch(message); match != nil {
		return messagef("error.profile_timeout_negative", language, match[1])
	}
	if match := regexp.MustCompile(`^profile "(.+)" language "(.+)" is not supported$`).FindStringSubmatch(message); match != nil {
		return messagef("error.profile_language_unsupported", language, match[1], match[2])
	}
	if match := regexp.MustCompile(`^unsupported global config key "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_global_config_key", language, match[1])
	}
	if match := regexp.MustCompile(`^unsupported profile config key "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_profile_config_key", language, match[1])
	}
	if match := regexp.MustCompile(`^parse timeout_seconds: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.parse_timeout_seconds", language, match[1])
	}
	if match := regexp.MustCompile(`^parse warn_config_credentials: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.parse_warn_config_credentials", language, match[1])
	}
	if match := regexp.MustCompile(`^parse warn_deprecated: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.parse_warn_deprecated", language, match[1])
	}
	if match := regexp.MustCompile(`^validate config: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.validate_config", language, localizedErrorText(match[1], language))
	}
	if match := regexp.MustCompile(`^parse response JSON: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.parse_response_json", language, localizedErrorText(match[1], language))
	}
	if match := regexp.MustCompile(`^ctyun API returned HTTP ([0-9]+): (.+)$`).FindStringSubmatch(message); match != nil {
		return withAPIErrorHint(messagef("error.api_http", language, match[1], match[2]), language)
	}
	if match := regexp.MustCompile(`^ctyun API returned statusCode ([^:]+): (.+)$`).FindStringSubmatch(message); match != nil {
		return withAPIErrorHint(messagef("error.api_status", language, match[1], match[2]), language)
	}
	if match := regexp.MustCompile(`^no ctyun release found for ([^/]+)/([^ ]+) on channel (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_not_found", language, match[1], match[2], match[3])
	}
	if match := regexp.MustCompile(`^unsupported release index schema ([0-9]+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.unsupported_release_schema", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) is missing version$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_missing_version", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) has invalid version "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_invalid_version", language, match[1], match[2])
	}
	if match := regexp.MustCompile(`^(.+) has unsupported channel "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_unsupported_channel", language, match[1], match[2])
	}
	if match := regexp.MustCompile(`^(.+) has no artifacts$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_no_artifacts", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) is missing os$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_missing_os", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) is missing arch$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_missing_arch", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) is missing url$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_missing_url", language, match[1])
	}
	if match := regexp.MustCompile(`^(.+) has invalid artifact url "(.+)"$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_invalid_artifact_url", language, match[1], match[2])
	}
	if match := regexp.MustCompile(`^(.+) has invalid sha256$`).FindStringSubmatch(message); match != nil {
		return messagef("error.release_invalid_sha256", language, match[1])
	}
	if match := regexp.MustCompile(`^read (.+) index: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.read_index", language, match[1], localizedErrorText(match[2], language))
	}
	if match := regexp.MustCompile(`^read (.+) index signature: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.read_index_signature", language, match[1], localizedErrorText(match[2], language))
	}
	if match := regexp.MustCompile(`^(.+) index signature: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.index_signature", language, match[1], localizedErrorText(match[2], language))
	}
	if match := regexp.MustCompile(`^(.+) index requires a trusted public key$`).FindStringSubmatch(message); match != nil {
		return messagef("error.index_public_key_required", language, match[1])
	}
	if match := regexp.MustCompile(`^decode (.+) public key: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.decode_public_key", language, match[1], localizedErrorText(match[2], language))
	}
	if match := regexp.MustCompile(`^(.+) public key has length ([0-9]+), want ([0-9]+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.public_key_length", language, match[1], match[2], match[3])
	}
	if match := regexp.MustCompile(`^decode (.+) signature: (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.decode_signature", language, match[1], localizedErrorText(match[2], language))
	}
	if match := regexp.MustCompile(`^(.+) index signature verification failed$`).FindStringSubmatch(message); match != nil {
		return messagef("error.signature_failed", language, match[1])
	}
	if match := regexp.MustCompile(`^GET (.+) returned (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.http_get_status", language, match[1], match[2])
	}
	if match := regexp.MustCompile(`^(.+) requires sha256$`).FindStringSubmatch(message); match != nil {
		return messagef("error.artifact_requires_sha256", language, match[1])
	}
	if match := regexp.MustCompile(`^sha256 mismatch for (.+): got (.+), want (.+)$`).FindStringSubmatch(message); match != nil {
		return messagef("error.sha256_mismatch", language, match[1], match[2], match[3])
	}
	return message
}

// localizedError translates structured diagnostics and selected legacy error
// strings for users.
func localizedError(err error, language string) string {
	if diagnosticErr, ok := errors.AsType[interface {
		error
		MessageKey() string
		MessageArgs() []any
		Unwrap() error
	}](err); ok {
		args := slices.Clone(diagnosticErr.MessageArgs())
		if cause := diagnosticErr.Unwrap(); cause != nil {
			args = append(args, localizedError(cause, language))
		}
		text := messagef(diagnosticErr.MessageKey(), language, args...)
		if isAPIErrorKey(diagnosticErr.MessageKey()) {
			return withAPIErrorHint(text, language)
		}
		return text
	}
	return localizedErrorText(err.Error(), language)
}

// isAPIErrorKey reports whether an error key represents a CTyun API request
// failure that benefits from user-facing support guidance.
func isAPIErrorKey(key string) bool {
	switch key {
	case "error.api_http", "error.api_status", "error.api_request_failed":
		return true
	default:
		return false
	}
}

// withAPIErrorHint appends localized support guidance to a CTyun API request
// failure.
func withAPIErrorHint(message, language string) string {
	return message + "\n" + messageText("notice.api_support", language)
}

// parseGlobalOptions separates global options from command arguments. On failure
// it returns the options consumed so far for use in diagnostics.
func parseGlobalOptions(args []string) (globalOptions, []string, error) {
	// Inline-value insertion must not alter the caller's argument vector when it has spare capacity.
	args = slices.Clip(args)
	var opts globalOptions
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		original := arg
		if name, value, ok := strings.Cut(arg, "="); ok && slices.Contains([]string{
			"--output", "--cols", "--wait", "--table", "--timeout", "--config",
			"--profile", "--filter", "--sort", "--language", "--lang",
		}, name) {
			arg = name
			args = slices.Insert(args, i+1, value)
		}
		if canonical := canonicalGlobalOption(arg); canonical != "" {
			opts.Seen = append(opts.Seen, globalOptionUse{name: canonical, spelling: original})
		}
		switch arg {
		case "--output", "-o":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Output = args[i]
		case "--cols", "-c":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			// Commas can also occur in a localized label. Split nonempty lists
			// once the command's columns are known.
			opts.Columns = nil
			if strings.ContainsFunc(args[i], func(r rune) bool { return r != ',' && !unicode.IsSpace(r) }) {
				opts.Columns = []string{args[i]}
			}
		case "--no-header", "-H":
			opts.NoHeader = true
		case "--debug", "-d":
			opts.Debug = true
		case "--version", "-v":
			opts.Version = true
		case "--yes", "-y":
			opts.Yes = true
		case "--wait", "-w":
			i++
			if i >= len(args) || strings.TrimSpace(args[i]) == "" {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Waiter = args[i]
		case "--table", "-t":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Table = args[i]
		case "--timeout", "-T":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			timeout, err := strconv.Atoi(args[i])
			if err != nil || timeout <= 0 {
				return opts, nil, diagnostic.New("error.requires_positive_seconds", arg)
			}
			if err := durationlimit.CheckSeconds(timeout, arg); err != nil {
				return opts, nil, err
			}
			opts.Timeout = timeout
		case "--config", "-C":
			i++
			if i >= len(args) || args[i] == "" {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Config = args[i]
		case "--profile", "-P":
			i++
			if i >= len(args) || args[i] == "" {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Profile = args[i]
		case "--filter", "-f":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Filter = args[i]
		case "--sort", "-s":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Sort = args[i]
		case "--language", "--lang", "-l":
			i++
			if i >= len(args) {
				return opts, nil, diagnostic.New("error.requires_value", arg)
			}
			opts.Language = args[i]
		case "--help", "-h":
			opts.Help = true
		default:
			rest = append(rest, arg)
		}
	}
	if len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		return opts, nil, diagnostic.New("error.unknown_option", rest[0])
	}
	if err := validateOutputOption(opts.Output); err != nil {
		return opts, nil, err
	}
	if err := validateTableStyleOption(opts.Table); err != nil {
		return opts, nil, err
	}
	return opts, rest, nil
}

// canonicalGlobalOption resolves a supported shared option spelling.
func canonicalGlobalOption(name string) string {
	for _, option := range globalOptionsHelp {
		if name == option.Long || name == option.Short || slices.Contains(option.Aliases, name) {
			return strings.TrimPrefix(option.Long, "--")
		}
	}
	return ""
}

// validateGlobalOptionScope reports the first shared option that does not apply to the command.
func validateGlobalOptionScope(args []string, opts globalOptions) error {
	unsupportedRaw := opts.Output == "raw" && len(args) > 0 && slices.Contains([]string{"config", "doctor", "plugin", "plugins", "update", "upgrade", "version", "completion"}, args[0])
	if unsupportedRaw {
		// Only options before the last output selection can take precedence over its error.
		for i, option := range slices.Backward(opts.Seen) {
			if option.name == "output" {
				opts.Seen = opts.Seen[:i]
				break
			}
		}
	}
	for _, option := range opts.Seen {
		if !globalOptionAllowed(args, option.name) {
			return diagnostic.New("error.unknown_option", option.spelling)
		}
	}
	if unsupportedRaw {
		return diagnostic.New("error.unsupported_output", opts.Output)
	}
	return nil
}

// isOutputOption identifies explicit output requests shared by reports and plugin listings.
func isOutputOption(name string) bool {
	return name == "output" || name == "cols" || name == "no-header" || name == "filter" || name == "sort" || name == "table"
}

// globalOptionAllowed reports whether a shared option applies to a command.
func globalOptionAllowed(args []string, name string) bool {
	if name == "help" || name == "lang" || name == "config" || name == "profile" {
		return true
	}
	if name == "version" {
		return len(args) == 0
	}
	if len(args) == 0 {
		return false
	}
	command := args[0]
	isProduct := command != "version" && command != "help" && command != "completion" && command != "config" && command != "doctor" && command != "plugin" && command != "plugins" && command != "update" && command != "upgrade"
	if isProduct {
		return true
	}
	outputOption := isOutputOption(name)
	if command == "doctor" {
		if len(args) < 2 {
			return false
		}
		if args[1] == "local" {
			return outputOption
		}
		return args[1] == "network" && (outputOption || name == "timeout")
	}
	if command == "plugin" || command == "plugins" {
		if len(args) >= 2 && (args[1] == "list" || args[1] == "search") && outputOption {
			return true
		}
		return len(args) >= 2 && args[1] == "remove" && name == "yes"
	}
	if command == "config" {
		if len(args) >= 2 && args[1] == "explain" && outputOption {
			return true
		}
		return name == "yes" && ((len(args) >= 2 && args[1] == "reset") || (len(args) >= 3 && (args[1] == "profile" || args[1] == "profiles") && args[2] == "reset"))
	}
	return false
}

// validateOutputOption checks the finite global output renderer values.
func validateOutputOption(outputValue string) error {
	if outputValue == "" || outputValue == "table" || outputValue == "json" || outputValue == "raw" {
		return nil
	}
	return diagnostic.New("error.unsupported_output", outputValue)
}

// validateTableStyleOption checks the finite global table style values.
func validateTableStyleOption(style string) error {
	if style == "" || style == "bordered" || style == "compact" || style == "plain" {
		return nil
	}
	return diagnostic.New("error.unsupported_table_style", style)
}

// loadConfigBytes returns injected test config or reads an optional config file.
func loadConfigBytes(injected []byte, path string) ([]byte, error) {
	if len(injected) > 0 {
		return injected, nil
	}
	if path == "" {
		return nil, nil
	}
	data, err := readLockedConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// defaultConfigPath returns the user config path when a home directory is available.
func defaultConfigPath() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ctyun", "config.json")
	}
	return ""
}

// pluginRoot returns the user plugin root from config or the default home path.
func pluginRoot(configured string) string {
	if configured != "" {
		return configured
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ctyun", "plugins")
	}
	return ".ctyun/plugins"
}

// defaultPluginRoot locates the bundled plugin directory for development and
// tests.
func defaultPluginRoot() string {
	relative := "plugins"
	if _, err := os.Stat(relative); err == nil {
		return relative
	}
	_, file, _, ok := runtimeCaller(0)
	if !ok {
		return relative
	}
	// Tests and installed binaries may run outside the repo root; walk upward
	// from this source file so bundled plugin fixtures remain discoverable.
	dir := filepath.Dir(file)
	for {
		candidate := filepath.Join(dir, relative)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return relative
		}
		dir = parent
	}
}
