# R3 Batch 05 — Offline PDF Cross-Audit and Post-Processing

**Branch:** dev/r3-source-reconciliation  
**Scope:** extend the R2-derived R3 branch with offline validation and post-processing for PDFs that already exist. This batch does not implement a new AutoCAD plot command and does not authorize M06 printing.

## 1. Integrated source

New files:

- source/m06_cross_audit.go
- source/m06_cross_http.go
- source/m06_pdf_post.go
- source/m06_pdf_pipeline.py
- source/m06_pdf_embedded.go
- source/embedded_pdf_worker.exe (29-byte non-executable placeholder)
- source/m06_pdf_post_test.go
- source/m06_cross_audit_test.go

Registered endpoints:

- POST /api/m06-cross-audit
- GET /api/m06-pdf-tool
- POST /api/m06-pdf-process

The existing UI now includes PDF cross-audit and offline PDF post-processing controls. The two UI source copies remain byte-identical.

## 2. Existing-PDF cross-audit

The cross-audit rebuilds the current M06 manifest from session-scoped L5 measurements and expects each PDF to use the exact manifest FilenameStem plus .pdf.

Per frame it records:

- original DWG SHA-256 and whether it still matches the L5 measurement;
- PDF SHA-256, file size and page count;
- PDF MediaBox paper size and effective orientation;
- measured frame world bounds as a reference only;
- missing, malformed, duplicate, changed or non-regular PDF blockers.

The audit rechecks source DWG hashes after processing. A source change invalidates the report. PDF symlinks are rejected.

A matching filename and a structurally valid PDF are not proof that the PDF was plotted from that DWG. Therefore every receipt remains blocked for CAD/PDF provenance, CAD plot-window verification, fonts, XREF Found At and visual review. The report hard-codes Approved=0 and PrintCalls=0.

## 3. Offline PDF operations

The fixed embedded Python script supports:

1. Verify a PDF's header/EOF, encryption status, page count, MediaBox and expected paper.
2. Render a selected page to PNG using tiled rendering and a pixel budget.
3. Merge multiple PDFs while checking page order, page MediaBoxes and low-resolution rendered pixel digests.
4. Batch-render pages from multiple PDFs into PNG files through a staging directory.

Path handling is basename-only for inputs/outputs. Input symlinks and non-regular files are rejected. Existing outputs are never overwritten. PNG and merged PDF publication uses atomic no-clobber hard links. Limits cover PDF size, page count, DPI, tile size, total pixels and batch pages.

This pipeline only processes existing PDFs. It does not generate PDFs from DWGs, invoke AutoCAD, alter PC3/CTB, or claim visual correctness.

## 4. A2+0.5 support

The offline PDF paper table now explicitly recognizes A2+0.5 as 891 × 420 mm. Both landscape and portrait orientation are checked. This is separate from the drawing-frame candidate tolerances in L5/M06, which use long-edge ±0.50% and short-edge ±1.25%.

## 5. Runtime and packaging status

The embedded worker file is still the explicit 29-byte marker CDRP_WORKER_NOT_PACKAGED_YET. It is not an executable and is never advertised as a portable worker.

- Developer/source mode may use an installed Python 3 runtime with PyMuPDF and Pillow.
- CDRP_PDF_BUNDLED_ONLY=1 fails closed when a real worker is absent.
- A self-contained single-EXE release is BLOCKED until a Windows x64 PyInstaller worker is built, verified as a PE executable, embedded, hash-checked and exercised through the final EXE.
- PyMuPDF distribution licensing (AGPLv3 or commercial) must be resolved before redistributing a bundled worker.

## 6. Regression coverage added

- unsafe PDF names, traversal, reserved names and overwrite attempts;
- optional external Python runtime and bundled-only failure behavior;
- real PDF verify, tiled PNG, batch PNG and merge path;
- synthetic A2+0.5 891 × 420 mm MediaBox;
- cross-audit source hash binding and post-audit source recheck;
- PDF symlink rejection, missing PDF and forged manifest rejection;
- zero approval and zero print-call invariant;
- active CAD task serialization for the cross-audit endpoint;
- CI source-contract checks for all R3 routes, embedded assets, PDF pipeline and UI controls.

## 7. Validation status

The FIX5 source archive was independently tested in the local runtime:

- Go unit tests: PASS
- Go race tests: PASS
- Go vet: PASS
- Python PDF pipeline tests: 6/6 PASS
- Synthetic A2+0.5 MediaBox check: PASS (891 × 420 mm, landscape)
- Earlier Windows amd64/386 cross-builds: PASS on the FIX5 candidate source tree

