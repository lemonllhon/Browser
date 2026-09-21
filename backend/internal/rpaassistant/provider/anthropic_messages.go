package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
)

func (a *Adapter) invokeAnthropicMessages(ctx context.Context, req Request, emitter *operationEmitter) (Result, error) {
	payload, err := anthropicMessagesPayload(req)
	if err != nil {
		return Result{}, err
	}
	defer zeroProviderBytes(payload)
	state := anthropicMessagesStreamState{
		mode:       req.StructuredMode,
		jsonSchema: req.JSONSchema,
		tool:       req.Tool,
		blocks:     make(map[int]anthropicContentBlock),
	}
	err = a.http.postSSE(ctx, req.Endpoint, req.Protocol, req.APIKey, payload, req.Timeout, func(event sseEvent) error {
		return state.handle(event, emitter)
	})
	if err != nil {
		return Result{}, err
	}
	if !state.terminal || state.finishReason == "" {
		return Result{}, newError(ErrorMalformedResponse, "Provider Anthropic Messages stream ended without a terminal event.", nil)
	}
	if err := state.finalizeInitialToolInput(emitter); err != nil {
		return Result{}, err
	}
	if err := state.validateResult(); err != nil {
		return Result{}, err
	}
	result := Result{
		SchemaVersion:  EventSchemaVersion,
		OperationID:    req.OperationID,
		Protocol:       ProtocolAnthropicMessages,
		StructuredMode: req.StructuredMode,
		Usage:          state.usage,
		FinishReason:   state.finishReason,
	}
	switch req.StructuredMode {
	case StructuredJSONSchema:
		result.Text = state.toolArguments.String()
	case StructuredFunctionTool:
		result.ToolCall = &ToolCall{ID: state.toolID, Name: state.toolName, Arguments: json.RawMessage(state.toolArguments.String())}
	default:
		result.Text = state.text.String()
	}
	return result, nil
}

func anthropicMessagesPayload(req Request) ([]byte, error) {
	system := make([]string, 0, 3)
	if strings.TrimSpace(req.Instructions) != "" {
		system = append(system, strings.TrimSpace(req.Instructions))
	}
	messages := make([]map[string]any, 0, len(req.Messages))
	imageMessageIndex := lastUserMessageIndex(req.Messages)
	for index, message := range req.Messages {
		if message.Role == RoleSystem || message.Role == RoleDeveloper {
			system = append(system, message.Content)
			continue
		}
		content := any(message.Content)
		if len(req.Images) > 0 && index == imageMessageIndex {
			parts := make([]any, 0, len(req.Images)+1)
			parts = append(parts, map[string]any{"type": "text", "text": message.Content})
			for _, image := range req.Images {
				parts = append(parts, map[string]any{
					"type": "image",
					"source": map[string]any{
						"type":       "base64",
						"media_type": image.MIME,
						"data":       base64.StdEncoding.EncodeToString(image.Bytes),
					},
				})
			}
			content = parts
		}
		messages = append(messages, map[string]any{"role": message.Role, "content": content})
	}
	if len(messages) == 0 {
		return nil, newError(ErrorInvalidRequest, "Anthropic Messages requires at least one user or assistant message.", nil)
	}
	body := map[string]any{
		"model":      req.Model,
		"messages":   messages,
		"stream":     true,
		"max_tokens": req.MaxOutputTokens,
	}
	if len(system) > 0 {
		body["system"] = strings.Join(system, "\n\n")
	}
	switch req.StructuredMode {
	case StructuredJSONSchema:
		description := req.JSONSchema.Description
		if description == "" {
			description = "Return the requested structured JSON result."
		}
		body["tools"] = []any{map[string]any{
			"name":         req.JSONSchema.Name,
			"description":  description,
			"input_schema": req.JSONSchema.Schema,
		}}
		body["tool_choice"] = map[string]any{"type": "tool", "name": req.JSONSchema.Name}
	case StructuredFunctionTool:
		tool := map[string]any{
			"name":         req.Tool.Name,
			"input_schema": req.Tool.Parameters,
		}
		if req.Tool.Description != "" {
			tool["description"] = req.Tool.Description
		}
		body["tools"] = []any{tool}
		body["tool_choice"] = map[string]any{"type": "tool", "name": req.Tool.Name}
	}
	return marshalProviderRequest(body)
}

