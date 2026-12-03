from __future__ import annotations

import importlib.util
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock


ROOT = Path(__file__).resolve().parents[1]
PIPELINE_PATH = ROOT / "source" / "m06_pdf_pipeline.py"
SPEC = importlib.util.spec_from_file_location("cdrp_m06_pdf_pipeline", PIPELINE_PATH)
pipeline = importlib.util.module_from_spec(SPEC)
assert SPEC and SPEC.loader
SPEC.loader.exec_module(pipeline)


class M06PDFPipelineTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        try:
            import fitz  # noqa: F401
            from PIL import Image  # noqa: F401
        except ImportError as error:
            raise unittest.SkipTest(f"PyMuPDF/Pillow unavailable: {error}")

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="cdrp-m06-pdf-test-")
        self.root = Path(self.temp.name)
        self.output = self.root / "output"
        self.output.mkdir()
        self.pdf_a = self.root / "alpha.pdf"
        self.pdf_b = self.root / "beta.pdf"
        self.make_pdf(self.pdf_a, "alpha")
        self.make_pdf(self.pdf_b, "beta")

    def tearDown(self):
        self.temp.cleanup()

    @staticmethod
    def make_pdf(path: Path, label: str, pages: int = 1):
        import fitz
        doc = fitz.open()
        for index in range(pages):
            page = doc.new_page(width=210 * 72 / 25.4, height=297 * 72 / 25.4)
            page.insert_text((36, 36), f"{label} page {index + 1}")
        doc.save(path)
        doc.close()

    def test_batch_png_publishes_verified_png_without_overwrite(self):
        result = pipeline.batch_png([self.pdf_a], self.output, dpi=72, tile=128)
        self.assertEqual(result["status"], "BATCH_PNG_FROM_EXISTING_PDF_VISUAL_UNVERIFIED")
        self.assertEqual(result["total"], 1)
        target = self.output / "alpha_page_001.png"
        self.assertTrue(target.is_file())
        before = target.read_bytes()
        from PIL import Image
        with Image.open(target) as image:
            image.verify()
        with self.assertRaisesRegex(ValueError, "already exists"):
            pipeline.batch_png([self.pdf_a], self.output, dpi=72, tile=128)
        self.assertEqual(target.read_bytes(), before, "existing output bytes changed")

    def test_batch_png_rolls_back_prior_publications_after_injected_failure(self):
        original_link = os.link
        publication_count = 0

        def fail_second_publication(source, destination, *args, **kwargs):
            nonlocal publication_count
            if Path(destination).parent == self.output:
                publication_count += 1
                if publication_count == 2:
                    raise OSError("injected second-publication failure")
            return original_link(source, destination, *args, **kwargs)

        with mock.patch.object(pipeline.os, "link", side_effect=fail_second_publication):
            with self.assertRaisesRegex(OSError, "injected second-publication failure"):
                pipeline.batch_png([self.pdf_a, self.pdf_b], self.output, dpi=72, tile=128)
        self.assertEqual(publication_count, 2)
        self.assertEqual(list(self.output.glob("*_page_*.png")), [], "partial batch output was left behind")
        self.assertEqual(list(self.output.glob(".cdrp_png_batch_*")), [], "staging directory was not cleaned")

    def test_batch_png_rejects_duplicate_output_basenames_before_staging(self):
        left = self.root / "left"
        right = self.root / "right"
        left.mkdir()
        right.mkdir()
        left_pdf = left / "same.pdf"
        right_pdf = right / "same.pdf"
        self.make_pdf(left_pdf, "left")
        self.make_pdf(right_pdf, "right")
        with self.assertRaisesRegex(ValueError, "duplicate PNG output basename"):
            pipeline.batch_png([left_pdf, right_pdf], self.output, dpi=72, tile=128)
        self.assertEqual(list(self.output.glob("*_page_*.png")), [])
        self.assertEqual(list(self.output.glob(".cdrp_png_batch_*")), [])

    def test_batch_png_page_limit_rejects_before_creating_stage(self):
        multi = self.root / "multi.pdf"
        self.make_pdf(multi, "multi", pages=2)
        with self.assertRaisesRegex(ValueError, "page batch limit exceeded"):
            pipeline.batch_png([multi], self.output, dpi=72, tile=128, max_pages=1)
        self.assertEqual(list(self.output.iterdir()), [])

    def test_merge_preserves_page_count_and_refuses_existing_destination(self):
        merged = self.root / "merged.pdf"
        result = pipeline.merge_pdfs([self.pdf_a, self.pdf_b], merged)
        self.assertEqual(result["status"], "MERGED_PDF_PAGES_CHECKED_VISUAL_UNVERIFIED")
        self.assertEqual(result["pages"], 2)
        self.assertTrue(merged.is_file())
        before = merged.read_bytes()
        with self.assertRaisesRegex(ValueError, "overwrite forbidden"):
            pipeline.merge_pdfs([self.pdf_a], merged)
        self.assertEqual(merged.read_bytes(), before)


if __name__ == "__main__":
    unittest.main()
