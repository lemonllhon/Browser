package repair

import (
	"strings"
	"testing"
	"time"

	sharedrpa "trace-browser/shared/rpa"
)

func TestRepairScopeBindingsAndEligibility(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	definition := repairTestDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(definition)
	executionHash, _ := sharedrpa.ExecutionHash(definition)
	now := time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)
	input := ScopeInput{WorkflowID: "workflow", Definition: definition, BaseDefinitionHash: baseHash, ExecutionHash: executionHash, Catalog: catalog, CatalogHash: sharedrpa.CatalogHash(), RunID: "run", StepID: "step", NodeID: "delay", Category: CategoryTimeout, EvidenceDigest: strings.Repeat("e", 64), Now: now, NewID: func(string) (string, error) { return "scope", nil }}
	scope, err := BuildScope(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(scope.AllowedNodeIDs) != 2 || len(scope.AllowedEdgeIDs) != 1 || scope.FailureChainID != FailureChainID("run", "step") {
		t.Fatalf("unexpected scope: %+v", scope)
	}
	variants := []func(*ScopeInput){
		func(value *ScopeInput) { value.RunID = "other" }, func(value *ScopeInput) { value.StepID = "other" },
		func(value *ScopeInput) { value.ExecutionHash = strings.Repeat("f", 64) }, func(value *ScopeInput) { value.EvidenceDigest = strings.Repeat("a", 64) },
	}
	for index, mutate := range variants {
		candidate := input
		candidate.NewID = func(string) (string, error) { return "scope", nil }
		mutate(&candidate)
		changed, buildErr := BuildScope(candidate)
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		if changed.Digest == scope.Digest {
			t.Fatalf("binding variant %d did not change digest", index)
		}
	}
}

func TestRepairScopeRejectsOutOfScopePatch(t *testing.T) {
	scope, patch := repairTestScopeAndPatch(t)
	if err := ValidateScope(scope, patch, scope.IssuedAt); err != nil {
		t.Fatal(err)
	}
	patch.Operations = []sharedrpa.PatchOperation{&sharedrpa.SetVariableOperation{OperationBase: sharedrpa.OperationBase{OpID: "bad", Kind: "setVariable"}, Name: "secret", ExpectedValueHash: strings.Repeat("a", 64), Value: "x"}}
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("expected scope violation, got %v", err)
	}
	patch.Operations = []sharedrpa.PatchOperation{&sharedrpa.UpdateNodeOperation{OperationBase: sharedrpa.OperationBase{OpID: "bad-path", Kind: "updateNode"}, NodeID: "delay", ExpectedNodeHash: strings.Repeat("a", 64), Set: map[string]any{"/config/unknown": 1}}}
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("expected path violation, got %v", err)
	}
}

func TestRepairScopeAllowsOnlyIssuedEdgeRemoval(t *testing.T) {
	scope, patch := repairTestScopeAndPatch(t)
	patch.Operations = []sharedrpa.PatchOperation{&sharedrpa.RemoveEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "remove", Kind: "removeEdge"}, EdgeID: "edge"}}
	if err := ValidateScope(scope, patch, scope.IssuedAt); err != nil {
		t.Fatal(err)
	}
	patch.Operations = []sharedrpa.PatchOperation{&sharedrpa.RemoveEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "remove-other", Kind: "removeEdge"}, EdgeID: "other"}}
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("error = %v", err)
	}
}

func TestRepairScopeRestrictsNewNodeConfigToCatalogRepairPaths(t *testing.T) {
	scope, patch := repairTestScopeAndPatch(t)
	patch.Operations = repairBoundaryInsertionOperations(false)
	if err := ValidateScope(scope, patch, scope.IssuedAt); err != nil {
		t.Fatal(err)
	}
	patch.Operations = repairBoundaryInsertionOperations(false)
	patch.Operations[0].(*sharedrpa.AddNodeOperation).Config["url"] = "https://out-of-scope.invalid"
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("error = %v", err)
	}
	patch.Operations = repairBoundaryInsertionOperations(true)
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("reversed boundary error = %v", err)
	}
}

func TestRepairPathWildcardMatchesOneDecodedPointerSegment(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		path    string
		want    bool
	}{
		{name: "array index", pattern: "/config/items/*/value", path: "/config/items/0/value", want: true},
		{name: "escaped slash key", pattern: "/config/items/*/value", path: "/config/items/a~1b/value", want: true},
		{name: "escaped tilde literal", pattern: "/config/items/~0star/value", path: "/config/items/~0star/value", want: true},
		{name: "wildcard does not cross segments", pattern: "/config/items/*/value", path: "/config/items/a/b/value", want: false},
		{name: "escaped slash is not two segments", pattern: "/config/items/*/value", path: "/config/items/a~1b/extra/value", want: false},
		{name: "invalid escape", pattern: "/config/items/*/value", path: "/config/items/~2/value", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := repairPathPatternMatches(test.pattern, test.path); got != test.want {
				t.Fatalf("repairPathPatternMatches(%q, %q) = %v, want %v", test.pattern, test.path, got, test.want)
			}
		})
	}
	if !pathsAllowed([]string{"/config/items/*/value"}, map[string]any{"/config/items/a~1b/value": "ok"}, nil) {
		t.Fatal("scope rejected wildcard path with escaped concrete key")
	}
	if pathsAllowed([]string{"/config/items/*/value"}, map[string]any{"/config/items/a/b/value": "bad"}, nil) {
		t.Fatal("scope wildcard crossed multiple path segments")
	}
}

