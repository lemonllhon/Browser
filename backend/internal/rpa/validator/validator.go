package validator

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	sharedrpa "trace-browser/shared/rpa"
)

type ValidationContext struct {
	Catalog                            *sharedrpa.NodeCatalog
	MaxNodes                           int
	AllowedIneligibleNodeIDs           map[string]bool
	AllowedReservedVariableDefinitions map[string]bool
	AssignmentResolver                 AssignmentResolver
	PatchPlacement                     string
	SelectedAnchorNodeIDs              []string
}

type AssignmentResolution struct {
	NodeID string
	Config map[string]any
}

type AssignmentResolver func(sharedrpa.WorkflowDefinition, sharedrpa.WorkflowPatch, map[string]string) ([]AssignmentResolution, error)

func ValidateDefinition(ctx ValidationContext, definition sharedrpa.WorkflowDefinition) (sharedrpa.ValidationReport, error) {
	catalog, err := catalogForContext(ctx)
	if err != nil {
		return sharedrpa.ValidationReport{}, err
	}
	findings := []sharedrpa.ValidationFinding{}
	maxNodes := ctx.MaxNodes
	if maxNodes <= 0 {
		maxNodes = 500
	}
	definitionLimits := sharedrpa.DefaultLimits()
	definitionLimits.MaxNodes = maxNodes
	if raw, marshalErr := json.Marshal(definition); marshalErr != nil {
		return reportFromFindings([]sharedrpa.ValidationFinding{finding("definition_limits_exceeded", "error", marshalErr.Error())}), nil
	} else if _, parseErr := sharedrpa.ParseDefinitionJSON(raw, definitionLimits); parseErr != nil {
		code := "definition_limits_exceeded"
		var schemaErr *jsonschema.ValidationError
		if errors.As(parseErr, &schemaErr) {
			code = "workflow_schema_invalid"
		}
		return reportFromFindings([]sharedrpa.ValidationFinding{finding(code, "error", parseErr.Error())}), nil
	}
	if err := validateContractSchema("workflow-definition.v1.schema.json", definition); err != nil {
		findings = append(findings, finding("workflow_schema_invalid", "error", err.Error()))
	}
	if definition.SchemaVersion != sharedrpa.SchemaVersion {
		findings = append(findings, finding("unsupported_schema_version", "error", fmt.Sprintf("unsupported workflow schema version %d", definition.SchemaVersion)))
	}
	nodesByType := make(map[string]sharedrpa.CatalogNode, len(catalog.Nodes))
	for _, node := range catalog.Nodes {
		nodesByType[node.Type] = node
	}
	for _, node := range definition.Nodes {
		catalogNode, ok := nodesByType[node.Type]
		if !ok {
			findings = append(findings, nodeFinding("unknown_node", node.ID, "", fmt.Sprintf("unknown node type %q", node.Type)))
			continue
		}
		if !catalogNode.AI.Eligible && !ctx.AllowedIneligibleNodeIDs[node.ID] {
			findings = append(findings, nodeFinding("ai_ineligible_node", node.ID, "", fmt.Sprintf("node type %q is not eligible for AI generation", node.Type)))
		}
		findings = append(findings, validateNodeConfig(node, catalogNode)...)
	}
	findings = append(findings, validateGraph(definition, catalog)...)
	findings = append(findings, validateVariables(definition, catalog, ctx.AllowedReservedVariableDefinitions)...)
	return reportFromFindings(findings), nil
}

func catalogForContext(ctx ValidationContext) (sharedrpa.NodeCatalog, error) {
	if ctx.Catalog != nil {
		return *ctx.Catalog, nil
	}
	return sharedrpa.LoadCatalog()
}

func validateNodeConfig(node sharedrpa.WorkflowNode, catalogNode sharedrpa.CatalogNode) []sharedrpa.ValidationFinding {
	fields := map[string]sharedrpa.CatalogField{}
	for _, section := range catalogNode.Sections {
		for _, field := range section.Fields {
			fields[field.Key] = field
		}
	}
	findings := []sharedrpa.ValidationFinding{}
	keys := make([]string, 0, len(node.Config))
	for key := range node.Config {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field, ok := fields[key]
		if !ok {
			findings = append(findings, nodeFinding("unknown_config_field", node.ID, "/config/"+key, fmt.Sprintf("node type %q does not declare config field %q", node.Type, key)))
			continue
		}
		if !fieldValueMatchesKind(node.Config[key], field.Kind) {
			findings = append(findings, nodeFinding("invalid_config_type", node.ID, "/config/"+key, fmt.Sprintf("config field %q must use kind %q", key, field.Kind)))
			continue
		}
		if !fieldValueWithinConstraints(node.Config[key], field, catalogNode.DefaultConfig[key]) {
			findings = append(findings, nodeFinding("invalid_config_value", node.ID, "/config/"+key, fmt.Sprintf("config field %q violates its catalog constraints", key)))
		}
	}
	fieldKeys := make([]string, 0, len(fields))
	for key := range fields {
		fieldKeys = append(fieldKeys, key)
	}
	sort.Strings(fieldKeys)
	for _, key := range fieldKeys {
		field := fields[key]
		if !field.Required || !visibleConditionMatches(field.VisibleCondition, node.Config) {
			continue
		}
		value, present := node.Config[key]
		if !present || emptyRequiredValue(value) {
			findings = append(findings, nodeFinding("required_config_field", node.ID, "/config/"+key, fmt.Sprintf("config field %q is required", key)))
		}
	}
	return findings
}

