/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package plugin loads, validates, and matches metadata-defined CTyun command
// bundles.
package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/apicontract"
	"github.com/ArvinZJC/ctyun-cli/internal/commandline"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/durationlimit"
	"github.com/ArvinZJC/ctyun-cli/internal/regularfile"
	coreversion "github.com/ArvinZJC/ctyun-cli/internal/version"
	"github.com/ArvinZJC/ctyun-cli/internal/waiter"
)

// Manifest is the plugin.json contract for one plugin bundle.
type Manifest struct {
	Name     string       `json:"name"`
	Version  string       `json:"version"`
	Channel  string       `json:"channel"`
	Quality  string       `json:"quality"`
	Requires Requirements `json:"requires"`
	API      APIInfo      `json:"api"`
}

// ValidateDirectoryName checks that a bundle in a managed inventory is stored under its manifest name.
func (manifest Manifest) ValidateDirectoryName(name string) error {
	if name != manifest.Name {
		return diagnostic.New("error.registry_bundle_mismatch", name, "name", name, manifest.Name)
	}
	return nil
}

// Requirements declares core ctyun compatibility for a plugin bundle.
type Requirements struct {
	Ctyun string `json:"ctyun"`
}

// APIInfo describes the CTyun product and endpoint behind a plugin bundle.
type APIInfo struct {
	Product string `json:"product"`
	// CtyunProductID records the CTyun OpenAPI docs sid for this product.
	CtyunProductID int `json:"ctyun_product_id"`
	// SourceRevision records the CTyun OpenAPI docs vid when upstream exposes it.
	SourceRevision string `json:"source_revision,omitempty"`
	// SourceFingerprint records the normalized source catalog hash when known.
	SourceFingerprint string `json:"source_fingerprint,omitempty"`
	// Scope records the upstream API selection boundary for this plugin.
	Scope       APIScope `json:"api_scope,omitzero"`
	EndpointURL string   `json:"endpoint_url"`
}

// APIScope documents which upstream API operations belong to a plugin.
type APIScope struct {
	NativeServices     []string `json:"native_services,omitempty"`
	IncludeURIPrefixes []string `json:"include_uri_prefixes,omitempty"`
	ExcludeURIPrefixes []string `json:"exclude_uri_prefixes,omitempty"`
	Notes              string   `json:"notes,omitempty"`
}

// Commands is the top-level commands.json document.
type Commands struct {
	Commands []Command `json:"commands"`
}

// APIs is the top-level apis.json document.
type APIs struct {
	Operations map[string]Operation `json:"operations"`
}

// Deprecation records upstream documentation guidance for deprecated metadata.
type Deprecation struct {
	Status      string       `json:"status,omitempty"`
	Notice      string       `json:"notice,omitempty"`
	Replacement *Replacement `json:"replacement,omitempty"`
}

// Active reports whether the metadata entry is marked as deprecated.
func (d *Deprecation) Active() bool {
	return d != nil && d.Status != ""
}

// Replacement describes optional replacement guidance for deprecated metadata.
type Replacement struct {
	Kind  string `json:"kind,omitempty"`
	Label string `json:"label,omitempty"`
}

// CommandTarget identifies one visible command path in a named plugin bundle.
type CommandTarget struct {
	Plugin string   `json:"plugin"`
	Path   []string `json:"path"`
}

// Recommendation records a help-only preferred visible command.
type Recommendation struct {
	TargetCommand CommandTarget `json:"target_command"`
	Applicability string        `json:"applicability,omitempty"`
}

// Active reports whether recommendation metadata is present.
func (recommendation *Recommendation) Active() bool {
	return recommendation != nil
}

// Operation maps a command to one CTyun HTTP request shape.
type Operation struct {
	Native           *apicontract.Native   `json:"native,omitempty"`
	Request          *apicontract.Request  `json:"request,omitempty"`
	Response         *apicontract.Response `json:"response,omitempty"`
	Method           string                `json:"method"`
	Path             string                `json:"path"`
	ContentType      string                `json:"content_type"`
	Query            map[string]string     `json:"query,omitempty"`
	Headers          map[string]string     `json:"headers,omitempty"`
	Body             map[string]string     `json:"body,omitempty"`
	Retryable        bool                  `json:"retryable"`
	AcceptedStatuses []AcceptedStatusRule  `json:"accepted_statuses,omitempty"`
	Deprecation      *Deprecation          `json:"deprecation,omitempty"`
}