type anthropicContentBlock struct {
	kind string
}

type anthropicMessagesStreamState struct {
	mode             StructuredMode
	jsonSchema       *JSONSchemaDefinition
	tool             *FunctionTool
	blocks           map[int]anthropicContentBlock
	text             strings.Builder
	toolID           string
	toolName         string
	toolInitialInput json.RawMessage
	toolArguments    strings.Builder
	usage            *Usage
	finishReason     string
	terminal         bool
}

func (s *anthropicMessagesStreamState) handle(event sseEvent, emitter *operationEmitter) error {
	if event.Data == "[DONE]" {
		if !s.terminal {
			return newError(ErrorMalformedResponse, "Provider Anthropic Messages stream ended before message_stop.", nil)
		}
		return errSSEStop
	}
	var envelope struct {
		Type string `json:"type"`
	}
	if json.Unmarshal([]byte(event.Data), &envelope) != nil {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages event is malformed.", nil)
	}
	eventType := event.Type
	if eventType == "" || eventType == "message" {
		eventType = envelope.Type
	}
	switch eventType {
	case "ping":
		return nil
	case "message_start":
		return s.handleMessageStart([]byte(event.Data))
	case "content_block_start":
		return s.handleContentBlockStart([]byte(event.Data), emitter)
	case "content_block_delta":
		return s.handleContentBlockDelta([]byte(event.Data), emitter)
	case "content_block_stop":
		return nil
	case "message_delta":
		return s.handleMessageDelta([]byte(event.Data))
	case "message_stop":
		if s.terminal {
			return newError(ErrorMalformedResponse, "Provider returned duplicate Anthropic Messages terminal events.", nil)
		}
		s.terminal = true
		return errSSEStop
	case "error":
		return parseAnthropicFailure([]byte(event.Data))
	default:
		return nil
	}
}

