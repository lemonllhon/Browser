# TodoCheckpoint

- Completed: inspected runtime process/log/private state; traced Designer and Assistant paths; reproduced the shared missing-live-target condition from code and runtime evidence.
- Completed: rejected automatic session startup inside run after authorization review; added explicit `连接页面` using the existing session API.
- Completed: preserved run -> trial preflight -> permit -> Runner ordering and all from-node/resume inputs.
- Completed: added typed fresh-run guidance, lost-page resume/repair guidance, and side-effect assertions.
- Completed: converted all current-scope Assistant pre-submission failures into visible reducer state while preserving stale-scope suppression and post-bind transport semantics.
- Completed: guarded run entry while connection is in progress and disabled visible resume controls.
- Completed: frontend production build, Windows package build, packaged Assistant smoke, diff check, and independent final review passed.
- Active: none.
- Blocked on: none.

## DriftCheck

- Scope: aligned.
- Compatibility: backend preflight, permit, grounding, Runner, and Assistant transport owners are unchanged.
- New owner/fallback: none; the connection action reuses `startRpaDesignerSession`.
- Retired design: hidden session startup from `runWorkflow`.
- Decision: complete.
