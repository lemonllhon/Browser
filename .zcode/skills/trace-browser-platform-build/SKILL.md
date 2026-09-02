---
name: trace-browser-platform-build
description: Build, audit, pause, incrementally resume, clean-room rebuild, and publish source-audited Trace Browser Chromium binaries for Windows, Linux, and macOS through the private lemon-casino/CompileChromium self-hosted GitHub Actions repository, with per-runner SSH authentication for private source fetches and cross-repository Release publication to the public lemon-casino/chromium README-only source tree. Enforce native fingerprint parameter contracts, Profile consistency, host-hardware isolation, GN-aware pruning, telemetry/privacy review, SDK compatibility, runtime/binary/network evidence, SHA256 releases, persistent-workspace recovery, the private CompileChromium SSH boundary, and the TRACE_BROWSER_RELEASE_TOKEN boundary. Use for pausing or restoring interrupted builds, wholly new workspaces, Chromium upgrades, source-aligned patches, x64/arm64 cross-builds, runners and tokens, queued or failed Actions, Docker Buildx, Visual Studio, Xcode, packaging, progress monitoring, and Release publishing.
---

# Trace Browser Platform Build

## Core Workflow

Use this skill for Trace Browser platform build operations. Work from the current repository state, not memory.

1. Treat private `https://github.com/lemon-casino/CompileChromium` as the sole
   build, runner, Actions, Artifact, and progress repository; its trusted
   workflow baseline is `main`. Publish formal Releases and
   `trace-browser-*` version tags only to public
   `https://github.com/lemon-casino/chromium`. Never register a runner or
   dispatch a build in the public repository.
2. Locate the repo root and inspect `git status --short --branch`, current branch, latest commit, remotes, and relevant workflow changes. Before any write or dispatch, verify that the active remote/repository is `lemon-casino/CompileChromium` and that the workflow exists on `main`.
3. Read current repo docs before giving exact commands: `docs/chromium-fingerprint-engineering-specification.md`, `docs/trace-browser-fingerprint-build.md`, `docs/fingerprint-browser-instance-parameters.md`, `docs/trace-browser-release-repository-contract.zh-CN.md`, `docs/trace-browser-platform-runners.zh-CN.md`, `docs/trace-browser-new-machine-build-guide.zh-CN.md`, and `docs/trace-browser-current-platform-build-runbook.zh-CN.md` when present.
4. Inspect `.github/workflows/trace-browser-platform-release.yml` and helper scripts before changing build behavior.
5. Classify the task: runner setup, workflow trigger, queued job triage,
   lifecycle operation (pause, resume, or clean-room rebuild), platform compile
   failure, Release publishing, or post-build verification.
6. Load only the relevant reference file:
   - Build lifecycle selection and procedures: `references/build-lifecycle.md`
   - Windows: `references/windows.md`
   - Linux: `references/linux.md`
   - macOS: `references/macos.md`
   - GitHub Actions/Release/progress: `references/actions-release.md`
   - Private CompileChromium runner authentication: `references/private-compilechromium-auth.md`
   - Known failures and recovery: `references/troubleshooting.md`
   - Fingerprint engineering policy, acceptance levels, and patch-to-source mapping: `references/fingerprint-source-audit.md`
7. Prefer existing repo scripts over handwritten setup: `scripts/trace-browser-one-click-windows.cmd`, `scripts/trace-browser-one-click-linux.sh`, `scripts/trace-browser-one-click-macos.sh`, `.github/scripts/setup-windows-self-hosted-runner.ps1`, `.github/scripts/setup-unix-self-hosted-runner.sh`.

## Build Lifecycle Modes

Before changing Actions or a persistent workspace, select exactly one mode and
state it to the user:

- **Pause build**: stop the real platform build and its separate progress
  monitor, wait for process termination, and preserve a verifiable checkpoint.
- **Resume build**: require the same full source identity, platform,
  architecture, and workspace; rerun only safe preflight and the unfinished
  stage while preserving downloads, toolchains, `out`, `.ninja_log`, objects,
  packages, and completed evidence.
- **Clean-room rebuild**: only on an explicit request for a wholly new build;
  stop all selected-workspace processes, verify the exact architecture path,
  remove only that workspace, and download/prepare/build it from empty state.

Read `references/build-lifecycle.md` before executing any of these modes. A
clean-room initialization is a one-time transition: after source preparation or
Ninja has started, every ordinary error, cancellation, reboot, or network loss
must switch to resume mode. Never repeatedly clean a fresh build to fix errors.

When the request concerns fingerprint behavior, a patch change, pruning, Google
privacy behavior, or a new Chromium version, read
`references/fingerprint-source-audit.md` and
`docs/chromium-fingerprint-engineering-specification.md` before editing or
triggering a build. Treat the specification as the normative behavior contract
and the reference as the operational audit checklist.

## Non-Negotiable Rules

- Do not say a browser binary exists until the GitHub Release asset exists and its platform/architecture/SHA256 asset is present.
- Treat runtime evidence paths as filesystem-namespace scoped. When network
  auditing runs in a container, pass the host-visible fingerprint profile path
  explicitly to release-evidence aggregation; never reuse a container absolute
  path on the host. Keep this explicit-path contract identical on Windows,
  Linux, and macOS, with embedded network-report paths used only as a legacy
  fallback.
- The first successful platform may create a draft Release in the public
  repository before its Git tag exists. Resolve the public `main` target and
  every existing public Release tag to a full 40-character SHA, then require
  the complete tree to contain exactly one blob named `README.md`. Never use
  the private build SHA as the public Release target or treat a GitHub 404/422
  body as a commit. A Release upload failure resumes from retained private
  Actions artifacts and must not rerun platform preparation or Ninja.
- If a platform artifact upload succeeded but payload verification or Release
  upload failed, use the workflow's `publish_only=true` mode with the original
  full Trace SHA and every build toggle false. Verify branded packages,
  architecture manifests, and L3/L4 evidence as distinct asset classes; evidence
  filenames do not need the `TraceBrowser_` package prefix. This recovery must not
  reserve a self-hosted runner or enter source preparation, LLVM, or Ninja.
- If GitHub returns 404 because `workflow_dispatch` is not registered on the
  default branch, push
  `browser-publish-<original-full-40-character-SHA>-<unique-retry-id>` at the
  current audited workflow commit. The workflow must parse the original SHA,
  run only resolve/publish, and keep every platform build job skipped.
- Do not use PRs unless the user explicitly asks. For this project, user usually wants direct branch pushes, tags, and Release publication.
- All new Windows, Linux, and macOS runner registrations, workflow dispatches,
  progress monitors, build tags, source commits, and Actions artifacts target
  private `lemon-casino/CompileChromium`. Use `main` for the workflow ref and
  a full private 40-character SHA for `trace_ref`. Formal Releases and
  `trace-browser-*` tags target public `lemon-casino/chromium`; its `main`
  and Release tag trees must remain README-only. Runner registrations, secrets,
  variables, environments, artifacts, and Release state are repository-scoped
  and do not migrate automatically.
- Cross-repository publication requires `TRACE_BROWSER_RELEASE_TOKEN` stored
  in private `CompileChromium`. It needs Actions read and Contents read on the
  private repository plus Contents read/write on public `chromium`. Never
  fall back to the workflow `GITHUB_TOKEN`: it cannot write another
  repository. Keep artifact backfill bound to the private repository and every
  `gh release view/create/upload/edit` bound to the public repository.
- A public Release tag identifies the README-only public source archive, not
  the private build source. Never derive `trace_ref` with `git rev-list`
  against that public tag. Recover the full private build SHA from the original
  run, SHA-bound Artifact name, Release notes, or audit evidence. Require the
  public Release tag name to equal
  `trace-browser-<chromium_version.txt>-<revision.txt>`.
- A runner installation containing a `.runner` file for the historical repo is
  not reusable as a `CompileChromium` registration. Use a separate
  `actions-runner-compilechromium-*` installation directory or explicitly remove
  the old registration first. Preserve the platform's independent persistent
  Chromium workspace, downloads, `out`, `.ninja_log`, and completed objects.
- Do not delete persistent build directories, download caches, `out/Default`, or runner `_work` unless the user explicitly asks and the target path has been verified.
- Do not mix assets from different Chromium versions or Trace Browser revisions in one Release. Check `chromium_version.txt` and `revision.txt`.
- Treat runner registration tokens as short-lived secrets. Never write them to Markdown, source, GitHub logs, or long-lived environment files.
- One operating system builds its own OS binaries only. Linux/Docker Buildx does not produce official Windows `.exe/.zip` or macOS `.dmg`; Windows builds Windows, Linux builds Linux, and a real Mac builds macOS.
- A single OS runner can build both CPU architectures for that OS. Native architecture runs first, then cross target runs serially.
- Treat application branding as a versioned cross-platform source input. Keep one
  transparent high-resolution master plus committed, hashed PNG/ICO/ICNS outputs;
  map them to the current Chromium source's real Windows executable/tile, Linux
  package, and macOS app-bundle resources before GN. Do not replace document,
  PDF, incognito, or other semantically distinct icons. On every Chromium
  version change, enumerate the actual branding resource graph again and stop
  when a manifest target moved or disappeared instead of silently skipping it.
