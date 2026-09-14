package browser

import (
	"os/exec"
	"sync"
	"trace-browser/backend/internal/apppath"
	"trace-browser/backend/internal/config"
)

// Profile 浏览器配置文件
type Profile struct {
	ProfileId                    string                      `json:"profileId"`
	ProfileName                  string                      `json:"profileName"`
	UserDataDir                  string                      `json:"userDataDir"`
	CoreId                       string                      `json:"coreId"`
	FingerprintArgs              []string                    `json:"fingerprintArgs"`
	FingerprintIntent            FingerprintIntentProjection `json:"fingerprintIntent"`
	FingerprintRootSeed          string                      `json:"-"`
	FingerprintLegacySnapshot    []string                    `json:"-"`
	fingerprintLegacyEvidence    []string
	FingerprintRuntime           FingerprintRuntimeProjection `json:"fingerprintRuntime"`
	ProxyId                      string                       `json:"proxyId"`
	ProxyConfig                  string                       `json:"proxyConfig"`
	ProxyRouteID                 string                       `json:"proxyRouteId"`
	ProxyBindSourceID            string                       `json:"proxyBindSourceId"`
	ProxyBindSourceURL           string                       `json:"proxyBindSourceUrl"`
	ProxyBindName                string                       `json:"proxyBindName"`
	ProxyBindUpdatedAt           string                       `json:"proxyBindUpdatedAt"`
	AutoProxySwitchEnabled       bool                         `json:"autoProxySwitchEnabled"`
	AutoProxySwitchGroupName     string                       `json:"autoProxySwitchGroupName"`
	AutoProxySwitchMode          string                       `json:"autoProxySwitchMode"`
	AutoProxySwitchIntervalM     int                          `json:"autoProxySwitchIntervalM"`
	AutoProxySwitchRotateByGroup bool                         `json:"autoProxySwitchRotateByGroup"`
	AutoProxySwitchFixed         bool                         `json:"autoProxySwitchFixed"`
	AutoProxySwitchLastProxyId   string                       `json:"autoProxySwitchLastProxyId"`
	AutoProxySwitchUsedProxyIds  []string                     `json:"autoProxySwitchUsedProxyIds,omitempty"`
	LaunchArgs                   []string                     `json:"launchArgs"`
	Tags                         []string                     `json:"tags"`
	Keywords                     []string                     `json:"keywords"`
	GroupId                      string                       `json:"groupId"` // 所属分组ID
	LaunchCode                   string                       `json:"launchCode"`
	Running                      bool                         `json:"running"`
	DebugPort                    int                          `json:"debugPort"`
	DebugReady                   bool                         `json:"debugReady"`
	Pid                          int                          `json:"pid"`
	RuntimeWarning               string                       `json:"runtimeWarning"`
	LastError                    string                       `json:"lastError"`
	CreatedAt                    string                       `json:"createdAt"`
	UpdatedAt                    string                       `json:"updatedAt"`
	LastStartAt                  string                       `json:"lastStartAt"`
	LastStopAt                   string                       `json:"lastStopAt"`
	IsLocked                     bool                         `json:"isLocked"`
}

// ProfileInput 创建/更新配置文件的输入
type ProfileInput struct {
	SyncGroupExtensions bool   `json:"syncGroupExtensions"`
	ExtensionPlanID     string `json:"extensionPlanId"`
	ExtensionRequestID  string `json:"extensionRequestId"`

	ProfileName                  string            `json:"profileName"`
	UserDataDir                  string            `json:"userDataDir"`
	CoreId                       string            `json:"coreId"`
	FingerprintArgs              []string          `json:"fingerprintArgs"`
	FingerprintIntent            FingerprintIntent `json:"fingerprintIntent"`
	ProxyId                      string            `json:"proxyId"`
	ProxyConfig                  string            `json:"proxyConfig"`
	ProxyRouteID                 string            `json:"proxyRouteId"`
	AutoProxySwitchEnabled       bool              `json:"autoProxySwitchEnabled"`
	AutoProxySwitchGroupName     string            `json:"autoProxySwitchGroupName"`
	AutoProxySwitchMode          string            `json:"autoProxySwitchMode"`
	AutoProxySwitchIntervalM     int               `json:"autoProxySwitchIntervalM"`
	AutoProxySwitchRotateByGroup bool              `json:"autoProxySwitchRotateByGroup"`
	AutoProxySwitchFixed         bool              `json:"autoProxySwitchFixed"`
	LaunchArgs                   []string          `json:"launchArgs"`
	Tags                         []string          `json:"tags"`
	Keywords                     []string          `json:"keywords"`
	GroupId                      string            `json:"groupId"` // 所属分组ID
}

// Tab 浏览器标签页
type Tab struct {
	TabId  string `json:"tabId"`
	Title  string `json:"title"`
	Url    string `json:"url"`
	Active bool   `json:"active"`
}

