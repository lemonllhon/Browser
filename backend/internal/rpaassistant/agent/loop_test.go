package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeInference struct {
	turns []ModelTurn
	err   error
}

func (f *fakeInference) Invoke(_ context.Context, _ InferenceRequest, _ func(Event) error) (ModelTurn, error) {
	if len(f.turns) == 0 {
		return ModelTurn{}, f.err
	}
	turn := f.turns[0]
	f.turns = f.turns[1:]
	return turn, nil
}

type fakeTools struct {
	results []ToolResultTurn
	errs    []error
	calls   []ToolCall
}

func (f *fakeTools) Execute(_ context.Context, call ToolCall, _ int) (ToolResultTurn, error) {
	index := len(f.calls)
	f.calls = append(f.calls, call)
	if index < len(f.results) {
		result := f.results[index]
		var err error
		if index < len(f.errs) {
			err = f.errs[index]
		}
		return result, err
	}
	return ToolResultTurn{Tool: call.Tool, OK: true, Summary: "ok"}, nil
}

func (f *fakeTools) Descriptors(map[string]bool) []ToolDescriptor {
	return []ToolDescriptor{{Name: "navigate", Description: "open url", Risk: "medium"}}
}

type fakeObserver struct {
	signatures []string
}

func (f *fakeObserver) Observe(context.Context) (map[string]any, error) {
	signature := "stable"
	if len(f.signatures) > 0 {
		signature = f.signatures[0]
		if len(f.signatures) > 1 {
			f.signatures = f.signatures[1:]
		}
	}
	return map[string]any{"domSignature": signature, "url": "https://example.test"}, nil
}

func TestLoopFinishOnFirstTurn(t *testing.T) {
	inference := &fakeInference{turns: []ModelTurn{{Action: "finish", Summary: "done", Data: map[string]any{"ok": true}}}}
	tools := &fakeTools{}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: tools, Observer: &fakeObserver{}, Objective: "test", MaxSteps: 5, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusSuccess || result.StepCount != 1 || result.Summary != "done" {
		t.Fatalf("result = %+v", result)
	}
	if len(tools.calls) != 0 {
		t.Fatalf("finish should not call tools: %+v", tools.calls)
	}
}

func TestLoopToolThenFinish(t *testing.T) {
	inference := &fakeInference{turns: []ModelTurn{
		{Action: "tool", Tool: "navigate", Params: map[string]any{"url": "https://example.test"}},
		{Action: "finish", Summary: "navigated"},
	}}
	tools := &fakeTools{results: []ToolResultTurn{{Tool: "navigate", OK: true, Summary: "opened"}}}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: tools, Observer: &fakeObserver{}, Objective: "test", MaxSteps: 5, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusSuccess || len(tools.calls) != 1 || tools.calls[0].Tool != "navigate" {
		t.Fatalf("result=%+v calls=%+v", result, tools.calls)
	}
}

func TestLoopBudgetExhausted(t *testing.T) {
	toolTurn := ModelTurn{Action: "tool", Tool: "navigate"}
	inference := &fakeInference{}
	for index := 0; index < 10; index++ {
		inference.turns = append(inference.turns, toolTurn)
	}
	tools := &fakeTools{results: []ToolResultTurn{{Tool: "navigate", OK: true}}}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: tools, Observer: &fakeObserver{}, Objective: "test", MaxSteps: 3, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusBudgetExceeded || result.StepCount != 3 {
		t.Fatalf("result = %+v", result)
	}
}

func TestLoopStopsOnTerminalToolError(t *testing.T) {
	inference := &fakeInference{turns: []ModelTurn{{Action: "tool", Tool: "click"}}}
	tools := &fakeTools{results: []ToolResultTurn{{Tool: "click", OK: false}}, errs: []error{errors.New("CAPTCHA security-control detected")}}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: tools, Observer: &fakeObserver{}, Objective: "test", MaxSteps: 5, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusFailed || !strings.Contains(result.StopReason, "CAPTCHA") {
		t.Fatalf("result = %+v", result)
	}
}

func TestLoopStopsOnStaleObservation(t *testing.T) {
	toolTurn := ModelTurn{Action: "tool", Tool: "navigate"}
	inference := &fakeInference{}
	for index := 0; index < 10; index++ {
		inference.turns = append(inference.turns, toolTurn)
	}
	tools := &fakeTools{results: []ToolResultTurn{{Tool: "navigate", OK: true}}}
	observer := &fakeObserver{signatures: []string{"same", "same", "same", "same"}}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: tools, Observer: observer, Objective: "test", MaxSteps: 10, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusNeedsUser || !strings.Contains(result.StopReason, "人工接管") {
		t.Fatalf("result = %+v", result)
	}
}

func TestLoopUnknownActionFailsClosed(t *testing.T) {
	inference := &fakeInference{turns: []ModelTurn{{Action: "jump"}}}
	loop := NewLoop(LoopOptions{Inference: inference, Tools: &fakeTools{}, Observer: &fakeObserver{}, Objective: "test", MaxSteps: 3, Timeout: 1})
	result, err := loop.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusFailed || !strings.Contains(result.StopReason, "jump") {
		t.Fatalf("result = %+v", result)
	}
}
