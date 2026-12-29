package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func makeTestDB() *data.CardDB {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			89631139: {
				ID:        89631139,
				Name:      "Blue-Eyes White Dragon",
				Type:      data.TypeMonster | data.TypeNormal,
				ATK:       3000,
				DEF:       2500,
				LevelRaw:  8,
				Race:      0x2000, // Dragon
				Attribute: data.AttrLight,
				Setcode:   0x00dd,
				Strings:   []string{"Destruction effect", "Special Summon effect"},
			},
			14558127: {
				ID:        14558127,
				Name:      "Ash Blossom & Joyous Spring",
				Type:      data.TypeMonster | data.TypeEffect | data.TypeTuner,
				ATK:       0,
				DEF:       1800,
				LevelRaw:  3,
				Race:      0x10, // Zombie
				Attribute: data.AttrFire,
			},
			73915052: {
				ID:   73915052,
				Name: "Sheep Token",
				Type: data.TypeMonster | data.TypeToken,
			},
		},
		SystemStrs: map[int]string{
			500: "Select a card to destroy",
			550: "Select the effect to activate",
		},
	}
	for _, c := range db.Cards {
		if c.Type&data.TypeToken == 0 {
			db.Sorted = append(db.Sorted, c)
		}
	}
	return db
}

func TestMsgUpdateDataAndCard(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)
	st.MZone[0][0] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 3000, DEF: 2500, Level: 8}

	// Build native EDOPro TLV payload for MsgUpdateCard: update ATK to 4500 and Level to 10
	var payload []byte
	payload = append(payload, 0, byte(LocMZone), 0) // player=0, loc=MZone, seq=0
	appendTLV := func(tag uint32, val uint32) {
		var hdr [2]byte
		binary.LittleEndian.PutUint16(hdr[:], 8)
		payload = append(payload, hdr[:]...)
		var kv [8]byte
		binary.LittleEndian.PutUint32(kv[0:4], tag)
		binary.LittleEndian.PutUint32(kv[4:8], val)
		payload = append(payload, kv[:]...)
	}
	appendTLV(0x100, 4500) // QUERY_ATTACK
	appendTLV(0x10, 10)    // QUERY_LEVEL
	// QUERY_END
	payload = append(payload, 4, 0, 0x00, 0x00, 0x00, 0x80)

	st.ApplyMessage(MsgUpdateCard, payload, false)
	if st.MZone[0][0].ATK != 4500 || st.MZone[0][0].Level != 10 {
		t.Fatalf("expected ATK=4500 Level=10 after native MsgUpdateCard, got ATK=%d Level=%d", st.MZone[0][0].ATK, st.MZone[0][0].Level)
	}

	// Build SrvPro compat MsgUpdateCard: update ATK to 1500
	var cbuf []byte
	cbuf = append(cbuf, 0, byte(LocMZone), 0)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 12)    // blockLen
	binary.LittleEndian.PutUint32(hdr[4:8], 0x100) // QUERY_ATTACK
	binary.LittleEndian.PutUint32(hdr[8:12], 1500)
	cbuf = append(cbuf, hdr[:]...)

	st.ApplyMessage(MsgUpdateCard, cbuf, true)
	if st.MZone[0][0].ATK != 1500 {
		t.Fatalf("expected ATK=1500 after compat MsgUpdateCard, got %d", st.MZone[0][0].ATK)
	}
}

func TestMsgMoveOverlayAttachDetach(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)
	st.MZone[0][2] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 2, Pos: PosFaceUpAttack}
	st.Hand[0] = []*FieldCard{{Code: 14558127, Con: 0, Loc: LocHand, Seq: 0, Pos: PosFaceUpAttack}}

	// Attach Ash Blossom from Hand[0][0] as Xyz Overlay onto MZone[0][2] (compat wire)
	var attach []byte
	var code [4]byte
	binary.LittleEndian.PutUint32(code[:], 14558127)
	attach = append(attach, code[:]...)
	attach = append(attach, 0, byte(LocHand), 0, byte(PosFaceUpAttack))
	attach = append(attach, 0, byte(LocMZone|LocOverlay), 2, 0)
	attach = append(attach, 0, 0, 0, 0) // reason

	st.ApplyMessage(MsgMove, attach, true)
	if len(st.Hand[0]) != 0 {
		t.Fatalf("expected hand empty after attaching overlay, got %d", len(st.Hand[0]))
	}
	if len(st.MZone[0][2].Overlays) != 1 || st.MZone[0][2].Overlays[0] != 14558127 {
		t.Fatalf("expected 1 overlay (14558127), got %v", st.MZone[0][2].Overlays)
	}

	// Detach overlay to GY
	var detach []byte
	detach = append(detach, code[:]...)
	detach = append(detach, 0, byte(LocMZone|LocOverlay), 2, 0)
	detach = append(detach, 0, byte(LocGrave), 0, byte(PosFaceUpAttack))
	detach = append(detach, 0, 0, 0, 0)

	st.ApplyMessage(MsgMove, detach, true)
	if len(st.MZone[0][2].Overlays) != 0 {
		t.Fatalf("expected 0 overlays after detach, got %v", st.MZone[0][2].Overlays)
	}
	if len(st.Grave[0]) != 1 || st.Grave[0][0].Code != 14558127 {
		t.Fatalf("expected detached card in GY, got %v", st.Grave[0])
	}
}

