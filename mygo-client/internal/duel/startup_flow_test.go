package duel

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestFieldSpellReplacementKeepsActiveChainCardArt(t *testing.T) {
	const oldFieldCode = uint32(62265044) // Dragon Ravine
	const newFieldCode = uint32(50045299) // Secret Village of the Spellcasters

	st := NewDuelState(nil, "Field Spell Test", "Player", "Opponent", 8000)
	st.SZone[0][5] = &FieldCard{Code: oldFieldCode, Con: 0, Loc: LocSZone, Seq: 5, Pos: PosFaceUpAttack}
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: oldFieldCode, Con: 0, Loc: LocSZone, Seq: 5, Name: "Dragon Ravine", Solving: true}}

	if needs, _ := st.ApplyMessage(MsgMove, nativeMovePayload(oldFieldCode,
		0, LocSZone, 5, PosFaceUpAttack,
		0, LocGrave, 0, PosFaceUpAttack,
		1), false); needs {
		t.Fatal("field spell move unexpectedly requested a response")
	}
	st.Hand[0] = []*FieldCard{{Code: newFieldCode, Con: 0, Loc: LocHand, Seq: 0, Pos: PosFaceUpAttack}}
	if needs, _ := st.ApplyMessage(MsgMove, nativeMovePayload(newFieldCode,
		0, LocHand, 0, PosFaceUpAttack,
		0, LocSZone, 5, PosFaceUpAttack,
		0), false); needs {
		t.Fatal("replacement field spell move unexpectedly requested a response")
	}

	field := st.SZone[0][5]
	if field == nil || field.Code != newFieldCode || !field.IsFaceUp() {
		t.Fatalf("field slot did not show the replacement spell: %+v", field)
	}
	if len(st.ChainStack) != 1 || st.ChainStack[0].Code != oldFieldCode || !st.ChainStack[0].Solving {
		t.Fatalf("resolving field spell art was lost from the chain: %+v", st.ChainStack)
	}
}

func nativeMovePayload(code uint32, fromCon uint8, fromLoc uint32, fromSeq int, fromPos uint32, toCon uint8, toLoc uint32, toSeq int, toPos, reason uint32) []byte {
	payload := make([]byte, 4+10+10+4)
	binary.LittleEndian.PutUint32(payload[:4], code)
	writeLoc := func(off int, con uint8, loc uint32, seq int, pos uint32) {
		payload[off] = con
		payload[off+1] = uint8(loc)
		binary.LittleEndian.PutUint32(payload[off+2:off+6], uint32(seq))
		binary.LittleEndian.PutUint32(payload[off+6:off+10], pos)
	}
	writeLoc(4, fromCon, fromLoc, fromSeq, fromPos)
	writeLoc(14, toCon, toLoc, toSeq, toPos)
	binary.LittleEndian.PutUint32(payload[24:28], reason)
	return payload
}

func TestNativeRockPaperScissorsMessageCreatesPrompt(t *testing.T) {
	st := NewDuelState(nil, "RPS Test", "Player", "Opponent", 8000)
	needs, player := st.ApplyMessage(MsgRockPaperScissors, []byte{0}, false)
	if !needs || player != 0 || st.ActivePrompt.Kind != PromptRPS {
		t.Fatalf("native RPS message = needs %v player %d prompt %v; want response for player 0", needs, player, st.ActivePrompt.Kind)
	}
}

