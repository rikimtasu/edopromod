# Optional chain policy: 100,000 self-play games

2 January 2027 · [Archived trainer and commands](https://github.com/rikimtasu/edopromod/blob/ec36ddc91045a4d769892bd01c1dfc0258ce2a50/tools/chainppo/README.md#multi-deck-training)

Historical experiment. The trainer and local weights have been retired. See the [lightweight decision checks](edopbot-lightweight.md) for the successor. The commands below require the earlier source and separately generated artifacts.

**The final policy scored 54.0% against the starting network and 50.7% against tactical EDOPBot.** The latter result is consistent with an even matchup. The policy lost more often on a separate Blue-Eyes versus Dark Magician test. Keep the trained weights experimental.

## Training run

The run started from random weights with seed `27010201`. It used the v0.1.44 runtime, core `2ba354e0`, EDOPBot v1.21.0 with no simulation pool, and the 11 bundled lists under `deck/`. These include both OCG and TCG examples. This is a fixed practice roster, with no tournament legality claim. The network controls only the choice between a single optional chain effect and passing.

- Six isolated YGOPro workers fed one GoMLX CPU trainer. Each round collected 250 completed games before three PPO epochs at learning rate `0.0003`. Training took 25 min 21 s across 400 rounds. At halfway the seven processes had averaged about 44% of 12 logical processors and were using about 1.5 GB total working memory.
- All **100,000** games finished. There were 75,061 current-policy mirrors (both seats using the learner, often on different decks) and 24,939 games against historical weights. Each of the 121 ordered deck combinations had 826 or 827 games. The error log contained no discarded games.
- The trainer used 1,567,871 learner decisions, including 689,024 activations, and made 37,365 Adam updates. It saved all 400 resumable checkpoints and inference exports. Tests and evaluations contributed no training rows.

## Validation during training

Each checkpoint played both sides of 121 deals per opponent, one deal per ordered deck combination, on the same validation schedule (`-eval-seed 764021`). Each cell gives wins–losses. Keep comparisons on these repeated deals separate from the fresh tests below.

| Training games | Round | vs initial | vs tactical EDOPBot |
| ---: | ---: | ---: | ---: |
| 10,000 | 40 | 121–121 | 103–139 |
| 25,000 | 100 | 122–120 | 107–135 |
| 50,000 | 200 | 122–120 | 112–130 |
| 75,000 | 300 | 125–117 | 115–127 |
| 100,000 | 400 | 124–118 | 114–128 |

## Fresh deals

Round 300 narrowly led validation against tactical EDOPBot, so it was also tested alongside the final checkpoint. Each played four new schedules of 242 pairs per opponent, covering eight deals per ordered matchup. The same two deck orders and seat-specific RNG seeds were used twice per pair with the policies switched. Each player sampled its decisions. The tactical opponent used its normal rules for chain decisions. All pairs completed, with no draws.

| Round | Opponent | W–L | Score | Pairs ahead / split / behind | Paired 95% interval |
| ---: | --- | ---: | ---: | ---: | ---: |
| 300 | Initial network | 1,051–885 | 54.3% | 161 / 729 / 78 | 52.7–55.8% |
| 300 | Tactical EDOPBot | 965–971 | 49.8% | 97 / 771 / 100 | 48.4–51.3% |
| 400 | Initial network | 1,046–890 | 54.0% | 153 / 740 / 75 | 52.5–55.5% |
| 400 | Tactical EDOPBot | 981–955 | 50.7% | 104 / 773 / 91 | 49.3–52.1% |

Intervals are exploratory percentile bootstrap intervals over 968 whole deal pairs. They use the exact distribution of the sum of 968 draws from the observed frequencies of zero, one or two wins per pair. They capture variation across these deals. They do not account for training-seed variation, a different deck population or Solo's 400 ms search and tactical review.

### Round 400 by deck

Each row covers 176 games per opponent, with the learner playing the listed deck. The other side rotates through all 11 lists. Deck strength and opponents both influence these records. A high raw win rate alone cannot establish that PPO improved a particular deck.

| Candidate deck | vs initial | vs tactical EDOPBot |
| --- | ---: | ---: |
| Cyber Dragon | 109–67 | 98–78 |
| Eldlich | 55–121 | 47–129 |
| Exosister | 121–55 | 111–65 |
| Cyberse Combo | 19–157 | 19–157 |
| Elfnote Combo | 106–70 | 91–85 |
| Labrynth Control | 119–57 | 117–59 |
| Maliss @Ignister | 63–113 | 68–108 |
| Morganite Stun | 155–21 | 151–25 |
| Ryzeal Hybrid | 98–78 | 90–86 |
| Traptrix Control | 120–56 | 110–66 |
| Unchained Fiend | 81–95 | 79–97 |

### Separate lists

Blue-Eyes and Dark Magician came from the local development runtime and were excluded from this run's training roster. On 121 fresh pairs (`764026`), round 400 went **110–132** against the initial network and **112–130** against tactical EDOPBot. Round 300 went 107–135 and 117–125 respectively. This single matchup provides no evidence of an improvement on unseen lists.

## Reproduce the final evaluation

Use the same runtime and roster as the archived training command above. The `-seed` value reconstructs the initial opponent when reading an exported policy. For round 300, replace `-weights ... -seed 27010201` with `-resume ./build/chainppo/multi-100k/round-0300.ckpt`. Timing and internal tactical decisions can vary.

```powershell
$model = './build/chainppo/multi-100k/round-0400.bin'
foreach ($seed in 764022..764025) {
  ./build/chainppo.exe -root $root -roster deck -rounds 0 -weights $model `
    -seed 27010201 -eval-pairs 242 -eval-seed $seed
}
./build/chainppo.exe -root $root -rounds 0 -weights $model -seed 27010201 `
  -deck-a (Resolve-Path './build/gframe/deck/Blue Eye.ydk').Path `
  -deck-b (Resolve-Path './build/gframe/deck/Dark Magician.ydk').Path `
  -eval-pairs 121 -eval-seed 764026
```
