package duel

import (
	"bytes"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBotDirectAttackUsesLiveATK(t *testing.T) {
	const fortress = 79229522
	st, _ := tacticalDuel()
	st.DB.Cards[fortress] = &data.Card{ID: fortress, Type: data.TypeMonster | data.TypeFusion, ATK: 0}
	st.Turn, st.Phase, st.TurnPlayer = 2, PhaseBattle, 1
	st.MZone[1][2] = &FieldCard{Code: fortress, Pos: PosFaceUpAttack, ATK: 2500}
	st.ActivePrompt = Prompt{Kind: PromptBattleCmd, Player: 1, CanM2: true, CanEP: true, Actions: []ActionOption{
		{Category: 8, Con: 1, Loc: LocMZone, Seq: 2, Index: 4, Code: fortress, Direct: true},
		{Category: 5, Con: 1, Index: 0},
	}}
	var attack botAttack
	check := func(in, want int) {
		t.Helper()
		if got := attack.review(st, comboInt(in), true); !bytes.Equal(got, comboInt(want)) {
			t.Fatalf("command %d became %x, want %d", in, got, want)
		}
	}
	check(2, 4<<16|1)
	check(3, 4<<16|1)
	check(0, 0) // Keep a chosen effect.
	st.MZone[0][1] = &FieldCard{Pos: PosFaceDownDefense}
	check(2, 2)
	st.MZone[0][1] = nil
	st.ActivePrompt.Actions[0].Direct = false
	check(2, 2)
	st.ActivePrompt.Actions[0].Direct = true
	st.MZone[1][2].ATK = 0
	check(2, 2)
}

func TestBotSetSurvivesRemainingAttacks(t *testing.T) {
	weak := ActionOption{Category: 3, Code: CardAshBlossom, Loc: LocHand}
	wall := ActionOption{Category: 3, Code: yangZingBixi, Loc: LocHand, Index: 3}
	st, coach := tacticalDuel(weak, wall)
	st.Turn, st.Phase, st.LP[0] = 3, PhaseMain2, 1500
	st.DB.Cards[weak.Code] = &data.Card{ID: weak.Code, Type: data.TypeMonster, DEF: 1800, LevelRaw: 3}
	st.DB.Cards[wall.Code] = &data.Card{ID: wall.Code, Type: data.TypeMonster, DEF: 2000, LevelRaw: 2}
	for i := range 2 {
		st.MZone[1][i] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1900}
	}
	checkTactic(t, coach, st, 7, idleWire(wall))
	if st.MZone[0][0] != nil {
		t.Fatal("trial Set changed the live field")
	}
	st.ActivePrompt.Actions = []ActionOption{weak}
	checkTactic(t, coach, st, 7, 7)
	st.MZone[1][1] = nil
	checkTactic(t, coach, st, 7, idleWire(weak))
}

func TestBotPrimalBeingPosition(t *testing.T) {
	st, coach := tacticalDuel()
	st.LocalPlayer = 1 // Raw seat 0 is the non-local CPU.
	st.ChainStack = []ChainLink{{Con: 1, Code: CardNibiru, Solving: true}, {Con: 0, Solved: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectPosition, Player: 0, EffectCode: CardNibiru, PosMask: uint8(PosFaceUp)}
	checkTactic(t, coach, st, PosFaceUpAttack, PosFaceUpAttack)
	st.ActivePrompt.EffectCode = 27204312
	checkTactic(t, coach, st, PosFaceUpAttack, PosFaceUpDefense)
	st.ActivePrompt.PosMask = uint8(PosFaceUpAttack)
	checkTactic(t, coach, st, PosFaceUpAttack, PosFaceUpAttack)
	st.ActivePrompt.PosMask = uint8(PosFaceUp)
	st.ChainStack[0].Con = 0
	checkTactic(t, coach, st, PosFaceUpAttack, PosFaceUpAttack)
	st.ChainStack[0].Con, st.IsOnline = 1, true
	checkTactic(t, coach, st, PosFaceUpAttack, PosFaceUpAttack)
}

func TestCyberDragonSearchAndFusion(t *testing.T) {
	st, coach := tacticalDuel()
	st.Turn = 2
	st.ChainStack = []ChainLink{{Code: cyberDragonCore, Loc: LocMZone, Solving: true}}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Min: 1, Max: 1, SelectHint: 506, Cards: []CardChoice{
		{Index: 5, Code: 60600126, Loc: LocDeck}, {Index: 9, Code: cyberdarkRealm, Loc: LocDeck},
	}}
	emergency := encodeCardSelection([]int{5}, false)
	realm := encodeCardSelection([]int{9}, false)
	coach.cpuExtra = []uint32{cyberTwinDragon}
	if got := coach.decide(st, emergency, true); !bytes.Equal(got, emergency) {
		t.Fatal("used the other seat's Extra Deck")
	}
	st.Extra[0] = []*FieldCard{{Code: cyberTwinDragon}}
	if got := coach.decide(st, emergency, true); !bytes.Equal(got, realm) {
		t.Fatalf("missed Realm: %x", got)
	}
	st.ChainStack[0].Loc = LocGrave
	if got := coach.decide(st, emergency, true); !bytes.Equal(got, emergency) {
		t.Fatal("changed Core's Graveyard effect")
	}
	st.ChainStack = nil
	azalea := ActionOption{Category: 1, Loc: LocExtra, Code: skyStrikerAzalea, Index: 3}
	sieger := ActionOption{Category: 1, Loc: LocExtra, Code: cyberDragonSieger, Index: 5}
	bond := ActionOption{Category: 5, Loc: LocHand, Code: powerBond, Index: 2}
	st.MZone[0][0] = &FieldCard{Code: cyberDragonCore, ATK: 400, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{Code: cyberdarkChimera, ATK: 800, Pos: PosFaceUpAttack}
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, CanBP: true, Actions: []ActionOption{azalea, sieger, bond}}
	checkTactic(t, coach, st, idleWire(azalea), idleWire(bond))
	st.ActivePrompt.Actions[2].Category = 4 // Power Bond can only be Set.
	checkTactic(t, coach, st, idleWire(azalea), idleWire(azalea))
	st.botReads.turn[0].activate(cyberdarkChimera)
	st.ActivePrompt.CanBP = false
	checkTactic(t, coach, st, idleWire(azalea), idleWire(azalea))
	st.ActivePrompt.CanBP = true
	checkTactic(t, coach, st, idleWire(azalea), idleWire(sieger))
	st.ActivePrompt = Prompt{Kind: PromptSelectEffectYN, EffectCode: skyStrikerAzalea, EffectLoc: LocMZone}
	checkTactic(t, coach, st, 1, 0)
	st.SZone[1][0] = &FieldCard{Pos: PosFaceDownDefense}
	checkTactic(t, coach, st, 1, 1)
}

