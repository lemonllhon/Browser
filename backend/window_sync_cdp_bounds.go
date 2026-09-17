package backend

import "fmt"

// Fullscreen/zoom restoration is asynchronous on macOS and Linux window
// managers. Do not submit dimensions until Chromium reports a normal window.
func restoreAndSetWindowSyncCDPBounds(call func(string, map[string]any) (map[string]any, error), windowID int, rect workAreaRect, wait func()) error {
	if err := restoreWindowSyncCDPWindow(call, windowID, wait); err != nil {
		return err
	}
	_, err := call("Browser.setWindowBounds", map[string]any{"windowId": windowID, "bounds": windowSyncBoundsPayload(rect)})
	return err
}

func restoreWindowSyncCDPWindow(call func(string, map[string]any) (map[string]any, error), windowID int, wait func()) error {
	readState := func() (string, error) {
		info, err := call("Browser.getWindowBounds", map[string]any{"windowId": windowID})
		if err != nil {
			return "", err
		}
		bounds, _ := info["bounds"].(map[string]any)
		state, _ := bounds["windowState"].(string)
		if state == "" {
			return "", fmt.Errorf("无法读取浏览器窗口状态")
		}
		return state, nil
	}
	state, err := readState()
	if err != nil {
		return err
	}
	if state != "normal" {
		if _, err = call("Browser.setWindowBounds", map[string]any{"windowId": windowID, "bounds": map[string]any{"windowState": "normal"}}); err != nil {
			return err
		}
		for poll := 0; poll < 40; poll++ {
			wait()
			state, err = readState()
			if err != nil {
				return err
			}
			if state == "normal" {
				break
			}
		}
		if state != "normal" {
			return fmt.Errorf("窗口未能退出%s状态，请恢复普通窗口后重试排布", state)
		}
	}
	return nil
}
