# Linux Build Reference

Use this for Linux self-hosted runner setup, Docker Buildx, Debian/Ubuntu dependency issues, Linux x64/arm64 builds, network recovery, and Linux Release assets.

## Boundaries

- Linux runner produces Linux `.AppImage` and `.tar.xz`.
- X64 Linux runner builds `x64` first, then `arm64`; ARM64 runner reverses the order.
- Docker Buildx is used for Linux packaging and cross-architecture Linux targets. It does not produce official Windows or macOS artifacts.

## One-Click Setup

From a repo checkout:

```bash
bash scripts/trace-browser-one-click-linux.sh
```

Useful options:

```bash
bash scripts/trace-browser-one-click-linux.sh --platform-root "$HOME/trace-browser-actions" --dispatch-build --linux-arch all
bash scripts/trace-browser-one-click-linux.sh --skip-dependency-install --restart-service
```

The script installs apt prerequisites, Docker, Buildx, configures root runner mode when run as root, invokes `.github/scripts/setup-unix-self-hosted-runner.sh`, optionally sets `TRACE_BROWSER_LINUX_PLATFORM_ROOT`, and can dispatch Linux-only workflow runs with `gh`.

## Minimal Dependencies

On Debian/Ubuntu:

```bash
apt-get update
apt-get install -y ca-certificates curl git tar xz-utils python3 python3-pip jq gnupg sudo
curl -fsSL https://get.docker.com | sh
systemctl enable --now docker
docker info
docker buildx version
```

If a non-root user was just added to the docker group, log out/in before rerunning. If running as root on a dedicated build VM, set `RUNNER_ALLOW_RUNASROOT=1`.

## Persistent Paths

Typical Linux platform directories:

```text
~/trace-browser-actions/chromium-platform-linux-x64
~/trace-browser-actions/chromium-platform-linux-arm64
```

Each architecture gets its own platform checkout, Chromium source, toolchain,
`out/Default`, and Ninja state. Do not reuse x64 and arm64 directories
interchangeably. They may share a version-scoped download cache containing the
same verified Chromium archive, Maple Font, and other immutable downloads.
Mount that shared host directory explicitly at `/repo/build/download_cache` in
the build container. Do not symlink `build/download_cache` to an absolute host
path outside `/repo`; the target is invisible in the container and becomes a
dangling link.

Before a clean-room rebuild, stop the runner and verify that no Runner.Worker,
Ninja, compiler, or Buildx build is active. Resolve every deletion target, prove
it is a physical directory under the approved persistent root, and write a JSON
manifest containing path, size, source identity, and `.ninja_log` evidence.
Delete only the approved old architecture workspaces and inactive Trace-specific
Buildx state. Preserve the runner installation, unrelated images/volumes, and
the manifest. Restart the runner and verify it is online before dispatch.

## Resume Behavior

Linux persists the full source and Ninja workspace. A fresh architecture runs
Docker `prepare-only` once. `.trace-browser-linux-source-patch-state.json`
records Chromium version, architecture, platform SHA, Trace provenance, and the
semantic digest of pruning, patches, domain substitutions, and GN flags.

On exact-identity retries, skip source download and toolchain preparation, then
run source/pruning audits, `gn gen`, and `ninja -n` before direct Ninja. On an
explicit same-Chromium patch migration, update only the retained Trace metadata
checkout. Restore current patch targets from the exact checked Chromium lite
archive, preserve nanosecond mtimes for byte-identical targets, reapply patches
and domain substitution, and keep `out/Default` and `.ninja_log`. Reuse complete
host LLVM/Rust/GN; do not rewrite unchanged `args.gn`.

Persist `prepared`, `built`, and `packaged` phases. `prepared` may have no
`.ninja_log`; `built` and `packaged` require it. A runtime, package, upload, or
Release failure must skip the completed browser compile. If download fails,
preserve `.partial` files and resume the same architecture.

Run the complete pre-Ninja audit inside the same `chromium-builder` image used
for Linux preparation and compilation. A minimal Debian host does not need the
container's `pkg-config`, sysroot tools, or build Python installed globally.
Mount the persistent platform directory at the same `/repo` path for `gn gen`,
`ninja -n`, and real Ninja; a host-only GN failure after container GN succeeded
is an audit-environment defect, not a reason to change source or rebuild tools.

Before the graph dry-run, restore the DevTools esbuild host executable with
`ensure-devtools-esbuild.py` inside that container. Derive its CIPD package and
version from the current DevTools `DEPS`, select the actual Linux host CPU even
for a cross target, use the version-scoped shared CIPD cache, and validate the
binary version. Never substitute the JavaScript launcher or hard-code a package
version.

Also run `ensure-devtools-rollup-native.py` before real Ninja because `ninja -n`
cannot detect Node modules loaded dynamically by an action. Parse Rollup's
package metadata and the current DevTools lockfile, select the actual Linux host
CPU and libc, verify the locked SRI, cache the tarball in the version-scoped npm
cache, and probe `rollup/dist/native.js` with Chromium's Node. Restore only the
matching `node_modules/@rollup` package; never run a broad npm install or remove
the retained module tree.

