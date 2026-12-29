package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBeliefEngineBayesianUpdatesAndNibiruInvariant(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			9001: {ID: 9001, Name: "Searcher Spell", Type: data.TypeSpell, DescEN: "Add 1 monster from your Deck to your hand."},
			9002: {ID: 9002, Name: "Extender Monster", Type: data.TypeMonster | data.TypeEffect, DescEN: "Special Summon 1 monster from your hand."},
		},
	}
	be := NewBeliefEngine(db, nil)
	ashInit := be.Prob(BeliefTagAsh)
	nibInit := be.Prob(BeliefTagNibiru)
	maxxInit := be.Prob(BeliefTagMaxxC)

	// 1. Passing at 4 summons MUST NOT decay Nibiru probability!
	be.ObserveTimingWindow(TimingWindowEvent{
		WindowPlayer:     1,
		PlayerActivated:  false,
		HadOptionalChain: true,
		IsSummonWindow:   true,
		LastChainCode:    9001,
		TurnSummonCount:  4,
		Phase:            PhaseMain1,
	})
	if be.Prob(BeliefTagNibiru) != nibInit {
		t.Fatalf("Nibiru probability must NOT decay before 5 summons: got %.4f, want %.4f", be.Prob(BeliefTagNibiru), nibInit)
	}
	if be.Prob(BeliefTagAsh) >= ashInit {
		t.Fatalf("Ash probability should decay on passed search chain: got %.4f vs init %.4f", be.Prob(BeliefTagAsh), ashInit)
	}
	if be.Prob(BeliefTagMaxxC) >= maxxInit {
		t.Fatalf("Maxx C probability should decay on passed summon window: got %.4f vs init %.4f", be.Prob(BeliefTagMaxxC), maxxInit)
	}

	// 2. Passing at 5th summon DOES decay Nibiru sharply!
	be.ObserveTimingWindow(TimingWindowEvent{
		WindowPlayer:     1,
		PlayerActivated:  false,
		HadOptionalChain: true,
		IsSummonWindow:   true,
		TurnSummonCount:  5,
		Phase:            PhaseMain1,
	})
	if be.Prob(BeliefTagNibiru) >= nibInit {
		t.Fatalf("Nibiru probability should decay at 5+ summons: got %.4f vs init %.4f", be.Prob(BeliefTagNibiru), nibInit)
	}

	// 3. No-response resolution on search + 5th summon decays Ash & Droll & Nibiru further.
	ashBeforeNoWin := be.Prob(BeliefTagAsh)
	drollBeforeNoWin := be.Prob(BeliefTagDroll)
	be.ObserveNoResponseOpportunity(9001, LocSZone, 5, true)
	if be.Prob(BeliefTagAsh) >= ashBeforeNoWin {
		t.Fatalf("Ash should decay sharply on no-window search: %.4f >= %.4f", be.Prob(BeliefTagAsh), ashBeforeNoWin)
	}
	if be.Prob(BeliefTagDroll) >= drollBeforeNoWin {
		t.Fatalf("Droll should decay sharply on no-window post-search: %.4f >= %.4f", be.Prob(BeliefTagDroll), drollBeforeNoWin)
	}

	// 4. Opponent drawing 2 cards increases posterior handtrap probabilities!
	ashBeforeDraw := be.Prob(BeliefTagAsh)
	be.ObserveDraw(true, 2)
	if be.Prob(BeliefTagAsh) <= ashBeforeDraw {
		t.Fatalf("Opponent draw should increase Ash posterior: %.4f <= %.4f", be.Prob(BeliefTagAsh), ashBeforeDraw)
	}
}

func TestBeliefEngineArchetypeProfileAndPriorDeck(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			81497285: {ID: 81497285, Name: "Lovely Labrynth of the Silver Castle", Type: data.TypeMonster | data.TypeEffect, ATK: 2900},
			41420027: {ID: 41420027, Name: "Solemn Judgment", Type: data.TypeTrap | data.TypeCounter},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", Type: data.TypeMonster | data.TypeEffect},
		},
	}
	st := NewDuelState(db, "Belief", "P1", "P2", 8000)
	st.DeckCount[1] = 32
	st.Hand[1] = []*FieldCard{{Code: 0}, {Code: 0}, {Code: 0}}
	st.SZone[1][0] = &FieldCard{Code: 0, Pos: PosFaceDown}
	st.SZone[1][1] = &FieldCard{Code: 0, Pos: PosFaceDown}
	st.OpponentSeen = map[uint32]int{
		81497285: 1,
		41420027: 2,
		14558127: 1,
	}

	be := st.BeliefEngine()
	snap := be.Snapshot(st)
	if snap.OppUnknownHandCount != 3 || snap.OppFacedownFieldCount != 2 || snap.OppRevealedUniqueCards != 3 {
		t.Fatalf("unexpected fair hidden-info counts: hand=%d fd=%d unique=%d",
			snap.OppUnknownHandCount, snap.OppFacedownFieldCount, snap.OppRevealedUniqueCards)
	}
	if snap.ArchetypeProfile.HeavyTrapThreat < 0.50 {
		t.Fatalf("expected high HeavyTrapThreat for Labrynth + 2 Solemn + 2 set S/T, got %.3f", snap.ArchetypeProfile.HeavyTrapThreat)
	}

	// Prior deck with 0 Nibiru and 3 Ash sets Nibiru to floor 0.01 and Ash > 0.30.
	deck := make([]uint32, 40)
	deck[0], deck[1], deck[2] = 14558127, 14558127, 14558127
	be.LoadOpponentPriorDeck(deck)
	if be.Prob(BeliefTagNibiru) > 0.02 {
		t.Fatalf("expected near-zero Nibiru prior when 0 copies in deck, got %.3f", be.Prob(BeliefTagNibiru))
	}
	if be.Prob(BeliefTagAsh) < 0.30 {
		t.Fatalf("expected >0.30 Ash prior for 3/40 deck, got %.3f", be.Prob(BeliefTagAsh))
	}
}
