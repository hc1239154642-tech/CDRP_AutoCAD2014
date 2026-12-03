# CAD Drawing Repair Pro — R3 源码归集与开发计划

**记录类型：** Phase 0 Inventory + Phase 1 Reconcile（只读审计记录）
**记录日期：** 2026-12-03
**目标宿主：** AutoCAD 2014（主目标）；AutoCAD 2018（独立兼容目标）
**状态：** SOURCE_RECONCILIATION_IN_PROGRESS；本文件提交不代表代码集成或宿主验收通过。

## 1. 唯一规范开发线

- Repository：`hc1239154642-tech/CDRP_AutoCAD2014`（Private）
- Canonical branch：`dev/r3-source-reconciliation`
- Branch starting commit：`526b575312e9d168a8a90cd30ca5eacead1fb6d8`
- Starting Tree SHA：`8ea3bf305825e80c51a90606b2f2bc2eb11d793c`
- Base branch：`portable-m04-frame-size-test`
- Remote main：`7f55ad7b2ac6fe90631097711c5e34c6e6d0a88e`
- Working-tree state：GitHub branch created and verified identical to base; no local checkout of this remote branch is available in this runtime. Local R2 checkout is evidence/recovery input, not a second writable canonical tree.
- Rollback point：starting commit above; base branch remains unchanged.

选择依据：`portable-m04-frame-size-test` 相对 `main` ahead 31 commits；`m04-source-integration` ahead 30 commits；`portable-m04-m06-test` is a divergent packaging branch. The selected branch contains the M04 frame-size source and test package, plus the later `xref_report.cs` change. Existing branches are not rewritten.

## 2. Source-surface manifest

| Candidate | Surface | Size | SHA-256 / identity | State |
|---|---|---:|---|---|
| R2 source ZIP | Library | 551,523 B | `2444a684b6e297f595139dfd98a4aa3e1c8b457e640b916f371eaa36c5576a0d` | ZIP integrity PASS; 53 files |
| R2 Git Bundle | Library/local recovery | 523,660 B | `dfd17110a42fb942d98c32e7151aede29b53d1aa0484c7005a5245b4319797a8` | Bundle verify + clean clone PASS |
| R2 local HEAD | Local Git evidence | — | `6ea87ad8282c016c8e56b3a48bc8b0e77197ab50` | Tree `0caf2804da043d5a5ad763a5fb579dcf212b9b5c` |
| R1 local base | Local Git evidence | — | `22f93083a002bd1b0fa8c7f9eaa957683a8d8abb` | Tree `63ec116ab907d3aef98f29eba100a6734b462dc8` |
| FIX5 source ZIP | Library | 438,726 B | `4e795ea848040bc7d3687b5aff989ac233e7cc9ff2bf0635c71ace75d4321efa` | ZIP integrity PASS; 76 entries |
| FIX5 full package | Library | 6,201,673 B | `070a051073cd4f02751f76973154b25d01942cf3ca2c7d72080cebe9e7d9c037` | ZIP integrity PASS; 79 entries |
| FIX5 immutable baseline ZIP | Nested in FIX5 | 179,842 B | `02d428f1d12e1048bf4aff9a5a03c803566690856bb1dc0c56dd5a72fbe542dd` | ZIP integrity PASS; 46 entries |
| FIX5 x64 EXE | Library/full package | 6,547,968 B | `a7502ffb915bc3e7261fa803575446d90f7ae7a041c196ce067b0b65071870f8` | PE32+; matches FIX5 manifest |
| FIX5 x86 EXE | Full package | 6,276,096 B | `7ee9f6ad2782af03d18363fb89546c2852a0db95b90c38d005ccddf65837de8e` | PE32; matches FIX5 manifest |
| Remote base | GitHub | — | commit `526b575...`, tree `8ea3bf...` | Read back; branch base verified |

R2 source ZIP was compared file-by-file with local Git HEAD: 53/53 tracked files match exact Git blob hashes; no missing, extra or mismatched ZIP entries.

FIX5 `SHA256SUMS_FIX5.txt`: 75 listed entries checked; all available entries match. The two EXEs are intentionally outside the source ZIP and were separately checked against the manifest and PE architecture.

## 3. Git ancestry reconciliation

