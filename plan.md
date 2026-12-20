# EDOProMod (`rikimtasu/edopromod`) — Master Implementation Plan

**Base Repository:** `https://github.com/rikimtasu/edopromod` (fork of `https://github.com/edo9300/edopro`, v41.0.2 "Bagooska")  
**License:** AGPL-3.0 / GPL-3.0 (`edopbot` is MIT — one-way compatible; retain MIT notice).  
**Branding Requirement:** Replace the official EDOPro app icon (`LogicalNonsense`, all rights reserved for official builds only).

---

## Architecture & Branch Strategy

- `origin`: `https://github.com/rikimtasu/edopromod.git`
- `upstream`: `https://github.com/edo9300/edopro.git`
- Integration branch: `mod-main` (branched from `origin` default branch; periodically rebased/merged from `upstream/master`)
- Feature branches:
  - `feat/nordic-ui` — Nordic skin, 9-slice rounded widgets, HiDPI scaling, hover previews
  - `feat/fonts-jp` — Native OS font picker, Google Fonts bundle, Japanese `.cdb` hot-reload, UAX #14 CJK line wrapping
  - `feat/perf` — SQLite FTS5 search, async card-art decode + PBO upload budget, R8/A8 CJK glyph atlas, dirty-rect UI, async repo sync
  - `feat/edopbot` — Managed `edopbot` sidecar, Solo / Bot Duel UI, `-autobuild`, automatic `indexer` sync
  - `feat/srvpro-crossplay` — Layered `srvpro` server list, non-blocking TCP RTT + HTTP delay/jitter monitor, C++ `srvpro` wire shim

---

## Phase 1 — Repo Bootstrap & Build Baseline
- [x] Run `.\bootstrap.ps1` in `D:\Documents\edopromod` to initialize Git, attach `origin` and `upstream`, and check out `mod-main`.
- [x] Verify build prerequisites on Windows (Visual Studio / MSVC or MinGW-w64, Meson, Ninja, Premake5, Go 1.27+ for `edopbot` sidecar).
- [x] Run a clean baseline build of `edopro` (`meson setup build` / `ninja -C build`) and verify launch.
- [x] Replace official app icon assets with custom EDOProMod branding.
- [x] Push `mod-main` + `PLAN.md` to `origin`.

---

## Phase 2 — Nordic Theme, Visual Overhaul, Typography & Japanese Card Text
### 2.1 Nordic Theme (`EliverLara/Nordic`)
- [x] Create `skin/Nordic/skin.xml` mapping Irrlicht `EGDC_*` color slots:
  - Canvas / Inputs (`EGDC_APP_WORKSPACE`, `EGDC_EDITABLE`): `#2E3440` (`nord0`)
  - Panels / Tooltips (`EGDC_WINDOW`, `EGDC_3D_FACE`, `EGDC_TOOLTIP_BACKGROUND`): `#3B4252` (`nord1`)
  - Hover / Active Tab (`EGDC_ACTIVE_CAPTION`): `#434C5E` (`nord2`)
  - Borders / Dividers / Scrollbar (`EGDC_3D_SHADOW`, `EGDC_INACTIVE_BORDER`, `EGDC_SCROLLBAR`): `#4C566A` (`nord3`)
  - Primary Text (`EGDC_BUTTON_TEXT` / card text): `#ECEFF4` (`nord6`) / `#D8DEE9` (`nord4`)
  - Muted Text (`EGDC_GRAY_TEXT`): `#8E95A4`
  - Focus / Selection (`EGDC_HIGH_LIGHT`, `EGDC_ACTIVE_BORDER`, `EGDC_FOCUSED_EDITABLE`): `#88C0D0` (`nord8`), text `#2E3440` (`nord0`)
  - Semantic Badges (Banlist / Ping / Status): `#BF616A` (`nord11`), `#EBCB8B` (`nord13`), `#A3BE8C` (`nord14`)
