package authorization

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	sharedrpa "trace-browser/shared/rpa"
)

const (
	maxDependencyDepth = 5
	maxDependencies    = 64
	maxDependencyBytes = 2 << 20
)

var (
	templatePattern          = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.:@-]+)\s*\}\}`)
	workflowCallPattern      = regexp.MustCompile(`(?s)automaExecWorkflow\s*\(\s*(?:\{.*?(?:workflowId|workflow|id)\s*:\s*)?["']([^"']+)["']`)
	workflowCallTokenPattern = regexp.MustCompile(`automaExecWorkflow\s*\(`)
	dependencyCatalogOnce    sync.Once
	dependencyCatalogNodes   map[string]sharedrpa.CatalogNode
	dependencyCatalogErr     error
)

type dependencyBuilder struct {
	data       RunSnapshotData
	items      map[string]DependencySnapshot
	totalBytes int
	rendered   map[string]string
}

func buildDependencyClosure(req InteractiveRunRequest, data RunSnapshotData, variables map[string]any) (map[string]DependencySnapshot, map[string]string, error) {
	rootCanonical, err := sharedrpa.CanonicalJSON(req.Definition)
	if err != nil {
		return nil, nil, fmt.Errorf("canonicalize root dependency definition: %w", err)
	}
	if len(rootCanonical) > maxDependencyBytes {
		return nil, nil, newError(CodeDependencyLimit, "dependency closure exceeds 2MB canonical JSON", false, nil)
	}
	builder := &dependencyBuilder{data: data, items: map[string]DependencySnapshot{}, totalBytes: len(rootCanonical), rendered: map[string]string{}}
	active := map[string]bool{"workflow:" + req.WorkflowID: true}
	if err := builder.walkDefinition(req.WorkflowID, "root", req.Definition, req.Mode, req.StartNodeID, variables, 0, active); err != nil {
		return nil, nil, err
	}
	return builder.items, builder.rendered, nil
}

func (b *dependencyBuilder) walkDefinition(ownerID, callPath string, definition sharedrpa.WorkflowDefinition, mode InteractiveRunMode, start string, variables map[string]any, depth int, active map[string]bool) error {
	if depth > maxDependencyDepth {
		return newError(CodeDependencyLimit, "nested workflow depth exceeds five", false, nil)
	}
	projection, err := projectReachable(ownerID, callPath, definition, mode, start)
	if err != nil {
		return err
	}
	reachable := make(map[string]bool, len(projection.NodeIDs))
	for _, id := range projection.NodeIDs {
		reachable[id] = true
	}
	for _, node := range definition.Nodes {
		if !reachable[node.ID] || boolValue(node.Config["disableBlock"]) {
			continue
		}
		nodePath := callPath + "/" + node.ID
		switch node.Type {
		case "execute-workflow":
			raw := stringValue(node.Config["workflowId"])
			if dependencyTargetMayMutate(definition, projection, node.ID, raw) {
				return newError(CodeDynamicDependency, "workflow dependency can change after runtime mutation", false, nil)
			}
			id, renderErr := b.renderDependencyID(raw, nodePath+":workflowId", variables)
			if renderErr != nil {
				return renderErr
			}
			if err := b.addWorkflow(id, nodePath, node.Config, variables, depth+1, active); err != nil {
				return err
			}
		case "blocks-group", "block-package":
			raw := firstString(node.Config["packageId"], node.Config["packageID"], node.Config["package"])
			if strings.TrimSpace(raw) != "" {
				if dependencyTargetMayMutate(definition, projection, node.ID, raw) {
					return newError(CodeDynamicDependency, "package dependency can change after runtime mutation", false, nil)
				}
				id, renderErr := b.renderDependencyID(raw, nodePath+":packageId", variables)
				if renderErr != nil {
					return renderErr
				}
				if err := b.addPackage(ownerID, id, nodePath, variables, depth+1, active); err != nil {
					return err
				}
			} else if blocks := listValue(node.Config["blocks"]); len(blocks) > 0 {
				inline := inlineBlocksDefinition(blocks)
				if err := b.addInline(ownerID, node.ID, nodePath, inline, variables, depth+1, active); err != nil {
					return err
				}
			}
		case "javascript-code":
			if err := b.addScriptWorkflowCalls(stringValue(node.Config["code"]), nodePath, variables, depth, active); err != nil {
				return err
			}
		case "create-element":
			if err := b.addScriptWorkflowCalls(stringValue(node.Config["javascript"]), nodePath, variables, depth, active); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *dependencyBuilder) addWorkflow(id, callPath string, config map[string]any, parentVariables map[string]any, depth int, active map[string]bool) error {
	workflow, ok := b.data.Workflows[id]
	if !ok {
		return newError(CodeDynamicDependency, "referenced workflow is unavailable: "+id, false, nil)
	}
	key := "workflow:" + id
	if active[key] {
		return newError(CodeDependencyCycle, "workflow dependency cycle detected: "+id, false, nil)
	}
	definition, err := dependencyDefinition(workflow.Definition, workflow.DefinitionJSON, "workflow", id)
	if err != nil {
		return err
	}
	projection, err := projectDependencyReachable(id, callPath, definition)
	if err != nil {
		return err
	}
	if err := b.record(DependencySnapshot{Key: key, Kind: "workflow", ID: id, WorkflowID: id, Name: workflow.Name, Definition: definition, CallPaths: []string{callPath}, Reachable: projection}); err != nil {
		return err
	}
	next := copyActive(active)
	next[key] = true
	if len(definition.Nodes) == 0 {
		return nil
	}
	return b.walkDefinition(id, callPath, definition, InteractiveRunWorkflow, "", childWorkflowInitialVariables(definition, config, parentVariables), depth, next)
}

func (b *dependencyBuilder) addPackage(ownerID, id, callPath string, variables map[string]any, depth int, active map[string]bool) error {
	pkg, ok := b.data.Packages[id]
	if !ok || pkg.WorkflowID != ownerID {
		return newError(CodeDynamicDependency, "referenced package is unavailable for workflow: "+id, false, nil)
	}
	key := "package:" + id
	if active[key] {
		return newError(CodeDependencyCycle, "package dependency cycle detected: "+id, false, nil)
	}
	definition, err := dependencyDefinition(pkg.Definition, pkg.DefinitionJSON, "package", id)
	if err != nil {
		return err
	}
	projection, err := projectDependencyReachable(ownerID, callPath, definition)
	if err != nil {
		return err
	}
	if err := b.record(DependencySnapshot{Key: key, Kind: "package", ID: id, WorkflowID: ownerID, Name: pkg.Name, PackageType: pkg.PackageType, Definition: definition, CallPaths: []string{callPath}, Reachable: projection}); err != nil {
		return err
	}
	next := copyActive(active)
	next[key] = true
	if len(definition.Nodes) == 0 {
		return nil
	}
	return b.walkDefinition(ownerID, callPath, definition, InteractiveRunWorkflow, "", variables, depth, next)
}

func (b *dependencyBuilder) addInline(ownerID, nodeID, callPath string, definition sharedrpa.WorkflowDefinition, variables map[string]any, depth int, active map[string]bool) error {
	key := "inline:" + ownerID + ":" + sha256Hex([]byte(callPath))
	if active[key] {
		return newError(CodeDependencyCycle, "inline package cycle detected", false, nil)
	}
	projection, err := projectReachable(ownerID, callPath, definition, InteractiveRunWorkflow, "")
	if err != nil {
		return err
	}
	if err := b.record(DependencySnapshot{Key: key, Kind: "inline", ID: nodeID, WorkflowID: ownerID, Name: nodeID, Definition: definition, CallPaths: []string{callPath}, Reachable: projection}); err != nil {
		return err
	}
	next := copyActive(active)
	next[key] = true
	return b.walkDefinition(ownerID, callPath, definition, InteractiveRunWorkflow, "", variables, depth, next)
}

func (b *dependencyBuilder) addScriptWorkflowCalls(code, callPath string, variables map[string]any, depth int, active map[string]bool) error {
	all := workflowCallTokenPattern.FindAllStringIndex(code, -1)
	matches := workflowCallPattern.FindAllStringSubmatch(code, -1)
	if len(all) != len(matches) {
		return newError(CodeDynamicDependency, "runtime-selected workflow dependency is not finite", false, nil)
	}
	for index, match := range matches {
		id, err := b.renderDependencyID(match[1], fmt.Sprintf("%s:automaExecWorkflow:%d", callPath, index), variables)
		if err != nil {
			return err
		}
		if err := b.addWorkflow(id, fmt.Sprintf("%s/js-call-%d", callPath, index), nil, variables, depth+1, active); err != nil {
			return err
		}
	}
	return nil
}

func (b *dependencyBuilder) renderDependencyID(raw, key string, variables map[string]any) (string, error) {
	rendered := templatePattern.ReplaceAllStringFunc(raw, func(token string) string {
		match := templatePattern.FindStringSubmatch(token)
		if len(match) != 2 {
			return token
		}
		value, ok := lookupInitialValue(variables, match[1])
		if !ok {
			return token
		}
		return stringValue(value)
	})
	if strings.TrimSpace(rendered) == "" || templatePattern.MatchString(rendered) {
		return "", newError(CodeDynamicDependency, "dependency target cannot be rendered from frozen initial values", false, nil)
	}
	b.rendered[key] = rendered
	return strings.TrimSpace(rendered), nil
}

func (b *dependencyBuilder) record(item DependencySnapshot) error {
	existing, exists := b.items[item.Key]
	if exists {
		existing.CallPaths = append(existing.CallPaths, item.CallPaths...)
		sort.Strings(existing.CallPaths)
		existing.CallPaths = uniqueStrings(existing.CallPaths)
		b.items[item.Key] = existing
		return nil
	}
	if len(b.items)+1 >= maxDependencies {
		return newError(CodeDependencyLimit, "dependency closure exceeds 64 definitions and packages", false, nil)
	}
	canonical, err := sharedrpa.CanonicalJSON(item.Definition)
	if err != nil {
		return fmt.Errorf("canonicalize dependency %s: %w", item.Key, err)
	}
	b.totalBytes += len(canonical)
	if b.totalBytes > maxDependencyBytes {
		return newError(CodeDependencyLimit, "dependency closure exceeds 2MB canonical JSON", false, nil)
	}
	item.ExecutionHash, err = sharedrpa.ExecutionHash(item.Definition)
	if err != nil {
		return err
	}
	b.items[item.Key] = item
	return nil
}

func inlineBlocksDefinition(blocks []any) sharedrpa.WorkflowDefinition {
	definition := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	for index, value := range blocks {
		block := mapValue(value)
		id := strings.TrimSpace(firstString(block["itemId"], block["nodeId"]))
		if id == "" {
			id = fmt.Sprintf("group-node-%03d", index+1)
		}
		nodeType := strings.TrimSpace(firstString(block["type"], block["label"], block["id"]))
		if nodeType == "blocks-group-2" {
			nodeType = "blocks-group"
		}
		config := mapValue(block["data"])
		if len(config) == 0 {
			config = mapValue(block["config"])
		}
		definition.Nodes = append(definition.Nodes, sharedrpa.WorkflowNode{ID: id, Type: nodeType, Label: nodeType, Config: cloneMap(config)})
		if index > 0 {
			definition.Edges = append(definition.Edges, sharedrpa.WorkflowEdge{ID: fmt.Sprintf("group-edge-%03d", index), Source: definition.Nodes[index-1].ID, Target: id, EdgeType: "normal"})
		}
	}
	return definition
}

func childWorkflowInitialVariables(definition sharedrpa.WorkflowDefinition, config, parent map[string]any) map[string]any {
	result := make(map[string]any, len(definition.Variables))
	for key, value := range definition.Variables {
		result[key] = value
	}
	for _, key := range []string{"variables", "data"} {
		for name, value := range mapValue(config[key]) {
			if strings.TrimSpace(name) != "" {
				result[name] = value
			}
		}
	}
	if boolValue(config["insertAllVars"]) {
		for name, value := range parent {
			if !strings.HasPrefix(name, "__") {
				result[name] = value
			}
		}
	} else {
		for _, name := range strings.Split(stringValue(config["insertVars"]), ",") {
			name = strings.TrimSpace(name)
			if value, ok := parent[name]; ok && name != "" {
				result[name] = value
			}
		}
	}
	globalData := map[string]any{}
	if boolValue(config["insertAllGlobalData"]) {
		for key, value := range mapValue(parent["__globalData"]) {
			globalData[key] = value
		}
	}
	switch value := config["globalData"].(type) {
	case string:
		_ = json.Unmarshal([]byte(value), &globalData)
	case map[string]any:
		for key, item := range value {
			globalData[key] = item
		}
	}
	if len(globalData) > 0 {
		result["__globalData"] = globalData
	}
	return result
}

func dependencyTargetMayMutate(definition sharedrpa.WorkflowDefinition, projection ReachableRiskProjection, carrierID, raw string) bool {
	references := templatePattern.FindAllStringSubmatch(raw, -1)
	if len(references) == 0 {
		return false
	}
	names := map[string]bool{}
	for _, reference := range references {
		if len(reference) != 2 {
			continue
		}
		name := strings.ReplaceAll(strings.TrimSpace(reference[1]), "@", ".")
		name = strings.TrimPrefix(name, "variables.")
		names[name] = true
	}
	reachable := map[string]bool{}
	for _, id := range projection.NodeIDs {
		reachable[id] = true
	}
	reverse := map[string][]string{}
	for _, edge := range definition.Edges {
		if reachable[edge.Source] && reachable[edge.Target] {
			reverse[edge.Target] = append(reverse[edge.Target], edge.Source)
		}
	}
	nodes := map[string]sharedrpa.WorkflowNode{}
	for _, node := range definition.Nodes {
		nodes[node.ID] = node
	}
	seen := map[string]bool{carrierID: true}
	queue := append([]string(nil), reverse[carrierID]...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		if nodeCanMutateDependency(nodes[id], names) {
			return true
		}
		queue = append(queue, reverse[id]...)
	}
	return false
}

func nodeCanMutateDependency(node sharedrpa.WorkflowNode, names map[string]bool) bool {
	catalogNode, known := dependencyCatalogNode(node.Type)
	if !known || strings.TrimSpace(catalogNode.RunnerHandler) == "" {
		return true
	}
	for name := range names {
		if strings.HasPrefix(name, "__") {
			switch node.Type {
			case "trigger", "delay", "note", "conditions", "element-exists":
				continue
			default:
				return true
			}
		}
	}
	switch node.Type {
	case "javascript-code", "create-element", "insert-data", "delete-data", "slice-variable", "increase-variable", "regex-variable", "data-mapping", "sort-data", "random-generator", "parameter-prompt":
		return true
	}
	return configAssignsDependency(node.Config, names)
}

func configAssignsDependency(value any, names map[string]bool) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if dependencyWriterConfigKey(key) && names[strings.TrimSpace(stringValue(item))] {
				return true
			}
			if configAssignsDependency(item, names) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if configAssignsDependency(item, names) {
				return true
			}
		}
	}
	return false
}

func dependencyWriterConfigKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	switch normalized {
	case "variablename", "name", "assignvariablename", "saveto", "outputvariablename", "detailvariablename", "skuvariablename", "loopid":
		return true
	default:
		return strings.HasSuffix(normalized, "variablename")
	}
}

func dependencyCatalogNode(nodeType string) (sharedrpa.CatalogNode, bool) {
	dependencyCatalogOnce.Do(func() {
		catalog, err := sharedrpa.LoadCatalog()
		if err != nil {
			dependencyCatalogErr = err
			return
		}
		dependencyCatalogNodes = make(map[string]sharedrpa.CatalogNode, len(catalog.Nodes))
		for _, node := range catalog.Nodes {
			dependencyCatalogNodes[node.Type] = node
		}
	})
	if dependencyCatalogErr != nil {
		return sharedrpa.CatalogNode{}, false
	}
	node, ok := dependencyCatalogNodes[nodeType]
	return node, ok
}

func lookupInitialValue(values map[string]any, expression string) (any, bool) {
	expression = strings.ReplaceAll(strings.TrimSpace(expression), "@", ".")
	if value, ok := values[expression]; ok {
		return value, true
	}
	expression = strings.TrimPrefix(expression, "variables.")
	parts := strings.Split(expression, ".")
	var current any = values
	for _, part := range parts {
		mapped, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = mapped[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func boolValue(value any) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	return strings.EqualFold(strings.TrimSpace(stringValue(value)), "true")
}

func listValue(value any) []any {
	if typed, ok := value.([]any); ok {
		return typed
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var result []any
	_ = json.Unmarshal(data, &result)
	return result
}

func firstString(values ...any) string {
	for _, value := range values {
		if text := strings.TrimSpace(stringValue(value)); text != "" {
			return text
		}
	}
	return ""
}

func copyActive(input map[string]bool) map[string]bool {
	result := make(map[string]bool, len(input)+1)
	for key, value := range input {
		result[key] = value
	}
	return result
}

func uniqueStrings(values []string) []string {
	result := values[:0]
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}

func projectDependencyReachable(ownerID, callPath string, definition sharedrpa.WorkflowDefinition) (ReachableRiskProjection, error) {
	if len(definition.Nodes) == 0 {
		return ReachableRiskProjection{OwnerID: ownerID, CallPath: callPath, NodeIDs: []string{}, ExecutionMode: string(InteractiveRunWorkflow)}, nil
	}
	return projectReachable(ownerID, callPath, definition, InteractiveRunWorkflow, "")
}

func dependencyDefinition(definition sharedrpa.WorkflowDefinition, raw, kind, id string) (sharedrpa.WorkflowDefinition, error) {
	if strings.TrimSpace(raw) == "" {
		return cloneDefinition(definition), nil
	}
	var decoded sharedrpa.WorkflowDefinition
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return sharedrpa.WorkflowDefinition{}, newError(CodeDynamicDependency, fmt.Sprintf("reachable %s definition is invalid: %s", kind, id), false, err)
	}
	if decoded.Nodes == nil {
		decoded.Nodes = []sharedrpa.WorkflowNode{}
	}
	if decoded.Edges == nil {
		decoded.Edges = []sharedrpa.WorkflowEdge{}
	}
	if decoded.Variables == nil {
		decoded.Variables = map[string]string{}
	}
	if decoded.Settings == nil {
		decoded.Settings = map[string]string{}
	}
	return decoded, nil
}
