package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestSplitYGOProMessagesMultiPacketBurst(t *testing.T) {
	// Concatenate MSG_HINT (1+6) + MSG_DAMAGE (1+5) + MSG_DRAW (1+2+2*4) + MSG_WIN (1+2).
	var buf []byte
	buf = append(buf, MsgHint, 3, 0, 1, 2, 3, 4)
	buf = append(buf, MsgDamage, 1, 0xE8, 0x03, 0x00, 0x00)
	buf = append(buf, MsgDraw, 0, 2, 1, 0, 0, 0, 2, 0, 0, 0)
	buf = append(buf, MsgWin, 0, 1)

	pkts := splitYGOProMessages(buf)
	if len(pkts) != 4 {
		t.Fatalf("expected 4 split packets, got %d: %+v", len(pkts), pkts)
	}
	if pkts[0].Type != MsgHint || len(pkts[0].Data) != 6 {
		t.Fatalf("pkt[0] mismatch: type=%d len=%d", pkts[0].Type, len(pkts[0].Data))
	}
	if pkts[1].Type != MsgDamage || len(pkts[1].Data) != 5 {
		t.Fatalf("pkt[1] mismatch: type=%d len=%d", pkts[1].Type, len(pkts[1].Data))
	}
	if pkts[2].Type != MsgDraw || len(pkts[2].Data) != 10 {
		t.Fatalf("pkt[2] mismatch: type=%d len=%d", pkts[2].Type, len(pkts[2].Data))
	}
	if pkts[3].Type != MsgWin || len(pkts[3].Data) != 2 {
		t.Fatalf("pkt[3] mismatch: type=%d len=%d", pkts[3].Type, len(pkts[3].Data))
	}
}

func TestMaskDrawForOpponentCoreEDOPro8ByteStride(t *testing.T) {
	// Native EDOPro MSG_DRAW: [player:u8][count:u32] + count * ([code:u32][pos:u32]).
	payload := make([]byte, 5+3*8)
	payload[0] = 0
	binary.LittleEndian.PutUint32(payload[1:5], 3)
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(payload[5+i*8:], uint32(1000+i))
		binary.LittleEndian.PutUint32(payload[5+i*8+4:], PosFaceDownAttack)
	}
	masked := maskDrawForOpponentCore(payload, CoreEDOPro)
	for i := 0; i < 3; i++ {
		gotCode := binary.LittleEndian.Uint32(masked[5+i*8:])
		gotPos := binary.LittleEndian.Uint32(masked[5+i*8+4:])
		if gotCode != 0 {
			t.Fatalf("card %d code leaked: %d", i, gotCode)
		}
		if gotPos != PosFaceDownAttack {
			t.Fatalf("card %d pos corrupted: %d", i, gotPos)
		}
	}
}

func TestReplaySwapViewNoPanicOnEmptyPlayers(t *testing.T) {
	st := NewDuelState(nil, "YRP3D", "P1", "P2", 8000)
	sess := &Session{
		Mode:       "replay",
		State:      st,
		ReplayFile: &ReplayFile{Players: nil},
	}
	if !sess.ReplaySwapView() {
		t.Fatal("expected ReplaySwapView to toggle to true without panicking")
	}
	// Verify mutex was properly unlocked by calling again.
	if sess.ReplaySwapView() {
		t.Fatal("expected second ReplaySwapView to toggle back to false")
	}
}

func TestMsgShuffleSetCardClearsEmptySourceSlot(t *testing.T) {
	st := NewDuelState(nil, "Shuffle", "P1", "P2", 8000)
	st.MZone[0][0] = &FieldCard{Code: 12345, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceDownDefense}
	// Compat MSG_SHUFFLE_SET_CARD: [loc:u8][cnt:u8] + cnt*(srcLoc:4B) + cnt*(dstLoc:4B)
	payload := []byte{
		byte(LocMZone), 1,
		0, byte(LocMZone), 0, 0,
		0, byte(LocMZone), 2, 0,
	}
	st.ApplyMessage(MsgShuffleSetCard, payload, true)
	if st.MZone[0][0] != nil {
		t.Fatalf("source slot 0 still holds ghost duplicate: %+v", st.MZone[0][0])
	}
	if st.MZone[0][2] == nil || st.MZone[0][2].Seq != 2 {
		t.Fatalf("destination slot 2 missing moved card: %+v", st.MZone[0][2])
	}
}

