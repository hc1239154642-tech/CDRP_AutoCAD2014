# R3 Batch 04 — L5 / M04 / M06 Read-only Integration

**Branch:** \`dev/r3-source-reconciliation\`  
**Recorded HEAD:** \`ba052afd0c7e17385ba5840d20722b2570659e6e\`  
**Scope:** integrate the first usable read-only measurement → alignment-preview → print-manifest chain into the R2-derived product tree. This is not a final installer or AutoCAD host acceptance.

## 1. L5 read-only measurement

Added:

- \`source/l5_measure.go\`: strict tab-separated protocol parser for BLOCK / INSERT / TEXT / XREF / COUNTS / RESULT records; rejects malformed counts, duplicate handles, non-finite geometry, unsupported statuses, and forged XREF Found At claims.
- \`source/l5_measure.lsp\`: AutoCAD 2014 read-only probe. It only enumerates block definitions, inserts, text entities and XREF Saved Paths. It does not call mutation or save commands.
- \`source/l5_measure_http.go\`: authenticated single-DWG measurement endpoint.
- \`source/l5_measure_contract_test.go\`: protocol, fail-closed, snapshot, LISP safety and sidecar cleanup tests.

Safety details:

1. The API accepts only a DWG already present in the imported file list and an explicit \`accoreconsole.exe\` path. It does not launch \`acad.exe\`.
2. The DWG is copied to an exclusive sibling snapshot. SHA-256 is checked before copy, against the copied bytes, after copy, after Core Console, after parsing, and again before the API stores the audit.
3. Snapshot cleanup removes the temporary DWG and possible \`.dwl\`, \`.dwl2\`, and \`.bak\` sidecars.
4. The generated AutoLISP rejects a modified/unnamed drawing through \`DBMOD\` and \`DWGNAME\` before opening the report.
5. The engine has a dedicated \`MEASURE\` expression entrypoint, rejects any mutation list in this mode, and passes \`/readonly\` to Core Console.
6. L5 results never set \`GeometryApproved\`, \`M04WriteAllowed\`, or \`M06PrintAllowed\`.

## 2. M04 evidence-bound alignment preview

Added:

- \`source/l5_geometry.go\`: shared finite-number, XY-only and transform primitives.
- \`source/m04_alignment.go\`: anchor-pair transform calculation and anchor/frame residual checks.
- \`source/m04_alignment_http.go\`: session-evidence list and read-only alignment preview endpoints.
- \`source/m04_alignment_test.go\`: transform, rotation, local-base offset, invalid evidence, stale hash and selector tests.

The preview requires two to eight distinct semantic anchor pairs, matching source/target units, a single rectangle candidate for each local block, a positive uniform INSERT scale, Z scale 1, and +Z OCS. It reports anchor residual and frame-contour residual. Two anchors always retain the third-independent-anchor blocker.

The API rejects same-file pairs and stale DWG hashes. The selector hides cached measurements after the underlying DWG changes. Every returned proposal remains \`CANDIDATE_NOT_EXECUTABLE\`; no DWG writer or M04 apply route was added.

## 3. M06 per-frame manifest

Added:

- \`source/m06_fusion.go\`: evidence-bound per-INSERT sheet manifest, deterministic spatial ordering, safe filename stems and CSV formula neutralization.
- \`source/m06_fusion_http.go\`: authenticated JSON / CSV manifest endpoint.
- \`source/m06_fusion_test.go\`: ordering, duplicate handle, OCS, scale, missing block, unit, paper, stale-hash, CSV and filename-collision tests.

Paper-size candidate mapping includes the specified **A2+0.5 = 891 × 420 mm**. Orientation is now derived from the transformed world AABB, so a 90-degree rotated A2 frame is labelled portrait rather than incorrectly retaining landscape. Rotated windows remain blocked for AutoCAD host review.

All rows remain \`BLOCKED\`; manifest \`Executable=0\`; \`M06PrintAllowed=false\`. The manifest does not call \`-PLOT\`, invoke a printer, create a PDF, or create a PNG.

## 4. UI integration

Both \`source/UI_index.html\` and \`source/ui/index.html\` were updated and synchronized.

The existing UI now exposes:

- single-DWG L5 measurement and JSON evidence export;
- source/target measured DWG selectors and M04 anchor-pair preview;
- M06 selected-DWG manifest generation and CSV export.

M04 anchor JSON defaults to an empty array. No sample A2 dimensions are silently prefilled as real evidence.

Added `tests/test_r3_ui_contract.py` to assert that the two UI copies remain byte-identical, the L5/M04/M06 controls and routes exist, guessed anchor coordinates are not prefilled, and the M06 controls explicitly remain non-executable. This new branch-side contract test has not yet run because the current GitHub jobs receive no runner steps.

## 5. Local validation evidence and scope

The source modules were applied to the local FIX5 source worktree as an integration harness. Results:

| Check | Result |
|---|---|
| Go unit/integration tests | PASS |
| Go vet | PASS |
| Go race tests | PASS |
| Python PDF pipeline tests | 6/6 PASS |
| UI inline JavaScript syntax | PASS |
| Windows amd64 cross-build | PASS |
| Windows 386 cross-build | PASS |

**Important scope qualification:** these local checks exercised the FIX5 host worktree with the R3 L5 snapshot/API hardening, M04 same-file/stale-cache guards, M06 world-bound paper classification and A2+0.5 regression. They are not a full compile/test of the exact R2-derived GitHub branch tree. Do not interpret them as proof that the complete R2 + FIX5 source merge is build-clean.

GitHub Actions for the recorded HEAD:

- CAD Drawing Repair Pro CI run \`47026639274\`
- CDRP Runner Smoke run \`47026639197\`

Both jobs failed before executing any steps; the returned job step arrays are empty. This is a runner/environment block, not a code test failure and not a passing CI result. No repeated blind retries were made.

## 6. Remaining gates

| Gate | Status |
|---|---|
| Exact R2-derived branch full Go compile/test | NOT VERIFIED |
| Exact branch race/vet and Windows builds | NOT VERIFIED |
| AutoCAD 2014 Core Console real DWG measurement | NOT RUN |
| AutoCAD 2014 GUI reopen / M04 alignment verification | NOT RUN |
| M06 real PC3 / CTB / media / viewport verification | NOT RUN |
| Offline PDF cross-audit integration | NOT PORTED IN THIS BATCH |
| Embedded PDF worker | BLOCKED; the FIX5 source archive contains a 29-byte placeholder executable |
| Actual PDF/PNG print execution | DISABLED |
| R3 final package | NOT BUILT |

The next batch must first establish a reproducible build of this exact R2-derived branch, then port the offline PDF cross-audit only after a real, hash-verified worker exists. No print execution is to be enabled by manifest or PDF structural checks alone.
