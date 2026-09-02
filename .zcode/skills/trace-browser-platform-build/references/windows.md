# Windows Build Reference

Use this for Windows self-hosted runner setup, Windows x64/arm64 builds, Visual Studio failures, long paths, and resume behavior.

## Boundaries

- Windows runner produces Windows `.exe` installer and `.zip`.
- An X64 Windows runner builds `x64` first, then `arm64`; an ARM64 runner reverses the order.
- Do not try to build Linux/macOS release packages on Windows for this workflow.

## One-Click Setup

From a repo checkout:

```powershell
.\scripts\trace-browser-one-click-windows.cmd
```

The script installs or checks Git, Python 3.11, 7-Zip, PowerShell, Visual Studio Build Tools, enables long paths when admin, invokes `.github\scripts\setup-windows-self-hosted-runner.ps1`, and can optionally dispatch a Windows-only build.

Registration token rules:

- Get it from GitHub -> Settings -> Actions -> Runners -> New self-hosted runner.
- It is short-lived and repository-specific.
- Paste only into the script prompt or a temporary process environment variable.

## Required Tools

- Visual Studio 2022 or Build Tools 2022.
- MSVC v143 x64/x86 tools and ARM64 tools if building arm64.
- Windows 10/11 SDK with x64 and ARM64 libraries.
- ATL/MFC components for both target architectures.
- Git for Windows with long paths enabled.
- Python 3.11 and `python3.exe` shim when needed.
- 7-Zip.

Common checks:

```powershell
git --version
python --version
python3 --version
where.exe cl
where.exe 7z
git config --global core.longpaths true
```

Enable Windows long paths:

```powershell
New-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Control\FileSystem" -Name LongPathsEnabled -Value 1 -PropertyType DWORD -Force
git config --global core.longpaths true
git config --system core.longpaths true
```

## Persistent Paths

Typical paths:

```text
C:\actions-runner-compilechromium-win
E:\tb\wx
E:\tb\wa
E:\tb\temp
```

Windows keeps Chromium checkout and `out\Default`, so reruns can resume Ninja compilation. Preserve these directories unless deliberately doing a clean rebuild.

## LLVM Recovery Boundary

Run `.github\scripts\ensure-windows-llvm-toolchains.py` after restoring the
checked Rust archives and verifying the existing filtered LLVM source, but
before bindgen, `build.py --ci`, GN, pre-Ninja audit, or real Ninja.

Treat these as independent toolchains:

```text
Browser compiler LLVM:
  build\src\third_party\llvm-build\Release+Asserts
  required: bin\clang-cl.exe, bin\lld-link.exe, bin\llvm-ar.exe, bin\llvm-lib.exe

Rust/bindgen host LLVM:
  build:   build\src\third_party\rust-toolchain-intermediate\llvm-host-build
  install: build\src\third_party\rust-toolchain-intermediate\llvm-host-install
  config:  CMakeCache.txt, build.ninja
  required install outputs: bin\llvm-config.exe, bin\libclang.dll,
                            bin\clang-cl.exe, bin\lld-link.exe
```

Recovery decision table:

| State | Required action |
|---|---|
| Browser LLVM complete | Probe `clang-cl --version`; do nothing else |
| Browser LLVM incomplete | Restore the complete current `[llvm]` archive from `build\download_cache` after verifying the `downloads.ini` checksum |
| Host config missing, build or install root exists | Run current patched `tools\clang\scripts\build.py --preserve-build --configure-only` with the same build/install roots |
| Host install outputs missing, config valid | Run only current CMake graph `--target install --parallel <jobs>` |
| Host config and install outputs complete | Do not configure, build, or install host LLVM |
| Both host build and install roots absent | Stop; never convert recovery into a clean LLVM build |
| Only bindgen missing | Run only `build_bindgen.py --skip-checkout --skip-test --preserve-build` |

