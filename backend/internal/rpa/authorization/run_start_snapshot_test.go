package authorization

import (
	"context"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

func TestRunStartSnapshotChangesForExecutionContext(t *testing.T) {
	base := authorizationTestRequest()
	reader := authorizationTestReader()
	bindings := grounding.BindingVerification{Fresh: true, DOMSignature: "dom-a"}
	first, err := BuildRunStartSnapshot(context.Background(), reader, base, bindings)
	if err != nil {
		t.Fatal(err)
	}
	firstHash, _ := RunStartHash(first)

	cases := map[string]func(*InteractiveRunRequest, *RunSnapshotData, *grounding.BindingVerification){
		"config": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Definition.Nodes[0].Config["time"] = 200
		},
		"edge": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Definition.Edges[0].Condition = "changed"
		},
		"variables": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Definition.Variables["name"] = "changed"
		},
		"settings": func(_ *InteractiveRunRequest, data *RunSnapshotData, _ *grounding.BindingVerification) {
			data.Settings["runnerTimeoutMs"] = 2000
		},
		"storage": func(_ *InteractiveRunRequest, data *RunSnapshotData, _ *grounding.BindingVerification) {
			data.Storage["allVariables"] = map[string]any{"stored": "changed"}
		},
		"resume": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Resume["stepIndex"] = 2
		},
		"target": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.TargetID = "target-b"
		},
		"target-origin": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.TargetURL = "https://other.example/path"
		},
		"profile": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.ProfileID = "profile-b"
		},
		"mode": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Mode = InteractiveRunFromNode
			req.StartNodeID = "delay"
		},
		"origin": func(req *InteractiveRunRequest, _ *RunSnapshotData, _ *grounding.BindingVerification) {
			req.Origin = RunOriginDesignerPlan
		},
		"binding": func(_ *InteractiveRunRequest, _ *RunSnapshotData, verification *grounding.BindingVerification) {
			verification.DOMSignature = "dom-b"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			req := authorizationTestRequest()
			data := authorizationTestData()
			verification := bindings
			mutate(&req, &data, &verification)
			snapshot, err := BuildRunStartSnapshot(context.Background(), RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return data, nil }), req, verification)
			if err != nil {
				t.Fatal(err)
			}
			hash, _ := RunStartHash(snapshot)
			if hash == firstHash {
				t.Fatalf("%s did not change runStartHash", name)
			}
		})
	}
}

func TestExecutionHashReuseIgnoresLayoutButRunStartBindsContext(t *testing.T) {
	req := authorizationTestRequest()
	first, err := BuildRunStartSnapshot(context.Background(), authorizationTestReader(), req, grounding.BindingVerification{Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	req.Definition.Nodes[0].X = 999
	req.Definition.Nodes[0].Y = -20
	second, err := BuildRunStartSnapshot(context.Background(), authorizationTestReader(), req, grounding.BindingVerification{Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if first.ExecutionHash != second.ExecutionHash {
		t.Fatalf("layout changed Plan 1 execution hash")
	}
	firstHash, _ := RunStartHash(first)
	secondHash, _ := RunStartHash(second)
	if firstHash != secondHash {
		t.Fatalf("layout changed run-start authorization hash")
	}
}

func TestTrustedRunOriginIsBackendOnlyAndHasDistinctProjection(t *testing.T) {
	if _, err := ParseInteractiveRunMode("designer-plan"); err == nil {
		t.Fatal("public run mode accepted backend-trusted origin")
	}
	req := authorizationTestRequest()
	req.Origin = RunOriginDesignerPlan
	snapshot, err := BuildRunStartSnapshot(context.Background(), authorizationTestReader(), req, grounding.BindingVerification{Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Origin != "designer-plan" {
		t.Fatalf("trusted origin = %q", snapshot.Origin)
	}
}

func authorizationTestRequest() InteractiveRunRequest {
	return InteractiveRunRequest{
		RunID: "run-1", WorkflowID: "workflow-1", ProfileID: "profile-1", TargetID: "target-a",
		TargetURL: "https://example.com/path", Mode: InteractiveRunWorkflow, Origin: RunOriginInteractive,
		Resume: map[string]any{}, Definition: sharedrpa.WorkflowDefinition{
			SchemaVersion: 1,
			Nodes: []sharedrpa.WorkflowNode{
				{ID: "trigger", Type: "trigger", Config: map[string]any{}},
				{ID: "delay", Type: "delay", X: 10, Y: 20, Config: map[string]any{"time": 100}},
			},
			Edges:     []sharedrpa.WorkflowEdge{{ID: "edge", Source: "trigger", Target: "delay", EdgeType: "normal"}},
			Variables: map[string]string{"name": "value"}, Settings: map[string]string{},
		},
	}
}

func authorizationTestData() RunSnapshotData {
	return RunSnapshotData{
		Settings:  map[string]any{"runnerTimeoutMs": 1000},
		Storage:   map[string]any{"allVariables": map[string]any{"stored": "value", "__table": []any{}}},
		Workflows: map[string]WorkflowDependency{}, Packages: map[string]PackageDependency{},
	}
}

func authorizationTestReader() RunSnapshotReader {
	return RunSnapshotReaderFunc(func(context.Context, string) (RunSnapshotData, error) { return authorizationTestData(), nil })
}
