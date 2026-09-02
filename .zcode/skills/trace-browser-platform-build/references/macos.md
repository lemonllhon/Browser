# macOS Build Reference

Use this for Mac runner setup, Xcode installation, SDK compatibility, macOS x86_64/arm64 builds, signing/notarization, and `.dmg` verification.

## Boundaries

- macOS runner must be a real Mac and produces `.dmg`.
- Intel Mac builds `x86_64` first, then `arm64`; Apple Silicon builds `arm64` first, then `x86_64`.
- Apple M series is ARM64.
- Do not expect Linux Docker Buildx or Windows machines to produce official macOS `.dmg` artifacts for this workflow.
- Match the proven Windows build lifecycle at the contract level: lock exact
  source identity, separate preparation/audit from direct Ninja, run GN and
  dry-run gates, preserve per-architecture state, recover only the unfinished
  stage, and require runtime/binary/network/SHA evidence. Adapt these gates to
  Xcode, launchd, APFS, shell, and macOS packaging rather than copying Windows
  implementation details.

## Xcode Is Mandatory

Command Line Tools alone are not enough. If `xcode-select -p` returns `/Library/Developer/CommandLineTools`, switch to full Xcode:

```bash
sudo xcode-select --switch /Applications/Xcode.app/Contents/Developer
sudo xcodebuild -license accept
sudo xcodebuild -runFirstLaunch
xcode-select -p
xcodebuild -version
xcrun --sdk macosx --show-sdk-path
xcrun -f metal || xcodebuild -downloadComponent MetalToolchain
```

If the user has `~/Downloads/Xcode_16.2.xip`:

```bash
cd "$HOME/Downloads"
rm -rf /Applications/Xcode.app "$HOME/Downloads/Xcode.app"
xip --expand Xcode_16.2.xip
sudo mv "$HOME/Downloads/Xcode.app" /Applications/Xcode.app
sudo xcode-select --switch /Applications/Xcode.app/Contents/Developer
sudo xcodebuild -license accept
sudo xcodebuild -runFirstLaunch
```

Opening Xcode once manually can clear first-launch component prompts.

## One-Click Setup

From a repo checkout:

```bash
bash scripts/trace-browser-one-click-macos.sh
```

Useful options:

```bash
bash scripts/trace-browser-one-click-macos.sh --install-homebrew --platform-root "$HOME/trace-browser-actions"
bash scripts/trace-browser-one-click-macos.sh --skip-dependency-install --restart-service
```

The script checks full Xcode, Homebrew, Python, Ninja, Node, GNU tools, Metal toolchain, registers the self-hosted runner, optionally sets `TRACE_BROWSER_MACOS_PLATFORM_ROOT`, and can dispatch macOS-only workflow runs.

## Dependencies

```bash
brew update
brew install python@3.13 ninja coreutils readline node
brew unlink binutils || true
python3 -m pip install PySocks httplib2 --break-system-packages
```

Ensure Homebrew Python is first in PATH when building; using Xcode/System Python can fail Chromium 149 scripts requiring Python 3.10+.

## Persistent Paths

Typical macOS platform directories:

```text
~/trace-browser-actions/chromium-platform-macos-x86_64
~/trace-browser-actions/chromium-platform-macos-arm64
```

macOS keeps platform checkout and download cache, then uses fresh patched source as needed. Do not mix architecture directories.

## Signing

Optional secrets:

```text
MACOS_CERTIFICATE_NAME
PROD_MACOS_NOTARIZATION_APPLE_ID
PROD_MACOS_NOTARIZATION_TEAM_ID
PROD_MACOS_NOTARIZATION_PWD
```

Without Developer ID secrets, the workflow uses ad-hoc signing so local/internal `.dmg` can still be produced. For formal public distribution, configure signing and notarization.

## SDK Compatibility Rules

When an SDK lacks a newer declaration, do not globally define fake constants if the real SDK might support them. Add minimal compatibility guarded by compile probes and preserve native paths for newer SDKs.

Known macOS 149 compatibility cases:

