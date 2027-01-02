param(
    [string]$OutDir = "runtime/sidecars/edopbot",
    [string]$ConfigDir = "runtime/config",
    [string]$EdopbotRepo = "https://github.com/rikimtasu/edopbot.git",
    [string]$ReleaseAPI = "https://api.github.com/repos/rikimtasu/edopbot/releases/latest",
    [switch]$FromSource,
    [string]$WorkDir = "$env:TEMP\edopbot-build",
    [string]$LocalBotRoot
)
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$AbsOut = if ([IO.Path]::IsPathRooted($OutDir)) { $OutDir } else { Join-Path $Root $OutDir }

# Replace just the duel bot in an existing development runtime. Keep the
# checked-out source (including local edits), indexer and deck data intact.
if ($LocalBotRoot) {
    if ($FromSource) { throw 'Choose either -LocalBotRoot or -FromSource.' }
    if (!(Test-Path -LiteralPath (Join-Path $AbsOut 'edopbot.exe') -PathType Leaf)) {
        throw 'Use -OutDir to point at an existing EDOPBot sidecar installation.'
    }
    $bot = (Resolve-Path -LiteralPath $LocalBotRoot).Path
    $ver = git -C $bot describe --tags --always
    if ($LASTEXITCODE -or !$ver) { throw 'Expected an EDOPBot Git checkout.' }
    $oldCgo = $env:CGO_ENABLED
    try {
        $env:CGO_ENABLED = '0'
        & go -C $bot build -trimpath -ldflags '-s -w' -o (Join-Path $AbsOut 'edopbot.exe') ./cmd/bot
        if ($LASTEXITCODE) { throw 'EDOPBot build failed.' }
    } finally {
        $env:CGO_ENABLED = $oldCgo
    }
    # Do not attribute the local executable to the downloaded ZIP or its digest.
    $meta = [ordered]@{
        version    = $ver.Trim() + '+local'
        repo       = 'https://github.com/rikimtasu/edopbot'
        updated_at = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    } | ConvertTo-Json
    [IO.File]::WriteAllText((Join-Path $AbsOut 'version.json'), $meta + "`n")
    Write-Host "Built local EDOPBot in $AbsOut"
    return
}
$AbsCfg = Join-Path $Root $ConfigDir
New-Item -ItemType Directory -Force -Path $AbsOut | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $AbsOut "data") | Out-Null

if (-not $FromSource) {
    $headers = @{ "Accept" = "application/vnd.github+json"; "User-Agent" = "EDOProMod-BotUpdater/1.0" }
    $rel = Invoke-RestMethod -Uri $ReleaseAPI -Headers $headers
    $tag = $rel.tag_name
    $asset = $rel.assets | Where-Object { $_.name -match 'windows.*amd64.*\.zip$' } | Select-Object -First 1
    if (-not $asset) {
        throw "No windows-amd64 zip asset found in EDOPBot release $tag"
    }

    $tmpZip = Join-Path $env:TEMP $asset.name
    Write-Host "Downloading EDOPBot $tag ($($asset.name))..." -ForegroundColor Cyan
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $tmpZip -Headers @{ "User-Agent" = "EDOProMod-BotUpdater/1.0" }

    $actualSha = (Get-FileHash -Path $tmpZip -Algorithm SHA256).Hash.ToLowerInvariant()
    $expectedSha = ""
    if ($asset.digest -and $asset.digest -match '^sha256:([0-9a-fA-F]{64})$') {
        $expectedSha = $Matches[1].ToLowerInvariant()
    } else {
        $shaAsset = $rel.assets | Where-Object { $_.name -eq ($asset.name + ".sha256") } | Select-Object -First 1
        if ($shaAsset) {
            $shaText = (Invoke-RestMethod -Uri $shaAsset.browser_download_url -Headers @{ "User-Agent" = "EDOProMod-BotUpdater/1.0" }).Trim()
            $expectedSha = ($shaText -split '\s+')[0].ToLowerInvariant()
        }
    }
    if ($expectedSha -and ($actualSha -ne $expectedSha)) {
        Remove-Item -Force $tmpZip -ErrorAction SilentlyContinue
        throw "SHA-256 mismatch for $($asset.name): got $actualSha expected $expectedSha"
    }

    $stageDir = Join-Path $env:TEMP ("edopbot-extract-" + [guid]::NewGuid().ToString("N"))
    Expand-Archive -Path $tmpZip -DestinationPath $stageDir -Force
    try {
        foreach ($bin in @("edopbot.exe", "deckopt.exe", "indexer.exe")) {
            $src = Get-ChildItem -Path $stageDir -Recurse -Filter $bin | Select-Object -First 1
            if ($src) {
                Copy-Item -Force $src.FullName (Join-Path $AbsOut $bin)
            }
        }
        $dataFiles = Get-ChildItem -Path $stageDir -Recurse -Filter "*.json" | Where-Object { $_.Directory.Name -eq "data" }
        foreach ($df in $dataFiles) {
            Copy-Item -Force $df.FullName (Join-Path (Join-Path $AbsOut "data") $df.Name)
            if (Test-Path $AbsCfg) {
                Copy-Item -Force $df.FullName (Join-Path $AbsCfg $df.Name)
            }
        }
    } finally {
        Remove-Item -Recurse -Force $stageDir -ErrorAction SilentlyContinue
        Remove-Item -Force $tmpZip -ErrorAction SilentlyContinue
    }

    $meta = [ordered]@{
        version      = $tag
        repo         = "https://github.com/rikimtasu/edopbot"
        published_at = $rel.published_at
        asset_name   = $asset.name
        sha256       = $actualSha
        updated_at   = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    } | ConvertTo-Json -Depth 3
    Set-Content -Path (Join-Path $AbsOut "version.json") -Value ($meta + "`n") -Encoding UTF8

    Write-Host "Installed EDOPBot $tag sidecars into $AbsOut" -ForegroundColor Green
    exit 0
}

if (-not (Test-Path $WorkDir)) {
    git clone --depth 1 $EdopbotRepo $WorkDir
} else {
    git -C $WorkDir pull --ff-only
}

$CoreDst = Join-Path $WorkDir "third_party\ygopro-core"
if (-not (Test-Path $CoreDst)) {
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $CoreDst) | Out-Null
    Copy-Item -Recurse -Force (Join-Path $Root "subprojects\ygopro-core") $CoreDst
}

Push-Location $WorkDir
try {
    go run ./scripts/build_ocgcore.go
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "edopbot.exe") ./cmd/bot
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "indexer.exe") ./cmd/indexer
    go build -trimpath -ldflags="-s -w" -o (Join-Path $AbsOut "deckopt.exe") ./cmd/deckopt
    foreach ($df in (Get-ChildItem -Path "data" -Filter "*.json" -ErrorAction SilentlyContinue)) {
        Copy-Item -Force $df.FullName (Join-Path (Join-Path $AbsOut "data") $df.Name)
        if (Test-Path $AbsCfg) {
            Copy-Item -Force $df.FullName (Join-Path $AbsCfg $df.Name)
        }
    }
    $ver = (git describe --tags --always 2>$null)
    if (-not $ver) { $ver = "source" }
    $meta = [ordered]@{
        version    = $ver.Trim()
        repo       = "https://github.com/rikimtasu/edopbot"
        updated_at = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    } | ConvertTo-Json -Depth 3
    Set-Content -Path (Join-Path $AbsOut "version.json") -Value ($meta + "`n") -Encoding UTF8
} finally {
    Pop-Location
}

Write-Host "Built edopbot sidecars in $AbsOut" -ForegroundColor Green
