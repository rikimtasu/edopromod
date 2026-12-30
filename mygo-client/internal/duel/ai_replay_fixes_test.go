package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBotIdlePrefersHandStarterActivationOverNormalSummon(t *testing.T) {
	const mathmechCircular uint32 = 36521307
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			mathmechCircular: {ID: mathmechCircular, Name: "Mathmech Circular", ATK: 1500},
		},
	}
	st := NewDuelState(db, "Test", "Playmaker", "Opponent", 8000)
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 0, Index: 0, Code: mathmechCircular, Con: 0, Loc: LocHand, Seq: 0, Label: "Summon"},
			{Category: 5, Index: 0, Code: mathmechCircular, Con: 0, Loc: LocHand, Seq: 0, Label: "Activate"},
		},
		CanEP: true,
	}

	resp := computeBotResponse(st, 0)
	got := binary.LittleEndian.Uint32(resp)
	gotCat := got & 0xffff
	if gotCat != 5 {
		t.Fatalf("expected AI to Activate Mathmech Circular from hand (cat=5), got cat=%d (raw=0x%x)", gotCat, got)
	}
}

func TestBotIdleAvoidsStrictLink1Downgrade(t *testing.T) {
	const mathmechCircular uint32 = 36521307
	const linkDecoder uint32 = 30342076
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			mathmechCircular: {ID: mathmechCircular, Name: "Mathmech Circular", ATK: 1500},
			linkDecoder:      {ID: linkDecoder, Name: "Link Decoder", ATK: 300, DescEN: "If this card is sent to the GY as material for a Cyberse Link Monster with 2300 or more original ATK: You can Special Summon this card."},
		},
	}
	st := NewDuelState(db, "Test", "Playmaker", "Opponent", 8000)
	st.MZone[0][0] = &FieldCard{Code: mathmechCircular, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 1500}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 1, Index: 0, Code: linkDecoder, Con: 0, Loc: LocExtra, Seq: 0, Label: "SpSummon"},
		},
		CanEP: true,
	}

	resp := computeBotResponse(st, 0)
	got := binary.LittleEndian.Uint32(resp)
	if got != 7 {
		t.Fatalf("expected AI to skip downgrading 1500 ATK sole monster into 300 ATK Link Decoder and end turn (7), got 0x%x", got)
	}
}

func TestBotChainDoesNotWasteVeilerOrImpermOnNonFieldActivation(t *testing.T) {
	const effectVeiler uint32 = 97268402
	const imperm uint32 = 10045474
	const erebus uint32 = 22842126
	const zaborg uint32 = 6616912

	for _, handtrap := range []uint32{effectVeiler, imperm} {
		// Opponent activates Erebus in GY -> must NOT waste Veiler/Imperm.
		st := NewDuelState(nil, "Test", "Playmaker", "Opponent", 8000)
		st.TurnPlayer = 1
		st.Phase = PhaseMain1
		st.ChainStack = []ChainLink{
			{LinkNo: 1, Code: erebus, Con: 1, Loc: LocGrave, Seq: 0},
		}
		pr := Prompt{
			Kind:       PromptSelectChain,
			Player:     0,
			Cancelable: true,
			Cards: []CardChoice{
				{Index: 0, Code: handtrap, Con: 0, Loc: LocHand, Seq: 0},
			},
		}
		if idx := pickSmartChainIndex(st, pr); idx != -1 {
			t.Fatalf("expected handtrap %d to pass on GY activation, got index %d", handtrap, idx)
		}

		// Opponent activates Zaborg on field (LocMZone) -> SHOULD fire Veiler/Imperm.
		st.ChainStack = []ChainLink{
			{LinkNo: 1, Code: zaborg, Con: 1, Loc: LocMZone, Seq: 2},
		}
		st.MZone[1][2] = &FieldCard{Code: zaborg, Pos: PosFaceUpAttack}
		if idx := pickSmartChainIndex(st, pr); idx != 0 {
			t.Fatalf("expected handtrap %d to negate on-field monster activation, got index %d", handtrap, idx)
		}
		for _, replacement := range []*FieldCard{nil, {Code: erebus, Pos: PosFaceUpAttack}, {Code: zaborg, Pos: PosFaceDownDefense}} {
			st.MZone[1][2] = replacement
			if idx := pickSmartChainIndex(st, pr); idx != -1 {
				t.Fatalf("spent handtrap %d after the source left or became unavailable: %+v", handtrap, replacement)
			}
		}
	}
}

