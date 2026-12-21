package duel

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestEDOProWireAndStateParityFixes(t *testing.T) {
	st := NewDuelState(nil, "Parity Audit", "Player", "Opponent", 8000)
	st.LocalPlayer = 0

	// 1. MSG_SHUFFLE_HAND updates local hand slot order and masks opponent hand cards.
	st.Hand[0] = []*FieldCard{
		{Code: 1001, Con: 0, Loc: LocHand, Seq: 0, Pos: PosFaceUpAttack},
		{Code: 1002, Con: 0, Loc: LocHand, Seq: 1, Pos: PosFaceUpAttack},
		{Code: 1003, Con: 0, Loc: LocHand, Seq: 2, Pos: PosFaceUpAttack},
	}
	var shuf0 [1 + 4 + 12]byte
	shuf0[0] = 0 // local player
	binary.LittleEndian.PutUint32(shuf0[1:5], 3)
	binary.LittleEndian.PutUint32(shuf0[5:9], 1003)
	binary.LittleEndian.PutUint32(shuf0[9:13], 1001)
	binary.LittleEndian.PutUint32(shuf0[13:17], 1002)
	st.ApplyMessage(MsgShuffleHand, shuf0[:], false)
	if st.Hand[0][0].Code != 1003 || st.Hand[0][1].Code != 1001 || st.Hand[0][2].Code != 1002 {
		t.Fatalf("MsgShuffleHand failed updating local hand order: got [%d, %d, %d]",
			st.Hand[0][0].Code, st.Hand[0][1].Code, st.Hand[0][2].Code)
	}

	// Opponent hand shuffle must never leak opponent card codes!
	st.Hand[1] = []*FieldCard{
		{Code: 0, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDownAttack},
		{Code: 0, Con: 1, Loc: LocHand, Seq: 1, Pos: PosFaceDownAttack},
	}
	var shuf1 [1 + 4 + 8]byte
	shuf1[0] = 1
	binary.LittleEndian.PutUint32(shuf1[1:5], 2)
	binary.LittleEndian.PutUint32(shuf1[5:9], 89631139)
	binary.LittleEndian.PutUint32(shuf1[9:13], 46986414)
	st.ApplyMessage(MsgShuffleHand, shuf1[:], false)
	if st.Hand[1][0].Code != 0 || st.Hand[1][1].Code != 0 {
		t.Fatalf("MsgShuffleHand leaked opponent hidden hand codes: [%d, %d]",
			st.Hand[1][0].Code, st.Hand[1][1].Code)
	}

	// 2. MSG_FLIPSUMMONING flips face-down monster face-up with revealed code (Online & Replay parity).
	st.MZone[1][2] = &FieldCard{Code: 0, Con: 1, Loc: LocMZone, Seq: 2, Pos: PosFaceDownDefense}
	var flipBuf [4 + 10]byte
	binary.LittleEndian.PutUint32(flipBuf[0:4], 89631139)
	flipBuf[4] = 1 // raw player 1
	flipBuf[5] = uint8(LocMZone)
	binary.LittleEndian.PutUint32(flipBuf[6:10], 2) // seq 2
	binary.LittleEndian.PutUint32(flipBuf[10:14], PosFaceUpAttack)
	st.ApplyMessage(MsgFlipSummoning, flipBuf[:], false)
	if st.MZone[1][2].Code != 89631139 || !st.MZone[1][2].IsFaceUp() {
		t.Fatalf("MsgFlipSummoning did not flip monster face-up: code=%d pos=0x%x",
			st.MZone[1][2].Code, st.MZone[1][2].Pos)
	}

	// 3. MSG_POS_CHANGE face-up -> face-down clears counters on field card (Book of Moon parity).
	st.MZone[0][1] = &FieldCard{Code: 46986414, Con: 0, Loc: LocMZone, Seq: 1, Pos: PosFaceUpAttack, Counters: 3}
	posPayload := []byte{
		0x3e, 0xdd, 0xcc, 0x02, // 46986414
		0,               // player 0
		uint8(LocMZone), // loc
		1,               // seq
		uint8(PosFaceUpAttack),
		uint8(PosFaceDownDefense),
	}
	st.ApplyMessage(MsgPosChange, posPayload, false)
	if st.MZone[0][1].Counters != 0 || st.MZone[0][1].Pos != PosFaceDownDefense {
		t.Fatalf("MsgPosChange face-up -> face-down failed clearing counters: counters=%d pos=0x%x",
			st.MZone[0][1].Counters, st.MZone[0][1].Pos)
	}

	// 4. MSG_HINT constants match ocgapi_constants.h (8=HINT_CODE, 9=HINT_NUMBER, 10=HINT_CARD).
	var hintCode [1 + 1 + 8]byte
	hintCode[0] = 8 // HINT_CODE
	hintCode[1] = 0
	binary.LittleEndian.PutUint64(hintCode[2:10], 89631139)
	st.ApplyMessage(MsgHint, hintCode[:], false)
	lastLog := st.Log[len(st.Log)-1]
	if !strings.Contains(lastLog, "declared card:") {
		t.Fatalf("HINT_CODE(8) misparsed as %q", lastLog)
	}

	var hintNum [1 + 1 + 8]byte
	hintNum[0] = 9 // HINT_NUMBER
	hintNum[1] = 0
	binary.LittleEndian.PutUint64(hintNum[2:10], 6)
	st.ApplyMessage(MsgHint, hintNum[:], false)
	lastLog = st.Log[len(st.Log)-1]
	if !strings.Contains(lastLog, "declared number: 6") {
		t.Fatalf("HINT_NUMBER(9) misparsed as %q", lastLog)
	}

	// 5. Online MSG_UPDATE_DATA populates initial Extra Deck & masks face-down opponent cards.
	var compatExtra []byte
	for _, code := range []uint32{70095154, 1546123} {
		var blk [16]byte
		binary.LittleEndian.PutUint32(blk[0:4], 16)      // blockLen
		binary.LittleEndian.PutUint32(blk[4:8], 0x1|0x2) // QUERY_CODE | QUERY_POSITION
		binary.LittleEndian.PutUint32(blk[8:12], code)   // code
		binary.LittleEndian.PutUint32(blk[12:16], uint32(PosFaceDownDefense)<<24)
		compatExtra = append(compatExtra, blk[:]...)
	}
	updatePkt := append([]byte{0, uint8(LocExtra)}, compatExtra...)
	st.ApplyMessage(MsgUpdateData, updatePkt, true)
	if len(st.Extra[0]) != 2 || st.Extra[0][0].Code != 70095154 || st.Extra[0][1].Code != 1546123 {
		t.Fatalf("Online MSG_UPDATE_DATA failed populating local Extra Deck: len=%d", len(st.Extra[0]))
	}

	// Opponent face-down MSG_UPDATE_CARD must stay masked!
	st.MZone[1][0] = &FieldCard{Code: 89631139, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 3000}
	var oppFlipDown [3 + 16]byte
	oppFlipDown[0] = 1 // opponent
	oppFlipDown[1] = uint8(LocMZone)
	oppFlipDown[2] = 0
	binary.LittleEndian.PutUint32(oppFlipDown[3:7], 16)
	binary.LittleEndian.PutUint32(oppFlipDown[7:11], 0x1|0x2)
	binary.LittleEndian.PutUint32(oppFlipDown[11:15], 89631139) // even if server sent code
	binary.LittleEndian.PutUint32(oppFlipDown[15:19], uint32(PosFaceDownDefense)<<24)
	st.ApplyMessage(MsgUpdateCard, oppFlipDown[:], true)
	if st.MZone[1][0].Code != 0 || st.MZone[1][0].ATK != 0 {
		t.Fatalf("MSG_UPDATE_CARD leaked face-down opponent card: code=%d atk=%d",
			st.MZone[1][0].Code, st.MZone[1][0].ATK)
	}

	// 6. ChoicesForSlot returns all matching choices (multi-effect / multi-overlay on same slot).
	st.ActivePrompt = Prompt{
		Kind: PromptSelectChain,
		Cards: []CardChoice{
			{Index: 0, Code: 100, Con: 0, Loc: LocMZone, Seq: 2, DescText: "Effect A"},
			{Index: 1, Code: 100, Con: 0, Loc: LocMZone, Seq: 2, DescText: "Effect B"},
		},
	}
	if got := st.ChoicesForSlot(0, LocMZone, 2); len(got) != 2 {
		t.Fatalf("expected 2 ChoicesForSlot on MZone[2], got %d", len(got))
	}

	// 7. LocSZone Xyz Overlay attach & detach parity.
	st.SZone[0][2] = &FieldCard{Code: 555, Con: 0, Loc: LocSZone, Seq: 2, Pos: PosFaceUpAttack}
	st.attachOverlay(0, LocSZone, 2, 777)
	if len(st.SZone[0][2].Overlays) != 1 || st.SZone[0][2].Overlays[0] != 777 {
		t.Fatalf("LocSZone attachOverlay failed: %+v", st.SZone[0][2].Overlays)
	}
	detached := st.detachOverlay(0, LocSZone, 2, 0, 0)
	if detached.Code != 777 || len(st.SZone[0][2].Overlays) != 0 {
		t.Fatalf("LocSZone detachOverlay failed: code=%d rem=%d", detached.Code, len(st.SZone[0][2].Overlays))
	}
}
