[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$OutputDirectory,
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $true)][ValidateSet('amd64', 'arm64')][string]$Architecture
)

$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$') {
    throw "Invalid release version: $Version"
}
$resolvedOutputDirectory = (Resolve-Path -LiteralPath $OutputDirectory).Path
$portableSuffix = if ($Architecture -eq 'amd64') { 'win-x64' } else { 'win-arm64' }
$packageNames = @(
    "TraceBrowser-Setup-$Version-$portableSuffix.exe",
    "TraceBrowser-Portable-$Version-$portableSuffix.zip",
    "TraceBrowser-SelfUpdate-$Version-windows-$Architecture.zip"
)
$lines = foreach ($packageName in $packageNames) {
    $packagePath = Join-Path $resolvedOutputDirectory $packageName
    $package = Get-Item -LiteralPath $packagePath -ErrorAction Stop
    if ($package.PSIsContainer -or $package.Length -le 0) {
        throw "Update package is empty or invalid: $packagePath"
    }
    $checksum = (Get-FileHash -Algorithm SHA256 -LiteralPath $packagePath).Hash.ToLowerInvariant()
    "$checksum  $packageName"
}
$checksumPath = Join-Path $resolvedOutputDirectory "TraceBrowser-$Version-windows-$Architecture.sha256.txt"
[System.IO.File]::WriteAllText($checksumPath, ($lines -join "`n") + "`n", [System.Text.UTF8Encoding]::new($false))
Write-Output $checksumPath
