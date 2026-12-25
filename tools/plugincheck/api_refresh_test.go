/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/cli"
)

// TestRefreshedAPIRequestLocations protects the wire contract where the portal
// now documents JSON bodies for POSTs and query parameters for GETs.
func TestRefreshedAPIRequestLocations(t *testing.T) {
	for _, tc := range []struct{ product, operation, location, field, binding string }{
		{"cm", "cm.event.list", "body", "resGroupID", "$param.res_group_id"},
		{"dps", "v4.dps.instance.delete-with-resources", "body", "deleteSecondaryNet", "$param.delete_secondary_net"},
		{"kms", "kms.certificate.import", "body", "encCertificate", "$param.enc_certificate"},
		{"kms", "kms.certificate.import", "body", "certEncPrivateKey", "$param.cert_enc_private_key"},
		{"kms", "kms.certificate.import", "body", "rootCertificateId", "$param.root_certificate_id"},
		{"kms", "kms.certificate.pkcs12.import", "body", "rootCertificateId", "$param.root_certificate_id"},
		{"kms", "kms.usb-key.certificate.import", "body", "rootCertificateId", "$param.root_certificate_id"},
		{"waf", "waf.domain.list", "query", "epIdList", "$param.ep_id_list"},
		{"edge-security-acceleration", "edge-security-acceleration.legacy.domain.config.update", "body", "cert_name_gm", "$param.cert_name_gm"},
		{"edge-security-acceleration", "edge-security-acceleration.legacy.domain.config.update", "body", "quic", "$param.quic"},
		{"ims", "v4.ims.image.deactivate", "body", "imageID", "$arg.image_id"},
		{"ims", "v4.ims.image.reactivate", "body", "imageID", "$arg.image_id"},
		{"ims", "v4.ims.import-task.delete", "body", "taskID", "$arg.task_id"},
		{"ecs", "v4.ecs.dedicated-host.ecs-flavor", "query", "dedicatedHostID", "$arg.dedicated_host_id"},
		{"ecs", "v4.ecs.dedicated-host.flavor-list", "query", "regionID", "$profile.region"},
		{"ecs", "v4.ecs.dedicated-host.list", "body", "regionID", "$profile.region"},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			ctx := loadStorageReviewContext(t, tc.product)
			op := ctx.bundle.APIs.Operations[tc.operation]
			want, other := op.Body, op.Query
			if tc.location == "query" {
				want, other = op.Query, op.Body
			}
			if want[tc.field] != tc.binding || other[tc.field] != "" {
				t.Fatalf("%s %s mapping: body=%v query=%v", tc.location, tc.field, op.Body, op.Query)
			}
		})
	}
}

// TestECPCRenewPriceRequiresBillingCycle prevents a renewal-price request from
// reaching execution with the removed bandwidth input and no billing cycle.
func TestECPCRenewPriceRequiresBillingCycle(t *testing.T) {
	ctx := loadStorageReviewContext(t, "ecpc")
	const op = "v4.ecpc.floating-ip.describe-floating-ip-renew-price"
	for _, target := range []string{"cycleType", "cycleCnt"} {
		if !ctx.commandParameter(op, target).Required {
			t.Errorf("%s must be required", target)
		}
	}
	if _, ok := ctx.bundle.APIs.Operations[op].Body["band"]; ok {
		t.Error("renewal pricing still sends bandwidth")
	}
}

