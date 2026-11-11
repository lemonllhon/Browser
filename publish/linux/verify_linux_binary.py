#!/usr/bin/env python3
"""Reject stale/non-native Linux binaries before producing release packages."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys


WAILS_MODULE = "github.com/wailsapp/wails/v3"


def validate_build_info(info, module, arch):
    if module.get("Replace"):
        raise ValueError("release builds must use the pinned upstream Wails module")
    wails = next((dep for dep in info.get("Deps", []) if dep["Path"] == WAILS_MODULE), None)
    if not wails or wails.get("Replace") or wails.get("Version") != module["Version"]:
        actual = wails.get("Version") if wails else "missing"
        raise ValueError(f"binary Wails version is {actual}; expected {module['Version']} without replacements; rebuild the app")
    settings = {item["Key"]: item["Value"] for item in info.get("Settings", [])}
    for key, expected in (("GOOS", "linux"), ("GOARCH", arch), ("CGO_ENABLED", "1")):
        if settings.get(key) != expected:
            raise ValueError(f"binary {key} is {settings.get(key)!r}; expected {expected!r}")
    if info.get("Path") != "trace-browser":
        raise ValueError("binary is not the Trace Browser application")
    return {
        "goVersion": info["GoVersion"],
        "wailsVersion": wails["Version"],
        "goos": settings["GOOS"],
        "goarch": settings["GOARCH"],
        "cgoEnabled": settings["CGO_ENABLED"],
        "buildTags": settings.get("-tags", ""),
    }


def main():
    binary, arch = sys.argv[1:]
    root = Path(__file__).resolve().parents[2]
    module = json.loads(subprocess.check_output(
        ["go", "list", "-m", "-json", WAILS_MODULE], cwd=root, text=True))
    info = json.loads(subprocess.check_output(
        ["go", "version", "-m", "-json", binary], text=True))
    metadata = validate_build_info(info, module, arch)
    digest = hashlib.sha256()
    with open(binary, "rb") as stream:
        if stream.read(4) != b"\x7fELF":
            raise ValueError("binary is not an ELF executable")
        stream.seek(0)
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    metadata["binarySHA256"] = digest.hexdigest()
    print(json.dumps(metadata, indent=2))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"[ERROR] Linux binary validation failed: {error}")
