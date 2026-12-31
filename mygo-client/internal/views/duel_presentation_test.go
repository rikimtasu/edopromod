package views

import (
	"image"
	"math"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestBothHandsCenteredAndInteractive(t *testing.T) {
	for _, layout := range []string{data.LayoutArena, data.LayoutMinimalist, data.LayoutOmega, data.LayoutClassic} {
		t.Run(layout, func(t *testing.T) {
			for _, size := range []struct{ w, h float32 }{{390, 844}, {1024, 768}, {1280, 720}, {1920, 1080}} {
				app := NewApp(t.TempDir(), nil)
				app.Art.SetAllowNetwork(false)
				app.SetDuelLayout.Set(layout)
				app.SetField3D.Set(layout == data.LayoutArena || layout == data.LayoutClassic)
				dc := AttachDuelController(app)
				st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
				st.ActivePrompt = duel.Prompt{Kind: duel.PromptIdleCmd, Actions: []duel.ActionOption{{Loc: duel.LocHand, Seq: 2, Label: "Normal Summon"}}}
				dc.Session = &duel.Session{Mode: "solo", State: st}
				for con := range st.Hand {
					for i := range 5 {
						st.Hand[con] = append(st.Hand[con], &duel.FieldCard{Con: con, Loc: duel.LocHand, Seq: i, Code: uint32(i + 1)})
					}
				}
				var anchors map[duel.ZoneRef]ui.Point
				view := func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						if !compactDuel() {
							ui.Box().Style(s.Width(dc.duelRailWidth()))
						}
						dc.renderArenaPlaymat(st, compactDuel())
						ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Width(1), s.Height(1)).Draw(func(p *ui.Painter, r ui.Rect) {
							anchors = dc.windowZoneAnchors()
						})
					})
				}
				tr := ui.NewTester(view, size.w, size.h)
				tr.Frame()
				center := anchors[duel.ZoneRef{Loc: duel.LocMZone, Seq: 2}].X
				for con := range st.Hand {
					ref := duel.ZoneRef{Con: con, Loc: duel.LocHand, Seq: 2}
					mid, ok := anchors[ref]
					if !ok || math.Abs(float64(mid.X-center)) > 1 {
						t.Fatalf("%v player %d middle card = %v, want x=%v", size, con, mid, center)
					}
					if h := dc.zoneElements[ref].LayoutBounds().H; h < size.h*0.09 {
						t.Fatalf("%v player %d hand too small: height %v", size, con, h)
					}
					for _, i := range []int{0, 4} {
						ref.Seq = i
						if math.Abs(float64(anchors[ref].Y-mid.Y)) > 1 {
							t.Fatalf("%v player %d default hand not straight: center %v, slot %d %v", size, con, mid, i, anchors[ref])
						}
						tr.ClickAt(anchors[ref])
						if dc.SelectedCard.Get() != st.Hand[con][i] {
							t.Fatalf("%v player %d failed to click projected hand slot %d", size, con, i)
						}
					}
				}
				tr.Close()
			}
		})
	}
}

func TestDuelLayoutSwitchDuringMatch(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	st.Turn, st.Phase = 3, duel.PhaseMain1
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptIdleCmd, CanBP: true, CanEP: true}
	dc.Session = &duel.Session{Mode: "solo", State: st}
	tr := ui.NewTester(dc.Render, 1280, 720)
	defer tr.Close()
	tr.Frame()
	if app.duelLayout() != data.LayoutArena || app.SetFanHands.Get() {
		t.Fatal("new installation should use Arena with straight hands")
	}
	if err := tr.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tr.Advance(300 * time.Millisecond)
	for _, label := range []string{"Fan", "Done"} {
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
		tr.Advance(300 * time.Millisecond)
	}
	for _, item := range []struct {
		label, id string
		angled    bool
	}{
		{"Minimalist", data.LayoutMinimalist, false}, {"Classic", data.LayoutClassic, true}, {"YGO Omega", data.LayoutOmega, false}, {"Arena", data.LayoutArena, true},
	} {
		for _, label := range []string{"Settings", item.label, "Done"} {
			if err := tr.Click(label); err != nil {
				t.Fatalf("switch to %s: %s: %v", item.label, label, err)
			}
			tr.Advance(300 * time.Millisecond)
		}
		cfg := data.LoadSystemConfig(root)
		if !cfg.FanHands || !app.SetFanHands.Get() {
			t.Fatalf("%s changed the saved fan preference", item.label)
		}
		if app.duelLayout() != item.id || cfg.DuelLayout != item.id || cfg.Field3D != item.angled || cfg.Field3D == app.SetTopdownField.Get() {
			t.Fatalf("%s: active=%s saved=%s 3D=%v", item.label, app.duelLayout(), cfg.DuelLayout, cfg.Field3D)
		}
		if dc.Session.State != st || st.Turn != 3 || !st.ActivePrompt.CanEP {
			t.Fatal("layout changed the duel state")
		}
		end := "EP"
		if item.id == data.LayoutArena {
			if err := tr.Click(app.T("duel.phase_main_1")); err != nil {
				t.Fatal(err)
			}
			end = app.T("duel.end_turn")
		}
		if err := tr.Click(end); err != nil || st.ActivePrompt.Kind != duel.PromptNone {
			t.Fatalf("%s End Phase action did not submit the prompt: %v", item.label, err)
		}
		st.ActivePrompt = st.LastPrompt
		dc.Version.Set(dc.Version.Get() + 1)
		tr.Frame()
	}
	tr.Resize(390, 844)
	tr.Frame()
	for _, label := range []string{"Settings", "YGO Omega", "3D Field", "Straight", "Done"} {
		if err := tr.Click(label); err != nil {
			t.Fatalf("compact match settings: %s: %v", label, err)
		}
		tr.Advance(300 * time.Millisecond)
	}
	restored := NewApp(root, nil)
	if restored.duelLayout() != data.LayoutOmega || !restored.SetField3D.Get() || restored.SetFanHands.Get() {
		t.Fatal("perspective and straight hands did not survive reopening the client")
	}
}

