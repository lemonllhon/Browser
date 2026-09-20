package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRpaDesignerSMSDocumentedDirectories(t *testing.T) {
	cases := []struct {
		provider, mode, path, action, body string
		count                              int
	}{
		{"smsotps-a", "get-countries", "/provider_a_countries.json", "", `{"16":{"name":"United Kingdom","operators":["any","o2"]}}`, 1},
		{"smsotps-b", "get-countries", "/provider_b_countries.json", "", `{"0":{"name":"Russia","operators":["any"]}}`, 1},
		{"smsotps-d", "get-countries", "/provider_d_countries.json", "", `{"74":{"name":"Afghanistan","operators":["any"]}}`, 1},
		{"smsotps-a", "get-services", "/provider_a_services.json", "", `{"tg":"Telegram","wa":"Whatsapp"}`, 2},
		{"smsotps-b", "get-services", "/provider_b_services.json", "", `{"fb":"Facebook"}`, 1},
		{"smsotps-d", "get-services", "/provider_d_services.json", "", `{"tg":"Telegram"}`, 1},
		{"grizzly", "get-countries", "/stubs/handler_api.php", "getCountries", `{"22":{"id":22,"eng":"India","rus":"Индия"}}`, 1},
		{"grizzly", "get-services", "/stubs/handler_api.php", "getServicesList", `{"services":[{"code":"kt","name":"KakaoTalk"}]}`, 1},
		{"smspool", "get-countries", "/country/retrieve_all", "", `[{"ID":1,"name":"United States","short_name":"US"}]`, 1},
		{"smspool", "get-services", "/service/retrieve_all", "", `[{"ID":1,"name":"1688"},{"ID":2,"name":"1Q"}]`, 2},
	}
	for _, tc := range cases {
		t.Run(tc.provider+"/"+tc.mode, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != tc.path {
					t.Errorf("request=%s %s", r.Method, r.URL.Path)
				}
				if tc.provider == "grizzly" {
					if r.URL.Query().Get("action") != tc.action || r.URL.Query().Get("api_key") != "secret-canary-key" {
						t.Error("Grizzly directory parameters missing")
					}
				} else if r.Header.Get("Authorization") != "" || r.Header.Get("X-API-KEY") != "" || r.URL.Query().Get("key") != "" {
					t.Error("public catalog received credentials")
				}
				if tc.provider == "smspool" && tc.mode == "get-services" && r.URL.Query().Get("country") != "1" {
					t.Error("country filter missing")
				}
				io.WriteString(w, tc.body)
			})
			node := smsNode("directory", tc.mode, tc.provider)
			node.Config["resultVariableName"] = "directoryResult"
			run := smsContext()
			if tc.provider != "grizzly" {
				delete(run.Variables, "__credentials")
				delete(node.Config, "credentialRef")
			}
			output := smsRun(t, run, client, node)
			result := anyMapFromAny(output["result"])
			if result["count"] != tc.count || run.Variables["directoryResult"] == nil {
				t.Fatal(result)
			}
			raw, _ := json.Marshal(output)
			if strings.Contains(string(raw), "secret-canary-key") {
				t.Fatal("credential leaked into directory")
			}
		})
	}
}

func TestRpaDesignerSMSDirectoryCompletenessAndValidation(t *testing.T) {
	rows := make([]map[string]any, 150)
	for i := range rows {
		rows[i] = map[string]any{"ID": i + 1, "name": fmt.Sprintf("Service %d", i+1)}
	}
	data, _ := json.Marshal(rows)
	result, err := smsNormalizeDirectory(data, "services", "")
	if err != nil || len(result) != 150 {
		t.Fatalf("directory truncated: %d %v", len(result), err)
	}
	for _, body := range []string{`not-json`, `{"unexpected":42}`, `[{"name":"missing id"}]`} {
		if _, err := smsNormalizeDirectory([]byte(body), "services", ""); err == nil {
			t.Fatal("invalid directory accepted", body)
		}
	}
	result, err = smsNormalizeDirectory([]byte(`{"tg":"secret-canary-key","wa":"Whatsapp"}`), "services", "secret-canary-key")
	raw, _ := json.Marshal(result)
	if err != nil || strings.Contains(string(raw), "secret-canary-key") {
		t.Fatal("directory credential reflection", err)
	}
}

