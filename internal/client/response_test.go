/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"encoding/json"
	"testing"
)

// TestWrappedStatusCode reads the service status in wrapped examples while
// retaining the normal top-level status and unrelated JSON responses.
func TestWrappedStatusCode(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"httpstatus":200,"httpresult":{"statusCode":"900"}}`, false},
		{`{"httpstatus":200,"httpresult":{"statusCode":800}}`, true},
		{`{"statusCode":900,"httpstatus":200,"httpresult":{"statusCode":800}}`, false},
		{`{"statusCode":800,"httpstatus":200,"httpresult":{"statusCode":900}}`, true},
		{`{"httpresult":{"statusCode":900}}`, true},
		{`{"httpstatus":200,"httpresult":{"data":1}}`, true},
	} {
		payload, err := DecodeResponse([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if err := validateCTyunStatusCode(payload, []byte(tc.body), RequestSpec{}); (err == nil) != tc.ok {
			t.Errorf("status of %s: %v", tc.body, err)
		}
	}
}

// TestStatusGuardRequiresResultData keeps an error response from satisfying
// its own success condition, including when the service envelope is wrapped.
func TestStatusGuardRequiresResultData(t *testing.T) {
	for _, tc := range []struct {
		body, path string
		ok         bool
	}{
		{`{"statusCode":900,"message":"missing region"}`, "statusCode", false},
		{`{"statusCode":900,"message":"missing region"}`, "message", false},
		{`{"statusCode":900,"success":false}`, "success", false},
		{`{"httpstatus":200,"httpresult":{"statusCode":900,"success":false}}`, "httpresult.success", false},
		{`{"statusCode":900,"returnObj":{"success":false}}`, "returnObj.success", true},
		{`{"httpstatus":200,"httpresult":{"statusCode":900}}`, "httpstatus", false},
		{`{"httpstatus":200,"httpresult":{"statusCode":900}}`, "httpresult", false},
		{`{"httpstatus":200,"httpresult":{"statusCode":900}}`, "httpresult.statusCode", false},
		{`{"httpstatus":200,"httpresult":{"statusCode":900,"returnObj":{"satisfied":false}}}`, "httpresult.returnObj.satisfied", true},
		{`{"statusCode":900,"returnObj":{"statusCode":0}}`, "returnObj.statusCode", true},
	} {
		payload, err := DecodeResponse([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		spec := RequestSpec{AcceptedStatuses: []AcceptedStatusRule{{Code: "900", RequiredPath: tc.path}}}
		err = validateCTyunStatusCode(payload, []byte(tc.body), spec)
		if (err == nil) != tc.ok {
			t.Errorf("guard %q on %s returned %v, want success %t", tc.path, tc.body, err, tc.ok)
		}
	}
}

// TestDecodeResponsePreservesResourceIdentities protects exact waiter matching
// and JSON output from scientific notation and integer rounding.
func TestDecodeResponsePreservesResourceIdentities(t *testing.T) {
	payload, err := DecodeResponse([]byte(`{"small":1000000,"large":9007199254740993}`))
	if err != nil {
		t.Fatal(err)
	}
	if payload["small"] != json.Number("1000000") || payload["large"] != json.Number("9007199254740993") {
		t.Fatal(payload)
	}
	for _, data := range []string{`{`, `[]`, `{} {}`, `{} broken`} {
		if _, err := DecodeResponse([]byte(data)); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

// TestStatusCodeScalarForms retains compatibility for direct in-memory callers
// as well as losslessly decoded API responses.
func TestStatusCodeScalarForms(t *testing.T) {
	for _, value := range []any{float64(800), "800", json.Number("800"), json.Number("800.0"), json.Number("8e2")} {
		if got := ctyunStatusCode(value); got != "800" {
			t.Fatalf("%v: %s", value, got)
		}
	}
}

// TestNullResponsePreservesEmptyPayload retains the response decoder's legacy
// null behavior instead of turning it into a malformed-object diagnostic.
func TestNullResponsePreservesEmptyPayload(t *testing.T) {
	payload, err := DecodeResponse([]byte(`null`))
	if err != nil || payload != nil {
		t.Fatalf("payload=%v error=%v", payload, err)
	}
}
