package authorization

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type RiskLevel string

const (
	RiskLow        RiskLevel = "low"
	RiskMedium     RiskLevel = "medium"
	RiskHigh       RiskLevel = "high"
	RiskProhibited RiskLevel = "prohibited"
)

type RiskFinding struct {
	ActionID      string    `json:"actionId"`
	Risk          RiskLevel `json:"risk"`
	Effect        string    `json:"effect"`
	OwnerID       string    `json:"ownerId"`
	CallPath      string    `json:"callPath"`
	NodeID        string    `json:"nodeId"`
	NodeType      string    `json:"nodeType"`
	BindingRole   string    `json:"bindingRole,omitempty"`
	ConfigPath    string    `json:"configPath,omitempty"`
	ActionOrdinal int       `json:"actionOrdinal"`
	TargetSummary string    `json:"targetSummary"`
}

type RiskAssessment struct {
	Level     RiskLevel     `json:"level"`
	Findings  []RiskFinding `json:"findings"`
	ActionIDs []string      `json:"actionIds"`
}

type RiskInput struct {
	Definition          sharedrpa.WorkflowDefinition
	CatalogHash         string
	RootReachable       ReachableRiskProjection
	Dependencies        map[string]DependencySnapshot
	BindingVerification grounding.BindingVerification
	TargetOrigin        string
	InitialValues       map[string]any
	Settings            map[string]any
}

type RiskPolicy interface {
	Assess(context.Context, RiskInput) (RiskAssessment, error)
}

type CatalogRiskPolicy struct {
	catalog sharedrpa.NodeCatalog
}

var highRiskAuthorizationNodeTypes = map[string]struct{}{
	"email":              {},
	"cookie":             {},
	"reset-browser-data": {},
	"javascript-code":    {},
	"create-element":     {},
	"blocks-group":       {},
	"block-package":      {},
}

func NewCatalogRiskPolicy(catalog sharedrpa.NodeCatalog) *CatalogRiskPolicy {
	return &CatalogRiskPolicy{catalog: catalog}
}

func DefaultRiskPolicy() (*CatalogRiskPolicy, error) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		return nil, err
	}
	return NewCatalogRiskPolicy(catalog), nil
}

func AssessReachableRisk(ctx context.Context, policy RiskPolicy, snapshot RunStartSnapshot) (RiskAssessment, error) {
	if policy == nil {
		return RiskAssessment{}, fmt.Errorf("risk policy is required")
	}
	return policy.Assess(ctx, RiskInput{
		Definition: snapshot.Definition, CatalogHash: snapshot.CatalogHash, RootReachable: snapshot.Reachable,
		Dependencies: snapshot.Dependencies, BindingVerification: snapshot.BindingVerification,
		TargetOrigin: snapshot.TargetOrigin, InitialValues: snapshot.InitialVariables, Settings: snapshot.Settings,
	})
}

func (p *CatalogRiskPolicy) Assess(ctx context.Context, input RiskInput) (RiskAssessment, error) {
	if err := ctx.Err(); err != nil {
		return RiskAssessment{}, err
	}
	if p == nil || len(p.catalog.Nodes) == 0 {
		return RiskAssessment{}, fmt.Errorf("risk catalog is unavailable")
	}
	if input.CatalogHash != "" && input.CatalogHash != sharedrpa.CatalogHash() {
		return RiskAssessment{}, fmt.Errorf("risk catalog hash mismatch")
	}
	findings, err := p.assessDefinition(input.Definition, input.RootReachable, input, input.RootReachable.CallPath)
	if err != nil {
		return RiskAssessment{}, err
	}
	keys := make([]string, 0, len(input.Dependencies))
	for key := range input.Dependencies {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		dependency := input.Dependencies[key]
		for _, callPath := range dependency.CallPaths {
			projection := dependency.Reachable
			projection.CallPath = callPath
			child, childErr := p.assessDefinition(dependency.Definition, projection, input, callPath)
			if childErr != nil {
				return RiskAssessment{}, childErr
			}
			findings = append(findings, child...)
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].ActionID != findings[j].ActionID {
			return findings[i].ActionID < findings[j].ActionID
		}
		return findings[i].Risk < findings[j].Risk
	})
	assessment := RiskAssessment{Level: RiskLow, Findings: findings, ActionIDs: make([]string, 0, len(findings))}
	for _, finding := range findings {
		assessment.ActionIDs = append(assessment.ActionIDs, finding.ActionID)
		assessment.Level = maxRisk(assessment.Level, finding.Risk)
	}
	return assessment, nil
}

