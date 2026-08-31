package rpa

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gowebpki/jcs"
)

var (
	catalogHashOnce sync.Once
	catalogHash     string
	schemaHashOnce  sync.Once
	schemaHashes    map[string]string
)

var (
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
)

func CanonicalJSON(value any) ([]byte, error) {
	if err := validateUTF8Value(reflect.ValueOf(value), map[utf8Visit]bool{}); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal canonical JSON input: %w", err)
	}
	encodedValue, err := decodeUniqueJSON(encoded, 64)
	if err != nil {
		return nil, fmt.Errorf("validate encoded canonical JSON: %w", err)
	}
	if err := validateEncodedJSONValue(encodedValue); err != nil {
		return nil, err
	}
	canonical, err := jcs.Transform(encoded)
	if err != nil {
		return nil, fmt.Errorf("canonicalize JSON: %w", err)
	}
	return canonical, nil
}

func CatalogHash() string {
	catalogHashOnce.Do(func() {
		catalogHash = mustCanonicalJSONHash(CatalogBytes())
	})
	return catalogHash
}

func SchemaHashes() map[string]string {
	schemaHashOnce.Do(func() {
		schemaHashes = make(map[string]string, len(schemaAssetNames))
		for _, name := range schemaAssetNames {
			data, err := SchemaBytes(name)
			if err != nil {
				panic(err)
			}
			schemaHashes[name] = mustCanonicalJSONHash(data)
		}
	})
	copy := make(map[string]string, len(schemaHashes))
	for name, hash := range schemaHashes {
		copy[name] = hash
	}
	return copy
}

func DefinitionHash(def WorkflowDefinition) (string, error) {
	return hashCanonicalValue(normalizeDefinition(def))
}

func ExecutionHash(def WorkflowDefinition) (string, error) {
	normalized := normalizeDefinition(def)
	// Workflow envelope settings currently contain template/import metadata only.
	// Add any future Runner-read setting explicitly to this projection.
	type executionNode struct {
		ID     string         `json:"id"`
		Type   string         `json:"type"`
		Label  string         `json:"label"`
		Config map[string]any `json:"config"`
	}
	type executionEdge struct {
		Source       string `json:"source"`
		Target       string `json:"target"`
		Label        string `json:"label"`
		Condition    string `json:"condition"`
		EdgeType     string `json:"edgeType"`
		PathStrategy string `json:"pathStrategy"`
		Description  string `json:"description"`
	}
	type executionDefinition struct {
		SchemaVersion int               `json:"schemaVersion"`
		Nodes         []executionNode   `json:"nodes"`
		Edges         []executionEdge   `json:"edges"`
		Variables     map[string]string `json:"variables"`
	}
	projection := executionDefinition{
		SchemaVersion: normalized.SchemaVersion,
		Nodes:         make([]executionNode, 0, len(normalized.Nodes)),
		Edges:         make([]executionEdge, 0, len(normalized.Edges)),
		Variables:     normalized.Variables,
	}
	for _, node := range normalized.Nodes {
		projection.Nodes = append(projection.Nodes, executionNode{
			ID: node.ID, Type: node.Type, Label: node.Label, Config: node.Config,
		})
	}
	for _, edge := range normalized.Edges {
		projection.Edges = append(projection.Edges, executionEdge{
			Source: edge.Source, Target: edge.Target, Label: edge.Label, Condition: edge.Condition,
			EdgeType: edge.EdgeType, PathStrategy: edge.PathStrategy, Description: edge.Description,
		})
	}
	return hashCanonicalValue(projection)
}

func NodeHash(node WorkflowNode) (string, error) {
	if node.Config == nil {
		node.Config = map[string]any{}
	}
	return hashCanonicalValue(node)
}

func EdgeHash(edge WorkflowEdge) (string, error) {
	return hashCanonicalValue(edge)
}

func ValueHash(value any, present bool) (string, error) {
	if !present {
		sum := sha256.Sum256([]byte("absent"))
		return hex.EncodeToString(sum[:]), nil
	}
	return hashCanonicalValue(value)
}