- [x] Override Irrlicht 3D bevel drawing (`draw3DRectangle`, `draw3DButtonPane*`) with 9-slice rounded-rect textures (6–8px radius, 1px `nord3` border, `nord8` focus ring).
- [x] Add HiDPI scaling (`GetDpiForWindow` on Windows, Wayland/`GDK_SCALE` on Linux, backing scale on macOS).
- [x] Keep 2D GUI passes pixel-snapped with MSAA disabled so small card text stays sharp.
- [x] Add card hover preview elevation + Nord Aurora banlist status badges.

### 2.2 Google Fonts Bundle & Native OS Font Picker
- [x] Bundle OFL Google Fonts under `fonts/`:
  - Latin UI & EN Card Text: `Inter-Regular.ttf` (alt: `IBMPlexSans-Regular.ttf`)
  - Japanese CJK Card Text: `BIZUDPGothic-Regular.ttf` + `NotoSansJP-Regular.otf` fallback (covers rare kanji and `①`–`⑩`)
  - Monospace (ATK/DEF/LP/Timer/Ping): `JetBrainsMono-Medium.ttf` (alt: `IBMPlexMono-Medium.ttf`)
- [x] Set default `config/system.conf` font stack (`textfont`, `fallbackFonts`, `numfont`).
- [x] Implement native OS font enumerator returning `(display_name, file_path, face_index)` for FreeType (`FT_New_Face`):
  - Windows: DirectWrite (`IDWriteFactory::GetSystemFontCollection`)
  - Linux: Fontconfig (`FcFontList` + `FcLangSet`)
  - macOS: CoreText (`CTFontCollectionCreateFromAvailableFonts`)
- [x] Wire in-game Settings font dropdown + live preview to EDOPro's hot font-reload (`R` path).

### 2.3 Japanese Card Text Support
- [x] Add auto-updating Japanese language repo entry (`"is_language": true`, `"language": "ja"`, stored in `config/languages/ja/`) backed by `mycard/ygopro-database` / `moecube/ygopro-database` `.cdb` + `strings.conf`.
- [x] Implement UAX #14 / Kinsoku Shori line-breaking in `CGUITTFont` (allow CJK breaks; forbid line-start `。、」』）！？・` and line-end `「『（`).
- [x] Verify UTF-8 -> UTF-16 surrogate pair conversion on Windows (`wchar_t`).
- [x] Implement hot language switching (reload `DataManager` text tables + `strings.conf` and reorder `BIZUDPGothic` to front without touching `ocgcore` / card stats).
- [x] Test IME input (and add passcode/romaji fallback search in deck editor).

---

## Phase 3 — Performance Overhaul ("100x Faster" on Real Hotspots)
- [ ] **Deck editor search (10x–100x)**: Build in-memory SQLite FTS5 / trigram index on load, use prepared statements, and move search queries off the UI thread with debouncing.
- [ ] **Card art pipeline (10x–50x responsiveness)**: Add bounded async file-read + SIMD decode (`libjpeg-turbo` / SIMD PNG) worker pool, pre-scaled deck thumbnail cache, MB-capped LRU texture cache, and a 2–4ms/frame PBO GPU upload budget.
- [ ] **CJK font atlas (10x–100x layout, 4x less VRAM)**: Switch glyph atlas to single-channel R8/A8 shelf packing, pre-warm ASCII/kana/joyo kanji in background, and cache shaped/wrapped line layouts per `(passcode, font_size)`.
- [ ] **UI rendering (2x–10x)**: Add dirty-rect/damage tracking for static panels, consolidate UI/attribute/type icons into a texture atlas, and cap idle/unfocused menu FPS.
- [ ] **Startup (3x–10x)**: Render main menu immediately; defer `RepoManager` Git/HTTP checks to background threads with cached local SHAs.
- [ ] Keep `ocgcore` Lua execution untouched to preserve full ruling and wire compatibility.

---

## Phase 4 — Built-in `edopbot` Integration (`rikimtasu/edopbot`)
- [ ] Build/stage `edopbot` and `indexer` binaries (plus optional `deckopt`; omit `edopgui` to save size and avoid WebView2/WebKitGTK deps).
- [ ] Add **Solo / Bot Duel** menu UI:
  - Local `.ydk` deck picker (`deck/`)
  - **Autobuild** query input (`-autobuild "<DeckType>" -format <tcg|ocg|md|none>`)
  - Turn-order toggle (`-go-first`)
  - Difficulty slider mapped to `-think` (`100ms` / `400ms` / `1200ms`)