func fieldValueWithinConstraints(value any, field sharedrpa.CatalogField, defaultValue any) bool {
	if field.Min != nil || field.Max != nil {
		number, ok := floatValue(value)
		if !ok || (field.Min != nil && number < *field.Min) || (field.Max != nil && number > *field.Max) {
			return false
		}
	}
	if len(field.Options) > 0 {
		matched := false
		for _, option := range field.Options {
			if disabled, _ := option["disabled"].(bool); disabled {
				continue
			}
			if jsonValuesEqual(value, option["value"]) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(field.ObjectFields) > 0 {
		rows, ok := value.([]any)
		if !ok {
			return false
		}
		allowed := map[string]map[string]any{}
		for _, objectField := range field.ObjectFields {
			allowed[stringValue(objectField["key"])] = objectField
		}
		for _, rowValue := range rows {
			row, ok := rowValue.(map[string]any)
			if !ok {
				return false
			}
			for key, item := range row {
				contract, known := allowed[key]
				if !known || !fieldValueMatchesKind(item, stringValue(contract["kind"])) {
					return false
				}
			}
		}
	}
	if !structuredFieldValueValid(value, field.Kind, defaultValue) {
		return false
	}
	return true
}

func structuredFieldValueValid(value any, kind string, defaultValue any) bool {
	if value == nil {
		return defaultValue == nil
	}
	listKinds := map[string]bool{
		"object-list": true, "random-generator-list": true, "form-control-list": true,
		"multi-click-list": true, "insert-data-list": true, "data-mapping-list": true,
	}
	if listKinds[kind] {
		for _, item := range anySlice(value) {
			if anyMap(item) == nil {
				return false
			}
		}
	}
	switch kind {
	case "selector-action", "dynamic-capture", "detail-merge":
		object := anyMap(value)
		if object == nil {
			return false
		}
		for _, key := range []string{"actionGroups", "captureFields", "parentFields", "detailFields"} {
			if nested, present := object[key]; present {
				for _, item := range anySlice(nested) {
					if anyMap(item) == nil {
						return false
					}
				}
			}
		}
		if kind == "dynamic-capture" {
			if raw, present := object["maxCombinations"]; present {
				value, ok := floatValue(raw)
				if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value < 1 || value > 10000 || value != math.Trunc(value) {
					return false
				}
			}
		}
	case "condition-builder":
		kind := reflect.TypeOf(value)
		if kind == nil || (kind.Kind() != reflect.Slice && kind.Kind() != reflect.Array && kind.Kind() != reflect.Map) {
			return false
		}
	}
	if defaultValue != nil && kind != "export-field-mappings" {
		defaultType := reflect.TypeOf(defaultValue)
		valueType := reflect.TypeOf(value)
		if defaultType != nil && valueType != nil {
			defaultContainer := defaultType.Kind() == reflect.Map || defaultType.Kind() == reflect.Slice || defaultType.Kind() == reflect.Array
			valueContainer := valueType.Kind() == reflect.Map || valueType.Kind() == reflect.Slice || valueType.Kind() == reflect.Array
			if defaultContainer != valueContainer || (defaultContainer && defaultType.Kind() != valueType.Kind() && !(defaultType.Kind() == reflect.Slice && valueType.Kind() == reflect.Array)) {
				return false
			}
		}
	}
	return true
}

func fieldValueMatchesKind(value any, kind string) bool {
	switch kind {
	case "number", "press-duration":
		return isJSONNumber(value)
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "parameters", "string-list", "object-list", "random-generator-list", "form-control-list", "multi-click-list", "file-list", "insert-data-list", "data-mapping-list", "export-field-order":
		return isJSONArray(value)
	case "export-field-mappings":
		return isJSONArray(value) || anyMap(value) != nil
	case "json", "condition-builder", "selector-action", "dynamic-capture", "detail-merge", "export-preview":
		return true
	default:
		_, ok := value.(string)
		return ok
	}
}

func isJSONNumber(value any) bool {
	switch typed := value.(type) {
	case json.Number:
		_, err := typed.Float64()
		return err == nil
	case float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	default:
		return false
	}
}

func isJSONArray(value any) bool {
	if value == nil {
		return false
	}
	return reflect.TypeOf(value).Kind() == reflect.Slice || reflect.TypeOf(value).Kind() == reflect.Array
}

func emptyRequiredValue(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	}
	return false
}

func visibleConditionMatches(condition map[string]any, config map[string]any) bool {
	if condition == nil {
		return true
	}
	op := stringValue(condition["op"])
	key := stringValue(condition["key"])
	value := config[key]
	switch op {
	case "equals":
		return jsonValuesEqual(value, condition["value"])
	case "notEquals":
		return !jsonValuesEqual(value, condition["value"])
	case "emptyOrEquals":
		return emptyRequiredValue(value) || jsonValuesEqual(value, condition["value"])
	case "in", "notIn":
		matched := false
		for _, candidate := range anySlice(condition["values"]) {
			if jsonValuesEqual(value, candidate) {
				matched = true
				break
			}
		}
		return matched == (op == "in")
	case "bool":
		matched, _ := value.(bool)
		return matched
	case "notBool":
		matched, _ := value.(bool)
		return !matched
	case "empty":
		return emptyRequiredValue(value)
	case "hasObject":
		object, ok := value.(map[string]any)
		return ok && len(object) > 0
	case "all", "any":
		conditions := anySlice(condition["conditions"])
		if op == "all" {
			for _, candidate := range conditions {
				if !visibleConditionMatches(anyMap(candidate), config) {
					return false
				}
			}
			return true
		}
		for _, candidate := range conditions {
			if visibleConditionMatches(anyMap(candidate), config) {
				return true
			}
		}
		return false
	case "custom":
		return false
	default:
		return false
	}
}

func jsonValuesEqual(left, right any) bool {
	leftNumber, leftOK := floatValue(left)
	rightNumber, rightOK := floatValue(right)
	if leftOK && rightOK {
		return leftNumber == rightNumber
	}
	return reflect.DeepEqual(left, right)
}

func floatValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		result, err := typed.Float64()
		return result, err == nil
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	default:
		text, err := strconv.ParseFloat(fmt.Sprint(value), 64)
		return text, err == nil
	}
}

