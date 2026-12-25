package duel

import (
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestReplayClassicStatsAndPerspective(t *testing.T) {
	// The player at the bottom went second. Classic START carries an extra
	// rules byte; the two DRAW packets have one-byte counts and 4-byte IDs.
	packets := []RawPacket{
		{MsgStart, []byte{1, 5, 0x40, 0x1f, 0, 0, 0x40, 0x1f, 0, 0, 45, 0, 12, 0, 40, 0, 15, 0}},
		{MsgDraw, []byte{0, 2, 0, 0, 0, 0, 0, 0, 0, 0}},
		{MsgDraw, []byte{1, 2, 42, 0, 0, 0, 43, 0, 0, 0}},
		{MsgNewTurn, []byte{0}},
		{MsgNewPhase, []byte{byte(PhaseMain1), 0}},
		{MsgMove, []byte{42, 0, 0, 0, 1, byte(LocHand), 0, 1, 1, byte(LocMZone), 3, 1, 0, 0, 0, 0}},
		{MsgChaining, []byte{42, 0, 0, 0, 1, byte(LocMZone), 3, 1, 0, 0, 0, 0}},
		{MsgChainSolving, []byte{1}}, {MsgChainEnd, nil},
		{MsgPayLPCost, []byte{0, 0xe8, 3, 0, 0}},
		{MsgNewTurn, []byte{1}},
		{MsgDamage, []byte{1, 0x40, 0x1f, 0, 0}}, {MsgWin, []byte{0, 1}},
	}
	path := filepath.Join(t.TempDir(), "classic.yrpX")
	if err := SaveYRPX(path, "Bottom", "Top", packets); err != nil {
		t.Fatal(err)
	}
	rf, err := LoadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Mode: "replay", ReplayFile: rf, State: NewDuelState(nil, "", "Bottom", "Top", 8000)}
	s.ReplayRestart()
	checkOpening := func() {
		t.Helper()
		st := s.State
		if st.LP != [2]int{8000, 8000} || st.DeckCount != [2]int{38, 43} || st.ExtraCount != [2]int{15, 12} || len(st.Hand[0]) != 2 || len(st.Hand[1]) != 2 || st.Hand[0][0].Code != 42 || !st.CompatMode || st.LocalPlayer != 1 {
			t.Fatalf("opening LP=%v decks=%v extra=%v hands=%d/%d seat=%d compat=%t", st.LP, st.DeckCount, st.ExtraCount, len(st.Hand[0]), len(st.Hand[1]), st.LocalPlayer, st.CompatMode)
		}
	}
	checkEnd := func() {
		t.Helper()
		st := s.State
		sum := ComputeMatchSummary(st, false)
		if st.LP != [2]int{0, 7000} || sum.Winner != 1 || sum.TotalTurns != 2 || sum.Players[0].FinalLP != 0 || sum.Players[1].FinalLP != 7000 || sum.Players[0].DamageDealt != 0 || sum.Players[1].DamageDealt != 8000 || sum.Players[0].Draws != 2 || sum.Players[0].Chains != 1 || sum.Players[1].ExtraLeft != 12 {
			t.Fatalf("bad summary: %+v", sum)
		}
		if fc := st.MZone[0][3]; fc == nil || fc.Code != 42 || len(st.Hand[0]) != 1 {
			t.Fatal("move lost or assigned to wrong side")
		}
	}
	checkOpening()
	if m := s.ReplayTurnMarkers(); len(m) != 2 || m[0].Player != 1 || m[1].Player != 0 {
		t.Fatalf("turn markers %+v", m)
	}
	if r := s.ReplayComboRoadmap(); len(r) != 2 || r[0].TurnPlayer != 1 || r[0].Steps[0].Player != 0 || r[1].DamageDealt != [2]int{0, 8000} || r[1].Steps[0].Player != 1 {
		t.Fatalf("roadmap %+v", r)
	}
	if h := s.ReplayHighlights(); len(h) != 1 || h[0].Kind != "otk" {
		t.Fatalf("highlights %+v", h)
	}
	for s.ReplayIdx < len(packets) {
		s.ReplayStep()
	}
	checkEnd()
	s.ReplayJumpTo(0)
	checkOpening()
	s.ReplayStepTurn()
	s.ReplayJumpTo(len(packets))
	checkEnd()
	s.ReplayRestart()
	checkOpening()
	s.ReplayJumpToTurn(2)
	s.ReplayStepTurn()
	checkEnd()
}

