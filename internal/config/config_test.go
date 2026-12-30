/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package config

import (
	"fmt"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
)

// TestResolveCredentialsUsesOfficialEnvNames checks that CTYUN_AK and CTYUN_SK
// supply both keys and leave UsesConfig false.
func TestResolveCredentialsUsesOfficialEnvNames(t *testing.T) {
	env := map[string]string{
		"CTYUN_AK": "ak-test",
		"CTYUN_SK": "sk-test",
	}

	creds, err := ResolveCredentials(func(key string) string {
		return env[key]
	}, Profile{})
	if err != nil {
		t.Fatalf("ResolveCredentials returned error: %v", err)
	}

	if creds.AccessKey != "ak-test" {
		t.Fatalf("AccessKey = %q, want %q", creds.AccessKey, "ak-test")
	}
	if creds.SecretKey != "sk-test" {
		t.Fatalf("SecretKey = %q, want %q", creds.SecretKey, "sk-test")
	}
	if creds.UsesConfig() {
		t.Fatal("UsesConfig returned true for environment credentials")
	}
}

// TestResolveCredentialsRejectsMissingValues requires an error when neither source provides
// signing credentials.
func TestResolveCredentialsRejectsMissingValues(t *testing.T) {
	_, err := ResolveCredentials(func(string) string { return "" }, Profile{})
	if err == nil {
		t.Fatal("ResolveCredentials returned nil error for missing credentials")
	}
}

// TestResolveCredentialsFallsBackToProfileConfig checks the source of both saved keys when
// the environment is empty.
func TestResolveCredentialsFallsBackToProfileConfig(t *testing.T) {
	profile := Profile{AccessKey: "profile-ak", SecretKey: "profile-sk"}

	creds, err := ResolveCredentials(func(string) string { return "" }, profile)
	if err != nil {
		t.Fatalf("ResolveCredentials returned error: %v", err)
	}

	if creds.AccessKey != "profile-ak" || creds.SecretKey != "profile-sk" {
		t.Fatalf("credentials = %#v, want profile credentials", creds)
	}
	if !creds.UsesConfig() {
		t.Fatal("UsesConfig returned false for profile credentials")
	}
}

// TestResolveCredentialsUsesEnvironmentBeforeConfigFallbacks verifies that a complete
// environment pair leaves both stored keys unused.
func TestResolveCredentialsUsesEnvironmentBeforeConfigFallbacks(t *testing.T) {
	env := map[string]string{
		"CTYUN_AK": "env-ak",
		"CTYUN_SK": "env-sk",
	}
	profile := Profile{AccessKey: "profile-ak", SecretKey: "profile-sk"}

	creds, err := ResolveCredentials(func(key string) string { return env[key] }, profile)
	if err != nil {
		t.Fatalf("ResolveCredentials returned error: %v", err)
	}

	if creds.AccessKey != "env-ak" || creds.SecretKey != "env-sk" {
		t.Fatalf("credentials = %#v, want environment credentials", creds)
	}
	if creds.UsesConfig() {
		t.Fatal("UsesConfig returned true when both credentials came from env")
	}
}

// TestResolveCredentialsAllowsMixedEnvironmentAndConfigFallbacks checks that a stored SK
// still counts as configuration use when the environment supplies the AK.
func TestResolveCredentialsAllowsMixedEnvironmentAndConfigFallbacks(t *testing.T) {
	env := map[string]string{"CTYUN_AK": "env-ak"}
	profile := Profile{AccessKey: "profile-ak", SecretKey: "profile-sk"}

	creds, err := ResolveCredentials(func(key string) string { return env[key] }, profile)
	if err != nil {
		t.Fatalf("ResolveCredentials returned error: %v", err)
	}

	if creds.AccessKey != "env-ak" || creds.SecretKey != "profile-sk" {
		t.Fatalf("credentials = %#v, want env AK and profile SK", creds)
	}
	if !creds.UsesConfig() {
		t.Fatal("UsesConfig returned false when SK came from config")
	}
}

// TestConfigCredentialWarningDefaultsToEnabled covers a profile with no warning preference or
// environment override.
func TestConfigCredentialWarningDefaultsToEnabled(t *testing.T) {
	if !ShouldWarnConfigCredentials(func(string) string { return "" }, Profile{}) {
		t.Fatal("ShouldWarnConfigCredentials returned false by default")
	}
}

