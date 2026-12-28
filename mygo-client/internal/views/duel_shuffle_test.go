package views

import (
	"image"
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShufflePerspective(t *testing.T) {
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	st.LocalPlayer = 1
	st.ApplyMessage(duel.MsgShuffleDeck, []byte{1}, false)
	st.ApplyMessage(duel.MsgShuffleExtra, []byte{0, 0, 0, 0, 0}, false)
	st.ApplyMessage(duel.MsgShuffleHand, []byte{1, 0, 0, 0, 0}, false)
	if st.DeckShuffledAt[0].IsZero() || st.ExtraShuffledAt[1].IsZero() || st.HandShuffledAt[0].IsZero() || !st.DeckShuffledAt[1].IsZero() || !st.ExtraShuffledAt[0].IsZero() || !st.HandShuffledAt[1].IsZero() {
		t.Fatal("shuffle applied to the wrong pile or player")
	}
}

func TestStackShuffleSettles(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	dc := AttachDuelController(a)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	tr := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = dc.Version.Get()
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
				dc.renderPileZoneScaled(st, "DECK", 35, nil, s.Transparent, nil, 0, "", false, 1, true)
				dc.renderPileZoneScaled(st, "EX", 15, nil, s.Transparent, nil, 0, duel.PileZoneExtra, false, 1, true)
			})
		})
	}, 152, 94)
	defer tr.Close()
	tr.Frame()
	rest := tr.Image()
	st.DeckShuffledAt[0] = tr.Now()
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	tr.Advance(shuffleDuration / 4)
	mid := tr.Image()
	if changedPixelCount(rest, mid, image.Rect(0, 0, 76, 74)) < 150 || changedPixelCount(rest, mid, image.Rect(76, 0, 152, 94)) != 0 {
		t.Fatal("only the main deck should move during a main deck shuffle")
	}
	tr.Advance(time.Second)
	if changedPixelCount(rest, tr.Image(), rest.Bounds()) != 0 {
		t.Fatal("deck did not return to rest")
	}
	a.SetNoAnimations.Set(true)
	st.ExtraShuffledAt[0] = tr.Now()
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	tr.Advance(shuffleDuration / 4)
	if changedPixelCount(rest, tr.Image(), rest.Bounds()) != 0 {
		t.Fatal("shuffle ignored No Animations")
	}
}
