package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"trace-browser/backend/internal/transport/protoipc"
)

func TestRpaDesignerFormPickerFieldsetOTPWithGroundingDOM(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for DOM regression")
	}
	frontend, err := filepath.Abs("../frontend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(frontend, "node_modules/jsdom")); err != nil {
		t.Skip("frontend jsdom dependency is required for DOM regression")
	}
	selectorContext := `{"purpose":"form-controls","grounding":{"operationId":"form-pick-test","nodeId":"forms-test","nodeType":"forms","configPath":"/config/formPickerRoot/selector","config":{"formFields":[],"formPickerRoot":{"selector":"","findBy":"cssSelector"}}}}`
	for _, target := range []string{"fieldset", "#launch-code-3"} {
		t.Run(target, func(t *testing.T) {
			input, err := json.Marshal(map[string]any{
				"expression": rpaElementSelectorInjectionScript("list-root", selectorContext),
				"target":     target,
			})
			if err != nil {
				t.Fatal(err)
			}
			script := `const fs=require('fs'),assert=require('assert/strict'),{JSDOM}=require(require.resolve('jsdom',{paths:[process.cwd()]}));
const test=JSON.parse(fs.readFileSync(0,'utf8'));
const html='<form data-target="launch-code.form"><input type="hidden" name="return_to"><fieldset id="code-fields"><legend>Confirm your email address</legend><label>Enter code</label><div>'+Array.from({length:8},(_,i)=>'<label class="sr-only" for="launch-code-'+i+'">Digit '+(i+1)+'</label><input id="launch-code-'+i+'" name="launch_code[]" type="number" inputmode="numeric" maxlength="1" aria-label="Digit '+(i+1)+'">').join('')+'</div><input style="display:none" name="unrendered"></fieldset><button type="submit">Continue</button></form>';
const dom=new JSDOM(html,{runScripts:'outside-only',url:'https://example.test/verify'});
const win=dom.window;
/* jsdom has no layout; supply visible rectangles while retaining CSS visibility checks. */
win.Element.prototype.getBoundingClientRect=function(){return {x:20,y:30,width:40,height:50,top:30,left:20,right:60,bottom:80};};
try {
  win.eval(test.expression);
  win.document.querySelector(test.target).dispatchEvent(new win.MouseEvent('mouseover',{bubbles:true,composed:true}));
  assert.equal(win.document.querySelector('#__lemon-rpa-selector-tip').textContent,'表单控件候选：8 个 · 点击确认');
  assert.equal(win.document.querySelectorAll('.__lemon-rpa-list-root').length,1);
  assert.equal(win.document.querySelectorAll('.__lemon-rpa-list-candidate').length,8);
  const event=new win.MouseEvent('click',{bubbles:true,cancelable:true,composed:true});
  win.document.querySelector(test.target).dispatchEvent(event);
  const result=win.__lemonRpaSelectorResult;
  assert.equal(result.picked,true);
  assert.equal(result.tagName,'fieldset');
  assert.equal(result.listData.mode,'form-controls');
  assert.equal(result.listData.rootSelector,'#code-fields');
  assert.equal(result.listData.controlCount,8);
  assert.equal(result.listData.formControls.length,8);
  assert.equal(event.defaultPrevented,true);
  assert.equal(win.document.querySelectorAll('.__lemon-rpa-list-root').length,1);
  assert.equal(win.document.querySelectorAll('.__lemon-rpa-list-field').length,8);
  assert.equal(win.document.querySelector('#__lemon-rpa-selector-tip').textContent,'已识别 8 个表单控件，请返回 Designer 选择后回填');
  result.listData.formControls.forEach((control,i)=>{
    assert.equal(control.isFormControl,true);
    assert.equal(control.suggestedType,'text-field');
    assert.equal(control.index,i+1);
    assert.equal(control.selector,'#launch-code-'+i);
    assert.equal(win.document.querySelector(control.selector).id,'launch-code-'+i);
    assert.equal(win.document.querySelector('#code-fields').querySelector(control.relativeSelector).id,'launch-code-'+i);
  });
  const emptyRoot=win.document.createElement('fieldset');
  emptyRoot.id='empty-fields';
  win.document.body.appendChild(emptyRoot);
  win.eval(test.expression);
  emptyRoot.dispatchEvent(new win.MouseEvent('mouseover',{bubbles:true,composed:true}));
  assert.equal(win.document.querySelector('#__lemon-rpa-selector-tip').textContent,'表单控件候选：0 个 · 点击确认');
  emptyRoot.dispatchEvent(new win.MouseEvent('click',{bubbles:true,cancelable:true,composed:true}));
  assert.equal(win.__lemonRpaSelectorResult.listData.controlCount,0);
  assert.equal(win.document.querySelector('#__lemon-rpa-selector-tip').textContent,'未识别到可回填的表单控件，请返回 Designer 重新开始列表拾取并点击表单容器或控件');
  process.stdout.write(JSON.stringify(result));
} finally { win.close(); }`
			scriptPath := filepath.Join(t.TempDir(), "form-picker.cjs")
			if err := os.WriteFile(scriptPath, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(node, scriptPath)
			cmd.Dir = frontend
			cmd.Stdin = strings.NewReader(string(input))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("DOM form picker regression failed: %v\n%s", err, output)
			}
			var raw map[string]any
			if err := json.Unmarshal(output, &raw); err != nil {
				t.Fatalf("decode picked DOM payload: %v\n%s", err, output)
			}
			result := collectFormPickerDOMResult(t, raw)
			appendRpaAssistantPickCandidates(result)
			if got := len(anyMapSliceFromAny(result.ListData["formControls"])); got != 8 {
				t.Fatalf("selector result decoding and grounding must retain eight controls, got %d", got)
			}
			if result.ListData["mode"] != "form-controls" || result.ListData["rootSelector"] != "#code-fields" {
				t.Fatalf("form list identity was not preserved: %+v", result.ListData)
			}
			encoded := protoipc.EncodeRpaElementSelectorResult(rpaElementSelectorResultToProto(result))
			wireResult, err := protoipc.DecodeRpaElementSelectorResult(encoded)
			if err != nil {
				t.Fatal(err)
			}
			var wireList map[string]any
			if err := json.Unmarshal([]byte(wireResult.ListDataJSON), &wireList); err != nil {
				t.Fatal(err)
			}
			if wireList["mode"] != "form-controls" || len(anyMapSliceFromAny(wireList["formControls"])) != 8 {
				t.Fatal("form controls were lost in the frontend IPC response")
			}
		})
	}
}