func TestReplayNativeLengthPrefixedExtraDeck(t *testing.T) {
	var cards []byte
	for i := range 15 {
		cards = binary.LittleEndian.AppendUint16(cards, 8)
		cards = binary.LittleEndian.AppendUint32(cards, 1)
		cards = binary.LittleEndian.AppendUint32(cards, uint32(101+i))
		cards = binary.LittleEndian.AppendUint16(cards, 4)
		cards = binary.LittleEndian.AppendUint32(cards, 0x80000000)
	}
	update := binary.LittleEndian.AppendUint32([]byte{1, byte(LocExtra)}, uint32(len(cards)))
	pkts := []RawPacket{{MsgStart, []byte{0, 0xa0, 15, 0, 0, 0xa0, 15, 0, 0, 40, 0, 15, 0, 40, 0, 15, 0}}, {MsgUpdateData, append(update, cards...)}, {MsgNewTurn, []byte{0}}}
	path := filepath.Join(t.TempDir(), "native.yrpX")
	if err := SaveYRPX(path, "A", "B", pkts); err != nil {
		t.Fatal(err)
	}
	rf, err := LoadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{ReplayFile: rf, State: NewDuelState(nil, "", "A", "B", 8000)}
	s.ReplayRestart()
	if s.State.ExtraCount[1] != 15 || len(s.State.Extra[1]) != 15 || s.State.Extra[1][14].Code != 115 {
		t.Fatalf("native extra count %v, decoded %d", s.State.ExtraCount, len(s.State.Extra[1]))
	}
	if rf.IsCompatStream || rf.StartLP != 4000 || s.State.LP != [2]int{4000, 4000} {
		t.Fatal("wrong native starting LP or format")
	}
}

func TestReplayLongHistoryAndNoResult(t *testing.T) {
	rf := &ReplayFile{StartLP: 4000, Packets: []RawPacket{
		{MsgNewTurn, []byte{0}}, {MsgAttack, make([]byte, 20)},
		{MsgNewTurn, []byte{1}}, {MsgNewTurn, []byte{0}},
	}}
	for range 210 {
		rf.Packets = append(rf.Packets, RawPacket{MsgDamage, []byte{0, 1, 0, 0, 0}})
	}
	s := &Session{State: NewDuelState(nil, "", "Bottom", "Top", 8000), ReplayFile: rf}
	s.ReplayRestart()
	s.ReplayJumpToTurn(3)
	s.ReplayRewindTurn()
	if s.State.Turn != 2 {
		t.Fatal("turn rewind skipped the previous marker")
	}
	s.ReplayJumpTo(len(rf.Packets))
	sum := ComputeMatchSummary(s.State, false)
	if sum.StartLP != 4000 || sum.Players[1].DamageDealt != 210 || sum.Players[0].Attacks != 1 || sum.Players[0].FinalLP != 3790 {
		t.Fatalf("lost earlier events: %+v", sum)
	}
	if sum.Winner != -1 || sum.WinReasonText != "" || s.State.ActivePrompt.Kind != PromptGameOver || !s.State.ReplayMissingSetup {
		t.Fatal("an incomplete replay must not claim a winner, reason or known deck size")
	}
}

func TestReplayDeckOrderAndSoloStart(t *testing.T) {
	d := ReplayDeck{Main: []uint32{1, 2, 3}, Extra: []uint32{4, 5}}
	deck := legacyReplayDeck(d)
	if deck.Main[0] != 3 || deck.Extra[0] != 5 || d.Main[0] != 1 || d.Extra[0] != 4 {
		t.Fatal("legacy cards must enter the core in file order without changing export order")
	}
	for _, compat := range []bool{false, true} {
		rf := &ReplayFile{Packets: []RawPacket{{MsgStart, startPayload(1, compat, 5, 16000, 43, 12, 41, 14)}}}
		rf.readOpening()
		s := &Session{ReplayFile: rf, State: rf.newState(nil, "", "Player", "Bot")}
		s.stepReplaySetupLocked()
		if rf.IsCompatStream != compat || rf.StartLP != 16000 || s.State.DeckCount != [2]int{41, 43} || s.State.ExtraCount != [2]int{14, 12} || s.State.ReplayMissingSetup {
			t.Fatalf("wrong setup with compat=%v", compat)
		}
	}
}
