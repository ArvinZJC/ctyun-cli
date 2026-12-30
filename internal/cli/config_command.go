/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/durationlimit"
	"github.com/ArvinZJC/ctyun-cli/internal/staging"
)

// credentialMask is the fixed middle segment for displayed AK/SK values.
const credentialMask = "*****"

// configSecretKeys returns credential keys accepted by set-secret.
func configSecretKeys() []string {
	return []string{"ak", "sk"}
}

// validConfigSecretKey reports whether key is accepted by set-secret.
func validConfigSecretKey(key string) bool {
	return slices.Contains(configSecretKeys(), key)
}

// runConfigCommand dispatches configuration changes and shows full group
// help when no subcommand is supplied.
func runConfigCommand(stdout, stderr io.Writer, stdin io.Reader, args []string, opts globalOptions, input configCommandInput) error {
	if len(args) == 0 {
		_, err := printCoreHelp(stdout, []string{"config"}, opts.Language)
		return err
	}
	switch args[0] {
	case "path":
		if err := validatePositionalArguments(args[1:], nil, 0, 0); err != nil {
			return err
		}
		return runConfigPath(stdout, input.Path)
	case "show":
		return runConfigShow(stdout, args[1:], opts, input.Raw)
	case "explain":
		return runConfigExplain(stdout, args[1:], opts, input)
	case "set":
		return runConfigSet(stdout, input.Raw, input.Path, opts.Profile, args[1:], opts.Language)
	case "unset":
		return runConfigUnset(stdout, input.Raw, input.Path, opts.Profile, args[1:], opts.Language)
	case "profile", "profiles":
		return runConfigProfile(stdout, stderr, stdin, input.Raw, input.Path, opts, args[0], args[1:])
	case "reset":
		if err := validatePositionalArguments(args[1:], nil, 0, 0); err != nil {
			return err
		}
		return runConfigReset(stdout, stderr, stdin, input.Raw, input.Path, opts)
	default:
		return commandBoundaryError([]string{"config", args[0]})
	}
}

// printConfigHelp writes structured help for config commands.
func printConfigHelp(stdout io.Writer, args []string, language string) (bool, error) {
	if len(args) == 1 {
		writer := newOutputWriter(stdout)
		writer.Line(helpPageText("config.description", language))
		writer.Format("\n%s:\n", helpText("usage.heading", language))
		writer.Lines(
			"  ctyun [global options] config <subcommand>",
			"  ctyun help config <subcommand>",
		)
		writeConfigSubcommandList(writer, configSubcommandSummaries(), language)
		return true, writer.Err()
	}
	if len(args) < 2 {
		return false, nil
	}
	if args[1] == "profile" || args[1] == "profiles" {
		return printConfigProfileHelp(stdout, args, language)
	}
	for _, command := range configSubcommandSummaries() {
		if subcommandMatches(command, args[1]) {
			if err := validatePositionalArguments(args[2:], nil, 0, 0); err != nil {
				return true, err
			}
			return true, printConfigSubcommandHelp(stdout, command, false, language)
		}
	}
	return true, commandBoundaryError(args[:2])
}

// printConfigProfileHelp writes structured help for profile config commands.
func printConfigProfileHelp(stdout io.Writer, args []string, language string) (bool, error) {
	if len(args) == 2 {
		writer := newOutputWriter(stdout)
		writer.Line(helpPageText("config.profile.description", language))
		writer.Format("\n%s:\n", helpText("usage.heading", language))
		writer.Lines(
			"  ctyun [global options] config profile <subcommand>",
			"  ctyun [global options] config profiles <subcommand>",
			"  ctyun help config profile <subcommand>",
			"  ctyun help config profiles <subcommand>",
		)
		writeConfigSubcommandList(writer, configProfileSubcommandSummaries(), language)
		return true, writer.Err()
	}
	for _, command := range configProfileSubcommandSummaries() {
		if subcommandMatches(command, args[2]) {
			if err := validatePositionalArguments(args[3:], nil, 0, 0); err != nil {
				return true, err
			}
			return true, printConfigSubcommandHelp(stdout, command, true, language)
		}
	}
	return true, commandBoundaryError(args[:3])
}

