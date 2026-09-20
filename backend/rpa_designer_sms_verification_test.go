package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type smsRoundTripper func(*http.Request) (*http.Response, error)

func (f smsRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func smsMockClient(t *testing.T, handler http.HandlerFunc) *http.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	base := server.Client().Transport
	return &http.Client{Transport: smsRoundTripper(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		address := *req.URL
		address.Scheme = target.Scheme
		address.Host = target.Host
		clone.URL = &address
		return base.RoundTrip(clone)
	})}
}
func smsContext() *rpaDesignerRunContext {
	return &rpaDesignerRunContext{RunID: "run", WorkflowID: "workflow", Variables: map[string]any{"__credentials": map[string]any{"main": map[string]any{"apiKey": "secret-canary-key"}}}}
}
func smsNode(id, mode, provider string) rpaDesignerWorkflowNode {
	return rpaDesignerWorkflowNode{ID: id, Type: "sms-verification", Config: map[string]any{"mode": mode, "provider": provider, "credentialRef": "main", "service": "test", "country": "1", "timeoutMs": 1000, "pollIntervalMs": 500}}
}
func smsApply(runCtx *rpaDesignerRunContext, output map[string]any) {
	rpaDesignerApplyNodeOutput(runCtx, output, "success")
}
func smsRun(t *testing.T, ctx *rpaDesignerRunContext, client *http.Client, node rpaDesignerWorkflowNode) map[string]any {
	t.Helper()
	out, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	smsApply(ctx, out)
	return out
}
func smsRequireCode(t *testing.T, err error, want string) {
	t.Helper()
	if got := rpaDesignerFailureCode(err); got != want {
		t.Fatalf("error code=%q want %q (%v)", got, want, err)
	}
}

func TestRpaDesignerSMSProvidersAcquireAndPoll(t *testing.T) {
	tests := []struct{ name, acquire, poll string }{
		{"hero-sms", `{"data":[{"id":"act-1","phoneNumber":"15551234567","price":0.2}]}`, `{"data":{"smsCode":"A7B9C2","smsText":"PRIVATE SMS BODY","receivedAt":"2026-09-20T01:00:00Z"}}`},
		{"smsotps-a", `{"id":123,"number":"15551234567","price":0.3}`, `{"status":"received","sms_code":"A7B9C2","full_text":"PRIVATE SMS BODY"}`},
		{"smsotps-b", `{"data":{"id":123,"number":"15551234567"}}`, `{"sms_code":"A7B9C2"}`},
		{"smsotps-d", `{"id":123,"phone":"15551234567"}`, `STATUS_OK:A7B9C2`},
		{"grizzly", `ACCESS_NUMBER:123:15551234567`, `STATUS_OK:A7B9C2`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests int
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				switch tc.name {
				case "hero-sms":
					if r.Header.Get("Authorization") != "ApiKey secret-canary-key" {
						t.Error("missing Hero auth")
					}
				case "grizzly":
					if r.URL.Query().Get("api_key") != "secret-canary-key" {
						t.Error("missing Grizzly auth")
					}
				default:
					if r.Header.Get("X-API-KEY") != "secret-canary-key" {
						t.Error("missing SMSOTPs auth")
					}
				}
				if requests == 1 {
					if tc.name != "grizzly" {
						if r.Method != "POST" {
							t.Error("purchase must POST")
						}
						var body map[string]any
						if json.NewDecoder(r.Body).Decode(&body) != nil {
							t.Error("invalid purchase JSON")
						}
						if tc.name == "hero-sms" && (body["amount"] != float64(1) || body["verificationType"] != "sms") {
							t.Errorf("invalid single order: %v", body)
						}
						if strings.HasPrefix(tc.name, "smsotps-") && body["provider"] != "provider_"+strings.TrimPrefix(tc.name, "smsotps-") {
							t.Errorf("provider=%v", body)
						}
						if _, exists := body["quantity"]; exists {
							t.Error("batch quantity sent")
						}
					} else if r.URL.Query().Get("action") != "getNumber" {
						t.Error("wrong purchase action")
					}
					io.WriteString(w, tc.acquire)
				} else {
					io.WriteString(w, tc.poll)
				}
			})
			run := smsContext()
			run.SMSWorkflowDefinition = &rpaDesignerWorkflowDefinition{Edges: []rpaDesignerWorkflowEdge{{Source: "acquire", Target: "form"}, {Source: "form", Target: "click"}, {Source: "click", Target: "receive"}}}
			acquire := smsNode("acquire", "acquire-number", tc.name)
			acquire.Config["amount"] = 99
			acquire.Config["quantity"] = 99
			out := smsRun(t, run, client, acquire)
			if out["phoneNumber"] != nil || out["code"] != nil {
				t.Fatal("raw SMS data duplicated at output root")
			}
			if run.Variables["phoneNumber"] != "15551234567" {
				t.Fatalf("number=%v", run.Variables["phoneNumber"])
			}
			run.LastOutput = map[string]any{"click": true} // LastOutput never selects the session.
			receive := smsNode("receive", "receive-code", "hero-sms")
			delete(receive.Config, "credentialRef")
			out = smsRun(t, run, client, receive)
			if out["provider"] != tc.name || run.Variables["smsCode"] != "A7B9C2" || out["status"] != "code_received" {
				t.Fatalf("receive=%v", out)
			}
			raw, _ := json.Marshal(out)
			if strings.Contains(string(raw), "PRIVATE SMS BODY") || strings.Contains(string(raw), "secret-canary-key") {
				t.Fatalf("provider secret leaked: %s", raw)
			}
			if requests != 2 {
				t.Fatalf("requests=%d", requests)
			}
		})
	}
}

