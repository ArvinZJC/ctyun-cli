/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/apicontract"
	"github.com/ArvinZJC/ctyun-cli/internal/config"
	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// TestProductCredentialDiagnostics checks the wire payload, command result and diagnostics separately.
func TestProductCredentialDiagnostics(t *testing.T) {
	const request = `{"sourcePassword":"sensitive-input","generatePassword":false,"secretData":{"one":"sensitive-}value","two":"sensitive-second"},"userName":"visible-user"}`
	for _, test := range []struct {
		status int
		body   string
		key    string
	}{
		{200, `{"statusCode":800,"returnObj":{"ak":"sensitive-access","sk":"sensitive-secret","name":"visible-result"}}`, ""},
		{200, `{"statusCode":800,"returnObj":{"\u0061k":"sensitive-access","\u0073\u006b":"sensitive-secret","name":"visible-result"}}`, ""},
		{400, `{"\u0073ecretData":{"entry":"sensitive-map"},"name":"visible-result"}`, "error.api_http"},
		{400, `<Error><s:SecretAccessKey><![CDATA[sensitive-key]]></s:SecretAccessKey><Code>visible-result</Code></Error>`, "error.api_http"},
		{403, `<Error><Code>visible-result</Code><Password>first<!--split-->sensitive-part</Password></Error>`, "error.api_http"},
		{403, `<Error><Code>visible-result</Code><Password><![CDATA[sensitive-part`, "error.api_http"},
		{200, `{"statusCode":900,"error":{"accountPassword":"sensitive-echo","name":"visible-result"}}`, "error.api_status"},
		{400, `{"name":"visible-result","privateKey":"sensitive-echo\nline"}`, "error.api_http"},
		{400, `{"sourceSaslPwd":"sensitive-echo","component_pwd":"sensitive-input","name":"visible-result"}`, "error.api_http"},
		{400, `{"name":"visible-result","key":"-----BEGIN RSA PRIVATE KEY-----\nsensitive-pem\n-----END RSA PRIVATE KEY-----"}`, "error.api_http"},
		{400, `{"name":"visible-result","plaintext":"sensitive-content","taskToken":"sensitive-task"}`, "error.api_http"},
		{403, `{"name":"visible-result","password":"sensitive-` + strings.Repeat("x", 64<<10) + `"}`, "error.api_http"},
	} {
		var debug bytes.Buffer
		payload, err := DoJSON(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			data, readErr := io.ReadAll(req.Body)
			if closeErr := req.Body.Close(); readErr != nil || closeErr != nil || string(data) != request {
				t.Fatalf("unexpected request %q, read %v, close %v", data, readErr, closeErr)
			}
			return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body))}, nil
		}), RequestSpec{BaseURL: "https://example.test", Body: []byte(request), Debug: &debug})
		if test.key == "" {
			if err != nil || payload["returnObj"].(map[string]any)["sk"] != "sensitive-secret" {
				t.Fatalf("command result changed: %v, %v", payload, err)
			}
		} else {
			failure, ok := errors.AsType[diagnostic.Error](err)
			if !ok || failure.Key != test.key {
				t.Fatalf("got %v, want %s", err, test.key)
			}
			detail := failure.Args[1].(string)
			if strings.Contains(detail, "sensitive-") || !strings.Contains(detail, "visible-result") {
				t.Errorf("incorrect error details for HTTP %d: %.180s", test.status, detail)
			}
		}
		log := debug.String()
		if strings.Contains(log, "sensitive-") || !strings.Contains(log, "visible-user") || !strings.Contains(log, "visible-result") || !strings.Contains(log, `"generatePassword":false`) {
			t.Errorf("incorrect diagnostics for HTTP %d: %.480s", test.status, log)
		}
	}
}