func TestRpaDesignerSMSOTPsDCorrectPriceAndOfferContract(t *testing.T) {
	for _, provider := range []string{"smsotps-a", "smsotps-b", "smsotps-d"} {
		t.Run(provider, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["country"] != float64(74) {
					t.Errorf("country must be JSON integer: %#v", body["country"])
				}
				expected, absent := "max_price", "maxPrice"
				if provider == "smsotps-d" {
					expected, absent = "maxPrice", "max_price"
				}
				if body[expected] != 0.15 || body[absent] != nil {
					t.Errorf("price fields=%v", body)
				}
				io.WriteString(w, `{"id":89410,"phone":"+93740123456","price":0.15}`)
			})
			node := smsNode("order", "acquire-number", provider)
			node.Config["country"] = "74"
			node.Config["maxPrice"] = "0.15"
			smsRun(t, smsContext(), client, node)
		})
	}
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/p_d/offers/tg/74" || r.Header.Get("X-API-KEY") != "secret-canary-key" {
			t.Error("D offers path or authentication mismatch")
		}
		io.WriteString(w, `[{"name":"any","localName":"Any Operator","offers":[{"price":"0.1500","count":125}]}]`)
	})
	node := smsNode("offers", "get-offers", "smsotps-d")
	node.Config["service"] = "tg"
	node.Config["country"] = "74"
	run := smsContext()
	output := smsRun(t, run, client, node)
	offers := output["result"].([]any)
	group := offers[0].(map[string]any)
	if group["name"] != "any" || group["localName"] != "Any Operator" || run.Variables["smsResult"] == nil {
		t.Fatal(group)
	}
	if smsScalarString(anyMapFromAny(group["offers"].([]any)[0])["count"]) != "125" {
		t.Fatal("offer stock lost")
	}
}

func TestRpaDesignerSMSPoolLifecycleAndReplacementOrder(t *testing.T) {
	requests := []string{}
	client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer secret-canary-key" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			t.Error("SMSPool request encoding/authentication")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.PostForm.Get("key") != "secret-canary-key" || r.URL.RawQuery != "" {
			t.Error("SMSPool key must not be in URL")
		}
		switch r.URL.Path {
		case "/purchase/sms":
			if r.PostForm.Get("quantity") != "1" || r.PostForm.Get("activation_type") != "SMS" || r.PostForm.Get("create_token") != "0" || r.PostForm.Get("pool") != "7" || r.PostForm.Get("max_price") != "0.24" {
				t.Errorf("purchase=%v", r.PostForm)
			}
			io.WriteString(w, `{"success":1,"number":15551234567,"order_id":"FIRST123","cost":"0.24","pool":7,"message":"PRIVATE BODY"}`)
		case "/sms/check":
			expected := "FIRST123"
			if len(requests) > 2 {
				expected = "SECOND12"
			}
			if r.PostForm.Get("orderid") != expected {
				t.Error("poll used incorrect order ID")
			}
			io.WriteString(w, `{"status":3,"sms":"009988","full_sms":"PRIVATE BODY 009988"}`)
		case "/sms/resend":
			if r.PostForm.Get("orderid") != "FIRST123" {
				t.Error("resend order ID")
			}
			io.WriteString(w, `{"success":1,"order_id":"SECOND12","charge":0}`)
		case "/sms/cancel":
			if r.PostForm.Get("orderid") != "SECOND12" {
				t.Error("cancel used stale order ID")
			}
			io.WriteString(w, `{"success":1}`)
		default:
			t.Error("undocumented endpoint", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	run := smsContext()
	acquire := smsNode("order", "acquire-number", "smspool")
	acquire.Config["pool"] = "7"
	acquire.Config["maxPrice"] = 0.24
	acquire.Config["quantity"] = 99
	acquire.Config["create_token"] = 1
	smsRun(t, run, client, acquire)
	for _, mode := range []string{"receive-code", "resend-code", "receive-code", "cancel"} {
		node := smsNode(mode, mode, "smspool")
		node.Config["sessionKey"] = "order"
		output := smsRun(t, run, client, node)
		if mode == "resend-code" && run.Variables["activationId"] != "SECOND12" {
			t.Fatal("replacement ID not written")
		}
		if mode == "receive-code" && run.Variables["smsCode"] != "009988" {
			t.Fatal("leading zeros lost")
		}
		raw, _ := json.Marshal(output)
		if strings.Contains(string(raw), "PRIVATE BODY") || strings.Contains(string(raw), "secret-canary-key") {
			t.Fatal("SMSPool leaked body or key")
		}
	}
	saved := anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["order"])
	if saved["previousActivationId"] != "FIRST123" || saved["pool"] != "7" || saved["status"] != "cancelled" || len(requests) != 5 {
		t.Fatal(saved, requests)
	}
}

