package backend

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"time"
)

var smsOutputNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func rpaDesignerSMSCredential(runCtx *rpaDesignerRunContext, ref string) (string, error) {
	if runCtx == nil || strings.TrimSpace(ref) == "" {
		return "", smsError("sms_invalid_credentials", "请配置受保护凭据引用")
	}
	value := anyMapFromAny(runCtx.Variables["__credentials"])[ref]
	key, ok := value.(string)
	if !ok {
		key, _ = anyMapFromAny(value)["apiKey"].(string)
	}
	key = strings.TrimSpace(key)
	lower := strings.ToLower(key)
	if key == "" || strings.ContainsAny(key, "\r\n") || strings.Contains(lower, "redacted") || strings.Contains(lower, "protected") || strings.Contains(key, "***") || strings.ContainsAny(key, "<>•") {
		return "", smsError("sms_invalid_credentials", "受保护凭据不存在、为空或已脱敏，请在存储面板配置 API Key")
	}
	return key, nil
}

func rpaDesignerSMSCredentialForProvider(runCtx *rpaDesignerRunContext, ref, provider string) (string, error) {
	key, err := rpaDesignerSMSCredential(runCtx, ref)
	if err != nil {
		return "", err
	}
	tag := smsCredentialFamily(smsScalarString(anyMapFromAny(anyMapFromAny(runCtx.Variables["__credentials"])[ref])["provider"]))
	switch tag {
	case "hero-sms", "smsotps", "smspool", "grizzly":
		if tag != smsCredentialFamily(provider) {
			return "", smsError("sms_invalid_credentials", "此凭据属于其他服务商，请重新选择或添加凭据")
		}
	}
	return key, nil
}