// TestHTTPFailureDetails checks errors that can quote malformed status lines,
// headers or trailers. The original failure must remain available to errors.Is.
func TestHTTPFailureDetails(t *testing.T) {
	for _, tc := range []struct {
		stage  string
		status int
	}{
		{"transport", 0}, {"read", 400}, {"close", 400}, {"read", 200}, {"close", 200},
	} {
		t.Run(tc.stage+http.StatusText(tc.status), func(t *testing.T) {
			var cause error
			var requestID string
			var attempts int
			var debug bytes.Buffer
			body := &failingBody{reader: strings.NewReader("{}")}
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				attempts++
				requestID = req.Header.Get("ctyun-eop-request-id")
				cause = errors.New("malformed header " + requestID + " sensitive-key")
				switch tc.stage {
				case "transport":
					return nil, cause
				case "read":
					body.readErr = cause
				case "close":
					body.closeErr = cause
				}
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			_, err := DoJSON(transport, RequestSpec{
				BaseURL: "https://example.test", Debug: &debug, Retries: 1,
				Credentials: config.Credentials{AccessKey: "sensitive-key", SecretKey: "sample-secret"},
			})
			if requestID == "" || !errors.Is(err, cause) || !strings.Contains(err.Error(), "malformed header") {
				t.Fatalf("lost request or failure details: %v", err)
			}
			if tc.stage == "transport" {
				if attempts != 2 {
					t.Fatalf("got %d attempts", attempts)
				}
			} else if attempts != 1 || body.closes != 1 {
				t.Fatalf("got %d attempts and %d closes", attempts, body.closes)
			}
			for _, text := range []string{err.Error(), debug.String()} {
				if strings.Contains(text, requestID) || strings.Contains(text, "sensitive-key") {
					t.Error("HTTP failure exposed a request ID or a credential")
				}
			}
		})
	}
}

// TestBinaryFailureDetails checks both trailer parsing and final body closure
// after download bytes may already have reached the destination.
func TestBinaryFailureDetails(t *testing.T) {
	spec := RequestSpec{Response: &apicontract.Response{Variants: []apicontract.Variant{{Status: 200, Format: "binary"}}}}
	cause := errors.New("malformed trailer sensitive-request")
	for _, body := range []*failingBody{{readErr: cause}, {reader: strings.NewReader("body"), closeErr: cause}} {
		response := &HTTPResponse{Status: 200, requestID: "sensitive-request", Body: body}
		_, err := CopyHTTPResponse(io.Discard, response, spec)
		if body.closes != 1 || !errors.Is(err, cause) || strings.Contains(err.Error(), "sensitive-request") {
			t.Errorf("unexpected download failure %v with %d closes", err, body.closes)
		}
	}
}

