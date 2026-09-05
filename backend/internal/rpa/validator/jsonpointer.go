package validator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func setJSONPath(current any, segments []string, value any) (any, error) {
	if len(segments) == 0 {
		return value, nil
	}
	switch typed := current.(type) {
	case map[string]any:
		if len(segments) == 1 {
			typed[segments[0]] = value
			return typed, nil
		}
		next, exists := typed[segments[0]]
		if !exists {
			next = map[string]any{}
		}
		updated, err := setJSONPath(next, segments[1:], value)
		if err != nil {
			return nil, err
		}
		typed[segments[0]] = updated
		return typed, nil
	case []any:
		index, err := parseArrayIndex(segments[0], len(typed))
		if err != nil {
			return nil, err
		}
		if len(segments) == 1 {
			typed[index] = value
			return typed, nil
		}
		updated, err := setJSONPath(typed[index], segments[1:], value)
		if err != nil {
			return nil, err
		}
		typed[index] = updated
		return typed, nil
	default:
		return nil, fmt.Errorf("config path traverses non-container value")
	}
}

func unsetJSONPath(current any, segments []string) (any, error) {
	if len(segments) == 0 {
		return current, nil
	}
	switch typed := current.(type) {
	case map[string]any:
		if len(segments) == 1 {
			delete(typed, segments[0])
			return typed, nil
		}
		next, exists := typed[segments[0]]
		if !exists {
			return typed, nil
		}
		updated, err := unsetJSONPath(next, segments[1:])
		if err != nil {
			return nil, err
		}
		typed[segments[0]] = updated
		return typed, nil
	case []any:
		index, err := parseArrayIndex(segments[0], len(typed))
		if err != nil {
			return nil, err
		}
		if len(segments) == 1 {
			return append(typed[:index], typed[index+1:]...), nil
		}
		updated, err := unsetJSONPath(typed[index], segments[1:])
		if err != nil {
			return nil, err
		}
		typed[index] = updated
		return typed, nil
	default:
		return nil, fmt.Errorf("config path traverses non-container value")
	}
}

func configPathSegments(path string) ([]string, error) {
	if !strings.HasPrefix(path, "/config/") {
		return nil, fmt.Errorf("path %q is outside config", path)
	}
	rawParts := strings.Split(strings.TrimPrefix(path, "/config/"), "/")
	parts := make([]string, len(rawParts))
	for index, raw := range rawParts {
		decoded, err := decodeJSONPointerToken(raw)
		if err != nil || decoded == "" {
			return nil, fmt.Errorf("path %q has invalid JSON Pointer escape", path)
		}
		parts[index] = decoded
	}
	return parts, nil
}

func decodeJSONPointerToken(value string) (string, error) {
	var builder strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] != '~' {
			builder.WriteByte(value[index])
			continue
		}
		if index+1 >= len(value) {
			return "", fmt.Errorf("trailing JSON Pointer escape")
		}
		index++
		switch value[index] {
		case '0':
			builder.WriteByte('~')
		case '1':
			builder.WriteByte('/')
		default:
			return "", fmt.Errorf("unknown JSON Pointer escape")
		}
	}
	return builder.String(), nil
}

func encodeJSONPointerToken(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func parseArrayIndex(value string, length int) (int, error) {
	if value == "-" {
		return 0, fmt.Errorf("array append token is not allowed")
	}
	index, err := strconv.Atoi(value)
	if err != nil || index < 0 || index >= length || (len(value) > 1 && value[0] == '0') {
		return 0, fmt.Errorf("array index %q is out of range", value)
	}
	return index, nil
}

func deepCloneValue(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var result any
	if err := decoder.Decode(&result); err != nil {
		return nil
	}
	return result
}
