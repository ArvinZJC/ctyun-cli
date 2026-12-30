/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestWrappedTablePath renders a response described with or without the
// HTTP wrapper and keeps an explicit wrapper authoritative.
func TestWrappedTablePath(t *testing.T) {
	table := plugin.Table{RowPath: "httpresult.returnObj", Columns: []plugin.TableColumn{{Key: "name", Path: "name"}}}
	data := map[string]any{"name": "selected"}
	resp := map[string]any{"statusCode": 800, "returnObj": data}
	for _, body := range []map[string]any{resp, {"httpstatus": 200, "httpresult": resp, "returnObj": map[string]any{"name": "wrong"}}} {
		if rows, err := rowsFromPayload(body, table); err != nil || len(rows) != 1 || rows[0]["name"] != "selected" {
			t.Errorf("rows=%v, err=%v", rows, err)
		}
	}
	if _, err := rowsFromPayload(map[string]any{"returnObj": data}, table); err == nil {
		t.Error("accepted unrelated JSON without a service envelope")
	}
}

// TestCommandTablePreservesLiveMatches leaves API filtering to the service while
// retaining local parameter filtering for static fixture responses.
func TestCommandTablePreservesLiveMatches(t *testing.T) {
	bundle := plugin.Bundle{Tables: plugin.Tables{Tables: map[string]plugin.Table{
		"instances": {RowPath: "items", Columns: []plugin.TableColumn{{Key: "name", Path: "name", Labels: map[string]string{"en-US": "Name"}}}},
	}}}
	command := plugin.Command{Table: "instances", Parameters: []plugin.Parameter{{Name: "name", Target: "name"}}}
	payload := map[string]any{"items": []any{map[string]any{"name": "web"}, map[string]any{"name": "web-01"}}}
	for _, fixture := range []bool{false, true} {
		t.Run(map[bool]string{false: "live fuzzy matches", true: "fixture exact matches"}[fixture], func(t *testing.T) {
			var out bytes.Buffer
			opts := globalOptions{Output: "table", Language: "en-US", Fixture: fixture}
			err := renderCommandPayload(&out, io.Discard, bundle, command, map[string]string{"name": "web"}, opts, payload, nil, "", config.Profile{}, func(string) string { return "" })
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "web") || strings.Contains(out.String(), "web-01") == fixture {
				t.Fatalf("fixture=%v output=%s", fixture, out.String())
			}
		})
	}
}

// TestFixtureFilterRejectsInvalidTypedInput checks the rendering boundary when
// the caller has supplied malformed JSON for a mapped option.
func TestFixtureFilterRejectsInvalidTypedInput(t *testing.T) {
	table := plugin.Table{RowPath: "$", Columns: []plugin.TableColumn{{Key: "value", Path: "value"}}}
	bundle := plugin.Bundle{Tables: plugin.Tables{Tables: map[string]plugin.Table{"item": table}}}
	command := plugin.Command{Table: "item", Parameters: []plugin.Parameter{{Name: "data", Flag: "data", Target: "value", ValueType: plugin.ParameterValueJSON}}}
	opts := globalOptions{Output: "table", Language: "en-GB", Fixture: true, Table: "compact"}
	err := renderCommandPayload(io.Discard, io.Discard, bundle, command, map[string]string{"data": "sensitive"}, opts, map[string]any{}, nil, "", config.Profile{}, func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "--data") || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("expected a diagnostic naming only the invalid option, got %v", err)
	}
}

// TestFixtureFiltersUseTypedValues checks the original JSON before table formatting
// can erase array boundaries, object structure or the distinction between null and a missing field.
func TestFixtureFiltersUseTypedValues(t *testing.T) {
	table := plugin.Table{RowPath: "items", Columns: []plugin.TableColumn{
		{Key: "id", Path: "id"},
		{Key: "value", Path: "data.value"},
	}}
	bundle := plugin.Bundle{Tables: plugin.Tables{Tables: map[string]plugin.Table{"items": table}}}
	for _, tc := range []struct {
		name         string
		kind         plugin.ParameterValueType
		input        string
		match, other any
	}{
		{"array boundaries", plugin.ParameterValueStringArray, `[ "a, b" ]`, []any{"a, b"}, []any{"a", "b"}},
		{"object order and separators", plugin.ParameterValueStringMap, `{"b":"2","a":"1"}`, map[string]any{"a": "1", "b": "2"}, map[string]any{"a": "1; b=2"}},
		{"numeric identity", plugin.ParameterValueIntegerArray, "[9007199254740993]", []any{json.Number("9007199254740993.0")}, []any{json.Number("9007199254740992")}},
		{"null", plugin.ParameterValueJSON, "null", nil, "null"},
		{"quoted string", plugin.ParameterValueJSON, `"true"`, "true", true},
		{"integer whitespace", plugin.ParameterValueInteger, " 17 ", json.Number("17"), json.Number("18")},
		{"textual response", plugin.ParameterValueInteger, "17", "17", "017"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := plugin.Command{Table: "items", Parameters: []plugin.Parameter{{Name: "input", Target: "data.value", ValueType: tc.kind}}}
			payload := map[string]any{"items": []any{
				map[string]any{"id": "other", "data": map[string]any{"value": tc.other}},
				map[string]any{"id": "missing"},
				map[string]any{"id": "match", "data": map[string]any{"value": tc.match}},
			}}
			opts := globalOptions{Output: "table", Table: "compact", Language: "en-GB", Fixture: true, Columns: []string{"id"}, NoHeader: true}
			var out bytes.Buffer
			if err := renderCommandPayload(&out, io.Discard, bundle, command, map[string]string{"input": tc.input}, opts, payload, nil, "", config.Profile{}, func(string) string { return "" }); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(out.String()); got != "match" {
				t.Fatalf("matching rows = %q, want only match", got)
			}
		})
	}
}
