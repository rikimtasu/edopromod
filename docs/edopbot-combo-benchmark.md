# EDOPBot combo check · 2027-01-01

EDOPBot v1.21.0 frequently built a board through several actions. Its recorded decisions matched the start of a stored line much more often than a whole line. Swordsoul was the toughest opponent for both generated decks.

## Test conditions

The Windows client ran the Fluorohydride YGOPro core, 2027.01 OCG list, and EDOPBot v1.21.0 on both seats at 100 ms per decision. The candidates were native competitive 40/15/15 builds before combo selection and repair. The reference decks were the same four used by Deck Studio. Each candidate played three deals per opponent, once going first and once going second. Both candidates used the same schedule. The games used no siding.

```powershell
./scripts/bench_solo_bot_400ms.ps1 -BuildPool -ThinkMs 100 -Archetypes 'Blue-Eyes,Exosister' -Rounds 3 -Seed 41363806 -SaveTraces
```

Use `-RandomSeed` for a fresh schedule. The starting seed and per-game deal seeds are in `report.json`. The seed reproduces the card order. CPU timing, learned lines and search decisions may vary. The traces contain cards and decisions for both seats.

## Results

Both runs completed all 48 games with zero recorded retries and zero sidecar timeouts. The EDOPBot executable stayed the same. The second run used a normalized opening book and an already warmed learning cache. The first run's interaction estimates were discarded because the replay evaluator had no script cache.

| Candidate | Initial wins | Updated wins | Updated going first | Updated going second |
| --- | ---: | ---: | ---: | ---: |
| Blue-Eyes | 11/24 | 15/24 | 7/12 | 8/12 |
| Exosister | 18/24 | 18/24 | 7/12 | 11/12 |
| Combined | 29/48 | 33/48 | 14/24 | 19/24 |

Of the 48 corresponding games, 42 had the same winner, five changed to a candidate win and one changed to an opponent win. This sample cannot establish a causal improvement. Both sides use the same bot and each pair shares a deal.

| Updated candidate | Swordsoul | Exosister | Zefra | Cyberse Combo |
| --- | ---: | ---: | ---: | ---: |
| Blue-Eyes | 1/6 | 4/6 | 4/6 | 6/6 |
| Exosister | 2/6 | 4/6 | 6/6 | 6/6 |

### Candidate's first turn, updated run

| Candidate | Mean summons | Mean activations | 3+ summons | Extra Deck monster summoned | Estimated interaction at turn end |
| --- | ---: | ---: | ---: | ---: | ---: |
| Blue-Eyes | 3.46 | 3.96 | 16/24 | 18/24 | 21/24 |
| Exosister | 4.58 | 4.96 | 19/24 | 20/24 | 23/24 |

The counter uses summon announcements and chain activations from the local core, so negated attempts can count. Extra Deck monsters include revivals. The interaction estimate comes from the visible board and card scripts and can overstate available responses. Opponents activated at least one effect during 35 of the 48 candidate openings.

## What the combo book contributes

EDOPBot gives legal actions a score bonus when their exact keys match a recorded opening. The first step also checks starter availability. On subsequent decisions the earlier Main Phase actions must match the stored sequence. The bot can choose another play, and EDOProMod can also adjust the final command.

In the release runtime, 94 of 163 bundled lines contained at least one wide effect descriptor. The client now converts keys to YGOPro format before merging learned lines and applying the 900-line limit. In this benchmark the active book went from 406 entries to 289 distinct YGOPro sequences. The portable combo exporter still supports both encodings.

Comparing the candidate's first Main Phase 1 decision keys with the updated run's active book, 43/48 traces shared the first action with at least one stored line, 24/48 shared at least two actions and 2/48 shared at least three. None matched a whole stored sequence from the start. These are exact prefix comparisons without checking starter eligibility. They cannot establish whether the bot awarded a bonus or which actions the client ultimately executed. Two traces ended with partial records on later turns; both opening portions were complete.

For a stricter check, compare the initial five cards with every line's listed `required_cards`, including repeated IDs. Among the 24 games going first, 8/12 Blue-Eyes hands and 1/12 Exosister hands contained a complete listed set. Seven of those nine openings also matched the first decision of an eligible line. Going-second games are excluded from this check because the extra draw and prior opponent plays change the available cards. This comparison uses the stored requirements as written; EDOPBot can narrow older four- and five-card entries during play.

The clearest follow-up is to measure when search departs from a viable line, particularly against Swordsoul. A short prefix can reflect useful adaptation to a response or a missed continuation. The present traces alone do not distinguish those cases.

## Adaptive continuation check

These separate Solo runs used **Combo** style at **400 ms** with one round per matchup. Both seats used EDOPBot v1.21.0. The CPU going first could replan during Main Phase 1. The opening planner can run out of moves without an opponent interrupting it, so the counts below include extensions as well as responses to disruption.

```powershell
./scripts/bench_solo_bot_400ms.ps1 -BuildPool -Style Combo -ThinkMs 400 -Archetypes 'Blue-Eyes,Exosister' -Rounds 1 -Seed 41363807
```

| Schedule | Completed | Searches | Positions reproduced | Plans offered | Confirmed continuations |
| --- | ---: | ---: | ---: | ---: | ---: |
| Development, 41363806 | 16/16 | 4 | 4 | 4 | 3 |
| Fresh deals, 41363807 | 16/16 | 3 | 2 | 1 | 0 |

Both runs finished with zero recorded retries and sidecar timeouts. The fresh run also checked known hand cards and tracked new negations separately from the CPU's choice of response. Results can vary with CPU timing and learned lines. A confirmed continuation means a later live decision showed an increase in estimated interactions after a sequence the CPU actually played. It can include the sidecar finding its own line. The three saved development lines had no recorded opponent activation; these results do not establish a hand-trap recovery rate or a win-rate improvement.

In the controlled native-core test `TestNativeRecoveryAfterAsh`, Ash Blossom negated Pot of Greed. The solver reproduced the position, found Donyoribo @Ignister into Linguriboh, and the live core reached the Trap negate. The test also rejects a mismatched position and an expired search. The forced opening isolates the recovery mechanism from the frequency of drawing those cards in a legal deck.
