from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from check_r3_contracts import check


class R3ContractTests(unittest.TestCase):
    def make_tree(self, root: Path) -> None:
        source = root / "source"
        (source / "ui").mkdir(parents=True)
        tools_dir = root / "tools"
        tools_dir.mkdir(parents=True)
        files = {
            "main.go": "//go:embed l5_measure.lsp\napp.l5core = l5core",
            "server.go": '\n'.join(f'mux.HandleFunc("{route}", handler)' for route in (
                "/api/l5-measure", "/api/m04-measured", "/api/m04-align-preview", "/api/m06-fusion-plan",
                "/api/m06-cross-audit", "/api/m06-pdf-tool", "/api/m06-pdf-process")),
            "engine.go": 'mode == "MEASURE"\nrunFunc = "cdrp:l5-run"\nargs = append(args, "/readonly")',
            "l5_measure.go": "func makeL5StagingCopy() { os.CreateTemp() }\nshaFile(src)\ncopied != before\nsnapshotBefore\nsnapshotAfter\nsnapshotErr\nfunc checkNoDWGLock\n.dwl2",
            "l5_measure.lsp": '(getvar "DBMOD")\n(open logfile "w")\n(cdrp:l5-g ed 39 0.0)',
            "l5_measure_http.go": "context.WithTimeout\nM04WriteAllowed\nM06PrintAllowed",
            "l5_geometry.go": 'l5Papers = []string{"A2+0.5", "891, 420"}\n0.005\n0.0125',
            "m04_alignment.go": "func m04Calculate()\nCANDIDATE_NOT_EXECUTABLE\nm04Hausdorff\nm04UnitsMM",
            "m04_alignment_http.go": "pathKey(source) == pathKey(target)\na.busy = true\ndefer func()\nshaFile(source)\nshaFile(target)\ncheckNoDWGLock(source)\ncheckNoDWGLock(target)",
            "m06_fusion.go": 'A2+0.5\n891, 420\n0.005\n0.0125\nm06CSVSafe\nm06SortRows\nM06PrintAllowed: false\nM04WriteAllowed: false',
            "m06_fusion_http.go": "a.busy = true\ndefer func()\nshaFile(audit.Source)\nm06BuildManifest\ncheckNoDWGLock(audit.Source)",
            "m06_cross_audit.go": "func m06CrossAudit\nm06PDFInfo\nCAD_PDF_PROVENANCE_UNVERIFIED\nHumanVisualApproved: false\nCadWindowVerified: false\nXrefFoundAtVerified: false\nPrintCalls: 0\nApproved: 0",
            "m06_cross_http.go": "a.busy = true\ncontext.WithTimeout\nm06CrossAudit\nshaFile(audit.Source)\ncheckNoDWGLock(audit.Source)",
            "m06_pdf_post.go": "//go:embed m06_pdf_pipeline.py\nCDRP_PDF_BUNDLED_ONLY\nm06HasBundledWorker\nfunc (a *AppServer) tryAcquireSharedTask()\na.mu.Lock()\ndefer a.mu.Unlock()\nif a.busy\na.busy = true\nfunc (a *AppServer) releaseSharedTask()\na.mu.Lock()\na.busy = false\na.mu.Unlock()\nfunc (a *AppServer) apiM06PDFProcess\nm06ValidatePDFRequest(req)\nif !a.tryAcquireSharedTask()\ndefer a.releaseSharedTask()\nm06RunPDFTool(ctx, req)",
            "m06_pdf_pipeline.py": '"A2+0.5": (420, 891)\nos.link\ncad_window_verified\nprint_quality_accepted',
            "m06_pdf_embedded.go": "len(m06BundledWorker) > 128*1024\nWindows portable PDF worker is not embedded\nDEVELOPER_EXTERNAL_PYTHON",
            "m06_pdf_post_test.go": "test",
            "m06_cross_audit_test.go": "test",
            "ui/index.html": "m04PopulateSourceInserts\nm04PopulateTargetBlocks\nm04GeometryEvidence\npreviewM04Alignment\nbuildM06FusionManifest\ndownloadM06FusionCSV\nrunM06CrossAudit\nrunM06PDFProcess\ndownloadM06PDFScript",
        }
        for name, text in files.items():
            (source / name).write_text(text, encoding="utf-8")
        (source / "embedded_pdf_worker.exe").write_bytes(b"CDRP_WORKER_NOT_PACKAGED_YET\n")
        (tools_dir / "build_windows_portable.ps1").write_text(
            "PyInstaller==6.22.3\nPyMuPDF==1.26.7\nPillow==12.3.0\nCDRP_PDF_BUNDLED_ONLY\n"
            "Check-PE $worker 131072\n$GoExecutable test -count=1 -timeout=180s ./...\nGet-SHA256 $hostExe\n"
            "[IO.File]::WriteAllBytes($workerTarget, $originalWorker)",
            encoding="utf-8",
        )
        (tools_dir / "run_l5_host_acceptance.ps1").write_text(
            "accoreconsole.exe\n/readonly\nGet-SHA256 $dwg\n$snapshotAfter -ne $snapshotBefore\nTest-DWGLock\n"
            "m04_write_allowed = $false\nm06_print_allowed = $false",
            encoding="utf-8",
        )

    def test_complete_r3_contract_passes(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.make_tree(root)
            self.assertEqual(check(root), [])

    def test_missing_route_and_l5_mutation_fail_closed(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.make_tree(root)
            server = root / "source" / "server.go"
            server.write_text(server.read_text().replace('mux.HandleFunc("/api/m04-align-preview", handler)', ""), encoding="utf-8")
            lisp = root / "source" / "l5_measure.lsp"
            lisp.write_text(lisp.read_text() + "\n(entmod entity)", encoding="utf-8")
            errors = check(root)
            self.assertTrue(any("missing R3 route /api/m04-align-preview" in item for item in errors))
            self.assertTrue(any("forbidden mutation primitive" in item for item in errors))

    def test_canonical_ui_controls_and_permission_boundary_fail_closed(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            self.make_tree(root)
            (root / "source" / "ui" / "index.html").write_text("stale", encoding="utf-8")
            m06 = root / "source" / "m06_fusion.go"
            m06.write_text(m06.read_text().replace("M06PrintAllowed: false", "M06PrintAllowed: true"), encoding="utf-8")
            errors = check(root)
            self.assertTrue(any("UI missing integrated R3 control" in item for item in errors))
            self.assertTrue(any("hard-code write and print permissions false" in item for item in errors))


if __name__ == "__main__":
    unittest.main()