func TestRepairValueAtPathSupportsArraysAndEscapedKeys(t *testing.T) {
	value := map[string]any{"items": []any{map[string]any{"a/b": "found"}}}
	got, ok := repairValueAtPath(value, "/items/0/a~1b")
	if !ok || got != "found" {
		t.Fatalf("value = %v, ok = %v", got, ok)
	}
	if _, ok := repairValueAtPath(value, "/items/00/a~1b"); ok {
		t.Fatal("non-canonical array index accepted")
	}
}

func TestRepairUpdateEdgeUsesSharedFieldContract(t *testing.T) {
	scope, patch := repairTestScopeAndPatch(t)
	patch.Operations = []sharedrpa.PatchOperation{&sharedrpa.UpdateEdgeOperation{
		OperationBase: sharedrpa.OperationBase{OpID: "edge", Kind: "updateEdge"}, EdgeID: "edge",
		ExpectedEdgeHash: strings.Repeat("a", 64), Set: map[string]any{"label": "updated"},
	}}
	if err := ValidateScope(scope, patch, scope.IssuedAt); err != nil {
		t.Fatalf("shared updateEdge field rejected: %v", err)
	}
	patch.Operations[0].(*sharedrpa.UpdateEdgeOperation).Set = map[string]any{"/label": "legacy"}
	if err := ValidateScope(scope, patch, scope.IssuedAt); !IsErrorCode(err, CodeScopeViolation) {
		t.Fatalf("slash-prefixed updateEdge field accepted: %v", err)
	}
}

func repairBoundaryInsertionOperations(reverse bool) []sharedrpa.PatchOperation {
	first := &sharedrpa.AddEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "source-new", Kind: "addEdge"}, ClientRef: "edge-a", SourceRef: "trigger", TargetRef: "wait", EdgeType: "normal"}
	second := &sharedrpa.AddEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "new-target", Kind: "addEdge"}, ClientRef: "edge-b", SourceRef: "wait", TargetRef: "delay", EdgeType: "normal"}
	if reverse {
		first, second = second, first
	}
	return []sharedrpa.PatchOperation{
		&sharedrpa.AddNodeOperation{OperationBase: sharedrpa.OperationBase{OpID: "add", Kind: "addNode"}, ClientRef: "wait", NodeType: "delay", Label: "Wait", Config: map[string]any{"time": 2}},
		&sharedrpa.RemoveEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "remove", Kind: "removeEdge"}, EdgeID: "edge"},
		first,
		second,
	}
}

func repairTestScopeAndPatch(t *testing.T) (RepairScope, sharedrpa.WorkflowPatch) {
	t.Helper()
	catalog, _ := sharedrpa.LoadCatalog()
	definition := repairTestDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(definition)
	executionHash, _ := sharedrpa.ExecutionHash(definition)
	now := time.Now().UTC()
	scope, err := BuildScope(ScopeInput{WorkflowID: "workflow", Definition: definition, BaseDefinitionHash: baseHash, ExecutionHash: executionHash, Catalog: catalog, CatalogHash: sharedrpa.CatalogHash(), RunID: "run", StepID: "step", NodeID: "delay", Category: CategoryTimeout, EvidenceDigest: strings.Repeat("e", 64), Now: now, NewID: func(string) (string, error) { return "scope", nil }})
	if err != nil {
		t.Fatal(err)
	}
	nodeHash, _ := sharedrpa.NodeHash(definition.Nodes[1])
	patch := sharedrpa.WorkflowPatch{SchemaVersion: 1, CatalogVersion: scope.CatalogVersion, PatchID: "patch", SessionID: "session", BaseDefinitionHash: baseHash, CatalogHash: scope.CatalogHash, Operations: []sharedrpa.PatchOperation{&sharedrpa.UpdateNodeOperation{OperationBase: sharedrpa.OperationBase{OpID: "update", Kind: "updateNode"}, NodeID: "delay", ExpectedNodeHash: nodeHash, Set: map[string]any{"/config/time": 2}}}}
	return scope, patch
}

func repairTestDefinition() sharedrpa.WorkflowDefinition {
	return sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "trigger", Type: "trigger", Label: "Start", Config: map[string]any{}}, {ID: "delay", Type: "delay", Label: "Wait", Config: map[string]any{"time": 1}}}, Edges: []sharedrpa.WorkflowEdge{{ID: "edge", Source: "trigger", Target: "delay", EdgeType: "normal"}}, Variables: map[string]string{}, Settings: map[string]string{}}
}