- `sys/endian.h file not found`: NASM config incorrectly declares missing header; normalize NASM mac config then resume same arch.
- `sys/fileport.h file not found`: Xcode 16.2 SDK lacks header but runtime symbols exist; use minimal Mojo fileport declarations only when the header is absent.
- `kCGImageByteOrder32Host` undeclared: older SDK exposes `kCGBitmapByteOrder32Host`; probe current SDK and only fallback in the affected Skia/Blink use sites when the newer constant is absent.
- `NSScreen.CGDirectDisplayID` missing: use dynamic selector when available, else `deviceDescription[NSScreenNumber]`; only affects display ID lookup.
- `NSPasteboardAccessBehavior` or `accessBehavior` missing: use native enum/property on newer SDKs, dynamic selector plus raw values on older SDKs.

Known macOS 151 module-graph compatibility case:

- `DarwinFoundation1/2/3.modulemap` reported as generated inputs without a
  dependency: Chromium 151's official macOS SDK is 26.5, while Xcode 16.2/SDK
  15.2 exposes the combined `DarwinFoundation.modulemap`. Do not manufacture
  split files. When the current configuration resolves
  `use_clang_modules=false`, omit the unused unified system-module target by
  gating it with both `use_unified_system_module` and `use_clang_modules`.
  Preserve the native split-module path whenever Clang modules are enabled.
  Validate with `gn gen` and `ninja -n` in the retained output directory.

Known macOS 151 process-launch SDK compatibility case:

- `posix_spawn_file_actions_addchdir` undeclared: Chromium's macOS 26 runtime
  branch still requires a compile-time SDK declaration, which Xcode 16.2 / SDK
  15.2 does not provide. Compile-probe the selected SDK. Keep the native
  standard function plus runtime fallback when the declaration exists; only on
  older SDKs replace this call site with
  `posix_spawn_file_actions_addchdir_np`, declared since macOS 10.15. Compile
  the selected fallback, rebuild only `launch_mac.o`, then resume the retained
  Ninja graph. Do not manually declare the SDK 26 symbol or lower the deployment
  target.

Known macOS 151 AppKit glass-effect compatibility case:

- `NSGlassEffectView` or `NSGlassEffectViewStyleRegular` undeclared: Chromium's
  existing macOS 26 availability branch does not provide a compile-time SDK
  declaration. Compile-probe the active SDK and scan every use of the class.
  Preserve the direct class, subclass, construction, and style paths on a newer
  SDK. On Xcode 16.2 / SDK 15.2, use
  `NSClassFromString(@"NSGlassEffectView")` for the Remote Cocoa runtime type
  check and guard the complete optional browser glass frame, including its
  subclass declaration, transparent-window setup, and `UpdateBackground()`.
  Do not fabricate an Objective-C interface, replace the class with
  `NSVisualEffectView`, or leave the transparent window half enabled. Rebuild
  only the exact failed `native_widget_ns_window_bridge.o` or
  `browser_native_widget_mac.o`, then resume the retained Ninja graph. When the
  selected SDK gains the native declarations, remove the guard and restore the
  Chromium paths idempotently.

Known Chromium 151 shared virtual-font API migration:

- `FontPlatformData::FontContainsCharacter` is unavailable on macOS even though
  non-Mac platform implementations still expose it. The private-font fallback
  must use the current cross-platform
  `SimpleFontData::GlyphForCharacter` API, which checks HarfBuzz coverage in the
  same model used for shaping. Do not delete the glyph-coverage condition or
  use a Mac-only SkTypeface branch. Validate the shared patch and all three
  platform consumers, compile only `font_cache.o`, and resume the retained
  Ninja graph.

Known Chromium 151 macOS renderer sandbox patch-structure migration:

- `sandbox_parameters_mac.mm` may fail when a patch inserts
  `SetupRendererSandboxParameters` between `->browser()` and
  `->GetLoggingFileName(...)`. Keep the renderer setup as a complete function
  after `SetupCommonSandboxParameters` and before
  `SetupNetworkSandboxParameters`. Audit balanced function boundaries, the
  contiguous logging call chain, canonical font-directory handling, and
  `kParamTraceFontDir`. For the retained known malformed tree, run the targeted
  idempotent migration and compile only
  `obj/content/browser/browser/sandbox_parameters_mac.o`; do not replay all
  patch targets or invalidate unrelated Ninja outputs.

These fallbacks are compile compatibility fixes and should not change `--fingerprint-*` behavior.