func anySlice(value any) []any {
	if value == nil {
		return nil
	}
	reflected := reflect.ValueOf(value)
	if reflected.Kind() != reflect.Slice && reflected.Kind() != reflect.Array {
		return nil
	}
	result := make([]any, 0, reflected.Len())
	for index := 0; index < reflected.Len(); index++ {
		result = append(result, reflected.Index(index).Interface())
	}
	return result
}

func anyMap(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return nil
}

func stringValue(value any) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	return ""
}

func reportFromFindings(findings []sharedrpa.ValidationFinding) sharedrpa.ValidationReport {
	for index := range findings {
		findings[index] = boundedFinding(findings[index])
	}
	sort.SliceStable(findings, func(left, right int) bool {
		return findingKey(findings[left]) < findingKey(findings[right])
	})
	unique := findings[:0]
	for _, item := range findings {
		if len(unique) > 0 && reflect.DeepEqual(unique[len(unique)-1], item) {
			continue
		}
		unique = append(unique, item)
	}
	findings = unique
	if len(findings) > 1024 {
		findings = append(findings[:1023], finding("findings_truncated", "error", fmt.Sprintf("validation produced more than %d unique findings", 1024)))
	}
	report := sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", Findings: findings, ApplyEnabled: true, BlockingReasons: []string{}}
	for _, item := range findings {
		if item.Severity == "error" {
			report.Status = "error"
			report.ApplyEnabled = false
			if len(report.BlockingReasons) < 256 {
				report.BlockingReasons = append(report.BlockingReasons, truncateRunes(item.Message, 2048))
			}
		} else if report.Status == "pass" {
			report.Status = "warning"
		}
	}
	return report
}

func findingKey(item sharedrpa.ValidationFinding) string {
	return item.Severity + "\x00" + item.Code + "\x00" + item.OperationID + "\x00" + item.NodeID + "\x00" + item.EdgeID + "\x00" + item.ConfigPath + "\x00" + item.Message + "\x00" + item.Action
}

func boundedFinding(item sharedrpa.ValidationFinding) sharedrpa.ValidationFinding {
	item.Code = truncateRunes(item.Code, 128)
	item.OperationID = truncateRunes(item.OperationID, 128)
	item.NodeID = truncateRunes(item.NodeID, 128)
	item.EdgeID = truncateRunes(item.EdgeID, 256)
	item.ConfigPath = truncateRunes(item.ConfigPath, 1024)
	item.Message = truncateRunes(item.Message, 4096)
	item.Action = truncateRunes(item.Action, 2048)
	return item
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func finding(code, severity, message string) sharedrpa.ValidationFinding {
	return sharedrpa.ValidationFinding{Code: code, Severity: severity, Message: message, Action: "Resolve " + code + " before applying the workflow patch"}
}

func nodeFinding(code, nodeID, configPath, message string) sharedrpa.ValidationFinding {
	item := finding(code, "error", message)
	item.NodeID = nodeID
	item.ConfigPath = configPath
	return item
}

func edgeFinding(code, edgeID, message string) sharedrpa.ValidationFinding {
	item := finding(code, "error", message)
	item.EdgeID = edgeID
	return item
}

func validateContractSchema(name string, value any) error {
	schema, err := sharedrpa.CompileSchema(name)
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return err
	}
	if err := schema.Validate(document); err != nil {
		return fmt.Errorf("%s validation failed: %w", name, err)
	}
	return nil
}