Run native Linux runtime/profile/network evidence inside that same build image.
The output may be correctly linked even though a minimal Debian host lacks
NSS, GTK, GBM, audio, or other runtime libraries. Allocate enough container
shared memory for headless Chromium and use the audit tool's `/proc/net/tcp*`
socket-inode fallback when the image has neither `ss` nor `lsof`. Keep
`--no-sandbox` scoped to the isolated audit container. When the workspace state
is already `built`, retry only evidence, packaging, collection, and publishing;
never rerun Ninja to repair a host runtime dependency failure.
The network report may record `/workflow/...` because it is created inside the
container. Release-evidence aggregation runs on the host and must receive the
host-visible `dist/linux/trace-browser-profile-evidence-*.json` through an
explicit `--profile-report`; use the path embedded in old network reports only
as a backward-compatible fallback. Apply the same explicit-path contract to
Windows and macOS so evidence handling is platform-independent.
For a new Trace SHA, the workflow may retain that `built` phase only when the
Linux source-patch/flags state, Chromium/revision/architecture, Maple asset, and
app-icon content identities are all unchanged. Record this as a post-build
migration, update provenance, and skip prepare-only and real Ninja. A change in
any of those semantics requires the normal patch-migration gates and
incremental Ninja.

When a user says the job is stuck, determine whether it is:

- downloading: curl output, `.partial` file size growing, no Ninja count yet.
- compiling: Ninja lines such as `[123/30383] CXX ...` or progress JSON target points to `CXX`.
- queued: no matching runner accepted job yet.

## Recovery Dispatch

For Linux-only recovery with `gh`:

```bash
gh workflow run trace-browser-platform-release.yml \
  --repo lemon-casino/CompileChromium \
  --ref <workflow_ref> \
  --raw-field release_tag=trace-browser-151.0.7922.108-2 \
  --raw-field trace_ref=<source_sha> \
  --raw-field build_linux=true \
  --raw-field linux_arch=arm64 \
  --raw-field build_windows=false \
  --raw-field windows_arch=all \
  --raw-field build_macos=false \
  --raw-field macos_arch=all
```

Use `linux_arch=x64` or `arm64` to recover only the failed target.

## Frequent Failures

- Docker daemon inaccessible: start Docker, fix group membership, or run as root on a dedicated VM.
- Buildx missing: install Docker Buildx plugin or upgrade Docker.
- Permission errors in persistent root: chown platform root to runner user, or run the dedicated runner consistently as root.
- Network reset while downloading Chromium archive: rerun same architecture and preserve `build/download_cache`.
- Patch migration must never run the generic platform checkout reset. Update only the retained Trace checkout, replay the semantic source stage, and retain source/object mtimes where content is unchanged.
- If Debian GNU `patch` rejects a combined hunk even though its normalized old
  lines exactly match the prepared source and `git apply --check` succeeds, do
  not switch the whole 131-patch pipeline to another patch engine. Regenerate
  that patch as small semantic hunks with context on both sides, then require an
  actual GNU `patch --dry-run` against the retained Linux source. Preserve the
  behavior and all supported platform branches; line-number-only edits or
  deleting the reject are not acceptable.
- A failed source replay leaves
  `.trace-browser-linux-source-patch-in-progress`. On the next same-version
  run, recover only dynamically enumerated patch targets from the verified
  cached lite archive, then replay the current series. Keep the shared archive,
  the rest of the 8+ GB source tree, toolchains, `out/Default`, and Ninja state.
- The recovery sandbox must use the same GNU `patch` matching semantics and
  patch-root order as the real Portable Linux wrapper. Do not add private
  `--fuzz=0` behavior that makes recovery reject a sequence accepted by the
  real source preparation; zero reject artifacts and the post-apply source
  audit remain mandatory.
- Validate the combined shared plus Portable Linux series, not each patch root
  only. When a locked platform patch is strictly superseded by a shared patch,
  remove it from the effective platform `series` only after checking its exact
  target and old/new semantics and emit a reconciliation report. Any upstream
  semantic drift must fail closed.
- Chromium's packaged Rust toolchain may contain `Cargo.toml.orig` dependency
  metadata under `third_party/rust-toolchain/lib/rustlib/src/rust/library/vendor`.
  The source audit may allow only that exact generated root (and the other
  declared Cargo vendor roots) when a sibling `Cargo.toml` exists. Never relax
  `.rej`/`.failed` checks or allow arbitrary source `.orig` files. An audit-only
  fix must resume the prepared source/toolchain/GN state without redownloading.
- If a workspace says `built` or `packaged`, require the expected binaries and `.ninja_log`; fail closed instead of silently recompiling or hiding missing assets.
- Release job can publish Linux x64 while Linux arm64 still fails only if using explicit single-arch recovery; default `all` mode waits for both selected Linux architectures before publishing that platform.
- Portable Linux may emit `<version>-<trace>-x86_64` while other wrappers use
  `.<packaging>` or `_` after the Trace revision. Collect packages through the
  central identity parser rather than fixed shell suffix checks. When AppImage
  and tar.xz already exist and the state is `packaged`, a collection/name/upload
  repair must reuse them and skip `docker-package.sh` as well as Ninja.
