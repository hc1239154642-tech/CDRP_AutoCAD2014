#requires -Version 5.1
<#
.SYNOPSIS
  Build a single Windows x64 CDRP executable with the offline PDF worker embedded.
.DESCRIPTION
  Requires Windows x64, Go, Python 3 x64 and network access for pinned build dependencies.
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
function Check-PE([string] $Path, [long] $MinimumBytes) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { throw "Missing file: $Path" }
    $item = Get-Item -LiteralPath $Path
    if ($item.Length -lt $MinimumBytes) { throw "File too small to be a usable PE: $Path ($($item.Length) bytes)" }
    $stream = [IO.File]::OpenRead($Path)
    try {
        if ($stream.ReadByte() -ne 77 -or $stream.ReadByte() -ne 90) { throw "MZ signature missing: $Path" }
    } finally { $stream.Dispose() }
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
$build = Join-Path $root '.build_portable'
$fixture = Join-Path $build 'a4_fixture.pdf'
$upperUI = Join-Path $src 'UI_index.html'
$lowerUI = Join-Path $src 'ui\index.html'
$workerTarget = Join-Path $src 'embedded_pdf_worker.exe'
$venv = Join-Path $build 'venv'
$dist = Join-Path $build 'worker_dist'
$work = Join-Path $build 'pyinstaller_work'
$spec = Join-Path $build 'pyinstaller_spec'
if ([string]::IsNullOrWhiteSpace($BuildId)) {
    $git = Get-Command git -ErrorAction SilentlyContinue
    if ($git) {
        $candidateId = (& $git.Source -C $root rev-parse --short HEAD 2>$null | Out-String).Trim()
        if ($LASTEXITCODE -eq 0 -and $candidateId -match '^[0-9a-fA-F]{7,40}

if (-not (Test-Path -LiteralPath $script)) { throw "Missing PDF pipeline: $script" }
if (-not (Test-Path -LiteralPath $upperUI) -or -not (Test-Path -LiteralPath $lowerUI)) { throw 'Missing UI source copy.' }
$upperBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($upperUI))
$lowerBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($lowerUI))
if ($upperBytes -ne $lowerBytes) { throw 'UI_index.html and ui/index.html differ; synchronize source before building.' }

if ([string]::IsNullOrWhiteSpace($GoExecutable)) {
    $goCommand = Get-Command go -ErrorAction Stop
    $GoExecutable = $goCommand.Source
}
if (-not (Test-Path -LiteralPath $GoExecutable -PathType Leaf)) { throw "Go compiler not found: $GoExecutable" }
& $GoExecutable version
Assert-OK 'Go compiler preflight'

New-Item -ItemType Directory -Force $build, $dist, $work, $spec, $releaseRoot | Out-Null
if (Test-Path -LiteralPath $release) { throw "Release directory already exists; choose a new BuildId to preserve previous artifacts: $release" }
New-Item -ItemType Directory -Path $release | Out-Null

try {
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
    & $python -c "import fitz; from PIL import Image; print('PyMuPDF',fitz.VersionBind,'Pillow',Image.__version__)"
    Assert-OK 'PDF runtime import preflight'
    & $python -c "import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'A4 fixture'); d.save(sys.argv[1]); d.close()" $fixture
    Assert-OK 'Synthetic A4 PDF fixture'

    Write-Host '[3/7] Freeze offline PDF pipeline into one worker executable'
    & $python -m PyInstaller --noconfirm --clean --onefile --console --noupx --name 'cdrp_pdf_worker' --distpath $dist --workpath $work --specpath $spec --hidden-import fitz --hidden-import PIL.Image --collect-all pymupdf --collect-all PIL $script
    Assert-OK 'PyInstaller worker build'
    Check-PE $worker 131072

    Write-Host '[4/7] Smoke-test worker on a real PDF fixture'
    $jsonLines = & $worker verify $fixture --expected-paper A4 --expected-pages 1 2>&1
    Assert-OK 'Standalone worker PDF verify'
    $workerResult = ($jsonLines -join [Environment]::NewLine) | ConvertFrom-Json
    if ($workerResult.status -ne 'STRUCTURE_CHECKED_VISUAL_UNVERIFIED' -or $workerResult.pages -ne 1) {
        throw 'Standalone worker returned an unexpected result contract.'
    }

    Write-Host '[5/7] Temporarily embed worker; test and build the exact Go host'
    [IO.File]::Copy($worker, $workerTarget, $true)
    $workerInstalled = $true
    Check-PE $workerTarget 131072
    Push-Location $src
    try {
        $gofmtCommand = Get-Command gofmt -ErrorAction Stop
        $gofmt = & $gofmtCommand.Source -l *.go
        Assert-OK 'gofmt inspection'
        if ($gofmt -and ($gofmt | Where-Object { $_.Trim() -ne '' })) {
            throw 'Go source is not gofmt-clean; format and review the source before release.'
        }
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
        Pop-Location
    }
    Check-PE $hostExe 1048576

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
        licensing = 'PyMuPDF AGPLv3 or commercial; distribution requires license compliance review.'
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestPath -Encoding UTF8
    Write-Host "SUCCESS: $hostExe" -ForegroundColor Green
    Write-Host 'The EXE embeds a verified worker; AutoCAD real-plot acceptance remains separate.'
} finally {
    if ($workerInstalled) {
        [IO.File]::WriteAllBytes($workerTarget, $originalWorker)
    }
    $env:PATH = $oldPath
    foreach ($name in @('CDRP_PDF_BUNDLED_ONLY', 'GOOS', 'GOARCH', 'CGO_ENABLED')) {
        $oldValue = switch ($name) {
            'CDRP_PDF_BUNDLED_ONLY' { $oldBundledOnly }
            'GOOS' { $oldGOOS }
            'GOARCH' { $oldGOARCH }
            'CGO_ENABLED' { $oldCGO }
        }
        if ($null -eq $oldValue) { Remove-Item ("Env:" + $name) -ErrorAction SilentlyContinue }
        else { Set-Item ("Env:" + $name) $oldValue }
    }
    if (-not $KeepBuildEnvironment -and (Test-Path -LiteralPath $venv)) {
        Remove-Item -LiteralPath $venv -Recurse -Force
    }
}
) { $BuildId = $candidateId }
    }
    if ([string]::IsNullOrWhiteSpace($BuildId)) { $BuildId = Get-Date -Format 'yyyyMMdd_HHmmss' }
}
if ($BuildId -notmatch '^[A-Za-z0-9._-]{4,64}

if (-not (Test-Path -LiteralPath $script)) { throw "Missing PDF pipeline: $script" }
if (-not (Test-Path -LiteralPath $upperUI) -or -not (Test-Path -LiteralPath $lowerUI)) { throw 'Missing UI source copy.' }
$upperBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($upperUI))
$lowerBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($lowerUI))
if ($upperBytes -ne $lowerBytes) { throw 'UI_index.html and ui/index.html differ; synchronize source before building.' }