func (p *CatalogRiskPolicy) assessDefinition(definition sharedrpa.WorkflowDefinition, projection ReachableRiskProjection, input RiskInput, callPath string) ([]RiskFinding, error) {
	reachable := make(map[string]bool, len(projection.NodeIDs))
	for _, id := range projection.NodeIDs {
		reachable[id] = true
	}
	bindings := bindingsForProjection(input.BindingVerification.Results, projection.OwnerID, callPath)
	findings := []RiskFinding{}
	for _, node := range definition.Nodes {
		if !reachable[node.ID] || boolValue(node.Config["disableBlock"]) {
			continue
		}
		catalogNode, ok := catalogRiskNode(p.catalog, node.Type)
		if !ok {
			return nil, newError(CodePolicyProhibited, "reachable node type is absent from the risk catalog: "+node.Type, false, nil)
		}
		renderedConfig, unresolvedTemplate := renderRiskConfig(node.Config, input.InitialValues)
		node.Config = mapValue(renderedConfig)
		actions := riskActionsForNode(node, bindings[node.ID])
		for ordinal, action := range actions {
			risk, effect := riskForAction(catalogNode, node, action, input.Settings)
			if unresolvedTemplate {
				risk = maxRisk(risk, RiskHigh)
			}
			finding, err := makeRiskFinding(projection.OwnerID, callPath, input.TargetOrigin, node, action, ordinal, risk, effect)
			if err != nil {
				return nil, err
			}
			if risk != RiskLow {
				findings = append(findings, finding)
			}
		}
	}
	return findings, nil
}

func renderRiskConfig(value any, values map[string]any) (any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		unresolved := false
		for key, item := range typed {
			rendered, itemUnresolved := renderRiskConfig(item, values)
			result[key] = rendered
			unresolved = unresolved || itemUnresolved
		}
		return result, unresolved
	case []any:
		result := make([]any, len(typed))
		unresolved := false
		for index, item := range typed {
			rendered, itemUnresolved := renderRiskConfig(item, values)
			result[index] = rendered
			unresolved = unresolved || itemUnresolved
		}
		return result, unresolved
	case string:
		trimmed := strings.TrimSpace(typed)
		if match := templatePattern.FindStringSubmatch(trimmed); len(match) == 2 && match[0] == trimmed {
			if resolved, ok := lookupInitialValue(values, match[1]); ok {
				return resolved, false
			}
			return typed, true
		}
		unresolved := false
		rendered := templatePattern.ReplaceAllStringFunc(typed, func(token string) string {
			match := templatePattern.FindStringSubmatch(token)
			if len(match) != 2 {
				unresolved = true
				return token
			}
			resolved, ok := lookupInitialValue(values, match[1])
			if !ok {
				unresolved = true
				return token
			}
			return stringValue(resolved)
		})
		return rendered, unresolved
	default:
		return value, false
	}
}

type riskAction struct {
	BindingRole string
	ConfigPath  string
	Semantic    string
	Tag         string
	Role        string
	Config      any
}

func riskActionsForNode(node sharedrpa.WorkflowNode, bindings []grounding.BindingResult) []riskAction {
	actions := make([]riskAction, 0, len(bindings)+1)
	for _, binding := range bindings {
		actions = append(actions, riskActionFromBinding(node, binding))
	}
	if len(actions) == 0 {
		switch node.Type {
		case "forms":
			for index, field := range listValue(node.Config["formFields"]) {
				mapped := mapValue(field)
				actions = append(actions, riskAction{BindingRole: "form-control", ConfigPath: fmt.Sprintf("/config/formFields/%d/selector", index), Semantic: formFieldSemantic(mapped), Config: mapped})
			}
		case "event-click":
			for index, click := range listValue(node.Config["multiClicks"]) {
				actions = append(actions, riskAction{BindingRole: "ordered-click-target", ConfigPath: fmt.Sprintf("/config/multiClicks/%d/selector", index), Semantic: selectorSemantic(mapValue(click)), Config: click})
			}
		}
	}
	if len(actions) == 0 {
		actions = append(actions, riskAction{Semantic: selectorSemantic(node.Config), Config: node.Config})
	}
	return actions
}

