package duel

import (
	"context"
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestRecoveryRechecksRouteAndInterruption(t *testing.T) {
	a := ActionOption{Category: 0, Loc: LocHand, Code: 42, Index: 2}
	b := ActionOption{Category: 1, Loc: LocExtra, Code: 43, Index: 1}
	st, coach := tacticalDuel(a, b)
	coach.style = "Adaptive"
	s := &Session{Mode: "solo", State: st, botTactics: *coach, recovery: &openingHistory{
		start: handTestSnapshot{deal0: &data.Deck{}, startHand: 5}, actions: []string{"idle:5:20:2:0:0"},
	}}
	if s.recoveryLocked() != nil {
		t.Fatal("searched without an interruption or missing move")
	}
	st.botReads.turn[1].activate(CardAshBlossom)
	st.botReads.turn[0].negated = 20
	st.ChainStack = []ChainLink{{Code: CardAshBlossom, Con: 1}}
	s.observeRecoveryLocked(MsgChaining)
	if s.recoveryLocked() != nil {
		t.Fatal("searched in mid-chain")
	}
	st.ChainStack = nil
	job := s.recoveryLocked()
	if job == nil || !slices.Equal(job.line.Responses, []publicResponse{{1, CardAshBlossom}}) || s.recoveryLocked() != nil {
		t.Fatal("didn't schedule exactly one recovery")
	}
	keys := []string{canonicalIdleActionKey(a), canonicalIdleActionKey(b)}
	a.Index = 7
	st.ActivePrompt.Actions = []ActionOption{b, a}
	s.installRecoveryLocked(job, keys)
	checkTactic(t, &s.botTactics, st, 7, idleWire(a))
	s.recordOpeningChoiceLocked(RawPacket{}, comboInt(int(idleWire(a))))
	st.botReads.turn[1].activate(CardAshBlossom)
	if s.recoveryLocked() == nil || len(s.botTactics.route) != 0 || len(s.recovery.confirmed) != 0 {
		t.Fatal("continued a stale route through a second interruption")
	}
	st.botReads.turn[1].activate(CardNibiru)
	if s.recoveryLocked() != nil || len(s.recovery.confirmed) != 0 {
		t.Fatal("exceeded search budget or learned an interrupted line")
	}
}

func TestUnavailableMoveAndRecoveryPrivacy(t *testing.T) {
	a := ActionOption{Category: 5, Code: 43, Loc: LocHand}
	st, coach := tacticalDuel(a)
	coach.style, coach.route = "Combo", []string{"idle:5:42:2:0:0"}
	st.Hand[0] = []*FieldCard{{Code: 43}, {Code: 43}, {Code: 27}}
	st.Hand[1] = []*FieldCard{{Code: CardNibiru}}
	st.SZone[1][0] = &FieldCard{Code: 100, Pos: PosFaceDownDefense}
	s := &Session{Mode: "solo", State: st, botTactics: *coach, recovery: &openingHistory{
		start: handTestSnapshot{deal0: &data.Deck{}, startHand: 5}, actions: []string{"idle:0:20:2:0:0"},
	}}
	job := s.recoveryLocked()
	if job == nil || len(s.botTactics.route) > 0 {
		t.Fatal("missing offer did not invalidate the route")
	}
	st.Hand[1][0].Code, st.SZone[1][0].Code = 123, 456
	if job.position != recoveryPosition(st, 0) {
		t.Fatal("used concealed opposing card identities")
	}
	slices.Reverse(st.Hand[0])
	if !job.matches(st, 0) {
		t.Fatal("hand reordering changed the position")
	}
	st.Hand[0][1].Code = 27
	if job.matches(st, 0) {
		t.Fatal("accepted different discard resources despite identical offers")
	}
	st.Hand[0][1].Code = 43
	st.SZone[1][0].Pos = PosFaceUpAttack
	s.installRecoveryLocked(job, []string{canonicalIdleActionKey(a)})
	if len(s.botTactics.route) != 0 {
		t.Fatal("accepted a result for another board")
	}
	st.botReads.turn[1].maxxC = true
	st.botReads.turn[1].activate(23434538)
	if s.recoveryLocked() != nil {
		t.Fatal("replanned under Maxx C")
	}
}

func TestRecoveryScopeAndInvalidation(t *testing.T) {
	for _, tc := range []struct {
		style    string
		level    int
		eligible bool
	}{
		{"Adaptive", 400, true}, {"Combo", 400, true}, {"Competitive", 1200, true},
		{"Combo", 100, false}, {"Control", 400, false}, {"Defensive", 1200, false},
	} {
		tactic := botTactics{style: tc.style, level: tc.level}
		if tactic.canReplan() != tc.eligible {
			t.Fatalf("unexpected recovery availability for %+v", tc)
		}
	}
	for _, reason := range []string{"turn", "takeover", "retry", "manual", "practice"} {
		st, coach := tacticalDuel()
		coach.route = []string{"original"}
		h := &openingHistory{start: handTestSnapshot{deal0: &data.Deck{}}, pending: &recoveryLine{}, decisions: []openingDecision{{}}}
		s := Session{Mode: "solo", State: st, botTactics: *coach, recovery: h}
		switch reason {
		case "turn":
			st.Turn = 2
		case "takeover":
			st.TakeOverOpponent = true
		case "retry":
			s.observeRecoveryLocked(MsgRetry)
		case "manual":
			s.stopRecoveryLocked()
		case "practice":
			st.PassOnlyWall = true
		}
		s.observeRecoveryLocked(MsgNewTurn)
		if h.start.deal0 != nil || h.pending != nil || len(h.decisions) != 0 || len(s.botTactics.route) > 0 {
			t.Errorf("retained replay state after %s", reason)
		}
	}
}

func TestRecoveryRemapsSampledDeckTarget(t *testing.T) {
	st, _ := tacticalDuel()
	st.LocalPlayer, st.CompatMode = 1, true
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1,
		Cards: []CardChoice{{Index: 3, Code: 42, Loc: LocDeck, Con: 1}}}
	s := Session{State: st, recovery: &openingHistory{start: handTestSnapshot{deal0: &data.Deck{}}}}
	packet := RawPacket{Type: MsgSelectCard, Data: []byte{0, 0, 1, 1}}
	s.recordOpeningChoiceLocked(packet, []byte{1, 3})
	if len(s.recovery.decisions) != 1 {
		t.Fatal("missing CPU decision")
	}
	d := s.recovery.decisions[0]
	st.LocalPlayer = 0
	st.ActivePrompt.Cards = []CardChoice{{Index: 3, Code: 15, Loc: LocDeck}, {Index: 7, Code: 42, Loc: LocDeck}}
	if got := d.resolve(st, "different order"); !slices.Equal(got, []byte{1, 7}) {
		t.Fatalf("did not remap deck search by card: %v", got)
	}
	st.ActivePrompt.Cards = st.ActivePrompt.Cards[:1]
	if d.resolve(st, "missing target") != nil {
		t.Fatal("reused a stale index")
	}
	st.ActivePrompt.Player = 1
	s.recordOpeningChoiceLocked(packet, []byte{1, 3})
	if len(s.recovery.decisions) != 1 {
		t.Fatal("recorded the other seat's private selection")
	}
}

