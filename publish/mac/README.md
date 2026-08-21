# macOS Publish Plan

## Purpose

This document defines the macOS packaging plan for Trace Browser.

The goal is to turn the current codebase into a macOS build that can:

- build on a native macOS machine
- launch from `/Applications`
- keep user-writable state outside the `.app` bundle
- embed proxy kernels (xray / sing-box / mihomo) in the main process instead of bundling external binaries
- avoid breaking existing Windows and Linux packaging flows

## Current Entry Command

The macOS build script can be invoked on a real Mac with:

```bash
bash publish/mac/publish-mac.sh --arch arm64
bash publish/mac/publish-mac.sh --arch amd64
```

Both Apple Silicon (`arm64`) and Intel (`amd64` / `x86_64`) are supported. The current
Go 1.25 and Wails3 alpha.96 toolchain requires macOS 12 Monterey or newer.

## GitHub Actions Build

The macOS build workflow is available at:

- `.github/workflows/publish-macos.yml`

It can be triggered manually from GitHub Actions, or by pushing either a normal release tag or a macOS-only test tag:

```bash
git tag v0.0.87
git push origin v0.0.87

git tag mac-v0.0.87
git push origin mac-v0.0.87
```

The workflow builds native packages on matching GitHub-hosted macOS runners:

- `arm64` on `macos-15`
- `amd64` / `x86_64` on `macos-15-intel`

This matches the current `publish-mac.sh` guard that requires the host architecture to match the requested target architecture.

## Current Status

The repository already has:

- Windows packaging flow
- Linux packaging flow
- partial Darwin runtime compatibility in backend code
- `publish/mac/publish-mac.sh` packaging for native arm64 and Intel amd64 builds
- initial `publish/config.init.mac.yaml` template
- proxy kernels (xray / sing-box / mihomo) embedded in the main process — no external runtime binaries (stage 7 of the proxy-engine library migration removed the process-mode code and the runtime tooling)

The repository does not yet have:

- signing / notarization flow

The repository now includes the first macOS writable-state implementation for app bundle roots:

- when the app root is inside `.app/Contents/MacOS` or `.app/Contents/Resources`
- writable state is redirected to `~/Library/Application Support/trace-browser`
- `bin/` stays in the app bundle
- config, chrome, and data move to the user state root

## Current Implementation Note

The current initial macOS packaging scaffold intentionally places seed files under:

- `Trace Browser.app/Contents/MacOS/config.yaml`
- `Trace Browser.app/Contents/MacOS/chrome/README.md`

Since stage 7 of the proxy-engine library migration the proxy kernels (xray / sing-box / mihomo) run embedded in the main process, so no `bin/` helper binaries are bundled inside the `.app` anymore. The process-mode diagnostics tooling (`tools/runtime/*`, `publish/runtime-*.json`) has been deleted.

After the first internal build is stable, the bundle layout can be reviewed and moved toward `Contents/Resources` if needed.

## Why macOS Looks More Complex

macOS is not difficult because of Wails alone. The real complexity comes from four areas:

1. Installed `.app` bundles under `/Applications` should be treated as read-only.
2. User data must not be written inside the `.app` bundle.
3. Proxy kernels are embedded in the main process; no external `xray` / `sing-box` / `mihomo` binaries need to be bundled (stage 7 of the proxy-engine library migration).
4. Public distribution usually requires code signing and notarization, otherwise Gatekeeper may block launch.

## Recommended Scope

### Phase 1: Internal Test Build

Target:

- `darwin/arm64` and `darwin/amd64`
- output `.app` and `.dmg`
- unsigned build is acceptable for internal testing

Why:

- Apple Silicon is the mainstream macOS target now
- it keeps the first version smaller and easier to verify
- it keeps both native architectures covered by the release workflow

### Phase 2: Public Distribution Build

Target:

- signed `.app`
- notarized `.dmg`
- optional universal build

Why:

- end users expect double-click install and normal launch
- unsigned apps and embedded helper binaries are more likely to be blocked

## Recommended Runtime Layout

### App Bundle

Recommended structure inside the built app:

- `Trace Browser.app/Contents/MacOS/trace-browser`
- optional placeholder `chrome/README.md` if you want to keep behavior aligned with Linux

### User-Writable State

Recommended macOS state root:

- `~/Library/Application Support/trace-browser`

Recommended contents under the state root:

- `config.yaml`
- `proxies.yaml`
- `data/`
- `chrome/`

Rule:

- proxy kernels run embedded in the main process (no external binaries)
- config, database, browser cores, logs, and profile data stay in the user state root

## Code Changes Required

