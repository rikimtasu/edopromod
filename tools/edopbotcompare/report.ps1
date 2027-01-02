param(
    [Parameter(Mandatory)][string[]]$Files,
    [int]$ExpectedPairs = 0,
    [int]$ExpectedMatchups = 0,
    # Optionally break out these decks against the rest of the roster.
    [string[]]$FocusDecks = @()
)

# Pair-level uncertainty: the two games on one deal are correlated.
$ErrorActionPreference = 'Stop'
$seeds = @{}
$byDeck = @{}
$againstRest = @{}
$matchups = @{}
$incomplete = $wins = $draws = $losses = $first = $second = 0
$ahead = $split = $behind = 0
$total = $squares = 0.0
$simulations = @(0L, 0L)
foreach ($pattern in $Files) {
    foreach ($file in Get-ChildItem -File -Path $pattern) {
        foreach ($line in [IO.File]::ReadLines($file.FullName)) {
            if (!$line.Trim()) { continue }
            $r = ConvertFrom-Json -InputObject $line
            if ($null -eq $r.seed -or $r.decks.Count -ne 2 -or $r.outcomes.Count -ne 2) {
                throw "Invalid paired result in $file"
            }
            $key = [string]$r.seed
            if ($seeds.ContainsKey($key)) { throw "Duplicate deal $key" }
            $seeds[$key] = $true
            if ($r.error) {
                $incomplete++
                Write-Warning "Excluded deal ${key}: $($r.error)"
                continue
            }
            $match = $r.decks -join ' vs '
            $matchups[$match]++
            $focus = @($r.decks | Where-Object { $_ -in $FocusDecks })
            foreach ($i in 0,1) {
                $deck = $r.decks[$i]
                if (!$byDeck.ContainsKey($deck)) {
                    $byDeck[$deck] = [pscustomobject]@{ Deck=$deck; Games=0; NewWins=0; PriorWins=0 }
                }
                $entry = $byDeck[$deck]
                $entry.Games++
                switch ($r.outcomes[$i]) {
                    1 { $wins++; $entry.NewWins++; if ($i -eq 0) { $first++ } else { $second++ } }
                    0 { $draws++ }
                    -1 { $losses++ }
                    default { throw "Invalid outcome for deal $key" }
                }
                # This deck was played by the prior bot in the OTHER game.
                if ($r.outcomes[1-$i] -eq -1) { $entry.PriorWins++ }
                if ($focus.Count -eq 1 -and $focus[0] -eq $deck) {
                    if (!$againstRest.ContainsKey($deck)) {
                        $againstRest[$deck] = [pscustomobject]@{ Deck=$deck; Deals=0; NewWins=0; PriorWins=0 }
                    }
                    $againstRest[$deck].Deals++
                    if ($r.outcomes[$i] -eq 1) { $againstRest[$deck].NewWins++ }
                    if ($r.outcomes[1-$i] -eq -1) { $againstRest[$deck].PriorWins++ }
                }
                if ($r.simulations) { $simulations[$i] += $r.simulations[$i] }
            }
            $points = (2 + $r.outcomes[0] + $r.outcomes[1]) / 4.0
            $total += $points
            $squares += $points * $points
            if ($points -gt 0.5) { $ahead++ } elseif ($points -lt 0.5) { $behind++ } else { $split++ }
        }
    }
}
if ($ExpectedPairs -and $seeds.Count -ne $ExpectedPairs) {
    throw "Expected $ExpectedPairs scheduled pairs, found $($seeds.Count)"
}
$n = $seeds.Count - $incomplete
if (!$n) { throw 'No complete pairs' }
if ($ExpectedMatchups -and ($matchups.Count -ne $ExpectedMatchups -or
    @($matchups.Values | Sort-Object -Unique).Count -ne 1)) {
    throw "Expected equal coverage of $ExpectedMatchups ordered matchups, found $($matchups.Count) matchups."
}
$score = 100.0 * $total / $n
"Ordered matchups=$($matchups.Count) pairs=$n incomplete=$incomplete W/L/D=$wins/$losses/$draws first_wins=$first second_wins=$second"
"Ahead/tied/behind=$ahead/$split/$behind simulations current/previous=$($simulations[0])/$($simulations[1])"
'Score {0:N2}%' -f $score
if ($n -gt 1) {
    $radius = 196.0 * [math]::Sqrt([math]::Max(0.0, $squares - $total*$total/$n) / ($n*($n-1)))
    'Approximate paired 95% interval: {0:N2}% to {1:N2}%' -f ($score - $radius), ($score + $radius)
}
$byDeck.Values | Sort-Object Deck | Format-Table -AutoSize
if ($FocusDecks.Count) {
    if (!$againstRest.Count) { throw 'No matchups between the named decks and the rest of the roster.' }
    'Named decks against the remaining lists only, same seat and deal:'
    $againstRest.Values | Sort-Object Deck | Format-Table -AutoSize
}
if ($incomplete) { throw "$incomplete incomplete pairs; inspect the exclusions before using these results" }
