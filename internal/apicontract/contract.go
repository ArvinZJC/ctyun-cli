/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

// Package apicontract defines shared HTTP representation and success contracts.
package apicontract

import (
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
)

// Request selects an explicit body encoder; sources use plugin binding syntax.
type Request struct {
	PostPolicy   *PostPolicy `json:"post_policy,omitempty"`
	Encoding     string      `json:"encoding"`
	MemberFields []string    `json:"member_fields,omitempty"`
	JSONFields   []string    `json:"json_fields,omitempty"`
	Document     string      `json:"document,omitempty"`
	Parts        []Part      `json:"parts,omitempty"`
}

// PostPolicy identifies multipart inputs used for independent storage policy signing.
// Sources refer to scalar command parameters; EOP credentials are never reused.
type PostPolicy struct {
	Algorithm string `json:"algorithm"`
	AccessKey string `json:"access_key"`
	Policy    string `json:"policy"`
	Signature string `json:"signature"`
}

// Part declares one ordered multipart field, optionally sourced from a local file.
type Part struct {
	Expand      bool   `json:"expand,omitempty"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	File        bool   `json:"file,omitempty"`
	ContentType string `json:"content_type,omitempty"`
}

// Response declares successful HTTP representations and conjunctive JSON checks.
type Response struct {
	Variants []Variant `json:"variants"`
	Success  []Check   `json:"success,omitempty"`
}

// Variant defines one successful status and its body and header representation.
type Variant struct {
	XMLRoot   *XMLName          `json:"xml_root,omitempty"`
	Status    int               `json:"status"`
	Format    string            `json:"format"`
	MediaType string            `json:"media_type,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

// Check requires a scalar JSON path to match one of the allowed success values.
type Check struct {
	Path   string   `json:"path"`
	Values []string `json:"values"`
}

// statusGuardField matches one field name in a dotted result path.
var statusGuardField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidStatusGuardPath checks that a non-standard success rule names a result
// field. The service envelope can appear directly or inside an HTTP wrapper.
// A resource inside the result can have its own statusCode or message.
func ValidStatusGuardPath(path string) bool {
	field, _, _ := strings.Cut(strings.TrimPrefix(path, "httpresult."), ".")
	switch field {
	case "httpstatus", "httpresult", "statusCode", "success", "code", "message",
		"msg", "msgDesc", "description", "details", "requestId", "requestID":
		return false
	}
	for part := range strings.SplitSeq(path, ".") {
		if part == "error" || part == "errorCode" || !statusGuardField.MatchString(part) {
			return false
		}
	}
	return true
}

// ResponsePath resolves a table or waiter path taken from an HTTP example
// when the service returns the documented status envelope directly. An
// explicit httpresult takes precedence, even when it is null.
func ResponsePath(payload map[string]any, path string) string {
	if direct, wrapped := strings.CutPrefix(path, "httpresult."); wrapped && payload["statusCode"] != nil {
		if _, exists := payload["httpresult"]; !exists {
			return direct
		}
	}
	return path
}

// ParseEndpointURL returns an HTTP base URL or nil if it cannot be used for
// requests. A query or fragment would absorb an appended operation path.
func ParseEndpointURL(raw string) *url.URL {
	if strings.ContainsAny(raw, " \t\r\n?#") {
		return nil
	}
	base, err := url.Parse(raw)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Hostname() == "" {
		return nil
	}
	return base
}

// SupportedMethod is the shared catalog and runtime HTTP method vocabulary.
func SupportedMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}

// Invalid identifies a malformed transport field without embedding English prose.
func Invalid(field string) error { return diagnostic.New("error.invalid_transport", field) }

