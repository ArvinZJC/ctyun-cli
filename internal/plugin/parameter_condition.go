/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
)

// SelectorValues lists the alternatives for a single parameter in declaration
// order. Callers must treat the returned values as read-only.
func (condition ParameterCondition) SelectorValues() []string {
	if condition.Equals != "" {
		return []string{condition.Equals}
	}
	return condition.In
}

// MatchParameterCondition evaluates a requirement using explicit inputs and
// documented defaults. It returns the matching selector from the rule for
// diagnostics. Unconditional and composite rules have no single selector.
func MatchParameterCondition(condition ParameterCondition, parameters []Parameter, values map[string]string) (string, bool) {
	if condition.Always {
		return "", true
	}
	if len(condition.All) > 0 {
		for _, child := range condition.All {
			if _, matches := MatchParameterCondition(child, parameters, values); !matches {
				return "", false
			}
		}
		return "", true
	}
	value := ParameterValueOrDefault(condition.Parameter, parameters, values)
	if value == "" {
		return "", false
	}
	selectors := condition.SelectorValues()
	if slices.Contains(selectors, value) {
		return value, true
	}
	for _, parameter := range parameters {
		if parameter.Name != condition.Parameter {
			continue
		}
		switch parameter.ValueType {
		case ParameterValueInteger:
			integer := integerSelector(value)
			for _, selector := range selectors {
				if integerSelector(selector) == integer {
					return selector, true
				}
			}
		case ParameterValueNumber:
			return matchNumericSelector(parameter, value, selectors)
		}
		break
	}
	return "", false
}

// integerSelector removes the only spelling differences permitted for JSON
// integers without converting an arbitrarily long identifier to a machine int.
func integerSelector(value string) string {
	value = strings.Trim(value, " \t\r\n")
	if value == "-0" {
		return "0"
	}
	return value
}

// matchNumericSelector compares decimal and exponent spellings without
// rounding the values or treating non-numeric selectors as numbers.
func matchNumericSelector(parameter Parameter, value string, selectors []string) (string, bool) {
	number, err := ParseParameterValue(parameter, value)
	if err != nil {
		return "", false
	}
	for _, selector := range selectors {
		candidate, err := ParseParameterValue(parameter, selector)
		if err == nil && jsonvalue.Equal(number, candidate) {
			return selector, true
		}
	}
	return "", false
}

// ValidateParameterCondition checks mutually exclusive condition forms and
// recursively verifies selectors against declared command parameters. The label
// is the visible command path or the operation under review in a source catalogue.
func ValidateParameterCondition(condition ParameterCondition, commandLabel string, parameters map[string]Parameter) error {
	composite := condition.Always || len(condition.All) > 0
	if composite {
		if (condition.Always && len(condition.All) > 0) || condition.Parameter != "" || condition.Equals != "" || len(condition.In) > 0 {
			return diagnostic.New("error.command_conditional_mixed_modes", commandLabel)
		}
		for _, child := range condition.All {
			if err := ValidateParameterCondition(child, commandLabel, parameters); err != nil {
				return err
			}
		}
		return nil
	}
	if condition.Parameter == "" {
		return diagnostic.New("error.command_conditional_missing_parameter", commandLabel)
	}
	if _, ok := parameters[condition.Parameter]; !ok {
		return diagnostic.New("error.command_conditional_unknown_parameter", commandLabel, condition.Parameter)
	}
	if condition.Equals == "" && len(condition.In) == 0 {
		return diagnostic.New("error.command_conditional_missing_match", commandLabel, condition.Parameter)
	}
	if condition.Equals != "" && len(condition.In) > 0 {
		return diagnostic.New("error.command_conditional_duplicate_match", commandLabel, condition.Parameter)
	}
	return nil
}
