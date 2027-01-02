package duel

import (
	"bytes"
	"testing"
)

func TestPayoffSelection(t *testing.T) {
	for _, tc := range []struct {
		source, old, from, target, zone uint32
		hint                            uint64
	}{
		{26236560, 31588572, LocHand, 41165831, LocDeck, 509},
		{80801743, 53624265, LocHand, 41165831, LocGrave, 509},
		{60394026, 7511613, LocMZone, 34909328, LocMZone, 0},
		{45852939, 7511613, LocGrave, 34909328, LocGrave, 509},
		{terahertz, mathmechSigma, LocDeck, desavewurm, LocExtra, 504},
		{transcodeTalker, linguriboh, LocGrave, cyberseWicckid, LocGrave, 509},
		{42, 100, LocHand, 100, LocDeck, 509},
	} {
		for _, classic := range []bool{true, false} {
			st, coach := tacticalDuel()
			st.CompatMode = classic
			st.ChainStack = []ChainLink{{Code: tc.source, Con: 1, Solving: true}}
			st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 1, Min: 1, Max: 1, SelectHint: tc.hint, Cards: []CardChoice{
				{Con: 1, Index: 4, Loc: tc.from, Code: tc.old}, {Con: 1, Index: 7, Loc: tc.zone, actorCode: tc.target},
			}}
			old := encodeCardSelection([]int{4}, classic)
			want := encodeCardSelection([]int{7}, classic)
			if got := coach.decide(st, old, true); !bytes.Equal(got, want) {
				t.Fatalf("source %d classic=%v got %v want %v", tc.source, classic, got, want)
			}
			if got, why := payoffTarget(st, want); !bytes.Equal(got, want) || why != "" {
				t.Fatal("reapplied an already correct selection")
			}
			st.IsOnline = true
			if got := coach.decide(st, old, true); !bytes.Equal(got, old) {
				t.Fatal("applied a Solo selection in an online game")
			}
			st.IsOnline = false
			for _, invalid := range [][]byte{comboInt(-1), encodeCardSelection([]int{0}, classic), encodeCardSelection([]int{4, 7}, classic)} {
				if got, _ := payoffTarget(st, invalid); !bytes.Equal(got, invalid) {
					t.Fatal("rewrote a cancellation, stale or multi-card reply")
				}
			}
			st.ChainStack[0].Negated = true
			if _, why := payoffTarget(st, old); why != "" {
				t.Fatal("negated effect")
			}
			st.ChainStack[0].Negated = false
			st.ActivePrompt.Cards[1].Con = 0
			if _, why := payoffTarget(st, old); why != "" {
				t.Fatal("mixed ownership")
			}
		}
	}
}

