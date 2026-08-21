package browser

import (
	"trace-browser/backend/internal/config"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type coreDAOStub struct {
	list []Core
	err  error
}

func (s *coreDAOStub) List() ([]Core, error) {
	if s.err != nil {
		return nil, s.err
	}
	return append([]Core{}, s.list...), nil
}

func (s *coreDAOStub) Upsert(Core) error       { return nil }
func (s *coreDAOStub) Delete(string) error     { return nil }
func (s *coreDAOStub) SetDefault(string) error { return nil }

func TestResolveChromeBinaryUsesDefaultCoreFromDAO(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome142")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}

	exePath := filepath.Join(coreDir, filepath.FromSlash(CoreExecutableCandidates()[0]))
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("创建可执行文件目录失败: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("写入可执行文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = nil // 模拟 ReloadConfig 后被 config.yaml 清空的场景

	mgr := NewManager(cfg, root)
	mgr.CoreDAO = &coreDAOStub{
		list: []Core{
			{
				CoreId:    "core-142",
				CoreName:  "Chrome 142",
				CorePath:  "chrome142",
				IsDefault: true,
			},
		},
	}

	got, err := mgr.ResolveChromeBinary(&Profile{CoreId: ""})
	if err != nil {
		t.Fatalf("ResolveChromeBinary 返回错误: %v", err)
	}
	if got != exePath {
		t.Fatalf("ResolveChromeBinary 路径错误: got=%q want=%q", got, exePath)
	}
}

func TestResolveChromeBinaryNormalizesWindowsStyleRelativeCorePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome", "Chrom-144")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}

	exePath := filepath.Join(coreDir, filepath.FromSlash(CoreExecutableCandidates()[0]))
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("创建可执行文件目录失败: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("写入可执行文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	mgr := NewManager(cfg, root)
	mgr.CoreDAO = &coreDAOStub{
		list: []Core{
			{
				CoreId:    "core-144",
				CoreName:  "Chrome 144",
				CorePath:  `chrome\Chrom-144`,
				IsDefault: true,
			},
		},
	}

	got, err := mgr.ResolveChromeBinary(&Profile{})
	if err != nil {
		t.Fatalf("ResolveChromeBinary 返回错误: %v", err)
	}
	if got != exePath {
		t.Fatalf("ResolveChromeBinary 路径错误: got=%q want=%q", got, exePath)
	}
}

func TestResolveChromeBinaryAcceptsDirectExecutablePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome-direct")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}

	exePath := filepath.Join(coreDir, filepath.FromSlash(CoreExecutableCandidates()[0]))
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("创建可执行文件目录失败: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("写入可执行文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	mgr := NewManager(cfg, root)
	mgr.CoreDAO = &coreDAOStub{
		list: []Core{
			{
				CoreId:    "core-direct",
				CoreName:  "Chrome Direct",
				CorePath:  exePath,
				IsDefault: true,
			},
		},
	}

	got, err := mgr.ResolveChromeBinary(&Profile{})
	if err != nil {
		t.Fatalf("ResolveChromeBinary 返回错误: %v", err)
	}
	if got != exePath {
		t.Fatalf("ResolveChromeBinary 路径错误: got=%q want=%q", got, exePath)
	}
}

func TestResolveChromeBinaryAcceptsDarwinAppBundlePath(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "darwin" {
		t.Skip("仅验证 darwin .app 路径解析")
	}

	root := t.TempDir()
	appDir := filepath.Join(root, "Chromium.app")
	exePath := filepath.Join(appDir, "Contents", "MacOS", "Chromium")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("创建可执行文件目录失败: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("写入可执行文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	mgr := NewManager(cfg, root)
	mgr.CoreDAO = &coreDAOStub{
		list: []Core{
			{
				CoreId:    "core-app",
				CoreName:  "Chromium App",
				CorePath:  appDir,
				IsDefault: true,
			},
		},
	}

	got, err := mgr.ResolveChromeBinary(&Profile{})
	if err != nil {
		t.Fatalf("ResolveChromeBinary 返回错误: %v", err)
	}
	if got != exePath {
		t.Fatalf("ResolveChromeBinary 路径错误: got=%q want=%q", got, exePath)
	}
}

func TestRenameCorePathMovesDirectoryAndUpdatesConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	oldCoreDir := filepath.Join(root, "chrome", "old-core")
	if err := os.MkdirAll(oldCoreDir, 0o755); err != nil {
		t.Fatalf("创建旧内核目录失败: %v", err)
	}
	exePath := filepath.Join(oldCoreDir, filepath.FromSlash(CoreExecutableCandidates()[0]))
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("创建可执行文件目录失败: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("stub"), 0o755); err != nil {
		t.Fatalf("写入可执行文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{
		{
			CoreId:    "core-old",
			CoreName:  "Chrome Old",
			CorePath:  "chrome/old-core",
			IsDefault: true,
		},
	}
	mgr := NewManager(cfg, root)

	if err := mgr.RenameCorePath("chrome/old-core", "new-core"); err != nil {
		t.Fatalf("RenameCorePath 返回错误: %v", err)
	}
	if _, err := os.Stat(oldCoreDir); !os.IsNotExist(err) {
		t.Fatalf("旧目录仍然存在或状态异常: %v", err)
	}
	newCorePath := filepath.Join(root, "chrome", "new-core")
	if _, err := os.Stat(newCorePath); err != nil {
		t.Fatalf("新目录不存在: %v", err)
	}
	if got := cfg.Browser.Cores[0].CorePath; got != "chrome/new-core" {
		t.Fatalf("内核配置路径未更新: got=%q", got)
	}
	if result := mgr.ValidateCorePath("chrome/new-core"); !result.Valid {
		t.Fatalf("重命名后路径无效: %s", result.Message)
	}
}

func TestCountInstancesByCoreTreatsLegacyDefaultReferenceAsDefault(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Browser.Profiles = []config.BrowserProfileConfig{
		{ProfileId: "p-empty", CoreId: ""},
		{ProfileId: "p-legacy", CoreId: "default"},
		{ProfileId: "p-explicit", CoreId: "core-142"},
	}

	mgr := NewManager(cfg, "")
	mgr.CoreDAO = &coreDAOStub{
		list: []Core{
			{
				CoreId:    "core-142",
				CoreName:  "Chrome 142",
				CorePath:  "chrome142",
				IsDefault: true,
			},
		},
	}

	if got := mgr.CountInstancesByCore("core-142"); got != 3 {
		t.Fatalf("默认内核实例计数错误: got=%d want=3", got)
	}
}

func TestDeleteCoreRejectsCoreUsedByInstance(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome", "in-use")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{{
		CoreId:    "core-in-use",
		CoreName:  "In Use",
		CorePath:  "chrome/in-use",
		IsDefault: true,
	}}
	cfg.Browser.Profiles = []config.BrowserProfileConfig{{ProfileId: "profile-1", CoreId: "core-in-use"}}
	mgr := NewManager(cfg, root)

	err := mgr.DeleteCore("core-in-use")
	if err == nil || !strings.Contains(err.Error(), "使用") {
		t.Fatalf("使用中的内核应拒绝删除，实际错误=%v", err)
	}
	if _, statErr := os.Stat(coreDir); statErr != nil {
		t.Fatalf("拒绝删除时内核目录不应被删除: %v", statErr)
	}
	if len(mgr.ListCores()) != 1 {
		t.Fatalf("拒绝删除时内核配置不应被删除: %#v", mgr.ListCores())
	}
}

func TestDeleteCoreRemovesSavedDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome", "unused")
	if err := os.MkdirAll(filepath.Join(coreDir, "nested"), 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "nested", "marker.txt"), []byte("core"), 0o644); err != nil {
		t.Fatalf("写入内核测试文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{{
		CoreId:    "core-unused",
		CoreName:  "Unused",
		CorePath:  "chrome/unused",
		IsDefault: true,
	}}
	mgr := NewManager(cfg, root)

	if err := mgr.DeleteCore("core-unused"); err != nil {
		t.Fatalf("删除未使用内核失败: %v", err)
	}
	if _, err := os.Stat(coreDir); !os.IsNotExist(err) {
		t.Fatalf("内核保存目录应被删除，实际错误=%v", err)
	}
	if len(mgr.ListCores()) != 0 {
		t.Fatalf("内核配置应被删除: %#v", mgr.ListCores())
	}
}

