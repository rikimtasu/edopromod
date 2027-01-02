package duel

import (
	"bytes"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBotTrapSupport(t *testing.T) {
	st, _ := tacticalDuel()
	monster := func(id uint32, set uint64, extra uint32) *FieldCard {
		st.DB.Cards[id] = &data.Card{ID: id, Type: data.TypeMonster | extra, Setcode: set}
		return &FieldCard{Code: id, Loc: LocMZone, Pos: PosFaceUpAttack}
	}
	for _, tc := range []struct {
		trap uint32
		body *FieldCard
	}{
		{ryzealPlasmaHole, monster(ryzealDetonator, 0x1be, data.TypeXyz)},
		{unchainedEscape, monster(41165831, 0x1130, 0)},
		{mathmechInduction, monster(mathmechSigma, 0x132, 0)},
		{malissMirror, monster(malissRabbit, 0x1bf, 0)},
	} {
		st.DB.Cards[tc.trap] = &data.Card{ID: tc.trap, Type: data.TypeTrap}
		st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
		st.IRCache.Put(&CardIR{Code: tc.trap, HasScript: true, Effects: []CardEffectIR{{EffectTypes: []string{"ACTIVATE"}, Categories: []string{"DESTROY"}}}})
		trap := &FieldCard{Code: tc.trap, Loc: LocSZone, Pos: PosFaceDownDefense}
		st.MZone[1][0] = tc.body
		st.MZone[0][0] = monster(iceRyzeal, 0x1be, 0)
		before := boardValue(st, 0)
		st.SZone[0][0] = trap
		if comboDisruption(st, trap) || boardValue(st, 0) != before {
			t.Fatalf("credited %d with only the opponent's support", tc.trap)
		}
		st.MZone[1][0], st.MZone[0][0] = nil, tc.body
		tc.body.Pos = PosFaceDownDefense
		if comboDisruption(st, trap) {
			t.Fatalf("used a face-down monster for %d", tc.trap)
		}
		tc.body.Pos = PosFaceUpDefense
		withTrap := boardValue(st, 0)
		st.SZone[0][0] = nil
		if !comboDisruption(st, trap) || withTrap <= boardValue(st, 0) {
			t.Fatalf("ignored supported Trap %d", tc.trap)
		}
	}
	st.MZone[0][0] = nil
	st.Hand[0] = []*FieldCard{{Code: malissRabbit}}
	if !botTrapSupported(st, 0, malissMirror) || botTrapSupported(st, 1, malissMirror) {
		t.Fatal("Maliss banish used the wrong hand")
	}
	st.Grave[0] = []*FieldCard{{Code: mathmechSigma}, {Code: mathmechSigma}}
	if botTrapSupported(st, 0, mathmechSuperfactorial) {
		t.Fatal("counted two copies of the same Mathmech")
	}
	st.Grave[0][1] = monster(mathmechCircular, 0x132, 0)
	if !botTrapSupported(st, 0, mathmechSuperfactorial) {
		t.Fatal("missed two distinct Mathmech names")
	}
}

func TestBotMulcharmyKeepsOtherPlays(t *testing.T) {
	set := ActionOption{Category: 4, Index: 2, Con: 1, Code: ryzealPlasmaHole, Loc: LocHand}
	draw := ActionOption{Category: 0, Con: 1, Code: CardMulcharmyFuwa, Loc: LocHand}
	st, coach := tacticalDuel(set, draw)
	st.ActivePrompt.Player, st.TurnPlayer = 1, 1
	st.DB.Cards[set.Code] = &data.Card{ID: set.Code, Type: data.TypeTrap}
	st.Hand[1] = []*FieldCard{{}, {}}
	checkTactic(t, coach, st, idleWire(set), 7)
	st.IsOnline = true
	checkTactic(t, coach, st, idleWire(set), idleWire(set))
	st.IsOnline = false
	st.ActivePrompt.CanEP = false
	checkTactic(t, coach, st, idleWire(set), idleWire(set))
	st.ActivePrompt.CanEP = true
	st.SZone[1][2] = &FieldCard{Pos: PosFaceDownDefense}
	checkTactic(t, coach, st, idleWire(set), idleWire(set))
	st.SZone[1][2] = nil
	st.ActivePrompt.Actions[1].Code = CardMaxxC
	checkTactic(t, coach, st, idleWire(set), idleWire(set))
	st.ActivePrompt.Actions = []ActionOption{set, draw, {Category: 0, Index: 1, Con: 1, Code: iceRyzeal, Loc: LocHand}}
	checkTactic(t, coach, st, idleWire(set), idleWire(set))
}

func TestBotDetonatorKeepsMaterial(t *testing.T) {
	const pass = ^uint32(0)
	st, coach := tacticalDuel()
	st.TurnPlayer = 1
	st.MZone[0][0] = &FieldCard{Code: ryzealDetonator, Pos: PosFaceUpAttack, Overlays: []uint32{iceRyzeal, swordRyzeal}}
	st.ChainStack = []ChainLink{{Con: 1, Loc: LocHand, Code: CardAshBlossom}}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Cancelable: true, Cards: []CardChoice{
		{Code: ryzealDetonator, Loc: LocMZone, Desc: ryzealDetonator << 4},
		{Code: ryzealDetonator, Loc: LocMZone, Desc: ryzealDetonator<<4 | 1, Index: 1},
	}}
	check := func(in, want uint32) {
		t.Helper()
		if got := coach.decide(st, comboInt(int(in)), true); !bytes.Equal(got, comboInt(int(want))) {
			t.Fatalf("Detonator reply %x, want %x", got, want)
		}
	}
	check(0, 0) // The on-summon attachment is a different effect.
	check(1, pass)
	st.ActivePrompt.Cards[1].Desc = ryzealDetonator<<20 | 1
	check(1, pass)
	st.ActivePrompt.Forced = true
	check(1, 1)
	st.ActivePrompt.Forced = false
	st.IsOnline = true
	check(1, 1)
	st.IsOnline = false
	st.MZone[1][4] = &FieldCard{Pos: PosFaceDownDefense}
	check(1, 1)
	st.MZone[1][4] = nil
	st.DB.Cards[55144522] = &data.Card{ID: 55144522, Type: data.TypeSpell}
	st.ChainStack[0] = ChainLink{Con: 1, Code: 55144522, Loc: LocSZone, Seq: 3}
	st.SZone[1][3] = &FieldCard{Code: 55144522, Pos: PosFaceUpAttack}
	check(1, pass)
	st.SZone[1][1] = &FieldCard{Pos: PosFaceDownDefense}
	check(1, 1)
	st.SZone[1][1] = nil
	st.DB.Cards[55144522].Type |= data.TypeContinuous
	check(1, 1)
}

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
			if got, why := coach.payoffTarget(st, want); !bytes.Equal(got, want) || why != "" {
				t.Fatal("reapplied an already correct selection")
			}
			st.IsOnline = true
			if got := coach.decide(st, old, true); !bytes.Equal(got, old) {
				t.Fatal("applied a Solo selection in an online game")
			}
			st.IsOnline = false
			for _, invalid := range [][]byte{comboInt(-1), encodeCardSelection([]int{0}, classic), encodeCardSelection([]int{4, 7}, classic)} {
				if got, _ := coach.payoffTarget(st, invalid); !bytes.Equal(got, invalid) {
					t.Fatal("rewrote a cancellation, stale or multi-card reply")
				}
			}
			st.ChainStack[0].Negated = true
			if _, why := coach.payoffTarget(st, old); why != "" {
				t.Fatal("negated effect")
			}
			st.ChainStack[0].Negated = false
			st.ActivePrompt.Cards[1].Con = 0
			if _, why := coach.payoffTarget(st, old); why != "" {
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

func TestMoonMirrorShieldBattleAndMagnificaDoubleAttack(t *testing.T) {
	st := battleReviewState(8000, 1200, 1600)
	st.DB = &data.CardDB{Cards: map[uint32]*data.Card{
		42009836:             {ID: 42009836, Type: data.TypeMonster | data.TypeEffect, ATK: 1200},
		94853057:             {ID: 94853057, Type: data.TypeMonster | data.TypeEffect, ATK: 1600},
		cardMoonMirrorShield: {ID: cardMoonMirrorShield, Type: data.TypeSpell | data.TypeEquip},
		cardFinalSigma:       {ID: cardFinalSigma, Type: data.TypeMonster | data.TypeSynchro, ATK: 3000},
		mathmechCircular:     {ID: mathmechCircular, Type: data.TypeMonster | data.TypeEffect, ATK: 1500},
		exosisterMagnifica:   {ID: exosisterMagnifica, Type: data.TypeMonster | data.TypeXyz | data.TypeEffect, LevelRaw: 8, ATK: 2800},
	}}
	st.MZone[0][0].Code = 42009836
	st.MZone[0][1].Code = 94853057
	st.ActivePrompt.Actions[0].Code = 42009836
	st.ActivePrompt.Actions[1].Code = 94853057
	st.MZone[1][0] = &FieldCard{Code: mathmechCircular, ATK: 1500, Pos: PosFaceUpAttack}
	st.MZone[1][1] = &FieldCard{Code: cardFinalSigma, ATK: 3000, Pos: PosFaceUpAttack}
	st.SZone[0][0] = &FieldCard{Code: cardMoonMirrorShield, Pos: PosFaceUpAttack}
	st.botReads.setEquip(0, 0, ZoneRef{Con: 0, Loc: LocMZone, Seq: 0})

	var b botAttack
	dynaAtk := comboInt(0<<16 | 1)
	if got := b.review(st, dynaAtk, true); !bytes.Equal(got, dynaAtk) {
		t.Fatalf("cancelled Moon Mirror Shield attack: got %x", got)
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, SelectHint: 549, Min: 1, Max: 1, Cards: []CardChoice{
		{Index: 0, Con: 1, Loc: LocMZone, Seq: 0, Code: mathmechCircular},
		{Index: 1, Con: 1, Loc: LocMZone, Seq: 1, Code: cardFinalSigma},
	}}
	pickCircular := encodeCardSelection([]int{0}, false)
	pickSigma := encodeCardSelection([]int{1}, false)
	if got := b.review(st, pickCircular, true); !bytes.Equal(got, pickSigma) {
		t.Fatalf("expected Moon Mirror Shield attacker to clear 3000-ATK Final Sigma first, got %v", got)
	}

	st.botReads.clearEquipFromZone(0, LocSZone, 0)
	if botHasMoonMirrorShield(st, 0, 0) {
		t.Fatal("expected equip cleared when SZone card moved")
	}

	// Exosisters Magnifica (2800 ATK x 2 = 5600 lethal against 5600 LP).
	st2 := NewDuelState(st.DB, "", "", "", 8000)
	st2.LP[1] = 5600
	st2.MZone[0][0] = &FieldCard{Code: exosisterMagnifica, ATK: 2800, Pos: PosFaceUpAttack}
	if !projectedBattle(st2, 0).Lethal {
		t.Fatal("missed Exosisters Magnifica double-attack lethal")
	}
}

func TestRyzealPluginAttackLockFuwalosAndSwordSearch(t *testing.T) {
	st, coach := tacticalDuel()
	st.DB.Cards[ryzealDetonator] = &data.Card{ID: ryzealDetonator, Type: data.TypeMonster | data.TypeXyz | data.TypeEffect, LevelRaw: 4, ATK: 3000}
	st.DB.Cards[iceRyzeal] = &data.Card{ID: iceRyzeal, Type: data.TypeMonster | data.TypeEffect, LevelRaw: 4, ATK: 1700}
	st.DB.Cards[72238166] = &data.Card{ID: 72238166, Type: data.TypeMonster | data.TypeEffect, LevelRaw: 4, ATK: 1400}
	st.LP[1] = 5500
	st.MZone[0][0] = &FieldCard{Code: ryzealDetonator, ATK: 3000, Pos: PosFaceUpAttack, Overlays: []uint32{iceRyzeal, swordRyzeal}}
	st.MZone[0][1] = &FieldCard{Code: iceRyzeal, ATK: 1700, Pos: PosFaceUpAttack}
	st.MZone[0][2] = &FieldCard{Code: 72238166, ATK: 1400, Pos: PosFaceUpAttack}
	if !projectedBattle(st, 0).Lethal {
		t.Fatal("expected unlocked board to project lethal")
	}
	st.botReads.turn[0].ryzealPluginLock = true
	if projectedBattle(st, 0).Lethal {
		t.Fatal("counted non-Rank-4-Xyz attackers after Ryzeal Plugin lock")
	}

	// Saturated Detonator (>= 2 materials) lets Plugin target Duo Drive instead of overriding.
	st.ChainStack = []ChainLink{{Con: 0, Code: 60394026, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocMZone, Code: 7511613},
		{Index: 1, Con: 0, Loc: LocMZone, Code: ryzealDetonator},
	}}
	keepDuo := encodeCardSelection([]int{0}, false)
	if got := coach.decide(st, keepDuo, true); !bytes.Equal(got, keepDuo) {
		t.Fatal("overrode Plugin onto an already-saturated Detonator")
	}

	// Active Mulcharmy Fuwalos keeps Special Summon Ice Ryzeal from hand (0 Fuwalos draws).
	normal := ActionOption{Category: 0, Index: 2, Loc: LocHand, Code: iceRyzeal}
	special := ActionOption{Category: 1, Index: 3, Loc: LocHand, Code: iceRyzeal}
	stF, coachF := tacticalDuel(special, normal)
	stF.botReads.turn[1].fuwalos = true
	checkTactic(t, coachF, stF, idleWire(special), idleWire(special))

	// Sword Ryzeal search prefers Ext Ryzeal over a duplicate spent Ice Ryzeal.
	stF.botReads.turn[0].activate(iceRyzeal)
	stF.ChainStack = []ChainLink{{Con: 0, Code: swordRyzeal, Solving: true}}
	stF.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 506, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocDeck, Code: iceRyzeal},
		{Index: 1, Con: 0, Loc: LocDeck, Code: extRyzeal},
		{Index: 2, Con: 0, Loc: LocDeck, Code: starRyzeal},
	}}
	if got := coachF.decide(stF, encodeCardSelection([]int{0}, false), true); !bytes.Equal(got, encodeCardSelection([]int{1}, false)) {
		t.Fatalf("expected Sword Ryzeal to search Ext Ryzeal, got %v", got)
	}
	stF.botReads.turn[0].activate(extRyzeal)
	if got := coachF.decide(stF, encodeCardSelection([]int{0}, false), true); !bytes.Equal(got, encodeCardSelection([]int{2}, false)) {
		t.Fatalf("expected Sword Ryzeal to search Star Ryzeal once Ice and Ext are spent, got %v", got)
	}
}

