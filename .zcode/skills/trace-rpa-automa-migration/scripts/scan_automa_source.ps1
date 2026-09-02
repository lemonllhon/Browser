param(
    [string]$AutomaRoot = "temp/automa"
)

$ErrorActionPreference = "Stop"

$root = (Resolve-Path -LiteralPath $AutomaRoot).Path
$packagePath = Join-Path $root "package.json"
$sharedPath = Join-Path $root "src/utils/shared.js"

if (-not (Test-Path -LiteralPath $packagePath)) {
    throw "Automa package.json not found: $packagePath"
}
if (-not (Test-Path -LiteralPath $sharedPath)) {
    throw "Automa task registry not found: $sharedPath"
}

function Normalize-Key([string]$Value) {
    return ($Value -replace "[^A-Za-z0-9]", "").ToLowerInvariant()
}

function Relative-Path([string]$Path) {
    $fullPath = (Get-Item -LiteralPath $Path).FullName
    $relative = $fullPath.Substring($root.Length) -replace "^[\\/]+", ""
    return $relative.Replace("\", "/")
}

function Match-Field([string]$Segment, [string]$Field, [string]$Pattern) {
    $match = [regex]::Match($Segment, "(?m)^\s{4}${Field}:\s*$Pattern")
    if ($match.Success) { return $match.Groups[1].Value }
    return $null
}

$package = Get-Content -Raw -Encoding UTF8 $packagePath | ConvertFrom-Json
$head = $null
try {
    $head = (& git -C $root rev-parse HEAD 2>$null).Trim()
} catch {
    $head = $null
}

$editFiles = @(Get-ChildItem -LiteralPath (Join-Path $root "src/components/newtab/workflow/edit") -Filter "Edit*.vue" -File)
$workflowHandlerFiles = @(Get-ChildItem -LiteralPath (Join-Path $root "src/workflowEngine/blocksHandler") -Filter "handler*.js" -File)
$contentHandlerFiles = @(Get-ChildItem -LiteralPath (Join-Path $root "src/content/blocksHandler") -Filter "handler*.js" -File)

$editByName = @{}
foreach ($file in $editFiles) { $editByName[$file.BaseName] = Relative-Path $file.FullName }

$workflowByKey = @{}
foreach ($file in $workflowHandlerFiles) {
    $key = Normalize-Key ($file.BaseName -replace "^handler", "")
    if (-not $workflowByKey.ContainsKey($key)) { $workflowByKey[$key] = @() }
    $workflowByKey[$key] += Relative-Path $file.FullName
}

$contentByKey = @{}
foreach ($file in $contentHandlerFiles) {
    $key = Normalize-Key ($file.BaseName -replace "^handler", "")
    if (-not $contentByKey.ContainsKey($key)) { $contentByKey[$key] = @() }
    $contentByKey[$key] += Relative-Path $file.FullName
}

$shared = Get-Content -Raw -Encoding UTF8 $sharedPath
$tasksMatch = [regex]::Match($shared, "(?ms)^export const tasks = \{\r?\n(?<body>.*?)^\};\r?\n\r?\nexport")
if (-not $tasksMatch.Success) {
    throw "Unable to isolate the tasks registry in $sharedPath"
}

$body = $tasksMatch.Groups["body"].Value
$entryPattern = [regex]::new("(?m)^  (?:(?:'(?<quoted>[^']+)')|(?<bare>[A-Za-z][A-Za-z0-9-]*)): \{\r?$")
$entries = @($entryPattern.Matches($body))
$tasks = @()

for ($index = 0; $index -lt $entries.Count; $index += 1) {
    $entry = $entries[$index]
    $id = if ($entry.Groups["quoted"].Success) { $entry.Groups["quoted"].Value } else { $entry.Groups["bare"].Value }
    $end = if ($index + 1 -lt $entries.Count) { $entries[$index + 1].Index } else { $body.Length }
    $segment = $body.Substring($entry.Index, $end - $entry.Index)
    $editComponent = Match-Field $segment "editComponent" "'([^']+)'"
    $key = Normalize-Key $id
    $workflowHandlers = [string[]]@()
    $contentHandlers = [string[]]@()
    if ($workflowByKey.ContainsKey($key)) { $workflowHandlers = [string[]]$workflowByKey[$key] }
    if ($contentByKey.ContainsKey($key)) { $contentHandlers = [string[]]$contentByKey[$key] }

    $tasks += [pscustomobject]@{
        id = $id
        name = Match-Field $segment "name" "'([^']*)'"
        category = Match-Field $segment "category" "'([^']*)'"
        editComponent = $editComponent
        editPath = if ($editComponent -and $editByName.ContainsKey($editComponent)) { $editByName[$editComponent] } else { $null }
        inputs = Match-Field $segment "inputs" "([0-9]+)"
        outputs = Match-Field $segment "outputs" "([0-9]+)"
        workflowHandlers = [object[]]$workflowHandlers
        contentHandlers = [object[]]$contentHandlers
    }
}

[pscustomobject]@{
    repository = $package.repository.url
    version = $package.version
    commit = $head
    root = $root
    counts = [pscustomobject]@{
        tasks = $tasks.Count
        editComponents = $editFiles.Count
        workflowHandlers = $workflowHandlerFiles.Count
        contentHandlers = $contentHandlerFiles.Count
    }
    tasks = $tasks
} | ConvertTo-Json -Depth 8