func TestMsgStartResetsStaleBo3Fields(t *testing.T) {
	st := NewDuelState(nil, "Bo3", "P1", "P2", 8000)
	st.DisabledZones = 0xFF
	st.ImpermColumns = [5]bool{true, false, true, false, false}
	st.HintBanner = "stale"
	st.LastPrompt = Prompt{Kind: PromptSelectCard, Title: "stale"}

	payload := startPayload(0, true, 5, 8000, 40, 15, 40, 15)
	st.ApplyMessage(MsgStart, payload, true)

	if st.DisabledZones != 0 {
		t.Fatalf("DisabledZones not reset: %x", st.DisabledZones)
	}
	if st.ImpermColumns != [5]bool{} {
		t.Fatalf("ImpermColumns not reset: %v", st.ImpermColumns)
	}
	if st.HintBanner != "" || st.LastPrompt.Kind != PromptNone {
		t.Fatalf("stale hint/prompt survived MsgStart: hint=%q lastPrompt=%v", st.HintBanner, st.LastPrompt.Kind)
	}
}

func TestDuplicateMsgAttackSuppressesSecondAttackSFXAndMsgStartResumesBGM(t *testing.T) {
	st := NewDuelState(nil, "AttackSFX", "P1", "P2", 8000)
	var sfxs []string
	var bgms []string
	st.OnAudio = func(sfx, bgmHint string) {
		if sfx != "" {
			sfxs = append(sfxs, sfx)
		}
		if bgmHint != "" {
			bgms = append(bgms, bgmHint)
		}
	}

	// MsgStart should emit duel BGM hint so Bo3 Game 2/3 & rematches resume music after win/lose.
	st.ApplyMessage(MsgStart, startPayload(0, true, 5, 8000, 40, 15, 40, 15), true)
	if len(bgms) == 0 || bgms[len(bgms)-1] != "duel" {
		t.Fatalf("expected MsgStart to emit duel BGM hint, got %v", bgms)
	}

	st.MZone[0][0] = &FieldCard{Code: 89631139, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 3000}
	st.MZone[1][0] = &FieldCard{Code: 46986414, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack, ATK: 2500}

	// Compat MsgAttack: [attCon, attLoc, attSeq, 0, defCon, defLoc, defSeq, 0]
	atkPkt := []byte{0, byte(LocMZone), 0, 0, 1, byte(LocMZone), 0, 0}
	st.ApplyMessage(MsgAttack, atkPkt, true)
	// Duplicate MsgAttack for the same unresolved attack (e.g. Duel.CalculateDamage / replay re-emit)
	// must NOT trigger a second attack SFX.
	st.ApplyMessage(MsgAttack, atkPkt, true)
	if len(sfxs) != 1 || sfxs[0] != "attack" {
		t.Fatalf("expected exactly 1 attack SFX for duplicate MsgAttack, got %v", sfxs)
	}

	// After MsgBattle finishes the first attack, a second attack by the same monster plays SFX again.
	battlePkt := make([]byte, 26)
	battlePkt[0], battlePkt[1], battlePkt[2] = 0, byte(LocMZone), 0
	battlePkt[13], battlePkt[14], battlePkt[15] = 1, byte(LocMZone), 0
	st.ApplyMessage(MsgBattle, battlePkt, true)
	directPkt := []byte{0, byte(LocMZone), 0, 0, 0, 0, 0, 0}
	st.ApplyMessage(MsgAttack, directPkt, true)
	if len(sfxs) != 2 || sfxs[1] != "directattack" {
		t.Fatalf("expected second attack after MsgBattle to emit directattack SFX, got %v", sfxs)
	}
}

func TestSoloSessionRejectsRushVsOCGTCG(t *testing.T) {
	rushDeck := &data.Deck{Name: "Rush", Main: data.RushStarterDecks()[0].Main}
	stdMain := make([]uint32, 40)
	for i := range stdMain {
		stdMain[i] = 89631139
	}
	ocgDeck := &data.Deck{Name: "Blue-Eyes", Main: stdMain}

	if _, err := StartLocalSoloWithOptions(t.TempDir(), nil, nil, SoloOptions{
		PlayerDeck: rushDeck,
		BotDeck:    ocgDeck,
		Format:     "ocg",
	}, nil); err == nil {
		t.Fatal("expected StartLocalSoloWithOptions to reject Rush player deck in OCG format")
	}
	if _, err := StartLocalSoloWithOptions(t.TempDir(), nil, nil, SoloOptions{
		PlayerDeck: ocgDeck,
		BotDeck:    rushDeck,
		Format:     "rush",
	}, nil); err == nil {
		t.Fatal("expected StartLocalSoloWithOptions to reject OCG player deck in Rush format")
	}
}
