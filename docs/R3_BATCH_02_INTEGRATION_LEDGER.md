# R3 Batch 02 — Source Conflict Ledger and Local Reverification

Date: 2026-12-03
Canonical branch: `dev/r3-source-reconciliation`
Snapshot commit: `a905053c0b10cb9d2e0ae8615c2598f1d7933587`
Snapshot tree: `fae1e85aa5b5d8da888ce6bf4c1882759d5be323`
FIX5 source archive: `CDRP_v0.2.5_TEXT_CAD_FIX5_SOURCE.zip`
FIX5 archive SHA-256: `4e795ea848040bc7d3687b5aff989ac233e7cc9ff2bf0635c71ace75d4321efa`
Embedded baseline archive SHA-256: `02d428f1d12e1048bf4aff9a5a03c803566690856bb1dc0c56dd5a72fbe542dd`

## 1. Exact Git Blob reconciliation

A read-only Python tool now computes Git blob SHA-1 values using Git's object format and compares the extracted candidate source against the canonical Git tree manifest. It never copies, overwrites, deletes, follows symlinks, or applies patches.

Fresh result across the union of the two source trees:

| Classification | Count | Meaning |
|---|---:|---|
| IDENTICAL | 4 | Exact byte identity |
| CHANGED_CONFLICT | 8 | Same path, different bytes; serial semantic merge required |
| MISSING_IN_CANDIDATE | 10 | R2/canonical files absent from FIX5 candidate |
| CANDIDATE_ONLY | 32 | Candidate-only source/test/asset paths requiring dependency and ownership review |
| Total union | 54 | 22 canonical + 44 candidate - 12 shared paths |

### Exact identical files
- `source/encoding_other.go`
- `source/encoding_windows.go`
- `source/go.mod`
- `source/m06_layout_pdf.lsp`

### Exact changed conflicts
- `source/BUILD_WINDOWS.bat`
- `source/UI_index.html`
- `source/core.lsp`
- `source/engine.go`
- `source/engine_test.go`
- `source/main.go`
- `source/server.go`
- `source/ui/index.html`

### Canonical R2 files missing from FIX5
- `source/m06_advanced_2018.lsp`
- `source/m06_frame_jobs.go`
- `source/m06_frame_jobs_test.go`
- `source/m06_frame_template.dxf`
- `source/m06_frames.go`
- `source/m06_plot.cs`
- `source/m06_plot.go`
- `source/xref_report.cs`
- `source/xref_report.go`
- `source/xref_report_test.go`

This is a direct proof that replacing the canonical source folder with FIX5 would drop existing M06 frame/plot and XREF capabilities. Full-folder overlay is prohibited.

## 2. API and asset integration findings

- Canonical R2 `AppServer` has `core`, `files`, `plans`, `drawingScans`, native M06 plot state, and `/api/replan`, `/api/m06-frame`, `/api/m06-plot`. It does not yet have FIX5's `l5core` and `l5Audits` fields.
- FIX5 L5/M04/M06 HTTP handlers require `l5core`, `l5Audits`, and existing imported-DWG `files` state. The current canonical `Preview` schema also differs from FIX5: FIX5 preflight consumes `Inserts`; canonical R2 preview carries model-frame/plot-layout fields and does not expose the same FIX5 text-audit shape.
- Canonical `main.go` embeds R2 assets: `m06_advanced_2018.lsp`, `m06_frame_template.dxf`, `m06_plot.cs`, and `xref_report.cs`. FIX5 `main.go` instead embeds the L5 read-only LISP and FIX5 UI/PDF assets. Embed list and initialization must be merged, not replaced.
- Canonical R2 `server.go` and FIX5 `server.go` have different route sets and server-state contracts. Routes and AppServer fields must be reconciled serially.
- FIX5's M06 fusion/cross-audit/PDF runner contracts are not equivalent to R2's CAD-native M06 plot execution and frame-job system. Keep both workflows until their input, authorization, receipt, output and rollback semantics are proven equivalent.

## 3. Fresh isolated FIX5 source tests

Executed against the immutable extracted FIX5 source snapshot, not the canonical integrated tree:

| Command / check | Result |
|---|---|
| `go test -count=1 -timeout=90s ./...` | PASS |
| `go vet ./...` | PASS |
| `go test -race -count=1 -timeout=150s ./...` | PASS |
| Python PDF suite: `python -m unittest discover -s tests -v` | PASS, 6 tests |
| Node 22.16.0 inline UI script syntax | PASS, 1 block |
| Windows amd64 cross-build | PASS, PE32+ |
| Windows 386 cross-build | PASS, PE32 |

