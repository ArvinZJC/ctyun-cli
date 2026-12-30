/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package distribution

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// diagnosticError exposes the message key and arguments before localisation.
type diagnosticError interface {
	MessageKey() string
	MessageArgs() []any
}

// requireDiagnosticKey checks the diagnostic even when a fetch wraps the error.
func requireDiagnosticKey(t *testing.T, err error, key string) {
	t.Helper()
	var diagnosticErr diagnosticError
	if !errors.As(err, &diagnosticErr) {
		t.Fatalf("error %T is not a diagnostic error: %v", err, err)
	}
	if diagnosticErr.MessageKey() != key {
		t.Fatalf("diagnostic key = %q, want %q", diagnosticErr.MessageKey(), key)
	}
}

// TestFetchErrorsUseDiagnosticKeys checks missing verification inputs before a download.
func TestFetchErrorsUseDiagnosticKeys(t *testing.T) {
	if err := VerifyIndexSignature([]byte("index"), []byte("sig"), "", "registry"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error without public key")
	} else {
		requireDiagnosticKey(t, err, "error.index_public_key_required")
	}

	if _, _, err := PrepareArtifact("https://example.test/plugins", Artifact{Name: "ecs"}, nil); err == nil {
		t.Fatal("PrepareArtifact returned nil error without sha256")
	} else {
		requireDiagnosticKey(t, err, "error.artifact_requires_sha256")
	}

	err := diagnostic.New("test.key")
	requireDiagnosticKey(t, err, "test.key")
}

// TestReadSignedIndexUsesDiagnosticKeys distinguishes a failed fetch from an invalid signature.
func TestReadSignedIndexUsesDiagnosticKeys(t *testing.T) {
	_, err := ReadSignedIndex("https://registry.example.test", "index.json", "index.sig", "bad-key", "registry", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network")
	}))
	if err == nil {
		t.Fatal("ReadSignedIndex returned nil error for fetch failure")
	}
	requireDiagnosticKey(t, err, "error.read_index")
}

// TestSignedIndexFetchAndFallback checks source selection and distinguishes
// download failures from missing keys and invalid signatures.
func TestSignedIndexFetchAndFallback(t *testing.T) {
	index := []byte(`{"ok":true}`)
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, index))
	source := Source{
		Name:      "github",
		URL:       "https://github.example.test/releases",
		Kind:      SourceReady,
		Fallbacks: []Source{{Name: "gitee", URL: "https://gitee.example.test/releases", Kind: SourceReady}},
	}
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "github.example.test" {
			return stringResponse(http.StatusNotFound, "missing"), nil
		}
		switch filepath.Base(req.URL.Path) {
		case "index.json":
			return bytesResponse(http.StatusOK, index), nil
		case "index.sig":
			return stringResponse(http.StatusOK, signature), nil
		default:
			return stringResponse(http.StatusNotFound, "missing"), nil
		}
	})
	selected, got, err := ReadSignedIndexWithFallbacks(source, "index.json", "index.sig", base64.StdEncoding.EncodeToString(publicKey), "test", transport)
	if err != nil {
		t.Fatal(err)
	}
	if selected.Name != "gitee" || string(got) != string(index) {
		t.Fatalf("selected = %#v, index = %q", selected, string(got))
	}

	got, err = ReadSignedIndex(selected.URL, "index.json", "index.sig", base64.StdEncoding.EncodeToString(publicKey), "test", transport)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(index) {
		t.Fatalf("direct index = %q", string(got))
	}

	_, err = ReadSignedIndex(selected.URL, "index.json", "index.sig", "", "test", transport)
	requireDiagnosticKey(t, err, "error.index_signature")
	requireDiagnosticKey(t, errors.Unwrap(err), "error.index_public_key_required")
	if err := VerifyIndexSignature(index, []byte(signature), "bad-key", "test"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error for malformed key")
	}
	if err := VerifyIndexSignature(index, []byte(signature), base64.StdEncoding.EncodeToString([]byte("short")), "test"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error for short key")
	}
	if err := VerifyIndexSignature(index, []byte("bad-signature"), base64.StdEncoding.EncodeToString(publicKey), "test"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error for malformed signature")
	}
	if err := VerifyIndexSignature(index, []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))), base64.StdEncoding.EncodeToString(publicKey), "test"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error for wrong signature")
	}
	if err := VerifyIndexSignature(index, []byte(signature), "", "test"); err == nil {
		t.Fatal("VerifyIndexSignature returned nil error without public key")
	}
	if _, err := ReadSignedIndex(source.Fallbacks[0].URL, "index.json", "index.sig", base64.StdEncoding.EncodeToString(publicKey), "test", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if filepath.Base(req.URL.Path) == "index.sig" {
			return nil, errors.New("signature network")
		}
		return bytesResponse(http.StatusOK, index), nil
	})); err == nil {
		t.Fatal("ReadSignedIndex returned nil error for signature fetch failure")
	}
	if _, err := ReadSignedIndex(source.Fallbacks[0].URL, "index.json", "index.sig", base64.StdEncoding.EncodeToString(publicKey), "test", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if filepath.Base(req.URL.Path) == "index.sig" {
			return stringResponse(http.StatusOK, "bad-signature"), nil
		}
		return bytesResponse(http.StatusOK, index), nil
	})); err == nil {
		t.Fatal("ReadSignedIndex returned nil error for signature verification failure")
	}
	if _, _, err := ReadSignedIndexWithFallbacks(Source{Name: "github", URL: source.URL, Kind: SourceReady}, "index.json", "index.sig", base64.StdEncoding.EncodeToString(publicKey), "test", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network")
	})); err == nil {
		t.Fatal("ReadSignedIndexWithFallbacks returned nil error when every source fails")
	}
}

