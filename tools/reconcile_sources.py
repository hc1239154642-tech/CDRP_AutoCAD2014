#!/usr/bin/env python3
"""Inventory candidate source files against an immutable Git tree manifest.

Read-only by design: it never copies, overwrites, deletes, or applies patches.
Git blob IDs are SHA1(b"blob <size>\0" + bytes), matching Git's object format.
"""
from __future__ import annotations
import argparse
import hashlib
import json
from pathlib import Path
from typing import Any


def git_blob_sha(data: bytes) -> str:
    return hashlib.sha1(f"blob {len(data)}\0".encode("ascii") + data).hexdigest()


def _safe_manifest(manifest: dict[str, Any]) -> dict[str, dict[str, Any]]:
    expected: dict[str, dict[str, Any]] = {}
    for entry in manifest.get("entries", []):
        rel = entry.get("path", "")
        parts = Path(rel).parts
        if not rel.startswith("source/") or ".." in parts or rel in expected:
            raise ValueError(f"unsafe or duplicate manifest path: {rel!r}")
        sha = entry.get("git_blob_sha", "")
        if len(sha) != 40 or any(c not in "0123456789abcdef" for c in sha):
            raise ValueError(f"invalid Git blob SHA for {rel}")
        expected[rel] = entry
    return expected


def reconcile(candidate_root: Path, manifest: dict[str, Any]) -> dict[str, Any]:
    expected = _safe_manifest(manifest)
    scan_root = candidate_root / "source" if (candidate_root / "source").is_dir() else candidate_root
    if scan_root.name != "source":
        raise ValueError("candidate root must contain source/ or be the source/ directory")

    actual: dict[str, tuple[str, int]] = {}
    unsafe_symlinks: list[str] = []
    for path in scan_root.rglob("*"):
        if path.is_symlink():
            unsafe_symlinks.append("source/" + path.relative_to(scan_root).as_posix())
            continue
        if path.is_file():
            rel = "source/" + path.relative_to(scan_root).as_posix()
            actual[rel] = (git_blob_sha(path.read_bytes()), path.stat().st_size)

    rows: list[dict[str, Any]] = []
    for rel in sorted(set(expected) | set(actual)):
        old, new = expected.get(rel), actual.get(rel)
        if old and new:
            status = "IDENTICAL" if old["git_blob_sha"] == new[0] else "CHANGED_CONFLICT"
            rows.append({"path": rel, "status": status, "canonical_blob": old["git_blob_sha"],
                         "candidate_blob": new[0], "canonical_size": old.get("size"),
                         "candidate_size": new[1]})
        elif old:
            rows.append({"path": rel, "status": "MISSING_IN_CANDIDATE",
                         "canonical_blob": old["git_blob_sha"], "canonical_size": old.get("size")})
        else:
            rows.append({"path": rel, "status": "CANDIDATE_ONLY",
                         "candidate_blob": new[0], "candidate_size": new[1]})

    counts: dict[str, int] = {}
    for row in rows:
        counts[row["status"]] = counts.get(row["status"], 0) + 1
    return {
        "canonical": {key: manifest[key] for key in ("repo", "branch", "commit", "tree")},
        "counts": counts, "unsafe_symlinks": sorted(unsafe_symlinks), "rows": rows,
        "policy": "Inventory only; CHANGED_CONFLICT is never auto-overwritten.",
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("candidate_root", type=Path)
    parser.add_argument("manifest", type=Path)
    parser.add_argument("--json", type=Path)
    parser.add_argument("--strict", action="store_true",
                        help="return 2 on changed, missing, or unsafe entries")
    args = parser.parse_args()
    if not args.candidate_root.is_dir():
        parser.error(f"candidate root does not exist: {args.candidate_root}")
    manifest = json.loads(args.manifest.read_text(encoding="utf-8"))
    result = reconcile(args.candidate_root, manifest)
    rendered = json.dumps(result, ensure_ascii=False, indent=2)
    if args.json:
        args.json.write_text(rendered + "\n", encoding="utf-8")
    print(json.dumps(result["counts"], ensure_ascii=False, sort_keys=True))
    for row in result["rows"]:
        if row["status"] != "IDENTICAL":
            print(f'{row["status"]}\t{row["path"]}')
    if result["unsafe_symlinks"]:
        print("UNSAFE_SYMLINKS\t" + ",".join(result["unsafe_symlinks"]))
    if args.strict and (result["counts"].get("CHANGED_CONFLICT", 0)
                        or result["counts"].get("MISSING_IN_CANDIDATE", 0)
                        or result["unsafe_symlinks"]):
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
