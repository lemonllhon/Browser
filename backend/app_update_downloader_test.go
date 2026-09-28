package backend

import (
	"net/http"
	"testing"
)

// 环境变量代理是用户显式配置，优先级高于注册表系统代理。
// 不用 t.Parallel：需要 t.Setenv 修改进程环境变量。
func TestOfficialUpdateProxyPrefersEnvironmentProxy(t *testing.T) {
	const proxyAddr = "http://127.0.0.1:17890"
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("HTTPS_PROXY", proxyAddr)
	t.Setenv("https_proxy", proxyAddr)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	proxyFunc := officialUpdateProxyFunc()
	req, err := http.NewRequest(http.MethodGet, "https://updates.example.com/app.zip", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	got, err := proxyFunc(req)
	if err != nil {
		t.Fatalf("proxyFunc returned error: %v", err)
	}
	if got == nil {
		t.Fatalf("expected environment proxy %s, got nil", proxyAddr)
	}
	if got.String() != proxyAddr {
		t.Fatalf("expected proxy %s, got %s", proxyAddr, got.String())
	}
}

// 无环境变量时允许直连（nil）或回退注册表系统代理（合法 URL 即可，CI 上注册表通常未启用代理）。
func TestOfficialUpdateProxyAllowsDirectWithoutEnvironment(t *testing.T) {
	for _, key := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(key, "")
	}

	proxyFunc := officialUpdateProxyFunc()
	req, err := http.NewRequest(http.MethodGet, "https://updates.example.com/app.zip", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	got, err := proxyFunc(req)
	if err != nil {
		t.Fatalf("proxyFunc returned error: %v", err)
	}
	if got == nil {
		return // 直连
	}
		if got.Scheme == "" || got.Host == "" {
			t.Fatalf("expected direct connection or a valid system proxy URL, got %#v", got)
		}
	}

	func TestOfficialUpdateProxySkipsLocalCheckServer(t *testing.T) {
		const proxyAddr = "http://127.0.0.1:17890"
		t.Setenv("HTTP_PROXY", proxyAddr)
		t.Setenv("http_proxy", proxyAddr)
		t.Setenv("HTTPS_PROXY", proxyAddr)
		t.Setenv("https_proxy", proxyAddr)
		t.Setenv("NO_PROXY", "")
		t.Setenv("no_proxy", "")

		proxyFunc := officialUpdateProxyFunc()
		req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:9/api/latest", nil)
		if err != nil {
			t.Fatalf("create request: %v", err)
		}
		got, err := proxyFunc(req)
		if err != nil {
			t.Fatalf("proxyFunc returned error: %v", err)
		}
		if got != nil {
			t.Fatalf("local update check must bypass proxy, got %s", got)
		}
	}