// TestArtifactDownloadAndChecksum checks relative URLs, checksum mismatches and unreadable files.
func TestArtifactDownloadAndChecksum(t *testing.T) {
	body := []byte("archive")
	sum := sha256.Sum256(body)
	path, cleanup, err := PrepareArtifact("https://example.test/releases", Artifact{Name: "ecs", URL: "ecs.tar.gz", SHA256: hex.EncodeToString(sum[:])}, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/releases/ecs.tar.gz" {
			t.Fatalf("download path = %s", req.URL.Path)
		}
		return bytesResponse(http.StatusOK, body), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := VerifySHA256(path, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("VerifySHA256 returned nil error for mismatch")
	}
	if err := VerifySHA256(filepath.Join(t.TempDir(), "missing"), hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("VerifySHA256 returned nil error for missing file")
	}
	if err := VerifySHA256(t.TempDir(), hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("VerifySHA256 returned nil error for unreadable directory")
	}
	if _, _, err := PrepareArtifact("https://example.test/releases", Artifact{Name: "ecs", URL: "ecs.tar.gz"}, nil); err == nil {
		t.Fatal("PrepareArtifact returned nil error without checksum")
	}
}

// TestHTTPAndURLHelpers covers source path rules and combined HTTP and cleanup errors.
func TestHTTPAndURLHelpers(t *testing.T) {
	if got := JoinURL("https://example.test/root/", "/index.json"); got != "https://example.test/root/index.json" {
		t.Fatalf("JoinURL = %q", got)
	}
	if got := JoinURL("https://example.test", "index.json"); got != "https://example.test/index.json" {
		t.Fatalf("JoinURL root = %q", got)
	}
	if got := JoinURL("://bad", "index.json"); got != "://bad/index.json" {
		t.Fatalf("JoinURL fallback = %q", got)
	}
	if !IsHTTPURL("https://example.test") || IsHTTPURL("file:///tmp/x") || IsHTTPURL("://bad") {
		t.Fatal("IsHTTPURL result mismatch")
	}
	for _, raw := range []string{"plugin.tar.gz", "nested/plugin.tar.gz"} {
		if !SafeRelativePath(raw) {
			t.Fatalf("SafeRelativePath(%q) = false", raw)
		}
	}
	for _, raw := range []string{"/tmp/plugin.tar.gz", "../plugin.tar.gz", "nested\\plugin.tar.gz", "."} {
		if SafeRelativePath(raw) {
			t.Fatalf("SafeRelativePath(%q) = true", raw)
		}
	}
	for _, raw := range []string{"https://example.test/plugin.tar.gz", "plugin.tar.gz", "nested/plugin.tar.gz"} {
		if !ValidArtifactURL(raw) {
			t.Fatalf("ValidArtifactURL(%q) = false", raw)
		}
	}
	for _, raw := range []string{"file:///tmp/plugin.tar.gz", "/tmp/plugin.tar.gz", "../plugin.tar.gz", "nested\\plugin.tar.gz", "."} {
		if ValidArtifactURL(raw) {
			t.Fatalf("ValidArtifactURL(%q) = true", raw)
		}
	}
	if got := ArtifactBase("nested/plugin.tar.gz"); got != "plugin.tar.gz" {
		t.Fatalf("ArtifactBase = %q", got)
	}
	if got := ArtifactBase(""); got != "" {
		t.Fatalf("ArtifactBase empty = %q", got)
	}

	if _, err := HTTPGetBytes("://bad", nil); err == nil {
		t.Fatal("HTTPGetBytes returned nil error for bad URL")
	}
	if _, _, err := DownloadArtifact("://bad", nil); err == nil {
		t.Fatal("DownloadArtifact returned nil error for bad URL")
	}
	if _, err := HTTPGetBytes("https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network")
	})); err == nil {
		t.Fatal("HTTPGetBytes returned nil error for network error")
	}
	if _, err := HTTPGetBytes("https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return stringResponse(http.StatusNotFound, "missing"), nil
	})); err == nil {
		t.Fatal("HTTPGetBytes returned nil error for 404")
	}

	closeErr := errors.New("close response body")
	if _, err := HTTPGetBytes("https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return responseWithBody(http.StatusOK, failingReadCloser{Reader: strings.NewReader("index"), closeErr: closeErr}), nil
	})); !errors.Is(err, closeErr) {
		t.Fatalf("HTTPGetBytes close error = %v, want %v", err, closeErr)
	}
	if _, err := HTTPGetBytes("https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return responseWithBody(http.StatusNotFound, failingReadCloser{Reader: strings.NewReader("missing"), closeErr: closeErr}), nil
	})); err == nil {
		t.Fatal("HTTPGetBytes returned nil error for 404 with close error")
	} else {
		requireDiagnosticKey(t, err, "error.http_get_status")
		if !errors.Is(err, closeErr) {
			t.Fatalf("HTTPGetBytes joined error = %v, want close error", err)
		}
	}
}