// writeConfigSubcommandList writes aligned config subcommand help rows.
func writeConfigSubcommandList(writer *outputWriter, commands []subcommandHelp, language string) {
	writer.Format("\n%s:\n", helpText("subcommands.heading", language))
	rows := make([]helpRow, 0, len(commands))
	for _, command := range commands {
		rows = append(rows, helpRow{
			Name:        subcommandNames(command),
			Description: helpText(command.DescriptionKey, language),
			SortKey:     command.Name,
		})
	}
	sortHelpRows(rows)
	writeAlignedHelpRows(writer, rows, "  ")
}

// printConfigSubcommandHelp writes usage and options for one config subcommand.
func printConfigSubcommandHelp(stdout io.Writer, command subcommandHelp, profileOnly bool, language string) error {
	writer := newOutputWriter(stdout)
	writeSubcommandHelpPage(writer, command, language)
	if command.Name == "set" || command.Name == "unset" {
		writeConfigKeyHelp(writer, profileOnly, command.Name == "set", language)
	}
	return writer.Err()
}

// configSubcommandSummaries returns help definitions for config subcommands.
func configSubcommandSummaries() []subcommandHelp {
	return []subcommandHelp{
		{
			Name:           "explain",
			DescriptionKey: "config.explain.description",
			Usage:          []string{globalUsage("config explain [{key}]")},
			Arguments:      []commandArgumentSummary{{Name: "{key}", Key: "argument.config_explain_key"}},
		},
		{Name: "path", DescriptionKey: "config.path.description", Usage: []string{globalUsage("config path")}},
		{Name: "show", DescriptionKey: "config.show.description", Usage: []string{globalUsage("config show")}},
		{
			Name:           "set",
			DescriptionKey: "config.set.description",
			Usage:          []string{globalUsage("config set {key} {value}")},
			Arguments: []commandArgumentSummary{
				{Name: "{key}", Key: "argument.config_key"},
				{Name: "{value}", Key: "argument.config_value"},
			},
		},
		{
			Name:           "unset",
			DescriptionKey: "config.unset.description",
			Usage:          []string{globalUsage("config unset {key}")},
			Arguments:      []commandArgumentSummary{{Name: "{key}", Key: "argument.config_key"}},
		},
		{Name: "profile", Aliases: []string{"profiles"}, DescriptionKey: "config.profile.description", Usage: []string{globalUsage("config profile <subcommand>")}},
		{Name: "reset", DescriptionKey: "config.reset.description", Usage: []string{globalUsage("config reset")}},
	}
}

// configProfileSubcommandSummaries returns help definitions for profile config
// subcommands.
func configProfileSubcommandSummaries() []subcommandHelp {
	return []subcommandHelp{
		{Name: "list", DescriptionKey: "config.profile.list.description", Usage: []string{globalUsage("config profile list")}},
		{
			Name:           "use",
			DescriptionKey: "config.profile.use.description",
			Usage:          []string{globalUsage("config profile use {name}")},
			Arguments:      []commandArgumentSummary{{Name: "{name}", Key: "argument.profile_name"}},
		},
		{
			Name:           "set",
			DescriptionKey: "config.profile.set.description",
			Usage: []string{
				globalUsage("config profile set {name} {key=value}"),
				globalUsage("config profile set {name} {key} {value}"),
			},
			Arguments: []commandArgumentSummary{
				{Name: "{name}", Key: "argument.profile_name"},
				{Name: "{key}", Key: "argument.config_key"},
				{Name: "{value}", Key: "argument.config_value"},
			},
		},
		{
			Name:           "unset",
			DescriptionKey: "config.profile.unset.description",
			Usage:          []string{globalUsage("config profile unset {name} {key}")},
			Arguments: []commandArgumentSummary{
				{Name: "{name}", Key: "argument.profile_name"},
				{Name: "{key}", Key: "argument.config_key"},
			},
		},
		{
			Name:           "set-secret",
			DescriptionKey: "config.profile.set_secret.description",
			Usage:          []string{globalUsage("config profile set-secret {name} {ak|sk} --from-stdin")},
			Arguments: []commandArgumentSummary{
				{Name: "{name}", Key: "argument.profile_name"},
				{Name: "{ak|sk}", Key: "argument.profile_secret"},
			},
			Options: []pluginOptionSummary{
				{Name: "--from-stdin", Key: "config.option.from_stdin"},
			},
		},
		{
			Name:           "reset",
			DescriptionKey: "config.profile.reset.description",
			Usage:          []string{globalUsage("config profile reset {name}")},
			Arguments:      []commandArgumentSummary{{Name: "{name}", Key: "argument.profile_name"}},
		},
	}
}

