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
