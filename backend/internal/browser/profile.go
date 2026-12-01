package browser

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
	"trace-browser/backend/internal/logger"

	"github.com/google/uuid"
)

// InitData 初始化浏览器数据
func (m *Manager) InitData() {
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	if m.Profiles == nil {
		m.Profiles = make(map[string]*Profile)
	}
	if m.BrowserProcesses == nil {
		m.BrowserProcesses = make(map[string]*exec.Cmd)
	}
	if m.XrayBridges == nil {
		m.XrayBridges = make(map[string]*XrayBridge)
	}
	// 执行配置迁移
	m.MigrateConfig()
	if len(m.Profiles) > 0 {
		return
	}
	m.loadProfiles()
}

func (m *Manager) loadProfiles() {
	log := logger.New("Browser")

	// 优先从 DAO（SQLite）加载
	if m.ProfileDAO != nil {
		profiles, err := m.ProfileDAO.List()
		if err != nil {
			log.Error("从数据库加载实例配置失败", logger.F("error", err))
		} else {
			// SQLite 模式：无论是否为空都直接使用，不自动创建默认实例
			for _, p := range profiles {
				p.CoreId = normalizeProfileCoreID(p.CoreId)
				PrepareFingerprintProfileForRead(p)
				m.Profiles[p.ProfileId] = p
			}
			if len(profiles) > 0 {
				log.Info("实例配置从数据库加载完成", logger.F("count", len(profiles)))
			} else {
				log.Info("实例表为空，用户可手动创建新实例")
			}
			return
		}
	}

	// 降级：从 config.yaml 加载（仅在无 SQLite 时使用）
	if len(m.Config.Browser.Profiles) == 0 {
		// 不自动创建默认实例，保持空列表
		log.Info("实例配置为空，用户可手动创建新实例")
		return
	}
	now := time.Now().Format(time.RFC3339)
	for _, item := range m.Config.Browser.Profiles {
		profileId := strings.TrimSpace(item.ProfileId)
		if profileId == "" {
			continue
		}
		createdAt := strings.TrimSpace(item.CreatedAt)
		if createdAt == "" {
			createdAt = now
		}
		updatedAt := strings.TrimSpace(item.UpdatedAt)
		if updatedAt == "" {
			updatedAt = createdAt
		}
		var fingerprintIntent FingerprintIntent
		_ = json.Unmarshal([]byte(item.FingerprintIntentJSON), &fingerprintIntent)
		m.Profiles[profileId] = &Profile{
			ProfileId:                    profileId,
			ProfileName:                  item.ProfileName,
			UserDataDir:                  item.UserDataDir,
			CoreId:                       normalizeProfileCoreID(item.CoreId),
			FingerprintArgs:              append([]string{}, item.FingerprintArgs...),
			FingerprintIntent:            fingerprintIntent.Projection(item.FingerprintRootSeed),
			FingerprintRootSeed:          item.FingerprintRootSeed,
			ProxyId:                      item.ProxyId,
			ProxyConfig:                  item.ProxyConfig,
			ProxyRouteID:                 item.ProxyRouteID,
			ProxyBindSourceID:            item.ProxyBindSourceID,
			ProxyBindSourceURL:           item.ProxyBindSourceURL,
			ProxyBindName:                item.ProxyBindName,
			ProxyBindUpdatedAt:           item.ProxyBindUpdatedAt,
			AutoProxySwitchEnabled:       item.AutoProxySwitchEnabled,
			AutoProxySwitchGroupName:     item.AutoProxySwitchGroupName,
			AutoProxySwitchMode:          normalizeAutoProxySwitchMode(item.AutoProxySwitchMode),
			AutoProxySwitchIntervalM:     item.AutoProxySwitchIntervalM,
			AutoProxySwitchRotateByGroup: item.AutoProxySwitchRotateByGroup,
			AutoProxySwitchFixed:         item.AutoProxySwitchFixed,
			AutoProxySwitchLastProxyId:   item.AutoProxySwitchLastProxyId,
			AutoProxySwitchUsedProxyIds:  append([]string{}, item.AutoProxySwitchUsedProxyIds...),
			LaunchArgs:                   append([]string{}, item.LaunchArgs...),
			Tags:                         append([]string{}, item.Tags...),
			Keywords:                     append([]string{}, item.Keywords...),
			GroupId:                      strings.TrimSpace(item.GroupId),
			Running:                      false,
			DebugPort:                    0,
			Pid:                          0,
			LastError:                    "",
			CreatedAt:                    createdAt,
			UpdatedAt:                    updatedAt,
			IsLocked:                     item.IsLocked,
		}
		PrepareFingerprintProfileForRead(m.Profiles[profileId])
	}
	log.Info("浏览器配置从文件加载完成", logger.F("count", len(m.Profiles)))
}