func TestHostileTargetReviewAndTyphonEmptyBoardGuard(t *testing.T) {
	st, coach := tacticalDuel()
	st.CompatMode = true
	st.DB.Cards[5380979] = &data.Card{ID: 5380979, Type: data.TypeTrap}
	st.DB.Cards[73639099] = &data.Card{ID: 73639099, Type: data.TypeMonster | data.TypeLink | data.TypeEffect, ATK: 800}

	// 1. TY-PHON bounce redirects friendly target to opponent's monster.
	st.MZone[0][0] = &FieldCard{Code: 93039339, ATK: 2900, Pos: PosFaceUpAttack}
	st.MZone[1][0] = &FieldCard{Code: 73639099, ATK: 800, Pos: PosFaceUpAttack}
	st.ChainStack = []ChainLink{{Con: 0, Loc: LocMZone, Code: 93039339, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 505, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocMZone, Seq: 0, Code: 93039339},
		{Index: 1, Con: 1, Loc: LocMZone, Seq: 0, Code: 73639099},
	}}
	if got := coach.decide(st, encodeCardSelection([]int{0}, true), true); !bytes.Equal(got, encodeCardSelection([]int{1}, true)) {
		t.Fatalf("TY-PHON bounced friendly monster: %v", got)
	}

	// 2. Detonator redirects away from opponent's already-resolving Normal Trap onto opponent's other Set card.
	st.SZone[1][0] = &FieldCard{Code: 5380979, Pos: PosFaceUpAttack}
	st.SZone[1][1] = &FieldCard{Pos: PosFaceDownDefense}
	st.ChainStack = []ChainLink{
		{Con: 1, Loc: LocSZone, Seq: 0, Code: 5380979},
		{Con: 0, Loc: LocMZone, Seq: 0, Code: ryzealDetonator, Solving: true},
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 502, Cards: []CardChoice{
		{Index: 0, Con: 1, Loc: LocSZone, Seq: 0, Code: 5380979},
		{Index: 1, Con: 1, Loc: LocSZone, Seq: 1},
	}}
	if got := coach.decide(st, encodeCardSelection([]int{0}, true), true); !bytes.Equal(got, encodeCardSelection([]int{1}, true)) {
		t.Fatalf("Detonator targeted resolving Welcome Labrynth instead of other Set card: %v", got)
	}

	// 3. Mathmech Subtraction in Adaptive style redirects friendly target to opponent monster.
	coach.style = "Adaptive"
	st.ChainStack = []ChainLink{{Con: 0, Loc: LocHand, Code: mathmechSubtraction}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 514, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocMZone, Seq: 0, Code: 93039339},
		{Index: 1, Con: 1, Loc: LocMZone, Seq: 0, Code: 73639099},
	}}
	if got := coach.decide(st, encodeCardSelection([]int{0}, true), true); !bytes.Equal(got, encodeCardSelection([]int{1}, true)) {
		t.Fatalf("Mathmech Subtraction debuffed friendly monster in Adaptive style: %v", got)
	}

	// 4. TY-PHON summon/effect vetoed on empty opponent monster board, permitted against opposing monster.
	typhonSummon := ActionOption{Category: 1, Index: 0, Con: 0, Loc: LocExtra, Code: 93039339}
	stIdle, coachIdle := tacticalDuel(typhonSummon)
	stIdle.Turn = 2
	stIdle.MZone[0][0] = &FieldCard{Code: 30106950, ATK: 1900, Pos: PosFaceUpAttack}
	checkTactic(t, coachIdle, stIdle, idleWire(typhonSummon), 7)
	stIdle.MZone[1][0] = &FieldCard{Code: 73639099, ATK: 2500, Pos: PosFaceUpAttack}
	checkTactic(t, coachIdle, stIdle, idleWire(typhonSummon), idleWire(typhonSummon))
}

