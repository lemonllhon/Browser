package rpaassistant

import (
	"fmt"
	"sort"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

const (
	maxRetrievedNodes     = 20
	maxRetrievedTemplates = 4
)

type StaticCatalog struct {
	catalog   sharedrpa.NodeCatalog
	templates sharedrpa.WorkflowTemplateCatalog
	hash      string
}

type rankedCapability struct {
	node   sharedrpa.CatalogNode
	score  int
	reason string
}

func NewStaticCatalog() (*StaticCatalog, error) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		return nil, err
	}
	templates, err := sharedrpa.LoadWorkflowTemplates()
	if err != nil {
		return nil, err
	}
	return &StaticCatalog{catalog: catalog, templates: templates, hash: sharedrpa.CatalogHash()}, nil
}

func (c *StaticCatalog) Hash() string {
	if c == nil {
		return ""
	}
	return c.hash
}

// NodeLabels gives the interpretation model the entire node palette before
// retrieval narrows the more expensive configuration schemas.
func (c *StaticCatalog) NodeLabels() map[string]string {
	labels := make(map[string]string, len(c.catalog.Nodes))
	for _, node := range c.catalog.Nodes {
		if node.AI.Eligible {
			labels[node.Type] = node.Label
		}
	}
	return labels
}

func (c *StaticCatalog) Select(query CapabilityQuery) (CapabilitySelection, error) {
	if c == nil || len(c.catalog.Nodes) == 0 {
		return CapabilitySelection{}, NewError(CodeRetrievalUnsupported, "RPA capability catalog is unavailable", false, nil)
	}
	terms := normalizedTerms(append(append(append([]string{}, query.Terms...), query.PageRoles...), query.OutputNeeds...))
	selected := stringSet(query.SelectedNodeTypes)
	templateTypes := stringSet(query.TemplateNodeTypes)
	named := stringSet(terms)
	current := stringSet(query.CurrentGraphTypes)
	roleTypes := roleCapabilityTypes(query.PageRoles)
	outputTypes := outputCapabilityTypes(query.OutputNeeds)
	intentTypes := intentCapabilityTypes(terms)
	typeRequired := stringSet(append(append([]string{}, query.SelectedNodeTypes...), append(append(roleTypes, outputTypes...), intentTypes...)...))

	scored := make([]rankedCapability, 0, len(c.catalog.Nodes))
	pinned := map[string]bool{}
	for _, node := range c.catalog.Nodes {
		if !node.AI.Eligible {
			continue
		}
		score, reasons := capabilityScore(node, terms)
		if named[node.Type] || selected[node.Type] {
			pinned[node.Type] = true
		}
		if templateTypes[node.Type] {
			score += 20
			reasons = append(reasons, "template example")
		}
		if selected[node.Type] {
			score += 1000
			reasons = append(reasons, "selected node")
		}
		if typeRequired[node.Type] {
			score += 900
			reasons = append(reasons, "required capability")
		}
		if current[node.Type] {
			score += 120
			reasons = append(reasons, "current graph")
		}
		if score > 0 {
			scored = append(scored, rankedCapability{node: node, score: score, reason: strings.Join(uniqueStrings(reasons), ", ")})
		}
	}
	if len(scored) == 0 {
		return CapabilitySelection{}, NewError(CodeRetrievalUnsupported, "Task does not map to an AI-eligible RPA capability", false, nil)
	}

	for _, supportType := range []string{"trigger", "delay", "conditions", "get-text"} {
		if containsScoredNode(scored, supportType) {
			continue
		}
		if node, ok := catalogNodeByType(c.catalog, supportType); ok && node.AI.Eligible {
			scored = append(scored, rankedCapability{node: node, score: 10, reason: "common support"})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if pinned[scored[i].node.Type] != pinned[scored[j].node.Type] {
			return pinned[scored[i].node.Type]
		}
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].node.Type < scored[j].node.Type
	})
	if limit := max(maxRetrievedNodes, len(pinned)); len(scored) > limit {
		scored = scored[:limit]
	}
	result := CapabilitySelection{Nodes: make([]sharedrpa.CatalogNode, 0, len(scored)), NodeTypes: make([]string, 0, len(scored)), Explanation: make([]string, 0, len(scored))}
	for _, item := range scored {
		result.Nodes = append(result.Nodes, item.node)
		result.NodeTypes = append(result.NodeTypes, item.node.Type)
		result.Explanation = append(result.Explanation, fmt.Sprintf("%s: %s", item.node.Type, item.reason))
	}
	return result, nil
}

func (c *StaticCatalog) Templates(query TemplateQuery) (TemplateSelection, error) {
	if c == nil {
		return TemplateSelection{}, NewError(CodeRetrievalUnsupported, "RPA template catalog is unavailable", false, nil)
	}
	limit := query.Limit
	if limit <= 0 || limit > maxRetrievedTemplates {
		limit = maxRetrievedTemplates
	}
	terms := normalizedTerms(query.Terms)
	required := stringSet(query.RequiredTypes)
	type scoredTemplate struct {
		template sharedrpa.WorkflowTemplate
		score    int
	}
	items := []scoredTemplate{}
	for _, template := range c.templates.Templates {
		haystack := normalizedText(strings.Join(append([]string{template.Key, template.Title, template.Category, template.Description}, template.Tags...), " "))
		score := 0
		for _, term := range terms {
			if strings.Contains(haystack, term) {
				score += 40
			}
		}
		for _, node := range template.Nodes {
			if required[node.Type] {
				score += 100
			}
		}
		if score > 0 {
			items = append(items, scoredTemplate{template: template, score: score})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		return items[i].template.Key < items[j].template.Key
	})
	if len(items) > limit {
		items = items[:limit]
	}
	result := TemplateSelection{Templates: make([]sharedrpa.WorkflowTemplate, 0, len(items)), Explanation: make([]string, 0, len(items))}
	for _, item := range items {
		result.Templates = append(result.Templates, item.template)
		result.Explanation = append(result.Explanation, fmt.Sprintf("%s: deterministic tag/type match", item.template.Key))
	}
	return result, nil
}