## Platform Script Alignment

The macOS packaging repository may add host-tool initialization between packaged
resource extraction and entering `build/src`. Inject the Homebrew Python 3.13
bootstrap after the unique `retrieve_and_unpack_resource.sh -p <arch>` action and
before the unique later `cd "$_src_dir"`; do not require those lines to be
adjacent. Preserve intervening Dawn Go/CIPD or future host-tool preparation.
If either semantic anchor is absent or ambiguous, stop in configuration, inspect
the exact platform repository commit, update tests for both the previous and
current layouts, and resume the retained workspace without deleting downloads.

Treat the packaged macOS Rust toolchain as a dynamic platform input. Do not patch
`build/config/rust.gni` with a fixed nightly version or source-comment context.
After the architecture resources are unpacked, execute that exact
`third_party/rust-toolchain/bin/rustc --version`, validate its output, and write
both `rust_sysroot_absolute` and a deterministic whitespace-free
`rustc_version` identity derived from the full output idempotently to the
architecture's `out/Default/args.gn` before bindgen or GN. Chromium 151 passes
this value through `cr_rustc_revision` in a Rust response file, where raw spaces
can become extra input filenames. Keep the version, commit, and date information
in the normalized identity so toolchain changes still invalidate Rust targets.
Keep only independently necessary Clang/builtins changes in the platform source
patch. This rule must survive a Chromium or platform-toolchain update without
guessing a version string.
Run the standalone macOS Rust configurator before every source audit, including
resumes whose lifecycle state skips `build.sh`; it updates `args.gn` only when
the derived identity differs, then the existing GN gate regenerates the graph.

Keep macOS bindgen's host executable and cross target distinct. Audit this patch
after every preceding shared and macOS patch, not against pristine Chromium in
isolation: the macOS packaging layer may intentionally use its downloaded
`third_party/llvm-build/Release+Asserts`, while shared resume support changes the
build-directory guard. Preserve one `rust_target` through the CLI option, Cargo
`--target`, and final executable copy path without undoing either earlier
behavior merely to make an isolated hunk apply.

Generate unsupported-LLVM flag patches from the fully composed source. Do not
retain a deletion hunk after an earlier patch or the current Chromium version has
already removed its target. Chromium 151 wraps the diagnostics in an
`!is_wasm` block, so remove that complete branch together with the still-present
lifetime-DSE and sanitizer arguments. Keep the old Objective-C flag cleanup only
as an idempotent in-place migration for an already prepared workspace.

If preparation leaves `.rej`, `.orig`, or `.failed` files before GN, the source
tree is a mixture of upstream and partially applied patches. Fix the stale patch
against the exact Chromium version first. Then run the repository's
`recover-partial-source-patches-from-archive.py` through the patched `build.sh`:
it parses both current patch series, verifies the cached lite archive SHA-256,
validates the full ordered series with zero fuzz in a temporary target-only copy,
and only then restores patch targets before replay. It must preserve unrelated
source, download cache, toolchains, `out`, `.ninja_log`, and objects. A retry must
not delete the complete source tree, silently remove rejects, or redownload
Chromium. Reuse a target-only baseline only after its archive identity, target-set
digest, and every cached file hash pass; this avoids repeatedly scanning the lite
archive while fixing successive source-alignment failures.

Record the completed prune, ordered patch application, and domain-substitution
stage in `.trace-browser-macos-source-patch-state.json`. Its identity must include
the full Trace and platform SHAs, Chromium version, architecture, and content
digest of shared/platform patches, pruning, flags, and domain inputs. An exact
state skips that whole stage on retry. If the state is missing or changed before
Ninja, force a target-only restore from the checksum-verified cached Chromium
baseline, replay the complete series once, then write the new state. Do not
reapply patches directly to an unknown already-modified source tree.
If only the stored Trace/platform commit changes while the semantic input digest
is identical, refresh those provenance fields in place and do not touch source
mtimes or Ninja inputs.

