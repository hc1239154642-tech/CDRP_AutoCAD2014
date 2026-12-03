#requires -Version 5.1
<#
.SYNOPSIS
  Build and assemble the CDRP R3 first-round AutoCAD 2014 field-test package.
.DESCRIPTION
  Produces a traceable ZIP containing the portable EXE, build manifest,
  first-field checklist, evidence scripts and usage/licensing notes.
  The EXE is built from the current clean Git HEAD by build_windows_portable.ps1.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $BuildId,
    [string] $PythonCommand = 'py',
    [string] $GoExecutable = '',
    [string] $Version = '',
    [switch] $SkipBuild
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ($BuildId -notmatch '^[A-Za-z0-9._-]{4,64}
$root = Split-Path -Parent $PSScriptRoot
$builder = Join-Path $PSScriptRoot 'build_windows_portable.ps1'
$git = Get-Command git -ErrorAction Stop
$head = (& $git.Source -C $root rev-parse HEAD 2>$null | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $head -notmatch '^[0-9a-fA-F]{40}$') {
    throw 'Git HEAD is unavailable; refusing to package an untraceable build.'
}

if (-not $SkipBuild) {
    $buildArgs = @('-PythonCommand', $PythonCommand, '-BuildId', $BuildId)
    if (-not [string]::IsNullOrWhiteSpace($GoExecutable)) {
        $buildArgs += @('-GoExecutable', $GoExecutable)
    }
    & $builder @buildArgs
}

$releaseRoot = Join-Path $root 'release'
$release = Join-Path $releaseRoot ('R3_' + $BuildId)
$exe = Join-Path $release 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe'
$manifestPath = Join-Path $release 'PORTABLE_BUILD_MANIFEST.json'
$zipName = if ([string]::IsNullOrWhiteSpace($Version)) {
    'CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_' + $BuildId + '.zip'
} else {
    'CDRP_AutoCAD2014_v' + $Version + '_FULL.zip'
}
$zipPath = Join-Path $release $zipName
$zipTemp = $zipPath + '.partial.zip'
$shaPath = $zipPath + '.sha256'
$shaTemp = $shaPath + '.partial'
$stage = Join-Path $releaseRoot ('.package-stage-' + $BuildId)

if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "Missing portable EXE: $exe" }
if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) { throw "Missing build manifest: $manifestPath" }
if (Test-Path -LiteralPath $zipPath) { throw "Package already exists; choose a new BuildId: $zipPath" }
if (Test-Path -LiteralPath $stage) { throw "Package staging directory already exists: $stage" }

$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if ($manifest.source_commit_sha -ne $head.ToLowerInvariant()) {
    throw 'Manifest source commit does not match the current Git HEAD.'
}
$actualHostHash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant()
$actualHostBytes = (Get-Item -LiteralPath $exe).Length
if ($manifest.host_sha256 -ne $actualHostHash) { throw 'Manifest host SHA-256 mismatch.' }
if ([long]$manifest.host_bytes -ne [long]$actualHostBytes) { throw 'Manifest host byte-count mismatch.' }
if ($manifest.autocad_2014_real_plot -ne 'NOT RUN' -or $manifest.pdf_visual_acceptance -ne 'NOT APPROVED') {
    throw 'Manifest acceptance boundary is inconsistent; refusing to package.'
}
if ($manifest.distribution_gate -ne 'INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW') {
    throw 'Unexpected distribution/licensing gate; refusing to package.'
}