func TestOnlineRPSHandshakeSendsHandAndTurnOrder(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	updates := make(chan struct{}, 16)
	deck := &data.Deck{Name: "RPS fixture", Main: []uint32{89631139}}
	addr := listener.Addr().(*net.TCPAddr)
	sess, err := StartOnline(nil, "RPS Test", "127.0.0.1", addr.Port, 7, "", false, "Player", deck, func() {
		select {
		case updates <- struct{}{}:
		default:
		}
	}, nil, 0)
	if err != nil {
		t.Fatalf("StartOnline: %v", err)
	}
	defer sess.Close()

	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := server.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if proto, _ := readNetPacket(t, server); proto != CTOSPlayerInfo {
		t.Fatalf("first client packet = %#x, want CTOS_PLAYER_INFO", proto)
	}
	if proto, _ := readNetPacket(t, server); proto != CTOSJoinGame {
		t.Fatalf("second client packet = %#x, want CTOS_JOIN_GAME", proto)
	}

	waitPrompt := func(want PromptKind) {
		t.Helper()
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		for {
			select {
			case <-updates:
				sess.mu.Lock()
				got := sess.State.ActivePrompt.Kind

				sess.mu.Unlock()
				if got == want {
					return
				}
			case <-timer.C:
				sess.mu.Lock()
				got := sess.State.ActivePrompt.Kind
				sess.mu.Unlock()
				t.Fatalf("prompt = %v, want %v", got, want)
			}
		}
	}

	for _, choice := range []uint8{2, 3, 1} { // Rock, Paper, Scissors
		writeNetPacket(t, server, STOCSelectHand, nil)
		waitPrompt(PromptRPS)
		sess.SendRPS(0)
		sess.SendRPS(choice)
		sess.SendRPS(choice) // redraws must not submit a second choice
		proto, payload := readNetPacket(t, server)
		if proto != CTOSHandResult || len(payload) != 1 || payload[0] != choice {
			t.Fatalf("RPS response = (%#x, %v), want CTOS_HAND_RESULT [%d]", proto, payload, choice)
		}
		if choice != 1 {
			writeNetPacket(t, server, STOCHandResult, []byte{choice, choice})
		}
	}

	writeNetPacket(t, server, STOCHandResult, []byte{1, 3})
	writeNetPacket(t, server, STOCSelectTP, nil)
	waitPrompt(PromptSelectTP)
	sess.SendTP(false)
	proto, payload := readNetPacket(t, server)
	if proto != CTOSTPResult || len(payload) != 1 || payload[0] != 0 {
		t.Fatalf("turn-order response = (%#x, %v), want CTOS_TP_RESULT [0]", proto, payload)
	}
	start := append([]byte{MsgStart}, startPayload(1, false, 0, 8000, 40, 0, 40, 0)...)
	checkGame := func(known, won bool) {
		t.Helper()
		writeNetPacket(t, server, STOCGameMsg, start)
		writeNetPacket(t, server, STOCGameMsg, []byte{MsgRockPaperScissors, 1})
		waitPrompt(PromptRPS)
		sess.mu.Lock()
		gotKnown, gotWon := sess.State.CoinKnown, sess.State.WonCoin
		sess.mu.Unlock()
		if gotKnown != known || gotWon != won {
			t.Fatalf("opening outcome known=%v won=%v, want %v/%v", gotKnown, gotWon, known, won)
		}
		sess.SendRPS(2)
		proto, payload := readNetPacket(t, server)
		if proto != CTOSResponse || len(payload) != 4 || binary.LittleEndian.Uint32(payload) != 2 {
			t.Fatalf("in-game RPS used lobby protocol: %d %x", proto, payload)
		}
	}
	checkGame(true, true)
	checkGame(false, false)
	writeNetPacket(t, server, STOCSelectHand, nil)
	waitPrompt(PromptRPS)
	sess.SendRPS(2)
	readNetPacket(t, server)
	writeNetPacket(t, server, STOCHandResult, []byte{2, 3})
	checkGame(true, false)
}

func TestBotRPSUsesAllThreeHands(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	st.ApplyMessage(MsgRockPaperScissors, []byte{1}, false)
	var seen [4]bool
	for i := range 256 {
		v := binary.LittleEndian.Uint32(computeBotResponse(st, i))
		if v < 1 || v > 3 {
			t.Fatalf("invalid RPS answer %d", v)
		}
		seen[v] = true
	}
	if !seen[1] || !seen[2] || !seen[3] || st.CoinKnown {
		t.Fatalf("hands %v, opening result known=%v", seen, st.CoinKnown)
	}
}

func TestLocalSoloStartingTeamsHonorsRandomTurnOrder(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mode     string
		random   uint8
		player   uint8
		opponent uint8
	}{
		{name: "first", mode: "first", player: 0, opponent: 1},
		{name: "second", mode: "second", player: 1, opponent: 0},
		{name: "random player first", mode: "rps", random: 0, player: 0, opponent: 1},
		{name: "random opponent first", mode: "rps", random: 1, player: 1, opponent: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			player, opponent := localSoloTeams(tc.mode, tc.random)
			if player != tc.player || opponent != tc.opponent {
				t.Fatalf("localSoloTeams(%q, %d) = (%d, %d), want (%d, %d)", tc.mode, tc.random, player, opponent, tc.player, tc.opponent)
			}
		})
	}
}