Before applying host recovery during a cross-architecture build, run
`.github/scripts/reuse-windows-host-toolchain.py`. It searches sibling Windows
workspaces and reuses LLVM source/install and host Rust/bindgen only when the
full Chromium commit, Trace revision, and `CLANG_REVISION` are identical and all
required outputs are complete. It never links `out/Default` or target packages.
A complete linked host install is usable without copying the donor's 33 GB
`llvm-host-build` graph; a partial destination is a hard stop.
The native workspace may donate host-executed LLVM/Rust/bindgen tools, source
archives, and immutable checked download-cache objects. Never donate target
`args.gn`, `build.ninja`, `.ninja_log`, target objects, generated target files,
packages, architecture evidence, or ACL stamps. Keep `wx` and `wa` isolated and
record every accepted donor path and identity in the reuse report.
Pass `--arm` to the platform `build.py` for a fresh ARM64 checkout. For an
existing checkout, materialize and audit `args.gn` from the current platform
flags before generated-input recovery; never infer the target CPU from an asset
name.

After patch replay, run `trace-browser-prune-audit.py --repair-from-git` against
the effective workspace pruning list. It must derive every deleted compiled
input still referenced by the current GN graph, verify the object in the same
Chromium HEAD, restore only those reported paths, remove them from the effective
list, and record initial/repaired/final sets. Never add a fixed filename
exception or use this repair to redownload Chromium, rebuild LLVM, or touch the
target architecture's Ninja state.

Use the current machine's `vcvars64.bat`, Python, CMake cache, and dynamically
resolved paths. Preserve `.ninja_log`, `.ninja_deps`, `CMakeFiles`, browser
`out\Default`, objects, and caches. Host bootstrap must be guarded by
`--trace-rust-host-bootstrap` and must skip pinned-clang download so it cannot
remove or replace browser LLVM. The JSON report must record initial/final
missing files, whether configuration was regenerated, whether install resumed,
the configured install prefix, browser archive digest, and final tool versions.

## Source Replay Guard

Run the complete current source audit before any patch replay. If it passes,
`replay-windows-source-patches.py` must return `replayed=false` even when the
Trace SHA changed, an old report failed, or `--force` was supplied. Current
source evidence is authoritative. Replay is allowed only after the current
audit proves misalignment, and it must preserve `out\Default` and download
caches.

## Generated Commit Headers

`ensure-windows-generated-build-inputs.py` must execute unconditional
`lastchange.py` hooks exactly as current `DEPS` spells them, from the checkout
root above `src`. Preserve `src/...` for `--header`, `--revision`, and output
arguments. Passing an absolute `E:\...` header path makes Chromium 151 derive an
invalid guard such as `E:_TB_...`, which can hide `SKIA_COMMIT_HASH` or
`DAWN_COMMIT_HASH` during compilation. Validate the include guard and requested
macro immediately after each generated header. Repair by regenerating those
inputs and compiling only the failed Ninja target; do not clean `out`.

## Frequent Failures

- Filename too long: enable OS and Git long paths; prefer short E: workdir.
- `detected dubious ownership`: service user differs from the owner of the selected persistent `E:\tb\wx` or `E:\tb\wa` workspace; register only the physical workspace, Trace submodule, Chromium source paths, `build\src\uc_staging` tool Git repos such as `depot_tools`, `gn`, and gsutil, plus existing gclient nested Git repos under `build\src` with Git `safe.directory`, and preserve the cache.
- `No supported Visual Studio can be found`: install VS Build Tools and ensure `vswhere` detects it; set `vs2022_install` only when needed.
- `set_appcontainer_acls.py` reports `Access is denied`: preserve the target
  `out\Default` and `.ninja_log`. Run the one-click setup as Administrator so
  `ensure-windows-appcontainer-acl.ps1` grants and verifies inheritable
  read/execute access for restricted AppContainer SID `S-1-15-2-2` on the
  dynamic build root, architecture workspaces, and existing output. The
  workflow must verify this before Ninja. Never bypass Chromium's ACL target or
  clean the output directory.
