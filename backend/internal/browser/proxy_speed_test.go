package browser

import (
	"testing"
	"time"
)

type proxySpeedSchedulerTestDAO struct {
	proxies []Proxy
	updates map[string]int
}

func (d *proxySpeedSchedulerTestDAO) List() ([]Proxy, error) {
	return append([]Proxy{}, d.proxies...), nil
}

func (d *proxySpeedSchedulerTestDAO) ListByGroup(groupName string) ([]Proxy, error) {
	return nil, nil
}

func (d *proxySpeedSchedulerTestDAO) ListGroups() ([]string, error) {
	return nil, nil
}

func (d *proxySpeedSchedulerTestDAO) Upsert(proxy Proxy) error {
	return nil
}

func (d *proxySpeedSchedulerTestDAO) Delete(proxyId string) error {
	return nil
}

func (d *proxySpeedSchedulerTestDAO) UpdateSpeedResult(proxyId string, ok bool, latencyMs int64, testedAt string) error {
	if d.updates == nil {
		d.updates = make(map[string]int)
	}
	d.updates[proxyId]++
	return nil
}

func (d *proxySpeedSchedulerTestDAO) UpdateIPHealthResult(proxyId string, healthJSON string) error {
	return nil
}

func TestProxySpeedSchedulerSkipFunc(t *testing.T) {
	dao := &proxySpeedSchedulerTestDAO{
		proxies: []Proxy{
			{ProxyId: "skip", ProxyConfig: "clash://example"},
			{ProxyId: "run", ProxyConfig: "http://127.0.0.1:8080"},
		},
	}
	tested := make([]string, 0)
	scheduler := NewProxySpeedScheduler(dao, func(proxyId string) (bool, int64, string) {
		tested = append(tested, proxyId)
		return true, 123, ""
	}, time.Minute, 1)
	scheduler.SetSkipFunc(func(proxy Proxy) bool {
		return proxy.ProxyId == "skip"
	})

	scheduler.runAll()

	if len(tested) != 1 || tested[0] != "run" {
		t.Fatalf("expected only run proxy to be tested, got %#v", tested)
	}
	if dao.updates["skip"] != 0 {
		t.Fatalf("expected skipped proxy not to be persisted, got %d updates", dao.updates["skip"])
	}
	if dao.updates["run"] != 1 {
		t.Fatalf("expected run proxy to be persisted once, got %d updates", dao.updates["run"])
	}
}