// Validate rejects ambiguous representations and impossible HTTP response bodies.
func Validate(method, contentType string, request *Request, response *Response) error {
	if !SupportedMethod(method) {
		return Invalid("method")
	}
	if !HeaderValue(contentType) {
		return Invalid("content_type")
	}
	if request != nil {
		if err := validatePOSTPolicy(method, request); err != nil {
			return err
		}
		expected := ""
		switch request.Encoding {
		case "json":
			expected = "application/json"
		case "xml":
			expected = "application/xml"
		case "form":
			expected = "application/x-www-form-urlencoded"
		case "multipart":
			expected = "multipart/form-data"
		case "file":
		default:
			return Invalid("request.encoding")
		}
		if (request.Encoding == "xml" || request.Encoding == "file") != (request.Document != "") {
			return Invalid("request.document")
		}
		if (request.Encoding == "multipart") != (len(request.Parts) > 0) {
			return Invalid("request.parts")
		}
		if contentType != "" {
			media, params, err := mime.ParseMediaType(contentType)
			if err != nil || (expected != "" && media != expected && !(request.Encoding == "xml" && media == "text/xml") && !(request.Encoding == "form" && media == "application/octet-stream")) {
				return Invalid("content_type")
			}
			if request.Encoding == "multipart" && len(params) != 0 {
				return Invalid("content_type")
			}
		}
		fields := map[string]bool{}
		for _, field := range request.JSONFields {
			if request.Encoding != "form" || field == "" || fields[field] {
				return Invalid("request.json_fields")
			}
			fields[field] = true
		}
		for _, field := range request.MemberFields {
			if request.Encoding != "form" || field == "" || fields[field] {
				return Invalid("request.member_fields")
			}
			fields[field] = true
		}
		seen := map[string]bool{}
		literals := MultipartNames{}
		for _, part := range request.Parts {
			if part.Source == "" || seen[part.Name] {
				return Invalid("request.parts")
			}
			if part.Expand {
				if part.File || part.ContentType != "" || !HeaderName(part.Name) {
					return Invalid("request.parts.expand")
				}
			} else if err := literals.Add(part.Name); err != nil {
				return err
			}
			seen[part.Name] = true
			if part.ContentType != "" && !MediaTypeHeader(part.ContentType) {
				return Invalid("request.parts.content_type")
			}
		}
	}
	if response == nil {
		if method == http.MethodHead || method == http.MethodOptions {
			return Invalid("response")
		}
		return nil
	}
	if len(response.Variants) == 0 {
		return Invalid("response.variants")
	}
	seen := map[int]bool{}
	for _, variant := range response.Variants {
		if variant.MediaType != "" {
			mediaType, params, err := mime.ParseMediaType(variant.MediaType)
			if err != nil || len(params) != 0 || !strings.EqualFold(mediaType, variant.MediaType) || !strings.Contains(mediaType, "/") || strings.ContainsAny(mediaType, "*\r\n") || strings.ContainsAny(variant.MediaType, "\r\n") {
				return Invalid("response.media_type")
			}
		}
		if seen[variant.Status] || (variant.Status < 200 || variant.Status >= 300) && variant.Status != 304 && variant.Status != 303 {
			return Invalid("response.status")
		}
		if variant.Status == 303 {
			location := false
			for _, header := range variant.Headers {
				location = location || strings.EqualFold(header, "Location")
			}
			if method != "POST" || variant.Format != "empty" || !location {
				return Invalid("response.redirect")
			}
		}
		seen[variant.Status] = true
		switch variant.Format {
		case "json", "xml", "text", "binary", "empty":
		default:
			return Invalid("response.format")
		}
		if (method == http.MethodHead || variant.Status == 204 || variant.Status == 304 || variant.Status == 205) && variant.Format != "empty" {
			return Invalid("response.format")
		}
		if variant.XMLRoot != nil && (variant.Format != "xml" || variant.XMLRoot.Local == "") {
			return Invalid("response.xml_root")
		}
		if variant.Format != "json" && len(response.Success) != 0 {
			return Invalid("response.success")
		}
		for key, header := range variant.Headers {
			if variant.Format != "empty" || key == "" || !HeaderName(header) {
				return Invalid("response.headers")
			}
		}
	}
	for _, check := range response.Success {
		if check.Path == "" || len(check.Values) == 0 {
			return Invalid("response.success")
		}
		for part := range strings.SplitSeq(check.Path, ".") {
			if strings.TrimSpace(part) == "" {
				return Invalid("response.success.path")
			}
		}
		if slices.Contains(check.Values, "") {
			return Invalid("response.success.values")
		}
	}
	return nil
}

// MultipartNames tracks complete field names. Map prefixes are checked only
// after expansion, when the encoder knows the names it will actually send.
type MultipartNames map[string]bool

// Add checks one literal or expanded field against the preceding parts.
func (names MultipartNames) Add(name string) error {
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		return Invalid("request.parts")
	}
	key := strings.ToLower(name)
	if names[key] {
		return Invalid("request.parts.duplicate")
	}
	names[key] = true
	return nil
}

// RequestHeaderKey validates a request header and returns its case-insensitive
// key. The transport and signer supply their own headers, and an explicit
// body encoder supplies the content type, including any multipart boundary.
func RequestHeaderKey(name, value string, encodedBody bool) (string, error) {
	if !HeaderName(name) || !HeaderValue(value) {
		return "", Invalid("headers")
	}
	key := strings.ToLower(name)
	switch key {
	case "host", "content-length", "transfer-encoding", "eop-authorization", "eop-date", "ctyun-eop-request-id", "ctyun-eop-ak", "authorization", "x-amz-date", "x-amz-content-sha256", "x-amz-security-token":
		return "", Invalid("headers." + name)
	case "content-type":
		if encodedBody {
			return "", Invalid("headers.content-type")
		}
	}
	return key, nil
}

// ValidateRequestHeaders checks both metadata bindings and resolved values
// before HTTP header normalisation can overwrite a case variant.
func ValidateRequestHeaders(headers map[string]string, encodedBody bool) error {
	seen := make(map[string]bool, len(headers))
	for name, value := range headers {
		key, err := RequestHeaderKey(name, value, encodedBody)
		if err != nil {
			return err
		}
		if seen[key] {
			return Invalid("headers." + name)
		}
		seen[key] = true
	}
	return nil
}

// HeaderValue matches the HTTP transport's field value rules. A horizontal
// tab is the only ASCII control byte allowed in a header value.
func HeaderValue(value string) bool {
	for i := range len(value) {
		if b := value[i]; b < ' ' && b != '\t' || b == 0x7f {
			return false
		}
	}
	return true
}

// MediaTypeHeader requires a type and subtype and checks the original bytes
// before MIME parsing can discard invalid whitespace.
func MediaTypeHeader(value string) bool {
	if !HeaderValue(value) {
		return false
	}
	media, _, err := mime.ParseMediaType(value)
	return err == nil && strings.Contains(media, "/")
}

// HeaderName reports whether name is an RFC HTTP field-name token.
func HeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", c)) {
			return false
		}
	}
	return true
}
