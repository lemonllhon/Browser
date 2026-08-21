package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

// 风险补充源只负责丰富已经通过自有健康检查的节点，不参与节点可用性判断。
//
// IPPure 的 /v1/info 是“检查请求的出口 IP”接口，适合通过节点调用，但容易
// 因出口地址、请求频率或目标站策略返回 EOF。ipwho.is 只负责补充地理位置
// 和 ASN；ipapi.is 按已经确认的出口 IP 补充数据中心/代理等网络属性。生产
// 调用让三者依次复用被测节点的同一个桥接，避免本机网络限制与桥接反复启停。
// 不同来源的评分口径不互相换算，也都不参与节点是否健康的结论。
const (
	ipWhoIsLookupURL = "https://ipwho.is/"
	ipAPIIsLookupURL = "https://api.ipapi.is/"

	riskSupplementHTTPTimeout = 8 * time.Second
	riskLookupCacheTTL        = 30 * time.Minute
	riskProviderMinInterval   = 2 * time.Second
	ipAPIAnonymousDailyBudget = 90
)

type riskProviderRecord struct {
	Name      string
	Status    string
	Data      map[string]interface{}
	Error     string
	CheckedAt string
}

type riskLookupCacheEntry struct {
	Data      map[string]interface{}
	ExpiresAt time.Time
}

var riskLookupState = struct {
	sync.Mutex
	cache       map[string]map[string]riskLookupCacheEntry
	lastRequest map[string]time.Time
}{
	cache:       make(map[string]map[string]riskLookupCacheEntry),
	lastRequest: make(map[string]time.Time),
}

// IPPure enrichment is intentionally single-flight because it is a slow
// secondary source. Failures must not open a global circuit breaker: every
// request leaves through a different tested node/final exit, so one exit's EOF
// says nothing about another exit and must never block a manual single check.
var ippureProviderGate = make(chan struct{}, 1)

var ipAPIProviderState = struct {
	sync.Mutex
	utcDay string
	used   map[string]int
}{used: make(map[string]int)}

// FetchProxyRiskSupplementWithClash collects independent enrichment sources
// for the same final exit IP. A partial result is successful: one unavailable
// third-party source must never erase or invalidate the authoritative health
// result.
func FetchProxyRiskSupplementWithClash(
	proxyID, primaryIP string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	return FetchProxyRiskSupplementWithClashContext(context.Background(), proxyID, primaryIP, proxies, xrayMgr, singboxMgr, clashMgr)
}

func FetchProxyRiskSupplementWithClashContext(
	ctx context.Context,
	proxyID, primaryIP string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		return failedRiskSupplementTransport(primaryIP, fmt.Errorf("未找到代理配置"))
	}
	client, err := buildProxyHTTPClient(src, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, 20*time.Second)
	if err != nil {
		return failedRiskSupplementTransport(primaryIP, fmt.Errorf("被测节点客户端创建失败: %w", err))
	}
	defer client.CloseIdleConnections()
	configureIPPureHTTPClient(client)
	return fetchProxyRiskSupplementWithClientContext(ctx, proxyID, primaryIP, client, "proxy_node")
}

// FetchProxyRiskSupplementWithUpstream is the chain-probe equivalent. Every
// provider reuses the same complete-chain client for the duration of this job.
func FetchProxyRiskSupplementWithUpstream(
	proxyID, primaryIP, upstream string,
	timeout time.Duration,
) (map[string]interface{}, error) {
	return FetchProxyRiskSupplementWithUpstreamContext(context.Background(), proxyID, primaryIP, upstream, timeout)
}

func FetchProxyRiskSupplementWithUpstreamContext(ctx context.Context, proxyID, primaryIP, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client, err := buildProxyHTTPClient(upstream, proxyID, nil, nil, nil, nil, timeout)
	if err != nil {
		return failedRiskSupplementTransport(primaryIP, fmt.Errorf("完整链式客户端创建失败: %w", err))
	}
	defer client.CloseIdleConnections()
	configureIPPureHTTPClient(client)
	return fetchProxyRiskSupplementWithClientContext(ctx, proxyID, primaryIP, client, "complete_chain")
}

func fetchProxyRiskSupplement(primaryIP string, ippure func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	return fetchProxyRiskSupplementContext(context.Background(), primaryIP, ippure, nil, nil)
}