func TestRpaDesignerSMSCredentialsAndUnknownPurchase(t *testing.T) {
	run := smsContext()
	for _, value := range []any{"", "[REDACTED]", "***", map[string]any{"apiKey": "[protected]"}, map[string]any{}} {
		run.Variables["__credentials"] = map[string]any{"main": value}
		_, err := rpaDesignerSMSCredential(run, "main")
		smsRequireCode(t, err, "sms_invalid_credentials")
	}
	run = smsContext()
	calls := 0
	client := &http.Client{Transport: smsRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("https://example.invalid/?api_key=secret-canary-key connection interrupted")
	})}
	node := smsNode("acquire", "acquire-number", "grizzly")
	out, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
	smsRequireCode(t, err, "sms_order_outcome_unknown")
	if strings.Contains(err.Error(), "secret-canary-key") || strings.Contains(err.Error(), "http://") || strings.Contains(err.Error(), "https://") {
		t.Fatal("raw URL leaked")
	}
	if out["status"] != "unknown" {
		t.Fatal("unknown order not retained")
	}
	_, err = rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
	smsRequireCode(t, err, "sms_session_conflict")
	if calls != 1 {
		t.Fatalf("purchase retried %d times", calls)
	}
	node.Config["apiKey"] = "plaintext-canary"
	_, err = rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
	smsRequireCode(t, err, "sms_invalid_credentials")
	delete(node.Config, "apiKey")
	node.Config["service"] = "{{variables.__credentials.main.apiKey}}"
	_, err = rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
	smsRequireCode(t, err, "sms_invalid_credentials")
}

