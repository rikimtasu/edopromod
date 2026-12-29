package duel

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func buildCompatChaining(code uint32, con, loc, seq, pos uint8, trigCon, trigLoc, trigSeq uint8, desc uint32, linkNo uint8) []byte {
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:4], code)
	buf[4] = con
	buf[5] = loc
	buf[6] = seq
	buf[7] = pos
	buf[8] = trigCon
	buf[9] = trigLoc
	buf[10] = trigSeq
	binary.LittleEndian.PutUint32(buf[11:15], desc)
	buf[15] = linkNo
	return buf
}

func buildV11Chaining(code uint32, con, loc uint8, seq, pos uint32, trigCon, trigLoc uint8, trigSeq uint32, desc uint64, linkNo uint32) []byte {
	buf := make([]byte, 32)
	binary.LittleEndian.PutUint32(buf[0:4], code)
	buf[4] = con
	buf[5] = loc
	binary.LittleEndian.PutUint32(buf[6:10], seq)
	binary.LittleEndian.PutUint32(buf[10:14], pos)
	buf[14] = trigCon
	buf[15] = trigLoc
	binary.LittleEndian.PutUint32(buf[16:20], trigSeq)
	binary.LittleEndian.PutUint64(buf[20:28], desc)
	binary.LittleEndian.PutUint32(buf[28:32], linkNo)
	return buf
}

func TestImpermanenceColumnSetVsHandAndAltArt(t *testing.T) {
	// 1. Activated from hand (placed face-up into SZone, NOT previously Set): must NOT mark column.
	st := NewDuelState(nil, "Test", "P1", "P2", 8000)
	st.SZone[0][2] = &FieldCard{Code: 10045474, Con: 0, Loc: LocSZone, Seq: 2, Pos: PosFaceUpAttack}
	st.ApplyMessage(MsgChaining, buildCompatChaining(10045474, 0, uint8(LocSZone), 2, uint8(PosFaceUpAttack), 0, uint8(LocSZone), 2, 0, 1), true)
	st.ApplyMessage(MsgChainSolving, []byte{1}, true)
	st.ApplyMessage(MsgChainSolved, []byte{1}, true)
	if st.IsColumnImpermed(0, LocSZone, 2) {
		t.Fatal("hand-activated Infinite Impermanence should NOT mark column as negated")
	}

	// 2. Set face-down first, then alt-art 10045475 activated and resolved: MUST mark column.
	st2 := NewDuelState(nil, "Test", "P1", "P2", 8000)
	st2.SZone[0][1] = &FieldCard{Code: 10045475, Con: 0, Loc: LocSZone, Seq: 1, Pos: PosFaceDownDefense}
	st2.ApplyMessage(MsgChaining, buildCompatChaining(10045475, 0, uint8(LocSZone), 1, uint8(PosFaceUpAttack), 0, uint8(LocSZone), 1, 0, 1), true)
	st2.ApplyMessage(MsgChainSolving, []byte{1}, true)
	st2.ApplyMessage(MsgChainSolved, []byte{1}, true)
	if !st2.IsColumnImpermed(0, LocSZone, 1) || !st2.IsColumnImpermed(1, LocMZone, 3) {
		t.Fatal("Set alt-art Infinite Impermanence (10045475) should mark column 1 (mirrored opponent col 3)")
	}

	// 3. Set face-down first, then negated: must NOT mark column.
	st3 := NewDuelState(nil, "Test", "P1", "P2", 8000)
	st3.SZone[0][4] = &FieldCard{Code: 10045474, Con: 0, Loc: LocSZone, Seq: 4, Pos: PosFaceDownDefense}
	st3.ApplyMessage(MsgChaining, buildCompatChaining(10045474, 0, uint8(LocSZone), 4, uint8(PosFaceUpAttack), 0, uint8(LocSZone), 4, 0, 1), true)
	st3.ApplyMessage(MsgChainNegated, []byte{1}, true)
	st3.ApplyMessage(MsgChainSolved, []byte{1}, true)
	if st3.IsColumnImpermed(0, LocSZone, 4) {
		t.Fatal("negated Infinite Impermanence should NOT mark column")
	}

	// 4. Server HINT_ZONE (type 11) while opponent's Impermanence is solving marks mirrored column.
	st4 := NewDuelState(nil, "Test", "P1", "P2", 8000)
	st4.SZone[1][0] = &FieldCard{Code: 10045474, Con: 1, Loc: LocSZone, Seq: 0, Pos: PosFaceUpAttack}
	st4.ApplyMessage(MsgChaining, buildCompatChaining(10045474, 1, uint8(LocSZone), 0, uint8(PosFaceUpAttack), 1, uint8(LocSZone), 0, 0, 1), true)
	st4.ApplyMessage(MsgChainSolving, []byte{1}, true)
	hint := make([]byte, 6)
	hint[0] = 11 // HINT_ZONE
	hint[1] = 1  // opponent
	binary.LittleEndian.PutUint32(hint[2:6], 1<<(8+0))
	st4.ApplyMessage(MsgHint, hint, true)
	if !st4.IsColumnImpermed(1, LocSZone, 0) || !st4.IsColumnImpermed(0, LocSZone, 4) {
		t.Fatal("HINT_ZONE during solving Impermanence should mark opponent seq 0 (local col 4)")
	}
}

