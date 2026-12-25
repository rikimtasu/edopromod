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

// Hold the camera and board still while sampling both background layers and
// the summon sequence. Only use local art, without writing user settings.
func TestSummonFieldShots(t *testing.T) {
	app := views.NewApp(data.ResolveRuntimeRoot(), nil)
	app.Art.SetAllowNetwork(false)
	app.LoadSync()
	dc := views.AttachDuelController(app)
	st := duel.NewDuelState(app.GetDB(), "Field test", "Player", "EDOPBot", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	app.DuelActive.Set(true)
	app.ActiveTab.Set(views.TabDuel)
	app.SetDuelPace.Set(duel.DuelPaceNormal)
	app.SetSuppressHeavyFX.Set(false)
	app.SetShowFPS.Set(false)
	app.SetAlignPhaseRight.Set(false)
	app.SetDuelLayout.Set(data.LayoutArena)
	app.SetField3D.Set(true)
	app.SetFieldSpellBackdrop.Set(true)
	app.Art.SetCustomPlaymat("")
	app.Art.SetCustomBackground("")
	st.Turn, st.Phase = 3, duel.PhaseMain1
	st.DeckCount, st.ExtraCount = [2]int{34, 35}, [2]int{12, 15}
	for i, c := range []uint32{14558127, 10045474, 12580477, 70095154} {
		app.Art.GetSync(c)
		st.Hand[0] = append(st.Hand[0], &duel.FieldCard{Code: c, Loc: duel.LocHand, Seq: i, Pos: duel.PosFaceUpAttack})
		st.Hand[1] = append(st.Hand[1], &duel.FieldCard{Con: 1, Loc: duel.LocHand, Seq: i})
	}
	out := filepath.Join("..", "build", "mygo_shots", "summon")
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
		saveShot(t, tr, out, name+".png")
	}
	st.SZone[0][5] = &duel.FieldCard{Code: 295517, Loc: duel.LocSZone, Seq: 5, Pos: duel.PosFaceUpAttack}
	shot("ocean", 0)
	st.SZone[1][5] = &duel.FieldCard{Code: 4064256, Con: 1, Loc: duel.LocSZone, Seq: 5, Pos: duel.PosFaceUpAttack}
	shot("split", 0)
	st.SZone[0][5], st.SZone[1][5] = nil, nil
	bg := filepath.Join(app.Root, "textures", "bg_deck.png")
	if app.Art.SetCustomBackground(bg) {
		shot("background", 0)
	}
	if app.Art.SetCustomPlaymat(filepath.Join(app.Root, "textures", "bg_menu.png")) {
		shot("playmat", 0)
	}
	app.Art.SetCustomBackground("")
	app.Art.SetCustomPlaymat("")
	frames := os.Getenv("DUEL_SUMMON_FRAMES")
	if frames != "" {
		if err := os.MkdirAll(frames, 0755); err != nil {
			t.Fatal(err)
		}
		out = frames
	}
	for index, tc := range []struct {
		name     string
		code     uint32
		con, seq int
		kind     duel.VisualEventKind
		pos      uint32
	}{
		{"fusion", 1546123, 0, 1, duel.VisualSpSummon, duel.PosFaceUpAttack},
		{"link", 86066372, 1, 5, duel.VisualSpSummon, duel.PosFaceUpAttack},
		{"normal", 14558127, 0, 3, duel.VisualSummon, duel.PosFaceUpAttack},
		{"synchro", 22850702, 1, 0, duel.VisualSpSummon, duel.PosFaceUpDefense},
		{"xyz", 51543904, 0, 2, duel.VisualSpSummon, duel.PosFaceUpAttack},
		{"ritual", 12266229, 1, 3, duel.VisualSpSummon, duel.PosFaceUpAttack},
		{"pendulum", 3611830, 0, 4, duel.VisualSpSummon, duel.PosFaceUpAttack},
		{"flip", 23434538, 0, 0, duel.VisualFlipSummon, duel.PosFaceUpAttack},
	} {
		if st.DB == nil || st.DB.Cards[tc.code] == nil {
			continue
		}
		card := st.DB.Cards[tc.code]
		app.Art.GetSync(tc.code)
		fc := &duel.FieldCard{Code: tc.code, Con: tc.con, Loc: duel.LocMZone, Seq: tc.seq, Pos: tc.pos, ATK: card.ATK, DEF: card.DEF, Level: card.Level()}
		st.MZone[tc.con][tc.seq] = fc
		st.TurnPlayer = tc.con
		dc.SelectedCard.Set(fc)
		dc.FX.Clear()
		dc.FX.PushAt(duel.VisualEvent{Kind: tc.kind, Code: tc.code, CardName: card.Name, CardType: card.Type, ATK: card.ATK, ToCon: tc.con, ToLoc: duel.LocMZone, ToSeq: tc.seq}, start)
		if frames != "" {
			for i := range 54 {
				shot(fmt.Sprintf("frame-%04d", index*54+i), i*1000/30)
			}
			if index == 3 {
				return
			}
			continue
		}
		if index == 0 {
			tr.Resize(390, 844)
			shot("compact", 350)
			tr.Resize(1280, 720)
		}
		if tc.name == "flip" {
			shot("flip-0060", 60)
		}
		for _, ms := range []int{350, 800, 975, 1110} {
			shot(fmt.Sprintf("%s-%04d", tc.name, ms), ms)
		}
		st.MZone[tc.con][tc.seq] = nil
	}
	dc.FX.Clear()
	dc.SettingsOpen.Set(true)
	shot("settings", 0)
}
