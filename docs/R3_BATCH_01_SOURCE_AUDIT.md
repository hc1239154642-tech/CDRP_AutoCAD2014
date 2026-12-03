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


## Follow-up after the initial audit commit

- Audit record commit: `5b70965b9188707ee933619cd4a4fc8279f7e117`.
- Stale R3-001/R3-002 statuses corrected in the plan: `b05cbcd8e73d1c2e4f8e1214f48123cfd79ce634`.
- Minimal runner smoke workflow definition added: `.github/workflows/runner-smoke.yml`; its execution was not returned by the connected Actions query and is therefore `NOT_RUN`.
- Current branch HEAD after these documentation/CI-only changes: `39fad4e26a61ecc44313fc7c9d7b289cabf0c12c`, tree `5940fddc43592eeda0bb09697f183f2e2d7fe163`.
- CI run `47000436429` on that HEAD concluded `failure`, but its job again had `steps=[]`, no runner step records and no retrievable logs. Classify `ENVIRONMENT_BLOCKED / NOT_RUN`; do not diagnose a source failure. The one permitted controlled retry was already consumed on the prior CI run. No further retries were made.

## Three-pass adversarial self-review (not independent-agent review)

1. **Requirements and source identity:** confirmed that current branch has DBMOD fail-closed scan guard and M03 read-only proxy metadata; FIX5 is a separate 44-file source line and not yet integrated. No branch or historical source was silently substituted.
2. **Safety and failure behavior:** FIX5 GUI mode is single-DWG and read-only for scanning; manual apply is pinned to a newly created review copy, verifies path and DBMOD, and uses a one-time plan token. Core Console apply remains a separate copy-based route. M06 portable PDF fails closed when worker is absent. These are source-level findings; native CAD execution was not run.
3. **Build and host acceptance:** fresh local Go/race/vet and Windows cross-build passed for FIX5; Python PDF suite blocked by missing ReportLab; CI runner unavailable; AutoCAD 2014/2018 and actual PDF/PNG output remain NOT_TESTED. No Stable/release claim is permitted.

Review classification: `SELF_REVIEW`; no independent Agent was invoked. The remaining critical task is semantic integration of FIX5 modules and R2-only assets into the canonical tree, followed by a clean integrated-tree test run.


## Batch 02 verification correction — 2026-12-03

The earlier note that the Python PDF test suite was blocked by missing ReportLab is superseded by a fresh execution against the extracted FIX5 source. The actual suite is `python -m unittest discover -s tests -v`: **6 tests PASS** in the current runtime. ReportLab is not required by these six tests. This remains candidate-local evidence and does not prove the portable PyInstaller worker or integrated R2/FIX5 build.

The FIX5 race suite was also rerun independently in this batch and passed: `go test -race -count=1 -timeout=150s ./...`. The current Batch 02 ledger records the full fresh command list and exact source conflict matrix.