func TestGoblinUnchainedMediusAndPreventLethal(t *testing.T) {
	st, coach := tacticalDuel()
	st.DB.Cards[goblinGoneWild] = &data.Card{ID: goblinGoneWild, Type: data.TypeMonster | data.TypeEffect, Race: 8, LevelRaw: 6}
	st.DB.Cards[goblinMeanMerciless] = &data.Card{ID: goblinMeanMerciless, Type: data.TypeMonster | data.TypeEffect, Race: 8, LevelRaw: 3}
	st.DB.Cards[goblinDuggCharger] = &data.Card{ID: goblinDuggCharger, Type: data.TypeMonster | data.TypeEffect, Race: 1, LevelRaw: 3}
	st.DB.Cards[goblinScrounging] = &data.Card{ID: goblinScrounging, Type: data.TypeMonster | data.TypeEffect, Race: 8, LevelRaw: 4}
	st.DB.Cards[44508094] = &data.Card{ID: 44508094, Type: data.TypeMonster | data.TypeSynchro | data.TypeEffect, LevelRaw: 8}

	// 1. With only 1 Fiend on field and Yama not yet summoned, Gone Wild summons Fiend-Type Mean Merciless over Warrior Dugg Charger.
	st.MZone[0][0] = &FieldCard{Code: goblinGoneWild, Pos: PosFaceUpAttack}
	st.ChainStack = []ChainLink{{Con: 0, Code: goblinGoneWild, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 509, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocDeck, Code: goblinScrounging},
		{Index: 1, Con: 0, Loc: LocDeck, Code: goblinDuggCharger},
		{Index: 2, Con: 0, Loc: LocDeck, Code: goblinMeanMerciless},
	}}
	if got := coach.decide(st, encodeCardSelection([]int{0}, false), true); !bytes.Equal(got, encodeCardSelection([]int{2}, false)) {
		t.Fatalf("expected Fiend Mean Merciless for Yama access, got %v", got)
	}
	st.botReads.turn[0].activate(unchainedYama)
	if got := coach.decide(st, encodeCardSelection([]int{0}, false), true); !bytes.Equal(got, encodeCardSelection([]int{1}, false)) {
		t.Fatalf("expected Dugg Charger once Yama is online, got %v", got)
	}

	// 2. Yama GY revival declines optional self-destruction when no Unchained float target is on field.
	st.ChainStack = []ChainLink{{Con: 0, Loc: LocGrave, Code: unchainedYama, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectYesNo, Player: 0}
	if got := coach.decide(st, comboInt(1), true); !bytes.Equal(got, comboInt(0)) {
		t.Fatalf("expected Yama to keep revived monster without Unchained float target, got %x", got)
	}

	// 3. Medius the Pure on Turn 1 with HINTMSG_OPERATECARD (579) selects Elfnote Power Patron for a Synchro Extra Deck.
	st.Turn = 1
	st.Extra[0] = []*FieldCard{{Code: 44508094}}
	st.ChainStack = []ChainLink{{Con: 0, Code: mediusThePure, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, Min: 1, Max: 1, SelectHint: 579, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocDeck, Code: doomzPowerPatron},
		{Index: 1, Con: 0, Loc: LocDeck, Code: elfnotePowerPatron},
	}}
	if got := coach.decide(st, encodeCardSelection([]int{0}, false), true); !bytes.Equal(got, encodeCardSelection([]int{1}, false)) {
		t.Fatalf("expected Medius to select Elfnote Power Patron for Synchro Extra Deck, got %v", got)
	}

	// 4. preventLethal does not waste Ash Blossom when 2 opposing 3000-ATK attackers still deal lethal through 1 blocker.
	setAsh := ActionOption{Category: 3, Index: 0, Con: 0, Loc: LocHand, Code: CardAshBlossom}
	stL, coachL := tacticalDuel(setAsh)
	stL.DB.Cards[CardAshBlossom] = &data.Card{ID: CardAshBlossom, Type: data.TypeMonster | data.TypeEffect | data.TypeTuner, LevelRaw: 3}
	stL.LP[0] = 2000
	stL.MZone[1][0] = &FieldCard{Code: 89631139, ATK: 3000, Pos: PosFaceUpAttack}
	stL.MZone[1][1] = &FieldCard{Code: 89631139, ATK: 3000, Pos: PosFaceUpAttack}
	checkTactic(t, coachL, stL, 7, 7)

	// 5. Mulcharmy Meowls holds on empty GY/banish when Fuwalos is already on the chain, but fires when alone.
	stM, coachM := tacticalDuel()
	stM.TurnPlayer = 1
	stM.Phase = PhaseMain1
	stM.DeckCount[0] = 35
	stM.ChainStack = []ChainLink{{Con: 0, Loc: LocHand, Code: CardMulcharmyFuwa}}
	stM.ActivePrompt = Prompt{Kind: PromptSelectChain, Player: 0, Cancelable: true, Cards: []CardChoice{
		{Index: 0, Con: 0, Loc: LocHand, Code: cardMulcharmyMeowls},
	}}
	if got := coachM.decide(stM, comboInt(0), true); !bytes.Equal(got, comboInt(-1)) {
		t.Fatalf("expected Meowls to hold behind Fuwalos on empty GY/banish, got %x", got)
	}
	stM.ChainStack = nil
	if got := coachM.decide(stM, comboInt(0), true); !bytes.Equal(got, comboInt(0)) {
		t.Fatalf("expected standalone Meowls to remain allowed, got %x", got)
	}
}