func riskActionFromBinding(node sharedrpa.WorkflowNode, binding grounding.BindingResult) riskAction {
	pointer := strings.TrimPrefix(binding.ConfigPath, "/config")
	config := valueAtPointer(node.Config, pointer)
	semantic := binding.Semantic
	if semantic == "" {
		if strings.Contains(pointer, "/formFields/") {
			if field := mapValue(valueAtPointer(node.Config, strings.TrimSuffix(pointer, "/selector"))); len(field) > 0 {
				config = field
				semantic = formFieldSemantic(field)
			}
		} else if strings.Contains(pointer, "/multiClicks/") {
			if click := mapValue(valueAtPointer(node.Config, strings.TrimSuffix(pointer, "/selector"))); len(click) > 0 {
				config = click
				semantic = selectorSemantic(click)
			}
		} else {
			semantic = selectorSemantic(map[string]any{"selector": config})
		}
	}
	return riskAction{
		BindingRole: binding.BindingRole, ConfigPath: binding.ConfigPath,
		Semantic: semantic, Tag: binding.Tag, Role: binding.Role, Config: config,
	}
}

func riskForAction(catalogNode sharedrpa.CatalogNode, node sharedrpa.WorkflowNode, action riskAction, settings map[string]any) (RiskLevel, string) {
	risk := RiskLevel(catalogNode.AI.MinimumRisk)
	if _, requiresAuthorization := highRiskAuthorizationNodeTypes[node.Type]; requiresAuthorization {
		risk = RiskHigh
	}
	effect := defaultEffect(node.Type, action.Semantic)
	for _, rule := range catalogNode.AI.RiskRules {
		when := mapValue(rule["when"])
		if !riskRuleMatches(when, node.Config, settings, action.Semantic) {
			continue
		}
		risk = maxRisk(risk, RiskLevel(stringValue(rule["risk"])))
		if candidate := strings.TrimSpace(stringValue(rule["effect"])); candidate != "" {
			effect = candidate
		}
	}
	switch action.Semantic {
	case "submit", "purchase", "delete", "final-confirmation":
		risk = maxRisk(risk, RiskHigh)
	case "captcha", "security-control", "turnstile":
		// 用户手动放置的 Turnstile/验证码宿主点击（Trace 选择器提供的官方
		// coordinate-click 捕获模式）是产品功能，AI 生成的节点运行权利与
		// 手动放置一致；因此不做无条件禁止，统一降为高风险、运行前显式确认。
		// 凭据窃取/远程脚本/CAPTCHA 解算类内容在 patch 校验层
		// （forbiddenAIScriptTokens / protectedAIConfigRoots）硬禁止。
		risk = maxRisk(risk, RiskHigh)
	}
	if node.Type == "forms" && action.Semantic == "ambiguous-final" {
		risk = maxRisk(risk, RiskHigh)
	}
	return risk, effect
}

func makeRiskFinding(ownerID, callPath, origin string, node sharedrpa.WorkflowNode, action riskAction, ordinal int, risk RiskLevel, effect string) (RiskFinding, error) {
	projection := struct {
		OwnerID, CallPath, NodeID, Effect, Origin, BindingRole, ConfigPath string
		Ordinal                                                            int
		Config                                                             any
	}{ownerID, callPath, node.ID, effect, origin, action.BindingRole, action.ConfigPath, ordinal, action.Config}
	actionID, err := hashCanonical(projection)
	if err != nil {
		return RiskFinding{}, fmt.Errorf("hash risk action: %w", err)
	}
	summaryParts := []string{}
	if action.Semantic != "" {
		summaryParts = append(summaryParts, action.Semantic)
	}
	if action.Role != "" && action.Role != action.Semantic {
		summaryParts = append(summaryParts, action.Role)
	}
	if action.Tag != "" && action.Tag != action.Role {
		summaryParts = append(summaryParts, action.Tag)
	}
	if len(summaryParts) == 0 {
		summaryParts = append(summaryParts, node.Type)
	}
	if origin != "" {
		summaryParts = append(summaryParts, origin)
	}
	return RiskFinding{
		ActionID: actionID, Risk: risk, Effect: effect, OwnerID: ownerID, CallPath: callPath,
		NodeID: node.ID, NodeType: node.Type, BindingRole: action.BindingRole, ConfigPath: action.ConfigPath,
		ActionOrdinal: ordinal, TargetSummary: strings.Join(summaryParts, " / "),
	}, nil
}