func hashCanonicalValue(value any) (string, error) {
	canonical, err := CanonicalJSON(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func mustCanonicalJSONHash(raw []byte) string {
	value, err := decodeUniqueJSON(raw, 64)
	if err != nil {
		panic(err)
	}
	hash, err := hashCanonicalValue(value)
	if err != nil {
		panic(err)
	}
	return hash
}

func normalizeDefinition(def WorkflowDefinition) WorkflowDefinition {
	def.Nodes = append([]WorkflowNode(nil), def.Nodes...)
	def.Edges = append([]WorkflowEdge(nil), def.Edges...)
	if def.Nodes == nil {
		def.Nodes = []WorkflowNode{}
	}
	if def.Edges == nil {
		def.Edges = []WorkflowEdge{}
	}
	if def.Variables == nil {
		def.Variables = map[string]string{}
	}
	if def.Settings == nil {
		def.Settings = map[string]string{}
	}
	for index := range def.Nodes {
		if def.Nodes[index].Config == nil {
			def.Nodes[index].Config = map[string]any{}
		}
	}
	return def
}

type utf8Visit struct {
	typeInfo reflect.Type
	pointer  uintptr
	length   int
}

func validateUTF8Value(value reflect.Value, active map[utf8Visit]bool) error {
	if !value.IsValid() {
		return nil
	}
	if (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer || value.Kind() == reflect.Map || value.Kind() == reflect.Slice) && value.IsNil() {
		return nil
	}
	if value.CanInterface() && value.Type().Implements(jsonMarshalerType) {
		return nil
	}
	if value.CanAddr() && value.Addr().CanInterface() && value.Addr().Type().Implements(jsonMarshalerType) {
		return nil
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return nil
		}
		return validateUTF8Value(value.Elem(), active)
	case reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		visit := utf8Visit{typeInfo: value.Type(), pointer: value.Pointer()}
		if active[visit] {
			return fmt.Errorf("canonical JSON contains a cyclic value")
		}
		active[visit] = true
		defer delete(active, visit)
		return validateUTF8Value(value.Elem(), active)
	case reflect.String:
		if value.Type() == reflect.TypeOf(json.Number("")) {
			if err := validateJSONNumber(json.Number(value.String())); err != nil {
				return err
			}
		}
		if !utf8.ValidString(value.String()) {
			return fmt.Errorf("canonical JSON contains invalid UTF-8")
		}
	case reflect.Map:
		if value.IsNil() {
			return nil
		}
		visit := utf8Visit{typeInfo: value.Type(), pointer: value.Pointer()}
		if active[visit] {
			return fmt.Errorf("canonical JSON contains a cyclic value")
		}
		active[visit] = true
		defer delete(active, visit)
		iterator := value.MapRange()
		for iterator.Next() {
			if err := validateMapKey(iterator.Key()); err != nil {
				return err
			}
			if err := validateUTF8Value(iterator.Value(), active); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		if value.Type() == reflect.TypeOf(json.RawMessage{}) {
			if value.Len() == 0 {
				return nil
			}
			rawValue, err := decodeUniqueJSON(value.Bytes(), DefaultLimits().MaxDepth)
			if err != nil {
				return fmt.Errorf("invalid canonical JSON raw message: %w", err)
			}
			return validateUTF8Value(reflect.ValueOf(rawValue), active)
		}
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return nil
		}
		if value.Kind() == reflect.Slice && !value.IsNil() {
			visit := utf8Visit{typeInfo: value.Type(), pointer: value.Pointer(), length: value.Len()}
			if active[visit] {
				return fmt.Errorf("canonical JSON contains a cyclic value")
			}
			active[visit] = true
			defer delete(active, visit)
		}
		for index := 0; index < value.Len(); index++ {
			if err := validateUTF8Value(value.Index(index), active); err != nil {
				return err
			}
		}
	case reflect.Struct:
		typeInfo := value.Type()
		for index := 0; index < value.NumField(); index++ {
			fieldInfo := typeInfo.Field(index)
			jsonTag := fieldInfo.Tag.Get("json")
			if fieldInfo.PkgPath != "" || strings.Split(jsonTag, ",")[0] == "-" {
				continue
			}
			if strings.Contains(jsonTag, ",omitempty") && isJSONEmptyValue(value.Field(index)) {
				continue
			}
			if strings.Contains(jsonTag, ",string") && isNumericKind(value.Field(index).Kind()) {
				continue
			}
			if err := validateUTF8Value(value.Field(index), active); err != nil {
				return err
			}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if value.Int() > maxSafeJSONInteger || value.Int() < -maxSafeJSONInteger {
			return fmt.Errorf("canonical JSON integer exceeds IEEE-754 safe range")
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if value.Uint() > uint64(maxSafeJSONInteger) {
			return fmt.Errorf("canonical JSON integer exceeds IEEE-754 safe range")
		}
	case reflect.Float32, reflect.Float64:
		if number := value.Float(); math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("canonical JSON contains a non-finite number")
		}
	}
	return nil
}

const maxSafeJSONInteger = int64(1<<53 - 1)

func validateJSONNumber(number json.Number) error {
	text := number.String()
	parsed, err := number.Float64()
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return fmt.Errorf("canonical JSON number %q is outside IEEE-754 range", text)
	}
	exact, ok := exactJSONNumber(text)
	if !ok {
		return fmt.Errorf("canonical JSON number %q is invalid", text)
	}
	if exact.IsInt() && new(big.Int).Abs(exact.Num()).Cmp(big.NewInt(maxSafeJSONInteger)) > 0 {
		return fmt.Errorf("canonical JSON integer %q exceeds IEEE-754 safe range", text)
	}
	return nil
}

func exactJSONNumber(text string) (*big.Rat, bool) {
	mantissa := text
	exponent := 0
	if index := strings.IndexAny(text, "eE"); index >= 0 {
		mantissa = text[:index]
		parsedExponent, err := strconv.Atoi(text[index+1:])
		if err != nil || parsedExponent < -10000 || parsedExponent > 10000 {
			return nil, false
		}
		exponent = parsedExponent
	}
	value, ok := new(big.Rat).SetString(mantissa)
	if !ok {
		return nil, false
	}
	if exponent == 0 {
		return value, true
	}
	power := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(absInt(exponent))), nil)
	if exponent > 0 {
		return value.Mul(value, new(big.Rat).SetInt(power)), true
	}
	return value.Quo(value, new(big.Rat).SetInt(power)), true
}

