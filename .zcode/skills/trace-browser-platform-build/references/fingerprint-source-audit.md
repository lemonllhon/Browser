# Fingerprint Source Audit

Use this reference for every fingerprint patch change and every Chromium version
upgrade. The repository documents are the behavioral source of truth:

- `docs/fingerprint-browser-instance-parameters.md`
- `docs/trace-browser-fingerprint-build.md`
- `docs/chromium-fingerprint-engineering-specification.md`
- `.github/scripts/trace-fingerprint-parameter-contract.json`
- `patches/series`
- `patches/extra/trace-browser/`

The goal is a real browser implementation, not a list of accepted command-line
flags. A parameter is implemented only when the exact source revision contains
all of the following:

1. A switch declaration or standard Chromium input.
2. A propagation path into the relevant browser, renderer, GPU, network, or
   child process.
3. A native or renderer consumer that changes the claimed web-visible surface.
4. A test, report, or runtime observation proving the value is effective.

The JSON contract is the compatibility baseline for the existing parameter set.
It records each CLI name, ownership, expected effect, source consumers, and
runtime surfaces. It must not be used to add, remove, or rename parameters.
Every Chromium version audit must compare all contract entries with the current
source and the parameter documentation. A missing switch, propagation path,
consumer, or documentation entry is an audit failure before Ninja.

The normative engineering contract is
`docs/chromium-fingerprint-engineering-specification.md`. Apply its L0-L4
levels to every claim:

- **L0:** the Profile field and expected web surface are defined;
- **L1:** declaration, process propagation, native consumer, and source anchors
  are present in the exact Chromium source;
- **L2:** patches, GN dependencies, pruning, and the selected build target pass;
- **L3:** the actual browser exposes the expected values deterministically;
- **L4:** binary architecture, module/symbol audit, network egress, and SHA-256
  evidence are complete for release.

Keep these claims separate in reports:

1. **Host isolation:** the web-visible value no longer comes from the host.
2. **Build pruning:** a component or target is absent from the GN/Ninja graph.
3. **Binary removal:** the final executable and dependencies contain no audited
   module, symbol, or endpoint.

An ungoogled privacy patch normally proves selected behavior disablement first;
it does not by itself prove that all Metrics, Variations, Field Trial, Crashpad,
GCM, Gaia, Domain Reliability, Network Time Tracker, Safe Browsing reporting, or
WebRTC upload code has been removed. Such claims require binary and network
evidence.

Do not require bit-for-bit identical Canvas, Audio, font, or GPU output across
operating systems. Require deterministic logical Profile values, repeatability
within the same OS/architecture/build, and a documented per-platform error model
for native rendering surfaces.

For source location, use symbol names, IDL methods, call chains, and GN targets
as the primary anchors. Patch file paths may describe the current source tree, but
fixed paths, line numbers, or a historical class shape must not be the only
locator. If a class is no longer virtual, an IDL binding or a different consumer
may be the correct migration point.

For pruning, prefer GN feature flags and target dependency changes. Use
`pruning.list` mainly for tests, fuzz corpora, heavy assets, and unused resources.
Do not remove Bluetooth, USB, HID, MIDI, sensor, or telemetry C++ sources until
the exact source graph, product consumers, runtime behavior, and final binary are
audited.

## Current Parameter Map

The following map is based on the checked-in patchset and must resolve its
effective catalog major from `chromium_version.txt`. File names are source
anchors, not permission to skip source inspection. On a new Chromium version,
confirm each path, symbol, and call site in the fresh source tree.

