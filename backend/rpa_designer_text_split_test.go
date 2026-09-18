package backend

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"trace-browser/backend/internal/transport/protoipc"
)

func TestRpaDesignerTextSplitModes(t *testing.T) {
	cases := []struct {
		name   string
		config map[string]any
		want   []string
	}{
		{"otp", map[string]any{"text": "01234567"}, []string{"0", "1", "2", "3", "4", "5", "6", "7"}},
		{"unicode", map[string]any{"text": "中😀文"}, []string{"中", "😀", "文"}},
		{"chunks", map[string]any{"text": "0011223", "mode": "fixed-length", "chunkSize": 2}, []string{"00", "11", "22", "3"}},
		{"delimiter", map[string]any{"text": "a|| b ||||c", "mode": "delimiter", "separator": "||", "trimItems": true}, []string{"a", "b", "c"}},
		{"empty items", map[string]any{"text": ",a,", "mode": "delimiter", "separator": ",", "omitEmpty": false}, []string{"", "a", ""}},
		{"space delimiter", map[string]any{"text": "a b", "mode": "delimiter", "separator": " "}, []string{"a", "b"}},
		{"lines", map[string]any{"text": "a\r\nb\rc\n", "mode": "lines"}, []string{"a", "b", "c"}},
		{"spaces", map[string]any{"text": " a\t b\n中　文 ", "mode": "whitespace"}, []string{"a", "b", "中", "文"}},
		{"regex split", map[string]any{"text": "a, b;c", "mode": "regex-split", "pattern": `([,;\s]+)`}, []string{"a", "b", "c"}},
		{"regex matches", map[string]any{"text": "A012 B345", "mode": "regex-match", "pattern": `\d+`}, []string{"012", "345"}},
		{"capture", map[string]any{"text": "a=01\nA=23", "mode": "regex-match", "pattern": `^a=(\d+)`, "regexFlags": "im", "captureGroup": 1}, []string{"01", "23"}},
		{"no match", map[string]any{"text": "abc", "mode": "regex-match", "pattern": `\d+`}, []string{}},
		{"empty", map[string]any{"text": ""}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rpaDesignerSplitText(context.Background(), tc.config)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("split got %v, %v; want %v", got, err, tc.want)
			}
			data, _ := json.Marshal(tc.config)
			payload, rpcErr := (&App{}).handleProtoRpaDesignerTextSplitPreview(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaDesignerTextSplitPreviewRequest(protoipc.RpaDesignerTextSplitPreviewRequest{ConfigJSON: string(data)})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			response, err := protoipc.DecodeRpaDesignerJSONResponse(payload)
			if err != nil {
				t.Fatal(err)
			}
			var preview struct {
				Items []string `json:"items"`
				Count int      `json:"count"`
			}
			if err := json.Unmarshal([]byte(response.ResultJSON), &preview); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(preview.Items, got) || preview.Count != len(got) {
				t.Fatalf("preview differs from execution: %+v", preview)
			}
		})
	}
}

func TestRpaDesignerTextSplitErrors(t *testing.T) {
	for _, config := range []map[string]any{
		{"text": "a", "mode": "unknown"},
		{"text": "a", "mode": "regex-split", "pattern": "["},
		{"text": "a", "mode": "regex-match", "pattern": "(?<=a)b"},
		{"text": "a", "mode": "regex-match", "pattern": "a", "captureGroup": 1},
		{"text": "a", "mode": "regex-match", "pattern": "a", "regexFlags": "g"},
		{"text": "abc", "mode": "fixed-length", "chunkSize": 0},
		{"text": "a", "mode": "delimiter", "separator": ""},
		{"text": "abc", "maxItems": 2},
		{"text": []any{"a"}},
		{"text": strings.Repeat("a", 1024*1024+1)},
	} {
		if _, err := rpaDesignerSplitText(context.Background(), config); err == nil {
			t.Fatalf("invalid split config was accepted: mode %v", config["mode"])
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := rpaDesignerSplitText(ctx, map[string]any{"text": "abc"}); err != context.Canceled {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestRpaDesignerTextSplitOutputFeedsFormsAndArrayReferences(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]any{"emailCode": "01234567"}, LastOutput: map[string]any{}}
	out, err := defaultRpaDesignerRunnerRegistry().execute(&App{}, context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{Type: "text-split", Config: map[string]any{"text": "{{variables.emailCode}}", "variableName": "codeDigits"}}, runCtx)
	if err != nil {
		t.Fatal(err)
	}
	rpaDesignerApplyNodeOutput(runCtx, out, "success")
	fromVariable, err := rpaDesignerRunTextSplit(context.Background(), map[string]any{"inputSource": "variable", "inputVariableName": "emailCode", "variableName": "otherDigits"}, runCtx)
	if err != nil || !reflect.DeepEqual(fromVariable["items"], out["items"]) {
		t.Fatalf("variable input differs from template input: %v", err)
	}
	for _, restored := range []bool{false, true} {
		if restored {
			data, _ := json.Marshal(runCtx.Variables)
			if err := json.Unmarshal(data, &runCtx.Variables); err != nil {
				t.Fatal(err)
			}
		}
		if got := rpaDesignerRenderConditionTemplate("{{variables.codeDigits.0}}", runCtx); got != "0" {
			t.Fatalf("index reference: %v", got)
		}
		if got := rpaDesignerRenderConditionTemplate("{{variables.codeDigits.length}}", runCtx); got != 8 {
			t.Fatalf("length reference: %v", got)
		}
		indexedForm := rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "variable", "valueVariableName": "codeDigits.0"}, runCtx)
		if indexedForm["value"] != "0" {
			t.Fatalf("indexed variable selected in editor did not resolve: %v", indexedForm["value"])
		}
		if _, ok := rpaDesignerLookupRunValue("variables.codeDigits.8", runCtx); ok {
			t.Fatal("out-of-bounds index accepted")
		}
		form := rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "variable", "valueVariableName": "codeDigits"}, runCtx)
		if reflect.ValueOf(form["value"]).Kind() != reflect.Slice {
			t.Fatalf("array was stringified: %#v", form["value"])
		}
		rendered := rpaDesignerRenderConfigMapTemplates(map[string]any{"value": "{{variables.codeDigits}}"}, runCtx)
		if reflect.ValueOf(rendered["value"]).Kind() != reflect.Slice {
			t.Fatalf("array template was stringified: %#v", rendered["value"])
		}
	}
	if _, err := rpaDesignerRunTextSplit(context.Background(), map[string]any{"inputSource": "variable", "inputVariableName": "missing"}, runCtx); err == nil {
		t.Fatal("missing variable accepted")
	}
}

