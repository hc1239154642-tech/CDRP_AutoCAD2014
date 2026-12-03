# R3.3 — CI and Runner Dispatch

**Branch:** `r3/r3-3-ci-runner`  
**Base:** `8642664d5a27fdce8084775dbed178fa020a91ff`

## Scope
- Extend all three GitHub Actions PR base-branch filters to include `r3/convergence-batch-02`, so the next stacked convergence PR actually receives Linux CI, runner smoke and Windows build workflows.
- Add contract assertions for the batch-02 base filter to prevent a silent loss of checks on the next stacked PR.
- Keep push validation restricted to the integration branch and preserve existing concurrency cancellation.

## Runner diagnosis
The batch-02 PR jobs returned `runner_id=0`, empty `runner_name`, and no steps on Ubuntu and Windows. This proves no workflow step ran; it is not a source test failure. No automatic retries are added until account-level Actions availability is understood.

## Acceptance boundary
Branch-filter correctness is source-reviewable. Actual runner allocation and CI pass remain pending GitHub-hosted runner availability.