// AcceptedStatusRule permits status 900 only when the specified path
// identifies result data in the response.
type AcceptedStatusRule struct {
	Code         string `json:"code"`
	RequiredPath string `json:"required_path,omitempty"`
}

// Command describes one metadata-defined CLI command path and its bindings.
type Command struct {
	Download                bool                     `json:"download,omitempty"`
	ID                      string                   `json:"id"`
	Path                    []string                 `json:"path"`
	Operation               string                   `json:"operation"`
	Table                   string                   `json:"table"`
	Parameters              []Parameter              `json:"parameters,omitempty"`
	ConditionalRequirements []ConditionalRequirement `json:"conditional_requirements,omitempty"`
	FixtureResponse         string                   `json:"fixture_response"`
	DocsURL                 string                   `json:"docs_url"`
	Examples                []string                 `json:"examples"`
	Dangerous               Dangerous                `json:"dangerous"`
	Deprecation             *Deprecation             `json:"deprecation,omitempty"`
	Recommendation          *Recommendation          `json:"recommendation,omitempty"`
}

// Parameter defines one command flag and how its value binds into a request or
// table operation.
type Parameter struct {
	Input         string             `json:"input,omitempty"`
	Name          string             `json:"name"`
	Flag          string             `json:"flag"`
	Target        string             `json:"target"`
	Required      bool               `json:"required"`
	ValueType     ParameterValueType `json:"value_type,omitempty"`
	AllowedValues []string           `json:"allowed_values,omitempty"`
	// Default records a documented service default for help and conditional
	// requirements; request construction does not inject it as an input value.
	Default     string       `json:"default,omitempty"`
	Pattern     string       `json:"pattern,omitempty"`
	Description string       `json:"description"`
	Deprecation *Deprecation `json:"deprecation,omitempty"`
}

// ConditionalRequirement names the required parameters and alternatives
// for a command when its condition holds.
type ConditionalRequirement struct {
	When     ParameterCondition `json:"when"`
	Required []string           `json:"required,omitempty"`
	AnyOf    []string           `json:"any_of,omitempty"`
}

// ParameterCondition activates requirements unconditionally, when all nested
// conditions match, or when one parameter matches Equals or In.
type ParameterCondition struct {
	Always    bool                 `json:"always,omitempty"`
	All       []ParameterCondition `json:"all,omitempty"`
	Parameter string               `json:"parameter,omitempty"`
	Equals    string               `json:"equals,omitempty"`
	In        []string             `json:"in,omitempty"`
}

// Dangerous declares the confirmation contract for state-changing commands.
type Dangerous struct {
	Confirm string `json:"confirm"`
	Message string `json:"message,omitempty"`
}

// Waiters is the top-level waiters.json document.
type Waiters struct {
	Waiters map[string]Waiter `json:"waiters"`
}

// Waiter describes how a command should poll and interpret operation state.
type Waiter struct {
	// XMLPath selects exactly one scalar XML element using namespace-aware names.
	XMLPath []apicontract.XMLName `json:"xml_path,omitempty"`
	// Selector identifies a single collection row using a command input.
	Selector *waiter.Selector `json:"selector,omitempty"`
	// Commands restricts polling to reviewed command IDs. Empty preserves legacy bundles.
	Commands []string `json:"commands,omitempty"`
	// SuccessValues and FailureValues supplement the legacy scalar terminal values.
	SuccessValues   []string `json:"success_values,omitempty"`
	FailureValues   []string `json:"failure_values,omitempty"`
	Path            string   `json:"path"`
	Success         string   `json:"success"`
	Failure         string   `json:"failure"`
	MaxAttempts     int      `json:"max_attempts"`
	IntervalSeconds int      `json:"interval_seconds"`
	TimeoutSeconds  *int     `json:"timeout_seconds,omitempty"`
}

// Tables is the top-level tables.json document.
type Tables struct {
	Tables map[string]Table `json:"tables"`
}

