package views

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFieldSpellUsesCardIllustrationWhenFieldPackMissing(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	st.SZone[0][5] = &duel.FieldCard{Code: 303, Pos: duel.PosFaceUpAttack}
	if dc.fieldSpellBackdrop(st).full.bm != nil {
		t.Fatal("missing art should leave the mat visible, not show the sleeve")
	}
	// Simulate the card arriving after a negative lookup. The red frame and
	// effect text must stay outside the blue illustration crop.
	img := image.NewRGBA(image.Rect(0, 0, 100, 150))
	for y := 0; y < 150; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 11 && x <= 89 && y >= 26 && y <= 106 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	path := filepath.Join(root, "pics", "303.png")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	shot := renderFieldBackdropPreview(t, dc, st)
	for _, pt := range []image.Point{{3, 3}, {100, 50}, {196, 96}} {
		if c := shot.RGBAAt(pt.X, pt.Y); c.B < 150 || c.R > 20 {
			t.Fatalf("card frame leaked at %v: %v", pt, c)
		}
	}
	writeSolidFieldArt(t, filepath.Join(root, "pics", "field", "303.png"), color.RGBA{G: 255, A: 255})
	app.Art.ClearCache()
	if c := renderFieldBackdropPreview(t, dc, st).RGBAAt(100, 50); c.G < 150 {
		t.Fatalf("dedicated field art did not take priority: %v", c)
	}
}

func TestFieldImageChangesAndResetsDuringMatch(t *testing.T) {
	root := t.TempDir()
	bg := filepath.Join(root, "wall.png")
	mat := filepath.Join(root, "mat.png")
	writeSolidFieldArt(t, bg, color.RGBA{R: 255, A: 255})
	writeSolidFieldArt(t, mat, color.RGBA{G: 255, A: 255})
	writeSolidFieldArt(t, filepath.Join(root, "pics", "field", "303.png"), color.RGBA{B: 255, A: 255})
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	app.SetFieldSpellBackdrop.Set(true)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	st.SZone[0][5] = &duel.FieldCard{Code: 303, Loc: duel.LocSZone, Seq: 5, Pos: duel.PosFaceUpAttack}
	tr := ui.NewTester(dc.Render, 1280, 720)
	defer tr.Close()
	frame := func() *image.RGBA {
		tr.Advance(100 * time.Millisecond)
		src := tr.Image()
		out := image.NewRGBA(src.Bounds())
		copy(out.Pix, src.Pix)
		return out
	}
	base := frame()
	app.applyFieldImage(bg, false)
	withBG := frame()
	outside := image.Rect(400, 80, 650, 130)
	if changedPixelCount(base, withBG, outside) < 5000 {
		t.Fatal("background did not refresh outside the playmat")
	}
	app.applyFieldImage(mat, true)
	withMat := frame()
	inside := image.Rect(640, 240, 950, 430)
	if changedPixelCount(withBG, withMat, inside) < 16000 {
		t.Fatal("custom playmat did not replace field art")
	}
	app.applyFieldImage(filepath.Join(root, "broken.png"), true)
	if app.SetCustomPlaymat.Get() != mat || app.Art.Playmat() == nil {
		t.Fatal("failed selection lost previous playmat")
	}
	reopened := NewApp(root, nil)
	if reopened.Art.Playmat() == nil || reopened.Art.CustomBackground() == nil || !reopened.SetFieldSpellBackdrop.Get() {
		t.Fatal("images or Field Spell setting lost on restart")
	}
	app.applyFieldImage("", true)
	if diff := changedPixelCount(frame(), withBG, inside); diff > 100 {
		t.Fatalf("reset did not restore active spell: %d pixels", diff)
	}
	app.applyFieldImage("", false)
	if diff := changedPixelCount(frame(), base, outside); diff > 100 {
		t.Fatalf("background reset failed: %d pixels", diff)
	}
	st.SZone[0][5] = nil
	dc.Version.Set(dc.Version.Get() + 1)
	if changedPixelCount(frame(), base, inside) < 16000 {
		t.Fatal("spell art remained after the card left the field")
	}
}

func TestResetAutoDetectedPlaymatSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	writeSolidFieldArt(t, filepath.Join(root, "textures", "playmat.png"), color.RGBA{B: 200, A: 255})
	app := NewApp(root, nil)
	if app.Art.Playmat() == nil {
		t.Fatal("expected automatic playmat")
	}
	app.applyFieldImage("", true)
	if NewApp(root, nil).Art.Playmat() != nil {
		t.Fatal("the reset playmat returned on restart")
	}
}

func TestOpponentPlaymatSurvivesRestartAndPlayerReset(t *testing.T) {
	root := t.TempDir()
	p1 := filepath.Join(root, "bottom.png")
	p2 := filepath.Join(root, "top.png")
	writeSolidFieldArt(t, p1, color.RGBA{R: 200, A: 255})
	writeSolidFieldArt(t, p2, color.RGBA{B: 200, A: 255})
	a := NewApp(root, nil)
	a.applySplitPlaymatP2(p2)
	if NewApp(root, nil).Art.Playmat() == nil {
		t.Error("opponent-only playmat vanished on restart")
	}
	a.applyFieldImage(p1, true)
	a.applySplitPlaymatP2(filepath.Join(root, "missing.png"))
	if a.SetCustomPlaymatP2.Get() != p2 {
		t.Error("a failed pick replaced the saved opponent image")
	}
	a.applyFieldImage("", true)
	if a.Art.Playmat() == nil || a.SetCustomPlaymatP2.Get() != p2 {
		t.Error("clearing just the player image also cleared the opponent image")
	}
}

