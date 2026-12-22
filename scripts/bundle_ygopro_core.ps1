$ErrorActionPreference = "Stop"

$RepoRoot   = "D:\Documents\edopromod"
$GameRoot   = "D:\Video_Game\Stand Alone Games\EDOProMod"
$StageRoot  = Join-Path $RepoRoot "build\release-v0.1.8\EDOProMod-v0.1.8-windows-x64"
$ZipPath    = Join-Path $RepoRoot "build\release-v0.1.8\EDOProMod-v0.1.8-windows-x64.zip"
$ShaPath    = Join-Path $RepoRoot "build\release-v0.1.8\SHA256SUMS.txt"
$RefRoot    = Join-Path $RepoRoot "build\reference-ygopro"
$CoreSrc    = Join-Path $RefRoot "ocgcore"
$ScriptSrc  = Join-Path $RefRoot "script"
$LuaSrc     = "D:\Documents\edopbot\third_party\ygopro-core\lua\src"
$ObjDir     = Join-Path $RepoRoot "build\ygopro-core-obj"
$OutDll     = Join-Path $RepoRoot "build\ocgcore_ygopro64.dll"

# 1. Locate 64-bit MinGW g++
$gpp = $null
foreach ($cand in @(
    (Get-Command "g++" -ErrorAction SilentlyContinue | ForEach-Object { $_.Source }),
    "C:\msys64\ucrt64\bin\g++.exe",
    "C:\msys64\mingw64\bin\g++.exe",
    "C:\mingw64\bin\g++.exe"
)) {
    if ($cand -and (Test-Path $cand)) { $gpp = $cand; break }
}
if (-not $gpp) {
    throw "MinGW-w64 g++.exe not found in PATH or C:\msys64\{ucrt64,mingw64}\bin."
}
$gppDir = Split-Path $gpp -Parent
$env:PATH = "$gppDir;$env:PATH"
Write-Host "[1/5] Using compiler: $gpp"

# 2. Fetch Fluorohydride ygopro-core and ygopro-scripts
if (-not (Test-Path (Join-Path $CoreSrc "ocgapi.cpp"))) {
    if (Test-Path $CoreSrc) { Remove-Item -Recurse -Force $CoreSrc }
    Write-Host "[2/5] Cloning Fluorohydride/ygopro-core..."
    git clone --depth 1 https://github.com/Fluorohydride/ygopro-core.git $CoreSrc
}
if (-not (Test-Path (Join-Path $ScriptSrc "constant.lua"))) {
    if (Test-Path $ScriptSrc) { Remove-Item -Recurse -Force $ScriptSrc }
    Write-Host "[2/5] Cloning Fluorohydride/ygopro-scripts..."
    git clone --depth 1 https://github.com/Fluorohydride/ygopro-scripts.git $ScriptSrc
}
if (-not (Test-Path (Join-Path $LuaSrc "lua.h"))) {
    throw "Lua 5.4 sources not found at $LuaSrc"
}

# 3. Compile Lua 5.4 (as C++) and Fluorohydride ocgcore -> ocgcore_ygopro64.dll
if (Test-Path $ObjDir) { Remove-Item -Recurse -Force $ObjDir }
New-Item -ItemType Directory -Force -Path $ObjDir | Out-Null

$objs = New-Object System.Collections.Generic.List[string]
Write-Host "[3/5] Compiling Lua 5.4 (C++ mode)..."
Get-ChildItem $LuaSrc -Filter "*.c" | Where-Object { $_.Name -notin @("lua.c", "luac.c", "onelua.c") } | ForEach-Object {
    $obj = Join-Path $ObjDir ($_.BaseName + ".o")
    & $gpp -x c++ -std=c++17 -O2 -DNDEBUG -DLUA_COMPAT_5_3 -I$LuaSrc -c $_.FullName -o $obj
    if ($LASTEXITCODE -ne 0) { throw "Failed compiling $($_.Name)" }
    $objs.Add($obj)
}

Write-Host "[3/5] Compiling Fluorohydride ygopro-core..."
Get-ChildItem $CoreSrc -Filter "*.cpp" | ForEach-Object {
    $obj = Join-Path $ObjDir ($_.BaseName + ".o")
    & $gpp -std=c++17 -O2 -DNDEBUG -I$LuaSrc -I$CoreSrc -c $_.FullName -o $obj
    if ($LASTEXITCODE -ne 0) { throw "Failed compiling $($_.Name)" }
    $objs.Add($obj)
}

$defPath = Join-Path $ObjDir "ocgcore_ygopro64.def"
@"
EXPORTS
    set_script_reader
    set_card_reader
    set_message_handler
    create_duel
    create_duel_v2
    start_duel
    end_duel
    set_player_info
    get_log_message
    get_message
    process
    new_card
    query_field_card
    set_responsei
    set_responseb
    preload_script
"@ | Set-Content -Encoding ASCII $defPath

Write-Host "[3/5] Linking $OutDll..."
& $gpp -shared -O2 -o $OutDll $objs.ToArray() $defPath -static -static-libgcc -static-libstdc++ "-Wl,-Bstatic" -lwinpthread "-Wl,-Bdynamic"
if ($LASTEXITCODE -ne 0) { throw "Failed linking $OutDll" }

# 4. Bundle into live EDOProMod install and v0.1.8 staging folder
Write-Host "[4/5] Bundling profiles/ygopro/ into live install and v0.1.8 staging..."
foreach ($destBase in @($GameRoot, $StageRoot)) {
    $profDir = Join-Path $destBase "profiles\ygopro"
    $scrDir  = Join-Path $profDir "script"
    New-Item -ItemType Directory -Force -Path $scrDir | Out-Null
    Copy-Item -Force $OutDll (Join-Path $profDir "ocgcore_ygopro64.dll")
    Copy-Item -Force (Join-Path $ScriptSrc "*.lua") $scrDir
}

# 5. Repackage EDOProMod-v0.1.8-windows-x64.zip and regenerate SHA256SUMS.txt
Write-Host "[5/5] Repackaging $ZipPath..."
if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($StageRoot, $ZipPath, [System.IO.Compression.CompressionLevel]::Optimal, $true)
$hash = (Get-FileHash -Algorithm SHA256 $ZipPath).Hash.ToLower()
"$hash  EDOProMod-v0.1.8-windows-x64.zip" | Set-Content -Encoding ASCII $ShaPath
Write-Host "Done! Bundled Fluorohydride (YGOPro) core + scripts."
Write-Host "SHA256: $hash"
