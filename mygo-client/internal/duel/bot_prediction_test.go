package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func predictionDuel(cards ...uint32) *DuelState {
	st := priorityDuel("", cards...)
	st.DeckCount = [2]int{34, 34}
	return st
}

func reviewedChainIndex(st *DuelState, chosen int32) int32 {
	resp := binary.LittleEndian.AppendUint32(nil, uint32(chosen))
	return int32(binary.LittleEndian.Uint32(reviewBotChain(st, resp)))
}

func TestBotOpeningMulcharmyChoice(t *testing.T) {
	st := predictionDuel(cardMulcharmyMeowls, cardMulcharmyPurulia, CardMulcharmyFuwa)
	st.Turn, st.Phase, st.ExtraCount[1] = 2, PhaseDraw, 15
	st.ChainStack = nil
	coach := &botTactics{level: 400}
	checkTactic(t, coach, st, 0, 2)
	checkTactic(t, coach, st, 1, 1)
	checkTactic(t, coach, st, ^uint32(0), ^uint32(0))
	st.ChainStack = []ChainLink{{Con: 0, Code: cardMulcharmyPurulia}}
	checkTactic(t, coach, st, 0, 2)
	st.ChainStack[0].Con = 1
	checkTactic(t, coach, st, 0, 0)
	st.ChainStack = nil
	st.Grave[1] = []*FieldCard{{Code: 1}}
	checkTactic(t, coach, st, 0, 0)
	st.Grave[1] = nil
	st.Removed[1] = []*FieldCard{{}}
	checkTactic(t, coach, st, 0, 0)
	st.Removed[1] = nil
	st.ExtraCount[1] = 0
	checkTactic(t, coach, st, 0, 0)
	st.ExtraCount[1] = 15
	st.botReads.turn[0].activate(CardMulcharmyFuwa)
	checkTactic(t, coach, st, 0, 0)
	st.botReads.turn[0] = botTurn{}
	st.ActivePrompt.Cards = st.ActivePrompt.Cards[:2]
	checkTactic(t, coach, st, 0, 0)
}

func TestBotPredictsSummonSource(t *testing.T) {
	for _, tc := range []struct {
		label string
		want  int32
	}{
		{"Special Summon 1 monster from your hand.", 0},
		{"Special Summon 1 monster from your Deck.", 1},
		{"Special Summon 1 monster from your Extra Deck.", 1},
		{"Special Summon 1 monster from your GY.", 2},
		{"Special Summon 1 of your banished monsters.", 2},
	} {
		st := predictionDuel(84192580, CardMulcharmyFuwa, 87126721)
		st.ChainStack[0].DescText = tc.label
		for _, choice := range []int32{-1, 0, 1, 2} {
			if got := reviewedChainIndex(st, choice); got != tc.want {
				t.Errorf("%s: reviewed %d as %d, want %d", tc.label, choice, got, tc.want)
			}
		}
		if got := pickSmartChainIndex(st, st.ActivePrompt); got != int(tc.want) {
			t.Errorf("%s: fallback chose %d, want %d", tc.label, got, tc.want)
		}
	}
}

