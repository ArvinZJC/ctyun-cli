/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/cli"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
	"github.com/ArvinZJC/ctyun-cli/internal/version"
)

// TestAPIGatewayFormJSONBindings verifies that form fields carry one JSON
// document and preserve nested order items and special characters.
func TestAPIGatewayFormJSONBindings(t *testing.T) {
	const onDemandOrder = `{"autoPay":false,"orders":[{"items":[{"itemConfig":{"billing":"TRAFFIC"},"master":true}]}]}`
	for _, tc := range []struct {
		name, path, field, value string
		args                     []string
	}{
		{"order creation", "/v3/order/placeNewPurchaseOrder", "orderDetailJson", `{"orders":[],"note":"a&b+中文"}`, []string{"order", "create", "--order-detail-json", `{"orders":[],"note":"a&b+中文"}`}},
		{"on-demand order", "/v3/order/placeOnDemandNewPurchaseOrder", "orderDetailJson", onDemandOrder, []string{"order", "on-demand", "create", "--order-detail-json", onDemandOrder}},
		{"VM price", "/v4/order/vm/queryNewPurchaseOrderPrice", "orderDetailJson", `{"orders":[{"items":[{"serviceTag":"VMS","master":true}]}]}`, []string{"vm", "order", "price", "--order-detail-json", `{"orders":[{"items":[{"serviceTag":"VMS","master":true}]}]}`}},
		{"rule object", "/v3/createSecurityGroupRule", "jsonStr", `{"iptype":"IPv4","regionId":"self-operated-test"}`, []string{"security-group", "rule", "create", "--json-str", `{"iptype":"IPv4","regionId":"self-operated-test"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport := nativeWireTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "POST" || r.URL.Path != tc.path || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
					t.Fatalf("unexpected request: %s %s %s", r.Method, r.URL, r.Header.Get("Content-Type"))
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				values, err := url.ParseQuery(string(body))
				if err != nil {
					t.Fatal(err)
				}
				var decoded map[string]any
				if err := json.Unmarshal([]byte(values.Get(tc.field)), &decoded); err != nil {
					t.Fatalf("form field is not a JSON object: %q %v", values.Get(tc.field), err)
				}
				var expected map[string]any
				if err := json.Unmarshal([]byte(tc.value), &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(decoded, expected) {
					t.Fatalf("decoded form field = %#v, want %#v", decoded, expected)
				}
				if len(values) != 1 || len(values[tc.field]) != 1 {
					t.Fatalf("unexpected form fields: %v", values)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":{"submitted":true,"isSucceed":true}}`))}, nil
			})
			args := append([]string{"--yes", "api-gateway"}, tc.args...)
			err := cli.Run(cli.Config{Args: args, Stdout: io.Discard, Stderr: io.Discard, PluginRoot: t.TempDir(), HTTPTransport: transport, Env: func(k string) string { return map[string]string{"CTYUN_AK": "test-ak", "CTYUN_SK": "test-sk"}[k] }})
			if err != nil || calls != 1 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

// TestAPIGatewayRuleExample checks the nested fields for self-operated pools.
// The upstream request sample uses a different field and placeholder codes.
func TestAPIGatewayRuleExample(t *testing.T) {
	bundle, err := plugin.LoadBundle(repoPath(t, "plugins/api-gateway"), version.Version)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range bundle.Commands.Commands {
		if command.ID != "api-gateway.security-group.rule.create" {
			continue
		}
		args := commandSmokeArgs(t, command)
		index := slices.Index(args, "--json-str")
		if index < 0 || index+1 >= len(args) {
			t.Fatal("rule example has no --json-str value")
		}
		var rule map[string]any
		if err := json.Unmarshal([]byte(args[index+1]), &rule); err != nil {
			t.Fatal(err)
		}
		if _, found := rule["ethertype"]; found || (rule["iptype"] != "IPv4" && rule["iptype"] != "IPv6") {
			t.Error("self-operated rule example must specify IPv4 or IPv6 using iptype alone")
		}
		if rule["direction"] != "ingress" && rule["direction"] != "egress" {
			t.Errorf("invalid rule direction %v", rule["direction"])
		}
		return
	}
	t.Fatal("missing security group rule creation command")
}