| Input or feature | Patch files | Source anchors to verify | Runtime proof |
| --- | --- | --- | --- |
| `--fingerprint`, `--fingerprint-platform`, `--fingerprint-platform-version`, `--fingerprint-brand`, `--fingerprint-architecture`, `--fingerprint-profile-report` | `fingerprint-profile-catalog-api.patch`, `fingerprint-profile-catalog-core.patch`, `fingerprint-virtual-architecture-gpu-catalog.patch` | `components/ungoogled/trace_fingerprint_profile.{cc,h}`, `components/ungoogled/ungoogled_switches.{cc,h}`, `content/browser/renderer_host/render_process_host_impl.cc`; verify `TraceFingerprintProfile`, `ResolveTraceFingerprintProfile`, and profile application before child process launch | Profile report, UA/UA-CH, `navigator.platform`, virtual architecture fields, and replacement reasons |
| Classic UA, UA-CH, brand, platform, architecture, bitness | `fingerprint-profile-catalog-ua.patch`, `fingerprint-instance-parameters.patch`, `fingerprint-instance-parameters-followup.patch`, `fingerprint-tamper-consistency.patch` | `components/embedder_support/user_agent_utils.cc`, `chrome/app/chrome_main_delegate.cc`, `chrome/renderer/chrome_content_renderer_client.cc`; verify both classic UA builders and metadata builders use the effective profile | `navigator.userAgent`, `navigator.userAgentData`, high-entropy UA-CH values, and brand lists |
| `--timezone=<IANA ID>` and UTC offset | `fingerprint-instance-parameters.patch` | `components/ungoogled/ungoogled_switches.{cc,h}`, `content/browser/renderer_host/render_process_host_impl.cc`, `content/child/runtime_features.cc`, `third_party/blink/renderer/core/timezone/timezone_controller.cc`; verify ICU default and V8 notification paths | `Intl.DateTimeFormat().resolvedOptions().timeZone`, `Date.getTimezoneOffset()`, and `Date.toString()` must agree |
| Window size, available size, color depth, DPR, touch points, screen topology, theme | `fingerprint-profile-catalog-core.patch`, `fingerprint-profile-catalog-screen-theme.patch`, `fingerprint-virtual-architecture-gpu-catalog.patch` | `third_party/blink/renderer/core/frame/screen.cc`, `third_party/blink/renderer/modules/screen_details/`, `third_party/blink/renderer/core/layout/layout_theme_*`, `ui/display/`; verify host display updates are replaced or isolated while the profile is enabled | `screen`, `screen.avail*`, `devicePixelRatio`, `screen.colorDepth`, `screen.isInternal`, screen details, and theme behavior |
| `--fingerprint-hardware-concurrency`, `--fingerprint-device-memory`, full hardware tuple | `fingerprint-profile-catalog-core.patch`, `fingerprint-profile-catalog-renderer.patch` | `components/ungoogled/trace_fingerprint_profile.{cc,h}`, `third_party/blink/renderer/core/frame/navigator_device_memory.cc`, `third_party/blink/renderer/core/frame/navigator_base.cc` and the generated renderer bindings | `navigator.hardwareConcurrency`, `navigator.deviceMemory`, resolution, DPR, color depth, and touch points must form one catalog-valid tuple |
| WebGL vendor, renderer, virtual GPU, WebGPU adapter | `fingerprint-instance-parameters.patch`, `fingerprint-profile-catalog-core.patch`, `fingerprint-virtual-architecture-gpu-catalog.patch`, `fingerprint-gpu-runtime-identity-hardening.patch`, `fingerprint-webgl-capability-surface.patch` | `components/ungoogled/trace_fingerprint_profile.cc`, `gpu/command_buffer/service/service_utils.cc`, `third_party/blink/renderer/platform/privacy_fingerprint/trace_fingerprint.{cc,h}`, `third_party/blink/renderer/modules/webgl/webgl_rendering_context_base.cc`, `third_party/blink/renderer/modules/webgpu/gpu_adapter.cc`; verify catalog version is derived from current Chromium, unsafe WebGPU is absent, overrides are selected from one platform/architecture tuple, extension catalogs are tokenized and intersected with the actual ANGLE set, extension-specific pname guards remain intact, and internal GPUInfo PCI fields are not blindly spoofed | WebGL1/2 masked and unmasked values, exact GL/GLSL versions, every common/WebGL2-only limit, each advertised extension's successful activation, all six shader precision records, WebGPU adapter fields, and explicit actual execution backend |
| Canvas image data, `measureText`, client rects | `fingerprint-instance-parameters.patch`, `fingerprint-profile-catalog-renderer.patch`, `fingerprint-tamper-consistency.patch`, `extra/bromite/fingerprinting-flags-client-rects-and-measuretext.patch`, `extra/bromite/flag-fingerprinting-canvas-image-data-noise.patch` | Verify the runtime feature switches, Blink canvas/text/geometry consumers, and seed-derived implementation; a switch declaration alone is insufficient | Stable canvas hash, text metrics, and geometry measurements across repeated calls in one profile |
| Web Audio noise | `fingerprint-instance-parameters.patch`, `fingerprint-instance-parameters-followup.patch`, `fingerprint-profile-catalog-renderer.patch` | `third_party/blink/renderer/platform/privacy_fingerprint/trace_fingerprint.{cc,h}`, `third_party/blink/renderer/modules/webaudio/audio_buffer.cc`, `analyser_node.cc`; verify apply and removal paths do not double-perturb buffers | Stable audio hash and correct copy/reset behavior |
| `--fingerprint-fonts`, `--fingerprint-font-dir`, `--fingerprint-font-mode` | `virtual-font-parameters.patch`, `virtual-font-loading.patch`, `virtual-font-probe-consistency.patch`, `virtual-font-host-isolation.patch`, `virtual-font-assets-and-aliases.patch`, `fingerprint-profile-catalog-fonts.patch`, `fingerprint-font-fallback-followup.patch`, `fingerprint-platform-fonts-followup.patch`, `virtual-font-maple-preference.patch` | Verify `components/ungoogled/trace_browser_font_config.*`, the Blink font probe/cache paths, private DirectWrite/CoreText/fontconfig backends, Maple's identity-locked stable release manifest, official/per-file SHA-256 and OFL license, GN staging, `FontContainsCharacter`-based Maple-first non-PUA fallback, and platform fallback files | Font enumeration, `document.fonts`, multi-script text rendering, CJK/emoji/symbol fallback, PUA site-icon preservation, and no host-font leakage |
| `--fingerprint-media-devices` | `fingerprint-profile-catalog-media.patch`, `fingerprint-instance-parameters.patch` | `third_party/blink/renderer/modules/mediastream/media_devices.cc`, `third_party/blink/renderer/modules/webaudio/audio_context.cc`, and `trace_fingerprint::MediaDeviceCounts()` | Enumerated camera/microphone/speaker counts and usable synthetic IDs |
| WebRTC IP handling | `extra/ungoogled-chromium/default-webrtc-ip-handling-policy.patch`, `fingerprint-profile-catalog-core.patch` | Verify the Chromium WebRTC preference/command-line consumer and the profile's forced policy; do not claim privacy from a flag that is never propagated | ICE candidate inspection must show no non-proxied UDP host address |
| `--fingerprint-do-not-track` | `fingerprint-profile-catalog-core.patch`, `fingerprint-profile-catalog-renderer.patch` | Verify the profile parser and the network/renderer header or navigator consumer | `navigator.doNotTrack` and request header behavior |
| `--lang` | Standard Chromium input; no Trace profile ownership | Verify Chromium's normal locale initialization and do not attribute locale selection to the fingerprint catalog | `navigator.language`, `navigator.languages`, and Accept-Language |
| `--fingerprint-region`, `--fingerprint-auto-hardware` | Instance-manager policy only | These must be expanded or removed before Chromium launch; there is no browser runtime implementation to test | Launch command must not contain either management-only switch |
| Trace Browser extension startup settings | `extension-startup-settings.patch` | `chrome/browser/chrome_browser_main.cc`, `chrome/common/chrome_switches.{cc,h}` and the startup preference consumer | Profile extension startup state, without changing fingerprint catalog selection |

