# Plan 2: Provider Discovery, Protocols, Secrets, And Private Storage

## Goal

Add application-level BYOK settings with bounded endpoint/model discovery,
OpenAI Responses and Chat Completions compatibility, normalized streaming,
operating-system secret storage, and a backup-excluded local-private store.

## Architecture

Go owns all provider calls. A stdlib HTTP/SSE adapter enforces the approved
request budget and no-retry policy. Provider metadata lives in
`data/local-private/rpa-assistant.db`; the API key lives in the OS credential
store. Backup exclusion and archive canaries land before the first private
write. The existing `/settings` page mounts an isolated AI section that never
joins frontend `app_settings` local storage.

Plans 5-6 consume backend-only `InferenceService`, not the low-level Provider,
SecretStore, or key bytes. InferenceService snapshots provider revision/
endpoints/model/protocol, resolves one credential lease internally, invokes the
stateless adapter, and clears/releases key material when the operation ends.

A newly typed replacement key exists transiently in the frontend input and IPC
request until the backend stores it, then the frontend clears it. Stored key
material and credential references are never returned to the frontend.

## Tech Stack

- Go `net/http`, `bufio`, `encoding/json`, `modernc.org/sqlite`.
- `github.com/zalando/go-keyring v0.2.6` as a direct dependency.
- Existing handwritten binary Protobuf IPC and Wails event transport.
- React/Vitest harness established by Plan 1.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- `docs/aegis/baseline/2026-08-29-initial-baseline.md`.
- Approved design sections 6.2-6.3, 8, 14-18, 19-23.
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-01-catalog-validator.md` Gate 1,
  including `shared/rpa` catalog/schema hashes, `CompileSchema`, canonical
  contract types, and `assistant-error.v1`.

## Compatibility Boundary

- Do not place AI metadata or keys in `AppSettings`, `localStorage`,
  `config.yaml`, `app.db`, workflows, logs, exports, or cloud backup.
- Existing settings load/save/reset behavior remains unchanged.
- Existing version-1 backup archives remain importable.
- Full/cloud restore preserves current local-private state and OS credentials;
  only explicit system initialization or AI settings deletion may purge them.
- Do not add page collection, generation, trial permits, or repair behavior.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum implementation plus post-change unit, fault-injection,
  race, archive-canary, IPC, component, and cross-platform conformance tests.
- Reason: TDD mode is off; persistence, secrets, and paid-request behavior still
  require broad regression evidence.
- Verification: commands below plus real OS credential-store gates.

## Verification

```powershell
go test ./backend/internal/backup -count=1
go test ./backend/internal/rpaassistant/provider -count=1
go test ./backend/internal/rpaassistant/store ./backend/internal/rpaassistant/secretstore ./backend/internal/rpaassistant/providersettings -count=1
go test ./backend/internal/transport/protoipc ./backend -run 'Test(RpaAssistantProvider|FullBackupExcludes|CloudFullBackupExcludes|BackupImportRejects|BackupRestorePreserves)' -count=1
go test -race ./backend/internal/rpaassistant/... -count=1
go test ./backend/... -count=1
go vet ./backend/...
npm run test --prefix frontend -- --run src/shared/ipc/rpaAssistant.test.ts src/modules/settings/AIProviderSettingsSection.test.tsx
npm run build --prefix frontend
git diff --check
```

On each Windows, macOS, and Linux release runner:

```powershell
$env:TRACE_RUN_OS_SECRETSTORE_TESTS='1'
go test ./backend/internal/rpaassistant/secretstore -run TestOSSecretStoreConformance -count=1
```

## Planning Readiness

### Requirement Ready Check

- Requirement source: approved design and user-approved automatic URL discovery.
- Scenario: user enters a domain or partial/full OpenAI-compatible path, fetches
  models, tests capability, and stores a BYOK key safely.
- Acceptance: design sections 21.1, 21.2, 21.4, and 22.
- Open blockers: Plan 1 must pass; no additional user decision is required.
- Decision: ready with prerequisite gate.

### Change Necessity

- User-visible need: configurable AI URL/Key, both OpenAI protocols, and model
  discovery.
- No-change option: call providers directly from WebView or use frontend
  settings.
- Why insufficient: it would expose keys, bypass native network policy, and
  enter local storage/backups.
- Minimum boundary: provider, secret, private store, backup policy, IPC, and one
  isolated settings section.
- Decision: code-change.

### Existence Check

- New surfaces: provider adapter, SecretStore, private SQLite store, assistant
  provider IPC, AI settings section.
- Reuse: existing HTTP conventions, apppath, SQLite driver, binary IPC, settings
  page, and backup writer.
- Why existing owners are insufficient: current settings are frontend-only;
  app DB/backup are explicitly wrong for private AI data; no provider owner
  exists.
- Creation proof: each owner enforces an approved trust/persistence boundary.
- Entropy impact: one active provider only; no generic AI platform/profile CRUD.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: stored Key never returns to frontend or backup; transient write-only
  replacement input is cleared after submission; provider has no Runner access.
- Canonical owners: provider package, SecretStore, private store, settings
  service, centralized backup exclusion.
- Overlap to avoid: OpenAI SDK hidden retries, frontend direct requests,
  metadata duplicated in ordinary settings.
- Higher-level simplification: one provider interface normalizes both protocols.
- Retirement: no old AI path exists; temporary test adapters stay test-only.
- Verdict: proceed after Plan 1.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, Plan 1 gate.
- Acknowledged before planning: all required refs and current settings/backup/
  IPC owners.
- Cited in this plan: all required refs.
- Missing refs: none; OS behavior is an execution-time conformance gate.
- Decision: continue.

### Plan Pressure Test

- Owner / contract / retirement: provider adapters stateless; settings service
  owns revisions/cache; private store/SecretStore own persistence.
- Architecture integrity: backup deny precedes every private write.
- Verification: HTTP fault matrix, fake/real secrets, archive canaries, IPC/UI.
- Executability: eight ordered tasks with focused commands.
- Pressure result: proceed after Gate 1.

### Complexity Budget

- Artifact class: source, test, persistence, and security contract complexity.
- Current pressure: settings/App/backup owners are mixed-purpose.
- Projected pressure: within new focused packages; over-budget if provider or
  secret logic enters existing page/App files.
- Budget result: at-risk and governed.
- Planned governance: wiring-only edits, exact line snapshots, no new cohesive
  block over 40 lines in `SettingsPage.tsx` or `app.go`.

### Plan-Time Complexity Check

- Existing pressure: `SettingsPage.tsx`, `app.go`, and backup operations already
  have mixed responsibilities.
- Better boundary: focused packages/components; existing owners receive mounting,
  lifecycle, and policy wiring only.
- Recommendation: add owner files, no provider logic in `SettingsPage.tsx` or
  `app.go`.

### Execution Readiness View

- Intent Lock: settings/discovery/protocol/secret/private storage only.
- Scope Fence: no page context, generation, run permit, or repair.
- Baseline Lock: approved design plus verified Plan 1 hashes/APIs.
- Owner Constraints: stateless Provider; providersettings owns cache/revision;
  SecretStore owns key; private store owns metadata; backup owner owns deny.
- Compatibility: ordinary settings and version-1 archives remain compatible;
  restore preserves private state, explicit Initialize System purges it.
- Retirement: no SDK transport or plaintext fallback ships.
- Task Batches: backup intent/deny, discovery, protocols, secrets, store/service,
  IPC/lifecycle, UI, cross-platform gate.
- Test Obligations: Plan 1 recheck, fault/race/archive/OS/component/build.
- Review Gate: architecture checkpoint before Plan 3.
- Drift / Rewind: any private write before canaries or duplicated cache owner
  returns to this plan.
- Evidence: Plan 1 hashes, archive canaries, OS conformance results.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before first write, record branch/status, Gate 1 evidence/hashes, line counts for
`SettingsPage.tsx`, `app.go`, and `app_backup_ops.go`, and unrelated worktree
paths. Confirm `data/local-private/rpa-assistant.db` does not yet exist.

### Execution Unit Rule

Execute one named Go/TypeScript file or one test matrix row per 2-5 minute unit.
Discovery cases are added one URL class at a time; protocol events one event kind
at a time; secret failures one transition at a time. Run the task's focused
command after each file group and stop on the first unexpected network, secret,
or archive effect.

## File Map

### Create

- `backend/internal/rpaassistant/provider/types.go`, `errors.go`, `url.go`,
  `http.go`, `discovery.go`, `models.go`, `sse.go`, `responses.go`,
  `chat_completions.go`, `selection.go`, and focused tests.
- `backend/internal/rpaassistant/secretstore/store.go`, `keyring.go`,
  `classify_windows.go`, `classify_darwin.go`, `classify_linux.go`,
  `classify_unsupported.go`, and conformance tests.
- `backend/internal/rpaassistant/store/store.go`, `migrations.go`,
  `provider_settings.go`, `secret_operations.go`, and tests.
- `backend/internal/rpaassistant/providersettings/types.go`, `service.go`,
  `operations.go`, `inference.go`, and tests.
- `backend/app_rpa_assistant.go`, `backend/proto_rpa_assistant.go`, and tests.
- `backend/app_cloud_sync_ai_private_test.go`.
- `backend/internal/transport/protoipc/wire_rpa_assistant.go` and tests.
- `frontend/src/shared/ipc/rpaAssistant.ts` and codec tests.
- `frontend/src/modules/settings/aiProviderApi.ts`.
- `frontend/src/modules/settings/AIProviderSettingsSection.tsx` and tests.
- `.github/workflows/ai-secretstore.yml`.

### Modify

- `backend/internal/backup/spec.go`, `backend/app_backup_ops.go`,
  and `backend/app_backup_ops_test.go`.
- `backend/app.go`, `backend/app_shutdown.go`, `backend/proto_browser.go`.
- `frontend/src/shared/ipc/envelope.ts`, `index.ts`,
  `frontend/src/shared/backend/client.ts`, and
  `frontend/src/modules/settings/SettingsPage.tsx`.
- `go.mod` and `go.sum`.

## Task 1: Exclude Private Data Before Any Write

**Files:** backup scope/writer/import/reset owners and tests.

**Why:** current full and cloud backups include the complete `data/` directory.

**Change Necessity:** private storage is unsafe to create until one canonical
backup policy excludes the DB, WAL, SHM, prompts, metadata, and secret canaries.

**Impact / Compatibility:** existing archives remain valid; restore does not
erase local-private state that no archive can restore.

**Steps:**

1. Add a centralized normalized relative-path predicate that denies
   `data/local-private/**` for export and import, including traversal and
   case-normalization variants.
2. Split the shared reset helper into explicit `initialize-system` and
   `restore-reset` intents. Restore-reset preserves local-private paths; explicit
   initialization removes the local-private directory. Later SecretStore wiring
   adds credential deletion to the explicit initialization intent before the
   feature is enabled.
3. Apply the predicate in `backupWritePackageZip` before opening a file and in
   import extraction before creating a path.
4. Add DB/WAL/SHM, prompt, provider metadata, API key, raw page context, private
   selector copy, and native saved-selector canaries.
5. Assert private canaries are absent from manual/cloud archives while the native
   saved selector remains present under the existing workflow contract.
6. Add malicious old-archive entries under `payload/app/data/local-private/`
   and assert they are ignored/rejected without writing.
7. Run the backup-focused tests. Stop if any private canary appears.

**Focused verification:**

```powershell
go test ./backend -run 'Test(FullBackupExcludesAIPrivate|CloudFullBackupExcludesAIPrivate|BackupImportRejectsAIPrivate|BackupRestorePreservesAIPrivate|ExplicitInitializeRemovesAIPrivate)' -count=1
```

Expected: all five named cases execute; private canaries are absent, restore
preserves current private state, and explicit initialization removes it.

**Task 1 execution units:**

| Unit | Exact file/change | Exact proof |
| --- | --- | --- |
| 1A | `app_backup_ops.go`: initialize vs restore-reset intent | `TestBackupResetIntents` |
| 1B | `internal/backup/spec.go`: canonical private deny | `TestAIPrivatePathPolicy` |
| 1C | export walker applies deny before open | `TestFullBackupExcludesAIPrivate` |
| 1D | import extraction denies old/malicious entries | `TestBackupImportRejectsAIPrivate` |
| 1E | cloud export uses same deny | `TestCloudFullBackupExcludesAIPrivate` |
| 1F | restore preserves; explicit initialize removes | two lifecycle tests |
| 1G | DB/WAL/SHM/privacy/native-selector canary matrix | `TestAIPrivateBackupCanaries` |

Run each exact proof through `scripts/verify-go-tests.ps1`; no private database
may be created during Task 1.

## Task 2: Implement Bounded URL And Model Discovery

**Files:** provider URL/discovery/model owners and `httptest` suites.

**Why:** users may enter a domain, `/v1`, a full endpoint, or a nonstandard
prefix and expect automatic detection.

**Change Necessity:** no existing HTTP helper enforces the complete same-origin,
budget, redirect, authorization, timeout, and body-size policy.

**Impact / Compatibility:** network calls occur only after an explicit user
action; no browser/profile proxy is changed.

**Steps:**

1. Parse only `http/https`; reject embedded credentials, invalid hosts, and
   query/fragment persistence.
2. Implement exact-origin comparison using scheme, normalized host, and
   effective port.
3. Generate ordered/deduplicated models/OpenAPI candidates exactly as specified,
   carrying each candidate API root and truncating at six HTTP attempts.
4. Disable automatic redirects; accept one exact-origin `Location` as a counted
   next candidate and reject cross-origin redirects.
5. Apply 3-second connect, 5-second request, 15-second operation, 1MB models,
   and 2MB OpenAPI limits.
6. Send bearer authorization only to exact-origin models/inference candidates,
   never OpenAPI.
7. For HTTP, require loopback/private resolution, bypass environment proxies,
   and return the visible insecure-transport warning; use
   `ProxyFromEnvironment` for HTTPS.
8. Re-resolve and validate every actual dial address against the approved
   host/private policy; do not trust discovery-time DNS. Reject a DNS change to
   public/mixed addresses and test rebinding between probe and dial.
9. Parse OpenAI-compatible model lists defensively, preserve current/manual
   model selection, and derive exact inference endpoints from successful roots,
   explicit endpoints, or same-origin OpenAPI overrides.
10. Cover domain, `/v1`, full endpoints, nonstandard prefixes, redirects, mixed
   DNS results, timeouts, oversized bodies, malformed JSON, auth leakage, and
   cancellation with `httptest`.
11. Run provider discovery tests and expect deterministic request sequences.

**Focused verification:**

```powershell
go test ./backend/internal/rpaassistant/provider -run 'Test(Discover|NormalizeURL|ModelList|Redirect|AuthorizationPolicy|DiscoveryLimits)' -count=1
```

Expected: named cases execute, sequences match fixtures, and no cross-origin
request receives authorization.

**Task 2 execution units:**

| Unit | File/change | Exact proof |
| --- | --- | --- |
| 2A | `url.go`: schemes, credentials, canonical origin | `TestNormalizeURL` |
| 2B | `discovery.go`: ordered six-candidate builder | `TestDiscoveryCandidateOrder` |
| 2C | `http.go`: redirect disabled/counted/exact-origin | `TestRedirectPolicy` |
| 2D | `http.go`: connect/request/operation/body limits | `TestDiscoveryLimits` |
| 2E | `http.go`: authorization header allow/deny | `TestAuthorizationPolicy` |
| 2F | `http.go`: private HTTP, proxy bypass, every-dial DNS | `TestPrivateHTTPAndDNSRebinding` |
| 2G | `models.go`: model parsing/current/manual preservation | `TestModelList` |
| 2H | `discovery.go`: root/explicit/OpenAPI endpoint derivation | `TestInferenceEndpointDerivation` |

Run the listed exact test through `scripts/verify-go-tests.ps1` after each row;
one row is one reviewable unit.

## Task 3: Implement Protocol Adapters And Normalized Events

**Files:** provider SSE/Responses/Chat/selection owners and tests.

**Why:** generation plans require one strict stream contract across both APIs.

**Change Necessity:** transitive OpenAI SDK retries and stream semantics conflict
with the approved no-duplicate/terminal-event rules.

**Impact / Compatibility:** no production generation caller exists yet; expose
one stateless low-level interface consumed only by providersettings-owned
InferenceService. Plans 5-6 must never import or call Provider directly:

```go
type Provider interface {
    Invoke(ctx context.Context, req Request, emit func(Event) error) (Result, error)
    TestCapability(ctx context.Context, req CapabilityRequest, emit func(Event) error) (CapabilityResult, error)
}
```

`Request` owns provider operation ID, endpoint/protocol/model, structured mode,
messages, JSON Schema or single tool, max output tokens, and timeout policy. It
does not carry an assistant session ID or sequence. Provider events carry only
operation ID and operation-local sequence; Plan 5 adds assistant session/request
identity and global session sequence. Every error maps to a code declared
by `assistant-error.v1`.

**Steps:**

1. Define versioned low-level events with provider operation ID, increasing
   operation-local sequence,
   `started`, deltas, optional final usage, and exactly one terminal event.
2. Define typed sanitized provider errors and the versioned unsupported-code
   allowlist; generic HTTP 400 is not unsupported.
3. Implement Responses requests for JSON Schema and one function tool, including
   SSE event mapping and explicit finish handling.
4. Implement Chat Completions requests for JSON Schema and one function tool,
   including deltas, usage, and finish reasons.
5. Reject multiple choices, multiple tool calls, oversized cumulative streams,
   invalid tool arguments, missing terminal events, idle >30 seconds, or total
   duration >120 seconds.
6. Implement visible capability testing: prefer Responses, fall back only for
   404/405/501 or allowlisted codes, and report every attempt.
7. Return a pure capability result to `providersettings`; provider adapters keep
   no persistent cache or active-provider state.
8. Ensure actual provider calls use the protocol supplied by the settings
   snapshot and never switch or
   retry after request/response bytes.
9. Add cancellation, malformed SSE, partial response, multiple-choice/tool,
   usage-absent, auth, rate limit, and timeout tests.
10. Run provider tests under normal and race modes.

**Focused verification:**

```powershell
go test ./backend/internal/rpaassistant/provider -run 'Test(Responses|ChatCompletions|SSE|CapabilitySelection|NoRetry)' -count=1
go test -race ./backend/internal/rpaassistant/provider -count=1
```

Expected: exactly one terminal event per operation, no hidden retry, and no race.

**Task 3 execution units:**

| Unit | File/change | Exact proof |
| --- | --- | --- |
| 3A | `types.go`/`errors.go`: request/result/event/error types | `TestProviderContractTypes` |
| 3B | `sse.go`: bounded parser and terminal invariants | `TestSSEParser` |
| 3C | `responses.go`: JSON Schema request/events | `TestResponsesJSONSchema` |
| 3D | `responses.go`: single tool request/arguments | `TestResponsesToolCall` |
| 3E | `chat_completions.go`: schema/tool/usage/events | `TestChatCompletions` |
| 3F | `selection.go`: visible capability fallback | `TestCapabilitySelection` |
| 3G | `http.go`: no retry/protocol switch after bytes | `TestNoRetryAfterBytes` |
| 3H | cancellation/idle/total/size/multiple-choice matrix | `TestProviderFailureMatrix` |

Run each exact proof through `scripts/verify-go-tests.ps1`; provider adapters
remain stateless after every row.

## Task 4: Add SecretStore And Transactional Key Lifecycle

**Files:** secretstore package, `go.mod`, `go.sum`, and conformance tests.

**Why:** BYOK keys require platform-native protection and explicit degraded
states.

**Change Necessity:** current host-derived AES is not a secret store; frontend or
SQLite plaintext is prohibited.

**Impact / Compatibility:** no existing credential owner is changed.

**Steps:**

1. Run:

   ```powershell
   go get github.com/zalando/go-keyring@v0.2.6
   go mod tidy
   ```

2. Define `SecretStore` get/set/delete methods and states `unconfigured`,
   `available`, `locked`, `denied`, `unavailable`, `memory_only`, and
   `key_missing_after_restart`.
3. Use service `trace-browser/rpa-ai` and versioned default-provider account
   references; never return secret/reference values through IPC.
4. Map key-not-found to `unconfigured` when metadata has no reference and
   `key_missing_after_restart` when it does. Map known OS permission errors to
   `denied`, known locked-keychain/session errors to `locked`, unsupported or
   missing Secret Service to `unavailable`, and unknown errors to sanitized
   `unavailable`. The app exposes Retry/Open OS Settings/Re-enter, not a fake
   unlock API.
5. Implement explicit process-memory fallback only after user selection; clear
   it on shutdown/restart.
6. Add conformance tests for get/set/replace/delete, locked/denied/unavailable,
   restart, missing key, and memory-only state.
7. Add opt-in real OS tests and one three-platform matrix CI workflow. Windows runs
   Credential Manager on `windows-latest`; macOS creates/unlocks a temporary
   default keychain then restores/deletes it; Linux installs D-Bus/gnome-keyring
   and runs the test inside `dbus-run-session`. Every workflow sets
   `TRACE_RUN_OS_SECRETSTORE_TESTS=1`, verifies set/get/replace/delete, cleans the
   test credential, and uploads only sanitized test output.

Create one matrix workflow at `.github/workflows/ai-secretstore.yml` with this
complete shape; the Go conformance test must `defer` deletion of its unique test
account on every platform:

```yaml
name: AI SecretStore Conformance
on:
  workflow_dispatch:
  pull_request:
    paths:
      - 'backend/internal/rpaassistant/secretstore/**'
      - 'go.mod'
      - 'go.sum'
      - '.github/workflows/ai-secretstore.yml'
jobs:
  conformance:
    strategy:
      fail-fast: false
      matrix:
        include:
          - os: windows-latest
            platform: windows
          - os: macos-14
            platform: macos
          - os: ubuntu-latest
            platform: linux
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Prepare Linux Secret Service
        if: matrix.platform == 'linux'
        run: sudo apt-get update && sudo apt-get install -y dbus-x11 gnome-keyring
      - name: Prepare temporary macOS keychain
        if: matrix.platform == 'macos'
        id: mac_keychain
        shell: bash
        run: |
          original=$(security default-keychain -d user | tr -d '"')
          echo "original=$original" >> "$GITHUB_OUTPUT"
          security create-keychain -p trace-test "$RUNNER_TEMP/trace-ai.keychain-db"
          security default-keychain -d user -s "$RUNNER_TEMP/trace-ai.keychain-db"
          security unlock-keychain -p trace-test "$RUNNER_TEMP/trace-ai.keychain-db"
      - name: Test Windows Credential Manager
        if: matrix.platform == 'windows'
        shell: pwsh
        run: |
          $env:TRACE_RUN_OS_SECRETSTORE_TESTS='1'
          go test ./backend/internal/rpaassistant/secretstore -run '^TestOSSecretStoreConformance$' -count=1
      - name: Test macOS Keychain
        if: matrix.platform == 'macos'
        shell: bash
        run: TRACE_RUN_OS_SECRETSTORE_TESTS=1 go test ./backend/internal/rpaassistant/secretstore -run '^TestOSSecretStoreConformance$' -count=1
      - name: Test Linux Secret Service
        if: matrix.platform == 'linux'
        shell: bash
        run: |
          dbus-run-session -- bash -lc 'printf "trace-test\n" | gnome-keyring-daemon --unlock --components=secrets >/dev/null; export TRACE_RUN_OS_SECRETSTORE_TESTS=1; go test ./backend/internal/rpaassistant/secretstore -run "^TestOSSecretStoreConformance$" -count=1'
      - name: Restore macOS keychain
        if: always() && matrix.platform == 'macos'
        shell: bash
        run: |
          security default-keychain -d user -s '${{ steps.mac_keychain.outputs.original }}'
          security delete-keychain "$RUNNER_TEMP/trace-ai.keychain-db" || true
```

**Focused verification:**

```powershell
go test ./backend/internal/rpaassistant/secretstore -run 'Test(SecretStoreConformance|SecretStateMapping|MemoryOnly|Replacement)' -count=1
```

Expected: fake conformance passes locally; each dedicated CI workflow later
produces a passing `TestOSSecretStoreConformance` artifact with no secret value.

**Task 4 execution units:**

| Unit | Exact file/change | Exact proof |
| --- | --- | --- |
| 4A | `store.go`: interface/states and deterministic fake | `TestSecretStoreConformance` |
| 4B | `classify_windows.go` | `TestWindowsSecretStateMapping` |
| 4C | `classify_darwin.go` | `TestDarwinSecretStateMapping` |
| 4D | `classify_linux.go`/unsupported | `TestLinuxSecretStateMapping` |
| 4E | `keyring.go`: service/account and set/get/delete | `TestKeyringAdapter` |
| 4F | memory-only lifecycle/restart | `TestMemoryOnly` |
| 4G | matrix workflow YAML and cleanup | workflow syntax plus fake conformance |

Run each Go proof through `scripts/verify-go-tests.ps1`; validate workflow YAML
before remote dispatch. One row is one reviewable unit.

## Task 5: Create The Private Store And Settings Service

**Files:** private store/providersettings owners and tests.

**Why:** metadata, capability cache, and secret-operation recovery need a local
backend owner excluded from backups.

**Change Necessity:** global app migrations would create unrelated tables and
put data in the backed-up `app.db`.

**Impact / Compatibility:** one separate SQLite connection, no global DB schema
change.

**Steps:**

1. Open `data/local-private/rpa-assistant.db` through apppath with private
   directory/file permissions and busy timeout; do not call global `database.NewDB`.
2. Add private migrations for provider settings and secret-operation journal,
   with schema-version tests and idempotent repair.
3. Store only URL, protocol, model, exact endpoints, capability cache,
   policy/revision, key state, and versioned credential reference.
4. Implement key replacement: write new versioned secret, transactionally switch
   metadata, then delete old; compensate by deleting new on commit failure.
5. Implement deletion: transactionally disable reference, delete secret, retain
   a non-usable cleanup tombstone if deletion fails.
6. Reconcile missing/orphaned references at startup and expose typed states.
7. Preserve key when metadata saves without replacement; invalidate capabilities
   only for relevant revision changes.
8. Test every injected transaction/SecretStore failure boundary, concurrent
   saves, restart reconciliation, and no-secret serialization/logging.

`providersettings.Service` is the sole capability-cache and configuration-
revision owner. Expose:

```go
func (s *Service) Snapshot(ctx context.Context) (ProviderSnapshot, error)
func (s *Service) SaveMetadata(ctx context.Context, expectedRevision int64, input MetadataInput) (ProviderSnapshot, error)
func (s *Service) ReplaceKey(ctx context.Context, expectedRevision int64, key []byte, mode KeyMode) (ProviderSnapshot, error)
func (s *Service) DeleteKey(ctx context.Context, expectedRevision int64) (ProviderSnapshot, error)
func (s *Service) SaveCapability(ctx context.Context, expectedRevision int64, result provider.CapabilityResult) (ProviderSnapshot, error)
func (s *Service) PurgeAll(ctx context.Context) error
```

All returned snapshots contain key state and mask only, never key bytes or the
credential reference.

Expose the only inference boundary consumed by Plans 5-6:

```go
type InferenceService interface {
    Invoke(ctx context.Context, req InferenceRequest, emit func(provider.Event) error) (provider.Result, error)
    TestCapability(ctx context.Context, req InferenceCapabilityRequest, emit func(provider.Event) error) (provider.CapabilityResult, error)
}
```

For each operation, snapshot metadata/revision/endpoints/model/protocol under a
read transaction, acquire one backend-only credential lease, call the stateless
adapter, then zero the mutable key buffer and release the lease in `defer`.
Plans 5-6 never import SecretStore or receive credential bytes/references.

**Focused verification:**

```powershell
go test ./backend/internal/rpaassistant/store ./backend/internal/rpaassistant/providersettings -run 'Test(PrivateMigrations|ProviderSettings|KeyReplace|KeyDelete|CapabilityCache|Reconcile)' -count=1
```

Expected: named cases execute, injected failures compensate, and serialized
snapshots contain no secret/reference canary.

**Task 5 execution units:**

| Unit | Exact file/change | Exact proof |
| --- | --- | --- |
| 5A | `store.go`: private path/open/permissions/close | `TestPrivateStoreOpenClose` |
| 5B | `migrations.go`: settings/journal schema | `TestPrivateMigrations` |
| 5C | `provider_settings.go`: revisioned metadata | `TestProviderSettingsRevision` |
| 5D | settings-owned capability cache/invalidation | `TestCapabilityCache` |
| 5E | versioned key replacement/compensation | `TestKeyReplaceFailures` |
| 5F | key deletion/tombstone/retry | `TestKeyDeleteFailures` |
| 5G | startup missing/orphan reconciliation | `TestReconcile` |
| 5H | `inference.go`: snapshot/credential lease/zero/release | `TestInferenceServiceCredentialLease` |

Run each exact proof through `scripts/verify-go-tests.ps1`; inspect serialized
fixtures for the secret/reference canary after every row.

## Task 6: Wire Typed IPC And Application Lifecycle

**Files:** App, proto/wire/client owners and tests.

**Why:** frontend must operate settings/discovery without seeing secrets or raw
backend errors.

**Change Necessity:** Wails/raw helpers do not provide the approved typed binary
and streaming contract.

**Impact / Compatibility:** additive methods/events only.

**Steps:**

1. Add methods for settings get, metadata save, key replace/delete,
   discovery start/cancel, and capability test start/cancel.
2. Add one provider-operation event carrying the normalized versioned stream.
3. Register handlers through the existing focused proto registration pattern.
4. Map domain errors to stable codes and sanitized messages; never use generic
   raw error details for provider/secret errors.
5. Initialize private store/settings service in App startup and close/cancel in
   shutdown; keep `app.go` wiring-only.
6. Wire explicit Initialize System to one maintenance coordinator: stop accepting
   operations, cancel/wait for active provider calls, delete the OS credential,
   securely purge metadata, close SQLite handles, remove DB/WAL/SHM/private
   directory, then reopen an empty store if the app continues. Restore-reset
   never calls this coordinator. On any failure, abort initialization, report a
   typed error, and reopen/preserve the prior store where possible.
7. Implement TypeScript codecs, client methods, cancellation, and event
   filtering by request ID/sequence.
8. Add Go/TypeScript codec round-trips, handler error tests, late-event tests,
   and secret-canary serialization tests.

**Focused verification:**

```powershell
go test ./backend/internal/transport/protoipc ./backend -run 'TestRpaAssistantProvider(Codec|Handlers|SecretRedaction)' -count=1
npm run test --prefix frontend -- --run src/shared/ipc/rpaAssistant.test.ts
```

Expected: named codecs/handlers execute, stable error codes match
`assistant-error.v1`, and stored key/reference never decodes in TypeScript.

Add Windows failure-boundary tests with an open SQLite handle, active provider
operation, key-delete failure, close failure, directory-delete failure, and
reopen failure. Explicit initialization succeeds only when credential, DB/WAL/
SHM, and directory are gone or the new empty store is open.

Run `scripts/verify-go-tests.ps1 -Package ./backend -Names
TestExplicitInitializeAIMaintenanceWindows -Count 1`; expected: every injected
failure aborts safely and the success case closes/removes/reopens in order.

**Task 6 execution units:**

| Unit | Exact owner/change | Exact proof |
| --- | --- | --- |
| 6A | wire method/event constants and field numbers | `TestRpaAssistantProviderCodec` |
| 6B | Go request/response/event codecs | codec round-trip test |
| 6C | sanitized proto handlers/error mapping | `TestRpaAssistantProviderHandlers` |
| 6D | TypeScript codecs/client/event filtering | `rpaAssistant.test.ts` |
| 6E | App startup/shutdown open/close/cancel | `TestRpaAssistantProviderLifecycle` |
| 6F | explicit initialization maintenance order | Windows failure-boundary test |
| 6G | restore-reset preservation | `TestBackupRestorePreservesAIPrivate` |

Run each proof after its owner change; Task 6 does not mount UI until all rows
pass.

## Task 7: Mount The AI Settings Section

**Files:** AI settings component/API/tests and `SettingsPage.tsx` wiring.

**Why:** users need URL, Key, protocol, model, discovery, and recovery controls.

**Change Necessity:** ordinary settings are frontend-local and cannot safely own
AI credentials or native operations.

**Impact / Compatibility:** current global Save/Reset controls ignore the AI
section; section manages its own backend state.

**Steps:**

1. Render service URL, masked key state, protocol segmented control, searchable
   model selector/manual entry, Fetch Models, Test Connection, resolved endpoint
   details, and screenshot/session policy controls.
2. Support full endpoint input normalization results and manual endpoint
   overrides without displaying bearer headers or secret references.
3. Render every secret state with explicit retry, open OS settings/help, re-enter,
   memory-only, or remove action. Do not expose an unlock command because the
   SecretStore interface cannot unlock an OS vault.
4. Preserve the current key when saving metadata; require explicit key replace
   and delete commands.
5. Show discovery request sequence, warnings, capability attempts, model cache
   timestamp, cancellation, and typed failures.
6. Mount with a return-route query from Designer; do not add AI fields to
   `AppSettings` or local storage.
7. Add component tests for loading, all secret states, URL variants, discovery,
   manual model, protocol test, cancellation, and save/key separation.
8. Run focused tests and production build.

**Focused verification:**

```powershell
npm run test --prefix frontend -- --run src/modules/settings/AIProviderSettingsSection.test.tsx
npm run build --prefix frontend
```

Expected: all configured/secret/discovery/error states execute; no submitted key
remains in component state or rendered DOM after the request settles.

**Task 7 execution units:**

| Unit | Exact component state/change | Exact proof |
| --- | --- | --- |
| 7A | backend load/revision state hook | settings component load test |
| 7B | URL/protocol/resolved endpoint controls | URL variant tests |
| 7C | transient Key replace/delete/mask clearing | key separation test |
| 7D | model fetch/search/manual preservation | model state tests |
| 7E | capability test/progress/cancel/errors | capability UI tests |
| 7F | locked/denied/unavailable/memory/missing states | secret-state table test |
| 7G | return route and independent settings ownership | routing/localStorage test |
| 7H | `SettingsPage.tsx` mount and line budget | production build/numstat |

Run the named component test after each row; never submit a real provider request
from component tests.

## Task 8: Close Gate 2

1. Rerun Gate 1 contract/conformance first:

   ```powershell
   go test ./shared/rpa ./backend/internal/rpa/validator -count=1
   go test ./backend -run 'TestRpaDesignerRunnerCatalogConformance' -count=1
   npm run test --prefix frontend -- --run src/modules/browser/rpa
   ```

2. Run every Plan 2 verification command with fresh output.
3. Run real OS SecretStore conformance on Windows, macOS, and Linux.
4. Inspect backup archives and logs with private/secret canaries.
5. Confirm Plan 2 created no workflow, page context, generation, Runner, permit,
   or repair behavior.
6. Review ownership, persistence, secret transitions, cross-origin policy,
   protocol retry behavior, backup/import direction, and rollback.
7. Run `git diff --numstat` for `SettingsPage.tsx`, `app.go`, and backup owners;
   enforce wiring-only budgets recorded in TaskStartSnapshot.
8. Stop before Plan 3 if any key/reference/private row can enter frontend,
   ordinary settings, logs, exports, or backup.

## Risks And Rollback

- Some Linux hosts have no Secret Service. Memory-only mode remains visible and
  explicit; never add file encryption as a fallback.
- DNS rebinding/private HTTP requires resolved-address checks on every dial.
- A provider may expose models but not structured inference. Keep it text-only
  and disable apply-capable generation.
- Roll back settings/IPC/provider as one bundle. Preserve the ability to delete
  already-written OS credentials and private metadata after downgrade; never
  migrate them to plaintext.

## Retirement

- No previous AI provider owner exists.
- Do not retain SDK and stdlib provider paths together.
- Test fakes and mock servers stay test-only.
- ADR signal: provider boundary, private persistence, SecretStore identity,
  backup exclusion, retry/fallback policy, and restore behavior.

## Gate 2 Exit

- Plan 1 remains green.
- Backup exclusion/canaries precede and protect all private writes.
- Both protocols and URL/model discovery pass fault matrices.
- Secret lifecycle passes fake and real OS conformance.
- Existing settings and backup compatibility remain intact.
- Architecture checkpoint is `continue`; otherwise stop before Plan 3.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
