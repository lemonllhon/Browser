package backend

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRpaDesignerExportAllVariablesAndNamedValue(t *testing.T) {
	variables := map[string]interface{}{
		"name": "张三", "age": float64(28), "isStudent": false,
		"skills":  []interface{}{"Python", "JavaScript"},
		"address": map[string]interface{}{"city": "北京", "postcode": "100000"},
		"spouse":  nil, "score": float64(0), "raw": `{"literal":true}`,
	}
	runVariables := map[string]interface{}{"__internal": map[string]interface{}{"table": "reserved"}}
	for key, value := range variables {
		runVariables[key] = value
	}
	runCtx := &rpaDesignerRunContext{Variables: runVariables}
	app := &App{}
	for _, tc := range []struct {
		name     string
		variable string
		want     interface{}
	}{
		{name: "all variables", want: variables},
		{name: "one object", variable: "address", want: variables["address"]},
		{name: "one array", variable: "skills", want: variables["skills"]},
		{name: "false stays boolean", variable: "isStudent", want: false},
		{name: "null stays null", variable: "spouse", want: nil},
		{name: "zero stays numeric", variable: "score", want: float64(0)},
		{name: "string stays string", variable: "raw", want: variables["raw"]},
		{name: "explicit reserved name stays supported", variable: "__internal", want: runVariables["__internal"]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
				"dataToExport": "variable", "variableName": tc.variable, "type": "json",
				"exportDir": t.TempDir(), "name": "account", "onConflict": "append", "previewRows": 1,
			}, runCtx)
			if err != nil {
				t.Fatalf("export variables: %v", err)
			}
			data := assertRpaDesignerExportPersistedData(t, output)
			var actual interface{}
			if err := json.Unmarshal(data, &actual); err != nil {
				t.Fatalf("decode JSON export: %v", err)
			}
			if !reflect.DeepEqual(actual, tc.want) {
				t.Fatalf("exported value = %#v, want %#v", actual, tc.want)
			}
			wantPreview := []interface{}{tc.want}
			if records, ok := tc.want.([]interface{}); ok {
				wantPreview = records
			}
			preview := anyMapFromAny(output["preview"])
			if preview["rowCount"] != len(wantPreview) || !reflect.DeepEqual(preview["items"], wantPreview[:1]) {
				t.Fatalf("JSON preview must retain export shape and value types: %#v", preview)
			}
		})
	}
	for _, emptyRun := range []*rpaDesignerRunContext{nil, {}, {Variables: map[string]interface{}{}}} {
		output, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
			"dataToExport": "variable", "type": "json", "previewOnly": true,
		}, emptyRun)
		if err != nil || output["data"] != "{}" {
			t.Fatalf("empty variables must export an object: output=%#v, err=%v", output, err)
		}
	}
}

func TestRpaDesignerExportAppendKeepsOneDocumentAndAccurateOutput(t *testing.T) {
	app := &App{}
	config := map[string]any{
		"dataToExport": "variable", "type": "json", "name": "github-账号",
		"exportDir": t.TempDir(), "onConflict": "append", "assignVariableName": "exported",
	}
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{"name": "张三", "isStudent": false}}
	first, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx)
	if err != nil {
		t.Fatalf("first export: %v", err)
	}
	firstPath := first["filePath"]
	if !strings.HasPrefix(string(assertRpaDesignerExportPersistedData(t, first)), "{") {
		t.Fatal("first export should remain a single JSON object")
	}
	runCtx.Variables = map[string]interface{}{"name": "李四", "isStudent": true}
	second, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx)
	if err != nil {
		t.Fatalf("second export: %v", err)
	}
	data := assertRpaDesignerExportPersistedData(t, second)
	var records []map[string]interface{}
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatalf("appended exports must form one valid JSON array: %v", err)
	}
	if len(records) != 2 || records[0]["name"] != "张三" || records[1]["name"] != "李四" || firstPath != second["filePath"] {
		t.Fatalf("append result mismatch: records=%#v, first=%v, second=%v", records, firstPath, second["filePath"])
	}
	if second["variable:exported"] != string(data) {
		t.Fatal("assigned export variable must match the complete persisted document")
	}
	if _, exists := runCtx.Variables["exported"]; exists {
		t.Fatal("handler must return variable updates instead of mutating source variables")
	}
}

