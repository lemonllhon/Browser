package proxy

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const clashProcessCleanupInterval = 15 * time.Second

// ClashManager Clash 进程管理器
type ClashManager struct {
	Config    *config.Config
	AppRoot   string // 应用根目录，所有相对路径基于此解析
	Processes map[string]*exec.Cmd
	mu        sync.Mutex
	profiles  map[string]ClashProfile
	stopping  map[string]bool
	stopCh    chan struct{}
	stopOnce  sync.Once
	shutdown  bool
}

// NewClashManager 创建 Clash 管理器
func NewClashManager(cfg *config.Config, appRoot string) *ClashManager {
	manager := &ClashManager{
		Config:    cfg,
		AppRoot:   appRoot,
		Processes: make(map[string]*exec.Cmd),
		profiles:  make(map[string]ClashProfile),
		stopping:  make(map[string]bool),
		stopCh:    make(chan struct{}),
	}
	go manager.cleanupLoop()
	return manager
}

// ClashProfile Clash 配置接口
type ClashProfile interface {
	GetProfileId() string
	GetClashEnabled() bool
	GetClashRunning() bool
	GetClashConfigPath() string
	GetClashProxyPort() int
	SetClashRunning(bool)
	SetClashPid(int)
	SetClashProxyPort(int)
	SetClashLastError(string)
}