func (s *anthropicMessagesStreamState) handleMessageStart(data []byte) error {
	var event struct {
		Message struct {
			Usage struct {
				InputTokens  *int64 `json:"input_tokens"`
				OutputTokens *int64 `json:"output_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(data, &event) != nil {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages start event is malformed.", nil)
	}
	return s.mergeUsage(event.Message.Usage.InputTokens, event.Message.Usage.OutputTokens)
}

func (s *anthropicMessagesStreamState) handleContentBlockStart(data []byte, emitter *operationEmitter) error {
	var event struct {
		Index        int `json:"index"`
		ContentBlock struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content_block"`
	}
	if json.Unmarshal(data, &event) != nil || event.ContentBlock.Type == "" {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages content block is malformed.", nil)
	}
	if _, exists := s.blocks[event.Index]; exists {
		return newError(ErrorMalformedResponse, "Provider returned duplicate Anthropic Messages content blocks.", nil)
	}
	s.blocks[event.Index] = anthropicContentBlock{kind: event.ContentBlock.Type}
	switch event.ContentBlock.Type {
	case "text":
		if event.ContentBlock.Text != "" {
			s.text.WriteString(event.ContentBlock.Text)
			return emitter.textDelta(event.ContentBlock.Text)
		}
	case "tool_use":
		if event.ContentBlock.ID == "" || event.ContentBlock.Name == "" || s.toolID != "" {
			return newError(ErrorMultipleOutputs, "Provider returned invalid or multiple Anthropic Messages tool calls.", nil)
		}
		s.toolID = event.ContentBlock.ID
		s.toolName = event.ContentBlock.Name
		if len(event.ContentBlock.Input) > 0 && string(event.ContentBlock.Input) != "{}" {
			s.toolInitialInput = append(json.RawMessage(nil), event.ContentBlock.Input...)
		}
	case "thinking", "redacted_thinking":
		return nil
	}
	return nil
}

func (s *anthropicMessagesStreamState) handleContentBlockDelta(data []byte, emitter *operationEmitter) error {
	var event struct {
		Index int `json:"index"`
		Delta struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			PartialJSON string `json:"partial_json"`
		} `json:"delta"`
	}
	if json.Unmarshal(data, &event) != nil || event.Delta.Type == "" {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages delta is malformed.", nil)
	}
	block, exists := s.blocks[event.Index]
	if !exists {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages delta has no content block.", nil)
	}
	switch event.Delta.Type {
	case "text_delta":
		if block.kind != "text" {
			return newError(ErrorMalformedResponse, "Provider Anthropic Messages text delta changed content type.", nil)
		}
		s.text.WriteString(event.Delta.Text)
		return emitter.textDelta(event.Delta.Text)
	case "input_json_delta":
		if block.kind != "tool_use" || s.toolID == "" {
			return newError(ErrorMalformedResponse, "Provider Anthropic Messages tool delta changed content type.", nil)
		}
		s.toolArguments.WriteString(event.Delta.PartialJSON)
		if s.mode == StructuredJSONSchema {
			return emitter.textDelta(event.Delta.PartialJSON)
		}
		return emitter.toolArgumentsDelta(s.toolID, event.Delta.PartialJSON)
	case "thinking_delta", "signature_delta":
		return nil
	default:
		return nil
	}
}

func (s *anthropicMessagesStreamState) handleMessageDelta(data []byte) error {
	var event struct {
		Delta struct {
			StopReason string `json:"stop_reason"`
		} `json:"delta"`
		Usage struct {
			InputTokens  *int64 `json:"input_tokens"`
			OutputTokens *int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(data, &event) != nil {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages completion delta is malformed.", nil)
	}
	if event.Delta.StopReason != "" {
		if s.finishReason != "" {
			return newError(ErrorMalformedResponse, "Provider returned duplicate Anthropic Messages finish reasons.", nil)
		}
		s.finishReason = event.Delta.StopReason
	}
	return s.mergeUsage(event.Usage.InputTokens, event.Usage.OutputTokens)
}

func (s *anthropicMessagesStreamState) mergeUsage(input, output *int64) error {
	for _, value := range []*int64{input, output} {
		if value != nil && *value < 0 {
			return newError(ErrorMalformedResponse, "Provider usage is malformed.", nil)
		}
	}
	if s.usage == nil {
		s.usage = &Usage{}
	}
	if input != nil {
		value := *input
		s.usage.InputTokens = &value
	}
	if output != nil {
		value := *output
		s.usage.OutputTokens = &value
	}
	if s.usage.InputTokens != nil && s.usage.OutputTokens != nil {
		total := *s.usage.InputTokens + *s.usage.OutputTokens
		s.usage.TotalTokens = &total
	}
	if s.usage.InputTokens == nil && s.usage.OutputTokens == nil {
		s.usage = nil
	}
	return nil
}

func (s *anthropicMessagesStreamState) validateResult() error {
	switch s.mode {
	case StructuredJSONSchema:
		if s.text.Len() != 0 || s.toolID == "" || s.jsonSchema == nil || s.toolName != s.jsonSchema.Name || !validToolArguments(s.toolArguments.String()) {
			return newError(ErrorInvalidToolArguments, "Provider returned invalid Anthropic Messages structured JSON.", nil)
		}
	case StructuredFunctionTool:
		if s.text.Len() != 0 || s.toolID == "" || s.tool == nil || s.toolName != s.tool.Name || !validToolArguments(s.toolArguments.String()) {
			return newError(ErrorInvalidToolArguments, "Provider returned invalid Anthropic Messages tool arguments.", nil)
		}
	case StructuredText:
		if s.toolID != "" {
			return newError(ErrorMultipleOutputs, "Provider returned an unexpected Anthropic Messages tool call.", nil)
		}
	}
	return nil
}

func (s *anthropicMessagesStreamState) finalizeInitialToolInput(emitter *operationEmitter) error {
	if s.toolArguments.Len() != 0 || len(s.toolInitialInput) == 0 {
		return nil
	}
	s.toolArguments.Write(s.toolInitialInput)
	if s.mode == StructuredJSONSchema {
		return emitter.textDelta(string(s.toolInitialInput))
	}
	if s.mode == StructuredFunctionTool {
		return emitter.toolArgumentsDelta(s.toolID, string(s.toolInitialInput))
	}
	return nil
}

func parseAnthropicFailure(data []byte) error {
	var event struct {
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &event) != nil {
		return newError(ErrorMalformedResponse, "Provider Anthropic Messages failure is malformed.", nil)
	}
	return providerFailureError(event.Error.Type)
}
