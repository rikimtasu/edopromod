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

func TestDeckStack3DPerspectiveAndScaling(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	dc := AttachDuelController(a)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)

	// Left-column piles (Opponent Main Deck, Player Extra Deck) must expose their inner right wall (dx > 0),
	// while right-column piles (Player Main Deck, Opponent Extra Deck) must expose their inner left wall (dx < 0).
	oppMain := dc.deckStack(st, 1, false, 35, nil, true, 12)
	playerExtra := dc.deckStack(st, 0, true, 15, nil, true, 12)
	playerMain := dc.deckStack(st, 0, false, 35, nil, true, 12)
	oppExtra := dc.deckStack(st, 1, true, 15, nil, true, 12)

	_, _, dxOppMain, dyOppMain, baseOppMain, _ := oppMain.metrics(76, 94)
	_, _, dxPlayerEx, dyPlayerEx, _, _ := playerExtra.metrics(76, 94)
	_, _, dxPlayerMain, dyPlayerMain, basePlayerMain, _ := playerMain.metrics(76, 94)
	_, _, dxOppEx, _, _, _ := oppExtra.metrics(76, 94)

	if dxOppMain <= 0 || dxPlayerEx <= 0 {
		t.Fatalf("left-column decks must extrude inward (+dx), got oppMain=%v playerExtra=%v", dxOppMain, dxPlayerEx)
	}
	if dxPlayerMain >= 0 || dxOppEx >= 0 {
		t.Fatalf("right-column decks must extrude inward (-dx), got playerMain=%v oppExtra=%v", dxPlayerMain, dxOppEx)
	}
	if dyPlayerMain <= dyPlayerEx*1.7 {
		t.Fatalf("35-card Main Deck (%v) should be substantially taller than 15-card Extra Deck (%v)", dyPlayerMain, dyPlayerEx)
	}
	if dyOppMain <= dyPlayerMain {
		t.Fatalf("farther opponent deck (%v) should retain at least player vertical depth (%v)", dyOppMain, dyPlayerMain)
	}

	// Drawing cards should lower the top of the deck while keeping the base grounded on the slot pad.
	oneCard := dc.deckStack(st, 0, false, 1, nil, true, 12)
	sixtyCards := dc.deckStack(st, 0, false, 60, nil, true, 12)
	_, _, _, dy1, base1, _ := oneCard.metrics(76, 94)
	_, _, _, dy60, base60, _ := sixtyCards.metrics(76, 94)
	if base1 != basePlayerMain || base60 != basePlayerMain || baseOppMain != basePlayerMain {
		t.Fatalf("deck base moved vertically across card counts: 1=%v 35=%v 60=%v", base1, basePlayerMain, base60)
	}
	if !(dy1 < dyPlayerEx && dyPlayerEx < dyPlayerMain && dyPlayerMain < dy60) {
		t.Fatalf("deck height did not scale monotonically: 1=%v 15=%v 35=%v 60=%v", dy1, dyPlayerEx, dyPlayerMain, dy60)
	}
	if playerMain.badgeBottom(76, 94) <= dyPlayerMain {
		t.Fatalf("count badge (%v) overlaps the 3D card-stock front wall (%v)", playerMain.badgeBottom(76, 94), dyPlayerMain)
	}

	// Distinct Extra Deck sleeve should use a dedicated ExtraCardBack bitmap rather than Main CardBack.
	if playerExtra.face == nil || playerExtra.face == playerMain.face {
		t.Fatal("distinct Extra Deck should use dedicated ExtraCardBack sleeve")
	}

	// Face-up Extra Deck Pendulum card should surface on top of the Extra Deck stack while face-down cards stay hidden.
	faceDownOnly := []*duel.FieldCard{{Code: 89631139, Pos: duel.PosFaceDownDefense}}
	if topFaceUpCard(faceDownOnly) != nil {
		t.Fatal("face-down Extra Deck card leaked through topFaceUpCard")
	}
	withPendulum := append(faceDownOnly, &duel.FieldCard{Code: 3611830, Pos: duel.PosFaceUpAttack})
	if got := topFaceUpCard(withPendulum); got == nil || got.Code != 3611830 {
		t.Fatalf("expected face-up Pendulum card on top of Extra Deck, got %+v", got)
	}
}
