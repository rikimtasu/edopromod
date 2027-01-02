package duel

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestPairedOpeningUsesBothScores(t *testing.T) {
	line := func(key string, score int) ComboLine {
		return ComboLine{Score: score, Interactions: 1, path: []comboChoice{{idleKey: key}}}
	}
	lines := []ComboLine{line("one", 100), line("one", 99), line("two", 95)}
	if openingChallenger(lines) != 2 {
		t.Fatal("compared the same starter")
	}
	for _, tc := range []struct {
		first, second int
		complete      bool
		want          int
	}{
		{50, 56, true, 2}, {50, 55, true, 0}, {50, 54, true, 0}, {50, 200, false, 0},
	} {
		got := pairedOpening(context.Background(), lines, 2, func(l ComboLine) (int, bool) {
			if l.Score == 100 {
				return tc.first, true
			}
			return tc.second, tc.complete
		})
		if got != tc.want {
			t.Fatalf("%+v: winner %d", tc, got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	if got := pairedOpening(ctx, lines, 2, func(ComboLine) (int, bool) { calls++; cancel(); return 1, true }); got != 0 || calls != 1 {
		t.Fatal("used partial results after timeout")
	}
	lines[0].Won = true
	if openingChallenger(lines) != -1 {
		t.Fatal("replaced a winning line")
	}
}

func TestBoardValueResources(t *testing.T) {
	st, _ := tacticalDuel()
	st.DB.Cards[11] = &data.Card{ID: 11, Type: data.TypeMonster}
	st.DB.Cards[12] = &data.Card{ID: 12, Type: data.TypeMonster, DescEN: "If this card is Normal Summoned: Add 1 card from your Deck."}
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(&CardIR{Code: 11, HasScript: true, Effects: []CardEffectIR{{Ranges: []string{"LOCATION_GRAVE"}, EffectTypes: []string{"QUICK_O"}, Categories: []string{"NEGATE"}}}})
	st.Hand[0] = []*FieldCard{{Code: 11}}
	plain := boardValue(st, 0)
	st.Hand[0][0].Code = 12
	follow := boardValue(st, 0)
	st.Grave[0] = []*FieldCard{{Code: 11}}
	interrupt := boardValue(st, 0)
	st.Grave[0] = append(st.Grave[0], &FieldCard{Code: 11})
	if plain >= follow || follow >= interrupt || boardValue(st, 0) != interrupt {
		t.Fatalf("plain %d follow %d interruption %d", plain, follow, interrupt)
	}
	st.Hand[1] = []*FieldCard{{Code: CardNibiru}}
	st.SZone[1][2] = &FieldCard{Code: 11, Pos: PosFaceDownDefense}
	if boardValue(st, 0) != interrupt {
		t.Fatal("opponent hidden cards changed evaluation")
	}
}

func TestBoardChoiceDamageAndSurvival(t *testing.T) {
	weak := ActionOption{Category: 1, Code: 101, Loc: LocExtra, Index: 1}
	strong := ActionOption{Category: 1, Code: 102, Loc: LocExtra, Index: 7}
	st, coach := tacticalDuel(weak, strong)
	coach.style = "Combo"
	st.DB.Cards[101] = &data.Card{ID: 101, Type: data.TypeMonster | data.TypeLink, LevelRaw: 1, ATK: 300}
	st.DB.Cards[102] = &data.Card{ID: 102, Type: data.TypeMonster | data.TypeLink, LevelRaw: 1, ATK: 1000}
	st.MZone[0][2] = &FieldCard{Code: 44, Pos: PosFaceUpAttack, ATK: 100}
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 2000}
	st.LP[0] = 1500
	checkTactic(t, coach, st, idleWire(weak), idleWire(strong))
	if st.MZone[0][2].Code != 44 {
		t.Fatal("projection changed live card")
	}
	st.botReads.turn[0] = botTurn{}
	st.ActivePrompt.CanBP = true
	st.MZone[1][0] = nil
	st.LP[1] = 1000
	checkTactic(t, coach, st, idleWire(weak), idleWire(strong))
	st.MZone[0][2].ATK = 1000
	checkTactic(t, coach, st, idleWire(weak), 6)
}

func TestBoardRouteRevalidatesOffers(t *testing.T) {
	a := ActionOption{Category: 0, Loc: LocHand, Code: 42, Index: 8}
	b := ActionOption{Category: 5, Loc: LocMZone, Code: 42, Index: 4}
	st, coach := tacticalDuel(a)
	coach.style = "Combo"
	coach.route = []string{canonicalIdleActionKey(a), canonicalIdleActionKey(b)}
	a.Index = 3
	st.ActivePrompt.Actions = []ActionOption{a}
	checkTactic(t, coach, st, 7, idleWire(a))
	st.ActivePrompt.Actions = []ActionOption{b}
	st.botReads.turn[1].activate(CardAshBlossom)
	checkTactic(t, coach, st, 7, 7)
	if len(coach.route) != 0 {
		t.Fatal("retained interrupted line")
	}
	coach.route = []string{canonicalIdleActionKey(a)}
	st.botReads.turn[1] = botTurn{}
	checkTactic(t, coach, st, 7, 7)
	if len(coach.route) != 0 {
		t.Fatal("retained unavailable action")
	}
}

func TestBoardOpeningSeatAndDrawOrder(t *testing.T) {
	st, coach := tacticalDuel()
	coach.style = "Combo"
	st.LocalPlayer, st.TurnPlayer = 1, 1
	st.Hand[1] = make([]*FieldCard, 2)
	s := Session{Mode: "solo", State: st, botTactics: *coach, dealtPlayer: &data.Deck{Main: []uint32{99, 98}}, dealtBot: &data.Deck{Main: []uint32{1, 2, 3, 4, 5}}, dealtStartHand: 2}
	a := s.boardOpeningLocked()
	if a == nil || !slices.Equal(a.opening(), []uint32{1, 2}) || s.boardOpeningLocked() != nil {
		t.Fatal("incorrect seat or repeated search")
	}
	s.openingCompared = false
	s.dealtBot.Main = []uint32{1, 2, 5, 4, 3}
	s.dealtPlayer.Main[0] = 123
	b := s.boardOpeningLocked()
	if b == nil || !slices.Equal(a.deal0.Main, b.deal0.Main) || !slices.Equal(a.deal1.Main, b.deal1.Main) {
		t.Fatal("search depends on hidden information")
	}
}

func TestNativeBoardOpening(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	if !HasYGOProCore(root) {
		t.Skip("local Fluorohydride core unavailable")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	d := &data.Deck{Extra: []uint32{24842059}}
	for range 40 {
		d.Main = append(d.Main, 89631139)
	}
	d.Main[0], d.Main[1] = 14146794, 41306080
	init := handTestSnapshot{db: db, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startLP: 8000, startHand: 5, deal0: d, deal1: &data.Deck{Main: slices.Clone(d.Main)}}
	if route, _ := compareOpenings(root, init, openingReply{}, time.Now().Add(-time.Second)); len(route) > 0 {
		t.Fatal("used expired search")
	}
	keys, _ := compareOpenings(root, init, openingReply{}, time.Now().Add(2*time.Second))
	if len(keys) < 2 {
		t.Fatalf("expected a multi-step route to a Trap negate, got %v", keys)
	}
	t.Logf("selected opening: %v", keys)
	r := &ComboResult{setup: init, Opening: init.opening()}
	q := comboSearch{root: root, result: r, queue: [][]comboChoice{nil}, seen: map[string]int{}, limit: 3, rank: func(st *DuelState) int { return boardValue(st, 0) }}
	if err := q.run(t.Context()); err != nil || len(r.Lines) == 0 {
		t.Fatalf("no replayable opening: %v", err)
	}
	line := r.Lines[0]
	var trial openingTrial
	if score, ok := trial.replay(t.Context(), root, init, line); !ok || score != line.Score {
		t.Fatalf("replayed %d (%t), want %d", score, ok, line.Score)
	}
	line.path[0].prompt = "invalid"
	line.path[0].idleKey = "absent"
	if _, ok := trial.replay(t.Context(), root, init, line); ok {
		t.Fatal("accepted a stale first command")
	}
}
