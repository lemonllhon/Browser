package backend

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/proxy"
)

const (
	proxyQuickProbeTimeout    = 2 * time.Second
	proxyAvailabilityFreshFor = 5 * time.Minute
	proxyAvailabilityCooldown = 20 * time.Second
	proxyLaunchMaxCandidates  = 3
)

// Availability describes the actual runtime path. It is deliberately separate
// from IP health, geography, maintenance failures and subscription quarantine.
type proxyAvailabilityObservation struct {
	OK        bool
	CheckedAt time.Time
}

type proxyAvailabilityFlight struct {
	done chan struct{}
	err  error
}

type proxyAvailabilityService struct {
	app             *App
	db              *sql.DB
	ctx             context.Context
	cancel          context.CancelFunc
	mu              sync.Mutex
	observations    map[string]proxyAvailabilityObservation
	flights         map[string]*proxyAvailabilityFlight
	slots           chan struct{}
	preferredPaths  map[string]string
	preferenceTimes map[string]time.Time
	probe           func(context.Context, proxyRouteCandidate, []BrowserProxy) error
}

func (a *App) availabilityService() *proxyAvailabilityService {
	if a == nil {
		a = &App{}
	}
	a.proxyAvailabilityMu.Lock()
	defer a.proxyAvailabilityMu.Unlock()
	if a.proxyAvailability == nil {
		parent := a.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		s := &proxyAvailabilityService{app: a, ctx: ctx, cancel: cancel, observations: map[string]proxyAvailabilityObservation{}, flights: map[string]*proxyAvailabilityFlight{}, slots: make(chan struct{}, 2)}
		if a.db != nil {
			s.db = a.db.GetConn()
		}
		s.probe = s.probePath
		if s.db != nil {
			rows, err := s.db.Query(`SELECT path_key, ok, checked_at FROM proxy_path_availability WHERE checked_at > ?`, time.Now().Add(-7*24*time.Hour).UnixNano())
			if err == nil {
				for rows.Next() {
					var key string
					var ok bool
					var at int64
					if rows.Scan(&key, &ok, &at) == nil {
						s.observations[key] = proxyAvailabilityObservation{ok, time.Unix(0, at)}
					}
				}
				_ = rows.Close()
			}
		}
		s.preferredPaths = map[string]string{}
		s.preferenceTimes = map[string]time.Time{}
		if s.db != nil {
			rows, err := s.db.Query(`SELECT scope_key, path_key, checked_at FROM proxy_path_preferences`)
			if err == nil {
				for rows.Next() {
					var sourceKey, frontKey string
					var at int64
					if rows.Scan(&sourceKey, &frontKey, &at) == nil {
						s.preferredPaths[sourceKey] = frontKey
						s.preferenceTimes[sourceKey] = time.Unix(0, at)
					}
				}
				_ = rows.Close()
			}
		}
		a.proxyAvailability = s
	}
	return a.proxyAvailability
}

func (a *App) stopProxyAvailability() {
	a.proxyAvailabilityMu.Lock()
	defer a.proxyAvailabilityMu.Unlock()
	if a.proxyAvailability != nil {
		a.proxyAvailability.cancel()
	}
}

func proxyRuntimeIdentity(item BrowserProxy) string {
	// Config includes protocol, endpoint, authentication and transport settings.
	return strings.TrimSpace(item.ProxyConfig) + "\x00dns:" + strings.TrimSpace(item.DnsServers)
}