// SaveProfiles 保存所有实例配置（DAO 模式：逐条 upsert）
func (m *Manager) SaveProfiles() error {
	log := logger.New("Browser")
	if m.ProfileDAO != nil {
		for _, profile := range m.Profiles {
			profile.CoreId = normalizeProfileCoreID(profile.CoreId)
			if err := m.ProfileDAO.Upsert(profile); err != nil {
				log.Error("实例配置持久化失败", logger.F("profile_id", profile.ProfileId), logger.F("error", err))
				return err
			}
		}
		log.Info("实例配置持久化成功", logger.F("count", len(m.Profiles)))
		return nil
	}

	// 降级：写回 config.yaml
	profiles := make([]ProfileConfig, 0, len(m.Profiles))
	for _, profile := range m.Profiles {
		profiles = append(profiles, ProfileConfig{
			ProfileId:                    profile.ProfileId,
			ProfileName:                  profile.ProfileName,
			UserDataDir:                  profile.UserDataDir,
			CoreId:                       normalizeProfileCoreID(profile.CoreId),
			FingerprintArgs:              append([]string{}, profile.FingerprintArgs...),
			FingerprintIntentJSON:        marshalFingerprintIntent(profile.FingerprintIntent.FingerprintIntent),
			FingerprintRootSeed:          profile.FingerprintRootSeed,
			ProxyId:                      profile.ProxyId,
			ProxyConfig:                  profile.ProxyConfig,
			ProxyRouteID:                 profile.ProxyRouteID,
			ProxyBindSourceID:            profile.ProxyBindSourceID,
			ProxyBindSourceURL:           profile.ProxyBindSourceURL,
			ProxyBindName:                profile.ProxyBindName,
			ProxyBindUpdatedAt:           profile.ProxyBindUpdatedAt,
			AutoProxySwitchEnabled:       profile.AutoProxySwitchEnabled,
			AutoProxySwitchGroupName:     profile.AutoProxySwitchGroupName,
			AutoProxySwitchMode:          normalizeAutoProxySwitchMode(profile.AutoProxySwitchMode),
			AutoProxySwitchIntervalM:     profile.AutoProxySwitchIntervalM,
			AutoProxySwitchRotateByGroup: profile.AutoProxySwitchRotateByGroup,
			AutoProxySwitchFixed:         profile.AutoProxySwitchFixed,
			AutoProxySwitchLastProxyId:   profile.AutoProxySwitchLastProxyId,
			AutoProxySwitchUsedProxyIds:  append([]string{}, profile.AutoProxySwitchUsedProxyIds...),
			LaunchArgs:                   append([]string{}, profile.LaunchArgs...),
			Tags:                         append([]string{}, profile.Tags...),
			Keywords:                     append([]string{}, profile.Keywords...),
			GroupId:                      strings.TrimSpace(profile.GroupId),
			CreatedAt:                    profile.CreatedAt,
			UpdatedAt:                    profile.UpdatedAt,
			IsLocked:                     profile.IsLocked,
		})
	}
	m.Config.Browser.Profiles = profiles
	if err := m.Config.Save(m.ResolveRelativePath("config.yaml")); err != nil {
		log.Error("浏览器配置持久化失败", logger.F("error", err))
		return err
	}
	log.Info("浏览器配置持久化成功（文件）", logger.F("count", len(profiles)))
	return nil
}

func marshalFingerprintIntent(intent FingerprintIntent) string {
	encoded, _ := json.Marshal(intent)
	return string(encoded)
}

