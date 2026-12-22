package duel

import (
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestSuggestReplayMovePrefersUsefulBattleLine(t *testing.T) {
	st := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		1: {ID: 1, Name: "Attacker", Type: data.TypeMonster},
		2: {ID: 2, Name: "Defender", Type: data.TypeMonster},
	}}, "Replay", "Player", "Opponent", 8000)
	st.Turn = 2
	st.TurnPlayer = 0
	st.Phase = PhaseBattle
	st.MZone[0][0] = &FieldCard{Code: 1, Pos: PosFaceUpAttack, ATK: 2500}
	st.MZone[1][0] = &FieldCard{Code: 2, Pos: PosFaceUpAttack, ATK: 1500}

	got := SuggestReplayMove(st).Title
	if !strings.Contains(got, "Attacker") || !strings.Contains(got, "Defender") {
		t.Fatalf("suggestion = %q, want attacker-versus-defender hint", got)
	}
}

func TestSuggestReplayMoveFindsMainPhaseSummon(t *testing.T) {
	st := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		7: {ID: 7, Name: "Starter", Type: data.TypeMonster},
	}}, "Replay", "Player", "Opponent", 8000)
	st.Turn = 1
	st.TurnPlayer = 0
	st.Phase = PhaseMain1
	st.Hand[0] = []*FieldCard{{Code: 7, Pos: PosFaceDownDefense}}

	got := SuggestReplayMove(st).Title
	if !strings.Contains(got, "Starter") || !strings.Contains(got, "summoning") {
		t.Fatalf("suggestion = %q, want summon hint", got)
	}
}

func TestSuggestReplayMoveDoesNotPretendToKnowAHiddenCard(t *testing.T) {
	st := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		9: {ID: 9, Name: "Hidden", Type: data.TypeMonster},
	}}, "Replay", "Player", "Opponent", 8000)
	st.Turn = 1
	st.TurnPlayer = 0
	st.Phase = PhaseMain1
	st.Hand[0] = []*FieldCard{{Code: 0, Pos: PosFaceDownDefense}}

	if got := SuggestReplayMove(st).Title; got != "" {
		t.Fatalf("hidden-card suggestion = %q, want no suggestion", got)
	}
}

func TestSuggestReplayMoveDoesNotRevealOpponentHand(t *testing.T) {
	st := NewDuelState(&data.CardDB{Cards: map[uint32]*data.Card{
		9: {ID: 9, Name: "Opponent Starter", Type: data.TypeMonster},
	}}, "Replay", "Player", "Opponent", 8000)
	st.RevealAll = true // Replay state retains both hands even though the board shows the opponent's backs.
	st.Turn = 2
	st.TurnPlayer = 1
	st.Phase = PhaseMain1
	st.Hand[1] = []*FieldCard{{Code: 9, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDownDefense}}

	if got := SuggestReplayMove(st).Title; strings.Contains(got, "Opponent Starter") {
		t.Fatalf("suggestion reveals the masked opponent hand: %q", got)
	}
}
