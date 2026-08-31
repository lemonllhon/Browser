package provider

import (
	"context"
	"errors"
	"strings"
)

type ErrorCode string

const (
	ErrorInvalidServiceURL      ErrorCode = "invalid_service_url"
	ErrorUnsafeHTTPEndpoint     ErrorCode = "unsafe_http_endpoint"
	ErrorDiscoveryExhausted     ErrorCode = "endpoint_discovery_exhausted"
	ErrorCrossOriginRedirect    ErrorCode = "cross_origin_redirect"
	ErrorRedirectLimit          ErrorCode = "redirect_limit_exceeded"
	ErrorResponseTooLarge       ErrorCode = "response_too_large"
	ErrorProviderTimeout        ErrorCode = "provider_timeout"
	ErrorCancelled              ErrorCode = "cancelled"
	ErrorMalformedResponse      ErrorCode = "malformed_provider_response"
	ErrorAuthenticationRejected ErrorCode = "authentication_rejected"
	ErrorRateLimited            ErrorCode = "provider_rate_limited"
	ErrorNetworkFailure         ErrorCode = "provider_network_failure"
	ErrorServerFailure          ErrorCode = "provider_server_failure"
	ErrorRequestRejected        ErrorCode = "provider_request_rejected"
	ErrorProtocolUnsupported    ErrorCode = "provider_protocol_unsupported"
	ErrorInvalidRequest         ErrorCode = "invalid_provider_request"
	ErrorInvalidToolArguments   ErrorCode = "invalid_tool_arguments"
	ErrorMultipleOutputs        ErrorCode = "multiple_provider_outputs"
	ErrorEventSink              ErrorCode = "provider_event_sink_failed"
)

const UnsupportedCodeAllowlistVersion = 1

var unsupportedProviderCodesV1 = map[string]struct{}{
	"endpoint_not_supported":        {},
	"model_not_found":               {},
	"model_not_supported":           {},
	"not_implemented":               {},
	"response_format_not_supported": {},
	"unsupported_endpoint":          {},
	"unsupported_model":             {},
	"unsupported_response_format":   {},
}

type Error struct {
	SchemaVersion int       `json:"schemaVersion"`
	Code          ErrorCode `json:"code"`
	Message       string    `json:"message"`
	Retriable     bool      `json:"retriable"`
	StatusCode    int       `json:"-"`
	ProviderCode  string    `json:"-"`
	streamBytes   bool
	err           error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newError(code ErrorCode, message string, err error) *Error {
	return &Error{SchemaVersion: 1, Code: code, Message: message, Retriable: retriableCode(code), err: err}
}

func statusError(code ErrorCode, message string, statusCode int) *Error {
	providerErr := newError(code, message, nil)
	providerErr.StatusCode = statusCode
	return providerErr
}

func CodeOf(err error) ErrorCode {
	var providerErr *Error
	if errors.As(err, &providerErr) {
		return providerErr.Code
	}
	if errors.Is(err, context.Canceled) {
		return ErrorCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrorProviderTimeout
	}
	return ""
}

func IsAllowlistedUnsupportedCode(code string) bool {
	_, ok := unsupportedProviderCodesV1[normalizeProviderCode(code)]
	return ok
}

func retriableCode(code ErrorCode) bool {
	switch code {
	case ErrorRateLimited, ErrorNetworkFailure, ErrorServerFailure, ErrorProviderTimeout:
		return true
	default:
		return false
	}
}

func normalizeProviderCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if len(code) == 0 || len(code) > 128 || code[0] < 'a' || code[0] > 'z' {
		return ""
	}
	for _, char := range code {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' && char != '.' && char != '-' {
			return ""
		}
	}
	return code
}
