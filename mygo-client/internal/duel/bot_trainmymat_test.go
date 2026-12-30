package duel

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestReviewBotIdleSetsDisruptiveTrapsAndSkipsRedundantHOPT(t *testing.T) {
	const (
		welcomeLabrynth    uint32 = 92714517
		bigWelcomeLabrynth uint32 = 58053438
		dominusImpulse     uint32 = 40366667
		widowAnchor        uint32 = 98338152
	)
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			welcomeLabrynth:    {ID: welcomeLabrynth, Name: "Welcome Labrynth", Type: data.TypeTrap},
			bigWelcomeLabrynth: {ID: bigWelcomeLabrynth, Name: "Big Welcome Labrynth", Type: data.TypeTrap},
			dominusImpulse:     {ID: dominusImpulse, Name: "Dominus Impulse", Type: data.TypeTrap},
			CardImpermanence:   {ID: CardImpermanence, Name: "Infinite Impermanence", Type: data.TypeTrap},
			widowAnchor:        {ID: widowAnchor, Name: "Sky Striker Mecha - Widow Anchor", Type: data.TypeSpell | data.TypeQuickPlay},
		},
	}
	st := NewDuelState(db, "", "", "", 8000)
	st.Turn = 1
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(ParseCardIRFromLua(bigWelcomeLabrynth, `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_SPECIAL_SUMMON+CATEGORY_TOHAND)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_FREE_CHAIN)
	e1:SetCountLimit(1,id)
	c:RegisterEffect(e1)
end`))
	st.IRCache.Put(ParseCardIRFromLua(welcomeLabrynth, `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_SPECIAL_SUMMON)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_FREE_CHAIN)
	e1:SetCountLimit(1,id)
	c:RegisterEffect(e1)
end`))
	st.IRCache.Put(ParseCardIRFromLua(dominusImpulse, `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_NEGATE)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_CHAINING)
	c:RegisterEffect(e1)
	local e2=Effect.CreateEffect(c)
	e2:SetType(EFFECT_TYPE_SINGLE)
	e2:SetCode(EFFECT_TRAP_ACT_IN_HAND)
	c:RegisterEffect(e2)
end`))
	st.IRCache.Put(ParseCardIRFromLua(widowAnchor, `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_DISABLE+CATEGORY_CONTROL)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_FREE_CHAIN)
	c:RegisterEffect(e1)
end`))

	// Big Welcome is already set on SZone[0][0]; Welcome, second Big Welcome, and Dominus Impulse are in hand.
	st.SZone[0][0] = &FieldCard{Code: bigWelcomeLabrynth, Loc: LocSZone, Pos: PosFaceDown}
	st.Hand[0] = []*FieldCard{
		{Code: bigWelcomeLabrynth},
		{Code: welcomeLabrynth},
		{Code: dominusImpulse},
	}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 4, Index: 0, Code: bigWelcomeLabrynth, Loc: LocHand},
			{Category: 4, Index: 1, Code: welcomeLabrynth, Loc: LocHand},
			{Category: 4, Index: 2, Code: dominusImpulse, Loc: LocHand},
		},
	}
	endTurn := binary.LittleEndian.AppendUint32(nil, 7)
	got := reviewBotIdle(st, endTurn)
	// Must set Welcome Labrynth (index 1), skipping duplicate HOPT Big Welcome (index 0) and hand-live Dominus Impulse (index 2).
	if want := uint32(1<<16 | 4); binary.LittleEndian.Uint32(got) != want {
		t.Fatalf("expected set Welcome Labrynth (0x%x), got 0x%x", want, binary.LittleEndian.Uint32(got))
	}

	// Once Welcome is also set, only duplicate Big Welcome + Dominus Impulse remain -> allow End Phase.
	st.SZone[0][1] = &FieldCard{Code: welcomeLabrynth, Loc: LocSZone, Pos: PosFaceDown}
	st.ActivePrompt.Actions = []ActionOption{
		{Category: 4, Index: 0, Code: bigWelcomeLabrynth, Loc: LocHand},
		{Category: 4, Index: 1, Code: dominusImpulse, Loc: LocHand},
	}
	if got = reviewBotIdle(st, endTurn); !bytes.Equal(got, endTurn) {
		t.Fatalf("expected End Phase preserved when only redundant HOPT/hand-live traps remain, got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// Quick-Play disruption (Widow Anchor) is Set when S/T slots are open, and Imperm is Set once we control cards.
	st.ActivePrompt.Actions = []ActionOption{
		{Category: 4, Index: 0, Code: widowAnchor, Loc: LocHand},
		{Category: 4, Index: 1, Code: CardImpermanence, Loc: LocHand},
	}
	got = reviewBotIdle(st, endTurn)
	if want := uint32(1<<16 | 4); binary.LittleEndian.Uint32(got) != want {
		t.Fatalf("expected Imperm set when controlling cards (0x%x), got 0x%x", want, binary.LittleEndian.Uint32(got))
	}
}

func TestReviewBotIdleRepositionAndZeroATKBattleGuards(t *testing.T) {
	const priestess uint32 = 36734924
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			priestess: {ID: priestess, Name: "Priestess with Eyes of Blue", Type: data.TypeMonster | data.TypeEffect | data.TypeTuner, ATK: 0, DEF: 0},
			cardZeus:  {ID: cardZeus, Name: "Divine Arsenal AA-ZEUS - Sky Thunder", Type: data.TypeMonster | data.TypeXyz, ATK: 3000, DEF: 3000},
			99001:     {ID: 99001, Name: "Lyrilusc Xyz", Type: data.TypeMonster | data.TypeXyz, ATK: 0, DEF: 0},
		},
	}
	st := NewDuelState(db, "", "", "", 8000)
	st.Turn = 3
	st.MZone[0][0] = &FieldCard{Code: priestess, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 0, DEF: 0}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanBP:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 2, Index: 0, Con: 0, Code: priestess, Loc: LocMZone, Seq: 0},
		},
	}

	// 1. Entering Battle Phase with only a 0-ATK non-Xyz/non-battle-effect monster redirects to Defense reposition!
	enterBP := binary.LittleEndian.AppendUint32(nil, 6)
	got := reviewBotIdle(st, enterBP)
	if want := uint32(0<<16 | 2); binary.LittleEndian.Uint32(got) != want {
		t.Fatalf("expected 0-ATK BP entry redirected to Defense reposition 0x%x, got 0x%x", want, binary.LittleEndian.Uint32(got))
	}

	// 2. Ending turn with 0-ATK face-up Attack monster also switches to Defense first.
	endTurn := binary.LittleEndian.AppendUint32(nil, 7)
	got = reviewBotIdle(st, endTurn)
	if want := uint32(0<<16 | 2); binary.LittleEndian.Uint32(got) != want {
		t.Fatalf("expected pre-EP 0-ATK monster switched to Defense 0x%x, got 0x%x", want, binary.LittleEndian.Uint32(got))
	}

	// 3. Battle Phase command review blocks a 0-ATK direct attack and exits to M2 so the monster isn't locked in Attack.
	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		CanM2:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Con: 0, Code: priestess, Loc: LocMZone, Seq: 0, Direct: true},
		},
	}
	var b botAttack
	directZero := binary.LittleEndian.AppendUint32(nil, 0<<16|1)
	if got = b.review(st, directZero, true); binary.LittleEndian.Uint32(got) != 2 {
		t.Fatalf("expected 0-ATK direct attack redirected to M2 (2), got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// 4. Conversely, a 0-ATK Xyz monster with Zeus in Extra Deck IS allowed to attack directly to enable Zeus!
	st.MZone[0][0] = &FieldCard{Code: 99001, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 0, DEF: 0}
	st.Extra[0] = []*FieldCard{{Code: cardZeus}}
	st.ActivePrompt.Actions[0].Code = 99001
	if got = b.review(st, directZero, true); !bytes.Equal(got, directZero) {
		t.Fatalf("expected 0-ATK Xyz with Zeus in Extra Deck to preserve direct attack, got 0x%x", binary.LittleEndian.Uint32(got))
	}
}

func TestReviewBotIdleTurn1HandtrapRetention(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			CardAshBlossom:   {ID: CardAshBlossom, Name: "Ash Blossom & Joyous Spring", Type: data.TypeMonster | data.TypeEffect | data.TypeTuner, ATK: 0, DEF: 1800},
			CardEffectVeiler: {ID: CardEffectVeiler, Name: "Effect Veiler", Type: data.TypeMonster | data.TypeEffect | data.TypeTuner, ATK: 0, DEF: 0},
			30118811:         {ID: 30118811, Name: "Maliss <P> Dormouse", Type: data.TypeMonster | data.TypeEffect, ATK: 300, DEF: 300},
		},
	}
	st := NewDuelState(db, "", "", "", 8000)
	st.Turn = 1
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 3, Index: 0, Code: CardAshBlossom, Loc: LocHand},
			{Category: 0, Index: 0, Code: CardEffectVeiler, Loc: LocHand},
			{Category: 0, Index: 1, Code: 30118811, Loc: LocHand},
		},
	}

	// Turn 1 Set Ash Blossom -> End Phase (preserve handtrap in hand).
	setAsh := binary.LittleEndian.AppendUint32(nil, 0<<16|3)
	if got := reviewBotIdle(st, setAsh); binary.LittleEndian.Uint32(got) != 7 {
		t.Fatalf("expected Turn-1 Set Ash Blossom blocked to End Phase (7), got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// Turn 1 Normal Summon Veiler with no Link-1 while Dormouse Normal Summon is available -> switch to Dormouse!
	nsVeiler := binary.LittleEndian.AppendUint32(nil, 0<<16|0)
	if got := reviewBotIdle(st, nsVeiler); binary.LittleEndian.Uint32(got) != (1<<16 | 0) {
		t.Fatalf("expected Turn-1 Normal Summon Veiler redirected to real starter (0x%x), got 0x%x", uint32(1<<16|0), binary.LittleEndian.Uint32(got))
	}
}

func TestGeneralizedLuaChainReviewAndDDCrowTarget(t *testing.T) {
	// Custom omni-negate boss not in any hardcoded passcode table, parsed purely via Lua CardIR.
	const customBoss uint32 = 955001
	st := priorityDuel("Once per turn: You can gain 500 LP.", customBoss, CardAshBlossom)
	st.DB.Cards[customBoss] = &data.Card{ID: customBoss, Name: "Custom Lua Omni-Negate", Type: data.TypeMonster | data.TypeEffect}
	st.ActivePrompt.Cards[0].Loc = LocMZone
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(ParseCardIRFromLua(customBoss, sampleSelfNegateLua))

	first := binary.LittleEndian.AppendUint32(nil, 0)
	pass := binary.LittleEndian.AppendUint32(nil, ^uint32(0))
	if got := reviewBotChain(st, first); !bytes.Equal(got, pass) {
		t.Fatalf("expected generalized Lua omni-negate saved on minor 500 LP gain, got 0x%x", binary.LittleEndian.Uint32(got))
	}

	st.ChainStack[0].DescText = "Special Summon 1 monster from your Deck."
	if got := reviewBotChain(st, first); binary.LittleEndian.Uint32(got) != 1 {
		t.Fatalf("expected generalized Lua omni-negate upgraded to Ash Blossom (index 1), got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// D.D. Crow single-target GY review: redirect away from own GY onto opponent's chaining GY monster.
	gyDuel := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		777:        {ID: 777, Type: data.TypeMonster},
		888:        {ID: 888, Type: data.TypeMonster},
		cardDDCrow: {ID: cardDDCrow, Type: data.TypeMonster},
	}}, "", "", "", 8000)
	gyDuel.Grave[0] = []*FieldCard{{Code: 888, Loc: LocGrave}}
	gyDuel.Grave[1] = []*FieldCard{{Code: 777, Loc: LocGrave}}
	gyDuel.ChainStack = []ChainLink{
		{Con: 1, Code: 777, Loc: LocGrave},
		{Con: 0, Code: cardDDCrow, Loc: LocHand},
	}
	gyDuel.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		Min:        1,
		Max:        1,
		SelectHint: 503,
		Cards: []CardChoice{
			{Index: 0, Con: 0, Loc: LocGrave, Code: 888},
			{Index: 1, Con: 1, Loc: LocGrave, Code: 777},
		},
	}
	pickSelf := encodeCardSelection([]int{0}, false)
	pickOpp := encodeCardSelection([]int{1}, false)
	if got := reviewBotInterruptTarget(gyDuel, pickSelf); !bytes.Equal(got, pickOpp) {
		t.Fatalf("expected D.D. Crow redirected to opponent's chaining GY monster, got %x", got)
	}

	// Self-Ash, double-Mulcharmy deck-out guard, and MST-does-not-negate guard.
	selfSearch := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		63288573:       {ID: 63288573, Name: "Sky Striker Ace - Kagari", Type: data.TypeMonster | data.TypeLink},
		CardAshBlossom: {ID: CardAshBlossom, Name: "Ash Blossom", Type: data.TypeMonster},
		42141493:       {ID: 42141493, Name: "Mulcharmy Fuwalos", Type: data.TypeMonster},
		32807846:       {ID: 32807846, Name: "Reinforcement of the Army", Type: data.TypeSpell},
		5318639:        {ID: 5318639, Name: "Mystical Space Typhoon", Type: data.TypeSpell | data.TypeQuickPlay},
	}}, "", "", "", 8000)
	selfSearch.TurnPlayer = 0
	selfSearch.ChainStack = []ChainLink{{Con: 0, Code: 63288573, Loc: LocMZone}}
	selfSearch.ActivePrompt = Prompt{
		Kind:       PromptSelectChain,
		Player:     0,
		Cancelable: true,
		Cards:      []CardChoice{{Index: 0, Code: CardAshBlossom, Loc: LocHand}},
	}
	if got := reviewBotChain(selfSearch, first); !bytes.Equal(got, pass) {
		t.Fatalf("expected self-Ash on own Kagari blocked to pass, got %x", got)
	}

	// Double Mulcharmy Fuwalos on same chain -> blocked!
	selfSearch.TurnPlayer = 1
	selfSearch.DeckCount[0] = 30
	selfSearch.ChainStack = []ChainLink{
		{Con: 1, Code: 32807846, Loc: LocSZone},
		{Con: 0, Code: 42141493, Loc: LocHand},
	}
	selfSearch.ActivePrompt.Cards = []CardChoice{{Index: 0, Code: 42141493, Loc: LocHand}}
	if got := reviewBotChain(selfSearch, first); !bytes.Equal(got, pass) {
		t.Fatalf("expected duplicate Mulcharmy Fuwalos on same chain blocked to pass, got %x", got)
	}
	// Low deck count (<= 12) Mulcharmy -> blocked to prevent self-deck-out!
	selfSearch.ChainStack = []ChainLink{{Con: 1, Code: 32807846, Loc: LocSZone}}
	selfSearch.DeckCount[0] = 10
	if got := reviewBotChain(selfSearch, first); !bytes.Equal(got, pass) {
		t.Fatalf("expected low-deck Mulcharmy blocked to prevent deck-out, got %x", got)
	}

	// MST chained to sole opponent Normal Spell (ROTA) -> blocked!
	selfSearch.SZone[1][2] = &FieldCard{Code: 32807846, Loc: LocSZone, Pos: PosFaceUp}
	selfSearch.ChainStack = []ChainLink{{Con: 1, Code: 32807846, Loc: LocSZone, Seq: 2}}
	selfSearch.ActivePrompt.Cards = []CardChoice{{Index: 0, Code: 5318639, Loc: LocSZone}}
	if got := reviewBotChain(selfSearch, first); !bytes.Equal(got, pass) {
		t.Fatalf("expected MST against sole resolving Normal Spell blocked to pass, got %x", got)
	}
}