func TestRpaDesignerSMSPoolErrorsAndPollingStates(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, code string
	}{
		{422, `{"success":0,"type":"BALANCE_ERROR","message":"secret-canary-key"}`, "sms_insufficient_balance"},
		{422, `{"success":0,"type":"OUT_OF_STOCK"}`, "sms_no_numbers"},
		{422, `{"success":0,"type":"PRICE_NOT_FOUND"}`, "sms_no_numbers"},
		{200, `{"success":0,"message":"secret-canary-key"}`, "sms_provider_error"},
		{403, `{"success":0,"errors":[{"message":"Invalid API key"}]}`, "sms_invalid_credentials"},
		{500, `{"success":0}`, "sms_order_outcome_unknown"},
	} {
		t.Run(tc.code+fmt.Sprint(tc.status), func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) })
			p, _ := newRpaDesignerSMSProvider("smspool", "secret-canary-key", client)
			_, err := p.acquire(context.Background(), map[string]any{"country": "1", "service": "1"})
			smsRequireCode(t, err, tc.code)
			if strings.Contains(err.Error(), "secret-canary-key") {
				t.Fatal("provider body leaked")
			}
		})
	}
	for status, want := range map[int]string{1: "waiting_code", 6: "cancelled", 3: "code_received"} {
		t.Run(want, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"status":%d,"sms":"12345"}`, status) })
			p, _ := newRpaDesignerSMSProvider("smspool", "secret-canary-key", client)
			got, err := p.poll(context.Background(), "ORDER123")
			if err != nil || got.Status != want || (status != 3 && got.Code != "") {
				t.Fatal(got, err)
			}
		})
	}
}

func TestRpaDesignerSMSPoolDiagnostics(t *testing.T) {
	for mode, path := range map[string]string{"get-balance": "/request/balance", "get-offers": "/request/pricing"} {
		t.Run(mode, func(t *testing.T) {
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != path {
					t.Error("incorrect diagnostic request")
				}
				r.ParseForm()
				if r.PostForm.Get("key") != "secret-canary-key" {
					t.Error("missing key")
				}
				if mode == "get-balance" {
					io.WriteString(w, `{"balance":"5.00"}`)
				} else {
					if r.PostForm.Get("pool") != "7" {
						t.Error("pool filter missing")
					}
					io.WriteString(w, `[{"service":1,"service_name":"Test","country":1,"country_name":"United States","pool":7,"price":"0.24"}]`)
				}
			})
			node := smsNode("query", mode, "smspool")
			node.Config["pool"] = "7"
			output := smsRun(t, smsContext(), client, node)
			if mode == "get-balance" && smsScalarString(anyMapFromAny(output["result"])["balance"]) != "5.00" {
				t.Fatal(output)
			}
		})
	}
}

func TestRpaDesignerSMSExplicitFinishConfirmsRemoteTerminalStateOnly(t *testing.T) {
	for _, tc := range []struct {
		provider, body string
		complete       bool
	}{
		{"smsotps-a", `{"status":"completed","sms_code":"12345"}`, true},
		{"smsotps-b", `{"status":"completed"}`, true},
		{"smsotps-a", `{"status":"active"}`, false},
		{"smsotps-d", `{"status":"STATUS_OK:12345"}`, false},
		{"smsotps-d", `STATUS_OK:12345`, false},
		{"smspool", `{"status":3,"sms":"12345"}`, true},
		{"smspool", `{"status":1}`, false},
	} {
		t.Run(tc.provider+tc.body, func(t *testing.T) {
			calls := 0
			client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tc.provider == "smspool" {
					if r.URL.Path != "/sms/check" {
						t.Error("finish called a mutation")
					}
				} else if r.Method != "GET" || r.URL.Path != "/api/number-status/123" {
					t.Error("finish used invented endpoint")
				}
				io.WriteString(w, tc.body)
			})
			run := smsContext()
			session := smsSeed(run, "selected", "acquire", "123")
			session["provider"] = tc.provider
			session["status"] = "code_input_completed"
			rpaDesignerSMSStoreSession(run, session)
			node := smsNode("finish", "finish", tc.provider)
			node.Config["sessionKey"] = "selected"
			node.Config["finishMode"] = "provider"
			output, err := rpaDesignerRunSMSVerificationWithClient(context.Background(), node, run, client)
			if tc.complete {
				if err != nil || output["providerFinished"] != true || output["providerFinishMethod"] != "status-confirmation" {
					t.Fatal(output, err)
				}
			} else {
				smsRequireCode(t, err, "sms_capability_not_supported")
				saved := anyMapFromAny(anyMapFromAny(run.Variables["__smsSessions"])["selected"])
				if saved["status"] != "code_input_completed" {
					t.Fatal("read-only confirmation changed session")
				}
			}
			if calls != 1 {
				t.Fatal("finish request replayed")
			}
		})
	}
}

func TestRpaDesignerSMSInvalidPurchaseConditionsNeverSendOrder(t *testing.T) {
	for _, config := range []map[string]any{
		{"country": "1", "service": "tg", "maxPrice": "not-a-number"},
		{"country": "1", "service": "tg", "maxPrice": -1},
		{"country": "1", "service": "tg", "maxPrice": "1e9999"},
		{"country": "1", "service": "tg", "operator": "unsupported-carrier"},
	} {
		calls := 0
		client := smsMockClient(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) })
		p, _ := newRpaDesignerSMSProvider("smsotps-d", "secret-canary-key", client)
		if _, err := p.acquire(context.Background(), config); err == nil || calls != 0 {
			t.Fatalf("invalid purchase sent request: calls=%d err=%v", calls, err)
		}
	}
}
