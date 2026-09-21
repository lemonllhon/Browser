package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const maxProviderErrorBodyBytes = int64(64 << 10)

type HTTPClient struct {
	resolver         Resolver
	dialContext      DialContextFunc
	tlsConfig        *tls.Config
	connectTimeout   time.Duration
	requestTimeout   time.Duration
	operationTimeout time.Duration
}

type fetchResult struct {
	statusCode int
	header     http.Header
	body       []byte
}

func NewHTTPClient(config HTTPConfig) *HTTPClient {
	connectTimeout := config.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = DefaultConnectTimeout
	}
	requestTimeout := config.RequestTimeout
	if requestTimeout <= 0 {
		requestTimeout = DefaultRequestTimeout
	}
	operationTimeout := config.OperationTimeout
	if operationTimeout <= 0 {
		operationTimeout = DefaultOperationTimeout
	}
	resolver := config.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}

	client := &HTTPClient{
		resolver:         resolver,
		dialContext:      config.DialContext,
		connectTimeout:   connectTimeout,
		requestTimeout:   requestTimeout,
		operationTimeout: operationTimeout,
	}
	if config.TLSConfig != nil {
		client.tlsConfig = config.TLSConfig.Clone()
	}
	return client
}

func (c *HTTPClient) fetch(ctx context.Context, target, serviceOrigin *url.URL, kind ProbeKind, apiKey []byte) (fetchResult, error) {
	requestCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	var approvedAddresses []netip.Addr
	if target.Scheme == "http" {
		var err error
		approvedAddresses, err = c.resolvePrivate(requestCtx, target.Hostname())
		if err != nil {
			return fetchResult{}, err
		}
	}

	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return fetchResult{}, newError(ErrorInvalidServiceURL, "Provider request URL is invalid.", err)
	}
	if err := applyAuthorization(req, serviceOrigin, kind, apiKey); err != nil {
		return fetchResult{}, err
	}

	transport := c.transportForApproved(target.Scheme, approvedAddresses)
	client := &http.Client{
		Transport: transport,
		Timeout:   c.requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return fetchResult{}, classifyRequestError(ctx, requestCtx, err)
	}
	defer resp.Body.Close()

	limit := bodyLimit(kind)
	if resp.ContentLength > limit {
		return fetchResult{}, newError(ErrorResponseTooLarge, "Provider response exceeds the allowed size.", nil)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fetchResult{}, classifyRequestError(ctx, requestCtx, err)
	}
	if int64(len(body)) > limit {
		return fetchResult{}, newError(ErrorResponseTooLarge, "Provider response exceeds the allowed size.", nil)
	}
	return fetchResult{statusCode: resp.StatusCode, header: resp.Header.Clone(), body: body}, nil
}