// Table defines how response JSON becomes stable-key table rows.
type Table struct {
	XML            *apicontract.XMLTable `json:"xml,omitempty"`
	RowPath        string                `json:"row_path"`
	Layout         string                `json:"layout,omitempty"`
	DefaultColumns []string              `json:"default_columns,omitempty"`
	Columns        []TableColumn         `json:"columns"`
}

// TableColumn maps a stable output key to a response JSON path and localized
// labels.
type TableColumn struct {
	Key         string            `json:"key"`
	Path        string            `json:"path"`
	Labels      map[string]string `json:"labels"`
	Deprecation *Deprecation      `json:"deprecation,omitempty"`
}

// Bundle contains a loaded plugin directory and all validated metadata files.
type Bundle struct {
	Dir      string
	Manifest Manifest
	Commands Commands
	APIs     APIs
	Tables   Tables
	Waiters  Waiters
	I18N     map[string]map[string]string
}

// LoadManifest reads and validates the metadata used to select a bundled plugin.
func LoadManifest(dir string) (Manifest, error) {
	var manifest Manifest
	if err := readJSON(filepath.Join(dir, "plugin.json"), &manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, validateManifest(manifest)
}

// LoadBundle reads and validates a plugin bundle for the supplied core version.
func LoadBundle(dir, coreVersion string) (Bundle, error) {
	manifest, err := LoadManifest(dir)
	if err != nil {
		return Bundle{}, err
	}
	bundle := Bundle{Dir: dir, Manifest: manifest}
	if err := readJSON(filepath.Join(dir, "commands.json"), &bundle.Commands); err != nil {
		return Bundle{}, err
	}
	if err := readOptionalJSON(filepath.Join(dir, "apis.json"), &bundle.APIs); err != nil {
		return Bundle{}, err
	}
	if err := readJSON(filepath.Join(dir, "tables.json"), &bundle.Tables); err != nil {
		return Bundle{}, err
	}
	if err := readOptionalJSON(filepath.Join(dir, "waiters.json"), &bundle.Waiters); err != nil {
		return Bundle{}, err
	}
	i18n, err := readI18N(filepath.Join(dir, "i18n"))
	if err != nil {
		return Bundle{}, err
	}
	bundle.I18N = i18n
	if !versionMatches(coreVersion, bundle.Manifest.Requires.Ctyun) {
		return Bundle{}, diagnostic.New("error.plugin_version", bundle.Manifest.Name, bundle.Manifest.Requires.Ctyun, coreVersion)
	}
	if err := validateTransportCore(bundle, coreVersion); err != nil {
		return Bundle{}, err
	}
	if err := validateTables(bundle.Tables, bundle.Commands.Commands...); err != nil {
		return Bundle{}, err
	}
	if err := validateOperations(bundle.APIs, bundle.Commands.Commands...); err != nil {
		return Bundle{}, err
	}
	if err := validateWaiters(bundle.Waiters); err != nil {
		return Bundle{}, err
	}
	seenCommandIDs := make(map[string]bool, len(bundle.Commands.Commands))
	var paths commandPaths
	for _, command := range bundle.Commands.Commands {
		if err := validateCommandShape(command); err != nil {
			return Bundle{}, err
		}
		if seenCommandIDs[command.ID] {
			return Bundle{}, diagnostic.New("error.duplicate_command_id", strings.Join(command.Path, " "))
		}
		seenCommandIDs[command.ID] = true
		if err := paths.add(command.Path); err != nil {
			return Bundle{}, err
		}
		if err := validateCommandParameters(command); err != nil {
			return Bundle{}, err
		}
		if command.Table == "" && !BinaryOnly(bundle.APIs.Operations[command.Operation]) {
			return Bundle{}, diagnostic.New("error.command_missing_table", strings.Join(command.Path, " "))
		}
		if _, ok := bundle.Tables.Tables[command.Table]; !ok && !(command.Table == "" && BinaryOnly(bundle.APIs.Operations[command.Operation])) {
			return Bundle{}, diagnostic.New("error.command_missing_table_ref", strings.Join(command.Path, " "))
		}
		if command.Operation != "" {
			operation, ok := bundle.APIs.Operations[command.Operation]
			if !ok {
				return Bundle{}, diagnostic.New("error.command_missing_operation_ref", strings.Join(command.Path, " "))
			}
			if table := bundle.Tables.Tables[command.Table]; table.XML != nil {
				if operation.Response == nil {
					return Bundle{}, apicontract.Invalid("table.xml.response")
				}
				for _, variant := range operation.Response.Variants {
					if variant.Format != "xml" && variant.Format != "empty" {
						return Bundle{}, apicontract.Invalid("table.xml.response")
					}
				}
			}
			if err := validateTransportBindings(command, operation, bundle.Commands.Commands...); err != nil {
				return Bundle{}, err
			}
			if err := validateOperationPathBindings(command, operation); err != nil {
				return Bundle{}, err
			}
		}
	}
	if err := ValidateWaiterBindings(bundle); err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

// validateManifest checks required plugin identity, release, and product
// metadata.
func validateManifest(manifest Manifest) error {
	if manifest.Name == "" {
		return diagnostic.New("error.plugin_manifest_missing_name")
	}
	if !ValidName(manifest.Name) {
		return diagnostic.New("error.plugin_name", manifest.Name)
	}
	if manifest.Version == "" {
		return diagnostic.New("error.plugin_manifest_missing_version", manifest.Name)
	}
	if !coreversion.IsSemanticVersion(manifest.Version) {
		return diagnostic.New("error.plugin_invalid_version", manifest.Name, manifest.Version)
	}
	if !oneOf(manifest.Channel, "stable", "beta", "alpha") {
		return diagnostic.New("error.plugin_unsupported_channel", manifest.Name, manifest.Channel)
	}
	if !oneOf(manifest.Quality, "generated", "reviewed", "curated") {
		return diagnostic.New("error.plugin_unsupported_quality", manifest.Name, manifest.Quality)
	}
	if strings.TrimSpace(manifest.Requires.Ctyun) == "" {
		return diagnostic.New("error.plugin_missing_requires_ctyun", manifest.Name)
	}
	for part := range strings.FieldsSeq(manifest.Requires.Ctyun) {
		if limit, _ := parseVersionBound(part); limit == "" {
			return diagnostic.New("error.plugin_invalid_requires_ctyun", manifest.Name, part)
		}
	}
	if manifest.API.Product == "" {
		return diagnostic.New("error.plugin_missing_api_product", manifest.Name)
	}
	if manifest.API.CtyunProductID <= 0 {
		return diagnostic.New("error.plugin_missing_api_ctyun_product_id", manifest.Name)
	}
	if manifest.API.EndpointURL != "" && !validEndpointURL(manifest.API.EndpointURL) {
		return diagnostic.New("error.plugin_invalid_api_endpoint_url", manifest.Name, manifest.API.EndpointURL)
	}
	return nil
}

// validEndpointURL requires HTTPS for endpoints supplied by plugin manifests.
func validEndpointURL(raw string) bool {
	return strings.HasPrefix(raw, "https://") && apicontract.ParseEndpointURL(raw) != nil
}

// ValidName reports whether name is safe for plugin directories and registry
// entries.
func ValidName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return false
	}
	for _, part := range []string{"/", "\\", ".."} {
		if strings.Contains(name, part) {
			return false
		}
	}
	matched, err := regexp.MatchString(`^[A-Za-z0-9][A-Za-z0-9._-]*$`, name)
	return err == nil && matched
}

