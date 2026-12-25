package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestOnlineHoldWatcherDuringRefresh(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	dc := AttachDuelController(a)
	queued := make(chan func(), 16)
	a.Dispatch = func(f func()) { queued <- f }
	sess := &duel.Session{Mode: "online", State: duel.NewDuelState(nil, "Test", "Player", "Opponent", 8000)}
	dc.Session = sess
	sess.SetChainHoldMode("force")
	var tick func()
	renders := 0
	tr := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = dc.Version.Get()
			renders++
			if renders == 2 {
				// Force one polling tick to overlap a rebuild. This region reads
				// only Version, so typing must never invalidate it.
				dc.startHoldWatcher(sess)
				select {
				case tick = <-queued:
				case <-time.After(2 * time.Second):
					t.Fatal("missing input poll")
				}
			}
			ui.Text("Duel")
		})
	}, 320, 240)
	defer tr.Close()
	defer dc.stopHoldWatcher()
	tr.Frame()
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	if tick == nil {
		t.Fatal("no refresh")
	}
	tick()
	before := renders
	dc.ChatInput.Set("typing")
	tr.Frame()
	if renders != before {
		t.Fatalf("the watcher wired chat input into an unrelated duel refresh: renders %d -> %d", before, renders)
	}
	if dc.ChainHoldBadge.Get() != "force" {
		t.Fatal("hold not shown")
	}
	// A tick already posted to the window can run after the next duel
	// starts. It must not restore the previous player's hold indicator.
	select {
	case late := <-queued:
		dc.stopHoldWatcher()
		dc.Session = &duel.Session{Mode: "online"}
		late()
		if dc.ChainHoldBadge.Get() != "" {
			t.Fatal("a queued poll from the previous duel restored its hold indicator")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing follow-up input poll")
	}
}