func (c *HTTPClient) postSSE(ctx context.Context, endpoint string, protocol Protocol, apiKey, payload []byte, policy TimeoutPolicy, handle func(sseEvent) error) error {
	target, err := parseProviderURL(endpoint)
	if err != nil {
		return err
	}
	idleTimeout, totalTimeout := effectiveTimeoutPolicy(policy)
	operationCtx, cancel := context.WithTimeout(ctx, totalTimeout)
	defer cancel()

	var approvedAddresses []netip.Addr
	if target.Scheme == "http" {
		approvedAddresses, err = c.resolvePrivate(operationCtx, target.Hostname())
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(operationCtx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return newError(ErrorInvalidRequest, "Provider request could not be created.", err)
	}
	// Keep POST non-replayable so net/http cannot retry it on a reused connection.
	req.GetBody = nil
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	if err := applyInferenceAuthorization(req, protocol, apiKey); err != nil {
		return err
	}

	transport := c.transportForApproved(target.Scheme, approvedAddresses)
	transport.ResponseHeaderTimeout = idleTimeout
	client := &http.Client{
		Transport: transport,
		Timeout:   totalTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if err != nil {
		return classifyRequestError(ctx, operationCtx, err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		body, readErr := io.ReadAll(io.LimitReader(response.Body, maxProviderErrorBodyBytes+1))
		if readErr != nil {
			return classifyRequestError(ctx, operationCtx, readErr)
		}
		if int64(len(body)) > maxProviderErrorBodyBytes {
			return newError(ErrorResponseTooLarge, "Provider error response exceeds the allowed size.", nil)
		}
		return classifyProviderStatus(response.StatusCode, body)
	}

	err = parseSSE(operationCtx, response.Body, sseLimits{idle: idleTimeout, maxBytes: MaxStreamPayloadBytes}, handle)
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		err = classifyRequestError(ctx, operationCtx, err)
	}
	var providerErr *Error
	if errors.As(err, &providerErr) {
		providerErr.streamBytes = true
		return providerErr
	}
	providerErr = newError(ErrorMalformedResponse, "Provider SSE stream could not be read.", err)
	providerErr.streamBytes = true
	return providerErr
}

func imageDataURL(image ImageAttachment, encoded string) string {
	return "data:" + image.MIME + ";base64," + encoded
}

func lastUserMessageIndex(messages []Message) int {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == RoleUser {
			return index
		}
	}
	return -1
}

func zeroProviderBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func effectiveTimeoutPolicy(policy TimeoutPolicy) (time.Duration, time.Duration) {
	idle := policy.Idle
	if idle <= 0 || idle > MaxStreamIdleTimeout {
		idle = DefaultStreamIdleTimeout
	}
	total := policy.Total
	if total <= 0 || total > MaxStreamTotalTimeout {
		total = DefaultStreamTotalTimeout
	}
	if idle > total {
		idle = total
	}
	return idle, total
}

func applyInferenceAuthorization(req *http.Request, protocol Protocol, apiKey []byte) error {
	req.Header.Del("Authorization")
	req.Header.Del("x-api-key")
	req.Header.Del("anthropic-version")
	if len(apiKey) == 0 {
		if protocol == ProtocolAnthropicMessages {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
		return nil
	}
	key := string(apiKey)
	if strings.ContainsAny(key, "\r\n") {
		return newError(ErrorAuthenticationRejected, "Provider API key is invalid.", nil)
	}
	if protocol == ProtocolAnthropicMessages {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return nil
}

func classifyProviderStatus(statusCode int, body []byte) *Error {
	providerCode := structuredProviderCode(body)
	var code ErrorCode
	var message string
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		code, message = ErrorAuthenticationRejected, "Provider authentication was rejected."
	case statusCode == http.StatusTooManyRequests:
		code, message = ErrorRateLimited, "Provider rate limit was reached."
	case statusCode == http.StatusNotFound || statusCode == http.StatusMethodNotAllowed || statusCode == http.StatusNotImplemented:
		code, message = ErrorProtocolUnsupported, "Provider protocol endpoint is unsupported."
	case IsAllowlistedUnsupportedCode(providerCode):
		code, message = ErrorProtocolUnsupported, "Provider protocol or model is unsupported."
	case statusCode >= http.StatusInternalServerError:
		code, message = ErrorServerFailure, "Provider server rejected the request."
	default:
		code, message = ErrorRequestRejected, "Provider rejected the request."
	}
	providerErr := statusError(code, message, statusCode)
	providerErr.ProviderCode = providerCode
	return providerErr
}

func structuredProviderCode(body []byte) string {
	var envelope struct {
		Code  string `json:"code"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return ""
	}
	if envelope.Error != nil && envelope.Error.Code != "" {
		return normalizeProviderCode(envelope.Error.Code)
	}
	return normalizeProviderCode(envelope.Code)
}

func (c *HTTPClient) transportFor(scheme string) *http.Transport {
	return c.transportForApproved(scheme, nil)
}

func (c *HTTPClient) transportForApproved(scheme string, approvedAddresses []netip.Addr) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: c.connectTimeout}).DialContext
	transport.TLSHandshakeTimeout = c.connectTimeout
	transport.ResponseHeaderTimeout = c.requestTimeout
	transport.ExpectContinueTimeout = time.Second
	transport.DisableKeepAlives = true
	transport.MaxIdleConns = 0
	transport.MaxIdleConnsPerHost = 0
	transport.ForceAttemptHTTP2 = scheme == "https"
	if c.tlsConfig != nil {
		transport.TLSClientConfig = c.tlsConfig.Clone()
	}
	if scheme == "http" {
		transport.Proxy = nil
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			return c.privateDialContext(ctx, network, address, approvedAddresses)
		}
	} else {
		transport.Proxy = http.ProxyFromEnvironment
		if c.dialContext != nil {
			transport.DialContext = c.dialContext
		}
	}
	return transport
}

func (c *HTTPClient) privateDialContext(ctx context.Context, network, address string, approvedAddresses []netip.Addr) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, newError(ErrorNetworkFailure, "Provider connection address is invalid.", err)
	}
	connectCtx, cancel := context.WithTimeout(ctx, c.connectTimeout)
	defer cancel()
	addresses, err := c.resolvePrivate(connectCtx, host)
	if err != nil {
		return nil, err
	}
	if len(approvedAddresses) > 0 && !sameAddressSet(approvedAddresses, addresses) {
		return nil, newError(ErrorUnsafeHTTPEndpoint, "HTTP provider address changed between validation and connection.", nil)
	}

	dial := c.dialContext
	if dial == nil {
		dialer := &net.Dialer{Timeout: c.connectTimeout}
		dial = dialer.DialContext
	}
	var lastErr error
	for _, address := range addresses {
		if network == "tcp4" && !address.Is4() {
			continue
		}
		if network == "tcp6" && !address.Is6() {
			continue
		}
		connection, dialErr := dial(connectCtx, network, net.JoinHostPort(address.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	if errors.Is(connectCtx.Err(), context.DeadlineExceeded) {
		return nil, newError(ErrorProviderTimeout, "Provider connection timed out.", context.DeadlineExceeded)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no address matched network %q", network)
	}
	return nil, newError(ErrorNetworkFailure, "Provider connection failed.", lastErr)
}

func sameAddressSet(first, second []netip.Addr) bool {
	if len(first) != len(second) {
		return false
	}
	addresses := make(map[netip.Addr]struct{}, len(first))
	for _, address := range first {
		addresses[address.Unmap()] = struct{}{}
	}
	if len(addresses) != len(second) {
		return false
	}
	for _, address := range second {
		if _, exists := addresses[address.Unmap()]; !exists {
			return false
		}
	}
	return true
}

func (c *HTTPClient) resolvePrivate(ctx context.Context, host string) ([]netip.Addr, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, c.connectTimeout)
	defer cancel()
	if parsed, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		parsed = parsed.Unmap()
		if !isPrivateOrLoopback(parsed) {
			return nil, newError(ErrorUnsafeHTTPEndpoint, "HTTP provider must resolve only to loopback or private addresses.", nil)
		}
		return []netip.Addr{parsed}, nil
	}

	addresses, err := c.resolver.LookupNetIP(lookupCtx, "ip", host)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, newError(ErrorProviderTimeout, "Provider DNS resolution timed out.", err)
		}
		return nil, newError(ErrorNetworkFailure, "Provider host could not be resolved.", err)
	}
	seen := make(map[netip.Addr]struct{}, len(addresses))
	privateAddresses := make([]netip.Addr, 0, len(addresses))
	for _, address := range addresses {
		address = address.Unmap()
		if !address.IsValid() || !isPrivateOrLoopback(address) {
			return nil, newError(ErrorUnsafeHTTPEndpoint, "HTTP provider resolved to a public or mixed address set.", nil)
		}
		if _, exists := seen[address]; exists {
			continue
		}
		seen[address] = struct{}{}
		privateAddresses = append(privateAddresses, address)
	}
	if len(privateAddresses) == 0 {
		return nil, newError(ErrorNetworkFailure, "Provider host resolved to no addresses.", nil)
	}
	return privateAddresses, nil
}

func isPrivateOrLoopback(address netip.Addr) bool {
	address = address.Unmap()
	return address.IsLoopback() || address.IsPrivate()
}

func applyAuthorization(req *http.Request, serviceOrigin *url.URL, kind ProbeKind, apiKey []byte) error {
	req.Header.Del("Authorization")
	req.Header.Del("x-api-key")
	req.Header.Del("anthropic-version")
	if (kind != ProbeModels && kind != ProbeInference) || len(apiKey) == 0 || !SameOrigin(req.URL, serviceOrigin) {
		return nil
	}
	key := string(apiKey)
	if strings.ContainsAny(key, "\r\n") {
		return newError(ErrorAuthenticationRejected, "Provider API key is invalid.", nil)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	return nil
}

func bodyLimit(kind ProbeKind) int64 {
	if kind == ProbeOpenAPI {
		return DefaultOpenAPIBodyLimit
	}
	return DefaultModelsBodyLimit
}

func classifyRequestError(parentCtx, requestCtx context.Context, err error) error {
	var providerErr *Error
	if errors.As(err, &providerErr) && providerErr.Code == ErrorUnsafeHTTPEndpoint {
		return providerErr
	}
	if errors.Is(parentCtx.Err(), context.Canceled) {
		return newError(ErrorCancelled, "Provider operation was cancelled.", context.Canceled)
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) || errors.Is(requestCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return newError(ErrorProviderTimeout, "Provider request timed out.", context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return newError(ErrorCancelled, "Provider operation was cancelled.", context.Canceled)
	}
	return newError(ErrorNetworkFailure, "Provider request failed.", err)
}