// validateCommandShape checks command identity, path, and fixture shape.
func validateCommandShape(command Command) error {
	if err := validateRecommendation(command.Recommendation); err != nil {
		return err
	}
	if err := validateDeprecation(command.Deprecation); err != nil {
		return err
	}
	if command.ID == "" {
		return diagnostic.New("error.command_missing_id")
	}
	if len(command.Path) == 0 {
		return diagnostic.New("error.command_missing_path")
	}
	if slices.Contains(commandline.CoreNames, command.Path[0]) {
		return diagnostic.New("error.command_reserved_path", strings.Join(command.Path, " "), command.Path[0])
	}
	for i, part := range command.Path {
		if !validCommandPathSegment(part) {
			return diagnostic.New("error.command_invalid_path_segment", strings.Join(command.Path, " "), part)
		}
		if isPathPlaceholder(part) && slices.Contains(command.Path[:i], part) {
			return diagnostic.New("error.command_duplicate_argument", strings.Join(command.Path, " "), part)
		}
	}
	if command.FixtureResponse != "" && !safeRelativePath(command.FixtureResponse) {
		return diagnostic.New("error.command_invalid_fixture_response", strings.Join(command.Path, " "), command.FixtureResponse)
	}
	return nil
}

// validCommandPathSegment accepts literal command words or {argument}
// placeholders.
func validCommandPathSegment(segment string) bool {
	if segment == "" {
		return false
	}
	if strings.HasPrefix(segment, "{") || strings.HasSuffix(segment, "}") {
		matched, err := regexp.MatchString(`^{[A-Za-z][A-Za-z0-9_]*}$`, segment)
		return err == nil && matched
	}
	matched, err := regexp.MatchString(`^[A-Za-z0-9][A-Za-z0-9_-]*$`, segment)
	return err == nil && matched
}