// Settings 浏览器全局设置
type Settings struct {
	UserDataRoot           string   `json:"userDataRoot"`
	DefaultFingerprintArgs []string `json:"defaultFingerprintArgs"`
	DefaultLaunchArgs      []string `json:"defaultLaunchArgs"`
	DefaultProxy           string   `json:"defaultProxy"`
	StartReadyTimeoutMs    int      `json:"startReadyTimeoutMs"`
	StartStableWindowMs    int      `json:"startStableWindowMs"`
}

// CoreInput 内核配置输入
type CoreInput struct {
	CoreId    string `json:"coreId"`
	CoreName  string `json:"coreName"`
	CorePath  string `json:"corePath"`
	IsDefault bool   `json:"isDefault"`
}

// CoreValidateResult 内核路径验证结果
type CoreValidateResult struct {
	Valid   bool   `json:"valid"`
	Message string `json:"message"`
}

// CoreExtendedInfo 内核扩展信息
type CoreExtendedInfo struct {
	CoreId        string `json:"coreId"`
	ChromeVersion string `json:"chromeVersion"`
	InstanceCount int    `json:"instanceCount"`
}

// Extension 浏览器扩展插件基础信息。
type Extension struct {
	ExtensionId     string `json:"extensionId"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	ManifestVersion int    `json:"manifestVersion"`
	Description     string `json:"description"`
	SourceType      string `json:"sourceType"`
	SourceURL       string `json:"sourceUrl"`
	InstallDir      string `json:"installDir"`
	PackagePath     string `json:"packagePath"`
	ManifestJSON    string `json:"manifestJson"`
	BoundCount      int    `json:"boundCount"`
	AutoBindEnabled bool   `json:"autoBindEnabled"`
	AutoBindMode    string `json:"autoBindMode"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// ExtensionBinding 浏览器实例与扩展插件的绑定关系。
type ExtensionBinding struct {
	Id               int64  `json:"id"`
	ProfileId        string `json:"profileId"`
	ProfileName      string `json:"profileName"`
	ExtensionId      string `json:"extensionId"`
	ExtensionName    string `json:"extensionName"`
	ExtensionVersion string `json:"extensionVersion"`
	Mode             string `json:"mode"`
	Enabled          bool   `json:"enabled"`
	ExclusiveDir     string `json:"exclusiveDir"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}

// Group 实例分组
type Group struct {
	GroupId   string `json:"groupId"`
	GroupName string `json:"groupName"`
	ParentId  string `json:"parentId"` // 空字符串表示根级分组
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// GroupInput 创建/更新分组的输入
type GroupInput struct {
	GroupName string `json:"groupName"`
	ParentId  string `json:"parentId"`
	SortOrder int    `json:"sortOrder"`
}

// GroupWithCount 带实例计数的分组
type GroupWithCount struct {
	Group
	InstanceCount int `json:"instanceCount"`
}

// 类型别名
type Proxy = config.BrowserProxy
type ProxyRoute = config.BrowserProxyRoute
type ProxyRouteRule = config.BrowserProxyRouteRule
type ProxyRouteChain = config.BrowserProxyRouteChain
type Core = config.BrowserCore
type Environment = config.BrowserEnvironment
type ProfileConfig = config.BrowserProfileConfig

// CodeProvider 提供 LaunchCode 的接口（由 launchcode.LaunchCodeService 实现）
type CodeProvider interface {
	EnsureCode(profileId string) (string, error)
	Remove(profileId string) error
}

// Manager 浏览器管理器
type Manager struct {
	Config           *config.Config
	AppRoot          string // 应用根目录，所有相对路径基于此解析（生产=exe目录，dev=项目根目录）
	Profiles         map[string]*Profile
	Mutex            sync.Mutex
	BrowserProcesses map[string]*exec.Cmd
	XrayBridges      map[string]*XrayBridge
	CodeProvider     CodeProvider

	// DAO 层（注入后使用 SQLite 存储，未注入时降级到 config.yaml）
	ProfileDAO   ProfileDAO
	ProxyDAO     ProxyDAO
	CoreDAO      CoreDAO
	BookmarkDAO  BookmarkDAO
	GroupDAO     GroupDAO
	ExtensionDAO ExtensionDAO
}

// XrayBridge Xray 桥接进程
type XrayBridge struct {
	NodeKey   string
	Port      int
	Cmd       *exec.Cmd
	Pid       int
	Running   bool
	LastError string
}

// NewManager 创建浏览器管理器
func NewManager(cfg *config.Config, appRoot string) *Manager {
	return &Manager{
		Config:           cfg,
		AppRoot:          appRoot,
		Profiles:         make(map[string]*Profile),
		BrowserProcesses: make(map[string]*exec.Cmd),
		XrayBridges:      make(map[string]*XrayBridge),
	}
}

// ResolveRelativePath 将相对路径解析为绝对路径（基于 AppRoot）。
// 如果传入的已经是绝对路径则直接返回。
func (m *Manager) ResolveRelativePath(p string) string {
	return apppath.Resolve(m.AppRoot, p)
}
