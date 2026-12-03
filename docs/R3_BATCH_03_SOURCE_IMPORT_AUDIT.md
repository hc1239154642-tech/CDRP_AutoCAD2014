# R3 Batch 03 — Source Import, Candidate Verification and M04 Axis Evidence

Date: 2026-12-03
Canonical repository: hc1239154642-tech/CDRP_AutoCAD2014
Canonical branch: dev/r3-source-reconciliation
Batch starting HEAD: 7cb5b2c4181534b4831c735827f29f70070ae170
Batch starting Tree: ed0547452ec83ef8869d92aebd06ea1c68a20c16

## 1. Raw source archive acquisition and integrity

Three Library source archives were successfully materialized as raw bytes and extracted into an isolated working directory:

| Archive | Bytes | SHA-256 | ZIP CRC |
|---|---:|---|---|
| CDRP_v0.2.5_TEXT_CAD_FIX5_SOURCE.zip | 438,726 | 4e795ea848040bc7d3687b5aff989ac233e7cc9ff2bf0635c71ace75d4321efa | PASS |
| CDRP_AutoCAD2014_TEST_v0.2.1_M04_ALIGNMENT_SOURCE.zip | 143,316 | 57e809b1a0da4a056c0514ab09873a7f6fb2422dc3090f922f36ea5436ced68c | PASS |
| CDRP_AutoCAD2014_TEST_v0.2.2_M06_FUSION_SOURCE.zip | 390,151 | 5e69b93cd7b5d4081bb49612b4a9f2f07044e7b61400d72311986a33e717778d | PASS |

The FIX5 source archive SHA matches the prior recorded source archive digest exactly. Its SHA256SUMS_FIX5.txt contains 77 entries: 75 files present in the source archive match their SHA-256 values; two listed x64/x86 executable deliverables are not members of the source ZIP and are therefore recorded as external package assets, not hash failures.

The FIX5 archive contains 76 members, including L5, M04, M06 fusion/cross-audit, PDF post-processing, runner, tests, scripts and documentation. Its embedded baseline_v0.2.5_source.zip is a separate 179,842-byte archive with SHA-256 02d428f1d12e1048bf4aff9a5a03c803566690856bb1dc0c56dd5a72fbe542dd.

### R2 and R3 archive limitation

Raw-byte materialization was attempted for:
- CDRP_AutoCAD2014_v0.2.0_R2_SOURCE.zip
- CDRP_AutoCAD2014_v0.2.0_R2_GIT.bundle
- CDRP_AutoCAD2014_0.2.0-R3-TEST_SOURCE.zip
- CDRP_AutoCAD2014_0.2.0-R3-TEST_GIT.bundle
- CDRP_AutoCAD2014_v0.2.0_R2_TEST_PACKAGE.zip

The Files service rejected these Project files because they have no authorized raw-byte materialization path. This does not prevent reading the canonical Git source tree: the R2 baseline remains pinned to commit a905053c0b10cb9d2e0ae8615c2598f1d7933587 / tree fae1e85aa5b5d8da888ce6bf4c1882759d5be323. It does prevent a fresh byte-for-byte re-verification of the archived R2 ZIP/Bundle in this runtime.

## 2. Candidate-only verification, not integration acceptance

Commands were run against each extracted source archive independently.

### FIX5 candidate

| Check | Result |
|---|---|
| go test -count=1 -timeout=90s ./... | PASS, 18.585 s |
| go test -race -count=1 -timeout=180s ./... | PASS, 20.908 s |
| go vet ./... | PASS, separate run |
| python -m unittest discover -s ../tests -v | PASS, 6/6 |
| Node 22 inline UI script syntax | PASS, 1 script block |
| Windows amd64 cross-build | PASS, PE32+ |
| Windows 386 cross-build | PASS, PE32 |

Build output SHA-256:
- x64: 809af7f9e306967a821d3c73565071f0cc7677b27925f99cdb0381c827bc09f9
- x86: a3dc4c4fb63a33388244ed0041d942e19f2a648164e5af200f7dc8ed6bab629c

The FIX5 archive contains source/embedded_pdf_worker.exe as a 29-byte ASCII placeholder, not a PE executable. Therefore the FIX5 source test pass and Go cross-build do not constitute a portable PDF worker build. The Windows PyInstaller worker build and final single-EXE self-test remain blocked/not run.

### Earlier isolated M04 and M06 candidates

| Archive | Go tests | Race | Vet |
|---|---|---|---|
| v0.2.1 M04 alignment source | PASS, 10.556 s | PASS, 13.440 s | PASS |
| v0.2.2 M06 fusion source | PASS, 10.898 s | PASS, 11.889 s | PASS |

These are separate candidate worktrees. They are not evidence that these modules compile against the current R2 tree.

## 3. Verified dependency and safety findings

### L5 snapshot dependency

