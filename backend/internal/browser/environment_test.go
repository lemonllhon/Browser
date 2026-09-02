package browser

import (
	"errors"
	"testing"
	"trace-browser/backend/internal/config"
)

type proxyDAOStub struct {
	list []Proxy
	err  error
}

func (s *proxyDAOStub) List() ([]Proxy, error) {
	if s.err != nil {
		return nil, s.err
	}
	return append([]Proxy{}, s.list...), nil
}

func (s *proxyDAOStub) ListByGroup(string) ([]Proxy, error) { return nil, nil }
func (s *proxyDAOStub) ListGroups() ([]string, error)       { return nil, nil }
func (s *proxyDAOStub) Upsert(Proxy) error                  { return nil }
func (s *proxyDAOStub) Delete(string) error                 { return nil }
func (s *proxyDAOStub) UpdateSpeedResult(string, bool, int64, string) error {
	return nil
}
func (s *proxyDAOStub) UpdateIPHealthResult(string, string) error { return nil }

func TestGetProxyConfigByIdPreferDAO(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "pool-1", ProxyConfig: "http://127.0.0.1:9999"},
	}

	mgr := NewManager(cfg, "")
	mgr.ProxyDAO = &proxyDAOStub{
		list: []Proxy{
			{ProxyId: "pool-1", ProxyConfig: "socks5://127.0.0.1:1080"},
		},
	}

	got, ok := mgr.GetProxyConfigById("pool-1")
	if !ok {
		t.Fatalf("expected proxy to be found")
	}
	if got != "socks5://127.0.0.1:1080" {
		t.Fatalf("expected dao proxy config, got=%q", got)
	}
}

func TestGetProxyConfigByIdFallbackToConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "pool-2", ProxyConfig: "http://127.0.0.1:7890"},
	}

	mgr := NewManager(cfg, "")
	mgr.ProxyDAO = &proxyDAOStub{err: errors.New("dao unavailable")}

	got, ok := mgr.GetProxyConfigById("pool-2")
	if !ok {
		t.Fatalf("expected proxy to be found in config fallback")
	}
	if got != "http://127.0.0.1:7890" {
		t.Fatalf("unexpected proxy config: %q", got)
	}
}

func TestApplyDefaultsPersistsStableUserDataDirForBlankProfile(t *testing.T) {
	cfg := config.DefaultConfig()
	mgr := NewManager(cfg, t.TempDir())
	profile := &Profile{ProfileId: "profile-mac-default", ProfileName: "默认实例"}

	if !mgr.ApplyDefaults(profile) {
		t.Fatal("blank user data directory should be reported as a persisted default change")
	}
	if profile.UserDataDir != profile.ProfileId {
		t.Fatalf("blank user data directory should use profile id, got=%q", profile.UserDataDir)
	}
}

func TestApplyDefaultsDoesNotRestoreLegacyArgsForCurrentProfile(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Browser.DefaultFingerprintArgs = []string{"--fingerprint-platform=windows"}
	cfg.Browser.DefaultLaunchArgs = []string{"--use-angle=swiftshader", "--disable-sync"}
	mgr := NewManager(cfg, t.TempDir())
	profile := &Profile{ProfileId: "current", FingerprintRootSeed: "seed", FingerprintArgs: []string{"--fingerprint-brand=legacy"}}

	if !mgr.ApplyDefaults(profile) {
		t.Fatal("current profile cleanup and safe launch defaults should be persisted")
	}
	if len(profile.FingerprintArgs) != 0 {
		t.Fatalf("current profile restored legacy fingerprint args: %#v", profile.FingerprintArgs)
	}
	if len(profile.LaunchArgs) != 1 || profile.LaunchArgs[0] != "--disable-sync" {
		t.Fatalf("current profile restored managed launch args: %#v", profile.LaunchArgs)
	}
}
