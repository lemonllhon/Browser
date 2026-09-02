package browser

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
)

func newSQLiteBrowserTestDB(t *testing.T) *database.DB {
	t.Helper()

	db, err := database.NewDB(filepath.Join(t.TempDir(), "trace-browser-test.db"))
	if err != nil {
		t.Fatalf("创建测试数据库失败: %v", err)
	}
	if err := db.Migrate(); err != nil {
		_ = db.Close()
		t.Fatalf("迁移测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func TestSQLiteProfileDAOPersistsProxyRotationCycle(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProfileDAO(db.GetConn())
	want := &Profile{
		ProfileId:                    "profile-rotation-cycle",
		ProfileName:                  "Rotation Cycle",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchLastProxyId:   "p3",
		AutoProxySwitchUsedProxyIds:  []string{"p1", "p2", "p3"},
		AutoProxySwitchIntervalM:     5,
		AutoProxySwitchGroupName:     "",
		AutoProxySwitchRotateByGroup: true,
		AutoProxySwitchFixed:         true,
		IsLocked:                     true,
	}
	if err := dao.Upsert(want); err != nil {
		t.Fatalf("保存代理轮换周期失败: %v", err)
	}
	got, err := dao.GetById(want.ProfileId)
	if err != nil {
		t.Fatalf("读取代理轮换周期失败: %v", err)
	}
	if got.AutoProxySwitchLastProxyId != "p3" || !reflect.DeepEqual(got.AutoProxySwitchUsedProxyIds, want.AutoProxySwitchUsedProxyIds) {
		t.Fatalf("代理轮换周期未完整持久化: got=%#v want=%#v", got.AutoProxySwitchUsedProxyIds, want.AutoProxySwitchUsedProxyIds)
	}
	if !got.AutoProxySwitchFixed || !got.IsLocked {
		t.Fatalf("实例固定轮询或锁定状态未持久化: fixed=%v locked=%v", got.AutoProxySwitchFixed, got.IsLocked)
	}
}

func TestManagerLockedProfileRejectsDeleteUntilUnlocked(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProfileDAO(db.GetConn())
	mgr := NewManager(config.DefaultConfig(), t.TempDir())
	mgr.ProfileDAO = dao
	mgr.InitData()
	profile := &Profile{ProfileId: "locked-profile", ProfileName: "Locked", IsLocked: true}
	mgr.Profiles[profile.ProfileId] = profile
	if err := dao.Upsert(profile); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Delete(profile.ProfileId); err == nil || !strings.Contains(err.Error(), "已锁定") {
		t.Fatalf("expected locked delete rejection, got %v", err)
	}
	if _, err := mgr.SetLocked(profile.ProfileId, false); err != nil {
		t.Fatalf("unlock profile: %v", err)
	}
	if err := mgr.Delete(profile.ProfileId); err != nil {
		t.Fatalf("delete unlocked profile: %v", err)
	}
}

func TestManagerConfirmFingerprintMigrationPersistsResolutionAndSnapshot(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProfileDAO(db.GetConn())
	legacy := &Profile{
		ProfileId:       "legacy-profile",
		ProfileName:     "Legacy",
		FingerprintArgs: []string{"--fingerprint=123"},
		LaunchArgs:      []string{"--fingerprint-font-mode=strict", "--disable-sync"},
	}
	if err := dao.Upsert(legacy); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(config.DefaultConfig(), t.TempDir())
	mgr.ProfileDAO = dao
	preflight, err := mgr.FingerprintMigrationPreflight(legacy.ProfileId)
	if err != nil || !preflight.Blocked || preflight.Reason != "legacy-gpu-intent-ambiguous" {
		t.Fatalf("unexpected migration preflight: %#v err=%v", preflight, err)
	}

	if _, err := mgr.ConfirmFingerprintMigration(legacy.ProfileId, ""); err == nil || !strings.Contains(err.Error(), "fingerprint-migration-needs-user-resolution") {
		t.Fatalf("ambiguous migration should require an explicit GPU resolution: %v", err)
	}
	migrated, err := mgr.ConfirmFingerprintMigration(legacy.ProfileId, "native")
	if err != nil {
		t.Fatalf("confirm fingerprint migration: %v", err)
	}
	if migrated.FingerprintRootSeed == "" || migrated.FingerprintIntent.Migration.Status != "current" || len(migrated.FingerprintArgs) != 0 {
		t.Fatalf("migration did not produce a current v2 profile: %#v", migrated)
	}

	stored, err := dao.GetById(legacy.ProfileId)
	if err != nil {
		t.Fatal(err)
	}
	wantSnapshot := []string{"--fingerprint=123", "--fingerprint-font-mode=strict", "--disable-sync"}
	if stored.FingerprintRootSeed == "" || stored.FingerprintIntent.Migration.Status != "current" || !reflect.DeepEqual(stored.FingerprintLegacySnapshot, wantSnapshot) || !reflect.DeepEqual(stored.LaunchArgs, []string{"--disable-sync"}) {
		t.Fatalf("migration was not persisted atomically: %#v", stored)
	}
}

func TestManagerFingerprintMigrationPreservesRawLaunchEvidence(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProfileDAO(db.GetConn())
	legacy := &Profile{
		ProfileId:   "legacy-swiftshader",
		ProfileName: "Legacy SwiftShader",
		LaunchArgs:  []string{"--use-angle=swiftshader", "--use-webgpu-adapter=swiftshader", "--disable-sync"},
	}
	if err := dao.Upsert(legacy); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(config.DefaultConfig(), t.TempDir())
	mgr.ProfileDAO = dao
	preflight, err := mgr.FingerprintMigrationPreflight(legacy.ProfileId)
	if err != nil || preflight.Blocked || preflight.Intent.RequestedGPUMode != "swiftshader" {
		t.Fatalf("raw launch evidence was not classified: %#v err=%v", preflight, err)
	}
	if _, err := mgr.ConfirmFingerprintMigration(legacy.ProfileId, ""); err != nil {
		t.Fatalf("confirm fingerprint migration: %v", err)
	}

	stored, err := dao.GetById(legacy.ProfileId)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored.FingerprintLegacySnapshot, legacy.LaunchArgs) || !reflect.DeepEqual(stored.LaunchArgs, []string{"--disable-sync"}) {
		t.Fatalf("raw launch evidence was not preserved and retired atomically: %#v", stored)
	}
}

func TestSQLiteProxyRouteDAOChainRoundTrip(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProxyRouteDAO(db.GetConn())
	want := ProxyRoute{
		RouteId:   "chain-route-1",
		RouteName: "海外前置到固定出口",
		Enabled:   true,
		Mode:      "chain",
		Chain: ProxyRouteChain{
			FrontTargetType: "proxy_id",
			FrontProxyIds:   []string{"front-1", "front-2"},
			FinalProxyId:    "exit-1",
		},
		DefaultTargetType: "direct",
		Rules:             []ProxyRouteRule{},
	}
	if err := dao.Upsert(want); err != nil {
		t.Fatalf("保存前置链式代理失败: %v", err)
	}
	got, err := dao.GetByID(want.RouteId)
	if err != nil {
		t.Fatalf("读取前置链式代理失败: %v", err)
	}
	if got.Mode != "chain" || got.Chain.FinalProxyId != "exit-1" || len(got.Chain.FrontProxyIds) != 2 || got.Chain.FrontProxyIds[1] != "front-2" {
		t.Fatalf("前置链式代理未完整持久化: %#v", got)
	}
}

func TestSQLiteCoreDAOSetDefaultMissingKeepsExistingDefault(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteCoreDAO(db.GetConn())

	if err := dao.Upsert(Core{CoreId: "core-a", CoreName: "Core A", CorePath: "chrome/a", IsDefault: true}); err != nil {
		t.Fatalf("保存默认内核失败: %v", err)
	}
	if err := dao.Upsert(Core{CoreId: "core-b", CoreName: "Core B", CorePath: "chrome/b"}); err != nil {
		t.Fatalf("保存备用内核失败: %v", err)
	}

	err := dao.SetDefault("missing-core")
	if err == nil || !strings.Contains(err.Error(), "内核不存在") {
		t.Fatalf("期望缺失内核返回错误，实际=%v", err)
	}

	cores, err := dao.List()
	if err != nil {
		t.Fatalf("查询内核失败: %v", err)
	}
	defaults := defaultCoreIDs(cores)
	if len(defaults) != 1 || defaults[0] != "core-a" {
		t.Fatalf("缺失内核设置默认不应清空原默认，defaults=%v cores=%#v", defaults, cores)
	}
}

func TestSQLiteCoreDAOUpsertDefaultLeavesSingleDefault(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteCoreDAO(db.GetConn())

	if err := dao.Upsert(Core{CoreId: "core-a", CoreName: "Core A", CorePath: "chrome/a", IsDefault: true}); err != nil {
		t.Fatalf("保存 core-a 失败: %v", err)
	}
	if err := dao.Upsert(Core{CoreId: "core-b", CoreName: "Core B", CorePath: "chrome/b", IsDefault: true}); err != nil {
		t.Fatalf("保存 core-b 失败: %v", err)
	}

	cores, err := dao.List()
	if err != nil {
		t.Fatalf("查询内核失败: %v", err)
	}
	defaults := defaultCoreIDs(cores)
	if len(defaults) != 1 || defaults[0] != "core-b" {
		t.Fatalf("期望仅 core-b 为默认，defaults=%v cores=%#v", defaults, cores)
	}
}

func TestManagerDeleteDefaultCorePromotesRemainingDAOCore(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	mgr := NewManager(config.DefaultConfig(), t.TempDir())
	mgr.CoreDAO = NewSQLiteCoreDAO(db.GetConn())

	if err := mgr.SaveCore(CoreInput{CoreId: "core-a", CoreName: "Core A", CorePath: "chrome/a", IsDefault: true}); err != nil {
		t.Fatalf("保存默认内核失败: %v", err)
	}
	if err := mgr.SaveCore(CoreInput{CoreId: "core-b", CoreName: "Core B", CorePath: "chrome/b"}); err != nil {
		t.Fatalf("保存备用内核失败: %v", err)
	}

	if err := mgr.DeleteCore("core-a"); err != nil {
		t.Fatalf("删除默认内核失败: %v", err)
	}
	defaults := defaultCoreIDs(mgr.ListCores())
	if len(defaults) != 1 || defaults[0] != "core-b" {
		t.Fatalf("删除默认内核后应提升剩余内核，defaults=%v cores=%#v", defaults, mgr.ListCores())
	}
}

func TestSQLiteProxyDAOUpsertClearsProbeCacheWhenConfigChanges(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProxyDAO(db.GetConn())

	if err := dao.Upsert(Proxy{ProxyId: "proxy-1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:1000"}); err != nil {
		t.Fatalf("保存代理失败: %v", err)
	}
	if err := dao.UpdateSpeedResult("proxy-1", true, 123, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("保存测速结果失败: %v", err)
	}
	if err := dao.UpdateIPHealthResult("proxy-1", `{"ok":true,"country":"US"}`); err != nil {
		t.Fatalf("保存 IP 健康结果失败: %v", err)
	}

	if err := dao.Upsert(Proxy{ProxyId: "proxy-1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:1000"}); err != nil {
		t.Fatalf("同配置更新代理失败: %v", err)
	}
	list, err := dao.List()
	if err != nil {
		t.Fatalf("查询代理失败: %v", err)
	}
	if len(list) != 1 || list[0].LastLatencyMs != 123 || !list[0].LastTestOk || list[0].LastIPHealthJSON == "" {
		t.Fatalf("同配置更新不应清理缓存: %#v", list)
	}

	if err := dao.Upsert(Proxy{ProxyId: "proxy-1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:2000"}); err != nil {
		t.Fatalf("变更配置更新代理失败: %v", err)
	}
	list, err = dao.List()
	if err != nil {
		t.Fatalf("再次查询代理失败: %v", err)
	}
	if len(list) != 1 || list[0].LastLatencyMs != -1 || list[0].LastTestOk || list[0].LastTestedAt != "" || list[0].LastIPHealthJSON != "" {
		t.Fatalf("配置变化应清理测速/IP 健康缓存: %#v", list)
	}
}

func TestSQLiteProxyDAOUpsertAcceptsFreshPreviewProbeForSameConfig(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProxyDAO(db.GetConn())
	base := Proxy{ProxyId: "proxy-preview", ProxyName: "Preview", ProxyConfig: "http://127.0.0.1:1080"}
	if err := dao.Upsert(base); err != nil {
		t.Fatalf("保存代理失败: %v", err)
	}

	fresh := base
	fresh.LastLatencyMs = 88
	fresh.LastTestOk = true
	fresh.LastTestedAt = "2026-08-14T08:00:00Z"
	fresh.LastIPHealthJSON = `{"ok":true,"ip":"203.0.113.88"}`
	fresh.LastProbeMetaJSON = `{"status":"passed","probeKind":"ip_health"}`
	if err := dao.Upsert(fresh); err != nil {
		t.Fatalf("保存预览检测结果失败: %v", err)
	}

	list, err := dao.List()
	if err != nil {
		t.Fatalf("查询代理失败: %v", err)
	}
	if len(list) != 1 || list[0].LastLatencyMs != 88 || !list[0].LastTestOk || list[0].LastIPHealthJSON != fresh.LastIPHealthJSON || list[0].LastProbeMetaJSON != fresh.LastProbeMetaJSON {
		t.Fatalf("同配置代理应接收本次导入预览的最新检测结果: %#v", list)
	}
}

func TestSQLiteProxyDAOPreservesSourceDisplayName(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	dao := NewSQLiteProxyDAO(db.GetConn())

	proxy := Proxy{
		ProxyId: "proxy-source-name", ProxyName: "US 01", ProxyConfig: "http://127.0.0.1:1080",
		SourceID: "source-us", SourceURL: "https://example.test/sub", SourceDisplayName: "美国健康节点",
		SourceNamePrefix: "US", SourceFilterJSON: `{"countryFilter":"US","healthFilter":"ok"}`,
	}
	if err := dao.Upsert(proxy); err != nil {
		t.Fatalf("保存带资源名称的代理失败: %v", err)
	}
	list, err := dao.List()
	if err != nil {
		t.Fatalf("查询带资源名称的代理失败: %v", err)
	}
	if len(list) != 1 || list[0].SourceDisplayName != proxy.SourceDisplayName {
		t.Fatalf("资源名称未完成数据库往返: %#v", list)
	}
}

func TestSQLiteProxyPolicyAndQuarantineRoundTrip(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	policyDAO := NewSQLiteProxySourcePolicyDAO(db.GetConn())
	maintenanceDAO := NewSQLiteProxyMaintenanceConfigDAO(db.GetConn())
	quarantineDAO := NewSQLiteProxyQuarantineDAO(db.GetConn())

	policy := ProxySourceProbePolicy{
		SourceID: "source-1", ProbePolicyJSON: `{"mode":"chain","frontTargetType":"auto"}`,
		FetchPolicyJSON: `{"mode":"chain","frontTargetType":"country","frontCountry":"US"}`,
		SourceMetaJSON:  `{"sourceUrl":"https://example.test/sub"}`,
	}
	if err := policyDAO.Upsert(policy); err != nil {
		t.Fatalf("保存来源检测策略失败: %v", err)
	}
	gotPolicy, err := policyDAO.Get("source-1")
	if err != nil || gotPolicy.ProbePolicyJSON != policy.ProbePolicyJSON || gotPolicy.FetchPolicyJSON != policy.FetchPolicyJSON || gotPolicy.SourceMetaJSON != policy.SourceMetaJSON {
		t.Fatalf("来源检测策略往返失败: got=%#v err=%v", gotPolicy, err)
	}

	if err := maintenanceDAO.Save(ProxyMaintenanceConfig{Enabled: true, IntervalM: 3, AutoDelete: true}); err != nil {
		t.Fatalf("保存维护配置失败: %v", err)
	}
	maintenance, err := maintenanceDAO.Get()
	if err != nil || !maintenance.Enabled || maintenance.IntervalM != 60 || !maintenance.AutoDelete {
		t.Fatalf("维护配置应持久化并限制最小间隔: got=%#v err=%v", maintenance, err)
	}
	if err := maintenanceDAO.Save(ProxyMaintenanceConfig{Enabled: true, IntervalM: 120, AutoDelete: false}); err != nil {
		t.Fatalf("关闭自动删除配置失败: %v", err)
	}
	maintenance, err = maintenanceDAO.Get()
	if err != nil || !maintenance.Enabled || maintenance.IntervalM != 120 || maintenance.AutoDelete {
		t.Fatalf("自动删除关闭值应完整持久化: got=%#v err=%v", maintenance, err)
	}

	proxyItem := Proxy{ProxyName: "特殊 HTTP 节点", ProxyConfig: "http://user:pass@example.test:8080"}
	item := ProxySourceQuarantine{
		SourceID: "source-1", NodeKey: ProxyQuarantineNodeKey(proxyItem), ProxyName: proxyItem.ProxyName,
		ConfigHash: ProxyConfigHash(proxyItem.ProxyConfig), Reason: "target_failed",
	}
	if err := quarantineDAO.Upsert(item); err != nil {
		t.Fatalf("保存隔离记录失败: %v", err)
	}
	items, err := quarantineDAO.List("source-1")
	if err != nil || len(items) != 1 || items[0].NodeKey != item.NodeKey || items[0].RetryAfter == "" {
		t.Fatalf("隔离记录往返失败: got=%#v err=%v", items, err)
	}
}

func TestSQLiteGroupDAODeleteMovesChildrenAndProfilesInTransaction(t *testing.T) {
	db := newSQLiteBrowserTestDB(t)
	groupDAO := NewSQLiteGroupDAO(db.GetConn())
	profileDAO := NewSQLiteProfileDAO(db.GetConn())

	parent, err := groupDAO.Create(GroupInput{GroupName: "Parent"})
	if err != nil {
		t.Fatalf("创建父分组失败: %v", err)
	}
	target, err := groupDAO.Create(GroupInput{GroupName: "Target", ParentId: parent.GroupId})
	if err != nil {
		t.Fatalf("创建待删分组失败: %v", err)
	}
	child, err := groupDAO.Create(GroupInput{GroupName: "Child", ParentId: target.GroupId})
	if err != nil {
		t.Fatalf("创建子分组失败: %v", err)
	}
	if err := profileDAO.Upsert(&Profile{ProfileId: "profile-1", ProfileName: "Profile 1", GroupId: target.GroupId}); err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}

	if err := groupDAO.Delete(target.GroupId); err != nil {
		t.Fatalf("删除分组失败: %v", err)
	}

	movedChild, err := groupDAO.GetById(child.GroupId)
	if err != nil {
		t.Fatalf("查询子分组失败: %v", err)
	}
	if movedChild.ParentId != parent.GroupId {
		t.Fatalf("子分组应移动到父分组: got=%q want=%q", movedChild.ParentId, parent.GroupId)
	}
	movedProfile, err := profileDAO.GetById("profile-1")
	if err != nil {
		t.Fatalf("查询实例失败: %v", err)
	}
	if movedProfile.GroupId != parent.GroupId {
		t.Fatalf("实例应移动到父分组: got=%q want=%q", movedProfile.GroupId, parent.GroupId)
	}
	if _, err := groupDAO.GetById(target.GroupId); err == nil {
		t.Fatalf("待删分组应不存在")
	}
}

func defaultCoreIDs(cores []Core) []string {
	out := make([]string, 0)
	for _, core := range cores {
		if core.IsDefault {
			out = append(out, core.CoreId)
		}
	}
	return out
}
