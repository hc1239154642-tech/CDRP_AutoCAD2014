from __future__ import annotations
import tempfile
import unittest
from pathlib import Path
from check_r2_contracts import check


class R2ContractGateTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        source = self.root / "source"
        (source / "ui").mkdir(parents=True)
        (source / "server.go").write_text("""
 type JobState struct {
   ScanToken string
 }
 type Preview struct {
   ModelFrames []int
   FrameError string
   PlotStyleMode string
   PlotLayouts []string
 }
 type ResultRow struct {
   FrameChecksum string
   ModelFrames []int
   FrameError string
 }
 type RequestApply struct {
   ScanToken string
 }
 type AppServer struct {
   drawingScans map[string]int
   nativePlot int
   plotCatalog int
 }
 func routes(mux *Mux) {
 mux.HandleFunc("/api/replan", nil)
 mux.HandleFunc("/api/m06-frame", nil)
 mux.HandleFunc("/api/m06-plot", nil)
 }
 """, encoding="utf-8")
        (source / "core.lsp").write_text("""
 (getvar "DBMOD")
 (defun cdrp:subclasses ())
 (defun cdrp:xdata-apps ())
 (defun cdrp:proxy-bytes ())
 TIANZHENG_PROXY_READ_ONLY
 """, encoding="utf-8")
        (source / "main.go").write_text("""
 //go:embed m06_advanced_2018.lsp m06_frame_template.dxf m06_plot.cs xref_report.cs
 """, encoding="utf-8")
        (source / "ui" / "index.html").write_text("<html>canonical</html>", encoding="utf-8")

    def tearDown(self):
        self.tmp.cleanup()

    def test_accepts_complete_r2_contract_fixture(self):
        self.assertEqual(check(self.root), [])

    def test_detects_removed_r2_scan_token_and_route(self):
        path = self.root / "source" / "server.go"
        text = path.read_text(encoding="utf-8").replace("ScanToken string", "Token string", 2)
        text = text.replace('mux.HandleFunc("/api/m06-plot", nil)', "")
        path.write_text(text, encoding="utf-8")
        errors = check(self.root)
        self.assertTrue(any("ScanToken" in error for error in errors))
        self.assertTrue(any("/api/m06-plot" in error for error in errors))

    def test_detects_lost_m03_marker_asset_and_canonical_ui(self):
        (self.root / "source" / "core.lsp").write_text('(getvar "DBMOD")', encoding="utf-8")
        (self.root / "source" / "main.go").write_text("//go:embed m06_plot.cs", encoding="utf-8")

        # Run marker checks while all required files still exist. The checker
        # intentionally returns early when a required file is missing.
        errors = check(self.root)
        self.assertTrue(any("cdrp:subclasses" in error for error in errors))
        self.assertTrue(any("m06_advanced_2018.lsp" in error for error in errors))

        (self.root / "source" / "ui" / "index.html").unlink()
        errors = check(self.root)
        self.assertTrue(any("source/ui/index.html" in error for error in errors))


if __name__ == "__main__":
    unittest.main()
