package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func lemonMailRecoveryDefinition(baseURL string) rpaDesignerWorkflowDefinition {
	return rpaDesignerWorkflowDefinition{
		Nodes: []rpaDesignerWorkflowNode{
			{ID: "generate", Type: "email", Config: map[string]any{
				"mode": "generate", "provider": "lemon-mail", "emailVariableName": "signupEmail",
				"lemonMailJson": map[string]any{"baseUrl": baseURL, "loginEmail": "service@example.com", "loginPassword": "private-mail-password", "domains": []any{"example.com"}, "localPartMode": "fixed", "localPartPrefix": "trace"},
			}},
			{ID: "receive", Type: "email", Config: map[string]any{
				"mode": "receive-code", "provider": "lemon-mail", "sourceEmailVariableName": "signupEmail", "timeoutMs": 1000,
			}},
		},
		Edges: []rpaDesignerWorkflowEdge{{Source: "generate", Target: "receive"}},
	}
}

func TestLemonMailReceiveRestoresServiceAfterStorageRoundTrip(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "with-source-node"
		if legacy {
			name = "legacy-session"
		}
		t.Run(name, func(t *testing.T) {
			var creates, lists atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/login":
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					if body["password"] != "private-mail-password" {
						t.Error("login did not use the generating node's credentials")
					}
					_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
				case "/api/account/add":
					creates.Add(1)
					_, _ = w.Write([]byte(`{"code":200,"data":{"accountId":42,"email":"trace@example.com"}}`))
				case "/api/email/list":
					lists.Add(1)
					if r.URL.Query().Get("accountId") != "42" {
						t.Error("receive did not preserve the original mailbox accountId")
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{"list": []any{map[string]any{
						"subject": "Your GitHub launch code", "text": "Here's your GitHub launch code!\nContinue signing up by entering the code below:\n01234567\nOpen GitHub",
						"createTime": time.Now().Add(time.Second).Format(time.RFC3339Nano),
					}}}})
				default:
					t.Errorf("unexpected endpoint: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			definition := lemonMailRecoveryDefinition(server.URL)
			app := &App{}
			runCtx := &rpaDesignerRunContext{WorkflowID: "signup", Variables: map[string]any{}, EmailWorkflowDefinition: &definition}
			output, err := app.executeRpaDesignerNode(context.Background(), &rpaDesignerTargetSession{}, definition.Nodes[0], runCtx)
			if err != nil {
				t.Fatal(err)
			}
			generatedSession := anyMapFromAny(output["variable:__lastEmailSession"])
			if generatedSession["sourceNodeId"] != "generate" || generatedSession["sourceWorkflowId"] != "signup" {
				t.Fatal("generated session did not record its source node")
			}
			if legacy {
				delete(generatedSession, "sourceNodeId")
				delete(generatedSession, "sourceWorkflowId")
			}
			rpaDesignerApplyNodeOutput(runCtx, output, "success")
			storage := rpaDesignerStorageFromVariables(runCtx.Variables)
			encoded, err := json.Marshal(storage)
			if err != nil {
				t.Fatal(err)
			}
			for _, forbidden := range []string{"private-mail-password", "service@example.com", "loginPassword", "lemonMail", server.URL} {
				if strings.Contains(string(encoded), forbidden) {
					t.Fatalf("service configuration leaked into persistent state: %s", forbidden)
				}
			}
			var restoredStorage map[string]any
			if err := json.Unmarshal(encoded, &restoredStorage); err != nil {
				t.Fatal(err)
			}
			// A new run restores public storage only, just like from-node / single-node.
			resumed := &rpaDesignerRunContext{WorkflowID: "signup", Variables: rpaDesignerVariablesFromStorage(restoredStorage)}
			steps, err := app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, resumed, "receive", 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(steps) != 1 || steps[0].Status != "success" || resumed.Variables["emailCode"] != "01234567" {
				t.Fatalf("resume did not return the eight-digit string: steps=%d code=%v", len(steps), resumed.Variables["emailCode"])
			}
			if creates.Load() != 1 || lists.Load() != 1 {
				t.Fatalf("unexpected mailbox creates/reads: %d/%d", creates.Load(), lists.Load())
			}
			// The same public output/log contract must hold after recovery and receiving.
			encoded, err = json.Marshal(map[string]any{"variables": resumed.Variables, "steps": steps})
			if err != nil || strings.Contains(string(encoded), "private-mail-password") || strings.Contains(string(encoded), "service@example.com") {
				t.Fatal("restored credentials leaked into receive output/logs")
			}
		})
	}
}

func TestLemonMailServiceRecoverySelectsOnlyMatchingGenerator(t *testing.T) {
	for _, name := range []string{"unique-legacy", "source-wins", "ambiguous", "disconnected", "disabled", "wrong-variable", "wrong-key", "wrong-workflow", "missing-source", "invalid-config", "stale-cache"} {
		t.Run(name, func(t *testing.T) {
			definition := lemonMailRecoveryDefinition("https://mail.example.com")
			session := map[string]any{"provider": "lemon-mail", "address": "trace@example.com", "accountId": 42, "sessionKey": "default"}
			runCtx := &rpaDesignerRunContext{WorkflowID: "signup", EmailWorkflowDefinition: &definition,
				Variables: map[string]any{"signupEmail": "trace@example.com", "__emailSessions": map[string]any{"default": session}}}
			wantError := ""
			switch name {
			case "source-wins", "ambiguous":
				other := definition.Nodes[0]
				other.ID = "other-generator"
				definition.Nodes = append(definition.Nodes, other)
				definition.Edges = append(definition.Edges, rpaDesignerWorkflowEdge{Source: other.ID, Target: "receive"})
				if name == "source-wins" {
					session["sourceNodeId"] = "generate"
					session["sourceWorkflowId"] = "signup"
				} else {
					wantError = "多个生成邮箱节点"
				}
			case "disconnected":
				definition.Edges = nil
				wantError = "未找到"
			case "disabled":
				definition.Nodes[0].Config["disableBlock"] = true
				wantError = "未找到"
			case "wrong-variable":
				definition.Nodes[1].Config["sourceEmailVariableName"] = "signupEmailx"
				wantError = "邮箱变量名"
			case "wrong-key":
				definition.Nodes[0].Config["sessionKey"] = "another-mailbox"
				wantError = "会话键"
			case "wrong-workflow":
				session["sourceWorkflowId"] = "another-workflow"
				wantError = "其他工作流"
			case "missing-source":
				session["sourceNodeId"] = "deleted-generator"
				wantError = "未找到"
			case "invalid-config":
				delete(anyMapFromAny(definition.Nodes[0].Config["lemonMailJson"]), "loginPassword")
				wantError = "服务配置无法恢复"
			case "stale-cache":
				runCtx.EmailServiceSessions = map[string]map[string]any{"default": {"baseUrl": "https://wrong-service.example.com", "accountId": "99"}}
			}
			err := rpaDesignerRestoreLemonMailService(definition.Nodes[1], runCtx)
			if wantError != "" {
				if err == nil || !strings.Contains(err.Error(), wantError) {
					t.Fatalf("wanted %q, got %v", wantError, err)
				}
				if len(runCtx.EmailServiceSessions) != 0 {
					t.Fatal("failed recovery retained a service cache")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			service := runCtx.EmailServiceSessions["default"]
			if service["baseUrl"] != "https://mail.example.com" || service["accountId"] != 42 || session["sourceNodeId"] != "generate" {
				t.Fatal("service recovery did not use the matching generator and original mailbox")
			}
		})
	}
}
