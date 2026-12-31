param(
    [int]$ThinkMs = 400,
    [int]$Rounds = 1,
    [ValidateSet("vs_builtin", "cpu_vs_cpu")]
    [string]$Mode = "vs_builtin",
    [string]$Archetypes = "Blue-Eyes,Sky Striker,Maliss,Labrynth",
    [string]$CandidateDeck = "",
    [string]$OpponentDecks = "",
    [switch]$SaveTraces,
    [string]$OutDir = ""
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
$ClientDir = Join-Path $RepoRoot "mygo-client"

if (-not $OutDir) {
    $stamp = Get-Date -Format "yyyyMMdd-HHmmss"
    $OutDir = Join-Path $RepoRoot "research\benchmarks\solo-${ThinkMs}ms-$stamp"
}
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$OutDir = (Resolve-Path -LiteralPath $OutDir).Path
$ReportPath = Join-Path $OutDir "report.json"

$env:EDOPROMOD_BENCH_SOLO_400MS = "1"
$env:EDOPROMOD_BENCH_THINK_MS = "$ThinkMs"
$env:EDOPROMOD_BENCH_ROUNDS = "$Rounds"
$env:EDOPROMOD_BENCH_MODE = $Mode
$env:EDOPROMOD_BENCH_ARCHETYPES = $Archetypes
$env:EDOPROMOD_BENCH_OUT = $ReportPath
if ($CandidateDeck) {
    $env:EDOPROMOD_BENCH_DECK = (Resolve-Path -LiteralPath $CandidateDeck).Path
} else {
    Remove-Item Env:EDOPROMOD_BENCH_DECK -ErrorAction SilentlyContinue
}
if ($OpponentDecks) {
    if (-not $CandidateDeck) { throw 'OpponentDecks requires CandidateDeck' }
    $entries = foreach ($entry in $OpponentDecks.Split([IO.Path]::PathSeparator)) {
        $parts = $entry -split '=', 2
        $path = (Resolve-Path -LiteralPath $parts[-1].Trim()).Path
        if ($parts.Count -eq 2) { "$($parts[0])=$path" } else { $path }
    }
    $env:EDOPROMOD_BENCH_OPPONENT_DECKS = $entries -join [IO.Path]::PathSeparator
} else {
    Remove-Item Env:EDOPROMOD_BENCH_OPPONENT_DECKS -ErrorAction SilentlyContinue
}
if ($SaveTraces) {
    $env:EDOPROMOD_BENCH_TRACE_DIR = Join-Path $OutDir "traces"
} else {
    Remove-Item Env:EDOPROMOD_BENCH_TRACE_DIR -ErrorAction SilentlyContinue
}

if ($OpponentDecks) {
    Write-Host "Running live EDOProMod opponent-pool benchmark (${ThinkMs}ms, mode=$Mode, rounds=$Rounds, candidate=$CandidateDeck, opponents=$OpponentDecks)..."
} else {
    Write-Host "Running live EDOProMod Solo benchmark (${ThinkMs}ms, mode=$Mode, rounds=$Rounds, archetypes=$Archetypes)..."
}
Push-Location $ClientDir
try {
    & go test -v -timeout 20m ./internal/duel -run TestSoloBot400msBenchmark -count=1
    $exitCode = $LASTEXITCODE
} finally {
    Pop-Location
}

if (Test-Path $ReportPath) {
    $r = Get-Content -Raw $ReportPath | ConvertFrom-Json
    Write-Host ""
    Write-Host "=== EDOProMod Live Solo Benchmark Summary ==="
    Write-Host ("EDOPBot: {0} | Core: {1} | Think: {2}ms | Mode: {3}" -f $r.bot_version, $r.core, $r.think_ms, $r.mode)
    Write-Host ("Completed: {0}/{1} | Bot Wins: {2}/{3} (1st: {4}/{5}, 2nd: {6}/{7})" -f `
        $r.completed, $r.total_duels, $r.bot_wins, $r.total_duels, `
        $r.bot_first_wins, $r.bot_first_games, $r.bot_second_wins, $r.bot_second_games)
    Write-Host ("Latency (ms): p50={0:N1}  p95={1:N1}  max={2:N1}  mean={3:N1} (n={4})" -f `
        $r.all_latency.p50_ms, $r.all_latency.p95_ms, $r.all_latency.max_ms, $r.all_latency.mean_ms, $r.all_latency.count)
    Write-Host ("Health: retries={0}  timeouts={1}  battle_guard_overrides={2}" -f `
        $r.total_retries, $r.total_timeouts, $r.total_battle_overrides)
    foreach ($row in $r.by_opponent) {
        Write-Host ("Candidate vs {0}: {1}/{2} wins, {3} draws, {4} incomplete" -f $row.opponent, $row.wins, $row.games, $row.draws, $row.incomplete)
    }
    Write-Host ("Report saved: {0}" -f $ReportPath)
}

exit $exitCode