// TestAPIGatewayMetricJSONHeaders checks that formatted JSON fits in one
// header without altering embedded spaces, escapes or large numeric values.
func TestAPIGatewayMetricJSONHeaders(t *testing.T) {
	const metrics = "{\r\n  \"dim\": \"instance_id,example\",\r\n  \"filter\": \"average\"\r\n}"
	const context = "{\n  \"id\": 9007199254740993,\n  \"name\": \"a  b\\nc\"\n}"
	calls := 0
	transport := nativeWireTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/v3/queryMetricData" || r.URL.RawQuery != "" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
		}
		for field, want := range map[string]string{
			"queryMetricDataInfo": `{"dim":"instance_id,example","filter":"average"}`,
			"customInfo":          `{"id":9007199254740993,"name":"a  b\nc"}`,
		} {
			if got := r.Header.Values(field); len(got) != 1 || got[0] != want {
				t.Errorf("%s = %q, want one header containing %q", field, got, want)
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":[]}`))}, nil
	})
	err := cli.Run(cli.Config{
		Args:   []string{"api-gateway", "metric", "query", "--query-metric-data-info", metrics, "--custom-info", context, "--output", "json"},
		Stdout: io.Discard, Stderr: io.Discard, Config: []byte("{}"), PluginRoot: t.TempDir(), HTTPTransport: transport,
		Env: func(k string) string { return map[string]string{"CTYUN_AK": "test-ak", "CTYUN_SK": "test-sk"}[k] },
	})
	if err != nil || calls != 1 {
		t.Fatalf("requests = %d, error = %v", calls, err)
	}
}

// TestAPIGatewayProjectScopeOverridesUpstreamDefault checks that customer project
// queries cannot silently take the upstream joint-operation default branch.
func TestAPIGatewayProjectScopeOverridesUpstreamDefault(t *testing.T) {
	calls := 0
	transport := nativeWireTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/v3/ondemand/queryProjectIds" || r.Header.Get("isHw") != "false" {
			t.Fatalf("incorrect self-operated scope: %s %v", r.URL, r.Header)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":[]}`))}, nil
	})
	cfg := cli.Config{Args: []string{"api-gateway", "project", "list"}, Stdout: io.Discard, Stderr: io.Discard, PluginRoot: t.TempDir(), HTTPTransport: transport, Env: func(k string) string { return map[string]string{"CTYUN_AK": "test-ak", "CTYUN_SK": "test-sk"}[k] }}
	if err := cli.Run(cfg); err != nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	cfg.Args = append(cfg.Args, "--is-hw", "true")
	if err := cli.Run(cfg); err == nil || calls != 1 {
		t.Fatalf("joint-operation scope accepted: calls=%d err=%v", calls, err)
	}
}

// TestAPIGatewayGETRestorationSafety keeps restoration behind confirmation even
// though the published APIs use GET rather than a mutation-specific HTTP verb.
func TestAPIGatewayGETRestorationSafety(t *testing.T) {
	b, err := plugin.LoadBundle(repoPath(t, "plugins/api-gateway"), version.Version)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, c := range b.Commands.Commands {
		if c.ID != "api-gateway.snapshot.restore" && c.ID != "api-gateway.disk.backup.restore" {
			continue
		}
		count++
		op := b.APIs.Operations[c.Operation]
		if op.Method != "GET" || op.Retryable || c.Dangerous.Confirm != "yes" {
			t.Errorf("unsafe restoration contract: %s", c.ID)
		}
	}
	if count != 2 {
		t.Fatalf("restoration commands=%d", count)
	}
}