// safeRelativePath requires a local fixture path below the bundle directory.
func safeRelativePath(path string) bool {
	return filepath.IsLocal(path) && filepath.Clean(path) != "."
}

// validateCommandParameters checks flag bindings and validation patterns.
func validateCommandParameters(command Command) error {
	byName := make(map[string]Parameter, len(command.Parameters))
	seen := make(map[string]bool, len(command.Parameters))
	for _, parameter := range command.Parameters {
		if err := validateDeprecation(parameter.Deprecation); err != nil {
			return err
		}
		if parameter.Name == "" {
			return diagnostic.New("error.command_parameter_missing_name", strings.Join(command.Path, " "))
		}
		if parameter.Flag == "" {
			return diagnostic.New("error.command_parameter_missing_flag", strings.Join(command.Path, " "), parameter.Name)
		}
		if strings.Contains(parameter.Flag, "=") {
			return diagnostic.New("error.command_flag_contains_equals", strings.Join(command.Path, " "), "--"+parameter.Flag)
		}
		if commandline.ReservedFlag(parameter.Flag) {
			return diagnostic.New("error.command_reserved_option", strings.Join(command.Path, " "), "--"+parameter.Flag)
		}
		if parameter.Target == "" {
			return diagnostic.New("error.command_parameter_missing_target", strings.Join(command.Path, " "), parameter.Name)
		}
		if seen[parameter.Flag] {
			return diagnostic.New("error.command_duplicate_parameter_flag", strings.Join(command.Path, " "), parameter.Flag)
		}
		if _, exists := byName[parameter.Name]; exists {
			return diagnostic.New("error.command_duplicate_parameter_name", strings.Join(command.Path, " "), parameter.Name)
		}
		if !supportedParameterValueType(parameter.ValueType) {
			return diagnostic.New("error.command_parameter_value_type", strings.Join(command.Path, " "), parameter.Name, parameter.ValueType)
		}
		if parameter.Default != "" {
			if _, err := ParseParameterValue(parameter, parameter.Default); err != nil {
				return diagnostic.New("error.command_parameter_invalid_default", "--"+parameter.Flag, parameter.Default, parameter.ValueType)
			}
			if len(parameter.AllowedValues) > 0 && !slices.Contains(parameter.AllowedValues, parameter.Default) {
				return diagnostic.New("error.command_parameter_default_disallowed", strings.Join(command.Path, " "), parameter.Name, parameter.Default, strings.Join(parameter.AllowedValues, ","))
			}
		}
		if parameter.Pattern != "" {
			if _, err := regexp.Compile(parameter.Pattern); err != nil {
				return diagnostic.Wrap("error.command_parameter_invalid_pattern", err, strings.Join(command.Path, " "), parameter.Name)
			}
		}
		seen[parameter.Flag] = true
		byName[parameter.Name] = parameter
	}
	if err := validateConditionalRequirements(command, byName); err != nil {
		return err
	}
	return nil
}

// validateConditionalRequirements checks requirement rules and identifies the
// command by its visible path, including in nested conditions.
func validateConditionalRequirements(command Command, byName map[string]Parameter) error {
	if len(command.ConditionalRequirements) == 0 {
		return nil
	}
	path := strings.Join(command.Path, " ")
	for _, requirement := range command.ConditionalRequirements {
		if err := ValidateParameterCondition(requirement.When, path, byName); err != nil {
			return err
		}
		if len(requirement.Required) == 0 && len(requirement.AnyOf) == 0 {
			return diagnostic.New("error.command_conditional_missing_requirement", path)
		}
		for _, name := range append(requirement.Required, requirement.AnyOf...) {
			if _, ok := byName[name]; !ok {
				return diagnostic.New("error.command_conditional_unknown_requirement", path, name)
			}
		}
	}
	return nil
}

