package browser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"trace-browser/backend/internal/apppath"
	"trace-browser/backend/internal/fsutil"
	"trace-browser/backend/internal/logger"

	"github.com/google/uuid"
)

func normalizeProfileCoreID(coreId string) string {
	coreId = strings.TrimSpace(coreId)
	if strings.EqualFold(coreId, "default") {
		return ""
	}
	return coreId
}

// GetCore 根据 coreId 获取内核配置
func (m *Manager) GetCore(coreId string) (Core, bool) {
	coreId = normalizeProfileCoreID(coreId)
	if coreId == "" {
		return Core{}, false
	}
	for _, core := range m.ListCores() {
		if strings.EqualFold(core.CoreId, coreId) {
			return core, true
		}
	}
	return Core{}, false
}

// GetDefaultCore 获取默认内核
func (m *Manager) GetDefaultCore() (Core, bool) {
	cores := m.ListCores()
	for _, core := range cores {
		if core.IsDefault {
			return core, true
		}
	}
	if len(cores) > 0 {
		return cores[0], true
	}
	return Core{}, false
}

// ResolveCoreExecutable 解析内核可执行文件路径
func (m *Manager) ResolveCoreExecutable(core Core) (string, error) {
	corePath := strings.TrimSpace(core.CorePath)
	if corePath == "" {
		return "", fmt.Errorf("浏览器内核路径为空，请在“内核管理”中补充内核目录")
	}

	baseDir, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return "", err
	}
	exePath, _, ok := FindCoreExecutable(baseDir)
	if !ok {
		return "", fmt.Errorf("浏览器内核目录无效：未找到可执行文件（候选：%s）。请检查内核目录是否完整或重新下载内核", strings.Join(CoreExecutableCandidates(), ", "))
	}
	if _, err := apppath.ResolveManagedPath(m.AppRoot, exePath); err != nil {
		return "", err
	}
	if err := fsutil.EnsureExecutable(exePath); err != nil {
		return "", fmt.Errorf("浏览器内核文件不可执行：%s。原因：%w。请检查文件权限或重新解压内核", exePath, err)
	}

	return exePath, nil
}

// ValidateCorePath 验证内核路径是否有效
func (m *Manager) ValidateCorePath(corePath string) CoreValidateResult {
	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return CoreValidateResult{Valid: false, Message: "路径不能为空"}
	}

	baseDir, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return CoreValidateResult{Valid: false, Message: err.Error()}
	}

	if _, err := os.Stat(baseDir); os.IsNotExist(err) {
		return CoreValidateResult{Valid: false, Message: fmt.Sprintf("目录不存在: %s", baseDir)}
	}
	exePath, _, ok := FindCoreExecutable(baseDir)
	if !ok {
		return CoreValidateResult{Valid: false, Message: fmt.Sprintf("未找到浏览器可执行文件（候选：%s）", strings.Join(CoreExecutableCandidates(), ", "))}
	}
	if _, err := apppath.ResolveManagedPath(m.AppRoot, exePath); err != nil {
		return CoreValidateResult{Valid: false, Message: err.Error()}
	}
	if err := fsutil.ValidateExecutable(exePath); err != nil {
		return CoreValidateResult{Valid: false, Message: fmt.Sprintf("浏览器可执行文件不可用：%v", err)}
	}

	return CoreValidateResult{Valid: true, Message: fmt.Sprintf("路径有效: %s", exePath)}
}

// ListCores 获取所有内核配置
func (m *Manager) ListCores() []Core {
	if m.CoreDAO != nil {
		cores, err := m.CoreDAO.List()
		if err == nil {
			// 同步到内存 config，供其他逻辑使用
			m.Config.Browser.Cores = cores
			return cores
		}
	}
	return m.Config.Browser.Cores
}