// fetchProxyRiskSupplementWithClientContext deliberately shares one client and
// therefore one temporary kernel bridge across all providers in this job. Each
// remote host still gets its own TCP/TLS connection, but the local bridge is no
// longer repeatedly started and torn down between IPPure, ipwho.is and
// ipapi.is. This avoids turning bridge lifecycle races into false provider
// failures for an otherwise healthy node.
func fetchProxyRiskSupplementWithClientContext(
	ctx context.Context,
	proxyID, primaryIP string,
	client *http.Client,
	route string,
) (map[string]interface{}, error) {
	if client == nil {
		return failedRiskSupplementTransport(primaryIP, fmt.Errorf("补充检测 HTTP 客户端未配置"))
	}
	return fetchProxyRiskSupplementContext(
		ctx,
		primaryIP,
		func() (map[string]interface{}, error) {
			log := logger.New("IPPure")
			log.Info("IPPure 检测开始", logger.F("proxy_id", proxyID), logger.F("request_route", route))
			result, status, attempts, err := fetchIPPureJSONWithClientContext(ctx, client, defaultIPPureInfoURL)
			if err != nil {
				return nil, err
			}
			log.Info("IPPure 检测完成", logger.F("proxy_id", proxyID), logger.F("status", status), logger.F("attempts", attempts), logger.F("request_route", route))
			return result, nil
		},
		func() (map[string]interface{}, error) {
			return fetchIPWhoIsWithClientContext(ctx, client, primaryIP)
		},
		func() (map[string]interface{}, error) {
			return fetchIPAPIIsWithSharedClientContext(ctx, client, primaryIP)
		},
	)
}

