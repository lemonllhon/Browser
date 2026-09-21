package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

type chatJSONFormat string

const (
	chatJSONSchema chatJSONFormat = "json_schema"
	chatJSONObject chatJSONFormat = "json_object"
)

func (a *Adapter) invokeChatCompletions(ctx context.Context, req Request, emitter *operationEmitter) (Result, error) {
	result, err := a.invokeChatCompletionsFormat(ctx, req, emitter, chatJSONSchema)
	if err == nil || req.StructuredMode != StructuredJSONSchema || !canFallbackChatJSON(err) {
		return result, err
	}
	return a.invokeChatCompletionsFormat(ctx, req, emitter, chatJSONObject)
}

func (a *Adapter) invokeChatCompletionsFormat(ctx context.Context, req Request, emitter *operationEmitter, format chatJSONFormat) (Result, error) {
	payload, err := chatCompletionsPayload(req, format)
	if err != nil {
		return Result{}, err
	}
	defer zeroProviderBytes(payload)
	state := chatCompletionsStreamState{mode: req.StructuredMode, tool: req.Tool}
	err = a.http.postSSE(ctx, req.Endpoint, req.Protocol, req.APIKey, payload, req.Timeout, func(event sseEvent) error {
		return state.handle(event, emitter)
	})
	if err != nil {
		return Result{}, err
	}
	if !state.done || state.finishReason == "" {
		return Result{}, newError(ErrorMalformedResponse, "Provider Chat Completions stream ended without a terminal event.", nil)
	}
	if err := state.validateResult(); err != nil {
		return Result{}, err
	}
	return Result{
		SchemaVersion:  EventSchemaVersion,
		OperationID:    req.OperationID,
		Protocol:       ProtocolChatCompletions,
		StructuredMode: req.StructuredMode,
		Text:           state.text.String(),
		ToolCall:       state.resultToolCall(),
		Usage:          state.usage,
		FinishReason:   state.finishReason,
	}, nil
}

func canFallbackChatJSON(err error) bool {
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.streamBytes {
		return false
	}
	return providerErr.Code == ErrorRequestRejected ||
		(providerErr.Code == ErrorProtocolUnsupported && providerErr.StatusCode == 400)
}

func chatCompletionsPayload(req Request, format chatJSONFormat) ([]byte, error) {
	messages := make([]map[string]any, 0, len(req.Messages)+1)
	instructions := req.Instructions
	if req.StructuredMode == StructuredJSONSchema && format == chatJSONObject {
		jsonInstruction := "Return only one valid JSON object. The JSON object must match this JSON Schema: " + string(req.JSONSchema.Schema)
		if strings.TrimSpace(instructions) == "" {
			instructions = jsonInstruction
		} else {
			instructions = strings.TrimSpace(instructions) + "\n\n" + jsonInstruction
		}
	}
	if instructions != "" {
		messages = append(messages, map[string]any{"role": RoleSystem, "content": instructions})
	}
	imageMessageIndex := lastUserMessageIndex(req.Messages)
	for index, message := range req.Messages {
		content := any(message.Content)
		if len(req.Images) > 0 && index == imageMessageIndex {
			parts := make([]any, 0, len(req.Images)+1)
			parts = append(parts, map[string]any{"type": "text", "text": message.Content})
			for _, image := range req.Images {
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": imageDataURL(image, base64.StdEncoding.EncodeToString(image.Bytes))}})
			}
			content = parts
		}
		messages = append(messages, map[string]any{"role": message.Role, "content": content})
	}
	body := map[string]any{
		"model":      req.Model,
		"messages":   messages,
		"stream":     true,
		"max_tokens": req.MaxOutputTokens,
		"stream_options": map[string]any{
			"include_usage": true,
		},
	}
	switch req.StructuredMode {
	case StructuredJSONSchema:
		if format == chatJSONObject {
			body["response_format"] = map[string]any{"type": "json_object"}
		} else {
			definition := map[string]any{
				"name":   req.JSONSchema.Name,
				"schema": req.JSONSchema.Schema,
				"strict": jsonSchemaStrict(req.JSONSchema),
			}
			if req.JSONSchema.Description != "" {
				definition["description"] = req.JSONSchema.Description
			}
			body["response_format"] = map[string]any{"type": "json_schema", "json_schema": definition}
		}
	case StructuredFunctionTool:
		function := map[string]any{
			"name":       req.Tool.Name,
			"parameters": req.Tool.Parameters,
			"strict":     true,
		}
		if req.Tool.Description != "" {
			function["description"] = req.Tool.Description
		}
		body["tools"] = []any{map[string]any{"type": "function", "function": function}}
		body["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": req.Tool.Name}}
		body["parallel_tool_calls"] = false
	}
	return marshalProviderRequest(body)
}

