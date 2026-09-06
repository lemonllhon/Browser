package backend

import (
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"sync"
	"testing"
	"time"
)

type countingProxyMaintenanceConfigDAO struct {
	mu     sync.Mutex
	config browser.ProxyMaintenanceConfig
	gets   int
}

func (d *countingProxyMaintenanceConfigDAO) Get() (browser.ProxyMaintenanceConfig, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gets++
	return d.config, nil
}

func (d *countingProxyMaintenanceConfigDAO) Save(config browser.ProxyMaintenanceConfig) error {
	d.mu.Lock()
	d.config = config
	d.mu.Unlock()
	return nil
}

func (d *countingProxyMaintenanceConfigDAO) setEnabled(enabled bool) {
	d.mu.Lock()
	d.config.Enabled = enabled
	d.mu.Unlock()
}

func (d *countingProxyMaintenanceConfigDAO) setAutoDelete(enabled bool) {
	d.mu.Lock()
	d.config.AutoDelete = enabled
	d.mu.Unlock()
}

func (d *countingProxyMaintenanceConfigDAO) getCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.gets
}

func TestProxyMaintenanceCoordinatorDisabledDoesNotPollConfig(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{IntervalM: 60}}
	coordinator := NewProxyMaintenanceCoordinator(&App{proxyMaintenanceConfigDAO: dao})
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	if got := dao.getCount(); got != 1 {
		t.Fatalf("启动时应只读取一次维护配置，实际读取 %d 次", got)
	}
	time.Sleep(1100 * time.Millisecond)
	if got := dao.getCount(); got != 1 {
		t.Fatalf("关闭状态不应轮询维护配置，实际读取 %d 次", got)
	}
	if nextRunAt := coordinator.State()["nextRunAt"]; nextRunAt != "" {
		t.Fatalf("关闭状态不应保留定时任务，nextRunAt=%v", nextRunAt)
	}
}

func TestProxyMaintenanceCoordinatorColdStartSchedulesImmediately(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: true, IntervalM: 60, AutoDelete: true}}
	app := &App{
		proxyMaintenanceConfigDAO: dao,
		browserMgr: &browser.Manager{
			ProxyDAO: &proxyDAOListStub{proxies: []BrowserProxy{}},
		},
	}
	coordinator := NewProxyMaintenanceCoordinator(app)
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	// 冷启动的立即轮在空代理列表下毫秒级完成并重排到 +60min，因此不能在
	// Start() 后同步断言 nextRunAt；改为轮询等待"立即轮已触发"的证据：
	// 出现完成标记（lastCompletedAt 非零）即证明冷启动立即调度生效。
	deadline := time.Now().Add(2 * time.Second)
	for {
		coordinator.mu.Lock()
		nextRunAt, lastCompletedAt := coordinator.nextRunAt, coordinator.lastCompletedAt
		coordinator.mu.Unlock()
		if nextRunAt.IsZero() {
			t.Fatal("冷启动开启维护后应立即可执行一轮维护，nextRunAt 不应为空")
		}
		if !lastCompletedAt.IsZero() {
			break
		}
		if since := time.Since(nextRunAt); since >= -time.Second && since <= 5*time.Second {
			// 立即轮已就绪但尚未执行完成，同样视为调度生效。
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("冷启动应立即调度一轮维护：nextRunAt=%s lastCompletedAt=%s", nextRunAt.Format(time.RFC3339Nano), lastCompletedAt.Format(time.RFC3339Nano))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestProxyMaintenanceCoordinatorColdStartDisabledKeepsZero(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: false, IntervalM: 60}}
	app := &App{
		proxyMaintenanceConfigDAO: dao,
		browserMgr: &browser.Manager{
			ProxyDAO: &proxyDAOListStub{proxies: []BrowserProxy{}},
		},
	}
	coordinator := NewProxyMaintenanceCoordinator(app)
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	coordinator.mu.Lock()
	nextRunAt := coordinator.nextRunAt
	coordinator.mu.Unlock()
	if !nextRunAt.IsZero() {
		t.Fatalf("冷启动关闭维护后不应调度任何轮次: nextRunAt=%s", nextRunAt.Format(time.RFC3339Nano))
	}
}

func TestProxyMaintenanceCoordinatorWakeResetsEventTimer(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{IntervalM: 60}}
	coordinator := NewProxyMaintenanceCoordinator(&App{proxyMaintenanceConfigDAO: dao})
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	dao.setEnabled(true)
	coordinator.Wake()
	if nextRunAt := coordinator.State()["nextRunAt"]; nextRunAt == "" {
		t.Fatal("开启维护后应通过事件设置下一次执行时间")
	}
	if got := dao.getCount(); got != 2 {
		t.Fatalf("开启维护应只额外读取一次配置，实际读取 %d 次", got)
	}

	dao.setEnabled(false)
	coordinator.Wake()
	if nextRunAt := coordinator.State()["nextRunAt"]; nextRunAt != "" {
		t.Fatalf("关闭维护后应立即取消定时任务，nextRunAt=%v", nextRunAt)
	}
	if got := dao.getCount(); got != 3 {
		t.Fatalf("关闭维护应只额外读取一次配置，实际读取 %d 次", got)
	}
}

func TestProxyMaintenanceCoordinatorReadsLatestAutoDeleteSetting(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: true, IntervalM: 60, AutoDelete: true}}
	coordinator := NewProxyMaintenanceCoordinator(&App{proxyMaintenanceConfigDAO: dao})
	if !coordinator.autoDeleteEnabled() {
		t.Fatal("自动删除开启时应允许维护轮次进入清理阶段")
	}

	dao.setAutoDelete(false)
	if coordinator.autoDeleteEnabled() {
		t.Fatal("自动删除关闭后，运行中的维护轮次应立即停止后续清理")
	}
}

