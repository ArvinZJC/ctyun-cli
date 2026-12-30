/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package waiter

import "testing"

// TestWrappedResponsePaths resolves both documented and wrapped states. A
// present but invalid wrapper must not silently select a different result.
func TestWrappedResponsePaths(t *testing.T) {
	result := map[string]any{"statusCode": 800, "returnObj": map[string]any{
		"status": "done", "rows": []any{map[string]any{"id": "selected", "status": "done"}},
	}}
	for _, spec := range []Spec{
		{Path: "httpresult.returnObj.status", Success: "done"},
		{Selector: &Selector{Path: "httpresult.returnObj.rows", Key: "id", Value: "selected"}, Path: "status", Success: "done"},
	} {
		for _, body := range []map[string]any{result, {"httpstatus": 200, "httpresult": result}} {
			if state, err := Evaluate(spec, body); err != nil || state != Success {
				t.Errorf("state=%s, error=%v", state, err)
			}
			if err := ValidateExample(spec, body); err != nil {
				t.Errorf("example: %v", err)
			}
		}
		for _, body := range []map[string]any{{"returnObj": result["returnObj"]}, {"statusCode": 800, "httpresult": nil, "returnObj": result["returnObj"]}} {
			if _, err := Evaluate(spec, body); err == nil {
				t.Error("accepted a missing or invalid result")
			}
		}
	}
}

// TestEvaluateWaiterSuccessFailureAndPending covers all three outcomes of one poll.
func TestEvaluateWaiterSuccessFailureAndPending(t *testing.T) {
	spec := Spec{Path: "returnObj.status", Success: "running", Failure: "error"}

	state, err := Evaluate(spec, map[string]any{"returnObj": map[string]any{"status": "running"}})
	if err != nil {
		t.Fatalf("Evaluate returned error: %v", err)
	}
	if state != Success {
		t.Fatalf("state = %s, want success", state)
	}

	state, err = Evaluate(spec, map[string]any{"returnObj": map[string]any{"status": "starting"}})
	if err != nil {
		t.Fatalf("Evaluate returned error: %v", err)
	}
	if state != Pending {
		t.Fatalf("state = %s, want pending", state)
	}

	state, err = Evaluate(spec, map[string]any{"returnObj": map[string]any{"status": "error"}})
	if err != nil {
		t.Fatalf("Evaluate returned error: %v", err)
	}
	if state != Failure {
		t.Fatalf("state = %s, want failure", state)
	}
}

// TestEvaluateWaiterReportsMissingAndNonObjectPaths distinguishes malformed
// response paths from valid states that still require another poll.
func TestEvaluateWaiterReportsMissingAndNonObjectPaths(t *testing.T) {
	spec := Spec{Path: "returnObj.status", Success: "running", Failure: "error"}

	state, err := Evaluate(spec, map[string]any{"returnObj": map[string]any{}})
	if err == nil {
		t.Fatal("Evaluate returned nil error for missing path")
	}
	if state != Pending {
		t.Fatalf("state = %s, want pending on missing path", state)
	}

	state, err = Evaluate(spec, map[string]any{"returnObj": "not-object"})
	if err == nil {
		t.Fatal("Evaluate returned nil error for non-object path")
	}
	if state != Pending {
		t.Fatalf("state = %s, want pending on non-object path", state)
	}
}