func TestMsgHintAndDescResolutionAndRetry(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)

	// Send HINT_SELECTMSG = 500 ("Select a card to destroy")
	var hint [6]byte
	hint[0] = 3 // HINT_SELECTMSG
	hint[1] = 0
	binary.LittleEndian.PutUint32(hint[2:6], 500)
	st.ApplyMessage(MsgHint, hint[:], true)

	// Send MsgSelectOption with Blue-Eyes str1 (89631139<<4 | 0) and str2 (89631139<<4 | 1)
	var opt []byte
	opt = append(opt, 0, 2)
	var d0, d1 [4]byte
	binary.LittleEndian.PutUint32(d0[:], 89631139<<4)
	binary.LittleEndian.PutUint32(d1[:], (89631139<<4)|1)
	opt = append(opt, d0[:]...)
	opt = append(opt, d1[:]...)

	needs, _ := st.ApplyMessage(MsgSelectOption, opt, true)
	if !needs {
		t.Fatalf("expected MsgSelectOption to request response")
	}
	if st.ActivePrompt.Title != "Select a card to destroy" {
		t.Fatalf("expected HINT_SELECTMSG title, got %q", st.ActivePrompt.Title)
	}
	if len(st.ActivePrompt.OptionLabels) != 2 || st.ActivePrompt.OptionLabels[0] != "Destruction effect" || st.ActivePrompt.OptionLabels[1] != "Special Summon effect" {
		t.Fatalf("unexpected resolved option labels: %v", st.ActivePrompt.OptionLabels)
	}

	// Simulate SendBytes clearing ActivePrompt and server sending MsgRetry
	st.LastPrompt = st.ActivePrompt
	st.ActivePrompt = Prompt{Kind: PromptNone}
	needs, _ = st.ApplyMessage(MsgRetry, nil, true)
	if !needs || st.ActivePrompt.Kind != PromptSelectOption {
		t.Fatalf("expected MsgRetry to restore LastPrompt")
	}
}

func TestSelectSumDualValueAndAnnounceFilter(t *testing.T) {
	db := makeTestDB()
	// Dual-value material: Value=2, Value2=1; TargetSum=4 (exact)
	pr := Prompt{
		Kind:      PromptSelectSum,
		TargetSum: 4,
		SumMode:   0,
		Min:       1,
		Max:       3,
		Cards: []CardChoice{
			{Index: 0, Value: 3, Selected: true},             // must-select Lv3
			{Index: 1, Value: 2, Value2: 1, Selected: false}, // Link-2 (counts as 2 or 1)
		},
	}
	if !IsValidSumSelection(pr, map[int]bool{0: true, 1: true}) {
		t.Fatalf("expected 3 + 1 (via Value2) == 4 to be valid")
	}
	if IsValidSumSelection(pr, map[int]bool{0: true}) {
		t.Fatalf("expected 3 alone != 4 to be invalid")
	}

	// Announce opcode filter: must be LIGHT Dragon (AttrLight & Race Dragon)
	opcodes := []uint64{
		uint64(data.AttrLight), opcodeIsAttribute,
		0x2000, opcodeIsRace,
		opcodeAnd,
	}
	if !MatchesAnnounceFilter(db.Cards[89631139], opcodes) {
		t.Fatalf("expected Blue-Eyes White Dragon to match LIGHT Dragon filter")
	}
	if MatchesAnnounceFilter(db.Cards[14558127], opcodes) {
		t.Fatalf("expected Ash Blossom NOT to match LIGHT Dragon filter")
	}
	if MatchesAnnounceFilter(db.Cards[73915052], nil) {
		t.Fatalf("expected Token card never to be declarable")
	}
}

func TestMsgSelectUnselectNativeAndCompatEncoding(t *testing.T) {
	nat := encodeUnselectResponse(3, false, false)
	if len(nat) != 8 || binary.LittleEndian.Uint32(nat[0:4]) != 1 || binary.LittleEndian.Uint32(nat[4:8]) != 3 {
		t.Fatalf("native unselect response mismatch: got %x", nat)
	}
	cmp := encodeUnselectResponse(3, false, true)
	if len(cmp) != 2 || cmp[0] != 1 || cmp[1] != 3 {
		t.Fatalf("compat unselect response mismatch: got %x", cmp)
	}
	fin := encodeUnselectResponse(0, true, false)
	if len(fin) != 4 || int32(binary.LittleEndian.Uint32(fin)) != -1 {
		t.Fatalf("finish unselect response mismatch: got %x", fin)
	}
}

func TestMsgSortCardNativeDecodeAndInversePermutation(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)

	// Build native MSG_SORT_CARD with 3 cards: [code:u32][con:u8][loc:u32][seq:u32]
	var payload []byte
	payload = append(payload, 0) // player 0
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], 3)
	payload = append(payload, u32[:]...)
	codes := []uint32{89631139, 14558127, 73915052}
	for i, code := range codes {
		binary.LittleEndian.PutUint32(u32[:], code)
		payload = append(payload, u32[:]...)
		payload = append(payload, 0) // con
		binary.LittleEndian.PutUint32(u32[:], LocDeck)
		payload = append(payload, u32[:]...)
		binary.LittleEndian.PutUint32(u32[:], uint32(i))
		payload = append(payload, u32[:]...)
	}

	needs, _ := st.ApplyMessage(MsgSortCard, payload, false)
	if !needs || st.ActivePrompt.Kind != PromptSortCard {
		t.Fatalf("expected PromptSortCard, got needs=%v kind=%v", needs, st.ActivePrompt.Kind)
	}
	if len(st.ActivePrompt.Cards) != 3 {
		t.Fatalf("expected 3 cards, got %d", len(st.ActivePrompt.Cards))
	}
	for i, want := range codes {
		if st.ActivePrompt.Cards[i].Code != want || st.ActivePrompt.Cards[i].Loc != LocDeck || st.ActivePrompt.Cards[i].Seq != i {
			t.Fatalf("card %d decoded wrong: %+v (want code=%d)", i, st.ActivePrompt.Cards[i], want)
		}
	}

	// Pick order: #1 = card 2, #2 = card 0, #3 = card 1 -> ocgcore expects resp[cardIdx] = rank => [1, 2, 0]
	resp := encodeSortResponse([]int{2, 0, 1}, false)
	if len(resp) != 3 || resp[0] != 1 || resp[1] != 2 || resp[2] != 0 {
		t.Fatalf("expected inverse permutation [1 2 0], got %v", resp)
	}
	autoResp := encodeSortResponse(nil, true)
	if len(autoResp) != 4 || int32(binary.LittleEndian.Uint32(autoResp)) != -1 {
		t.Fatalf("expected auto-sort -1, got %x", autoResp)
	}
}