// TestConfigCredentialWarningCanBeDisabledByEnv checks the documented
// CTYUN_WARN_CONFIG_CREDENTIALS=0 setting.
func TestConfigCredentialWarningCanBeDisabledByEnv(t *testing.T) {
	if ShouldWarnConfigCredentials(func(key string) string {
		if key == "CTYUN_WARN_CONFIG_CREDENTIALS" {
			return "0"
		}
		return ""
	}, Profile{}) {
		t.Fatal("ShouldWarnConfigCredentials returned true with env disabled")
	}
}

// TestConfigCredentialWarningCanBeEnabledByEnv checks that "yes" overrides a stored opt-out.
func TestConfigCredentialWarningCanBeEnabledByEnv(t *testing.T) {
	disabled := false
	if !ShouldWarnConfigCredentials(func(key string) string {
		if key == "CTYUN_WARN_CONFIG_CREDENTIALS" {
			return "yes"
		}
		return ""
	}, Profile{WarnConfigCredentials: &disabled}) {
		t.Fatal("ShouldWarnConfigCredentials returned false with env enabled")
	}
}

// TestConfigCredentialWarningFallsBackOnInvalidEnvValue ensures a misspelt override cannot
// silence the default warning.
func TestConfigCredentialWarningFallsBackOnInvalidEnvValue(t *testing.T) {
	if !ShouldWarnConfigCredentials(func(key string) string {
		if key == "CTYUN_WARN_CONFIG_CREDENTIALS" {
			return "maybe"
		}
		return ""
	}, Profile{}) {
		t.Fatal("ShouldWarnConfigCredentials returned false for invalid env value")
	}
}

// TestConfigCredentialWarningCanBeDisabledByConfig distinguishes a stored false value from an
// unset preference.
func TestConfigCredentialWarningCanBeDisabledByConfig(t *testing.T) {
	disabled := false
	if ShouldWarnConfigCredentials(func(string) string { return "" }, Profile{WarnConfigCredentials: &disabled}) {
		t.Fatal("ShouldWarnConfigCredentials returned true with config disabled")
	}
}

// TestDeprecatedWarningDefaultsToEnabled covers a fresh profile with no overrides.
func TestDeprecatedWarningDefaultsToEnabled(t *testing.T) {
	if !ShouldWarnDeprecated(func(string) string { return "" }, Profile{}) {
		t.Fatal("ShouldWarnDeprecated returned false by default")
	}
}

// TestDeprecatedWarningCanBeDisabledByEnv checks the effect of CTYUN_WARN_DEPRECATED=0.
func TestDeprecatedWarningCanBeDisabledByEnv(t *testing.T) {
	if ShouldWarnDeprecated(func(key string) string {
		if key == "CTYUN_WARN_DEPRECATED" {
			return "0"
		}
		return ""
	}, Profile{}) {
		t.Fatal("ShouldWarnDeprecated returned true with env disabled")
	}
}

// TestDeprecatedWarningCanBeEnabledByEnv checks that the process can request notices even if
// the profile suppresses them.
func TestDeprecatedWarningCanBeEnabledByEnv(t *testing.T) {
	disabled := false
	if !ShouldWarnDeprecated(func(key string) string {
		if key == "CTYUN_WARN_DEPRECATED" {
			return "yes"
		}
		return ""
	}, Profile{WarnDeprecated: &disabled}) {
		t.Fatal("ShouldWarnDeprecated returned false with env enabled")
	}
}

// TestDeprecatedWarningFallsBackOnInvalidEnvValue covers an unrecognised value of
// CTYUN_WARN_DEPRECATED.
func TestDeprecatedWarningFallsBackOnInvalidEnvValue(t *testing.T) {
	if !ShouldWarnDeprecated(func(key string) string {
		if key == "CTYUN_WARN_DEPRECATED" {
			return "maybe"
		}
		return ""
	}, Profile{}) {
		t.Fatal("ShouldWarnDeprecated returned false for invalid env value")
	}
}

// TestDeprecatedWarningCanBeDisabledByConfig checks the profile setting when the environment
// supplies no override.
func TestDeprecatedWarningCanBeDisabledByConfig(t *testing.T) {
	disabled := false
	if ShouldWarnDeprecated(func(string) string { return "" }, Profile{WarnDeprecated: &disabled}) {
		t.Fatal("ShouldWarnDeprecated returned true with config disabled")
	}
}

