$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$verifier = Join-Path $PSScriptRoot 'verify-go-tests.ps1'

Push-Location $root
try {
    & pwsh -NoProfile -File $verifier -Package './shared/rpa' -Names 'TestContractTypesAndAssets' -Count 1
    if ($LASTEXITCODE -ne 0) {
        throw 'Verifier rejected an existing exact test name.'
    }

    & pwsh -NoProfile -File $verifier -Package './shared/rpa' -Names 'TestDoesNotExist' 2>$null
    if ($LASTEXITCODE -eq 0) {
        throw 'Verifier accepted a missing test name.'
    }
} finally {
    Pop-Location
}