func TestSavingAutoDeleteDoesNotRescheduleMaintenance(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: true, IntervalM: 60, AutoDelete: true}}
	app := &App{proxyMaintenanceConfigDAO: dao}
	coordinator := NewProxyMaintenanceCoordinator(app)
	app.proxyMaintenanceCoordinator = coordinator
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	coordinator.mu.Lock()
	before := coordinator.nextRunAt
	coordinator.mu.Unlock()
	saved, err := app.BrowserProxyMaintenanceConfigSave(BrowserProxyMaintenanceConfig{Enabled: true, IntervalM: 60, AutoDelete: false})
	if err != nil {
		t.Fatalf("关闭自动删除失败: %v", err)
	}
	coordinator.mu.Lock()
	after := coordinator.nextRunAt
	coordinator.mu.Unlock()
	if saved.AutoDelete {
		t.Fatal("保存结果应保持自动删除关闭")
	}
	if !before.Equal(after) {
		t.Fatalf("仅切换自动删除不应重置定时维护: before=%s after=%s", before, after)
	}
	stored, err := dao.Get()
	if err != nil || stored.AutoDelete {
		t.Fatalf("后端应持久化自动删除关闭值: got=%#v err=%v", stored, err)
	}
}

func TestSavingMaintenanceScheduleReprogramsAndCancelsTimer(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: true, IntervalM: 60, AutoDelete: true}}
	app := &App{proxyMaintenanceConfigDAO: dao}
	coordinator := NewProxyMaintenanceCoordinator(app)
	app.proxyMaintenanceCoordinator = coordinator
	coordinator.Start()
	t.Cleanup(coordinator.Stop)

	coordinator.mu.Lock()
	before := coordinator.nextRunAt
	coordinator.mu.Unlock()
	if _, err := app.BrowserProxyMaintenanceConfigSave(BrowserProxyMaintenanceConfig{Enabled: true, IntervalM: 120, AutoDelete: true}); err != nil {
		t.Fatalf("修改定时维护间隔失败: %v", err)
	}
	coordinator.mu.Lock()
	afterIntervalChange := coordinator.nextRunAt
	coordinator.mu.Unlock()
	if !afterIntervalChange.After(before.Add(59 * time.Minute)) {
		t.Fatalf("间隔改为 120 分钟后应重新编排后端定时器: before=%s after=%s", before, afterIntervalChange)
	}

	if _, err := app.BrowserProxyMaintenanceConfigSave(BrowserProxyMaintenanceConfig{Enabled: false, IntervalM: 120, AutoDelete: true}); err != nil {
		t.Fatalf("关闭定时维护失败: %v", err)
	}
	coordinator.mu.Lock()
	afterDisabled := coordinator.nextRunAt
	coordinator.mu.Unlock()
	if !afterDisabled.IsZero() {
		t.Fatalf("关闭全局自动刷新后应立即取消后端定时器: nextRunAt=%s", afterDisabled)
	}
}

func TestProxyMaintenanceSkipsRuntimeBuiltinProxies(t *testing.T) {
	tests := []struct {
		name string
		item BrowserProxy
		skip bool
	}{
		{name: "direct id", item: BrowserProxy{ProxyId: "__direct__", ProxyConfig: "direct://"}, skip: true},
		{name: "local app proxy", item: BrowserProxy{ProxyId: "__local__", ProxyConfig: "http://127.0.0.1:7890"}, skip: true},
		{name: "ordinary local socks node", item: BrowserProxy{ProxyId: "proxy-1", ProxyConfig: "socks5://127.0.0.1:1080"}, skip: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldSkipProxyMaintenance(test.item); got != test.skip {
				t.Fatalf("shouldSkipProxyMaintenance() = %v, want %v", got, test.skip)
			}
		})
	}
}

func TestConfirmedFailedProxyMatchesManualCleanupWithoutTwoRoundDelay(t *testing.T) {
	item := BrowserProxy{
		ProxyId:           "proxy-failed",
		ProxyConfig:       "socks5://127.0.0.1:1080",
		LastProbeMetaJSON: `{"status":"target_failed","consecutiveTargetFailures":1}`,
	}
	meta := config.BrowserProxyProbeMeta{}
	if !isConfirmedFailedProxy(item, &meta) {
		t.Fatal("单轮结构化检测确认 target_failed 后，自动删除应与手动清理一样允许删除")
	}

	for _, test := range []struct {
		name string
		item BrowserProxy
	}{
		{name: "front unavailable", item: BrowserProxy{ProxyId: "proxy-front", ProxyConfig: "socks5://127.0.0.1:1080", LastProbeMetaJSON: `{"status":"front_unavailable"}`}},
		{name: "builtin direct", item: BrowserProxy{ProxyId: "__direct__", ProxyConfig: "direct://", LastProbeMetaJSON: `{"status":"target_failed"}`}},
		{name: "malformed", item: BrowserProxy{ProxyId: "proxy-malformed", ProxyConfig: "socks5://127.0.0.1:1080", LastProbeMetaJSON: "{"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if isConfirmedFailedProxy(test.item, &config.BrowserProxyProbeMeta{}) {
				t.Fatalf("%s 不应进入自动删除", test.name)
			}
		})
	}
}
