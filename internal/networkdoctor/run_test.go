/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package networkdoctor

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/distribution"
)

// TestRunVerifiesSignedSourcesAndCTyunReachability checks that concurrent
// probes produce serial progress events and one row per mirror or endpoint.
func TestRunVerifiesSignedSourcesAndCTyunReachability(t *testing.T) {
	plan, dependencies := signedTestPlan(t, nil)
	var progressIDs []string
	var observing atomic.Bool
	report, err := Run(context.Background(), plan, time.Second, dependencies, func(progress Progress) error {
		if !observing.CompareAndSwap(false, true) {
			t.Fatal("observer called concurrently")
		}
		defer observing.Store(false)
		progressIDs = append(progressIDs, progress.Check.ID)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.FailedCapabilities) != 0 || report.Counts.Failed != 0 {
		t.Fatalf("report = %#v", report)
	}
	if len(progressIDs) != len(plan.Checks) {
		t.Fatalf("progress events = %d, want %d", len(progressIDs), len(plan.Checks))
	}
	want := []struct {
		kind       CheckKind
		subject    string
		sourceName string
		target     string
	}{
		{kind: CheckSource, subject: "core", sourceName: "github", target: "https://github.example.test"},
		{kind: CheckSource, subject: "core", sourceName: "gitee", target: "https://gitee.example.test"},
		{kind: CheckEndpoint, subject: "ctyun", target: "https://ctapi.example.test"},
	}
	if len(report.Results) != len(want) {
		t.Fatalf("visible results = %#v, want %d rows", report.Results, len(want))
	}
	for index, expected := range want {
		check := report.Results[index].Check
		if check.Kind != expected.kind || check.Subject != expected.subject || check.SourceName != expected.sourceName || check.Target != expected.target {
			t.Fatalf("result %d check = %#v, want %#v", index, check, expected)
		}
		if report.Results[index].DetailKey != "doctor.detail."+string(expected.kind)+"_passed" {
			t.Fatalf("result %d detail = %q", index, report.Results[index].DetailKey)
		}
	}
}

// TestRunFoldsMissingPublicKeyIntoVisibleSourceResults checks that the lack of a
// trusted key prevents both mirrors from being treated as usable alternatives.
func TestRunFoldsMissingPublicKeyIntoVisibleSourceResults(t *testing.T) {
	plan, dependencies := signedTestPlan(t, nil)
	plan.PublicKey = ""
	report, err := Run(context.Background(), plan, time.Second, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 3 || report.Counts != (Counts{Passed: 1, Failed: 2}) {
		t.Fatalf("report = %#v", report)
	}
	for _, result := range report.Results[:2] {
		if result.Check.Kind != CheckSource || result.Status != StatusFailed || result.Category != FailurePublicKey || result.DetailKey != "doctor.detail.public_key" {
			t.Fatalf("source result = %#v", result)
		}
	}
	if report.Results[2].Check.Kind != CheckEndpoint || report.Results[2].Check.Target != "https://ctapi.example.test" {
		t.Fatalf("endpoint result = %#v", report.Results[2])
	}
}

// TestRunInterruptedBeforeCapability checks the interval after mirror checks
// finish but before the runner has recorded their aggregate result.
func TestRunInterruptedBeforeCapability(t *testing.T) {
	stop := errors.New("progress stopped")
	for _, test := range []struct {
		name     string
		fallback bool
		want     Counts
	}{
		{"both unavailable", false, Counts{Passed: 1, Failed: 2}},
		{"fallback available", true, Counts{Passed: 2, Warning: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, dependencies := signedTestPlan(t, func(req *http.Request) error {
				if req.URL.Host == "github.example.test" || !test.fallback && req.URL.Host == "gitee.example.test" {
					return errors.New("mirror unavailable")
				}
				return nil
			})
			report, err := Run(t.Context(), plan, time.Second, dependencies, func(progress Progress) error {
				if progress.Check.Kind == CheckVerification && progress.Check.SourceName == "gitee" {
					return stop
				}
				return nil
			})
			if !errors.Is(err, stop) || report.Counts != test.want {
				t.Fatalf("partial counts = %+v, error = %v, want %+v and observer error", report.Counts, err, test.want)
			}
		})
	}
}

// TestRunShowsOneVisibleResultPerUniqueCTyunOrigin checks that multiple paths
// on one origin share a result without changing the order of the other origins.
func TestRunShowsOneVisibleResultPerUniqueCTyunOrigin(t *testing.T) {
	basePlan, dependencies := signedTestPlan(t, nil)
	plan, err := Build(Input{
		CTyunEndpoints: []string{
			"https://first.ctapi.example.test/v1",
			"https://second.ctapi.example.test/v2",
			"https://first.ctapi.example.test/other",
		},
		PublicKey: basePlan.PublicKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := Run(context.Background(), plan, time.Second, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantTargets := []string{"https://first.ctapi.example.test", "https://second.ctapi.example.test"}
	if len(report.Results) != len(wantTargets) {
		t.Fatalf("results = %#v", report.Results)
	}
	for index, want := range wantTargets {
		if result := report.Results[index]; result.Check.Kind != CheckEndpoint || result.Check.Target != want || result.Status != StatusPassed {
			t.Fatalf("result %d = %#v, want endpoint %q", index, result, want)
		}
	}
}

// TestRunTreatsWorkingFallbackAsWarning keeps a failed primary visible when
// the fallback verifies the same index.
func TestRunTreatsWorkingFallbackAsWarning(t *testing.T) {
	plan, dependencies := signedTestPlan(t, func(req *http.Request) error {
		if req.URL.Host == "github.example.test" {
			return errors.New("github unavailable")
		}
		return nil
	})
	report, err := Run(context.Background(), plan, time.Second, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.FailedCapabilities) != 0 || report.Counts != (Counts{Passed: 2, Warning: 1}) {
		t.Fatalf("report = %#v", report)
	}
}

// TestRunFailsCapabilityWhenEveryMirrorFails distinguishes an unavailable
// source from a successful check of the independent API endpoint.
func TestRunFailsCapabilityWhenEveryMirrorFails(t *testing.T) {
	plan, dependencies := signedTestPlan(t, func(req *http.Request) error {
		if strings.Contains(req.URL.Host, "example.test") && req.URL.Host != "ctapi.example.test" {
			return errors.New("source unavailable")
		}
		return nil
	})
	report, err := Run(context.Background(), plan, 100*time.Millisecond, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.FailedCapabilities, "core-source") || report.Counts.Failed == 0 {
		t.Fatalf("report = %#v", report)
	}
}

// TestRunUsesProxyRouteWithoutResolvingDestination ensures only the shared
// proxy needs to be resolvable by the client.
func TestRunUsesProxyRouteWithoutResolvingDestination(t *testing.T) {
	proxyURL, err := url.Parse("https://proxy.example.test:8443")
	if err != nil {
		t.Fatal(err)
	}
	resolved := make(map[string]int)
	plan, dependencies := signedTestPlan(t, nil)
	plan, err = Build(Input{
		Sources:        []SourceInput{{Capability: "core-source", Subject: "core", Source: distribution.Source{Name: "github", URL: "https://github.example.test/core"}, IndexName: "core-index.json", SignatureName: "core-index.sig"}},
		CTyunEndpoints: []string{"https://ctapi.example.test"},
		PublicKey:      plan.PublicKey,
		Proxy: func(*http.Request) (*url.URL, error) {
			return proxyURL, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dependencies.Proxy = func(*http.Request) (*url.URL, error) { return proxyURL, nil }
	dependencies.Resolver = resolverFunc(func(_ context.Context, host string) ([]string, error) {
		resolved[host]++
		if host != "proxy.example.test" {
			return nil, errors.New("destination DNS unavailable")
		}
		return []string{"192.0.2.10"}, nil
	})
	report, err := Run(context.Background(), plan, time.Second, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Failed != 0 || resolved["github.example.test"] != 0 || resolved["ctapi.example.test"] != 0 || resolved["proxy.example.test"] != 1 {
		t.Fatalf("report = %#v, resolved = %#v", report, resolved)
	}
}

// TestRunPropagatesObserverErrorAndCancellation distinguishes an interrupted
// report from one where the probes themselves were cancelled.
func TestRunPropagatesObserverErrorAndCancellation(t *testing.T) {
	plan, dependencies := signedTestPlan(t, nil)
	want := errors.New("progress writer")
	partial, err := Run(context.Background(), plan, time.Second, dependencies, func(Progress) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("observer error = %v, want %v", err, want)
	}
	if len(partial.Results) != 0 || partial.Counts != (Counts{}) {
		t.Fatalf("no terminal checks had completed when progress stopped, got %+v", partial.Counts)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := Run(ctx, plan, time.Second, dependencies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Failed == 0 && report.Counts.Skipped == 0 {
		t.Fatalf("cancelled report = %#v", report)
	}
}

// TestRunKeepsCompletedChains verifies the result and cumulative duration of
// an independent endpoint when an unresolved source prevents further progress.
func TestRunKeepsCompletedChains(t *testing.T) {
	plan, err := Build(Input{CTyunEndpoints: []string{"https://ctapi.example.test"}})
	if err != nil {
		t.Fatal(err)
	}
	plan.Checks = append(plan.Checks, Check{
		ID: "source", Kind: CheckVerification, SourceName: "mirror", DependsOn: []string{"missing"},
	})
	_, dependencies := signedTestPlan(t, nil)
	// The route and HTTPS probes run in successive waves. Give each a
	// measurable duration even when the system clock would return equal values.
	var tick atomic.Int64
	dependencies.Now = func() time.Time { return time.UnixMilli(tick.Add(1)) }
	report, err := Run(context.Background(), plan, time.Second, dependencies, nil)
	requireDependencyCycle(t, err)
	if len(report.Results) != 1 || report.Counts != (Counts{Passed: 1}) {
		t.Fatalf("expected only the completed endpoint, got %+v", report.Counts)
	}
	if result := report.Results[0]; result.Check.Kind != CheckEndpoint || result.Duration != 2*time.Millisecond {
		t.Fatalf("endpoint result = %+v", result)
	}
}

// TestRunCoversDefaultsSkippedObserverAndDependencyCycle checks early returns
// when there is no work, progress fails or no dependency can be satisfied.
func TestRunCoversDefaultsSkippedObserverAndDependencyCycle(t *testing.T) {
	report, err := Run(context.Background(), Plan{}, 0, Dependencies{}, nil)
	if err != nil || len(report.Results) != 0 {
		t.Fatalf("empty run = %#v, %v", report, err)
	}
	want := errors.New("skipped observer")
	plan := Plan{PublicKey: "", Checks: []Check{
		{ID: "key", Kind: CheckConfiguration, Sequence: 0},
		{ID: "dependent", Kind: CheckHTTPS, Sequence: 1, DependsOn: []string{"key"}},
	}}
	events := 0
	_, err = Run(context.Background(), plan, time.Second, Dependencies{}, func(Progress) error {
		events++
		if events == 2 {
			return want
		}
		return nil
	})
	if !errors.Is(err, want) {
		t.Fatalf("observer error = %v, want %v", err, want)
	}
	cycle := Plan{Checks: []Check{
		{ID: "route", Kind: CheckRoute, DependsOn: []string{"endpoint"}},
		{ID: "endpoint", Kind: CheckHTTPS, Subject: "ctyun", DependsOn: []string{"route"}},
	}}
	partial, err := Run(t.Context(), cycle, time.Second, Dependencies{}, nil)
	requireDependencyCycle(t, err)
	if len(partial.Results) != 0 {
		t.Fatalf("cyclic checks produced %d rows", len(partial.Results))
	}
}

// requireDependencyCycle checks the diagnostic shared by missing prerequisites
// and cycles before the caller inspects the partial report.
func requireDependencyCycle(t *testing.T, err error) {
	t.Helper()
	failure, ok := errors.AsType[diagnostic.Error](err)
	if !ok || failure.Key != "error.doctor_dependency_cycle" {
		t.Fatalf("expected a dependency cycle diagnostic, got %v", err)
	}
}

// signedTestPlan provides two mirrors of a signed index, an independent API
// endpoint and an optional failure for selected requests.
func signedTestPlan(t *testing.T, failure func(*http.Request) error) (Plan, Dependencies) {
	t.Helper()
	index := []byte(`{"schema":1}`)
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, index)))
	plan, err := Build(Input{
		Sources: []SourceInput{{
			Capability: "core-source", Subject: "core",
			Source:    distribution.Source{Name: "github", URL: "https://github.example.test/core", Fallbacks: []distribution.Source{{Name: "gitee", URL: "https://gitee.example.test/core"}}},
			IndexName: "core-index.json", SignatureName: "core-index.sig",
		}},
		CTyunEndpoints: []string{"https://ctapi.example.test"},
		PublicKey:      base64.StdEncoding.EncodeToString(publicKey),
	})
	if err != nil {
		t.Fatal(err)
	}
	dependencies := Dependencies{
		Resolver: resolverFunc(func(context.Context, string) ([]string, error) { return []string{"192.0.2.1"}, nil }),
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if failure != nil {
				if err := failure(req); err != nil {
					return nil, err
				}
			}
			if req.Method == http.MethodHead {
				return response(http.StatusNotFound, nil), nil
			}
			if strings.HasSuffix(req.URL.Path, ".sig") {
				return response(http.StatusOK, signature), nil
			}
			return response(http.StatusOK, index), nil
		}),
	}
	return plan, dependencies
}

// resolverFunc accepts a per-test DNS lookup without changing the system resolver.
type resolverFunc func(context.Context, string) ([]string, error)

// LookupHost passes the probe context and selected host to the test.
func (resolver resolverFunc) LookupHost(ctx context.Context, host string) ([]string, error) {
	return resolver(ctx, host)
}

// roundTripFunc supplies HTTP responses without contacting the configured sources.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip lets the test inspect the exact request made by the probe.
func (roundTrip roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}

// response gives each simulated request its own readable, closable body.
func response(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body)))}
}
