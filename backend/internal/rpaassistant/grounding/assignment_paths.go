package grounding

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

func ensureRequiredAssignments(targets []AssignmentTarget, assignments []ElementAssignment, catalog sharedrpa.NodeCatalog) error {
	provided := map[string]struct{}{}
	for _, assignment := range assignments {
		key, err := assignmentTargetKey(assignment.OperationID, assignment.NodeID, assignment.ClientRef)
		if err != nil {
			return err
		}
		if assignment.ElementRef != "" {
			provided[key+"\x00"+assignment.ConfigPath] = struct{}{}
		}
	}
	for _, target := range targets {
		key, err := assignmentTargetKey(target.OperationID, target.NodeID, target.ClientRef)
		if err != nil {
			return err
		}
		catalogNode, ok := catalogNodeByType(catalog, target.NodeType)
		if !ok {
			return newError(CodeCatalogMismatch, "assignment node type is absent from the catalog", false, nil)
		}
		for _, contract := range catalogNode.SelectorAssignments {
			if !contract.Required || (contract.AIWritable != nil && !*contract.AIWritable) {
				continue
			}
			for _, path := range concreteSelectorPaths(contract, target.Config) {
				if _, ok := provided[key+"\x00"+path]; !ok {
					return newError(CodeElementNotFound, fmt.Sprintf("required selector path %q is not grounded", path), false, nil)
				}
			}
		}
	}
	return nil
}

func catalogNodeByType(catalog sharedrpa.NodeCatalog, nodeType string) (sharedrpa.CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return sharedrpa.CatalogNode{}, false
}

func concreteSelectorPaths(contract sharedrpa.SelectorAssignment, config map[string]any) []string {
	if contract.SelectorPath != "" {
		return []string{contract.SelectorPath}
	}
	return expandConfigPathPattern(config, contract.SelectorPathPattern)
}

