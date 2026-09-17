package backend

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWindowSyncSlowFollowerDoesNotBlockHealthySequence(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var presses atomic.Int32
	slowPort, _, slow := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Input.dispatchMouseEvent" && command["params"].(map[string]any)["type"] == "mousePressed" && presses.Add(1) == 1 {
			close(entered)
			<-release
		}
		return false
	})
	fastPort, _, fast := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, slowPort, fastPort)
	defer func() { close(release); waitWindowSyncFollowers(t, app) }()
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseDown", TargetIndex: 0, Button: "left", Buttons: 1})
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("slow follower did not receive press")
	}
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseMove", TargetIndex: 0, Button: "left", Buttons: 1, X: 40, Y: 40})
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseUp", TargetIndex: 0, Button: "left", X: 40, Y: 40})
	for _, want := range []string{"mousePressed", "mouseMoved", "mouseReleased"} {
		if got := syncRegressionCommand(t, fast)["params"].(map[string]any)["type"]; got != want {
			t.Fatalf("healthy follower order: want %s got %v", want, got)
		}
	}
	if len(slow) != 1 {
		t.Fatal("slow follower's events overtook its press")
	}
}

func TestWindowSyncSlowTabMutationDoesNotBlockOtherFollowers(t *testing.T) {
	masterPort, _, _ := syncRegressionCDP(t, nil)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	slowPort, _, _ := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Target.activateTarget" {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		}
		return false
	})
	fastPort, _, fast := syncRegressionCDP(t, nil)
	app := syncRegressionApp(t, slowPort, fastPort)
	defer func() { close(release); waitWindowSyncFollowers(t, app) }()
	app.syncWindowSyncTabs(1, masterPort)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("slow tab activation did not begin")
	}
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyDown", TargetIndex: 0, Key: "a", Code: "KeyA"})
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyUp", TargetIndex: 0, Key: "a", Code: "KeyA"})
	for _, want := range []string{"keyDown", "keyUp"} {
		for {
			command := syncRegressionCommand(t, fast)
			if command["method"] != "Input.dispatchKeyEvent" {
				continue
			}
			if got := command["params"].(map[string]any)["type"]; got != want {
				t.Fatalf("key order: want %s got %v", want, got)
			}
			break
		}
	}
}

func TestWindowSyncPauseDiscardsQueuedInputAndReleasesPressedButtons(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var presses atomic.Int32
	port, _, commands := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Input.dispatchMouseEvent" && command["params"].(map[string]any)["type"] == "mousePressed" && presses.Add(1) == 1 {
			close(entered)
			<-release
		}
		return false
	})
	app := syncRegressionApp(t, port)
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "mouseDown", TargetIndex: 0, Button: "left", Buttons: 1})
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("press did not begin")
	}
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyDown", TargetIndex: 0, Key: "a", Code: "KeyA"})
	app.WindowSyncPause()
	app.WindowSyncResume()
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyDown", TargetIndex: 0, Key: "b", Code: "KeyB"})
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyUp", TargetIndex: 0, Key: "b", Code: "KeyB"})
	close(release)
	waitWindowSyncFollowers(t, app)
	for _, want := range []string{"mousePressed", "mouseReleased", "keyDown", "keyUp"} {
		params := syncRegressionCommand(t, commands)["params"].(map[string]any)
		if params["type"] != want || params["key"] == "a" {
			t.Fatalf("stale press or missing cleanup: %v", params)
		}
	}
	if len(commands) != 0 {
		t.Fatal("old queued input replayed")
	}
}

func TestWindowSyncBacklogIsBoundedAndPausesExplicitly(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var presses atomic.Int32
	port, _, _ := syncRegressionCDP(t, func(command map[string]any) bool {
		if command["method"] == "Input.dispatchKeyEvent" && command["params"].(map[string]any)["type"] == "keyDown" && presses.Add(1) == 1 {
			close(entered)
			<-release
		}
		return false
	})
	app := syncRegressionApp(t, port)
	defer func() { close(release); waitWindowSyncFollowers(t, app) }()
	app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyDown", TargetIndex: 0, Key: "a", Code: "KeyA"})
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("slow press did not begin")
	}
	for i := 0; i <= windowSyncFollowerQueueLimit; i++ {
		app.dispatchOrThrottleWindowSyncEvent(1, windowSyncEvent{Type: "keyDown", TargetIndex: 0, Key: "b", Code: "KeyB"})
	}
	state := app.windowSyncGetState(false)
	if !state.Paused || !strings.Contains(state.Windows[1].SyncError, "响应过慢") {
		t.Fatalf("overflow not surfaced: %+v", state)
	}
	app.windowSyncFollowerMu.Lock()
	defer app.windowSyncFollowerMu.Unlock()
	for _, follower := range app.windowSyncFollowers {
		if len(follower.pending) != 0 {
			t.Fatal("backlog retained after pause")
		}
	}
}

func TestWindowSyncKeyboardParametersAcrossPlatforms(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		for _, event := range []windowSyncEvent{
			{Key: "a", Code: "KeyA", Modifiers: 4},
			{Key: "Meta", Code: "MetaLeft", Modifiers: 4},
			{Key: " ", Code: "Space"},
		} {
			params := windowSyncKeyParams(event, goos)
			_, native := params["nativeVirtualKeyCode"]
			if native != (goos == "windows") || params["modifiers"] != event.Modifiers || params["key"] != event.Key {
				t.Fatalf("%s key semantics: %v", goos, params)
			}
			if params["windowsVirtualKeyCode"] == 0 {
				t.Fatalf("missing key mapping: %v", event)
			}
		}
	}
}

func TestWindowSyncSpaceKeyPreservesText(t *testing.T) {
	_, ws, commands := syncRegressionCDP(t, nil)
	if err := dispatchWindowSyncEventToTarget(ws, windowSyncEvent{Type: "keyDown", Key: " ", Code: "Space", Text: " "}); err != nil {
		t.Fatal(err)
	}
	params := syncRegressionCommand(t, commands)["params"].(map[string]any)
	if params["text"] != " " || params["windowsVirtualKeyCode"] != float64(32) {
		t.Fatalf("space was discarded: %v", params)
	}
}
