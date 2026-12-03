# R3.5 — PDF Pipeline Failure and Recovery Tests

**Branch:** `r3/r3-5-pdf-pipeline`  
**Base:** `8642664d5a27fdce8084775dbed178fa020a91ff`

## Changes
- Make shared task-gate acquisition/release an explicit paired helper for offline PDF processing; the existing CAD `busy` flag remains the same shared mutex-protected gate.
- Add a 32-contender concurrency test proving only one operation can acquire the shared gate at once.
- Add a cancellation-path test proving the PDF handler releases the shared gate after a canceled subprocess request.
- Add Python integration tests for PDF-to-PNG publication, overwrite refusal, partial-publication rollback, duplicate basenames, page-limit rejection, PDF merge page preservation and no-overwrite behavior.

## Validation boundary
- These tests are committed as executable CI coverage; they have not run locally in this source-only environment.
- Linux CI and the Windows portable build must execute them with pinned PyMuPDF/Pillow dependencies before they can be marked PASS.
- PDF status strings continue to say `VISUAL_UNVERIFIED`; these tests do not constitute CAD plot visual acceptance.
