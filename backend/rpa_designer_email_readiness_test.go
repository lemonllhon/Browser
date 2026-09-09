package backend

import (
	"encoding/json"
	"strings"
	"testing"
)

func rpaDesignerEmailReadinessTestSettings(poolAccounts string) map[string]any {
	return map[string]any{
		"emailAccountPoolJson":    poolAccounts,
		"cloudflareTempEmailJson": "{}",
	}
}

func TestRpaDesignerEmailReadinessGeneratePoolMissing(t *testing.T) {
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "generate", "provider": "outlook-pool"},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if readiness.Ready {
		t.Fatal("generate with empty pool must not be ready")
	}
	if readiness.Mode != "generate" || readiness.Provider != "outlook-pool" {
		t.Fatalf("unexpected mode/provider: %s/%s", readiness.Mode, readiness.Provider)
	}
	if len(readiness.Missing) != 1 || !strings.Contains(readiness.Missing[0], "账号池") {
		t.Fatalf("missing = %v", readiness.Missing)
	}
	if !strings.Contains(readiness.Summary, "待用户配置") {
		t.Fatalf("summary = %q", readiness.Summary)
	}
}

func TestRpaDesignerEmailReadinessGeneratePoolReady(t *testing.T) {
	pool := `[{"id":"a1","email":"user@hotmail.com","enabled":true}]`
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "generate"},
		rpaDesignerEmailReadinessTestSettings(pool),
	)
	if !readiness.Ready {
		t.Fatalf("generate with available pool must be ready: %+v", readiness)
	}
	if readiness.Provider != "outlook-pool" {
		t.Fatalf("default provider = %q; want outlook-pool", readiness.Provider)
	}
	if readiness.AvailableAccounts != 1 {
		t.Fatalf("available accounts = %d", readiness.AvailableAccounts)
	}
}

func TestRpaDesignerEmailReadinessDisabledAndInvalidAccounts(t *testing.T) {
	pool := `[{"id":"a1","email":"a@hotmail.com","enabled":false},{"id":"a2","email":"","enabled":true}]`
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "generate"},
		rpaDesignerEmailReadinessTestSettings(pool),
	)
	if readiness.Ready || readiness.AvailableAccounts != 0 {
		t.Fatalf("disabled/invalid accounts must not count: %+v", readiness)
	}
}

func TestRpaDesignerEmailReadinessSelectedAccountMissing(t *testing.T) {
	pool := `[{"id":"a1","email":"a@hotmail.com","enabled":true}]`
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "generate", "accountEmail": "other@hotmail.com"},
		rpaDesignerEmailReadinessTestSettings(pool),
	)
	if readiness.Ready {
		t.Fatal("missing selected account must not be ready")
	}
	if len(readiness.Missing) != 1 || !strings.Contains(readiness.Missing[0], "other@hotmail.com") {
		t.Fatalf("missing = %v", readiness.Missing)
	}
}

func TestRpaDesignerEmailReadinessAPIProviderNotServiceGated(t *testing.T) {
	// API provider 的 endpoint 可以内联在节点配置或由运行时会话解析，
	// 静态就绪检查只拦截账号池缺失，服务校验交给运行时。
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "generate", "provider": "api", "domain": "example.com"},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if !readiness.Ready {
		t.Fatalf("api provider without service config must not be pool-gated: %+v", readiness)
	}
}

func TestRpaDesignerEmailReadinessInlinePoolSatisfies(t *testing.T) {
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{
			"mode":     "generate",
			"provider": "outlook-pool",
			"accounts": []any{map[string]any{"id": "a1", "email": "inline@hotmail.com", "enabled": true}},
		},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if !readiness.Ready {
		t.Fatalf("inline account pool must satisfy readiness: %+v", readiness)
	}
	if readiness.AvailableAccounts != 1 {
		t.Fatalf("available accounts = %d; want 1", readiness.AvailableAccounts)
	}
}

func TestRpaDesignerEmailReadinessReceiveCodeWithSession(t *testing.T) {
	pool := `[{"id":"a1","email":"a@hotmail.com","enabled":true}]`
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "receive-code", "sourceEmailVariableName": "emailAddress"},
		rpaDesignerEmailReadinessTestSettings(pool),
	)
	if !readiness.Ready {
		t.Fatalf("receive-code with session reference and pool must be ready: %+v", readiness)
	}
}

func TestRpaDesignerEmailReadinessReceiveCodeAutoProviderNotPoolGated(t *testing.T) {
	// 收码 provider 由运行时会话决定：显式 auto/空 provider 时不得用空账号池挡 API 会话流程。
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "receive-code", "provider": "auto", "sessionKey": "default"},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if !readiness.Ready {
		t.Fatalf("receive-code with auto provider must not be pool-gated: %+v", readiness)
	}
}

func TestRpaDesignerEmailReadinessReceiveCodeExplicitPoolGated(t *testing.T) {
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "receive-code", "provider": "outlook-pool"},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if readiness.Ready {
		t.Fatal("receive-code with explicit pool provider and empty pool must not be ready")
	}
}

func TestRpaDesignerEmailReadinessUnknownMode(t *testing.T) {
	readiness := rpaDesignerEmailReadinessFromSettings(
		map[string]any{"mode": "reply"},
		rpaDesignerEmailReadinessTestSettings("[]"),
	)
	if readiness.Ready || readiness.Mode != "reply" {
		t.Fatalf("unknown mode must not be ready: %+v", readiness)
	}
}

func TestRpaDesignerEmailReadinessJSONRoundTrip(t *testing.T) {
	readiness := rpaDesignerEmailReadinessFromSettings(map[string]any{"mode": "generate"}, rpaDesignerEmailReadinessTestSettings("[]"))
	encoded, err := json.Marshal(readiness)
	if err != nil {
		t.Fatal(err)
	}
	var decoded RpaDesignerEmailReadiness
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Ready != readiness.Ready || len(decoded.Missing) != len(readiness.Missing) {
		t.Fatalf("round trip mismatch: %+v vs %+v", decoded, readiness)
	}
}

func TestRpaDesignerEmailReadinessLemonMail(t *testing.T) {
	settings := map[string]any{"lemonMailJson": "{}"}
	readiness := rpaDesignerEmailReadinessFromSettings(map[string]any{"mode": "generate", "provider": "lemon-mail"}, settings)
	if readiness.Ready {
		t.Fatal("lemon-mail without service config must not be ready")
	}
	if len(readiness.Missing) == 0 || !strings.Contains(readiness.Missing[0], "Lemon Mail") {
		t.Fatalf("missing = %v", readiness.Missing)
	}

	configured := map[string]any{"lemonMailJson": `{"baseUrl":"https://mail.lemon.vin","adminEmail":"admin@lemon.vin","adminPassword":"pw","domain":"lemon.vin"}`}
	ready := rpaDesignerEmailReadinessFromSettings(map[string]any{"mode": "generate", "provider": "lemon-mail"}, configured)
	if !ready.Ready {
		t.Fatalf("configured lemon-mail must be ready: %+v", ready)
	}
}