- An app-icon-only change is an incremental resource migration. Preserve the
  checkout, toolchains, `out/<config>`, `.ninja_log`, generated files, and object
  files; run the idempotent icon preparer, source audit, GN/dry-run gates, then
  let Ninja rebuild only resources, affected links, and platform packages. Never
  rebuild LLVM, redownload Chromium, or clean the workspace for cosmetic branding.
- Treat user-visible product branding as a cross-platform source contract:
  `TraceBrowser` is the product name, `trace-browser` is the About/version build
  modifier, `https://browser.lemon.vin/` is the product/help URL, and final
  Release packages use the `TraceBrowser_` prefix. Audit the settings About
  title, product title, build line, logo alt text, help action, website copy,
  and URL in the prepared Chromium source before Ninja. Retain the Chromium
  Authors copyright attribution. Do not globally rename the upstream platform
  repositories or their internal `ungoogled-chromium` submodule paths.
- Normalize only final files in `dist` after platform packaging. Parse the actual
  Chromium/Trace/packaging identity from the produced filename and emit
  `TraceBrowser_<version>-<trace>.<packaging>_<platform>_<arch>`; use an
  additional `installer` qualifier for the Windows installer. Generate SHA-256
  manifests after normalization and fail if a legacy package name remains.
  Never hard-code the current Chromium version, packaging revision, drive, or
  runner path in the naming logic.
- Require platform packaging work-directory outputs to use the same
  `TraceBrowser_` identity as Release packages. On Windows, configure the
  current platform `package.py` with
  `.github/scripts/configure-windows-package-branding.py` after Ninja succeeds
  and before packaging. The helper must discover the current installer and
  portable output templates, remain idempotent and version-independent, and
  stop if the platform packaging contract moved or became ambiguous. A package
  naming repair may rerun packaging, but must not rebuild Chromium or LLVM or
  clear `out` and `.ninja_log`. Treat evidence files as a distinct checksummed
  asset class; their semantic `trace-browser-*-evidence-*` names do not require
  the package prefix.
- Verify archive internals, not only the outer Release filename. A Windows
  portable ZIP must have exactly one safe top-level directory equal to its
  `TraceBrowser_...` filename stem. If compile outputs already exist, use the
  `browser-repackage-windows-<arch>-<unique-id>` tag path to run retained-output
  preflight, packaging, evidence, collection, and publication only. It must skip
  source preparation, LLVM, GN, and Ninja and stop if the workspace identity,
  architecture, or required outputs are incomplete.
- Read the expected package identity from the current `chromium_version.txt`
  and `revision.txt` during collection, normalization, and prior-run artifact
  backfill. Skip persistent packaging outputs from an older Trace revision and
  fail closed if a downloaded artifact does not match the current identity.
- Centralize package discovery, identity parsing, copying, and final naming in
  the Release asset normalizer for all three platforms. Never classify a
  package with shell patterns that assume a fixed separator after the Trace
  revision; parse the version/revision/optional packaging revision from the
  filename. Reuse duplicate source names only when their bytes match. If
  collection fails after `phase=packaged`, preserve and reuse the package files
  without rerunning platform packaging, Ninja, GN, or toolchain preparation.
- Product-name, About-copy, website-link, icon, or final-package-name changes are
  incremental branding migrations. Preserve source, toolchains, `out`,
  `.ninja_log`, generated files and objects; replay/audit the patch, run GN and
  dry-run gates, then let Ninja rebuild only affected resources, objects, links
  and packages. They are never a reason to rebuild LLVM or redownload Chromium.
- When an Actions job is `queued`, first verify matching self-hosted runner labels and online status. Re-pushing tags does not help if no matching runner can accept the job.
- After a self-hosted machine reboot or power loss, do not trust an Actions
  `in_progress` badge by itself. Correlate the machine boot time, active
  `Runner.Worker` and Ninja processes, the architecture workspace's
  `.ninja_log` mtime/size, the latest runner Worker log, and GitHub runner
  `online/busy` state. `Runner.Listener` without `Runner.Worker` or Ninja means
  the old job is not compiling. Let the stale parent run settle to failure or
  cancel it, then resume only that architecture from the same full SHA and
  retained workspace with a unique trigger.
- When diagnosing failures, inspect the exact failing job logs and local runner logs/source tree. Do not assume a previous failure still applies after workflow changes.
- Never call a fingerprint parameter implemented merely because a switch constant,
  documentation entry, or profile JSON field exists. Require a declaration,
  propagation path, native/renderer consumer, and a runtime observation for the
  claimed surface.
- Treat `.github/scripts/trace-fingerprint-parameter-contract.json` as the
  compatibility baseline for the existing parameter set. On every Chromium
  version change, audit every entry's CLI name, ownership, expected effect,
  source consumer, and runtime surface. Do not add, remove, rename, or silently
  repurpose a parameter during migration.
- Use the L0-L4 acceptance levels from the engineering specification. A parameter
  is only "implemented" at L3 after a real browser observation; a platform asset is
  only publishable at L4 after source, build graph, runtime, binary, network, and
  SHA-256 evidence is recorded.
- Distinguish three claims in every report: host behavior isolation, build-time
  module pruning, and final-binary removal. Do not describe a virtualized value as
  proof that the native module was removed, and do not describe an ungoogled
  behavior patch as proof that every telemetry module is absent.
- Never keep a stale patch just because `patch` completed with a reject, fuzz,
  ignored hunk, or a changed target file. Stop, compare the exact Chromium source
  revision, update the hunk against that source, and rerun the source audit.
- Validate Unix patches with the same GNU `patch` implementation used by the
  platform wrapper, not only `git apply`. If GNU `patch` rejects a semantically
  exact combined hunk, split it into smaller two-sided semantic hunks and dry-run
  it on the retained platform source; do not globally replace the patch engine
  or remove functionality to make one build pass.
- Validate the final ordered combination of shared and platform patch roots.
  A recovery sandbox must mirror the platform wrapper's patch command and order.
  If a platform patch is strictly superseded by a stronger shared patch, an
  adapter may remove it from the effective platform series only after exact
  target/semantic checks and an audit report; source drift must block the build.
- Patch applicability is not C++ structural validity. For shared native
  fingerprint patches, verify complete declarations and function definitions,
  ensure no implementation was inserted inside a multiline signature or body,
  and verify the real Windows, Linux, and macOS consumers before Ninja. When a
  compiler exposes a misplaced hunk, repair the shared patch and current source,
  compile only the failed object, and then resume the unchanged Ninja graph.
- On every Chromium version change, repeat the version, patch-apply, compile, and
  runtime fingerprint audit before publishing any platform asset. A successful
  package alone does not prove that the privacy parameter works.
- Do not promise bit-for-bit identical Canvas, Audio, font, or GPU output across
  operating systems. Require deterministic logical Profile values and a documented
  per-platform error model for native rendering surfaces.
- A requested full rebuild is a clean-room build only when the user explicitly
  asks for a full/latest-master rebuild or the exact source identity changed.
  Resolve the exact platform workspace, verify that it is inside the
  user-approved build root, delete that workspace, and recreate it before
  downloading or compiling. On the Windows runner this means the selected real
  directory under `E:\tb` (for example `E:\tb\wx` or `E:\tb\wa`), never an
  unverified path, junction target, runner `_work` directory, or unrelated
  cache. A normal retry, patch repair, network recovery, or new Actions run is
  always a resume build and must preserve the workspace.
- After the exact source has been downloaded and before Ninja starts, run a
  source-alignment audit. It must verify the Trace version/revision and source
  major version, every patch listed by `patches/series` exists, every patch
  target exists in the prepared source, no patch-produced
  `.rej`/`.orig`/`.failed` files remain,
  and the required declaration, propagation, and runtime-consumer anchors are
  present. A failed audit stops the build; update, isolate, or replace the
  obsolete patch against the inspected source and rerun the audit. Never hide a
  stale patch by forcing it or deleting reject files.
- Treat the actual source distribution as a hard patch boundary. Enumerate patch
  targets against the same archive or checkout used by platform preparation and
  Code Validation before triggering a runner. Chromium's official desktop lite
  archive may omit mobile-only trees such as `ios/`; a Windows/Linux/macOS patch
  must cover every supported desktop caller but must not add an unavailable
  mobile target merely to make an API migration look exhaustive. Report omitted
  platform trees explicitly and validate them only in a workflow that retrieves
  their real source distribution.
- The source audit must include the full parameter contract, not only global
  profile anchors. It must verify the parameter documentation, source checks,
  manager-only switch absence, and the runtime evidence required for each entry.