func TestRecoveryRequiresLiveInteraction(t *testing.T) {
	st, _ := tacticalDuel()
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(&CardIR{Code: 27, HasScript: true, Effects: []CardEffectIR{{Ranges: []string{"LOCATION_MZONE"}, EffectTypes: []string{"QUICK_O"}, Categories: []string{"NEGATE"}}}})
	st.MZone[0][0] = &FieldCard{Code: 27, Loc: LocMZone, Pos: PosFaceUpAttack, Disabled: true}
	h := openingHistory{actions: []string{"a", "b"}, pending: &recoveryLine{Prefix: []string{"a"}}}
	h.confirm(st, 0, interruptionStamp{})
	if len(h.confirmed) != 0 {
		t.Fatal("learned a disabled effect")
	}
	st.MZone[0][0].Disabled = false
	h.confirm(st, 0, interruptionStamp{})
	if len(h.confirmed) != 1 || !slices.Equal(h.confirmed[0].Actions, []string{"b"}) {
		t.Fatalf("didn't learn the actual independent continuation: %+v", h.confirmed)
	}
}

func TestRecoveryMemoryIsDeckSpecificAndOnlyOrdersLegalChoices(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "config")
	t.Setenv("EDOPROMOD_COMBO_CACHE_DIR", dir)
	deck := &data.Deck{Main: []uint32{10, 20, 30}}
	sig := DeckComboSignature(deck)
	cache := LearnedComboCache{Version: ComboLearnerVersion, Decks: map[string]LearnedDeckCombos{sig: {Signature: sig, Tier: "deep"}}}
	if err := writeJSONAtomic(filepath.Join(dir, "learned_combo_cache.json"), cache); err != nil {
		t.Fatal(err)
	}
	line := recoveryLine{Prefix: []string{"a"}, Responses: []publicResponse{{1, CardAshBlossom}}, Actions: []string{"b", "c"}}
	saveRecoveries(root, sig, []recoveryLine{line, line})
	ClearLearnedComboCache()
	learned, ok := LookupLearnedDeckCombos(root, deck)
	if !ok || len(learned.Recoveries) != 1 || len(learned.Lines) != 0 {
		t.Fatalf("bad learning record: %+v", learned)
	}
	deck.Main[0]++
	if _, ok := LookupLearnedDeckCombos(root, deck); ok {
		t.Fatal("another list inherited the recovery")
	}
	opts := []comboChoice{{idleKey: "x"}, {idleKey: "c"}}
	preferContinuation(opts, nil, line.Actions)
	preferContinuation(opts, []comboChoice{{idleKey: "a"}}, line.Actions)
	if opts[0].idleKey != "x" || len(opts) != 2 {
		t.Fatal("forced a missing or unrelated choice")
	}
	preferContinuation(opts, []comboChoice{{idleKey: "b"}}, line.Actions)
	if opts[0].idleKey != "c" {
		t.Fatal("ignored a legal learned continuation")
	}
}

