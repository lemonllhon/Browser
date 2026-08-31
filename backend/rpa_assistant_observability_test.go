package backend

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRpaAssistantAuditPayloadIsAllowlistedAndRedacted(t *testing.T) {
	payload := sanitizedRpaAssistantAuditPayload(map[string]any{
		"snapshotId": "snapshot-private", "url": "https://example.test/?token=secret",
		"selector": "#native-private", "categories": []any{"semantic-elements"},
		"usage": map[string]any{"inputTokens": 10, "outputTokens": 2},
	})
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"snapshot-private", "native-private", "token=secret"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("audit payload retained %q", forbidden)
		}
	}
	if !strings.Contains(string(encoded), "inputTokens") {
		t.Fatal("audit payload removed bounded usage")
	}
}