if ([string]::IsNullOrWhiteSpace($GoExecutable)) {
    $goCommand = Get-Command go -ErrorAction Stop
    $GoExecutable = $goCommand.Source
}
if (-not (Test-Path -LiteralPath $GoExecutable -PathType Leaf)) { throw "Go compiler not found: $GoExecutable" }
& $GoExecutable version
Assert-OK 'Go compiler preflight'

New-Item -ItemType Directory -Force $build, $dist, $work, $spec, $release | Out-Null
foreach ($old in @($hostExe, $manifestPath)) {
    if (Test-Path -LiteralPath $old -PathType Leaf) { Remove-Item -LiteralPath $old -Force }
}

try {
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
    & $python -c "import fitz; from PIL import Image; print('PyMuPDF',fitz.VersionBind,'Pillow',Image.__version__)"
    Assert-OK 'PDF runtime import preflight'
    & $python -c "import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'A4 fixture'); d.save(sys.argv[1]); d.close()" $fixture
    Assert-OK 'Synthetic A4 PDF fixture'

    Write-Host '[3/7] Freeze offline PDF pipeline into one worker executable'
    & $python -m PyInstaller --noconfirm --clean --onefile --console --noupx --name 'cdrp_pdf_worker' --distpath $dist --workpath $work --specpath $spec --hidden-import fitz --hidden-import PIL.Image --collect-all pymupdf --collect-all PIL $script
    Assert-OK 'PyInstaller worker build'
    Check-PE $worker 131072

    Write-Host '[4/7] Smoke-test worker on a real PDF fixture'
    $jsonLines = & $worker verify $fixture --expected-paper A4 --expected-pages 1 2>&1
    Assert-OK 'Standalone worker PDF verify'
    $workerResult = ($jsonLines -join [Environment]::NewLine) | ConvertFrom-Json
    if ($workerResult.status -ne 'STRUCTURE_CHECKED_VISUAL_UNVERIFIED' -or $workerResult.pages -ne 1) {
        throw 'Standalone worker returned an unexpected result contract.'
    }

    Write-Host '[5/7] Temporarily embed worker; test and build the exact Go host'
    [IO.File]::Copy($worker, $workerTarget, $true)
    $workerInstalled = $true
    Check-PE $workerTarget 131072
    Push-Location $src
    try {
        $gofmtCommand = Get-Command gofmt -ErrorAction Stop
        $gofmt = & $gofmtCommand.Source -l *.go
        Assert-OK 'gofmt inspection'
        if ($gofmt -and ($gofmt | Where-Object { $_.Trim() -ne '' })) {
            throw 'Go source is not gofmt-clean; format and review the source before release.'
        }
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
        Pop-Location
    }
    Check-PE $hostExe 1048576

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
        licensing = 'PyMuPDF AGPLv3 or commercial; distribution requires license compliance review.'
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestPath -Encoding UTF8
    Write-Host "SUCCESS: $hostExe" -ForegroundColor Green
    Write-Host 'The EXE embeds a verified worker; AutoCAD real-plot acceptance remains separate.'
} finally {
    if ($workerInstalled) {
        [IO.File]::WriteAllBytes($workerTarget, $originalWorker)
    }
    if (-not $KeepBuildEnvironment -and (Test-Path -LiteralPath $venv)) {
        Remove-Item -LiteralPath $venv -Recurse -Force
    }
}
) { throw 'BuildId must contain 4-64 safe filename characters.' }
$releaseRoot = Join-Path $root 'release'
$release = Join-Path $releaseRoot ('R3_' + $BuildId)
$worker = Join-Path $dist 'cdrp_pdf_worker.exe'
$hostExe = Join-Path $release 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe'
$manifestPath = Join-Path $release 'PORTABLE_BUILD_MANIFEST.json'
$originalWorker = [IO.File]::ReadAllBytes($workerTarget)
$workerInstalled = $false
$oldPath = $env:PATH
$oldBundledOnly = $env:CDRP_PDF_BUNDLED_ONLY
$oldGOOS = $env:GOOS
$oldGOARCH = $env:GOARCH
$oldCGO = $env:CGO_ENABLED

