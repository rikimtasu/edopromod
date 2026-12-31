#!/usr/bin/env python3
"""Build a small, checksummed client update from two release ZIP archives."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import zipfile
from pathlib import Path, PurePosixPath


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def safe_update_path(name: str) -> bool:
    path = PurePosixPath(name)
    if path.is_absolute() or ".." in path.parts or not path.parts:
        return False
    if path.parts[0].lower() in {"config", "deck", "decks", "replay", "replays"}:
        return False
    return path.suffix.lower() != ".ydk" and path.name.lower() not in {
        "system.conf",
        "client-version.txt",
        "client-update-error.txt",
        ".client-update-pending.json",
    } and path.parts[0].lower() != ".client-update-pending"


def read_archive(path: Path) -> dict[str, bytes]:
    with zipfile.ZipFile(path) as archive:
        entries = []
        for info in archive.infolist():
            name = info.filename.replace("\\", "/")
            if info.is_dir() or not safe_update_path(name):
                continue
            entries.append((name, archive.read(info)))
        # Release ZIPs may wrap all files in one common directory. Strip that
        # wrapper so manifest paths match the installed application root.
        first_parts = [name.split("/") for name, _ in entries]
        if first_parts and all(len(parts) > 1 and parts[0] == first_parts[0][0] for parts in first_parts):
            entries = [("/".join(parts[1:]), data) for (name, data), parts in zip(entries, first_parts)]
        return {name: data for name, data in entries if safe_update_path(name)}


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--base", type=Path, required=True)
    parser.add_argument("--current", type=Path, required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--platform", default="windows-amd64")
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args()

    if not re.fullmatch(r"v?[0-9]+(?:\.[0-9]+){1,3}(?:[-+][A-Za-z0-9.-]+)?", args.version):
        raise SystemExit("version must be a semantic version tag")

    base = read_archive(args.base)
    current = read_archive(args.current)
    changed = {name: data for name, data in current.items() if base.get(name) != data}
    # The switch to profiles/ygopro retires entire asset trees. Old installs
    # may contain local edits to these files; leave them in place instead of
    # scheduling tens of thousands of deletions in the Windows updater.
    retired = ("script/", "expansions/", "repositories/", "puzzles/")
    deleted = sorted(name for name in base if name not in current and not name.startswith(retired))
    args.output_dir.mkdir(parents=True, exist_ok=True)

    version_slug = re.sub(r"[^A-Za-z0-9.-]", "_", args.version)
    package_name = f"client-update-{args.platform}-{version_slug}.zip"
    package_path = args.output_dir / package_name
    with zipfile.ZipFile(package_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as package:
        for name, data in sorted(changed.items()):
            package.writestr(name, data)

    manifest = {
        "schema": 1,
        "version": args.version,
        "platform": args.platform,
        "package": package_name,
        "package_sha256": sha256(package_path.read_bytes()),
        "package_size": package_path.stat().st_size,
        "files": [{"path": name, "sha256": sha256(data), "size": len(data)} for name, data in sorted(changed.items())],
        "delete": deleted,
    }
    manifest_path = args.output_dir / f"client-update-{args.platform}.json"
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Changed files: {len(changed)}")
    print(f"Update package: {package_path} ({package_path.stat().st_size} bytes)")
    print(f"Manifest: {manifest_path}")


if __name__ == "__main__":
    main()
