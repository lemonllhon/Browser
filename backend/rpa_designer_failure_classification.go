package backend

import (
	"context"
	"errors"
	"strings"
)

type rpaDesignerHandlerFailure struct {
	code string
	err  error
}

func (e *rpaDesignerHandlerFailure) Error() string        { return e.err.Error() }
func (e *rpaDesignerHandlerFailure) Unwrap() error        { return e.err }
func (e *rpaDesignerHandlerFailure) RPAErrorCode() string { return e.code }

func rpaDesignerTypedHandlerError(nodeType string, err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var coded rpaDesignerCodedFailure
	if errors.As(err, &coded) {
		return err
	}
	code := "provider_independent_runtime"
	switch strings.TrimSpace(nodeType) {
	case "event-click", "link", "get-text", "element-scroll", "attribute-value", "trigger-event", "switch-to", "upload-file", "hover-element", "save-assets", "press-key", "create-element", "loop-elements":
		code = "selector_missing"
	case "active-tab", "new-tab", "switch-tab", "new-window", "go-back", "forward-page", "close-tab", "reload-tab", "tab-url":
		code = "navigation"
	case "conditions", "element-exists", "while-loop":
		code = "assertion"
	case "forms", "insert-data", "delete-data", "slice-variable", "increase-variable", "regex-variable", "data-mapping", "sort-data", "parameter-prompt":
		code = "input"
	}
	return &rpaDesignerHandlerFailure{code: code, err: err}
}

type rpaDesignerCodedFailure interface {
	RPAErrorCode() string
}

func rpaDesignerFailureCode(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var coded rpaDesignerCodedFailure
	if !errors.As(err, &coded) {
		return ""
	}
	code := strings.ToLower(strings.TrimSpace(coded.RPAErrorCode()))
	switch code {
	case "sms_invalid_credentials", "sms_insufficient_balance", "sms_no_numbers", "sms_rate_limited",
		"sms_activation_not_found", "sms_poll_timeout", "sms_cancel_failed", "sms_capability_not_supported",
		"sms_order_outcome_unknown", "sms_provider_error", "sms_session_conflict", "sms_session_not_found", "sms_session_ambiguous",
		"selector_missing", "selector_ambiguous", "selector_stale", "binding_stale", "context_stale",
		"timeout", "navigation", "target_changed", "assertion", "condition", "input", "config",
		"policy", "policy_prohibited", "cancelled", "unsupported", "provider_independent_runtime":
		return code
	default:
		return ""
	}
}
