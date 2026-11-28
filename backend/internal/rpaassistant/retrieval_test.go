package rpaassistant

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestCapabilityRetrievalFiveFamilies(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "qa", "rpa-assistant", "fixtures.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Families []struct {
			Title           string   `json:"title"`
			ExpectedEffects []string `json:"expectedEffects"`
		} `json:"families"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Families) != 5 {
		t.Fatalf("fixture families=%d", len(fixture.Families))
	}
	for _, family := range fixture.Families {
		selection, err := catalog.Select(CapabilityQuery{Terms: append([]string{family.Title}, family.ExpectedEffects...)})
		if err != nil {
			t.Fatalf("%s: %v", family.Title, err)
		}
		if len(selection.Nodes) == 0 || len(selection.Nodes) > maxRetrievedNodes {
			t.Fatalf("%s selected %d nodes", family.Title, len(selection.Nodes))
		}
	}
}

func TestCapabilityRetrievalSelectedNodes(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	selection, err := catalog.Select(CapabilityQuery{Terms: []string{"modify wait"}, SelectedNodeTypes: []string{"delay"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(selection.NodeTypes) == 0 || selection.NodeTypes[0] != "delay" {
		t.Fatalf("selected type was not ranked first: %v", selection.NodeTypes)
	}
}

func TestCapabilityRetrievalUnderstandsChineseBrowserFlow(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	selection, err := catalog.Select(CapabilityQuery{Terms: []string{"新建标签页并切换到百度，在搜索框输入北京天气，然后点击百度一下或按回车"}})
	if err != nil {
		t.Fatal(err)
	}
	selected := stringSet(selection.NodeTypes)
	for _, nodeType := range []string{"new-tab", "forms", "event-click", "press-key"} {
		if !selected[nodeType] {
			t.Fatalf("Chinese browser flow did not retrieve %q: %v", nodeType, selection.NodeTypes)
		}
	}
}

func TestOptionalTemplateCannotBlockRequestedNodes(t *testing.T) {
	template := sharedrpa.WorkflowTemplate{Key: "too-large"}
	for index := 0; index < maxRetrievedNodes+1; index++ {
		template.Nodes = append(template.Nodes, sharedrpa.WorkflowTemplateNode{Type: string(rune('a' + index))})
	}
	catalog := &retrievalCatalogStub{templates: TemplateSelection{Templates: []sharedrpa.WorkflowTemplate{template}}}
	result, err := RetrieveCapabilities(catalog, CapabilityQuery{Terms: []string{"delay"}})
	if err != nil || len(result.Templates.Templates) != 0 || !containsString(result.Capabilities.NodeTypes, "delay") {
		t.Fatalf("retrieval=%+v err=%v", result, err)
	}
}

func TestAllExplicitlyPlannedNodeTypesReachGenerator(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	labels := catalog.NodeLabels()
	operations := []string{}
	for nodeType := range labels {
		operations = append(operations, nodeType+": configured step")
	}
	result, err := RetrieveCapabilities(catalog, CapabilityQuery{Terms: operations})
	if err != nil || len(result.Capabilities.NodeTypes) != len(labels) {
		t.Fatalf("retrieved %d of %d planned types: %v", len(result.Capabilities.NodeTypes), len(labels), err)
	}
}

func TestCapabilityRetrievalStableOrder(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	query := CapabilityQuery{Terms: []string{"search click extract export"}, PageRoles: []string{"button", "textbox"}}
	first, err := catalog.Select(query)
	if err != nil {
		t.Fatal(err)
	}
	second, err := catalog.Select(query)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.NodeTypes, second.NodeTypes) || !reflect.DeepEqual(first.Explanation, second.Explanation) {
		t.Fatalf("retrieval order changed: %v / %v", first.NodeTypes, second.NodeTypes)
	}
}

func TestCapabilityRetrievalNeverAll(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	selection, err := catalog.Select(CapabilityQuery{Terms: []string{"browser data click input wait loop export notification tab condition"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(selection.Nodes) > maxRetrievedNodes || len(selection.Nodes) >= 59 {
		t.Fatalf("retrieval returned %d catalog nodes", len(selection.Nodes))
	}
}

type retrievalCatalogStub struct {
	templates TemplateSelection
}

func (s *retrievalCatalogStub) Hash() string { return "catalog" }
func (s *retrievalCatalogStub) NodeLabels() map[string]string {
	return map[string]string{"delay": "Wait"}
}
func (s *retrievalCatalogStub) Select(CapabilityQuery) (CapabilitySelection, error) {
	return CapabilitySelection{NodeTypes: []string{"delay"}}, nil
}
func (s *retrievalCatalogStub) Templates(TemplateQuery) (TemplateSelection, error) {
	return s.templates, nil
}