func TestTraptrixKeepsAttackAndNormalSummon(t *testing.T) {
	sera := ActionOption{Category: 1, Loc: LocExtra, Code: traptrixSera}
	garden := ActionOption{Category: 5, Loc: LocSZone, Code: traptripGarden, Desc: traptripGarden<<4 | 1}
	mantis := ActionOption{Category: 0, Loc: LocHand, Code: 82738277, Index: 2}
	st, coach := tacticalDuel(sera, garden, mantis)
	st.DB.Cards[mantis.Code] = &data.Card{ID: mantis.Code, Type: data.TypeMonster, LevelRaw: 4, Setcode: 0x108a}
	st.MZone[0][0] = &FieldCard{Code: traptrixSera, ATK: 800, Pos: PosFaceUpAttack}
	checkTactic(t, coach, st, idleWire(garden), idleWire(mantis))
	checkTactic(t, coach, st, idleWire(garden), idleWire(garden)) // cancelled once
	st.ActivePrompt.Actions = []ActionOption{sera}
	st.MZone[0][0] = &FieldCard{Code: traptrixPinguicula, ATK: 2500, Pos: PosFaceUpAttack}
	st.Turn, st.ActivePrompt.CanBP = 2, true
	checkTactic(t, coach, st, idleWire(sera), 6)
	st.MZone[0][1] = &FieldCard{Code: mantis.Code, ATK: 1500, Pos: PosFaceUpAttack}
	checkTactic(t, coach, st, idleWire(sera), idleWire(sera)) // spare material
	st.MZone[0][1] = nil
	st.Phase, st.ActivePrompt.CanBP = PhaseMain2, false
	checkTactic(t, coach, st, idleWire(sera), idleWire(sera))
}

func TestYangZingCountsSlotsAndKeepsOtherPlays(t *testing.T) {
	suanni := ActionOption{Category: 0, Loc: LocHand, Code: yangZingSuanni}
	set := ActionOption{Category: 3, Loc: LocHand, Code: suanni.Code}
	jiaotu := ActionOption{Category: 0, Loc: LocHand, Code: yangZingJiaotu, Seq: 1, Index: 1}
	st, coach := tacticalDuel(suanni, set, jiaotu)
	st.Extra[0] = []*FieldCard{{Code: psychicEndPunisher}}
	checkTactic(t, coach, st, idleWire(suanni), idleWire(suanni))
	draw := ActionOption{Category: 5, Loc: LocHand, Code: CardMulcharmyFuwa, Seq: 2}
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, draw)
	checkTactic(t, coach, st, idleWire(suanni), 7)
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, ActionOption{Category: 5, Loc: LocHand, Code: 42, Index: 1, Seq: 3})
	checkTactic(t, coach, st, idleWire(suanni), idleWire(suanni))
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, ActionOption{Category: 5, Loc: LocHand, Code: yangZingZefraniu, Index: 2, Seq: 4})
	st.botReads.turn[1].maxxC = true
	checkTactic(t, coach, st, idleWire(suanni), idleWire(suanni))
	st.botReads.turn[1].maxxC = false
	checkTactic(t, coach, st, idleWire(suanni), idleWire(jiaotu))
}

