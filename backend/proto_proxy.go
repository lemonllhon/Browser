package backend

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log"
	"strings"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoProxyHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	dispatcher.Register(protoipc.MethodBrowserProxyList, app.handleProtoBrowserProxyList)
	dispatcher.Register(protoipc.MethodBrowserProxyGroupList, app.handleProtoBrowserProxyGroupList)
	dispatcher.Register(protoipc.MethodBrowserProxySave, app.handleProtoBrowserProxySave)
	dispatcher.Register(protoipc.MethodBrowserProxyRouteList, app.handleProtoBrowserProxyRouteList)
	dispatcher.Register(protoipc.MethodBrowserProxyRouteSave, app.handleProtoBrowserProxyRouteSave)
	dispatcher.Register(protoipc.MethodBrowserProxyRouteDelete, app.handleProtoBrowserProxyRouteDelete)
	dispatcher.Register(protoipc.MethodBrowserProxyFetchClashByURL, app.handleProtoBrowserProxyFetchClashByURL)
	dispatcher.Register(protoipc.MethodBrowserProxyValidateConfig, app.handleProtoBrowserProxyValidateConfig)
	dispatcher.Register(protoipc.MethodBrowserProxyTestConnectivity, app.handleProtoBrowserProxyTestConnectivity)
	dispatcher.Register(protoipc.MethodBrowserProxyTestRealConnectivity, app.handleProtoBrowserProxyTestRealConnectivity)
	dispatcher.Register(protoipc.MethodBrowserProxyTestSpeed, app.handleProtoBrowserProxyTestSpeed)
	dispatcher.Register(protoipc.MethodBrowserProxyBatchTestSpeed, app.handleProtoBrowserProxyBatchTestSpeed)
	dispatcher.Register(protoipc.MethodBrowserProxyPreviewBatchTestSpeed, app.handleProtoBrowserProxyPreviewBatchTestSpeed)
	dispatcher.Register(protoipc.MethodBrowserProxyCheckIPHealth, app.handleProtoBrowserProxyCheckIPHealth)
	dispatcher.Register(protoipc.MethodBrowserProxyGetManualIPHealthResult, app.handleProtoBrowserProxyGetManualIPHealthResult)
	dispatcher.Register(protoipc.MethodBrowserProxyBatchCheckIPHealth, app.handleProtoBrowserProxyBatchCheckIPHealth)
	dispatcher.Register(protoipc.MethodBrowserProxyPreviewBatchCheckIPHealth, app.handleProtoBrowserProxyPreviewBatchCheckIPHealth)
	dispatcher.Register(protoipc.MethodBrowserProxySourcePolicyList, app.handleProtoBrowserProxySourcePolicyList)
	dispatcher.Register(protoipc.MethodBrowserProxySourcePolicySave, app.handleProtoBrowserProxySourcePolicySave)
	dispatcher.Register(protoipc.MethodBrowserProxySourcePolicyDelete, app.handleProtoBrowserProxySourcePolicyDelete)
	dispatcher.Register(protoipc.MethodBrowserProxySourceQuarantineList, app.handleProtoBrowserProxySourceQuarantineList)
	dispatcher.Register(protoipc.MethodBrowserProxySourceQuarantineRecover, app.handleProtoBrowserProxySourceQuarantineRecover)
	dispatcher.Register(protoipc.MethodBrowserProxySourceQuarantineRetry, app.handleProtoBrowserProxySourceQuarantineRetry)
	dispatcher.Register(protoipc.MethodBrowserProxySourceRefresh, app.handleProtoBrowserProxySourceRefresh)
	dispatcher.Register(protoipc.MethodBrowserProxyMaintenanceConfigGet, app.handleProtoBrowserProxyMaintenanceConfigGet)
	dispatcher.Register(protoipc.MethodBrowserProxyMaintenanceConfigSave, app.handleProtoBrowserProxyMaintenanceConfigSave)
	dispatcher.Register(protoipc.MethodBrowserProxyMaintenanceRunOnce, app.handleProtoBrowserProxyMaintenanceRunOnce)
}