- Platform preparation and compilation are separate phases. On Windows,
  `build.py --ci` is allowed only in the prepare/audit phase; after GN and
  `ninja -n` pass, the build phase must invoke the prepared `ninja.exe` directly.
  The Windows compile step must never call `clone.py`, `gclient`, archive
  downloads, or patch application. Linux and macOS must preserve the same
  separation through their prepare-only wrappers and direct Ninja command.
- On macOS, derive the custom Rust identity only after architecture resources
  are unpacked: execute the actual packaged `rustc --version` and write
  `rust_sysroot_absolute` plus a whitespace-free, deterministic
  `rustc_version` identity derived from that output idempotently to the
  workspace's `args.gn`. Chromium 151 embeds it in a response-file cfg where a
  raw value containing spaces is parsed as multiple Rust inputs. Preserve the
  version/commit/date information so a toolchain change still invalidates Rust
  targets. Never patch `rust.gni` with a fixed nightly identity or use a stale
  source-comment hunk merely to configure the external toolchain.
- Treat the macOS packaging repository's generic archive unpack as a one-time
  empty-workspace operation. Before `build.sh -d <arch>` can call generic
  `downloads.py unpack`, compare the expected `chromium_version.txt` with
  `chrome/VERSION` and require the current source build anchors. Reuse an exact,
  complete source without unpacking it again; fail closed on a mismatched or
  partial non-empty source. Only after the main source passes that identity
  check may the exact `build/src/chromium-<current-version>` directory left by
  an interrupted duplicate extraction be removed. Preserve the real source,
  download cache, `out`, `.ninja_log`, and objects.
- On macOS, bind the completed prune/patch/domain-substitution stage to the full
  Trace SHA, platform SHA, Chromium version, architecture, and a digest of every
  shared/platform patch, pruning, flags, and domain input. Reuse an exact stage
  state. If only the recorded Trace/platform SHA changes while the semantic
  input digest is identical, refresh provenance without touching source files.
  When the semantic state is absent or changed before Ninja, restore only current patch
  targets from the checksum-verified cached Chromium baseline, replay once, and
  write the state. Never replay patches blindly on an already modified source.
- Reuse complete macOS packaged LLVM, Rust/Cargo, target Rust standard library,
  host Node, GN, and bindgen outputs. Validate their architecture-specific
  executable/library paths before skipping the stage; recover only an incomplete
  stage. A PGO, GN, source-audit, or packaging error must not unpack LLVM/Rust
  again, rebuild bindgen/GN, or remove browser Ninja state.
- A macOS patch-state migration must not let `prune_binaries.py` delete already
  prepared packaged toolchains. When the retained source has both
  `.trace-browser-ci-ready` and verified LLVM/Rust anchors, replay pruning with
  `--keep-contingent-paths`; the lite contingent set includes
  `third_party/llvm-build/` and `third_party/rust-toolchain/`. Keep full
  contingent pruning for the first preparation or an incomplete toolchain.
- In Chromium lite archives, audit optional GN targets and every conditional
  dependency as a pair. For Chromium 151 metrics metadata, both the
  `histograms_xml` declaration and dependency must require the source-root Git
  checkout gate; `generate_location_tags=true` alone must not reference a target
  omitted from a non-Git lite source. Keep this as a build-graph compatibility
  fix, not a runtime metrics-pruning claim.
- On macOS, never fabricate, copy, or symlink newer-SDK modulemaps into an older
  SDK. Chromium 151 targets macOS SDK 26.5, while Xcode 16.2/SDK 15.2 has the
  combined `DarwinFoundation.modulemap`. When `use_clang_modules=false`, gate
  the otherwise unused unified system-module target with that same feature;
  when modules are enabled on a newer SDK, preserve Chromium's native split
  `DarwinFoundation1/2/3.modulemap` path. Verify both cases structurally and
  rerun GN plus `ninja -n` without touching source downloads or Ninja outputs.
- Treat a runtime availability check as insufficient when the selected macOS
  SDK does not declare the guarded symbol. For Chromium 151
  `posix_spawn_file_actions_addchdir`, compile-probe the selected SDK before
  patch selection: preserve Chromium's standard function and macOS 26 runtime
  fallback when declared; otherwise use the SDK 15.2
  `posix_spawn_file_actions_addchdir_np` declaration, which is available since
  macOS 10.15 and remains below the build's deployment target. Validate the
  chosen declaration with a second compile probe, rebuild only the failed
  object and dependent targets, and preserve all source, toolchain, `out`,
  `.ninja_log`, and object state.
- Treat AppKit class declarations like other SDK capabilities. For Chromium 151
  `NSGlassEffectView`, compile-probe the selected SDK before patch selection and
  inspect every source use, including runtime type checks, subclass declarations,
  object construction, properties, and related window setup. Preserve all native
  Chromium paths when the selected SDK declares the class. On older SDKs resolve
  the real runtime class with `NSClassFromString(@"NSGlassEffectView")` for the
  existing `isKindOfClass:` test, and compile-time guard the complete optional
  glass-frame feature: its subclass, transparent-window setup, and
  `UpdateBackground()` path. Never invent a local class declaration, substitute
  `NSVisualEffectView`, or leave a transparent window path active without its
  background view. The guard must be idempotently removed when a newer SDK is
  selected. Compile only the exact failed `native_widget_ns_window_bridge` or
  `browser_native_widget_mac` object, then resume the retained Ninja graph.
- Keep virtual-font coverage checks on a current cross-platform Blink API. In
  Chromium 151, `FontPlatformData::FontContainsCharacter` is excluded on macOS;
  use `SimpleFontData::GlyphForCharacter` so HarfBuzz coverage matches actual
  shaping on Windows, Linux, and macOS. Never remove the coverage test merely
  to compile, because selecting a private font without the requested glyph
  reintroduces missing-glyph boxes. Compile only the failed `font_cache` object,
  then resume the preserved Ninja graph.
- Keep the macOS renderer virtual-font sandbox setup as a complete top-level
  function after `SetupCommonSandboxParameters` and before
  `SetupNetworkSandboxParameters`. Patch hunk success is not proof of valid C++:
  structurally verify that no function definition splits the multiline
  `GetContentClient()->browser()->GetLoggingFileName(...)` expression and that
  `kParamTraceFontDir` remains in the renderer function. A retained Chromium 151
  workspace with the one known malformed layout may use the idempotent targeted
  migration, which must leave already-correct files untouched and reject every
  unknown layout. Compile only `sandbox_parameters_mac.o`, then resume the same
  Ninja graph; do not replay unrelated patch targets.
- Treat DevTools esbuild as a DEPS-pinned host tool, not a target binary. Parse
  the current `third_party/devtools-frontend/src/DEPS` esbuild package and
  version structurally, resolve CIPD for the actual host OS and architecture,
  validate the native binary with `--version`, and reuse it. An x64 Linux or
  Intel Mac host keeps its x64/amd64 esbuild even while cross-building an arm64
  browser; never copy the JavaScript `node_modules/esbuild/bin/esbuild`
  launcher into the native input.
- Treat Rollup's native optional package as another source-locked host input.
  Parse the installed Rollup package version and optional dependencies together
  with the current DevTools `package-lock.json`; select by the real host OS, CPU,
  and Linux libc, verify the locked SRI, restore only the matching
  `node_modules/@rollup/rollup-*` directory, then require `rollup/dist/native.js`
  with Chromium's packaged Node. An Intel Mac uses `darwin-x64` for both x86_64
  and arm64 browser targets. Run this check during resume as well as first
  preparation. Never hard-code the current Rollup version, run an npm operation
  that replaces all `node_modules`, clear Ninja outputs, or rebuild LLVM for a
  missing Rollup host package.
- If a failed Windows preparation leaves a Rust toolchain marker without the
  actual `rustc.exe`, restore the exact checked archive from `build/download_cache`
  and invalidate the stale marker before rerunning preparation. If the archive is
  absent or its configured checksum fails, stop and report it; do not use that as
  a reason to reclone Chromium or restart a completed compile.
- Keep Chromium's browser compiler LLVM at
  `third_party/llvm-build/Release+Asserts` separate from Rust/bindgen's host LLVM
  at `third_party/rust-toolchain-intermediate/llvm-host-*`. Run platform LLVM
  recovery after checked Rust/source restoration and before bindgen, `build.py`,
  GN, or Ninja. On Windows use
  `.github/scripts/ensure-windows-llvm-toolchains.py` and record
  `trace-browser-windows-llvm-toolchains.json`; read `references/windows.md` for
  the exact outputs and stage order.
- Restore a missing browser compiler as the complete checksum-verified `[llvm]`
  package described by the current platform `downloads.ini`. Never substitute
  host LLVM, copy one executable, hard-code a package revision, download
  Chromium, compile LLVM, or clean browser outputs. A Windows host-bootstrap
  path must not call the pinned-clang downloader or replace this browser LLVM.
- For host LLVM, verify the current filtered LLVM source with
  `--require-existing`. When `CMakeCache.txt` or `build.ninja` is missing but
  either the original host build root or install root exists, regenerate only
  the same graph with `--preserve-build --configure-only`. Run that graph's
  `install` target only if required install outputs are actually missing. Do not
  modify `.ninja_log`, `.ninja_deps`, `CMakeFiles`, existing objects, or output
  roots. If both recovery roots are absent, stop instead of starting a clean host
  LLVM build.
