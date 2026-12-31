package views

import (
	"image/color"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
	"github.com/egoist/mygo/ui"
)

func TestLobbyBackgroundFallback(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	tr := ui.NewTester(app.View, 1680, 900)
	defer tr.Close()
	// The right margin stays clear of the lobby panels.
	sample := func() color.RGBA {
		tr.Frame()
		return tr.Image().RGBAAt(1640, 260)
	}
	sky := sample()
	if sky.B < 60 || sky.B <= sky.R {
		t.Fatalf("missing default lobby sky: %v", sky)
	}
	path := filepath.Join(app.Root, "wall.png")
	writeSolidFieldArt(t, path, color.RGBA{R: 255, A: 255})
	if !app.Art.SetCustomBackground(path) || sample().R <= sky.R {
		t.Fatal("custom background did not replace the lobby sky")
	}
	app.Art.SetCustomBackground("")
	if sample() != sky {
		t.Fatal("reset did not restore the lobby sky")
	}
}

func TestHomeDeckSearch(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	for _, name := range []string{"Starter", "Dragon Control"} {
		d := &data.Deck{Path: filepath.Join(data.DeckDir(app.Root), name+".ydk"), Main: []uint32{1}}
		if err := data.SaveDeck(d); err != nil {
			t.Fatal(err)
		}
	}
	app.RefreshDeckList("Starter")
	tr := ui.NewTester(app.renderHome, 390, 844)
	defer tr.Close()
	tr.Frame()
	switcher := app.T("home.switch")
	search := func() {
		t.Helper()
		if err := tr.Click(switcher); err != nil {
			t.Fatal(err)
		}
		tr.Type("control")
		tr.Frame()
		visibleControl(t, tr, "Dragon Control", 390, 844)
		if app.CurrentDeck.Get().Name != "Starter" || app.SelectedDeck.Get() != "Starter" {
			t.Fatal("typing changed the loaded deck")
		}
	}
	search()
	tr.Key(0, ui.KeyEscape)
	tr.Frame()
	if app.CurrentDeck.Get().Name != "Starter" || tr.HasExactText("Dragon Control") {
		t.Fatal("cancelling a search should close the list and leave the deck unchanged")
	}
	tr.Type("nothing matches")
	tr.Frame()
	if !tr.HasExactText(app.T("org.no_match")) {
		t.Fatal("an empty search should show a message")
	}
	tr.Key(0, ui.KeyEscape)
	search()
	app.Art.Version.Set(app.Art.Version.Get() + 1)
	tr.Frame()
	if !tr.Focused(switcher) || !tr.HasExactText("Dragon Control") {
		t.Fatalf("art refresh disrupted deck search: %v", tr.Texts())
	}
	tr.Key(0, ui.KeyEnter)
	tr.Frame()
	if app.CurrentDeck.Get().Name != "Dragon Control" || app.SelectedDeck.Get() != "Dragon Control" || app.SoloPlayerDeck.Get() != "Dragon Control" {
		t.Fatalf("confirming the filtered result should update Home, Deck Editor and Solo: %q, %q, %q; %v", app.CurrentDeck.Get().Name, app.SelectedDeck.Get(), app.SoloPlayerDeck.Get(), tr.Texts())
	}
	if err := tr.Click(switcher); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click("Starter"); err != nil || app.CurrentDeck.Get().Name != "Starter" {
		t.Fatalf("clicking a deck in the list did not load it: %v", err)
	}
	app.DeckDirty.Set(true)
	tr.Frame()
	if _, ok := tr.Find(switcher); ok || !tr.HasExactText(app.T("home.save_first")) {
		t.Fatal("an unsaved deck must not be replaceable from Home")
	}
}

func TestHomeActivityLinks(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	tr := ui.NewTester(app.renderHome, 1280, 800)
	defer tr.Close()
	for _, link := range []struct{ key, tab string }{
		{"home.all_matches", "history"},
		{"home.replays", "replays"},
		{"home.all_replays", "replays"},
	} {
		app.ActiveTab.Set(TabHome)
		app.ReplayQuery.Set("filtered")
		app.ReplayStarOnly.Set(true)
		tr.Frame()
		if err := tr.Click(app.T(link.key)); err != nil {
			t.Fatal(err)
		}
		if app.ActiveTab.Get() != TabReplays || app.ReplaysSubTab.Get() != link.tab {
			t.Errorf("%s opened %s / %s", link.key, app.ActiveTab.Get(), app.ReplaysSubTab.Get())
		}
		if link.key == "home.all_replays" && (app.ReplayQuery.Get() != "" || app.ReplayStarOnly.Get()) {
			t.Error("All replays should show unfiltered results")
		}
	}
}

func TestHomeLayout(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	app.Exit = func() {}
	app.ClockText.Set("23:59")
	app.ActiveTab.Set(TabHome)
	const name = "[Tactical-Try Deck] Decisive Strike Cyber Dragon — Championship Edition"
	app.CurrentDeck.Set(&data.Deck{Name: name, Main: []uint32{1}})
	app.DeckNames.Set([]string{name, "Starter"})
	app.MatchHistory.Set([]data.MatchRecord{{CoinKnown: true, WonCoin: true, Won: true}})
	tr := ui.NewTester(app.View, 390, 844)
	defer tr.Close()
	for _, lang := range []string{"en", "ja", "zh"} {
		app.SetUILang.Set(lang)
		for _, w := range []float32{360, 390, 720, 999, 1000, 1200, 1440} {
			tr.Resize(w, 844)
			tr.Frame()
			for _, key := range []string{"home.switch", "home.edit", "deck.test_hand", "home.online", "home.duel", "home.decks", "home.replays", "home.rps", "home.exit"} {
				visibleControl(t, tr, app.T(key), w, 844)
			}
			home := visibleControl(t, tr, app.T("nav.home"), w, 844)
			if w >= 1000 && home.Y+home.H > 50 {
				t.Errorf("%s at %g: laptop navigation should fit in one row: %v", lang, w, home)
			}
			if w >= 1000 {
				last := visibleControl(t, tr, app.T("nav.replays"), w, 844)
				clock := visibleControl(t, tr, "23:59", w, 844)
				if last.X+last.W+52 > clock.X {
					t.Errorf("%s at %g: navigation overlaps FPS counter: %v, clock %v", lang, w, last, clock)
				}
			}
		}
	}
}
