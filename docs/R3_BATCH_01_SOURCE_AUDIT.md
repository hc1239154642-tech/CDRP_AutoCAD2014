# CDRP R3 Batch 01 — Source Reconciliation and FIX5 Verification

Date: 2026-12-03
Status: DEV / TEST — no release claim.

## Canonical source identity

- Repository: `hc1239154642-tech/CDRP_AutoCAD2014` (private)
- Canonical branch: `dev/r3-source-reconciliation`
- Batch starting commit: `526b575312e9d168a8a90cd30ca5eacead1fb6d8`
- Starting tree: `8ea3bf305825e80c51a90606b2f2bc2eb11d793c`
- Current audited HEAD before this report: `55cb4ea6dd3d047f788062a59f9e09c6be53809b`
- Current audited tree: `aa41744c5ed67f3015ccb31d8b61b78267d24add`
- Source identity is verified from the GitHub branch ref and commit metadata. No local writable checkout was available; no source-code file was changed in this batch.

## R2 historical correction

The project Library contains:
- R1 bundle: `CDRP_AutoCAD2014_v0.2.0_R1.gitbundle`
- R2 bundle: `CDRP_AutoCAD2014_v0.2.0_R2_GIT.bundle`
- R2 source ZIP: `CDRP_AutoCAD2014_v0.2.0_R2_SOURCE.zip`
- R2 Bundle SHA-256: `dfd17110a42fb942d98c32e7151aede29b53d1aa0484c7005a5245b4319797a8`
- R2 source ZIP SHA-256: `2444a684b6e297f595139dfd98a4aa3e1c8b457e640b916f371eaa36c5576a0d`
- R2 local HEAD: `6ea87ad8282c016c8e56b3a48bc8b0e77197ab50`, tree `0caf2804da043d5a5ad763a5fb579dcf212b9b5c`
- R1 common base: `22f93083a002bd1b0fa8c7f9eaa957683a8d8abb`, tree `63ec116ab907d3aef98f29eba100a6734b462dc8`

Prior recovery evidence records `git bundle verify`, clean clone, and 53/53 source ZIP files matching R2 Git blob hashes. This runtime cannot materialize the R2 Project bundle/source ZIP as raw bytes; therefore these are prior recorded verification results, not a fresh local rerun. The R2 commits are not ancestors of this GitHub repository and must not be merged by pretending the SHA exists remotely.

## Corrections to R3 findings

The current canonical branch already contains code and tests for two findings previously listed as open:
- CDRP-R3-001 (P0): `source/core.lsp` has a `DBMOD` guard before report creation and scan invocation. `source/engine_test.go` has a test asserting the guard precedes both report creation and scan.
- CDRP-R3-002 (P1): `source/core.lsp` contains subclass extraction, XData app extraction, proxy byte counting, and read-only proxy/Tianzheng/AEC classification. `source/engine_test.go` tests metadata preservation and helper contracts.

Exact current blobs:
- `source/core.lsp`: `ff7077872c3b0b1a525fbcf0bf8b423ab0f4e9c8`
- `source/engine_test.go`: `11dbb620240878254a3538e869e59d3399f33754`

These two findings are therefore `IMPLEMENTED + SOURCE_TESTED`; AutoCAD host acceptance remains `NOT_TESTED`. The earlier R3 plan's open status is stale and should be corrected, not reimplemented.

## FIX5 source snapshot verification

Input: `CDRP_v0.2.5_TEXT_CAD_FIX5_SOURCE.zip`
- SHA-256: `4e795ea848040bc7d3687b5aff989ac233e7cc9ff2bf0635c71ace75d4321efa`
- 76 archive entries; extracted into an isolated directory. Original archive was not modified.
- FIX5 report describes 44 source files and additions including CAD resolver/GUI scan, L5 measurement/preflight, M04 alignment, M06 cross-audit/fusion/runner/PDF post-processing and associated tests.
- The FIX5 source contains a 29-byte `source/embedded_pdf_worker.exe` placeholder (`CDRP_WORKER_NOT_PACKAGED_YET\n`). This is a confirmed packaging blocker, not a usable embedded worker.

Fresh isolated verification performed against FIX5 source:
- `go test -count=1 -timeout=90s ./...`: PASS.
- `go vet ./...`: PASS.
- `go test -race -count=1 -timeout=120s ./...`: PASS (rerun completed; this supersedes the older report's timeout for this isolated run only).
- Node 22.16.0 inline JavaScript syntax: PASS.
- `UI_index.html` and `ui/index.html`: byte-identical.
- Windows amd64 cross-build: PE32+; SHA-256 `a7502ffb915bc3e7261fa803575446d90f7ae7a041c196ce067b0b65071870f8`.
- Windows 386 cross-build: PE32; SHA-256 `7ee9f6ad2782af03d18363fb89546c2852a0db95b90c38d005ccddf65837de8e`.
- Chromium UI mock: PASS after supplying the script's expected absolute fixture path via a temporary symlink; no product source was changed.
- Python PDF test suite: `NOT_RUN / ENVIRONMENT_BLOCKED`; system Python lacks `reportlab`. No dependency was installed.
- FIX5 Portable PyInstaller build and real AutoCAD 2014/2018 tests: `NOT_TESTED`.

These results apply to the FIX5 source snapshot only. They do not prove that FIX5 has been integrated into the canonical branch.

## CI status on current canonical HEAD

Workflow `CAD Drawing Repair Pro CI`, run `46997672941`, head `55cb4ea6dd3d047f788062a59f9e09c6be53809b`:
- First attempt and one controlled job retry both returned `failure`.
- Both attempts expose no job steps (`steps=[]`) and no retrievable job logs (404 BlobNotFound).
- Classify as `ENVIRONMENT_BLOCKED / NOT_RUN`, not a code failure and not a pass. No more retries are authorized for this run.

## Next concentrated development batch

1. Reconcile FIX5 and R2 source assets by exact path, blob, and semantic contract; preserve both sets of capabilities.
2. Integrate L5 measurement/preflight, M04 alignment, M06 cross-audit/fusion/runner/PDF post modules into one canonical source tree; one writer for shared interfaces/routes/state/UI.
3. Preserve R2-only M03 read-only diagnostics, PDF structural inspection, frame jobs/template, AutoCAD 2018 LISP, and A2+0.5 fixtures/results.
4. Resolve worker packaging: build a real worker or keep offline embedded-PDF capability blocked; never package the 29-byte placeholder as a worker.
5. Add BUILD-IDENTITY, source-to-package manifest, reproducible build, exact artifact SHA and clean-checkout verification.
6. Correct version contract across Go, UI, LISP, README and package metadata only after the integrated tree is fixed.
7. Run source tests, race, vet, Python/PDF tests, UI/DOM, static LISP/C# checks, x64/x86 builds, failure injection and rollback; separately gate AutoCAD 2014 and 2018 host tests.

## Release state

`DEV / TEST`. No integrated release package was built in this batch. AutoCAD 2014 host/output verification, AutoCAD 2018 compatibility, portable PDF worker, and production acceptance remain open.

## Skill version note

The user designates Software Development & Adversarial Audit Skill v1.8.2 as final. The Library currently exposes v1.8.0 only; v1.8.2-specific text has not been retrieved. Do not infer version-specific changes. This batch follows the available evidence-first, immutable-baseline, source-reconciliation, separate-test-layer and fail-closed rules pending v1.8.2 source verification.
