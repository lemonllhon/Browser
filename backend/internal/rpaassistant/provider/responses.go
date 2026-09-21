package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
)

func (a *Adapter) invokeResponses(ctx context.Context, req Request, emitter *operationEmitter) (Result, error) {
	payload, err := responsesPayload(req)
	if err != nil {
		return Result{}, err
	}
	defer zeroProviderBytes(payload)
	state := responsesStreamState{mode: req.StructuredMode, tool: req.Tool}
	err = a.http.postSSE(ctx, req.Endpoint, req.Protocol, req.APIKey, payload, req.Timeout, func(event sseEvent) error {
		return state.handle(event, emitter)
	})
	if err != nil {
		return Result{}, err
	}
	if !state.terminal {
		return Result{}, newError(ErrorMalformedResponse, "Provider Responses stream ended without a terminal event.", nil)
	}
	if err := state.validateResult(); err != nil {
		return Result{}, err
	}
	return Result{
		SchemaVersion:  EventSchemaVersion,
		OperationID:    req.OperationID,
		Protocol:       ProtocolResponses,
		StructuredMode: req.StructuredMode,
		Text:           state.text.String(),
		ToolCall:       state.resultToolCall(),
		Usage:          state.usage,
		FinishReason:   state.finishReason,
	}, nil
}

func responsesPayload(req Request) ([]byte, error) {
	input := make([]map[string]any, 0, len(req.Messages))
	imageMessageIndex := lastUserMessageIndex(req.Messages)
	for index, message := range req.Messages {
		content := any(message.Content)
		if len(req.Images) > 0 && index == imageMessageIndex {
			parts := make([]any, 0, len(req.Images)+1)
			parts = append(parts, map[string]any{"type": "input_text", "text": message.Content})
			for _, image := range req.Images {
				parts = append(parts, map[string]any{"type": "input_image", "image_url": imageDataURL(image, base64.StdEncoding.EncodeToString(image.Bytes))})
			}
			content = parts
		}
		input = append(input, map[string]any{"role": message.Role, "content": content})
	}
	body := map[string]any{
		"model":             req.Model,
		"input":             input,
		"stream":            true,
		"store":             false,
		"max_output_tokens": req.MaxOutputTokens,
	}
	if req.Instructions != "" {
		body["instructions"] = req.Instructions
	}
	switch req.StructuredMode {
	case StructuredJSONSchema:
		format := map[string]any{
			"type":   "json_schema",
			"name":   req.JSONSchema.Name,
			"schema": req.JSONSchema.Schema,
			"strict": jsonSchemaStrict(req.JSONSchema),
		}
		if req.JSONSchema.Description != "" {
			format["description"] = req.JSONSchema.Description
		}
		body["text"] = map[string]any{"format": format}
	case StructuredFunctionTool:
		tool := map[string]any{
			"type":       "function",
			"name":       req.Tool.Name,
			"parameters": req.Tool.Parameters,
			"strict":     true,
		}
		if req.Tool.Description != "" {
			tool["description"] = req.Tool.Description
		}
		body["tools"] = []any{tool}
		body["tool_choice"] = map[string]any{"type": "function", "name": req.Tool.Name}
		body["parallel_tool_calls"] = false
	}
	return marshalProviderRequest(body)
}

type responsesStreamState struct {
	mode          StructuredMode
	tool          *FunctionTool
	text          strings.Builder
	textItemID    string
	textOutput    int
	textOutputSet bool
	toolID        string
	toolName      string
	toolOutput    int
	toolOutputSet bool
	toolArguments strings.Builder
	usage         *Usage
	finishReason  string
	terminal      bool
}