// StartForProfile 为配置启动 Clash 进程
func (m *ClashManager) StartForProfile(profile ClashProfile, userDataDir string) error {
	log := logger.New("Clash")
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdown {
		return fmt.Errorf("Clash 管理器正在关闭")
	}
	if !profile.GetClashEnabled() {
		return nil
	}
	if profile.GetClashRunning() {
		return nil
	}
	clashBinaryPath := strings.TrimSpace(m.Config.Browser.ClashBinaryPath)
	if clashBinaryPath == "" {
		err := fmt.Errorf("clash binary path not configured")
		profile.SetClashLastError(err.Error())
		log.Error("Clash 启动失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		return err
	}
	if _, err := os.Stat(clashBinaryPath); err != nil {
		profile.SetClashLastError(err.Error())
		log.Error("Clash 启动失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		return err
	}
	templatePath := strings.TrimSpace(profile.GetClashConfigPath())
	if templatePath == "" {
		err := fmt.Errorf("clash config path not configured")
		profile.SetClashLastError(err.Error())
		log.Error("Clash 启动失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		return err
	}
	if _, err := os.Stat(templatePath); err != nil {
		profile.SetClashLastError(err.Error())
		log.Error("Clash 启动失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		return err
	}
	port := profile.GetClashProxyPort()
	if port == 0 {
		p, err := nextAvailablePort()
		if err != nil {
			profile.SetClashLastError(err.Error())
			log.Error("Clash 端口分配失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
			return err
		}
		port = p
		profile.SetClashProxyPort(port)
	}
	args := []string{
		"-f", templatePath,
		"-d", userDataDir,
	}
	cmd := exec.Command(clashBinaryPath, args...)
	prepareManagedProcess(cmd)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		profile.SetClashLastError(err.Error())
		log.Error("Clash 启动失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		return err
	}
	m.Processes[profile.GetProfileId()] = cmd
	m.profiles[profile.GetProfileId()] = profile
	delete(m.stopping, profile.GetProfileId())
	profile.SetClashRunning(true)
	profile.SetClashPid(cmd.Process.Pid)
	profile.SetClashLastError("")
	log.Info("Clash 启动成功", logger.F("profile_id", profile.GetProfileId()), logger.F("pid", cmd.Process.Pid), logger.F("port", port))
	go m.watchProcess(profile.GetProfileId(), cmd, profile)
	return nil
}

// BeginShutdown closes the admission gate before the application starts
// stopping traditional Clash processes.
func (m *ClashManager) BeginShutdown() {
	m.mu.Lock()
	m.shutdown = true
	m.mu.Unlock()
}

// StopForProfile 停止配置的 Clash 进程
func (m *ClashManager) StopForProfile(profile ClashProfile) {
	log := logger.New("Clash")
	m.mu.Lock()
	profileID := profile.GetProfileId()
	cmd := m.Processes[profileID]
	m.stopping[profileID] = true
	delete(m.Processes, profileID)
	delete(m.profiles, profileID)
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		if err := stopProcessTree(cmd); err != nil {
			log.Error("Clash 停止失败", logger.F("profile_id", profile.GetProfileId()), logger.F("error", err))
		}
	}
	profile.SetClashRunning(false)
	profile.SetClashPid(0)
	log.Info("Clash 已停止", logger.F("profile_id", profile.GetProfileId()))
}

// StopAll 停止所有 Clash 进程
func (m *ClashManager) StopAll() {
	type processSnapshot struct {
		profileID string
		cmd       *exec.Cmd
	}
	m.mu.Lock()
	if m.stopCh != nil {
		m.stopOnce.Do(func() { close(m.stopCh) })
	}
	processes := make([]processSnapshot, 0, len(m.Processes))
	for profileID, cmd := range m.Processes {
		processes = append(processes, processSnapshot{profileID: profileID, cmd: cmd})
		m.stopping[profileID] = true
		delete(m.Processes, profileID)
		delete(m.profiles, profileID)
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, item := range processes {
		if item.cmd == nil || item.cmd.Process == nil {
			continue
		}
		wg.Add(1)
		go func(item processSnapshot) {
			defer wg.Done()
			if err := stopProcessTree(item.cmd); err != nil {
				logger.New("Clash").Warn("Clash 进程停止失败", logger.F("profile_id", item.profileID), logger.F("pid", item.cmd.Process.Pid), logger.F("error", err.Error()))
			}
		}(item)
	}
	wg.Wait()
}

func (m *ClashManager) cleanupLoop() {
	ticker := time.NewTicker(clashProcessCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.reclaimStoppedProcesses()
		case <-m.stopCh:
			return
		}
	}
}

func (m *ClashManager) reclaimStoppedProcesses() {
	type processSnapshot struct {
		profileID string
		profile   ClashProfile
		cmd       *exec.Cmd
	}
	stale := make([]processSnapshot, 0)

	m.mu.Lock()
	for profileID, cmd := range m.Processes {
		profile := m.profiles[profileID]
		if profile != nil && profile.GetClashRunning() {
			continue
		}
		m.stopping[profileID] = true
		stale = append(stale, processSnapshot{profileID: profileID, profile: profile, cmd: cmd})
		delete(m.Processes, profileID)
		delete(m.profiles, profileID)
	}
	m.mu.Unlock()

	for _, item := range stale {
		if item.cmd != nil && item.cmd.Process != nil {
			if err := stopProcessTree(item.cmd); err != nil {
				logger.New("Clash").Warn("自动回收已停止配置的 Clash 进程失败", logger.F("profile_id", item.profileID), logger.F("pid", item.cmd.Process.Pid), logger.F("error", err.Error()))
			}
		}
		if item.profile != nil {
			item.profile.SetClashRunning(false)
			item.profile.SetClashPid(0)
		}
	}
}

func (m *ClashManager) watchProcess(profileID string, cmd *exec.Cmd, profile ClashProfile) {
	if cmd == nil {
		return
	}
	err := cmd.Wait()

	m.mu.Lock()
	current, tracked := m.Processes[profileID]
	intentional := m.stopping[profileID]
	if tracked && current == cmd {
		delete(m.Processes, profileID)
		delete(m.profiles, profileID)
	}
	delete(m.stopping, profileID)
	m.mu.Unlock()

	if profile != nil {
		profile.SetClashRunning(false)
		profile.SetClashPid(0)
		if err != nil && !intentional {
			profile.SetClashLastError(err.Error())
		}
	}
	if err != nil && !intentional {
		logger.New("Clash").Warn("Clash 进程已退出", logger.F("profile_id", profileID), logger.F("error", err.Error()))
	}
}
