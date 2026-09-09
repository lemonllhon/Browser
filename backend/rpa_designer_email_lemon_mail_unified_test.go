package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestLemonMailConfigUsesGenericLoginFields(t *testing.T) {
	merged := rpaDesignerMergedLemonMailConfig(nil, map[string]any{
		"lemonMailJson": `{"baseUrl":"https://mail.example.com","loginEmail":"user@example.com","loginPassword":"pw"}`,
	})
	if merged["loginEmail"] != "user@example.com" || merged["loginPassword"] != "pw" {
		t.Fatalf("generic credentials not preserved: %#v", merged)
	}
	if _, ok := merged["adminEmail"]; ok {
		t.Fatal("generic config must not synthesize adminEmail")
	}
	if _, ok := merged["adminPassword"]; ok {
		t.Fatal("generic config must not synthesize adminPassword")
	}
}

func TestLemonMailConfigDefaultsContainNoDeploymentCredentials(t *testing.T) {
	for _, key := range []string{"baseUrl", "loginEmail", "loginPassword", "domains"} {
		if strings.Contains(key, "admin") {
			t.Fatalf("legacy admin key should not be part of generic config: %s", key)
		}
	}
}

func TestLemonMailHashCommentJSON(t *testing.T) {
	raw := `{
  # 服务地址
  "baseUrl": "https://mail.example.com/#fragment", # URL 中的 # 不能删除
  "loginEmail": "user#tag@example.com",
  "loginPassword": "pass#word",
  "domains": ["example.com", "mail.example.com"] # 选择的域名
}`
	decoded, err := parseRpaDesignerJSONWithHashComments(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if decoded["baseUrl"] != "https://mail.example.com/#fragment" || decoded["loginEmail"] != "user#tag@example.com" || decoded["loginPassword"] != "pass#word" {
		t.Fatalf("hash inside strings changed: %#v", decoded)
	}
	if _, ok := decoded["domains"].([]any); !ok {
		t.Fatalf("domains not decoded: %#v", decoded["domains"])
	}
	encoded, err := json.Marshal(decoded)
	if err != nil || !strings.Contains(string(encoded), "user#tag@example.com") {
		t.Fatalf("decoded values not serializable: %s / %v", encoded, err)
	}
}

func TestLemonMailEmailListResponseMapping(t *testing.T) {
	response := map[string]any{"list": []any{map[string]any{"emailId": 1, "subject": "验证码", "text": "code 915734", "content": "code 915734", "createTime": "2026-09-09 10:00:00"}}}
	messages := rpaDesignerLemonMailMessagesFromResponse(response)
	if len(messages) != 1 || stringFromAny(anyMapFromAny(messages[0])["text"]) != "code 915734" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestLemonMailCreateMailboxUsesCurrentLoginAccount(t *testing.T) {
	paths := []string{}
	var addPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
		case "/api/account/add":
			_ = json.NewDecoder(r.Body).Decode(&addPayload)
			_, _ = w.Write([]byte(`{"code":200,"data":{"accountId":42,"email":"trace@example.com"}}`))
		case "/api/user/add":
			t.Fatalf("unified mailbox mode must not call /api/user/add")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	address, accountID, err := (&App{}).rpaDesignerLemonMailCreateMailbox(context.Background(), map[string]any{
		"baseUrl": server.URL, "loginEmail": "user@example.com", "loginPassword": "pw", "domains": []any{"example.com"}, "localPartMode": "fixed", "localPartPrefix": "trace",
	}, map[string]any{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if address != "trace@example.com" || accountID != "42" {
		t.Fatalf("address/accountID = %q/%q", address, accountID)
	}
	if !reflect.DeepEqual(paths, []string{"/api/login", "/api/account/add"}) {
		t.Fatalf("paths = %v", paths)
	}
	if addPayload["email"] != address {
		t.Fatalf("add payload = %#v", addPayload)
	}
	if _, exists := addPayload["password"]; exists {
		t.Fatal("account/add must not receive a password")
	}
}

func TestLemonMailListUsesCurrentUserAccountAPI(t *testing.T) {
	var accountID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/email/list" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		accountID = r.URL.Query().Get("accountId")
		if r.URL.Query().Get("type") != "0" {
			t.Fatalf("type = %q", r.URL.Query().Get("type"))
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"subject":"验证码","text":"915734"}]}}`))
	}))
	defer server.Close()
	messages, err := rpaDesignerLemonMailListMessages(context.Background(), map[string]any{"baseUrl": server.URL, "accountId": 42}, "jwt", "user@example.com", map[string]any{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if accountID != "42" || len(messages) != 1 {
		t.Fatalf("accountID/messages = %q/%d", accountID, len(messages))
	}
}
