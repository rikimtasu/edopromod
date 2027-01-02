# Self-play PPO for EDOProMod’s Solo CPU

Research date: 2 January 2027

**First experiment: teach EDOPBot when to activate one optional effect and when to pass.** Keep its existing play for every other prompt. This isolates a frequent timing decision, such as whether to spend Ash Blossom now or save it for a [revealed follow-up](../mygo-client/internal/duel/bot_prediction_test.go#L165-L190). [HearthMagician](https://github.com/RitianLuo/HearthMagician/blob/main/README.en.md) supplies a training method. Its weights encode Hearthstone cards and actions, so the Yu-Gi-Oh! policy needs its own inputs and training games.

## How often does the decision arise?

I counted `SelectChain` records for both seats. “Pass + effect” means the trace lists `chain:pass` and at least one other key in `top_candidates`. The last column requires exactly two entries, one of them pass.

| EDOPBot v1.21.0 sample | Duels | Chain records | Pass + effect | Pass + one effect |
| --- | ---: | ---: | ---: | ---: |
| Saved Solo run, Adaptive, 400 ms | 24 | 6,418 | 1,001 | 829 |
| New headless run, Labrynth vs Traptrix, search disabled | 24 | 1,064 | 1,063 | 808 |

The Solo sidecars proposed passing in 623 of the 829 two-entry cases. They reported zero fresh simulations across all 6,418 chain prompts. [Live search](https://github.com/rikimtasu/edopbot/blob/v1.21.0/internal/search/ismcts.go#L932-L970) can use an earlier plan or tactical rules there. The counts show how often a policy could contribute; they cannot tell us which passes were mistakes. The analysis used 9,758 readable decisions from 48 trace files; two final lines were truncated. The [Solo client can revise a reply](../mygo-client/internal/duel/bot_tactics.go#L159-L185) before submitting it.

The [arena skips empty chain windows](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L556-L563), which explains why its denominator differs. All 24 new games reached a winner. The sum of game times was 23.654 s (25.2 s including startup), about **34 two-entry decisions/s** during play. This measures one matchup with tracing and no neural inference. No policy was trained or tested for strength.

## Proposed experiment

1. **Collect fresh self-play in the Go arena.** Add an optional policy at [ChooseAction](https://github.com/rikimtasu/edopbot/blob/v1.21.0/internal/search/ismcts.go#L883-L915), shared by the [arena](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L535-L548) and [live sidecar](https://github.com/rikimtasu/edopbot/blob/v1.21.0/internal/botrunner/runner.go#L623-L645). Start with `-think 0` and a fixed heuristic for other prompts. Require exactly one offered effect, legal pass and ordinary timing. Leave forced effects, trigger ordering, multiple offers and unsupported modes to EDOPBot. Use the [actual response indices](https://github.com/rikimtasu/edopbot/blob/v1.21.0/internal/protocol/responses.go#L307-L315) from the current prompt.
2. **Use a small policy and value network.** Encode the [acting seat’s filtered board](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L493-L508), own hand, public reveals, phase, chain links, effect source and resources already spent. Predict activation probability and expected game result. Test that changing only an unrevealed opposing hand leaves both predictions unchanged. Batch requests from independent duels for offline training; measure CPU latency separately in Solo.
3. **Record the action the learner sampled.** Store its observation, legal responses, seat, policy version, chosen index, log probability, value and game ID. Check the response against what the core accepted. Exclude retries, overrides and fallback actions from the policy loss. Separate genuine draws from [timeouts or early exits](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L470-L523). The [top-five trace](https://github.com/rikimtasu/edopbot/blob/v1.21.0/internal/search/trace.go#L140-L223) lacks sampling probabilities; the [existing dataset export](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L563-L587) samples open Main/Battle positions. Neither can supply PPO updates directly.
4. **Check one training update.** Freeze the network while collecting a batch. Before updating, recompute the log probabilities from stored observations and masks. Each PPO probability ratio should be 1 within rounding error. Then compute the per-seat returns below, update the network and collect fresh games. Mix several decks and mirrors, introducing frozen opponents once snapshots exist.
5. **Measure the gain.** Compare stock vs stock with candidate vs stock on the same lists and fresh deals, switching who starts. Reserve unseen matchups. Hold the core, scripts, learning cache, style and think time fixed. The [Solo harness](../mygo-client/internal/duel/solo_bot_bench_test.go#L492-L544) already pairs deals but needs a per-seat policy switch. Check both [proposed and submitted actions](../mygo-client/internal/duel/session.go#L4705-L4752). Report win-rate change with a 95% interval resampling whole deal pairs, by-seat results, overrides, retries, timeouts and p95 latency. Keep the feature opt-in until a held-out gain survives Solo’s tactical review at 400 ms.

## Training and playing entirely in Go

**Recommended pilot:** build a separate Go trainer that runs EDOPBot’s headless arena. Use [GoMLX’s `go` backend](https://github.com/gomlx/gomlx/blob/main/README.md#backends) for CPU training on Windows. It provides tensor operations and [automatic differentiation](https://github.com/gomlx/gomlx/blob/main/README.md#highlights). We would implement the rollout collector, per-seat advantage calculation and clipped PPO loss. Start with one hidden layer of 32 units and two outputs: an activation logit and a value estimate. These sizes are proposed defaults.

Export the feature schema version, normalization constants, weights and biases. The sidecar can evaluate that small network with Go slices and `math` while retaining the [client’s existing `CGO_ENABLED=0` build](../.github/workflows/mygo-client.yml#L17-L18). Compare trainer and sidecar outputs on identical observations before testing strength. Players would need only the sidecar and weights. The trainer would still need the duel core and card data.

Two other options also avoid Python:

- **Standard library only:** implement the forward pass, derivatives and optimizer in Go. This keeps dependencies small but requires numerical gradient checks, especially around PPO clipping.
- **Existing EDOPBot tuners:** the [arena’s `-tune-spsa` and `-tune-ntbea` options](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L1059-L1102) tune search settings through self-play. SPSA can also adjust evaluation weights. Use these as a baseline; learning an activate/pass policy from the current chain requires new code.

Follow-up: the [archived GoMLX experiment](../docs/chainppo-expanded.md) used two shared hidden layers (64 and 32 units). The model was retired after the experiment. The [Solo CPU](../docs/edopbot-lightweight.md) uses deterministic decisions derived from replay comparisons.

## What HearthMagician actually trains

[HearthMagician’s authors](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/README.en.md#L9-L13) report training their Hearthstone policy with proximal policy optimization (PPO), without human replays or search. The [continuation recipe](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/ema1301.yaml#L26-L33) samples actions directly from the policy, including mulligans. The key design choice is to track **which policy made each decision** and compute returns separately for each seat.

### From legal moves to a PPO update

1. **Score the available choices.** The simulator [filters legal moves](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStoneWorker.cs#L227-L245). Each [candidate](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L1921-L1926) encodes action type, source, target, position, choice and card features. A [shared scoring head](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L982-L1011) combines each candidate with the Transformer’s state representation, emits one logit per candidate and masks padding to negative infinity.
2. **Keep decisions made by the learner.** [Both seats contribute](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStoneWorker.cs#L4080-L4091) when the current policy plays itself. Against a frozen opponent, [only the learner’s decisions](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStoneWorker.cs#L3919-L3933) enter the policy rollout. Each [step](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStoneWorker.cs#L2060-L2065) stores the seat, state, candidates, chosen index, sampling log probability and value estimate. The [policy loss](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L3312-L3318) requires a recorded probability and at least two choices.
3. **Assign credit by seat.** The [outcome](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L2323-L2324) is 1 for a win, 0.5 for a draw and 0 for a loss. [Generalized advantage estimation](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L4165-L4176) places that reward on the last decision and works backward through [that seat’s decisions](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L4252-L4280). The [clipped PPO objective](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L4777-L4793) compares the chosen action’s new and sampled probabilities. Effects, rules, hidden cards and opponent turns supply [separate auxiliary targets](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/README.md#L27-L40).

### Demo, continuation and historical opponents

The [CPU demo](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/README.en.md#L81-L85) checks the pipeline with random weights, four training games, one PPO round and four evaluation games. The [GPU continuation](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/README.en.md#L124-L134) starts from `ema1301` with a fresh optimizer for 40 rounds, normally 4,096 games each (4,092 on three GPUs). The authors [estimate 21.9 million games and 295 GPU-hours](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/README.en.md#L174-L178) through `ema1301`. That scale helps explain the narrow scope of the proposed pilot.

The [continuation settings](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/ema1301.yaml#L45-L62) specify one main PPO epoch, γ = 1, λ = 0.99, clip 0.2, entropy coefficient 0.01, value coefficient 1 and base learning rate `7.5e-6`. The trainer [groups whole games](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L3321-L3342) around 8,192 policy decisions per optimizer step. It [checks the 0.05 KL target after each epoch](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L7475-L7483), so the threshold cannot interrupt the first epoch.

The [continuation pool](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/README.md#L137-L141) starts empty, takes its first snapshot after round 1320 and keeps up to six at 20-round intervals. From then on, the trainer [draws an opponent per seed](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/ema1301.yaml#L35-L43): current policy (75%) or historical snapshot (25%). The [sampler](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/train_autostone.py#L5086-L5109) favors difficult opponents with weight `max(0.05, (1 − w)²)`, where `w` is the learner’s smoothed win rate. [Historical rounds 1102–1301](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/README.md#L172-L184) used four fixed opponents and two rotating snapshots.

### Paired evaluation and inference

The [launcher](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/run.py#L152-L160) compares the final raw checkpoint against its starting weights. The [continuation evaluation](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/training/ema1301.yaml#L90-L99) schedules 1,024 policy-only games: 512 seeds, each played [from both seats with deck assignments held fixed](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStoneWorker.cs#L3417-L3435). The [evaluator](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/eval_autostone.py#L262-L301) counts draws as non-wins and reports a 95% interval using one observation per seed.

At inference, [Legend mode](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/exp/AutoStonePlay.cs#L70-L96) adds full-turn search and simulates replies across 16 sampled opponent hands. The authors’ [final 187 ladder games](https://github.com/RitianLuo/HearthMagician/blob/2c5799416e3f2bfb83a98c2694f7c957ca3b979f/README.en.md#L38) used those features, so their record cannot isolate policy strength.

## Reproduce the headless check

Use Windows, Go 1.27.3 and [EDOPBot v1.21.0](https://github.com/rikimtasu/edopbot/tree/c55925dbc5a587dc096b6b8bec6c8b9e6d0081bc). From that source tree, set `$root` to an extracted EDOProMod v0.1.44 package with the YGOPro index already generated. The run used core `2ba354e0`, the packaged scripts, card database and rival decks, and the index’s adjacent configuration (178 replay priors). Four preliminary games with seed `270102` are excluded.

```powershell
$env:CGO_ENABLED = '0'
go build -trimpath -o arena.exe ./cmd/arena
$core = "$root/profiles/ygopro"
./arena.exe -core ygopro -core-dll "$core/ocgcore_ygopro64.dll" `
  -cdb "$core/cards.cdb" -scripts "$core/script" `
  -index "$root/config/card_index_ygopro.db" -deck-types "$root/config/deck_types.json" `
  -deck-a "$root/deck/rivals/Labrynth Control (OCG).ydk" `
  -deck-b "$root/deck/rivals/Traptrix Control (OCG).ydk" `
  -format ocg -think 0 -paired -seed 270103 -games 24 -max-steps 1000 `
  -game-timeout 8s -replay-dir= -trace-dir ./chain-check
```

Count the new traces in PowerShell from the same directory, using a fresh output folder for each run:

```powershell
$chains = $optional = $binary = 0
Get-ChildItem ./chain-check -Filter '*.trace.jsonl' | Get-Content | ForEach-Object {
    $row = ConvertFrom-Json -InputObject $_
    if ($row.prompt_name -eq 'SelectChain') {
        $chains++
        $keys = @($row.top_candidates.key)
        if ($keys -contains 'chain:pass' -and ($keys -ne 'chain:pass')) {
            $optional++
            if ($keys.Count -eq 2) { $binary++ }
        }
    }
}
"Chains: $chains; pass + effect: $optional; pass + one effect: $binary"
```

The [arena pairs seeds by seat](https://github.com/rikimtasu/edopbot/blob/v1.21.0/cmd/arena/main.go#L363-L389); a deck can receive different cards when it moves seats. Use the [Solo harness](../scripts/bench_solo_bot_400ms.ps1) for fixed hands. The original local JSONL traces were collected with `-BuildPool -Style Adaptive -ThinkMs 400 -Rounds 1 -Archetypes 'Blue-Eyes,Exosister,Swordsoul' -Seed 271901 -SaveTraces`. Timing can change the results. The JSON summary alone contains no prompt lists.