func failedRiskSupplementTransport(primaryIP string, transportErr error) (map[string]interface{}, error) {
	record := riskProviderRecord{
		Name:      "proxy_transport",
		Status:    "failed",
		CheckedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if transportErr != nil {
		record.Error = transportErr.Error()
	} else {
		transportErr = fmt.Errorf("未知的补充检测出口错误")
		record.Error = transportErr.Error()
	}
	result, _ := aggregateRiskProviderRecords(strings.TrimSpace(primaryIP), []riskProviderRecord{record})
	return result, fmt.Errorf("风险补充出口不可用: %w", transportErr)
}

func fetchProxyRiskSupplementContext(
	ctx context.Context,
	primaryIP string,
	ippure func() (map[string]interface{}, error),
	ipwhois func() (map[string]interface{}, error),
	ipapiis func() (map[string]interface{}, error),
) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	primaryIP = strings.TrimSpace(primaryIP)
	if net.ParseIP(primaryIP) == nil {
		return nil, fmt.Errorf("风险补充缺少有效出口 IP")
	}

	log := logger.New("ProxyRisk")
	records := make([]riskProviderRecord, 0, 3)
	// IPPure is the preferred residential/datacenter and fraud-score source.
	// Call it first through the tested node/final chain. A global geolocation
	// lookup must never delay a user-triggered IPPure request behind its own
	// provider throttle.
	needIPAPI := ippure == nil
	if ippure != nil {
		data, err := callIPPureProviderContext(ctx, ippure)
		record := riskProviderRecord{Name: "ippure", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if err != nil {
			needIPAPI = true
			record.Status = "failed"
			record.Error = err.Error()
			log.Warn("IPPure 补充源失败，不影响节点健康", logger.F("ip", primaryIP), logger.F("error", err.Error()))
		} else {
			record.Status = "passed"
			record.Data = data
		}
		records = append(records, record)
	}

	// ipwho.is only enriches the already-observed IP with location and ASN.
	// Production passes a fetcher backed by the tested node; the nil fallback
	// remains for isolated helpers/tests. It cannot replace IPPure semantics.
	if ipwhois == nil {
		ipwhois = func() (map[string]interface{}, error) {
			return fetchIPWhoIsContext(ctx, primaryIP)
		}
	}
	data, err := ipwhois()
	record := riskProviderRecord{Name: "ipwhois", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	if err != nil {
		record.Status = "failed"
		record.Error = err.Error()
		log.Warn("风险补充源失败，不影响节点健康", logger.F("provider", record.Name), logger.F("ip", primaryIP), logger.F("error", err.Error()))
	} else {
		record.Status = "passed"
		record.Data = data
	}
	records = append(records, record)

	// The anonymous ipapi.is quota is intentionally reserved for IPPure gaps.
	// Successful IPPure results already contain the compatible type/score, so
	// spending a second scarce lookup on every node would add pressure without
	// improving the UI. Production callers route this request through the same
	// tested node or complete chain, so the provider sees the final exit IP.
	if needIPAPI {
		if ipapiis == nil {
			err = fmt.Errorf("ipapi.is 被测节点请求器未配置")
			data = nil
		} else {
			data, err = ipapiis()
		}
		record = riskProviderRecord{Name: "ipapiis", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if err != nil {
			record.Status = "failed"
			record.Error = err.Error()
			log.Warn("风险补充源失败，不影响节点健康", logger.F("provider", record.Name), logger.F("ip", primaryIP), logger.F("error", err.Error()))
		} else {
			record.Status = "passed"
			record.Data = data
		}
		records = append(records, record)
	}

	result, passed := aggregateRiskProviderRecords(primaryIP, records)
	if passed == 0 {
		return result, fmt.Errorf("所有风险补充源均失败")
	}
	return result, nil
}

// callIPPureProvider serializes IPPure requests without sharing failure state
// across nodes. The caller controls retry timing per stored node/result.
func callIPPureProvider(fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	return callIPPureProviderContext(context.Background(), fetch)
}

func callIPPureProviderContext(ctx context.Context, fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case ippureProviderGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-ippureProviderGate }()
	return fetch()
}

func fetchIPWhoIs(ip string) (map[string]interface{}, error) {
	return fetchIPWhoIsContext(context.Background(), ip)
}

func fetchIPWhoIsContext(ctx context.Context, ip string) (map[string]interface{}, error) {
	client := &http.Client{Transport: newProxyHTTPTransport(riskSupplementHTTPTimeout), Timeout: riskSupplementHTTPTimeout}
	defer client.CloseIdleConnections()
	return fetchIPWhoIsWithClientContext(ctx, client, ip)
}

func fetchIPWhoIsWithClientContext(ctx context.Context, client *http.Client, ip string) (map[string]interface{}, error) {
	if client == nil {
		return nil, fmt.Errorf("ipwho.is HTTP 客户端未配置")
	}
	return fetchCachedRiskLookupContext(ctx, "ipwhois", ip, func() (map[string]interface{}, error) {
		endpoint := ipWhoIsLookupURL + url.PathEscape(ip)
		result, err := fetchRiskJSONWithClientContext(ctx, client, endpoint)
		if err != nil {
			return nil, err
		}
		if success, exists := result["success"]; exists && !boolValue(success) {
			return nil, fmt.Errorf("ipwho.is 返回 success=false")
		}
		if strings.TrimSpace(stringValue(result["ip"])) == "" {
			return nil, fmt.Errorf("ipwho.is 响应缺少 ip")
		}
		return result, nil
	})
}

// FetchIPAPIIsRiskInfoWithClashContext sends ipapi.is through the tested node.
// The local 127.0.0.1 socket visible in logs is only the application-to-kernel
// bridge; the remote API observes the node's final public exit address.
func FetchIPAPIIsRiskInfoWithClashContext(
	ctx context.Context,
	proxyID, primaryIP string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		return nil, fmt.Errorf("未找到代理配置")
	}
	return fetchIPAPIIsWithProxyContext(ctx, proxyID, primaryIP, src, proxies, xrayMgr, singboxMgr, clashMgr, 20*time.Second, "proxy_node")
}

// FetchIPAPIIsRiskInfoWithUpstreamContext sends ipapi.is through the already
// resolved complete chain, including its front proxy when one is configured.
func FetchIPAPIIsRiskInfoWithUpstreamContext(ctx context.Context, proxyID, primaryIP, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return fetchIPAPIIsWithProxyContext(ctx, proxyID, primaryIP, upstream, nil, nil, nil, nil, timeout, "complete_chain")
}

func fetchIPAPIIsWithProxyContext(
	ctx context.Context,
	proxyID, primaryIP, src string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	timeout time.Duration,
	route string,
) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	primaryIP = strings.TrimSpace(primaryIP)
	if net.ParseIP(primaryIP) == nil {
		return nil, fmt.Errorf("ipapi.is 缺少有效出口 IP")
	}
	log := logger.New("IPAPIIs")
	log.Info("ipapi.is 补充请求开始", logger.F("proxy_id", proxyID), logger.F("exit_ip", primaryIP), logger.F("request_route", route))
	client, err := buildProxyHTTPClient(src, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, timeout)
	if err != nil {
		return nil, fmt.Errorf("ipapi.is 被测节点客户端创建失败: %w", err)
	}
	defer client.CloseIdleConnections()
	result, err := fetchIPAPIIsWithSharedClientContext(ctx, client, primaryIP)
	if err != nil {
		return nil, err
	}
	log.Info("ipapi.is 补充请求完成", logger.F("proxy_id", proxyID), logger.F("exit_ip", primaryIP), logger.F("request_route", route))
	return result, nil
}