func TestMsgSelectSumMustSelectAndRitualMinimality(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)

	// Build native MSG_SELECT_SUM: player=0, mode=0 (exact), target=11, min=1, max=2, must=1 (Lv3), opt=2 (Lv8, Lv4)
	var p []byte
	appendU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		p = append(p, b[:]...)
	}
	appendLoc := func(con, loc uint8, seq, pos uint32) {
		p = append(p, con, loc)
		appendU32(seq)
		appendU32(pos)
	}
	p = append(p, 0, 0) // player=0, mode=0
	appendU32(11)       // target
	appendU32(1)        // min
	appendU32(2)        // max
	appendU32(1)        // mustCnt
	appendU32(14558127) // Ash (Lv3 must-select)
	appendLoc(0, uint8(LocMZone), 0, PosFaceUpAttack)
	appendU32(3)
	appendU32(2)        // optCnt
	appendU32(89631139) // Blue-Eyes (Lv8, opt idx 0)
	appendLoc(0, uint8(LocMZone), 1, PosFaceUpAttack)
	appendU32(8)
	appendU32(73915052) // Token (Lv4, opt idx 1)
	appendLoc(0, uint8(LocMZone), 2, PosFaceUpAttack)
	appendU32(4)

	needs, _ := st.ApplyMessage(MsgSelectSum, p, false)
	if !needs || st.ActivePrompt.Kind != PromptSelectSum {
		t.Fatalf("expected PromptSelectSum")
	}
	if st.ActivePrompt.MustCount != 1 || len(st.ActivePrompt.Cards) != 3 {
		t.Fatalf("unexpected mustCount/cards: must=%d cards=%+v", st.ActivePrompt.MustCount, st.ActivePrompt.Cards)
	}
	if !st.ActivePrompt.Cards[0].Selected || st.ActivePrompt.Cards[0].Index >= 0 {
		t.Fatalf("expected must-select card to have negative index and Selected=true, got %+v", st.ActivePrompt.Cards[0])
	}
	if st.ActivePrompt.Cards[1].Index != 0 || st.ActivePrompt.Cards[2].Index != 1 {
		t.Fatalf("expected optional cards indexed 0..1, got %d and %d", st.ActivePrompt.Cards[1].Index, st.ActivePrompt.Cards[2].Index)
	}

	// Bot solver must return optional index [0] (Blue-Eyes Lv8 + must Ash Lv3 = 11)
	botOpt := solveBotSelectSum(st.ActivePrompt)
	if len(botOpt) != 1 || botOpt[0] != 0 {
		t.Fatalf("expected bot opt selection [0], got %v", botOpt)
	}
	nat := encodeSumResponse(st.ActivePrompt.MustCount, botOpt, false)
	if len(nat) != 12 || binary.LittleEndian.Uint32(nat[0:4]) != 0 || binary.LittleEndian.Uint32(nat[4:8]) != 1 || binary.LittleEndian.Uint32(nat[8:12]) != 0 {
		t.Fatalf("unexpected native sum response: %x", nat)
	}
	cmp := encodeSumResponse(st.ActivePrompt.MustCount, botOpt, true)
	if len(cmp) != 3 || cmp[0] != 2 || cmp[1] != 0 || cmp[2] != 0 {
		t.Fatalf("unexpected compat sum response: %x", cmp)
	}

	// Ritual Summon (SumMode=1, wire Max=1 because ocgcore sets max=min when max==0):
	// Lv4 + Lv4 = 8 must be VALID; Lv8 + Lv4 = 12 must be INVALID (over-tribute!).
	ritual := Prompt{
		Kind:      PromptSelectSum,
		SumMode:   1,
		TargetSum: 8,
		Min:       1,
		Max:       1,
		Cards: []CardChoice{
			{Index: 0, Value: 4},
			{Index: 1, Value: 4},
			{Index: 2, Value: 8},
		},
	}
	if !IsValidSumSelection(ritual, map[int]bool{0: true, 1: true}) {
		t.Fatalf("expected Lv4 + Lv4 == 8 Ritual tribute to be valid even with wire Max=1")
	}
	if IsValidSumSelection(ritual, map[int]bool{0: true, 2: true}) {
		t.Fatalf("expected Lv8 + Lv4 == 12 over-tribute to be rejected under SumMode=1 minimality")
	}
	if !IsValidSumSelection(ritual, map[int]bool{2: true}) {
		t.Fatalf("expected single Lv8 Ritual tribute to be valid")
	}
}

func TestMsgSelectPlaceMultiZoneAndBotResponse(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)
	// Allow MZone 0 and MZone 2 on player 0 (bits 0 and 2 -> PlaceMask = 0x5, wire flag = ^0x5)
	var p [6]byte
	p[0] = 0 // player 0
	p[1] = 2 // pick 2 zones
	binary.LittleEndian.PutUint32(p[2:6], ^uint32(0x5))

	needs, _ := st.ApplyMessage(MsgSelectDisfield, p[:], false)
	if !needs || st.ActivePrompt.Min != 2 {
		t.Fatalf("expected PromptSelectPlace with Min=2, got %+v", st.ActivePrompt)
	}
	botResp := computeBotResponse(st, 0)
	if len(botResp) != 6 {
		t.Fatalf("expected 6-byte multi-zone response, got %d bytes: %x", len(botResp), botResp)
	}
	if botResp[1] != uint8(LocMZone) || botResp[2] != 0 || botResp[4] != uint8(LocMZone) || botResp[5] != 2 {
		t.Fatalf("unexpected bot multi-zone picks: %v", botResp)
	}
}