func TestSaveCoreRejectsEquivalentRelativeAndAbsolutePaths(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mgr := NewManager(config.DefaultConfig(), root)
	if err := mgr.SaveCore(CoreInput{
		CoreId:    "core-relative",
		CoreName:  "Relative Core",
		CorePath:  "chrome/shared",
		IsDefault: true,
	}); err != nil {
		t.Fatalf("保存第一个内核失败: %v", err)
	}

	err := mgr.SaveCore(CoreInput{
		CoreId:   "core-absolute",
		CoreName: "Absolute Core",
		CorePath: filepath.Join(root, "chrome", "shared"),
	})
	if err == nil || !strings.Contains(err.Error(), "不能重复添加") {
		t.Fatalf("相对/绝对路径重复时应拒绝保存，实际错误=%v", err)
	}
	if len(mgr.ListCores()) != 1 {
		t.Fatalf("重复路径不应产生第二条内核配置: %#v", mgr.ListCores())
	}
}

func TestDeleteDuplicateUnusedCoreKeepsSharedDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sharedDir := filepath.Join(root, "chrome", "shared")
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatalf("创建共享内核目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sharedDir, "marker.txt"), []byte("shared"), 0o644); err != nil {
		t.Fatalf("写入共享内核测试文件失败: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{
		{
			CoreId:    "core-used",
			CoreName:  "Used Core",
			CorePath:  sharedDir,
			IsDefault: true,
		},
		{
			CoreId:   "core-unused",
			CoreName: "Unused Duplicate",
			CorePath: "chrome/shared",
		},
	}
	cfg.Browser.Profiles = []config.BrowserProfileConfig{{ProfileId: "profile-1", CoreId: "core-used"}}
	mgr := NewManager(cfg, root)

	if err := mgr.DeleteCore("core-unused"); err != nil {
		t.Fatalf("删除未使用的重复内核配置失败: %v", err)
	}
	if _, err := os.Stat(sharedDir); err != nil {
		t.Fatalf("仍被使用的共享内核目录不应被删除: %v", err)
	}
	if len(mgr.ListCores()) != 1 || mgr.ListCores()[0].CoreId != "core-used" {
		t.Fatalf("应仅删除未使用的重复配置: %#v", mgr.ListCores())
	}
}