func (a *App) handleProtoBrowserProxyList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyListRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyListRequest 解码失败",
			Details: err.Error(),
		}
	}

	groupName := strings.TrimSpace(input.GroupName)
	var proxies []BrowserProxy
	if groupName == "" {
		proxies = a.BrowserProxyList()
	} else {
		proxies = a.BrowserProxyListByGroup(groupName)
	}

	return protoipc.EncodeBrowserProxyListResponse(protoipc.BrowserProxyListResponse{
		Proxies: browserProxiesToProto(proxies),
	}), nil
}

func (a *App) handleProtoBrowserProxyGroupList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	return protoipc.EncodeBrowserProxyGroupListResponse(protoipc.BrowserProxyGroupListResponse{
		Groups: a.BrowserProxyListGroups(),
	}), nil
}

func (a *App) handleProtoBrowserProxySave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxySaveRequest(request.Payload)
	if err != nil {
		log.Printf("Proto BrowserProxySaveRequest decode failed: request_id=%s payload_len=%d payload_prefix=%s error=%v", request.RequestID, len(request.Payload), hexPrefix(request.Payload, 96), err)
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxySaveRequest 解码失败",
			Details: err.Error(),
		}
	}

	if err := a.SaveBrowserProxies(browserProxiesFromProto(input.Proxies)); err != nil {
		return nil, protoBrowserOperationError("保存浏览器代理失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoBrowserProxyRouteList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	return protoipc.EncodeBrowserProxyRouteListResponse(protoipc.BrowserProxyRouteListResponse{
		Routes: browserProxyRoutesToProto(a.BrowserProxyRouteList()),
	}), nil
}

func (a *App) handleProtoBrowserProxyRouteSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyRouteSaveRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyRouteSaveRequest 解码失败",
			Details: err.Error(),
		}
	}
	routes, err := browserProxyRoutesFromProto(input.Routes)
	if err != nil {
		return nil, protoBrowserOperationError("代理路由规则格式无效", err)
	}
	if err := a.SaveBrowserProxyRoutes(routes); err != nil {
		return nil, protoBrowserOperationError("保存代理路由失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoBrowserProxyRouteDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyRouteDeleteRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyRouteDeleteRequest 解码失败",
			Details: err.Error(),
		}
	}
	if err := a.DeleteBrowserProxyRoute(input.RouteID); err != nil {
		return nil, protoBrowserOperationError("删除代理路由失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func hexPrefix(payload []byte, max int) string {
	if max <= 0 || len(payload) == 0 {
		return ""
	}
	if len(payload) > max {
		payload = payload[:max]
	}
	return hex.EncodeToString(payload)
}

func (a *App) handleProtoBrowserProxyFetchClashByURL(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyFetchClashByURLRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyFetchClashByURLRequest 解码失败",
			Details: err.Error(),
		}
	}

	result, err := a.BrowserProxyFetchClashByURLWithPolicy(input.URL, input.FetchPolicyJSON)
	if err != nil {
		return nil, protoBrowserOperationError("拉取 Clash 订阅失败", err)
	}
	return protoipc.EncodeBrowserProxyFetchClashByURLResponse(protoipc.BrowserProxyFetchClashByURLResponse{
		URL:            mapString(result, "url"),
		Content:        mapString(result, "content"),
		ProxyCount:     int32(mapInt64(result, "proxyCount")),
		DNSServers:     mapString(result, "dnsServers"),
		SuggestedGroup: mapString(result, "suggestedGroup"),
	}), nil
}

func (a *App) handleProtoBrowserProxyValidateConfig(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyValidateConfigRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyValidateConfigRequest 解码失败",
			Details: err.Error(),
		}
	}

	result := a.ValidateProxyConfig(input.ProxyConfig, input.ProxyID)
	return protoipc.EncodeBrowserProxyValidateConfigResponse(protoipc.BrowserProxyValidateConfigResponse{
		Supported: result.Supported,
		ErrorMsg:  result.ErrorMsg,
	}), nil
}

func (a *App) handleProtoBrowserProxyTestConnectivity(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyTestResult(proxyTestResultToProto(a.TestProxyConnectivity(input.ProxyID, input.ProxyConfig))), nil
}

func (a *App) handleProtoBrowserProxyTestRealConnectivity(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyTestResult(proxyTestResultToProto(a.TestProxyRealConnectivity(input.ProxyID))), nil
}