func TestBotDistinguishesDisablingZonesFromPlacingCards(t *testing.T) {
	for local := range 2 {
		for player := range 2 {
			st := NewDuelState(nil, "Test", "You", "Opp", 8000)
			st.LocalPlayer = local
			// The mask is relative to the player being prompted: their own
			// center column or the opposing player's leftmost column.
			p := []byte{byte(player), 1, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(p[2:], ^uint32(1<<2|1<<16))
			for _, tc := range []struct{ msg, owner, seq byte }{
				{MsgSelectDisfield, byte(1 - player), 0},
				{MsgSelectPlace, byte(player), 2},
			} {
				st.ApplyMessage(tc.msg, p, false)
				got := computeBotResponse(st, 0)
				if len(got) != 3 || got[0] != tc.owner || got[1] != byte(LocMZone) || got[2] != tc.seq {
					t.Errorf("local=%d player=%d message=%d: got %v, want player %d monster zone %d", local, player, tc.msg, got, tc.owner, tc.seq)
				}
			}
		}
	}
}

func TestMsgSelectTributeDoubleValueAndMissingMessages(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)
	st.MZone[0][0] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 3000, DEF: 2500}
	st.MZone[1][0] = &FieldCard{Code: 14558127, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 0, DEF: 1800}

	// Test MSG_SELECT_TRIBUTE with relParam = 2 (Kaiser Sea Horse style)
	var trib []byte
	trib = append(trib, 0, 1) // player=0, cancelable=1
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], 2) // min=2
	trib = append(trib, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 2) // max=2
	trib = append(trib, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 1) // count=1
	trib = append(trib, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 89631139)
	trib = append(trib, u32[:]...)
	trib = append(trib, 0, uint8(LocMZone))
	binary.LittleEndian.PutUint32(u32[:], 0) // seq=0
	trib = append(trib, u32[:]...)
	trib = append(trib, 2) // release value = 2

	st.ApplyMessage(MsgSelectTribute, trib, false)
	if len(st.ActivePrompt.Cards) != 1 || st.ActivePrompt.Cards[0].Value != 2 {
		t.Fatalf("expected double-tribute Value=2, got %+v", st.ActivePrompt.Cards)
	}

	// Test MSG_BECOME_TARGET highlights MZone[0][0] and MSG_CHAIN_END clears it
	var tgt []byte
	binary.LittleEndian.PutUint32(u32[:], 1)
	tgt = append(tgt, u32[:]...)
	tgt = append(tgt, 0, uint8(LocMZone))
	binary.LittleEndian.PutUint32(u32[:], 0)
	tgt = append(tgt, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], PosFaceUpAttack)
	tgt = append(tgt, u32[:]...)

	st.ApplyMessage(MsgBecomeTarget, tgt, false)
	if !st.IsCardTargeted(0, LocMZone, 0) {
		t.Fatalf("expected MZone[0][0] to be marked targeted")
	}
	st.ApplyMessage(MsgChainEnd, nil, false)
	if st.IsCardTargeted(0, LocMZone, 0) {
		t.Fatalf("expected MsgChainEnd to clear targeted highlights")
	}

	// Test MSG_BATTLE updates live ATK/DEF
	var bat []byte
	appendLoc := func(con, loc uint8, seq, pos uint32) {
		bat = append(bat, con, loc)
		binary.LittleEndian.PutUint32(u32[:], seq)
		bat = append(bat, u32[:]...)
		binary.LittleEndian.PutUint32(u32[:], pos)
		bat = append(bat, u32[:]...)
	}
	appendLoc(0, uint8(LocMZone), 0, PosFaceUpAttack)
	binary.LittleEndian.PutUint32(u32[:], 4200)
	bat = append(bat, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 2500)
	bat = append(bat, u32[:]...)
	bat = append(bat, 0)
	appendLoc(1, uint8(LocMZone), 0, PosFaceUpAttack)
	binary.LittleEndian.PutUint32(u32[:], 500)
	bat = append(bat, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 1800)
	bat = append(bat, u32[:]...)
	bat = append(bat, 0)

	var hit VisualEvent
	st.OnVisual = func(ev VisualEvent) { hit = ev }
	st.ApplyMessage(MsgBattle, bat, false)
	if hit.Kind != VisualBattle || hit.FromCon != 0 || hit.ToCon != 1 || hit.ToLoc != LocMZone || hit.ATK != 4200 {
		t.Fatalf("battle effect did not use the resolved combat stats: %+v", hit)
	}
	if st.MZone[0][0].ATK != 4200 || st.MZone[1][0].ATK != 500 {
		t.Fatalf("expected MsgBattle to update live stats to 4200 and 500, got %d and %d", st.MZone[0][0].ATK, st.MZone[1][0].ATK)
	}

	// Test GY Seq re-indexing after removing seq 0
	st.Grave[0] = []*FieldCard{
		{Code: 89631139, Con: 0, Loc: LocGrave, Seq: 0},
		{Code: 14558127, Con: 0, Loc: LocGrave, Seq: 1},
	}
	st.removeFrom(0, LocGrave, 0)
	if len(st.Grave[0]) != 1 || st.Grave[0][0].Seq != 0 {
		t.Fatalf("expected remaining GY card Seq to re-index to 0, got %+v", st.Grave[0])
	}
}

func TestBattleLogCapturesOnlyVisibleTargets(t *testing.T) {
	st := NewDuelState(makeTestDB(), "", "You", "Opp", 8000)
	st.MZone[0][0] = &FieldCard{Code: 89631139, Loc: LocMZone, Pos: PosFaceUpAttack}
	def := &FieldCard{Code: 14558127, Con: 1, Loc: LocMZone, Seq: 2, Pos: PosFaceDownDefense}
	st.MZone[1][2] = def
	attack := []byte{0, byte(LocMZone), 0, byte(PosFaceUpAttack), 1, byte(LocMZone), 2, byte(PosFaceDownDefense)}
	st.ApplyMessage(MsgAttack, attack, true)
	hidden := st.LogEntries[len(st.LogEntries)-1]
	def.Pos = PosFaceUpDefense
	attack[7] = byte(def.Pos)
	st.ApplyMessage(MsgAttack, attack, true)
	visible := st.LogEntries[len(st.LogEntries)-1]
	def.Code = 0
	if hidden.Target == nil || hidden.Target.Code != 0 || hidden.Target.Name != "face-down monster" || hidden.Text != "Blue-Eyes White Dragon attacks face-down monster!" {
		t.Fatalf("hidden target leaked: %+v", hidden)
	}
	if visible.Target == nil || visible.Target.Code != 14558127 || visible.Target.Player != 1 || visible.CardCode != 89631139 {
		t.Fatalf("wrong card link: %+v", visible)
	}
	st.ApplyMessage(MsgAttack, append(attack[:4:4], 0, 0, 0, 0), true)
	if st.LogEntries[len(st.LogEntries)-1].Target != nil {
		t.Fatal("direct attack retained previous target")
	}
}