- [ ] Implement managed loopback sidecar launcher:
  - Bind internal LAN host strictly to `127.0.0.1:0` (OS ephemeral port) with random `-pass`.
  - Spawn `edopbot` with `CREATE_NO_WINDOW` attached to a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) or POSIX process group.
  - Pipe `stdout`/`stderr` for in-game error reporting; auto-start duel on `CTOS_HS_READY`.
- [ ] Point `edopbot` directly at EDOPro's live `repositories/` (`-cdb`, `-scripts`, `-lflists`)—do not duplicate card DBs.
- [ ] Auto-run `indexer` in the background whenever `cards.cdb` or `CardScripts` updates to refresh `card_index.db`.

---

## Phase 5 — `srvpro` Server List, Ping/Delay Display & Crossplay Shim
### 5.1 Layered Server List (`config/configs.json`)
- [ ] Extend `servers` schema with backward-compatible fields: `protocol` (`"srvpro" | "edopro"`), `pinned_top` (`bool`), `roomlist_type` (`"http_srvpro" | "ws_srvpro" | "preset_only"`).
- [ ] Sort `pinned_top` / `srvpro` servers above stock ProjectIgnis servers with clear protocol badges.
- [ ] Add defensive `srvpro` `/api/getrooms` parser (handle `roomid` string, `needpass` string `"true"`/`"false"` vs bool, HTTP 200 `"密码错误"` detection, and fallback quick-join rule builder for `M#`, `T#`, `AI#`, `LP`, `TM`, `MR` tokens).

### 5.2 Non-Blocking Ping & Delay Display
- [ ] Add single background `std::jthread` pinger (refreshes every 15–30s when lobby is open, pauses in-duel):
  - Non-blocking TCP `connect()` RTT to `duelport` (2–3s timeout, `SO_ERROR == 0`, immediate close).
  - 5-sample ring buffer per server for EWMA RTT + jitter (`mean |s[i] - s[i-1]|`).
  - `libcurl` TTFB (`CURLINFO_STARTTRANSFER_TIME_T`) on `/api/getrooms` for HTTP API delay.
- [ ] Publish metrics via atomics/mutex snapshot and update Irrlicht GUI cells **only on the main render thread** (do not mutate GUI from worker threads).
- [ ] Color-code latency badges with Nord Aurora: `#A3BE8C` (<80ms), `#EBCB8B` (80–160ms), `#BF616A` (>160ms), `#4C566A` (timeout/error).

### 5.3 Client-Side `srvpro` Wire Compatibility Layer
Reference `diangogav/EDOpro-server-ts` (`src/ygopro/edopro-bridge/` and `src/ygopro/room/domain/RuleMappings.ts`) as a clean-room protocol spec (inverting direction to `srvpro` server -> EDOPro client):
- [ ] Outbound `CTOS_JOIN_GAME`: omit `ClientVersion version2`, send server-compatible `PRO_VERSION` (`0x1351`/`0x1361`), pack rule tokens + `$pass` into `pass[20]` (<=20 UTF-16 code units).
- [ ] Inbound `STOC_JOIN_GAME`: synthesize extended EDOPro `HostInfo` defaults and map 1-based `lflist` index.
- [ ] Outbound `CTOS_UPDATE_DECK`: send legacy flat `mainc = main + extra` counts (blocking Skill cards `0x8000000` with a clear UI notice).
- [ ] Inbound `STOC_GAME_MSG`: unpack 32-bit packed card locations -> 10-byte EDOPro structs, widen list counts `u8 -> u32`, handle pre-`0x1361` shifts (`CONFIRM_CARDS`, `SELECT_CHAIN`, `SELECT_SUM`).
- [ ] Outbound `CTOS_RESPONSE`: convert card lists to `[count:u8][idx:u8...]`, prepend forced cards in `SELECT_SUM`, narrow `SELECT_UNSELECT_CARD` and `ANNOUNCE_RACE` (32-bit).
- [ ] Build automated crossplay test suite using `ygopro-msg-encode` / `koishipro-core.js` test vectors.