// runConfigPath prints the resolved config path.
func runConfigPath(stdout io.Writer, path string) error {
	if path == "" {
		return diagnostic.New("error.config_path_unavailable")
	}
	_, err := fmt.Fprintln(stdout, path)
	return err
}

// runConfigShow prints redacted config JSON.
func runConfigShow(stdout io.Writer, args []string, opts globalOptions, raw []byte) error {
	if err := validatePositionalArguments(args, nil, 0, 0); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if opts.Profile != "" {
		profile, ok := cfg.Profiles[opts.Profile]
		if !ok {
			return diagnostic.New("error.profile_not_found", opts.Profile)
		}
		return writeJSON(stdout, redactProfile(profile), true)
	}
	return writeJSON(stdout, redactConfig(cfg), true)
}

// runConfigSet writes one global or profile-scoped config key.
func runConfigSet(stdout io.Writer, raw []byte, path, profileName string, args []string, language string) error {
	if err := validatePositionalArguments(args, []string{"key", "value"}, 2, 2); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if profileName != "" {
		if err := setProfileValue(&cfg, profileName, args[0], args[1]); err != nil {
			return err
		}
	} else if err := setGlobalConfigValue(&cfg, args[0], args[1]); err != nil {
		return err
	}
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configUpdatedMessage(language, args[0]))
	return err
}

// runConfigUnset clears one global or profile-scoped config key.
func runConfigUnset(stdout io.Writer, raw []byte, path, profileName string, args []string, language string) error {
	if err := validatePositionalArguments(args, []string{"key"}, 1, 1); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if profileName != "" {
		if err := unsetProfileValue(&cfg, profileName, args[0]); err != nil {
			return err
		}
	} else if err := unsetGlobalConfigValue(&cfg, args[0]); err != nil {
		return err
	}
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configUnsetMessage(language, args[0]))
	return err
}

// runConfigProfile handles both profile group spellings for help and execution.
func runConfigProfile(stdout, stderr io.Writer, stdin io.Reader, raw []byte, path string, opts globalOptions, group string, args []string) error {
	if len(args) == 0 {
		_, err := printCoreHelp(stdout, []string{"config", group}, opts.Language)
		return err
	}
	switch args[0] {
	case "list":
		if err := validatePositionalArguments(args[1:], nil, 0, 0); err != nil {
			return err
		}
		return runConfigProfileList(stdout, raw)
	case "use":
		return runConfigProfileUse(stdout, raw, path, args[1:], opts.Language)
	case "set":
		return runConfigProfileSet(stdout, raw, path, args[1:], opts.Language)
	case "unset":
		return runConfigProfileUnset(stdout, raw, path, args[1:], opts.Language)
	case "set-secret":
		return runConfigProfileSetSecret(stdout, stdin, raw, path, args[1:], opts.Language)
	case "reset":
		return runConfigProfileReset(stdout, stderr, stdin, raw, path, opts, args[1:])
	default:
		return commandBoundaryError([]string{"config", group, args[0]})
	}
}

// runConfigProfileList prints configured profiles with the active one marked.
func runConfigProfileList(stdout io.Writer, raw []byte) error {
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		marker := " "
		if name == cfg.ActiveProfileName {
			marker = "*"
		}
		if _, err := fmt.Fprintf(stdout, "%s %s\n", marker, name); err != nil {
			return err
		}
	}
	return nil
}

