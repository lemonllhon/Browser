package provider

import (
	"strings"
	"testing"
)

func TestModelList(t *testing.T) {
	body := []byte(`{
		"object":"list",
		"data":[
			{"id":"model-a","owned_by":"owner"},
			{"id":"model-a"},
			{"id":42},
			null,
			{"id":"   "},
			{"id":"model-b","owned_by":false}
		]
	}`)
	list, err := ParseModelList(body, "stale-current", "manual-model")
	if err != nil {
		t.Fatalf("ParseModelList: %v", err)
	}
	if list.SelectedModel != "stale-current" {
		t.Fatalf("SelectedModel = %q, want stale-current", list.SelectedModel)
	}
	if len(list.Models) != 4 {
		t.Fatalf("model count = %d, want 4: %#v", len(list.Models), list.Models)
	}
	assertModel(t, list.Models[0], "model-a", true, false)
	assertModel(t, list.Models[1], "model-b", true, false)
	assertModel(t, list.Models[2], "stale-current", false, false)
	assertModel(t, list.Models[3], "manual-model", false, true)
	if list.Models[0].OwnedBy != "owner" {
		t.Fatalf("OwnedBy = %q, want owner", list.Models[0].OwnedBy)
	}

	manual, err := ParseModelList([]byte(`{"data":[{"id":"provider-first"}]}`), "", "manual-model")
	if err != nil {
		t.Fatalf("ParseModelList manual: %v", err)
	}
	if manual.SelectedModel != "manual-model" {
		t.Fatalf("manual SelectedModel = %q, want manual-model", manual.SelectedModel)
	}

	unselected, err := ParseModelList([]byte(`{"data":[{"id":"provider-first"}]}`), "", "")
	if err != nil {
		t.Fatalf("ParseModelList unselected: %v", err)
	}
	if unselected.SelectedModel != "" {
		t.Fatalf("provider first model was selected automatically: %q", unselected.SelectedModel)
	}

	malformed := [][]byte{
		[]byte(`not-json`),
		[]byte(`{"object":"list"}`),
		[]byte(`{"data":null}`),
		[]byte(`{"data":{}}`),
		[]byte(`{"data":[]} {"data":[]}`),
	}
	for _, input := range malformed {
		if _, err := ParseModelList(input, "", ""); CodeOf(err) != ErrorMalformedResponse {
			t.Fatalf("ParseModelList(%q) code = %q, want %q", input, CodeOf(err), ErrorMalformedResponse)
		}
	}

	tooLong := strings.Repeat("x", maxModelIDBytes+1)
	longList, err := ParseModelList([]byte(`{"data":[]}`), tooLong, tooLong)
	if err != nil {
		t.Fatalf("ParseModelList long selection: %v", err)
	}
	if len(longList.Models) != 0 || longList.SelectedModel != "" {
		t.Fatalf("oversized model ID was retained: %#v", longList)
	}
}

func assertModel(t *testing.T, model Model, id string, available, manual bool) {
	t.Helper()
	if model.ID != id || model.Available != available || model.Manual != manual {
		t.Fatalf("model = %#v, want ID=%q Available=%v Manual=%v", model, id, available, manual)
	}
}
