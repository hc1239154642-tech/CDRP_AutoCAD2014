#requires -Version 5.1
<#
.SYNOPSIS
  Collect read-only evidence for a CDRP R3 AutoCAD 2014 field-test session.
.DESCRIPTION
  Does not launch, attach to, or modify AutoCAD. Does not open/save DWGs.
  Hashes the supplied installer, DWGs, PC3, CTB/STB and font files, and records
  visible acad.exe process identity. AutoCAD system variables and command history
  must still be captured manually from the identified CAD instance.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][string] $InstallerPath,
    [string[]] $DrawingPaths = @(),
    [string[]] $PC3Paths = @(),
    [string[]] $PlotStylePaths = @(),
    [string[]] $FontPaths = @(),
    [int] $AutoCADProcessId = 0,
    [Parameter(Mandatory=$true)][string] $OutputPath
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Get-FileEvidence([string] $Path, [string] $Kind) {
    $resolved = (Resolve-Path -LiteralPath $Path -ErrorAction Stop).Path
    $item = Get-Item -LiteralPath $resolved -ErrorAction Stop
    if ($item.PSIsContainer) { throw "Expected a file, received directory: $Path" }
    $hash = Get-FileHash -LiteralPath $resolved -Algorithm SHA256
    $versionInfo = $item.VersionInfo
    [ordered]@{
        kind = $Kind
        path = $resolved
        bytes = [long]$item.Length
        sha256 = $hash.Hash.ToLowerInvariant()
        last_write_utc = $item.LastWriteTimeUtc.ToString('o')
        file_version = $versionInfo.FileVersion
    }
}

if (-not [Environment]::Is64BitOperatingSystem) { throw 'Field test requires Windows x64.' }
$out = [IO.Path]::GetFullPath($OutputPath)
if (Test-Path -LiteralPath $out) { throw "Evidence output already exists; refusing overwrite: $out" }
$parent = Split-Path -Parent $out
if (-not (Test-Path -LiteralPath $parent -PathType Container)) { throw "Evidence output directory does not exist: $parent" }

$cadProcesses = @(Get-Process -Name acad -ErrorAction SilentlyContinue)
if ($AutoCADProcessId -gt 0) {
    $cadProcesses = @($cadProcesses | Where-Object { $_.Id -eq $AutoCADProcessId })
    if ($cadProcesses.Count -ne 1) { throw "Requested AutoCAD PID $AutoCADProcessId is not uniquely running." }
} elseif ($cadProcesses.Count -gt 1) {
    throw 'Multiple acad.exe instances are running. Supply the exact -AutoCADProcessId; no process will be guessed.'
}
$cadEvidence = @()
foreach ($process in $cadProcesses) {
    $exe = $null
    $version = $null
    try {
        $exe = $process.MainModule.FileName
        $version = (Get-Item -LiteralPath $exe).VersionInfo.FileVersion
    } catch {
        $exe = 'UNREADABLE'
    }
    $processStart = $null
    try { $processStart = $process.StartTime.ToUniversalTime().ToString('o') } catch { $processStart = $null }
    $cadEvidence += [ordered]@{
        pid = $process.Id
        process_name = $process.ProcessName
        executable = $exe
        file_version = $version
        start_time = $processStart
    }
}

$files = @()
$files += Get-FileEvidence $InstallerPath 'INSTALLER'
foreach ($path in $DrawingPaths) { $files += Get-FileEvidence $path 'DWG_COPY' }
foreach ($path in $PC3Paths) { $files += Get-FileEvidence $path 'PC3' }
foreach ($path in $PlotStylePaths) { $files += Get-FileEvidence $path 'CTB_STB' }
foreach ($path in $FontPaths) { $files += Get-FileEvidence $path 'FONT' }

$report = [ordered]@{
    protocol = 'CDRP_R3_FIELD_EVIDENCE_V1'
    captured_utc = [DateTime]::UtcNow.ToString('o')
    host = [ordered]@{
        os = [Environment]::OSVersion.VersionString
        is_64_bit_os = [Environment]::Is64BitOperatingSystem
        powershell = $PSVersionTable.PSVersion.ToString()
        user = [Environment]::UserName
        computer = [Environment]::MachineName
    }
    autocad_processes = $cadEvidence
    files = $files
    manual_evidence_required = @(
        'AutoCAD ACADVER / product year / language / process PID confirmation',
        'INSUNITS, MEASUREMENT, FILEDIA, CMDDIA and BACKGROUNDPLOT',
        'DBMOD before and after L5 measurement',
        'DWG SHA-256 before and after L5 measurement',
        'AutoCAD command history and any error text',
        'XREF Saved Path, Found At and loaded state',
        'PC3, CTB/STB and paper media selected in AutoCAD',
        'PDF page size, plot window, font fidelity and visual approval'
    )
    status = 'EVIDENCE_CAPTURED_NOT_ACCEPTANCE'
}
$json = $report | ConvertTo-Json -Depth 8
$temp = Join-Path $parent ('.cdrp_evidence_' + [Guid]::NewGuid().ToString('N') + '.tmp')
try {
    [IO.File]::WriteAllText($temp, $json, (New-Object System.Text.UTF8Encoding($false)))
    if (Test-Path -LiteralPath $out) { throw "Evidence output appeared during capture; refusing overwrite: $out" }
    [IO.File]::Move($temp, $out)
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force }
}
Write-Host "Evidence captured (not accepted): $out"
