package duel

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestSyncSidecarDataToConfigUpdatesEvenWhenDstHasNewerMtime(t *testing.T) {
	root := t.TempDir()
	sidecarData := filepath.Join(root, "sidecars", "edopbot", "data")
	cfgDir := filepath.Join(root, "config")
	if err := os.MkdirAll(sidecarData, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate an updated zip-extracted source file with an older mtime than the stale config copy.
	srcFile := filepath.Join(sidecarData, "eval_weights.json")
	want := `{"version":2,"weights":[1.5]}`
	if err := os.WriteFile(srcFile, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(srcFile, oldTime, oldTime)

	dstFile := filepath.Join(cfgDir, "eval_weights.json")
	if err := os.WriteFile(dstFile, []byte(`{"version":1,"weights":[0.5]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	SyncSidecarDataToConfig(EdopbotPaths{
		BotExe:  filepath.Join(root, "sidecars", "edopbot", "edopbot.exe"),
		IndexDB: filepath.Join(cfgDir, "card_index_ygopro.db"),
	})

	got, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("synced eval_weights.json = %q, want %q", string(got), want)
	}
}

func TestBotBridgeStartHandEncodedInHostInfo(t *testing.T) {
	for _, core := range []CoreKind{CoreEDOPro, CoreYGOPro} {
		serverConn, clientConn := net.Pipe()
		gotHandCh := make(chan uint8, 1)
		errCh := make(chan error, 1)

		go func() {
			defer func() { errCh <- nil }()
			_ = writeFrame(clientConn, CTOSPlayerInfo, encodeUTF16Fixed("Bot", 20))
			join := make([]byte, 52)
			copy(join[8:48], encodeUTF16Fixed("pw", 20))
			_ = writeFrame(clientConn, CTOSJoinGame, join)
			for {
				proto, payload, err := readFrame(clientConn)
				if err != nil {
					errCh <- err
					return
				}
				if proto == STOCJoinGame {
					if len(payload) > 16 {
						gotHandCh <- payload[16]
					}
				}
				if proto == STOCHSPlayerChange {
					break
				}
			}
			_ = writeFrame(clientConn, CTOSHSReady, nil)
			for {
				proto, _, err := readFrame(clientConn)
				if err != nil {
					errCh <- err
					return
				}
				if proto == STOCSelectHand {
					break
				}
			}
			_ = writeFrame(clientConn, CTOSHandResult, []byte{2})
			_, _, _ = readFrame(clientConn) // consume stocHandResult on synchronous net.Pipe()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		bridge, err := NewBotBridgeFromConn(ctx, serverConn, BotBridgeConfig{
			Core:        core,
			StartLP:     8000,
			StartHand:   6,
			GoFirstMode: "first",
		}, "pw")
		cancel()
		if err != nil {
			t.Fatalf("core=%s handshake failed: %v", core, err)
		}
		bridge.Close()
		clientConn.Close()
		if got := <-gotHandCh; got != 6 {
			t.Fatalf("core=%s hostInfo start_hand = %d, want 6", core, got)
		}
	}
}

func TestBotBridgeDrainResponses(t *testing.T) {
	b := &BotBridge{
		respCh: make(chan []byte, 4),
		doneCh: make(chan struct{}),
	}
	b.respCh <- []byte{1, 0, 0, 0}
	b.respCh <- []byte{2, 0, 0, 0}
	b.DrainResponses()
	if len(b.respCh) != 0 {
		t.Fatalf("expected respCh empty after DrainResponses, got %d", len(b.respCh))
	}
}

func TestMaskOpponentPacketsForBot(t *testing.T) {
	// 1. Classic YGOPro MSG_UPDATE_DATA: face-down opponent card stripped to QUERY_POSITION only; face-up preserved.
	buildCompatBlock := func(code uint32, pos uint8, atk uint32) []byte {
		var b []byte
		b = binary.LittleEndian.AppendUint32(b, 20) // blockLen
		b = binary.LittleEndian.AppendUint32(b, 0x1|0x2|0x100)
		b = binary.LittleEndian.AppendUint32(b, code)
		b = binary.LittleEndian.AppendUint32(b, uint32(pos)<<24)
		b = binary.LittleEndian.AppendUint32(b, atk)
		return b
	}
	rawCompat := append(buildCompatBlock(10045474, uint8(PosFaceDownDefense), 0), buildCompatBlock(89631139, uint8(PosFaceUpAttack), 3000)...)
	maskedCompat := maskUpdateDataForOpponent(rawCompat, LocSZone, CoreYGOPro)
	st := NewDuelState(nil, "", "", "", 8000)
	st.RevealAll = true
	cards := st.parseCompatQueryList(1, LocSZone, maskedCompat)
	if len(cards) != 2 {
		t.Fatalf("expected 2 compat cards, got %d", len(cards))
	}
	if cards[0].Code != 0 || cards[0].Pos != PosFaceDownDefense {
		t.Fatalf("expected face-down compat card masked (code=0, pos=FaceDownDef), got code=%d pos=%d", cards[0].Code, cards[0].Pos)
	}
	if cards[1].Code != 89631139 || cards[1].ATK != 3000 {
		t.Fatalf("expected face-up compat card preserved, got code=%d atk=%d", cards[1].Code, cards[1].ATK)
	}

	// 2. Native EDOPro TLV MSG_UPDATE_DATA: face-down card stripped to qPosition + qEnd.
	var tlvBody []byte
	appendTLV := func(tag uint32, val *uint32) {
		if val == nil {
			tlvBody = binary.LittleEndian.AppendUint16(tlvBody, 4)
			tlvBody = binary.LittleEndian.AppendUint32(tlvBody, tag)
			return
		}
		tlvBody = binary.LittleEndian.AppendUint16(tlvBody, 8)
		tlvBody = binary.LittleEndian.AppendUint32(tlvBody, tag)
		tlvBody = binary.LittleEndian.AppendUint32(tlvBody, *val)
	}
	c1, p1 := uint32(10045474), uint32(PosFaceDownDefense)
	appendTLV(0x1, &c1)
	appendTLV(0x2, &p1)
	appendTLV(0x80000000, nil)
	c2, p2 := uint32(89631139), uint32(PosFaceUpAttack)
	appendTLV(0x1, &c2)
	appendTLV(0x2, &p2)
	appendTLV(0x80000000, nil)
	rawNative := binary.LittleEndian.AppendUint32(nil, uint32(len(tlvBody)))
	rawNative = append(rawNative, tlvBody...)
	maskedNative := maskUpdateDataForOpponent(rawNative, LocMZone, CoreEDOPro)
	bodyLen := int(binary.LittleEndian.Uint32(maskedNative[0:4]))
	if bodyLen != len(maskedNative)-4 {
		t.Fatalf("native TLV length prefix mismatch: %d vs %d", bodyLen, len(maskedNative)-4)
	}
	nativeCards := st.parseNativeTLVList(1, LocMZone, maskedNative[4:])
	if len(nativeCards) != 2 || nativeCards[0].Code != 0 || nativeCards[0].Pos != PosFaceDownDefense || nativeCards[1].Code != 89631139 {
		t.Fatalf("unexpected masked native TLV cards: %+v / %+v", nativeCards[0], nativeCards[1])
	}

	// 3. MsgSet: masks opponent's code, preserves bot's own code.
	setOpp := make([]byte, 8)
	binary.LittleEndian.PutUint32(setOpp[0:4], 10045474)
	setOpp[4] = 0 // opponent (botTeam = 1)
	if got := binary.LittleEndian.Uint32(maskSetForOpponent(setOpp, 1)[0:4]); got != 0 {
		t.Fatalf("expected opponent MsgSet code masked to 0, got %d", got)
	}
	setSelf := append([]byte(nil), setOpp...)
	setSelf[4] = 1
	if got := binary.LittleEndian.Uint32(maskSetForOpponent(setSelf, 1)[0:4]); got != 10045474 {
		t.Fatalf("expected bot's own MsgSet code preserved, got %d", got)
	}

	// 4. MsgMove: hidden hand->face-down SZone masks code; public hand->GY keeps code.
	moveHidden := make([]byte, 16)
	binary.LittleEndian.PutUint32(moveHidden[0:4], 10045474)
	moveHidden[4], moveHidden[5], moveHidden[7] = 0, uint8(LocHand), uint8(PosFaceDownAttack)
	moveHidden[8], moveHidden[9], moveHidden[11] = 0, uint8(LocSZone), uint8(PosFaceDownDefense)
	if got := binary.LittleEndian.Uint32(maskMoveForOpponentCore(moveHidden, 1, CoreYGOPro)[0:4]); got != 0 {
		t.Fatalf("expected hidden MsgMove code masked to 0, got %d", got)
	}
	movePublic := append([]byte(nil), moveHidden...)
	movePublic[9], movePublic[11] = uint8(LocGrave), uint8(PosFaceUpAttack)
	if got := binary.LittleEndian.Uint32(maskMoveForOpponentCore(movePublic, 1, CoreYGOPro)[0:4]); got != 10045474 {
		t.Fatalf("expected public MsgMove to GY code preserved, got %d", got)
	}

	// 5. MsgShuffleHand: masks opponent hand codes.
	shuf := []byte{0, 2, 1, 2, 3, 4, 5, 6, 7, 8}
	maskedShuf := maskShuffleHandForOpponentCore(shuf, CoreYGOPro)
	if binary.LittleEndian.Uint32(maskedShuf[2:6]) != 0 || binary.LittleEndian.Uint32(maskedShuf[6:10]) != 0 {
		t.Fatalf("expected MsgShuffleHand codes zeroed, got %x", maskedShuf)
	}
}

type queryTrackingEngine struct {
	mockDuelEngine
	queries []struct {
		team uint8
		loc  uint32
	}
	processSteps int
	humanAtStep  int
}

func (e *queryTrackingEngine) QueryLocationRaw(rawTeam uint8, loc uint32, _ uint32) []byte {
	e.queries = append(e.queries, struct {
		team uint8
		loc  uint32
	}{rawTeam, loc})
	// Return a minimal empty compat block so SendUpdateData fires.
	return []byte{4, 0, 0, 0}
}

func (e *queryTrackingEngine) Process() int {
	e.processSteps++
	if e.humanAtStep > 0 && e.processSteps >= e.humanAtStep {
		return OCG_DUEL_STATUS_AWAITING
	}
	return OCG_DUEL_STATUS_CONTINUE
}

func (e *queryTrackingEngine) PopMessages() []RawPacket {
	if e.humanAtStep > 0 && e.processSteps >= e.humanAtStep {
		// Minimal compat MSG_SELECT_IDLECMD for player 0 with CanEP=1.
		return []RawPacket{{Type: MsgSelectIdleCmd, Data: []byte{0, 0, 0, 0, 0, 0, 0, 0, 1, 0}}}
	}
	return nil
}

func TestForwardToBridgeSuppressesRetryAndConfirmAndRefreshesGYOnChain(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	received := make(chan []byte, 32)
	go func() {
		for {
			proto, payload, err := readFrame(clientConn)
			if err != nil {
				return
			}
			if proto == STOCGameMsg {
				received <- payload
			}
		}
	}()

	eng := &queryTrackingEngine{}
	bridge := &BotBridge{conn: serverConn, doneCh: make(chan struct{}), respCh: make(chan []byte, 4), BotTeam: 1}
	sess := &Session{
		CoreKind:  CoreYGOPro,
		State:     NewDuelState(nil, "", "", "", 8000),
		native:    eng,
		botBridge: bridge,
	}

	// 1. MsgRetry must NOT be forwarded.
	sess.forwardToBridgeLocked(bridge, RawPacket{Type: MsgRetry}, true, 1)
	// 2. Opponent-only MsgConfirmCards (viewer=0, botTeam=1) must NOT be forwarded.
	sess.forwardToBridgeLocked(bridge, RawPacket{Type: MsgConfirmCards, Data: []byte{0, 0, 1, 1, 0, 0, 0, 0, 2, 0}}, false, 0)
	// 3. MsgSelectChain for botTeam=1 MUST refresh GY, Removed, and bot Extra, and forward the chain prompt.
	sess.forwardToBridgeLocked(bridge, RawPacket{Type: MsgSelectChain, Data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}}, true, 1)

	sawChain := false
	sawRetry := false
	sawConfirm := false
	deadline := time.After(2 * time.Second)
	for !sawChain {
		select {
		case msg := <-received:
			if len(msg) == 0 {
				continue
			}
			switch msg[0] {
			case MsgRetry:
				sawRetry = true
			case MsgConfirmCards:
				sawConfirm = true
			case MsgSelectChain:
				sawChain = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for MsgSelectChain")
		}
	}
	if sawRetry {
		t.Fatal("MsgRetry must not be forwarded to edopbot")
	}
	if sawConfirm {
		t.Fatal("human-only MsgConfirmCards must not be forwarded to edopbot")
	}
	var sawGrave, sawRemoved, sawExtra bool
	for _, q := range eng.queries {
		if q.loc == LocGrave {
			sawGrave = true
		}
		if q.loc == LocRemoved {
			sawRemoved = true
		}
		if q.loc == LocExtra && q.team == 1 {
			sawExtra = true
		}
	}
	if !sawGrave || !sawRemoved || !sawExtra {
		t.Fatalf("expected GY/Removed/Extra refresh on MsgSelectChain, got grave=%v removed=%v extra=%v", sawGrave, sawRemoved, sawExtra)
	}
}

func TestPumpLocalContinuesBeyond400StepsInNormalSolo(t *testing.T) {
	eng := &queryTrackingEngine{humanAtStep: 450}
	st := NewDuelState(nil, "Long Combo", "Player", "Bot", 8000)
	st.CompatMode = true
	sess := &Session{
		Mode:   "solo",
		State:  st,
		native: eng,
		stopCh: make(chan struct{}),
	}
	sess.pumpLocal()
	if eng.processSteps != 450 {
		t.Fatalf("expected pumpLocal to continue past 400 steps to step 450, stopped at %d", eng.processSteps)
	}
	if st.ActivePrompt.Kind != PromptIdleCmd {
		t.Fatalf("expected human IdleCmd prompt at step 450, got %v", st.ActivePrompt.Kind)
	}
}

func TestTrimCompetitiveStaplesWithBanlistRespectsLimits(t *testing.T) {
	const limitedCard uint32 = 1001
	const semiCard uint32 = 1002
	const unlimitedBase uint32 = 2000

	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			CardAshBlossom:   {ID: CardAshBlossom, Name: "Ash", Type: data.TypeMonster},
			CardMaxxC:        {ID: CardMaxxC, Name: "Maxx C", Type: data.TypeMonster},
			CardImpermanence: {ID: CardImpermanence, Name: "Imperm", Type: data.TypeTrap},
			limitedCard:      {ID: limitedCard, Name: "Limited Starter", Type: data.TypeSpell},
			semiCard:         {ID: semiCard, Name: "Semi Extender", Type: data.TypeMonster},
		},
	}
	deck := &data.Deck{Name: "BanlistTest"}
	for i := 0; i < 3; i++ {
		deck.Main = append(deck.Main, CardAshBlossom, CardMaxxC, CardImpermanence)
	}
	deck.Main = append(deck.Main, limitedCard, semiCard, semiCard)
	for i := 0; i < 28; i++ {
		code := unlimitedBase + uint32(i)
		db.Cards[code] = &data.Card{ID: code, Name: "Engine", Type: data.TypeMonster}
		deck.Main = append(deck.Main, code)
	}
	list := &data.Banlist{
		Name: "TestList",
		Limits: map[uint32]int{
			limitedCard: 1,
			semiCard:    2,
		},
	}

	trimmed, removed := TrimCompetitiveStaplesWithBanlist(deck, db, list)
	if removed != 9 {
		t.Fatalf("removed = %d, want 9", removed)
	}
	if len(trimmed.Main) < 40 {
		t.Fatalf("trimmed len = %d, want >= 40", len(trimmed.Main))
	}
	if err := CheckSoloBanlist("Opponent", trimmed, db, list); err != nil {
		t.Fatalf("TrimCompetitiveStaplesWithBanlist produced banlist-illegal deck: %v", err)
	}
}

func TestBotSelectPositionUsesEffectCodeFromApplyMessage(t *testing.T) {
	const wallCode uint32 = 1000002
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			wallCode: {ID: wallCode, Name: "Defensive Wall", Type: data.TypeMonster | data.TypeEffect, ATK: 0, DEF: 2100},
		},
	}
	st := NewDuelState(db, "", "P0", "P1", 8000)
	// Real MsgSelectPosition wire bytes: [player:u8][code:u32][positions:u8]
	payload := make([]byte, 6)
	payload[0] = 1
	binary.LittleEndian.PutUint32(payload[1:5], wallCode)
	payload[5] = uint8(PosFaceUpAttack | PosFaceUpDefense)
	st.ApplyMessage(MsgSelectPosition, payload, true)

	got := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if got != uint32(PosFaceUpDefense) {
		t.Fatalf("expected 0/2100 monster to choose FaceUpDefense (%d) via EffectCode, got %d", PosFaceUpDefense, got)
	}
}

func TestBotSelectUnselectPreservesSelectHint(t *testing.T) {
	const bossCode uint32 = 84815190
	const fodderCode uint32 = 1000001
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			bossCode:   {ID: bossCode, Name: "Baronne", Type: data.TypeMonster | data.TypeSynchro, ATK: 3000, DEF: 2400},
			fodderCode: {ID: fodderCode, Name: "Fodder", Type: data.TypeMonster, ATK: 500, DEF: 500},
		},
	}
	st := NewDuelState(db, "", "P0", "P1", 8000)
	st.CompatMode = true
	// Emit HINT_SELECTMSG = 500 (Tribute/Cost) followed by compat MSG_SELECT_UNSELECT_CARD.
	hintPkt := []byte{3, 0, 0xf4, 0x01, 0, 0} // hintType=3, player=0, desc=500 (u32 compat)
	st.ApplyMessage(MsgHint, hintPkt, true)
	unsel := []byte{
		0, // player
		0, // finishable
		0, // cancelable
		1, // min
		1, // max
		2, // cnt1 (unselected)
	}
	unsel = binary.LittleEndian.AppendUint32(unsel, bossCode)
	unsel = append(unsel, 0, uint8(LocMZone), 0, uint8(PosFaceUpAttack))
	unsel = binary.LittleEndian.AppendUint32(unsel, fodderCode)
	unsel = append(unsel, 0, uint8(LocMZone), 1, uint8(PosFaceUpAttack))
	unsel = append(unsel, 0) // cnt2 (selected)
	st.ApplyMessage(MsgSelectUnselect, unsel, true)

	if st.ActivePrompt.SelectHint != 500 {
		t.Fatalf("expected PromptSelectUnselect.SelectHint=500, got %d", st.ActivePrompt.SelectHint)
	}
	resp := computeBotResponse(st, 0)
	// Compat unselect response: [count=1, idx=1 (fodder)]
	if len(resp) != 2 || resp[0] != 1 || resp[1] != 1 {
		t.Fatalf("expected cost-intent unselect to pick weak fodder (idx=1), got %v", resp)
	}
}

func TestBotSelectCardNativeCoreSeesOwnHandWithoutLeakingToUI(t *testing.T) {
	const bossCode uint32 = 84815190
	const fodderCode uint32 = 1000001
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			bossCode:   {ID: bossCode, Name: "Baronne", Type: data.TypeMonster | data.TypeSynchro, ATK: 3000, DEF: 2400},
			fodderCode: {ID: fodderCode, Name: "Fodder", Type: data.TypeMonster, ATK: 500, DEF: 500},
		},
	}
	st := NewDuelState(db, "", "Human", "Bot", 8000)
	st.CompatMode = false
	// Emit HINT_SELECTMSG = 501 (Discard cost) for bot (player 1), then native EDOPro MSG_SELECT_CARD from bot's hand.
	hintPkt := make([]byte, 10)
	hintPkt[0] = 3
	hintPkt[1] = 1
	binary.LittleEndian.PutUint64(hintPkt[2:10], 501)
	st.ApplyMessage(MsgHint, hintPkt, false)

	var p []byte
	p = append(p, 1, 0)                        // rp=1, cancelable=0
	p = binary.LittleEndian.AppendUint32(p, 1) // min
	p = binary.LittleEndian.AppendUint32(p, 1) // max
	p = binary.LittleEndian.AppendUint32(p, 2) // cnt
	for seq, code := range []uint32{bossCode, fodderCode} {
		p = binary.LittleEndian.AppendUint32(p, code)
		p = append(p, 1, uint8(LocHand))
		p = binary.LittleEndian.AppendUint32(p, uint32(seq))
		p = binary.LittleEndian.AppendUint32(p, PosFaceDownAttack)
	}
	st.ApplyMessage(MsgSelectCard, p, false)

	// UI-facing Code must stay masked to 0 when PeekOpponentHand is off.
	for i, ch := range st.ActivePrompt.Cards {
		if ch.Code != 0 {
			t.Fatalf("expected UI-facing Code=0 for opponent hand card %d, got %d", i, ch.Code)
		}
	}
	// Fallback bot should still discard fodder (index 1) rather than boss (index 0).
	resp := computeBotResponse(st, 0)
	if len(resp) < 8 || binary.LittleEndian.Uint32(resp[4:8]) != 1 {
		t.Fatalf("expected bot discard under EDOPro core to pick fodder (idx=1), got %x", resp)
	}
}

func TestBotBattleReviewLethalThroughBlockerAndMultiBlockerSuicide(t *testing.T) {
	// 1. Lethal through a face-up ATK blocker: 3000 ATK vs 1000 ATK when opp LP=1500 -> must NOT pass!
	st := NewDuelState(nil, "", "", "", 8000)
	st.LP[1] = 1500
	st.MZone[0][0] = &FieldCard{ATK: 3000, Pos: PosFaceUpAttack}
	st.MZone[1][0] = &FieldCard{ATK: 1000, Pos: PosFaceUpAttack}
	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		CanM2:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Con: 0, Loc: LocMZone, Seq: 0, Direct: false},
		},
	}
	var b botAttack
	passM2 := binary.LittleEndian.AppendUint32(nil, 2)
	got := b.review(st, passM2, true)
	if binary.LittleEndian.Uint32(got) != (0<<16 | 1) {
		t.Fatalf("expected battle review to catch lethal through ATK blocker, got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// 2. Multi-blocker suicide: opp has TWO 3000 ATK monsters; bot commits 500 ATK suicide -> pass to M2.
	st.LP[1] = 8000
	st.MZone[0][0] = &FieldCard{ATK: 500, Pos: PosFaceUpAttack}
	st.MZone[1][0] = &FieldCard{ATK: 3000, Pos: PosFaceUpAttack}
	st.MZone[1][1] = &FieldCard{ATK: 2800, Pos: PosFaceUpAttack}
	suicide := binary.LittleEndian.AppendUint32(nil, 0<<16|1)
	got = b.review(st, suicide, true)
	if binary.LittleEndian.Uint32(got) != 2 {
		t.Fatalf("expected multi-blocker suicide guard to pass to M2 (2), got 0x%x", binary.LittleEndian.Uint32(got))
	}
}

func TestBotFallbackAttackTargetHint549AndReposition(t *testing.T) {
	// 1. Attack target hint 549 must pick weakest opponent ATK monster (idx=1, 500 ATK) over 3000 ATK boss (idx=0).
	st := NewDuelState(nil, "", "P0", "P1", 8000)
	st.CompatMode = true
	st.MZone[1][0] = &FieldCard{Code: 10, ATK: 3000, Pos: PosFaceUpAttack}
	st.MZone[1][1] = &FieldCard{Code: 20, ATK: 500, Pos: PosFaceUpAttack}
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 549,
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: 10, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack},
			{Index: 1, Code: 20, Con: 1, Loc: LocMZone, Seq: 1, Pos: PosFaceUpAttack},
		},
	}
	resp := computeBotResponse(st, 0)
	if !bytes.Equal(resp, encodeCardSelection([]int{1}, true)) {
		t.Fatalf("expected hint 549 fallback to pick weakest opponent monster (idx=1), got %x", resp)
	}

	// 2. IdleCmd Reposition (Category 2): switch 2500 ATK DEF monster to ATK when CanBP is true.
	st.MZone[0][0] = &FieldCard{Code: 30, ATK: 2500, DEF: 2000, Pos: PosFaceUpDefense}
	st.MZone[1][0] = nil
	st.MZone[1][1] = nil
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		CanBP:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 2, Index: 0, Code: 30, Con: 0, Loc: LocMZone, Seq: 0, Label: "Change Position"},
		},
	}
	idleResp := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if idleResp != (0<<16 | 2) {
		t.Fatalf("expected IdleCmd to reposition 2500 ATK DEF monster to ATK (cat=2), got 0x%x", idleResp)
	}
}

func TestSetTakeOverOpponentHandsBackToLiveBotBridge(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	// Mock edopbot replying with End Phase (7) when handed the saved IdleCmd prompt.
	go func() {
		for {
			proto, payload, err := readFrame(clientConn)
			if err != nil {
				return
			}
			if proto == STOCGameMsg && len(payload) > 0 && payload[0] == MsgSelectIdleCmd {
				var resp [4]byte
				binary.LittleEndian.PutUint32(resp[:], 7)
				_ = writeFrame(clientConn, CTOSResponse, resp[:])
				return
			}
		}
	}()

	eng := &queryTrackingEngine{humanAtStep: 1}
	st := NewDuelState(nil, "", "Human", "EDOPBot", 8000)
	st.CompatMode = true
	st.TakeOverOpponent = true
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, Player: 1, CanEP: true}
	bridge := &BotBridge{conn: serverConn, doneCh: make(chan struct{}), respCh: make(chan []byte, 4), BotTeam: 1}
	go bridge.readLoop(serverConn)

	sess := &Session{
		Mode:                "solo",
		CoreKind:            CoreYGOPro,
		State:               st,
		native:              eng,
		botBridge:           bridge,
		stopCh:              make(chan struct{}),
		lastOppPromptPkt:    RawPacket{Type: MsgSelectIdleCmd, Data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 0}},
		lastOppPromptPlayer: 1,
	}

	sess.SetTakeOverOpponent(false)
	if len(eng.responses) == 0 || binary.LittleEndian.Uint32(eng.responses[0]) != 7 {
		t.Fatalf("expected SetTakeOverOpponent(false) to use EDOPBot's response (7), got %v", eng.responses)
	}
}
