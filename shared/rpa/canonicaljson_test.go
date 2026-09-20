package rpa

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

type unsafeNumberMarshaler struct{}

func (unsafeNumberMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`9007199254740993`), nil
}

type ignoredInvalidUTF8 struct {
	Ignored string `json:"-"`
	Value   string `json:"value"`
}

type countingUnsafeMarshaler struct {
	count int
}

func (value *countingUnsafeMarshaler) MarshalJSON() ([]byte, error) {
	value.count++
	return []byte(`9007199254740993`), nil
}

type nilJSONMarshaler struct{}

func (*nilJSONMarshaler) MarshalJSON() ([]byte, error) {
	panic("nil JSON marshaler must not be called")
}

type nilTextKey struct{}

func (*nilTextKey) MarshalText() ([]byte, error) {
	panic("nil text marshaler must not be called")
}

type stringEncodedNumber struct {
	Value int64 `json:"value,string"`
}

func TestCanonicalJSONAndHashes(t *testing.T) {
	const expectedCatalogHash = "fe03c13788fb46a6eab1f961ab0190c38b921e892bd3ec5d441d3c7db8d41a24"
	expectedSchemaHashes := map[string]string{
		"assistant-error.v1.schema.json":     "9df91f6fdbdc7d620e2263e20153ef93bb6e144668015ecf7ae5ca8989640894",
		"node-catalog.v1.schema.json":        "ef24032394fbc8a063be1f411d9d19c6162c502b0f1da4e38d6e17f034aac866",
		"page-context.v1.schema.json":        "3caef3a7171bda3b1d85cfbab2b70a45dffa3d0792f116e0732e9a26b7db775f",
		"selector-binding.v1.schema.json":    "9534f5658095c38eb2f284ba57f45fb0f5b3929e3e0d3281b79547800e36b24f",
		"validation-report.v1.schema.json":   "33ec84e5d8ce8ff0c3fcf9a094904b812fccd3ff3ce3907f54ed1a4149ad27de",
		"workflow-definition.v1.schema.json": "1eb7a70656ea58406481f960381eddf0a0822a11950447a17ff9f06bee330e4f",
		"workflow-patch.v1.schema.json":      "21e4e21c158118244e4f2afdd358c3bf947866c1824ea4979cb250948821f0ff",
		"workflow-templates.v1.schema.json":  "89fb82b3768d24d57741e6c1421e40ecfee30a23e051770de52dc8a5980d7aca",
	}
	if CatalogHash() != expectedCatalogHash {
		t.Fatalf("catalog hash changed: got %s, want %s", CatalogHash(), expectedCatalogHash)
	}
	actualSchemaHashes := SchemaHashes()
	for name, expected := range expectedSchemaHashes {
		if actualSchemaHashes[name] != expected {
			t.Fatalf("schema %s hash changed: got %s, want %s", name, actualSchemaHashes[name], expected)
		}
	}
	canonical, err := CanonicalJSON(map[string]any{
		"numbers": []any{333333333.33333329, 1e30, 4.50, 2e-3, 1e-27},
		"string":  "€$\u000f\nA'B\"\\\"/",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27],"string":"€$\u000f\nA'B\"\\\"/"}`
	if string(canonical) != want {
		t.Fatalf("canonical JSON mismatch\n got: %s\nwant: %s", canonical, want)
	}
	if _, err := CanonicalJSON(math.Inf(1)); err == nil {
		t.Fatal("non-finite number was accepted")
	}
	if _, err := CanonicalJSON(json.Number("9007199254740993")); err == nil {
		t.Fatal("unsafe JSON integer was accepted")
	}
	if _, err := CanonicalJSON(json.Number("9007199254740993e0")); err == nil {
		t.Fatal("unsafe exponent-form JSON integer was accepted")
	}
	if _, err := CanonicalJSON(unsafeNumberMarshaler{}); err == nil {
		t.Fatal("unsafe custom-marshaled JSON integer was accepted")
	}
	counting := &countingUnsafeMarshaler{}
	if _, err := CanonicalJSON(counting); err == nil || counting.count != 1 {
		t.Fatalf("actual custom JSON was not validated exactly once: count=%d err=%v", counting.count, err)
	}
	var nilMarshaler *nilJSONMarshaler
	if canonical, err := CanonicalJSON(nilMarshaler); err != nil || string(canonical) != "null" {
		t.Fatalf("nil JSON marshaler mismatch: canonical=%s err=%v", canonical, err)
	}
	var nilKey *nilTextKey
	if _, err := CanonicalJSON(map[*nilTextKey]string{nilKey: "value"}); err != nil {
		t.Fatalf("nil text-marshaled map key was rejected: %v", err)
	}
	if _, err := CanonicalJSON(json.Number("9007199254740991")); err != nil {
		t.Fatalf("maximum safe JSON integer was rejected: %v", err)
	}
	if _, err := CanonicalJSON(map[int64]string{9007199254740993: "key"}); err != nil {
		t.Fatalf("large integer map key was rejected: %v", err)
	}
	if _, err := CanonicalJSON(stringEncodedNumber{Value: 9007199254740993}); err != nil {
		t.Fatalf("string-encoded large integer was rejected: %v", err)
	}
	invalidUTF8 := string([]byte{0xff, 0xfe})
	if utf8.ValidString(invalidUTF8) {
		t.Fatal("invalid UTF-8 test vector is valid")
	}
	if _, err := CanonicalJSON(map[string]any{"value": invalidUTF8}); err == nil {
		t.Fatal("invalid UTF-8 was accepted")
	}
	if _, err := CanonicalJSON(ignoredInvalidUTF8{Ignored: invalidUTF8, Value: "ok"}); err != nil {
		t.Fatalf("ignored invalid UTF-8 field was rejected: %v", err)
	}
	aliasedStrings := []string{"ok", invalidUTF8}
	if _, err := CanonicalJSON(map[string]any{"short": aliasedStrings[:1], "long": aliasedStrings}); err == nil {
		t.Fatal("invalid UTF-8 in an aliased slice was accepted")
	}
	cycle := map[string]any{}
	cycle["self"] = cycle
	if _, err := CanonicalJSON(cycle); err == nil {
		t.Fatal("cyclic value was accepted")
	}

	definition := WorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []WorkflowNode{{ID: "node-1", Type: "delay", Label: "Delay", X: 10, Y: 20, Config: map[string]any{"time": 100}}},
		Edges:         []WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	nodeVectorHash, err := NodeHash(definition.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	edgeVectorHash, err := EdgeHash(WorkflowEdge{ID: "edge-1", Source: "node-1", Target: "node-2", Label: "Next", Condition: "ok", EdgeType: "normal", PathStrategy: "bezier", Description: ""})
	if err != nil {
		t.Fatal(err)
	}
	if nodeVectorHash != "3166b164efb0766f9a1b732b574bc6503ff54bf46001c54992cca2f8ee5a0e5d" {
		t.Fatalf("node hash vector changed: %s", nodeVectorHash)
	}
	if edgeVectorHash != "82d1b2f6572ee085935a2e83c1dc9b590b20c7cbbbf1d857fb7bf2ef7321b906" {
		t.Fatalf("edge hash vector changed: %s", edgeVectorHash)
	}
	moved := definition
	moved.Nodes = append([]WorkflowNode(nil), definition.Nodes...)
	moved.Nodes[0].X = 999
	definitionHash, err := DefinitionHash(definition)
	if err != nil {
		t.Fatal(err)
	}
	movedDefinitionHash, err := DefinitionHash(moved)
	if err != nil {
		t.Fatal(err)
	}
	if definitionHash == movedDefinitionHash {
		t.Fatal("layout movement did not change definition hash")
	}
	executionHash, err := ExecutionHash(definition)
	if err != nil {
		t.Fatal(err)
	}
	movedExecutionHash, err := ExecutionHash(moved)
	if err != nil {
		t.Fatal(err)
	}
	if executionHash != movedExecutionHash {
		t.Fatal("layout movement changed execution hash")
	}
	nilConfigDefinition := definition
	nilConfigDefinition.Nodes = append([]WorkflowNode(nil), definition.Nodes...)
	nilConfigDefinition.Nodes[0].Config = nil
	if _, err := DefinitionHash(nilConfigDefinition); err != nil {
		t.Fatal(err)
	}
	if nilConfigDefinition.Nodes[0].Config != nil {
		t.Fatal("hash normalization mutated caller-owned nodes")
	}

	semantic := definition
	semantic.Nodes = append([]WorkflowNode(nil), definition.Nodes...)
	semantic.Nodes[0].Config = map[string]any{"time": 200}
	semanticHash, err := ExecutionHash(semantic)
	if err != nil {
		t.Fatal(err)
	}
	if executionHash == semanticHash {
		t.Fatal("semantic config change did not change execution hash")
	}
	withEdge := definition
	withEdge.Edges = []WorkflowEdge{{ID: "edge-a", Source: "node-1", Target: "node-2", Label: "Next", EdgeType: "normal", PathStrategy: "bezier"}}
	withEdge.Settings = map[string]string{"automaImportSource": "one"}
	identityOnly := withEdge
	identityOnly.Edges = append([]WorkflowEdge(nil), withEdge.Edges...)
	identityOnly.Edges[0].ID = "edge-b"
	identityOnly.Settings = map[string]string{"automaImportSource": "two", "automaId": "metadata"}
	withEdgeHash, err := ExecutionHash(withEdge)
	if err != nil {
		t.Fatal(err)
	}
	identityOnlyHash, err := ExecutionHash(identityOnly)
	if err != nil {
		t.Fatal(err)
	}
	if withEdgeHash != identityOnlyHash {
		t.Fatal("edge identity or non-runtime settings changed execution hash")
	}
	changedTarget := withEdge
	changedTarget.Edges = append([]WorkflowEdge(nil), withEdge.Edges...)
	changedTarget.Edges[0].Target = "node-3"
	changedTargetHash, err := ExecutionHash(changedTarget)
	if err != nil {
		t.Fatal(err)
	}
	if withEdgeHash == changedTargetHash {
		t.Fatal("edge target change did not change execution hash")
	}

	absentHash, err := ValueHash(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	nullHash, err := ValueHash(nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if absentHash == nullHash || len(absentHash) != 64 {
		t.Fatal("absent value sentinel hash is invalid")
	}
	if definitionHash != "40f9427c8ce14b45c7161c4082b170329ee8d38c7e1cffa100dbed7b09048e35" {
		t.Fatalf("definition hash vector changed: %s", definitionHash)
	}
	if executionHash != "4b1a7837a0a9086ccb596c121091e13ab1903a10b6445a5467b50f66cb2a1bc1" {
		t.Fatalf("execution hash vector changed: %s", executionHash)
	}
	if absentHash != "5ad38304b535c2987dbd24657c1a11b884984ff600d9f389deb0d4e634fee792" {
		t.Fatalf("absent hash vector changed: %s", absentHash)
	}
	if nullHash != "74234e98afe7498fb5daf1f36ac2d78acc339464f950703b8c019892f982b90b" {
		t.Fatalf("null hash vector changed: %s", nullHash)
	}
	if len(CatalogHash()) != 64 {
		t.Fatalf("catalog hash is invalid: %q", CatalogHash())
	}
	for name, hash := range SchemaHashes() {
		if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
			t.Fatalf("schema %s hash is invalid: %q", name, hash)
		}
	}
}