// metadataSource identifies the first visible command using a faulty definition.
// An unbound definition can only be traced to its metadata file.
func metadataSource(commands []Command, file string, references func(*Command) bool) string {
	for i := range commands {
		if len(commands[i].Path) > 0 && references(&commands[i]) {
			return strings.Join(commands[i].Path, " ")
		}
	}
	return file
}

// validateOperations checks HTTP methods, paths and accepted response rules.
// Resolve a visible command only on failure, as many commands can share an operation.
func validateOperations(apis APIs, commands ...Command) error {
	for id, operation := range apis.Operations {
		source := func() string {
			return metadataSource(commands, "apis.json", func(c *Command) bool { return c.Operation == id })
		}
		if err := validateDeprecation(operation.Deprecation); err != nil {
			return err
		}
		if id == "" {
			return diagnostic.New("error.operation_missing_id")
		}
		if operation.Method == "" {
			return diagnostic.New("error.operation_missing_method", source())
		}
		if !apicontract.SupportedMethod(operation.Method) {
			return diagnostic.New("error.operation_unsupported_method", source(), operation.Method)
		}
		if err := validateTransport(operation); err != nil {
			return err
		}
		if operation.Path == "" {
			return diagnostic.New("error.operation_missing_path", source())
		}
		if !strings.HasPrefix(operation.Path, "/") {
			return diagnostic.New("error.operation_path_must_start_with_slash", source())
		}
		if !validOperationPath(operation.Path) {
			return diagnostic.New("error.operation_invalid_path", source(), operation.Path)
		}
		for _, rule := range operation.AcceptedStatuses {
			if rule.Code != "900" || !apicontract.ValidStatusGuardPath(rule.RequiredPath) {
				return diagnostic.New("error.operation_invalid_success_status_code", source(), rule.Code, rule.RequiredPath)
			}
		}
	}
	return nil
}

// validOperationPath accepts clean absolute API paths without query fragments.
func validOperationPath(path string) bool {
	if path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return false
	}
	if strings.ContainsAny(path, " \t\r\n?#") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == ".." || part == "." {
			return false
		}
	}
	return true
}

// validateTables checks row paths, stable column keys, and required labels.
func validateTables(tables Tables, commands ...Command) error {
	for id, table := range tables.Tables {
		source := func() string {
			return metadataSource(commands, "tables.json", func(c *Command) bool { return c.Table == id })
		}
		if id == "" {
			return diagnostic.New("error.table_missing_id")
		}
		if table.XML != nil {
			if err := table.XML.Validate(); err != nil {
				return err
			}
			if table.RowPath != "" || len(table.XML.Columns) > len(table.Columns) {
				return apicontract.Invalid("table.xml.columns")
			}
			mapped := 0
			for _, column := range table.Columns {
				if _, ok := table.XML.Columns[column.Key]; ok {
					mapped++
				} else if column.Path != "status" {
					return apicontract.Invalid("table.xml.columns")
				}
			}
			if mapped != len(table.XML.Columns) {
				return apicontract.Invalid("table.xml.columns")
			}
		}
		if table.RowPath == "" && table.XML == nil {
			return diagnostic.New("error.table_missing_row_path", source())
		}
		if len(table.Columns) == 0 {
			return diagnostic.New("error.table_missing_columns", source())
		}
		if table.Layout != "" && !oneOf(table.Layout, "horizontal", "vertical") {
			return diagnostic.New("error.table_invalid_layout", source(), table.Layout)
		}
		seen := make(map[string]bool, len(table.Columns))
		for _, column := range table.Columns {
			if err := validateDeprecation(column.Deprecation); err != nil {
				return err
			}
			if column.Key == "" {
				return diagnostic.New("error.table_column_missing_key", source())
			}
			if column.Path == "" && table.XML == nil {
				return diagnostic.New("error.table_column_missing_path", source(), column.Key)
			}
			if seen[column.Key] {
				return diagnostic.New("error.table_duplicate_column_key", source(), column.Key)
			}
			seen[column.Key] = true
			for _, language := range []string{"zh-CN", "en-US", "en-GB"} {
				if column.Labels[language] == "" {
					return diagnostic.New("error.table_column_missing_label", source(), column.Key, language)
				}
			}
		}
		for _, key := range table.DefaultColumns {
			if !seen[key] {
				return diagnostic.New("error.unknown_column", key)
			}
		}
	}
	return nil
}