The three legacy `--fingerprinting-*` switches are compatibility inputs. They do
not choose platform, version, architecture, GPU, or hardware. Keep them separate
from the central `TraceFingerprintProfile` fields in reports and instance-manager
validation.

The audit report includes every contract entry, including Chromium-standard,
derived, manager-only, and legacy-compatibility inputs. Manager-only inputs must
be absent from Chromium switch declarations; standard inputs are marked as
requiring Chromium-version and runtime review rather than being falsely claimed
as Trace implementations.

## Version Upgrade Gate

Run this gate before triggering a new platform build:

1. Read `chromium_version.txt` and `revision.txt` from the exact Trace commit.
2. Resolve the exact Chromium source commit and the exact platform packaging
   ref. Prefer a packaging tag matching the Chromium version; do not silently
   use platform `master` when its patches target another Chromium version.
3. Prepare a clean or version-matched source tree. Preserve an existing `out`
   directory only when the Chromium version, Trace commit, target architecture,
   and GN args are identical.
4. Apply `patches/series` and platform patches in their declared order. Treat a
   reject, skipped hunk, unexpected target, or fuzz in a shared fingerprint hunk
   as a failure requiring source analysis. Never hide it with `--force` or by
   deleting the reject file.
5. For every row in the parameter map, verify the declaration, propagation,
   consumer, and runtime proof against the new source. Use `rg` on the exact
   source tree and inspect the surrounding implementation, not only patch text.
   Run `.github/scripts/verify-trace-browser-patch-audit.py` with the checked-in
   parameter contract; do not reduce the review to the handful of global anchors.
6. Build at least the native target for each OS. Build the cross target separately
   with its own output directory. A patch that applies on Windows x64 is not
   automatically valid for Windows arm64, Linux, or macOS.
