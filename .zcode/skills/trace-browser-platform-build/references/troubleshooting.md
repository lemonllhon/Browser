# Troubleshooting Reference

Use this when a platform build fails, appears stuck, or the user asks what a job is doing.

## First Checks

1. Open or inspect the exact Actions run and job.
2. Identify the failing step, not just the workflow conclusion.
3. Check whether it is `queued`, `in_progress`, `cancelled`, or `failure`.
4. Compare the current commit and workflow with any historical diagnosis.
5. Inspect local runner state only after confirming the job is not still actively compiling unless the user asks for live monitoring.

## Status Meaning

```text
queued:      no matching runner has accepted the job yet
in_progress: runner accepted and is executing
completed:   inspect conclusion and failing step
```

If a computer lost power, rerun or manually dispatch the same platform/architecture. Preserve persistent directories so downloads or Ninja state can resume where supported.

## Is It Downloading Or Compiling?

Downloading signs:

- curl/wget lines or archive filenames.
- `build/download_cache/*.partial` exists and changes size.
- No Ninja `[n/total]` counter yet.

Compiling signs:

- Ninja lines like `[7954/50173] CXX ...` or `[12/30383] CXX ...`.
- `out/Default/.ninja_log` exists and grows.
- Progress JSON target contains `CXX`, `OBJCXX`, `ACTION`, `LINK`, or similar.

Packaging signs:

- AppImage, tar.xz, exe, zip, dmg, SHA256SUMS commands.
- Architecture verification against PE/ELF/Mach-O.

## Common GitHub Problems

- Progress monitor `HTTP 404`: progress workflow dispatch unavailable from default branch; platform build may continue. Fix workflow if needed, but do not cancel compile just for monitor failure.
- Publish `HTTP 403 Resource not accessible by integration`: configure `TRACE_BROWSER_RELEASE_TOKEN` with `Actions: Read` and `Contents: Read and write`.
- Release has no browser binary: patch workflow or code validation workflow ran, not platform binary workflow; real builds require self-hosted runners.
- Job remains queued: runner offline, labels mismatch, service not running, or wrong OS/architecture.

## Git Long-Connection Stalls

Chromium source downloads can use one long-lived pack connection for many minutes.
A healthy YouTube or GitHub page does not prove that the specific
`chromium.googlesource.com` socket is healthy. The workflow therefore uses
HTTP/1.1, `http.lowSpeedLimit=1024`, `http.lowSpeedTime=180`,
`http.connectTimeout=30`, `http.timeout=300`, `http.maxRequests=4`, and
`fetch.parallel=4` on every platform. It must never set the
low-speed values to zero, because that makes a dead socket wait forever.

`utils/clone.py` retries Chromium exact-tag fetches, depot_tools, gsutil, GN,
submodule updates, and `gclient sync` four times with 20/40/60-second backoff.
The retry is resumable: it keeps the initialized `.git` directory and objects;
it does not delete a clean-room workspace unless the workflow explicitly selected
full rebuild mode.

When diagnosing a flat Actions log, inspect the temporary pack/download size,
disk writes, and Git process activity. Growing data means the transfer is still
alive. If no growth persists for 180 seconds, the low-speed guard should terminate
the operation and the next retry should appear in the log. If all retries fail,
check TUN exit routing, DNS, and `chromium.googlesource.com`, then rerun the same
platform and architecture while retaining its persistent workspace and cache.

## Common Windows Problems

- Filename too long: enable Windows and Git long paths, use short E: workspace.
- `detected dubious ownership`: persistent Windows cache owner differs from the runner service user; add targeted Git `safe.directory` entries for physical and short workspace paths, `build\src\uc_staging\depot_tools`, `build\src\uc_staging\gn`, gsutil, and existing gclient nested Git repos under `build\src`, not `safe.directory=*`, and do not delete caches just for this.
- `depot_tools.patch` fails on `gclient.py`, `gclient_scm.py`, or `gsutil.py`: upstream `depot_tools` main moved; update the workflow/helper that normalizes the platform patch and rerun the same Windows architecture without deleting persistent caches.
- `fingerprint-platform-fonts-followup.patch` hunk #1 fails in `user_agent_utils.cc`: update the weak UA follow-up hunks so they are anchored on `ApplyTraceBrowserBrand(...)` and `TraceBrowserPlatformVersion()`, then rerun the same architecture.
- `third_party/node/node_modules` GCS download fails with `The system cannot find the path specified`: Windows `gsutil.py`/`vpython3.bat` likely cannot find CIPD; prepend depot_tools and `.cipd_bin` in `utils/clone.py`, then rerun without deleting caches.
- `Temporary unpacking directory already exists` for WebAuthn or Dawn Go: previous Windows source setup left partial unpack output; clean only the known download output directories through the workflow patch and preserve the rest of the selected `E:\tb\wx` or `E:\tb\wa` workspace.
- After a Windows source, patch, GN, Ninja, or network failure, rerun manual
  dispatch with `clean_windows_workspace=false`. When the exact Chromium tag is
  already present, `clone.py` resets the local checkout and prints
  `Chromium tag is already cached; skipping source fetch`; the source is not
  downloaded again. Use `true` only for a deliberate full rebuild or a damaged
  or version-mismatched checkout.
