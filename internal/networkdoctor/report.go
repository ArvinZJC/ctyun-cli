/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package networkdoctor

import "time"

// visibleResults projects completed checks into mirror and endpoint outcomes.
// An interrupted run can leave terminal checks pending. Looking them up as
// results would mistake a missing entry for StatusPassed and could follow a cycle.
func visibleResults(checks []Check, rawByID map[string]Result, available map[string]bool) []Result {
	results := make([]Result, 0)
	for _, check := range checks {
		if check.Kind != CheckVerification || check.SourceName == "" {
			continue
		}
		if terminal, ok := rawByID[check.ID]; ok {
			results = append(results, visibleSourceResult(terminal, rawByID, available[check.Capability]))
		}
	}
	for _, check := range checks {
		if check.Kind != CheckHTTPS || check.Subject != "ctyun" {
			continue
		}
		if terminal, ok := rawByID[check.ID]; ok {
			results = append(results, visibleEndpointResult(terminal, rawByID))
		}
	}
	return results
}

// visibleSourceResult collapses one signed-index dependency chain into one row.
func visibleSourceResult(terminal Result, rawByID map[string]Result, available bool) Result {
	check := terminal.Check
	visibleCheck := Check{
		ID:         "visible-" + check.ID,
		Capability: check.Capability,
		Subject:    check.Subject,
		SourceName: check.SourceName,
		Role:       check.Role,
		Sequence:   check.Sequence,
		Kind:       CheckSource,
		Target:     check.Target,
	}
	result := Result{Check: visibleCheck, Status: StatusPassed, Duration: dependencyDuration(check.ID, rawByID), DetailKey: "doctor.detail.source_passed"}
	if terminal.Status == StatusPassed {
		return result
	}
	result.Status = StatusFailed
	if available {
		result.Status = StatusWarning
	}
	return applyRootFailure(result, check.ID, rawByID)
}

// visibleEndpointResult collapses one CTyun route and HTTPS chain into one row.
func visibleEndpointResult(terminal Result, rawByID map[string]Result) Result {
	check := terminal.Check
	result := Result{
		Check: Check{
			ID:       "visible-" + check.ID,
			Subject:  check.Subject,
			Sequence: check.Sequence,
			Kind:     CheckEndpoint,
			Target:   check.Target,
		},
		Status:    StatusPassed,
		Duration:  dependencyDuration(check.ID, rawByID),
		DetailKey: "doctor.detail.endpoint_passed",
	}
	if terminal.Status == StatusPassed {
		return result
	}
	result.Status = StatusFailed
	return applyRootFailure(result, check.ID, rawByID)
}

// applyRootFailure copies the actionable failed prerequisite onto a visible row.
func applyRootFailure(result Result, checkID string, rawByID map[string]Result) Result {
	failure := rootFailure(checkID, rawByID)
	result.Category = failure.Category
	result.DetailKey = failure.DetailKey
	result.DetailArgs = failure.DetailArgs
	result.Err = failure.Err
	return result
}

// rootFailure finds the first deterministic failed prerequisite in one chain.
func rootFailure(checkID string, rawByID map[string]Result) Result {
	result := rawByID[checkID]
	if result.Status == StatusFailed {
		return result
	}
	for _, dependency := range result.Check.DependsOn {
		failure := rootFailure(dependency, rawByID)
		if failure.Status == StatusFailed {
			return failure
		}
	}
	return result
}

// dependencyDuration returns the longest completed dependency path duration.
func dependencyDuration(checkID string, rawByID map[string]Result) time.Duration {
	result := rawByID[checkID]
	longest := result.Duration
	for _, dependency := range result.Check.DependsOn {
		duration := result.Duration + dependencyDuration(dependency, rawByID)
		if duration > longest {
			longest = duration
		}
	}
	return longest
}
