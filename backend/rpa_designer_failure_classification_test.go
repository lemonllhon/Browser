package backend

import (
	"context"
	"errors"
	"testing"
)

type codedRpaFailure string

func (e codedRpaFailure) Error() string        { return string(e) }
func (e codedRpaFailure) RPAErrorCode() string { return string(e) }

func TestRpaDesignerFailureCodeUsesTypedErrorsOnly(t *testing.T) {
	if code := rpaDesignerFailureCode(errors.New("selector missing")); code != "" {
		t.Fatalf("message heuristic produced %q", code)
	}
	if code := rpaDesignerFailureCode(codedRpaFailure("selector_missing")); code != "selector_missing" {
		t.Fatalf("typed code = %q", code)
	}
	if code := rpaDesignerFailureCode(context.DeadlineExceeded); code != "timeout" {
		t.Fatalf("deadline code = %q", code)
	}
}

func TestRpaDesignerProductionHandlersReturnTypedRepairFailures(t *testing.T) {
	cases := map[string]string{"event-click": "selector_missing", "new-tab": "navigation", "conditions": "assertion", "forms": "input"}
	for nodeType, expected := range cases {
		if code := rpaDesignerFailureCode(rpaDesignerTypedHandlerError(nodeType, errors.New("failed"))); code != expected {
			t.Fatalf("%s code = %q", nodeType, code)
		}
	}
}