// TestHTTPGetBytesContextUsesDefaultTransport checks that a nil transport can
// fetch a response whose size exactly matches the byte limit.
func TestHTTPGetBytesContextUsesDefaultTransport(t *testing.T) {
	const payload = "index"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/index.json" {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL.Path)
		}
		if _, err := io.WriteString(w, payload); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	data, err := HTTPGetBytesContext(t.Context(), server.URL+"/index.json", nil, int64(len(payload)))
	if err != nil || string(data) != payload {
		t.Fatalf("response = %q, error = %v, want %q", data, err, payload)
	}
}

// TestHTTPGetBytesContextMaximumLimit checks that probing for an extra byte
// at the largest limit preserves response data and reports read failures.
func TestHTTPGetBytesContextMaximumLimit(t *testing.T) {
	const payload = "index"
	for _, readErr := range []error{nil, io.ErrUnexpectedEOF} {
		body := &trackingReadCloser{Reader: strings.NewReader(payload)}
		if readErr != nil {
			body.Reader = io.MultiReader(body.Reader, errorReadCloser{err: readErr})
		}
		data, err := HTTPGetBytesContext(t.Context(), "https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
			return responseWithBody(http.StatusOK, body), nil
		}), math.MaxInt64)
		if string(data) != payload || !errors.Is(err, readErr) || !body.Closed {
			t.Errorf("read error %v: data=%q err=%v closed=%t", readErr, data, err, body.Closed)
		}
	}
}

// TestHTTPGetBytesContextHonoursContextAndLimit exercises cancellation,
// responses just over the limit and failures while reading a bounded body.
func TestHTTPGetBytesContextHonoursContextAndLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := HTTPGetBytesContext(ctx, "https://example.test/index.json", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, req.Context().Err()
	}), 32)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	body := &trackingReadCloser{Reader: strings.NewReader("12345")}
	_, err = HTTPGetBytesContext(context.Background(), "https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return responseWithBody(http.StatusOK, body), nil
	}), 4)
	if err == nil || !body.Closed {
		t.Fatalf("error = %v, closed = %t", err, body.Closed)
	}
	requireDiagnosticKey(t, err, "error.http_response_too_large")

	readErr := errors.New("read response")
	_, err = HTTPGetBytesContext(context.Background(), "https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return responseWithBody(http.StatusOK, errorReadCloser{err: readErr}), nil
	}), 4)
	if !errors.Is(err, readErr) {
		t.Fatalf("read error = %v, want %v", err, readErr)
	}
}

