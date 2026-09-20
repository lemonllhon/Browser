package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func lemonMailPollFixture(baseURL string) (map[string]any, map[string]any, map[string]any) {
	return map[string]any{"baseUrl": baseURL, "loginEmail": "user@example.com", "loginPassword": "private-password"},
		map[string]any{"timeoutMs": 1500, "pollIntervalMs": 500, "sender": "noreply@github.com", "codeRegex": `\b([0-9]{8})\b`},
		map[string]any{"accountId": "42", "address": "signup@example.com"}
}

func TestLemonMailReceiveRefreshesInvalidatedSharedLogin(t *testing.T) {
	for _, envelopeOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("envelope-only-%t", envelopeOnly), func(t *testing.T) {
			var logins, lists atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/login":
					_, _ = fmt.Fprintf(w, `{"code":200,"data":{"token":"jwt-%d"}}`, logins.Add(1))
				case "/api/email/list":
					lists.Add(1)
					if r.URL.Query().Get("accountId") != "42" || r.URL.Query().Get("allReceive") != "0" {
						t.Error("receive must keep the generated mailbox and disable the aggregate inbox")
					}
					if r.Header.Get("Authorization") == "jwt-1" {
						if envelopeOnly {
							_, _ = w.Write([]byte(`{"code":401,"message":"expired"}`))
						} else {
							w.WriteHeader(http.StatusUnauthorized)
							_, _ = w.Write([]byte("expired"))
						}
						return
					}
					_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"sendEmail":"noreply@github.com","text":"01234567"}]}}`))
				default:
					t.Errorf("unexpected request (must not create another mailbox): %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			service, config, session := lemonMailPollFixture(server.URL)
			code, _, err := (&App{}).rpaDesignerLemonMailWaitForCode(context.Background(), service, config, session)
			if err != nil || code != "01234567" || logins.Load() != 2 || lists.Load() != 2 {
				t.Fatalf("code=%q err=%v logins=%d lists=%d", code, err, logins.Load(), lists.Load())
			}
		})
	}
}

func TestLemonMailGenerationUsesServerTimeAcrossClockSkewAndResume(t *testing.T) {
	serverTime := time.Date(2026, 9, 20, 3, 16, 25, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", serverTime.Format(http.TimeFormat))
		switch r.URL.Path {
		case "/api/login":
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
		case "/api/account/add":
			// A restored mailbox's original creation date must not admit old mail.
			_, _ = w.Write([]byte(`{"code":200,"data":{"accountId":42,"createTime":"2020-01-01 00:00:00"}}`))
		case "/api/email/list":
			_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"text":"11111111","createTime":"2020-01-01 00:00:00"},{"text":"01234567","createTime":"2026-09-20 03:16:44"}]}}`))
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	definition := lemonMailRecoveryDefinition(server.URL)
	runCtx := &rpaDesignerRunContext{WorkflowID: "clock-skew", Variables: map[string]any{}, EmailWorkflowDefinition: &definition}
	app := &App{}
	output, err := app.executeRpaDesignerNode(context.Background(), &rpaDesignerTargetSession{}, definition.Nodes[0], runCtx)
	if err != nil {
		t.Fatal(err)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if session["serverGeneratedAt"] != "2026-09-20T03:16:25Z" {
		t.Fatalf("server baseline not persisted: %v", session["serverGeneratedAt"])
	}
	// Same timestamps as the failed run: workstation time would reject the mail.
	session["createdAt"] = "2026-09-20T11:17:52.5229286+08:00"
	session["generatedAt"] = session["createdAt"]
	rpaDesignerApplyNodeOutput(runCtx, output, "success")
	encoded, err := json.Marshal(rpaDesignerStorageFromVariables(runCtx.Variables))
	if err != nil {
		t.Fatal(err)
	}
	var storage map[string]any
	if err := json.Unmarshal(encoded, &storage); err != nil {
		t.Fatal(err)
	}
	resumed := &rpaDesignerRunContext{WorkflowID: "clock-skew", Variables: rpaDesignerVariablesFromStorage(storage)}
	_, err = app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, resumed, "receive", 1)
	if err != nil || resumed.Variables["emailCode"] != "01234567" {
		t.Fatalf("server baseline did not survive resume: code=%v err=%v", resumed.Variables["emailCode"], err)
	}
	config := rpaDesignerEmailConfigWithSessionBaseline(map[string]any{"filterAfterTimestamp": "2026-09-20T04:00:00Z"}, nil, session)
	if config["filterAfterTimestamp"] != "2026-09-20T04:00:00Z" {
		t.Fatal("server baseline must not override an explicit cutoff")
	}
	legacy := cloneInterfaceMap(session)
	delete(legacy, "serverGeneratedAt")
	config = rpaDesignerEmailConfigWithSessionBaseline(map[string]any{}, nil, legacy)
	code, _ := rpaDesignerExtractEmailCode(map[string]any{"messages": []any{map[string]any{"time": "2026-09-20 03:16:44", "text": "01234567"}}}, config, nil)
	if code != "" {
		t.Fatal("fixture must reproduce the original time-filter rejection without the server baseline")
	}
}