- For a same-host cross-architecture build, discover compatible sibling
  workspaces before rebuilding host dependencies. Reuse host LLVM source and
  install plus host Rust/bindgen only when the full Chromium commit, Trace
  revision, compiler revision, and required outputs match exactly. Record the
  donor, target, identity, and links. Keep target `args.gn`, `build.ninja`,
  `.ninja_log`, objects, and packages isolated. A complete host install does not
  require its old CMake/Ninja intermediate graph; a partial target path is a hard
  stop and must never be hidden by a junction.
- Run Windows host recovery in the current `vcvars64.bat` environment with
  paths discovered from that machine. Keep MSVC/EH/RTTI/PCH compatibility behind
  `--trace-rust-host-bootstrap`; ordinary Windows clang and Linux/macOS retain
  upstream behavior. Missing standard headers or libraries is an environment
  repair, not permission to change SDK headers, hard-code SDK/toolset paths, or
  rebuild Chromium.
- Treat Chromium's restricted AppContainer ACL target as a sandbox requirement,
  not an optional build stamp. The Windows one-click setup must configure and
  verify inheritable read/execute access for SID `S-1-15-2-2` on the dynamic
  build root or each existing architecture output, and the workflow must verify
  `out/Default` before Ninja. On `Access is denied`, preserve `.ninja_log` and
  objects, repair only the ACL, validate `acls.stamp`, and resume the same graph.
  Never skip `set_appcontainer_acls.py`, hard-code a machine-specific workspace,
  or clean output to hide a permissions error.
- Never invoke the full Rust preparation entry merely because `bindgen.exe` is
  missing. If checked `rustc.exe` and host LLVM outputs exist, run only
  `tools/rust/build_bindgen.py --skip-checkout --skip-test --preserve-build`.
  An ownership error stops in place; it must not rename or reclone a checkout.
- A missing Windows `third_party/node/win/node.exe` after source preparation is
  a host dependency recovery, not a Chromium, LLVM, or Rust rebuild. Parse the
  current Chromium `DEPS` entry for its bucket, object name, size, and SHA-256;
  restore the exact binary from the persistent workspace download cache first,
  and only then use a resumable download of that exact DEPS object. Verify size
  and SHA-256 before running the DevTools Rollup sync. Never hard-code a Node
  version, workspace drive, runner directory, or object hash.
- If the Chromium tree was reset to its upstream HEAD while the same source
  identity's `out/Default`, objects, and `.ninja_log` remain, perform an explicit
  in-place patch replay. Parse every current Trace and platform patch section,
  classify it with forward and reverse dry-runs, rerun version-aware pruning and
  domain substitution, then rerun the full parameter/source audit. Preserve all
  build outputs. A fingerprint patch section that is neither applicable nor
  already present is a hard stop; never repair this with a growing fixed list of
  filenames. Record the classification in `trace-browser-patch-replay.json`.
  Treat the current complete source audit as authoritative: when it passes,
  commit-SHA changes, stale reports, and force flags must not replay patches or
  refresh source timestamps. Replay is allowed only after the current audit
  proves the source is misaligned.
- When a Unix platform uses a checked Chromium lite archive without per-file Git
  history and patch application stops partway, never overlay the series again on
  the mixed tree. Parse every target from the current Trace and platform series,
  stream the exact cached archive, verify its recorded SHA-256, and stage only
  those targets. Apply the complete ordered series with zero fuzz to a temporary
  copy first; only after that passes may the staged originals replace the mixed
  targets and the corresponding reject/backup artifacts be removed. Then reapply
  the series to the real preparation and rerun source/GN audits. Preserve the
  rest of the source tree, download cache, toolchains, `out`, `.ninja_log`, and
  objects. Do not re-extract the full archive or maintain a fixed list of files
  from previous failures. Cache the verified target-only baseline by archive
  SHA-256 and target-set digest so another stale patch discovered in the same
  series can be repaired and revalidated without rescanning the large archive.
- Replaying pruning also requires replaying the platform's verified post-prune
  generated inputs before GN. For Windows, parse the current Chromium `DEPS` AST
  and execute only unconditional actions that invoke its own `lastchange.py`;
  this regenerates LASTCHANGE, GPU lists, Skia, and Dawn inputs from the current
  nested repositories instead of hard-coding values. Execute the original
  `src/...` arguments from the checkout root; never replace header outputs with
  absolute Windows paths because drive colons create invalid include guards.
  Validate every generated guard and requested macro before Ninja. Resolve PGO from the final
  `args.gn` target/phase and current `*.pgo.txt`; preserve and resume an existing
  `*.profdata_.gztmp`, validate the compressed object's length and MD5, and
  atomically install the decompressed profile. Do not disable PGO to bypass a
  missing profile.
- Restore a missing Windows Ninja executable and windows-rs import libraries
  only from archives whose version, filename, output path, and digest come from
  the current platform `downloads.ini`. Cross-check Ninja against the current
  Chromium `DEPS`, and restore the complete `[rust-windows-create]` package for
  aarch64/i686/x86_64 rather than copying the first missing `.lib`. A missing or
  mismatched cache is a pre-Ninja stop, not permission to redownload Chromium or
  rebuild LLVM.

## Hard Requirement: Continuous Incremental Build

This is the default recovery contract for every platform and architecture:

- Never restart a compile from zero after a compiler, linker, packaging, network,
  runner, or progress-monitor failure. Preserve the exact workspace, prepared
  Chromium checkout, depot_tools, downloaded archives, extracted toolchains,
  `out/<config>`, `build.ninja`, `.ninja_log`, object files, generated files,
  patch-audit report, and partial downloads.
- After diagnosing the exact failure, fix only the smallest responsible source,
  patch, workflow, environment, or dependency. Re-run the same build command in
  the same workspace. Ninja must decide what is stale and rebuild only affected
  targets; never run `ninja -t clean`, delete `out`, delete object files, or
  recreate the platform workspace as part of an ordinary recovery.
- A source patch change invalidates only the targets that depend on the changed
  files. Regenerate GN files if required, keep unrelated outputs, then resume
  Ninja. A patch audit failure is repaired in place and must not trigger a new
  Chromium clone.
- Download each exact Chromium source revision and dependency archive once per
  persistent platform/architecture workspace. Before downloading, check the
  source identity marker and completed archive/checksum. If they match, reuse
  them. If an archive is incomplete, resume it with a range request; do not
  delete it and start over. A failed `gclient sync`, depot_tools fetch, Rust/Go
  toolchain download, or submodule operation must resume from its partial state.
- Keep patch application idempotent. Record whether each patch was applied and
  inspect the real source before applying it again. Do not force a reverse patch,
  delete `.rej` files to make the run look clean, or unpack a fresh source tree
  merely to avoid checking patch state.
- Treat binary pruning as version-aware source preparation. `prune_binaries.py`
  records the files actually removed from the current checkout, tolerates list
  entries already absent from a newer Chromium revision, and audits the final
  patched `BUILD.gn`/`.gni` graph for removed compiled inputs before GN/Ninja.
  When a Git checkout still has the source object, restore a conflicting input
  locally and remove it from the current manifest; do not download Chromium
  again. Stop only when the local source object is unavailable.
  Never repair a version mismatch by adding or deleting one hard-coded filename
  after a failed build; inspect the current source graph and update the patch or
  list based on that evidence. The same audit must run on Windows, Linux, and
  macOS.
- Before any in-place patch replay, derive the complete target set from the
  current Trace and platform patch series and intersect it with that platform's
  pruning manifest. Remove every intersection entry from the effective manifest,
  record it as `protected_pruning_targets`, and make patch replay plus the later
  platform preparation stage reuse that same effective manifest. Recompute this
  for every Chromium/patch revision; never maintain fixed filename exceptions.
  Preserve the source checkout, `out`, objects, LLVM, and `.ninja_log` while doing
  this.
- Run the current source audit and patch replay whenever a complete Chromium
  checkout exists, including a first architecture preparation interrupted before
  `build.ninja` was generated. For a modification input removed by an earlier
  pruning pass, derive the target from the patch sections and restore only that
  file from the same local Chromium HEAD when the Git object exists. Never use a
  fixed filename exception, repository-wide restore, or source redownload.
- Never run a repository-wide `git restore` before incremental patch replay.
  Classify current patch sections in series order with forward and reverse dry-runs:
  preserve already-applied sections and their timestamps, apply only missing
  sections, and stop an unclassifiable changed section for a source-aligned
  follow-up migration patch. A one-file repair must not make all historical patch
  targets stale or restart the existing Ninja graph.
- Prune product components through GN feature flags and target dependencies first.
  Use `pruning.list` primarily for tests, fuzz corpora, heavy assets, and unused
  resources. Do not delete Bluetooth, USB, HID, MIDI, sensor, or telemetry C++
  sources until the current GN graph, product consumers, runtime behavior, and
  final binary have all been audited.
