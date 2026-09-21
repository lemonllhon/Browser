package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

type Discoverer struct {
	http *HTTPClient
}

func NewDiscoverer(config HTTPConfig) *Discoverer {
	return &Discoverer{http: NewHTTPClient(config)}
}

func Discover(ctx context.Context, request DiscoveryRequest) (DiscoveryResult, error) {
	return NewDiscoverer(HTTPConfig{}).Discover(ctx, request)
}

func BuildDiscoveryCandidates(rawServiceURL string) ([]DiscoveryCandidate, error) {
	normalized, err := NormalizeURL(rawServiceURL)
	if err != nil {
		return nil, err
	}
	root, err := parseProviderURL(normalized.APIRoot)
	if err != nil {
		return nil, err
	}

	candidates := make([]DiscoveryCandidate, 0, MaxDiscoveryAttempts)
	seen := make(map[string]struct{}, MaxDiscoveryAttempts)
	appendCandidate := func(kind ProbeKind, target, apiRoot *url.URL) {
		if len(candidates) >= MaxDiscoveryAttempts {
			return
		}
		key := target.String()
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, DiscoveryCandidate{URL: key, APIRoot: apiRoot.String(), Kind: kind})
	}
	if normalized.ExplicitKind == EndpointModels {
		explicit, parseErr := parseProviderURL(normalized.ExplicitURL)
		if parseErr != nil {
			return nil, parseErr
		}
		appendCandidate(ProbeModels, explicit, root)
	}

	current := root
	for depth := 0; depth < 3 && len(candidates) < MaxDiscoveryAttempts; depth++ {
		appendCandidate(ProbeModels, appendURLPath(current, "models"), current)
		if !endsInV1(current.Path) {
			appendCandidate(ProbeModels, appendURLPath(current, "v1/models"), appendURLPath(current, "v1"))
		}
		if depth == 0 {
			appendCandidate(ProbeOpenAPI, appendURLPath(current, "openapi.json"), current)
		}
		parent := parentURL(current)
		if parent.String() == current.String() {
			break
		}
		current = parent
	}
	return candidates, nil
}

