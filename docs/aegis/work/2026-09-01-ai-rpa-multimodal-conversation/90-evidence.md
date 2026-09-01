# Evidence

Date: `2026-09-01`

- Backend: `go test ./...` passed, including direct manual/list selector resolution, user-pick retry idempotency, user-pick preflight without semantic `0.85` matching, catalog contracts, Designer permit/preflight, attachment persistence, authorization, Provider protocols, repair, migration, backup, and packaged-smoke helper tests.
- Static/race: `go vet ./backend/internal/rpaassistant/grounding ./backend` and `go test -race -count=1 ./backend/internal/rpaassistant/grounding` passed.
- Frontend: `npm test -- --run` passed 62 files / 231 tests, including the all-generic-picker catalog audit, empty-canvas Chat, null/empty attachment decoding, aspect-fit conversation thumbnails, and click-to-enlarge image preview. Existing React `act(...)` warnings are non-failing and pre-existing.
- Build: `npm run build` passed TypeScript and Vite production compilation.
- UI automation: `npm run test:e2e` passed 18 Chromium scenarios.
- Windows package: `build/bin/trace-browser-ai-rpa-multimodal.exe`, 124,587,008 bytes, SHA-256 `9ADCC9014C282E69B49819AEF065DD911602693145BCFB473ADCB77391BF5000`.
- Packaged runtime: `go run ./backend/cmd/rpa-assistant-packaged-smoke --app <artifact> --state-root <fresh-temp-root>` exited 0.
- Independent review: no reproducible Critical/Important findings; stale-route persistence, unauthorized attachment loading, non-mutating chat, workflow-bound AAD, and transient screenshot revocation were rechecked.
- Diff hygiene: `git diff --check` passed; only repository line-ending notices were emitted.

Not run: paid external model evaluation, real-site acceptance, macOS/Linux packaging, installation over `D:/TraceBrowser/trace-browser.exe`.