func TestRpaDesignerSMSGrizzlyStatusesAndLifecycle(t *testing.T) {
	for _, status := range []string{"STATUS_WAIT_CODE", "STATUS_WAIT_RETRY:123456", "STATUS_WAIT_RESEND", "STATUS_CANCEL", "STATUS_OK:000123"} {
		t.Run(status, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, status) })
			p, _ := newRpaDesignerSMSProvider("grizzly", "secret-canary-key", client)
			result, err := p.poll(context.Background(), "123")
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(status, "STATUS_WAIT") && result.Code != "" {
				t.Fatal("old code reused")
			}
			if status == "STATUS_CANCEL" && result.Status != "cancelled" {
				t.Fatal(result)
			}
			if status == "STATUS_OK:000123" && result.Code != "000123" {
				t.Fatal("leading zero lost")
			}
		})
	}
	for action, status := range map[string]string{"ready": "1", "resend-code": "3", "finish": "6", "cancel": "8"} {
		t.Run(action, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("action") != "setStatus" || r.URL.Query().Get("status") != status {
					t.Error("wrong lifecycle request")
				}
				io.WriteString(w, map[string]string{"ready": "ACCESS_READY", "resend-code": "ACCESS_RETRY_GET", "finish": "ACCESS_ACTIVATION", "cancel": "ACCESS_CANCEL"}[action])
			})
			p, _ := newRpaDesignerSMSProvider("grizzly", "secret-canary-key", client)
			if err := p.mutate(context.Background(), action, "123"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRpaDesignerSMSHTTPBoundaries(t *testing.T) {
	for status, code := range map[int]string{401: "sms_invalid_credentials", 402: "sms_insufficient_balance", 403: "sms_invalid_credentials", 404: "sms_activation_not_found", 409: "sms_provider_error", 422: "sms_provider_error", 429: "sms_rate_limited", 500: "sms_provider_error"} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				io.WriteString(w, "secret-canary-key PRIVATE SMS BODY")
			})
			p, _ := newRpaDesignerSMSProvider("hero-sms", "secret-canary-key", client)
			_, err := p.poll(context.Background(), "123")
			smsRequireCode(t, err, code)
			if strings.Contains(err.Error(), "secret-canary-key") || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("body leaked")
			}
		})
	}
	for _, body := range []string{"BAD_KEY", "NO_BALANCE", "NO_NUMBERS", "NO_ACTIVATION", "BAD_ACTION", "BAD_STATUS", "SERVICE_UNAVAILABLE_REGION"} {
		t.Run(body, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
			p, _ := newRpaDesignerSMSProvider("grizzly", "secret-canary-key", client)
			_, err := p.poll(context.Background(), "123")
			if err == nil || strings.Contains(err.Error(), "secret-canary-key") {
				t.Fatal(err)
			}
		})
	}
	t.Run("oversize", func(t *testing.T) {
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, strings.Repeat("x", (1<<20)+1)) })
		p, _ := newRpaDesignerSMSProvider("hero-sms", "secret-canary-key", client)
		_, err := p.acquire(context.Background(), smsNode("x", "acquire-number", "hero-sms").Config)
		smsRequireCode(t, err, "sms_order_outcome_unknown")
	})
	t.Run("redirect", func(t *testing.T) {
		var leaked atomic.Bool
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
		defer other.Close()
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		})
		p, _ := newRpaDesignerSMSProvider("hero-sms", "secret-canary-key", client)
		_, err := p.poll(context.Background(), "123")
		if err == nil || leaked.Load() {
			t.Fatal("redirect followed")
		}
	})
}

