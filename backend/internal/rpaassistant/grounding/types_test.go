package grounding

import (
	"context"
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

type groundingAPI interface {
	Capture(context.Context, CaptureRequest) (SnapshotSummary, error)
	ContextForProvider(context.Context, string, ContextRequest) (UntrustedPageContext, error)
	ResolveAssignments(context.Context, ResolveAssignmentsRequest) (ResolvedAssignments, error)
	VerifyBindings(context.Context, VerifyBindingsRequest) (BindingVerification, error)
	RegisterUserPick(context.Context, UserPickObservation) (UserPickToken, error)
	ConsumeUserPick(context.Context, ConsumeUserPickRequest) (ResolvedAssignments, error)
}

var _ groundingAPI = (*Service)(nil)

func TestGroundingAPITypes(t *testing.T) {
	service := NewService(nil, WithIDGenerator(sequenceIDs()))
	if service == nil || service.store == nil {
		t.Fatal("grounding service did not initialize")
	}
}

func TestGroundingContract(t *testing.T) {
	contextSchema, err := sharedrpa.CompileSchema("page-context.v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	bindingSchema, err := sharedrpa.CompileSchema("selector-binding.v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if contextSchema == nil || bindingSchema == nil {
		t.Fatal("grounding schemas are unavailable")
	}
}

func TestCatalogSelectorPaths(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	representative := map[string]bool{
		"event-click": false, "forms": false, "get-text": false, "conditions": false,
		"loop-data": false, "hover-element": false, "element-scroll": false, "take-screenshot": false, "press-key": false,
	}
	for _, node := range catalog.Nodes {
		if _, wanted := representative[node.Type]; !wanted {
			continue
		}
		for _, assignment := range node.SelectorAssignments {
			if strings.TrimSpace(assignment.BindingPath) == "" || strings.TrimSpace(assignment.SelectorActionPath) == "" {
				t.Fatalf("node %s has incomplete selector assignment: %#v", node.Type, assignment)
			}
		}
		representative[node.Type] = len(node.SelectorAssignments) > 0
	}
	for nodeType, covered := range representative {
		if !covered {
			t.Fatalf("representative selector node %s is not covered", nodeType)
		}
	}
}
