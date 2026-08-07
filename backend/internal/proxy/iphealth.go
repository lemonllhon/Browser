package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
)

const (
	defaultProxyHealthInfoURL = "https://browser.lemon.vin/api/proxy-health"
	defaultIPPureInfoURL      = "https://my.ippure.com/v1/info"
)

// FetchProxyHealthInfoWithClash uses Trace Browser's own Cloudflare Worker as
// the authoritative connectivity and exit-IP probe. It intentionally does not
// depend on IPPure, so a third-party risk service outage cannot mark a proxy as
// unhealthy.
func FetchProxyHealthInfoWithClash(
	proxyID string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	log := logger.New("ProxyHealth")
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		log.Warn("自有健康检测跳过：未找到代理配置", logger.F("proxy_id", proxyID), logger.F("proxy_count", len(proxies)))
		return nil, fmt.Errorf("未找到代理配置")
	}
	log.Info("自有健康检测开始", logger.F("proxy_id", proxyID), logger.F("proxy_type", describeProxySource(src)))

	client, err := buildProxyHTTPClient(src, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, 20*time.Second)
	if err != nil {
		log.Error("自有健康检测客户端创建失败", logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return nil, err
	}
	defer client.CloseIdleConnections()
	data, err := fetchProxyHealthJSON(client, defaultProxyHealthInfoURL, "自有健康检查")
	if err != nil {
		log.Error("自有健康检测请求失败", logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return nil, err
	}
	log.Info("自有健康检测完成", logger.F("proxy_id", proxyID), logger.F("ip", stringValue(data["ip"])))
	return data, nil
}

// FetchProxyHealthInfoWithUpstream checks the final exit of an already-built
// chained proxy through the same authoritative Worker endpoint.
func FetchProxyHealthInfoWithUpstream(proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client, err := buildProxyHTTPClient(upstream, proxyID, nil, nil, nil, nil, timeout)
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	return fetchProxyHealthJSON(client, defaultProxyHealthInfoURL, "自有健康检查")
}

func fetchProxyHealthJSON(client *http.Client, endpoint, provider string) (map[string]interface{}, error) {
	if client == nil {
		return nil, fmt.Errorf("创建%s客户端失败: client 为空", provider)
	}
	ctx := context.Background()
	cancel := func() {}
	if client.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, client.Timeout)
	}
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("创建%s请求失败: %w", provider, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "Trace-Browser/1.0")
	req.Header.Set("X-Trace-Health-Check", "1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用%s失败: %w", provider, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取%s响应失败: %w", provider, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s HTTP %d: %s", provider, resp.StatusCode, bodySnippet(body, 180))
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%s JSON 解析失败: %w", provider, err)
	}
	if ok, exists := result["ok"]; exists {
		if healthy, valid := ok.(bool); !valid || !healthy {
			return nil, fmt.Errorf("%s返回失败: %s", provider, bodySnippet(body, 180))
		}
	}
	if strings.TrimSpace(stringValue(result["ip"])) == "" {
		return nil, fmt.Errorf("%s响应缺少出口 IP", provider)
	}
	return result, nil
}

func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// FetchIPPureRiskInfo only enriches an already healthy node with residential,
// datacenter and risk information. Its result must never decide connectivity.
func FetchIPPureRiskInfo(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
) (map[string]interface{}, error) {
	return FetchIPPureRiskInfoWithClash(proxyId, proxies, xrayMgr, singboxMgr, nil)
}

func FetchIPPureRiskInfoWithClash(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	log := logger.New("IPPure")
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyId) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		log.Warn("IPPure 检测跳过：未找到代理配置", logger.F("proxy_id", proxyId), logger.F("proxy_count", len(proxies)))
		return nil, fmt.Errorf("未找到代理配置")
	}
	log.Info("IPPure 检测开始", logger.F("proxy_id", proxyId), logger.F("proxy_type", describeProxySource(src)))

	client, err := buildIPPureHTTPClient(src, proxyId, proxies, xrayMgr, singboxMgr, clashMgr, 20*time.Second)
	if err != nil {
		log.Error("IPPure HTTP 客户端创建失败", logger.F("proxy_id", proxyId), logger.F("error", err.Error()))
		return nil, err
	}

	req, _ := http.NewRequest(http.MethodGet, defaultIPPureInfoURL, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AntChrome/1.0")

	resp, err := client.Do(req)
	if err != nil {
		log.Error("IPPure 请求失败", logger.F("proxy_id", proxyId), logger.F("error", err.Error()))
		return nil, fmt.Errorf("调用 IPPure 接口失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error("IPPure 响应读取失败", logger.F("proxy_id", proxyId), logger.F("error", err.Error()))
		return nil, fmt.Errorf("读取 IPPure 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Error("IPPure HTTP 状态异常", logger.F("proxy_id", proxyId), logger.F("status", resp.StatusCode), logger.F("body", bodySnippet(body, 180)))
		return nil, fmt.Errorf("IPPure HTTP %d: %s", resp.StatusCode, bodySnippet(body, 180))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		log.Error("IPPure JSON 解析失败", logger.F("proxy_id", proxyId), logger.F("error", err.Error()))
		return nil, fmt.Errorf("IPPure JSON 解析失败: %w", err)
	}
	log.Info("IPPure 检测完成", logger.F("proxy_id", proxyId), logger.F("status", resp.StatusCode))
	return result, nil
}

// FetchIPPureRiskInfoWithUpstream checks the final exit of an already-established
// complete chain rather than the front proxy alone.
func FetchIPPureRiskInfoWithUpstream(proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client, err := buildProxyHTTPClient(upstream, proxyID, nil, nil, nil, nil, timeout)
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequest(http.MethodGet, defaultIPPureInfoURL, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AntChrome/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用 IPPure 接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取 IPPure 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("IPPure HTTP %d: %s", resp.StatusCode, bodySnippet(body, 180))
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("IPPure JSON 解析失败: %w", err)
	}
	return result, nil
}

func buildIPPureHTTPClient(
	src string,
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	timeout time.Duration,
) (*http.Client, error) {
	return buildProxyHTTPClient(src, proxyId, proxies, xrayMgr, singboxMgr, clashMgr, timeout)
}

func bodySnippet(body []byte, max int) string {
	s := strings.TrimSpace(string(body))
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func describeProxySource(src string) string {
	lower := strings.ToLower(strings.TrimSpace(src))
	switch {
	case lower == "", lower == "direct://", lower == "__direct__":
		return "direct"
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return "http"
	case strings.HasPrefix(lower, "socks5://"):
		return "socks5"
	case IsClashNativeProtocol(src):
		return "mihomo"
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return "sing-box"
	default:
		return "xray"
	}
}
