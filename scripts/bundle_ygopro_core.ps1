param(
    [string]$GameRoot = (Join-Path $PSScriptRoot '..\build\gframe'),
    [switch]$Offline
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$out = Join-Path $root 'build\fluorohydride'
if (!$Offline) {
    git -C $root submodule update --init --depth 1 -- subprojects/ygopro-core subprojects/ygopro-scripts subprojects/ygopro-room
    if ($LASTEXITCODE) { throw 'Could not check out the pinned YGOPro sources.' }
}
cmake -S (Join-Path $PSScriptRoot 'fluorohydride') -B $out -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_CXX_COMPILER=g++
if ($LASTEXITCODE) { throw 'YGOPro configuration failed.' }
cmake --build $out --parallel 4
if ($LASTEXITCODE) { throw 'YGOPro build failed.' }
cmake --install $out --prefix (Join-Path $GameRoot 'profiles\ygopro')
if ($LASTEXITCODE) { throw 'Could not install the YGOPro profile.' }
$profile = Join-Path $GameRoot 'profiles\ygopro'
foreach ($part in @(
    @{ Source = 'ygopro-core'; Target = 'core.revision' },
    @{ Source = 'ygopro-scripts'; Target = 'script\.revision' }
)) {
    $rev = (& git -C (Join-Path $root "subprojects\$($part.Source)") rev-parse HEAD).Trim()
    if ($LASTEXITCODE -or $rev -notmatch '^[0-9a-f]{40}$') {
        throw "Could not read the pinned revision of $($part.Source)."
    }
    $dest = Join-Path $profile $part.Target
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $dest) | Out-Null
    [IO.File]::WriteAllText($dest, $rev)
}

# Bundle the Fluorohydride English cards.cdb and strings.conf into profiles/ygopro/
# so clean installs and offline launches match ygopro-core/ygopro-scripts immediately.
$bootstrapPath = Join-Path $root 'mygo-client\internal\data\bootstrap.go'
$enCdbUrl = ''
$enStrUrl = ''
if (Test-Path $bootstrapPath) {
    $m = [regex]::Match((Get-Content -Raw $bootstrapPath), 'jaURL\s*:=\s*"([^"]+)"')
    if ($m.Success) {
        $enCdbUrl = $m.Groups[1].Value.Replace('ja-JP', 'en-US')
        $enStrUrl = $enCdbUrl.Replace('cards.cdb', 'strings.conf')
    }
}
$dbAssets = @(
    @{
        Name     = 'cards.cdb'
        Url      = $enCdbUrl
        LocalSrc = Join-Path $root 'build\gframe\config\languages\ja\locales\en-US\cards.cdb'
        Target   = Join-Path $profile 'cards.cdb'
    },
    @{
        Name     = 'strings.conf'
        Url      = $enStrUrl
        LocalSrc = Join-Path $root 'build\gframe\config\languages\ja\locales\en-US\strings.conf'
        Target   = Join-Path $profile 'config\strings.conf'
    }
)
foreach ($asset in $dbAssets) {
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $asset.Target) | Out-Null
    $bundled = $false
    if (!$Offline -and $asset.Url) {
        $tmp = "$($asset.Target).tmp"
        try {
            Invoke-WebRequest -Uri $asset.Url -OutFile $tmp -UseBasicParsing -TimeoutSec 60
            if ((Test-Path $tmp) -and (Get-Item $tmp).Length -gt 0) {
                Move-Item -Force $tmp $asset.Target
                $bundled = $true
            }
        } catch {
            if (Test-Path $tmp) { Remove-Item -Force $tmp -ErrorAction SilentlyContinue }
            Write-Warning "Failed to download $($asset.Name): $_"
        }
    }
    if (!$bundled) {
        if (Test-Path $asset.LocalSrc) {
            Copy-Item -Force $asset.LocalSrc $asset.Target
            $bundled = $true
        } else {
            throw "Could not bundle $($asset.Name): download failed/skipped and local fallback $($asset.LocalSrc) was not found."
        }
    }
}
