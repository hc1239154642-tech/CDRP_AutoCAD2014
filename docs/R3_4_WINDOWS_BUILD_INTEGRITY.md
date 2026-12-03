# R3.4 — Windows x64 Portable Build Integrity

**Branch:** `r3/r3-4-windows-build`  
**Base:** `8642664d5a27fdce8084775dbed178fa020a91ff`

## Changes
- Acquire the exclusive portable-build workspace lock before creating a new release directory. Recheck the release path under the lock, and do not leave an empty release directory when lock acquisition fails. Only clean files in a release directory created by this invocation.
- Validate the PE optional-header size before reading the subsystem field.
- Require the PyInstaller worker to be AMD64/PE32+ Windows CUI and the CDRP host to be AMD64/PE32+ Windows GUI.
- Assert exact PyInstaller, PyMuPDF and Pillow runtime versions after installation rather than merely printing them.
- Record host/worker subsystem and build-script SHA-256 in the manifest.
- On worker-restoration failure, invalidate the EXE and manifest and remove the now-empty release directory created by that build.
- Before upload, verify the manifest source SHA, host SHA-256 and byte count, plus hashes for the PDF pipeline, build script, field checklist, evidence collector and L5 host script; also validate PE type/subsystem and non-acceptance gates.

## Validation boundary
- Static source and contract changes are committed for CI execution.
- No Windows PowerShell execution, PyInstaller build, PE artifact, or AutoCAD host acceptance is claimed until a Windows runner actually executes the workflow.
- PyMuPDF licensing remains an internal-test-only distribution gate.