// TestLoadConfigReadsProfileWithCredentials checks that the active profile retains its AK and
// SK alongside the endpoint, region, language and timeout.
func TestLoadConfigReadsProfileWithCredentials(t *testing.T) {
	raw := []byte(`{
  "active_profile": "prod",
  "profiles": {
    "prod": {
      "region": "81f7728662dd11ec810800155d307d5b",
      "language": "en-GB",
      "endpoint_url": "https://ctapi-global.ctapi.ctyun.cn",
      "ak": "profile-ak",
      "sk": "profile-sk",
      "timeout_seconds": 20
    }
  }
}`)

	cfg, err := Load(raw)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	profile, ok := cfg.ActiveProfile()
	if !ok {
		t.Fatal("ActiveProfile returned false")
	}
	if profile.Region != "81f7728662dd11ec810800155d307d5b" {
		t.Fatalf("Region = %q, want 81f7728662dd11ec810800155d307d5b", profile.Region)
	}
	if profile.Language != "en-GB" {
		t.Fatalf("Language = %q, want en-GB", profile.Language)
	}
	if profile.EndpointURL != "https://ctapi-global.ctapi.ctyun.cn" {
		t.Fatalf("EndpointURL = %q", profile.EndpointURL)
	}
	if profile.AccessKey != "profile-ak" {
		t.Fatalf("AccessKey = %q", profile.AccessKey)
	}
	if profile.SecretKey != "profile-sk" {
		t.Fatalf("SecretKey = %q", profile.SecretKey)
	}
	if profile.TimeoutSeconds != 20 {
		t.Fatalf("TimeoutSeconds = %d, want 20", profile.TimeoutSeconds)
	}
}

// TestApplyProfileDefaultsUsesGlobalCredentialFallbacks checks inheritance of both keys and
// both warning preferences.
func TestApplyProfileDefaultsUsesGlobalCredentialFallbacks(t *testing.T) {
	disabled := false
	cfg := Config{
		AccessKey:             "global-ak",
		SecretKey:             "global-sk",
		WarnConfigCredentials: &disabled,
		WarnDeprecated:        &disabled,
		Profiles:              map[string]Profile{"prod": {AccessKey: "profile-ak"}},
		ActiveProfileName:     "prod",
	}

	profile, ok := cfg.ActiveProfile()
	if !ok {
		t.Fatal("ActiveProfile returned false")
	}
	profile = cfg.ApplyProfileDefaults(profile)

	if profile.AccessKey != "profile-ak" {
		t.Fatalf("AccessKey = %q, want profile-ak", profile.AccessKey)
	}
	if profile.SecretKey != "global-sk" {
		t.Fatalf("SecretKey = %q, want global-sk", profile.SecretKey)
	}
	if profile.WarnConfigCredentials == nil || *profile.WarnConfigCredentials {
		t.Fatal("WarnConfigCredentials did not inherit disabled global config")
	}
	if profile.WarnDeprecated == nil || *profile.WarnDeprecated {
		t.Fatal("WarnDeprecated did not inherit disabled global config")
	}
}

// TestApplyProfileDefaultsKeepsProfileCredentialSettings checks that explicit profile choices
// survive conflicting global defaults.
func TestApplyProfileDefaultsKeepsProfileCredentialSettings(t *testing.T) {
	enabled := true
	disabled := false
	cfg := Config{
		AccessKey:             "global-ak",
		SecretKey:             "global-sk",
		WarnConfigCredentials: &disabled,
		WarnDeprecated:        &disabled,
	}
	profile := cfg.ApplyProfileDefaults(Profile{
		AccessKey:             "profile-ak",
		SecretKey:             "profile-sk",
		WarnConfigCredentials: &enabled,
		WarnDeprecated:        &enabled,
	})

	if profile.AccessKey != "profile-ak" || profile.SecretKey != "profile-sk" {
		t.Fatalf("profile credentials = %#v, want original profile values", profile)
	}
	if profile.WarnConfigCredentials == nil || !*profile.WarnConfigCredentials {
		t.Fatal("WarnConfigCredentials did not keep profile value")
	}
	if profile.WarnDeprecated == nil || !*profile.WarnDeprecated {
		t.Fatal("WarnDeprecated did not keep profile value")
	}
}

// TestLoadConfigReadsTopLevelCredentialFallbacks covers a global key pair with no profiles.
func TestLoadConfigReadsTopLevelCredentialFallbacks(t *testing.T) {
	cfg, err := Load([]byte(`{"ak":"global-ak","sk":"global-sk"}`))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	profile := cfg.ApplyProfileDefaults(Profile{})
	if profile.AccessKey != "global-ak" || profile.SecretKey != "global-sk" {
		t.Fatalf("profile credentials = %#v, want global config credentials", profile)
	}
}

