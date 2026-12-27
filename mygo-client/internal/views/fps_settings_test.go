package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFPSSettingCanBeChangedFromBothMenus(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root, nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	app.ActiveTab.Set(TabSettings)
	tr := ui.NewTester(app.View, 1280, 800)
	defer tr.Close()
	tr.Frame()
	click := func(label string) {
		t.Helper()
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	showFPS := app.T("settings.show_fps")
	click(showFPS)
	if app.SetShowFPS.Get() || NewApp(root, nil).SetShowFPS.Get() {
		t.Fatal("turning off the FPS overlay from Settings should save immediately")
	}

	dc.Session = &duel.Session{Mode: "solo", State: duel.NewDuelState(nil, "", "Player", "Opponent", 8000)}
	app.DuelActive.Set(true)
	app.ActiveTab.Set(TabDuel)
	tr.Frame()
	click(app.T("nav.settings"))
	tr.Advance(250 * time.Millisecond)
	click(showFPS)
	if !app.SetShowFPS.Get() || !NewApp(root, nil).SetShowFPS.Get() {
		t.Fatal("turning on the FPS overlay from Match Settings should save immediately")
	}
}

func TestFPSSettingHidesBothCounters(t *testing.T) {
	for _, mode := range []string{"menu", "duel"} {
		t.Run(mode, func(t *testing.T) {
			app := NewApp(t.TempDir(), nil)
			if mode == "duel" {
				app.ActiveTab.Set(TabDuel)
				app.DuelActive.Set(true)
			}
			tr := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#243047"))).Children(func() {
					if mode == "duel" {
						app.renderFPSOverlay()
					} else {
						app.renderInlineTopFPS()
					}
				})
			}, 1280, 160)
			defer tr.Close()
			app.SetShowFPS.Set(false)
			tr.Frame()
			hidden := tr.Image()
			app.SetShowFPS.Set(true)
			tr.Frame()
			if changedPixelCount(hidden, tr.Image(), hidden.Bounds()) < 20 {
				t.Fatal("enabling FPS did not draw the counter")
			}
			app.SetShowFPS.Set(false)
			tr.Frame()
			if changedPixelCount(hidden, tr.Image(), hidden.Bounds()) != 0 {
				t.Fatal("disabling FPS left the counter visible")
			}
		})
	}
}