if (-not (Test-Path -LiteralPath $script)) { throw "Missing PDF pipeline: $script" }
if (-not (Test-Path -LiteralPath $upperUI) -or -not (Test-Path -LiteralPath $lowerUI)) { throw 'Missing UI source copy.' }
$upperBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($upperUI))
$lowerBytes = [Convert]::ToBase64String([IO.File]::ReadAllBytes($lowerUI))
if ($upperBytes -ne $lowerBytes) { throw 'UI_index.html and ui/index.html differ; synchronize source before building.' }

if ([string]::IsNullOrWhiteSpace($GoExecutable)) {
    $goCommand = Get-Command go -ErrorAction Stop
    $GoExecutable = $goCommand.Source
}
if (-not (Test-Path -LiteralPath $GoExecutable -PathType Leaf)) { throw "Go compiler not found: $GoExecutable" }
& $GoExecutable version
Assert-OK 'Go compiler preflight'

New-Item -ItemType Directory -Force $build, $dist, $work, $spec, $release | Out-Null
foreach ($old in @($hostExe, $manifestPath)) {
    if (Test-Path -LiteralPath $old -PathType Leaf) { Remove-Item -LiteralPath $old -Force }
}

try {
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
    & $python -c "import fitz; from PIL import Image; print('PyMuPDF',fitz.VersionBind,'Pillow',Image.__version__)"
    Assert-OK 'PDF runtime import preflight'
    & $python -c "import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'A4 fixture'); d.save(sys.argv[1]); d.close()" $fixture
    Assert-OK 'Synthetic A4 PDF fixture'

    Write-Host '[3/7] Freeze offline PDF pipeline into one worker executable'
    & $python -m PyInstaller --noconfirm --clean --onefile --console --noupx --name 'cdrp_pdf_worker' --distpath $dist --workpath $work --specpath $spec --hidden-import fitz --hidden-import PIL.Image --collect-all pymupdf --collect-all PIL $script
    Assert-OK 'PyInstaller worker build'
    Check-PE $worker 131072

    Write-Host '[4/7] Smoke-test worker on a real PDF fixture'
    $jsonLines = & $worker verify $fixture --expected-paper A4 --expected-pages 1 2>&1
    Assert-OK 'Standalone worker PDF verify'
    $workerResult = ($jsonLines -join [Environment]::NewLine) | ConvertFrom-Json
    if ($workerResult.status -ne 'STRUCTURE_CHECKED_VISUAL_UNVERIFIED' -or $workerResult.pages -ne 1) {
        throw 'Standalone worker returned an unexpected result contract.'
    }

    Write-Host '[5/7] Temporarily embed worker; test and build the exact Go host'
    [IO.File]::Copy($worker, $workerTarget, $true)
    $workerInstalled = $true
    Check-PE $workerTarget 131072
    Push-Location $src
    try {
        $gofmtCommand = Get-Command gofmt -ErrorAction Stop
        $gofmt = & $gofmtCommand.Source -l *.go
        Assert-OK 'gofmt inspection'
        if ($gofmt -and ($gofmt | Where-Object { $_.Trim() -ne '' })) {
            throw 'Go source is not gofmt-clean; format and review the source before release.'
        }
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
        Pop-Location
    }
    Check-PE $hostExe 1048576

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
        licensing = 'PyMuPDF AGPLv3 or commercial; distribution requires license compliance review.'
    }
    $manifest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $manifestPath -Encoding UTF8
    Write-Host "SUCCESS: $hostExe" -ForegroundColor Green
    Write-Host 'The EXE embeds a verified worker; AutoCAD real-plot acceptance remains separate.'
} finally {
    if ($workerInstalled) {
        [IO.File]::WriteAllBytes($workerTarget, $originalWorker)
    }
    if (-not $KeepBuildEnvironment -and (Test-Path -LiteralPath $venv)) {
        Remove-Item -LiteralPath $venv -Recurse -Force
    }
}
