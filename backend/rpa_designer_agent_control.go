package backend

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Agent 运行时子级控制注册表：按 "runId:nodeId" 寻址一次进行中的接管/Agent 执行。
// 支持 pause / resume / cancel（仅终止 Agent，不终止整个工作流运行）。
type rpaDesignerAgentControl struct {
	mu     sync.Mutex
	paused bool
	cancel context.CancelFunc
}

func (c *rpaDesignerAgentControl) isPaused() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

func (c *rpaDesignerAgentControl) setPaused(paused bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.paused = paused
	c.mu.Unlock()
}

func (c *rpaDesignerAgentControl) terminate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.paused = false
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

var rpaDesignerAgentControls = struct {
	sync.Mutex
	controls map[string]*rpaDesignerAgentControl
}{controls: map[string]*rpaDesignerAgentControl{}}

func rpaDesignerAgentControlKey(runID, nodeID string) string {
	return strings.TrimSpace(runID) + ":" + strings.TrimSpace(nodeID)
}

func rpaDesignerRegisterAgentControl(runID, nodeID string, control *rpaDesignerAgentControl) {
	rpaDesignerAgentControls.Lock()
	rpaDesignerAgentControls.controls[rpaDesignerAgentControlKey(runID, nodeID)] = control
	rpaDesignerAgentControls.Unlock()
}

func rpaDesignerUnregisterAgentControl(runID, nodeID string) {
	rpaDesignerAgentControls.Lock()
	delete(rpaDesignerAgentControls.controls, rpaDesignerAgentControlKey(runID, nodeID))
	rpaDesignerAgentControls.Unlock()
}

// RpaDesignerAIAgentControlInput Agent 子级控制输入。action: pause | resume | cancel。
type RpaDesignerAIAgentControlInput struct {
	RunID  string `json:"runId"`
	NodeID string `json:"nodeId"`
	Action string `json:"action"`
}

// RpaDesignerAIAgentControl 对进行中的 AI 接管/Agent 节点执行子级控制。
// cancel 只终止 Agent 自身：运行按失败节点的既有语义收尾，不取消整个运行。
func (a *App) RpaDesignerAIAgentControl(input RpaDesignerAIAgentControlInput) (map[string]interface{}, error) {
	runID := strings.TrimSpace(input.RunID)
	nodeID := strings.TrimSpace(input.NodeID)
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if runID == "" || nodeID == "" {
		return nil, fmt.Errorf("运行 ID 与节点 ID 不能为空")
	}
	rpaDesignerAgentControls.Lock()
	control := rpaDesignerAgentControls.controls[rpaDesignerAgentControlKey(runID, nodeID)]
	rpaDesignerAgentControls.Unlock()
	if control == nil {
		return nil, fmt.Errorf("AI 接管不在运行中或已结束")
	}
	switch action {
	case "pause":
		control.setPaused(true)
	case "resume":
		control.setPaused(false)
	case "cancel":
		control.terminate()
	default:
		return nil, fmt.Errorf("未知控制动作: %s", action)
	}
	return map[string]interface{}{"ok": true, "action": action}, nil
}