func validateMapKey(key reflect.Value) error {
	if key.Kind() == reflect.String {
		if !utf8.ValidString(key.String()) {
			return fmt.Errorf("canonical JSON map key contains invalid UTF-8")
		}
		return nil
	}
	return nil
}

func validateEncodedJSONValue(value any) error {
	switch typed := value.(type) {
	case json.Number:
		return validateEncodedJSONNumber(typed)
	case string:
		if !utf8.ValidString(typed) {
			return fmt.Errorf("canonical JSON contains invalid UTF-8")
		}
	case []any:
		for _, item := range typed {
			if err := validateEncodedJSONValue(item); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range typed {
			if !utf8.ValidString(key) {
				return fmt.Errorf("canonical JSON map key contains invalid UTF-8")
			}
			if err := validateEncodedJSONValue(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateEncodedJSONNumber(number json.Number) error {
	text := number.String()
	parsed, err := number.Float64()
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return fmt.Errorf("canonical JSON number %q is outside IEEE-754 range", text)
	}
	exact, ok := exactJSONNumber(text)
	if !ok {
		return fmt.Errorf("canonical JSON number %q is invalid", text)
	}
	if exact.IsInt() && new(big.Int).Abs(exact.Num()).Cmp(big.NewInt(maxSafeJSONInteger)) > 0 && significantDecimalDigits(text) > 15 {
		return fmt.Errorf("canonical JSON integer %q exceeds IEEE-754 safe precision", text)
	}
	return nil
}

func significantDecimalDigits(text string) int {
	mantissa := text
	if index := strings.IndexAny(mantissa, "eE"); index >= 0 {
		mantissa = mantissa[:index]
	}
	mantissa = strings.TrimPrefix(mantissa, "-")
	mantissa = strings.ReplaceAll(mantissa, ".", "")
	mantissa = strings.TrimLeft(mantissa, "0")
	mantissa = strings.TrimRight(mantissa, "0")
	return len(mantissa)
}

func isJSONEmptyValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool:
		return !value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return value.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return value.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return value.IsNil()
	}
	return false
}

func isNumericKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
