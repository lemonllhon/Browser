package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestDiscoveryCandidateOrder(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "domain",
			input: "https://provider.example",
			want: []string{
				"https://provider.example/models",
				"https://provider.example/v1/models",
				"https://provider.example/openapi.json",
			},
		},
		{
			name:  "v1 root",
			input: "https://provider.example/v1",
			want: []string{
				"https://provider.example/v1/models",
				"https://provider.example/v1/openapi.json",
				"https://provider.example/models",
			},
		},
		{
			name:  "full models endpoint deduplicates inferred endpoint",
			input: "https://provider.example/v1/models?discard=yes#discard",
			want: []string{
				"https://provider.example/v1/models",
				"https://provider.example/v1/openapi.json",
				"https://provider.example/models",
			},
		},
		{
			name:  "nonstandard prefix truncates at six",
			input: "https://provider.example/custom/openai",
			want: []string{
				"https://provider.example/custom/openai/models",
				"https://provider.example/custom/openai/v1/models",
				"https://provider.example/custom/openai/openapi.json",
				"https://provider.example/custom/models",
				"https://provider.example/custom/v1/models",
				"https://provider.example/models",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidates, err := BuildDiscoveryCandidates(test.input)
			if err != nil {
				t.Fatalf("BuildDiscoveryCandidates: %v", err)
			}
			got := make([]string, len(candidates))
			seen := make(map[string]struct{}, len(candidates))
			for index, candidate := range candidates {
				got[index] = candidate.URL
				if _, exists := seen[candidate.URL]; exists {
					t.Fatalf("duplicate candidate %q", candidate.URL)
				}
				seen[candidate.URL] = struct{}{}
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("candidate order =\n%q\nwant\n%q", got, test.want)
			}
			if len(candidates) > MaxDiscoveryAttempts {
				t.Fatalf("candidate count = %d, max %d", len(candidates), MaxDiscoveryAttempts)
			}
		})
	}
}

func TestDiscoverURLClasses(t *testing.T) {
	tests := []struct {
		name              string
		inputSuffix       string
		modelsPath        string
		wantRoot          string
		wantResponsesPath string
		wantChatPath      string
	}{
		{"domain", "", "/models", "", "/responses", "/chat/completions"},
		{"v1", "/v1", "/v1/models", "/v1", "/v1/responses", "/v1/chat/completions"},
		{"full responses", "/v1/responses?discard=yes#discard", "/v1/models", "/v1", "/v1/responses", "/v1/chat/completions"},
		{"full chat completions", "/v1/chat/completions", "/v1/models", "/v1", "/v1/responses", "/v1/chat/completions"},
		{"nonstandard prefix", "/custom/openai", "/custom/openai/models", "/custom/openai", "/custom/openai/responses", "/custom/openai/chat/completions"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.URL.RequestURI())
				if r.URL.Path != test.modelsPath {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"object":"list","data":[{"id":"model-a"}]}`)
			}))
			defer server.Close()

			result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{
				ServiceURL:   server.URL + test.inputSuffix,
				CurrentModel: "model-a",
			})
			if err != nil {
				t.Fatalf("Discover: %v; attempts=%#v", err, result.Attempts)
			}
			if len(requests) == 0 || strings.Split(requests[len(requests)-1], "?")[0] != test.modelsPath {
				t.Fatalf("requests = %q, want successful path %q", requests, test.modelsPath)
			}
			if strings.Contains(strings.Join(requests, " "), "discard") {
				t.Fatalf("query persisted into request sequence: %q", requests)
			}
			if result.APIRoot != server.URL+test.wantRoot {
				t.Fatalf("APIRoot = %q, want %q", result.APIRoot, server.URL+test.wantRoot)
			}
			if result.Endpoints.ResponsesURL != server.URL+test.wantResponsesPath || result.Endpoints.ChatCompletionsURL != server.URL+test.wantChatPath {
				t.Fatalf("endpoints = %#v", result.Endpoints)
			}
			if result.Warning != InsecureTransportWarning {
				t.Fatalf("warning = %q, want insecure warning", result.Warning)
			}
		})
	}
}

func TestDiscoverOpenAPIOverridesAndAuthorization(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	var authByPath = make(map[string]string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		authByPath[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		switch r.URL.Path {
		case "/custom/models", "/custom/v1/models":
			http.NotFound(w, r)
		case "/custom/openapi.json":
			fmt.Fprint(w, `{"paths":{"/special/models":{"get":{}},"/special/responses":{"post":{}},"/special/chat/completions":{"post":{}},"https://cross.example/models":{"get":{}}}}`)
		case "/special/models":
			fmt.Fprint(w, `{"data":[{"id":"special-model"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{
		ServiceURL: server.URL + "/custom",
		APIKey:     []byte("secret-key"),
	})
	if err != nil {
		t.Fatalf("Discover: %v; attempts=%#v", err, result.Attempts)
	}
	wantRequests := []string{"/custom/models", "/custom/v1/models", "/custom/openapi.json", "/special/models"}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Fatalf("requests = %q, want %q", requests, wantRequests)
	}
	if authByPath["/custom/openapi.json"] != "" {
		t.Fatalf("OpenAPI received authorization: %q", authByPath["/custom/openapi.json"])
	}
	if authByPath["/special/models"] != "Bearer secret-key" {
		t.Fatalf("models authorization = %q", authByPath["/special/models"])
	}
	wantEndpoints := EndpointSet{
		ModelsURL:          server.URL + "/special/models",
		ResponsesURL:       server.URL + "/special/responses",
		ChatCompletionsURL: server.URL + "/special/chat/completions",
		MessagesURL:        server.URL + "/special/v1/messages",
	}
	if result.Endpoints != wantEndpoints {
		t.Fatalf("endpoints = %#v, want %#v", result.Endpoints, wantEndpoints)
	}
}

func TestDiscoverMalformedModelsContinuesDeterministically(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/models" {
			fmt.Fprint(w, `{"data":{}}`)
			return
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"model-v1"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if !reflect.DeepEqual(paths, []string{"/models", "/v1/models"}) {
		t.Fatalf("paths = %q", paths)
	}
	if len(result.Models) != 1 || result.Models[0].ID != "model-v1" {
		t.Fatalf("models = %#v", result.Models)
	}
}

func TestDiscoverAuthenticationContinuesCandidateSearch(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/models", "/openapi.json":
			w.WriteHeader(http.StatusUnauthorized)
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"model-v1"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL, APIKey: []byte("key")})
	if err != nil {
		t.Fatalf("Discover: %v; attempts=%#v", err, result.Attempts)
	}
	if !reflect.DeepEqual(paths, []string{"/models", "/v1/models"}) || result.SelectedModel != "" || len(result.Models) != 1 {
		t.Fatalf("paths=%q result=%#v", paths, result)
	}
}

