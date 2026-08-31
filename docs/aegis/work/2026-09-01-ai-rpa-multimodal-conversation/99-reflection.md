# Reflection

- Reusing the private Assistant store, existing secret boundary, and one image-grant owner kept the feature additive and avoided a second history or authorization system.
- Independent review found expiry, workflow isolation, authorization lifetime, thumbnail, dedupe, and stale-UI gaps that happy-path tests did not expose. Those checks now live at shared boundaries with focused regression tests.
- The deliberate compatibility remainder is the screenshot-only IPC/type adapter. It owns no state and has an explicit removal trigger; all new code uses the generalized image contract.
- Chat is a separate non-mutating path that reuses retained text and selected-image context but never enters patch admission or Runner authority; Create, Modify, and automatic repair keep their existing mutation boundaries.