7. Run the browser self-test and, where applicable, a profile report. Check
   navigator, UA-CH, screen, GPU, canvas, audio, media, fonts, timezone, UTC
   offset, DNT, and WebRTC behavior.
   For GPU, require exact equality between the Profile and WebGL1/WebGL2/WebGPU
   observations. Every advertised WebGL extension must be a single name present
   in the runtime intersection and `getExtension(name)` must return non-null;
   extension-gated pnames must retain their native gate. Reject host/software
   markers in a hardware template. An
   managed seed inputs may compose instances without a product count limit only
   from finite, audited GPU tuples and realizable capability subsets; finite
   hashes may collide, so verify repeatability, multi-seed diversity, and
   duplicate-profile detection rather than promising mathematical uniqueness.
   Arbitrary GPU strings or limits are not accepted.
   On Chromium 151 Windows, verify that explicit SwiftShader WebGPU skips the
   host ANGLE D3D LUID, ignores only the generic CPU-adapter blocklist reason,
   and remains at the normal Dawn/WGSL safety level. Verify Blink replaces the
   standard `GPUAdapterInfo` vendor, architecture, device, description, and
   fallback fields from the Profile without enabling developer-only surfaces.
   The hardware-adapter path and non-Windows builds must retain upstream backend
   selection semantics.
8. Record evidence: Trace commit, Chromium version, platform ref, patch order,
   compiler/SDK, build target, self-test output, profile report, and SHA-256.
   Only then publish Release assets.

Patch-order evidence must come from the complete `patches/series` applied to a
clean source baseline. A patch that applies to upstream or to a fully patched
persistent tree can still be invalid at its actual series position. Generate or
refresh it from the exact state after every preceding series entry, validate the
full sequence, and use an isolated patch check only as a diagnostic supplement.
For an unchanged Chromium source identity, a Trace SHA, Trace revision, or
patchset digest change is an audited patch migration and must preserve the
existing Ninja graph and objects.

## Fresh Workspace And Pre-Ninja Audit

Every requested full rebuild must start from a newly recreated workspace. Resolve
the path first and refuse to delete anything outside the approved build root.
For the Windows runner, the approved roots are the physical directories
`E:\tb\wx` and `E:\tb\wa`; they must not be junctions to a longer cache path.
Delete the selected workspace only, recreate it, and then download the platform
checkout, Trace source, Chromium source, and dependencies. A resume operation is
explicitly different and may preserve a version-matched workspace.

After source preparation and patch application, but before Ninja, run the source
audit. It must record and verify:

- the exact Trace version/revision and Chromium source major version;
- every file listed by `patches/series` exists and every declared patch file is
  present;
- every patch target exists in the prepared source tree;
- no patch reject, backup, or failure files (`*.rej`, `*.orig`, `*.failed`) remain;
- the fingerprint declaration, process-propagation, and browser/renderer
  consumer anchors exist in the exact source revision.
- every consumer of a pruned service implementation is covered by the same
  current-GN capability condition, including factories, observers, Pref access,
  enterprise clients, and lifecycle migrations. Run the
  `disabled-service-consumer-boundaries` structural check before Ninja.

The repository Windows workflow performs this gate with
`.github/scripts/verify-trace-browser-patch-audit.py` and writes
`trace-browser-patch-audit.json` under `out/Default`. This report is a source
alignment result, not runtime proof. If it fails, inspect the new source and
either update the hunk, isolate the platform-specific method, or replace the
obsolete implementation. Do not force-apply, ignore rejects, delete reject
files, or claim the parameter is supported until the source audit and later
runtime checks pass.

## Source-Alignment Failure Rules

Stop the build and update the patch when any of these occurs:

- A patch hunk applies only with large offset or fuzz in a fingerprint source.
- A switch exists but has no process propagation or runtime consumer.
- A value changes only a UA string while the corresponding native web API still
  exposes the host value.
- A font, GPU, media, timezone, or screen value is described in Markdown but no
  source path reaches the claimed API.
- An SDK no longer provides a symbol. Preserve the native path when the symbol
  exists and add a guarded compatibility path only for SDKs that lack it.
- A final link reports undefined symbols from a pruned service. Audit and close
  the complete current-version consumer boundary; do not add symbol stubs or
  re-link removed telemetry code.
- A test passes because it reads a synthetic report rather than the browser's
  actual web-visible values.

Do not label a parameter "supported" until the source and runtime evidence pass.
Mark management-only, host-dependent, or intentionally unsupported values
explicitly instead of inventing a browser implementation.
