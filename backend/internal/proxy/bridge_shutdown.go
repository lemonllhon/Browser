package proxy

import "sync"

// stopBridgeProcessesConcurrently prevents one stuck runtime from making all
// other bridge processes wait for several sequential taskkill timeouts during
// application shutdown. Each process still keeps its own bounded stop timeout.
func stopBridgeProcessesConcurrently[T any](bridges []*T, stop func(*T)) {
	var wg sync.WaitGroup
	for _, bridge := range bridges {
		if bridge == nil {
			continue
		}
		wg.Add(1)
		go func(bridge *T) {
			defer wg.Done()
			stop(bridge)
		}(bridge)
	}
	wg.Wait()
}
