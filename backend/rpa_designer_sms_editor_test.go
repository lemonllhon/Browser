package backend

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
)

func TestRpaDesignerSMSEditorStoresOnlyEncryptedCredentials(t *testing.T) {
	app, dao, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	_, err := app.RpaDesignerStorageSnapshotSave(RpaDesignerStorageSnapshotSaveInput{WorkflowID: workflowID, Storage: map[string]any{"variables": map[string]any{"keep": "untouched"}}, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	dispatcher := protoipc.NewDispatcher()
	registerProtoRpaDesignerHandlers(app, dispatcher)
	payload := protoipc.EncodeEnvelope(protoipc.Envelope{SchemaVersion: protoipc.SchemaVersion, RequestID: "save-sms", Method: protoipc.MethodRpaDesignerSMSCredentialSave, Payload: protoipc.EncodeRpaDesignerSMSCredentialSaveRequest(protoipc.RpaDesignerSMSCredentialSaveRequest{WorkflowID: workflowID, Provider: "smsotps-a", Ref: "sms-main", Secret: "private-sms-canary"})})
	encoded := dispatcher.Dispatch(context.Background(), payload)
	response, err := protoipc.DecodeResponse(encoded)
	if err != nil || response.Error != nil {
		t.Fatal(err, response.Error)
	}
	if strings.Contains(string(encoded), "private-sms-canary") {
		t.Fatal("save response returned key")
	}
	stored, err := dao.GetDesignerStorageSnapshot(workflowID)
	if err != nil || strings.Contains(stored.StorageJSON, "private-sms-canary") || !strings.Contains(stored.StorageJSON, "protectedCredentials") {
		t.Fatal("storage encryption boundary failed", err)
	}
	variables, err := app.rpaDesignerInitialStorageVariables(workflowID)
	if err != nil || variables["keep"] != "untouched" {
		t.Fatal("credential save overwrote existing variables", err)
	}
	if key, err := rpaDesignerSMSCredential(&rpaDesignerRunContext{Variables: variables}, "sms-main"); err != nil || key != "private-sms-canary" {
		t.Fatal("runner cannot recover credential", err)
	}
	metadata, err := app.RpaDesignerSMSQuery(context.Background(), RpaDesignerSMSQueryInput{WorkflowID: workflowID, Action: "metadata", NodeConfigJSON: `{"provider":"smsotps-b","credentialRef":"sms-main"}`})
	if err != nil || !metadata.CredentialConfigured || len(metadata.CredentialRefs) != 1 {
		t.Fatal("shared SMSOTPs credential unavailable", metadata, err)
	}
	data, _ := json.Marshal(metadata)
	if strings.Contains(string(data), "private-sms-canary") {
		t.Fatal("metadata returned key")
	}
	other, err := app.RpaDesignerSMSQuery(context.Background(), RpaDesignerSMSQueryInput{WorkflowID: workflowID, Action: "metadata", NodeConfigJSON: `{"provider":"smspool"}`})
	if err != nil || len(other.CredentialRefs) != 0 {
		t.Fatal("provider credential choices were not scoped", err)
	}
}

func TestRpaDesignerSMSEditorProtectsExistingCredentialsOnCorruption(t *testing.T) {
	app, dao, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	original := `{"protectedCredentials":{"nonce":"bad","ciphertext":"bad"},"variables":{"keep":"value"}}`
	if _, err := dao.SaveDesignerStorageSnapshot(rpa.DesignerStorageInput{WorkflowID: workflowID, StorageJSON: original, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	_, err := app.RpaDesignerSMSCredentialSave(RpaDesignerSMSCredentialInput{WorkflowID: workflowID, Provider: "hero-sms", Ref: "main", Secret: "private-sms-canary"})
	if err == nil {
		t.Fatal("corrupted credentials were overwritten")
	}
	after, _ := dao.GetDesignerStorageSnapshot(workflowID)
	if after.StorageJSON != original {
		t.Fatal("failed update changed stored data")
	}
}

func TestRpaDesignerSMSEditorQueryNeverPurchases(t *testing.T) {
	calls := 0
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/stubs/handler_api.php" || r.URL.Query().Get("action") != "getCountries" {
			t.Error("wrong read-only route")
		}
		if r.Header.Get("Authorization") != "" || r.URL.Query().Get("api_key") != "" {
			t.Error("Hero public directory received credentials")
		}
		io.WriteString(w, `{"1":{"id":1,"eng":"Ukraine","chn":"乌克兰"}}`)
	})
	app := &App{}
	result, err := app.rpaDesignerSMSQueryWithClient(context.Background(), RpaDesignerSMSQueryInput{Action: "get-countries", NodeConfigJSON: `{"provider":"hero-sms","mode":"acquire-number"}`}, client)
	if err != nil || calls != 1 || intFromAny(anyMapFromAny(result.Result)["count"]) != 1 {
		t.Fatal(result, err)
	}
	for _, action := range []string{"acquire-number", "resend-code", "finish", "cancel"} {
		_, err = app.rpaDesignerSMSQueryWithClient(context.Background(), RpaDesignerSMSQueryInput{Action: action, NodeConfigJSON: `{"provider":"hero-sms"}`}, client)
		smsRequireCode(t, err, "config")
	}
	if calls != 1 {
		t.Fatal("editor allowed a mutation")
	}
	_, err = app.rpaDesignerSMSQueryWithClient(context.Background(), RpaDesignerSMSQueryInput{Action: "get-countries", NodeConfigJSON: `{"provider":"hero-sms","service":"{{variables.__credentials.main.apiKey}}"}`}, client)
	smsRequireCode(t, err, "sms_invalid_credentials")
}

func TestRpaDesignerSMSEditorConnectionTestUsesProtectedCredential(t *testing.T) {
	for _, provider := range []string{"hero-sms", "smsotps-a", "smspool"} {
		t.Run(provider, func(t *testing.T) {
			app, _, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
			if _, err := app.RpaDesignerSMSCredentialSave(RpaDesignerSMSCredentialInput{WorkflowID: workflowID, Provider: provider, Ref: "main", Secret: "private-sms-canary"}); err != nil {
				t.Fatal(err)
			}
			calls := 0
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch provider {
				case "hero-sms":
					if r.Method != "GET" || r.URL.Path != "/api/v1/activations" || r.Header.Get("Authorization") != "ApiKey private-sms-canary" {
						t.Error("Hero connection request")
					}
					io.WriteString(w, `{"data":[{"phoneNumber":"PRIVATE-NUMBER","smsCode":"PRIVATE-OTP"}]}`)
				case "smsotps-a":
					if r.Method != "GET" || r.URL.Path != "/api/balance" || r.Header.Get("X-API-KEY") != "private-sms-canary" {
						t.Error("SMSOTPs connection request")
					}
					io.WriteString(w, `{"balance":5}`)
				case "smspool":
					r.ParseForm()
					if r.Method != "POST" || r.URL.Path != "/request/balance" || r.PostForm.Get("key") != "private-sms-canary" {
						t.Error("SMSPool connection request")
					}
					io.WriteString(w, `{"balance":"5.00"}`)
				}
			})
			config, _ := json.Marshal(map[string]any{"provider": provider, "credentialRef": "main"})
			result, err := app.rpaDesignerSMSQueryWithClient(context.Background(), RpaDesignerSMSQueryInput{WorkflowID: workflowID, Action: "test-connection", NodeConfigJSON: string(config)}, client)
			if err != nil || !result.Connected || calls != 1 {
				t.Fatal(result, err)
			}
			raw, _ := json.Marshal(result)
			for _, secret := range []string{"private-sms-canary", "PRIVATE-NUMBER", "PRIVATE-OTP"} {
				if strings.Contains(string(raw), secret) {
					t.Fatal("connection response disclosed private resource")
				}
			}
		})
	}
}