func TestDuelFieldAppearance(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	app.SetDuelLayout.Set(data.LayoutMinimalist)
	app.SetField3D.Set(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	tr := ui.NewTester(dc.Render, 1280, 800)
	defer tr.Close()
	tr.Frame()
	before := tr.Image()
	ref := duel.ZoneRef{Loc: duel.LocMZone, Seq: 2}
	center := dc.windowZoneAnchors()[ref]
	for _, label := range []string{"Settings", "Teal", "50%", "Bold", "Done"} {
		if err := tr.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tr.Advance(300 * time.Millisecond)
	}
	after := tr.Image()
	if dc.windowZoneAnchors()[ref] != center {
		t.Fatal("field appearance changed the zone position")
	}
	x, y := int(center.X), int(center.Y)
	if changedPixelCount(before, after, image.Rect(x-30, y-30, x+30, y+30)) < 3000 {
		t.Fatal("playmat did not update in the current duel")
	}
	cfg := data.LoadSystemConfig(root)
	if cfg.PlaymatTint != data.MatTintTeal || cfg.FieldDimming != 50 || cfg.ZoneOutline != data.OutlineBold {
		t.Fatalf("saved appearance: tint=%q dim=%d outlines=%q", cfg.PlaymatTint, cfg.FieldDimming, cfg.ZoneOutline)
	}
}

func TestDuelFanAndPositionChoices(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	app.SetDuelLayout.Set(data.LayoutOmega)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	for con := range 2 {
		for i := range 5 {
			st.Hand[con] = append(st.Hand[con], &duel.FieldCard{Con: con, Loc: duel.LocHand, Seq: i})
		}
	}
	tr := ui.NewTester(dc.Render, 1280, 720)
	defer tr.Close()
	tr.Frame()
	for _, fan := range []bool{true, false} {
		app.SetFanHands.Set(fan)
		tr.Advance(350 * time.Millisecond)
		anchors := dc.windowZoneAnchors()
		for con := range 2 {
			edge := anchors[duel.ZoneRef{Con: con, Loc: duel.LocHand, Seq: 0}]
			mid := anchors[duel.ZoneRef{Con: con, Loc: duel.LocHand, Seq: 2}]
			if (math.Abs(float64(edge.Y-mid.Y)) > 1) != fan {
				t.Fatalf("player %d fan=%v: edge %v center %v", con, fan, edge, mid)
			}
		}
	}
	tr.Resize(390, 844)
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptSelectPosition, Title: "Choose position", PosMask: uint8(duel.PosFaceUpAttack | duel.PosFaceDownDefense)}
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	if _, ok := tr.Find(app.T("duel.pos_def")); ok {
		t.Fatal("illegal defense option shown")
	}
	if err := tr.Click(app.T("duel.pos_set")); err != nil || st.ActivePrompt.Kind != duel.PromptNone {
		t.Fatalf("failed to submit set position: %v", err)
	}
}

func TestCenterCardForEitherPlayer(t *testing.T) {
	art := data.NewArtCache(t.TempDir(), false, nil)
	art.SetAllowNetwork(false)
	now := time.Unix(100, 0)
	render := func(con int, kind duel.VisualEventKind, code uint32) *image.RGBA {
		fx := NewDuelFX(art)
		fx.PushAt(duel.VisualEvent{Kind: kind, Code: code, ToCon: con, ToLoc: duel.LocMZone, ToSeq: 0}, now)
		fx.SetFixedNow(now.Add(350 * time.Millisecond))
		tr := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(fx.Paint)
		}, 1000, 800)
		defer tr.Close()
		tr.Frame()
		return tr.Image()
	}
	for _, kind := range []duel.VisualEventKind{duel.VisualSummon, duel.VisualChain} {
		for con := range 2 {
			base, shown := render(con, kind, 0), render(con, kind, 123)
			if diff := changedPixelCount(base, shown, image.Rect(390, 240, 610, 560)); diff < 60000 {
				t.Fatalf("expected a large centered preview for player %d kind %v, changed %d pixels", con, kind, diff)
			}
		}
	}
}
