# Lightweight EDOPBot: decisions and matched duels

The [EDOPBot v1.22.0](https://github.com/rikimtasu/edopbot/releases/tag/v1.22.0) search code won **6,686 of 11,616 tactical games (57.56%)** against the v1.21.0 search package. With the 400 ms setting it won **145 of 242 games (59.92%)**. These head-to-head tests used the 11 bundled decks in both seats. Cyberse Combo and Maliss @Ignister accounted for most of the improvement. The Solo client was tested separately.

The [earlier experiments](chainppo-expanded.md) suggested keeping chain decisions with EDOPBot. Before retiring the experimental trainer, we replayed 1,936 duels and inspected 964 target or Main Phase decisions where the saved policy disagreed with the bot. Those examples suggested possible rules. We checked their conditions against the card scripts and tested the rules separately. The client and sidecar need no PPO weights, GoMLX or CUDA.

## Live decisions

The [client review](../mygo-client/internal/duel/bot_payoff.go) also works with the packaged EDOPBot. It accepts only current offers and recognizes both card-selection encodings. The new selection rules skip online play, Rush, cancellations and multi-card selections.

- On a single Special Summon choice, keep a hand copy if the same monster is available from the Deck. Prefer Unchained Soul of Sharvara from the Deck for the Twins, Escape and Wailing; use the Graveyard for Abominable Chamber. Sharvara can set an Unchained Spell or Trap if sent to the Graveyard later.
- On turn one, Normal Summon Ice Ryzeal when offered, bring out Sword from the Deck, then make Detonator. A native test verifies two attached materials and Ext still in hand. Prefer Detonator as Ryzeal Plugin's material recipient or Eclipse Twins' revival target. These rules check the resolving effect, player and zone.
- For Cyberse, resolve Circular and return Sigma before occupying the Extra Monster Zone. Prefer a DARK reveal with A.I. Connect. Preserve Transcode Talker and its revived partner, avoid Achichi destroying the attacking monster, and use Terahertz to send Desavewurm for a Spell/Trap negate.
- For Maliss, recognize the `0x1bf` archetype from the card database. Prioritize banishes that can return a monster, let White Rabbit set a usable trap and save Hearts Crypter's removal for a populated opposing field. The engine leaves a winning attack and opposing draw penalties to the existing battle and draw rules.
- Check live effects before an Extra Deck commitment: Cyberdark Chimera can find Power Bond, Infinity can absorb an opposing Attack Position monster, and TY-PHON or Accesscode Talker can clear a monster. TY-PHON's alternative summon locks subsequent summons. Consider it over Muckraker or Sera only against a face-up monster with no Normal Summon or unused field activation waiting and no opposing draw effect tracked by the rule.

EDOPBot's source lives in a separate repository. The [target preferences](https://github.com/rikimtasu/edopbot/blob/v1.22.0/internal/search/payoff.go) apply before trimming the search candidates. The promoted response must already be in the filtered legal list with a nonnegative score. It ties the leading score, leaving later search, combo-book bonuses and validated plans free to choose another play. [Cyberse sequencing](https://github.com/rikimtasu/edopbot/blob/v1.22.0/internal/search/cyberse.go) also chooses among filtered Main Phase commands when the bot's own list contains the relevant engine. Clients with a v1.21.0 sidecar only receive the client-side checks until the bot is updated.

## Applying ChangClef's search method

[ChangClef](https://chang.work/changclef?x=2) compares moves using common sampled positions and random seeds, then spends additional simulations on the survivors. The author also repeats full-game comparisons using new deals. The useful transfer here is controlling which unknown cards vary between alternatives.

1. [Solo Combo openings](../mygo-client/internal/duel/bot_board.go) can spend the last two of ten runs replaying the best two distinct starters with the same second sample of future draws. The opening hand stays fixed and the unknown cards are sorted before shuffling. An incomplete comparison preserves the original winner. The existing 80 ms deadline still applies.
2. A [simulated opponent](../mygo-client/internal/duel/bot_opening_reply.go) can use a legally offered response during both replays. The default is early Ash Blossom. **Next game** can substitute a publicly played Ash Blossom, Effect Veiler or Infinite Impermanence and its early or delayed timing. A matching cached continuation can order the branches. Only the CPU's own actions are proposed for live play. The native timing test plays Upstart Goblin before Pot of Greed against early Ash and Pot first against delayed Ash.
3. In the local EDOPBot checkout, `internal/search/resolution.go` compares up to three offered responses. When a challenger beats the tactical choice in a three-way comparison, replay just those two in another common sampled position. A missing or late result falls back to tactical scoring. The same 65 ms maximum applies.

The Fluorohydride core can pause after a reveal with just `MSG_HINT` in the buffer. Both adapters now advance through that notification. The comparison harness treats a rejected move, timeout, missing winner or error as an incomplete pair and reports it separately.

## Paired results

The [comparison runner](../tools/edopbotcompare/main.go) fixes both deck orders, the core seed and starting seat. It plays the same deal twice and swaps which policy controls each seat. Each policy sees its own deck and a viewer-filtered board. The runner loads the lists as supplied, with no repairs. Each complete cycle covers all 121 ordered matchups including mirrors. A same-source control split all 121 pairs. Across the comparisons below, all 11,252 deal seeds were distinct, with zero draws or incomplete pairs.

Both policies use the same current YGOPro adapter, state tracker, card index and cycle prevention. The v1.21.0 reference uses the published `internal/search` source at `c55925d`; the candidate includes pre-existing local work plus the changes above. The **prior local** reference already includes the Ryzeal and target-ordering changes and predates the Cyberse/Maliss work. This second comparison helps isolate the last set of changes. Neither test runs the Solo client's command review or opening planner.

| Opponent and scope | Budget | Wins–losses | Win rate | Pairs won / split / lost | Approx. 95% interval |
| --- | --- | ---: | ---: | ---: | ---: |
| v1.21.0, all decks, first run | Tactical | 3,353–2,455 | 57.73% | 637 / 2,079 / 188 | 56.80–58.66% |
| v1.21.0, all decks, repeat | Tactical | 3,333–2,475 | 57.39% | 627 / 2,079 / 198 | 56.45–58.32% |
| **v1.21.0, all decks, combined** | **Tactical** | **6,686–4,930** | **57.56%** | **1,264 / 4,158 / 386** | **56.90–58.22%** |
| v1.21.0, all decks | 400 ms | 145–97 | 59.92% | 31 / 83 / 7 | 55.23–64.61% |
| Prior local, all decks | Tactical | 5,685–4,479 | 55.93% | 670 / 4,345 / 67 | 55.44–56.43% |
| Prior local, all decks | 400 ms | 135–107 | 55.79% | 22 / 91 / 8 | 51.45–60.12% |
| Prior local, either seat Cyberse or Maliss | 400 ms | 165–75 | 68.75% | 49 / 67 / 4 | 63.82–73.68% |

Tactical games disable the simulation pool. Timed games use two shared workers per process with a 400 ms base budget for each bot. EDOPBot's existing time manager can spend up to 2.5 times that on a branching opening. Each interval uses the sample standard error of the score per deal (0, ½ or 1), multiplied by 1.96. Timed results have fewer deals and can vary with machine load. These numbers describe the bundled roster, with no estimate for unseen decks or human opponents.

### Where the gains came from

The table counts wins **with the named deck** when the other seat held one of the remaining nine lists. It excludes mirrors and Cyberse versus Maliss. On each deal, the two versions took turns using the same named deck, same starting seat and same hand. Both players' policies swap, so the opponent also changes version.

| Tactical opponent | Deck | Reference wins | New wins | Change |
| --- | --- | ---: | ---: | ---: |
| v1.21.0 | Cyberse Combo | 53/864 | 377/864 | +37.50 pp |
| v1.21.0 | Maliss @Ignister | 223/864 | 486/864 | +30.44 pp |
| Prior local | Cyberse Combo | 44/756 | 304/756 | +34.39 pp |
| Prior local | Maliss @Ignister | 154/756 | 399/756 | +32.41 pp |

With both named decks excluded, the local policy went 4,066–3,710 (52.29%) against v1.21.0 and 3,397–3,407 (49.93%) against the prior local version. This limits the claim for the last round of changes to the decks they targeted.

### Earlier target-ordering experiment

The headless comparison used the bundled 11 lists, the v0.1.44 YGOPro runtime and a local EDOPBot development checkout based on `c55925d`. The two seats used identical search code, including pre-existing local changes. A temporary test hook enabled only the new candidate ordering on one seat. Each seed scheduled two cycles of the 121 ordered matchups, including mirrors. Both decks and the deal stayed fixed while the updated seat changed. The simulation pool was disabled on both sides. No neural weights were loaded.

| Independent schedules | Wins–losses | Score | Pairs won / split / lost | Exploratory 95% interval |
| --- | ---: | ---: | ---: | ---: |
| 4341050–4341055 | 1,472–1,432 | 50.69% | 37 / 1,398 / 17 | 50.21–51.21% |
| 4341060–4341065 | 1,476–1,428 | 50.83% | 42 / 1,392 / 18 | 50.31–51.34% |
| Combined | 2,948–2,860 | 50.76% | 79 / 2,790 / 35 | 50.40–51.12% |

The intervals resample complete pairs using their observed zero-, one- and two-win frequencies. These results show a small improvement in tactical play on this roster. They do not measure the live 400 ms policy, the opening replay comparison, or generalization to other decks.

A separate 400 ms Combo-style check ran the rebuilt sidecar and client on **both** seats. Unchained faced Ryzeal, Cyber Dragon and Labrynth with seed 8003101. All six duels finished with zero retries and timeouts. The median was 0.5 ms per decision and the 95th percentile was 399.2 ms. This checks integration only.

## Reproducing the comparison

Use an indexed, extracted v0.1.44 Windows runtime with its original 11 `.ydk` files. The comparison build needs the EDOPBot v1.22.0 checkout and a compatible reference search directory. The example assumes the release source is already in the Go module cache. `-ReferenceSearch` can also point to `internal/search` in a separate checkout of the tag.

```powershell
$root = 'build/edopbot-light/runtime/EDOProMod-v0.1.44-windows-x64'
$ref = Join-Path (go env GOMODCACHE) 'github.com/rikimtasu/edopbot@v1.21.0/internal/search'
./tools/edopbotcompare/build.ps1 -BotRoot ../edopbot -ReferenceSearch $ref -Out build/compare.exe
./build/compare.exe -root $root -seed 9858311 -cycles 4 > build/paired.jsonl
./tools/edopbotcompare/report.ps1 -Files build/paired.jsonl -ExpectedPairs 484 -ExpectedMatchups 121 -FocusDecks 'Cyberse Combo (OCG)','Maliss @Ignister (OCG)'
```

For the first tactical run use seeds 9858311–9858316, then 9911274–9911279 for the repeat, four cycles each. The prior local runs used 8810041–8810046 (three cycles each) and 8812051–8812056 (four each). The control used 8810110 for one cycle. Each tactical process used `GOMAXPROCS=1`.

For search use `-think 400ms -workers 2` and `GOMAXPROCS=2`. The full-roster runs used one cycle with seeds 9858450 (release) and 8871033 (prior local). The subset used `-focus Cyberse,Maliss` with 8871001 (one cycle) and 8871002 (two). To parallelize a schedule, run the same seed and flags with `-parts 6 -part N` for each N from 0 through 5 and save separate files. The first subset schedule used five parts. Report all partitions together. The report rejects duplicate deals, unexpected totals and incomplete pairs.

## Client and sidecar checks

Run from EDOProMod with the local runtime in `build/gframe`:

```powershell
go -C mygo-client test ./internal/duel -run '^Test(Payoff|Cyberse|Ryzeal|PairedOpening|NativeBoardOpening|NativeOpeningReply|NativeRyzealOpening|BoardOpeningSeatAndDrawOrder|PublicReplyTiming|OpeningRevealWait)' -count=1 -v
```

For the companion source changes, run `go test ./internal/search ./internal/ocgcore -count=1` in the EDOPBot checkout with its native prerequisites. To replace just the bot in an existing development runtime, run `./tools/build_edopbot.ps1 -LocalBotRoot ../edopbot -OutDir "$root/sidecars/edopbot"`. This leaves the indexer, deck optimizer and card data in place. The normal release download replaces the local build.

The [Solo benchmark script](../scripts/bench_solo_bot_400ms.ps1) accepts an isolated build via `EDOPROMOD_BENCH_ROOT`. Set `EDOPROMOD_OPENING_ROOT` to the same directory to run `TestOpeningReplyCoverage`. Across 132 sampled hands, 42 completed both opening replays, 21 of those included a simulated interruption and five changed starter. The 80 ms deadline and available legal lines limit coverage.

The final `v1.21.0+local` integration check ran both seats through Solo at Standard (400 ms), Combo style, seed 8115413. Each candidate played Exosister, Cyber Dragon, Labrynth, Ryzeal and the other candidate once from each seat. All 20 games finished with zero retries and timeouts. Both seats used the updated bot, so these runs check the client bridge and timing separately from the version comparisons.

| Candidate | Wins | Decisions | Median | 95th percentile | Longest |
| --- | ---: | ---: | ---: | ---: | ---: |
| Cyberse Combo | 4/10 | 3,665 | 0.5 ms | 141.8 ms | 426.0 ms |
| Maliss @Ignister | 7/10 | 4,387 | 0.5 ms | 61.2 ms | 1,010.4 ms |