FIX5 l5_measure.go calls makeStagingCopy, which is defined in FIX5 engine.go but is absent from canonical R2 engine.go. The FIX5 implementation:
- hashes the original DWG before measurement;
- creates a disposable sibling snapshot with os.CreateTemp;
- copies and syncs the snapshot;
- verifies the original hash did not change during snapshot creation;
- runs Core Console against the snapshot, not the original;
- hashes the original again after measurement and rejects stale results.

This helper must be reviewed and ported into R2 as an isolated safety primitive. It must not be replaced with a direct Core Console run against the original DWG.

### M04 and M06 permission boundary

The v0.2.1 M04 alignment proposal and v0.2.2 M06 fusion manifest are explicitly read-only. Their current outputs preserve:
- M04WriteAllowed=false;
- M06PrintAllowed=false;
- blockers for unverified block outline candidates, XREF Found At/load state, missing independent anchors and real CAD reopen verification.

These are proposal/manifest modules, not an executable M04 alignment or M06 printing implementation. Keep those gates closed until the real AutoCAD host and output evidence exists.

## 4. New canonical M04 source change

Canonical source/m06_frames.go now adds three explicit JSON fields to modelFrame:
- aabb_long_axis: WORLD_X or WORLD_Y;
- axis_evidence: WORLD_AABB_ONLY;
- orientation_verified: always false for the current extent-only FRAME protocol.

classifyFramePaper(width,height) reports the long axis of the supplied world-axis-aligned bounding box but does not claim that this is the CAD frame's local extension axis. The 1.25% short-edge and 0.5% long-edge tolerances remain in place.

This intentionally improves diagnostics without falsely claiming the orientation problem is solved.

### Regression cases

source/m06_frames_test.go now covers:
- A2 exact and A2+0.5 exact;
- short edge 1%, exactly 1.25%, and above 1.25%;
- long edge within and above 0.5%;
- A2+0.5 long axis along world X and world Y;
- parseModelFrame preserving WORLD_AABB_ONLY and orientation_verified=false;
- NaN, infinity, zero and negative dimensions rejected.

The exact fetched module and test source were run in an isolated Go harness with an identity stub for decodeXrefField: 4 test functions / 14 subtests PASS; go vet PASS. This is module-level evidence only, not a full canonical repository build.

## 5. Current CI and host status

After the source changes, GitHub Actions run 47012603251 (main CI) and runner smoke 47012603274 both ended with failure, but their jobs have no runner steps and no logs (steps=[]). Classify as ENVIRONMENT_BLOCKED / NOT_RUN; do not classify as code test failures or passes. Do not retry without new runner-allocation evidence.

AutoCAD 2014/2018, current-CAD APPLOAD, Core Console real DWG scan, XREF Found At, actual PDF/PNG plotting and visual output verification remain NOT_RUN.

## 6. Next integration order

1. Port L5 measurement files and its snapshot helper as a separate read-only module; merge AppServer, Preview, Scan, main.go and server.go contracts serially.
2. Integrate M04 alignment as read-only preview; keep write permission false. Use actual local rectangle geometry, INSERT scale/rotation and source hashes. The current AABB axis field is not a substitute for OCS/local orientation evidence.
3. Integrate M06 fusion and cross-audit as a manifest layer while preserving R2's existing native M06 plot/frame-job routes and XREF reports.
4. Integrate the PDF worker pipeline without replacing the R2 native print subsystem. Reject the 29-byte worker placeholder; only embed a verified Windows PE worker.
5. Reconcile UI copies from one canonical source, then run the integrated Go/race/vet suite and the R2 contract gate.
6. Build only from an exact clean Git commit; host tests and output-file reopen/hash/visual verification remain separate acceptance gates.

## 7. Truthful batch status

- FIX5, M04 v0.2.1 and M06 v0.2.2 source archives: acquired and independently tested.
- M04 A2+0.5 tolerance: corrected.
- M04 AABB long-axis diagnostic: implemented; CAD-local orientation remains unverified.
- L5/M04/M06 source modules: candidate-local tests pass; not yet integrated into canonical R2.
- Portable PDF worker: blocked by placeholder worker and no Windows PyInstaller run.
- Canonical full repository test/CI: NOT_RUN due runner allocation.
- AutoCAD host and real PDF/PNG output: NOT_RUN.


### Rotated-frame false-positive guard

Added a fifth test function: a 891×420 mm rectangle rotated approximately 30 degrees has a world AABB near 980.9×809.2 mm. The classifier must not call this AABB an A2+0.5 frame and must keep orientation unverified. The exact module harness now passes 5 test functions / 15 subtests plus go vet. This still does not provide CAD-local OCS vertices; it deliberately prevents the current extents-only protocol from pretending to know them.

Latest source test commit: 5cd6bf61b6034ac803458f6a27cf1ada8ed75d6d.


Latest CI triggered by the rotated-frame regression commit 5cd6bf61b6034ac803458f6a27cf1ada8ed75d6d:
- Main CI run 47013010673: job has no execution steps/logs (steps=null).
- Runner smoke run 47013010698: job has no execution steps/logs (steps=null).
Both remain ENVIRONMENT_BLOCKED / NOT_RUN. No retry was issued.