func TestMsgChainingParsesDescCompatAndV11(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			14558127: {
				ID:   14558127,
				Name: "Ash Blossom & Joyous Spring",
				Strings: []string{
					"Negate effect",
				},
			},
		},
	}
	descID := uint64(14558127)<<4 | 0

	// Compat mode
	stCompat := NewDuelState(db, "Test", "P1", "P2", 8000)
	stCompat.ApplyMessage(MsgChaining, buildCompatChaining(14558127, 0, uint8(LocHand), 0, uint8(PosFaceUpAttack), 0, uint8(LocHand), 0, uint32(descID), 1), true)
	if len(stCompat.ChainStack) != 1 {
		t.Fatalf("expected 1 chain link, got %d", len(stCompat.ChainStack))
	}
	if stCompat.ChainStack[0].Desc != descID || stCompat.ChainStack[0].DescText != "Negate effect" {
		t.Fatalf("compat MsgChaining desc mismatch: got desc=%d text=%q", stCompat.ChainStack[0].Desc, stCompat.ChainStack[0].DescText)
	}

	// EDOPro v11 mode
	stV11 := NewDuelState(db, "Test", "P1", "P2", 8000)
	stV11.ApplyMessage(MsgChaining, buildV11Chaining(14558127, 0, uint8(LocHand), 0, PosFaceUpAttack, 0, uint8(LocHand), 0, descID, 1), false)
	if len(stV11.ChainStack) != 1 || stV11.ChainStack[0].Desc != descID || stV11.ChainStack[0].DescText != "Negate effect" {
		t.Fatalf("v11 MsgChaining desc mismatch: %+v", stV11.ChainStack)
	}
}

func TestPromptSeqIncrementsOnPrompts(t *testing.T) {
	st := NewDuelState(nil, "Test", "P1", "P2", 8000)
	if st.PromptSeq != 0 {
		t.Fatalf("expected initial PromptSeq 0, got %d", st.PromptSeq)
	}
	yn := make([]byte, 5)
	yn[0] = 0
	binary.LittleEndian.PutUint32(yn[1:5], 123)
	needs, _ := st.ApplyMessage(MsgSelectYesNo, yn, true)
	if !needs || st.PromptSeq != 1 {
		t.Fatalf("expected needs=true and PromptSeq=1, got needs=%v seq=%d", needs, st.PromptSeq)
	}
	needs, _ = st.ApplyMessage(MsgSelectYesNo, yn, true)
	if !needs || st.PromptSeq != 2 {
		t.Fatalf("expected consecutive same-kind prompt to bump PromptSeq to 2, got %d", st.PromptSeq)
	}
}

func TestHandTestRestoreOpeningAndInjectOpponentCard(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skipf("ocgcore64.dll not present in %s", root)
	}
	db, err := data.LoadCardDB(root)
	if err != nil || db == nil {
		t.Skipf("cards.cdb unavailable: %v", err)
	}
	deck := &data.Deck{Name: "TestRestore"}
	// 20x Blue-Eyes + 20x Dark Magician (distinct cards to check exact hand order)
	for i := 0; i < 20; i++ {
		deck.Main = append(deck.Main, 89631139, 46986414)
	}
	sess, err := StartHandTestWithPracticeOptions(root, db, HandTestOptions{
		Core:      CoreEDOPro,
		Deck:      deck,
		StartLP:   8000,
		StartHand: 5,
		Rule:      "MR5",
		NoShuffle: true,
	}, nil)
	if err != nil {
		t.Fatalf("StartHandTestWithPracticeOptions failed: %v", err)
	}
	defer sess.Close()

	initialHand := make([]uint32, len(sess.State.Hand[0]))
	for i, c := range sess.State.Hand[0] {
		initialHand[i] = c.Code
	}
	if len(initialHand) != 5 {
		t.Fatalf("expected 5-card opening hand, got %d", len(initialHand))
	}

	ok, err := sess.InjectHandTestOpponentCard(CardAshBlossom)
	if err != nil || !ok {
		t.Fatalf("InjectHandTestOpponentCard failed: ok=%v err=%v", ok, err)
	}
	if sess.HandTestInjectedCount() != 1 || !sess.State.TakeOverOpponent || !sess.State.PeekOpponentHand {
		t.Fatalf("expected injected=1, TakeOver=true, Peek=true; got inj=%d to=%v peek=%v",
			sess.HandTestInjectedCount(), sess.State.TakeOverOpponent, sess.State.PeekOpponentHand)
	}
	foundAsh := false
	for _, c := range sess.State.Hand[1] {
		if c.Code == CardAshBlossom {
			foundAsh = true
			break
		}
	}
	if !foundAsh {
		t.Fatalf("expected opponent hand to contain Ash Blossom (%d)", CardAshBlossom)
	}

	// Restore opening hand should clear injected opponent cards and keep player's exact opening hand
	restored, err := sess.RestoreHandTestOpening()
	if err != nil || !restored {
		t.Fatalf("RestoreHandTestOpening failed: restored=%v err=%v", restored, err)
	}
	if sess.HandTestInjectedCount() != 0 {
		t.Fatalf("expected injected count 0 after restore, got %d", sess.HandTestInjectedCount())
	}
	if len(sess.State.Hand[0]) != len(initialHand) {
		t.Fatalf("opening hand length changed after restore: %d vs %d", len(sess.State.Hand[0]), len(initialHand))
	}
	for i, c := range sess.State.Hand[0] {
		if c.Code != initialHand[i] {
			t.Fatalf("hand[%d] mismatch after restore: got %d want %d", i, c.Code, initialHand[i])
		}
	}
}
