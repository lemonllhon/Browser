package provider

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func NormalizeURL(raw string) (NormalizedURL, error) {
	u, err := parseProviderURL(raw)
	if err != nil {
		return NormalizedURL{}, err
	}

	kind, rootPath := endpointRoot(u.Path)
	root := cloneURL(u)
	root.Path = rootPath
	root.RawPath = ""
	explicitURL := ""
	if kind != EndpointRoot {
		explicitURL = u.String()
	}

	origin := cloneURL(u)
	origin.Path = ""
	origin.RawPath = ""
	return NormalizedURL{
		ServiceURL:     u.String(),
		Origin:         origin.String(),
		APIRoot:        root.String(),
		ExplicitKind:   kind,
		ExplicitURL:    explicitURL,
		Insecure:       u.Scheme == "http",
		EffectivePort:  effectivePort(u),
		NormalizedHost: u.Hostname(),
	}, nil
}

func ExactOrigin(first, second string) (bool, error) {
	a, err := parseProviderURL(first)
	if err != nil {
		return false, err
	}
	b, err := parseProviderURL(second)
	if err != nil {
		return false, err
	}
	return SameOrigin(a, b), nil
}

func SameOrigin(first, second *url.URL) bool {
	if first == nil || second == nil {
		return false
	}
	firstHost, err := normalizeHost(first.Hostname())
	if err != nil {
		return false
	}
	secondHost, err := normalizeHost(second.Hostname())
	if err != nil {
		return false
	}
	return strings.EqualFold(first.Scheme, second.Scheme) &&
		firstHost == secondHost && effectivePort(first) == effectivePort(second)
}

func parseProviderURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, newError(ErrorInvalidServiceURL, "Service URL is required.", nil)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, newError(ErrorInvalidServiceURL, "Service URL is invalid.", err)
	}
	return normalizeParsedURL(u)
}

func normalizeParsedURL(input *url.URL) (*url.URL, error) {
	if input == nil || input.Opaque != "" || !input.IsAbs() {
		return nil, newError(ErrorInvalidServiceURL, "Service URL must be absolute.", nil)
	}
	u := cloneURL(input)
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, newError(ErrorInvalidServiceURL, "Service URL must use HTTP or HTTPS.", nil)
	}
	if u.User != nil {
		return nil, newError(ErrorInvalidServiceURL, "Service URL must not contain credentials.", nil)
	}
	host, err := normalizeHost(u.Hostname())
	if err != nil {
		return nil, newError(ErrorInvalidServiceURL, "Service URL host is invalid.", err)
	}
	port := u.Port()
	if port != "" {
		portNumber, parseErr := strconv.Atoi(port)
		if parseErr != nil || portNumber < 1 || portNumber > 65535 {
			return nil, newError(ErrorInvalidServiceURL, "Service URL port is invalid.", parseErr)
		}
	}

	if strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") || strings.Contains(strings.ToLower(u.EscapedPath()), "%5c") {
		return nil, newError(ErrorInvalidServiceURL, "Service URL path is ambiguous.", nil)
	}
	path, err := normalizeURLPath(u.Path)
	if err != nil {
		return nil, err
	}
	u.Path = path
	u.RawPath = ""
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""

	if port == defaultPort(u.Scheme) {
		port = ""
	}
	u.Host = canonicalHostPort(host, port)
	return u, nil
}

func normalizeHost(host string) (string, error) {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || len(host) > 253 || strings.Contains(host, "%") {
		return "", fmt.Errorf("invalid host")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String(), nil
	}
	if looksLikeInvalidIPv4(host) {
		return "", fmt.Errorf("invalid IP address")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("invalid DNS label")
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
				return "", fmt.Errorf("invalid DNS character")
			}
		}
	}
	return host, nil
}

func looksLikeInvalidIPv4(host string) bool {
	if strings.Count(host, ".") != 3 {
		return false
	}
	for _, char := range host {
		if (char < '0' || char > '9') && char != '.' {
			return false
		}
	}
	return net.ParseIP(host) == nil
}

func normalizeURLPath(value string) (string, error) {
	if value == "" || value == "/" {
		return "", nil
	}
	if strings.Contains(value, "\\") {
		return "", newError(ErrorInvalidServiceURL, "Service URL path is invalid.", nil)
	}
	parts := strings.Split(value, "/")
	normalized := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		if part == "." || part == ".." {
			return "", newError(ErrorInvalidServiceURL, "Service URL path must not contain dot segments.", nil)
		}
		normalized = append(normalized, part)
	}
	if len(normalized) == 0 {
		return "", nil
	}
	return "/" + strings.Join(normalized, "/"), nil
}

func endpointRoot(path string) (EndpointKind, string) {
	for _, endpoint := range []struct {
		suffix string
		kind   EndpointKind
	}{
		{suffix: "/chat/completions", kind: EndpointChatCompletions},
		{suffix: "/responses", kind: EndpointResponses},
		{suffix: "/messages", kind: EndpointAnthropicMessages},
		{suffix: "/models", kind: EndpointModels},
	} {
		if path == endpoint.suffix || strings.HasSuffix(path, endpoint.suffix) {
			return endpoint.kind, strings.TrimSuffix(path, endpoint.suffix)
		}
	}
	return EndpointRoot, path
}

func canonicalHostPort(host, port string) string {
	if port != "" {
		return net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func effectivePort(u *url.URL) string {
	if u == nil {
		return ""
	}
	if port := u.Port(); port != "" {
		return port
	}
	return defaultPort(strings.ToLower(u.Scheme))
}

func defaultPort(scheme string) string {
	if scheme == "http" {
		return "80"
	}
	if scheme == "https" {
		return "443"
	}
	return ""
}

func cloneURL(source *url.URL) *url.URL {
	if source == nil {
		return nil
	}
	cloned := *source
	return &cloned
}
