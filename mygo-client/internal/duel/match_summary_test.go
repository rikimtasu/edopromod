package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestSpecialWinReasonsAndMalformedResults(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	for _, raw := range [][]byte{nil, {0}, {3, 0x10}} {
		st.ApplyMessage(MsgWin, raw, false)
		if st.Winner != -1 {
			t.Fatalf("bad packet %x ended the duel", raw)
		}
	}
	for reason, name := range map[byte]string{0x10: "Exodia the Forbidden One", 0x11: "Final Countdown", 0x15: "Destiny Board", 0x19: "Jackpot 7", 0x1d: "F.A. Winners", 0x1e: "Flying Elephant", 0x1f: "Exodia, the Legendary Defender", 0x20: "True Exodia", 0x21: "Number iC1000: Numerounius Numerounia", 0x22: "Musical Sumo Dice Games", 0x23: "Summer Schoolwork Successful!"} {
		st.ApplyMessage(MsgStart, startPayload(1, false, 0, 8000, 40, 0, 40, 0), false)
		st.ApplyMessage(MsgWin, []byte{1, reason}, false)
		sum := ComputeMatchSummary(st, false)
		if sum.Winner != 0 || sum.WinReasonText != name {
			t.Fatalf("reason %#x: winner=%d, label=%q", reason, sum.Winner, sum.WinReasonText)
		}
	}
}

func TestComputeMatchSummaryAndMVP(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			201: {ID: 201, Name: "Blue-Eyes White Dragon", NameJA: "青眼の白龍"},
			202: {ID: 202, Name: "Ash Blossom", NameJA: "灰流うらら"},
			203: {ID: 203, Name: "Dark Magician", NameJA: "ブラック・マジシャン"},
		},
	}
	st := &DuelState{
		DB:          db,
		PlayerNames: [2]string{"Kaiba", "Yugi"},
		StartLP:     8000,
		LP:          [2]int{5500, 0},
		Turn:        4,
		Winner:      0,
		LPHistory: []LPSnapshot{
			{Turn: 1, LP0: 8000, LP1: 8000},
			{Turn: 2, LP0: 5500, LP1: 8000}, // Opponent dealt 2500
			{Turn: 3, LP0: 5500, LP1: 5000}, // You dealt 3000
			{Turn: 4, LP0: 5500, LP1: 0},    // You dealt 5000
		},
		LogEntries: []LogEntry{
			{Turn: 1, Kind: LogSummon, Player: 0, CardCode: 201},
			{Turn: 1, Kind: LogChain, Player: 1, CardCode: 202},
			{Turn: 2, Kind: LogSummon, Player: 1, CardCode: 203},
			{Turn: 2, Kind: LogAttack, Player: 1, CardCode: 203},
			{Turn: 3, Kind: LogAttack, Player: 0, CardCode: 201},
			{Turn: 4, Kind: LogChain, Player: 0, CardCode: 201},
			{Turn: 4, Kind: LogAttack, Player: 0, CardCode: 201},
		},
	}

	sum := ComputeMatchSummary(st, false)
	if sum.Winner != 0 || sum.TotalTurns != 4 {
		t.Fatalf("unexpected winner/turns: %+v", sum)
	}
	if sum.Players[0].DamageDealt != 8000 || sum.Players[1].DamageDealt != 2500 {
		t.Fatalf("unexpected damage dealt: p0=%d p1=%d", sum.Players[0].DamageDealt, sum.Players[1].DamageDealt)
	}
	if sum.Players[0].Summons != 1 || sum.Players[0].Attacks != 2 || sum.Players[0].Chains != 1 {
		t.Fatalf("unexpected p0 action counts: %+v", sum.Players[0])
	}
	if sum.MVP == nil || sum.MVP.Code != 201 || sum.MVP.Name != "Blue-Eyes White Dragon" {
		t.Fatalf("expected Blue-Eyes White Dragon (201) as MVP, got %+v", sum.MVP)
	}
	if sum.MVP.Score != 10 { // 1 summon (2) + 1 chain (2) + 2 attacks (6)
		t.Fatalf("expected MVP score 10, got %d", sum.MVP.Score)
	}
	if len(sum.TopCards) != 2 {
		t.Fatalf("expected 2 runner-up cards, got %d", len(sum.TopCards))
	}

	// Verify Japanese preference
	sumJP := ComputeMatchSummary(st, true)
	if sumJP.MVP == nil || sumJP.MVP.Name != "青眼の白龍" {
		t.Fatalf("expected Japanese MVP name, got %+v", sumJP.MVP)
	}
}
