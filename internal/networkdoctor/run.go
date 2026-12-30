/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package networkdoctor

import (
	"context"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// Progress describes one serialized diagnostic completion event.
type Progress struct {
	Completed int
	Total     int
	Check     Check
}

// Observer receives serialized progress events from the runner coordinator.
type Observer func(Progress) error

// Run executes a diagnostic plan in concurrent dependency waves. If progress
// stops, the partial report covers only checks recorded before the error.
func Run(ctx context.Context, plan Plan, timeout time.Duration, dependencies Dependencies, observer Observer) (Report, error) {
	dependencies = defaultDependencies(dependencies)
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	completed := make(map[string]Result, len(plan.Checks))
	data := make(map[string][]byte)
	remaining := len(plan.Checks)
	for remaining > 0 {
		ready, skipped := readyChecks(plan.Checks, completed)
		for _, result := range skipped {
			completed[result.Check.ID] = result
			remaining--
			if err := observeProgress(observer, completed, plan.Checks, result.Check); err != nil {
				return buildReport(plan, completed), err
			}
		}
		if len(ready) == 0 && len(skipped) > 0 {
			continue
		}
		if len(ready) == 0 {
			return buildReport(plan, completed), diagnostic.New("error.doctor_dependency_cycle")
		}
		outputs := runWave(ctx, ready, plan, timeout, dependencies, data, completed)
		for _, output := range outputs {
			completed[output.result.Check.ID] = output.result
			if output.data != nil {
				data[output.result.Check.ID] = output.data
			}
			remaining--
			if err := observeProgress(observer, completed, plan.Checks, output.result.Check); err != nil {
				return buildReport(plan, completed), err
			}
		}
	}
	return buildReport(plan, completed), nil
}

// defaultDependencies fills omitted production resolver, transport, proxy, and clock values.
func defaultDependencies(dependencies Dependencies) Dependencies {
	if dependencies.Resolver == nil {
		dependencies.Resolver = net.DefaultResolver
	}
	if dependencies.Transport == nil {
		dependencies.Transport = http.DefaultTransport
	}
	if dependencies.Proxy == nil {
		dependencies.Proxy = http.ProxyFromEnvironment
	}
	if dependencies.Now == nil {
		dependencies.Now = time.Now
	}
	return dependencies
}

// readyChecks selects the next dependency wave and materializes skipped checks.
func readyChecks(checks []Check, completed map[string]Result) ([]Check, []Result) {
	var ready []Check
	var skipped []Result
	for _, check := range checks {
		if _, ok := completed[check.ID]; ok {
			continue
		}
		allComplete := true
		prerequisiteFailed := false
		for _, dependency := range check.DependsOn {
			result, ok := completed[dependency]
			if !ok {
				allComplete = false
				break
			}
			if result.Status == StatusFailed || result.Status == StatusSkipped {
				prerequisiteFailed = true
			}
		}
		if !allComplete {
			continue
		}
		if prerequisiteFailed && check.Kind != CheckCapability {
			skipped = append(skipped, Result{Check: check, Status: StatusSkipped, Category: FailureConfiguration, DetailKey: "doctor.detail.dependency"})
			continue
		}
		ready = append(ready, check)
	}
	return ready, skipped
}

// runWave runs independent checks concurrently and returns them in plan order.
// The coordinator updates data and completed only after the whole wave returns.
func runWave(ctx context.Context, checks []Check, plan Plan, timeout time.Duration, dependencies Dependencies, data map[string][]byte, completed map[string]Result) []probeOutput {
	results := make(chan probeOutput, len(checks))
	for _, check := range checks {
		go func() {
			if check.Kind == CheckCapability {
				results <- probeOutput{result: evaluateCapabilityCheck(check, completed)}
				return
			}
			checkContext, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			results <- executeCheck(checkContext, check, plan, dependencies, data)
		}()
	}
	outputs := make([]probeOutput, 0, len(checks))
	for range checks {
		outputs = append(outputs, <-results)
	}
	slices.SortFunc(outputs, func(left, right probeOutput) int {
		return left.result.Check.Sequence - right.result.Check.Sequence
	})
	return outputs
}

// evaluateCapabilityCheck counts only confirmed successes. An alternative
// missing from an interrupted run provides no evidence of availability.
func evaluateCapabilityCheck(check Check, completed map[string]Result) Result {
	result := Result{Check: check, Status: StatusPassed, DetailKey: "doctor.detail.passed"}
	passed := 0
	for _, dependency := range check.DependsOn {
		if alternative, ok := completed[dependency]; ok && alternative.Status == StatusPassed {
			passed++
		}
	}
	if passed == 0 {
		result.Status = StatusFailed
		result.DetailKey = "doctor.detail.capability_failed"
	} else if passed < len(check.DependsOn) {
		result.Status = StatusWarning
		result.DetailKey = "doctor.detail.capability_degraded"
	}
	return result
}

// observeProgress emits one coordinator-owned progress event when configured.
func observeProgress(observer Observer, completed map[string]Result, checks []Check, check Check) error {
	if observer == nil {
		return nil
	}
	return observer(Progress{Completed: len(completed), Total: len(checks), Check: check})
}

// buildReport preserves the order of completed checks and records only
// capabilities whose checks ran. A progress error can interrupt a wave after
// a mirror has been verified but before its capability has been evaluated.
func buildReport(plan Plan, completed map[string]Result) Report {
	available := make(map[string]bool, len(plan.Capabilities))
	failedCapabilities := make([]string, 0)
	for _, check := range plan.Checks {
		if check.Kind != CheckCapability {
			continue
		}
		result, done := completed[check.ID]
		if !done {
			result = evaluateCapabilityCheck(check, completed)
		}
		available[check.Capability] = result.Status != StatusFailed
		if done && result.Status == StatusFailed {
			failedCapabilities = append(failedCapabilities, check.Capability)
		}
	}
	results := visibleResults(plan.Checks, completed, available)
	return Report{Results: results, Counts: countResults(results), FailedCapabilities: failedCapabilities}
}