func (d *Discoverer) Discover(ctx context.Context, request DiscoveryRequest) (DiscoveryResult, error) {
	normalized, err := NormalizeURL(request.ServiceURL)
	if err != nil {
		return DiscoveryResult{}, err
	}
	candidates, err := BuildDiscoveryCandidates(normalized.ServiceURL)
	if err != nil {
		return DiscoveryResult{}, err
	}
	origin, err := parseProviderURL(normalized.Origin)
	if err != nil {
		return DiscoveryResult{}, err
	}
	result := DiscoveryResult{ServiceURL: normalized.ServiceURL, APIRoot: normalized.APIRoot}
	if normalized.Insecure {
		result.Warning = InsecureTransportWarning
	}

	operationCtx, cancel := context.WithTimeout(ctx, d.http.operationTimeout)
	defer cancel()
	queue := append([]DiscoveryCandidate(nil), candidates...)
	attempted := make(map[string]struct{}, MaxDiscoveryAttempts)
	var openAPI EndpointSet
	redirectUsed := false
	authStatus := 0

	for len(queue) > 0 && len(result.Attempts) < MaxDiscoveryAttempts {
		candidate := queue[0]
		queue = queue[1:]
		if _, exists := attempted[candidate.URL]; exists {
			continue
		}
		attempted[candidate.URL] = struct{}{}

		target, parseErr := parseProviderURL(candidate.URL)
		if parseErr != nil {
			return result, parseErr
		}
		response, fetchErr := d.http.fetch(operationCtx, target, origin, candidate.Kind, request.APIKey)
		attempt := DiscoveryAttempt{URL: candidate.URL, Kind: candidate.Kind}
		if fetchErr != nil {
			attempt.ErrorCode = CodeOf(fetchErr)
			result.Attempts = append(result.Attempts, attempt)
			if fatalDiscoveryError(fetchErr) || operationCtx.Err() != nil {
				return result, operationError(ctx, operationCtx, fetchErr)
			}
			continue
		}
		attempt.StatusCode = response.statusCode

		if isRedirect(response.statusCode) {
			location := response.header.Get("Location")
			if location == "" {
				attempt.ErrorCode = ErrorMalformedResponse
				result.Attempts = append(result.Attempts, attempt)
				continue
			}
			if redirectUsed {
				attempt.ErrorCode = ErrorRedirectLimit
				result.Attempts = append(result.Attempts, attempt)
				return result, newError(ErrorRedirectLimit, "Provider redirect limit was exceeded.", nil)
			}
			redirectURL, redirectErr := resolveRedirect(target, location)
			if redirectErr != nil {
				attempt.ErrorCode = CodeOf(redirectErr)
				result.Attempts = append(result.Attempts, attempt)
				return result, redirectErr
			}
			if !SameOrigin(origin, redirectURL) {
				attempt.ErrorCode = ErrorCrossOriginRedirect
				result.Attempts = append(result.Attempts, attempt)
				return result, newError(ErrorCrossOriginRedirect, "Provider redirect changed origin.", nil)
			}
			redirectUsed = true
			attempt.RedirectedTo = redirectURL.String()
			result.Attempts = append(result.Attempts, attempt)
			redirectCandidate := candidate
			redirectCandidate.URL = redirectURL.String()
			if candidate.Kind == ProbeModels {
				if kind, rootPath := endpointRoot(redirectURL.Path); kind == EndpointModels {
					apiRoot := cloneURL(redirectURL)
					apiRoot.Path = rootPath
					redirectCandidate.APIRoot = apiRoot.String()
				}
			}
			if _, done := attempted[redirectCandidate.URL]; !done {
				queue = promoteCandidate(queue, redirectCandidate)
			}
			continue
		}

		if response.statusCode == http.StatusUnauthorized || response.statusCode == http.StatusForbidden {
			if candidate.Kind == ProbeModels {
				attempt.ErrorCode = ErrorAuthenticationRejected
				authStatus = response.statusCode
			} else {
				attempt.ErrorCode = ErrorDiscoveryExhausted
			}
			result.Attempts = append(result.Attempts, attempt)
			continue
		}
		if response.statusCode < http.StatusOK || response.statusCode >= http.StatusMultipleChoices {
			if response.statusCode >= http.StatusInternalServerError {
				attempt.ErrorCode = ErrorServerFailure
			} else {
				attempt.ErrorCode = ErrorDiscoveryExhausted
			}
			result.Attempts = append(result.Attempts, attempt)
			continue
		}

		if candidate.Kind == ProbeOpenAPI {
			declared, parseErr := parseOpenAPIEndpoints(response.body, origin, target)
			if parseErr != nil {
				attempt.ErrorCode = CodeOf(parseErr)
				result.Attempts = append(result.Attempts, attempt)
				continue
			}
			openAPI = mergeEndpointSets(openAPI, declared)
			result.Attempts = append(result.Attempts, attempt)
			if declared.ModelsURL != "" {
				modelCandidate, candidateErr := candidateForModelsURL(declared.ModelsURL)
				if candidateErr != nil {
					continue
				}
				if _, done := attempted[modelCandidate.URL]; !done {
					queue = promoteCandidate(queue, modelCandidate)
				}
			}
			continue
		}

		models, parseErr := ParseModelList(response.body, request.CurrentModel, request.ManualModel)
		if parseErr != nil {
			attempt.ErrorCode = CodeOf(parseErr)
			result.Attempts = append(result.Attempts, attempt)
			continue
		}
		result.Attempts = append(result.Attempts, attempt)
		endpoints, deriveErr := DeriveInferenceEndpoints(EndpointDerivation{
			ServiceURL:          normalized.ServiceURL,
			APIRoot:             candidate.APIRoot,
			SuccessfulModelsURL: candidate.URL,
			OpenAPI:             openAPI,
			Overrides:           request.EndpointOverrides,
		})
		if deriveErr != nil {
			return result, deriveErr
		}
		result.APIRoot = candidate.APIRoot
		result.Endpoints = endpoints
		result.Models = models.Models
		result.SelectedModel = models.SelectedModel
		return result, nil
	}
	if authStatus != 0 {
		return result, statusError(ErrorAuthenticationRejected, "Provider authentication was rejected.", authStatus)
	}

	endpoints, deriveErr := DeriveInferenceEndpoints(EndpointDerivation{
		ServiceURL: normalized.ServiceURL,
		APIRoot:    normalized.APIRoot,
		OpenAPI:    openAPI,
		Overrides:  request.EndpointOverrides,
	})
	if deriveErr != nil {
		return result, deriveErr
	}
	result.Endpoints = endpoints
	selection, _ := ParseModelList([]byte(`{"data":[]}`), request.CurrentModel, request.ManualModel)
	result.Models = selection.Models
	result.SelectedModel = selection.SelectedModel
	if result.SelectedModel != "" {
		result.Partial = true
		return result, nil
	}
	return result, newError(ErrorDiscoveryExhausted, "Provider endpoint discovery was exhausted.", nil)
}

