/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	coreconfig "github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// TestPluginCommandTypedBodyValues verifies that API request bodies preserve
// the scalar and composite shapes declared by command metadata.
func TestPluginCommandTypedBodyValues(t *testing.T) {
	command := typedValueCommand()
	bundle := plugin.Bundle{
		Manifest: plugin.Manifest{API: plugin.APIInfo{EndpointURL: "https://ctapi.example.test"}},
		APIs: plugin.APIs{Operations: map[string]plugin.Operation{
			command.Operation: {
				Method:      http.MethodPost,
				Path:        "/v1/typed",
				ContentType: "application/json",
				Body: map[string]string{
					"count":   "$param.count",
					"ratio":   "$param.ratio",
					"enabled": "$param.enabled",
					"names":   "$param.names",
					"counts":  "$param.counts",
					"objects": "$param.objects",
					"labels":  "$param.labels",
					"payload": "$param.payload",
				},
			},
		}},
	}
	values := map[string]string{
		"count":   "9223372036854775808",
		"ratio":   "1.25",
		"enabled": "true",
		"names":   `["one","two"]`,
		"counts":  `[1,9223372036854775808]`,
		"objects": `[{"id":1}]`,
		"labels":  `{"env":"test"}`,
		"payload": `{"nested":[false,2]}`,
	}

	var got map[string]any
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		decoder := json.NewDecoder(request.Body)
		decoder.UseNumber()
		if err := decoder.Decode(&got); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		return typedValueResponse(), nil
	})
	_, err := executeAPICommand(bundle, command, nil, values, typedValueProfile(), func(string) string { return "" }, transport, nil, nil, "en-US")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"count":   json.Number("9223372036854775808"),
		"ratio":   json.Number("1.25"),
		"enabled": true,
		"names":   []any{"one", "two"},
		"counts":  []any{json.Number("1"), json.Number("9223372036854775808")},
		"objects": []any{map[string]any{"id": json.Number("1")}},
		"labels":  map[string]any{"env": "test"},
		"payload": map[string]any{"nested": []any{false, json.Number("2")}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request body = %#v, want %#v", got, want)
	}
}

// TestInvalidStructuredOptionPrivacy checks that diagnostics identify the
// option and expected type without copying credentials into the error.
func TestInvalidStructuredOptionPrivacy(t *testing.T) {
	disableDevelopmentBundledPluginsForTest(t)
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	writeVersionedBundle(t, dir, "demo", "0.1.0")
	command := typedValueCommand()
	command.Path = []string{"demo", "typed", "create"}
	command.Operation = ""
	command.Table = "result"
	writeRecommendationJSON(t, filepath.Join(dir, "commands.json"), plugin.Commands{Commands: []plugin.Command{command}})
	mustWrite(t, filepath.Join(dir, "tables.json"), `{"tables":{"result":{"row_path":"data","columns":[{"key":"id","path":"id","labels":{"en-GB":"ID","en-US":"ID","zh-CN":"标识"}}]}}}`)
	for _, tc := range []struct{ flag, raw, want string }{
		{"--labels", `{"registry":"example-secret","invalid":5}`, "string_map"},
		{"--objects", `[{"password":"example-secret"},`, "object_array"},
		{"--payload", `{"password":"example-secret"`, "json"},
		{"--count", ` {"password":"example-secret"}`, "integer"},
		{"--enabled", `[{"password":"example-secret"}]`, "boolean"},
	} {
		for _, language := range []string{"en-GB", "en-US", "zh-CN"} {
			var stderr bytes.Buffer
			args := []string{"--lang", language, "demo", "typed", "create", tc.flag, tc.raw}
			status := Execute(Config{Args: args, Config: []byte("{}"), PluginRoot: root, Stdout: io.Discard, Stderr: &stderr})
			message := stderr.String()
			if status != 1 || strings.Contains(message, "example-secret") || !strings.Contains(message, tc.flag) || !strings.Contains(message, tc.want) {
				t.Errorf("%s %s: exit %d, stderr %q", language, tc.flag, status, message)
			}
		}
	}
}

