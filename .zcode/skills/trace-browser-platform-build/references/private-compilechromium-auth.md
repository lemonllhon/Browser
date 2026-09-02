# Private CompileChromium Runner Authentication

Use this reference when a Linux or macOS self-hosted runner must clone or
fetch private `lemon-casino/CompileChromium`. This is separate from the
`TRACE_BROWSER_RELEASE_TOKEN` used by the GitHub-hosted Release publish job.

## Preferred identity

Create one dedicated SSH key per personal runner and register only its public
key on `lemon-casino/CompileChromium` as a read-only Deploy key:

```bash
ssh-keygen -t ed25519 \
  -f "$HOME/.ssh/id_ed25519_compilechromium" \
  -C "trace-browser-<linux-or-macos>-<runner-name>"
ssh-keygen -lf "$HOME/.ssh/id_ed25519_compilechromium.pub" -E sha256
```

The key may be passphrase-protected when the runner service has a managed
`ssh-agent`. For an unattended, user-owned build machine, a dedicated
read-only Deploy key with no passphrase can be acceptable only when the host
account and file permissions are controlled. It must not be a general-purpose
personal GitHub account key.

If the user intentionally reuses an existing local key on their own Linux or
macOS machines, transfer only the selected key pair through a private,
encrypted administration channel. Verify the public-key SHA-256 fingerprint on
both sides, do not copy the whole `.ssh` directory, and do not print or paste
the private key into a terminal transcript, issue, workflow, or chat. Replace
the reused key with a dedicated Deploy key when practical and revoke it if the
runner host or staging channel was exposed.

## Runner installation

The key must be installed for the same OS account that runs the Actions runner
service. On each runner:

```bash
install -d -m 700 "$HOME/.ssh"
chmod 600 "$HOME/.ssh/id_ed25519_compilechromium"
chmod 644 "$HOME/.ssh/id_ed25519_compilechromium.pub"
```

Verify the GitHub host key against GitHub's published fingerprints before
installing it. Keep host-key checking enabled; do not use
`StrictHostKeyChecking=no` or accept an unverified `ssh-keyscan` result:

```bash
ssh-keygen -F github.com -f "$HOME/.ssh/known_hosts"
```

Configure a dedicated alias so the workflow cannot accidentally use another
identity:

```sshconfig
Host github.com-compilechromium
    HostName github.com
    HostKeyAlias github.com
    User git
    IdentityFile ~/.ssh/id_ed25519_compilechromium
    IdentitiesOnly yes
```

The private repository URL used by Linux/macOS build jobs is:

```text
git@github.com-compilechromium:lemon-casino/CompileChromium.git
```

After changing the key, SSH config, `HOME`, or `known_hosts`, restart the
runner service. A shell test from an administrator account is not sufficient
when the service runs as another user.

## Preflight verification

Run the real read-only Git operation as the runner account before source
preparation:

```bash
git ls-remote \
  git@github.com-compilechromium:lemon-casino/CompileChromium.git HEAD
```

It must return a 40-character commit SHA. A successful `ssh -T` alone is not
enough because GitHub intentionally reports that shell access is unavailable;
`git ls-remote` proves repository read access. If this probe fails, stop before
platform checkout, patch replay, toolchain preparation, or Ninja. Inspect only
non-secret diagnostics such as `id -un`, `printf '%s\n' "$HOME"`,
`ssh -G git@github.com-compilechromium`, and the key fingerprint.

The workflow must pass this SSH URL, or an exact private-only Git URL rewrite,
to the platform checkout helper. It must also run the same `git ls-remote`
probe in the actual Linux/macOS architecture job, because a runner selected by
the architecture-detection job may not be the same machine that performs the
compile.

## Boundaries

- Runner registration tokens, `TRACE_BROWSER_RELEASE_TOKEN`, SSH private keys,
  and Apple signing credentials are different credentials and must not be
  substituted for one another.
- The SSH key grants source read access only; it does not publish Releases.
- Never put a private key in GitHub Actions Secrets for this workflow unless a
  separate, explicitly authorized bootstrap mechanism consumes it without
  logging or persisting it. A preinstalled runner identity is preferred.
- Never use the public `lemon-casino/chromium` repository as a substitute for
  private source authentication; its README-only tree is intentionally not the
  build source.