func TestBotBattleRefusesSuicideAttackAndSkipsUnprofitableBP(t *testing.T) {
	const linguriboh uint32 = 24842059
	const eidos uint32 = 59463312
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			linguriboh: {ID: linguriboh, Name: "Linguriboh", ATK: 300},
			eidos:      {ID: eidos, Name: "Eidos the Underworld Monarch", ATK: 2400},
		},
	}

	st := NewDuelState(db, "Test", "Playmaker", "Opponent", 2800)
	st.MZone[0][5] = &FieldCard{Code: linguriboh, Con: 0, Loc: LocMZone, Seq: 5, Pos: PosFaceUpAttack, ATK: 300}
	st.MZone[1][0] = &FieldCard{Code: eidos, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 2400}

	// Idle phase: should skip Battle Phase (return 7=End Phase) when only Linguriboh (300) faces Eidos (2400).
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanBP:  true,
		CanEP:  true,
	}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 7 {
		t.Fatalf("expected AI to skip unprofitable Battle Phase (7), got %d", got)
	}

	// Battle phase: must NOT attack with Linguriboh into Eidos; should move to M2 (2).
	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Code: linguriboh, Con: 0, Loc: LocMZone, Seq: 5, Label: "Attack"},
		},
		CanM2: true,
		CanEP: true,
	}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 2 {
		t.Fatalf("expected AI to refuse 300-into-2400 suicide attack and enter M2 (2), got %d", got)
	}

	// Empty opponent board: Linguriboh (300 ATK) SHOULD enter Battle Phase and attack directly.
	st.MZone[1][0] = nil
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanBP:  true,
		CanEP:  true,
	}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 6 {
		t.Fatalf("expected AI to enter Battle Phase (6) on empty opponent board, got %d", got)
	}

	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Code: linguriboh, Con: 0, Loc: LocMZone, Seq: 5, Label: "Attack"},
		},
		CanM2: true,
		CanEP: true,
	}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 1 {
		t.Fatalf("expected AI to attack directly on empty opponent board (1), got %d", got)
	}
}

func TestBotIdleKeepsHandtrapInHandOnEmptyBoard(t *testing.T) {
	const effectVeiler uint32 = 97268402
	const lightningStorm uint32 = 14532163
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			effectVeiler:   {ID: effectVeiler, Name: "Effect Veiler", ATK: 0},
			lightningStorm: {ID: lightningStorm, Name: "Lightning Storm", ATK: 0},
		},
	}

	// Empty board with only Effect Veiler to Normal Summon or Set -> keep it in hand and end turn (7).
	st := NewDuelState(db, "Test", "Player", "Opponent", 8000)
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 0, Index: 0, Code: effectVeiler, Con: 0, Loc: LocHand, Seq: 0, Label: "Summon"},
			{Category: 3, Index: 0, Code: effectVeiler, Con: 0, Loc: LocHand, Seq: 0, Label: "Set"},
		},
		CanEP: true,
	}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 7 {
		t.Fatalf("expected AI to keep Effect Veiler in hand on empty board (7), got 0x%x", got)
	}

	// Empty board with Effect Veiler + Lightning Storm -> activate Lightning Storm (cat=5) first.
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions,
		ActionOption{Category: 5, Index: 0, Code: lightningStorm, Con: 0, Loc: LocHand, Seq: 1, Label: "Activate"},
	)
	got := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if got&0xffff != 5 {
		t.Fatalf("expected AI to activate Lightning Storm (cat=5) before Normal Summon, got 0x%x", got)
	}
}