// TestPluginCommandInvalidTypedValueStopsBeforeRequest verifies that invalid
// typed input produces a localized visible-option error without network I/O.
func TestPluginCommandInvalidTypedValueStopsBeforeRequest(t *testing.T) {
	command := typedValueCommand()
	if _, err := parseCommandParameters(command, []string{"--enabled", "yes"}, "en-US"); err == nil || !strings.Contains(err.Error(), `invalid value "yes" for option "--enabled": expected "boolean"`) {
		t.Fatalf("parseCommandParameters error = %v", err)
	}
	called := false
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return typedValueResponse(), nil
	})
	bundle := plugin.Bundle{
		Manifest: plugin.Manifest{API: plugin.APIInfo{EndpointURL: "https://ctapi.example.test"}},
		APIs: plugin.APIs{Operations: map[string]plugin.Operation{
			command.Operation: {Method: http.MethodPost, Path: "/v1/typed", Body: map[string]string{"enabled": "$param.enabled"}},
		}},
	}

	_, err := executeAPICommand(bundle, command, nil, map[string]string{"enabled": "yes"}, typedValueProfile(), func(string) string { return "" }, transport, nil, nil, "en-US")
	if err == nil || !strings.Contains(err.Error(), `invalid value "yes" for option "--enabled": expected "boolean"`) {
		t.Fatalf("executeAPICommand error = %v", err)
	}
	if called {
		t.Fatal("transport called for invalid typed input")
	}

	called = false
	bundle.APIs.Operations[command.Operation] = plugin.Operation{
		Method: http.MethodGet,
		Path:   "/v1/typed",
		Query:  map[string]string{"enabled": "$param.enabled"},
	}
	_, err = executeAPICommand(bundle, command, nil, map[string]string{"enabled": "yes"}, typedValueProfile(), func(string) string { return "" }, transport, nil, nil, "en-US")
	if err == nil || !strings.Contains(err.Error(), `invalid value "yes" for option "--enabled": expected "boolean"`) {
		t.Fatalf("query executeAPICommand error = %v", err)
	}
	if called {
		t.Fatal("transport called for invalid typed query input")
	}
}

// TestTypedQueryValuesUseCompactJSON verifies that composite query values use
// one compact JSON string while scalar and header values remain text.
func TestTypedQueryValuesUseCompactJSON(t *testing.T) {
	command := plugin.Command{Parameters: []plugin.Parameter{
		{Name: "ids", Flag: "ids", Target: "ids", ValueType: plugin.ParameterValueStringArray},
		{Name: "token", Flag: "token", Target: "X-Token"},
	}}
	query, err := resolveQueryMap(
		map[string]string{"ids": "$param.ids"},
		coreconfig.Profile{}, nil,
		map[string]string{"ids": `[ "one", "two" ]`},
		command.Parameters, "en-US",
	)
	if err != nil {
		t.Fatal(err)
	}
	if query["ids"] != `["one","two"]` {
		t.Fatalf("query ids = %q", query["ids"])
	}
	header := resolveMap(map[string]string{"X-Token": "$param.token"}, coreconfig.Profile{}, nil, map[string]string{"token": "001"}, command.Parameters, false)
	if header["X-Token"] != "001" {
		t.Fatalf("header value = %q", header["X-Token"])
	}
}

// TestTypedHeaderLineBreaks limits whitespace removal to validated JSON
// inputs and keeps text headers and single-line values unchanged.
func TestTypedHeaderLineBreaks(t *testing.T) {
	command := plugin.Command{Operation: "demo.query", Parameters: []plugin.Parameter{
		{Name: "items", Flag: "items", Target: "items", ValueType: plugin.ParameterValueIntegerArray},
		{Name: "count", Flag: "count", Target: "count", ValueType: plugin.ParameterValueInteger},
		{Name: "text", Flag: "text", Target: "text"},
	}}
	bundle := plugin.Bundle{APIs: plugin.APIs{Operations: map[string]plugin.Operation{
		command.Operation: {Method: "GET", Path: "/query", Headers: map[string]string{
			"X-Items": "$param.items", "X-Count": "$param.count", "X-Text": "$param.text",
		}},
	}}}
	for _, tc := range []struct {
		items, count, text, want string
	}{
		{"[\n  1,\n  2\n]", "42\r\n", "001", "[1,2]"},
		{"[ 1, 2 ]", "42", "001", "[ 1, 2 ]"},
		{"[1,2]", "42", "[1,\n2]", ""},
		{"[1]\n[2]", "42", "001", ""},
	} {
		calls := 0
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("X-Items") != tc.want || r.Header.Get("X-Count") != "42" || r.Header.Get("X-Text") != "001" {
				t.Errorf("unexpected header values for %+v", tc)
			}
			return typedValueResponse(), nil
		})
		values := map[string]string{"items": tc.items, "count": tc.count, "text": tc.text}
		_, err := executeAPICommand(bundle, command, nil, values, typedValueProfile(), func(string) string { return "" }, transport, nil, nil, "en-GB")
		if tc.want == "" && (err == nil || calls != 0) || tc.want != "" && (err != nil || calls != 1) {
			t.Errorf("inputs %+v: requests = %d, error = %v", tc, calls, err)
		}
	}
}