// validateDeprecation checks the shared deprecation metadata vocabulary.
func validateDeprecation(deprecation *Deprecation) error {
	if !deprecation.Active() {
		return nil
	}
	if deprecation.Status != "deprecated" {
		return diagnostic.New("error.deprecation_status", deprecation.Status)
	}
	if deprecation.Replacement == nil || deprecation.Replacement.Kind == "" {
		return nil
	}
	if !oneOf(deprecation.Replacement.Kind, "generic", "command", "option", "api", "parameter", "field") {
		return diagnostic.New("error.deprecation_replacement_kind", deprecation.Replacement.Kind)
	}
	return nil
}

// validateWaiters checks polling limits and rejects unsupported timeout fields.
func validateWaiters(waiters Waiters) error {
	for id, spec := range waiters.Waiters {
		if spec.TimeoutSeconds != nil {
			return diagnostic.New("error.waiter_unsupported_timeout_seconds", id)
		}
		if spec.MaxAttempts < 0 {
			return diagnostic.New("error.waiter_negative_max_attempts", id)
		}
		if err := durationlimit.CheckSeconds(spec.IntervalSeconds, "interval_seconds"); err != nil {
			return err
		}
		if spec.IntervalSeconds < 0 {
			return diagnostic.New("error.waiter_negative_interval_seconds", id)
		}
	}
	return nil
}

// FindCommand returns the command whose path exactly matches path.
func FindCommand(bundle Bundle, path []string) (Command, bool) {
	command, _, ok := FindCommandWithArgs(bundle, path)
	return command, ok
}

// FindCommandWithArgs matches path against command templates and returns
// captured placeholder arguments.
func FindCommandWithArgs(bundle Bundle, path []string) (Command, map[string]string, bool) {
	for _, command := range bundle.Commands.Commands {
		if args, ok := matchPath(command.Path, path); ok {
			return command, args, true
		}
	}
	return Command{}, nil, false
}

// FindCommandPrefixWithArgs matches the longest command prefix and returns any
// remaining path segments for command-specific option parsing.
func FindCommandPrefixWithArgs(bundle Bundle, path []string) (Command, map[string]string, []string, bool) {
	var best Command
	var bestArgs map[string]string
	var bestRest []string
	for _, command := range bundle.Commands.Commands {
		if len(command.Path) <= len(best.Path) {
			continue
		}
		if args, rest, ok := matchPathPrefix(command.Path, path); ok {
			best, bestArgs, bestRest = command, args, rest
			if len(rest) == 0 {
				break
			}
		}
	}
	return best, bestArgs, bestRest, best.Path != nil
}

// FindCommandMissingPathArgs matches an incomplete command path whose remaining
// template segments are path arguments.
func FindCommandMissingPathArgs(bundle Bundle, path []string) (Command, []string, bool) {
	for _, command := range bundle.Commands.Commands {
		if missing, ok := matchMissingPathArgs(command.Path, path); ok {
			return command, missing, true
		}
	}
	return Command{}, nil, false
}

// MatchedPathLength counts leading tokens matching literal command words or declared positional arguments.
func MatchedPathLength(pattern, tokens []string) int {
	for i := range min(len(pattern), len(tokens)) {
		if !isPathPlaceholder(pattern[i]) && pattern[i] != tokens[i] {
			return i
		}
	}
	return min(len(pattern), len(tokens))
}

// matchPathPrefix matches a command path prefix and returns remaining tokens.
func matchPathPrefix(pattern, path []string) (map[string]string, []string, bool) {
	if len(pattern) > len(path) {
		return nil, nil, false
	}
	args, ok := matchPath(pattern, path[:len(pattern)])
	if !ok {
		return nil, nil, false
	}
	return args, path[len(pattern):], true
}

