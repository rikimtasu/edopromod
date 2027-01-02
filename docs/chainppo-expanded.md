# Expanded PPO and CUDA training · 2 January 2027

The [archived trainer](https://github.com/rikimtasu/edopromod/blob/ec36ddc91045a4d769892bd01c1dfc0258ce2a50/tools/chainppo/README.md#expanded-policy-and-cuda) continued the [100,000-game chain checkpoint](chainppo-100k.md) for **10,000 more games**. It learned to rank single-card selections and Main Phase summons and activations, trained its value estimate on those decisions, and predicted four opponent hand categories. This is a historical report. The trainer and local weights have been retired in favor of [lightweight decision checks](edopbot-lightweight.md).

## Run conditions and training

The run used EDOProMod v0.1.44, all 11 bundled lists, six YGOPro worker processes, `GOMAXPROCS=3` for the learner and EDOPBot v1.21.0 without search. It loaded `round-0400.ckpt` with its seed `27010201` and retained the historical opponents. The new heads started with a fresh optimizer. Forty rounds used 250 games each, three epochs, learning rate 0.0003 and CUDA minibatches of 512. All 10,000 games completed with zero discards. Of these, 2,494 faced a frozen opponent.

| Learner decisions | Count |
| --- | ---: |
| Optional chains | 186,718 |
| Card selections | 134,493 |
| Main Phase ordering | 136,489 |
| **Total** | **457,700** |

The trainer made 2,742 Adam updates. The sum of round times was 166.6 seconds. The update and save portions took about 19.2 seconds. Most time went to CPU self-play. The original checkpoint is unchanged. The final `round-0440.bin` holds 12,310 float32 parameters plus a version header and mode flag in 49,249 bytes.

## CUDA results

The test machine had an RTX 3070 (8 GiB, compute capability 8.6), NVIDIA driver 616.86 and CUDA Toolkit 13.2. The first CUDA smoke run on the original model took about 57 seconds in its first round. Subsequent warm runs were much faster. Default TF32 failed a probability/value consistency check at batch size 1,024. Strict FP32 passed. The largest absolute gradient difference in the recorded CPU/CUDA comparison was `1.26e-8`.

`TestCUDAParity` used identical synthetic inputs covering all three prompt types and three padding rows. These are mean times over 20 warm forward/backward passes, including tensor transfer and gradient reads. They exclude arena collection and Adam updates.

| Minibatch | Go CPU (3 logical processors) | CUDA |
| ---: | ---: | ---: |
| 128 | 1.47 ms | 2.12 ms |
| 512 | 4.49 ms | 2.91 ms |
| 1,024 | 8.42 ms | 2.92 ms |

## Strength on fresh deals

Each pair used the same deck orders, core seed and seat-specific sampling streams, then swapped policies. The reference was the original 100,000-game model. Stock used EDOPBot's tactical decisions. No evaluation games entered the optimizer. All pairs completed without draws. The results concern this offline harness; Solo's review and 400 ms search can change the submitted actions.

**First test:** The exported round-440 model sampled its actions. Seeds 995171–995174 provided 242 pairs each per opponent. It went 954–982 (49.3%) against the chain model and 927–1,009 (47.9%) against stock. Against stock, the model changed 5,804 of 30,276 target and sequencing proposals. The mean squared board value error was 0.187. The opponent hand Brier score was 0.185 across 52,168 labeled decisions. As a descriptive comparison, predicting each category's overall frequency in this same sample would score 0.227. Lower scores are better. Hand roles can overlap.

**Follow-up:** To check whether exploration was hurting evaluation, both neural policies either sampled or selected their highest-probability move. Two new seeds, 995181 and 995182, provided 242 pairs each per opponent and mode. This time the trainer reloaded `round-0440.ckpt`.

| Selection | Opponent | Wins–losses | Score | Pairs ahead / split / behind | Exploratory 95% interval |
| --- | --- | ---: | ---: | ---: | ---: |
| Sample | Chain model | 473–495 | 48.9% | 55 / 363 / 66 | 46.6–51.1% |
| Highest probability | Chain model | 503–465 | 52.0% | 54 / 395 / 35 | 50.1–53.8% |
| Sample | Stock | 467–501 | 48.2% | 54 / 359 / 71 | 46.0–50.5% |
| Highest probability | Stock | 494–474 | 51.0% | 58 / 378 / 48 | 49.0–53.1% |

Against stock, highest-probability play changed 441 of 15,092 target and sequencing proposals (2.9%). Sampling changed 2,801 of 14,690 (19.1%). The mode also affects chains, so the difference cannot be attributed to a single decision type. Intervals are percentile bootstrap intervals resampling 484 complete deal pairs from their observed 0/1/2-win frequencies. They describe variation over these deals only.

On two excluded lists, Blue-Eyes versus Dark Magician, the highest-probability model went 119–123 against the chain model and 114–128 against stock (seed 995183, 121 pairs each). These results do not establish a reliable advantage over stock.

## Repeat the follow-up

These commands require the archived source and regenerated model files. After running the archived training command, run from that repository root in PowerShell:

```powershell
foreach ($seed in 995181, 995182) {
  $options = @('-root', $root, '-roster', 'deck', '-rounds', '0',
    '-resume', "$run/round-0440.ckpt", '-against', "$prior.bin",
    '-eval-pairs', '242', '-eval-seed', "$seed")
  ./build/chainppo.exe @options
  ./build/chainppo.exe @options -greedy
}
```

Tactical choices can vary between runs. For the separate-list test, replace `-roster deck` with explicit absolute `-deck-a` and `-deck-b` paths to `Blue Eye.ydk` and `Dark Magician.ydk` from the local development runtime.
