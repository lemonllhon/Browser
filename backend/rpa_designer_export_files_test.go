package backend

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRpaDesignerExportFileIncrement(t *testing.T) {
	for _, fixture := range []struct {
		name string
		want []string
	}{
		{"github-账号.json", []string{"github-账号-01.json", "github-账号-02.json", "github-账号-03.json"}},
		{"github-账号-01.json", []string{"github-账号-01.json", "github-账号-02.json", "github-账号-03.json"}},
		{"github-账号-009.json", []string{"github-账号-009.json", "github-账号-010.json", "github-账号-011.json"}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dir := t.TempDir()
			for index, expected := range fixture.want {
				body := []byte(fmt.Sprintf(`{"index":%d}`, index))
				path, actual, err := rpaDesignerWriteExportDataFile(body, fixture.name, "application/json", "increment", dir, nil)
				if err != nil || filepath.Base(path) != expected || !bytes.Equal(actual, body) {
					t.Fatalf("increment = %q %q, %v; expected %q", path, actual, err, expected)
				}
			}
			for index, name := range fixture.want {
				actual, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(actual) != fmt.Sprintf(`{"index":%d}`, index) {
					t.Fatalf("numbered file overwritten: %q, %v", actual, err)
				}
			}
		})
	}
}

func TestRpaDesignerExportFileAppendJSON(t *testing.T) {
	dir := t.TempDir()
	first := []byte(`{"name":"张三","id":9007199254740993123,"isStudent":false,"skills":["Go"],"address":{"city":"北京"},"spouse":null}`)
	path, actual, err := rpaDesignerWriteExportDataFile(first, "accounts.json", "application/json", "append", dir, nil)
	if err != nil || !bytes.Equal(actual, first) {
		t.Fatalf("first export should remain an object: %s, %v", actual, err)
	}
	for _, body := range []string{`{"name":"李四","skills":["C++","Java"]}`, ` [ {"name":"王五"}, {"name":"赵六"} ] `, `{"name":"孙七"}`} {
		_, actual, err = rpaDesignerWriteExportDataFile([]byte(body), "accounts.json", "application/json", "append", dir, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	var records []map[string]json.RawMessage
	if err := json.Unmarshal(actual, &records); err != nil || len(records) != 5 {
		t.Fatalf("appended arrays should be flat: %s, %v", actual, err)
	}
	if string(records[0]["id"]) != "9007199254740993123" || string(records[0]["isStudent"]) != "false" || string(records[0]["spouse"]) != "null" {
		t.Fatalf("JSON field types/precision changed: %s", actual)
	}
	var skills []string
	if err := json.Unmarshal(records[1]["skills"], &skills); err != nil || !reflect.DeepEqual(skills, []string{"C++", "Java"}) {
		t.Fatalf("nested arrays changed: %s, %v", actual, err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(onDisk, actual) {
		t.Fatalf("returned bytes differ from stored bytes: %s, %v", onDisk, err)
	}
}

func TestRpaDesignerExportFileAppendCSV(t *testing.T) {
	dir := t.TempDir()
	bom := "\xef\xbb\xbf"
	config := map[string]any{"csvDelimiter": ";"}
	first := bom + "name;age\n张三;28\n"
	_, _, err := rpaDesignerWriteExportDataFile([]byte(first), "accounts.csv", "text/csv", "append", dir, config)
	if err != nil {
		t.Fatal(err)
	}
	_, merged, err := rpaDesignerWriteExportDataFile([]byte(bom+"age;name;city\n22;李四;上海\n"), "accounts.csv", "text/csv", "append", dir, config)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(merged, []byte(bom)) != 1 {
		t.Fatalf("BOM repeated: %q", merged)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(merged), bom)))
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	want := [][]string{{"name", "age", "city"}, {"张三", "28", ""}, {"李四", "22", "上海"}}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("CSV headers/rows = %#v, %v", rows, err)
	}
}

func TestRpaDesignerExportFileAppendText(t *testing.T) {
	for _, fixture := range []struct {
		separator string
		first     string
		second    string
		want      string
	}{
		{`\r\n`, "张三", "李四", "张三\r\n李四"},
		{`\n`, "张三\n", "李四", "张三\n李四"},
		{" | ", "张三", "李四", "张三 | 李四"},
	} {
		dir := t.TempDir()
		config := map[string]any{"rowSeparator": fixture.separator}
		_, _, err := rpaDesignerWriteExportDataFile([]byte(fixture.first), "accounts.txt", "text/plain", "append", dir, config)
		if err != nil {
			t.Fatal(err)
		}
		_, merged, err := rpaDesignerWriteExportDataFile([]byte(fixture.second), "accounts.txt", "text/plain", "append", dir, config)
		if err != nil || string(merged) != fixture.want {
			t.Fatalf("text append = %q, %v; want %q", merged, err, fixture.want)
		}
	}
}

func TestRpaDesignerExportFileAppendRejectsMalformedWithoutChangingFile(t *testing.T) {
	for _, fixture := range []struct {
		name, contentType, old, incoming string
	}{
		{"bad.json", "application/json", `{invalid`, `{"name":"新数据"}`},
		{"empty.json", "application/json", ``, `{"name":"新数据"}`},
		{"trailing.json", "application/json", `{} {}`, `{"name":"新数据"}`},
		{"new-invalid.json", "application/json", `{"name":"原数据"}`, `{invalid`},
		{"bad.csv", "text/csv", "name,age\n张三\n", "name,age\n李四,22\n"},
		{"duplicate.csv", "text/csv", "name,name\n张三,张三\n", "name,age\n李四,22\n"},
		{"quote.csv", "text/csv", "name,age\n\"张三,28\n", "name,age\n李四,22\n"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, fixture.name)
			if err := os.WriteFile(path, []byte(fixture.old), 0644); err != nil {
				t.Fatal(err)
			}
			_, _, err := rpaDesignerWriteExportDataFile([]byte(fixture.incoming), fixture.name, fixture.contentType, "append", dir, nil)
			if err == nil {
				t.Fatal("expected malformed data error")
			}
			actual, err := os.ReadFile(path)
			if err != nil || string(actual) != fixture.old {
				t.Fatalf("invalid append changed original: %q, %v", actual, err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatalf("temporary files leaked: %v, %v", files, err)
			}
		})
	}
}

func TestRpaDesignerExportFileConcurrentWriters(t *testing.T) {
	const count = 12
	for _, mode := range []string{"increment", "append"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			var group sync.WaitGroup
			results := make(chan error, count)
			for index := range count {
				group.Go(func() {
					_, _, err := rpaDesignerWriteExportDataFile([]byte(fmt.Sprintf(`{"index":%d}`, index)), "accounts.json", "application/json", mode, dir, nil)
					results <- err
				})
			}
			group.Wait()
			close(results)
			for err := range results {
				if err != nil {
					t.Fatal(err)
				}
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[int]bool{}
			for _, file := range files {
				body, err := os.ReadFile(filepath.Join(dir, file.Name()))
				if err != nil {
					t.Fatal(err)
				}
				var records []struct{ Index int }
				if mode == "increment" {
					body = append(append([]byte{'['}, body...), ']')
				}
				if err := json.Unmarshal(body, &records); err != nil {
					t.Fatal(err)
				}
				for _, record := range records {
					seen[record.Index] = true
				}
			}
			if len(seen) != count || (mode == "append" && len(files) != 1) || (mode == "increment" && len(files) != count) {
				t.Fatalf("concurrent export lost records: mode=%s records=%d files=%d", mode, len(seen), len(files))
			}
		})
	}
}
