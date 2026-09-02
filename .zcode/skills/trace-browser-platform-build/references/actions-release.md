# Actions, Release, And Progress Reference

Use this when the task is about GitHub Actions, trigger tags, queued jobs, progress monitor, artifact recovery, or Release assets.

## Workflows

- `Trace Browser Patch Release`: publishes patchset/config artifacts only; it does not compile Chromium.
- `Trace Browser Platform Binary Release`: builds real browser binaries through platform packaging repositories.
- `Trace Browser Build Progress`: monitors a running platform/architecture build; it does not compile by itself.

## Trigger Tags

Use unique annotated tags:

```bash
git tag -a browser-build-all-149.0.7827.200-3-r1 -m "Build all Trace Browser desktop binaries"
git push origin browser-build-all-149.0.7827.200-3-r1
```

Targeted recovery tags:

```bash
git tag -a browser-build-linux-149.0.7827.200-3-rerun1 -m "Build Trace Browser Linux binaries"
git tag -a browser-build-windows-149.0.7827.200-3-rerun1 -m "Build Trace Browser Windows binaries"
git tag -a browser-build-macos-149.0.7827.200-3-rerun1 -m "Build Trace Browser macOS binaries"
git push origin <tag>
```

`browser-build-*` tags are build triggers, not Release tags. The real Release tag is `trace-browser-<chromium_version>-<revision>`.

## Manual Dispatch

Use `gh workflow run trace-browser-platform-release.yml` or the GitHub Actions UI. Recommended fields:

```text
release_tag = trace-browser-149.0.7827.200-3
trace_ref   = <full source commit SHA preferred>
build_linux/build_windows/build_macos = true/false
linux_arch   = all|x64|arm64
windows_arch = all|x64|arm64
macos_arch   = all|x86_64|arm64
```

For single-architecture recovery, set only that platform true and choose the failed arch. Do not rebuild successful architectures unless needed.

## Queue Diagnosis

`queued` means no matching runner has accepted the job. Check:

- Runner is online in repository Settings -> Actions -> Runners.
- Runner labels include `self-hosted`, OS label, automatic architecture label, and `trace-browser-build`.
- Runner service is running and can reach GitHub.
- The job is not waiting for another serial architecture on the same platform.

Re-pushing tags will not fix missing runner labels or offline services.

## Release Publishing

Use two repositories with separate identities:

```text
Private build/Actions/artifacts: lemon-casino/CompileChromium
Public formal Releases/tags:    lemon-casino/chromium
```

The publish job may supplement an existing non-immutable public Release.
Artifact backfill always queries the private build repository. Every
`gh release view/create/upload/edit` command must explicitly target the public
repository.

The public repository `main` contains only `README.md`. Before creating or
supplementing a Release, resolve public `main` and any existing Release tag to
a full commit SHA and require its complete recursive tree to contain exactly
that one README blob. Create new Releases with the public `main` SHA as
`--target`, never with the private build SHA. This keeps GitHub's automatic
Source code archives README-only.

The private source identity is enforced separately:

```text
release_tag = trace-browser-<chromium_version.txt>-<revision.txt>
trace_ref   = full 40-character CompileChromium build SHA
```

Do not infer `trace_ref` from the public Release tag. Recover it from the
original Actions run, the SHA-bound Artifact name, Release notes, or audit
evidence.

`TRACE_BROWSER_RELEASE_TOKEN` is mandatory because a workflow
`GITHUB_TOKEN` cannot publish to another repository. Store the secret in
private `CompileChromium`; do not add a fallback. It needs:

```text
lemon-casino/CompileChromium: Actions read, Contents read
lemon-casino/chromium:        Contents read and write
```

Never store tokens in docs, source, logs, or command history.

If only Release publication fails, use `publish_only=true` with the original
private full SHA and every platform build toggle false. Reuse retained
artifacts; do not reserve a self-hosted runner or rerun source preparation,
LLVM, GN, or Ninja.

## Artifact Names

Artifacts are bound to the resolved source SHA:

```text
trace-browser-linux-x64-<source_sha>
trace-browser-linux-arm64-<source_sha>
trace-browser-windows-x64-<source_sha>
trace-browser-windows-arm64-<source_sha>
trace-browser-macos-x86_64-<source_sha>
trace-browser-macos-arm64-<source_sha>
```

The publish job can backfill missing architecture assets from unexpired artifacts with the same full `source_sha`. Old generic artifact names require manual source verification.

## Progress Monitor

Each active architecture emits one progress context and usually one progress workflow run:

```text
linux-x64/linux-arm64
windows-x64/windows-arm64
macos-x86_64/macos-arm64
```

If progress dispatch returns `HTTP 404`, it usually means the progress workflow is not present on the default branch or dispatch is unavailable. Newer scripts should warn and continue; the platform build can still proceed.

Check the platform job for real compile errors. The monitor only reports progress.

After a runner reboot, the platform page can lag behind the host. Use the host
truth check in `build-lifecycle.md`: `Runner.Listener` proves only service
availability, while `Runner.Worker` plus the target Ninja process proves active
execution. Compare boot time, Worker-log tail, `.ninja_log` mtime/size, and the
GitHub runner `busy` flag before deciding whether to wait or dispatch a resume.
Never create a second run while a real Ninja process for that workspace remains.

## Pause And Resume

The `Trace Browser Build Progress` run is observation-only. Its title contains
the parent build run ID, for example `Trace Browser progress · windows-arm64 ·
build 31639980568`. Canceling that monitor does not stop the self-hosted runner
or Ninja.

When the user asks to pause:

1. Read the monitor title or dispatch payload and resolve the parent platform
   build run ID.
2. Cancel the parent platform build. Cancel the monitor as well so it does not
   keep polling a stopped build.
3. Wait until both runs report `completed/cancelled`; do not assume the cancel
   request has taken effect while either still says `in_progress`.
4. On the self-hosted runner, confirm no Ninja, compiler, linker, packaging, or
   source-preparation process for that architecture remains.
5. Record the architecture, full source SHA, workspace path, progress JSON,
   `.ninja_log` size/time, and whether the ACL stamp and workspace state exist.

To resume, dispatch only the paused platform/architecture from the same full
source SHA. Use its existing persistent workspace and let preflight prove the
identity before entering direct Ninja. A new unique trigger tag may start the
recovery run, but it must point to the same SHA. Do not use a moved branch,
delete the workspace, rerun successful architectures, or treat a new Actions
run number as a new source build.

For a successful platform completion, distinguish four independent results:

1. target-architecture binary/package verification;
2. native runtime, profile, binary, and network evidence where executable on
   the host, or an explicit cross-build runtime-verification skip record;
3. Actions artifact upload bound to the full source SHA;
4. final Release package plus architecture SHA-256 manifest.

Do not call a platform complete from Ninja success or artifact upload alone.
