package backend

import (
	"context"
	"fmt"
	"strings"
)

// The persisted session carries mailbox identity and source node IDs only. Service
// credentials stay in the private cache and are restored from the run definition.
func (a *App) rpaDesignerRunEmailNode(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(node.Config["mode"], node.Config["action"], "generate")))
	if mode == "receive-code" || mode == "receive" || mode == "wait-code" || mode == "code" {
		if err := rpaDesignerRestoreLemonMailService(node, runCtx); err != nil {
			return nil, err
		}
	}
	output, err := a.rpaDesignerRunEmail(ctx, node.Config, runCtx)
	if err != nil || runCtx == nil || output["generated"] != true {
		return output, err
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if stringFromAny(session["provider"]) == "lemon-mail" {
		session["sourceNodeId"] = node.ID
		session["sourceWorkflowId"] = runCtx.WorkflowID
		if service := runCtx.EmailServiceSessions[stringFromAny(session["sessionKey"])]; service != nil {
			service["sourceNodeId"] = node.ID
			service["sourceWorkflowId"] = runCtx.WorkflowID
		}
	}
	return output, nil
}

func rpaDesignerRestoreLemonMailService(node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) error {
	if runCtx == nil {
		return nil
	}
	session, sessionKey, ok := rpaDesignerEmailSessionForReceive(runCtx, node.Config, rpaDesignerConfiguredEmailSessionKey(node.Config))
	if !ok {
		return nil // Keep the normal missing-mailbox diagnostic.
	}
	provider := strings.ToLower(firstNonEmptyString(session["provider"], node.Config["provider"], node.Config["service"]))
	if provider != "lemon-mail" && provider != "cloud-mail" {
		return nil
	}
	if service := runCtx.EmailServiceSessions[sessionKey]; rpaDesignerLemonMailServiceMatchesSession(service, session) {
		return nil
	}
	// A stale cache must not be used if the restored mailbox has a different identity.
	delete(runCtx.EmailServiceSessions, sessionKey)
	if runCtx.EmailWorkflowDefinition == nil {
		return nil // The receive handler explains the missing source configuration.
	}
	sourceID := strings.TrimSpace(stringFromAny(session["sourceNodeId"]))
	sourceWorkflowID := strings.TrimSpace(stringFromAny(session["sourceWorkflowId"]))
	if sourceWorkflowID != "" && sourceWorkflowID != runCtx.WorkflowID {
		return fmt.Errorf("Lemon Mail 邮箱会话来自其他工作流，请在原工作流中收码或重新运行生成邮箱节点")
	}
	definition := runCtx.EmailWorkflowDefinition
	upstream := rpaDesignerEmailUpstreamNodes(*definition, node.ID)
	variableName, _ := rpaDesignerEmailReceiveAddressVariable(node.Config, runCtx)
	var candidates []rpaDesignerWorkflowNode
	for _, candidate := range definition.Nodes {
		if candidate.Type != "email" || rpaDesignerConfigBool(candidate.Config, "disableBlock", false) {
			continue
		}
		if sourceID != "" {
			if candidate.ID != sourceID {
				continue
			}
		} else if !upstream[candidate.ID] {
			continue
		}
		config := rpaDesignerRenderConfigMapTemplates(candidate.Config, runCtx)
		mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["mode"], config["action"], "generate")))
		provider := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["provider"], config["service"])))
		if (mode != "generate" && mode != "create" && mode != "new") || (provider != "lemon-mail" && provider != "cloud-mail") {
			continue
		}
		key := rpaDesignerConfiguredEmailSessionKey(config)
		if key == "" {
			key = "default"
		}
		if key != sessionKey {
			continue
		}
		// All generators also write the emailAddress compatibility alias. Custom
		// variable names narrow legacy sessions to their actual producer.
		if sourceID == "" && variableName != "emailAddress" && variableName != strings.TrimSpace(firstNonEmptyString(config["emailVariableName"], "emailAddress")) {
			continue
		}
		candidate.Config = config
		candidates = append(candidates, candidate)
	}
	if len(candidates) == 0 {
		return fmt.Errorf("Lemon Mail 收码未找到前一个生成邮箱节点的服务配置；请检查邮箱变量名、会话键和生成节点，必要时重新运行生成邮箱节点")
	}
	if len(candidates) != 1 {
		return fmt.Errorf("Lemon Mail 旧邮箱会话对应多个生成邮箱节点，无法确定服务配置；请重新运行对应的生成邮箱节点后再收码")
	}
	service := rpaDesignerMergedLemonMailConfig(runCtx, candidates[0].Config)
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return fmt.Errorf("Lemon Mail 生成邮箱节点的服务配置无法恢复：%w", err)
	}
	// Never reuse an accountId in the node's configuration or create a new mailbox.
	service["accountId"] = session["accountId"]
	service["address"] = firstNonEmptyString(session["address"], session["email"])
	service["sourceNodeId"] = candidates[0].ID
	service["sourceWorkflowId"] = runCtx.WorkflowID
	if runCtx.EmailServiceSessions == nil {
		runCtx.EmailServiceSessions = map[string]map[string]interface{}{}
	}
	runCtx.EmailServiceSessions[sessionKey] = service
	session["sourceNodeId"] = candidates[0].ID
	session["sourceWorkflowId"] = runCtx.WorkflowID
	return nil
}

func rpaDesignerLemonMailServiceMatchesSession(service, session map[string]interface{}) bool {
	if len(service) == 0 {
		return false
	}
	for _, key := range []string{"accountId", "sourceNodeId", "sourceWorkflowId"} {
		if value := rpaDesignerLemonMailString(session[key]); value != "" && value != rpaDesignerLemonMailString(service[key]) {
			return false
		}
	}
	address := firstNonEmptyString(service["address"], service["email"])
	return address == "" || strings.EqualFold(address, firstNonEmptyString(session["address"], session["email"]))
}

func rpaDesignerEmailUpstreamNodes(definition rpaDesignerWorkflowDefinition, nodeID string) map[string]bool {
	incoming := map[string][]string{}
	for _, edge := range definition.Edges {
		incoming[edge.Target] = append(incoming[edge.Target], edge.Source)
	}
	visited := map[string]bool{nodeID: true}
	queue := []string{nodeID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, source := range incoming[current] {
			if !visited[source] {
				visited[source] = true
				queue = append(queue, source)
			}
		}
	}
	delete(visited, nodeID)
	return visited
}