// Opt-in live integration traverses the actual binary IPC dispatcher and the
// production provider transport. It performs only public GET directory reads.
func TestRpaDesignerSMSLivePublicEditor(t *testing.T) {
	if os.Getenv("TRACE_SMS_LIVE_PUBLIC") != "1" {
		t.Skip("set TRACE_SMS_LIVE_PUBLIC=1 to exercise real public SMS directories")
	}
	app := &App{}
	dispatcher := protoipc.NewDispatcher()
	registerProtoRpaDesignerHandlers(app, dispatcher)
	for _, provider := range []string{"hero-sms", "smsotps-a", "smsotps-b", "smsotps-d", "smspool"} {
		for _, action := range []string{"get-countries", "get-services"} {
			t.Run(provider+"/"+action, func(t *testing.T) {
				config, _ := json.Marshal(map[string]any{"provider": provider})
				var response protoipc.Response
				for attempt := 0; attempt < 2; attempt++ {
					ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
					payload := protoipc.EncodeEnvelope(protoipc.Envelope{SchemaVersion: protoipc.SchemaVersion, RequestID: "live-public", Method: protoipc.MethodRpaDesignerSMSQuery, Payload: protoipc.EncodeRpaDesignerSMSQueryRequest(protoipc.RpaDesignerSMSQueryRequest{Action: action, NodeConfigJSON: string(config), Refresh: true})})
					var err error
					response, err = protoipc.DecodeResponse(dispatcher.Dispatch(ctx, payload))
					cancel()
					if err != nil {
						t.Fatal(err)
					}
					if response.Error == nil {
						break
					}
					if response.Error.Code != "sms_provider_error" && response.Error.Code != "sms_rate_limited" {
						break
					}
				}
				if response.Error != nil {
					t.Fatalf("live read failed: %s", response.Error.Message)
				}
				wire, err := protoipc.DecodeRpaDesignerJSONResponse(response.Payload)
				if err != nil {
					t.Fatal(err)
				}
				var result RpaDesignerSMSQueryResult
				if err = json.Unmarshal([]byte(wire.ResultJSON), &result); err != nil {
					t.Fatal(err)
				}
				count := intFromAny(anyMapFromAny(result.Result)["count"])
				if count == 0 || result.Cached || result.CredentialConfigured {
					t.Fatalf("invalid live response: count=%d cached=%v", count, result.Cached)
				}
				t.Logf("real IPC/provider directory: provider=%s action=%s count=%d", provider, action, count)
			})
		}
	}
}