func TestBotSmartCardSelectionAndPositionAndNegateChain(t *testing.T) {
	const bossCode uint32 = 84815190     // Baronne de Fleur
	const fodderCode uint32 = 1000001    // Weak fodder
	const wallCode uint32 = 1000002      // 0 ATK / 2100 DEF wall
	const oppThreatCode uint32 = 1000003 // 3000 ATK opponent boss

	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			bossCode:      {ID: bossCode, Name: "Baronne de Fleur", Type: data.TypeMonster | data.TypeSynchro | data.TypeEffect, ATK: 3000, DEF: 2400, DescEN: "Once while face-up on the field, when a card or effect is activated (Quick Effect): You can negate the activation, and if you do, destroy that card."},
			fodderCode:    {ID: fodderCode, Name: "Weak Token", Type: data.TypeMonster, ATK: 500, DEF: 500},
			wallCode:      {ID: wallCode, Name: "Defensive Searcher", Type: data.TypeMonster | data.TypeEffect, ATK: 0, DEF: 2100},
			oppThreatCode: {ID: oppThreatCode, Name: "Opponent Boss", Type: data.TypeMonster | data.TypeFusion | data.TypeEffect, ATK: 3000, DEF: 2500},
		},
	}

	// 1. Destroy prompt (hint 502): must pick opponent's 3000 ATK boss (index 1) over own monster (index 0).
	st := NewDuelState(db, "Test", "P0", "P1", 8000)
	st.CompatMode = true
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 502,
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: bossCode, Con: 0, Loc: LocMZone, Seq: 0},
			{Index: 1, Code: oppThreatCode, Con: 1, Loc: LocMZone, Seq: 0},
		},
	}
	resp := computeBotResponse(st, 0)
	if len(resp) != 2 || resp[1] != 1 {
		t.Fatalf("destroy prompt should pick opponent boss (index 1), got %v", resp)
	}

	// 2. Tribute cost prompt (hint 500): must tribute weak fodder (index 1) instead of Baronne (index 0).
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectTribute,
		Player:     0,
		SelectHint: 500,
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: bossCode, Con: 0, Loc: LocMZone, Seq: 0},
			{Index: 1, Code: fodderCode, Con: 0, Loc: LocMZone, Seq: 1},
		},
	}
	resp = computeBotResponse(st, 0)
	if len(resp) != 2 || resp[1] != 1 {
		t.Fatalf("tribute prompt should sacrifice weak fodder (index 1), got %v", resp)
	}

	// 3. Position prompt for 0 ATK / 2100 DEF monster -> prefer Face-Up Defense.
	st.ActivePrompt = Prompt{
		Kind:    PromptSelectPosition,
		Player:  0,
		PosMask: uint8(PosFaceUpAttack | PosFaceUpDefense),
		Cards:   []CardChoice{{Code: wallCode}},
	}
	posResp := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if posResp != uint32(PosFaceUpDefense) {
		t.Fatalf("expected 0/2100 monster to summon in Face-Up Defense (%d), got %d", PosFaceUpDefense, posResp)
	}

	// 4. Chain prompt against opponent's chain link with Baronne on field -> fire Baronne negate!
	st.TurnPlayer = 1
	st.Phase = PhaseMain1
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: oppThreatCode, Con: 1, Loc: LocMZone, Seq: 0}}
	chainPr := Prompt{
		Kind:       PromptSelectChain,
		Player:     0,
		Cancelable: true,
		Cards: []CardChoice{
			{Index: 0, Code: bossCode, Con: 0, Loc: LocMZone, Seq: 0},
		},
	}
	if idx := pickSmartChainIndex(st, chainPr); idx != 0 {
		t.Fatalf("expected on-field Baronne negate to chain against opponent activation, got %d", idx)
	}
}
