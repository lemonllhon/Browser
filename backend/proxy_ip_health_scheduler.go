package backend

import (
	"ant-chrome/backend/internal/logger"
	"strings"
	"sync"
	"time"
)

type proxyIPHealthScheduler struct {
	app       *App
	interval  time.Duration
	freshFor  time.Duration
	concLimit int

	stopCh  chan struct{}
	mu      sync.Mutex
	running bool
	busy    bool
}

func newProxyIPHealthScheduler(app *App, interval time.Duration, freshFor time.Duration, concLimit int) *proxyIPHealthScheduler {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	if freshFor <= 0 {
		freshFor = proxyIPHealthFreshFor
	}
	if concLimit <= 0 {
		concLimit = 3
	}
	return &proxyIPHealthScheduler{
		app:       app,
		interval:  interval,
		freshFor:  freshFor,
		concLimit: concLimit,
		stopCh:    make(chan struct{}),
	}
}

func (s *proxyIPHealthScheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.running = true
	go s.loop()
}

func (s *proxyIPHealthScheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	close(s.stopCh)
}

func (s *proxyIPHealthScheduler) RunOnce() {
	go s.runStale()
}

func (s *proxyIPHealthScheduler) loop() {
	select {
	case <-time.After(20 * time.Second):
	case <-s.stopCh:
		return
	}
	s.runStale()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.runStale()
		case <-s.stopCh:
			return
		}
	}
}

func (s *proxyIPHealthScheduler) runStale() {
	if !s.tryMarkBusy() {
		return
	}
	defer s.clearBusy()

	if s.app == nil {
		return
	}
	proxies := s.app.getLatestProxies()
	candidates := make([]BrowserProxy, 0)
	for _, item := range proxies {
		if strings.TrimSpace(item.ProxyId) == "" || strings.TrimSpace(item.ProxyConfig) == "" || isDirectBrowserProxy(item) {
			continue
		}
		if shouldSkipBackgroundProxyProbe(item) {
			continue
		}
		if hasFreshProxyIPHealth(item, s.freshFor) {
			continue
		}
		candidates = append(candidates, item)
	}
	if len(candidates) == 0 {
		return
	}

	log := logger.New("ProxyHealth")
	log.Info("代理池 IP 健康后台维护开始", logger.F("count", len(candidates)))

	sem := make(chan struct{}, s.concLimit)
	var wg sync.WaitGroup
	var changedMu sync.Mutex
	changedAny := false
	for _, item := range candidates {
		wg.Add(1)
		sem <- struct{}{}
		go func(item BrowserProxy) {
			defer wg.Done()
			defer func() { <-sem }()
			if _, changed := s.app.refreshProxyIPHealthIfStale(item, proxies); changed {
				changedMu.Lock()
				changedAny = true
				changedMu.Unlock()
			}
		}(item)
	}
	wg.Wait()
	if changedAny {
		s.app.emitBrowserProxiesUpdated()
	}
	log.Info("代理池 IP 健康后台维护完成", logger.F("count", len(candidates)))
}

func (s *proxyIPHealthScheduler) tryMarkBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running || s.busy {
		return false
	}
	s.busy = true
	return true
}

func (s *proxyIPHealthScheduler) clearBusy() {
	s.mu.Lock()
	s.busy = false
	s.mu.Unlock()
}

func (a *App) queueProxyIPHealthMaintenance() {
	if a == nil || a.ipHealthScheduler == nil {
		return
	}
	a.ipHealthScheduler.RunOnce()
}