func TestRyzealTurnOneOffers(t *testing.T) {
	normal := ActionOption{Category: 0, Index: 2, Loc: LocHand, Code: iceRyzeal}
	special := ActionOption{Category: 1, Index: 3, Loc: LocHand, Code: iceRyzeal}
	st, coach := tacticalDuel(special, normal)
	checkTactic(t, coach, st, idleWire(special), idleWire(normal))
	checkTactic(t, coach, st, idleWire(special), idleWire(special))
	st.botReads.turn[0] = botTurn{}
	st.botReads.turn[1].maxxC = true
	checkTactic(t, coach, st, idleWire(special), idleWire(special))
	st.botReads.turn[1].maxxC = false
	st.Turn = 3
	checkTactic(t, coach, st, idleWire(special), idleWire(special))
	st.Turn = 1
	st.ActivePrompt.Actions = []ActionOption{special}
	checkTactic(t, coach, st, idleWire(special), idleWire(special))
	x := ActionOption{Category: 1, Index: 0, Loc: LocExtra, Code: alembertian}
	d := ActionOption{Category: 1, Index: 6, Loc: LocExtra, Code: ryzealDetonator}
	st.ActivePrompt.Actions = []ActionOption{x, d}
	checkTactic(t, coach, st, idleWire(x), idleWire(d))
	st.ChainStack = []ChainLink{{Con: 0, Code: iceRyzeal, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 509, Cards: []CardChoice{{Index: 0, Loc: LocDeck, Code: 84433129}, {Index: 1, Loc: LocDeck, Code: swordRyzeal}}}
	old, want := encodeCardSelection([]int{0}, false), encodeCardSelection([]int{1}, false)
	if got := coach.decide(st, old, true); !bytes.Equal(got, want) {
		t.Fatal("Ice missed Sword")
	}
	st.botReads.turn[0].activate(swordRyzeal)
	if got := coach.decide(st, old, true); !bytes.Equal(got, old) {
		t.Fatal("prioritized a spent search")
	}
	fc := &FieldCard{Loc: LocMZone, Pos: PosFaceUpDefense, Code: ryzealDetonator}
	if comboDisruption(st, fc) {
		t.Fatal("counted an empty Detonator")
	}
	fc.Overlays = []uint32{iceRyzeal, extRyzeal}
	if !comboDisruption(st, fc) {
		t.Fatal("ignored available material")
	}
}

func TestPayoffBeforeMaterialAndLock(t *testing.T) {
	link := ActionOption{Category: 1, Loc: LocExtra, Index: 2, Code: 71607202}
	typhon := ActionOption{Category: 1, Loc: LocExtra, Index: 3, Code: 93039339}
	inf := ActionOption{Category: 5, Loc: LocMZone, Index: 4, Code: 10443957}
	st, coach := tacticalDuel(link, inf)
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpDefense}
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.MZone[1][0].Pos = PosFaceUpAttack
	st.IsOnline = true
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.IsOnline = false
	checkTactic(t, coach, st, idleWire(link), idleWire(inf))
	checkTactic(t, coach, st, idleWire(link), idleWire(link)) // never redirect twice
	st.ActivePrompt.Actions = []ActionOption{link, typhon, {Code: 42, Category: 0, Loc: LocHand}}
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.ActivePrompt.Actions = st.ActivePrompt.Actions[:2]
	st.botReads.turn[1].maxxC = true
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.botReads.turn[1].maxxC = false
	checkTactic(t, coach, st, idleWire(link), idleWire(typhon))
}

func TestCyberseKeepsRevivedLinks(t *testing.T) {
	trade := ActionOption{Category: 1, Loc: LocExtra, Code: codeTalkerInverted, Index: 6}
	st, coach := tacticalDuel(trade)
	st.MZone[0][5] = &FieldCard{Code: transcodeTalker, Pos: PosFaceUpAttack, ATK: 2300}
	st.MZone[0][1] = &FieldCard{Code: cyberseWicckid, Pos: PosFaceUpAttack, ATK: 800}
	checkTactic(t, coach, st, idleWire(trade), idleWire(trade))
	st.botReads.turn[0].activate(transcodeTalker)
	checkTactic(t, coach, st, idleWire(trade), 7)
	st.ActivePrompt.CanEP = false
	checkTactic(t, coach, st, idleWire(trade), idleWire(trade))
	st.ActivePrompt.CanEP = true
	st.IsOnline = true
	checkTactic(t, coach, st, idleWire(trade), idleWire(trade))
	st.IsOnline = false
	st.ActivePrompt.Actions[0].Code = terahertz
	checkTactic(t, coach, st, idleWire(trade), idleWire(trade))
}

func TestCyberseSigmaAndAchichi(t *testing.T) {
	link := ActionOption{Category: 1, Index: 1, Loc: LocExtra, Code: 24842059}
	sigma := ActionOption{Category: 5, Index: 3, Loc: LocGrave, Code: mathmechSigma}
	st, coach := tacticalDuel(link, sigma)
	st.MZone[0][2] = &FieldCard{Code: mathmechCircular, Pos: PosFaceUpAttack}
	checkTactic(t, coach, st, idleWire(link), idleWire(sigma))
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
	st.ActivePrompt = Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: ignisterAchichi, EffectLoc: LocGrave}
	checkTactic(t, coach, st, 1, 0)
	st.ActivePrompt.EffectLoc = LocMZone
	checkTactic(t, coach, st, 1, 1)
	st.ActivePrompt.EffectLoc = LocGrave
	st.TurnPlayer = 1
	checkTactic(t, coach, st, 1, 1)
}