func proxyPathKey(path proxyRouteCandidate) string {
	value := "direct-path-v1\x00" + proxyRuntimeIdentity(path.exit)
	if path.chained {
		value = "chain-path-v1\x00" + proxyRuntimeIdentity(path.front) + "\x00exit:" + proxyRuntimeIdentity(path.exit)
	}
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

// A chain probe must never authorize direct use of its exit. Legacy direct
// observations are accepted only while both their policy and metadata agree.
func (s *proxyAvailabilityService) directEvidence(item BrowserProxy, now time.Time) (time.Time, bool) {
	policy := (&ProxyProbeService{app: s.app}).effectivePolicy(item, nil)
	meta := config.BrowserProxyProbeMeta{}
	_ = json.Unmarshal([]byte(item.LastProbeMetaJSON), &meta)
	if policy.Mode != "direct" || (meta.ProbeMode != "" && meta.ProbeMode != "direct") {
		return time.Time{}, false
	}
	var latest time.Time
	ok := false
	observe := func(raw string, passed bool) {
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err == nil && !at.After(now) && !at.Before(latest) {
			latest, ok = at, passed
		}
	}
	if health, parsed := parseProxyIPHealth(item.LastIPHealthJSON); parsed {
		observe(health.UpdatedAt, health.Ok)
	}
	observe(item.LastTestedAt, item.LastTestOk)
	if meta.Status == ProxyProbeTargetFailed {
		observe(meta.UpdatedAt, false)
	}
	if s.app != nil && s.app.proxySourcePolicyDAO != nil && parseProxyProbePolicy(item.ProbePolicyJSON, "inherit").Mode == "inherit" && item.SourceID != "" {
		if source, err := s.app.proxySourcePolicyDAO.Get(item.SourceID); err == nil {
			if changedAt, err := time.Parse(time.RFC3339Nano, source.UpdatedAt); err == nil && latest.Before(changedAt) {
				return time.Time{}, false
			}
		}
	}
	return latest, ok
}

// state returns ready, cooldown, history or untested. Old failures expire into
// untested so a recovered node cannot be locked out by a stale failure forever.
func (s *proxyAvailabilityService) state(path proxyRouteCandidate) string {
	status, _ := s.statusSnapshot(path)
	return status
}
func (s *proxyAvailabilityService) statusSnapshot(path proxyRouteCandidate) (string, string) {
	if isDirectBrowserProxy(path.exit) {
		return "ready", ""
	}
	now := time.Now()
	s.mu.Lock()
	observation, found := s.observations[proxyPathKey(path)]
	s.mu.Unlock()
	if !path.chained {
		at, ok := s.directEvidence(path.exit, now)
		if !at.IsZero() && (!found || at.After(observation.CheckedAt)) {
			observation, found = proxyAvailabilityObservation{ok, at}, true
		}
	}
	if !found || observation.CheckedAt.After(now) {
		return "untested", ""
	}
	checkedAt := observation.CheckedAt.Format(time.RFC3339Nano)
	age := now.Sub(observation.CheckedAt)
	if observation.OK && age <= proxyAvailabilityFreshFor {
		return "ready", checkedAt
	}
	if !observation.OK && age <= proxyAvailabilityCooldown {
		return "cooldown", checkedAt
	}
	if observation.OK {
		return "history", checkedAt
	}
	return "untested", checkedAt
}

func (s *proxyAvailabilityService) verify(ctx context.Context, path proxyRouteCandidate, catalog []BrowserProxy) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	lookupStarted := time.Now()
	switch s.state(path) {
	case "ready":
		return true, nil
	case "cooldown":
		return false, fmt.Errorf("节点近期连接失败，正在短暂冷却")
	}
	key := proxyPathKey(path)
	s.mu.Lock()
	flight := s.flights[key]
	if flight == nil {
		// A flight can finish between the state lookup and this lock. Recheck
		// its observation before creating another probe for the same path.
		if observed, ok := s.observations[key]; ok && !observed.CheckedAt.Before(lookupStarted) && !observed.CheckedAt.After(time.Now()) {
			if observed.OK && time.Since(observed.CheckedAt) <= proxyAvailabilityFreshFor {
				s.mu.Unlock()
				return true, nil
			}
			if !observed.OK && time.Since(observed.CheckedAt) <= proxyAvailabilityCooldown {
				s.mu.Unlock()
				return false, fmt.Errorf("节点近期连接失败，正在短暂冷却")
			}
		}
		flight = &proxyAvailabilityFlight{done: make(chan struct{})}
		s.flights[key] = flight
		// The shared probe owns its bounded context: cancellation of one browser
		// launch must not cancel the same verification awaited by another.
		go s.run(key, flight, path, append([]BrowserProxy(nil), catalog...))
	}
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-flight.done:
		return false, flight.err
	}
}

func (s *proxyAvailabilityService) run(key string, flight *proxyAvailabilityFlight, path proxyRouteCandidate, catalog []BrowserProxy) {
	ctx, cancel := context.WithTimeout(s.ctx, proxyQuickProbeTimeout)
	defer cancel()
	var err error
	attempted := false
	select {
	case s.slots <- struct{}{}:
		if acquireBridgeProbe(ctx, true) {
			attempted = true
			err = s.probe(ctx, path, catalog)
			releaseBridgeProbe()
		} else {
			err = ctx.Err()
		}
		<-s.slots
	case <-ctx.Done():
		err = ctx.Err()
	}
	if attempted && s.ctx.Err() == nil {
		s.record(path, err == nil)
	}
	s.mu.Lock()
	flight.err = err
	delete(s.flights, key)
	close(flight.done)
	s.mu.Unlock()
}

