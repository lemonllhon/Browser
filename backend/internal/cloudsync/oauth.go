package cloudsync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const (
	oauthDesktopClientID = "trace-browser-desktop"
	oauthDefaultScopes   = "sync:read sync:write device:register device:heartbeat"
)

type OpenURLFunc func(string) error

func (m *Manager) StartOAuth(ctx context.Context, input OAuthStartInput, openURL OpenURLFunc) (Status, error) {
	if m == nil {
		return Status{AuthState: "disconnected"}, fmt.Errorf("cloud sync manager is not initialized")
	}
	if openURL == nil {
		return Status{}, fmt.Errorf("无法打开系统浏览器")
	}
	serverURL, err := NormalizeServerURL(input.ServerURL)
	if err != nil {
		return Status{}, err
	}
	deviceName := strings.TrimSpace(input.DeviceName)
	if deviceName == "" {
		deviceName = DefaultDeviceName()
	}
	fingerprint, err := deviceFingerprint(m.store)
	if err != nil {
		return Status{}, err
	}
	verifier, err := randomOAuthToken(48)
	if err != nil {
		return Status{}, err
	}
	state, err := randomOAuthToken(32)
	if err != nil {
		return Status{}, err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Status{}, fmt.Errorf("启动本地 OAuth 回调监听失败: %w", err)
	}
	defer listener.Close()

	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", listener.Addr().(*net.TCPAddr).Port)
	resultCh := make(chan oauthCallbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		result := oauthCallbackResult{
			Code:  strings.TrimSpace(query.Get("code")),
			State: strings.TrimSpace(query.Get("state")),
			Error: strings.TrimSpace(query.Get("error")),
		}
		select {
		case resultCh <- result:
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(oauthCallbackHTML(result.Error)))
	})
	server := &http.Server{Handler: mux}
	go func() {
		_ = server.Serve(listener)
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	authorizeURL, err := buildOAuthAuthorizeURL(serverURL, redirectURI, verifier, state, deviceName)
	if err != nil {
		return Status{}, err
	}
	if err := openURL(authorizeURL); err != nil {
		return Status{}, fmt.Errorf("打开 OAuth 授权页失败: %w", err)
	}

	var result oauthCallbackResult
	select {
	case <-ctx.Done():
		return Status{}, fmt.Errorf("OAuth 授权超时或已取消")
	case result = <-resultCh:
	}
	if result.Error != "" {
		return Status{}, fmt.Errorf("OAuth 授权失败: %s", result.Error)
	}
	if result.Code == "" || result.State != state {
		return Status{}, fmt.Errorf("OAuth 回调校验失败")
	}

	login, err := m.client.ExchangeOAuthCode(ctx, serverURL, oauthTokenRequest{
		GrantType:         "authorization_code",
		Code:              result.Code,
		RedirectURI:       redirectURI,
		ClientID:          oauthDesktopClientID,
		CodeVerifier:      verifier,
		DeviceName:        deviceName,
		DeviceFingerprint: fingerprint,
		OS:                runtime.GOOS,
		AppVersion:        m.appVersion,
		ClientVersion:     m.appVersion,
	})
	if err != nil {
		return Status{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	session := &Session{
		ServerURL:         serverURL,
		AccessToken:       login.AccessToken,
		RefreshToken:      login.RefreshToken,
		ExpiresAt:         login.ExpiresAt,
		ServerInstanceID:  login.ServerInstanceID,
		ConnectedAt:       now,
		LastHeartbeatAt:   now,
		DeviceFingerprint: fingerprint,
		User:              login.User,
		Device:            login.Device,
		AuthState:         "authorized",
	}
	session.Device.DeviceFingerprint = fingerprint
	if err := m.store.Save(session); err != nil {
		return Status{}, err
	}
	status, err := m.RefreshStatus(ctx)
	if err != nil {
		return status, err
	}
	return status, nil
}

type oauthCallbackResult struct {
	Code  string
	State string
	Error string
}

func buildOAuthAuthorizeURL(serverURL, redirectURI, verifier, state, deviceName string) (string, error) {
	baseURL, err := url.Parse(strings.TrimRight(serverURL, "/") + "/oauth/authorize")
	if err != nil {
		return "", err
	}
	query := baseURL.Query()
	query.Set("client_id", oauthDesktopClientID)
	query.Set("response_type", "code")
	query.Set("redirect_uri", redirectURI)
	query.Set("code_challenge", oauthCodeChallenge(verifier))
	query.Set("code_challenge_method", "S256")
	query.Set("scope", oauthDefaultScopes)
	query.Set("state", state)
	query.Set("device_name", deviceName)
	baseURL.RawQuery = query.Encode()
	return baseURL.String(), nil
}

func oauthCodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomOAuthToken(size int) (string, error) {
	if size <= 0 {
		size = 32
	}
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func oauthCallbackHTML(errorText string) string {
	if strings.TrimSpace(errorText) != "" {
		return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Trace-Browser OAuth</title>
<style>
:root{color-scheme:dark;--bg:#020617;--panel:#0f172a;--panel-2:#111827;--text:#f8fafc;--muted:#94a3b8;--danger:#ef4444;--border:rgba(148,163,184,.22)}
*{box-sizing:border-box}body{min-height:100vh;margin:0;display:grid;place-items:center;overflow:hidden;background:radial-gradient(circle at 30% 20%,rgba(239,68,68,.2),transparent 32%),radial-gradient(circle at 80% 10%,rgba(59,130,246,.14),transparent 30%),linear-gradient(135deg,#020617,#0f172a 58%,#111827);font-family:Inter,"Segoe UI","Microsoft YaHei",Arial,sans-serif;color:var(--text)}
.shell{width:min(92vw,520px);padding:42px 34px;text-align:center;border:1px solid var(--border);border-radius:28px;background:linear-gradient(180deg,rgba(15,23,42,.92),rgba(17,24,39,.86));box-shadow:0 24px 80px rgba(2,6,23,.55);backdrop-filter:blur(18px)}
.mark{width:92px;height:92px;margin:0 auto 24px;display:grid;place-items:center;border-radius:999px;background:rgba(239,68,68,.12);box-shadow:0 0 0 10px rgba(239,68,68,.06),inset 0 0 0 1px rgba(248,250,252,.08)}
.mark svg{width:42px;height:42px;color:var(--danger)}
h1{margin:0 0 10px;font-size:30px;line-height:1.2;letter-spacing:0;font-weight:800}
p{margin:0;color:var(--muted);font-size:15px;line-height:1.8}
.hint{margin-top:24px;padding:12px 16px;border-radius:16px;background:rgba(15,23,42,.72);border:1px solid var(--border);color:#cbd5e1;font-size:14px}
</style>
</head>
<body>
<main class="shell" role="main" aria-labelledby="title">
  <div class="mark" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M12 8v5" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"/><path d="M12 17h.01" stroke="currentColor" stroke-width="3" stroke-linecap="round"/><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg></div>
  <h1 id="title">授权失败</h1>
  <p>同步服务没有完成本次授权。</p>
  <div class="hint">请关闭此页面，回到 Trace-Browser 后重新发起授权。</div>
</main>
</body>
</html>`
	}
	return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Trace-Browser OAuth</title>
<style>
:root{color-scheme:dark;--bg:#020617;--panel:#0f172a;--text:#f8fafc;--muted:#94a3b8;--success:#22c55e;--cyan:#38bdf8;--amber:#f59e0b;--rose:#fb7185;--border:rgba(148,163,184,.22)}
*{box-sizing:border-box}body{min-height:100vh;margin:0;display:grid;place-items:center;overflow:hidden;background:radial-gradient(circle at 24% 18%,rgba(34,197,94,.24),transparent 30%),radial-gradient(circle at 82% 12%,rgba(56,189,248,.18),transparent 28%),radial-gradient(circle at 50% 95%,rgba(245,158,11,.13),transparent 38%),linear-gradient(135deg,#020617,#0f172a 58%,#111827);font-family:Inter,"Segoe UI","Microsoft YaHei",Arial,sans-serif;color:var(--text)}
.glow{position:fixed;inset:auto auto 50% 50%;width:480px;height:480px;translate:-50% 50%;border-radius:999px;background:radial-gradient(circle,rgba(34,197,94,.22),transparent 65%);filter:blur(12px);animation:pulse 2.6s ease-in-out infinite}
.shell{position:relative;width:min(92vw,560px);padding:48px 36px 38px;text-align:center;border:1px solid var(--border);border-radius:30px;background:linear-gradient(180deg,rgba(15,23,42,.9),rgba(15,23,42,.74));box-shadow:0 28px 90px rgba(2,6,23,.58),inset 0 1px 0 rgba(255,255,255,.06);backdrop-filter:blur(18px);animation:rise .55s cubic-bezier(.2,.8,.2,1) both}
.badge{width:104px;height:104px;margin:0 auto 26px;display:grid;place-items:center;border-radius:999px;background:linear-gradient(135deg,rgba(34,197,94,.24),rgba(56,189,248,.14));box-shadow:0 0 0 12px rgba(34,197,94,.08),0 0 44px rgba(34,197,94,.3),inset 0 0 0 1px rgba(248,250,252,.12);animation:pop .7s .12s cubic-bezier(.18,.89,.32,1.28) both}
.badge svg{width:54px;height:54px;color:var(--success);filter:drop-shadow(0 0 14px rgba(34,197,94,.55));stroke-dasharray:30;stroke-dashoffset:30;animation:draw .6s .45s ease-out forwards}
h1{margin:0 0 12px;font-size:34px;line-height:1.15;letter-spacing:0;font-weight:850}
p{margin:0 auto;max-width:420px;color:var(--muted);font-size:16px;line-height:1.8}
.hint{margin:28px auto 0;display:inline-flex;align-items:center;gap:10px;padding:12px 18px;border-radius:999px;background:rgba(15,23,42,.76);border:1px solid var(--border);color:#dbeafe;font-size:14px}
.dot{width:8px;height:8px;border-radius:999px;background:var(--success);box-shadow:0 0 16px var(--success);animation:blink 1.5s ease-in-out infinite}
.confetti{position:fixed;top:-24px;left:50%;width:8px;height:18px;border-radius:999px;background:var(--success);opacity:.95;animation:fall 2.8s linear infinite}
.confetti:nth-of-type(1){left:13%;background:var(--success);animation-delay:.05s}.confetti:nth-of-type(2){left:24%;background:var(--cyan);animation-delay:.32s;animation-duration:3.1s}.confetti:nth-of-type(3){left:38%;background:var(--amber);animation-delay:.16s}.confetti:nth-of-type(4){left:51%;background:var(--rose);animation-delay:.42s;animation-duration:3.3s}.confetti:nth-of-type(5){left:64%;background:var(--cyan);animation-delay:.24s}.confetti:nth-of-type(6){left:76%;background:var(--success);animation-delay:.58s;animation-duration:3s}.confetti:nth-of-type(7){left:88%;background:var(--amber);animation-delay:.12s;animation-duration:3.4s}
@keyframes rise{from{opacity:0;transform:translateY(18px) scale(.98)}to{opacity:1;transform:translateY(0) scale(1)}}@keyframes pop{from{transform:scale(.55);opacity:0}to{transform:scale(1);opacity:1}}@keyframes draw{to{stroke-dashoffset:0}}@keyframes pulse{0%,100%{opacity:.58;transform:scale(.96)}50%{opacity:1;transform:scale(1.06)}}@keyframes blink{0%,100%{opacity:.45}50%{opacity:1}}@keyframes fall{0%{transform:translate3d(0,-30px,0) rotate(0deg);opacity:0}10%{opacity:1}100%{transform:translate3d(42px,110vh,0) rotate(520deg);opacity:0}}
@media (prefers-reduced-motion:reduce){*,*::before,*::after{animation:none!important;transition:none!important}.badge svg{stroke-dashoffset:0}.confetti,.glow{display:none}}
@media (max-width:420px){.shell{padding:40px 24px 32px;border-radius:24px}.badge{width:88px;height:88px}.badge svg{width:46px;height:46px}h1{font-size:28px}p{font-size:15px}}
</style>
</head>
<body>
<div class="glow" aria-hidden="true"></div>
<i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i><i class="confetti" aria-hidden="true"></i>
<main class="shell" role="main" aria-labelledby="title">
  <div class="badge" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M5 12.5 10 17 19 7" stroke="currentColor" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"/></svg></div>
  <h1 id="title">授权完成</h1>
  <p>Trace-Browser 已收到同步服务授权，当前设备正在完成绑定。</p>
  <div class="hint"><span class="dot" aria-hidden="true"></span>可以关闭此页面并回到 Trace-Browser</div>
</main>
</body>
</html>`
}