// SaveCore 保存内核配置（新增或更新）
func (m *Manager) SaveCore(input CoreInput) error {
	log := logger.New("Browser")
	coreId := strings.TrimSpace(input.CoreId)
	coreName := strings.TrimSpace(input.CoreName)
	corePath := strings.TrimSpace(input.CorePath)

	if coreName == "" {
		return fmt.Errorf("内核名称不能为空")
	}
	if corePath == "" {
		return fmt.Errorf("内核路径不能为空")
	}
	if apppath.IsPortable(m.AppRoot) {
		absolute, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(apppath.InstallRoot(m.AppRoot), absolute)
		if err != nil {
			return err
		}
		corePath = filepath.ToSlash(relative)
	}

	// 内核路径按解析后的绝对路径判重，覆盖相对路径、绝对路径、不同分隔符、
	// 大小写（Windows）以及已存在目录的符号链接等情况。
	for _, existing := range m.ListCores() {
		if coreId != "" && strings.EqualFold(existing.CoreId, coreId) {
			continue
		}
		if corePathMatches(m, existing.CorePath, corePath) {
			return fmt.Errorf("内核路径已被“%s”使用，不能重复添加: %s", existing.CoreName, corePath)
		}
	}

	if m.CoreDAO != nil {
		if coreId == "" {
			coreId = uuid.NewString()
		}
		core := Core{CoreId: coreId, CoreName: coreName, CorePath: corePath, IsDefault: input.IsDefault}
		if err := m.CoreDAO.Upsert(core); err != nil {
			return err
		}
		// 同步内存
		m.syncCoresFromDAO()
		log.Info("内核配置保存", logger.F("core_id", coreId), logger.F("core_name", coreName))
		return nil
	}

	// 降级：写 config.yaml
	existingIndex := -1
	for i, core := range m.Config.Browser.Cores {
		if coreId != "" && strings.EqualFold(core.CoreId, coreId) {
			existingIndex = i
			break
		}
	}
	if existingIndex >= 0 {
		m.Config.Browser.Cores[existingIndex].CoreName = coreName
		m.Config.Browser.Cores[existingIndex].CorePath = corePath
		if input.IsDefault {
			m.clearDefaultCore()
			m.Config.Browser.Cores[existingIndex].IsDefault = true
		}
	} else {
		if coreId == "" {
			coreId = uuid.NewString()
		}
		newCore := Core{CoreId: coreId, CoreName: coreName, CorePath: corePath,
			IsDefault: input.IsDefault || len(m.Config.Browser.Cores) == 0}
		if newCore.IsDefault {
			m.clearDefaultCore()
		}
		m.Config.Browser.Cores = append(m.Config.Browser.Cores, newCore)
	}
	log.Info("内核配置保存（文件）", logger.F("core_id", coreId))
	return m.Config.Save(m.ResolveRelativePath("config.yaml"))
}

// RenameCorePath 重命名内核目录，并同步更新引用该路径的内核配置。
func (m *Manager) RenameCorePath(corePath string, newFolderName string) error {
	log := logger.New("Browser")
	corePath = strings.TrimSpace(corePath)
	newFolderName, err := normalizeCoreFolderName(newFolderName)
	if err != nil {
		return err
	}
	if corePath == "" {
		return fmt.Errorf("原内核路径不能为空")
	}

	sourceAbs, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return fmt.Errorf("解析原内核路径失败: %w", err)
	}
	info, err := os.Stat(sourceAbs)
	if err != nil {
		return fmt.Errorf("原内核路径不可用: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("原内核路径不是目录: %s", sourceAbs)
	}

	targetAbs := filepath.Join(filepath.Dir(sourceAbs), newFolderName)
	targetAbs, err = filepath.Abs(targetAbs)
	if err != nil {
		return fmt.Errorf("解析新内核路径失败: %w", err)
	}
	if filepath.Clean(sourceAbs) == filepath.Clean(targetAbs) {
		return nil
	}
	if _, err := os.Stat(targetAbs); err == nil {
		return fmt.Errorf("目标路径已存在: %s", targetAbs)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查目标路径失败: %w", err)
	}

	cores := m.ListCores()
	matched := make([]Core, 0, 1)
	for _, core := range cores {
		if corePathMatches(m, core.CorePath, corePath) {
			matched = append(matched, core)
		}
	}
	if len(matched) == 0 {
		return fmt.Errorf("未找到对应内核配置: %s", corePath)
	}

	if err := os.Rename(sourceAbs, targetAbs); err != nil {
		return fmt.Errorf("重命名内核目录失败: %w", err)
	}

	newCorePath := targetAbs
	if !filepath.IsAbs(corePath) {
		if rel, relErr := filepath.Rel(m.AppRoot, targetAbs); relErr == nil {
			newCorePath = filepath.ToSlash(rel)
		}
	}
	if !m.ValidateCorePath(newCorePath).Valid {
		_ = os.Rename(targetAbs, sourceAbs)
		return fmt.Errorf("重命名后的内核路径无效: %s", newCorePath)
	}

	for _, core := range matched {
		if err := m.SaveCore(CoreInput{
			CoreId:    core.CoreId,
			CoreName:  core.CoreName,
			CorePath:  newCorePath,
			IsDefault: core.IsDefault,
		}); err != nil {
			_ = os.Rename(targetAbs, sourceAbs)
			return fmt.Errorf("更新内核配置失败: %w", err)
		}
	}

	log.Info("内核路径已重命名", logger.F("old_path", corePath), logger.F("new_path", newCorePath))
	return nil
}

func normalizeCoreFolderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("新文件夹名称不能为空")
	}
	if filepath.IsAbs(name) || strings.Contains(name, "/") || strings.Contains(name, `\`) {
		return "", fmt.Errorf("新文件夹名称不能包含路径分隔符")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("新文件夹名称无效")
	}
	if strings.TrimRight(name, ". ") != name {
		return "", fmt.Errorf("新文件夹名称不能以空格或点结尾")
	}
	if strings.ContainsAny(name, `<>:"|?*`) {
		return "", fmt.Errorf("新文件夹名称包含非法字符")
	}
	for _, r := range name {
		if r < 32 {
			return "", fmt.Errorf("新文件夹名称包含控制字符")
		}
	}
	switch strings.ToUpper(name) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "", fmt.Errorf("新文件夹名称是系统保留名称")
	}
	return name, nil
}

func corePathMatches(m *Manager, left string, right string) bool {
	leftCanonical := m.canonicalCorePath(left)
	rightCanonical := m.canonicalCorePath(right)
	if leftCanonical == "" || rightCanonical == "" {
		return false
	}
	return sameCleanPath(leftCanonical, rightCanonical)
}

// canonicalCorePath 将内核路径解析为用于判重的规范路径。
// 不要求目录已经存在；这样新增配置时也能拦截相对/绝对路径重复。
func (m *Manager) canonicalCorePath(corePath string) string {
	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return ""
	}

	resolved, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return ""
	}
	if absolute, err := filepath.Abs(resolved); err == nil {
		resolved = absolute
	}
	resolved = filepath.Clean(resolved)
	if realPath, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = filepath.Clean(realPath)
	}
	return resolved
}

func sameCleanPath(left string, right string) bool {
	left = filepath.Clean(strings.TrimSpace(left))
	right = filepath.Clean(strings.TrimSpace(right))
	return left == right || strings.EqualFold(left, right)
}

