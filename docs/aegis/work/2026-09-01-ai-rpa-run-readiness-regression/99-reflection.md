# Reflection

- The initial assumption that a `可启动` profile justified hidden startup inside a run was wrong: the authorization plan requires preflight before any run-side browser/session startup.
- The smallest safe behavior is an explicit readiness action that reuses the existing session API; execution remains untouched.
- Assistant generation needed one pre-submission error boundary, not collector-specific handling at each call site.
- Resume and repair are pinned to prior page state; replacing their target is unsafe, so their recovery is a full rerun.
- No ADR is required because authorization/Runner ownership and permit order did not change.
- Residual gap: the newly packaged binary still needs a real-profile UI smoke after deployment; the currently running installed executable remains the old build.
