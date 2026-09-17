package backend

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func syncRegressionCDP(t *testing.T, fail func(map[string]any) bool) (int, string, chan map[string]any) {
	t.Helper()
	commands := make(chan map[string]any, 100)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws := "ws" + strings.TrimPrefix(server.URL, "http")
		if r.URL.Path == "/json" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `[{"id":"a","type":"page","url":"https://a.test","webSocketDebuggerUrl":%q},{"id":"b","type":"page","url":"https://b.test","webSocketDebuggerUrl":%q}]`, ws+"/a", ws+"/b")
			return
		}
		if r.URL.Path == "/json/version" {
			json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": ws + "/browser"})
			return
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var command map[string]any
			if conn.ReadJSON(&command) != nil {
				return
			}
			command["targetPath"] = r.URL.Path
			commands <- command
			response := map[string]any{"id": command["id"], "result": map[string]any{"result": map[string]any{"value": true}}}
			if fail != nil && fail(command) {
				delete(response, "result")
				response["error"] = map[string]any{"code": -32000, "message": "temporary test failure"}
			}
			if conn.WriteJSON(response) != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	return server.Listener.Addr().(*net.TCPAddr).Port, "ws" + strings.TrimPrefix(server.URL, "http") + "/a", commands
}

func syncRegressionCommand(t *testing.T, commands <-chan map[string]any) map[string]any {
	t.Helper()
	select {
	case command := <-commands:
		return command
	case <-time.After(2 * time.Second):
		t.Fatal("missing CDP command")
		return nil
	}
}

func syncRegressionApp(t *testing.T, ports ...int) *App {
	t.Helper()
	ids := []string{"master"}
	for index := range ports {
		ids = append(ids, fmt.Sprintf("follower-%d", index))
	}
	state := testWindowSyncState(ids, "master")
	for index, port := range ports {
		state.Windows[index+1].DebugPort = port
	}
	app := &App{windowSyncState: state, windowSyncSeq: 1, windowSyncToolbarAdapter: &countingWindowSyncToolbarAdapter{}}
	t.Cleanup(func() {
		app.windowSyncMu.Lock()
		app.windowSyncState = nil
		app.stopWindowSyncListenerLocked()
		app.windowSyncMu.Unlock()
		waitWindowSyncFollowers(t, app)
		app.cancelDebouncedWindowSyncStateEmit()
		app.cancelDebouncedWindowSyncToolbar()
	})
	return app
}

func TestWindowSyncMissingTargetDoesNotBroadcast(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, nil)
	err := dispatchWindowSyncEvent(port, windowSyncEvent{Type: "mouseDown", TargetIndex: 7, TargetUrl: "https://missing.test", X: 40, Y: 40})
	if err == nil {
		t.Fatal("expected a missing-target error")
	}
	if len(commands) != 0 {
		t.Fatal("input leaked to unrelated tabs")
	}
}

func TestWindowSyncInputFailureIsNotReplayed(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, func(command map[string]any) bool { return command["method"] == "Input.dispatchMouseEvent" })
	err := dispatchWindowSyncEvent(port, windowSyncEvent{Type: "mouseDown", TargetIndex: 0})
	if err == nil {
		t.Fatal("expected CDP failure")
	}
	if len(commands) != 1 {
		t.Fatalf("an ambiguous input must be attempted once, got %d", len(commands))
	}
}

func TestWindowSyncFlushesDragBeforeMouseRelease(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, port)
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseDown", TargetIndex: 0, Buttons: 1})
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseMove", TargetIndex: 0, X: 40, Y: 40, Buttons: 1})
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseUp", TargetIndex: 0, X: 40, Y: 40})
	for _, want := range []string{"mousePressed", "mouseMoved", "mouseReleased"} {
		got := syncRegressionCommand(t, commands)["params"].(map[string]any)["type"]
		if got != want {
			t.Fatalf("expected %s, got %v", want, got)
		}
	}
}

func TestWindowSyncRetiredTimerCannotFlushNewMotion(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, port)
	event := windowSyncEvent{Type: "mouseMove", TargetIndex: 0, X: 10, Buttons: 1}
	key := windowSyncEventThrottleKey(event)
	old := &windowSyncPendingEvent{Seq: 1, Event: event}
	event.X = 30
	current := &windowSyncPendingEvent{Seq: 1, Event: event}
	app.windowSyncThrottleTimers = map[string]*windowSyncPendingEvent{key: current}
	app.flushWindowSyncThrottledEvent(key, old)
	if len(commands) != 0 {
		t.Fatal("retired timer flushed a new event")
	}
	app.flushWindowSyncThrottledEvent(key, current)
	if got := syncRegressionCommand(t, commands)["params"].(map[string]any)["x"]; got != float64(30) {
		t.Fatalf("unexpected x: %v", got)
	}
}

