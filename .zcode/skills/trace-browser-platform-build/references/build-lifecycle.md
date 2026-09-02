# Build Lifecycle Reference

Use this reference whenever the user asks to pause, continue/resume, or rebuild
Trace Browser from a completely new environment. Select one mode before acting.

## Identity And Checkpoint

The lifecycle identity is the tuple below. A resume is valid only when every
available field matches:

```text
full Trace commit SHA
Chromium version and exact source revision
Trace revision
platform packaging repository SHA
operating system and target architecture
persistent architecture workspace
args.gn/target_cpu and patchset summary
```

Checkpoint evidence should include the platform build run ID, monitor run ID,
active stage, progress JSON when retained, `.ninja_log` size/time, workspace
state report, ACL/permission state where applicable, and completed artifact or
evidence stages. Never put credentials in a checkpoint.

## Mode 1: Pause Build

Pause means stop execution while preserving all reusable state.

1. Inspect the supplied Actions URL. Determine whether it is the real platform
   build or the observation-only progress workflow. Resolve the parent build ID
   from the monitor title/payload when necessary.
2. Cancel the parent platform build. Cancel its progress monitor too; canceling
   only the monitor does not stop Ninja.
3. Poll until both runs are `completed/cancelled`. A submitted cancellation is
   not yet a completed pause.
4. Verify the selected workspace has no remaining source-preparation, Ninja,
   compiler, linker, packaging, or audit process. If GitHub is already
   cancelled but a process remains, verify its full command line belongs to the
   selected workspace before terminating only that process tree.
5. Capture the lifecycle identity and checkpoint evidence. Confirm source,
   download cache, toolchains, `out/<config>`, `.ninja_log`, `.ninja_deps`,
   objects, packages, and reports still exist.

Do not delete files, reset source, rewrite `args.gn`, unregister the runner, or
create a new build while pausing.

## Mode 2: Resume Build

Resume means continue the same lifecycle identity from its earliest unfinished
stage.

1. Read the previous checkpoint and current workspace state. Resolve the source
   as a full 40-character SHA and verify version, Trace revision, packaging SHA,
   platform, target architecture, and workspace before starting anything.
2. Reject a moved branch, changed source SHA, different target CPU, missing
   Ninja state after compilation began, or mixed architecture output. Stop for
   diagnosis; do not clean automatically.
3. Dispatch only the interrupted platform/architecture using a unique recovery
   tag or manual dispatch that points to the same full SHA. Do not rerun already
   successful architectures.
4. Let idempotent identity, source, parameter, pruning, GN, dry-run, permission,
   and toolchain checks run. They may verify or repair a proven missing host
   input, but must not redownload complete source, rebuild complete LLVM/Rust,
   replay already-valid patches, refresh source timestamps, or replace target
   Ninja output.
5. Continue only the unfinished stage:

| Interrupted stage | Resume action |
|---|---|
| Source/dependency download | Continue verified partial transfer/extraction |
| Source patch/audit | Repair the exact issue in place and rerun audits |
| Ninja compile/link | Invoke direct Ninja on the retained graph |
| Packaging | Repackage from retained browser outputs |
| Runtime/binary/network verification | Rerun only incomplete evidence gates |
| Artifact or Release upload | Use retained artifact or publish-only mode |

6. Prove incremental continuation using the original `.ninja_log`, unchanged
   architecture workspace, retained object files, and new log growth. Ninja's
   visible counter may restart at `[1/<remaining>]` for a new invocation; that
   is not a full rebuild when the denominator is the remaining graph and the
   old `.ninja_log`/objects are retained.

For same-host cross-architecture recovery, immutable host tools may be reused
only under the exact identity checks in the platform reference. Target
`args.gn`, Ninja files, objects, packages, and evidence never cross architecture
workspaces.

## Reboot And Power-Loss Truth Check

After a self-hosted runner loses power, GitHub may temporarily leave the old job
as `in_progress` even though the machine has restarted. Determine reality from
both control plane and host evidence:

1. Record host boot time and compare it with the old job start, latest Worker
   log entry, and `.ninja_log` mtime.
2. Require an active `Runner.Worker` plus the architecture's Ninja/compiler
   process before calling the job active. `Runner.Listener` alone only proves
   that the service restarted and is ready for a new job.
3. Query the repository runner record. `online` and `busy=false` together with
   no Worker/Ninja process proves the old job is not executing even if its page
   still says `in_progress`.
4. Verify the exact architecture workspace still has `build.ninja`,
   `.ninja_log`, `.ninja_deps`, objects, source identity, patchset digest, and
   `args.gn` target CPU. Do not rewrite or clean any of them.
5. Wait for the disconnected run to become `failure/cancelled`, or cancel it
   and poll to completion. Its progress-monitor run is observational and may
   already have failed independently.
6. Push a unique recovery tag or dispatch only the interrupted architecture at
   the same full Trace SHA. Confirm `resume=true`, platform checkout reuse,
   source/toolchain audit reuse, direct Ninja, and growth of the original
   `.ninja_log`.

A reboot cannot resume the same GitHub Worker process. Recovery is a new Actions
run over the retained workspace, not a new source build.

## Mode 3: Clean-Room Rebuild

Clean-room rebuild means a wholly new selected platform/architecture workspace.
It is destructive and requires an explicit user request such as “全新构建”,
“全量重新构建”, or “删除旧工作区后重新下载”. Ambiguous “重试” or “重新跑”
means resume, not clean-room.

1. Resolve and report the exact platform, architecture, full source SHA/version,
   approved build root, and selected workspace. A full platform rebuild uses one
   separate new workspace per architecture.
2. Confirm the selected build and monitor are stopped and no process uses that
   workspace.
3. Resolve the physical absolute path. Reject an empty/root path, runner `_work`,
   repository checkout, parent containing other architectures, junction,
   symlink, or any path outside the approved build root.
4. Record a destruction manifest containing identity, selected path, existing
   state files, `.ninja_log` metadata, and caches that will be removed.
5. Delete only the verified selected architecture workspace. Do not remove the
   Actions runner installation, OS SDK/Visual Studio/Xcode packages, another
   architecture, published artifacts, or the main Trace source repository.
6. Recreate the empty workspace and configure required ownership/ACLs before it
   becomes populated. For a strict clean-room request, do not import source,
   target output, toolchain, or download cache from an old/sibling workspace.
7. Download the exact source and dependencies once, lock all SHAs, apply the
   current patch series, and perform version-aware source/parameter/pruning/
   telemetry audits before GN and `ninja -n`.
8. Start real Ninja only after every preflight gate passes. Build the native
   architecture first and the other architecture in its own clean workspace.

The clean-room permission ends as soon as the new source/download state exists.
After that point, a patch error, compile error, network interruption, reboot,
cancellation, packaging failure, or verification failure must use Mode 2 and
preserve the new state. Never interpret “clean-room rebuild” as permission to
delete and restart on every retry.

## Mode Selection Examples

| User intent or condition | Mode |
|---|---|
| “先暂停，后面恢复” | Pause, then Resume |
| Power/network loss, compiler error, canceled job | Resume |
| Branding/patch/source fix with same Chromium identity | Resume |
| Packaging, audit, or Release upload failure | Resume unfinished stage |
| “最新源码，全新的环境，旧工作区删除” | Clean-room rebuild |
| Different Chromium source identity explicitly requested | Clean-room rebuild for selected architectures |