- When a privacy or online-service feature is disabled, scan every touched source
  target for all remaining feature symbols, constructor preconditions, and helper
  assertions before Ninja. Preserve pure mapping/parsing helpers that still have
  consumers, but remove their dependency on the disabled feature consistently.
  Never re-add a disabled feature header or link dependency merely to compile.
  Enforce this in the shared source audit for Windows, Linux, and macOS, compile
  only the failed object after repair, then resume the unchanged Ninja graph.
- When a buildflag compiles a service API out of an interface, gate the complete
  consumer implementation, exported capability or initial state, service-only
  includes, GN dependencies, and direct tests with that same buildflag. The
  disabled branch must not advertise an unusable capability; the enabled branch
  must preserve Chromium's native behavior. Enforce the relationship in the
  structural source audit instead of adding a fixed return around the first
  compiler error. Compile only affected product objects, run the full release
  dry-run graph, and resume the preserved Ninja state on every platform.
- Treat a group of final-link undefined symbols from a pruned service as one
  incomplete capability boundary, not as independent stubs. Derive the exact
  implementation condition from the current GN graph and gate factories,
  observers, service-only Pref registration/reads/writes, UI or SSL helpers,
  enterprise clients, and lifecycle callers with that condition. Preserve the
  upstream branch whenever the capability is compiled; the disabled branch must
  be side-effect-free and must not touch unregistered Prefs. For removed
  migrations, advance directly to the post-migration lifecycle callback. Run the
  `disabled-service-consumer-boundaries` audit, compile only affected objects,
  relink the main binary once, then resume the existing graph. Never re-link a
  removed telemetry implementation, rebuild LLVM, clean `out`, or redownload
  Chromium to resolve this class of failure.
- Run release runtime/network evidence with the same host-GPU isolation contract
  on Windows, Linux, and macOS: explicitly select ANGLE and WebGPU SwiftShader and
  enable only Chromium's bundled SwiftShader execution path when headless audit
  requires it. This is not permission to add `--enable-unsafe-webgpu`; WebGPU
  must stay at the normal Dawn/WGSL safety level. Do not use `--disable-gpu`,
  because WebGL and Canvas remain required runtime evidence. A timeout must kill
  only that audit browser's complete process tree, preserve the finished build,
  and report timeout, exit, empty-DOM, and remote-connection reasons separately.
  Drain DOM and stderr while the process runs (prefer temporary files), and batch
  connection queries for the whole process tree; never let a full stdout pipe or
  one observer subprocess per PID create a false runtime timeout.
  The release audit must launch a deterministic non-production acceptance Profile
  for the artifact's explicit target OS and architecture, write its Profile JSON,
  and cross-check `hostGpuRead=false`, SwiftShader execution, fake capture, and
  synthetic camera/microphone/speaker counts against the observed DOM. Require a
  final completion sentinel after every asynchronous probe. Use the built
  same-version, same-architecture ChromeDriver over a loopback-only WebDriver
  endpoint, poll that sentinel in real time, and fetch page source only after it
  is true. Do not use `--virtual-time-budget` or `--dump-dom`: virtual time can
  outrun native WebGPU and Audio callbacks and create a false timeout. Bypass
  inherited proxies for the local WebDriver channel while continuing to observe
  the driver and its complete browser process tree. A default Chromium launch
  with no fingerprint parameters is not L3 evidence.
  On Chromium 151, explicit SwiftShader WebGPU selection must be enabled in the
  current GPU preference layer at the normal Dawn/WGSL safety level. The central
  Profile and release audit must not derive `--enable-unsafe-webgpu`; that switch
  triggers Chromium's unsupported-flag warning and weakens the intended safety
  boundary. Keep this source behavior internal; do not change the 42 user
  parameter names or count.
  For an explicitly selected bundled SwiftShader adapter, enable WebGPU in
  `ParseGpuPreferences`, ignore only `WebGPUBlocklistReason::CPUAdapter`, and on
  Windows do not attach ANGLE's host D3D LUID to Dawn's Vulkan CPU-adapter
  request. Preserve the upstream LUID constraint for every hardware-backed
  Windows adapter and keep the bypass inside `BUILDFLAG(IS_WIN)` so Linux and
  macOS behavior is unchanged. At Blink's `GPUAdapterInfo` boundary, replace
  standard vendor, architecture, device, description, and fallback fields from
  the central Profile. Do not enable developer features merely to expose driver,
  backend, native API versions, or memory heaps.
- Derive the synthetic GPU catalog identity from the actual Chromium major. The
  runtime uses `version_info::GetMajorVersionNumber()` and repository validation
  independently reads `chromium_version.txt`; a hard-coded old major or mismatch
  is a pre-build failure. Keep the public catalog filename stable when useful for
  clients, but store a version template/source instead of copying a fixed major
  into every GPU record.
- Treat unlimited fingerprint generation as no product limit on high-entropy
  seed inputs and managed instances over finite, audited,
  platform/architecture-valid GPU tuples plus hardware, screen, font, media,
  timezone, and deterministic noise choices. Finite hashes can collide, so test
  stable repeatability and multi-seed diversity, require instance management to
  detect duplicate profile digests, and never promise mathematical uniqueness.
  Never synthesize arbitrary GPU model names, PCI IDs, drivers, extensions, or
  limits. Do not overwrite internal `gpu::GPUInfo` PCI IDs merely to spoof
  JavaScript: those values affect driver workarounds, blocklists, sandboxing,
  and backend selection.
- Treat the private font bundle as a verified cross-platform build dependency.
  For every new full Trace commit SHA, resolve the official Maple Font
  `releases/latest`, accept exactly the stable `MapleMono-CN.zip`, verify its
  official SHA-256, extract only Regular/Bold/Italic/BoldItalic plus the OFL
  license, and record per-file hashes in `maple-font-lock.json`. The same Trace
  SHA and Chromium version must reuse that lock and the platform's persistent
  resumable cache;
  never roll the font release in the middle of an incremental recovery.
- Maple Mono CN is the private first choice for every non-PUA character it
  actually contains, not only Chinese and not a fixed country/language list.
  On Chromium 151, verify the Blink fallback calls the cross-platform
  `SimpleFontData::GlyphForCharacter` coverage check before script-specific
  Noto/Lohit/emoji/symbol fallbacks. Do not use the platform-limited
  `FontPlatformData::FontContainsCharacter` API in shared code. Preserve the
  PUA fail-closed guard so a global Maple/Nerd mapping cannot replace a site's
  private icon semantics. Missing glyphs may use only audited private fonts,
  never host fonts in strict mode.
- Make GPU isolation a runtime equality gate. WebGL1 and WebGL2 masked values,
  unmasked vendor/renderer, GL/GLSL versions, limits, extensions, and precision,
  plus every exposed WebGPU adapter field, must match the central Profile and the
  realizable software-backend envelope. A hardware template that exposes
  SwiftShader, llvmpipe, Microsoft Basic Render Driver, or a host-derived value
  blocks Release. Record `executionGpu=swiftshader` separately and never claim
  that string virtualization prevents performance/timing detection of a software
  backend.
  Parse configured extension catalogs into individual names, intersect them with
  the current ANGLE context's actual supported set, preserve native
  `getExtension()` enablement, and retain extension-specific pname guards such as
  anisotropy. L3 must call `getExtension(name)` for every advertised extension
  and reject a comma-packed entry, a `null` activation, a duplicate, or any
  Profile/runtime mismatch. Compare every common and WebGL2-only limit, the exact
  WebGL1/2 version strings, and all six low/medium/high float/int shader precision
  records; never advertise a value above the isolated execution backend merely to
  resemble a physical GPU.
- Treat removal of a preference or callback as one API migration: update the type
  alias, declarations, definitions, members, initializer lists, every constructor
  caller, unit tests, friend-test declarations, and platform entry points in the
  same patch. Delete helpers with no consumers instead of replacing them with a
  fixed return. Scan the whole target set for stale symbols, compile the product
  object plus direct test objects, run the full dry-run graph, then resume.
- When a disabled feature removes Pref registration, never restore a stale
  `pref_names.h` include merely to compile a remaining read or write. If stable
  production callers still require the recording API shape, retain an explicit
  side-effect-free compatibility implementation; otherwise delete the unused
  helper. Audit the disabled entry point, registration, profile/account writes,
  tests, and callers together before resuming the same Ninja graph.
- Audit unregistered Prefs with a namespace-qualified, source-wide production
  consumer scan instead of a growing fixed filename list. Distinguish test
  sources and unrelated same-named constants. For a disabled online service,
  close the factory dependencies, public getter, instance creation, Pref
  registration, UI entry point, and direct tests as one migration. Compile the
  affected product objects before resuming the preserved cross-platform graph.
- Migrate UI-removal switches by the current Chromium component ownership, not
  by an old hunk location. When horizontal and vertical layouts share a
  container, gate only the removed child and its Pref observers, Action,
  Bubble host, animation, accessibility, and null-state consumers; preserve
  sibling controls used by the other layout. Add a structural audit that
  rejects obsolete expression injections, compile only the affected shared and
  layout objects, run the release dry-run, and resume the preserved graph.