// TestActiveProfileAllowsSingleProfileWithoutName checks automatic selection when
// active_profile is absent.
func TestActiveProfileAllowsSingleProfileWithoutName(t *testing.T) {
	cfg, err := Load([]byte(`{
  "profiles": {
    "dev": {"region": "41f64827f25f468595ffa3a5deb5d15d"}
  }
}`))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	profile, ok := cfg.ActiveProfile()
	if !ok {
		t.Fatal("ActiveProfile returned false")
	}
	if profile.Region != "41f64827f25f468595ffa3a5deb5d15d" {
		t.Fatalf("Region = %q, want 41f64827f25f468595ffa3a5deb5d15d", profile.Region)
	}
}

// TestActiveProfileRejectsMultipleProfilesWithoutName prevents map iteration order from
// choosing the target region.
func TestActiveProfileRejectsMultipleProfilesWithoutName(t *testing.T) {
	cfg, err := Load([]byte(`{
  "profiles": {
    "dev": {"region": "41f64827f25f468595ffa3a5deb5d15d"},
    "prod": {"region": "100054c0416811e9a6690242ac110002"}
  }
}`))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	_, ok := cfg.ActiveProfile()
	if ok {
		t.Fatal("ActiveProfile returned true for ambiguous profiles")
	}
}

// TestLoadConfigUnicode checks the surrogate boundaries and distinguishes
// literal backslashes from the start of an escaped UTF-16 code unit.
func TestLoadConfigUnicode(t *testing.T) {
	for _, raw := range []string{
		"{\"sk\":\"\xff\"}",
		`{"sk":"\ud800"}`,
		`{"sk":"\uDC00"}`,
		`{"sk":"\uDFFF\uD800"}`,
		`{"sk":"\ud83d \ude00"}`,
		`{"sk":"\\\ud800\u0041"}`,
		`{"sk":"\uD800\uD800\uDC00"}`,
	} {
		if _, err := Load([]byte(raw)); err == nil {
			t.Errorf("accepted lossy conversion of %q", raw)
		}
	}
	const raw = `{"ak":"\ud7ff\uD800\udc00\udbff\uDFFF\uE000","sk":"\\ud800\\\uFFFD"}`
	cfg, err := Load([]byte(raw))
	if err != nil || cfg.AccessKey != "\ud7ff\U00010000\U0010ffff\ue000" || cfg.SecretKey != "\\ud800\\\ufffd" {
		t.Fatalf("Unicode boundary or literal escape changed, error = %v", err)
	}
}

// TestLoadConfigRejectsUnsupportedPersistedSecrets checks that an unknown secret_token field
// cannot pass as harmless metadata.
func TestLoadConfigRejectsUnsupportedPersistedSecrets(t *testing.T) {
	raw := []byte(`{
  "active_profile": "prod",
  "profiles": {
    "prod": {
      "region": "81f7728662dd11ec810800155d307d5b",
      "secret_token": "must-not-be-here"
    }
  }
}`)

	_, err := Load(raw)
	if err == nil {
		t.Fatal("Load returned nil error for unsupported secret material")
	}
}

// TestLoadConfigRejectsNestedAndArraySecrets checks unsupported credentials
// even when an unrelated metadata field contains a number outside float64.
func TestLoadConfigRejectsNestedAndArraySecrets(t *testing.T) {
	cases := []string{
		`{"metadata":[1e400,{"secret_token":"bad"}]}`,
		`{"profiles":{"prod":{"metadata":{"secret_token":"bad"}}}}`,
		`{"profiles":{"prod":{"values":[{"secret_key":"bad"}]}}}`,
		`{"profiles":{"prod":{"credentials":[{"access_key":"bad"}]}}}`,
		`{"profiles":{"prod":{"credentials":[{"ak":"bad"}]}}}`,
	}

	for _, raw := range cases {
		if _, err := Load([]byte(raw)); err == nil {
			t.Fatalf("Load returned nil error for secret-bearing config: %s", raw)
		}
	}
}

// TestLoadConfigAllowsArraysWithoutSecrets permits extra metadata, including
// JSON numbers that do not fit in a floating-point value.
func TestLoadConfigAllowsArraysWithoutSecrets(t *testing.T) {
	raw := []byte(`{
  "profiles": {
    "prod": {
      "metadata": [
        {"name": "public", "measurement": 1e400},
        "plain-value"
      ]
    }
  }
}`)
	if _, err := Load(raw); err != nil {
		t.Fatalf("Load returned error for non-secret array: %v", err)
	}
}

