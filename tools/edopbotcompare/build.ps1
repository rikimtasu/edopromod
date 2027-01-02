param(
    [Parameter(Mandatory)][string]$BotRoot,
    [Parameter(Mandatory)][string]$ReferenceSearch,
    [string]$Out = 'build/compare-edopbot.exe'
)

# Build against the same YGOPro adapter, state tracker and dependencies. Only
# the reference search package comes from the older source snapshot.
$ErrorActionPreference = 'Stop'
$bot = (Resolve-Path -LiteralPath $BotRoot).Path
$reference = (Resolve-Path -LiteralPath $ReferenceSearch).Path
$dest = [IO.Path]::GetFullPath($Out)
$work = Join-Path ([IO.Path]::GetTempPath()) ('edopbot-compare-' + [guid]::NewGuid())
$oldCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    $null = New-Item -ItemType Directory -Force -Path (Split-Path -Parent $dest)
    $null = New-Item -ItemType Directory -Force -Path "$work/reference"
    Get-ChildItem -LiteralPath $reference -Filter '*.go' -File |
        Where-Object Name -NotLike '*_test.go' | Copy-Item -Destination "$work/reference"
    Copy-Item -LiteralPath "$PSScriptRoot/main.go" -Destination $work
    Copy-Item -LiteralPath "$bot/go.mod","$bot/go.sum" -Destination $work
    & go -C $work mod edit '-module=edopbot/compare' '-require=edopbot@v0.0.0' "-replace=edopbot=$bot"
    if ($LASTEXITCODE) { throw 'Failed to configure the comparison module' }
    & go -C $work build -trimpath -ldflags '-s -w' -o $dest .
    if ($LASTEXITCODE) { throw 'Build failed. Both search revisions must support the same engine API.' }
    Write-Host "Built $dest"
} finally {
    $env:CGO_ENABLED = $oldCgo
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
