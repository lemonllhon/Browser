package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	profileDragTokenPrefix  = "trace-browser-profile-drag:v1:"
	profileDragEndpointPath = "/profile-drag/v1"
	profileDragContentType  = "application/vnd.trace-browser.profile-drag+zip"
	profileDragOfferTTL     = 90 * time.Second
	profileDragReadyTimeout = 3 * time.Second
	profileDragTimeout      = 10 * time.Minute
)

type profileDragOffer struct {
	profileID string
	expiresAt time.Time
}

type profileDragTransport struct {
	mu     sync.Mutex
	server *http.Server
	port   int
	offers map[string]profileDragOffer
	closed bool
}

func (a *App) profileDragEndpoint() (int, error) {
	return a.profileDragTransport.start(a.serveDraggedProfile)
}

func (t *profileDragTransport) start(handler http.HandlerFunc) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return 0, errors.New("程序正在退出")
	}
	if t.server != nil {
		return t.port, nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("无法启动本机实例传输: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+profileDragEndpointPath, handler)
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      profileDragTimeout,
		MaxHeaderBytes:    4096,
	}
	t.port = listener.Addr().(*net.TCPAddr).Port
	t.offers = make(map[string]profileDragOffer)
	t.server = server
	go func() { _ = server.Serve(listener) }()
	return t.port, nil
}

func (t *profileDragTransport) close() {
	t.mu.Lock()
	t.closed = true
	server := t.server
	t.server = nil
	t.offers = nil
	t.mu.Unlock()
	if server != nil {
		_ = server.Close()
	}
}

func validProfileDragKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for _, c := range key {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func parseProfileDragToken(token string) (int, string, error) {
	body, ok := strings.CutPrefix(token, profileDragTokenPrefix)
	portText, key, found := strings.Cut(body, ":")
	port, err := strconv.ParseUint(portText, 10, 16)
	if !ok || !found || err != nil || port == 0 || !validProfileDragKey(key) {
		return 0, "", errors.New("实例拖拽凭证格式无效")
	}
	return int(port), key, nil
}

func (t *profileDragTransport) offer(profileID, key string) error {
	if profileID == "" || len(profileID) > 128 || !validProfileDragKey(key) {
		return errors.New("实例或拖拽凭证无效")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.server == nil {
		return errors.New("本机实例传输尚未启动")
	}
	now := time.Now()
	for candidate, offer := range t.offers {
		if !now.Before(offer.expiresAt) {
			delete(t.offers, candidate)
		}
	}
	if _, used := t.offers[key]; used {
		return errors.New("该拖拽凭证已登记")
	}
	if len(t.offers) >= 256 {
		return errors.New("待处理的实例拖拽过多，请稍后重试")
	}
	t.offers[key] = profileDragOffer{profileID: profileID, expiresAt: now.Add(profileDragOfferTTL)}
	return nil
}

func (t *profileDragTransport) consume(key string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	offer, ok := t.offers[key]
	if !ok || offer.profileID == "" {
		return ""
	}
	if !time.Now().Before(offer.expiresAt) {
		delete(t.offers, key)
		return ""
	}
	// Keep the spent key until its expiry so a duplicate offer cannot revive it.
	t.offers[key] = profileDragOffer{expiresAt: offer.expiresAt}
	return offer.profileID
}

func (a *App) serveDraggedProfile(response http.ResponseWriter, request *http.Request) {
	key, ok := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !ok || request.Header.Get("Origin") != "" || !validProfileDragKey(key) {
		http.NotFound(response, request)
		return
	}
	profileID := a.profileDragTransport.consume(key)
	if profileID == "" {
		http.NotFound(response, request)
		return
	}
	dir, err := ResolveManagedRuntimePath(a.appRoot, filepath.Join("runtime", "profile-transfers"))
	if err == nil {
		err = os.MkdirAll(dir, 0700)
	}
	if err != nil {
		http.Error(response, fmt.Sprintf("无法创建实例传输目录: %v", err), http.StatusInternalServerError)
		return
	}
	staging, err := os.CreateTemp(dir, "outbound-*.zip")
	if err != nil {
		http.Error(response, fmt.Sprintf("无法暂存实例档案: %v", err), http.StatusInternalServerError)
		return
	}
	defer os.Remove(staging.Name())
	defer staging.Close()
	writer := profileDragContextWriter{ctx: request.Context(), target: staging}
	if err := a.exportDraggedProfile(profileID, writer); err != nil {
		http.Error(response, err.Error(), http.StatusConflict)
		return
	}
	size, err := staging.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = staging.Seek(0, io.SeekStart)
	}
	if err != nil {
		http.Error(response, "无法读取暂存的实例档案", http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", profileDragContentType)
	response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	response.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(response, staging)
}

type profileDragContextWriter struct {
	ctx    context.Context
	target io.Writer
}

func (w profileDragContextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.target.Write(p)
}

var profileDragHTTPClient = &http.Client{
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Timeout: profileDragReadyTimeout}).DialContext,
		DisableKeepAlives: true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (a *App) receiveDraggedProfile(ctx context.Context, token string, target ProfileDragTarget) (ProfileDragResult, error) {
	port, key, err := parseProfileDragToken(token)
	if err != nil {
		return ProfileDragResult{}, err
	}
	localPort, err := a.profileDragEndpoint()
	if err != nil {
		return ProfileDragResult{}, err
	}
	if port == localPort {
		return ProfileDragResult{}, errors.New("请将实例拖到另一份 Trace Browser")
	}
	ctx, cancel := context.WithTimeout(ctx, profileDragTimeout)
	defer cancel()
	response, err := requestDraggedProfile(ctx, port, key)
	if err != nil {
		return ProfileDragResult{}, err
	}
	defer response.Body.Close()
	return a.importDraggedProfile(response.Body, target)
}

func requestDraggedProfile(ctx context.Context, port int, key string) (*http.Response, error) {
	url := "http://127.0.0.1:" + strconv.Itoa(port) + profileDragEndpointPath
	waitUntil := time.Now().Add(profileDragReadyTimeout)
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+key)
		response, err := profileDragHTTPClient.Do(request)
		if err != nil {
			return nil, fmt.Errorf("无法连接来源 Trace Browser: %w", err)
		}
		if response.StatusCode == http.StatusOK && response.Header.Get("Content-Type") == profileDragContentType {
			return response, nil
		}
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		_ = response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			if response.StatusCode == http.StatusConflict || response.StatusCode == http.StatusInternalServerError {
				return nil, fmt.Errorf("来源 Trace Browser 无法复制实例: %s", strings.TrimSpace(string(message)))
			}
			return nil, errors.New("来源 Trace Browser 返回了无效的实例档案")
		}
		if !time.Now().Before(waitUntil) {
			return nil, errors.New("实例拖拽凭证未就绪、已使用或已过期，请重新拖拽")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(80 * time.Millisecond):
		}
	}
}