// runConfigProfileUse persists the active profile name.
func runConfigProfileUse(stdout io.Writer, raw []byte, path string, args []string, language string) error {
	if err := validatePositionalArguments(args, []string{"name"}, 1, 1); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if _, ok := cfg.Profiles[args[0]]; !ok {
		return diagnostic.New("error.profile_not_found", args[0])
	}
	cfg.ActiveProfileName = args[0]
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configActiveProfileMessage(language, args[0]))
	return err
}

// runConfigProfileSet writes a profile key using either key=value or key value.
func runConfigProfileSet(stdout io.Writer, raw []byte, path string, args []string, language string) error {
	if err := validatePositionalArguments(args, []string{"name", "key", "value"}, 2, 3); err != nil {
		return err
	}
	name := args[0]
	key, value, err := profileSetPair(args[1:])
	if err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if err := setProfileValue(&cfg, name, key, value); err != nil {
		return err
	}
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configProfileUpdatedMessage(language, name, key))
	return err
}

// runConfigProfileUnset clears one profile key.
func runConfigProfileUnset(stdout io.Writer, raw []byte, path string, args []string, language string) error {
	if err := validatePositionalArguments(args, []string{"name", "key"}, 2, 2); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	if err := unsetProfileValue(&cfg, args[0], args[1]); err != nil {
		return err
	}
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configProfileUnsetMessage(language, args[0], args[1]))
	return err
}

// runConfigProfileSetSecret writes a profile credential without letting an
// empty input stream clear the saved value and activate a global fallback.
func runConfigProfileSetSecret(stdout io.Writer, stdin io.Reader, raw []byte, path string, args []string, language string) error {
	parsed, err := parseCommandTokens(args, []commandOption{{Name: "from-stdin"}})
	if err != nil {
		return err
	}
	if err := validatePositionalArguments(parsed.Positionals, []string{"name", "ak|sk"}, 2, 2); err != nil {
		return err
	}
	if !parsed.Present["from-stdin"] {
		return diagnostic.New("error.missing_required_flag", "from-stdin")
	}
	name, secretKey := parsed.Positionals[0], parsed.Positionals[1]
	if !validConfigSecretKey(secretKey) {
		return diagnostic.New("error.unsupported_secret_key", secretKey)
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	value := strings.TrimRight(string(data), "\r\n")
	if value == "" {
		return diagnostic.New("error.empty_stdin_credential")
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	_ = setProfileValue(&cfg, name, secretKey, value)
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configProfileUpdatedMessage(language, name, secretKey))
	return err
}

// runConfigProfileReset deletes one profile after explicit confirmation.
func runConfigProfileReset(stdout, stderr io.Writer, stdin io.Reader, raw []byte, path string, opts globalOptions, args []string) error {
	if err := validatePositionalArguments(args, []string{"name"}, 1, 1); err != nil {
		return err
	}
	if err := confirmDangerousOperation(stderr, stdin, opts, "config profile reset"); err != nil {
		return err
	}
	cfg, err := mutableConfig(raw)
	if err != nil {
		return err
	}
	delete(cfg.Profiles, args[0])
	if cfg.ActiveProfileName == args[0] {
		cfg.ActiveProfileName = ""
	}
	if err := writeConfigFile(path, cfg, raw); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, configProfileResetMessage(opts.Language, args[0]))
	return err
}