// matchMissingPathArgs reports missing placeholder names after a static prefix.
func matchMissingPathArgs(pattern, path []string) ([]string, bool) {
	if len(path) >= len(pattern) || MatchedPathLength(pattern, path) != len(path) {
		return nil, false
	}
	missing := make([]string, 0, len(pattern)-len(path))
	for _, segment := range pattern[len(path):] {
		if !isPathPlaceholder(segment) {
			return nil, false
		}
		missing = append(missing, pathPlaceholderName(segment))
	}
	return missing, len(missing) > 0
}

// matchPath matches a full command path and captures placeholder arguments.
func matchPath(pattern, path []string) (map[string]string, bool) {
	if len(pattern) != len(path) || MatchedPathLength(pattern, path) != len(path) {
		return nil, false
	}
	args := make(map[string]string)
	for i := range pattern {
		if isPathPlaceholder(pattern[i]) {
			args[pathPlaceholderName(pattern[i])] = path[i]
		}
	}
	return args, true
}

// isPathPlaceholder reports whether a path segment captures an argument.
func isPathPlaceholder(segment string) bool {
	return strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}")
}

// pathPlaceholderName returns the placeholder name without braces.
func pathPlaceholderName(segment string) string {
	return strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")
}

// ReadFixture loads the recorded response for a validated command.
func (bundle Bundle) ReadFixture(command Command) ([]byte, error) {
	if command.FixtureResponse == "" {
		return nil, diagnostic.New("error.command_missing_fixture_response")
	}
	return readBundleFile(filepath.Join(bundle.Dir, command.FixtureResponse))
}

// readBundleFile reports special files as unsupported bundle entries.
func readBundleFile(path string) ([]byte, error) {
	data, err := regularfile.Read(path)
	if errors.Is(err, regularfile.ErrNotRegular) {
		return nil, diagnostic.New("error.unsupported_bundle_entry", path)
	}
	return data, err
}

// readJSON reads and unmarshals a required JSON metadata file.
func readJSON(path string, target any) error {
	data, err := readBundleFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return diagnostic.Wrap("error.parse_json_file", err, path)
	}
	return nil
}

// readOptionalJSON reads an optional JSON metadata file when it exists.
func readOptionalJSON(path string, target any) error {
	err := readJSON(path, target)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// readI18N reads localised plugin catalogues when an i18n directory is present.
func readI18N(dir string) (map[string]map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		// Windows can report a regular file as a missing directory. A broken
		// link also has a directory entry even though its target is missing.
		if _, lookupErr := os.Lstat(dir); os.IsNotExist(lookupErr) {
			return map[string]map[string]string{}, nil
		}
	}
	if err != nil {
		return nil, err
	}

	catalogs := make(map[string]map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		language := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		var catalog map[string]string
		if err := readJSON(filepath.Join(dir, entry.Name()), &catalog); err != nil {
			return nil, err
		}
		catalogs[language] = catalog
	}
	return catalogs, nil
}

// parseVersionBound returns a semantic version and whether it is an inclusive
// lower bound. An empty version indicates an invalid operator or version.
func parseVersionBound(part string) (limit string, lower bool) {
	if minimum, ok := strings.CutPrefix(part, ">="); ok && coreversion.IsSemanticVersion(minimum) {
		return minimum, true
	}
	if maximum, ok := strings.CutPrefix(part, "<"); ok && coreversion.IsSemanticVersion(maximum) {
		return maximum, false
	}
	return "", false
}

// versionMatches evaluates the simple version constraint language used by
// plugin manifests.
func versionMatches(current, constraint string) bool {
	current = compatibilityVersion(current)
	for part := range strings.FieldsSeq(constraint) {
		limit, lower := parseVersionBound(part)
		if limit == "" {
			return false
		}
		comparison := coreversion.CompareSemanticVersions(current, limit)
		if (lower && comparison < 0) || (!lower && comparison >= 0) {
			return false
		}
	}
	return true
}

// compatibilityVersion maps source-build development versions to their base
// release line for plugin compatibility checks.
func compatibilityVersion(value string) string {
	return strings.TrimSuffix(value, "-dev")
}

// oneOf reports whether value is present in allowed.
func oneOf(value string, allowed ...string) bool {
	return slices.Contains(allowed, value)
}

// equalStrings reports whether two string slices have identical contents.
func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