- `Reversed (or previously applied)` with `.rej` during patch preparation: the
  exact Chromium source already contains that fix, or the workspace retained an
  applied patch. Compare the patch with the checked-out source, update or isolate
  the obsolete entry for the current version, remove rejects only by restoring
  the affected tracked patch targets, and run the audited in-place replay. Do not
  clean the workspace, delete `out`, or force the build past the source audit.

## Windows LLVM State Failures

- Missing `third_party\llvm-build\Release+Asserts\bin\clang-cl.exe`: this is the
  browser compiler LLVM, not Rust host LLVM. Restore the complete current
  checksum-verified `[llvm]` package from the persistent download cache. Do not
  copy host LLVM or start an LLVM source build.
- Missing host `CMakeCache.txt` or `build.ninja` while either host build/install
  root remains: regenerate configuration only in the same roots with
  `--preserve-build --configure-only`. Do not run install unless required host
  install outputs are missing afterward.
- Missing host install outputs with a valid graph: run only the existing CMake
  graph's `install` target. Confirm `.ninja_log`, `.ninja_deps`, and `CMakeFiles`
  remain in place.
- Both host build and install roots absent: stop and report that incremental
  recovery cannot be proven. Never silently start a clean host LLVM build.
- Current source audit passes but a new Trace SHA requests forced replay: skip
  replay and record `current-source-audit-passed`. Force flags cannot override
  a passing current audit or refresh source timestamps.
- `gpu_host_impl.cc` reports undeclared `SKIA_COMMIT_HASH` and the generated
  Skia/Dawn header guard contains a drive colon such as `E:_TB_...`: rerun the
  current DEPS `lastchange.py` hooks from the checkout root with their original
  `src/...` arguments, validate guards/macros, compile only the failed object,
  then resume the same Ninja graph.
- `layout_theme_default.cc` reports `parameter declarator cannot be qualified`
  at `CreateForTraceProfile()`: the shared theme patch was inserted between the
  multiline parameters of `PopupInternalPaddingEnd`. Move the factory and fixed
  `SystemColor()` implementation to a complete top-level boundary, require the
  source audit to validate the full signature and all Windows/Linux/macOS theme
  consumers, compile only the failed layout-theme object, and resume the same
  Ninja graph without touching source downloads, LLVM, Rust, or `out`.
- `0001-fix-building-without-safebrowsing.patch` fails in Chromium 151 at
  `webstore_private_api.cc` or `downloads_dom_handler.cc`: upstream changed the
  friction-report context and added async dangerous-download types. Rebase those
  hunks against the exact source, preserving the complete intended Safe Browsing
  behavior change, then run `patch --dry-run` against the real `build/src` before
  committing. Do not remove the patch from `patches/series` or delete rejects.
- `sb_protocol_manager_util.cc` reports missing `base::FeatureList` or
  `kLocalListsUseSBv5`: the Safe Browsing disable patch removed list-selection
  feature branches but left feature assertions in V5 mapping helpers. Keep the
  mapping helpers, remove every remaining disabled-feature dependency from that
  target, enforce its absence in the shared source audit, compile only the failed
  object, and resume the same Ninja graph on all platforms.
- `v4_update_protocol_manager` reports unknown `ExtendedReportingLevelCallback`
  or an undeclared callback initializer argument: `remove-unused-preferences-fields`
  removed only part of the reporting callback API. Remove the typedef,
  declaration/definition parameters, member, initializer, all database-manager
  and platform callers, obsolete tests/friend declarations, and the now-unused
  reporting helper together. Compile the product object and both V4 test objects,
  then resume the preserved graph.
- `glic_page_handler.cc` reports that `BrowserProcess` has no
  `safe_browsing_service()`: `safe_browsing_mode=0` compiled that API out, while
  Chromium 151 Glic still retained its handler, exported capability, includes,
  dependency, and Safe Browsing tests. Gate all five layers with
  `SAFE_BROWSING_AVAILABLE`/`safe_browsing_mode`, preserving the native enabled
  branch. Compile `glic_page_handler` and `guest_util`, run the shared structural
  audit and full release `ninja -n`, then resume the same `out/Default` without
  downloading source, rebuilding LLVM, or cleaning Ninja outputs.
- `chrome.dll` or another platform main binary reports multiple undefined Safe
  Browsing factories/observers/Pref helpers, an Enterprise realtime client, or
  `MaybeMigrateSyncingUserToSignedInAsync`: treat the set as one incomplete
  pruned-service boundary. Use the current GN conditions to guard every consumer
  with `SAFE_BROWSING_AVAILABLE`, `FULL_SAFE_BROWSING`, and/or
  `ENTERPRISE_CLOUD_CONTENT_ANALYSIS`; preserve native behavior when enabled and
  avoid unregistered Pref access when disabled. If the sync migration sources
  are removed, continue Profile initialization through its completion callback.
  Run the `disabled-service-consumer-boundaries` audit, compile only the affected
  objects, relink the main binary, and resume the preserved graph. Do not restore
  removed telemetry implementations, rebuild LLVM, clean `out`, or redownload
  Chromium.
