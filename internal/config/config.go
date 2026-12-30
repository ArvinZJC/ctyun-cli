/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package config loads CTyun CLI credentials and profile configuration.
package config

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
)

// CredentialSource records where one resolved credential value came from.
type CredentialSource string

const (
	// credentialSourceEnv identifies a key supplied by CTYUN_AK or CTYUN_SK.
	credentialSourceEnv CredentialSource = "env"
	// credentialSourceConfig covers keys saved in a profile or inherited from the top level.
	credentialSourceConfig CredentialSource = "config"
)

// Credentials contains resolved CTyun AK/SK values for request signing.
type Credentials struct {
	AccessKey       string
	SecretKey       string
	AccessKeySource CredentialSource
	SecretKeySource CredentialSource
}

// UsesConfig reports whether either credential value came from config.
func (c Credentials) UsesConfig() bool {
	return c.AccessKeySource == credentialSourceConfig || c.SecretKeySource == credentialSourceConfig
}

// Config holds the settings the CLI supports. Other JSON fields stay out of
// configuration displays and are recovered from the original file on save.
type Config struct {
	ActiveProfileName     string             `json:"active_profile,omitempty"`
	AccessKey             string             `json:"ak,omitempty"`
	SecretKey             string             `json:"sk,omitempty"`
	WarnConfigCredentials *bool              `json:"warn_config_credentials,omitempty"`
	WarnDeprecated        *bool              `json:"warn_deprecated,omitempty"`
	Profiles              map[string]Profile `json:"profiles,omitempty"`
}

// Profile contains user-selectable defaults for command execution.
type Profile struct {
	Region                string `json:"region,omitempty"`
	Language              string `json:"language,omitempty"`
	EndpointURL           string `json:"endpoint_url,omitempty"`
	TimeoutSeconds        int    `json:"timeout_seconds,omitempty"`
	AccessKey             string `json:"ak,omitempty"`
	SecretKey             string `json:"sk,omitempty"`
	WarnConfigCredentials *bool  `json:"warn_config_credentials,omitempty"`
	WarnDeprecated        *bool  `json:"warn_deprecated,omitempty"`
}

// ResolveCredentials resolves CTYUN_AK and CTYUN_SK with profile config
// fallbacks.
func ResolveCredentials(getenv func(string) string, profile Profile) (Credentials, error) {
	accessKey, accessKeySource := credentialValue(getenv("CTYUN_AK"), profile.AccessKey)
	secretKey, secretKeySource := credentialValue(getenv("CTYUN_SK"), profile.SecretKey)
	if accessKey == "" || secretKey == "" {
		return Credentials{}, diagnostic.New("error.missing_credentials")
	}
	return Credentials{
		AccessKey:       accessKey,
		SecretKey:       secretKey,
		AccessKeySource: accessKeySource,
		SecretKeySource: secretKeySource,
	}, nil
}

// ShouldWarnConfigCredentials reports whether config-backed credentials should
// emit a runtime warning.
func ShouldWarnConfigCredentials(getenv func(string) string, profile Profile) bool {
	if value := strings.TrimSpace(getenv("CTYUN_WARN_CONFIG_CREDENTIALS")); value != "" {
		return parseWarningBool(value, true)
	}
	if profile.WarnConfigCredentials != nil {
		return *profile.WarnConfigCredentials
	}
	return true
}

// ShouldWarnDeprecated reports whether deprecated metadata should emit runtime
// warnings.
func ShouldWarnDeprecated(getenv func(string) string, profile Profile) bool {
	if value := strings.TrimSpace(getenv("CTYUN_WARN_DEPRECATED")); value != "" {
		return parseWarningBool(value, true)
	}
	if profile.WarnDeprecated != nil {
		return *profile.WarnDeprecated
	}
	return true
}

// ApplyProfileDefaults fills profile fields from global config fallbacks.
func (c Config) ApplyProfileDefaults(profile Profile) Profile {
	if profile.AccessKey == "" {
		profile.AccessKey = c.AccessKey
	}
	if profile.SecretKey == "" {
		profile.SecretKey = c.SecretKey
	}
	if profile.WarnConfigCredentials == nil {
		profile.WarnConfigCredentials = c.WarnConfigCredentials
	}
	if profile.WarnDeprecated == nil {
		profile.WarnDeprecated = c.WarnDeprecated
	}
	return profile
}

// Load rejects lossy text conversions and unsupported secret material before
// returning the decoded profile configuration.
func Load(raw []byte) (Config, error) {
	if !validConfigText(raw) {
		return Config{}, diagnostic.New("error.config_invalid_unicode")
	}
	if containsUnsupportedSecret(raw) {
		return Config{}, diagnostic.New("error.config_unsupported_secret")
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, diagnostic.Wrap("error.parse_config", err)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]Profile)
	}
	return cfg, nil
}

