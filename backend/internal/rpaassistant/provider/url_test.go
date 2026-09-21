package provider

import (
	"net/url"
	"strings"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		serviceURL string
		origin     string
		apiRoot    string
		kind       EndpointKind
		port       string
		host       string
	}{
		{
			name:       "normalizes host default port path query and fragment",
			input:      " HTTPS://EXAMPLE.com.:443//custom//openai//v1/models?api_key=discard#discard ",
			serviceURL: "https://example.com/custom/openai/v1/models",
			origin:     "https://example.com",
			apiRoot:    "https://example.com/custom/openai/v1",
			kind:       EndpointModels,
			port:       "443",
			host:       "example.com",
		},
		{
			name:       "preserves nonstandard port and responses endpoint",
			input:      "http://127.0.0.1:11434/v1/responses/",
			serviceURL: "http://127.0.0.1:11434/v1/responses",
			origin:     "http://127.0.0.1:11434",
			apiRoot:    "http://127.0.0.1:11434/v1",
			kind:       EndpointResponses,
			port:       "11434",
			host:       "127.0.0.1",
		},
		{
			name:       "recognizes Anthropic Messages endpoint",
			input:      "https://api.example.com/anthropic/v1/messages/",
			serviceURL: "https://api.example.com/anthropic/v1/messages",
			origin:     "https://api.example.com",
			apiRoot:    "https://api.example.com/anthropic/v1",
			kind:       EndpointAnthropicMessages,
			port:       "443",
			host:       "api.example.com",
		},
		{
			name:       "normalizes IPv4 mapped IPv6",
			input:      "http://[::ffff:127.0.0.1]:80/v1",
			serviceURL: "http://127.0.0.1/v1",
			origin:     "http://127.0.0.1",
			apiRoot:    "http://127.0.0.1/v1",
			kind:       EndpointRoot,
			port:       "80",
			host:       "127.0.0.1",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalized, err := NormalizeURL(test.input)
			if err != nil {
				t.Fatalf("NormalizeURL: %v", err)
			}
			if normalized.ServiceURL != test.serviceURL {
				t.Fatalf("ServiceURL = %q, want %q", normalized.ServiceURL, test.serviceURL)
			}
			if normalized.Origin != test.origin {
				t.Fatalf("Origin = %q, want %q", normalized.Origin, test.origin)
			}
			if normalized.APIRoot != test.apiRoot {
				t.Fatalf("APIRoot = %q, want %q", normalized.APIRoot, test.apiRoot)
			}
			if normalized.ExplicitKind != test.kind {
				t.Fatalf("ExplicitKind = %q, want %q", normalized.ExplicitKind, test.kind)
			}
			if normalized.EffectivePort != test.port || normalized.NormalizedHost != test.host {
				t.Fatalf("origin parts = %s:%s, want %s:%s", normalized.NormalizedHost, normalized.EffectivePort, test.host, test.port)
			}
			if strings.ContainsAny(normalized.ServiceURL+normalized.APIRoot, "?#") {
				t.Fatalf("normalized values persisted query or fragment: %#v", normalized)
			}
		})
	}

	invalid := []string{
		"",
		"provider.example/v1",
		"ftp://provider.example/v1",
		"https://user:secret@provider.example/v1",
		"https://bad_host.example/v1",
		"https://provider.example:0/v1",
		"https://provider.example:65536/v1",
		"https://provider.example/a/../v1",
		"https://provider.example/a%2fb/v1",
	}
	for _, input := range invalid {
		t.Run("reject "+input, func(t *testing.T) {
			_, err := NormalizeURL(input)
			if CodeOf(err) != ErrorInvalidServiceURL {
				t.Fatalf("NormalizeURL(%q) code = %q, want %q; err=%v", input, CodeOf(err), ErrorInvalidServiceURL, err)
			}
		})
	}
}

func TestNormalizeURLExactOriginUsesEffectivePorts(t *testing.T) {
	tests := []struct {
		first  string
		second string
		want   bool
	}{
		{"https://EXAMPLE.com/v1", "https://example.com:443/models", true},
		{"http://example.com", "http://example.com:80/v1", true},
		{"https://example.com", "https://example.com:444", false},
		{"http://example.com", "https://example.com", false},
		{"https://example.com", "https://other.example.com", false},
	}
	for _, test := range tests {
		got, err := ExactOrigin(test.first, test.second)
		if err != nil {
			t.Fatalf("ExactOrigin(%q, %q): %v", test.first, test.second, err)
		}
		if got != test.want {
			t.Fatalf("ExactOrigin(%q, %q) = %v, want %v", test.first, test.second, got, test.want)
		}
	}

	first, _ := url.Parse("https://[::1]/v1")
	second, _ := url.Parse("https://[0:0:0:0:0:0:0:1]:443/models")
	if !SameOrigin(first, second) {
		t.Fatal("equivalent IPv6 origins did not match")
	}
}