func (a *App) handleProtoBrowserProxyTestSpeed(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyTestResult(proxyTestResultToProto(a.BrowserProxyTestSpeed(input.ProxyID))), nil
}

func (a *App) handleProtoBrowserProxyBatchTestSpeed(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyIDListRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyIDListRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyTestResultListResponse(protoipc.BrowserProxyTestResultListResponse{
		Results: proxyTestResultsToProto(a.browserProxyBatchTestSpeed(input.ProxyIDs, int(input.Concurrency), input.Trigger)),
	}), nil
}

func (a *App) handleProtoBrowserProxyPreviewBatchTestSpeed(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyPreviewTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyPreviewTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyTestResultListResponse(protoipc.BrowserProxyTestResultListResponse{
		Results: proxyTestResultsToProto(a.BrowserProxyPreviewBatchTestSpeed(proxyPreviewTestInputsFromProto(input.Items), int(input.Concurrency))),
	}), nil
}

func (a *App) handleProtoBrowserProxyCheckIPHealth(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyIPHealthResult(proxyIPHealthResultToProto(a.StartBrowserProxyCheckIPHealth(input.ProxyID, input.ProbeRunID))), nil
}

func (a *App) handleProtoBrowserProxyGetManualIPHealthResult(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyIPHealthResult(proxyIPHealthResultToProto(a.BrowserProxyGetManualIPHealthResult(input.ProxyID, input.ProbeRunID))), nil
}

func (a *App) handleProtoBrowserProxyBatchCheckIPHealth(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyIDListRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyIDListRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyIPHealthResultListResponse(protoipc.BrowserProxyIPHealthResultListResponse{
		Results: proxyIPHealthResultsToProto(a.browserProxyBatchCheckIPHealth(input.ProxyIDs, int(input.Concurrency), input.Trigger)),
	}), nil
}

func (a *App) handleProtoBrowserProxyPreviewBatchCheckIPHealth(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyPreviewTestRequest(request.Payload)
	if err != nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInvalidPayload,
			Message: "BrowserProxyPreviewTestRequest 解码失败",
			Details: err.Error(),
		}
	}

	return protoipc.EncodeBrowserProxyIPHealthResultListResponse(protoipc.BrowserProxyIPHealthResultListResponse{
		Results: proxyIPHealthResultsToProto(a.BrowserProxyPreviewBatchCheckIPHealth(proxyPreviewTestInputsFromProto(input.Items), int(input.Concurrency))),
	}), nil
}

func (a *App) handleProtoBrowserProxySourcePolicyList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	items := a.BrowserProxySourcePolicyList()
	policies := make([]protoipc.BrowserProxySourcePolicy, 0, len(items))
	for _, item := range items {
		policies = append(policies, protoipc.BrowserProxySourcePolicy{SourceID: item.SourceID, ProbePolicyJSON: item.ProbePolicyJSON, FetchPolicyJSON: item.FetchPolicyJSON, UpdatedAt: item.UpdatedAt})
	}
	return protoipc.EncodeBrowserProxySourcePolicyListResponse(protoipc.BrowserProxySourcePolicyListResponse{Policies: policies}), nil
}

func (a *App) handleProtoBrowserProxySourcePolicySave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxySourcePolicySaveRequest(request.Payload)
	if err != nil {
		return nil, protoBrowserOperationError("资源检测策略格式无效", err)
	}
	saved, err := a.BrowserProxySourcePolicySave(BrowserProxySourcePolicy{SourceID: input.Policy.SourceID, ProbePolicyJSON: input.Policy.ProbePolicyJSON, FetchPolicyJSON: input.Policy.FetchPolicyJSON})
	if err != nil {
		return nil, protoBrowserOperationError("保存资源检测策略失败", err)
	}
	return protoipc.EncodeBrowserProxySourcePolicy(protoipc.BrowserProxySourcePolicy{SourceID: saved.SourceID, ProbePolicyJSON: saved.ProbePolicyJSON, FetchPolicyJSON: saved.FetchPolicyJSON, UpdatedAt: saved.UpdatedAt}), nil
}

func (a *App) decodeProtoSourceRequest(payload []byte) (protoipc.BrowserProxySourceRequest, *protoipc.RPCError) {
	input, err := protoipc.DecodeBrowserProxySourceRequest(payload)
	if err != nil {
		return input, protoBrowserOperationError("资源请求格式无效", err)
	}
	return input, nil
}