// TestHTTPGetBytesContextRejectsHTTPSDowngrade checks that a redirect cannot switch to plain HTTP.
func TestHTTPGetBytesContextRejectsHTTPSDowngrade(t *testing.T) {
	_, err := HTTPGetBytesContext(context.Background(), "https://example.test/index.json", roundTripFunc(func(*http.Request) (*http.Response, error) {
		response := stringResponse(http.StatusFound, "")
		response.Header.Set("Location", "http://unsafe.example.test/index.json")
		return response, nil
	}), 32)
	if !errors.Is(err, ErrUnsafeRedirect) {
		t.Fatalf("redirect error = %v, want ErrUnsafeRedirect", err)
	}
}

// TestHTTPGetBytesContextFollowsSafeRedirectAndLimitsLoops exercises the redirect budget.
func TestHTTPGetBytesContextFollowsSafeRedirectAndLimitsLoops(t *testing.T) {
	data, err := HTTPGetBytesContext(context.Background(), "https://example.test/start", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/start" {
			response := stringResponse(http.StatusFound, "")
			response.Header.Set("Location", "https://example.test/final")
			return response, nil
		}
		return stringResponse(http.StatusOK, "index"), nil
	}), 32)
	if err != nil || string(data) != "index" {
		t.Fatalf("safe redirect = %q, %v", data, err)
	}

	redirects := 0
	_, err = HTTPGetBytesContext(context.Background(), "https://example.test/loop", roundTripFunc(func(*http.Request) (*http.Response, error) {
		redirects++
		response := stringResponse(http.StatusFound, "")
		response.Header.Set("Location", "https://example.test/loop")
		return response, nil
	}), 32)
	if !errors.Is(err, ErrUnsafeRedirect) || redirects < 10 {
		t.Fatalf("redirect loop error = %v, redirects = %d", err, redirects)
	}
}

// TestDownloadArtifactCleansUp checks the lifetime of the downloaded archive.
func TestDownloadArtifactCleansUp(t *testing.T) {
	path, cleanup, err := DownloadArtifact("https://example.test/plugin.tar.gz", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return stringResponse(http.StatusOK, "archive"), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("downloaded path missing: %v", err)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cleanup stat error = %v, want not exist", err)
	}
}

// roundTripFunc lets each test supply responses without contacting a mirror.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip implements http.RoundTripper for the test's request handler.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// stringResponse builds a text response for index and redirect tests.
func stringResponse(status int, body string) *http.Response {
	return bytesResponse(status, []byte(body))
}

// bytesResponse preserves the fixture bytes used for checksum and signature checks.
func bytesResponse(status int, body []byte) *http.Response {
	return responseWithBody(status, io.NopCloser(strings.NewReader(string(body))))
}

// responseWithBody leaves the supplied reader in charge of read and close errors.
func responseWithBody(status int, body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: body}
}

// failingReadCloser supplies readable data followed by a configurable close error.
type failingReadCloser struct {
	*strings.Reader
	closeErr error
}

// trackingReadCloser records whether the fetch released its response body.
type trackingReadCloser struct {
	io.Reader
	Closed bool
}

// errorReadCloser isolates a read failure from response cleanup.
type errorReadCloser struct {
	err error
}

// Read returns the injected failure without supplying additional bytes.
func (body errorReadCloser) Read([]byte) (int, error) {
	return 0, body.err
}

// Close succeeds so the test can observe the read error alone.
func (errorReadCloser) Close() error {
	return nil
}

// Close records cleanup even when a size check stops reading early.
func (body *trackingReadCloser) Close() error {
	body.Closed = true
	return nil
}

// Close reports the configured error independently of the response status.
func (rc failingReadCloser) Close() error {
	return rc.closeErr
}
