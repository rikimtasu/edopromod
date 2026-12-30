package duel

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestTacticsNativeBait(t *testing.T) {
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
	// Use a real idle prompt, with a controlled proposed play so that the
	// assertion doesn't depend on the installed sidecar's search randomness.
	player, bot := &data.Deck{}, &data.Deck{}
	for range 40 {
		player.Main = append(player.Main, 89631139)
		bot.Main = append(bot.Main, 89631139)
	}
	player.Main[0], player.Main[1] = 55144522, 70368879 // Pot of Greed, Upstart Goblin
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		PlayerDeck: player, BotDeck: bot, Core: CoreYGOPro, BotEngine: "builtin",
		NoShuffle: true, GoFirstMode: "first", DisableAutoSave: true, BotExplain: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	st := sess.State
	var pot, upstart uint32
	for _, a := range st.ActivePrompt.Actions {
		if a.Category != 5 {
			continue
		}
		switch a.Code {
		case 55144522:
			pot = idleWire(a)
		case 70368879:
			upstart = idleWire(a)
		}
	}
	if pot == 0 || upstart == 0 {
		t.Fatalf("missing activation offer: %+v", st.ActivePrompt)
	}
	resp := sess.botTactics.review(st, binary.LittleEndian.AppendUint32(nil, pot))
	if binary.LittleEndian.Uint32(resp) != upstart {
		t.Fatalf("did not bait with Upstart: %+v", st.ActivePrompt)
	}
	sess.SendBytes(resp)
	for range 8 {
		if st.ActivePrompt.Kind == PromptIdleCmd {
			break
		}
		sess.SendBytes(computeBotResponse(st, 0))
	}
	if st.LP[1] != 9000 || st.DeckCount[0] != 34 || sess.BotTelemetry().RetryRecoveries != 0 {
		t.Fatalf("Upstart did not resolve cleanly: LP=%v deck=%v prompt=%+v", st.LP, st.DeckCount, st.ActivePrompt)
	}
}

func TestTacticsLearnResolvedOpeningAndResume(t *testing.T) {
	root := t.TempDir()
	st, _ := tacticalDuel()
	resolve := func(s *DuelState, code uint32, negated bool) {
		s.ApplyMessage(MsgChaining, buildV11Chaining(code, 0, byte(LocSZone), 0, PosFaceUpAttack, 0, byte(LocSZone), 0, 0, 1), false)
		s.ApplyMessage(MsgChainSolving, []byte{1}, false)
		if negated {
			s.ApplyMessage(MsgChainNegated, []byte{1}, false)
		}
		s.ApplyMessage(MsgMove, nativeMovePayload(12345, 0, LocDeck, 0, 0, 0, LocHand, 0, 0, ReasonEffect), false)
		s.ApplyMessage(MsgChainSolved, []byte{1}, false)
		s.ApplyMessage(MsgChainEnd, nil, false)
	}
	resolve(st, 42, false)
	resolve(st, 99, true)
	resolve(st, 44362883, false)
	if st.CanLearnOpening() {
		t.Fatal("ongoing game was eligible for learning")
	}
	st.Winner = 0
	for range 2 {
		if n, err := st.LearnOpening(root); n != 2 || err != nil {
			t.Fatalf("learned %d, %v", n, err)
		}
	}
	spell := ActionOption{Category: 5, Code: 44362883, Loc: LocHand, Index: 6}
	fresh, coach := tacticalDuel(spell)
	lines, err := readBotOpenings(root)
	if err != nil || len(lines) != 1 || !slices.Equal(lines[0], []uint32{42, 44362883}) {
		t.Fatalf("unexpected learned lines: %v, %v", lines, err)
	}
	coach.openings = lines
	checkTactic(t, coach, fresh, 7, 7)
	resolve(fresh, 42, false)
	checkTactic(t, coach, fresh, 7, idleWire(spell))
}