These are candidate-only results. They do not prove the exact current R2-derived R3 GitHub branch compiles.

The exact R3 branch still lacks an allocated GitHub Actions runner: both workflows previously failed with runner_id=0 and no execution steps. The new PDF and cross-audit source has not yet passed a full exact-branch Go build in CI.

AutoCAD 2014 real-DWG measurement, GUI reopen, actual -PLOT output, PC3/CTB/media validation, PDF/DWG visual comparison and final Windows portable packaging remain NOT RUN.

## 8. Batch 06 gates

1. Obtain an executable runner or reproducible local checkout for the exact R3 HEAD; run gofmt, Go tests, race tests, vet, UI JavaScript syntax, both AutoLISP balance checks and Windows x64 build.
2. Build the embedded PDF worker on Windows x64 using pinned PyMuPDF/Pillow/PyInstaller versions; verify PE signature/size/hash and bundled-only invocation.
3. Add the final EXE self-test and release manifest only after the worker is real and the exact branch passes.
4. Conduct AutoCAD 2014 host tests on copied DWGs: L5 read-only probe, M04 candidate reopen/placement residuals, M06 PC3/CTB/media/window verification, then PDF output.
5. Keep print execution disabled until host evidence and visual approval are recorded.

**Batch 05 status:** offline PDF source and UI integration committed; self-contained packaging and AutoCAD host acceptance remain blocked.


## 9. Windows x64 portable build entrypoint

Added tools/build_windows_portable.ps1. On a Windows x64 build machine it:

1. Creates an isolated Python x64 virtual environment.
2. Installs pinned PyInstaller 6.22.3, PyMuPDF 1.26.7 and Pillow 12.3.0.
3. Builds a one-file PDF worker and checks the PE MZ signature and minimum size.
4. Generates a synthetic A4 PDF and smoke-tests the standalone worker.
5. Temporarily replaces the 29-byte source placeholder, runs Go tests with CDRP_PDF_BUNDLED_ONLY=1, Go vet, Python source-contract tests, R2/R3 gates, and a Windows x64 Go build.
6. Writes a SHA-256 release manifest, then restores the original source placeholder even on failure.

The script has not been executed here: this runtime is not Windows x64 and has no Windows PyInstaller build environment. It is a reproducible build procedure, not evidence that a portable EXE has been produced. The 29-byte placeholder remains in Git.


## 10. Exact branch snapshot and latest CI observation

- Final source/tool/CI identity manifest: docs/source-manifest-r3-batch05-lockguard-20261203.json
- Manifest source commit: d10d033e5685035a6b00731517ff3a4c44414b3c
- The subsequent manifest-only commit advances the branch but does not change the pinned source/tool/CI blobs.
- Latest push and pull-request CI jobs (run IDs 47032290691 and 47032298564) both failed before allocating a runner: runner_id=0, empty runner_name, zero steps. Runner smoke run 47032290785 failed the same way. This is an infrastructure gate; no code test was executed.
- The Windows portable build script is committed but has not been run on Windows. No EXE, installer or release ZIP is claimed.


## 11. AutoCAD 2014 L5 host acceptance harness

Added tools/run_l5_host_acceptance.ps1. On the user's Windows CAD workstation it:

- requires Windows ANSI code page 936 and an explicitly selected accoreconsole.exe;
- copies the selected DWG to a unique sibling snapshot so relative paths remain in the same folder;
- confirms snapshot bytes match the original before launch;
- runs the L5 probe with AutoCAD 2014 /readonly;
- checks ACADVER 19.1, snapshot DWG name, protocol records, UNITS, per-record COUNTS, final RESULT MEASURED and absence of ERROR records;
- verifies both original DWG and disposable snapshot SHA-256 values remain unchanged;
- saves JSON, TSV and console logs under %LOCALAPPDATA%\\CDRP2014\\host_acceptance.

This harness has not been executed because no AutoCAD 2014 host is available in this runtime. It is an evidence-gathering tool for the actual Windows workstation, not a claim of host acceptance.


## 12. Open-DWG / stale-lock protection

A final safety pass added checkNoDWGLock for .dwl and .dwl2 sidecars. L5 refuses to measure an original DWG that appears open or has a stale lock; M04 selectors/previews and M06 manifest/cross-audit endpoints refuse cached evidence if a lock appears before or during processing. The L5 host harness also checks these sidecars before launch and after completion.

This prevents a disk snapshot from being presented as the current in-memory CAD document when the user has unsaved edits. A stale lock is not auto-deleted; first verify that no AutoCAD process owns it, then resolve it manually.
