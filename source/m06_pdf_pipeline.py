#!/usr/bin/env python3
"""CDRP M06 offline evidence pipeline.

No AutoCAD access, PC3 editing, NETLOAD, shell command, or user DWG mutation.
PDF verification, PNG rendering and PDF merge are offline post-processing only.

A structural PASS NEVER establishes CAD plotting-window, font fidelity,
XREF Found At, or titleblock correctness; final human visual sign-off is required.
"""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import sys
import tempfile
import shutil

MAX_PDF = 512 * 1024 * 1024
PAPERS_MM = {
    "A0": (841, 1189), "A1": (594, 841), "A2": (420, 594),
    "A2+0.5": (420, 891), "A3": (297, 420), "A4": (210, 297)
}


def digest(path):
    h = hashlib.sha256()
    with open(path, "rb") as src:
        for buf in iter(lambda: src.read(1024 * 1024), b""):
            h.update(buf)
    return h.hexdigest()


def check_input(path):
    raw = Path(path).expanduser()
    if raw.is_symlink():
        raise ValueError("symlink PDF refused")
    p = raw.resolve(strict=True)
    if not p.is_file() or p.is_symlink() or p.stat().st_size < 64 or p.stat().st_size > MAX_PDF:
        raise ValueError("PDF is absent, not regular, or outside safe size")
    with p.open("rb") as f:
        if not f.read(8).startswith(b"%PDF-"):
            raise ValueError("PDF header missing")
        f.seek(-min(p.stat().st_size, 16384), os.SEEK_END)
        if b"%%EOF" not in f.read():
            raise ValueError("PDF EOF missing")
    return p


def open_pdf(path):
    import fitz
    p = check_input(path)
    doc = fitz.open(p)
    if not doc.is_pdf or doc.is_encrypted or doc.page_count < 1 or doc.page_count > 2000:
        doc.close()
        raise ValueError("unsupported / encrypted / empty / oversized PDF")
    return p, doc


def check_page(page, expected, tolerance):
    # MediaBox is physical paper in points, not CAD geometry window.
    box = page.mediabox
    w, h = abs(float(box.width)) * 25.4 / 72, abs(float(box.height)) * 25.4 / 72
    if not all(math.isfinite(x) and 5 <= x <= 6000 for x in (w, h)):
        raise ValueError("invalid page MediaBox")
    match = None
    if expected:
        if expected not in PAPERS_MM:
            raise ValueError("unknown expected paper")
        a, b = PAPERS_MM[expected]
        match = min(max(abs(w-a), abs(h-b)), max(abs(w-b), abs(h-a))) <= tolerance
    refs = page.get_contents()
    content = "NO_CONTENT_STREAM" if not refs else "CONTENT_STREAM_PRESENT_UNVERIFIED"
    return {
        "width_mm": round(w, 3), "height_mm": round(h, 3),
        "rotation": page.rotation,
        "effective_orientation": "LANDSCAPE" if page.rect.width > page.rect.height else "PORTRAIT",
        "paper_size_match": match, "content_evidence": content,
    }


def verify(path, expected="", pages=None, tolerance=2.0):
    p, doc = open_pdf(path)
    try:
        if pages is not None and doc.page_count != pages:
            raise ValueError(f"page count mismatch: got {doc.page_count}, expected {pages}")
        data = [check_page(pg, expected, tolerance) for pg in doc]
        if expected and any(not x["paper_size_match"] for x in data):
            raise ValueError(f"paper size mismatch: expected {expected}; actual {data}")
        return {
            "status": "STRUCTURE_CHECKED_VISUAL_UNVERIFIED", "path": str(p),
            "sha256": digest(p), "bytes": p.stat().st_size,
            "pages": doc.page_count, "page_info": data,
            "cad_window_verified": False, "fonts_verified": False,
            "xref_load_verified": False, "print_quality_accepted": False,
        }
    finally:
        doc.close()


def safe_output(path, ext):
    p = Path(path).expanduser().absolute()
    if p.suffix.lower() != ext:
        raise ValueError(f"output must be {ext}")
    if not p.parent.is_dir() or p.exists() or p.is_symlink():
        raise ValueError("output folder must exist; overwrite forbidden")
    return p


def publish_pending(pending, output):
    # Atomic no-clobber publication; never unlink an existing result.
    os.link(pending, output)
    pending.unlink()


