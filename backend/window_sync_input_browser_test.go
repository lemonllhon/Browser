package backend

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Opt in with WINDOW_SYNC_TEST_CHROME pointing to a Chromium executable.
// Each process uses a temporary profile; no existing browser is attached.
func startWindowSyncTestBrowser(t *testing.T) (int, string) {
	t.Helper()
	executable := os.Getenv("WINDOW_SYNC_TEST_CHROME")
	if executable == "" {
		t.Skip("set WINDOW_SYNC_TEST_CHROME to run real browser input regression tests")
	}
	dir := t.TempDir()
	cmd := exec.Command(executable, "--headless=new", "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--remote-debugging-port=0", "--user-data-dir="+dir, "about:blank")
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var port int
	waitWindowSyncBrowser(t, func() bool {
		data, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort"))
		if err != nil {
			return false
		}
		port, _ = strconv.Atoi(strings.Split(string(data), "\n")[0])
		return port > 0
	})
	targets, err := pageWebSocketTargets(port)
	if err != nil {
		t.Fatal(err)
	}
	return port, targets[0].WebSocketURL
}

func waitWindowSyncBrowser(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("browser state did not converge")
}

func TestWindowSyncBrowserInputAcrossDifferentLayouts(t *testing.T) {
	masterPort, masterWS := startWindowSyncTestBrowser(t)
	followerPort, followerWS := startWindowSyncTestBrowser(t)
	secondPort, secondWS := startWindowSyncTestBrowser(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<input id="unrelated" value="keep"><div style="height:300px"></div><input id="query" value=""><input name="search.term"><textarea></textarea><div id="shadow:host"></div><script>document.getElementById("shadow:host").attachShadow({mode:"open"}).innerHTML='<input id="inner">';window.changes=[];for(const type of ['input','compositionstart','compositionupdate','compositionend']) document.addEventListener(type,e=>changes.push({type,composing:e.isComposing,trusted:e.isTrusted,id:e.target.id,value:e.target.value}));</script>`)
	}))
	t.Cleanup(server.Close)
	call := func(ws, method string, params map[string]any) map[string]any {
		t.Helper()
		result, err := cdpCallWebSocketOnce(ws, method, params)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	evaluate := func(ws, expression string) map[string]any {
		return call(ws, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true})
	}
	for _, ws := range []string{masterWS, followerWS, secondWS} {
		call(ws, "Page.navigate", map[string]any{"url": server.URL})
		waitWindowSyncBrowser(t, func() bool { ok, _ := cdpEvaluateBool(ws, `!!document.querySelector('#query')`); return ok })
	}
	for _, port := range []int{masterPort, followerPort, secondPort} {
		invalidatePageWebSocketTargets(port)
	}
	// Reproduce the screenshot: the same coordinates hit different elements.
	evaluate(followerWS, `document.querySelector('div').style.height='10px'; document.querySelector('#unrelated').focus()`)
	evaluate(secondWS, `document.querySelector('div').style.height='600px'`)
	app := syncRegressionApp(t, followerPort, secondPort)
	app.windowSyncState.Windows[0].DebugPort = masterPort
	targets, err := pageWebSocketTargets(masterPort)
	if err != nil {
		t.Fatal(err)
	}
	cancel, localCancel := make(chan struct{}), make(chan struct{})
	listenerDone := make(chan error, 1)
	go func() { listenerDone <- app.listenWindowSyncTarget(1, cancel, localCancel, targets[0]) }()
	t.Cleanup(func() { close(cancel); <-listenerDone })
	waitWindowSyncBrowser(t, func() bool {
		ok, _ := cdpEvaluateBool(masterWS, `window.__traceWindowSyncInstalled === true`)
		return ok
	})
	evaluate(masterWS, `document.querySelector('#query').focus()`)
	typeKey := func(key, code string) {
		call(masterWS, "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": key, "code": code, "text": key})
		call(masterWS, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key, "code": code})
	}
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		for _, ws := range []string{masterWS, followerWS, secondWS} {
			result, err := cdpCallWebSocketOnce(ws, "Runtime.evaluate", map[string]any{"expression": `JSON.stringify({value:document.querySelector('#query').value,start:document.querySelector('#query').selectionStart,changes:window.changes})`, "returnByValue": true})
			t.Logf("browser diagnostics: %v %v", result, err)
		}
		t.Logf("sync state: %+v", app.windowSyncGetState(false).Windows)
	})
	assertInput := func(value string, start int) {
		t.Helper()
		expression := fmt.Sprintf(`document.querySelector('#query').value === %q && document.querySelector('#query').selectionStart === %d && document.querySelector('#unrelated').value === 'keep'`, value, start)
		for _, ws := range []string{followerWS, secondWS} {
			waitWindowSyncBrowser(t, func() bool { ok, _ := cdpEvaluateBool(ws, expression); return ok })
		}
	}
	typeKey("a", "KeyA")
	typeKey("b", "KeyB")
	assertInput("ab", 2)
	// Replace a selection and continue typing in the middle of the field.
	evaluate(masterWS, `document.querySelector('#query').setSelectionRange(0,1)`)
	call(masterWS, "Input.insertText", map[string]any{"text": "中文🪟"})
	assertInput("中文🪟b", 4)
	typeKey("c", "KeyC")
	assertInput("中文🪟cb", 5)
	// Clear the input: an empty value and caret offset zero are meaningful.
	evaluate(masterWS, `document.querySelector('#query').select()`)
	call(masterWS, "Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Backspace", "code": "Backspace", "windowsVirtualKeyCode": 8})
	call(masterWS, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Backspace", "code": "Backspace", "windowsVirtualKeyCode": 8})
	assertInput("", 0)
	// Use the browser's IME path, not synthetic DOM events.
	call(masterWS, "Input.imeSetComposition", map[string]any{"text": "输入法", "selectionStart": 3, "selectionEnd": 3})
	call(masterWS, "Input.insertText", map[string]any{"text": "输入法"})
	assertInput("输入法", 3)
	// Check the selectors produced by capture, including escaped names and hosts.
	for _, control := range []struct{ name, expression string }{
		{"named input", `document.querySelector('input[name="search.term"]')`},
		{"unnamed textarea", `document.querySelector('textarea')`},
		{"shadow input", `document.getElementById('shadow:host').shadowRoot.querySelector('input')`},
	} {
		t.Run(control.name, func(t *testing.T) {
			evaluate(masterWS, control.expression+".focus()")
			call(masterWS, "Input.insertText", map[string]any{"text": "同步🪟"})
			for _, ws := range []string{followerWS, secondWS} {
				expression := control.expression + `.value === '同步🪟' && ` + control.expression + `.selectionStart === 4`
				waitWindowSyncBrowser(t, func() bool { ok, _ := cdpEvaluateBool(ws, expression); return ok })
			}
		})
	}
}
