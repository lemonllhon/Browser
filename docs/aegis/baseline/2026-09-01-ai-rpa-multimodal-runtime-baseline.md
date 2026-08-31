# AI RPA Multimodal Runtime Baseline

Date: `2026-09-01`
Status: `Windows local implementation verified; external model and cross-platform evidence not run`

## Runtime Boundary

- Designer trial run and run-from-selected-node keep backend preflight, one-use permit, and Runner authority. Missing live-page state is surfaced with the explicit `连接页面` recovery action instead of a generic silent preflight failure.
- Assistant Generate and automatic repair share one request-scoped image authorization owner. `ask`, `always`, and `never` are stored settings; `always` authorizes the current bound screenshot automatically when one exists.
- Assistant Chat is a distinct, non-mutating text or multimodal path. It can run without a live browser profile and never enters patch admission, workflow apply, or Runner execution.
- Provider requests carry ordered PNG/JPEG image arrays with four-image, 2 MiB-per-image, and 8 MiB aggregate limits. The Provider layer never receives an unselected historical image.
- Upload, paste, retained attachment selection, and conversation reopen use typed binary IPC. Session/workflow ownership is immutable and validated by the backend on list, load, append, authorization, generation, and repair paths.

## Persistence And Privacy

- Private schema version 4 stores encrypted message records and attachment metadata in `data/local-private/rpa-assistant.db`; opaque ciphertext files live under the local-private attachment root.
- AES-GCM uses a dedicated `attachment-store/v1` operating-system credential key. AAD authenticates workflow ownership, attachment metadata, and message role/request/order/timestamps. Missing, expired, tampered, wrong-key, or cross-workflow reads fail closed.
- Retention-off data is memory-only. Retained data follows the configured expiry, clear-history tombstones, startup reconciliation, secure delete, and backup deny boundary.
- Reopened UI history restores attachment metadata as named placeholders without decrypting image bytes. Original bytes are decrypted only for a selected, request-authorized Provider call. Provider context includes at most 12 prior turns, 2 KiB per turn, and 12 KiB total; the current prompt is not duplicated.
- Schema versions newer than this build are refused before repair or version rewriting.

## Compatibility And Retirement

- Existing workflows, Runner contracts, admissions, provider secrets, and pre-v4 sessions remain compatible; pre-v4 sessions expose empty attachment/message collections.
- Screenshot-only IPC/type aliases remain thin adapters over the generalized image owner for one compatibility release. Remove them when repository search and packaged telemetry/tests show no old frontend consumer; no new caller may use them.
- The singular Provider image field is retired; ordered `Images` is the only Provider image contract.

## Local Verification

- `go test -count=1 ./...`: passed.
- `go vet ./backend/...`: passed.
- `go test -race -count=1 ./backend/internal/rpaassistant`: passed.
- Frontend Vitest: 61 files, 227 tests passed; existing non-failing React `act(...)` warnings remain.
- Frontend production build: passed.
- Playwright Chromium: 18 tests passed.
- Windows artifact: `build/bin/trace-browser-ai-rpa-multimodal.exe`, 124,528,128 bytes, SHA-256 `EF1C3DD7C7A3B465D4C6E50EE9B0A9837FC0DEA1483DA4F6BB021B697E169110`.
- Fresh-state packaged smoke: passed.

## Evidence Gaps

- No external paid-model quality run was authorized.
- macOS/Linux package verification and real-site acceptance were not run on this Windows host.