// runConfigReset backs up and removes the confirmed snapshot while holding its file lock.
func runConfigReset(stdout, stderr io.Writer, stdin io.Reader, expected []byte, path string, opts globalOptions) error {
	if err := confirmDangerousOperation(stderr, stdin, opts, "config reset"); err != nil {
		return err
	}
	if path == "" {
		return diagnostic.New("error.config_path_unavailable")
	}
	var backupPath string
	err := withLockedConfig(path, configCheckReadFlags, true, func(file *os.File) error {
		if expected == nil {
			return errConfigChanged
		}
		original, err := checkConfigSnapshot(file, path, expected)
		if err != nil {
			return err
		}
		backupPath, err = backupLockedConfig(file, expected)
		if err != nil {
			return err
		}
		current, err := os.Stat(path)
		if err != nil || !sameConfigSnapshot(original, current) {
			return errConfigChanged
		}
		return os.Remove(path)
	})
	if errors.Is(err, os.ErrNotExist) {
		if expected != nil {
			return errConfigChanged
		}
		_, err = fmt.Fprintln(stdout, configAlreadyResetMessage(opts.Language))
	} else if err == nil {
		_, err = fmt.Fprintln(stdout, configResetMessage(opts.Language, backupPath))
	}
	return err
}

// mutableConfig loads config bytes or returns an empty mutable config.
func mutableConfig(raw []byte) (coreconfig.Config, error) {
	if len(raw) == 0 {
		return coreconfig.Config{Profiles: make(map[string]coreconfig.Profile)}, nil
	}
	return coreconfig.Load(raw)
}

// writeConfigFile publishes the first complete config or updates an existing locked file in place.
func writeConfigFile(path string, cfg coreconfig.Config, expected []byte) error {
	if path == "" {
		return diagnostic.New("error.config_path_unavailable")
	}
	data, err := validatedConfigJSON(cfg, expected)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(staging.Directory(path), 0o755); err != nil {
		return err
	}
	if expected == nil {
		return createConfigFile(path, data)
	}
	err = withLockedConfig(path, os.O_RDWR, true, func(file *os.File) error {
		if _, err := checkConfigSnapshot(file, path, expected); err != nil {
			return err
		}
		return replaceConfigContents(file, data, expected)
	})
	if errors.Is(err, os.ErrNotExist) {
		return errConfigChanged
	}
	return err
}

// writeConfigAt is the filesystem write boundary for config replacement and recovery.
var writeConfigAt = (*os.File).WriteAt

// replaceConfigContents restores overwritten bytes when a write or final truncation fails.
func replaceConfigContents(file *os.File, data, original []byte) error {
	_, err := writeConfigAt(file, data, 0)
	if err == nil && len(data) < len(original) {
		err = file.Truncate(int64(len(data)))
	}
	if err == nil {
		return nil
	}
	// A failed filesystem write can change the file even when WriteAt reports zero bytes.
	_, restoreErr := writeConfigAt(file, original, 0)
	return errors.Join(err, restoreErr, file.Truncate(int64(len(original))))
}

// validatedConfigJSON checks the edited settings and verifies that the full
// document, including any retained metadata, can be loaded before saving.
func validatedConfigJSON(cfg coreconfig.Config, previous []byte) ([]byte, error) {
	if err := validateConfigForWrite(cfg); err != nil {
		return nil, err
	}
	data, err := cfg.MarshalUpdate(previous)
	if err != nil {
		return nil, err
	}
	if _, err := coreconfig.Load(data); err != nil {
		return nil, diagnostic.Wrap("error.validate_config", err)
	}
	return append(data, '\n'), nil
}

// validateConfigForWrite checks semantic constraints and rejects invalid input
// before JSON encoding can replace bytes in credentials or profile names.
func validateConfigForWrite(cfg coreconfig.Config) error {
	if !utf8.ValidString(cfg.AccessKey) || !utf8.ValidString(cfg.SecretKey) {
		return diagnostic.New("error.config_invalid_unicode")
	}
	if cfg.ActiveProfileName != "" {
		if _, ok := cfg.Profiles[cfg.ActiveProfileName]; !ok {
			return diagnostic.New("error.active_profile_missing", cfg.ActiveProfileName)
		}
	}
	for name, profile := range cfg.Profiles {
		for _, value := range []string{name, profile.Region, profile.EndpointURL, profile.AccessKey, profile.SecretKey} {
			if !utf8.ValidString(value) {
				return diagnostic.New("error.config_invalid_unicode")
			}
		}
		if strings.TrimSpace(name) == "" {
			return diagnostic.New("error.profile_name_empty")
		}
		if err := durationlimit.CheckSeconds(profile.TimeoutSeconds, "timeout_seconds"); err != nil {
			return err
		}
		if profile.TimeoutSeconds < 0 {
			return diagnostic.New("error.profile_timeout_negative", name)
		}
		if profile.Language != "" && !validConfigLanguage(profile.Language) {
			return diagnostic.New("error.profile_language_unsupported", name, profile.Language)
		}
	}
	return nil
}