- When Chromium exposes one UI through Views and WebUI implementations, place
  the command-line policy in their current shared interface and audit every
  frontend consumer. Do not inject value handling into one frontend's local
  scope. For Chromium 151, `--show-avatar-button` must interpret `always`,
  `incognito-and-guest`, and `never` in
  `AvatarToolbarButtonInterface::CanShowForProfile()` while preserving the
  upstream default, and both Native and WebUI toolbars must consume it. Compile
  only the shared-interface and failed frontend objects before resuming Ninja.
- For Google privacy work, separate source behavior disablement from module
  removal. Check Crashpad/Breakpad, Metrics, Variations, Field Trial, GCM, Gaia,
  Domain Reliability, Network Time Tracker, Safe Browsing reporting, and WebRTC
  upload paths in source, binary strings/symbols, and runtime network traces.
- A canceled or interrupted Actions job must be resumed with the same full
  Trace commit SHA, platform/architecture, persistent workspace, and download
  cache. Before canceling, distinguish the observation-only progress workflow
  from its parent platform build: canceling the monitor does not stop Ninja.
  Cancel the parent build when the user asks to pause, then confirm both runs
  have reached `cancelled` and no compiler/linker/Ninja process remains.
- Record the last progress JSON and `.ninja_log` size/time when pausing. Resume
  with a unique recovery dispatch/tag that resolves to the same full SHA and
  selects only the interrupted architecture. The source/audit preflight may
  rerun, but it must not download Chromium, rebuild LLVM, reapply valid patches,
  or replace `out/Default`; real Ninja must use the retained graph and objects.
  Do not create a tag that changes source identity or starts a clean checkout
  unless the user explicitly requests a new source build.
- Only the user may authorize the exceptional clean-room path. Before taking
  it, state exactly which workspace and caches will be removed and why. If a
  workflow cannot preserve these states, fix the workflow first rather than
  claiming that the build is resumable.

## Multi-Platform Adaptation Requirements

Every code, patch, workflow, script, or documentation change must receive a
Windows/Linux/macOS and x64/arm64 impact classification before it is considered
ready. This is a cross-platform safety review, not a claim that every platform
has already compiled. The selected platform is the only platform that may enter
the real compile until its own adapter has been inspected and validated.

Treat the proven Windows lifecycle as the behavioral reference contract for
macOS and Linux: exact identity locks,
prepare/audit separation, GN and dry-run gates, direct Ninja, persistent
architecture workspaces, stage-specific recovery, and L3/L4 release evidence
must have equivalent outcomes. Port the contract to each platform's real tools
and source layout; never copy Windows paths, PowerShell, ACL rules, binaries, or
target outputs into Unix workflows. Implement and validate the selected
platform now; defer unselected platform-specific mechanics until that platform
is built against its exact current source.

For macOS, persist the concrete phase as `source-prepared`, `prepared`, `built`,
or `packaged`; for the portable Linux adapter, persist `prepared`, `built`, or
`packaged`. A prepared graph may legitimately have no `.ninja_log` before the
first real Ninja command; built and packaged states must have one. Resume from
the recorded phase: a packaging or release-evidence failure must not rerun the
browser compile, while a configuration failure before source preparation must
not be misreported as a compilation restart.

### Platform execution order and reference implementation

The shared contract is implemented once, while platform adapters are completed
when that platform is actually run:

1. Use Windows as the current reference implementation. Land and verify its
   source audit, dynamic pruning, prepare/compile boundary, persistent Ninja
   state, host-toolchain recovery, native-first ordering, and evidence records
   before triggering another Windows browser build.
2. Do not preemptively copy Windows paths, MSVC flags, SDK workarounds, batch
   commands, or packaging assumptions into Linux or macOS. Those platforms must
   be inspected when selected, using their real packaging scripts, compiler,
   SDK, container, and architecture.
3. When Linux or macOS is selected, first implement the same phase boundaries:
   prepare-only, source/patch/pruning audit, workspace-state check, GN,
   `ninja -n`, real Ninja, runtime evidence, binary/network audit, and package.
   Then add only platform-guarded or compile-probed adapter logic needed by that
   platform.
4. After a platform passes its complete gates, record its proven details in the
   shared documentation and skill. Until then, label it as “rule defined,
   platform not yet verified”; never infer platform success from Windows.

The non-negotiable shared rules are: same source identity and parameter
contract, no ordinary clean-up, no source re-download after preparation,
resume from the existing Ninja graph, separate architecture workspaces, and
L4 evidence before Release. Paths, shells, compiler flags, SDK workarounds,
signing, and packaging remain platform-specific until verified.

### Current Chromium 151 execution state

For the current `151.0.7922.108` work, treat the stages as follows:

- **A/B: source identity, parameter contract, dynamic pruning, patch audit, GN
  and `ninja -n`:** established as the Windows workspace baseline.
- **C: Windows reference adapter:** local pre-Ninja gates passed in the retained
  Chromium 151 workspace. In-place patch replay, host LLVM/Rust reuse,
  browser LLVM checked-cache restoration, configure-only host recovery,
  lastchange/PGO/Ninja/windows-rs recovery, audit-authoritative no-replay,
  `gn gen`, and `ninja -n` for chrome, chromedriver, and mini_installer are
  proven. Actions compile continuation and L3/L4 evidence remain separate from
  this preparation proof; this is not a published-build claim.
- **D/E: Linux and macOS adapters:** rules defined, platform execution pending.
  Do not claim either platform is build-verified from the Windows result.
- **Release evidence:** not complete until the selected platform and both of its
  architecture outputs pass runtime, binary, network, and SHA-256 gates.

Do not convert a pending stage into a successful stage because preparation
returned zero or because a package was produced. Record the exact stage and
evidence file that passed.

- Classify each change as shared Chromium code, platform-specific Chromium code, packaging repo logic, runner setup, workflow orchestration, progress monitoring, or docs. Shared changes require a broader platform impact check.
- Keep platform-specific APIs behind the narrowest correct guards, such as Chromium `BUILDFLAG(IS_WIN)`, `BUILDFLAG(IS_LINUX)`, `BUILDFLAG(IS_MAC)`, SDK feature macros, or compile probes. Do not replace a valid constant/API globally when only one SDK or platform is missing it.
- For SDK or header mismatches, preserve native behavior on SDKs that already provide the symbol. Add fallback declarations or alternate paths only when the current SDK lacks them, and prefer official vendor documentation or installed headers as evidence.
- Treat x64 and arm64 as separate target outputs with separate build directories,
  GN/Ninja state, artifacts, and verification. Native architecture should run
  first, then the cross target for the same OS. Identity-verified immutable host
  toolchains and checksum caches may be reused; target outputs and package assets
  may not be mixed.
- Do not assume Linux shell behavior works on Windows or macOS. Use the existing per-OS workflow steps and one-click scripts, and keep PowerShell, Bash, path separators, executable names, permissions, and environment variables platform-correct.
- macOS system Bash 3.2 treats expansion of an empty array as an unbound
  variable under `set -u`. Build optional workflow arguments by starting with a
  non-empty full command array and appending flags conditionally; apply the same
  pattern to shared Linux/macOS lifecycle commands.
- Do not use Docker Buildx as a replacement for real Windows or macOS browser packaging. Buildx can help with Linux/container tooling only; official `.exe/.zip` and `.dmg` outputs need their own OS runners.
- When editing patch files, validate apply order against the real platform Chromium source when possible. If a hunk touches shared files, make sure the context is stable enough for all selected OS builds.
- Generate every patch against the exact source state that exists after all
  earlier entries in `patches/series`, never directly against upstream or the
  final fully patched tree. Validate the complete ordered series against a
  clean source tree before triggering a platform build. An isolated patch
  check is supplementary only. When rebuilding a patch from a persistent
  source tree, reconstruct the ordered pre-patch baseline in a temporary copy,
  regenerate the diff with stable context, and prove that applying it produces
  the already audited source; never fix a sequence failure by guessing hunk
  line numbers.
- When editing workflow matrices or dispatch inputs, keep the native-first plus cross-architecture ordering intact, keep required self-hosted labels correct, and avoid triggering successful platforms again unless explicitly needed.
- When a fix is intentionally platform-limited, say so in the final answer and identify why the other platforms are unaffected.
- For shared fingerprint code, validate Windows, Linux, macOS, x64, and arm64
  source consumers. For a platform-specific API, keep the guard and document the
  untested or intentionally unaffected targets.
- The same parameter contract is used on Windows, Linux, and macOS. A source
  check that passes on one platform does not waive the audit for another; a
  platform-specific exception must be represented by guarded source checks and
  an explicit runtime status.
- Run the same acceptance matrix for Native and Cross targets. A Windows x64
  compile does not validate Windows arm64, and a macOS SDK compatibility fix must
  preserve the native path on SDKs that already provide the symbol.

