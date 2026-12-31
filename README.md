# EDOProMod — MyGo GPU Edition

> **Fork Notice:** **EDOProMod** is an independent, heavily modified fork of **[Project Ignis: EDOPro](https://github.com/edo9300/edopro)** (based on v41.0.2 *"Bagooska"*). It introduces a pure-Go GPU desktop client (`mygo-client` / `edopromod-mygo.exe`), built-in `edopbot` AI & Deck Assistant sidecars, dual-core (`ocgcore` v11 & Fluorohydride) support, SrvPro/MyCard/WebSocket crossplay, zero-config asset auto-sync, and major Deck Studio, Duel Board, Audio, and Replay overhauls.
>
> This project is **not** affiliated with or endorsed by Project Ignis, Konami, or Shueisha. Please report issues on this repository rather than upstream EDOPro channels.

---

## What's new in [v0.1.40](https://github.com/rikimtasu/edopromod/releases/tag/v0.1.40)

- **OBS Game Capture:** OBS can now start capturing the Windows client while the menu is idle.
- **Online duels:** Choose from five CPU levels and six styles in **Match Settings → CPU Auto**. Online preferences are saved separately from Solo.
- **Installation:** [Download the complete Windows x64 package](https://github.com/rikimtasu/edopromod/releases/download/v0.1.40/EDOProMod-v0.1.40-windows-x64.zip) or use the in-app client updater from v0.1.24 or later.

## Key Highlights vs. Vanilla EDOPro

- **Pure-Go GPU Client, Full EN/JA/ZH Localization & Home Dashboard:** Rebuilt desktop client (`edopromod-mygo.exe`) with a responsive HiDPI UI, complete English / 日本語 / 中文 localization, Home dashboard (quick deck switcher, 1-click **Test Hand**, session stats, recent matches & replays), and in-process dual-core support (`ocgcore64.dll` v11 + Fluorohydride `ygopro-core`).
- **Modern Duel Board, Prompt Keybinds & Instant Mode:** 3D perspective field with custom playmats, readable effect prompts with inline card text, keyboard prompt/chain controls (`Space`/`Enter` accept, `Backspace` decline, `1`–`9` direct picking, `F1` remapper), **No Animations (Instant)** toggle for zero-delay duels, global **Card Art Lightbox** (`Full Card` / `Full Art` + zoom), detailed post-duel summary, **Streaming Mode** (`Playmaker` / `Challenger` privacy aliases), and built-in OBS browser sources (`/overlay`, `/live`, `/deck`).
- **Overhauled Deck Studio, Live OCG Rulings & Infographic Export:** Bilingual EN/JP search, PSCT highlighting, live OCG rulings lookup, alt-art switcher, banlist diff & auto-fill, opening-hand calculator, Test Hand sandbox, YDKE import/export, and rich **infographic PNG decklists** (header stats, banlist badges, and grouped card text sidebar).
- **Built-in AI (`edopbot v1.20.0`), 10-Floor PvE Tower & Quick Matchmaking:** Bundled `edopbot` / `deckopt` / `indexer` sidecars with `Fast` through `Tournament (3200ms)` think budgets, staple-trimmed Casual AI, a 10-floor cross-format **PvE Tower** gauntlet, **1-Click Quick Matchmaking** (format, Bo3/Bo1, server, and max ping cap), full EDOPro Host Room parity, and crossplay across EDOPro, SrvPro/MyCard, KoishiPro, and WebSocket servers.
- **Replays, Highlights, Master Duel Asset Packs & Pure-Go Audio:** `.yrpX` / `.yrp` / `.yrp3d` playback with a **Bottom Replay Dock**, auto-bookmarked **Replay Highlights**, optional AV1/MP4 video export, 1-click Steam **Master Duel LocalData extractor** & selective Asset Pack importer (SFX, BGM, Playfields, Sleeves, Cut-Ins), and gapless crossfaded BGM + Jukebox.
- **Zero-Config Assets, Bulk Art Manager & Self-Updating:** Pre-bundled databases (`BabelCDB` + `DeltaBagooska`), scripts, banlists, puzzles, audio, and fonts with ETag background sync, unified Card Art Style (`Auto` / `OCG` / `TCG` / `Full Art`) & SD/HD quality switcher with bulk **Download Missing** / **Replace Downloaded Art**, independent `edopbot` updates, and resilient delta client updates.

<details>
<summary><strong>Full Technical Feature Breakdown</strong></summary>

### Pure-Go GPU Client & Home Dashboard
- **Home:** See the current deck’s artwork and card mix, test a hand, or use **Switch deck** to search saved decks by name. Choose a result with Enter or a click, or press Escape to cancel. Save any edits before switching. **All matches** opens match history and **All replays** clears replay filters to show the full list. The dashboard adapts to narrow windows and supports English, 日本語, and 中文.
- **Responsive controls:** On narrow windows, Start Duel stays visible while Solo options scroll, and Quick Match options and replay tools expand when needed. Deck Studio switches to tabs when the three-pane workspace would be crowded. In Settings, the top bar jumps to Display, Duel, Audio, or Updates and keeps Save within reach.
- **Dual-Core & Protocol Coverage:** Local play defaults to Fluorohydride (`ygopro-core`), with Project Ignis `ocgcore64.dll` (v11) available as an alternative. The client supports native EDOPro and SrvPro/YGOPro wire protocols (`MSG_SELECT_UNSELECT_CARD`, `MSG_SELECT_SUM` with must-select & Ritual minimality, `MSG_SORT_CARD`/`MSG_SORT_CHAIN`, multi-zone `MSG_SELECT_PLACE`/`MSG_SELECT_DISFIELD`, double-tribute values, `MSG_BECOME_TARGET`, `MSG_BATTLE`, `MSG_SHUFFLE_SET_CARD`).
- **Hardened Online Stability:** Duel state updates are serialized onto the UI thread with automatic crash log capture, non-blocking rematch/lobby handshakes, and perspective-accurate player name mapping.

### Hosting, Quick Matchmaking & Quick Settings
- **1-Click Quick Matchmaking:** Choose Format (`OCG`, `TCG`, `OCG/TCG`, `GOAT`, `Edison`), Mode (`Match (Bo3)` / `Single (Bo1)`), Server (any or specific), and Max Ping (`Any`, `≤ 80ms`, `≤ 150ms`, `≤ 250ms`) to join native SrvPro/233 queues or open EDOPro rooms (auto-hosting a `[QuickMatch]` room if none are waiting), with auto-ready and post-duel **Next Match** requeue.
- **Host Online Room** defaults to a direct-IP Fluorohydride match on this PC. Select **Selected server** to use a public server's room creation protocol and options.
- **Quick Settings (`system.conf`):** Scope labels, hide archetypes/passcodes, WindBot MR filtering, UI scale (%), skin selector & reload, hide hands in replays, ignore deck edit limits, clear-deck confirmation, mute opponents/spectators, quick animations, **No animations (instant)** mode (`no_animations`), **Reduce visual effects** speed mode, 3D vs. top-down field, aspect locks, right-aligned phase buttons, auto chain order, auto placement (+ randomize), fake delay, and automatic RPS.

### Duel Board, Keyboard Shortcuts, Streaming & Post-Duel Summary
- **Arena HUD:** Desktop Arena places the opponent's LP at the far side and your LP near your hand. Click the current phase to see available phase changes, or press `Esc` to close the menu. Narrow windows retain a shared LP header, and desktop Arena respects **Align phase buttons right**.
- **Field icons:** Turn off **Show field icons** in Settings → Profile & Display or in the duel’s Settings → Field & Cards to hide decorative board symbols. Pile counts, Pendulum Scale values, Link arrows, and selection highlights stay visible.
- **FPS counter:** Turn off **Show FPS Overlay** in Settings → Profile & Display or Match Settings → Field & Cards. The preference applies to both the menu and duel counters and saves immediately.
- **Online CPU Auto:** In an online duel, open **Match Settings → CPU Auto** to choose a level (Fast through Tournament) and style. Use the **CPU Auto** button on the board to hand over your own moves. Changes apply to the next automatic decision and are saved separately from Solo. Levels adjust tactical checks without adding a timed wait. The opponent's settings are unaffected.
- **OBS Game Capture (Windows):** Choose **Capture specific window** and select `edopromod-mygo.exe`. The client keeps presenting frames on idle screens while the OBS graphics hook is loaded. Streaming Mode and the local overlay server are optional.
- **3D Perspective Field & Lightbox:** Custom playmats (including split P1/P2 mats), shared EMZ with `OPP` badges, Link ratings (`ATK / L-N`), modified ATK/DEF colors, Pendulum Scales (`◇ N`), Xyz material/counter badges, chain-target (`TGT`) highlights, and formatted effect prompts with inline card text. Click the featured card on Home or a card in the inspector to see the entire printed card and scrollable card text. The viewer opens in **Full Card** even when thumbnails use **Full Artwork**. Choose **Full Art** to see the illustration.
- **Prompt & Chain Keyboard Shortcuts (`F1` Remapper):** Accept/activate prompts with `Space` (or secondary `Enter`), decline/cancel with `Backspace` (or right-click), and pick choices directly with `1`–`9` (chains, effect options, battle positions, RPS, turn order, and card selections). Live-duel and replay shortcuts are mode-gated so `Space` works seamlessly in both live duels and replays by default.
- **No Animations (Instant Mode):** Toggle **No animations (instant)** in Settings → Duel Options, the Duel Action Speed bar (`Off`), or the in-duel Settings menu to zero out pacing delays (`PaceScale = 0`), skip transient FX/slot fades/LP rolling, and play instantaneously while retaining static chain, target, preview, and drag-aiming arrows.
- **Streaming Mode & Local OBS Server:** Toggle **Streaming Mode** in Settings or the In-Match Settings menu to mask player names with lore-friendly aliases (`Playmaker` / `Challenger`) across the duel HUD, Home, and OBS routes. Built-in local HTTP server serves `/overlay` (card spotlight), `/live` (HUD bar, LP, phase, turn, chain badge), and `/deck` (current decklist).
- **Result Screen & Duel HUD:** Plain-English match outcome, win reason, duration, Max Chain, resource/LP breakdowns, Match Highlights, head-to-head stat bars, MVP spotlight, clickable Key Cards, filterable Duel Log, live LP graph, Pile Drawer, and `Enter`-to-send chat.

### Built-in AI (`edopbot v1.20.0`), PvE Tower, Crossplay & Updaters
- **Solo AI & Deck Assistant:** Ships with `edopbot.exe`, `deckopt.exe`, and `indexer.exe` ([`rikimtasu/edopbot` v1.20.0](https://github.com/rikimtasu/edopbot/releases/tag/v1.20.0)) for local duels (`Fast 100ms`, `Standard 400ms`, `Strong 1200ms`, `Master 2400ms`, `Tournament 3200ms`), CPU vs CPU, AI Auto-Build, staple-trimmed Casual AI, archetype brewing, and genetic-algorithm deck optimization. Sidecar data files (`card_overrides.json`, `chokepoints.json`, `combo_book.json`, `deck_types.json`, `eval_gbdt.json`, `eval_weights.json`, `replay_priors.json`, `search_config.json`) stay automatically synced beside `card_index*.db`.
- **Card effects and hand traps:** The bot reads costs, triggers, targets and summon limits from Lua, including classic scripts. It estimates seven groups of hand traps from public actions and can prioritize a monster negate on the fifth summon if Nibiru is likely. These features draw on the Card-IR and Belief-Engine designs in [ygo-duel-ai](https://github.com/YZJEDG/ygo-duel-ai).
- **10-Floor PvE Tower Gauntlet:** Cross-format (OCG, TCG, and Master Duel) progression from staple-trimmed Casual warm-ups (`Blue-Eyes`, going-second breaker `Sky Striker`, `Witchcrafter`) through Standard (`Dracotail`, `Unchained`, `Maliss`) and Strong (`Yummy`, `Sacred Beast`) coin-flip stages up to going-first Bosses (`Dark Magician Chaos Ritual`, `Elfnote`), with best-turn tracking and full EN/JA/ZH localization.
- **Independent Bot & Delta Client Updaters:** Updates `edopbot` sidecars in place from `rikimtasu/edopbot` Releases (SHA-256 verified) and downloads incremental client delta packages from `rikimtasu/edopromod` with automatic GitHub web-route fallback when API rate limits (`HTTP 403/429`) occur.
- **Online Lobby & Crossplay:** Layered server list supporting EDOPro, SrvPro/MyCard, KoishiPro, and WebSocket (`ws://` / `wss://`) servers with non-blocking ping display, room presets, and direct-connect bookmarks.

### Deck Studio, Replays, Asset Packs & Audio
- **Deck Studio:** Bidirectional EN/JP search, PSCT highlighting, live OCG rulings, alt-art switcher, saved presets, banlist diff viewer, `Trim & Fill (40)` / `Fill Deck`, opening-hand consistency calculator, validation, snapshots, deck diff, folder/tag organizer, notes, Test Hand sandbox (with in-match return to Deck Builder), YDKE import/export, and **infographic PNG decklist export** (deck stats banner, banlist limit badges, and grouped card list sidebar).
- **Replays, Master Duel Asset Packs & Audio:** `.yrpX` / `.yrp` / `.yrp3d` playback with a Bottom Replay Dock (`0.5x–4x`, timeline scrubber, turn markers, auto-bookmarked **Replay Highlights** for high chains/big LP swings/boss summons, **Practice Deck**), optional AV1/MP4 export (`ffmpeg` / `SvtAv1EncApp`), Canon puzzle progress, 1-click pure-Go Steam **Master Duel LocalData** extractor & selective zero-bloat Asset Pack importer (SFX, BGM, Playfields, Sleeves, Cut-Ins), and streaming `.ogg`/`.flac`/`.mp3`/`.wav`/`.aiff` audio with ~333ms smoothstep BGM crossfade and **`Stick to BGM`** Jukebox lock.

</details>

---

## Quick Start (Windows x64)

1. Download the latest `EDOProMod-vX.Y.Z-windows-x64.zip` from **[Releases](https://github.com/rikimtasu/edopromod/releases)**.
2. Extract the entire archive to a writable folder (for example, `C:\Games\EDOProMod`).
3. Double-click **`edopromod-mygo.exe`**.

Everything (card database, banlists, card scripts, puzzles, starter decks, audio, and `edopbot`) is pre-bundled so you can duel or build decks immediately, even offline. When online, EDOProMod quietly keeps databases and scripts up to date in the background.

---

## Tutorial: Importing Your Existing EDOPro Decks

### Option A — Copy `.ydk` Files Directly (Bulk Import)
1. Open your existing EDOPro installation's **`deck`** folder (e.g., `C:\ProjectIgnis\deck\`).
2. Copy your `.ydk` files into EDOProMod's **`deck`** folder next to `edopromod-mygo.exe`:
   ```text
   <Your EDOPro Folder>\deck\*.ydk  --->  <EDOProMod Folder>\deck\
   ```
3. Launch (or restart) `edopromod-mygo.exe` and open **Deck Studio** — all copied decks appear immediately in the deck dropdown and Deck Organizer.

> **Tip:** EDOProMod uses standard `.ydk` files (`#main`, `#extra`, `!side`), so decks remain 100% compatible back and forth with vanilla EDOPro.

### Option B — Import via YDKE Link (Single Deck)
1. Copy any **`ydke://...`** deck link to your clipboard.
2. Open **Deck Studio**, click **YDKE**, and paste the link.
3. Choose **Import** to replace the cards in the open deck. You can undo the import or click **Save** to write the changes. Choose **Import & Save** to create a separate deck with an optional name.

**Import & Save**, **Save As**, AI builds saved as new decks, and decks exported from replays keep existing files intact. If the name is taken, the new copy gets a suffix such as ` (2)`. Renaming a deck also moves its snapshots, notes, card roles, side plans, combo guides, and organizer settings.

---

## Validating a generated deck

In Deck Studio, generate a deck and review the preview before clicking **Validate · 8 live duels**. The native archetype builder compares card swaps on 4,096 seeded five-card hands. It rewards cards that support the selected engine, checks named and typed targets, and estimates access to Extra Deck materials. The preview repeats the check on the final list. The separate 1,000-hand stress test estimates resilience to hand traps using card roles.

These estimates use English card text and common summoning patterns. A hand containing the materials can still lack a legal sequence, and searches or alternate summoning methods can enable lines the estimate misses.

Validation runs EDOPBot on both sides with the installed YGOPro core at 100 ms per decision. Each opponent plays two games with the same deal and reversed starting order: Swordsoul (Synchro), Exosister (Xyz), Zefra (Pendulum), and Cyberse Combo (Link). The candidate must be legal under the selected banlist. The reference decks use fixed benchmark lists. This pool supports standard decks only.

Before the duels, the turn-one solver checks the four seeded opening hands for a win or a board with interaction. It replays each promising sequence against Ash Blossom, Infinite Impermanence, Droll & Lock Bird and Nibiru separately. It follows the same decisions until the trap activates, then explores continuations. A trap that never activates contributes nothing to the recovery count. The search has a time and branch limit, so it can miss legal lines. Lost games include a description of the first board and any opposing response observed during that turn.

**Apply** and **Save as New** unlock after all eight games finish successfully and the candidate wins at least once. A winless result can trigger one rebuild of up to two duplicate Main Deck slots. The revised deck must pass its own complete check. This can take 16 games in total. Discarding a preview cancels validation. Manual card edits and staple packages remain available without a benchmark. Eight games give little precision about competitive strength.

Solo **AI Auto-Build** runs the same checks for OCG, TCG and Master Duel. Validation uses the standard YGOPro benchmark even when the play session uses the EDOPro core. Solo remembers the latest approved list while its archetype, format, card database, banlist and Casual AI setting are unchanged. You can cancel during preparation. Deck files, Meta Rival, Random, retro formats and Rush Duel keep their existing selection rules.

## Deck Studio shortcuts

Click **−** on a deck card or **right-click** the card to remove just that copy. Three copies become two, and **Ctrl+Z** restores the removed card. The inspector shows the current count separately from **Remove 1**.

| Where | Action | Result |
| --- | --- | --- |
| Deck | Ctrl+click | Add one more copy, subject to deck limits |
| Deck | Shift+click or middle-click | Move one card to or from Side |
| Search results | Double-click | Add one card to Main or Extra |
| Search results | Right-click or middle-click | Add one card to Side |
| Search results | Click the count badge (e.g. **×3 −**) | Remove one copy from the deck |

## Tutorial: Card Art Styles, Quality & Importing Existing EDOPro Art

EDOProMod downloads standard-definition (`SD`) card artwork on demand by default (with opt-in `HD` quality in **Settings**) and caches it locally under `pics/`, `pics/ocg/`, and `pics/art/`. You can also use **Download Missing Art** (All Cards or Saved Decks) and **Replace Downloaded Art** directly from **Settings**, with canonical alias and released-passcode fallback for alternate artworks and tokens.

To use an existing local art pack offline:

```text
<EDOProMod Folder>/
├── edopromod-mygo.exe
├── deck/                <-- Your .ydk deck files
├── pics/                <-- Standard / TCG card artwork (<passcode>.jpg or .png)
│   ├── art/             <-- Cropped / full-art illustrations for Full Art style & Lightbox
│   └── ocg/             <-- OCG / Japanese card artwork (<passcode>.jpg or .png)
└── textures/
    ├── cover.png        <-- Custom card sleeve / card back (or cover.jpg)
    └── bg.png           <-- Custom arena background / playmat
```

1. Copy your EDOPro `pics\*.jpg` / `*.png` files into `<EDOProMod Folder>\pics\`.
2. For OCG/Japanese artwork, copy files into `<EDOProMod Folder>\pics\ocg\` and choose **Card Art Style** (`Auto`, `OCG`, `TCG`, or `Full Art`) in **Settings**.
3. Custom card backs, backgrounds, split playmats, and Steam **Master Duel** asset packs can also be configured directly inside **Settings**.

---

## Finding and practicing combos

Open **Deck Studio → Test Hand settings → Combo Solver**, or choose **Combo Solver** on the Hand Test board. Use the hand picker before launching to pin starters. Every search starts from the original deal, even after you've made plays. It runs locally on the selected core and leaves your live position alone until you choose a practice step.

1. Pick a goal: best board, potential interruptions, cards left in hand, fewest decisions, or a turn-one win. Select a card to require it face-up on your field. Use **+ Require another** for multiple targets, including duplicate copies.
2. Leave the opponent on pass, or select one hand trap. The opponent tries it at the first opportunity. The solver also searches the same opening against a passing opponent for comparison.
3. Choose **Find combos**. The numbered tabs show up to five distinct boards with their scores. Follow **↳** to switch lines at a fork. **▶** replaces your practice position with the prompt immediately before that decision. Hand-trap practice enables manual opponent control. Use **Undo** to back up or reopen the solver to choose another branch.
4. **Save Combo** attaches the opening hand, steps and field to the deck's Combo Guides. Exact prompt checkpoints are available during this Hand Test session only.

**Search limits:** Normal search allows 100 simulations or 4 seconds per opponent scenario. Deep search allows 500 or 18 seconds. The solver samples up to 10 responses per prompt, automatically handles some choices such as zone placement, and merges similar positions. Boards are scored at a main-phase decision where you can end the turn, before End Phase effects. Scores use field presence, stats, cards in hand and estimated disruption from card scripts. A missed line does not prove a hand is unplayable.

**Sample 10 hands** runs ten additional shuffled openings (up to 16 simulations or one second each per scenario). A hit meets your selected targets or win condition; without those requirements, it improves the board score over passing. Starter and extender counts use Deck Studio roles and can overlap. With a hand trap selected, the sample also reports how many successful passive hands still found a line against it. These small samples are for comparing ideas; they cannot establish a deck's exact consistency.

## Checking a Solo opening hand

Select a replay under **Replays → Check shuffle**. For a standard shuffled Solo duel, the client saves `name.yrpX.shuffle.json` beside `name.yrpX` when the duel ends. Keep these files together. The JSON reveals both Main Decks and their entire draw order. A manual save during play omits it, as do custom starting hands and **No Shuffle** games.

The host draws a separate 32-byte seed for each Main Deck using Go's `crypto/rand`. In `go-rand-v2-chacha8-fisher-yates-v1`, teams are in turn order. For each team, copy `original`, decode `seed_hex` into a `[32]byte`, and initialize `rng := rand.New(rand.NewChaCha8(seed))` using `math/rand/v2`. For each `i` from `len(deck)-1` down to `1`, swap `deck[i]` with `deck[rng.Uint64N(uint64(i+1))]`. Index zero is drawn first. The checker compares both recomputed permutations with `top_first`, then checks the deck sizes and both five-card draws against the replay. A SHA-256 digest associates the JSON with its replay.

This checks reproducibility. A host can still choose seeds or rewrite both files. Independent verification of a remote server's fairness would require a protocol that binds the deck lists and randomness before dealing. Older replays and online recordings without those inputs cannot establish how the initial order was chosen. The core's own seed controls separate in-duel events such as dice rolls.

## Solo and online rules

**Fluorohydride (YGOPro)** is the default for all Solo formats, PvE Tower and Test Hand. Changing formats keeps the selected engine. To use EDOPro, choose **Solo → Bot Duel → Duel core → EDOPro (ocgcore64)**. If the Fluorohydride DLL or scripts are missing, install the bundled `profiles/ygopro/` folder or select EDOPro manually.

Online duels use the server's engine. The client uses the YGOPro profile for SrvPro and the EDOPro profile for Project Ignis rooms, independently of Solo settings. Puzzle scripts and legacy replay simulation use EDOPro's v11 API.

Choose **Forbidden List → 2027.01 OCG** for [Konami's January 1, 2027 limits](https://www.yugioh-card.com/japan/event/limitregulation/?list=202701). The client bundles [Fluorohydride YGOPro's `!2027.1` list](https://github.com/Fluorohydride/ygopro/blob/56eb95597cce020a32546099d88cadec50c8260d/lflist.conf#L3-L210) for Solo and Deck Editor. Solo checks copies across each player's Main, Extra and Side Decks, including alternate artworks. You can still practice with a short deck. **N/A (Unlimited)** keeps practice unrestricted.

In local Solo, two complete opening Exodia hands result in a draw under [OCG ruling 11348](https://www.db.yugioh-card.com/yugiohdb/faq_search.action?ope=5&fid=11348&request_locale=ja). This applies even if the core stops while dealing the first player's hand. Online results and previously recorded replays retain their original outcomes.

## Hosting a January 2027 OCG match

1. Select **Servers → Host → This PC · Fluorohydride (YGOPro)**. The default is **Match (Bo3)** with **2027.01 OCG**. Single games are also available.
2. Choose a TCP port (default `7911`), optionally enter a room password, and select **Create Room**. The host checks both decks under OCG Master Rule 5 with 8,000 LP, a five-card opening hand and a 180-second timer.
3. Give your opponent the reachable address, port and room password. They join using **Servers → Direct IP** with YGOPro/SrvPro compatibility enabled. Press **Start Duel** once both players are ready. Stay in the room through side decking.

Hosting starts a separate process listening on IPv4. Leaving closes it. The room is unlisted. Internet play requires a reachable TCP port or a shared VPN; the client does not change firewall or router settings. The classic protocol sends room passwords in plaintext, so use a unique room password.

**Selected server** uses the remote host's rules. SrvPro room codes cannot specify an exact dated list. EDOPro receives a list hash and must already have the matching list. Hosting on this PC enforces the selected list locally. The dedicated server uses [MyCard's room and match code](https://github.com/mycard/ygopro/tree/server) linked to the same Fluorohydride DLL and scripts as Solo.

## Fluorohydride updates

On launch, the client checks [ygopro-core](https://github.com/Fluorohydride/ygopro-core) for the latest successful `master` push build and [ygopro-scripts](https://github.com/Fluorohydride/ygopro-scripts) for the current `master` commit. The Windows x64 archive is retrieved via nightly.link and checked against the SHA-256 published by GitHub Actions before installation. Scripts come from GitHub's archive for the exact commit. If offline or the build artifact is unavailable, the installed profile remains usable.

Use **Settings → Repositories → Sync YGOPro Scripts** to update only the Lua files in `profiles/ygopro/script/`. **Sync All** also checks the YGOPro core and other repositories. Turn off **Skip client and YGOPro update checks** to enable automatic checks on launch. Manual sync works with either setting.

If a duel or hosted room has loaded the profile, downloaded files activate on the next launch, even with automatic checks disabled. The first replacement of an unmanaged script folder preserves it as `script.before-sync`; subsequent updates keep the last installed version in `script.previous`. Project Ignis scripts stay in `script/` and `repositories/delta-bagooska/script/` for EDOPro.

## Solo CPU decisions

The client pairs `edopbot v1.20.0` with a public-information tactical review layer adapted from [sts2_coaching](https://github.com/jkomiyama/sts2_coaching). EDOPBot chooses its own combos and effects. In Solo battles, the client checks command legality and looks for winning attack sequences across all seven monster zones. It keeps the bot’s choice when that still leaves enough damage to win, and can correct a premature pass, attack order, direct-attack decision, or target selection. It also guards against avoidable losses in battle.

The battle planner treats face-down defenders as unknown blockers. It recognizes piercing from Cyber End Dragon, Ancient Gear Golem and Blackwing – Bora the Spear, and two attacks from Cyber Twin Dragon and Hayabusa Knight. It considers up to two extra attacks per search. Disabled monsters lose these bonuses. Other effects, targeting restrictions, and responses can change the result.

### Practice and matches

In **Solo Mode → Bot Duel**, choose **CPU style** independently of thinking time. **Adaptive** uses the standard checks. **Aggressive** presses direct attacks, **Defensive** prioritizes protection against Nibiru, **Control** watches repeated searches, and **Combo** favors extending a line. **Competitive** combines the protection, search and opening checks. **Tournament** gives EDOPBot 3,200 ms per search and enables the extra search timing checks.

- **CPU notes** explains tactical changes in the duel log. The results screen counts EDOPBot responses, built-in responses and tactical changes. These notes describe the client's decisions; EDOPBot's internal search remains separate.
- **Hint** suggests an available Main or Battle Phase action in Solo or Test Hand. It leaves control with you.
- **Next game** continues a Solo match against the same opponent until one seat wins twice. The losing seat starts the next game. The CPU may swap up to three recognized cards between Main and Side using visible searches, summons, back-row and Graveyard plays. A human player's deck stays unchanged. **Play Again** starts a fresh series. Tower, injected hands, Dual-Control and Pass-Only Wall use their own practice flows.
- **Learn winning opening** is available after a Solo game or replay when the winner resolved at least two distinct search, draw or summon effects in their first Main Phase on turn 1 or 2. The client stores up to 128 sequences of public card IDs in `config/cpu_openings.json`. At Standard or higher the CPU can continue a matching sequence if it was about to pass and a legal starter is available. Remove that file to clear these saved openings.

The client also checks interruption timing against `chokepoints.json`, looks for another starter after a negate, and can use a lower-cost draw before committing a key search. After Maxx “C” resolves, it can keep a hand extender for later if it already has protection. Background combo discovery rotates Ash Blossom, Infinite Impermanence, Effect Veiler and Nibiru across sampled hands and credits recovery to openings that match the actions before the interruption.

### Paired CPU benchmark

With the native YGOPro core, scripts and EDOPBot installed, run from `mygo-client` in PowerShell:

```powershell
$env:EDOPROMOD_BENCH_SOLO_400MS = '1'
$env:EDOPROMOD_BENCH_MODE = 'cpu_vs_cpu'
$env:EDOPROMOD_BENCH_DECK = (Resolve-Path '../build/gframe/deck/Blue Eye.ydk').Path
$env:EDOPROMOD_BENCH_SEED = '1'
$env:EDOPROMOD_BENCH_ROUNDS = '1'
go test ./internal/duel -run '^TestSoloBot400msBenchmark$' -v -count=1
```

Each round reuses the two seeded deck orders while changing which seat starts. Search timing and later game events can vary. The output includes tactical changes, fallbacks, retries, timeouts and latency. A mirror match checks how the client and bot work together; measuring a strength gain requires comparing against another version over many matched games.

### Chain timing and public information

In Solo, the client also checks the target of Effect Veiler, Infinite Impermanence, and Called by the Grave against the current chain and the targets offered by the core. It preserves cancellations and choices that address another live chain link. The built-in fallback AI saves Called by the Grave for a matching monster in the opponent’s Graveyard. Before using its only monster for a Link-1 Summon, it looks for an unused search, draw, or banish-from-Deck effect. These decisions use visible cards and the CPU’s own options. No Slay the Spire model or Python service is required.

In Solo, the bot remembers what each opponent effect did earlier in the duel and checks the latest card revealed to it in the opponent’s hand. For example, if the opponent showed a Spell that can search the Deck, the bot can use Effect Veiler on a monster now and save Ash Blossom for the Spell. It also considers Droll & Lock Bird before another search and matches Mulcharmy effects to the predicted summon location. These predictions use public moves, card effects, and reveals addressed to the bot. A card leaving the hand or a new turn clears the hand prediction. Effect history resets each duel.

## Building from Source

### Prerequisites
- **Go 1.27+** (for `mygo-client`)
- For the Windows profile build: Git, PowerShell, MSYS2 UCRT64 GCC, CMake 3.24+, Ninja, libevent, SQLite and XZ. Install the `mingw-w64-ucrt-x86_64-` packages and add the UCRT64 `bin` folder to `PATH`.

### Build the default profile and match host

```powershell
./scripts/bundle_ygopro_core.ps1 -GameRoot ./build/gframe
```

The script checks out the pinned Fluorohydride core and scripts and the pinned MyCard server sources. CMake verifies the Lua 5.4.8 archive, builds the core DLL and `ygopro-room.exe`, and installs them together with scripts and licenses in `profiles/ygopro/`. The source build uses MyCard's server code only; both its core headers and import library come from Fluorohydride. `subprojects/ocgcore` is retained for optional legacy EDOPro builds.

### Build the MyGo GPU Client (`edopromod-mygo.exe`)
```powershell
cd mygo-client
go vet ./...
go test ./...
go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../build/edopromod-mygo.exe .
```

The suite runs on a fresh Windows checkout. Tests that need native duel engines, puzzles or replay files use the local runtime in `build/gframe` when available. The UI tests write screenshots to `build/mygo_shots`.

---

## Credits & Acknowledgements

- **Combo Solver:** The native Go implementation draws on the replay-based search and branching ideas in Guillaume Barbas's [TrainMyMat combo solver](https://github.com/guillaumebarbas/trainmymat-combo-solver/tree/9015150eccbe8db44a3f661f717bb42ebf6184ce) (AGPL-3.0). It uses the client's own duel engines, prompts and card analysis.
- **Project Ignis:** Base client, rules engine, card databases, scripts, and banlists — [EDOPro](https://github.com/edo9300/edopro), [ocgcore](https://github.com/edo9300/ygopro-core), [DeltaBagooska](https://github.com/ProjectIgnis/DeltaBagooska), [BabelCDB](https://github.com/ProjectIgnis/BabelCdb), [CardScripts](https://github.com/ProjectIgnis/CardScripts), and [LFLists](https://github.com/ProjectIgnis/LFLists).
- **Fluorohydride & YGOPro Ecosystem:** [ygopro-core](https://github.com/Fluorohydride/ygopro-core) and [ygopro-scripts](https://github.com/Fluorohydride/ygopro-scripts) for dual-core compatibility and legacy protocol heritage.
- **AI & Deck Assistant Sidecars:** [`edopbot`](https://github.com/rikimtasu/edopbot) (`edopbot`, `deckopt`, `indexer` — MIT License, see [notices/edopbot-LICENSE.txt](notices/edopbot-LICENSE.txt)).
- **Go Libraries & Fonts:** [`egoist/mygo`](https://github.com/egoist/mygo), `golang.org/x/image`, `modernc.org/sqlite`, `ebitengine/oto` & audio decoders (`go-mp3`, `oggvorbis`, `flac`), and bundled fonts (**Inter**, **BIZ UDPGothic**, **JetBrains Mono**, **Noto Sans JP**).
- **Community & QoL Inspirations:** Various UX details, streaming tools, infographic deck exports, and post-duel analytics were inspired by *Yu-Gi-Oh! Master Duel*, *YGO Omega*, *DuelingBook*, *YGOProDeck*, and *Shadowverse: Worlds Beyond*.

## License

EDOProMod is free and open-source software licensed under the **GNU Affero General Public License v3.0 or later (AGPL-3.0)** — see [LICENSE](LICENSE), [COPYING](COPYING), and [notices/](notices/).

*Yu-Gi-Oh!* is a trademark of Shueisha and Konami. This project is not affiliated with or endorsed by Project Ignis, Shueisha, or Konami.