func TestLemonMailReceiveBoundsRefreshAndReportsPermissionErrors(t *testing.T) {
	for _, status := range []int{401, 403} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var logins atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/login" {
					logins.Add(1)
					_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
					return
				}
				_, _ = fmt.Fprintf(w, `{"code":%d,"message":"denied"}`, status)
			}))
			defer server.Close()
			service, config, session := lemonMailPollFixture(server.URL)
			_, _, err := (&App{}).rpaDesignerLemonMailWaitForCode(context.Background(), service, config, session)
			wantLogins := int32(1)
			if status == 401 {
				wantLogins = 2
			}
			if err == nil || !strings.Contains(err.Error(), fmt.Sprint(status)) || strings.Contains(err.Error(), "超时") || logins.Load() != wantLogins {
				t.Fatalf("err=%v logins=%d", err, logins.Load())
			}
		})
	}
}

func TestLemonMailReceiveLoadsFullBodyAfterTruncatedPreview(t *testing.T) {
	var detailReads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login":
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
		case "/api/email/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{"list": []any{
				map[string]any{"emailId": 1, "sendEmail": "other@example.com", "text": "unrelated"},
				map[string]any{"emailId": 2, "sendEmail": "noreply@github.com", "text": strings.Repeat("preview ", 40), "toEmail": "signup@example.com", "createTime": "2026-09-20 03:00:00"},
			}}})
		case "/api/email/content":
			detailReads.Add(1)
			if r.URL.Query().Get("emailId") != "2" {
				t.Error("must only fetch the matching sender's message")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{"emailId": 2, "text": strings.Repeat("preview ", 40) + "\n01234567"}})
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	service, config, session := lemonMailPollFixture(server.URL)
	config["filterAfterTimestamp"] = "2026-09-20T02:59:00Z"
	code, message, err := (&App{}).rpaDesignerLemonMailWaitForCode(context.Background(), service, config, session)
	if err != nil || code != "01234567" || detailReads.Load() != 1 {
		t.Fatalf("code=%q err=%v detailReads=%d", code, err, detailReads.Load())
	}
	if anyMapFromAny(message)["sender"] != "noreply@github.com" {
		t.Fatal("detail response lost the original message metadata")
	}
}

func TestLemonMailDetailCacheAndOptOut(t *testing.T) {
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/email/content" {
			reads.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"data":{"text":"no digits in full body"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"emailId":2,"sendEmail":"noreply@github.com","text":"preview"}]}}`))
	}))
	defer server.Close()
	service, config, _ := lemonMailPollFixture(server.URL)
	config["accountId"] = "42"
	cache := map[string]map[string]any{}
	for range 2 {
		_, _, _, err := rpaDesignerLemonMailPollCode(context.Background(), service, config, "jwt", "signup@example.com", cache)
		if err != nil {
			t.Fatal(err)
		}
	}
	config["fetchDetails"] = false
	_, _, _, err := rpaDesignerLemonMailPollCode(context.Background(), service, config, "jwt", "signup@example.com", map[string]map[string]any{})
	if err != nil || reads.Load() != 1 {
		t.Fatalf("err=%v detail reads=%d", err, reads.Load())
	}
}

func TestLemonMailTimeoutExplainsClockAndSenderFiltering(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/login" {
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"private-jwt"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"text":"private-mail-body 01234567","sendEmail":"noreply@github.com","createTime":"2026-09-20 03:00:00"},{"text":"87654321","sendEmail":"other@example.com","createTime":"2026-09-20 04:01:00"}]}}`))
	}))
	defer server.Close()
	service, config, session := lemonMailPollFixture(server.URL)
	config["timeoutMs"] = 80
	config["filterAfterTimestamp"] = "2026-09-20T04:00:00Z"
	_, _, err := (&App{}).rpaDesignerLemonMailWaitForCode(context.Background(), service, config, session)
	if err == nil {
		t.Fatal("expected timeout")
	}
	for _, want := range []string{"邮件 2 封", "时间过滤 1 封", "发件人不符 1 封", "系统时间"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %q in %v", want, err)
		}
	}
	for _, secret := range []string{"private-password", "private-jwt", "private-mail-body", "01234567"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("timeout leaked %s", secret)
		}
	}
}

