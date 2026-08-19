package proxy

// ProxyResult 代理解析结果
type ProxyResult struct {
	StandardProxy string                 // 标准代理 URL (http/socks5)
	Outbound      map[string]interface{} // Xray outbound 配置
}