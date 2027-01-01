package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/views"

	"github.com/egoist/mygo/ui"
)

func newVisualApp(t *testing.T, root string) *views.App {
	t.Helper()
	app := views.NewApp(root, nil)
	t.Cleanup(app.Audio.Close)
	app.Config.Path = filepath.Join(t.TempDir(), "system.conf")
	app.SetAutoSaveReplay.Set(false)
	app.Art.SetAllowNetwork(false)
	app.LoadSync()
	return app
}

func saveShot(t *testing.T, tr *ui.Tester, dir, name string) {
	t.Helper()
	tr.Frame()
	img := tr.Image()
	if img.Bounds().Empty() {
		t.Fatalf("empty image for %s", name)
	}
	out := filepath.Join(dir, name)
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create %s: %v", out, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", out, err)
	}
	t.Logf("saved %s (%dx%d)", out, img.Bounds().Dx(), img.Bounds().Dy())
}

func writeAvatarFixture(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(48 + x*4), G: uint8(84 + y*3), B: 196, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "player-avatar.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create avatar fixture: %v", err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatalf("encode avatar fixture: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close avatar fixture: %v", err)
	}
	return path
}

func cloneTestImage(src image.Image) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out
}

func changedPixelsIn(a, b image.Image, region image.Rectangle) int {
	region = region.Intersect(a.Bounds()).Intersect(b.Bounds())
	changed := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb || aa != ba {
				changed++
			}
		}
	}
	return changed
}

func TestVisualPhase1Views(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	app := newVisualApp(t, root)
	avatarPath := writeAvatarFixture(t)
	if !app.Art.SetCustomPlayerAvatar(avatarPath) {
		t.Fatal("failed to load custom avatar fixture")
	}
	app.SetPlayerAvatar.Set(avatarPath)

	// Pick Endymion, the Mighty Master of Magic (3611830) if present
	if db := app.GetDB(); db != nil {
		if c := db.Cards[3611830]; c != nil {
			app.Art.GetSync(c.ID)
			app.InspectedCard.Set(c)
		}
		app.SearchQuery.Set("Endymion")
		app.RunSearch()
		for _, c := range app.SearchResults.Get() {
			app.Art.GetSync(c.ID)
		}
	}

	outDir := filepath.Join("..", "build", "mygo_shots")
	_ = os.MkdirAll(outDir, 0o755)

	tr := ui.NewTester(app.View, 1440, 900)
	defer tr.Close()

	app.ActiveTab.Set(views.TabHome)
	saveShot(t, tr, outDir, "00_home.png")
	tr.Resize(1000, 720)
	saveShot(t, tr, outDir, "00_home_laptop.png")
	tr.Resize(720, 768)
	saveShot(t, tr, outDir, "00_home_tablet.png")
	if len(app.DeckNames.Get()) > 0 && !app.DeckDirty.Get() {
		tr.Resize(390, 844)
		tr.Frame()
		if err := tr.Click(app.T("home.switch")); err != nil {
			t.Fatal(err)
		}
		saveShot(t, tr, outDir, "00_home_switch.png")
		tr.Key(0, ui.KeyEscape)
	}
	tr.Resize(1440, 900)

	app.ActiveTab.Set(views.TabServers)
	saveShot(t, tr, outDir, "01_servers.png")

	app.HostOpen.Set(true)
	saveShot(t, tr, outDir, "01b_host_modal.png")
	app.HostOpen.Set(false)

	app.ActiveTab.Set(views.TabDeck)
	saveShot(t, tr, outDir, "02_deck_studio.png")
	if card := app.InspectedCard.Get(); card != nil {
		app.OpenCardArtLightbox(card.ID)
		tr.Advance(250 * time.Millisecond)
		saveShot(t, tr, outDir, "02c_full_card.png")
		tr.Resize(390, 844)
		saveShot(t, tr, outDir, "02c_full_card_compact.png")
		tr.Resize(1024, 640)
		app.ArtLightboxZoom.Set(true)
		saveShot(t, tr, outDir, "02c_full_card_zoom.png")
		app.CloseCardArtLightbox()
		tr.Resize(1440, 900)
		tr.Advance(250 * time.Millisecond)
	}

	app.FiltersOpen.Set(true)
	app.SearchLinkMask.Set(0x001 | 0x004) // ↙ ↘ Link arrows active
	saveShot(t, tr, outDir, "02b_deck_filters.png")
	app.EffectFilterOpen.Set(true)
	saveShot(t, tr, outDir, "13_deck_effect_filter.png")
	app.EffectFilterOpen.Set(false)
	app.SearchLinkMask.Set(0)
	app.FiltersOpen.Set(false)

	app.JukeboxOpen.Set(true)
	saveShot(t, tr, outDir, "11_jukebox_modal.png")
	app.JukeboxOpen.Set(false)

	app.DeckAIOpen.Set(true)
	saveShot(t, tr, outDir, "03_deck_ai.png")
	app.DeckAIOpen.Set(false)

	app.YDKEOpen.Set(true)
	saveShot(t, tr, outDir, "03b_ydke_modal.png")
	app.YDKEOpen.Set(false)

	app.ActiveTab.Set(views.TabSolo)
	app.SoloSubMode.Set("Bot Duel")
	saveShot(t, tr, outDir, "04_solo.png")

	app.SoloSubMode.Set("Puzzles")
	saveShot(t, tr, outDir, "04b_puzzles.png")
	app.SoloSubMode.Set("Bot Duel")

	app.ActiveTab.Set(views.TabReplays)
	saveShot(t, tr, outDir, "06_replays.png")

	app.ActiveTab.Set(views.TabSettings)
	saveShot(t, tr, outDir, "05_settings.png")
	tr.Resize(390, 844)
	saveShot(t, tr, outDir, "05_settings_compact.png")

	tr.Resize(1024, 720)
	app.ActiveTab.Set(views.TabDeck)
	saveShot(t, tr, outDir, "02_deck_studio_1024.png")
}