func DeriveInferenceEndpoints(input EndpointDerivation) (EndpointSet, error) {
	normalized, err := NormalizeURL(input.ServiceURL)
	if err != nil {
		return EndpointSet{}, err
	}
	origin, err := parseProviderURL(normalized.Origin)
	if err != nil {
		return EndpointSet{}, err
	}
	rootRaw := input.APIRoot
	if rootRaw == "" {
		rootRaw = normalized.APIRoot
	}
	rootNormalized, err := NormalizeURL(rootRaw)
	if err != nil {
		return EndpointSet{}, err
	}
	root, err := parseProviderURL(rootNormalized.APIRoot)
	if err != nil {
		return EndpointSet{}, err
	}
	if !SameOrigin(origin, root) {
		return EndpointSet{}, newError(ErrorInvalidServiceURL, "Provider API root changed origin.", nil)
	}

	endpoints := EndpointSet{
		ModelsURL:          appendURLPath(root, "models").String(),
		ResponsesURL:       appendURLPath(root, "responses").String(),
		ChatCompletionsURL: appendURLPath(root, "chat/completions").String(),
		MessagesURL:        appendAnthropicMessagesPath(root).String(),
	}
	endpoints = mergeEndpointSets(endpoints, input.OpenAPI)
	switch normalized.ExplicitKind {
	case EndpointModels:
		endpoints.ModelsURL = normalized.ExplicitURL
	case EndpointResponses:
		endpoints.ResponsesURL = normalized.ExplicitURL
	case EndpointChatCompletions:
		endpoints.ChatCompletionsURL = normalized.ExplicitURL
	case EndpointAnthropicMessages:
		endpoints.MessagesURL = normalized.ExplicitURL
	}
	if input.SuccessfulModelsURL != "" {
		endpoints.ModelsURL = input.SuccessfulModelsURL
	}
	endpoints = mergeEndpointSets(endpoints, input.Overrides)
	return normalizeEndpointSet(endpoints, origin)
}

func parseOpenAPIEndpoints(body []byte, origin, documentURL *url.URL) (EndpointSet, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	var document struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := decoder.Decode(&document); err != nil {
		return EndpointSet{}, newError(ErrorMalformedResponse, "Provider OpenAPI document is malformed.", err)
	}
	if err := requireJSONEOF(decoder); err != nil {
		return EndpointSet{}, newError(ErrorMalformedResponse, "Provider OpenAPI document contains trailing data.", err)
	}
	if document.Paths == nil {
		return EndpointSet{}, newError(ErrorMalformedResponse, "Provider OpenAPI document has no paths.", nil)
	}

	bases := make([]*url.URL, 0, len(document.Servers)+1)
	for _, server := range document.Servers {
		serverURL, err := url.Parse(strings.TrimSpace(server.URL))
		if err != nil || strings.Contains(server.URL, "{") {
			continue
		}
		resolved := documentURL.ResolveReference(serverURL)
		normalized, err := normalizeParsedURL(resolved)
		if err == nil && SameOrigin(origin, normalized) {
			bases = append(bases, normalized)
		}
	}
	if len(document.Servers) == 0 {
		bases = append(bases, documentURL.ResolveReference(&url.URL{Path: "/"}))
	}
	pathNames := make([]string, 0, len(document.Paths))
	for pathName := range document.Paths {
		pathNames = append(pathNames, pathName)
	}
	sort.Strings(pathNames)

	var endpoints EndpointSet
	for _, base := range bases {
		for _, pathName := range pathNames {
			pathItem := bytes.TrimSpace(document.Paths[pathName])
			if len(pathItem) == 0 || pathItem[0] != '{' {
				continue
			}
			resolved, err := resolveOpenAPIPath(base, pathName)
			if err != nil || !SameOrigin(origin, resolved) {
				continue
			}
			switch kind, _ := endpointRoot(resolved.Path); kind {
			case EndpointModels:
				if endpoints.ModelsURL == "" {
					endpoints.ModelsURL = resolved.String()
				}
			case EndpointResponses:
				if endpoints.ResponsesURL == "" {
					endpoints.ResponsesURL = resolved.String()
				}
			case EndpointChatCompletions:
				if endpoints.ChatCompletionsURL == "" {
					endpoints.ChatCompletionsURL = resolved.String()
				}
			case EndpointAnthropicMessages:
				if endpoints.MessagesURL == "" {
					endpoints.MessagesURL = resolved.String()
				}
			}
		}
	}
	return endpoints, nil
}

func resolveOpenAPIPath(base *url.URL, pathName string) (*url.URL, error) {
	pathURL, err := url.Parse(strings.TrimSpace(pathName))
	if err != nil {
		return nil, err
	}
	if pathURL.IsAbs() {
		return normalizeParsedURL(pathURL)
	}
	if !strings.HasPrefix(pathURL.Path, "/") {
		return nil, newError(ErrorMalformedResponse, "OpenAPI path is invalid.", nil)
	}
	resolved := cloneURL(base)
	resolved.Path = strings.TrimSuffix(base.Path, "/") + pathURL.Path
	resolved.RawPath = ""
	resolved.RawQuery = ""
	resolved.Fragment = ""
	return normalizeParsedURL(resolved)
}

