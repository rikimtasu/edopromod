# Offline PPO for Yu-Gi-Oh! decisions

By default, `chainppo` learns when to activate a single optional effect or pass. `-expand` adds target selection, Main Phase ordering and opponent hand prediction. The trainer uses the real YGOPro core, EDOPBot v1.21.0 and [GoMLX](https://github.com/gomlx/gomlx). It never starts the desktop client or changes Solo's settings.

## Quick start

Use Windows x64, Go 1.27.3 and an indexed EDOProMod runtime. From the repository root in PowerShell:

```powershell
$env:CGO_ENABLED = '0'
$root = (Resolve-Path './build/gframe').Path
go -C tools/chainppo build -o ../../build/chainppo.exe .
./build/chainppo.exe -root $root -out ./build/chainppo/demo -games 8 -rounds 1 -eval-pairs 2
```

Set `$root` to an extracted full v0.1.44 package if using release assets. The trainer needs `profiles/ygopro/{ocgcore_ygopro64.dll,cards.cdb,script/}`, `config/card_index_ygopro.db` and two `.ydk` lists. If the index is missing, run the bundled indexer once:

```powershell
& "$root/sidecars/edopbot/indexer.exe" -cdb "$root/profiles/ygopro/cards.cdb" `
  -scripts "$root/profiles/ygopro/script" -out "$root/config/card_index_ygopro.db"
```

Go downloads pinned modules on the first build. The resulting executable trains offline. This separate module uses EDOPBot's `edopbot` module path to import its internal arena packages. `CGO_ENABLED=0` excludes EDOPBot's static Project Ignis build. The Windows YGOPro DLL is still required. Neither the GoMLX backend nor a Python installation is required to use the exported [Go inference package](policy/model.go).

## Continue training or evaluate

Each successful round saves two files in `-out`. `round-NNNN.ckpt` holds the model, Adam moments, step, seed, round and six historical policies. `round-NNNN.bin` is a standalone inference export: 41,616 bytes for the chain policy or 49,249 bytes for the expanded policy. The trainer accepts both the original `CHPPO001` files and `CHPPO002` checkpoints. Use a fresh output directory for each independent run. Existing round files are protected.

```powershell
# Continue the quick start for three more rounds.
./build/chainppo.exe -root $root -out ./build/chainppo/demo `
  -resume ./build/chainppo/demo/round-0001.ckpt -rounds 3 -games 32

# Evaluate the exported model without training. Match -seed to the original run.
./build/chainppo.exe -root $root -weights ./build/chainppo/demo/round-0004.bin `
  -seed 270102 -rounds 0 -eval-seed 991003 -eval-pairs 16
```

`-rounds` counts additional rounds. `-resume` restores the training seed; supply the deck paths and optimizer flags again. Deck paths can be absolute or relative to `-root`. The default decks are the Tactical-Try Exosister and Eldlich lists. The trainer checks basic deck sizes and card availability; use already validated lists for the intended format. Ctrl+C stops collection and preserves previously saved rounds.

## Multi-deck training

The [100,000-game run](../../docs/chainppo-100k.md) covers all 11 bundled decks, with paired evaluation against the starting network and tactical EDOPBot.

`-roster` replaces the two explicit deck arguments with all `.ydk` lists under a folder, including subdirectories. Use a folder containing only the intended lists. The full v0.1.44 package has 11 example lists under `deck`, including `deck/rivals`. With 11 lists each cycle contains 121 ordered matchups: each list starts once against each possible opponent, including itself. The order is shuffled each cycle. The trainer repeats interrupted games with a new deal of the same matchup. Eight failed attempts at one matchup stop the round.

```powershell
# 400 rounds × 250 completed duels = 100,000 training games.
./build/chainppo.exe -root $root -roster deck -workers 6 -seed 27010201 `
  -rounds 400 -games 250 -lr 0.0003 -epochs 3 -out ./build/chainppo/multi-100k

# Evaluate a saved checkpoint on one complete cycle of paired deals.
./build/chainppo.exe -root $root -roster deck -rounds 0 -eval-pairs 121 `
  -resume ./build/chainppo/multi-100k/round-0400.ckpt -eval-seed 764021
```

Keep the deck files, names, directory structure and `-games` unchanged when resuming a roster schedule. `-workers` controls simultaneous self-play processes. Each loads its own YGOPro DLL and card data. The parent freezes the same policy for all workers, checks their completed counts and combines the results in schedule order for a single PPO update. Evaluation runs serially. Reduce the worker count to lower CPU and memory use. Saving all 400 rounds takes about 159 MiB.

## Expanded policy and CUDA

Use `-expand` from scratch or when continuing a chain checkpoint. On the first expansion the trainer preserves the shared network, chain head, value estimate, opponent history, seed and round number. It starts new Adam moments to accommodate the new parameters. Subsequent resumes of an expanded checkpoint restore all heads and optimizer state automatically. Use `-against` to compare with an earlier `.bin` in place of random starting weights.

```powershell
# Continue the 100,000-game example for another 10,000 games in a separate folder.
$prior = './build/chainppo/multi-100k/round-0400'
$run = './build/chainppo/expanded-10k'
./build/chainppo.exe -root $root -roster deck -workers 6 -resume "$prior.ckpt" `
  -expand -backend cuda -batch 512 -epochs 3 -lr 0.0003 -games 250 -rounds 40 `
  -out $run -eval-pairs 121 -eval-seed 995170 -against "$prior.bin"

# Evaluate the exported weights without training or initializing CUDA.
./build/chainppo.exe -root $root -roster deck -rounds 0 -weights "$run/round-0440.bin" `
  -against "$prior.bin" -eval-pairs 242 -eval-seed 995181 -greedy
```

`-backend cpu` is the portable default. `-backend cuda` runs the forward pass, losses and backpropagation on NVIDIA hardware using [compute-cuda](https://github.com/gomlx/compute-cuda). It requires a supported NVIDIA driver and cuBLAS on the library search path. Set `CUDA_PATH` to your CUDA installation if necessary. CUDA initialization errors are reported directly. The first run can spend time compiling GPU kernels. The trainer uses strict FP32 matrix multiplication so the graph agrees with the sampled probabilities. Simulation, sampling, Adam and inference use the CPU. `-batch` sets the training minibatch size independently of the number of duels; try 512 or 1024 for CUDA. See [benchmarks and continuation results](../../docs/chainppo-expanded.md).

### Decisions and training labels

- **Card selection:** When exactly one non-cancelable card must be picked, score up to eight distinct legal responses. Card features include role, location, controller, combat stats and EDOPBot's score. The original indices remain attached to the responses. Public opposing targets can be resolved from the visible board. Hidden identities stay masked.
- **Combo sequencing:** When the tactical bot proposes a supported Main Phase play, compare Normal Summons, Special Summons and activations offered by its legal-response filter. This ranks the next step at each prompt. Phase changes, sets, multiple-card selections, forced chains and unsupported modes stay with EDOPBot. A cycle-guard override contributes no policy row.
- **Action scoring:** EDOPBot's proposal stays in the candidate set with 80% initial sampling probability. The learned score adjusts this prior using the board and predicted hand categories. Only valid candidates receive probability. The graph checks sampled action probabilities before each update.
- **Board value:** The shared value head estimates the acting seat's expected score, including a half-point for a draw. During training `value_error` compares pre-update forecasts with advantage-based targets. During evaluation it measures squared error against final outcomes.
- **Opponent hand:** Four probabilities estimate whether the opponent holds any card tagged as a hand trap, negate, starter or board breaker. Labels come from the other seat's own hand **after** a response is submitted. Hands with unknown cards are excluded from the auxiliary cross-entropy loss (weight 0.2). `hand_brier` is the mean squared error over labeled decisions and categories. Tags describe card roles; an effect may be unusable at the current prompt.

## What the trainer measures

- Each seat has its own filtered board and belief tracker. The 128 inputs combine 52 visible board features, 12 timing and resource features, and two 32-feature descriptions of the decision and top chain link. The network uses two tanh layers (64, 32). Training always samples actions. Evaluation also samples unless `-greedy` selects the highest probability at each learned decision for both neural policies.
- One round freezes the policy for collection, alternating which deck starts. After the first round, 25% of games in expectation use a uniformly sampled historical opponent. Only the current policy's decisions contribute. Rejected responses, timeouts, missing results and step limits discard a game. A genuine win/draw/loss scores 1/0.5/0. Credit flows backward through **that seat's** decisions (γ = 1, λ = 0.99).
- The GoMLX graph verifies the sampled log probabilities and values before each update. It differentiates the clipped PPO loss (clip 0.2, value weight 1, entropy 0.01) over shuffled minibatches. Adam uses a global gradient norm cap of 1. Defaults: `-batch 128 -lr 0.001 -epochs 3`. `value_mse` and `kl` describe the training batch. Measure playing strength separately.
- `-eval-pairs N` runs `4 × N` games: `N` paired deals against the initial network and `N` against EDOPBot using tactical scoring without simulations. Each pair repeats the same deck orders, core seed and seat-specific sampling streams with the policies swapped. Incomplete pairs are discarded. Compare whole pairs when estimating uncertainty. This benchmark omits Solo's tactical review and 400 ms search.

## Pilot: 2 January 2027

The main run used the v0.1.44 release runtime, core `2ba354e0`, Labrynth Control and Traptrix Control. All **1,536 training games** completed, including 361 against historical weights. The learner collected 32,098 decisions and made 801 Adam steps. Round 1 activated 715/1,391 times; round 32 activated 742/851 times. These are different positions from self-play, so frequency alone cannot show whether timing improved.

```powershell
$decks = @('-deck-a', 'deck/rivals/Labrynth Control (OCG).ydk',
           '-deck-b', 'deck/rivals/Traptrix Control (OCG).ydk')
./build/chainppo.exe -root $root @decks -seed 36402 -out ./build/chainppo/pilot `
  -rounds 32 -games 48 -eval-seed 564330 -eval-pairs 64
./build/chainppo.exe -root $root @decks -seed 36402 -weights ./build/chainppo/pilot/round-0032.bin `
  -rounds 0 -eval-seed 564331 -eval-pairs 128
./build/chainppo.exe -root $root -resume ./build/chainppo/pilot/round-0032.ckpt `
  -rounds 0 -eval-seed 734551 -eval-pairs 64
```

The first evaluation used the in-memory model. The second loaded the standalone weights on 128 new deals. The third loaded the checkpoint for a matchup excluded from this model's training. All evaluation pairs completed, with no draws.

| Round 32 evaluation | Opponent | Wins–losses | Score | Pairs ahead / tied / behind |
| --- | --- | ---: | ---: | ---: |
| Training decks, seed 564330 | Initial weights | 71–57 | 55.5% | 12 / 47 / 5 |
| Training decks, seed 564330 | Tactical EDOPBot | 62–66 | 48.4% | 7 / 48 / 9 |
| Training decks, seed 564331 | Initial weights | 140–116 | 54.7% | 26 / 88 / 14 |
| Training decks, seed 564331 | Tactical EDOPBot | 127–129 | 49.6% | 23 / 81 / 24 |
| Unseen Exosister and Eldlich lists | Initial weights | 66–62 | 51.6% | 7 / 52 / 5 |
| Unseen Exosister and Eldlich lists | Tactical EDOPBot | 59–69 | 46.1% | 8 / 43 / 13 |

Across the two Labrynth–Traptrix schedules the model scored **211/384 (54.9%) against its initial weights** and **189/384 (49.2%) against the tactical bot**. Exploratory 95% intervals were 51.0–58.9% and 45.1–53.4%, respectively. These are percentile bootstrap intervals resampling 192 complete pairs, using the exact distribution for 0, 1 or 2 wins per pair. They describe deal variation for this checkpoint and matchup only. The results support keeping the model experimental. It has yet to demonstrate a gain over the tactical bot. Even with fixed seeds, EDOPBot's decisions can vary across runs.

## Tests

```powershell
$env:CGO_ENABLED = '0'
$env:CHAINPPO_TEST_ROOT = $root  # omit for unit tests without the native runtime
$env:CHAINPPO_TEST_CUDA = '1'    # omit without an NVIDIA GPU and cuBLAS
go -C tools/chainppo test -count=1 -v ./...
go -C tools/chainppo vet ./...
```

The native test collects real duels, trains both network heads, saves and resumes the optimizer, then evaluates both opponents. Unit tests cover eligibility, private information, per-seat returns, frozen opponents, PPO clipping, stale samples and model serialization.