func collectFormPickerDOMResult(t *testing.T, raw map[string]any) *RpaElementSelectorResult {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		consumed := false
		for {
			var command map[string]any
			if err := conn.ReadJSON(&command); err != nil {
				return
			}
			expression := stringFromAny(anyMapFromAny(command["params"])["expression"])
			var value any = map[string]any{"picked": false}
			if strings.Contains(expression, "__lemonRpaSelectorResult =") {
				consumed = true
				value = true
			} else if strings.Contains(expression, "__lemonRpaSelectorResult ||") && !consumed {
				value = raw
			}
			response := map[string]any{"id": command["id"], "result": map[string]any{"result": map[string]any{"value": value}}}
			if err := conn.WriteJSON(response); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	client := cdpPooledWebSocketClient(wsURL)
	defer cdpDropPooledWebSocketClient(wsURL, client)
	session := &rpaDesignerTargetSession{
		SelectorMode: "list-root",
		SelectorTargets: map[string]rpaDesignerSelectorTargetScript{
			"form-page": {TargetID: "form-page", TargetType: "page", URL: "https://example.test/verify", WebSocketURL: wsURL},
		},
	}
	result := rpaDesignerSelectorCollectResult(session)
	if !result.Picked || result.TargetID != "form-page" {
		t.Fatal("CDP collector did not return the selected form container")
	}
	if second := rpaDesignerSelectorCollectResult(session); second.Picked {
		t.Fatal("list picks must be consumed once; later empty polls should preserve frontend state")
	}
	return result
}
