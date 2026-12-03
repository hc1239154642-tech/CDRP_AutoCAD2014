#requires -Version 5.1
<#
.SYNOPSIS
  Run the L5 read-only measurement contract against a disposable DWG copy in AutoCAD 2014 Core Console.
.DESCRIPTION
  The original DWG is never passed to accoreconsole.exe. A byte-identical sibling snapshot is used,
  and the original SHA-256 is verified before and after. This validates only L5 host measurement,
  not M04 alignment, M06 plotting, PC3/CTB or visual correctness.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string] $DwgPath,
    [Parameter(Mandatory = $true)][string] $AccoreConsolePath,
    [string] $LispPath = '',
    [ValidateRange(30, 600)][int] $TimeoutSeconds = 120
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Get-SHA256([string] $Path) {
    return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}
function ConvertTo-LispString([string] $Value) {
    $escaped = $Value.Replace('\', '\\').Replace('"', '\"')
    return '"' + $escaped + '"'
}
function Quote-ProcessArgument([string] $Value) {
    return '"' + $Value.Replace('"', '\"') + '"'
}
function Test-DWGLock([string] $Path) {
    $directory = Split-Path -Parent $Path
    $stem = [IO.Path]::GetFileNameWithoutExtension($Path)
    foreach ($extension in @('.dwl', '.dwl2')) {
        if (Test-Path -LiteralPath (Join-Path $directory ($stem + $extension))) { return $true }
    }
    return $false
}

if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) { throw 'This acceptance script requires Windows.' }
$dwg = (Resolve-Path -LiteralPath $DwgPath).Path
$console = (Resolve-Path -LiteralPath $AccoreConsolePath).Path
if ([IO.Path]::GetFileName($console) -ine 'accoreconsole.exe') { throw 'Select AutoCAD 2014 accoreconsole.exe.' }
if (-not (Test-Path -LiteralPath $dwg -PathType Leaf)) { throw 'DWG file not found.' }
if (Test-DWGLock $dwg) { throw 'DWG is open or has a stale AutoCAD lock file; close AutoCAD and resolve the lock before measuring.' }
if ([Text.Encoding]::Default.CodePage -ne 936) {
    throw "Windows ANSI code page must be 936 (GBK); current code page is $([Text.Encoding]::Default.CodePage). No CAD process started."
}
if ([string]::IsNullOrWhiteSpace($LispPath)) {
    $repoRoot = Split-Path -Parent $PSScriptRoot
    $LispPath = Join-Path $repoRoot 'source\l5_measure.lsp'
}
$lisp = (Resolve-Path -LiteralPath $LispPath).Path
$encoding = [Text.Encoding]::GetEncoding(936)
$token = [Guid]::NewGuid().ToString('N')
$sourceFolder = Split-Path -Parent $dwg
$stem = Join-Path $sourceFolder ('.CDRP_L5_HOST_' + $token)
$snapshot = $stem + '.dwg'
$temp = [IO.Path]::GetTempPath()
$report = Join-Path $temp ('CDRP_L5_HOST_' + $token + '.tsv')
$job = Join-Path $temp ('CDRP_L5_HOST_' + $token + '.lsp')
$scr = Join-Path $temp ('CDRP_L5_HOST_' + $token + '.scr')
$base = $env:LOCALAPPDATA
if ([string]::IsNullOrWhiteSpace($base)) { $base = $temp }
$logs = Join-Path $base ('CDRP2014\host_acceptance\' + $token)
New-Item -ItemType Directory -Force $logs | Out-Null
$stdout = Join-Path $logs 'console.stdout.txt'
$stderr = Join-Path $logs 'console.stderr.txt'
$reportCopy = Join-Path $logs 'l5_measure.tsv'
$summaryPath = Join-Path $logs 'acceptance.json'
$before = Get-SHA256 $dwg
$consoleSha256 = Get-SHA256 $console
$lispSha256 = Get-SHA256 $lisp
$snapshotBefore = ''
$snapshotAfter = ''
$exitCode = $null
$consolePid = $null
$accepted = $false
$counts = @{}
$acadver = ''
$errorText = ''

try {
    [IO.File]::Copy($dwg, $snapshot, $false)
    $snapshotBefore = Get-SHA256 $snapshot
    if ($snapshotBefore -ne $before) { throw 'Disposable snapshot bytes differ from original DWG.' }

    $jobText = '(load ' + (ConvertTo-LispString $lisp) + ')' + [Environment]::NewLine +
        '(cdrp:l5-run "MEASURE" ' + (ConvertTo-LispString $report) + " '() '() '())" + [Environment]::NewLine
    [IO.File]::WriteAllText($job, $jobText, $encoding)
    $scrText = '(load ' + (ConvertTo-LispString $job) + ')' + [Environment]::NewLine + '_.QUIT' + [Environment]::NewLine
    [IO.File]::WriteAllText($scr, $scrText, $encoding)

    $arguments = '/i ' + (Quote-ProcessArgument $snapshot) + ' /s ' + (Quote-ProcessArgument $scr) + ' /readonly'
    $process = Start-Process -FilePath $console -ArgumentList $arguments -PassThru -NoNewWindow -RedirectStandardOutput $stdout -RedirectStandardError $stderr
    $consolePid = $process.Id
    if (-not $process.WaitForExit($TimeoutSeconds * 1000)) {
        Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
        try { $process.WaitForExit(10000) | Out-Null } catch { }
        throw "AutoCAD Core Console timed out after $TimeoutSeconds seconds; disposable snapshot will not be accepted."
    }
    $process.Refresh()
    $exitCode = $process.ExitCode
    if ($exitCode -ne 0) { throw "AutoCAD Core Console exit code: $exitCode" }
    $snapshotAfter = Get-SHA256 $snapshot
    if ($snapshotAfter -ne $snapshotBefore) { throw 'AutoCAD /readonly changed the disposable DWG snapshot.' }
    if (-not (Test-Path -LiteralPath $report -PathType Leaf)) { throw 'L5 report was not generated.' }
    [IO.File]::Copy($report, $reportCopy, $true)

    $lines = [IO.File]::ReadAllLines($report, $encoding)
    if ($lines.Count -lt 4) { throw 'L5 report is too short.' }
    $begin = $lines[0].Split([char]9)
    $result = $lines[$lines.Count - 1].Split([char]9)
    if ($begin.Count -lt 5 -or $begin[0] -ne 'BEGIN' -or $begin[1] -ne 'CDRP_L5_MEASURE_V1' -or $begin[2] -ne 'MEASURE') {
        throw 'L5 report protocol header is invalid.'
    }
    $acadver = $begin[3]
    if (-not $acadver.StartsWith('19.1')) { throw "AutoCAD version is not 2014 (ACADVER=$acadver)." }
    if ($begin[4] -ne [IO.Path]::GetFileName($snapshot)) { throw 'L5 report DWG name does not match the disposable snapshot.' }
    if ($result.Count -lt 2 -or $result[0] -ne 'RESULT' -or $result[1] -ne 'MEASURED') {
        throw 'L5 report did not end with RESULT MEASURED.'
    }
    if ($lines | Where-Object { $_.StartsWith('ERROR' + [char]9) }) {
        throw 'L5 report contains an ERROR record.'
    }
    $countLine = $lines | Where-Object { $_.StartsWith('COUNTS' + [char]9) } | Select-Object -Last 1
    if (-not $countLine) { throw 'L5 COUNTS record missing.' }
    $parts = $countLine.Split([char]9)
    if ($parts.Count -ne 5) { throw 'L5 COUNTS record malformed.' }
    $counts = @{
        BLOCK = [int]$parts[1]
        INSERT = [int]$parts[2]
        TEXT = [int]$parts[3]
        XREF = [int]$parts[4]
    }
    $actualCounts = @{ BLOCK = 0; INSERT = 0; TEXT = 0; XREF = 0 }
    $knownRecords = @('BEGIN', 'UNITS', 'BLOCK', 'INSERT', 'TEXT', 'XREF', 'COUNTS', 'RESULT')
    $unitRecords = 0
    foreach ($line in $lines) {
        $record = $line.Split([char]9)[0]
        if ($record -notin $knownRecords) { throw "Unknown L5 record type: $record" }
        if ($record -eq 'UNITS') { $unitRecords++ }
        if ($actualCounts.ContainsKey($record)) { $actualCounts[$record]++ }
    }
    if ($unitRecords -ne 1) { throw 'L5 UNITS record missing or duplicated.' }
    $unitLine = $lines | Where-Object { $_.StartsWith('UNITS' + [char]9) } | Select-Object -First 1
    $unitParts = $unitLine.Split([char]9)
    $actualUnits = if ($unitParts.Count -gt 1) { $unitParts[1] } else { 'MISSING' }
    if ($unitParts.Count -lt 3 -or $actualUnits -ne '4') {
        throw "L5 smoke test requires INSUNITS=4 (millimetres); actual value: $actualUnits"
    }
    foreach ($key in @('BLOCK', 'INSERT', 'TEXT', 'XREF')) {
        if ($actualCounts[$key] -ne $counts[$key]) { throw "L5 $key record count does not match COUNTS." }
    }
    $after = Get-SHA256 $dwg
    if ($after -ne $before) { throw 'Original DWG SHA-256 changed during L5 host measurement.' }
    if (Test-DWGLock $dwg) { throw 'Original DWG acquired an AutoCAD lock during L5 host measurement.' }
    $accepted = $true
} catch {
    $errorText = $_.Exception.Message
} finally {
    $after = ''
    try { $after = Get-SHA256 $dwg } catch { }
    if ([string]::IsNullOrWhiteSpace($snapshotAfter) -and (Test-Path -LiteralPath $snapshot -PathType Leaf)) {
        try { $snapshotAfter = Get-SHA256 $snapshot } catch { }
    }
    $sourceLockPresent = Test-DWGLock $dwg
    $summary = [ordered]@{
        protocol = 'CDRP_L5_HOST_ACCEPTANCE_V1'
        accepted = $accepted -and ($after -eq $before) -and ($snapshotAfter -eq $snapshotBefore) -and (-not $sourceLockPresent)
        source_lock_present = $sourceLockPresent
        source_dwg = $dwg
        source_sha256_before = $before
        source_sha256_after = $after
        original_bytes_unchanged = ($after -eq $before)
        snapshot_sha256_before = $snapshotBefore
        snapshot_sha256_after = $snapshotAfter
        snapshot_bytes_unchanged = ($snapshotAfter -eq $snapshotBefore)
        autocad_core_console = $console
        autocad_core_console_sha256 = $consoleSha256
        l5_lisp_sha256 = $lispSha256
        console_pid = $consolePid
        timeout_seconds = $TimeoutSeconds
        acadver = $acadver
        process_exit_code = $exitCode
        counts = $counts
        report_file = $reportCopy
        console_stdout = $stdout
        console_stderr = $stderr
        error = $errorText
        m04_write_allowed = $false
        m06_print_allowed = $false
        visual_approval = $false
    }
    $summary | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $summaryPath -Encoding UTF8
    foreach ($path in @($snapshot, ($stem + '.dwl'), ($stem + '.dwl2'), ($stem + '.bak'), $report, $job, $scr)) {
        if ($path -and (Test-Path -LiteralPath $path -PathType Leaf)) { Remove-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue }
    }
}
if (-not $accepted) {
    Write-Host "L5 HOST ACCEPTANCE FAILED: $errorText" -ForegroundColor Red
    Write-Host "Evidence: $summaryPath"
    exit 1
}
Write-Host 'L5 HOST ACCEPTANCE PASS — original DWG bytes unchanged; M04 write and M06 print remain disabled.' -ForegroundColor Green
Write-Host "Evidence: $summaryPath"