func TestRpaDesignerSMSEditorRejectsCredentialAliasTemplates(t *testing.T) {
	app, _, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	if _, err := app.RpaDesignerStorageSnapshotSave(RpaDesignerStorageSnapshotSaveInput{WorkflowID: workflowID, Source: "manual", Storage: map[string]any{"variables": map[string]any{"alias": "private-sms-canary"}, "credentials": map[string]any{"main": map[string]any{"apiKey": "private-sms-canary"}}}}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) })
	_, err := app.rpaDesignerSMSQueryWithClient(context.Background(), RpaDesignerSMSQueryInput{WorkflowID: workflowID, Action: "get-offers", NodeConfigJSON: `{"provider":"smsotps-a","credentialRef":"main","country":"1","service":"{{variables.alias}}"}`}, client)
	smsRequireCode(t, err, "sms_invalid_credentials")
	if calls != 0 {
		t.Fatal("credential alias reached supplier URL")
	}
}

func TestRpaDesignerSMSCredentialDoesNotCrossProviderBoundaries(t *testing.T) {
	run := smsContext()
	run.Variables["__credentials"] = map[string]any{"main": map[string]any{"apiKey": "private-sms-canary", "provider": "smsotps"}}
	if key, err := rpaDesignerSMSCredentialForProvider(run, "main", "smsotps-d"); err != nil || key != "private-sms-canary" {
		t.Fatal("SMSOTPs family should share credentials", err)
	}
	calls := 0
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) })
	_, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), smsNode("order", "acquire-number", "hero-sms"), run, client)
	smsRequireCode(t, err, "sms_invalid_credentials")
	if calls != 0 || strings.Contains(err.Error(), "private-sms-canary") {
		t.Fatal("credential crossed provider boundary")
	}
}