func smsSeed(run *rpaDesignerRunContext, key, source, id string) map[string]any {
	session := map[string]any{"sessionKey": key, "sourceNodeId": source, "sourceWorkflowId": run.WorkflowID, "runId": run.RunID, "activationId": id, "provider": "hero-sms", "credentialRef": "main", "status": "active", "acquired": true, "phoneNumber": "15551234567"}
	rpaDesignerSMSStoreSession(run, session)
	return session
}
func TestRpaDesignerSMSUpstreamSelectionAndBranchIsolation(t *testing.T) {
	run := smsContext()
	run.SMSWorkflowDefinition = &rpaDesignerWorkflowDefinition{Edges: []rpaDesignerWorkflowEdge{{Source: "far", Target: "near"}, {Source: "near", Target: "click"}, {Source: "click", Target: "receive"}}}
	smsSeed(run, "old", "far", "a1")
	smsSeed(run, "new", "near", "a2")
	got, err := rpaDesignerSMSSessionForNode(run, "receive", nil, "receive-code")
	if err != nil || got["activationId"] != "a2" {
		t.Fatal(got, err)
	}
	got, err = rpaDesignerSMSSessionForNode(run, "receive", map[string]any{"activationId": "a1", "sessionKey": "new"}, "receive-code")
	if err != nil || got["activationId"] != "a1" {
		t.Fatal("activation priority", got, err)
	}
	got, err = rpaDesignerSMSSessionForNode(run, "receive", map[string]any{"sessionKey": "old"}, "receive-code")
	if err != nil || got["activationId"] != "a1" {
		t.Fatal(got, err)
	}
	run.SMSWorkflowDefinition.Edges = append(run.SMSWorkflowDefinition.Edges, rpaDesignerWorkflowEdge{Source: "other", Target: "click"})
	smsSeed(run, "other", "other", "a3")
	_, err = rpaDesignerSMSSessionForNode(run, "receive", nil, "receive-code")
	smsRequireCode(t, err, "sms_session_ambiguous")
	left, right := rpaDesignerCloneBranchContext(run), rpaDesignerCloneBranchContext(run)
	leftSessions := anyMapFromAny(left.Variables["__smsSessions"])
	anyMapFromAny(leftSessions["new"])["status"] = "code_received"
	rpaDesignerSMSStoreSession(left, anyMapFromAny(leftSessions["new"]))
	if anyMapFromAny(anyMapFromAny(right.Variables["__smsSessions"])["new"])["status"] != "active" {
		t.Fatal("mutable session shared across siblings")
	}
	smsSeed(left, "left-only", "left", "a4")
	if anyMapFromAny(right.Variables["__smsSessions"])["left-only"] != nil {
		t.Fatal("sibling session leaked")
	}
	if err := rpaDesignerSMSMergeSessions(run.Variables, left.Variables); err != nil {
		t.Fatal(err)
	}
	if anyMapFromAny(run.Variables["__smsSessions"])["left-only"] == nil {
		t.Fatal("join lost session")
	}
	smsSeed(right, "new", "near", "different")
	err = rpaDesignerSMSMergeSessions(run.Variables, right.Variables)
	smsRequireCode(t, err, "sms_session_conflict")
	if anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["new"])["activationId"] != "a2" {
		t.Fatal("conflict overwrote session")
	}
	foreign := smsSeed(run, "foreign", "foreign", "a5")
	foreign["sourceWorkflowId"] = "another"
	rpaDesignerSMSStoreSession(run, foreign)
	_, err = rpaDesignerSMSSessionForNode(run, "receive", map[string]any{"sessionKey": "foreign"}, "receive-code")
	smsRequireCode(t, err, "sms_session_conflict")
	run.RunID = "new-run"
	_, err = rpaDesignerSMSSessionForNode(run, "receive", nil, "receive-code")
	smsRequireCode(t, err, "sms_session_not_found")
}

