package validator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	sharedrpa "trace-browser/shared/rpa"
)

type Limits struct {
	Definition              sharedrpa.Limits
	MaxPatchBytes           int
	MaxOperations           int
	MaxAddedNodes           int
	MaxAddedEdges           int
	MaxGeneratedStringBytes int
}

func DefaultLimits() Limits {
	return Limits{
		Definition:              sharedrpa.DefaultLimits(),
		MaxPatchBytes:           256 * 1024,
		MaxOperations:           200,
		MaxAddedNodes:           100,
		MaxAddedEdges:           200,
		MaxGeneratedStringBytes: 16 * 1024,
	}
}

func ParseDefinitionJSON(raw []byte, limits Limits) (sharedrpa.WorkflowDefinition, error) {
	return sharedrpa.ParseDefinitionJSON(raw, normalizedLimits(limits).Definition)
}

func ParsePatchJSON(raw []byte, limits Limits) (sharedrpa.WorkflowPatch, error) {
	limits = normalizedLimits(limits)
	if len(raw) == 0 {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("workflow patch is empty")
	}
	if len(raw) > limits.MaxPatchBytes {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("workflow patch exceeds %d bytes", limits.MaxPatchBytes)
	}
	var patch sharedrpa.WorkflowPatch
	if err := json.Unmarshal(raw, &patch); err != nil {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("parse workflow patch: %w", err)
	}
	value, err := decodeJSONValue(raw)
	if err != nil {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("inspect workflow patch: %w", err)
	}
	if err := validateJSONLimits(value, 0, limits.Definition.MaxDepth, limits.MaxGeneratedStringBytes); err != nil {
		return sharedrpa.WorkflowPatch{}, err
	}
	if len(patch.Operations) > limits.MaxOperations {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("workflow patch has %d operations; limit is %d", len(patch.Operations), limits.MaxOperations)
	}
	addedNodes := 0
	addedEdges := 0
	for _, operation := range patch.Operations {
		switch operation.OperationKind() {
		case "addNode":
			addedNodes++
		case "addEdge":
			addedEdges++
		}
	}
	if addedNodes > limits.MaxAddedNodes {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("workflow patch adds %d nodes; limit is %d", addedNodes, limits.MaxAddedNodes)
	}
	if addedEdges > limits.MaxAddedEdges {
		return sharedrpa.WorkflowPatch{}, fmt.Errorf("workflow patch adds %d edges; limit is %d", addedEdges, limits.MaxAddedEdges)
	}
	return patch, nil
}

func normalizedLimits(limits Limits) Limits {
	defaults := DefaultLimits()
	if limits.Definition.MaxBytes <= 0 {
		limits.Definition.MaxBytes = defaults.Definition.MaxBytes
	}
	if limits.Definition.MaxDepth <= 0 {
		limits.Definition.MaxDepth = defaults.Definition.MaxDepth
	}
	if limits.Definition.MaxNodes <= 0 {
		limits.Definition.MaxNodes = defaults.Definition.MaxNodes
	}
	if limits.Definition.MaxEdges <= 0 {
		limits.Definition.MaxEdges = defaults.Definition.MaxEdges
	}
	if limits.Definition.MaxStringBytes <= 0 {
		limits.Definition.MaxStringBytes = defaults.Definition.MaxStringBytes
	}
	if limits.MaxPatchBytes <= 0 {
		limits.MaxPatchBytes = defaults.MaxPatchBytes
	}
	if limits.MaxOperations <= 0 {
		limits.MaxOperations = defaults.MaxOperations
	}
	if limits.MaxAddedNodes <= 0 {
		limits.MaxAddedNodes = defaults.MaxAddedNodes
	}
	if limits.MaxAddedEdges <= 0 {
		limits.MaxAddedEdges = defaults.MaxAddedEdges
	}
	if limits.MaxGeneratedStringBytes <= 0 {
		limits.MaxGeneratedStringBytes = defaults.MaxGeneratedStringBytes
	}
	return limits
}

func decodeJSONValue(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected trailing JSON")
	}
	return value, nil
}

func validateJSONLimits(value any, depth, maxDepth, maxStringBytes int) error {
	switch typed := value.(type) {
	case string:
		if len(typed) > maxStringBytes {
			return fmt.Errorf("workflow patch string exceeds %d bytes", maxStringBytes)
		}
	case []any:
		containerDepth := depth + 1
		if containerDepth > maxDepth {
			return fmt.Errorf("workflow patch JSON depth exceeds %d", maxDepth)
		}
		for _, item := range typed {
			if err := validateJSONLimits(item, containerDepth, maxDepth, maxStringBytes); err != nil {
				return err
			}
		}
	case map[string]any:
		containerDepth := depth + 1
		if containerDepth > maxDepth {
			return fmt.Errorf("workflow patch JSON depth exceeds %d", maxDepth)
		}
		for key, item := range typed {
			if len(key) > maxStringBytes {
				return fmt.Errorf("workflow patch key exceeds %d bytes", maxStringBytes)
			}
			if err := validateJSONLimits(item, containerDepth, maxDepth, maxStringBytes); err != nil {
				return err
			}
		}
	}
	return nil
}
