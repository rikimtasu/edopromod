# EDOProMod — a Windows client for YGOPro

EDOProMod is an independent Go desktop client for building decks, practicing against a CPU and playing on YGOPro servers. **[Fluorohydride/ygopro](https://github.com/Fluorohydride/ygopro) is the compatibility target for v0.1.48.** Solo duels, hand tests, puzzles and rooms hosted on your PC share the same rules engine and card scripts.

**[Download v0.1.48 for Windows x64](https://github.com/rikimtasu/edopromod/releases/download/v0.1.48/EDOProMod-v0.1.48-windows-x64.zip)** · [Release notes and checksums](https://github.com/rikimtasu/edopromod/releases/tag/v0.1.48) · [Report a problem](https://github.com/rikimtasu/edopromod/issues)

## What changed in v0.1.48

- **Instant Auto-Build:** **Apply** and **Save as New** are now available immediately in Deck AI Studio, and Solo AI Auto-Build launches without forcing 8 live CPU duels first. **Validate · 8 live duels** stays available as an optional on-demand check in Deck Studio.
- **Cross-archetype target resolution:** Native Auto-Build now resolves missing obligatory Deck and Extra Deck targets when an archetype pool has none (such as `Diabellstar` with `Original Sinful Spoils - Snake-Eye`, pulling a synergistic legal Level 1 FIRE monster in competitive builds or dropping unresolvable cards in pure builds).

## YGOPro compatibility

The project started as a fork of [EDOPro](https://github.com/edo9300/edopro). This version retires the EDOPro v11 engine, its server protocol and the Project Ignis asset feeds. The client now uses one YGOPro profile for card IDs, effect scripts, banlists and local play. The server browser lists YGOPro/SrvPro endpoints, including MyCard and KoishiPro.

| Component | Source and role |
| --- | --- |
| Duel engine | [Fluorohydride/ygopro-core](https://github.com/Fluorohydride/ygopro-core) runs the rules in `profiles/ygopro/ocgcore_ygopro64.dll`. |
| Card effects | [Fluorohydride/ygopro-scripts](https://github.com/Fluorohydride/ygopro-scripts) supplies the Lua files in `profiles/ygopro/script/`. |
| Forbidden & Limited Lists | [Fluorohydride/ygopro](https://github.com/Fluorohydride/ygopro/blob/master/lflist.conf) supplies `lflist.conf`. The client also includes **2027.01 OCG** for the January 1, 2027 rules. |
| Card data | [MyCard's YGOPro database](https://github.com/mycard/ygopro-database) supplies the English database and Japanese and Simplified Chinese translations. |
| Direct IP | [MyCard's server branch](https://github.com/mycard/ygopro/tree/server) supplies the room and match code. `ygopro-room.exe` uses the same Fluorohydride DLL as Solo. |

**Compatibility:** EDOPro-only servers, cards and scripts are outside this release's scope. Check imported decks for unresolved cards, especially Rush, custom and prerelease cards. Keep your old installation if you need its assets or want to replay duels that depend on its engine.

## Install or upgrade

1. Extract the **full Windows x64 ZIP** into a new writable folder. Keep `edopromod-mygo.exe`, `profiles/`, `config/` and `sidecars/` together. The GitHub source archives and the executable-only ZIP omit the runtime.
2. Run `edopromod-mygo.exe`. The full package includes the core, scripts, card data, banlists, 11 sample decks and EDOPBot v1.23.0. The client downloads missing artwork on demand and caches it in `pics/`.
3. Open **Deck Studio**, select a sample deck and choose **Test Hand**. For a CPU opponent, open **Solo Mode → Bot Duel**.

**Coming from an earlier release?** Back up `deck/`, `replay/`, `config/` and any custom assets first. A fresh folder gives you the current server presets. The cumulative in-app update supports v0.1.24 and later and leaves your settings, decks and replays in place. Unused files from the old engine may remain on disk.

### Bring your decks and replays

- In **Settings → Import from YGOPro / MyCard**, choose your old folder and review the preview. The importer copies decks and replays, skips exact duplicates and leaves the originals untouched.
- Copy a `.ydk` file into `deck/` or paste a `ydke://` link into **Deck Studio → YDKE**. Review the Main, Extra and Side Decks against the selected list before saving.
- Open **Replays** for `.yrp`, `.yrp2`, `.yrpX` and `.yrp3d` files. Replays that simulate a duel from player decisions can diverge if the core or scripts have changed.
- Put compatible Lua puzzles in `puzzles/` or `single/` and open **Solo Mode → Puzzles**. The old Project Ignis puzzle collection is no longer bundled.

## Build and test a deck

**Deck Studio** supports card search, alternate artwork, banlist checks, opening-hand estimates and PNG deck exports. Double-click a search result to add it, right-click a deck card to remove one copy, or Shift-click to move a copy to or from the Side Deck. Use **Ctrl+Z** to undo.

### Validate an AI build

For a competitive single-archetype build, the editor and Solo AI Auto-Build use EDOPBot's `deck_types.json` to choose cards and copy counts for the format. Pure builds, mixed archetypes and searches without enough catalog data use the native builder.

Auto-Build compares up to three cards to cut and eight replacements per card in each pass. It tests each swap on the same opening hands, looking for a playable starter with interaction or an extender. It prioritizes missing targets and protects known routes to cards already in the Extra Deck. If a catalog list still lacks a required target, Auto-Build tries the local card pool and explains the switch in the preview.

1. **Review and apply the preview.** The builder estimates access to starters, interaction and Extra Deck materials across 4,096 seeded five-card hands. “Conditional or indirect route” includes effects that bypass printed materials, such as Millennium Ankh and Mask Change. **Apply** and **Save as New** are available immediately without waiting for live duels, and Solo AI Auto-Build launches directly from the built deck.
2. **Optional: Validate · 8 live duels.** In Deck Studio, you can optionally run live validation to compare up to three options, including single swaps and combo packages. A package can change up to three duplicate Main Deck slots and fill one empty Extra Deck slot or replace a duplicate there. The Side Deck stays fixed. Pure and casual builds use cards already in the list.
3. **Read the report.** The paired counts describe hands that drew the tested slot. The selected deck then faces Swordsoul, Exosister, Zefra and Cyberse Combo in separate, unforced deals. EDOPBot plays both sides twice per opponent, switching who starts while keeping the deal fixed. The solver also tries each opening against Ash Blossom, Infinite Impermanence, Droll & Lock Bird and Nibiru separately. A limited search can miss a recovery.
4. **Auto-repair on winless runs.** If all eight optional duels finish without a win, the validator can replace up to two duplicate Main Deck slots and run one more set of eight. You can still apply or edit cards manually at any time. Eight games are too few to estimate a tournament win rate.

### How combo packages are selected

Auto-Build looks for related cards in the deck, named partners and Extra Deck monsters in the card database, and lines in the local EDOPBot combo book when available. It tests each package as a unit, checking copy limits, required targets, summon routes and estimated access to starters, extenders and interaction across the whole list.

The local duel engine compares eight paired openings with the first changed slot drawn. A package must also beat the best simpler list in tests with its Main Deck pieces drawn together. The solver must play every member in at least two more improved lines than the number of worse lines. Six separate unforced openings check for a drop in interaction or wins. The report shows the chance of drawing the Main pieces together in five cards, before searches.

Before accepting a change, the solver replays two improved openings against Ash Blossom, Infinite Impermanence, Droll & Lock Bird and Nibiru. It follows the same decisions up to each disruption. A trap that never activates does not count as a recovery. The original list stays if the initial comparison is inconclusive or the 12-second solver budget expires.

### Prepare for a matchup

Competitive builds with eight or more Side Deck slots check for answers to summon-heavy combos, graveyard engines, backrow control and established monster boards. The preview counts a card in every relevant matchup. In **Deck Studio → Side Plans → Auto-Gen Plans**, review the suggested swaps and their notes. A matchup plan uses up to three cards from your Side Deck, keeps identified starters and skips swaps that would remove required targets or known Extra Deck material routes. Generating plans leaves the deck unchanged.

### Practice an opening

Open **Deck Studio → Test Hand → Combo Solver**. Pin a starter, pick a goal and optionally choose an opposing hand trap. **Find combos** searches from the original deal. Choose a step to practice from that prompt, use **Undo** to try another play, or **Save Combo** to keep the line with the deck.

In **Solo**, choose a CPU level and style independently. **Hint** suggests a move, **CPU notes** explains tactical choices and **Next game** continues a best-of-three match. For a series of different opponents, try **PvE Tower**. Online **Match Settings → CPU Auto** has separate preferences.

### Adaptive combo continuation in Solo

Choose **Standard (400 ms)** or higher with **Adaptive**, **Combo** or **Competitive**. When EDOPBot goes first, the client can look for a continuation in Main Phase 1 after a negation or a supported hand trap. **Combo** also checks when the planned move disappears or its opening line ends with an engine play still available. Enable **Explain tactical changes in the log** to see the decision.

The client tries up to two short searches, each with a 150 ms budget. It replays the CPU's choices against public responses in a separate duel, with sampled future draws. If the position or legal offers differ, the simulated line is discarded. Each next move is checked against the live prompt. Fast mode, online games and manual practice are unaffected.

On closing a Solo match, the client can remember up to 16 continuations per cached deck in `config/learned_combo_cache.json`. A continuation must reach a new estimated interaction during actual play. On a later matching opening, it tells the solver which legal branch to try first. It cannot force an action or replay saved target indices.

In **Combo**, the opening planner can compare two starters against the same simulated response. During a best-of-three, **Next game** carries forward the timing of an Ash Blossom, Effect Veiler or Infinite Impermanence the opponent actually played. The simulation uses a dummy opponent and never reads their real hand.

For a completed, shuffled Solo duel, **Replays → Check shuffle** compares the opening hands with the accompanying `.yrpX.shuffle.json` file. Keep the pair together. The JSON reveals both decks and their full draw order. The check verifies reproducibility only; it cannot establish the fairness of a remote server.

## Play online or host a match

**Join a server:** Open **Servers**, choose a MyCard/SrvPro or KoishiPro endpoint, then select a room or enter a room code. The client supports TCP and WebSocket endpoints. The remote host decides which rules, card pool and banlist apply.

**Host with a specific list:**

1. Open **Servers → Host → This PC · Fluorohydride (YGOPro)**. Choose **Match (Bo3)** or **Single (Bo1)** and a list such as **2027.01 OCG**.
2. Choose a TCP port (default `7911`), optionally set a unique room password and click **Create Room**. The classic protocol sends the password in plaintext.
3. Share the reachable address and port with your opponent. They join through **Servers → Direct IP**. Once both players are ready, press **Start Duel**. Stay in the room through side decking.

The room is unlisted and closes when you leave. Internet play requires a reachable TCP port or a shared VPN. The client leaves your router and firewall settings unchanged.

## Presentation and updates

- Choose **Arena**, **Minimalist**, **Omega** or **Classic** for the duel layout. Adjust playmat tint, field dimming and zone outlines for readability. Press **F1** to review keyboard controls.
- For OBS, use **Game Capture → Capture specific window** and select `edopromod-mygo.exe`. Streaming Mode can hide player names. The optional local overlay server provides `/overlay`, `/live` and `/deck` browser sources.
- **Settings → Repositories → Sync YGOPro Scripts** refreshes the Lua files independently. **Sync All** also checks the core. Restart when prompted. Turn off **Skip client and YGOPro update checks** to enable startup checks.
- If Solo cannot start, check for `ocgcore_ygopro64.dll`, `script/constant.lua`, `cards.cdb`, `config/strings.conf` and `lflist.conf` under `profiles/ygopro/`. Extract a fresh full package if files are missing. For a rules issue, include the client version, `core.revision`, `script/.revision`, selected banlist and a reproducible sequence of moves in your report.

## Build from source on Windows x64

Use Git, PowerShell, Go **1.27.3** or newer and MSYS2 UCRT64. Install the UCRT64 packages for GCC, CMake 3.24+, Ninja, libevent, SQLite and XZ. The [Windows workflow](.github/workflows/mygo-client.yml) lists the exact package names. From the repository root in PowerShell:

```powershell
$env:PATH = "C:\msys64\ucrt64\bin;$env:PATH"
$env:CGO_ENABLED = '0'
$game = Join-Path $PWD 'build\gframe'
New-Item -ItemType Directory -Force $game | Out-Null
Copy-Item -Recurse -Force config, fonts $game
./scripts/bundle_ygopro_core.ps1 -GameRoot $game
Invoke-WebRequest 'https://raw.githubusercontent.com/Fluorohydride/ygopro/master/lflist.conf' -OutFile "$game\profiles\ygopro\lflist.conf"
./tools/build_edopbot.ps1 -OutDir 'build/gframe/sidecars/edopbot' -ConfigDir 'build/gframe/config'
go -C mygo-client vet ./...
go -C mygo-client test ./...
go -C mygo-client build -trimpath -ldflags '-s -w -H=windowsgui' -o "$game\edopromod-mygo.exe" .
```

The bundle script checks out the [pinned submodules](.gitmodules), verifies the Lua 5.4.8 archive and builds the DLL and room host. It also installs English card data. The EDOPBot script downloads the bot, deck optimizer and indexer for CPU play and build validation. The full release additionally ships sample decks, artwork, sounds and language data.

Tests that require native files look in `build/gframe/`. For an optional paired CPU benchmark, run `./scripts/bench_solo_bot_400ms.ps1 -Mode cpu_vs_cpu -CandidateDeck 'C:\path\to\deck.ydk'`. See the [benchmark script](scripts/bench_solo_bot_400ms.ps1) for opponent, timing and trace options.

The [Solo CPU decision checks and paired results](docs/edopbot-lightweight.md) cover Cyberse, Maliss, Ryzeal, Unchained and opening search. They require no neural weights, training tools or GPU. To test local EDOPBot changes in an existing development bundle, use `./tools/build_edopbot.ps1 -LocalBotRoot ../edopbot -OutDir build/gframe/sidecars/edopbot`. This builds just the bot from your checkout and marks it `+local`. The default command still downloads the published release.

To check all OCG and TCG profiles in the installed `config/deck_types.json`, run these commands from the repository root in PowerShell. The test checks legality and 40/15/15 deck sizes. It also reports opening-hand estimates and possible missing targets for each format.

```powershell
$env:EDOPROMOD_TEST_BUILD_ROOT = (Resolve-Path 'build/gframe').Path
go -C mygo-client test ./internal/data -run '^TestAutoBuildCatalogCoverage$' -count=1 -v
```

To inspect combo selection on sample builds with the local YGOPro core, set `$env:EDOPROMOD_STRENGTH_ROOT` to the same folder and run `go -C mygo-client test ./internal/duel -run '^TestComboBuildSelection$' -count=1 -v`.

For a larger CPU benchmark, run `./scripts/bench_solo_bot_400ms.ps1 -BuildPool -ThinkMs 100 -Archetypes 'Blue-Eyes,Exosister' -Rounds 3 -RandomSeed -SaveTraces`. This runs 48 games on freshly generated OCG lists. Each pair switches the starting player while keeping both draws fixed. Use `-Seed` with the reported number to repeat the deal schedule. The JSON records opening summons, activations and estimated interaction. See the [EDOPBot combo benchmark](docs/edopbot-combo-benchmark.md) for results and limitations.

## Credits and licensing

Thanks to Fluorohydride, MyCard, Project Ignis and the YGOPro community. The desktop UI uses [MyGo](https://github.com/egoist/mygo). [EDOPBot](https://github.com/rikimtasu/edopbot) supplies the AI tools under the [MIT license](notices/edopbot-LICENSE.txt). The Combo Solver draws on the replay and branching ideas in Guillaume Barbas's [TrainMyMat combo solver](https://github.com/guillaumebarbas/trainmymat-combo-solver/tree/9015150eccbe8db44a3f661f717bb42ebf6184ce).

See [LICENSE](LICENSE), [COPYING](COPYING) and [notices/](notices/) for AGPLv3, inherited YGOPro code and third-party license terms. Yu-Gi-Oh! belongs to its respective rights holders. This independent project is unaffiliated with Fluorohydride, Project Ignis, Konami and Shueisha.