func (a *App) rpaDesignerRunSMSVerification(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]any, error) {
	return rpaDesignerRunSMSVerificationWithClient(ctx, node, runCtx, nil)
}
func rpaDesignerRunSMSVerificationWithClient(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, httpClient *http.Client) (map[string]any, error) {
	if runCtx == nil {
		return nil, smsError("config", "短信节点缺少运行上下文")
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]any{}
	}
	// Never render credentials through the general template engine.
	for key, value := range node.Config {
		switch strings.ToLower(key) {
		case "apikey", "api_key", "token", "key", "authorization":
			return nil, smsError("sms_invalid_credentials", "短信节点仅允许凭据引用，不能保存明文 API Key")
		}
		if strings.Contains(strings.ToLower(stringFromAny(value)), "__credentials") {
			return nil, smsError("sms_invalid_credentials", "短信节点不能通过模板读取凭据")
		}
	}
	config := rpaDesignerRenderConfigMapTemplates(node.Config, runCtx)
	mode := rpaDesignerConfigString(config, "mode", "acquire-number")
	switch mode {
	case "acquire-number", "receive-code", "resend-code", "finish", "cancel", "get-offers", "get-balance", "get-countries", "get-services":
	default:
		return nil, smsError("config", "未知的短信节点动作")
	}
	for key, fallback := range map[string]string{"phoneVariableName": "phoneNumber", "codeVariableName": "smsCode", "activationIdVariableName": "activationId", "resultVariableName": "smsResult"} {
		name := strings.TrimSpace(rpaDesignerConfigString(config, key, fallback))
		if name == "" {
			name = fallback
		}
		if !smsOutputNamePattern.MatchString(name) {
			return nil, smsError("config", "短信输出变量名必须以英文字母开头，且仅含字母、数字或下划线")
		}
		config[key] = name
	}
	if config["phoneVariableName"] == config["codeVariableName"] || config["phoneVariableName"] == config["activationIdVariableName"] || config["codeVariableName"] == config["activationIdVariableName"] {
		return nil, smsError("config", "短信输出变量名不能重复")
	}
	provider := rpaDesignerConfigString(config, "provider", "hero-sms")
	ref := strings.TrimSpace(stringFromAny(config["credentialRef"]))
	var session map[string]any
	diagnostic := mode == "get-offers" || mode == "get-balance" || mode == "get-countries" || mode == "get-services"
	if mode != "acquire-number" && !diagnostic {
		var err error
		session, err = rpaDesignerSMSSessionForNode(runCtx, node.ID, config, mode)
		if err != nil {
			return nil, err
		}
		session["selectedNodeId"] = node.ID
		session["selectedRunId"] = runCtx.RunID
		provider = stringFromAny(session["provider"])
		ref = firstNonEmptyString(session["credentialRef"], ref)
	}
	var key string
	var err error
	if !smsPublicDirectory(provider, mode) {
		key, err = rpaDesignerSMSCredentialForProvider(runCtx, ref, provider)
		if err != nil {
			return nil, err
		}
	}
	for _, value := range config {
		if text := smsScalarString(value); key != "" && text != "" && strings.Contains(text, key) {
			return nil, smsError("sms_invalid_credentials", "凭据不能出现在普通节点字段或变量模板中")
		}
	}
	client, err := newRpaDesignerSMSProvider(provider, key, httpClient)
	if err != nil {
		return nil, err
	}
	if diagnostic {
		output, queryErr := client.diagnostic(ctx, mode, config)
		if queryErr != nil {
			return nil, queryErr
		}
		output["variable:"+stringFromAny(config["resultVariableName"])] = output["result"]
		return output, nil
	}
	if mode == "acquire-number" {
		sessionKey := strings.TrimSpace(stringFromAny(config["sessionKey"]))
		if sessionKey == "" {
			sessionKey = node.ID
		}
		if sessionKey == "" {
			return nil, smsError("config", "获取手机号节点必须具有节点 ID 或会话 Key")
		}
		sessions := anyMapFromAny(runCtx.Variables["__smsSessions"])
		if previous := anyMapFromAny(sessions[sessionKey]); len(previous) > 0 && !smsSessionTerminal(previous) {
			return nil, smsError("sms_session_conflict", "此会话已有未结束或结果未知的激活，请先核对并完成或取消，不能重复购买")
		}
		session = map[string]any{"sessionKey": sessionKey, "sourceNodeId": node.ID, "sourceWorkflowId": runCtx.WorkflowID, "runId": runCtx.RunID, "provider": provider, "credentialRef": ref, "service": stringFromAny(config["service"]), "country": stringFromAny(config["country"]), "operator": stringFromAny(config["operator"]), "createdAt": time.Now().UTC().Format(time.RFC3339Nano), "status": "unknown", "acquired": true}
		session["selectedNodeId"] = node.ID
		session["selectedRunId"] = runCtx.RunID
		if previous := anyMapFromAny(sessions[sessionKey]); len(previous) > 0 {
			session["outputBindings"] = cloneAnyMap(anyMapFromAny(previous["outputBindings"]))
		}
		activation, acquireErr := client.acquire(ctx, config)
		if acquireErr != nil {
			if rpaDesignerFailureCode(acquireErr) == "sms_order_outcome_unknown" {
				rpaDesignerSMSStoreSession(runCtx, session)
				return rpaDesignerSMSSessionOutput(config, runCtx, session, false), acquireErr
			}
			return nil, acquireErr
		}
		session["activationId"] = activation.ID
		session["phoneNumber"] = activation.Phone
		session["price"] = activation.Price
		if provider == "smspool" {
			session["pool"] = firstNonEmptyString(activation.Pool, config["pool"])
		}
		session["status"] = "active"
		session["phoneVariableName"] = config["phoneVariableName"]
		session["codeVariableName"] = config["codeVariableName"]
		session["activationIdVariableName"] = config["activationIdVariableName"]
		rpaDesignerSMSStoreSession(runCtx, session)
		return rpaDesignerSMSSessionOutput(config, runCtx, session, true), nil
	}
	switch mode {
	case "receive-code":
		err = rpaDesignerSMSPoll(ctx, client, config, runCtx, session)
	case "resend-code":
		if !rpaDesignerConfigBool(config, "allowResend", true) {
			return nil, smsError("sms_capability_not_supported", "此节点已关闭请求重发")
		}
		if !client.capabilities().Resend {
			return nil, client.failure(mode, "sms_capability_not_supported", "服务商不支持请求重发", 0)
		}
		var nextActivationID string
		nextActivationID, err = client.resend(ctx, stringFromAny(session["activationId"]))
		if err == nil {
			session["previousCodeActivationId"] = session["activationId"]
			if nextActivationID != "" && nextActivationID != stringFromAny(session["activationId"]) {
				session["previousActivationId"] = session["activationId"]
				session["activationId"] = nextActivationID
			}
			session["previousCode"] = session["code"]
			delete(session, "code")
			delete(session, "codeReceivedAt")
			delete(session, "codeInputCompletedAt")
			session["status"] = "waiting_code"
		}
	case "cancel":
		err = client.mutate(ctx, mode, stringFromAny(session["activationId"]))
		if err == nil {
			session["status"] = "cancelled"
			session["cancelledAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		} else {
			session["status"] = "unknown"
			err = client.failure(mode, "sms_cancel_failed", "取消激活未确认，请在供应商控制台核对", 0)
		}
	case "finish":
		finishMode := rpaDesignerConfigString(config, "finishMode", "auto")
		if finishMode != "auto" && finishMode != "provider" && finishMode != "local" {
			return nil, smsError("config", "未知的完成模式")
		}
		remote := finishMode != "local" && client.capabilities().Finish
		if finishMode == "provider" && !remote {
			if !client.capabilities().FinishConfirmation {
				return nil, client.failure(mode, "sms_capability_not_supported", "服务商不支持远端完成，可显式选择本地完成", 0)
			}
			complete, checkErr := client.confirmFinished(ctx, stringFromAny(session["activationId"]))
			if checkErr != nil {
				return nil, checkErr
			}
			if !complete {
				return nil, client.failure(mode, "sms_capability_not_supported", "服务商未提供强制完成接口，且当前订单尚未在远端完成；可选择本地完成", 0)
			}
			session["status"] = "finished"
			session["completedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
			session["providerFinished"] = true
			session["providerFinishMethod"] = "status-confirmation"
			return rpaDesignerSMSSessionOutput(config, runCtx, session, true), nil
		}
		if remote {
			err = client.mutate(ctx, mode, stringFromAny(session["activationId"]))
		}
		if err == nil {
			session["status"] = "finished"
			session["completedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
			session["providerFinished"] = remote
		}
	}
	if err != nil && (mode == "finish" || mode == "resend-code") {
		session["status"] = "unknown"
	}
	rpaDesignerSMSStoreSession(runCtx, session)
	return rpaDesignerSMSSessionOutput(config, runCtx, session, err == nil), err
}

func rpaDesignerSMSPoll(ctx context.Context, client *rpaDesignerSMSProvider, config map[string]any, runCtx *rpaDesignerRunContext, session map[string]any) error {
	timeout := min(max(rpaDesignerConfigInt(config, "timeoutMs", 120000), 1), 1800000)
	interval := min(max(rpaDesignerConfigInt(config, "pollIntervalMs", 5000), 500), 60000)
	pollCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()
	session["status"] = "waiting_code"
	rpaDesignerSMSStoreSession(runCtx, session)
	for {
		verification, err := client.poll(pollCtx, stringFromAny(session["activationId"]))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pollCtx.Err() != nil {
			break
		}
		if err == nil {
			if verification.Status == "cancelled" {
				session["status"] = "cancelled"
				session["cancelledAt"] = time.Now().UTC().Format(time.RFC3339Nano)
				return smsError("sms_activation_not_found", "此激活已被服务商取消")
			}
			previousCodeBelongsToCurrent := firstNonEmptyString(session["previousCodeActivationId"], session["activationId"]) == stringFromAny(session["activationId"])
			if verification.Code != "" && (!previousCodeBelongsToCurrent || verification.Code != stringFromAny(session["previousCode"])) {
				now := time.Now().UTC().Format(time.RFC3339Nano)
				session["code"] = verification.Code
				session["status"] = "code_received"
				session["codeReceivedAt"] = now
				session["receivedAt"] = firstNonEmptyString(verification.ReceivedAt, now)
				return nil
			}
		} else {
			var failure *rpaDesignerSMSError
			if !errors.As(err, &failure) || (!failure.Temporary && failure.Code != "sms_rate_limited") {
				return err
			}
		}
		if err := rpaDesignerSleep(pollCtx, interval); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			break
		}
	}
	if rpaDesignerConfigBool(config, "autoCancelOnTimeout", false) {
		if err := client.mutate(ctx, "cancel", stringFromAny(session["activationId"])); err != nil {
			session["status"] = "unknown"
			return client.failure("cancel", "sms_cancel_failed", "收码超时，取消激活未确认，请在供应商控制台核对", 0)
		}
		session["status"] = "cancelled"
		session["cancelledAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	return smsError("sms_poll_timeout", "等待短信验证码超时；未自动重新购买号码")
}

func smsSessionTerminal(session map[string]any) bool {
	status := stringFromAny(session["status"])
	return status == "finished" || status == "cancelled"
}
func smsSessionAllows(session map[string]any, mode string) bool {
	status := stringFromAny(session["status"])
	if smsSessionTerminal(session) {
		return false
	}
	if status == "unknown" {
		return mode == "cancel" || mode == "finish"
	}
	return status == "active" || status == "waiting_code" || status == "code_received" || status == "code_input_completed"
}
func rpaDesignerSMSUpstreamDistances(definition *rpaDesignerWorkflowDefinition, nodeID string) map[string]int {
	distances := map[string]int{}
	if definition == nil || nodeID == "" {
		return distances
	}
	incoming := map[string][]string{}
	for _, edge := range definition.Edges {
		incoming[edge.Target] = append(incoming[edge.Target], edge.Source)
	}
	queue := []string{nodeID}
	visited := map[string]bool{nodeID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, source := range incoming[current] {
			if visited[source] {
				continue
			}
			visited[source] = true
			distances[source] = distances[current] + 1
			queue = append(queue, source)
		}
	}
	return distances
}
func rpaDesignerSMSSessionForNode(runCtx *rpaDesignerRunContext, nodeID string, config map[string]any, mode string) (map[string]any, error) {
	if runCtx == nil {
		return nil, smsError("sms_session_not_found", "找不到手机验证码会话，请先执行获取手机号节点")
	}
	sessions := anyMapFromAny(runCtx.Variables["__smsSessions"])
	activationID := strings.TrimSpace(stringFromAny(config["activationId"]))
	sessionKey := strings.TrimSpace(stringFromAny(config["sessionKey"]))
	validate := func(session map[string]any) (map[string]any, error) {
		if stringFromAny(session["sourceWorkflowId"]) != runCtx.WorkflowID {
			return nil, smsError("sms_session_conflict", "不能使用其他工作流的手机验证码会话")
		}
		if !smsSessionAllows(session, mode) {
			return nil, smsError("sms_session_conflict", "手机验证码会话状态不允许此动作，请核对激活状态")
		}
		if !smsActivationIDPattern.MatchString(stringFromAny(session["activationId"])) {
			return nil, smsError("sms_order_outcome_unknown", "此会话没有已确认的激活 ID，请先到供应商控制台核对并显式指定激活 ID")
		}
		return rpaDesignerDeepCloneMap(session), nil
	}
	if activationID != "" {
		if !smsActivationIDPattern.MatchString(activationID) {
			return nil, smsError("config", "激活 ID 格式无效")
		}
		var match map[string]any
		for _, raw := range sessions {
			candidate := anyMapFromAny(raw)
			if stringFromAny(candidate["activationId"]) == activationID {
				if match != nil {
					return nil, smsError("sms_session_ambiguous", "激活 ID 对应多个会话，请检查会话配置")
				}
				match = candidate
			}
		}
		if match != nil {
			return validate(match)
		}
		if sessionKey == "" {
			sessionKey = "explicit:" + activationID
		}
		if old := anyMapFromAny(sessions[sessionKey]); len(old) > 0 && !smsSessionTerminal(old) {
			// Permit user reconciliation of an unknown purchase only with an explicit ID.
			if stringFromAny(old["sourceWorkflowId"]) != runCtx.WorkflowID || stringFromAny(old["status"]) != "unknown" || stringFromAny(old["activationId"]) != "" {
				return nil, smsError("sms_session_conflict", "会话 Key 已对应其他激活")
			}
		}
		return map[string]any{"sessionKey": sessionKey, "activationId": activationID, "provider": rpaDesignerConfigString(config, "provider", "hero-sms"), "credentialRef": stringFromAny(config["credentialRef"]), "sourceWorkflowId": runCtx.WorkflowID, "runId": runCtx.RunID, "status": "active", "acquired": false}, nil
	}
	if sessionKey != "" {
		if candidate := anyMapFromAny(sessions[sessionKey]); len(candidate) > 0 {
			return validate(candidate)
		}
		return nil, smsError("sms_session_not_found", "找不到指定的手机验证码会话 Key，请先执行获取手机号节点")
	}
	if inherit := rpaDesignerConfigString(config, "inheritMode", "auto-upstream"); inherit != "auto-upstream" {
		return nil, smsError("config", "请为所选会话来源填写会话 Key 或激活 ID")
	}
	distances := rpaDesignerSMSUpstreamDistances(runCtx.SMSWorkflowDefinition, nodeID)
	var match map[string]any
	minimum := int(^uint(0) >> 1)
	ambiguous := false
	for _, raw := range sessions {
		candidate := anyMapFromAny(raw)
		distance, upstream := distances[stringFromAny(candidate["sourceNodeId"])]
		createdThisRun := stringFromAny(candidate["runId"]) == runCtx.RunID && boolFromAny(candidate["acquired"])
		if mode == "forms" && stringFromAny(candidate["selectedRunId"]) == runCtx.RunID {
			if selectedDistance, selectedUpstream := distances[stringFromAny(candidate["selectedNodeId"])]; selectedUpstream {
				if !upstream || selectedDistance < distance {
					distance = selectedDistance
				}
				upstream = true
				createdThisRun = true // An explicit activation was selected by an upstream SMS node.
			}
		}
		if !upstream || stringFromAny(candidate["sourceWorkflowId"]) != runCtx.WorkflowID || !createdThisRun || !smsSessionAllows(candidate, mode) {
			continue
		}
		if distance < minimum {
			minimum = distance
			match = candidate
			ambiguous = false
		} else if distance == minimum {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, smsError("sms_session_ambiguous", "存在多个最近上游手机验证码会话，请显式指定会话 Key 或激活 ID")
	}
	if match == nil {
		return nil, smsError("sms_session_not_found", "未找到本次运行的上游手机验证码会话，请先执行获取手机号节点，或显式指定会话 Key")
	}
	return validate(match)
}

func rpaDesignerSMSStoreSession(runCtx *rpaDesignerRunContext, session map[string]any) {
	session["revision"] = intFromAnyWithDefault(session["revision"], 0) + 1
	sessions := cloneAnyMap(anyMapFromAny(runCtx.Variables["__smsSessions"]))
	key := stringFromAny(session["sessionKey"])
	sessions[key] = rpaDesignerDeepCloneMap(session)
	runCtx.Variables["__smsSessions"] = sessions
	runCtx.Variables["__lastSmsSession"] = rpaDesignerDeepCloneMap(session)
	runCtx.Variables["__lastSmsSessionKey"] = key
}
func rpaDesignerSMSSessionOutput(config map[string]any, runCtx *rpaDesignerRunContext, session map[string]any, ok bool) map[string]any {
	bindings := cloneAnyMap(anyMapFromAny(session["outputBindings"]))
	for field, nameKey := range map[string]string{"phoneNumber": "phoneVariableName", "code": "codeVariableName", "activationId": "activationIdVariableName"} {
		if name := stringFromAny(config[nameKey]); name != "" {
			bindings[name] = field
		}
		if original := stringFromAny(session[nameKey]); original != "" {
			bindings[original] = field
		}
	}
	session["outputBindings"] = bindings
	rpaDesignerSMSStoreSession(runCtx, session)
	output := map[string]any{"ok": ok, "provider": session["provider"], "sessionKey": session["sessionKey"], "status": session["status"], "credentialConfigured": true,
		"variable:__smsSessions":    rpaDesignerDeepCloneMap(anyMapFromAny(runCtx.Variables["__smsSessions"])),
		"variable:__lastSmsSession": rpaDesignerDeepCloneMap(session), "variable:__lastSmsSessionKey": session["sessionKey"]}
	for name, field := range bindings {
		if !smsValidOutputBinding(name, stringFromAny(field)) {
			continue
		}
		// Old aliases follow the same activation, including clearing old OTPs
		// on resend or when the user explicitly reuses a finished session key.
		output["variable:"+name] = stringFromAny(session[stringFromAny(field)])
	}
	if finished, exists := session["providerFinished"]; exists {
		output["providerFinished"] = finished
		if method, exists := session["providerFinishMethod"]; exists {
			output["providerFinishMethod"] = method
		}
	}
	return output
}

// Generic branch scalars may contain an older copy of the same OTP. Restore
// aliases from merged sessions; shared names across different sessions are
// cleared until an explicit SMS node selects a session and writes them again.
func rpaDesignerSMSRefreshMergedVariables(variables map[string]any) {
	owners := map[string]string{}
	values := map[string]any{}
	for sessionKey, raw := range anyMapFromAny(variables["__smsSessions"]) {
		session := anyMapFromAny(raw)
		for name, field := range anyMapFromAny(session["outputBindings"]) {
			if !smsValidOutputBinding(name, stringFromAny(field)) {
				continue
			}
			if owner, exists := owners[name]; exists && owner != sessionKey {
				owners[name] = ""
				values[name] = ""
				continue
			}
			owners[name] = sessionKey
			values[name] = stringFromAny(session[stringFromAny(field)])
		}
	}
	for name, value := range values {
		variables[name] = value
	}
}

func rpaDesignerSMSMergeSessions(dst, src map[string]any) error {
	merged := rpaDesignerDeepCloneMap(anyMapFromAny(dst["__smsSessions"]))
	for key, raw := range anyMapFromAny(src["__smsSessions"]) {
		incoming := anyMapFromAny(raw)
		previous := anyMapFromAny(merged[key])
		if len(previous) > 0 {
			if previous["activationId"] != incoming["activationId"] || previous["sourceWorkflowId"] != incoming["sourceWorkflowId"] || previous["provider"] != incoming["provider"] {
				return smsError("sms_session_conflict", "并行分支的同一会话 Key 对应不同激活，无法合并")
			}
			if smsSessionTerminal(previous) && smsSessionTerminal(incoming) && previous["status"] != incoming["status"] {
				return smsError("sms_session_conflict", "并行分支对同一激活执行了冲突的状态变更")
			}
			previousRevision := intFromAnyWithDefault(previous["revision"], 0)
			incomingRevision := intFromAnyWithDefault(incoming["revision"], 0)
			if previousRevision > incomingRevision {
				continue
			}
			if previousRevision == incomingRevision && !reflect.DeepEqual(previous, incoming) {
				return smsError("sms_session_conflict", "并行分支对同一激活产生不同更新，请将其生命周期动作按顺序连接")
			}
		}
		merged[key] = rpaDesignerDeepCloneMap(incoming)
	}
	dst["__smsSessions"] = merged
	// A join has no unique 'last' session; automatic selection always uses the graph.
	delete(dst, "__lastSmsSession")
	delete(dst, "__lastSmsSessionKey")
	return nil
}

func rpaDesignerSMSResolveForm(config map[string]any, runCtx *rpaDesignerRunContext) map[string]any {
	nodeID := ""
	if runCtx != nil {
		nodeID = runCtx.CurrentNodeID
	}
	session, err := rpaDesignerSMSSessionForNode(runCtx, nodeID, map[string]any{"sessionKey": config["smsSessionKey"]}, "forms")
	if err != nil {
		config["__resolveError"] = err.Error()
		return config
	}
	field := "phoneNumber"
	if config["valueSource"] == "sms-code" {
		field = "code"
	}
	value := stringFromAny(session[field])
	if value == "" {
		config["__resolveError"] = "手机验证码会话缺少手机号或验证码，请先成功执行对应的获取或接收节点"
		return config
	}
	config["value"] = value
	config["__smsResolvedSessionKey"] = session["sessionKey"]
	return config
}
func rpaDesignerCompleteSMSCodeInput(runCtx *rpaDesignerRunContext, config map[string]any) map[string]any {
	if runCtx == nil || config["valueSource"] != "sms-code" || rpaDesignerConfigBool(config, "getValue", false) {
		return nil
	}
	key := firstNonEmptyString(config["__smsResolvedSessionKey"], config["smsSessionKey"])
	session := rpaDesignerDeepCloneMap(anyMapFromAny(anyMapFromAny(runCtx.Variables["__smsSessions"])[key]))
	if len(session) == 0 || stringFromAny(session["code"]) == "" || stringFromAny(session["sourceWorkflowId"]) != runCtx.WorkflowID || smsSessionTerminal(session) {
		return nil
	}
	session["status"] = "code_input_completed"
	session["codeInputCompletedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	rpaDesignerSMSStoreSession(runCtx, session)
	return map[string]any{"smsStatus": "code_input_completed", "smsSessionKey": key}
}

func smsValidOutputBinding(name, field string) bool {
	return smsOutputNamePattern.MatchString(name) && (field == "phoneNumber" || field == "code" || field == "activationId")
}
