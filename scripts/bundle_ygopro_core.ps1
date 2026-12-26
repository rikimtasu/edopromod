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
