package validator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

var variableTokenPattern = regexp.MustCompile(`\{\{variables\.([A-Za-z_][A-Za-z0-9_.-]*)`)

func validateVariables(definition sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog, allowedReservedDefinitions map[string]bool) []sharedrpa.ValidationFinding {
	reserved := map[string]bool{}
	for _, key := range catalog.ReservedRuntimeKeys {
		reserved[key] = true
	}
	available := map[string]bool{}
	findings := []sharedrpa.ValidationFinding{}
	variableNames := make([]string, 0, len(definition.Variables))
	for name := range definition.Variables {
		variableNames = append(variableNames, name)
	}
	sort.Strings(variableNames)
	for _, name := range variableNames {
		if strings.HasPrefix(name, "__") || reserved[name] {
			if !allowedReservedDefinitions[name] {
				findings = append(findings, finding("reserved_variable_definition", "error", fmt.Sprintf("workflow variable %q uses a reserved runtime key", name)))
			}
			continue
		}
		available[name] = true
	}
	for _, node := range definition.Nodes {
		collectProducedVariableNames(node, available, reserved, &findings)
	}
	for _, node := range definition.Nodes {
		references := map[string]bool{}
		collectVariableReferences(node.Config, references)
		names := make([]string, 0, len(references))
		for name := range references {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			root := strings.Split(name, ".")[0]
			if strings.HasPrefix(root, "__") {
				if !reserved[root] {
					findings = append(findings, nodeFinding("unknown_reserved_variable", node.ID, "", fmt.Sprintf("node %q references unknown reserved variable %q", node.ID, root)))
				}
				continue
			}
			if !available[root] {
				findings = append(findings, nodeFinding("undefined_variable", node.ID, "", fmt.Sprintf("node %q references undefined variable %q", node.ID, root)))
			}
		}
	}
	return findings
}

func collectProducedVariableNames(node sharedrpa.WorkflowNode, names, reserved map[string]bool, findings *[]sharedrpa.ValidationFinding) {
	add := func(value any) {
		name := strings.TrimSpace(stringValue(value))
		if name == "" {
			return
		}
		if strings.HasPrefix(name, "__") || reserved[name] {
			*findings = append(*findings, nodeFinding("reserved_variable_output", node.ID, "", fmt.Sprintf("node %q attempts to produce reserved variable %q", node.ID, name)))
			return
		}
		names[name] = true
	}
	validateReservedProducerNames(node.ID, node.Config, reserved, findings)
	if assigned, _ := node.Config["assignVariable"].(bool); assigned {
		add(node.Config["variableName"])
	}
	switch node.Type {
	case "random-generator":
		add(node.Config["variableName"])
		for _, output := range anySlice(node.Config["outputs"]) {
			row := anyMap(output)
			if stringValue(row["outputVariableName"]) != "" {
				add(row["outputVariableName"])
			} else if stringValue(row["variableName"]) != "" {
				add(row["variableName"])
			} else {
				add(row["name"])
			}
		}
	case "repeat-task":
		add(node.Config["loopId"])
	case "loop-data", "loop-elements":
		loopID := strings.TrimSpace(stringValue(node.Config["loopId"]))
		add(loopID)
		if loopID != "" {
			add(loopID + "Index")
			add(loopID + "Data")
		}
	case "parameter-prompt":
		for _, parameter := range anySlice(node.Config["parameters"]) {
			add(anyMap(parameter)["name"])
		}
	case "export-data":
		add(node.Config["assignVariableName"])
	case "text-split", "tab-url", "handle-download", "get-text", "attribute-value", "webhook", "save-assets", "take-screenshot", "log-data", "data-mapping", "sort-data":
		add(node.Config["variableName"])
	case "forms":
		add(node.Config["variableName"])
		for _, field := range anySlice(node.Config["formFields"]) {
			row := anyMap(field)
			if stringValue(row["variableName"]) != "" {
				add(row["variableName"])
			} else {
				add(row["saveTo"])
			}
		}
	case "insert-data":
		for _, item := range anySlice(node.Config["dataList"]) {
			row := anyMap(item)
			if stringValue(row["type"]) != "variable" {
				continue
			}
			if stringValue(row["name"]) != "" {
				add(row["name"])
			} else if stringValue(row["variableName"]) != "" {
				add(row["variableName"])
			} else {
				add(row["columnId"])
			}
		}
	}
}

func validateReservedProducerNames(nodeID string, value any, reserved map[string]bool, findings *[]sharedrpa.ValidationFinding) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			lowerKey := strings.ToLower(key)
			if lowerKey == "variablename" || lowerKey == "outputvariablename" || lowerKey == "assignvariablename" || lowerKey == "saveto" || lowerKey == "loopid" {
				name := strings.TrimSpace(stringValue(item))
				if strings.HasPrefix(name, "__") || reserved[name] {
					*findings = append(*findings, nodeFinding("reserved_variable_output", nodeID, "", fmt.Sprintf("node %q attempts to produce reserved variable %q", nodeID, name)))
				}
			}
			validateReservedProducerNames(nodeID, item, reserved, findings)
		}
	case []any:
		for _, item := range typed {
			validateReservedProducerNames(nodeID, item, reserved, findings)
		}
	}
}

func collectVariableReferences(value any, references map[string]bool) {
	switch typed := value.(type) {
	case string:
		for _, match := range variableTokenPattern.FindAllStringSubmatch(typed, -1) {
			if len(match) > 1 {
				references[match[1]] = true
			}
		}
	case map[string]any:
		for _, item := range typed {
			collectVariableReferences(item, references)
		}
	case []any:
		for _, item := range typed {
			collectVariableReferences(item, references)
		}
	}
}
