package fixture

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
)

func TestFiveFixtureFamiliesAndVariants(t *testing.T) {
	server := httptest.NewServer(Handler())
	defer server.Close()
	if len(Families) != 5 {
		t.Fatalf("families=%d", len(Families))
	}
	for _, family := range Families {
		for _, variant := range family.Variants {
			response, err := http.Get(URL(server.URL, family.ID, variant))
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("%s/%s status=%d", family.ID, variant, response.StatusCode)
			}
		}
	}
	response, err := http.Get(URL(server.URL, Families[0].ID, "unknown"))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown variant status=%d", response.StatusCode)
	}
}

func TestMockProviderValidMalformedCorrectionFailureAndRepair(t *testing.T) {
	mock := MockProvider{}
	request := provider.Request{OperationID: "valid-repair", Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Messages: []provider.Message{{Role: provider.RoleUser, Content: `{"sessionId":"session","baseDefinitionHash":"` + strings.Repeat("a", 64) + `","catalogHash":"` + strings.Repeat("b", 64) + `","catalogVersion":1}`}}}
	result, err := mock.Invoke(context.Background(), request, nil)
	if err != nil || !strings.Contains(result.Text, "fixture-patch") {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	request.OperationID = "malformed"
	result, err = mock.Invoke(context.Background(), request, nil)
	if err != nil || strings.HasSuffix(result.Text, "}") {
		t.Fatal("malformed case was not malformed")
	}
	request.OperationID = "malformed-correction"
	result, err = mock.Invoke(context.Background(), request, nil)
	if err != nil || !strings.Contains(result.Text, "move-fixture") {
		t.Fatal("correction case did not return a valid patch")
	}
	request.OperationID = "failure"
	if _, err = mock.Invoke(context.Background(), request, nil); err == nil {
		t.Fatal("failure case succeeded")
	}
}
