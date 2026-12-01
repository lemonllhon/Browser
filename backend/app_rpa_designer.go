package backend

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

type RpaDesignerSessionStartInput struct {
	ProfileID string `json:"profileId"`
	TargetURL string `json:"targetUrl"`
}

type RpaDesignerProfileInput struct {
	ProfileID       string `json:"profileId"`
	SelectorMode    string `json:"selectorMode,omitempty"`
	SelectorContext string `json:"selectorContext,omitempty"`
}

type RpaDesignerRunInput struct {
	ProfileID              string `json:"profileId"`
	WorkflowID             string `json:"workflowId"`
	TargetURL              string `json:"targetUrl"`
	DefinitionJSON         string `json:"definitionJson"`
	StartNodeID            string `json:"startNodeId"`
	RunMode                string `json:"runMode"`
	RunID                  string `json:"runId"`
	ResumeContextJSON      string `json:"resumeContextJson"`
	TrialPermitID          string `json:"trialPermitId,omitempty"`
	RepairCheckpointID     string `json:"repairCheckpointId,omitempty"`
	RepairCheckpointDigest string `json:"repairCheckpointDigest,omitempty"`
	RepairStateDigest      string `json:"repairStateDigest,omitempty"`
	// SettingsOverrideJSON 计划/任务级运行设置覆盖（JSON 对象）。当前仅允许
	// aiTakeoverOnFailure / aiTakeoverMaxSteps / aiTakeoverTimeoutMs 三个键，
	// 在授权快照生成之后应用，不影响快照 digest 校验。
	SettingsOverrideJSON string `json:"settingsOverrideJson,omitempty"`
}

type RpaDesignerRunCancelInput struct {
	RunID string `json:"runId"`
}

type RpaDesignerRunHistoryInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
	Status     string `json:"status"`
	Keyword    string `json:"keyword"`
	Before     string `json:"before"`
}

type RpaDesignerRunIDInput struct {
	RunID string `json:"runId"`
}

type RpaDesignerRunHistoryPruneInput struct {
	WorkflowID string `json:"workflowId"`
	Keep       int    `json:"keep"`
	Status     string `json:"status"`
	Before     string `json:"before"`
	Keyword    string `json:"keyword"`
}

type RpaDesignerStorageSnapshotInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerStorageSnapshotSaveInput struct {
	WorkflowID string                 `json:"workflowId"`
	Storage    map[string]interface{} `json:"storage"`
	Source     string                 `json:"source"`
}

type RpaDesignerStorageVersionListInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
}

type RpaDesignerStorageVersionRestoreInput struct {
	WorkflowID string `json:"workflowId"`
	VersionID  string `json:"versionId"`
}

type RpaDesignerStorageVersionPruneInput struct {
	WorkflowID string `json:"workflowId"`
	Keep       int    `json:"keep"`
	Source     string `json:"source"`
	Before     string `json:"before"`
}

type RpaDesignerSettingsInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerSettingsSaveInput struct {
	WorkflowID string                 `json:"workflowId"`
	Settings   map[string]interface{} `json:"settings"`
}

type RpaDesignerEmailAccountTestInput struct {
	Account map[string]interface{} `json:"account"`
}

type RpaDesignerEmailServiceTestInput struct {
	Service map[string]interface{} `json:"service"`
}

type RpaDesignerPackageListInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerPackageSaveInput struct {
	PackageID      string `json:"packageId"`
	WorkflowID     string `json:"workflowId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	PackageType    string `json:"packageType"`
	DefinitionJSON string `json:"definitionJson"`
}

type RpaDesignerPackageIDInput struct {
	PackageID string `json:"packageId"`
}

type RpaDesignerPlanListInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerPlanSaveInput struct {
	PlanID      string                 `json:"planId"`
	WorkflowID  string                 `json:"workflowId"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	PlanStatus  string                 `json:"planStatus"`
	TriggerType string                 `json:"triggerType"`
	Trigger     map[string]interface{} `json:"trigger"`
}

type RpaDesignerPlanIDInput struct {
	PlanID string `json:"planId"`
}

type RpaDesignerWorkflowVersionListInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
}

type RpaDesignerWorkflowVersionSaveInput struct {
	WorkflowID      string `json:"workflowId"`
	Name            string `json:"name"`
	Remark          string `json:"remark"`
	Status          string `json:"status"`
	DefinitionJSON  string `json:"definitionJson"`
	SourceVersionID string `json:"sourceVersionId"`
}

type RpaDesignerWorkflowVersionRestoreInput struct {
	WorkflowID string `json:"workflowId"`
	VersionID  string `json:"versionId"`
}

type RpaDesignerWorkflowVersionIDInput struct {
	VersionID string `json:"versionId"`
}

type RpaDesignerWindowOpenInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerWindowAdapter interface {
	OpenRpaDesignerWindow(workflowID string) error
}

type RpaDesignerSessionInfo struct {
	ProfileID      string `json:"profileId"`
	ProfileName    string `json:"profileName"`
	DebugPort      int    `json:"debugPort"`
	TargetID       string `json:"targetId"`
	TargetURL      string `json:"targetUrl"`
	Title          string `json:"title"`
	Connected      bool   `json:"connected"`
	SelectorActive bool   `json:"selectorActive"`
	RecorderActive bool   `json:"recorderActive"`
}

type RpaElementSelectorResult struct {
	Picked             bool              `json:"picked"`
	TagName            string            `json:"tagName"`
	Text               string            `json:"text"`
	CSSSelector        string            `json:"cssSelector"`
	XPath              string            `json:"xpath"`
	Attributes         map[string]string `json:"attributes"`
	FrameURL           string            `json:"frameUrl"`
	PageURL            string            `json:"pageUrl"`
	PageTitle          string            `json:"pageTitle"`
	TargetID           string            `json:"targetId"`
	TargetURL          string            `json:"targetUrl"`
	TargetTitle        string            `json:"targetTitle"`
	TargetType         string            `json:"targetType"`
	CoordinateSpace    string            `json:"coordinateSpace"`
	BoundingRect       map[string]any    `json:"boundingRect"`
	SelectorCandidates []map[string]any  `json:"selectorCandidates"`
	FramePath          []map[string]any  `json:"framePath"`
	ShadowPath         []map[string]any  `json:"shadowPath"`
	SelectorAction     map[string]any    `json:"selectorAction"`
	StabilityScore     int               `json:"stabilityScore"`
	ListData           map[string]any    `json:"listData,omitempty"`
	UserPickToken      string            `json:"userPickToken,omitempty"`
	UserPickExpiresAt  string            `json:"userPickExpiresAt,omitempty"`
	SafeCandidateIDs   []string          `json:"safeCandidateIds,omitempty"`
}

type RpaDesignerRecorderResult struct {
	Active bool             `json:"active"`
	Events []map[string]any `json:"events"`
}

type RpaDesignerRunResult struct {
	RunID        string                       `json:"runId"`
	WorkflowID   string                       `json:"workflowId,omitempty"`
	Status       string                       `json:"status"`
	RunMode      string                       `json:"runMode"`
	StartNode    string                       `json:"startNodeId"`
	ProfileID    string                       `json:"profileId"`
	TargetURL    string                       `json:"targetUrl"`
	StartedAt    string                       `json:"startedAt"`
	EndedAt      string                       `json:"endedAt"`
	DurationMs   int64                        `json:"durationMs"`
	Error        string                       `json:"error,omitempty"`
	Steps        []RpaDesignerStepLog         `json:"steps"`
	Variables    map[string]interface{}       `json:"variables,omitempty"`
	PauseContext *RpaDesignerRunResumeContext `json:"pauseContext,omitempty"`
	// Warnings 非阻断告警（如调度运行目标偏移），随运行结果持久化并展示。
	Warnings []string `json:"warnings,omitempty"`
}

type RpaDesignerStepLog struct {
	StepID     string                 `json:"stepId"`
	NodeID     string                 `json:"nodeId"`
	NodeType   string                 `json:"nodeType"`
	NodeLabel  string                 `json:"nodeLabel"`
	Status     string                 `json:"status"`
	StartedAt  string                 `json:"startedAt"`
	EndedAt    string                 `json:"endedAt"`
	DurationMs int64                  `json:"durationMs"`
	Input      map[string]interface{} `json:"input,omitempty"`
	Output     map[string]interface{} `json:"output,omitempty"`
	Error      string                 `json:"error,omitempty"`
	ErrorCode  string                 `json:"errorCode,omitempty"`
	PageURL    string                 `json:"pageUrl,omitempty"`
}

type RpaDesignerRunResumeContext struct {
	CurrentNodeID string                 `json:"currentNodeId"`
	Variables     map[string]interface{} `json:"variables"`
	LastOutput    map[string]interface{} `json:"lastOutput"`
	LastOK        bool                   `json:"lastOk"`
	StepIndex     int                    `json:"stepIndex"`
	Reason        string                 `json:"reason,omitempty"`
	PausedAt      string                 `json:"pausedAt,omitempty"`
	LoopState     map[string]interface{} `json:"loopState,omitempty"`
	ReservedState map[string]interface{} `json:"reservedState,omitempty"`
	CallStack     []string               `json:"callStack,omitempty"`
}

type RpaDesignerRunEvent struct {
	RunID     string                `json:"runId"`
	EventType string                `json:"eventType"`
	Status    string                `json:"status"`
	Run       *RpaDesignerRunResult `json:"run,omitempty"`
	Step      *RpaDesignerStepLog   `json:"step,omitempty"`
	Error     string                `json:"error,omitempty"`
}

type RpaDesignerRunHistoryItem struct {
	RunID       string `json:"runId"`
	WorkflowID  string `json:"workflowId"`
	RunMode     string `json:"runMode"`
	StartNodeID string `json:"startNodeId"`
	ProfileID   string `json:"profileId"`
	TargetURL   string `json:"targetUrl"`
	Status      string `json:"status"`
	StartedAt   string `json:"startedAt"`
	EndedAt     string `json:"endedAt"`
	DurationMs  int64  `json:"durationMs"`
	Error       string `json:"error,omitempty"`
	StepCount   int    `json:"stepCount"`
	CreatedAt   string `json:"createdAt"`
}

type RpaDesignerRunHistoryListResult struct {
	Runs []RpaDesignerRunHistoryItem `json:"runs"`
}

type RpaDesignerRunHistoryPruneResult struct {
	Deleted int64 `json:"deleted"`
}

type RpaDesignerStorageSnapshotResult struct {
	WorkflowID   string                 `json:"workflowId"`
	Storage      map[string]interface{} `json:"storage"`
	UpdatedRunID string                 `json:"updatedRunId"`
	UpdatedAt    string                 `json:"updatedAt"`
}

type RpaDesignerStorageVersionItem struct {
	VersionID   string `json:"versionId"`
	WorkflowID  string `json:"workflowId"`
	Source      string `json:"source"`
	SourceID    string `json:"sourceId"`
	StorageSize int    `json:"storageSize"`
	CreatedAt   string `json:"createdAt"`
}

type RpaDesignerStorageVersionListResult struct {
	Versions []RpaDesignerStorageVersionItem `json:"versions"`
}

type RpaDesignerStorageVersionPruneResult struct {
	Deleted int64 `json:"deleted"`
}

type RpaDesignerSettingsResult struct {
	WorkflowID string                 `json:"workflowId"`
	Settings   map[string]interface{} `json:"settings"`
	UpdatedAt  string                 `json:"updatedAt"`
}

type RpaDesignerEmailAccountTestResult struct {
	OK        bool   `json:"ok"`
	Email     string `json:"email"`
	Method    string `json:"method"`
	Message   string `json:"message"`
	CheckedAt string `json:"checkedAt"`
}

type RpaDesignerEmailServiceTestResult struct {
	OK        bool     `json:"ok"`
	Email     string   `json:"email,omitempty"`
	SessionID string   `json:"sessionId,omitempty"`
	Method    string   `json:"method"`
	Message   string   `json:"message"`
	CheckedAt string   `json:"checkedAt"`
	Domains   []string `json:"domains,omitempty"`
}

type RpaDesignerPackageItem struct {
	PackageID      string `json:"packageId"`
	WorkflowID     string `json:"workflowId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	PackageType    string `json:"packageType"`
	DefinitionJSON string `json:"definitionJson"`
	NodeCount      int    `json:"nodeCount"`
	EdgeCount      int    `json:"edgeCount"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type RpaDesignerPackageListResult struct {
	Packages []RpaDesignerPackageItem `json:"packages"`
}

type RpaDesignerPlanItem struct {
	PlanID      string                 `json:"planId"`
	WorkflowID  string                 `json:"workflowId"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	PlanStatus  string                 `json:"planStatus"`
	TriggerType string                 `json:"triggerType"`
	Trigger     map[string]interface{} `json:"trigger"`
	TriggerJSON string                 `json:"triggerJson"`
	PreviewText string                 `json:"previewText"`
	CreatedAt   string                 `json:"createdAt"`
	UpdatedAt   string                 `json:"updatedAt"`
}

type RpaDesignerPlanListResult struct {
	Plans []RpaDesignerPlanItem `json:"plans"`
}

type RpaDesignerPlanRunNowResult struct {
	Plan  RpaDesignerPlanItem    `json:"plan"`
	State RpaSchedulerTargetView `json:"state"`
}

type RpaDesignerWorkflowVersionItem struct {
	VersionID       string `json:"versionId"`
	WorkflowID      string `json:"workflowId"`
	VersionNo       int    `json:"versionNo"`
	Name            string `json:"name"`
	Remark          string `json:"remark"`
	Status          string `json:"status"`
	DefinitionJSON  string `json:"definitionJson"`
	SourceVersionID string `json:"sourceVersionId"`
	NodeCount       int    `json:"nodeCount"`
	EdgeCount       int    `json:"edgeCount"`
	DefinitionSize  int    `json:"definitionSize"`
	CreatedAt       string `json:"createdAt"`
}

type RpaDesignerWorkflowVersionListResult struct {
	Versions []RpaDesignerWorkflowVersionItem `json:"versions"`
}

type RpaDesignerWorkflowVersionRestoreResult struct {
	Workflow RpaDesignerWorkflowSnapshot    `json:"workflow"`
	Version  RpaDesignerWorkflowVersionItem `json:"version"`
}

type RpaDesignerWorkflowSnapshot struct {
	WorkflowID     string `json:"workflowId"`
	Name           string `json:"name"`
	Remark         string `json:"remark"`
	DefinitionJSON string `json:"definitionJson"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	Revision       int64  `json:"revision"`
}

type rpaDesignerRunContext struct {
	Variables  map[string]interface{}
	LastOutput map[string]interface{}
	LastOK     bool
	RunID      string
	WorkflowID string
	// LastNodeID 记录运行循环即将执行节点的上一个节点 ID，供 wait-connections
	// 判断本次到达来自哪条入边分支。
	LastNodeID string
	// Shared 是并行分支共享的运行状态（浏览器互斥、汇合点放行），
	// 仅在出现并行扇出后创建；串行运行为 nil，行为与历史版本一致。
	Shared *rpaDesignerRunShared
	// StopRequested / HaltedJoinID 由分支运行循环设置，供并行分支协调器读取。
	StopRequested      bool
	HaltedJoinID       string
	Settings           map[string]interface{}
	CallStack          []string
	InlineDepth        int
	FrozenDependencies map[string]rpaDesignerFrozenDependency
	DOMFreshness       *rpaDesignerDOMFreshness
	// PreflightResetNodeID 标记已在浏览器启动前完成“清空用户数据目录并重置指纹”的入口节点。
	// 该状态只存在于本次运行上下文，不写入运行变量，避免被“清空全部数据列和变量”影响。
	PreflightResetNodeID     string
	PreflightResetNodeOutput map[string]interface{}
	// EmailServiceSessions 保存邮箱服务的运行期私有配置，不进入 workflow variables、
	// 运行结果或 AI 上下文；收码节点通过前一个生成会话自动继承。
	EmailServiceSessions map[string]map[string]interface{}
	// EmailWorkflowDefinition 是当前执行作用域的冻结定义，仅用于恢复邮箱服务配置。
	// 不写入运行变量或日志，避免将节点里的服务凭据带入邮箱会话。
	EmailWorkflowDefinition *rpaDesignerWorkflowDefinition
	// SMSWorkflowDefinition is the frozen graph for upstream session selection.
	SMSWorkflowDefinition *rpaDesignerWorkflowDefinition
	CurrentNodeID         string
}

type rpaDesignerTargetSession struct {
	ProfileID             string
	ProfileName           string
	DebugPort             int
	LifecycleGeneration   uint64
	Target                windowSyncTarget
	TargetURL             string
	SelectorActive        bool
	SelectorMode          string
	SelectorContext       string
	SelectorTargets       map[string]rpaDesignerSelectorTargetScript
	RecorderActive        bool
	RecorderScriptID      string
	RecorderTargetScripts map[string]rpaDesignerRecorderTargetScript
}

type rpaDesignerSelectorTargetScript struct {
	TargetID          string
	TargetType        string
	WebSocketURL      string
	DebugPort         int
	BrowserSession    bool
	SelectorSignature string
	URL               string
	Title             string
}

type rpaDesignerRecorderTargetScript struct {
	TargetID       string
	TargetType     string
	WebSocketURL   string
	DebugPort      int
	BrowserSession bool
	ScriptID       string
	URL            string
	Title          string
}

type rpaDesignerFrameViewportOffset struct {
	Matched       bool
	X             float64
	Y             float64
	Width         float64
	Height        float64
	ParentScrollX float64
	ParentScrollY float64
	FrameID       string
	FrameURL      string
	FrameTitle    string
	ParentURL     string
	ParentTitle   string
	Selector      string
	Src           string
	Source        string
}

type rpaDesignerRecorderDownloadMonitor struct {
	profileID   string
	debugPort   int
	cancel      context.CancelFunc
	mu          sync.Mutex
	events      []map[string]any
	eventByGUID map[string]map[string]any
}

var rpaDesignerSessions = struct {
	mu       sync.Mutex
	sequence uint64
	sessions map[string]rpaDesignerTargetSession
}{
	sessions: make(map[string]rpaDesignerTargetSession),
}

var rpaDesignerRecorderDownloadMonitors = struct {
	mu       sync.Mutex
	monitors map[string]*rpaDesignerRecorderDownloadMonitor
}{
	monitors: make(map[string]*rpaDesignerRecorderDownloadMonitor),
}

// rpaDesignerActiveRun 记录一个进行中的 Designer 运行，供 RpaDesignerRunCancel
// 与 workflow-state 节点的跨运行 stop-all / stop-specific 控制使用。
type rpaDesignerActiveRun struct {
	Cancel     context.CancelFunc
	WorkflowID string
}

var rpaDesignerActiveRuns = struct {
	mu   sync.Mutex
	runs map[string]rpaDesignerActiveRun
}{
	runs: make(map[string]rpaDesignerActiveRun),
}

func (a *App) SetRpaDesignerWindowAdapter(adapter RpaDesignerWindowAdapter) {
	if a == nil {
		return
	}
	a.rpaDesignerWindowMu.Lock()
	a.rpaDesignerWindowAdapter = adapter
	a.rpaDesignerWindowMu.Unlock()
}

func (a *App) RpaDesignerWindowOpen(input RpaDesignerWindowOpenInput) error {
	if a == nil {
		return fmt.Errorf("应用尚未初始化")
	}
	a.rpaDesignerWindowMu.RLock()
	adapter := a.rpaDesignerWindowAdapter
	a.rpaDesignerWindowMu.RUnlock()
	if adapter == nil {
		return fmt.Errorf("Lemon-like Designer 窗口适配器尚未初始化")
	}
	return adapter.OpenRpaDesignerWindow(input.WorkflowID)
}

func (a *App) RpaDesignerSessionStart(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("请选择用于 Lemon-like Designer 的专用实例")
	}
	a.revokeRpaAssistantGroundingProfile(profileID)
	targetURL := normalizeRpaDesignerURL(input.TargetURL)

	if debugPort, err := a.getDebugPort(profileID); err == nil && debugPort > 0 {
		target, targetErr := rpaDesignerReusableTargetForRunningProfile(debugPort, targetURL)
		if targetErr != nil {
			return nil, targetErr
		}
		session := rpaDesignerTargetSession{
			ProfileID:           profileID,
			DebugPort:           debugPort,
			LifecycleGeneration: nextRpaDesignerSessionGeneration(),
			Target:              target,
			TargetURL:           target.Url,
			SelectorActive:      false,
		}
		storeRpaDesignerSession(session)
		return rpaDesignerSessionInfo(session), nil
	}

	profile, err := a.BrowserInstanceStartWithParams(profileID, nil, []string{targetURL}, true)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, fmt.Errorf("实例启动失败：未返回实例信息")
	}
	debugPort := profile.DebugPort
	if debugPort <= 0 {
		port, portErr := a.getDebugPort(profileID)
		if portErr != nil {
			return nil, portErr
		}
		debugPort = port
	}

	target, err := rpaDesignerTargetForURL(debugPort, targetURL)
	if err != nil {
		return nil, err
	}

	session := rpaDesignerTargetSession{
		ProfileID:           profileID,
		ProfileName:         profile.ProfileName,
		DebugPort:           debugPort,
		LifecycleGeneration: nextRpaDesignerSessionGeneration(),
		Target:              target,
		TargetURL:           targetURL,
		SelectorActive:      false,
	}
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorStart(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}
	selectorMode := strings.TrimSpace(input.SelectorMode)
	if selectorMode == "" {
		selectorMode = "single"
	}
	selectorContext := strings.TrimSpace(input.SelectorContext)
	session.SelectorMode = selectorMode
	session.SelectorContext = selectorContext
	script := rpaElementSelectorInjectionScript(selectorMode, selectorContext)
	if count, err := rpaDesignerSelectorSyncTargets(&session, script); err != nil || count == 0 {
		invalidatePageWebSocketTargets(session.DebugPort)
		refreshed, refreshErr := a.ensureRpaDesignerInjectableTarget(session)
		if refreshErr != nil {
			return nil, fmt.Errorf("选择器脚本注入失败，且刷新目标页失败：%v；原始错误：%w", refreshErr, err)
		}
		session = refreshed
		if retryCount, retryErr := rpaDesignerSelectorSyncTargets(&session, script); retryErr != nil || retryCount == 0 {
			if retryErr == nil {
				retryErr = fmt.Errorf("没有可注入 target")
			}
			return nil, fmt.Errorf("选择器脚本注入失败（target=%s）：%w", session.Target.Url, retryErr)
		}
	}
	session.SelectorActive = true
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorResultGet(input RpaDesignerProfileInput) (*RpaElementSelectorResult, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	if session.SelectorActive {
		_, _ = rpaDesignerSelectorSyncTargets(&session, rpaElementSelectorInjectionScript(session.SelectorMode, session.SelectorContext))
	}
	selectorResult := rpaDesignerSelectorCollectResult(&session)
	if selectorResult.Picked {
		if session.SelectorMode == "single" || session.SelectorMode == "" {
			rpaDesignerSelectorStopTargets(&session)
			session.SelectorActive = false
		}
		a.registerRpaAssistantUserPick(context.Background(), session, selectorResult)
		storeRpaDesignerSession(session)
	}
	return selectorResult, nil
}

func (a *App) RpaDesignerSelectorStop(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	rpaDesignerSelectorStopTargets(&session)
	a.revokeRpaAssistantUserPicks(session.ProfileID, session.Target.Id)
	session.SelectorActive = false
	session.SelectorMode = ""
	session.SelectorContext = ""
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerDynamicCapturePreview(input RpaDesignerProfileInput) (map[string]interface{}, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}
	config := map[string]any{}
	if text := strings.TrimSpace(input.SelectorContext); text != "" {
		if err := json.Unmarshal([]byte(text), &config); err != nil {
			return nil, fmt.Errorf("动态采集配置 JSON 解析失败: %w", err)
		}
	}
	if _, ok := config["dynamicCapture"]; !ok {
		config = map[string]any{"dynamicCapture": config}
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, session.Target, rpaDesignerDynamicCapturePreviewExpression(config), false)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if len(output) == 0 {
		return map[string]interface{}{
			"ok":      false,
			"error":   "当前页面没有返回可用的动态采集预览",
			"profile": input.ProfileID,
		}, nil
	}
	output["profileId"] = input.ProfileID
	output["targetId"] = session.Target.Id
	output["targetUrl"] = session.Target.Url
	return output, nil
}

func rpaDesignerSelectorSyncTargets(session *rpaDesignerTargetSession, script string) (int, error) {
	if session == nil || session.DebugPort <= 0 {
		return 0, fmt.Errorf("CDP debug port 无效")
	}
	targets, err := rpaDesignerDiscoverInjectableTargets(session, true)
	if err != nil {
		return 0, err
	}
	count := 0
	var lastErr error
	for _, target := range targets {
		if err := rpaDesignerSelectorInjectTarget(session, target, script); err != nil {
			lastErr = err
			continue
		}
		count++
	}
	if count == 0 && lastErr != nil {
		return 0, lastErr
	}
	return count, nil
}

func rpaDesignerSelectorInjectTarget(session *rpaDesignerTargetSession, target windowSyncTarget, script string) error {
	if session == nil {
		return fmt.Errorf("选择器会话为空")
	}
	if !rpaDesignerTargetInjectable(target) {
		return fmt.Errorf("target 不可注入: %s", target.Url)
	}
	key := rpaDesignerTargetKey(target)
	if key == "" {
		return fmt.Errorf("target ID 为空")
	}
	if session.SelectorTargets == nil {
		session.SelectorTargets = make(map[string]rpaDesignerSelectorTargetScript)
	}
	selectorSignature := rpaDesignerSelectorScriptSignature(session)
	if current, ok := session.SelectorTargets[key]; ok && current.BrowserSession == target.BrowserSession && strings.TrimSpace(current.WebSocketURL) == strings.TrimSpace(target.WebSocketURL) {
		current.URL = target.Url
		current.Title = target.Title
		current.TargetType = target.Type
		if current.SelectorSignature == selectorSignature {
			session.SelectorTargets[key] = current
			// A reused script can outlive an SPA navigation. Keep the root page
			// metadata in sync even when reinjection is unnecessary.
			if target.Id == session.Target.Id {
				session.Target = target
				session.TargetURL = target.Url
			}
			return nil
		}
	}
	if _, err := rpaDesignerEvaluateScriptOnTarget(session.DebugPort, target, script); err != nil {
		return err
	}
	session.SelectorTargets[key] = rpaDesignerSelectorTargetScript{
		TargetID:          strings.TrimSpace(target.Id),
		TargetType:        strings.TrimSpace(target.Type),
		WebSocketURL:      strings.TrimSpace(target.WebSocketURL),
		DebugPort:         session.DebugPort,
		BrowserSession:    target.BrowserSession,
		SelectorSignature: selectorSignature,
		URL:               target.Url,
		Title:             target.Title,
	}
	if target.Id == session.Target.Id || strings.TrimSpace(session.Target.Id) == "" {
		session.Target = target
		session.TargetURL = target.Url
	}
	return nil
}

func rpaDesignerSelectorScriptSignature(session *rpaDesignerTargetSession) string {
	if session == nil {
		return ""
	}
	return strings.TrimSpace(session.SelectorMode) + "\x00" + strings.TrimSpace(session.SelectorContext)
}

func rpaDesignerSelectorCollectResult(session *rpaDesignerTargetSession) *RpaElementSelectorResult {
	if session == nil {
		return &RpaElementSelectorResult{}
	}
	if session.SelectorTargets == nil {
		session.SelectorTargets = make(map[string]rpaDesignerSelectorTargetScript)
	}
	orderedKeys := make([]string, 0, len(session.SelectorTargets))
	for key, target := range session.SelectorTargets {
		if strings.EqualFold(strings.TrimSpace(target.TargetType), "page") {
			orderedKeys = append(orderedKeys, key)
		}
	}
	for key := range session.SelectorTargets {
		if _, exists := session.SelectorTargets[key]; !exists {
			continue
		}
		already := false
		for _, pageKey := range orderedKeys {
			if pageKey == key {
				already = true
				break
			}
		}
		if !already {
			orderedKeys = append(orderedKeys, key)
		}
	}
	for _, key := range orderedKeys {
		target, exists := session.SelectorTargets[key]
		if !exists {
			continue
		}
		result, err := rpaDesignerCallSelectorTargetScript(target, "Runtime.evaluate", map[string]any{
			"expression":    `window.__lemonRpaSelectorResult || { picked: false }`,
			"awaitPromise":  false,
			"returnByValue": true,
		})
		if err != nil {
			delete(session.SelectorTargets, key)
			continue
		}
		value, _ := runtimeEvaluateValue(result).(map[string]any)
		selectorResult := rpaElementSelectorResultFromMap(value)
		if selectorResult.Picked {
			selectorResult.TargetID = firstNonEmptyString(target.TargetID, key)
			selectorResult.TargetURL = target.URL
			selectorResult.TargetTitle = target.Title
			selectorResult.TargetType = target.TargetType
			if target.BrowserSession {
				selectorResult.CoordinateSpace = "target-viewport"
			}
			if selectorResult.CoordinateSpace == "" {
				selectorResult.CoordinateSpace = "page-viewport"
			}
			targetInfo := windowSyncTarget{
				Id: target.TargetID, Type: target.TargetType, Title: target.Title, Url: target.URL,
				WebSocketURL: target.WebSocketURL, BrowserSession: target.BrowserSession,
			}
			if normalized, ok := rpaDesignerNormalizeTurnstileSelectorResult(session, targetInfo, selectorResult); ok {
				selectorResult = normalized
			} else {
				rpaDesignerSelectorSynthesizeFrameCoordinates(session, selectorResult, target)
			}
			if session.SelectorMode == "list-root" || session.SelectorMode == "list-field" {
				_, _ = rpaDesignerCallSelectorTargetScript(target, "Runtime.evaluate", map[string]any{
					"expression":    `window.__lemonRpaSelectorResult = { picked: false }; true`,
					"awaitPromise":  false,
					"returnByValue": true,
				})
			}
			return selectorResult
		}
	}
	return &RpaElementSelectorResult{}
}

func rpaDesignerIsCloudflareTurnstileURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err == nil && strings.Contains(strings.ToLower(parsed.Hostname()), "challenges.cloudflare.com") {
		return true
	}
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "challenges.cloudflare.com") || strings.Contains(lower, "cf-chl-widget")
}

func rpaDesignerTurnstileStableHostSelector() string {
	return `div:has(> input[name="cf-turnstile-response"])`
}

func rpaDesignerSelectorResultIsTurnstile(result *RpaElementSelectorResult) bool {
	if result == nil {
		return false
	}
	action := anyMapFromAny(result.SelectorAction)
	targetKind := strings.ToLower(strings.TrimSpace(stringFromAny(action["targetKind"])))
	if strings.HasPrefix(targetKind, "cloudflare-turnstile") {
		return true
	}
	selectorSignal := strings.ToLower(strings.Join([]string{
		result.CSSSelector,
		stringFromAny(action["selector"]),
		stringFromAny(action["recommendedSelector"]),
	}, " "))
	if strings.Contains(selectorSignal, "cf-turnstile-response") || strings.Contains(selectorSignal, "cf-chl-widget") || strings.Contains(selectorSignal, "turnstile") {
		return true
	}
	for _, raw := range []string{result.FrameURL, result.TargetURL, result.PageURL, stringFromAny(action["frameUrl"]), stringFromAny(action["targetUrl"])} {
		if rpaDesignerIsCloudflareTurnstileURL(raw) {
			return true
		}
	}
	return false
}

func rpaDesignerSelectorParentPageTarget(session *rpaDesignerTargetSession, frameTarget windowSyncTarget) (windowSyncTarget, rpaDesignerFrameViewportOffset, bool) {
	if session == nil || session.DebugPort <= 0 {
		return windowSyncTarget{}, rpaDesignerFrameViewportOffset{}, false
	}
	pageTargets := make([]windowSyncTarget, 0, 4)
	seen := map[string]bool{}
	appendPage := func(target windowSyncTarget) {
		if !strings.EqualFold(strings.TrimSpace(target.Type), "page") {
			return
		}
		key := rpaDesignerTargetKey(target)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		pageTargets = append(pageTargets, target)
	}
	appendPage(session.Target)
	if targets, err := rpaDesignerFetchCDPTargets(session.DebugPort, false); err == nil {
		for _, target := range targets {
			appendPage(target)
		}
	}
	for _, pageTarget := range pageTargets {
		if offset, ok := rpaDesignerFrameViewportOffsetFromPageTarget(session.DebugPort, pageTarget, frameTarget.Id, frameTarget.Url); ok {
			return pageTarget, offset, true
		}
		if !rpaDesignerIsCloudflareTurnstileURL(frameTarget.Url) {
			continue
		}
		for _, offset := range rpaDesignerRuntimeFrameOffsets(session.DebugPort, pageTarget) {
			if rpaDesignerIsCloudflareTurnstileURL(offset.FrameURL) || rpaDesignerIsCloudflareTurnstileURL(offset.Src) {
				offset.Matched = true
				return pageTarget, offset, true
			}
		}
	}
	return windowSyncTarget{}, rpaDesignerFrameViewportOffset{}, false
}

func rpaDesignerTurnstileClickPoint(result *RpaElementSelectorResult) (float64, float64, bool) {
	if result == nil {
		return 0, 0, false
	}
	action := anyMapFromAny(result.SelectorAction)
	point := anyMapFromAny(action["clickPoint"])
	if x, xOK := rpaDesignerNumberFromAny(point["x"]); xOK {
		if y, yOK := rpaDesignerNumberFromAny(point["y"]); yOK {
			return x, y, true
		}
	}
	if x, xOK := rpaDesignerNumberFromAny(result.BoundingRect["centerX"]); xOK {
		if y, yOK := rpaDesignerNumberFromAny(result.BoundingRect["centerY"]); yOK {
			return x, y, true
		}
	}
	return 0, 0, false
}

func rpaDesignerNormalizeTurnstileSelectorResult(session *rpaDesignerTargetSession, target windowSyncTarget, result *RpaElementSelectorResult) (*RpaElementSelectorResult, bool) {
	if result == nil || !result.Picked || !rpaDesignerSelectorResultIsTurnstile(result) {
		return result, false
	}

	pageTarget := target
	offset := rpaDesignerFrameViewportOffset{}
	isFrameTarget := rpaDesignerTargetTypeIsIframe(target.Type) || rpaDesignerIsCloudflareTurnstileURL(target.Url)
	if isFrameTarget {
		var ok bool
		pageTarget, offset, ok = rpaDesignerSelectorParentPageTarget(session, target)
		if !ok {
			return result, false
		}
	}

	localX, localY, hasLocalPoint := rpaDesignerTurnstileClickPoint(result)
	if !hasLocalPoint && isFrameTarget {
		localX = offset.Width * 0.13
		if localX < 26 {
			localX = 26
		}
		if localX > 46 {
			localX = 46
		}
		localY = offset.Height / 2
	}
	pageX := localX
	pageY := localY
	boundingRect := cloneAnyMap(result.BoundingRect)
	if isFrameTarget {
		pageX = offset.X + localX
		pageY = offset.Y + localY
		boundingRect = map[string]any{
			"x": offset.X, "y": offset.Y, "left": offset.X, "top": offset.Y,
			"right": offset.X + offset.Width, "bottom": offset.Y + offset.Height,
			"width": offset.Width, "height": offset.Height,
			"centerX": offset.X + offset.Width/2, "centerY": offset.Y + offset.Height/2,
			"pageX": offset.X + offset.ParentScrollX, "pageY": offset.Y + offset.ParentScrollY,
			"coordinateSpace": "top-page-viewport",
		}
	}
	if len(boundingRect) == 0 {
		boundingRect = map[string]any{
			"x": pageX, "y": pageY, "left": pageX, "top": pageY,
			"right": pageX, "bottom": pageY, "width": 0, "height": 0,
			"centerX": pageX, "centerY": pageY, "coordinateSpace": "top-page-viewport",
		}
	}
	hostSelector := rpaDesignerTurnstileStableHostSelector()
	actionPoint := map[string]any{
		"x":               pageX,
		"y":               pageY,
		"targetViewportX": localX,
		"targetViewportY": localY,
		"coordinateSpace": "top-page-viewport",
	}
	if point := anyMapFromAny(anyMapFromAny(result.SelectorAction)["clickPoint"]); len(point) > 0 && !isFrameTarget {
		for _, key := range []string{"pageX", "pageY", "targetOffsetX", "targetOffsetY", "source"} {
			if value, exists := point[key]; exists {
				actionPoint[key] = value
			}
		}
	}
	selectorAction := map[string]any{
		"findBy":                  "cssSelector",
		"selector":                hostSelector,
		"recommendedSelector":     hostSelector,
		"stabilityScore":          92,
		"needsFrameSwitch":        false,
		"needsShadowPierce":       false,
		"framePath":               []map[string]any{},
		"shadowPath":              []map[string]any{},
		"requiresCoordinateClick": true,
		"targetKind":              "cloudflare-turnstile-host",
		"actionHint":              "coordinate-click",
		"actionReason":            "Cloudflare Turnstile 使用稳定宿主标识，运行时重新定位当前验证框并计算点击位置",
		"locatorStrategy":         "dynamic-turnstile-host",
		"dynamicHost":             true,
		"recomputeClickPoint":     true,
		"hostSelector":            hostSelector,
		"responseSelector":        `input[name="cf-turnstile-response"]`,
		"frameUrl":                firstNonEmptyString(result.FrameURL, target.Url),
		"targetUrl":               pageTarget.Url,
		"clickPoint":              actionPoint,
	}
	candidate := map[string]any{
		"kind": "cssSelector", "label": "Cloudflare Turnstile 宿主 / 坐标点击", "selector": hostSelector,
		"count": 1, "score": 92, "stability": "high", "rects": []map[string]any{boundingRect},
		"framePath": []map[string]any{}, "shadowPath": []map[string]any{}, "selectorAction": selectorAction,
	}
	result.TagName = "div"
	result.Text = "Cloudflare Turnstile"
	result.CSSSelector = hostSelector
	result.XPath = ""
	result.FrameURL = ""
	result.PageURL = firstNonEmptyString(pageTarget.Url, offset.ParentURL)
	result.PageTitle = firstNonEmptyString(pageTarget.Title, offset.ParentTitle)
	result.TargetID = pageTarget.Id
	result.TargetURL = pageTarget.Url
	result.TargetTitle = pageTarget.Title
	result.TargetType = "page"
	result.CoordinateSpace = "top-page-viewport"
	result.BoundingRect = boundingRect
	result.SelectorCandidates = []map[string]any{candidate}
	result.FramePath = []map[string]any{}
	result.ShadowPath = []map[string]any{}
	result.SelectorAction = selectorAction
	result.StabilityScore = 92
	if result.ListData == nil {
		result.ListData = map[string]any{}
	}
	result.ListData["turnstile"] = map[string]any{
		"dynamic":            true,
		"locatorStrategy":    "dynamic-turnstile-host",
		"hostSelector":       hostSelector,
		"responseSelector":   `input[name="cf-turnstile-response"]`,
		"coordinateClick":    true,
		"requiresUserAction": true,
	}
	return result, true
}

func rpaDesignerSelectorStopTargets(session *rpaDesignerTargetSession) {
	if session == nil {
		return
	}
	stopExpression := `window.__lemonRpaSelectorStop && window.__lemonRpaSelectorStop(); true`
	for key, target := range session.SelectorTargets {
		_, _ = rpaDesignerCallSelectorTargetScript(target, "Runtime.evaluate", map[string]any{
			"expression":    stopExpression,
			"awaitPromise":  false,
			"returnByValue": true,
		})
		delete(session.SelectorTargets, key)
	}
	session.SelectorTargets = make(map[string]rpaDesignerSelectorTargetScript)
}

func (a *App) RpaDesignerRecorderStart(input RpaDesignerProfileInput) (result *RpaDesignerSessionInfo, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("启动录制器异常：%v", recovered)
		}
	}()
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}
	script := rpaDesignerRecorderInjectionScript()
	_, _ = rpaDesignerRecorderCollectFromTargets(&session, true)
	rpaDesignerRecorderRemoveTargetScripts(&session)
	if err := rpaDesignerRecorderInjectTarget(&session, session.Target, script); err != nil {
		invalidatePageWebSocketTargets(session.DebugPort)
		refreshed, refreshErr := a.ensureRpaDesignerInjectableTarget(session)
		if refreshErr != nil {
			return nil, fmt.Errorf("录制器脚本注入失败，且刷新目标页失败：%v；原始错误：%w", refreshErr, err)
		}
		session = refreshed
		rpaDesignerRecorderRemoveTargetScripts(&session)
		if retryErr := rpaDesignerRecorderInjectTarget(&session, session.Target, script); retryErr != nil {
			return nil, fmt.Errorf("录制器脚本注入失败（target=%s）：%w", session.Target.Url, retryErr)
		}
	}
	rpaDesignerRecorderSyncTargets(&session, script)
	session.RecorderActive = true
	rpaDesignerRecorderDownloadMonitorStart(session.ProfileID, session.DebugPort)
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerRecorderResultGet(input RpaDesignerProfileInput) (result *RpaDesignerRecorderResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("刷新录制事件异常：%v", recovered)
		}
	}()
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	if session.RecorderActive {
		rpaDesignerRecorderSyncTargets(&session, rpaDesignerRecorderInjectionScript())
		rpaDesignerRecorderDownloadMonitorStart(session.ProfileID, session.DebugPort)
	}
	active, events := rpaDesignerRecorderCollectFromTargets(&session, false)
	events = append(events, rpaDesignerRecorderDownloadMonitorEvents(session.ProfileID)...)
	rpaDesignerRecorderSortEvents(events)
	session.RecorderActive = active
	storeRpaDesignerSession(session)
	return &RpaDesignerRecorderResult{
		Active: active,
		Events: events,
	}, nil
}

func (a *App) RpaDesignerRecorderStop(input RpaDesignerProfileInput) (result *RpaDesignerRecorderResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("停止录制器异常：%v", recovered)
		}
	}()
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	if session.RecorderActive {
		rpaDesignerRecorderSyncTargets(&session, rpaDesignerRecorderInjectionScript())
	}
	_, events := rpaDesignerRecorderCollectFromTargets(&session, true)
	events = append(events, rpaDesignerRecorderDownloadMonitorStop(session.ProfileID)...)
	rpaDesignerRecorderSortEvents(events)
	rpaDesignerRecorderRemoveTargetScripts(&session)
	session.RecorderActive = false
	storeRpaDesignerSession(session)
	return &RpaDesignerRecorderResult{
		Active: false,
		Events: events,
	}, nil
}

func rpaDesignerRecorderSyncTargets(session *rpaDesignerTargetSession, script string) {
	if session == nil || session.DebugPort <= 0 {
		return
	}
	targets, err := rpaDesignerRecorderDiscoverTargets(session)
	if err != nil {
		return
	}
	for _, target := range targets {
		if err := rpaDesignerRecorderInjectTarget(session, target, script); err != nil {
			continue
		}
	}
}

func rpaDesignerRecorderDiscoverTargets(session *rpaDesignerTargetSession) ([]windowSyncTarget, error) {
	return rpaDesignerDiscoverInjectableTargets(session, true)
}

func rpaDesignerDiscoverInjectableTargets(session *rpaDesignerTargetSession, includeIframes bool) ([]windowSyncTarget, error) {
	if session == nil || session.DebugPort <= 0 {
		return nil, fmt.Errorf("CDP debug port 无效")
	}
	invalidatePageWebSocketTargets(session.DebugPort)
	targets, err := rpaDesignerFetchCDPTargets(session.DebugPort, includeIframes)
	if err != nil {
		if rpaDesignerTargetInjectable(session.Target) {
			return []windowSyncTarget{session.Target}, nil
		}
		return nil, err
	}
	out := make([]windowSyncTarget, 0, len(targets)+1)
	seen := make(map[string]bool, len(targets)+1)
	appendTarget := func(target windowSyncTarget) {
		if !rpaDesignerTargetInjectable(target) {
			return
		}
		key := rpaDesignerTargetKey(target)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, target)
	}
	appendTarget(session.Target)
	for _, target := range targets {
		appendTarget(target)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("运行中的实例没有可录制页面")
	}
	if !rpaDesignerTargetInjectable(session.Target) || (strings.TrimSpace(session.Target.WebSocketURL) == "" && !session.Target.BrowserSession) {
		selected := out[0]
		for _, target := range out {
			if strings.EqualFold(strings.TrimSpace(target.Type), "page") {
				selected = target
				break
			}
		}
		session.Target = selected
		session.TargetURL = selected.Url
	}
	return out, nil
}

func rpaDesignerRecorderInjectTarget(session *rpaDesignerTargetSession, target windowSyncTarget, script string) error {
	if session == nil {
		return fmt.Errorf("录制会话为空")
	}
	if !rpaDesignerTargetInjectable(target) {
		return fmt.Errorf("target 不可注入: %s", target.Url)
	}
	key := rpaDesignerTargetKey(target)
	if key == "" {
		return fmt.Errorf("target ID 为空")
	}
	if session.RecorderTargetScripts == nil {
		session.RecorderTargetScripts = make(map[string]rpaDesignerRecorderTargetScript)
	}
	if current, ok := session.RecorderTargetScripts[key]; ok && current.BrowserSession == target.BrowserSession && strings.TrimSpace(current.WebSocketURL) == strings.TrimSpace(target.WebSocketURL) {
		current.URL = target.Url
		current.Title = target.Title
		current.TargetType = target.Type
		session.RecorderTargetScripts[key] = current
		return nil
	}
	if current, ok := session.RecorderTargetScripts[key]; ok && strings.TrimSpace(current.ScriptID) != "" && strings.TrimSpace(current.WebSocketURL) != "" {
		_, _ = cdpCallWebSocket(current.WebSocketURL, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": current.ScriptID})
	}
	scriptID := ""
	if result, err := rpaDesignerCallTarget(session.DebugPort, target, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}); err == nil {
		scriptID = strings.TrimSpace(stringFromAny(result["identifier"]))
	}
	if _, err := rpaDesignerEvaluateScriptOnTarget(session.DebugPort, target, script); err != nil {
		if scriptID != "" {
			_, _ = rpaDesignerCallTarget(session.DebugPort, target, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": scriptID})
		}
		return err
	}
	session.RecorderTargetScripts[key] = rpaDesignerRecorderTargetScript{
		TargetID:       strings.TrimSpace(target.Id),
		TargetType:     strings.TrimSpace(target.Type),
		WebSocketURL:   strings.TrimSpace(target.WebSocketURL),
		DebugPort:      session.DebugPort,
		BrowserSession: target.BrowserSession,
		ScriptID:       scriptID,
		URL:            target.Url,
		Title:          target.Title,
	}
	if target.Id == session.Target.Id || strings.TrimSpace(session.Target.Id) == "" {
		session.Target = target
		session.TargetURL = target.Url
		session.RecorderScriptID = scriptID
	}
	return nil
}

func rpaDesignerRecorderCollectFromTargets(session *rpaDesignerTargetSession, stop bool) (bool, []map[string]any) {
	if session == nil {
		return false, []map[string]any{}
	}
	if session.RecorderTargetScripts == nil {
		session.RecorderTargetScripts = make(map[string]rpaDesignerRecorderTargetScript)
	}
	active := false
	events := make([]map[string]any, 0)
	for key, targetScript := range session.RecorderTargetScripts {
		value, err := rpaDesignerRecorderEvaluateTarget(targetScript, stop)
		if err != nil {
			delete(session.RecorderTargetScripts, key)
			continue
		}
		if boolFromAny(value["active"]) {
			active = true
		}
		targetEvents := anyMapSliceFromAny(value["events"])
		events = append(events, rpaDesignerRecorderDecorateEvents(targetEvents, key, targetScript)...)
	}
	rpaDesignerRecorderSortEvents(events)
	if stop {
		active = false
	}
	return active, events
}

func rpaDesignerRecorderEvaluateTarget(targetScript rpaDesignerRecorderTargetScript, stop bool) (map[string]any, error) {
	expression := `window.__lemonRpaRecorderState ? { active: !!window.__lemonRpaRecorderState.active, events: window.__lemonRpaRecorderState.events || [] } : { active: false, events: [] }`
	if stop {
		expression = `(() => {
  if (window.__lemonRpaRecorderStop) return window.__lemonRpaRecorderStop();
  const state = window.__lemonRpaRecorderState;
  return state ? { active: false, events: state.events || [] } : { active: false, events: [] };
})()`
	}
	result, err := rpaDesignerCallTargetScript(targetScript, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	value, _ := runtimeEvaluateValue(result).(map[string]any)
	if value == nil {
		value = map[string]any{"active": false, "events": []any{}}
	}
	return value, nil
}

func rpaDesignerRecorderDecorateEvents(events []map[string]any, targetKey string, targetScript rpaDesignerRecorderTargetScript) []map[string]any {
	out := make([]map[string]any, 0, len(events))
	frameOffset, hasFrameOffset := rpaDesignerFrameViewportOffset{}, false
	if rpaDesignerTargetTypeIsIframe(targetScript.TargetType) {
		frameOffset, hasFrameOffset = rpaDesignerFrameViewportOffsetForTarget(targetScript.DebugPort, targetScript.TargetID, targetScript.URL)
	}
	for _, event := range events {
		if event == nil {
			continue
		}
		cloned := make(map[string]any, len(event)+3)
		for key, value := range event {
			cloned[key] = value
		}
		targetID := strings.TrimSpace(targetScript.TargetID)
		if targetID == "" {
			targetID = targetKey
		}
		if eventID := strings.TrimSpace(stringFromAny(cloned["id"])); eventID != "" && !strings.HasPrefix(eventID, targetID+":") {
			cloned["id"] = targetID + ":" + eventID
		}
		cloned["targetId"] = targetID
		cloned["targetUrl"] = targetScript.URL
		cloned["targetTitle"] = targetScript.Title
		cloned["targetType"] = targetScript.TargetType
		if hasFrameOffset {
			rpaDesignerDecorateRecorderEventFrame(cloned, frameOffset)
		}
		out = append(out, cloned)
	}
	return out
}

func rpaDesignerSelectorSynthesizeFrameCoordinates(session *rpaDesignerTargetSession, result *RpaElementSelectorResult, target rpaDesignerSelectorTargetScript) {
	if session == nil || result == nil || !result.Picked || !rpaDesignerTargetTypeIsIframe(target.TargetType) {
		return
	}
	targetURL := firstNonEmptyString(target.URL, result.TargetURL, result.FrameURL)
	offset, ok := rpaDesignerFrameViewportOffsetForTarget(session.DebugPort, target.TargetID, targetURL)
	if !ok {
		if result.CoordinateSpace == "" {
			result.CoordinateSpace = "target-viewport"
		}
		return
	}
	rpaDesignerApplyFrameOffsetToSelectorResult(result, offset)
}

func rpaDesignerTargetTypeIsIframe(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), "iframe")
}

func rpaDesignerFrameViewportOffsetForTarget(debugPort int, targetID string, targetURL string) (rpaDesignerFrameViewportOffset, bool) {
	if debugPort <= 0 {
		return rpaDesignerFrameViewportOffset{}, false
	}
	targets, err := rpaDesignerFetchCDPTargets(debugPort, false)
	if err != nil {
		return rpaDesignerFrameViewportOffset{}, false
	}
	targetID = strings.TrimSpace(targetID)
	targetURL = strings.TrimSpace(targetURL)
	for _, pageTarget := range targets {
		if !strings.EqualFold(strings.TrimSpace(pageTarget.Type), "page") {
			continue
		}
		if offset, ok := rpaDesignerFrameViewportOffsetFromPageTarget(debugPort, pageTarget, targetID, targetURL); ok {
			return offset, true
		}
	}
	return rpaDesignerFrameViewportOffset{}, false
}

func rpaDesignerFrameViewportOffsetFromPageTarget(debugPort int, pageTarget windowSyncTarget, targetID string, targetURL string) (rpaDesignerFrameViewportOffset, bool) {
	if !rpaDesignerTargetInjectable(pageTarget) {
		return rpaDesignerFrameViewportOffset{}, false
	}
	runtimeOffsets := rpaDesignerRuntimeFrameOffsets(debugPort, pageTarget)
	runtimeMatch, hasRuntimeMatch := rpaDesignerMatchRuntimeFrameOffset(runtimeOffsets, targetURL)
	if frameTreeResult, err := rpaDesignerCallTarget(debugPort, pageTarget, "Page.getFrameTree", nil); err == nil {
		frameTree := anyMapFromAny(frameTreeResult["frameTree"])
		if frame, ok := rpaDesignerFindCDPFrame(frameTree, targetID, targetURL); ok {
			frameID := strings.TrimSpace(stringFromAny(frame["id"]))
			if frameID != "" {
				if offset, ok := rpaDesignerFrameOffsetByFrameID(debugPort, pageTarget, frameID); ok {
					offset.Matched = true
					offset.FrameID = frameID
					offset.FrameURL = firstNonEmptyString(stringFromAny(frame["url"]), targetURL)
					offset.FrameTitle = firstNonEmptyString(stringFromAny(frame["name"]), runtimeMatch.FrameTitle)
					offset.ParentURL = firstNonEmptyString(pageTarget.Url, runtimeMatch.ParentURL)
					offset.ParentTitle = firstNonEmptyString(pageTarget.Title, runtimeMatch.ParentTitle)
					offset.Source = "cdp-frame-owner"
					if hasRuntimeMatch {
						offset.Selector = runtimeMatch.Selector
						offset.Src = runtimeMatch.Src
						offset.ParentScrollX = runtimeMatch.ParentScrollX
						offset.ParentScrollY = runtimeMatch.ParentScrollY
						if offset.Width == 0 {
							offset.Width = runtimeMatch.Width
						}
						if offset.Height == 0 {
							offset.Height = runtimeMatch.Height
						}
					}
					return offset, true
				}
			}
		}
	}
	if hasRuntimeMatch {
		runtimeMatch.Matched = true
		return runtimeMatch, true
	}
	return rpaDesignerFrameViewportOffset{}, false
}

func rpaDesignerFindCDPFrame(frameTree map[string]any, targetID string, targetURL string) (map[string]any, bool) {
	if len(frameTree) == 0 {
		return nil, false
	}
	frame := anyMapFromAny(frameTree["frame"])
	if len(frame) > 0 && rpaDesignerFrameMatchesTarget(frame, targetID, targetURL) {
		return frame, true
	}
	for _, child := range anySliceFromAny(frameTree["childFrames"]) {
		childTree := anyMapFromAny(child)
		if match, ok := rpaDesignerFindCDPFrame(childTree, targetID, targetURL); ok {
			return match, true
		}
	}
	return nil, false
}

func rpaDesignerFrameMatchesTarget(frame map[string]any, targetID string, targetURL string) bool {
	frameID := strings.TrimSpace(stringFromAny(frame["id"]))
	frameURL := strings.TrimSpace(stringFromAny(frame["url"]))
	if targetID != "" && strings.EqualFold(frameID, targetID) {
		return true
	}
	return rpaDesignerSameFrameURL(frameURL, targetURL)
}

func rpaDesignerSameFrameURL(left string, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return false
	}
	if left == right {
		return true
	}
	normalize := func(value string) string {
		parsed, err := url.Parse(value)
		if err != nil {
			return value
		}
		parsed.Fragment = ""
		return parsed.String()
	}
	return normalize(left) == normalize(right)
}

func rpaDesignerFrameOffsetByFrameID(debugPort int, pageTarget windowSyncTarget, frameID string) (rpaDesignerFrameViewportOffset, bool) {
	frameID = strings.TrimSpace(frameID)
	if frameID == "" {
		return rpaDesignerFrameViewportOffset{}, false
	}
	_, _ = rpaDesignerCallTarget(debugPort, pageTarget, "DOM.enable", nil)
	owner, err := rpaDesignerCallTarget(debugPort, pageTarget, "DOM.getFrameOwner", map[string]any{"frameId": frameID})
	if err != nil {
		return rpaDesignerFrameViewportOffset{}, false
	}
	params := map[string]any{}
	if backendNodeID := intFromAnyWithDefault(owner["backendNodeId"], 0); backendNodeID > 0 {
		params["backendNodeId"] = backendNodeID
	} else if nodeID := intFromAnyWithDefault(owner["nodeId"], 0); nodeID > 0 {
		params["nodeId"] = nodeID
	} else {
		return rpaDesignerFrameViewportOffset{}, false
	}
	box, err := rpaDesignerCallTarget(debugPort, pageTarget, "DOM.getBoxModel", params)
	if err != nil {
		return rpaDesignerFrameViewportOffset{}, false
	}
	x, y, width, height, ok := rpaDesignerRectFromBoxModel(anyMapFromAny(box["model"]))
	if !ok {
		return rpaDesignerFrameViewportOffset{}, false
	}
	scrollX, scrollY := rpaDesignerPageScrollOffset(debugPort, pageTarget)
	return rpaDesignerFrameViewportOffset{
		Matched:       true,
		X:             x,
		Y:             y,
		Width:         width,
		Height:        height,
		ParentScrollX: scrollX,
		ParentScrollY: scrollY,
		FrameID:       frameID,
		ParentURL:     pageTarget.Url,
		ParentTitle:   pageTarget.Title,
		Source:        "cdp-frame-owner",
	}, true
}

func rpaDesignerRectFromBoxModel(model map[string]any) (float64, float64, float64, float64, bool) {
	points := anySliceFromAny(model["content"])
	if len(points) < 8 {
		points = anySliceFromAny(model["border"])
	}
	if len(points) < 8 {
		return 0, 0, 0, 0, false
	}
	minX := floatFromAny(points[0])
	maxX := minX
	minY := floatFromAny(points[1])
	maxY := minY
	for index := 0; index+1 < len(points); index += 2 {
		x := floatFromAny(points[index])
		y := floatFromAny(points[index+1])
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	return minX, minY, maxX - minX, maxY - minY, true
}

func rpaDesignerPageScrollOffset(debugPort int, pageTarget windowSyncTarget) (float64, float64) {
	result, err := rpaDesignerCallTarget(debugPort, pageTarget, "Runtime.evaluate", map[string]any{
		"expression":    `({ x: window.scrollX || 0, y: window.scrollY || 0 })`,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return 0, 0
	}
	value, _ := runtimeEvaluateValue(result).(map[string]any)
	if value == nil {
		return 0, 0
	}
	return floatFromAny(value["x"]), floatFromAny(value["y"])
}

func rpaDesignerRuntimeFrameOffsets(debugPort int, pageTarget windowSyncTarget) []rpaDesignerFrameViewportOffset {
	script := `(() => {
  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }
  function cssSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '#' + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let part = node.tagName.toLowerCase();
      for (const attr of ['data-testid', 'data-test', 'data-cy', 'name', 'title']) {
        const value = node.getAttribute(attr);
        if (value) {
          part += '[' + attr + '="' + String(value).replace(/"/g, '\\"') + '"]';
          break;
        }
      }
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(' > ');
  }

  return Array.from(document.querySelectorAll('iframe,frame')).map((frame, index) => {
    const rect = frame.getBoundingClientRect();
    return {
      index,
      x: rect.left,
      y: rect.top,
      width: rect.width,
      height: rect.height,
      parentScrollX: window.scrollX || 0,
      parentScrollY: window.scrollY || 0,
      parentUrl: String(window.location.href),
      parentTitle: document.title || '',
      selector: cssSelector(frame),
      src: frame.getAttribute('src') || '',
      frameUrl: frame.src || frame.getAttribute('src') || '',
      frameTitle: frame.getAttribute('title') || frame.getAttribute('name') || '',
      source: 'runtime-frame-scan'
    };
  });
})()`
	result, err := rpaDesignerCallTarget(debugPort, pageTarget, "Runtime.evaluate", map[string]any{
		"expression":    script,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil
	}
	rawItems := anySliceFromAny(runtimeEvaluateValue(result))
	offsets := make([]rpaDesignerFrameViewportOffset, 0, len(rawItems))
	for _, item := range rawItems {
		raw := anyMapFromAny(item)
		if len(raw) == 0 {
			continue
		}
		offsets = append(offsets, rpaDesignerFrameViewportOffset{
			Matched:       true,
			X:             floatFromAny(raw["x"]),
			Y:             floatFromAny(raw["y"]),
			Width:         floatFromAny(raw["width"]),
			Height:        floatFromAny(raw["height"]),
			ParentScrollX: floatFromAny(raw["parentScrollX"]),
			ParentScrollY: floatFromAny(raw["parentScrollY"]),
			FrameURL:      stringFromAny(raw["frameUrl"]),
			FrameTitle:    stringFromAny(raw["frameTitle"]),
			ParentURL:     stringFromAny(raw["parentUrl"]),
			ParentTitle:   stringFromAny(raw["parentTitle"]),
			Selector:      stringFromAny(raw["selector"]),
			Src:           stringFromAny(raw["src"]),
			Source:        firstNonEmptyString(stringFromAny(raw["source"]), "runtime-frame-scan"),
		})
	}
	return offsets
}

func rpaDesignerMatchRuntimeFrameOffset(offsets []rpaDesignerFrameViewportOffset, targetURL string) (rpaDesignerFrameViewportOffset, bool) {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return rpaDesignerFrameViewportOffset{}, false
	}
	for _, offset := range offsets {
		if rpaDesignerSameFrameURL(offset.FrameURL, targetURL) || rpaDesignerSameFrameURL(offset.Src, targetURL) {
			return offset, true
		}
	}
	return rpaDesignerFrameViewportOffset{}, false
}

func rpaDesignerApplyFrameOffsetToSelectorResult(result *RpaElementSelectorResult, offset rpaDesignerFrameViewportOffset) {
	if result == nil || !offset.Matched {
		return
	}
	framePath := rpaDesignerFramePathWithOffset(result.FramePath, offset)
	result.FramePath = framePath
	result.CoordinateSpace = "top-page-viewport"
	if result.FrameURL == "" {
		result.FrameURL = offset.FrameURL
	}
	if offset.ParentURL != "" {
		result.PageURL = offset.ParentURL
	}
	if offset.ParentTitle != "" {
		result.PageTitle = offset.ParentTitle
	}
	rpaDesignerApplyFrameOffsetToRect(result.BoundingRect, offset)
	for _, candidate := range result.SelectorCandidates {
		rects := anyMapSliceFromAny(candidate["rects"])
		for _, rect := range rects {
			rpaDesignerApplyFrameOffsetToRect(rect, offset)
		}
		if rects != nil {
			candidate["rects"] = rects
		}
		action := anyMapFromAny(candidate["selectorAction"])
		if len(action) > 0 {
			rpaDesignerApplyFrameOffsetToSelectorAction(action, offset, framePath)
			candidate["selectorAction"] = action
		}
		candidate["framePath"] = framePath
		candidate["coordinateSpace"] = "top-page-viewport"
	}
	rpaDesignerApplyFrameOffsetToSelectorAction(result.SelectorAction, offset, framePath)
}

func rpaDesignerFramePathWithOffset(current []map[string]any, offset rpaDesignerFrameViewportOffset) []map[string]any {
	segment := rpaDesignerFramePathSegmentFromOffset(offset)
	if len(current) == 0 || rpaDesignerFramePathOnlyInaccessible(current) {
		return []map[string]any{segment}
	}
	if offset.Selector == "" && offset.FrameURL == "" {
		return current
	}
	if rpaDesignerFramePathContainsOffset(current, offset) {
		return current
	}
	out := make([]map[string]any, 0, len(current)+1)
	out = append(out, segment)
	out = append(out, current...)
	return out
}

func rpaDesignerFramePathOnlyInaccessible(path []map[string]any) bool {
	if len(path) == 0 {
		return true
	}
	for _, segment := range path {
		if !boolFromAny(segment["inaccessible"]) {
			return false
		}
		if strings.TrimSpace(stringFromAny(segment["selector"])) != "" || strings.TrimSpace(stringFromAny(segment["src"])) != "" || strings.TrimSpace(stringFromAny(segment["frameUrl"])) != "" {
			return false
		}
	}
	return true
}

func rpaDesignerFramePathContainsOffset(path []map[string]any, offset rpaDesignerFrameViewportOffset) bool {
	for _, segment := range path {
		if offset.Selector != "" && strings.TrimSpace(stringFromAny(segment["selector"])) == offset.Selector {
			return true
		}
		if offset.FrameURL != "" && rpaDesignerSameFrameURL(stringFromAny(segment["frameUrl"]), offset.FrameURL) {
			return true
		}
	}
	return false
}

func rpaDesignerFramePathSegmentFromOffset(offset rpaDesignerFrameViewportOffset) map[string]any {
	return map[string]any{
		"selector":        offset.Selector,
		"tagName":         "iframe",
		"src":             offset.Src,
		"frameId":         offset.FrameID,
		"frameUrl":        offset.FrameURL,
		"frameTitle":      offset.FrameTitle,
		"parentUrl":       offset.ParentURL,
		"parentTitle":     offset.ParentTitle,
		"x":               offset.X,
		"y":               offset.Y,
		"width":           offset.Width,
		"height":          offset.Height,
		"coordinateSpace": "top-page-viewport",
		"source":          offset.Source,
	}
}

func rpaDesignerApplyFrameOffsetToRect(rect map[string]any, offset rpaDesignerFrameViewportOffset) {
	if rect == nil || !offset.Matched {
		return
	}
	if strings.EqualFold(stringFromAny(rect["coordinateSpace"]), "top-page-viewport") {
		return
	}
	copyOriginal := func(sourceKey string, targetKey string) {
		if _, exists := rect[targetKey]; exists {
			return
		}
		if value, exists := rect[sourceKey]; exists {
			rect[targetKey] = value
		}
	}
	copyOriginal("x", "targetViewportX")
	copyOriginal("y", "targetViewportY")
	copyOriginal("left", "targetViewportLeft")
	copyOriginal("top", "targetViewportTop")
	copyOriginal("centerX", "targetViewportCenterX")
	copyOriginal("centerY", "targetViewportCenterY")
	for _, key := range []string{"x", "left", "right", "centerX"} {
		if value, ok := rpaDesignerNumberFromAny(rect[key]); ok {
			rect[key] = value + offset.X
		}
	}
	for _, key := range []string{"y", "top", "bottom", "centerY"} {
		if value, ok := rpaDesignerNumberFromAny(rect[key]); ok {
			rect[key] = value + offset.Y
		}
	}
	if left, ok := rpaDesignerNumberFromAny(rect["left"]); ok {
		rect["pageX"] = left + offset.ParentScrollX
	} else if x, ok := rpaDesignerNumberFromAny(rect["x"]); ok {
		rect["pageX"] = x + offset.ParentScrollX
	}
	if top, ok := rpaDesignerNumberFromAny(rect["top"]); ok {
		rect["pageY"] = top + offset.ParentScrollY
	} else if y, ok := rpaDesignerNumberFromAny(rect["y"]); ok {
		rect["pageY"] = y + offset.ParentScrollY
	}
	rect["coordinateSpace"] = "top-page-viewport"
	rect["frameOffsetX"] = offset.X
	rect["frameOffsetY"] = offset.Y
	rect["frameOffsetSource"] = offset.Source
}

func rpaDesignerApplyFrameOffsetToSelectorAction(action map[string]any, offset rpaDesignerFrameViewportOffset, framePath []map[string]any) {
	if action == nil || !offset.Matched {
		return
	}
	clickPoint := anyMapFromAny(action["clickPoint"])
	if len(clickPoint) > 0 && !strings.EqualFold(stringFromAny(clickPoint["coordinateSpace"]), "top-page-viewport") {
		if value, ok := rpaDesignerNumberFromAny(clickPoint["x"]); ok {
			clickPoint["targetViewportX"] = value
			clickPoint["x"] = value + offset.X
		}
		if value, ok := rpaDesignerNumberFromAny(clickPoint["y"]); ok {
			clickPoint["targetViewportY"] = value
			clickPoint["y"] = value + offset.Y
		}
		if x, ok := rpaDesignerNumberFromAny(clickPoint["x"]); ok {
			clickPoint["pageX"] = x + offset.ParentScrollX
		}
		if y, ok := rpaDesignerNumberFromAny(clickPoint["y"]); ok {
			clickPoint["pageY"] = y + offset.ParentScrollY
		}
		clickPoint["coordinateSpace"] = "top-page-viewport"
		action["clickPoint"] = clickPoint
	}
	action["needsFrameSwitch"] = true
	action["coordinateSpace"] = "top-page-viewport"
	action["frameOffset"] = rpaDesignerFrameOffsetMap(offset)
	if len(framePath) > 0 {
		action["framePath"] = framePath
	}
}

func rpaDesignerDecorateRecorderEventFrame(event map[string]any, offset rpaDesignerFrameViewportOffset) {
	if event == nil || !offset.Matched {
		return
	}
	framePath := anyMapSliceFromAny(event["framePath"])
	if len(framePath) == 0 || rpaDesignerFramePathOnlyInaccessible(framePath) {
		event["framePath"] = []map[string]any{rpaDesignerFramePathSegmentFromOffset(offset)}
	}
	event["coordinateSpace"] = "top-page-viewport"
	event["frameOffset"] = rpaDesignerFrameOffsetMap(offset)
}

func rpaDesignerFrameOffsetMap(offset rpaDesignerFrameViewportOffset) map[string]any {
	return map[string]any{
		"x":             offset.X,
		"y":             offset.Y,
		"width":         offset.Width,
		"height":        offset.Height,
		"parentScrollX": offset.ParentScrollX,
		"parentScrollY": offset.ParentScrollY,
		"frameId":       offset.FrameID,
		"frameUrl":      offset.FrameURL,
		"frameTitle":    offset.FrameTitle,
		"parentUrl":     offset.ParentURL,
		"parentTitle":   offset.ParentTitle,
		"selector":      offset.Selector,
		"src":           offset.Src,
		"source":        offset.Source,
	}
}

func rpaDesignerNumberFromAny(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func rpaDesignerRecorderRemoveTargetScripts(session *rpaDesignerTargetSession) {
	if session == nil {
		return
	}
	if session.RecorderScriptID != "" && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		_, _ = cdpCallWebSocket(session.Target.WebSocketURL, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": session.RecorderScriptID})
		session.RecorderScriptID = ""
	} else if session.RecorderScriptID != "" && session.Target.BrowserSession {
		_, _ = cdpCallBrowserTarget(session.DebugPort, session.Target.Id, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": session.RecorderScriptID})
		session.RecorderScriptID = ""
	}
	for key, targetScript := range session.RecorderTargetScripts {
		if strings.TrimSpace(targetScript.ScriptID) != "" && strings.TrimSpace(targetScript.WebSocketURL) != "" {
			if targetScript.BrowserSession {
				_, _ = cdpCallBrowserTarget(targetScript.DebugPort, targetScript.TargetID, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": targetScript.ScriptID})
			} else {
				_, _ = cdpCallWebSocket(targetScript.WebSocketURL, "Page.removeScriptToEvaluateOnNewDocument", map[string]any{"identifier": targetScript.ScriptID})
			}
		}
		delete(session.RecorderTargetScripts, key)
	}
	session.RecorderTargetScripts = make(map[string]rpaDesignerRecorderTargetScript)
}

func rpaDesignerTargetKey(target windowSyncTarget) string {
	if key := strings.TrimSpace(target.Id); key != "" {
		return key
	}
	return strings.TrimSpace(target.WebSocketURL)
}

func rpaDesignerRecorderSortEvents(events []map[string]any) {
	sort.SliceStable(events, func(i, j int) bool {
		left := strings.TrimSpace(stringFromAny(events[i]["timestamp"]))
		right := strings.TrimSpace(stringFromAny(events[j]["timestamp"]))
		if left == right {
			return strings.TrimSpace(stringFromAny(events[i]["id"])) < strings.TrimSpace(stringFromAny(events[j]["id"]))
		}
		return left < right
	})
}

func rpaDesignerRecorderDownloadMonitorStart(profileID string, debugPort int) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" || debugPort <= 0 {
		return
	}
	rpaDesignerRecorderDownloadMonitors.mu.Lock()
	if current := rpaDesignerRecorderDownloadMonitors.monitors[profileID]; current != nil && current.debugPort == debugPort {
		rpaDesignerRecorderDownloadMonitors.mu.Unlock()
		return
	} else if current != nil && current.cancel != nil {
		current.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	monitor := &rpaDesignerRecorderDownloadMonitor{
		profileID:   profileID,
		debugPort:   debugPort,
		cancel:      cancel,
		eventByGUID: make(map[string]map[string]any),
	}
	rpaDesignerRecorderDownloadMonitors.monitors[profileID] = monitor
	rpaDesignerRecorderDownloadMonitors.mu.Unlock()
	go rpaDesignerRecorderDownloadMonitorRun(ctx, monitor)
}

func rpaDesignerRecorderDownloadMonitorStop(profileID string) []map[string]any {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return []map[string]any{}
	}
	rpaDesignerRecorderDownloadMonitors.mu.Lock()
	monitor := rpaDesignerRecorderDownloadMonitors.monitors[profileID]
	delete(rpaDesignerRecorderDownloadMonitors.monitors, profileID)
	rpaDesignerRecorderDownloadMonitors.mu.Unlock()
	if monitor == nil {
		return []map[string]any{}
	}
	if monitor.cancel != nil {
		monitor.cancel()
	}
	return monitor.snapshotEvents()
}

func rpaDesignerRecorderDownloadMonitorEvents(profileID string) []map[string]any {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return []map[string]any{}
	}
	rpaDesignerRecorderDownloadMonitors.mu.Lock()
	monitor := rpaDesignerRecorderDownloadMonitors.monitors[profileID]
	rpaDesignerRecorderDownloadMonitors.mu.Unlock()
	if monitor == nil {
		return []map[string]any{}
	}
	return monitor.snapshotEvents()
}

func rpaDesignerRecorderDownloadMonitorRun(ctx context.Context, monitor *rpaDesignerRecorderDownloadMonitor) {
	if monitor == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			fmt.Printf("RPA designer download monitor recovered: %v\n", recovered)
		}
	}()
	defer rpaDesignerRecorderDownloadMonitorForget(monitor)
	wsURL, err := cdpBrowserWebSocketURL(monitor.debugPort)
	if err != nil {
		return
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	if err := conn.WriteJSON(cdpMessage{
		Id:     1,
		Method: "Browser.setDownloadBehavior",
		Params: map[string]any{
			"behavior":      "default",
			"eventsEnabled": true,
		},
	}); err != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		message := map[string]any{}
		if err := conn.ReadJSON(&message); err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			return
		}
		method := strings.TrimSpace(stringFromAny(message["method"]))
		params, _ := message["params"].(map[string]any)
		switch method {
		case "Browser.downloadWillBegin":
			monitor.recordDownloadWillBegin(params)
		case "Browser.downloadProgress":
			monitor.recordDownloadProgress(params)
		}
	}
}

func rpaDesignerRecorderDownloadMonitorForget(monitor *rpaDesignerRecorderDownloadMonitor) {
	if monitor == nil {
		return
	}
	rpaDesignerRecorderDownloadMonitors.mu.Lock()
	if rpaDesignerRecorderDownloadMonitors.monitors[monitor.profileID] == monitor {
		delete(rpaDesignerRecorderDownloadMonitors.monitors, monitor.profileID)
	}
	rpaDesignerRecorderDownloadMonitors.mu.Unlock()
}

func cdpBrowserWebSocketURL(debugPort int) (string, error) {
	if debugPort <= 0 {
		return "", fmt.Errorf("CDP debug port 无效")
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", debugPort))
	if err != nil {
		return "", fmt.Errorf("CDP /json/version 请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var version cdpBrowserVersion
	if err := json.Unmarshal(body, &version); err != nil {
		return "", fmt.Errorf("CDP browser target 解析失败: %w", err)
	}
	wsURL := strings.TrimSpace(version.WebSocketDebuggerUrl)
	if wsURL == "" {
		return "", fmt.Errorf("未找到浏览器级 WebSocket 调试地址")
	}
	return wsURL, nil
}

func cdpCallBrowserTarget(debugPort int, targetID string, method string, params map[string]any) (map[string]any, error) {
	return cdpCallBrowserTargetWithTimeout(debugPort, targetID, method, params, cdpPooledCommandTimeout)
}

func cdpCallBrowserTargetWithTimeout(debugPort int, targetID string, method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return nil, fmt.Errorf("CDP target ID 为空")
	}
	if timeout <= 0 {
		timeout = cdpPooledCommandTimeout
	}
	wsURL, err := cdpBrowserWebSocketURL(debugPort)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("浏览器级 WebSocket 连接失败: %w", err)
	}
	defer conn.Close()

	nextID := 1
	send := func(method string, params map[string]any, sessionID string) (map[string]any, error) {
		id := nextID
		nextID++
		_ = conn.SetWriteDeadline(time.Now().Add(cdpPooledCommandTimeout))
		if err := conn.WriteJSON(cdpMessage{Id: id, Method: method, Params: params, SessionID: sessionID}); err != nil {
			return nil, fmt.Errorf("CDP 命令发送失败: %w", err)
		}
		deadline := time.Now().Add(timeout)
		for {
			_ = conn.SetReadDeadline(deadline)
			var resp cdpResponse
			if err := conn.ReadJSON(&resp); err != nil {
				return nil, fmt.Errorf("CDP 响应读取失败: %w", err)
			}
			if resp.Id != id {
				continue
			}
			if resp.Error != nil {
				return nil, fmt.Errorf("CDP 错误: %s", resp.Error.Message)
			}
			return resp.Result, nil
		}
	}

	attach, err := send("Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true}, "")
	if err != nil {
		return nil, err
	}
	sessionID := strings.TrimSpace(stringFromAny(attach["sessionId"]))
	if sessionID == "" {
		return nil, fmt.Errorf("CDP attach 未返回 sessionId")
	}
	defer func() {
		_, _ = send("Target.detachFromTarget", map[string]any{"sessionId": sessionID}, "")
	}()
	return send(method, params, sessionID)
}

func rpaDesignerCallTarget(debugPort int, target windowSyncTarget, method string, params map[string]any) (map[string]any, error) {
	return rpaDesignerCallTargetWithTimeout(debugPort, target, method, params, cdpPooledCommandTimeout)
}

func rpaDesignerCallTargetWithTimeout(debugPort int, target windowSyncTarget, method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	if target.BrowserSession {
		return cdpCallBrowserTargetWithTimeout(debugPort, target.Id, method, params, timeout)
	}
	return cdpCallWebSocketWithTimeout(target.WebSocketURL, method, params, timeout)
}

func rpaDesignerCallTargetScript(target rpaDesignerRecorderTargetScript, method string, params map[string]any) (map[string]any, error) {
	if target.BrowserSession {
		return cdpCallBrowserTarget(target.DebugPort, target.TargetID, method, params)
	}
	return cdpCallWebSocket(target.WebSocketURL, method, params)
}

func rpaDesignerCallSelectorTargetScript(target rpaDesignerSelectorTargetScript, method string, params map[string]any) (map[string]any, error) {
	if target.BrowserSession {
		return cdpCallBrowserTarget(target.DebugPort, target.TargetID, method, params)
	}
	return cdpCallWebSocket(target.WebSocketURL, method, params)
}

func rpaDesignerEvaluateScriptOnTarget(debugPort int, target windowSyncTarget, expression string) (map[string]any, error) {
	result, err := rpaDesignerCallTarget(debugPort, target, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return result, nil
}

func rpaDesignerFetchCDPTargets(debugPort int, includeIframes bool) ([]windowSyncTarget, error) {
	if debugPort <= 0 {
		return nil, fmt.Errorf("CDP debug port 无效")
	}
	out := make([]windowSyncTarget, 0)
	seen := map[string]bool{}
	appendTarget := func(target windowSyncTarget) {
		if strings.TrimSpace(target.Id) == "" || seen[target.Id] {
			return
		}
		if !rpaDesignerCDPTargetTypeAllowed(target.Type, includeIframes) {
			return
		}
		seen[target.Id] = true
		out = append(out, target)
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json", debugPort))
	if err == nil {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		var targets []cdpTarget
		if json.Unmarshal(body, &targets) == nil {
			for _, target := range targets {
				wsURL := strings.TrimSpace(target.WebSocketDebuggerUrl)
				if wsURL == "" {
					continue
				}
				appendTarget(windowSyncTarget{
					Id:           strings.TrimSpace(target.Id),
					Type:         strings.TrimSpace(target.Type),
					Title:        strings.TrimSpace(target.Title),
					Url:          strings.TrimSpace(target.Url),
					Attached:     target.Attached,
					WebSocketURL: wsURL,
				})
			}
		}
	}

	if wsURL, err := cdpBrowserWebSocketURL(debugPort); err == nil {
		if result, err := cdpCallWebSocket(wsURL, "Target.getTargets", nil); err == nil {
			for _, item := range anySliceFromAny(result["targetInfos"]) {
				raw := anyMapFromAny(item)
				targetID := strings.TrimSpace(stringFromAny(raw["targetId"]))
				if targetID == "" || seen[targetID] {
					continue
				}
				targetType := strings.TrimSpace(stringFromAny(raw["type"]))
				if !rpaDesignerCDPTargetTypeAllowed(targetType, includeIframes) {
					continue
				}
				appendTarget(windowSyncTarget{
					Id:             targetID,
					Type:           targetType,
					Title:          strings.TrimSpace(stringFromAny(raw["title"])),
					Url:            strings.TrimSpace(stringFromAny(raw["url"])),
					Attached:       boolFromAny(raw["attached"]),
					BrowserSession: true,
				})
			}
		}
	}

	if len(out) == 0 {
		if err != nil {
			return nil, fmt.Errorf("CDP targets 解析失败或为空: %w", err)
		}
		return nil, fmt.Errorf("CDP targets 解析失败或为空")
	}
	return out, nil
}

func rpaDesignerCDPTargetTypeAllowed(value string, includeIframes bool) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "page":
		return true
	case "iframe":
		return includeIframes
	default:
		return false
	}
}

func (monitor *rpaDesignerRecorderDownloadMonitor) recordDownloadWillBegin(params map[string]any) {
	if monitor == nil || params == nil {
		return
	}
	guid := strings.TrimSpace(stringFromAny(params["guid"]))
	if guid == "" {
		return
	}
	downloadURL := strings.TrimSpace(stringFromAny(params["url"]))
	filename := strings.TrimSpace(stringFromAny(params["suggestedFilename"]))
	event := map[string]any{
		"id":             "cdp-download-" + guid,
		"type":           "download-wait",
		"timestamp":      time.Now().Format(time.RFC3339Nano),
		"url":            downloadURL,
		"title":          "浏览器下载",
		"href":           downloadURL,
		"downloadName":   filename,
		"downloadGuid":   guid,
		"downloadSource": "cdp",
		"downloadState":  "started",
	}
	monitor.mu.Lock()
	monitor.eventByGUID[guid] = event
	monitor.events = append(monitor.events, event)
	monitor.trimLocked()
	monitor.mu.Unlock()
}

func (monitor *rpaDesignerRecorderDownloadMonitor) recordDownloadProgress(params map[string]any) {
	if monitor == nil || params == nil {
		return
	}
	guid := strings.TrimSpace(stringFromAny(params["guid"]))
	if guid == "" {
		return
	}
	state := strings.TrimSpace(stringFromAny(params["state"]))
	monitor.mu.Lock()
	event := monitor.eventByGUID[guid]
	if event == nil {
		event = map[string]any{
			"id":             "cdp-download-" + guid,
			"type":           "download-wait",
			"timestamp":      time.Now().Format(time.RFC3339Nano),
			"title":          "浏览器下载",
			"downloadGuid":   guid,
			"downloadSource": "cdp",
		}
		monitor.eventByGUID[guid] = event
		monitor.events = append(monitor.events, event)
	}
	event["downloadState"] = state
	event["receivedBytes"] = floatFromAny(params["receivedBytes"])
	event["totalBytes"] = floatFromAny(params["totalBytes"])
	if state == "completed" || state == "canceled" || state == "cancelled" {
		event["completedAt"] = time.Now().Format(time.RFC3339Nano)
	}
	monitor.trimLocked()
	monitor.mu.Unlock()
}

func (monitor *rpaDesignerRecorderDownloadMonitor) snapshotEvents() []map[string]any {
	if monitor == nil {
		return []map[string]any{}
	}
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	out := make([]map[string]any, 0, len(monitor.events))
	for _, event := range monitor.events {
		out = append(out, cloneAnyMap(event))
	}
	return out
}

func (monitor *rpaDesignerRecorderDownloadMonitor) trimLocked() {
	if monitor == nil || len(monitor.events) <= 500 {
		return
	}
	removeCount := len(monitor.events) - 500
	for _, event := range monitor.events[:removeCount] {
		guid := strings.TrimSpace(stringFromAny(event["downloadGuid"]))
		if guid != "" {
			delete(monitor.eventByGUID, guid)
		}
	}
	monitor.events = monitor.events[removeCount:]
}

func floatFromAny(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case json.Number:
		number, _ := typed.Float64()
		return number
	case string:
		number, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number
	default:
		return 0
	}
}

func (a *App) RpaDesignerRunHistoryList(input RpaDesignerRunHistoryInput) (*RpaDesignerRunHistoryListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerRunsFiltered(rpa.DesignerRunListFilter{
		WorkflowID: workflowID,
		Status:     input.Status,
		Keyword:    input.Keyword,
		Before:     input.Before,
		Limit:      input.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerRunHistoryItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerRunHistoryItemFromRecord(record))
	}
	return &RpaDesignerRunHistoryListResult{Runs: out}, nil
}

func (a *App) RpaDesignerRunHistoryPrune(input RpaDesignerRunHistoryPruneInput) (*RpaDesignerRunHistoryPruneResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	deleted, err := dao.PruneDesignerRunsFiltered(rpa.DesignerRunPruneFilter{
		WorkflowID: workflowID,
		Keep:       input.Keep,
		Status:     input.Status,
		Before:     input.Before,
		Keyword:    input.Keyword,
	})
	if err != nil {
		return nil, err
	}
	a.reconcileRpaAssistantRunLinks()
	return &RpaDesignerRunHistoryPruneResult{Deleted: deleted}, nil
}

func (a *App) RpaDesignerRunHistoryGet(input RpaDesignerRunIDInput) (*RpaDesignerRunResult, error) {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return nil, fmt.Errorf("Designer 运行 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, _, err := dao.GetDesignerRunCompact(runID, 0)
	if err != nil {
		return nil, err
	}
	var result RpaDesignerRunResult
	if err := json.Unmarshal([]byte(record.ResultJSON), &result); err != nil {
		return nil, fmt.Errorf("Designer 运行结果解析失败: %w", err)
	}
	if strings.TrimSpace(result.RunID) == "" {
		result.RunID = record.RunID
	}
	if strings.TrimSpace(result.WorkflowID) == "" {
		result.WorkflowID = record.WorkflowID
	}
	return &result, nil
}

func (a *App) RpaDesignerStorageSnapshotGet(input RpaDesignerStorageSnapshotInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	snapshot, err := dao.GetDesignerStorageSnapshot(workflowID)
	if err != nil {
		return nil, err
	}
	storage := map[string]interface{}{}
	if strings.TrimSpace(snapshot.StorageJSON) != "" {
		_ = json.Unmarshal([]byte(snapshot.StorageJSON), &storage)
	}
	storage = a.rpaDesignerUnprotectStorage(workflowID, storage)
	return &RpaDesignerStorageSnapshotResult{
		WorkflowID:   snapshot.WorkflowID,
		Storage:      storage,
		UpdatedRunID: snapshot.UpdatedRunID,
		UpdatedAt:    snapshot.UpdatedAt,
	}, nil
}

func (a *App) RpaDesignerStorageSnapshotSave(input RpaDesignerStorageSnapshotSaveInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	storage := normalizeRpaDesignerStorage(input.Storage)
	storageJSON := rpaDesignerMarshalJSON(a.rpaDesignerProtectStorage(workflowID, storage), "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	updatedRunID := fmt.Sprintf("manual-%d", time.Now().UnixNano())
	if _, err := dao.SaveDesignerStorageSnapshot(rpa.DesignerStorageInput{
		WorkflowID:   workflowID,
		StorageJSON:  storageJSON,
		UpdatedRunID: updatedRunID,
		UpdatedAt:    time.Now().Format(time.RFC3339Nano),
		Source:       input.Source,
	}); err != nil {
		return nil, err
	}
	return a.RpaDesignerStorageSnapshotGet(RpaDesignerStorageSnapshotInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerStorageVersionList(input RpaDesignerStorageVersionListInput) (*RpaDesignerStorageVersionListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerStorageVersions(workflowID, input.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerStorageVersionItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerStorageVersionItemFromRecord(record))
	}
	return &RpaDesignerStorageVersionListResult{Versions: out}, nil
}

func (a *App) RpaDesignerStorageVersionRestore(input RpaDesignerStorageVersionRestoreInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	versionID := strings.TrimSpace(input.VersionID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	if versionID == "" {
		return nil, fmt.Errorf("存储版本 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	if _, err := dao.RestoreDesignerStorageVersion(workflowID, versionID); err != nil {
		return nil, err
	}
	return a.RpaDesignerStorageSnapshotGet(RpaDesignerStorageSnapshotInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerStorageVersionPrune(input RpaDesignerStorageVersionPruneInput) (*RpaDesignerStorageVersionPruneResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	deleted, err := dao.PruneDesignerStorageVersionsFiltered(rpa.DesignerStorageVersionPruneFilter{
		WorkflowID: workflowID,
		Keep:       input.Keep,
		Source:     input.Source,
		Before:     input.Before,
	})
	if err != nil {
		return nil, err
	}
	return &RpaDesignerStorageVersionPruneResult{Deleted: deleted}, nil
}

func (a *App) RpaDesignerSettingsGet(input RpaDesignerSettingsInput) (*RpaDesignerSettingsResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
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
	return &RpaDesignerSettingsResult{
		WorkflowID: record.WorkflowID,
		Settings:   normalizeRpaDesignerSettings(settings),
		UpdatedAt:  record.UpdatedAt,
	}, nil
}

func (a *App) RpaDesignerSettingsSave(input RpaDesignerSettingsSaveInput) (*RpaDesignerSettingsResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	settings := normalizeRpaDesignerSettings(input.Settings)
	settingsJSON := rpaDesignerMarshalJSON(settings, "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	if _, err := dao.SaveDesignerSettings(rpa.DesignerSettingsInput{
		WorkflowID:   workflowID,
		SettingsJSON: settingsJSON,
		UpdatedAt:    time.Now().Format(time.RFC3339Nano),
	}); err != nil {
		return nil, err
	}
	a.refreshRpaSchedulerSoon()
	return a.RpaDesignerSettingsGet(RpaDesignerSettingsInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerEmailAccountTest(ctx context.Context, input RpaDesignerEmailAccountTestInput) (*RpaDesignerEmailAccountTestResult, error) {
	account := input.Account
	if account == nil {
		account = map[string]interface{}{}
	}
	email := strings.TrimSpace(firstNonEmptyString(account["email"], account["address"], account["username"]))
	if email == "" {
		return nil, fmt.Errorf("邮箱账号不能为空")
	}
	checkedAt := time.Now().Format(time.RFC3339Nano)
	method := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"], "auto")))
	if method == "" {
		method = "auto"
	}
	if method == "auto" {
		candidates := rpaDesignerEmailAccountAutoTestMethods(account)
		failures := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			result := rpaDesignerTestEmailAccountMethod(ctx, account, email, candidate, checkedAt)
			if result.OK {
				return result, nil
			}
			failures = append(failures, candidate+": "+result.Message)
		}
		return &RpaDesignerEmailAccountTestResult{
			OK:        false,
			Email:     email,
			Method:    "auto",
			Message:   "自动检测未找到可用查信方式；" + strings.Join(failures, "；"),
			CheckedAt: checkedAt,
		}, nil
	}
	return rpaDesignerTestEmailAccountMethod(ctx, account, email, method, checkedAt), nil
}

func rpaDesignerEmailAccountAutoTestMethods(account map[string]any) []string {
	methods := make([]string, 0, 4)
	add := func(method string) {
		for _, current := range methods {
			if current == method {
				return
			}
		}
		methods = append(methods, method)
	}
	if testedMethod := strings.ToLower(strings.TrimSpace(stringFromAny(account["testMethod"]))); testedMethod != "" && testedMethod != "auto" {
		add(testedMethod)
	}
	if configuredMethod := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"]))); configuredMethod != "" && configuredMethod != "auto" {
		add(configuredMethod)
	}
	if strings.TrimSpace(firstNonEmptyString(account["receiveUrl"], account["receiveApiUrl"], account["apiUrl"])) != "" {
		add("api")
	}
	if rpaDesignerEmailAccountPrefersIMAPOAuth(account) {
		add("imap")
	}
	if rpaDesignerEmailAccountPrefersOutlook(account) {
		add("outlook")
	}
	if rpaDesignerEmailAccountPrefersGraph(account) {
		add("graph")
	}
	hasOAuth := strings.TrimSpace(firstNonEmptyString(account["refreshToken"], account["imapRefreshToken"], account["graphRefreshToken"], account["outlookRefreshToken"])) != "" &&
		strings.TrimSpace(firstNonEmptyString(account["clientId"], account["imapClientId"], account["graphClientId"], account["outlookClientId"])) != ""
	if hasOAuth {
		add("imap")
		add("graph")
		add("outlook")
	}
	if strings.TrimSpace(firstNonEmptyString(account["password"], account["appPassword"])) != "" {
		add("imap")
	}
	if len(methods) == 0 {
		add("imap")
	}
	return methods
}

func rpaDesignerTestEmailAccountMethod(ctx context.Context, account map[string]any, email string, method string, checkedAt string) *RpaDesignerEmailAccountTestResult {
	if rpaDesignerEmailCheckMethodIsOutlook(method) {
		if _, err := rpaDesignerOutlookFetchMessages(ctx, account, map[string]any{"outlookFetchLimit": 1}); err != nil {
			return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: "outlook", Message: err.Error(), CheckedAt: checkedAt}
		}
		return &RpaDesignerEmailAccountTestResult{OK: true, Email: email, Method: "outlook", Message: "Outlook REST 邮箱访问成功", CheckedAt: checkedAt}
	}
	if method == "graph" || method == "microsoft-graph" {
		if _, err := rpaDesignerGraphFetchMessages(ctx, account, map[string]any{"graphFetchLimit": 1}); err != nil {
			return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: "graph", Message: err.Error(), CheckedAt: checkedAt}
		}
		return &RpaDesignerEmailAccountTestResult{OK: true, Email: email, Method: "graph", Message: "Microsoft Graph 邮箱访问成功", CheckedAt: checkedAt}
	}
	if method == "api" {
		receiveURL := strings.TrimSpace(firstNonEmptyString(account["receiveUrl"], account["receiveApiUrl"], account["apiUrl"]))
		if receiveURL == "" {
			return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: "api", Message: "API 查信需要配置 receiveUrl", CheckedAt: checkedAt}
		}
		service := cloneAnyMap(account)
		service["receiveUrl"] = receiveURL
		service["httpTimeoutMs"] = rpaDesignerConfigInt(account, "httpTimeoutMs", 10000)
		sessionID := strings.TrimSpace(firstNonEmptyString(account["sessionId"], account["accountId"], account["id"], email))
		rendered := rpaDesignerRenderEmailServiceTemplateValues(service, email, sessionID)
		if _, err := rpaDesignerEmailAPICall(ctx, rendered, "receive"); err != nil {
			return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: "api", Message: err.Error(), CheckedAt: checkedAt}
		}
		return &RpaDesignerEmailAccountTestResult{OK: true, Email: email, Method: "api", Message: "收信 API 可访问", CheckedAt: checkedAt}
	}
	if method != "imap" {
		return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: method, Message: "未知查信方式: " + method, CheckedAt: checkedAt}
	}
	if err := rpaDesignerIMAPLoginTest(ctx, account); err != nil {
		return &RpaDesignerEmailAccountTestResult{OK: false, Email: email, Method: "imap", Message: err.Error(), CheckedAt: checkedAt}
	}
	return &RpaDesignerEmailAccountTestResult{OK: true, Email: email, Method: "imap", Message: "IMAP 登录与 INBOX 访问成功", CheckedAt: checkedAt}
}

func (a *App) RpaDesignerEmailServiceTest(ctx context.Context, input RpaDesignerEmailServiceTestInput) (*RpaDesignerEmailServiceTestResult, error) {
	service := input.Service
	if service == nil {
		service = map[string]interface{}{}
	}
	checkedAt := time.Now().Format(time.RFC3339Nano)
	if rpaDesignerLemonMailConfigMeaningful(service) {
		domains, err := rpaDesignerLemonMailFetchDomains(ctx, service)
		if err != nil {
			return &RpaDesignerEmailServiceTestResult{OK: false, Method: "lemon-mail-login", Message: err.Error(), CheckedAt: checkedAt}, nil
		}
		return &RpaDesignerEmailServiceTestResult{OK: true, Method: "lemon-mail-login", Message: "Lemon Mail 登录成功，已读取当前账号可用域名", Domains: domains, CheckedAt: checkedAt}, nil
	}
	email := ""
	sessionID := ""
	if rpaDesignerCloudflareTempEmailConfigMeaningful(service) {
		if domain := rpaDesignerFirstCloudflareTempEmailDomain(service); domain != "" {
			createdEmail, createdSessionID, err := rpaDesignerCloudflareTempEmailCreate(ctx, service)
			if err != nil {
				return &RpaDesignerEmailServiceTestResult{OK: false, Method: "cloudflare-temp-create", Message: err.Error(), CheckedAt: checkedAt}, nil
			}
			email = createdEmail
			sessionID = createdSessionID
		}
		targetEmail := email
		if targetEmail == "" {
			targetEmail = rpaDesignerNormalizeEmailAddress(firstNonEmptyString(service["receiveMailbox"], service["targetEmail"], service["email"]))
		}
		if targetEmail != "" {
			if _, err := rpaDesignerCloudflareTempEmailListMessages(ctx, service, targetEmail, map[string]any{"mailLimit": 1}); err != nil {
				return &RpaDesignerEmailServiceTestResult{OK: false, Email: email, SessionID: sessionID, Method: "cloudflare-temp-list", Message: err.Error(), CheckedAt: checkedAt}, nil
			}
			return &RpaDesignerEmailServiceTestResult{OK: true, Email: email, SessionID: sessionID, Method: "cloudflare-temp", Message: "Cloudflare Temp Email 创建/查信接口可访问", CheckedAt: checkedAt}, nil
		}
		if _, err := rpaDesignerCloudflareTempEmailRequest(ctx, service, "/admin/mails", http.MethodGet, nil, url.Values{"limit": []string{"1"}, "offset": []string{"0"}}); err != nil {
			return &RpaDesignerEmailServiceTestResult{OK: false, Method: "cloudflare-temp-list", Message: err.Error(), CheckedAt: checkedAt}, nil
		}
		return &RpaDesignerEmailServiceTestResult{OK: true, Method: "cloudflare-temp-list", Message: "Cloudflare Temp Email 查信接口可访问", CheckedAt: checkedAt}, nil
	}
	if strings.TrimSpace(firstNonEmptyString(service["createUrl"], service["createApiUrl"], service["apiUrl"], service["url"])) != "" {
		response, err := rpaDesignerEmailAPICall(ctx, service, "create")
		if err != nil {
			return &RpaDesignerEmailServiceTestResult{OK: false, Method: "create-api", Message: err.Error(), CheckedAt: checkedAt}, nil
		}
		emailPath := strings.TrimSpace(firstNonEmptyString(service["emailPath"], "email"))
		sessionIDPath := strings.TrimSpace(firstNonEmptyString(service["sessionIdPath"], "sessionId"))
		email = rpaDesignerEmailAddressFromCreateResponse(response, emailPath)
		sessionID = rpaDesignerEmailSessionIDFromCreateResponse(response, sessionIDPath)
		if email == "" {
			return &RpaDesignerEmailServiceTestResult{OK: false, Method: "create-api", Message: "创建邮箱 API 可访问，但未按 emailPath 提取到邮箱地址", CheckedAt: checkedAt}, nil
		}
	}
	if receiveURL := strings.TrimSpace(firstNonEmptyString(service["receiveUrl"], service["receiveApiUrl"])); receiveURL != "" {
		rendered := rpaDesignerRenderEmailServiceTemplateValues(service, email, sessionID)
		if _, err := rpaDesignerEmailAPICall(ctx, rendered, "receive"); err != nil {
			return &RpaDesignerEmailServiceTestResult{OK: false, Email: email, SessionID: sessionID, Method: "receive-api", Message: err.Error(), CheckedAt: checkedAt}, nil
		}
		return &RpaDesignerEmailServiceTestResult{OK: true, Email: email, SessionID: sessionID, Method: "receive-api", Message: "邮箱服务创建/收信 API 可访问", CheckedAt: checkedAt}, nil
	}
	if email != "" {
		return &RpaDesignerEmailServiceTestResult{OK: true, Email: email, SessionID: sessionID, Method: "create-api", Message: "创建邮箱 API 可访问", CheckedAt: checkedAt}, nil
	}
	return &RpaDesignerEmailServiceTestResult{OK: false, Method: "api", Message: "请至少配置 createUrl 或 receiveUrl", CheckedAt: checkedAt}, nil
}

func (a *App) RpaDesignerPackageList(input RpaDesignerPackageListInput) (*RpaDesignerPackageListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerPackages(workflowID)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerPackageItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerPackageItemFromRecord(record))
	}
	return &RpaDesignerPackageListResult{Packages: out}, nil
}

func (a *App) RpaDesignerPackageSave(input RpaDesignerPackageSaveInput) (*RpaDesignerPackageItem, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.SaveDesignerPackage(rpa.DesignerPackageInput{
		PackageID:      input.PackageID,
		WorkflowID:     workflowID,
		Name:           input.Name,
		Description:    input.Description,
		PackageType:    input.PackageType,
		DefinitionJSON: input.DefinitionJSON,
	})
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPackageItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPackageCopy(input RpaDesignerPackageIDInput) (*RpaDesignerPackageItem, error) {
	packageID := strings.TrimSpace(input.PackageID)
	if packageID == "" {
		return nil, fmt.Errorf("Designer 包 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.CopyDesignerPackage(packageID)
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPackageItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPackageDelete(input RpaDesignerPackageIDInput) error {
	packageID := strings.TrimSpace(input.PackageID)
	if packageID == "" {
		return fmt.Errorf("Designer 包 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	return dao.DeleteDesignerPackage(packageID)
}

func (a *App) RpaDesignerPlanList(input RpaDesignerPlanListInput) (*RpaDesignerPlanListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerPlans(workflowID)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerPlanItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerPlanItemFromRecord(record))
	}
	return &RpaDesignerPlanListResult{Plans: out}, nil
}

func (a *App) RpaDesignerPlanSave(input RpaDesignerPlanSaveInput) (*RpaDesignerPlanItem, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	triggerJSON := rpaDesignerMarshalJSON(input.Trigger, "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.SaveDesignerPlan(rpa.DesignerPlanInput{
		PlanID:      input.PlanID,
		WorkflowID:  workflowID,
		Name:        input.Name,
		Description: input.Description,
		PlanStatus:  input.PlanStatus,
		TriggerType: input.TriggerType,
		TriggerJSON: triggerJSON,
	})
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPlanItemFromRecord(*record)
	a.refreshRpaSchedulerSoon()
	return &item, nil
}

func (a *App) RpaDesignerPlanCopy(input RpaDesignerPlanIDInput) (*RpaDesignerPlanItem, error) {
	planID := strings.TrimSpace(input.PlanID)
	if planID == "" {
		return nil, fmt.Errorf("Designer 计划 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.CopyDesignerPlan(planID)
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPlanItemFromRecord(*record)
	a.refreshRpaSchedulerSoon()
	return &item, nil
}

func (a *App) RpaDesignerPlanDelete(input RpaDesignerPlanIDInput) error {
	planID := strings.TrimSpace(input.PlanID)
	if planID == "" {
		return fmt.Errorf("Designer 计划 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	if err := dao.DeleteDesignerPlan(planID); err != nil {
		return err
	}
	a.refreshRpaSchedulerSoon()
	return nil
}

func (a *App) RpaDesignerPlanRunNow(input RpaDesignerPlanIDInput) (*RpaDesignerPlanRunNowResult, error) {
	planID := strings.TrimSpace(input.PlanID)
	if planID == "" {
		return nil, fmt.Errorf("Designer 计划 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	plan, err := dao.GetDesignerPlan(planID)
	if err != nil {
		return nil, err
	}
	if a.rpaScheduler == nil {
		a.rpaScheduler = newRpaScheduler(a)
	}
	state, err := a.rpaScheduler.TriggerDesignerPlanNow(planID)
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPlanItemFromRecord(*plan)
	return &RpaDesignerPlanRunNowResult{
		Plan:  item,
		State: rpaSchedulerStateToView(*state),
	}, nil
}

func (a *App) RpaDesignerWorkflowVersionList(input RpaDesignerWorkflowVersionListInput) (*RpaDesignerWorkflowVersionListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerWorkflowVersions(workflowID, input.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerWorkflowVersionItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerWorkflowVersionItemFromRecord(record))
	}
	return &RpaDesignerWorkflowVersionListResult{Versions: out}, nil
}

func (a *App) RpaDesignerWorkflowVersionSave(input RpaDesignerWorkflowVersionSaveInput) (*RpaDesignerWorkflowVersionItem, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	if _, err := parseRpaDesignerWorkflowDefinition(input.DefinitionJSON); err != nil {
		return nil, err
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.SaveDesignerWorkflowVersion(rpa.DesignerWorkflowVersionInput{
		WorkflowID:      workflowID,
		Name:            input.Name,
		Remark:          input.Remark,
		Status:          input.Status,
		DefinitionJSON:  input.DefinitionJSON,
		SourceVersionID: input.SourceVersionID,
	})
	if err != nil {
		return nil, err
	}
	item := rpaDesignerWorkflowVersionItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerWorkflowVersionRestore(input RpaDesignerWorkflowVersionRestoreInput) (*RpaDesignerWorkflowVersionRestoreResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	versionID := strings.TrimSpace(input.VersionID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	if versionID == "" {
		return nil, fmt.Errorf("Designer 工作流版本 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	workflow, version, err := dao.RestoreDesignerWorkflowVersion(workflowID, versionID)
	if err != nil {
		return nil, err
	}
	return &RpaDesignerWorkflowVersionRestoreResult{
		Workflow: rpaDesignerWorkflowSnapshotFromRecord(*workflow),
		Version:  rpaDesignerWorkflowVersionItemFromRecord(*version),
	}, nil
}

func (a *App) RpaDesignerWorkflowVersionDelete(input RpaDesignerWorkflowVersionIDInput) error {
	versionID := strings.TrimSpace(input.VersionID)
	if versionID == "" {
		return fmt.Errorf("Designer 工作流版本 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	return dao.DeleteDesignerWorkflowVersion(versionID)
}

func (a *App) emitRpaDesignerRunEvent(event RpaDesignerRunEvent) {
	if a == nil || strings.TrimSpace(event.RunID) == "" {
		return
	}
	if a.rpaDesignerRunEffects != nil && a.rpaDesignerRunEffects.emitRunEvent != nil {
		a.rpaDesignerRunEffects.emitRunEvent(event)
		return
	}
	if strings.TrimSpace(event.Status) == "" && event.Run != nil {
		event.Status = event.Run.Status
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	a.emitProtoEvent(protoipc.EventRpaDesignerRun, protoipc.EncodeRpaDesignerRunEvent(protoipc.RpaDesignerRunEvent{
		EventJSON: string(data),
	}))
}

func rpaDesignerRunFinalEventType(status string) string {
	switch status {
	case "success":
		return "completed"
	case "paused":
		return "paused"
	case "cancelled":
		return "cancelled"
	case "failed":
		return "failed"
	default:
		return "completed"
	}
}

func rpaDesignerStartNode(definition rpaDesignerWorkflowDefinition, nodesByID map[string]rpaDesignerWorkflowNode) rpaDesignerWorkflowNode {
	for _, node := range definition.Nodes {
		if node.Type == "trigger" && strings.TrimSpace(node.ID) != "" {
			return node
		}
	}
	incoming := map[string]bool{}
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.Target) != "" {
			incoming[edge.Target] = true
		}
	}
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) != "" && !incoming[node.ID] {
			return node
		}
	}
	for _, node := range definition.Nodes {
		if _, ok := nodesByID[node.ID]; ok {
			return node
		}
	}
	return rpaDesignerWorkflowNode{}
}

func rpaDesignerResolveStartNode(definition rpaDesignerWorkflowDefinition, nodesByID map[string]rpaDesignerWorkflowNode, startNodeID string) (rpaDesignerWorkflowNode, error) {
	startNodeID = strings.TrimSpace(startNodeID)
	if startNodeID != "" {
		node, ok := nodesByID[startNodeID]
		if !ok {
			return rpaDesignerWorkflowNode{}, fmt.Errorf("指定的起始节点不存在: %s", startNodeID)
		}
		return node, nil
	}
	return rpaDesignerStartNode(definition, nodesByID), nil
}

// rpaDesignerEntryResetNodeID returns the only reset node that is allowed to
// perform a profile data reset before the browser starts. The strict shape is
// intentional: placing the node anywhere else must never delete a live profile
// directory, even if an imported workflow contains a stale resetMode value.
func rpaDesignerEntryResetNodeID(definition rpaDesignerWorkflowDefinition) string {
	triggerID := ""
	nodes := make(map[string]rpaDesignerWorkflowNode, len(definition.Nodes))
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			continue
		}
		nodes[node.ID] = node
		if triggerID == "" && strings.TrimSpace(node.Type) == "trigger" {
			triggerID = node.ID
		}
	}
	if triggerID == "" {
		return ""
	}

	var targets []string
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.Source) != triggerID {
			continue
		}
		edgeType := strings.TrimSpace(edge.EdgeType)
		if edgeType != "" && edgeType != "normal" {
			return ""
		}
		targetID := strings.TrimSpace(edge.Target)
		if targetID == "" {
			return ""
		}
		targets = append(targets, targetID)
	}
	if len(targets) != 1 {
		return ""
	}
	target, ok := nodes[targets[0]]
	if !ok || strings.TrimSpace(target.Type) != "reset-browser-data" || rpaDesignerConfigBool(target.Config, "disableBlock", false) {
		return ""
	}
	return target.ID
}

func parseRpaDesignerResumeContext(raw string) (*RpaDesignerRunResumeContext, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var contextValue RpaDesignerRunResumeContext
	if err := json.Unmarshal([]byte(raw), &contextValue); err != nil {
		return nil, fmt.Errorf("恢复上下文解析失败: %w", err)
	}
	contextValue.CurrentNodeID = strings.TrimSpace(contextValue.CurrentNodeID)
	if contextValue.CurrentNodeID == "" {
		return nil, fmt.Errorf("恢复上下文缺少当前节点 ID")
	}
	if contextValue.Variables == nil {
		contextValue.Variables = map[string]interface{}{}
	}
	if contextValue.LastOutput == nil {
		contextValue.LastOutput = map[string]interface{}{}
	}
	return &contextValue, nil
}

func rpaDesignerNodeHasBreakpoint(node rpaDesignerWorkflowNode) bool {
	return rpaDesignerConfigBool(node.Config, "debugBreakpoint", false)
}

func rpaDesignerBuildResumeContext(node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, stepIndex int, reason string) *RpaDesignerRunResumeContext {
	contextValue := &RpaDesignerRunResumeContext{
		CurrentNodeID: node.ID,
		Variables:     map[string]interface{}{},
		LastOutput:    map[string]interface{}{},
		LastOK:        true,
		StepIndex:     stepIndex,
		Reason:        reason,
		PausedAt:      time.Now().Format(time.RFC3339Nano),
	}
	if runCtx != nil {
		contextValue.Variables = cloneInterfaceMap(runCtx.Variables)
		contextValue.LastOutput = cloneInterfaceMap(runCtx.LastOutput)
		contextValue.LastOK = runCtx.LastOK
	}
	return contextValue
}

func cloneInterfaceMap(input map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for key, value := range input {
		out[key] = value
	}
	return out
}

func rpaDesignerInitialCallStack(workflowID string) []string {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return []string{}
	}
	return []string{workflowID}
}

func rpaDesignerCopyStringSlice(input []string) []string {
	if len(input) == 0 {
		return []string{}
	}
	out := make([]string, len(input))
	copy(out, input)
	return out
}

func rpaDesignerCallStackContains(stack []string, workflowID string) bool {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return false
	}
	for _, item := range stack {
		if strings.EqualFold(strings.TrimSpace(item), workflowID) {
			return true
		}
	}
	return false
}

func rpaDesignerApplyNodeOutput(runCtx *rpaDesignerRunContext, output map[string]interface{}, status string) {
	if runCtx == nil || output == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.LastOutput = output
	runCtx.LastOK = status == "success" || status == "skipped"
	for key, value := range output {
		if strings.HasPrefix(key, "variable:") {
			name := strings.TrimSpace(strings.TrimPrefix(key, "variable:"))
			if name != "" {
				runCtx.Variables[name] = value
			}
		}
	}
}

func rpaDesignerOutputStopsWorkflow(output map[string]interface{}) bool {
	if output == nil {
		return false
	}
	return boolFromAny(output["stopWorkflow"])
}

func rpaDesignerLinkedGetContentNode(current rpaDesignerWorkflowNode, outgoing map[string][]rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode) (rpaDesignerWorkflowNode, bool) {
	if strings.TrimSpace(current.Type) != "element-scroll" || rpaDesignerConfigBool(current.Config, "disableBlock", false) {
		return rpaDesignerWorkflowNode{}, false
	}
	for _, edge := range outgoing[current.ID] {
		if !rpaDesignerEdgeAllowsLinkedGetContent(edge) {
			continue
		}
		next, ok := nodesByID[edge.Target]
		if !ok || rpaDesignerConfigBool(next.Config, "disableBlock", false) {
			continue
		}
		switch strings.TrimSpace(next.Type) {
		case "get-text":
			return next, true
		case "event-click":
			if rpaDesignerClickMode(next.Config) == "collect-targets" {
				return next, true
			}
		}
	}
	return rpaDesignerWorkflowNode{}, false
}

func rpaDesignerEdgeAllowsLinkedGetContent(edge rpaDesignerWorkflowEdge) bool {
	if strings.TrimSpace(edge.Condition) != "" {
		return false
	}
	switch strings.TrimSpace(edge.EdgeType) {
	case "", "normal", "success":
		return true
	default:
		return false
	}
}

func rpaDesignerNodeWithLinkedGetContent(scrollNode rpaDesignerWorkflowNode, getContentNode rpaDesignerWorkflowNode) rpaDesignerWorkflowNode {
	scrollNode.Config = cloneAnyMap(scrollNode.Config)
	scrollNode.Config["__linkedGetContent"] = map[string]any{
		"nodeId":    strings.TrimSpace(getContentNode.ID),
		"nodeLabel": rpaDesignerNodeLabel(getContentNode),
		"nodeType":  strings.TrimSpace(getContentNode.Type),
		"config":    cloneAnyMap(getContentNode.Config),
	}
	return scrollNode
}

func rpaDesignerLinkedGetContentCaptured(output map[string]interface{}, nodeID string) bool {
	linked := rpaDesignerOptionalMapFromAny(output["linkedGetContent"])
	if !boolFromAny(linked["captured"]) {
		return false
	}
	if strings.TrimSpace(nodeID) == "" {
		return true
	}
	return strings.TrimSpace(stringFromAny(linked["nodeId"])) == strings.TrimSpace(nodeID)
}

func rpaDesignerShouldUnboundContinuousScroll(scrollNode rpaDesignerWorkflowNode, linkedNode rpaDesignerWorkflowNode, hasLinkedNode bool, outgoing map[string][]rpaDesignerWorkflowEdge, incoming map[string][]rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode) bool {
	if strings.TrimSpace(scrollNode.Type) != "element-scroll" || rpaDesignerConfigBool(scrollNode.Config, "disableBlock", false) {
		return false
	}
	if !rpaDesignerConfigUsesContinuousScroll(scrollNode.Config) {
		return false
	}
	if rpaDesignerNodeTouchesControlFlow(scrollNode.ID, outgoing, incoming, nodesByID) {
		return false
	}
	if hasLinkedNode && rpaDesignerNodeTouchesControlFlow(linkedNode.ID, outgoing, incoming, nodesByID) {
		return false
	}
	return true
}

func rpaDesignerNodeTouchesControlFlow(nodeID string, outgoing map[string][]rpaDesignerWorkflowEdge, incoming map[string][]rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode) bool {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return false
	}
	for _, edge := range outgoing[nodeID] {
		target, ok := nodesByID[edge.Target]
		if ok && rpaDesignerWorkflowNodeUsesControlFlow(target) {
			return true
		}
	}
	for _, edge := range incoming[nodeID] {
		source, ok := nodesByID[edge.Source]
		if ok && rpaDesignerWorkflowNodeUsesControlFlow(source) {
			return true
		}
	}
	return false
}

func rpaDesignerControlFlowBlocksNext(source rpaDesignerWorkflowNode, edge rpaDesignerWorkflowEdge, runCtx *rpaDesignerRunContext) bool {
	if !rpaDesignerWorkflowNodeUsesControlFlow(source) {
		return false
	}
	if runCtx == nil {
		return false
	}
	switch strings.TrimSpace(edge.EdgeType) {
	case "condition-false":
		return false
	}
	if strings.TrimSpace(edge.Condition) != "" {
		return false
	}
	return !rpaDesignerBranchValue(runCtx.LastOutput)
}

func rpaDesignerWorkflowNodeUsesControlFlow(node rpaDesignerWorkflowNode) bool {
	if rpaDesignerControlFlowNodeType(node.Type) {
		return true
	}
	if strings.TrimSpace(node.Type) != "event-click" {
		return false
	}
	return rpaDesignerClickMode(node.Config) == "loop-targets"
}

func rpaDesignerControlFlowNodeType(nodeType string) bool {
	switch strings.TrimSpace(nodeType) {
	case "conditions", "element-exists", "repeat-task", "while-loop", "loop-data", "loop-elements", "loop-breakpoint":
		return true
	default:
		return false
	}
}

// rpaDesignerRunShared 协调并行分支共享的运行资源：浏览器操作互斥锁
// 保证同一浏览器会话的节点串行执行（页面操作不并发），joins 记录
// wait-connections 汇合点的放行状态。
type rpaDesignerRunShared struct {
	browserMu sync.Mutex
	joinsMu   sync.Mutex
	joins     map[string]bool
}

func newRpaDesignerRunShared() *rpaDesignerRunShared {
	return &rpaDesignerRunShared{joins: make(map[string]bool)}
}

func (s *rpaDesignerRunShared) joinReleased(nodeID string) bool {
	if s == nil || nodeID == "" {
		return false
	}
	s.joinsMu.Lock()
	defer s.joinsMu.Unlock()
	return s.joins[nodeID]
}

func (s *rpaDesignerRunShared) releaseJoin(nodeID string) {
	if s == nil || nodeID == "" {
		return
	}
	s.joinsMu.Lock()
	defer s.joinsMu.Unlock()
	s.joins[nodeID] = true
}

const rpaDesignerMaxParallelBranches = 8

// rpaDesignerFanoutEdges 返回节点可并行扇出的普通连线分支。
// 控制流节点通过端口选路，不参与扇出。
func rpaDesignerFanoutEdges(node rpaDesignerWorkflowNode, outgoing map[string][]rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode) []rpaDesignerWorkflowEdge {
	if rpaDesignerControlFlowNodeType(node.Type) {
		return nil
	}
	edges := outgoing[strings.TrimSpace(node.ID)]
	out := make([]rpaDesignerWorkflowEdge, 0, len(edges))
	for _, edge := range edges {
		switch strings.TrimSpace(edge.EdgeType) {
		case "", "normal", "success":
		default:
			continue
		}
		if _, ok := nodesByID[strings.TrimSpace(edge.Target)]; !ok {
			continue
		}
		out = append(out, edge)
		if len(out) >= rpaDesignerMaxParallelBranches {
			break
		}
	}
	return out
}

// rpaDesignerCloneBranchContext 为分支克隆运行上下文：变量独立演进、
// 汇合时合并；浏览器会话与 DOM 新鲜度共享，浏览器操作由
// shared.browserMu 在节点粒度上互斥，页面动作永不并发。
func rpaDesignerCloneBranchContext(runCtx *rpaDesignerRunContext) *rpaDesignerRunContext {
	clone := *runCtx
	clone.Variables = cloneAnyMap(runCtx.Variables)
	clone.LastOutput = cloneAnyMap(runCtx.LastOutput)
	clone.CallStack = rpaDesignerCopyStringSlice(runCtx.CallStack)
	clone.StopRequested = false
	clone.HaltedJoinID = ""
	clone.LastNodeID = ""
	if runCtx.EmailServiceSessions != nil {
		clone.EmailServiceSessions = make(map[string]map[string]interface{}, len(runCtx.EmailServiceSessions))
		for key, service := range runCtx.EmailServiceSessions {
			clone.EmailServiceSessions[key] = cloneInterfaceMap(service)
		}
	}
	for _, key := range []string{"__smsSessions", "__lastSmsSession"} {
		if value, exists := runCtx.Variables[key]; exists {
			clone.Variables[key] = rpaDesignerDeepCloneMap(anyMapFromAny(value))
		}
	}
	return &clone
}

// rpaDesignerMergeBranchVariables 将分支变量合并进主运行变量：
// 同名标量后到者覆盖；两侧均为 map 时按键合并，保留未冲突键。
func rpaDesignerMergeBranchVariables(dst map[string]interface{}, src map[string]interface{}) {
	for key, value := range src {
		if key == "__smsSessions" || key == "__lastSmsSession" || key == "__lastSmsSessionKey" {
			continue
		}
		if existing, ok := dst[key].(map[string]interface{}); ok {
			if incoming, ok := value.(map[string]interface{}); ok {
				for innerKey, innerValue := range incoming {
					existing[innerKey] = innerValue
				}
				continue
			}
		}
		dst[key] = value
	}
}

// rpaDesignerRunParallelBranches 实现 wait-connections 的多分支并行等待：
// 扇出节点的每条普通连线各起一个分支 goroutine；分支推进到未放行的
// wait-connections 汇合点（多入边）时登记到达并暂停。全部分支结束后
// 按到达顺序写入汇合状态、放行汇合点、合并分支变量，并从首个汇合点
// 继续主流程。任一分支失败会取消其余分支并让运行失败。
func (a *App) rpaDesignerRunParallelBranches(ctx context.Context, session *rpaDesignerTargetSession, definition rpaDesignerWorkflowDefinition, runCtx *rpaDesignerRunContext, fanoutNode rpaDesignerWorkflowNode, fanoutEdges []rpaDesignerWorkflowEdge, steps []RpaDesignerStepLog, maxSteps int) ([]RpaDesignerStepLog, error) {
	if runCtx.Shared == nil {
		runCtx.Shared = newRpaDesignerRunShared()
	}
	forkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type rpaDesignerBranchOutcome struct {
		vars        map[string]interface{}
		haltedJoin  string
		arrivedFrom string
		stop        bool
		err         error
		steps       []RpaDesignerStepLog
	}
	outcomes := make([]rpaDesignerBranchOutcome, len(fanoutEdges))
	var wg sync.WaitGroup
	for index, edge := range fanoutEdges {
		wg.Add(1)
		go func(index int, edge rpaDesignerWorkflowEdge) {
			defer wg.Done()
			branchCtx := rpaDesignerCloneBranchContext(runCtx)
			branchSteps, err := a.rpaDesignerRunInlineDefinition(forkCtx, session, definition, branchCtx, strings.TrimSpace(edge.Target), maxSteps)
			outcomes[index] = rpaDesignerBranchOutcome{
				vars:        branchCtx.Variables,
				haltedJoin:  branchCtx.HaltedJoinID,
				arrivedFrom: branchCtx.LastNodeID,
				stop:        branchCtx.StopRequested,
				err:         err,
				steps:       branchSteps,
			}
			if err != nil {
				cancel()
			}
		}(index, edge)
	}
	wg.Wait()

	merged := steps
	arrivedJoins := []string{}
	firstErr := error(nil)
	for _, outcome := range outcomes {
		merged = append(merged, outcome.steps...)
		if outcome.err != nil && firstErr == nil {
			firstErr = outcome.err
		}
		if outcome.stop {
			runCtx.StopRequested = true
		}
		if outcome.haltedJoin != "" && !slices.Contains(arrivedJoins, outcome.haltedJoin) {
			arrivedJoins = append(arrivedJoins, outcome.haltedJoin)
		}
	}
	for _, outcome := range outcomes {
		if err := rpaDesignerSMSMergeSessions(runCtx.Variables, outcome.vars); err != nil && firstErr == nil {
			firstErr = err
		}
		rpaDesignerMergeBranchVariables(runCtx.Variables, outcome.vars)
	}
	rpaDesignerSMSRefreshMergedVariables(runCtx.Variables)
	if firstErr != nil {
		return merged, firstErr
	}
	if runCtx.StopRequested {
		return merged, nil
	}
	if len(arrivedJoins) == 0 {
		return merged, nil
	}

	state := rpaDesignerWaitConnectionState(runCtx)
	nowText := time.Now().Format(time.RFC3339Nano)
	for _, joinID := range arrivedJoins {
		entry := map[string]interface{}{}
		if previous, ok := state[joinID].(map[string]interface{}); ok {
			entry = previous
		}
		arrivals := []interface{}{}
		if existing, ok := entry["arrivals"].([]interface{}); ok {
			arrivals = existing
		}
		for _, outcome := range outcomes {
			if outcome.haltedJoin != joinID {
				continue
			}
			arrivals = append(arrivals, map[string]interface{}{
				"arrivedAt":  nowText,
				"fromNodeID": outcome.arrivedFrom,
				"matched":    true,
			})
		}
		entry["arrivals"] = arrivals
		entry["arrivedAt"] = nowText
		state[joinID] = entry
	}
	runCtx.Variables["__waitConnections"] = state

	runCtx.LastNodeID = strings.TrimSpace(fanoutNode.ID)
	for _, joinID := range arrivedJoins {
		runCtx.Shared.releaseJoin(joinID)
	}
	postSteps, err := a.rpaDesignerRunInlineDefinition(ctx, session, definition, runCtx, arrivedJoins[0], maxSteps)
	return append(merged, postSteps...), err
}

func (a *App) rpaDesignerRunInlineDefinition(ctx context.Context, session *rpaDesignerTargetSession, definition rpaDesignerWorkflowDefinition, runCtx *rpaDesignerRunContext, startNodeID string, maxSteps int) ([]RpaDesignerStepLog, error) {
	if runCtx != nil {
		previousDefinition := runCtx.EmailWorkflowDefinition
		previousSMSDefinition := runCtx.SMSWorkflowDefinition
		runCtx.EmailWorkflowDefinition = &definition
		runCtx.SMSWorkflowDefinition = &definition
		defer func() {
			runCtx.EmailWorkflowDefinition = previousDefinition
			runCtx.SMSWorkflowDefinition = previousSMSDefinition
		}()
	}
	if maxSteps <= 0 {
		maxSteps = 100
	}
	nodesByID := make(map[string]rpaDesignerWorkflowNode, len(definition.Nodes))
	outgoing := make(map[string][]rpaDesignerWorkflowEdge)
	incoming := make(map[string][]rpaDesignerWorkflowEdge)
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			continue
		}
		node.Type = strings.TrimSpace(node.Type)
		if node.Type == "" {
			node.Type = "unknown"
		}
		if node.Config == nil {
			node.Config = map[string]any{}
		}
		nodesByID[node.ID] = node
	}
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.Source) == "" || strings.TrimSpace(edge.Target) == "" {
			continue
		}
		outgoing[edge.Source] = append(outgoing[edge.Source], edge)
		incoming[edge.Target] = append(incoming[edge.Target], edge)
	}
	current, err := rpaDesignerResolveStartNode(definition, nodesByID, startNodeID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(current.ID) == "" {
		return nil, fmt.Errorf("未找到可执行的开始节点")
	}
	steps := []RpaDesignerStepLog{}
	previousNodeID := ""
	for stepIndex := 0; stepIndex < maxSteps && strings.TrimSpace(current.ID) != ""; stepIndex++ {
		if err := ctx.Err(); err != nil {
			return steps, err
		}
		if runCtx != nil {
			runCtx.LastNodeID = previousNodeID
		}
		// 并行分支在未放行的多入边汇合点前暂停，登记到达后返回分支结果。
		if runCtx != nil && runCtx.Shared != nil &&
			strings.TrimSpace(current.Type) == "wait-connections" &&
			len(incoming[strings.TrimSpace(current.ID)]) > 1 &&
			!runCtx.Shared.joinReleased(strings.TrimSpace(current.ID)) {
			runCtx.HaltedJoinID = strings.TrimSpace(current.ID)
			return steps, nil
		}
		executingNode := current
		linkedGetContentNode, hasLinkedGetContentNode := rpaDesignerLinkedGetContentNode(current, outgoing, nodesByID)
		if hasLinkedGetContentNode {
			executingNode = rpaDesignerNodeWithLinkedGetContent(current, linkedGetContentNode)
		}
		if rpaDesignerShouldUnboundContinuousScroll(current, linkedGetContentNode, hasLinkedGetContentNode, outgoing, incoming, nodesByID) {
			executingNode.Config = cloneAnyMap(executingNode.Config)
			executingNode.Config["__unboundedContinuousScroll"] = true
		}
		if runCtx != nil && runCtx.Shared != nil {
			runCtx.Shared.browserMu.Lock()
		}
		rawStep := a.runRpaDesignerNode(ctx, session, executingNode, runCtx, stepIndex)
		if runCtx != nil && runCtx.Shared != nil {
			runCtx.Shared.browserMu.Unlock()
		}
		previousNodeID = strings.TrimSpace(executingNode.ID)
		step := rpaDesignerCompactStepLog(rawStep)
		steps = append(steps, step)
		rpaDesignerApplyNodeOutput(runCtx, rawStep.Output, rawStep.Status)
		if rawStep.Status == "cancelled" {
			return steps, fmt.Errorf("%s", rawStep.Error)
		}
		if rawStep.Status == "failed" {
			if fallback, ok := rpaDesignerFailureRouteEdge(outgoing[current.ID], rawStep.Output); ok {
				nextNode, exists := nodesByID[fallback.Target]
				if !exists {
					return steps, fmt.Errorf("连线目标节点不存在: %s", fallback.Target)
				}
				current = nextNode
				continue
			}
			if strings.TrimSpace(rawStep.Error) != "" {
				return steps, fmt.Errorf("%s", rawStep.Error)
			}
			return steps, fmt.Errorf("节点执行失败: %s", current.ID)
		}
		if rpaDesignerOutputStopsWorkflow(rawStep.Output) {
			if runCtx != nil {
				runCtx.StopRequested = true
			}
			return steps, nil
		}
		if fanoutEdges := rpaDesignerFanoutEdges(current, outgoing, nodesByID); len(fanoutEdges) > 1 {
			return a.rpaDesignerRunParallelBranches(ctx, session, definition, runCtx, current, fanoutEdges, steps, maxSteps)
		}
		nextEdge, ok := a.rpaDesignerNextEdge(ctx, *session, outgoing[current.ID], runCtx)
		if !ok {
			return steps, nil
		}
		if hasLinkedGetContentNode && nextEdge.Target == linkedGetContentNode.ID && rpaDesignerLinkedGetContentCaptured(rawStep.Output, linkedGetContentNode.ID) {
			followingEdge, followingOK := a.rpaDesignerNextEdge(ctx, *session, outgoing[linkedGetContentNode.ID], runCtx)
			if !followingOK {
				return steps, nil
			}
			followingNode, followingExists := nodesByID[followingEdge.Target]
			if !followingExists {
				return steps, fmt.Errorf("连线目标节点不存在: %s", followingEdge.Target)
			}
			current = followingNode
			continue
		}
		nextNode, exists := nodesByID[nextEdge.Target]
		if !exists {
			return steps, fmt.Errorf("连线目标节点不存在: %s", nextEdge.Target)
		}
		if rpaDesignerControlFlowBlocksNext(current, nextEdge, runCtx) {
			return steps, nil
		}
		current = nextNode
	}
	if len(steps) >= maxSteps && strings.TrimSpace(current.ID) != "" {
		return steps, fmt.Errorf("Designer 内联执行超过 %d 步，可能存在循环或未收敛分支", maxSteps)
	}
	return steps, nil
}

func rpaDesignerStepSummaries(steps []RpaDesignerStepLog) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(steps))
	for _, step := range steps {
		item := map[string]interface{}{
			"stepId":     step.StepID,
			"nodeId":     step.NodeID,
			"nodeType":   step.NodeType,
			"nodeLabel":  step.NodeLabel,
			"status":     step.Status,
			"durationMs": step.DurationMs,
		}
		if strings.TrimSpace(step.Error) != "" {
			item["error"] = step.Error
		}
		out = append(out, item)
	}
	return out
}

func rpaDesignerRunHistoryItemFromRecord(record rpa.DesignerRunRecord) RpaDesignerRunHistoryItem {
	stepCount := 0
	if strings.TrimSpace(record.ResultJSON) != "" {
		var result RpaDesignerRunResult
		if err := json.Unmarshal([]byte(record.ResultJSON), &result); err == nil {
			stepCount = len(result.Steps)
		}
	}
	return RpaDesignerRunHistoryItem{
		RunID:       record.RunID,
		WorkflowID:  record.WorkflowID,
		RunMode:     record.RunMode,
		StartNodeID: record.StartNodeID,
		ProfileID:   record.ProfileID,
		TargetURL:   record.TargetURL,
		Status:      record.Status,
		StartedAt:   record.StartedAt,
		EndedAt:     record.EndedAt,
		DurationMs:  record.DurationMs,
		Error:       record.Error,
		StepCount:   stepCount,
		CreatedAt:   record.CreatedAt,
	}
}

func rpaDesignerStorageVersionItemFromRecord(record rpa.DesignerStorageVersionRecord) RpaDesignerStorageVersionItem {
	return RpaDesignerStorageVersionItem{
		VersionID:   record.VersionID,
		WorkflowID:  record.WorkflowID,
		Source:      record.Source,
		SourceID:    record.SourceID,
		StorageSize: len(record.StorageJSON),
		CreatedAt:   record.CreatedAt,
	}
}

func rpaDesignerPackageItemFromRecord(record rpa.DesignerPackageRecord) RpaDesignerPackageItem {
	nodeCount := 0
	edgeCount := 0
	if strings.TrimSpace(record.DefinitionJSON) != "" {
		var definition rpaDesignerWorkflowDefinition
		if err := json.Unmarshal([]byte(record.DefinitionJSON), &definition); err == nil {
			nodeCount = len(definition.Nodes)
			edgeCount = len(definition.Edges)
		}
	}
	return RpaDesignerPackageItem{
		PackageID:      record.PackageID,
		WorkflowID:     record.WorkflowID,
		Name:           record.Name,
		Description:    record.Description,
		PackageType:    record.PackageType,
		DefinitionJSON: record.DefinitionJSON,
		NodeCount:      nodeCount,
		EdgeCount:      edgeCount,
		CreatedAt:      record.CreatedAt,
		UpdatedAt:      record.UpdatedAt,
	}
}

func rpaDesignerPlanItemFromRecord(record rpa.DesignerPlanRecord) RpaDesignerPlanItem {
	trigger := map[string]interface{}{}
	if strings.TrimSpace(record.TriggerJSON) != "" {
		_ = json.Unmarshal([]byte(record.TriggerJSON), &trigger)
	}
	return RpaDesignerPlanItem{
		PlanID:      record.PlanID,
		WorkflowID:  record.WorkflowID,
		Name:        record.Name,
		Description: record.Description,
		PlanStatus:  record.PlanStatus,
		TriggerType: record.TriggerType,
		Trigger:     trigger,
		TriggerJSON: record.TriggerJSON,
		PreviewText: rpaDesignerPlanPreviewText(record.TriggerType, trigger),
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func rpaDesignerWorkflowVersionItemFromRecord(record rpa.DesignerWorkflowVersionRecord) RpaDesignerWorkflowVersionItem {
	nodeCount := 0
	edgeCount := 0
	if strings.TrimSpace(record.DefinitionJSON) != "" {
		var definition rpaDesignerWorkflowDefinition
		if err := json.Unmarshal([]byte(record.DefinitionJSON), &definition); err == nil {
			nodeCount = len(definition.Nodes)
			edgeCount = len(definition.Edges)
		}
	}
	return RpaDesignerWorkflowVersionItem{
		VersionID:       record.VersionID,
		WorkflowID:      record.WorkflowID,
		VersionNo:       record.VersionNo,
		Name:            record.Name,
		Remark:          record.Remark,
		Status:          record.Status,
		DefinitionJSON:  record.DefinitionJSON,
		SourceVersionID: record.SourceVersionID,
		NodeCount:       nodeCount,
		EdgeCount:       edgeCount,
		DefinitionSize:  len(record.DefinitionJSON),
		CreatedAt:       record.CreatedAt,
	}
}

func rpaDesignerWorkflowSnapshotFromRecord(record rpa.Workflow) RpaDesignerWorkflowSnapshot {
	return RpaDesignerWorkflowSnapshot{
		WorkflowID:     record.WorkflowID,
		Name:           record.Name,
		Remark:         record.Remark,
		DefinitionJSON: record.DefinitionJSON,
		CreatedAt:      record.CreatedAt,
		UpdatedAt:      record.UpdatedAt,
		Revision:       record.Revision,
	}
}

func rpaDesignerPlanPreviewText(triggerType string, trigger map[string]interface{}) string {
	switch strings.TrimSpace(triggerType) {
	case "cron-job":
		expression := strings.TrimSpace(rpaDesignerConfigString(trigger, "expression", ""))
		if expression == "" {
			return "Cron 表达式未填写"
		}
		return "Cron: " + expression
	case "date":
		date := strings.TrimSpace(rpaDesignerConfigString(trigger, "date", ""))
		timeText := strings.TrimSpace(rpaDesignerConfigString(trigger, "time", "00:00"))
		if date == "" {
			return "指定日期未填写"
		}
		return fmt.Sprintf("%s %s 执行一次", date, timeText)
	case "specific-day":
		timeText := strings.TrimSpace(rpaDesignerConfigString(trigger, "time", "00:00"))
		days := rpaDesignerPlanWeekdayText(anySliceFromAny(trigger["days"]))
		if days == "" {
			days = "未选择星期"
		}
		return fmt.Sprintf("%s %s 执行", days, timeText)
	default:
		interval := rpaDesignerConfigInt(trigger, "interval", rpaDesignerConfigInt(trigger, "intervalSeconds", 60))
		delay := rpaDesignerConfigInt(trigger, "delay", rpaDesignerConfigInt(trigger, "delaySeconds", 0))
		if delay > 0 {
			return fmt.Sprintf("延迟 %d 秒后，每 %d 秒触发一次", delay, interval)
		}
		return fmt.Sprintf("每 %d 秒触发一次", interval)
	}
}

func rpaDesignerPlanWeekdayText(values []interface{}) string {
	if len(values) == 0 {
		return ""
	}
	labels := []string{}
	for _, value := range values {
		day := intFromAnyWithDefault(value, -1)
		switch day {
		case 0:
			labels = append(labels, "周日")
		case 1:
			labels = append(labels, "周一")
		case 2:
			labels = append(labels, "周二")
		case 3:
			labels = append(labels, "周三")
		case 4:
			labels = append(labels, "周四")
		case 5:
			labels = append(labels, "周五")
		case 6:
			labels = append(labels, "周六")
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return strings.Join(labels, "、")
}

func rpaDesignerStorageFromVariables(variables map[string]interface{}) map[string]interface{} {
	if variables == nil {
		variables = map[string]interface{}{}
	}
	userVariables := map[string]interface{}{}
	for key, value := range variables {
		if strings.HasPrefix(key, "__") {
			continue
		}
		userVariables[key] = value
	}
	storage := map[string]interface{}{
		"variables":        userVariables,
		"allVariables":     variables,
		"table":            variables["__table"],
		"loops":            variables["__loops"],
		"clickTargetPools": variables["__clickTargetPools"],
		"detailResults":    variables["__detailResults"],
		"lastSkus":         variables["__lastSkus"],
		"workflows":        variables["__workflows"],
		"notifications":    variables["__notifications"],
		"waitConnections":  variables["__waitConnections"],
		"globalData":       variables["__globalData"],
		"credentials":      variables["__credentials"],
		"dataColumns":      variables["__dataColumns"],
	}
	return normalizeRpaDesignerStorage(storage)
}

func (a *App) rpaDesignerInitialStorageVariables(workflowID string) (map[string]interface{}, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return map[string]interface{}{}, nil
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	snapshot, err := dao.GetDesignerStorageSnapshot(workflowID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(snapshot.StorageJSON) == "" || strings.TrimSpace(snapshot.StorageJSON) == "{}" {
		return map[string]interface{}{}, nil
	}
	storage := map[string]interface{}{}
	if err := json.Unmarshal([]byte(snapshot.StorageJSON), &storage); err != nil {
		return nil, fmt.Errorf("Designer 存储快照解析失败: %w", err)
	}
	storage = a.rpaDesignerUnprotectStorage(workflowID, storage)
	return rpaDesignerVariablesFromStorage(storage), nil
}

func (a *App) rpaDesignerSettingsForWorkflow(workflowID string) map[string]interface{} {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return normalizeRpaDesignerSettings(nil)
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return normalizeRpaDesignerSettings(nil)
	}
	record, err := dao.GetDesignerSettings(workflowID)
	if err != nil {
		return normalizeRpaDesignerSettings(nil)
	}
	settings := map[string]interface{}{}
	if strings.TrimSpace(record.SettingsJSON) != "" {
		_ = json.Unmarshal([]byte(record.SettingsJSON), &settings)
	}
	return normalizeRpaDesignerSettings(settings)
}

func rpaDesignerVariablesFromStorage(storage map[string]interface{}) map[string]interface{} {
	normalized := normalizeRpaDesignerStorage(storage)
	allVariables := anyMapFromAny(normalized["allVariables"])
	out := map[string]interface{}{}
	for key, value := range allVariables {
		out[key] = value
	}
	return out
}

func normalizeRpaDesignerStorage(storage map[string]interface{}) map[string]interface{} {
	if storage == nil {
		storage = map[string]interface{}{}
	}
	allVariables := anyMapFromAny(storage["allVariables"])
	userVariables := anyMapFromAny(storage["variables"])
	cleanUserVariables := map[string]interface{}{}
	for key, value := range userVariables {
		if strings.TrimSpace(key) == "" || strings.HasPrefix(key, "__") {
			continue
		}
		cleanUserVariables[key] = value
	}
	for key, value := range allVariables {
		if strings.TrimSpace(key) == "" || strings.HasPrefix(key, "__") {
			continue
		}
		if _, exists := cleanUserVariables[key]; !exists {
			cleanUserVariables[key] = value
		}
	}

	table := anySliceFromAny(storage["table"])
	if len(table) == 0 {
		table = anySliceFromAny(allVariables["__table"])
	}
	loops := anyMapFromAny(storage["loops"])
	if len(loops) == 0 {
		loops = anyMapFromAny(allVariables["__loops"])
	}
	clickTargetPools := anyMapFromAny(storage["clickTargetPools"])
	if len(clickTargetPools) == 0 {
		clickTargetPools = anyMapFromAny(allVariables["__clickTargetPools"])
	}
	detailResults := anySliceFromAny(storage["detailResults"])
	if len(detailResults) == 0 {
		detailResults = anySliceFromAny(allVariables["__detailResults"])
	}
	lastSkus := anySliceFromAny(storage["lastSkus"])
	if len(lastSkus) == 0 {
		lastSkus = anySliceFromAny(allVariables["__lastSkus"])
	}
	workflows := anyMapFromAny(storage["workflows"])
	if len(workflows) == 0 {
		workflows = anyMapFromAny(allVariables["__workflows"])
	}
	notifications := anySliceFromAny(storage["notifications"])
	if len(notifications) == 0 {
		notifications = anySliceFromAny(allVariables["__notifications"])
	}
	waitConnections := anyMapFromAny(storage["waitConnections"])
	if len(waitConnections) == 0 {
		waitConnections = anyMapFromAny(allVariables["__waitConnections"])
	}
	globalData := anyMapFromAny(storage["globalData"])
	if len(globalData) == 0 {
		globalData = anyMapFromAny(allVariables["__globalData"])
	}
	credentials := anyMapFromAny(storage["credentials"])
	if len(credentials) == 0 {
		credentials = anyMapFromAny(allVariables["__credentials"])
	}
	dataColumns := anySliceFromAny(storage["dataColumns"])
	if len(dataColumns) == 0 {
		dataColumns = anySliceFromAny(allVariables["__dataColumns"])
	}

	combinedVariables := map[string]interface{}{}
	for key, value := range allVariables {
		if strings.HasPrefix(key, "__") {
			combinedVariables[key] = value
		}
	}
	for key, value := range cleanUserVariables {
		combinedVariables[key] = value
	}
	combinedVariables["__table"] = table
	combinedVariables["__loops"] = loops
	combinedVariables["__clickTargetPools"] = clickTargetPools
	combinedVariables["__detailResults"] = detailResults
	combinedVariables["__lastSkus"] = lastSkus
	combinedVariables["__workflows"] = workflows
	combinedVariables["__notifications"] = notifications
	combinedVariables["__waitConnections"] = waitConnections
	combinedVariables["__globalData"] = globalData
	combinedVariables["__credentials"] = credentials
	combinedVariables["__dataColumns"] = dataColumns

	return map[string]interface{}{
		"variables":        cleanUserVariables,
		"allVariables":     combinedVariables,
		"table":            table,
		"loops":            loops,
		"clickTargetPools": clickTargetPools,
		"detailResults":    detailResults,
		"lastSkus":         lastSkus,
		"workflows":        workflows,
		"notifications":    notifications,
		"waitConnections":  waitConnections,
		"globalData":       globalData,
		"credentials":      credentials,
		"dataColumns":      dataColumns,
	}
}

func normalizeRpaDesignerSettings(settings map[string]interface{}) map[string]interface{} {
	if settings == nil {
		settings = map[string]interface{}{}
	}
	emailAccountPool := settings["emailAccountPoolJson"]
	if emailAccountPool == nil {
		emailAccountPool = settings["emailAccountPool"]
	}
	if emailAccountPool == nil {
		emailAccountPool = settings["emailAccounts"]
	}
	if emailAccountPool == nil {
		emailAccountPool = "[]"
	}
	cloudflareTempEmail := settings["cloudflareTempEmailJson"]
	if cloudflareTempEmail == nil {
		cloudflareTempEmail = settings["cloudflareTempEmail"]
	}
	if cloudflareTempEmail == nil {
		cloudflareTempEmail = settings["emailApi"]
	}
	if cloudflareTempEmail == nil {
		cloudflareTempEmail = "{}"
	}
	return map[string]interface{}{
		"runnerTimeoutMs":         clampInt(intFromAnyWithDefault(settings["runnerTimeoutMs"], 600000), 5000, 1800000),
		"defaultProfileId":        strings.TrimSpace(stringFromAny(settings["defaultProfileId"])),
		"variableRestoreMode":     enumString(settings["variableRestoreMode"], "saved-storage", []string{"saved-storage", "definition-only"}),
		"screenshotSaveMode":      enumString(settings["screenshotSaveMode"], "step-output", []string{"step-output", "downloads"}),
		"downloadSaveMode":        enumString(settings["downloadSaveMode"], "browser-default", []string{"browser-default", "workflow-downloads", "user-directory"}),
		"downloadDirectory":       strings.TrimSpace(firstNonEmptyString(settings["downloadDirectory"], settings["downloadDir"])),
		"exportFormat":            enumString(settings["exportFormat"], "json", []string{"json", "csv", "plain-text"}),
		"importConflictMode":      enumString(settings["importConflictMode"], "uniquify", []string{"uniquify", "overwrite", "skip"}),
		"logRetention":            clampInt(intFromAnyWithDefault(settings["logRetention"], 50), 1, 500),
		"storageVersionRetention": clampInt(intFromAnyWithDefault(settings["storageVersionRetention"], 20), 1, 200),
		"aiTakeoverOnFailure":     boolFromAny(settings["aiTakeoverOnFailure"]),
		"aiTakeoverMaxSteps":      clampInt(intFromAnyWithDefault(settings["aiTakeoverMaxSteps"], rpaDesignerTakeoverDefaultMaxSteps), 1, rpaDesignerTakeoverMaxStepsCap),
		"aiTakeoverTimeoutMs":     clampInt(intFromAnyWithDefault(settings["aiTakeoverTimeoutMs"], rpaDesignerTakeoverDefaultTimeoutMS), 10000, rpaDesignerTakeoverMaxTimeoutMS),
		"emailAccountPoolJson":    emailAccountPool,
		"cloudflareTempEmailJson": cloudflareTempEmail,
	}
}

func rpaDesignerResolvedRunnerTimeoutMs(settings map[string]interface{}, definition rpaDesignerWorkflowDefinition) int {
	timeoutMS := intFromAnyWithDefault(settings["runnerTimeoutMs"], 600000)
	if timeoutMS == 120000 && rpaDesignerWorkflowLooksLikeLongDetailLoop(definition) {
		return 600000
	}
	return timeoutMS
}

func rpaDesignerWorkflowLooksLikeLongDetailLoop(definition rpaDesignerWorkflowDefinition) bool {
	hasLoopTargets := false
	hasDynamicCapture := false
	hasExport := false
	hasCloseDetail := false
	for _, node := range definition.Nodes {
		switch strings.TrimSpace(node.Type) {
		case "event-click":
			if rpaDesignerClickMode(node.Config) == "loop-targets" {
				hasLoopTargets = true
			}
		case "get-text":
			if rpaDesignerGetTextCaptureMode(node.Config) == "dynamic" {
				hasDynamicCapture = true
			}
		case "export-data":
			hasExport = true
		case "close-tab":
			closeTarget := strings.TrimSpace(strings.ToLower(rpaDesignerConfigString(node.Config, "closeTarget", "")))
			if closeTarget == "last-detail-target" || closeTarget == "detail" {
				hasCloseDetail = true
			}
		}
	}
	if hasLoopTargets && hasDynamicCapture && hasExport {
		return true
	}
	return hasLoopTargets && hasDynamicCapture && hasCloseDetail
}

func (a *App) rpaDesignerProtectStorage(workflowID string, storage map[string]interface{}) map[string]interface{} {
	normalized := normalizeRpaDesignerStorage(storage)
	credentials := anyMapFromAny(normalized["credentials"])
	if len(credentials) == 0 {
		return normalized
	}
	plain, err := json.Marshal(credentials)
	if err != nil {
		return normalized
	}
	protectedPayload, err := rpaDesignerEncryptLocalPayload(workflowID, plain)
	if err != nil {
		return normalized
	}
	protected := rpaDesignerDeepCloneMap(normalized)
	keys := rpaDesignerCredentialKeys(credentials)
	protected["credentials"] = map[string]interface{}{}
	protected["protectedCredentials"] = protectedPayload
	protected["credentialMeta"] = map[string]interface{}{
		"protected": true,
		"scheme":    "local-aes-gcm-v1",
		"keys":      keys,
		"count":     len(keys),
	}
	allVariables := anyMapFromAny(protected["allVariables"])
	allVariables["__credentials"] = map[string]interface{}{
		"protected": true,
		"scheme":    "local-aes-gcm-v1",
		"keys":      keys,
		"count":     len(keys),
	}
	protected["allVariables"] = allVariables
	return protected
}

func (a *App) rpaDesignerUnprotectStorage(workflowID string, storage map[string]interface{}) map[string]interface{} {
	if storage == nil {
		return normalizeRpaDesignerStorage(nil)
	}
	protected := anyMapFromAny(storage["protectedCredentials"])
	if len(protected) == 0 {
		return normalizeRpaDesignerStorage(storage)
	}
	plain, err := rpaDesignerDecryptLocalPayload(workflowID, protected)
	if err != nil {
		return normalizeRpaDesignerStorage(storage)
	}
	credentials := map[string]interface{}{}
	if err := json.Unmarshal(plain, &credentials); err != nil {
		return normalizeRpaDesignerStorage(storage)
	}
	unprotected := rpaDesignerDeepCloneMap(storage)
	unprotected["credentials"] = credentials
	allVariables := anyMapFromAny(unprotected["allVariables"])
	allVariables["__credentials"] = credentials
	unprotected["allVariables"] = allVariables
	delete(unprotected, "protectedCredentials")
	return normalizeRpaDesignerStorage(unprotected)
}

func rpaDesignerEncryptLocalPayload(workflowID string, plain []byte) (map[string]interface{}, error) {
	block, err := aes.NewCipher(rpaDesignerLocalCredentialKey(workflowID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(cryptorand.Reader, nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	return map[string]interface{}{
		"version":    1,
		"scheme":     "local-aes-gcm-v1",
		"nonce":      base64.StdEncoding.EncodeToString(nonce),
		"ciphertext": base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

func rpaDesignerDecryptLocalPayload(workflowID string, envelope map[string]interface{}) ([]byte, error) {
	if strings.TrimSpace(stringFromAny(envelope["scheme"])) != "local-aes-gcm-v1" {
		return nil, fmt.Errorf("不支持的凭据保护格式")
	}
	nonce, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stringFromAny(envelope["nonce"])))
	if err != nil {
		return nil, err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stringFromAny(envelope["ciphertext"])))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(rpaDesignerLocalCredentialKey(workflowID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func rpaDesignerLocalCredentialKey(workflowID string) []byte {
	hostname, _ := os.Hostname()
	configDir, _ := os.UserConfigDir()
	seed := strings.Join([]string{
		"trace-browser-rpa-designer-credentials-v1",
		strings.TrimSpace(hostname),
		strings.TrimSpace(configDir),
		strings.TrimSpace(workflowID),
	}, "|")
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func rpaDesignerCredentialKeys(credentials map[string]interface{}) []string {
	keys := make([]string, 0, len(credentials))
	for key := range credentials {
		if strings.TrimSpace(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func rpaDesignerSanitizeCredentialValue(value interface{}) interface{} {
	data, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var decoded interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return value
	}
	return rpaDesignerSanitizeCredentialDecoded(decoded)
}

func rpaDesignerSanitizeCredentialDecoded(value interface{}) interface{} {
	switch typed := value.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for key, entry := range typed {
			if key == "credentials" || key == "__credentials" {
				credentialMap := anyMapFromAny(entry)
				out[key] = map[string]interface{}{
					"protected": true,
					"keys":      rpaDesignerCredentialKeys(credentialMap),
					"count":     len(credentialMap),
				}
				continue
			}
			out[key] = rpaDesignerSanitizeCredentialDecoded(entry)
		}
		return out
	case []interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, rpaDesignerSanitizeCredentialDecoded(item))
		}
		return out
	default:
		return value
	}
}

func rpaDesignerDeepCloneMap(input map[string]interface{}) map[string]interface{} {
	if input == nil {
		return map[string]interface{}{}
	}
	data, err := json.Marshal(input)
	if err != nil {
		out := map[string]interface{}{}
		for key, value := range input {
			out[key] = value
		}
		return out
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]interface{}{}
	}
	return out
}

func rpaDesignerSettingString(runCtx *rpaDesignerRunContext, key string, fallback string) string {
	if runCtx == nil || runCtx.Settings == nil {
		return fallback
	}
	value := strings.TrimSpace(stringFromAny(runCtx.Settings[key]))
	if value == "" {
		return fallback
	}
	return value
}

func enumString(value any, fallback string, allowed []string) string {
	text := strings.TrimSpace(stringFromAny(value))
	for _, item := range allowed {
		if text == item {
			return text
		}
	}
	return fallback
}

func clampInt(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func intFromAnyWithDefault(value any, fallback int) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float32:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return int(n)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
			return n
		}
	}
	return fallback
}

func anySliceFromAny(value any) []interface{} {
	switch typed := value.(type) {
	case []interface{}:
		out := make([]interface{}, len(typed))
		copy(out, typed)
		return out
	case []map[string]interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	default:
		return []interface{}{}
	}
}

func rpaDesignerCompactStepLog(step RpaDesignerStepLog) RpaDesignerStepLog {
	secrets := rpaDesignerSMSLogSecrets(anyMapFromAny(step.Input["variables"]))
	step.Input = anyMapFromAny(rpaDesignerSMSRedactValue(step.Input, secrets))
	step.Output = anyMapFromAny(rpaDesignerSMSRedactValue(step.Output, secrets))
	step.Error = stringFromAny(rpaDesignerSMSRedactValue(step.Error, secrets))
	step.Input = rpaDesignerCompactStepInput(step.Input)
	step.Output = rpaDesignerCompactStepOutput(step.Output)
	return step
}

func rpaDesignerCompactStepInput(input map[string]interface{}) map[string]interface{} {
	if input == nil {
		return nil
	}
	out := map[string]interface{}{}
	for key, value := range input {
		if key == "variables" {
			out[key] = rpaDesignerVariableLogSummary(anyMapFromAny(value))
			continue
		}
		out[key] = rpaDesignerCompactLogValue(value, 0)
	}
	return out
}

func rpaDesignerCompactStepOutput(output map[string]interface{}) map[string]interface{} {
	if output == nil {
		return nil
	}
	out := map[string]interface{}{}
	for key, value := range output {
		if strings.HasPrefix(key, "variable:") {
			out[key] = rpaDesignerLogValueSummary(value)
			continue
		}
		if rpaDesignerLogKeyShouldSummarize(key) {
			out[key] = rpaDesignerLogValueSummary(value)
			continue
		}
		out[key] = rpaDesignerCompactLogValue(value, 0)
	}
	return out
}

func rpaDesignerCompactRunResultForLog(result *RpaDesignerRunResult) RpaDesignerRunResult {
	if result == nil {
		return RpaDesignerRunResult{}
	}
	out := *result
	out.Steps = make([]RpaDesignerStepLog, 0, len(result.Steps))
	for _, step := range result.Steps {
		out.Steps = append(out.Steps, rpaDesignerCompactStepLog(step))
	}
	out.Variables = rpaDesignerVariableLogSummary(result.Variables)
	if out.PauseContext != nil {
		pause := *out.PauseContext
		pause.Variables = rpaDesignerVariableLogSummary(out.PauseContext.Variables)
		pause.LastOutput = rpaDesignerCompactStepOutput(out.PauseContext.LastOutput)
		out.PauseContext = &pause
	}
	return out
}

func rpaDesignerVariableLogSummary(variables map[string]interface{}) map[string]interface{} {
	if variables == nil {
		return map[string]interface{}{}
	}
	out := map[string]interface{}{}
	variables = anyMapFromAny(rpaDesignerSMSRedactValue(variables, rpaDesignerSMSLogSecrets(variables)))
	keys := make([]string, 0, len(variables))
	for key := range variables {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out[key] = rpaDesignerLogValueSummary(variables[key])
	}
	return out
}

func rpaDesignerLogKeyShouldSummarize(key string) bool {
	switch strings.TrimSpace(key) {
	case "rows", "skus", "clickTargets", "targets", "table", "items", "captures", "texts", "detailResults":
		return true
	case "detailResult":
		return false
	default:
		return false
	}
}

func rpaDesignerCompactLogValue(value interface{}, depth int) interface{} {
	if value == nil {
		return nil
	}
	if depth >= 4 {
		return rpaDesignerLogValueSummary(value)
	}
	switch typed := value.(type) {
	case map[string]interface{}:
		if len(typed) > 80 {
			return rpaDesignerLogValueSummary(typed)
		}
		out := map[string]interface{}{}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			entry := typed[key]
			if strings.HasPrefix(key, "variable:") || rpaDesignerLogKeyShouldSummarize(key) {
				out[key] = rpaDesignerLogValueSummary(entry)
				continue
			}
			out[key] = rpaDesignerCompactLogValue(entry, depth+1)
		}
		return out
	case []interface{}:
		if len(typed) > 12 || depth >= 3 {
			return rpaDesignerArrayLogSummary(typed, depth)
		}
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, rpaDesignerCompactLogValue(item, depth+1))
		}
		return out
	case []map[string]interface{}:
		items := anySliceFromAny(typed)
		if len(items) > 12 || depth >= 3 {
			return rpaDesignerArrayLogSummary(items, depth)
		}
		out := make([]interface{}, 0, len(items))
		for _, item := range items {
			out = append(out, rpaDesignerCompactLogValue(item, depth+1))
		}
		return out
	case []string:
		return rpaDesignerCompactLogValue(rpaDesignerDataItemsFromValue(typed), depth)
	case string:
		if len(typed) > 2000 {
			return map[string]interface{}{
				"type":      "string",
				"length":    len(typed),
				"truncated": true,
				"preview":   typed[:2000],
			}
		}
		return typed
	default:
		return value
	}
}

func rpaDesignerLogValueSummary(value interface{}) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{"type": "null"}
	}
	if items := anySliceFromAny(value); len(items) > 0 {
		return rpaDesignerArrayLogSummary(items, 0)
	}
	switch typed := value.(type) {
	case []string:
		return rpaDesignerArrayLogSummary(rpaDesignerDataItemsFromValue(typed), 0)
	case []interface{}:
		return rpaDesignerArrayLogSummary(typed, 0)
	case map[string]interface{}:
		summary := map[string]interface{}{
			"type":     "object",
			"keyCount": len(typed),
			"keys":     rpaDesignerLogMapKeys(typed, 12),
		}
		if pools := rpaDesignerClickTargetPoolsSummary(typed); len(pools) > 0 {
			summary["pools"] = pools
		}
		return summary
	case string:
		summary := map[string]interface{}{"type": "string", "length": len(typed)}
		if typed != "" {
			if len(typed) > 200 {
				summary["preview"] = typed[:200]
			} else {
				summary["preview"] = typed
			}
		}
		return summary
	case int, int64, float64, bool:
		return map[string]interface{}{"type": fmt.Sprintf("%T", value), "value": value}
	default:
		return map[string]interface{}{"type": fmt.Sprintf("%T", value), "value": rpaDesignerCompactLogValue(value, 0)}
	}
}

func rpaDesignerArrayLogSummary(items []interface{}, depth int) map[string]interface{} {
	sampleLimit := 3
	if len(items) < sampleLimit {
		sampleLimit = len(items)
	}
	sample := make([]interface{}, 0, sampleLimit)
	for index := 0; index < sampleLimit; index++ {
		sample = append(sample, rpaDesignerCompactLogValue(items[index], depth+1))
	}
	return map[string]interface{}{
		"type":      "array",
		"count":     len(items),
		"sample":    sample,
		"truncated": len(items) > sampleLimit,
	}
}

func rpaDesignerLogMapKeys(value map[string]interface{}, limit int) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if limit > 0 && len(keys) > limit {
		return keys[:limit]
	}
	return keys
}

func rpaDesignerClickTargetPoolsSummary(value map[string]interface{}) []map[string]interface{} {
	out := []map[string]interface{}{}
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		pool := anyMapFromAny(value[key])
		targets := anySliceFromAny(pool["targets"])
		if len(pool) == 0 && len(targets) == 0 {
			continue
		}
		out = append(out, map[string]interface{}{
			"poolId": key,
			"index":  intFromAny(pool["index"]),
			"stats":  rpaDesignerClickPoolStats(targets),
		})
	}
	return out
}

func (a *App) rpaDesignerPausedStep(session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, index int, reason string, resumeContext *RpaDesignerRunResumeContext) RpaDesignerStepLog {
	startedAt := time.Now()
	pageURL := ""
	if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `location.href`, false); err == nil {
			pageURL = stringFromAny(value)
		}
	}
	endedAt := time.Now()
	return RpaDesignerStepLog{
		StepID:     fmt.Sprintf("step-%03d-%s", index+1, node.ID),
		NodeID:     node.ID,
		NodeType:   node.Type,
		NodeLabel:  rpaDesignerNodeLabel(node),
		Status:     "paused",
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		EndedAt:    endedAt.Format(time.RFC3339Nano),
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		Input: map[string]interface{}{
			"config":    node.Config,
			"variables": runCtx.Variables,
		},
		Output: map[string]interface{}{
			"ok":            true,
			"reason":        reason,
			"resumeContext": resumeContext,
		},
		PageURL: pageURL,
	}
}

func (a *App) runRpaDesignerNode(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, index int) RpaDesignerStepLog {
	startedAt := time.Now()
	status := "success"
	output := map[string]interface{}{}
	var stepErr error
	if runCtx != nil {
		runCtx.CurrentNodeID = strings.TrimSpace(node.ID)
	}

	if runCtx != nil && runCtx.DOMFreshness != nil {
		stepErr = runCtx.DOMFreshness.Before(ctx)
	}
	if stepErr != nil {
		status = "failed"
	} else if rpaDesignerConfigBool(node.Config, "disableBlock", false) {
		status = "skipped"
		output["reason"] = "节点已禁用"
	} else {
		output, stepErr = a.executeRpaDesignerNode(ctx, session, node, runCtx)
		if stepErr != nil {
			if errors.Is(stepErr, context.Canceled) || errors.Is(stepErr, context.DeadlineExceeded) || ctx.Err() != nil {
				status = "cancelled"
			} else {
				status = "failed"
			}
		}
	}
	if stepErr == nil && status == "success" && runCtx != nil && runCtx.DOMFreshness != nil && rpaDesignerNodeAffectsDOM(node.Type) {
		stepErr = runCtx.DOMFreshness.After(ctx)
		if stepErr != nil {
			status = "failed"
		}
	}
	pageURL := ""
	if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `location.href`, false); err == nil {
			pageURL = stringFromAny(value)
		}
	}
	if stepErr != nil {
		if output == nil {
			output = map[string]interface{}{}
		}
		if hint := rpaDesignerSelectorRepairHint(node, stepErr, pageURL); len(hint) > 0 {
			output["selectorRepair"] = hint
		}
	}
	endedAt := time.Now()
	step := RpaDesignerStepLog{
		StepID:     fmt.Sprintf("step-%03d-%s", index+1, node.ID),
		NodeID:     node.ID,
		NodeType:   node.Type,
		NodeLabel:  rpaDesignerNodeLabel(node),
		Status:     status,
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		EndedAt:    endedAt.Format(time.RFC3339Nano),
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		Input: map[string]interface{}{
			"config":    node.Config,
			"variables": runCtx.Variables,
		},
		Output:  output,
		PageURL: pageURL,
	}
	if stepErr != nil {
		step.Error = stepErr.Error()
		step.ErrorCode = rpaDesignerFailureCode(stepErr)
	}
	return step
}

func rpaDesignerNodeAffectsDOM(nodeType string) bool {
	switch strings.TrimSpace(nodeType) {
	case "new-tab", "new-window", "switch-tab", "close-tab", "tab-url", "reload-tab", "go-back", "forward-page",
		"event-click", "link", "forms", "handle-dialog", "switch-to", "create-element", "trigger-event",
		"upload-file", "press-key", "element-scroll", "javascript-code":
		return true
	default:
		return false
	}
}

func rpaDesignerSelectorRepairHint(node rpaDesignerWorkflowNode, err error, pageURL string) map[string]interface{} {
	if err == nil {
		return nil
	}
	selectorKey := ""
	selector := ""
	for _, key := range []string{"selector", "elementSelector", "actionElSelector"} {
		value := strings.TrimSpace(rpaDesignerConfigString(node.Config, key, ""))
		if value != "" {
			selectorKey = key
			selector = value
			break
		}
	}
	if selector == "" {
		return nil
	}
	findBy := strings.TrimSpace(rpaDesignerConfigString(node.Config, "findBy", "cssSelector"))
	if findBy == "" {
		findBy = "cssSelector"
	}
	return map[string]interface{}{
		"nodeId":      node.ID,
		"nodeType":    node.Type,
		"nodeLabel":   rpaDesignerNodeLabel(node),
		"selectorKey": selectorKey,
		"selector":    selector,
		"findBy":      findBy,
		"pageUrl":     pageURL,
		"error":       err.Error(),
	}
}

func rpaDesignerRunDelay(ctx context.Context, config map[string]any) (map[string]interface{}, error) {
	baseMS, ms, jitterOffsetMS, err := rpaDesignerResolveDelayMS(config)
	if err != nil {
		return nil, err
	}
	jitterRangeMS := clampInt(rpaDesignerConfigInt(config, "jitterMs", 0), 0, 600000)
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return map[string]interface{}{
			"ok":             true,
			"delayMs":        ms,
			"baseDelayMs":    baseMS,
			"jitterRangeMs":  jitterRangeMS,
			"jitterOffsetMs": jitterOffsetMS,
			"delayMinutes":   float64(ms) / 60000,
		}, nil
	}
}

func rpaDesignerResolveDelayMS(config map[string]any) (int, int, int, error) {
	baseMS := rpaDesignerConfigInt(config, "time", 500)
	if baseMS <= 0 {
		baseMS = 500
	}
	jitterMS := clampInt(rpaDesignerConfigInt(config, "jitterMs", 0), 0, 600000)
	offsetMS := int64(0)
	if jitterMS > 0 {
		randomOffset, err := rpaDesignerRandomInt64Inclusive(-int64(jitterMS), int64(jitterMS))
		if err != nil {
			return 0, 0, 0, fmt.Errorf("生成延迟随机浮动失败: %w", err)
		}
		offsetMS = randomOffset
	}
	actualMS := int64(baseMS) + offsetMS
	if actualMS < 0 {
		actualMS = 0
	}
	return baseMS, int(actualMS), int(offsetMS), nil
}

func (a *App) rpaDesignerRunExecuteWorkflow(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	workflowID := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["workflowId"], runCtx)))
	if workflowID == "" {
		return nil, fmt.Errorf("执行工作流节点缺少工作流 ID")
	}
	if rpaDesignerCallStackContains(runCtx.CallStack, workflowID) {
		return nil, fmt.Errorf("检测到工作流递归调用，已阻止: %s", workflowID)
	}
	if runCtx.InlineDepth >= 5 {
		return nil, fmt.Errorf("子工作流调用深度超过限制")
	}
	workflowName := ""
	var definition rpaDesignerWorkflowDefinition
	if runCtx.FrozenDependencies != nil {
		frozen, ok := runCtx.FrozenDependencies["workflow:"+workflowID]
		if !ok || frozen.Kind != "workflow" {
			return nil, fmt.Errorf("子工作流不在冻结的运行快照中: %s", workflowID)
		}
		workflowName = frozen.Name
		definition = frozen.Definition
	} else {
		dao, err := a.ensureRpaDAO()
		if err != nil {
			return nil, err
		}
		workflow, err := dao.GetWorkflow(workflowID)
		if err != nil {
			return nil, err
		}
		workflowName = workflow.Name
		definition, err = parseRpaDesignerWorkflowDefinition(workflow.DefinitionJSON)
		if err != nil {
			return nil, err
		}
	}

	childVariables := map[string]interface{}{}
	for key, value := range definition.Variables {
		childVariables[key] = value
	}
	for key, value := range rpaDesignerChildWorkflowVariables(config, runCtx) {
		childVariables[key] = value
	}
	childCtx := &rpaDesignerRunContext{
		Variables:          childVariables,
		LastOutput:         map[string]interface{}{},
		LastOK:             true,
		RunID:              runCtx.RunID,
		WorkflowID:         workflowID,
		Settings:           runCtx.Settings,
		CallStack:          append(rpaDesignerCopyStringSlice(runCtx.CallStack), workflowID),
		InlineDepth:        runCtx.InlineDepth + 1,
		Shared:             runCtx.Shared,
		FrozenDependencies: runCtx.FrozenDependencies,
		DOMFreshness:       runCtx.DOMFreshness,
	}
	steps, err := a.rpaDesignerRunInlineDefinition(ctx, session, definition, childCtx, "", 200)
	executeID := strings.TrimSpace(rpaDesignerConfigString(config, "executeId", ""))
	if executeID == "" {
		executeID = workflowID
	}
	childResult := map[string]interface{}{
		"workflowId": workflowID,
		"name":       workflowName,
		"executeId":  executeID,
		"variables":  childCtx.Variables,
		"table":      rpaDesignerRunTable(childCtx),
		"steps":      rpaDesignerStepSummaries(steps),
	}
	workflows := rpaDesignerWorkflowResultMap(runCtx)
	workflows[executeID] = childResult
	runCtx.Variables["__workflows"] = workflows
	output := map[string]interface{}{
		"ok":                   err == nil,
		"workflowId":           workflowID,
		"name":                 workflowName,
		"executeId":            executeID,
		"childSteps":           len(steps),
		"workflow":             childResult,
		"variable:__workflows": workflows,
	}
	if err != nil {
		output["error"] = err.Error()
		return output, err
	}
	return output, nil
}

func (a *App) rpaDesignerRunExportData(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	payload, source, err := rpaDesignerExportPayload(config, runCtx)
	if err != nil {
		return nil, err
	}
	exportType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "json"))
	if exportType == "" {
		exportType = "json"
	}
	payload = rpaDesignerApplyExportFieldConfig(payload, config)
	preview := rpaDesignerExportPreview(payload, exportType, config)
	text, contentType, ext, err := rpaDesignerFormatExportData(payload, exportType, config)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(rpaDesignerConfigString(config, "name", "unnamed"))
	if name == "" {
		name = "unnamed"
	}
	filename := rpaDesignerSafeFilename(name)
	if !strings.HasSuffix(strings.ToLower(filename), ext) {
		filename += ext
	}
	output := map[string]interface{}{
		"ok":          true,
		"source":      source,
		"type":        exportType,
		"filename":    filename,
		"contentType": contentType,
		"bytes":       len([]byte(text)),
		"data":        text,
		"dataBase64":  base64.StdEncoding.EncodeToString([]byte(text)),
		"preview":     preview,
		"saved":       false,
	}
	if rpaDesignerConfigBool(config, "previewOnly", false) {
		output["message"] = "Designer 已生成导出预览，未写入文件"
		return output, nil
	}
	exportDir := strings.TrimSpace(firstNonEmptyString(
		rpaDesignerConfigString(config, "exportDir", ""),
		rpaDesignerConfigString(config, "exportDirectory", ""),
	))
	onConflict := strings.TrimSpace(rpaDesignerConfigString(config, "onConflict", "uniquify"))
	saveMode := rpaDesignerSettingString(runCtx, "downloadSaveMode", "browser-default")
	if exportDir == "" && saveMode == "browser-default" && (onConflict == "increment" || onConflict == "append") {
		// Browser blob downloads cannot inspect or merge an existing export file.
		// These policies need a directory managed by the runner.
		saveMode = "workflow-downloads"
		output["requestedSaveMode"] = "browser-default"
	}
	output["saveMode"] = saveMode
	if exportDir != "" {
		output["saveMode"] = "node-export-dir"
		if err := rpaDesignerPersistExportDataFile(output, filename, contentType, onConflict, exportDir, config); err != nil {
			output["message"] = "Designer 已生成导出内容，但写入节点导出文件夹失败"
			return output, err
		}
		output["message"] = "Designer 导出数据已写入节点导出文件夹"
	} else {
		switch saveMode {
		case "browser-default":
			if err := rpaDesignerTriggerBrowserDownload(ctx, session, filename, contentType, stringFromAny(output["dataBase64"])); err != nil {
				output["browserDownloadError"] = err.Error()
				output["fallbackFromSaveMode"] = "browser-default"
				fallbackDir, fallbackErr := a.rpaDesignerDownloadDir()
				if fallbackErr == nil {
					fallbackErr = rpaDesignerPersistExportDataFile(output, filename, contentType, onConflict, fallbackDir, config)
				}
				if fallbackErr != nil {
					output["message"] = "Designer 已生成导出内容，但触发实例浏览器下载失败，且写入工作流下载目录失败"
					return output, err
				}
				output["saveMode"] = "workflow-downloads-fallback"
				output["browserDownload"] = false
				output["message"] = "实例浏览器下载触发失败，Designer 已回退写入工作流下载目录"
				output["warning"] = "实例浏览器下载触发失败，已回退到工作流下载目录: " + err.Error()
				break
			}
			output["saved"] = true
			output["savedToFile"] = false
			output["browserDownload"] = true
			output["message"] = "Designer 导出数据已交由实例浏览器下载"
		case "user-directory":
			targetDir, err := a.rpaDesignerDownloadDirForMode(runCtx, saveMode)
			if err != nil {
				output["message"] = "Designer 已生成导出内容，但未配置有效的用户选择下载保存目录"
				return output, err
			}
			if err := rpaDesignerPersistExportDataFile(output, filename, contentType, onConflict, targetDir, config); err != nil {
				output["message"] = "Designer 已生成导出内容，但写入用户选择目录失败"
				return output, err
			}
			output["message"] = "Designer 导出数据已写入用户选择目录"
		default:
			targetDir, err := a.rpaDesignerDownloadDir()
			if err == nil {
				err = rpaDesignerPersistExportDataFile(output, filename, contentType, onConflict, targetDir, config)
			}
			if err != nil {
				output["message"] = "Designer 已生成导出内容，但写入工作流下载目录失败"
				return output, err
			}
			output["saveMode"] = "workflow-downloads"
			output["message"] = "Designer 导出数据已写入工作流下载目录"
		}
	}
	if variableName := strings.TrimSpace(rpaDesignerConfigString(config, "assignVariableName", "")); variableName != "" {
		output["variable:"+variableName] = output["data"]
	}
	return output, nil
}

func rpaDesignerPersistExportDataFile(output map[string]interface{}, filename string, contentType string, onConflict string, targetDir string, configs ...map[string]any) error {
	var config map[string]any
	if len(configs) > 0 {
		config = configs[0]
	}
	body, err := base64.StdEncoding.DecodeString(stringFromAny(output["dataBase64"]))
	if err != nil {
		return fmt.Errorf("解码导出文件内容失败: %w", err)
	}
	savedPath, savedData, saveErr := rpaDesignerWriteExportDataFile(body, filename, contentType, onConflict, targetDir, config)
	if saveErr != nil {
		return saveErr
	}
	output["saved"] = true
	output["savedToFile"] = true
	output["filePath"] = savedPath
	output["filename"] = filepath.Base(savedPath)
	output["downloadDir"] = filepath.Dir(savedPath)
	output["data"] = string(savedData)
	output["dataBase64"] = base64.StdEncoding.EncodeToString(savedData)
	output["bytes"] = len(savedData)
	return nil
}

func rpaDesignerTriggerBrowserDownload(ctx context.Context, session *rpaDesignerTargetSession, filename string, contentType string, dataBase64 string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if session == nil {
		return fmt.Errorf("Designer session 未初始化，无法触发实例浏览器下载")
	}
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		filename = fmt.Sprintf("rpa-export-%d.txt", time.Now().UnixNano())
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/octet-stream"
	}
	downloadTarget, ok := rpaDesignerResolveBrowserDownloadTarget(session)
	if !ok {
		return fmt.Errorf("未找到可用的实例浏览器页面，无法触发下载")
	}
	expression := fmt.Sprintf(`(() => {
  const filename = %s;
  const contentType = %s;
  const dataBase64 = %s;
  try {
    const binary = atob(dataBase64);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
    const blob = new Blob([bytes], { type: contentType || "application/octet-stream" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename || "rpa-export";
    anchor.style.display = "none";
    (document.body || document.documentElement).appendChild(anchor);
    anchor.click();
    setTimeout(() => {
      try { URL.revokeObjectURL(url); } catch (_) {}
      try { anchor.remove(); } catch (_) {}
    }, 1000);
    return { ok: true, filename };
  } catch (error) {
    return { ok: false, error: error && error.message ? error.message : String(error) };
  }
})()`, rpaDesignerJSONLiteral(filename), rpaDesignerJSONLiteral(contentType), rpaDesignerJSONLiteral(dataBase64))
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, downloadTarget, expression, false)
	if err != nil {
		return err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return fmt.Errorf("%s", rpaDesignerOutputError(output, "实例浏览器下载触发失败"))
	}
	return nil
}

func rpaDesignerResolveBrowserDownloadTarget(session *rpaDesignerTargetSession) (windowSyncTarget, bool) {
	if session == nil || session.DebugPort <= 0 {
		return windowSyncTarget{}, false
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		if strings.TrimSpace(session.Target.Id) != "" || strings.TrimSpace(session.Target.WebSocketURL) != "" || strings.TrimSpace(session.Target.Url) != "" {
			return session.Target, true
		}
		return windowSyncTarget{}, false
	}
	if target, _, ok := rpaDesignerFindTargetByIDOrURL(targets, session.Target.Id, session.Target.Url, ""); ok {
		return target, true
	}
	for _, target := range targets {
		if strings.TrimSpace(target.WebSocketURL) != "" && strings.TrimSpace(target.Url) != "" {
			return target, true
		}
	}
	return windowSyncTarget{}, false
}

func (a *App) rpaDesignerRunBlocksGroup(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if runCtx.InlineDepth >= 5 {
		return nil, fmt.Errorf("模块组嵌套深度超过限制")
	}
	definition, packageMeta, err := a.rpaDesignerResolveBlocksGroupDefinition(node.Config, runCtx)
	if err != nil {
		return nil, err
	}
	if len(definition.Nodes) == 0 {
		return map[string]interface{}{
			"ok":      true,
			"message": "模块组为空，已透传上一个节点输出",
			"value":   cloneInterfaceMap(runCtx.LastOutput),
		}, nil
	}
	groupCtx := &rpaDesignerRunContext{
		Variables:          runCtx.Variables,
		LastOutput:         cloneInterfaceMap(runCtx.LastOutput),
		LastOK:             runCtx.LastOK,
		RunID:              runCtx.RunID,
		WorkflowID:         runCtx.WorkflowID,
		Settings:           runCtx.Settings,
		CallStack:          rpaDesignerCopyStringSlice(runCtx.CallStack),
		InlineDepth:        runCtx.InlineDepth + 1,
		FrozenDependencies: runCtx.FrozenDependencies,
		DOMFreshness:       runCtx.DOMFreshness,
		Shared:             runCtx.Shared,
	}
	steps, err := a.rpaDesignerRunInlineDefinition(ctx, session, definition, groupCtx, "", 100)
	runCtx.LastOutput = groupCtx.LastOutput
	runCtx.LastOK = groupCtx.LastOK
	output := map[string]interface{}{
		"ok":         err == nil,
		"groupSteps": len(steps),
		"steps":      rpaDesignerStepSummaries(steps),
		"value":      cloneInterfaceMap(groupCtx.LastOutput),
	}
	for key, value := range packageMeta {
		output[key] = value
	}
	if err != nil {
		output["error"] = err.Error()
		return output, err
	}
	return output, nil
}

func (a *App) rpaDesignerResolveBlocksGroupDefinition(config map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerWorkflowDefinition, map[string]interface{}, error) {
	packageID := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(firstNonEmptyString(config["packageId"], config["packageID"], config["package"]), runCtx)))
	if packageID == "" {
		return rpaDesignerBlocksGroupDefinition(config), map[string]interface{}{"source": "inline"}, nil
	}
	workflowID := ""
	if runCtx != nil {
		workflowID = strings.TrimSpace(runCtx.WorkflowID)
	}
	if runCtx != nil && runCtx.FrozenDependencies != nil {
		frozen, ok := runCtx.FrozenDependencies["package:"+packageID]
		if !ok || frozen.Kind != "package" || (workflowID != "" && frozen.WorkflowID != workflowID) {
			return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("Designer 包不在冻结的运行快照中: %s", packageID)
		}
		return frozen.Definition, map[string]interface{}{
			"source": "package", "packageId": frozen.ID, "packageName": frozen.Name, "packageType": frozen.PackageType,
		}, nil
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, err
	}
	pkg, err := dao.GetDesignerPackage(packageID)
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("读取 Designer 包失败: %w", err)
	}
	if workflowID != "" && strings.TrimSpace(pkg.WorkflowID) != workflowID {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("Designer 包不属于当前工作流: %s", packageID)
	}
	definition, err := parseRpaDesignerWorkflowDefinition(pkg.DefinitionJSON)
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("Designer 包 definition 无效: %w", err)
	}
	return definition, map[string]interface{}{"source": "package", "packageId": pkg.PackageID, "packageName": pkg.Name, "packageType": pkg.PackageType}, nil
}

func (a *App) rpaDesignerRunClipboard(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	action := strings.TrimSpace(firstNonEmptyString(config["type"], config["action"]))
	if action == "" {
		action = "get"
	}
	switch action {
	case "insert", "set", "copy":
		text, sourceMeta, err := rpaDesignerClipboardInsertText(session, config, runCtx)
		if err != nil {
			return nil, err
		}
		rpaDesignerSetRuntimeValue(runCtx, "__clipboard", text)
		if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			_, _ = rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(async () => {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(%s);
      return true;
    }
  } catch (_) {}
  return false;
})()`, rpaDesignerJSONLiteral(text)), true)
		}
		output := map[string]interface{}{"ok": true, "action": "insert", "data": text, "value": text, "variable:__clipboard": text}
		for key, value := range sourceMeta {
			output[key] = value
		}
		return output, nil
	default:
		text := rpaDesignerConditionComparableString(runCtx.Variables["__clipboard"])
		if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(async () => {
  try {
    if (navigator.clipboard && navigator.clipboard.readText) return await navigator.clipboard.readText();
  } catch (_) {}
  return "";
})()`, true); err == nil && strings.TrimSpace(stringFromAny(value)) != "" {
				text = stringFromAny(value)
				rpaDesignerSetRuntimeValue(runCtx, "__clipboard", text)
			}
		}
		output := map[string]interface{}{"ok": true, "action": "get", "data": text, "value": text}
		if rpaDesignerConfigBool(config, "assignVariable", false) {
			if variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", "")); variableName != "" {
				output["variable:"+variableName] = text
			}
		}
		if rpaDesignerConfigBool(config, "saveData", false) {
			column := strings.TrimSpace(rpaDesignerConfigString(config, "dataColumn", "clipboard"))
			if column == "" {
				column = "clipboard"
			}
			table := rpaDesignerRunTable(runCtx)
			table = append(table, map[string]interface{}{column: text})
			output["variable:__table"] = table
			output["tableRows"] = len(table)
		}
		return output, nil
	}
}

func rpaDesignerClipboardInsertText(session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (string, map[string]interface{}, error) {
	source := strings.TrimSpace(firstNonEmptyString(config["copySource"], config["clipboardSource"], config["sourceType"], config["source"]))
	if rpaDesignerConfigBool(config, "copySelectedText", false) {
		source = "selected-text"
	}
	if source == "" {
		source = "text"
	}
	meta := map[string]interface{}{"source": source}
	switch source {
	case "selected-text", "selection":
		text := ""
		if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(() => String(window.getSelection ? window.getSelection().toString() : ""))()`, false); err == nil {
				text = stringFromAny(value)
			}
		}
		if text == "" {
			text = rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(firstNonEmptyString(config["dataToCopy"], config["text"], config["value"]), runCtx))
			meta["fallback"] = "text"
		}
		return text, meta, nil
	case "variable":
		name := strings.TrimSpace(firstNonEmptyString(config["sourceVariableName"], config["sourceVarName"], config["varSourceName"], config["variableSourceName"], config["variableName"]))
		if name == "" {
			return "", meta, fmt.Errorf("剪切板写入来源变量不能为空")
		}
		value, ok := rpaDesignerLookupRunValue(name, runCtx)
		if !ok && !strings.HasPrefix(name, "variables.") {
			value, ok = rpaDesignerLookupRunValue("variables."+name, runCtx)
		}
		if !ok {
			return "", meta, fmt.Errorf("剪切板写入来源变量不存在: %s", name)
		}
		meta["sourceName"] = name
		return rpaDesignerConditionComparableString(value), meta, nil
	case "table-column", "data-column", "column":
		column := strings.TrimSpace(firstNonEmptyString(config["sourceDataColumn"], config["sourceColumn"], config["dataColumnSource"]))
		if column == "" {
			return "", meta, fmt.Errorf("剪切板写入来源表格列不能为空")
		}
		table := rpaDesignerRunTable(runCtx)
		for index := len(table) - 1; index >= 0; index-- {
			if value, ok := table[index][column]; ok {
				meta["sourceName"] = column
				meta["rowIndex"] = index
				return rpaDesignerConditionComparableString(value), meta, nil
			}
		}
		return "", meta, fmt.Errorf("剪切板写入来源表格列不存在或表格为空: %s", column)
	default:
		text := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(firstNonEmptyString(config["dataToCopy"], config["text"], config["value"]), runCtx))
		meta["source"] = "text"
		return text, meta, nil
	}
}

func (a *App) rpaDesignerRunEmail(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runCtx != nil && !rpaDesignerConfigBool(config, "disableBlock", false) {
		readiness := rpaDesignerEmailReadinessFromSettings(config, cloneInterfaceMap(runCtx.Settings))
		if !readiness.Ready {
			return nil, fmt.Errorf("邮箱节点待用户配置：%s", strings.Join(readiness.Missing, "；"))
		}
	}
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["mode"], config["action"])))
	if mode == "" {
		mode = "generate"
	}
	provider := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["provider"], config["service"])))
	sessionKey := rpaDesignerConfiguredEmailSessionKey(config)
	switch mode {
	case "generate", "create", "new":
		config = rpaDesignerRenderConfigMapTemplates(config, runCtx)
		provider = strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["provider"], config["service"])))
		sessionKey = rpaDesignerConfiguredEmailSessionKey(config)
		if provider == "" || provider == "auto" {
			provider = "outlook-pool"
		}
		if sessionKey == "" {
			sessionKey = "default"
		}
		return a.rpaDesignerRunEmailGenerate(ctx, config, runCtx, provider, sessionKey)
	case "receive-code", "receive", "wait-code", "code":
		return a.rpaDesignerRunEmailReceiveCode(ctx, config, runCtx, provider, sessionKey)
	default:
		return nil, fmt.Errorf("未知邮箱节点动作: %s", mode)
	}
}

func (a *App) rpaDesignerRunRandomGenerator(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if rawOutputs, hasOutputs := config["outputs"]; hasOutputs {
		outputs := rpaDesignerMapList(rawOutputs)
		if len(outputs) == 0 {
			return nil, fmt.Errorf("随机生成器至少需要配置一个输出变量")
		}
		return rpaDesignerRunRandomGeneratorOutputs(ctx, outputs)
	}

	generatorType, value, err := rpaDesignerGenerateRandomGeneratorValue(config)
	if err != nil {
		return nil, err
	}
	variableName := strings.TrimSpace(firstNonEmptyString(config["variableName"], "generatedValue"))
	output := map[string]interface{}{
		"ok":                       true,
		"value":                    value,
		"generatedValue":           value,
		"generatorType":            generatorType,
		"variable:" + variableName: value,
		"variable:generatedValue":  value,
	}
	output["variables"] = map[string]interface{}{variableName: value}
	switch generatorType {
	case "random-words":
		output["variable:generatedWord"] = value
	case "password-phrase":
		output["variable:generatedPhrase"] = value
	case "password":
		output["variable:generatedPassword"] = value
	}
	return output, nil
}

func rpaDesignerRunRandomGeneratorOutputs(ctx context.Context, outputs []map[string]any) (map[string]interface{}, error) {
	generated := make([]map[string]interface{}, 0, len(outputs))
	values := map[string]interface{}{}
	seenNames := map[string]struct{}{}
	for index, item := range outputs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		variableName := strings.TrimSpace(firstNonEmptyString(item["variableName"], item["outputVariableName"], item["name"]))
		if variableName == "" {
			return nil, fmt.Errorf("随机生成器第 %d 个输出缺少变量名", index+1)
		}
		if _, exists := seenNames[variableName]; exists {
			return nil, fmt.Errorf("随机生成器输出变量名重复: %s", variableName)
		}
		seenNames[variableName] = struct{}{}
		generatorType, value, err := rpaDesignerGenerateRandomGeneratorValue(item)
		if err != nil {
			return nil, fmt.Errorf("随机生成器输出 %s 生成失败: %w", variableName, err)
		}
		values[variableName] = value
		generated = append(generated, map[string]interface{}{
			"variableName":  variableName,
			"generatorType": generatorType,
			"value":         value,
		})
	}
	output := map[string]interface{}{
		"ok":      true,
		"count":   len(generated),
		"outputs": generated,
		"values":  values,
	}
	for variableName, value := range values {
		output["variable:"+variableName] = value
	}
	return output, nil
}

func rpaDesignerGenerateRandomGeneratorValue(config map[string]any) (string, string, error) {
	generatorType := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["generatorType"], config["type"], config["mode"], "random-words")))
	switch generatorType {
	case "word", "words", "random-word", "random-words":
		generatorType = "random-words"
	case "phrase", "passphrase", "password-phrase":
		generatorType = "password-phrase"
	case "password", "random-password":
		generatorType = "password"
	case "date", "random-date", "date-range":
		generatorType = "random-date"
	case "number", "random-number", "integer", "random-integer":
		generatorType = "random-number"
	default:
		return "", "", fmt.Errorf("未知生成器类型: %s", generatorType)
	}

	value := ""
	var err error
	switch generatorType {
	case "random-words":
		value = rpaDesignerGenerateRandomWord(config)
	case "password-phrase":
		value = rpaDesignerGeneratePasswordPhrase(config)
	case "password":
		value, err = rpaDesignerGenerateRandomPassword(config)
		if err != nil {
			return "", "", err
		}
	case "random-date":
		value, err = rpaDesignerGenerateRandomDate(config)
		if err != nil {
			return "", "", err
		}
	case "random-number":
		value, err = rpaDesignerGenerateRandomNumber(config)
		if err != nil {
			return "", "", err
		}
	}
	value = rpaDesignerApplyRandomGeneratorAdditionalContent(value, config)
	if value == "" {
		return "", "", fmt.Errorf("生成器未生成有效内容")
	}
	return generatorType, value, nil
}

func rpaDesignerGenerateRandomDate(config map[string]any) (string, error) {
	now := time.Now().UTC()
	defaultStart := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	defaultEnd := time.Date(now.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
	start, err := rpaDesignerParseGeneratorDate(rpaDesignerConfigString(config, "dateStart", ""), defaultStart)
	if err != nil {
		return "", fmt.Errorf("随机日期开始日期无效: %w", err)
	}
	end, err := rpaDesignerParseGeneratorDate(rpaDesignerConfigString(config, "dateEnd", ""), defaultEnd)
	if err != nil {
		return "", fmt.Errorf("随机日期结束日期无效: %w", err)
	}
	if start.After(end) {
		return "", fmt.Errorf("随机日期开始日期不能晚于结束日期")
	}
	days := int64(end.Sub(start) / (24 * time.Hour))
	offset, err := rpaDesignerRandomInt64Inclusive(0, days)
	if err != nil {
		return "", fmt.Errorf("随机日期生成失败: %w", err)
	}
	selected := start.AddDate(0, 0, int(offset))
	parts := map[string]string{
		"year":  selected.Format("2006"),
		"month": selected.Format("01"),
		"day":   selected.Format("02"),
	}
	order := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["dateOrder"], config["dateFormat"], "ymd")))
	var ordered []string
	switch order {
	case "mdy", "month-day-year", "月日年":
		ordered = []string{parts["month"], parts["day"], parts["year"]}
	case "dmy", "day-month-year", "日月年":
		ordered = []string{parts["day"], parts["month"], parts["year"]}
	default:
		ordered = []string{parts["year"], parts["month"], parts["day"]}
	}
	separator := rpaDesignerConfigString(config, "dateSeparator", "-")
	switch strings.ToLower(strings.TrimSpace(separator)) {
	case "none", "无", "无分隔符":
		separator = ""
	case "slash", "斜线":
		separator = "/"
	case "hyphen", "短横线":
		separator = "-"
	case "dot", "点号":
		separator = "."
	}
	return strings.Join(ordered, separator), nil
}

func rpaDesignerParseGeneratorDate(value string, fallback time.Time) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	for _, layout := range []string{"2006-01-02", "2006/01/02", "2006.01.02", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("%q，支持 YYYY-MM-DD、YYYY/MM/DD 或 RFC3339", value)
}

func rpaDesignerGenerateRandomNumber(config map[string]any) (string, error) {
	min := rpaDesignerConfigFloat(config, "numberMin", 0)
	max := rpaDesignerConfigFloat(config, "numberMax", 100)
	if math.IsNaN(min) || math.IsInf(min, 0) || math.IsNaN(max) || math.IsInf(max, 0) {
		return "", fmt.Errorf("随机数字范围必须是有效数字")
	}
	if min > max {
		return "", fmt.Errorf("随机数字最小值不能大于最大值")
	}
	decimals := rpaDesignerConfigInt(config, "numberDecimals", 0)
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 8 {
		decimals = 8
	}
	scale := math.Pow10(decimals)
	minScaledFloat := math.Ceil(min*scale - 1e-9)
	maxScaledFloat := math.Floor(max*scale + 1e-9)
	if minScaledFloat < -9.22e18 || maxScaledFloat > 9.22e18 || minScaledFloat > maxScaledFloat {
		return "", fmt.Errorf("随机数字范围超出可生成范围，请缩小范围或调整小数位数")
	}
	minScaled := int64(minScaledFloat)
	maxScaled := int64(maxScaledFloat)
	selected, err := rpaDesignerRandomInt64Inclusive(minScaled, maxScaled)
	if err != nil {
		return "", fmt.Errorf("随机数字生成失败: %w", err)
	}
	return strconv.FormatFloat(float64(selected)/scale, 'f', decimals, 64), nil
}

func rpaDesignerRandomInt64Inclusive(min, max int64) (int64, error) {
	if min > max {
		return 0, fmt.Errorf("随机整数范围无效")
	}
	span := new(big.Int).Sub(big.NewInt(max), big.NewInt(min))
	span.Add(span, big.NewInt(1))
	value, err := cryptorand.Int(cryptorand.Reader, span)
	if err != nil {
		return 0, err
	}
	return value.Int64() + min, nil
}

func rpaDesignerApplyRandomGeneratorAdditionalContent(value string, config map[string]any) string {
	additionalContent := rpaDesignerConfigString(config, "additionalContent", "")
	if additionalContent == "" {
		additionalContent = rpaDesignerConfigString(config, "fixedContent", "")
	}
	if additionalContent == "" {
		additionalContent = rpaDesignerConfigString(config, "appendContent", "")
	}
	if additionalContent == "" {
		return value
	}
	position := strings.ToLower(strings.TrimSpace(firstNonEmptyString(
		config["additionalContentPosition"],
		config["appendPosition"],
		config["placement"],
		"suffix",
	)))
	switch position {
	case "prefix", "prepend", "before", "start", "开头":
		return additionalContent + value
	default:
		return value + additionalContent
	}
}

func rpaDesignerGenerateRandomWord(config map[string]any) string {
	word := rpaDesignerGeneratorWordList[secureRandomIndex(len(rpaDesignerGeneratorWordList))]
	if rpaDesignerConfigBool(config, "capitalizeWords", true) {
		word = strings.ToUpper(word[:1]) + word[1:]
	}
	if rpaDesignerConfigBool(config, "includeNumbers", true) {
		digitLength := rpaDesignerConfigInt(config, "wordNumberLength", 4)
		if digitLength < 1 {
			digitLength = 1
		}
		if digitLength > 8 {
			digitLength = 8
		}
		word += rpaDesignerRandomStringFromAlphabet("0123456789", digitLength)
	}
	return word
}

func rpaDesignerGeneratePasswordPhrase(config map[string]any) string {
	count := rpaDesignerConfigInt(config, "wordCount", 6)
	if count < 3 {
		count = 3
	}
	if count > 20 {
		count = 20
	}
	separator := rpaDesignerConfigString(config, "wordSeparator", "-")
	if separator == "" {
		separator = "-"
	}
	capitalize := rpaDesignerConfigBool(config, "capitalizeWords", false)
	words := make([]string, 0, count)
	for index := 0; index < count; index++ {
		word := rpaDesignerGeneratorWordList[secureRandomIndex(len(rpaDesignerGeneratorWordList))]
		if capitalize {
			word = strings.ToUpper(word[:1]) + word[1:]
		}
		words = append(words, word)
	}
	value := strings.Join(words, separator)
	if rpaDesignerConfigBool(config, "includeNumbers", false) {
		digitLength := rpaDesignerConfigInt(config, "wordNumberLength", 4)
		if digitLength < 1 {
			digitLength = 1
		}
		if digitLength > 8 {
			digitLength = 8
		}
		value += separator + rpaDesignerRandomStringFromAlphabet("0123456789", digitLength)
	}
	return value
}

func rpaDesignerGenerateRandomPassword(config map[string]any) (string, error) {
	length := rpaDesignerConfigInt(config, "length", 16)
	if length < 5 || length > 128 {
		return "", fmt.Errorf("密码长度必须在 5 和 128 之间")
	}
	upper := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lower := "abcdefghijklmnopqrstuvwxyz"
	digits := "0123456789"
	special := rpaDesignerConfigString(config, "specialCharacters", "!@#$%^&*")
	avoidAmbiguous := rpaDesignerConfigBool(config, "avoidAmbiguous", false)
	if avoidAmbiguous {
		upper = rpaDesignerRemoveGeneratorCharacters(upper, "IO")
		lower = rpaDesignerRemoveGeneratorCharacters(lower, "ilo")
		digits = rpaDesignerRemoveGeneratorCharacters(digits, "01")
	}

	includeUpper := rpaDesignerConfigBool(config, "includeUppercase", true)
	includeLower := rpaDesignerConfigBool(config, "includeLowercase", true)
	includeDigits := rpaDesignerConfigBool(config, "includeDigits", rpaDesignerConfigBool(config, "includeNumbers", true))
	includeSpecial := rpaDesignerConfigBool(config, "includeSpecial", false)
	if !includeUpper && !includeLower && !includeDigits && !includeSpecial {
		return "", fmt.Errorf("密码至少需要选择一种字符类型")
	}
	if includeUpper && upper == "" || includeLower && lower == "" || includeDigits && digits == "" || includeSpecial && strings.TrimSpace(special) == "" {
		return "", fmt.Errorf("密码字符集为空，无法生成密码")
	}

	parts := make([]string, 0, 4)
	required := make([]string, 0, 8)
	if includeUpper {
		parts = append(parts, upper)
		required = append(required, rpaDesignerRandomStringFromAlphabet(upper, 1))
	}
	if includeLower {
		parts = append(parts, lower)
		required = append(required, rpaDesignerRandomStringFromAlphabet(lower, 1))
	}
	if includeDigits {
		parts = append(parts, digits)
		minDigits := rpaDesignerConfigInt(config, "minDigits", 1)
		if minDigits < 0 {
			minDigits = 0
		}
		if minDigits > length {
			return "", fmt.Errorf("数字最少个数不能超过密码长度")
		}
		if minDigits > 0 {
			required = append(required, rpaDesignerRandomStringFromAlphabet(digits, minDigits))
		}
	}
	if includeSpecial {
		parts = append(parts, special)
		minSpecial := rpaDesignerConfigInt(config, "minSpecial", 0)
		if minSpecial < 0 {
			minSpecial = 0
		}
		if minSpecial > length {
			return "", fmt.Errorf("特殊符号最少个数不能超过密码长度")
		}
		if minSpecial > 0 {
			required = append(required, rpaDesignerRandomStringFromAlphabet(special, minSpecial))
		}
	}
	if len(required) > length {
		return "", fmt.Errorf("密码长度不足以满足所选字符类型的最少数量")
	}
	value := strings.Join(required, "")
	value += rpaDesignerRandomStringFromAlphabet(strings.Join(parts, ""), length-len([]rune(value)))
	return rpaDesignerShuffleGeneratorString(value), nil
}

func rpaDesignerRemoveGeneratorCharacters(value string, excluded string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(excluded, r) {
			return -1
		}
		return r
	}, value)
}

func rpaDesignerRandomStringFromAlphabet(alphabet string, length int) string {
	if length <= 0 || alphabet == "" {
		return ""
	}
	runes := []rune(alphabet)
	result := make([]rune, length)
	for index := range result {
		result[index] = runes[secureRandomIndex(len(runes))]
	}
	return string(result)
}

func rpaDesignerShuffleGeneratorString(value string) string {
	runes := []rune(value)
	for index := len(runes) - 1; index > 0; index-- {
		other := secureRandomIndex(index + 1)
		runes[index], runes[other] = runes[other], runes[index]
	}
	return string(runes)
}

var rpaDesignerGeneratorWordList = []string{
	"amber", "anchor", "apple", "apricot", "arrow", "atlas", "autumn", "badger", "bamboo", "banana",
	"beacon", "berry", "birch", "blossom", "blue", "breeze", "bridge", "bright", "brook", "cactus", "candle",
	"canyon", "caramel", "cedar", "cherry", "circle", "cloud", "clover", "coffee", "comet", "coral",
	"cosmic", "crystal", "daisy", "dawn", "delta", "desert", "diamond", "dolphin", "dragon", "dream",
	"eagle", "ember", "emerald", "falcon", "feather", "fern", "field", "fire", "flame", "floral",
	"forest", "fox", "fractal", "frost", "galaxy", "garden", "glacier", "golden", "granite", "grape",
	"green", "harbor", "harmony", "hazel", "helium", "honey", "horizon", "island", "ivory", "jasmine",
	"jungle", "juniper", "kettle", "kingdom", "kitten", "lagoon", "lantern", "laurel", "lemon", "liberty",
	"lilac", "linden", "lion", "lotus", "magnet", "maple", "marble", "meadow", "melon", "mercury",
	"meteor", "midnight", "mint", "mirror", "misty", "moon", "morning", "mosaic", "mountain", "nectar",
	"neon", "night", "north", "nova", "oasis", "ocean", "olive", "orange", "orchid", "otter",
	"panda", "peach", "pearl", "pebble", "pepper", "phoenix", "piano", "pilot", "planet", "plum",
	"polar", "poppy", "portal", "prairie", "prism", "puzzle", "quartz", "rabbit", "rainbow", "raven",
	"redwood", "reef", "river", "rocket", "rose", "saffron", "sage", "sapphire", "saturn", "scarlet",
	"shadow", "shell", "silver", "sky", "solstice", "spark", "spirit", "spring", "star", "stone",
	"storm", "summer", "sunset", "swift", "tangerine", "temple", "thunder", "tiger", "topaz", "travel",
	"tulip", "valley", "velvet", "venus", "violet", "walnut", "water", "willow", "winter", "wizard",
	"wonder", "yellow", "zephyr", "zinnia",
}

func (a *App) rpaDesignerRunEmailGenerate(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext, provider string, sessionKey string) (map[string]interface{}, error) {
	now := time.Now().Format(time.RFC3339Nano)
	switch provider {
	case "outlook-pool", "hotmail", "outlook":
		account, err := rpaDesignerPickEmailAccount(runCtx, config)
		if err != nil {
			return nil, err
		}
		accountEmail := strings.TrimSpace(firstNonEmptyString(account["email"], account["address"], account["username"]))
		if accountEmail == "" {
			return nil, fmt.Errorf("Hotmail / Outlook 账号池记录缺少 email")
		}
		address := accountEmail
		aliasTag := ""
		generatedAlias := false
		aliasPoolEntry := map[string]interface{}{}
		aliasPoolStats := map[string]interface{}{}
		if rpaDesignerOutlookAddressMode(config, account) == "plus-alias" {
			aliasPoolEntry, aliasPoolStats, err = rpaDesignerAcquireOutlookAlias(runCtx, config, account, sessionKey)
			if err != nil {
				return nil, err
			}
			address = firstNonEmptyString(aliasPoolEntry["address"])
			aliasTag = firstNonEmptyString(aliasPoolEntry["aliasTag"])
			generatedAlias = true
		}
		// Plus Addressing 是收件别名：邮件仍进入原始 Outlook/Hotmail 邮箱，
		// 但每个别名在本流程内独立结算，不能因为使用别名而消耗原始账号。
		if !generatedAlias && rpaDesignerEmailAddressGenerated(runCtx, address) {
			return nil, fmt.Errorf("邮箱地址 %s 已在本次运行使用，账号池未提供新邮箱", address)
		}
		session := map[string]interface{}{
			"provider":           "outlook-pool",
			"sessionKey":         sessionKey,
			"address":            address,
			"email":              address,
			"accountEmail":       accountEmail,
			"mailboxEmail":       accountEmail,
			"accountId":          firstNonEmptyString(account["id"], account["accountId"], accountEmail),
			"aliasTag":           aliasTag,
			"generatedAlias":     generatedAlias,
			"createdAt":          now,
			"generatedAt":        now,
			"lifecycleStatus":    "active",
			"codeReceived":       false,
			"codeInputCompleted": false,
		}
		if generatedAlias {
			for key, value := range aliasPoolStats {
				session[key] = value
			}
			session["aliasPoolKey"] = firstNonEmptyString(aliasPoolEntry["poolKey"], rpaDesignerEmailAccountIdentity(account))
			session["accountUsageStatus"] = "alias-reserved"
			session["accountUsageKey"] = firstNonEmptyString(aliasPoolEntry["poolKey"], rpaDesignerEmailAccountIdentity(account))
		} else {
			rpaDesignerMarkEmailAccountReserved(runCtx, session)
		}
		rpaDesignerUpdateEmailAddressLifecycle(runCtx, session, "active")
		return rpaDesignerEmailSessionOutput(config, runCtx, sessionKey, session, "", true), nil
	case "cloudflare-temp", "cloudflare", "api":
		service := rpaDesignerMergedEmailAPIConfig(runCtx, config)
		address := ""
		sessionID := ""
		if rpaDesignerCloudflareTempEmailConfigMeaningful(service) {
			createdAddress, createdSessionID, err := rpaDesignerCloudflareTempEmailCreate(ctx, service)
			if err != nil {
				return nil, err
			}
			address = createdAddress
			sessionID = createdSessionID
		}
		apiURL := strings.TrimSpace(firstNonEmptyString(service["createUrl"], service["createApiUrl"], service["apiUrl"], service["url"]))
		if address == "" && apiURL != "" {
			response, err := rpaDesignerEmailAPICall(ctx, service, "create")
			if err != nil {
				return nil, err
			}
			emailPath := strings.TrimSpace(firstNonEmptyString(service["emailPath"], "email"))
			sessionIDPath := strings.TrimSpace(firstNonEmptyString(service["sessionIdPath"], "sessionId"))
			address = rpaDesignerEmailAddressFromCreateResponse(response, emailPath)
			sessionID = rpaDesignerEmailSessionIDFromCreateResponse(response, sessionIDPath)
		}
		if address == "" {
			domain := strings.TrimSpace(firstNonEmptyString(service["domain"], config["domain"]))
			if domain == "" {
				return nil, fmt.Errorf("邮箱 API 未返回地址，且未配置 domain 作为本地生成兜底")
			}
			address = rpaDesignerRandomEmailAddress(strings.TrimSpace(firstNonEmptyString(service["localPartPrefix"], config["localPartPrefix"], "trace")), domain)
		}
		if rpaDesignerEmailAddressGenerated(runCtx, address) {
			return nil, fmt.Errorf("邮箱服务返回了本次运行已经使用的邮箱地址 %s，请检查邮箱服务是否支持生成新邮箱", address)
		}
		session := map[string]interface{}{
			"provider":           provider,
			"sessionKey":         sessionKey,
			"address":            address,
			"email":              address,
			"sessionId":          sessionID,
			"createdAt":          now,
			"generatedAt":        now,
			"lifecycleStatus":    "active",
			"codeReceived":       false,
			"codeInputCompleted": false,
		}
		rpaDesignerUpdateEmailAddressLifecycle(runCtx, session, "active")
		return rpaDesignerEmailSessionOutput(config, runCtx, sessionKey, session, "", true), nil
	case "lemon-mail", "cloud-mail":
		service := rpaDesignerMergedLemonMailConfig(runCtx, config)
		address, accountID, serverTime, err := a.rpaDesignerLemonMailCreateMailboxWithTime(ctx, service, config)
		if err != nil {
			return nil, err
		}
		if runCtx != nil {
			if runCtx.EmailServiceSessions == nil {
				runCtx.EmailServiceSessions = map[string]map[string]interface{}{}
			}
			// 只保存本轮收码所需的服务配置和 accountId；仍属于内存私有状态。
			privateService := cloneInterfaceMap(service)
			privateService["accountId"] = accountID
			privateService["address"] = address
			runCtx.EmailServiceSessions[sessionKey] = privateService
		}
		if rpaDesignerEmailAddressGenerated(runCtx, address) {
			return nil, fmt.Errorf("邮箱服务返回了本次运行已经使用的邮箱地址 %s，请检查邮箱服务是否支持生成新邮箱", address)
		}
		session := map[string]interface{}{
			"provider":           "lemon-mail",
			"sessionKey":         sessionKey,
			"address":            address,
			"email":              address,
			"accountId":          accountID,
			"createdAt":          now,
			"generatedAt":        now,
			"lifecycleStatus":    "active",
			"codeReceived":       false,
			"codeInputCompleted": false,
		}
		if !serverTime.IsZero() {
			// Store separately so local lifecycle timestamps remain useful for logs.
			// This public timestamp also survives storage round-trips and resumes.
			session["serverGeneratedAt"] = serverTime.UTC().Format(time.RFC3339Nano)
		}
		rpaDesignerUpdateEmailAddressLifecycle(runCtx, session, "active")
		return rpaDesignerEmailSessionOutput(config, runCtx, sessionKey, session, "", true), nil
	default:
		return nil, fmt.Errorf("未知邮箱服务来源: %s", provider)
	}
}

func (a *App) rpaDesignerRunEmailReceiveCode(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext, provider string, sessionKey string) (map[string]interface{}, error) {
	session, effectiveSessionKey, ok := rpaDesignerEmailSessionForReceive(runCtx, config, sessionKey)
	if !ok {
		if variableName, address := rpaDesignerEmailReceiveAddressVariable(config, runCtx); address != "" {
			return nil, fmt.Errorf("邮箱变量 %s 当前值 %s 未找到对应邮箱会话，请确认接收节点连接的是本轮生成邮箱节点", variableName, address)
		}
		return nil, fmt.Errorf("未找到邮箱会话: %s，请先在同一流程前面执行“生成邮箱”节点", sessionKey)
	}
	sessionKey = effectiveSessionKey
	if variableName, address := rpaDesignerEmailReceiveAddressVariable(config, runCtx); address != "" {
		session["resolvedEmailVariableName"] = variableName
		session["resolvedEmailAddress"] = address
	}
	config = rpaDesignerRenderEmailServiceConfig(config, runCtx, session)
	requestedProvider := provider
	sessionProvider := strings.ToLower(strings.TrimSpace(stringFromAny(session["provider"])))
	if sessionProvider != "" {
		provider = sessionProvider
	} else if provider == "" || provider == "auto" {
		provider = "api"
	}
	checkMethod := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["checkMethod"], "auto")))
	if checkMethod == "auto" {
		checkMethod = rpaDesignerEmailAutoCheckMethod(runCtx, config, provider, session)
	}
	requestedCheckMethod := checkMethod
	if rpaDesignerEmailProviderUsesHTTPAPI(provider) && (checkMethod == "graph" || checkMethod == "microsoft-graph" || checkMethod == "imap" || rpaDesignerEmailCheckMethodIsOutlook(checkMethod)) {
		checkMethod = "api"
	}
	session["requestedProvider"] = requestedProvider
	session["effectiveProvider"] = provider
	session["requestedCheckMethod"] = requestedCheckMethod
	session["effectiveCheckMethod"] = checkMethod
	if rpaDesignerEmailCheckMethodIsOutlook(checkMethod) {
		account, ok := rpaDesignerEmailAccountForSession(runCtx, session)
		if !ok {
			return nil, fmt.Errorf("Outlook REST 查信需要在账号池中找到当前邮箱账号: %s", stringFromAny(session["address"]))
		}
		receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, account, session)
		rpaDesignerEmailRecordFilterAfter(session, receiveConfig, account)
		code, message, err := rpaDesignerOutlookWaitForCode(ctx, account, receiveConfig)
		if err != nil {
			return nil, err
		}
		session["code"] = code
		session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
		session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
		return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
	}
	if checkMethod == "graph" || checkMethod == "microsoft-graph" {
		account, ok := rpaDesignerEmailAccountForSession(runCtx, session)
		if !ok {
			return nil, fmt.Errorf("Microsoft Graph 查信需要在账号池中找到当前邮箱账号: %s", stringFromAny(session["address"]))
		}
		receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, account, session)
		rpaDesignerEmailRecordFilterAfter(session, receiveConfig, account)
		code, message, err := rpaDesignerGraphWaitForCode(ctx, account, receiveConfig)
		if err != nil {
			return nil, err
		}
		session["code"] = code
		session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
		session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
		return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
	}
	if checkMethod == "imap" {
		account, ok := rpaDesignerEmailAccountForSession(runCtx, session)
		if !ok {
			return nil, fmt.Errorf("IMAP 查信需要在账号池中找到当前邮箱账号: %s", stringFromAny(session["address"]))
		}
		receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, account, session)
		rpaDesignerEmailRecordFilterAfter(session, receiveConfig, account)
		code, message, err := rpaDesignerIMAPWaitForCode(ctx, account, receiveConfig)
		if err != nil {
			return nil, err
		}
		session["code"] = code
		session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
		session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
		return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
	}
	// 生成节点将 Lemon Mail 配置放入私有 EmailServiceSessions；从当前节点重跑时，
	// email handler 从冻结定义中的来源生成节点恢复，仍不使用 Designer 全局配置。
	if provider == "lemon-mail" || provider == "cloud-mail" {
		lemonService := map[string]any{}
		if runCtx != nil && runCtx.EmailServiceSessions != nil {
			if inherited := runCtx.EmailServiceSessions[sessionKey]; len(inherited) > 0 {
				lemonService = cloneInterfaceMap(inherited)
			}
		}
		if len(lemonService) == 0 {
			return nil, fmt.Errorf("Lemon Mail 收码未找到前一个生成邮箱节点的服务配置，请先运行 Lemon Mail 生成邮箱节点")
		}
		receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, lemonService, session)
		rpaDesignerEmailRecordFilterAfter(session, receiveConfig, lemonService)
		code, message, err := a.rpaDesignerLemonMailWaitForCode(ctx, lemonService, receiveConfig, session)
		if err != nil {
			return nil, err
		}
		session["code"] = code
		session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
		session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
		return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
	}

	service := rpaDesignerMergedEmailAPIConfig(runCtx, config)
	if strings.TrimSpace(firstNonEmptyString(service["receiveUrl"], service["receiveApiUrl"], service["apiUrl"], service["url"])) == "" {
		if account, ok := rpaDesignerEmailAccountForSession(runCtx, session); ok {
			for key, value := range account {
				if _, exists := service[key]; !exists {
					service[key] = value
				}
			}
		}
	}
	if rpaDesignerCloudflareTempEmailConfigMeaningful(service) {
		receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, service, session)
		rpaDesignerEmailRecordFilterAfter(session, receiveConfig, service)
		code, message, err := rpaDesignerCloudflareTempEmailWaitForCode(ctx, service, receiveConfig, session)
		if err != nil {
			return nil, err
		}
		session["code"] = code
		session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
		session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
		return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
	}
	if strings.TrimSpace(firstNonEmptyString(service["receiveUrl"], service["receiveApiUrl"], service["apiUrl"], service["url"])) == "" {
		return nil, fmt.Errorf("邮箱收码需要配置 receiveUrl API；当前会话邮箱: %s", stringFromAny(session["address"]))
	}
	receiveConfig := rpaDesignerEmailConfigWithSessionBaseline(config, service, session)
	rpaDesignerEmailRecordFilterAfter(session, receiveConfig, service)
	timeoutMS := rpaDesignerConfigInt(receiveConfig, "timeoutMs", rpaDesignerConfigInt(service, "timeoutMs", 120000))
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(receiveConfig, "pollIntervalMs", rpaDesignerConfigInt(service, "pollIntervalMs", 5000))
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		response, err := rpaDesignerEmailAPICall(ctx, rpaDesignerRenderEmailServiceConfig(service, runCtx, session), "receive")
		if err == nil {
			if code, message := rpaDesignerExtractEmailCode(response, receiveConfig, service); code != "" {
				session["code"] = code
				session["receivedAt"] = time.Now().Format(time.RFC3339Nano)
				session["lastMessage"] = rpaDesignerEmailMessageSummary(message)
				return rpaDesignerEmailCodeSessionOutput(config, runCtx, sessionKey, session, code), nil
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return nil, fmt.Errorf("等待邮箱验证码超时: %w", lastErr)
			}
			return nil, fmt.Errorf("等待邮箱验证码超时，未从邮箱 %s 中提取到验证码", stringFromAny(session["address"]))
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return nil, err
		}
	}
}

func rpaDesignerResolveFormInputValue(config map[string]any, runCtx *rpaDesignerRunContext) map[string]any {
	out := cloneAnyMap(config)
	source := strings.ToLower(strings.TrimSpace(firstNonEmptyString(out["valueSource"], out["inputSource"])))
	if source == "" || source == "text" || source == "manual" {
		if strings.TrimSpace(stringFromAny(out["value"])) == "" && rpaDesignerFormLooksLikeEmailCode(out) {
			source = "email-code"
			out["valueSource"] = source
		}
	}
	if source == "" || source == "text" || source == "manual" {
		return out
	}
	switch source {
	case "sms-number", "sms-code":
		out["valueSource"] = source
		return rpaDesignerSMSResolveForm(out, runCtx)
	case "variable":
		name := strings.TrimSpace(firstNonEmptyString(out["valueVariableName"], out["sourceVariableName"], out["variableName"]))
		if name != "" {
			if value, ok := rpaDesignerLookupRunValue(name, runCtx); ok {
				switch value.(type) {
				case []string, []any:
					out["value"] = value
				default:
					out["value"] = rpaDesignerConditionComparableString(value)
				}
			}
		}
	case "email-address", "email":
		sessionKey := strings.TrimSpace(stringFromAny(out["emailSessionKey"]))
		session, ok := rpaDesignerEmailSession(runCtx, sessionKey)
		if !ok {
			out["__resolveError"] = rpaDesignerFormEmailSessionMissingMessage(sessionKey)
			return out
		}
		address := firstNonEmptyString(session["address"], session["email"])
		if address == "" {
			out["__resolveError"] = "邮箱会话中没有可填入的邮箱地址，请检查前面的“生成邮箱”节点是否执行成功"
			return out
		}
		out["value"] = address
	case "email-code", "verification-code", "code":
		sessionKey := strings.TrimSpace(stringFromAny(out["emailSessionKey"]))
		session, ok := rpaDesignerEmailSession(runCtx, sessionKey)
		if !ok {
			out["__resolveError"] = rpaDesignerFormEmailSessionMissingMessage(sessionKey)
			return out
		}
		code := firstNonEmptyString(session["code"])
		if code == "" && runCtx != nil {
			code = firstNonEmptyString(runCtx.Variables["emailCode"])
		}
		if code == "" {
			out["__resolveError"] = "邮箱会话还没有验证码，请先执行并通过“接收验证码”邮箱节点"
			return out
		}
		out["value"] = code
	}
	return out
}

// 表单拾取有时只拿到验证码容器或把字段来源留成 text。对明显的验证码字段自动继承当前邮箱会话，避免空值直接写回页面。
func rpaDesignerFormLooksLikeEmailCode(config map[string]any) bool {
	if config == nil {
		return false
	}
	labelParts := make([]string, 0, 5)
	for _, key := range []string{"label", "name", "placeholder", "autocomplete", "ariaLabel", "aria-label"} {
		if value := strings.TrimSpace(stringFromAny(config[key])); value != "" {
			labelParts = append(labelParts, value)
		}
	}
	selectorParts := make([]string, 0, 3)
	for _, key := range []string{"selector", "id"} {
		if value := strings.TrimSpace(stringFromAny(config[key])); value != "" {
			selectorParts = append(selectorParts, value)
		}
	}
	labelText := strings.ToLower(strings.Join(labelParts, " "))
	selectorText := strings.ToLower(strings.Join(selectorParts, " "))
	// OpenAI 等页面常见的验证码控件会使用 label=Code 或 id/selector 以 -code 结尾，
	// 这类字段在拾取时容易被记录成普通 text，但实际值必须来自前面的接收验证码节点。
	if strings.Contains(labelText, "code") ||
		strings.HasSuffix(selectorText, "-code") ||
		strings.Contains(selectorText, "-code[") ||
		strings.Contains(selectorText, "_code") {
		return true
	}
	parts := make([]string, 0, 10)
	for _, key := range []string{"label", "name", "placeholder", "selector", "id", "autocomplete", "ariaLabel", "aria-label"} {
		if value := strings.TrimSpace(stringFromAny(config[key])); value != "" {
			parts = append(parts, value)
		}
	}
	preview := rpaDesignerMapFromAny(config["formPreview"])
	attributes := rpaDesignerMapFromAny(preview["attributes"])
	for _, key := range []string{"name", "id", "placeholder", "autocomplete", "aria-label", "data-testid"} {
		if value := strings.TrimSpace(stringFromAny(attributes[key])); value != "" {
			parts = append(parts, value)
		}
	}
	text := strings.ToLower(strings.Join(parts, " "))
	for _, marker := range []string{"验证码", "安全代码", "一次性密码", "verification", "verify-code", "verification-code", "otp", "passcode", "one-time-code"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func rpaDesignerFormEmailSessionMissingMessage(sessionKey string) string {
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return "未找到邮箱会话，请先在同一流程前面执行“生成邮箱”节点，或在表单里指定正确的邮箱会话 Key"
	}
	return fmt.Sprintf("未找到邮箱会话: %s，请确认表单的邮箱会话 Key 与前面的“生成邮箱”节点一致", sessionKey)
}

func rpaDesignerConfiguredEmailSessionKey(config map[string]any) string {
	return strings.TrimSpace(firstNonEmptyString(config["sessionKey"], config["emailSessionKey"], config["emailKey"]))
}

func rpaDesignerEmailAddressFromCreateResponse(response any, emailPath string) string {
	if emailPath = strings.TrimSpace(emailPath); emailPath != "" {
		if address := rpaDesignerNormalizeEmailAddress(stringFromAny(rpaDesignerJSONPathLookupAny(response, emailPath))); address != "" {
			return address
		}
	}
	for _, path := range []string{
		"email",
		"address",
		"mail",
		"mailbox",
		"data.email",
		"data.address",
		"data.mail",
		"data.mailbox",
		"result.email",
		"result.address",
		"item.email",
		"item.address",
	} {
		if address := rpaDesignerNormalizeEmailAddress(stringFromAny(rpaDesignerJSONPathLookupAny(response, path))); address != "" {
			return address
		}
	}
	return ""
}

func rpaDesignerEmailSessionIDFromCreateResponse(response any, sessionIDPath string) string {
	if sessionIDPath = strings.TrimSpace(sessionIDPath); sessionIDPath != "" {
		if sessionID := strings.TrimSpace(stringFromAny(rpaDesignerJSONPathLookupAny(response, sessionIDPath))); sessionID != "" {
			return sessionID
		}
	}
	for _, path := range []string{
		"sessionId",
		"sessionID",
		"id",
		"addressId",
		"address_id",
		"mailId",
		"mail_id",
		"data.sessionId",
		"data.sessionID",
		"data.id",
		"data.addressId",
		"data.address_id",
		"data.mailId",
		"data.mail_id",
		"result.sessionId",
		"result.id",
		"result.addressId",
		"item.sessionId",
		"item.id",
		"item.addressId",
	} {
		if sessionID := strings.TrimSpace(stringFromAny(rpaDesignerJSONPathLookupAny(response, path))); sessionID != "" {
			return sessionID
		}
	}
	return ""
}

func rpaDesignerEmailSessionOutput(config map[string]any, runCtx *rpaDesignerRunContext, sessionKey string, session map[string]interface{}, code string, generated bool) map[string]interface{} {
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		sessionKey = strings.TrimSpace(firstNonEmptyString(session["sessionKey"], "default"))
	}
	session["sessionKey"] = sessionKey
	address := firstNonEmptyString(session["address"], session["email"])
	sessions := rpaDesignerEmailSessions(runCtx)
	sessions[sessionKey] = session
	out := map[string]interface{}{
		"ok":                             true,
		"sessionKey":                     sessionKey,
		"provider":                       session["provider"],
		"address":                        address,
		"email":                          address,
		"code":                           code,
		"generated":                      generated,
		"variable:__emailSessions":       sessions,
		"variable:__lastEmailSession":    session,
		"variable:__lastEmailSessionKey": sessionKey,
	}
	for _, key := range []string{
		"requestedProvider",
		"effectiveProvider",
		"requestedCheckMethod",
		"effectiveCheckMethod",
		"accountEmail",
		"mailboxEmail",
		"accountId",
		"sessionId",
		"aliasTag",
		"generatedAlias",
		"aliasPoolKey",
		"aliasPoolSize",
		"aliasPoolTotal",
		"aliasPoolAvailable",
		"aliasPoolCompleted",
		"aliasBatchId",
		"aliasBatchCreated",
		"accountUsageStatus",
		"accountUsageKey",
		"resolvedEmailVariableName",
		"resolvedEmailAddress",
		"filterAfterTimestamp",
		"receivedAt",
		"generatedAt",
		"lifecycleStatus",
		"codeReceived",
		"codeReceivedAt",
		"codeInputCompleted",
		"codeInputCompletedAt",
		"completedAt",
	} {
		if value, ok := session[key]; ok && rpaDesignerEmailSessionOutputValuePresent(value) {
			out[key] = value
		}
	}
	if _, ok := out["effectiveProvider"]; !ok {
		if provider := strings.TrimSpace(firstNonEmptyString(session["provider"])); provider != "" {
			out["effectiveProvider"] = provider
		}
	}
	if lastMessage := anyMapFromAny(session["lastMessage"]); len(lastMessage) > 0 {
		out["lastMessage"] = lastMessage
	}
	if address != "" {
		name := strings.TrimSpace(firstNonEmptyString(config["emailVariableName"], "emailAddress"))
		out["variable:"+name] = address
		out["variable:emailAddress"] = address
	}
	if code != "" {
		name := strings.TrimSpace(firstNonEmptyString(config["codeVariableName"], "emailCode"))
		out["variable:"+name] = code
		out["variable:emailCode"] = code
	}
	if usage := rpaDesignerEmailAccountUsage(runCtx); len(usage) > 0 {
		out["variable:__emailAccountPoolUsage"] = usage
	}
	if history := rpaDesignerEmailAddressHistory(runCtx); len(history) > 0 {
		out["variable:__emailAddressLifecycle"] = history
	}
	return out
}

func rpaDesignerEmailCodeSessionOutput(config map[string]any, runCtx *rpaDesignerRunContext, sessionKey string, session map[string]interface{}, code string) map[string]interface{} {
	// 邮箱使用周期契约：生成邮箱只是 active，收到验证码只是 code_received；
	// 只有后续 Forms 节点成功把 email-code 写入页面，才允许标记 completed/used。
	// 新增邮箱服务必须复用这个会话状态，不要在“接收验证码”阶段提前结算账号。
	now := time.Now().Format(time.RFC3339Nano)
	session["codeReceived"] = true
	session["codeReceivedAt"] = now
	session["lifecycleStatus"] = "code_received"
	if rpaDesignerConfigBool(session, "generatedAlias", false) {
		rpaDesignerMarkOutlookAliasCodeReceived(runCtx, session)
	}
	rpaDesignerUpdateEmailAddressLifecycle(runCtx, session, "code_received")
	return rpaDesignerEmailSessionOutput(config, runCtx, sessionKey, session, code, false)
}

func rpaDesignerCompleteEmailCodeInput(runCtx *rpaDesignerRunContext, config map[string]any) map[string]interface{} {
	if runCtx == nil || config == nil || rpaDesignerConfigBool(config, "getValue", false) {
		return nil
	}
	source := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["valueSource"], config["inputSource"])))
	sessionKey := strings.TrimSpace(stringFromAny(config["emailSessionKey"]))
	session, effectiveSessionKey, ok := rpaDesignerEmailSessionWithKey(runCtx, sessionKey)
	if !ok || len(session) == 0 || strings.TrimSpace(firstNonEmptyString(session["code"])) == "" {
		return nil
	}
	code := firstNonEmptyString(session["code"])
	if source != "email-code" && source != "verification-code" && source != "code" {
		// 非专用来源也可能已经把 {{variables.emailCode}} 渲染成真实值；
		// 只在表单值与当前会话验证码一致时结算，避免普通邮箱地址表单误触发。
		if !rpaDesignerFormValuesMatch(stringFromAny(config["value"]), code) {
			return nil
		}
	}

	now := time.Now().Format(time.RFC3339Nano)
	session["lifecycleStatus"] = "completed"
	session["codeInputCompleted"] = true
	session["codeInputCompletedAt"] = now
	session["completedAt"] = now
	session["used"] = true
	if rpaDesignerConfigBool(session, "generatedAlias", false) {
		// 别名完成只消耗别名池中的这一项，原始账号仍可继续生成别名。
		rpaDesignerMarkOutlookAliasCompleted(runCtx, session)
	} else {
		rpaDesignerMarkEmailAccountCompleted(runCtx, session)
	}
	rpaDesignerUpdateEmailAddressLifecycle(runCtx, session, "completed")

	// Forms returns its own output after this helper runs, so persist the session
	// immediately as well; later nodes in the same loop must see the completed state.
	rpaDesignerPersistEmailSession(runCtx, effectiveSessionKey, session)
	output := rpaDesignerEmailSessionOutput(config, runCtx, effectiveSessionKey, session, code, false)
	output["emailCycleCompleted"] = true
	output["emailCycleStatus"] = "completed"
	return output
}

func rpaDesignerPersistEmailSession(runCtx *rpaDesignerRunContext, sessionKey string, session map[string]interface{}) {
	if runCtx == nil || len(session) == 0 {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	sessionKey = strings.TrimSpace(firstNonEmptyString(sessionKey, session["sessionKey"], "default"))
	session["sessionKey"] = sessionKey
	sessions := rpaDesignerEmailSessions(runCtx)
	sessions[sessionKey] = session
	runCtx.Variables["__emailSessions"] = sessions
	runCtx.Variables["__lastEmailSession"] = session
	runCtx.Variables["__lastEmailSessionKey"] = sessionKey
	if address := firstNonEmptyString(session["address"], session["email"]); address != "" {
		runCtx.Variables["emailAddress"] = address
	}
	if code := firstNonEmptyString(session["code"]); code != "" {
		runCtx.Variables["emailCode"] = code
	}
}

func rpaDesignerEmailAddressHistory(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	history := anyMapFromAny(runCtx.Variables["__emailAddressLifecycle"])
	if history == nil {
		history = map[string]interface{}{}
	}
	return history
}

func rpaDesignerEmailAddressGenerated(runCtx *rpaDesignerRunContext, address string) bool {
	address = rpaDesignerNormalizeEmailAddress(address)
	if address == "" {
		return false
	}
	_, ok := rpaDesignerEmailAddressHistory(runCtx)[address]
	return ok
}

func rpaDesignerUpdateEmailAddressLifecycle(runCtx *rpaDesignerRunContext, session map[string]interface{}, status string) {
	if runCtx == nil || len(session) == 0 {
		return
	}
	address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(session["address"], session["email"]))
	if address == "" {
		return
	}
	history := rpaDesignerEmailAddressHistory(runCtx)
	state := anyMapFromAny(history[address])
	if state == nil {
		state = map[string]interface{}{}
	}
	state["address"] = address
	state["provider"] = firstNonEmptyString(session["provider"])
	state["sessionKey"] = firstNonEmptyString(session["sessionKey"])
	state["status"] = status
	state["updatedAt"] = time.Now().Format(time.RFC3339Nano)
	if generatedAt := firstNonEmptyString(session["generatedAt"], session["createdAt"]); generatedAt != "" {
		state["generatedAt"] = generatedAt
	}
	if completedAt := firstNonEmptyString(session["completedAt"]); completedAt != "" {
		state["completedAt"] = completedAt
	}
	history[address] = state
	runCtx.Variables["__emailAddressLifecycle"] = history
}

func rpaDesignerEmailSessionOutputValuePresent(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(typed) != ""
	case map[string]interface{}:
		return len(typed) > 0
	case []interface{}:
		return len(typed) > 0
	default:
		return true
	}
}

func rpaDesignerEmailSessions(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	existing := anyMapFromAny(runCtx.Variables["__emailSessions"])
	out := map[string]interface{}{}
	for key, value := range existing {
		out[key] = value
	}
	return out
}

func rpaDesignerEmailSession(runCtx *rpaDesignerRunContext, sessionKey string) (map[string]interface{}, bool) {
	session, _, ok := rpaDesignerEmailSessionWithKey(runCtx, sessionKey)
	return session, ok
}

func rpaDesignerEmailSessionForReceive(runCtx *rpaDesignerRunContext, config map[string]any, sessionKey string) (map[string]interface{}, string, bool) {
	requestedKey := strings.TrimSpace(sessionKey)
	_, address := rpaDesignerEmailReceiveAddressVariable(config, runCtx)
	if address != "" {
		// 当前邮箱输出变量优先级高于 session key。循环或导入工作流可能保留
		// 旧 key，但收码不能因此退回上一轮邮箱或其他 Outlook 别名。
		if session, key, ok := rpaDesignerLatestEmailSessionForAddress(runCtx, address); ok {
			return session, key, true
		}
		return nil, "", false
	}
	return rpaDesignerEmailSessionWithKey(runCtx, requestedKey)
}

func rpaDesignerEmailReceiveAddressVariable(config map[string]any, runCtx *rpaDesignerRunContext) (string, string) {
	variableName := strings.TrimSpace(firstNonEmptyString(
		config["sourceEmailVariableName"],
		config["receiveEmailVariableName"],
		config["emailVariableName"],
		"emailAddress",
	))
	if runCtx == nil || variableName == "" {
		return variableName, ""
	}
	if value, ok := rpaDesignerLookupRunValue(variableName, runCtx); ok {
		if address := rpaDesignerNormalizeEmailAddress(stringFromAny(value)); address != "" {
			return variableName, address
		}
	}
	return variableName, ""
}

func rpaDesignerLatestEmailSessionForAddress(runCtx *rpaDesignerRunContext, address string) (map[string]interface{}, string, bool) {
	if runCtx == nil || rpaDesignerNormalizeEmailAddress(address) == "" {
		return nil, "", false
	}
	type matchedSession struct {
		key       string
		session   map[string]interface{}
		createdAt time.Time
		hasTime   bool
	}
	matches := make([]matchedSession, 0)
	for key, rawSession := range anyMapFromAny(runCtx.Variables["__emailSessions"]) {
		session := anyMapFromAny(rawSession)
		if len(session) == 0 || !rpaDesignerEmailSessionMatchesAddress(session, address) {
			continue
		}
		resolvedKey := strings.TrimSpace(firstNonEmptyString(session["sessionKey"], key))
		createdAt, hasTime := rpaDesignerEmailSessionBaselineTime(session)
		matches = append(matches, matchedSession{key: resolvedKey, session: session, createdAt: createdAt, hasTime: hasTime})
	}
	if last := anyMapFromAny(runCtx.Variables["__lastEmailSession"]); len(last) > 0 && rpaDesignerEmailSessionMatchesAddress(last, address) {
		key := strings.TrimSpace(firstNonEmptyString(last["sessionKey"], runCtx.Variables["__lastEmailSessionKey"], "default"))
		createdAt, hasTime := rpaDesignerEmailSessionBaselineTime(last)
		matches = append(matches, matchedSession{key: key, session: last, createdAt: createdAt, hasTime: hasTime})
	}
	if len(matches) == 0 {
		return nil, "", false
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].hasTime && matches[j].hasTime {
			return matches[i].createdAt.After(matches[j].createdAt)
		}
		return matches[i].hasTime && !matches[j].hasTime
	})
	return matches[0].session, matches[0].key, true
}

func rpaDesignerEmailSessionWithKey(runCtx *rpaDesignerRunContext, sessionKey string) (map[string]interface{}, string, bool) {
	if runCtx == nil {
		return nil, "", false
	}
	requestedKey := strings.TrimSpace(sessionKey)
	sessions := anyMapFromAny(runCtx.Variables["__emailSessions"])
	if requestedKey == "" {
		// 邮箱节点之间可能穿插表单、点击或其他节点，此时用 emailAddress
		// 反查会话比单纯依赖“最近输出”更稳定，也能避免收码读到其他邮箱。
		if address := rpaDesignerEmailAddressVariable(runCtx); address != "" {
			lastKey := strings.TrimSpace(stringFromAny(runCtx.Variables["__lastEmailSessionKey"]))
			if lastKey != "" {
				if session := anyMapFromAny(sessions[lastKey]); len(session) > 0 && rpaDesignerEmailSessionMatchesAddress(session, address) {
					return session, lastKey, true
				}
			}
			for key, rawSession := range sessions {
				candidate := anyMapFromAny(rawSession)
				if len(candidate) > 0 && rpaDesignerEmailSessionMatchesAddress(candidate, address) {
					resolvedKey := strings.TrimSpace(firstNonEmptyString(candidate["sessionKey"], key))
					if resolvedKey == "" {
						resolvedKey = key
					}
					return candidate, resolvedKey, true
				}
			}
			if session := anyMapFromAny(runCtx.Variables["__lastEmailSession"]); len(session) > 0 && rpaDesignerEmailSessionMatchesAddress(session, address) {
				resolvedKey := strings.TrimSpace(firstNonEmptyString(session["sessionKey"], "default"))
				return session, resolvedKey, true
			}
		}
		sessionKey = strings.TrimSpace(stringFromAny(runCtx.Variables["__lastEmailSessionKey"]))
	} else {
		sessionKey = requestedKey
	}
	if sessionKey == "" {
		sessionKey = "default"
	}
	if session := anyMapFromAny(sessions[sessionKey]); len(session) > 0 {
		return session, sessionKey, true
	}
	if requestedKey == "" {
		if session := anyMapFromAny(runCtx.Variables["__lastEmailSession"]); len(session) > 0 {
			fallbackKey := strings.TrimSpace(firstNonEmptyString(session["sessionKey"], sessionKey, "default"))
			return session, fallbackKey, true
		}
	}
	if session, fallbackKey, ok := rpaDesignerEmailSessionFromOutput(runCtx.LastOutput, requestedKey, sessionKey); ok {
		return session, fallbackKey, true
	}
	return nil, sessionKey, false
}

func rpaDesignerEmailAddressVariable(runCtx *rpaDesignerRunContext) string {
	if runCtx == nil {
		return ""
	}
	for _, key := range []string{"emailAddress", "generatedEmailAddress"} {
		if address := rpaDesignerNormalizeEmailAddress(stringFromAny(runCtx.Variables[key])); address != "" {
			return address
		}
	}
	return ""
}

func rpaDesignerEmailSessionMatchesAddress(session map[string]interface{}, address string) bool {
	target := rpaDesignerNormalizeEmailAddress(address)
	if target == "" || len(session) == 0 {
		return false
	}
	for _, key := range []string{"address", "email", "generatedAddress", "targetEmail", "recipientEmail"} {
		if candidate := rpaDesignerNormalizeEmailAddress(stringFromAny(session[key])); candidate != "" && candidate == target {
			return true
		}
	}
	return false
}

func rpaDesignerEmailSessionFromOutput(output map[string]interface{}, requestedKey string, fallbackKey string) (map[string]interface{}, string, bool) {
	if len(output) == 0 {
		return nil, fallbackKey, false
	}
	outputSessions := anyMapFromAny(firstNonEmptyAny(output["variable:__emailSessions"], output["__emailSessions"], output["emailSessions"]))
	if len(outputSessions) > 0 {
		key := strings.TrimSpace(requestedKey)
		if key == "" {
			key = strings.TrimSpace(firstNonEmptyString(output["variable:__lastEmailSessionKey"], output["__lastEmailSessionKey"], output["lastEmailSessionKey"], fallbackKey))
		}
		if key != "" {
			if session := anyMapFromAny(outputSessions[key]); len(session) > 0 {
				return session, key, true
			}
		}
	}
	session := anyMapFromAny(firstNonEmptyAny(output["variable:__lastEmailSession"], output["__lastEmailSession"], output["lastEmailSession"], output["emailSession"]))
	if len(session) == 0 && (strings.TrimSpace(firstNonEmptyString(output["address"], output["email"], output["code"])) != "" || strings.TrimSpace(firstNonEmptyString(output["sessionKey"])) != "") {
		session = cloneInterfaceMap(output)
	}
	if len(session) == 0 {
		return nil, fallbackKey, false
	}
	key := strings.TrimSpace(firstNonEmptyString(session["sessionKey"], output["sessionKey"], output["variable:__lastEmailSessionKey"], fallbackKey))
	if requestedKey != "" && !strings.EqualFold(key, requestedKey) {
		return nil, fallbackKey, false
	}
	if key == "" {
		key = "default"
	}
	return session, key, true
}

func rpaDesignerEmailConfigWithSessionBaseline(config map[string]any, service map[string]any, session map[string]interface{}) map[string]any {
	out := cloneAnyMap(config)
	if targetEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(session["address"], session["email"])); targetEmail != "" {
		// 当前会话地址必须覆盖导入配置或旧运行残留，收码始终跟随本轮邮箱输出。
		out["targetEmail"] = targetEmail
	}
	if rpaDesignerConfigBool(session, "generatedAlias", false) {
		// Outlook Plus Addressing 只改变收件地址：认证和拉信始终使用原始账号。
		// 验证码归属必须精确匹配本轮 +alias。原始邮箱只用于认证和承载邮件，
		// 绝不能作为验证码回退目标，否则同一账号的旧邮件或其他别名会串码。
		aliasEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(session["address"], session["email"]))
		accountEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(session["mailboxEmail"], session["accountEmail"], service["email"], service["address"]))
		delete(out, "targetEmailAliases")
		delete(out, "targetEmails")
		out["exactTargetEmailOnly"] = true
		out["strictRecipientMatch"] = true
		out["requireEmailMessageTime"] = true
		out["mailboxEmail"] = accountEmail
		out["aliasRecipientEmail"] = aliasEmail
		out["preferAliasRecipient"] = true
		if _, exists := out["imapFetchLimit"]; !exists {
			out["imapFetchLimit"] = 50
		}
		if _, exists := out["graphFetchLimit"]; !exists {
			out["graphFetchLimit"] = 50
		}
		if _, exists := out["outlookFetchLimit"]; !exists {
			out["outlookFetchLimit"] = 50
		}
	}
	if rpaDesignerEmailTimeBaselineDisabled(out, service) || rpaDesignerEmailHasFilterAfter(out) || rpaDesignerEmailHasFilterAfter(service) {
		return out
	}
	baseline, ok := rpaDesignerEmailSessionBaselineTime(session)
	if !ok {
		return out
	}
	bufferMS := rpaDesignerConfigInt(out, "emailTimeBufferMs", rpaDesignerConfigInt(service, "emailTimeBufferMs", rpaDesignerConfigInt(out, "filterAfterBufferMs", rpaDesignerConfigInt(service, "filterAfterBufferMs", 15000))))
	if bufferMS < 0 {
		bufferMS = 0
	}
	out["filterAfterTimestamp"] = baseline.Add(-time.Duration(bufferMS) * time.Millisecond).Format(time.RFC3339Nano)
	out["filterAfterSource"] = "email-session"
	return out
}

func rpaDesignerOutlookAddressMode(config map[string]any, account map[string]any) string {
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["outlookAddressMode"], config["addressMode"], config["aliasMode"], account["outlookAddressMode"], account["addressMode"], account["aliasMode"])))
	switch mode {
	case "plus-alias", "plus", "alias", "random-alias", "tag":
		return "plus-alias"
	case "account-email", "account", "base", "original", "raw":
		return "account-email"
	}
	if rpaDesignerConfigBool(config, "usePlusAlias", rpaDesignerConfigBool(config, "generateAlias", rpaDesignerConfigBool(account, "aliasEnabled", rpaDesignerConfigBool(account, "outlookAliasEnabled", false)))) {
		return "plus-alias"
	}
	return "account-email"
}

func rpaDesignerOutlookAliasTag(config map[string]any, account map[string]any) string {
	prefix := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["aliasPrefix"], account["aliasPrefix"], config["localPartPrefix"], "trace")))
	prefix = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(prefix, "")
	prefix = strings.Trim(prefix, ".-_")
	if prefix == "" {
		prefix = "trace"
	}
	length := rpaDesignerConfigInt(config, "aliasRandomLength", rpaDesignerConfigInt(account, "aliasRandomLength", 8))
	if length <= 0 {
		length = 8
	}
	if length > 24 {
		length = 24
	}
	return strings.Trim(prefix+"-"+rpaDesignerRandomAlphaNumeric(length), ".-_")
}

func rpaDesignerBuildOutlookPlusAliasEmail(baseEmail string, tag string) (string, error) {
	normalized := rpaDesignerNormalizeEmailAddress(baseEmail)
	if normalized == "" {
		return "", fmt.Errorf("Hotmail / Outlook 别名需要有效邮箱地址: %s", baseEmail)
	}
	atIndex := strings.LastIndex(normalized, "@")
	if atIndex <= 0 || atIndex >= len(normalized)-1 {
		return "", fmt.Errorf("Hotmail / Outlook 别名需要有效邮箱地址: %s", baseEmail)
	}
	cleanTag := strings.ToLower(strings.TrimSpace(tag))
	cleanTag = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(cleanTag, "")
	cleanTag = strings.Trim(cleanTag, ".-_")
	if cleanTag == "" {
		cleanTag = rpaDesignerRandomAlphaNumeric(8)
	}
	return normalized[:atIndex] + "+" + cleanTag + normalized[atIndex:], nil
}

// Plus Addressing 是 Outlook/Exchange 的收件能力，不是需要调用 Microsoft
// API 创建的永久账号别名。这里维护的是 Designer 的“可用别名租约池”：
// 每个原始账号按批次生成 receive-only 地址，验证码仍由原始邮箱凭据查收。
func rpaDesignerOutlookAliasPoolSize(config map[string]any, account map[string]any) int {
	size := rpaDesignerConfigInt(config, "aliasPoolSize", rpaDesignerConfigInt(config, "aliasBatchSize", rpaDesignerConfigInt(account, "aliasPoolSize", rpaDesignerConfigInt(account, "aliasBatchSize", 8))))
	if size < 1 {
		size = 1
	}
	if size > 100 {
		size = 100
	}
	return size
}

func rpaDesignerEmailAliasPools(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	existing := anyMapFromAny(runCtx.Variables["__emailAliasPools"])
	out := map[string]interface{}{}
	for key, value := range existing {
		out[key] = value
	}
	return out
}

func rpaDesignerSetEmailAliasPools(runCtx *rpaDesignerRunContext, pools map[string]interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if pools == nil {
		pools = map[string]interface{}{}
	}
	runCtx.Variables["__emailAliasPools"] = pools
}

func rpaDesignerEmailAliasEntries(value any) []map[string]interface{} {
	raw := anySliceFromAny(value)
	out := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		if mapped := anyMapFromAny(item); len(mapped) > 0 {
			out = append(out, mapped)
		}
	}
	return out
}

func rpaDesignerOutlookAliasPoolStats(entries []map[string]interface{}) map[string]interface{} {
	stats := map[string]interface{}{
		"aliasPoolTotal":     len(entries),
		"aliasPoolAvailable": 0,
		"aliasPoolCompleted": 0,
	}
	for _, entry := range entries {
		status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(entry["status"], entry["lifecycleStatus"])))
		switch status {
		case "", "available":
			stats["aliasPoolAvailable"] = intFromAnyWithDefault(stats["aliasPoolAvailable"], 0) + 1
		case "completed", "used":
			stats["aliasPoolCompleted"] = intFromAnyWithDefault(stats["aliasPoolCompleted"], 0) + 1
		}
	}
	return stats
}

func rpaDesignerAcquireOutlookAlias(runCtx *rpaDesignerRunContext, config map[string]any, account map[string]any, sessionKey string) (map[string]interface{}, map[string]interface{}, error) {
	if runCtx == nil {
		return nil, nil, fmt.Errorf("生成 Outlook 别名需要有效的运行上下文")
	}
	poolKey := rpaDesignerEmailAccountIdentity(account)
	if poolKey == "" {
		return nil, nil, fmt.Errorf("生成 Outlook 别名需要账号池记录的 id 或 email")
	}
	accountEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(account["email"], account["address"], account["username"]))
	if accountEmail == "" {
		return nil, nil, fmt.Errorf("Hotmail / Outlook 账号池记录缺少有效 email")
	}
	pools := rpaDesignerEmailAliasPools(runCtx)
	entries := rpaDesignerEmailAliasEntries(pools[poolKey])
	availableIndex := -1
	for index, entry := range entries {
		if rpaDesignerNormalizeEmailAddress(firstNonEmptyString(entry["address"], entry["email"])) == "" {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(entry["status"], entry["lifecycleStatus"])))
		if status == "" {
			entry["status"] = "available"
			status = "available"
		}
		if status == "available" {
			availableIndex = index
			break
		}
	}

	batchCreated := false
	batchID := ""
	if availableIndex < 0 {
		batchCreated = true
		batchID = fmt.Sprintf("alias-batch-%d", time.Now().UnixNano())
		batchSize := rpaDesignerOutlookAliasPoolSize(config, account)
		existing := map[string]bool{}
		for _, entry := range entries {
			if address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(entry["address"], entry["email"])); address != "" {
				existing[address] = true
			}
		}
		for index := 0; index < batchSize; index++ {
			var aliasAddress string
			var aliasTag string
			for attempt := 0; attempt < 20 && aliasAddress == ""; attempt++ {
				aliasTag = rpaDesignerOutlookAliasTag(config, account)
				candidate, err := rpaDesignerBuildOutlookPlusAliasEmail(accountEmail, aliasTag)
				if err == nil && !existing[candidate] {
					aliasAddress = candidate
				}
			}
			if aliasAddress == "" {
				return nil, nil, fmt.Errorf("无法为 %s 生成唯一 Outlook 别名", accountEmail)
			}
			createdAt := time.Now().Format(time.RFC3339Nano)
			entries = append(entries, map[string]interface{}{
				"address":      aliasAddress,
				"email":        aliasAddress,
				"aliasTag":     aliasTag,
				"poolKey":      poolKey,
				"accountEmail": accountEmail,
				"accountId":    firstNonEmptyString(account["id"], account["accountId"], accountEmail),
				"batchId":      batchID,
				"status":       "available",
				"generatedAt":  createdAt,
			})
			existing[aliasAddress] = true
		}
		availableIndex = len(entries) - batchSize
	}
	if availableIndex < 0 || availableIndex >= len(entries) {
		return nil, nil, fmt.Errorf("Hotmail / Outlook 别名池中没有可用别名")
	}
	entry := entries[availableIndex]
	reservedAt := time.Now().Format(time.RFC3339Nano)
	entry["status"] = "reserved"
	entry["lifecycleStatus"] = "active"
	entry["sessionKey"] = strings.TrimSpace(sessionKey)
	entry["runId"] = runCtx.RunID
	entry["reservedAt"] = reservedAt
	entry["lastUsedAt"] = reservedAt
	pools[poolKey] = entries
	rpaDesignerSetEmailAliasPools(runCtx, pools)

	stats := rpaDesignerOutlookAliasPoolStats(entries)
	stats["aliasPoolSize"] = rpaDesignerOutlookAliasPoolSize(config, account)
	stats["aliasBatchId"] = firstNonEmptyString(entry["batchId"], batchID)
	stats["aliasBatchCreated"] = batchCreated
	entry["poolKey"] = poolKey
	return entry, stats, nil
}

func rpaDesignerUpdateOutlookAliasEntry(runCtx *rpaDesignerRunContext, session map[string]interface{}, status string) {
	if runCtx == nil || len(session) == 0 || !rpaDesignerConfigBool(session, "generatedAlias", false) {
		return
	}
	poolKey := strings.TrimSpace(firstNonEmptyString(session["aliasPoolKey"], session["accountUsageKey"], session["accountId"], session["accountEmail"]))
	address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(session["address"], session["email"]))
	if poolKey == "" || address == "" {
		return
	}
	pools := rpaDesignerEmailAliasPools(runCtx)
	entries := rpaDesignerEmailAliasEntries(pools[poolKey])
	updated := false
	now := time.Now().Format(time.RFC3339Nano)
	for _, entry := range entries {
		entryAddress := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(entry["address"], entry["email"]))
		if entryAddress != address {
			continue
		}
		entry["status"] = status
		entry["lifecycleStatus"] = status
		entry["sessionKey"] = firstNonEmptyString(session["sessionKey"])
		entry["runId"] = runCtx.RunID
		entry["updatedAt"] = now
		if status == "code_received" {
			entry["codeReceivedAt"] = firstNonEmptyString(session["codeReceivedAt"], now)
			if code := firstNonEmptyString(session["code"]); code != "" {
				entry["lastCode"] = code
			}
		}
		if status == "completed" {
			entry["completedAt"] = firstNonEmptyString(session["completedAt"], now)
			entry["used"] = true
			if code := firstNonEmptyString(session["code"]); code != "" {
				entry["lastCode"] = code
			}
		}
		updated = true
		break
	}
	if !updated {
		return
	}
	pools[poolKey] = entries
	rpaDesignerSetEmailAliasPools(runCtx, pools)
	stats := rpaDesignerOutlookAliasPoolStats(entries)
	for key, value := range stats {
		session[key] = value
	}
	session["aliasPoolKey"] = poolKey
	session["accountUsageKey"] = poolKey
	session["accountUsageStatus"] = "alias-" + status
}

func rpaDesignerMarkOutlookAliasCodeReceived(runCtx *rpaDesignerRunContext, session map[string]interface{}) {
	rpaDesignerUpdateOutlookAliasEntry(runCtx, session, "code_received")
}

func rpaDesignerMarkOutlookAliasCompleted(runCtx *rpaDesignerRunContext, session map[string]interface{}) {
	rpaDesignerUpdateOutlookAliasEntry(runCtx, session, "completed")
}

func rpaDesignerEmailSessionBaselineTime(session map[string]interface{}) (time.Time, bool) {
	if len(session) == 0 {
		return time.Time{}, false
	}
	for _, key := range []string{"verificationRequestedAt", "codeRequestedAt", "serverGeneratedAt", "createdAt", "generatedAt", "updatedAt"} {
		if value, ok := session[key]; ok {
			if parsed, parsedOK := rpaDesignerEmailTimeFromAny(value); parsedOK {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func rpaDesignerEmailTimeBaselineDisabled(config map[string]any, service map[string]any) bool {
	return rpaDesignerConfigBool(config, "ignoreEmailTimeBaseline",
		rpaDesignerConfigBool(service, "ignoreEmailTimeBaseline",
			rpaDesignerConfigBool(config, "disableEmailTimeFilter",
				rpaDesignerConfigBool(service, "disableEmailTimeFilter",
					rpaDesignerConfigBool(config, "disableTimeFilter",
						rpaDesignerConfigBool(service, "disableTimeFilter", false))))))
}

func rpaDesignerEmailHasFilterAfter(values map[string]any) bool {
	if len(values) == 0 {
		return false
	}
	for _, key := range []string{"filterAfterTimestamp", "filterAfter", "afterTimestamp", "receivedAfter", "since"} {
		if strings.TrimSpace(stringFromAny(values[key])) != "" {
			return true
		}
	}
	return false
}

func rpaDesignerEmailHasTargetAddress(values map[string]any) bool {
	if len(values) == 0 {
		return false
	}
	for _, key := range []string{"targetEmail", "recipientEmail", "expectedRecipient", "originalRecipient"} {
		if rpaDesignerNormalizeEmailAddress(stringFromAny(values[key])) != "" {
			return true
		}
	}
	return false
}

func rpaDesignerEmailFilterAfterTime(config map[string]any, service map[string]any) (time.Time, bool) {
	if rpaDesignerEmailTimeBaselineDisabled(config, service) {
		return time.Time{}, false
	}
	for _, values := range []map[string]any{config, service} {
		for _, key := range []string{"filterAfterTimestamp", "filterAfter", "afterTimestamp", "receivedAfter", "since"} {
			if parsed, ok := rpaDesignerEmailTimeFromAny(values[key]); ok {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func rpaDesignerEmailRecordFilterAfter(session map[string]interface{}, config map[string]any, service map[string]any) {
	if session == nil {
		return
	}
	if cutoff, ok := rpaDesignerEmailFilterAfterTime(config, service); ok {
		session["filterAfterTimestamp"] = cutoff.Format(time.RFC3339Nano)
	}
}

func rpaDesignerEmailTimeFromAny(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case time.Time:
		if !typed.IsZero() {
			return typed, true
		}
	case float64:
		return rpaDesignerTimeFromUnixNumber(typed)
	case float32:
		return rpaDesignerTimeFromUnixNumber(float64(typed))
	case int:
		return rpaDesignerTimeFromUnixNumber(float64(typed))
	case int64:
		return rpaDesignerTimeFromUnixNumber(float64(typed))
	case int32:
		return rpaDesignerTimeFromUnixNumber(float64(typed))
	case json.Number:
		if numeric, err := typed.Float64(); err == nil {
			return rpaDesignerTimeFromUnixNumber(numeric)
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return time.Time{}, false
		}
		if regexp.MustCompile(`^\d+(?:\.\d+)?$`).MatchString(text) {
			if numeric, err := strconv.ParseFloat(text, 64); err == nil {
				return rpaDesignerTimeFromUnixNumber(numeric)
			}
		}
		return rpaDesignerParseEmailTime(text)
	}
	return time.Time{}, false
}

func rpaDesignerPickEmailAccount(runCtx *rpaDesignerRunContext, config map[string]any) (map[string]any, error) {
	accounts := rpaDesignerEmailAccountPool(runCtx, config)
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
	if len(enabled) == 0 {
		return nil, fmt.Errorf("Hotmail / Outlook 账号池为空，请在 Designer 设置中添加账号")
	}
	if selected := strings.TrimSpace(firstNonEmptyString(config["accountEmail"], config["accountId"], config["selectedAccount"], config["selectedAccountEmail"], config["mailboxEmail"])); selected != "" {
		for _, account := range enabled {
			if rpaDesignerEmailAccountMatchesSelector(account, selected) {
				return account, nil
			}
		}
		return nil, fmt.Errorf("Hotmail / Outlook 账号池中未找到已启用账号: %s", selected)
	}
	// 使用 Plus 别名时，账号本身不是一次性资源；真正被消耗的是该账号的
	// __emailAliasPools 条目。因此即使原始账号已经完成过一次，也仍可继续
	// 从它的别名池取号。原始邮箱模式仍保持“一账号一次”的旧约束。
	aliasMode := rpaDesignerOutlookAddressMode(config, nil) == "plus-alias"
	available := enabled
	if !aliasMode {
		available = rpaDesignerUnusedEmailAccounts(runCtx, enabled)
	}
	if len(available) == 0 {
		if aliasMode {
			return nil, fmt.Errorf("Hotmail / Outlook 账号池中没有可用账号，请检查是否有启用的邮箱")
		}
		return nil, fmt.Errorf("Hotmail / Outlook 账号池中没有可用的新账号：本次运行的账号都已占用或已使用，请添加账号或开始新的运行")
	}
	enabled = available
	strategy := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["poolStrategy"], "random")))
	if strategy == "sequential" {
		return rpaDesignerPickSequentialEmailAccount(runCtx, config, enabled), nil
	}
	return enabled[secureRandomIndex(len(enabled))], nil
}

func rpaDesignerUnusedEmailAccounts(runCtx *rpaDesignerRunContext, accounts []map[string]any) []map[string]any {
	if len(accounts) == 0 {
		return nil
	}
	usage := rpaDesignerEmailAccountUsage(runCtx)
	out := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		if rpaDesignerEmailAccountMarkedUsed(account) {
			continue
		}
		identity := rpaDesignerEmailAccountIdentity(account)
		state := anyMapFromAny(usage[identity])
		status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(state["status"], state["state"])))
		if status == "completed" || status == "used" {
			continue
		}
		if (status == "reserved" || status == "generated") && strings.TrimSpace(stringFromAny(state["runId"])) == strings.TrimSpace(runCtx.RunID) {
			continue
		}
		out = append(out, account)
	}
	return out
}

func rpaDesignerEmailAccountMarkedUsed(account map[string]any) bool {
	if len(account) == 0 {
		return false
	}
	if rpaDesignerConfigBool(account, "used", false) || rpaDesignerConfigBool(account, "isUsed", false) {
		return true
	}
	status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["status"], account["usageStatus"], account["useStatus"])))
	return status == "used" || status == "completed" || status == "已使用"
}

func rpaDesignerEmailAccountIdentity(account map[string]any) string {
	if len(account) == 0 {
		return ""
	}
	for _, key := range []string{"id", "accountId", "email", "address", "username", "mailboxEmail"} {
		value := strings.TrimSpace(stringFromAny(account[key]))
		if value == "" {
			continue
		}
		if strings.Contains(value, "@") {
			if normalized := rpaDesignerNormalizeEmailAddress(value); normalized != "" {
				return normalized
			}
		}
		return strings.ToLower(value)
	}
	return ""
}

func rpaDesignerEmailSessionAccountIdentity(session map[string]interface{}) string {
	for _, key := range []string{"accountId", "mailboxEmail", "accountEmail", "email", "address"} {
		value := strings.TrimSpace(stringFromAny(session[key]))
		if value == "" {
			continue
		}
		if strings.Contains(value, "@") {
			if normalized := rpaDesignerNormalizeEmailAddress(value); normalized != "" {
				return normalized
			}
		}
		return strings.ToLower(value)
	}
	return ""
}

func rpaDesignerEmailAccountUsage(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	usage := anyMapFromAny(runCtx.Variables["__emailAccountPoolUsage"])
	if usage == nil {
		usage = map[string]interface{}{}
	}
	return usage
}

func rpaDesignerSetEmailAccountUsage(runCtx *rpaDesignerRunContext, usage map[string]interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.Variables["__emailAccountPoolUsage"] = usage
}

func rpaDesignerMarkEmailAccountReserved(runCtx *rpaDesignerRunContext, session map[string]interface{}) {
	if runCtx == nil || len(session) == 0 || rpaDesignerConfigBool(session, "generatedAlias", false) || strings.ToLower(strings.TrimSpace(stringFromAny(session["provider"]))) != "outlook-pool" {
		return
	}
	identity := rpaDesignerEmailSessionAccountIdentity(session)
	if identity == "" {
		return
	}
	now := time.Now().Format(time.RFC3339Nano)
	usage := rpaDesignerEmailAccountUsage(runCtx)
	state := anyMapFromAny(usage[identity])
	if strings.TrimSpace(firstNonEmptyString(state["status"], state["state"])) == "" {
		state["status"] = "reserved"
	}
	state["accountId"] = firstNonEmptyString(session["accountId"], identity)
	state["accountEmail"] = firstNonEmptyString(session["accountEmail"], session["mailboxEmail"], session["email"], session["address"])
	state["sessionKey"] = firstNonEmptyString(session["sessionKey"])
	state["address"] = firstNonEmptyString(session["address"], session["email"])
	state["runId"] = runCtx.RunID
	state["reservedAt"] = now
	usage[identity] = state
	rpaDesignerSetEmailAccountUsage(runCtx, usage)
	session["accountUsageStatus"] = state["status"]
	session["accountUsageKey"] = identity
}

func rpaDesignerMarkEmailAccountCompleted(runCtx *rpaDesignerRunContext, session map[string]interface{}) {
	if runCtx == nil || len(session) == 0 || rpaDesignerConfigBool(session, "generatedAlias", false) || strings.ToLower(strings.TrimSpace(stringFromAny(session["provider"]))) != "outlook-pool" {
		return
	}
	identity := rpaDesignerEmailSessionAccountIdentity(session)
	if identity == "" {
		return
	}
	now := time.Now().Format(time.RFC3339Nano)
	usage := rpaDesignerEmailAccountUsage(runCtx)
	state := anyMapFromAny(usage[identity])
	state["status"] = "completed"
	state["used"] = true
	state["completedAt"] = now
	state["usedAt"] = now
	state["accountId"] = firstNonEmptyString(session["accountId"], identity)
	state["accountEmail"] = firstNonEmptyString(session["accountEmail"], session["mailboxEmail"], session["email"], session["address"])
	state["sessionKey"] = firstNonEmptyString(session["sessionKey"])
	state["address"] = firstNonEmptyString(session["address"], session["email"])
	state["runId"] = runCtx.RunID
	if code := firstNonEmptyString(session["code"]); code != "" {
		state["lastCode"] = code
	}
	usage[identity] = state
	rpaDesignerSetEmailAccountUsage(runCtx, usage)
	session["accountUsageStatus"] = "completed"
	session["accountUsageKey"] = identity
}

func rpaDesignerEmailAccountMatchesSelector(account map[string]any, selector string) bool {
	selector = strings.TrimSpace(selector)
	if selector == "" || len(account) == 0 {
		return false
	}
	normalizedSelectorEmail := rpaDesignerNormalizeEmailAddress(selector)
	for _, key := range []string{"id", "accountId", "email", "address", "username", "mailboxEmail"} {
		value := strings.TrimSpace(stringFromAny(account[key]))
		if value == "" {
			continue
		}
		if strings.EqualFold(value, selector) {
			return true
		}
		if normalizedSelectorEmail != "" && strings.EqualFold(rpaDesignerNormalizeEmailAddress(value), normalizedSelectorEmail) {
			return true
		}
	}
	return false
}

func rpaDesignerPickSequentialEmailAccount(runCtx *rpaDesignerRunContext, config map[string]any, accounts []map[string]any) map[string]any {
	if len(accounts) == 0 {
		return nil
	}
	if runCtx == nil {
		return accounts[0]
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	key := strings.TrimSpace(firstNonEmptyString(config["poolCursorKey"], config["accountPoolCursorKey"], config["poolId"], config["accountPoolId"], "default"))
	cursors := anyMapFromAny(runCtx.Variables["__emailAccountPoolCursors"])
	index := intFromAnyWithDefault(cursors[key], 0)
	if index < 0 {
		index = 0
	}
	cursors[key] = index + 1
	runCtx.Variables["__emailAccountPoolCursors"] = cursors
	return accounts[index%len(accounts)]
}

func rpaDesignerEmailAccountPool(runCtx *rpaDesignerRunContext, config map[string]any) []map[string]any {
	if config == nil {
		config = map[string]any{}
	}
	for _, value := range []any{
		config["accounts"],
		config["accountPool"],
		config["emailAccountPool"],
		config["emailAccounts"],
		config["accountsJson"],
		config["accountPoolJson"],
		rpaDesignerSettingAny(runCtx, "emailAccountPool"),
		rpaDesignerSettingAny(runCtx, "emailAccounts"),
		rpaDesignerSettingAny(runCtx, "emailAccountPoolJson"),
	} {
		if accounts := rpaDesignerEmailAccountsFromAny(value); len(accounts) > 0 {
			return accounts
		}
	}
	return []map[string]any{}
}

func rpaDesignerEmailAccountsFromAny(value any) []map[string]any {
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		var parsed any
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			return rpaDesignerEmailAccountsFromAny(parsed)
		}
	}
	raw := anySliceFromAny(value)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if account := anyMapFromAny(item); len(account) > 0 {
			out = append(out, account)
		}
	}
	return out
}

func rpaDesignerEmailAccountForSession(runCtx *rpaDesignerRunContext, session map[string]interface{}) (map[string]any, bool) {
	accountID := strings.TrimSpace(firstNonEmptyString(session["accountId"], session["mailboxEmail"], session["accountEmail"], session["address"], session["email"]))
	for _, account := range rpaDesignerEmailAccountPool(runCtx, nil) {
		for _, candidate := range []string{"id", "accountId", "email", "address", "username"} {
			if strings.EqualFold(strings.TrimSpace(stringFromAny(account[candidate])), accountID) {
				return account, true
			}
		}
	}
	return nil, false
}

func rpaDesignerEmailAutoCheckMethod(runCtx *rpaDesignerRunContext, config map[string]any, provider string, session map[string]interface{}) string {
	account, hasAccount := rpaDesignerEmailAccountForSession(runCtx, session)
	if hasAccount {
		if strings.TrimSpace(firstNonEmptyString(account["receiveUrl"], account["receiveApiUrl"], account["apiUrl"])) != "" {
			return "api"
		}
		if strings.EqualFold(strings.TrimSpace(stringFromAny(account["testStatus"])), "ok") {
			if testedMethod := strings.ToLower(strings.TrimSpace(stringFromAny(account["testMethod"]))); testedMethod != "" && testedMethod != "auto" {
				return testedMethod
			}
		}
		if configuredMethod := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"]))); configuredMethod != "" && configuredMethod != "auto" {
			return configuredMethod
		}
		if rpaDesignerEmailAccountPrefersIMAPOAuth(account) {
			return "imap"
		}
		if rpaDesignerEmailAccountPrefersOutlook(account) {
			return "outlook"
		}
		if rpaDesignerEmailAccountPrefersGraph(account) {
			return "graph"
		}
		if strings.EqualFold(provider, "outlook-pool") || strings.EqualFold(provider, "hotmail") || strings.EqualFold(provider, "outlook") {
			return "imap"
		}
	}
	service := rpaDesignerMergedEmailAPIConfig(runCtx, config)
	if strings.TrimSpace(firstNonEmptyString(service["receiveUrl"], service["receiveApiUrl"], service["apiUrl"], service["url"])) != "" {
		return "api"
	}
	if hasAccount {
		return "imap"
	}
	return "api"
}

func rpaDesignerEmailCheckMethodIsOutlook(method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "outlook", "microsoft-outlook", "outlook-rest", "outlook-api", "outlook.com", "outlook-rest-api":
		return true
	default:
		return false
	}
}

func rpaDesignerEmailProviderUsesHTTPAPI(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "api", "custom-api", "email-api", "cloudflare-temp", "cloudflare", "cloudflare-temp-email", "lemon-mail", "cloud-mail":
		return true
	default:
		return false
	}
}

func rpaDesignerEmailAccountPrefersOutlook(account map[string]any) bool {
	method := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"], account["mailTransport"], account["transport"])))
	if rpaDesignerEmailCheckMethodIsOutlook(method) {
		return true
	}
	if method != "" && method != "auto" {
		return false
	}
	if boolFromAny(account["outlookRest"]) || boolFromAny(account["useOutlookRest"]) || boolFromAny(account["outlookApi"]) {
		return true
	}
	if strings.TrimSpace(firstNonEmptyString(account["outlookAccessToken"], account["outlookToken"])) != "" {
		return true
	}
	return strings.TrimSpace(firstNonEmptyString(account["outlookRefreshToken"])) != "" &&
		strings.TrimSpace(firstNonEmptyString(account["outlookClientId"])) != ""
}

func rpaDesignerEmailAccountPrefersGraph(account map[string]any) bool {
	method := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"])))
	if rpaDesignerEmailCheckMethodIsOutlook(method) {
		return false
	}
	if method == "graph" || method == "microsoft-graph" {
		return true
	}
	if method != "" && method != "auto" {
		return false
	}
	if rpaDesignerEmailAccountPrefersIMAPOAuth(account) {
		return false
	}
	if strings.TrimSpace(firstNonEmptyString(account["graphAccessToken"], account["accessToken"], account["token"])) != "" {
		return true
	}
	return strings.TrimSpace(firstNonEmptyString(account["graphRefreshToken"], account["refreshToken"])) != "" &&
		strings.TrimSpace(firstNonEmptyString(account["graphClientId"], account["clientId"])) != ""
}

func rpaDesignerEmailAccountPrefersIMAPOAuth(account map[string]any) bool {
	method := strings.ToLower(strings.TrimSpace(firstNonEmptyString(account["checkMethod"], account["mailCheckMethod"], account["receiveMethodType"])))
	if method == "imap" {
		return true
	}
	if method != "" && method != "auto" {
		return false
	}
	clientID := strings.ToLower(strings.TrimSpace(firstNonEmptyString(
		account["imapClientId"],
		account["oauthClientId"],
		account["clientId"],
		account["graphClientId"],
		account["outlookClientId"],
	)))
	switch clientID {
	case "9e5f94bc-e8a4-4e73-b8be-63364c29d753", "08162f7c-0fd2-4200-a84a-f25a4db0b584":
		return true
	default:
		return strings.TrimSpace(firstNonEmptyString(account["imapRefreshToken"], account["oauthRefreshToken"])) != ""
	}
}

func rpaDesignerMergedEmailAPIConfig(runCtx *rpaDesignerRunContext, config map[string]any) map[string]any {
	out := map[string]any{}
	for _, value := range []any{
		rpaDesignerSettingAny(runCtx, "cloudflareTempEmail"),
		rpaDesignerSettingAny(runCtx, "cloudflareTempEmailJson"),
		rpaDesignerSettingAny(runCtx, "emailApi"),
		rpaDesignerSettingAny(runCtx, "emailApiJson"),
	} {
		for key, item := range rpaDesignerEmailAPIConfigFromAny(value) {
			out[key] = item
		}
	}
	// A node may keep the service profile as JSON so that Cloudflare/custom API
	// settings travel with the email node instead of depending on Designer Settings.
	for _, key := range []string{"cloudflareTempEmailJson", "cloudflareTempEmail", "emailApiJson", "emailApi"} {
		for name, item := range rpaDesignerEmailAPIConfigFromAny(config[key]) {
			if item == nil {
				continue
			}
			if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
				continue
			}
			out[name] = item
		}
	}
	for key, item := range rpaDesignerEmailAPIConfigFromAny(config) {
		if item == nil {
			continue
		}
		if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		out[key] = item
	}
	return out
}

func rpaDesignerEmailAPIConfigFromAny(value any) map[string]any {
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		var parsed any
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			return rpaDesignerEmailAPIConfigFromAny(parsed)
		}
		if parsed, err := parseRpaDesignerJSONWithHashComments(text); err == nil {
			return rpaDesignerEmailAPIConfigFromAny(parsed)
		}
	}
	return anyMapFromAny(value)
}

func rpaDesignerRenderEmailServiceConfig(service map[string]any, runCtx *rpaDesignerRunContext, session map[string]interface{}) map[string]any {
	if runCtx == nil {
		return service
	}
	originalLast := runCtx.LastOutput
	defer func() {
		runCtx.LastOutput = originalLast
	}()
	last := cloneAnyMap(originalLast)
	sessionID := firstNonEmptyString(session["sessionId"], session["id"], session["accountId"], session["addressId"])
	last["emailSession"] = session
	last["email"] = firstNonEmptyString(session["address"], session["email"])
	last["sessionId"] = sessionID
	last["emailSessionId"] = sessionID
	last["code"] = session["code"]
	runCtx.LastOutput = last
	rendered := rpaDesignerRenderConfigMapTemplates(service, runCtx)
	return rendered
}

func rpaDesignerRenderEmailServiceTemplateValues(service map[string]any, email string, sessionID string) map[string]any {
	out := map[string]any{}
	for key, value := range service {
		out[key] = rpaDesignerRenderEmailTemplateValue(value, email, sessionID)
	}
	return out
}

func rpaDesignerRenderEmailTemplateValue(value any, email string, sessionID string) any {
	switch typed := value.(type) {
	case string:
		text := strings.ReplaceAll(typed, "{{email}}", email)
		text = strings.ReplaceAll(text, "{{ email }}", email)
		text = strings.ReplaceAll(text, "{{sessionId}}", sessionID)
		text = strings.ReplaceAll(text, "{{ sessionId }}", sessionID)
		return text
	case map[string]any:
		out := map[string]any{}
		for key, item := range typed {
			out[key] = rpaDesignerRenderEmailTemplateValue(item, email, sessionID)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = rpaDesignerRenderEmailTemplateValue(item, email, sessionID)
		}
		return out
	default:
		return value
	}
}

func rpaDesignerEmailAPICall(ctx context.Context, service map[string]any, phase string) (any, error) {
	urlKey := "receiveUrl"
	methodKey := "receiveMethod"
	headersKey := "receiveHeaders"
	bodyKey := "receiveBody"
	if phase == "create" {
		urlKey = "createUrl"
		methodKey = "createMethod"
		headersKey = "createHeaders"
		bodyKey = "createBody"
	}
	rawURL := strings.TrimSpace(firstNonEmptyString(service[urlKey], service[phase+"ApiUrl"], service["apiUrl"], service["url"]))
	if rawURL == "" {
		return nil, fmt.Errorf("邮箱 API URL 未配置")
	}
	method := strings.ToUpper(strings.TrimSpace(firstNonEmptyString(service[methodKey], service["method"], "GET")))
	if method == "" {
		method = "GET"
	}
	var body io.Reader
	if method != "GET" && method != "HEAD" {
		bodyText := strings.TrimSpace(stringFromAny(service[bodyKey]))
		if bodyText == "" {
			if mapped := anyMapFromAny(service[bodyKey]); len(mapped) > 0 {
				bodyText = rpaDesignerMarshalJSON(mapped, "{}")
			}
		}
		if bodyText == "" {
			bodyText = "{}"
		}
		body = strings.NewReader(bodyText)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	if method != "GET" && method != "HEAD" {
		req.Header.Set("Content-Type", "application/json")
	}
	headers := rpaDesignerHeadersFromAny(service["headers"])
	for key, value := range rpaDesignerHeadersFromAny(service[headersKey]) {
		headers[key] = value
	}
	for key, value := range headers {
		if key != "" {
			req.Header.Set(key, value)
		}
	}
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(service, "httpTimeoutMs", 30000)) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("邮箱 API 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err == nil {
		return parsed, nil
	}
	return map[string]interface{}{"text": string(data)}, nil
}

func rpaDesignerHeadersFromAny(value any) map[string]string {
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		var parsed any
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			return rpaDesignerHeadersFromAny(parsed)
		}
	}
	out := map[string]string{}
	for key, item := range anyMapFromAny(value) {
		if strings.TrimSpace(key) != "" {
			out[key] = stringFromAny(item)
		}
	}
	for _, item := range anySliceFromAny(value) {
		mapped := anyMapFromAny(item)
		key := strings.TrimSpace(firstNonEmptyString(mapped["name"], mapped["key"], mapped["header"]))
		if key != "" {
			out[key] = stringFromAny(firstNonEmptyAny(mapped["value"], mapped["val"]))
		}
	}
	return out
}

func rpaDesignerCloudflareTempEmailConfigMeaningful(service map[string]any) bool {
	if service == nil {
		return false
	}
	preset := strings.ToLower(strings.TrimSpace(firstNonEmptyString(service["preset"], service["provider"], service["service"], service["type"])))
	if preset == "lemon-mail" || preset == "cloud-mail" {
		return false
	}
	if preset == "cloudflare-temp-email" || preset == "cloudflare-temp" || preset == "cloudflare" {
		return true
	}
	// 兼容旧配置：只有出现 Cloudflare 专属配置键时，baseUrl 才按 Cloudflare 处理。
	return strings.TrimSpace(firstNonEmptyString(service["cloudflareTempEmailBaseUrl"], service["adminAuth"], service["cloudflareTempEmailAdminAuth"], service["createPath"])) != ""
}

func rpaDesignerCloudflareTempEmailCreate(ctx context.Context, service map[string]any) (string, string, error) {
	if err := rpaDesignerCloudflareTempEmailValidate(service, true); err != nil {
		return "", "", err
	}
	localPart := strings.TrimSpace(firstNonEmptyString(service["localPart"], service["name"], service["localPartPrefix"]))
	if localPart == "" {
		localPart = strings.Split(rpaDesignerRandomEmailAddress("trace", "example.com"), "@")[0]
	}
	domain := rpaDesignerNormalizeCloudflareTempEmailDomain(firstNonEmptyString(service["domain"], rpaDesignerFirstCloudflareTempEmailDomain(service)))
	payload := rpaDesignerCloudflareTempEmailCreatePayload(service, localPart, domain)
	method := strings.ToUpper(strings.TrimSpace(firstNonEmptyString(service["createMethod"], service["registerMethod"], http.MethodPost)))
	if method == "" {
		method = http.MethodPost
	}
	paths := rpaDesignerCloudflareTempEmailCreatePaths(service)
	var lastErr error
	for index, pathValue := range paths {
		response, err := rpaDesignerCloudflareTempEmailRequest(ctx, service, pathValue, method, payload, nil)
		if err != nil {
			lastErr = err
			if index < len(paths)-1 && rpaDesignerCloudflareTempEmailShouldRetryCreatePath(err) {
				continue
			}
			return "", "", err
		}
		address := rpaDesignerEmailAddressFromCreateResponse(response, "")
		if address == "" {
			return "", "", fmt.Errorf("Cloudflare Temp Email 未返回可用邮箱地址")
		}
		sessionID := rpaDesignerEmailSessionIDFromCreateResponse(response, "")
		return address, sessionID, nil
	}
	if lastErr != nil {
		return "", "", lastErr
	}
	return "", "", fmt.Errorf("Cloudflare Temp Email 创建邮箱路径未配置")
}

func rpaDesignerCloudflareTempEmailCreatePayload(service map[string]any, localPart string, domain string) map[string]any {
	name := strings.ToLower(strings.Trim(localPart, ".-_ "))
	email := ""
	if name != "" && domain != "" {
		email = name + "@" + domain
	}
	payload := map[string]any{
		"enablePrefix":          true,
		"enableRandomSubdomain": rpaDesignerConfigBool(service, "useRandomSubdomain", rpaDesignerConfigBool(service, "enableRandomSubdomain", false)),
		"name":                  name,
		"localPart":             name,
		"domain":                domain,
	}
	if email != "" {
		payload["email"] = email
		payload["address"] = email
	}
	for _, key := range []string{"createBody", "registerBody", "newAddressBody", "cloudflareTempEmailCreateBody"} {
		if custom := rpaDesignerCloudflareTempEmailBodyMap(service[key], email, name, domain); len(custom) > 0 {
			for customKey, customValue := range custom {
				payload[customKey] = customValue
			}
			break
		}
	}
	return payload
}

func rpaDesignerCloudflareTempEmailBodyMap(value any, email string, localPart string, domain string) map[string]any {
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		text = strings.ReplaceAll(text, "{{email}}", email)
		text = strings.ReplaceAll(text, "{{ email }}", email)
		text = strings.ReplaceAll(text, "{{localPart}}", localPart)
		text = strings.ReplaceAll(text, "{{ localPart }}", localPart)
		text = strings.ReplaceAll(text, "{{domain}}", domain)
		text = strings.ReplaceAll(text, "{{ domain }}", domain)
		var parsed any
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			return rpaDesignerCloudflareTempEmailBodyMap(parsed, email, localPart, domain)
		}
		return map[string]any{}
	}
	out := map[string]any{}
	for key, item := range anyMapFromAny(value) {
		out[key] = item
	}
	return out
}

func rpaDesignerCloudflareTempEmailCreatePaths(service map[string]any) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(value string) {
		pathValue := strings.TrimSpace(value)
		if pathValue == "" {
			return
		}
		if !strings.HasPrefix(pathValue, "/") {
			pathValue = "/" + pathValue
		}
		if seen[pathValue] {
			return
		}
		seen[pathValue] = true
		out = append(out, pathValue)
	}
	for _, key := range []string{"createPath", "registerPath", "newAddressPath", "cloudflareTempEmailCreatePath", "addressCreatePath"} {
		for _, value := range rpaDesignerEmailFilterTermsFromAny(service[key]) {
			add(value)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, value := range []string{"/admin/new_address", "/admin/register", "/admin/address", "/admin/addresses"} {
		add(value)
	}
	return out
}

func rpaDesignerCloudflareTempEmailShouldRetryCreatePath(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "HTTP 404") || strings.Contains(message, "HTTP 405")
}

func rpaDesignerCloudflareTempEmailWaitForCode(ctx context.Context, service map[string]any, config map[string]any, session map[string]interface{}) (string, any, error) {
	if err := rpaDesignerCloudflareTempEmailValidate(service, false); err != nil {
		return "", nil, err
	}
	targetEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(config["targetEmail"], session["address"], session["email"]))
	if targetEmail == "" {
		return "", nil, fmt.Errorf("Cloudflare Temp Email 查信需要目标邮箱地址")
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeoutMs", rpaDesignerConfigInt(service, "timeoutMs", 120000))
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(config, "pollIntervalMs", rpaDesignerConfigInt(service, "pollIntervalMs", 5000))
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		messages, err := rpaDesignerCloudflareTempEmailListMessages(ctx, service, targetEmail, config)
		if err == nil {
			if code, message := rpaDesignerExtractEmailCode(map[string]any{"messages": messages}, config, service); code != "" {
				if rpaDesignerConfigBool(config, "deleteAfterRead", rpaDesignerConfigBool(service, "deleteAfterRead", false)) {
					_ = rpaDesignerCloudflareTempEmailDeleteMessage(ctx, service, message)
				}
				return code, message, nil
			}
			if rpaDesignerConfigBool(config, "fetchDetails", rpaDesignerConfigBool(service, "fetchDetails", true)) {
				details := rpaDesignerCloudflareTempEmailFetchDetails(ctx, service, messages, rpaDesignerConfigInt(config, "detailLimit", 5))
				if code, message := rpaDesignerExtractEmailCode(map[string]any{"messages": details}, config, service); code != "" {
					if rpaDesignerConfigBool(config, "deleteAfterRead", rpaDesignerConfigBool(service, "deleteAfterRead", false)) {
						_ = rpaDesignerCloudflareTempEmailDeleteMessage(ctx, service, message)
					}
					return code, message, nil
				}
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return "", nil, fmt.Errorf("Cloudflare Temp Email 等待验证码超时: %w", lastErr)
			}
			return "", nil, fmt.Errorf("Cloudflare Temp Email 等待验证码超时，未从邮箱 %s 中提取到验证码", targetEmail)
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return "", nil, err
		}
	}
}

func rpaDesignerCloudflareTempEmailValidate(service map[string]any, requireDomain bool) error {
	if rpaDesignerNormalizeCloudflareTempEmailBaseURL(firstNonEmptyString(service["baseUrl"], service["cloudflareTempEmailBaseUrl"])) == "" {
		return fmt.Errorf("Cloudflare Temp Email 服务地址 baseUrl 为空或格式无效")
	}
	if strings.TrimSpace(firstNonEmptyString(service["adminAuth"], service["cloudflareTempEmailAdminAuth"])) == "" {
		return fmt.Errorf("Cloudflare Temp Email 缺少 Admin Auth")
	}
	if requireDomain && rpaDesignerNormalizeCloudflareTempEmailDomain(firstNonEmptyString(service["domain"], rpaDesignerFirstCloudflareTempEmailDomain(service))) == "" {
		return fmt.Errorf("Cloudflare Temp Email 域名为空或格式无效")
	}
	return nil
}

func rpaDesignerCloudflareTempEmailListMessages(ctx context.Context, service map[string]any, targetEmail string, config map[string]any) ([]interface{}, error) {
	lookupMode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["lookupMode"], service["lookupMode"])))
	useOriginalRecipient := lookupMode == "registration-email" || lookupMode == "original-recipient"
	query := url.Values{}
	query.Set("limit", strconv.Itoa(rpaDesignerConfigInt(config, "mailLimit", rpaDesignerConfigInt(service, "mailLimit", 20))))
	query.Set("offset", strconv.Itoa(rpaDesignerConfigInt(config, "mailOffset", 0)))
	if !useOriginalRecipient {
		query.Set("address", targetEmail)
	}
	payload, err := rpaDesignerCloudflareTempEmailRequest(ctx, service, "/admin/mails", http.MethodGet, nil, query)
	if err != nil {
		return nil, err
	}
	messages := rpaDesignerCloudflareTempEmailMessagesFromPayload(payload)
	filtered := make([]interface{}, 0, len(messages))
	for _, message := range messages {
		mapped := anyMapFromAny(message)
		address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(mapped["address"], mapped["email"], mapped["mail_address"]))
		originalRecipient := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(mapped["originalRecipient"], mapped["original_recipient"], mapped["originalRecipientEmail"], mapped["original_recipient_email"]))
		if useOriginalRecipient {
			if originalRecipient == targetEmail {
				filtered = append(filtered, message)
			}
			continue
		}
		if address == "" || address == targetEmail {
			filtered = append(filtered, message)
		}
	}
	return filtered, nil
}

func rpaDesignerCloudflareTempEmailFetchDetails(ctx context.Context, service map[string]any, messages []interface{}, limit int) []interface{} {
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	messages = rpaDesignerEmailCandidatesLatestFirst(messages)
	out := []interface{}{}
	for _, message := range messages {
		if len(out) >= limit {
			break
		}
		id := strings.TrimSpace(firstNonEmptyString(anyMapFromAny(message)["id"], anyMapFromAny(message)["messageId"], anyMapFromAny(message)["mail_id"]))
		if id == "" {
			continue
		}
		payload, err := rpaDesignerCloudflareTempEmailRequest(ctx, service, "/admin/mails/"+url.PathEscape(id), http.MethodGet, nil, nil)
		if err != nil {
			continue
		}
		detail := rpaDesignerCloudflareTempEmailMessageFromAny(payload)
		if len(detail) == 0 {
			continue
		}
		out = append(out, rpaDesignerMergeEmailMessageMaps(anyMapFromAny(message), detail))
	}
	return out
}

func rpaDesignerCloudflareTempEmailDeleteMessage(ctx context.Context, service map[string]any, message any) error {
	id := strings.TrimSpace(firstNonEmptyString(anyMapFromAny(message)["id"], anyMapFromAny(message)["messageId"], anyMapFromAny(message)["mail_id"]))
	if id == "" {
		return nil
	}
	_, err := rpaDesignerCloudflareTempEmailRequest(ctx, service, "/admin/mails/"+url.PathEscape(id), http.MethodDelete, nil, nil)
	return err
}

func rpaDesignerCloudflareTempEmailRequest(ctx context.Context, service map[string]any, pathValue string, payloadMethod string, payload any, query url.Values) (any, error) {
	baseURL := rpaDesignerNormalizeCloudflareTempEmailBaseURL(firstNonEmptyString(service["baseUrl"], service["cloudflareTempEmailBaseUrl"]))
	if baseURL == "" {
		return nil, fmt.Errorf("Cloudflare Temp Email baseUrl 为空或格式无效")
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(pathValue, "/")
	if query != nil && len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var body io.Reader
	if payload != nil {
		body = strings.NewReader(rpaDesignerMarshalJSON(payload, "{}"))
	}
	req, err := http.NewRequestWithContext(ctx, payloadMethod, endpoint, body)
	if err != nil {
		return nil, err
	}
	for key, value := range rpaDesignerCloudflareTempEmailHeaders(service, payload != nil) {
		req.Header.Set(key, value)
	}
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(service, "httpTimeoutMs", 30000)) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		parsed = map[string]any{"text": string(data)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := firstNonEmptyString(
			rpaDesignerJSONPathLookupAny(parsed, "message"),
			rpaDesignerJSONPathLookupAny(parsed, "error"),
			rpaDesignerJSONPathLookupAny(parsed, "msg"),
			string(data),
		)
		return nil, fmt.Errorf("Cloudflare Temp Email 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(message))
	}
	return parsed, nil
}

func rpaDesignerCloudflareTempEmailHeaders(service map[string]any, jsonBody bool) map[string]string {
	headers := rpaDesignerHeadersFromAny(service["headers"])
	for key, value := range rpaDesignerHeadersFromAny(service["cloudflareTempEmailHeaders"]) {
		headers[key] = value
	}
	if adminAuth := strings.TrimSpace(firstNonEmptyString(service["adminAuth"], service["cloudflareTempEmailAdminAuth"])); adminAuth != "" {
		headers["x-admin-auth"] = adminAuth
	}
	if customAuth := strings.TrimSpace(firstNonEmptyString(service["customAuth"], service["cloudflareTempEmailCustomAuth"])); customAuth != "" {
		headers["x-custom-auth"] = customAuth
	}
	if jsonBody {
		headers["Content-Type"] = "application/json"
	}
	if _, ok := headers["Accept"]; !ok {
		headers["Accept"] = "application/json"
	}
	return headers
}

func rpaDesignerCloudflareTempEmailMessagesFromPayload(payload any) []interface{} {
	rows := anySliceFromAny(payload)
	if len(rows) == 0 {
		mapped := anyMapFromAny(payload)
		for _, key := range []string{"data", "items", "messages", "mails", "results", "rows"} {
			if candidate := anySliceFromAny(mapped[key]); len(candidate) > 0 {
				rows = candidate
				break
			}
		}
	}
	out := make([]interface{}, 0, len(rows))
	for _, row := range rows {
		if message := rpaDesignerCloudflareTempEmailMessageFromAny(row); len(message) > 0 {
			out = append(out, message)
		}
	}
	return out
}

func rpaDesignerCloudflareTempEmailMessageFromAny(value any) map[string]any {
	candidates := []any{value}
	if mapped := anyMapFromAny(value); len(mapped) > 0 {
		candidates = append([]any{
			mapped["data"],
			mapped["item"],
			mapped["mail"],
			mapped["message"],
			mapped["result"],
		}, candidates...)
	}
	for _, candidate := range candidates {
		row := anyMapFromAny(candidate)
		if len(row) == 0 {
			continue
		}
		raw := firstNonEmptyString(row["raw"], row["source"], row["mime"], row["message"])
		address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(row["address"], row["mail_address"], row["email"], row["recipient"]))
		originalRecipient := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(row["original_recipient"], row["originalRecipient"], row["original_recipient_email"], row["originalRecipientEmail"]))
		subject := rpaDesignerDecodeMIMEHeader(firstNonEmptyString(row["subject"], rpaDesignerEmailRawHeader(raw, "Subject")))
		from := firstNonEmptyString(row["from"], row["sender"], row["mail_from"], rpaDesignerEmailRawHeader(raw, "From"))
		bodyPreview := strings.Join([]string{
			rpaDesignerDecodeEmailText(firstNonEmptyString(row["bodyPreview"], row["preview"], row["snippet"], row["summary"])),
			rpaDesignerDecodeEmailText(firstNonEmptyString(row["text"], row["text_content"], row["textContent"], row["plain"], row["plain_text"], row["plainText"], row["body_text"], row["bodyText"], row["content"], row["body"], row["html"], row["html_content"], row["htmlContent"], row["body_html"], row["bodyHtml"])),
			rpaDesignerDecodeEmailText(raw),
		}, " ")
		bodyPreview = strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(bodyPreview, " "))
		message := map[string]any{
			"id":                firstNonEmptyString(row["id"], row["mail_id"], row["messageId"]),
			"address":           address,
			"originalRecipient": originalRecipient,
			"addressId":         firstNonEmptyString(row["address_id"], row["addressId"]),
			"subject":           subject,
			"from": map[string]any{
				"emailAddress": map[string]any{"address": rpaDesignerDecodeMIMEHeader(from)},
			},
			"bodyPreview":      bodyPreview,
			"raw":              raw,
			"receivedDateTime": firstNonEmptyString(row["receivedDateTime"], row["received_at"], row["created_at"], row["createdAt"], row["updated_at"], row["date"]),
		}
		if message["id"] == "" && subject == "" && bodyPreview == "" && raw == "" {
			continue
		}
		return message
	}
	return map[string]any{}
}

func rpaDesignerMergeEmailMessageMaps(base map[string]any, detail map[string]any) map[string]any {
	out := cloneAnyMap(base)
	for key, value := range detail {
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		if key == "bodyPreview" {
			combined := strings.TrimSpace(firstNonEmptyString(base[key]) + " " + firstNonEmptyString(value))
			out[key] = strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(combined, " "))
			continue
		}
		out[key] = value
	}
	return out
}

func rpaDesignerNormalizeCloudflareTempEmailBaseURL(value string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if !regexp.MustCompile(`^[a-zA-Z][a-zA-Z\d+\-.]*://`).MatchString(text) {
		text = "https://" + text
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if parsed.Path == "/" {
		parsed.Path = ""
	}
	return parsed.String()
}

func rpaDesignerNormalizeCloudflareTempEmailDomain(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	text = strings.TrimLeft(text, "@")
	text = regexp.MustCompile(`^https?://`).ReplaceAllString(text, "")
	if slash := strings.Index(text, "/"); slash >= 0 {
		text = text[:slash]
	}
	if !regexp.MustCompile(`^[a-z0-9.-]+\.[a-z]{2,}$`).MatchString(text) {
		return ""
	}
	return text
}

func rpaDesignerFirstCloudflareTempEmailDomain(service map[string]any) string {
	if domain := rpaDesignerNormalizeCloudflareTempEmailDomain(firstNonEmptyString(service["domain"], service["cloudflareTempEmailDomain"])); domain != "" {
		return domain
	}
	for _, value := range anySliceFromAny(firstNonEmptyAny(service["domains"], service["cloudflareTempEmailDomains"])) {
		if domain := rpaDesignerNormalizeCloudflareTempEmailDomain(stringFromAny(value)); domain != "" {
			return domain
		}
	}
	return ""
}

func rpaDesignerNormalizeEmailAddress(value string) string {
	text := strings.ToLower(strings.TrimSpace(value))
	if regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`).MatchString(text) {
		return text
	}
	return ""
}

func rpaDesignerEmailCodeExtractionSource(config map[string]any, service map[string]any) string {
	source := strings.ToLower(strings.TrimSpace(firstNonEmptyString(
		config["codeExtractionSource"],
		config["codeSource"],
		service["codeExtractionSource"],
		service["codeSource"],
		"body",
	)))
	switch source {
	case "subject", "title", "mail-subject":
		return "subject"
	case "subject-body", "title-body", "both", "all":
		return "subject-body"
	default:
		return "body"
	}
}

func rpaDesignerExtractEmailCode(response any, config map[string]any, service map[string]any) (string, any) {
	code, message, _ := rpaDesignerExtractEmailCodeWithDiagnostics(response, config, service)
	return code, message
}

// Counts only; never retain message bodies, codes, or service credentials in errors.
type rpaDesignerEmailCodeDiagnostics struct {
	Messages, BeforeBaseline, RecipientMismatch, SenderMismatch, SubjectMismatch, NoCode int
}

func rpaDesignerExtractEmailCodeWithDiagnostics(response any, config map[string]any, service map[string]any) (string, any, rpaDesignerEmailCodeDiagnostics) {
	diagnostics := rpaDesignerEmailCodeDiagnostics{}
	codePattern := firstNonEmptyString(config["codeRegex"], service["codeRegex"])
	codePath := strings.TrimSpace(firstNonEmptyString(config["codePath"], service["codePath"]))
	if codePath != "" {
		if code := rpaDesignerEmailCodeFromAny(rpaDesignerJSONPathLookupAny(response, codePath), codePattern); code != "" {
			return code, response, diagnostics
		}
	}
	messagesPath := strings.TrimSpace(firstNonEmptyString(config["messagesPath"], service["messagesPath"], "messages"))
	candidates := anySliceFromAny(rpaDesignerJSONPathLookupAny(response, messagesPath))
	if len(candidates) == 0 {
		if direct := anySliceFromAny(response); len(direct) > 0 {
			candidates = direct
		} else {
			candidates = []any{response}
		}
	}
	candidates = rpaDesignerEmailCandidatesLatestFirst(candidates)
	candidates = rpaDesignerEmailCandidatesAliasFirst(candidates, config, service)
	codeSource := rpaDesignerEmailCodeExtractionSource(config, service)
	filterAfter, hasFilterAfter := rpaDesignerEmailFilterAfterTime(config, service)
	targetEmails := rpaDesignerEmailTargetAddresses(config, service)
	strictRecipientMatch := rpaDesignerConfigBool(config, "strictRecipientMatch", rpaDesignerConfigBool(service, "strictRecipientMatch", false))
	requireMessageTime := rpaDesignerConfigBool(config, "requireEmailMessageTime", rpaDesignerConfigBool(service, "requireEmailMessageTime", false))
	senderTerms := rpaDesignerEmailFilterTerms(config, service, "sender", "from", "senderFilter", "senderFilters")
	subjectTerms := rpaDesignerEmailFilterTerms(config, service, "subjectKeyword", "subjectKeywords", "subjectFilter", "subjectFilters", "requiredKeyword", "requiredKeywords", "keyword", "keywords")
	for _, message := range candidates {
		diagnostics.Messages++
		if hasFilterAfter {
			receivedAt, ok := rpaDesignerEmailMessageTime(message)
			if !ok && requireMessageTime {
				diagnostics.BeforeBaseline++
				continue
			}
			if ok && receivedAt.Before(filterAfter) {
				diagnostics.BeforeBaseline++
				continue
			}
		}
		if len(targetEmails) > 0 && !rpaDesignerEmailMessageMatchesTargetsWithPolicy(message, targetEmails, strictRecipientMatch) {
			diagnostics.RecipientMismatch++
			continue
		}
		text := rpaDesignerEmailMessageText(message)
		mapped := anyMapFromAny(message)
		if len(senderTerms) > 0 {
			if !rpaDesignerEmailTextMatchesAnyFilter(rpaDesignerEmailMessageSenderFilterText(message), senderTerms) {
				diagnostics.SenderMismatch++
				continue
			}
		}
		if len(subjectTerms) > 0 {
			subject := strings.ToLower(rpaDesignerDecodeMIMEHeader(rpaDesignerEmailMessageString(mapped, "subject", "title")))
			if !rpaDesignerEmailTextMatchesAnyFilter(subject+"\n"+strings.ToLower(text), subjectTerms) {
				diagnostics.SubjectMismatch++
				continue
			}
		}
		if code := rpaDesignerEmailDirectCodeCandidate(message, codePattern); code != "" {
			return code, message, diagnostics
		}
		if code := rpaDesignerExtractVerificationCodeWithFallback(rpaDesignerEmailMessageCodeText(message, codeSource), codePattern); code != "" {
			return code, message, diagnostics
		}
		diagnostics.NoCode++
	}
	return "", nil, diagnostics
}

func rpaDesignerEmailDirectCodeCandidate(value any, pattern string) string {
	return rpaDesignerEmailDirectCodeCandidateDepth(value, pattern, 0)
}

func rpaDesignerEmailDirectCodeCandidateDepth(value any, pattern string, depth int) string {
	if depth > 3 {
		return ""
	}
	mapped := anyMapFromAny(value)
	if len(mapped) == 0 {
		return ""
	}
	for key, item := range mapped {
		if !rpaDesignerEmailCommonCodeKey(key) {
			continue
		}
		if code := rpaDesignerEmailCodeFromAny(item, pattern); code != "" {
			return code
		}
	}
	for _, key := range []string{"data", "result", "message", "mail", "email", "payload", "response", "item"} {
		if code := rpaDesignerEmailDirectCodeCandidateDepth(mapped[key], pattern, depth+1); code != "" {
			return code
		}
	}
	return ""
}

func rpaDesignerEmailCommonCodeKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.TrimSpace(key)))
	switch normalized {
	case "code", "otp", "pin", "passcode", "emailcode", "mailcode", "verificationcode", "securitycode", "onetimepassword", "verificationtoken":
		return true
	default:
		return false
	}
}

func rpaDesignerEmailCodeFromAny(value any, pattern string) string {
	switch typed := value.(type) {
	case string:
		return rpaDesignerEmailCodeFromString(typed, pattern)
	case json.Number:
		return rpaDesignerEmailCodeFromString(typed.String(), pattern)
	case float64:
		if typed == math.Trunc(typed) {
			return rpaDesignerEmailCodeFromString(strconv.FormatInt(int64(typed), 10), pattern)
		}
		return rpaDesignerEmailCodeFromString(strconv.FormatFloat(typed, 'f', -1, 64), pattern)
	case float32:
		number := float64(typed)
		if number == math.Trunc(number) {
			return rpaDesignerEmailCodeFromString(strconv.FormatInt(int64(number), 10), pattern)
		}
		return rpaDesignerEmailCodeFromString(strconv.FormatFloat(number, 'f', -1, 32), pattern)
	case int:
		return rpaDesignerEmailCodeFromString(strconv.Itoa(typed), pattern)
	case int64:
		return rpaDesignerEmailCodeFromString(strconv.FormatInt(typed, 10), pattern)
	case int32:
		return rpaDesignerEmailCodeFromString(strconv.FormatInt(int64(typed), 10), pattern)
	case uint:
		return rpaDesignerEmailCodeFromString(strconv.FormatUint(uint64(typed), 10), pattern)
	case uint64:
		return rpaDesignerEmailCodeFromString(strconv.FormatUint(typed, 10), pattern)
	case uint32:
		return rpaDesignerEmailCodeFromString(strconv.FormatUint(uint64(typed), 10), pattern)
	default:
		if code := rpaDesignerEmailDirectCodeCandidate(value, pattern); code != "" {
			return code
		}
		for _, item := range anySliceFromAny(value) {
			if code := rpaDesignerEmailCodeFromAny(item, pattern); code != "" {
				return code
			}
		}
		return ""
	}
}

func rpaDesignerEmailCodeFromString(value string, pattern string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if code := rpaDesignerExtractVerificationCode(text, pattern); code != "" {
		return code
	}
	if strings.TrimSpace(pattern) == "" && regexp.MustCompile(`^[A-Za-z0-9_-]{4,16}$`).MatchString(text) {
		return text
	}
	return ""
}

func rpaDesignerEmailFilterTerms(config map[string]any, service map[string]any, keys ...string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, values := range []map[string]any{config, service} {
		if len(values) == 0 {
			continue
		}
		for _, key := range keys {
			for _, term := range rpaDesignerEmailFilterTermsFromAny(values[key]) {
				normalized := strings.ToLower(strings.TrimSpace(term))
				if normalized == "" || seen[normalized] {
					continue
				}
				seen[normalized] = true
				out = append(out, normalized)
			}
		}
	}
	return out
}

func rpaDesignerEmailFilterTermsFromAny(value any) []string {
	if value == nil {
		return nil
	}
	if items := anySliceFromAny(value); len(items) > 0 {
		out := []string{}
		for _, item := range items {
			out = append(out, rpaDesignerEmailFilterTermsFromAny(item)...)
		}
		return out
	}
	text := strings.TrimSpace(stringFromAny(value))
	if text == "" {
		return nil
	}
	parts := regexp.MustCompile(`[,\n\r;；，]+`).Split(text, -1)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if term := strings.TrimSpace(part); term != "" {
			out = append(out, term)
		}
	}
	return out
}

func rpaDesignerEmailTextMatchesAnyFilter(text string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	normalized := strings.ToLower(text)
	for _, filter := range filters {
		if filter != "" && strings.Contains(normalized, filter) {
			return true
		}
	}
	return false
}

func rpaDesignerEmailMessageSenderFilterText(message any) string {
	return strings.ToLower(strings.TrimSpace(rpaDesignerEmailMessageFrom(message) + "\n" + rpaDesignerEmailMessageText(message)))
}

func rpaDesignerEmailTargetAddress(config map[string]any, service map[string]any) string {
	for _, values := range []map[string]any{config, service} {
		for _, key := range []string{"targetEmail", "recipientEmail", "expectedRecipient", "originalRecipient"} {
			if email := rpaDesignerNormalizeEmailAddress(stringFromAny(values[key])); email != "" {
				return email
			}
		}
	}
	return ""
}

func rpaDesignerEmailTargetAddresses(config map[string]any, service map[string]any) []string {
	if rpaDesignerConfigBool(config, "exactTargetEmailOnly", false) {
		if address := rpaDesignerEmailTargetAddress(config, nil); address != "" {
			return []string{address}
		}
	}
	valuesList := []map[string]any{config, service}
	addresses := []string{}
	for _, values := range valuesList {
		for _, key := range []string{"targetEmail", "recipientEmail", "expectedRecipient", "originalRecipient", "targetEmailAliases", "targetEmails", "recipientEmails", "expectedRecipients", "originalRecipients"} {
			addresses = append(addresses, rpaDesignerEmailAddressListFromAny(values[key])...)
		}
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(addresses)+1)
	for _, address := range addresses {
		normalized := rpaDesignerNormalizeEmailAddress(address)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		unique = append(unique, normalized)
	}
	return unique
}

func rpaDesignerEmailMessageMatchesTarget(message any, targetEmail string) bool {
	return rpaDesignerEmailMessageMatchesTargets(message, []string{targetEmail})
}

func rpaDesignerEmailMessageMatchesTargets(message any, targetEmails []string) bool {
	return rpaDesignerEmailMessageMatchesTargetsWithPolicy(message, targetEmails, false)
}

func rpaDesignerEmailMessageMatchesTargetsWithPolicy(message any, targetEmails []string, requireRecipient bool) bool {
	targets := map[string]bool{}
	for _, targetEmail := range targetEmails {
		if target := rpaDesignerNormalizeEmailAddress(targetEmail); target != "" {
			targets[target] = true
		}
	}
	if len(targets) == 0 {
		return true
	}
	recipients := rpaDesignerEmailMessageRecipients(message)
	for _, recipient := range recipients {
		if targets[rpaDesignerNormalizeEmailAddress(recipient)] {
			return true
		}
	}
	// Outlook IMAP 有时会把 To 重写为原始账号，但仍会在其他投递头中保留
	// 本轮 +alias。严格匹配时只扫描邮件头，不扫描正文，避免引用内容误命中。
	if requireRecipient && rpaDesignerEmailRawHeadersMatchTargets(message, targets) {
		return true
	}
	return len(recipients) == 0 && !requireRecipient
}

func rpaDesignerEmailRawHeadersMatchTargets(message any, targets map[string]bool) bool {
	mapped := anyMapFromAny(message)
	raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(mapped["raw"], mapped["rawMessage"], mapped["source"])))
	if raw == "" || len(targets) == 0 {
		return false
	}
	source := rpaDesignerEmailRawMessageCandidate(raw)
	headerEnd := len(source)
	if index := strings.Index(source, "\r\n\r\n"); index >= 0 {
		headerEnd = index
	} else if index := strings.Index(source, "\n\n"); index >= 0 {
		headerEnd = index
	}
	for _, address := range rpaDesignerEmailAddressListFromAny(source[:headerEnd]) {
		if targets[rpaDesignerNormalizeEmailAddress(address)] {
			return true
		}
	}
	return false
}

func rpaDesignerEmailCandidatesAliasFirst(candidates []interface{}, config map[string]any, service map[string]any) []interface{} {
	if len(candidates) <= 1 || !rpaDesignerConfigBool(config, "preferAliasRecipient", rpaDesignerConfigBool(service, "preferAliasRecipient", false)) {
		return candidates
	}
	if _, ok := rpaDesignerEmailAliasRecipientTier(candidates[0], config, service); !ok {
		return candidates
	}
	groups := [4][]interface{}{}
	for _, candidate := range candidates {
		tier, _ := rpaDesignerEmailAliasRecipientTier(candidate, config, service)
		groups[tier] = append(groups[tier], candidate)
	}
	ordered := make([]interface{}, 0, len(candidates))
	for _, group := range groups {
		ordered = append(ordered, group...)
	}
	return ordered
}

func rpaDesignerEmailAliasRecipientTier(message any, config map[string]any, service map[string]any) (int, bool) {
	if !rpaDesignerConfigBool(config, "preferAliasRecipient", rpaDesignerConfigBool(service, "preferAliasRecipient", false)) {
		return 0, false
	}
	aliasEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(config["aliasRecipientEmail"], service["aliasRecipientEmail"]))
	mailboxEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(config["mailboxEmail"], service["mailboxEmail"], service["accountEmail"], service["email"], service["address"]))
	if aliasEmail == "" {
		return 0, false
	}
	recipients := rpaDesignerEmailMessageRecipients(message)
	if len(recipients) == 0 {
		return 2, true
	}
	tier := 3
	for _, recipient := range recipients {
		normalized := rpaDesignerNormalizeEmailAddress(recipient)
		if normalized == aliasEmail {
			return 0, true
		}
		if tier > 1 && mailboxEmail != "" && normalized == mailboxEmail {
			tier = 1
		}
	}
	return tier, true
}

func rpaDesignerEmailMessageRecipients(message any) []string {
	mapped := anyMapFromAny(message)
	out := []string{}
	for _, key := range []string{"recipient", "recipients", "originalRecipient", "original_recipient", "originalRecipientEmail", "original_recipient_email"} {
		out = append(out, rpaDesignerEmailAddressListFromAny(mapped[key])...)
	}
	for _, key := range []string{"to", "toRecipients", "ToRecipients", "to_recipients", "cc", "ccRecipients", "CcRecipients", "cc_recipients", "bcc", "bccRecipients", "BccRecipients", "bcc_recipients"} {
		out = append(out, rpaDesignerEmailAddressListFromAny(mapped[key])...)
	}
	for _, key := range []string{"headers", "Headers", "internetMessageHeaders", "InternetMessageHeaders", "messageHeaders", "MessageHeaders"} {
		out = append(out, rpaDesignerEmailRecipientHeaderAddresses(mapped[key])...)
	}
	if raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(mapped["raw"], mapped["rawMessage"], mapped["source"]))); raw != "" {
		for _, key := range []string{
			"To", "Cc", "Bcc", "Delivered-To", "Envelope-To", "X-Envelope-To",
			"X-Original-To", "Original-Recipient", "X-Original-Recipient",
			"X-MS-Exchange-Organization-OriginalEnvelopeRecipients",
		} {
			out = append(out, rpaDesignerEmailAddressListFromAny(rpaDesignerEmailRawHeader(raw, key))...)
		}
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(out))
	for _, address := range out {
		normalized := rpaDesignerNormalizeEmailAddress(address)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		unique = append(unique, normalized)
	}
	return unique
}

func rpaDesignerEmailRecipientHeaderAddresses(value any) []string {
	recipientHeaders := map[string]bool{
		"to": true, "cc": true, "bcc": true,
		"delivered-to": true, "envelope-to": true, "x-envelope-to": true,
		"x-original-to": true, "original-recipient": true, "x-original-recipient": true,
		"x-ms-exchange-organization-originalenveloperecipients": true,
	}
	out := []string{}
	if mapped := anyMapFromAny(value); len(mapped) > 0 {
		name := strings.ToLower(strings.TrimSpace(firstNonEmptyString(mapped["name"], mapped["key"], mapped["header"])))
		if recipientHeaders[name] {
			out = append(out, rpaDesignerEmailAddressListFromAny(firstNonEmptyAny(mapped["value"], mapped["values"], mapped["content"]))...)
		}
		for key, item := range mapped {
			if recipientHeaders[strings.ToLower(strings.TrimSpace(key))] {
				out = append(out, rpaDesignerEmailAddressListFromAny(item)...)
			}
		}
	}
	for _, item := range anySliceFromAny(value) {
		out = append(out, rpaDesignerEmailRecipientHeaderAddresses(item)...)
	}
	return out
}

func rpaDesignerEmailAddressListFromAny(value any) []string {
	if value == nil {
		return nil
	}
	if mapped := anyMapFromAny(value); len(mapped) > 0 {
		if address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(mapped["address"], mapped["email"], mapped["sender"], mapped["from"])); address != "" {
			return []string{address}
		}
		if emailAddress := anyMapFromAny(mapped["emailAddress"]); len(emailAddress) > 0 {
			if address := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(emailAddress["address"], emailAddress["email"])); address != "" {
				return []string{address}
			}
		}
	}
	if items := anySliceFromAny(value); len(items) > 0 {
		out := []string{}
		for _, item := range items {
			out = append(out, rpaDesignerEmailAddressListFromAny(item)...)
		}
		return out
	}
	text := strings.TrimSpace(stringFromAny(value))
	if text == "" {
		return nil
	}
	if parsed, err := mail.ParseAddressList(text); err == nil {
		out := make([]string, 0, len(parsed))
		for _, address := range parsed {
			if normalized := rpaDesignerNormalizeEmailAddress(address.Address); normalized != "" {
				out = append(out, normalized)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	matches := regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`).FindAllString(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if normalized := rpaDesignerNormalizeEmailAddress(match); normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

func rpaDesignerEmailMessageField(mapped map[string]interface{}, keys ...string) any {
	if len(mapped) == 0 {
		return nil
	}
	for _, key := range keys {
		if value, ok := mapped[key]; ok {
			return value
		}
	}
	for _, key := range keys {
		for actual, value := range mapped {
			if strings.EqualFold(actual, key) {
				return value
			}
		}
	}
	return nil
}

func rpaDesignerEmailMessageString(mapped map[string]interface{}, keys ...string) string {
	values := make([]any, 0, len(keys))
	for _, key := range keys {
		values = append(values, rpaDesignerEmailMessageField(mapped, key))
	}
	return firstNonEmptyString(values...)
}

func rpaDesignerEmailCandidatesLatestFirst(candidates []interface{}) []interface{} {
	if len(candidates) <= 1 {
		return candidates
	}
	type candidateWithTime struct {
		index int
		item  interface{}
		at    time.Time
		ok    bool
	}
	items := make([]candidateWithTime, 0, len(candidates))
	hasTime := false
	for index, item := range candidates {
		at, ok := rpaDesignerEmailMessageTime(item)
		if ok {
			hasTime = true
		}
		items = append(items, candidateWithTime{index: index, item: item, at: at, ok: ok})
	}
	if !hasTime {
		return candidates
	}
	sort.SliceStable(items, func(i, j int) bool {
		left := items[i]
		right := items[j]
		if left.ok && right.ok {
			return left.at.After(right.at)
		}
		if left.ok != right.ok {
			return left.ok
		}
		return left.index < right.index
	})
	out := make([]interface{}, len(items))
	for index, item := range items {
		out[index] = item.item
	}
	return out
}

func rpaDesignerEmailMessageTime(message any) (time.Time, bool) {
	mapped := anyMapFromAny(message)
	for _, key := range []string{
		"receivedAt", "receivedDateTime", "received_at", "received_at_ms", "received",
		"sentDateTime", "sentAt", "sent_at", "sent",
		"date", "createdAt", "created_at", "updatedAt", "updated_at",
		"internalDate", "internal_date", "messageDate", "message_date", "timestamp", "time",
	} {
		if parsed, ok := rpaDesignerEmailTimeFromAny(rpaDesignerEmailMessageField(mapped, key)); ok {
			return parsed, true
		}
	}
	for _, key := range []string{"headers", "header", "metadata", "meta"} {
		if nested := anyMapFromAny(rpaDesignerEmailMessageField(mapped, key)); len(nested) > 0 {
			if parsed, ok := rpaDesignerEmailMessageTime(nested); ok {
				return parsed, true
			}
		}
	}
	if raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(rpaDesignerEmailMessageField(mapped, "raw"), rpaDesignerEmailMessageField(mapped, "rawMessage"), rpaDesignerEmailMessageField(mapped, "source")))); raw != "" {
		if parsed, ok := rpaDesignerParseEmailTime(rpaDesignerEmailRawHeader(raw, "Date")); ok {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func rpaDesignerTimeFromUnixNumber(value float64) (time.Time, bool) {
	if value <= 0 {
		return time.Time{}, false
	}
	if value > 1e12 {
		return time.UnixMilli(int64(value)), true
	}
	return time.Unix(int64(value), 0), true
}

func rpaDesignerParseEmailTime(value string) (time.Time, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 MST",
		"2006-01-02 15:04:05.000 -0700",
		"2006-01-02 15:04:05.000",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func rpaDesignerEmailMessageText(message any) string {
	return rpaDesignerEmailMessageCodeText(message, "subject-body")
}

func rpaDesignerEmailMessageCodeText(message any, source string) string {
	subject := rpaDesignerEmailMessageSubjectText(message)
	body := rpaDesignerEmailMessageBodyText(message)
	switch source {
	case "subject":
		return subject
	case "subject-body":
		return strings.TrimSpace(strings.Join([]string{subject, body}, "\n"))
	default:
		return body
	}
}

func rpaDesignerEmailMessageSubjectText(message any) string {
	mapped := anyMapFromAny(message)
	subject := rpaDesignerEmailMessageString(mapped, "subject", "title")
	if subject == "" {
		if raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(
			rpaDesignerEmailMessageField(mapped, "raw"),
			rpaDesignerEmailMessageField(mapped, "rawMessage"),
			rpaDesignerEmailMessageField(mapped, "source"),
		))); raw != "" {
			subject = rpaDesignerEmailRawHeader(raw, "Subject")
		}
	}
	return rpaDesignerDecodeMIMEHeader(subject)
}

func rpaDesignerEmailMessageBodyText(message any) string {
	mapped := anyMapFromAny(message)
	bodyValue := rpaDesignerEmailMessageField(mapped, "body", "text", "content", "html", "htmlBody", "bodyContent", "messageBody", "plainTextBody", "bodyPreview", "preview", "message")
	if bodyMap := anyMapFromAny(bodyValue); len(bodyMap) > 0 {
		bodyValue = firstNonEmptyAny(
			rpaDesignerEmailMessageField(bodyMap, "content"),
			rpaDesignerEmailMessageField(bodyMap, "text"),
			rpaDesignerEmailMessageField(bodyMap, "html"),
			rpaDesignerEmailMessageField(bodyMap, "value"),
			rpaDesignerEmailMessageField(bodyMap, "body"),
		)
	}
	body := rpaDesignerDecodeEmailText(stringFromAny(bodyValue))
	raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(
		rpaDesignerEmailMessageField(mapped, "raw"),
		rpaDesignerEmailMessageField(mapped, "rawMessage"),
		rpaDesignerEmailMessageField(mapped, "source"),
	)))
	if raw != "" {
		if rawBody := rpaDesignerDecodeEmailBodyFromRaw(raw); rawBody != "" {
			if body == "" || body == rpaDesignerDecodeEmailText(raw) {
				return rawBody
			}
		} else if body == "" && !rpaDesignerEmailRawLooksLikeMessage(raw) {
			body = rpaDesignerDecodeEmailText(raw)
		}
	}
	if body == "" && len(mapped) == 0 {
		body = rpaDesignerDecodeEmailText(stringFromAny(message))
	}
	return body
}

func rpaDesignerEmailRawLooksLikeMessage(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	for _, marker := range []string{"subject:", "from:", "to:", "date:", "received:", "content-type:", "mime-version:"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func rpaDesignerDecodeEmailBodyFromRaw(raw string) string {
	source := rpaDesignerEmailRawMessageCandidate(raw)
	message, err := mail.ReadMessage(strings.NewReader(source))
	if err != nil {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(message.Body, 8<<20))
	if err != nil {
		return ""
	}
	return rpaDesignerDecodeEmailBody(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"), body)
}

func rpaDesignerEmailMessageFrom(message any) string {
	mapped := anyMapFromAny(message)
	if fromMap := anyMapFromAny(rpaDesignerEmailMessageField(mapped, "from")); len(fromMap) > 0 {
		if addressMap := anyMapFromAny(rpaDesignerEmailMessageField(fromMap, "emailAddress")); len(addressMap) > 0 {
			address := rpaDesignerEmailMessageString(addressMap, "address", "email")
			name := rpaDesignerEmailMessageString(addressMap, "name")
			if name != "" && address != "" {
				return name + " <" + address + ">"
			}
			if address != "" {
				return address
			}
		}
	}
	if from := rpaDesignerEmailMessageString(mapped, "from", "sender", "fromEmail", "mailFrom"); from != "" {
		return from
	}
	if raw := strings.TrimSpace(stringFromAny(firstNonEmptyAny(rpaDesignerEmailMessageField(mapped, "raw"), rpaDesignerEmailMessageField(mapped, "rawMessage"), rpaDesignerEmailMessageField(mapped, "source")))); raw != "" {
		if header := rpaDesignerEmailRawHeader(raw, "From"); header != "" {
			return header
		}
	}
	return ""
}

func rpaDesignerEmailRawHeader(raw string, key string) string {
	source := rpaDesignerEmailRawMessageCandidate(raw)
	message, err := mail.ReadMessage(strings.NewReader(source))
	if err != nil {
		return ""
	}
	return rpaDesignerDecodeMIMEHeader(message.Header.Get(key))
}

func rpaDesignerDecodeMIMEHeader(value string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	decoded, err := (&mime.WordDecoder{}).DecodeHeader(text)
	if err != nil {
		return text
	}
	return decoded
}

func rpaDesignerDecodeEmailText(value string) string {
	text := strings.TrimSpace(value)
	if text == "" {
		return ""
	}
	if decoded, ok := rpaDesignerDecodeEmailMessage(text); ok {
		return decoded
	}
	text = rpaDesignerDecodeMIMEHeader(text)
	return rpaDesignerStripHTML(text)
}

func rpaDesignerDecodeEmailMessage(raw string) (string, bool) {
	source := rpaDesignerEmailRawMessageCandidate(raw)
	message, err := mail.ReadMessage(strings.NewReader(source))
	if err != nil {
		return "", false
	}
	body, err := io.ReadAll(io.LimitReader(message.Body, 8<<20))
	if err != nil {
		return "", false
	}
	parts := []string{}
	if subject := rpaDesignerDecodeMIMEHeader(message.Header.Get("Subject")); subject != "" {
		parts = append(parts, subject)
	}
	if from := rpaDesignerDecodeMIMEHeader(message.Header.Get("From")); from != "" {
		parts = append(parts, from)
	}
	if decoded := rpaDesignerDecodeEmailBody(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"), body); decoded != "" {
		parts = append(parts, decoded)
	}
	return strings.Join(parts, "\n"), true
}

func rpaDesignerEmailRawMessageCandidate(raw string) string {
	text := strings.TrimSpace(raw)
	lower := strings.ToLower(text)
	for _, prefix := range []string{
		"received:", "delivered-to:", "envelope-to:", "x-envelope-to:",
		"x-original-to:", "original-recipient:", "to:", "cc:", "bcc:",
		"subject:", "from:", "date:", "content-type:", "mime-version:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return text
		}
	}
	best := -1
	for _, marker := range []string{
		"\r\nreceived:", "\nreceived:", "\r\ndelivered-to:", "\ndelivered-to:",
		"\r\nx-original-to:", "\nx-original-to:", "\r\nto:", "\nto:",
		"\r\nsubject:", "\nsubject:", "\r\nfrom:", "\nfrom:", "\r\ndate:", "\ndate:",
		"\r\ncontent-type:", "\ncontent-type:",
	} {
		if index := strings.Index(lower, marker); index >= 0 && (best < 0 || index < best) {
			best = index + len(marker) - len(strings.TrimLeft(marker, "\r\n"))
		}
	}
	if best >= 0 && best < len(text) {
		return strings.TrimSpace(text[best:])
	}
	return text
}

func rpaDesignerDecodeEmailBody(contentType string, transferEncoding string, body []byte) string {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(contentType))
	}
	mediaType = strings.ToLower(mediaType)
	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := strings.TrimSpace(params["boundary"])
		if boundary == "" {
			return ""
		}
		reader := multipart.NewReader(bytes.NewReader(body), boundary)
		plainParts := []string{}
		htmlParts := []string{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
			partBody, _ := io.ReadAll(io.LimitReader(part, 4<<20))
			decoded := rpaDesignerDecodeEmailBody(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), partBody)
			if decoded == "" {
				continue
			}
			partMediaType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if strings.EqualFold(strings.TrimSpace(partMediaType), "text/html") {
				htmlParts = append(htmlParts, decoded)
			} else {
				plainParts = append(plainParts, decoded)
			}
		}
		if len(plainParts) > 0 {
			return strings.Join(plainParts, "\n")
		}
		return strings.Join(htmlParts, "\n")
	}
	decoded := rpaDesignerDecodeTransferBody(body, transferEncoding)
	text := string(decoded)
	if mediaType == "text/html" || strings.Contains(strings.ToLower(text), "<html") || strings.Contains(strings.ToLower(text), "<body") {
		text = rpaDesignerStripHTML(text)
	}
	return strings.TrimSpace(rpaDesignerDecodeMIMEHeader(text))
}

func rpaDesignerDecodeTransferBody(body []byte, transferEncoding string) []byte {
	switch strings.ToLower(strings.TrimSpace(transferEncoding)) {
	case "quoted-printable":
		decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body)))
		if err == nil {
			return decoded
		}
	case "base64":
		compact := strings.Join(strings.Fields(string(body)), "")
		if decoded, err := base64.StdEncoding.DecodeString(compact); err == nil {
			return decoded
		}
		if decoded, err := base64.RawStdEncoding.DecodeString(compact); err == nil {
			return decoded
		}
	}
	return body
}

func rpaDesignerStripHTML(value string) string {
	text := html.UnescapeString(value)
	text = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`(?is)<br\s*/?>`).ReplaceAllString(text, "\n")
	text = regexp.MustCompile(`(?is)</p\s*>`).ReplaceAllString(text, "\n")
	text = regexp.MustCompile(`(?is)<[^>]+>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`[ \t\r\f\v]+`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`\n\s+`).ReplaceAllString(text, "\n")
	return strings.TrimSpace(text)
}

func rpaDesignerEmailMessageSummary(message any) map[string]interface{} {
	mapped := anyMapFromAny(message)
	return map[string]interface{}{
		"from":       rpaDesignerEmailMessageFrom(message),
		"recipients": rpaDesignerEmailMessageRecipients(message),
		"subject":    rpaDesignerDecodeMIMEHeader(rpaDesignerEmailMessageString(mapped, "subject", "title")),
		"id":         rpaDesignerEmailMessageString(mapped, "id", "messageId"),
		"date":       rpaDesignerEmailMessageString(mapped, "date", "receivedAt", "receivedDateTime", "createdAt"),
	}
}

func rpaDesignerGraphWaitForCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	timeoutMS := rpaDesignerConfigInt(config, "timeoutMs", 120000)
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(config, "pollIntervalMs", 5000)
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		code, message, err := rpaDesignerGraphFetchLatestCode(ctx, account, config)
		if err == nil && code != "" {
			return code, message, nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return "", nil, fmt.Errorf("Microsoft Graph 等待验证码超时: %w", lastErr)
			}
			return "", nil, fmt.Errorf("Microsoft Graph 等待验证码超时")
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return "", nil, err
		}
	}
}

func rpaDesignerGraphFetchLatestCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	response, err := rpaDesignerGraphFetchMessages(ctx, account, config)
	if err != nil {
		return "", nil, err
	}
	code, message := rpaDesignerExtractEmailCode(response, config, account)
	return code, message, nil
}

func rpaDesignerGraphFetchMessages(ctx context.Context, account map[string]any, config map[string]any) (any, error) {
	token, err := rpaDesignerGraphAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	baseURL := strings.TrimRight(strings.TrimSpace(firstNonEmptyString(account["graphBaseUrl"], account["graphApiBaseUrl"], "https://graph.microsoft.com/v1.0")), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("Microsoft Graph API 地址不能为空")
	}
	mailbox := strings.TrimSpace(firstNonEmptyString(account["graphUserId"], account["userId"], account["mailbox"]))
	messagesURL := strings.TrimSpace(firstNonEmptyString(account["graphMessagesUrl"], account["messagesUrl"]))
	if messagesURL == "" {
		root := "/me"
		if mailbox != "" {
			root = "/users/" + url.PathEscape(mailbox)
		}
		limit := rpaDesignerConfigInt(config, "graphFetchLimit", rpaDesignerConfigInt(account, "graphFetchLimit", 20))
		if limit <= 0 || limit > 50 {
			limit = 20
		}
		params := url.Values{}
		params.Set("$top", strconv.Itoa(limit))
		params.Set("$orderby", "receivedDateTime desc")
		params.Set("$select", "id,subject,from,toRecipients,ccRecipients,bccRecipients,receivedDateTime,bodyPreview,body,internetMessageHeaders")
		messagesURL = baseURL + root + "/mailFolders/inbox/messages?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, messagesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(account, "httpTimeoutMs", 30000)) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Microsoft Graph 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("Microsoft Graph 返回不是 JSON: %w", err)
	}
	for _, path := range []string{firstNonEmptyString(config["messagesPath"], account["messagesPath"]), "value", "messages"} {
		if messages := anySliceFromAny(rpaDesignerJSONPathLookupAny(parsed, path)); len(messages) > 0 {
			return map[string]interface{}{"messages": messages}, nil
		}
	}
	return parsed, nil
}

func rpaDesignerOutlookWaitForCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	timeoutMS := rpaDesignerConfigInt(config, "timeoutMs", 120000)
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(config, "pollIntervalMs", 5000)
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		code, message, err := rpaDesignerOutlookFetchLatestCode(ctx, account, config)
		if err == nil && code != "" {
			return code, message, nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return "", nil, fmt.Errorf("Outlook REST 等待验证码超时: %w", lastErr)
			}
			return "", nil, fmt.Errorf("Outlook REST 等待验证码超时")
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return "", nil, err
		}
	}
}

func rpaDesignerOutlookFetchLatestCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	response, err := rpaDesignerOutlookFetchMessages(ctx, account, config)
	if err != nil {
		return "", nil, err
	}
	code, message := rpaDesignerExtractEmailCode(response, config, account)
	return code, message, nil
}

func rpaDesignerOutlookFetchMessages(ctx context.Context, account map[string]any, config map[string]any) (any, error) {
	token, err := rpaDesignerOutlookAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	baseURL := strings.TrimRight(strings.TrimSpace(firstNonEmptyString(account["outlookBaseUrl"], account["outlookApiBaseUrl"], "https://outlook.office.com/api/v2.0")), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("Outlook REST API 地址不能为空")
	}
	mailbox := strings.TrimSpace(firstNonEmptyString(account["outlookMailbox"], account["mailbox"], "INBOX"))
	messagesURL := strings.TrimSpace(firstNonEmptyString(account["outlookMessagesUrl"], account["messagesUrl"]))
	if messagesURL == "" {
		limit := rpaDesignerConfigInt(config, "outlookFetchLimit", rpaDesignerConfigInt(account, "outlookFetchLimit", 20))
		if limit <= 0 || limit > 50 {
			limit = 20
		}
		params := url.Values{}
		params.Set("$top", strconv.Itoa(limit))
		params.Set("$orderby", "ReceivedDateTime desc")
		params.Set("$select", "Id,Subject,From,BodyPreview,Body,ReceivedDateTime,ToRecipients,CcRecipients,BccRecipients")
		if strings.Contains(strings.ToLower(baseURL), "/mailfolders") {
			messagesURL = baseURL + "/" + url.PathEscape(mailbox) + "/messages?" + params.Encode()
		} else {
			messagesURL = baseURL + "/me/mailfolders/" + url.PathEscape(mailbox) + "/messages?" + params.Encode()
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, messagesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(account, "httpTimeoutMs", 30000)) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Outlook REST 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("Outlook REST 返回不是 JSON: %w", err)
	}
	for _, path := range []string{firstNonEmptyString(config["messagesPath"], account["messagesPath"]), "value", "messages"} {
		if messages := anySliceFromAny(rpaDesignerJSONPathLookupAny(parsed, path)); len(messages) > 0 {
			return map[string]interface{}{"messages": messages}, nil
		}
	}
	return parsed, nil
}

func rpaDesignerOutlookAccessToken(ctx context.Context, account map[string]any) (string, error) {
	if token := strings.TrimSpace(firstNonEmptyString(account["outlookAccessToken"], account["outlookToken"], account["accessToken"], account["token"], account["graphAccessToken"])); token != "" {
		return token, nil
	}
	refreshToken := strings.TrimSpace(firstNonEmptyString(account["outlookRefreshToken"], account["refreshToken"], account["graphRefreshToken"]))
	clientID := strings.TrimSpace(firstNonEmptyString(account["outlookClientId"], account["clientId"], account["graphClientId"]))
	if refreshToken == "" || clientID == "" {
		return "", fmt.Errorf("Outlook REST 查信需要 outlookAccessToken，或 outlookRefreshToken + outlookClientId")
	}
	tenantID := strings.TrimSpace(firstNonEmptyString(account["outlookTenantId"], account["tenantId"], account["graphTenantId"], "common"))
	tokenURL := strings.TrimSpace(firstNonEmptyString(account["outlookTokenUrl"], account["tokenUrl"], account["graphTokenUrl"]))
	if tokenURL == "" {
		tokenURL = "https://login.microsoftonline.com/" + url.PathEscape(tenantID) + "/oauth2/v2.0/token"
	}
	scope := strings.TrimSpace(firstNonEmptyString(account["outlookScope"], account["outlookTokenScope"]))
	scopes := []string{scope}
	if scope != "" {
		scopes = append(scopes, "")
	}
	return rpaDesignerOAuthRefreshAccessToken(
		ctx,
		"Outlook REST",
		account,
		tokenURL,
		clientID,
		strings.TrimSpace(firstNonEmptyString(account["outlookClientSecret"], account["clientSecret"], account["graphClientSecret"])),
		refreshToken,
		scopes,
	)
}

func rpaDesignerGraphAccessToken(ctx context.Context, account map[string]any) (string, error) {
	if token := strings.TrimSpace(firstNonEmptyString(account["graphAccessToken"], account["accessToken"], account["token"])); token != "" {
		return token, nil
	}
	refreshToken := strings.TrimSpace(firstNonEmptyString(account["graphRefreshToken"], account["refreshToken"]))
	clientID := strings.TrimSpace(firstNonEmptyString(account["graphClientId"], account["clientId"]))
	if refreshToken == "" || clientID == "" {
		return "", fmt.Errorf("Microsoft Graph 查信需要 graphAccessToken，或 graphRefreshToken + graphClientId")
	}
	tenantID := strings.TrimSpace(firstNonEmptyString(account["graphTenantId"], account["tenantId"], "common"))
	tokenURL := strings.TrimSpace(firstNonEmptyString(account["graphTokenUrl"], account["tokenUrl"]))
	if tokenURL == "" {
		tokenURL = "https://login.microsoftonline.com/" + url.PathEscape(tenantID) + "/oauth2/v2.0/token"
	}
	scope := strings.TrimSpace(firstNonEmptyString(account["graphScope"], account["graphTokenScope"]))
	scopes := []string{scope}
	if scope != "" {
		scopes = append(scopes, "")
	}
	return rpaDesignerOAuthRefreshAccessToken(
		ctx,
		"Microsoft Graph",
		account,
		tokenURL,
		clientID,
		strings.TrimSpace(firstNonEmptyString(account["graphClientSecret"], account["clientSecret"])),
		refreshToken,
		scopes,
	)
}

func rpaDesignerOAuthRefreshAccessToken(
	ctx context.Context,
	provider string,
	account map[string]any,
	tokenURL string,
	clientID string,
	clientSecret string,
	refreshToken string,
	scopes []string,
) (string, error) {
	uniqueScopes := make([]string, 0, len(scopes))
	seenScopes := map[string]bool{}
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if seenScopes[scope] {
			continue
		}
		seenScopes[scope] = true
		uniqueScopes = append(uniqueScopes, scope)
	}
	if len(uniqueScopes) == 0 {
		uniqueScopes = append(uniqueScopes, "")
	}
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(account, "httpTimeoutMs", 30000)) * time.Millisecond}
	failures := make([]string, 0, len(uniqueScopes))
	for _, scope := range uniqueScopes {
		form := url.Values{}
		form.Set("client_id", clientID)
		form.Set("grant_type", "refresh_token")
		form.Set("refresh_token", refreshToken)
		if scope != "" {
			form.Set("scope", scope)
		}
		if clientSecret != "" {
			form.Set("client_secret", clientSecret)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			return "", readErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			failures = append(failures, rpaDesignerOAuthTokenFailure(provider, resp.StatusCode, data, scope))
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err != nil {
			failures = append(failures, provider+" token 响应不是有效 JSON")
			continue
		}
		token := strings.TrimSpace(stringFromAny(parsed["access_token"]))
		if token != "" {
			return token, nil
		}
		failures = append(failures, provider+" token 响应缺少 access_token")
	}
	return "", fmt.Errorf("%s", strings.Join(failures, "；兼容重试："))
}

func rpaDesignerOAuthTokenFailure(provider string, status int, data []byte, scope string) string {
	errorCode := ""
	description := ""
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) == nil {
		errorCode = strings.TrimSpace(stringFromAny(parsed["error"]))
		description = strings.TrimSpace(firstNonEmptyString(parsed["error_description"], parsed["errorDescription"], parsed["message"]))
	}
	if len(description) > 500 {
		description = description[:500] + "..."
	}
	scopeHint := ""
	if scope != "" {
		scopeHint = "，请求 scope=" + scope
	}
	switch strings.ToLower(errorCode) {
	case "invalid_grant":
		return fmt.Sprintf("%s 刷新令牌不可用（令牌过期或撤销、Client ID 不匹配，或请求 scope 超出原授权范围）%s: %s", provider, scopeHint, description)
	case "invalid_scope":
		return fmt.Sprintf("%s scope 未获授权%s: %s", provider, scopeHint, description)
	case "invalid_client":
		return fmt.Sprintf("%s Client ID/Client Secret 不匹配: %s", provider, description)
	}
	if description != "" {
		return fmt.Sprintf("%s token HTTP %d%s: %s", provider, status, scopeHint, description)
	}
	return fmt.Sprintf("%s token HTTP %d%s", provider, status, scopeHint)
}

func rpaDesignerExtractVerificationCode(text string, pattern string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	patternText := strings.TrimSpace(pattern)
	if patternText == "" {
		pattern = `(?i)(?:code|验证码|安全代码|verification)[^0-9]{0,40}([0-9]{4,8})|\b([0-9]{4,8})\b`
	}
	if patternText == "" || patternText == `\b([0-9]{4,8})\b` {
		if code := rpaDesignerExtractLabeledEmailCode(text); code != "" {
			return code
		}
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = regexp.MustCompile(`\b([0-9]{4,8})\b`)
	}
	matches := re.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return ""
	}

	type candidate struct {
		value string
		start int
		end   int
		score int
	}
	candidates := make([]candidate, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 || match[0] < 0 || match[1] < 0 {
			continue
		}
		valueStart, valueEnd := match[0], match[1]
		for index := 2; index+1 < len(match); index += 2 {
			if match[index] >= 0 && match[index+1] >= 0 {
				valueStart, valueEnd = match[index], match[index+1]
				break
			}
		}
		value := strings.TrimSpace(text[valueStart:valueEnd])
		if value == "" {
			continue
		}
		candidates = append(candidates, candidate{
			value: value,
			start: valueStart,
			end:   valueEnd,
			score: rpaDesignerVerificationCodeCandidateScore(text, value, valueStart, valueEnd),
		})
	}
	if len(candidates) == 0 {
		return ""
	}
	best := candidates[0]
	for _, item := range candidates[1:] {
		if item.score > best.score || (item.score == best.score && item.start > best.start) {
			best = item
		}
	}
	return best.value
}

func rpaDesignerExtractVerificationCodeWithFallback(text string, pattern string) string {
	if code := rpaDesignerExtractVerificationCode(text, pattern); code != "" {
		return code
	}
	// Mail providers can switch the same verification template between Chinese
	// and English. A saved language-specific regex should remain the first choice,
	// but a miss may fall back to the built-in multilingual rule inside the
	// already-selected subject/body scope. Raw MIME headers are not scanned here.
	if strings.TrimSpace(pattern) != "" {
		return rpaDesignerExtractVerificationCode(text, "")
	}
	return ""
}

func rpaDesignerExtractLabeledEmailCode(text string) string {
	matcher := regexp.MustCompile(`(?i)(?:code|验证码|安全代码|verification(?:\s+code)?|security(?:\s+code)?|otp|pin|passcode)[^A-Za-z0-9]{0,40}([A-Za-z0-9]{2,12}(?:-[A-Za-z0-9]{2,12})?)`)
	matches := matcher.FindAllStringSubmatch(text, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		code := strings.TrimSpace(match[1])
		if code == "" || !strings.ContainsAny(code, "0123456789") {
			continue
		}
		return code
	}
	return ""
}

func rpaDesignerVerificationCodeCandidateScore(text string, value string, start int, end int) int {
	score := 0
	digitsOnly := regexp.MustCompile(`^[0-9]+$`).MatchString(value)
	if digitsOnly {
		switch {
		case len(value) >= 6:
			score += 30 + len(value)
		case len(value) == 5:
			score += 20
		case len(value) == 4:
			score += 10
		default:
			score += len(value)
		}
		if len(value) == 4 {
			if year, err := strconv.Atoi(value); err == nil && year >= 1900 && year <= 2099 {
				score -= 45
			}
		}
	} else {
		score += 20 + len(value)
	}

	contextStart := start - 64
	if contextStart < 0 {
		contextStart = 0
	}
	contextEnd := end + 16
	if contextEnd > len(text) {
		contextEnd = len(text)
	}
	context := strings.ToLower(text[contextStart:contextEnd])
	if regexp.MustCompile(`(?i)(code|验证码|安全代码|verification|security|otp|pin|passcode)`).MatchString(context) {
		score += 100
	}

	// A four-digit segment surrounded by date separators is usually a year,
	// not the verification code itself.
	if digitsOnly && len(value) == 4 {
		before := byte(0)
		if start > 0 {
			before = text[start-1]
		}
		after := byte(0)
		if end < len(text) {
			after = text[end]
		}
		if before == '-' || before == '/' || after == '-' || after == '/' {
			score -= 20
		}
	}
	return score
}

func rpaDesignerJSONPathLookupAny(value any, path string) any {
	path = strings.TrimSpace(path)
	if path == "" {
		return value
	}
	current := value
	for _, part := range strings.Split(path, ".") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if mapped := anyMapFromAny(current); len(mapped) > 0 {
			current = mapped[part]
			continue
		}
		if list := anySliceFromAny(current); len(list) > 0 {
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(list) {
				return nil
			}
			current = list[index]
			continue
		}
		return nil
	}
	return current
}

func rpaDesignerRandomEmailAddress(prefix string, domain string) string {
	prefix = strings.Trim(strings.ToLower(prefix), ".-_ ")
	if prefix == "" {
		prefix = "trace"
	}
	suffix := make([]byte, 6)
	if _, err := cryptorand.Read(suffix); err != nil {
		return fmt.Sprintf("%s%d@%s", prefix, time.Now().UnixNano(), domain)
	}
	token := strings.ToLower(strings.TrimRight(base64.RawURLEncoding.EncodeToString(suffix), "="))
	return fmt.Sprintf("%s%s@%s", prefix, token, strings.TrimSpace(domain))
}

func rpaDesignerRandomAlphaNumeric(length int) string {
	if length <= 0 {
		length = 8
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, length)
	if _, err := cryptorand.Read(buf); err != nil {
		fallback := strconv.FormatInt(time.Now().UnixNano(), 36)
		for len(fallback) < length {
			fallback += fallback
		}
		return fallback[:length]
	}
	for index, value := range buf {
		buf[index] = alphabet[int(value)%len(alphabet)]
	}
	return string(buf)
}

func secureRandomIndex(length int) int {
	if length <= 1 {
		return 0
	}
	buf := make([]byte, 1)
	if _, err := cryptorand.Read(buf); err != nil {
		return int(time.Now().UnixNano() % int64(length))
	}
	return int(buf[0]) % length
}

func rpaDesignerSettingAny(runCtx *rpaDesignerRunContext, key string) any {
	if runCtx == nil || runCtx.Settings == nil {
		return nil
	}
	return runCtx.Settings[key]
}

type rpaDesignerIMAPClient struct {
	conn   net.Conn
	reader *bufio.Reader
	writer *bufio.Writer
	tag    int
}

func rpaDesignerIMAPLoginTest(ctx context.Context, account map[string]any) error {
	client, err := rpaDesignerOpenIMAPClient(ctx, account)
	if err != nil {
		return err
	}
	defer client.close()
	if err := client.login(ctx, account); err != nil {
		return err
	}
	if _, err := client.command("SELECT \"INBOX\""); err != nil {
		return err
	}
	_, _ = client.command("LOGOUT")
	return nil
}

func rpaDesignerIMAPWaitForCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	timeoutMS := rpaDesignerConfigInt(config, "timeoutMs", 120000)
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(config, "pollIntervalMs", 5000)
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		code, message, err := rpaDesignerIMAPFetchLatestCode(ctx, account, config)
		if err == nil && code != "" {
			return code, message, nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return "", nil, fmt.Errorf("IMAP 等待验证码超时: %w", lastErr)
			}
			return "", nil, fmt.Errorf("IMAP 等待验证码超时")
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return "", nil, err
		}
	}
}

func rpaDesignerIMAPFetchLatestCode(ctx context.Context, account map[string]any, config map[string]any) (string, any, error) {
	client, err := rpaDesignerOpenIMAPClient(ctx, account)
	if err != nil {
		return "", nil, err
	}
	defer client.close()
	if err := client.login(ctx, account); err != nil {
		return "", nil, err
	}
	if _, err := client.command("SELECT \"INBOX\""); err != nil {
		return "", nil, err
	}
	lines, err := client.command("UID SEARCH ALL")
	if err != nil {
		return "", nil, err
	}
	uids := rpaDesignerIMAPSearchUIDs(lines)
	if len(uids) == 0 {
		_, _ = client.command("LOGOUT")
		return "", nil, nil
	}
	limit := rpaDesignerConfigInt(config, "imapFetchLimit", 20)
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	senderTerms := rpaDesignerEmailFilterTerms(config, account, "sender", "from", "senderFilter", "senderFilters")
	subjectTerms := rpaDesignerEmailFilterTerms(config, account, "subjectKeyword", "subjectKeywords", "subjectFilter", "subjectFilters", "requiredKeyword", "requiredKeywords", "keyword", "keywords")
	filterAfter, hasFilterAfter := rpaDesignerEmailFilterAfterTime(config, account)
	targetEmails := rpaDesignerEmailTargetAddresses(config, account)
	strictRecipientMatch := rpaDesignerConfigBool(config, "strictRecipientMatch", rpaDesignerConfigBool(account, "strictRecipientMatch", false))
	requireMessageTime := rpaDesignerConfigBool(config, "requireEmailMessageTime", rpaDesignerConfigBool(account, "requireEmailMessageTime", false))
	type imapCandidate struct {
		index         int
		uid           string
		raw           string
		decoded       string
		receivedAt    time.Time
		hasTime       bool
		recipientTier int
	}
	candidates := make([]imapCandidate, 0, limit)
	for count, index := 0, len(uids)-1; index >= 0 && count < limit; index, count = index-1, count+1 {
		uid := uids[index]
		messageLines, err := client.command(fmt.Sprintf("UID FETCH %s (INTERNALDATE BODY.PEEK[])", uid))
		if err != nil {
			continue
		}
		rawMessage := rpaDesignerIMAPMessageLiteral(messageLines)
		messageDate, hasMessageDate := rpaDesignerIMAPInternalDate(messageLines)
		if !hasMessageDate {
			messageDate, hasMessageDate = rpaDesignerEmailMessageTime(map[string]any{"raw": rawMessage})
		}
		message := map[string]interface{}{"raw": rawMessage}
		recipientTier, _ := rpaDesignerEmailAliasRecipientTier(message, config, account)
		candidates = append(candidates, imapCandidate{
			index:         count,
			uid:           uid,
			raw:           rawMessage,
			decoded:       rpaDesignerDecodeEmailText(rawMessage),
			receivedAt:    messageDate,
			hasTime:       hasMessageDate,
			recipientTier: recipientTier,
		})
	}
	// UID 通常按到达顺序递增，但邮件 Date 可能被转发、延迟或服务端重写。
	// 先按实际邮件时间排序，再做收件人/发件人/主题过滤，确保取到当前别名
	// 对应的最新验证码，而不是仅仅取“最新 UID”。
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].hasTime && candidates[j].hasTime {
			return candidates[i].receivedAt.After(candidates[j].receivedAt)
		}
		if candidates[i].hasTime != candidates[j].hasTime {
			return candidates[i].hasTime
		}
		return candidates[i].index < candidates[j].index
	})
	if rpaDesignerConfigBool(config, "preferAliasRecipient", rpaDesignerConfigBool(account, "preferAliasRecipient", false)) {
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].recipientTier < candidates[j].recipientTier
		})
	}
	observedRecipients := make([]string, 0, 8)
	observedRecipientSet := map[string]bool{}
	for _, candidate := range candidates {
		if hasFilterAfter && !candidate.hasTime && requireMessageTime {
			continue
		}
		if hasFilterAfter && candidate.hasTime && candidate.receivedAt.Before(filterAfter) {
			continue
		}
		message := map[string]interface{}{"raw": candidate.raw}
		if body := rpaDesignerDecodeEmailBodyFromRaw(candidate.raw); body != "" {
			message["body"] = body
		}
		for _, recipient := range rpaDesignerEmailMessageRecipients(message) {
			if !observedRecipientSet[recipient] && len(observedRecipients) < 8 {
				observedRecipientSet[recipient] = true
				observedRecipients = append(observedRecipients, recipient)
			}
		}
		if len(targetEmails) > 0 && !rpaDesignerEmailMessageMatchesTargetsWithPolicy(message, targetEmails, strictRecipientMatch) {
			continue
		}
		searchText := strings.ToLower(rpaDesignerEmailMessageText(message))
		if len(senderTerms) > 0 && !rpaDesignerEmailTextMatchesAnyFilter(rpaDesignerEmailMessageSenderFilterText(message), senderTerms) {
			continue
		}
		if len(subjectTerms) > 0 && !rpaDesignerEmailTextMatchesAnyFilter(searchText, subjectTerms) {
			continue
		}
		codeSource := rpaDesignerEmailCodeExtractionSource(config, account)
		if code := rpaDesignerExtractVerificationCodeWithFallback(rpaDesignerEmailMessageCodeText(message, codeSource), rpaDesignerConfigString(config, "codeRegex", "")); code != "" {
			_, _ = client.command("LOGOUT")
			message["id"] = candidate.uid
			message["body"] = candidate.decoded
			if candidate.hasTime {
				message["receivedDateTime"] = candidate.receivedAt.Format(time.RFC3339Nano)
			}
			return code, message, nil
		}
	}
	_, _ = client.command("LOGOUT")
	if aliasEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(config["aliasRecipientEmail"], config["targetEmail"])); aliasEmail != "" {
		observed := "未识别到收件人头"
		if len(observedRecipients) > 0 {
			observed = strings.Join(observedRecipients, ", ")
		}
		return "", nil, fmt.Errorf("最近 %d 封邮件未找到当前别名 %s；已识别收件人: %s", len(candidates), aliasEmail, observed)
	}
	return "", nil, nil
}

func rpaDesignerIMAPMessageLiteral(lines []string) string {
	literalPattern := regexp.MustCompile(`\{(\d+)\}\s*$`)
	for index := 0; index+1 < len(lines); index++ {
		match := literalPattern.FindStringSubmatch(strings.TrimSpace(lines[index]))
		if len(match) != 2 {
			continue
		}
		size, err := strconv.Atoi(match[1])
		if err == nil && size >= 0 && len(lines[index+1]) >= size {
			return lines[index+1][:size]
		}
	}

	best := ""
	fallback := ""
	for _, line := range lines {
		text := strings.TrimSpace(line)
		if len(text) > len(fallback) {
			fallback = text
		}
		candidate := rpaDesignerEmailRawMessageCandidate(text)
		if _, err := mail.ReadMessage(strings.NewReader(candidate)); err == nil && len(candidate) > len(best) {
			best = candidate
		}
	}
	if best == "" {
		if fallback != "" {
			return rpaDesignerEmailRawMessageCandidate(fallback)
		}
		return strings.TrimSpace(strings.Join(lines, "\n"))
	}
	return best
}

func rpaDesignerIMAPInternalDate(lines []string) (time.Time, bool) {
	pattern := regexp.MustCompile(`(?i)INTERNALDATE\s+"([^"]+)"`)
	for _, line := range lines {
		match := pattern.FindStringSubmatch(line)
		if len(match) != 2 {
			continue
		}
		for _, layout := range []string{"02-Jan-2006 15:04:05 -0700", "_2-Jan-2006 15:04:05 -0700"} {
			if parsed, err := time.Parse(layout, strings.TrimSpace(match[1])); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func rpaDesignerOpenIMAPClient(ctx context.Context, account map[string]any) (*rpaDesignerIMAPClient, error) {
	host := strings.TrimSpace(firstNonEmptyString(account["imapHost"], account["host"], "outlook.office365.com"))
	port := rpaDesignerConfigInt(account, "imapPort", rpaDesignerConfigInt(account, "port", 993))
	if port <= 0 {
		port = 993
	}
	timeoutMS := rpaDesignerConfigInt(account, "imapTimeoutMs", 15000)
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	dialer := &net.Dialer{Timeout: time.Duration(timeoutMS) * time.Millisecond}
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(host, strconv.Itoa(port)), &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return nil, fmt.Errorf("IMAP 连接失败: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(time.Duration(timeoutMS) * time.Millisecond))
	}
	client := &rpaDesignerIMAPClient{
		conn:   conn,
		reader: bufio.NewReader(conn),
		writer: bufio.NewWriter(conn),
	}
	greeting, err := client.reader.ReadString('\n')
	if err != nil {
		client.close()
		return nil, fmt.Errorf("IMAP 读取欢迎信息失败: %w", err)
	}
	if !strings.Contains(strings.ToUpper(greeting), "OK") {
		client.close()
		return nil, fmt.Errorf("IMAP 服务未就绪: %s", strings.TrimSpace(greeting))
	}
	return client, nil
}

func (c *rpaDesignerIMAPClient) login(ctx context.Context, account map[string]any) error {
	username := strings.TrimSpace(firstNonEmptyString(account["username"], account["email"], account["address"]))
	if username == "" {
		return fmt.Errorf("IMAP 登录需要邮箱账号")
	}
	if rpaDesignerIMAPAccountUsesOAuth(account) {
		token, err := rpaDesignerIMAPOAuthAccessToken(ctx, account)
		if err != nil {
			return err
		}
		payload := base64.StdEncoding.EncodeToString([]byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01"))
		if _, err := c.command("AUTHENTICATE XOAUTH2 " + payload); err != nil {
			return fmt.Errorf("IMAP OAuth2 登录失败: %w", err)
		}
		return nil
	}
	password := strings.TrimSpace(firstNonEmptyString(account["appPassword"], account["password"], account["pass"]))
	if password == "" {
		return fmt.Errorf("IMAP 登录需要邮箱账号和密码/App Password")
	}
	_, err := c.command("LOGIN " + rpaDesignerIMAPQuote(username) + " " + rpaDesignerIMAPQuote(password))
	return err
}

func rpaDesignerIMAPAccountUsesOAuth(account map[string]any) bool {
	return strings.TrimSpace(firstNonEmptyString(
		account["imapAccessToken"],
		account["oauthAccessToken"],
		account["imapRefreshToken"],
		account["oauthRefreshToken"],
		account["refreshToken"],
		account["graphRefreshToken"],
		account["outlookRefreshToken"],
	)) != ""
}

func rpaDesignerIMAPOAuthAccessToken(ctx context.Context, account map[string]any) (string, error) {
	if token := strings.TrimSpace(firstNonEmptyString(account["imapAccessToken"], account["oauthAccessToken"])); token != "" {
		return token, nil
	}
	refreshToken := strings.TrimSpace(firstNonEmptyString(
		account["imapRefreshToken"],
		account["oauthRefreshToken"],
		account["refreshToken"],
		account["graphRefreshToken"],
		account["outlookRefreshToken"],
	))
	clientID := strings.TrimSpace(firstNonEmptyString(
		account["imapClientId"],
		account["oauthClientId"],
		account["clientId"],
		account["graphClientId"],
		account["outlookClientId"],
	))
	if refreshToken == "" || clientID == "" {
		return "", fmt.Errorf("IMAP OAuth2 需要 refresh_token + client_id")
	}
	tenantID := strings.TrimSpace(firstNonEmptyString(account["imapTenantId"], account["oauthTenantId"], account["tenantId"], "common"))
	tokenURL := strings.TrimSpace(firstNonEmptyString(account["imapTokenUrl"], account["oauthTokenUrl"], account["tokenUrl"], account["graphTokenUrl"], account["outlookTokenUrl"]))
	if tokenURL == "" {
		tokenURL = "https://login.microsoftonline.com/" + url.PathEscape(tenantID) + "/oauth2/v2.0/token"
	}
	scope := strings.TrimSpace(firstNonEmptyString(account["imapScope"], account["oauthScope"]))
	scopes := []string{scope}
	if scope != "" {
		scopes = append(scopes, "")
	}
	return rpaDesignerOAuthRefreshAccessToken(
		ctx,
		"IMAP OAuth2",
		account,
		tokenURL,
		clientID,
		strings.TrimSpace(firstNonEmptyString(account["imapClientSecret"], account["oauthClientSecret"], account["clientSecret"])),
		refreshToken,
		scopes,
	)
}

func (c *rpaDesignerIMAPClient) command(command string) ([]string, error) {
	if c == nil || c.conn == nil {
		return nil, fmt.Errorf("IMAP 客户端未初始化")
	}
	c.tag++
	tag := fmt.Sprintf("A%04d", c.tag)
	if _, err := c.writer.WriteString(tag + " " + command + "\r\n"); err != nil {
		return nil, err
	}
	if err := c.writer.Flush(); err != nil {
		return nil, err
	}
	lines, err := c.readUntilTag(tag)
	if err != nil {
		return lines, err
	}
	final := ""
	if len(lines) > 0 {
		final = strings.TrimSpace(lines[len(lines)-1])
	}
	if !strings.HasPrefix(strings.ToUpper(final), tag+" OK") {
		return lines, fmt.Errorf("IMAP 命令失败: %s", final)
	}
	return lines, nil
}

func (c *rpaDesignerIMAPClient) readUntilTag(tag string) ([]string, error) {
	lines := []string{}
	literalPattern := regexp.MustCompile(`\{(\d+)\}\s*$`)
	for {
		line, err := c.reader.ReadString('\n')
		if err != nil {
			return lines, err
		}
		trimmed := strings.TrimRight(line, "\r\n")
		lines = append(lines, trimmed)
		if match := literalPattern.FindStringSubmatch(trimmed); len(match) == 2 {
			size, _ := strconv.Atoi(match[1])
			if size > 0 && size <= 10<<20 {
				buf := make([]byte, size)
				if _, err := io.ReadFull(c.reader, buf); err != nil {
					return lines, err
				}
				lines = append(lines, string(buf))
			}
		}
		if strings.HasPrefix(trimmed, tag+" ") {
			return lines, nil
		}
	}
}

func (c *rpaDesignerIMAPClient) close() {
	if c != nil && c.conn != nil {
		_ = c.conn.Close()
	}
}

func rpaDesignerIMAPQuote(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}

func rpaDesignerIMAPSearchUIDs(lines []string) []string {
	out := []string{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)
		if !strings.HasPrefix(upper, "* SEARCH") {
			continue
		}
		for _, item := range strings.Fields(trimmed)[2:] {
			if _, err := strconv.ParseInt(item, 10, 64); err == nil {
				out = append(out, item)
			}
		}
	}
	return out
}

func rpaDesignerRunWaitConnections(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state := rpaDesignerWaitConnectionState(runCtx)
	nodeID := strings.TrimSpace(node.ID)
	if nodeID == "" {
		nodeID = strings.TrimSpace(rpaDesignerConfigString(node.Config, "id", "wait-connections"))
	}
	specificFlow := rpaDesignerConfigBool(node.Config, "specificFlow", false)
	flowBlockID := strings.TrimSpace(rpaDesignerConfigString(node.Config, "flowBlockId", ""))
	matched := !specificFlow || (flowBlockID != "" && flowBlockID == strings.TrimSpace(runCtx.LastNodeID))

	entry := map[string]interface{}{}
	if previous, ok := state[nodeID].(map[string]interface{}); ok {
		entry = previous
	}
	arrivals := []interface{}{}
	if existing, ok := entry["arrivals"].([]interface{}); ok {
		arrivals = existing
	}
	arrival := map[string]interface{}{
		"arrivedAt":  time.Now().Format(time.RFC3339Nano),
		"fromNodeID": strings.TrimSpace(runCtx.LastNodeID),
		"matched":    matched,
	}
	arrivals = append(arrivals, arrival)
	entry["arrivals"] = arrivals
	entry["arrivedAt"] = arrival["arrivedAt"]
	entry["specificFlow"] = specificFlow
	entry["flowBlockId"] = flowBlockID
	entry["matched"] = matched
	state[nodeID] = entry
	runCtx.Variables["__waitConnections"] = state

	output := map[string]interface{}{
		"ok":                          true,
		"nodeId":                      nodeID,
		"timeout":                     rpaDesignerConfigInt(node.Config, "timeout", 10000),
		"specificFlow":                specificFlow,
		"matched":                     matched,
		"arrivedFlows":                arrivals,
		"designerSingleWorkerBarrier": true,
		"variable:__waitConnections":  state,
	}
	if specificFlow {
		output["expectedFlows"] = []string{flowBlockID}
		output["fromNodeID"] = arrival["fromNodeID"]
		if matched {
			output["message"] = fmt.Sprintf("已到达指定分支（来自 %s），继续执行", arrival["fromNodeID"])
		} else {
			output["message"] = fmt.Sprintf("到达节点来自 %s，未命中指定分支 %s", arrival["fromNodeID"], flowBlockID)
		}
	} else {
		output["message"] = fmt.Sprintf("已记录连接到达（第 %d 次）；多分支并行等待将在真实并发 runner 阶段提供", len(arrivals))
	}
	return output, nil
}

func (a *App) rpaDesignerRunNotification(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	title := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(rpaDesignerConfigString(config, "title", "通知"), runCtx))
	message := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(rpaDesignerConfigString(config, "message", ""), runCtx))
	notification := map[string]interface{}{
		"runId":      strings.TrimSpace(runCtx.RunID),
		"workflowId": strings.TrimSpace(runCtx.WorkflowID),
		"title":      title,
		"message":    message,
		"iconUrl":    rpaDesignerConfigString(config, "iconUrl", ""),
		"imageUrl":   rpaDesignerConfigString(config, "imageUrl", ""),
		"createdAt":  time.Now().Format(time.RFC3339Nano),
	}
	items := rpaDesignerNotificationList(runCtx)
	items = append(items, notification)
	runCtx.Variables["__notifications"] = items
	a.emitRpaDesignerNotification(notification)
	return map[string]interface{}{
		"ok":                       true,
		"notification":             notification,
		"systemNotification":       true,
		"variable:__notifications": items,
		"message":                  "Designer 已记录通知并触发系统通知",
	}, nil
}

func (a *App) emitRpaDesignerNotification(notification map[string]interface{}) {
	if a == nil || len(notification) == 0 {
		return
	}
	resultJSON, err := json.Marshal(notification)
	if err != nil {
		return
	}
	a.emitProtoEvent(protoipc.EventRpaDesignerNotification, protoipc.EncodeRpaDesignerJSONResponse(protoipc.RpaDesignerJSONResponse{ResultJSON: string(resultJSON)}))
}

// rpaDesignerPendingParameterPrompts 保存等待前端用户输入的参数提醒。
// parameter-prompt 节点发射交互事件后在 channel 上等待，前端通过
// RpaDesignerParameterPromptResolve 提交取值；超时或无参数时回落默认值，
// 保证运行永不被交互阻塞卡死。
var rpaDesignerPendingParameterPrompts = struct {
	mu      sync.Mutex
	pending map[string]chan map[string]interface{}
}{pending: make(map[string]chan map[string]interface{})}

type rpaDesignerParameterPromptField struct {
	Name         string
	Label        string
	DefaultValue string
}

type RpaDesignerParameterPromptResolveInput struct {
	RunID      string `json:"runId"`
	PromptID   string `json:"promptId"`
	ValuesJSON string `json:"valuesJson"`
}

func (a *App) RpaDesignerParameterPromptResolve(input RpaDesignerParameterPromptResolveInput) error {
	promptID := strings.TrimSpace(input.PromptID)
	if promptID == "" {
		return fmt.Errorf("缺少参数提醒 ID")
	}
	rpaDesignerPendingParameterPrompts.mu.Lock()
	ch, ok := rpaDesignerPendingParameterPrompts.pending[promptID]
	rpaDesignerPendingParameterPrompts.mu.Unlock()
	if !ok {
		return fmt.Errorf("参数提醒不存在或已结束: %s", promptID)
	}
	values := map[string]interface{}{}
	if strings.TrimSpace(input.ValuesJSON) != "" {
		if err := json.Unmarshal([]byte(input.ValuesJSON), &values); err != nil {
			return fmt.Errorf("参数取值解析失败: %w", err)
		}
	}
	select {
	case ch <- values:
		return nil
	default:
		return fmt.Errorf("参数提醒已被处理: %s", promptID)
	}
}

func (a *App) rpaDesignerRunParameterPrompt(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parameters := rpaDesignerMapList(config["parameters"])
	fields := make([]rpaDesignerParameterPromptField, 0, len(parameters))
	for _, parameter := range parameters {
		name := strings.TrimSpace(firstNonEmptyString(parameter["name"], parameter["variableName"], parameter["key"], parameter["id"]))
		if name == "" {
			continue
		}
		fields = append(fields, rpaDesignerParameterPromptField{
			Name:         name,
			Label:        strings.TrimSpace(firstNonEmptyString(parameter["label"], parameter["title"], name)),
			DefaultValue: stringFromAny(rpaDesignerRenderConditionTemplate(rpaDesignerFirstConfiguredValue(parameter["defaultValue"], parameter["value"]), runCtx)),
		})
	}

	timeoutMS := rpaDesignerConfigInt(config, "timeout", 60000)
	if timeoutMS <= 0 {
		timeoutMS = 60000
	}
	mode := "default-values"
	userValues := map[string]interface{}{}
	if len(fields) > 0 {
		promptID := fmt.Sprintf("param-prompt-%s-%d", strings.TrimSpace(runCtx.RunID), time.Now().UnixNano())
		ch := make(chan map[string]interface{}, 1)
		rpaDesignerPendingParameterPrompts.mu.Lock()
		rpaDesignerPendingParameterPrompts.pending[promptID] = ch
		rpaDesignerPendingParameterPrompts.mu.Unlock()
		unregister := func() {
			rpaDesignerPendingParameterPrompts.mu.Lock()
			delete(rpaDesignerPendingParameterPrompts.pending, promptID)
			rpaDesignerPendingParameterPrompts.mu.Unlock()
		}

		a.emitRpaDesignerParameterPrompt(runCtx.RunID, promptID, timeoutMS, fields)
		select {
		case received := <-ch:
			mode = "interactive"
			userValues = received
			unregister()
		case <-time.After(time.Duration(timeoutMS) * time.Millisecond):
			mode = "default-values-timeout"
			unregister()
		case <-ctx.Done():
			unregister()
			return nil, ctx.Err()
		}
	}

	assigned := map[string]interface{}{}
	for _, field := range fields {
		rawValue := field.DefaultValue
		if value, ok := userValues[field.Name]; ok && strings.TrimSpace(stringFromAny(value)) != "" {
			rawValue = strings.TrimSpace(stringFromAny(value))
		}
		assignedValue := any(rawValue)
		if parsed, err := rpaDesignerTypedConditionValue(rawValue); err == nil {
			assignedValue = parsed
		}
		assigned[field.Name] = assignedValue
		runCtx.Variables[field.Name] = assignedValue
	}
	output := map[string]interface{}{
		"ok":         true,
		"mode":       mode,
		"timeout":    timeoutMS,
		"parameters": assigned,
	}
	switch mode {
	case "interactive":
		output["message"] = fmt.Sprintf("已接收用户输入的 %d 个参数", len(assigned))
	case "default-values-timeout":
		output["message"] = fmt.Sprintf("等待参数输入超时（%dms），已使用默认值写入变量", timeoutMS)
	default:
		output["message"] = "节点未配置参数，已使用默认值写入变量"
	}
	for key, value := range assigned {
		output["variable:"+key] = value
	}
	return output, nil
}

func (a *App) emitRpaDesignerParameterPrompt(runID string, promptID string, timeoutMS int, fields []rpaDesignerParameterPromptField) {
	if a == nil || len(fields) == 0 {
		return
	}
	fieldPayloads := make([]map[string]interface{}, 0, len(fields))
	for _, field := range fields {
		fieldPayloads = append(fieldPayloads, map[string]interface{}{
			"name":    field.Name,
			"label":   field.Label,
			"default": field.DefaultValue,
		})
	}
	payload := map[string]interface{}{
		"runId":     strings.TrimSpace(runID),
		"promptId":  promptID,
		"timeoutMs": timeoutMS,
		"fields":    fieldPayloads,
	}
	resultJSON, err := json.Marshal(payload)
	if err != nil {
		return
	}
	a.emitProtoEvent(protoipc.EventRpaDesignerParameterPrompt, protoipc.EncodeRpaDesignerJSONResponse(protoipc.RpaDesignerJSONResponse{ResultJSON: string(resultJSON)}))
}

// rpaDesignerCancelOtherRuns 取消当前运行之外的活动 Designer 运行。
// targets 为空表示取消全部其他运行；非空时仅取消 WorkflowID 命中目标的运行。
// 返回被取消的运行 ID 列表（按 ID 排序）。
func (a *App) rpaDesignerCancelOtherRuns(currentRunID string, targets []string) []string {
	if a == nil {
		return nil
	}
	rpaDesignerActiveRuns.mu.Lock()
	defer rpaDesignerActiveRuns.mu.Unlock()
	stopped := []string{}
	for runID, run := range rpaDesignerActiveRuns.runs {
		if runID == currentRunID || run.Cancel == nil {
			continue
		}
		if len(targets) > 0 && !slices.Contains(targets, run.WorkflowID) {
			continue
		}
		run.Cancel()
		stopped = append(stopped, runID)
	}
	sort.Strings(stopped)
	return stopped
}

func (a *App) rpaDesignerRunWorkflowState(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	action := strings.TrimSpace(rpaDesignerConfigString(config, "type", rpaDesignerConfigString(config, "action", "stop-current")))
	if action == "" {
		action = "stop-current"
	}
	output := map[string]interface{}{
		"ok":     true,
		"state":  action,
		"action": action,
	}
	switch action {
	case "stop-current":
		output["stopWorkflow"] = true
		if rpaDesignerConfigBool(config, "throwError", false) {
			message := strings.TrimSpace(rpaDesignerConfigString(config, "errorMessage", "Workflow stopped manually"))
			output["ok"] = false
			output["error"] = message
			return output, fmt.Errorf("%s", message)
		}
	case "stop-all":
		stopped := a.rpaDesignerCancelOtherRuns(runCtx.RunID, nil)
		output["stoppedOtherRuns"] = stopped
		if !rpaDesignerConfigBool(config, "exceptCurrent", false) {
			output["stopWorkflow"] = true
		}
		if len(stopped) > 0 {
			output["message"] = fmt.Sprintf("已停止 %d 个其他运行中的工作流", len(stopped))
		} else {
			output["message"] = "没有需要停止的其他运行"
		}
	case "stop-specific":
		targets := rpaDesignerStringSliceFromAny(config["workflowsToStop"])
		output["workflowsToStop"] = targets
		stopped := a.rpaDesignerCancelOtherRuns(runCtx.RunID, targets)
		output["stoppedRuns"] = stopped
		if rpaDesignerCallStackContains(targets, runCtx.WorkflowID) {
			output["stopWorkflow"] = true
		}
		if len(stopped) > 0 {
			output["message"] = fmt.Sprintf("已停止 %d 个匹配目标的工作流运行", len(stopped))
		} else {
			output["message"] = "没有匹配目标的活动运行"
		}
	default:
		output["message"] = "未知工作流状态动作，已作为普通成功节点处理"
	}
	return output, nil
}

func (a *App) rpaDesignerRunActiveTab(session *rpaDesignerTargetSession) (map[string]interface{}, error) {
	next, err := a.ensureRpaDesignerInjectableTarget(*session)
	if err != nil {
		return nil, err
	}
	*session = next
	if err := activateWindowSyncTarget(session.DebugPort, session.Target); err != nil {
		return nil, err
	}
	return map[string]interface{}{"ok": true, "targetId": session.Target.Id, "url": session.Target.Url}, nil
}

func (a *App) rpaDesignerRunNewTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	rawURL := rpaDesignerConfigString(config, "url", "about:blank")
	targetURL := normalizeRpaDesignerURL(rawURL)
	if targetURL == "about:blank" && strings.TrimSpace(rawURL) == "" {
		targetURL = "about:blank"
	}
	target, err := createWindowSyncTarget(session.DebugPort, targetURL)
	if err != nil {
		return nil, err
	}
	if rpaDesignerConfigBool(config, "active", true) {
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return nil, err
		}
	}
	session.Target = target
	session.TargetURL = targetURL
	storeRpaDesignerSession(*session)
	waited := false
	if rpaDesignerConfigBool(config, "waitTabLoaded", false) {
		waited = true
		if err := rpaDesignerWaitForTargetPageReady(ctx, session.DebugPort, target, rpaDesignerTabLoadTimeout(config)); err != nil {
			return map[string]interface{}{"ok": false, "targetId": target.Id, "url": target.Url, "waitTabLoaded": true, "error": err.Error()}, err
		}
		if refreshed, refreshErr := rpaDesignerTargetByID(session.DebugPort, target.Id, targetURL); refreshErr == nil {
			target = refreshed
			session.Target = refreshed
			session.TargetURL = refreshed.Url
			storeRpaDesignerSession(*session)
		}
	}
	return map[string]interface{}{"ok": true, "targetId": target.Id, "url": target.Url, "title": target.Title, "waitTabLoaded": waited}, nil
}

func (a *App) rpaDesignerRunSwitchTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("没有可切换的标签页")
	}
	activeIndex, activeTarget := activeWindowSyncTarget(targets)
	target, targetIndex, err := rpaDesignerFindTabTarget(targets, activeIndex, config, runCtx)
	if err != nil {
		return nil, err
	}
	created := false
	if strings.TrimSpace(target.Id) == "" && rpaDesignerConfigBool(config, "createIfNoMatch", false) {
		rawURL := firstNonEmptyString(config["url"], config["matchPattern"])
		targetURL := normalizeRpaDesignerURL(rawURL)
		target, err = createWindowSyncTarget(session.DebugPort, targetURL)
		if err != nil {
			return nil, err
		}
		created = true
		targets, _ = pageWebSocketTargets(session.DebugPort)
		for index, item := range targets {
			if item.Id == target.Id {
				targetIndex = index
				break
			}
		}
	}
	if strings.TrimSpace(target.Id) == "" {
		return nil, fmt.Errorf("未找到匹配的标签页")
	}
	waited := false
	if rpaDesignerConfigBool(config, "waitTabLoaded", false) {
		waited = true
		waitErr := error(nil)
		if rpaDesignerSwitchTabUseInteractiveReady(config) {
			waitErr = rpaDesignerWaitForTargetPageInteractive(ctx, session.DebugPort, target, clampInt(rpaDesignerTabLoadTimeout(config), 800, 5000))
		} else {
			waitErr = rpaDesignerWaitForTargetPageReady(ctx, session.DebugPort, target, rpaDesignerTabLoadTimeout(config))
		}
		if waitErr != nil {
			return map[string]interface{}{"ok": false, "targetId": target.Id, "url": target.Url, "created": created, "waitTabLoaded": true, "error": waitErr.Error()}, waitErr
		}
		if refreshed, refreshErr := rpaDesignerTargetByID(session.DebugPort, target.Id, target.Url); refreshErr == nil {
			target = refreshed
		}
	}
	activate := rpaDesignerConfigBool(config, "activeTab", true)
	if activate {
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return nil, err
		}
		session.Target = target
		session.TargetURL = target.Url
		storeRpaDesignerSession(*session)
	}
	return map[string]interface{}{
		"ok":               true,
		"targetId":         target.Id,
		"targetIndex":      targetIndex,
		"url":              target.Url,
		"title":            target.Title,
		"created":          created,
		"active":           activate,
		"waitTabLoaded":    waited,
		"previousTargetId": activeTarget.Id,
	}, nil
}

func (a *App) rpaDesignerRunNewWindow(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawURL := rpaDesignerConfigString(config, "url", "about:blank")
	targetURL := normalizeRpaDesignerURL(rawURL)
	if strings.TrimSpace(rawURL) == "" {
		targetURL = "about:blank"
	}
	params := map[string]any{
		"url":       targetURL,
		"newWindow": true,
	}
	if left := rpaDesignerConfigInt(config, "left", 0); left > 0 {
		params["left"] = left
	}
	if top := rpaDesignerConfigInt(config, "top", 0); top > 0 {
		params["top"] = top
	}
	if width := rpaDesignerConfigInt(config, "width", 0); width > 0 {
		params["width"] = width
	}
	if height := rpaDesignerConfigInt(config, "height", 0); height > 0 {
		params["height"] = height
	}
	windowState := strings.TrimSpace(rpaDesignerConfigString(config, "windowState", "normal"))
	if windowState != "" && windowState != "normal" {
		params["windowState"] = windowState
	}
	var browserContextID string
	if rpaDesignerConfigBool(config, "incognito", false) {
		contextResult, err := cdpBrowserCallResult(session.DebugPort, "Target.createBrowserContext", map[string]any{"disposeOnDetach": false})
		if err != nil {
			return nil, err
		}
		browserContextID = stringFromAny(contextResult["browserContextId"])
		if browserContextID != "" {
			params["browserContextId"] = browserContextID
		}
	}
	created, err := cdpBrowserCallResult(session.DebugPort, "Target.createTarget", params)
	if err != nil {
		return nil, err
	}
	invalidatePageWebSocketTargets(session.DebugPort)
	targetID := stringFromAny(created["targetId"])
	target, err := rpaDesignerTargetByID(session.DebugPort, targetID, targetURL)
	if err != nil {
		return nil, err
	}
	if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
		return nil, err
	}
	session.Target = target
	session.TargetURL = target.Url
	storeRpaDesignerSession(*session)
	waited := false
	if rpaDesignerConfigBool(config, "waitTabLoaded", false) {
		waited = true
		if err := rpaDesignerWaitForTargetPageReady(ctx, session.DebugPort, target, rpaDesignerTabLoadTimeout(config)); err != nil {
			return map[string]interface{}{"ok": false, "targetId": target.Id, "url": target.Url, "newWindow": true, "waitTabLoaded": true, "error": err.Error()}, err
		}
		if refreshed, refreshErr := rpaDesignerTargetByID(session.DebugPort, target.Id, targetURL); refreshErr == nil {
			target = refreshed
			session.Target = refreshed
			session.TargetURL = refreshed.Url
			storeRpaDesignerSession(*session)
		}
	}
	return map[string]interface{}{
		"ok":               true,
		"targetId":         target.Id,
		"url":              target.Url,
		"title":            target.Title,
		"newWindow":        true,
		"waitTabLoaded":    waited,
		"windowState":      windowState,
		"incognito":        rpaDesignerConfigBool(config, "incognito", false),
		"browserContextId": browserContextID,
	}, nil
}

func (a *App) rpaDesignerRunReloadTab(ctx context.Context, session *rpaDesignerTargetSession) (map[string]interface{}, error) {
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.reload", map[string]any{"ignoreCache": false}); err != nil {
		return nil, err
	}
	a.revokeRpaAssistantGroundingTarget(session.ProfileID, session.Target.Id)
	if err := rpaDesignerWaitForTargetPageReady(ctx, session.DebugPort, session.Target, 15000); err != nil {
		return map[string]interface{}{"ok": false, "url": session.Target.Url, "waitTabLoaded": true, "error": err.Error()}, err
	}
	return map[string]interface{}{"ok": true, "url": session.Target.Url, "waitTabLoaded": true}, nil
}

func (a *App) rpaDesignerRunHistoryStep(ctx context.Context, session *rpaDesignerTargetSession, delta int) (map[string]interface{}, error) {
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.getNavigationHistory", nil)
	if err != nil {
		return nil, err
	}
	currentIndex := intFromAny(result["currentIndex"])
	entries, _ := result["entries"].([]any)
	nextIndex := currentIndex + delta
	if nextIndex < 0 || nextIndex >= len(entries) {
		return nil, fmt.Errorf("没有可用的浏览历史")
	}
	entry, _ := entries[nextIndex].(map[string]any)
	entryID := intFromAny(entry["id"])
	if entryID == 0 {
		return nil, fmt.Errorf("浏览历史 entry id 无效")
	}
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.navigateToHistoryEntry", map[string]any{"entryId": entryID}); err != nil {
		return nil, err
	}
	a.revokeRpaAssistantGroundingTarget(session.ProfileID, session.Target.Id)
	if err := rpaDesignerWaitForTargetPageReady(ctx, session.DebugPort, session.Target, 15000); err != nil {
		return map[string]interface{}{"ok": false, "entryId": entryID, "url": stringFromAny(entry["url"]), "waitTabLoaded": true, "error": err.Error()}, err
	}
	return map[string]interface{}{"ok": true, "entryId": entryID, "url": stringFromAny(entry["url"]), "waitTabLoaded": true}, nil
}

func (a *App) rpaDesignerRunCloseTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	closeType := strings.TrimSpace(strings.ToLower(rpaDesignerConfigString(config, "closeType", "tab")))
	if closeType == "instance" {
		return a.rpaDesignerRunCloseInstance(ctx, session)
	}
	if closeType != "window" {
		closeType = "tab"
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("没有可关闭的标签页或窗口")
	}
	closeTarget := strings.TrimSpace(rpaDesignerConfigString(config, "closeTarget", ""))
	toClose := []windowSyncTarget{}
	windowIDs := []int{}
	if closeType == "window" && rpaDesignerConfigBool(config, "allWindows", false) {
		toClose = append(toClose, targets...)
		seenWindowIDs := map[int]struct{}{}
		for _, target := range targets {
			windowID, windowErr := rpaDesignerWindowIDForTarget(session.DebugPort, target.Id)
			if windowErr != nil {
				continue
			}
			if _, seen := seenWindowIDs[windowID]; seen {
				continue
			}
			seenWindowIDs[windowID] = struct{}{}
			windowIDs = append(windowIDs, windowID)
		}
	} else if closeType == "window" {
		current, _, ok := rpaDesignerFindTargetByIDOrURL(targets, session.Target.Id, session.Target.Url, "")
		if !ok {
			_, current = activeWindowSyncTarget(targets)
		}
		if strings.TrimSpace(current.Id) == "" {
			return nil, fmt.Errorf("未找到当前浏览器窗口的活动标签页")
		}
		windowID, windowErr := rpaDesignerWindowIDForTarget(session.DebugPort, current.Id)
		if windowErr != nil {
			return nil, windowErr
		}
		windowIDs = append(windowIDs, windowID)
		for _, target := range targets {
			targetWindowID, targetWindowErr := rpaDesignerWindowIDForTarget(session.DebugPort, target.Id)
			if targetWindowErr != nil {
				return nil, targetWindowErr
			}
			if targetWindowID == windowID {
				toClose = append(toClose, target)
			}
		}
	} else if closeTarget == "last-detail-target" {
		targetID := rpaDesignerLastOutputString(runCtx, "detailTargetId", "targetId")
		targetURL := rpaDesignerLastOutputString(runCtx, "detailUrl", "href", "url")
		if nested := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "detailTargetId", "targetId"); targetID == "" {
			targetID = nested
		}
		if nested := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "detailUrl", "href", "normalizedUrl"); targetURL == "" {
			targetURL = nested
		}
		if target, _, ok := rpaDesignerFindTargetByIDOrURL(targets, targetID, targetURL, ""); ok {
			toClose = append(toClose, target)
		}
	} else if closeTarget == "url-match" {
		pattern := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
		if pattern == "" {
			return nil, fmt.Errorf("按 URL 匹配关闭标签页时必须填写 URL 匹配规则")
		}
		for _, target := range targets {
			if rpaDesignerURLMatchesFilter(target.Url, pattern) {
				toClose = append(toClose, target)
			}
		}
	} else if closeTarget == "active-tab" || (closeTarget == "" && rpaDesignerConfigBool(config, "activeTab", true)) {
		current, _, ok := rpaDesignerFindTargetByIDOrURL(targets, session.Target.Id, session.Target.Url, "")
		if !ok {
			_, current = activeWindowSyncTarget(targets)
		}
		if strings.TrimSpace(current.Id) == "" {
			return nil, fmt.Errorf("未找到当前活动标签页")
		}
		toClose = append(toClose, current)
	} else {
		pattern := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
		if pattern == "" {
			return nil, fmt.Errorf("关闭非活动标签页时必须填写 URL 匹配规则")
		}
		for _, target := range targets {
			if rpaDesignerURLMatchesFilter(target.Url, pattern) {
				toClose = append(toClose, target)
			}
		}
	}
	if len(toClose) == 0 {
		return nil, fmt.Errorf("未找到需要关闭的目标")
	}
	replacementTarget := windowSyncTarget{}
	if len(toClose) >= len(targets) {
		if closeType == "window" {
			replacementTarget, err = rpaDesignerCreateReplacementWindow(session.DebugPort)
		} else {
			replacementTarget, err = createWindowSyncTarget(session.DebugPort, "about:blank")
		}
		if err != nil {
			return nil, fmt.Errorf("关闭前创建替代页面失败: %w", err)
		}
	}
	closedIDs := make([]string, 0, len(toClose))
	for _, target := range toClose {
		if strings.TrimSpace(target.Id) == "" {
			continue
		}
		if err := closeWindowSyncTarget(session.DebugPort, target.Id); err != nil {
			return nil, err
		}
		if err := rpaDesignerWaitForTargetClosed(ctx, session.DebugPort, target.Id, 3*time.Second); err != nil {
			return nil, err
		}
		a.revokeRpaAssistantGroundingTarget(session.ProfileID, target.Id)
		closedIDs = append(closedIDs, target.Id)
	}
	activatedTarget := windowSyncTarget{}
	activateAfterClose := strings.TrimSpace(rpaDesignerConfigString(config, "activateAfterClose", "auto"))
	if activateAfterClose == "source-target" {
		targetsAfterClose, _ := pageWebSocketTargets(session.DebugPort)
		sourceTargetID := rpaDesignerLastOutputString(runCtx, "sourceTargetId")
		sourceTargetURL := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "sourceUrl", "sourceTargetUrl")
		if source, _, ok := rpaDesignerFindTargetByIDOrURL(targetsAfterClose, sourceTargetID, sourceTargetURL, ""); ok {
			if err := activateWindowSyncTarget(session.DebugPort, source); err == nil {
				activatedTarget = source
				session.Target = source
				session.TargetURL = source.Url
				storeRpaDesignerSession(*session)
			}
		}
	}
	if strings.TrimSpace(activatedTarget.Id) == "" && strings.TrimSpace(replacementTarget.Id) != "" {
		if err := activateWindowSyncTarget(session.DebugPort, replacementTarget); err == nil {
			activatedTarget = replacementTarget
			session.Target = replacementTarget
			session.TargetURL = replacementTarget.Url
			storeRpaDesignerSession(*session)
		}
	}
	if strings.TrimSpace(activatedTarget.Id) == "" {
		next, nextErr := a.ensureRpaDesignerInjectableTarget(*session)
		if nextErr == nil {
			*session = next
			activatedTarget = next.Target
		}
	}
	output := map[string]interface{}{
		"ok":        true,
		"closeType": closeType,
		"closed":    len(closedIDs),
		"targetIds": closedIDs,
		"nextUrl":   session.Target.Url,
	}
	if len(windowIDs) > 0 {
		output["windowIds"] = windowIDs
	}
	if strings.TrimSpace(replacementTarget.Id) != "" {
		output["replacementTargetId"] = replacementTarget.Id
	}
	if strings.TrimSpace(activatedTarget.Id) != "" {
		output["activatedTargetId"] = activatedTarget.Id
		output["activatedUrl"] = activatedTarget.Url
	}
	return output, nil
}

func (a *App) rpaDesignerRunCloseInstance(ctx context.Context, session *rpaDesignerTargetSession) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	profileID := strings.TrimSpace(session.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("当前工作流没有绑定可关闭的浏览器实例")
	}

	// Closing the bound instance is terminal for this run: clean Designer-owned
	// browser hooks first, then reuse the instance list's graceful stop path.
	rpaDesignerSelectorStopTargets(session)
	if session.RecorderActive {
		rpaDesignerRecorderRemoveTargetScripts(session)
	}
	_ = rpaDesignerRecorderDownloadMonitorStop(profileID)
	profile, err := a.BrowserInstanceStop(profileID)
	if err != nil {
		return nil, fmt.Errorf("关闭运行实例失败: %w", err)
	}
	rpaDesignerSessions.mu.Lock()
	delete(rpaDesignerSessions.sessions, profileID)
	rpaDesignerSessions.mu.Unlock()
	profileName := strings.TrimSpace(session.ProfileName)
	if profile != nil && strings.TrimSpace(profile.ProfileName) != "" {
		profileName = strings.TrimSpace(profile.ProfileName)
	}
	*session = rpaDesignerTargetSession{ProfileID: profileID, ProfileName: profileName}
	return map[string]interface{}{
		"ok":             true,
		"closeType":      "instance",
		"instanceClosed": true,
		"profileId":      profileID,
		"profileName":    profileName,
		"stopWorkflow":   true,
	}, nil
}

func rpaDesignerWindowIDForTarget(debugPort int, targetID string) (int, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return 0, fmt.Errorf("缺少用于定位浏览器窗口的 target id")
	}
	windowInfo, err := cdpBrowserCallResult(debugPort, "Browser.getWindowForTarget", map[string]any{"targetId": targetID})
	if err != nil {
		return 0, fmt.Errorf("获取 target 所属浏览器窗口失败: %w", err)
	}
	windowID, ok := numericResult(windowInfo["windowId"])
	if !ok || windowID <= 0 {
		return 0, fmt.Errorf("target %s 没有有效的浏览器 windowId", targetID)
	}
	return windowID, nil
}

func rpaDesignerCreateReplacementWindow(debugPort int) (windowSyncTarget, error) {
	created, err := cdpBrowserCallResult(debugPort, "Target.createTarget", map[string]any{
		"url":       "about:blank",
		"newWindow": true,
	})
	if err != nil {
		return windowSyncTarget{}, err
	}
	invalidatePageWebSocketTargets(debugPort)
	targetID := strings.TrimSpace(stringFromAny(created["targetId"]))
	if targetID == "" {
		return windowSyncTarget{}, fmt.Errorf("CDP 未返回替代窗口 target id")
	}
	return rpaDesignerTargetByID(debugPort, targetID, "about:blank")
}

func rpaDesignerWaitForTargetClosed(ctx context.Context, debugPort int, targetID string, timeout time.Duration) error {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return fmt.Errorf("缺少待确认关闭的 target id")
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		invalidatePageWebSocketTargets(debugPort)
		targets, err := pageWebSocketTargets(debugPort)
		if err == nil {
			found := false
			for _, target := range targets {
				if strings.EqualFold(strings.TrimSpace(target.Id), targetID) {
					found = true
					break
				}
			}
			if !found {
				return nil
			}
		} else if !canConnectDebugPort(debugPort, 200*time.Millisecond) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("关闭 target %s 超时，目标仍然存在", targetID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(80 * time.Millisecond):
		}
	}
}

func rpaDesignerRunTabURL(session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(() => ({ url: location.href, title: document.title || "" }))()`, false)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = output["url"]
	}
	return output, nil
}

func (a *App) rpaDesignerRunBrowserEvent(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	eventName := strings.TrimSpace(rpaDesignerConfigString(config, "eventName", "tab:loaded"))
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 10000)
	if timeoutMS <= 0 {
		timeoutMS = 10000
	}
	startTargets, _ := pageWebSocketTargets(session.DebugPort)
	startIDs := rpaDesignerTargetIDSet(startTargets)
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch eventName {
		case "tab:loaded":
			target, err := a.rpaDesignerBrowserEventLoadedTarget(ctx, session, config)
			if err == nil && strings.TrimSpace(target.Id) != "" {
				return map[string]interface{}{"ok": true, "eventName": eventName, "targetId": target.Id, "url": target.Url, "title": target.Title}, nil
			}
		case "tab:create", "window:create":
			targets, err := pageWebSocketTargets(session.DebugPort)
			if err == nil {
				for _, target := range targets {
					if startIDs[target.Id] {
						continue
					}
					filter := strings.TrimSpace(rpaDesignerConfigString(config, "tabUrl", ""))
					if filter != "" && !rpaDesignerURLMatchesFilter(target.Url, filter) && !rpaDesignerTextMatchesFilter(target.Url, filter) {
						continue
					}
					if rpaDesignerConfigBool(config, "setAsActiveTab", true) {
						_ = activateWindowSyncTarget(session.DebugPort, target)
						session.Target = target
						session.TargetURL = target.Url
						storeRpaDesignerSession(*session)
					}
					return map[string]interface{}{"ok": true, "eventName": eventName, "targetId": target.Id, "url": target.Url, "title": target.Title}, nil
				}
			}
		case "tab:close", "window:close":
			targets, err := pageWebSocketTargets(session.DebugPort)
			if err == nil && len(targets) < len(startTargets) {
				return map[string]interface{}{"ok": true, "eventName": eventName, "previousCount": len(startTargets), "currentCount": len(targets)}, nil
			}
			if err == nil {
				currentIDs := rpaDesignerTargetIDSet(targets)
				for id := range startIDs {
					if !currentIDs[id] {
						return map[string]interface{}{"ok": true, "eventName": eventName, "closedTargetId": id}, nil
					}
				}
			}
		default:
			return nil, fmt.Errorf("暂不支持的浏览器事件: %s", eventName)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等待浏览器事件超时: %s", eventName)
		}
		if err := rpaDesignerSleep(ctx, 200); err != nil {
			return nil, err
		}
	}
}

func (a *App) rpaDesignerBrowserEventLoadedTarget(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (windowSyncTarget, error) {
	if rpaDesignerConfigBool(config, "activeTabLoaded", true) {
		if err := rpaDesignerWaitForPageReady(ctx, session.Target.WebSocketURL, 250); err != nil {
			return windowSyncTarget{}, err
		}
		return session.Target, nil
	}
	pattern := strings.TrimSpace(rpaDesignerConfigString(config, "tabLoadedUrl", ""))
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return windowSyncTarget{}, err
	}
	for _, target := range targets {
		if pattern != "" && !rpaDesignerURLMatchesFilter(target.Url, pattern) {
			continue
		}
		if err := rpaDesignerWaitForPageReady(ctx, target.WebSocketURL, 250); err == nil {
			return target, nil
		}
	}
	return windowSyncTarget{}, fmt.Errorf("未找到已加载标签页")
}

func (a *App) rpaDesignerRunHandleDialog(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.enable", nil); err != nil {
		return nil, err
	}
	script := rpaDesignerHandleDialogExpression(config)
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, script, true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "处理对话框失败"))
	}
	output["mode"] = "override-js-dialogs"
	output["message"] = "已在当前页面和后续新文档中注册 JS 对话框处理器"
	return output, nil
}

func (a *App) rpaDesignerRunHandleDownload(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	saveMode := rpaDesignerSettingString(runCtx, "downloadSaveMode", "browser-default")
	if saveMode == "browser-default" {
		return map[string]interface{}{
			"ok":          true,
			"saveMode":    saveMode,
			"waited":      false,
			"saved":       false,
			"message":     "当前设置使用浏览器默认下载策略；如需等待文件、重命名或输出路径，请在 Designer 设置中选择工作流下载目录。",
			"browserMode": "default",
		}, nil
	}
	downloadDir, err := a.rpaDesignerDownloadDirForMode(runCtx, saveMode)
	if err != nil {
		return nil, err
	}
	before := rpaDesignerDownloadSnapshot(downloadDir)
	if _, err := cdpBrowserCallResult(session.DebugPort, "Browser.setDownloadBehavior", map[string]any{
		"behavior":      "allow",
		"downloadPath":  downloadDir,
		"eventsEnabled": true,
	}); err != nil {
		if _, pageErr := cdpCallWebSocket(session.Target.WebSocketURL, "Page.setDownloadBehavior", map[string]any{
			"behavior":     "allow",
			"downloadPath": downloadDir,
		}); pageErr != nil {
			return nil, err
		}
	}
	output := map[string]interface{}{
		"ok":          true,
		"saveMode":    saveMode,
		"downloadDir": downloadDir,
		"waited":      false,
		"saved":       false,
	}
	if !rpaDesignerConfigBool(config, "waitForDownload", true) {
		output["message"] = "已设置下载目录，未等待文件完成"
		return output, nil
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 20000)
	if timeoutMS <= 0 {
		timeoutMS = 20000
	}
	path, err := rpaDesignerWaitDownloadedFile(ctx, downloadDir, before, timeoutMS)
	if err != nil {
		return output, err
	}
	finalPath := path
	if filename := strings.TrimSpace(rpaDesignerConfigString(config, "filename", "")); filename != "" {
		renamed, renameErr := rpaDesignerRenameDownloadedFile(path, filename, rpaDesignerConfigString(config, "onConflict", "uniquify"))
		if renameErr != nil {
			return output, renameErr
		}
		finalPath = renamed
	}
	output["waited"] = true
	output["saved"] = true
	output["filePath"] = finalPath
	output["filename"] = filepath.Base(finalPath)
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = finalPath
	}
	return output, nil
}

func (a *App) rpaDesignerRunCookie(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cookieType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "get"))
	params, err := rpaDesignerCookieParams(session, config)
	if err != nil {
		return nil, err
	}
	switch cookieType {
	case "get":
		return rpaDesignerRunCookieGet(session, config, params)
	case "set":
		result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Network.setCookie", params)
		if err != nil {
			return nil, err
		}
		success := boolFromAny(result["success"])
		if !success {
			return map[string]interface{}{"ok": false, "params": params}, fmt.Errorf("Cookie 设置失败")
		}
		return map[string]interface{}{"ok": true, "action": "set", "params": params}, nil
	case "remove":
		if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Network.deleteCookies", params); err != nil {
			return nil, err
		}
		return map[string]interface{}{"ok": true, "action": "remove", "params": params}, nil
	default:
		return nil, fmt.Errorf("暂不支持的 Cookie 操作: %s", cookieType)
	}
}

const rpaDesignerTurnstileHostReadyExpression = `(() => {
  const visible = (el) => {
    if (!el || !el.getBoundingClientRect) return false;
    const rect = el.getBoundingClientRect();
    const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
    return rect.width > 0 && rect.height > 0 && (!style || (style.display !== 'none' && style.visibility !== 'hidden' && style.opacity !== '0'));
  };
  const hostForResponse = (input) => {
    if (!input || !input.parentElement) return null;
    let node = input.parentElement;
    let fallback = node;
    for (let depth = 0; node && depth < 4; depth += 1) {
      const tag = String(node.tagName || '').toLowerCase();
      if (tag === 'form' || tag === 'body' || tag === 'html') break;
      const rect = node.getBoundingClientRect ? node.getBoundingClientRect() : null;
      if (rect && rect.width >= 120 && rect.height >= 36 && visible(node)) return node;
      fallback = fallback || node;
      node = node.parentElement;
    }
    return fallback && visible(fallback) ? fallback : null;
  };
  const responses = Array.from(document.querySelectorAll('input[name="cf-turnstile-response"], input[id$="_response"]'));
  const visibleResponses = responses.map((input) => ({ input, host: hostForResponse(input) })).filter((item) => item.host);
  const pendingResponses = visibleResponses.filter((item) => !String(item.input.value || '').trim());
  if (pendingResponses.length > 0) return true;
  if (visibleResponses.length > 0) return false;
  return Array.from(document.querySelectorAll('iframe, frame')).some((frame) => {
    const src = String(frame.getAttribute && (frame.getAttribute('src') || frame.src) || '').toLowerCase();
    const id = String(frame.id || '').toLowerCase();
    return (src.includes('challenges.cloudflare.com') || id.includes('cf-chl-widget')) && visible(frame);
  });
})()`

func rpaDesignerWaitForTurnstileHost(ctx context.Context, debugPort int, target windowSyncTarget, configuredTimeoutMS int) error {
	timeoutMS := configuredTimeoutMS
	if timeoutMS < 15000 {
		timeoutMS = 15000
	}
	if timeoutMS > 60000 {
		timeoutMS = 60000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := rpaDesignerEvaluateValueOnTargetWithRetry(ctx, debugPort, target, rpaDesignerTurnstileHostReadyExpression, false, 750*time.Millisecond)
		if err == nil && boolFromAny(value) {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("等待 Cloudflare 验证组件出现失败：%w", lastErr)
			}
			return fmt.Errorf("等待 Cloudflare 验证组件出现超时，请确认当前页面已经显示验证框")
		}
		if err := rpaDesignerSleep(ctx, 120); err != nil {
			return err
		}
	}
}

// rpaDesignerCurrentRowClickTarget 解析「当前行点击」的目标元素：
// 取最近一次循环（loop-elements）写入的当前行 item，用其 selector 作为点击目标。
// 返回循环信息与改写后的点击配置。
func rpaDesignerCurrentRowClickTarget(runCtx *rpaDesignerRunContext, config map[string]any) (map[string]any, map[string]any, error) {
	loopID := rpaDesignerLastLoopID(runCtx)
	if loopID == "" {
		return nil, nil, fmt.Errorf("当前行点击需要在循环（loop-elements）体内使用")
	}
	item := anyMapFromAny(rpaDesignerLoopState(runCtx, loopID)["current"])
	selector := strings.TrimSpace(firstNonEmptyString(item["selector"], item["elementSelector"]))
	if selector == "" {
		return nil, nil, fmt.Errorf("循环 %s 的当前行没有可点击的元素选择器，请改用 loop-elements 循环或配置固定选择器", loopID)
	}
	rowConfig := cloneAnyMap(config)
	rowConfig["clickMode"] = "single"
	rowConfig["selector"] = selector
	rowConfig["findBy"] = strings.TrimSpace(firstNonEmptyString(item["findBy"], "cssSelector"))
	info := map[string]any{"loopId": loopID, "selector": selector, "text": stringFromAny(item["text"])}
	return info, rowConfig, nil
}

func (a *App) rpaDesignerRunClickCurrentRow(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	info, rowConfig, err := rpaDesignerCurrentRowClickTarget(runCtx, node.Config)
	if err != nil {
		return nil, err
	}
	singleNode := node
	singleNode.Config = rowConfig
	output, err := a.rpaDesignerRunClick(ctx, session, singleNode, runCtx)
	if err != nil {
		return nil, err
	}
	output["currentRow"] = info
	output["message"] = fmt.Sprintf("已点击循环 %s 的当前行元素", info["loopId"])
	return output, nil
}

func (a *App) rpaDesignerRunClick(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	config := node.Config
	clickMode := rpaDesignerClickMode(config)
	switch clickMode {
	case "collect-targets":
		return a.rpaDesignerRunClickCollectTargets(ctx, session, node, runCtx)
	case "loop-targets":
		return a.rpaDesignerRunClickLoopTargets(ctx, session, node, runCtx)
	case "multi-clicks":
		return a.rpaDesignerRunMultiClick(ctx, session, node, runCtx)
	case "current-row":
		return a.rpaDesignerRunClickCurrentRow(ctx, session, node, runCtx)
	}
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if rpaDesignerConfigHasTurnstileTarget(execConfig) {
		waitTimeoutMS := rpaDesignerConfigInt(execConfig, "waitSelectorTimeout", 15000)
		if err := rpaDesignerWaitForTurnstileHost(ctx, session.DebugPort, target, waitTimeoutMS); err != nil {
			return nil, err
		}
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerClickExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "点击元素失败"))
	}
	if clickMode == "long-press" {
		x, y, ok := rpaDesignerClickOutputPoint(output, execConfig)
		if !ok {
			return nil, fmt.Errorf("持续按压失败：未找到可执行的页面坐标，请重新拾取目标元素")
		}
		durationMS := rpaDesignerConfigInt(execConfig, "pressDurationMs", 5000)
		if durationMS < 1 {
			durationMS = 1
		}
		if durationMS > 3600000 {
			durationMS = 3600000
		}
		if err := rpaDesignerDispatchLongPress(ctx, target.WebSocketURL, x, y, durationMS); err != nil {
			return nil, fmt.Errorf("持续按压失败：%w", err)
		}
		output["clicked"] = true
		output["clickMethod"] = "cdp-long-press"
		output["pressDurationMs"] = durationMS
		output["pressDurationMinutes"] = float64(durationMS) / 60000
		output["clickPoint"] = map[string]interface{}{"x": x, "y": y, "coordinateSpace": "top-page-viewport"}
	} else if rpaDesignerClickOutputRequiresCoordinateClick(output, execConfig) {
		x, y, ok := rpaDesignerClickOutputPoint(output, execConfig)
		if !ok {
			return nil, fmt.Errorf("点击元素失败：未找到可执行的页面坐标，请重新拾取目标元素")
		}
		if err := rpaDesignerDispatchCoordinateClick(ctx, target.WebSocketURL, x, y); err != nil {
			return nil, fmt.Errorf("点击元素失败：坐标点击验证组件失败: %w", err)
		}
		output["clicked"] = true
		output["clickMethod"] = "cdp-coordinate-click"
		output["clickPoint"] = map[string]interface{}{"x": x, "y": y, "coordinateSpace": "top-page-viewport"}
	}
	rpaDesignerAttachSingleClickURLMetadata(output)
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunMultiClick(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	steps := anySliceFromAny(node.Config["multiClicks"])
	if len(steps) == 0 {
		return nil, fmt.Errorf("多元素点击没有配置点击步骤")
	}
	target, baseConfig, meta := rpaDesignerExecutionTargetAndConfig(session, node.Config)
	stepOutputs := make([]interface{}, 0, len(steps))
	for index, rawStep := range steps {
		step := anyMapFromAny(rawStep)
		selector := strings.TrimSpace(firstNonEmptyString(step["selector"], step["selectorValue"]))
		label := strings.TrimSpace(firstNonEmptyString(step["label"], fmt.Sprintf("点击步骤 %d", index+1)))
		if selector == "" {
			return nil, fmt.Errorf("多元素点击第 %d 步「%s」没有选择器", index+1, label)
		}

		execConfig := cloneAnyMap(baseConfig)
		execConfig["clickMode"] = "single"
		execConfig["selector"] = selector
		execConfig["openInNewTab"] = false
		if value, ok := step["findBy"]; ok {
			execConfig["findBy"] = value
		}
		if value, ok := step["waitForSelector"]; ok {
			execConfig["waitForSelector"] = value
		}
		if value, ok := step["waitSelectorTimeout"]; ok {
			execConfig["waitSelectorTimeout"] = value
		}
		if selectorAction, ok := step["selectorAction"]; ok {
			action := anyMapFromAny(selectorAction)
			if nested := anyMapFromAny(action["selectorAction"]); len(nested) > 0 && stringFromAny(action["targetKind"]) == "" {
				action = nested
			}
			execConfig["selectorAction"] = action
			execConfig["lastSelectorPick"] = action
		}
		if rpaDesignerConfigHasTurnstileTarget(execConfig) {
			waitTimeoutMS := rpaDesignerConfigInt(execConfig, "waitSelectorTimeout", 15000)
			if err := rpaDesignerWaitForTurnstileHost(ctx, session.DebugPort, target, waitTimeoutMS); err != nil {
				return nil, fmt.Errorf("多元素点击第 %d 步「%s」等待验证组件失败: %w", index+1, label, err)
			}
		}
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
			return nil, fmt.Errorf("多元素点击第 %d 步「%s」等待元素失败: %w", index+1, label, err)
		}
		value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerClickExpression(execConfig), true)
		if err != nil {
			return nil, fmt.Errorf("多元素点击第 %d 步「%s」执行失败: %w", index+1, label, err)
		}
		output := rpaDesignerMapFromAny(value)
		if !rpaDesignerOutputOK(output) {
			return nil, fmt.Errorf("多元素点击第 %d 步「%s」执行失败: %s", index+1, label, rpaDesignerOutputError(output, "点击元素失败"))
		}
		if rpaDesignerClickOutputRequiresCoordinateClick(output, execConfig) {
			x, y, ok := rpaDesignerClickOutputPoint(output, execConfig)
			if !ok {
				return nil, fmt.Errorf("多元素点击第 %d 步「%s」没有可执行的页面坐标", index+1, label)
			}
			if err := rpaDesignerDispatchCoordinateClick(ctx, target.WebSocketURL, x, y); err != nil {
				return nil, fmt.Errorf("多元素点击第 %d 步「%s」坐标点击失败: %w", index+1, label, err)
			}
			output["clicked"] = true
			output["clickMethod"] = "cdp-coordinate-click"
			output["clickPoint"] = map[string]interface{}{"x": x, "y": y, "coordinateSpace": "top-page-viewport"}
		}
		output["stepIndex"] = index + 1
		output["stepLabel"] = label
		output["delayMs"] = maxInt(0, minInt(rpaDesignerConfigInt(step, "delayMs", 500), 600000))
		stepOutputs = append(stepOutputs, output)

		if index < len(steps)-1 {
			if err := rpaDesignerSleep(ctx, output["delayMs"].(int)); err != nil {
				return nil, err
			}
		}
	}
	return rpaDesignerAttachFrameAwareOutput(map[string]interface{}{
		"ok":         true,
		"clicked":    true,
		"mode":       "multi-clicks",
		"clickCount": len(stepOutputs),
		"steps":      stepOutputs,
	}, meta), nil
}

func rpaDesignerClickOutputRequiresCoordinateClick(output map[string]interface{}, config map[string]any) bool {
	if boolFromAny(output["requiresCoordinateClick"]) {
		return true
	}
	for _, value := range []any{config["selectorAction"], config["lastSelectorPick"]} {
		record := anyMapFromAny(value)
		if boolFromAny(record["requiresCoordinateClick"]) || strings.EqualFold(strings.TrimSpace(stringFromAny(record["actionHint"])), "coordinate-click") {
			return true
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(stringFromAny(record["targetKind"]))), "cloudflare-turnstile") {
			return true
		}
	}
	return false
}

func rpaDesignerClickOutputPoint(output map[string]interface{}, config map[string]any) (float64, float64, bool) {
	values := []any{output["clickPoint"]}
	for _, value := range []any{config["selectorAction"], config["lastSelectorPick"]} {
		record := anyMapFromAny(value)
		values = append(values, record["clickPoint"])
	}
	for _, value := range values {
		point := anyMapFromAny(value)
		x, xOK := rpaDesignerNumberFromAny(point["x"])
		y, yOK := rpaDesignerNumberFromAny(point["y"])
		if xOK && yOK && x >= 0 && y >= 0 {
			return x, y, true
		}
	}
	return 0, 0, false
}

func rpaDesignerDispatchCoordinateClick(ctx context.Context, wsURL string, x float64, y float64) error {
	if strings.TrimSpace(wsURL) == "" {
		return fmt.Errorf("浏览器调试连接不可用")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, event := range []map[string]any{
		{"type": "mouseMoved", "x": x, "y": y, "button": "none"},
		{"type": "mousePressed", "x": x, "y": y, "button": "left", "clickCount": 1},
		{"type": "mouseReleased", "x": x, "y": y, "button": "left", "clickCount": 1},
	} {
		if _, err := cdpCallWebSocket(wsURL, "Input.dispatchMouseEvent", event); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

func rpaDesignerDispatchLongPress(ctx context.Context, wsURL string, x float64, y float64, durationMS int) error {
	if strings.TrimSpace(wsURL) == "" {
		return fmt.Errorf("浏览器调试连接不可用")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := cdpCallWebSocket(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseMoved", "x": x, "y": y, "button": "none",
	}); err != nil {
		return err
	}
	if _, err := cdpCallWebSocket(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mousePressed", "x": x, "y": y, "button": "left", "clickCount": 1,
	}); err != nil {
		return err
	}
	if err := rpaDesignerSleep(ctx, durationMS); err != nil {
		_, _ = cdpCallWebSocket(wsURL, "Input.dispatchMouseEvent", map[string]any{
			"type": "mouseReleased", "x": x, "y": y, "button": "left", "clickCount": 1,
		})
		return err
	}
	_, err := cdpCallWebSocket(wsURL, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseReleased", "x": x, "y": y, "button": "left", "clickCount": 1,
	})
	return err
}

func rpaDesignerClickMode(config map[string]any) string {
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["clickMode"], config["mode"], config["listClickMode"])))
	switch mode {
	case "collect", "collect-target", "collect-targets", "target-collect", "list-collect":
		return "collect-targets"
	case "loop", "loop-target", "loop-targets", "target-loop", "list-loop":
		return "loop-targets"
	case "multi", "multi-click", "multi-clicks", "multiple", "multiple-click":
		return "multi-clicks"
	case "long-press", "long_press", "press-and-hold", "press_hold", "hold":
		return "long-press"
	case "current-row", "row":
		return "current-row"
	default:
		return "single"
	}
}

func (a *App) rpaDesignerRunClickCollectTargets(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if runCtx == nil {
		return nil, fmt.Errorf("点击对象池需要运行上下文")
	}
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, node.Config)
	itemSelector := strings.TrimSpace(firstNonEmptyString(execConfig["itemSelector"], execConfig["listItemSelector"], execConfig["selector"]))
	itemFindBy := strings.TrimSpace(firstNonEmptyString(execConfig["itemFindBy"], execConfig["findBy"], "cssSelector"))
	targetSelector := strings.TrimSpace(firstNonEmptyString(execConfig["targetSelector"], execConfig["clickTargetSelector"], execConfig["detailTargetSelector"], "a[href]"))
	targetFindBy := strings.TrimSpace(firstNonEmptyString(execConfig["targetFindBy"], "cssSelector"))
	if rpaDesignerClickCollectShouldWaitTarget(itemSelector, targetSelector) {
		if err := rpaDesignerWaitResolvedSelector(ctx, session.DebugPort, target, execConfig, targetSelector, targetFindBy, true); err != nil {
			return nil, err
		}
	} else if err := rpaDesignerWaitResolvedSelector(ctx, session.DebugPort, target, execConfig, itemSelector, itemFindBy, true); err != nil {
		if targetSelector == "" {
			return nil, err
		}
		if targetErr := rpaDesignerWaitResolvedSelector(ctx, session.DebugPort, target, execConfig, targetSelector, targetFindBy, true); targetErr != nil {
			return nil, err
		}
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerClickTargetsExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	outputOK := rpaDesignerOutputOK(output)
	outputError := rpaDesignerOutputError(output, "采集点击对象失败")
	poolID := rpaDesignerClickPoolID(node, node.Config)
	rawTargets := []map[string]interface{}{}
	if outputOK {
		rawTargets = rpaDesignerClickTargetsFromAny(output["clickTargets"])
	}
	if (!outputOK || len(rawTargets) == 0) && rpaDesignerClickCollectRecoverFromContext(execConfig) {
		recoveredTargets := rpaDesignerRecoverClickTargetsFromRunContext(execConfig, runCtx, poolID)
		if len(recoveredTargets) > 0 {
			if output == nil {
				output = map[string]interface{}{}
			}
			output["ok"] = true
			output["recoveredFromContext"] = true
			output["recoverySource"] = "run-context-rows"
			output["recoveredTargetCount"] = len(recoveredTargets)
			if !outputOK && outputError != "" {
				output["fallbackError"] = outputError
			}
			rawTargets = recoveredTargets
			outputOK = true
		}
	}
	if !outputOK {
		if !rpaDesignerClickCollectAllowEmpty(execConfig) {
			return nil, fmt.Errorf("%s", outputError)
		}
		output = rpaDesignerClickCollectEmptyOutput(execConfig, output, outputError)
		rawTargets = []map[string]interface{}{}
		outputOK = true
	}
	if len(rawTargets) == 0 && !rpaDesignerClickCollectAllowEmpty(execConfig) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "采集点击对象失败"))
	}
	if rpaDesignerConfigBool(node.Config, "resetPoolOnStart", false) {
		pools := rpaDesignerClickTargetPools(runCtx)
		pools[poolID] = map[string]interface{}{
			"poolId":       poolID,
			"sourceNodeId": node.ID,
			"index":        0,
			"targets":      []interface{}{},
		}
	}
	pool, newCount, duplicateCount := rpaDesignerMergeClickTargets(runCtx, poolID, node.ID, rawTargets)
	output["mode"] = "collect-targets"
	output["poolId"] = poolID
	output["targetCount"] = len(anySliceFromAny(pool["targets"]))
	output["newTargetCount"] = newCount
	output["duplicateCount"] = duplicateCount
	output["clickTargets"] = pool["targets"]
	output["variable:__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func rpaDesignerClickCollectShouldWaitTarget(itemSelector string, targetSelector string) bool {
	targetSelector = strings.TrimSpace(targetSelector)
	if targetSelector == "" {
		return false
	}
	return rpaDesignerClickCollectItemSelectorIsPlaceholder(itemSelector)
}

func rpaDesignerClickCollectItemSelectorIsPlaceholder(selector string) bool {
	normalized := strings.ToLower(strings.TrimSpace(selector))
	if normalized == "" {
		return true
	}
	normalized = strings.Join(strings.Fields(normalized), " ")
	switch normalized {
	case ".rpa-list-item", ".element", "html", "body":
		return true
	}
	return strings.Contains(normalized, ".rpa-list-item")
}

func rpaDesignerClickCollectRecoverFromContext(config map[string]any) bool {
	return rpaDesignerConfigBool(config, "recoverTargetsFromContext", true)
}

func rpaDesignerClickCollectAllowEmpty(config map[string]any) bool {
	strategy := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["emptyTargetStrategy"], config["noTargetStrategy"], config["emptyTargets"])))
	switch strategy {
	case "fail", "stop", "error":
		return false
	case "continue", "skip", "ignore", "empty-ok", "empty_ok":
		return true
	}
	return rpaDesignerConfigBool(config, "allowEmptyTargets", true)
}

func rpaDesignerClickCollectEmptyOutput(config map[string]any, previous map[string]interface{}, previousError string) map[string]interface{} {
	output := map[string]interface{}{}
	for key, value := range previous {
		output[key] = value
	}
	delete(output, "error")
	output["ok"] = true
	output["mode"] = "collect-targets"
	output["empty"] = true
	output["emptyTargetStrategy"] = "continue"
	output["warning"] = strings.TrimSpace(previousError)
	output["selector"] = strings.TrimSpace(firstNonEmptyString(config["itemSelector"], config["listItemSelector"], config["selector"]))
	output["targetSelector"] = strings.TrimSpace(firstNonEmptyString(config["targetSelector"], config["clickTargetSelector"], config["detailTargetSelector"], "a[href]"))
	output["count"] = 0
	output["clickTargets"] = []interface{}{}
	return output
}

func rpaDesignerRecoverClickTargetsFromRunContext(config map[string]any, runCtx *rpaDesignerRunContext, poolID string) []map[string]interface{} {
	if runCtx == nil {
		return []map[string]interface{}{}
	}
	maxTargets := rpaDesignerConfigInt(config, "maxTargets", 0)
	targets := []map[string]interface{}{}
	seen := map[string]struct{}{}
	addRows := func(value interface{}, source string) {
		for _, item := range anySliceFromAny(value) {
			if maxTargets > 0 && len(targets) >= maxTargets {
				return
			}
			row := rpaDesignerMapFromAny(item)
			if len(row) == 0 {
				continue
			}
			target := rpaDesignerClickTargetFromRow(row, poolID, source, len(targets)+1)
			if len(target) == 0 {
				continue
			}
			duplicate := false
			for _, key := range rpaDesignerClickTargetDedupeKeys(target) {
				if _, ok := seen[key]; ok {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			for _, key := range rpaDesignerClickTargetDedupeKeys(target) {
				seen[key] = struct{}{}
			}
			targets = append(targets, target)
		}
	}

	if runCtx.LastOutput != nil {
		addRows(runCtx.LastOutput["rows"], "last-output.rows")
		for _, rawCapture := range anySliceFromAny(runCtx.LastOutput["captures"]) {
			capture := rpaDesignerMapFromAny(rawCapture)
			addRows(capture["rows"], "last-output.captures")
		}
		if linked := anyMapFromAny(runCtx.LastOutput["linkedGetContent"]); len(linked) > 0 {
			addRows(linked["rows"], "last-output.linked-get-content")
		}
	}
	if runCtx.Variables != nil {
		addRows(runCtx.Variables["__table"], "variable:__table")
		for key, value := range runCtx.Variables {
			if maxTargets > 0 && len(targets) >= maxTargets {
				break
			}
			if strings.HasPrefix(key, "__") {
				continue
			}
			addRows(value, "variable:"+key)
		}
	}
	return targets
}

func rpaDesignerClickTargetFromRow(row map[string]interface{}, poolID string, source string, index int) map[string]interface{} {
	href := rpaDesignerClickTargetURLFromRow(row)
	if strings.TrimSpace(href) == "" {
		return map[string]interface{}{}
	}
	target := map[string]interface{}{
		"rowIndex":       index,
		"href":           href,
		"detailUrl":      href,
		"poolId":         poolID,
		"status":         "pending",
		"source":         source,
		"recovered":      true,
		"recoverySource": source,
	}
	for _, pair := range []struct {
		key   string
		value string
	}{
		{"title", firstNonEmptyString(row["title"], row["text"], row["商品名"], row["标题"], row["名称"], row["key"])},
		{"text", firstNonEmptyString(row["text"], row["title"], row["商品名"], row["标题"], row["名称"], row["key"])},
		{"price", firstNonEmptyString(row["price"], row["价格"], row["列表价格"], row["key2"])},
		{"sales", firstNonEmptyString(row["sales"], row["销量"], row["月销量"], row["key3"])},
		{"shop", firstNonEmptyString(row["shop"], row["店铺"], row["店铺名"])},
	} {
		if strings.TrimSpace(pair.value) != "" {
			target[pair.key] = pair.value
		}
	}
	if normalized := rpaDesignerNormalizeClickTargetURL(href); normalized != "" {
		target["normalizedUrl"] = normalized
	}
	if itemID := rpaDesignerClickTargetItemID(href); itemID != "" {
		target["itemId"] = itemID
	}
	if skuID := rpaDesignerURLQueryValue(href, "skuId"); skuID != "" {
		target["skuId"] = skuID
	}
	return target
}

func rpaDesignerClickTargetURLFromRow(row map[string]interface{}) string {
	for _, key := range []string{
		"detailUrl", "normalizedUrl", "href", "url", "directUrl", "link", "linkUrl", "targetUrl",
		"详情链接", "商品链接", "链接", "详情页", "详情页URL", "商品URL",
	} {
		if href := rpaDesignerNormalizeRowURL(row[key]); href != "" {
			return href
		}
	}
	for key, value := range row {
		normalizedKey := strings.ToLower(strings.TrimSpace(key))
		if !(strings.Contains(normalizedKey, "url") || strings.Contains(normalizedKey, "href") || strings.Contains(normalizedKey, "link") || strings.Contains(normalizedKey, "链接") || strings.Contains(normalizedKey, "详情")) {
			continue
		}
		if href := rpaDesignerNormalizeRowURL(value); href != "" {
			return href
		}
	}
	return ""
}

func rpaDesignerNormalizeRowURL(value interface{}) string {
	text := strings.TrimSpace(stringFromAny(value))
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, "//") {
		text = "https:" + text
	}
	if !strings.Contains(text, "://") {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.TrimSpace(parsed.Hostname()) == "" {
		return ""
	}
	return text
}

func rpaDesignerClickLoopTargetURL(current map[string]interface{}, clickOutput map[string]interface{}) string {
	return firstNonEmptyString(current["detailUrl"], current["normalizedUrl"], current["href"], clickOutput["href"])
}

func (a *App) rpaDesignerRunClickLoopTargets(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if runCtx == nil {
		return nil, fmt.Errorf("点击对象池需要运行上下文")
	}
	poolID := rpaDesignerClickPoolID(node, node.Config)
	pool := rpaDesignerEnsureClickTargetPool(runCtx, poolID, node.ID)
	targets := anySliceFromAny(pool["targets"])
	index := intFromAny(pool["index"])
	skippedTargets := []map[string]interface{}{}
	output := map[string]interface{}{
		"ok":       true,
		"mode":     "loop-targets",
		"poolId":   poolID,
		"index":    index,
		"count":    len(targets),
		"poolDone": false,
	}
	for {
		if index >= len(targets) {
			output["index"] = index
			output["completed"] = true
			output["poolDone"] = true
			output["clickTargets"] = targets
			output["skippedTargets"] = skippedTargets
			output["skippedCount"] = len(skippedTargets)
			output["poolStats"] = rpaDesignerClickPoolStats(targets)
			rpaDesignerSetControlFlowBranch(output, false, "存在下一个点击对象，进入详情采集", "点击对象池已完成，走导出分支")
			output["variable:__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
			return output, nil
		}
		current := anyMapFromAny(targets[index])
		current["status"] = "running"
		current["startedAt"] = time.Now().Format(time.RFC3339Nano)
		targets[index] = current
		pool["targets"] = targets
		pool["index"] = index + 1
		runCtx.Variables["__lastClickTarget"] = current
		runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)

		clickConfig := rpaDesignerClickLoopTargetConfig(node.Config, current)
		openNewTab := strings.TrimSpace(strings.ToLower(rpaDesignerConfigString(clickConfig, "openMode", ""))) == "new-tab"
		if openNewTab {
			clickConfig["openInNewTab"] = true
		}
		sourceSession := session
		if sourceTarget, ok := rpaDesignerResolveClickLoopSourceTarget(session, current, runCtx); ok {
			sourceSessionCopy := *session
			sourceSessionCopy.Target = sourceTarget
			sourceSessionCopy.TargetURL = sourceTarget.Url
			sourceSession = &sourceSessionCopy
		} else if len(targets) > 0 {
			err := fmt.Errorf("未找到点击对象来源标签页，请确认列表页实例仍在运行")
			current["status"] = "failed"
			current["error"] = err.Error()
			current["failedAt"] = time.Now().Format(time.RFC3339Nano)
			targets[index] = current
			pool["targets"] = targets
			runCtx.Variables["__lastClickTarget"] = current
			runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
			if rpaDesignerClickFailureStrategy(node.Config) == "skip" {
				current["status"] = "skipped"
				current["skippedAt"] = time.Now().Format(time.RFC3339Nano)
				targets[index] = current
				pool["targets"] = targets
				runCtx.Variables["__lastClickTarget"] = current
				runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
				skippedTargets = append(skippedTargets, current)
				index++
				continue
			}
			return nil, err
		}
		sourceTargetID := strings.TrimSpace(sourceSession.Target.Id)
		sourceTargetURL := strings.TrimSpace(sourceSession.Target.Url)
		current["sourceTargetId"] = sourceTargetID
		current["sourceUrl"] = sourceTargetURL
		beforeTargetIDs := map[string]bool{}
		if openNewTab {
			if pageTargets, err := pageWebSocketTargets(sourceSession.DebugPort); err == nil {
				beforeTargetIDs = rpaDesignerTargetIDSet(pageTargets)
			}
		}
		target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(sourceSession, clickConfig)
		poolDetailURL := rpaDesignerClickLoopTargetURL(current, nil)
		clickOutput := map[string]interface{}{}
		attempts := 0
		var detailTarget windowSyncTarget
		detailTargetReady := false
		var err error
		if openNewTab && poolDetailURL != "" && rpaDesignerConfigBool(clickConfig, "directOpenFromPoolUrl", true) {
			targetURL := normalizeRpaDesignerURL(poolDetailURL)
			if strings.TrimSpace(targetURL) == "" {
				targetURL = poolDetailURL
			}
			detailTarget, err = createWindowSyncTarget(sourceSession.DebugPort, targetURL)
			if err == nil {
				detailTargetReady = true
				current["detailTargetFallback"] = "direct-open-from-pool-url"
				current["directOpenFromPoolUrl"] = true
				clickOutput = map[string]interface{}{
					"ok":         true,
					"mode":       "direct-open",
					"href":       targetURL,
					"directOpen": true,
				}
			}
		} else {
			clickOutput, attempts, err = rpaDesignerTryClickTarget(ctx, sourceSession, target, execConfig, node.Config)
		}
		current["attempts"] = attempts
		if err != nil {
			current["status"] = "failed"
			current["error"] = err.Error()
			current["failedAt"] = time.Now().Format(time.RFC3339Nano)
			targets[index] = current
			pool["targets"] = targets
			runCtx.Variables["__lastClickTarget"] = current
			runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
			if rpaDesignerClickFailureStrategy(node.Config) == "skip" {
				current["status"] = "skipped"
				current["skippedAt"] = time.Now().Format(time.RFC3339Nano)
				targets[index] = current
				pool["targets"] = targets
				runCtx.Variables["__lastClickTarget"] = current
				runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
				skippedTargets = append(skippedTargets, current)
				index++
				continue
			}
			return nil, err
		}
		current["status"] = "done"
		current["lastClickedAt"] = time.Now().Format(time.RFC3339Nano)
		detailURL := rpaDesignerClickLoopTargetURL(current, clickOutput)
		if openNewTab && strings.TrimSpace(detailURL) != "" {
			targetWaitTimeout := rpaDesignerClickDetailTargetWaitTimeout(clickConfig)
			current["waitNewTabTargetTimeoutMs"] = int(targetWaitTimeout.Milliseconds())
			ok := detailTargetReady
			if !ok {
				detailTarget, ok = rpaDesignerWaitForClickDetailTarget(sourceSession.DebugPort, detailURL, beforeTargetIDs, sourceTargetID, targetWaitTimeout)
			}
			if !ok && rpaDesignerConfigBool(clickConfig, "fallbackCreateDetailTarget", true) {
				if targetsAfterClick, listErr := pageWebSocketTargets(sourceSession.DebugPort); listErr == nil {
					detailTarget, _, ok = rpaDesignerFindTargetByIDOrURL(targetsAfterClick, "", detailURL, sourceTargetID)
					if ok {
						current["detailTargetFallback"] = "existing-target"
					}
				}
				if !ok {
					targetURL := normalizeRpaDesignerURL(detailURL)
					if strings.TrimSpace(targetURL) == "" {
						targetURL = detailURL
					}
					createdTarget, createErr := createWindowSyncTarget(sourceSession.DebugPort, targetURL)
					if createErr != nil {
						current["detailTargetError"] = createErr.Error()
					} else {
						detailTarget = createdTarget
						ok = true
						current["detailTargetFallback"] = "created-target"
					}
				}
			}
			if ok {
				current["detailTargetId"] = detailTarget.Id
				current["detailUrl"] = firstNonEmptyString(detailTarget.Url, detailURL)
				current["detailTitle"] = detailTarget.Title
				if rpaDesignerConfigBool(clickConfig, "waitNewTab", false) {
					readyTimeoutMS := rpaDesignerClickDetailReadyTimeout(clickConfig, current)
					current["waitNewTabReadyTimeoutMs"] = readyTimeoutMS
					if err := rpaDesignerWaitForTargetPageInteractive(ctx, sourceSession.DebugPort, detailTarget, readyTimeoutMS); err != nil {
						current["waitNewTabError"] = err.Error()
					}
				}
			}
		}
		targets[index] = current
		pool["targets"] = targets
		runCtx.Variables["__lastClickTarget"] = current
		runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)

		output["index"] = index + 1
		output["count"] = len(targets)
		output["itemId"] = current["itemId"]
		output["currentTarget"] = current
		output["sourceTargetId"] = sourceTargetID
		output["sourceUrl"] = sourceTargetURL
		output["detailTargetId"] = current["detailTargetId"]
		output["detailUrl"] = firstNonEmptyString(current["detailUrl"], detailURL)
		output["href"] = output["detailUrl"]
		output["click"] = clickOutput
		output["attempts"] = attempts
		output["skippedTargets"] = skippedTargets
		output["skippedCount"] = len(skippedTargets)
		output["poolStats"] = rpaDesignerClickPoolStats(targets)
		output["variable:__lastClickTarget"] = current
		output["variable:__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
		rpaDesignerSetControlFlowBranch(output, true, "存在下一个点击对象，进入详情采集", "点击对象池已完成，走导出分支")
		return rpaDesignerAttachFrameAwareOutput(output, meta), nil
	}
}

func rpaDesignerResolveClickLoopSourceTarget(session *rpaDesignerTargetSession, current map[string]interface{}, runCtx *rpaDesignerRunContext) (windowSyncTarget, bool) {
	if session == nil || session.DebugPort <= 0 {
		return windowSyncTarget{}, false
	}
	sourceTargetID := strings.TrimSpace(firstNonEmptyString(
		current["sourceTargetId"],
		current["sourceTargetID"],
		rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "sourceTargetId", "sourceTargetID"),
		rpaDesignerLastOutputString(runCtx, "sourceTargetId", "sourceTargetID"),
	))
	sourceTargetURL := strings.TrimSpace(firstNonEmptyString(
		current["sourceUrl"],
		current["sourceTargetUrl"],
		current["sourceURL"],
		rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "sourceUrl", "sourceTargetUrl", "sourceURL"),
		rpaDesignerLastOutputString(runCtx, "sourceUrl", "sourceTargetUrl", "sourceURL"),
	))
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err == nil {
		if target, _, ok := rpaDesignerFindTargetByIDOrURL(targets, sourceTargetID, sourceTargetURL, ""); ok {
			return target, true
		}
		if strings.TrimSpace(session.Target.Id) != "" || strings.TrimSpace(session.Target.Url) != "" {
			if target, _, ok := rpaDesignerFindTargetByIDOrURL(targets, session.Target.Id, session.Target.Url, ""); ok {
				return target, true
			}
		}
		invalidatePageWebSocketTargets(session.DebugPort)
		if refreshed, refreshErr := pageWebSocketTargets(session.DebugPort); refreshErr == nil {
			if target, _, ok := rpaDesignerFindTargetByIDOrURL(refreshed, sourceTargetID, sourceTargetURL, ""); ok {
				return target, true
			}
			if strings.TrimSpace(session.Target.Id) != "" || strings.TrimSpace(session.Target.Url) != "" {
				if target, _, ok := rpaDesignerFindTargetByIDOrURL(refreshed, session.Target.Id, session.Target.Url, ""); ok {
					return target, true
				}
			}
		}
		return windowSyncTarget{}, false
	}
	if strings.TrimSpace(session.Target.Id) != "" || strings.TrimSpace(session.Target.WebSocketURL) != "" || strings.TrimSpace(session.Target.Url) != "" {
		return session.Target, true
	}
	return windowSyncTarget{}, false
}

func rpaDesignerClickLoopTargetConfig(config map[string]any, current map[string]any) map[string]any {
	clickConfig := cloneAnyMap(config)
	targetSelector := strings.TrimSpace(firstNonEmptyString(current["targetSelector"], current["selector"]))
	itemSelector := strings.TrimSpace(stringFromAny(current["selector"]))
	if targetSelector != "" {
		clickConfig["selector"] = targetSelector
		clickConfig["findBy"] = "cssSelector"
	}
	if itemSelector != "" {
		clickConfig["itemSelector"] = itemSelector
		clickConfig["itemFindBy"] = "cssSelector"
	}
	if nestedTarget := strings.TrimSpace(firstNonEmptyString(config["targetSelector"], config["clickTargetSelector"], config["detailTargetSelector"])); nestedTarget != "" {
		clickConfig["nestedTargetSelector"] = nestedTarget
		clickConfig["nestedTargetFindBy"] = firstNonEmptyString(config["targetFindBy"], config["findBy"], "cssSelector")
	}
	if href := strings.TrimSpace(firstNonEmptyString(current["href"], current["detailUrl"], current["normalizedUrl"])); href != "" && rpaDesignerConfigBool(config, "retryMissingTargetByUrl", true) {
		clickConfig["directUrl"] = href
	}
	return clickConfig
}

func rpaDesignerTryClickTarget(ctx context.Context, session *rpaDesignerTargetSession, target windowSyncTarget, execConfig map[string]any, config map[string]any) (map[string]interface{}, int, error) {
	maxRetries := rpaDesignerConfigInt(config, "maxRetries", 0)
	if maxRetries < 0 {
		maxRetries = 0
	}
	var lastErr error
	attempts := 0
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, attempts, err
		}
		attempts++
		value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerClickExpression(execConfig), true)
		if err != nil {
			lastErr = err
			continue
		}
		clickOutput := rpaDesignerMapFromAny(value)
		if !rpaDesignerOutputOK(clickOutput) {
			lastErr = fmt.Errorf("%s", rpaDesignerOutputError(clickOutput, "点击对象失败"))
			continue
		}
		if rpaDesignerClickOutputRequiresCoordinateClick(clickOutput, execConfig) {
			x, y, ok := rpaDesignerClickOutputPoint(clickOutput, execConfig)
			if !ok {
				lastErr = fmt.Errorf("点击对象失败：未找到可执行的页面坐标，请重新拾取目标元素")
				continue
			}
			if err := rpaDesignerDispatchCoordinateClick(ctx, target.WebSocketURL, x, y); err != nil {
				lastErr = fmt.Errorf("点击对象失败：坐标点击验证组件失败: %w", err)
				continue
			}
			clickOutput["clicked"] = true
			clickOutput["clickMethod"] = "cdp-coordinate-click"
			clickOutput["clickPoint"] = map[string]interface{}{"x": x, "y": y, "coordinateSpace": "top-page-viewport"}
		}
		return clickOutput, attempts, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("点击对象失败")
	}
	return nil, attempts, lastErr
}

func rpaDesignerClickFailureStrategy(config map[string]any) string {
	switch strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["failureStrategy"], config["onFailure"], config["failedAction"]))) {
	case "skip", "skip-and-continue", "continue":
		return "skip"
	default:
		return "stop"
	}
}

func rpaDesignerClickPoolStats(targets []interface{}) map[string]interface{} {
	stats := map[string]interface{}{
		"total":   len(targets),
		"pending": 0,
		"running": 0,
		"done":    0,
		"failed":  0,
		"skipped": 0,
	}
	for _, item := range targets {
		status := strings.ToLower(strings.TrimSpace(stringFromAny(anyMapFromAny(item)["status"])))
		if status == "" {
			status = "pending"
		}
		if _, ok := stats[status]; ok {
			stats[status] = intFromAny(stats[status]) + 1
		}
	}
	return stats
}

func rpaDesignerClickPoolID(node rpaDesignerWorkflowNode, config map[string]any) string {
	poolID := strings.TrimSpace(firstNonEmptyString(config["poolId"], config["clickPoolId"], config["listId"]))
	if poolID == "" {
		poolID = "click:" + strings.TrimSpace(node.ID)
	}
	if poolID == "click:" {
		poolID = fmt.Sprintf("click:%d", time.Now().UnixNano())
	}
	return poolID
}

func rpaDesignerClickTargetPools(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if pools, ok := runCtx.Variables["__clickTargetPools"].(map[string]interface{}); ok {
		return pools
	}
	if pools, ok := runCtx.Variables["__clickTargetPools"].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range pools {
			out[key] = value
		}
		runCtx.Variables["__clickTargetPools"] = out
		return out
	}
	out := map[string]interface{}{}
	runCtx.Variables["__clickTargetPools"] = out
	return out
}

func rpaDesignerEnsureClickTargetPool(runCtx *rpaDesignerRunContext, poolID string, sourceNodeID string) map[string]interface{} {
	pools := rpaDesignerClickTargetPools(runCtx)
	if pool, ok := pools[poolID].(map[string]interface{}); ok {
		if _, exists := pool["targets"]; !exists {
			pool["targets"] = []interface{}{}
		}
		return pool
	}
	if pool, ok := pools[poolID].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range pool {
			out[key] = value
		}
		if _, exists := out["targets"]; !exists {
			out["targets"] = []interface{}{}
		}
		pools[poolID] = out
		return out
	}
	pool := map[string]interface{}{
		"poolId":       poolID,
		"sourceNodeId": sourceNodeID,
		"index":        0,
		"targets":      []interface{}{},
	}
	pools[poolID] = pool
	return pool
}

func rpaDesignerClickTargetsFromAny(value any) []map[string]interface{} {
	raw := anySliceFromAny(value)
	out := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		target := rpaDesignerMapFromAny(item)
		if len(target) == 0 {
			continue
		}
		out = append(out, target)
	}
	return out
}

func rpaDesignerMergeClickTargets(runCtx *rpaDesignerRunContext, poolID string, sourceNodeID string, incoming []map[string]interface{}) (map[string]interface{}, int, int) {
	pool := rpaDesignerEnsureClickTargetPool(runCtx, poolID, sourceNodeID)
	targets := anySliceFromAny(pool["targets"])
	seen := map[string]struct{}{}
	for _, raw := range targets {
		target := anyMapFromAny(raw)
		for _, key := range rpaDesignerClickTargetDedupeKeys(target) {
			seen[key] = struct{}{}
		}
	}
	newCount := 0
	duplicateCount := 0
	for _, rawTarget := range incoming {
		target := rpaDesignerNormalizeClickTarget(rawTarget, poolID)
		keys := rpaDesignerClickTargetDedupeKeys(target)
		duplicate := false
		for _, key := range keys {
			if _, ok := seen[key]; ok {
				duplicate = true
				break
			}
		}
		if duplicate {
			duplicateCount++
			continue
		}
		if strings.TrimSpace(stringFromAny(target["id"])) == "" {
			if len(keys) > 0 {
				target["id"] = keys[0]
			} else {
				target["id"] = fmt.Sprintf("%s:%d", poolID, len(targets)+1)
			}
		}
		for _, key := range keys {
			seen[key] = struct{}{}
		}
		targets = append(targets, target)
		newCount++
	}
	pool["targets"] = targets
	pool["targetCount"] = len(targets)
	runCtx.Variables["__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
	return pool, newCount, duplicateCount
}

func rpaDesignerNormalizeClickTarget(target map[string]interface{}, poolID string) map[string]interface{} {
	out := map[string]interface{}{}
	for key, value := range target {
		out[key] = value
	}
	out["poolId"] = poolID
	if strings.TrimSpace(stringFromAny(out["status"])) == "" {
		out["status"] = "pending"
	}
	href := strings.TrimSpace(firstNonEmptyString(out["href"], out["detailUrl"], out["url"]))
	normalized := rpaDesignerNormalizeClickTargetURL(href)
	if href != "" {
		out["href"] = href
		out["detailUrl"] = href
	}
	if normalized != "" {
		out["normalizedUrl"] = normalized
	}
	if strings.TrimSpace(stringFromAny(out["itemId"])) == "" {
		if itemID := rpaDesignerClickTargetItemID(href); itemID != "" {
			out["itemId"] = itemID
		}
	}
	if strings.TrimSpace(stringFromAny(out["skuId"])) == "" {
		if skuID := rpaDesignerURLQueryValue(href, "skuId"); skuID != "" {
			out["skuId"] = skuID
		}
	}
	return out
}

func rpaDesignerAttachSingleClickURLMetadata(output map[string]interface{}) {
	href := strings.TrimSpace(firstNonEmptyString(output["href"], output["detailUrl"], output["url"], output["directUrl"]))
	if href == "" {
		return
	}
	output["href"] = href
	output["detailUrl"] = href
	if normalized := rpaDesignerNormalizeClickTargetURL(href); normalized != "" {
		output["normalizedUrl"] = normalized
	}
	if strings.TrimSpace(stringFromAny(output["itemId"])) == "" {
		if itemID := rpaDesignerClickTargetItemID(href); itemID != "" {
			output["itemId"] = itemID
		}
	}
	if strings.TrimSpace(stringFromAny(output["skuId"])) == "" {
		if skuID := rpaDesignerURLQueryValue(href, "skuId"); skuID != "" {
			output["skuId"] = skuID
		}
	}
}

func rpaDesignerClickTargetItemID(href string) string {
	for _, key := range []string{"id", "item_id", "itemId", "goods_id", "goodsId", "offer_id", "offerId"} {
		if itemID := rpaDesignerURLQueryValue(href, key); itemID != "" {
			return itemID
		}
	}
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	pathText := strings.TrimSpace(parsed.EscapedPath())
	if strings.HasSuffix(host, "item.jd.com") {
		if match := regexp.MustCompile(`/(\d+)\.html(?:$|[?#])?`).FindStringSubmatch(pathText); len(match) > 1 {
			return match[1]
		}
	}
	if strings.HasSuffix(host, "detail.1688.com") {
		if match := regexp.MustCompile(`/offer/(\d+)`).FindStringSubmatch(pathText); len(match) > 1 {
			return match[1]
		}
	}
	return ""
}

func rpaDesignerClickTargetDedupeKeys(target map[string]any) []string {
	out := []string{}
	for _, pair := range []struct {
		prefix string
		value  string
	}{
		{"item", strings.TrimSpace(stringFromAny(target["itemId"]))},
		{"url", strings.TrimSpace(firstNonEmptyString(target["normalizedUrl"], target["detailUrl"], target["href"]))},
		{"sku", strings.TrimSpace(stringFromAny(target["skuId"]))},
	} {
		if pair.value != "" {
			out = append(out, pair.prefix+":"+pair.value)
		}
	}
	title := strings.TrimSpace(firstNonEmptyString(target["title"], target["text"]))
	price := strings.TrimSpace(stringFromAny(target["price"]))
	if title != "" && price != "" {
		out = append(out, "title-price:"+title+"|"+price)
	}
	selector := strings.TrimSpace(firstNonEmptyString(target["targetSelector"], target["selector"]))
	text := strings.TrimSpace(stringFromAny(target["text"]))
	if selector != "" && text != "" {
		out = append(out, "selector-text:"+selector+"|"+text)
	}
	return out
}

func rpaDesignerNormalizeClickTargetURL(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return text
	}
	if parsed.Scheme == "" && strings.HasPrefix(text, "//") {
		parsed.Scheme = "https"
	}
	query := parsed.Query()
	keep := url.Values{}
	for _, key := range []string{"id", "skuId", "item_id", "itemId", "goods_id", "goodsId", "offer_id", "offerId"} {
		if value := strings.TrimSpace(query.Get(key)); value != "" {
			keep.Set(key, value)
		}
	}
	parsed.RawQuery = keep.Encode()
	parsed.Fragment = ""
	return parsed.String()
}

func rpaDesignerURLQueryValue(raw string, key string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Query().Get(key))
}

func (a *App) rpaDesignerRunForms(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if rawFields, hasFields := config["formFields"]; hasFields {
		fields := rpaDesignerFormFieldConfigs(rawFields)
		if len(fields) == 0 {
			return nil, fmt.Errorf("表单字段列表至少需要配置一个控件")
		}
		output := map[string]interface{}{
			"ok":         true,
			"mode":       "multi",
			"fieldCount": len(fields),
			"fields":     []map[string]interface{}{},
		}
		fieldOutputs := make([]map[string]interface{}, 0, len(fields))
		for index, field := range fields {
			fieldConfig := cloneAnyMap(config)
			delete(fieldConfig, "formFields")
			for key, value := range field {
				fieldConfig[key] = value
			}
			selector := strings.TrimSpace(firstNonEmptyString(fieldConfig["selector"], fieldConfig["cssSelector"], fieldConfig["xpath"]))
			if selector == "" {
				return nil, fmt.Errorf("表单字段 %d 缺少选择器", index+1)
			}
			fieldConfig["selector"] = selector
			fieldOutput, err := a.rpaDesignerRunSingleForm(ctx, session, fieldConfig, runCtx)
			if err != nil {
				return nil, fmt.Errorf("表单字段 %d 执行失败: %w", index+1, err)
			}
			for key, value := range fieldOutput {
				if strings.HasPrefix(key, "variable:") {
					output[key] = value
				}
			}
			if variableName := strings.TrimSpace(firstNonEmptyString(field["variableName"], field["saveTo"])); variableName != "" && fieldOutput["value"] != nil {
				output["variable:"+variableName] = fieldOutput["value"]
			}
			fieldOutputs = append(fieldOutputs, map[string]interface{}{
				"index":       index + 1,
				"id":          firstNonEmptyString(field["id"], field["fieldId"]),
				"label":       firstNonEmptyString(field["label"], field["name"], field["placeholder"], fmt.Sprintf("控件 %d", index+1)),
				"groupName":   firstNonEmptyString(field["groupName"], field["name"], rpaDesignerMapFromAny(field["formPreview"])["name"]),
				"selector":    selector,
				"findBy":      firstNonEmptyString(field["findBy"], "cssSelector"),
				"type":        firstNonEmptyString(field["type"], "text-field"),
				"ok":          true,
				"value":       fieldOutput["value"],
				"filledCount": fieldOutput["filledCount"],
				"inputMethod": fieldOutput["inputMethod"],
				"selected":    fieldOutput["selected"],
				"checked":     fieldOutput["checked"],
				"changed":     fieldOutput["changed"],
				"clickMethod": fieldOutput["clickMethod"],
				"warning":     fieldOutput["warning"],
				"source":      firstNonEmptyString(field["valueSource"], "text"),
			})
		}
		output["fields"] = fieldOutputs
		return output, nil
	}
	return a.rpaDesignerRunSingleForm(ctx, session, config, runCtx)
}

func rpaDesignerFormFieldConfigs(value any) []map[string]any {
	items := anySliceFromAny(value)
	fields := make([]map[string]any, 0, len(items))
	for _, item := range items {
		field := rpaDesignerMapFromAny(item)
		if len(field) == 0 {
			continue
		}
		if strings.TrimSpace(firstNonEmptyString(field["selector"], field["cssSelector"], field["xpath"])) == "" {
			continue
		}
		// 拾取器可能把表单标签的包裹层也保存成一个字段。若它明确不是表单控件且没有任何值，
		// 运行时跳过它，避免它在验证码等真实输入控件之后用空值再次清空页面。
		if rpaDesignerFormFieldIsNonInteractiveWrapper(field) {
			continue
		}
		fields = append(fields, field)
	}
	return fields
}

func rpaDesignerFormFieldIsNonInteractiveWrapper(field map[string]any) bool {
	preview := rpaDesignerMapFromAny(field["formPreview"])
	if len(preview) == 0 || rpaDesignerConfigBool(preview, "isFormControl", true) || rpaDesignerConfigBool(preview, "contentEditable", false) {
		return false
	}
	tagName := strings.ToLower(strings.TrimSpace(firstNonEmptyString(preview["tagName"], preview["tag"])))
	if tagName == "" || tagName == "input" || tagName == "textarea" || tagName == "select" || tagName == "button" {
		return false
	}
	source := strings.ToLower(strings.TrimSpace(firstNonEmptyString(field["valueSource"], field["inputSource"])))
	if source != "" && source != "text" && source != "manual" {
		return false
	}
	return strings.TrimSpace(stringFromAny(field["value"])) == ""
}

func (a *App) rpaDesignerRunSingleForm(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	execConfig = rpaDesignerResolveFormInputValue(execConfig, runCtx)
	if errMessage := strings.TrimSpace(stringFromAny(execConfig["__resolveError"])); errMessage != "" {
		return nil, fmt.Errorf("%s", errMessage)
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerFormsExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "表单操作失败"))
	}
	if expectedValue, needsFallback := rpaDesignerFormsNeedCDPFallback(execConfig, output); needsFallback {
		fallbackOutput, fallbackErr := a.rpaDesignerFillFormValueWithCDP(ctx, session.DebugPort, target, execConfig, expectedValue)
		if fallbackErr != nil {
			return nil, fallbackErr
		}
		for key, item := range fallbackOutput {
			output[key] = item
		}
	}
	if completion := rpaDesignerCompleteEmailCodeInput(runCtx, execConfig); completion != nil {
		for key, item := range completion {
			output[key] = item
		}
	}
	if completion := rpaDesignerCompleteSMSCodeInput(runCtx, execConfig); completion != nil {
		for key, item := range completion {
			output[key] = item
		}
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" && output["value"] != nil {
		output["variable:"+variableName] = output["value"]
	}
	delayMS := rpaDesignerConfigInt(config, "delay", 0)
	if delayMS > 0 {
		timer := time.NewTimer(time.Duration(delayMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunGetText(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	switch rpaDesignerGetTextCaptureMode(execConfig) {
	case "detail-fields":
		return a.rpaDesignerRunGetTextDetailFields(ctx, session, target, execConfig, meta, runCtx)
	case "dynamic":
		return a.rpaDesignerRunGetTextDynamicCapture(ctx, session, target, execConfig, meta, runCtx)
	}
	listCaptures := rpaDesignerListCaptureConfigs(execConfig)
	if len(listCaptures) > 0 {
		useNodeSaveTargetFallback := len(anySliceFromAny(execConfig["listCaptures"])) == 0
		output := map[string]interface{}{
			"ok":           true,
			"captureCount": len(listCaptures),
			"captures":     []map[string]interface{}{},
			"rows":         []map[string]interface{}{},
			"count":        0,
		}
		captureOutputs := []map[string]interface{}{}
		allRows := []map[string]interface{}{}
		table := rpaDesignerRunTable(runCtx)
		tableTouched := false
		for index, listConfig := range listCaptures {
			waitSelector, waitFindBy := rpaDesignerListCaptureWaitSelector(listConfig, execConfig)
			if waitSelector != "" {
				if err := rpaDesignerWaitResolvedSelector(ctx, session.DebugPort, target, execConfig, waitSelector, waitFindBy, true); err != nil {
					return nil, err
				}
			}
			captureExecConfig := cloneAnyMap(execConfig)
			captureExecConfig["listCapture"] = listConfig
			value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerListCaptureExpression(captureExecConfig), true)
			if err != nil {
				return nil, err
			}
			captureOutput := rpaDesignerMapFromAny(value)
			if !rpaDesignerOutputOK(captureOutput) {
				return nil, fmt.Errorf("%s", rpaDesignerOutputError(captureOutput, "列表采集失败"))
			}
			rows := rpaDesignerRowsFromAny(captureOutput["rows"])
			outputMode := strings.TrimSpace(rpaDesignerConfigString(listConfig, "outputMode", "table"))
			variableName := strings.TrimSpace(rpaDesignerConfigString(listConfig, "variableName", ""))
			if variableName == "" {
				variableName = strings.TrimSpace(rpaDesignerConfigString(listConfig, "listId", "items"))
			}
			if outputMode == "variable" || outputMode == "both" || (useNodeSaveTargetFallback && rpaDesignerConfigBool(config, "assignVariable", false)) {
				output["variable:"+variableName] = rows
			}
			if outputMode == "table" || outputMode == "both" || (useNodeSaveTargetFallback && rpaDesignerConfigBool(config, "saveData", false)) {
				for _, row := range rows {
					table = append(table, row)
				}
				tableTouched = true
			}
			captureOutput["index"] = index + 1
			captureOutput["listId"] = firstNonEmptyString(stringFromAny(listConfig["listId"]), variableName)
			captureOutput["variableName"] = variableName
			captureOutput["outputMode"] = outputMode
			captureOutputs = append(captureOutputs, captureOutput)
			allRows = append(allRows, rows...)
		}
		if tableTouched {
			rpaDesignerSetRunTable(runCtx, table)
			output["variable:__table"] = table
			output["tableRows"] = len(table)
		}
		output["captures"] = captureOutputs
		output["rows"] = allRows
		output["count"] = len(allRows)
		return rpaDesignerAttachFrameAwareOutput(output, meta), nil
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerGetTextExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "获取内容失败"))
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = output["text"]
	}
	if rpaDesignerConfigBool(config, "saveData", false) {
		column := strings.TrimSpace(rpaDesignerConfigString(config, "dataColumn", "text"))
		table := rpaDesignerSaveHTTPDataToTable(runCtx, column, output["text"])
		output["variable:__table"] = table
		output["tableRows"] = len(table)
		output["dataColumn"] = column
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func rpaDesignerGetTextCaptureMode(config map[string]any) string {
	mode := strings.TrimSpace(strings.ToLower(firstNonEmptyString(config["captureMode"], config["mode"], config["contentCaptureMode"])))
	switch mode {
	case "detail", "details", "detail-field", "detail-fields":
		return "detail-fields"
	case "dynamic", "dynamic-capture", "sku", "sku-capture":
		return "dynamic"
	}
	if mode != "" {
		return ""
	}
	if dynamic := anyMapFromAny(config["dynamicCapture"]); len(dynamic) > 0 {
		if (dynamic["enabled"] == nil || boolFromAny(dynamic["enabled"])) && rpaDesignerDynamicCaptureConfigMeaningful(dynamic) {
			return "dynamic"
		}
	}
	if fields := rpaDesignerDetailFieldConfigs(config); len(fields) > 0 {
		return "detail-fields"
	}
	return ""
}

func rpaDesignerDynamicCaptureConfigMeaningful(dynamic map[string]interface{}) bool {
	if len(anySliceFromAny(dynamic["actionGroups"])) > 0 || len(anySliceFromAny(dynamic["captureFields"])) > 0 {
		return true
	}
	for _, key := range []string{"optionSelector", "selector", "groupSelector", "waitForChangeSelector"} {
		if strings.TrimSpace(stringFromAny(dynamic[key])) != "" {
			return true
		}
	}
	return false
}

func rpaDesignerDetailFieldConfigs(config map[string]any) []map[string]any {
	out := []map[string]any{}
	for _, item := range anySliceFromAny(config["detailFields"]) {
		field := rpaDesignerMapFromAny(item)
		if rpaDesignerDetailFieldEnabled(field) {
			out = append(out, field)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, item := range anySliceFromAny(config["fields"]) {
		field := rpaDesignerMapFromAny(item)
		if rpaDesignerDetailFieldEnabled(field) {
			out = append(out, field)
		}
	}
	return out
}

func rpaDesignerDetailFieldEnabled(field map[string]any) bool {
	if len(field) == 0 {
		return false
	}
	if enabled, ok := field["enabled"]; ok && !boolFromAny(enabled) {
		return false
	}
	return strings.TrimSpace(firstNonEmptyString(field["name"], field["dataColumn"], field["selector"], field["attributeName"])) != ""
}

func (a *App) rpaDesignerRunGetTextDetailFields(ctx context.Context, session *rpaDesignerTargetSession, target windowSyncTarget, config map[string]any, meta map[string]interface{}, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTargetWithRetry(ctx, session.DebugPort, target, rpaDesignerDetailFieldsExpression(config), true, rpaDesignerDetailFieldsCommandTimeout(config))
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "详情字段采集失败"))
	}
	details := anyMapFromAny(output["details"])
	saveTo := strings.TrimSpace(firstNonEmptyString(config["saveTo"], config["detailVariableName"], config["variableName"]))
	if saveTo == "" {
		saveTo = "lastDetail"
	}
	output["captureMode"] = "detail-fields"
	output["variable:"+saveTo] = details
	output["variable:__lastDetail"] = details
	detailResult := rpaDesignerBuildDetailResult(runCtx, details, nil)
	output["detailResult"] = detailResult
	output["variable:__lastDetailResult"] = detailResult
	outputMode := strings.TrimSpace(strings.ToLower(firstNonEmptyString(config["outputMode"], config["appendMode"])))
	if outputMode == "" && rpaDesignerConfigBool(config, "saveData", false) {
		outputMode = "table"
	}
	if outputMode == "table" || outputMode == "both" || outputMode == "variable-and-table" {
		table := rpaDesignerRunTable(runCtx)
		table = append(table, details)
		rpaDesignerSetRunTable(runCtx, table)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
	}
	if rpaDesignerConfigBool(config, "appendDetailResult", false) {
		results := rpaDesignerAppendDetailResult(runCtx, detailResult)
		output["variable:__detailResults"] = results
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunGetTextDynamicCapture(ctx context.Context, session *rpaDesignerTargetSession, target windowSyncTarget, config map[string]any, meta map[string]interface{}, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runConfig := rpaDesignerDynamicCaptureConfigForRun(config, runCtx)
	timeout := rpaDesignerDynamicCaptureCommandTimeout(runConfig)
	execConfig := rpaDesignerDynamicCaptureConfigWithRuntimeBudget(runConfig, timeout)
	value, err := rpaDesignerEvaluateValueOnTargetWithRetry(ctx, session.DebugPort, target, rpaDesignerDynamicCaptureExpression(execConfig), true, timeout)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "联动采集失败"))
	}
	rows := rpaDesignerApplyDynamicCaptureDiagnostics(output, execConfig)
	details := anyMapFromAny(runCtxValue(runCtx, "__lastDetail"))
	currentTarget := rpaDesignerCurrentClickTarget(runCtx)
	rows = rpaDesignerMergeDynamicRows(rows, currentTarget, details)
	output["captureMode"] = "dynamic"
	output["rows"] = rows
	output["skus"] = rows
	output["count"] = len(rows)
	saveTo := strings.TrimSpace(firstNonEmptyString(config["saveTo"], config["skuVariableName"], config["variableName"]))
	if saveTo == "" {
		saveTo = "skus"
	}
	output["variable:"+saveTo] = rows
	output["variable:__lastSkus"] = rows
	detailResult := rpaDesignerBuildDetailResult(runCtx, details, rows)
	output["detailResult"] = detailResult
	output["variable:__lastDetailResult"] = detailResult
	results := rpaDesignerAppendDetailResult(runCtx, detailResult)
	output["variable:__detailResults"] = results
	appendMode := strings.TrimSpace(strings.ToLower(firstNonEmptyString(config["appendMode"], config["outputMode"])))
	if appendMode == "" {
		appendMode = strings.TrimSpace(strings.ToLower(firstNonEmptyString(anyMapFromAny(execConfig["dynamicCapture"])["appendMode"], "variable")))
	}
	if appendMode == "table" || appendMode == "both" || appendMode == "variable-and-table" || rpaDesignerConfigBool(config, "saveData", false) {
		table := rpaDesignerRunTable(runCtx)
		table = append(table, rows...)
		rpaDesignerSetRunTable(runCtx, table)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func rpaDesignerApplyDynamicCaptureDiagnostics(output map[string]interface{}, config map[string]any) []map[string]interface{} {
	rows := rpaDesignerRowsFromAny(output["rows"])
	if len(rows) == 0 {
		return rows
	}
	dynamic := anyMapFromAny(config["dynamicCapture"])
	requireChange := rpaDesignerConfigBool(dynamic, "requireChangeConfirmation", rpaDesignerConfigBool(config, "requireChangeConfirmation", false))
	logs := rpaDesignerMapList(output["comboLogs"])
	diagnostics := map[string]interface{}{
		"combinationCount":     len(rows),
		"requireChange":        requireChange,
		"confirmedChangeCount": 0,
		"unchangedCount":       0,
		"timedOutChangeCount":  0,
		"skippedChangeCount":   0,
		"disabledCount":        0,
		"fieldFallbackUses":    0,
		"priceFallbackUses":    0,
	}
	priceSourceCounts := map[string]int{}
	warningCount := 0
	for index, row := range rows {
		if row == nil {
			continue
		}
		var log map[string]any
		if index < len(logs) {
			log = logs[index]
		}
		waitInfo := anyMapFromAny(log["wait"])
		changed := boolFromAny(waitInfo["changed"])
		skipped := boolFromAny(waitInfo["skipped"])
		timedOut := boolFromAny(waitInfo["timedOut"])
		mode := strings.TrimSpace(firstNonEmptyString(waitInfo["mode"], dynamic["waitForChangeMode"], config["waitForChangeMode"]))
		if mode == "" {
			mode = "text-change"
		}
		disabled := boolFromAny(row["disabled"]) || boolFromAny(log["disabled"])
		if disabled {
			diagnostics["disabledCount"] = intFromAny(diagnostics["disabledCount"]) + 1
		}
		row["__changeConfirmed"] = changed
		row["__changeMode"] = mode
		row["__changeSkipped"] = skipped
		row["__changeTimedOut"] = timedOut
		if beforeValue := rpaDesignerDynamicChangeSnapshotValue(waitInfo["before"]); beforeValue != "" {
			row["__changeBeforeValue"] = beforeValue
		}
		if afterValue := rpaDesignerDynamicChangeSnapshotValue(waitInfo["after"]); afterValue != "" {
			row["__changeAfterValue"] = afterValue
		}
		if changed {
			diagnostics["confirmedChangeCount"] = intFromAny(diagnostics["confirmedChangeCount"]) + 1
		} else if skipped {
			diagnostics["skippedChangeCount"] = intFromAny(diagnostics["skippedChangeCount"]) + 1
		} else if !disabled {
			diagnostics["unchangedCount"] = intFromAny(diagnostics["unchangedCount"]) + 1
		}
		if timedOut {
			diagnostics["timedOutChangeCount"] = intFromAny(diagnostics["timedOutChangeCount"]) + 1
		}
		if requireChange && !changed && !disabled && strings.TrimSpace(firstNonEmptyString(row["__actionError"])) == "" {
			warning := rpaDesignerDynamicChangeWarning(mode, skipped, timedOut)
			row["__changeWarning"] = warning
			warningCount++
		}

		fieldSources := []map[string]interface{}{}
		for _, field := range rpaDesignerMapList(log["fields"]) {
			name := strings.TrimSpace(firstNonEmptyString(field["name"], field["dataColumn"], field["key"]))
			matchedSelector := strings.TrimSpace(firstNonEmptyString(field["matchedSelector"], field["selector"]))
			fallbackUsed := boolFromAny(field["fallbackUsed"])
			fallbackIndex := intFromAnyWithDefault(field["fallbackIndex"], -1)
			targetCount := intFromAny(field["targetCount"])
			source := map[string]interface{}{
				"name":            name,
				"matchedSelector": matchedSelector,
				"matchedFindBy":   firstNonEmptyString(field["matchedFindBy"], field["findBy"]),
				"fallbackUsed":    fallbackUsed,
				"fallbackIndex":   fallbackIndex,
				"targetCount":     targetCount,
			}
			fieldSources = append(fieldSources, source)
			if fallbackUsed {
				diagnostics["fieldFallbackUses"] = intFromAny(diagnostics["fieldFallbackUses"]) + 1
			}
			if rpaDesignerDynamicFieldLooksLikePrice(name) {
				if rawPrice := strings.TrimSpace(rpaDesignerConditionComparableString(row[name])); rawPrice != "" {
					if normalizedPrice := rpaDesignerNormalizeDynamicPriceText(rawPrice); normalizedPrice != "" && normalizedPrice != rawPrice {
						row["__raw"+name] = rawPrice
						row[name] = normalizedPrice
						if _, ok := row["price"]; !ok {
							row["price"] = normalizedPrice
						}
					}
				}
				row["__priceSourceField"] = name
				row["__priceSourceSelector"] = matchedSelector
				row["__priceSourceFallbackUsed"] = fallbackUsed
				row["__priceSourceFallbackIndex"] = fallbackIndex
				row["__priceSourceTargetCount"] = targetCount
				if fallbackUsed {
					diagnostics["priceFallbackUses"] = intFromAny(diagnostics["priceFallbackUses"]) + 1
				}
				if matchedSelector != "" {
					priceSourceCounts[matchedSelector]++
				}
			}
		}
		if len(fieldSources) > 0 {
			row["__fieldSources"] = fieldSources
		}
	}
	diagnostics["warningCount"] = warningCount
	diagnostics["priceSourceSelectors"] = rpaDesignerDynamicPriceSourceSummary(priceSourceCounts)
	output["dynamicDiagnostics"] = diagnostics
	output["rows"] = rows
	output["skus"] = rows
	if requireChange && warningCount > 0 {
		rpaDesignerAppendOutputWarning(output, fmt.Sprintf("有 %d 个规格组合未确认价格/库存变化，请检查变化检测选择器、等待时间或规格按钮 selector", warningCount))
	}
	return rows
}

func rpaDesignerDynamicChangeSnapshotValue(value any) string {
	snapshot := anyMapFromAny(value)
	if len(snapshot) == 0 {
		return ""
	}
	text := strings.TrimSpace(rpaDesignerConditionComparableString(snapshot["value"]))
	if text == "" {
		text = strings.TrimSpace(firstNonEmptyString(snapshot["url"]))
	}
	if text == "" {
		return ""
	}
	return rpaDesignerTruncate(text, 240)
}

func rpaDesignerDynamicChangeWarning(mode string, skipped bool, timedOut bool) string {
	mode = strings.TrimSpace(mode)
	if skipped {
		return "规格点击后未执行变化检测；请配置价格/库存变化选择器，或改用固定等待并关闭要求确认变化"
	}
	if timedOut {
		return "规格点击后等待变化超时；请增加等待变化超时，或检查价格/库存变化选择器"
	}
	if mode == "" {
		mode = "text-change"
	}
	return "规格点击后未检测到变化；请检查变化检测方式 " + mode + "、选择器和点击目标是否正确"
}

func rpaDesignerDynamicFieldLooksLikePrice(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	for _, token := range []string{"价格", "售价", "现价", "金额", "券后", "到手价", "price", "amount"} {
		if strings.Contains(name, strings.ToLower(token)) {
			return true
		}
	}
	return false
}

func rpaDesignerNormalizeDynamicPriceText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	currencyPattern := regexp.MustCompile(`[￥¥]\s*([0-9]+(?:\.[0-9]+)?)`)
	if matches := currencyPattern.FindAllStringSubmatch(value, -1); len(matches) > 0 {
		return "￥" + matches[0][1]
	}
	decimalPattern := regexp.MustCompile(`(?:^|[^\d])([0-9]+(?:\.[0-9]{1,2}))(?:[^\d]|$)`)
	if matches := decimalPattern.FindAllStringSubmatch(value, -1); len(matches) > 0 {
		return matches[0][1]
	}
	integerPattern := regexp.MustCompile(`(?:^|[^\d])([1-9][0-9]{0,5})(?:[^\d]|$)`)
	if matches := integerPattern.FindAllStringSubmatch(value, -1); len(matches) > 0 {
		return matches[0][1]
	}
	return ""
}

func rpaDesignerDynamicPriceSourceSummary(counts map[string]int) []map[string]interface{} {
	if len(counts) == 0 {
		return []map[string]interface{}{}
	}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] == counts[keys[j]] {
			return keys[i] < keys[j]
		}
		return counts[keys[i]] > counts[keys[j]]
	})
	out := make([]map[string]interface{}, 0, len(keys))
	for _, key := range keys {
		out = append(out, map[string]interface{}{"selector": key, "count": counts[key]})
	}
	return out
}

func rpaDesignerAppendOutputWarning(output map[string]interface{}, warning string) {
	warning = strings.TrimSpace(warning)
	if output == nil || warning == "" {
		return
	}
	for _, existing := range anySliceFromAny(output["warnings"]) {
		if strings.TrimSpace(rpaDesignerConditionComparableString(existing)) == warning {
			return
		}
	}
	warnings := anySliceFromAny(output["warnings"])
	warnings = append(warnings, warning)
	output["warnings"] = warnings
	if strings.TrimSpace(firstNonEmptyString(output["warning"])) == "" {
		output["warning"] = warning
	}
}

func rpaDesignerDetailFieldsCommandTimeout(config map[string]any) time.Duration {
	fields := rpaDesignerDetailFieldConfigs(config)
	if len(fields) == 0 {
		return cdpPooledCommandTimeout
	}
	explicitTimeoutMS := rpaDesignerConfigInt(config, "detailFieldsTimeoutMs", 0)
	if explicitTimeoutMS > 0 {
		return time.Duration(explicitTimeoutMS) * time.Millisecond
	}
	defaultFieldTimeoutMS := rpaDesignerConfigInt(config, "detailFieldWaitTimeoutMs", rpaDesignerConfigInt(config, "waitSelectorTimeout", 5000))
	if defaultFieldTimeoutMS <= 0 {
		defaultFieldTimeoutMS = 5000
	}
	waitingFields := 0
	for _, field := range fields {
		if rpaDesignerDetailFieldShouldWait(field, config) {
			waitingFields++
		}
	}
	if waitingFields == 0 {
		return cdpPooledCommandTimeout
	}
	timeoutMS := waitingFields*defaultFieldTimeoutMS + 10000
	if timeoutMS < 15000 {
		timeoutMS = 15000
	}
	return time.Duration(timeoutMS) * time.Millisecond
}

func rpaDesignerDetailFieldShouldWait(field map[string]any, config map[string]any) bool {
	if value, ok := field["waitForSelector"]; ok {
		return boolFromAny(value)
	}
	if value, ok := field["waitForField"]; ok {
		return boolFromAny(value)
	}
	if value, ok := config["waitForDetailFields"]; ok && !boolFromAny(value) {
		return false
	}
	if boolFromAny(config["waitForDetailFields"]) || boolFromAny(config["waitForSelector"]) {
		return true
	}
	return boolFromAny(field["required"])
}

func rpaDesignerDynamicCaptureConfigForRun(config map[string]any, runCtx *rpaDesignerRunContext) map[string]any {
	out := cloneAnyMap(config)
	if !rpaDesignerRunContextInClickDetailLoop(runCtx) {
		return out
	}
	dynamic := cloneAnyMap(anyMapFromAny(out["dynamicCapture"]))
	if len(dynamic) == 0 {
		dynamic = map[string]any{}
	}
	if rpaDesignerConfigInt(dynamic, "runtimeBudgetMs", rpaDesignerConfigInt(out, "dynamicRuntimeBudgetMs", 0)) <= 0 {
		dynamic["runtimeBudgetMs"] = 18000
	}
	if rpaDesignerConfigInt(dynamic, "timeoutMs", rpaDesignerConfigInt(out, "dynamicTimeoutMs", 0)) <= 0 {
		dynamic["timeoutMs"] = 22000
	}
	if rpaDesignerConfigInt(dynamic, "adaptiveChangeTimeoutMs", 0) <= 0 {
		dynamic["adaptiveChangeTimeoutMs"] = 250
	}
	if _, ok := dynamic["adaptiveChangeWaitAfterTimeouts"]; !ok {
		dynamic["adaptiveChangeWaitAfterTimeouts"] = 1
	}
	if _, ok := dynamic["betweenOptionWaitMs"]; !ok {
		dynamic["betweenOptionWaitMs"] = 120
	}
	out["dynamicCapture"] = dynamic
	out["longLoopDynamicBudget"] = true
	return out
}

func rpaDesignerRunContextInClickDetailLoop(runCtx *rpaDesignerRunContext) bool {
	if runCtx == nil || runCtx.Variables == nil {
		return false
	}
	current := rpaDesignerCurrentClickTarget(runCtx)
	if len(current) == 0 {
		return false
	}
	if strings.TrimSpace(firstNonEmptyString(current["poolId"])) == "" && strings.TrimSpace(firstNonEmptyString(current["detailUrl"], current["href"], current["normalizedUrl"])) == "" {
		return false
	}
	pools := rpaDesignerClickTargetPools(runCtx)
	for _, rawPool := range pools {
		pool := anyMapFromAny(rawPool)
		if len(anySliceFromAny(pool["targets"])) > 1 {
			return true
		}
	}
	return false
}

func rpaDesignerDynamicCaptureCommandTimeout(config map[string]any) time.Duration {
	dynamic := anyMapFromAny(config["dynamicCapture"])
	maxCombinations := rpaDesignerConfigInt(dynamic, "maxCombinations", rpaDesignerConfigInt(config, "maxCombinations", 200))
	if maxCombinations <= 0 {
		maxCombinations = 1
	}
	waitMS := rpaDesignerConfigInt(dynamic, "waitAfterActionMs", rpaDesignerConfigInt(config, "waitAfterActionMs", 500))
	if waitMS < 0 {
		waitMS = 0
	}
	timeoutMS := rpaDesignerConfigInt(dynamic, "timeoutMs", rpaDesignerConfigInt(config, "dynamicTimeoutMs", 0))
	if timeoutMS <= 0 {
		timeoutMS = maxCombinations*(waitMS+250) + 10000
		if timeoutMS > 60000 {
			timeoutMS = 60000
		}
	}
	if timeoutMS < 15000 {
		timeoutMS = 15000
	}
	return time.Duration(timeoutMS) * time.Millisecond
}

func rpaDesignerDynamicCaptureConfigWithRuntimeBudget(config map[string]any, timeout time.Duration) map[string]any {
	out := cloneAnyMap(config)
	dynamic := cloneAnyMap(anyMapFromAny(out["dynamicCapture"]))
	if len(dynamic) == 0 {
		dynamic = map[string]any{}
	}
	if rpaDesignerConfigInt(dynamic, "runtimeBudgetMs", rpaDesignerConfigInt(out, "dynamicRuntimeBudgetMs", 0)) <= 0 {
		budgetMS := int(timeout.Milliseconds()) - 2500
		if budgetMS < 8000 {
			budgetMS = 8000
		}
		dynamic["runtimeBudgetMs"] = budgetMS
	}
	out["dynamicCapture"] = dynamic
	return out
}

func runCtxValue(runCtx *rpaDesignerRunContext, key string) interface{} {
	if runCtx == nil {
		return nil
	}
	if runCtx.Variables != nil {
		if value, ok := runCtx.Variables[key]; ok {
			return value
		}
	}
	if runCtx.LastOutput != nil {
		if value, ok := runCtx.LastOutput[key]; ok {
			return value
		}
	}
	return nil
}

func rpaDesignerCurrentClickTarget(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if current := anyMapFromAny(runCtxValue(runCtx, "__lastClickTarget")); len(current) > 0 {
		return current
	}
	if runCtx != nil {
		if current := anyMapFromAny(runCtx.LastOutput["currentTarget"]); len(current) > 0 {
			return current
		}
	}
	return map[string]interface{}{}
}

func rpaDesignerBuildDetailResult(runCtx *rpaDesignerRunContext, details map[string]interface{}, skus []map[string]interface{}) map[string]interface{} {
	currentTarget := rpaDesignerCurrentClickTarget(runCtx)
	result := map[string]interface{}{
		"target":  currentTarget,
		"details": details,
		"skus":    skus,
	}
	rpaDesignerApplyClickTargetAliases(result, currentTarget)
	for _, key := range []string{"itemId", "skuId", "detailUrl", "href", "normalizedUrl", "title", "text", "rowIndex", "price", "sales", "shop", "listTitle", "listPrice", "listSales", "listShop"} {
		if value := currentTarget[key]; value != nil && strings.TrimSpace(rpaDesignerConditionComparableString(value)) != "" {
			rpaDesignerAssignIfMissing(result, key, value)
		}
	}
	return result
}

func rpaDesignerAppendDetailResult(runCtx *rpaDesignerRunContext, result map[string]interface{}) []interface{} {
	if runCtx == nil {
		return []interface{}{result}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	results := anySliceFromAny(runCtx.Variables["__detailResults"])
	results = append(results, result)
	runCtx.Variables["__detailResults"] = results
	return results
}

func rpaDesignerMergeDynamicRows(rows []map[string]interface{}, currentTarget map[string]interface{}, details map[string]interface{}) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		merged := map[string]interface{}{}
		rpaDesignerApplyClickTargetAliases(merged, currentTarget)
		for key, value := range currentTarget {
			switch key {
			case "text":
				rpaDesignerAssignIfMissing(merged, "listTitle", value)
			case "title":
				rpaDesignerAssignIfMissing(merged, "listTitle", value)
			case "href":
				rpaDesignerAssignIfMissing(merged, "detailUrl", value)
			case "rowIndex":
				rpaDesignerAssignIfMissing(merged, "sourceRowIndex", value)
			default:
				rpaDesignerAssignIfMissing(merged, key, value)
			}
		}
		for key, value := range details {
			rpaDesignerAssignIfMissing(merged, key, value)
		}
		for key, value := range row {
			merged[key] = value
		}
		out = append(out, merged)
	}
	return out
}

func rpaDesignerApplyClickTargetAliases(row map[string]interface{}, target map[string]interface{}) {
	if row == nil || len(target) == 0 {
		return
	}
	for key, value := range target {
		switch strings.TrimSpace(key) {
		case "text", "title", "name", "商品名", "标题", "名称", "key":
			rpaDesignerAssignIfMissing(row, "listTitle", value)
		case "href", "url", "normalizedUrl", "detailUrl", "directUrl", "link", "linkUrl", "targetUrl", "详情链接", "商品链接", "链接", "详情页", "详情页URL", "商品URL":
			rpaDesignerAssignIfMissing(row, "detailUrl", value)
		case "rowIndex", "sourceRowIndex":
			rpaDesignerAssignIfMissing(row, "sourceRowIndex", value)
		case "price", "listPrice", "列表价格", "列表价", "key2":
			rpaDesignerAssignIfMissing(row, "listPrice", value)
		case "sales", "listSales", "销量", "月销量", "成交量", "key3":
			rpaDesignerAssignIfMissing(row, "listSales", value)
		case "shop", "listShop", "店铺", "店铺名", "卖家":
			rpaDesignerAssignIfMissing(row, "listShop", value)
		}
	}
}

func rpaDesignerAssignIfMissing(row map[string]interface{}, key string, value interface{}) {
	key = strings.TrimSpace(key)
	if key == "" || value == nil {
		return
	}
	if _, exists := row[key]; exists {
		return
	}
	row[key] = value
}

func (a *App) rpaDesignerCaptureGetContentSnapshot(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	listCaptures := rpaDesignerListCaptureConfigs(execConfig)
	if len(listCaptures) > 0 {
		output := map[string]interface{}{
			"ok":           true,
			"captureCount": len(listCaptures),
			"captures":     []map[string]interface{}{},
			"rows":         []map[string]interface{}{},
			"count":        0,
		}
		captureOutputs := []map[string]interface{}{}
		allRows := []map[string]interface{}{}
		for index, listConfig := range listCaptures {
			waitSelector, waitFindBy := rpaDesignerListCaptureWaitSelector(listConfig, execConfig)
			if waitSelector != "" {
				if err := rpaDesignerWaitResolvedSelector(ctx, session.DebugPort, target, execConfig, waitSelector, waitFindBy, true); err != nil {
					return nil, err
				}
			}
			captureExecConfig := cloneAnyMap(execConfig)
			captureExecConfig["listCapture"] = listConfig
			value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerListCaptureExpression(captureExecConfig), true)
			if err != nil {
				return nil, err
			}
			captureOutput := rpaDesignerMapFromAny(value)
			if !rpaDesignerOutputOK(captureOutput) {
				return nil, fmt.Errorf("%s", rpaDesignerOutputError(captureOutput, "列表采集失败"))
			}
			rows := rpaDesignerRowsFromAny(captureOutput["rows"])
			outputMode := strings.TrimSpace(rpaDesignerConfigString(listConfig, "outputMode", "table"))
			variableName := strings.TrimSpace(rpaDesignerConfigString(listConfig, "variableName", ""))
			if variableName == "" {
				variableName = strings.TrimSpace(rpaDesignerConfigString(listConfig, "listId", "items"))
			}
			captureOutput["index"] = index + 1
			captureOutput["listId"] = firstNonEmptyString(stringFromAny(listConfig["listId"]), variableName)
			captureOutput["variableName"] = variableName
			captureOutput["outputMode"] = outputMode
			captureOutputs = append(captureOutputs, captureOutput)
			allRows = append(allRows, rows...)
		}
		output["captures"] = captureOutputs
		output["rows"] = allRows
		output["count"] = len(allRows)
		return rpaDesignerAttachFrameAwareOutput(output, meta), nil
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerGetTextExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "获取内容失败"))
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunElementExists(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	tryCount := rpaDesignerConfigInt(config, "tryCount", 1)
	if tryCount <= 0 {
		tryCount = 1
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 500)
	if timeoutMS < 100 {
		timeoutMS = 100
	}
	var exists bool
	var lastErr error
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	for attempt := 0; attempt < tryCount; attempt++ {
		exists, lastErr = rpaDesignerSelectorExists(ctx, session.DebugPort, target, execConfig, timeoutMS)
		if exists || lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	mode := strings.TrimSpace(rpaDesignerConfigString(config, "existsMode", "exists"))
	if mode == "" {
		mode = strings.TrimSpace(rpaDesignerConfigString(config, "conditionMode", "exists"))
	}
	modeLabel := "元素存在"
	switch mode {
	case "visible":
		modeLabel = "元素可见"
	case "text-contains", "text":
		modeLabel = "文本匹配"
	case "attribute-equals", "attribute":
		modeLabel = "属性匹配"
	case "count-gte", "count":
		modeLabel = "数量满足"
	}
	output := map[string]interface{}{"ok": true, "exists": exists, "conditionMode": mode}
	rpaDesignerSetControlFlowBranch(output, exists, modeLabel+"，走真分支", modeLabel+"不满足，走假分支")
	if !exists && rpaDesignerConfigBool(config, "throwError", false) {
		return output, fmt.Errorf("%s不满足: %s", modeLabel, rpaDesignerConfigString(config, "selector", ""))
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunElementScroll(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	execConfig = rpaDesignerNormalizeElementScrollConfig(execConfig)
	if runCtx != nil {
		execConfig["__runnerTimeoutMs"] = intFromAnyWithDefault(runCtx.Settings["runnerTimeoutMs"], 600000)
	}
	linkedNodeID, linkedNodeLabel, linkedNodeType, linkedConfig, hasLinkedGetContent := rpaDesignerLinkedGetContentFromScrollConfig(execConfig)
	delete(execConfig, "__linkedGetContent")
	if strings.TrimSpace(rpaDesignerConfigString(execConfig, "scrollTarget", "")) != "page" {
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
			return nil, err
		}
	}
	if hasLinkedGetContent {
		output, err := a.rpaDesignerRunElementScrollWithLinkedGetContent(ctx, session, target, execConfig, linkedNodeID, linkedNodeLabel, linkedNodeType, linkedConfig, runCtx)
		if err != nil {
			return nil, err
		}
		if !rpaDesignerOutputOK(output) {
			return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "滚动元素失败"))
		}
		rpaDesignerAnnotateScrollBranchOutput(output)
		return rpaDesignerAttachFrameAwareOutput(output, meta), nil
	}
	value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(session.DebugPort, target, rpaDesignerScrollExpression(execConfig), true, rpaDesignerScrollCommandTimeout(execConfig))
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "滚动元素失败"))
	}
	rpaDesignerAnnotateScrollBranchOutput(output)
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func rpaDesignerLinkedGetContentFromScrollConfig(config map[string]any) (string, string, string, map[string]any, bool) {
	raw := rpaDesignerOptionalMapFromAny(config["__linkedGetContent"])
	nodeID := strings.TrimSpace(stringFromAny(raw["nodeId"]))
	nodeType := strings.TrimSpace(stringFromAny(raw["nodeType"]))
	linkedConfig := anyMapFromAny(raw["config"])
	if nodeID == "" || len(linkedConfig) == 0 {
		return "", "", "", nil, false
	}
	nodeLabel := strings.TrimSpace(stringFromAny(raw["nodeLabel"]))
	if nodeLabel == "" {
		nodeLabel = nodeID
	}
	if nodeType == "" {
		nodeType = "get-text"
	}
	return nodeID, nodeLabel, nodeType, linkedConfig, true
}

func rpaDesignerNormalizeElementScrollConfig(config map[string]any) map[string]any {
	out := cloneAnyMap(config)
	strategy := strings.ToLower(strings.TrimSpace(firstNonEmptyString(out["scrollStrategy"], out["scrollMode"])))
	switch strategy {
	case "continuous", "keep-scrolling":
		out["scrollStrategy"] = "continuous"
		out["continuousScroll"] = true
	case "controlled", "control-flow", "control":
		out["scrollStrategy"] = "controlled"
		out["continuousScroll"] = false
	case "single", "once":
		out["scrollStrategy"] = "single"
		out["continuousScroll"] = false
	default:
		if boolFromAny(out["continuousScroll"]) {
			out["scrollStrategy"] = "continuous"
		} else {
			out["scrollStrategy"] = "single"
			out["continuousScroll"] = false
		}
	}
	return out
}

func rpaDesignerConfigUsesContinuousScroll(config map[string]any) bool {
	strategy := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["scrollStrategy"], config["scrollMode"])))
	switch strategy {
	case "continuous", "keep-scrolling":
		return true
	case "controlled", "control-flow", "control", "single", "once":
		return false
	default:
		return boolFromAny(config["continuousScroll"])
	}
}

func (a *App) rpaDesignerRunElementScrollWithLinkedGetContent(ctx context.Context, session *rpaDesignerTargetSession, scrollTarget windowSyncTarget, scrollConfig map[string]any, linkedNodeID string, linkedNodeLabel string, linkedNodeType string, linkedConfig map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	waitMS := rpaDesignerConfigInt(scrollConfig, "scrollWait", 500)
	if waitMS < 80 {
		waitMS = 80
	}
	maxIdleScrolls := rpaDesignerConfigInt(scrollConfig, "maxIdleScrolls", 2)
	if maxIdleScrolls < 0 {
		maxIdleScrolls = 2
	}
	maxScrollSteps := rpaDesignerConfigInt(scrollConfig, "maxScrollSteps", 1000)
	if maxScrollSteps < 0 {
		maxScrollSteps = 1000
	}
	configuredTimeoutMS := rpaDesignerConfigInt(scrollConfig, "scrollTimeout", 0)
	unboundedContinuousScroll := rpaDesignerConfigBool(scrollConfig, "__unboundedContinuousScroll", false) && (configuredTimeoutMS <= 0 || configuredTimeoutMS == 10000)
	timeoutMS := configuredTimeoutMS
	if unboundedContinuousScroll {
		timeoutMS = 0
	}
	linkedMode := "get-content"
	if strings.TrimSpace(linkedNodeType) == "event-click" && rpaDesignerClickMode(linkedConfig) == "collect-targets" {
		linkedMode = "click-targets"
	}
	listCaptures := rpaDesignerListCaptureConfigs(linkedConfig)
	useNodeSaveTargetFallback := len(anySliceFromAny(linkedConfig["listCaptures"])) == 0
	captureRecords := []map[string]interface{}{}
	captureErrors := []interface{}{}
	allRows := []map[string]interface{}{}
	allRowKeys := map[string]bool{}
	rowsByIndex := map[int][]map[string]interface{}{}
	rowKeysByIndex := map[int]map[string]bool{}
	textValues := []interface{}{}
	textKeys := map[string]bool{}
	clickPoolResetDone := false

	capture := func(stage string, iteration int) {
		record := map[string]interface{}{
			"stage":     stage,
			"iteration": iteration,
		}
		if linkedMode == "click-targets" {
			snapshot, err := a.rpaDesignerCaptureClickTargetsSnapshot(ctx, session, linkedNodeID, linkedConfig, runCtx, !clickPoolResetDone)
			clickPoolResetDone = true
			if err != nil {
				record["ok"] = false
				record["mode"] = "click-targets"
				record["error"] = err.Error()
				captureErrors = append(captureErrors, err.Error())
				captureRecords = append(captureRecords, record)
				return
			}
			record["ok"] = true
			record["mode"] = "click-targets"
			record["poolId"] = snapshot["poolId"]
			record["count"] = snapshot["count"]
			record["targetCount"] = snapshot["targetCount"]
			record["newTargets"] = snapshot["newTargetCount"]
			record["duplicateCount"] = snapshot["duplicateCount"]
			captureRecords = append(captureRecords, record)
			return
		}
		snapshot, err := a.rpaDesignerCaptureGetContentSnapshot(ctx, session, linkedConfig)
		if err != nil {
			record["ok"] = false
			record["error"] = err.Error()
			captureErrors = append(captureErrors, err.Error())
			captureRecords = append(captureRecords, record)
			return
		}
		record["ok"] = true
		if len(listCaptures) > 0 {
			totalRows := 0
			newRows := 0
			captureSummaries := []map[string]interface{}{}
			for _, rawCapture := range anySliceFromAny(snapshot["captures"]) {
				captureOutput := rpaDesignerMapFromAny(rawCapture)
				index := intFromAnyWithDefault(captureOutput["index"], len(captureSummaries)+1)
				if index <= 0 {
					index = len(captureSummaries) + 1
				}
				rows := rpaDesignerRowsFromAny(captureOutput["rows"])
				totalRows += len(rows)
				if rowKeysByIndex[index] == nil {
					rowKeysByIndex[index] = map[string]bool{}
				}
				var added int
				rowsByIndex[index], added = rpaDesignerAppendUniqueRows(rowsByIndex[index], rowKeysByIndex[index], rows)
				allRows, _ = rpaDesignerAppendUniqueRows(allRows, allRowKeys, rows)
				newRows += added
				captureSummaries = append(captureSummaries, map[string]interface{}{
					"index":        index,
					"listId":       captureOutput["listId"],
					"variableName": captureOutput["variableName"],
					"outputMode":   captureOutput["outputMode"],
					"count":        len(rows),
					"newRows":      added,
				})
			}
			record["captures"] = captureSummaries
			record["count"] = totalRows
			record["newRows"] = newRows
		} else {
			values := anySliceFromAny(snapshot["texts"])
			if len(values) == 0 {
				if text, ok := snapshot["text"]; ok {
					values = []interface{}{text}
				}
			}
			var added int
			textValues, added = rpaDesignerAppendUniqueValues(textValues, textKeys, values)
			record["count"] = len(values)
			record["newValues"] = added
		}
		captureRecords = append(captureRecords, record)
	}

	output := map[string]interface{}{
		"ok":          true,
		"target":      strings.TrimSpace(rpaDesignerConfigString(scrollConfig, "scrollTarget", "")),
		"selector":    rpaDesignerConfigString(scrollConfig, "selector", ""),
		"scrollX":     rpaDesignerConfigString(scrollConfig, "scrollX", "0"),
		"scrollY":     rpaDesignerConfigString(scrollConfig, "scrollY", "0"),
		"timeoutMs":   timeoutMS,
		"waitMs":      waitMS,
		"linkedMode":  linkedMode,
		"unbounded":   unboundedContinuousScroll,
		"strategy":    rpaDesignerConfigString(scrollConfig, "scrollStrategy", ""),
		"maxIdle":     maxIdleScrolls,
		"maxSteps":    maxScrollSteps,
		"pageScrollX": 0,
		"pageScrollY": 0,
	}
	if strings.TrimSpace(rpaDesignerConfigString(scrollConfig, "scrollTarget", "")) == "page" {
		output["target"] = "page"
	}

	if !rpaDesignerConfigBool(scrollConfig, "continuousScroll", false) {
		value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(session.DebugPort, scrollTarget, rpaDesignerScrollExpression(scrollConfig), true, rpaDesignerScrollCommandTimeout(scrollConfig))
		if err != nil {
			return nil, err
		}
		output = rpaDesignerMapFromAny(value)
		if !rpaDesignerOutputOK(output) {
			return output, nil
		}
		if err := rpaDesignerSleep(ctx, waitMS); err != nil {
			return nil, err
		}
		capture("after-scroll", 1)
		if linkedMode == "click-targets" {
			rpaDesignerApplyLinkedClickTargetsCaptureOutput(output, linkedNodeID, linkedNodeLabel, linkedConfig, captureRecords, captureErrors, runCtx)
			return output, nil
		}
		rpaDesignerApplyLinkedGetContentCaptureOutput(output, linkedNodeID, linkedNodeLabel, linkedConfig, listCaptures, useNodeSaveTargetFallback, captureRecords, captureErrors, allRows, rowsByIndex, textValues, runCtx)
		return output, nil
	}

	capture("initial", 0)
	startedAt := time.Now()
	iterations := 0
	stableRounds := 0
	reachedEnd := false
	timedOut := false
	stopReason := ""
	stepTimeout := time.Duration(waitMS+5000) * time.Millisecond
	if stepTimeout < 8*time.Second {
		stepTimeout = 8 * time.Second
	}
	for maxScrollSteps <= 0 || iterations < maxScrollSteps {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if timeoutMS > 0 && time.Since(startedAt) >= time.Duration(timeoutMS)*time.Millisecond {
			timedOut = true
			stopReason = "timeout"
			break
		}
		value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(session.DebugPort, scrollTarget, rpaDesignerScrollStepExpression(scrollConfig), true, stepTimeout)
		if err != nil {
			return nil, err
		}
		stepOutput := rpaDesignerMapFromAny(value)
		if !rpaDesignerOutputOK(stepOutput) {
			return stepOutput, nil
		}
		iterations++
		capture("scroll", iterations)
		output = stepOutput
		reachedEnd = boolFromAny(stepOutput["reachedEnd"])
		moved := boolFromAny(stepOutput["moved"])
		grew := boolFromAny(stepOutput["grew"])
		if reachedEnd && !moved && !grew {
			stableRounds++
		} else {
			stableRounds = 0
		}
		if maxIdleScrolls > 0 && stableRounds >= maxIdleScrolls {
			stopReason = "stable-boundary"
			break
		}
	}
	if stopReason == "" && maxScrollSteps > 0 && iterations >= maxScrollSteps {
		stopReason = "max-steps"
	}
	output["continuousScroll"] = true
	output["iterations"] = iterations
	output["timeoutMs"] = timeoutMS
	output["waitMs"] = waitMS
	output["unbounded"] = unboundedContinuousScroll
	output["timedOut"] = timedOut
	output["reachedEnd"] = reachedEnd
	output["stopReason"] = stopReason
	output["maxIdle"] = maxIdleScrolls
	output["maxSteps"] = maxScrollSteps
	if linkedMode == "click-targets" {
		rpaDesignerApplyLinkedClickTargetsCaptureOutput(output, linkedNodeID, linkedNodeLabel, linkedConfig, captureRecords, captureErrors, runCtx)
		return output, nil
	}
	rpaDesignerApplyLinkedGetContentCaptureOutput(output, linkedNodeID, linkedNodeLabel, linkedConfig, listCaptures, useNodeSaveTargetFallback, captureRecords, captureErrors, allRows, rowsByIndex, textValues, runCtx)
	return output, nil
}

func (a *App) rpaDesignerCaptureClickTargetsSnapshot(ctx context.Context, session *rpaDesignerTargetSession, linkedNodeID string, linkedConfig map[string]any, runCtx *rpaDesignerRunContext, allowReset bool) (map[string]interface{}, error) {
	if runCtx == nil {
		return nil, fmt.Errorf("点击对象池需要运行上下文")
	}
	target, execConfig, _ := rpaDesignerExecutionTargetAndConfig(session, linkedConfig)
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerClickTargetsExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	node := rpaDesignerWorkflowNode{ID: linkedNodeID, Type: "event-click", Config: linkedConfig}
	poolID := rpaDesignerClickPoolID(node, linkedConfig)
	outputOK := rpaDesignerOutputOK(output)
	outputError := rpaDesignerOutputError(output, "采集点击对象失败")
	rawTargets := []map[string]interface{}{}
	if outputOK {
		rawTargets = rpaDesignerClickTargetsFromAny(output["clickTargets"])
	}
	if (!outputOK || len(rawTargets) == 0) && rpaDesignerClickCollectRecoverFromContext(execConfig) {
		recoveredTargets := rpaDesignerRecoverClickTargetsFromRunContext(execConfig, runCtx, poolID)
		if len(recoveredTargets) > 0 {
			if output == nil {
				output = map[string]interface{}{}
			}
			output["ok"] = true
			output["recoveredFromContext"] = true
			output["recoverySource"] = "run-context-rows"
			output["recoveredTargetCount"] = len(recoveredTargets)
			if !outputOK && outputError != "" {
				output["fallbackError"] = outputError
			}
			rawTargets = recoveredTargets
			outputOK = true
		}
	}
	if !outputOK {
		if !rpaDesignerClickCollectAllowEmpty(execConfig) {
			return nil, fmt.Errorf("%s", outputError)
		}
		output = rpaDesignerClickCollectEmptyOutput(execConfig, output, outputError)
		rawTargets = []map[string]interface{}{}
	}
	if allowReset && rpaDesignerConfigBool(linkedConfig, "resetPoolOnStart", false) {
		pools := rpaDesignerClickTargetPools(runCtx)
		pools[poolID] = map[string]interface{}{
			"poolId":       poolID,
			"sourceNodeId": linkedNodeID,
			"index":        0,
			"targets":      []interface{}{},
		}
	}
	pool, newCount, duplicateCount := rpaDesignerMergeClickTargets(runCtx, poolID, linkedNodeID, rawTargets)
	output["mode"] = "collect-targets"
	output["poolId"] = poolID
	output["targetCount"] = len(anySliceFromAny(pool["targets"]))
	output["newTargetCount"] = newCount
	output["duplicateCount"] = duplicateCount
	output["clickTargets"] = pool["targets"]
	output["variable:__clickTargetPools"] = rpaDesignerClickTargetPools(runCtx)
	return output, nil
}

func rpaDesignerApplyLinkedClickTargetsCaptureOutput(output map[string]interface{}, linkedNodeID string, linkedNodeLabel string, linkedConfig map[string]any, captureRecords []map[string]interface{}, captureErrors []interface{}, runCtx *rpaDesignerRunContext) {
	if output == nil {
		return
	}
	node := rpaDesignerWorkflowNode{ID: linkedNodeID, Type: "event-click", Config: linkedConfig}
	poolID := rpaDesignerClickPoolID(node, linkedConfig)
	pools := rpaDesignerClickTargetPools(runCtx)
	pool := anyMapFromAny(pools[poolID])
	targets := anySliceFromAny(pool["targets"])
	newCount := 0
	duplicateCount := 0
	successCount := 0
	for _, record := range captureRecords {
		if !boolFromAny(record["ok"]) {
			continue
		}
		successCount++
		newCount += intFromAny(record["newTargets"])
		duplicateCount += intFromAny(record["duplicateCount"])
	}
	linkedSummary := map[string]interface{}{
		"nodeId":         linkedNodeID,
		"nodeLabel":      linkedNodeLabel,
		"nodeType":       "event-click",
		"mode":           "click-targets",
		"poolId":         poolID,
		"captures":       captureRecords,
		"errors":         captureErrors,
		"captured":       successCount > 0,
		"targetCount":    len(targets),
		"newTargetCount": newCount,
		"duplicateCount": duplicateCount,
		"poolStats":      rpaDesignerClickPoolStats(targets),
	}
	output["linkedMode"] = "click-targets"
	output["linkedGetContent"] = linkedSummary
	output["linkedClickTargets"] = linkedSummary
	output["clickTargetPoolId"] = poolID
	output["clickTargetCount"] = len(targets)
	output["newClickTargets"] = newCount
	output["duplicateClickTargets"] = duplicateCount
	output["clickTargetPoolStats"] = linkedSummary["poolStats"]
	output["captureCount"] = len(captureRecords)
	output["variable:__clickTargetPools"] = pools
}

func rpaDesignerApplyLinkedGetContentCaptureOutput(output map[string]interface{}, linkedNodeID string, linkedNodeLabel string, linkedConfig map[string]any, listCaptures []map[string]any, useNodeSaveTargetFallback bool, captureRecords []map[string]interface{}, captureErrors []interface{}, allRows []map[string]interface{}, rowsByIndex map[int][]map[string]interface{}, textValues []interface{}, runCtx *rpaDesignerRunContext) {
	if output == nil {
		return
	}
	linkedSummary := map[string]interface{}{
		"nodeId":    linkedNodeID,
		"nodeLabel": linkedNodeLabel,
		"captures":  captureRecords,
		"errors":    captureErrors,
		"captured":  false,
	}
	if len(listCaptures) > 0 {
		table := rpaDesignerRunTable(runCtx)
		tableTouched := false
		for index, listConfig := range listCaptures {
			rows := rowsByIndex[index+1]
			if len(rows) == 0 {
				continue
			}
			outputMode := strings.TrimSpace(rpaDesignerConfigString(listConfig, "outputMode", "table"))
			variableName := strings.TrimSpace(rpaDesignerConfigString(listConfig, "variableName", ""))
			if variableName == "" {
				variableName = strings.TrimSpace(rpaDesignerConfigString(listConfig, "listId", "items"))
			}
			if outputMode == "variable" || outputMode == "both" || (useNodeSaveTargetFallback && rpaDesignerConfigBool(linkedConfig, "assignVariable", false)) {
				output["variable:"+variableName] = rows
			}
			if outputMode == "table" || outputMode == "both" || (useNodeSaveTargetFallback && rpaDesignerConfigBool(linkedConfig, "saveData", false)) {
				table = append(table, rows...)
				tableTouched = true
			}
		}
		if tableTouched {
			rpaDesignerSetRunTable(runCtx, table)
			output["variable:__table"] = table
			output["tableRows"] = len(table)
		}
		linkedSummary["mode"] = "list"
		linkedSummary["rows"] = allRows
		linkedSummary["count"] = len(allRows)
		linkedSummary["captured"] = len(allRows) > 0
		output["rows"] = allRows
		output["count"] = len(allRows)
		output["captureCount"] = len(captureRecords)
		output["linkedGetContent"] = linkedSummary
		return
	}

	textLines := make([]string, 0, len(textValues))
	for _, value := range textValues {
		text := strings.TrimSpace(rpaDesignerConditionComparableString(value))
		if text != "" {
			textLines = append(textLines, text)
		}
	}
	text := strings.Join(textLines, "\n")
	variableName := strings.TrimSpace(rpaDesignerConfigString(linkedConfig, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = text
	}
	if rpaDesignerConfigBool(linkedConfig, "saveData", false) && text != "" {
		column := strings.TrimSpace(rpaDesignerConfigString(linkedConfig, "dataColumn", "text"))
		table := rpaDesignerSaveHTTPDataToTable(runCtx, column, text)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
		output["dataColumn"] = column
	}
	linkedSummary["mode"] = "text"
	linkedSummary["texts"] = textValues
	linkedSummary["text"] = text
	linkedSummary["count"] = len(textValues)
	linkedSummary["captured"] = len(textValues) > 0
	output["texts"] = textValues
	output["text"] = text
	output["count"] = len(textValues)
	output["captureCount"] = len(captureRecords)
	output["linkedGetContent"] = linkedSummary
}

func rpaDesignerAnnotateScrollBranchOutput(output map[string]interface{}) {
	if output == nil {
		return
	}
	if _, ok := output["reachedEnd"]; !ok {
		return
	}
	hasMoreScroll := !boolFromAny(output["reachedEnd"]) && !boolFromAny(output["timedOut"])
	output["hasMoreScroll"] = hasMoreScroll
	output["conditionMet"] = hasMoreScroll
}

func rpaDesignerScrollCommandTimeout(config map[string]any) time.Duration {
	if !rpaDesignerConfigUsesContinuousScroll(config) {
		return 8 * time.Second
	}
	timeoutMS := rpaDesignerConfigInt(config, "scrollTimeout", 0)
	unboundedContinuousScroll := rpaDesignerConfigBool(config, "__unboundedContinuousScroll", false) && (timeoutMS <= 0 || timeoutMS == 10000)
	if unboundedContinuousScroll || timeoutMS <= 0 {
		timeoutMS = rpaDesignerConfigInt(config, "__runnerTimeoutMs", 600000)
		if timeoutMS <= 0 {
			timeoutMS = 600000
		}
	}
	waitMS := rpaDesignerConfigInt(config, "scrollWait", 500)
	if waitMS < 80 {
		waitMS = 80
	}
	commandTimeout := time.Duration(timeoutMS+waitMS+5000) * time.Millisecond
	if commandTimeout < 8*time.Second {
		return 8 * time.Second
	}
	return commandTimeout
}

func (a *App) rpaDesignerRunAttributeValue(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerAttributeValueExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "属性值操作失败"))
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" && output["value"] != nil {
		output["variable:"+variableName] = output["value"]
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunJavaScriptCode(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"code":      rpaDesignerConfigString(config, "code", ""),
		"context":   rpaDesignerConfigString(config, "context", "website"),
		"variables": map[string]interface{}{},
		"last":      map[string]interface{}{},
	}
	if runCtx != nil {
		payload["variables"] = runCtx.Variables
		payload["last"] = runCtx.LastOutput
		payload["refData"] = rpaDesignerJavaScriptRefData(runCtx)
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerJavaScriptCodeExpression(payload), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "JavaScript 代码执行失败"))
	}
	for key, val := range rpaDesignerOptionalMapFromAny(output["assignedVariables"]) {
		if strings.TrimSpace(key) != "" {
			output["variable:"+key] = val
		}
	}
	workflowCalls, err := a.rpaDesignerRunJavaScriptWorkflowCalls(ctx, session, output["workflowCalls"], runCtx)
	if len(workflowCalls) > 0 {
		output["workflowCalls"] = workflowCalls
		output["workflowCallCount"] = len(workflowCalls)
		output["automaExecWorkflowMode"] = "post-node"
		if runCtx != nil && runCtx.Variables != nil {
			output["variable:__workflows"] = rpaDesignerWorkflowResultMap(runCtx)
		}
	}
	if err != nil {
		output["ok"] = false
		output["error"] = err.Error()
		return output, err
	}
	return output, nil
}

func rpaDesignerJavaScriptRefData(runCtx *rpaDesignerRunContext) map[string]interface{} {
	refData := map[string]interface{}{
		"variables":   map[string]interface{}{},
		"last":        map[string]interface{}{},
		"table":       []map[string]interface{}{},
		"globalData":  map[string]interface{}{},
		"dataColumns": []interface{}{},
		"workflow":    map[string]interface{}{},
	}
	if runCtx == nil {
		return refData
	}
	refData["variables"] = runCtx.Variables
	refData["last"] = runCtx.LastOutput
	refData["table"] = rpaDesignerRunTable(runCtx)
	if runCtx.Variables != nil {
		refData["globalData"] = rpaDesignerPlainMapFromAny(runCtx.Variables["__globalData"])
		refData["dataColumns"] = anySliceFromAny(runCtx.Variables["__dataColumns"])
		refData["workflows"] = rpaDesignerWorkflowResultMap(runCtx)
		refData["loopData"] = rpaDesignerLoopDataRefMap(runCtx)
	}
	refData["workflow"] = map[string]interface{}{
		"id":         runCtx.WorkflowID,
		"workflowId": runCtx.WorkflowID,
		"status":     "running",
		"last":       runCtx.LastOutput,
	}
	return refData
}

func (a *App) rpaDesignerRunJavaScriptWorkflowCalls(ctx context.Context, session *rpaDesignerTargetSession, value any, runCtx *rpaDesignerRunContext) ([]map[string]interface{}, error) {
	calls := rpaDesignerMapList(value)
	if len(calls) == 0 {
		return nil, nil
	}
	if runCtx == nil {
		return nil, fmt.Errorf("JavaScript 子工作流调用缺少运行上下文")
	}
	results := make([]map[string]interface{}, 0, len(calls))
	for index, call := range calls {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		config := rpaDesignerWorkflowCallConfig(call)
		result, err := a.rpaDesignerRunExecuteWorkflow(ctx, session, config, runCtx)
		if result == nil {
			result = map[string]interface{}{}
		}
		result["callIndex"] = index
		result["options"] = call
		results = append(results, result)
		if err != nil {
			return results, err
		}
	}
	return results, nil
}

func rpaDesignerWorkflowCallConfig(call map[string]any) map[string]any {
	out := cloneAnyMap(call)
	workflowID := strings.TrimSpace(firstNonEmptyString(out["workflowId"], out["id"]))
	if workflowID == "" {
		workflowID = strings.TrimSpace(firstNonEmptyString(out["workflow"], out["flowId"], out["flowID"]))
	}
	out["workflowId"] = workflowID
	if strings.TrimSpace(firstNonEmptyString(out["executeId"])) == "" {
		if executeID := strings.TrimSpace(firstNonEmptyString(out["refKey"], out["name"])); executeID != "" {
			out["executeId"] = executeID
		}
	}
	return out
}

func (a *App) rpaDesignerRunTriggerEvent(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerTriggerEventExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "触发事件失败"))
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunSwitchTo(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	windowType := strings.TrimSpace(rpaDesignerConfigString(config, "windowType", "main-window"))
	if windowType == "" || windowType == "main-window" {
		output := map[string]interface{}{
			"ok":                               true,
			"windowType":                       "main-window",
			"message":                          "已切回主页面上下文",
			"variable:__lemonRpaFrameSelector": "",
		}
		return output, nil
	}
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerSwitchToExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "切换框架失败"))
	}
	selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	output["variable:__lemonRpaFrameSelector"] = selector
	output["frameAwareRunner"] = true
	output["message"] = "已识别 iframe 并记录上下文；后续 Web 节点可通过 framePath/targetId 直接回放"
	rpaDesignerAttachFrameAwareOutput(output, meta)
	if runCtx != nil && runCtx.Variables != nil {
		runCtx.Variables["__lemonRpaFrameSelector"] = selector
	}
	return output, nil
}

func (a *App) rpaDesignerRunUploadFile(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	files, err := rpaDesignerFilePathsFromConfig(config)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("上传文件节点未配置文件路径")
	}
	marker := fmt.Sprintf("lemon-rpa-upload-%d", time.Now().UnixNano())
	markConfig := cloneAnyMap(execConfig)
	markConfig["__uploadMarker"] = marker
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerUploadFileMarkExpression(markConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "上传文件元素定位失败"))
	}
	objectConfig := cloneAnyMap(execConfig)
	objectConfig["selector"] = fmt.Sprintf(`[data-lemon-rpa-upload="%s"]`, marker)
	objectConfig["findBy"] = "cssSelector"
	if err := rpaDesignerSetFileInputFilesOnTarget(session.DebugPort, target, rpaDesignerElementObjectExpression(objectConfig), files); err != nil {
		return nil, err
	}
	_, _ = rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerUploadFileAfterExpression(objectConfig, marker), true)
	output["ok"] = true
	output["files"] = files
	output["fileCount"] = len(files)
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunHoverElement(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerHoverElementExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "悬停元素失败"))
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunSaveAssets(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if strings.TrimSpace(rpaDesignerConfigString(config, "type", "element")) != "url" {
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
			return nil, err
		}
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerSaveAssetsExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "保存资源定位失败"))
	}
	resourceURL := strings.TrimSpace(stringFromAny(output["url"]))
	if resourceURL == "" {
		return nil, fmt.Errorf("保存资源节点没有解析到资源 URL")
	}
	asset, err := rpaDesignerFetchAsset(ctx, resourceURL)
	if err != nil {
		return nil, err
	}
	for key, val := range asset {
		output[key] = val
	}
	output["saveMode"] = rpaDesignerSettingString(runCtx, "downloadSaveMode", "browser-default")
	if output["saveMode"] == "workflow-downloads" || output["saveMode"] == "user-directory" {
		downloadDir, dirErr := a.rpaDesignerDownloadDirForMode(runCtx, stringFromAny(output["saveMode"]))
		if dirErr != nil {
			return output, dirErr
		}
		fileName := strings.TrimSpace(rpaDesignerConfigString(config, "filename", ""))
		if fileName == "" {
			fileName = rpaDesignerFilenameFromURL(resourceURL, "asset")
		}
		savedPath, saveErr := rpaDesignerWriteBase64DownloadFileToDir(stringFromAny(asset["dataBase64"]), fileName, stringFromAny(asset["contentType"]), rpaDesignerConfigString(config, "onConflict", "uniquify"), downloadDir)
		if saveErr != nil {
			return output, saveErr
		}
		output["savedToFile"] = true
		output["filePath"] = savedPath
		output["filename"] = filepath.Base(savedPath)
		output["downloadDir"] = filepath.Dir(savedPath)
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = asset["dataBase64"]
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunPressKey(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerFocusExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "按键目标聚焦失败"))
	}
	sequences := rpaDesignerKeySequencesFromConfig(config)
	if len(sequences) == 0 {
		return nil, fmt.Errorf("按键节点未配置按键")
	}
	pressMS := rpaDesignerConfigInt(config, "pressTime", 0)
	for _, sequence := range sequences {
		stroke, ok := rpaDesignerParseKeySequenceWithConfig(config, sequence)
		if !ok {
			return nil, fmt.Errorf("无法识别按键: %s", sequence)
		}
		if err := rpaDesignerDispatchKey(ctx, session.DebugPort, target, stroke, pressMS); err != nil {
			return nil, err
		}
	}
	output["ok"] = true
	output["keys"] = sequences
	output["pressTime"] = pressMS
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunCreateElement(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, config)
	if runCtx != nil {
		execConfig["__refData"] = rpaDesignerJavaScriptRefData(runCtx)
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(session.DebugPort, target, rpaDesignerCreateElementExpression(execConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "创建元素失败"))
	}
	for key, val := range rpaDesignerOptionalMapFromAny(output["assignedVariables"]) {
		if strings.TrimSpace(key) != "" {
			output["variable:"+key] = val
		}
	}
	workflowCalls, err := a.rpaDesignerRunJavaScriptWorkflowCalls(ctx, session, output["workflowCalls"], runCtx)
	if len(workflowCalls) > 0 {
		output["workflowCalls"] = workflowCalls
		output["workflowCallCount"] = len(workflowCalls)
		output["automaExecWorkflowMode"] = "post-node"
		if runCtx != nil && runCtx.Variables != nil {
			output["variable:__workflows"] = rpaDesignerWorkflowResultMap(runCtx)
		}
	}
	if err != nil {
		output["ok"] = false
		output["error"] = err.Error()
		return rpaDesignerAttachFrameAwareOutput(output, meta), err
	}
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func rpaDesignerRunHTTP(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	targetURL := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["url"], runCtx)))
	if targetURL == "" {
		return nil, fmt.Errorf("HTTP 请求 URL 不能为空")
	}
	if !strings.HasPrefix(strings.ToLower(targetURL), "http://") && !strings.HasPrefix(strings.ToLower(targetURL), "https://") {
		return nil, fmt.Errorf("HTTP 请求 URL 必须以 http:// 或 https:// 开头")
	}
	method := strings.ToUpper(strings.TrimSpace(rpaDesignerConfigString(config, "method", "GET")))
	if method == "" {
		method = "GET"
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 10000)
	if timeoutMS <= 0 {
		timeoutMS = 10000
	}
	bodyReader, renderedBody, contentType, err := rpaDesignerHTTPBody(config, method, runCtx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, err
	}
	for key, value := range rpaDesignerHeadersFromConfig(config["headers"], runCtx) {
		req.Header.Set(key, value)
	}
	if req.Header.Get("Content-Type") == "" && contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: time.Duration(timeoutMS) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	responseType := strings.ToLower(strings.TrimSpace(rpaDesignerConfigString(config, "responseType", "json")))
	if responseType == "" {
		responseType = "json"
	}
	responseData, parseErr := rpaDesignerHTTPResponseData(body, responseType, resp.Header.Get("Content-Type"))
	dataPath := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["dataPath"], runCtx)))
	responseObject := map[string]interface{}{
		"ok":         resp.StatusCode >= 200 && resp.StatusCode < 400,
		"url":        "",
		"status":     resp.StatusCode,
		"statusText": resp.Status,
		"redirected": false,
		"data":       responseData,
	}
	if resp.Request != nil && resp.Request.URL != nil {
		responseObject["url"] = resp.Request.URL.String()
		responseObject["redirected"] = resp.Request.URL.String() != targetURL
	}
	returnData := responseData
	if parseErr == nil {
		if strings.Contains(dataPath, "$response") {
			if value, ok := rpaDesignerDataPathGet(map[string]interface{}{"$response": responseObject}, dataPath); ok {
				returnData = value
			} else {
				returnData = nil
			}
		} else if dataPath != "" && responseType == "json" {
			if value, ok := rpaDesignerDataPathGet(responseData, dataPath); ok {
				returnData = value
			} else {
				returnData = nil
			}
		}
	}
	output := map[string]interface{}{
		"ok":           resp.StatusCode >= 200 && resp.StatusCode < 400,
		"statusCode":   resp.StatusCode,
		"status":       resp.Status,
		"statusText":   resp.Status,
		"headers":      rpaDesignerHTTPResponseHeaders(resp.Header),
		"body":         string(body),
		"requestBody":  renderedBody,
		"responseType": responseType,
		"response":     responseObject,
		"data":         returnData,
		"value":        returnData,
	}
	if parseErr != nil {
		output["parseError"] = parseErr.Error()
	}
	variableName := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["variableName"], runCtx)))
	if variableName != "" || rpaDesignerConfigBool(config, "assignVariable", false) {
		if variableName == "" {
			variableName = "response"
		}
		output["variable:"+variableName] = returnData
	}
	if rpaDesignerConfigBool(config, "saveData", false) {
		column := strings.TrimSpace(rpaDesignerConfigString(config, "dataColumn", ""))
		table := rpaDesignerSaveHTTPDataToTable(runCtx, column, returnData)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
		output["dataColumn"] = column
	}
	if resp.StatusCode >= 400 {
		return output, fmt.Errorf("HTTP 请求失败: %s", resp.Status)
	}
	if parseErr != nil && responseType == "json" {
		return output, parseErr
	}
	return output, nil
}

func rpaDesignerHTTPBody(config map[string]any, method string, runCtx *rpaDesignerRunContext) (io.Reader, string, string, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "GET" || method == "HEAD" {
		return nil, "", "", nil
	}
	bodyText := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["body"], runCtx))
	if strings.TrimSpace(bodyText) == "" {
		return nil, "", "", nil
	}
	contentType := strings.ToLower(strings.TrimSpace(rpaDesignerConfigString(config, "contentType", "json")))
	switch contentType {
	case "text", "plain", "text/plain":
		return strings.NewReader(bodyText), bodyText, "text/plain", nil
	case "form", "urlencoded", "application/x-www-form-urlencoded":
		encoded, err := rpaDesignerHTTPFormURLEncoded(bodyText)
		if err != nil {
			return nil, "", "", err
		}
		return strings.NewReader(encoded), encoded, "application/x-www-form-urlencoded", nil
	case "form-data", "multipart/form-data":
		var buffer bytes.Buffer
		writer := multipart.NewWriter(&buffer)
		if err := rpaDesignerHTTPMultipartFields(writer, bodyText); err != nil {
			_ = writer.Close()
			return nil, "", "", err
		}
		if err := writer.Close(); err != nil {
			return nil, "", "", err
		}
		return bytes.NewReader(buffer.Bytes()), bodyText, writer.FormDataContentType(), nil
	default:
		parsed, err := rpaDesignerParseJSONValue(bodyText)
		if err != nil {
			return nil, "", "", fmt.Errorf("HTTP 请求 body JSON 无效: %w", err)
		}
		data, err := json.Marshal(parsed)
		if err != nil {
			return nil, "", "", err
		}
		return bytes.NewReader(data), string(data), "application/json", nil
	}
}

func rpaDesignerHTTPFormURLEncoded(bodyText string) (string, error) {
	parsed, err := rpaDesignerParseJSONValue(bodyText)
	if err != nil {
		return "", fmt.Errorf("HTTP form body 必须是 JSON 对象或二维数组: %w", err)
	}
	values := url.Values{}
	if err := rpaDesignerHTTPAppendFormValues(values, parsed); err != nil {
		return "", err
	}
	return values.Encode(), nil
}

func rpaDesignerHTTPAppendFormValues(values url.Values, parsed any) error {
	switch typed := parsed.(type) {
	case map[string]interface{}:
		for key, value := range typed {
			values.Add(key, rpaDesignerConditionComparableString(value))
		}
	case []interface{}:
		for _, item := range typed {
			pair, ok := item.([]interface{})
			if !ok || len(pair) < 2 {
				return fmt.Errorf("HTTP form 数组项必须是 [name, value]")
			}
			values.Add(stringFromAny(pair[0]), rpaDesignerConditionComparableString(pair[1]))
		}
	default:
		return fmt.Errorf("HTTP form body 必须是 JSON 对象或二维数组")
	}
	return nil
}

func rpaDesignerHTTPMultipartFields(writer *multipart.Writer, bodyText string) error {
	parsed, err := rpaDesignerParseJSONValue(bodyText)
	if err != nil {
		return fmt.Errorf("HTTP multipart body 必须是 JSON 对象或二维数组: %w", err)
	}
	switch typed := parsed.(type) {
	case map[string]interface{}:
		for key, value := range typed {
			if err := writer.WriteField(key, rpaDesignerConditionComparableString(value)); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, item := range typed {
			if pair, ok := item.([]interface{}); ok {
				if err := rpaDesignerHTTPMultipartArrayPart(writer, pair); err != nil {
					return err
				}
				continue
			}
			if mapped, ok := rpaDesignerPlainMapFromAnyOK(item); ok {
				if err := rpaDesignerHTTPMultipartMapPart(writer, mapped); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("HTTP multipart 数组项必须是 [name, pathOrText, filename?] 或对象")
		}
	default:
		return fmt.Errorf("HTTP multipart body 必须是 JSON 对象或二维数组")
	}
	return nil
}

func rpaDesignerHTTPMultipartArrayPart(writer *multipart.Writer, pair []interface{}) error {
	if len(pair) < 2 {
		return fmt.Errorf("HTTP multipart 数组项必须是 [name, pathOrText, filename?]")
	}
	name := strings.TrimSpace(rpaDesignerConditionComparableString(pair[0]))
	if name == "" {
		return fmt.Errorf("HTTP multipart 数组项缺少字段名")
	}
	value := rpaDesignerConditionComparableString(pair[1])
	filename := ""
	if len(pair) >= 3 {
		filename = strings.TrimSpace(rpaDesignerConditionComparableString(pair[2]))
	}
	return rpaDesignerHTTPMultipartWriteContent(writer, name, value, filename, true)
}

func rpaDesignerHTTPMultipartMapPart(writer *multipart.Writer, mapped map[string]interface{}) error {
	name := strings.TrimSpace(firstNonEmptyString(mapped["name"], mapped["key"], mapped["field"]))
	if name == "" {
		return fmt.Errorf("HTTP multipart 对象缺少 name/key/field")
	}
	value := rpaDesignerFirstConfiguredValue(mapped["filePath"], mapped["path"], mapped["url"], mapped["value"])
	text := rpaDesignerConditionComparableString(value)
	filename := strings.TrimSpace(firstNonEmptyString(mapped["filename"], mapped["fileName"]))
	isFile := rpaDesignerConfigBool(mapped, "isFile", false) || strings.TrimSpace(firstNonEmptyString(mapped["filePath"], mapped["path"], mapped["url"])) != ""
	return rpaDesignerHTTPMultipartWriteContent(writer, name, text, filename, isFile)
}

func rpaDesignerHTTPMultipartWriteContent(writer *multipart.Writer, name string, value string, filename string, preferFile bool) error {
	source := strings.TrimSpace(value)
	if preferFile {
		if data, detectedFilename, ok, err := rpaDesignerHTTPMultipartReadResource(source); err != nil {
			return err
		} else if ok {
			if filename == "" {
				filename = detectedFilename
			}
			if filename == "" {
				filename = "blob"
			}
			part, err := writer.CreateFormFile(name, filename)
			if err != nil {
				return err
			}
			_, err = part.Write(data)
			return err
		}
	}
	if !preferFile {
		return writer.WriteField(name, value)
	}
	if filename == "" {
		filename = "blob"
	}
	part, err := writer.CreateFormFile(name, filename)
	if err != nil {
		return err
	}
	_, err = part.Write([]byte(value))
	return err
}

func rpaDesignerHTTPMultipartReadResource(source string) ([]byte, string, bool, error) {
	if source == "" {
		return nil, "", false, nil
	}
	lower := strings.ToLower(source)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
		data, _, err := rpaDesignerReadInsertDataFileSource(source)
		if err != nil {
			return nil, "", false, fmt.Errorf("HTTP multipart 读取文件/URL 失败: %w", err)
		}
		return data, rpaDesignerHTTPMultipartFilename(source), true, nil
	}
	if info, err := os.Stat(source); err == nil && !info.IsDir() {
		data, err := os.ReadFile(source)
		if err != nil {
			return nil, "", false, fmt.Errorf("HTTP multipart 读取文件失败: %w", err)
		}
		return data, rpaDesignerHTTPMultipartFilename(source), true, nil
	}
	if filepath.IsAbs(source) || strings.ContainsAny(source, `/\`) {
		if _, err := os.Stat(source); err != nil {
			return nil, "", false, fmt.Errorf("HTTP multipart 文件不存在: %s", source)
		}
	}
	return nil, "", false, nil
}

func rpaDesignerHTTPMultipartFilename(source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(source), "data:") {
		return "blob"
	}
	if parsed, err := url.Parse(source); err == nil && parsed.Path != "" {
		source = parsed.Path
	}
	name := filepath.Base(source)
	if name == "." || name == string(filepath.Separator) {
		return ""
	}
	return name
}

func rpaDesignerHTTPResponseData(body []byte, responseType string, contentType string) (interface{}, error) {
	switch strings.ToLower(strings.TrimSpace(responseType)) {
	case "text":
		return string(body), nil
	case "base64":
		mimeType := strings.TrimSpace(strings.Split(contentType, ";")[0])
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(body), nil
	default:
		if len(bytes.TrimSpace(body)) == 0 {
			return nil, nil
		}
		var parsed interface{}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("HTTP 响应 JSON 解析失败: %w", err)
		}
		return parsed, nil
	}
}

func rpaDesignerHTTPResponseHeaders(headers http.Header) map[string]interface{} {
	out := map[string]interface{}{}
	for key, values := range headers {
		if len(values) == 1 {
			out[key] = values[0]
		} else {
			items := make([]interface{}, 0, len(values))
			for _, value := range values {
				items = append(items, value)
			}
			out[key] = items
		}
	}
	return out
}

func rpaDesignerDataPathGet(value any, path string) (any, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return value, true
	}
	path = strings.TrimPrefix(path, ".")
	current := value
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			continue
		}
		switch typed := current.(type) {
		case map[string]interface{}:
			next, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = next
		case []interface{}:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		case []map[string]interface{}:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func rpaDesignerSaveHTTPDataToTable(runCtx *rpaDesignerRunContext, column string, value interface{}) []map[string]interface{} {
	table := rpaDesignerRunTable(runCtx)
	if column == "$assignColumns" {
		for _, item := range rpaDesignerDataItemsFromValue(value) {
			if mapped, ok := item.(map[string]interface{}); ok {
				table = append(table, mapped)
				continue
			}
			if mapped, ok := item.(map[string]any); ok {
				row := map[string]interface{}{}
				for key, val := range mapped {
					row[key] = val
				}
				table = append(table, row)
				continue
			}
			table = append(table, map[string]interface{}{"value": item})
		}
		rpaDesignerSetRunTable(runCtx, table)
		return table
	}
	if strings.TrimSpace(column) == "" {
		column = "response"
	}
	table = append(table, map[string]interface{}{column: value})
	rpaDesignerSetRunTable(runCtx, table)
	return table
}

func rpaDesignerListCaptureEnabled(config map[string]any) bool {
	return len(rpaDesignerListCaptureConfigs(config)) > 0
}

func rpaDesignerListCaptureWaitSelector(listCapture map[string]any, execConfig map[string]any) (string, string) {
	itemSelector := strings.TrimSpace(stringFromAny(listCapture["itemSelector"]))
	itemFindBy := strings.TrimSpace(stringFromAny(listCapture["itemFindBy"]))
	if itemFindBy == "" {
		itemFindBy = rpaDesignerConfigString(execConfig, "findBy", "cssSelector")
	}
	if itemSelector != "" && !rpaDesignerClickCollectItemSelectorIsPlaceholder(itemSelector) {
		return itemSelector, itemFindBy
	}
	for _, rawField := range anySliceFromAny(listCapture["fields"]) {
		field := rpaDesignerMapFromAny(rawField)
		selector := strings.TrimSpace(firstNonEmptyString(field["relativeSelector"], field["selector"]))
		if selector == "" || selector == ":scope" {
			continue
		}
		findBy := strings.TrimSpace(firstNonEmptyString(field["findBy"], itemFindBy, "cssSelector"))
		return selector, findBy
	}
	fallbackSelector := strings.TrimSpace(firstNonEmptyString(listCapture["fallbackItemSelector"], execConfig["fallbackItemSelector"], execConfig["selector"]))
	if fallbackSelector != "" && !rpaDesignerClickCollectItemSelectorIsPlaceholder(fallbackSelector) {
		return fallbackSelector, itemFindBy
	}
	return "", itemFindBy
}

func rpaDesignerListCaptureConfigs(config map[string]any) []map[string]any {
	out := []map[string]any{}
	for _, item := range anySliceFromAny(config["listCaptures"]) {
		capture := rpaDesignerMapFromAny(item)
		if rpaDesignerSingleListCaptureEnabled(capture) {
			out = append(out, capture)
		}
	}
	if len(out) > 0 {
		return out
	}
	listCapture := rpaDesignerMapFromAny(config["listCapture"])
	if rpaDesignerSingleListCaptureEnabled(listCapture) {
		out = append(out, listCapture)
	}
	return out
}

func rpaDesignerSingleListCaptureEnabled(listCapture map[string]any) bool {
	if len(listCapture) == 0 {
		return false
	}
	if enabled, ok := listCapture["enabled"]; ok {
		return boolFromAny(enabled)
	}
	return strings.TrimSpace(stringFromAny(listCapture["itemSelector"])) != ""
}

func rpaDesignerRowsFromAny(value interface{}) []map[string]interface{} {
	raw := anySliceFromAny(value)
	out := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		row := rpaDesignerMapFromAny(item)
		if len(row) > 0 {
			out = append(out, row)
		}
	}
	return out
}

func rpaDesignerAppendUniqueRows(base []map[string]interface{}, seen map[string]bool, rows []map[string]interface{}) ([]map[string]interface{}, int) {
	added := 0
	for _, row := range rows {
		if !rpaDesignerRowHasValue(row) {
			continue
		}
		signature := rpaDesignerRowSignature(row)
		if signature == "" || seen[signature] {
			continue
		}
		seen[signature] = true
		base = append(base, row)
		added++
	}
	return base, added
}

func rpaDesignerRowHasValue(row map[string]interface{}) bool {
	if len(row) == 0 {
		return false
	}
	for _, value := range row {
		if strings.TrimSpace(rpaDesignerConditionComparableString(value)) != "" {
			return true
		}
	}
	return false
}

func rpaDesignerRowSignature(row map[string]interface{}) string {
	data, err := json.Marshal(row)
	if err != nil {
		return fmt.Sprint(row)
	}
	return string(data)
}

func rpaDesignerAppendUniqueValues(base []interface{}, seen map[string]bool, values []interface{}) ([]interface{}, int) {
	added := 0
	for _, value := range values {
		text := strings.TrimSpace(rpaDesignerConditionComparableString(value))
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		base = append(base, value)
		added++
	}
	return base, added
}

func (a *App) rpaDesignerRunScreenshot(session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	format := strings.ToLower(strings.TrimSpace(rpaDesignerConfigString(config, "ext", "png")))
	if format == "jpg" {
		format = "jpeg"
	}
	if format != "jpeg" {
		format = "png"
	}
	params := map[string]any{"format": format}
	if format == "jpeg" {
		params["quality"] = rpaDesignerConfigInt(config, "quality", 100)
	}
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.captureScreenshot", params)
	if err != nil {
		return nil, err
	}
	data := stringFromAny(result["data"])
	output := map[string]interface{}{
		"ok":          true,
		"format":      format,
		"saveMode":    rpaDesignerSettingString(runCtx, "screenshotSaveMode", "step-output"),
		"base64Bytes": len(data),
		"preview":     rpaDesignerTruncate(data, 120),
	}
	if output["saveMode"] == "downloads" {
		name := strings.TrimSpace(rpaDesignerConfigString(config, "fileName", ""))
		if name == "" {
			name = fmt.Sprintf("screenshot-%d", time.Now().UnixNano())
		}
		ext := "." + format
		if format == "jpeg" {
			ext = ".jpg"
		}
		if !strings.HasSuffix(strings.ToLower(name), ext) {
			name += ext
		}
		downloadDir, err := a.rpaDesignerDownloadDir()
		if err != nil {
			return output, err
		}
		savedPath, saveErr := rpaDesignerWriteBase64DownloadFileToDir(data, name, "image/"+format, rpaDesignerConfigString(config, "onConflict", "uniquify"), downloadDir)
		if saveErr != nil {
			return output, saveErr
		}
		output["savedToFile"] = true
		output["filePath"] = savedPath
		output["filename"] = filepath.Base(savedPath)
		delete(output, "preview")
	} else {
		output["savedToFile"] = false
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = data
	}
	return output, nil
}

func (a *App) rpaDesignerRunConditions(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	expression := strings.TrimSpace(rpaDesignerConfigString(config, "expression", ""))
	if expression != "" {
		ok, err := a.rpaDesignerEvaluateExpression(ctx, session, expression, runCtx)
		if err != nil {
			return nil, err
		}
		output := map[string]interface{}{"ok": true, "expression": expression}
		rpaDesignerSetControlFlowBranch(output, ok, "条件成立，走真分支", "条件不成立，走假分支")
		return output, nil
	}

	result, err := a.rpaDesignerEvaluateConditionsWithRetry(ctx, session, config, runCtx)
	if err != nil {
		return nil, err
	}
	output := map[string]interface{}{
		"ok":             true,
		"attempts":       result.Attempts,
		"retryEnabled":   result.RetryEnabled,
		"retryCount":     result.RetryCount,
		"retryTimeoutMs": result.RetryTimeoutMS,
		"details":        result.Details,
	}
	rpaDesignerSetControlFlowBranch(output, result.Match, "条件成立，走真分支", "条件不成立，走假分支")
	if result.Match {
		output["matchedPathIndex"] = result.PathIndex
		output["matchedPathId"] = result.PathID
		output["matchedPathName"] = result.PathName
	}
	return output, nil
}

func (a *App) rpaDesignerRunWhileLoop(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	result, err := a.rpaDesignerEvaluateConditionGroups(ctx, session, config["conditions"], runCtx)
	if err != nil {
		return nil, err
	}
	output := map[string]interface{}{"ok": true, "details": result.Details}
	rpaDesignerSetControlFlowBranch(output, result.Match, "While 条件成立，进入循环体", "While 条件不成立，退出循环")
	return output, nil
}

func (a *App) rpaDesignerRunRepeatTask(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limit := rpaDesignerConfigInt(node.Config, "repeatFor", 1)
	if limit < 0 {
		limit = 0
	}
	loopID := strings.TrimSpace(rpaDesignerConfigString(node.Config, "loopId", ""))
	if loopID == "" {
		loopID = "repeat:" + strings.TrimSpace(node.ID)
	}
	state := rpaDesignerLoopState(runCtx, loopID)
	index := intFromAny(state["index"])
	conditionMet := index < limit
	output := map[string]interface{}{
		"ok":        true,
		"loopId":    loopID,
		"index":     index,
		"iteration": index + 1,
		"repeatFor": limit,
		"completed": !conditionMet,
	}
	rpaDesignerSetControlFlowBranch(output, conditionMet, "重复次数内，进入循环体", "重复次数结束，走结束分支")
	if conditionMet {
		state["index"] = index + 1
		rpaDesignerPutLoopState(runCtx, loopID, state)
		output["variable:"+loopID] = index + 1
	} else {
		rpaDesignerClearLoopState(runCtx, loopID)
	}
	return output, nil
}

func (a *App) rpaDesignerRunLoopData(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loopID := rpaDesignerLoopID(node)
	state := rpaDesignerLoopState(runCtx, loopID)
	items, err := a.rpaDesignerLoopDataItems(ctx, session, node.Config, runCtx)
	if err != nil {
		return nil, err
	}
	items = rpaDesignerApplyLoopBounds(items, node.Config)
	index := intFromAny(state["index"])
	conditionMet := index >= 0 && index < len(items)
	output := map[string]interface{}{
		"ok":        true,
		"loopId":    loopID,
		"index":     index,
		"iteration": index + 1,
		"count":     len(items),
		"completed": !conditionMet,
	}
	rpaDesignerSetControlFlowBranch(output, conditionMet, "存在当前数据，进入循环体", "数据遍历结束，走结束分支")
	if !conditionMet {
		rpaDesignerClearLoopState(runCtx, loopID)
		return output, nil
	}
	item := items[index]
	state["index"] = index + 1
	state["count"] = len(items)
	state["current"] = item
	rpaDesignerPutLoopState(runCtx, loopID, state)
	loopData := map[string]interface{}{"data": item, "$index": index}
	output["item"] = item
	output["data"] = loopData
	output["value"] = item
	output["hasNext"] = index+1 < len(items)
	output["variable:"+loopID] = item
	output["variable:"+loopID+"Index"] = index
	output["variable:"+loopID+"Data"] = loopData
	return output, nil
}

func (a *App) rpaDesignerRunLoopElements(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	target, execConfig, meta := rpaDesignerExecutionTargetAndConfig(session, node.Config)
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
		return nil, err
	}
	loopID := rpaDesignerLoopID(node)
	state := rpaDesignerLoopState(runCtx, loopID)
	items, err := a.rpaDesignerLoopElementItems(ctx, session.DebugPort, target, execConfig)
	if err != nil {
		return nil, err
	}
	items = rpaDesignerApplyLoopBounds(items, node.Config)
	index := intFromAny(state["index"])
	conditionMet := index >= 0 && index < len(items)
	output := map[string]interface{}{
		"ok":        true,
		"loopId":    loopID,
		"index":     index,
		"iteration": index + 1,
		"count":     len(items),
		"completed": !conditionMet,
	}
	rpaDesignerSetControlFlowBranch(output, conditionMet, "存在当前元素，进入循环体", "元素遍历结束，走结束分支")
	if !conditionMet {
		rpaDesignerClearLoopState(runCtx, loopID)
		return output, nil
	}
	item := items[index]
	state["index"] = index + 1
	state["count"] = len(items)
	state["current"] = item
	rpaDesignerPutLoopState(runCtx, loopID, state)
	loopData := map[string]interface{}{"data": item, "$index": index}
	output["element"] = item
	output["data"] = loopData
	output["value"] = item
	output["hasNext"] = index+1 < len(items)
	output["variable:"+loopID] = item
	output["variable:"+loopID+"Index"] = index
	output["variable:"+loopID+"Data"] = loopData
	return rpaDesignerAttachFrameAwareOutput(output, meta), nil
}

func (a *App) rpaDesignerRunLoopBreakpoint(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loopID := strings.TrimSpace(rpaDesignerConfigString(config, "loopId", ""))
	if loopID == "" {
		loopID = rpaDesignerLastLoopID(runCtx)
	}
	state := rpaDesignerLoopState(runCtx, loopID)
	index := intFromAny(state["index"])
	count := intFromAny(state["count"])
	forceClear := rpaDesignerConfigBool(config, "clearLoop", false)
	hasNext := loopID != "" && !forceClear && index < count
	if forceClear || !hasNext {
		rpaDesignerClearLoopState(runCtx, loopID)
	}
	output := map[string]interface{}{
		"ok":          true,
		"loopId":      loopID,
		"index":       index,
		"count":       count,
		"hasNext":     hasNext,
		"completed":   !hasNext,
		"cleared":     forceClear || !hasNext,
		"forcedBreak": forceClear,
	}
	rpaDesignerSetControlFlowBranch(output, hasNext, "循环仍有下一轮，回到循环体", "循环结束或被清除，走结束分支")
	return output, nil
}

func rpaDesignerRunInsertData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	items := rpaDesignerMapList(config["dataList"])
	output := map[string]interface{}{"ok": true, "inserted": len(items)}
	row := map[string]interface{}{}
	variableNames := []string{}
	for _, item := range items {
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		name := strings.TrimSpace(firstNonEmptyString(item["name"], item["variableName"], item["columnId"]))
		value, err := rpaDesignerDataInputValue(item, runCtx)
		if err != nil {
			return nil, err
		}
		if itemType == "variable" {
			if name == "" {
				return nil, fmt.Errorf("插入变量数据缺少变量名")
			}
			runCtx.Variables[name] = value
			output["variable:"+name] = value
			variableNames = append(variableNames, name)
			continue
		}
		if name == "" {
			name = fmt.Sprintf("column_%d", len(row)+1)
		}
		row[name] = value
	}
	if len(row) > 0 {
		table := rpaDesignerRunTable(runCtx)
		table = append(table, row)
		rpaDesignerSetRunTable(runCtx, table)
		output["row"] = row
		output["tableRows"] = len(table)
		output["variable:__table"] = table
	}
	output["variables"] = variableNames
	if detailResult, results, merged, err := rpaDesignerRunInsertDataDetailMerge(config, runCtx, row); err != nil {
		return nil, err
	} else if merged {
		output["detailMerged"] = true
		output["detailResult"] = detailResult
		output["variable:__lastDetailResult"] = detailResult
		output["variable:__detailResults"] = results
		output["detailResultCount"] = len(results)
	}
	return output, nil
}

func rpaDesignerRunInsertDataDetailMerge(config map[string]any, runCtx *rpaDesignerRunContext, insertedRow map[string]interface{}) (map[string]interface{}, []interface{}, bool, error) {
	mergeConfig, enabled := rpaDesignerDetailMergeConfig(config)
	if !enabled {
		return nil, nil, false, nil
	}
	details := map[string]interface{}{}
	if rpaDesignerConfigBool(mergeConfig, "includeLastDetail", true) {
		for key, value := range anyMapFromAny(runCtxValue(runCtx, "__lastDetail")) {
			details[key] = value
		}
	}
	rowRole := strings.ToLower(strings.TrimSpace(firstNonEmptyString(mergeConfig["rowRole"], mergeConfig["mergeRowInto"], "details")))
	if rpaDesignerConfigBool(mergeConfig, "includeInsertedRow", true) && (rowRole == "" || rowRole == "detail" || rowRole == "details" || rowRole == "parent" || rowRole == "both") {
		for key, value := range insertedRow {
			details[key] = value
		}
	}
	extraDetails, err := rpaDesignerDetailMergeRenderedFields(firstNonEmptyAny(mergeConfig["details"], mergeConfig["parent"], mergeConfig["parentFields"], mergeConfig["detailFields"]), runCtx)
	if err != nil {
		return nil, nil, false, err
	}
	for key, value := range extraDetails {
		details[key] = value
	}
	skus, err := rpaDesignerDetailMergeSkus(mergeConfig, runCtx, insertedRow, rowRole)
	if err != nil {
		return nil, nil, false, err
	}
	detailResult := rpaDesignerBuildDetailResult(runCtx, details, skus)
	if extraTopLevel, err := rpaDesignerDetailMergeRenderedFields(firstNonEmptyAny(mergeConfig["topLevel"], mergeConfig["product"], mergeConfig["productFields"]), runCtx); err != nil {
		return nil, nil, false, err
	} else {
		for key, value := range extraTopLevel {
			detailResult[key] = value
		}
	}
	if mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(mergeConfig["mode"], mergeConfig["appendMode"], "append"))); mode == "replace-last" || mode == "replace" {
		results := anySliceFromAny(runCtx.Variables["__detailResults"])
		if len(results) > 0 {
			results[len(results)-1] = detailResult
		} else {
			results = append(results, detailResult)
		}
		runCtx.Variables["__detailResults"] = results
		runCtx.Variables["__lastDetailResult"] = detailResult
		return detailResult, results, true, nil
	}
	results := rpaDesignerAppendDetailResult(runCtx, detailResult)
	runCtx.Variables["__lastDetailResult"] = detailResult
	return detailResult, results, true, nil
}

func rpaDesignerDetailMergeConfig(config map[string]any) (map[string]any, bool) {
	mergeConfig := anyMapFromAny(config["detailMerge"])
	if len(mergeConfig) > 0 {
		if enabled, ok := mergeConfig["enabled"]; ok && !boolFromAny(enabled) {
			return mergeConfig, false
		}
		return mergeConfig, true
	}
	if rpaDesignerConfigBool(config, "appendDetailResult", false) || rpaDesignerConfigBool(config, "detailMergeEnabled", false) || rpaDesignerConfigBool(config, "writeDetailResult", false) {
		return map[string]any{}, true
	}
	return nil, false
}

func firstNonEmptyAny(values ...interface{}) interface{} {
	for _, value := range values {
		if value == nil {
			continue
		}
		switch typed := value.(type) {
		case string:
			if strings.TrimSpace(typed) != "" {
				return value
			}
		case []interface{}:
			if len(typed) > 0 {
				return value
			}
		case []map[string]interface{}:
			if len(typed) > 0 {
				return value
			}
		case map[string]interface{}:
			if len(typed) > 0 {
				return value
			}
		default:
			return value
		}
	}
	return nil
}

func rpaDesignerDetailMergeRenderedFields(value interface{}, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	if value == nil {
		return out, nil
	}
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		if parsed, err := rpaDesignerParseJSONValue(text); err == nil {
			value = parsed
		}
	}
	if mapped := rpaDesignerPlainMapFromAny(value); len(mapped) > 0 {
		for key, item := range mapped {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			out[key] = rpaDesignerRenderConditionTemplate(item, runCtx)
		}
		return out, nil
	}
	for _, item := range rpaDesignerMapList(value) {
		name := strings.TrimSpace(firstNonEmptyString(item["name"], item["field"], item["key"], item["dataColumn"], item["columnId"]))
		if name == "" {
			continue
		}
		resolved, err := rpaDesignerDataInputValue(item, runCtx)
		if err != nil {
			return nil, err
		}
		out[name] = resolved
	}
	return out, nil
}

func rpaDesignerDetailMergeSkus(mergeConfig map[string]any, runCtx *rpaDesignerRunContext, insertedRow map[string]interface{}, rowRole string) ([]map[string]interface{}, error) {
	skus := []map[string]interface{}{}
	if explicitSkus, err := rpaDesignerDetailMergeRowsFromConfig(mergeConfig["skus"], runCtx); err != nil {
		return nil, err
	} else if len(explicitSkus) > 0 {
		skus = append(skus, explicitSkus...)
	}
	if len(skus) == 0 {
		if variableName := strings.TrimSpace(firstNonEmptyString(mergeConfig["skusVariable"], mergeConfig["skuVariable"], mergeConfig["rowsVariable"])); variableName != "" {
			skus = append(skus, rpaDesignerRowsFromAny(runCtx.Variables[variableName])...)
		}
	}
	if len(skus) == 0 && rpaDesignerConfigBool(mergeConfig, "includeLastSkus", true) {
		skus = append(skus, rpaDesignerRowsFromAny(runCtxValue(runCtx, "__lastSkus"))...)
		if len(skus) == 0 {
			skus = append(skus, rpaDesignerRowsFromAny(runCtxValue(runCtx, "skus"))...)
		}
	}
	if len(skus) == 0 {
		lastResult := anyMapFromAny(runCtxValue(runCtx, "__lastDetailResult"))
		skus = append(skus, rpaDesignerRowsFromAny(lastResult["skus"])...)
	}
	if rpaDesignerConfigBool(mergeConfig, "includeInsertedRow", true) && (rowRole == "sku" || rowRole == "skus" || rowRole == "sku-row" || rowRole == "both") && rpaDesignerRowHasValue(insertedRow) {
		skus = append(skus, insertedRow)
	}
	return skus, nil
}

func rpaDesignerDetailMergeRowsFromConfig(value interface{}, runCtx *rpaDesignerRunContext) ([]map[string]interface{}, error) {
	if value == nil {
		return nil, nil
	}
	if text := strings.TrimSpace(stringFromAny(value)); text != "" {
		if parsed, err := rpaDesignerParseJSONValue(text); err == nil {
			value = parsed
		}
	}
	rows := rpaDesignerRowsFromAny(value)
	if len(rows) == 0 {
		return rows, nil
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		next := map[string]interface{}{}
		for key, item := range row {
			next[key] = rpaDesignerRenderConditionTemplate(item, runCtx)
		}
		out = append(out, next)
	}
	return out, nil
}

func (a *App) rpaDesignerRunResetBrowserData(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runCtx != nil && strings.TrimSpace(runCtx.PreflightResetNodeID) == strings.TrimSpace(node.ID) {
		output := cloneInterfaceMap(runCtx.PreflightResetNodeOutput)
		if output == nil {
			output = map[string]interface{}{}
		}
		output["preflight"] = true
		return output, nil
	}
	if session == nil {
		return nil, fmt.Errorf("Designer session 未初始化，无法清除 Cookies")
	}
	profileID := strings.TrimSpace(session.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("重置实例数据节点缺少绑定实例")
	}
	if err := a.rpaDesignerClearProfileCookiesOnly(profileID); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"ok":        true,
		"operation": "clear-cookies",
		"mode":      "cookies-only",
		"profileId": profileID,
		"message":   "已清除当前运行实例的 Cookies",
	}, nil
}

// rpaDesignerClearProfileDataBeforeBrowser reuses the same stopped-profile
// operation used by the instance list. It is deliberately guarded by the
// per-profile operation lock and rejects a live profile.
// rotateStoppedProfileFingerprintSeed 为已停止实例生成新的指纹根种子并按原意图重新投影，
// 实例身份（硬件/画布/字体/Persona 等派生值）完全换新。仅限浏览器未运行时调用；
// 内存实例表与持久化同步更新，确保下次启动即使用新指纹。
func (a *App) rotateStoppedProfileFingerprintSeed(profileID string) error {
	if a == nil || a.browserMgr == nil {
		return fmt.Errorf("browser manager is not initialized")
	}
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileID]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return fmt.Errorf("profile not found: %s", profileID)
	}
	if profile.Running {
		a.browserMgr.Mutex.Unlock()
		return fmt.Errorf("实例正在运行，无法重置指纹")
	}
	if profile.FingerprintIntent.ContractVersion != browser.FingerprintContractVersion {
		a.browserMgr.Mutex.Unlock()
		return fmt.Errorf("实例指纹契约版本过旧，无法自动重置指纹，请手动重新生成")
	}
	seed, seedErr := browser.NewFingerprintRootSeed()
	if seedErr != nil {
		a.browserMgr.Mutex.Unlock()
		return fmt.Errorf("生成新指纹种子失败: %w", seedErr)
	}
	profile.FingerprintRootSeed = seed
	profile.FingerprintIntent = profile.FingerprintIntent.Projection(seed)
	profile.FingerprintLegacySnapshot = []string{}
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	a.browserMgr.Mutex.Unlock()

	if a.browserMgr.ProfileDAO != nil {
		if err := a.browserMgr.ProfileDAO.Upsert(profile); err != nil {
			return fmt.Errorf("保存新指纹失败: %w", err)
		}
	} else if err := a.browserMgr.SaveProfiles(); err != nil {
		return err
	}
	logger.New("Browser").Info("实例指纹已重置", logger.F("profile_id", profileID), logger.F("seed_digest", profile.FingerprintIntent.SeedDigest))
	return nil
}

func (a *App) rpaDesignerClearProfileDataBeforeBrowser(profileID string) (map[string]interface{}, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return nil, fmt.Errorf("重置实例数据节点缺少绑定实例")
	}
	if a == nil || a.browserMgr == nil {
		return nil, fmt.Errorf("browser manager is not initialized")
	}
	a.reconcileBrowserProfileRuntimeStates()
	opLock := a.profileOperationLock(profileID)
	opLock.Lock()
	defer opLock.Unlock()

	a.refreshBrowserProfileSharedRuntimeOverlay()
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileID]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("profile not found: %s", profileID)
	}
	if profile.Running {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("重置实例数据节点必须放在触发器后的第一个节点，且只能在浏览器打开前执行；当前实例已经运行，无法清空用户数据目录并重置指纹")
	}
	snapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()

	if err := a.clearStoppedProfileUserData(snapshot); err != nil {
		return nil, err
	}
	// 重置指纹：生成新的指纹根种子并按原意图重新投影，实例身份完全换新。
	if err := a.rotateStoppedProfileFingerprintSeed(profileID); err != nil {
		return nil, err
	}
	a.emitBrowserCookiesUpdated(profileID)
	a.emitProfileDataUpdated()
	return map[string]interface{}{
		"ok":               true,
		"operation":        "clear-user-data-and-reset-fingerprint",
		"mode":             "before-browser",
		"profileId":        profileID,
		"seedDigest":       snapshot.FingerprintIntent.SeedDigest,
		"fingerprintReset": true,
		"message":          "已在实例启动前清空用户数据目录、重置指纹并清除 Cookies",
	}, nil
}

func (a *App) rpaDesignerClearProfileCookiesOnly(profileID string) error {
	debugPort, err := a.getDebugPort(profileID)
	if err != nil {
		return fmt.Errorf("仅清除 Cookies 需要实例已运行且调试接口就绪: %w", err)
	}
	if _, err := cdpCall(debugPort, "Network.clearBrowserCookies", nil); err != nil {
		return err
	}
	a.emitBrowserCookiesUpdated(profileID)
	return nil
}

func rpaDesignerRunDeleteData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	items := rpaDesignerMapList(config["deleteList"])
	output := map[string]interface{}{"ok": true, "deleted": len(items), "clearAllData": rpaDesignerConfigBool(config, "clearAllData", false)}
	deletedVariables := []string{}
	deletedColumns := []string{}
	if rpaDesignerConfigBool(config, "clearAllData", false) {
		if runCtx == nil {
			return nil, fmt.Errorf("运行上下文未初始化")
		}
		variableCount := len(runCtx.Variables)
		tableRowsBefore := len(rpaDesignerRunTable(runCtx))
		// 邮箱账号池账号持久化在 Designer 设置/账号池存储中，不在运行变量里，
		// 因此这里仅清空当前运行数据，不会删除邮箱账号池的账号记录。
		for key := range runCtx.Variables {
			delete(runCtx.Variables, key)
		}
		rpaDesignerSetRunTable(runCtx, []map[string]interface{}{})
		output["deleted"] = 1
		output["deletedVariablesCount"] = variableCount
		output["deletedColumns"] = "[all]"
		output["tableRowsBefore"] = tableRowsBefore
		output["tableRows"] = 0
		output["variables"] = []string{"[all]"}
		output["columns"] = []string{"[all]"}
		return output, nil
	}
	for _, item := range items {
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		if itemType == "variable" {
			name := strings.TrimSpace(firstNonEmptyString(item["variableName"], item["name"]))
			if name != "" {
				delete(runCtx.Variables, name)
				deletedVariables = append(deletedVariables, name)
			}
			continue
		}
		columnID := strings.TrimSpace(firstNonEmptyString(item["columnId"], item["name"]))
		if columnID == "[all]" || columnID == "" {
			rpaDesignerSetRunTable(runCtx, []map[string]interface{}{})
			deletedColumns = append(deletedColumns, "[all]")
			continue
		}
		table := rpaDesignerRunTable(runCtx)
		for index := range table {
			delete(table[index], columnID)
		}
		rpaDesignerSetRunTable(runCtx, table)
		deletedColumns = append(deletedColumns, columnID)
	}
	output["variables"] = deletedVariables
	output["columns"] = deletedColumns
	output["tableRows"] = len(rpaDesignerRunTable(runCtx))
	return output, nil
}

func rpaDesignerRunLogData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	value := cloneInterfaceMap(runCtx.LastOutput)
	output := map[string]interface{}{"ok": true, "value": value, "lastOutput": value}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = value
	}
	return output, nil
}

func rpaDesignerRunSliceVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("切片变量缺少变量名")
	}
	value := runCtx.Variables[name]
	start := 0
	if rpaDesignerConfigBool(config, "startIdxEnabled", true) {
		start = rpaDesignerConfigInt(config, "startIndex", 0)
	}
	end := -1
	if rpaDesignerConfigBool(config, "endIdxEnabled", false) {
		end = rpaDesignerConfigInt(config, "endIndex", 0)
	}
	result := rpaDesignerSliceValue(value, start, end)
	return map[string]interface{}{"ok": true, "variableName": name, "value": result, "variable:" + name: result}, nil
}

func rpaDesignerRunIncreaseVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("增加变量缺少变量名")
	}
	current := rpaDesignerConditionNumber(runCtx.Variables[name])
	increaseBy := rpaDesignerConditionNumber(config["increaseBy"])
	next := current + increaseBy
	runCtx.Variables[name] = next
	return map[string]interface{}{"ok": true, "variableName": name, "previous": current, "increaseBy": increaseBy, "value": next, "variable:" + name: next}, nil
}

func rpaDesignerRunRegexVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("RegEx 变量缺少变量名")
	}
	expression := strings.TrimSpace(rpaDesignerConfigString(config, "expression", ""))
	if expression == "" {
		return nil, fmt.Errorf("RegEx 表达式不能为空")
	}
	flags := rpaDesignerRegexFlags(config["flag"])
	pattern := expression
	if strings.Contains(flags, "i") {
		pattern = "(?i)" + pattern
	}
	if strings.Contains(flags, "m") {
		pattern = "(?m)" + pattern
	}
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	source := rpaDesignerConditionComparableString(runCtx.Variables[name])
	method := strings.TrimSpace(rpaDesignerConfigString(config, "method", "match"))
	if method == "replace" {
		replacement := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["replaceVal"], runCtx))
		result := regex.ReplaceAllString(source, replacement)
		runCtx.Variables[name] = result
		return map[string]interface{}{"ok": true, "method": method, "variableName": name, "value": result, "variable:" + name: result}, nil
	}
	matches := regex.FindAllString(source, -1)
	value := ""
	if len(matches) > 0 {
		value = matches[0]
	}
	return map[string]interface{}{"ok": true, "method": method, "variableName": name, "value": value, "matches": matches, "matched": len(matches) > 0}, nil
}

func rpaDesignerRunDataMapping(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	source := rpaDesignerDataSourceValue(config, runCtx)
	mapped := rpaDesignerMapDataValue(source, rpaDesignerMapList(config["sources"]))
	output := map[string]interface{}{"ok": true, "value": mapped}
	rpaDesignerAssignDataOutput(output, config, runCtx, mapped)
	return output, nil
}

func rpaDesignerRunSortData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	source := rpaDesignerDataSourceValue(config, runCtx)
	sorted := rpaDesignerSortDataValue(source, config)
	output := map[string]interface{}{"ok": true, "value": sorted}
	rpaDesignerAssignDataOutput(output, config, runCtx, sorted)
	return output, nil
}

func rpaDesignerLoopID(node rpaDesignerWorkflowNode) string {
	loopID := strings.TrimSpace(rpaDesignerConfigString(node.Config, "loopId", ""))
	if loopID == "" {
		loopID = strings.TrimSpace(node.ID)
	}
	if loopID == "" {
		loopID = fmt.Sprintf("loop-%d", time.Now().UnixNano())
	}
	return loopID
}

func rpaDesignerLoopState(runCtx *rpaDesignerRunContext, loopID string) map[string]interface{} {
	loops := rpaDesignerLoopsMap(runCtx)
	if state, ok := loops[loopID].(map[string]interface{}); ok {
		return state
	}
	if state, ok := loops[loopID].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range state {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{"index": 0}
}

func rpaDesignerPutLoopState(runCtx *rpaDesignerRunContext, loopID string, state map[string]interface{}) {
	if runCtx == nil || strings.TrimSpace(loopID) == "" {
		return
	}
	loops := rpaDesignerLoopsMap(runCtx)
	loops[loopID] = state
	runCtx.Variables["__loops"] = loops
	runCtx.Variables["__lastLoopId"] = loopID
}

func rpaDesignerClearLoopState(runCtx *rpaDesignerRunContext, loopID string) {
	if runCtx == nil || strings.TrimSpace(loopID) == "" {
		return
	}
	loops := rpaDesignerLoopsMap(runCtx)
	delete(loops, loopID)
	runCtx.Variables["__loops"] = loops
}

func rpaDesignerLoopsMap(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if loops, ok := runCtx.Variables["__loops"].(map[string]interface{}); ok {
		return loops
	}
	if loops, ok := runCtx.Variables["__loops"].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range loops {
			out[key] = value
		}
		runCtx.Variables["__loops"] = out
		return out
	}
	out := map[string]interface{}{}
	runCtx.Variables["__loops"] = out
	return out
}

func rpaDesignerLastLoopID(runCtx *rpaDesignerRunContext) string {
	if runCtx == nil || runCtx.Variables == nil {
		return ""
	}
	return strings.TrimSpace(stringFromAny(runCtx.Variables["__lastLoopId"]))
}

func rpaDesignerLoopDataRefMap(runCtx *rpaDesignerRunContext) map[string]interface{} {
	out := map[string]interface{}{}
	if runCtx == nil || runCtx.Variables == nil {
		return out
	}
	loops, ok := runCtx.Variables["__loops"].(map[string]interface{})
	if !ok {
		if raw, ok := runCtx.Variables["__loops"].(map[string]any); ok {
			loops = map[string]interface{}{}
			for key, value := range raw {
				loops[key] = value
			}
		}
	}
	for loopID, rawState := range loops {
		state := anyMapFromAny(rawState)
		if len(state) == 0 {
			continue
		}
		current := state["current"]
		index := intFromAny(state["index"]) - 1
		if index < 0 {
			index = 0
		}
		out[loopID] = map[string]interface{}{
			"data":   current,
			"$index": index,
		}
	}
	return out
}

func (a *App) rpaDesignerLoopDataItems(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) ([]interface{}, error) {
	loopThrough := strings.TrimSpace(rpaDesignerConfigString(config, "loopThrough", "data-columns"))
	switch loopThrough {
	case "numbers":
		from := rpaDesignerConfigInt(config, "fromNumber", 1)
		to := rpaDesignerConfigInt(config, "toNumber", 10)
		step := 1
		if from > to {
			step = -1
		}
		out := []interface{}{}
		for value := from; ; value += step {
			out = append(out, value)
			if value == to {
				break
			}
		}
		return out, nil
	case "variable":
		value := runCtx.Variables[strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))]
		return rpaDesignerDataItemsFromValue(value), nil
	case "custom-data":
		value, err := rpaDesignerParseJSONValue(rpaDesignerConfigString(config, "loopData", "[]"))
		if err != nil {
			return nil, err
		}
		return rpaDesignerDataItemsFromValue(value), nil
	case "elements":
		selector := strings.TrimSpace(rpaDesignerConfigString(config, "elementSelector", ""))
		if selector == "" {
			return []interface{}{}, nil
		}
		elementConfig := cloneAnyMap(config)
		elementConfig["selector"] = selector
		target, execConfig, _ := rpaDesignerExecutionTargetAndConfig(session, elementConfig)
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.DebugPort, target, execConfig); err != nil {
			return nil, err
		}
		items, err := a.rpaDesignerLoopElementItems(ctx, session.DebugPort, target, execConfig)
		if err != nil {
			return nil, err
		}
		out := make([]interface{}, 0, len(items))
		for _, item := range items {
			out = append(out, item)
		}
		return out, nil
	case "data-columns", "table":
		fallthrough
	default:
		table := rpaDesignerRunTable(runCtx)
		out := make([]interface{}, 0, len(table))
		for _, row := range table {
			out = append(out, row)
		}
		return out, nil
	}
}

func (a *App) rpaDesignerLoopElementItems(ctx context.Context, debugPort int, target windowSyncTarget, config map[string]any) ([]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerLoopElementsExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "循环元素获取失败"))
	}
	raw, _ := output["items"].([]any)
	out := make([]interface{}, 0, len(raw))
	for _, item := range raw {
		out = append(out, item)
	}
	return out, nil
}

func rpaDesignerApplyLoopBounds(items []interface{}, config map[string]any) []interface{} {
	out := make([]interface{}, len(items))
	copy(out, items)
	if rpaDesignerConfigBool(config, "reverseLoop", false) {
		for left, right := 0, len(out)-1; left < right; left, right = left+1, right-1 {
			out[left], out[right] = out[right], out[left]
		}
	}
	start := rpaDesignerConfigInt(config, "startIndex", 0)
	if start < 0 {
		start = 0
	}
	if start > len(out) {
		start = len(out)
	}
	out = out[start:]
	maxLoop := rpaDesignerConfigInt(config, "maxLoop", 0)
	if maxLoop > 0 && maxLoop < len(out) {
		out = out[:maxLoop]
	}
	return out
}

func rpaDesignerDataInputValue(item map[string]any, runCtx *rpaDesignerRunContext) (interface{}, error) {
	if rpaDesignerConfigBool(item, "isFile", false) {
		path := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(item["filePath"], runCtx)))
		if path == "" {
			return "", nil
		}
		action := strings.TrimSpace(firstNonEmptyString(item["action"], item["csvAction"]))
		sheetName := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(item["xlsSheet"], runCtx)))
		sheetRange := strings.TrimSpace(rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(item["xlsRange"], runCtx)))
		return rpaDesignerInsertDataFileValue(path, action, sheetName, sheetRange)
	}
	value := rpaDesignerRenderConditionTemplate(item["value"], runCtx)
	if text, ok := value.(string); ok {
		if parsed, err := rpaDesignerTypedConditionValue(text); err == nil && parsed != text {
			return parsed, nil
		}
		if parsed, err := rpaDesignerParseJSONValue(text); err == nil {
			return parsed, nil
		}
	}
	return value, nil
}

func rpaDesignerInsertDataFileValue(path string, action string, sheetName string, sheetRange string) (interface{}, error) {
	data, contentType, err := rpaDesignerReadInsertDataFileSource(path)
	if err != nil {
		return nil, err
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "default"
	}
	ext := rpaDesignerInsertDataSourceExt(path)
	readAsJSON := strings.Contains(action, "json")
	switch {
	case action == "base64":
		return base64.StdEncoding.EncodeToString(data), nil
	case ext == ".json" || strings.Contains(strings.ToLower(contentType), "json"):
		var parsed interface{}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("插入数据 JSON 文件解析失败: %w", err)
		}
		return parsed, nil
	case readAsJSON && (ext == ".csv" || strings.Contains(strings.ToLower(contentType), "csv")):
		return rpaDesignerParseInsertDataCSV(data, strings.Contains(action, "header"))
	case readAsJSON && (ext == ".xlsx" || strings.Contains(strings.ToLower(contentType), "spreadsheetml")):
		return rpaDesignerParseInsertDataXLSX(data, sheetName, sheetRange, strings.Contains(action, "header"))
	case readAsJSON && ext == ".xls":
		return nil, fmt.Errorf("插入数据暂不支持旧版 .xls 文件 JSON 导入")
	case readAsJSON:
		if parsed, err := rpaDesignerParseInsertDataCSV(data, strings.Contains(action, "header")); err == nil {
			return parsed, nil
		}
		return nil, fmt.Errorf("插入数据文件不是可识别的 JSON/CSV 内容")
	default:
		return string(data), nil
	}
}

func rpaDesignerReadInsertDataFileSource(path string) ([]byte, string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return []byte{}, "", nil
	}
	if strings.HasPrefix(strings.ToLower(path), "data:") {
		body, contentType, err := rpaDesignerInsertDataDecodeDataURL(path)
		if err != nil {
			return nil, "", fmt.Errorf("读取插入数据 Data URL 失败: %w", err)
		}
		return body, contentType, nil
	}
	if parsed, err := url.Parse(path); err == nil {
		scheme := strings.ToLower(parsed.Scheme)
		if scheme == "http" || scheme == "https" {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			if err != nil {
				return nil, "", fmt.Errorf("创建插入数据文件请求失败: %w", err)
			}
			req.Header.Set("User-Agent", "Trace-Browser-RPA/1.0")
			resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
			if err != nil {
				return nil, "", fmt.Errorf("下载插入数据文件失败: %w", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				return nil, "", fmt.Errorf("下载插入数据文件失败: %s", resp.Status)
			}
			body, err := rpaDesignerReadLimitedInsertDataBody(resp.Body)
			if err != nil {
				return nil, "", err
			}
			return body, resp.Header.Get("Content-Type"), nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("读取插入数据文件失败: %w", err)
	}
	return data, "", nil
}

func rpaDesignerReadLimitedInsertDataBody(reader io.Reader) ([]byte, error) {
	const maxBytes = 16 * 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取插入数据文件内容失败: %w", err)
	}
	if len(body) > maxBytes {
		return nil, fmt.Errorf("插入数据文件超过当前 Runner 限制 16MB")
	}
	return body, nil
}

func rpaDesignerInsertDataDecodeDataURL(value string) ([]byte, string, error) {
	raw := strings.TrimPrefix(value, "data:")
	parts := strings.SplitN(raw, ",", 2)
	if len(parts) != 2 {
		return nil, "", fmt.Errorf("Data URL 格式无效")
	}
	meta := parts[0]
	contentType := "text/plain"
	if prefix := strings.Split(meta, ";")[0]; strings.TrimSpace(prefix) != "" {
		contentType = prefix
	}
	if strings.Contains(strings.ToLower(meta), ";base64") {
		body, err := base64.StdEncoding.DecodeString(parts[1])
		return body, contentType, err
	}
	decoded, err := url.QueryUnescape(parts[1])
	if err != nil {
		return nil, "", err
	}
	return []byte(decoded), contentType, nil
}

func rpaDesignerInsertDataSourceExt(path string) string {
	path = strings.TrimSpace(path)
	if parsed, err := url.Parse(path); err == nil && parsed.Path != "" {
		scheme := strings.ToLower(parsed.Scheme)
		if scheme == "http" || scheme == "https" {
			path = parsed.Path
		}
	}
	return strings.ToLower(filepath.Ext(path))
}

func rpaDesignerParseInsertDataCSV(data []byte, header bool) ([]interface{}, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("插入数据 CSV 解析失败: %w", err)
	}
	if !header {
		rows := make([]interface{}, 0, len(records))
		for _, record := range records {
			if rpaDesignerCSVRecordEmpty(record) {
				continue
			}
			row := make([]interface{}, 0, len(record))
			for _, value := range record {
				row = append(row, value)
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	if len(records) == 0 {
		return []interface{}{}, nil
	}
	headers := records[0]
	rows := make([]interface{}, 0, len(records)-1)
	for _, record := range records[1:] {
		if rpaDesignerCSVRecordEmpty(record) {
			continue
		}
		row := map[string]interface{}{}
		for index, headerName := range headers {
			name := strings.TrimSpace(headerName)
			if name == "" {
				name = fmt.Sprintf("column_%d", index+1)
			}
			value := ""
			if index < len(record) {
				value = record[index]
			}
			row[name] = value
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func rpaDesignerCSVRecordEmpty(record []string) bool {
	for _, value := range record {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

type rpaDesignerXLSXSheetRef struct {
	Name string
	ID   string
}

func rpaDesignerParseInsertDataXLSX(data []byte, sheetName string, rangeRef string, header bool) ([]interface{}, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("插入数据 xlsx 文件打开失败: %w", err)
	}
	workbookData, err := rpaDesignerXLSXReadZipFile(reader, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	sheets, err := rpaDesignerXLSXWorkbookSheets(workbookData)
	if err != nil {
		return nil, err
	}
	if len(sheets) == 0 {
		return []interface{}{}, nil
	}
	relsData, err := rpaDesignerXLSXReadZipFile(reader, "xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	rels, err := rpaDesignerXLSXWorkbookRelationships(relsData)
	if err != nil {
		return nil, err
	}
	selected := sheets[0]
	if strings.TrimSpace(sheetName) != "" {
		for _, sheet := range sheets {
			if sheet.Name == strings.TrimSpace(sheetName) {
				selected = sheet
				break
			}
		}
	}
	target := rels[selected.ID]
	if target == "" {
		return nil, fmt.Errorf("插入数据 xlsx 找不到工作表 %s", selected.Name)
	}
	sheetData, err := rpaDesignerXLSXReadZipFile(reader, rpaDesignerXLSXResolveTarget(target))
	if err != nil {
		return nil, err
	}
	sharedStrings := []string{}
	if sharedData, err := rpaDesignerXLSXReadZipFile(reader, "xl/sharedStrings.xml"); err == nil {
		sharedStrings, err = rpaDesignerXLSXSharedStrings(sharedData)
		if err != nil {
			return nil, err
		}
	}
	rows, minRow, maxRow, minCol, maxCol, err := rpaDesignerXLSXWorksheetRows(sheetData, sharedStrings)
	if err != nil {
		return nil, err
	}
	minRow, maxRow, minCol, maxCol, err = rpaDesignerXLSXApplyRange(rangeRef, minRow, maxRow, minCol, maxCol)
	if err != nil {
		return nil, err
	}
	return rpaDesignerXLSXRowsToData(rows, minRow, maxRow, minCol, maxCol, header), nil
}

func rpaDesignerXLSXReadZipFile(reader *zip.Reader, name string) ([]byte, error) {
	name = path.Clean(strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/"))
	for _, file := range reader.File {
		if path.Clean(file.Name) != name {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer opened.Close()
		return io.ReadAll(opened)
	}
	return nil, fmt.Errorf("xlsx 文件缺少 %s", name)
}

func rpaDesignerXLSXWorkbookSheets(data []byte) ([]rpaDesignerXLSXSheetRef, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	sheets := []rpaDesignerXLSXSheetRef{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xlsx workbook 解析失败: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "sheet" {
			continue
		}
		sheet := rpaDesignerXLSXSheetRef{}
		for _, attr := range start.Attr {
			switch attr.Name.Local {
			case "name":
				sheet.Name = attr.Value
			case "id":
				sheet.ID = attr.Value
			}
		}
		if sheet.ID != "" {
			sheets = append(sheets, sheet)
		}
	}
	return sheets, nil
}

func rpaDesignerXLSXWorkbookRelationships(data []byte) (map[string]string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	rels := map[string]string{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xlsx workbook relationships 解析失败: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "Relationship" {
			continue
		}
		id := ""
		target := ""
		for _, attr := range start.Attr {
			switch attr.Name.Local {
			case "Id":
				id = attr.Value
			case "Target":
				target = attr.Value
			}
		}
		if id != "" && target != "" {
			rels[id] = target
		}
	}
	return rels, nil
}

func rpaDesignerXLSXResolveTarget(target string) string {
	target = strings.TrimSpace(strings.ReplaceAll(target, "\\", "/"))
	if strings.HasPrefix(target, "/") {
		return path.Clean(strings.TrimPrefix(target, "/"))
	}
	if strings.HasPrefix(target, "xl/") {
		return path.Clean(target)
	}
	return path.Clean("xl/" + strings.TrimPrefix(target, "/"))
}

func rpaDesignerXLSXSharedStrings(data []byte) ([]string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	out := []string{}
	var builder strings.Builder
	inSI := false
	inText := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xlsx sharedStrings 解析失败: %w", err)
		}
		switch typed := token.(type) {
		case xml.StartElement:
			if typed.Name.Local == "si" {
				inSI = true
				builder.Reset()
			} else if inSI && typed.Name.Local == "t" {
				inText = true
			}
		case xml.CharData:
			if inSI && inText {
				builder.Write([]byte(typed))
			}
		case xml.EndElement:
			if typed.Name.Local == "t" {
				inText = false
			} else if typed.Name.Local == "si" {
				out = append(out, builder.String())
				inSI = false
			}
		}
	}
	return out, nil
}

func rpaDesignerXLSXWorksheetRows(data []byte, sharedStrings []string) (map[int]map[int]interface{}, int, int, int, int, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	rows := map[int]map[int]interface{}{}
	minRow, maxRow, minCol, maxCol := -1, -1, -1, -1
	type currentCell struct {
		ref       string
		cellType  string
		valueText string
		inline    strings.Builder
		inValue   bool
		inText    bool
	}
	var cell *currentCell
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, 0, 0, 0, fmt.Errorf("xlsx worksheet 解析失败: %w", err)
		}
		switch typed := token.(type) {
		case xml.StartElement:
			switch typed.Name.Local {
			case "c":
				cell = &currentCell{}
				for _, attr := range typed.Attr {
					switch attr.Name.Local {
					case "r":
						cell.ref = attr.Value
					case "t":
						cell.cellType = attr.Value
					}
				}
			case "v":
				if cell != nil {
					cell.inValue = true
					cell.valueText = ""
				}
			case "t":
				if cell != nil {
					cell.inText = true
				}
			}
		case xml.CharData:
			if cell != nil {
				if cell.inValue {
					cell.valueText += string(typed)
				}
				if cell.inText {
					cell.inline.Write([]byte(typed))
				}
			}
		case xml.EndElement:
			switch typed.Name.Local {
			case "v":
				if cell != nil {
					cell.inValue = false
				}
			case "t":
				if cell != nil {
					cell.inText = false
				}
			case "c":
				if cell == nil {
					continue
				}
				col, row, ok := rpaDesignerXLSXCellRefIndexes(cell.ref)
				if ok {
					if rows[row] == nil {
						rows[row] = map[int]interface{}{}
					}
					rows[row][col] = rpaDesignerXLSXCellValue(cell.cellType, cell.valueText, cell.inline.String(), sharedStrings)
					minRow, maxRow = rpaDesignerMinMaxIndex(minRow, maxRow, row)
					minCol, maxCol = rpaDesignerMinMaxIndex(minCol, maxCol, col)
				}
				cell = nil
			}
		}
	}
	return rows, minRow, maxRow, minCol, maxCol, nil
}

func rpaDesignerXLSXCellValue(cellType string, valueText string, inlineText string, sharedStrings []string) interface{} {
	valueText = strings.TrimSpace(valueText)
	switch strings.TrimSpace(cellType) {
	case "s":
		index, err := strconv.Atoi(valueText)
		if err == nil && index >= 0 && index < len(sharedStrings) {
			return sharedStrings[index]
		}
		return ""
	case "inlineStr":
		return inlineText
	case "b":
		return valueText == "1" || strings.EqualFold(valueText, "true")
	case "str":
		return valueText
	default:
		if valueText == "" {
			return inlineText
		}
		if number, err := strconv.ParseFloat(valueText, 64); err == nil {
			return number
		}
		return valueText
	}
}

func rpaDesignerMinMaxIndex(minValue int, maxValue int, value int) (int, int) {
	if minValue < 0 || value < minValue {
		minValue = value
	}
	if maxValue < 0 || value > maxValue {
		maxValue = value
	}
	return minValue, maxValue
}

func rpaDesignerXLSXApplyRange(rangeRef string, minRow int, maxRow int, minCol int, maxCol int) (int, int, int, int, error) {
	rangeRef = strings.TrimSpace(rangeRef)
	if rangeRef == "" {
		if minRow < 0 || minCol < 0 {
			return 0, -1, 0, -1, nil
		}
		return minRow, maxRow, minCol, maxCol, nil
	}
	parts := strings.Split(rangeRef, ":")
	if len(parts) > 2 {
		return 0, 0, 0, 0, fmt.Errorf("xlsx range 无效: %s", rangeRef)
	}
	startCol, startRow, ok := rpaDesignerXLSXCellRefIndexes(parts[0])
	if !ok {
		return 0, 0, 0, 0, fmt.Errorf("xlsx range 起点无效: %s", rangeRef)
	}
	endCol, endRow := startCol, startRow
	if len(parts) == 2 {
		var endOK bool
		endCol, endRow, endOK = rpaDesignerXLSXCellRefIndexes(parts[1])
		if !endOK {
			return 0, 0, 0, 0, fmt.Errorf("xlsx range 终点无效: %s", rangeRef)
		}
	}
	if endRow < startRow {
		startRow, endRow = endRow, startRow
	}
	if endCol < startCol {
		startCol, endCol = endCol, startCol
	}
	return startRow, endRow, startCol, endCol, nil
}

func rpaDesignerXLSXCellRefIndexes(ref string) (int, int, bool) {
	ref = strings.TrimSpace(strings.TrimPrefix(ref, "$"))
	if ref == "" {
		return 0, 0, false
	}
	ref = strings.ReplaceAll(ref, "$", "")
	col := 0
	index := 0
	for index < len(ref) {
		ch := ref[index]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A'+1)
		index++
	}
	if col == 0 || index >= len(ref) {
		return 0, 0, false
	}
	rowNumber, err := strconv.Atoi(ref[index:])
	if err != nil || rowNumber <= 0 {
		return 0, 0, false
	}
	return col - 1, rowNumber - 1, true
}

func rpaDesignerXLSXRowsToData(rows map[int]map[int]interface{}, minRow int, maxRow int, minCol int, maxCol int, header bool) []interface{} {
	if maxRow < minRow || maxCol < minCol {
		return []interface{}{}
	}
	tableRows := make([][]interface{}, 0, maxRow-minRow+1)
	for rowIndex := minRow; rowIndex <= maxRow; rowIndex++ {
		row := make([]interface{}, 0, maxCol-minCol+1)
		empty := true
		for colIndex := minCol; colIndex <= maxCol; colIndex++ {
			value := interface{}("")
			if rows[rowIndex] != nil {
				if cell, ok := rows[rowIndex][colIndex]; ok {
					value = cell
				}
			}
			if strings.TrimSpace(rpaDesignerConditionComparableString(value)) != "" {
				empty = false
			}
			row = append(row, value)
		}
		if !empty {
			tableRows = append(tableRows, row)
		}
	}
	if !header {
		out := make([]interface{}, 0, len(tableRows))
		for _, row := range tableRows {
			out = append(out, row)
		}
		return out
	}
	if len(tableRows) == 0 {
		return []interface{}{}
	}
	headers := tableRows[0]
	out := make([]interface{}, 0, len(tableRows)-1)
	for _, row := range tableRows[1:] {
		mapped := map[string]interface{}{}
		empty := true
		for index, rawHeader := range headers {
			name := strings.TrimSpace(rpaDesignerConditionComparableString(rawHeader))
			if name == "" {
				name = fmt.Sprintf("column_%d", index+1)
			}
			value := interface{}("")
			if index < len(row) {
				value = row[index]
			}
			if strings.TrimSpace(rpaDesignerConditionComparableString(value)) != "" {
				empty = false
			}
			mapped[name] = value
		}
		if !empty {
			out = append(out, mapped)
		}
	}
	return out
}

func rpaDesignerParseJSONValue(text string) (interface{}, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if !(strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) {
		return text, fmt.Errorf("不是 JSON")
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func rpaDesignerDataItemsFromValue(value interface{}) []interface{} {
	switch typed := value.(type) {
	case nil:
		return []interface{}{}
	case []interface{}:
		return typed
	case []string:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	case []map[string]interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	case map[string]interface{}:
		out := make([]interface{}, 0, len(typed))
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			out = append(out, map[string]interface{}{"key": key, "value": typed[key]})
		}
		return out
	case string:
		if parsed, err := rpaDesignerParseJSONValue(typed); err == nil {
			return rpaDesignerDataItemsFromValue(parsed)
		}
		lines := regexp.MustCompile(`[\r\n]+`).Split(typed, -1)
		out := []interface{}{}
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				out = append(out, line)
			}
		}
		if len(out) == 0 && typed != "" {
			out = append(out, typed)
		}
		return out
	default:
		return []interface{}{typed}
	}
}

func rpaDesignerRunTable(runCtx *rpaDesignerRunContext) []map[string]interface{} {
	if runCtx == nil || runCtx.Variables == nil {
		return []map[string]interface{}{}
	}
	return rpaDesignerTableFromAny(runCtx.Variables["__table"])
}

func rpaDesignerSetRunTable(runCtx *rpaDesignerRunContext, table []map[string]interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.Variables["__table"] = table
}

func rpaDesignerTableFromAny(value interface{}) []map[string]interface{} {
	raw, ok := value.([]interface{})
	if ok {
		out := make([]map[string]interface{}, 0, len(raw))
		for _, item := range raw {
			if mapped, ok := item.(map[string]interface{}); ok {
				out = append(out, mapped)
			} else if mapped, ok := item.(map[string]any); ok {
				row := map[string]interface{}{}
				for key, val := range mapped {
					row[key] = val
				}
				out = append(out, row)
			}
		}
		return out
	}
	if typed, ok := value.([]map[string]interface{}); ok {
		out := make([]map[string]interface{}, len(typed))
		copy(out, typed)
		return out
	}
	if typed, ok := value.([]map[string]any); ok {
		out := make([]map[string]interface{}, 0, len(typed))
		for _, item := range typed {
			row := map[string]interface{}{}
			for key, val := range item {
				row[key] = val
			}
			out = append(out, row)
		}
		return out
	}
	return []map[string]interface{}{}
}

func rpaDesignerSliceValue(value interface{}, start int, end int) interface{} {
	if start < 0 {
		start = 0
	}
	switch typed := value.(type) {
	case []interface{}:
		if end < 0 || end > len(typed) {
			end = len(typed)
		}
		if start > end {
			start = end
		}
		return typed[start:end]
	default:
		runes := []rune(rpaDesignerConditionComparableString(value))
		if end < 0 || end > len(runes) {
			end = len(runes)
		}
		if start > end {
			start = end
		}
		return string(runes[start:end])
	}
}

func rpaDesignerRegexFlags(value interface{}) string {
	items := rpaDesignerStringSliceFromAny(value)
	seen := map[string]bool{}
	var b strings.Builder
	for _, item := range items {
		for _, ch := range item {
			flag := string(ch)
			if (flag == "i" || flag == "m" || flag == "g") && !seen[flag] {
				seen[flag] = true
				b.WriteString(flag)
			}
		}
	}
	return b.String()
}

func rpaDesignerDataSourceValue(config map[string]any, runCtx *rpaDesignerRunContext) interface{} {
	switch strings.TrimSpace(rpaDesignerConfigString(config, "dataSource", "table")) {
	case "variable":
		return runCtx.Variables[strings.TrimSpace(rpaDesignerConfigString(config, "varSourceName", ""))]
	case "detail-results", "details", "ecommerce-detail-results":
		return rpaDesignerDetailResultsPayload(runCtx)
	case "detail-results-flat", "details-flat", "ecommerce-detail-results-flat":
		items := rpaDesignerInterfaceSliceFromMaps(rpaDesignerDetailResultsPayload(runCtx))
		if flat := rpaDesignerFlattenDetailResultsForCSV(items); flat != nil {
			return flat
		}
		return []map[string]interface{}{}
	case "last-detail-result", "last-detail", "current-detail-result":
		if last := anyMapFromAny(runCtxValue(runCtx, "__lastDetailResult")); len(last) > 0 {
			return []interface{}{rpaDesignerNormalizeDetailResult(last)}
		}
		return []interface{}{}
	case "last-skus", "skus":
		if rows := rpaDesignerRowsFromAny(runCtxValue(runCtx, "__lastSkus")); len(rows) > 0 {
			return rows
		}
		if last := anyMapFromAny(runCtxValue(runCtx, "__lastDetailResult")); len(last) > 0 {
			return rpaDesignerRowsFromAny(last["skus"])
		}
		return []map[string]interface{}{}
	default:
		return rpaDesignerRunTable(runCtx)
	}
}

func rpaDesignerMapDataValue(source interface{}, mappings []map[string]any) interface{} {
	mapOne := func(item interface{}) interface{} {
		row := rpaDesignerMapFromAny(item)
		if len(mappings) == 0 {
			return row
		}
		out := map[string]interface{}{}
		for _, mapping := range mappings {
			sourceName := strings.TrimSpace(firstNonEmptyString(mapping["name"], mapping["source"], mapping["sourceName"]))
			sourcePath := strings.TrimSpace(firstNonEmptyString(mapping["path"], mapping["dataPath"], mapping["sourcePath"]))
			if sourceName == "" && sourcePath == "" {
				continue
			}
			value := interface{}(nil)
			valueFound := false
			if sourcePath != "" {
				value, valueFound = rpaDesignerDataPathGet(row, sourcePath)
			}
			if !valueFound && sourceName != "" {
				value, valueFound = row[sourceName]
			}
			if !valueFound {
				value = nil
			}
			destinations := rpaDesignerMapList(mapping["destinations"])
			if directDest := strings.TrimSpace(firstNonEmptyString(mapping["destination"], mapping["destName"], mapping["destinationName"], mapping["outputName"], mapping["targetName"])); directDest != "" {
				destinations = append(destinations, map[string]any{"name": directDest})
			}
			if len(destinations) == 0 {
				outputName := sourceName
				if outputName == "" {
					outputName = rpaDesignerLastDataPathSegment(sourcePath)
				}
				if outputName == "" {
					outputName = "value"
				}
				out[outputName] = value
				continue
			}
			for _, destination := range destinations {
				destName := strings.TrimSpace(firstNonEmptyString(destination["name"], destination["destination"], destination["destName"]))
				if destName != "" {
					out[destName] = value
				}
			}
		}
		return out
	}
	items := rpaDesignerDataItemsFromValue(source)
	if len(items) == 0 {
		return []interface{}{}
	}
	if len(items) == 1 {
		if _, ok := items[0].(map[string]interface{}); ok {
			return mapOne(items[0])
		}
	}
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		out = append(out, mapOne(item))
	}
	return out
}

func rpaDesignerLastDataPathSegment(path string) string {
	path = strings.TrimSpace(strings.TrimPrefix(path, "."))
	if path == "" {
		return ""
	}
	parts := strings.Split(path, ".")
	for index := len(parts) - 1; index >= 0; index-- {
		part := strings.TrimSpace(parts[index])
		if part == "" {
			continue
		}
		if _, err := strconv.Atoi(part); err == nil {
			continue
		}
		return part
	}
	return ""
}

func rpaDesignerAssignDataOutput(output map[string]interface{}, config map[string]any, runCtx *rpaDesignerRunContext, value interface{}) {
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" || rpaDesignerConfigBool(config, "assignVariable", false) {
		if variableName == "" {
			variableName = strings.TrimSpace(rpaDesignerConfigString(config, "varSourceName", ""))
		}
		if variableName != "" {
			runCtx.Variables[variableName] = value
			output["variable:"+variableName] = value
		}
	}
	if strings.TrimSpace(rpaDesignerConfigString(config, "dataSource", "table")) == "table" && !rpaDesignerConfigBool(config, "assignVariable", false) {
		table := rpaDesignerTableFromAny(value)
		rpaDesignerSetRunTable(runCtx, table)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
	}
}

func rpaDesignerChildWorkflowVariables(config map[string]any, runCtx *rpaDesignerRunContext) map[string]interface{} {
	out := map[string]interface{}{}
	if runCtx == nil {
		return out
	}
	for key, value := range rpaDesignerPlainMapFromAny(config["variables"]) {
		if strings.TrimSpace(key) != "" {
			out[key] = value
		}
	}
	for key, value := range rpaDesignerPlainMapFromAny(config["data"]) {
		if strings.TrimSpace(key) != "" {
			out[key] = value
		}
	}
	if rpaDesignerConfigBool(config, "insertAllVars", false) {
		for key, value := range runCtx.Variables {
			if strings.HasPrefix(key, "__") {
				continue
			}
			out[key] = value
		}
	} else {
		for _, name := range strings.Split(rpaDesignerConfigString(config, "insertVars", ""), ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if value, ok := runCtx.Variables[name]; ok {
				out[name] = value
			}
		}
	}
	globalData := map[string]interface{}{}
	if rpaDesignerConfigBool(config, "insertAllGlobalData", false) {
		for key, value := range rpaDesignerPlainMapFromAny(runCtx.Variables["__globalData"]) {
			globalData[key] = value
		}
	}
	if raw := strings.TrimSpace(rpaDesignerConfigString(config, "globalData", "")); raw != "" {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			for key, value := range parsed {
				globalData[key] = value
			}
		}
	}
	for key, value := range rpaDesignerPlainMapFromAny(config["globalData"]) {
		if strings.TrimSpace(key) != "" {
			globalData[key] = value
		}
	}
	if len(globalData) > 0 {
		out["__globalData"] = globalData
	}
	return out
}

func rpaDesignerWorkflowResultMap(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if raw, ok := runCtx.Variables["__workflows"].(map[string]interface{}); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	if raw, ok := runCtx.Variables["__workflows"].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{}
}

func rpaDesignerExportPayload(config map[string]any, runCtx *rpaDesignerRunContext) (interface{}, string, error) {
	source := strings.TrimSpace(rpaDesignerConfigString(config, "dataToExport", "data-columns"))
	if source == "" {
		source = "data-columns"
	}
	switch source {
	case "data-columns", "table":
		table := rpaDesignerRunTable(runCtx)
		if len(table) == 0 {
			name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
			if name != "" && runCtx != nil && runCtx.Variables != nil {
				if value, ok := runCtx.Variables[name]; ok && !rpaDesignerExportPayloadEmpty(value) {
					return value, "variable:fallback", nil
				}
			}
		}
		return table, source, nil
	case "detail-results", "details", "ecommerce-detail-results":
		results := rpaDesignerDetailResultsPayload(runCtx)
		if len(results) == 0 {
			return []map[string]interface{}{}, source, nil
		}
		return results, source, nil
	case "variable":
		name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
		if name == "" {
			variables := map[string]interface{}{}
			if runCtx != nil {
				for key, value := range runCtx.Variables {
					if !strings.HasPrefix(key, "__") {
						variables[key] = value
					}
				}
			}
			return variables, source, nil
		}
		if runCtx == nil || runCtx.Variables == nil {
			return nil, source, nil
		}
		return runCtx.Variables[name], source, nil
	case "workflow":
		refKey := strings.TrimSpace(rpaDesignerConfigString(config, "refKey", ""))
		if refKey == "" {
			return rpaDesignerWorkflowResultMap(runCtx), source, nil
		}
		return rpaDesignerWorkflowResultMap(runCtx)[refKey], source, nil
	case "google-sheets":
		return nil, source, fmt.Errorf("Designer Runner 暂未接入 Google Sheets 数据源")
	default:
		return nil, source, fmt.Errorf("暂不支持的导出数据源: %s", source)
	}
}

func rpaDesignerDetailResultsPayload(runCtx *rpaDesignerRunContext) []map[string]interface{} {
	if runCtx == nil || runCtx.Variables == nil {
		return []map[string]interface{}{}
	}
	values := anySliceFromAny(runCtx.Variables["__detailResults"])
	if len(values) == 0 {
		if last := anyMapFromAny(runCtx.Variables["__lastDetailResult"]); len(last) > 0 {
			values = []interface{}{last}
		}
	}
	out := make([]map[string]interface{}, 0, len(values))
	for _, value := range values {
		if normalized := rpaDesignerNormalizeDetailResult(value); len(normalized) > 0 {
			out = append(out, normalized)
		}
	}
	return out
}

func rpaDesignerInterfaceSliceFromMaps(items []map[string]interface{}) []interface{} {
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	return out
}

func rpaDesignerNormalizeDetailResult(value interface{}) map[string]interface{} {
	raw := anyMapFromAny(value)
	if len(raw) == 0 {
		return map[string]interface{}{}
	}
	product := map[string]interface{}{}
	if target := anyMapFromAny(raw["target"]); len(target) > 0 {
		rpaDesignerApplyClickTargetAliases(product, target)
		for key, item := range target {
			switch key {
			case "text", "title":
				rpaDesignerAssignIfMissing(product, "listTitle", item)
			case "href", "url", "normalizedUrl":
				rpaDesignerAssignIfMissing(product, "detailUrl", item)
			case "rowIndex":
				rpaDesignerAssignIfMissing(product, "sourceRowIndex", item)
			case "boundingRect", "itemBoundingRect", "selector", "targetSelector", "status":
				continue
			default:
				rpaDesignerAssignIfMissing(product, key, item)
			}
		}
	}
	for key, item := range raw {
		switch key {
		case "target", "details", "skus", "rows":
			continue
		}
		product[key] = item
	}
	if details := anyMapFromAny(raw["details"]); len(details) > 0 {
		for key, item := range details {
			product[key] = item
		}
	}
	skus := rpaDesignerRowsFromAny(raw["skus"])
	if len(skus) == 0 {
		skus = rpaDesignerRowsFromAny(raw["rows"])
	}
	product["skus"] = skus
	return product
}

func rpaDesignerExportPayloadEmpty(value interface{}) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []interface{}:
		return len(typed) == 0
	case []map[string]interface{}:
		return len(typed) == 0
	case map[string]interface{}:
		return len(typed) == 0
	default:
		return false
	}
}

func rpaDesignerApplyExportFieldConfig(payload interface{}, config map[string]any) interface{} {
	excluded := rpaDesignerExportFieldExclusions(config)
	if len(excluded) > 0 {
		payload = rpaDesignerApplyExportFieldExclusions(payload, excluded)
	}
	mappings := rpaDesignerExportFieldMappings(config)
	if len(mappings) == 0 {
		return payload
	}
	return rpaDesignerApplyExportFieldMappings(payload, mappings)
}

func rpaDesignerApplyExportFieldExclusions(value interface{}, excluded map[string]bool) interface{} {
	switch typed := value.(type) {
	case []interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, rpaDesignerApplyExportFieldExclusions(item, excluded))
		}
		return out
	case []map[string]interface{}:
		out := make([]map[string]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, anyMapFromAny(rpaDesignerApplyExportFieldExclusions(item, excluded)))
		}
		return out
	case map[string]interface{}:
		out := map[string]interface{}{}
		for key, item := range typed {
			if excluded[strings.TrimSpace(key)] {
				continue
			}
			out[key] = rpaDesignerApplyExportFieldExclusions(item, excluded)
		}
		return out
	default:
		return value
	}
}

func rpaDesignerApplyExportFieldMappings(value interface{}, mappings map[string]string) interface{} {
	switch typed := value.(type) {
	case []interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, rpaDesignerApplyExportFieldMappings(item, mappings))
		}
		return out
	case []map[string]interface{}:
		out := make([]map[string]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, anyMapFromAny(rpaDesignerApplyExportFieldMappings(item, mappings)))
		}
		return out
	case map[string]interface{}:
		out := map[string]interface{}{}
		for key, item := range typed {
			nextKey := strings.TrimSpace(mappings[key])
			if nextKey == "" {
				nextKey = key
			}
			out[nextKey] = rpaDesignerApplyExportFieldMappings(item, mappings)
		}
		return out
	default:
		return value
	}
}

func rpaDesignerExportFieldMappings(config map[string]any) map[string]string {
	out := map[string]string{}
	add := func(source string, target string) {
		source = strings.TrimSpace(source)
		target = strings.TrimSpace(target)
		if source != "" && target != "" {
			out[source] = target
		}
	}
	for _, key := range []string{"fieldMappings", "exportFieldMappings", "fieldAliases"} {
		value, ok := config[key]
		if !ok || value == nil {
			continue
		}
		for source, target := range rpaDesignerExportFieldMappingsFromAny(value) {
			add(source, target)
		}
	}
	return out
}

func rpaDesignerExportFieldMappingsFromAny(value interface{}) map[string]string {
	out := map[string]string{}
	switch typed := value.(type) {
	case map[string]interface{}:
		for source, target := range typed {
			if nested := anyMapFromAny(target); len(nested) > 0 {
				out[source] = firstNonEmptyString(nested["target"], nested["to"], nested["label"], nested["name"])
			} else {
				out[source] = stringFromAny(target)
			}
		}
	case []interface{}:
		for _, item := range typed {
			record := anyMapFromAny(item)
			if rpaDesignerExportFieldRecordDisabled(record) {
				continue
			}
			source := firstNonEmptyString(record["source"], record["from"], record["key"], record["name"], record["field"])
			target := firstNonEmptyString(record["target"], record["to"], record["label"], record["exportName"], record["title"])
			if strings.TrimSpace(source) != "" && strings.TrimSpace(target) != "" {
				out[source] = target
			}
		}
	case string:
		for _, line := range regexp.MustCompile(`[\r\n,]+`).Split(typed, -1) {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := regexp.MustCompile(`\s*(=>|:|=)\s*`).Split(line, 2)
			if len(parts) == 2 {
				out[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
			}
		}
	}
	return out
}

func rpaDesignerExportFieldExclusions(config map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, key := range []string{"fieldMappings", "exportFieldMappings", "fieldAliases"} {
		value, ok := config[key]
		if !ok || value == nil {
			continue
		}
		for _, field := range rpaDesignerExportFieldExclusionsFromAny(value) {
			field = strings.TrimSpace(field)
			if field != "" {
				out[field] = true
			}
		}
	}
	return out
}

func rpaDesignerExportFieldExclusionsFromAny(value interface{}) []string {
	out := []string{}
	for _, item := range rpaDesignerMapList(value) {
		if !rpaDesignerExportFieldRecordDisabled(item) {
			continue
		}
		source := firstNonEmptyString(item["source"], item["from"], item["key"], item["name"], item["field"])
		if strings.TrimSpace(source) != "" {
			out = append(out, source)
		}
	}
	return out
}

func rpaDesignerExportFieldRecordDisabled(record map[string]any) bool {
	if value, ok := record["enabled"]; ok && !boolFromAny(value) {
		return true
	}
	if value, ok := record["export"]; ok && !boolFromAny(value) {
		return true
	}
	if value, ok := record["include"]; ok && !boolFromAny(value) {
		return true
	}
	if boolFromAny(record["disabled"]) || boolFromAny(record["exclude"]) {
		return true
	}
	return false
}

func rpaDesignerExportFieldOrder(config map[string]any) []string {
	raw := rpaDesignerStringSliceFromAny(firstConfiguredExportFieldOrder(config))
	mappings := rpaDesignerExportFieldMappings(config)
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if mapped := strings.TrimSpace(mappings[item]); mapped != "" {
			item = mapped
		}
		if !seen[item] {
			out = append(out, item)
			seen[item] = true
		}
	}
	return out
}

func firstConfiguredExportFieldOrder(config map[string]any) interface{} {
	for _, key := range []string{"fieldOrder", "exportFieldOrder", "csvFieldOrder"} {
		if value, ok := config[key]; ok {
			return value
		}
	}
	return nil
}

func rpaDesignerExportPreview(payload interface{}, exportType string, config map[string]any) map[string]interface{} {
	limit := rpaDesignerConfigInt(config, "previewRows", 5)
	if limit <= 0 {
		limit = 5
	}
	if limit > 50 {
		limit = 50
	}
	preview := map[string]interface{}{
		"type":        strings.TrimSpace(exportType),
		"previewRows": limit,
	}
	if strings.TrimSpace(exportType) == "csv" {
		rows := rpaDesignerCSVRows(payload, config)
		preview["rowCount"] = rpaDesignerMaxInt(len(rows)-1, 0)
		if len(rows) > 0 {
			preview["headers"] = rows[0]
			end := rpaDesignerMinInt(len(rows), limit+1)
			preview["rows"] = rows[1:end]
		}
		return preview
	}
	if rpaDesignerExportTypeIsPlainText(exportType) {
		text, err := rpaDesignerPlainTextExportText(payload, config)
		if err == nil {
			preview["text"] = text
			lines := regexp.MustCompile(`\r\n|\n|\r`).Split(text, -1)
			if len(lines) > limit {
				preview["lines"] = lines[:limit]
			} else {
				preview["lines"] = lines
			}
			preview["rowCount"] = len(rpaDesignerPlainTextTemplateItems(payload))
		}
		items := rpaDesignerDataItemsFromValue(payload)
		if len(items) > 0 {
			end := rpaDesignerMinInt(len(items), limit)
			preview["items"] = items[:end]
		} else {
			preview["items"] = []interface{}{}
		}
		return preview
	}
	// JSON exports preserve a single object or scalar as one record. In
	// particular, do not turn objects into key/value rows or parse strings.
	items := []interface{}{payload}
	switch typed := payload.(type) {
	case []interface{}:
		items = typed
	case []map[string]interface{}:
		items = rpaDesignerInterfaceSliceFromMaps(typed)
	case []string:
		items = make([]interface{}, len(typed))
		for index, item := range typed {
			items[index] = item
		}
	}
	preview["rowCount"] = len(items)
	if len(items) > 0 {
		end := rpaDesignerMinInt(len(items), limit)
		preview["items"] = items[:end]
	} else {
		preview["items"] = []interface{}{}
	}
	return preview
}

func rpaDesignerExportTypeIsPlainText(exportType string) bool {
	switch strings.TrimSpace(exportType) {
	case "plain-text", "text", "txt":
		return true
	default:
		return false
	}
}

func rpaDesignerMaxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

func rpaDesignerMinInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func rpaDesignerFormatExportData(payload interface{}, exportType string, config map[string]any) (string, string, string, error) {
	switch strings.TrimSpace(exportType) {
	case "", "json":
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return "", "", "", fmt.Errorf("导出 JSON 编码失败: %w", err)
		}
		return string(data), "application/json", ".json", nil
	case "csv":
		text, err := rpaDesignerCSVText(payload, rpaDesignerConfigString(config, "csvDelimiter", ","), rpaDesignerConfigBool(config, "addBOMHeader", true), config)
		if err != nil {
			return "", "", "", err
		}
		return text, "text/csv", ".csv", nil
	case "plain-text", "text", "txt":
		text, err := rpaDesignerPlainTextExportText(payload, config)
		if err != nil {
			return "", "", "", err
		}
		return text, "text/plain", ".txt", nil
	default:
		return "", "", "", fmt.Errorf("暂不支持的导出格式: %s", exportType)
	}
}

func rpaDesignerPlainTextExportText(payload interface{}, config map[string]any) (string, error) {
	template := strings.TrimSpace(firstNonEmptyString(
		config["textTemplate"],
		config["plainTextTemplate"],
		config["exportTemplate"],
		config["template"],
	))
	if template == "" {
		return rpaDesignerConditionComparableString(payload), nil
	}
	rowSeparator := rpaDesignerDecodeExportTextEscapes(rpaDesignerConfigString(config, "rowSeparator", "\n"))
	if rowSeparator == "" {
		rowSeparator = "\n"
	}
	items := rpaDesignerPlainTextTemplateItems(payload)
	if len(items) == 0 {
		return "", nil
	}
	lines := make([]string, 0, len(items))
	for index, item := range items {
		context := rpaDesignerPlainTextTemplateContext(item, index, len(items))
		lines = append(lines, rpaDesignerRenderPlainTextTemplate(template, context))
	}
	return strings.Join(lines, rowSeparator), nil
}

func rpaDesignerDecodeExportTextEscapes(value string) string {
	return strings.NewReplacer(
		`\\`, `\`,
		`\r`, "\r",
		`\n`, "\n",
		`\t`, "\t",
	).Replace(value)
}

func rpaDesignerPlainTextTemplateItems(payload interface{}) []interface{} {
	items := rpaDesignerDataItemsFromValue(payload)
	if flatDetailRows := rpaDesignerFlattenDetailResultsForCSV(items); len(flatDetailRows) > 0 {
		out := make([]interface{}, 0, len(flatDetailRows))
		for _, row := range flatDetailRows {
			out = append(out, row)
		}
		return out
	}
	switch typed := payload.(type) {
	case map[string]interface{}:
		return []interface{}{typed}
	default:
		return items
	}
}

func rpaDesignerPlainTextTemplateContext(item interface{}, index int, total int) map[string]interface{} {
	row := rpaDesignerPlainMapFromAny(item)
	context := map[string]interface{}{
		"index":     index,
		"rowNumber": index + 1,
		"total":     total,
		"item":      item,
		"row":       item,
		"value":     item,
	}
	for key, value := range row {
		context[key] = value
	}
	return context
}

func rpaDesignerRenderPlainTextTemplate(template string, context map[string]interface{}) string {
	re := regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)
	return re.ReplaceAllStringFunc(template, func(token string) string {
		matches := re.FindStringSubmatch(token)
		if len(matches) < 2 {
			return ""
		}
		path := strings.TrimSpace(matches[1])
		if path == "" {
			return ""
		}
		for _, prefix := range []string{"item.", "row.", "$item.", "$row."} {
			path = strings.TrimPrefix(path, prefix)
		}
		if value, ok := rpaDesignerDataPathGet(context, path); ok {
			return rpaDesignerConditionComparableString(value)
		}
		return ""
	})
}

func rpaDesignerCSVText(payload interface{}, delimiter string, addBOM bool, config map[string]any) (string, error) {
	rows := rpaDesignerCSVRows(payload, config)
	var buffer bytes.Buffer
	if addBOM {
		buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	writer := csv.NewWriter(&buffer)
	if comma := []rune(delimiter); len(comma) > 0 && comma[0] != '\r' && comma[0] != '\n' && comma[0] != '"' {
		writer.Comma = comma[0]
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return "", fmt.Errorf("导出 CSV 写入失败: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", fmt.Errorf("导出 CSV 编码失败: %w", err)
	}
	return buffer.String(), nil
}

func rpaDesignerCSVRows(payload interface{}, config map[string]any) [][]string {
	items := rpaDesignerDataItemsFromValue(payload)
	variableRecord := false
	if strings.TrimSpace(rpaDesignerConfigString(config, "dataToExport", "")) == "variable" {
		if record, ok := rpaDesignerPlainMapFromAnyOK(payload); ok {
			items = []interface{}{record}
			variableRecord = true
		}
	}
	if !variableRecord {
		if flatDetailRows := rpaDesignerFlattenDetailResultsForCSV(items); len(flatDetailRows) > 0 {
			items = make([]interface{}, 0, len(flatDetailRows))
			for _, row := range flatDetailRows {
				items = append(items, row)
			}
		}
	}
	if len(items) == 0 {
		return [][]string{{"value"}}
	}
	hasMap := false
	headersSet := map[string]bool{}
	for _, item := range items {
		if row, ok := rpaDesignerPlainMapFromAnyOK(item); ok && len(row) > 0 {
			hasMap = true
			for key := range row {
				headersSet[key] = true
			}
		}
	}
	if !hasMap {
		rows := [][]string{{"value"}}
		for _, item := range items {
			rows = append(rows, []string{rpaDesignerConditionComparableString(item)})
		}
		return rows
	}
	headers := make([]string, 0, len(headersSet))
	for key := range headersSet {
		headers = append(headers, key)
	}
	headers = rpaDesignerOrderCSVHeaders(headers, rpaDesignerExportFieldOrder(config))
	rows := [][]string{headers}
	for _, item := range items {
		mapped := rpaDesignerPlainMapFromAny(item)
		row := make([]string, 0, len(headers))
		for _, header := range headers {
			row = append(row, rpaDesignerConditionComparableString(mapped[header]))
		}
		rows = append(rows, row)
	}
	return rows
}

func rpaDesignerOrderCSVHeaders(headers []string, fieldOrder []string) []string {
	headersSet := map[string]bool{}
	for _, header := range headers {
		headersSet[header] = true
	}
	out := make([]string, 0, len(headers))
	used := map[string]bool{}
	for _, field := range fieldOrder {
		field = strings.TrimSpace(field)
		if field != "" && headersSet[field] && !used[field] {
			out = append(out, field)
			used[field] = true
		}
	}
	rest := make([]string, 0, len(headers))
	for _, header := range headers {
		if !used[header] {
			rest = append(rest, header)
		}
	}
	sort.Strings(rest)
	out = append(out, rest...)
	return out
}

func rpaDesignerFlattenDetailResultsForCSV(items []interface{}) []map[string]interface{} {
	out := []map[string]interface{}{}
	detected := false
	for _, item := range items {
		raw := anyMapFromAny(item)
		if len(raw) == 0 {
			continue
		}
		hasDetailShape := len(anyMapFromAny(raw["details"])) > 0 || len(anyMapFromAny(raw["target"])) > 0 || len(anySliceFromAny(raw["skus"])) > 0 || len(anySliceFromAny(raw["rows"])) > 0
		if !hasDetailShape {
			continue
		}
		detected = true
		product := rpaDesignerNormalizeDetailResult(raw)
		skus := rpaDesignerRowsFromAny(product["skus"])
		delete(product, "skus")
		if len(skus) == 0 {
			out = append(out, rpaDesignerFlattenMapForCSV(product, ""))
			continue
		}
		for _, sku := range skus {
			row := rpaDesignerFlattenMapForCSV(product, "")
			flatSKU := rpaDesignerFlattenMapForCSV(sku, "")
			for key, value := range flatSKU {
				row[key] = value
			}
			out = append(out, row)
		}
	}
	if !detected {
		return nil
	}
	return out
}

func rpaDesignerFlattenMapForCSV(input map[string]interface{}, prefix string) map[string]interface{} {
	out := map[string]interface{}{}
	for key, value := range input {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if strings.HasPrefix(key, "__") {
			continue
		}
		nextKey := key
		if prefix != "" {
			nextKey = prefix + "." + key
		}
		switch typed := value.(type) {
		case map[string]interface{}:
			for childKey, childValue := range rpaDesignerFlattenMapForCSV(typed, nextKey) {
				out[childKey] = childValue
			}
		default:
			out[nextKey] = value
		}
	}
	return out
}

func rpaDesignerBlocksGroupDefinition(config map[string]any) rpaDesignerWorkflowDefinition {
	blocks := rpaDesignerMapList(config["blocks"])
	definition := rpaDesignerWorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []rpaDesignerWorkflowNode{},
		Edges:         []rpaDesignerWorkflowEdge{},
		Variables:     map[string]string{},
		Settings:      map[string]string{},
	}
	for index, block := range blocks {
		nodeID := strings.TrimSpace(firstNonEmptyString(block["itemId"], block["nodeId"]))
		if nodeID == "" {
			nodeID = fmt.Sprintf("group-node-%03d", index+1)
		}
		nodeType := strings.TrimSpace(firstNonEmptyString(block["type"], block["label"], block["id"]))
		if nodeType == "blocks-group-2" {
			nodeType = "blocks-group"
		}
		if nodeType == "" {
			nodeType = "unknown"
		}
		nodeConfig := rpaDesignerOptionalAnyMap(block["data"])
		if len(nodeConfig) == 0 {
			nodeConfig = rpaDesignerOptionalAnyMap(block["config"])
		}
		definition.Nodes = append(definition.Nodes, rpaDesignerWorkflowNode{
			ID:     nodeID,
			Type:   nodeType,
			Label:  nodeType,
			Config: nodeConfig,
		})
		if index > 0 {
			definition.Edges = append(definition.Edges, rpaDesignerWorkflowEdge{
				ID:       fmt.Sprintf("group-edge-%03d", index),
				Source:   definition.Nodes[index-1].ID,
				Target:   nodeID,
				EdgeType: "normal",
			})
		}
	}
	return definition
}

func rpaDesignerSetRuntimeValue(runCtx *rpaDesignerRunContext, key string, value interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.Variables[key] = value
}

func rpaDesignerWaitConnectionState(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if raw, ok := runCtx.Variables["__waitConnections"].(map[string]interface{}); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{}
}

func rpaDesignerNotificationList(runCtx *rpaDesignerRunContext) []interface{} {
	if runCtx == nil || runCtx.Variables == nil {
		return []interface{}{}
	}
	if raw, ok := runCtx.Variables["__notifications"].([]interface{}); ok {
		out := make([]interface{}, len(raw))
		copy(out, raw)
		return out
	}
	return []interface{}{}
}

func rpaDesignerSortDataValue(source interface{}, config map[string]any) interface{} {
	items := rpaDesignerDataItemsFromValue(source)
	properties := rpaDesignerMapList(config["itemProperties"])
	sort.SliceStable(items, func(i, j int) bool {
		if rpaDesignerConfigBool(config, "sortByProperty", false) && len(properties) > 0 {
			left := rpaDesignerMapFromAny(items[i])
			right := rpaDesignerMapFromAny(items[j])
			for _, property := range properties {
				name := strings.TrimSpace(firstNonEmptyString(property["name"], property["property"]))
				if name == "" {
					continue
				}
				cmp := strings.Compare(rpaDesignerConditionComparableString(left[name]), rpaDesignerConditionComparableString(right[name]))
				if cmp == 0 {
					continue
				}
				if strings.TrimSpace(stringFromAny(property["order"])) == "desc" {
					return cmp > 0
				}
				return cmp < 0
			}
			return false
		}
		return strings.Compare(rpaDesignerConditionComparableString(items[i]), rpaDesignerConditionComparableString(items[j])) < 0
	})
	return items
}

type rpaDesignerConditionRunResult struct {
	Match          bool
	PathIndex      int
	PathID         string
	PathName       string
	Attempts       int
	RetryEnabled   bool
	RetryCount     int
	RetryTimeoutMS int
	Details        []map[string]interface{}
}

type rpaDesignerConditionGroupResult struct {
	Match   bool
	Details []map[string]interface{}
}

func (a *App) rpaDesignerEvaluateConditionsWithRetry(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionRunResult, error) {
	paths := rpaDesignerConditionPathList(config["conditions"])
	if len(paths) == 0 {
		return rpaDesignerConditionRunResult{}, fmt.Errorf("条件节点没有配置条件")
	}

	retryEnabled := rpaDesignerConfigBool(config, "retryConditions", false)
	retryCount := rpaDesignerConfigInt(config, "retryCount", 10)
	if retryCount < 0 {
		retryCount = 0
	}
	if retryCount > 100 {
		retryCount = 100
	}
	retryTimeoutMS := rpaDesignerConfigInt(config, "retryTimeout", 1000)
	if retryTimeoutMS < 0 {
		retryTimeoutMS = 0
	}
	maxAttempts := 1
	if retryEnabled {
		maxAttempts += retryCount
	}

	result := rpaDesignerConditionRunResult{
		PathIndex:      -1,
		RetryEnabled:   retryEnabled,
		RetryCount:     retryCount,
		RetryTimeoutMS: retryTimeoutMS,
		Details:        []map[string]interface{}{},
	}
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		result.Attempts = attempt
		attemptDetails := make([]map[string]interface{}, 0, len(paths))
		for pathIndex, path := range paths {
			pathResult, err := a.rpaDesignerEvaluateConditionPath(ctx, session, path, runCtx)
			if err != nil {
				return result, err
			}
			detail := map[string]interface{}{
				"attempt": attempt,
				"index":   pathIndex,
				"id":      stringFromAny(path["id"]),
				"name":    stringFromAny(path["name"]),
				"match":   pathResult.Match,
				"details": pathResult.Details,
			}
			attemptDetails = append(attemptDetails, detail)
			if pathResult.Match {
				result.Match = true
				result.PathIndex = pathIndex
				result.PathID = stringFromAny(path["id"])
				result.PathName = stringFromAny(path["name"])
				result.Details = attemptDetails
				return result, nil
			}
		}
		result.Details = attemptDetails
		if attempt < maxAttempts {
			if err := rpaDesignerSleep(ctx, retryTimeoutMS); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

func (a *App) rpaDesignerEvaluateConditionPath(ctx context.Context, session *rpaDesignerTargetSession, path map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionGroupResult, error) {
	if _, ok := path["conditions"]; ok {
		return a.rpaDesignerEvaluateConditionGroups(ctx, session, path["conditions"], runCtx)
	}
	ok, detail, err := a.rpaDesignerEvaluateLegacyConditionPath(ctx, session, path, runCtx)
	if err != nil {
		return rpaDesignerConditionGroupResult{}, err
	}
	return rpaDesignerConditionGroupResult{
		Match: ok,
		Details: []map[string]interface{}{
			detail,
		},
	}, nil
}

func (a *App) rpaDesignerEvaluateConditionGroups(ctx context.Context, session *rpaDesignerTargetSession, value any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionGroupResult, error) {
	orGroups := rpaDesignerConditionGroupList(value)
	if len(orGroups) == 0 {
		return rpaDesignerConditionGroupResult{Match: false, Details: []map[string]interface{}{}}, nil
	}
	out := rpaDesignerConditionGroupResult{Details: []map[string]interface{}{}}
	for groupIndex, group := range orGroups {
		andGroups := rpaDesignerConditionGroupList(group["conditions"])
		groupMatch := len(andGroups) > 0
		groupDetails := make([]map[string]interface{}, 0, len(andGroups))
		for andIndex, andGroup := range andGroups {
			items := rpaDesignerConditionItemList(andGroup["items"])
			itemMatch, itemDetails, err := a.rpaDesignerEvaluateConditionItems(ctx, session, items, runCtx)
			if err != nil {
				return out, err
			}
			groupDetails = append(groupDetails, map[string]interface{}{
				"index":   andIndex,
				"id":      stringFromAny(andGroup["id"]),
				"match":   itemMatch,
				"details": itemDetails,
			})
			if !itemMatch {
				groupMatch = false
				break
			}
		}
		out.Details = append(out.Details, map[string]interface{}{
			"index":   groupIndex,
			"id":      stringFromAny(group["id"]),
			"match":   groupMatch,
			"details": groupDetails,
		})
		if groupMatch {
			out.Match = true
			return out, nil
		}
	}
	return out, nil
}

func (a *App) rpaDesignerEvaluateConditionItems(ctx context.Context, session *rpaDesignerTargetSession, items []map[string]any, runCtx *rpaDesignerRunContext) (bool, []map[string]interface{}, error) {
	if len(items) == 0 {
		return false, []map[string]interface{}{}, nil
	}
	conditionResult := true
	var currentValue any
	operator := ""
	details := make([]map[string]interface{}, 0, len(items))
	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return false, details, err
		}
		category := strings.TrimSpace(stringFromAny(item["category"]))
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		if category == "compare" {
			if !rpaDesignerConditionCompareNeedsValue(itemType) {
				conditionResult = rpaDesignerCompareConditionValues(itemType, currentValue, nil)
				details = append(details, map[string]interface{}{
					"index":    index,
					"category": category,
					"type":     itemType,
					"left":     currentValue,
					"match":    conditionResult,
				})
				return conditionResult, details, nil
			}
			operator = itemType
			details = append(details, map[string]interface{}{
				"index":    index,
				"category": category,
				"type":     itemType,
				"operator": operator,
			})
			continue
		}

		if category == "" {
			category = "value"
		}
		if category != "value" && category != "element" {
			details = append(details, map[string]interface{}{
				"index":    index,
				"category": category,
				"type":     itemType,
				"match":    false,
				"warning":  "未知条件项分类",
			})
			return false, details, nil
		}

		value, err := a.rpaDesignerConditionItemValue(ctx, session, itemType, rpaDesignerMapFromAny(item["data"]), runCtx)
		if err != nil {
			return false, details, err
		}
		itemDetail := map[string]interface{}{
			"index":    index,
			"category": category,
			"type":     itemType,
			"value":    value,
		}
		if !rpaDesignerConditionValueCompareable(itemType) {
			conditionResult = rpaDesignerTruthy(value)
			itemDetail["match"] = conditionResult
		} else if operator != "" {
			conditionResult = rpaDesignerCompareConditionValues(operator, currentValue, value)
			itemDetail["left"] = currentValue
			itemDetail["operator"] = operator
			itemDetail["match"] = conditionResult
			operator = ""
		}
		currentValue = value
		details = append(details, itemDetail)
	}
	return conditionResult, details, nil
}

func (a *App) rpaDesignerEvaluateLegacyConditionPath(ctx context.Context, session *rpaDesignerTargetSession, path map[string]any, runCtx *rpaDesignerRunContext) (bool, map[string]interface{}, error) {
	conditionType := rpaDesignerLegacyConditionType(stringFromAny(path["type"]))
	left := rpaDesignerRenderConditionTemplate(path["compareValue"], runCtx)
	if left == nil {
		left = runCtx.LastOutput
	}
	right := rpaDesignerRenderConditionTemplate(path["value"], runCtx)
	ok := rpaDesignerCompareConditionValues(conditionType, left, right)
	return ok, map[string]interface{}{
		"legacy":   true,
		"id":       stringFromAny(path["id"]),
		"type":     conditionType,
		"left":     left,
		"right":    right,
		"original": path,
		"match":    ok,
	}, nil
}

func (a *App) rpaDesignerConditionItemValue(ctx context.Context, session *rpaDesignerTargetSession, itemType string, data map[string]interface{}, runCtx *rpaDesignerRunContext) (any, error) {
	switch {
	case itemType == "value" || itemType == "":
		return rpaDesignerTypedConditionValue(rpaDesignerRenderConditionTemplate(data["value"], runCtx))
	case itemType == "data#exists":
		return rpaDesignerConditionDataExists(data["dataPath"], runCtx), nil
	case strings.HasPrefix(itemType, "code"):
		return a.rpaDesignerConditionCodeValue(ctx, session, data, runCtx)
	case strings.HasPrefix(itemType, "element"):
		return a.rpaDesignerConditionElementValue(ctx, session, itemType, data)
	default:
		return rpaDesignerRenderConditionTemplate(data["value"], runCtx), nil
	}
}

func (a *App) rpaDesignerConditionCodeValue(ctx context.Context, session *rpaDesignerTargetSession, data map[string]interface{}, runCtx *rpaDesignerRunContext) (any, error) {
	if session == nil || strings.TrimSpace(session.Target.WebSocketURL) == "" {
		return nil, fmt.Errorf("代码条件需要可连接的页面实例")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(stringFromAny(rpaDesignerRenderConditionTemplate(data["code"], runCtx)))
	if code == "" {
		code = "return true;"
	}
	payload := map[string]any{
		"code":      code,
		"variables": runCtx.Variables,
		"last":      runCtx.LastOutput,
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const ctx = Object.assign({}, variables, last, { variables, last });
  const source = String(payload.code || "").includes("return") ? String(payload.code || "") : "return (" + String(payload.code || "true") + ");";
  try {
    return { ok: true, value: Function("ctx", "variables", "last", "with(ctx){\n" + source + "\n}")(ctx, variables, last) };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error) };
  }
})()`, rpaDesignerJSONLiteral(payload)), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "代码条件执行失败"))
	}
	return output["value"], nil
}

func (a *App) rpaDesignerConditionElementValue(ctx context.Context, session *rpaDesignerTargetSession, itemType string, data map[string]interface{}) (any, error) {
	if session == nil || strings.TrimSpace(session.Target.WebSocketURL) == "" {
		return nil, fmt.Errorf("元素条件需要可连接的页面实例")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := map[string]any{}
	for key, value := range data {
		config[key] = value
	}
	if strings.TrimSpace(stringFromAny(config["selector"])) == "" {
		return false, nil
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const kind = String(cfg.__conditionType || "");
  const all = kind === "element#count" ? findAll(cfg) : [];
  const el = kind === "element#count" ? (all[0] || null) : findOne(cfg);
  const rect = el ? el.getBoundingClientRect() : null;
  const style = el ? window.getComputedStyle(el) : null;
  const visible = !!(el && style && style.visibility !== "hidden" && style.display !== "none" && Number(style.opacity || 1) !== 0 && rect && rect.width > 0 && rect.height > 0);
  const visibleScreen = !!(visible && rect.bottom >= 0 && rect.right >= 0 && rect.top <= window.innerHeight && rect.left <= window.innerWidth);
  if (kind === "element#exists") return { ok: true, value: !!el };
  if (kind === "element#notExists") return { ok: true, value: !el };
  if (kind === "element#visible") return { ok: true, value: visible };
  if (kind === "element#visibleScreen") return { ok: true, value: visibleScreen };
  if (kind === "element#invisible") return { ok: true, value: !visibleScreen };
  if (kind === "element#count") return { ok: true, value: all.length };
  if (kind === "element#attribute") return { ok: true, value: el ? String(el.getAttribute(String(cfg.attrName || "")) || "") : "" };
  if (kind === "element#text") return { ok: true, value: el ? textOf(el, Boolean(cfg.useTextContent)) : "" };
  return { ok: true, value: !!el };
})()`, rpaDesignerJSONLiteral(rpaDesignerWithConditionType(config, itemType)), rpaDesignerDOMHelpersScript()), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "元素条件执行失败"))
	}
	return output["value"], nil
}

func rpaDesignerWithConditionType(config map[string]any, itemType string) map[string]any {
	out := map[string]any{}
	for key, value := range config {
		out[key] = value
	}
	out["__conditionType"] = itemType
	return out
}

func rpaDesignerConditionPathList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerConditionGroupList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerConditionItemList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerMapList(value any) []map[string]any {
	if raw, ok := value.([]map[string]any); ok {
		out := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			if item != nil {
				out = append(out, item)
			}
		}
		return out
	}
	raw, ok := value.([]any)
	if !ok {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if mapped, ok := item.(map[string]any); ok {
			out = append(out, mapped)
		}
	}
	return out
}

func rpaDesignerConditionCompareNeedsValue(operator string) bool {
	switch strings.TrimSpace(operator) {
	case "itr", "ifl":
		return false
	default:
		return true
	}
}

func rpaDesignerConditionValueCompareable(itemType string) bool {
	if strings.HasPrefix(strings.TrimSpace(itemType), "code") {
		return false
	}
	switch strings.TrimSpace(itemType) {
	case "code", "data#exists", "element#exists", "element#notExists", "element#visible", "element#visibleScreen", "element#invisible":
		return false
	default:
		return true
	}
}

func rpaDesignerCompareConditionValues(operator string, left any, right any) bool {
	switch strings.TrimSpace(operator) {
	case "eq":
		return rpaDesignerConditionComparableString(left) == rpaDesignerConditionComparableString(right)
	case "eqi":
		return strings.EqualFold(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "nq":
		return rpaDesignerConditionComparableString(left) != rpaDesignerConditionComparableString(right)
	case "gt":
		return rpaDesignerConditionNumber(left) > rpaDesignerConditionNumber(right)
	case "gte":
		return rpaDesignerConditionNumber(left) >= rpaDesignerConditionNumber(right)
	case "lt":
		return rpaDesignerConditionNumber(left) < rpaDesignerConditionNumber(right)
	case "lte":
		return rpaDesignerConditionNumber(left) <= rpaDesignerConditionNumber(right)
	case "cnt":
		return strings.Contains(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "cni":
		return strings.Contains(strings.ToLower(rpaDesignerConditionComparableString(left)), strings.ToLower(rpaDesignerConditionComparableString(right)))
	case "nct":
		return !strings.Contains(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "nci":
		return !strings.Contains(strings.ToLower(rpaDesignerConditionComparableString(left)), strings.ToLower(rpaDesignerConditionComparableString(right)))
	case "stw":
		return strings.HasPrefix(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "enw":
		return strings.HasSuffix(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "rgx":
		regex, err := regexp.Compile(rpaDesignerConditionRegexPattern(right))
		return err == nil && regex.MatchString(rpaDesignerConditionComparableString(left))
	case "itr":
		return rpaDesignerTruthy(left)
	case "ifl":
		return !rpaDesignerTruthy(left)
	default:
		return false
	}
}

func rpaDesignerConditionComparableString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case nil:
		return ""
	default:
		data, err := json.Marshal(typed)
		if err == nil {
			return string(data)
		}
		return fmt.Sprint(typed)
	}
}

func rpaDesignerConditionNumber(value any) float64 {
	switch typed := value.(type) {
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case float64:
		return typed
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		number, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number
	default:
		number, _ := strconv.ParseFloat(rpaDesignerConditionComparableString(value), 64)
		return number
	}
}

func rpaDesignerConditionRegexPattern(value any) string {
	pattern := rpaDesignerConditionComparableString(value)
	if strings.HasPrefix(pattern, "/") {
		last := strings.LastIndex(pattern, "/")
		if last > 0 {
			return pattern[1:last]
		}
	}
	return pattern
}

func rpaDesignerTypedConditionValue(value any) (any, error) {
	text, ok := value.(string)
	if !ok {
		return value, nil
	}
	for _, prefix := range []string{"json::", "string::", "number::", "boolean::"} {
		if !strings.HasPrefix(text, prefix) {
			continue
		}
		raw := strings.TrimPrefix(text, prefix)
		switch prefix {
		case "json::":
			var parsed any
			if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
				return nil, fmt.Errorf("条件值 JSON 解析失败: %w", err)
			}
			return parsed, nil
		case "number::":
			number, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil {
				return nil, fmt.Errorf("条件值数字解析失败: %w", err)
			}
			return number, nil
		case "boolean::":
			return rpaDesignerTruthy(raw), nil
		default:
			return raw, nil
		}
	}
	return text, nil
}

func rpaDesignerConditionDataExists(value any, runCtx *rpaDesignerRunContext) bool {
	path := strings.TrimSpace(stringFromAny(value))
	if path == "" {
		path = strings.TrimSpace(rpaDesignerConditionComparableString(value))
	}
	path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(path, "{{"), "}}"), "."))
	path = strings.TrimSpace(strings.ReplaceAll(path, "@", "."))
	path = strings.TrimPrefix(path, ".")
	if path == "" {
		return false
	}
	_, ok := rpaDesignerLookupRunValue(path, runCtx)
	return ok
}

func rpaDesignerRenderConditionTemplate(value any, runCtx *rpaDesignerRunContext) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	if strings.TrimSpace(text) == "" {
		return text
	}
	pattern := regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.:@-]+)\s*\}\}`)
	trimmed := strings.TrimSpace(text)
	if match := pattern.FindStringSubmatch(trimmed); len(match) == 2 && match[0] == trimmed {
		if value, ok := rpaDesignerLookupRunValue(strings.ReplaceAll(match[1], "@", "."), runCtx); ok {
			return value
		}
		return ""
	}
	return pattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		value, ok := rpaDesignerLookupRunValue(strings.ReplaceAll(parts[1], "@", "."), runCtx)
		if !ok {
			return ""
		}
		return rpaDesignerConditionComparableString(value)
	})
}

func rpaDesignerRenderConfigMapTemplates(config map[string]any, runCtx *rpaDesignerRunContext) map[string]any {
	if len(config) == 0 || runCtx == nil {
		return cloneAnyMap(config)
	}
	if rendered, ok := rpaDesignerRenderConfigTemplates(config, runCtx).(map[string]interface{}); ok {
		return rendered
	}
	return cloneAnyMap(config)
}

func rpaDesignerRenderConfigTemplates(value any, runCtx *rpaDesignerRunContext) any {
	switch typed := value.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for key, item := range typed {
			out[key] = rpaDesignerRenderConfigTemplates(item, runCtx)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(typed))
		for index, item := range typed {
			out[index] = rpaDesignerRenderConfigTemplates(item, runCtx)
		}
		return out
	case string:
		return rpaDesignerRenderConditionTemplate(typed, runCtx)
	default:
		return value
	}
}

func rpaDesignerTruthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "", "false", "0", "null", "undefined", "no", "off":
			return false
		default:
			return true
		}
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	case []any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	default:
		return true
	}
}

func rpaDesignerLegacyConditionType(value string) string {
	switch strings.TrimSpace(value) {
	case "==":
		return "eq"
	case "!=":
		return "nq"
	case ">":
		return "gt"
	case ">=":
		return "gte"
	case "<":
		return "lt"
	case "<=":
		return "lte"
	case "()":
		return "cnt"
	case "eq", "eqi", "nq", "gt", "gte", "lt", "lte", "cnt", "cni", "nct", "nci", "stw", "enw", "rgx", "itr", "ifl":
		return strings.TrimSpace(value)
	default:
		return "eq"
	}
}

func rpaDesignerSleep(ctx context.Context, ms int) error {
	if ms <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func rpaDesignerFallbackEdge(edges []rpaDesignerWorkflowEdge) (rpaDesignerWorkflowEdge, bool) {
	for _, edge := range edges {
		if strings.TrimSpace(edge.EdgeType) == "fallback" {
			return edge, true
		}
	}
	return rpaDesignerWorkflowEdge{}, false
}

func rpaDesignerFailureRouteEdge(edges []rpaDesignerWorkflowEdge, output map[string]interface{}) (rpaDesignerWorkflowEdge, bool) {
	route := strings.TrimSpace(stringFromAny(output["agentRoute"]))
	if route == "failure" || route == "needs-user" {
		for _, edge := range edges {
			if strings.TrimSpace(edge.EdgeType) == route {
				return edge, true
			}
		}
	}
	return rpaDesignerFallbackEdge(edges)
}

func (a *App) rpaDesignerNextEdge(ctx context.Context, session rpaDesignerTargetSession, edges []rpaDesignerWorkflowEdge, runCtx *rpaDesignerRunContext) (rpaDesignerWorkflowEdge, bool) {
	if len(edges) == 0 {
		return rpaDesignerWorkflowEdge{}, false
	}
	branchValue := rpaDesignerBranchValue(runCtx.LastOutput)
	matchedPathID := strings.TrimSpace(stringFromAny(runCtx.LastOutput["matchedPathId"]))
	matchedPathName := strings.TrimSpace(stringFromAny(runCtx.LastOutput["matchedPathName"]))
	if branchValue && (matchedPathID != "" || matchedPathName != "") {
		for _, edge := range edges {
			if rpaDesignerEdgeMatchesConditionPath(edge, matchedPathID, matchedPathName) {
				return edge, true
			}
		}
	}
	for _, edge := range edges {
		edgeType := strings.TrimSpace(edge.EdgeType)
		if (edgeType == "condition-true" && branchValue) || (edgeType == "condition-false" && !branchValue) {
			return edge, true
		}
	}
	for _, edge := range edges {
		if strings.TrimSpace(edge.Condition) == "" {
			continue
		}
		ok, err := a.rpaDesignerEvaluateExpression(ctx, &session, edge.Condition, runCtx)
		if err == nil && ok {
			return edge, true
		}
	}
	for _, edge := range edges {
		switch strings.TrimSpace(edge.EdgeType) {
		case "", "normal", "success":
			return edge, true
		}
	}
	for _, edge := range edges {
		switch strings.TrimSpace(edge.EdgeType) {
		case "condition-true", "condition-false", "fallback", "failure", "needs-user":
			continue
		default:
			return edge, true
		}
	}
	return rpaDesignerWorkflowEdge{}, false
}

func rpaDesignerEdgeMatchesConditionPath(edge rpaDesignerWorkflowEdge, pathID string, pathName string) bool {
	for _, value := range []string{edge.Condition, edge.Label, edge.EdgeType, edge.PathStrategy, edge.Description} {
		text := strings.TrimSpace(value)
		if text == "" {
			continue
		}
		if pathID != "" && strings.EqualFold(text, pathID) {
			return true
		}
		if pathName != "" && strings.EqualFold(text, pathName) {
			return true
		}
	}
	return false
}

func (a *App) rpaDesignerEvaluateExpression(ctx context.Context, session *rpaDesignerTargetSession, expression string, runCtx *rpaDesignerRunContext) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	expression = rpaDesignerReplacePlaceholders(expression, runCtx)
	payload := map[string]any{
		"expression": expression,
		"variables":  runCtx.Variables,
		"last":       runCtx.LastOutput,
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const ctx = Object.assign({}, variables, last, { variables, last });
  try {
    return { ok: true, value: Boolean(Function("ctx", "variables", "last", "with(ctx){ return (" + payload.expression + "); }")(ctx, variables, last)) };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error) };
  }
})()`, rpaDesignerJSONLiteral(payload)), true)
	if err != nil {
		return false, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return false, fmt.Errorf("%s", rpaDesignerOutputError(output, "条件表达式执行失败"))
	}
	return boolFromAny(output["value"]), nil
}

func rpaDesignerReplacePlaceholders(expression string, runCtx *rpaDesignerRunContext) string {
	if strings.TrimSpace(expression) == "" || runCtx == nil {
		return expression
	}
	pattern := regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.:-]+)\s*\}\}`)
	return pattern.ReplaceAllStringFunc(expression, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		value, ok := rpaDesignerLookupRunValue(parts[1], runCtx)
		if !ok {
			return "undefined"
		}
		return rpaDesignerJSONLiteral(value)
	})
}

func rpaDesignerLookupRunValue(path string, runCtx *rpaDesignerRunContext) (any, bool) {
	path = strings.TrimSpace(path)
	if path == "" || runCtx == nil {
		return nil, false
	}
	if value, ok := runCtx.LastOutput[path]; ok {
		return value, true
	}
	if value, ok := runCtx.Variables[path]; ok {
		return value, true
	}
	var current any
	if strings.HasPrefix(path, "last.") {
		current = runCtx.LastOutput
		path = strings.TrimPrefix(path, "last.")
	} else if strings.HasPrefix(path, "variables.") {
		current = runCtx.Variables
		path = strings.TrimPrefix(path, "variables.")
	} else {
		current = runCtx.LastOutput
		root := strings.SplitN(path, ".", 2)[0]
		if _, exists := runCtx.LastOutput[root]; !exists {
			if _, exists := runCtx.Variables[root]; exists {
				current = runCtx.Variables
			}
		}
	}
	for _, part := range strings.Split(path, ".") {
		switch values := current.(type) {
		case []string:
			if part == "length" {
				current = len(values)
				continue
			}
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(values) {
				return nil, false
			}
			current = values[index]
			continue
		case []any:
			if part == "length" {
				current = len(values)
				continue
			}
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(values) {
				return nil, false
			}
			current = values[index]
			continue
		}
		raw, ok := current.(map[string]interface{})
		if !ok {
			if alt, ok := current.(map[string]any); ok {
				raw = alt
			} else {
				return nil, false
			}
		}
		current, ok = raw[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func rpaDesignerBranchValue(output map[string]interface{}) bool {
	if output == nil {
		return false
	}
	for _, key := range []string{"conditionMet", "exists", "ok", "value"} {
		if value, ok := output[key]; ok {
			return boolFromAny(value)
		}
	}
	return false
}

func rpaDesignerSetControlFlowBranch(output map[string]interface{}, conditionMet bool, trueLabel string, falseLabel string) {
	if output == nil {
		return
	}
	output["conditionMet"] = conditionMet
	output["branch"] = rpaDesignerControlFlowBranchName(conditionMet)
	output["branchLabel"] = rpaDesignerControlFlowBranchLabel(conditionMet, trueLabel, falseLabel)
}

func rpaDesignerControlFlowBranchName(conditionMet bool) string {
	if conditionMet {
		return "true"
	}
	return "false"
}

func rpaDesignerControlFlowBranchLabel(conditionMet bool, trueLabel string, falseLabel string) string {
	if conditionMet {
		return trueLabel
	}
	return falseLabel
}

func rpaDesignerWaitSelectorIfNeeded(ctx context.Context, debugPort int, target windowSyncTarget, config map[string]any) error {
	selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	if selector == "" {
		return nil
	}
	if !rpaDesignerConfigBool(config, "waitForSelector", false) {
		return nil
	}
	timeoutMS := rpaDesignerConfigInt(config, "waitSelectorTimeout", 5000)
	if timeoutMS <= 0 {
		timeoutMS = 5000
	}
	exists, err := rpaDesignerSelectorExists(ctx, debugPort, target, config, timeoutMS)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("等待元素超时: %s", rpaDesignerConfigString(config, "selector", ""))
	}
	return nil
}

func rpaDesignerWaitResolvedSelector(ctx context.Context, debugPort int, target windowSyncTarget, config map[string]any, selector string, findBy string, defaultWait bool) error {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil
	}
	waitConfig := cloneAnyMap(config)
	waitConfig["selector"] = selector
	if strings.TrimSpace(findBy) != "" {
		waitConfig["findBy"] = strings.TrimSpace(findBy)
	}
	if !defaultWait && !rpaDesignerConfigBool(waitConfig, "waitForSelector", false) {
		return nil
	}
	waitConfig["waitForSelector"] = true
	return rpaDesignerWaitSelectorIfNeeded(ctx, debugPort, target, waitConfig)
}

func rpaDesignerSelectorExists(ctx context.Context, debugPort int, target windowSyncTarget, config map[string]any, timeoutMS int) (bool, error) {
	selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	if selector == "" {
		return false, nil
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		value, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerSelectorProbeExpression(config), false)
		output := rpaDesignerMapFromAny(value)
		if err == nil && rpaDesignerOutputOK(output) && boolFromAny(output["found"]) {
			rpaDesignerApplySelectorProbeMatch(config, output)
			return true, nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return false, err
			}
			return false, nil
		}
		time.Sleep(120 * time.Millisecond)
	}
}

func rpaDesignerApplySelectorProbeMatch(config map[string]any, output map[string]interface{}) {
	if config == nil || output == nil {
		return
	}
	selector := strings.TrimSpace(stringFromAny(output["selector"]))
	if selector == "" {
		return
	}
	findBy := strings.TrimSpace(stringFromAny(output["findBy"]))
	if findBy == "" {
		findBy = rpaDesignerConfigString(config, "findBy", "cssSelector")
	}
	originalSelector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	if boolFromAny(output["fallbackUsed"]) && originalSelector != selector {
		config["selectorFallbackOriginal"] = originalSelector
		config["selectorFallbackUsed"] = true
		config["selectorFallbackSource"] = stringFromAny(output["source"])
		config["selectorFallbackIndex"] = intFromAnyWithDefault(output["candidateIndex"], -1)
		config["selectorFallbackLabel"] = stringFromAny(output["candidateLabel"])
	}
	config["selector"] = selector
	config["findBy"] = findBy
	if _, ok := output["framePath"]; ok {
		config["framePath"] = anyMapSliceFromAny(output["framePath"])
	}
	if _, ok := output["shadowPath"]; ok {
		config["shadowPath"] = anyMapSliceFromAny(output["shadowPath"])
	}
	if action := anyMapFromAny(output["selectorAction"]); len(action) > 0 {
		config["selectorAction"] = action
	}
}

func rpaDesignerEvaluateValueOnTarget(debugPort int, target windowSyncTarget, expression string, awaitPromise bool) (any, error) {
	return rpaDesignerEvaluateValueOnTargetWithTimeout(debugPort, target, expression, awaitPromise, cdpPooledCommandTimeout)
}

func rpaDesignerEvaluateValueOnTargetWithTimeout(debugPort int, target windowSyncTarget, expression string, awaitPromise bool, timeout time.Duration) (any, error) {
	result, err := rpaDesignerCallTargetWithTimeout(debugPort, target, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  awaitPromise,
		"returnByValue": true,
	}, timeout)
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return runtimeEvaluateValue(result), nil
}

func rpaDesignerEvaluateValueOnTargetWithRetry(ctx context.Context, debugPort int, target windowSyncTarget, expression string, awaitPromise bool, timeout time.Duration) (any, error) {
	value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(debugPort, target, expression, awaitPromise, timeout)
	if err == nil || !rpaDesignerIsTransientExecutionContextError(err) {
		return value, err
	}
	if sleepErr := rpaDesignerSleep(ctx, 350); sleepErr != nil {
		return nil, sleepErr
	}
	retryTarget := target
	if refreshed, refreshErr := rpaDesignerTargetByID(debugPort, target.Id, target.Url); refreshErr == nil {
		retryTarget = refreshed
	}
	_ = rpaDesignerWaitForTargetPageInteractive(ctx, debugPort, retryTarget, 3000)
	value, retryErr := rpaDesignerEvaluateValueOnTargetWithTimeout(debugPort, retryTarget, expression, awaitPromise, timeout)
	if retryErr != nil {
		return nil, retryErr
	}
	return value, nil
}

func rpaDesignerIsTransientExecutionContextError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "execution context was destroyed") ||
		strings.Contains(text, "cannot find context") ||
		strings.Contains(text, "context with specified id") ||
		strings.Contains(text, "execution context is not available")
}

func rpaDesignerExecutionTargetAndConfig(session *rpaDesignerTargetSession, config map[string]any) (windowSyncTarget, map[string]any, map[string]interface{}) {
	target := session.Target
	execConfig := cloneAnyMap(config)
	if rpaDesignerConfigHasTurnstileTarget(config) {
		if strings.EqualFold(strings.TrimSpace(target.Type), "page") {
			return target, execConfig, map[string]interface{}{
				"frameAware":           true,
				"targetMatched":        "turnstile-parent-page",
				"targetId":             target.Id,
				"targetType":           target.Type,
				"targetUrl":            target.Url,
				"selectorTargetSource": rpaDesignerSelectorTargetSourceFromConfig(config),
				"__execConfig":         execConfig,
			}
		}
		if parent, _, ok := rpaDesignerSelectorParentPageTarget(session, target); ok {
			return parent, execConfig, map[string]interface{}{
				"frameAware":           true,
				"targetMatched":        "turnstile-parent-page",
				"targetId":             parent.Id,
				"targetType":           parent.Type,
				"targetUrl":            parent.Url,
				"selectorTargetSource": rpaDesignerSelectorTargetSourceFromConfig(config),
				"__execConfig":         execConfig,
			}
		}
	}
	requestedTargetID := rpaDesignerSelectorTargetIDFromConfig(config)
	requestedTargetURLs := rpaDesignerSelectorTargetURLCandidatesFromConfig(config)
	requestedTargetURL := ""
	if len(requestedTargetURLs) > 0 {
		requestedTargetURL = requestedTargetURLs[0]
	}
	meta := map[string]interface{}{
		"frameAware":           rpaDesignerConfigHasFrameContext(config),
		"targetMatched":        "current",
		"targetId":             target.Id,
		"targetType":           target.Type,
		"targetUrl":            target.Url,
		"requestedTargetId":    requestedTargetID,
		"requestedTargetUrl":   requestedTargetURL,
		"targetUrlCandidates":  requestedTargetURLs,
		"framePathDepth":       rpaDesignerConfigPathDepth(config, "framePath"),
		"shadowPathDepth":      rpaDesignerConfigPathDepth(config, "shadowPath"),
		"selectorTargetSource": rpaDesignerSelectorTargetSourceFromConfig(config),
		"__execConfig":         execConfig,
	}
	if requestedTargetID == "" && len(requestedTargetURLs) == 0 {
		return target, execConfig, meta
	}
	if requestedTargetID != "" && strings.TrimSpace(target.Id) == requestedTargetID {
		meta["targetMatched"] = "current-target-id"
		return target, execConfig, meta
	}
	if matchedURL, ok := rpaDesignerTargetMatchesAnyURL(target, requestedTargetURLs); ok {
		meta["targetMatched"] = "current-target-url"
		meta["targetMatchUrl"] = matchedURL
		return target, execConfig, meta
	}
	targets, err := rpaDesignerFetchCDPTargets(session.DebugPort, true)
	if err != nil {
		meta["targetLookupError"] = err.Error()
		return target, execConfig, meta
	}
	for _, candidate := range targets {
		if requestedTargetID != "" && strings.TrimSpace(candidate.Id) == requestedTargetID {
			meta["targetMatched"] = "target-id"
			meta["targetId"] = candidate.Id
			meta["targetType"] = candidate.Type
			meta["targetUrl"] = candidate.Url
			return candidate, rpaDesignerConfigForResolvedTarget(execConfig, candidate), meta
		}
	}
	if candidate, matchedURL, ok := rpaDesignerFindTargetByURLCandidates(targets, requestedTargetURLs); ok {
		meta["targetMatched"] = "target-url"
		meta["targetMatchUrl"] = matchedURL
		meta["targetId"] = candidate.Id
		meta["targetType"] = candidate.Type
		meta["targetUrl"] = candidate.Url
		return candidate, rpaDesignerConfigForResolvedTarget(execConfig, candidate), meta
	}
	meta["targetMatched"] = "not-found"
	return target, execConfig, meta
}

func rpaDesignerConfigHasTurnstileTarget(config map[string]any) bool {
	if config == nil {
		return false
	}
	for _, value := range []any{
		config["selectorAction"],
		config["lastSelectorPick"],
		config["recordingProvenance"],
		config["recordedEvent"],
		config["lastSelectorRepair"],
	} {
		record := anyMapFromAny(value)
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(stringFromAny(record["targetKind"]))), "cloudflare-turnstile") {
			return true
		}
		if boolFromAny(record["dynamicHost"]) && strings.Contains(strings.ToLower(strings.Join([]string{
			stringFromAny(record["locatorStrategy"]),
			stringFromAny(record["hostSelector"]),
			stringFromAny(record["responseSelector"]),
		}, " ")), "turnstile") {
			return true
		}
		if strings.EqualFold(strings.TrimSpace(stringFromAny(record["actionHint"])), "coordinate-click") && rpaDesignerIsCloudflareTurnstileURL(firstNonEmptyString(stringFromAny(record["frameUrl"]), stringFromAny(record["targetUrl"]))) {
			return true
		}
	}
	return false
}

func rpaDesignerFindTargetByURLCandidates(targets []windowSyncTarget, candidates []string) (windowSyncTarget, string, bool) {
	for _, target := range targets {
		if matchedURL, ok := rpaDesignerTargetMatchesAnyURL(target, candidates); ok {
			return target, matchedURL, true
		}
	}
	return windowSyncTarget{}, "", false
}

func rpaDesignerTargetMatchesAnyURL(target windowSyncTarget, candidates []string) (string, bool) {
	for _, candidate := range candidates {
		if rpaDesignerSameFrameURL(target.Url, candidate) {
			return candidate, true
		}
	}
	return "", false
}

func rpaDesignerSelectorTargetURLCandidatesFromConfig(config map[string]any) []string {
	seen := map[string]bool{}
	out := []string{}
	appendURL := func(value any) {
		text := strings.TrimSpace(stringFromAny(value))
		if text == "" || seen[text] {
			return
		}
		seen[text] = true
		out = append(out, text)
	}
	appendFromRecord := func(value any, keys ...string) {
		record := anyMapFromAny(value)
		for _, key := range keys {
			appendURL(record[key])
		}
	}
	targetKeys := []string{"targetUrl", "frameUrl", "url", "pageUrl"}
	appendFromRecord(config["selectorTarget"], targetKeys...)
	appendFromRecord(config, "targetUrl", "frameUrl", "url")
	for _, source := range rpaDesignerSelectorContextRecords(config) {
		appendFromRecord(source.Value, targetKeys...)
		appendFromRecord(anyMapFromAny(source.Value)["target"], targetKeys...)
	}
	for _, value := range []any{config, config["lastSelectorPick"], config["recordingProvenance"]} {
		appendFromRecord(value, "targetUrl", "frameUrl", "url")
	}
	for _, segment := range rpaDesignerConfigAllPathSegments(config, "framePath") {
		appendFromRecord(segment, "frameUrl", "src", "url")
	}
	return out
}

func rpaDesignerSelectorTargetSourceFromConfig(config map[string]any) string {
	if rpaDesignerSelectorContextHasTarget(config["selectorTarget"]) {
		return "selectorTarget"
	}
	for _, source := range rpaDesignerSelectorContextRecords(config) {
		record := anyMapFromAny(source.Value)
		if rpaDesignerSelectorContextHasTarget(record) || rpaDesignerSelectorContextHasTarget(record["target"]) || len(anyMapSliceFromAny(record["framePath"])) > 0 || len(anyMapSliceFromAny(record["shadowPath"])) > 0 {
			return source.Source
		}
	}
	return ""
}

func rpaDesignerConfigPathDepth(config map[string]any, key string) int {
	return len(rpaDesignerConfigAllPathSegments(config, key))
}

func rpaDesignerConfigAllPathSegments(config map[string]any, key string) []map[string]any {
	out := []map[string]any{}
	appendPath := func(value any) {
		if path := anyMapSliceFromAny(value); len(path) > 0 {
			out = append(out, path...)
		}
	}
	appendPath(config[key])
	for _, source := range rpaDesignerSelectorContextRecords(config) {
		appendPath(anyMapFromAny(source.Value)[key])
	}
	for _, list := range rpaDesignerSelectorCandidateListsFromConfig(config) {
		for _, candidate := range anyMapSliceFromAny(list) {
			appendPath(candidate[key])
		}
	}
	return out
}

type rpaDesignerSelectorContextRecord struct {
	Source string
	Value  any
}

func rpaDesignerSelectorContextRecords(config map[string]any) []rpaDesignerSelectorContextRecord {
	records := []rpaDesignerSelectorContextRecord{}
	appendRecord := func(source string, value any) {
		if len(anyMapFromAny(value)) > 0 {
			records = append(records, rpaDesignerSelectorContextRecord{Source: source, Value: value})
		}
	}
	appendRecord("lastSelectorPick", config["lastSelectorPick"])
	appendRecord("selectorAction", config["selectorAction"])
	appendRecord("recordingProvenance", config["recordingProvenance"])
	appendRecord("recordedEvent", config["recordedEvent"])
	appendRecord("lastSelectorRepair", config["lastSelectorRepair"])
	lastRepair := anyMapFromAny(config["lastSelectorRepair"])
	appendRecord("lastSelectorRepairPick", lastRepair["pick"])
	for index, repair := range anyMapSliceFromAny(config["selectorRepairHistory"]) {
		if index >= 5 {
			break
		}
		source := fmt.Sprintf("selectorRepairHistory[%d]", index)
		appendRecord(source, repair)
		appendRecord(source+".pick", repair["pick"])
	}
	return records
}

func rpaDesignerSelectorCandidateListsFromConfig(config map[string]any) []any {
	lists := []any{config["selectorCandidates"]}
	for _, source := range rpaDesignerSelectorContextRecords(config) {
		record := anyMapFromAny(source.Value)
		lists = append(lists, record["selectorCandidates"])
	}
	return lists
}

func rpaDesignerSelectorContextHasTarget(value any) bool {
	record := anyMapFromAny(value)
	if len(record) == 0 {
		return strings.TrimSpace(stringFromAny(value)) != ""
	}
	for _, key := range []string{"targetId", "targetUrl", "frameUrl", "url", "pageUrl"} {
		if strings.TrimSpace(stringFromAny(record[key])) != "" {
			return true
		}
	}
	return false
}

func rpaDesignerConfigForResolvedTarget(config map[string]any, target windowSyncTarget) map[string]any {
	if !rpaDesignerTargetTypeIsIframe(target.Type) {
		return config
	}
	out := cloneAnyMap(config)
	if path := anyMapSliceFromAny(out["framePath"]); len(path) > 0 {
		out["framePath"] = rpaDesignerTrimResolvedTargetFramePath(path)
	}
	if candidates := rpaDesignerTrimResolvedTargetCandidateList(out["selectorCandidates"]); len(candidates) > 0 {
		out["selectorCandidates"] = candidates
	}
	for _, key := range []string{"lastSelectorPick", "selectorAction", "recordingProvenance", "recordedEvent", "lastSelectorRepair"} {
		if nested, changed := rpaDesignerTrimResolvedTargetContext(out[key]); changed {
			out[key] = nested
		}
	}
	if history := rpaDesignerTrimResolvedTargetRepairHistory(out["selectorRepairHistory"]); len(history) > 0 {
		out["selectorRepairHistory"] = history
	}
	return out
}

func rpaDesignerTrimResolvedTargetContext(value any) (map[string]any, bool) {
	nested := anyMapFromAny(value)
	if len(nested) == 0 {
		return nil, false
	}
	out := cloneAnyMap(nested)
	changed := false
	if path := anyMapSliceFromAny(out["framePath"]); len(path) > 0 {
		out["framePath"] = rpaDesignerTrimResolvedTargetFramePath(path)
		changed = true
	}
	if candidates := rpaDesignerTrimResolvedTargetCandidateList(out["selectorCandidates"]); len(candidates) > 0 {
		out["selectorCandidates"] = candidates
		changed = true
	}
	if pick, ok := rpaDesignerTrimResolvedTargetContext(out["pick"]); ok {
		out["pick"] = pick
		changed = true
	}
	return out, changed
}

func rpaDesignerTrimResolvedTargetCandidateList(value any) []map[string]any {
	candidates := anyMapSliceFromAny(value)
	if len(candidates) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(candidates))
	changed := false
	for _, candidate := range candidates {
		next := cloneAnyMap(candidate)
		if path := anyMapSliceFromAny(next["framePath"]); len(path) > 0 {
			next["framePath"] = rpaDesignerTrimResolvedTargetFramePath(path)
			changed = true
		}
		out = append(out, next)
	}
	if !changed {
		return candidates
	}
	return out
}

func rpaDesignerTrimResolvedTargetRepairHistory(value any) []map[string]any {
	history := anyMapSliceFromAny(value)
	if len(history) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(history))
	changed := false
	for _, repair := range history {
		if trimmed, ok := rpaDesignerTrimResolvedTargetContext(repair); ok {
			out = append(out, trimmed)
			changed = true
			continue
		}
		out = append(out, repair)
	}
	if !changed {
		return history
	}
	return out
}

func rpaDesignerTrimResolvedTargetFramePath(path []map[string]any) []map[string]any {
	if len(path) == 0 {
		return path
	}
	first := path[0]
	source := strings.TrimSpace(stringFromAny(first["source"]))
	if strings.HasPrefix(source, "cdp-") || strings.Contains(source, "iframe") || strings.EqualFold(stringFromAny(first["coordinateSpace"]), "top-page-viewport") {
		return path[1:]
	}
	return path
}

func rpaDesignerConfigHasFrameContext(config map[string]any) bool {
	if len(rpaDesignerConfigAllPathSegments(config, "framePath")) > 0 || len(rpaDesignerConfigAllPathSegments(config, "shadowPath")) > 0 {
		return true
	}
	return rpaDesignerSelectorTargetIDFromConfig(config) != "" || rpaDesignerSelectorTargetURLFromConfig(config) != ""
}

func rpaDesignerSelectorTargetIDFromConfig(config map[string]any) string {
	for _, value := range append([]any{config["selectorTarget"]}, rpaDesignerSelectorTargetRecordsFromConfig(config)...) {
		record := anyMapFromAny(value)
		if targetID := strings.TrimSpace(stringFromAny(record["targetId"])); targetID != "" {
			return targetID
		}
	}
	return ""
}

func rpaDesignerSelectorTargetRecordsFromConfig(config map[string]any) []any {
	records := []any{}
	for _, source := range rpaDesignerSelectorContextRecords(config) {
		record := anyMapFromAny(source.Value)
		records = append(records, record)
		if target := anyMapFromAny(record["target"]); len(target) > 0 {
			records = append(records, target)
		}
	}
	return records
}

func rpaDesignerSelectorTargetURLFromConfig(config map[string]any) string {
	if candidates := rpaDesignerSelectorTargetURLCandidatesFromConfig(config); len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func rpaDesignerAttachFrameAwareOutput(output map[string]interface{}, meta map[string]interface{}) map[string]interface{} {
	if output == nil {
		output = map[string]interface{}{}
	}
	if len(meta) > 0 {
		cleanMeta := make(map[string]interface{}, len(meta))
		for key, value := range meta {
			if strings.HasPrefix(key, "__") {
				continue
			}
			cleanMeta[key] = value
		}
		if execConfig := anyMapFromAny(meta["__execConfig"]); len(execConfig) > 0 {
			if fallback := rpaDesignerSelectorFallbackSummary(execConfig); len(fallback) > 0 {
				cleanMeta["selectorFallback"] = fallback
			}
		}
		output["frameAware"] = cleanMeta
	}
	return output
}

func rpaDesignerSelectorFallbackSummary(config map[string]any) map[string]interface{} {
	if config == nil || !boolFromAny(config["selectorFallbackUsed"]) {
		return map[string]interface{}{}
	}
	return map[string]interface{}{
		"used":             true,
		"originalSelector": stringFromAny(config["selectorFallbackOriginal"]),
		"selector":         rpaDesignerConfigString(config, "selector", ""),
		"findBy":           rpaDesignerConfigString(config, "findBy", "cssSelector"),
		"source":           stringFromAny(config["selectorFallbackSource"]),
		"candidateIndex":   intFromAnyWithDefault(config["selectorFallbackIndex"], -1),
		"candidateLabel":   stringFromAny(config["selectorFallbackLabel"]),
		"framePathDepth":   len(anyMapSliceFromAny(config["framePath"])),
		"shadowPathDepth":  len(anyMapSliceFromAny(config["shadowPath"])),
	}
}

func rpaDesignerTabLoadTimeout(config map[string]any) int {
	timeout := rpaDesignerConfigInt(config, "waitTabLoadedTimeout", 0)
	if timeout <= 0 {
		timeout = rpaDesignerConfigInt(config, "waitNewTabTimeout", 0)
	}
	if timeout <= 0 {
		timeout = rpaDesignerConfigInt(config, "timeout", 30000)
	}
	if timeout <= 0 {
		timeout = 30000
	}
	return timeout
}

func rpaDesignerClickDetailTargetWaitTimeout(config map[string]any) time.Duration {
	timeoutMS := rpaDesignerConfigInt(config, "waitNewTabTargetTimeout", 0)
	if timeoutMS <= 0 {
		timeoutMS = rpaDesignerConfigInt(config, "waitTargetTimeout", 0)
	}
	if timeoutMS <= 0 {
		timeoutMS = rpaDesignerConfigInt(config, "waitNewTabTimeout", 0)
	}
	if timeoutMS <= 0 {
		timeoutMS = 1500
	}
	if rpaDesignerConfigBool(config, "fallbackCreateDetailTarget", true) {
		timeoutMS = clampInt(timeoutMS, 500, 2500)
	}
	return time.Duration(timeoutMS) * time.Millisecond
}

func rpaDesignerClickDetailReadyTimeout(config map[string]any, current map[string]interface{}) int {
	timeoutMS := rpaDesignerConfigInt(config, "waitNewTabReadyTimeout", 0)
	if timeoutMS <= 0 {
		timeoutMS = rpaDesignerConfigInt(config, "waitDetailReadyTimeout", 0)
	}
	if timeoutMS <= 0 {
		timeoutMS = rpaDesignerTabLoadTimeout(config)
	}
	if strings.TrimSpace(firstNonEmptyString(current["detailTargetFallback"])) != "" {
		timeoutMS = clampInt(timeoutMS, 800, 5000)
	}
	return timeoutMS
}

func rpaDesignerSwitchTabUseInteractiveReady(config map[string]any) bool {
	findBy := strings.TrimSpace(strings.ToLower(rpaDesignerConfigString(config, "findTabBy", "")))
	if findBy != "last-detail-target" {
		return false
	}
	return rpaDesignerConfigBool(config, "waitDetailTabInteractive", true)
}

func rpaDesignerWaitForTargetPageReady(ctx context.Context, debugPort int, target windowSyncTarget, timeoutMS int) error {
	if strings.TrimSpace(target.Id) == "" && strings.TrimSpace(target.WebSocketURL) == "" {
		return fmt.Errorf("等待页面加载失败: target 为空")
	}
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, `document.readyState === "complete"`, false)
		if err == nil && boolFromAny(value) {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return lastErr
			}
			return fmt.Errorf("等待页面完全加载超时")
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func rpaDesignerWaitForTargetPageInteractive(ctx context.Context, debugPort int, target windowSyncTarget, timeoutMS int) error {
	if strings.TrimSpace(target.Id) == "" && strings.TrimSpace(target.WebSocketURL) == "" {
		return fmt.Errorf("等待页面可用失败: target 为空")
	}
	if timeoutMS <= 0 {
		timeoutMS = 3000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, `(() => {
			const state = String(document.readyState || "");
			return state === "interactive" || state === "complete" || !!document.body;
		})()`, false)
		if err == nil && boolFromAny(value) {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return lastErr
			}
			return fmt.Errorf("等待页面可用超时")
		}
		time.Sleep(120 * time.Millisecond)
	}
}

func rpaDesignerWaitForPageReady(ctx context.Context, wsURL string, timeoutMS int) error {
	if strings.TrimSpace(wsURL) == "" {
		return fmt.Errorf("等待页面加载失败: WebSocket URL 为空")
	}
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := rpaDesignerEvaluateValue(wsURL, `document.readyState === "complete"`, false)
		if err == nil && boolFromAny(value) {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return lastErr
			}
			return fmt.Errorf("等待页面完全加载超时")
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func rpaDesignerEvaluateValue(wsURL string, expression string, awaitPromise bool) (any, error) {
	result, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  awaitPromise,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return runtimeEvaluateValue(result), nil
}

func rpaDesignerSelectorExistsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  return !!findOne(cfg);
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerSelectorProbeExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  function selectorProbeConfigs(base) {
    const out = [];
    const seen = new Set();
    const push = (source, selector, findBy, candidate, index) => {
      selector = String(selector || "").trim();
      if (!selector) return;
      findBy = String(findBy || (selector.startsWith("/") || selector.startsWith("(") ? "xpath" : "cssSelector"));
      const key = findBy + "\n" + selector;
      if (seen.has(key)) return;
      seen.add(key);
      const next = Object.assign({}, base || {});
      next.selector = selector;
      next.findBy = findBy;
      if (candidate && Object.prototype.hasOwnProperty.call(candidate, "framePath")) {
        next.framePath = Array.isArray(candidate.framePath) ? candidate.framePath : [];
        next.__framePathOverride = true;
      }
      if (candidate && Object.prototype.hasOwnProperty.call(candidate, "shadowPath")) {
        next.shadowPath = Array.isArray(candidate.shadowPath) ? candidate.shadowPath : [];
        next.__shadowPathOverride = true;
      }
      if (candidate && candidate.selectorAction) next.selectorAction = candidate.selectorAction;
      out.push({ source, selector, findBy, cfg: next, candidate: candidate || {}, index });
    };
    push("primary", base && base.selector, base && base.findBy, null, -1);
    const pushSnapshot = (source, snapshot, index) => {
      if (!snapshot) return;
      push(source, snapshot.selector || snapshot.cssSelector, snapshot.findBy || "cssSelector", snapshot, index);
      push(source, snapshot.xpath, "xpath", snapshot, index);
    };
    pushSnapshot("lastSelectorPick", base && base.lastSelectorPick, -1);
    pushSnapshot("recordingProvenance", base && base.recordingProvenance, -1);
    pushSnapshot("recordedEvent", base && base.recordedEvent, -1);
    pushSnapshot("lastSelectorRepair", base && base.lastSelectorRepair, -1);
    pushSnapshot("lastSelectorRepairPick", base && base.lastSelectorRepair && base.lastSelectorRepair.pick, -1);
    if (Array.isArray(base && base.selectorRepairHistory)) {
      base.selectorRepairHistory.slice(0, 5).forEach((repair, index) => {
        pushSnapshot("selectorRepairHistory", repair, index);
        pushSnapshot("selectorRepairHistoryPick", repair && repair.pick, index);
      });
    }
    const sources = [
      { source: "selectorCandidates", list: base && base.selectorCandidates },
      { source: "lastSelectorPickCandidates", list: base && base.lastSelectorPick && base.lastSelectorPick.selectorCandidates },
      { source: "recordingProvenanceCandidates", list: base && base.recordingProvenance && base.recordingProvenance.selectorCandidates },
      { source: "lastSelectorRepairCandidates", list: base && base.lastSelectorRepair && base.lastSelectorRepair.selectorCandidates },
      { source: "lastSelectorRepairPickCandidates", list: base && base.lastSelectorRepair && base.lastSelectorRepair.pick && base.lastSelectorRepair.pick.selectorCandidates }
    ];
    if (Array.isArray(base && base.selectorRepairHistory)) {
      base.selectorRepairHistory.slice(0, 5).forEach((repair, index) => {
        sources.push({ source: "selectorRepairHistoryCandidates[" + index + "]", list: repair && repair.selectorCandidates });
        sources.push({ source: "selectorRepairHistoryPickCandidates[" + index + "]", list: repair && repair.pick && repair.pick.selectorCandidates });
      });
    }
    for (const entry of sources) {
      const list = entry && entry.list;
      if (!Array.isArray(list)) continue;
      list.forEach((candidate, index) => {
        if (!candidate) return;
        const rawKind = String(candidate.kind || candidate.findBy || "");
        const selector = candidate.selector || candidate.cssSelector || candidate.xpath || "";
        const findBy = rawKind === "xpath" || candidate.xpath === selector ? "xpath" : rawKind || (String(selector).startsWith("/") || String(selector).startsWith("(") ? "xpath" : "cssSelector");
        push(entry.source || "candidate", selector, findBy, candidate, index);
      });
    }
    return out;
  }
  function elementProbeVisible(el) {
    if (!el || !el.getBoundingClientRect) return false;
    const style = window.getComputedStyle ? getComputedStyle(el) : {};
    if (style && (style.display === "none" || style.visibility === "hidden" || Number(style.opacity || 1) === 0)) return false;
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }
  function selectorProbeCompare(actual, expected, mode) {
    actual = String(actual == null ? "" : actual);
    expected = String(expected == null ? "" : expected);
    mode = String(mode || "contains");
    if (mode === "equals") return actual === expected;
    if (mode === "equals-i") return actual.toLowerCase() === expected.toLowerCase();
    if (mode === "contains-i") return actual.toLowerCase().includes(expected.toLowerCase());
    if (mode === "regex") {
      try { return new RegExp(expected).test(actual); } catch (_) { return false; }
    }
    return actual.includes(expected);
  }
  function selectorProbeEvaluation(baseCfg, elements, el) {
    const mode = String(baseCfg.existsMode || baseCfg.conditionMode || "exists").trim() || "exists";
    const count = elements.length;
    const text = el ? textOf(el, Boolean(baseCfg.useTextContent)) : "";
    const visible = el ? elementProbeVisible(el) : false;
    if (mode === "visible") return { matched: visible, mode, count, text, visible, error: visible ? "" : "元素不可见" };
    if (mode === "text-contains" || mode === "text") {
      const expectedText = String(baseCfg.expectedText || baseCfg.text || "").trim();
      const compare = String(baseCfg.textCompare || "contains");
      const matched = expectedText ? selectorProbeCompare(text, expectedText, compare) : Boolean(text);
      return { matched, mode, count, text, visible, expectedText, compare, error: matched ? "" : "文本条件不满足" };
    }
    if (mode === "attribute-equals" || mode === "attribute") {
      const attributeName = String(baseCfg.attributeName || "").trim();
      const expectedValue = String(baseCfg.expectedValue || baseCfg.attributeValue || "").trim();
      const actualValue = attributeName && el && el.getAttribute ? String(el.getAttribute(attributeName) || "") : "";
      const compare = String(baseCfg.attributeCompare || "equals");
      const matched = attributeName ? selectorProbeCompare(actualValue, expectedValue, compare) : false;
      return { matched, mode, count, text, visible, attributeName, expectedValue, actualValue, compare, error: matched ? "" : "属性条件不满足" };
    }
    if (mode === "count-gte" || mode === "count") {
      const minCount = Math.max(1, Number(baseCfg.minCount || baseCfg.count || 1));
      const matched = count >= minCount;
      return { matched, mode, count, text, visible, minCount, error: matched ? "" : "匹配数量不足" };
    }
    return { matched: count > 0, mode: "exists", count, text, visible, error: count > 0 ? "" : "未找到元素" };
  }
  let lastError = "";
  for (const item of selectorProbeConfigs(cfg)) {
    const ctx = rootContext(item.cfg || {});
    if (!ctx.root) {
      lastError = ctx.error || lastError;
      continue;
    }
    const elements = queryAllInRoot(ctx.root, ctx.doc, item.selector, item.findBy).filter(node => node && node.nodeType === 1);
    const el = elements[0] || null;
    if (!el) continue;
    const evaluation = selectorProbeEvaluation(cfg, elements, el);
    if (!evaluation.matched) {
      lastError = evaluation.error || lastError;
      continue;
    }
    const matchedFramePath = pathFromConfig(item.cfg || {}, "framePath");
    const matchedShadowPath = pathFromConfig(item.cfg || {}, "shadowPath");
    return {
      ok: true,
      found: true,
      conditionMode: evaluation.mode,
      count: evaluation.count,
      text: evaluation.text,
      visible: evaluation.visible,
      condition: evaluation,
      source: item.source,
      selector: item.selector,
      findBy: item.findBy,
      fallbackUsed: item.source !== "primary",
      candidateIndex: item.index,
      candidateLabel: item.candidate && item.candidate.label || "",
      framePath: matchedFramePath,
      shadowPath: matchedShadowPath,
      selectorAction: item.cfg.selectorAction || {}
    };
  }
  return { ok: true, found: false, selector: cfg.selector || "", findBy: cfg.findBy || "cssSelector", error: lastError || "未找到元素" };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerClickExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const sourceUrl = String(location.href || "");
  const directUrlRaw = String(cfg.directUrl || cfg.href || cfg.detailUrl || "").trim();
  function absoluteUrl(raw) {
    raw = String(raw || "").trim();
    if (!raw) return "";
    try { return new URL(raw, sourceUrl || location.href).href; } catch (_) { return raw; }
  }
  function normalizedClickUrl(raw) {
    raw = absoluteUrl(raw);
    if (!raw) return "";
    try {
      const parsed = new URL(raw, sourceUrl || location.href);
      const keep = new URLSearchParams();
      ["id", "skuId", "item_id", "itemId", "goods_id", "goodsId", "offer_id", "offerId"].forEach(key => {
        const value = parsed.searchParams.get(key);
        if (value) keep.set(key, value);
      });
      parsed.search = keep.toString();
      parsed.hash = "";
      return parsed.href;
    } catch (_) {
      return raw;
    }
  }
  function queryParam(raw, key) {
    try { return new URL(absoluteUrl(raw), sourceUrl || location.href).searchParams.get(key) || ""; } catch (_) { return ""; }
  }
  function itemIdFromUrl(raw) {
    for (const key of ["id", "item_id", "itemId", "goods_id", "goodsId", "offer_id", "offerId"]) {
      const value = queryParam(raw, key);
      if (value) return value;
    }
    try {
      const parsed = new URL(absoluteUrl(raw), sourceUrl || location.href);
      const host = parsed.hostname.toLowerCase();
      const path = parsed.pathname;
      if (host.endsWith("item.jd.com")) {
        const match = /\/(\d+)\.html(?:$|[?#])?/.exec(path);
        if (match) return match[1];
      }
      if (host.endsWith("detail.1688.com")) {
        const match = /\/offer\/(\d+)/.exec(path);
        if (match) return match[1];
      }
    } catch (_) {}
    return "";
  }
  function findClickElement() {
    const primary = findOne(cfg);
    if (primary) return { el: primary, source: "primary", selector: cfg.selector || "" };
    const fallbacks = Array.isArray(cfg.fallbackSelectors) ? cfg.fallbackSelectors : [];
    for (const item of fallbacks) {
      const selector = typeof item === "string" ? item : String(item && item.selector || "");
      if (!selector) continue;
      const findBy = typeof item === "string" ? (cfg.findBy || "cssSelector") : (item.findBy || cfg.findBy || "cssSelector");
      const found = findOne(Object.assign({}, cfg, { selector, findBy }));
      if (found) return { el: found, source: "fallback-selector", selector };
    }
    const itemSelector = String(cfg.itemSelector || cfg.listItemSelector || "").trim();
    const nestedSelector = String(cfg.nestedTargetSelector || "").trim();
    if (itemSelector && nestedSelector) {
      const item = findOne(Object.assign({}, cfg, { selector: itemSelector, findBy: cfg.itemFindBy || "cssSelector" }));
      if (item) {
        let nested = null;
        try {
          if ((cfg.nestedTargetFindBy || cfg.targetFindBy || "cssSelector") !== "xpath" && item.matches && item.matches(nestedSelector)) nested = item;
        } catch (_) {}
        if (!nested) nested = queryOneInRoot(item, item.ownerDocument || document, nestedSelector, cfg.nestedTargetFindBy || cfg.targetFindBy || "cssSelector");
        if (nested) return { el: nested, source: "nested-target", selector: nestedSelector };
      }
    }
    return { el: null, source: "", selector: cfg.selector || "" };
  }
  const selectorAction = cfg.selectorAction && typeof cfg.selectorAction === "object" ? cfg.selectorAction : {};
  const selectorPick = cfg.lastSelectorPick && typeof cfg.lastSelectorPick === "object" ? cfg.lastSelectorPick : {};
  const isTurnstileAction = (record) => String(record && record.targetKind || '').startsWith('cloudflare-turnstile') || Boolean(record && record.dynamicHost) && String(record && (record.locatorStrategy || record.responseSelector || record.hostSelector) || '').toLowerCase().includes('turnstile') || (String(record && record.actionHint || '') === 'coordinate-click' && String(record && (record.frameUrl || record.targetUrl) || '').toLowerCase().includes('challenges.cloudflare.com'));
  const coordinateClickRequired = Boolean(selectorAction.requiresCoordinateClick) || Boolean(selectorPick.requiresCoordinateClick) || String(selectorAction.actionHint || "") === "coordinate-click" || String(selectorPick.actionHint || "") === "coordinate-click" || isTurnstileAction(selectorAction) || isTurnstileAction(selectorPick);
  const isTurnstileTarget = isTurnstileAction(selectorAction) || isTurnstileAction(selectorPick);
  function visibleTurnstileElement(element) {
    if (!element || !element.getBoundingClientRect) return false;
    const rect = element.getBoundingClientRect();
    const style = window.getComputedStyle ? window.getComputedStyle(element) : null;
    return rect.width > 0 && rect.height > 0 && (!style || (style.display !== 'none' && style.visibility !== 'hidden' && style.opacity !== '0'));
  }
  function findTurnstileHost() {
    const hostForResponse = (response) => {
      if (!response || !response.parentElement) return null;
      let node = response.parentElement;
      let fallback = node;
      for (let depth = 0; node && depth < 4; depth += 1) {
        const tag = String(node.tagName || '').toLowerCase();
        if (tag === 'form' || tag === 'body' || tag === 'html') break;
        const rect = node.getBoundingClientRect ? node.getBoundingClientRect() : null;
        if (rect && rect.width >= 120 && rect.height >= 36 && visibleTurnstileElement(node)) return node;
        fallback = fallback || node;
        node = node.parentElement;
      }
      return fallback && visibleTurnstileElement(fallback) ? fallback : null;
    };
    try {
      const responses = Array.from(document.querySelectorAll('input[name="cf-turnstile-response"], input[id$="_response"]'));
      const visibleResponses = responses.filter((response) => Boolean(hostForResponse(response)));
      const pendingResponses = visibleResponses.filter((response) => !String(response.value || '').trim());
      for (const response of pendingResponses.concat(visibleResponses)) {
        const host = hostForResponse(response);
        if (host) return host;
      }
      const frames = Array.from(document.querySelectorAll('iframe,frame'));
      for (const frame of frames) {
        const src = String(frame.getAttribute && (frame.getAttribute('src') || frame.src) || '').toLowerCase();
        const id = String(frame.id || '').toLowerCase();
        if (src.includes('challenges.cloudflare.com') || id.includes('cf-chl-widget')) {
          const root = frame.getRootNode && frame.getRootNode();
          if (root && root.host && visibleTurnstileElement(root.host)) return root.host;
          if (visibleTurnstileElement(frame)) return frame;
        }
      }
    } catch (_) {}
    return null;
  }
  const resolved = findClickElement();
  let el = resolved.el;
  let resolvedSelector = resolved.selector || cfg.selector || "";
  if (isTurnstileTarget) {
    const host = findTurnstileHost();
    if (host) {
      el = host;
      resolvedSelector = 'div:has(> input[name="cf-turnstile-response"])';
    }
  }
  const configuredPoint = selectorAction.clickPoint && typeof selectorAction.clickPoint === "object" ? selectorAction.clickPoint : {};
  const coordinateElement = el && !/^(html|body)$/i.test(tagName(el)) ? el : null;
  function configuredCoordinatePoint() {
    const x = Number(configuredPoint.x);
    const y = Number(configuredPoint.y);
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    return { x, y, coordinateSpace: String(configuredPoint.coordinateSpace || selectorAction.coordinateSpace || "top-page-viewport") };
  }
  function configuredTargetOffset() {
    const x = Number(configuredPoint.targetOffsetX);
    const y = Number(configuredPoint.targetOffsetY);
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    return { x, y };
  }
  if (coordinateClickRequired) {
    if (isTurnstileTarget && !el) return { ok: false, error: "当前 Cloudflare 验证组件尚未出现或不可见，请等待验证框显示后重试" };
    let point = isTurnstileTarget ? null : configuredCoordinatePoint();
    if (coordinateElement) {
      try { coordinateElement.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
      const rect = coordinateElement.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        const offset = isTurnstileTarget ? null : configuredTargetOffset();
        const x = isTurnstileTarget
          ? rect.left + Math.min(Math.max(26, rect.width * 0.13), 46)
          : offset ? rect.left + Math.max(0, Math.min(rect.width, offset.x)) : rect.left + rect.width / 2;
        const y = isTurnstileTarget
          ? rect.top + rect.height / 2
          : offset ? rect.top + Math.max(0, Math.min(rect.height, offset.y)) : rect.top + rect.height / 2;
        point = { x, y, coordinateSpace: "top-page-viewport" };
      }
    }
    if (!point) return { ok: false, error: isTurnstileTarget ? "当前验证组件尚未出现或不可见，请等待页面加载后重试" : "未保存可执行的页面坐标，请重新拾取验证组件" };
    return {
      ok: true,
      selector: resolvedSelector,
      tagName: coordinateElement ? tagName(coordinateElement) : "",
      text: coordinateElement ? textOf(coordinateElement) : "",
      requiresCoordinateClick: true,
      clickMethod: "cdp-coordinate-click",
      clickPoint: point,
      targetKind: String(selectorAction.targetKind || "coordinate-target"),
      turnstileHostResolved: isTurnstileTarget && Boolean(coordinateElement),
      turnstileLocatorStrategy: isTurnstileTarget ? "dynamic-turnstile-host" : "",
      turnstileHostSelector: isTurnstileTarget ? 'div:has(> input[name="cf-turnstile-response"])' : "",
      sourceUrl
    };
  }
  const directUrl = absoluteUrl(directUrlRaw);
  if (!el && directUrl) {
    if (cfg.openInNewTab) window.open(directUrl, "_blank");
    else window.location.href = directUrl;
    return { ok: true, selector: cfg.selector || "", tagName: "", text: "", href: directUrl, detailUrl: directUrl, normalizedUrl: normalizedClickUrl(directUrl), itemId: itemIdFromUrl(directUrl), skuId: queryParam(directUrl, "skuId"), directUrl, sourceUrl, fallbackUsed: true, clickSource: "direct-url" };
  }
	if (!el) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
	try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
	const clickMode = String(cfg.clickMode || "").toLowerCase();
	if (["long-press", "long_press", "press-and-hold", "press_hold", "hold"].includes(clickMode)) {
		const point = rpaDesignerElementCenter(el);
		return {
			ok: true,
			selector: resolved.selector || cfg.selector || "",
			tagName: tagName(el),
			text: textOf(el),
			href: absoluteUrl(el.href || el.getAttribute && el.getAttribute("href") || ""),
			clickMethod: "cdp-long-press",
			clickPoint: point,
			requiresPressDuration: true,
			sourceUrl
		};
	}
	const rawHref = el.href || el.getAttribute && el.getAttribute("href") || directUrlRaw || "";
  const href = absoluteUrl(rawHref);
  if (cfg.openInNewTab && href) {
    window.open(href, "_blank");
  } else {
    const clickResult = rpaDesignerRealisticClick(el);
    if (!clickResult.ok) return { ok: false, error: clickResult.error || "点击元素失败", selector: resolved.selector || cfg.selector || "", clickResult };
    return { ok: true, selector: resolved.selector || cfg.selector || "", tagName: tagName(el), text: textOf(el), href, detailUrl: href, normalizedUrl: normalizedClickUrl(href), itemId: itemIdFromUrl(href), skuId: queryParam(href, "skuId"), sourceUrl, fallbackUsed: resolved.source !== "primary", clickSource: resolved.source || "primary", clickMethod: clickResult.method, clickPoint: clickResult.point };
  }
  return { ok: true, selector: resolved.selector || cfg.selector || "", tagName: tagName(el), text: textOf(el), href, detailUrl: href, normalizedUrl: normalizedClickUrl(href), itemId: itemIdFromUrl(href), skuId: queryParam(href, "skuId"), sourceUrl, fallbackUsed: resolved.source !== "primary", clickSource: resolved.source || "primary", clickMethod: "window-open" };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerClickTargetsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const itemSelector = String(cfg.itemSelector || cfg.listItemSelector || cfg.selector || "").trim();
  const itemFindBy = String(cfg.itemFindBy || cfg.findBy || "cssSelector");
  const targetSelector = String(cfg.targetSelector || cfg.clickTargetSelector || cfg.detailTargetSelector || "a[href]").trim();
  const targetFindBy = String(cfg.targetFindBy || "cssSelector");
  let effectiveTargetSelector = targetSelector;
  const maxTargets = Math.max(0, Number(cfg.maxTargets || 0));

  function cssEscape(value) {
    return String(value || "").replace(/[^a-zA-Z0-9_-]/g, char => "\\" + char);
  }
  function elementCssSelector(el) {
    if (!el || !el.tagName) return "";
    if (el.id) return "#" + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && parts.length < 6) {
      let part = String(node.tagName || "").toLowerCase();
      const className = typeof node.className === "string" ? node.className.trim() : "";
      if (className) part += "." + className.split(/\s+/).slice(0, 3).map(cssEscape).join(".");
      const parent = node.parentElement;
      if (parent) {
        const siblings = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (siblings.length > 1) part += ":nth-of-type(" + (siblings.indexOf(node) + 1) + ")";
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(" > ");
  }
  function absoluteUrl(value) {
    const raw = String(value || "").trim();
    if (!raw) return "";
    try { return new URL(raw, location.href).href; } catch (_) { return raw; }
  }
  function isPlaceholderItemSelector(selector) {
    const value = String(selector || "").trim().toLowerCase().replace(/\s+/g, " ");
    return !value || value === ".rpa-list-item" || value === ".element" || value === "html" || value === "body" || value.includes(".rpa-list-item");
  }
  function queryTarget(item) {
    if (!effectiveTargetSelector || effectiveTargetSelector === ":scope") return item;
    try {
      if (targetFindBy !== "xpath" && item.matches && item.matches(effectiveTargetSelector)) return item;
    } catch (_) {}
    return queryOneInRoot(item, item.ownerDocument || document, effectiveTargetSelector, targetFindBy);
  }
  function rectPayload(el) {
    if (!el || !el.getBoundingClientRect) return {};
    const rect = el.getBoundingClientRect();
    return {
      x: rect.x, y: rect.y, width: rect.width, height: rect.height,
      top: rect.top, left: rect.left, right: rect.right, bottom: rect.bottom
    };
  }
  function queryParam(href, key) {
    try { return new URL(href, location.href).searchParams.get(key) || ""; } catch (_) { return ""; }
  }
  function ecommerceItemId(href) {
    let url = null;
    try { url = new URL(href, location.href); } catch (_) { return ""; }
    for (const key of ["id", "item_id", "itemId", "goods_id", "goodsId", "offer_id", "offerId"]) {
      const value = url.searchParams.get(key);
      if (value) return value;
    }
    const host = String(url.hostname || "").toLowerCase();
    const path = String(url.pathname || "");
    if (host.endsWith("item.jd.com")) {
      const match = path.match(/\/(\d+)\.html(?:$|[?#])?/);
      if (match) return match[1];
    }
    if (host.endsWith("detail.1688.com")) {
      const match = path.match(/\/offer\/(\d+)/);
      if (match) return match[1];
    }
    return "";
  }
  function ecommerceDetailSelector() {
    return [
      'a[href*="item.taobao.com/item.htm"]',
      'a[href*="detail.tmall.com/item.htm"]',
      'a[href*="item.jd.com/"]',
      'a[href*="detail.1688.com/offer/"]',
      'a[href*="yangkeduo.com/goods.html"]',
      'a[href*="pinduoduo.com/goods.html"]'
    ].join(", ");
  }
  function isDefaultTargetSelector(selector) {
    const value = String(selector || "").trim().toLowerCase().replace(/\s+/g, "");
    return !value || value === "a[href]";
  }
  function usefulContainer(el) {
    if (!el || el === document.body || el === document.documentElement) return false;
    const text = textOf(el, Boolean(cfg.useTextContent));
    if (!text) return false;
    const rect = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
    return !rect || (rect.width > 0 && rect.height > 0);
  }
  function inferItemFromTarget(target) {
    if (!target) return null;
    const selectors = [
      "[data-item-id]",
      "[data-id]",
      "li",
      "article",
      "[class*='item']",
      "[class*='Item']",
      "[class*='card']",
      "[class*='Card']",
      "[class*='goods']",
      "[class*='Goods']",
      "[class*='product']",
      "[class*='Product']",
      "[class*='col']",
      "[class*='Col']"
    ];
    for (const selector of selectors) {
      try {
        const found = target.closest && target.closest(selector);
        if (found && found !== target && usefulContainer(found)) return found;
      } catch (_) {}
    }
    let current = target.parentElement;
    let best = target;
    let depth = 0;
    const targetText = textOf(target, Boolean(cfg.useTextContent));
    while (current && current !== document.body && current !== document.documentElement && depth < 5) {
      if (usefulContainer(current)) {
        const currentText = textOf(current, Boolean(cfg.useTextContent));
        if (!targetText || currentText.length >= targetText.length) best = current;
      }
      current = current.parentElement;
      depth += 1;
    }
    return best || target;
  }
  const candidates = [];
  let selectorMode = "item-target";
  if (targetFindBy !== "xpath" && isDefaultTargetSelector(targetSelector)) {
    const ecommerceSelector = ecommerceDetailSelector();
    try {
      if (document.querySelector(ecommerceSelector)) {
        effectiveTargetSelector = ecommerceSelector;
        selectorMode = "ecommerce-target";
      }
    } catch (_) {}
  }
  if (!isPlaceholderItemSelector(itemSelector)) {
    const itemCfg = Object.assign({}, cfg, { selector: itemSelector, findBy: itemFindBy });
    const items = findAll(itemCfg);
    items.forEach((item, index) => {
      const target = queryTarget(item);
      if (target) candidates.push({ item, target, index });
    });
  }
  if (!candidates.length) {
    selectorMode = selectorMode === "ecommerce-target" ? "ecommerce-target-direct" : "target-direct";
    if (!effectiveTargetSelector) return { ok: false, error: "缺少点击目标 selector", selector: itemSelector };
    const targetCfg = Object.assign({}, cfg, { selector: effectiveTargetSelector, findBy: targetFindBy });
    const targets = findAll(targetCfg);
    targets.forEach((target, index) => {
      candidates.push({ item: inferItemFromTarget(target) || target, target, index });
    });
  }
  const clickTargets = [];
  const seenTargets = new Set();
  candidates.forEach(({ item, target, index }) => {
    if (maxTargets > 0 && clickTargets.length >= maxTargets) return;
    if (!target) return;
    const href = absoluteUrl(target.href || (target.getAttribute && target.getAttribute("href")) || "");
    const dedupeKey = href || elementCssSelector(target);
    if (dedupeKey && seenTargets.has(dedupeKey)) return;
    if (dedupeKey) seenTargets.add(dedupeKey);
    const itemText = textOf(item, Boolean(cfg.useTextContent));
    const targetText = textOf(target, Boolean(cfg.useTextContent));
    clickTargets.push({
      rowIndex: index + 1,
      href,
      detailUrl: href,
      itemId: ecommerceItemId(href) || queryParam(href, "id"),
      skuId: queryParam(href, "skuId"),
      text: targetText || itemText,
      title: targetText || itemText,
      selector: elementCssSelector(item),
      targetSelector: elementCssSelector(target),
      tagName: tagName(target),
      boundingRect: rectPayload(target),
      itemBoundingRect: rectPayload(item)
    });
  });
  if (!clickTargets.length) return { ok: false, error: "未找到可点击目标", selector: selectorMode === "target-direct" || selectorMode === "ecommerce-target-direct" ? effectiveTargetSelector : itemSelector, targetSelector: effectiveTargetSelector, mode: selectorMode };
  return { ok: true, selector: itemSelector, targetSelector: effectiveTargetSelector, requestedTargetSelector: targetSelector, mode: selectorMode, count: clickTargets.length, clickTargets };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFormsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  function setFormValue(target, nextValue) {
    try { target.focus(); } catch (_) {}
    if (target.isContentEditable) {
      target.textContent = String(nextValue || "");
    } else if ("value" in target) {
      const value = String(nextValue || "");
      const ownProto = target && target.constructor && target.constructor.prototype;
      const fallbackProto =
        target instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype :
        target instanceof HTMLSelectElement ? HTMLSelectElement.prototype :
        HTMLInputElement.prototype;
      const descriptor = Object.getOwnPropertyDescriptor(ownProto || fallbackProto, "value") || Object.getOwnPropertyDescriptor(fallbackProto, "value");
      if (descriptor && typeof descriptor.set === "function") descriptor.set.call(target, value);
      else target.value = value;
    }
    dispatchInputEvents(target, nextValue);
  }
  function inputChunkSize(target, remaining, elementCount) {
    if (elementCount <= 1) return remaining;
    const maxLength = Number(target && (target.maxLength || target.getAttribute && target.getAttribute("maxlength")));
    if (Number.isFinite(maxLength) && maxLength > 0 && maxLength < 1000) return Math.min(maxLength, remaining);
    return Math.min(1, remaining);
  }
  function isFormFillTarget(item) {
    return !!(item && ("value" in item || item.isContentEditable || isCheckable(item)));
  }
  function isCheckable(item) {
    if (!item) return false;
    const tag = tagName(item);
    const inputType = String(item.type || item.getAttribute && item.getAttribute("type") || "").toLowerCase();
    const role = String(item.getAttribute && item.getAttribute("role") || "").toLowerCase();
    return (tag === "input" && (inputType === "checkbox" || inputType === "radio")) || ["checkbox", "radio", "switch", "menuitemcheckbox", "menuitemradio"].includes(role);
  }
  function checkedState(item) {
    if (!item) return false;
    if (typeof item.checked === "boolean") return item.checked;
    const ariaChecked = String(item.getAttribute && item.getAttribute("aria-checked") || "").toLowerCase();
    return ariaChecked === "true" || ariaChecked === "mixed";
  }
  function checkableType(item, configuredType) {
    const inputType = String(item && (item.type || item.getAttribute && item.getAttribute("type")) || "").toLowerCase();
    const role = String(item && item.getAttribute && item.getAttribute("role") || "").toLowerCase();
    if (inputType === "radio" || role === "radio" || role === "menuitemradio") return "radio";
    if (inputType === "checkbox" || ["checkbox", "switch", "menuitemcheckbox"].includes(role)) return "checkbox";
    return configuredType === "radio" ? "radio" : "checkbox";
  }
  function setCheckedState(item, desired, configuredType) {
    const type = checkableType(item, configuredType);
    const before = checkedState(item);
    if (type === "radio" && desired === false) {
      return { ok: true, before, after: before, changed: false, clicked: false, warning: "原生单选框不能取消整个分组，已保留当前选择" };
    }
    if (before === desired) return { ok: true, before, after: before, changed: false, clicked: false, warning: "" };
    let clicked = false;
    try {
      if (typeof item.click === "function") {
        item.click();
        clicked = true;
      }
    } catch (_) {}
    let after = checkedState(item);
    if (after !== desired) {
      try {
        if ("checked" in item) {
          const proto = item.constructor && item.constructor.prototype ? item.constructor.prototype : HTMLInputElement.prototype;
          const descriptor = Object.getOwnPropertyDescriptor(proto, "checked") || Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "checked");
          if (descriptor && typeof descriptor.set === "function") descriptor.set.call(item, desired);
          else item.checked = desired;
        } else if (item.setAttribute) {
          item.setAttribute("aria-checked", desired ? "true" : "false");
        }
      } catch (_) {}
      dispatchInputEvents(item, desired);
      after = checkedState(item);
    }
    return { ok: after === desired, before, after, changed: before !== after, clicked, warning: after === desired ? "" : "控件点击后状态未确认" };
  }
  function collectFormFillTargets(items) {
    const out = [];
    const seen = new Set();
    const push = (item) => {
      if (!isFormFillTarget(item)) return;
      if (seen.has(item)) return;
      seen.add(item);
      out.push(item);
    };
    (items || []).forEach(item => {
      push(item);
      if (item && item.querySelectorAll) {
        Array.from(item.querySelectorAll("input, textarea, select, [contenteditable='true'], [contenteditable=''], [role='checkbox'], [role='radio'], [role='switch'], [role='menuitemcheckbox'], [role='menuitemradio']")).forEach(push);
      }
    });
    return out;
  }
  const selectedItems = findAll(cfg);
  const elementsForSplit = collectFormFillTargets(selectedItems);
  if (Array.isArray(cfg.value) && !cfg.getValue) {
    const elements = elementsForSplit.filter(item => !isCheckable(item) && !["hidden", "button", "submit", "reset", "image", "file"].includes(String(item.type || "").toLowerCase()));
    if (!elements.length || elements.length !== cfg.value.length) {
      return { ok: false, error: "数组项数（" + cfg.value.length + "）与表单输入框数（" + elements.length + "）不一致，请检查选择器或拆分规则", selector: cfg.selector || "" };
    }
    if (cfg.value.some(value => value !== null && !["string", "number", "boolean"].includes(typeof value))) {
      return { ok: false, error: "表单数组只能包含文本、数字或布尔值", selector: cfg.selector || "" };
    }
    const values = cfg.value.map((value, index) => {
      const text = value == null ? "" : String(value);
      return cfg.clearValue === false || cfg.clearValue === "false" ? String(elements[index].value || elements[index].textContent || "") + text : text;
    });
    for (let index = 0; index < elements.length; index++) {
      const maxLength = Number(elements[index].getAttribute && elements[index].getAttribute("maxlength"));
      if (maxLength > 0 && values[index].length > maxLength) {
        return { ok: false, error: "数组第 " + (index + 1) + " 项超过输入框长度限制", selector: cfg.selector || "" };
      }
    }
    elements.forEach((item, index) => setFormValue(item, values[index]));
    const failedIndex = elements.findIndex((item, index) => String("value" in item ? item.value : item.textContent || "") !== values[index]);
    if (failedIndex >= 0) return { ok: false, error: "数组第 " + (failedIndex + 1) + " 项未成功写入输入框，请检查控件类型或页面校验", selector: cfg.selector || "" };
    return { ok: true, selector: cfg.selector || "", value: values, count: elements.length, filledCount: elements.length, arrayValuesAcrossElements: true };
  }
  const valueSource = String(cfg.valueSource || cfg.inputSource || "").toLowerCase();
  const autoSplitEmailCode = ["email-code", "sms-code", "verification-code", "code"].includes(valueSource) && elementsForSplit.length > 1;
  const splitAcrossElements = Boolean(cfg.splitValueAcrossElements || cfg.fillMultipleInputs || cfg.otpSplit || autoSplitEmailCode);
  if (splitAcrossElements) {
    const elements = elementsForSplit;
    if (!elements.length) return { ok: false, error: "未找到可逐字符填入的表单元素", selector: cfg.selector || "" };
    const value = String(cfg.value || "");
    let cursor = 0;
    elements.forEach((item) => {
      if (cursor >= value.length) return;
      const size = inputChunkSize(item, value.length - cursor, elements.length);
      const chunk = value.slice(cursor, cursor + size);
      if (!chunk) return;
      const nextValue = cfg.clearValue === false || cfg.clearValue === "false" ? String(item.value || item.textContent || "") + chunk : chunk;
      setFormValue(item, nextValue);
      cursor += chunk.length;
    });
    return { ok: true, selector: cfg.selector || "", tagName: tagName(elements[0]), value, count: elements.length, filledCount: cursor, splitValueAcrossElements: true, autoSplitEmailCode };
  }
  let el = findOne(cfg);
  if (el && !isFormFillTarget(el)) {
    const nested = collectFormFillTargets([el]);
    if (nested.length) el = nested[0];
  }
  if (!el) return { ok: false, error: "未找到表单元素", selector: cfg.selector || "" };
  const tag = tagName(el);
  const type = String(cfg.type || "text-field");
  const wantsValue = Boolean(cfg.getValue);
  if (wantsValue) {
    const value = isCheckable(el) || type === "checkbox" || type === "radio" ? checkedState(el) : ("value" in el ? el.value : textOf(el));
    return { ok: true, selector: cfg.selector || "", tagName: tag, value };
  }
  try { el.focus(); } catch (_) {}
  if (isCheckable(el) || type === "checkbox" || type === "radio") {
    const checkResult = setCheckedState(el, cfg.selected !== false && cfg.selected !== "false", type);
    return {
      ok: checkResult.ok,
      selector: cfg.selector || "",
      tagName: tag,
      value: checkResult.after,
      selected: checkResult.after,
      checked: checkResult.after,
      changed: checkResult.changed,
      clickMethod: checkResult.clicked ? "dom-click" : "none",
      warning: checkResult.warning
    };
  } else if (tag === "select" || type === "select") {
    const desired = String(cfg.value || "");
    let by = String(cfg.selectOptionBy || "value");
    if (by === "first-option") by = "first";
    if (by === "last-option") by = "last";
    if (by === "custom-position") by = "position";
    const options = Array.from(el.options || []);
    let option = null;
    if (by === "text") option = options.find(item => String(item.text || "").trim() === desired);
    else if (by === "first") option = options[0];
    else if (by === "last") option = options[options.length - 1];
    else if (by === "position") option = options[Math.max(0, Number(cfg.optionPosition || 1) - 1)];
    else option = options.find(item => String(item.value) === desired);
    if (option) {
      setFormValue(el, option.value);
    }
  } else if (el.isContentEditable) {
    setFormValue(el, String(cfg.value || ""));
  } else if ("value" in el) {
    const value = String(cfg.value || "");
    setFormValue(el, cfg.clearValue === false || cfg.clearValue === "false" ? String(el.value || "") + value : value);
  } else {
    return { ok: false, error: "目标元素不可输入", selector: cfg.selector || "", tagName: tag };
  }
  return { ok: true, selector: cfg.selector || "", tagName: tag, value: "value" in el ? el.value : textOf(el) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFormsNeedCDPFallback(config map[string]any, output map[string]interface{}) (string, bool) {
	if config == nil || output == nil || rpaDesignerConfigBool(config, "getValue", false) {
		return "", false
	}
	if rpaDesignerConfigBool(output, "arrayValuesAcrossElements", false) {
		return "", false
	}
	typeName := strings.ToLower(strings.TrimSpace(rpaDesignerConfigString(config, "type", "text-field")))
	if typeName != "" && typeName != "text-field" {
		return "", false
	}
	expected := stringFromAny(config["value"])
	if expected == "" || strings.TrimSpace(expected) == "" {
		return "", false
	}
	actual := stringFromAny(output["value"])
	if rpaDesignerConfigBool(config, "clearValue", true) {
		return expected, !rpaDesignerFormValuesMatch(actual, expected)
	}
	return expected, actual == "" || !strings.Contains(actual, expected)
}

func rpaDesignerFormValuesMatch(actual string, expected string) bool {
	if actual == expected {
		return true
	}
	compact := func(value string) string {
		var builder strings.Builder
		for _, runeValue := range value {
			if (runeValue >= 'a' && runeValue <= 'z') ||
				(runeValue >= 'A' && runeValue <= 'Z') ||
				(runeValue >= '0' && runeValue <= '9') {
				builder.WriteRune(runeValue)
			}
		}
		return builder.String()
	}
	return compact(actual) != "" && strings.EqualFold(compact(actual), compact(expected))
}

func rpaDesignerFormsFocusExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  function formFillTarget(item) {
    if (!item) return null;
    if ("value" in item || item.isContentEditable) return item;
    if (item.querySelector) return item.querySelector("input, textarea, select, [contenteditable='true'], [contenteditable='']");
    return null;
  }
  const el = formFillTarget(findOne(cfg));
  if (!el) return { ok: false, error: "未找到表单元素", selector: cfg.selector || "" };
  const currentValue = "value" in el ? String(el.value || "") : "";
  try { el.focus(); } catch (_) {}
  if ("value" in el) {
    const clearValue = cfg.clearValue !== false && cfg.clearValue !== "false";
    try {
      if (clearValue && typeof el.select === "function") el.select();
      else if (typeof el.setSelectionRange === "function") {
        const position = clearValue ? 0 : currentValue.length;
        el.setSelectionRange(position, clearValue ? currentValue.length : position);
      }
    } catch (_) {}
  }
  return { ok: true, selector: cfg.selector || "", tagName: tagName(el), value: currentValue };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFormsReadValueExpression(config map[string]any) string {
	readConfig := cloneAnyMap(config)
	readConfig["getValue"] = true
	readConfig["splitValueAcrossElements"] = false
	readConfig["fillMultipleInputs"] = false
	readConfig["otpSplit"] = false
	return rpaDesignerFormsExpression(readConfig)
}

func (a *App) rpaDesignerFillFormValueWithCDP(ctx context.Context, debugPort int, target windowSyncTarget, config map[string]any, expected string) (map[string]interface{}, error) {
	focus, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerFormsFocusExpression(config), false)
	if err != nil {
		return nil, fmt.Errorf("验证码输入框聚焦失败：%w", err)
	}
	focusOutput := rpaDesignerMapFromAny(focus)
	if !rpaDesignerOutputOK(focusOutput) {
		return nil, fmt.Errorf("验证码输入框聚焦失败：%s", rpaDesignerOutputError(focusOutput, "未找到表单元素"))
	}

	// Input.insertText 能直接驱动页面的受控输入组件；若页面仍未回写，再退回逐字符键盘事件。
	insertErr := error(nil)
	if _, insertErr = rpaDesignerCallTarget(debugPort, target, "Input.insertText", map[string]any{"text": expected}); insertErr == nil {
		if err := rpaDesignerSleep(ctx, 100); err != nil {
			return nil, err
		}
		if output, readErr := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerFormsReadValueExpression(config), true); readErr == nil {
			readOutput := rpaDesignerMapFromAny(output)
			if rpaDesignerOutputOK(readOutput) && rpaDesignerFormValuesMatch(stringFromAny(readOutput["value"]), expected) {
				readOutput["inputMethod"] = "cdp-insert-text"
				readOutput["cdpFallbackUsed"] = true
				readOutput["verified"] = true
				return readOutput, nil
			}
		}
	}

	// 重新选中并清空，避免上一次 CDP 尝试留下重复字符。
	if _, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerFormsFocusExpression(config), false); err != nil {
		return nil, fmt.Errorf("验证码输入框重新聚焦失败：%w", err)
	}
	if rpaDesignerConfigBool(config, "clearValue", true) {
		backspace, ok := rpaDesignerParseKeySequence("Backspace")
		if !ok {
			return nil, fmt.Errorf("验证码输入失败：无法创建清空输入的键盘事件")
		}
		if err := rpaDesignerDispatchKey(ctx, debugPort, target, backspace, 0); err != nil {
			return nil, fmt.Errorf("验证码输入框清空失败：%w", err)
		}
	}
	for _, runeValue := range []rune(expected) {
		sequence := string(runeValue)
		if runeValue == '-' {
			sequence = "Minus"
		}
		stroke, ok := rpaDesignerParseKeySequence(sequence)
		if !ok {
			return nil, fmt.Errorf("验证码输入失败：暂不支持字符 %q（insertText 错误：%v）", runeValue, insertErr)
		}
		if err := rpaDesignerDispatchKey(ctx, debugPort, target, stroke, 0); err != nil {
			return nil, fmt.Errorf("验证码输入字符 %q 失败：%w", runeValue, err)
		}
	}
	if err := rpaDesignerSleep(ctx, 100); err != nil {
		return nil, err
	}
	output, readErr := rpaDesignerEvaluateValueOnTarget(debugPort, target, rpaDesignerFormsReadValueExpression(config), true)
	if readErr != nil {
		return nil, fmt.Errorf("验证码输入后回读失败：%w", readErr)
	}
	readOutput := rpaDesignerMapFromAny(output)
	actual := stringFromAny(readOutput["value"])
	if !rpaDesignerOutputOK(readOutput) || !rpaDesignerFormValuesMatch(actual, expected) {
		return nil, fmt.Errorf("验证码已识别但未能写入输入框：期望“%s”，实际回读“%s”；请检查验证码表单选择器", expected, actual)
	}
	readOutput["inputMethod"] = "cdp-keyboard"
	readOutput["cdpFallbackUsed"] = true
	readOutput["verified"] = true
	return readOutput, nil
}

func rpaDesignerGetTextExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const multiple = Boolean(cfg.multiple);
  const includeTags = Boolean(cfg.includeTags);
  const elements = multiple ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const texts = elements.map(el => includeTags ? el.outerHTML : textOf(el, Boolean(cfg.useTextContent)));
  const text = texts.join("\n");
  return { ok: true, selector: cfg.selector || "", count: elements.length, text, texts };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerContentCaptureHelpersScript() string {
	return `
  function cssEscape(value) {
    return String(value || "").replace(/[^a-zA-Z0-9_-]/g, char => "\\" + char);
  }
  function elementCssSelector(el) {
    if (!el || !el.tagName) return "";
    if (el.id) return "#" + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && parts.length < 6) {
      let part = String(node.tagName || "").toLowerCase();
      const className = typeof node.className === "string" ? node.className.trim() : "";
      if (className) part += "." + className.split(/\s+/).slice(0, 3).map(cssEscape).join(".");
      const parent = node.parentElement;
      if (parent) {
        const siblings = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (siblings.length > 1) part += ":nth-of-type(" + (siblings.indexOf(node) + 1) + ")";
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(" > ");
  }
  function elementXPath(el) {
    if (!el || !el.ownerDocument) return "";
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1) {
      let index = 1;
      let sibling = node.previousElementSibling;
      while (sibling) {
        if (sibling.tagName === node.tagName) index += 1;
        sibling = sibling.previousElementSibling;
      }
      parts.unshift(String(node.tagName || "").toLowerCase() + "[" + index + "]");
      node = node.parentElement;
    }
    return "/" + parts.join("/");
  }
  function elementAttributes(el) {
    const out = {};
    for (const attr of Array.from((el && el.attributes) || [])) out[attr.name] = attr.value;
    return out;
  }
  function elementSnapshot(el, field) {
    const rect = el && el.getBoundingClientRect ? el.getBoundingClientRect() : {};
    return {
      tagName: String((el && el.tagName) || "").toLowerCase(),
      text: textOf(el, Boolean(cfg.useTextContent)),
      html: String((el && el.outerHTML) || ""),
      cssSelector: elementCssSelector(el),
      xpath: elementXPath(el),
      fieldSelector: String((field && (field.relativeSelector || field.selector)) || ""),
      attributes: elementAttributes(el),
      boundingRect: {
        x: rect.x || 0, y: rect.y || 0, width: rect.width || 0, height: rect.height || 0,
        top: rect.top || 0, left: rect.left || 0, right: rect.right || 0, bottom: rect.bottom || 0
      }
    };
  }
  function childValueTypeParts(valueType) {
    valueType = String(valueType || "").trim();
    if (!valueType.startsWith("child:")) return { selector: "", valueType };
    const separatorIndex = valueType.indexOf("|");
    if (separatorIndex < 0) return { selector: "", valueType };
    const encodedSelector = valueType.slice(6, separatorIndex);
    let selector = encodedSelector;
    try { selector = decodeURIComponent(encodedSelector); } catch (_) {}
    return { selector, valueType: valueType.slice(separatorIndex + 1) || "text" };
  }
  function fieldAttributeValueTypes(field, source) {
    const rawValues = Array.isArray(field.elementValues) ? field.elementValues : [];
    const values = rawValues.map(value => String(value || "").trim()).filter(Boolean);
    if (values.length) return Array.from(new Set(values));
    const valueType = String(field.elementValue || field.valueType || "").trim();
    if (valueType) return [valueType];
    const attr = String(field.attributeName || field.attribute || "").trim();
    if (attr) return ["attr:" + attr];
    if (source === "element") return ["object"];
    if (source === "html") return ["html"];
    return ["text"];
  }
  function fieldSelectorCandidates(field) {
    const out = [];
    const seen = new Set();
    function push(selector, findBy, source, fallbackIndex) {
      selector = String(selector || "").trim();
      findBy = String(findBy || field.findBy || cfg.findBy || "cssSelector");
      const key = findBy + "\n" + selector;
      if (!selector || seen.has(key)) return;
      seen.add(key);
      out.push({ selector, findBy, source, fallbackIndex });
    }
    push(field.selector || field.relativeSelector || "", field.findBy, "primary", -1);
    const rawFallbacks = [];
    if (Array.isArray(field.fallbackSelectors)) rawFallbacks.push(...field.fallbackSelectors);
    if (Array.isArray(field.alternativeSelectors)) rawFallbacks.push(...field.alternativeSelectors);
    const fallbackText = String(field.fallbackSelector || field.alternativeSelector || "").trim();
    if (fallbackText) fallbackText.split(/\r\n|\r|\n/).map(item => item.trim()).filter(Boolean).forEach(item => rawFallbacks.push(item));
    rawFallbacks.forEach((item, index) => {
      if (typeof item === "string") {
        push(item, field.findBy, "fallback", index);
      } else if (item && typeof item === "object") {
        push(item.selector || item.relativeSelector || item.value || "", item.findBy || field.findBy, "fallback", index);
      }
    });
    return out;
  }
  function queryFieldTargets(field, multipleTargets, root) {
    const candidates = fieldSelectorCandidates(field);
    const selector = candidates.length ? candidates[0].selector : "";
    const findBy = candidates.length ? candidates[0].findBy : String(field.findBy || cfg.findBy || "cssSelector");
    const doc = root && root.ownerDocument ? root.ownerDocument : document;
    if (!selector || selector === ":scope") {
      const scope = root && root.nodeType === 1 ? root : (document.documentElement || document.body);
      field.__lastFieldSelectorMetadata = {
        selector: selector || ":scope",
        findBy,
        source: "scope",
        fallbackUsed: false,
        fallbackIndex: -1,
        targetCount: scope ? 1 : 0,
        triedSelectors: candidates
      };
      return scope ? [scope] : [];
    }
    const queryRoot = root || document;
    let lastMeta = null;
    for (const candidate of candidates) {
      const found = multipleTargets
        ? queryAllInRoot(queryRoot, doc, candidate.selector, candidate.findBy)
        : [queryOneInRoot(queryRoot, doc, candidate.selector, candidate.findBy)].filter(Boolean);
      const meta = {
        selector: candidate.selector,
        findBy: candidate.findBy,
        source: candidate.source,
        fallbackUsed: candidate.source !== "primary",
        fallbackIndex: candidate.fallbackIndex,
        targetCount: found.length,
        triedSelectors: candidates
      };
      if (found.length) {
        field.__lastFieldSelectorMetadata = meta;
        return found;
      }
      lastMeta = meta;
    }
    field.__lastFieldSelectorMetadata = lastMeta || { selector, findBy, source: "primary", fallbackUsed: false, fallbackIndex: -1, targetCount: 0, triedSelectors: candidates };
    return [];
  }
  function attributeTargetsForValue(baseTargets, field, valueType, multipleTargets) {
    const parts = childValueTypeParts(valueType);
    const childSelector = String(parts.selector || field.attributeChildSelector || field.childSelector || "").trim();
    if (!childSelector) return multipleTargets ? baseTargets : baseTargets.slice(0, 1);
    const out = [];
    for (const base of baseTargets) {
      const doc = base.ownerDocument || document;
      out.push(...queryAllInRoot(base, doc, childSelector, "cssSelector"));
    }
    return multipleTargets ? out : out.slice(0, 1);
  }
  function fieldAttributeValue(target, field, valueType) {
    valueType = childValueTypeParts(valueType).valueType;
    if (valueType === "object") return elementSnapshot(target, field);
    if (valueType === "attributes" || valueType === "allAttributes") return elementAttributes(target);
    if (valueType === "html" || valueType === "outerHTML") return String(target.outerHTML || "");
    if (valueType === "innerHtml" || valueType === "innerHTML") return String(target.innerHTML || "");
    if (valueType === "cssSelector") return elementCssSelector(target);
    if (valueType === "xpath" || valueType === "xPath") return elementXPath(target);
    if (valueType === "text") return textOf(target, Boolean(cfg.useTextContent));
    if (valueType === "innerText") return String(target.innerText || "");
    if (valueType === "textContent") return String(target.textContent || "");
    if (valueType.startsWith("attr:")) return String(target.getAttribute(valueType.slice(5).trim()) || "");
    if (valueType) return String(target.getAttribute(valueType) || "");
    return textOf(target, Boolean(cfg.useTextContent));
  }
  function readFieldValue(field, root) {
    const source = String(field.source || field.type || "text");
    const attributeMode = source === "attribute" || source === "element" || source === "html";
    const valueTypes = attributeMode ? fieldAttributeValueTypes(field, source) : [];
    const multipleTargets = attributeMode && Boolean(field.elementMultiple || field.multiple) && valueTypes.length <= 1;
    const multipleValues = attributeMode && (multipleTargets || valueTypes.length > 1);
    const targets = queryFieldTargets(field, multipleTargets, root);
    if (!targets.length) return multipleValues ? [] : "";
    if (!attributeMode) {
      if (Boolean(field.multiple)) return targets.map(target => textOf(target, Boolean(cfg.useTextContent)));
      return textOf(targets[0], Boolean(cfg.useTextContent));
    }
    if (multipleTargets) {
      const attrTargets = attributeTargetsForValue(targets, field, valueTypes[0], true);
      return attrTargets.map(target => fieldAttributeValue(target, field, valueTypes[0]));
    }
    if (valueTypes.length > 1) {
      return valueTypes.map(valueType => {
        const attrTargets = attributeTargetsForValue(targets, field, valueType, false);
        return attrTargets.length ? fieldAttributeValue(attrTargets[0], field, valueType) : "";
      });
    }
    const attrTargets = attributeTargetsForValue(targets, field, valueTypes[0], false);
    return attrTargets.length ? fieldAttributeValue(attrTargets[0], field, valueTypes[0]) : "";
  }
  function fieldName(field, index) {
    return String(field.dataColumn || field.name || field.key || ("field" + (index + 1))).trim() || ("field" + (index + 1));
  }
  function readFields(fields, root) {
    const details = {};
    const summaries = [];
    const missingFields = [];
    fields.forEach((field, index) => {
      if (!field || field.enabled === false) return;
      const name = fieldName(field, index);
      const value = readFieldValue(field, root);
      details[name] = value;
      const empty = Array.isArray(value) ? value.length === 0 : String(value == null ? "" : value).trim() === "";
      if (empty && field.required) missingFields.push(name);
      summaries.push({
        name,
        selector: field.selector || field.relativeSelector || "",
        findBy: field.findBy || cfg.findBy || "cssSelector",
        matchedSelector: (field.__lastFieldSelectorMetadata && field.__lastFieldSelectorMetadata.selector) || "",
        matchedFindBy: (field.__lastFieldSelectorMetadata && field.__lastFieldSelectorMetadata.findBy) || "",
        fallbackUsed: Boolean(field.__lastFieldSelectorMetadata && field.__lastFieldSelectorMetadata.fallbackUsed),
        fallbackIndex: field.__lastFieldSelectorMetadata ? field.__lastFieldSelectorMetadata.fallbackIndex : -1,
        targetCount: field.__lastFieldSelectorMetadata ? field.__lastFieldSelectorMetadata.targetCount : 0,
        source: field.source || field.type || "text",
        attributeName: field.attributeName || field.attribute || "",
        elementValue: field.elementValue || field.valueType || "",
        elementValues: Array.isArray(field.elementValues) ? field.elementValues : [],
        multiple: Boolean(field.multiple || field.elementMultiple),
        required: Boolean(field.required)
      });
    });
    return { details, summaries, missingFields };
  }
`
}

func rpaDesignerDynamicCaptureGroupHelpersScript() string {
	return `
  function dynamicCaptureClassName(el) {
    if (!el) return "";
    if (typeof el.className === "string") return el.className;
    return String((el.className && el.className.baseVal) || "");
  }
  function dynamicCaptureVisible(el) {
    if (!el || !el.getBoundingClientRect) return false;
    const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
    if (style && (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0)) return false;
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }
  function dynamicCaptureNormalizeOptionText(value) {
    return String(value || "").replace(/\s+/g, "").replace(/[：:]/g, "").trim().toLowerCase();
  }
  function dynamicCaptureGroupAliases(group, name, key) {
    const raw = [name, key, group && group.name, group && group.key, group && group.dataColumn]
      .map(dynamicCaptureNormalizeOptionText)
      .filter(Boolean);
    const out = new Set(raw);
    raw.forEach(item => {
      if (/颜色|色彩|colour|color/.test(item)) ["颜色分类", "颜色", "色彩", "color", "colour"].forEach(alias => out.add(dynamicCaptureNormalizeOptionText(alias)));
      if (/尺寸|尺码|尺碼|大小|规格|規格|size/.test(item)) ["尺寸", "尺码", "尺碼", "大小", "规格", "規格", "size"].forEach(alias => out.add(dynamicCaptureNormalizeOptionText(alias)));
      if (/价格|售价|price|金额|优惠价/.test(item)) ["价格", "售价", "优惠价", "price", "金额"].forEach(alias => out.add(dynamicCaptureNormalizeOptionText(alias)));
      if (/库存|存货|stock|quantity|数量/.test(item)) ["库存", "存货", "stock", "quantity", "数量"].forEach(alias => out.add(dynamicCaptureNormalizeOptionText(alias)));
    });
    return Array.from(out).filter(Boolean);
  }
  function dynamicCaptureAliasMatches(text, aliases) {
    const normalized = dynamicCaptureNormalizeOptionText(text);
    if (!normalized) return false;
    return aliases.some(alias => alias && (normalized === alias || normalized.includes(alias)));
  }
  function dynamicCaptureLooksLikeValueContainer(el) {
    const className = dynamicCaptureClassName(el).toLowerCase();
    return /(valueitem|skuvalue|propvalue|salepropvalue|option|itemvalue)/i.test(className)
      || ["button", "a", "li"].includes(tagName(el))
      || ["button", "option"].includes(String(el && el.getAttribute && el.getAttribute("role") || "").toLowerCase())
      || Boolean(el && el.getAttribute && (el.getAttribute("data-value") || el.getAttribute("data-sku-id") || el.getAttribute("data-prop-id")));
  }
  function dynamicCaptureBadGroupRoot(root) {
    if (!root || !root.querySelectorAll) return false;
    const className = dynamicCaptureClassName(root).toLowerCase();
    return /(skuvaluewrap|valuewrap|clipx|contentwrap|labelwrap|itemlabel|valueitem|skuvalue|propvalue|salepropvalue)/i.test(className);
  }
  function dynamicCaptureGroupRootLabel(root) {
    if (!root || !root.querySelectorAll) return "";
    const labelSelectors = [
      ":scope > dt",
      ":scope > [class*='label']",
      ":scope > [class*='Label']",
      ":scope [class*='ItemLabel']",
      ":scope [class*='itemLabel']",
      ":scope [class*='labelWrapTitle']",
      ":scope [class*='LabelWrapTitle']",
      ":scope [class*='skuTitle']",
      ":scope [class*='SkuTitle']",
      ":scope [class*='propTitle']",
      ":scope [class*='PropTitle']"
    ].join(", ");
    const doc = root.ownerDocument || document;
    const labels = queryAllInRoot(root, doc, labelSelectors, "cssSelector")
      .filter(el => dynamicCaptureVisible(el))
      .filter(el => !dynamicCaptureLooksLikeValueContainer(el));
    for (const label of labels) {
      const text = textOf(label, Boolean(cfg.useTextContent));
      if (text && text.length <= 40) return text;
    }
    return "";
  }
  function dynamicCaptureGroupRootScore(root, group, name, key) {
    const aliases = dynamicCaptureGroupAliases(group, name, key);
    if (!aliases.length) return 0;
    const label = dynamicCaptureGroupRootLabel(root);
    if (dynamicCaptureAliasMatches(label, aliases)) return 100;
    const directText = textOf(root, Boolean(cfg.useTextContent));
    if (dynamicCaptureAliasMatches(directText, aliases)) return 20;
    return 0;
  }
  function dynamicCaptureUniqueGroupRoots(roots) {
    const out = [];
    roots.forEach(root => {
      if (!root || out.includes(root)) return;
      out.push(root);
    });
    return out;
  }
  function dynamicCaptureInferredGroupRoots(group, selector, findBy, fallbackRoot, fallbackDoc, groupIndex) {
    selector = String(selector || "").trim();
    if (!selector) return [fallbackRoot || document];
    const name = String(group.name || group.key || group.dataColumn || "").trim();
    const key = String(group.key || group.dataColumn || group.name || "").trim();
    const rootSelectors = [
      "[class*='skuItem']",
      "[class*='SkuItem']",
      "[class*='sku-item']",
      "[class*='propItem']",
      "[class*='PropItem']",
      "[class*='saleProp']",
      "[class*='SaleProp']",
      "dl",
      "fieldset"
    ].join(", ");
    const root = fallbackRoot || document;
    const doc = fallbackDoc || document;
    const roots = dynamicCaptureUniqueGroupRoots(queryAllInRoot(root, doc, rootSelectors, "cssSelector"))
      .filter(candidate => candidate && !dynamicCaptureBadGroupRoot(candidate))
      .filter(candidate => dynamicCaptureVisible(candidate))
      .filter(candidate => queryAllInRoot(candidate, candidate.ownerDocument || document, selector, findBy || group.optionFindBy || group.findBy || "cssSelector").length > 0);
    if (!roots.length) return [root];
    const scored = roots
      .map((candidate, index) => ({ candidate, index, score: dynamicCaptureGroupRootScore(candidate, group, name, key), label: dynamicCaptureGroupRootLabel(candidate) }))
      .sort((left, right) => (right.score - left.score) || (left.index - right.index));
    if (scored[0] && scored[0].score > 0) return [scored[0].candidate];
    return [roots[Math.min(Math.max(0, Number(group.__dynamicGroupIndex ?? groupIndex ?? 0)), roots.length - 1)]];
  }
  function dynamicCaptureOptionClickElement(el, root) {
    if (!el) return null;
    const selector = "button,a,[role='button'],[role='option'],[class*='valueItem'],[class*='ValueItem'],[class*='skuValue'],[class*='SkuValue'],[class*='propValue'],[class*='PropValue'],[class*='salePropValue'],[class*='SalePropValue'],[data-value],[data-sku-id],li";
    let candidate = null;
    try { candidate = el.closest ? el.closest(selector) : null; } catch (_) { candidate = null; }
    if (candidate && root && root !== document && root.contains && !root.contains(candidate)) candidate = null;
    if (candidate && candidate !== root && dynamicCaptureLooksLikeValueContainer(candidate)) return candidate;
    return el;
  }
  function dynamicCaptureLooksLikeGroupLabel(el, value, group, name, key) {
    const normalized = dynamicCaptureNormalizeOptionText(value);
    if (!normalized) return true;
    const labels = dynamicCaptureGroupAliases(group, name, key);
    if (labels.includes(normalized)) return true;
    if (["颜色", "颜色分类", "尺码", "尺寸", "规格", "分类", "选择"].map(dynamicCaptureNormalizeOptionText).includes(normalized)) return true;
    const className = dynamicCaptureClassName(el).toLowerCase();
    if (/(corner|badge|tag|label|tip|hint|title)/i.test(className) && String(value || "").trim().length <= 12) return true;
    const labelAncestor = el && el.closest ? el.closest("[class*='label'], [class*='Label'], [class*='title'], [class*='Title']") : null;
    if (labelAncestor && !dynamicCaptureLooksLikeValueContainer(labelAncestor)) return true;
    return ["近期热销", "热销", "推荐", "切换大图模式"].includes(String(value || "").trim());
  }
`
}

func rpaDesignerDynamicCapturePreviewExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  %s
  %s
  const dynamic = cfg.dynamicCapture || {};
  const groups = Array.isArray(dynamic.actionGroups) ? dynamic.actionGroups.filter(group => group && group.enabled !== false) : [];
  const captureFields = Array.isArray(dynamic.captureFields) ? dynamic.captureFields.filter(field => field && field.enabled !== false) : [];
  const maxSamples = Math.max(1, Math.min(8, Number(dynamic.previewSampleLimit || 5)));
  const ctx = rootContext(cfg);
  if (!ctx.root) {
    return { ok: false, error: ctx.error || "当前页面不可访问", pageUrl: location.href, title: document.title || "" };
  }
  function truncate(value, limit) {
    value = String(value == null ? "" : value).replace(/\s+/g, " ").trim();
    return value.length > limit ? value.slice(0, limit) + "..." : value;
  }
  function visible(el) {
    if (!el || !el.getBoundingClientRect) return false;
    const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
    if (style && (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0)) return false;
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }
  function optionDisabledInfo(el, group) {
    if (!el) return { disabled: true, reason: "选项不存在", source: "missing" };
    const disabledSelector = String(group.disabledSelector || "").trim();
    if (disabledSelector) {
      try {
        if ((el.matches && el.matches(disabledSelector)) || (el.closest && el.closest(disabledSelector))) {
          return { disabled: true, reason: "命中不可选选择器", source: "disabled-selector", selector: disabledSelector };
        }
      } catch (_) {}
    }
    if (Boolean(el.disabled)) return { disabled: true, reason: "原生 disabled", source: "native-disabled" };
    if (el.getAttribute("aria-disabled") === "true") return { disabled: true, reason: "aria-disabled=true", source: "aria-disabled" };
    if (el.getAttribute("disabled") != null) return { disabled: true, reason: "disabled 属性", source: "disabled-attribute" };
    const dataDisabled = String(el.getAttribute("data-disabled") || el.getAttribute("data-disable") || el.getAttribute("data-unavailable") || "").toLowerCase();
    if (["true", "1", "disabled", "disable", "unavailable", "soldout", "sold-out", "out-of-stock"].includes(dataDisabled)) {
      return { disabled: true, reason: "data 不可选属性", source: "data-disabled" };
    }
    const dataStock = String(el.getAttribute("data-stock") || el.getAttribute("data-quantity") || "").trim();
    if (dataStock && Number(dataStock) === 0) return { disabled: true, reason: "库存为 0", source: "data-stock" };
    const className = typeof el.className === "string" ? el.className.toLowerCase() : String((el.className && el.className.baseVal) || "").toLowerCase();
    const disabledClass = className.split(/\s+/).filter(Boolean).find(token => /(^|[-_])(disabled?|disable|soldout|sold-out|outofstock|out-of-stock|nostock|no-stock|unavailable|sold)([-_]|$)/i.test(token));
    if (disabledClass) return { disabled: true, reason: "不可选 class: " + disabledClass, source: "class", className: disabledClass };
    const title = String(el.getAttribute("title") || el.getAttribute("aria-label") || "");
    const text = (title || textOf(el, Boolean(cfg.useTextContent))).replace(/\s+/g, " ").trim();
    const patternText = String(group.disabledTextPattern || group.disabledTextRegex || "(售罄|缺货|无货|不可选|不可购买|已抢光|卖光|下架|out\\s*of\\s*stock|sold\\s*out|unavailable)").trim();
    if (patternText) {
      try {
        if (new RegExp(patternText, "i").test(text)) return { disabled: true, reason: "不可选文本: " + text.slice(0, 40), source: "text-pattern" };
      } catch (_) {}
    }
    try {
      const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
      if (style && style.pointerEvents === "none") return { disabled: true, reason: "pointer-events:none", source: "style" };
    } catch (_) {}
    return { disabled: false, reason: "", source: "" };
  }
  function optionValue(el, group) {
    const attr = String(group.valueAttribute || group.attributeName || "").trim();
    if (attr) return String(el.getAttribute(attr) || "").trim();
    const title = String(el.getAttribute("title") || el.getAttribute("aria-label") || "").trim();
    return truncate(title || textOf(el, Boolean(cfg.useTextContent)), 120);
  }
  function groupRoots(group, optionSelector, optionFindBy, index) {
    const rootSelector = String(group.groupSelector || "").trim();
    if (!rootSelector) {
      const roots = dynamicCaptureInferredGroupRoots(group, optionSelector, optionFindBy, ctx.root, ctx.doc, index);
      return { roots, error: "", selector: "", findBy: optionFindBy || group.optionFindBy || group.findBy || "cssSelector", inferred: true, labels: roots.map(root => dynamicCaptureGroupRootLabel(root)) };
    }
    const rootFindBy = String(group.groupFindBy || group.findBy || "cssSelector");
    const roots = queryAllInRoot(ctx.root, ctx.doc, rootSelector, rootFindBy);
    return { roots, error: "", selector: rootSelector, findBy: rootFindBy, inferred: false, labels: roots.map(root => dynamicCaptureGroupRootLabel(root)) };
  }
  function scanGroup(group, index) {
    const name = String(group.name || group.key || ("规格组 " + (index + 1))).trim();
    const key = String(group.key || group.dataColumn || group.name || ("option" + (index + 1))).trim();
    const selector = String(group.optionSelector || group.selector || "").trim();
    const findBy = String(group.optionFindBy || group.findBy || "cssSelector");
    if (!selector) {
      return { name, key, selector, findBy, rootCount: 0, optionCount: 0, visibleCount: 0, disabledCount: 0, samples: [], sampleValues: [], missing: true, warning: "未配置选项选择器" };
    }
    const rootResult = groupRoots(group, selector, findBy, index);
    const options = [];
    rootResult.roots.forEach((root, rootIndex) => {
      const doc = root && root.ownerDocument ? root.ownerDocument : document;
      queryAllInRoot(root, doc, selector, findBy).forEach((el, optionIndex) => {
        const value = optionValue(el, group);
        if (dynamicCaptureLooksLikeGroupLabel(el, value, group, name, key)) return;
        const clickEl = dynamicCaptureOptionClickElement(el, root) || el;
        const isVisible = visible(el);
        const disabledInfo = optionDisabledInfo(clickEl, group);
        options.push({
          value,
          text: truncate(textOf(el, Boolean(cfg.useTextContent)), 120),
          visible: isVisible,
          disabled: disabledInfo.disabled,
          disabledReason: disabledInfo.reason,
          disabledSource: disabledInfo.source,
          selector: elementCssSelector(clickEl),
          displaySelector: elementCssSelector(el),
          xpath: elementXPath(el),
          rootIndex,
          optionIndex,
          rootLabel: rootResult.labels[rootIndex] || "",
          rootSelector: root && root.nodeType === 1 ? elementCssSelector(root) : ""
        });
      });
    });
    const effectiveOptions = group.includeHidden === true ? options : options.filter(option => option.visible);
    const usableOptions = effectiveOptions.filter(option => !option.disabled);
    const sampleValues = Array.from(new Set(usableOptions.map(option => option.value).filter(Boolean))).slice(0, maxSamples);
    return {
      name,
      key,
      selector,
      findBy,
      groupSelector: rootResult.selector || "",
      groupFindBy: rootResult.findBy || "",
      inferredGroup: Boolean(rootResult.inferred),
      rootLabels: rootResult.labels || [],
      rootCount: rootResult.roots.length,
      optionCount: options.length,
      effectiveCount: effectiveOptions.length,
      visibleCount: options.filter(option => option.visible).length,
      disabledCount: effectiveOptions.filter(option => option.disabled).length,
      usableCount: usableOptions.length,
      samples: usableOptions.slice(0, maxSamples),
      sampleValues,
      missing: usableOptions.length === 0,
      warning: usableOptions.length === 0 ? "当前页面没有可用规格选项" : ""
    };
  }
  function fieldPreviewValue(field, target) {
    const source = String(field.source || field.type || "text");
    const attributeMode = source === "attribute" || source === "element" || source === "html";
    if (!attributeMode) return truncate(textOf(target, Boolean(cfg.useTextContent)), 160);
    const valueTypes = fieldAttributeValueTypes(field, source);
    const values = valueTypes.map(valueType => {
      const targets = attributeTargetsForValue([target], field, valueType, false);
      const value = targets.length ? fieldAttributeValue(targets[0], field, valueType) : "";
      return typeof value === "object" ? truncate(JSON.stringify(value), 180) : truncate(value, 180);
    });
    return values.length > 1 ? values : (values[0] || "");
  }
  function scanFieldCandidate(field, candidate, index) {
    let targets = [];
    if (!candidate.selector || candidate.selector === ":scope") {
      targets = ctx.root ? [ctx.root] : [];
    } else {
      targets = queryAllInRoot(ctx.root, ctx.doc, candidate.selector, candidate.findBy || field.findBy || cfg.findBy || "cssSelector");
    }
    const visibleTargets = targets.filter(visible);
    return {
      label: candidate.source === "fallback" ? ("备用 " + (candidate.fallbackIndex + 1)) : "主选择器",
      selector: candidate.selector || ":scope",
      findBy: candidate.findBy || field.findBy || cfg.findBy || "cssSelector",
      source: candidate.source || "primary",
      fallbackIndex: Number(candidate.fallbackIndex ?? -1),
      count: targets.length,
      visibleCount: visibleTargets.length,
      sampleValues: targets.slice(0, 3).map(target => fieldPreviewValue(field, target)),
      sampleSelectors: targets.slice(0, 3).map(target => elementCssSelector(target)),
      order: index
    };
  }
  function scanField(field, index) {
    const name = fieldName(field, index);
    const source = String(field.source || field.type || "text");
    const candidates = fieldSelectorCandidates(field);
    if (!candidates.length) {
      candidates.push({ selector: ":scope", findBy: field.findBy || cfg.findBy || "cssSelector", source: "scope", fallbackIndex: -1 });
    }
    const selectors = candidates.map((candidate, candidateIndex) => scanFieldCandidate(field, candidate, candidateIndex));
    const chosen = selectors.find(item => item.count > 0) || null;
    return {
      name,
      source,
      required: Boolean(field.required),
      multiple: Boolean(field.multiple || field.elementMultiple),
      selectors,
      chosenSelector: chosen ? chosen.selector : "",
      chosenFindBy: chosen ? chosen.findBy : "",
      chosenSource: chosen ? chosen.source : "",
      targetCount: chosen ? chosen.count : 0,
      sampleValues: chosen ? chosen.sampleValues : [],
      missing: Boolean(field.required) && !chosen,
      warning: Boolean(field.required) && !chosen ? "必填字段当前没有命中" : ""
    };
  }
  function scanWaitTarget() {
    const mode = String(dynamic.waitForChangeMode || "text-change").trim();
    const selector = String(dynamic.waitForChangeSelector || "").trim();
    const findBy = String(dynamic.waitForChangeFindBy || "cssSelector");
    const needsSelector = mode !== "url-change" && mode !== "delay" && mode !== "fixed-delay";
    if (!needsSelector) return { mode, needsSelector, selector: "", findBy, count: 0, sampleValues: [], ok: true };
    if (!selector) return { mode, needsSelector, selector, findBy, count: 0, sampleValues: [], ok: false, warning: "当前等待变化方式需要 selector" };
    const targets = queryAllInRoot(ctx.root, ctx.doc, selector, findBy);
    return {
      mode,
      needsSelector,
      selector,
      findBy,
      count: targets.length,
      sampleValues: targets.slice(0, 3).map(target => truncate(textOf(target, Boolean(cfg.useTextContent)), 160)),
      ok: targets.length > 0,
      warning: targets.length > 0 ? "" : "变化检测选择器当前没有命中"
    };
  }
  const groupScans = groups.map(scanGroup);
  const fieldScans = captureFields.map(scanField);
  const waitTarget = scanWaitTarget();
  const warnings = [];
  groupScans.filter(group => group.missing).forEach(group => warnings.push("规格组「" + group.name + "」没有可用选项。"));
  fieldScans.filter(field => field.missing).forEach(field => warnings.push("必填字段「" + field.name + "」当前没有命中。"));
  if (waitTarget.warning) warnings.push(waitTarget.warning);
  const usableGroupCounts = groupScans.map(group => Math.max(0, Number(group.usableCount || 0)));
  const estimatedCombinations = usableGroupCounts.length ? usableGroupCounts.reduce((total, count) => total * count, 1) : 1;
  return {
    ok: true,
    captureMode: "dynamic-preview",
    pageUrl: location.href,
    title: document.title || "",
    scannedAt: new Date().toISOString(),
    groups: groupScans,
    fields: fieldScans,
    waitTarget,
    summary: {
      groupCount: groupScans.length,
      fieldCount: fieldScans.length,
      usableGroupCounts,
      estimatedCombinations,
      missingGroups: groupScans.filter(group => group.missing).length,
      missingRequiredFields: fieldScans.filter(field => field.missing).length,
      waitTargetOk: Boolean(waitTarget.ok)
    },
    warnings
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript(), rpaDesignerContentCaptureHelpersScript(), rpaDesignerDynamicCaptureGroupHelpersScript())
}

func rpaDesignerDetailFieldsExpression(config map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const cfg = %s;
  %s
  %s
  const fields = Array.isArray(cfg.detailFields) && cfg.detailFields.length ? cfg.detailFields : (Array.isArray(cfg.fields) ? cfg.fields : []);
  if (!fields.length) return { ok: false, error: "缺少详情字段配置" };
  const defaultTimeoutMs = Math.max(0, Number(cfg.detailFieldWaitTimeoutMs || cfg.waitSelectorTimeout || 5000));
  const optionalTimeoutMs = Math.max(0, Number(cfg.optionalDetailFieldWaitTimeoutMs ?? 1500));
  const capOptionalWait = cfg.capOptionalDetailFieldWait !== false;
  const failOnMissingRequired = cfg.failOnMissingRequired !== false;
  function wait(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
  function valueEmpty(value) {
    return Array.isArray(value) ? value.length === 0 : String(value == null ? "" : value).trim() === "";
  }
  function shouldWaitField(field) {
    if (field && Object.prototype.hasOwnProperty.call(field, "waitForSelector")) return Boolean(field.waitForSelector);
    if (field && Object.prototype.hasOwnProperty.call(field, "waitForField")) return Boolean(field.waitForField);
    if (cfg.waitForDetailFields === false) return false;
    if (cfg.waitForDetailFields === true || cfg.waitForSelector === true) return true;
    return Boolean(field && field.required);
  }
  function fieldTimeout(field) {
    const raw = Number(field && (field.waitTimeoutMs || field.waitSelectorTimeout || field.timeoutMs || field.timeout));
    let timeout = Number.isFinite(raw) && raw > 0 ? raw : (defaultTimeoutMs > 0 ? defaultTimeoutMs : 5000);
    if (capOptionalWait && !(field && field.required) && optionalTimeoutMs > 0) timeout = Math.min(timeout, optionalTimeoutMs);
    return timeout;
  }
  async function readFieldWithWait(field, index, root) {
    const name = fieldName(field, index);
    const waitForSelector = shouldWaitField(field || {});
    const timeoutMs = fieldTimeout(field || {});
    const started = Date.now();
    let value = "";
    let selectorMeta = {};
    let attempts = 0;
    while (true) {
      attempts += 1;
      value = readFieldValue(field, root);
      selectorMeta = field.__lastFieldSelectorMetadata || {};
      if (!valueEmpty(value) || !waitForSelector) break;
      if (Date.now() - started >= timeoutMs) break;
      await wait(Math.min(180, Math.max(60, Math.floor(timeoutMs / 20) || 120)));
    }
    const empty = valueEmpty(value);
    const waitedMs = Date.now() - started;
    return {
      name,
      value,
      empty,
      missing: empty && Boolean(field.required),
      timedOut: waitForSelector && empty && waitedMs >= timeoutMs,
      waitedMs,
      waitForSelector,
      waitTimeoutMs: timeoutMs,
      attempts,
      targetCount: Number(selectorMeta.targetCount || 0),
      selectorMeta
    };
  }
  async function readDetailFieldsWithWait(fields, root) {
    const details = {};
    const summaries = [];
    const missingFields = [];
    const timedOutFields = [];
    for (let index = 0; index < fields.length; index += 1) {
      const field = fields[index];
      if (!field || field.enabled === false) continue;
      const result = await readFieldWithWait(field, index, root);
      details[result.name] = result.value;
      if (result.missing) missingFields.push(result.name);
      if (result.timedOut) timedOutFields.push(result.name);
      summaries.push({
        name: result.name,
        selector: field.selector || field.relativeSelector || "",
        findBy: field.findBy || cfg.findBy || "cssSelector",
        matchedSelector: (result.selectorMeta && result.selectorMeta.selector) || "",
        matchedFindBy: (result.selectorMeta && result.selectorMeta.findBy) || "",
        fallbackUsed: Boolean(result.selectorMeta && result.selectorMeta.fallbackUsed),
        fallbackIndex: result.selectorMeta ? result.selectorMeta.fallbackIndex : -1,
        source: field.source || field.type || "text",
        attributeName: field.attributeName || field.attribute || "",
        elementValue: field.elementValue || field.valueType || "",
        elementValues: Array.isArray(field.elementValues) ? field.elementValues : [],
        multiple: Boolean(field.multiple || field.elementMultiple),
        required: Boolean(field.required),
        missing: result.missing,
        timedOut: result.timedOut,
        waitedMs: result.waitedMs,
        waitForSelector: result.waitForSelector,
        waitTimeoutMs: result.waitTimeoutMs,
        attempts: result.attempts,
        targetCount: result.targetCount
      });
    }
    return { details, summaries, missingFields, timedOutFields };
  }
  const result = await readDetailFieldsWithWait(fields, document);
  if (failOnMissingRequired && result.missingFields.length) {
    return {
      ok: false,
      error: "详情字段缺少必填项: " + result.missingFields.join(", "),
      captureMode: "detail-fields",
      details: result.details,
      fields: result.summaries,
      missingFields: result.missingFields,
      timedOutFields: result.timedOutFields,
      url: location.href,
      title: document.title || ""
    };
  }
  return {
    ok: true,
    captureMode: "detail-fields",
    details: result.details,
    fields: result.summaries,
    missingFields: result.missingFields,
    timedOutFields: result.timedOutFields,
    count: Object.keys(result.details).length,
    url: location.href,
    title: document.title || ""
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript(), rpaDesignerContentCaptureHelpersScript())
}

func rpaDesignerDynamicCaptureExpression(config map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const cfg = %s;
  %s
  %s
  %s
  const dynamic = cfg.dynamicCapture || {};
  const groups = Array.isArray(dynamic.actionGroups) ? dynamic.actionGroups.filter(group => group && group.enabled !== false) : [];
  const captureFields = Array.isArray(dynamic.captureFields) ? dynamic.captureFields.filter(Boolean) : [];
  const waitAfterActionMs = Math.max(0, Number(dynamic.waitAfterActionMs ?? cfg.waitAfterActionMs ?? 500));
  const betweenOptionWaitMs = Math.max(0, Number(dynamic.betweenOptionWaitMs ?? Math.min(200, waitAfterActionMs)));
  const waitForChangeSelector = String(dynamic.waitForChangeSelector || "").trim();
  const waitForChangeMode = String(dynamic.waitForChangeMode || "text-change").trim();
  const waitForChangeFindBy = String(dynamic.waitForChangeFindBy || "cssSelector");
  const waitForChangeAttribute = String(dynamic.waitForChangeAttribute || dynamic.waitForChangeAttr || dynamic.attributeName || "").trim();
  const waitForChangeTimeoutMs = Math.max(0, Number(dynamic.waitForChangeTimeoutMs || 3000));
  const adaptiveChangeWait = dynamic.adaptiveChangeWait !== false;
  const adaptiveChangeWaitAfterTimeouts = Math.max(1, Number(dynamic.adaptiveChangeWaitAfterTimeouts || 2));
  const adaptiveChangeTimeoutMs = Math.max(80, Number(dynamic.adaptiveChangeTimeoutMs || Math.min(650, waitForChangeTimeoutMs || 650)));
  const maxCombinations = Math.max(1, Number(dynamic.maxCombinations || cfg.maxCombinations || 200));
  const runtimeBudgetMs = Math.max(3000, Number(dynamic.runtimeBudgetMs || cfg.dynamicRuntimeBudgetMs || 45000));
  const executionStartedAt = Date.now();
  function elapsedMs() {
    return Date.now() - executionStartedAt;
  }
  function budgetReached(nextStepMs) {
    return elapsedMs() + Math.max(0, Number(nextStepMs || 0)) >= runtimeBudgetMs;
  }
  function wait(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
  function visible(el) {
    if (!el || !el.getBoundingClientRect) return false;
    const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
    if (style && (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0)) return false;
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }
  function pageGuard() {
    const href = String(location.href || "");
    const title = String(document.title || "");
    const body = String(document.body && document.body.innerText || "").replace(/\s+/g, " ").slice(0, 1000);
    const urlBlocked = /(login_jump|_____tmd_____|punish|captcha|verify|login\/jump|sec\/|security)/i.test(href);
    const textBlocked = /(安全验证|登录验证|验证码|滑块验证|人机验证|访问受限|请完成验证|请先登录|登录后查看)/.test(title + " " + body);
    if (!urlBlocked && !textBlocked) return { blocked: false, url: href, title };
    return { blocked: true, reason: urlBlocked ? "命中验证/登录跳转 URL" : "命中验证/登录页面文本", url: href, title, sampleText: body.slice(0, 180) };
  }
  const guard = pageGuard();
  if (guard.blocked) {
    const warning = "详情页处于登录/验证/风控跳转状态，已跳过本次联动规格采集";
    return { ok: true, captureMode: "dynamic", skipped: true, count: 0, rows: [], skus: [], optionGroups: [], combinationCount: 0, comboLogs: [], missingGroups: [], warnings: [warning], warning, pageGuard: guard, url: location.href, title: document.title || "" };
  }
  function optionDisabledInfo(el, group) {
    if (!el) return { disabled: true, reason: "选项不存在", source: "missing" };
    const disabledSelector = String(group.disabledSelector || "").trim();
    if (disabledSelector) {
      try {
        if ((el.matches && el.matches(disabledSelector)) || (el.closest && el.closest(disabledSelector))) {
          return { disabled: true, reason: "命中不可选选择器", source: "disabled-selector", selector: disabledSelector };
        }
      } catch (_) {}
    }
    if (Boolean(el.disabled)) return { disabled: true, reason: "原生 disabled", source: "native-disabled" };
    if (el.getAttribute("aria-disabled") === "true") return { disabled: true, reason: "aria-disabled=true", source: "aria-disabled" };
    if (el.getAttribute("disabled") != null) return { disabled: true, reason: "disabled 属性", source: "disabled-attribute" };
    const dataDisabled = String(el.getAttribute("data-disabled") || el.getAttribute("data-disable") || el.getAttribute("data-unavailable") || "").toLowerCase();
    if (["true", "1", "disabled", "disable", "unavailable", "soldout", "sold-out", "out-of-stock"].includes(dataDisabled)) {
      return { disabled: true, reason: "data 不可选属性", source: "data-disabled" };
    }
    const dataStock = String(el.getAttribute("data-stock") || el.getAttribute("data-quantity") || "").trim();
    if (dataStock && Number(dataStock) === 0) return { disabled: true, reason: "库存为 0", source: "data-stock" };
    const className = String(el.className || "").toLowerCase();
    const classTokens = className.split(/\s+/).filter(Boolean);
    const disabledClass = classTokens.find(token => /(^|[-_])(disabled?|disable|soldout|sold-out|outofstock|out-of-stock|nostock|no-stock|unavailable|sold)([-_]|$)/i.test(token));
    if (disabledClass) return { disabled: true, reason: "不可选 class: " + disabledClass, source: "class", className: disabledClass };
    const title = String(el.getAttribute("title") || el.getAttribute("aria-label") || "");
    const text = (title || textOf(el, Boolean(cfg.useTextContent))).replace(/\s+/g, " ").trim();
    const defaultTextPattern = "(售罄|缺货|无货|不可选|不可购买|已抢光|卖光|下架|out\\s*of\\s*stock|sold\\s*out|unavailable)";
    const patternText = String(group.disabledTextPattern || group.disabledTextRegex || defaultTextPattern).trim();
    if (patternText) {
      try {
        if (new RegExp(patternText, "i").test(text)) return { disabled: true, reason: "不可选文本: " + text.slice(0, 40), source: "text-pattern" };
      } catch (_) {}
    }
    try {
      const style = window.getComputedStyle ? window.getComputedStyle(el) : null;
      if (style && style.pointerEvents === "none") return { disabled: true, reason: "pointer-events:none", source: "style" };
    } catch (_) {}
    return { disabled: false, reason: "", source: "" };
  }
  function optionDisabled(el, group) {
    return optionDisabledInfo(el, group).disabled;
  }
  function optionValue(el, group) {
    const attr = String(group.valueAttribute || group.attributeName || "").trim();
    if (attr) return String(el.getAttribute(attr) || "").trim();
    const title = String(el.getAttribute("title") || el.getAttribute("aria-label") || "").trim();
    return title || textOf(el, Boolean(cfg.useTextContent));
  }
  function groupRoots(group) {
    const selector = String(group.groupSelector || "").trim();
    if (!selector) return inferredGroupRoots(group);
    const rootCfg = Object.assign({}, cfg, { selector, findBy: group.groupFindBy || group.findBy || "cssSelector" });
    const roots = queryAllInRoot(document, document, selector, rootCfg.findBy);
    return roots.length ? roots : [document];
  }
  function normalizedOptionText(value) {
    return dynamicCaptureNormalizeOptionText(value);
  }
  function inferredGroupRoots(group) {
    const selector = String(group.optionSelector || group.selector || "").trim();
    if (!selector) return [document];
    return dynamicCaptureInferredGroupRoots(group, selector, group.optionFindBy || group.findBy || "cssSelector", document, document, group.__dynamicGroupIndex || 0);
  }
  function looksLikeGroupLabel(el, value, group, name, key) {
    return dynamicCaptureLooksLikeGroupLabel(el, value, group, name, key);
  }
  function optionRecordsForGroup(group, groupIndex) {
    group.__dynamicGroupIndex = groupIndex;
    const name = String(group.name || group.key || ("规格" + (groupIndex + 1))).trim();
    const key = String(group.key || group.dataColumn || group.name || ("option" + (groupIndex + 1))).trim();
    const selector = String(group.optionSelector || group.selector || "").trim();
    if (!selector) return { name, key, options: [], selector };
    const findBy = String(group.optionFindBy || group.findBy || "cssSelector");
    const options = [];
    const roots = groupRoots(group);
    roots.forEach((root, rootIndex) => {
      const doc = root && root.ownerDocument ? root.ownerDocument : document;
      const found = queryAllInRoot(root, doc, selector, findBy);
      found.forEach((el, optionIndex) => {
        if (group.includeHidden !== true && !visible(el)) return;
        const clickEl = dynamicCaptureOptionClickElement(el, root) || el;
        const disabledInfo = optionDisabledInfo(clickEl, group);
        const disabledInitial = disabledInfo.disabled;
        const value = optionValue(el, group);
        if (!value && group.keepEmptyOption !== true) return;
        if (looksLikeGroupLabel(el, value, group, name, key)) return;
        options.push({
          groupName: name,
          groupKey: key,
          groupIndex: groupIndex + 1,
          rootIndex,
          optionIndex,
          text: value,
          value,
          selector: elementCssSelector(clickEl),
          displaySelector: elementCssSelector(el),
          optionSelector: selector,
          findBy,
          rootSelector: root && root.nodeType === 1 ? elementCssSelector(root) : "",
          rootLabel: dynamicCaptureGroupRootLabel(root),
          valueAttribute: String(group.valueAttribute || group.attributeName || ""),
          disabledSelector: String(group.disabledSelector || ""),
          disabledTextPattern: String(group.disabledTextPattern || group.disabledTextRegex || ""),
          disabledInitial,
          disabledReason: disabledInfo.reason,
          disabledSource: disabledInfo.source
        });
      });
    });
    const seen = new Set();
    return {
      name,
      key,
      selector,
      options: options.filter(option => {
        const signature = option.groupKey + "|" + option.value + "|" + option.rootSelector;
        if (seen.has(signature)) return false;
        seen.add(signature);
        return true;
      })
    };
  }
  function cartesian(optionGroups) {
    if (!optionGroups.length) return [[]];
    let combos = [[]];
    optionGroups.forEach(group => {
      const next = [];
      combos.forEach(combo => {
        group.options.forEach(option => next.push(combo.concat([option])));
      });
      combos = next;
    });
    return combos.slice(0, maxCombinations);
  }
  function freshOption(option) {
    if (option.selector) {
      const exact = queryOneInRoot(document, document, option.selector, "cssSelector");
      if (exact) return exact;
    }
    const root = option.rootSelector ? queryOneInRoot(document, document, option.rootSelector, "cssSelector") : null;
    const queryRoot = root || document;
    const doc = queryRoot && queryRoot.ownerDocument ? queryRoot.ownerDocument : document;
    const all = queryAllInRoot(queryRoot, doc, option.optionSelector, option.findBy || "cssSelector")
      .filter(el => !dynamicCaptureLooksLikeGroupLabel(el, optionValue(el, { valueAttribute: option.valueAttribute || "" }), option, option.groupName, option.groupKey));
    const sameText = all.find(el => optionValue(el, { valueAttribute: option.valueAttribute || "" }) === option.value);
    if (sameText) return dynamicCaptureOptionClickElement(sameText, queryRoot) || sameText;
    const fallback = all[option.optionIndex] || null;
    return fallback ? (dynamicCaptureOptionClickElement(fallback, queryRoot) || fallback) : null;
  }
  async function clickOption(option) {
    const el = freshOption(option);
    if (!el) return { ok: false, option, disabled: true, error: "选项不存在" };
    const disabledInfo = optionDisabledInfo(el, option);
    if (disabledInfo.disabled) return { ok: false, option, disabled: true, error: disabledInfo.reason || "选项不可选", disabledReason: disabledInfo.reason, disabledSource: disabledInfo.source };
    try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
    const clickResult = rpaDesignerRealisticClick(el);
    if (!clickResult.ok) return { ok: false, option, error: clickResult.error || "点击规格选项失败", click: clickResult };
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    return { ok: true, option, click: { method: clickResult.method, point: clickResult.point } };
  }
  function waitTargetElement() {
    if (!waitForChangeSelector) return null;
    return queryOneInRoot(document, document, waitForChangeSelector, waitForChangeFindBy);
  }
  function changeSnapshot() {
    if (waitForChangeMode === "url-change") {
      return { exists: true, value: location.href, url: location.href };
    }
    const el = waitTargetElement();
    const exists = Boolean(el);
    if (waitForChangeMode === "selector-appear" || waitForChangeMode === "selector-disappear") {
      return { exists, visible: exists ? visible(el) : false, value: exists ? "1" : "0" };
    }
    if (!el) return { exists: false, value: "" };
    if (waitForChangeMode === "attribute-change") {
      const value = waitForChangeAttribute ? String(el.getAttribute(waitForChangeAttribute) || "") : textOf(el, Boolean(cfg.useTextContent));
      return { exists: true, value, attribute: waitForChangeAttribute };
    }
    return { exists: true, value: textOf(el, Boolean(cfg.useTextContent)) };
  }
  function waitSatisfied(before, next) {
    if (waitForChangeMode === "selector-appear") return Boolean(next.exists);
    if (waitForChangeMode === "selector-disappear") return !next.exists;
    return String(next.value || "") !== String(before && before.value || "");
  }
  function waitRequiresSelector() {
    return waitForChangeMode !== "url-change" && waitForChangeMode !== "delay" && waitForChangeMode !== "fixed-delay";
  }
  function effectiveChangeTimeoutMs(consecutiveTimeouts) {
    if (!adaptiveChangeWait || waitForChangeTimeoutMs <= 0) return waitForChangeTimeoutMs;
    if (consecutiveTimeouts < adaptiveChangeWaitAfterTimeouts) return waitForChangeTimeoutMs;
    return Math.min(waitForChangeTimeoutMs, adaptiveChangeTimeoutMs);
  }
  async function waitForChange(beforeSnapshot, effectiveTimeoutMs) {
    if (waitForChangeMode === "delay" || waitForChangeMode === "fixed-delay" || (waitRequiresSelector() && !waitForChangeSelector)) {
      await wait(waitAfterActionMs);
      return { changed: false, skipped: true, mode: waitForChangeMode, before: beforeSnapshot, after: changeSnapshot(), timeoutMs: effectiveTimeoutMs };
    }
    const started = Date.now();
    while (Date.now() - started < effectiveTimeoutMs) {
      await wait(Math.min(160, Math.max(60, waitAfterActionMs || 120)));
      const next = changeSnapshot();
      if (waitSatisfied(beforeSnapshot, next)) return { changed: true, mode: waitForChangeMode, before: beforeSnapshot, after: next, timeoutMs: effectiveTimeoutMs, adaptive: effectiveTimeoutMs < waitForChangeTimeoutMs };
    }
    return { changed: false, mode: waitForChangeMode, before: beforeSnapshot, after: changeSnapshot(), timedOut: true, timeoutMs: effectiveTimeoutMs, adaptive: effectiveTimeoutMs < waitForChangeTimeoutMs };
  }
  const optionGroups = groups.map(optionRecordsForGroup).filter(group => group.options.length > 0 || group.optional !== true);
  const missingGroups = groups.map(optionRecordsForGroup).filter(group => group.options.length === 0).map(group => group.name);
  if (groups.length > 0 && optionGroups.some(group => group.options.length === 0)) {
    return { ok: false, error: "联动规格组没有可用选项", missingGroups, optionGroups };
  }
  const combos = cartesian(optionGroups);
  const rows = [];
  const comboLogs = [];
  let budgetExhausted = false;
  let consecutiveChangeTimeouts = 0;
  for (let index = 0; index < combos.length; index += 1) {
    const changeTimeoutMs = effectiveChangeTimeoutMs(consecutiveChangeTimeouts);
    const nextStepBudgetMs = waitAfterActionMs + betweenOptionWaitMs * Math.max(0, combos[index].length - 1) + changeTimeoutMs + 800;
    if (budgetReached(nextStepBudgetMs)) {
      budgetExhausted = true;
      break;
    }
    const combo = combos[index];
    const beforeSnapshot = changeSnapshot();
    const actions = [];
    for (let optionIndex = 0; optionIndex < combo.length; optionIndex += 1) {
      const option = combo[optionIndex];
      const action = await clickOption(option);
      actions.push(action);
      if (!action.ok) break;
      const actionWaitMs = optionIndex >= combo.length - 1 ? waitAfterActionMs : betweenOptionWaitMs;
      if (actionWaitMs > 0) await wait(actionWaitMs);
    }
    const failed = actions.find(action => !action.ok);
    const disabledAction = actions.find(action => action && action.disabled);
    const waitResult = failed ? { skipped: true, mode: waitForChangeMode, before: beforeSnapshot, after: changeSnapshot(), timeoutMs: changeTimeoutMs } : await waitForChange(beforeSnapshot, changeTimeoutMs);
    if (waitResult && waitResult.timedOut) consecutiveChangeTimeouts += 1;
    else if (waitResult && !waitResult.skipped) consecutiveChangeTimeouts = 0;
    const fieldResult = failed ? { details: {}, summaries: [], missingFields: [] } : readFields(captureFields, document);
    const row = Object.assign({}, fieldResult.details);
    combo.forEach(option => { row[option.groupKey] = option.value; });
    row.__combinationIndex = index + 1;
    row.__combination = combo.map(option => ({ groupName: option.groupName, groupKey: option.groupKey, value: option.value, selector: option.selector }));
    if (Array.isArray(fieldResult.missingFields) && fieldResult.missingFields.length) row.__missingFields = fieldResult.missingFields;
    row.disabled = Boolean(disabledAction);
    if (disabledAction) row.__disabledReason = disabledAction.error || "选项不可选";
    if (failed) row.__actionError = failed.error;
    rows.push(row);
    comboLogs.push({ index: index + 1, actions, wait: waitResult, fields: fieldResult.summaries, missingFields: fieldResult.missingFields, disabled: Boolean(disabledAction) });
  }
  const disabledCount = rows.filter(row => row && row.disabled === true).length;
  const missingRequiredFields = Array.from(new Set(comboLogs.flatMap(log => Array.isArray(log.missingFields) ? log.missingFields : [])));
  const warnings = [];
  if (budgetExhausted) warnings.push("联动规格采集达到运行预算，已返回已采集组合；请缩小规格 selector、设置 groupSelector 或降低最大组合数");
  if (combos.length >= maxCombinations) warnings.push("联动规格组合达到最大组合数限制，结果已截断");
  return {
    ok: true,
    captureMode: "dynamic",
    count: rows.length,
    rows,
    skus: rows,
    adaptiveChangeWait,
    adaptiveChangeTimeoutMs,
    disabledCount,
    missingRequiredFields,
    optionGroups,
    combinationCount: combos.length,
    comboLogs,
    missingGroups,
    partial: budgetExhausted,
    timedOut: budgetExhausted,
    elapsedMs: elapsedMs(),
    runtimeBudgetMs,
    warnings,
    warning: warnings[0] || "",
    url: location.href,
    title: document.title || ""
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript(), rpaDesignerContentCaptureHelpersScript(), rpaDesignerDynamicCaptureGroupHelpersScript())
}

func rpaDesignerListCaptureExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const capture = cfg.listCapture || {};
  const fields = Array.isArray(capture.fields) ? capture.fields.filter(Boolean) : [];
  const requestedItemSelector = String(capture.itemSelector || cfg.selector || "").trim();
  let itemSelector = requestedItemSelector;
  const itemFindBy = capture.itemFindBy || cfg.findBy || "cssSelector";
  if (!fields.length) return { ok: false, error: "缺少采集字段", selector: itemSelector };
  function isPlaceholderItemSelector(selector) {
    const value = String(selector || "").trim().toLowerCase().replace(/\s+/g, " ");
    return !value || value === ".rpa-list-item" || value === ".element" || value === "html" || value === "body" || value.includes(".rpa-list-item");
  }
  function ecommerceListItemSelector() {
    return [
      "[data-item-id]",
      "[data-nid]",
      "[data-goods-id]",
      ".tbpc-col",
      ".tb-pick-content-item",
      "[class*='item-card']",
      "[class*='goods-card']",
      "[class*='product-card']",
      "li[class*='item']",
      "article"
    ].join(", ");
  }
  function usefulContainer(el) {
    if (!el || el === document.body || el === document.documentElement) return false;
    const text = textOf(el, Boolean(cfg.useTextContent));
    if (!text) return false;
    const rect = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
    return !rect || (rect.width > 0 && rect.height > 0);
  }
  function inferItemFromTarget(target) {
    if (!target) return null;
    const selectors = [
      "[data-item-id]",
      "[data-nid]",
      "[data-goods-id]",
      "li",
      "article",
      ".tbpc-col",
      ".tb-pick-content-item",
      "[class*='item-card']",
      "[class*='goods-card']",
      "[class*='product-card']",
      "[class*='item']",
      "[class*='goods']",
      "[class*='product']",
      "[class*='card']"
    ];
    for (const selector of selectors) {
      try {
        const found = target.closest && target.closest(selector);
        if (found && usefulContainer(found)) return found;
      } catch (_) {}
    }
    let current = target.parentElement;
    let best = target;
    let depth = 0;
    const targetText = textOf(target, Boolean(cfg.useTextContent));
    while (current && current !== document.body && current !== document.documentElement && depth < 5) {
      if (usefulContainer(current)) {
        const currentText = textOf(current, Boolean(cfg.useTextContent));
        if (!targetText || currentText.length >= targetText.length) best = current;
      }
      current = current.parentElement;
      depth += 1;
    }
    return best || target;
  }
  function uniqueElements(elements) {
    const out = [];
    const seen = new Set();
    elements.forEach(el => {
      if (!el || seen.has(el)) return;
      seen.add(el);
      out.push(el);
    });
    return out;
  }
  function collectItems() {
    const placeholder = isPlaceholderItemSelector(itemSelector);
    if (!placeholder) {
      const found = findAll(Object.assign({}, cfg, { selector: itemSelector, findBy: itemFindBy }));
      if (found.length) return { items: found, selector: itemSelector, mode: "configured" };
    }
    const fallbackSelector = String(capture.fallbackItemSelector || cfg.fallbackItemSelector || ecommerceListItemSelector()).trim();
    if (fallbackSelector) {
      const found = findAll(Object.assign({}, cfg, { selector: fallbackSelector, findBy: "cssSelector" })).filter(usefulContainer);
      if (found.length) return { items: found, selector: fallbackSelector, mode: placeholder ? "ecommerce-fallback" : "fallback" };
    }
    const inferred = [];
    fields.forEach(field => {
      const selector = String(field.relativeSelector || field.selector || "").trim();
      if (!selector || selector === ":scope") return;
      const findBy = String(field.findBy || "cssSelector");
      queryAllInRoot(document, document, selector, findBy).forEach(target => inferred.push(inferItemFromTarget(target)));
    });
    const items = uniqueElements(inferred).filter(usefulContainer);
    return { items, selector: itemSelector, mode: items.length ? "field-inferred" : "not-found" };
  }
  const itemResult = collectItems();
  const items = itemResult.items;
  itemSelector = itemResult.selector || itemSelector;
  if (!items.length) return { ok: false, error: "未找到列表项", selector: itemSelector, requestedItemSelector, itemSelectorMode: itemResult.mode };
  function queryFieldsInItem(item, field, rowIndex, multiple) {
    const relativeSelector = String(field.relativeSelector || "").trim();
    const selector = String(field.selector || "").trim();
    const findBy = String(field.findBy || "cssSelector");
    const doc = item.ownerDocument || document;
    if (relativeSelector && relativeSelector !== ":scope") {
      const found = multiple
        ? queryAllInRoot(item, doc, relativeSelector, findBy)
        : [queryOneInRoot(item, doc, relativeSelector, findBy)].filter(Boolean);
      if (found.length) return found;
    }
    if (relativeSelector === ":scope") return [item];
    if (selector) {
      const inside = multiple
        ? queryAllInRoot(item, doc, selector, findBy)
        : [queryOneInRoot(item, doc, selector, findBy)].filter(Boolean);
      if (inside.length) return inside;
      const all = queryAllInRoot(doc, doc, selector, findBy);
      if (all[rowIndex]) return [all[rowIndex]];
    }
    return [];
  }
  function cssEscape(value) {
    return String(value || "").replace(/[^a-zA-Z0-9_-]/g, char => "\\" + char);
  }
  function elementCssSelector(el) {
    if (!el || !el.tagName) return "";
    if (el.id) return "#" + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && parts.length < 5) {
      let part = String(node.tagName || "").toLowerCase();
      const className = String(node.className || "").trim();
      if (className) part += "." + className.split(/\s+/).slice(0, 3).map(cssEscape).join(".");
      const parent = node.parentElement;
      if (parent) {
        const siblings = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (siblings.length > 1) part += ":nth-of-type(" + (siblings.indexOf(node) + 1) + ")";
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(" > ");
  }
  function elementXPath(el) {
    if (!el || !el.ownerDocument) return "";
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1) {
      let index = 1;
      let sibling = node.previousElementSibling;
      while (sibling) {
        if (sibling.tagName === node.tagName) index += 1;
        sibling = sibling.previousElementSibling;
      }
      parts.unshift(String(node.tagName || "").toLowerCase() + "[" + index + "]");
      node = node.parentElement;
    }
    return "/" + parts.join("/");
  }
  function elementAttributes(el) {
    const out = {};
    for (const attr of Array.from((el && el.attributes) || [])) out[attr.name] = attr.value;
    return out;
  }
  function elementSnapshot(el, field) {
    const rect = el.getBoundingClientRect();
    return {
      tagName: String(el.tagName || "").toLowerCase(),
      text: textOf(el, Boolean(cfg.useTextContent)),
      html: String(el.outerHTML || ""),
      cssSelector: elementCssSelector(el),
      xpath: elementXPath(el),
      fieldSelector: String(field.relativeSelector || field.selector || ""),
      attributes: elementAttributes(el),
      boundingRect: {
        x: rect.x, y: rect.y, width: rect.width, height: rect.height,
        top: rect.top, left: rect.left, right: rect.right, bottom: rect.bottom
      }
    };
  }
  function fieldAttributeValueTypes(field, source) {
    const rawValues = Array.isArray(field.elementValues) ? field.elementValues : [];
    const values = rawValues.map(value => String(value || "").trim()).filter(Boolean);
    if (values.length) return Array.from(new Set(values));
    const valueType = String(field.elementValue || "").trim();
    if (valueType) return [valueType];
    const attr = String(field.attributeName || "").trim();
    if (attr) return ["attr:" + attr];
    if (source === "element") return ["object"];
    return ["attributes"];
  }
  function childValueTypeParts(valueType) {
    valueType = String(valueType || "").trim();
    if (!valueType.startsWith("child:")) return { selector: "", valueType };
    const separatorIndex = valueType.indexOf("|");
    if (separatorIndex < 0) return { selector: "", valueType };
    const encodedSelector = valueType.slice(6, separatorIndex);
    let selector = encodedSelector;
    try { selector = decodeURIComponent(encodedSelector); } catch (_) {}
    return { selector, valueType: valueType.slice(separatorIndex + 1) || "text" };
  }
  function attributeTargetsForValue(baseTargets, field, valueType, multipleTargets) {
    const parts = childValueTypeParts(valueType);
    const childSelector = String(parts.selector || field.attributeChildSelector || "").trim();
    if (!childSelector) return multipleTargets ? baseTargets : baseTargets.slice(0, 1);
    const out = [];
    for (const base of baseTargets) {
      const doc = base.ownerDocument || document;
      out.push(...queryAllInRoot(base, doc, childSelector, "cssSelector"));
    }
    return multipleTargets ? out : out.slice(0, 1);
  }
  function fieldAttributeValue(target, field, valueType) {
    valueType = childValueTypeParts(valueType).valueType;
    if (valueType === "object") return elementSnapshot(target, field);
    if (valueType === "attributes" || valueType === "allAttributes") return elementAttributes(target);
    if (valueType === "html" || valueType === "outerHTML") return String(target.outerHTML || "");
    if (valueType === "innerHtml" || valueType === "innerHTML") return String(target.innerHTML || "");
    if (valueType === "cssSelector") return elementCssSelector(target);
    if (valueType === "xpath") return elementXPath(target);
    if (valueType === "text") return textOf(target, Boolean(cfg.useTextContent));
    if (valueType === "innerText") return String(target.innerText || "");
    if (valueType === "textContent") return String(target.textContent || "");
    if (valueType.startsWith("attr:")) return String(target.getAttribute(valueType.slice(5).trim()) || "");
    if (valueType) return String(target.getAttribute(valueType) || "");
    return elementAttributes(target);
  }
  const rows = items.map((item, rowIndex) => {
    const row = {};
    for (const field of fields) {
      const name = String(field.dataColumn || field.name || "value").trim() || "value";
      const source = String(field.source || "text");
      const attributeMode = source === "attribute" || source === "element";
      const valueTypes = attributeMode ? fieldAttributeValueTypes(field, source) : [];
      const multipleTargets = attributeMode && Boolean(field.elementMultiple) && valueTypes.length <= 1;
      const multipleValues = attributeMode && (multipleTargets || valueTypes.length > 1);
      const baseTargets = queryFieldsInItem(item, field, rowIndex, multipleTargets);
      if (!baseTargets.length) {
        row[name] = multipleValues ? [] : "";
        continue;
      }
      if (attributeMode) {
        if (multipleTargets) {
          const targets = attributeTargetsForValue(baseTargets, field, valueTypes[0], true);
          row[name] = targets.map(target => fieldAttributeValue(target, field, valueTypes[0]));
        } else if (valueTypes.length > 1) {
          row[name] = valueTypes.map(valueType => {
            const targets = attributeTargetsForValue(baseTargets, field, valueType, false);
            return targets.length ? fieldAttributeValue(targets[0], field, valueType) : "";
          });
        } else {
          const targets = attributeTargetsForValue(baseTargets, field, valueTypes[0], false);
          if (!targets.length) {
            row[name] = "";
            continue;
          }
          row[name] = fieldAttributeValue(targets[0], field, valueTypes[0]);
        }
      } else {
        row[name] = textOf(baseTargets[0], Boolean(cfg.useTextContent));
      }
    }
    return row;
  });
  return { ok: true, selector: itemSelector, requestedItemSelector, itemSelectorMode: itemResult.mode, count: rows.length, rows, fields: fields.map(field => ({ name: field.name || "", dataColumn: field.dataColumn || field.name || "", selector: field.selector || "", relativeSelector: field.relativeSelector || "", source: field.source || "text", attributeName: field.attributeName || "", elementValue: field.elementValue || "", elementValues: Array.isArray(field.elementValues) ? field.elementValues : [], elementMultiple: Boolean(field.elementMultiple), attributeChildSelector: field.attributeChildSelector || "" })) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerScrollExpression(config map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const cfg = %s;
  %s
  const targetMode = String(cfg.scrollTarget || "").trim() === "page" ? "page" : "element";
  const strategy = String(cfg.scrollStrategy || "").trim();
  const continuousScroll = strategy === "continuous" || (!strategy && Boolean(cfg.continuousScroll));
  function numberValue(value, fallback) {
    const number = Number(value);
    return Number.isFinite(number) ? number : fallback;
  }
  function wait(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
  let deltaX = numberValue(cfg.scrollX, 0);
  let deltaY = numberValue(cfg.scrollY, 0);
  if (continuousScroll && deltaX === 0 && deltaY === 0) deltaY = 800;
  let timeoutMs = numberValue(cfg.scrollTimeout, 0);
  const unboundedContinuousScroll = Boolean(cfg.__unboundedContinuousScroll) && (timeoutMs <= 0 || timeoutMs === 10000);
  if (unboundedContinuousScroll) timeoutMs = 0;
  const waitMs = Math.max(80, numberValue(cfg.scrollWait, 500));
  const maxIdleScrolls = Math.max(0, Math.floor(numberValue(cfg.maxIdleScrolls, 2)));
  const maxScrollSteps = Math.max(0, Math.floor(numberValue(cfg.maxScrollSteps, 1000)));
  const behavior = cfg.smooth ? "smooth" : "auto";
  const selector = String(cfg.selector || "");
  const el = targetMode === "page" ? (document.scrollingElement || document.documentElement) : (selector ? findOne(cfg) : document.scrollingElement || document.documentElement);
  if (!el) return { ok: false, error: "未找到滚动目标", selector };
  function pageState() {
    const docEl = document.documentElement;
    const body = document.body || docEl;
    const scrolling = document.scrollingElement || docEl;
    return {
      x: window.scrollX || scrolling.scrollLeft || 0,
      y: window.scrollY || scrolling.scrollTop || 0,
      scrollWidth: Math.max(scrolling.scrollWidth || 0, docEl.scrollWidth || 0, body.scrollWidth || 0),
      scrollHeight: Math.max(scrolling.scrollHeight || 0, docEl.scrollHeight || 0, body.scrollHeight || 0),
      clientWidth: window.innerWidth || docEl.clientWidth || scrolling.clientWidth || 0,
      clientHeight: window.innerHeight || docEl.clientHeight || scrolling.clientHeight || 0
    };
  }
  function elementState(target) {
    if (target === document.scrollingElement || target === document.documentElement || target === document.body) return pageState();
    return {
      x: target.scrollLeft || 0,
      y: target.scrollTop || 0,
      scrollWidth: target.scrollWidth || 0,
      scrollHeight: target.scrollHeight || 0,
      clientWidth: target.clientWidth || 0,
      clientHeight: target.clientHeight || 0
    };
  }
  function currentState() {
    return targetMode === "page" ? pageState() : elementState(el);
  }
  function scrollOnce() {
    if (targetMode === "page" || el === document.scrollingElement || el === document.documentElement || el === document.body) {
      window.scrollBy({ left: deltaX, top: deltaY, behavior });
    } else {
      el.scrollBy({ left: deltaX, top: deltaY, behavior });
    }
  }
  function isAtBoundary(state) {
    const xDone = deltaX === 0 || (deltaX > 0 ? state.x + state.clientWidth >= state.scrollWidth - 2 : state.x <= 0);
    const yDone = deltaY === 0 || (deltaY > 0 ? state.y + state.clientHeight >= state.scrollHeight - 2 : state.y <= 0);
    return xDone && yDone;
  }
  if (cfg.scrollIntoView && targetMode !== "page") {
    el.scrollIntoView({ block: "center", inline: "nearest", behavior });
    if (!continuousScroll) {
      const state = currentState();
      const reachedEnd = isAtBoundary(state);
      return { ok: true, target: "element", selector, scrollX: deltaX, scrollY: deltaY, scrollIntoView: true, reachedEnd, hasMoreScroll: !reachedEnd, state };
    }
    await wait(waitMs);
  }
  if (!continuousScroll) {
    scrollOnce();
    const state = currentState();
    const reachedEnd = isAtBoundary(state);
    return { ok: true, target: targetMode, selector: targetMode === "page" ? "" : selector, scrollX: deltaX, scrollY: deltaY, reachedEnd, hasMoreScroll: !reachedEnd, pageScrollX: window.scrollX || 0, pageScrollY: window.scrollY || 0, state };
  }
  const startedAt = Date.now();
  let iterations = 0;
  let stableRounds = 0;
  let reachedEnd = false;
  let timedOut = false;
  let stopReason = "";
  let state = currentState();
  while (maxScrollSteps <= 0 || iterations < maxScrollSteps) {
    if (timeoutMs > 0 && Date.now() - startedAt >= timeoutMs) {
      timedOut = true;
      stopReason = "timeout";
      break;
    }
    const before = currentState();
    scrollOnce();
    iterations += 1;
    await wait(waitMs);
    const after = currentState();
    const moved = Math.abs(after.x - before.x) > 1 || Math.abs(after.y - before.y) > 1;
    const grew = after.scrollWidth > before.scrollWidth + 1 || after.scrollHeight > before.scrollHeight + 1;
    reachedEnd = isAtBoundary(after);
    state = after;
    if (reachedEnd && !moved && !grew) {
      stableRounds += 1;
    } else {
      stableRounds = 0;
    }
    if (maxIdleScrolls > 0 && stableRounds >= maxIdleScrolls) {
      stopReason = "stable-boundary";
      break;
    }
  }
  if (!stopReason && maxScrollSteps > 0 && iterations >= maxScrollSteps) stopReason = "max-steps";
  const hasMoreScroll = !reachedEnd && !timedOut;
  return {
    ok: true,
    target: targetMode,
    selector: targetMode === "page" ? "" : selector,
    scrollX: deltaX,
    scrollY: deltaY,
    continuousScroll: true,
    iterations,
    timeoutMs,
    waitMs,
    strategy: strategy || (continuousScroll ? "continuous" : "single"),
    maxIdle: maxIdleScrolls,
    maxSteps: maxScrollSteps,
    unbounded: unboundedContinuousScroll,
    timedOut,
    stopReason,
    reachedEnd,
    hasMoreScroll,
    pageScrollX: window.scrollX || 0,
    pageScrollY: window.scrollY || 0,
    state
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerScrollStepExpression(config map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const cfg = %s;
  %s
  const targetMode = String(cfg.scrollTarget || "").trim() === "page" ? "page" : "element";
  function numberValue(value, fallback) {
    const number = Number(value);
    return Number.isFinite(number) ? number : fallback;
  }
  function wait(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
  let deltaX = numberValue(cfg.scrollX, 0);
  let deltaY = numberValue(cfg.scrollY, 0);
  if (deltaX === 0 && deltaY === 0) deltaY = 800;
  const waitMs = Math.max(80, numberValue(cfg.scrollWait, 500));
  const behavior = cfg.smooth ? "smooth" : "auto";
  const selector = String(cfg.selector || "");
  const el = targetMode === "page" ? (document.scrollingElement || document.documentElement) : (selector ? findOne(cfg) : document.scrollingElement || document.documentElement);
  if (!el) return { ok: false, error: "未找到滚动目标", selector };
  function pageState() {
    const docEl = document.documentElement;
    const body = document.body || docEl;
    const scrolling = document.scrollingElement || docEl;
    return {
      x: window.scrollX || scrolling.scrollLeft || 0,
      y: window.scrollY || scrolling.scrollTop || 0,
      scrollWidth: Math.max(scrolling.scrollWidth || 0, docEl.scrollWidth || 0, body.scrollWidth || 0),
      scrollHeight: Math.max(scrolling.scrollHeight || 0, docEl.scrollHeight || 0, body.scrollHeight || 0),
      clientWidth: window.innerWidth || docEl.clientWidth || scrolling.clientWidth || 0,
      clientHeight: window.innerHeight || docEl.clientHeight || scrolling.clientHeight || 0
    };
  }
  function elementState(target) {
    if (target === document.scrollingElement || target === document.documentElement || target === document.body) return pageState();
    return {
      x: target.scrollLeft || 0,
      y: target.scrollTop || 0,
      scrollWidth: target.scrollWidth || 0,
      scrollHeight: target.scrollHeight || 0,
      clientWidth: target.clientWidth || 0,
      clientHeight: target.clientHeight || 0
    };
  }
  function currentState() {
    return targetMode === "page" ? pageState() : elementState(el);
  }
  function scrollOnce() {
    if (targetMode === "page" || el === document.scrollingElement || el === document.documentElement || el === document.body) {
      window.scrollBy({ left: deltaX, top: deltaY, behavior });
    } else {
      el.scrollBy({ left: deltaX, top: deltaY, behavior });
    }
  }
  function isAtBoundary(state) {
    const xDone = deltaX === 0 || (deltaX > 0 ? state.x + state.clientWidth >= state.scrollWidth - 2 : state.x <= 0);
    const yDone = deltaY === 0 || (deltaY > 0 ? state.y + state.clientHeight >= state.scrollHeight - 2 : state.y <= 0);
    return xDone && yDone;
  }
  const before = currentState();
  scrollOnce();
  await wait(waitMs);
  const after = currentState();
  const moved = Math.abs(after.x - before.x) > 1 || Math.abs(after.y - before.y) > 1;
  const grew = after.scrollWidth > before.scrollWidth + 1 || after.scrollHeight > before.scrollHeight + 1;
  const reachedEnd = isAtBoundary(after);
  return {
    ok: true,
    target: targetMode,
    selector: targetMode === "page" ? "" : selector,
    scrollX: deltaX,
    scrollY: deltaY,
    waitMs,
    moved,
    grew,
    reachedEnd,
    hasMoreScroll: !reachedEnd,
    pageScrollX: window.scrollX || 0,
    pageScrollY: window.scrollY || 0,
    beforeState: before,
    state: after
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerAttributeValueExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  %s
  const multiple = Boolean(cfg.multiple);
  const elements = multiple ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const attr = String(cfg.attributeName || "").trim();
  const action = String(cfg.action || "get");
  const propNames = new Set(["value", "checked", "selected", "disabled", "innerText", "textContent", "innerHTML", "href", "src"]);
  const readValue = (el) => {
    if (propNames.has(attr) && attr in el) return el[attr];
    const value = el.getAttribute(attr);
    return value == null && attr in el ? el[attr] : value;
  };
  if (action === "set") {
    if (!attr) return { ok: false, error: "属性名称不能为空", selector: cfg.selector || "" };
    const nextValue = cfg.attributeValue == null ? "" : String(cfg.attributeValue);
    const previous = elements.map(readValue);
    for (const el of elements) {
      if (propNames.has(attr) && attr in el) el[attr] = nextValue;
      else el.setAttribute(attr, nextValue);
      dispatchInputEvents(el);
    }
    return { ok: true, action: "set", selector: cfg.selector || "", attributeName: attr, value: nextValue, previousValue: multiple ? previous : previous[0], count: elements.length };
  }
  const elementValues = Array.isArray(cfg.elementValues)
    ? cfg.elementValues.map(value => String(value || "").trim()).filter(Boolean)
    : [];
  const elementValue = String(cfg.elementValue || cfg.valueType || "").trim();
  const childSelector = String(cfg.attributeChildSelector || cfg.childSelector || "").trim();
  const advancedGet = elementValues.length > 0 || elementValue || childSelector;
  if (advancedGet) {
    const valueTypes = elementValues.length > 0
      ? Array.from(new Set(elementValues))
      : [elementValue || (attr ? "attr:" + attr : "text")];
    const field = Object.assign({}, cfg, {
      selector: ":scope",
      source: "attribute",
      elementValues: valueTypes,
      elementValue: valueTypes[0] || "",
      attributeName: attr,
      attributeChildSelector: childSelector,
      elementMultiple: Boolean(cfg.elementMultiple)
    });
    const values = elements.map(el => readFieldValue(field, el));
    const value = multiple ? values : values[0];
    const flatValues = multiple ? values : (Array.isArray(values[0]) ? values[0] : values);
    return {
      ok: true,
      action: "get",
      selector: cfg.selector || "",
      attributeName: attr,
      elementValue: valueTypes[0] || "",
      elementValues: valueTypes,
      elementMultiple: Boolean(cfg.elementMultiple),
      attributeChildSelector: childSelector,
      value,
      values: flatValues,
      count: elements.length
    };
  }
  if (!attr) return { ok: false, error: "属性名称不能为空", selector: cfg.selector || "" };
  const values = elements.map(readValue);
  return { ok: true, action: "get", selector: cfg.selector || "", attributeName: attr, value: multiple ? values : values[0], values, count: elements.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript(), rpaDesignerContentCaptureHelpersScript())
}

func rpaDesignerJavaScriptCodeExpression(payload map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const refData = Object.assign({}, payload.refData || {}, { variables, last, $data: variables, $last: last });
  const assignedVariables = {};
  const nextCalls = [];
  const workflowCalls = [];
  const ctx = Object.assign({}, variables, last, {
    variables,
    last,
    refData,
    workflow: refData.workflow,
    table: refData.table,
    globalData: refData.globalData,
    dataColumns: refData.dataColumns,
    $data: variables,
    $last: last
  });
  function findData(obj, path = "") {
    const textPath = String(path == null ? "" : path);
    const paths = textPath.split(".");
    const isWhitespace = paths.length === 1 && !/\S/.test(paths[0]);
    if (textPath.startsWith("$last") && Array.isArray(obj)) {
      paths[0] = obj.length - 1;
    }
    if (paths.length === 0 || isWhitespace) return obj;
    if (paths.length === 1) return obj == null ? undefined : obj[paths[0]];
    let result = obj;
    for (let index = 0; index < paths.length; index += 1) {
      if (result == null || result[paths[index]] == undefined) return undefined;
      result = result[paths[index]];
    }
    return result;
  }
  function automaNextBlock(data = {}, insert = true) {
    const call = { data, insert: insert !== false };
    nextCalls.push(call);
    return call;
  }
  function automaSetVariable(name, value) {
    const key = String(name || "").trim();
    if (key) {
      assignedVariables[key] = value;
      variables[key] = value;
      refData.variables = variables;
      ctx[key] = value;
    }
    return value;
  }
  function automaRefData(keyword, path = "") {
    const key = String(keyword || "").trim();
    if (!key) return undefined;
    const source = Object.prototype.hasOwnProperty.call(refData, key) ? refData[key] : variables[key];
    if (!source) return undefined;
    return findData(source, path);
  }
  function automaResetTimeout() {
    return true;
  }
  async function automaFetch(type, resource) {
    const validType = new Set(["text", "json", "base64"]);
    if (!validType.has(type)) throw new Error('The "type" must be "text", "json", or "base64"');
    const request = resource && typeof resource === "object" ? Object.assign({}, resource) : { url: String(resource || "") };
    const url = String(request.url || request.href || request.resource || "").trim();
    if (!url) throw new Error("automaFetch resource.url is required");
    delete request.url;
    delete request.href;
    delete request.resource;
    const response = await fetch(url, request);
    if (!response.ok) throw new Error(response.statusText || ("HTTP " + response.status));
    if (type === "json") return await response.json();
    if (type === "base64") {
      const buffer = await response.arrayBuffer();
      let binary = "";
      const bytes = new Uint8Array(buffer);
      for (let index = 0; index < bytes.byteLength; index += 1) binary += String.fromCharCode(bytes[index]);
      return btoa(binary);
    }
    return await response.text();
  }
  async function automaExecWorkflow(options = {}) {
    const raw = typeof options === "string" ? { id: options } : Object.assign({}, options || {});
    const workflowId = String(raw.workflowId || raw.id || raw.workflow || "").trim();
    const call = Object.assign({}, raw, { workflowId, id: workflowId, callIndex: workflowCalls.length });
    workflowCalls.push(call);
    return { ok: true, queued: true, workflowId, callIndex: call.callIndex, message: "Trace Designer 会在当前 JavaScript 节点结束后执行该子 workflow" };
  }
  try {
    const AsyncFunction = Object.getPrototypeOf(async function(){}).constructor;
    const source = String(payload.code || "");
    const result = await AsyncFunction(
      "ctx",
      "variables",
      "last",
      "$data",
      "$last",
      "automaNextBlock",
      "automaSetVariable",
      "automaRefData",
      "automaExecWorkflow",
      "automaResetTimeout",
      "automaFetch",
      "with (ctx) {\n" + source + "\n}"
    )(ctx, variables, last, variables, last, automaNextBlock, automaSetVariable, automaRefData, automaExecWorkflow, automaResetTimeout, automaFetch);
    return {
      ok: true,
      context: payload.context || "website",
      value: result === undefined && nextCalls.length > 0 ? nextCalls[nextCalls.length - 1].data : result,
      nextCalled: nextCalls.length > 0,
      nextPayloads: nextCalls.map((item) => item.data),
      nextBlocks: nextCalls,
      assignedVariables,
      workflowCalls
    };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error), assignedVariables, nextPayloads: nextCalls.map((item) => item.data), nextBlocks: nextCalls, workflowCalls };
  }
})()`, rpaDesignerJSONLiteral(payload))
}

func rpaDesignerTriggerEventExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const eventName = String(cfg.eventName || cfg.name || "").trim() || "click";
  const eventType = String(cfg.eventType || "").trim();
  const params = Object.assign({ bubbles: true, cancelable: true }, cfg.eventParams || {});
  function makeEvent() {
    const lower = eventName.toLowerCase();
    if (eventType === "mouse-event" || ["click", "dblclick", "mouseup", "mousedown", "mouseenter", "mouseleave", "mouseover", "mouseout", "mousemove"].includes(lower)) return new MouseEvent(eventName, params);
    if (eventType === "keyboard-event" || ["keydown", "keyup", "keypress"].includes(lower)) return new KeyboardEvent(eventName, params);
    if (eventType === "input-event" || lower === "input") return new InputEvent(eventName, params);
    if (eventType === "wheel-event" || lower === "wheel") return new WheelEvent(eventName, params);
    if (eventType === "touch-event" && typeof TouchEvent !== "undefined") return new TouchEvent(eventName, params);
    return new Event(eventName, params);
  }
  for (const el of elements) {
    if (eventName === "focus" && typeof el.focus === "function") el.focus();
    else if (eventName === "blur" && typeof el.blur === "function") el.blur();
    else el.dispatchEvent(makeEvent());
  }
  return { ok: true, selector: cfg.selector || "", eventName, eventType, count: elements.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerSwitchToExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到 iframe", selector: cfg.selector || "" };
  const tag = tagName(el);
  if (tag !== "iframe" && tag !== "frame") return { ok: false, error: "目标元素不是 iframe/frame", tagName: tag, selector: cfg.selector || "" };
  const rect = el.getBoundingClientRect();
  let sameOrigin = false;
  let frameTitle = "";
  try {
    sameOrigin = !!el.contentWindow && !!el.contentDocument;
    frameTitle = sameOrigin ? (el.contentDocument.title || "") : "";
  } catch (_) {}
  return {
    ok: true,
    selector: cfg.selector || "",
    windowType: cfg.windowType || "iframe",
    tagName: tag,
    src: el.src || el.getAttribute("src") || "",
    name: el.name || el.getAttribute("name") || "",
    id: el.id || "",
    sameOrigin,
    frameTitle,
    rect: {
      x: rect.x,
      y: rect.y,
      width: rect.width,
      height: rect.height,
      top: rect.top,
      left: rect.left,
      right: rect.right,
      bottom: rect.bottom
    }
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerUploadFileMarkExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到上传元素", selector: cfg.selector || "" };
  const tag = tagName(el);
  const input = tag === "input" ? el : el.querySelector && el.querySelector('input[type="file"]');
  if (!input || tagName(input) !== "input" || String(input.type || "").toLowerCase() !== "file") {
    return { ok: false, error: "目标不是 input[type=file]", selector: cfg.selector || "", tagName: tag };
  }
  input.setAttribute("data-lemon-rpa-upload", String(cfg.__uploadMarker || ""));
  try { input.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
  return { ok: true, selector: cfg.selector || "", multiple: Boolean(input.multiple), accept: input.accept || "", tagName: "input" };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerElementObjectExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  return findOne(cfg);
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerUploadFileAfterExpression(config map[string]any, marker string) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  const marker = %s;
  %s
  const el = findOne(Object.assign({}, cfg, { selector: '[data-lemon-rpa-upload="' + marker.replace(/"/g, '\\"') + '"]', findBy: 'cssSelector' }));
  if (!el) return { ok: false };
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
  el.removeAttribute("data-lemon-rpa-upload");
  return { ok: true };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerJSONLiteral(marker), rpaDesignerDOMHelpersScript())
}

func rpaDesignerHoverElementExpression(config map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const cfg = %s;
  %s
  const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const events = ["mouseover", "mouseenter", "mousemove"];
  for (const el of elements) {
    try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
    const rect = el.getBoundingClientRect();
    for (const eventName of events) {
      el.dispatchEvent(new MouseEvent(eventName, {
        bubbles: true,
        cancelable: true,
        clientX: rect.left + rect.width / 2,
        clientY: rect.top + rect.height / 2
      }));
    }
  }
  const waitAfterSelector = String(cfg.waitAfterSelector || "").trim();
  let waitAfterFound = false;
  if (waitAfterSelector) {
    const waitAfterFindBy = String(cfg.waitAfterFindBy || cfg.findBy || "cssSelector");
    const timeout = Math.max(0, Number(cfg.waitAfterTimeout || 3000));
    const deadline = Date.now() + timeout;
    while (Date.now() <= deadline) {
      const found = findOne(Object.assign({}, cfg, { selector: waitAfterSelector, findBy: waitAfterFindBy }));
      if (found) {
        waitAfterFound = true;
        break;
      }
      await new Promise(resolve => setTimeout(resolve, 120));
    }
    if (!waitAfterFound && cfg.waitAfterRequired !== false) {
      return { ok: false, error: "悬停后等待元素超时", selector: cfg.selector || "", waitAfterSelector };
    }
  }
  return { ok: true, selector: cfg.selector || "", count: elements.length, waitAfterSelector, waitAfterFound };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerSaveAssetsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const type = String(cfg.type || "element");
  const resources = [];
  function absolutize(value) {
    const raw = String(value || "").trim();
    if (!raw) return "";
    try { return new URL(raw, location.href).href; } catch (_) { return raw; }
  }
  function resourceFromElement(el, index) {
    const tag = tagName(el);
    const raw = el.currentSrc || el.src || el.href || el.getAttribute("src") || el.getAttribute("href") || el.getAttribute("poster") || "";
    return {
      index,
      tagName: tag,
      url: absolutize(raw),
      text: textOf(el),
      type: el.getAttribute("type") || "",
      alt: el.getAttribute("alt") || ""
    };
  }
  if (type === "url") {
    const url = absolutize(cfg.url || "");
    if (!url) return { ok: false, error: "资源 URL 不能为空" };
    resources.push({ index: 1, tagName: "", url, text: "" });
  } else {
    const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
    if (elements.length === 0) return { ok: false, error: "未找到资源元素", selector: cfg.selector || "" };
    elements.forEach((el, index) => resources.push(resourceFromElement(el, index + 1)));
  }
  const first = resources.find(item => item.url);
  if (!first) return { ok: false, error: "元素没有可保存的 src/href/poster 资源" };
  return { ok: true, selector: cfg.selector || "", url: first.url, filename: cfg.filename || "", resources, count: resources.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFocusExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const selector = String(cfg.selector || "").trim();
  const el = selector ? findOne(cfg) : (document.activeElement || document.body || document.documentElement);
  if (!el) return { ok: false, error: "未找到按键目标", selector };
  try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
  if (typeof el.focus === "function") el.focus();
  return { ok: true, selector, tagName: tagName(el), text: textOf(el) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerCreateElementExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const target = findOne(cfg) || document.body || document.documentElement;
  if (!target) return { ok: false, error: "未找到创建元素的插入位置", selector: cfg.selector || "" };
  const html = String(cfg.html || "");
  const css = String(cfg.css || "");
  const javascript = String(cfg.javascript || "");
  const preloadScripts = Array.isArray(cfg.preloadScripts) ? cfg.preloadScripts : [];
  const refData = Object.assign({}, cfg.__refData || {});
  const variables = refData.variables || {};
  const assignedVariables = {};
  const workflowCalls = [];
  function findData(obj, path = "") {
    const textPath = String(path == null ? "" : path);
    const paths = textPath.split(".");
    const isWhitespace = paths.length === 1 && !/\S/.test(paths[0]);
    if (textPath.startsWith("$last") && Array.isArray(obj)) {
      paths[0] = obj.length - 1;
    }
    if (paths.length === 0 || isWhitespace) return obj;
    if (paths.length === 1) return obj == null ? undefined : obj[paths[0]];
    let result = obj;
    for (let index = 0; index < paths.length; index += 1) {
      if (result == null || result[paths[index]] == undefined) return undefined;
      result = result[paths[index]];
    }
    return result;
  }
  function automaSetVariable(name, value) {
    const key = String(name || "").trim();
    if (key) {
      assignedVariables[key] = value;
      variables[key] = value;
      refData.variables = variables;
    }
    return value;
  }
  function automaRefData(keyword, path = "") {
    const key = String(keyword || "").trim();
    if (!key) return undefined;
    const source = Object.prototype.hasOwnProperty.call(refData, key) ? refData[key] : variables[key];
    if (!source) return undefined;
    return findData(source, path);
  }
  function automaExecWorkflow(options = {}) {
    const raw = typeof options === "string" ? { id: options } : Object.assign({}, options || {});
    const workflowId = String(raw.workflowId || raw.id || raw.workflow || "").trim();
    const call = Object.assign({}, raw, { workflowId, id: workflowId, callIndex: workflowCalls.length });
    workflowCalls.push(call);
    return { ok: true, queued: true, workflowId, callIndex: call.callIndex, message: "Trace Designer 会在当前创建元素节点结束后执行该子 workflow" };
  }
  let insertedCount = 0;
  if (css) {
    const style = document.createElement("style");
    style.setAttribute("data-lemon-rpa-created", "style");
    style.textContent = css;
    document.head.appendChild(style);
    insertedCount += 1;
  }
  for (const item of preloadScripts) {
    if (!item || !item.src) continue;
    if (item.type === "style") {
      const link = document.createElement("link");
      link.rel = "stylesheet";
      link.href = item.src;
      document.head.appendChild(link);
      insertedCount += 1;
    } else {
      const script = document.createElement("script");
      script.src = item.src;
      script.async = false;
      document.head.appendChild(script);
      insertedCount += 1;
    }
  }
  if (html) {
    const insertAt = String(cfg.insertAt || "after");
    if (insertAt === "before") target.insertAdjacentHTML("afterbegin", html);
    else if (insertAt === "after") target.insertAdjacentHTML("beforeend", html);
    else if (insertAt === "prev-sibling") target.insertAdjacentHTML("beforebegin", html);
    else if (insertAt === "next-sibling") target.insertAdjacentHTML("afterend", html);
    else if (insertAt === "replace") target.outerHTML = html;
    else target.insertAdjacentHTML("beforeend", html);
    insertedCount += 1;
  }
  if (javascript) {
    try {
      Function("target", "config", "automaSetVariable", "automaRefData", "automaExecWorkflow", javascript)(target, cfg, automaSetVariable, automaRefData, automaExecWorkflow);
    } catch (error) {
      return { ok: false, error: String(error && error.message ? error.message : error), selector: cfg.selector || "", assignedVariables, workflowCalls };
    }
  }
  return { ok: true, selector: cfg.selector || "", insertAt: cfg.insertAt || "after", insertedCount, assignedVariables, workflowCalls };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerLoopElementsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const elements = findAll(cfg);
  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, "\\$&");
  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }
  function selectorFor(el) {
    if (!el || el.nodeType !== 1) return "";
    if (el.id) return "#" + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let part = node.tagName.toLowerCase();
      if (node.classList && node.classList.length) part += "." + Array.from(node.classList).slice(0, 2).map(cssEscape).join(".");
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ":nth-of-type(" + nthOfType(node) + ")";
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(" > ");
  }
  const items = elements.map((el, index) => {
    const rect = el.getBoundingClientRect();
    return {
      index,
      tagName: tagName(el),
      text: textOf(el),
      selector: selectorFor(el),
      href: el.href || "",
      src: el.currentSrc || el.src || "",
      rect: {
        x: rect.x,
        y: rect.y,
        width: rect.width,
        height: rect.height,
        top: rect.top,
        left: rect.left,
        right: rect.right,
        bottom: rect.bottom
      }
    };
  });
  return { ok: true, selector: cfg.selector || "", count: items.length, items };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerHandleDialogExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  const accept = cfg.accept !== false && cfg.accept !== "false";
  const promptText = cfg.promptText == null ? "" : String(cfg.promptText);
  const native = window.__lemonRpaNativeDialogs || {
    alert: window.alert,
    confirm: window.confirm,
    prompt: window.prompt
  };
  window.__lemonRpaNativeDialogs = native;
  window.__lemonRpaDialogLog = Array.isArray(window.__lemonRpaDialogLog) ? window.__lemonRpaDialogLog : [];
  window.alert = function(message) {
    window.__lemonRpaDialogLog.push({ type: "alert", message: String(message || ""), accepted: true, at: new Date().toISOString() });
    return undefined;
  };
  window.confirm = function(message) {
    window.__lemonRpaDialogLog.push({ type: "confirm", message: String(message || ""), accepted: accept, at: new Date().toISOString() });
    return accept;
  };
  window.prompt = function(message, defaultValue) {
    window.__lemonRpaDialogLog.push({ type: "prompt", message: String(message || ""), defaultValue: String(defaultValue || ""), accepted: accept, promptText, at: new Date().toISOString() });
    return accept ? promptText : null;
  };
  return { ok: true, accept, promptText, handled: ["alert", "confirm", "prompt"] };
})()`, rpaDesignerJSONLiteral(config))
}

func rpaDesignerDOMHelpersScript() string {
	return `
  function tagName(el) {
    return String((el && el.tagName) || "").toLowerCase();
  }
  function textOf(el, useTextContent) {
    if (!el) return "";
    return String((useTextContent ? el.textContent : (el.innerText || el.textContent)) || "").replace(/\s+/g, " ").trim();
  }
  function pathFromConfig(cfg, key) {
    if (cfg && key === "framePath" && cfg.__framePathOverride && Array.isArray(cfg.framePath)) return cfg.framePath.filter(Boolean);
    if (cfg && key === "shadowPath" && cfg.__shadowPathOverride && Array.isArray(cfg.shadowPath)) return cfg.shadowPath.filter(Boolean);
    const sources = [
      cfg && cfg[key],
      cfg && cfg.lastSelectorPick && cfg.lastSelectorPick[key],
      cfg && cfg.selectorAction && cfg.selectorAction[key],
      cfg && cfg.recordingProvenance && cfg.recordingProvenance[key],
      cfg && cfg.recordedEvent && cfg.recordedEvent[key],
      cfg && cfg.lastSelectorRepair && cfg.lastSelectorRepair[key],
      cfg && cfg.lastSelectorRepair && cfg.lastSelectorRepair.pick && cfg.lastSelectorRepair.pick[key]
    ];
    if (cfg && Array.isArray(cfg.selectorRepairHistory)) {
      cfg.selectorRepairHistory.slice(0, 5).forEach(item => {
        sources.push(item && item[key]);
        sources.push(item && item.pick && item.pick[key]);
      });
    }
    for (const source of sources) {
      if (Array.isArray(source) && source.length > 0) return source.filter(Boolean);
    }
    return [];
  }
  function queryOneInRoot(root, doc, selector, findBy) {
    const raw = String(selector || "").trim();
    if (!raw) return null;
    try {
      if (findBy === "xpath" || raw.startsWith("/") || raw.startsWith("(")) {
        return doc.evaluate(raw, root === doc ? doc : root, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue;
      }
      return root && root.querySelector ? root.querySelector(raw) : doc.querySelector(raw);
    } catch (error) {
      return null;
    }
  }
  function queryAllInRoot(root, doc, selector, findBy) {
    const raw = String(selector || "").trim();
    if (!raw) return [];
    try {
      if (findBy === "xpath" || raw.startsWith("/") || raw.startsWith("(")) {
        const snapshot = doc.evaluate(raw, root === doc ? doc : root, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
        const out = [];
        for (let index = 0; index < snapshot.snapshotLength; index += 1) out.push(snapshot.snapshotItem(index));
        return out.filter(Boolean);
      }
      const queryRoot = root && root.querySelectorAll ? root : doc;
      return Array.from(queryRoot.querySelectorAll(raw));
    } catch (error) {
      return [];
    }
  }
  function absolutizeFrameUrl(value) {
    const raw = String(value || "").trim();
    if (!raw) return "";
    try { return new URL(raw, location.href).href; } catch (_) { return raw; }
  }
  function sameFrameUrl(left, right) {
    left = absolutizeFrameUrl(left);
    right = absolutizeFrameUrl(right);
    if (!left || !right) return false;
    return left === right || left.split("#")[0] === right.split("#")[0];
  }
  function segmentLabel(segment) {
    return String((segment && (segment.selector || segment.hostSelector || segment.src || segment.frameUrl || segment.tagName)) || "iframe");
  }
  function segmentNumber(segment, key) {
    const value = segment && segment[key];
    if (value === null || value === undefined || value === "") return -1;
    const number = Number(value);
    return Number.isFinite(number) ? number : -1;
  }
  function findFrameElement(root, doc, segment) {
    const selector = String((segment && (segment.selector || segment.hostSelector)) || "").trim();
    if (selector) {
      const found = queryOneInRoot(root, doc, selector, "cssSelector");
      if (found) return found;
    }
    const frames = queryAllInRoot(root, doc, "iframe,frame", "cssSelector");
    const frameUrl = String((segment && segment.frameUrl) || "").trim();
    const src = String((segment && segment.src) || "").trim();
    const frameId = String((segment && segment.frameId) || "").trim();
    const domId = String((segment && (segment.id || segment.domId)) || "").trim();
    const name = String((segment && (segment.name || segment.frameName)) || "").trim();
    const title = String((segment && (segment.title || segment.frameTitle)) || "").trim();
    const expectedIndex = segmentNumber(segment, "index");
    let best = null;
    let bestScore = 0;
    frames.forEach((frame, index) => {
      let score = 0;
      const frameID = String(frame.id || "");
      const frameName = String(frame.name || frame.getAttribute("name") || "");
      const frameTitle = String(frame.title || frame.getAttribute("title") || "");
      if (frameId && (frameID === frameId || frameName === frameId)) score = Math.max(score, 95);
      if (domId && frameID === domId) score = Math.max(score, 90);
      if (name && frameName === name) score = Math.max(score, 82);
      if (title && frameTitle === title) score = Math.max(score, 68);
      const frameSrc = frame.currentSrc || frame.src || frame.getAttribute("src") || "";
      let childUrl = "";
      try { childUrl = frame.contentWindow && frame.contentWindow.location ? String(frame.contentWindow.location.href || "") : ""; } catch (_) {}
      if (sameFrameUrl(frameSrc, src) || sameFrameUrl(frameSrc, frameUrl) || sameFrameUrl(childUrl, frameUrl) || sameFrameUrl(childUrl, src)) score = Math.max(score, 78);
      if (expectedIndex >= 0 && index === expectedIndex) score = Math.max(score, 35);
      if (score > bestScore) {
        best = frame;
        bestScore = score;
      }
    });
    return best;
  }
  function rootContext(cfg) {
    let doc = document;
    let root = document;
    const framePath = pathFromConfig(cfg, "framePath");
    for (const segment of framePath) {
      if (!segment || segment.inaccessible) {
        return { root: null, doc, error: "iframe 不可访问: " + segmentLabel(segment) };
      }
      const frame = findFrameElement(root, doc, segment);
      if (!frame) return { root: null, doc, error: "未找到 iframe 路径: " + segmentLabel(segment) };
      try {
        const nextDoc = frame.contentDocument || (frame.contentWindow && frame.contentWindow.document);
        if (!nextDoc) return { root: null, doc, error: "iframe 不可访问: " + segmentLabel(segment) };
        doc = nextDoc;
        root = nextDoc;
      } catch (error) {
        return { root: null, doc, error: "iframe 不可访问: " + segmentLabel(segment) };
      }
    }
    const shadowPath = pathFromConfig(cfg, "shadowPath");
    for (const segment of shadowPath) {
      const selector = String((segment && (segment.hostSelector || segment.selector)) || "").trim();
      if (!selector) continue;
      const host = queryOneInRoot(root, doc, selector, "cssSelector");
      if (!host) return { root: null, doc, error: "未找到 Shadow Host: " + selector };
      if (!host.shadowRoot) return { root: null, doc, error: "ShadowRoot 未开放: " + selector };
      root = host.shadowRoot;
      doc = host.ownerDocument || doc;
    }
    return { root, doc, error: "" };
  }
  function findOne(cfg) {
    const selector = String((cfg && cfg.selector) || "");
    if (!selector) return null;
    const findBy = String((cfg && cfg.findBy) || "cssSelector");
    const ctx = rootContext(cfg || {});
    if (!ctx.root) return null;
    return queryOneInRoot(ctx.root, ctx.doc, selector, findBy);
  }
  function findAll(cfg) {
    const selector = String((cfg && cfg.selector) || "");
    if (!selector) return [];
    const findBy = String((cfg && cfg.findBy) || "cssSelector");
    const ctx = rootContext(cfg || {});
    if (!ctx.root) return [];
    return queryAllInRoot(ctx.root, ctx.doc, selector, findBy);
  }
  function dispatchInputEvents(el, nextValue) {
    if (!el) return;
    const text = nextValue == null ? "" : String(nextValue);
    const key = text ? text.slice(-1) : "";
    try {
      if (typeof InputEvent === "function") {
        el.dispatchEvent(new InputEvent("beforeinput", { bubbles: true, cancelable: true, data: key || text, inputType: "insertText" }));
      } else {
        el.dispatchEvent(new Event("beforeinput", { bubbles: true, cancelable: true }));
      }
    } catch (_) {}
    if (key) {
      try { el.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, key })); } catch (_) {}
      try { el.dispatchEvent(new KeyboardEvent("keypress", { bubbles: true, cancelable: true, key })); } catch (_) {}
    }
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    if (key) {
      try { el.dispatchEvent(new KeyboardEvent("keyup", { bubbles: true, cancelable: true, key })); } catch (_) {}
    }
    el.dispatchEvent(new Event("blur", { bubbles: true }));
  }
  function rpaDesignerElementCenter(el) {
    const rect = el && el.getBoundingClientRect ? el.getBoundingClientRect() : null;
    if (!rect) return { x: 0, y: 0, width: 0, height: 0 };
    return {
      x: Math.max(0, rect.left + rect.width / 2),
      y: Math.max(0, rect.top + rect.height / 2),
      width: rect.width || 0,
      height: rect.height || 0
    };
  }
  function rpaDesignerDispatchPointerLikeEvent(el, type, point) {
    if (!el || !el.dispatchEvent) return { type, dispatched: false, defaultPrevented: false };
    const view = (el.ownerDocument && el.ownerDocument.defaultView) || window;
    const common = {
      bubbles: true,
      cancelable: true,
      composed: true,
      view,
      clientX: point.x,
      clientY: point.y,
      screenX: point.x,
      screenY: point.y,
      button: 0,
      buttons: type === "pointerdown" || type === "mousedown" ? 1 : 0
    };
    try {
      if (type.startsWith("pointer") && view.PointerEvent) {
        const event = new view.PointerEvent(type, Object.assign({}, common, { pointerId: 1, pointerType: "mouse", isPrimary: true }));
        const allowed = el.dispatchEvent(event);
        return { type, dispatched: true, defaultPrevented: !allowed };
      }
    } catch (_) {}
    try {
      const event = new view.MouseEvent(type.replace(/^pointer/, "mouse"), common);
      const allowed = el.dispatchEvent(event);
      return { type, dispatched: true, defaultPrevented: !allowed };
    } catch (error) {
      return { type, dispatched: false, defaultPrevented: false, error: String(error && error.message ? error.message : error) };
    }
  }
  function rpaDesignerRealisticClick(el) {
    if (!el) return { ok: false, error: "元素不存在", method: "none" };
    const point = rpaDesignerElementCenter(el);
    const events = [];
    ["pointerover", "mouseover", "pointermove", "mousemove", "pointerdown", "mousedown"].forEach(type => {
      events.push(rpaDesignerDispatchPointerLikeEvent(el, type, point));
    });
    try {
      if (el.focus) el.focus({ preventScroll: true });
    } catch (_) {}
    ["pointerup", "mouseup"].forEach(type => {
      events.push(rpaDesignerDispatchPointerLikeEvent(el, type, point));
    });
    try {
      el.click();
      return { ok: true, method: "realistic-native-click", point, events };
    } catch (error) {
      const fallback = rpaDesignerDispatchPointerLikeEvent(el, "click", point);
      events.push(fallback);
      if (fallback.dispatched) return { ok: true, method: "realistic-dispatch-click", point, events };
      return { ok: false, method: "realistic-click-failed", point, events, error: String(error && error.message ? error.message : error) };
    }
  }
`
}

func cloneAnyMap(input map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range input {
		out[key] = value
	}
	return out
}

func rpaDesignerFindTabTarget(targets []windowSyncTarget, activeIndex int, config map[string]any, runCtx *rpaDesignerRunContext) (windowSyncTarget, int, error) {
	if len(targets) == 0 {
		return windowSyncTarget{}, -1, nil
	}
	findBy := strings.TrimSpace(rpaDesignerConfigString(config, "findTabBy", "match-patterns"))
	switch findBy {
	case "last-detail-target":
		targetID := rpaDesignerLastOutputString(runCtx, "detailTargetId", "targetId")
		targetURL := rpaDesignerLastOutputString(runCtx, "detailUrl", "href", "url")
		if nested := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "detailTargetId", "targetId"); targetID == "" {
			targetID = nested
		}
		if nested := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "detailUrl", "href", "normalizedUrl"); targetURL == "" {
			targetURL = nested
		}
		if target, index, ok := rpaDesignerFindTargetByIDOrURL(targets, targetID, targetURL, ""); ok {
			return target, index, nil
		}
		return windowSyncTarget{}, -1, nil
	case "last-source-target":
		targetID := rpaDesignerLastOutputString(runCtx, "sourceTargetId")
		targetURL := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "sourceUrl", "sourceTargetUrl")
		if target, index, ok := rpaDesignerFindTargetByIDOrURL(targets, targetID, targetURL, ""); ok {
			return target, index, nil
		}
		return windowSyncTarget{}, -1, nil
	case "last-click-target-url":
		targetURL := rpaDesignerLastOutputString(runCtx, "detailUrl", "href", "url")
		if nested := rpaDesignerNestedRunValueString(runCtx, "__lastClickTarget", "detailUrl", "href", "normalizedUrl"); targetURL == "" {
			targetURL = nested
		}
		if target, index, ok := rpaDesignerFindTargetByIDOrURL(targets, "", targetURL, ""); ok {
			return target, index, nil
		}
		return windowSyncTarget{}, -1, nil
	case "target-id":
		targetID := strings.TrimSpace(rpaDesignerConfigString(config, "targetId", ""))
		if target, index, ok := rpaDesignerFindTargetByIDOrURL(targets, targetID, "", ""); ok {
			return target, index, nil
		}
		return windowSyncTarget{}, -1, nil
	case "next-tab":
		if activeIndex < 0 {
			activeIndex = 0
		}
		index := (activeIndex + 1) % len(targets)
		return targets[index], index, nil
	case "prev-tab":
		if activeIndex < 0 {
			activeIndex = 0
		}
		index := activeIndex - 1
		if index < 0 {
			index = len(targets) - 1
		}
		return targets[index], index, nil
	case "tab-index":
		index := rpaDesignerConfigInt(config, "tabIndex", 0)
		if index < 0 || index >= len(targets) {
			return windowSyncTarget{}, -1, fmt.Errorf("标签页索引超出范围: %d", index)
		}
		return targets[index], index, nil
	case "tab-title":
		filter := strings.TrimSpace(rpaDesignerConfigString(config, "tabTitle", ""))
		if filter == "" {
			return windowSyncTarget{}, -1, nil
		}
		for index, target := range targets {
			if rpaDesignerTextMatchesFilter(target.Title, filter) {
				return target, index, nil
			}
		}
		return windowSyncTarget{}, -1, nil
	default:
		pattern := strings.TrimSpace(firstNonEmptyString(config["matchPattern"], config["url"]))
		if pattern == "" {
			return windowSyncTarget{}, -1, nil
		}
		for index, target := range targets {
			if rpaDesignerURLMatchesFilter(target.Url, pattern) {
				return target, index, nil
			}
		}
		return windowSyncTarget{}, -1, nil
	}
}

func rpaDesignerLastOutputString(runCtx *rpaDesignerRunContext, keys ...string) string {
	if runCtx == nil {
		return ""
	}
	for _, source := range []map[string]interface{}{runCtx.LastOutput, runCtx.Variables} {
		if source == nil {
			continue
		}
		for _, key := range keys {
			if value := strings.TrimSpace(stringFromAny(source[key])); value != "" {
				return value
			}
		}
	}
	return ""
}

func rpaDesignerNestedRunValueString(runCtx *rpaDesignerRunContext, rootKey string, keys ...string) string {
	if runCtx == nil {
		return ""
	}
	for _, source := range []map[string]interface{}{runCtx.LastOutput, runCtx.Variables} {
		if source == nil {
			continue
		}
		root := anyMapFromAny(source[rootKey])
		for _, key := range keys {
			if value := strings.TrimSpace(stringFromAny(root[key])); value != "" {
				return value
			}
		}
	}
	return ""
}

func rpaDesignerFindTargetByIDOrURL(targets []windowSyncTarget, targetID string, targetURL string, excludeTargetID string) (windowSyncTarget, int, bool) {
	targetID = strings.TrimSpace(targetID)
	targetURL = strings.TrimSpace(targetURL)
	excludeTargetID = strings.TrimSpace(excludeTargetID)
	for index, target := range targets {
		if excludeTargetID != "" && strings.TrimSpace(target.Id) == excludeTargetID {
			continue
		}
		if targetID != "" && strings.TrimSpace(target.Id) == targetID {
			return target, index, true
		}
	}
	if targetURL == "" {
		return windowSyncTarget{}, -1, false
	}
	for index, target := range targets {
		if excludeTargetID != "" && strings.TrimSpace(target.Id) == excludeTargetID {
			continue
		}
		if rpaDesignerTargetURLMatchesClickURL(target.Url, targetURL) {
			return target, index, true
		}
	}
	return windowSyncTarget{}, -1, false
}

func rpaDesignerTargetURLMatchesClickURL(targetURL string, clickURL string) bool {
	targetURL = strings.TrimSpace(targetURL)
	clickURL = strings.TrimSpace(clickURL)
	if targetURL == "" || clickURL == "" {
		return false
	}
	if rpaDesignerSameFrameURL(targetURL, clickURL) || rpaDesignerURLMatchesFilter(targetURL, clickURL) {
		return true
	}
	normalizedTarget := rpaDesignerNormalizeClickTargetURL(targetURL)
	normalizedClick := rpaDesignerNormalizeClickTargetURL(clickURL)
	return normalizedTarget != "" && normalizedClick != "" && normalizedTarget == normalizedClick
}

func rpaDesignerWaitForClickDetailTarget(debugPort int, detailURL string, beforeTargetIDs map[string]bool, sourceTargetID string, timeout time.Duration) (windowSyncTarget, bool) {
	detailURL = strings.TrimSpace(detailURL)
	sourceTargetID = strings.TrimSpace(sourceTargetID)
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	deadline := time.Now().Add(timeout)
	for {
		targets, err := pageWebSocketTargets(debugPort)
		if err == nil {
			for _, target := range targets {
				if sourceTargetID != "" && strings.TrimSpace(target.Id) == sourceTargetID {
					continue
				}
				if beforeTargetIDs != nil && beforeTargetIDs[target.Id] {
					continue
				}
				if detailURL == "" || rpaDesignerTargetURLMatchesClickURL(target.Url, detailURL) {
					return target, true
				}
			}
			if detailURL != "" {
				if target, _, ok := rpaDesignerFindTargetByIDOrURL(targets, "", detailURL, sourceTargetID); ok {
					return target, true
				}
			}
		}
		if time.Now().After(deadline) {
			break
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}
	return windowSyncTarget{}, false
}

func rpaDesignerTargetByID(debugPort int, targetID string, fallbackURL string) (windowSyncTarget, error) {
	targetID = strings.TrimSpace(targetID)
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		targets, err := pageWebSocketTargets(debugPort)
		if err != nil {
			lastErr = err
		} else {
			for _, target := range targets {
				if target.Id == targetID && target.Id != "" {
					return target, nil
				}
			}
			if fallback := findWindowSyncTargetByURL(targets, fallbackURL); strings.TrimSpace(fallback.Id) != "" {
				return fallback, nil
			}
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}
	if lastErr != nil {
		return windowSyncTarget{}, lastErr
	}
	return windowSyncTarget{}, fmt.Errorf("未找到创建的标签页 target: %s", targetID)
}

func rpaDesignerTargetIDSet(targets []windowSyncTarget) map[string]bool {
	out := make(map[string]bool, len(targets))
	for _, target := range targets {
		if strings.TrimSpace(target.Id) != "" {
			out[target.Id] = true
		}
	}
	return out
}

func rpaDesignerURLMatchesFilter(rawURL string, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return false
	}
	if strings.EqualFold(filter, "<all_urls>") || filter == "*" {
		return true
	}
	for _, part := range regexp.MustCompile(`[\r\n,]+`).Split(filter, -1) {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if rpaDesignerSingleURLFilterMatch(rawURL, item) {
			return true
		}
	}
	return false
}

func rpaDesignerSingleURLFilterMatch(rawURL string, filter string) bool {
	if strings.EqualFold(filter, "<all_urls>") || filter == "*" {
		return true
	}
	if normalizeWindowSyncTargetURL(rawURL) == normalizeWindowSyncTargetURL(filter) {
		return true
	}
	if strings.Contains(filter, "*") {
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(filter), `\*`, ".*") + "$"
		if matched, err := regexp.MatchString(pattern, rawURL); err == nil && matched {
			return true
		}
	}
	if regex, err := regexp.Compile(filter); err == nil && regex.MatchString(rawURL) {
		return true
	}
	return strings.Contains(strings.ToLower(rawURL), strings.ToLower(filter))
}

func rpaDesignerTextMatchesFilter(value string, filter string) bool {
	value = strings.TrimSpace(value)
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return false
	}
	if strings.Contains(filter, "*") {
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(filter), `\*`, ".*") + "$"
		if matched, err := regexp.MatchString("(?i)"+pattern, value); err == nil && matched {
			return true
		}
	}
	if regex, err := regexp.Compile(filter); err == nil && regex.MatchString(value) {
		return true
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(filter))
}

func rpaDesignerFilePathsFromConfig(config map[string]any) ([]string, error) {
	rawPaths := rpaDesignerStringSliceFromAny(config["filePaths"])
	if single := strings.TrimSpace(rpaDesignerConfigString(config, "filePath", "")); single != "" {
		rawPaths = append(rawPaths, single)
	}
	out := make([]string, 0, len(rawPaths))
	for _, raw := range rawPaths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
			return nil, fmt.Errorf("CDP 文件上传当前只支持本地文件路径: %s", path)
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(absolute)
		if err != nil {
			return nil, fmt.Errorf("上传文件不存在: %s", absolute)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("上传路径不能是目录: %s", absolute)
		}
		out = append(out, absolute)
	}
	return out, nil
}

func rpaDesignerStringSliceFromAny(value any) []string {
	switch typed := value.(type) {
	case []string:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(item); text != "" {
				out = append(out, text)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(fmt.Sprint(item)); text != "" && text != "<nil>" {
				out = append(out, text)
			}
		}
		return out
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return []string{}
		}
		parts := regexp.MustCompile(`[\r\n]+`).Split(text, -1)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if item := strings.TrimSpace(part); item != "" {
				out = append(out, item)
			}
		}
		return out
	default:
		return []string{}
	}
}

func rpaDesignerNodeIDForSelector(wsURL string, selector string) (int, error) {
	if strings.TrimSpace(selector) == "" {
		return 0, fmt.Errorf("DOM 查询 selector 不能为空")
	}
	rootResult, err := cdpCallWebSocket(wsURL, "DOM.getDocument", map[string]any{"depth": 1, "pierce": true})
	if err != nil {
		return 0, err
	}
	root, _ := rootResult["root"].(map[string]any)
	rootID := intFromAny(root["nodeId"])
	if rootID == 0 {
		return 0, fmt.Errorf("无法获取页面 DOM 根节点")
	}
	queryResult, err := cdpCallWebSocket(wsURL, "DOM.querySelector", map[string]any{
		"nodeId":   rootID,
		"selector": selector,
	})
	if err != nil {
		return 0, err
	}
	nodeID := intFromAny(queryResult["nodeId"])
	if nodeID == 0 {
		return 0, fmt.Errorf("未找到 DOM 节点: %s", selector)
	}
	return nodeID, nil
}

func rpaDesignerSetFileInputFilesOnTarget(debugPort int, target windowSyncTarget, expression string, files []string) error {
	if target.BrowserSession {
		return rpaDesignerSetFileInputFilesOnBrowserTarget(debugPort, target.Id, expression, files)
	}
	result, err := cdpCallWebSocket(target.WebSocketURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  true,
		"returnByValue": false,
	})
	if err != nil {
		return err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	objectID := rpaDesignerRemoteObjectID(result)
	if objectID == "" {
		return fmt.Errorf("未定位到可上传文件的 input 元素")
	}
	defer func() {
		_, _ = cdpCallWebSocket(target.WebSocketURL, "Runtime.releaseObject", map[string]any{"objectId": objectID})
	}()
	_, err = cdpCallWebSocket(target.WebSocketURL, "DOM.setFileInputFiles", map[string]any{
		"objectId": objectID,
		"files":    files,
	})
	return err
}

func rpaDesignerSetFileInputFilesOnBrowserTarget(debugPort int, targetID string, expression string, files []string) error {
	wsURL, err := cdpBrowserWebSocketURL(debugPort)
	if err != nil {
		return err
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("浏览器级 WebSocket 连接失败: %w", err)
	}
	defer conn.Close()
	nextID := 1
	send := func(method string, params map[string]any, sessionID string) (map[string]any, error) {
		id := nextID
		nextID++
		_ = conn.SetWriteDeadline(time.Now().Add(cdpPooledCommandTimeout))
		if err := conn.WriteJSON(cdpMessage{Id: id, Method: method, Params: params, SessionID: sessionID}); err != nil {
			return nil, fmt.Errorf("CDP 命令发送失败: %w", err)
		}
		deadline := time.Now().Add(cdpPooledCommandTimeout)
		for {
			_ = conn.SetReadDeadline(deadline)
			var resp cdpResponse
			if err := conn.ReadJSON(&resp); err != nil {
				return nil, fmt.Errorf("CDP 响应读取失败: %w", err)
			}
			if resp.Id != id {
				continue
			}
			if resp.Error != nil {
				return nil, fmt.Errorf("CDP 错误: %s", resp.Error.Message)
			}
			return resp.Result, nil
		}
	}
	attach, err := send("Target.attachToTarget", map[string]any{"targetId": strings.TrimSpace(targetID), "flatten": true}, "")
	if err != nil {
		return err
	}
	sessionID := strings.TrimSpace(stringFromAny(attach["sessionId"]))
	if sessionID == "" {
		return fmt.Errorf("CDP attach 未返回 sessionId")
	}
	defer func() {
		_, _ = send("Target.detachFromTarget", map[string]any{"sessionId": sessionID}, "")
	}()
	result, err := send("Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  true,
		"returnByValue": false,
	}, sessionID)
	if err != nil {
		return err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	objectID := rpaDesignerRemoteObjectID(result)
	if objectID == "" {
		return fmt.Errorf("未定位到可上传文件的 input 元素")
	}
	defer func() {
		_, _ = send("Runtime.releaseObject", map[string]any{"objectId": objectID}, sessionID)
	}()
	_, err = send("DOM.setFileInputFiles", map[string]any{
		"objectId": objectID,
		"files":    files,
	}, sessionID)
	return err
}

func rpaDesignerRemoteObjectID(result map[string]any) string {
	remote := anyMapFromAny(result["result"])
	return strings.TrimSpace(stringFromAny(remote["objectId"]))
}

func rpaDesignerFetchAsset(ctx context.Context, assetURL string) (map[string]interface{}, error) {
	assetURL = strings.TrimSpace(assetURL)
	if assetURL == "" {
		return nil, fmt.Errorf("资源 URL 不能为空")
	}
	if strings.HasPrefix(strings.ToLower(assetURL), "data:") {
		return rpaDesignerDecodeDataURL(assetURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Trace-Browser-RPA/1.0")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("资源下载失败: %s", resp.Status)
	}
	const maxBytes = 8 * 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBytes {
		return nil, fmt.Errorf("资源超过当前 Designer Runner 预览限制 8MB")
	}
	encoded := base64.StdEncoding.EncodeToString(body)
	return map[string]interface{}{
		"statusCode":        resp.StatusCode,
		"contentType":       resp.Header.Get("Content-Type"),
		"bytes":             len(body),
		"dataBase64":        encoded,
		"dataBase64Preview": rpaDesignerTruncate(encoded, 160),
		"savedToFile":       false,
	}, nil
}

func rpaDesignerDecodeDataURL(assetURL string) (map[string]interface{}, error) {
	raw := strings.TrimPrefix(assetURL, "data:")
	parts := strings.SplitN(raw, ",", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("Data URL 格式无效")
	}
	meta := parts[0]
	dataPart := parts[1]
	contentType := "text/plain"
	if prefix := strings.Split(meta, ";")[0]; strings.TrimSpace(prefix) != "" {
		contentType = prefix
	}
	var body []byte
	var err error
	if strings.Contains(strings.ToLower(meta), ";base64") {
		body, err = base64.StdEncoding.DecodeString(dataPart)
	} else {
		decoded, decodeErr := url.QueryUnescape(dataPart)
		if decodeErr != nil {
			err = decodeErr
		} else {
			body = []byte(decoded)
		}
	}
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(body)
	return map[string]interface{}{
		"statusCode":        200,
		"contentType":       contentType,
		"bytes":             len(body),
		"dataBase64":        encoded,
		"dataBase64Preview": rpaDesignerTruncate(encoded, 160),
		"savedToFile":       false,
	}, nil
}

type rpaDesignerDownloadFileInfo struct {
	Size    int64
	ModTime time.Time
}

func rpaDesignerDownloadDir() (string, error) {
	dir := filepath.Join(os.TempDir(), "Trace-Browser", "RPA-Downloads")
	return ensureRpaDesignerDownloadDir(dir)
}

func (a *App) rpaDesignerDownloadDir() (string, error) {
	if !RuntimeUsesPortableLayout(a.appRoot) {
		return rpaDesignerDownloadDir()
	}
	dir, err := ResolveManagedRuntimePath(a.appRoot, filepath.Join("data", "rpa-downloads"))
	if err != nil {
		return "", err
	}
	return ensureRpaDesignerDownloadDir(dir)
}

func ensureRpaDesignerDownloadDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建 RPA 下载目录失败: %w", err)
	}
	return dir, nil
}

func (a *App) rpaDesignerDownloadDirForMode(runCtx *rpaDesignerRunContext, saveMode string) (string, error) {
	switch strings.TrimSpace(saveMode) {
	case "workflow-downloads", "":
		return a.rpaDesignerDownloadDir()
	case "user-directory":
		dir := strings.TrimSpace(firstNonEmptyString(
			rpaDesignerSettingString(runCtx, "downloadDirectory", ""),
			rpaDesignerSettingString(runCtx, "downloadDir", ""),
		))
		if dir == "" {
			return "", fmt.Errorf("下载保存策略为用户选择位置时，请先在 Designer 设置中选择下载保存目录")
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("解析下载保存目录失败: %w", err)
		}
		if err := os.MkdirAll(absDir, 0755); err != nil {
			return "", fmt.Errorf("创建下载保存目录失败: %w", err)
		}
		info, err := os.Stat(absDir)
		if err != nil {
			return "", fmt.Errorf("读取下载保存目录失败: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("下载保存路径不是文件夹: %s", absDir)
		}
		return absDir, nil
	default:
		return "", fmt.Errorf("不支持的下载保存策略: %s", saveMode)
	}
}

func rpaDesignerWriteBase64DownloadFileToDir(dataBase64 string, filename string, contentType string, onConflict string, targetDir string) (string, error) {
	body, err := base64.StdEncoding.DecodeString(strings.TrimSpace(dataBase64))
	if err != nil {
		return "", fmt.Errorf("解码文件内容失败: %w", err)
	}
	dir := strings.TrimSpace(targetDir)
	if dir == "" {
		dir, err = rpaDesignerDownloadDir()
		if err != nil {
			return "", err
		}
	} else {
		dir, err = filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("解析导出目录失败: %w", err)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("创建导出目录失败: %w", err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			return "", fmt.Errorf("读取导出目录失败: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("导出路径不是文件夹: %s", dir)
		}
	}
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		filename = fmt.Sprintf("rpa-file-%d", time.Now().UnixNano())
	}
	if filepath.Ext(filename) == "" {
		filename += rpaDesignerExtensionFromContentType(contentType, ".bin")
	}
	target := filepath.Join(dir, filename)
	if _, err := os.Stat(target); err == nil {
		switch strings.TrimSpace(onConflict) {
		case "overwrite":
			if err := os.Remove(target); err != nil {
				return "", err
			}
		default:
			target = rpaDesignerUniquePath(target)
		}
	}
	if err := os.WriteFile(target, body, 0644); err != nil {
		return "", err
	}
	return target, nil
}

func rpaDesignerFilenameFromURL(rawURL string, fallback string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err == nil {
		name := rpaDesignerSafeFilename(filepath.Base(parsed.Path))
		if name != "" && name != "." {
			return name
		}
	}
	if strings.TrimSpace(fallback) != "" {
		return fallback
	}
	return fmt.Sprintf("asset-%d", time.Now().UnixNano())
}

func rpaDesignerExtensionFromContentType(contentType string, fallback string) string {
	lower := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch lower {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "text/html":
		return ".html"
	case "text/plain":
		return ".txt"
	case "application/json":
		return ".json"
	default:
		if fallback != "" {
			return fallback
		}
		return ".bin"
	}
}

func rpaDesignerDownloadSnapshot(dir string) map[string]rpaDesignerDownloadFileInfo {
	out := map[string]rpaDesignerDownloadFileInfo{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out[filepath.Join(dir, entry.Name())] = rpaDesignerDownloadFileInfo{
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}
	}
	return out
}

func rpaDesignerWaitDownloadedFile(ctx context.Context, dir string, before map[string]rpaDesignerDownloadFileInfo, timeoutMS int) (string, error) {
	if timeoutMS <= 0 {
		timeoutMS = 20000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err == nil {
			var newestPath string
			var newestMod time.Time
			for _, entry := range entries {
				if entry.IsDir() || rpaDesignerDownloadTempName(entry.Name()) {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				info, err := entry.Info()
				if err != nil {
					continue
				}
				previous, existed := before[path]
				changed := !existed || previous.Size != info.Size() || !previous.ModTime.Equal(info.ModTime())
				if changed && info.ModTime().After(newestMod) {
					newestPath = path
					newestMod = info.ModTime()
				}
			}
			if newestPath != "" {
				return newestPath, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("等待下载文件超时")
		}
		if err := rpaDesignerSleep(ctx, 300); err != nil {
			return "", err
		}
	}
}

func rpaDesignerDownloadTempName(name string) bool {
	value := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(value, ".crdownload") || strings.HasSuffix(value, ".tmp") || strings.HasSuffix(value, ".download")
}

func rpaDesignerRenameDownloadedFile(path string, filename string, onConflict string) (string, error) {
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		return path, nil
	}
	target := filepath.Join(filepath.Dir(path), filename)
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(target)) {
		return path, nil
	}
	if _, err := os.Stat(target); err == nil {
		switch strings.TrimSpace(onConflict) {
		case "overwrite":
			if err := os.Remove(target); err != nil {
				return "", err
			}
		default:
			target = rpaDesignerUniquePath(target)
		}
	}
	if err := os.Rename(path, target); err != nil {
		return "", err
	}
	return target, nil
}

func rpaDesignerSafeFilename(filename string) string {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "." || filename == string(filepath.Separator) {
		return ""
	}
	replacer := strings.NewReplacer("<", "_", ">", "_", ":", "_", `"`, "_", "/", "_", `\`, "_", "|", "_", "?", "_", "*", "_")
	return strings.TrimSpace(replacer.Replace(filename))
}

func rpaDesignerUniquePath(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for index := 1; index < 1000; index++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, index, ext)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext)
}

func rpaDesignerCookieParams(session *rpaDesignerTargetSession, config map[string]any) (map[string]any, error) {
	if rpaDesignerConfigBool(config, "useJson", false) {
		raw := strings.TrimSpace(rpaDesignerConfigString(config, "jsonCode", "{}"))
		if raw == "" {
			raw = "{}"
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return nil, fmt.Errorf("Cookie JSON 解析失败: %w", err)
		}
		return parsed, nil
	}
	cookieType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "get"))
	params := map[string]any{}
	targetURL := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
	if targetURL == "" && session != nil {
		targetURL = session.Target.Url
	}
	if targetURL != "" {
		params["url"] = targetURL
	}
	if name := strings.TrimSpace(rpaDesignerConfigString(config, "name", "")); name != "" {
		params["name"] = name
	}
	if path := strings.TrimSpace(rpaDesignerConfigString(config, "path", "")); path != "" {
		params["path"] = path
	}
	if domain := strings.TrimSpace(rpaDesignerConfigString(config, "domain", "")); domain != "" {
		params["domain"] = domain
	}
	if cookieType == "set" {
		if strings.TrimSpace(stringFromAny(params["name"])) == "" {
			return nil, fmt.Errorf("设置 Cookie 需要填写 name")
		}
		params["value"] = rpaDesignerConfigString(config, "value", "")
		params["secure"] = rpaDesignerConfigBool(config, "secure", false)
		params["httpOnly"] = rpaDesignerConfigBool(config, "httpOnly", false)
		if sameSite := rpaDesignerSameSiteValue(rpaDesignerConfigString(config, "sameSite", "")); sameSite != "" {
			params["sameSite"] = sameSite
		}
		if !rpaDesignerConfigBool(config, "session", false) {
			if expires := rpaDesignerCookieExpires(config); expires > 0 {
				params["expires"] = expires
			}
		}
		if strings.TrimSpace(stringFromAny(params["url"])) == "" && strings.TrimSpace(stringFromAny(params["domain"])) == "" {
			return nil, fmt.Errorf("设置 Cookie 需要填写 url 或 domain")
		}
	}
	if cookieType == "remove" {
		if strings.TrimSpace(stringFromAny(params["name"])) == "" {
			return nil, fmt.Errorf("删除 Cookie 需要填写 name")
		}
		if strings.TrimSpace(stringFromAny(params["url"])) == "" && strings.TrimSpace(stringFromAny(params["domain"])) == "" {
			return nil, fmt.Errorf("删除 Cookie 需要填写 url 或 domain")
		}
	}
	return params, nil
}

func rpaDesignerRunCookieGet(session *rpaDesignerTargetSession, config map[string]any, params map[string]any) (map[string]interface{}, error) {
	getAll := rpaDesignerConfigBool(config, "getAll", false)
	var result map[string]any
	var err error
	if getAll {
		result, err = cdpCallWebSocket(session.Target.WebSocketURL, "Network.getAllCookies", nil)
	} else {
		urlValue := strings.TrimSpace(stringFromAny(params["url"]))
		if urlValue == "" {
			urlValue = session.Target.Url
		}
		result, err = cdpCallWebSocket(session.Target.WebSocketURL, "Network.getCookies", map[string]any{"urls": []string{urlValue}})
	}
	if err != nil {
		return nil, err
	}
	cookies := rpaDesignerCookieList(result["cookies"])
	cookies = rpaDesignerFilterCookies(cookies, params, getAll)
	output := map[string]interface{}{
		"ok":      true,
		"action":  "get",
		"getAll":  getAll,
		"count":   len(cookies),
		"cookies": cookies,
	}
	if !getAll {
		if len(cookies) == 0 {
			output["value"] = ""
		} else {
			output["cookie"] = cookies[0]
			output["value"] = cookies[0]["value"]
		}
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		if getAll {
			output["variable:"+variableName] = cookies
		} else {
			output["variable:"+variableName] = output["value"]
		}
	}
	return output, nil
}

func rpaDesignerCookieList(value any) []map[string]interface{} {
	raw, ok := value.([]any)
	if !ok {
		return []map[string]interface{}{}
	}
	out := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		if mapped, ok := item.(map[string]any); ok {
			next := map[string]interface{}{}
			for key, val := range mapped {
				next[key] = val
			}
			out = append(out, next)
		}
	}
	return out
}

func rpaDesignerFilterCookies(cookies []map[string]interface{}, params map[string]any, allowPartial bool) []map[string]interface{} {
	name := strings.TrimSpace(stringFromAny(params["name"]))
	domain := strings.TrimSpace(stringFromAny(params["domain"]))
	path := strings.TrimSpace(stringFromAny(params["path"]))
	secure, hasSecure := params["secure"].(bool)
	out := make([]map[string]interface{}, 0, len(cookies))
	for _, cookie := range cookies {
		if name != "" && stringFromAny(cookie["name"]) != name {
			continue
		}
		if domain != "" && !strings.Contains(stringFromAny(cookie["domain"]), domain) {
			continue
		}
		if path != "" && stringFromAny(cookie["path"]) != path {
			continue
		}
		if allowPartial && hasSecure && boolFromAny(cookie["secure"]) != secure {
			continue
		}
		out = append(out, cookie)
	}
	return out
}

func rpaDesignerSameSiteValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict", "no_restriction", "none":
		if strings.EqualFold(strings.TrimSpace(value), "none") || strings.EqualFold(strings.TrimSpace(value), "no_restriction") {
			return "None"
		}
		return "Strict"
	case "lax":
		return "Lax"
	default:
		return ""
	}
}

func rpaDesignerCookieExpires(config map[string]any) float64 {
	value := strings.TrimSpace(rpaDesignerConfigString(config, "expirationDate", ""))
	if value == "" {
		return 0
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return number
}

type rpaDesignerKeyStroke struct {
	Sequence  string
	Key       string
	Code      string
	Text      string
	KeyCode   int
	Modifiers int
	Location  int
}

func rpaDesignerKeySequencesFromConfig(config map[string]any) []string {
	action := strings.TrimSpace(rpaDesignerConfigString(config, "action", "press-key"))
	if action == "multiple-keys" {
		text := strings.TrimSpace(rpaDesignerConfigString(config, "keysToPress", ""))
		if text == "" {
			return []string{}
		}
		parts := regexp.MustCompile(`[\r\n,]+`).Split(text, -1)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if item := strings.TrimSpace(part); item != "" {
				out = append(out, item)
			}
		}
		return out
	}
	key := strings.TrimSpace(rpaDesignerConfigString(config, "keys", ""))
	if key == "" {
		return []string{}
	}
	return []string{key}
}

func rpaDesignerParseKeySequence(sequence string) (rpaDesignerKeyStroke, bool) {
	sequence = strings.TrimSpace(sequence)
	if sequence == "" {
		return rpaDesignerKeyStroke{}, false
	}
	keyPart, modifiers := rpaDesignerKeySequenceParts(sequence)
	if keyPart == "" {
		return rpaDesignerKeyStroke{}, false
	}
	key, code, text, keyCode, ok := rpaDesignerKeyDefinition(keyPart, modifiers)
	if !ok {
		return rpaDesignerKeyStroke{}, false
	}
	location := 0
	if strings.HasPrefix(code, "Numpad") {
		location = 3
	}
	return rpaDesignerKeyStroke{
		Sequence:  sequence,
		Key:       key,
		Code:      code,
		Text:      text,
		KeyCode:   keyCode,
		Modifiers: modifiers,
		Location:  location,
	}, true
}

func rpaDesignerKeySequenceParts(sequence string) (string, int) {
	parts := strings.Split(sequence, "+")
	modifiers := 0
	keyPart := ""
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		switch strings.ToLower(item) {
		case "ctrl", "control":
			modifiers |= 2
		case "alt", "option":
			modifiers |= 1
		case "meta", "cmd", "command", "win", "windows":
			modifiers |= 4
		case "shift":
			modifiers |= 8
		default:
			keyPart = item
		}
	}
	if keyPart == "" {
		keyPart = strings.TrimSpace(parts[len(parts)-1])
	}
	return keyPart, modifiers
}

func rpaDesignerKeyStrokeFromConfig(config map[string]any, sequence string) (rpaDesignerKeyStroke, bool) {
	stroke, ok := rpaDesignerParseKeySequence(sequence)
	if !ok {
		keyPart, modifiers := rpaDesignerKeySequenceParts(sequence)
		code := strings.TrimSpace(rpaDesignerConfigString(config, "code", ""))
		keyCode := rpaDesignerConfigInt(config, "keyCode", 0)
		rawKey := strings.TrimSpace(rpaDesignerConfigString(config, "rawKey", ""))
		if code == "" && keyCode <= 0 && rawKey == "" {
			return rpaDesignerKeyStroke{}, false
		}
		key := rawKey
		if key == "" {
			key = strings.TrimSpace(keyPart)
		}
		if key == "" {
			key = code
		}
		text := ""
		if modifiers&7 == 0 && utf8.RuneCountInString(key) == 1 {
			text = key
		}
		stroke = rpaDesignerKeyStroke{
			Sequence:  strings.TrimSpace(sequence),
			Key:       key,
			Code:      code,
			Text:      text,
			KeyCode:   keyCode,
			Modifiers: modifiers,
		}
	}

	code := strings.TrimSpace(rpaDesignerConfigString(config, "code", ""))
	if code != "" {
		stroke.Code = code
	}
	if keyCode := rpaDesignerConfigInt(config, "keyCode", 0); keyCode > 0 {
		stroke.KeyCode = keyCode
	}
	location := rpaDesignerConfigInt(config, "keyLocation", stroke.Location)
	if location > 0 {
		stroke.Location = location
	}
	rawKey := strings.TrimSpace(rpaDesignerConfigString(config, "rawKey", ""))
	if rawKey != "" && !rpaDesignerIsModifierKey(rawKey) {
		stroke.Key = rawKey
		if stroke.Modifiers&7 == 0 && utf8.RuneCountInString(rawKey) == 1 {
			stroke.Text = rawKey
		}
	}
	if strings.HasPrefix(stroke.Code, "Numpad") && stroke.Location == 0 {
		stroke.Location = 3
	}
	return stroke, stroke.Key != "" || stroke.Code != "" || stroke.KeyCode > 0
}

func rpaDesignerIsModifierKey(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "shift", "shiftleft", "shiftright", "control", "ctrl", "controlleft", "controlright", "alt", "altleft", "altright", "meta", "metaleft", "metaright", "os":
		return true
	default:
		return false
	}
}

func rpaDesignerRecordedKeyConfigEnabled(config map[string]any) bool {
	if config == nil {
		return false
	}
	if strings.TrimSpace(rpaDesignerConfigString(config, "action", "press-key")) == "multiple-keys" {
		return false
	}
	return strings.TrimSpace(rpaDesignerConfigString(config, "code", "")) != "" ||
		strings.TrimSpace(rpaDesignerConfigString(config, "rawKey", "")) != "" ||
		rpaDesignerConfigInt(config, "keyCode", 0) > 0 ||
		rpaDesignerConfigInt(config, "keyLocation", 0) > 0
}

func rpaDesignerParseKeySequenceWithConfig(config map[string]any, sequence string) (rpaDesignerKeyStroke, bool) {
	if rpaDesignerRecordedKeyConfigEnabled(config) {
		return rpaDesignerKeyStrokeFromConfig(config, sequence)
	}
	return rpaDesignerParseKeySequence(sequence)
}

func rpaDesignerKeyDefinition(value string, modifiers int) (string, string, string, int, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return "", "", "", 0, false
	}
	aliases := map[string]string{
		"esc":            "Escape",
		"escape":         "Escape",
		"enter":          "Enter",
		"return":         "Enter",
		"space":          "Space",
		"spacebar":       "Space",
		"del":            "Delete",
		"delete":         "Delete",
		"ins":            "Insert",
		"insert":         "Insert",
		"pgup":           "PageUp",
		"pageup":         "PageUp",
		"pgdn":           "PageDown",
		"pagedown":       "PageDown",
		"left":           "ArrowLeft",
		"right":          "ArrowRight",
		"up":             "ArrowUp",
		"down":           "ArrowDown",
		"printscreen":    "PrintScreen",
		"prtsc":          "PrintScreen",
		"prtscr":         "PrintScreen",
		"pause":          "Pause",
		"break":          "Pause",
		"contextmenu":    "ContextMenu",
		"context-menu":   "ContextMenu",
		"menu":           "ContextMenu",
		"apps":           "ContextMenu",
		"caps":           "CapsLock",
		"capslock":       "CapsLock",
		"numlock":        "NumLock",
		"scrolllock":     "ScrollLock",
		"minus":          "Minus",
		"dash":           "Minus",
		"equal":          "Equal",
		"equals":         "Equal",
		"plus":           "Equal",
		"comma":          "Comma",
		"period":         "Period",
		"dot":            "Period",
		"slash":          "Slash",
		"forwardslash":   "Slash",
		"backslash":      "Backslash",
		"semicolon":      "Semicolon",
		"quote":          "Quote",
		"apostrophe":     "Quote",
		"backquote":      "Backquote",
		"grave":          "Backquote",
		"bracketleft":    "BracketLeft",
		"leftbracket":    "BracketLeft",
		"bracketright":   "BracketRight",
		"rightbracket":   "BracketRight",
		"numpadenter":    "NumpadEnter",
		"numpadadd":      "NumpadAdd",
		"numpadplus":     "NumpadAdd",
		"numpadsubtract": "NumpadSubtract",
		"numpadminus":    "NumpadSubtract",
		"numpadmultiply": "NumpadMultiply",
		"numpaddivide":   "NumpadDivide",
		"numpaddecimal":  "NumpadDecimal",
	}
	if alias, ok := aliases[strings.ToLower(raw)]; ok {
		raw = alias
	}
	special := map[string]struct {
		key       string
		code      string
		text      string
		shiftText string
		keyCode   int
	}{
		"Enter":          {"Enter", "Enter", "\r", "", 13},
		"Escape":         {"Escape", "Escape", "", "", 27},
		"Backspace":      {"Backspace", "Backspace", "", "", 8},
		"Tab":            {"Tab", "Tab", "\t", "", 9},
		"Space":          {" ", "Space", " ", "", 32},
		"Delete":         {"Delete", "Delete", "", "", 46},
		"Insert":         {"Insert", "Insert", "", "", 45},
		"ArrowLeft":      {"ArrowLeft", "ArrowLeft", "", "", 37},
		"ArrowUp":        {"ArrowUp", "ArrowUp", "", "", 38},
		"ArrowRight":     {"ArrowRight", "ArrowRight", "", "", 39},
		"ArrowDown":      {"ArrowDown", "ArrowDown", "", "", 40},
		"Home":           {"Home", "Home", "", "", 36},
		"End":            {"End", "End", "", "", 35},
		"PageUp":         {"PageUp", "PageUp", "", "", 33},
		"PageDown":       {"PageDown", "PageDown", "", "", 34},
		"PrintScreen":    {"PrintScreen", "PrintScreen", "", "", 44},
		"Pause":          {"Pause", "Pause", "", "", 19},
		"ContextMenu":    {"ContextMenu", "ContextMenu", "", "", 93},
		"CapsLock":       {"CapsLock", "CapsLock", "", "", 20},
		"NumLock":        {"NumLock", "NumLock", "", "", 144},
		"ScrollLock":     {"ScrollLock", "ScrollLock", "", "", 145},
		"Minus":          {"-", "Minus", "-", "_", 189},
		"Equal":          {"=", "Equal", "=", "+", 187},
		"Comma":          {",", "Comma", ",", "<", 188},
		"Period":         {".", "Period", ".", ">", 190},
		"Slash":          {"/", "Slash", "/", "?", 191},
		"Backslash":      {"\\", "Backslash", "\\", "|", 220},
		"Semicolon":      {";", "Semicolon", ";", ":", 186},
		"Quote":          {"'", "Quote", "'", "\"", 222},
		"Backquote":      {"`", "Backquote", "`", "~", 192},
		"BracketLeft":    {"[", "BracketLeft", "[", "{", 219},
		"BracketRight":   {"]", "BracketRight", "]", "}", 221},
		"NumpadEnter":    {"Enter", "NumpadEnter", "\r", "", 13},
		"NumpadAdd":      {"+", "NumpadAdd", "+", "", 107},
		"NumpadSubtract": {"-", "NumpadSubtract", "-", "", 109},
		"NumpadMultiply": {"*", "NumpadMultiply", "*", "", 106},
		"NumpadDivide":   {"/", "NumpadDivide", "/", "", 111},
		"NumpadDecimal":  {".", "NumpadDecimal", ".", "", 110},
	}
	for number := 0; number <= 9; number++ {
		key := fmt.Sprintf("Numpad%d", number)
		special[key] = struct {
			key       string
			code      string
			text      string
			shiftText string
			keyCode   int
		}{strconv.Itoa(number), key, strconv.Itoa(number), "", 96 + number}
	}
	if def, ok := special[raw]; ok {
		key := def.key
		text := def.text
		if modifiers&8 != 0 && def.shiftText != "" {
			key = def.shiftText
			text = def.shiftText
		}
		if modifiers&7 != 0 {
			text = ""
		}
		return key, def.code, text, def.keyCode, true
	}
	if matched, _ := regexp.MatchString(`^F([1-9]|1[0-9]|2[0-4])$`, raw); matched {
		number, _ := strconv.Atoi(strings.TrimPrefix(raw, "F"))
		return raw, raw, "", 111 + number, true
	}
	runes := []rune(raw)
	if len(runes) != 1 {
		return "", "", "", 0, false
	}
	ch := runes[0]
	if ch >= 'a' && ch <= 'z' {
		keyCode := int(ch - 'a' + 'A')
		text := string(ch)
		if modifiers&8 != 0 {
			text = strings.ToUpper(text)
		}
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Key" + strings.ToUpper(string(ch)), text, keyCode, true
	}
	if ch >= 'A' && ch <= 'Z' {
		keyCode := int(ch)
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Key" + string(ch), text, keyCode, true
	}
	if ch >= '0' && ch <= '9' {
		keyCode := int(ch)
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Digit" + string(ch), text, keyCode, true
	}
	if ch >= 32 && ch <= 126 {
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "", text, int(ch), true
	}
	return "", "", "", 0, false
}

func rpaDesignerDispatchKey(ctx context.Context, debugPort int, target windowSyncTarget, stroke rpaDesignerKeyStroke, pressMS int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base := map[string]any{
		"key":                   stroke.Key,
		"code":                  stroke.Code,
		"windowsVirtualKeyCode": stroke.KeyCode,
		"nativeVirtualKeyCode":  stroke.KeyCode,
		"modifiers":             stroke.Modifiers,
	}
	if stroke.Location == 3 || strings.HasPrefix(stroke.Code, "Numpad") {
		base["isKeypad"] = true
	}
	down := cloneAnyMap(base)
	down["type"] = "rawKeyDown"
	if stroke.Text != "" && stroke.Modifiers&7 == 0 {
		down["text"] = stroke.Text
		down["unmodifiedText"] = stroke.Text
	}
	if _, err := rpaDesignerCallTarget(debugPort, target, "Input.dispatchKeyEvent", down); err != nil {
		return err
	}
	if pressMS > 0 {
		if err := rpaDesignerSleep(ctx, pressMS); err != nil {
			return err
		}
	}
	if stroke.Text != "" && stroke.Modifiers&7 == 0 {
		charEvent := cloneAnyMap(base)
		charEvent["type"] = "char"
		charEvent["text"] = stroke.Text
		charEvent["unmodifiedText"] = stroke.Text
		if _, err := rpaDesignerCallTarget(debugPort, target, "Input.dispatchKeyEvent", charEvent); err != nil {
			return err
		}
	}
	up := cloneAnyMap(base)
	up["type"] = "keyUp"
	_, err := rpaDesignerCallTarget(debugPort, target, "Input.dispatchKeyEvent", up)
	return err
}

func rpaDesignerNodeLabel(node rpaDesignerWorkflowNode) string {
	if strings.TrimSpace(node.Label) != "" {
		return strings.TrimSpace(node.Label)
	}
	if strings.TrimSpace(node.Type) != "" {
		return strings.TrimSpace(node.Type)
	}
	return strings.TrimSpace(node.ID)
}

func rpaDesignerConfigString(config map[string]any, key string, fallback string) string {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return fallback
		}
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return fmt.Sprint(typed)
	}
}

func rpaDesignerConfigInt(config map[string]any, key string, fallback int) int {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return fallback
		}
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fallback
		}
		return int(number)
	default:
		return fallback
	}
}

func rpaDesignerConfigFloat(config map[string]any, key string, fallback float64) float64 {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return fallback
		}
		return parsed
	default:
		return fallback
	}
}

func rpaDesignerConfigBool(config map[string]any, key string, fallback bool) bool {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "1", "yes", "y", "on":
			return true
		case "false", "0", "no", "n", "off":
			return false
		default:
			return fallback
		}
	case float64:
		return typed != 0
	case int:
		return typed != 0
	default:
		return fallback
	}
}

func rpaDesignerMapFromAny(value any) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{"ok": true}
	}
	if raw, ok := value.(map[string]interface{}); ok {
		return raw
	}
	return map[string]interface{}{"ok": true, "value": value}
}

func rpaDesignerOptionalMapFromAny(value any) map[string]interface{} {
	if raw, ok := value.(map[string]interface{}); ok {
		return raw
	}
	return map[string]interface{}{}
}

func rpaDesignerPlainMapFromAny(value any) map[string]interface{} {
	out, _ := rpaDesignerPlainMapFromAnyOK(value)
	return out
}

func rpaDesignerPlainMapFromAnyOK(value any) (map[string]interface{}, bool) {
	if raw, ok := value.(map[string]interface{}); ok {
		return raw, true
	}
	if raw, ok := value.(map[string]any); ok {
		out := map[string]interface{}{}
		for key, val := range raw {
			out[key] = val
		}
		return out, true
	}
	return map[string]interface{}{}, false
}

func rpaDesignerOptionalAnyMap(value any) map[string]any {
	if raw, ok := value.(map[string]any); ok {
		return raw
	}
	if raw, ok := value.(map[string]interface{}); ok {
		out := map[string]any{}
		for key, val := range raw {
			out[key] = val
		}
		return out
	}
	return map[string]any{}
}

func rpaDesignerOutputOK(output map[string]interface{}) bool {
	if output == nil {
		return true
	}
	if value, ok := output["ok"]; ok {
		return boolFromAny(value)
	}
	return true
}

func rpaDesignerOutputError(output map[string]interface{}, fallback string) string {
	if output == nil {
		return fallback
	}
	if text := strings.TrimSpace(stringFromAny(output["error"])); text != "" {
		return text
	}
	if text := strings.TrimSpace(stringFromAny(output["message"])); text != "" {
		return text
	}
	return fallback
}

func rpaDesignerHeadersFromConfig(value any, runCtx *rpaDesignerRunContext) map[string]string {
	headers := map[string]string{}
	if mapped, ok := rpaDesignerPlainMapFromAnyOK(value); ok {
		for key, raw := range mapped {
			name := strings.TrimSpace(key)
			if name == "" {
				continue
			}
			headers[name] = rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(raw, runCtx))
		}
		return headers
	}
	items := rpaDesignerMapList(value)
	for _, raw := range items {
		key := strings.TrimSpace(firstNonEmptyString(raw["name"], raw["key"], raw["header"]))
		if key == "" {
			continue
		}
		headers[key] = rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(rpaDesignerFirstConfiguredValue(raw["value"], raw["val"]), runCtx))
	}
	return headers
}

func firstNonEmptyString(values ...any) string {
	for _, value := range values {
		text := strings.TrimSpace(stringFromAny(value))
		if text != "" {
			return text
		}
	}
	return ""
}

func rpaDesignerFirstConfiguredValue(values ...any) any {
	for _, value := range values {
		if value == nil {
			continue
		}
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		return value
	}
	return ""
}

func rpaDesignerMarshalJSON(value any, fallback string) string {
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return fallback
	}
	return string(data)
}

func rpaDesignerJSONLiteral(value any) string {
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return "null"
	}
	return string(data)
}

func rpaDesignerTruncate(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max]
}

func intFromAny(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		number, _ := strconv.Atoi(strings.TrimSpace(typed))
		return number
	default:
		return 0
	}
}

func (a *App) rpaDesignerSessionForProfile(profileID string) (rpaDesignerTargetSession, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return rpaDesignerTargetSession{}, fmt.Errorf("缺少实例 ID")
	}
	rpaDesignerSessions.mu.Lock()
	session, ok := rpaDesignerSessions.sessions[profileID]
	rpaDesignerSessions.mu.Unlock()
	if ok && session.DebugPort > 0 && (strings.TrimSpace(session.Target.WebSocketURL) != "" || session.Target.BrowserSession) {
		if canConnectDebugPort(session.DebugPort, 250*time.Millisecond) {
			return session, nil
		}
		rpaDesignerSessions.mu.Lock()
		delete(rpaDesignerSessions.sessions, profileID)
		rpaDesignerSessions.mu.Unlock()
		a.revokeRpaAssistantGroundingProfile(profileID)
	}

	debugPort, err := a.getDebugPort(profileID)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	target, err := activeWindowSyncTargetForPort(debugPort)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	session = rpaDesignerTargetSession{
		ProfileID:           profileID,
		DebugPort:           debugPort,
		LifecycleGeneration: nextRpaDesignerSessionGeneration(),
		Target:              target,
		TargetURL:           target.Url,
	}
	if !storeRpaDesignerSession(session) {
		return rpaDesignerTargetSession{}, fmt.Errorf("RPA Designer 会话已更新，请重试")
	}
	return session, nil
}

func storeRpaDesignerSession(session rpaDesignerTargetSession) bool {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	if session.LifecycleGeneration == 0 {
		if current := rpaDesignerSessions.sessions[session.ProfileID]; current.LifecycleGeneration != 0 {
			session.LifecycleGeneration = current.LifecycleGeneration
		} else {
			rpaDesignerSessions.sequence++
			session.LifecycleGeneration = rpaDesignerSessions.sequence
		}
	}
	if current := rpaDesignerSessions.sessions[session.ProfileID]; current.LifecycleGeneration > session.LifecycleGeneration {
		return false
	}
	rpaDesignerSessions.sessions[session.ProfileID] = session
	return true
}

func rpaDesignerSessionIsCurrent(session rpaDesignerTargetSession) bool {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	return rpaDesignerSessionIsCurrentLocked(session)
}

func rpaDesignerSessionIsCurrentLocked(session rpaDesignerTargetSession) bool {
	current, ok := rpaDesignerSessions.sessions[session.ProfileID]
	return ok && current.LifecycleGeneration == session.LifecycleGeneration && current.Target.Id == session.Target.Id
}

func currentRpaDesignerSession(profileID string) (rpaDesignerTargetSession, bool) {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	session, ok := rpaDesignerSessions.sessions[profileID]
	return session, ok
}

func nextRpaDesignerSessionGeneration() uint64 {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	rpaDesignerSessions.sequence++
	return rpaDesignerSessions.sequence
}

func rpaDesignerSessionInfo(session rpaDesignerTargetSession) *RpaDesignerSessionInfo {
	return &RpaDesignerSessionInfo{
		ProfileID:      session.ProfileID,
		ProfileName:    session.ProfileName,
		DebugPort:      session.DebugPort,
		TargetID:       session.Target.Id,
		TargetURL:      session.Target.Url,
		Title:          session.Target.Title,
		Connected:      session.DebugPort > 0 && strings.TrimSpace(session.Target.WebSocketURL) != "",
		SelectorActive: session.SelectorActive,
		RecorderActive: session.RecorderActive,
	}
}

func rpaDesignerReusableTargetForRunningProfile(debugPort int, targetURL string) (windowSyncTarget, error) {
	if debugPort <= 0 {
		return windowSyncTarget{}, fmt.Errorf("CDP debug port 无效")
	}
	targets, err := pageWebSocketTargets(debugPort)
	if err != nil {
		return windowSyncTarget{}, err
	}
	if rpaDesignerURLInjectable(targetURL) && targetURL != "about:blank" {
		if target := findWindowSyncTargetByURL(targets, targetURL); strings.TrimSpace(target.Id) != "" {
			if err := activateWindowSyncTarget(debugPort, target); err != nil {
				return windowSyncTarget{}, err
			}
			return target, nil
		}
	}
	if active, err := activeWindowSyncTargetForPort(debugPort); err == nil && rpaDesignerTargetInjectable(active) {
		return active, nil
	}
	for _, target := range targets {
		if rpaDesignerTargetInjectable(target) {
			if err := activateWindowSyncTarget(debugPort, target); err != nil {
				return windowSyncTarget{}, err
			}
			return target, nil
		}
	}
	return windowSyncTarget{}, fmt.Errorf("运行中的实例没有可注入页面，请先在实例中打开一个普通网页")
}

func rpaDesignerTargetForURL(debugPort int, targetURL string) (windowSyncTarget, error) {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		targets, err := pageWebSocketTargets(debugPort)
		if err != nil {
			lastErr = err
		} else {
			if target := findWindowSyncTargetByURL(targets, targetURL); strings.TrimSpace(target.Id) != "" {
				if err := activateWindowSyncTarget(debugPort, target); err != nil {
					return windowSyncTarget{}, err
				}
				return target, nil
			}
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}

	target, err := createWindowSyncTarget(debugPort, targetURL)
	if err != nil {
		if lastErr != nil {
			return windowSyncTarget{}, lastErr
		}
		return windowSyncTarget{}, err
	}
	if err := activateWindowSyncTarget(debugPort, target); err != nil {
		return windowSyncTarget{}, err
	}
	return target, nil
}

func (a *App) ensureRpaDesignerInjectableTarget(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error) {
	if session.DebugPort <= 0 {
		return session, fmt.Errorf("CDP debug port 无效")
	}
	if rpaDesignerTargetInjectable(session.Target) && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		storeRpaDesignerSession(session)
		return session, nil
	}

	targetURL := strings.TrimSpace(session.TargetURL)
	if targetURL == "" || !rpaDesignerURLInjectable(targetURL) {
		targetURL = "about:blank"
	}
	target, err := rpaDesignerTargetForURL(session.DebugPort, targetURL)
	if err != nil {
		return session, err
	}
	if !rpaDesignerTargetInjectable(target) {
		target, err = createWindowSyncTarget(session.DebugPort, "about:blank")
		if err != nil {
			return session, err
		}
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return session, err
		}
	}
	session.Target = target
	session.TargetURL = targetURL
	storeRpaDesignerSession(session)
	return session, nil
}

func cdpEvaluateRpaDesignerScript(wsURL string, expression string) (map[string]any, error) {
	result, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return result, nil
}

func rpaDesignerExceptionDetailsText(details any) string {
	raw, ok := details.(map[string]any)
	if !ok {
		data, _ := json.Marshal(details)
		return string(data)
	}
	if exception, ok := raw["exception"].(map[string]any); ok {
		if description := strings.TrimSpace(stringFromAny(exception["description"])); description != "" {
			return description
		}
		if text := strings.TrimSpace(stringFromAny(exception["value"])); text != "" {
			return text
		}
	}
	if text := strings.TrimSpace(stringFromAny(raw["text"])); text != "" {
		return text
	}
	data, _ := json.Marshal(raw)
	return string(data)
}

func rpaDesignerTargetInjectable(target windowSyncTarget) bool {
	hasEndpoint := strings.TrimSpace(target.WebSocketURL) != "" || target.BrowserSession
	return strings.TrimSpace(target.Id) != "" &&
		hasEndpoint &&
		rpaDesignerURLInjectable(target.Url)
}

func rpaDesignerURLInjectable(rawURL string) bool {
	value := strings.TrimSpace(strings.ToLower(rawURL))
	if value == "" {
		return false
	}
	blockedPrefixes := []string{
		"chrome://",
		"edge://",
		"brave://",
		"vivaldi://",
		"opera://",
		"devtools://",
		"chrome-extension://",
		"chrome-search://",
	}
	for _, prefix := range blockedPrefixes {
		if strings.HasPrefix(value, prefix) {
			return false
		}
	}
	return true
}

func normalizeRpaDesignerURL(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		return "about:blank"
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "about:") {
		return value
	}
	return "https://" + value
}

func runtimeEvaluateValue(result map[string]any) any {
	if result == nil {
		return nil
	}
	remote, ok := result["result"].(map[string]any)
	if !ok {
		return nil
	}
	return remote["value"]
}

func rpaElementSelectorResultFromMap(value map[string]any) *RpaElementSelectorResult {
	if value == nil {
		return &RpaElementSelectorResult{Picked: false}
	}
	return &RpaElementSelectorResult{
		Picked:             boolFromAny(value["picked"]),
		TagName:            stringFromAny(value["tagName"]),
		Text:               stringFromAny(value["text"]),
		CSSSelector:        stringFromAny(value["cssSelector"]),
		XPath:              stringFromAny(value["xpath"]),
		Attributes:         stringMapFromAny(value["attributes"]),
		FrameURL:           stringFromAny(value["frameUrl"]),
		PageURL:            stringFromAny(value["pageUrl"]),
		PageTitle:          stringFromAny(value["pageTitle"]),
		TargetID:           stringFromAny(value["targetId"]),
		TargetURL:          stringFromAny(value["targetUrl"]),
		TargetTitle:        stringFromAny(value["targetTitle"]),
		TargetType:         stringFromAny(value["targetType"]),
		CoordinateSpace:    stringFromAny(value["coordinateSpace"]),
		BoundingRect:       anyMapFromAny(value["boundingRect"]),
		SelectorCandidates: anyMapSliceFromAny(value["selectorCandidates"]),
		FramePath:          anyMapSliceFromAny(value["framePath"]),
		ShadowPath:         anyMapSliceFromAny(value["shadowPath"]),
		SelectorAction:     anyMapFromAny(value["selectorAction"]),
		StabilityScore:     intFromAnyWithDefault(value["stabilityScore"], 0),
		ListData:           anyMapFromAny(value["listData"]),
	}
}

func stringFromAny(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func boolFromAny(value any) bool {
	if result, ok := value.(bool); ok {
		return result
	}
	return false
}

func stringMapFromAny(value any) map[string]string {
	out := make(map[string]string)
	raw, ok := value.(map[string]any)
	if !ok {
		return out
	}
	for key, val := range raw {
		if text, ok := val.(string); ok {
			out[key] = text
		}
	}
	return out
}

func anyMapFromAny(value any) map[string]any {
	raw, ok := value.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return raw
}

func anyMapSliceFromAny(value any) []map[string]any {
	switch typed := value.(type) {
	case []map[string]any:
		out := make([]map[string]any, len(typed))
		copy(out, typed)
		return out
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(map[string]any); ok {
				out = append(out, mapped)
			}
		}
		return out
	default:
		return []map[string]any{}
	}
}

func rpaElementSelectorInjectionScript(selectorMode string, selectorContext string) string {
	selectorContext = rpaDesignerSelectorRuntimeContext(selectorContext)
	return fmt.Sprintf(`(() => {
  if (window.__lemonRpaSelectorStop) {
    try { window.__lemonRpaSelectorStop(); } catch (_) {
      try {
        document.querySelectorAll('#__lemon-rpa-selector-box, #__lemon-rpa-selector-tip, #__lemon-rpa-selector-style, .__lemon-rpa-list-box').forEach(node => node.remove());
      } catch (_) {}
      window.__lemonRpaSelectorStop = null;
    }
  }
  try {
    document.querySelectorAll('#__lemon-rpa-selector-box, #__lemon-rpa-selector-tip, #__lemon-rpa-selector-style, .__lemon-rpa-list-box').forEach(node => node.remove());
  } catch (_) {}
  window.__lemonRpaSelectorResult = { picked: false };

  const selectorMode = %s;
  const selectorContextText = %s;
  let selectorContext = {};
  try { selectorContext = selectorContextText ? JSON.parse(selectorContextText) : {}; } catch (_) {}

  const style = document.createElement('style');
  style.id = '__lemon-rpa-selector-style';
  style.textContent = [
    '#__lemon-rpa-selector-box {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'border: 2px solid #22c55e;',
    'background: rgba(34, 197, 94, 0.12);',
    'box-shadow: 0 0 0 99999px rgba(15, 23, 42, 0.16);',
    'border-radius: 4px;',
    'display: none;',
    '}',
    '.__lemon-rpa-list-box {',
    'position: fixed;',
    'z-index: 2147483646;',
    'pointer-events: none;',
    'box-sizing: border-box;',
    'border-radius: 2px;',
    '}',
    '.__lemon-rpa-list-candidate { border: 2px solid #fbbf24; background: rgba(251, 191, 36, 0.10); }',
    '.__lemon-rpa-list-root { border: 2px dashed #2563eb; background: rgba(37, 99, 235, 0.04); }',
    '.__lemon-rpa-list-field { border: 2px solid #ef4444; background: rgba(239, 68, 68, 0.06); }',
    '.__lemon-rpa-iframe-shield {',
    'position: fixed;',
    'z-index: 2147483645;',
    'pointer-events: auto;',
    'background: transparent;',
    'cursor: crosshair;',
    '}',
    '#__lemon-rpa-selector-tip {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'max-width: 420px;',
    'padding: 6px 8px;',
    'border-radius: 6px;',
    'background: #0f172a;',
    'color: #f8fafc;',
    'font: 12px/1.4 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;',
    'display: none;',
    '}'
  ].join('\n');
  document.documentElement.appendChild(style);

  const box = document.createElement('div');
  box.id = '__lemon-rpa-selector-box';
  const tip = document.createElement('div');
  tip.id = '__lemon-rpa-selector-tip';
  document.documentElement.appendChild(box);
  document.documentElement.appendChild(tip);
  const listBoxes = [];
  const selectorCleanups = [];
  const iframeCaptureShields = [];
  let iframeCaptureShieldTimer = null;
  let selectorPaused = false;

  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');

  function textOf(el) {
    return (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 160);
  }

  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }

  function queryRootFor(el) {
    if (!el || !el.getRootNode) return document;
    const root = el.getRootNode();
    return root && root.querySelectorAll ? root : (el.ownerDocument || document);
  }

  function elementOwnerDocument(el) {
    return (el && el.ownerDocument) || document;
  }

  function queryCount(root, selector) {
    try {
      return root.querySelectorAll(selector).length;
    } catch (_) {
      return 0;
    }
  }

  function cssSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    const root = queryRootFor(el);
    const turnstileSelector = turnstileHostSelector(el, root);
    if (turnstileSelector) return turnstileSelector;
    if (el.id) {
      const idSelector = '#' + cssEscape(el.id);
      if (queryCount(root, idSelector) <= 1) return idSelector;
    }
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== elementOwnerDocument(el).documentElement) {
      let part = node.tagName.toLowerCase();
      const stableAttrs = ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'type'];
      for (const attr of stableAttrs) {
        const value = node.getAttribute(attr);
        if (value) {
          part += '[' + attr + '="' + String(value).replace(/"/g, '\\"') + '"]';
          break;
        }
      }
      if (node.classList && node.classList.length > 0 && !part.includes('[')) {
        part += '.' + Array.from(node.classList).slice(0, 2).map(cssEscape).join('.');
      }
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      const candidate = parts.join(' > ');
      try {
        if (root.querySelectorAll(candidate).length === 1) return candidate;
      } catch (_) {}
      node = parent;
    }
    return parts.join(' > ');
  }

  function clearListBoxes() {
    while (listBoxes.length > 0) {
      const item = listBoxes.pop();
      try { item.remove(); } catch (_) {}
    }
  }

  function drawListBoxes(elements, kind, append) {
    if (!append) clearListBoxes();
    for (const element of Array.from(elements || []).slice(0, 200)) {
      if (!element || !element.getBoundingClientRect) continue;
      const rect = element.getBoundingClientRect();
      const offset = frameOffsetFor(elementOwnerDocument(element));
      const item = document.createElement('div');
      item.className = '__lemon-rpa-list-box __lemon-rpa-list-' + kind;
      item.style.left = (rect.left + offset.x) + 'px';
      item.style.top = (rect.top + offset.y) + 'px';
      item.style.width = Math.max(rect.width, 1) + 'px';
      item.style.height = Math.max(rect.height, 1) + 'px';
      document.documentElement.appendChild(item);
      listBoxes.push(item);
    }
  }

  function elementSignature(el) {
    if (!el || !el.tagName) return '';
    let signature = el.tagName.toLowerCase();
    for (const attr of ['data-testid', 'data-test', 'data-cy', 'role']) {
      const value = el.getAttribute(attr);
      if (value) return signature + '[' + attr + '="' + String(value).replace(/"/g, '\\"') + '"]';
    }
    const classes = Array.from(el.classList || []).filter(name => !/^(__lemon|active|selected|hover|focus)/i.test(name)).slice(0, 2);
    if (classes.length) signature += '.' + classes.map(cssEscape).join('.');
    return signature;
  }

  function relativeSelector(el, root) {
    if (!el || !root) return '';
    if (el === root) return ':scope';
    const parts = [];
    let node = el;
    while (node && node !== root && node.nodeType === 1) {
      let part = elementSignature(node) || node.tagName.toLowerCase();
      const parent = node.parentElement;
      if (parent) {
        const matches = Array.from(parent.children).filter(child => {
          try { return child.matches(part); } catch (_) { return child.tagName === node.tagName; }
        });
        if (matches.length > 1) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(' > ');
  }

  function listSelectorForItems(items) {
    if (!items || !items.length) return '';
    const first = items[0];
    const parent = first.parentElement;
    if (!parent) return cssSelector(first);
    return cssSelector(parent) + ' > ' + elementSignature(first);
  }

  function detectList(target) {
    let candidate = target;
    let depth = 0;
    while (candidate && candidate.parentElement && candidate.tagName !== 'BODY' && depth < 18) {
      const parent = candidate.parentElement;
      const signature = elementSignature(candidate);
      let siblings = [];
      try { siblings = Array.from(parent.children).filter(child => child.matches(signature)); } catch (_) {
        siblings = Array.from(parent.children).filter(child => child.tagName === candidate.tagName);
      }
      if (siblings.length >= 2) {
        const selector = listSelectorForItems(siblings);
        return { item: candidate, items: siblings, selector, count: siblings.length };
      }
      candidate = parent;
      depth += 1;
    }
    return { item: target, items: [target], selector: cssSelector(target), count: 1 };
  }

  function contextListItems() {
    const selector = String(selectorContext.itemSelector || '').trim();
    if (!selector) return [];
    try { return Array.from(document.querySelectorAll(selector)); } catch (_) { return []; }
  }

  function fieldElementsFor(target) {
    const items = contextListItems();
    if (!items.length) return { items: [], relative: '', elements: [] };
    const root = items.find(item => item === target || item.contains(target));
    if (!root) return { items, relative: '', elements: [] };
    const relative = relativeSelector(target, root);
    const elements = items.map(item => relative === ':scope' ? item : item.querySelector(relative)).filter(Boolean);
    return { items, relative, elements };
  }

  function drawFieldMode(target) {
    const roots = contextListItems();
    drawListBoxes(roots, 'root');
    for (const field of Array.isArray(selectorContext.fields) ? selectorContext.fields : []) {
      const relative = String(field.relativeSelector || '').trim();
      if (!relative) continue;
      const elements = roots.map(item => relative === ':scope' ? item : item.querySelector(relative)).filter(Boolean);
      drawListBoxes(elements, 'field', true);
    }
    if (!target) return { items: roots, relative: '', elements: [] };
    const detected = fieldElementsFor(target);
    drawListBoxes(detected.elements, 'candidate', true);
    return detected;
  }

  function xpath(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '//*[@id="' + el.id.replace(/"/g, '\\"') + '"]';
    const parts = [];
    let node = el;
    const doc = elementOwnerDocument(el);
    while (node && node.nodeType === 1 && node !== doc.documentElement) {
      parts.unshift(node.tagName.toLowerCase() + '[' + nthOfType(node) + ']');
      node = node.parentElement;
    }
    return '/' + [doc.documentElement.tagName.toLowerCase(), ...parts].join('/');
  }

  function attributesOf(el) {
    const out = {};
    if (!el || !el.attributes) return out;
    for (const attr of Array.from(el.attributes)) {
      out[attr.name] = attr.value;
    }
    return out;
  }

  function formMetadataFor(el) {
    if (!el || el.nodeType !== 1) return {};
    const tag = String(el.tagName || '').toLowerCase();
    const role = String(el.getAttribute && el.getAttribute('role') || '').toLowerCase();
    const inputType = tag === 'input' ? String(el.getAttribute('type') || 'text').toLowerCase() : '';
    const isContentEditable = Boolean(el.isContentEditable);
    const isFormControl = ['input', 'select', 'textarea', 'button'].includes(tag) || isContentEditable || ['textbox', 'searchbox', 'combobox', 'checkbox', 'radio', 'switch', 'menuitemcheckbox', 'menuitemradio', 'spinbutton'].includes(role);
    let suggestedType = 'text-field';
    if (tag === 'select' || role === 'combobox') suggestedType = 'select';
    else if (inputType === 'checkbox' || role === 'checkbox' || role === 'switch' || role === 'menuitemcheckbox') suggestedType = 'checkbox';
    else if (inputType === 'radio' || role === 'radio' || role === 'menuitemradio') suggestedType = 'radio';

    let currentValue = '';
    if ((tag === 'input' && /checkbox|radio/i.test(inputType)) || ['checkbox', 'radio', 'switch', 'menuitemcheckbox', 'menuitemradio'].includes(role)) currentValue = typeof el.checked === 'boolean' ? Boolean(el.checked) : String(el.getAttribute && el.getAttribute('aria-checked') || '').toLowerCase() === 'true';
    else if ('value' in el) currentValue = String(el.value || '');
    else currentValue = textOf(el);

    let labelText = '';
    try {
      if (el.labels && el.labels.length) labelText = Array.from(el.labels).map(item => textOf(item)).filter(Boolean).join(' / ');
      if (!labelText && el.id) {
        const label = elementOwnerDocument(el).querySelector('label[for="' + cssEscape(el.id) + '"]');
        if (label) labelText = textOf(label);
      }
      if (!labelText) {
        let current = el.parentElement;
        let depth = 0;
        while (current && depth < 4 && !labelText) {
          const siblingLabel = Array.from(current.children || []).find(child => String(child.tagName || '').toLowerCase() === 'label');
          if (siblingLabel) labelText = textOf(siblingLabel);
          current = current.parentElement;
          depth += 1;
        }
      }
    } catch (_) {}

    const options = tag === 'select'
      ? Array.from(el.options || []).slice(0, 200).map((option, index) => ({
          index: index + 1,
          value: String(option.value || ''),
          text: textOf(option),
          selected: Boolean(option.selected),
          disabled: Boolean(option.disabled)
        }))
      : [];

    return {
      isFormControl,
      tagName: tag,
      inputType,
      role,
      suggestedType,
      name: String(el.getAttribute && el.getAttribute('name') || ''),
      placeholder: String(el.getAttribute && el.getAttribute('placeholder') || ''),
      labelText,
      currentValue,
      checked: typeof el.checked === 'boolean' ? Boolean(el.checked) : String(el.getAttribute && el.getAttribute('aria-checked') || '').toLowerCase() === 'true',
      disabled: Boolean(el.disabled),
      readOnly: Boolean(el.readOnly),
      required: Boolean(el.required),
      multiple: Boolean(el.multiple),
      contentEditable: isContentEditable,
      optionCount: options.length,
      options
    };
  }

  function formControlIsVisible(el) {
    if (!el || el.nodeType !== 1 || isTurnstileResponseInput(el)) return false;
    const tag = String(el.tagName || '').toLowerCase();
    if (tag === 'input' && String(el.getAttribute && el.getAttribute('type') || '').toLowerCase() === 'hidden') return false;
    if (String(el.getAttribute && el.getAttribute('aria-hidden') || '').toLowerCase() === 'true') return false;
    try {
      const style = getComputedStyle(el);
      if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return false;
      const rect = el.getBoundingClientRect();
      return rect.width > 0 && rect.height > 0;
    } catch (_) {
      return true;
    }
  }

  function formPickerControl(el) {
    if (!el || el.nodeType !== 1 || !formControlIsVisible(el)) return false;
    return Boolean(formMetadataFor(el).isFormControl);
  }

  function formRootFor(el) {
    if (!el || el.nodeType !== 1) return null;
    let current = el;
    let fallback = null;
    for (let depth = 0; current && depth < 12; depth += 1) {
      const tag = String(current.tagName || '').toLowerCase();
      const role = String(current.getAttribute && current.getAttribute('role') || '').toLowerCase();
      const controls = current.querySelectorAll ? Array.from(current.querySelectorAll('input, select, textarea, [contenteditable="true"], [contenteditable=""], [role="textbox"], [role="searchbox"], [role="combobox"], [role="checkbox"], [role="radio"], [role="switch"], [role="menuitemcheckbox"], [role="menuitemradio"]')).filter(formPickerControl) : [];
      if (tag === 'form' || tag === 'fieldset' || role === 'form') return current;
      if (tag !== 'body' && tag !== 'html' && controls.length >= 2 && !fallback) fallback = current;
      current = current.parentElement;
    }
    return fallback;
  }

  function formControlsFor(root) {
    if (!root || !root.querySelectorAll) return [];
      const selector = 'input, select, textarea, [contenteditable="true"], [contenteditable=""], [role="textbox"], [role="searchbox"], [role="combobox"], [role="checkbox"], [role="radio"], [role="switch"], [role="menuitemcheckbox"], [role="menuitemradio"]';
    const controls = [];
    const seen = new Set();
    const add = (el) => {
      if (!el || el.nodeType !== 1 || seen.has(el)) return;
      const metadata = formMetadataFor(el);
      if (!metadata.isFormControl || !formControlIsVisible(el)) return;
      seen.add(el);
      controls.push({
        element: el,
        metadata,
        selector: cssSelector(el),
        xpath: xpath(el),
        relativeSelector: relativeSelector(el, root),
        boundingRect: rectPayload(el, controls.length + 1),
        text: textOf(el),
        attributes: attributesOf(el)
      });
    };
    if (formMetadataFor(root).isFormControl) add(root);
    Array.from(root.querySelectorAll(selector)).forEach(add);
    return controls.slice(0, 200);
  }

  function formControlPayload(item, index) {
    if (!item) return {};
    return Object.assign({}, item.metadata || {}, {
      index: index + 1,
      selector: item.selector || '',
      xpath: item.xpath || '',
      findBy: 'cssSelector',
      relativeSelector: item.relativeSelector || '',
      text: item.text || '',
      attributes: item.attributes || {},
      boundingRect: item.boundingRect || {}
    });
  }

  function scrollMetadataFor(el) {
    const doc = elementOwnerDocument(el);
    function styleValue(node, key) {
      try { return String(getComputedStyle(node)[key] || ''); } catch (_) { return ''; }
    }
    function scrollInfo(node, distance) {
      if (!node || node.nodeType !== 1) return null;
      const overflowX = styleValue(node, 'overflowX');
      const overflowY = styleValue(node, 'overflowY');
      const canScrollX = node.scrollWidth > node.clientWidth + 2;
      const canScrollY = node.scrollHeight > node.clientHeight + 2;
      const explicitScroll = /auto|scroll|overlay/i.test(overflowX + ' ' + overflowY);
      return {
        selector: cssSelector(node),
        xpath: xpath(node),
        tagName: String(node.tagName || '').toLowerCase(),
        text: textOf(node),
        distance: distance || 0,
        overflowX,
        overflowY,
        scrollWidth: node.scrollWidth || 0,
        scrollHeight: node.scrollHeight || 0,
        clientWidth: node.clientWidth || 0,
        clientHeight: node.clientHeight || 0,
        scrollLeft: node.scrollLeft || 0,
        scrollTop: node.scrollTop || 0,
        canScrollX,
        canScrollY,
        canScroll: Boolean((canScrollX || canScrollY) && (explicitScroll || node === doc.scrollingElement || node === doc.documentElement || node === doc.body))
      };
    }
    const selected = scrollInfo(el, 0) || {};
    let nearest = null;
    let current = el && el.parentElement;
    let distance = 1;
    while (current && distance < 20) {
      const info = scrollInfo(current, distance);
      if (info && info.canScroll) {
        nearest = info;
        break;
      }
      current = current.parentElement;
      distance += 1;
    }
    const scrollingElement = doc.scrollingElement || doc.documentElement || doc.body;
    const page = {
      selector: 'html, body',
      scrollWidth: Math.max(doc.documentElement ? doc.documentElement.scrollWidth : 0, doc.body ? doc.body.scrollWidth : 0, window.innerWidth || 0),
      scrollHeight: Math.max(doc.documentElement ? doc.documentElement.scrollHeight : 0, doc.body ? doc.body.scrollHeight : 0, window.innerHeight || 0),
      clientWidth: window.innerWidth || (scrollingElement && scrollingElement.clientWidth) || 0,
      clientHeight: window.innerHeight || (scrollingElement && scrollingElement.clientHeight) || 0,
      scrollLeft: window.scrollX || (scrollingElement && scrollingElement.scrollLeft) || 0,
      scrollTop: window.scrollY || (scrollingElement && scrollingElement.scrollTop) || 0
    };
    page.canScrollX = page.scrollWidth > page.clientWidth + 2;
    page.canScrollY = page.scrollHeight > page.clientHeight + 2;
    page.canScroll = page.canScrollX || page.canScrollY;
    return {
      selected,
      nearestScrollable: nearest,
      page,
      recommendedTarget: selected.canScroll ? 'picked' : (nearest ? 'nearest-parent' : 'page')
    };
  }

  function clickableMetadataFor(el) {
    function styleValue(node, key) {
      try { return String(getComputedStyle(node)[key] || ''); } catch (_) { return ''; }
    }
    function clickReason(node) {
      if (!node || node.nodeType !== 1) return '';
      const tag = String(node.tagName || '').toLowerCase();
      const role = String(node.getAttribute && node.getAttribute('role') || '').toLowerCase();
      const type = tag === 'input' ? String(node.getAttribute('type') || '').toLowerCase() : '';
      const href = String(node.getAttribute && (node.getAttribute('href') || node.getAttribute('data-href') || node.getAttribute('to')) || '');
      if (tag === 'a' && href) return '链接 href';
      if (['button', 'summary', 'select', 'option', 'label'].includes(tag)) return '原生可点击元素';
      if (tag === 'input' && ['button', 'submit', 'reset', 'radio', 'checkbox'].includes(type)) return '可点击 input';
      if (['button', 'link', 'menuitem', 'tab', 'checkbox', 'radio', 'switch'].includes(role)) return 'ARIA 可点击角色';
      if (href) return '链接属性';
      if (node.getAttribute && (node.getAttribute('onclick') || node.getAttribute('data-click') || node.getAttribute('data-action'))) return '点击属性';
      if (typeof node.onclick === 'function') return 'onclick 处理器';
      if (styleValue(node, 'cursor') === 'pointer') return 'cursor:pointer';
      return '';
    }
    function candidateFor(node, distance) {
      if (!node || node.nodeType !== 1) return null;
      const reason = clickReason(node);
      if (!reason) return null;
      const attrs = attributesOf(node);
      return {
        selector: cssSelector(node),
        xpath: xpath(node),
        findBy: 'cssSelector',
        tagName: String(node.tagName || '').toLowerCase(),
        text: textOf(node),
        reason,
        distance,
        cursor: styleValue(node, 'cursor'),
        href: String(attrs.href || attrs['data-href'] || attrs.to || ''),
        role: String(attrs.role || ''),
        attributes: attrs
      };
    }
    const candidates = [];
    let node = el;
    let distance = 0;
    while (node && node.nodeType === 1 && node !== document.documentElement && distance < 8) {
      const candidate = candidateFor(node, distance);
      if (candidate && candidate.selector) candidates.push(candidate);
      node = node.parentElement;
      distance += 1;
    }
    return {
      current: candidateFor(el, 0),
      recommended: candidates[0] || null,
      candidates
    };
  }

  function compactPreviewText(value) {
    return String(value || '').replace(/\s+/g, ' ').trim().slice(0, 220);
  }

  function descendantAttributeOptions(root) {
    if (!root || !root.querySelectorAll) return [];
    const out = [];
    const descendants = Array.from(root.querySelectorAll('*'));
    const seen = new Set();
    function addOption(selector, value, label, preview, tagName) {
      const key = selector + '|' + value;
      if (!selector || seen.has(key)) return;
      seen.add(key);
      out.push({
        value: 'child:' + encodeURIComponent(selector) + '|' + value,
        label,
        preview: String(preview || ''),
        childSelector: selector,
        tagName
      });
    }
    descendants.forEach(child => {
      if (!child || child.nodeType !== 1) return;
      const selector = relativeSelector(child, root);
      if (!selector || selector === ':scope') return;
      const tagName = String(child.tagName || '').toLowerCase();
      const text = textOf(child);
      if (text) addOption(selector, 'text', selector + ' · text', text, tagName);
      if (child.innerText) addOption(selector, 'innerText', selector + ' · innerText', compactPreviewText(child.innerText), tagName);
      if (child.textContent) addOption(selector, 'textContent', selector + ' · textContent', compactPreviewText(child.textContent), tagName);
      for (const [name, value] of Object.entries(attributesOf(child))) {
        addOption(selector, 'attr:' + name, selector + ' · ' + name, value, tagName);
      }
      addOption(selector, 'attributes', selector + ' · 全部属性对象', JSON.stringify(attributesOf(child)), tagName);
      addOption(selector, 'object', selector + ' · 完整元素对象', tagName + (text ? ': ' + text : ''), tagName);
      addOption(selector, 'html', selector + ' · 外层 HTML', compactPreviewText(child.outerHTML), tagName);
      addOption(selector, 'innerHtml', selector + ' · 内部 HTML', compactPreviewText(child.innerHTML), tagName);
      addOption(selector, 'outerHTML', selector + ' · outerHTML', compactPreviewText(child.outerHTML), tagName);
      addOption(selector, 'innerHTML', selector + ' · innerHTML', compactPreviewText(child.innerHTML), tagName);
      addOption(selector, 'cssSelector', selector + ' · CSS Selector', cssSelector(child), tagName);
      addOption(selector, 'xpath', selector + ' · XPath', xpath(child), tagName);
    });
    return out.slice(0, 500);
  }

  function uniqueValues(values) {
    const seen = new Set();
    return values.filter(value => {
      const text = String(value || '').trim();
      if (!text || seen.has(text)) return false;
      seen.add(text);
      return true;
    });
  }

  function cssSelectorCandidates(el) {
    if (!el || el.nodeType !== 1) return [];
    const tag = el.tagName.toLowerCase();
    const candidates = [];
    if (el.id) candidates.push('#' + cssEscape(el.id));
    for (const attr of ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'role']) {
      const value = el.getAttribute(attr);
      if (value) {
        const escaped = String(value).replace(/"/g, '\\"');
        candidates.push(tag + '[' + attr + '="' + escaped + '"]');
        candidates.push('[' + attr + '="' + escaped + '"]');
      }
    }
    if (el.classList && el.classList.length > 0) {
      const classes = Array.from(el.classList).slice(0, 3).map(cssEscape);
      if (classes.length > 0) candidates.push(tag + '.' + classes.join('.'));
    }
    candidates.push(cssSelector(el));
    return uniqueValues(candidates);
  }

  function xpathLiteral(value) {
    const text = String(value || '');
    if (!text.includes('"')) return '"' + text + '"';
    if (!text.includes("'")) return "'" + text + "'";
    return 'concat("' + text.replace(/"/g, '", ' + "'" + '"' + "'" + ', "') + '")';
  }

  function xpathCandidates(el) {
    if (!el || el.nodeType !== 1) return [];
    const candidates = [];
    if (el.id) candidates.push('//*[@id=' + xpathLiteral(el.id) + ']');
    for (const attr of ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder']) {
      const value = el.getAttribute(attr);
      if (value) candidates.push('//' + el.tagName.toLowerCase() + '[@' + attr + '=' + xpathLiteral(value) + ']');
    }
    candidates.push(xpath(el));
    return uniqueValues(candidates);
  }

  function rectPayload(el, index) {
    const rect = el.getBoundingClientRect();
    const offset = frameOffsetFor(elementOwnerDocument(el));
    return {
      index,
      x: rect.x + offset.x,
      y: rect.y + offset.y,
      width: rect.width,
      height: rect.height,
      top: rect.top + offset.y,
      left: rect.left + offset.x,
      right: rect.right + offset.x,
      bottom: rect.bottom + offset.y,
      centerX: rect.left + rect.width / 2 + offset.x,
      centerY: rect.top + rect.height / 2 + offset.y,
      pageX: rect.left + offset.x + window.scrollX,
      pageY: rect.top + offset.y + window.scrollY,
      text: textOf(el)
    };
  }

  function frameOffsetFor(doc) {
    let x = 0;
    let y = 0;
    try {
      let currentWindow = doc && doc.defaultView;
      let guard = 0;
      while (currentWindow && currentWindow.frameElement && guard < 8) {
        const rect = currentWindow.frameElement.getBoundingClientRect();
        x += rect.left;
        y += rect.top;
        currentWindow = currentWindow.parent;
        guard += 1;
      }
    } catch (_) {}
    return { x, y };
  }

  function cssMatches(selector, root) {
    try {
      const queryRoot = root && root.querySelectorAll ? root : document;
      const elements = Array.from(queryRoot.querySelectorAll(selector));
      return {
        count: elements.length,
        rects: elements.slice(0, 8).map((item, index) => rectPayload(item, index + 1))
      };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function xpathMatches(selector, doc) {
    try {
      const queryDoc = doc || document;
      const snapshot = queryDoc.evaluate(selector, queryDoc, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
      const rects = [];
      for (let index = 0; index < Math.min(snapshot.snapshotLength, 8); index += 1) {
        const item = snapshot.snapshotItem(index);
        if (item && item.nodeType === 1) rects.push(rectPayload(item, index + 1));
      }
      return { count: snapshot.snapshotLength, rects };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function selectorStability(score) {
    if (score >= 86) return 'high';
    if (score >= 62) return 'medium';
    return 'low';
  }

  function selectorScore(selector, kind, matches, el, root) {
    let score = 50;
    const reasons = [];
    if (matches.count === 1) {
      score += 28;
      reasons.push('唯一匹配');
    } else if (matches.count > 1) {
      score -= Math.min(30, matches.count * 3);
      reasons.push('多元素匹配');
    } else {
      score -= 35;
      reasons.push('当前不可匹配');
    }
    if (selector.includes('#')) {
      score += 16;
      reasons.push('包含 ID');
    }
    if (/\[data-(testid|test|cy)=/.test(selector)) {
      score += 18;
      reasons.push('包含测试属性');
    }
    if (/\[(name|aria-label|placeholder)=/.test(selector)) {
      score += 10;
      reasons.push('包含语义属性');
    }
    if (selector.includes(':nth-of-type')) {
      score -= 14;
      reasons.push('依赖位置');
    }
    if (selector.split('>').length > 4 || selector.length > 140) {
      score -= 10;
      reasons.push('路径较长');
    }
    if (kind === 'xpath') {
      score -= 6;
      reasons.push('XPath 兼容路径');
    }
    if (root && root.host) {
      score -= 8;
      reasons.push('位于 Shadow DOM');
    }
    if (framePathFor(elementOwnerDocument(el)).length > 0) {
      score -= 8;
      reasons.push('位于 iframe');
    }
    return Math.max(1, Math.min(100, score));
  }

  function framePathFor(doc) {
    const out = [];
    try {
      let currentWindow = doc && doc.defaultView;
      let guard = 0;
      while (currentWindow && currentWindow.frameElement && guard < 8) {
        const frameEl = currentWindow.frameElement;
        out.unshift({
          selector: cssSelector(frameEl),
          tagName: frameEl.tagName ? frameEl.tagName.toLowerCase() : 'iframe',
          src: frameEl.getAttribute ? (frameEl.getAttribute('src') || '') : '',
          frameUrl: currentWindow.location ? String(currentWindow.location.href) : ''
        });
        currentWindow = currentWindow.parent;
        guard += 1;
      }
    } catch (_) {
      out.push({ selector: '', tagName: 'iframe', src: '', frameUrl: '', inaccessible: true });
    }
    return out;
  }

  function shadowPathFor(el) {
    const out = [];
    let node = el;
    let guard = 0;
    while (node && node.getRootNode && guard < 8) {
      const root = node.getRootNode();
      if (!root || !root.host) break;
      out.unshift({
        hostSelector: cssSelector(root.host),
        selector: cssSelector(node),
        mode: root.mode || 'open'
      });
      node = root.host;
      guard += 1;
    }
    return out;
  }

  function isTurnstileResponseInput(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = String(el.tagName || '').toLowerCase();
    if (tag !== 'input') return false;
    const name = String(el.getAttribute && el.getAttribute('name') || '').toLowerCase();
    const id = String(el.id || '').toLowerCase();
    return name === 'cf-turnstile-response' || /_response$/.test(id);
  }

  function directTurnstileResponseInput(el) {
    if (!el || el.nodeType !== 1) return null;
    try {
      return Array.from(el.children || []).find(child => isTurnstileResponseInput(child)) || null;
    } catch (_) {
      return null;
    }
  }

  function explicitTurnstileHost(el) {
    if (!el || el.nodeType !== 1) return false;
    const id = String(el.id || '').toLowerCase();
    const className = String(el.className || '').toLowerCase();
    const siteKey = Boolean(el.getAttribute && el.getAttribute('data-sitekey'));
    const explicitName = id.includes('cf-chl-widget') || className.includes('cf-turnstile') || className.includes('turnstile');
    if (siteKey || explicitName) return true;
    try {
      return Array.from(el.children || []).some(child => {
        const childTag = String(child && child.tagName || '').toLowerCase();
        const src = String(child && child.getAttribute && (child.getAttribute('src') || child.src) || '').toLowerCase();
        const childId = String(child && child.id || '').toLowerCase();
        return (childTag === 'iframe' || childTag === 'frame') && (src.includes('challenges.cloudflare.com') || childId.includes('cf-chl-widget'));
      });
    } catch (_) {
      return false;
    }
  }

  function turnstileInfo(el) {
    if (!el || el.nodeType !== 1) return { detected: false, kind: '', reason: '' };
    const tag = String(el.tagName || '').toLowerCase();
    const src = String(el.getAttribute && (el.getAttribute('src') || el.src) || '').toLowerCase();
    const id = String(el.id || '').toLowerCase();
    const title = String(el.getAttribute && el.getAttribute('title') || '').toLowerCase();
    const frameSignal = tag === 'iframe' && (src.includes('challenges.cloudflare.com') || id.includes('cf-chl-widget') || title.includes('cloudflare'));
    const hostSignal = Boolean(directTurnstileResponseInput(el)) || explicitTurnstileHost(el);
    if (!frameSignal && !hostSignal) return { detected: false, kind: '', reason: '' };
    return {
      detected: true,
      kind: frameSignal ? 'cloudflare-turnstile-iframe' : 'cloudflare-turnstile-host',
      reason: frameSignal ? 'Cloudflare Turnstile iframe' : 'Cloudflare Turnstile closed Shadow DOM 宿主'
    };
  }

  function turnstileHostElement(el) {
    if (!el || !turnstileInfo(el).detected) return el;
    try {
      const root = el.getRootNode && el.getRootNode();
      const host = root && root.host;
      if (host && turnstileInfo(host).detected) return host;
    } catch (_) {}
    return el;
  }

  function turnstileHostSelector(el, root) {
    const info = turnstileInfo(el);
    if (!info.detected || String(el.tagName || '').toLowerCase() === 'iframe') return '';
    const tag = String(el.tagName || 'div').toLowerCase();
    const responseInput = directTurnstileResponseInput(el);
    const candidates = [];
    if (responseInput) candidates.push(tag + ':has(> input[name="cf-turnstile-response"])');
    if (el.getAttribute && el.getAttribute('data-sitekey')) candidates.push('[data-sitekey].cf-turnstile', '[data-sitekey]');
    if (!responseInput && !(el.getAttribute && el.getAttribute('data-sitekey'))) {
      const id = String(el.id || '').toLowerCase();
      const className = String(el.className || '').toLowerCase();
      if (id.includes('cf-chl-widget') || className.includes('cf-turnstile') || className.includes('turnstile')) candidates.push(tag + (el.id ? '#' + cssEscape(el.id) : '.' + className.split(/\s+/).filter(Boolean).slice(0, 1).map(cssEscape).join('.')));
    }
    for (const candidate of candidates) {
      if (queryCount(root, candidate) === 1) return candidate;
    }
    if (responseInput && responseInput.id) {
      const idCandidate = tag + ':has(> #' + cssEscape(responseInput.id) + ')';
      if (queryCount(root, idCandidate) === 1) return idCandidate;
    }
    return '';
  }

  function selectorActionFor(el, selector, kind, score) {
    const rect = el.getBoundingClientRect();
    const offset = frameOffsetFor(elementOwnerDocument(el));
    const framePath = framePathFor(elementOwnerDocument(el));
    const shadowPath = shadowPathFor(el);
    const turnstile = turnstileInfo(el);
    const tagName = String(el.tagName || '').toLowerCase();
    const coordinateClick = turnstile.detected || tagName === 'iframe' || tagName === 'frame';
    const isTurnstileBox = turnstile.kind === 'cloudflare-turnstile-iframe' || turnstile.kind === 'cloudflare-turnstile-host';
    const clickX = rect.left + offset.x + (isTurnstileBox ? Math.min(Math.max(26, rect.width * 0.13), 46) : rect.width / 2);
    const clickY = rect.top + offset.y + rect.height / 2;
    return {
      findBy: kind,
      selector,
      recommendedSelector: selector,
      stabilityScore: score,
      needsFrameSwitch: framePath.length > 0,
      needsShadowPierce: shadowPath.length > 0,
      framePath,
      shadowPath,
      clickPoint: {
        x: clickX,
        y: clickY,
        pageX: clickX + window.scrollX,
        pageY: clickY + window.scrollY
      },
      requiresCoordinateClick: coordinateClick,
      targetKind: turnstile.kind || (coordinateClick ? 'frame' : 'element'),
      actionHint: turnstile.detected ? 'coordinate-click' : (tagName === 'iframe' || tagName === 'frame' ? 'switch-frame' : 'element'),
      actionReason: turnstile.reason || '',
      ...(turnstile.detected ? {
        locatorStrategy: 'dynamic-turnstile-host',
        dynamicHost: true,
        recomputeClickPoint: true
      } : {})
    };
  }

  function selectorActionAtPointer(action, el, event) {
    if (!action || !el || !event) return action;
    const tagName = String(el.tagName || '').toLowerCase();
    const turnstile = turnstileInfo(el);
    if (!action.requiresCoordinateClick && tagName !== 'iframe' && tagName !== 'frame' && !turnstile.detected) return action;
    if (tagName !== 'iframe' && tagName !== 'frame' && !turnstile.detected) return action;
    const pointerX = Number(event.clientX);
    const pointerY = Number(event.clientY);
    if (!Number.isFinite(pointerX) || !Number.isFinite(pointerY)) return action;
    const rect = el.getBoundingClientRect();
    const offset = frameOffsetFor(elementOwnerDocument(el));
    const topX = pointerX + offset.x;
    const topY = pointerY + offset.y;
    const localX = Math.max(0, Math.min(rect.width, topX - (rect.left + offset.x)));
    const localY = Math.max(0, Math.min(rect.height, topY - (rect.top + offset.y)));
    return Object.assign({}, action, {
      clickPoint: Object.assign({}, action.clickPoint || {}, {
        x: topX,
        y: topY,
        pageX: topX + window.scrollX,
        pageY: topY + window.scrollY,
        targetOffsetX: localX,
        targetOffsetY: localY,
        coordinateSpace: 'top-page-viewport',
        source: 'selector-pointer'
      })
    });
  }

  function selectorCandidates(el) {
    const candidates = [];
    const root = queryRootFor(el);
    const doc = elementOwnerDocument(el);
    const framePath = framePathFor(doc);
    const shadowPath = shadowPathFor(el);
    const turnstileDetected = turnstileInfo(el).detected;
    const stableTurnstileSelector = turnstileDetected ? turnstileHostSelector(el, root) : '';
    const cssSelectors = uniqueValues([stableTurnstileSelector, ...cssSelectorCandidates(el)]).slice(0, 6);
    for (const selector of cssSelectors) {
      const matches = cssMatches(selector, root);
      const score = selectorScore(selector, 'cssSelector', matches, el, root);
      candidates.push({
        kind: 'cssSelector',
        label: matches.count === 1 ? 'CSS 唯一匹配' : 'CSS 多匹配',
        selector,
        count: matches.count,
        rects: matches.rects,
        score,
        stability: selectorStability(score),
        framePath,
        shadowPath,
        selectorAction: selectorActionFor(el, selector, 'cssSelector', score)
      });
    }
    for (const selector of (turnstileDetected ? [] : xpathCandidates(el).slice(0, 4))) {
      const matches = xpathMatches(selector, doc);
      const score = selectorScore(selector, 'xpath', matches, el, root);
      candidates.push({
        kind: 'xpath',
        label: matches.count === 1 ? 'XPath 唯一匹配' : 'XPath 多匹配',
        selector,
        count: matches.count,
        rects: matches.rects,
        score,
        stability: selectorStability(score),
        framePath,
        shadowPath,
        selectorAction: selectorActionFor(el, selector, 'xpath', score)
      });
    }
    return candidates.sort((left, right) => right.score - left.score).slice(0, 10);
  }

  function bestSelectorCandidate(el) {
    return selectorCandidates(el)[0] || null;
  }

  function moveOverlay(el) {
    if (!el || el === box || el === tip || el === style) return;
    const rect = el.getBoundingClientRect();
    const offset = frameOffsetFor(elementOwnerDocument(el));
    box.style.display = 'block';
    box.style.left = (rect.left + offset.x) + 'px';
    box.style.top = (rect.top + offset.y) + 'px';
    box.style.width = Math.max(rect.width, 1) + 'px';
    box.style.height = Math.max(rect.height, 1) + 'px';
    tip.style.display = 'block';
    tip.style.left = Math.min(rect.left + offset.x, window.innerWidth - 430) + 'px';
    tip.style.top = Math.max(8, rect.top + offset.y - 34) + 'px';
    tip.textContent = el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + '  ' + textOf(el);
  }

  function clearIframeCaptureShields() {
    while (iframeCaptureShields.length > 0) {
      const shield = iframeCaptureShields.pop();
      try { shield.remove(); } catch (_) {}
    }
  }

  function turnstileHostForResponse(response) {
    if (!response || response.nodeType !== 1) return null;
    let node = response.parentElement;
    let fallback = node;
    for (let depth = 0; node && depth < 4; depth += 1) {
      const tag = String(node.tagName || '').toLowerCase();
      if (tag === 'form' || tag === 'body' || tag === 'html') break;
      const rect = node.getBoundingClientRect ? node.getBoundingClientRect() : null;
      if (rect && rect.width >= 120 && rect.height >= 36) return node;
      fallback = fallback || node;
      node = node.parentElement;
    }
    return fallback;
  }

  function appendTurnstileCaptureShields() {
    if (selectorMode !== 'single' || String(selectorContext.purpose || '').trim() !== 'click-target') return;
    try {
      const responses = Array.from(document.querySelectorAll('input[name="cf-turnstile-response"], input[id$="_response"]'));
      const seen = new Set();
      for (const response of responses) {
        const host = turnstileHostForResponse(response);
        if (!host || seen.has(host)) continue;
        seen.add(host);
        const rect = host.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) continue;
        const shield = document.createElement('div');
        shield.className = '__lemon-rpa-iframe-shield __lemon-rpa-turnstile-shield';
        shield.dataset.lemonRpaKind = 'cloudflare-turnstile-host';
        shield.style.left = rect.left + 'px';
        shield.style.top = rect.top + 'px';
        shield.style.width = Math.max(rect.width, 1) + 'px';
        shield.style.height = Math.max(rect.height, 1) + 'px';
        shield.addEventListener('mouseover', () => {
          if (!selectorPaused) moveOverlay(host);
        }, true);
        shield.addEventListener('pointerdown', (event) => {
          if (selectorPaused || Number(event && event.button) !== 0) return;
          event.preventDefault();
          event.stopPropagation();
          if (event.stopImmediatePropagation) event.stopImmediatePropagation();
          suppressFollowupActivation(elementOwnerDocument(host));
          onClick(event, host);
        }, true);
        document.documentElement.appendChild(shield);
        iframeCaptureShields.push(shield);
      }
    } catch (_) {}
  }

  function refreshIframeCaptureShields() {
    clearIframeCaptureShields();
    try {
      for (const frame of Array.from(document.querySelectorAll('iframe,frame'))) {
        let sameOrigin = false;
        try { sameOrigin = Boolean(frame.contentDocument); } catch (_) {}
        if (sameOrigin) continue;
        const rect = frame.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) continue;
        const shield = document.createElement('div');
        shield.className = '__lemon-rpa-iframe-shield';
        shield.style.left = rect.left + 'px';
        shield.style.top = rect.top + 'px';
        shield.style.width = Math.max(rect.width, 1) + 'px';
        shield.style.height = Math.max(rect.height, 1) + 'px';
        shield.addEventListener('mouseover', () => {
          if (!selectorPaused) moveOverlay(frame);
        }, true);
        shield.addEventListener('pointerdown', (event) => {
          if (selectorPaused || Number(event && event.button) !== 0) return;
          event.preventDefault();
          event.stopPropagation();
          onClick(event, frame);
        }, true);
        document.documentElement.appendChild(shield);
        iframeCaptureShields.push(shield);
      }
      appendTurnstileCaptureShields();
    } catch (_) {}
  }

  function selectorOverlayElement(el) {
    return el === box || el === tip || el === style || Boolean(el && el.classList && el.classList.contains('__lemon-rpa-list-box'));
  }

  function selectorPageRootElement(el) {
    const tag = String(el && el.tagName || '').toLowerCase();
    return tag === 'html' || tag === 'body';
  }

  function selectorUsableTarget(el) {
    return Boolean(el && el.nodeType === 1 && !selectorOverlayElement(el) && !selectorPageRootElement(el));
  }

  function selectorInteractiveFormTarget(el) {
    if (!selectorUsableTarget(el) || !formControlIsVisible(el)) return null;
    const tag = String(el.tagName || '').toLowerCase();
    const role = String(el.getAttribute && el.getAttribute('role') || '').toLowerCase();
    if (['input', 'select', 'textarea', 'button'].includes(tag) || el.isContentEditable) return el;
    if (['textbox', 'searchbox', 'combobox', 'checkbox', 'radio', 'switch', 'menuitemcheckbox', 'menuitemradio'].includes(role)) return el;
    return null;
  }

  function selectorSemanticTarget(el) {
    if (!selectorUsableTarget(el)) return null;
    if (String(selectorContext.purpose || '').trim() !== 'click-target') return el;
    try {
      const actionable = el.closest('button, a[href], input:not([type="hidden"]), select, textarea, summary, [role="button"], [role="link"], [role="checkbox"], [role="radio"], [role="menuitem"], [role="option"], [role="tab"], [role="switch"], [onclick], [contenteditable="true"]');
      if (selectorUsableTarget(actionable)) return actionable;
      const label = el.closest('label');
      if (selectorUsableTarget(label)) {
        const control = label.control || label.querySelector('input:not([type="hidden"]), select, textarea, button');
        if (selectorUsableTarget(control)) return control;
        return label;
      }
    } catch (_) {}
    return el;
  }

  function selectorElementAtEventPoint(event) {
    const doc = (event && event.currentTarget && event.currentTarget.nodeType === 9)
      ? event.currentTarget
      : elementOwnerDocument(event && event.target);
    if (!doc || !doc.elementFromPoint) return null;
    const x = Number(event && event.clientX);
    const y = Number(event && event.clientY);
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    try {
      const stack = doc.elementsFromPoint ? doc.elementsFromPoint(x, y) : [];
      for (const item of stack) {
        const interactive = selectorInteractiveFormTarget(item);
        if (interactive) return interactive;
      }
      for (const item of stack) {
        if (item && item.nodeType === 1 && turnstileInfo(item).detected) return turnstileHostElement(item);
      }
      const found = doc.elementFromPoint(x, y);
      return selectorSemanticTarget(found);
    } catch (_) {
      return null;
    }
  }

  function actualEventTarget(event) {
    let fallback = null;
    if (event && event.composedPath) {
      const path = event.composedPath();
      for (const item of path) {
        if (!item || item.nodeType !== 1 || selectorOverlayElement(item)) continue;
        const interactive = selectorInteractiveFormTarget(item);
        if (interactive) return selectorSemanticTarget(interactive) || interactive;
      }
      for (const item of path) {
        if (!item || item.nodeType !== 1 || selectorOverlayElement(item)) continue;
        if (turnstileInfo(item).detected) return turnstileHostElement(item);
        const semanticTarget = selectorSemanticTarget(item);
        if (semanticTarget) return semanticTarget;
        if (!fallback) fallback = item;
      }
    }
    const pointTarget = selectorElementAtEventPoint(event);
    if (pointTarget) return pointTarget;
    const eventTarget = event && event.target;
    const semanticEventTarget = selectorSemanticTarget(eventTarget);
    if (semanticEventTarget) return semanticEventTarget;
    return selectorSemanticTarget(fallback);
  }

  function suppressFollowupActivation(doc) {
    if (!doc || !doc.addEventListener) return;
    let timeoutId = null;
    const release = function() {
      try {
        doc.removeEventListener('click', block, true);
        doc.removeEventListener('submit', block, true);
      } catch (_) {}
      if (timeoutId !== null) {
        window.clearTimeout(timeoutId);
        timeoutId = null;
      }
    };
    const block = function(event) {
      try {
        event.preventDefault();
        event.stopPropagation();
        if (event.stopImmediatePropagation) event.stopImmediatePropagation();
      } catch (_) {}
      release();
    };
    doc.addEventListener('click', block, true);
    doc.addEventListener('submit', block, true);
    timeoutId = window.setTimeout(release, 1200);
  }

  function onMouseOver(event) {
    if (selectorPaused) return;
    const target = actualEventTarget(event);
    if (!target) {
      box.style.display = 'none';
      tip.style.display = 'none';
      return;
    }
    if (selectorMode === 'list-root') {
      if (String(selectorContext.purpose || '').trim() === 'form-controls') {
        const root = formRootFor(target) || target;
        const controls = formControlsFor(root);
        drawListBoxes([root], 'root');
        drawListBoxes(controls.map(item => item.element), 'candidate', true);
        box.style.display = 'none';
        tip.style.display = 'block';
        tip.textContent = '表单控件候选：' + controls.length + ' 个 · 点击确认';
        return;
      }
      const detected = detectList(target);
      drawListBoxes(detected.items, 'candidate');
      box.style.display = 'none';
      tip.style.display = 'block';
      tip.textContent = '列表候选：' + detected.count + ' 行 · 点击确认';
      return;
    }
    if (selectorMode === 'list-field') {
      const detected = drawFieldMode(target);
      box.style.display = 'none';
      tip.style.display = 'block';
      tip.textContent = detected.elements.length ? '字段候选：' + detected.elements.length + ' 个 · 点击确认' : '请在蓝色虚线列表范围内选择字段';
      return;
    }
    moveOverlay(target);
  }

  function onClick(event, targetOverride) {
    if (selectorPaused) return;
    const el = targetOverride || actualEventTarget(event);
    if (!el) {
      tip.style.display = 'block';
      tip.textContent = '未命中可选择元素，请点击验证组件或页面中的具体元素';
      return;
    }
    if (selectorOverlayElement(el)) return;
    event.preventDefault();
    event.stopPropagation();
    if (event.stopImmediatePropagation) event.stopImmediatePropagation();
    let listData = {};
    let pickedElement = el;
    if (selectorMode === 'list-root') {
      if (String(selectorContext.purpose || '').trim() === 'form-controls') {
        const root = formRootFor(el) || el;
        const controls = formControlsFor(root);
        pickedElement = root;
        drawListBoxes([root], 'root');
        drawListBoxes(controls.map(item => item.element), 'field', true);
        listData = {
          mode: 'form-controls',
          rootSelector: cssSelector(root),
          rootXPath: xpath(root),
          itemCount: controls.length,
          controlCount: controls.length,
          controlRects: controls.map(item => item.boundingRect),
          formControls: controls.map(formControlPayload)
        };
      } else {
        const detected = detectList(el);
        pickedElement = detected.item;
        drawListBoxes(detected.items, 'root');
        listData = {
          mode: 'list-root',
          itemSelector: detected.selector,
          itemCount: detected.count,
          itemRects: detected.items.map(item => {
            const value = item.getBoundingClientRect();
            return { x: value.x, y: value.y, width: value.width, height: value.height, top: value.top, left: value.left, right: value.right, bottom: value.bottom };
          })
        };
      }
    } else if (selectorMode === 'list-field') {
      const detected = fieldElementsFor(el);
      if (!detected.relative || detected.elements.length === 0) return;
      drawListBoxes(detected.items, 'root');
      drawListBoxes(detected.elements, 'field', true);
      listData = {
        mode: 'list-field',
        itemSelector: String(selectorContext.itemSelector || ''),
        itemCount: detected.items.length,
        relativeSelector: detected.relative,
        fieldCount: detected.elements.length,
        fieldRects: detected.elements.map(item => {
          const value = item.getBoundingClientRect();
          return { x: value.x, y: value.y, width: value.width, height: value.height, top: value.top, left: value.left, right: value.right, bottom: value.bottom };
        })
      };
      listData.descendantAttributeOptions = descendantAttributeOptions(pickedElement);
    }
    listData.elementHtml = compactPreviewText(pickedElement.outerHTML);
    listData.elementInnerHtml = compactPreviewText(pickedElement.innerHTML);
    listData.form = formMetadataFor(pickedElement);
    listData.scroll = scrollMetadataFor(pickedElement);
    listData.clickable = clickableMetadataFor(pickedElement);
    const rect = pickedElement.getBoundingClientRect();
    const offset = frameOffsetFor(elementOwnerDocument(pickedElement));
    const candidates = selectorCandidates(pickedElement);
    const bestCandidate = candidates[0] || null;
    const pickedTurnstileSelector = turnstileHostSelector(pickedElement, queryRootFor(pickedElement));
    const pickedCSSSelector = pickedTurnstileSelector || cssSelector(pickedElement);
    const framePath = framePathFor(elementOwnerDocument(pickedElement));
    const shadowPath = shadowPathFor(pickedElement);
    const baseAction = bestCandidate ? bestCandidate.selectorAction : selectorActionFor(pickedElement, cssSelector(pickedElement), 'cssSelector', 1);
    const action = selectorActionAtPointer(baseAction, pickedElement, event);
    window.__lemonRpaSelectorResult = {
      picked: true,
      tagName: pickedElement.tagName.toLowerCase(),
      text: textOf(pickedElement),
      cssSelector: pickedCSSSelector,
      xpath: pickedTurnstileSelector ? '' : xpath(pickedElement),
      attributes: attributesOf(pickedElement),
      frameUrl: window.location.href,
      pageUrl: window.location.href,
      pageTitle: document.title || '',
      boundingRect: {
        x: rect.x + offset.x,
        y: rect.y + offset.y,
        width: rect.width,
        height: rect.height,
        top: rect.top + offset.y,
        left: rect.left + offset.x,
        right: rect.right + offset.x,
        bottom: rect.bottom + offset.y,
        centerX: rect.left + rect.width / 2 + offset.x,
        centerY: rect.top + rect.height / 2 + offset.y,
        pageX: rect.left + offset.x + window.scrollX,
        pageY: rect.top + offset.y + window.scrollY
      },
      selectorCandidates: candidates,
      framePath,
      shadowPath,
      selectorAction: action,
      stabilityScore: bestCandidate ? bestCandidate.score : 0,
      listData
    };
    if (selectorMode === 'list-root' || selectorMode === 'list-field') {
      selectorPaused = true;
      tip.style.display = 'block';
      tip.textContent = listData.mode === 'form-controls'
        ? (listData.controlCount > 0 ? '已识别 ' + listData.controlCount + ' 个表单控件，请返回 Designer 选择后回填' : '未识别到可回填的表单控件，请返回 Designer 重新开始列表拾取并点击表单容器或控件')
        : (selectorMode === 'list-root' ? '列表范围已选择，请返回 Designer 填写列表 ID' : '字段已选择，请返回 Designer 确认字段');
    } else {
      window.__lemonRpaSelectorStop();
    }
  }

  function onPointerDown(event) {
    if (selectorPaused || Number(event && event.button) !== 0) return;
    const clickTargetPick = selectorMode === 'single' && String(selectorContext.purpose || '').trim() === 'click-target';
    const target = clickTargetPick
      ? (actualEventTarget(event) || selectorElementAtEventPoint(event))
      : (selectorElementAtEventPoint(event) || actualEventTarget(event));
    const tag = String(target && target.tagName || '').toLowerCase();
    if (clickTargetPick || tag === 'iframe' || tag === 'frame' || (target && turnstileInfo(target).detected)) {
      if (clickTargetPick) suppressFollowupActivation(elementOwnerDocument(target));
      onClick(event, target);
    }
  }

  function addSelectorListeners(doc) {
    if (!doc || doc.__lemonRpaSelectorListening) return;
    try {
      doc.addEventListener('mouseover', onMouseOver, true);
      doc.addEventListener('pointerdown', onPointerDown, true);
      doc.addEventListener('click', onClick, true);
      doc.__lemonRpaSelectorListening = true;
      selectorCleanups.push(function() {
        try {
          doc.removeEventListener('mouseover', onMouseOver, true);
          doc.removeEventListener('pointerdown', onPointerDown, true);
          doc.removeEventListener('click', onClick, true);
          doc.__lemonRpaSelectorListening = false;
        } catch (_) {}
      });
    } catch (_) {}
  }

  function installSameOriginFrameListeners(doc, depth) {
    if (!doc || depth > 4) return;
    addSelectorListeners(doc);
    try {
      const frames = Array.from(doc.querySelectorAll('iframe,frame'));
      for (const frame of frames) {
        try {
          if (frame.contentDocument) installSameOriginFrameListeners(frame.contentDocument, depth + 1);
        } catch (_) {}
      }
    } catch (_) {}
  }

  window.__lemonRpaSelectorStop = function() {
    while (selectorCleanups.length > 0) {
      const cleanup = selectorCleanups.pop();
      try { cleanup && cleanup(); } catch (_) {}
    }
    if (iframeCaptureShieldTimer !== null) {
      window.clearInterval(iframeCaptureShieldTimer);
      iframeCaptureShieldTimer = null;
    }
    clearIframeCaptureShields();
    clearListBoxes();
    box.remove();
    tip.remove();
    style.remove();
    window.__lemonRpaSelectorStop = null;
  };

  if (selectorMode === 'list-field') drawFieldMode(null);
  installSameOriginFrameListeners(document, 0);
  refreshIframeCaptureShields();
  iframeCaptureShieldTimer = window.setInterval(() => {
    if (!selectorPaused) refreshIframeCaptureShields();
  }, 350);
  return true;
})()`, rpaDesignerJSONLiteral(selectorMode), rpaDesignerJSONLiteral(selectorContext))
}

func rpaDesignerRecorderInjectionScript() string {
	return `(() => {
  if (window.__lemonRpaRecorderStop) {
    try { window.__lemonRpaRecorderStop(); } catch (_) {}
  }
  const state = {
    active: true,
    startedAt: new Date().toISOString(),
    events: [],
    maxEvents: 500
  };
  window.__lemonRpaRecorderState = state;
  const cleanups = [];
  let eventIndex = 0;
  let lastUrl = String(window.location.href);
  let scrollTimer = null;
  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');

  function cssString(value) {
    return String(value).replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\n/g, '\\A ');
  }

  function xpathLiteral(value) {
    const text = String(value);
    if (!text.includes('"')) return '"' + text + '"';
    if (!text.includes("'")) return "'" + text + "'";
    return 'concat("' + text.replace(/"/g, '", \'"\', "') + '")';
  }

  function textOf(el) {
    return (el && (el.innerText || el.textContent) ? String(el.innerText || el.textContent) : '').replace(/\s+/g, ' ').trim().slice(0, 160);
  }

  function elementOwnerDocument(el) {
    return (el && el.ownerDocument) || document;
  }

  function queryRootFor(el) {
    if (!el || !el.getRootNode) return elementOwnerDocument(el);
    const root = el.getRootNode();
    return root && root.querySelectorAll ? root : elementOwnerDocument(el);
  }

  function nthOfType(el) {
    let index = 1;
    let prev = el.previousElementSibling;
    while (prev) {
      if (prev.tagName === el.tagName) index += 1;
      prev = prev.previousElementSibling;
    }
    return index;
  }

  function cssSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    const root = queryRootFor(el);
    if (el.id) {
      const idSelector = '#' + cssEscape(el.id);
      try {
        if (root.querySelectorAll(idSelector).length <= 1) return idSelector;
      } catch (_) {}
    }
    const parts = [];
    let node = el;
    const doc = elementOwnerDocument(el);
    while (node && node.nodeType === 1 && node !== doc.documentElement) {
      let part = node.tagName.toLowerCase();
      const stableAttrs = ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'type'];
      for (const attr of stableAttrs) {
        const value = node.getAttribute && node.getAttribute(attr);
        if (value) {
          part += '[' + attr + '="' + cssString(value) + '"]';
          break;
        }
      }
      const parent = node.parentElement;
      if (parent) {
        const sameTagSiblings = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (sameTagSiblings.length > 1 && !part.includes('[')) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      const candidate = parts.join(' > ');
      try {
        if (root.querySelectorAll(candidate).length === 1) return candidate;
      } catch (_) {}
      node = parent;
    }
    return parts.join(' > ');
  }

  function xpathSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '//*[@id=' + xpathLiteral(el.id) + ']';
    const parts = [];
    const doc = elementOwnerDocument(el);
    let node = el;
    while (node && node.nodeType === 1 && node !== doc.documentElement) {
      parts.unshift(node.tagName.toLowerCase() + '[' + nthOfType(node) + ']');
      node = node.parentElement;
    }
    return '/' + [doc.documentElement.tagName.toLowerCase(), ...parts].join('/');
  }

  function framePathFor(doc) {
    const out = [];
    try {
      let currentWindow = doc && doc.defaultView;
      let guard = 0;
      while (currentWindow && currentWindow.frameElement && guard < 8) {
        const frameEl = currentWindow.frameElement;
        out.unshift({
          selector: cssSelector(frameEl),
          tagName: frameEl.tagName ? frameEl.tagName.toLowerCase() : 'iframe',
          src: frameEl.getAttribute ? (frameEl.getAttribute('src') || '') : '',
          frameUrl: currentWindow.location ? String(currentWindow.location.href) : ''
        });
        currentWindow = currentWindow.parent;
        guard += 1;
      }
    } catch (_) {
      out.push({ selector: '', tagName: 'iframe', src: '', frameUrl: '', inaccessible: true });
    }
    return out;
  }

  function shadowPathFor(el) {
    const out = [];
    let node = el;
    let guard = 0;
    while (node && node.getRootNode && guard < 8) {
      const root = node.getRootNode();
      if (!root || !root.host) break;
      out.unshift({
        hostSelector: cssSelector(root.host),
        selector: cssSelector(node),
        mode: root.mode || 'open'
      });
      node = root.host;
      guard += 1;
    }
    return out;
  }

  function frameOffsetFor(doc) {
    let x = 0;
    let y = 0;
    try {
      let currentWindow = doc && doc.defaultView;
      let guard = 0;
      while (currentWindow && currentWindow.frameElement && guard < 8) {
        const rect = currentWindow.frameElement.getBoundingClientRect();
        x += rect.left;
        y += rect.top;
        currentWindow = currentWindow.parent;
        guard += 1;
      }
    } catch (_) {}
    return { x, y };
  }

  function attributesOf(el) {
    const out = {};
    if (!el || !el.attributes) return out;
    for (const attr of Array.from(el.attributes)) {
      if (['id', 'class', 'name', 'type', 'href', 'src', 'role', 'aria-label', 'placeholder', 'data-testid', 'data-test', 'data-cy'].includes(attr.name)) {
        out[attr.name] = attr.value;
      }
    }
    return out;
  }

  function rectPayload(el, index) {
    if (!el || !el.getBoundingClientRect) return {};
    const doc = elementOwnerDocument(el);
    const view = doc.defaultView || window;
    const rect = el.getBoundingClientRect();
    const offset = frameOffsetFor(doc);
    return {
      index,
      x: rect.x + offset.x,
      y: rect.y + offset.y,
      width: rect.width,
      height: rect.height,
      top: rect.top + offset.y,
      left: rect.left + offset.x,
      right: rect.right + offset.x,
      bottom: rect.bottom + offset.y,
      centerX: rect.left + rect.width / 2 + offset.x,
      centerY: rect.top + rect.height / 2 + offset.y,
      pageX: rect.left + offset.x + (view.scrollX || 0),
      pageY: rect.top + offset.y + (view.scrollY || 0),
      text: textOf(el)
    };
  }

  function cssMatches(selector, root) {
    try {
      const queryRoot = root && root.querySelectorAll ? root : document;
      const elements = Array.from(queryRoot.querySelectorAll(selector));
      return {
        count: elements.length,
        rects: elements.slice(0, 6).map((item, index) => rectPayload(item, index + 1))
      };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function xpathMatches(selector, doc) {
    try {
      const queryDoc = doc || document;
      const snapshot = queryDoc.evaluate(selector, queryDoc, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
      const rects = [];
      for (let index = 0; index < Math.min(snapshot.snapshotLength, 6); index += 1) {
        const item = snapshot.snapshotItem(index);
        if (item && item.nodeType === 1) rects.push(rectPayload(item, index + 1));
      }
      return { count: snapshot.snapshotLength, rects };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function selectorScore(selector, kind, matches) {
    let score = 50;
    if (matches.count === 1) score += 28;
    else if (matches.count > 1) score -= Math.min(30, matches.count * 3);
    else score -= 35;
    if (selector.includes('#')) score += 16;
    if (/\[data-(testid|test|cy)=/.test(selector)) score += 18;
    if (/\[(name|aria-label|placeholder)=/.test(selector)) score += 10;
    if (selector.includes(':nth-of-type')) score -= 14;
    if (kind === 'xpath') score -= 6;
    return Math.max(1, Math.min(100, score));
  }

  function selectorStability(score) {
    if (score >= 86) return 'high';
    if (score >= 62) return 'medium';
    return 'low';
  }

  function selectorCandidatesFor(el) {
    if (!el || el.nodeType !== 1) return [];
    const root = queryRootFor(el);
    const doc = elementOwnerDocument(el);
    const framePath = framePathFor(doc);
    const shadowPath = shadowPathFor(el);
    const selectors = [
      { kind: 'cssSelector', selector: cssSelector(el), label: 'CSS 录制选择器' },
      { kind: 'xpath', selector: xpathSelector(el), label: 'XPath 录制选择器' }
    ].filter(item => item.selector);
    const seen = new Set();
    return selectors.filter(item => {
      if (seen.has(item.kind + ':' + item.selector)) return false;
      seen.add(item.kind + ':' + item.selector);
      return true;
    }).map(item => {
      const matches = item.kind === 'xpath' ? xpathMatches(item.selector, doc) : cssMatches(item.selector, root);
      const score = selectorScore(item.selector, item.kind, matches);
      return {
        kind: item.kind,
        label: matches.count === 1 ? item.label + ' / 唯一匹配' : item.label,
        selector: item.selector,
        count: matches.count,
        rects: matches.rects,
        score,
        stability: selectorStability(score),
        framePath,
        shadowPath,
        selectorAction: selectorActionFor(el, item.selector, item.kind, score)
      };
    }).sort((left, right) => right.score - left.score);
  }

  function selectorActionFor(el, selector, kind, score) {
    const rect = el && el.getBoundingClientRect ? el.getBoundingClientRect() : { left: 0, top: 0, width: 0, height: 0 };
    const doc = elementOwnerDocument(el);
    const view = doc.defaultView || window;
    const offset = frameOffsetFor(doc);
    const framePath = framePathFor(doc);
    const shadowPath = shadowPathFor(el);
    return {
      findBy: kind,
      selector,
      recommendedSelector: selector,
      stabilityScore: score,
      needsFrameSwitch: framePath.length > 0,
      needsShadowPierce: shadowPath.length > 0,
      framePath,
      shadowPath,
      clickPoint: {
        x: rect.left + rect.width / 2 + offset.x,
        y: rect.top + rect.height / 2 + offset.y,
        pageX: rect.left + rect.width / 2 + offset.x + (view.scrollX || 0),
        pageY: rect.top + rect.height / 2 + offset.y + (view.scrollY || 0)
      }
    };
  }

  function targetFromEvent(event) {
    if (event.composedPath) {
      const path = event.composedPath();
      for (const item of path) {
        if (item && item.nodeType === 1) return item;
      }
    }
    return event.target;
  }

  function elementPayload(el) {
    const doc = elementOwnerDocument(el);
    const css = cssSelector(el);
    const xpath = xpathSelector(el);
    const candidates = selectorCandidatesFor(el);
    const best = candidates[0] || null;
    return {
      tagName: el && el.tagName ? el.tagName.toLowerCase() : '',
      text: textOf(el),
      selector: css,
      cssSelector: css,
      xpath,
      findBy: 'cssSelector',
      attributes: attributesOf(el),
      boundingRect: rectPayload(el, 1),
      selectorCandidates: candidates,
      selectorAction: best ? best.selectorAction : selectorActionFor(el, css || xpath, css ? 'cssSelector' : 'xpath', 1),
      framePath: framePathFor(doc),
      shadowPath: shadowPathFor(el)
    };
  }

  function closestAnchor(el) {
    let node = el;
    let guard = 0;
    while (node && node.nodeType === 1 && guard < 8) {
      if (node.tagName && node.tagName.toLowerCase() === 'a') return node;
      node = node.parentElement;
      guard += 1;
    }
    return null;
  }

  function likelyDownloadAnchor(anchor) {
    if (!anchor || !anchor.getAttribute) return false;
    if (anchor.hasAttribute('download')) return true;
    const href = String(anchor.getAttribute('href') || anchor.href || '').toLowerCase();
    if (!href || href.startsWith('#') || href.startsWith('javascript:')) return false;
    return /\.(zip|rar|7z|exe|msi|dmg|pkg|pdf|csv|xlsx?|docx?|pptx?|png|jpe?g|gif|webp|mp4|mov|avi|mkv|txt|json|xml|apk)(\?|#|$)/i.test(href);
  }

  function downloadPayload(anchor) {
    const payload = elementPayload(anchor);
    return Object.assign(payload, {
      href: String(anchor.getAttribute('href') || anchor.href || ''),
      downloadName: String(anchor.getAttribute('download') || ''),
      target: String(anchor.getAttribute('target') || ''),
      __doc: elementOwnerDocument(anchor)
    });
  }

  function keySequenceFromEvent(event) {
    const key = event.key || '';
    if (!key || key === 'Unidentified') return '';
    const modifierParts = [];
    if (event.ctrlKey) modifierParts.push('Ctrl');
    if (event.altKey) modifierParts.push('Alt');
    if (event.shiftKey) modifierParts.push('Shift');
    if (event.metaKey) modifierParts.push('Meta');
    const modifierKeys = ['Control', 'Shift', 'Alt', 'Meta', 'OS'];
    if (modifierKeys.includes(key)) return '';
    const aliases = {
      ' ': 'Space',
      Escape: 'Esc',
      ArrowUp: 'ArrowUp',
      ArrowDown: 'ArrowDown',
      ArrowLeft: 'ArrowLeft',
      ArrowRight: 'ArrowRight',
      Enter: 'Enter',
      Tab: 'Tab',
      Backspace: 'Backspace',
      Delete: 'Delete',
      Insert: 'Insert',
      Home: 'Home',
      End: 'End',
      PageUp: 'PageUp',
      PageDown: 'PageDown',
      PrintScreen: 'PrintScreen',
      Pause: 'Pause',
      ContextMenu: 'ContextMenu',
      CapsLock: 'CapsLock',
      NumLock: 'NumLock',
      ScrollLock: 'ScrollLock'
    };
    const codeAliases = {
      Minus: 'Minus',
      Equal: 'Equal',
      Comma: 'Comma',
      Period: 'Period',
      Slash: 'Slash',
      Backslash: 'Backslash',
      Semicolon: 'Semicolon',
      Quote: 'Quote',
      Backquote: 'Backquote',
      BracketLeft: 'BracketLeft',
      BracketRight: 'BracketRight',
      Insert: 'Insert',
      Delete: 'Delete',
      Home: 'Home',
      End: 'End',
      PageUp: 'PageUp',
      PageDown: 'PageDown',
      ArrowUp: 'ArrowUp',
      ArrowDown: 'ArrowDown',
      ArrowLeft: 'ArrowLeft',
      ArrowRight: 'ArrowRight',
      PrintScreen: 'PrintScreen',
      Pause: 'Pause',
      ContextMenu: 'ContextMenu',
      CapsLock: 'CapsLock',
      NumLock: 'NumLock',
      ScrollLock: 'ScrollLock'
    };
    let normalizedKey = aliases[key] || '';
    if (!normalizedKey && /^F([1-9]|1[0-9]|2[0-4])$/.test(key)) normalizedKey = key;
    if (!normalizedKey && /^Numpad([0-9]|Add|Subtract|Multiply|Divide|Decimal|Enter)$/.test(event.code || '')) normalizedKey = event.code;
    if (!normalizedKey && modifierParts.length > 0 && codeAliases[event.code]) normalizedKey = codeAliases[event.code];
    if (!normalizedKey) normalizedKey = key.length === 1 ? key.toUpperCase() : key;
    const printableWithoutModifier = key.length === 1 && modifierParts.length === 0;
    if (printableWithoutModifier) return '';
    return [...modifierParts, normalizedKey].join('+');
  }

  function baseEvent(type, payload) {
    const doc = payload && payload.__doc ? payload.__doc : document;
    const view = doc.defaultView || window;
    const event = {
      id: 'rec-' + Date.now() + '-' + (++eventIndex),
      type,
      timestamp: new Date().toISOString(),
      url: String(view.location ? view.location.href : window.location.href),
      title: doc.title || document.title || ''
    };
    if (payload && payload.__doc) delete payload.__doc;
    return Object.assign(event, payload || {});
  }

  function pushEvent(type, payload) {
    if (!state.active) return;
    const event = baseEvent(type, payload || {});
    const last = state.events[state.events.length - 1];
    if (last && event.type === 'input' && last.type === 'input' && last.selector === event.selector && Date.now() - Date.parse(last.timestamp || 0) < 1500) {
      Object.assign(last, event, { id: last.id });
      return;
    }
    state.events.push(event);
    if (state.events.length > state.maxEvents) state.events.splice(0, state.events.length - state.maxEvents);
  }

  function onClick(event) {
    const el = targetFromEvent(event);
    if (!el || !el.tagName) return;
    if (/^(input|textarea|select|option)$/i.test(el.tagName)) return;
    const clickPayload = Object.assign(elementPayload(el), { __doc: elementOwnerDocument(el) });
    pushEvent('click', clickPayload);
    const anchor = closestAnchor(el);
    if (likelyDownloadAnchor(anchor)) {
      setTimeout(() => pushEvent('download-wait', downloadPayload(anchor)), 0);
    }
  }

  function onInput(event) {
    const el = targetFromEvent(event);
    if (!el || !el.tagName) return;
    const tag = el.tagName.toLowerCase();
    if (!/^(input|textarea|select)$/i.test(el.tagName)) return;
    const payload = Object.assign(elementPayload(el), {
      __doc: elementOwnerDocument(el),
      inputType: tag === 'select' ? 'select' : (el.type || tag),
      value: el.type === 'password' ? '' : String(el.value || ''),
      valueMasked: el.type === 'password',
      checked: Boolean(el.checked),
      selectedIndex: typeof el.selectedIndex === 'number' ? el.selectedIndex : -1
    });
    pushEvent(tag === 'select' || el.type === 'checkbox' || el.type === 'radio' ? 'change' : 'input', payload);
  }

  function onScroll(event) {
    const doc = event.target && event.target.nodeType === 9 ? event.target : document;
    const view = doc.defaultView || window;
    if (scrollTimer) clearTimeout(scrollTimer);
    scrollTimer = setTimeout(() => {
      pushEvent('scroll', {
        __doc: doc,
        scrollX: Math.round(view.scrollX || 0),
        scrollY: Math.round(view.scrollY || 0),
        selector: 'html',
        findBy: 'cssSelector'
      });
    }, 180);
  }

  function onKeyDown(event) {
    if (event.repeat) return;
    const sequence = keySequenceFromEvent(event);
    if (!sequence) return;
    const el = targetFromEvent(event);
    if (sequence === 'PrintScreen') {
      pushEvent('screenshot', { __doc: elementOwnerDocument(el), fullPage: false, captureActiveTab: true });
      return;
    }
    pushEvent('key', Object.assign(elementPayload(el), {
      __doc: elementOwnerDocument(el),
      key: sequence,
      code: String(event.code || ''),
      location: Number(event.location || 0),
      keyCode: Number(event.keyCode || event.which || 0),
      rawKey: String(event.key || ''),
      ctrlKey: Boolean(event.ctrlKey),
      altKey: Boolean(event.altKey),
      shiftKey: Boolean(event.shiftKey),
      metaKey: Boolean(event.metaKey)
    }));
  }

  function onPopState() {
    const nextUrl = String(window.location.href);
    if (nextUrl === lastUrl) return;
    lastUrl = nextUrl;
    pushEvent('url-change', { url: nextUrl, title: document.title || '' });
  }

  function patchHistoryMethod(name) {
    const original = history[name];
    if (typeof original !== 'function') return;
    history[name] = function() {
      const value = original.apply(this, arguments);
      setTimeout(onPopState, 0);
      return value;
    };
    cleanups.push(() => { history[name] = original; });
  }

  function addListeners(doc) {
    if (!doc || doc.__lemonRpaRecorderListening) return;
    try {
      doc.addEventListener('click', onClick, true);
      doc.addEventListener('input', onInput, true);
      doc.addEventListener('change', onInput, true);
      doc.addEventListener('keydown', onKeyDown, true);
      doc.addEventListener('scroll', onScroll, true);
      doc.__lemonRpaRecorderListening = true;
      cleanups.push(() => {
        try {
          doc.removeEventListener('click', onClick, true);
          doc.removeEventListener('input', onInput, true);
          doc.removeEventListener('change', onInput, true);
          doc.removeEventListener('keydown', onKeyDown, true);
          doc.removeEventListener('scroll', onScroll, true);
          doc.__lemonRpaRecorderListening = false;
        } catch (_) {}
      });
      const frames = Array.from(doc.querySelectorAll('iframe,frame'));
      for (const frame of frames) {
        try {
          if (frame.contentDocument) addListeners(frame.contentDocument);
        } catch (_) {}
      }
    } catch (_) {}
  }

  addListeners(document);
  patchHistoryMethod('pushState');
  patchHistoryMethod('replaceState');
  window.addEventListener('popstate', onPopState, true);
  cleanups.push(() => window.removeEventListener('popstate', onPopState, true));
  pushEvent('open-page', { url: String(window.location.href), title: document.title || '' });

  window.__lemonRpaRecorderStop = function() {
    state.active = false;
    while (cleanups.length > 0) {
      const cleanup = cleanups.pop();
      try { cleanup && cleanup(); } catch (_) {}
    }
    const result = { active: false, events: state.events.slice() };
    window.__lemonRpaRecorderStop = null;
    return result;
  };
  return true;
})()`
}

// rpaDesignerReachableFromStart 从起始节点 BFS，判断目标节点是否可达。
// 用于 from-node 运行判断入口重置节点是否在本次执行路径上。
func rpaDesignerReachableFromStart(definition rpaDesignerWorkflowDefinition, nodesByID map[string]rpaDesignerWorkflowNode, outgoing map[string][]rpaDesignerWorkflowEdge, startNodeID, targetNodeID string) bool {
	if strings.TrimSpace(startNodeID) == "" || strings.TrimSpace(targetNodeID) == "" {
		return false
	}
	if startNodeID == targetNodeID {
		return true
	}
	visited := map[string]bool{startNodeID: true}
	queue := []string{startNodeID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, edge := range outgoing[current] {
			next := strings.TrimSpace(edge.Target)
			if next == "" || visited[next] {
				continue
			}
			if _, exists := nodesByID[next]; !exists {
				continue
			}
			if next == targetNodeID {
				return true
			}
			visited[next] = true
			queue = append(queue, next)
		}
	}
	_ = definition
	return false
}