These are candidate-local results only. They do not prove integrated canonical compilation or native CAD behavior.

### PDF worker status
`source/embedded_pdf_worker.exe` is 29 bytes and identified as ASCII text, not a Windows executable. FIX5's code correctly fails closed unless a real MZ worker larger than 128 KiB is embedded. Portable single-EXE packaging therefore remains blocked.

## 4. R2 historical asset boundary

The R2 bundle/source ZIP in Project Library did not expose an authorized raw-byte materialization path in this runtime. Its prior recorded verification is retained as historical evidence only; this batch did not freshly re-run bundle verification or 53/53 blob comparison. The embedded FIX5 baseline ZIP is v0.2.5 source, not the R2 Git bundle and must not be relabelled as R2.

## 5. Integration order with non-overlapping ownership

1. Add unique pure modules and their tests in dependency order: L5 parser/measurement → L5 preflight → M04 alignment → M06 fusion/cross-audit → runner/PDF post.
2. Reconcile shared `engine.go` and `core.lsp` serially, retaining R2 model-frame/XREF/plot semantics and FIX5 text/GUI safety semantics.
3. Reconcile `server.go` serially: state fields, request/receipt schemas, auth, cancellation and route registrations; preserve R2 replan/frame/plot routes.
4. Reconcile `main.go` and `BUILD_WINDOWS.bat`: embed all R2 and FIX5 assets, keep the PDF worker fail-closed, make the portable build replace the marker only after validating a real PE worker.
5. Reconcile UI copies from one canonical source and verify byte identity; no parallel edits to either copy.
6. Run integrated Go/race/vet, Python PDF, JS/DOM, LISP/C# checks, Windows builds and source-to-package manifest tests.
7. Only then package a new TEST build. AutoCAD 2014/2018 host and real PDF/PNG output acceptance remain separate gates.

## 6. Execution truth

This environment exposes one model orchestration and GitHub/file tools; no independent coding agents or multiple writable local worktrees were invoked. The workstreams above were audited as isolated write sets, but this batch is labelled `SERIAL_ORCHESTRATION`, not true parallel execution. No source module is claimed integrated by this ledger.


## 7. Batch 02 implementation and verification addendum

### Committed audit tooling
- `tools/reconcile_sources.py` — commit `fa7953f2431b126d524feec455493ae17f919fb9`, blob `37354865ba2889928f40ba2b2c7b5faa6efc78d8`.
- `tools/test_reconcile_sources.py` — commit `6e19193e800b4bbb955b288d140967850928106f`, blob `d54e8a9b5736788483d9567f903bd8c3326a7a16`.
- `docs/source-manifest-r3-20261203.json` — blob `8e434b75a21d62b76ea4694ab9c3107b38a92bb9`.
- CI workflow now runs `python -m unittest discover -s tools -p 'test_*.py' -v`.
- `docs/R3_BATCH_01_SOURCE_AUDIT.md` was corrected: the six FIX5 PDF Python tests freshly pass; ReportLab absence was not a blocker for this suite.

### Audit-tool tests
Local Python 3 unit tests: 3/3 PASS:
- identical / changed / missing / candidate-only classification;
- symlink rejection without following the target;
- manifest path traversal rejection.

The tool is read-only and has no copy/overwrite/patch behavior. Its strict mode returns exit code 2 when changed conflicts, missing canonical files, or unsafe symlinks are present.

### Fresh FIX5 candidate-only verification
- `go test -count=1 -timeout=90s ./...`: PASS (18.2s).
- `go vet ./...`: PASS (separate bounded rerun).
- `go test -race -count=1 -timeout=150s ./...`: PASS (20.3s).
- `python -m unittest discover -s tests -v`: PASS (6/6, 2.35s).
- Node v22.16.0 inline UI script syntax: PASS (1 inline block).
- Windows amd64 cross-build: PASS, PE32+; output SHA-256 `809af7f9e306967a821d3c73565071f0cc7677b27925f99cdb0381c827bc09f9`.
- Windows 386 cross-build: PASS, PE32; output SHA-256 `a3dc4c4fb63a33388244ed0041d942e19f2a648164e5af200f7dc8ed6bab629c`.
- The first combined chained test invocation timed out after the unit test phase; vet and race were then rerun independently and passed. Preserve the timeout as the first-attempt record.

