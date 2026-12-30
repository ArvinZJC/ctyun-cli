/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"encoding/json"
	"encoding/xml"
	"regexp"
	"strings"
)

// redactedError retains the cause of a transport or body failure without
// printing sensitive data quoted by the HTTP parser.
type redactedError struct {
	detail string
	cause  error
}

// Error returns the masked diagnostic.
func (e redactedError) Error() string { return e.detail }

// Unwrap allows callers to identify the original failure.
func (e redactedError) Unwrap() error { return e.cause }

// redactError masks error text while the current attempt's request ID is
// available. Leave ordinary I/O errors and successful transfers unchanged.
func (spec RequestSpec) redactError(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	if detail := spec.redactDetails(text); detail != text {
		return redactedError{detail: detail, cause: err}
	}
	return err
}

// sensitiveField lists the credential names used in OpenAPI and storage requests and responses.
const sensitiveField = `(?:x[-_]amz[-_])?(?:` +
	`policy|credential|signature|access[-_]?key(?:[-_]?id)?|awsaccesskeyid|secret[-_]?access[-_]?key|secret[-_]?key|` +
	`session[-_]?token|security[-_]?token|tasktoken|authorization|passwordconfirm|ecspasswd|nodepasswd|pwd|component_pwd|sourcesaslpwd|passphrase|` +
	`(?:old|new|source|account|oldaccount|root|target|sourceendpoint|destinationendpoint|db|user|cruser|login|n|node_root_|auth)?password|` +
	`privatekey|encprivatekey|certencprivatekey|encryptedprivatekeymaterial|encryptedkey(?:material)?|imagesecret|appsecret|secret|secretdata|` +
	`certkey(?:file)?|server(?:enc|sign)keyfile|ngxsslkey|gmssl(?:enc|sig)key|` +
	`srcinstanceaccess(?:key|secret)|ossaccesskey|(?:xos|source|destination)(?:access|secret)key|` +
	`ak|sk|token|importtoken|dms-inst-token|x-hmac-signature|authenticationcode[12]|base32stringseed|qrcodepng)`

// sensitiveFieldName recognises complete JSON and multipart credential names.
var sensitiveFieldName = regexp.MustCompile(`(?i)^` + sensitiveField + `$`)

// assignmentName recognises a whole name immediately before an equals sign.
var assignmentName = regexp.MustCompile(`[\w-]+=`)

// sensitiveAssignment recognises prefixed credentials such as Eop-Authorization.
// Matching token only as a complete name keeps continuation-token visible.
func sensitiveAssignment(key string) bool {
	if sensitiveFieldName.MatchString(strings.TrimPrefix(key, "--")) {
		return true
	}
	for {
		_, suffix, ok := strings.Cut(key, "-")
		if !ok || strings.EqualFold(suffix, "token") {
			return false
		}
		if sensitiveFieldName.MatchString(suffix) {
			return true
		}
		key = suffix
	}
}

// redactAssignments preserves separators and unrelated values in form bodies and URLs.
func redactAssignments(value string) string {
	var result strings.Builder
	for start := 0; ; {
		match := assignmentName.FindStringIndex(value[start:])
		if match == nil {
			break
		}
		key := value[start+match[0] : start+match[1]-1]
		start += match[1]
		if !sensitiveAssignment(key) {
			continue
		}
		result.WriteString(value[:start])
		result.WriteString("[REDACTED]")
		end := strings.IndexAny(value[start:], "& \n\t\f\r<>\"'")
		if end < 0 {
			return result.String()
		}
		value = value[start+end:]
		start = 0
	}
	if result.Len() == 0 {
		return value
	}
	result.WriteString(value)
	return result.String()
}