func normalizeEndpointSet(endpoints EndpointSet, origin *url.URL) (EndpointSet, error) {
	values := []*string{&endpoints.ModelsURL, &endpoints.ResponsesURL, &endpoints.ChatCompletionsURL, &endpoints.MessagesURL}
	for _, value := range values {
		if *value == "" {
			continue
		}
		normalized, err := parseProviderURL(*value)
		if err != nil {
			return EndpointSet{}, err
		}
		if !SameOrigin(origin, normalized) {
			return EndpointSet{}, newError(ErrorInvalidServiceURL, "Provider endpoint changed origin.", nil)
		}
		*value = normalized.String()
	}
	return endpoints, nil
}

func mergeEndpointSets(base, override EndpointSet) EndpointSet {
	if override.ModelsURL != "" {
		base.ModelsURL = override.ModelsURL
	}
	if override.ResponsesURL != "" {
		base.ResponsesURL = override.ResponsesURL
	}
	if override.ChatCompletionsURL != "" {
		base.ChatCompletionsURL = override.ChatCompletionsURL
	}
	if override.MessagesURL != "" {
		base.MessagesURL = override.MessagesURL
	}
	return base
}

func candidateForModelsURL(raw string) (DiscoveryCandidate, error) {
	modelsURL, err := parseProviderURL(raw)
	if err != nil {
		return DiscoveryCandidate{}, err
	}
	kind, rootPath := endpointRoot(modelsURL.Path)
	if kind != EndpointModels {
		return DiscoveryCandidate{}, newError(ErrorMalformedResponse, "OpenAPI models path is invalid.", nil)
	}
	root := cloneURL(modelsURL)
	root.Path = rootPath
	return DiscoveryCandidate{URL: modelsURL.String(), APIRoot: root.String(), Kind: ProbeModels}, nil
}

func resolveRedirect(current *url.URL, location string) (*url.URL, error) {
	reference, err := url.Parse(strings.TrimSpace(location))
	if err != nil {
		return nil, newError(ErrorInvalidServiceURL, "Provider redirect URL is invalid.", err)
	}
	redirect, err := normalizeParsedURL(current.ResolveReference(reference))
	if err != nil {
		return nil, err
	}
	return redirect, nil
}

func appendURLPath(root *url.URL, suffix string) *url.URL {
	result := cloneURL(root)
	base := strings.TrimSuffix(result.Path, "/")
	result.Path = base + "/" + strings.TrimPrefix(suffix, "/")
	result.RawPath = ""
	return result
}

func appendAnthropicMessagesPath(root *url.URL) *url.URL {
	if endsInV1(root.Path) {
		return appendURLPath(root, "messages")
	}
	return appendURLPath(root, "v1/messages")
}

func parentURL(root *url.URL) *url.URL {
	result := cloneURL(root)
	path := strings.TrimSuffix(result.Path, "/")
	if path == "" {
		return result
	}
	separator := strings.LastIndex(path, "/")
	if separator <= 0 {
		result.Path = ""
	} else {
		result.Path = path[:separator]
	}
	result.RawPath = ""
	return result
}

func promoteCandidate(queue []DiscoveryCandidate, candidate DiscoveryCandidate) []DiscoveryCandidate {
	filtered := queue[:0]
	for _, queued := range queue {
		if queued.URL != candidate.URL {
			filtered = append(filtered, queued)
		}
	}
	return append([]DiscoveryCandidate{candidate}, filtered...)
}

func endsInV1(path string) bool {
	path = strings.TrimSuffix(path, "/")
	return path == "/v1" || strings.HasSuffix(path, "/v1")
}

func isRedirect(status int) bool {
	return status >= http.StatusMultipleChoices && status < http.StatusBadRequest
}

func fatalDiscoveryError(err error) bool {
	switch CodeOf(err) {
	case ErrorCancelled, ErrorUnsafeHTTPEndpoint:
		return true
	default:
		return false
	}
}

func operationError(parent, operation context.Context, fallback error) error {
	if errors.Is(parent.Err(), context.Canceled) {
		return newError(ErrorCancelled, "Provider operation was cancelled.", context.Canceled)
	}
	if errors.Is(parent.Err(), context.DeadlineExceeded) || errors.Is(operation.Err(), context.DeadlineExceeded) {
		return newError(ErrorProviderTimeout, "Provider discovery timed out.", context.DeadlineExceeded)
	}
	return fallback
}
