package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"github.com/egoist/mygo/ui"
)

func TestFullCardPreviewWithOCGStyle(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	app.Art.SetArtStyle(data.ArtStyleOCG, "English")
	card := &data.Card{ID: 101, Name: "Preview fixture", Desc: "Draw one card.", Type: data.TypeSpell}
	app.DB = &data.CardDB{Cards: map[uint32]*data.Card{card.ID: card}}
	app.DBReady.Set(true)
	app.CurrentDeck.Set(&data.Deck{Name: "Starter", Main: []uint32{card.ID}})
	app.ActiveTab.Set(TabHome)
	tr := ui.NewTester(app.View, 1280, 800)
	defer tr.Close()
	tr.Frame()
	click := func(key string) {
		t.Helper()
		if err := tr.Click(app.T(key)); err != nil {
			t.Fatal(err)
		}
		tr.Advance(250 * time.Millisecond)
	}
	click("card.preview")
	if !app.ArtLightboxOpen.Get() || app.ArtLightboxFullArt.Get() || app.ArtLightboxCode.Get() != card.ID {
		t.Fatal("Home did not open the showcase card in Full Card mode")
	}
	for _, size := range [][2]float32{{1280, 800}, {720, 600}, {390, 844}, {360, 640}} {
		w, h := size[0], size[1]
		tr.Resize(w, h)
		tr.Frame()
		for _, label := range []string{app.T("card.full_card"), app.T("card.full_art"), app.T("common.close"), card.Name, card.Desc} {
			visibleControl(t, tr, label, w, h)
		}
	}
	click("card.full_art")
	if !app.ArtLightboxFullArt.Get() || !tr.HasExactText(card.Desc) {
		t.Fatal("the optional illustration view should retain the card text")
	}
	click("card.fullscreen")
	if !app.ArtLightboxFullScreen.Get() {
		t.Fatal("clicking Full Screen did not open full-screen card art display")
	}
	click("common.close")
	if app.ArtLightboxFullScreen.Get() {
		t.Fatal("clicking Close in full-screen did not exit full-screen overlay")
	}
	click("common.close")
	click("home.key_card")
	if !app.ArtLightboxOpen.Get() || app.ArtLightboxFullArt.Get() || app.ArtLightboxFullScreen.Get() || app.Art.EffectiveStyle() != data.ArtStyleOCG {
		t.Fatal("reopening should restore Full Card without changing the global style")
	}
}