func TestInferenceEndpointDerivation(t *testing.T) {
	endpoints, err := DeriveInferenceEndpoints(EndpointDerivation{
		ServiceURL:          "https://EXAMPLE.com:443/custom/v1/responses?discard=yes#discard",
		APIRoot:             "https://example.com/custom/v1",
		SuccessfulModelsURL: "https://example.com/custom/v1/models?discard=yes",
		OpenAPI: EndpointSet{
			ResponsesURL:       "https://example.com/openapi/responses",
			ChatCompletionsURL: "https://example.com/openapi/chat/completions",
		},
		Overrides: EndpointSet{
			ChatCompletionsURL: "https://example.com/manual/chat/completions?discard=yes#discard",
		},
	})
	if err != nil {
		t.Fatalf("DeriveInferenceEndpoints: %v", err)
	}
	want := EndpointSet{
		ModelsURL:          "https://example.com/custom/v1/models",
		ResponsesURL:       "https://example.com/custom/v1/responses",
		ChatCompletionsURL: "https://example.com/manual/chat/completions",
		MessagesURL:        "https://example.com/custom/v1/messages",
	}
	if endpoints != want {
		t.Fatalf("endpoints = %#v, want %#v", endpoints, want)
	}

	manual, err := DeriveInferenceEndpoints(EndpointDerivation{ServiceURL: "https://example.com/nonstandard"})
	if err != nil {
		t.Fatalf("manual derivation: %v", err)
	}
	if manual.ResponsesURL != "https://example.com/nonstandard/responses" || manual.ChatCompletionsURL != "https://example.com/nonstandard/chat/completions" || manual.MessagesURL != "https://example.com/nonstandard/v1/messages" {
		t.Fatalf("manual endpoints = %#v", manual)
	}

	deepSeekAnthropic, err := DeriveInferenceEndpoints(EndpointDerivation{ServiceURL: "https://api.deepseek.com/anthropic"})
	if err != nil {
		t.Fatalf("DeepSeek Anthropic derivation: %v", err)
	}
	if deepSeekAnthropic.MessagesURL != "https://api.deepseek.com/anthropic/v1/messages" {
		t.Fatalf("DeepSeek Anthropic messages endpoint = %q", deepSeekAnthropic.MessagesURL)
	}

	_, err = DeriveInferenceEndpoints(EndpointDerivation{
		ServiceURL: "https://example.com/v1",
		Overrides:  EndpointSet{ModelsURL: "https://other.example.com/models"},
	})
	if CodeOf(err) != ErrorInvalidServiceURL {
		t.Fatalf("cross-origin override code = %q, want %q", CodeOf(err), ErrorInvalidServiceURL)
	}
}