func (m *Manager) saveProfile(profile *Profile) error {
	if profile == nil {
		return nil
	}
	if m.ProfileDAO != nil {
		profile.CoreId = normalizeProfileCoreID(profile.CoreId)
		return m.ProfileDAO.Upsert(profile)
	}
	return m.SaveProfiles()
}

// List 获取配置列表
func (m *Manager) List() []Profile {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	list := make([]Profile, 0, len(m.Profiles))
	for _, profile := range m.Profiles {
		p := *profile
		if m.CodeProvider != nil {
			if code, err := m.CodeProvider.EnsureCode(p.ProfileId); err == nil {
				p.LaunchCode = code
			}
		}
		list = append(list, p)
	}
	// 按 ProfileId 排序，保持稳定顺序
	sort.Slice(list, func(i, j int) bool {
		return list[i].ProfileId < list[j].ProfileId
	})
	log.Info("浏览器配置列表查询", logger.F("count", len(list)))
	return list
}

// ListByTag 按标签筛选配置列表
func (m *Manager) ListByTag(tag string) []Profile {
	tag = strings.TrimSpace(tag)
	all := m.List()
	if tag == "" {
		return all
	}
	result := make([]Profile, 0)
	for _, p := range all {
		for _, t := range p.Tags {
			if strings.EqualFold(t, tag) {
				result = append(result, p)
				break
			}
		}
	}
	return result
}