- On a non-English Windows host, never decide whether the restricted
  AppContainer ACL exists by matching localized `icacls` account text. Inspect
  the stable SID/SDDL ACE and require allow + read/execute + object/container
  inheritance. Patch the current Chromium helper to use SID-based detection
  when its upstream implementation depends on an English account name.
- Do not add an inheritable ACL to a populated common root if that would walk
  every existing source/object file. For a new empty build root, set the ACL
  before creating descendants. For an existing workspace, repair and verify
  only the selected architecture boundary or `out\Default`, generate the ACL
  stamp, and resume the unchanged Ninja graph.
- Missing `atldef.h`, ATL/MFC, SDK libs, or target `cl.exe`: install individual VS components for x64 and ARM64.
- `The expected Chromium command-id hunk was not found`: normalize `windows-fix-command-ids.patch` to the Chromium 149 command-id layout and rerun the same Windows architecture.
- `depot_tools.patch` fails on `gclient.py`, `gclient_scm.py`, or `gsutil.py`: upstream `depot_tools` main moved; normalize `ungoogled-chromium\utils\depot_tools.patch` before `build.py` and rerun the same Windows architecture while preserving its selected `E:\tb\wx` or `E:\tb\wa` workspace.
- `fingerprint-platform-fonts-followup.patch` hunk #1 fails on `components/embedder_support/user_agent_utils.cc`: old UA follow-up context was too weak; anchor the two UA follow-up hunks at the stable tails of `ApplyTraceBrowserBrand(...)` and `TraceBrowserPlatformVersion()`, then rerun the same architecture.
- `third_party/node/node_modules` GCS download fails with `DownloadGoogleStorage()` and `The system cannot find the path specified`: ensure Windows `utils/clone.py` prepends `build\src\uc_staging\depot_tools` and `.cipd_bin` to `PATH`/`Path` so `gsutil.py`/`vpython3.bat` can find CIPD.
- Runner/job network errors after proxy change: stale `.env` runner proxy can break job pickup, log upload, or status renewal; remove or update it.
- Download or unpack collisions in persistent workdir: workflow should clean known unpack targets idempotently; inspect current helper scripts before manual deletion.
- `Temporary unpacking directory already exists` for WebAuthn or Dawn Go under `third_party\dawn\tools\golang\windows-amd64|windows-arm64`: prior source preparation left partial unpack output; update the workflow so the Windows build.py patch cleans those download output directories before unpacking and rerun the same architecture.

## Verified Completion Pattern

Use the proven Windows sequence as the platform reference implementation:

1. An X64 host builds `x64` natively in `E:\tb\wx`, then builds `arm64` in
   `E:\tb\wa`. Keep the jobs serial so both targets do not compete for the same
   host RAM, disk, and Visual Studio installation.
2. The ARM64 workspace may reuse only identity-verified immutable host tools and
   cached downloads from x64. It must generate its own `args.gn`, Ninja graph,
   `.ninja_log`, objects, packages, and architecture evidence.
3. A compile failure resumes direct Ninja in the same architecture workspace.
   Host LLVM, bindgen, ACL, generated-input, source-pruning, packaging, and
   Release failures recover only their incomplete stage.
4. Validate PE architecture from the packaged executable, not the filename.
   Native x64 runs L3 runtime/network evidence; ARM64 cross output records the
   intentional native-runtime skip and still passes architecture, binary,
   packaging, and SHA-256 gates.
5. The final Windows Release contains, per architecture, a branded installer,
   branded portable ZIP, and `SHA256SUMS-windows-<arch>.txt`. The ZIP has one
   safe top-level directory equal to its `TraceBrowser_...` filename stem.

This completion pattern is version-independent. Re-audit current Chromium and
platform scripts on every upgrade rather than copying version-specific hunk
locations or fixed dependency names.

## Local Reproduction

When Actions hides the real failure, rerun the platform script from the persistent platform root and capture logs. Preserve the same Python, temp, VS, and working directory settings used by Actions.

Do not run destructive cleanup against `E:\tb\wx` or `E:\tb\wa` without
verifying the exact absolute path and receiving explicit clean-room approval.
