package rpa

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	CatalogVersion = 1
	SchemaVersion  = 1
)

//go:embed node-catalog.v1.json workflow-templates.v1.json schemas/*.json
var contractAssets embed.FS

var schemaAssetNames = []string{
	"assistant-error.v1.schema.json",
	"assistant-event.v1.schema.json",
	"assistant-task.v1.schema.json",
	"node-catalog.v1.schema.json",
	"page-context.v1.schema.json",
	"patch-admission.v1.schema.json",
	"selector-binding.v1.schema.json",
	"validation-report.v1.schema.json",
	"workflow-definition.v1.schema.json",
	"workflow-patch.v1.schema.json",
	"workflow-templates.v1.schema.json",
}

var schemaIDs = map[string]string{
	"assistant-error.v1.schema.json":     "https://trace-browser.local/schemas/rpa/assistant-error.v1.schema.json",
	"assistant-event.v1.schema.json":     "https://trace-browser.local/schemas/rpa/assistant-event.v1.schema.json",
	"assistant-task.v1.schema.json":      "https://trace-browser.local/schemas/rpa/assistant-task.v1.schema.json",
	"node-catalog.v1.schema.json":        "https://trace-browser.local/schemas/rpa/node-catalog.v1.schema.json",
	"page-context.v1.schema.json":        "https://trace-browser.local/schemas/rpa/page-context.v1.schema.json",
	"patch-admission.v1.schema.json":     "https://trace-browser.local/schemas/rpa/patch-admission.v1.schema.json",
	"selector-binding.v1.schema.json":    "https://trace-browser.local/schemas/rpa/selector-binding.v1.schema.json",
	"validation-report.v1.schema.json":   "https://trace-browser.local/schemas/rpa/validation-report.v1.schema.json",
	"workflow-definition.v1.schema.json": "https://trace-browser.local/schemas/rpa/workflow-definition.v1.schema.json",
	"workflow-patch.v1.schema.json":      "https://trace-browser.local/schemas/rpa/workflow-patch.v1.schema.json",
	"workflow-templates.v1.schema.json":  "https://trace-browser.local/schemas/rpa/workflow-templates.v1.schema.json",
}

var (
	catalogOnce    sync.Once
	catalogValue   NodeCatalog
	catalogErr     error
	templatesOnce  sync.Once
	templatesValue WorkflowTemplateCatalog
	templatesErr   error
)

func CatalogBytes() []byte {
	return readEmbeddedAsset("node-catalog.v1.json")
}

func WorkflowTemplatesBytes() []byte {
	return readEmbeddedAsset("workflow-templates.v1.json")
}

func SchemaBytes(name string) ([]byte, error) {
	resolved, ok := resolveSchemaName(name)
	if !ok {
		return nil, fmt.Errorf("unknown RPA schema %q", name)
	}
	data, err := contractAssets.ReadFile("schemas/" + resolved)
	if err != nil {
		return nil, fmt.Errorf("read RPA schema %q: %w", resolved, err)
	}
	return append([]byte(nil), data...), nil
}

func LoadCatalog() (NodeCatalog, error) {
	catalogOnce.Do(func() {
		catalogErr = decodeEmbeddedContract(CatalogBytes(), &catalogValue)
		if catalogErr == nil && (catalogValue.SchemaVersion != CatalogVersion || catalogValue.Version != CatalogVersion) {
			catalogErr = fmt.Errorf("unsupported catalog version schema=%d catalog=%d", catalogValue.SchemaVersion, catalogValue.Version)
		}
	})
	if catalogErr != nil {
		return NodeCatalog{}, catalogErr
	}
	var result NodeCatalog
	if err := cloneContractValue(catalogValue, &result); err != nil {
		return NodeCatalog{}, err
	}
	return result, nil
}

func LoadWorkflowTemplates() (WorkflowTemplateCatalog, error) {
	templatesOnce.Do(func() {
		templatesErr = decodeEmbeddedContract(WorkflowTemplatesBytes(), &templatesValue)
		if templatesErr == nil && templatesValue.SchemaVersion != SchemaVersion {
			templatesErr = fmt.Errorf("unsupported workflow template version %d", templatesValue.SchemaVersion)
		}
	})
	if templatesErr != nil {
		return WorkflowTemplateCatalog{}, templatesErr
	}
	var result WorkflowTemplateCatalog
	if err := cloneContractValue(templatesValue, &result); err != nil {
		return WorkflowTemplateCatalog{}, err
	}
	return result, nil
}

func CompileSchema(id string) (*jsonschema.Schema, error) {
	name, ok := resolveSchemaName(id)
	if !ok {
		return nil, fmt.Errorf("unknown RPA schema %q", id)
	}
	data, err := SchemaBytes(name)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode RPA schema %q: %w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	resourceID := schemaIDs[name]
	if err := compiler.AddResource(resourceID, doc); err != nil {
		return nil, fmt.Errorf("add RPA schema %q: %w", name, err)
	}
	schema, err := compiler.Compile(resourceID)
	if err != nil {
		return nil, fmt.Errorf("compile RPA schema %q: %w", name, err)
	}
	return schema, nil
}

func readEmbeddedAsset(name string) []byte {
	data, err := contractAssets.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("embedded RPA asset %q is missing: %v", name, err))
	}
	return append([]byte(nil), data...)
}

func resolveSchemaName(id string) (string, bool) {
	cleaned := filepath.Base(strings.TrimSpace(id))
	for _, name := range schemaAssetNames {
		if cleaned == name || id == schemaIDs[name] {
			return name, true
		}
	}
	return "", false
}

func decodeEmbeddedContract(data []byte, target any) error {
	if _, err := decodeUniqueJSON(data, 64); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func cloneContractValue(value, target any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("clone RPA contract: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("clone RPA contract: %w", err)
	}
	return nil
}
