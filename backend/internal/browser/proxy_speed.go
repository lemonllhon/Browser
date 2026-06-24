package browser

import (
	"sync"
	"time"
)

// SpeedTestFunc 执行单个代理测速的函数类型
type SpeedTestFunc func(proxyId string) (ok bool, latencyMs int64, err string)

// ProxySpeedSkipFunc returns true when a proxy should be skipped by the
// automatic speed scheduler.
type ProxySpeedSkipFunc func(proxy Proxy) bool

// ProxySpeedScheduler 代理测速定时调度器
type ProxySpeedScheduler struct {
	dao       ProxyDAO
	testFn    SpeedTestFunc
	skipFn    ProxySpeedSkipFunc
	interval  time.Duration
	concLimit int
	onUpdated func()
	stopCh    chan struct{}
	mu        sync.Mutex
	running   bool
}

// NewProxySpeedScheduler 创建调度器，interval 为测速间隔，concLimit 为并发数
func NewProxySpeedScheduler(dao ProxyDAO, testFn SpeedTestFunc, interval time.Duration, concLimit int, onUpdated ...func()) *ProxySpeedScheduler {
	if concLimit <= 0 {
		concLimit = 5
	}
	var updateCallback func()
	if len(onUpdated) > 0 {
		updateCallback = onUpdated[0]
	}
	return &ProxySpeedScheduler{
		dao:       dao,
		testFn:    testFn,
		interval:  interval,
		concLimit: concLimit,
		onUpdated: updateCallback,
		stopCh:    make(chan struct{}),
	}
}

func (s *ProxySpeedScheduler) SetSkipFunc(skipFn ProxySpeedSkipFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.skipFn = skipFn
}

// Start 启动定时任务（非阻塞）
func (s *ProxySpeedScheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.running = true
	go s.loop()
}

// Stop 停止定时任务
func (s *ProxySpeedScheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	close(s.stopCh)
}

// RunOnce 立即执行一轮测速（可手动触发）
func (s *ProxySpeedScheduler) RunOnce() {
	go s.runAll()
}

func (s *ProxySpeedScheduler) loop() {
	// 启动后延迟 10s 跑第一轮，避免影响启动速度
	select {
	case <-time.After(10 * time.Second):
	case <-s.stopCh:
		return
	}
	s.runAll()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.runAll()
		case <-s.stopCh:
			return
		}
	}
}

func (s *ProxySpeedScheduler) runAll() {
	proxies, err := s.dao.List()
	if err != nil || len(proxies) == 0 {
		return
	}

	sem := make(chan struct{}, s.concLimit)
	var wg sync.WaitGroup
	var persistedMu sync.Mutex
	persistedAny := false
	s.mu.Lock()
	skipFn := s.skipFn
	s.mu.Unlock()

	for _, p := range proxies {
		if skipFn != nil && skipFn(p) {
			continue
		}
		// 跳过直连（无意义测速）
		if p.ProxyConfig == "direct://" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(proxyId string) {
			defer wg.Done()
			defer func() { <-sem }()

			ok, latencyMs, _ := s.testFn(proxyId)
			testedAt := time.Now().Format(time.RFC3339)
			if err := s.dao.UpdateSpeedResult(proxyId, ok, latencyMs, testedAt); err == nil {
				persistedMu.Lock()
				persistedAny = true
				persistedMu.Unlock()
			}
		}(p.ProxyId)
	}
	wg.Wait()
	if persistedAny && s.onUpdated != nil {
		s.onUpdated()
	}
}