func TestRpaDesignerSMSPollTimeoutRetryAndCancellation(t *testing.T) {
	for _, automatic := range []bool{false, true} {
		t.Run(map[bool]string{false: "no auto cancel", true: "explicit auto cancel"}[automatic], func(t *testing.T) {
			run := smsContext()
			smsSeed(run, "main-session", "acquire", "123")
			var cancelled int
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "DELETE" {
					cancelled++
					w.WriteHeader(204)
					return
				}
				io.WriteString(w, `{"data":null}`)
			})
			node := smsNode("receive", "receive-code", "hero-sms")
			node.Config["sessionKey"] = "main-session"
			node.Config["timeoutMs"] = 15
			node.Config["autoCancelOnTimeout"] = automatic
			_, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
			smsRequireCode(t, err, "sms_poll_timeout")
			if (cancelled == 1) != automatic {
				t.Fatalf("cancel calls=%d", cancelled)
			}
		})
	}
	t.Run("retry poll only", func(t *testing.T) {
		run := smsContext()
		smsSeed(run, "main-session", "acquire", "123")
		var calls int
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.Method != "GET" {
				t.Error("poll created order")
			}
			if calls == 1 {
				w.WriteHeader(429)
				return
			}
			io.WriteString(w, `{"data":{"smsCode":"001234"}}`)
		})
		node := smsNode("receive", "receive-code", "hero-sms")
		node.Config["sessionKey"] = "main-session"
		node.Config["timeoutMs"] = 2000
		smsRun(t, run, client, node)
		if calls != 2 || run.Variables["smsCode"] != "001234" {
			t.Fatal(calls)
		}
	})
	t.Run("fatal no retry", func(t *testing.T) {
		run := smsContext()
		smsSeed(run, "main-session", "acquire", "123")
		var calls int
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(401) })
		node := smsNode("receive", "receive-code", "hero-sms")
		node.Config["sessionKey"] = "main-session"
		_, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
		smsRequireCode(t, err, "sms_invalid_credentials")
		if calls != 1 {
			t.Fatal(calls)
		}
	})
	t.Run("cancel context", func(t *testing.T) {
		run := smsContext()
		smsSeed(run, "main-session", "acquire", "123")
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"data":null}`) })
		node := smsNode("receive", "receive-code", "hero-sms")
		node.Config["sessionKey"] = "main-session"
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		_, err := rpaDesignerRunSMSVerificationWithClient(ctx, node, run, client)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	})
}

func TestRpaDesignerSMSFormsLifecycleAndRedaction(t *testing.T) {
	run := smsContext()
	session := smsSeed(run, "selected", "acquire", "123")
	session["code"] = "Q7B9C2"
	session["codeVariableName"] = "customOtp"
	session["status"] = "code_received"
	rpaDesignerSMSStoreSession(run, session)
	run.Variables["customOtp"] = "Q7B9C2"
	run.SMSWorkflowDefinition = &rpaDesignerWorkflowDefinition{Edges: []rpaDesignerWorkflowEdge{{Source: "acquire", Target: "receive"}, {Source: "receive", Target: "form"}}}
	run.CurrentNodeID = "form"
	form := rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "sms-number"}, run)
	if form["value"] != "15551234567" {
		t.Fatal(form)
	}
	form = rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "sms-code"}, run)
	if form["value"] != "Q7B9C2" {
		t.Fatal(form)
	}
	if anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["selected"])["status"] != "code_received" {
		t.Fatal("resolution completed activation")
	}
	completion := rpaDesignerCompleteSMSCodeInput(run, form)
	if completion["smsStatus"] != "code_input_completed" {
		t.Fatal(completion)
	}
	saved := anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["selected"])
	if saved["codeInputCompletedAt"] == nil || saved["completedAt"] != nil {
		t.Fatal(saved)
	}
	missing := rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "sms-code", "smsSessionKey": "missing"}, run)
	if missing["__resolveError"] == nil {
		t.Fatal("missing code would be written empty")
	}
	expression := rpaDesignerFormsExpression(map[string]any{"valueSource": "sms-code", "selector": ".otp"})
	if !strings.Contains(expression, `"sms-code"`) {
		t.Fatal("SMS code not eligible for OTP split")
	}
	step := rpaDesignerCompactStepLog(RpaDesignerStepLog{Input: map[string]any{"variables": run.Variables, "config": map[string]any{"value": "Q7B9C2"}}, Output: map[string]any{"value": "Q7B9C2", "variable:customOtp": "Q7B9C2", "phoneNumber": "15551234567"}})
	raw, _ := json.Marshal(step)
	for _, secret := range []string{"Q7B9C2", "15551234567", "secret-canary-key"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("step leaked %s: %s", secret, raw)
		}
	}
	bundle := (&App{}).rpaDesignerBuildFailureBundle(context.Background(), nil, "run", "workflow", 0, smsNode("sms", "receive-code", "hero-sms"), nil, nil, nil, "failed Q7B9C2", run)
	raw, _ = json.Marshal(bundle)
	for _, secret := range []string{"Q7B9C2", "15551234567", "secret-canary-key"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("AI bundle leaked %s", secret)
		}
	}
	if !rpaDesignerHighRiskTakeoverTypes["sms-verification"] || rpaDesignerTakeoverToolsForNode("sms-verification") != nil {
		t.Fatal("SMS takeover can act")
	}
}

func TestRpaDesignerSMSFinishAndResendCapabilities(t *testing.T) {
	for _, provider := range []string{"hero-sms", "smsotps-a", "smsotps-b", "smsotps-d"} {
		t.Run(provider, func(t *testing.T) {
			var calls int
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if provider == "hero-sms" && r.URL.Path != "/api/v1/activations/123/finish" {
					t.Error(r.URL.Path)
				}
				if provider == "hero-sms" {
					io.WriteString(w, `{"success":true}`)
				} else {
					io.WriteString(w, `{"status":"active"}`)
				}
			})
			run := smsContext()
			session := smsSeed(run, "selected", "acquire", "123")
			session["provider"] = provider
			rpaDesignerSMSStoreSession(run, session)
			node := smsNode("finish", "finish", provider)
			node.Config["sessionKey"] = "selected"
			if strings.HasPrefix(provider, "smsotps-") {
				node.Config["finishMode"] = "provider"
				_, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
				smsRequireCode(t, err, "sms_capability_not_supported")
				node.Config["finishMode"] = "auto"
			}
			out := smsRun(t, run, client, node)
			if out["status"] != "finished" || out["providerFinished"] != (provider == "hero-sms") {
				t.Fatal(out)
			}
			if provider != "hero-sms" && calls != 1 {
				t.Fatal("provider finish should only query terminal status once")
			}
		})
	}
	p, _ := newRpaDesignerSMSProvider("hero-sms", "secret-canary-key", nil)
	smsRequireCode(t, p.mutate(context.Background(), "resend-code", "123"), "sms_capability_not_supported")
	if _, err := newRpaDesignerSMSProvider("smsotps-c", "secret-canary-key", nil); err == nil {
		t.Fatal("Provider C accepted")
	}
	if _, err := newRpaDesignerSMSProvider("smspool", "secret-canary-key", nil); err != nil {
		t.Fatal("documented SMSPool provider rejected", err)
	}
}

func TestRpaDesignerSMSDiagnosticQueries(t *testing.T) {
	cases := []struct{ provider, mode, path, response string }{
		{"hero-sms", "get-offers", "/api/v1/activations/offers/sms", `{"data":{"offers":[{"price":0.2,"count":3,"smsText":"must-not-escape","apiKey":"secret-canary-key"}]}}`},
		{"smsotps-a", "get-balance", "/api/balance", `{"balance":"1.25","api_key":"secret-canary-key"}`},
		{"smsotps-b", "get-offers", "/api/p_b/offers/test/1", `{"offers":[{"price":0.4,"count":8}]}`},
		{"grizzly", "get-balance", "/stubs/handler_api.php", `ACCESS_BALANCE:2.5`},
		{"grizzly", "get-offers", "/stubs/handler_api.php", `{"1":{"test":{"cost":0.5,"count":7}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.provider+tc.mode, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Method != "GET" {
					t.Errorf("query=%s %s", r.Method, r.URL.Path)
				}
				io.WriteString(w, tc.response)
			})
			output, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), smsNode("diagnostic", tc.mode, tc.provider), smsContext(), client)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(output)
			if strings.Contains(string(data), "secret-canary-key") || strings.Contains(string(data), "must-not-escape") {
				t.Fatal("diagnostic leaked provider payload")
			}
		})
	}
}