func TestAttackDeclarationNegationAndDirectBattle(t *testing.T) {
	st := NewDuelState(makeTestDB(), "", "You", "Opp", 8000)
	var events []VisualEvent
	st.OnVisual = func(ev VisualEvent) { events = append(events, ev) }
	for _, con := range []byte{0, 1} {
		att := []byte{con, byte(LocMZone), 3, byte(PosFaceUpAttack)}
		st.ApplyMessage(MsgAttack, append(att, 0, 0, 0, 0), true)
		st.ApplyMessage(MsgAttackDisabled, nil, true)
		if len(events) != 2 || events[0].Kind != VisualAttack || events[1].Kind != VisualAttackDisabled {
			t.Fatalf("negated attack: %+v", events)
		}
		battle := append(att, make([]byte, 22)...)
		st.ApplyMessage(MsgBattle, battle, true)
		if len(events) != 3 || events[2].Kind != VisualBattle || events[2].ToCon != 1-int(con) || events[2].ToLoc != 0 || events[2].FromSeq != 3 {
			t.Fatalf("direct battle: %+v", events)
		}
		events = nil
	}
}

func TestVisualTargetAndMoveArrowsAndSelectChainSpeCount(t *testing.T) {
	db := makeTestDB()
	st := NewDuelState(db, "Test", "You", "Opp", 8000)
	var events []VisualEvent
	st.OnVisual = func(ev VisualEvent) {
		events = append(events, ev)
	}

	var u32 [4]byte
	appendLoc := func(dst []byte, con, loc uint8, seq, pos uint32) []byte {
		dst = append(dst, con, loc)
		binary.LittleEndian.PutUint32(u32[:], seq)
		dst = append(dst, u32[:]...)
		binary.LittleEndian.PutUint32(u32[:], pos)
		dst = append(dst, u32[:]...)
		return dst
	}

	// 1. MSG_MOVE from Hand -> MZone emits VisualMove with exact source and destination anchors
	st.Hand[0] = []*FieldCard{{Code: 89631139, Con: 0, Loc: LocHand, Seq: 0}}
	var mv []byte
	binary.LittleEndian.PutUint32(u32[:], 89631139)
	mv = append(mv, u32[:]...)
	mv = appendLoc(mv, 0, uint8(LocHand), 0, 0)
	mv = appendLoc(mv, 0, uint8(LocMZone), 2, PosFaceUpAttack)
	binary.LittleEndian.PutUint32(u32[:], 0) // reason
	mv = append(mv, u32[:]...)
	st.ApplyMessage(MsgMove, mv, false)

	foundMove := false
	for _, ev := range events {
		if ev.Kind == VisualMove && ev.FromLoc == LocHand && ev.ToLoc == LocMZone && ev.ToSeq == 2 && ev.ToPos == PosFaceUpAttack {
			foundMove = true
		}
	}
	if !foundMove {
		t.Fatalf("expected VisualMove from Hand to MZone[2] with ToPos=PosFaceUpAttack, got %+v", events)
	}

	// 1b. MSG_POS_CHANGE emits VisualPosChange with FromPos/ToPos and preserves face-up art when flipping face-down.
	events = nil
	var pc []byte
	binary.LittleEndian.PutUint32(u32[:], 89631139)
	pc = append(pc, u32[:]...)
	pc = append(pc, 0, uint8(LocMZone), 2, uint8(PosFaceUpAttack), uint8(PosFaceDownDefense))
	st.ApplyMessage(MsgPosChange, pc, false)
	foundPosChange := false
	for _, ev := range events {
		if ev.Kind == VisualPosChange && ev.ToCon == 0 && ev.ToLoc == LocMZone && ev.ToSeq == 2 &&
			ev.FromPos == PosFaceUpAttack && ev.ToPos == PosFaceDownDefense && ev.Code == 89631139 {
			foundPosChange = true
		}
	}
	if !foundPosChange {
		t.Fatalf("expected VisualPosChange for ATK -> FaceDownDefense flip, got %+v", events)
	}

	// 2. MSG_CHAINING + MSG_BECOME_TARGET records ChainLink.Targets and emits VisualTarget arrow
	events = nil
	st.MZone[1][1] = &FieldCard{Code: 14558127, Con: 1, Loc: LocMZone, Seq: 1, Pos: PosFaceUpAttack}
	var ch []byte
	binary.LittleEndian.PutUint32(u32[:], 89631139)
	ch = append(ch, u32[:]...)
	ch = appendLoc(ch, 0, uint8(LocMZone), 2, PosFaceUpAttack)
	st.ApplyMessage(MsgChaining, ch, false)

	var tgt []byte
	binary.LittleEndian.PutUint32(u32[:], 1)
	tgt = append(tgt, u32[:]...)
	tgt = appendLoc(tgt, 1, uint8(LocMZone), 1, PosFaceUpAttack)
	st.ApplyMessage(MsgBecomeTarget, tgt, false)

	if len(st.ChainStack) != 1 || len(st.ChainStack[0].Targets) != 1 {
		t.Fatalf("expected ChainStack[0] to record 1 target, got %+v", st.ChainStack)
	}
	foundTarget := false
	for _, ev := range events {
		if ev.Kind == VisualTarget && ev.FromCon == 0 && ev.FromLoc == LocMZone && ev.FromSeq == 2 &&
			ev.ToCon == 1 && ev.ToLoc == LocMZone && ev.ToSeq == 1 {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("expected VisualTarget arrow from MZone(0,2) to MZone(1,1), got %+v", events)
	}

	// 3. MSG_SELECT_CHAIN captures SpeCount = 0 so Auto mode auto-declines it
	var sc []byte
	sc = append(sc, 0, 0, 0)                 // rp=0, specount=0, forced=0
	sc = append(sc, 0, 0, 0, 0, 0, 0, 0, 0)  // hint0, hint1
	binary.LittleEndian.PutUint32(u32[:], 1) // count=1
	sc = append(sc, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 14558127)
	sc = append(sc, u32[:]...)
	sc = appendLoc(sc, 0, uint8(LocHand), 0, 0)
	sc = append(sc, 0, 0, 0, 0, 0, 0, 0, 0) // desc u64
	sc = append(sc, 0)                      // client mode
	st.ApplyMessage(MsgSelectChain, sc, false)
	if st.ActivePrompt.SpeCount != 0 || !ShouldAutoDeclineChain(ChainModeAuto, st) {
		t.Fatalf("expected SpeCount=0 SelectChain to auto-decline under ChainModeAuto, got prompt=%+v", st.ActivePrompt)
	}
}

func TestSrvPro1361SelectChainWireLayout(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	st.IsSrvPro = true
	st.SrvProVersion = 0x1361
	payload := []byte{0, 1, 1}                    // player, special count, forced
	payload = append(payload, make([]byte, 8)...) // two hints
	payload = append(payload, 1)                  // one candidate
	payload = append(payload, 2)                  // effect description type
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], 14558127)
	payload = append(payload, word[:]...)
	packedLoc := uint32(0) | uint32(LocHand)<<8 | uint32(3)<<16 | uint32(PosFaceDownAttack)<<24
	binary.LittleEndian.PutUint32(word[:], packedLoc)
	payload = append(payload, word[:]...)
	binary.LittleEndian.PutUint32(word[:], 0x12345678)
	payload = append(payload, word[:]...)

	needsResponse, player := st.ApplyMessage(MsgSelectChain, payload, true)
	if !needsResponse || player != 0 {
		t.Fatalf("select-chain result = (%t, %d), want prompt for player 0", needsResponse, player)
	}
	prompt := st.ActivePrompt
	if prompt.SpeCount != 1 || !prompt.Forced || prompt.Cancelable || len(prompt.Cards) != 1 {
		t.Fatalf("unexpected SrvPro 1361 chain prompt: %+v", prompt)
	}
	if prompt.Cards[0].Code != 14558127 || prompt.Cards[0].Loc != LocHand || prompt.Cards[0].Seq != 3 {
		t.Fatalf("incorrect SrvPro 1361 chain card: %+v", prompt.Cards[0])
	}
}

