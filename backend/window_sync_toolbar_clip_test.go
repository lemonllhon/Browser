package backend

import (
	"context"
	"testing"
	"trace-browser/backend/internal/transport/protoipc"
)

type clippingToolbarAdapter struct {
	countingWindowSyncToolbarAdapter
	clipWidth, clipHeight int
	resizeCalls           int
	readyCalls            int
}

func (a *clippingToolbarAdapter) SetClip(width, height int) error {
	a.clipWidth, a.clipHeight = width, height
	return nil
}
func (a *clippingToolbarAdapter) Ready() error { a.readyCalls++; return nil }

func (a *clippingToolbarAdapter) SetSize(width, height int) error { a.resizeCalls++; return nil }

func TestWindowSyncToolbarClipDoesNotResizeHost(t *testing.T) {
	adapter := &clippingToolbarAdapter{}
	app := &App{windowSyncToolbarAdapter: adapter}
	for _, request := range []protoipc.WindowSyncToolbarResizeRequest{
		{Width: 880, Height: 440},
		{ClipWidth: 300, ClipHeight: 44},
		{ClipWidth: 533, ClipHeight: 217},
		{ClipWidth: 880, ClipHeight: 440},
	} {
		_, err := app.handleProtoWindowSyncToolbarResize(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeWindowSyncToolbarResizeRequest(request)})
		if err != nil {
			t.Fatal(err)
		}
	}
	if adapter.resizeCalls != 1 || adapter.clipWidth != 880 || adapter.clipHeight != 440 {
		t.Fatalf("shape updates resized the host: %+v", adapter)
	}
	for _, size := range [][2]int{{0, 44}, {300, 0}, {-1, 44}, {901, 44}, {300, 561}} {
		if app.WindowSyncToolbarSetClip(size[0], size[1]) == nil {
			t.Errorf("accepted invalid clipping size %v", size)
		}
	}
	if adapter.clipWidth != 880 || adapter.clipHeight != 440 {
		t.Fatal("invalid shape mutated toolbar")
	}
}

func TestWindowSyncToolbarShowsOnlyAfterPaintedBounds(t *testing.T) {
	adapter := &clippingToolbarAdapter{}
	app := &App{windowSyncToolbarAdapter: adapter}
	for _, req := range []protoipc.WindowSyncToolbarResizeRequest{{Width: 300, Height: 44}, {ClipWidth: 300, ClipHeight: 44}, {ClipWidth: -1, ClipHeight: 44, Ready: true}} {
		app.handleProtoWindowSyncToolbarResize(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeWindowSyncToolbarResizeRequest(req)})
	}
	if adapter.readyCalls != 0 {
		t.Fatal("showed toolbar before valid paint acknowledgement")
	}
	req := protoipc.WindowSyncToolbarResizeRequest{ClipWidth: 300, ClipHeight: 44, Ready: true}
	_, err := app.handleProtoWindowSyncToolbarResize(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeWindowSyncToolbarResizeRequest(req)})
	if err != nil || adapter.readyCalls != 1 || adapter.clipWidth != 300 {
		t.Fatalf("paint handshake lost: %+v, err=%v", adapter, err)
	}
}
