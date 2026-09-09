package backend

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RpaDesignerEmailReadiness 邮箱节点配置就绪检查结果。
//
// 这是后端的确定性检查：AI 创建的邮箱节点只有在这里 Ready 后才视为可运行，
// 账号池与 API 服务的凭据始终保存在用户配置里，不进入模型上下文。
type RpaDesignerEmailReadiness struct {
	Ready             bool     `json:"ready"`
	Mode              string   `json:"mode"`
	Provider          string   `json:"provider"`
	Missing           []string `json:"missing"`
	AvailableAccounts int      `json:"availableAccounts"`
	Summary           string   `json:"summary"`
}

type RpaDesignerEmailReadinessInput struct {
	WorkflowID     string `json:"workflowId"`
	NodeConfigJSON string `json:"nodeConfigJson"`
}

// RpaDesignerEmailReadiness 对外 IPC 入口：检查邮箱节点在当前工作流设置下的配置就绪状态。
func (a *App) RpaDesignerEmailReadiness(input RpaDesignerEmailReadinessInput) (*RpaDesignerEmailReadiness, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	config := map[string]any{}
	if strings.TrimSpace(input.NodeConfigJSON) != "" {
		if err := json.Unmarshal([]byte(input.NodeConfigJSON), &config); err != nil {
			return nil, fmt.Errorf("邮箱节点配置 JSON 解析失败: %w", err)
		}
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.GetDesignerSettings(workflowID)
	if err != nil {
		return nil, err
	}
	settings := map[string]interface{}{}
	if strings.TrimSpace(record.SettingsJSON) != "" {
		_ = json.Unmarshal([]byte(record.SettingsJSON), &settings)
	}
	readiness := rpaDesignerEmailReadinessFromSettings(config, normalizeRpaDesignerSettings(settings))
	return &readiness, nil
}

// rpaDesignerEmailReadinessFromSettings 纯函数：基于节点配置与已归一化的工作流设置做就绪判定。
func rpaDesignerEmailReadinessFromSettings(config map[string]any, settings map[string]any) RpaDesignerEmailReadiness {
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["mode"], config["action"])))
	switch mode {
	case "generate", "create", "new", "":
		mode = "generate"
	case "receive-code", "receive", "wait-code", "code":
		mode = "receive-code"
	default:
		return RpaDesignerEmailReadiness{
			Mode: mode, Provider: rpaDesignerEmailReadinessProvider(config),
			Missing: []string{fmt.Sprintf("未知的邮箱节点动作: %s", mode)}, Summary: "邮箱节点动作无效",
		}
	}
	provider := rpaDesignerEmailReadinessProvider(config)

	missing := []string{}
	availableAccounts := 0
	if rpaDesignerEmailReadinessProviderUsesPool(provider, mode) {
		available := rpaDesignerEmailReadinessAvailablePoolAccounts(config, settings)
		availableAccounts = len(available)
		if availableAccounts == 0 {
			missing = append(missing, "邮箱账号池没有已启用的邮箱账号（请在 Designer 设置 → 邮箱账号池中添加）")
		} else if selected := strings.TrimSpace(firstNonEmptyString(config["accountEmail"], config["accountId"], config["selectedAccount"], config["selectedAccountEmail"], config["mailboxEmail"])); selected != "" {
			matched := false
			for _, account := range available {
				if rpaDesignerEmailAccountMatchesSelector(account, selected) {
					matched = true
					break
				}
			}
			if !matched {
				missing = append(missing, fmt.Sprintf("邮箱账号池中未找到指定账号: %s", selected))
			}
		}
	}
	// API 服务的 baseUrl/凭据校验交给运行时（rpaDesignerCloudflareTempEmailValidate），
	// 因为节点配置可以内联自定义 endpoint，静态检查无法覆盖全部合法形态。
	// Lemon Mail 是当前登录账号的服务，静态检查统一验证 loginEmail/loginPassword；
	// 管理员和普通用户不再区分，也不创建独立用户邮箱。
	if provider == "lemon-mail" || provider == "cloud-mail" {
		lemonService := map[string]any{}
		if text := strings.TrimSpace(stringFromAny(settings["lemonMailJson"])); text != "" && text != "{}" {
			lemonService = rpaDesignerEmailAPIConfigFromAny(text)
		}
		if nodeText := strings.TrimSpace(stringFromAny(config["lemonMailJson"])); nodeText != "" {
			for key, value := range rpaDesignerEmailAPIConfigFromAny(nodeText) {
				if value != nil {
					lemonService[key] = value
				}
			}
		}
		if err := rpaDesignerLemonMailValidate(lemonService); err != nil {
			missing = append(missing, fmt.Sprintf("Lemon Mail 服务配置不完整：%v（请在 Designer 设置 → Lemon Mail 服务中填写）", err))
		}
	}
	if mode == "generate" && (provider == "" || provider == "auto" || provider == "outlook-pool" || provider == "hotmail" || provider == "outlook") {
		if provider == "" || provider == "auto" {
			provider = "outlook-pool"
		}
	}
	readiness := RpaDesignerEmailReadiness{
		Mode: mode, Provider: provider, Missing: missing,
		AvailableAccounts: availableAccounts,
	}
	readiness.Ready = len(missing) == 0
	if readiness.Ready {
		readiness.Summary = "邮箱节点配置就绪"
	} else {
		readiness.Summary = "待用户配置：" + strings.Join(missing, "；")
	}
	return readiness
}

func rpaDesignerEmailReadinessProvider(config map[string]any) string {
	return strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["provider"], config["service"])))
}

// rpaDesignerEmailReadinessProviderUsesPool 收码节点的 provider 由运行时会话决定，
// 因此只有显式声明账号池 provider 时才做静态 pool 检查，避免误挡 API 会话流程。
func rpaDesignerEmailReadinessProviderUsesPool(provider, mode string) bool {
	switch provider {
	case "outlook-pool", "hotmail", "outlook":
		return true
	case "":
		return mode == "generate"
	default:
		return false
	}
}

// rpaDesignerEmailReadinessAvailablePoolAccounts 账号池可用账号：节点内联池优先，
// 其次工作流设置中的账号池；两者都只统计已启用且带邮箱地址的账号。
func rpaDesignerEmailReadinessAvailablePoolAccounts(config map[string]any, settings map[string]any) []map[string]any {
	for _, key := range []string{"accounts", "accountPool", "emailAccountPool", "emailAccounts", "accountsJson", "accountPoolJson"} {
		if accounts := rpaDesignerEmailReadinessEnabledAccounts(rpaDesignerEmailAccountsFromAny(config[key])); len(accounts) > 0 {
			return accounts
		}
	}
	return rpaDesignerEmailReadinessEnabledAccounts(rpaDesignerEmailAccountsFromAny(settings["emailAccountPoolJson"]))
}

func rpaDesignerEmailReadinessEnabledAccounts(accounts []map[string]any) []map[string]any {
	enabled := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		if rpaDesignerConfigBool(account, "disabled", false) || !rpaDesignerConfigBool(account, "enabled", true) {
			continue
		}
		if strings.TrimSpace(firstNonEmptyString(account["email"], account["address"], account["username"])) == "" {
			continue
		}
		enabled = append(enabled, account)
	}
	return enabled
}