func TestTacticsSideAgainstObservedPlay(t *testing.T) {
	st, _ := tacticalDuel()
	st.botReads.game[0] = botGamePlan{peakSummons: 6, searches: 3}
	d := &data.Deck{Main: []uint32{42, 12580477, 18144506}, Extra: []uint32{43}, Side: []uint32{CardNibiru, CardDrollLockBird, 44}}
	next, n := st.SideForNextGame(d, 1, true)
	if n != 2 || !slices.Equal(next.Main, []uint32{42, CardNibiru, CardDrollLockBird}) || !slices.Equal(next.Side, []uint32{12580477, 18144506, 44}) || !slices.Equal(d.Extra, next.Extra) {
		t.Fatalf("siding: %+v", next)
	}
	if d.Main[1] != 12580477 || d.Side[0] != CardNibiru {
		t.Fatal("mutated original deck")
	}
	if _, n := st.SideForNextGame(d, 0, true); n != 0 {
		t.Fatal("used wrong seat's plays")
	}
}

func TestTacticsArchetypeSequencing(t *testing.T) {
	for _, pair := range [][2]uint32{{30336082, 39931513}, {63166095, 26077387}, {62962630, 44362883}} {
		first := ActionOption{Category: 5, Index: 7, Code: pair[0], Loc: LocHand}
		second := ActionOption{Category: 0, Index: 2, Code: pair[1], Loc: LocHand}
		if pair[0] == 62962630 {
			first.Category, second.Category = 0, 5
		}
		st, coach := tacticalDuel(first, second)
		checkTactic(t, coach, st, idleWire(second), idleWire(first))
	}
}

func TestInterruptedScoreRequiresMatchingOpening(t *testing.T) {
	interrupt := comboChoice{step: data.ComboGuideStep{Player: 1, CardCode: CardAshBlossom}}
	lines := []ComboLine{
		{Interrupted: true, Score: 90, path: []comboChoice{{idleKey: "other"}, interrupt}},
		{Interrupted: true, Score: 45, path: []comboChoice{{idleKey: "search"}, interrupt, {idleKey: "recover"}}},
	}
	if score, ok := interruptedScore([]string{"search", "summon"}, lines, CardAshBlossom); !ok || score != 45 {
		t.Fatalf("wrong interrupted score %d", score)
	}
	if _, ok := interruptedScore([]string{"search"}, lines, CardNibiru); ok {
		t.Fatal("credited wrong hand trap")
	}
}

func TestBenchDealsRepeatBySeat(t *testing.T) {
	d := &data.Deck{Main: []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}
	deal := benchDeal(d, 42, 0)
	if !slices.Equal(deal.Main, benchDeal(d, 42, 0).Main) || slices.Equal(deal.Main, benchDeal(d, 42, 1).Main) || slices.Equal(deal.Main, d.Main) {
		t.Fatal("invalid paired opening deals")
	}
}

func TestTacticsPracticeHintIsLocalAndReadOnly(t *testing.T) {
	st, coach := tacticalDuel(ActionOption{Code: 44362883, Loc: LocHand, Category: 5, Label: "Activate"})
	st.DB.Cards[44362883] = &data.Card{ID: 44362883, Type: data.TypeSpell, Name: "Branded Fusion"}
	coach.level, coach.log = 3200, true
	sess := &Session{State: st, Mode: "solo", botTactics: *coach}
	if hint := sess.PracticeHint(); hint != "Activate · Branded Fusion" {
		t.Fatalf("hint: %q", hint)
	}
	if sess.botTactics.changes != 0 || st.botReads.turn[0].redirected != nil || st.ActivePrompt.Kind != PromptIdleCmd {
		t.Fatal("hint consumed a play")
	}
	st.ActivePrompt.Player = 1
	if sess.PracticeHint() != "" {
		t.Fatal("suggested a play for the other seat")
	}
	st.ActivePrompt.Player = 0
	sess.Mode = "online"
	if sess.PracticeHint() != "" {
		t.Fatal("hint active outside local practice")
	}
}

