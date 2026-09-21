package provider

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthorizationPolicy(t *testing.T) {
	origin := mustProviderURL(t, "https://example.com:443")
	tests := []struct {
		name        string
		target      string
		kind        ProbeKind
		wantAuth    string
		wantAPIKey  string
		wantVersion string
		wantErr     ErrorCode
	}{
		{"same-origin models", "https://EXAMPLE.com/models", ProbeModels, "Bearer key-value", "key-value", "2023-06-01", ""},
		{"same-origin inference", "https://example.com/v1/responses", ProbeInference, "Bearer key-value", "key-value", "2023-06-01", ""},
		{"OpenAPI never receives credentials", "https://example.com/openapi.json", ProbeOpenAPI, "", "", "", ""},
		{"cross-origin models", "https://other.example.com/models", ProbeModels, "", "", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, test.target, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = applyAuthorization(req, origin, test.kind, []byte("key-value"))
			if CodeOf(err) != test.wantErr {
				t.Fatalf("code = %q, want %q", CodeOf(err), test.wantErr)
			}
			if got := req.Header.Get("Authorization"); got != test.wantAuth {
				t.Fatalf("Authorization = %q, want %q", got, test.wantAuth)
			}
			if got := req.Header.Get("x-api-key"); got != test.wantAPIKey {
				t.Fatalf("x-api-key = %q, want %q", got, test.wantAPIKey)
			}
			if got := req.Header.Get("anthropic-version"); got != test.wantVersion {
				t.Fatalf("anthropic-version = %q, want %q", got, test.wantVersion)
			}
		})
	}

	req, _ := http.NewRequest(http.MethodGet, "https://example.com/models", nil)
	if err := applyAuthorization(req, origin, ProbeModels, []byte("bad\r\nkey")); CodeOf(err) != ErrorAuthenticationRejected {
		t.Fatalf("header injection code = %q, want %q", CodeOf(err), ErrorAuthenticationRejected)
	}

	t.Run("inference authorization follows protocol", func(t *testing.T) {
		openAI, _ := http.NewRequest(http.MethodPost, "https://example.com/v1/chat/completions", nil)
		if err := applyInferenceAuthorization(openAI, ProtocolChatCompletions, []byte("key-value")); err != nil {
			t.Fatal(err)
		}
		if openAI.Header.Get("Authorization") != "Bearer key-value" || openAI.Header.Get("x-api-key") != "" || openAI.Header.Get("anthropic-version") != "" {
			t.Fatalf("OpenAI headers = %#v", openAI.Header)
		}

		anthropic, _ := http.NewRequest(http.MethodPost, "https://example.com/v1/messages", nil)
		if err := applyInferenceAuthorization(anthropic, ProtocolAnthropicMessages, []byte("key-value")); err != nil {
			t.Fatal(err)
		}
		if anthropic.Header.Get("Authorization") != "" || anthropic.Header.Get("x-api-key") != "key-value" || anthropic.Header.Get("anthropic-version") != "2023-06-01" {
			t.Fatalf("Anthropic headers = %#v", anthropic.Header)
		}
	})
}

func TestRedirectPolicy(t *testing.T) {
	t.Run("one exact-origin location is next and counted", func(t *testing.T) {
		var paths []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.URL.Path)
			switch r.URL.Path {
			case "/models":
				w.Header().Set("Location", "/v1/models?discard=yes#discard")
				w.WriteHeader(http.StatusTemporaryRedirect)
			case "/v1/models":
				fmt.Fprint(w, `{"data":[{"id":"model-a"}]}`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL})
		if err != nil {
			t.Fatalf("Discover: %v", err)
		}
		if !reflect.DeepEqual(paths, []string{"/models", "/v1/models"}) {
			t.Fatalf("paths = %q", paths)
		}
		if len(result.Attempts) != 2 || result.Attempts[0].RedirectedTo != server.URL+"/v1/models" {
			t.Fatalf("attempts = %#v", result.Attempts)
		}
	})

	t.Run("cross-origin location is rejected without request", func(t *testing.T) {
		var crossHits atomic.Int32
		cross := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			crossHits.Add(1)
			fmt.Fprint(w, `{"data":[]}`)
		}))
		defer cross.Close()
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", cross.URL+"/models")
			w.WriteHeader(http.StatusFound)
		}))
		defer origin.Close()

		_, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: origin.URL})
		if CodeOf(err) != ErrorCrossOriginRedirect {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorCrossOriginRedirect, err)
		}
		if crossHits.Load() != 0 {
			t.Fatalf("cross-origin server received %d requests", crossHits.Load())
		}
	})

	t.Run("second location is rejected", func(t *testing.T) {
		var paths []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.URL.Path)
			if r.URL.Path == "/models" {
				w.Header().Set("Location", "/one/models")
			} else {
				w.Header().Set("Location", "/two/models")
			}
			w.WriteHeader(http.StatusFound)
		}))
		defer server.Close()

		result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL})
		if CodeOf(err) != ErrorRedirectLimit {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorRedirectLimit, err)
		}
		if !reflect.DeepEqual(paths, []string{"/models", "/one/models"}) || len(result.Attempts) != 2 {
			t.Fatalf("paths=%q attempts=%#v", paths, result.Attempts)
		}
	})
}

