# EDOProMod — MyGo GPU Edition

> **Fork Notice:** **EDOProMod** is an independent, heavily modified fork of **[Project Ignis: EDOPro](https://github.com/edo9300/edopro)** (based on v41.0.2 *"Bagooska"*). It introduces a brand-new pure-Go GPU desktop client (`mygo-client` / `edopromod-mygo.exe`), built-in `edopbot` AI & Deck Assistant sidecars, SrvPro/MyCard crossplay, zero-config asset auto-sync, and extensive Deck Studio, Duel Board, Audio, and Replay overhauls while remaining powered by the Project Ignis `ocgcore` v11 duel engine.
>
> This project is **not** affiliated with or endorsed by Project Ignis, Konami, or Shueisha. Please report issues on this repository rather than upstream EDOPro channels.

---

## Major Changes vs. Vanilla EDOPro

### Pure-Go GPU Client (`edopromod-mygo.exe`)
- **Modern Responsive UI:** Built from scratch in Go (`mygo-client`) with a clean flat Nordic design system, HiDPI crisp typography (`Inter`, `JetBrains Mono`, `BIZ UDPGothic`, `Noto Sans JP`), and responsive desktop & compact layouts.
- **Native `ocgcore64.dll` Integration:** Runs official Project Ignis `ocgcore` v11 directly in-process with full support for native EDOPro and SrvPro/YGOPro compatibility wire protocols (`MSG_SELECT_UNSELECT_CARD`, `MSG_SELECT_SUM` with must-select & Ritual minimality, `MSG_SORT_CARD`/`MSG_SORT_CHAIN`, multi-zone `MSG_SELECT_PLACE`/`MSG_SELECT_DISFIELD`, double-tribute values, `MSG_BECOME_TARGET`, `MSG_BATTLE`, `MSG_SHUFFLE_SET_CARD`, and more).

### Pre-Bundled Assets & Automatic Startup Sync
- **Ready Out of the Box:** Official releases ship pre-bundled with `ocgcore64.dll`, `edopbot`/`deckopt`/`indexer`, `BabelCDB` + `DeltaBagooska` card databases, `LFLists` banlists, `CardScripts`, Canon `Puzzles`, Japanese card database overlay, starter decks, official SFX/BGM, textures, and fonts.
- **Zero-Config Pure-Go Auto-Sync:** On launch (and via **Settings → Repositories → Sync All**), `edopromod-mygo.exe` automatically checks for database, banlist, script, puzzle, and audio updates over HTTPS with ETag caching (`304 Not Modified`) — **no `git` installation required**.

### Duel Board & Gameplay Improvements
- **Shared Extra Monster Zones (EMZ):** Properly mirrors both player and opponent EMZ occupancy with `OPP` badges and accurate click/lock routing.
- **Tactical Field Readability:** Displays Link ratings (`ATK / L-N`), emerald/crimson modified ATK/DEF indicators, Pendulum Scale badges (`◇ N`), Xyz material & counter badges, and live chain-target highlights (`TGT`).
- **Upgraded Duel Prompts:** Scrollable card selection modals (so large Deck/GY/Extra searches never hide Confirm/Cancel), card names and owner/zone tags (`You · GY`, `Opp · Monster`, etc.), click-to-inspect, and full-database opcode-filtered **Announce Card** search.
- **Duel HUD & Analysis:** Structured filterable Duel Log, live LP history graph, post-duel match summary, GPU duel VFX, and a quick-search Pile Drawer for GY / Banished / Extra Deck.

### Built-in AI (`edopbot`) & Online Crossplay
- **Solo Bot Duels & Deck Assistant:** Ships with `edopbot.exe`, `deckopt.exe`, and `indexer.exe` sidecars (updated to [`rikimtasu/edopbot`](https://github.com/rikimtasu/edopbot) `v1.9.0` with `card_overrides.json`) for local AI duels, AI Auto-Build, archetype brewing, and genetic-algorithm deck optimization.
- **Independent In-App Bot Updater:** Automatically checks [`rikimtasu/edopbot`](https://github.com/rikimtasu/edopbot) GitHub Releases (and can be triggered on demand from **Settings → Built-in Bot (EDOPBot)** or the **Solo** tab) to download, SHA-256 verify, and atomically update the bot sidecars in place **without updating the main EDOProMod application version**.
- **Incremental Client Updates:** The MyGo client can check for a platform update manifest, download only changed files, verify their SHA-256 hashes, and stage application replacement for restart. After publishing a full release, maintainers can run **Actions → Publish Client Update Assets** with the earliest supported full release and current release tags to attach a cumulative changed-file package and manifest.
- **Online Lobby & SrvPro Crossplay:** Layered server list supporting both EDOPro and MyCard/SrvPro/KoishiPro servers with non-blocking ping display, room presets, direct-connect bookmarks, and waiting room controls.

### Overhauled Deck Studio, Replays & Audio
- **Deck Studio Power Tools:** Bidirectional English/Japanese card search, PSCT text highlighting, saved search presets, banlist diff viewer, opening-hand consistency calculator, deck validation, deck snapshots, deck diff, folder/tag organizer, deck notes, Test Hand mode, YDKE import/export, and PNG deck export.
- **Replays & Puzzles:** Full `.yrpX` and legacy `.yrp` (YRP1) replay playback with turn markers, seek/rewind, replay metadata notes, optional AV1/MP4 video export (`ffmpeg` / `SvtAv1EncApp`), and Canon puzzle progress tracking.
- **Pure-Go Audio Engine & Jukebox:** Supports `.ogg`, `.flac`, `.mp3`, `.wav`, and `.aiff` with custom per-event SFX overrides, per-scene BGM overrides, and an in-app BGM Jukebox.
- **Localization & Controls:** Multi-language UI (English / 日本語 / 中文) and interactive Keybind Remapper.

---

## Quick Start (Windows x64)

1. Download the latest `EDOProMod-vX.Y.Z-windows-x64.zip` from **[Releases](https://github.com/rikimtasu/edopromod/releases)**.
2. Extract the entire archive to a writable folder (for example, `C:\Games\EDOProMod`).
3. Double-click **`edopromod-mygo.exe`**.

Everything (card database, banlists, card scripts, puzzles, starter decks, audio, and `edopbot`) is pre-bundled so you can duel or build decks immediately, even offline. When online, EDOProMod quietly keeps databases and scripts up to date in the background.

---

## Tutorial: Importing Your Existing EDOPro Decks

You can bring all your existing `.ydk` decks from vanilla EDOPro (or YGOPro / Omega / Master Duel YDKE links) in seconds.

### Option A — Copy `.ydk` Files Directly (Bulk Import)
1. Locate your existing EDOPro installation folder (commonly `C:\ProjectIgnis\` or wherever you extracted EDOPro).
2. Open its **`deck`** folder — you will see your `.ydk` deck files (e.g. `Blue-Eyes.ydk`, `Branded.ydk`).
3. Copy all `.ydk` files you want into EDOProMod's **`deck`** folder next to `edopromod-mygo.exe`:
   ```text
   <Your EDOPro Folder>\deck\*.ydk  --->  <EDOProMod Folder>\deck\
   ```
4. Launch (or restart) `edopromod-mygo.exe` and open **Deck Studio** — all copied decks appear immediately in the deck dropdown and Deck Organizer.

> **Tip:** EDOProMod uses standard `.ydk` files (`#main`, `#extra`, `!side`), so decks remain 100% compatible back and forth with vanilla EDOPro.

### Option B — Import via YDKE Link (Single Deck)
1. In vanilla EDOPro (or any deck site like YGOPRODeck), copy the deck's **`ydke://...`** code to your clipboard.
2. Open **Deck Studio** in EDOProMod and click **YDKE** in the toolbar.
3. Paste the `ydke://...` string and click **Import** — then save the deck under your chosen name.

---

## Tutorial: Importing Your Existing EDOPro Card Art

By default, EDOProMod automatically downloads card artwork on demand as you browse or duel (and caches it locally in `pics/` and `pics/ocg/`). If you already have a full local card art collection from EDOPro or a custom HD/OCG art pack, copying it avoids waiting for downloads and works 100% offline.

### Supported Artwork Paths & Formats
EDOProMod loads `.jpg` and `.png` files named by each card's numeric passcode (e.g. `89631139.jpg` for *Blue-Eyes White Dragon*):

```text
<EDOProMod Folder>/
├── edopromod-mygo.exe
├── deck/                <-- Your .ydk deck files
├── pics/                <-- Standard / TCG card artwork (<passcode>.jpg or .png)
│   └── ocg/             <-- OCG / Japanese card artwork (<passcode>.jpg or .png)
└── textures/
    ├── cover.png        <-- Custom card sleeve / card back (or cover.jpg)
    └── bg.png           <-- Custom arena background
```

### Step-by-Step: Copy Standard (TCG) Card Art
1. Open your existing EDOPro folder and locate **`pics/`**.
2. Copy the image files (`*.jpg` and/or `*.png`) into EDOProMod's **`pics/`** folder:
   ```text
   <Your EDOPro Folder>\pics\*.jpg  --->  <EDOProMod Folder>\pics\
   ```
3. Launch `edopromod-mygo.exe`. EDOProMod automatically reads from `pics/` first and only fetches from the network if a card image is missing locally.

### Step-by-Step: Import OCG / Japanese Artwork
1. Copy your OCG artwork files (`<passcode>.jpg` or `<passcode>.png`) into:
   ```text
   <EDOProMod Folder>\pics\ocg\
   ```
2. Open **Settings** in EDOProMod and toggle **Prefer OCG Artwork** **ON**, then click **Save**.
3. When **Prefer OCG Artwork** is enabled, EDOProMod checks `pics/ocg/` first and falls back to `pics/` for any cards without an OCG image.

### Custom Card Sleeves & Backgrounds
- **In-App Picker:** Open **Settings** and select any `.png` or `.jpg` via **Custom Card Back** or **Custom Background**.
- **Manual Drop-In:** Replace `textures/cover.png` (or `textures/cover.jpg`) for the default card back, or `textures/bg.png` for the default background.

---

## Building from Source

### Prerequisites
- **Go 1.27+** (for `mygo-client`)
- **Meson + Ninja + C++20 compiler** (optional, only if rebuilding `ocgcore64.dll` or the legacy C++ `gframe` client)

### Build the MyGo GPU Client (`edopromod-mygo.exe`)
```powershell
cd mygo-client
go test ./internal/...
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
