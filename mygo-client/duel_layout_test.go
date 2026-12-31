package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/views"
	"github.com/egoist/mygo/ui"
)

// Reproduce the same battle at fixed timestamps without depending on a bot's choices.
func TestBattleShots(t *testing.T) {
	app := newVisualApp(t, data.ResolveRuntimeRoot())
	dc := views.AttachDuelController(app)
	st := duel.NewDuelState(app.GetDB(), "Battle", "Player", "EDOPBot", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	app.DuelActive.Set(true)
	app.ActiveTab.Set(views.TabDuel)
	app.SetDuelPace.Set(duel.DuelPaceNormal)
	app.SetSuppressHeavyFX.Set(false)
	app.SetAlignPhaseRight.Set(false)
	app.SetShowFPS.Set(false)
	app.SetDuelLayout.Set(data.LayoutArena)
	app.SetField3D.Set(true)
	st.DeckCount, st.ExtraCount = [2]int{31, 32}, [2]int{11, 13}
	st.Turn, st.Phase = 3, duel.PhaseBattle
	for i, c := range []uint32{14558127, 10045474, 12580477, 70095154, 89631139} {
		app.Art.GetSync(c)
		if i < 3 {
			st.Hand[0] = append(st.Hand[0], &duel.FieldCard{Code: c, Loc: duel.LocHand, Seq: i, Pos: duel.PosFaceUpAttack})
			st.Hand[1] = append(st.Hand[1], &duel.FieldCard{Con: 1, Loc: duel.LocHand, Seq: i})
		}
	}
	attacker := &duel.FieldCard{Code: 89631139, Loc: duel.LocMZone, Seq: 1, ATK: 3000, DEF: 2500, Level: 8, Pos: duel.PosFaceUpAttack}
	defender := &duel.FieldCard{Code: 70095154, Con: 1, Loc: duel.LocMZone, Seq: 1, ATK: 2100, DEF: 1600, Level: 5, Pos: duel.PosFaceUpAttack}
	st.MZone[0][1], st.MZone[1][1] = attacker, defender
	dc.SelectedCard.Set(attacker)
	out := filepath.Join("..", "build", "mygo_shots", "battle")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	tr := ui.NewTester(app.View, 1280, 720)
	defer tr.Close()
	start := time.Unix(100, 0)
	shot := func(name string, ms int) {
		dc.FX.SetFixedNow(start.Add(time.Duration(ms) * time.Millisecond))
		dc.Version.Set(dc.Version.Get() + 1)
		tr.Frame()
		saveShot(t, tr, out, fmt.Sprintf("%s-%04d.png", name, ms))
	}
	attack := duel.VisualEvent{Kind: duel.VisualAttack, FromLoc: duel.LocMZone, FromSeq: 1, ToCon: 1, ToLoc: duel.LocMZone, ToSeq: 1, Code: attacker.Code}
	if frames := os.Getenv("DUEL_BATTLE_FRAMES"); frames != "" {
		// Optional 30 fps sequence for checking motion between the stills.
		if err := os.MkdirAll(frames, 0755); err != nil {
			t.Fatal(err)
		}
		for i := range 180 {
			ms := i * 1000 / 30
			now := start.Add(time.Duration(ms) * time.Millisecond)
			switch i {
			case 4, 96:
				attack.Kind = duel.VisualAttack
				if i == 96 {
					attack.ToLoc = 0
				}
				dc.FX.PushAt(attack, now)
			case 34, 126:
				attack.Kind, attack.ATK = duel.VisualBattle, attacker.ATK
				dc.FX.PushAt(attack, now)
			case 40, 132:
				damage := int(attacker.ATK - defender.ATK)
				if i == 132 {
					damage = int(attacker.ATK)
				}
				st.LP[1] -= damage
				dc.FX.PushAt(duel.VisualEvent{Kind: duel.VisualDamage, Amount: damage, ToCon: 1}, now)
			case 64:
				st.MZone[1][1] = nil
				st.Grave[1] = []*duel.FieldCard{{Code: defender.Code, Con: 1, Loc: duel.LocGrave, Pos: duel.PosFaceUpAttack}}
				dc.FX.PushAt(duel.VisualEvent{Kind: duel.VisualDestroy, Code: defender.Code, FromCon: 1, FromLoc: duel.LocMZone, FromSeq: 1}, now)
			}
			dc.FX.SetFixedNow(now)
			dc.Version.Set(dc.Version.Get() + 1)
			tr.Frame()
			saveShot(t, tr, frames, fmt.Sprintf("frame-%04d.png", i))
		}
		return
	}
	st.AddLogEvent(duel.LogTurn, 0, 0, "Turn 3")
	st.Phase = duel.PhaseMain1
	app.Art.GetSync(81439173)
	st.AddLogEvent(duel.LogChain, 0, 81439173, "CL1: Player activated Foolish Burial")
	st.AddLogEvent(duel.LogChain, 1, 14558127, "CL2: EDOPBot activated Ash Blossom & Joyous Spring")
	st.AddLogEvent(duel.LogSummon, 0, attacker.Code, "Player summoned Blue-Eyes White Dragon")
	st.Phase = duel.PhaseBattle
	st.AddLogEvent(duel.LogPhase, 0, 0, st.PhaseFullName())
	st.ApplyMessage(duel.MsgAttack, []byte{0, byte(duel.LocMZone), 1, 1, 1, byte(duel.LocMZone), 1, 1}, true)
	dc.RailTab.Set("log")
	dc.SelectedCard.Set(defender)
	shot("log", 0)
	app.SetDuelLayout.Set(data.LayoutClassic)
	tr.Resize(1024, 700)
	shot("log-narrow", 0)
	app.SetDuelLayout.Set(data.LayoutArena)
	tr.Resize(390, 844)
	shot("log-button", 0)
	app.DuelMobileSheet.Set(true)
	shot("log-compact", 0)
	app.DuelMobileSheet.Set(false)
	tr.Resize(1280, 720)
	dc.RailTab.Set("info")
	dc.SelectedCard.Set(attacker)
	dc.FX.PushAt(attack, start)
	shot("aim", 350)
	attack.Kind, attack.ATK = duel.VisualBattle, attacker.ATK
	for _, layout := range []string{data.LayoutClassic, data.LayoutOmega, data.LayoutMinimalist, data.LayoutArena} {
		app.SetDuelLayout.Set(layout)
		app.SetField3D.Set(layout == data.LayoutArena || layout == data.LayoutClassic)
		dc.FX.Clear()
		dc.FX.PushAt(attack, start)
		shot(layout, 225)
	}
	for _, ms := range []int{105, 155, 255, 410, 650} {
		shot("attack", ms)
	}
	dc.FX.Clear()
	st.MZone[1][1] = nil
	attack.ToLoc = 0
	attack.Kind = duel.VisualAttack
	dc.FX.PushAt(attack, start)
	shot("direct-aim", 350)
	dc.FX.Clear()
	attack.Kind = duel.VisualBattle
	dc.FX.PushAt(attack, start)
	dc.FX.PushAt(duel.VisualEvent{Kind: duel.VisualDamage, ToCon: 1, Amount: 3000}, start.Add(180*time.Millisecond))
	shot("direct", 285)
	shot("direct", 535)
	dc.FX.Clear()
	dc.FX.PushAt(duel.VisualEvent{Kind: duel.VisualDestroy, FromCon: 1, FromLoc: duel.LocMZone, FromSeq: 1, Code: defender.Code}, start)
	shot("destroy", 105)
	dc.FX.Clear()
	st.MZone[1][1] = defender
	st.TurnPlayer = 1
	attack.FromCon, attack.ToCon, attack.ToLoc, attack.ATK = 1, 0, duel.LocMZone, defender.ATK
	dc.FX.PushAt(attack, start)
	shot("opponent", 225)
	tr.Resize(390, 844)
	shot("compact", 225)
}

// Hold the board state constant across presets, without a live engine or bot.
func TestDuelLayoutShots(t *testing.T) {
	app := newVisualApp(t, data.ResolveRuntimeRoot())
	dc := views.AttachDuelController(app)
	st := duel.NewDuelState(app.GetDB(), "Layout preview", "Player", "EDOPBot", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	st.DeckCount, st.ExtraCount = [2]int{34, 35}, [2]int{15, 10}
	st.Turn, st.Phase = 3, duel.PhaseMain1
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptIdleCmd, CanBP: true, CanEP: true}
	for i, code := range []uint32{14558127, 23434538, 70095154, 10045474, 12580477} {
		app.Art.GetSync(code)
		st.Hand[0] = append(st.Hand[0], &duel.FieldCard{Code: code, Loc: duel.LocHand, Seq: i, Pos: duel.PosFaceUpAttack})
		st.Hand[1] = append(st.Hand[1], &duel.FieldCard{Con: 1, Loc: duel.LocHand, Seq: i})
		label := []string{"Normal Summon", "Normal Summon", "Special Summon", "Set Spell/Trap", "Activate Effect"}[i]
		st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, duel.ActionOption{Loc: duel.LocHand, Seq: i, Code: code, Label: label, Category: []int{0, 0, 1, 4, 5}[i]})
	}
	st.MZone[0][2] = &duel.FieldCard{Code: 70095154, Loc: duel.LocMZone, Seq: 2, Pos: duel.PosFaceUpAttack, ATK: 2100, DEF: 1600, Level: 5}
	st.SZone[1][3] = &duel.FieldCard{Con: 1, Loc: duel.LocSZone, Seq: 3, Pos: duel.PosFaceDownDefense}
	dc.SelectedCard.Set(st.Hand[0][0])
	app.DuelActive.Set(true)
	app.ActiveTab.Set(views.TabDuel)
	app.SetAlignPhaseRight.Set(false)
	app.SetFanHands.Set(false)
	app.SetPlaymatTint.Set(data.MatTintOff)
	app.SetFieldDimming.Set(0)
	app.SetZoneOutline.Set(data.OutlineDefault)
	out := filepath.Join("..", "build", "mygo_shots")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	tr := ui.NewTester(app.View, 1440, 900)
	defer tr.Close()
	for _, layout := range []string{data.LayoutArena, data.LayoutOmega, data.LayoutClassic, data.LayoutMinimalist} {
		app.SetDuelLayout.Set(layout)
		app.SetField3D.Set(layout == data.LayoutArena || layout == data.LayoutClassic)
		tr.Frame()
		saveShot(t, tr, out, "layout-"+layout+".png")
	}
	app.SetPlaymatTint.Set(data.MatTintTeal)
	app.SetFieldDimming.Set(25)
	app.SetZoneOutline.Set(data.OutlineBold)
	saveShot(t, tr, out, "layout-minimalist-custom.png")
	dc.SettingsOpen.Set(true)
	tr.Frame()
	saveShot(t, tr, out, "layout-settings.png")
	dc.SettingsOpen.Set(false)
	app.SetPlaymatTint.Set(data.MatTintOff)
	app.SetFieldDimming.Set(0)
	app.SetZoneOutline.Set(data.OutlineDefault)
	app.SetDuelLayout.Set(data.LayoutArena)
	app.SetField3D.Set(true)
	st.DeckShuffledAt[0], st.ExtraShuffledAt[1] = tr.Now(), tr.Now()
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	tr.Advance(155 * time.Millisecond)
	saveShot(t, tr, out, "arena-shuffle.png")
	tr.Advance(500 * time.Millisecond)
	tr.Advance(300 * time.Millisecond)
	if err := tr.Click(app.T("duel.phase_main_1")); err != nil {
		t.Fatal(err)
	}
	saveShot(t, tr, out, "arena-phase-choices.png")
	tr.Resize(390, 844)
	saveShot(t, tr, out, "arena-phase-choices-compact.png")
	tr.Resize(1440, 900)
	dc.PhaseBarOpen.Set(false)
	app.SetFanHands.Set(true)
	tr.Frame()
	saveShot(t, tr, out, "hand-fan.png")
	app.SetFanHands.Set(false)
	app.Art.GetSync(86066372)
	app.Art.GetSync(3611830)
	st.MZone[0][5] = &duel.FieldCard{Code: 86066372, Loc: duel.LocMZone, Seq: 5, Pos: duel.PosFaceUpAttack, ATK: 2300, Level: 4}
	st.SZone[0][0] = &duel.FieldCard{Code: 3611830, Loc: duel.LocSZone, Seq: 0, Pos: duel.PosFaceUpAttack}
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	saveShot(t, tr, out, "field-icons-active.png")
	tr.Resize(390, 844)
	tr.Frame()
	saveShot(t, tr, out, "field-icons-compact.png")
	app.SetShowFieldIcons.Set(false)
	saveShot(t, tr, out, "field-icons-off-compact.png")
	tr.Resize(1440, 900)
	saveShot(t, tr, out, "field-icons-off.png")
	app.SetShowFieldIcons.Set(true)
	st.MZone[0][5], st.SZone[0][0] = nil, nil
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptSelectPosition, Title: "Choose a battle position", EffectCode: 70095154, PosMask: uint8(duel.PosFaceUpAttack | duel.PosFaceUpDefense | duel.PosFaceDownDefense)}
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	saveShot(t, tr, out, "duel-position.png")
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptSelectEffectYN, Title: "Activate this effect?", EffectCode: 14558127}
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	saveShot(t, tr, out, "duel-activate.png")
	tr.Resize(1024, 640)
	tr.Frame()
	saveShot(t, tr, out, "duel-activate-1024.png")
	tr.Resize(1440, 900)
	st.ActivePrompt = duel.Prompt{}
	st.Grave[0] = st.Hand[0]
	dc.Version.Set(dc.Version.Get() + 1)
	dc.PileModalOpen.Set(true)
	tr.Frame()
	saveShot(t, tr, out, "duel-pile.png")
	tr.Resize(390, 844)
	tr.Frame()
	saveShot(t, tr, out, "duel-pile-compact.png")
	dc.PileModalOpen.Set(false)
	dc.SettingsOpen.Set(true)
	tr.Frame()
	saveShot(t, tr, out, "duel-settings-compact.png")
}