func fetchIPAPIIsWithSharedClientContext(ctx context.Context, client *http.Client, primaryIP string) (map[string]interface{}, error) {
	primaryIP = strings.TrimSpace(primaryIP)
	if net.ParseIP(primaryIP) == nil {
		return nil, fmt.Errorf("ipapi.is 缺少有效出口 IP")
	}
	return fetchCachedRiskLookupContext(ctx, "ipapiis", primaryIP, func() (map[string]interface{}, error) {
		if err := reserveIPAPIRequest(primaryIP); err != nil {
			return nil, err
		}
		result, err := fetchIPAPIIsWithClientContext(ctx, client, primaryIP)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "http 429") {
				exhaustIPAPIBudget(primaryIP)
			}
			return nil, err
		}
		return result, nil
	})
}

func fetchIPAPIIsWithClientContext(ctx context.Context, client *http.Client, ip string) (map[string]interface{}, error) {
	return fetchIPAPIIsWithClientEndpointContext(ctx, client, ip, ipAPIIsLookupURL)
}

func fetchIPAPIIsWithClientEndpointContext(ctx context.Context, client *http.Client, ip, endpointBase string) (map[string]interface{}, error) {
	if client == nil {
		return nil, fmt.Errorf("ipapi.is HTTP 客户端未配置")
	}
	endpoint := strings.TrimRight(endpointBase, "?") + "?q=" + url.QueryEscape(ip)
	result, err := fetchRiskJSONWithClientContext(ctx, client, endpoint)
	if err != nil {
		return nil, err
	}
	if errorText := strings.TrimSpace(stringValue(result["error"])); errorText != "" {
		return nil, fmt.Errorf("ipapi.is 返回错误: %s", errorText)
	}
	observedIP := strings.TrimSpace(stringValue(result["ip"]))
	if net.ParseIP(observedIP) == nil {
		return nil, fmt.Errorf("ipapi.is 响应缺少有效 ip")
	}
	if !strings.EqualFold(observedIP, strings.TrimSpace(ip)) {
		return nil, fmt.Errorf("ipapi.is 返回 IP 与健康检查出口不一致")
	}
	return result, nil
}

// ipapi.is applies its anonymous quota to the public client IP. Since the
// request traverses the tested node, account separately per confirmed final
// exit IP. A 90-request safety ceiling leaves room below the documented 100.
func reserveIPAPIRequest(exitIP string) error {
	today := time.Now().UTC().Format("2006-01-02")
	exitIP = strings.TrimSpace(exitIP)
	ipAPIProviderState.Lock()
	defer ipAPIProviderState.Unlock()
	if ipAPIProviderState.utcDay != today {
		ipAPIProviderState.utcDay = today
		ipAPIProviderState.used = make(map[string]int)
	}
	if ipAPIProviderState.used == nil {
		ipAPIProviderState.used = make(map[string]int)
	}
	if ipAPIProviderState.used[exitIP] >= ipAPIAnonymousDailyBudget {
		return fmt.Errorf("ipapi.is 出口 %s 的匿名日额度已保留用尽，UTC 次日再补充", exitIP)
	}
	ipAPIProviderState.used[exitIP]++
	return nil
}

func exhaustIPAPIBudget(exitIP string) {
	ipAPIProviderState.Lock()
	defer ipAPIProviderState.Unlock()
	ipAPIProviderState.utcDay = time.Now().UTC().Format("2006-01-02")
	if ipAPIProviderState.used == nil {
		ipAPIProviderState.used = make(map[string]int)
	}
	ipAPIProviderState.used[strings.TrimSpace(exitIP)] = ipAPIAnonymousDailyBudget
}

func fetchCachedRiskLookup(provider, ip string, fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	return fetchCachedRiskLookupContext(context.Background(), provider, ip, fetch)
}

