# Linux Publish

## Targets

- `linux/amd64`
- `linux/arm64`

Output artifacts:

- `publish/output/TraceBrowser-<version>-linux-<arch>.tar.gz`
- `publish/output/trace-browser_<version>_<arch>.deb`

## Runtime policy

Linux publish no longer bundles proxy core binaries. Since stage 7 of the proxy-engine library migration the process-mode code paths (binary lookup, `exec.Cmd`, taskkill) are removed: xray / sing-box / mihomo run embedded in the main process exclusively. The former diagnostics tooling (`tools/runtime/*`, `publish/runtime-*.json`, `bin/<platform>/`) has been deleted.

## Commands

Single architecture:

```bash
bash publish/linux/publish-linux.sh --arch amd64
bash publish/linux/publish-linux.sh --arch arm64
```

From Windows wrapper (`bat\publish.bat L`), Linux publish is executed through Docker Desktop using `publish/linux/linux-builder.Dockerfile`.

Batch call:

```bash
bash publish/linux/publish-linux-all.sh
```

## Notes

- Linux packages do **not** include browser cores (`chrome/` is not bundled).
- Build on native architecture runner for stability.
- The default Wails3 build uses GTK4 and WebKitGTK 6.0 and therefore targets Debian 13 / Ubuntu 24.04 or newer.
- Older distributions that only provide GTK3 and WebKit2GTK 4.1 require a separate legacy `gtk3` build configuration.
- `.deb` installs app files under `/opt/trace-browser`.
- Linux packages keep an empty `chrome/` placeholder with `README.md`, but do **not** bundle browser core binaries.
- `.deb` registers an application launcher at `/usr/share/applications/trace-browser.desktop`.
- `.deb` installs standard Linux desktop icons under `/usr/share/icons/hicolor/*/apps/trace-browser.png` and `/usr/share/pixmaps/trace-browser.png`, so menus and launchers are more likely to pick up the app icon correctly.
- `.deb` bundles AppStream metadata under `/usr/share/metainfo/trace-browser.metainfo.xml`, which improves recognition in software centers and GUI `.deb` installers.
- On Debian/Ubuntu desktop environments that already support local `.deb` GUI installers, the package can usually be installed by double-clicking it; if the host has no GUI installer association, use `sudo apt install ./trace-browser_<version>_<arch>.deb`.
- Linux packages currently register the app in the desktop launcher/menu; they do not force-create a shortcut file on each user's desktop.