func riskRuleMatches(when, config, settings map[string]any, semantic string) bool {
	if path := strings.TrimSpace(stringValue(when["path"])); path != "" {
		value := valueAtPointer(config, strings.TrimPrefix(path, "/config"))
		if expected, ok := when["equals"]; ok && !valuesEqual(value, expected) {
			return false
		}
		if choices := listValue(when["in"]); len(choices) > 0 && !containsValue(choices, value) {
			return false
		}
		return true
	}
	if setting := strings.TrimSpace(stringValue(when["setting"])); setting != "" {
		return valuesEqual(settings[setting], when["equals"])
	}
	if semantics := listValue(when["resolvedSemantic"]); len(semantics) > 0 {
		return containsValue(semantics, semantic)
	}
	return false
}

func bindingsForProjection(results []grounding.BindingResult, ownerID, callPath string) map[string][]grounding.BindingResult {
	grouped := map[string][]grounding.BindingResult{}
	for _, result := range results {
		if result.OwnerID != "" && result.OwnerID != ownerID {
			continue
		}
		if result.CallPath != "" && result.CallPath != callPath {
			continue
		}
		grouped[result.NodeID] = append(grouped[result.NodeID], result)
	}
	for nodeID := range grouped {
		sort.Slice(grouped[nodeID], func(i, j int) bool { return grouped[nodeID][i].ConfigPath < grouped[nodeID][j].ConfigPath })
	}
	return grouped
}

func catalogRiskNode(catalog sharedrpa.NodeCatalog, nodeType string) (sharedrpa.CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return sharedrpa.CatalogNode{}, false
}

func maxRisk(left, right RiskLevel) RiskLevel {
	if riskRank(right) > riskRank(left) {
		return right
	}
	return left
}

func riskRank(level RiskLevel) int {
	switch level {
	case RiskMedium:
		return 1
	case RiskHigh:
		return 2
	case RiskProhibited:
		return 3
	default:
		return 0
	}
}

func defaultEffect(nodeType, semantic string) string {
	if semantic == "submit" || semantic == "purchase" || semantic == "delete" || semantic == "final-confirmation" {
		return semantic
	}
	switch nodeType {
	case "webhook":
		return "external-http"
	case "notification":
		return "notification"
	case "upload-file":
		return "file-upload"
	case "javascript-code", "create-element":
		return "arbitrary-script"
	case "cookie":
		return "cookie-access"
	case "reset-browser-data":
		return "browser-data-reset"
	default:
		return nodeType
	}
}

func selectorSemantic(config map[string]any) string {
	selector := strings.ToLower(firstString(config["selector"], config["targetSelector"]))
	for _, token := range []string{"captcha", "turnstile", "security"} {
		if strings.Contains(selector, token) {
			return "security-control"
		}
	}
	for _, token := range []string{"submit", "purchase", "buy", "delete", "confirm"} {
		if strings.Contains(selector, token) {
			if token == "buy" {
				return "purchase"
			}
			if token == "confirm" {
				return "final-confirmation"
			}
			return token
		}
	}
	return ""
}

func formFieldSemantic(field map[string]any) string {
	fieldType := strings.ToLower(firstString(field["type"], field["inputType"]))
	if strings.Contains(fieldType, "submit") {
		return "submit"
	}
	semantic := selectorSemantic(field)
	if semantic != "" {
		return semantic
	}
	if fieldType == "button" {
		return "ambiguous-final"
	}
	return fieldType
}

func valueAtPointer(root any, pointer string) any {
	current := root
	for _, segment := range strings.Split(strings.Trim(pointer, "/"), "/") {
		if segment == "" {
			continue
		}
		switch typed := current.(type) {
		case map[string]any:
			current = typed[segment]
		case []any:
			var index int
			if _, err := fmt.Sscanf(segment, "%d", &index); err != nil || index < 0 || index >= len(typed) {
				return nil
			}
			current = typed[index]
		default:
			return nil
		}
	}
	return current
}

func valuesEqual(left, right any) bool {
	leftJSON, _ := sharedrpa.CanonicalJSON(left)
	rightJSON, _ := sharedrpa.CanonicalJSON(right)
	return string(leftJSON) == string(rightJSON)
}

func containsValue(values []any, target any) bool {
	for _, value := range values {
		if valuesEqual(value, target) {
			return true
		}
	}
	return false
}