func expandConfigPathPattern(config map[string]any, pattern string) []string {
	segments, err := configPathSegments(pattern)
	if err != nil {
		return nil
	}
	paths := []string{}
	var expand func(any, int, []string)
	expand = func(current any, index int, concrete []string) {
		if index == len(segments) {
			paths = append(paths, "/config/"+strings.Join(concrete, "/"))
			return
		}
		segment := segments[index]
		if segment == "*" {
			switch typed := current.(type) {
			case []any:
				for itemIndex, item := range typed {
					expand(item, index+1, append(concrete, strconv.Itoa(itemIndex)))
				}
			case map[string]any:
				keys := make([]string, 0, len(typed))
				for key := range typed {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				for _, key := range keys {
					expand(typed[key], index+1, append(concrete, escapeJSONPointer(key)))
				}
			}
			return
		}
		if index == len(segments)-1 {
			expand(nil, index+1, append(concrete, escapeJSONPointer(segment)))
			return
		}
		switch typed := current.(type) {
		case map[string]any:
			expand(typed[segment], index+1, append(concrete, escapeJSONPointer(segment)))
		case []any:
			itemIndex, parseErr := strconv.Atoi(segment)
			if parseErr == nil && itemIndex >= 0 && itemIndex < len(typed) {
				expand(typed[itemIndex], index+1, append(concrete, segment))
			}
		}
	}
	expand(config, 0, nil)
	return paths
}

func matchPathPattern(pattern, concrete string) ([]string, bool) {
	patternParts, patternErr := configPathSegments(pattern)
	concreteParts, concreteErr := configPathSegments(concrete)
	if patternErr != nil || concreteErr != nil || len(patternParts) != len(concreteParts) {
		return nil, false
	}
	captures := []string{}
	for index := range patternParts {
		if patternParts[index] == "*" {
			captures = append(captures, concreteParts[index])
			continue
		}
		if patternParts[index] != concreteParts[index] {
			return nil, false
		}
	}
	return captures, true
}

func concreteCompanionPath(exact, pattern string, contract sharedrpa.SelectorAssignment, configPath string) string {
	if exact != "" {
		return exact
	}
	selectorPattern := contract.SelectorPath
	if selectorPattern == "" {
		selectorPattern = contract.SelectorPathPattern
	}
	captures, ok := matchPathPattern(selectorPattern, configPath)
	if !ok {
		return ""
	}
	return substituteContractPath("", pattern, captures)
}

func substituteContractPath(exact, pattern string, captures []string) string {
	if exact != "" && !strings.Contains(exact, "*") {
		return exact
	}
	if pattern == "" {
		pattern = exact
	}
	parts := strings.Split(strings.Trim(pattern, "/"), "/")
	captureIndex := 0
	for index := range parts {
		if parts[index] == "*" && captureIndex < len(captures) {
			parts[index] = escapeJSONPointer(captures[captureIndex])
			captureIndex++
		}
	}
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}

func bindingAtPath(config map[string]any, bindingPath, configPath string) (any, bool) {
	value, ok := valueAtConfigPath(config, bindingPath)
	if !ok {
		return nil, false
	}
	bindings, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	binding, ok := bindings[configPath]
	return binding, ok
}

func setBindingAtPath(config map[string]any, bindingPath, configPath string, binding SelectorBinding) error {
	if bindingPath == "" {
		return newError(CodeCatalogMismatch, "selector binding path is absent from the catalog", false, nil)
	}
	value, _ := valueAtConfigPath(config, bindingPath)
	bindings, _ := value.(map[string]any)
	bindings = cloneAnyMap(bindings)
	encoded, err := json.Marshal(binding)
	if err != nil {
		return newError(CodeSelectorPrivacy, "selector binding could not be serialized", false, err)
	}
	var bindingMap map[string]any
	if err := json.Unmarshal(encoded, &bindingMap); err != nil {
		return newError(CodeSelectorPrivacy, "selector binding could not be normalized", false, err)
	}
	bindings[configPath] = bindingMap
	return setConfigPath(config, bindingPath, bindings)
}

func valueAtConfigPath(config map[string]any, pointer string) (any, bool) {
	segments, err := configPathSegments(pointer)
	if err != nil {
		return nil, false
	}
	var current any = config
	for _, segment := range segments {
		switch typed := current.(type) {
		case map[string]any:
			value, ok := typed[segment]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, parseErr := strconv.Atoi(segment)
			if parseErr != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func setConfigPath(config map[string]any, pointer string, value any) error {
	segments, err := configPathSegments(pointer)
	if err != nil {
		return err
	}
	if len(segments) == 0 {
		return invalidRequest("config path cannot target the config root")
	}
	var current any = config
	for index, segment := range segments {
		last := index == len(segments)-1
		switch typed := current.(type) {
		case map[string]any:
			if last {
				typed[segment] = cloneAny(value)
				return nil
			}
			next, ok := typed[segment]
			if !ok || next == nil {
				next = map[string]any{}
				typed[segment] = next
			}
			current = next
		case []any:
			itemIndex, parseErr := strconv.Atoi(segment)
			if parseErr != nil || itemIndex < 0 || itemIndex >= len(typed) {
				return invalidRequest("config path array index is out of range")
			}
			if last {
				typed[itemIndex] = cloneAny(value)
				return nil
			}
			current = typed[itemIndex]
		default:
			return invalidRequest("config path traverses a scalar value")
		}
	}
	return nil
}

func configPathSegments(pointer string) ([]string, error) {
	parts := strings.Split(strings.TrimSpace(pointer), "/")
	if len(parts) < 3 || parts[0] != "" || parts[1] != "config" {
		return nil, invalidRequest("config path must begin with /config/")
	}
	segments := make([]string, 0, len(parts)-2)
	for _, part := range parts[2:] {
		decoded, err := unescapeJSONPointer(part)
		if err != nil || decoded == "" {
			return nil, invalidRequest("config path contains an invalid JSON Pointer segment")
		}
		segments = append(segments, decoded)
	}
	return segments, nil
}

func unescapeJSONPointer(value string) (string, error) {
	var builder strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] != '~' {
			builder.WriteByte(value[index])
			continue
		}
		if index+1 >= len(value) || (value[index+1] != '0' && value[index+1] != '1') {
			return "", fmt.Errorf("invalid JSON Pointer escape")
		}
		index++
		if value[index] == '0' {
			builder.WriteByte('~')
		} else {
			builder.WriteByte('/')
		}
	}
	return builder.String(), nil
}

func escapeJSONPointer(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func assignmentTargetKey(operationID, nodeID, clientRef string) (string, error) {
	operationID = strings.TrimSpace(operationID)
	nodeID = strings.TrimSpace(nodeID)
	clientRef = strings.TrimSpace(clientRef)
	if operationID == "" || (nodeID == "") == (clientRef == "") {
		return "", invalidRequest("assignment requires operation ID and exactly one node ID or client reference")
	}
	return operationID + "\x00" + nodeID + "\x00" + clientRef, nil
}

func pagePatternMatches(pattern, currentURL string) bool {
	parsedPattern, patternErr := url.Parse(pattern)
	parsedCurrent, currentErr := url.Parse(currentURL)
	if patternErr != nil || currentErr != nil || parsedPattern.Scheme != parsedCurrent.Scheme || parsedPattern.Host != parsedCurrent.Host {
		return false
	}
	patternSegments := strings.Split(strings.Trim(parsedPattern.Path, "/"), "/")
	currentSegments := strings.Split(strings.Trim(parsedCurrent.Path, "/"), "/")
	if len(patternSegments) != len(currentSegments) {
		return false
	}
	for index := range patternSegments {
		if patternSegments[index] != "{dynamic}" && !strings.EqualFold(patternSegments[index], currentSegments[index]) {
			return false
		}
	}
	return true
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