// DeleteCore 删除内核配置
func (m *Manager) DeleteCore(coreId string) error {
	log := logger.New("Browser")
	coreId = strings.TrimSpace(coreId)
	if coreId == "" {
		return fmt.Errorf("内核ID不能为空")
	}

	coresBeforeDelete := m.ListCores()
	deleteIndex := -1
	for i, core := range coresBeforeDelete {
		if strings.EqualFold(core.CoreId, coreId) {
			deleteIndex = i
			break
		}
	}
	if deleteIndex < 0 {
		return fmt.Errorf("内核不存在: %s", coreId)
	}
	coreToDelete := coresBeforeDelete[deleteIndex]
	if instanceCount := m.CountInstancesByCore(coreId); instanceCount > 0 {
		return fmt.Errorf("内核正在被 %d 个实例使用，不能删除", instanceCount)
	}

	// 历史数据可能已经存在重复路径。删除其中一个配置时，只有确认没有其他
	// 配置引用该目录，才允许物理删除目录，避免误删仍在使用的内核。
	sharedCorePath := false
	for i, other := range coresBeforeDelete {
		if i == deleteIndex {
			continue
		}
		if corePathMatches(m, other.CorePath, coreToDelete.CorePath) {
			sharedCorePath = true
			break
		}
	}
	if !sharedCorePath {
		// 先删除保存目录。目录删除失败时保留配置，避免下次启动再次扫描出一个
		// 用户已经明确删除的内核。
		if err := m.removeCoreDirectory(coreToDelete.CorePath); err != nil {
			return fmt.Errorf("删除内核目录失败: %w", err)
		}
	}

	if m.CoreDAO != nil {
		deletedWasDefault := coreToDelete.IsDefault
		if err := m.CoreDAO.Delete(coreId); err != nil {
			return err
		}
		m.syncCoresFromDAO()
		if deletedWasDefault {
			for _, core := range m.Config.Browser.Cores {
				if strings.TrimSpace(core.CoreId) == "" {
					continue
				}
				if err := m.CoreDAO.SetDefault(core.CoreId); err != nil {
					return err
				}
				m.syncCoresFromDAO()
				break
			}
		}
		log.Info("内核配置删除", logger.F("core_id", coreId))
		return nil
	}

	// 降级
	wasDefault := m.Config.Browser.Cores[deleteIndex].IsDefault
	m.Config.Browser.Cores = append(m.Config.Browser.Cores[:deleteIndex], m.Config.Browser.Cores[deleteIndex+1:]...)
	if wasDefault && len(m.Config.Browser.Cores) > 0 {
		m.Config.Browser.Cores[0].IsDefault = true
	}
	log.Info("内核配置删除（文件）", logger.F("core_id", coreId))
	return m.Config.Save(m.ResolveRelativePath("config.yaml"))
}

// removeCoreDirectory 删除内核配置对应的保存目录。
// 只允许删除具体内核目录，拒绝删除应用根目录或 chrome 根目录，防止误删整个应用数据。
func (m *Manager) removeCoreDirectory(corePath string) error {
	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return nil
	}

	coreDir, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return fmt.Errorf("解析内核目录失败: %w", err)
	}
	coreDir = filepath.Clean(coreDir)
	if m.AppRoot != "" {
		appRoot, rootErr := filepath.Abs(m.AppRoot)
		if rootErr == nil {
			appRoot = filepath.Clean(appRoot)
			chromeRoot := filepath.Join(appRoot, "chrome")
			if sameCleanPath(coreDir, appRoot) || sameCleanPath(coreDir, chromeRoot) {
				return fmt.Errorf("拒绝删除应用根目录或 chrome 根目录: %s", coreDir)
			}
		}
	}

	info, err := os.Stat(coreDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("内核保存路径不是目录: %s", coreDir)
	}
	if err := os.RemoveAll(coreDir); err != nil {
		return err
	}
	return nil
}

// SetDefaultCore 设置默认内核
func (m *Manager) SetDefaultCore(coreId string) error {
	log := logger.New("Browser")
	coreId = strings.TrimSpace(coreId)
	if coreId == "" {
		return fmt.Errorf("内核ID不能为空")
	}

	if m.CoreDAO != nil {
		if err := m.CoreDAO.SetDefault(coreId); err != nil {
			return err
		}
		m.syncCoresFromDAO()
		log.Info("设置默认内核", logger.F("core_id", coreId))
		return nil
	}

	// 降级
	found := false
	for i := range m.Config.Browser.Cores {
		if strings.EqualFold(m.Config.Browser.Cores[i].CoreId, coreId) {
			m.Config.Browser.Cores[i].IsDefault = true
			found = true
		} else {
			m.Config.Browser.Cores[i].IsDefault = false
		}
	}
	if !found {
		return fmt.Errorf("内核不存在: %s", coreId)
	}
	log.Info("设置默认内核（文件）", logger.F("core_id", coreId))
	return m.Config.Save(m.ResolveRelativePath("config.yaml"))
}