def render_png(src, output, page_index=0, dpi=300, tile=1024, max_pixels=90_000_000, expected_paper="", expected_pages=None):
    import fitz
    from PIL import Image
    if not (72 <= dpi <= 900 and 128 <= tile <= 4096 and max_pixels <= 200_000_000):
        raise ValueError("DPI / tile / pixel budget unsupported")
    out = safe_output(output, ".png")
    verify(src, expected_paper, expected_pages)
    p, doc = open_pdf(src)
    pending = None
    try:
        if not (0 <= page_index < doc.page_count):
            raise ValueError("page index out of range")
        page = doc[page_index]
        zoom = dpi / 72.
        width = int(math.ceil(page.rect.width * zoom))
        height = int(math.ceil(page.rect.height * zoom))
        if width <= 0 or height <= 0 or width * height > max_pixels:
            raise ValueError("render pixel budget exceeded")
        image = Image.new("RGB", (width, height), (255, 255, 255))
        tiles = 0
        bleed = 8
        for top in range(0, height, tile):
            for left in range(0, width, tile):
                right, bottom = min(width, left + tile), min(height, top + tile)
                ex0, ey0 = max(0, left - bleed), max(0, top - bleed)
                ex1, ey1 = min(width, right + bleed), min(height, bottom + bleed)
                clip = fitz.Rect(ex0 / zoom, ey0 / zoom, ex1 / zoom, ey1 / zoom)
                pix = page.get_pixmap(matrix=fitz.Matrix(zoom, zoom), clip=clip,
                                      colorspace=fitz.csRGB, alpha=False)
                patch = Image.frombytes("RGB", (pix.width, pix.height), pix.samples)
                src_box = (left - pix.x, top - pix.y, right - pix.x, bottom - pix.y)
                if src_box[0] < 0 or src_box[1] < 0 or src_box[2] > patch.width or src_box[3] > patch.height:
                    raise ValueError("tile raster origin inconsistent with PDF page")
                image.paste(patch.crop(src_box), (left, top))
                tiles += 1
        with tempfile.NamedTemporaryFile(dir=out.parent, prefix=".cdrp_png_", suffix=".png", delete=False) as tmp:
            pending = Path(tmp.name)
        image.save(pending, "PNG", dpi=(dpi, dpi), compress_level=6)
        with Image.open(pending) as check:
            check.verify()
        publish_pending(pending, out)
        pending = None
        return {
            "status": "PNG_GENERATED_FROM_PDF_VISUAL_UNVERIFIED", "path": str(out),
            "sha256": digest(out), "width_px": width, "height_px": height,
            "tiles": tiles, "dpi": dpi, "source_pdf_sha256": digest(p),
            "cad_visual_accepted": False,
        }
    finally:
        doc.close()
        if pending is not None:
            pending.unlink(missing_ok=True)


def render_digest(page):
    import fitz
    pix = page.get_pixmap(matrix=fitz.Matrix(.5, .5), colorspace=fitz.csRGB, alpha=False)
    return hashlib.sha256(pix.samples).hexdigest()


def merge_pdfs(inputs, output, max_pages=300):
    import fitz
    if not inputs or len(inputs) > 200:
        raise ValueError("input count out of range")
    out = safe_output(output, ".pdf")
    documents = []
    pending = None
    try:
        before = []
        source_paths = []
        for src in inputs:
            verify(src)
            path, doc = open_pdf(src)
            if path == out:
                raise ValueError("output cannot equal input")
            documents.append(doc)
            source_paths.append(path)
            if sum(item.page_count for item in documents) > max_pages:
                raise ValueError("merged page limit exceeded")
            for page in doc:
                before.append((round(page.mediabox.width, 4), round(page.mediabox.height, 4), render_digest(page)))
        merged = fitz.open()
        try:
            for doc in documents:
                merged.insert_pdf(doc)
            with tempfile.NamedTemporaryFile(dir=out.parent, prefix=".cdrp_pdf_", suffix=".pdf", delete=False) as tmp:
                pending = Path(tmp.name)
            merged.save(str(pending), garbage=3, deflate=True)
        finally:
            merged.close()
        _, check = open_pdf(pending)
        try:
            after = [(round(page.mediabox.width, 4), round(page.mediabox.height, 4), render_digest(page)) for page in check]
            if before != after:
                raise ValueError("merged PDF page dimensions/rendered pixels changed")
        finally:
            check.close()
        publish_pending(pending, out)
        pending = None
        return {
            "status": "MERGED_PDF_PAGES_CHECKED_VISUAL_UNVERIFIED", "output": str(out),
            "pages": len(before), "inputs": [str(path) for path in source_paths],
            "sha256": digest(out), "source_sha256": [digest(path) for path in source_paths],
            "page_render_smoke_check": True, "cad_visual_accepted": False,
        }
    finally:
        for doc in documents:
            doc.close()
        if pending is not None:
            pending.unlink(missing_ok=True)