func fetchCachedRiskLookupContext(ctx context.Context, provider, ip string, fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	riskLookupState.Lock()
	if byIP := riskLookupState.cache[provider]; byIP != nil {
		if item, ok := byIP[ip]; ok && now.Before(item.ExpiresAt) {
			result := cloneStringInterfaceMap(item.Data)
			riskLookupState.Unlock()
			return result, nil
		}
	}
	wait := riskProviderMinInterval - now.Sub(riskLookupState.lastRequest[provider])
	if wait > 0 {
		riskLookupState.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		riskLookupState.Lock()
		riskLookupState.lastRequest[provider] = time.Now()
		riskLookupState.Unlock()
	} else {
		riskLookupState.lastRequest[provider] = now
		riskLookupState.Unlock()
	}

	data, err := fetch()
	if err != nil {
		return nil, err
	}
	riskLookupState.Lock()
	if riskLookupState.cache[provider] == nil {
		riskLookupState.cache[provider] = make(map[string]riskLookupCacheEntry)
	}
	riskLookupState.cache[provider][ip] = riskLookupCacheEntry{Data: cloneStringInterfaceMap(data), ExpiresAt: time.Now().Add(riskLookupCacheTTL)}
	riskLookupState.Unlock()
	return data, nil
}

func fetchRiskJSON(endpoint string, timeout time.Duration) (map[string]interface{}, error) {
	return fetchRiskJSONContext(context.Background(), endpoint, timeout)
}

func fetchRiskJSONContext(ctx context.Context, endpoint string, timeout time.Duration) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client := &http.Client{Transport: newProxyHTTPTransport(timeout), Timeout: timeout}
	defer client.CloseIdleConnections()
	return fetchRiskJSONWithClientContext(ctx, client, endpoint)
}

func fetchRiskJSONWithClientContext(ctx context.Context, client *http.Client, endpoint string) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		return nil, fmt.Errorf("HTTP 客户端未配置")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "Trace-Browser/2.1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, bodySnippet(body, 160))
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func aggregateRiskProviderRecords(primaryIP string, records []riskProviderRecord) (map[string]interface{}, int) {
	providers := make(map[string]interface{}, len(records))
	passedNames := make([]string, 0, len(records))
	failedNames := make([]string, 0, len(records))
	result := map[string]interface{}{
		"schemaVersion":       2,
		"checkedIP":           primaryIP,
		"providers":           providers,
		"successfulProviders": passedNames,
		"failedProviders":     failedNames,
	}
	passed := 0
	for _, record := range records {
		item := map[string]interface{}{
			"status":    record.Status,
			"checkedAt": record.CheckedAt,
		}
		if record.Data != nil {
			item["data"] = record.Data
		}
		if record.Error != "" {
			item["error"] = record.Error
		}
		providers[record.Name] = item
		if record.Status == "passed" {
			passed++
			passedNames = append(passedNames, record.Name)
		} else {
			failedNames = append(failedNames, record.Name)
		}
	}
	result["providerCount"] = len(records)
	result["successfulProviders"] = passedNames
	result["failedProviders"] = failedNames
	result["successfulProviderCount"] = passed
	result["summary"] = buildRiskProviderSummary(records)

	// 只有 IPPure 自身成功时才填充旧版兼容字段。不同供应商的分数和类型
	// 口径不一致，不能把其他来源的值换算成 IPPure 的 fraudScore。
	for _, record := range records {
		if record.Status != "passed" || record.Data == nil {
			continue
		}
		if record.Name == "ippure" {
			for _, key := range []string{"fraudScore", "isResidential", "isBroadcast", "country", "countryCode", "region", "city", "asn", "asOrganization", "timezone"} {
				if value, ok := record.Data[key]; ok {
					result[key] = value
				}
			}
		}
	}

	// IP 查询源只补充可确认的字段，不把自己的口径伪装成 IPPure 分数。
	if _, ok := result["countryCode"]; !ok {
		if record, found := findRiskProvider(records, "ipwhois"); found {
			result["countryCode"] = stringValue(record.Data["country_code"])
			result["country"] = stringValue(record.Data["country"])
			result["region"] = stringValue(record.Data["region"])
			result["city"] = stringValue(record.Data["city"])
			if connection, valid := record.Data["connection"].(map[string]interface{}); valid {
				result["asn"] = connection["asn"]
				result["asOrganization"] = firstNonEmptyRiskString(connection["org"], connection["isp"])
			}
		}
	}
	if _, ok := result["countryCode"]; !ok {
		if record, found := findRiskProvider(records, "ipapiis"); found {
			if location, valid := record.Data["location"].(map[string]interface{}); valid {
				result["countryCode"] = stringValue(location["country_code"])
				result["country"] = stringValue(location["country"])
				result["region"] = firstNonEmptyRiskString(location["state"], location["region"])
				result["city"] = stringValue(location["city"])
				result["timezone"] = stringValue(location["timezone"])
			}
			if strings.TrimSpace(stringValue(result["countryCode"])) == "" {
				result["countryCode"] = strings.ToUpper(stringValue(record.Data["cc"]))
			}
			if asn, valid := record.Data["asn"].(map[string]interface{}); valid {
				result["asn"] = asn["asn"]
				result["asOrganization"] = firstNonEmptyRiskString(asn["org"], asn["descr"])
			} else {
				result["asn"] = record.Data["asn_num"]
				result["asOrganization"] = stringValue(record.Data["asn_org"])
			}
		}
	}
	return result, passed
}

