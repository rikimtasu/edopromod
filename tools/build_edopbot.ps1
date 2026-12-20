param(
    [string]$OutDir = "sidecars/edopbot",
    [string]$EdopbotRepo = "https://github.com/rikimtasu/edopbot.git",
    [string]$WorkDir = "$env:TEMP\edopbot-build"
)
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$AbsOut = Join-Path $Root $OutDir
New-Item -ItemType Directory -Force -Path $AbsOut | Out-Null

if (-not (Test-Path $WorkDir)) {
    git clone --depth 1 $EdopbotRepo $WorkDir
} else {
    git -C $WorkDir pull --ff-only
}

$CoreDst = Join-Path $WorkDir "third_party\ygopro-core"
if (-not (Test-Path $CoreDst)) {
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $CoreDst) | Out-Null
    Copy-Item -Recurse -Force (Join-Path $Root "subprojects\ocgcore") $CoreDst
}

Push-Location $WorkDir
try {
    go run ./scripts/build_ocgcore.go
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "edopbot.exe") ./cmd/bot
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "indexer.exe") ./cmd/indexer
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "deckopt.exe") ./cmd/deckopt
} finally {
    Pop-Location
}

Write-Host "Built edopbot sidecars in $AbsOut" -ForegroundColor Green