### CI / runner status
On current source/docs HEAD `d65f7f04db289cd4f42f491d85349b48b99b00a5`, tree `59cdb6c37443cfa292f3aeeec54f1c180e2c64b9`:
- CAD Drawing Repair Pro CI run `47008314518`: failure, job step list empty (`steps=[]`), no runner step evidence or retrievable logs.
- Minimal Runner Smoke run `47008314634`: failure, job step list empty (`steps=[]`), no runner step evidence or retrievable logs.
- Both are `ENVIRONMENT_BLOCKED / NOT_RUN`, not code test failures and not passes. One controlled retry on the original CI and the minimal smoke workflow have already been used. Stop retries.

## 8. Current safe boundary

The canonical source branch has only audit/tooling/documentation/workflow changes in Batch 02. No FIX5 product source file has yet been copied into the canonical R2 tree. This is intentional: the eight shared-file conflicts and ten R2-only files require a source-level semantic merge; the local runtime does not have the canonical private checkout, the R2 Project bundle/source ZIP has no authorized raw-byte materialization path, and both GitHub Actions jobs currently have no runner steps. Until an integrated checkout is available and compiled, do not label any candidate-only module as integrated.

Next implementation gate: obtain a clean local checkout of the exact canonical commit/tree and the verified R2 bundle/source archive, then transplant unique modules in dependency order and merge shared files serially. If those exact inputs remain unavailable, continue read-only source/API contract review only; do not invent an integrated build.


## 9. Round 2 — R2 contract freeze and regression detector

Added:
- `tools/check_r2_contracts.py` — commit `934b181b8a60313979abc11cc9f7bec769d635d7`.
- `tools/test_r2_contracts.py` — commit `b2a22fa96ab09776fc75b5e4d58bbb421feaa54b`.
- CI now runs the reconciliation and R2 contract unit tests, then runs the R2 contract checker against the checked-out canonical tree.

Local contract-test suite: 6/6 PASS (3 source-reconciliation tests + 3 R2 contract-gate tests).

The checker was deliberately run against the FIX5 candidate tree as a negative control. It exits 1 and reports **16 concrete R2 contract regressions**:
1. JobState.ScanToken removed.
2. Preview.ModelFrames, FrameError, PlotStyleMode and PlotLayouts removed.
3. ResultRow.FrameChecksum, ModelFrames and FrameError removed.
4. RequestApply.ScanToken removed.
5. AppServer.drawingScans, nativePlot and plotCatalog removed.
6. R2 routes `/api/replan`, `/api/m06-frame`, `/api/m06-plot` removed.
7. M03 subclass, XData, proxy-byte and Tianzheng read-only markers removed from FIX5 core.lsp.
8. R2 embedded assets `m06_advanced_2018.lsp`, `m06_frame_template.dxf`, `m06_plot.cs`, `xref_report.cs` omitted from FIX5 main.go.

This is not a test failure of the canonical branch; it is a deliberate negative-control result proving the gate catches the exact unsafe overlay regression.

### M04 geometry preservation requirement

The M04 integration must preserve the existing A2+0.5 long-frame contract: 891 × 420 mm, with the 891 mm axis treated as the extension direction. Keep the direction-aware short-edge tolerance 1.25% and long-edge tolerance 0.5%; do not classify the 420 mm short edge as an enlarged frame or substitute an undirected bounding-box match. This is a required regression gate, not yet a newly host-verified result.

## 10. Latest Git / CI snapshot

After adding the R2 contract gate and CI invocation:
- Branch HEAD: `6fbe751731a6a23f843d66a5cecdd37808c8a56b`
- Tree: `33b00998b55d524dd983348393dba1c11c19039f`
- CI run `47009175463`: completed with failure, job has `steps=null` and `steps=[]`, no runner logs.
- Runner smoke `47009175270`: completed with failure, job has `steps=null` and `steps=[]`, no runner logs.
- These automatically triggered runs confirm the same runner-allocation/environment block. No manual retries were made after the one controlled retry and smoke diagnostic.

## 11. Versioned skill availability

The Project Library search currently returns Software Development & Adversarial Audit Skill v1.8.0. The user-designated v1.8.2 final text was not found in the available Library sources during this batch. This report therefore does not claim to have read or applied unseen v1.8.2-only changes; the evidence-first, single-canonical-tree, real-parallelism and stop/retry rules from the available v1.8.0 text were followed.


## 12. Round 3 — M04 A2+0.5 tolerance correction

A source review of canonical `source/m06_frames.go` found a concrete mismatch: both short and long edge checks used 0.5%, while the accepted A2+0.5 rule requires a 1.25% short-edge tolerance and 0.5% long-edge tolerance.