func buildRiskProviderSummary(records []riskProviderRecord) map[string]interface{} {
	typeValues := make(map[string]string)
	riskScores := make([]map[string]interface{}, 0, 2)
	for _, record := range records {
		if record.Status != "passed" || record.Data == nil {
			continue
		}
		switch record.Name {
		case "ippure":
			if residential, ok := record.Data["isResidential"].(bool); ok {
				if residential {
					typeValues[record.Name] = "residential"
				} else {
					typeValues[record.Name] = "datacenter"
				}
			}
			if score, ok := record.Data["fraudScore"]; ok {
				riskScores = append(riskScores, map[string]interface{}{
					"provider": record.Name, "field": "fraudScore", "value": score, "scale": "0-100",
				})
			}
		case "ipapiis":
			if datacenter, ok := record.Data["is_datacenter"].(bool); ok {
				if datacenter {
					typeValues[record.Name] = "datacenter"
				} else {
					// “非数据中心”不等于一定是住宅网络，因此保留独立语义。
					typeValues[record.Name] = "non_datacenter"
				}
			}
		}
	}

	typeStatus := "insufficient_data"
	uniqueTypes := make(map[string]struct{})
	for _, value := range typeValues {
		normalized := value
		if value == "residential" || value == "non_datacenter" {
			normalized = "non_datacenter"
		}
		uniqueTypes[normalized] = struct{}{}
	}
	if len(typeValues) == 1 {
		typeStatus = "single_source"
	} else if len(uniqueTypes) == 1 {
		typeStatus = "agreed"
	} else if len(uniqueTypes) > 1 {
		typeStatus = "disputed"
	}
	riskStatus := "not_comparable"
	if len(riskScores) == 1 {
		riskStatus = "single_source"
	} else if len(riskScores) > 1 {
		riskStatus = "provider_specific"
	}
	return map[string]interface{}{
		"typeStatus":      typeStatus,
		"typeValues":      typeValues,
		"riskScoreStatus": riskStatus,
		"riskScores":      riskScores,
	}
}

func findRiskProvider(records []riskProviderRecord, name string) (riskProviderRecord, bool) {
	for _, record := range records {
		if record.Name == name && record.Status == "passed" && record.Data != nil {
			return record, true
		}
	}
	return riskProviderRecord{}, false
}

func copyRiskLocation(target, location map[string]interface{}) {
	for source, destination := range map[string]string{
		"country": "country", "countryCode": "countryCode", "region": "region", "city": "city", "timezone": "timezone",
	} {
		if value, ok := location[source]; ok && strings.TrimSpace(stringValue(value)) != "" {
			target[destination] = value
		}
	}
}

func cloneStringInterfaceMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return nil
	}
	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func boolValue(value interface{}) bool {
	if value == nil {
		return false
	}
	if result, ok := value.(bool); ok {
		return result
	}
	return strings.EqualFold(strings.TrimSpace(fmt.Sprint(value)), "true")
}

func numberValue(value interface{}) float64 {
	switch number := value.(type) {
	case float64:
		return number
	case float32:
		return float64(number)
	case int:
		return float64(number)
	case int64:
		return float64(number)
	case json.Number:
		result, _ := number.Float64()
		return result
	default:
		return 0
	}
}

func firstNonEmptyRiskString(values ...interface{}) string {
	for _, value := range values {
		if text := strings.TrimSpace(stringValue(value)); text != "" {
			return text
		}
	}
	return ""
}