func TestDiscoveryLimits(t *testing.T) {
	defaults := NewHTTPClient(HTTPConfig{})
	if defaults.connectTimeout != 3*time.Second || defaults.requestTimeout != 5*time.Second || defaults.operationTimeout != 15*time.Second {
		t.Fatalf("default timeouts = %s/%s/%s", defaults.connectTimeout, defaults.requestTimeout, defaults.operationTimeout)
	}
	if bodyLimit(ProbeModels) != 1<<20 || bodyLimit(ProbeOpenAPI) != 2<<20 {
		t.Fatalf("body limits = %d/%d", bodyLimit(ProbeModels), bodyLimit(ProbeOpenAPI))
	}

	t.Run("six attempts maximum", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			http.NotFound(w, nil)
		}))
		defer server.Close()
		result, err := NewDiscoverer(HTTPConfig{}).Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL + "/a/b/c"})
		if CodeOf(err) != ErrorDiscoveryExhausted {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorDiscoveryExhausted, err)
		}
		if len(result.Attempts) != MaxDiscoveryAttempts || requests.Load() != MaxDiscoveryAttempts {
			t.Fatalf("attempts=%d requests=%d", len(result.Attempts), requests.Load())
		}
	})

	t.Run("models body limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, DefaultModelsBodyLimit+1))
		}))
		defer server.Close()
		client := NewHTTPClient(HTTPConfig{})
		target := mustProviderURL(t, server.URL+"/models")
		origin := mustProviderURL(t, server.URL)
		_, err := client.fetch(context.Background(), target, origin, ProbeModels, nil)
		if CodeOf(err) != ErrorResponseTooLarge {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorResponseTooLarge, err)
		}
	})

	t.Run("OpenAPI body limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, DefaultOpenAPIBodyLimit+1))
		}))
		defer server.Close()
		client := NewHTTPClient(HTTPConfig{})
		_, err := client.fetch(context.Background(), mustProviderURL(t, server.URL+"/openapi.json"), mustProviderURL(t, server.URL), ProbeOpenAPI, nil)
		if CodeOf(err) != ErrorResponseTooLarge {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorResponseTooLarge, err)
		}
	})

	t.Run("connect timeout", func(t *testing.T) {
		resolver := &scriptedResolver{answers: [][]netip.Addr{{netip.MustParseAddr("10.0.0.8")}, {netip.MustParseAddr("10.0.0.8")}}}
		client := NewHTTPClient(HTTPConfig{
			Resolver: resolver, ConnectTimeout: 30 * time.Millisecond, RequestTimeout: time.Second,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		})
		_, err := client.fetch(context.Background(), mustProviderURL(t, "http://private.test/models"), mustProviderURL(t, "http://private.test"), ProbeModels, nil)
		if CodeOf(err) != ErrorProviderTimeout {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorProviderTimeout, err)
		}
	})

	t.Run("request timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		defer server.Close()
		client := NewHTTPClient(HTTPConfig{RequestTimeout: 30 * time.Millisecond})
		_, err := client.fetch(context.Background(), mustProviderURL(t, server.URL+"/models"), mustProviderURL(t, server.URL), ProbeModels, nil)
		if CodeOf(err) != ErrorProviderTimeout {
			t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), ErrorProviderTimeout, err)
		}
	})

	t.Run("operation timeout and cancellation", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		defer server.Close()
		discoverer := NewDiscoverer(HTTPConfig{RequestTimeout: time.Second, OperationTimeout: 30 * time.Millisecond})
		_, err := discoverer.Discover(context.Background(), DiscoveryRequest{ServiceURL: server.URL})
		if CodeOf(err) != ErrorProviderTimeout {
			t.Fatalf("operation code = %q, want %q; err=%v", CodeOf(err), ErrorProviderTimeout, err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		activeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}))
		defer activeServer.Close()
		result := make(chan error, 1)
		go func() {
			_, activeErr := NewDiscoverer(HTTPConfig{}).Discover(ctx, DiscoveryRequest{ServiceURL: activeServer.URL})
			result <- activeErr
		}()
		<-started
		cancel()
		err = <-result
		if CodeOf(err) != ErrorCancelled {
			t.Fatalf("cancel code = %q, want %q; err=%v", CodeOf(err), ErrorCancelled, err)
		}
	})
}