Implemented on the canonical branch:
- `source/m06_frames.go`: short-edge threshold changed from 0.5% to 1.25%; long-edge threshold remains 0.5%. Commit `f3c4974a72c353d4d6ceea97ca320a778bcb7764`, blob `be09b079220327e875b72b5e6d01412b04930561`.
- `source/m06_frames_test.go`: seven boundary cases for A2 exact, A2+0.5 exact, short-edge 1%, short-edge 1.25%, short-edge above 1.25%, long-edge within 0.5%, and long-edge above 0.5%. Commit `320a689860dcfe6010a2590873dad344312c306f`, blob `26185bd56ab1f75ec0e9fe00edb7a2853d84f708`.

Isolated Go harness verification:
- New tolerance implementation: `go test -count=1 -v ./...` PASS (7/7); `go vet ./...` PASS.
- Differential negative control with the old 0.5% short-edge threshold: test fails exactly on 1% and 1.25% short-edge cases. This confirms the regression test detects the old defect.
- This is an isolated function-level harness, **not** a full canonical Go build/test. Integrated CI remains blocked by runner allocation with no steps/logs.

### Remaining M04 limitation — orientation evidence

The same source still computes `long, short := math.Max(width, height), math.Min(width, height)`. The current FRAME protocol carries axis-aligned min/max extents, not ordered oriented frame vertices/extension-axis evidence. Therefore the tolerance defect is corrected, but the requirement to identify the actual extension axis/orientation is **NOT_RESOLVED**. Do not mark M04 geometry recognition complete until the CAD-side FRAME protocol supplies real axis/orientation evidence and tests rotated/non-axis-aligned frames.

## 13. Batch 02 current implementation state

- Source reconciliation tool + tests: committed.
- R2 compatibility contract gate + tests: committed.
- R2 source overlay prevention: verified by 16-finding FIX5 negative control.
- M04 short-edge tolerance correction: committed; isolated unit tests pass.
- M04 extension-axis/orientation evidence: open.
- FIX5 L5/M04/M06 modules: not yet integrated.
- R2 bundle/source ZIP fresh byte verification: blocked by unavailable raw-byte materialization.
- Full canonical build, GitHub CI, AutoCAD 2014/2018 host, real PDF/PNG print output: not accepted / not tested.


## 14. Round 3 cross-module dependency check

A further read-only symbol scan against the canonical source tree found one additional compile blocker for direct L5 transplantation:

- FIX5 `l5_measure.go` calls `makeStagingCopy`.
- The canonical R2 Go source files `engine.go`, `server.go`, `m06_plot.go`, `m06_frame_jobs.go`, `m06_frames.go`, and `xref_report.go` do not define `makeStagingCopy`.
- Canonical `engine.go` does define the required `runConsole(parent, console, dwg, mode, core, changes)` and `shaFile(path)` helpers.
- Therefore L5 measurement is not a file-only transplant: it needs a separately reviewed read-only snapshot helper (or a narrowly adapted L5 caller) with a test proving source hash stability, snapshot identity, cleanup and no write to the original DWG.
- FIX5 L5 preflight also consumes `Preview.Inserts`, while the R2 Preview currently does not expose that field. Populate it from the verified scan record without dropping R2's model-frame/plot-layout fields.
- FIX5 HTTP handlers require `AppServer.l5core` and `l5Audits`; add these to the existing R2 AppServer rather than replacing its drawingScans/nativePlot/plotCatalog state.

This check narrows the first integration patch set and prevents a predictable compile or safety regression. No L5 module is yet labelled integrated.


## 15. R3 Batch 03 handoff

The next-stage source import and independent test record is in [R3_BATCH_03_SOURCE_IMPORT_AUDIT.md](R3_BATCH_03_SOURCE_IMPORT_AUDIT.md).

New canonical M04 fields in source/m06_frames.go expose the world-AABB long axis while explicitly leaving CAD-local orientation unverified. The matching Go tests are in source/m06_frames_test.go. These changes are module-tested in an isolated harness; they are not represented as a full repository build.

Raw FIX5, M04 v0.2.1 and M06 v0.2.2 source archives were acquired, ZIP CRC-checked, and independently tested. R2/R3 Project source ZIPs and Git bundles remain unavailable as raw bytes; the exact R2 Git commit/tree remains the canonical code baseline. The 29-byte FIX5 PDF worker placeholder is not a valid portable worker.

Batch 03 does not claim L5/M04/M06 integration or a releasable package. Next code work is the L5 read-only snapshot/protocol transplant, followed by serial shared-contract integration, while preserving R2's existing native M06 frame/plot and XREF behavior.