func TestFieldSpellBackdropCodes(t *testing.T) {
	card := func(code, pos uint32) *duel.FieldCard {
		return &duel.FieldCard{Code: code, Pos: pos}
	}
	for _, tc := range []struct {
		name            string
		local, opponent *duel.FieldCard
		wantLocal       uint32
		wantOpponent    uint32
	}{
		{name: "none"},
		{name: "local only", local: card(10, duel.PosFaceUpAttack), wantLocal: 10},
		{name: "opponent only", opponent: card(20, duel.PosFaceUpDefense), wantOpponent: 20},
		{name: "equal", local: card(30, duel.PosFaceUpAttack), opponent: card(30, duel.PosFaceUpDefense), wantLocal: 30, wantOpponent: 30},
		{name: "different", local: card(40, duel.PosFaceUpAttack), opponent: card(50, duel.PosFaceUpAttack), wantLocal: 40, wantOpponent: 50},
		{name: "face down ignored", local: card(60, duel.PosFaceDownDefense)},
		{name: "zero code ignored", local: card(0, duel.PosFaceUpAttack)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &duel.DuelState{}
			st.SZone[0][5] = tc.local
			st.SZone[1][5] = tc.opponent
			if local, opponent := fieldSpellBackdropCodes(st); local != tc.wantLocal || opponent != tc.wantOpponent {
				t.Fatalf("fieldSpellBackdropCodes = (%d, %d), want (%d, %d)", local, opponent, tc.wantLocal, tc.wantOpponent)
			}
		})
	}
}

func TestFieldSpellBackdropRequires3DOptInAndNoCustomPlaymat(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		field3D, enabled, mat bool
		want                  bool
	}{
		{name: "enabled default table", field3D: true, enabled: true, want: true},
		{name: "setting off", field3D: true},
		{name: "2D field unchanged", enabled: true},
		{name: "custom playmat wins", field3D: true, enabled: true, mat: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRenderFieldSpellBackdrop(tc.field3D, tc.enabled, tc.mat); got != tc.want {
				t.Fatalf("shouldRenderFieldSpellBackdrop = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRenderFieldSpellBackdropSplitsDifferentPlayerArt(t *testing.T) {
	root := t.TempDir()
	writeSolidFieldArt(t, filepath.Join(root, "pics", "field", "101.png"), color.RGBA{R: 240, A: 255})
	writeSolidFieldArt(t, filepath.Join(root, "pics", "field", "202.png"), color.RGBA{B: 240, A: 255})
	app := &App{Art: data.NewArtCache(root, false, nil)}
	dc := &DuelController{App: app}
	st := &duel.DuelState{}
	st.SZone[0][5] = &duel.FieldCard{Code: 101, Pos: duel.PosFaceUpAttack}
	st.SZone[1][5] = &duel.FieldCard{Code: 202, Pos: duel.PosFaceUpAttack}

	img := renderFieldBackdropPreview(t, dc, st)
	top, bottom := img.RGBAAt(100, 25), img.RGBAAt(100, 75)
	if top.B <= top.R {
		t.Fatalf("opponent half is not using opponent blue art: top pixel=%v", top)
	}
	if bottom.R <= bottom.B {
		t.Fatalf("local half is not using local red art: bottom pixel=%v", bottom)
	}
}

func TestArenaFieldSpellBackdropDesktopAndCompact(t *testing.T) {
	root := t.TempDir()
	writeSolidFieldArt(t, filepath.Join(root, "pics", "field", "303.png"), color.RGBA{R: 220, G: 110, B: 40, A: 255})
	for _, tc := range []struct {
		name          string
		width, height int
		compact       bool
	}{
		{name: "desktop", width: 1200, height: 800},
		{name: "compact", width: 390, height: 700, compact: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			without := renderArenaBackdrop(t, root, tc.width, tc.height, tc.compact, false)
			with := renderArenaBackdrop(t, root, tc.width, tc.height, tc.compact, true)
			if changed := changedPixelCount(without, with, image.Rect(0, 0, tc.width, tc.height)); changed < 500 {
				t.Fatalf("enabled Field Spell art barely changed the %s duel field: changed pixels=%d", tc.name, changed)
			}
		})
	}
}

func writeSolidFieldArt(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func renderFieldBackdropPreview(t *testing.T, dc *DuelController, st *duel.DuelState) *image.RGBA {
	t.Helper()
	backdrop := dc.fieldSpellBackdrop(st)
	view := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.RGB(12, 14, 22), 0)
			backdrop.draw(p, r)
		})
	}
	tr := ui.NewTester(view, 200, 100)
	defer tr.Close()
	tr.Frame()
	return tr.Image()
}

func renderArenaBackdrop(t *testing.T, root string, width, height int, compact, enabled bool) *image.RGBA {
	t.Helper()
	app := &App{
		Root:                  root,
		Art:                   data.NewArtCache(root, false, nil),
		SetField3D:            ui.NewSignal(true),
		SetFieldSpellBackdrop: ui.NewSignal(enabled),
		SetUILang:             ui.NewSignal("en"),
	}
	dc := AttachDuelController(app)
	st := &duel.DuelState{}
	st.SZone[0][5] = &duel.FieldCard{Code: 303, Pos: duel.PosFaceUpAttack}
	dc.Session = &duel.Session{Mode: "solo", State: st}
	view := func() { dc.renderArenaPlaymat(st, compact) }
	tr := ui.NewTester(view, float32(width), float32(height))
	defer tr.Close()
	tr.Frame()
	return tr.Image()
}