type chatCompletionsStreamState struct {
	mode          StructuredMode
	tool          *FunctionTool
	text          strings.Builder
	toolID        string
	toolName      string
	toolArguments strings.Builder
	usage         *Usage
	finishReason  string
	finished      bool
	done          bool
}

func (s *chatCompletionsStreamState) handle(event sseEvent, emitter *operationEmitter) error {
	if event.Data == "[DONE]" {
		if !s.finished {
			return newError(ErrorMalformedResponse, "Provider Chat Completions stream ended before a finish reason.", nil)
		}
		s.done = true
		return errSSEStop
	}
	var chunk chatChunk
	if json.Unmarshal([]byte(event.Data), &chunk) != nil {
		return newError(ErrorMalformedResponse, "Provider Chat Completions chunk is malformed.", nil)
	}
	if chunk.Error != nil {
		return providerFailureError(chunk.Error.Code)
	}
	if chunk.Usage != nil {
		usage, err := chunk.Usage.normalized()
		if err != nil {
			return err
		}
		if usage != nil {
			if s.usage != nil {
				return newError(ErrorMalformedResponse, "Provider returned duplicate Chat Completions usage.", nil)
			}
			s.usage = usage
		}
	}
	if len(chunk.Choices) == 0 {
		if chunk.Usage == nil {
			return newError(ErrorMalformedResponse, "Provider Chat Completions chunk has no choice.", nil)
		}
		return nil
	}
	if len(chunk.Choices) != 1 || chunk.Choices[0].Index != 0 {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Chat Completions choices.", nil)
	}
	choice := chunk.Choices[0]
	if s.finished && (choice.Delta.Content != nil || len(choice.Delta.ToolCalls) > 0 || choice.FinishReason != nil) {
		return newError(ErrorMalformedResponse, "Provider returned data after the Chat Completions finish reason.", nil)
	}
	if choice.Delta.Content != nil {
		s.text.WriteString(*choice.Delta.Content)
		if err := emitter.textDelta(*choice.Delta.Content); err != nil {
			return err
		}
	}
	if len(choice.Delta.ToolCalls) > 1 {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Chat Completions tool calls.", nil)
	}
	if len(choice.Delta.ToolCalls) == 1 {
		toolDelta := choice.Delta.ToolCalls[0]
		if toolDelta.Index != 0 {
			return newError(ErrorMultipleOutputs, "Provider returned multiple Chat Completions tool calls.", nil)
		}
		if err := s.observeTool(toolDelta.ID, toolDelta.Function.Name); err != nil {
			return err
		}
		s.toolArguments.WriteString(toolDelta.Function.Arguments)
		if err := emitter.toolArgumentsDelta(s.toolID, toolDelta.Function.Arguments); err != nil {
			return err
		}
	}
	if choice.FinishReason != nil {
		if *choice.FinishReason == "" || s.finished {
			return newError(ErrorMalformedResponse, "Provider Chat Completions finish reason is malformed.", nil)
		}
		s.finished = true
		s.finishReason = *choice.FinishReason
	}
	return nil
}

type chatChunk struct {
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Content   *string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *usageWire `json:"usage"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (s *chatCompletionsStreamState) observeTool(id, name string) error {
	if s.toolID != "" && id != "" && s.toolID != id {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Chat Completions tool calls.", nil)
	}
	if s.toolName != "" && name != "" && s.toolName != name {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Chat Completions tool calls.", nil)
	}
	if id != "" {
		s.toolID = id
	}
	if name != "" {
		s.toolName = name
	}
	return nil
}

func (s *chatCompletionsStreamState) validateResult() error {
	switch s.mode {
	case StructuredJSONSchema:
		if s.toolID != "" || !json.Valid([]byte(s.text.String())) {
			return newError(ErrorMalformedResponse, "Provider returned invalid JSON Schema output.", nil)
		}
	case StructuredFunctionTool:
		if s.text.Len() != 0 || s.toolID == "" || s.toolName != s.tool.Name || !validToolArguments(s.toolArguments.String()) {
			return newError(ErrorInvalidToolArguments, "Provider returned invalid tool arguments.", nil)
		}
	case StructuredText:
		if s.toolID != "" {
			return newError(ErrorMultipleOutputs, "Provider returned an unexpected tool call.", nil)
		}
	}
	return nil
}

func (s *chatCompletionsStreamState) resultToolCall() *ToolCall {
	if s.toolID == "" {
		return nil
	}
	return &ToolCall{ID: s.toolID, Name: s.toolName, Arguments: json.RawMessage(s.toolArguments.String())}
}