func TestSrvPro1351SelectChainWireLayout(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	st.IsSrvPro = true
	st.SrvProVersion = 0x1351
	payload := []byte{0, 1, 1}                    // player, special count, forced
	payload = append(payload, make([]byte, 8)...) // two hints
	payload = append(payload, 1)                  // one candidate
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], 14558127)
	payload = append(payload, word[:]...)
	packedLoc := uint32(0) | uint32(LocHand)<<8 | uint32(3)<<16 | uint32(PosFaceDownAttack)<<24
	binary.LittleEndian.PutUint32(word[:], packedLoc)
	payload = append(payload, word[:]...)
	binary.LittleEndian.PutUint32(word[:], 0x12345678)
	payload = append(payload, word[:]...)

	needsResponse, player := st.ApplyMessage(MsgSelectChain, payload, true)
	if !needsResponse || player != 0 {
		t.Fatalf("select-chain result = (%t, %d), want prompt for player 0", needsResponse, player)
	}
	prompt := st.ActivePrompt
	if prompt.SpeCount != 1 || !prompt.Forced || prompt.Cancelable || len(prompt.Cards) != 1 {
		t.Fatalf("unexpected SrvPro 1351 chain prompt: %+v", prompt)
	}
	if prompt.Cards[0].Code != 14558127 || prompt.Cards[0].Loc != LocHand || prompt.Cards[0].Seq != 3 {
		t.Fatalf("incorrect SrvPro 1351 chain card: %+v", prompt.Cards[0])
	}
}

func TestSrvPro1361And1351ConfirmCardsLayouts(t *testing.T) {
	for _, tc := range []struct {
		version uint16
		payload []byte
	}{
		{0x1361, []byte{0, 0, 1, 0x33, 0x22, 0x11, 0, 0, 0, 0}},
		{0x1351, []byte{0, 1, 0x33, 0x22, 0x11, 0, 0, 0, 0}},
	} {
		st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
		st.IsSrvPro = true
		st.SrvProVersion = tc.version
		st.ApplyMessage(MsgConfirmCards, tc.payload, true)
		if len(st.RevealedCards) != 1 || st.RevealedCards[0] != 0x00112233 {
			t.Errorf("SrvPro %#x confirmed cards = %x, want [00112233]", tc.version, st.RevealedCards)
		}
	}
}

func TestSrvPro1351SelectSumWithoutModeByte(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	st.IsSrvPro = true
	st.SrvProVersion = 0x1351
	payload := []byte{0} // player, no mode byte in pre-1361 SrvPro
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], 8)
	payload = append(payload, word[:]...) // target sum
	payload = append(payload, 1, 1, 1)    // min, max, must count
	binary.LittleEndian.PutUint32(word[:], 14558127)
	payload = append(payload, word[:]...)
	payload = append(payload, 0, byte(LocHand), 0)
	binary.LittleEndian.PutUint32(word[:], 4)
	payload = append(payload, word[:]...)
	payload = append(payload, 0) // no optional cards

	needsResponse, player := st.ApplyMessage(MsgSelectSum, payload, true)
	if !needsResponse || player != 0 {
		t.Fatalf("select-sum result = (%t, %d), want prompt for player 0", needsResponse, player)
	}
	if got := st.ActivePrompt; got.SumMode != 0 || got.TargetSum != 8 || got.MustCount != 1 || len(got.Cards) != 1 {
		t.Fatalf("unexpected pre-1361 SrvPro sum prompt: %+v", got)
	}
}

