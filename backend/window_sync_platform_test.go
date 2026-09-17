package backend

import "testing"

func TestWindowSyncShowRestoresWithoutOverwritingNormalBounds(t *testing.T) {
	for _, initial := range []string{"normal", "minimized", "maximized", "fullscreen"} {
		t.Run(initial, func(t *testing.T) {
			state, restores, waits := initial, 0, 0
			err := restoreWindowSyncCDPWindow(func(method string, params map[string]any) (map[string]any, error) {
				if method == "Browser.getWindowBounds" {
					return map[string]any{"bounds": map[string]any{"windowState": state, "width": 1920, "height": 1080}}, nil
				}
				bounds := params["bounds"].(map[string]any)
				if len(bounds) != 1 || bounds["windowState"] != "normal" {
					t.Fatalf("show must preserve desktop's saved normal bounds: %v", bounds)
				}
				restores++
				return nil, nil
			}, 7, func() {
				waits++
				if waits == 3 {
					state = "normal"
				}
			})
			if err != nil || state != "normal" {
				t.Fatalf("restore unfinished: state=%s err=%v", state, err)
			}
			if initial == "normal" && (restores != 0 || waits != 0) {
				t.Fatal("already visible window should remain unchanged")
			}
			if initial != "normal" && (restores != 1 || waits != 3) {
				t.Fatalf("restore=%d waits=%d", restores, waits)
			}
		})
	}
}