When the current task is Windows-only, complete the Windows adapter and its
tests first. Keep Linux/macOS as pending adapters with explicit checks to be
implemented on entry; do not block the Windows source patch with speculative
changes for an unselected platform, and do not call the Windows adapter
cross-platform proof.

## Chromium 151 Mandatory Pre-Ninja Gate

For the current baseline (`151.0.7922.108`, Trace revision `2`), every selected
OS and architecture must execute the same five gates before a real compile:

1. `trace-browser-prune-audit.py` compares `pruning.list` with the current Git
   tree, classifies present/removed/new-source-absent/unprovable entries, and
   fails if a removed compiled input is still named by `BUILD.gn`, `.gni`, or
   `.gn`.
2. `verify-trace-browser-patch-audit.py` parses the actual `patches/series`
   target set and checks the fixed 42-parameter contract's semantic source
   checks. Do not add a fixed filename after a failure; update the contract or
   patch only after inspecting the exact current source and consumer graph.
3. `trace-browser-workspace-state.py` records Trace SHA, Chromium source SHA,
   platform packaging SHA, patch digest, version, revision, architecture,
   target CPU, GN graph, and `.ninja_log`. If an existing state differs in any
   stable identity field, stop and preserve the workspace. A Trace SHA,
   revision, or patchset-digest change on the same Chromium source SHA/version,
   platform, architecture, and target CPU is a patch migration, not permission
   to clean the workspace. Never overwrite state during an ordinary retry.
   During an approved patch migration, write a candidate
   state under the build output and pass that candidate to the remaining gates;
   replace the persistent state only after `gn gen` and `ninja -n` pass.
4. After any patch migration, rerun the platform's current source-defined
   generation hooks and verified post-prune archive restoration. The recovery
   must be source/manifest driven and must not alter PGO policy, target CPU,
   platform SDK behavior, or existing Ninja outputs.
   If Ninja has already produced objects, snapshot every dynamically parsed
   patch target's content hash and nanosecond mtime before a full source replay.
   After pruning, ordered patch application, and domain substitution, restore
   the original mtime only when the final content hash is identical; leave truly
   changed inputs newer. Keep an interrupted snapshot under `out/Default` and
   reuse it on the next attempt. A patch migration may update only the retained
   Trace metadata checkout; it must not replace the platform workspace or
   Chromium source. Before real Ninja, use `ninja -n -d explain` to reject an
   accidental broad rebuild caused only by replayed mtimes.
5. `trace-browser-pre-ninja-audit.py` runs the source audit, `gn gen`, and
   `ninja -n` for
   the actual targets. Missing GN inputs, unresolved dependencies, stale
   `.rej/.orig/.failed` files, or an incomplete graph stop before compilation.
   A packaged Rust/Cargo `Cargo.toml.orig` is allowed only under an exact known
   generated vendor/toolchain root and only when a sibling `Cargo.toml` exists;
   every other `.orig`, plus all `.rej` and `.failed` files, remains fatal.
   Tool lookup failures and timeouts must become structured audit failures, not
   uncaught tracebacks.
6. After Ninja succeeds, run `tools/trace-browser-network-audit.py`,
   `tools/trace-browser-release-evidence.py`, and the target-architecture audit
   before packaging assets can enter a Release.

Platform preparation must stop before Ninja: Windows uses `build.py --ci` with
`TRACE_BROWSER_PATCH_AUDIT_ONLY=1`; Linux runs prepare-only, the complete
pre-Ninja audit (`gn gen` and `ninja -n` included), and real Ninja inside the
same Docker build image; macOS uses `patch-macos-build-resume.sh` plus
`TRACE_BROWSER_PREPARE_ONLY=1`. Once a source tree exists, every platform must
run `prepare-trace-maple-font.py` before the complete source audit and
`ninja -n`. On Windows incremental patch migration, run it before
`replay-windows-source-patches.py` because replay itself invokes that audit;
run it again after initial source preparation as an idempotent install/reuse
check. A normal retry must reuse `out/Default`,
`build.ninja`, `.ninja_log`, objects, generated files, and download caches. The
macOS wrapper must not run its upstream unconditional `rm -rf out`; the Linux
workflow must not call a packaging script that cleans `out` during an ordinary
retry. A missing state file may be initialized only after the source and graph
gates pass; a Chromium source/version/platform/architecture/target-CPU mismatch
is a hard stop. A Trace SHA or patch digest change on the same Chromium source may
use the explicit patch-migration path: update only the Trace submodule, preserve
`out/Default`, run the full source/pruning/GN/`ninja -n` gates, and overwrite the
state file only after those gates pass. Never treat patch migration as permission
to delete output or re-download Chromium.

The Linux adapter must run Docker `prepare-only` only for a fresh architecture
or an explicit source-patch migration. Bind patch/domain completion to
`.trace-browser-linux-source-patch-state.json`. On migration, recover only the
current patch targets from the exact cached Chromium lite archive, preserve
byte-identical input mtimes, reuse complete host LLVM/Rust/GN, and avoid touching
unchanged `args.gn`. Keep x64 and arm64 source/output workspaces separate while
sharing only verified immutable downloads. Share them through an explicit
Docker bind mount at `/repo/build/download_cache`, never through a host-absolute
symlink that is unresolved inside the container.

Run Linux native runtime/profile/network evidence inside the same
`chromium-builder` image as preparation and Ninja. A minimal Debian host may not
have the browser's NSS/GTK/GBM/audio runtime libraries even when the linked
outputs are valid. Give the audit container adequate `/dev/shm`; when `ss` and
`lsof` are absent, require the audit tool's `/proc/net/tcp*` plus per-process
socket-inode observer rather than weakening the network gate. A container-only
`--no-sandbox` option is allowed for this isolated audit invocation but must not
become a product default. If the retained state is `built`, an audit failure
must resume at evidence/package/publish and skip Ninja entirely.
When that fix has a new Trace SHA, classify it as a post-build migration only
after the platform source-patch/flags digest, Chromium/revision/architecture,
Maple asset digest, and app-icon content digests are unchanged. Refresh
provenance and skip prepare-only/real Ninja in that case. Any semantic source or
resource change falls back to normal patch migration and incremental Ninja.

The release gate is L4, not “Ninja returned zero”: runtime self-test fields,
binary architecture/hash/strings, startup/idle network evidence, package names,
and SHA256 manifests must all be present for the same full Trace SHA and
Chromium version. Uploading a partial architecture or a package without these
JSON evidence files is prohibited.

## Git Long-Connection Resilience

Treat a silent Chromium Git transfer as a recoverable network failure, not as an
infinite build state. The platform workflow must keep TUN/direct-only networking
when that is the configured runner policy and must configure bounded Git transport
settings on Windows, Linux, and macOS:

- Use HTTP/1.1, `http.maxRequests=4`, and `fetch.parallel=4` by default. Do not
  claim an unsupported Git `http.keepAlive` setting as a socket-level guarantee.
- Never use `http.lowSpeedLimit=0` or `http.lowSpeedTime=0`. Use a 1024-byte/s
  low-speed threshold for 180 seconds, a 30-second connect timeout, and a
  300-second transfer timeout unless a documented runner variable overrides them.
- Retry Chromium exact-tag fetches, depot_tools, gsutil, GN, Git submodules, and
  `gclient sync` up to four times with bounded 20/40/60-second backoff. Preserve
  initialized repositories, partial objects, source identity markers, and
  partial archives so a retry can continue without re-downloading.
- Distinguish a slow but growing pack/download from a dead socket by checking file
  growth, disk activity, and the current Git process. Do not cancel a job merely
  because the percentage is flat while data is still moving.
- If the guard fires and all retries fail, report the final Git error and rerun the
  same platform/architecture with its persistent workspace and download cache.
  Do not conceal the failure with an unlimited timeout or silently switch to a
  local HTTP proxy when the runner is TUN-only.

## Build Model

The patchset workflow publishes source patches only. Real binaries are produced
by `Trace Browser Platform Binary Release`, which clones the platform packaging
repository, points its `ungoogled-chromium` submodule at the private
`CompileChromium` ref, builds, packages, and uploads private Actions artifacts.
Its GitHub-hosted publish job then creates or supplements the formal public
`lemon-casino/chromium` Release. GitHub-generated Source code archives come
from the public README-only tag; private source provenance remains in the full
build SHA, audited patchset, and L3/L4 evidence assets.

## Dual-Repository Release Contract

Treat the following repository split as a hard boundary for every build and
publication operation:

- Private `lemon-casino/CompileChromium` owns source, patches, workflows,
  runners, persistent build workspaces, Actions artifacts, and build progress.
- Public `lemon-casino/chromium` owns formal Releases, `trace-browser-*` tags,
  browser download assets, and the user-facing release page. Its `main` branch
  and every formal Release tag must contain exactly one blob named `README.md`.