func TestSrvProFluorohydrideQuickPlaySelectChainLayout(t *testing.T) {
	// Standard upstream Fluorohydride / YGOPro 233 SrvPro sends 11B header
	// [pid, cnt, spe, h0, h1] + 14B entries [flag, forced, code, 4B loc, desc].
	// Previously, state.go hardcoded 12B header B when IsSrvPro=true, which read
	// entry 0's flag=0 as cnt=0 and silently skipped Quick-Play Spell chains!
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	st.IsSrvPro = true
	st.SrvProVersion = 0x1361

	const quickPlayCode uint32 = 24224830 // Called by the Grave
	payload := []byte{0, 1, 1}            // pid=0, cnt=1, spe=1
	payload = append(payload, make([]byte, 8)...)
	payload = append(payload, 0, 0) // flag=0 (normal activation), forced=0
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], quickPlayCode)
	payload = append(payload, word[:]...)
	packedLoc := uint32(0) | uint32(LocHand)<<8 | uint32(2)<<16 | uint32(PosFaceUpAttack)<<24
	binary.LittleEndian.PutUint32(word[:], packedLoc)
	payload = append(payload, word[:]...)
	binary.LittleEndian.PutUint32(word[:], 0)
	payload = append(payload, word[:]...)

	needsResponse, player := st.ApplyMessage(MsgSelectChain, payload, true)
	if !needsResponse || player != 0 {
		t.Fatalf("select-chain result = (%t, %d), want prompt for player 0", needsResponse, player)
	}
	pr := st.ActivePrompt
	if pr.SpeCount != 1 || pr.Forced || !pr.Cancelable || len(pr.Cards) != 1 {
		t.Fatalf("unexpected Fluorohydride SrvPro chain prompt: %+v", pr)
	}
	if pr.Cards[0].Code != quickPlayCode || pr.Cards[0].Loc != LocHand || pr.Cards[0].Seq != 2 {
		t.Fatalf("incorrect Quick-Play chain card: %+v", pr.Cards[0])
	}
}

func TestEDOProIdleCmdRepositionAndQuickPlayActivate(t *testing.T) {
	// Native EDOPro (!compat) uses 32-bit seq for Reposition (cat 2).
	// Regression test ensuring a repositionable monster does not misalign
	// subsequent Set Spell/Trap (cat 4) and Quick-Play Spell Activate (cat 5).
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	var b []byte
	putU32 := func(v uint32) {
		var w [4]byte
		binary.LittleEndian.PutUint32(w[:], v)
		b = append(b, w[:]...)
	}
	putU64 := func(v uint64) {
		var w [8]byte
		binary.LittleEndian.PutUint64(w[:], v)
		b = append(b, w[:]...)
	}
	b = append(b, 0) // player 0
	putU32(0)        // cat 0: Normal Summon
	putU32(0)        // cat 1: Special Summon
	putU32(1)        // cat 2: Reposition (1 monster)
	putU32(89631139) // Blue-Eyes White Dragon
	b = append(b, 0, byte(LocMZone))
	putU32(2) // 32-bit seq=2
	putU32(0) // cat 3: Set Monster
	putU32(1) // cat 4: Set Spell/Trap (Quick-Play in hand seq 1)
	putU32(24224830)
	b = append(b, 0, byte(LocHand))
	putU32(1)
	putU32(1) // cat 5: Activate (Quick-Play in hand seq 1)
	putU32(24224830)
	b = append(b, 0, byte(LocHand))
	putU32(1)
	putU64(0)              // 64-bit desc
	b = append(b, 0)       // client mode
	b = append(b, 1, 1, 0) // CanBP=1, CanEP=1, CanShuffle=0

	needs, player := st.ApplyMessage(MsgSelectIdleCmd, b, false)
	if !needs || player != 0 {
		t.Fatalf("idle cmd result = (%t, %d), want (true, 0)", needs, player)
	}
	acts := st.ActionsForCard(0, LocHand, 1)
	if len(acts) != 2 {
		t.Fatalf("expected 2 actions (Set + Activate) for Quick-Play Spell, got %+v", acts)
	}
	if acts[0].Category != 4 || acts[1].Category != 5 || !st.ActivePrompt.CanBP || !st.ActivePrompt.CanEP {
		t.Fatalf("misaligned EDOPro IdleCmd after Reposition: acts=%+v prompt=%+v", acts, st.ActivePrompt)
	}
}

func TestEDOProBattleCmdAttackableSeqWidth(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	var b []byte
	putU32 := func(v uint32) {
		var w [4]byte
		binary.LittleEndian.PutUint32(w[:], v)
		b = append(b, w[:]...)
	}
	putU64 := func(v uint64) {
		var w [8]byte
		binary.LittleEndian.PutUint64(w[:], v)
		b = append(b, w[:]...)
	}
	b = append(b, 0) // player 0
	putU32(1)        // Activatable: Quick-Play Spell in hand seq 0
	putU32(24224830)
	b = append(b, 0, byte(LocHand))
	putU32(0)
	putU64(0)
	b = append(b, 0) // client mode
	putU32(2)        // Attackable: 2 monsters with 32-bit seq
	putU32(89631139)
	b = append(b, 0, byte(LocMZone))
	putU32(1)
	b = append(b, 1) // direct attack flag
	putU32(46986414)
	b = append(b, 0, byte(LocMZone))
	putU32(3)
	b = append(b, 0)
	b = append(b, 1, 1) // CanM2=1, CanEP=1

	needs, _ := st.ApplyMessage(MsgSelectBattleCmd, b, false)
	if !needs {
		t.Fatalf("expected MsgSelectBattleCmd to request response")
	}
	if !st.ActivePrompt.CanM2 || !st.ActivePrompt.CanEP {
		t.Fatalf("misaligned EDOPro BattleCmd flags: CanM2=%v CanEP=%v", st.ActivePrompt.CanM2, st.ActivePrompt.CanEP)
	}
	if got := st.ActionsForCard(0, LocMZone, 3); len(got) != 1 || got[0].Category != 8 {
		t.Fatalf("expected 2nd attackable monster at seq 3, got %+v", got)
	}
}