// validConfigLanguage reports whether language is accepted in config files.
func validConfigLanguage(language string) bool {
	switch language {
	case "zh-CN", "en-US", "en-GB":
		return true
	default:
		return false
	}
}

// writeJSON writes compact or indented JSON followed by a newline.
func writeJSON(stdout io.Writer, value any, indent bool) error {
	var (
		data []byte
		err  error
	)
	if indent {
		data, err = json.MarshalIndent(value, "", "  ")
	} else {
		data, err = json.Marshal(value)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s\n", data)
	return err
}

// redactConfig returns a display copy with credential values redacted.
func redactConfig(cfg coreconfig.Config) coreconfig.Config {
	if cfg.AccessKey != "" {
		cfg.AccessKey = maskCredentialValue(cfg.AccessKey)
	}
	if cfg.SecretKey != "" {
		cfg.SecretKey = maskCredentialValue(cfg.SecretKey)
	}
	for name, profile := range cfg.Profiles {
		cfg.Profiles[name] = redactProfile(profile)
	}
	return cfg
}

// redactProfile returns a display copy with credential values redacted.
func redactProfile(profile coreconfig.Profile) coreconfig.Profile {
	if profile.AccessKey != "" {
		profile.AccessKey = maskCredentialValue(profile.AccessKey)
	}
	if profile.SecretKey != "" {
		profile.SecretKey = maskCredentialValue(profile.SecretKey)
	}
	return profile
}

// maskCredentialValue reveals at most two bytes at each end. Hide both ends
// if either fragment would split a UTF-8 character.
func maskCredentialValue(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return credentialMask
	}
	prefix, suffix := value[:2], value[len(value)-2:]
	if !utf8.ValidString(prefix) || !utf8.ValidString(suffix) {
		return credentialMask
	}
	return prefix + credentialMask + suffix
}

// setGlobalConfigValue writes one top-level config value.
func setGlobalConfigValue(cfg *coreconfig.Config, key, value string) error {
	switch key {
	case "active_profile":
		if value != "" {
			if _, ok := cfg.Profiles[value]; !ok {
				return diagnostic.New("error.profile_not_found", value)
			}
		}
		cfg.ActiveProfileName = value
	case "ak":
		cfg.AccessKey = value
	case "sk":
		cfg.SecretKey = value
	case "warn_config_credentials":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return diagnostic.Wrap("error.parse_warn_config_credentials", err)
		}
		cfg.WarnConfigCredentials = &parsed
	case "warn_deprecated":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return diagnostic.Wrap("error.parse_warn_deprecated", err)
		}
		cfg.WarnDeprecated = &parsed
	default:
		return diagnostic.New("error.unsupported_global_config_key", key)
	}
	return nil
}

// unsetGlobalConfigValue clears one top-level config value.
func unsetGlobalConfigValue(cfg *coreconfig.Config, key string) error {
	switch key {
	case "active_profile":
		cfg.ActiveProfileName = ""
	case "ak":
		cfg.AccessKey = ""
	case "sk":
		cfg.SecretKey = ""
	case "warn_config_credentials":
		cfg.WarnConfigCredentials = nil
	case "warn_deprecated":
		cfg.WarnDeprecated = nil
	default:
		return diagnostic.New("error.unsupported_global_config_key", key)
	}
	return nil
}