- Remote R2 local commits `22f9308` and `6ea87ad` cannot be fetched from `CDRP_AutoCAD2014`; they are not ancestors of the remote repository.
- The R2 bundle's origin is a local bundle path, not the GitHub remote.
- R2 is therefore a valid local recovery snapshot with its own tree, but not a Git merge candidate against remote main.
- The selected remote branch is the only canonical writable code line for this batch. R2 and FIX5 remain read-only evidence inputs until their file changes are reconciled.

## 4. Per-file reconciliation summary

Three-way source comparison was performed across v0.2.5 baseline, FIX5 source, and R2 source.

- Baseline source: 36 files.
- FIX5 source: 44 files.
- R2 source: 53 files.
- Four files are byte-identical across all three source snapshots.
- Six FIX5 files changed from its embedded baseline and must be retained with their FIX5 patches/tests.
- Eight FIX5 source files are additions absent from R2.
- Eighteen source/test files are present unchanged in both FIX5 and its baseline but absent from R2.
- Seven shared files differ across baseline/FIX5/R2 and require semantic merge, not overwrite.

### FIX5 capability files absent from R2

`cad_resolver.go`, `gui_cad.go`, `gui_cad_test.go`, `text_diagnostics.go`, `l5_http_test.go`, `l5_measure.go`, `l5_measure.lsp`, `l5_measure_http.go`, `l5_measure_test.go`, `l5_preflight.go`, `l5_preflight_test.go`, `m04_alignment.go`, `m04_alignment_http.go`, `m04_alignment_test.go`, `m06_cross_audit.go`, `m06_cross_audit_test.go`, `m06_cross_http.go`, `m06_fusion.go`, `m06_fusion_http.go`, `m06_fusion_test.go`, `m06_pdf_embedded.go`, `m06_pdf_embedded_test.go`, `m06_pdf_pipeline.py`, `m06_pdf_post.go`, `m06_pdf_post_test.go`, `m06_runner.go`, `m06_runner_http.go`, `m06_runner_test.go`, `mock_console_test.go`, and `testdata/a4_fixture.pdf`.

These are not declared obsolete. They are preservation requirements pending interface mapping and integration tests.

### R2 capability files to preserve

R2 adds M03 proxy/Tianzheng read-only diagnostics; M06 PDF structural inspection; M06 frame jobs, frame template and frame tests; AutoCAD 2018 advanced LISP; M04 A2+0.5 test fixture/results; and additional XREF/plot diagnostics. These are not automatically equivalent to FIX5 L5/M04-alignment/M06-cross-audit/fusion/runner modules.

### Shared files requiring semantic merge

`main.go`, `server.go`, `engine.go`, `engine_test.go`, `core.lsp`, `UI_index.html`, `ui/index.html`, `BUILD_WINDOWS.bat`, `m06_plot.go`, `xref_report.cs`, `xref_report.go` and associated tests. Do not replace any of these wholesale without interface and regression evidence.

## 5. Findings and gates

| ID | Severity | Finding | Evidence / required action |
|---|---|---|---|
| CDRP-R3-001 | P0 | Interactive `c:CDRP_SCAN` in remote base and R2 core lacks the unsaved-document `DBMOD` fail-closed guard. FIX5 core has this guard. | Add guard before writing the report; test unsaved drawing produces no scan report and no file identity mismatch. Then AutoCAD 2014 host-test. |
| CDRP-R3-002 | P1 | M03 proxy/Tianzheng diagnostics are absent from remote base. | Semantically transplant R2 `cdrp:subclasses`, XData app extraction, proxy-byte count and read-only classification; preserve existing core contracts. |
| CDRP-R3-003 | P1 | R2 tree omits FIX5 L5 measurement/preflight, M04 alignment, M06 cross-audit, fusion, runner, PDF post-processing and GUI scan modules. | Map each module's routes/types/UI entry/tests; integrate without duplicate state machines or handlers. |
| CDRP-R3-004 | P1 release gate | FIX5 `source/embedded_pdf_worker.exe` is exactly 29 bytes: `CDRP_WORKER_NOT_PACKAGED_YET\n`. | Current tests correctly prevent advertising it as a portable worker. Build and verify a real worker or keep the capability explicitly external/blocked. |
| CDRP-R3-005 | P0 release gate | R2 package has no machine-readable BUILD-IDENTITY binding source commit/tree to EXE/ZIP hashes. | Add build identity; build from clean checkout at exact commit; compare every package file to the source tree. |
| CDRP-R3-006 | P1 | Shared source files contain different internal version strings and feature histories. | Establish one product/core version contract; do not update version labels until integration tree and package identity are fixed. |