func TestUpdateDataMalformedOverlayCountDoesNotPanic(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	// Compat query block with QUERY_OVERLAY_CARD (0x10000) claiming 0xFFFFFFFF overlays.
	var payload []byte
	payload = append(payload, 0, byte(LocMZone))
	var w [4]byte
	binary.LittleEndian.PutUint32(w[:], 12) // blockLen=12 (len+flags+oc)
	payload = append(payload, w[:]...)
	binary.LittleEndian.PutUint32(w[:], 0x10000) // QUERY_OVERLAY_CARD
	payload = append(payload, w[:]...)
	binary.LittleEndian.PutUint32(w[:], 0xFFFFFFFF) // malformed huge overlay count
	payload = append(payload, w[:]...)

	st.ApplyMessage(MsgUpdateData, payload, true)
}

func TestBo3SideErrorRestoresSideDecking(t *testing.T) {
	cli := &NetClient{}
	msg, _, isDeckErr := cli.parseErrorMsg([]byte{3, 0, 0, 0, 0})
	if !isDeckErr || msg == "" {
		t.Fatalf("expected ERRMSG_SIDEERROR to be flagged as deck error, got (%q, %v)", msg, isDeckErr)
	}
	lb := LobbyState{IsMatch: true, MatchGame: 2, WaitingSide: true}
	if isDeckErr {
		lb.DeckError = msg
		if lb.WaitingSide {
			lb.WaitingSide = false
			lb.SideDecking = true
		}
	}
	if !lb.SideDecking || lb.WaitingSide || lb.DeckError == "" {
		t.Fatalf("expected side error to return to SideDecking with DeckError, got %+v", lb)
	}
}

func TestMsgTossDiceAndCoinPopulateVisualState(t *testing.T) {
	st := NewDuelState(makeTestDB(), "Test", "You", "Opp", 8000)
	// Player 0 rolls two dice: 6 and 1
	st.ApplyMessage(MsgTossDice, []byte{0, 2, 6, 1}, false)
	if len(st.LastDiceResults) != 2 || st.LastDiceResults[0] != 6 || st.LastDiceResults[1] != 1 || st.LastDicePlayer != 0 || st.LastDiceAt.IsZero() {
		t.Fatalf("unexpected dice visual state: results=%v player=%d at=%v", st.LastDiceResults, st.LastDicePlayer, st.LastDiceAt)
	}
	// Player 1 tosses two coins: Heads (1), Tails (0)
	st.ApplyMessage(MsgTossCoin, []byte{1, 2, 1, 0}, false)
	if len(st.LastCoinResults) != 2 || !st.LastCoinResults[0] || st.LastCoinResults[1] || st.LastCoinPlayer != 1 || st.LastCoinAt.IsZero() {
		t.Fatalf("unexpected coin visual state: results=%v player=%d at=%v", st.LastCoinResults, st.LastCoinPlayer, st.LastCoinAt)
	}
}

func TestMsgReloadFieldSpectatorNoNilPileCrash(t *testing.T) {
	for _, compat := range []bool{true, false} {
		name := "edopro"
		if compat {
			name = "compat"
		}
		t.Run(name, func(t *testing.T) {
			st := NewDuelState(makeTestDB(), "Spectate", "P1", "P2", 8000)
			st.IsOnline = true
			st.CompatMode = compat

			var buf []byte
			appendCount := func(v uint32) {
				if compat {
					buf = append(buf, byte(v))
				} else {
					buf = binary.LittleEndian.AppendUint32(buf, v)
				}
			}
			// duel_rule / duel_options
			appendCount(5)
			// Player 0 and Player 1
			for p := 0; p < 2; p++ {
				buf = binary.LittleEndian.AppendUint32(buf, uint32(8000-p*1000))
				for seq := 0; seq < 7; seq++ {
					buf = append(buf, 0)
				}
				for seq := 0; seq < 8; seq++ {
					buf = append(buf, 0)
				}
				appendCount(35) // deck
				appendCount(5)  // hand
				appendCount(4)  // grave
				appendCount(2)  // removed
				appendCount(15) // extra
				appendCount(0)  // extra_p_count
			}

			st.ApplyMessage(MsgReloadField, buf, compat)

			// Verify counts are NOT truncated by remaining bytes at end of packet (especially for Player 1).
			for p := 0; p < 2; p++ {
				if st.DeckCount[p] != 35 {
					t.Fatalf("player %d DeckCount = %d, want 35", p, st.DeckCount[p])
				}
				if len(st.Hand[p]) != 5 || len(st.Grave[p]) != 4 || len(st.Removed[p]) != 2 || len(st.Extra[p]) != 15 || st.ExtraCount[p] != 15 {
					t.Fatalf("player %d unexpected zone lens: hand=%d gy=%d rm=%d ex=%d exCnt=%d",
						p, len(st.Hand[p]), len(st.Grave[p]), len(st.Removed[p]), len(st.Extra[p]), st.ExtraCount[p])
				}
				for i, c := range st.Grave[p] {
					if c == nil {
						t.Fatalf("player %d Grave[%d] is nil", p, i)
					}
				}
				for i, c := range st.Removed[p] {
					if c == nil {
						t.Fatalf("player %d Removed[%d] is nil", p, i)
					}
				}
			}

			// Simulate MSG_MOVE removing a card from Grave[1][0] and Removed[0][0] (used to panic on nil gc.Seq/rc.Seq).
			var mv []byte
			mv = binary.LittleEndian.AppendUint32(mv, 14558127)
			if compat {
				mv = append(mv, 1, byte(LocGrave), 0, byte(PosFaceUpAttack))
				mv = append(mv, 1, byte(LocHand), 0, byte(PosFaceUpAttack))
			} else {
				mv = append(mv, 1, byte(LocGrave))
				mv = binary.LittleEndian.AppendUint32(mv, 0)
				mv = binary.LittleEndian.AppendUint32(mv, PosFaceUpAttack)
				mv = append(mv, 1, byte(LocHand))
				mv = binary.LittleEndian.AppendUint32(mv, 0)
				mv = binary.LittleEndian.AppendUint32(mv, PosFaceUpAttack)
			}
			mv = binary.LittleEndian.AppendUint32(mv, 0)
			st.ApplyMessage(MsgMove, mv, compat)
			if len(st.Grave[1]) != 3 {
				t.Fatalf("expected Grave[1] len 3 after move, got %d", len(st.Grave[1]))
			}
		})
	}
}