func TestPsychicEndPunisherAvoidsSelfBanish(t *testing.T) {
	banish := ActionOption{Category: 5, Code: psychicEndPunisher, Loc: LocMZone}
	flip := ActionOption{Category: 2, Code: psychicEndPunisher, Loc: LocMZone, Index: 1}
	st, coach := tacticalDuel(banish, flip)
	st.Turn, st.ActivePrompt.CanBP = 3, true
	st.MZone[0][0] = &FieldCard{Code: psychicEndPunisher, Pos: PosFaceUpDefense, ATK: 3500}
	st.MZone[1][0] = &FieldCard{Code: 42, Pos: PosFaceUpAttack, ATK: 1800}
	checkTactic(t, coach, st, idleWire(banish), idleWire(flip))
	st.MZone[0][0].Pos = PosFaceUpAttack
	checkTactic(t, coach, st, idleWire(banish), 6)
	st.Phase, st.ActivePrompt.CanBP = PhaseMain2, false
	checkTactic(t, coach, st, idleWire(banish), 7)
	st.MZone[0][1] = &FieldCard{Code: yangZingBixi, Pos: PosFaceUpDefense}
	checkTactic(t, coach, st, idleWire(banish), idleWire(banish))
}

func TestNativeJiaotuPunisher(t *testing.T) {
	root, db := nativeOpeningDB(t)
	const stardust = 44508094
	deck, dummy := &data.Deck{Extra: []uint32{stardust, psychicEndPunisher}}, &data.Deck{}
	for range 40 {
		deck.Main = append(deck.Main, 89631139)
		dummy.Main = append(dummy.Main, 89631139)
	}
	copy(deck.Main, []uint32{yangZingSuanni, yangZingJiaotu, yangZingBixi})
	copy(deck.Main[10:], []uint32{yangZingChiwen, yangZingSuanni, yangZingZefraniu, yangZingBian})
	init := handTestSnapshot{db: db, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startLP: 8000, startHand: 5, deal0: deck, deal1: dummy}
	st, engine, err := init.start(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	// Raw seat 0 is the CPU. Its hand and Extra Deck stay hidden in the
	// human player's view, even while it chooses its own materials.
	st.LocalPlayer = 1
	coach := botTactics{level: 400, cpuExtra: deck.Extra}
	// Propose the competing summon at each end of the line.
	proposals := [...]ActionOption{{Code: yangZingSuanni, Category: 0}, {Code: yangZingJiaotu, Category: 5}, {Code: stardust, Category: 1}}
	var actions, picks int
	for range 64 {
		if _, ok := nextComboPrompt(t.Context(), st, engine); !ok || st.Turn > 1 {
			t.Fatalf("interrupted after %d Main Phase actions and %d Deck choices", actions, picks)
		}
		p := st.ActivePrompt
		resp := computePassDummyResponse(st)
		if p.Player == 0 {
			engine.SyncFromCore(st)
			switch {
			case p.Kind == PromptIdleCmd:
				for _, fc := range st.MZone[1] {
					if fc.IsFaceUp() && fc.Code == psychicEndPunisher {
						if actions != len(proposals) || picks != 2 || fc.ATK != 3500 {
							t.Fatalf("unexpected line: %d actions, %d choices, %+v", actions, picks, fc)
						}
						return
					}
				}
				if actions == 0 && (len(st.Extra[1]) != 2 || len(st.Hand[1]) != 5 || st.Extra[1][0].Code != 0 || st.Hand[1][0].Code != 0) {
					t.Fatal("CPU cards visible to the opponent")
				}
				if actions >= len(proposals) {
					t.Fatalf("expected Psychic End Punisher, got %v", st.Log)
				}
				want := proposals[actions]
				resp = nil
				for _, a := range p.Actions {
					if a.Code == want.Code && a.Category == want.Category {
						resp = comboInt(int(idleWire(a)))
					}
				}
				if resp == nil {
					t.Fatalf("missing competing offer %+v in %v", want, p.Actions)
				}
				actions++
			case p.Kind == PromptSelectCard && p.SelectHint == 509:
				// Chiwen has both 0 ATK and 0 DEF, so is offered twice.
				for _, c := range p.Cards {
					if c.effectiveCode() == yangZingChiwen {
						resp = encodeCardSelection([]int{c.Index}, st.CompatMode)
						picks++
					}
				}
			}
			resp = coach.decide(st, resp, true)
		}
		sendComboChoice(st, engine, comboChoice{response: resp})
	}
	t.Fatal("no Synchro Summon")
}