func TestNativeRecoveryAfterAsh(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if !HasYGOProCore(root) {
		t.Skip("requires local core")
	}
	t.Setenv("EDOPROMOD_COMBO_CACHE_DIR", t.TempDir())
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	// Ash stops the draw spell. The two Cyberse cards can still make a
	// Link monster with a Trap negate. Verify that line in the live core.
	const pot = 55144522
	d, dummy := &data.Deck{Extra: []uint32{24842059}}, &data.Deck{}
	for range 40 {
		d.Main, dummy.Main = append(d.Main, 89631139), append(dummy.Main, 89631139)
	}
	copy(d.Main, []uint32{pot, 14146794, 41306080})
	init := handTestSnapshot{db: db, coreKind: CoreYGOPro, startHand: 5, startLP: 8000, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, deal0: d, deal1: dummy}
	live := init
	live.deal1 = PrepareDeckWithStartingHandForce(dummy, []uint32{CardAshBlossom}, false, true)
	st, engine, err := live.start(root, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	s := &Session{Mode: "solo", State: st, botTactics: botTactics{style: "Combo", level: 400}, recovery: &openingHistory{start: init}}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	for range 60 {
		if _, ok := nextComboPrompt(ctx, st, engine); !ok || st.Turn > 1 {
			break
		}
		options := comboChoices(st, CardAshBlossom, nil)
		if len(options) == 0 && st.ActivePrompt.Kind != PromptIdleCmd {
			break
		}
		var choice comboChoice
		if len(options) != 0 {
			choice = options[0]
		}
		if st.ActivePrompt.Kind == PromptIdleCmd {
			engine.SyncFromCore(st)
			if len(s.recovery.actions) == 0 {
				idx := slices.IndexFunc(options, func(c comboChoice) bool { return c.step.CardCode == pot && c.step.Kind == "activate" })
				if idx < 0 {
					t.Fatal("missing opener")
				}
				choice = options[idx]
			} else {
				if job := s.recoveryLocked(); job != nil {
					if got := job.solve(root, time.Now().Add(-time.Second)); got != nil {
						t.Fatal("an expired replan returned a move")
					}
					wrong := *job
					wrong.position += "changed"
					if got := wrong.solve(root, time.Now().Add(time.Second)); got != nil {
						t.Fatal("searched past a mismatched position")
					}
					keys := job.solve(root, time.Now().Add(time.Second))
					if len(keys) < 2 || !job.matched {
						t.Fatalf("expected a verified continuation: %v", keys)
					}
					t.Logf("replanned after Ash: %v", keys)
					s.installRecoveryLocked(job, keys)
				}
				if len(s.recovery.confirmed) == 1 {
					if !st.botReads.turn[1].activated[CardAshBlossom] || !usefulBoard(comboValue(st, ComboOptions{})) {
						t.Fatal("recovery was not established")
					}
					return
				}
				choice.response = s.botTactics.decide(st, comboInt(7), true)
				if binary.LittleEndian.Uint32(choice.response) == 7 {
					break
				}
			}
			s.recordOpeningChoiceLocked(RawPacket{}, choice.response)
		} else if choice.step.Player == 1 && choice.step.CardCode == CardAshBlossom && choice.step.Kind == "activate" {
			s.recovery.responses = append(s.recovery.responses, publicResponse{len(s.recovery.actions), CardAshBlossom})
		}
		sendComboChoice(st, engine, choice)
	}
	t.Fatalf("no confirmed continuation: actions=%v replies=%v attempts=%d log=%v", s.recovery.actions, s.recovery.responses, s.recovery.attempts, st.Log)
}