func TestWindowSyncDoubleClickCountReachesCDP(t *testing.T) {
	_, ws, commands := syncRegressionCDP(t, nil)
	for _, kind := range []string{"mouseDown", "mouseUp"} {
		if err := dispatchWindowSyncEventToTarget(ws, windowSyncEvent{Type: kind, ClickCount: 2}); err != nil {
			t.Fatal(err)
		}
		if got := syncRegressionCommand(t, commands)["params"].(map[string]any)["clickCount"]; got != float64(2) {
			t.Fatalf("double click downgraded: %v", got)
		}
	}
}

func TestWindowSyncCooldownStillAllowsButtonRelease(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, port)
	app.markWindowSyncDispatchFailure(port)
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseUp", TargetIndex: 0})
	if got := syncRegressionCommand(t, commands)["params"].(map[string]any)["type"]; got != "mouseReleased" {
		t.Fatalf("release lost during failure cooldown: %v", got)
	}
}

func TestWindowSyncMasterPollingDoesNotBlockInput(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	masterPort, _, _ := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Runtime.evaluate" {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		}
		return false
	})
	port, _, commands := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, port)
	finished := make(chan struct{})
	go func() {
		app.syncWindowSyncTabs(1, masterPort)
		close(finished)
	}()
	defer func() {
		close(release)
		<-finished
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("master poll did not begin")
	}
	inputDone := make(chan struct{})
	go func() {
		app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseUp", TargetIndex: 0})
		close(inputDone)
	}()
	select {
	case <-inputDone:
	case <-time.After(2 * time.Second):
		t.Fatal("read-only master polling blocked input dispatch")
	}
	if got := syncRegressionCommand(t, commands)["params"].(map[string]any)["type"]; got != "mouseReleased" {
		t.Fatalf("expected immediate release, got %v", got)
	}
}

func TestWindowSyncRetriesOnlyFailedFollowerTabs(t *testing.T) {
	masterPort, _, _ := syncRegressionCDP(t, nil)
	var failedActivations, goodActivations atomic.Int32
	badPort, _, _ := syncRegressionCDP(t, func(command map[string]any) bool {
		return command["method"] == "Target.activateTarget" && failedActivations.Add(1) == 1
	})
	goodPort, _, _ := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Target.activateTarget" {
			goodActivations.Add(1)
		}
		return false
	})
	app := syncRegressionApp(t, badPort, goodPort)
	app.syncWindowSyncTabs(1, masterPort)
	waitWindowSyncFollowers(t, app)
	if failedActivations.Load() != 1 || goodActivations.Load() != 1 {
		t.Fatal("initial tab synchronization did not finish")
	}
	app.syncWindowSyncTabs(1, masterPort)
	waitWindowSyncFollowers(t, app)
	if failedActivations.Load() != 2 || goodActivations.Load() != 1 {
		t.Fatalf("bad retry counts: failed=%d healthy=%d", failedActivations.Load(), goodActivations.Load())
	}
}

func waitWindowSyncFollowers(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		app.windowSyncFollowerMu.Lock()
		busy := false
		for _, follower := range app.windowSyncFollowers {
			busy = busy || follower.running || len(follower.pending) > 0
		}
		app.windowSyncFollowerMu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("follower work did not finish")
}

func TestWindowSyncDeliveryStatusIsSessionScoped(t *testing.T) {
	app := syncRegressionApp(t, 9001)
	app.recordWindowSyncDispatchResult("old-session", "follower-0", fmt.Errorf("old failure"))
	if app.windowSyncState.Windows[1].SyncError != "" {
		t.Fatal("old session contaminated new state")
	}
	app.recordWindowSyncDispatchResult("test-session", "follower-0", fmt.Errorf("missing tab"))
	if app.windowSyncState.Windows[1].SyncError != "missing tab" {
		t.Fatal("failure not surfaced")
	}
	app.recordWindowSyncDispatchResult("test-session", "follower-0", nil)
	item := app.windowSyncState.Windows[1]
	if item.SyncError != "" || item.LastSyncedAt == "" {
		t.Fatalf("recovery not recorded: %#v", item)
	}
	oldEpoch := app.windowSyncInputEpoch
	app.windowSyncInputEpoch++
	app.recordWindowSyncDispatchResult("test-session", "follower-0", fmt.Errorf("paused due to backlog"))
	app.recordWindowSyncDispatchResultForEpoch("test-session", "follower-0", nil, &oldEpoch)
	if app.windowSyncState.Windows[1].SyncError != "paused due to backlog" {
		t.Fatal("in-flight success erased the newer pause error")
	}
}