func TestRpaDesignerExportAllVariablesFormatsAndAppendOptions(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{"name": "张三", "age": 28}}
	t.Run("CSV preserves delimiter and field configuration", func(t *testing.T) {
		config := map[string]any{
			"dataToExport": "variable", "type": "csv", "name": "accounts",
			"exportDir": t.TempDir(), "onConflict": "append", "csvDelimiter": ";", "addBOMHeader": true,
			"fieldMappings": []any{map[string]any{"source": "name", "target": "姓名", "enabled": true}},
			"fieldOrder":    []any{"姓名", "age"},
		}
		if _, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx); err != nil {
			t.Fatal(err)
		}
		output, err := app.rpaDesignerRunExportData(context.Background(), nil, config, &rpaDesignerRunContext{
			Variables: map[string]interface{}{"name": "李四", "age": 22},
		})
		if err != nil {
			t.Fatal(err)
		}
		data := string(assertRpaDesignerExportPersistedData(t, output))
		if strings.Count(data, "\ufeff") != 1 {
			t.Fatalf("appended CSV needs one BOM, got %q", data)
		}
		reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(data, "\ufeff")))
		reader.Comma = ';'
		rows, err := reader.ReadAll()
		if err != nil || !reflect.DeepEqual(rows, [][]string{{"姓名", "age"}, {"张三", "28"}, {"李四", "22"}}) {
			t.Fatalf("CSV append should keep one header and honor config: rows=%#v, err=%v", rows, err)
		}
	})
	t.Run("plain text preserves row separator", func(t *testing.T) {
		config := map[string]any{
			"dataToExport": "variable", "type": "plain-text", "name": "accounts",
			"exportDir": t.TempDir(), "onConflict": "append", "textTemplate": "{{name}}:{{age}}", "rowSeparator": `\n---\n`,
		}
		if _, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx); err != nil {
			t.Fatal(err)
		}
		output, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx)
		if err != nil {
			t.Fatal(err)
		}
		if data := string(assertRpaDesignerExportPersistedData(t, output)); data != "张三:28\n---\n张三:28" {
			t.Fatalf("unexpected appended text: %q", data)
		}
	})
}

func TestRpaDesignerExportManagedPoliciesRouteToLocalDirectories(t *testing.T) {
	app := &App{}
	defaultDir := t.TempDir()
	t.Setenv("TMPDIR", defaultDir)
	t.Setenv("TMP", defaultDir)
	t.Setenv("TEMP", defaultDir)
	for _, policy := range []string{"increment", "append"} {
		for _, mode := range []string{"browser-default", "workflow-downloads", "user-directory"} {
			t.Run(policy+"/"+mode, func(t *testing.T) {
				userDir := t.TempDir()
				runCtx := &rpaDesignerRunContext{
					Variables: map[string]interface{}{"name": "张三"},
					Settings:  map[string]interface{}{"downloadSaveMode": mode, "downloadDirectory": userDir},
				}
				config := map[string]any{"dataToExport": "variable", "type": "json", "name": "accounts-" + policy + "-" + mode, "onConflict": policy}
				output, err := app.rpaDesignerRunExportData(context.Background(), nil, config, runCtx)
				if err != nil {
					t.Fatalf("export: %v", err)
				}
				assertRpaDesignerExportPersistedData(t, output)
				if mode == "user-directory" {
					if output["saveMode"] != mode || filepath.Clean(stringFromAny(output["downloadDir"])) != filepath.Clean(userDir) {
						t.Fatalf("user directory routing failed: %#v", output)
					}
				} else {
					if output["saveMode"] != "workflow-downloads" || output["browserDownloadError"] != nil || boolFromAny(output["browserDownload"]) {
						t.Fatalf("managed export should bypass browser downloads: %#v", output)
					}
					if filepath.Clean(stringFromAny(output["downloadDir"])) != filepath.Join(defaultDir, "Trace-Browser", "RPA-Downloads") {
						t.Fatalf("wrong workflow directory: %#v", output)
					}
				}
			})
		}
	}
}

func TestRpaDesignerExportConflictPreviewDoesNotTouchFiles(t *testing.T) {
	app := &App{}
	dir := t.TempDir()
	existing := filepath.Join(dir, "accounts.json")
	if err := os.WriteFile(existing, []byte("existing invalid JSON must not be read in preview"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []string{"append", "increment"} {
		for _, exportDir := range []string{dir, filepath.Join(dir, "must-not-create-"+policy)} {
			output, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
				"dataToExport": "variable", "type": "json", "name": "accounts", "exportDir": exportDir,
				"onConflict": policy, "previewOnly": true,
			}, &rpaDesignerRunContext{Variables: map[string]interface{}{"name": "张三"}})
			if err != nil || boolFromAny(output["saved"]) || output["filePath"] != nil {
				t.Fatalf("preview performed persistence: output=%#v, err=%v", output, err)
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "accounts.json" {
		t.Fatalf("preview must not create any files/directories: entries=%v, err=%v", entries, err)
	}
	data, err := os.ReadFile(existing)
	if err != nil || string(data) != "existing invalid JSON must not be read in preview" {
		t.Fatalf("preview changed existing file: data=%q, err=%v", data, err)
	}
}

func assertRpaDesignerExportPersistedData(t *testing.T, output map[string]interface{}) []byte {
	t.Helper()
	path := stringFromAny(output["filePath"])
	if !boolFromAny(output["saved"]) || !boolFromAny(output["savedToFile"]) || path == "" || output["filename"] != filepath.Base(path) {
		t.Fatalf("missing saved file metadata: %#v", output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if output["data"] != string(data) || output["dataBase64"] != base64.StdEncoding.EncodeToString(data) || output["bytes"] != len(data) {
		t.Fatalf("output must describe persisted bytes: %#v", output)
	}
	return data
}
