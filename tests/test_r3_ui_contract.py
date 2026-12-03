from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
SOURCE_UI = ROOT / "source" / "ui" / "index.html"
MAIN_GO = ROOT / "source" / "main.go"


class R3UIContractTests(unittest.TestCase):
    def test_canonical_ui_is_present_and_embedded_by_go(self):
        self.assertTrue(SOURCE_UI.is_file())
        self.assertIn("ui/index.html", MAIN_GO.read_text(encoding="utf-8"))

    def test_l5_m04_m06_controls_and_routes_exist(self):
        text = SOURCE_UI.read_text(encoding="utf-8")
        for token in (
            'id="l5MeasureBtn"',
            'id="m04Source"',
            'id="m04Target"',
            'id="m04Anchors"',
            'id="m06FusionStatus"',
            "measureL5()",
            "previewM04Alignment()",
            "buildM06FusionManifest()",
            "/api/l5-measure",
            "/api/m04-measured",
            "/api/m04-align-preview",
            "/api/m06-fusion-plan",
        ):
            with self.subTest(token=token):
                self.assertIn(token, text)

    def test_m04_anchor_input_does_not_prefill_guessed_geometry(self):
        text = SOURCE_UI.read_text(encoding="utf-8")
        self.assertIn('<textarea id="m04Anchors" rows="4">[]</textarea>', text)
        self.assertNotIn('"source_local":[594,420,0]', text)

    def test_manifest_ui_is_explicitly_non_executable(self):
        text = SOURCE_UI.read_text(encoding="utf-8")
        self.assertIn("不会启动 -PLOT", text)
        self.assertIn("本模块不执行打印", text)


if __name__ == "__main__":
    unittest.main()