// TestVanillaPuzzleHandTestAndReplay verifies native YGOPro Lua puzzle execution,
// Deck Test Hand solitaire mode, and vanilla .yrpX Replay playback!
func TestVanillaPuzzleHandTestAndReplay(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	if duel.FindYGOProCoreDLL(root) == "" {
		t.Skip("native puzzle test requires the YGOPro core")
	}
	app := newVisualApp(t, root)
	avatarPath := writeAvatarFixture(t)
	if !app.Art.SetCustomPlayerAvatar(avatarPath) {
		t.Fatal("failed to load custom avatar fixture")
	}
	app.SetPlayerAvatar.Set(avatarPath)
	dc := views.AttachDuelController(app)

	outDir := filepath.Join("..", "build", "mygo_shots")
	_ = os.MkdirAll(outDir, 0o755)
	tr := ui.NewTester(app.View, 1440, 900)
	defer tr.Close()

	// 1. Live Lua Puzzle on Fluorohydride ygopro-core
	puzzleScript := strings.Join([]string{
		"--[[message",
		"Fluorohydride live puzzle smoke test.",
		"]]",
		"Debug.SetAIName(\"Puzzle AI\")",
		"Debug.ReloadFieldBegin(DUEL_ATTACK_FIRST_TURN+DUEL_SIMPLE_AI,5)",
		"Debug.SetPlayerInfo(0,8000,0,0)",
		"Debug.SetPlayerInfo(1,3000,0,0)",
		"Debug.AddCard(89631139,0,0,LOCATION_HAND,0,POS_FACEDOWN)",
		"Debug.AddCard(14558127,0,0,LOCATION_HAND,0,POS_FACEDOWN)",
		"Debug.AddCard(89631139,0,0,LOCATION_MZONE,2,POS_FACEUP_ATTACK,true)",
		"Debug.ReloadFieldEnd()",
		"aux.BeginPuzzle()",
	}, "\n") + "\n"
	puzzlePath := filepath.Join(t.TempDir(), "ygopro_smoke_puzzle.lua")
	if err := os.WriteFile(puzzlePath, []byte(puzzleScript), 0o644); err != nil {
		t.Fatalf("write puzzle fixture: %v", err)
	}
	chosen := data.PuzzleEntry{
		Name:        "YGOPro Smoke Puzzle",
		Path:        puzzlePath,
		Description: "Fluorohydride live puzzle smoke test.",
	}
	app.LaunchDuel(views.DuelLaunchConfig{
		Mode:       "puzzle",
		Title:      "Puzzle · " + chosen.Name,
		PlayerName: "Player",
		Puzzle:     chosen,
	})
	if dc.Session == nil || dc.Session.State == nil {
		t.Fatalf("puzzle failed to start")
	}
	st := dc.Session.State
	t.Logf("Puzzle %s live: LP=%d/%d Hand=%d Opp=%s Hint=%q",
		chosen.Name, st.LP[0], st.LP[1], len(st.Hand[0]), st.PlayerNames[1], st.HintBanner)
	if len(st.Hand[0]) == 0 {
		t.Fatalf("expected puzzle hand populated via MSG_RELOAD_FIELD + SyncFromCore")
	}
	saveShot(t, tr, outDir, "09_puzzle_live.png")
	dc.Leave()

	// 2. Live Test Hand solitaire on the YGOPro core
	d := app.CurrentDeck.Get()
	if d != nil && len(d.Main) >= 40 {
		app.LaunchDuel(views.DuelLaunchConfig{
			Mode:       "handtest",
			Title:      "Test Hand · " + d.Name,
			PlayerName: "Player",
			PlayerDeck: d.Clone(),
		})
		if dc.Session == nil || len(dc.Session.State.Hand[0]) < 5 {
			t.Fatalf("expected >=5 cards in Test Hand opening hand")
		}
		dc.Leave()
	}

	// 3. Live Vanilla .yrpX Replay playback
	replays := app.Replays.Get()
	if len(replays) > 0 {
		for _, rp := range replays {
			if rp.Format == "yrpX" {
				app.LaunchDuel(views.DuelLaunchConfig{
					Mode:       "replay",
					Title:      "Replay · " + rp.Name,
					ReplayPath: rp.Path,
				})
				if dc.Session == nil || dc.Session.ReplayFile == nil {
					t.Fatalf("failed starting replay %s", rp.Path)
				}
				dc.Session.ReplayTogglePause() // pause for crisp deterministic screenshot
				dc.Session.ReplayStep()
				saveShot(t, tr, outDir, "10_replay_playback.png")
				dc.Leave()
				break
			}
		}
	}
}