func TestTacticsPersonalitiesAndBurn(t *testing.T) {
	st, coach := tacticalDuel()
	st.ActivePrompt.CanBP = true
	st.MZone[0][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1500}
	checkTactic(t, coach, st, 7, 7)
	coach.style = "Aggressive"
	checkTactic(t, coach, st, 7, 6)
	st.MZone[0][0] = &FieldCard{Pos: PosFaceUpDefense, Code: 12014404}
	burn := ActionOption{Code: 12014404, Category: 5, Index: 4, Loc: LocMZone}
	st.ActivePrompt.Actions = []ActionOption{burn}
	st.LP[1] = 800
	checkTactic(t, coach, st, 7, idleWire(burn))
}

func tacticalDuel(actions ...ActionOption) (*DuelState, *botTactics) {
	st := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{}}, "", "A", "B", 8000)
	st.Turn, st.Phase, st.DeckCount[0] = 1, PhaseMain1, 35
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, Actions: actions, CanEP: true}
	return st, &botTactics{level: 400, chokes: map[uint32]botChoke{
		44362883: {Must: true, Best: []uint32{CardAshBlossom}},
		62962630: {Avoid: []uint32{CardAshBlossom}, Best: []uint32{CardEffectVeiler}},
	}}
}

func checkTactic(t *testing.T, coach *botTactics, st *DuelState, in, want uint32) {
	t.Helper()
	got := coach.review(st, binary.LittleEndian.AppendUint32(nil, in))
	if v := binary.LittleEndian.Uint32(got); v != want {
		t.Fatalf("command %#x became %#x, want %#x", in, v, want)
	}
}

func TestTacticsBaitAndRecovery(t *testing.T) {
	start := ActionOption{Category: 5, Index: 9, Code: 44362883, Loc: LocHand}
	draw := ActionOption{Category: 5, Index: 3, Code: 70368879, Loc: LocHand}
	for _, hidden := range []uint32{0, CardAshBlossom, 999} {
		st, coach := tacticalDuel(start, draw)
		st.Hand[1] = []*FieldCard{{Code: hidden}}
		checkTactic(t, coach, st, idleWire(start), idleWire(draw))
		checkTactic(t, coach, st, idleWire(start), idleWire(start)) // no repeated override after cancellation
	}
	st, coach := tacticalDuel(start, draw)
	st.ApplyMessage(MsgChaining, buildV11Chaining(draw.Code, 0, byte(LocSZone), 0, PosFaceUpAttack, 0, byte(LocSZone), 0, 0, 1), false)
	st.ApplyMessage(MsgChainDisabled, []byte{1}, false)
	st.ApplyMessage(MsgChainEnd, nil, false)
	checkTactic(t, coach, st, 7, idleWire(start))
	checkTactic(t, coach, st, 7, 7)
	checkTactic(t, coach, st, idleWire(start), idleWire(start))
	checkTactic(t, coach, st, 0xffff0005, 0xffff0005)
}

func TestTacticsMaxxCResolutionAndReset(t *testing.T) {
	for _, negated := range []bool{true, false} {
		extend := ActionOption{Category: 1, Loc: LocHand, Code: 23}
		st, coach := tacticalDuel(extend)
		st.MZone[0][0] = &FieldCard{Code: 84815190, Pos: PosFaceUpAttack}
		st.ApplyMessage(MsgChaining, buildV11Chaining(CardMaxxC, 1, byte(LocHand), 0, 0, 1, byte(LocHand), 0, 0, 1), false)
		st.ApplyMessage(MsgChainSolving, []byte{1}, false)
		want := uint32(7)
		if negated {
			st.ApplyMessage(MsgChainNegated, []byte{1}, false)
			want = 1
		}
		st.ApplyMessage(MsgChainSolved, []byte{1}, false)
		st.ApplyMessage(MsgChainEnd, nil, false)
		checkTactic(t, coach, st, 1, want)
		st.MZone[0][0].Disabled = true
		checkTactic(t, coach, st, 1, 1)
		st.ApplyMessage(MsgNewTurn, []byte{1}, false)
		if st.botReads.turn[1].maxxC || st.botReads.turn[1].activated[CardMaxxC] {
			t.Fatal("turn memory leaked")
		}
	}
}