def batch_png(inputs, output_dir, dpi=300, tile=1024, max_pages=100, expected_paper="", expected_pages=None):
    """Render existing PDFs to a staged directory, then publish without overwrite.

    This is PDF->PNG post-processing, NOT CAD batch plotting. Partial OS
    visibility during publication is possible; roll back on failure.
    """
    if not inputs or len(inputs) > 100:
        raise ValueError("PDF batch size out of range")
    dest = Path(output_dir).expanduser().absolute()
    if not dest.is_dir() or dest.is_symlink():
        raise ValueError("PDF output directory unavailable")
    plans = []
    names_seen = set()
    for src in inputs:
        verify(src, expected_paper, expected_pages)
        path, doc = open_pdf(src)
        try:
            for page_index in range(doc.page_count):
                if len(plans) >= max_pages:
                    raise ValueError("PNG page batch limit exceeded")
                name = f"{path.stem}_page_{page_index+1:03d}.png"
                key = name.casefold()
                if key in names_seen:
                    raise ValueError("duplicate PNG output basename")
                names_seen.add(key)
                if (dest / name).exists() or (dest / name).is_symlink():
                    raise ValueError("PNG output already exists: " + name)
                plans.append((path, page_index, name))
        finally:
            doc.close()
    stage = Path(tempfile.mkdtemp(prefix=".cdrp_png_batch_", dir=dest))
    published = []
    try:
        results = []
        for path, page_index, name in plans:
            result = render_png(path, stage / name, page_index, dpi, tile)
            results.append({
                "source": str(path), "page_index": page_index, "name": name,
                "sha256": result["sha256"], "width_px": result["width_px"],
                "height_px": result["height_px"], "tiles": result["tiles"],
            })
        for _, _, name in plans:
            target = dest / name
            os.link(stage / name, target)
            published.append(target)
        return {
            "status": "BATCH_PNG_FROM_EXISTING_PDF_VISUAL_UNVERIFIED",
            "total": len(results), "results": results, "output_dir": str(dest),
            "cad_visual_accepted": False,
        }
    except Exception:
        for target in published:
            target.unlink(missing_ok=True)
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, OSError):
        pass
    parser = argparse.ArgumentParser(description="CDRP M06 PDF offline postprocessor")
    sub = parser.add_subparsers(dest="command", required=True)
    verify_parser = sub.add_parser("verify")
    verify_parser.add_argument("pdf")
    verify_parser.add_argument("--expected-paper", default="", choices=["", *PAPERS_MM])
    verify_parser.add_argument("--expected-pages", type=int)
    verify_parser.add_argument("--tolerance-mm", type=float, default=2)
    png_parser = sub.add_parser("png")
    png_parser.add_argument("pdf")
    png_parser.add_argument("output")
    png_parser.add_argument("--page", type=int, default=0)
    png_parser.add_argument("--dpi", type=int, default=300)
    png_parser.add_argument("--tile", type=int, default=1024)
    png_parser.add_argument("--expected-paper", default="")
    png_parser.add_argument("--expected-pages", type=int)
    batch_parser = sub.add_parser("batch-png")
    batch_parser.add_argument("folder")
    batch_parser.add_argument("inputs", nargs="+")
    batch_parser.add_argument("--dpi", type=int, default=300)
    batch_parser.add_argument("--tile", type=int, default=1024)
    batch_parser.add_argument("--expected-paper", default="")
    batch_parser.add_argument("--expected-pages", type=int)
    merge_parser = sub.add_parser("merge")
    merge_parser.add_argument("output")
    merge_parser.add_argument("inputs", nargs="+")
    args = parser.parse_args(argv)
    try:
        if args.command == "verify":
            if not math.isfinite(args.tolerance_mm) or not (0 <= args.tolerance_mm <= 10):
                raise ValueError("invalid tolerance")
            result = verify(args.pdf, args.expected_paper, args.expected_pages, args.tolerance_mm)
        elif args.command == "png":
            result = render_png(args.pdf, args.output, args.page, args.dpi, args.tile,
                                expected_paper=args.expected_paper, expected_pages=args.expected_pages)
        elif args.command == "batch-png":
            result = batch_png(args.inputs, args.folder, args.dpi, args.tile,
                               expected_paper=args.expected_paper, expected_pages=args.expected_pages)
        else:
            result = merge_pdfs(args.inputs, args.output)
        print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0
    except Exception as error:
        print(json.dumps({"status": "FAILED", "error": str(error)}, ensure_ascii=False))
        return 2


if __name__ == "__main__":
    sys.exit(main())