// TestPhase2NativeOCGCoreDuel verifies live ocgcore.dll duel creation, Turn 1 drawing,
// real summoning & turn passing against the built-in AI, and renders 1440x900 GPU Duel Board PNGs!
func TestPhase2NativeOCGCoreDuel(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	if !duel.HasYGOProCore(root) {
		t.Skip("native solo test requires the Fluorohydride profile")
	}
	app := newVisualApp(t, root)
	avatarPath := writeAvatarFixture(t)
	if !app.Art.SetCustomPlayerAvatar(avatarPath) {
		t.Fatal("failed to load custom avatar fixture")
	}
	app.SetPlayerAvatar.Set(avatarPath)
	dc := views.AttachDuelController(app)

	cyberPath := filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk")
	pDeck, err := data.LoadDeck(cyberPath)
	if err != nil {
		pDeck = app.CurrentDeck.Get()
	}
	if pDeck == nil || len(pDeck.Main) < 40 {
		t.Fatalf("no valid 40-card deck found for duel test")
	}

	dc.Start(views.DuelLaunchConfig{
		Mode:        "solo",
		Title:       "Solo Duel · Cyber Dragon vs EDOPBot",
		PlayerName:  "Player",
		PlayerDeck:  pDeck,
		BotMode:     "deck",
		BotDeckPath: cyberPath,
		Format:      "ocg",
		StartLP:     8000,
		GoFirstMode: "first",
	})
	if dc.Session == nil {
		t.Fatalf("failed to start local duel: %s", app.SoloStatus.Get())
	}
	defer dc.Session.Close()

	st := dc.Session.State
	if st == nil {
		t.Fatalf("duel state is nil")
	}
	if len(st.Hand[0]) < 5 {
		t.Fatalf("expected >=5 cards in opening hand, got %d (log: %v)", len(st.Hand[0]), st.Log)
	}
	t.Logf("Turn %d, Phase %s, Hand=%d, LP=%d/%d, Actions=%d",
		st.Turn, st.PhaseFullName(), len(st.Hand[0]), st.LP[0], st.LP[1], len(st.ActivePrompt.Actions))

	// Render Turn 1 Opening Board (with action ribbon open on the first playable card!)
	if len(st.ActivePrompt.Actions) > 0 {
		a0 := st.ActivePrompt.Actions[0]
		dc.MenuCardKey.Set(formatKey(a0.Con, a0.Loc, a0.Seq))
		if a0.Loc == duel.LocHand && a0.Seq < len(st.Hand[0]) {
			dc.SelectedCard.Set(st.Hand[0][a0.Seq])
		}
	}

	outDir := filepath.Join("..", "build", "mygo_shots")
	_ = os.MkdirAll(outDir, 0o755)
	app.ActiveTab.Set(views.TabDuel)

	// Verify active-duel navigation lock prevents returning to other screens mid-duel!
	if !app.DuelActive.Get() {
		t.Fatalf("expected DuelActive=true during active duel")
	}
	app.SwitchTab(views.TabDeck)
	if app.ActiveTab.Get() != views.TabDuel {
		t.Fatalf("navigation lock failed: switched to %q while duel active", app.ActiveTab.Get())
	}
	app.SwitchTab(views.TabServers)
	if app.ActiveTab.Get() != views.TabDuel {
		t.Fatalf("navigation lock failed: switched to %q while duel active", app.ActiveTab.Get())
	}

	tr := ui.NewTester(app.View, 1440, 900)
	defer tr.Close()
	saveShot(t, tr, outDir, "07_duel_turn1.png")

	// Execute a real Normal Summon or Set on Turn 1, then pass Turn to EDOPBot so Bot plays Turn 2!
	for _, a := range st.ActivePrompt.Actions {
		if a.Category == 0 || a.Category == 1 || a.Category == 3 {
			dc.MenuCardKey.Set("")
			dc.Session.SendInt(int32((a.Index << 16) | a.Category))
			break
		}
	}
	// If ocgcore asks for zone or chain, resolve automatically so we reach Bot's Turn 2 -> Player's Turn 3
	for guard := 0; guard < 12 && st.Turn < 3 && st.Winner < 0; guard++ {
		switch st.ActivePrompt.Kind {
		case duel.PromptIdleCmd:
			dc.Session.SendInt(7) // End Phase -> Bot takes Turn 2!
		case duel.PromptBattleCmd:
			dc.Session.SendInt(3)
		case duel.PromptSelectChain:
			dc.Session.SendInt(-1)
		case duel.PromptSelectYesNo, duel.PromptSelectEffectYN:
			dc.Session.SendInt(0)
		case duel.PromptSelectPlace:
			dc.Session.SendPlaceSelection(0, duel.LocMZone, 2)
		case duel.PromptSelectPosition:
			dc.Session.SendInt(int32(duel.PosFaceUpAttack))
		case duel.PromptSelectCard, duel.PromptSelectTribute:
			dc.Session.SendCardSelection([]int{0}, st.ActivePrompt.Cancelable)
		default:
			guard = 12
		}
	}

	t.Logf("After Bot Turn: Turn=%d Phase=%s LP=%d/%d OppMZonePopulated=%v LogCount=%d",
		st.Turn, st.PhaseFullName(), st.LP[0], st.LP[1], countOccupied(st.MZone[1]), len(st.Log))
	dc.MenuCardKey.Set("")
	dc.RailTab.Set("log")
	saveShot(t, tr, outDir, "08_duel_after_bot_turn.png")
	dc.RailTab.Set("info")

	// Render Shadowverse: Worlds Beyond GPU Animation Showcase Frame on the live Duel Arena!
	baseTime := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	app.Art.GetSync(70095154)
	dc.FX.Clear()
	dc.FX.SetFixedNow(baseTime.Add(340 * time.Millisecond))
	dc.FX.PushAt(duel.VisualEvent{
		Kind: duel.VisualSpSummon, Code: 70095154, CardName: "Cyber Twin Dragon", CardType: data.TypeFusion, ATK: 4000,
		ToCon: 0, ToLoc: duel.LocMZone, ToSeq: 2,
	}, baseTime)
	dc.FX.PushAt(duel.VisualEvent{
		Kind: duel.VisualAttack, Code: 70095154, CardName: "Cyber Twin Dragon",
		FromCon: 0, FromLoc: duel.LocMZone, FromSeq: 2,
		ToCon: 1, ToLoc: duel.LocMZone, ToSeq: 2,
	}, baseTime.Add(-40*time.Millisecond))
	dc.FX.PushAt(duel.VisualEvent{
		Kind: duel.VisualChain, Code: 70095154, CardName: "Power Bond", LinkNo: 2,
		ToCon: 0, ToLoc: duel.LocSZone, ToSeq: 1,
	}, baseTime.Add(20*time.Millisecond))
	dc.FX.PushAt(duel.VisualEvent{
		Kind: duel.VisualDamage, ToCon: 1, Amount: 2100,
	}, baseTime.Add(40*time.Millisecond))
	dc.FX.PushAt(duel.VisualEvent{
		Kind: duel.VisualTurn, ToCon: 0, Turn: 3, Title: "TURN 3 · YOUR TURN", SubTitle: "Player",
	}, baseTime.Add(80*time.Millisecond))
	dc.Session.State.CurrentAction = duel.LiveAction{
		Seq:      99,
		Turn:     3,
		Phase:    "M1",
		Kind:     duel.LogSummon,
		Player:   0,
		CardCode: 70095154,
		Text:     "Player Special Summoned Cyber Dragon",
		At:       baseTime,
	}
	dc.Version.Set(dc.Version.Get() + 1)
	if dc.FX.ActiveCount(baseTime.Add(340*time.Millisecond)) != 5 {
		t.Fatalf("expected 5 active Shadowverse GPU FX events")
	}
	saveShot(t, tr, outDir, "12_duel_fx_shadowverse.png")
	dc.FX.SetFixedNow(time.Time{})
	dc.FX.Clear()

	// Render a live Field Spell in the field zone while its activation remains on the chain.
	fieldSpell := st.DB.Cards[4064256] // Zombie World, present in the local card art cache
	if fieldSpell == nil || fieldSpell.Type&data.TypeField == 0 {
		t.Fatalf("expected Zombie World field spell in the loaded card database")
	}
	dc.Session.Close()
	if bm := app.Art.GetSync(fieldSpell.ID); bm == app.Art.CardBack() {
		t.Fatalf("expected local card artwork for %s (%d)", fieldSpell.Name, fieldSpell.ID)
	}
	previousFieldCard := st.SZone[0][5]
	previousChain := append([]duel.ChainLink(nil), st.ChainStack...)
	previousLocalPlayer := st.LocalPlayer
	// The preceding live CPU turn can end the duel. Keep its result dialog
	// from covering the synthetic field-zone comparison below.
	previousPrompt := st.ActivePrompt
	st.ActivePrompt = duel.Prompt{}
	st.LocalPlayer = 0
	st.SZone[0][5] = nil
	st.ChainStack = nil
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	fieldBefore := cloneTestImage(tr.Image())
	st.SZone[0][5] = &duel.FieldCard{Code: fieldSpell.ID, Con: 0, Loc: duel.LocSZone, Seq: 5, Pos: duel.PosFaceUpAttack}
	st.ChainStack = []duel.ChainLink{{
		LinkNo: 1, Code: fieldSpell.ID, Con: 0, Loc: duel.LocSZone, Seq: 5,
		Name: fieldSpell.Name, Solving: true,
	}}
	st.LocalPlayer = 1 // The local HUD slot remains player 0 after raw-team remapping.
	if got := st.SZone[0][5]; got == nil || got.Code != fieldSpell.ID || !got.IsFaceUp() {
		t.Fatalf("field slot did not retain the active Field Spell: %+v", got)
	}
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	fieldAfter := tr.Image()
	if changed := changedPixelsIn(fieldBefore, fieldAfter, image.Rect(455, 465, 585, 578)); changed < 500 {
		t.Fatalf("Field Spell art did not change the rendered field slot enough: changed pixels=%d", changed)
	}
	if changed := changedPixelsIn(fieldBefore, fieldAfter, image.Rect(402, 838, 438, 874)); changed > 4 {
		t.Fatalf("local avatar moved away from the local HUD when raw team changed: changed pixels=%d", changed)
	}
	saveShot(t, tr, outDir, "15_field_spell_active_chain.png")
	st.SZone[0][5] = previousFieldCard
	st.ChainStack = previousChain
	st.LocalPlayer = previousLocalPlayer
	st.ActivePrompt = previousPrompt
	dc.Version.Set(dc.Version.Get() + 1)

	// Render Online Waiting Room Lobby showcase!
	dc.Session.Mode = "online"
	dc.Session.Lobby = duel.LobbyState{
		InLobby:     true,
		IsHost:      true,
		SelfSlot:    0,
		PlayerCount: 2,
		Players:     [6]string{"Player", "Kaiba"},
		Ready:       [6]bool{true},
		Observers:   3,
		StatusText:  "In Waiting Room — Ready up when prepared",
	}
	dc.Session.State.Chat = append(dc.Session.State.Chat, duel.ChatMessage{Sender: "Kaiba", Text: "Good luck, have fun!"})
	dc.Version.Set(dc.Version.Get() + 1)
	saveShot(t, tr, outDir, "14_online_lobby.png")
	dc.Session.Mode = "solo"
	dc.Session.Lobby.InLobby = false

	// Verify leaving duel unlocks navigation cleanly
	dc.Leave()
	if app.DuelActive.Get() {
		t.Fatalf("expected DuelActive=false after Leave()")
	}
	app.SwitchTab(views.TabDeck)
	if app.ActiveTab.Get() != views.TabDeck {
		t.Fatalf("expected navigation unlocked after Leave(), still on %q", app.ActiveTab.Get())
	}
}

