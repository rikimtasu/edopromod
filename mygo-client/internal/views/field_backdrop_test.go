package views

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