// TestCloudAssistantDocumentationStatusKeepsCommandAvailable distinguishes
// unavailable public documentation from the available command API.
func TestCloudAssistantDocumentationStatusKeepsCommandAvailable(t *testing.T) {
	ctx := loadStorageReviewContext(t, "cloud-assistant")
	op := ctx.bundle.APIs.Operations["v4.cloud-assistant.command.run"]
	if op.Deprecation != nil {
		t.Fatal("available API marked deprecated")
	}
	for _, tc := range []struct{ language, notice string }{{"en-US", "API is available, but its public documentation is currently unavailable"}, {"en-GB", "API is available, but its public documentation is currently unavailable"}, {"zh-CN", "API 可用，但公开文档目前不可用"}} {
		var stdout bytes.Buffer
		if err := cli.Run(cli.Config{Args: []string{"--lang", tc.language, "help", "cloud-assistant", "command", "run"}, Stdout: &stdout, PluginRoot: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout.String(), tc.notice) {
			t.Fatalf("%s help does not distinguish API and documentation availability:\n%s", tc.language, stdout.String())
		}
	}
}

// TestScopedShutdownNoticesKeepFieldsUsable verifies that an offline flavor
// state and a retiring modification action preserve normal field and option use.
func TestScopedShutdownNoticesKeepFieldsUsable(t *testing.T) {
	var warnings bytes.Buffer
	err := cli.Run(cli.Config{
		Args:       []string{"api-gateway", "flavor", "list", "--region", "test-region", "--cols", "status,az", "--offline"},
		PluginRoot: t.TempDir(),
		Stdout:     io.Discard,
		Stderr:     &warnings,
	})
	if err != nil || warnings.Len() != 0 {
		t.Fatalf("flavor fields: %v, %s", err, warnings.String())
	}
	for _, name := range []string{"cdn", "whole-site-acceleration"} {
		context := loadStorageReviewContext(t, name)
		operation := name + ".domain.create"
		if context.commandParameter(operation, "action").Deprecation.Active() {
			t.Errorf("%s marks all actions deprecated", operation)
		}
		for _, locale := range []string{"en-GB", "en-US", "zh-CN"} {
			help := context.bundle.I18N[locale]["parameter."+operation+".action.description"]
			if !strings.Contains(help, "2") || !strings.Contains(help, name+" domain update") {
				t.Errorf("%s %s lost the value-specific replacement: %q", operation, locale, help)
			}
		}
	}
}

// TestServerSecurityLastScanVulnerabilityTypes checks the localized heading
// for the scan categories returned in osType by the last-scan detail API.
func TestServerSecurityLastScanVulnerabilityTypes(t *testing.T) {
	for _, tc := range []struct{ locale, label string }{
		{"en-US", "Vulnerability Types"}, {"en-GB", "Vulnerability Types"}, {"zh-CN", "漏洞类型"},
	} {
		var stdout bytes.Buffer
		err := cli.Run(cli.Config{
			Args:       []string{"--lang", tc.locale, "server-security", "vulnerability", "last-scan", "show", "--offline", "--cols", tc.label},
			PluginRoot: t.TempDir(),
			Stdout:     &stdout,
		})
		if err != nil || !strings.Contains(stdout.String(), tc.label) || !strings.Contains(stdout.String(), "LINUX,WINDOWS") {
			t.Errorf("%s rendered %q, %v", tc.locale, stdout.String(), err)
		}
	}
}

// refreshTransport captures signed API requests without making network calls.
type refreshTransport struct{ body map[string]any }

// RoundTrip records the request body and returns a successful API envelope.
func (transport *refreshTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := json.NewDecoder(request.Body).Decode(&transport.body); err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"statusCode":800,"returnObj":{}}`))}, nil
}

// TestECSLegacyBillingConversionIsNotOverridden verifies that optional new
// inputs do not change the wire meaning of an existing cancellation request.
func TestECSLegacyBillingConversionIsNotOverridden(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		transport := &refreshTransport{}
		args := []string{"ecs", "instance", "convert-to-ondemand", "--region", "test-region", "--instance-idlist", "test-instance", "--auto-to-need", "false", "--yes", "--output", "json"}
		if explicit {
			args = append(args, "--conversion-type", "2")
		}
		err := cli.Run(cli.Config{Args: args, Stdout: io.Discard, Stderr: io.Discard, PluginRoot: t.TempDir(), HTTPTransport: transport, Env: func(key string) string {
			switch key {
			case "CTYUN_AK":
				return "test-ak"
			case "CTYUN_SK":
				return "test-sk"
			}
			return ""
		}})
		if err != nil {
			t.Fatal(err)
		}
		if transport.body["autoToNeed"] != false {
			t.Fatalf("legacy cancellation lost: %v", transport.body)
		}
		value, exists := transport.body["conversionType"]
		if explicit {
			if value != float64(2) {
				t.Fatalf("explicit conversion lost: %v", transport.body)
			}
		} else if exists {
			t.Fatalf("legacy cancellation overridden by injected conversionType: %v", transport.body)
		}
	}
}

// TestRefreshedPluginCompletion exposes new groups, typed choices, and waiters
// through the same metadata used by command execution.
func TestRefreshedPluginCompletion(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ecs", "instance", "convert-to-ondemand", "--conversion-type", ""}, "2"},
		{[]string{"ecpc", "settings", "two-factor-auth", "update", "--two-factor-auth-type", ""}, "VirtualMfa"},
		{[]string{"evs", "volume", "label", "update", "--action", ""}, "UNBIND"},
		{[]string{"evs", "volume", "list", "--disk-type", "X-"}, "X-Entry"},
		{[]string{"region", "demand", "check", "--ebs-type", "XSSD"}, "XSSD-2"},
		{[]string{"dps", "instance", "rebuild", "--username", ""}, "ecs-user"},
		{[]string{"cm", "alarm-rule", "status", "update", "--status", ""}, "0"},
		{[]string{"emr", "cluster", "resize", "--contract", ""}, "false"},
		{[]string{"waf", "domain", "list", "--ep"}, "--ep-id-list"},
		{[]string{"acs", "instance", ""}, "reset-password"},
		{[]string{"acs", "instance", "show", "test-instance", "--wait", ""}, "acs.instance.running"},
	} {
		var stdout bytes.Buffer
		if err := cli.Run(cli.Config{Args: append([]string{"__complete"}, tc.args...), Stdout: &stdout, PluginRoot: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains("\n"+stdout.String(), "\n"+tc.want+"\n") {
			t.Errorf("completion for %v omitted %q: %s", tc.args, tc.want, stdout.String())
		}
	}
}

// TestHPKVRelease pins the public endpoint and all published HPKV operations.
func TestHPKVRelease(t *testing.T) {
	assertOpenAPIPluginMatchesCatalog(t, openAPIPluginExpectation{
		name: "hpkv", version: "0.1.0-beta.1", quality: "reviewed", displayNameEN: "High Performance KV Cache",
		productID: 255, revision: "386", endpoint: "https://hpkv-global.ctapi.ctyun.cn",
		scope: []string{"/v4/hpkv/"}, apiIDs: []string{"24126", "24127", "24466", "24467"},
	})
}

// TestDecemberMutationSafety keeps chargeable or destructive actions out of
// automatic retries and requires confirmation before a live submission.
func TestDecemberMutationSafety(t *testing.T) {
	for _, id := range []string{"hpkv.instance.create", "hpkv.instance.unsubscribe", "research-assistant.space.create", "research-assistant.space.delete", "server-security.antivirus.scan.start"} {
		ctx := loadStorageReviewContext(t, strings.Split(id, ".")[0])
		if ctx.commands[id].Dangerous.Confirm == "" || ctx.bundle.APIs.Operations[id].Retryable {
			t.Errorf("%s must require confirmation and must not retry", id)
		}
	}
}

// TestDecemberRequestBindings checks corrections to existing wire fields that
// are easy to miss when a fixture only exercises the response.
func TestDecemberRequestBindings(t *testing.T) {
	evs := loadStorageReviewContext(t, "evs")
	body := evs.bundle.APIs.Operations["v4.evs.snapshot-policy.set-status"].Body
	if body["snapshotPolicyID"] != "$param.snapshot_policy_ids" || body["snapshotPolicyIDs"] != "" {
		t.Fatalf("snapshot policy binding = %v", body)
	}
	cm := loadStorageReviewContext(t, "cm")
	probe := cm.bundle.APIs.Operations["cm.site.probe.show"]
	if probe.Query["taskID"] != "$param.task_id" || len(probe.Body) != 0 || len(probe.Query) != 1 {
		t.Fatalf("probe query = %v, body = %v", probe.Query, probe.Body)
	}
	metrics := loadStorageReviewContext(t, "agent-engine").bundle.APIs.Operations["agent-engine.sandbox.metric.list"]
	if metrics.Headers["regionId"] != "$profile.region" || metrics.Query["sandboxId"] != "$param.sandbox_id" || len(metrics.Query) != 4 {
		t.Fatalf("metric headers = %v, query = %v", metrics.Headers, metrics.Query)
	}
}

// TestUpdatedRequiredInputs checks local validation even when confirmation is skipped.
func TestUpdatedRequiredInputs(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		missing string
	}{
		{[]string{"emr", "cluster", "resize", "--cluster-id", "c", "--node-group-name", "core", "--count", "1"}, "--contract"},
		{[]string{"emr", "cluster", "unsubscribe", "--cluster-id", "c"}, "--contract"},
		{[]string{"cae", "application", "scaling", "set", "--app-id", "a"}, "--replicas"},
		{[]string{"cm", "alarm-rule", "status", "update", "--region", "r", "--alarm-rule-id-list", `["r"]`}, "--status"},
		{[]string{"edge-security-acceleration", "legacy", "domain", "config", "update", "--domain", "example.org", "--product-code", "020", "--origin", `[{}]`, "--https-status", "on"}, "--cert-name-gm"},
	} {
		var stderr bytes.Buffer
		args := append([]string{"--yes", "--lang", "en-GB"}, tc.args...)
		err := cli.Run(cli.Config{Args: append(args, "--offline"), PluginRoot: t.TempDir(), Stdout: io.Discard, Stderr: &stderr})
		if err == nil || !strings.Contains(err.Error()+stderr.String(), tc.missing) {
			t.Errorf("%v: expected %s, got %v %s", tc.args, tc.missing, err, stderr.String())
		}
	}
}

// TestEMRContractOnWire protects the independent consent input and its different
// representations on the two order endpoints.
func TestEMRContractOnWire(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		method string
	}{
		{[]string{"resize", "--node-group-name", "core", "--count", "1", "--contract", "false"}, "POST"},
		{[]string{"unsubscribe", "--contract", "true"}, "GET"},
	} {
		calls := 0
		transport := nativeWireTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != tc.method {
				t.Errorf("unexpected method %s", r.Method)
			}
			if tc.method == "POST" {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["contract"] != false || r.URL.Query().Has("contract") {
					t.Errorf("resize contract = %v, error %v", body, err)
				}
			} else if r.URL.Query().Get("contract") != "true" || r.URL.Query().Get("clusterId") != "cluster" {
				t.Errorf("refund query = %s", r.URL.RawQuery)
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"statusCode":200,"returnObj":[]}`))}, nil
		})
		args := append([]string{"--yes", "--output", "json", "emr", "cluster"}, tc.args...)
		err := cli.Run(cli.Config{Args: append(args, "--cluster-id", "cluster"), PluginRoot: t.TempDir(), HTTPTransport: transport, Env: func(k string) string {
			if k == "CTYUN_AK" || k == "CTYUN_SK" {
				return "test"
			}
			return ""
		}, Stdout: io.Discard, Stderr: io.Discard})
		if err != nil || calls != 1 {
			t.Errorf("%s: calls %d, error %v", tc.method, calls, err)
		}
	}
}

// TestUpdatedResponseColumns verifies selectors against captured service responses.
func TestUpdatedResponseColumns(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		value string
	}{
		{[]string{"order", "resource-uuid", "list", "ce57956bf6354827bc91ec7ade20cb11", "--cols", "resource_uuids"}, "b921e77ed2b34525a7590e1f02884856"},
		{[]string{"dps", "instance", "list", "--region", "73f321ea-62ff-11ec-a8bc-005056898fe0", "--cols", "deletion_protection"}, "false"},
		{[]string{"cm", "dashboard", "view", "data", "show", "--region", "region", "--view-id", "5ac245b3-dd9b-75c3-cee5-d1b674bb0d69", "--cols", "view_name"}, "我的视图"},
	} {
		var stdout bytes.Buffer
		args := append([]string{"--lang", "en-GB", "--table", "plain"}, tc.args...)
		err := cli.Run(cli.Config{Args: append(args, "--offline"), PluginRoot: t.TempDir(), Stdout: &stdout, Stderr: io.Discard})
		if err != nil || !strings.Contains(stdout.String(), tc.value) {
			t.Errorf("%v: got %q, %v", tc.args, stdout.String(), err)
		}
	}
}