func TestPrivateHTTPAndDNSRebinding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	serverAddress := server.Listener.Addr().String()
	_, port, err := net.SplitHostPort(serverAddress)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("HTTP bypasses environment proxy and resolves at probe and dial", func(t *testing.T) {
		resolver := &scriptedResolver{answers: [][]netip.Addr{
			{netip.MustParseAddr("10.0.0.8")},
			{netip.MustParseAddr("10.0.0.8")},
		}}
		var dialCount atomic.Int32
		client := NewHTTPClient(HTTPConfig{
			Resolver: resolver,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				dialCount.Add(1)
				return (&net.Dialer{}).DialContext(ctx, network, serverAddress)
			},
		})
		if client.transportFor("http").Proxy != nil {
			t.Fatal("HTTP transport inherited an environment proxy")
		}
		if client.transportFor("https").Proxy == nil {
			t.Fatal("HTTPS transport did not use ProxyFromEnvironment")
		}
		target := mustProviderURL(t, "http://private.test:"+port+"/models")
		response, err := client.fetch(context.Background(), target, mustProviderURL(t, "http://private.test:"+port), ProbeModels, nil)
		if err != nil {
			t.Fatalf("fetch: %v", err)
		}
		if response.statusCode != http.StatusOK || resolver.callCount() != 2 || dialCount.Load() != 1 {
			t.Fatalf("status=%d resolverCalls=%d dialCalls=%d", response.statusCode, resolver.callCount(), dialCount.Load())
		}
	})

	t.Run("mixed resolution is rejected before dial", func(t *testing.T) {
		resolver := &scriptedResolver{answers: [][]netip.Addr{{
			netip.MustParseAddr("10.0.0.8"),
			netip.MustParseAddr("203.0.113.10"),
		}}}
		var dialCount atomic.Int32
		client := NewHTTPClient(HTTPConfig{
			Resolver: resolver,
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				dialCount.Add(1)
				return nil, fmt.Errorf("must not dial")
			},
		})
		_, err := client.fetch(context.Background(), mustProviderURL(t, "http://mixed.test:"+port+"/models"), mustProviderURL(t, "http://mixed.test:"+port), ProbeModels, nil)
		if CodeOf(err) != ErrorUnsafeHTTPEndpoint || dialCount.Load() != 0 {
			t.Fatalf("code=%q dialCalls=%d err=%v", CodeOf(err), dialCount.Load(), err)
		}
	})

	t.Run("public rebinding between probe and dial is rejected", func(t *testing.T) {
		resolver := &scriptedResolver{answers: [][]netip.Addr{
			{netip.MustParseAddr("10.0.0.8")},
			{netip.MustParseAddr("203.0.113.10")},
		}}
		var dialCount atomic.Int32
		client := NewHTTPClient(HTTPConfig{
			Resolver: resolver,
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				dialCount.Add(1)
				return nil, fmt.Errorf("must not dial")
			},
		})
		_, err := client.fetch(context.Background(), mustProviderURL(t, "http://rebind.test:"+port+"/models"), mustProviderURL(t, "http://rebind.test:"+port), ProbeModels, nil)
		if CodeOf(err) != ErrorUnsafeHTTPEndpoint || resolver.callCount() != 2 || dialCount.Load() != 0 {
			t.Fatalf("code=%q resolverCalls=%d dialCalls=%d err=%v", CodeOf(err), resolver.callCount(), dialCount.Load(), err)
		}
	})

	t.Run("private rebinding between probe and dial is rejected", func(t *testing.T) {
		resolver := &scriptedResolver{answers: [][]netip.Addr{
			{netip.MustParseAddr("10.0.0.8")},
			{netip.MustParseAddr("10.0.0.9")},
		}}
		var dialCount atomic.Int32
		client := NewHTTPClient(HTTPConfig{
			Resolver: resolver,
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				dialCount.Add(1)
				return nil, fmt.Errorf("must not dial")
			},
		})
		_, err := client.fetch(context.Background(), mustProviderURL(t, "http://private-rebind.test:"+port+"/models"), mustProviderURL(t, "http://private-rebind.test:"+port), ProbeModels, nil)
		if CodeOf(err) != ErrorUnsafeHTTPEndpoint || resolver.callCount() != 2 || dialCount.Load() != 0 {
			t.Fatalf("code=%q resolverCalls=%d dialCalls=%d err=%v", CodeOf(err), resolver.callCount(), dialCount.Load(), err)
		}
	})
}

type scriptedResolver struct {
	mu      sync.Mutex
	answers [][]netip.Addr
	calls   int
}

func (r *scriptedResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	index := r.calls
	r.calls++
	if len(r.answers) == 0 {
		return nil, fmt.Errorf("no scripted DNS answer")
	}
	if index >= len(r.answers) {
		index = len(r.answers) - 1
	}
	return append([]netip.Addr(nil), r.answers[index]...), nil
}

func (r *scriptedResolver) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func mustProviderURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := parseProviderURL(raw)
	if err != nil {
		t.Fatalf("parseProviderURL(%q): %v", raw, err)
	}
	return u
}