// TestParameterValuePlaceholderUsesSharedSyntax verifies that plugin help uses
// fixed machine-oriented placeholders instead of repeating option names.
func TestParameterValuePlaceholderUsesSharedSyntax(t *testing.T) {
	tests := []struct {
		parameter plugin.Parameter
		want      string
	}{
		{parameter: plugin.Parameter{Flag: "name"}, want: "value"},
		{parameter: plugin.Parameter{Flag: "mode", AllowedValues: []string{"one", "two"}}, want: "one|two"},
		{parameter: plugin.Parameter{Flag: "ids", ValueType: plugin.ParameterValueStringArray}, want: "json"},
		{parameter: plugin.Parameter{Flag: "counts", ValueType: plugin.ParameterValueIntegerArray}, want: "json"},
		{parameter: plugin.Parameter{Flag: "objects", ValueType: plugin.ParameterValueObjectArray}, want: "json"},
		{parameter: plugin.Parameter{Flag: "labels", ValueType: plugin.ParameterValueStringMap}, want: "json"},
		{parameter: plugin.Parameter{Flag: "payload", ValueType: plugin.ParameterValueJSON}, want: "json"},
		{parameter: plugin.Parameter{Flag: "count", ValueType: plugin.ParameterValueInteger}, want: "value"},
	}
	for _, tc := range tests {
		if got := parameterValuePlaceholder(tc.parameter); got != tc.want {
			t.Fatalf("parameterValuePlaceholder(%#v) = %q, want %q", tc.parameter, got, tc.want)
		}
	}
	if got := localizedInvalidOptionValueType(plugin.Parameter{Flag: "name"}, "bad", "en-US").Error(); got != `invalid value "bad" for option "--name": expected "string"` {
		t.Fatalf("default string type error = %q", got)
	}
}

// typedValueCommand returns the synthetic command declaration shared by typed
// request tests.
func typedValueCommand() plugin.Command {
	return plugin.Command{
		ID:        "demo.typed.create",
		Operation: "demo.typed.create",
		Parameters: []plugin.Parameter{
			{Name: "count", Flag: "count", Target: "count", ValueType: plugin.ParameterValueInteger},
			{Name: "ratio", Flag: "ratio", Target: "ratio", ValueType: plugin.ParameterValueNumber},
			{Name: "enabled", Flag: "enabled", Target: "enabled", ValueType: plugin.ParameterValueBoolean},
			{Name: "names", Flag: "names", Target: "names", ValueType: plugin.ParameterValueStringArray},
			{Name: "counts", Flag: "counts", Target: "counts", ValueType: plugin.ParameterValueIntegerArray},
			{Name: "objects", Flag: "objects", Target: "objects", ValueType: plugin.ParameterValueObjectArray},
			{Name: "labels", Flag: "labels", Target: "labels", ValueType: plugin.ParameterValueStringMap},
			{Name: "payload", Flag: "payload", Target: "payload", ValueType: plugin.ParameterValueJSON},
		},
	}
}

// typedValueProfile returns credentials suitable for the in-memory signed
// request tests.
func typedValueProfile() coreconfig.Profile {
	return coreconfig.Profile{EndpointURL: "https://ctapi.example.test", AccessKey: "ak-test", SecretKey: "sk-test"}
}

// typedValueResponse returns a minimal successful CTyun JSON response.
func typedValueResponse() *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"returnObj":{}}`))}
}

// TestAPIPathArgumentsRemainSingleEscapedSegments captures the actual outbound URL.
func TestAPIPathArgumentsRemainSingleEscapedSegments(t *testing.T) {
	command := plugin.Command{Operation: "demo.show"}
	bundle := plugin.Bundle{Manifest: plugin.Manifest{API: plugin.APIInfo{EndpointURL: "https://ctapi.example.test"}}, APIs: plugin.APIs{Operations: map[string]plugin.Operation{"demo.show": {Method: http.MethodGet, Path: "/functions/{name}/tasks/{id}", Query: map[string]string{"key": "value"}}}}}
	for _, test := range []struct{ name, want string }{
		{"my-func", "my-func"}, {"space /?#%中文", "space%20%2F%3F%23%25%E4%B8%AD%E6%96%87"}, {"..", "%2E%2E"}, {".", "%2E"},
	} {
		t.Run(test.name, func(t *testing.T) {
			transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if got, want := request.URL.EscapedPath(), "/functions/"+test.want+"/tasks/task-1"; got != want {
					t.Fatalf("path = %q, want %q", got, want)
				}
				if request.URL.RawQuery != "key=value" || request.URL.Fragment != "" {
					t.Fatalf("argument altered URL structure: %s", request.URL)
				}
				return typedValueResponse(), nil
			})
			_, err := executeAPICommand(bundle, command, map[string]string{"name": test.name, "id": "task-1"}, nil, typedValueProfile(), func(string) string { return "" }, transport, nil, nil, "en-US")
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	_, err := executeAPICommand(bundle, command, map[string]string{"name": "demo"}, nil, typedValueProfile(), func(string) string { return "" }, roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("request sent with missing path argument")
		return nil, nil
	}), nil, nil, "en-US")
	requireDiagnosticKey(t, err, "error.missing_required_argument")
}