func (s *proxyAvailabilityService) record(path proxyRouteCandidate, ok bool) {
	s.recordAt(path, ok, time.Now())
}

func (s *proxyAvailabilityService) recordAt(path proxyRouteCandidate, ok bool, checkedAt time.Time) {
	key := proxyPathKey(path)
	observation := proxyAvailabilityObservation{ok, checkedAt}
	s.mu.Lock()
	if previous, exists := s.observations[key]; exists && !checkedAt.After(previous.CheckedAt) {
		s.mu.Unlock()
		return
	}
	for oldKey, old := range s.observations {
		if time.Since(old.CheckedAt) > 7*24*time.Hour {
			delete(s.observations, oldKey)
		}
	}
	s.observations[key] = observation
	s.mu.Unlock()
	if s.app != nil {
		s.app.emitBrowserProxiesUpdated()
	}
	if s.db != nil {
		// Only the hash and observation are persisted, never node credentials.
		_, _ = s.db.ExecContext(s.ctx, `INSERT INTO proxy_path_availability(path_key, ok, checked_at) VALUES(?,?,?) ON CONFLICT(path_key) DO UPDATE SET ok=excluded.ok, checked_at=excluded.checked_at WHERE excluded.checked_at > checked_at`, key, ok, observation.CheckedAt.UnixNano())
		_, _ = s.db.ExecContext(s.ctx, `DELETE FROM proxy_path_availability WHERE checked_at < ?`, time.Now().Add(-7*24*time.Hour).UnixNano())
	}
}

func (s *proxyAvailabilityService) probePath(ctx context.Context, path proxyRouteCandidate, catalog []BrowserProxy) error {
	resolver := NewProxyChainService(s.app)
	var upstream string
	var release func()
	var err error
	if path.chained {
		upstream, release, err = resolver.ResolveChainedProxyUpstreamWithProxiesContext(ctx, path.exit, path.front, catalog)
	} else {
		upstream, release, err = resolver.ResolveProxyUpstreamWithProxiesContext(ctx, path.exit, catalog)
	}
	if err != nil {
		return err
	}
	defer release()
	result := proxy.DelayTestWithUpstreamContext(ctx, path.exit.ProxyId, upstream, proxyQuickProbeTimeout)
	if !result.Ok {
		return fmt.Errorf("节点快速连通验证失败: %s", result.Error)
	}
	return nil
}

func (a *App) projectProxyAvailability(items []BrowserProxy) []BrowserProxy {
	result := append([]BrowserProxy(nil), items...)
	service := a.availabilityService()
	for i := range result {
		result[i].LaunchStatus, result[i].LaunchCheckedAt = service.statusSnapshot(proxyRouteCandidate{exit: result[i]})
	}
	return result
}

func proxySourceFetchKey(sourceID, rawURL, group string, policy config.BrowserProxyProbePolicy) string {
	sum := sha256.Sum256([]byte(sourceID + "\x00" + rawURL + "\x00" + group + "\x00" + mustJSON(policy)))
	return hex.EncodeToString(sum[:])
}
func (s *proxyAvailabilityService) sourceFront(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(key, "route:") && time.Since(s.preferenceTimes[key]) > proxyAvailabilityCooldown {
		return ""
	}
	return s.preferredPaths[key]
}
func (s *proxyAvailabilityService) rememberSourceFront(key string, front BrowserProxy) {
	s.rememberPath(key, proxyPathKey(proxyRouteCandidate{exit: front}))
}
func (s *proxyAvailabilityService) rememberPath(key, pathKey string) {
	s.mu.Lock()
	if s.preferredPaths[key] == pathKey {
		s.mu.Unlock()
		return
	}
	s.preferredPaths[key] = pathKey
	at := time.Now()
	s.preferenceTimes[key] = at
	s.mu.Unlock()
	if s.db != nil {
		_, _ = s.db.ExecContext(s.ctx, `INSERT INTO proxy_path_preferences(scope_key,path_key,checked_at) VALUES(?,?,?) ON CONFLICT(scope_key) DO UPDATE SET path_key=excluded.path_key, checked_at=excluded.checked_at`, key, pathKey, at.UnixNano())
	}
}
