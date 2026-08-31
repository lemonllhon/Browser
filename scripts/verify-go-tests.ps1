param(
    [Parameter(Mandatory = $true)]
    [string]$Package,

    [Parameter(Mandatory = $true)]
    [string[]]$Names,

    [ValidateRange(1, 100)]
    [int]$Count = 1
)

$ErrorActionPreference = 'Stop'

if ($Names.Count -eq 0) {
    throw 'At least one exact Go test name is required.'
}

$listed = & go test $Package -list '.*'
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

$available = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::Ordinal)
foreach ($line in $listed) {
    $name = $line.Trim()
    if ($name -match '^(Test|Example)[A-Za-z0-9_]+$') {
        [void]$available.Add($name)
    }
}

$missing = @($Names | Where-Object { -not $available.Contains($_) })
if ($missing.Count -gt 0) {
    throw "Missing Go tests in ${Package}: $($missing -join ', ')"
}

$escaped = $Names | ForEach-Object { [System.Text.RegularExpressions.Regex]::Escape($_) }
$pattern = '^(?:' + ($escaped -join '|') + ')$'
& go test $Package -run $pattern "-count=$Count"
exit $LASTEXITCODE
