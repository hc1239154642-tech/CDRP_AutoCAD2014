# R3.3 → R3.5 → R3.4 — Concentrated Integration Batch 03

**Integration branch:** `r3/convergence-batch-03`  
**Parent baseline:** `8642664d5a27fdce8084775dbed178fa020a91ff`  
**Parallel workstreams:** `r3/r3-3-ci-runner`, `r3/r3-5-pdf-pipeline`, `r3/r3-4-windows-build`

## Integration order
1. R3.3 CI/Runner dispatch contract.
2. R3.5 PDF failure, rollback, relative-path and shared-task-gate tests.
3. R3.4 Windows portable build, PE subsystem, source provenance and manifest verification.

## Integrated contracts
- The next stacked PR targets `r3/convergence-batch-02`; Linux CI, Runner Smoke and Windows x64 workflow filters all include that base branch.
- The PDF handler uses the same shared `busy` task gate as CAD operations; acquisition is atomic and release is deferred after successful reservation.
- PDF tests cover relative output folders, cancellation release, concurrent task-gate acquisition, PNG no-overwrite, rollback after injected publication failure, duplicate output basenames, page limits and PDF merge integrity.
- Windows build obtains the exclusive workspace lock before creating the release directory, rechecks the output path under lock, validates AMD64/PE32+ plus the expected CUI/GUI subsystem, asserts exact package versions and verifies the manifest against the workflow SHA, host EXE hash/byte count, PDF pipeline, build script, field checklist, evidence collector and L5 host script hashes.

## Validation status
- Three workstream commits were developed independently from the same R3.2 baseline and then integrated by file-level selection into this single convergence commit. No branch was merged wholesale over another.
- Git object/tree/branch and PR comparison checks are the source-control evidence for this integration.
- GitHub Actions has not assigned a runner in the preceding attempts (`runner_id=0`, no steps). Therefore Go tests, Python tests, PowerShell parsing, PyInstaller build, PE checks and artifact generation remain pending actual execution.
- No EXE, Artifact, AutoCAD 2014 real plot or visual acceptance is claimed.
- PyMuPDF distribution remains internal-test-only pending license review; M04 write and M06 print remain disabled.

## Release gates
1. Runner Smoke must obtain a real runner.
2. Linux CI must pass Go tests, Race, Vet, Python PDF tests, UI and AutoLISP contracts.
3. Windows x64 build must pass exact worker tests, manifest/PE validation and upload the first-round test artifact.
4. Then run the AutoCAD 2014 first-field checklist and retain actual evidence.

## First-round package assembly
- A dedicated PowerShell packager verifies the current Git HEAD against the build manifest, rechecks EXE SHA-256/byte count and acceptance/licensing gates, assembles the EXE plus first-field checklist and evidence scripts into one ZIP, then verifies the ZIP entry list and writes a SHA-256 sidecar.
- Windows CI now uploads the complete ZIP and its checksum alongside the standalone EXE and manifest.
- If hosted runners are unavailable, the same packager can build and assemble the candidate directly on a clean Windows x64 checkout using the documented one-command local build path.
