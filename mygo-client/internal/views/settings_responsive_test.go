package views

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsManualYGOProScriptSync(t *testing.T) {
	root := t.TempDir()
	dispatch := make(chan func(), 16)
	app := NewApp(root, func(f func()) { dispatch <- f })
	defer app.Audio.Close()
	app.Config.NoCheckUpdates = true
	app.SetNoCheckUpdates.Set(true)
	tr := ui.NewTester(app.renderSettings, 1280, 5400)
	defer tr.Close()
	tr.Frame()
	label := app.T("settings.sync_ygopro_scripts")
	visibleControl(t, tr, label, 1280, 5400)
	if os.Getenv("EDOPROMOD_TEST_LIVE_SYNC") != "1" {
		return
	}
	if err := tr.Click(label); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if !app.YGOProSyncing.Get() {
		t.Fatal("manual sync did not start with auto checks disabled")
	}
	timeout := time.After(2 * time.Minute)
	for app.YGOProSyncing.Get() {
		select {
		case fn := <-dispatch:
			fn()
		case <-timeout:
			t.Fatal("manual script sync timed out")
		}
	}
	profile := filepath.Join(root, "profiles", "ygopro")
	rev, err := os.ReadFile(filepath.Join(profile, "script", ".revision"))
	if err != nil || len(rev) != 40 || !strings.Contains(app.YGOProStatus.Get(), "up to date") {
		t.Fatalf("sync: %s, revision=%q, err=%v", app.YGOProStatus.Get(), rev, err)
	}
	for _, path := range []string{filepath.Join(root, "script"), filepath.Join(profile, "ocgcore_ygopro64.dll")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("script sync also touched %s", path)
		}
	}
}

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