func TestBotPredictsFromPublicResolutions(t *testing.T) {
	st := predictionDuel(CardMulcharmyFuwa, 87126721)
	st.ChainStack = nil
	activate := func() {
		st.ApplyMessage(MsgChaining, buildV11Chaining(101, 1, byte(LocMZone), 2, PosFaceUpAttack, 1, byte(LocMZone), 2, 777, 1), false)
	}
	resolve := func(src uint32, negate bool) {
		st.ApplyMessage(MsgChainSolving, []byte{1}, false)
		if negate {
			st.ApplyMessage(MsgChainNegated, []byte{1}, false)
		} else {
			st.ApplyMessage(MsgMove, nativeMovePayload(0, 1, src, 0, 0, 1, LocMZone, 3, PosFaceUpAttack, ReasonSpSummon), false)
		}
		st.ApplyMessage(MsgChainSolved, []byte{1}, false)
		st.ApplyMessage(MsgChainEnd, nil, false)
	}
	activate()
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Fatalf("guessed a source before observing the unknown effect: %d", got)
	}
	resolve(LocGrave, false)
	activate()
	resolve(0, true)
	st.ApplyMessage(MsgNewTurn, []byte{1}, false)
	st.Phase = PhaseMain1
	activate()
	if got := reviewedChainIndex(st, 0); got != 1 {
		t.Fatalf("forgot the previous revival after a negation and turn change: %d", got)
	}
	st.ChainStack[0].Desc++
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Fatal("applied another effect's history")
	}
	st.ChainStack[0].Desc--
	resolve(LocDeck, false)
	activate()
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Fatal("overrode a pass despite conflicting observations")
	}
}

func TestBotPredictsRevealedSearchFromEitherSeat(t *testing.T) {
	for _, local := range []int{0, 1} {
		for _, bot := range []int{0, 1} {
			st := predictionDuel(CardMulcharmyFuwa, CardDrollLockBird)
			st.LocalPlayer, st.TurnPlayer, st.ChainStack = local, 1-bot, nil
			rawBot := uint8(bot ^ local)
			st.ActivePrompt.Player = int(rawBot)
			for i := range st.ActivePrompt.Cards {
				st.ActivePrompt.Cards[i].Con = bot
			}
			st.DB.Cards[202] = &data.Card{ID: 202, Type: data.TypeSpell, DescEN: "Add 1 monster from your Deck to your hand."}
			st.RevealAll = true // Spectator visibility must not influence the bot.
			st.ApplyMessage(MsgMove, nativeMovePayload(202, 1-rawBot, LocDeck, 0, 0, 1-rawBot, LocHand, 0, 0, ReasonEffect), false)
			confirm := []byte{1 - rawBot, 1, 0, 0, 0, 202, 0, 0, 0, 1 - rawBot, byte(LocHand), 0, 0, 0, 0}
			st.ApplyMessage(MsgConfirmCards, confirm, false)
			if got := reviewedChainIndex(st, -1); got != -1 {
				t.Fatalf("local=%d bot=%d: acted on a private search", local, bot)
			}
			confirm[0] = rawBot
			st.ApplyMessage(MsgConfirmCards, confirm, false)
			st.ApplyMessage(MsgShuffleHand, []byte{1 - rawBot, 1, 0, 0, 0, 202, 0, 0, 0}, false)
			if got := reviewedChainIndex(st, -1); got != 1 {
				t.Fatalf("local=%d bot=%d: missed Droll before revealed follow-up: %d", local, bot, got)
			}
			st.ApplyMessage(MsgMove, nativeMovePayload(0, 1-rawBot, LocHand, 0, 0, 1-rawBot, LocSZone, 0, PosFaceDownDefense, ReasonEffect), false)
			if got := reviewedChainIndex(st, -1); got != -1 {
				t.Fatal("kept predicting a card after an unknown card left hand")
			}
		}
	}
}