func TestTacticsFifthSummonAndBoardBreak(t *testing.T) {
	play := ActionOption{Category: 1, Loc: LocExtra, Code: 21}
	negate := ActionOption{Category: 1, Loc: LocExtra, Code: 84815190, Index: 6}
	wipe := ActionOption{Category: 5, Loc: LocHand, Code: 12580477, Index: 3}
	st, coach := tacticalDuel(play, negate, wipe)
	st.Hand[1] = []*FieldCard{{}}
	coach.level = 1200
	st.TurnSummons[0] = 3
	checkTactic(t, coach, st, 1, 1)
	st.TurnSummons[0]++
	checkTactic(t, coach, st, 1, idleWire(negate))
	st.MZone[1][0], st.MZone[1][1] = &FieldCard{}, &FieldCard{}
	checkTactic(t, coach, st, 1, idleWire(wipe))
}

func TestTacticsBattleEffects(t *testing.T) {
	st := battleReviewState(4000, 2300)
	st.MZone[0][0].Code = 74157028
	plan := func() battlePlan { return planBattleSequence(st, 0, 1, st.ActivePrompt.Actions) }
	if p := plan(); !p.Lethal || p.TotalDamage != 4600 {
		t.Fatalf("double attack: %+v", p)
	}
	st.botReads.turn[0].attacked[0] = true
	if plan().Lethal {
		t.Fatal("counted a third attack")
	}
	st.MZone[0][0].Code = 1546123
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1700}
	st.LP[1] = 600
	if !plan().Lethal {
		t.Fatal("missed piercing damage")
	}
	st.MZone[0][0].Disabled = true
	if plan().Lethal {
		t.Fatal("disabled piercing effect")
	}
	st.MZone[0][0].Disabled = false
	st.MZone[1][0].Pos = PosFaceDownDefense
	if plan().Lethal {
		t.Fatal("read hidden DEF")
	}
}

func TestTacticsRespondToOfferedChokeOnly(t *testing.T) {
	st, coach := tacticalDuel()
	st.LocalPlayer = 1
	st.ActivePrompt = Prompt{Player: 1, Kind: PromptSelectChain, Cancelable: true, Cards: []CardChoice{
		{Code: CardEffectVeiler, Loc: LocHand}, {Code: CardAshBlossom, Loc: LocHand},
	}}
	st.ChainStack = []ChainLink{{Code: 44362883, Con: 1, Loc: LocSZone}}
	const pass = ^uint32(0)
	checkTactic(t, coach, st, pass, 1)
	st.ActivePrompt.Forced = true
	checkTactic(t, coach, st, pass, pass)
	st.ActivePrompt.Forced = false
	st.ChainStack[0] = ChainLink{Con: 1, Code: 62962630, Loc: LocMZone}
	st.MZone[1][0] = &FieldCard{Code: 62962630, Pos: PosFaceUpAttack}
	checkTactic(t, coach, st, 1, 0)
	st.MZone[1][0].Disabled = true
	checkTactic(t, coach, st, 1, 1)
	st.ChainStack[0].Con = 0
	checkTactic(t, coach, st, 1, 1)
}

func TestTacticsUseStarterBeforeLink(t *testing.T) {
	link := ActionOption{Category: 1, Index: 2, Code: 1, Loc: LocExtra}
	engine := ActionOption{Category: 5, Index: 4, Code: 2, Loc: LocMZone}
	st, coach := tacticalDuel(link, engine)
	st.DB.Cards[1] = &data.Card{ID: 1, Type: data.TypeMonster | data.TypeLink, LevelRaw: 1}
	st.DB.Cards[2] = &data.Card{ID: 2, DescEN: "Draw 1 card."}
	st.MZone[0][0] = &FieldCard{Code: 2, Pos: PosFaceUpAttack}
	checkTactic(t, coach, st, idleWire(link), idleWire(engine))
	st.botReads.turn[0].activate(2)
	checkTactic(t, coach, st, idleWire(link), idleWire(link))
}