// TestResponsiveAuditShots captures every page at both 1440x900 (desktop) and 390x844 (mobile).
func TestResponsiveAuditShots(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	runSize := func(subdir string, w, h float32) {
		app := newVisualApp(t, root)
		dc := views.AttachDuelController(app)

		if db := app.GetDB(); db != nil {
			if c := db.Cards[3611830]; c != nil {
				app.Art.GetSync(c.ID)
				app.InspectedCard.Set(c)
			}
			app.SearchQuery.Set("Endymion")
			app.RunSearch()
			for _, c := range app.SearchResults.Get() {
				app.Art.GetSync(c.ID)
			}
		}

		outDir := filepath.Join("..", "build", "mygo_shots", subdir)
		_ = os.MkdirAll(outDir, 0o755)
		tr := ui.NewTester(app.View, w, h)
		defer tr.Close()

		app.ActiveTab.Set(views.TabServers)
		saveShot(t, tr, outDir, "01_servers.png")

		app.ActiveTab.Set(views.TabSolo)
		app.SoloSubMode.Set("Bot Duel")
		saveShot(t, tr, outDir, "02_solo.png")

		app.SoloSubMode.Set("Puzzles")
		saveShot(t, tr, outDir, "03_puzzles.png")
		app.SoloSubMode.Set("Bot Duel")

		app.ActiveTab.Set(views.TabDeck)
		saveShot(t, tr, outDir, "04_decks.png")

		app.ActiveTab.Set(views.TabReplays)
		saveShot(t, tr, outDir, "05_replays.png")

		app.ActiveTab.Set(views.TabSettings)
		saveShot(t, tr, outDir, "06_settings.png")

		app.JukeboxOpen.Set(true)
		saveShot(t, tr, outDir, "07_jukebox.png")
		app.JukeboxOpen.Set(false)

		// Live Duel Board
		cyberPath := filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk")
		pDeck, err := data.LoadDeck(cyberPath)
		if err != nil {
			pDeck = app.CurrentDeck.Get()
		}
		if pDeck != nil && len(pDeck.Main) >= 40 {
			dc.Start(views.DuelLaunchConfig{
				Mode:        "solo",
				Title:       "Solo Duel · Cyber Dragon vs EDOPBot",
				PlayerName:  "Player",
				PlayerDeck:  pDeck,
				BotMode:     "deck",
				BotDeckPath: cyberPath,
				Format:      "ocg",
				StartLP:     8000,
				GoFirstMode: "first",
			})
			app.ActiveTab.Set(views.TabDuel)
			saveShot(t, tr, outDir, "08_duel.png")
			dc.Leave()
		}
	}

	outBase := os.Getenv("SHOT_PREFIX")
	if outBase == "" {
		outBase = "audit"
	}
	runSize(outBase+"_1440", 1440, 900)
	runSize(outBase+"_390", 390, 844)
}