func TestRpaDesignerTextSplitPreviewAndLogStayBounded(t *testing.T) {
	config := map[string]any{"text": strings.Repeat("0", 200), "variableName": "digits"}
	output, err := rpaDesignerRunTextSplit(context.Background(), config, nil)
	if err != nil {
		t.Fatal(err)
	}
	compact := rpaDesignerCompactStepOutput(output)
	for _, key := range []string{"items", "value", "variable:digits"} {
		if _, ok := compact[key].(map[string]any); !ok {
			t.Fatalf("log value %s is not summarized: %T", key, compact[key])
		}
	}
	if len(output["items"].([]string)) != 200 {
		t.Fatal("log compaction altered the full runtime output")
	}
	data, _ := json.Marshal(config)
	payload, rpcErr := (&App{}).handleProtoRpaDesignerTextSplitPreview(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaDesignerTextSplitPreviewRequest(protoipc.RpaDesignerTextSplitPreviewRequest{ConfigJSON: string(data)})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	response, err := protoipc.DecodeRpaDesignerJSONResponse(payload)
	if err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Items     []string `json:"items"`
		Count     int      `json:"count"`
		Truncated bool     `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(response.ResultJSON), &preview); err != nil || len(preview.Items) != 100 || preview.Count != 200 || !preview.Truncated {
		t.Fatalf("unexpected preview cap: %v, %+v", err, preview)
	}
}

func TestRpaDesignerFormsFillSplitArrayDOM(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for DOM regression")
	}
	frontend, _ := filepath.Abs("../frontend")
	if _, err := os.Stat(filepath.Join(frontend, "node_modules/jsdom")); err != nil {
		t.Skip("frontend jsdom dependency is required for DOM regression")
	}
	digits, err := rpaDesignerSplitText(context.Background(), map[string]any{"text": "01234567"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		values   []string
		ok       bool
		selector string
		want     []string
	}{
		{name: "fill eight inputs", values: digits, ok: true},
		{name: "fill container ignoring hidden and submit inputs", values: digits, ok: true, selector: "form"},
		{name: "reject count mismatch", values: digits[:7]},
		{name: "reject overlong item", values: []string{"01", "1", "2", "3", "4", "5", "6", "7"}},
		{name: "report rejected numeric value", values: []string{"a", "1", "2", "3", "4", "5", "6", "7"}, want: []string{"", "1", "2", "3", "4", "5", "6", "7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selector := tc.selector
			if selector == "" {
				selector = `input[name="launch_code[]"]`
			}
			expression := rpaDesignerFormsExpression(map[string]any{"selector": selector, "findBy": "cssSelector", "value": tc.values})
			input, _ := json.Marshal(map[string]any{"expression": expression, "expected": tc.values, "ok": tc.ok, "afterFailure": tc.want})
			script := `const fs=require('fs'),assert=require('assert/strict'),{JSDOM}=require('jsdom');
const test=JSON.parse(fs.readFileSync(0,'utf8'));
const dom=new JSDOM('<form><input type="hidden" value="token">'+Array.from({length:8},(_,i)=>'<input id="launch-code-'+i+'" name="launch_code[]" type="number" maxlength="1">').join('')+'<input type="submit" value="Submit"></form>',{runScripts:'outside-only'});
let events=0;dom.window.document.addEventListener('input',()=>events++);
const result=dom.window.eval(test.expression);assert.equal(result.ok,test.ok,result.error);
const values=Array.from(dom.window.document.querySelectorAll('input[name="launch_code[]"]'),el=>el.value);
assert.deepEqual(values,test.ok?test.expected:test.afterFailure||Array(8).fill(''));
if(test.ok){assert.equal(result.filledCount,8);assert.ok(events>=8);}else if(!test.afterFailure) assert.equal(events,0);
console.log('DOM array fill passed');`
			cmd := exec.Command(node, "-e", script)
			cmd.Dir = frontend
			cmd.Stdin = strings.NewReader(string(input))
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("DOM regression failed: %v\n%s", err, output)
			}
		})
	}
}
