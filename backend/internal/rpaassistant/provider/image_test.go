package provider

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestProviderPayloadAttachesVerifiedImageBytes(t *testing.T) {
	image := []byte("verified-image-bytes")
	request := Request{
		Model: "model", Messages: []Message{{Role: RoleUser, Content: "Inspect page"}},
		Image: &ImageAttachment{MIME: "image/png", Bytes: image}, StructuredMode: StructuredJSONSchema,
		JSONSchema: &JSONSchemaDefinition{Name: "result", Schema: json.RawMessage(`{"type":"object"}`)}, MaxOutputTokens: 64,
	}
	wantURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)
	for name, build := range map[string]func(Request) ([]byte, error){"responses": responsesPayload, "chat": chatCompletionsPayload} {
		t.Run(name, func(t *testing.T) {
			payload, err := build(request)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(payload), wantURL) || strings.Contains(string(payload), "verified-image-bytes") {
				t.Fatalf("image payload=%s", payload)
			}
		})
	}
}
