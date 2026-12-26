# EDOProMod — MyGo GPU Edition

> **Fork Notice:** **EDOProMod** is an independent, heavily modified fork of **[Project Ignis: EDOPro](https://github.com/edo9300/edopro)** (based on v41.0.2 *"Bagooska"*). It introduces a pure-Go GPU desktop client (`mygo-client` / `edopromod-mygo.exe`), built-in `edopbot` AI & Deck Assistant sidecars, dual-core (`ocgcore` v11 & Fluorohydride) support, SrvPro/MyCard/WebSocket crossplay, zero-config asset auto-sync, and major Deck Studio, Duel Board, Audio, and Replay overhauls.
>
> This project is **not** affiliated with or endorsed by Project Ignis, Konami, or Shueisha. Please report issues on this repository rather than upstream EDOPro channels.

---

## Key Highlights vs. Vanilla EDOPro

- **Pure-Go GPU Client & Home Dashboard:** Rebuilt desktop client (`edopromod-mygo.exe`) with a responsive HiDPI UI, Home dashboard (quick deck switcher, 1-click **Test Hand**, session stats, recent matches & replays), and in-process dual-core support (`ocgcore64.dll` v11 + Fluorohydride `ygopro-core`).
- **Modern Duel Board, Streaming Mode & OBS Overlays:** 3D perspective field with custom playmats, readable effect prompts with inline card text, global **Card Art Lightbox** (`Full Card` / `Full Art` + zoom), detailed post-duel summary, **Streaming Mode** (`Playmaker` / `Challenger` privacy aliases), and built-in OBS browser sources (`/overlay`, `/live`, `/deck`).
- **Overhauled Deck Studio & Infographic Export:** Bilingual EN/JP search, PSCT highlighting, banlist diff & auto-fill, opening-hand calculator, Test Hand sandbox, YDKE import/export, and rich **infographic PNG decklists** (header stats, banlist badges, and grouped card text sidebar).
- **Built-in AI (`edopbot`) & Online Crossplay:** Bundled `edopbot` / `deckopt` / `indexer` sidecars for solo AI duels and deck optimization, plus full EDOPro Host Room parity and crossplay across EDOPro, SrvPro/MyCard, KoishiPro, and WebSocket servers.
- **Replays, Highlights & Pure-Go Audio:** `.yrpX` / `.yrp` / `.yrp3d` playback with a **Bottom Replay Dock**, auto-bookmarked **Replay Highlights**, heuristic **Replay Coach**, optional AV1/MP4 video export, and gapless crossfaded BGM + Jukebox.
- **Zero-Config Assets & Self-Updating:** Pre-bundled databases (`BabelCDB` + `DeltaBagooska`), scripts, banlists, puzzles, audio, and fonts with ETag background sync, independent `edopbot` updates, and resilient delta client updates.

<details>
<summary><strong>Full Technical Feature Breakdown</strong></summary>

### Pure-Go GPU Client & Home Dashboard
- **Home:** Switch between saved decks, test a hand, review recent matches and replays, or reset the session record. The layout adapts to narrow windows and supports English, 日本語, and 中文.
- **Dual-Core & Protocol Coverage:** Local play defaults to Fluorohydride (`ygopro-core`), with Project Ignis `ocgcore64.dll` (v11) available as an alternative. The client supports native EDOPro and SrvPro/YGOPro wire protocols (`MSG_SELECT_UNSELECT_CARD`, `MSG_SELECT_SUM` with must-select & Ritual minimality, `MSG_SORT_CARD`/`MSG_SORT_CHAIN`, multi-zone `MSG_SELECT_PLACE`/`MSG_SELECT_DISFIELD`, double-tribute values, `MSG_BECOME_TARGET`, `MSG_BATTLE`, `MSG_SHUFFLE_SET_CARD`).
- **Hardened Online Stability:** Duel state updates are serialized onto the UI thread with automatic crash log capture, non-blocking rematch/lobby handshakes, and perspective-accurate player name mapping.

### Hosting and quick settings
- **Host Online Room** defaults to a direct-IP Fluorohydride match on this PC. Select **Selected server** to use a public server's room creation protocol and options.
- **Quick Settings (`system.conf`):** Scope labels, hide archetypes/passcodes, WindBot MR filtering, UI scale (%), skin selector & reload, hide hands in replays, ignore deck edit limits, clear-deck confirmation, mute opponents/spectators, quick animations, 3D vs. top-down field, aspect locks, right-aligned phase buttons, auto chain order, auto placement (+ randomize), fake delay, and automatic RPS.

### Duel Board, Streaming & Post-Duel Summary
- **3D Perspective Field & Lightbox:** Custom playmats, shared EMZ with `OPP` badges, Link ratings (`ATK / L-N`), modified ATK/DEF colors, Pendulum Scales (`◇ N`), Xyz material/counter badges, chain-target (`TGT`) highlights, formatted effect prompts with inline card text, and a global **Card Art Lightbox** (`Full Card` / `Full Art`, zoom, scrollable text).
- **Streaming Mode & Local OBS Server:** Toggle **Streaming Mode** in Settings or the In-Match Settings menu to mask player names with lore-friendly aliases (`Playmaker` / `Challenger`) across the duel HUD, Home, and OBS routes. Built-in local HTTP server serves `/overlay` (card spotlight), `/live` (HUD bar, LP, phase, turn, chain badge), and `/deck` (current decklist).
- **Result Screen & Duel HUD:** Plain-English match outcome, win reason, duration, Max Chain, resource/LP breakdowns, Match Highlights, head-to-head stat bars, MVP spotlight, clickable Key Cards, filterable Duel Log, live LP graph, Pile Drawer, and `Enter`-to-send chat.

### Built-in AI (`edopbot`), Crossplay & Updaters
- **Solo AI & Deck Assistant:** Ships with `edopbot.exe`, `deckopt.exe`, and `indexer.exe` ([`rikimtasu/edopbot`](https://github.com/rikimtasu/edopbot)) for local duels, AI Auto-Build, archetype brewing, and genetic-algorithm deck optimization.
- **Independent Bot & Delta Client Updaters:** Updates `edopbot` sidecars in place from `rikimtasu/edopbot` Releases (SHA-256 verified) and downloads incremental client delta packages from `rikimtasu/edopromod` with automatic GitHub web-route fallback when API rate limits (`HTTP 403/429`) occur.
- **Online Lobby & Crossplay:** Layered server list supporting EDOPro, SrvPro/MyCard, KoishiPro, and WebSocket (`ws://` / `wss://`) servers with non-blocking ping display, room presets, and direct-connect bookmarks.

### Deck Studio, Replays & Audio
- **Deck Studio:** Bidirectional EN/JP search, PSCT highlighting, saved presets, banlist diff viewer, `Trim & Fill (40)` / `Fill Deck`, opening-hand consistency calculator, validation, snapshots, deck diff, folder/tag organizer, notes, Test Hand sandbox (with in-match return to Deck Builder), YDKE import/export, and **infographic PNG decklist export** (deck stats banner, banlist limit badges, and grouped card list sidebar).
- **Replays & Audio:** `.yrpX` / `.yrp` / `.yrp3d` playback with a Bottom Replay Dock (`0.5x–4x`, timeline scrubber, turn markers, auto-bookmarked **Replay Highlights** for high chains/big LP swings/boss summons, **Replay Coach**, **Practice Deck**), optional AV1/MP4 export (`ffmpeg` / `SvtAv1EncApp`), Canon puzzle progress, and streaming `.ogg`/`.flac`/`.mp3`/`.wav`/`.aiff` audio with ~333ms smoothstep BGM crossfade and **`Stick to BGM`** Jukebox lock.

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
2. Open **Deck Studio** in EDOProMod, click **YDKE**, paste the link, and click **Import**.

---

## Tutorial: Importing Your Existing EDOPro Card Art

EDOProMod downloads card artwork on demand and caches it locally in `pics/` and `pics/ocg/`. To use an existing local art pack offline:

```text
<EDOProMod Folder>/
├── edopromod-mygo.exe
├── deck/                <-- Your .ydk deck files
├── pics/                <-- Standard / TCG card artwork (<passcode>.jpg or .png)
│   ├── art/             <-- Optional cropped / full-art illustrations for Lightbox Full Art mode
│   └── ocg/             <-- OCG / Japanese card artwork (<passcode>.jpg or .png)
└── textures/
    ├── cover.png        <-- Custom card sleeve / card back (or cover.jpg)
    └── bg.png           <-- Custom arena background / playmat
```

1. Copy your EDOPro `pics\*.jpg` / `*.png` files into `<EDOProMod Folder>\pics\`.
2. For OCG/Japanese artwork, copy files into `<EDOProMod Folder>\pics\ocg\` and enable **Prefer OCG Artwork** in **Settings**.
3. Custom card backs, backgrounds, and playmats can also be picked directly inside **Settings**.

---

## Checking a Solo opening hand

Select a replay under **Replays → Check shuffle**. For a standard shuffled Solo duel, the client saves `name.yrpX.shuffle.json` beside `name.yrpX` when the duel ends. Keep these files together. The JSON reveals both Main Decks and their entire draw order. A manual save during play omits it, as do custom starting hands and **No Shuffle** games.

The host draws a separate 32-byte seed for each Main Deck using Go's `crypto/rand`. In `go-rand-v2-chacha8-fisher-yates-v1`, teams are in turn order. For each team, copy `original`, decode `seed_hex` into a `[32]byte`, and initialize `rng := rand.New(rand.NewChaCha8(seed))` using `math/rand/v2`. For each `i` from `len(deck)-1` down to `1`, swap `deck[i]` with `deck[rng.Uint64N(uint64(i+1))]`. Index zero is drawn first. The checker compares both recomputed permutations with `top_first`, then checks the deck sizes and both five-card draws against the replay. A SHA-256 digest associates the JSON with its replay.

This checks reproducibility. A host can still choose seeds or rewrite both files. Independent verification of a remote server's fairness would require a protocol that binds the deck lists and randomness before dealing. Older replays and online recordings without those inputs cannot establish how the initial order was chosen. The core's own seed controls separate in-duel events such as dice rolls.

## Solo and online rules

**Fluorohydride (YGOPro)** is the default for all Solo formats, PvE Tower and Test Hand. Changing formats keeps the selected engine. To use EDOPro, choose **Solo → Bot Duel → Duel core → EDOPro (ocgcore64)**. If the Fluorohydride DLL or scripts are missing, install the bundled `profiles/ygopro/` folder or select EDOPro manually.

Online duels use the server's engine. The client uses the YGOPro profile for SrvPro and the EDOPro profile for Project Ignis rooms, independently of Solo settings. Puzzle scripts and legacy replay simulation use EDOPro's v11 API.

Choose **Forbidden List → 2027.01 OCG** for [Konami's January 1, 2027 limits](https://www.yugioh-card.com/japan/event/limitregulation/?list=202701). Solo checks copies across each player's Main, Extra and Side Decks, including alternate artworks. You can still practice with a short deck. **N/A (Unlimited)** keeps practice unrestricted. The list is bundled with the client and also appears in Deck Editor.

In local Solo, two complete opening Exodia hands result in a draw under [OCG ruling 11348](https://www.db.yugioh-card.com/yugiohdb/faq_search.action?ope=5&fid=11348&request_locale=ja). This applies even if the core stops while dealing the first player's hand. Online results and previously recorded replays retain their original outcomes.

## Hosting a January 2027 OCG match

1. Select **Servers → Host → This PC · Fluorohydride (YGOPro)**. The default is **Match (Bo3)** with **2027.01 OCG**. Single games are also available.
2. Choose a TCP port (default `7911`), optionally enter a room password, and select **Create Room**. The host checks both decks under OCG Master Rule 5 with 8,000 LP, a five-card opening hand and a 180-second timer.
3. Give your opponent the reachable address, port and room password. They join using **Servers → Direct IP** with YGOPro/SrvPro compatibility enabled. Press **Start Duel** once both players are ready. Stay in the room through side decking.

Hosting starts a separate process listening on IPv4. Leaving closes it. The room is unlisted. Internet play requires a reachable TCP port or a shared VPN; the client does not change firewall or router settings. The classic protocol sends room passwords in plaintext, so use a unique room password.

**Selected server** uses the remote host's rules. SrvPro room codes cannot specify an exact dated list. EDOPro receives a list hash and must already have the matching list. Hosting on this PC enforces the selected list locally. The dedicated server uses [MyCard's room and match code](https://github.com/mycard/ygopro/tree/server) linked to the same Fluorohydride DLL and scripts as Solo.

## Fluorohydride updates

On launch, the client checks [ygopro-core](https://github.com/Fluorohydride/ygopro-core) for the latest successful `master` push build and [ygopro-scripts](https://github.com/Fluorohydride/ygopro-scripts) for the current `master` commit. The Windows x64 archive is retrieved via nightly.link and checked against the SHA-256 published by GitHub Actions before installation. Scripts come from GitHub's archive for the exact commit. If offline or the build artifact is unavailable, the installed profile remains usable.

Updates install under `profiles/ygopro/`. If a duel or hosted room has loaded the profile, pending files activate on the next launch. The first script replacement preserves the old folder as `script.before-sync`. Use **Settings → Repositories → Sync All** to check manually. The update preference in Settings also controls automatic YGOPro checks. Project Ignis scripts stay in the separate `script/` folder for EDOPro compatibility.

## Solo CPU decisions

The client adapts the legal-action ranking and visible combat features from [sts2_coaching](https://github.com/jkomiyama/sts2_coaching) to local Yu-Gi-Oh! battle prompts. EDOPBot still chooses its own effects and combos. The client checks battle command legality, looks for a missed direct finish when the bot passes, and reviews the actual target choices for lethal damage or avoidable losses. These estimates use visible battle stats; effects and responses can change the result. No Slay the Spire model or Python service is required.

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
go test ./internal/audio ./internal/data ./internal/i18n
go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../build/edopromod-mygo.exe .
```

---

## Credits & Acknowledgements

- **Project Ignis:** Base client, rules engine, card databases, scripts, and banlists — [EDOPro](https://github.com/edo9300/edopro), [ocgcore](https://github.com/edo9300/ygopro-core), [DeltaBagooska](https://github.com/ProjectIgnis/DeltaBagooska), [BabelCDB](https://github.com/ProjectIgnis/BabelCdb), [CardScripts](https://github.com/ProjectIgnis/CardScripts), and [LFLists](https://github.com/ProjectIgnis/LFLists).
- **Fluorohydride & YGOPro Ecosystem:** [ygopro-core](https://github.com/Fluorohydride/ygopro-core) and [ygopro-scripts](https://github.com/Fluorohydride/ygopro-scripts) for dual-core compatibility and legacy protocol heritage.
- **AI & Deck Assistant Sidecars:** [`edopbot`](https://github.com/rikimtasu/edopbot) (`edopbot`, `deckopt`, `indexer` — MIT License, see [notices/edopbot-LICENSE.txt](notices/edopbot-LICENSE.txt)).
- **Go Libraries & Fonts:** [`egoist/mygo`](https://github.com/egoist/mygo), `golang.org/x/image`, `modernc.org/sqlite`, `ebitengine/oto` & audio decoders (`go-mp3`, `oggvorbis`, `flac`), and bundled fonts (**Inter**, **BIZ UDPGothic**, **JetBrains Mono**, **Noto Sans JP**).
- **Community & QoL Inspirations:** Various UX details, streaming tools, infographic deck exports, and post-duel analytics were inspired by *Yu-Gi-Oh! Master Duel*, *YGO Omega*, *DuelingBook*, *YGOProDeck*, and *Shadowverse: Worlds Beyond*.

## License

EDOProMod is free and open-source software licensed under the **GNU Affero General Public License v3.0 or later (AGPL-3.0)** — see [LICENSE](LICENSE), [COPYING](COPYING), and [notices/](notices/).

*Yu-Gi-Oh!* is a trademark of Shueisha and Konami. This project is not affiliated with or endorsed by Project Ignis, Shueisha, or Konami.