func TestRpaDesignerSMSResendClearsOldCodeAndDoesNotFinish(t *testing.T) {
	run := smsContext()
	session := smsSeed(run, "selected", "acquire", "123")
	session["provider"] = "smsotps-d"
	session["code"] = "112233"
	session["status"] = "code_received"
	session["codeVariableName"] = "customCode"
	rpaDesignerSMSStoreSession(run, session)
	run.Variables["customCode"] = "112233"
	var paths []string
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		io.WriteString(w, `{"success":true}`)
	})
	node := smsNode("resend", "resend-code", "smsotps-d")
	node.Config["sessionKey"] = "selected"
	output := smsRun(t, run, client, node)
	if output["status"] != "waiting_code" || run.Variables["customCode"] != "" || len(paths) != 1 || paths[0] != "/api/resend-sms/123" {
		t.Fatal(output, paths)
	}
	saved := anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["selected"])
	if saved["previousCode"] != "112233" || saved["completedAt"] != nil {
		t.Fatal(saved)
	}
}

func TestRpaDesignerSMSParallelWorkflowJoin(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "ambiguous", true: "explicit selection"}[explicit], func(t *testing.T) {
			var orders, polls int
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					orders++
					if orders == 1 {
						io.WriteString(w, `{"data":{"id":"a1","phoneNumber":"15551234561"}}`)
					} else {
						io.WriteString(w, `{"data":{"id":"a2","phoneNumber":"15551234562"}}`)
					}
					return
				}
				polls++
				io.WriteString(w, `{"data":{"smsCode":"ABC123"}}`)
			})
			first, second := smsNode("first", "acquire-number", "hero-sms"), smsNode("second", "acquire-number", "hero-sms")
			receive := smsNode("receive", "receive-code", "hero-sms")
			if explicit {
				receive.Config["sessionKey"] = "first"
			}
			definition := rpaDesignerWorkflowDefinition{Nodes: []rpaDesignerWorkflowNode{
				{ID: "trigger", Type: "trigger", Config: map[string]any{}}, first, second, {ID: "join", Type: "wait-connections", Config: map[string]any{}}, receive,
			}, Edges: []rpaDesignerWorkflowEdge{{ID: "b1", Source: "trigger", Target: "first"}, {ID: "b2", Source: "trigger", Target: "second"}, {ID: "j1", Source: "first", Target: "join"}, {ID: "j2", Source: "second", Target: "join"}, {ID: "end", Source: "join", Target: "receive"}}}
			app := &App{rpaDesignerRunEffects: &rpaDesignerRunEffects{executeNode: func(ctx context.Context, target *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, run *rpaDesignerRunContext) (map[string]any, error) {
				if node.Type == "sms-verification" {
					return rpaDesignerRunSMSVerificationWithClient(ctx, node, run, client)
				}
				return defaultRpaDesignerRunnerRegistry().execute(nil, ctx, target, node, run)
			}}}
			run := smsContext()
			steps, err := app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, run, "trigger", 20)
			if orders != 2 || len(anyMapFromAny(run.Variables["__smsSessions"])) != 2 {
				t.Fatalf("orders=%d sessions=%v steps=%v", orders, run.Variables["__smsSessions"], steps)
			}
			if explicit {
				if err != nil || polls != 1 || run.Variables["smsCode"] != "ABC123" {
					t.Fatal(err, polls, run.Variables["smsCode"])
				}
			} else {
				if err == nil || !strings.Contains(err.Error(), "sms_session_ambiguous") || polls != 0 {
					t.Fatal(err, polls)
				}
			}
		})
	}
}

func TestRpaDesignerSMSFormsFollowExplicitSelection(t *testing.T) {
	run := smsContext()
	run.SMSWorkflowDefinition = &rpaDesignerWorkflowDefinition{Edges: []rpaDesignerWorkflowEdge{{Source: "receive", Target: "form"}}}
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"data":{"smsCode":"001122"}}`) })
	node := smsNode("receive", "receive-code", "hero-sms")
	node.Config["activationId"] = "explicit-123"
	smsRun(t, run, client, node)
	run.CurrentNodeID = "form"
	resolved := rpaDesignerResolveFormInputValue(map[string]any{"valueSource": "sms-code"}, run)
	if resolved["__resolveError"] != nil || resolved["value"] != "001122" {
		t.Fatal(resolved)
	}
	// Explicit recovery does not create a new purchase eligible for auto acquire inheritance.
	_, err := rpaDesignerSMSSessionForNode(run, "form", nil, "receive-code")
	smsRequireCode(t, err, "sms_session_not_found")
}