// syncCoresFromDAO 从 DAO 同步内核列表到内存 config
func (m *Manager) syncCoresFromDAO() {
	if m.CoreDAO == nil {
		return
	}
	if cores, err := m.CoreDAO.List(); err == nil {
		m.Config.Browser.Cores = cores
	}
}

// clearDefaultCore 清除所有默认标记
func (m *Manager) clearDefaultCore() {
	for i := range m.Config.Browser.Cores {
		m.Config.Browser.Cores[i].IsDefault = false
	}
}

// ResolveChromeBinary 解析 Chrome 二进制路径（简化版）
func (m *Manager) ResolveChromeBinary(profile *Profile) (string, error) {
	log := logger.New("Browser")
	coreId := normalizeProfileCoreID(profile.CoreId)

	var core Core
	var found bool

	if coreId != "" {
		core, found = m.GetCore(coreId)
	}
	if !found {
		core, found = m.GetDefaultCore()
	}
	if !found {
		return "", fmt.Errorf("未配置可用浏览器内核。请先在“内核管理”中添加内核并设置默认内核")
	}

	exePath, err := m.ResolveCoreExecutable(core)
	if err != nil {
		log.Error("内核路径解析失败", logger.F("core_id", core.CoreId), logger.F("error", err.Error()))
		return "", err
	}

	log.Debug("使用内核", logger.F("core_id", core.CoreId), logger.F("path", exePath))
	return exePath, nil
}

// GetChromeVersion 从 manifest.json 读取 Chrome 版本号
func (m *Manager) GetChromeVersion(corePath string) string {
	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return ""
	}

	baseDir, err := apppath.ResolveManagedPath(m.AppRoot, corePath)
	if err != nil {
		return ""
	}

	// 尝试读取 manifest.json 或 *.manifest 文件
	manifestPath := filepath.Join(baseDir, "manifest.json")
	if _, err := apppath.ResolveManagedPath(m.AppRoot, manifestPath); err != nil {
		return ""
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		// 尝试查找 *.manifest 文件
		matches, _ := filepath.Glob(filepath.Join(baseDir, "*.manifest"))
		if len(matches) > 0 {
			// 从文件名提取版本号，如 "142.0.7444.175.manifest"
			baseName := filepath.Base(matches[0])
			version := strings.TrimSuffix(baseName, ".manifest")
			if version != "" {
				return version
			}
		}
		return ""
	}

	// 解析 JSON
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ""
	}

	return manifest.Version
}

// CountInstancesByCore 统计使用指定内核的实例数量
func (m *Manager) CountInstancesByCore(coreId string) int {
	coreId = strings.TrimSpace(coreId)
	count := 0
	countByCoreID := func(profileCoreId string) {
		// 如果实例的 CoreId 为空，则使用默认内核
		if profileCoreId == "" {
			defaultCore, found := m.GetDefaultCore()
			if found && strings.EqualFold(defaultCore.CoreId, coreId) {
				count++
			}
		} else if strings.EqualFold(profileCoreId, coreId) {
			count++
		}
	}

	if len(m.Profiles) > 0 {
		for _, profile := range m.Profiles {
			countByCoreID(normalizeProfileCoreID(profile.CoreId))
		}
		return count
	}

	for _, profile := range m.Config.Browser.Profiles {
		countByCoreID(normalizeProfileCoreID(profile.CoreId))
	}
	return count
}

// GetCoresExtendedInfo 获取所有内核的扩展信息
func (m *Manager) GetCoresExtendedInfo() []CoreExtendedInfo {
	cores := m.ListCores()
	result := make([]CoreExtendedInfo, 0, len(cores))
	for _, core := range cores {
		info := CoreExtendedInfo{
			CoreId:        core.CoreId,
			ChromeVersion: m.GetChromeVersion(core.CorePath),
			InstanceCount: m.CountInstancesByCore(core.CoreId),
		}
		result = append(result, info)
	}
	return result
}
