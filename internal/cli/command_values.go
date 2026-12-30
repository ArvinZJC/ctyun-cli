/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// resolveRequestBody expands body bindings and converts command parameters to
// their declared JSON value shapes.
func resolveRequestBody(values map[string]string, profile coreconfig.Profile, commandArgs, parameterValues map[string]string, parameters []plugin.Parameter, language string) (map[string]any, error) {
	textValues := resolveMap(values, profile, commandArgs, parameterValues, parameters, len(values) > 0)
	resolved := make(map[string]any, len(textValues))
	for key, value := range textValues {
		resolved[key] = value
	}
	for _, parameter := range parameters {
		raw := parameterValues[parameter.Name]
		if raw == "" || parameter.Target == "" {
			continue
		}
		if _, exists := textValues[parameter.Target]; !exists {
			continue
		}
		typed, err := plugin.ParseParameterValue(parameter, raw)
		if err != nil {
			return nil, localizedInvalidOptionValueType(parameter, raw, language)
		}
		resolved[parameter.Target] = typed
	}
	return resolved, nil
}

// resolveQueryMap expands query bindings and canonicalizes composite command
// parameter values as compact JSON text.
func resolveQueryMap(values map[string]string, profile coreconfig.Profile, commandArgs, parameterValues map[string]string, parameters []plugin.Parameter, language string) (map[string]string, error) {
	resolved := resolveMap(values, profile, commandArgs, parameterValues, parameters, false)
	for _, parameter := range parameters {
		raw := parameterValues[parameter.Name]
		if raw == "" || parameter.Target == "" {
			continue
		}
		if _, exists := resolved[parameter.Target]; !exists {
			continue
		}
		typed, err := plugin.ParseParameterValue(parameter, raw)
		if err != nil {
			return nil, localizedInvalidOptionValueType(parameter, raw, language)
		}
		if !compositeParameterValueType(parameter.ValueType) {
			continue
		}
		compact, _ := json.Marshal(typed)
		resolved[parameter.Target] = string(compact)
	}
	return resolved, nil
}

// resolveHeaderMap compacts multiline JSON options to fit a single HTTP header.
// Text values pass through unchanged so the client still rejects line breaks.
func resolveHeaderMap(bindings map[string]string, profile coreconfig.Profile, args, values map[string]string, parameters []plugin.Parameter, language string) (map[string]string, error) {
	headers := resolveMap(bindings, profile, args, values, parameters, false)
	for _, parameter := range parameters {
		if parameter.ValueType == "" || parameter.ValueType == plugin.ParameterValueString {
			continue
		}
		raw := values[parameter.Name]
		if !strings.ContainsAny(raw, "\r\n") || headers[parameter.Target] != raw {
			continue
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(raw)); err != nil {
			return nil, localizedInvalidOptionValueType(parameter, raw, language)
		}
		headers[parameter.Target] = compact.String()
	}
	return headers, nil
}

// compositeParameterValueType reports whether an option uses JSON syntax in
// help and query serialization.
func compositeParameterValueType(valueType plugin.ParameterValueType) bool {
	switch valueType {
	case plugin.ParameterValueStringArray, plugin.ParameterValueIntegerArray, plugin.ParameterValueObjectArray,
		plugin.ParameterValueStringMap, plugin.ParameterValueJSON:
		return true
	default:
		return false
	}
}

// localizedInvalidOptionValueType returns the runtime diagnostic for a value
// that does not match its metadata-declared JSON type.
func localizedInvalidOptionValueType(parameter plugin.Parameter, raw, language string) error {
	valueType := parameter.ValueType
	if valueType == "" {
		valueType = plugin.ParameterValueString
	}
	// An invalid document may contain credentials under arbitrary keys or be
	// too incomplete to redact safely, even when passed to a scalar option.
	trimmed := strings.TrimSpace(raw)
	if compositeParameterValueType(valueType) || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return fmt.Errorf(messageText("error.invalid_structured_option", language), "--"+parameter.Flag, valueType)
	}
	return fmt.Errorf(messageText("error.invalid_option_value_type", language), raw, "--"+parameter.Flag, valueType)
}

// requestPathPlaceholder recognizes normalized command argument names in API paths.
var requestPathPlaceholder = regexp.MustCompile(`\{([^{}]+)}`)

// resolveRequestPath substitutes each argument as one escaped URL path segment.
func resolveRequestPath(path string, arguments map[string]string) (string, error) {
	var missing string
	resolved := requestPathPlaceholder.ReplaceAllStringFunc(path, func(placeholder string) string {
		name := placeholder[1 : len(placeholder)-1]
		value := arguments[name]
		if value == "" {
			if missing == "" {
				missing = name
			}
			return placeholder
		}
		if value == "." || value == ".." {
			return strings.ReplaceAll(value, ".", "%2E")
		}
		return url.PathEscape(value)
	})
	if missing != "" {
		return "", diagnostic.New("error.missing_required_argument", missing)
	}
	return resolved, nil
}
