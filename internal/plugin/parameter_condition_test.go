/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugin

import (
	"errors"
	"maps"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// TestNumericParameterConditions checks that equivalent JSON numbers activate
// the same rules while string selectors and large identifiers stay distinct.
func TestNumericParameterConditions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		valueType ParameterValueType
		input     string
		selector  string
		matches   bool
	}{
		{"integer whitespace", ParameterValueInteger, " \t1\r\n", "1", true},
		{"negative zero", ParameterValueInteger, "-0", "0", true},
		{"large integer", ParameterValueInteger, " 9007199254740993 ", "9007199254740993", true},
		{"adjacent integers", ParameterValueInteger, "9007199254740993", "9007199254740992", false},
		{"fraction", ParameterValueNumber, "0.50", "5e-1", true},
		{"exponent", ParameterValueNumber, "1e0", "1", true},
		{"adjacent decimals", ParameterValueNumber, "1.0000000000000001", "1", false},
		{"invalid input", ParameterValueNumber, "01", "1", false},
		{"invalid selector", ParameterValueInteger, "1", "1.0", false},
		{"string whitespace", ParameterValueString, " 1 ", "1", false},
		{"untyped number", "", "1.0", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parameters := []Parameter{{Name: "mode", ValueType: tc.valueType, Default: tc.input}}
			for _, condition := range []ParameterCondition{
				{Parameter: "mode", Equals: tc.selector},
				{All: []ParameterCondition{{Always: true}, {Parameter: "mode", In: []string{"2", tc.selector}}}},
			} {
				for _, values := range []map[string]string{{"mode": tc.input}, {}} {
					before := maps.Clone(values)
					if _, got := MatchParameterCondition(condition, parameters, values); got != tc.matches {
						t.Errorf("condition %#v with %v matched=%t, want %t", condition, values, got, tc.matches)
					}
					if !maps.Equal(values, before) {
						t.Fatalf("condition changed inputs from %v to %v", before, values)
					}
				}
			}
		})
	}
}

// TestParameterConditionValidation checks that malformed composites cannot hide
// unknown selectors or combine incompatible condition modes.
func TestParameterConditionValidation(t *testing.T) {
	parameters := map[string]Parameter{"mode": {Name: "mode"}}
	for _, tc := range []struct {
		name      string
		condition ParameterCondition
		valid     bool
	}{
		{"always", ParameterCondition{Always: true}, true},
		{"nested", ParameterCondition{All: []ParameterCondition{{Always: true}, {Parameter: "mode", In: []string{"a", "b"}}}}, true},
		{"all always", ParameterCondition{Always: true, All: []ParameterCondition{{Always: true}}}, false},
		{"always selector", ParameterCondition{Always: true, Parameter: "mode"}, false},
		{"always equals", ParameterCondition{Always: true, Equals: "a"}, false},
		{"always in", ParameterCondition{Always: true, In: []string{"a"}}, false},
		{"all selector", ParameterCondition{Parameter: "mode", All: []ParameterCondition{{Always: true}}}, false},
		{"empty", ParameterCondition{}, false},
		{"unknown child", ParameterCondition{All: []ParameterCondition{{Parameter: "missing", Equals: "a"}}}, false},
		{"missing match", ParameterCondition{Parameter: "mode"}, false},
		{"duplicate match", ParameterCondition{Parameter: "mode", Equals: "a", In: []string{"b"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateParameterCondition(tc.condition, "synthetic", parameters); (err == nil) != tc.valid {
				t.Fatalf("validation=%v valid=%v", err, tc.valid)
			}
		})
	}
}

// TestConditionalRequirementBindings checks both kinds of requirement and
// identifies a broken nested selector by the command path, including its argument.
func TestConditionalRequirementBindings(t *testing.T) {
	command := Command{
		ID:   "internal.change",
		Path: []string{"sample", "change", "{id}"},
		Parameters: []Parameter{
			{Name: "mode", Flag: "mode", Target: "mode"},
			{Name: "name", Flag: "name", Target: "name"},
			{Name: "zone", Flag: "zone", Target: "zone"},
		},
		ConditionalRequirements: []ConditionalRequirement{
			{When: ParameterCondition{Always: true}, Required: []string{"mode"}},
			{When: ParameterCondition{All: []ParameterCondition{{Parameter: "mode", Equals: "copy"}}}, AnyOf: []string{"name", "zone"}},
		},
	}
	if err := validateCommandParameters(command); err != nil {
		t.Fatalf("valid conditional requirements: %v", err)
	}
	command.ConditionalRequirements[1].When.All[0].Parameter = "absent"
	err := validateCommandParameters(command)
	issue, ok := errors.AsType[diagnostic.Error](err)
	if !ok || issue.Key != "error.command_conditional_unknown_parameter" || len(issue.Args) != 2 || issue.Args[0] != "sample change {id}" || issue.Args[1] != "absent" {
		t.Fatalf("nested condition diagnostic = %#v", err)
	}
}

// TestParameterConditionMatching verifies default-aware recursive evaluation
// without mutating explicitly supplied values.
func TestParameterConditionMatching(t *testing.T) {
	parameters := []Parameter{{Name: "mode", Default: "a"}, {Name: "enabled", Default: "false"}}
	condition := ParameterCondition{All: []ParameterCondition{{Always: true}, {Parameter: "mode", In: []string{"a", "b"}}, {Parameter: "enabled", Equals: "false"}}}
	for _, tc := range []struct {
		values  map[string]string
		matches bool
	}{
		{nil, true}, {map[string]string{"mode": "b"}, true}, {map[string]string{"mode": "c"}, false}, {map[string]string{"mode": ""}, false}, {map[string]string{"enabled": "true"}, false},
	} {
		before := len(tc.values)
		if _, got := MatchParameterCondition(condition, parameters, tc.values); got != tc.matches {
			t.Fatalf("match=%v values=%v", got, tc.values)
		}
		if len(tc.values) != before {
			t.Fatal("mutated inputs")
		}
	}
}