func TestComboBookDualDialectAndFloodgateStrandedHandtrapEval(t *testing.T) {
	// 1. EDOPro 64-bit <-> Classic YGOPro 32-bit idle:5 action key conversion.
	const edoKey = "idle:5:25661743:2:0:26908287827968"
	const ygoKey = "idle:5:25661743:2:0:410587888"
	if got := ConvertIdleKeyDialect(edoKey, true); got != ygoKey {
		t.Fatalf("EDOPro -> YGOPro = %q, want %q", got, ygoKey)
	}
	if got := ConvertIdleKeyDialect(ygoKey, false); got != edoKey {
		t.Fatalf("YGOPro -> EDOPro = %q, want %q", got, edoKey)
	}
	// System string IDs (< 65536, e.g. 1160 Pendulum Scale) must stay untouched in both directions.
	const pendKey = "idle:5:28406301:2:0:1160"
	if ConvertIdleKeyDialect(pendKey, true) != pendKey || ConvertIdleKeyDialect(pendKey, false) != pendKey {
		t.Fatalf("system string descriptor mutated: %q / %q", ConvertIdleKeyDialect(pendKey, true), ConvertIdleKeyDialect(pendKey, false))
	}

	merged := MergeEdopbotComboBooks(nil, &EdopbotComboBook{
		Version:     1,
		DeckName:    "Test",
		HandsSample: 10,
		Lines: []EdopbotComboLine{
			{RequiredCards: []uint32{25661743, 99999999}, Actions: []string{edoKey, "idle:1:44508094:64:0:0"}, EndboardScore: 40.5, Hits: 2},
			{RequiredCards: []uint32{12345}, Actions: []string{"idle:4:12345:2:0:0"}, EndboardScore: 3.0, Hits: 1},
		},
	}, 0)
	if len(merged.Lines) != 2 {
		t.Fatalf("expected 2 dual-dialect lines (with 1-step filler filtered), got %d: %+v", len(merged.Lines), merged.Lines)
	}
	if len(merged.Lines[0].RequiredCards) != 1 || merged.Lines[0].RequiredCards[0] != 25661743 {
		t.Fatalf("expected unplayed brick pruned from RequiredCards, got %v", merged.Lines[0].RequiredCards)
	}

	// 2. Floodgate (verrou) bonus and Turn-1 stranded-handtrap (_handtraps_perdues) penalty in comboValue.
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			CardAshBlossom: {ID: CardAshBlossom, Type: data.TypeMonster | data.TypeEffect, ATK: 0, DEF: 1800},
			960001:         {ID: 960001, Type: data.TypeMonster | data.TypeEffect, ATK: 1800, DEF: 1000},
		},
	}
	st := NewDuelState(db, "", "", "", 8000)
	st.Turn = 1
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(ParseCardIRFromLua(960001, `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetType(EFFECT_TYPE_FIELD)
	e1:SetRange(LOCATION_MZONE)
	e1:SetCode(EFFECT_CANNOT_ACTIVATE)
	e1:SetTargetRange(0,1)
	c:RegisterEffect(e1)
end`))
	// Ash in hand vs Ash stranded on Turn-1 MZone: keeping Ash in hand must score higher!
	st.Hand[0] = []*FieldCard{{Code: CardAshBlossom}}
	inHandScore := comboValue(st, ComboOptions{}).Score
	st.Hand[0] = nil
	st.MZone[0][0] = &FieldCard{Code: CardAshBlossom, Loc: LocMZone, Pos: PosFaceUpAttack, ATK: 0, DEF: 1800}
	onFieldScore := comboValue(st, ComboOptions{}).Score
	if onFieldScore >= inHandScore {
		t.Fatalf("Turn-1 stranded handtrap on MZone (%d) should score below keeping it in hand (%d)", onFieldScore, inHandScore)
	}

	// One-sided floodgate monster adds verrou bonus (+24).
	st.MZone[0][0] = &FieldCard{Code: 960001, Loc: LocMZone, Pos: PosFaceUpAttack, ATK: 1800, DEF: 1000}
	if fgScore := comboValue(st, ComboOptions{}).Score; fgScore < 30 {
		t.Fatalf("expected floodgate monster verrou bonus (>=30), got %d", fgScore)
	}
}

func TestWilsonInterval95(t *testing.T) {
	low, high := WilsonInterval95(18, 24)
	if math.Abs(low-55.1) > 1.0 || math.Abs(high-88.0) > 1.0 {
		t.Fatalf("unexpected Wilson 95%% CI for 18/24: [%.2f, %.2f]", low, high)
	}
	if l0, h0 := WilsonInterval95(0, 0); l0 != 0 || h0 != 0 {
		t.Fatalf("expected [0, 0] for empty sample, got [%.2f, %.2f]", l0, h0)
	}
}
