package backend

import (
	"context"
	"errors"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

type rpaAssistantError struct {
	code      string
	message   string
	retriable bool
	cause     error
}

func (e *rpaAssistantError) Error() string {
	if e == nil {
		return ""
	}
	return e.message
}

func (e *rpaAssistantError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func newRpaAssistantError(code, message string, retriable bool, cause error) *rpaAssistantError {
	return &rpaAssistantError{code: code, message: message, retriable: retriable, cause: cause}
}

func sanitizeRpaAssistantError(err error) *rpaAssistantError {
	if err == nil {
		return nil
	}
	var sanitized *rpaAssistantError
	if errors.As(err, &sanitized) {
		return sanitized
	}
	var providerErr *provider.Error
	if errors.As(err, &providerErr) {
		return newRpaAssistantError(string(providerErr.Code), providerErr.Message, providerErr.Retriable, err)
	}
	var assistantErr *rpaassistant.Error
	if errors.As(err, &assistantErr) {
		return newRpaAssistantError(string(assistantErr.Code), assistantErr.Message, assistantErr.Retriable, err)
	}
	var groundingErr *grounding.Error
	if errors.As(err, &groundingErr) {
		return newRpaAssistantError(string(groundingErr.Code), groundingErr.Message, groundingErr.Retriable, err)
	}
	var secretErr *secretstore.Error
	if errors.As(err, &secretErr) {
		return rpaAssistantSecretStateError(secretErr.State(), err)
	}
	switch {
	case errors.Is(err, context.Canceled):
		return newRpaAssistantError("cancelled", "Provider operation was cancelled.", false, err)
	case errors.Is(err, context.DeadlineExceeded):
		return newRpaAssistantError("provider_timeout", "Provider operation timed out.", true, err)
	case errors.Is(err, store.ErrRevisionConflict):
		return newRpaAssistantError("provider_settings_revision_conflict", "Provider settings changed. Reload and try again.", false, err)
	case errors.Is(err, store.ErrClosed):
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, err)
	case errors.Is(err, providersettings.ErrInvalidMetadata):
		return newRpaAssistantError("invalid_provider_settings", "Provider settings are invalid.", false, err)
	case errors.Is(err, providersettings.ErrRetentionConfirmation):
		return newRpaAssistantError("retention_confirmation_required", "Disabling assistant retention requires confirmation.", false, err)
	case errors.Is(err, store.ErrErasureIncomplete):
		return newRpaAssistantError("assistant_erasure_incomplete", "Assistant history was logically cleared, but physical erasure must be retried.", true, err)
	case errors.Is(err, store.ErrSessionLimit):
		return newRpaAssistantError("assistant_session_limit", "Assistant session storage limit was reached.", false, err)
	case errors.Is(err, store.ErrSessionPrivacyBoundary):
		return newRpaAssistantError("assistant_session_privacy_rejected", "Assistant audit data crossed the private storage allowlist.", false, err)
	case errors.Is(err, store.ErrSessionWorkflowMismatch):
		return newRpaAssistantError("assistant_session_workflow_mismatch", "The Assistant conversation belongs to another workflow.", false, err)
	case errors.Is(err, store.ErrAttachmentExpired):
		return newRpaAssistantError("attachment_expired", "The selected Assistant image has expired.", false, err)
	case errors.Is(err, store.ErrAttachmentNotFound):
		return newRpaAssistantError("attachment_not_found", "The selected Assistant image is unavailable.", false, err)
	case errors.Is(err, store.ErrAttachmentLimit):
		return newRpaAssistantError("attachment_limit_exceeded", "Assistant image storage or request limits were exceeded.", false, err)
	case errors.Is(err, store.ErrAttachmentInvalid):
		return newRpaAssistantError("attachment_invalid", "The Assistant image is invalid or unsupported.", false, err)
	case errors.Is(err, rpaassistant.ErrAttachmentKeyUnavailable):
		return newRpaAssistantError("attachment_key_unavailable", "The Assistant image encryption key is unavailable.", true, err)
	case errors.Is(err, rpaassistant.ErrAttachmentTampered):
		return newRpaAssistantError("attachment_authentication_failed", "The Assistant image or conversation could not be authenticated.", false, err)
	case errors.Is(err, providersettings.ErrProviderUnconfigured):
		return newRpaAssistantError("provider_unconfigured", "Provider settings are incomplete.", false, err)
	case errors.Is(err, providersettings.ErrCredentialUnavailable):
		return newRpaAssistantError("credential_unavailable", "Provider credential is unavailable.", false, err)
	case errors.Is(err, providersettings.ErrCapabilityUnavailable):
		return newRpaAssistantError("provider_capability_unavailable", "Provider capability is unavailable.", false, err)
	default:
		return newRpaAssistantError("provider_settings_failed", "Provider settings operation failed.", false, err)
	}
}

func rpaAssistantSecretStateError(state secretstore.State, cause error) *rpaAssistantError {
	switch state {
	case secretstore.StateLocked:
		return newRpaAssistantError("credential_store_locked", "Operating-system credential storage is locked.", true, cause)
	case secretstore.StateDenied:
		return newRpaAssistantError("credential_store_denied", "Operating-system credential access was denied.", false, cause)
	case secretstore.StateKeyMissingAfterRestart:
		return newRpaAssistantError("credential_missing_after_restart", "Stored provider credential is missing.", false, cause)
	case secretstore.StateUnconfigured:
		return newRpaAssistantError("credential_unconfigured", "Provider credential is not configured.", false, cause)
	default:
		return newRpaAssistantError("credential_store_unavailable", "Operating-system credential storage is unavailable.", true, cause)
	}
}
