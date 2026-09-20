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

func TestLemonMailOrdinaryUserCanDiscoverCreateAndReceive(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/login" && r.URL.Path != "/api/setting/websiteConfig" && r.Header.Get("Authorization") != "ordinary-user-token" {
			t.Error("request did not authenticate as the ordinary user")
		}
		switch r.URL.Path {
		case "/api/login":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["email"] != "member@login.example" || payload["password"] != "member-password" {
				t.Error("login must use the configured ordinary account")
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"token":"ordinary-user-token"}}`))
		case "/api/setting/websiteConfig":
			_, _ = w.Write([]byte(`{"code":200,"data":{"domainList":["@login.example","@allowed.example","@blocked.example"],"excludeOwnDomain":1}}`))
		case "/api/my/loginUserInfo":
			_, _ = w.Write([]byte(`{"code":200,"data":{"email":"member@login.example","type":2,"permKeys":["account:add","account:query"],"role":{"availDomain":"login.example,allowed.example"}}}`))
		case "/api/account/add":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["email"] != "trace@allowed.example" {
				t.Errorf("unexpected generated address: %v", payload["email"])
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"accountId":42}}`))
		case "/api/email/list":
			if r.URL.Query().Get("accountId") != "42" || r.URL.Query().Get("allReceive") != "0" {
				t.Error("receive must read the user's generated mailbox only")
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"list":[{"text":"code 01234567","toEmail":"trace@allowed.example"}]}}`))
		default:
			// The real ordinary user cannot access administrative settings or users.
			_, _ = w.Write([]byte(`{"code":403,"message":"权限不足"}`))
		}
	}))
	defer server.Close()
	service := map[string]any{"baseUrl": server.URL, "loginEmail": "member@login.example", "loginPassword": "member-password"}
	app := &App{}
	result, err := app.RpaDesignerEmailServiceTest(context.Background(), RpaDesignerEmailServiceTestInput{Service: service})
	if err != nil || result == nil || !result.OK {
		t.Fatalf("ordinary-user discovery failed: result=%+v err=%v paths=%v", result, err, paths)
	}
	if !reflect.DeepEqual(result.Domains, []string{"allowed.example"}) {
		t.Fatalf("domains must respect role and own-domain restriction: %v", result.Domains)
	}
	service["availableDomains"] = result.Domains
	service["domains"] = result.Domains
	service["localPartMode"] = "fixed"
	service["localPartPrefix"] = "trace"
	runCtx := &rpaDesignerRunContext{Variables: map[string]any{}}
	generated, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{"lemonMail": service}, runCtx, "lemon-mail", "signup")
	if err != nil {
		t.Fatal(err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")
	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{"timeoutMs": 1000}, runCtx, "lemon-mail", "signup")
	if err != nil || output["code"] != "01234567" {
		t.Fatalf("ordinary-user receive failed: output=%v err=%v", output, err)
	}
	wantPaths := []string{"/api/login", "/api/setting/websiteConfig", "/api/my/loginUserInfo", "/api/login", "/api/account/add", "/api/login", "/api/email/list"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("must use public and current-user endpoints only: %v", paths)
	}
}

func TestLemonMailDomainDiscoveryHonorsCurrentAccountRules(t *testing.T) {
	for _, test := range []struct {
		name, domains, user string
		excludeOwn          int
		want                []string
		wantError           string
	}{
		{"normal-unrestricted", `["@login.example","@other.example","@OTHER.EXAMPLE",""]`, `{"email":"member@login.example","type":2,"role":{"availDomain":""}}`, 0, []string{"login.example", "other.example"}, ""},
		{"role-string", `["@login.example","@other.example"]`, `{"email":"member@login.example","type":2,"role":{"availDomain":"OTHER.EXAMPLE,disabled.example"}}`, 0, []string{"other.example"}, ""},
		{"role-array", `["@login.example","@other.example"]`, `{"email":"member@login.example","type":2,"role":{"availDomain":["other.example"]}}`, 0, []string{"other.example"}, ""},
		{"exclude-own", `"@LOGIN.example, @other.example"`, `{"email":"member@login.example","type":2,"role":{"availDomain":""}}`, 1, []string{"other.example"}, ""},
		{"admin", `["@login.example","@other.example"]`, `{"email":"admin@login.example","type":0,"role":{"availDomain":"restricted.example"}}`, 1, []string{"login.example", "other.example"}, ""},
		{"admin-permission", `["@login.example","@other.example"]`, `{"email":"admin@login.example","permKeys":["*"]}`, 1, []string{"login.example", "other.example"}, ""},
		{"missing-type-is-not-admin", `["@login.example","@other.example"]`, `{"email":"member@login.example","role":{"availDomain":"other.example"}}`, 0, []string{"other.example"}, ""},
		{"no-authorized-domain", `["@login.example"]`, `{"email":"member@login.example","type":2,"role":{"availDomain":"other.example"}}`, 0, nil, "当前账号没有可用于创建邮箱的域名"},
		{"no-site-domains", `[]`, `{"email":"member@login.example","type":2}`, 0, nil, "未返回可用域名"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var data any
				switch r.URL.Path {
				case "/api/login":
					data = map[string]any{"token": "jwt"}
				case "/api/setting/websiteConfig":
					data = map[string]any{"domainList": json.RawMessage(test.domains), "excludeOwnDomain": test.excludeOwn}
				case "/api/my/loginUserInfo":
					data = json.RawMessage(test.user)
				default:
					t.Errorf("unexpected endpoint: %s", r.URL.Path)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": data})
			}))
			defer server.Close()
			domains, err := rpaDesignerLemonMailFetchDomains(context.Background(), map[string]any{"baseUrl": server.URL, "loginEmail": "member@login.example", "loginPassword": "pw"})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("want %q, got %v", test.wantError, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(domains, test.want) {
				t.Fatalf("domains=%v want=%v err=%v", domains, test.want, err)
			}
		})
	}
}

func TestLemonMailDomainDiscoveryPreservesAccessErrors(t *testing.T) {
	for _, path := range []string{"/api/login", "/api/setting/websiteConfig", "/api/my/loginUserInfo"} {
		t.Run(path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/setting/query" {
					t.Error("must never fall back to administrative settings")
				}
				if r.URL.Path == path {
					_, _ = w.Write([]byte(`{"code":403,"message":"denied"}`))
					return
				}
				if r.URL.Path == "/api/login" {
					_, _ = w.Write([]byte(`{"code":200,"data":{"token":"jwt"}}`))
				} else {
					_, _ = w.Write([]byte(`{"code":200,"data":{"domainList":["@example.com"]}}`))
				}
			}))
			defer server.Close()
			_, err := rpaDesignerLemonMailFetchDomains(context.Background(), map[string]any{"baseUrl": server.URL, "loginEmail": "member@example.com", "loginPassword": "pw", "domains": []string{"stale.example"}})
			if !rpaDesignerLemonMailErrorHasStatus(err, 403) || !strings.Contains(err.Error(), path) {
				t.Fatalf("must preserve the actual failed endpoint and permission error: %v", err)
			}
		})
	}
}