When a semantic input really changes after Ninja has started, a full ordered
patch replay must not make every restored target look new. Before recovery,
snapshot SHA-256 and nanosecond mtime for all targets dynamically parsed from the
shared and platform series. After prune, patch, and domain substitution, restore
the old mtime only for byte-identical files; keep changed files newer. Persist an
interrupted snapshot under `out/Default` until a successful restore. Update only
the retained Trace metadata checkout during patch migration, never the platform
workspace or Chromium source. Run `ninja -n -d explain` before real Ninja; if
unchanged common-header mtimes expand a small fix into thousands of targets,
stop and repair the resume path instead of accepting a broad rebuild.

During a semantic patch-state migration, protect previously prepared packaged
toolchains from the source pruner. Chromium lite classifies
`third_party/llvm-build/` and `third_party/rust-toolchain/` as contingent paths;
running first-preparation pruning unchanged on a retained workspace deletes
valid LLVM/Rust, forces archive extraction, and removes the installed bindgen.
Use `--keep-contingent-paths` only when the source is reusable,
`.trace-browser-ci-ready` exists, and LLVM/Rust executable and library anchors
all pass. A first preparation or failed anchor check must retain full pruning and
recover only the incomplete resource stage. This exception does not skip the
normal pruning list, patch audit, GN generation, or `ninja -n`.

Before replaying any platform patch, parse every entry in `patches/series` as a
complete unified diff without consulting the source tree. Reject malformed hunk
counts and missing files at configuration time. Syntax validation complements,
but never replaces, the later full ordered zero-fuzz applicability validation.

The upstream macOS `build.sh -d <arch>` generic download path is not idempotent:
`downloads.py unpack` extracts the cached lite archive into `build/src` and then
renames top-level directories, so a complete retained source fails with
`Errno 66 Directory not empty` even though no network download occurred. Patch
the wrapper to run `check-reusable-chromium-source.py` first. It must derive the
expected version from the current Trace checkout, verify `chrome/VERSION` and
source build anchors, skip generic unpack for an exact complete tree, permit it
only for an empty tree, and reject an unknown partial or mismatched tree. An
exact `chromium-<version>` directory left by the failed duplicate extraction is
temporary staging and may be removed only after the main source identity passes;
never remove the actual source, cache, toolchains, `out`, or Ninja state.

The lite source also omits the native DevTools esbuild input at
`third_party/devtools-frontend/src/third_party/esbuild/esbuild`. Read its CIPD
package template and version from the current DevTools `DEPS` AST, resolve
`${platform}` for the real host, restore through the retained CIPD cache, and
verify the executable's `--version`. This is a host tool: Intel Mac uses
`mac-amd64` during both x86_64 and arm64 browser builds. Do not hard-code the
current `0.25.1` pin and do not substitute the Node package's JavaScript
launcher. Reuse a matching executable; recover only this dependency when it is
missing or stale.

DevTools Rollup also loads a host-specific native optional package at execution
time. Read the current `node_modules/rollup/package.json` optional dependency and
its exact `package-lock.json` entry, select the real Mac host architecture,
verify the locked SRI, and restore only that package through the persistent npm
archive cache. Require `rollup/dist/native.js` with Chromium's packaged Node as
the validation probe. An Intel Mac uses `@rollup/rollup-darwin-x64` for both
x86_64 and arm64 browser targets. Run the probe on every resume because
`ninja -n` cannot execute Node and therefore cannot detect this missing runtime
input. Do not run `npm ci`, remove all `node_modules`, pin the version in workflow
code, redownload Chromium, rebuild LLVM, or clear `.ninja_log` for this failure.

If the macOS platform flags override the shared `chrome_pgo_phase = 0` with
phase 2, the lite source archive does not make the required PGO profile appear.
Before GN, use `ensure-macos-pgo-profile.py`: map x86_64 to `mac` and arm64 to
`mac-arm`, read the exact filename from the current source's matching `.pgo.txt`,
and parse the GCS base from that target's current DEPS hook. Domain substitution
also rewrites build-time URLs in source `depot_tools/gsutil.py`, so the helper
uses the canonical GCS HTTPS endpoint, downloads to a temporary file, validates
it with the current Chromium `llvm-profdata`, atomically installs it, then calls
the current source's `get_profile_path` consumer to confirm resolution. Reuse an
existing profile only after the same validation. Do not hard-code a profile
filename, silently disable PGO, redownload Chromium, or clear Ninja state.

