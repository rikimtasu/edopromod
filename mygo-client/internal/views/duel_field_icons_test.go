package views

import (
	"image"
	"image/color"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFieldIconsToggleDuringDuel(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	app.SetDuelLayout.Set(data.LayoutArena)
	if !app.showFieldIcons() {
		t.Fatal("field icons should appear by default")
	}
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	tr := ui.NewTester(dc.Render, 1280, 800)
	defer tr.Close()
	tr.Frame()
	before := tr.Image()
	anchors := dc.windowZoneAnchors()
	click := func(label string) {
		t.Helper()
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click(app.T("nav.settings"))
	tr.Frame()
	click(app.T("duel.show_field_icons"))
	if app.showFieldIcons() || data.LoadSystemConfig(root).ShowFieldIcons {
		t.Fatal("disabling icons from duel settings did not save")
	}
	click(app.T("common.done"))
	// Let the dialog leave before comparing the painted board.
	tr.Advance(300 * time.Millisecond)
	after := tr.Image()
	afterAnchors := dc.windowZoneAnchors()
	for _, ref := range []duel.ZoneRef{
		{Loc: duel.LocMZone, Seq: 2}, {Loc: duel.LocMZone, Seq: 5},
		{Loc: duel.LocSZone, Seq: 0}, {Loc: duel.LocSZone, Seq: 5},
		{Loc: duel.LocDeck, Seq: -1}, {Loc: duel.LocGrave, Seq: -1}, {Loc: duel.LocRemoved, Seq: -1},
	} {
		pt, ok := anchors[ref]
		if !ok || afterAnchors[ref] != pt {
			t.Fatalf("zone moved or disappeared after disabling icons: %+v", ref)
		}
		x, y := int(pt.X), int(pt.Y)
		if changedPixelCount(before, after, image.Rect(x-15, y-15, x+15, y+15)) < 32 {
			t.Errorf("expected the icon to disappear at %+v", ref)
		}
	}
	for _, label := range []string{"DECK 0", "EX 0", "GY", "BAN"} {
		if !tr.HasExactText(label) {
			t.Errorf("pile label %q disappeared", label)
		}
	}
	tr.ClickAt(anchors[duel.ZoneRef{Loc: duel.LocGrave, Seq: -1}])
	if !dc.PileModalOpen.Get() {
		t.Fatal("graveyard should still open with icons hidden")
	}
	if NewApp(root, nil).showFieldIcons() {
		t.Fatal("reopening the client restored hidden icons")
	}
}

func TestHiddenFieldIconsKeepLinkedZoneOutline(t *testing.T) {
	for _, layout := range []string{data.LayoutArena, data.LayoutMinimalist, data.LayoutOmega, data.LayoutClassic} {
		view := func(linked bool) *image.RGBA {
			tr := ui.NewTester(func() {
				ui.Box().Style(s.Width(80), s.Height(80)).Draw(func(p *ui.Painter, r ui.Rect) {
					paintLayoutSlot(p, r, layout, 0, duel.LocMZone, 5, "EMZ", false, linked, false)
				})
			}, 80, 80)
			defer tr.Close()
			tr.Frame()
			return tr.Image()
		}
		base, linked := view(false), view(true)
		if changedPixelCount(base, linked, image.Rect(20, 20, 60, 60)) != 0 {
			t.Errorf("%s: linked zone still shows a center icon", layout)
		}
		if changedPixelCount(base, linked, linked.Bounds()) < 100 {
			t.Errorf("%s: linked zone outline disappeared", layout)
		}
	}
}

func TestFieldGlyphsAtCompactSize(t *testing.T) {
	for name, glyph := range map[string]*ui.SVG{
		"blue": pendulumRight, "red": pendulumLeft, "field": fieldSpellGlyph, "link": linkGlyph,
		"monster": monsterGlyph, "spell": spellTrapGlyph, "grave": graveGlyph, "banish": banishedGlyph, "deck": deckGlyph,
	} {
		if unsupported := glyph.Unsupported(); len(unsupported) > 0 {
			t.Errorf("%s: unsupported SVG shapes: %v", name, unsupported)
		}
		img := glyph.Image(20, 20, color.White)
		pixels := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 64 {
				pixels++
			}
		}
		if pixels < 32 || pixels > 300 {
			t.Errorf("%s has %d visible pixels at compact size", name, pixels)
		}
	}
}

func TestPendulumScaleOrientation(t *testing.T) {
	_, blue := pendulumSymbol(0, 0)
	_, red := pendulumSymbol(0, 4)
	if blue == red {
		t.Fatal("scale colors should differ")
	}
	for _, pair := range [][2]int{{0, 4}, {6, 7}} {
		for con := range 2 {
			left, lc := pendulumSymbol(con, pair[0])
			right, rc := pendulumSymbol(con, pair[1])
			if lc != blue || rc != red {
				t.Fatalf("controller %d scale colors reversed", con)
			}
			if con == 1 {
				left, right = right, left
			}
			if left != pendulumRight || right != pendulumLeft {
				t.Fatalf("controller %d scale tips must face inward", con)
			}
		}
	}
}

func TestScreenLinkMarkersRotationForOpponent(t *testing.T) {
	// Player markers stay unchanged
	m := data.LinkBL | data.LinkBR | data.LinkT
	if got := screenLinkMarkers(m, 0); got != m {
		t.Fatalf("player link markers changed: got %#x want %#x", got, m)
	}
	// Opponent markers rotate 180 degrees: BL->TR, BR->TL, T->B
	wantOpp := data.LinkTR | data.LinkTL | data.LinkB
	if got := screenLinkMarkers(m, 1); got != wantOpp {
		t.Fatalf("opponent link markers = %#x, want %#x", got, wantOpp)
	}
}

func TestComputeLinkedMonsterZonesEMZAlignment(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			1001: {ID: 1001, Type: data.TypeMonster | data.TypeLink, LevelRaw: 2, DEF: int32(data.LinkBL | data.LinkBR)},
			1002: {ID: 1002, Type: data.TypeMonster | data.TypeLink, LevelRaw: 1, DEF: int32(data.LinkB)},
		},
	}
	st := &duel.DuelState{DB: db}
	// Player Link-2 (BL + BR) in Left EMZ (M5) should point to Player M0 and Player M2!
	st.MZone[0][5] = &duel.FieldCard{Code: 1001, Con: 0, Loc: duel.LocMZone, Seq: 5, Pos: duel.PosFaceUpAttack}
	// Opponent Link-1 (B in opponent's frame -> T in screen space -> Opp M1) in Opp Left EMZ (Opp M5 = screen Right EMZ)
	st.MZone[1][5] = &duel.FieldCard{Code: 1002, Con: 1, Loc: duel.LocMZone, Seq: 5, Pos: duel.PosFaceUpAttack}

	linked := computeLinkedMonsterZones(st)
	if !linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 0}] {
		t.Fatalf("expected Player M0 to be linked by Left EMZ BL arrow")
	}
	if !linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 2}] {
		t.Fatalf("expected Player M2 to be linked by Left EMZ BR arrow")
	}
	if linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 1}] {
		t.Fatalf("did not expect Player M1 to be linked by BL/BR arrows")
	}
	if !linked[duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 1}] {
		t.Fatalf("expected Opp M1 to be linked by Opp Right EMZ (Opp M5) Down arrow")
	}
}

func TestStatDeltaColor(t *testing.T) {
	base := s.Hex("#F8FAFC")
	if got := statDeltaColor(2500, 2500, base); got != base {
		t.Fatalf("unchanged stat should keep base color")
	}
	if got := statDeltaColor(3000, 2500, base); got != s.Hex("#4ADE80") {
		t.Fatalf("buffed stat should be emerald")
	}
	if got := statDeltaColor(1800, 2500, base); got != s.Hex("#F87171") {
		t.Fatalf("debuffed stat should be crimson")
	}
}
