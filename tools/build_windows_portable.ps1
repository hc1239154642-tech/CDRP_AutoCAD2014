#requires -Version 5.1
<#
.SYNOPSIS
  Build a single Windows x64 CDRP executable with the offline PDF worker embedded.
.DESCRIPTION
  Requires Windows x64, Git, Go, Python 3 x64 and network access for pinned build dependencies.
  The target computer does not need Python when the produced EXE embeds a valid worker.
  PyMuPDF is AGPLv3 or commercially licensed. Resolve distribution licensing first.
#>
[CmdletBinding()]
param(
    [string] $PythonCommand = 'py',
    [string] $GoExecutable = '',
    [string] $BuildId = '',
    [switch] $KeepBuildEnvironment
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Assert-OK([string] $Step) {
    if ($LASTEXITCODE -ne 0) { throw "$Step failed with exit code $LASTEXITCODE" }
}
function Check-PE([string] $Path, [long] $MinimumBytes, [int] $ExpectedSubsystem = 0) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { throw "Missing file: $Path" }
    $item = Get-Item -LiteralPath $Path
    if ($item.Length -lt $MinimumBytes) { throw "File too small to be a usable PE: $Path ($($item.Length) bytes)" }
    $stream = [IO.File]::OpenRead($Path)
    $reader = New-Object System.IO.BinaryReader($stream)
    try {
        if ($reader.ReadUInt16() -ne 0x5A4D) { throw "MZ signature missing: $Path" }
        $stream.Position = 0x3c
        $peOffset = $reader.ReadInt32()
        if ($peOffset -lt 0x40 -or $peOffset -gt ($stream.Length - 94)) {
            throw "Invalid PE header offset or truncated PE32+ header: $Path"
        }
        $stream.Position = $peOffset
        if ($reader.ReadUInt32() -ne 0x00004550) { throw "PE signature missing: $Path" }
        $machine = $reader.ReadUInt16()
        if ($machine -ne 0x8664) { throw "PE machine is not AMD64 (0x8664): $Path" }
        $stream.Position = $peOffset + 20
        $optionalSize = $reader.ReadUInt16()
        if ($optionalSize -lt 70 -or ($peOffset + 24 + $optionalSize) -gt $stream.Length) {
            throw "PE optional header is truncated or too small for subsystem validation: $Path"
        }
        $stream.Position = $peOffset + 24
        $optionalMagic = $reader.ReadUInt16()
        if ($optionalMagic -ne 0x020b) { throw "PE optional header is not PE32+ x64: $Path" }
        $stream.Position = $peOffset + 24 + 68
        $subsystem = $reader.ReadUInt16()
        if ($ExpectedSubsystem -ne 0 -and $subsystem -ne $ExpectedSubsystem) {
            throw "PE subsystem $subsystem does not match expected ${ExpectedSubsystem}: $Path"
        }
    } finally {
        $reader.Dispose()
        $stream.Dispose()
    }
}
function Get-SHA256([string] $Path) {
    return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

if (-not [Environment]::Is64BitOperatingSystem -or [Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw 'Run this build on Windows x64.'
}
$root = Split-Path -Parent $PSScriptRoot
$src = Join-Path $root 'source'
$script = Join-Path $src 'm06_pdf_pipeline.py'
$fieldChecklist = Join-Path $root 'docs\R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md'
$evidenceCollector = Join-Path $root 'tools\collect_r3_field_evidence.ps1'
$l5HostAcceptance = Join-Path $root 'tools\run_l5_host_acceptance.ps1'
$build = Join-Path $root '.build_portable'
$fixture = Join-Path $build 'a4_fixture.pdf'
$canonicalUI = Join-Path $src 'ui\index.html'
$workerTarget = Join-Path $src 'embedded_pdf_worker.exe'
$venv = Join-Path $build 'venv'
$dist = Join-Path $build 'worker_dist'
$work = Join-Path $build 'pyinstaller_work'
$spec = Join-Path $build 'pyinstaller_spec'
if ([string]::IsNullOrWhiteSpace($BuildId)) {
    $git = Get-Command git -ErrorAction SilentlyContinue
    if ($git) {
        $candidateId = (& $git.Source -C $root rev-parse --short HEAD 2>$null | Out-String).Trim()
        if ($LASTEXITCODE -eq 0 -and $candidateId -match '^[0-9a-fA-F]{7,40}$') { $BuildId = $candidateId }
    }
    if ([string]::IsNullOrWhiteSpace($BuildId)) { $BuildId = Get-Date -Format 'yyyyMMdd_HHmmss' }
}
if ($BuildId -notmatch '^[A-Za-z0-9._-]{4,64}$') { throw 'BuildId must contain 4-64 safe filename characters.' }
$gitCommand = Get-Command git -ErrorAction Stop
$headCommit = (& $gitCommand.Source -C $root rev-parse HEAD 2>$null | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $headCommit -notmatch '^[0-9a-fA-F]{40}$') {
    throw 'Git HEAD is unavailable; cannot create a traceable portable test package.'
}
if ($env:GITHUB_SHA -match '^[0-9a-fA-F]{40}$' -and $env:GITHUB_SHA -ine $headCommit) {
    throw 'Checked-out Git HEAD differs from GITHUB_SHA; refusing to build the wrong source tree.'
}
& $gitCommand.Source -C $root diff --quiet HEAD --
if ($LASTEXITCODE -ne 0) { throw 'Tracked source tree is dirty; commit or revert changes before building.' }
$untrackedInputs = @(& $gitCommand.Source -C $root ls-files --others --exclude-standard -- source tools docs tests .github/workflows)
if ($LASTEXITCODE -ne 0) { throw 'Unable to verify untracked build/test inputs.' }
if ($untrackedInputs.Count -gt 0) { throw "Untracked source/build/test inputs exist; refusing an incomplete provenance build: $($untrackedInputs -join ', ')" }
$sourceCommit = $headCommit
$releaseRoot = Join-Path $root 'release'
$release = Join-Path $releaseRoot ('R3_' + $BuildId)
$worker = Join-Path $dist 'cdrp_pdf_worker.exe'
$hostExe = Join-Path $release 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe'
$manifestPath = Join-Path $release 'PORTABLE_BUILD_MANIFEST.json'
$originalWorker = [IO.File]::ReadAllBytes($workerTarget)
$originalWorkerHash = Get-SHA256 $workerTarget
$workerInstalled = $false
$oldPath = $env:PATH
$oldBundledOnly = $env:CDRP_PDF_BUNDLED_ONLY
$oldGOOS = $env:GOOS
$oldGOARCH = $env:GOARCH
$oldCGO = $env:CGO_ENABLED
$buildLock = $null

if (-not (Test-Path -LiteralPath $script)) { throw "Missing PDF pipeline: $script" }
foreach ($testAsset in @($fieldChecklist, $evidenceCollector, $l5HostAcceptance)) {
    if (-not (Test-Path -LiteralPath $testAsset -PathType Leaf)) { throw "Missing first-round field-test asset: $testAsset" }
}
if (-not (Test-Path -LiteralPath $canonicalUI -PathType Leaf)) { throw 'Missing canonical UI source: source/ui/index.html' }
if ((Get-Item -LiteralPath $canonicalUI).Length -lt 1000) { throw 'Canonical UI source is unexpectedly small.' }

if ([string]::IsNullOrWhiteSpace($GoExecutable)) {
    $goCommand = Get-Command go -ErrorAction Stop
    $GoExecutable = $goCommand.Source
}
if (-not (Test-Path -LiteralPath $GoExecutable -PathType Leaf)) { throw "Go compiler not found: $GoExecutable" }
& $GoExecutable version
Assert-OK 'Go compiler preflight'

New-Item -ItemType Directory -Force $build, $dist, $work, $spec, $releaseRoot | Out-Null
if (Test-Path -LiteralPath $release) { throw "Release directory already exists; choose a new BuildId to preserve previous artifacts: $release" }
$buildLockPath = Join-Path $build 'portable-build.lock'
try {
    $buildLock = [IO.File]::Open($buildLockPath, [IO.FileMode]::OpenOrCreate, [IO.FileAccess]::ReadWrite, [IO.FileShare]::None)
} catch {
    throw 'Another portable build is already using the shared worker/build workspace.'
}
# Recheck under the exclusive workspace lock. A failed lock acquisition must
# never leave a release directory that prevents a clean retry with the same ID.
if (Test-Path -LiteralPath $release) {
    $buildLock.Dispose()
    $buildLock = $null
    throw "Release directory already exists; choose a new BuildId to preserve previous artifacts: $release"
}
$releaseCreated = $false

try {
    New-Item -ItemType Directory -Path $release | Out-Null
    $releaseCreated = $true
    Write-Host '[1/7] Create isolated Python x64 build environment'
    if (Test-Path -LiteralPath $venv) { Remove-Item -LiteralPath $venv -Recurse -Force }
    if ($PythonCommand -eq 'py') { & py -3 -m venv $venv } else { & $PythonCommand -m venv $venv }
    Assert-OK 'Python virtual environment'
    $python = Join-Path $venv 'Scripts\python.exe'
    if (-not (Test-Path -LiteralPath $python)) { throw 'Python venv interpreter missing.' }
    & $python -c "import struct,sys; assert sys.version_info >= (3,10); assert struct.calcsize('P') == 8"
    Assert-OK 'Python version and x64 bitness'

    Write-Host '[2/7] Install pinned, isolated PDF build dependencies'
    & $python -m pip install --upgrade pip
    Assert-OK 'pip upgrade'
    & $python -m pip install 'PyInstaller==6.22.3' 'PyMuPDF==1.26.7' 'Pillow==12.3.0'
    Assert-OK 'Pinned PDF dependencies'
    & $python -c "import fitz,PIL,PyInstaller; assert fitz.VersionBind == '1.26.7', fitz.VersionBind; assert PIL.__version__ == '12.3.0', PIL.__version__; assert PyInstaller.__version__ == '6.22.3', PyInstaller.__version__; print('PyMuPDF',fitz.VersionBind,'Pillow',PIL.__version__,'PyInstaller',PyInstaller.__version__)"
    Assert-OK 'Exact pinned PDF runtime and PyInstaller preflight'
    & $python -c "import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'A4 fixture'); d.save(sys.argv[1]); d.close()" $fixture
    Assert-OK 'Synthetic A4 PDF fixture'

    Write-Host '[3/7] Freeze offline PDF pipeline into one worker executable'
    & $python -m PyInstaller --noconfirm --clean --onefile --console --noupx --name 'cdrp_pdf_worker' --distpath $dist --workpath $work --specpath $spec --hidden-import fitz --hidden-import PIL.Image --collect-all pymupdf --collect-all PIL $script
    Assert-OK 'PyInstaller worker build'
    Check-PE $worker 131072 3

    Write-Host '[4/7] Smoke-test worker on a real PDF fixture'
    $workerStdout = Join-Path $build 'worker-smoke.stdout.json'
    $workerStderr = Join-Path $build 'worker-smoke.stderr.txt'
    foreach ($smokeFile in @($workerStdout, $workerStderr)) {
        if (Test-Path -LiteralPath $smokeFile) { Remove-Item -LiteralPath $smokeFile -Force }
    }
    & $worker verify $fixture --expected-paper A4 --expected-pages 1 1> $workerStdout 2> $workerStderr
    Assert-OK 'Standalone worker PDF verify'
    if (-not (Test-Path -LiteralPath $workerStdout -PathType Leaf)) { throw 'Worker stdout JSON was not captured.' }
    $workerJson = [IO.File]::ReadAllText($workerStdout)
    $workerResult = $workerJson | ConvertFrom-Json
    if ($workerResult.status -ne 'STRUCTURE_CHECKED_VISUAL_UNVERIFIED' -or $workerResult.pages -ne 1) {
        throw 'Standalone worker returned an unexpected result contract.'
    }

    Write-Host '[5/7] Temporarily embed worker; test and build the exact Go host'
    $workerInstalled = $true
    [IO.File]::Copy($worker, $workerTarget, $true)
    Check-PE $workerTarget 131072 3
    Push-Location $src
    try {
        $gofmtCommand = Get-Command gofmt -ErrorAction Stop
        $goFiles = @(Get-ChildItem -LiteralPath $src -Filter '*.go' -File | ForEach-Object { $_.FullName })
        $formatCheckRoot = Join-Path $build ('gofmt-check-' + $BuildId)
        if (Test-Path -LiteralPath $formatCheckRoot) { Remove-Item -LiteralPath $formatCheckRoot -Recurse -Force }
        New-Item -ItemType Directory -Path $formatCheckRoot | Out-Null
        $unformatted = @()
        try {
            foreach ($goFile in $goFiles) {
                # Git for Windows may materialize CRLF worktree files. Check normalized temporary copies
                # so gofmt validates Go syntax/style, not checkout line-ending policy.
                $normalized = [IO.File]::ReadAllText($goFile).Replace("`r`n", "`n")
                $tempGo = Join-Path $formatCheckRoot ([IO.Path]::GetFileName($goFile))
                [IO.File]::WriteAllText($tempGo, $normalized, [System.Text.UTF8Encoding]::new($false))
                $formatOutput = @(& $gofmtCommand.Source -l $tempGo)
                Assert-OK 'gofmt inspection'
                if ($formatOutput.Count -gt 0) { $unformatted += $goFile }
            }
        } finally {
            if (Test-Path -LiteralPath $formatCheckRoot) { Remove-Item -LiteralPath $formatCheckRoot -Recurse -Force }
        }
        if ($unformatted.Count -gt 0) {
            throw "Go source is not gofmt-clean; build must not modify source files: $($unformatted -join ', ')"
        }
        $env:PATH = (Join-Path $venv 'Scripts') + ';' + $env:PATH
        $env:CDRP_PDF_BUNDLED_ONLY = '1'
        Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
        & $GoExecutable test -count=1 -timeout=180s ./...
        Assert-OK 'Go tests with the embedded worker'
        & $GoExecutable vet ./...
        Assert-OK 'Go vet'
        & $python -m unittest discover -s (Join-Path $root 'tests') -p 'test_*.py' -v
        Assert-OK 'Offline PDF Python tests'
        & $python -m unittest discover -s (Join-Path $root 'tools') -p 'test_*.py' -v
        Assert-OK 'Source contract Python tests'
        & $python (Join-Path $root 'tools\check_r2_contracts.py')
        Assert-OK 'R2 preservation contract'
        & $python (Join-Path $root 'tools\check_r3_contracts.py')
        Assert-OK 'R3 integration contract'
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
        $env:CGO_ENABLED = '0'
        & $GoExecutable build -trimpath -ldflags '-s -w -H windowsgui' -o $hostExe .
        Assert-OK 'Windows x64 host build'
    } finally {
        $env:PATH = $oldPath
        if ($null -eq $oldBundledOnly) { Remove-Item Env:CDRP_PDF_BUNDLED_ONLY -ErrorAction SilentlyContinue } else { $env:CDRP_PDF_BUNDLED_ONLY = $oldBundledOnly }
        if ($null -eq $oldGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $oldGOOS }
        if ($null -eq $oldGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $oldGOARCH }
        if ($null -eq $oldCGO) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $oldCGO }
        Pop-Location
    }
    Check-PE $hostExe 1048576 2

    Write-Host '[6/7] Verify embedded worker and host hashes'
    $workerHash = Get-SHA256 $workerTarget
    $hostHash = Get-SHA256 $hostExe
    if ($workerHash -ne (Get-SHA256 $worker)) { throw 'Embedded worker changed during build.' }

    Write-Host '[7/7] Write release evidence manifest'
    $manifest = [ordered]@{
        release = 'CDRP AutoCAD 2014 R3 Portable x64'
        host_file = (Split-Path $hostExe -Leaf)
        host_sha256 = $hostHash
        host_bytes = (Get-Item -LiteralPath $hostExe).Length
        embedded_worker_sha256 = $workerHash
        embedded_worker_bytes = (Get-Item -LiteralPath $workerTarget).Length
        python_required_on_target = $false
        build_python = (& $python --version 2>&1 | Out-String).Trim()
        pymupdf = '1.26.7'
        pillow = '12.3.0'
        pyinstaller = '6.22.3'
        go_version = ((& $GoExecutable version) -join ' ')
        build_os = 'Windows x64'
        offline_pdf_worker_smoke = 'PASS'
        go_tests_with_embedded_worker = 'PASS'
        autocad_2014_real_plot = 'NOT RUN'
        pdf_visual_acceptance = 'NOT APPROVED'
        build_id = $BuildId
        source_commit_sha = $sourceCommit.ToLowerInvariant()
        pdf_pipeline_sha256 = (Get-SHA256 $script)
        field_test_checklist_sha256 = (Get-SHA256 $fieldChecklist)
        field_evidence_collector_sha256 = (Get-SHA256 $evidenceCollector)
        l5_host_acceptance_sha256 = (Get-SHA256 $l5HostAcceptance)
        worker_pe_machine = 'AMD64 / PE32+'
        worker_subsystem = 'WINDOWS_CUI'
        host_pe_machine = 'AMD64 / PE32+'
        host_subsystem = 'WINDOWS_GUI'
        build_script_sha256 = (Get-SHA256 $PSCommandPath)
        distribution_gate = 'INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW'
        licensing = 'PyMuPDF AGPLv3 or commercial; distribution requires license compliance review.'
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestPath -Encoding UTF8
    Write-Host "SUCCESS: $hostExe" -ForegroundColor Green
    Write-Host 'The EXE embeds a verified worker; AutoCAD real-plot acceptance remains separate.'
} catch {
    if ($releaseCreated) {
        if (Test-Path -LiteralPath $hostExe -PathType Leaf) { Remove-Item -LiteralPath $hostExe -Force }
        if (Test-Path -LiteralPath $manifestPath -PathType Leaf) { Remove-Item -LiteralPath $manifestPath -Force }
        if ((Test-Path -LiteralPath $release -PathType Container) -and
            @(Get-ChildItem -LiteralPath $release -Force).Count -eq 0) {
            Remove-Item -LiteralPath $release -Force
        }
    }
    throw
} finally {
    try {
        if ($workerInstalled) {
            [IO.File]::WriteAllBytes($workerTarget, $originalWorker)
            if ((Get-SHA256 $workerTarget) -ne $originalWorkerHash) {
                throw 'Original embedded PDF worker SHA-256 did not restore exactly.'
            }
        }
    } catch {
        if (Test-Path -LiteralPath $hostExe -PathType Leaf) { Remove-Item -LiteralPath $hostExe -Force -ErrorAction SilentlyContinue }
        if (Test-Path -LiteralPath $manifestPath -PathType Leaf) { Remove-Item -LiteralPath $manifestPath -Force -ErrorAction SilentlyContinue }
        if ($releaseCreated -and (Test-Path -LiteralPath $release -PathType Container) -and
            @(Get-ChildItem -LiteralPath $release -Force).Count -eq 0) {
            Remove-Item -LiteralPath $release -Force -ErrorAction SilentlyContinue
        }
        throw "Worker restoration failed; portable outputs invalidated: $($_.Exception.Message)"
    } finally {
        $env:PATH = $oldPath
        if ($null -eq $oldBundledOnly) { Remove-Item Env:CDRP_PDF_BUNDLED_ONLY -ErrorAction SilentlyContinue } else { $env:CDRP_PDF_BUNDLED_ONLY = $oldBundledOnly }
        if ($null -eq $oldGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $oldGOOS }
        if ($null -eq $oldGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $oldGOARCH }
        if ($null -eq $oldCGO) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $oldCGO }
        if (-not $KeepBuildEnvironment -and (Test-Path -LiteralPath $venv)) {
            Remove-Item -LiteralPath $venv -Recurse -Force
        }
        if ($buildLock) { $buildLock.Dispose(); $buildLock = $null }
    }
}