func TestLemonMailReceiveDeadlineIncludesRequests(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	service, config, session := lemonMailPollFixture(server.URL)
	config["timeoutMs"] = 50
	start := time.Now()
	_, _, err := (&App{}).rpaDesignerLemonMailWaitForCode(context.Background(), service, config, session)
	if err == nil || !strings.Contains(err.Error(), "超时") || time.Since(start) > time.Second {
		t.Fatalf("deadline not enforced: %v after %v", err, time.Since(start))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = (&App{}).rpaDesignerLemonMailWaitForCode(ctx, service, config, session)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("parent cancellation must be preserved: %v", err)
	}
}

func TestLemonMailRequestRejectsHTTPAndMalformedSuccess(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		body   string
	}{
		{"http-error", 503, `{"code":200,"data":{}}`},
		{"missing-code", 200, `{"data":{}}`},
		{"invalid-data", 200, `{"code":200,"data":[]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := rpaDesignerLemonMailRequest(context.Background(), map[string]any{"baseUrl": server.URL}, http.MethodGet, "/api/email/list", nil, nil, "jwt")
			if err == nil {
				t.Fatal("invalid response was accepted as an empty inbox")
			}
		})
	}
}

func TestLemonMailProxyUsesSystemProxyAndHonorsBypass(t *testing.T) {
	for _, test := range []struct{ name, target, envProxy, noProxy, want string }{
		{"system", "https://mail.example.com", "", "", "http://127.0.0.1:7890"},
		{"explicit-environment", "https://mail.example.com", "http://127.0.0.1:7891", "", "http://127.0.0.1:7891"},
		{"no-proxy", "https://mail.example.com", "", "mail.example.com", ""},
		{"localhost", "http://127.0.0.1:1234", "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, key := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy"} {
				t.Setenv(key, "")
			}
			t.Setenv("HTTPS_PROXY", test.envProxy)
			t.Setenv("NO_PROXY", test.noProxy)
			systemProxy, _ := url.Parse("http://127.0.0.1:7890")
			req, _ := http.NewRequest(http.MethodGet, test.target, nil)
			got, err := rpaDesignerLemonMailProxyFunc(systemProxy)(req)
			value := ""
			if got != nil {
				value = got.String()
			}
			if err != nil || value != test.want {
				t.Fatalf("proxy=%q want=%q err=%v", value, test.want, err)
			}
		})
	}
}

func TestLemonMailLoginRoutesThroughConfiguredProxy(t *testing.T) {
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Host != "mail.example.invalid" || r.URL.Path != "/api/login" {
			t.Errorf("unexpected proxied target: %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	token, err := rpaDesignerLemonMailLogin(context.Background(), map[string]any{
		"baseUrl": "http://mail.example.invalid", "loginEmail": "user@example.com", "loginPassword": "pw",
	})
	if err != nil || token != "jwt" || calls.Load() != 1 {
		t.Fatalf("login did not use proxy: token present=%t calls=%d err=%v", token != "", calls.Load(), err)
	}
}

func TestLemonMailFakeIPConnectionDiagnostic(t *testing.T) {
	for _, ip := range []string{"198.18.27.28", "198.19.1.2", "192.0.2.1"} {
		source := &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP(ip), Port: 443}, Err: context.DeadlineExceeded}
		err := rpaDesignerLemonMailConnectionError(source)
		wantHint := strings.HasPrefix(ip, "198.")
		if strings.Contains(err.Error(), "Fake-IP") != wantHint || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected diagnostic for %s: %v", ip, err)
		}
	}
}
