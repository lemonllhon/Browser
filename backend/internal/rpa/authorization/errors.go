package authorization

import "fmt"

const (
	CodeInvalidRunRequest     = "invalid_run_request"
	CodeDynamicDependency     = "dynamic_dependency"
	CodeDependencyLimit       = "dependency_limit_exceeded"
	CodeDependencyCycle       = "dependency_cycle"
	CodeBindingStale          = "binding_stale"
	CodePolicyProhibited      = "policy_prohibited"
	CodeRiskApprovalRequired  = "risk_approval_required"
	CodePreflightExpired      = "preflight_expired"
	CodePreflightConsumed     = "preflight_consumed"
	CodePreflightRevoked      = "preflight_revoked"
	CodeTrialPermitExpired    = "trial_permit_expired"
	CodeTrialPermitConsumed   = "trial_permit_consumed"
	CodeTrialPermitRevoked    = "trial_permit_revoked"
	CodeTrialPermitMismatch   = "trial_permit_mismatched"
	CodeAuthorizationShutdown = "authorization_shutdown"
	CodeAuthorizationCapacity = "authorization_capacity"
	CodeRepairCheckpointStale = "repair_checkpoint_stale"
	CodeRepairCheckpointClaimed = "repair_checkpoint_claimed"
	CodeRepairResumeMismatch = "repair_resume_mismatched"
)

type Error struct {
	Code      string
	Message   string
	Retriable bool
	Cause     error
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
	return e.Cause
}

func newError(code, message string, retriable bool, cause error) *Error {
	return &Error{Code: code, Message: message, Retriable: retriable, Cause: cause}
}

func invalidRun(format string, args ...any) *Error {
	return newError(CodeInvalidRunRequest, fmt.Sprintf(format, args...), false, nil)
}
