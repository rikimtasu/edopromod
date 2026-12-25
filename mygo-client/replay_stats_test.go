package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/views"
	"github.com/egoist/mygo/ui"
)

// Optional visual check of the newest replay. Replace participant names and
// the filename before rebuilding the board or generating the match summary.
func TestReplayStatsScreens(t *testing.T) {
	root := os.Getenv("REPLAY_AUDIT_ROOT")
	if root == "" {
		t.Skip("set REPLAY_AUDIT_ROOT to the game folder containing replay/")
	}
	files := duel.ListReplays(root)
	if len(files) == 0 {
		t.Fatal("no replay files")
	}
	a := views.NewApp(data.ResolveRuntimeRoot(), nil)
	a.Art.SetAllowNetwork(false)
	a.LoadSync()
	a.Art = data.NewArtCache(root, false, nil)
	a.Art.SetAllowNetwork(false)
	a.SetShowFPS.Set(false)
	dc := views.AttachDuelController(a)
	s, err := duel.StartReplayWithDispatch(a.Root, a.GetDB(), files[0].Path, nil, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.State.PlayerNames = [2]string{"Player", "Opponent"}
	s.State.Title = "Replay"
	s.ReplayFile.Name = "Replay"
	s.ReplayFile.Players = []string{"Player", "Opponent"}
	s.ReplayRestart()
	s.ReplayTogglePause()
	dc.Session = s
	a.ActiveTab.Set(views.TabDuel)
	tr := ui.NewTester(a.View, 1440, 900)
	defer tr.Close()
	out := filepath.Join("..", "build", "mygo_shots", "replay")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	shot := func(name string) {
		dc.Version.Set(dc.Version.Get() + 1)
		tr.Advance(300 * time.Millisecond)
		saveShot(t, tr, out, name+".png")
	}
	shot("opening")
	dc.RailTab.Set("lp")
	s.ReplayJumpTo(len(s.ReplayFile.Packets) - 1)
	shot("field")
	s.ReplayJumpTo(len(s.ReplayFile.Packets))
	shot("summary")
}
