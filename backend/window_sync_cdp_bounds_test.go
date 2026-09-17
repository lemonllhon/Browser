package backend

import (
	"errors"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"trace-browser/backend/internal/platform"
)

func TestWindowSyncCDPRestoresAsynchronouslyBeforeResize(t *testing.T) {
	for _, initial := range []string{"minimized", "maximized", "fullscreen", "normal"} {
		t.Run(initial, func(t *testing.T) {
			state, waits, restores, resizes := initial, 0, 0, 0
			err := restoreAndSetWindowSyncCDPBounds(func(method string, params map[string]any) (map[string]any, error) {
				if method == "Browser.getWindowBounds" {
					return map[string]any{"bounds": map[string]any{"windowState": state}}, nil
				}
				bounds := params["bounds"].(map[string]any)
				if _, ok := bounds["windowState"]; ok {
					if len(bounds) != 1 {
						t.Fatal("restore mixed with resize")
					}
					restores++
				} else {
					if state != "normal" {
						t.Fatal("resize before animation finished")
					}
					if bounds["width"] != 800 {
						t.Fatalf("wrong dimensions: %v", bounds)
					}
					resizes++
				}
				return nil, nil
			}, 7, workAreaRect{Width: 800, Height: 600}, func() {
				waits++
				if waits == 5 {
					state = "normal"
				}
			})
			if err != nil || resizes != 1 {
				t.Fatalf("resize=%d err=%v", resizes, err)
			}
			if initial == "normal" && (waits != 0 || restores != 0) {
				t.Fatal("unnecessary restore")
			}
			if initial != "normal" && (waits != 5 || restores != 1) {
				t.Fatal("restore did not wait")
			}
		})
	}
}

func TestWindowSyncCDPDoesNotResizeWhenRestoreIsBlocked(t *testing.T) {
	resizes, waits := 0, 0
	err := restoreAndSetWindowSyncCDPBounds(func(method string, params map[string]any) (map[string]any, error) {
		if method == "Browser.getWindowBounds" {
			return map[string]any{"bounds": map[string]any{"windowState": "fullscreen"}}, nil
		}
		if _, ok := params["bounds"].(map[string]any)["width"]; ok {
			resizes++
		}
		return nil, nil
	}, 7, workAreaRect{Width: 800, Height: 600}, func() { waits++ })
	if err == nil || resizes != 0 || waits != 40 {
		t.Fatalf("resize=%d waits=%d err=%v", resizes, waits, err)
	}
	want := errors.New("disconnected")
	err = restoreAndSetWindowSyncCDPBounds(func(string, map[string]any) (map[string]any, error) { return nil, want }, 7, workAreaRect{}, func() { t.Fatal("wait after transport failure") })
	if !errors.Is(err, want) {
		t.Fatalf("lost error: %v", err)
	}
}

func TestWindowSyncBoundsWaitsForStableDesktopGeometry(t *testing.T) {
	want := workAreaRect{Left: -1200, Top: 25, Width: 800, Height: 600}
	reads, sets := 0, 0
	err := applyAndVerifyWindowSyncBounds(want, func() error { sets++; return nil }, func() (workAreaRect, error) {
		reads++
		// An intermediate matching frame must not pass an ongoing WM animation.
		if reads == 2 {
			return workAreaRect{Width: 1200, Height: 900}, nil
		}
		return want, nil
	}, 0)
	if err != nil || sets != 1 || reads != 4 {
		t.Fatalf("reads=%d sets=%d err=%v", reads, sets, err)
	}
}

func TestWindowSyncDoesNotInventMonitorWhenWailsHasNoScreens(t *testing.T) {
	app := &App{}
	app.useRuntime(platform.NewWails3Runtime(&application.App{Screen: &application.ScreenManager{}}, nil))
	if areas := app.windowSyncAllWorkAreas(); len(areas) != 0 {
		t.Fatalf("invented monitors: %v", areas)
	}
	rects := app.calculateWindowSyncLayoutRectsForSettings(WindowSyncLayoutSettings{Scope: "all-screens"}, []WindowSyncCandidate{{ProfileId: "a"}})
	if len(rects) != 0 {
		t.Fatalf("invented placement: %v", rects)
	}
}
