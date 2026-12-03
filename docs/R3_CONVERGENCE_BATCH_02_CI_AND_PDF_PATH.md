# R3 Convergence Batch 02 — PDF Relative Paths and CI Runner Dispatch

**Base:** `r3/convergence-batch-01` at `8df411fa04f102717e951fc784ba31ab18f9c591`  
**Purpose:** close a reproducible M06 batch-PNG path defect and reduce duplicate CI dispatch while preserving the R3 convergence candidate.

## Changes

1. **M06 batch-PNG relative path correction**
   - `m06PDFFolderAndFiles` already resolves the requested folder to a canonical absolute path.
   - `m06RunPDFTool` now passes that resolved path to the Python batch renderer instead of the original request string.
   - This is required because the subprocess runs with its working directory set to a temporary directory.
   - Added a regression test that creates a PDF in a relative working-directory folder, runs batch-PNG, and verifies the output is published in the requested folder.

2. **CI trigger and concurrency correction**
   - Restrict push CI to the R3 integration branch.
   - Keep pull-request CI targeted at the integration branch and the stacked convergence branch.
   - PR head pushes are validated by the pull-request event rather than also running a duplicate push workflow.
- Linux CI installs the same pinned PyMuPDF/Pillow runtime used by the Windows build, so PDF subprocess tests do not silently skip because optional Python packages are absent.
   - Add a concurrency group that cancels obsolete commits for the same PR/ref.

3. **Runner allocation smoke test**
   - Run the minimal runner smoke workflow for pull requests targeting the R3 integration branch or the convergence-batch-01 branch, as well as integration-branch pushes.
   - Serialize/cancel obsolete smoke jobs.
   - This produces a small, direct runner-allocation signal separate from the Go/UI/AutoLISP and Windows build jobs.

4. **Build provenance guard**
   - Extend untracked-input rejection to include `tests/` and `.github/workflows/`.
   - Extend the portable-build contract test to cover the expanded guard and CI dispatch rules.

## Validation boundary

- Source edits and regression assertions are committed together.
- GitHub Actions runner allocation is still an external execution dependency. A job with `runner_id=0`, empty runner name, no steps and no logs has not executed any source test.
- No Windows EXE, manifest or workflow artifact is claimed until the Windows job receives a real runner and completes.
- No AutoCAD 2014 GUI or real `-PLOT` acceptance is claimed.
- The PyMuPDF distribution-license gate remains unchanged: internal test only pending license review.
- M04 write and M06 print permissions remain disabled.

## Expected next gate

On the next PR update, first inspect the runner-smoke job. If it receives a runner, continue with Linux Go/race/vet/Python/UI/AutoLISP checks and Windows x64 packaging. If all three jobs fail before runner assignment, collect the exact run/job IDs and inspect GitHub Actions policy, usage/billing and platform status; do not modify application code to compensate for an infrastructure failure.
