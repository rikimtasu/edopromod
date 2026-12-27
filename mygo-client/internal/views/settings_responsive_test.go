package views

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsMediumWidthUsesSingleColumn(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	tr := ui.NewTester(app.renderSettings, 900, 2200)
	defer tr.Close()
	tr.Frame()

	profile, ok := tr.Find(app.T("settings.profile_display"))
	if !ok {
		t.Fatal("profile section is missing")
	}
	duel, ok := tr.Find(app.T("settings.duel_options"))
	if !ok {
		t.Fatal("duel section is missing")
	}
	if duel.Y < profile.Y+200 {
		t.Fatalf("settings sections still sit side-by-side at medium width: profile=%v duel=%v", profile, duel)
	}
}
