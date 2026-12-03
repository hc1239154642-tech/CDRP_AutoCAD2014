#!/usr/bin/env python3
"""Fail-closed static gate protecting R2 contracts during FIX5 integration."""
from __future__ import annotations
import argparse
import re
from pathlib import Path


def _struct_body(text: str, name: str) -> str:
    match = re.search(rf"type\s+{re.escape(name)}\s+struct\s*\{{(.*?)\n\s*\}}", text, re.S)
    return match.group(1) if match else ""


def _field_names(body: str) -> set[str]:
    return {match.group(1) for line in body.splitlines()
            if (match := re.match(r"\s*([A-Za-z_]\w*)\s+", line))}


def check(root: Path) -> list[str]:
    source = root / "source"
    required = [source / "server.go", source / "core.lsp", source / "main.go",
                source / "UI_index.html", source / "ui" / "index.html"]
    missing = [str(path.relative_to(root)) for path in required if not path.is_file()]
    if missing:
        return ["missing required source files: " + ", ".join(missing)]

    server = (source / "server.go").read_text(encoding="utf-8")
    core = (source / "core.lsp").read_text(encoding="utf-8")
    main = (source / "main.go").read_text(encoding="utf-8")
    errors: list[str] = []

    contracts = {
        "JobState": {"ScanToken"},
        "Preview": {"ModelFrames", "FrameError", "PlotStyleMode", "PlotLayouts"},
        "ResultRow": {"FrameChecksum", "ModelFrames", "FrameError"},
        "RequestApply": {"ScanToken"},
        "AppServer": {"drawingScans", "nativePlot", "plotCatalog"},
    }
    for name, expected in contracts.items():
        body = _struct_body(server, name)
        if not body:
            errors.append(f"missing R2 struct {name}")
            continue
        missing_fields = expected - _field_names(body)
        if missing_fields:
            errors.append(f"{name} lost R2 fields: {', '.join(sorted(missing_fields))}")

    routes = set(re.findall(r'mux\.HandleFunc\("([^"]+)"', server))
    for route in ("/api/replan", "/api/m06-frame", "/api/m06-plot"):
        if route not in routes:
            errors.append(f"missing R2 route {route}")

    markers = ("(getvar \"DBMOD\")", "(defun cdrp:subclasses", "(defun cdrp:xdata-apps",
               "(defun cdrp:proxy-bytes", "TIANZHENG_PROXY_READ_ONLY")
    for marker in markers:
        if marker not in core:
            errors.append(f"core.lsp lost R2 safety/diagnostic marker: {marker}")

    for asset in ("m06_advanced_2018.lsp", "m06_frame_template.dxf", "m06_plot.cs", "xref_report.cs"):
        if asset not in main:
            errors.append(f"main.go no longer embeds R2 asset: {asset}")

    if (source / "UI_index.html").read_bytes() != (source / "ui" / "index.html").read_bytes():
        errors.append("UI_index.html and ui/index.html are not byte-identical")
    return errors


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    args = parser.parse_args()
    errors = check(args.root)
    if errors:
        for error in errors:
            print("FAIL:", error)
        return 1
    print("PASS: R2 server, route, M03 safety, M06 asset and UI identity contracts preserved")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