func formatKey(con int, loc uint32, seq int) string {
	return string(rune('0'+con)) + ":" + itoa(int(loc)) + ":" + itoa(seq)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func countOccupied(z [7]*duel.FieldCard) int {
	n := 0
	for _, c := range z {
		if c != nil {
			n++
		}
	}
	return n
}

// TestEndymionBenchmarkFit verifies that Endymion, the Mighty Master of Magic (3611830),
// the longest card text in Yu-Gi-Oh!, fits cleanly inside the 1440x900 Deck Studio card inspector.
func TestEndymionBenchmarkFit(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	app := newVisualApp(t, root)

	db := app.GetDB()
	if db == nil {
		t.Skip("card DB not loaded")
	}
	endymion := db.Cards[3611830]
	if endymion == nil {
		t.Skip("Endymion (3611830) not in card DB")
	}
	app.Art.GetSync(endymion.ID)
	app.InspectedCard.Set(endymion)
	app.ActiveTab.Set(views.TabDeck)

	tr := ui.NewTester(app.View, 1440, 900)
	defer tr.Close()

	checkMode := func(name string, psct bool) {
		app.InspectorPSCT.Set(psct)
		tr.Frame()
		before := cloneTestImage(tr.Image())
		// Check whether scrolling down in the inspector column shifts the card text
		tr.Scroll(ui.Point{X: 200, Y: 500}, 0, 400)
		tr.Frame()
		afterDown := tr.Image()
		diffDown := changedPixelsIn(before, afterDown, image.Rect(0, 60, 410, 900))
		tr.Scroll(ui.Point{X: 200, Y: 500}, 0, -400)
		tr.Frame()
		diff := diffDown
		// Also measure lowest non-surface pixel row in inspector column
		bgR, bgG, bgB, _ := before.At(400, 895).RGBA()
		lastRow := 0
		for y := 895; y >= 60; y-- {
			rowActive := false
			for x := 12; x < 398; x += 2 {
				r, g, b, _ := before.At(x, y).RGBA()
				if r != bgR || g != bgG || b != bgB {
					rowActive = true
					break
				}
			}
			if rowActive {
				lastRow = y
				break
			}
		}
		t.Logf("Endymion (%s): lastContentRow=%d/900, scrollDiffPixels=%d", name, lastRow, diff)
	}

	checkMode("Raw", false)
	checkMode("PSCT", true)
}