$files = @(
    @{ Source = $exe; Relative = 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe' },
    @{ Source = $manifestPath; Relative = 'PORTABLE_BUILD_MANIFEST.json' },
    @{ Source = (Join-Path $root 'README.md'); Relative = 'README.md' },
    @{ Source = (Join-Path $root 'docs\R3_FIRST_FIELD_TEST_PACKAGE_README.md'); Relative = 'docs/R3_FIRST_FIELD_TEST_PACKAGE_README.md' },
    @{ Source = (Join-Path $root 'docs\R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md'); Relative = 'docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md' },
    @{ Source = (Join-Path $root 'tools\collect_r3_field_evidence.ps1'); Relative = 'tools/collect_r3_field_evidence.ps1' },
    @{ Source = (Join-Path $root 'tools\run_l5_host_acceptance.ps1'); Relative = 'tools/run_l5_host_acceptance.ps1' }
)
foreach ($entry in $files) {
    if (-not (Test-Path -LiteralPath $entry.Source -PathType Leaf)) {
        throw "Required package input is missing: $($entry.Source)"
    }
}

try {
    New-Item -ItemType Directory -Path $stage | Out-Null
    foreach ($entry in $files) {
        $destination = Join-Path $stage ($entry.Relative.Replace('/', '\'))
        $parentDir = Split-Path -Parent $destination
        if (-not (Test-Path -LiteralPath $parentDir)) {
            New-Item -ItemType Directory -Path $parentDir -Force | Out-Null
        }
        Copy-Item -LiteralPath $entry.Source -Destination $destination
    }

    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zipTemp -CompressionLevel Optimal
    if (-not (Test-Path -LiteralPath $zipTemp -PathType Leaf)) { throw 'ZIP archive was not created.' }
    if ((Get-Item -LiteralPath $zipTemp).Length -lt 1000000) { throw 'ZIP archive is unexpectedly small; EXE may be missing.' }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($zipTemp)
    try {
        $actualEntries = @($archive.Entries | ForEach-Object { $_.FullName })
        foreach ($entry in $files) {
            $expected = $entry.Relative.Replace('\', '/')
            if ($actualEntries -notcontains $expected) {
                throw "ZIP is missing required entry: $expected"
            }
        }
    } finally {
        $archive.Dispose()
    }

    Move-Item -LiteralPath $zipTemp -Destination $zipPath
    $packageHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -LiteralPath $shaTemp -Value ($packageHash + '  ' + $zipName) -Encoding ASCII
    Move-Item -LiteralPath $shaTemp -Destination $shaPath

    Write-Host "PACKAGE: $zipPath" -ForegroundColor Green
    Write-Host "SHA256:  $packageHash"
    Write-Host "SOURCE:  $head"
} finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    if (Test-Path -LiteralPath $shaTemp) { Remove-Item -LiteralPath $shaTemp -Force }
}
) {
    throw 'BuildId must contain 4-64 safe filename characters.'
}
if (-not [string]::IsNullOrWhiteSpace($Version) -and $Version -notmatch '^\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?
$root = Split-Path -Parent $PSScriptRoot
$builder = Join-Path $PSScriptRoot 'build_windows_portable.ps1'
$git = Get-Command git -ErrorAction Stop
$head = (& $git.Source -C $root rev-parse HEAD 2>$null | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $head -notmatch '^[0-9a-fA-F]{40}$') {
    throw 'Git HEAD is unavailable; refusing to package an untraceable build.'
}

if (-not $SkipBuild) {
    $buildArgs = @('-PythonCommand', $PythonCommand, '-BuildId', $BuildId)
    if (-not [string]::IsNullOrWhiteSpace($GoExecutable)) {
        $buildArgs += @('-GoExecutable', $GoExecutable)
    }
    & $builder @buildArgs
}

$releaseRoot = Join-Path $root 'release'
$release = Join-Path $releaseRoot ('R3_' + $BuildId)
$exe = Join-Path $release 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe'
$manifestPath = Join-Path $release 'PORTABLE_BUILD_MANIFEST.json'
$zipName = 'CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_' + $BuildId + '.zip'
$zipPath = Join-Path $release $zipName
$zipTemp = $zipPath + '.partial.zip'
$shaPath = $zipPath + '.sha256'
$shaTemp = $shaPath + '.partial'
$stage = Join-Path $releaseRoot ('.package-stage-' + $BuildId)

if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "Missing portable EXE: $exe" }
if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) { throw "Missing build manifest: $manifestPath" }
if (Test-Path -LiteralPath $zipPath) { throw "Package already exists; choose a new BuildId: $zipPath" }
if (Test-Path -LiteralPath $stage) { throw "Package staging directory already exists: $stage" }

$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if ($manifest.source_commit_sha -ne $head.ToLowerInvariant()) {
    throw 'Manifest source commit does not match the current Git HEAD.'
}
$actualHostHash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant()
$actualHostBytes = (Get-Item -LiteralPath $exe).Length
if ($manifest.host_sha256 -ne $actualHostHash) { throw 'Manifest host SHA-256 mismatch.' }
if ([long]$manifest.host_bytes -ne [long]$actualHostBytes) { throw 'Manifest host byte-count mismatch.' }
if ($manifest.autocad_2014_real_plot -ne 'NOT RUN' -or $manifest.pdf_visual_acceptance -ne 'NOT APPROVED') {
    throw 'Manifest acceptance boundary is inconsistent; refusing to package.'
}
if ($manifest.distribution_gate -ne 'INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW') {
    throw 'Unexpected distribution/licensing gate; refusing to package.'
}

$files = @(
    @{ Source = $exe; Relative = 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe' },
    @{ Source = $manifestPath; Relative = 'PORTABLE_BUILD_MANIFEST.json' },
    @{ Source = (Join-Path $root 'README.md'); Relative = 'README.md' },
    @{ Source = (Join-Path $root 'docs\R3_FIRST_FIELD_TEST_PACKAGE_README.md'); Relative = 'docs/R3_FIRST_FIELD_TEST_PACKAGE_README.md' },
    @{ Source = (Join-Path $root 'docs\R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md'); Relative = 'docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md' },
    @{ Source = (Join-Path $root 'tools\collect_r3_field_evidence.ps1'); Relative = 'tools/collect_r3_field_evidence.ps1' },
    @{ Source = (Join-Path $root 'tools\run_l5_host_acceptance.ps1'); Relative = 'tools/run_l5_host_acceptance.ps1' }
)
foreach ($entry in $files) {
    if (-not (Test-Path -LiteralPath $entry.Source -PathType Leaf)) {
        throw "Required package input is missing: $($entry.Source)"
    }
}

try {
    New-Item -ItemType Directory -Path $stage | Out-Null
    foreach ($entry in $files) {
        $destination = Join-Path $stage ($entry.Relative.Replace('/', '\'))
        $parentDir = Split-Path -Parent $destination
        if (-not (Test-Path -LiteralPath $parentDir)) {
            New-Item -ItemType Directory -Path $parentDir -Force | Out-Null
        }
        Copy-Item -LiteralPath $entry.Source -Destination $destination
    }

    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zipTemp -CompressionLevel Optimal
    if (-not (Test-Path -LiteralPath $zipTemp -PathType Leaf)) { throw 'ZIP archive was not created.' }
    if ((Get-Item -LiteralPath $zipTemp).Length -lt 1000000) { throw 'ZIP archive is unexpectedly small; EXE may be missing.' }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($zipTemp)
    try {
        $actualEntries = @($archive.Entries | ForEach-Object { $_.FullName })
        foreach ($entry in $files) {
            $expected = $entry.Relative.Replace('\', '/')
            if ($actualEntries -notcontains $expected) {
                throw "ZIP is missing required entry: $expected"
            }
        }
    } finally {
        $archive.Dispose()
    }

    Move-Item -LiteralPath $zipTemp -Destination $zipPath
    $packageHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -LiteralPath $shaTemp -Value ($packageHash + '  ' + $zipName) -Encoding ASCII
    Move-Item -LiteralPath $shaTemp -Destination $shaPath

    Write-Host "PACKAGE: $zipPath" -ForegroundColor Green
    Write-Host "SHA256:  $packageHash"
    Write-Host "SOURCE:  $head"
} finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    if (Test-Path -LiteralPath $shaTemp) { Remove-Item -LiteralPath $shaTemp -Force }
}
) {
    throw 'Version must be a semantic version such as 0.1.6 or 0.1.6-rc.1.'
}
$root = Split-Path -Parent $PSScriptRoot
$builder = Join-Path $PSScriptRoot 'build_windows_portable.ps1'
$git = Get-Command git -ErrorAction Stop
$head = (& $git.Source -C $root rev-parse HEAD 2>$null | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $head -notmatch '^[0-9a-fA-F]{40}$') {
    throw 'Git HEAD is unavailable; refusing to package an untraceable build.'
}

if (-not $SkipBuild) {
    $buildArgs = @('-PythonCommand', $PythonCommand, '-BuildId', $BuildId)
    if (-not [string]::IsNullOrWhiteSpace($GoExecutable)) {
        $buildArgs += @('-GoExecutable', $GoExecutable)
    }
    & $builder @buildArgs
}

$releaseRoot = Join-Path $root 'release'
$release = Join-Path $releaseRoot ('R3_' + $BuildId)
$exe = Join-Path $release 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe'
$manifestPath = Join-Path $release 'PORTABLE_BUILD_MANIFEST.json'
$zipName = 'CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_' + $BuildId + '.zip'
$zipPath = Join-Path $release $zipName
$zipTemp = $zipPath + '.partial.zip'
$shaPath = $zipPath + '.sha256'
$shaTemp = $shaPath + '.partial'
$stage = Join-Path $releaseRoot ('.package-stage-' + $BuildId)

if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "Missing portable EXE: $exe" }
if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) { throw "Missing build manifest: $manifestPath" }
if (Test-Path -LiteralPath $zipPath) { throw "Package already exists; choose a new BuildId: $zipPath" }
if (Test-Path -LiteralPath $stage) { throw "Package staging directory already exists: $stage" }

$manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
if ($manifest.source_commit_sha -ne $head.ToLowerInvariant()) {
    throw 'Manifest source commit does not match the current Git HEAD.'
}
$actualHostHash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant()
$actualHostBytes = (Get-Item -LiteralPath $exe).Length
if ($manifest.host_sha256 -ne $actualHostHash) { throw 'Manifest host SHA-256 mismatch.' }
if ([long]$manifest.host_bytes -ne [long]$actualHostBytes) { throw 'Manifest host byte-count mismatch.' }
if ($manifest.autocad_2014_real_plot -ne 'NOT RUN' -or $manifest.pdf_visual_acceptance -ne 'NOT APPROVED') {
    throw 'Manifest acceptance boundary is inconsistent; refusing to package.'
}
if ($manifest.distribution_gate -ne 'INTERNAL_TEST_ONLY_PENDING_LICENSE_REVIEW') {
    throw 'Unexpected distribution/licensing gate; refusing to package.'
}

$files = @(
    @{ Source = $exe; Relative = 'CDRP_AutoCAD2014_R3_PORTABLE_x64.exe' },
    @{ Source = $manifestPath; Relative = 'PORTABLE_BUILD_MANIFEST.json' },
    @{ Source = (Join-Path $root 'README.md'); Relative = 'README.md' },
    @{ Source = (Join-Path $root 'docs\R3_FIRST_FIELD_TEST_PACKAGE_README.md'); Relative = 'docs/R3_FIRST_FIELD_TEST_PACKAGE_README.md' },
    @{ Source = (Join-Path $root 'docs\R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md'); Relative = 'docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md' },
    @{ Source = (Join-Path $root 'tools\collect_r3_field_evidence.ps1'); Relative = 'tools/collect_r3_field_evidence.ps1' },
    @{ Source = (Join-Path $root 'tools\run_l5_host_acceptance.ps1'); Relative = 'tools/run_l5_host_acceptance.ps1' }
)
foreach ($entry in $files) {
    if (-not (Test-Path -LiteralPath $entry.Source -PathType Leaf)) {
        throw "Required package input is missing: $($entry.Source)"
    }
}

try {
    New-Item -ItemType Directory -Path $stage | Out-Null
    foreach ($entry in $files) {
        $destination = Join-Path $stage ($entry.Relative.Replace('/', '\'))
        $parentDir = Split-Path -Parent $destination
        if (-not (Test-Path -LiteralPath $parentDir)) {
            New-Item -ItemType Directory -Path $parentDir -Force | Out-Null
        }
        Copy-Item -LiteralPath $entry.Source -Destination $destination
    }

    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zipTemp -CompressionLevel Optimal
    if (-not (Test-Path -LiteralPath $zipTemp -PathType Leaf)) { throw 'ZIP archive was not created.' }
    if ((Get-Item -LiteralPath $zipTemp).Length -lt 1000000) { throw 'ZIP archive is unexpectedly small; EXE may be missing.' }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($zipTemp)
    try {
        $actualEntries = @($archive.Entries | ForEach-Object { $_.FullName })
        foreach ($entry in $files) {
            $expected = $entry.Relative.Replace('\', '/')
            if ($actualEntries -notcontains $expected) {
                throw "ZIP is missing required entry: $expected"
            }
        }
    } finally {
        $archive.Dispose()
    }

    Move-Item -LiteralPath $zipTemp -Destination $zipPath
    $packageHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -LiteralPath $shaTemp -Value ($packageHash + '  ' + $zipName) -Encoding ASCII
    Move-Item -LiteralPath $shaTemp -Destination $shaPath

    Write-Host "PACKAGE: $zipPath" -ForegroundColor Green
    Write-Host "SHA256:  $packageHash"
    Write-Host "SOURCE:  $head"
} finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
    if (Test-Path -LiteralPath $zipTemp) { Remove-Item -LiteralPath $zipTemp -Force }
    if (Test-Path -LiteralPath $shaTemp) { Remove-Item -LiteralPath $shaTemp -Force }
}