// TestResponseDiagnosticFields checks the values displayed separately from
// the response body. A masked body alone must not leave a second copy visible.
func TestResponseDiagnosticFields(t *testing.T) {
	codePolicy := &apicontract.Response{
		Variants: []apicontract.Variant{{Status: 200, Format: "json"}},
		Success:  []apicontract.Check{{Path: "result.code", Values: []string{"OK"}}},
	}
	jsonPolicy := &apicontract.Response{
		Variants: []apicontract.Variant{{Status: 200, Format: "json", MediaType: "application/json"}},
	}
	for _, tc := range []struct {
		name, body, mediaType string
		policy                *apicontract.Response
	}{
		{"object status", `{"statusCode":{"password":"sensitive-password"},"message":"visible"}`, "", nil},
		{"array status", `{"statusCode":[{"token":"sensitive-token"}],"message":"visible"}`, "", nil},
		{"access key in status", `{"statusCode":"sensitive-credential","message":"visible"}`, "", nil},
		{"request ID in nested code", `{"result":{"code":"sensitive-request"}}`, "", codePolicy},
		{"credential in media type", "", "text/plain; token=sensitive-parameter", jsonPolicy},
		{"quoted parameter", "", `text/plain; token="value sensitive-parameter"`, jsonPolicy},
		{"malformed parameter", "", `text/plain; token = "sensitive-parameter`, jsonPolicy},
		{"request ID in media type", "", "text/sensitive-request", jsonPolicy},
		{"binary media type", "", "text/sensitive-request", &apicontract.Response{
			Variants: []apicontract.Variant{{Status: 200, Format: "binary", MediaType: "application/octet-stream"}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &failingBody{reader: strings.NewReader(tc.body)}
			response := &HTTPResponse{Status: 200, Body: body, requestID: "sensitive-request", Headers: make(http.Header)}
			response.Headers.Set("Content-Type", tc.mediaType)
			spec := RequestSpec{Response: tc.policy, Credentials: config.Credentials{AccessKey: "sensitive-credential"}}
			var err error
			if tc.policy != nil && tc.policy.Variants[0].Format == "binary" {
				_, err = CopyHTTPResponse(io.Discard, response, spec)
			} else {
				_, err = DecodeHTTPResponse(response, spec)
			}
			failure, ok := errors.AsType[diagnostic.Error](err)
			if !ok || body.closes != 1 {
				t.Fatalf("expected a diagnostic and one close, got %v and %d", err, body.closes)
			}
			key := "error.api_status"
			if tc.mediaType != "" {
				key = "error.response_media_type"
			}
			if failure.Key != key || len(failure.Args) != 2 {
				t.Fatalf("expected %s with two arguments, got %v", key, failure)
			}
			for index, arg := range failure.Args {
				if strings.Contains(arg.(string), "sensitive-") {
					t.Errorf("diagnostic argument %d exposed a sensitive value", index)
				}
			}
			if tc.policy == nil && !strings.Contains(failure.Args[1].(string), "visible") {
				t.Error("the ordinary response message was lost")
			}
			if tc.mediaType != "" && !strings.HasPrefix(failure.Args[0].(string), "text/") {
				t.Error("the reported media type was lost")
			}
		})
	}
}

// TestEncodedCredentialBoundaries keeps neighbouring fields readable and
// omits the remainder when the end of a credential cannot be identified.
func TestEncodedCredentialBoundaries(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`<Page><NextToken>visible</NextToken><SecretName>public</SecretName></Page>`, `<Page><NextToken>visible</NextToken><SecretName>public</SecretName></Page>`},
		{`{"pass\u0077ord":"hidden","\u0073ecretName":"visible"}`, `{"pass\u0077ord":"[REDACTED]","\u0073ecretName":"visible"}`},
		{`{"bad\q":"visible","password":"hidden"}`, `{"bad\q":"visible","password":"[REDACTED]"}`},
		{`{"key":"visible","plaintext":false,"nested":{"plain\u0074ext": "hidden"}}`, `{"key":"visible","plaintext":false,"nested":{"plain\u0074ext": "[REDACTED]"}}`},
		{`{"key":"-----BEGIN PRIVATE KEY-----\nhidden\n-----END PRIVATE KEY-----","name":"visible"}`, `{"key":"[REDACTED]","name":"visible"}`},
		{"before -----BEGIN EC PRIVATE KEY-----\nhidden", "before [REDACTED]"},
		{"-----BEGIN PUBLIC KEY-----\nvisible\n-----END PUBLIC KEY-----", "-----BEGIN PUBLIC KEY-----\nvisible\n-----END PUBLIC KEY-----"},
		{`<r><SecretAccessKey label="a>b">a<![CDATA[b<c]]>d</SecretAccessKey><Name>ok</Name></r>`, `<r><SecretAccessKey label="a>b">[REDACTED]</SecretAccessKey><Name>ok</Name></r>`},
		{`<r><Password /><SecretData><item>hidden</item></SecretData><Name>ok</Name></r>`, `<r><Password /><SecretData>[REDACTED]</SecretData><Name>ok</Name></r>`},
		{`<r><Password>first<!-- split -->second</Password><Password>third</Password></r>`, `<r><Password>[REDACTED]</Password><Password>[REDACTED]</Password></r>`},
		{`<r><Password incomplete="hidden`, `<r>[REDACTED]`},
		{`<r><Password><![CDATA[hidden`, `<r><Password>[REDACTED]`},
	} {
		if got := redactCredentialFields(tc.raw); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// TestProductCredentialFieldNames distinguishes credentials from controls and pagination tokens.
func TestProductCredentialFieldNames(t *testing.T) {
	for field := range strings.FieldsSeq(`sourcePassword accountPassword oldAccountPassword rootPassword targetPassword
		sourceEndpointPassword destinationEndpointPassword dbPassword crUserPassword userPassword loginPassword nPassword
		node_root_password authPassword passwordConfirm ecsPasswd nodePasswd pwd passPhrase privateKey encPrivateKey
		component_pwd sourceSaslPwd taskToken certKey certKeyFile serverEncKeyFile serverSignKeyFile
		ngxSslKey GMSSLEncKey GMSSLSigKey encryptedKey encryptedKeyMaterial plaintext
		certEncPrivateKey encryptedPrivateKeyMaterial imageSecret secret appSecret srcInstanceAccessSecret srcInstanceAccessKey
		ossAccessKey XOSAccessKey XOSSecretKey sourceAccessKey destinationAccessKey sourceSecretKey destinationSecretKey
		ak sk importToken token DMS-INST-TOKEN X-HMAC-SIGNATURE`) {
		input := `{"` + field + `":"hidden"}`
		if got := redactCredentialFields(input); got != `{"`+field+`":"[REDACTED]"}` {
			t.Errorf("unmasked %s", field)
		}
	}
	for field := range strings.FieldsSeq(`clientToken nextToken continuation-token loginResetPassword AllowUsersToChangePassword
		secretName secretID tokenType useDefaultPrivateKey exportablePrivateKey signatureVersion`) {
		input := field + "=visible"
		if got := redactCredentialFields(input); got != input {
			t.Errorf("unexpected redaction: %s", got)
		}
	}
}

// TestRedactionWithOverlappingNames preserves field recognition when a signing
// input also occurs in a returned credential's name.
func TestRedactionWithOverlappingNames(t *testing.T) {
	const body = `{"ak":"other-access","sk":"other-secret","note":"visible","x":{"password": "p\"ass","id":42}}`
	got := RedactHTTPDetails(body, config.Credentials{AccessKey: "ak", SecretKey: "sk"}, "")
	for _, value := range []string{"other-access", "other-secret", `p\"ass`} {
		if strings.Contains(got, value) {
			t.Errorf("credential in %s", got)
		}
	}
	if !strings.Contains(got, `"note":"visible"`) || !strings.Contains(got, `"password": "[REDACTED]","id":42`) {
		t.Errorf("surrounding details changed: %s", got)
	}
}

// TestRedactionCoversStorageRepresentations prevents credential leakage across body formats.
func TestRedactionCoversStorageRepresentations(t *testing.T) {
	for _, input := range []string{
		`Signature=hidden&Signature=another`,
		`{"x-amz-security-token":"hidden","policy":"another"}`,
		`<x-amz-security-token>hidden</x-amz-security-token><x-amz-signature>another</x-amz-signature>`,
		`<Base32StringSeed>hidden</Base32StringSeed><QRCodePNG>another</QRCodePNG>`,
		`{"SecretAccessKey":"hidden","AccessKeyId":"another","plain":"visible"}`,
		`<r><x:SecretAccessKey>hidden</x:SecretAccessKey><Signature>another</Signature></r>`,
		`https://user:hidden@example.com/a?AWSAccessKeyId=another&key=visible`,
		`secret_key=hidden&session_token=another`,
		`Eop-Authorization=hidden&storage-access-key=another`,
		`--storage-secret-key=hidden --storage-security-token=another`,
		`https://example.test/?token=hidden&sourcePassword=another`,
		`--token=hidden --flag=Signature=another`,
	} {
		got := RedactHTTPDetails(input, config.Credentials{}, "")
		if strings.Contains(got, "hidden") || strings.Contains(got, "another") {
			t.Fatalf("leaked %s", got)
		}
	}
}

// TestMultipartCredentialsAreRedactedFromFreeTextErrors retains known values across request dispatch.
func TestMultipartCredentialsAreRedactedFromFreeTextErrors(t *testing.T) {
	body, err := PrepareBody(BodyInput{Encoding: "multipart", Parts: []BodyPart{{Name: "x-amz-security-token", Value: "storage-temporary-token"}, {Name: "key", Value: "visible-object"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	var debug bytes.Buffer
	spec := RequestSpec{Method: "POST", BaseURL: "https://example.test", Path: "/upload", PreparedBody: body, Debug: &debug, Credentials: config.Credentials{AccessKey: "gateway-ak", SecretKey: "gateway-sk"}}
	_, err = Do(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if closeErr := request.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(`{"message":"storage-temporary-token","x-amz-security-token":"storage-temporary-token","key":"visible-object"}`))}, nil
	}), spec)
	if err == nil || strings.Contains(err.Error(), "storage-temporary-token") || strings.Contains(debug.String(), "storage-temporary-token") || !strings.Contains(debug.String(), "visible-object") {
		t.Fatal(err, debug.String())
	}
}