### 1. Add macOS Writable State Handling

Current Linux detached-state logic only activates on Linux:

- `backend/internal/apppath/apppath.go`

Required change:

- extend path detection so installed macOS apps also use a detached writable state root
- recommended trigger: when `GOOS=darwin` and app root is not writable, or when running from an `.app` bundle

Expected result:

- app launch from `/Applications` does not try to write config/data into the bundle

### 2. Darwin Runtime Binaries (no longer needed)

Proxy kernels are embedded in the main process since stage 7 of the migration; the former runtime manifest tooling (`tools/runtime/*`, `publish/runtime-manifest.json`, `publish/runtime-sources.json`) and `bin/<platform>/` binaries were removed. Nothing needs to be added for proxy runtimes on macOS.

### 3. Add macOS Publish Script

New file to add:

- `publish/mac/publish-mac.sh`

Recommended responsibilities:

1. verify host is macOS
2. verify target arch (`arm64` first)
3. install frontend dependencies
4. build frontend
5. run the native Wails3 build on a matching macOS host (`wails3 build`)
6. place runtime binaries into the app bundle
7. create a `.dmg` installer image
8. optionally sign and notarize when environment variables are provided

Current scaffold status:

- implemented as an unsigned internal-build script
- outputs `.app` plus `.dmg`
- requires a native macOS host
- intentionally does not attempt notarization yet

### 4. macOS Runtime Placement Logic

The app currently resolves most paths through shared runtime helpers, which is good.

Files likely involved:

- `backend/app.go`
- `backend/app_paths.go`
- `backend/app_utils.go`
- `backend/internal/browser/types.go`
- `main.go`

Goal:

- all writable files go to the user state root
- proxy kernels run embedded in the main process; no helper binaries to resolve

### 5. Signing and Notarization

This is not required for a first internal test build, but is required for a serious public release.

Needed later:

- Apple Developer certificate
- `codesign`
- `notarytool`
- entitlements if runtime behavior requires them

Typical flow:

1. sign helper binaries
2. sign the `.app`
3. zip or build dmg
4. notarize
5. staple

## Recommended Implementation Order

1. Deliver `darwin/arm64` internal test build only.
2. Add macOS detached state root.
3. Add `publish/mac/publish-mac.sh`.
4. Verify launch from `/Applications`.
5. Verify browser core placement under user state root.
6. Verify embedded proxy runtime on macOS.
7. Add signing and notarization only after the unsigned build is stable.
8. Decide whether `darwin/amd64` is worth supporting.

## Validation Checklist

The macOS work should not be considered complete until all items below are verified on a real Mac.

### Packaging

- build completes on native macOS
- output `.app` exists
- output `.dmg` exists

### First Launch

- app launches from Finder
- app launches after copying to `/Applications`
- first launch creates `~/Library/Application Support/trace-browser`
- `config.yaml` is seeded correctly
- database and `data/` are created under the user state root

### Browser Core

- manually placed browser core can be detected
- browser core path persists in config or database
- browser instance can actually start

### Proxy Runtime

- embedded xray / sing-box / mihomo proxies work (bridge starts, node traffic flows)
- no external proxy core processes appear in the process list

### Exit Behavior

- window close works
- explicit quit works
- no stuck background process remains after quit

### Regression Safety

- Windows packaging still builds
- Linux packaging still builds
- Linux detached state behavior still works

## Difficulty Assessment

### Internal Test Build

Difficulty: medium

Main blockers:

- detached writable state
- mac packaging script

### Public Release Build

Difficulty: medium-high

Main blockers:

- signing
- notarization
- quarantine / Gatekeeper behavior
- helper binary signing order

## Suggested First Deliverable

The safest first milestone is:

- macOS `arm64`
- native build on a real Mac
- unsigned `.app`
- DMG artifact for internal testing
- detached writable state under `~/Library/Application Support/trace-browser`
- embedded proxy kernels (no bundled runtimes)

Do not start with:

- universal binary
- dmg beautification
- public distribution
- Intel support

Those can come after the app is proven stable on one Mac target first.

## Files Expected To Be Added Or Updated

Likely new files:

- `publish/mac/publish-mac.sh`
- `publish/mac/README.md`

Likely updated files:

- `backend/internal/apppath/apppath.go`
- `backend/internal/apppath/apppath_test.go`
- `backend/runtime_paths.go`
- `backend/app.go`
- `main.go`

## Decision Record

Current recommendation:

- do macOS `arm64` first
- solve writable state before touching signing
- keep Windows and Linux publish flows unchanged unless shared runtime code needs extension
- treat public notarized distribution as Phase 2, not Phase 1