## 6. Verification evidence

### FIX5 source, re-run in isolated extracted directory

- `go test -count=1 -timeout=45s ./...`: PASS (101 Go test functions).
- `go vet ./...`: PASS.
- `go test -race -count=1 -timeout=45s ./...`: PASS.
- Python `unittest discover -s tests -v`: PASS (6 tests).
- Node `--check` for both UI scripts: PASS; `UI_index.html` and `ui/index.html` identical.
- Environment note: Go mock tests require PATH to resolve system `/usr/bin/python3`; the default `python3` shim in this runtime starts an unrelated artifact warmup and hangs. Re-run with system Python passed. Python test process emitted the same unrelated warmup warning but all six tests completed PASS.

### R2 local source

- Previous R2 report records 99 non-M04 + 7 M04 Go tests PASS, Go Vet PASS, Race subset PASS, Node syntax PASS and Windows x64/x86 cross-build PASS.
- These results apply to R2's own local tree, not to the canonical GitHub branch or FIX5-integrated source.

### Not run / blocked

- GitHub Actions / commit status: no workflow runs and no status checks were returned for the selected base commit.
- AutoCAD 2014 Core Console real DWG scan/repair/reopen: NOT_TESTED.
- AutoCAD 2014 actual PDF/PNG print-driver and visual-output verification: NOT_TESTED.
- AutoCAD 2018 compatibility: NOT_TESTED.
- Windows portable PDF worker build and exact installed-package acceptance: NOT_TESTED.
- Production acceptance: NOT_ACCEPTED.

## 7. R3 execution DAG

1. **R1 — Safety and contract restoration:** DBMOD scan guard; preserve M02 text measurement/rollback; preserve M04 frame size, Saved Path/Found At, alignment and source hash checks; integrate M03 read-only diagnostics.
2. **R2 — Capability fusion:** add L5 measurement/preflight, M04 alignment, M06 cross-audit/fusion/runner/PDF post; reconcile route/state/UI entry points; keep one shared job/evidence contract.
3. **R3 — Adversarial closure:** boundary enumeration, binary-search failure minimization, fault injection, rollback, old-feature regression, build identity and clean-checkout package verification.

Work mode: `SERIAL_ORCHESTRATION` (one model/toolchain; no independent agents or parallel worktrees claimed). Shared files and public contracts have one writer. Local tests, CI, CAD host tests and output verification remain separate acceptance layers.

**Exit condition:** no release label until all P0 gates are closed, full Go/Python/UI tests pass on the integrated canonical commit, package hashes match its tree, and AutoCAD 2014 host/output evidence is recorded. Until then the branch is development/TEST only.


## Batch 01 status correction — 2026-12-03

The original finding table above is a planning snapshot and is stale for two items when evaluated against the current canonical branch head `55cb4ea6dd3d047f788062a59f9e09c6be53809b`:

- **CDRP-R3-001: IMPLEMENTED + SOURCE_TESTED.** `source/core.lsp` checks `DBMOD` before report creation and scan execution. `source/engine_test.go` verifies ordering.
- **CDRP-R3-002: IMPLEMENTED + SOURCE_TESTED.** `source/core.lsp` extracts subclass/XData metadata, counts proxy bytes, and classifies Tianzheng/AEC/proxy objects read-only. `source/engine_test.go` verifies metadata preservation and helper contracts.

These are not AutoCAD host acceptance. Host status remains `NOT_TESTED`.

The FIX5 source snapshot has been independently extracted and re-tested in an isolated directory. Fresh results: Go tests PASS, vet PASS, race PASS, inline JS syntax PASS, UI copies byte-identical, Windows amd64/386 cross-build PASS with manifest-matching EXE hashes, Chromium mock PASS. Python PDF tests are ENVIRONMENT_BLOCKED because system Python lacks ReportLab; no dependency was installed. FIX5 Portable PyInstaller and native AutoCAD 2014/2018 tests remain NOT_TESTED. The 29-byte embedded PDF worker placeholder remains a confirmed packaging blocker.

See [R3 Batch 01 Source Audit](R3_BATCH_01_SOURCE_AUDIT.md) for exact SHA-256 values, test scope, CI retry evidence, and the next concentrated integration sequence.