// GetAllTags 获取所有已使用的标签（去重排序）
func (m *Manager) GetAllTags() []string {
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	seen := make(map[string]struct{})
	for _, p := range m.Profiles {
		for _, t := range p.Tags {
			t = strings.TrimSpace(t)
			if t != "" {
				seen[t] = struct{}{}
			}
		}
	}
	tags := make([]string, 0, len(seen))
	for t := range seen {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	return tags
}

// Create 创建配置
func (m *Manager) Create(input ProfileInput) (*Profile, error) {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profileId := uuid.NewString()
	if input.ExtensionRequestID != "" {
		profileId = uuid.NewSHA1(uuid.NameSpaceOID, []byte("trace-profile-create:"+input.ExtensionRequestID)).String()
		if existing, ok := m.Profiles[profileId]; ok {
			return existing, nil
		}
		if m.ProfileDAO != nil {
			if existing, err := m.ProfileDAO.GetById(profileId); err == nil && existing != nil {
				m.Profiles[profileId] = existing
				return existing, nil
			}
		}
	}
	profileName := strings.TrimSpace(input.ProfileName)
	if profileName == "" {
		return nil, fmt.Errorf("实例名称不能为空")
	}
	_, launchArgs := normalizeProfileFingerprintArgs(input.FingerprintArgs, input.LaunchArgs)
	fingerprintIntent := NormalizeFingerprintIntent(input.FingerprintIntent)
	if err := ValidateFingerprintIntent(fingerprintIntent); err != nil {
		return nil, err
	}
	fingerprintSeed, err := NewFingerprintRootSeed()
	if err != nil {
		return nil, err
	}

	// Check Profile Limit
	if m.Config.App.MaxProfileLimit > 0 && len(m.Profiles) >= m.Config.App.MaxProfileLimit {
		return nil, fmt.Errorf("实例数量已达上限 (%d个)，无法创建新的实例", m.Config.App.MaxProfileLimit)
	}

	now := time.Now().Format(time.RFC3339)
	userDataDir := strings.TrimSpace(input.UserDataDir)
	if userDataDir == "" {
		userDataDir = profileId
	}
	userDataDir, err = m.portableUserDataDirInput(userDataDir)
	if err != nil {
		return nil, err
	}
	proxyConfig := strings.TrimSpace(input.ProxyConfig)
	proxyId := strings.TrimSpace(input.ProxyId)
	proxyRouteID := strings.TrimSpace(input.ProxyRouteID)
	if proxyRouteID != "" {
		proxyConfig = ""
		proxyId = ""
	} else if input.AutoProxySwitchEnabled {
		proxyConfig = ""
		proxyId = ""
	}
	selectedProxy := Proxy{}
	hasSelectedProxy := false
	if proxyId != "" {
		if proxyItem, ok := m.GetProxyByID(proxyId); ok {
			proxyConfig = strings.TrimSpace(proxyItem.ProxyConfig)
			selectedProxy = proxyItem
			hasSelectedProxy = true
		} else {
			log.Error("代理绑定失败", logger.F("profile_id", profileId), logger.F("proxy_id", proxyId))
		}
	}
	coreId := normalizeProfileCoreID(input.CoreId)
	if coreId == "" {
		if defaultCore, ok := m.GetDefaultCore(); ok {
			coreId = defaultCore.CoreId
		}
	}
	if proxyRouteID == "" && !input.AutoProxySwitchEnabled && proxyConfig == "" && m.Config.Browser.DefaultProxy != "" {
		proxyConfig = m.Config.Browser.DefaultProxy
	}
	profile := &Profile{
		ProfileId:                    profileId,
		ProfileName:                  profileName,
		UserDataDir:                  userDataDir,
		CoreId:                       coreId,
		FingerprintArgs:              []string{},
		FingerprintIntent:            fingerprintIntent.Projection(fingerprintSeed),
		FingerprintRootSeed:          fingerprintSeed,
		ProxyId:                      proxyId,
		ProxyConfig:                  proxyConfig,
		ProxyRouteID:                 proxyRouteID,
		AutoProxySwitchEnabled:       input.AutoProxySwitchEnabled && proxyRouteID == "",
		AutoProxySwitchGroupName:     strings.TrimSpace(input.AutoProxySwitchGroupName),
		AutoProxySwitchMode:          normalizeAutoProxySwitchMode(input.AutoProxySwitchMode),
		AutoProxySwitchIntervalM:     normalizeAutoProxySwitchInterval(input.AutoProxySwitchIntervalM),
		AutoProxySwitchRotateByGroup: input.AutoProxySwitchRotateByGroup && strings.TrimSpace(input.AutoProxySwitchGroupName) == "",
		AutoProxySwitchFixed:         input.AutoProxySwitchEnabled && input.AutoProxySwitchFixed && normalizeAutoProxySwitchMode(input.AutoProxySwitchMode) == "manual",
		LaunchArgs:                   launchArgs,
		Tags:                         input.Tags,
		Keywords:                     append([]string{}, input.Keywords...),
		GroupId:                      strings.TrimSpace(input.GroupId),
		Running:                      false,
		DebugPort:                    0,
		Pid:                          0,
		LastError:                    "",
		CreatedAt:                    now,
		UpdatedAt:                    now,
	}
	if proxyRouteID != "" {
		profile.AutoProxySwitchGroupName = ""
		profile.AutoProxySwitchLastProxyId = ""
		profile.AutoProxySwitchRotateByGroup = false
		profile.AutoProxySwitchFixed = false
	}
	if hasSelectedProxy {
		_ = BindProfileToProxy(profile, selectedProxy, true)
	}
	m.Profiles[profileId] = profile
	log.Info("浏览器配置创建", logger.F("profile_id", profileId), logger.F("profile_name", profileName))
	if err := m.saveProfile(profile); err != nil {
		delete(m.Profiles, profileId)
		return nil, err
	}
	if m.CodeProvider != nil {
		if code, err := m.CodeProvider.EnsureCode(profile.ProfileId); err == nil {
			profile.LaunchCode = code
		}
	}
	return profile, nil
}

// Update 更新配置
func (m *Manager) Update(profileId string, input ProfileInput) (*Profile, error) {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile, exists := m.Profiles[profileId]
	if !exists {
		log.Error("浏览器配置不存在", logger.F("profile_id", profileId))
		return nil, fmt.Errorf("profile not found")
	}
	profileName := strings.TrimSpace(input.ProfileName)
	if profileName == "" {
		return nil, fmt.Errorf("实例名称不能为空")
	}
	_, launchArgs := normalizeProfileFingerprintArgs(input.FingerprintArgs, input.LaunchArgs)
	fingerprintIntent := NormalizeFingerprintIntent(input.FingerprintIntent)
	if err := ValidateFingerprintIntent(fingerprintIntent); err != nil {
		return nil, err
	}
	if profile.FingerprintRootSeed == "" {
		return nil, fmt.Errorf("fingerprint-migration-confirmation-required")
	}
	userDataDir := strings.TrimSpace(input.UserDataDir)
	if userDataDir == "" {
		// “留空自动生成”必须落成稳定的实例目录，不能每次启动
		// 都依赖运行时回退，否则跨版本或跨平台后容易产生第二套资料。
		userDataDir = profile.ProfileId
	}
	userDataDir, err := m.portableUserDataDirInput(userDataDir)
	if err != nil {
		return nil, err
	}
	before := *profile
	profile.ProfileName = profileName
	profile.UserDataDir = userDataDir
	profile.CoreId = normalizeProfileCoreID(input.CoreId)
	profile.FingerprintArgs = []string{}
	profile.FingerprintIntent = fingerprintIntent.Projection(profile.FingerprintRootSeed)
	previousAutoSwitchEnabled := profile.AutoProxySwitchEnabled
	previousAutoSwitchGroupName := strings.TrimSpace(profile.AutoProxySwitchGroupName)
	previousAutoSwitchMode := normalizeAutoProxySwitchMode(profile.AutoProxySwitchMode)
	previousAutoSwitchRotateByGroup := profile.AutoProxySwitchRotateByGroup
	previousAutoSwitchFixed := profile.AutoProxySwitchFixed
	profile.AutoProxySwitchEnabled = input.AutoProxySwitchEnabled
	profile.ProxyRouteID = strings.TrimSpace(input.ProxyRouteID)
	profile.AutoProxySwitchGroupName = strings.TrimSpace(input.AutoProxySwitchGroupName)
	profile.AutoProxySwitchMode = normalizeAutoProxySwitchMode(input.AutoProxySwitchMode)
	profile.AutoProxySwitchIntervalM = normalizeAutoProxySwitchInterval(input.AutoProxySwitchIntervalM)
	profile.AutoProxySwitchRotateByGroup = input.AutoProxySwitchRotateByGroup && profile.AutoProxySwitchGroupName == ""
	profile.AutoProxySwitchFixed = input.AutoProxySwitchFixed && profile.AutoProxySwitchMode == "manual"
	if previousAutoSwitchEnabled != profile.AutoProxySwitchEnabled ||
		previousAutoSwitchGroupName != profile.AutoProxySwitchGroupName ||
		previousAutoSwitchMode != profile.AutoProxySwitchMode ||
		previousAutoSwitchRotateByGroup != profile.AutoProxySwitchRotateByGroup ||
		previousAutoSwitchFixed != profile.AutoProxySwitchFixed {
		profile.AutoProxySwitchUsedProxyIds = nil
	}
	if profile.ProxyRouteID != "" {
		profile.ProxyId = ""
		profile.ProxyConfig = ""
		profile.AutoProxySwitchEnabled = false
		profile.AutoProxySwitchGroupName = ""
		profile.AutoProxySwitchLastProxyId = ""
		profile.AutoProxySwitchUsedProxyIds = nil
		profile.AutoProxySwitchFixed = false
		_ = ClearProfileProxyBinding(profile)
	} else if profile.AutoProxySwitchEnabled {
		profile.ProxyId = ""
		profile.ProxyConfig = ""
		_ = ClearProfileProxyBinding(profile)
	} else {
		profile.AutoProxySwitchUsedProxyIds = nil
		profile.AutoProxySwitchFixed = false
		profile.ProxyId = strings.TrimSpace(input.ProxyId)
		if profile.ProxyId != "" {
			if proxyItem, ok := m.GetProxyByID(profile.ProxyId); ok {
				_ = BindProfileToProxy(profile, proxyItem, true)
			} else {
				log.Error("代理绑定失败", logger.F("profile_id", profileId), logger.F("proxy_id", profile.ProxyId))
			}
		} else {
			profile.ProxyConfig = strings.TrimSpace(input.ProxyConfig)
			_ = ClearProfileProxyBinding(profile)
		}
	}
	profile.LaunchArgs = launchArgs
	profile.Tags = input.Tags
	profile.Keywords = append([]string{}, input.Keywords...)
	profile.GroupId = strings.TrimSpace(input.GroupId)
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	log.Info("浏览器配置更新", logger.F("profile_id", profileId), logger.F("profile_name", profileName))
	if err := m.saveProfile(profile); err != nil {
		*profile = before
		return nil, err
	}
	return profile, nil
}

// Delete 删除配置
func (m *Manager) Delete(profileId string) error {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile, exists := m.Profiles[profileId]
	if !exists {
		log.Error("浏览器配置不存在", logger.F("profile_id", profileId))
		return fmt.Errorf("profile not found")
	}
	if profile.IsLocked {
		return fmt.Errorf("实例已锁定，请先解锁后再删除")
	}
	delete(m.Profiles, profileId)
	log.Info("浏览器配置删除", logger.F("profile_id", profileId))

	// DAO 删除
	if m.ProfileDAO != nil {
		if err := m.ProfileDAO.Delete(profileId); err != nil {
			m.Profiles[profileId] = profile
			log.Error("数据库删除实例失败", logger.F("profile_id", profileId), logger.F("error", err))
			return err
		}
	} else {
		if err := m.SaveProfiles(); err != nil {
			m.Profiles[profileId] = profile
			return err
		}
	}

	if m.CodeProvider != nil {
		_ = m.CodeProvider.Remove(profileId)
	}
	return nil
}

// ApplyDefaults 应用默认配置
func (m *Manager) ApplyDefaults(profile *Profile) bool {
	log := logger.New("Browser")
	changed := false
	if profile.FingerprintRootSeed != "" && len(profile.FingerprintArgs) > 0 {
		profile.FingerprintArgs = []string{}
		changed = true
	} else if profile.FingerprintRootSeed == "" && len(profile.FingerprintArgs) == 0 {
		profile.FingerprintArgs = append([]string{}, m.Config.Browser.DefaultFingerprintArgs...)
		changed = true
	}
	if len(profile.LaunchArgs) == 0 {
		launchArgs := copyNormalizedLaunchArgs(m.Config.Browser.DefaultLaunchArgs)
		if len(launchArgs) > 0 {
			profile.LaunchArgs = launchArgs
			changed = true
		}
	}
	if strings.TrimSpace(profile.UserDataDir) == "" {
		profile.UserDataDir = profile.ProfileId
		changed = true
	}
	profile.CoreId = normalizeProfileCoreID(profile.CoreId)
	if profile.CoreId == "" {
		if defaultCore, ok := m.GetDefaultCore(); ok {
			profile.CoreId = defaultCore.CoreId
		}
	}
	proxyChanged := false
	bindChanged, boundInPool, bindMode := m.ResolveProfileProxyBinding(profile)
	if bindChanged {
		proxyChanged = true
	}
	if bindMode != "" && bindMode != "proxy_id" {
		log.Info("实例代理自动重关联",
			logger.F("profile_id", profile.ProfileId),
			logger.F("proxy_id", profile.ProxyId),
			logger.F("mode", bindMode),
		)
	}
	if profile.ProxyId != "" && !boundInPool {
		if strings.TrimSpace(profile.ProxyConfig) == "" {
			log.Error("实例代理未找到", logger.F("profile_id", profile.ProfileId), logger.F("proxy_id", profile.ProxyId))
		} else {
			log.Warn("实例代理未找到，回退使用历史代理配置", logger.F("profile_id", profile.ProfileId), logger.F("proxy_id", profile.ProxyId))
		}
	}
	if profile.ProxyRouteID == "" && profile.ProxyConfig == "" && m.Config.Browser.DefaultProxy != "" {
		profile.ProxyConfig = m.Config.Browser.DefaultProxy
		proxyChanged = true
	}
	return changed || proxyChanged
}

// Copy 复制实例配置（除指纹参数外全部复制，指纹使用默认值生成新种子）
func (m *Manager) Copy(profileId string, newName string) (*Profile, error) {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()

	// Check Profile Limit
	if m.Config.App.MaxProfileLimit > 0 && len(m.Profiles) >= m.Config.App.MaxProfileLimit {
		log.Error("复制实例失败: 达到数量上限", logger.F("limit", m.Config.App.MaxProfileLimit))
		return nil, fmt.Errorf("实例数量已达上限 (%d个)，无法复制实例", m.Config.App.MaxProfileLimit)
	}

	src, exists := m.Profiles[profileId]
	if !exists {
		log.Error("源实例不存在", logger.F("profile_id", profileId))
		return nil, fmt.Errorf("profile not found")
	}
	if src.FingerprintRootSeed == "" || src.FingerprintIntent.ContractVersion != FingerprintContractVersion {
		return nil, fmt.Errorf("fingerprint-migration-confirmation-required")
	}

	now := time.Now().Format(time.RFC3339)
	newId := uuid.NewString()

	// 处理名称
	profileName := strings.TrimSpace(newName)
	if profileName == "" {
		profileName = src.ProfileName + " (副本)"
	}

	// 复制配置，指纹参数使用默认值（新种子）
	profile := &Profile{
		ProfileId:                    newId,
		ProfileName:                  profileName,
		UserDataDir:                  newId, // 新的用户数据目录
		CoreId:                       normalizeProfileCoreID(src.CoreId),
		FingerprintArgs:              []string{},
		ProxyId:                      src.ProxyId,
		ProxyConfig:                  src.ProxyConfig,
		ProxyRouteID:                 src.ProxyRouteID,
		ProxyBindSourceID:            src.ProxyBindSourceID,
		ProxyBindSourceURL:           src.ProxyBindSourceURL,
		ProxyBindName:                src.ProxyBindName,
		ProxyBindUpdatedAt:           src.ProxyBindUpdatedAt,
		AutoProxySwitchEnabled:       src.AutoProxySwitchEnabled,
		AutoProxySwitchGroupName:     src.AutoProxySwitchGroupName,
		AutoProxySwitchMode:          normalizeAutoProxySwitchMode(src.AutoProxySwitchMode),
		AutoProxySwitchIntervalM:     src.AutoProxySwitchIntervalM,
		AutoProxySwitchRotateByGroup: src.AutoProxySwitchRotateByGroup,
		AutoProxySwitchFixed:         src.AutoProxySwitchFixed,
		AutoProxySwitchLastProxyId:   src.AutoProxySwitchLastProxyId,
		AutoProxySwitchUsedProxyIds:  nil,
		LaunchArgs:                   copyProfileLaunchArgsWithoutExtensionPaths(src.LaunchArgs),
		Tags:                         append([]string{}, src.Tags...),
		Keywords:                     append([]string{}, src.Keywords...),
		GroupId:                      src.GroupId, // 复制分组
		Running:                      false,
		DebugPort:                    0,
		Pid:                          0,
		LastError:                    "",
		CreatedAt:                    now,
		UpdatedAt:                    now,
	}
	seed, err := NewFingerprintRootSeed()
	if err != nil {
		return nil, err
	}
	profile.FingerprintRootSeed = seed
	profile.FingerprintIntent = src.FingerprintIntent.FingerprintIntent.Projection(seed)

	m.Profiles[newId] = profile
	log.Info("实例复制成功", logger.F("src_id", profileId), logger.F("new_id", newId), logger.F("new_name", profileName))

	if err := m.saveProfile(profile); err != nil {
		delete(m.Profiles, newId)
		return nil, err
	}

	if m.CodeProvider != nil {
		if code, err := m.CodeProvider.EnsureCode(profile.ProfileId); err == nil {
			profile.LaunchCode = code
		}
	}

	return profile, nil
}

func (m *Manager) FingerprintMigrationPreflight(profileId string) (FingerprintLegacyPreflight, error) {
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile := m.Profiles[strings.TrimSpace(profileId)]
	if profile == nil {
		return FingerprintLegacyPreflight{}, fmt.Errorf("profile not found")
	}
	if profile.FingerprintRootSeed != "" {
		return FingerprintLegacyPreflight{Intent: profile.FingerprintIntent.FingerprintIntent}, nil
	}
	return PreflightLegacyFingerprint(profileLegacyFingerprintEvidence(profile)), nil
}

func (m *Manager) ConfirmFingerprintMigration(profileId, requestedGPUMode string) (*Profile, error) {
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile := m.Profiles[strings.TrimSpace(profileId)]
	if profile == nil {
		return nil, fmt.Errorf("profile not found")
	}
	if profile.FingerprintRootSeed != "" {
		snapshot := *profile
		return &snapshot, nil
	}
	preflight := PreflightLegacyFingerprint(profileLegacyFingerprintEvidence(profile))
	intent := preflight.Intent
	if preflight.Blocked {
		requestedGPUMode = strings.ToLower(strings.TrimSpace(requestedGPUMode))
		if requestedGPUMode != "native" && requestedGPUMode != "swiftshader" && requestedGPUMode != "warp" {
			return nil, fmt.Errorf("fingerprint-migration-needs-user-resolution")
		}
		intent.RequestedPlatform = ""
		intent.RequestedProfileMode = ""
		intent.RequestedGPUMode = requestedGPUMode
		intent.ManualConstraints = FingerprintManualConstraints{}
		intent.Migration.Status = "preflight-ready"
		intent.Migration.Reason = ""
	}
	intent = NormalizeFingerprintIntent(intent)
	if err := ValidateFingerprintIntent(intent); err != nil {
		return nil, err
	}
	seed, err := NewFingerprintRootSeed()
	if err != nil {
		return nil, err
	}
	intent.Migration.Status = "current"
	intent.Migration.LegacySnapshotID = profile.ProfileId + ":legacy-fingerprint-v1"
	intent.Migration.JournalRevision++
	if intent.Migration.JournalRevision < 1 {
		intent.Migration.JournalRevision = 1
	}
	legacySnapshot := profileLegacyFingerprintEvidence(profile)
	if migrationDAO, ok := m.ProfileDAO.(FingerprintMigrationDAO); ok {
		if err := migrationDAO.CommitFingerprintMigration(profile.ProfileId, intent, seed, legacySnapshot, profile.LaunchArgs); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("fingerprint migration transaction unavailable")
	}
	profile.FingerprintLegacySnapshot = legacySnapshot
	profile.fingerprintLegacyEvidence = nil
	profile.FingerprintArgs = []string{}
	profile.FingerprintRootSeed = seed
	profile.FingerprintIntent = intent.Projection(seed)
	snapshot := *profile
	return &snapshot, nil
}

// SetLocked 独立更新实例删除锁，不覆盖其余配置字段。
func (m *Manager) SetLocked(profileId string, locked bool) (*Profile, error) {
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile, exists := m.Profiles[strings.TrimSpace(profileId)]
	if !exists {
		return nil, fmt.Errorf("profile not found")
	}
	profile.IsLocked = locked
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := m.saveProfile(profile); err != nil {
		return nil, err
	}
	snapshot := *profile
	return &snapshot, nil
}

// SetKeywords 设置实例关键字（独立接口，不影响其他字段）
func (m *Manager) SetKeywords(profileId string, keywords []string) (*Profile, error) {
	log := logger.New("Browser")
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	profile, exists := m.Profiles[profileId]
	if !exists {
		return nil, fmt.Errorf("profile not found")
	}
	profile.Keywords = append([]string{}, keywords...)
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	log.Info("关键字更新", logger.F("profile_id", profileId))
	if err := m.saveProfile(profile); err != nil {
		return nil, err
	}
	return profile, nil
}

// copyKeywords 深拷贝 keywords map
func copyKeywords(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func normalizeAutoProxySwitchInterval(minutes int) int {
	if minutes <= 0 {
		return 5
	}
	if minutes < 1 {
		return 1
	}
	if minutes > 24*60 {
		return 24 * 60
	}
	return minutes
}

func normalizeAutoProxySwitchMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "manual":
		return "manual"
	default:
		return "interval"
	}
}

// A clone may copy plugins only through the origin-scoped lifecycle service.
func copyProfileLaunchArgsWithoutExtensionPaths(args []string) []string {
	normalized := copyNormalizedLaunchArgs(args)
	out := []string{}
	for i := 0; i < len(normalized); i++ {
		arg := normalized[i]
		lower := strings.ToLower(strings.TrimSpace(arg))
		if lower == "--load-extension" {
			if i+1 < len(normalized) && !strings.HasPrefix(normalized[i+1], "--") {
				i++
			}
			continue
		}
		if strings.HasPrefix(lower, "--load-extension=") {
			continue
		}
		out = append(out, arg)
	}
	return out
}
