package grounding

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (clock *testClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	return clock.now
}

func (clock *testClock) Advance(duration time.Duration) {
	clock.mu.Lock()
	clock.now = clock.now.Add(duration)
	clock.mu.Unlock()
}

func sequenceIDs() IDGenerator {
	var mu sync.Mutex
	sequence := 0
	return func(prefix string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		sequence++
		return fmt.Sprintf("%s-%03d", prefix, sequence), nil
	}
}

type queuedCollector struct {
	mu    sync.Mutex
	pages []CollectedPage
}

func (collector *queuedCollector) Collect(ctx context.Context, _ CaptureRequest) (CollectedPage, error) {
	if err := ctx.Err(); err != nil {
		return CollectedPage{}, err
	}
	collector.mu.Lock()
	defer collector.mu.Unlock()
	if len(collector.pages) == 0 {
		return CollectedPage{}, fmt.Errorf("no queued page")
	}
	page := collector.pages[0]
	if len(collector.pages) > 1 {
		collector.pages = collector.pages[1:]
	}
	return page, nil
}

func (collector *queuedCollector) OpenDestination(_ context.Context, req DestinationRequest) (DestinationLease, error) {
	return DestinationLease{ProfileID: req.ProfileID, TargetID: "target-1"}, nil
}

func (collector *queuedCollector) CloseDestination(context.Context, DestinationLease) error {
	return nil
}

func samplePage(name, selector string) CollectedPage {
	return CollectedPage{
		ProfileID: "profile-1", TargetID: "target-1", URL: "https://example.test/products/42?token=secret#details",
		Title: "Products", TextSummary: "Choose product", FrameTree: []PathSegment{},
		Viewport: &Viewport{Width: 1280, Height: 720, DeviceScaleFactor: 1},
		Elements: []CollectedElement{{
			Tag: "button", Role: "button", Name: name,
			State: map[string]any{"disabled": false}, Attributes: map[string]string{"data-testid": "buy-button", "value": "must-not-survive"},
			SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: selector, Score: 1, Stability: "high", MatchCount: 1}},
			FramePath:          []PathSegment{}, ShadowPath: []PathSegment{}, CoarsePath: "main > button",
			BoundingRect: &Rect{X: 10, Y: 20, Width: 100, Height: 30}, SelectorAction: map[string]any{"actionHint": "click"},
		}},
	}
}

func newTestService(t *testing.T, collector Collector) *Service {
	t.Helper()
	clock := &testClock{now: time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)}
	return NewService(collector, WithClock(clock), WithIDGenerator(sequenceIDs()))
}
