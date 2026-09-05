package authorization

import (
	"context"
	"errors"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

func TestDependencyClosureFreezesWorkflowPackageInlineAndScriptCarriers(t *testing.T) {
	req := authorizationTestRequest()
	req.Definition.Nodes = append(req.Definition.Nodes,
		sharedrpa.WorkflowNode{ID: "child", Type: "execute-workflow", Config: map[string]any{"workflowId": "{{childID}}"}},
		sharedrpa.WorkflowNode{ID: "pkg", Type: "blocks-group", Config: map[string]any{"packageId": "package-1"}},
		sharedrpa.WorkflowNode{ID: "script", Type: "javascript-code", Config: map[string]any{"code": `automaExecWorkflow({workflowId: "workflow-2"})`}},
	)
	req.Definition.Edges = []sharedrpa.WorkflowEdge{
		{Source: "trigger", Target: "child"}, {Source: "child", Target: "pkg"}, {Source: "pkg", Target: "script"},
	}
	req.Definition.Variables["childID"] = "workflow-2"
	child := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "delay", Type: "delay", Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	data := authorizationTestData()
	data.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: child}
	data.Packages["package-1"] = PackageDependency{PackageID: "package-1", WorkflowID: "workflow-1", Definition: child}
	snapshot, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, grounding.BindingVerification{Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Dependencies) != 2 {
		t.Fatalf("dependency count = %d; want workflow and package", len(snapshot.Dependencies))
	}
	if snapshot.RenderedInitialValues["root/child:workflowId"] != "workflow-2" {
		t.Fatalf("rendered dependency was not frozen: %#v", snapshot.RenderedInitialValues)
	}
	changedData := data
	changedData.Workflows = map[string]WorkflowDependency{}
	for key, value := range data.Workflows {
		changedData.Workflows[key] = value
	}
	changedChild := child
	changedChild.Nodes[0].Config = map[string]any{"time": 200}
	changedData.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: changedChild}
	changed, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return changedData, nil }), req, grounding.BindingVerification{Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if changed.DependencySnapshotDigest == snapshot.DependencySnapshotDigest {
		t.Fatal("dependency semantic change did not change snapshot digest")
	}
}

func TestDynamicDependencyFailsClosedForEveryOrigin(t *testing.T) {
	for _, origin := range []RunOrigin{RunOriginInteractive, RunOriginDesignerPlan, RunOriginRPATask} {
		t.Run(origin.String(), func(t *testing.T) {
			req := authorizationTestRequest()
			req.Origin = origin
			req.Definition.Nodes[1] = sharedrpa.WorkflowNode{ID: "script", Type: "javascript-code", Config: map[string]any{"code": `automaExecWorkflow({workflowId: getWorkflow()})`}}
			req.Definition.Edges[0].Target = "script"
			_, err := BuildRunStartSnapshot(context.Background(), authorizationTestReader(), req, grounding.BindingVerification{Fresh: true})
			var authErr *Error
			if !errors.As(err, &authErr) || authErr.Code != CodeDynamicDependency {
				t.Fatalf("dynamic dependency error = %v", err)
			}
		})
	}
}

func TestDynamicDependencyRejectsRuntimeMutableRenderedTarget(t *testing.T) {
	req := authorizationTestRequest()
	req.Definition.Nodes = []sharedrpa.WorkflowNode{
		{ID: "trigger", Type: "trigger", Config: map[string]any{}},
		{ID: "mutate", Type: "increase-variable", Config: map[string]any{"variableName": "childID", "value": 1}},
		{ID: "child", Type: "execute-workflow", Config: map[string]any{"workflowId": "{{childID}}"}},
	}
	req.Definition.Edges = []sharedrpa.WorkflowEdge{{Source: "trigger", Target: "mutate"}, {Source: "mutate", Target: "child"}}
	req.Definition.Variables["childID"] = "workflow-2"
	data := authorizationTestData()
	data.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: riskTestDefinition(sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{}})}
	_, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, grounding.BindingVerification{Fresh: true})
	var authErr *Error
	if !errors.As(err, &authErr) || authErr.Code != CodeDynamicDependency {
		t.Fatalf("runtime-mutable dependency error = %v", err)
	}
}

func TestDynamicDependencyRejectsAllRunnerWriterCarriers(t *testing.T) {
	for _, test := range []struct {
		name     string
		nodeType string
		config   map[string]any
	}{
		{name: "assignVariableName", nodeType: "export-data", config: map[string]any{"assignVariableName": "childID"}},
		{name: "saveTo", nodeType: "forms", config: map[string]any{"formFields": []any{map[string]any{"saveTo": "childID"}}}},
		{name: "outputVariableName", nodeType: "random-generator", config: map[string]any{"outputs": []any{map[string]any{"outputVariableName": "childID"}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := authorizationTestRequest()
			req.Definition.Nodes = []sharedrpa.WorkflowNode{
				{ID: "trigger", Type: "trigger", Config: map[string]any{}},
				{ID: "writer", Type: test.nodeType, Config: test.config},
				{ID: "child", Type: "execute-workflow", Config: map[string]any{"workflowId": "{{childID}}"}},
			}
			req.Definition.Edges = []sharedrpa.WorkflowEdge{{Source: "trigger", Target: "writer"}, {Source: "writer", Target: "child"}}
			req.Definition.Variables["childID"] = "workflow-2"
			data := authorizationTestData()
			data.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: riskTestDefinition(sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{}})}
			_, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, grounding.BindingVerification{Fresh: true})
			var authErr *Error
			if !errors.As(err, &authErr) || authErr.Code != CodeDynamicDependency {
				t.Fatalf("writer carrier error = %v", err)
			}
		})
	}
}

func TestDynamicDependencyUnknownWriterFailsClosed(t *testing.T) {
	req := authorizationTestRequest()
	req.Definition.Nodes = []sharedrpa.WorkflowNode{
		{ID: "unknown", Type: "future-variable-writer", Config: map[string]any{}},
		{ID: "child", Type: "execute-workflow", Config: map[string]any{"workflowId": "{{childID}}"}},
	}
	req.Definition.Edges = []sharedrpa.WorkflowEdge{{Source: "unknown", Target: "child"}}
	req.Definition.Variables["childID"] = "workflow-2"
	data := authorizationTestData()
	data.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: riskTestDefinition(sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{}})}
	_, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, grounding.BindingVerification{Fresh: true})
	var authErr *Error
	if !errors.As(err, &authErr) || authErr.Code != CodeDynamicDependency {
		t.Fatalf("unknown writer error = %v", err)
	}
}

func TestDependencyClosureRejectsCycles(t *testing.T) {
	req := authorizationTestRequest()
	req.Definition.Nodes[1] = sharedrpa.WorkflowNode{ID: "child", Type: "execute-workflow", Config: map[string]any{"workflowId": "workflow-2"}}
	req.Definition.Edges[0].Target = "child"
	data := authorizationTestData()
	data.Workflows["workflow-2"] = WorkflowDependency{WorkflowID: "workflow-2", Definition: sharedrpa.WorkflowDefinition{
		SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "back", Type: "execute-workflow", Config: map[string]any{"workflowId": "workflow-1"}}},
		Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{},
	}}
	data.Workflows["workflow-1"] = WorkflowDependency{WorkflowID: "workflow-1", Definition: req.Definition}
	_, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, grounding.BindingVerification{Fresh: true})
	var authErr *Error
	if !errors.As(err, &authErr) || authErr.Code != CodeDependencyCycle {
		t.Fatalf("cycle error = %v", err)
	}
}