// setProfileValue writes one profile value, creating the profile when needed.
func setProfileValue(cfg *coreconfig.Config, name, key, value string) error {
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]coreconfig.Profile)
	}
	profile := cfg.Profiles[name]
	if err := applyProfileValue(&profile, key, value); err != nil {
		return err
	}
	cfg.Profiles[name] = profile
	return nil
}

// unsetProfileValue clears one profile value.
func unsetProfileValue(cfg *coreconfig.Config, name, key string) error {
	profile, ok := cfg.Profiles[name]
	if !ok {
		return diagnostic.New("error.profile_not_found", name)
	}
	if err := clearProfileValue(&profile, key); err != nil {
		return err
	}
	cfg.Profiles[name] = profile
	return nil
}

// applyProfileValue writes one supported profile field.
func applyProfileValue(profile *coreconfig.Profile, key, value string) error {
	switch key {
	case "region":
		profile.Region = value
	case "language":
		profile.Language = value
	case "endpoint_url":
		profile.EndpointURL = value
	case "timeout_seconds":
		seconds, err := strconv.Atoi(value)
		if err != nil {
			return diagnostic.Wrap("error.parse_timeout_seconds", err)
		}
		profile.TimeoutSeconds = seconds
	case "ak":
		profile.AccessKey = value
	case "sk":
		profile.SecretKey = value
	case "warn_config_credentials":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return diagnostic.Wrap("error.parse_warn_config_credentials", err)
		}
		profile.WarnConfigCredentials = &parsed
	case "warn_deprecated":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return diagnostic.Wrap("error.parse_warn_deprecated", err)
		}
		profile.WarnDeprecated = &parsed
	default:
		return diagnostic.New("error.unsupported_profile_config_key", key)
	}
	return nil
}

// clearProfileValue clears one supported profile field.
func clearProfileValue(profile *coreconfig.Profile, key string) error {
	switch key {
	case "region":
		profile.Region = ""
	case "language":
		profile.Language = ""
	case "endpoint_url":
		profile.EndpointURL = ""
	case "timeout_seconds":
		profile.TimeoutSeconds = 0
	case "ak":
		profile.AccessKey = ""
	case "sk":
		profile.SecretKey = ""
	case "warn_config_credentials":
		profile.WarnConfigCredentials = nil
	case "warn_deprecated":
		profile.WarnDeprecated = nil
	default:
		return diagnostic.New("error.unsupported_profile_config_key", key)
	}
	return nil
}

// profileSetPair parses profile set arguments.
func profileSetPair(args []string) (string, string, error) {
	if len(args) == 1 {
		key, value, ok := strings.Cut(args[0], "=")
		if !ok || key == "" {
			return "", "", diagnostic.New("error.missing_required_argument", "value")
		}
		return key, value, nil
	}
	return args[0], args[1], nil
}

// backupLockedConfig finishes the private copy and rechecks the source before
// making a backup visible. A concurrent creator keeps its chosen suffix.
func backupLockedConfig(source *os.File, data []byte) (string, error) {
	path := source.Name()
	backup := path + ".bak"
	err := staging.WithFile(path, ".ctyun-backup-", func(file staging.File) error {
		if err := writeConfigBackup(file.File, data); err != nil {
			return err
		}
		staged, err := os.Lstat(file.Name())
		if err != nil || staged.Size() != int64(len(data)) {
			return errConfigChanged
		}
		for i := 1; ; i++ {
			if i > 1 {
				backup = fmt.Sprintf("%s.bak.%d", path, i)
			}
			if _, err := os.Lstat(backup); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return err
			}
			if _, err := checkConfigSnapshot(source, path, data); err != nil {
				return err
			}
			err := publishNewConfig(file, backup)
			if errors.Is(err, os.ErrExist) {
				continue
			}
			if err != nil {
				return err
			}
			if !file.Published(backup, staged) {
				return errConfigChanged
			}
			return nil
		}
	})
	return backup, err
}

// writeConfigBackup writes the snapshot and closes its file even when writing fails.
var writeConfigBackup = func(file *os.File, data []byte) error {
	_, writeErr := file.Write(data)
	return errors.Join(writeErr, file.Close())
}