// TestMarshalUpdateKeepsMetadataInItsOwnScope covers old spelling variants,
// case-sensitive profile names and fields recognised only in another scope.
func TestMarshalUpdateKeepsMetadataInItsOwnScope(t *testing.T) {
	const previous = `{
		"region": "global note",
		"Profiles": {
			"prod": {"owner": "old"},
			"Prod": {"LANGUAGE": "en-US", "active_profile": null}
		},
		"profiles": {"qa": {"region": "west"}}
	}`
	cfg := Config{Profiles: map[string]Profile{
		"Prod": {Region: "east"},
		"qa":   {Region: "north"},
	}}
	data, err := cfg.MarshalUpdate([]byte(previous))
	if err != nil {
		t.Fatal(err)
	}
	got, err := jsonvalue.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := jsonvalue.Decode([]byte(`{
		"region": "global note",
		"profiles": {
			"Prod": {"region": "east", "active_profile": null},
			"qa": {"region": "north"}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !jsonvalue.Equal(got, want) {
		t.Errorf("unexpected saved fields:\n%s", data)
	}
}

// TestMarshalUpdateWithoutMetadata checks the normal file format and
// rejects malformed input instead of treating it as an empty configuration.
func TestMarshalUpdateWithoutMetadata(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{"work": {Region: "west"}}}
	for _, raw := range []string{"", `{"profiles":{"work":{"region":"east"}}}`} {
		data, err := cfg.MarshalUpdate([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if loaded, err := Load(data); err != nil || loaded.Profiles["work"].Region != "west" {
			t.Errorf("updated configuration = %s, reload error = %v", data, err)
		}
	}
	for _, raw := range []string{`{`, `{"profiles":{"work":false}}`} {
		if data, err := cfg.MarshalUpdate([]byte(raw)); err == nil || data != nil {
			t.Errorf("replaced invalid input %s with %s, error = %v", raw, data, err)
		}
	}
}

// TestLoadConfigMalformedJSONReportsParseError rejects a document truncated before the
// profile map.
func TestLoadConfigMalformedJSONReportsParseError(t *testing.T) {
	_, err := Load([]byte(`{"profiles":`))
	if err == nil {
		t.Fatal("Load returned nil error for malformed JSON")
	}
}

// TestActiveProfileReturnsFalseForUnknownConfiguredName prevents an invalid active_profile
// from selecting the sole remaining profile.
func TestActiveProfileReturnsFalseForUnknownConfiguredName(t *testing.T) {
	cfg, err := Load([]byte(`{
  "active_profile": "missing",
  "profiles": {
    "dev": {"region": "41f64827f25f468595ffa3a5deb5d15d"}
  }
}`))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if _, ok := cfg.ActiveProfile(); ok {
		t.Fatal("ActiveProfile returned true for an unknown active_profile")
	}
}

// TestLoadConfigInitializesMissingProfiles checks that an empty JSON object yields a writable
// map with no active profile.
func TestLoadConfigInitializesMissingProfiles(t *testing.T) {
	cfg, err := Load([]byte(`{}`))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Profiles == nil {
		t.Fatal("Profiles map was not initialized")
	}
	if _, ok := cfg.ActiveProfile(); ok {
		t.Fatal("ActiveProfile returned true without profiles")
	}
}

// TestCredentialSpellingInProfileNames distinguishes arbitrary names from secret-bearing settings in those profiles.
func TestCredentialSpellingInProfileNames(t *testing.T) {
	for _, name := range []string{"ak", "sk", "s_k", "access_key", "secrets-team", "secretariat"} {
		raw := []byte(fmt.Sprintf(`{"profiles":{%q:{"region":"selected","AK":"sample","sk":"placeholder"}}}`, name))
		cfg, err := Load(raw)
		if err != nil {
			t.Fatalf("load profile %q: %v", name, err)
		}
		if cfg.Profiles[name].Region != "selected" || cfg.Profiles[name].AccessKey != "sample" {
			t.Errorf("profile %q: %v", name, cfg.Profiles[name])
		}
		_, err = Load([]byte(fmt.Sprintf(`{"profiles":{%q:{"region":"selected","nested":{"secret_key":"sample"}}}}`, name)))
		if err == nil {
			t.Errorf("accepted an unsupported secret field within profile %q", name)
		}
	}
}
