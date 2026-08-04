package backend

import (
	"ant-chrome/backend/internal/browser"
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

func (d *countingProxyMaintenanceConfigDAO) getCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.gets
}

func TestProxyMaintenanceCoordinatorDisabledDoesNotPollConfig(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{IntervalM: 10}}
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

func TestProxyMaintenanceCoordinatorWakeResetsEventTimer(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{IntervalM: 10}}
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