The publish job must use the repository secret
`TRACE_BROWSER_RELEASE_TOKEN` from private `CompileChromium`. It needs Actions
read and Contents read on the private repository plus Contents read/write on
public `chromium`. Never fall back to the run's `GITHUB_TOKEN`, never store the
token in source, documentation, logs, or runner files, and never put this
secret in the public repository.

Artifact backfill is private-repository-only and must remain bound to the full
private build SHA, for example
`trace-browser-windows-x64-<40-character-private-sha>`. Every
`gh release view/create/upload/edit` operation must explicitly target
`lemon-casino/chromium`; do not rely on `GITHUB_REPOSITORY` for Release
commands.

Before creating or supplementing a Release, resolve the public `main` target
and the existing public Release tag to full 40-character SHAs and verify each
recursive Git tree is exactly the single `README.md` blob. Create a new
Release with the public `main` SHA as `--target`, never with the private build
SHA. The public GitHub-generated Source code archives therefore remain
README-only; the private build SHA, patchset, runtime, binary, network, and
SHA-256 evidence are provenance assets and Release notes, not public source
archives.

The formal tag must remain
`trace-browser-<chromium_version.txt>-<revision.txt>`. If compilation and
private Artifact upload already succeeded but public publication fails, rerun
with the original full private SHA, `publish_only=true`, and every platform
build toggle false. This recovery may backfill and publish retained artifacts,
but must not enter source preparation, LLVM, GN, Ninja, or a self-hosted
runner. Public Releases must allow later asset supplements; immutable Release
settings block the intended incremental platform publication.

## Private CompileChromium Runner Authentication

The public Release token and runner Git authentication are separate concerns.
`TRACE_BROWSER_RELEASE_TOKEN` is used by the GitHub-hosted publish job; it does
not authenticate a self-hosted Linux or macOS runner while that runner clones
or fetches the private `CompileChromium` source.

For the user's own Linux and macOS computers, a selected SSH identity from the
user's local `.ssh` directory may be installed on the corresponding runner
account. Prefer a dedicated `CompileChromium` deploy key per machine, with its
public key registered on private `lemon-casino/CompileChromium` as read-only.
Do not copy the whole `.ssh` directory or unrelated personal keys. If an
existing personal key is intentionally reused on these user-owned machines,
transfer only that selected key through a private administration channel,
verify its fingerprint, keep it readable only by the runner account, and plan
to replace or revoke it after a dedicated deploy key is installed.

The private key must never enter Git, an Actions secret, workflow YAML,
documentation, shell history, build logs, or chat. A self-hosted runner must
use the same OS account that owns the key, have a verified `github.com`
`known_hosts` entry, and force the intended identity with `IdentitiesOnly yes`
or an equivalent SSH config entry. Do not disable host-key verification.

Use an SSH host alias so the private repository URL is unambiguous, for example
`git@github.com-compilechromium:lemon-casino/CompileChromium.git`. Before any
source preparation, the actual Linux/macOS build job must run an authenticated
read-only probe equivalent to:

```bash
git ls-remote git@github.com-compilechromium:lemon-casino/CompileChromium.git HEAD
```

The workflow must pass that SSH URL, or an exact private-only Git URL rewrite,
when fetching `CompileChromium`; an unauthenticated HTTPS clone is not a valid
fallback. A failed probe is an authentication/preflight failure and must stop
before source preparation, patch replay, toolchain setup, or Ninja. After
installing or changing the key, restart the Linux/macOS runner service so the
service account receives the correct `HOME`, SSH config, permissions, and
known-hosts state. Read `references/private-compilechromium-auth.md` for the
machine setup and verification procedure.

## Clean-Room Rebuild Protocol

Use this protocol only after `references/build-lifecycle.md` classifies the
request as a clean-room rebuild:

1. Resolve the platform workspace to an absolute path and verify its boundary.
   Windows workspaces are the short physical directories `E:\tb\wx` and
   `E:\tb\wa`; do not recreate the old junction-based layout.
2. Delete only the verified selected workspace. Recreate its parent and the
   workspace, then download the platform repository, Trace source, Chromium
   source, and required dependencies into that new workspace. Keep `TEMP`/`TMP`
   under the approved temporary root when the platform requires it.
3. Before compiling, run the pre-Ninja source audit from
   `.github/scripts/verify-trace-browser-patch-audit.py` (or the equivalent
   platform audit). Record its JSON report in the build output directory.
4. If the version, patch target, hunk context, source anchor, or required
   consumer does not match, stop. Inspect the exact source revision, then
   adjust the hunk, isolate the platform-specific change, or replace the
   obsolete method. The replacement must preserve native behavior on other
   SDKs/architectures and must pass the same audit; do not silently skip it.
5. Only after the audit passes start Ninja. Keep native and cross-architecture
   outputs in separate workspaces and verify runtime behavior before Release.
6. Before publishing, collect L3 runtime results and L4 binary/network/SHA-256
   evidence. Do not publish a package merely because Ninja and packaging passed.

Required runner labels:

```text
Linux:   self-hosted, Linux, trace-browser-build plus automatic X64 or ARM64
Windows: self-hosted, Windows, trace-browser-build plus automatic X64 or ARM64
macOS:   self-hosted, macOS, trace-browser-build plus automatic X64 or ARM64
```

Expected final assets:

```text
Linux:   *_{x64,arm64}.AppImage, *_{x64,arm64}.tar.xz, SHA256SUMS-linux-{x64,arm64}.txt
Windows: *_{x64,arm64}.exe, *_{x64,arm64}.zip, SHA256SUMS-windows-{x64,arm64}.txt
macOS:   *_{x86_64,arm64}.dmg, SHA256SUMS-macos-{x86_64,arm64}.txt
```

## Triggering

For full release, push one unique `browser-build-all-*` tag. For targeted recovery, use `browser-build-linux-*`, `browser-build-windows-*`, or `browser-build-macos-*`, or manually dispatch `trace-browser-platform-release.yml` with only the desired platform enabled.

Manual dispatch basics:

```text
release_tag = trace-browser-<chromium_version>-<revision>
trace_ref   = fixed branch, tag, or preferably full commit SHA
build_linux/build_windows/build_macos = true/false
linux_arch   = all|x64|arm64
windows_arch = all|x64|arm64
macos_arch   = all|x86_64|arm64
```

Use a full commit SHA for `trace_ref` when supplementing an existing Release so long queues cannot pick up a moved branch.

## Progress And Recovery

Follow `references/build-lifecycle.md` for pause and resume operations. Progress
monitor runs are separate from the platform build. Real compile logs remain in
the platform build job. `TRACE_BROWSER_PROGRESS platform=<platform-arch> [...]`
means Ninja progress is being observed; a flat percentage for a long time can
still be one expensive target, so check the current target and local CPU/disk
activity before declaring it stuck.

Cache behavior:

- Every platform keeps its full platform checkout, exact Chromium source,
  download cache, extracted toolchains, and `out/<config>` in a persistent
  architecture-specific workspace. Reruns resume the existing Ninja graph and
  reuse completed objects.
- Linux and macOS must use an applied-patch/source-state marker or an equivalent
  audit before resuming; they must not unpack a fresh source tree just to avoid
  patch double-apply. `.partial` downloads and interrupted archive extraction
  resume in place when the tooling supports it.
- Architecture workdirs are separate. Never mix x64 and arm64 directories or
  reuse an output directory whose target CPU differs from its recorded state.

## After Changes

If you modify workflow, scripts, patches, or docs:

1. Run `git diff --check`.
2. Run the multi-platform adaptation checklist above and note any intentionally platform-limited behavior.
3. Validate patch application against the actual platform source when possible, especially for shared Chromium files.
4. Commit with a direct message.
5. Push the audited commit to `lemon-casino/CompileChromium` `main` unless the user explicitly names another ref.
6. Trigger only the necessary platform/architecture recovery.
7. Verify public `lemon-casino/chromium` Release assets, README-only Source
   code tree, and SHA256 files after success.

## Fingerprint Engineering Gate

For any fingerprint, pruning, telemetry, or host-isolation change, use this
order:

1. Define the Profile contract, affected web surface, seed input, platform scope,
   and expected evidence.
2. Locate the current source consumer by symbols, IDL, call chain, and GN target;
   never rely on a historical filename or line number alone.
3. Apply the smallest platform-guarded patch and inspect its full propagation path.
4. Run the source/build-graph audit before Ninja. A reject, unexplained fuzz,
   missing consumer, or removed GN input blocks the build.
5. Resume the existing Ninja graph after a fix. Do not delete `out`, objects,
   caches, or Chromium source for an ordinary failure.
6. Run the browser self-test for Navigator, UA/UA-CH, screen, GPU, Canvas, Audio,
   fonts, media, timezone/UTC offset, DNT, and WebRTC as applicable.
7. If claiming pruning or zero telemetry, add binary and network evidence; source
   patches alone are insufficient.
8. Record unsupported, host-dependent, and unverified surfaces explicitly.

Read `docs/chromium-fingerprint-engineering-specification.md` for the complete
contract and `references/fingerprint-source-audit.md` for the parameter map and
version-upgrade procedure.
