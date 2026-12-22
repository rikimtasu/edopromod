# EDOProMod — MyGo GPU Edition

> **Fork Notice:** **EDOProMod** is an independent, heavily modified fork of **[Project Ignis: EDOPro](https://github.com/edo9300/edopro)** (based on v41.0.2 *"Bagooska"*). It introduces a pure-Go GPU desktop client (`mygo-client` / `edopromod-mygo.exe`), built-in `edopbot` AI & Deck Assistant sidecars, dual-core (`ocgcore` v11 & Fluorohydride) support, SrvPro/MyCard/WebSocket crossplay, zero-config asset auto-sync, and major Deck Studio, Duel Board, Audio, and Replay overhauls.
>
> This project is **not** affiliated with or endorsed by Project Ignis, Konami, or Shueisha. Please report issues on this repository rather than upstream EDOPro channels.

---

## Major Changes vs. Vanilla EDOPro

### Pure-Go GPU Client (`edopromod-mygo.exe`)
- **Modern Responsive UI:** Built from scratch in Go (`mygo-client`) with a flat Nordic design system, HiDPI typography (`Inter`, `JetBrains Mono`, `BIZ UDPGothic`, `Noto Sans JP`), live local clock in the top bar and duel HUD, and responsive desktop & compact layouts.
- **Dual-Core Engine Integration:** Runs official Project Ignis `ocgcore64.dll` (v11) in-process alongside optional Fluorohydride (`ygopro-core`) core support, with full coverage of native EDOPro and SrvPro/YGOPro compatibility wire protocols (`MSG_SELECT_UNSELECT_CARD`, `MSG_SELECT_SUM` with must-select & Ritual minimality, `MSG_SORT_CARD`/`MSG_SORT_CHAIN`, multi-zone `MSG_SELECT_PLACE`/`MSG_SELECT_DISFIELD`, double-tribute values, `MSG_BECOME_TARGET`, `MSG_BATTLE`, `MSG_SHUFFLE_SET_CARD`, and more).
- **Hardened Online Stability:** Online duel state updates are serialized onto the UI thread with automatic crash log capture, non-blocking rematch/lobby handshakes, and perspective-accurate player name mapping.

### Full EDOPro Host Room & Quick Settings Parity
- **3-Tab Host Room Modal (`Duel` | `Deck Options` | `Custom Rule`):**
  - **Duel:** Banlist, Allowed Cards, Team1 vs. Team2 / Best of / Relay, Master Rule presets, `TCG SEGOC Rulings`, `Host Port`, Deck Check/Shuffle toggles, LP/Hand/Draw/Time, Notes/Password, and an expandable **`Extra Rules`** picker (`Sealed`, `Booster Draft`, `Concentration`, `Dimension`, `Turbo`, `Command`, `Skill Cards`, `Deck Master`, `Action Duel`).
  - **Deck Options:** Dedicated Min/Max Main (`40–60`), Extra (`0–15`), and Side (`0–15`) limits plus deck validation toggles.
  - **Custom Rule:** All **32** EDOPro `==Game rules==` bitmask checkboxes (including `Normal Summon in face-up Defense position`) and all **5** `==Card Type filter==` checkboxes (`No Fusion`, `No Synchro`, `No Xyz`, `No Pendulum`, `No Link`), synced with Master Rule presets and saved room presets.
- **Quick Settings (Client & Duel Options):** Persisted in `system.conf`, including scope labels, hide archetypes/passcodes, filter WindBots by Master Rule, UI scale (%), skin selector & reload, hide hands in replays, ignore deck edit limitations, disable update checks, clear-deck confirmation dialog, mute opponents/spectators, quick animations, top-down vs. 3D field view, aspect ratio locks, right-aligned phase buttons, hide chain buttons, automatic chain link order, dotted lines, automatic monster/Spell-Trap placement (+ randomize), fake delay, and automatic RPS.

### Duel Board, Prompts, Lightbox & Post-Duel Summary
- **3D Perspective Field & Custom Playmats:** Restored 3D perspective duel board with custom playmat image support, shared Extra Monster Zones (EMZ) with `OPP` badges, Link ratings (`ATK / L-N`), modified ATK/DEF colors, Pendulum Scale badges (`◇ N`), Xyz material & counter badges, and live chain-target highlights (`TGT`).
- **Clearer Prompts & Action Banners:** Enlarged top-left action spotlight and chain stack overlay; readable effect activation prompts (formatted with exact card names and zone labels instead of raw `%ls` placeholders) with an inline scrollable card text preview right beside the card art.
- **Global Card Art Lightbox:** Click any card art anywhere (Deck Studio, Duel Inspector, Pile Drawer, Effect Prompts, or Result Screen) to open an enlarged viewer with **`Full Card` / `Full Art`** toggle, **`Zoom +/-`**, and a matching-height scrollable **Card Text & Stats** side panel.
- **Detailed Scrollable Result Screen:** Shows plain-English match outcome, win reason, played duration (`MM:SS`), Max Chain, side-by-side player resource/LP breakdowns, **Match Highlights** (biggest LP swing, longest chain, negates, deciding play), head-to-head stat bars, MVP spotlight, and clickable 2-column Key Cards.
- **Duel HUD & Chat:** Structured filterable Duel Log, live LP history graph, quick-search Pile Drawer (GY / Banished / Extra), and `Enter`-to-send in both Duel Chat and Online Lobby Chat.

### Built-in AI (`edopbot`) & Online Crossplay
- **Solo Bot Duels & Deck Assistant:** Ships with `edopbot.exe`, `deckopt.exe`, and `indexer.exe` sidecars ([`rikimtasu/edopbot`](https://github.com/rikimtasu/edopbot) `v1.10.0`) for local AI duels, AI Auto-Build, archetype brewing, and genetic-algorithm deck optimization.
- **Independent In-App Bot Updater:** Checks [`rikimtasu/edopbot`](https://github.com/rikimtasu/edopbot) GitHub Releases (on startup or via **Settings → Built-in Bot (EDOPBot)**) to download, SHA-256 verify, and atomically update the bot sidecars in place without updating the main client version.
- **Incremental Client Updates:** Checks for a platform update manifest, downloads only changed files, verifies SHA-256 hashes, and stages replacement on restart. Maintainers can run **Actions → Publish Client Update Assets** to publish cumulative delta packages.
- **Online Lobby & Crossplay:** Layered server list supporting EDOPro, SrvPro/MyCard, KoishiPro, and WebSocket (`ws://` / `wss://`) servers with non-blocking ping display, auto-refresh on room exit, room presets, and direct-connect bookmarks.

### Overhauled Deck Studio, Replays & Audio
- **Deck Studio Power Tools:** Bidirectional English/Japanese card search, PSCT text highlighting, saved search presets, banlist diff viewer, **`Trim & Fill (40)` / `Fill Deck`** auto-filler when switching banlists, opening-hand consistency calculator, deck validation, snapshots, deck diff, folder/tag organizer, deck notes, Test Hand sandbox, YDKE import/export, and PNG deck export.
- **Replays & Bottom Replay Dock:** Supports `.yrpX`, legacy `.yrp` (YRP1), and `.yrp3d` replays with a full-width **Bottom Replay Dock** (transport buttons, speed `0.5x–4x`, interactive timeline scrubber, clickable turn markers, heuristic **Replay Coach**, and **Practice Deck**), replay metadata notes, optional AV1/MP4 video export (`ffmpeg` / `SvtAv1EncApp`), and Canon puzzle progress tracking.
- **Pure-Go Audio Engine & Jukebox:** Streaming `.ogg`, `.flac`, `.mp3`, `.wav`, and `.aiff` playback with ~333ms smoothstep S-curve BGM loop crossfade, persistent **`Stick to BGM`** lock in the Jukebox, custom per-event SFX overrides, and per-scene BGM overrides.
- **Pre-Bundled Assets & Auto-Sync:** Ships pre-bundled with `ocgcore64.dll`, `edopbot`/`deckopt`/`indexer`, `BabelCDB` + `DeltaBagooska` databases, `LFLists` banlists, `CardScripts`, Canon `Puzzles`, Japanese DB overlay, starter decks, audio, textures, and fonts, with zero-config HTTPS ETag auto-sync (`304 Not Modified`) and multi-language UI (English / 日本語 / 中文).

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

## Building from Source

### Prerequisites
- **Go 1.27+** (for `mygo-client`)
- **Meson + Ninja + C++20 compiler** (optional, only if rebuilding `ocgcore64.dll` or the legacy C++ `gframe` client)

### Build the MyGo GPU Client (`edopromod-mygo.exe`)
```powershell
cd mygo-client
go vet ./...
go test ./internal/audio ./internal/data ./internal/i18n
go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../build/edopromod-mygo.exe .
```

### Build `ocgcore` / Legacy C++ Client (Optional)
```powershell
meson setup build
ninja -C build
```

---

## Credits & License

- **Upstream Engine & Base Client:** [Project Ignis: EDOPro](https://github.com/edo9300/edopro), [ocgcore](https://github.com/edo9300/ygopro-core), [CardScripts](https://github.com/ProjectIgnis/CardScripts), [BabelCDB](https://github.com/ProjectIgnis/BabelCdb), and [LFLists](https://github.com/ProjectIgnis/LFLists).
- **AI & Deck Assistant Sidecar:** `edopbot` (MIT License — see [notices/edopbot-LICENSE.txt](notices/edopbot-LICENSE.txt)).
- **License:** EDOProMod is free and open-source software licensed under the **GNU Affero General Public License v3.0 or later (AGPL-3.0)** (see [LICENSE](LICENSE), [COPYING](COPYING), and [notices/](notices/)).

Yu-Gi-Oh! is a trademark of Shueisha and Konami. This project is not affiliated with or endorsed by Shueisha or Konami.
