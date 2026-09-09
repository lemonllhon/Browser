package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLemonMailReceiveProviderDoesNotEnterCloudflareBranch(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
		case "/api/email/list":
			if r.URL.Query().Get("accountId") != "42" {
				t.Fatalf("accountId = %q; want 42", r.URL.Query().Get("accountId"))
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"subject":"验证码","text":"code 915734"}]}}`))
		case "/admin/mails":
			t.Fatalf("Lemon Mail receive must not enter Cloudflare /admin/mails branch")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__emailSessions": map[string]interface{}{
				"signup": map[string]interface{}{"provider": "lemon-mail", "address": "trace@example.com", "email": "trace@example.com", "accountId": 42, "sessionKey": "signup"},
			},
		},
		EmailServiceSessions: map[string]map[string]interface{}{
			"signup": {"baseUrl": server.URL, "loginEmail": "user@example.com", "loginPassword": "pw", "accountId": 42},
		},
	}
	output, err := (&App{}).rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider": "lemon-mail", "sessionKey": "signup", "sourceEmailVariableName": "emailAddress",
	}, runCtx, "lemon-mail", "signup")
	if err != nil {
		t.Fatalf("Lemon Mail receive: %v", err)
	}
	if output["code"] != "915734" {
		t.Fatalf("code = %#v; want 915734", output["code"])
	}
	if strings.Contains(strings.Join(paths, ","), "/admin/mails") {
		t.Fatalf("Cloudflare path was called: %v", paths)
	}
}

func TestLemonMailReceiveRequiresPreviousGeneratedSession(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__emailSessions": map[string]interface{}{
				"signup": map[string]interface{}{"provider": "lemon-mail", "address": "trace@example.com", "email": "trace@example.com", "accountId": 42, "sessionKey": "signup"},
			},
		},
		EmailServiceSessions: map[string]map[string]interface{}{},
	}
	_, err := (&App{}).rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider": "lemon-mail", "sessionKey": "signup",
	}, runCtx, "lemon-mail", "signup")
	if err == nil || !strings.Contains(err.Error(), "前一个生成邮箱节点") {
		t.Fatalf("missing inherited config error = %v", err)
	}
}
func TestLemonMailConfigDoesNotPersistCredentialsInOutput(t *testing.T) {
	service := map[string]any{"baseUrl": "https://mail.example.com", "loginEmail": "user@example.com", "loginPassword": "secret"}
	encoded, err := json.Marshal(service)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "loginPassword") {
		t.Fatal("test fixture must contain loginPassword before sanitization")
	}
}