// credentialPatterns redact unknown returned secrets as well as known signing inputs.
// Each marker must occur in a match and avoids scanning unrelated body formats.
var credentialPatterns = []struct {
	marker      string
	expression  *regexp.Regexp
	replacement string
}{
	// Certificate uploads can use the generic field "key". Recognise the PEM
	// block itself, including a truncated one, so other keys remain visible.
	{"PRIVATE KEY-----", regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`), "[REDACTED]"},
	{":", regexp.MustCompile(`(?i)(\bAWS\s+)[^\s:]+:[A-Za-z0-9+/=]+`), `${1}[REDACTED]`},
	{"://", regexp.MustCompile(`(://)[^/@\s]+@`), `${1}[REDACTED]@`},
}

// redactCredentialFields removes common JSON, XML, form and URL credential values.
func redactCredentialFields(value string) string {
	if strings.Contains(value, `"`) {
		value = redactJSONCredentials(value)
	}
	if strings.Contains(value, "<") {
		value = redactXMLCredentials(value)
	}
	if strings.Contains(value, "=") {
		value = redactAssignments(value)
	}
	for _, pattern := range credentialPatterns {
		if strings.Contains(value, pattern.marker) {
			value = pattern.expression.ReplaceAllString(value, pattern.replacement)
		}
	}
	return value
}

// credentialElement locates a possible opening tag in an XML response or
// diagnostic fragment, including when the namespace is declared elsewhere.
var credentialElement = regexp.MustCompile(`(?i)<(?:[^<>/\s:]+:)?` + sensitiveField + `(?:\s|>)`)

// redactXMLCredentials skips entire credential elements, including mixed
// text, comments and CDATA. Omit an incomplete value up to the end of the log.
func redactXMLCredentials(value string) string {
	var result strings.Builder
	for {
		match := credentialElement.FindStringIndex(value)
		if match == nil {
			break
		}
		result.WriteString(value[:match[0]])
		value = value[match[0]:]
		decoder := xml.NewDecoder(strings.NewReader(value))
		if _, err := decoder.Token(); err != nil {
			result.WriteString("[REDACTED]")
			return result.String()
		}
		start := decoder.InputOffset()
		result.WriteString(value[:start])
		if err := decoder.Skip(); err != nil {
			result.WriteString("[REDACTED]")
			return result.String()
		}
		end := decoder.InputOffset()
		if end > start {
			// Skip consumed the closing tag. A self-closing element has none.
			result.WriteString("[REDACTED]")
			result.WriteString(value[strings.LastIndexByte(value[:end], '<'):end])
		}
		value = value[end:]
	}
	if result.Len() == 0 {
		return value
	}
	result.WriteString(value)
	return result.String()
}

// sensitiveJSONKey matches the decoded field name without changing its
// spelling in the diagnostic or allocating for ordinary unescaped names.
func sensitiveJSONKey(name, value string) bool {
	if strings.Contains(name, `\`) {
		var decoded string
		if json.Unmarshal([]byte(`"`+name+`"`), &decoded) != nil {
			return false
		}
		name = decoded
	}
	// KMS carries data in a string. DTS uses the same name for a boolean switch.
	if strings.EqualFold(name, "plaintext") {
		return strings.HasPrefix(strings.TrimLeft(value, " \t\r\n"), `"`)
	}
	return sensitiveFieldName.MatchString(name)
}

// redactJSONCredentials masks complete values, including secret maps, without
// reformatting surrounding text. An HTTP error body can end partway through a
// credential. If its end cannot be determined, omit the rest of the detail.
func redactJSONCredentials(value string) string {
	var result strings.Builder
	for start := 0; ; {
		colon := strings.IndexByte(value[start:], ':')
		if colon < 0 {
			break
		}
		// Only run the name matcher on quoted keys immediately before a colon.
		key, quoted := strings.CutSuffix(strings.TrimRight(value[start:start+colon], " \t\r\n"), `"`)
		start += colon + 1
		open := strings.LastIndexByte(key, '"')
		if !quoted || open < 0 || !sensitiveJSONKey(key[open+1:], value[start:]) {
			continue
		}
		rest := strings.TrimLeft(value[start:], " \t\r\n")
		result.WriteString(value[:len(value)-len(rest)])
		result.WriteString(`"[REDACTED]"`)
		decoder := json.NewDecoder(strings.NewReader(rest))
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil {
			return result.String()
		}
		value = rest[decoder.InputOffset():]
		start = 0
	}
	if result.Len() == 0 {
		return value
	}
	result.WriteString(value)
	return result.String()
}
