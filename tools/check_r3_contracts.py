#!/usr/bin/env python3
"""Fail-closed source contract gate for the R3 L5 -> M04 -> M06 chain."""
from __future__ import annotations
import argparse
from pathlib import Path

def check(root: Path) -> list[str]:
    source = root / "source"
    required = [
        "main.go", "server.go", "engine.go", "l5_measure.go", "l5_measure.lsp",
        "l5_measure_http.go", "l5_geometry.go", "m04_alignment.go",
        "m04_alignment_http.go", "m06_fusion.go", "m06_fusion_http.go",
        "m06_cross_audit.go", "m06_cross_http.go", "m06_pdf_post.go",
        "m06_pdf_pipeline.py", "m06_pdf_embedded.go", "embedded_pdf_worker.exe",
        "m06_pdf_post_test.go", "m06_cross_audit_test.go",
        "ui/index.html",
    ]
    missing = [name for name in required if not (source / name).is_file()]
    if missing:
        return ["missing R3 source files: " + ", ".join(missing)]
    def read(name: str) -> str:
        return (source / name).read_text(encoding="utf-8")
    main, server, engine = read("main.go"), read("server.go"), read("engine.go")
    l5go, l5lsp, l5http = read("l5_measure.go"), read("l5_measure.lsp"), read("l5_measure_http.go")
    geometry, m04, m04http = read("l5_geometry.go"), read("m04_alignment.go"), read("m04_alignment_http.go")
    m06, m06http, ui = read("m06_fusion.go"), read("m06_fusion_http.go"), read("ui/index.html")
    cross, crosshttp = read("m06_cross_audit.go"), read("m06_cross_http.go")
    pdfpost, pdfscript, worker = read("m06_pdf_post.go"), read("m06_pdf_pipeline.py"), read("m06_pdf_embedded.go")
    errors: list[str] = []
    for marker in ("l5_measure.lsp", "app.l5core = l5core"):
        if marker not in main:
            errors.append(f"main.go missing L5 startup/embed contract: {marker}")
    for route in ("/api/l5-measure", "/api/m04-measured", "/api/m04-align-preview", "/api/m06-fusion-plan", "/api/m06-cross-audit", "/api/m06-pdf-tool", "/api/m06-pdf-process"):
        if f'mux.HandleFunc("{route}"' not in server:
            errors.append(f"server.go missing R3 route {route}")
    for marker in ('mode == "MEASURE"', 'runFunc = "cdrp:l5-run"', '"/readonly"'):
        if marker not in engine:
            errors.append(f"engine.go missing read-only MEASURE contract: {marker}")
    for marker in ("func makeL5StagingCopy", "os.CreateTemp", "shaFile(src)", "copied != before",
                   "snapshotBefore", "snapshotAfter", "snapshotErr", "func checkNoDWGLock", '.dwl2'):
        if marker not in l5go:
            errors.append(f"l5_measure.go missing snapshot integrity contract: {marker}")
    dbmod, report_open = l5lsp.find('(getvar "DBMOD")'), l5lsp.find("(open logfile")
    if dbmod < 0 or report_open < 0 or dbmod > report_open:
        errors.append("L5 AutoLISP must reject DBMOD before opening/truncating its report")
    for forbidden in ("(command ", "(vl-cmdf ", "(entmod ", "(entdel ", "(entmake ", "(vla-save ", "(vla-move ", "(vla-put-"):
        if forbidden in l5lsp.lower():
            errors.append(f"L5 AutoLISP contains forbidden mutation primitive: {forbidden}")
    if "(cdrp:l5-g ed 39 0.0)" not in l5lsp:
        errors.append("L5 rectangle probe must reject non-zero LWPOLYLINE thickness")
    if "context.WithTimeout" not in l5http or "M04WriteAllowed" not in l5http or "M06PrintAllowed" not in l5http:
        errors.append("L5 HTTP route missing timeout or explicit permission-denial checks")
    for marker in ("func m04Calculate", "CANDIDATE_NOT_EXECUTABLE", "m04Hausdorff", "m04UnitsMM"):
        if marker not in m04:
            errors.append(f"M04 preview missing geometry/residual contract: {marker}")
    for marker in ("pathKey(source) == pathKey(target)", "a.busy = true", "defer func()", "shaFile(source)", "shaFile(target)", "checkNoDWGLock(source)", "checkNoDWGLock(target)"):
        if marker not in m04http:
            errors.append(f"M04 HTTP route missing same-file/serialization/hash guard: {marker}")
    for marker in ("A2+0.5", "891, 420", "0.005", "0.0125", "m06CSVSafe", "m06SortRows"):
        if marker not in m06 and marker not in geometry:
            errors.append(f"M06 fusion missing paper/order/CSV contract: {marker}")
    for marker in ("a.busy = true", "defer func()", "shaFile(audit.Source)", "m06BuildManifest", "checkNoDWGLock(audit.Source)"):
        if marker not in m06http:
            errors.append(f"M06 HTTP route missing serialization/hash/manifest contract: {marker}")
    if "M06PrintAllowed: false" not in m06 or "M04WriteAllowed: false" not in m06:
        errors.append("M06 manifest must hard-code write and print permissions false")
    if any(marker in m06 for marker in ("exec.Command", "os/exec", "(command ", "-PLOT")):
        errors.append("M06 fusion manifest must remain a no-print/no-process planning layer")
    for marker in ("m04PopulateSourceInserts", "m04PopulateTargetBlocks", "m04GeometryEvidence",
                   "previewM04Alignment", "buildM06FusionManifest", "downloadM06FusionCSV",
                   "runM06CrossAudit", "runM06PDFProcess", "downloadM06PDFScript"):
        if marker not in ui:
            errors.append(f"UI missing integrated R3 control: {marker}")

    for marker in ("func m06CrossAudit", "m06PDFInfo", "CAD_PDF_PROVENANCE_UNVERIFIED",
                   "HumanVisualApproved: false", "CadWindowVerified: false", "XrefFoundAtVerified: false",
                   "PrintCalls: 0", "Approved: 0"):
        if marker not in cross:
            errors.append(f"M06 cross-audit missing no-provenance/no-approval contract: {marker}")
    for marker in ("a.busy = true", "context.WithTimeout", "m06CrossAudit", "shaFile(audit.Source)"):
        if marker not in crosshttp:
            errors.append(f"M06 cross-audit HTTP route missing concurrency/hash guard: {marker}")
    for marker in ("//go:embed m06_pdf_pipeline.py", "m06ValidatePDFRequest",
                   "CDRP_PDF_BUNDLED_ONLY", "m06HasBundledWorker"):
        if marker not in pdfpost:
            errors.append(f"M06 PDF runner missing offline/bundled-only contract: {marker}")
    handler_signature = "func (a *AppServer) apiM06PDFProcess"
    if handler_signature not in pdfpost:
        errors.append("M06 PDF process handler is missing")
    pdf_handler = pdfpost.split(handler_signature, 1)[-1]
    acquisition, _, release = pdfpost.partition("func (a *AppServer) releaseSharedTask()")
    acquisition = acquisition.partition("func (a *AppServer) tryAcquireSharedTask()")[2]
    release = release.partition(handler_signature)[0]
    for helper, markers in (
        (acquisition, ("a.mu.Lock()", "defer a.mu.Unlock()", "if a.busy", "a.busy = true")),
        (release, ("a.mu.Lock()", "a.busy = false", "a.mu.Unlock()")),
    ):
        positions = [helper.find(marker) for marker in markers]
        if -1 in positions or positions != sorted(positions):
            errors.append(f"M06 PDF shared task helper missing ordered contract: {markers}")
    validation_pos = pdf_handler.find("m06ValidatePDFRequest(req)")
    acquire_pos = pdf_handler.find("if !a.tryAcquireSharedTask()")
    release_pos = pdf_handler.find("defer a.releaseSharedTask()")
    run_pos = pdf_handler.find("m06RunPDFTool(ctx, req)")
    if not (0 <= validation_pos < acquire_pos < release_pos < run_pos):
        errors.append("M06 PDF request validation / gate reservation order is unsafe")
    for marker in ('"A2+0.5": (420, 891)', "os.link", "cad_window_verified", "print_quality_accepted"):
        if marker not in pdfscript:
            errors.append(f"Offline PDF pipeline missing A2+0.5/no-CAD-approval contract: {marker}")
    if "len(m06BundledWorker) > 128*1024" not in worker or "Windows portable PDF worker is not embedded" not in worker:
        errors.append("portable PDF worker must fail closed unless a real PE is embedded")
    if any(marker in pdfscript for marker in ("os.system(", "subprocess.", "acad.exe", "accoreconsole.exe")):
        errors.append("offline PDF script must not launch CAD or shell commands")
    if len((source / "embedded_pdf_worker.exe").read_bytes()) == 29:
        # Explicit placeholder is permitted only because the source build remains non-portable.
        if "DEVELOPER_EXTERNAL_PYTHON" not in worker:
            errors.append("placeholder PDF worker lacks explicit developer-only fallback status")
    host_script_path = root / "tools" / "run_l5_host_acceptance.ps1"
    if not host_script_path.is_file():
        errors.append("missing tools/run_l5_host_acceptance.ps1")
    else:
        host_script = host_script_path.read_text(encoding="utf-8")
        for marker in ("accoreconsole.exe", "/readonly", "Get-SHA256 $dwg",
                       "$snapshotAfter -ne $snapshotBefore", "Test-DWGLock", "m04_write_allowed = $false",
                       "m06_print_allowed = $false"):
            if marker not in host_script:
                errors.append(f"L5 host acceptance gate missing: {marker}")

    build_script_path = root / "tools" / "build_windows_portable.ps1"
    if not build_script_path.is_file():
        errors.append("missing tools/build_windows_portable.ps1")
    else:
        build_script = build_script_path.read_text(encoding="utf-8")
        for marker in ("PyInstaller==6.22.3", "PyMuPDF==1.26.7", "Pillow==12.3.0",
                       "CDRP_PDF_BUNDLED_ONLY", "Check-PE $worker 131072",
                       "$GoExecutable test -count=1 -timeout=180s ./...", "Get-SHA256 $hostExe",
                       "[IO.File]::WriteAllBytes($workerTarget, $originalWorker)"):
            if marker not in build_script:
                errors.append(f"portable build gate missing: {marker}")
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
    print("PASS: R3 L5 read-only, M04 alignment preview, M06 manifest and UI contracts preserved")
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