func TestBotPredictionPreservesTacticalChoices(t *testing.T) {
	st := predictionDuel(CardMulcharmyFuwa, CardMaxxC)
	st.IRCache = NewCardIRCache(func(code uint32) (string, bool) {
		return `local s,id=GetID()
function s.initial_effect(c)
    local e1=Effect.CreateEffect(c)
    e1:SetType(EFFECT_TYPE_IGNITION)
    e1:SetRange(LOCATION_MZONE)
    e1:SetCategory(CATEGORY_SPECIAL_SUMMON)
    e1:SetOperation(s.op)
    c:RegisterEffect(e1)
end
function s.op(e,tp)
    local g=Duel.SelectMatchingCard(tp,Card.IsMonster,tp,LOCATION_DECK,0,1,1,nil)
    Duel.SpecialSummon(g,0,tp,tp,false,false,POS_FACEUP)
end`, code == 101
	})
	if got := reviewedChainIndex(st, -1); got != 1 {
		t.Fatalf("missed script-based prediction: %d", got)
	}
	if got := reviewedChainIndex(st, 0); got != 0 {
		t.Fatal("changed a matching draw trap")
	}
	st.ChainStack[0].DescText = "Gain 500 LP."
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Fatal("ignored the active effect description")
	}
	for name, change := range map[string]func(*DuelState){
		"trigger":    func(s *DuelState) { s.ActivePrompt.SpeCount = 0x7f },
		"forced":     func(s *DuelState) { s.ActivePrompt.Forced = true },
		"low deck":   func(s *DuelState) { s.DeckCount[0] = 18 },
		"own turn":   func(s *DuelState) { s.TurnPlayer = 0 },
		"own chain":  func(s *DuelState) { s.ChainStack[0].Con = 0 },
		"negated":    func(s *DuelState) { s.ChainStack[0].Negated = true },
		"other mode": func(s *DuelState) { s.ActivePrompt.Cards[0].ClientMode = 1 },
		"other play": func(s *DuelState) { s.ActivePrompt.Cards[0].Code = CardAshBlossom },
		"draw lock":  func(s *DuelState) { s.ActiveTurnLocks = []TurnLock{{SourceCode: CardDrollLockBird}} },
	} {
		st := predictionDuel(CardMulcharmyFuwa, CardMaxxC)
		st.ChainStack[0].DescText = "Special Summon 1 monster from your Deck."
		change(st)
		if got := reviewedChainIndex(st, -1); got != -1 {
			t.Errorf("%s: changed pass to %d", name, got)
		}
	}
}

func TestBotReservesAshForRevealedFollowUp(t *testing.T) {
	st := predictionDuel(CardAshBlossom, CardImpermanence, CardEffectVeiler)
	st.ChainStack[0].DescText = "Special Summon 1 monster from your Deck."
	st.DB.Cards[202] = &data.Card{ID: 202, Type: data.TypeSpell, DescEN: "Add 1 monster from your Deck to your hand."}
	check := func(want int) {
		t.Helper()
		if got := reviewedChainIndex(st, 0); int(got) != want {
			t.Errorf("sidecar review chose %d, want %d", got, want)
		}
		if got := pickSmartChainIndex(st, st.ActivePrompt); got != want {
			t.Errorf("fallback chose %d, want %d", got, want)
		}
	}
	check(0)
	// Classic protocol: reveal to player 0, skip-panel byte, count and card tuple.
	st.ApplyMessage(MsgConfirmCards, []byte{0, 0, 1, 202, 0, 0, 0, 1, byte(LocHand), 0}, true)
	check(2)
	st.ActivePrompt.Cards = st.ActivePrompt.Cards[:2]
	check(1)
	st.MZone[1][3] = &FieldCard{Code: 303, Pos: PosFaceUpAttack}
	check(0) // The other monster could be the only legal target.
	st.MZone[1][3] = nil
	st.ApplyMessage(MsgNewTurn, []byte{1}, true)
	st.Phase = PhaseMain1
	check(0)
}

func TestBotPredictionAvoidsAmbiguousSummons(t *testing.T) {
	st := predictionDuel(CardMulcharmyFuwa, 84192580)
	st.ChainStack[0].DescText = "Special Summon 1 monster from your hand or Deck."
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Errorf("ambiguous text changed pass to %d", got)
	}
	st.ChainStack[0].DescText = ""
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(&CardIR{Code: 101, Effects: []CardEffectIR{{OpActions: []string{"SPECIAL_SUMMON_FROM_DECK", "SPECIAL_SUMMON_FROM_HAND"}}}})
	if got := reviewedChainIndex(st, -1); got != -1 {
		t.Errorf("ambiguous script changed pass to %d", got)
	}
}
