package duel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestParseSoloBenchOpponentSpecs(t *testing.T) {
	sep := string(os.PathListSeparator)
	got, err := ParseSoloBenchOpponentSpecs("Labrynth=C:\\decks\\lab.ydk" + sep + "C:\\decks\\maliss.ydk")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d opponent specs, want 2: %+v", len(got), got)
	}
	if got[0].Label != "Labrynth" || got[0].Path != "C:\\decks\\lab.ydk" {
		t.Fatalf("unexpected named opponent: %+v", got[0])
	}
	wantLabel := "maliss"
	if got[1].Label != wantLabel || got[1].Path != "C:\\decks\\maliss.ydk" {
		t.Fatalf("unexpected inferred opponent: %+v", got[1])
	}
}

func TestParseSoloBenchOpponentSpecsUsesDeckBaseName(t *testing.T) {
	path := filepath.Join("decks", "[Tactical-Try Deck] Traptrix.ydk")
	got, err := ParseSoloBenchOpponentSpecs(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Label != "[Tactical-Try Deck] Traptrix" {
		t.Fatalf("unexpected inferred opponent: %+v", got)
	}
}

func TestParseSoloBenchOpponentSpecsRejectsDuplicateLabels(t *testing.T) {
	sep := string(os.PathListSeparator)
	_, err := ParseSoloBenchOpponentSpecs("Lab=C:\\decks\\one.ydk" + sep + "Lab=C:\\decks\\two.ydk")
	if err == nil {
		t.Fatal("expected duplicate opponent labels to be rejected")
	}
}

func TestSoloBenchPoolReport(t *testing.T) {
	var report SoloBenchReport
	for _, d := range []SoloBenchDuelResult{
		{Opponent: "Xyz", GoFirstMode: "first", Winner: 0},
		{Opponent: "Xyz", GoFirstMode: "second", Winner: 1},
		{Opponent: "Link", GoFirstMode: "first", Winner: 2},
		{Opponent: "Link", GoFirstMode: "second", Winner: -1},
	} {
		d.Archetype = d.Opponent
		d.Candidate = "Blue Eye"
		report.record(d)
	}
	report.summarize()
	b, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Completed int                        `json:"completed"`
		Wins      int                        `json:"candidate_wins"`
		Rate      float64                    `json:"candidate_win_rate_pct"`
		Opponents []SoloBenchOpponentSummary `json:"by_opponent"`
		Duels     []SoloBenchDuelResult      `json:"duels"`
	}
	if err := json.Unmarshal(b, &result); err != nil {
		t.Fatal(err)
	}
	if result.Completed != 3 || result.Wins != 1 || result.Rate != 33.3 || len(result.Opponents) != 2 || len(result.Duels) != 4 || !result.Duels[0].CandidateWon || !result.Duels[1].BotWon {
		t.Fatalf("incorrect seat or denominator: %s", b)
	}
	x, l := result.Opponents[0], result.Opponents[1]
	if x.Opponent != "Xyz" || x.Wins != 1 || x.Games != 2 || x.FirstWins != 1 || x.FirstGames != 1 || x.SecWins != 0 || x.SecGames != 1 || l.Opponent != "Link" || l.Games != 1 || l.Draws != 1 || l.Incomplete != 1 {
		t.Fatalf("unexpected pool: %+v", result.Opponents)
	}
}

func TestSoloBenchObservedMonsterTypes(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{1: {Type: data.TypeXyz}, 2: {Type: data.TypeLink}, 3: {Type: data.TypePendulum | data.TypeSynchro}}}
	pkts := []RawPacket{
		{Type: MsgSpSummoning, Data: []byte{1, 0, 0, 0, 1, 4, 0, 1}},
		{Type: MsgSpSummoning, Data: []byte{2, 0, 0, 0, 0, 4, 0, 1}},
		{Type: MsgSpSummoning, Data: []byte{3, 0, 0, 0, 0, 4, 1, 1}},
		{Type: MsgSummoning, Data: []byte{1, 0, 0, 0, 0, 4, 0, 1}},
	}
	got := benchOpponentTypes(db, pkts, 1, true)
	if got.Link != 1 || got.Pendulum != 1 || got.Synchro != 1 || got.Xyz != 0 {
		t.Fatalf("wrong opponent card types after swapping start player: %+v", got)
	}
}

func TestBenchOpeningOnlyCountsCandidatesFirstTurn(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{1: {ID: 1, Type: data.TypeMonster | data.TypeXyz}}}
	nextTurn := func(player byte) RawPacket { return RawPacket{Type: MsgNewTurn, Data: []byte{player}} }
	summon := func(player byte) RawPacket {
		return RawPacket{Type: MsgSpSummoning, Data: []byte{1, 0, 0, 0, player, 4, 0, 1}}
	}
	packets := []RawPacket{nextTurn(0), summon(0), nextTurn(1), summon(1), summon(1), nextTurn(0), summon(0)}
	for player := range 2 {
		got := measureBenchOpening(db, packets, player, true)
		if !got.Reached || got.Summons != player+1 || got.ExtraSummons != got.Summons {
			t.Fatalf("candidate %d: %+v", player, got)
		}
	}
}