// MarshalUpdate keeps unrelated JSON fields in the file without exposing them
// through Config, Profile or their normal JSON representations.
func (c Config) MarshalUpdate(previous []byte) ([]byte, error) {
	var top map[string]json.RawMessage
	var stored struct {
		Profiles map[string]map[string]json.RawMessage `json:"profiles"`
	}
	if len(previous) != 0 {
		if err := json.Unmarshal(previous, &top); err != nil {
			return nil, diagnostic.Wrap("error.parse_config", err)
		}
		// Decode the profile map with the same case matching and merge rules as Load.
		if err := json.Unmarshal(previous, &stored); err != nil {
			return nil, diagnostic.Wrap("error.parse_config", err)
		}
	}
	removeKnownSettings[Config](top)
	for name, fields := range stored.Profiles {
		removeKnownSettings[Profile](fields)
		if _, keep := c.Profiles[name]; !keep || len(fields) == 0 {
			delete(stored.Profiles, name)
		}
	}
	if len(top) == 0 && len(stored.Profiles) == 0 {
		return json.MarshalIndent(c, "", "  ")
	}

	// Config and its retained profiles always encode as JSON objects. Decode
	// only this typed data. Leave the extra values as raw JSON, including any
	// numbers outside the range of float64.
	data, _ := json.Marshal(c)
	decoded, _ := jsonvalue.Decode(data)
	document := decoded.(map[string]any)
	for key, value := range top {
		document[key] = value
	}
	for name, fields := range stored.Profiles {
		profile := document["profiles"].(map[string]any)[name].(map[string]any)
		for key, value := range fields {
			profile[key] = value
		}
	}
	return json.MarshalIndent(document, "", "  ")
}

// removeKnownSettings drops every spelling that the JSON decoder accepts for
// a setting so that a mixed-case key cannot restore a value after an unset.
func removeKnownSettings[T Config | Profile](fields map[string]json.RawMessage) {
	for field := range reflect.TypeFor[T]().Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		for name := range fields {
			if strings.EqualFold(name, key) {
				delete(fields, name)
			}
		}
	}
}

// validConfigText checks the two cases where encoding/json silently substitutes
// U+FFFD. Leave ordinary JSON syntax errors to the decoder.
func validConfigText(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	for {
		i := bytes.IndexByte(raw, '\\')
		if i < 0 || len(raw)-i < 6 {
			return true
		}
		raw = raw[i:]
		if raw[1] != 'u' {
			// Consume both bytes so an escaped backslash cannot start a pair.
			raw = raw[2:]
			continue
		}
		first, err := strconv.ParseUint(string(raw[2:6]), 16, 16)
		raw = raw[6:]
		if err != nil || !utf16.IsSurrogate(rune(first)) {
			continue
		}
		if len(raw) < 6 || raw[0] != '\\' || raw[1] != 'u' {
			return false
		}
		second, err := strconv.ParseUint(string(raw[2:6]), 16, 16)
		if err != nil || utf16.DecodeRune(rune(first), rune(second)) == utf8.RuneError {
			return false
		}
		raw = raw[6:]
	}
}

// ActiveProfile returns the explicitly configured profile, or the only profile
// when exactly one exists.
func (c Config) ActiveProfile() (Profile, bool) {
	if c.ActiveProfileName != "" {
		profile, ok := c.Profiles[c.ActiveProfileName]
		return profile, ok
	}
	var active Profile
	count := 0
	for _, profile := range c.Profiles {
		active = profile
		count++
	}
	if count != 1 {
		return Profile{}, false
	}
	return active, true
}

// credentialValue applies environment before config fallback precedence.
func credentialValue(envValue, configValue string) (string, CredentialSource) {
	resolved := firstCandidate(
		candidate{value: envValue, source: Source{Kind: SourceEnvironment}},
		candidate{value: configValue, source: Source{Kind: SourceConfig}},
	)
	switch resolved.source.Kind {
	case SourceEnvironment:
		return resolved.value, credentialSourceEnv
	case SourceConfig:
		return resolved.value, credentialSourceConfig
	default:
		return "", ""
	}
}

// parseWarningBool parses common boolean strings and falls back on invalid
// values.
func parseWarningBool(value string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

// containsUnsupportedSecret checks all fields, including metadata whose
// numbers can exceed the range of float64. Load reports malformed JSON.
func containsUnsupportedSecret(raw []byte) bool {
	decoded, err := jsonvalue.Decode(raw)
	if err != nil {
		return false
	}
	return valueContainsSecretKey(decoded, nil)
}

// valueContainsSecretKey checks credential locations and spellings. JSON
// decoding ignores case for struct fields but does not strip underscores.
func valueContainsSecretKey(value any, path []string) bool {
	object, ok := value.(map[string]any)
	if !ok {
		values, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range values {
			if valueContainsSecretKey(item, path) {
				return true
			}
		}
		return false
	}

	for key, item := range object {
		// Direct children of profiles are user-selected names. Their fields still need validation.
		if len(path) != 1 || path[0] != "profiles" {
			normalized := strings.ToLower(strings.ReplaceAll(key, "_", ""))
			if normalized == "ak" || normalized == "sk" {
				if !strings.EqualFold(key, normalized) || !allowedCredentialPath(path) {
					return true
				}
			} else if normalized == "accesskey" || strings.Contains(normalized, "secret") {
				return true
			}
		}
		if valueContainsSecretKey(item, append(path, key)) {
			return true
		}
	}
	return false
}

// allowedCredentialPath permits ak/sk only at top level or directly inside a
// profile object.
func allowedCredentialPath(path []string) bool {
	if len(path) == 0 {
		return true
	}
	return len(path) == 2 && path[0] == "profiles"
}