func (a *App) handleProtoBrowserProxySourcePolicyDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, rpcErr := a.decodeProtoSourceRequest(request.Payload)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := a.BrowserProxySourcePolicyDelete(input.SourceID); err != nil {
		return nil, protoBrowserOperationError("删除订阅及关联节点失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoBrowserProxySourceQuarantineList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, rpcErr := a.decodeProtoSourceRequest(request.Payload)
	if rpcErr != nil {
		return nil, rpcErr
	}
	stored := a.BrowserProxySourceQuarantineList(input.SourceID)
	items := make([]protoipc.BrowserProxySourceQuarantine, 0, len(stored))
	for _, item := range stored {
		items = append(items, protoipc.BrowserProxySourceQuarantine{SourceID: item.SourceID, NodeKey: item.NodeKey, ProxyName: item.ProxyName, ConfigHash: item.ConfigHash, Reason: item.Reason, FirstFailedAt: item.FirstFailedAt, LastFailedAt: item.LastFailedAt, RetryAfter: item.RetryAfter})
	}
	return protoipc.EncodeBrowserProxySourceQuarantineListResponse(protoipc.BrowserProxySourceQuarantineListResponse{Items: items}), nil
}

func (a *App) handleProtoBrowserProxySourceQuarantineRecover(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, rpcErr := a.decodeProtoSourceRequest(request.Payload)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := a.BrowserProxySourceQuarantineRecover(input.SourceID, input.NodeKey); err != nil {
		return nil, protoBrowserOperationError("恢复隔离节点失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoBrowserProxySourceQuarantineRetry(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, rpcErr := a.decodeProtoSourceRequest(request.Payload)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := a.BrowserProxySourceQuarantineRetry(input.SourceID, input.NodeKey); err != nil {
		return nil, protoBrowserOperationError("重试隔离节点失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoBrowserProxySourceRefresh(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, rpcErr := a.decodeProtoSourceRequest(request.Payload)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if err := a.BrowserProxySourceRefresh(input.SourceID); err != nil {
		return nil, protoBrowserOperationError("刷新订阅失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func maintenanceConfigToProto(item BrowserProxyMaintenanceConfig) protoipc.BrowserProxyMaintenanceConfig {
	return protoipc.BrowserProxyMaintenanceConfig{Enabled: item.Enabled, IntervalM: int32(item.IntervalM), AutoDelete: item.AutoDelete, UpdatedAt: item.UpdatedAt}
}

func (a *App) handleProtoBrowserProxyMaintenanceConfigGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	return protoipc.EncodeBrowserProxyMaintenanceConfig(maintenanceConfigToProto(a.BrowserProxyMaintenanceConfigGet())), nil
}

func (a *App) handleProtoBrowserProxyMaintenanceConfigSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeBrowserProxyMaintenanceConfigSaveRequest(request.Payload)
	if err != nil {
		return nil, protoBrowserOperationError("维护配置格式无效", err)
	}
	saved, err := a.BrowserProxyMaintenanceConfigSave(BrowserProxyMaintenanceConfig{Enabled: input.Config.Enabled, IntervalM: int(input.Config.IntervalM), AutoDelete: input.Config.AutoDelete})
	if err != nil {
		return nil, protoBrowserOperationError("保存维护配置失败", err)
	}
	return protoipc.EncodeBrowserProxyMaintenanceConfig(maintenanceConfigToProto(saved)), nil
}

func (a *App) handleProtoBrowserProxyMaintenanceRunOnce(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := a.BrowserProxyMaintenanceRunOnce(); err != nil {
		return nil, protoBrowserOperationError("启动统一维护失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func browserProxiesToProto(proxies []BrowserProxy) []protoipc.BrowserProxy {
	out := make([]protoipc.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		out = append(out, browserProxyToProto(item))
	}
	return out
}

func proxyPreviewTestInputsFromProto(items []protoipc.BrowserProxyPreviewTestInput) []ProxyPreviewTestInput {
	out := make([]ProxyPreviewTestInput, 0, len(items))
	for _, item := range items {
		out = append(out, ProxyPreviewTestInput{
			ProxyId: item.ProxyID, ProxyConfig: item.ProxyConfig, ProbePolicyJSON: item.ProbePolicyJSON,
		})
	}
	return out
}

func proxyTestResultsToProto(results []ProxyTestResult) []protoipc.BrowserProxyTestResult {
	out := make([]protoipc.BrowserProxyTestResult, 0, len(results))
	for _, item := range results {
		out = append(out, proxyTestResultToProto(item))
	}
	return out
}

func proxyTestResultToProto(item ProxyTestResult) protoipc.BrowserProxyTestResult {
	return protoipc.BrowserProxyTestResult{
		ProxyID:   item.ProxyId,
		OK:        item.Ok,
		LatencyMS: item.LatencyMs,
		Error:     item.Error,
		Status:    item.Status, ProbeMode: item.ProbeMode, ActualFrontProxyID: item.ActualFrontProxyId,
		FrontSelection: item.FrontSelection, FailureStage: item.FailureStage,
	}
}

func proxyIPHealthResultsToProto(results []ProxyIPHealthResult) []protoipc.BrowserProxyIPHealthResult {
	out := make([]protoipc.BrowserProxyIPHealthResult, 0, len(results))
	for _, item := range results {
		out = append(out, proxyIPHealthResultToProto(item))
	}
	return out
}

func proxyIPHealthResultToProto(item ProxyIPHealthResult) protoipc.BrowserProxyIPHealthResult {
	return protoipc.BrowserProxyIPHealthResult{
		ProxyID:        item.ProxyId,
		ProbeRunID:     item.ProbeRunID,
		OK:             item.Ok,
		Source:         item.Source,
		Error:          item.Error,
		IP:             item.IP,
		FraudScore:     item.FraudScore,
		IsResidential:  item.IsResidential,
		IsBroadcast:    item.IsBroadcast,
		Country:        item.Country,
		Region:         item.Region,
		City:           item.City,
		AsOrganization: item.AsOrganization,
		RawDataJSON:    rawDataToJSON(item.RawData),
		UpdatedAt:      item.UpdatedAt,
		Status:         item.Status, ProbeMode: item.ProbeMode, ActualFrontProxyID: item.ActualFrontProxyId,
		FrontSelection: item.FrontSelection, FailureStage: item.FailureStage,
	}
}

func rawDataToJSON(rawData map[string]interface{}) string {
	if rawData == nil {
		return "{}"
	}
	payload, err := json.Marshal(rawData)
	if err != nil {
		return "{}"
	}
	return string(payload)
}

func (a *App) emitProxyTestResultEvent(eventName string, result ProxyTestResult) {
	if a == nil {
		return
	}
	a.emitProtoEvent(eventName, protoipc.EncodeBrowserProxyTestResult(proxyTestResultToProto(result)))
}

func (a *App) emitProxyIPHealthResultEvent(eventName string, result ProxyIPHealthResult) {
	if a == nil {
		return
	}
	a.emitProtoEvent(eventName, protoipc.EncodeBrowserProxyIPHealthResult(proxyIPHealthResultToProto(result)))
}

func browserProxyToProto(item BrowserProxy) protoipc.BrowserProxy {
	return protoipc.BrowserProxy{
		ProxyID:                item.ProxyId,
		ProxyName:              item.ProxyName,
		ProxyConfig:            item.ProxyConfig,
		DNSServers:             item.DnsServers,
		GroupName:              item.GroupName,
		SortOrder:              int32(item.SortOrder),
		SourceID:               item.SourceID,
		SourceURL:              item.SourceURL,
		SourceDisplayName:      item.SourceDisplayName,
		SourceNamePrefix:       item.SourceNamePrefix,
		SourceFilterJSON:       item.SourceFilterJSON,
		SourceAutoRefresh:      item.SourceAutoRefresh,
		SourceRefreshIntervalM: int32(item.SourceRefreshIntervalM),
		SourceLastRefreshAt:    item.SourceLastRefreshAt,
		LastLatencyMS:          item.LastLatencyMs,
		LastTestOK:             item.LastTestOk,
		LastTestedAt:           item.LastTestedAt,
		LastIPHealthJSON:       item.LastIPHealthJSON,
		ProbePolicyJSON:        item.ProbePolicyJSON,
		LastProbeMetaJSON:      item.LastProbeMetaJSON,
		LaunchStatus:           item.LaunchStatus,
		LaunchCheckedAt:        item.LaunchCheckedAt,
		AllowAutoProbeFront:    item.AllowAutoProbeFront,
	}
}

func browserProxiesFromProto(proxies []protoipc.BrowserProxy) []BrowserProxy {
	out := make([]BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		out = append(out, BrowserProxy{
			ProxyId:                item.ProxyID,
			ProxyName:              item.ProxyName,
			ProxyConfig:            item.ProxyConfig,
			DnsServers:             item.DNSServers,
			GroupName:              item.GroupName,
			SortOrder:              int(item.SortOrder),
			SourceID:               item.SourceID,
			SourceURL:              item.SourceURL,
			SourceDisplayName:      item.SourceDisplayName,
			SourceNamePrefix:       item.SourceNamePrefix,
			SourceFilterJSON:       item.SourceFilterJSON,
			SourceAutoRefresh:      item.SourceAutoRefresh,
			SourceRefreshIntervalM: int(item.SourceRefreshIntervalM),
			SourceLastRefreshAt:    item.SourceLastRefreshAt,
			LastLatencyMs:          item.LastLatencyMS,
			LastTestOk:             item.LastTestOK,
			LastTestedAt:           item.LastTestedAt,
			LastIPHealthJSON:       item.LastIPHealthJSON,
			ProbePolicyJSON:        item.ProbePolicyJSON,
			LastProbeMetaJSON:      item.LastProbeMetaJSON,
			AllowAutoProbeFront:    item.AllowAutoProbeFront,
		})
	}
	return out
}

func browserProxyRoutesToProto(routes []BrowserProxyRoute) []protoipc.BrowserProxyRoute {
	out := make([]protoipc.BrowserProxyRoute, 0, len(routes))
	for _, route := range routes {
		out = append(out, browserProxyRouteToProto(route))
	}
	return out
}

func browserProxyRouteToProto(route BrowserProxyRoute) protoipc.BrowserProxyRoute {
	rulesJSON, err := json.Marshal(route.Rules)
	if err != nil {
		rulesJSON = []byte("[]")
	}
	chainJSON, err := json.Marshal(route.Chain)
	if err != nil {
		chainJSON = []byte("{}")
	}
	return protoipc.BrowserProxyRoute{
		RouteID:                route.RouteId,
		RouteName:              route.RouteName,
		Enabled:                route.Enabled,
		DefaultTargetType:      route.DefaultTargetType,
		DefaultProxyID:         route.DefaultProxyId,
		DefaultCountry:         route.DefaultCountry,
		DefaultFallbackCountry: route.DefaultFallbackCountry,
		Mode:                   route.Mode,
		ChainJSON:              string(chainJSON),
		RulesJSON:              string(rulesJSON),
		CreatedAt:              route.CreatedAt,
		UpdatedAt:              route.UpdatedAt,
	}
}

func browserProxyRoutesFromProto(routes []protoipc.BrowserProxyRoute) ([]BrowserProxyRoute, error) {
	out := make([]BrowserProxyRoute, 0, len(routes))
	for _, item := range routes {
		route := BrowserProxyRoute{
			RouteId:                item.RouteID,
			RouteName:              item.RouteName,
			Enabled:                item.Enabled,
			DefaultTargetType:      item.DefaultTargetType,
			DefaultProxyId:         item.DefaultProxyID,
			DefaultCountry:         item.DefaultCountry,
			DefaultFallbackCountry: item.DefaultFallbackCountry,
			Mode:                   item.Mode,
			CreatedAt:              item.CreatedAt,
			UpdatedAt:              item.UpdatedAt,
		}
		if strings.TrimSpace(item.ChainJSON) != "" {
			if err := json.Unmarshal([]byte(item.ChainJSON), &route.Chain); err != nil {
				return nil, err
			}
		}
		if strings.TrimSpace(item.RulesJSON) != "" {
			if err := json.Unmarshal([]byte(item.RulesJSON), &route.Rules); err != nil {
				return nil, err
			}
		}
		if route.Rules == nil {
			route.Rules = []BrowserProxyRouteRule{}
		}
		out = append(out, route)
	}
	return out, nil
}
