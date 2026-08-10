package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
)

// 风险补充源只负责丰富已经通过自有健康检查的节点，不参与节点可用性判断。
//
// IPPure 的 /v1/info 是“检查请求的出口 IP”接口，适合通过节点调用，但容易
// 因出口地址、请求频率或目标站策略返回 EOF。whatismyip.ai 和 ipwho.is 支持
// 直接按 IP 查询，放在本机独立请求，避免再次让被测节点承担补充查询压力。
const (
	whatIsMyIPLookupURL = "https://whatismyip.ai/api/lookup/"
	ipWhoIsLookupURL    = "https://ipwho.is/"

	riskSupplementHTTPTimeout = 8 * time.Second
	riskLookupCacheTTL        = 30 * time.Minute
	riskProviderMinInterval   = 2 * time.Second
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

var ippureProviderState = struct {
	sync.Mutex
	gate          chan struct{}
	failureStreak int
	cooldownUntil time.Time
}{gate: make(chan struct{}, 1)}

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
	return fetchProxyRiskSupplement(primaryIP, func() (map[string]interface{}, error) {
		return FetchIPPureRiskInfoWithClash(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	})
}

// FetchProxyRiskSupplementWithUpstream is the chain-probe equivalent. IPPure
// still observes the complete chain, while the IP-address lookup providers use
// the already observed final IP and do not open another chain bridge.
func FetchProxyRiskSupplementWithUpstream(
	proxyID, primaryIP, upstream string,
	timeout time.Duration,
) (map[string]interface{}, error) {
	return fetchProxyRiskSupplement(primaryIP, func() (map[string]interface{}, error) {
		return FetchIPPureRiskInfoWithUpstream(proxyID, upstream, timeout)
	})
}

func fetchProxyRiskSupplement(primaryIP string, ippure func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	primaryIP = strings.TrimSpace(primaryIP)
	if net.ParseIP(primaryIP) == nil {
		return nil, fmt.Errorf("风险补充缺少有效出口 IP")
	}

	log := logger.New("ProxyRisk")
	records := make([]riskProviderRecord, 0, 3)
	// 这两个源按 IP 查询，不经过被测节点，避免 IPPure 的失败影响基础信息。
	for _, provider := range []struct {
		name  string
		fetch func(string) (map[string]interface{}, error)
	}{
		{name: "whatismyip", fetch: fetchWhatIsMyIP},
		{name: "ipwhois", fetch: fetchIPWhoIs},
	} {
		data, err := provider.fetch(primaryIP)
		record := riskProviderRecord{Name: provider.name, CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if err != nil {
			record.Status = "failed"
			record.Error = err.Error()
			log.Warn("风险补充源失败，不影响节点健康", logger.F("provider", provider.name), logger.F("ip", primaryIP), logger.F("error", err.Error()))
		} else {
			record.Status = "passed"
			record.Data = data
		}
		records = append(records, record)
	}

	if ippure != nil {
		data, err := callIPPureProvider(ippure)
		record := riskProviderRecord{Name: "ippure", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if err != nil {
			record.Status = "failed"
			record.Error = err.Error()
			log.Warn("IPPure 补充源失败，不影响节点健康", logger.F("ip", primaryIP), logger.F("error", err.Error()))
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

// callIPPureProvider serializes IPPure and opens a short circuit breaker after
// repeated EOF/connection failures. This prevents a blocked provider from
// repeatedly starting bridge kernels for every node while other sources still
// enrich the same exit IP.
func callIPPureProvider(fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	ippureProviderState.Lock()
	if time.Now().Before(ippureProviderState.cooldownUntil) {
		until := ippureProviderState.cooldownUntil
		ippureProviderState.Unlock()
		return nil, fmt.Errorf("IPPure 补充源暂时熔断，预计 %s 后重试", until.Format(time.RFC3339))
	}
	ippureProviderState.Unlock()

	ippureProviderState.gate <- struct{}{}
	data, err := fetch()
	<-ippureProviderState.gate

	ippureProviderState.Lock()
	defer ippureProviderState.Unlock()
	if err != nil {
		ippureProviderState.failureStreak++
		if ippureProviderState.failureStreak >= 3 {
			ippureProviderState.cooldownUntil = time.Now().Add(10 * time.Minute)
		}
		return nil, err
	}
	ippureProviderState.failureStreak = 0
	ippureProviderState.cooldownUntil = time.Time{}
	return data, nil
}

func fetchWhatIsMyIP(ip string) (map[string]interface{}, error) {
	return fetchCachedRiskLookup("whatismyip", ip, func() (map[string]interface{}, error) {
		endpoint := whatIsMyIPLookupURL + url.PathEscape(ip)
		result, err := fetchRiskJSON(endpoint, riskSupplementHTTPTimeout)
		if err != nil {
			return nil, err
		}
		if success, exists := result["success"]; exists && !boolValue(success) {
			return nil, fmt.Errorf("whatismyip 返回 success=false")
		}
		data, ok := result["data"].(map[string]interface{})
		if !ok || strings.TrimSpace(stringValue(data["ip"])) == "" {
			return nil, fmt.Errorf("whatismyip 响应缺少 data.ip")
		}
		return data, nil
	})
}

func fetchIPWhoIs(ip string) (map[string]interface{}, error) {
	return fetchCachedRiskLookup("ipwhois", ip, func() (map[string]interface{}, error) {
		endpoint := ipWhoIsLookupURL + url.PathEscape(ip)
		result, err := fetchRiskJSON(endpoint, riskSupplementHTTPTimeout)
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

func fetchCachedRiskLookup(provider, ip string, fetch func() (map[string]interface{}, error)) (map[string]interface{}, error) {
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
		time.Sleep(wait)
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
	client := &http.Client{Transport: newProxyHTTPTransport(timeout), Timeout: timeout}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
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

	// IPPure 提供现有字段时优先保留；否则用免费 whatismyip 安全信号填充
	// 兼容旧版前端字段。这里的 fraudScore 只是风险补充，不是节点健康值。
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
	if _, ok := result["fraudScore"]; !ok {
		if record, ok := findRiskProvider(records, "whatismyip"); ok {
			security, _ := record.Data["security"].(map[string]interface{})
			score := numberValue(security["score"])
			if score >= 0 && score <= 1 {
				score *= 100
			}
			result["fraudScore"] = int64(score + 0.5)
			result["riskScore"] = score
			if network, valid := record.Data["network"].(map[string]interface{}); valid {
				connectionType := strings.ToLower(strings.TrimSpace(stringValue(network["connectionType"])))
				result["connectionType"] = connectionType
				result["isResidential"] = connectionType == "residential" || connectionType == "mobile"
				if result["isResidential"] == false && connectionType == "" {
					delete(result, "isResidential")
				}
				if result["asOrganization"] == nil {
					result["asOrganization"] = firstNonEmptyRiskString(network["org"], network["isp"])
				}
			}
			if location, valid := record.Data["location"].(map[string]interface{}); valid {
				copyRiskLocation(result, location)
			}
		}
	}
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
	return result, passed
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