Before unpacking platform resources, verify the outputs for the current target
and host: browser `clang++`, `libclang.dylib`, Rust/Cargo, the target Rust standard
library (`x86_64-apple-darwin` or `aarch64-apple-darwin`), and host Node. If all
are complete, skip packaged resource extraction. Likewise reuse an executable
`out/Default/gn` and installed host `bindgen`; only run their builders when the
corresponding output is absent. These are recovery checks, not generic version
fallbacks, and they must never remove source, cache, `out`, `.ninja_log`, or
completed browser objects.

Chromium lite archives can retain `generate_location_tags=true` while omitting
the source-root `.git`. In Chromium 151, `tools/metrics:histograms_xml` is declared
only when that Git path exists, so `metrics_metadata` must use the same Git gate
in addition to `generate_location_tags`. Audit the declaration and dependency
together on every source update. This is a shared non-Git source-graph repair;
it neither removes runtime metrics code nor changes fingerprint behavior.

Use explicit macOS recovery phases. `source-prepared` means source, toolchains,
the preparation marker, and the GN graph exist but the pre-Ninja audit may still
need to run. `prepared` means GN regeneration and `ninja -n` passed. `built`
means the browser and driver targets completed. `packaged` means signing and DMG
packaging completed. The first two phases do not require `.ninja_log` because
real Ninja may not have started; the last two require it. On resume, skip real
Ninja for `built` or `packaged`, and skip signing/packaging for `packaged` only
after verifying the retained DMG. Never downgrade a packaging or evidence-only
failure into source preparation or compilation.

Remember that the system shell on supported older Macs is Bash 3.2. With
`set -u`, expanding an empty array such as `${optional_args[@]}` fails as an
unbound variable. For optional lifecycle flags, initialize an array with the
complete command and required arguments, append optional flags conditionally,
then execute that non-empty array. Keep the same pattern in Linux/macOS shared
workflow logic so shell-version differences cannot fail after source auditing.

## Verified Completion And Reboot Recovery

Use the proven Intel Mac sequence:

1. Build `x86_64` natively first, then `arm64` as a cross target. Keep separate
   persistent workspaces at
   `~/trace-browser-actions/chromium-platform-macos-x86_64` and
   `~/trace-browser-actions/chromium-platform-macos-arm64`.
2. Reuse only verified host-executed resources such as the Intel LLVM/Node/
   esbuild/Rollup/bindgen inputs and immutable downloads. Never share target
   `args.gn`, Ninja graph, Rust target library, objects, package, or evidence.
3. A completed native build must pass runtime/profile/network evidence and
   produce `TraceBrowser_<identity>_macos_x86_64.dmg` plus its SHA-256 manifest.
   A cross ARM64 build must validate the Mach-O architecture, record the
   intentional native-runtime skip, and produce the corresponding ARM64 DMG and
   manifest.
4. If power is lost during Ninja, compare `kern.boottime`, active
   `Runner.Worker`/Ninja processes, runner `busy` state, latest Worker log, and
   `.ninja_log` mtime. After reboot, `Runner.Listener` alone means the old job is
   dead even when GitHub temporarily says `in_progress`.
5. Preserve the ARM64 `build.ninja`, `.ninja_log`, `.ninja_deps`, objects,
   prepared state, patchset digest, and `target_cpu="arm64"`. Wait for or cancel
   the stale run, then launch a unique same-SHA ARM64 recovery tag. Require the
   new run to report resume mode, skip platform checkout and complete resource
   extraction, pass pre-Ninja audit, and invoke direct Ninja over the remaining
   graph.

On recovery, prove continuation by recording the old `.ninja_log` size/mtime
before dispatch and observing the same file grow. A new Ninja counter beginning
at `[1/<remaining>]` is expected and is not a full rebuild.

## Local Failure Reproduction

If GitHub logs are truncated, SSH into the Mac runner and run from the relevant platform directory. Prefer same architecture and same environment as Actions:

```bash
cd "$HOME/trace-browser-actions/chromium-platform-macos-arm64/build/src"
ninja -C out/Default chrome chromedriver
```

After `.dmg` creation:

```bash
cd <workflow-checkout>/dist/macos
shasum -a 256 -c SHA256SUMS-macos-arm64.txt
hdiutil verify ./TraceBrowser_*_macos_arm64.dmg
```
