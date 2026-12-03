from __future__ import annotations

import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
BUILD = (ROOT / "tools" / "build_windows_portable.ps1").read_text(encoding="utf-8")
WORKFLOW = (ROOT / ".github" / "workflows" / "windows-portable.yml").read_text(encoding="utf-8")
HOST = (ROOT / "tools" / "run_l5_host_acceptance.ps1").read_text(encoding="utf-8")
PACKAGE = (ROOT / "tools" / "package_r3_field_test.ps1").read_text(encoding="utf-8")
RELEASE_WORKFLOW = (ROOT / ".github" / "workflows" / "publish-full-test-package.yml").read_text(encoding="utf-8")
CI = (ROOT / ".github" / "workflows" / "cdrp-ci.yml").read_text(encoding="utf-8")


class WindowsPortableBuildContractTests(unittest.TestCase):
    def test_release_directory_is_immutable_and_traceable(self):
        self.assertIn("[string] $BuildId", BUILD)
        self.assertIn("releaseRoot ('R3_' + $BuildId)", BUILD)
        self.assertIn("Release directory already exists", BUILD)
        self.assertIn("$sourceCommit = $headCommit", BUILD)
        self.assertIn("source_commit_sha = $sourceCommit.ToLowerInvariant()", BUILD)
        self.assertIn("distribution_gate = 'INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW'", BUILD)
        self.assertIn("field_test_checklist_sha256 = (Get-SHA256 $fieldChecklist)", BUILD)
        self.assertIn("field_evidence_collector_sha256 = (Get-SHA256 $evidenceCollector)", BUILD)
        self.assertIn("l5_host_acceptance_sha256 = (Get-SHA256 $l5HostAcceptance)", BUILD)

    def test_build_serializes_shared_worker_workspace(self):
        self.assertIn("[IO.FileShare]::None", BUILD)
        self.assertIn("Another portable build is already using the shared worker/build workspace.", BUILD)
        self.assertIn("$buildLock.Dispose()", BUILD)

    def test_first_round_test_assets_are_required_and_hashed(self):
        self.assertIn("foreach ($testAsset in @($fieldChecklist, $evidenceCollector, $l5HostAcceptance))", BUILD)
        self.assertIn("field_test_checklist_sha256", BUILD)
        self.assertIn("field_evidence_collector_sha256", BUILD)
        self.assertIn("l5_host_acceptance_sha256", BUILD)

    def test_build_requires_clean_source_tree_and_exact_git_sha(self):
        self.assertIn('diff --quiet HEAD --', BUILD)
        self.assertIn('ls-files --others --exclude-standard -- source', BUILD)
        self.assertIn('tests .github/workflows', BUILD)
        self.assertIn('GITHUB_SHA', BUILD)
        self.assertIn('Checked-out Git HEAD differs from GITHUB_SHA', BUILD)

    def test_pe_validation_checks_x64_machine_pe32_plus_and_subsystem(self):
        self.assertIn("0x00004550", BUILD)
        self.assertIn("0x8664", BUILD)
        self.assertIn("0x020b", BUILD)
        self.assertIn("PE machine is not AMD64", BUILD)
        self.assertIn("$ExpectedSubsystem", BUILD)
        self.assertIn("Check-PE $worker 131072 3", BUILD)
        self.assertIn("Check-PE $workerTarget 131072 3", BUILD)
        self.assertIn("Check-PE $hostExe 1048576 2", BUILD)

    def test_build_lock_is_acquired_before_release_directory_creation(self):
        self.assertIn("$releaseCreated = $false", BUILD)
        self.assertLess(BUILD.index("[IO.File]::Open($buildLockPath"), BUILD.index("New-Item -ItemType Directory -Path $release"))
        self.assertIn("if ($releaseCreated)", BUILD)
        self.assertIn("$buildLock.Dispose()", BUILD)

    def test_worker_build_dependencies_are_exactly_pinned(self):
        self.assertIn("PyInstaller==6.22.3", BUILD)
        self.assertIn("PyMuPDF==1.26.7", BUILD)
        self.assertIn("Pillow==12.3.0", BUILD)
        self.assertIn("PyInstaller.__version__ == '6.22.3'", BUILD)
        self.assertIn("fitz.VersionBind == '1.26.7'", BUILD)
        self.assertIn("PIL.__version__ == '12.3.0'", BUILD)

    def test_manifest_records_subsystem_and_build_script_hash(self):
        self.assertIn("worker_subsystem = 'WINDOWS_CUI'", BUILD)
        self.assertIn("host_subsystem = 'WINDOWS_GUI'", BUILD)
        self.assertIn("build_script_sha256 = (Get-SHA256 $PSCommandPath)", BUILD)
        self.assertIn("if ($releaseCreated -and (Test-Path -LiteralPath $release -PathType Container)", BUILD)

    def test_windows_workflow_verifies_manifest_and_host_hash_before_upload(self):
        self.assertIn("ConvertFrom-Json", WORKFLOW)
        self.assertIn("$manifest.source_commit_sha", WORKFLOW)
        self.assertIn("$manifest.host_sha256 -ne $actualHostHash", WORKFLOW)
        self.assertIn("$manifest.host_bytes -ne $actualHostBytes", WORKFLOW)
        self.assertIn("$manifest.host_subsystem -ne 'WINDOWS_GUI'", WORKFLOW)
        self.assertIn("$manifest.worker_subsystem -ne 'WINDOWS_CUI'", WORKFLOW)
        self.assertIn("$manifest.pdf_pipeline_sha256", WORKFLOW)
        self.assertIn("$manifest.build_script_sha256", WORKFLOW)
        self.assertIn("$manifest.field_test_checklist_sha256", WORKFLOW)
        self.assertIn("$manifest.field_evidence_collector_sha256", WORKFLOW)
        self.assertIn("$manifest.l5_host_acceptance_sha256", WORKFLOW)
        self.assertIn("$manifest.embedded_worker_sha256.Length -ne 64", WORKFLOW)
        self.assertIn("$manifest.embedded_worker_sha256 -match", WORKFLOW)
        self.assertEqual(WORKFLOW.count("- name: Upload first-round"), 1)
        self.assertIn("$manifest.autocad_2014_real_plot -ne 'NOT RUN'", WORKFLOW)
    def test_package_script_verifies_and_contains_all_field_test_assets(self):
        self.assertIn("source_commit_sha", PACKAGE)
        self.assertIn("host_sha256", PACKAGE)
        self.assertIn("host_bytes", PACKAGE)
        self.assertIn("ZipFile]::OpenRead", PACKAGE)
        self.assertIn("$zipTemp = $zipPath + '.partial.zip'", PACKAGE)
        self.assertIn("R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md", PACKAGE)
        self.assertIn("collect_r3_field_evidence.ps1", PACKAGE)
        self.assertIn("run_l5_host_acceptance.ps1", PACKAGE)
        self.assertIn("INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW", PACKAGE)
        self.assertIn("SkipBuild", PACKAGE)
        self.assertIn("'tools/package_r3_field_test.ps1'", WORKFLOW)
        self.assertIn("$shaPath = $zipPath + '.sha256'", PACKAGE)
        self.assertNotIn("\\${{ github.run_id }}", WORKFLOW)

    def test_versioned_full_package_uses_tagged_release_and_sha256_asset(self):
        self.assertIn("[string] $Version = ''", PACKAGE)
        self.assertIn("CDRP_AutoCAD2014_v' + $Version + '_FULL.zip'", PACKAGE)
        self.assertIn("Version must be a semantic version", PACKAGE)
        self.assertIn("push:", RELEASE_WORKFLOW)
        self.assertIn("tags:", RELEASE_WORKFLOW)
        self.assertIn("'v*'", RELEASE_WORKFLOW)
        self.assertIn("contents: write", RELEASE_WORKFLOW)
        self.assertIn("-Version $version", RELEASE_WORKFLOW)
        self.assertIn("CDRP_AutoCAD2014_v$version_FULL.zip", RELEASE_WORKFLOW)
        self.assertIn("softprops/action-gh-release@v2", RELEASE_WORKFLOW)
        self.assertIn("prerelease: true", RELEASE_WORKFLOW)
        self.assertIn("PORTABLE_BUILD_MANIFEST.json", RELEASE_WORKFLOW)
        self.assertIn(".sha256", RELEASE_WORKFLOW)
        self.assertIn("INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW", RELEASE_WORKFLOW)

    def test_build_does_not_mutate_go_source_during_format_check(self):
        self.assertIn("gofmt inspection", BUILD)
        self.assertIn("ReadAllText($goFile).Replace", BUILD)
        self.assertIn("gofmtCommand.Source -l $tempGo", BUILD)
        self.assertIn("gofmt inspection", BUILD)
        self.assertNotIn("gofmtCommand.Source -w", BUILD)

    def test_worker_smoke_keeps_stderr_out_of_json_contract(self):
        self.assertIn('worker-smoke.stdout.json', BUILD)
        self.assertIn('worker-smoke.stderr.txt', BUILD)
        self.assertIn('1> $workerStdout 2> $workerStderr', BUILD)
        self.assertNotIn('$worker verify $fixture --expected-paper A4 --expected-pages 1 2>&1', BUILD)

    def test_worker_is_restored_even_when_build_fails(self):
        self.assertIn("$originalWorker = [IO.File]::ReadAllBytes($workerTarget)", BUILD)
        self.assertIn("$workerInstalled = $true", BUILD)
        self.assertIn("[IO.File]::WriteAllBytes($workerTarget, $originalWorker)", BUILD)
        self.assertIn("$originalWorkerHash = Get-SHA256 $workerTarget", BUILD)
        self.assertIn("Original embedded PDF worker SHA-256 did not restore exactly.", BUILD)
        self.assertIn("portable outputs invalidated", BUILD)
        self.assertIn("finally {", BUILD)

    def test_exact_embedded_worker_go_tests_and_static_gates_run_before_host_build(self):
        ordered = [
            "Check-PE $workerTarget 131072",
            "$env:CDRP_PDF_BUNDLED_ONLY = '1'",
            "$GoExecutable test -count=1",
            "$GoExecutable vet ./...",
            "check_r3_contracts.py",
            "build -trimpath",
        ]
        positions = [BUILD.index(item) for item in ordered]
        self.assertEqual(positions, sorted(positions))

    def test_l5_host_smoke_is_bounded_read_only_and_records_process_identity(self):
        self.assertIn('WaitForExit($TimeoutSeconds * 1000)', HOST)
        self.assertIn('Stop-Process -Id $process.Id -Force', HOST)
        self.assertIn('INSUNITS=4', HOST)
        self.assertIn('console_pid = $consolePid', HOST)
        self.assertIn('autocad_core_console_sha256 = $consoleSha256', HOST)
        self.assertIn('original_bytes_unchanged = ($after -eq $before)', HOST)
        self.assertNotIn("'_Y'", HOST)

    def test_ci_serializes_pr_runs_and_checks_single_canonical_ui(self):
        self.assertIn("pull_request:", CI)
        self.assertIn("push:", CI)
        self.assertIn("dev/r3-source-reconciliation", CI)
        self.assertIn("r3/convergence-batch-01", CI)
        self.assertIn("r3/convergence-batch-02", CI)
        self.assertIn("tests/**", CI)
        self.assertIn(".github/workflows/**", CI)
        self.assertIn("concurrency:", CI)
        self.assertIn("cancel-in-progress: true", CI)
        self.assertIn("actions/setup-python@v5", CI)
        self.assertIn("PyMuPDF==1.26.7", CI)
        self.assertIn("Pillow==12.3.0", CI)
        self.assertIn("source/ui/index.html", CI)
        self.assertNotIn("source/UI_index.html", CI)

    def test_workflow_builds_and_uploads_the_exact_test_candidate(self):
        self.assertIn("runs-on: windows-latest", WORKFLOW)
        self.assertIn("actions/setup-go@v5", WORKFLOW)
        self.assertIn("cache-dependency-path: source/go.mod", WORKFLOW)
        self.assertNotIn("cache-dependency-path: source/go.sum", WORKFLOW)
        self.assertIn("actions/setup-python@v5", WORKFLOW)
        self.assertIn("r3/convergence-batch-02", WORKFLOW)
        self.assertIn("./tools/build_windows_portable.ps1", WORKFLOW)
        self.assertIn("./tools/package_r3_field_test.ps1 -BuildId $buildId -SkipBuild", WORKFLOW)
        self.assertIn("CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_", WORKFLOW)
        self.assertIn("actions/upload-artifact@v4", WORKFLOW)
        self.assertIn("if-no-files-found: error", WORKFLOW)
        self.assertIn("github.run_attempt", WORKFLOW)
        self.assertIn("PORTABLE_BUILD_MANIFEST.json", WORKFLOW)
        self.assertIn("docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md", WORKFLOW)
        self.assertIn("tools/collect_r3_field_evidence.ps1", WORKFLOW)
        self.assertIn("tools/run_l5_host_acceptance.ps1", WORKFLOW)


if __name__ == "__main__":
    unittest.main()
