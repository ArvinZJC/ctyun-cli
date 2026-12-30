/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package apicontract

import "testing"

// TestValidStatusGuardPath distinguishes result fields from envelope metadata
// at both supported depths and checks the syntax of every path segment.
func TestValidStatusGuardPath(t *testing.T) {
	for _, field := range []string{
		"statusCode", "success", "message", "code", "msg", "msgDesc", "requestId", "requestID",
		"description", "details", "error", "errorCode",
	} {
		for _, prefix := range []string{"", "httpresult."} {
			if ValidStatusGuardPath(prefix + field) {
				t.Errorf("accepted envelope field %q", prefix+field)
			}
		}
	}
	for _, path := range []string{
		"", ".returnObj", "returnObj.", "returnObj..satisfied", "returnObj.9bad", "returnObj.bad-name",
		"httpstatus", "httpresult", "httpresult.details.reason", "returnObj.error", "data.errorCode",
	} {
		if ValidStatusGuardPath(path) {
			t.Errorf("accepted invalid result path %q", path)
		}
	}
	for _, path := range []string{"returnObj.satisfied", "return_obj.satisfied_1", "returnObj.statusCode", "returnObj.success", "httpresult.returnObj.message", "data"} {
		if !ValidStatusGuardPath(path) {
			t.Errorf("rejected result path %q", path)
		}
	}
}

// TestResponsePath limits wrapper handling to the start of a response path.
func TestResponsePath(t *testing.T) {
	const wrapped = "httpresult.returnObj.rows"
	for _, tc := range []struct {
		body       map[string]any
		path, want string
	}{
		{map[string]any{"statusCode": 800}, wrapped, "returnObj.rows"},
		{map[string]any{"statusCode": 800, "httpresult": nil}, wrapped, wrapped},
		{map[string]any{"httpresult": map[string]any{}}, wrapped, wrapped},
		{map[string]any{"statusCode": 800}, "data." + wrapped, "data." + wrapped},
		{nil, wrapped, wrapped},
	} {
		if got := ResponsePath(tc.body, tc.path); got != tc.want {
			t.Errorf("path %q = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestParseEndpointURL covers profile overrides and escaped delimiters in path prefixes.
func TestParseEndpointURL(t *testing.T) {
	for _, raw := range []string{"https://api.example.test", "http://127.0.0.1:8080/test/", "https://[::1]/a%3Fb%23c"} {
		if ParseEndpointURL(raw) == nil {
			t.Errorf("rejected endpoint %q", raw)
		}
	}
	for _, raw := range []string{"", "https://:80", "file://host/path", "https://host/path?", "https://host#", "https://host:bad", "https://host/a b"} {
		if ParseEndpointURL(raw) != nil {
			t.Errorf("accepted endpoint %q", raw)
		}
	}
}

// TestContractValidation checks HTTP and representation invariants before execution.
func TestContractValidation(t *testing.T) {
	for _, tc := range []struct {
		method, encoding, format string
		status                   int
		valid                    bool
	}{
		{"HEAD", "", "json", 200, false}, {"HEAD", "", "empty", 200, true},
		{"DELETE", "", "empty", 204, true}, {"GET", "", "json", 204, false},
		{"GET", "", "empty", 304, true}, {"GET", "", "json", 412, false},
		{"POST", "form", "json", 200, true}, {"OPTIONS", "", "empty", 200, true},
		{"POST", "unknown", "json", 200, false},
	} {
		var request *Request
		if tc.encoding != "" {
			request = &Request{Encoding: tc.encoding}
		}
		err := Validate(tc.method, "", request, &Response{Variants: []Variant{{Status: tc.status, Format: tc.format}}})
		if (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