- `signin_promo_util.cc` reports missing
  `*SignInPromoShownCountPerProfileForLimitsExperiment` constants: the privacy
  patch removed their registration/include while Chromium 151 retained a new
  impression-recording path. Do not restore the include or unregistered Prefs.
  Keep the already-disabled promo entry point aligned with a side-effect-free
  compatibility recording API, audit all profile/account writes, compile only
  `signin_promo_util.obj`, run the release dry-run, and resume the preserved graph.
- `signin_util.cc` reports missing `kSigninInterceptionIDPCookiesUrl`: the IDP
  cookie Pref registration and producers were removed while `CookiesMover`
  retained its clear/copy path. Remove the declaration, producers, consumer,
  transfer state, and stale test expectations together; retain only the callback
  sequencing API and resume the same Ninja outputs.
- `profile_menu_view.cc` or a new service factory reports missing
  `kSigninAllowed`: dynamically scan namespace-qualified production consumers
  before changing code. For Chromium 151, disable the Account Preview factory
  getter, dependencies, instance creation and Pref registration together with
  the Google services menu entry and tests. Do not restore an include for an
  unregistered Pref or modify unrelated `supervised_user::kSigninAllowed`.
- `horizontal_tab_strip_region_view.cc` reports `void` is not convertible to
  `bool` near `SetTooltipText`: the old `remove-tabsearch-button` hunk was
  inserted as a standalone boolean continuation after Chromium moved Tab Search
  into `TabStripComboButton`. Remove the obsolete horizontal expressions and
  gate only the shared combo's Tab Search `end_button`, including its Pref
  observer, Bubble host, visibility animation, pin state, and null consumers.
  Preserve the vertical layout's Projects/Tab Groups start button, compile the
  shared combo and horizontal layout objects, then resume the same Ninja graph.
- `toolbar_view.cc` reports undeclared `show_avatar_toolbar_button` near the app
  menu: Chromium 151 moved that variable into the Native avatar block, while the
  old `show-avatar-button` hunk still injects value handling into the following
  app-menu block. Remove the local injection and apply all three values in
  `AvatarToolbarButtonInterface::CanShowForProfile()`, which is already consumed
  by both Native and WebUI toolbars. Audit both consumers and the flag choices,
  compile only `avatar_toolbar_button_interface.obj` and the failed
  `toolbar_view.obj`, then resume the preserved Ninja graph.
- Code Validation reports `Missing file from patches` for an `ios/...` target
  after a desktop API migration: inspect the exact source archive used by the
  validator. The official desktop lite archive omits iOS, so keep the shared
  core and Windows/Linux/macOS caller changes in the desktop patch and remove
  only the unavailable mobile hunk. Do not weaken missing-target validation or
  infer that iOS was validated; audit iOS separately against its complete source
  distribution when it becomes a supported build target.
- `0005-disable-default-extensions.patch` reverses at `component_loader.cc` on
  Chromium 151: the Web Store registration is now behind the
  `kWebstoreHostedApp` feature gate. Rebase that hunk to remove the complete
  feature-gated registration block, re-anchor the allowlist hunk, preserve the
  other default-extension disabling hunks, and dry-run the full patch before
  committing.
- No Visual Studio: ensure VS Build Tools 2022, `vswhere`, MSVC, ATL/MFC, SDK.
- Missing ARM64 or x64 compiler: install target toolchain components before Chromium config.
- Stale proxy: remove/update runner `.env` proxy and restart service.

## Common Linux Problems

- Docker unavailable: start Docker, fix permissions, verify `docker info`.
- Buildx missing: install/upgrade Docker Buildx.
- Network reset: rerun same arch; preserve download cache and `.partial` files.
- Permission denied under platform root: use one consistent runner user or chown the root.

## Common macOS Problems

- `tool 'xcodebuild' requires Xcode`: full Xcode is not selected; switch from Command Line Tools.
- Missing `metal`: download Metal toolchain via Xcode.
- System Python used: ensure Homebrew Python precedes system Python.
- SDK missing declarations: add guarded fallback with compile probes, preserve native constants/API when current SDK supports them.
- Signing failure: check Developer ID certificate in service user's keychain; ad-hoc is acceptable for internal test builds.

## Safe Recovery Pattern

- Prefer same platform and same architecture recovery.
- Prefer `trace_ref` as a full SHA.
- Preserve caches and platform roots.
- Do not force-clean until the failing mode proves cache corruption.
- After fixing code/workflow, commit and push before dispatching a new run.
- Verify final Release assets and SHA256 files, not only Actions success.