func (s *responsesStreamState) handle(event sseEvent, emitter *operationEmitter) error {
	if event.Data == "[DONE]" {
		if !s.terminal {
			return newError(ErrorMalformedResponse, "Provider Responses stream ended before response.completed.", nil)
		}
		return errSSEStop
	}
	var envelope struct {
		Type string `json:"type"`
	}
	if json.Unmarshal([]byte(event.Data), &envelope) != nil {
		return newError(ErrorMalformedResponse, "Provider Responses event is malformed.", nil)
	}
	eventType := event.Type
	if eventType == "" || eventType == "message" {
		eventType = envelope.Type
	}
	switch eventType {
	case "response.created", "response.in_progress", "response.output_item.added", "response.content_part.added", "response.content_part.done", "response.output_item.done":
		return nil
	case "response.output_text.delta":
		var delta struct {
			Delta        string `json:"delta"`
			ItemID       string `json:"item_id"`
			OutputIndex  int    `json:"output_index"`
			ContentIndex int    `json:"content_index"`
		}
		if json.Unmarshal([]byte(event.Data), &delta) != nil || delta.ContentIndex != 0 {
			return newError(ErrorMultipleOutputs, "Provider returned multiple Responses outputs.", nil)
		}
		if s.textOutputSet && s.textOutput != delta.OutputIndex {
			return newError(ErrorMultipleOutputs, "Provider returned multiple Responses outputs.", nil)
		}
		s.textOutput, s.textOutputSet = delta.OutputIndex, true
		if err := s.observeTextItem(delta.ItemID); err != nil {
			return err
		}
		s.text.WriteString(delta.Delta)
		return emitter.textDelta(delta.Delta)
	case "response.function_call_arguments.delta":
		var delta struct {
			Delta       string `json:"delta"`
			ItemID      string `json:"item_id"`
			CallID      string `json:"call_id"`
			Name        string `json:"name"`
			OutputIndex int    `json:"output_index"`
		}
		if json.Unmarshal([]byte(event.Data), &delta) != nil {
			return newError(ErrorMultipleOutputs, "Provider returned multiple Responses tool calls.", nil)
		}
		if s.toolOutputSet && s.toolOutput != delta.OutputIndex {
			return newError(ErrorMultipleOutputs, "Provider returned multiple Responses tool calls.", nil)
		}
		s.toolOutput, s.toolOutputSet = delta.OutputIndex, true
		toolID := firstNonEmpty(delta.CallID, delta.ItemID)
		if err := s.observeTool(toolID, delta.Name); err != nil {
			return err
		}
		s.toolArguments.WriteString(delta.Delta)
		return emitter.toolArgumentsDelta(s.toolID, delta.Delta)
	case "response.function_call_arguments.done":
		var done struct {
			Arguments string `json:"arguments"`
			ItemID    string `json:"item_id"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
		}
		if json.Unmarshal([]byte(event.Data), &done) != nil {
			return newError(ErrorMalformedResponse, "Provider Responses tool result is malformed.", nil)
		}
		if err := s.observeTool(firstNonEmpty(done.CallID, done.ItemID), done.Name); err != nil {
			return err
		}
		added, err := s.reconcileToolArguments(done.Arguments)
		if err != nil {
			return err
		}
		if added {
			return emitter.toolArgumentsDelta(s.toolID, done.Arguments)
		}
		return nil
	case "response.completed":
		if s.terminal {
			return newError(ErrorMalformedResponse, "Provider returned duplicate Responses terminal events.", nil)
		}
		if err := s.handleCompleted([]byte(event.Data), emitter); err != nil {
			return err
		}
		s.terminal = true
		s.finishReason = "completed"
		return errSSEStop
	case "response.failed", "response.incomplete", "error":
		return parseResponsesFailure([]byte(event.Data))
	case "response.cancelled":
		return newError(ErrorCancelled, "Provider cancelled the Responses operation.", nil)
	default:
		return nil
	}
}

func (s *responsesStreamState) handleCompleted(data []byte, emitter *operationEmitter) error {
	var completed struct {
		Response struct {
			Status string           `json:"status"`
			Output []responseOutput `json:"output"`
			Usage  *usageWire       `json:"usage"`
		} `json:"response"`
	}
	if json.Unmarshal(data, &completed) != nil || completed.Response.Status != "completed" {
		return newError(ErrorMalformedResponse, "Provider Responses completion is malformed.", nil)
	}
	if completed.Response.Usage != nil {
		usage, err := completed.Response.Usage.normalized()
		if err != nil {
			return err
		}
		s.usage = usage
	}
	textCount := 0
	toolCount := 0
	for _, output := range completed.Response.Output {
		switch output.Type {
		case "message":
			for _, content := range output.Content {
				if content.Type != "output_text" {
					continue
				}
				textCount++
				if textCount > 1 {
					return newError(ErrorMultipleOutputs, "Provider returned multiple Responses text outputs.", nil)
				}
				if err := s.observeTextItem(output.ID); err != nil {
					return err
				}
				if s.text.Len() == 0 {
					s.text.WriteString(content.Text)
					if err := emitter.textDelta(content.Text); err != nil {
						return err
					}
				} else if content.Text != "" && content.Text != s.text.String() {
					return newError(ErrorMalformedResponse, "Provider Responses text did not match streamed deltas.", nil)
				}
			}
		case "function_call":
			toolCount++
			if toolCount > 1 {
				return newError(ErrorMultipleOutputs, "Provider returned multiple Responses tool calls.", nil)
			}
			if err := s.observeTool(firstNonEmpty(output.CallID, output.ID), output.Name); err != nil {
				return err
			}
			added, err := s.reconcileToolArguments(output.Arguments)
			if err != nil {
				return err
			}
			if added {
				if err := emitter.toolArgumentsDelta(s.toolID, output.Arguments); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type responseOutput struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func (s *responsesStreamState) observeTextItem(itemID string) error {
	if itemID == "" {
		return newError(ErrorMalformedResponse, "Provider Responses text item has no ID.", nil)
	}
	if s.textItemID != "" && s.textItemID != itemID {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Responses text outputs.", nil)
	}
	s.textItemID = itemID
	return nil
}

func (s *responsesStreamState) observeTool(toolID, name string) error {
	if toolID == "" {
		return newError(ErrorMalformedResponse, "Provider Responses tool call has no ID.", nil)
	}
	if s.toolID != "" && s.toolID != toolID {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Responses tool calls.", nil)
	}
	if s.toolName != "" && name != "" && s.toolName != name {
		return newError(ErrorMultipleOutputs, "Provider returned multiple Responses tool calls.", nil)
	}
	s.toolID = toolID
	if name != "" {
		s.toolName = name
	}
	return nil
}

func (s *responsesStreamState) reconcileToolArguments(arguments string) (bool, error) {
	if arguments == "" {
		return false, nil
	}
	if s.toolArguments.Len() == 0 {
		s.toolArguments.WriteString(arguments)
		return true, nil
	}
	if s.toolArguments.String() != arguments {
		return false, newError(ErrorMalformedResponse, "Provider Responses tool arguments did not match streamed deltas.", nil)
	}
	return false, nil
}

func (s *responsesStreamState) validateResult() error {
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

func (s *responsesStreamState) resultToolCall() *ToolCall {
	if s.toolID == "" {
		return nil
	}
	return &ToolCall{ID: s.toolID, Name: s.toolName, Arguments: json.RawMessage(s.toolArguments.String())}
}

func parseResponsesFailure(data []byte) error {
	var envelope struct {
		Code     string `json:"code"`
		Response *struct {
			Error *struct {
				Code string `json:"code"`
			} `json:"error"`
		} `json:"response"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return newError(ErrorMalformedResponse, "Provider Responses failure is malformed.", nil)
	}
	code := envelope.Code
	if envelope.Error != nil && envelope.Error.Code != "" {
		code = envelope.Error.Code
	}
	if envelope.Response != nil && envelope.Response.Error != nil && envelope.Response.Error.Code != "" {
		code = envelope.Response.Error.Code
	}
	return providerFailureError(code)
}

type usageWire struct {
	InputTokens      *int64 `json:"input_tokens"`
	OutputTokens     *int64 `json:"output_tokens"`
	PromptTokens     *int64 `json:"prompt_tokens"`
	CompletionTokens *int64 `json:"completion_tokens"`
	TotalTokens      *int64 `json:"total_tokens"`
}

func (u usageWire) normalized() (*Usage, error) {
	for _, value := range []*int64{u.InputTokens, u.OutputTokens, u.PromptTokens, u.CompletionTokens, u.TotalTokens} {
		if value != nil && *value < 0 {
			return nil, newError(ErrorMalformedResponse, "Provider usage is malformed.", nil)
		}
	}
	if u.InputTokens != nil && u.PromptTokens != nil && *u.InputTokens != *u.PromptTokens {
		return nil, newError(ErrorMalformedResponse, "Provider usage is inconsistent.", nil)
	}
	if u.OutputTokens != nil && u.CompletionTokens != nil && *u.OutputTokens != *u.CompletionTokens {
		return nil, newError(ErrorMalformedResponse, "Provider usage is inconsistent.", nil)
	}
	inputTokens := u.InputTokens
	if inputTokens == nil {
		inputTokens = u.PromptTokens
	}
	outputTokens := u.OutputTokens
	if outputTokens == nil {
		outputTokens = u.CompletionTokens
	}
	if inputTokens == nil && outputTokens == nil && u.TotalTokens == nil {
		return nil, nil
	}
	return &Usage{InputTokens: inputTokens, OutputTokens: outputTokens, TotalTokens: u.TotalTokens}, nil
}

func validToolArguments(arguments string) bool {
	return validJSONObject(json.RawMessage(arguments))
}

func providerFailureError(rawCode string) *Error {
	providerCode := normalizeProviderCode(rawCode)
	var providerErr *Error
	switch {
	case IsAllowlistedUnsupportedCode(providerCode):
		providerErr = newError(ErrorProtocolUnsupported, "Provider protocol or model is unsupported.", nil)
	case providerCode == "invalid_api_key" || providerCode == "authentication_error":
		providerErr = newError(ErrorAuthenticationRejected, "Provider authentication was rejected.", nil)
	case providerCode == "rate_limit_exceeded" || providerCode == "rate_limit_error":
		providerErr = newError(ErrorRateLimited, "Provider rate limit was reached.", nil)
	case providerCode == "overloaded_error":
		providerErr = newError(ErrorServerFailure, "Provider server rejected the request.", nil)
	default:
		providerErr = newError(ErrorRequestRejected, "Provider reported an inference failure.", nil)
	}
	providerErr.ProviderCode = providerCode
	return providerErr
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