func RetrieveCapabilities(catalog Catalog, query CapabilityQuery) (RetrievalResult, error) {
	if catalog == nil {
		return RetrievalResult{}, NewError(CodeRetrievalUnsupported, "RPA capability catalog is unavailable", false, nil)
	}
	templates, err := catalog.Templates(TemplateQuery{Terms: append(append([]string{}, query.Terms...), query.OutputNeeds...), RequiredTypes: query.SelectedNodeTypes, Limit: maxRetrievedTemplates})
	if err != nil {
		return RetrievalResult{}, err
	}
	templateTypes := []string{}
	for _, template := range templates.Templates {
		for _, node := range template.Nodes {
			templateTypes = append(templateTypes, node.Type)
		}
	}
	query.TemplateNodeTypes = uniqueStrings(templateTypes)
	capabilities, err := catalog.Select(query)
	if err != nil {
		return RetrievalResult{}, err
	}
	selected := stringSet(capabilities.NodeTypes)
	examples := TemplateSelection{}
	for i, template := range templates.Templates {
		complete := true
		for _, node := range template.Nodes {
			if !selected[node.Type] {
				complete = false
				break
			}
		}
		if complete {
			examples.Templates = append(examples.Templates, template)
			if i < len(templates.Explanation) {
				examples.Explanation = append(examples.Explanation, templates.Explanation[i])
			}
		}
	}
	return RetrievalResult{Capabilities: capabilities, Templates: examples}, nil
}

func capabilityScore(node sharedrpa.CatalogNode, terms []string) (int, []string) {
	haystack := normalizedText(strings.Join(append([]string{node.Type, node.Label, node.Group, node.Description, node.AutomaCategory}, node.Aliases...), " "))
	aliases := normalizedTerms(append([]string{node.Type, node.Label}, node.Aliases...))
	score := 0
	reasons := []string{}
	for _, term := range terms {
		if term == normalizedText(node.Type) {
			score += 120
			reasons = append(reasons, "exact type")
		} else if strings.Contains(haystack, term) || containsTerm(term, aliases) {
			score += 35
			reasons = append(reasons, "task term "+term)
		}
	}
	return score, reasons
}

func roleCapabilityTypes(roles []string) []string {
	mapping := map[string][]string{
		"button": {"event-click"}, "link": {"event-click", "new-tab"},
		"textbox": {"forms"}, "searchbox": {"forms"},
		"combobox": {"forms"}, "checkbox": {"forms"}, "radio": {"forms"},
		"table": {"get-text", "loop-data"}, "dialog": {"handle-dialog", "conditions"},
	}
	result := []string{}
	for _, role := range roles {
		result = append(result, mapping[strings.ToLower(strings.TrimSpace(role))]...)
	}
	return uniqueStrings(result)
}

func outputCapabilityTypes(outputs []string) []string {
	joined := normalizedText(strings.Join(outputs, " "))
	result := []string{}
	for token, types := range map[string][]string{
		"export": {"export-data"}, "download": {"handle-download"}, "extract": {"get-text"},
		"text": {"get-text"}, "attribute": {"attribute-value"}, "screenshot": {"take-screenshot"},
	} {
		if strings.Contains(joined, token) {
			result = append(result, types...)
		}
	}
	return uniqueStrings(result)
}

func intentCapabilityTypes(terms []string) []string {
	joined := strings.Join(terms, " ")
	result := []string{}
	for token, types := range map[string][]string{
		"search": {"forms", "event-click"}, "open": {"event-click", "new-tab"}, "click": {"event-click"},
		"extract": {"get-text"}, "pagination": {"loop-data", "event-click"}, "repeated": {"loop-data"},
		"export": {"export-data"}, "dynamic": {"delay", "conditions"}, "wait": {"delay"},
		"popup": {"handle-dialog", "conditions"}, "dialog": {"handle-dialog"}, "iframe": {"event-click"},
		"shadow": {"event-click"}, "verify": {"conditions"}, "form": {"forms"}, "input": {"forms"},
	} {
		if strings.Contains(joined, token) {
			result = append(result, types...)
		}
	}
	return uniqueStrings(result)
}

func containsTerm(value string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(value, term) {
			return true
		}
	}
	return false
}

func normalizedTerms(values []string) []string {
	terms := []string{}
	for _, value := range values {
		for _, term := range strings.FieldsFunc(normalizedText(value), func(r rune) bool { return r == ' ' || r == ',' || r == '/' || r == ':' || r == ';' }) {
			if len([]rune(term)) >= 2 {
				terms = append(terms, term)
			}
		}
	}
	return uniqueStrings(terms)
}

func normalizedText(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func stringSet(values []string) map[string]bool {
	result := map[string]bool{}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result[value] = true
		}
	}
	return result
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func containsScoredNode(items []rankedCapability, nodeType string) bool {
	for _, item := range items {
		if item.node.Type == nodeType {
			return true
		}
	}
	return false
}

func catalogNodeByType(catalog sharedrpa.NodeCatalog, nodeType string) (sharedrpa.CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return sharedrpa.CatalogNode{}, false
}
