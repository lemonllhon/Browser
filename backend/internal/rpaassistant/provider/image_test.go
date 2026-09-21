package provider

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestProviderPayloadAttachesVerifiedImagesInOrder(t *testing.T) {
	first := []byte("first-verified-image")
	second := []byte("second-verified-image")
	request := Request{
		Model: "model", Messages: []Message{{Role: RoleUser, Content: "Inspect page"}},
		Images: []ImageAttachment{{MIME: "image/png", Bytes: first}, {MIME: "image/jpeg", Bytes: second}}, StructuredMode: StructuredJSONSchema,
		JSONSchema: &JSONSchemaDefinition{Name: "result", Schema: json.RawMessage(`{"type":"object"}`)}, MaxOutputTokens: 64,
	}
	wantFirst := "data:image/png;base64," + base64.StdEncoding.EncodeToString(first)
	wantSecond := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(second)
	for name, build := range map[string]func(Request) ([]byte, error){
		"responses": responsesPayload,
		"chat": func(req Request) ([]byte, error) {
			return chatCompletionsPayload(req, chatJSONSchema)
		},
	} {
		t.Run(name, func(t *testing.T) {
			payload, err := build(request)
			if err != nil {
				t.Fatal(err)
			}
			encoded := string(payload)
			if firstIndex, secondIndex := strings.Index(encoded, wantFirst), strings.Index(encoded, wantSecond); firstIndex < 0 || secondIndex <= firstIndex || strings.Contains(encoded, "verified-image") {
				t.Fatalf("image payload=%s", payload)
			}
		})
	}

	request.Protocol = ProtocolAnthropicMessages
	payload, err := anthropicMessagesPayload(request)
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	wantAnthropicFirst := base64.StdEncoding.EncodeToString(first)
	wantAnthropicSecond := base64.StdEncoding.EncodeToString(second)
	if firstIndex, secondIndex := strings.Index(encoded, wantAnthropicFirst), strings.Index(encoded, wantAnthropicSecond); firstIndex < 0 || secondIndex <= firstIndex || strings.Contains(encoded, "data:image") {
		t.Fatalf("Anthropic image payload=%s", payload)
	}
}

func TestProviderRejectsFifthImage(t *testing.T) {
	request := testRequest("https://provider.example/v1/responses", ProtocolResponses, StructuredText)
	for range 5 {
		request.Images = append(request.Images, ImageAttachment{MIME: "image/png", Bytes: []byte("png")})
	}
	if _, err := prepareRequest(request); err == nil {
		t.Fatal("fifth image was accepted")
	}
}
