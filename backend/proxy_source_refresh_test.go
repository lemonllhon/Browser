package backend

import (
	"trace-browser/backend/internal/config"
	"testing"
)

func TestParseBackendSourceRefreshFilterKeepsExplicitNodeSelection(t *testing.T) {
	filter := parseBackendSourceRefreshFilter(`{
		"includedProxyNames":["US-Node 1","us-node 1","KR-Node 2",""],
		"latencyFilter":"all",
		"healthFilter":"all",
		"countryFilter":"all"
	}`)
	if filter == nil {
		t.Fatal("明确节点选择不应被当成空筛选")
	}
	if len(filter.IncludedNames) != 2 || filter.IncludedNames[0] != "us-node 1" || filter.IncludedNames[1] != "kr-node 2" {
		t.Fatalf("明确节点名单未正确规范化: %#v", filter.IncludedNames)
	}
}

func TestFilterRefreshedSourceProxiesKeepsOnlyExplicitNodes(t *testing.T) {
	app := &App{}
	items := []config.BrowserProxy{
		{ProxyId: "proxy-us", ProxyName: "US-Node 1", SourceID: "source-us"},
		{ProxyId: "proxy-kr", ProxyName: "KR-Node 2", SourceID: "source-us"},
		{ProxyId: "proxy-jp", ProxyName: "JP-Node 3", SourceID: "source-us"},
	}

	filtered := app.filterRefreshedSourceProxies(
		items,
		nil,
		defaultProxyProbePolicy("direct"),
		`{"includedProxyNames":["US-Node 1","KR-Node 2"]}`,
	)
	if len(filtered) != 2 || filtered[0].ProxyId != "proxy-us" || filtered[1].ProxyId != "proxy-kr" {
		t.Fatalf("刷新后的明确节点筛选结果不正确: %#v", filtered)
	}
}

func TestProxySourcePersistentMetaKeepsDisplayName(t *testing.T) {
	input := config.BrowserProxy{
		SourceID: "source-us", SourceURL: "https://example.test/sub",
		SourceDisplayName: "美国健康节点", SourceNamePrefix: "US", GroupName: "美国",
	}
	raw := proxySourceMetaJSON(input)
	parsed, ok := parseProxySourceMeta(raw)
	if !ok {
		t.Fatalf("来源元数据解析失败: %s", raw)
	}
	if parsed.SourceDisplayName != input.SourceDisplayName || parsed.SourceNamePrefix != input.SourceNamePrefix {
		t.Fatalf("来源显示名称未完成元数据往返: %#v", parsed)
	}
}
