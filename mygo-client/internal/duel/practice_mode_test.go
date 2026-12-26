package duel

import (
	"os"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestPrepareDeckWithStartingHand(t *testing.T) {
	orig := &data.Deck{
		Name: "PracticeTest",
		Main: []uint32{
			1001, 1002, 1003, 1004, 1005,
			2001, 2001, 2002, 2003, 2004,
			3001, 3002, 3003, 3004, 3005,
		},
	}
	origSnap := append([]uint32(nil), orig.Main...)

	// Request 3 copies of 2001 (deck only has 2), plus 3005 and a non-existent 9999.
	wanted := []uint32{2001, 3005, 2001, 2001, 9999}
	out := PrepareDeckWithStartingHand(orig, wanted, false)
	if out == nil {
		t.Fatalf("PrepareDeckWithStartingHand returned nil")
	}
	// Original must never be mutated.
	for i := range origSnap {
		if orig.Main[i] != origSnap[i] {
			t.Fatalf("PrepareDeckWithStartingHand mutated original deck at index %d", i)
		}
	}
	// Total length and exact multiset must be preserved.
	if len(out.Main) != len(orig.Main) {
		t.Fatalf("expected %d cards, got %d", len(orig.Main), len(out.Main))
	}
	// First 3 cards must be [2001, 3005, 2001] in exact order.
	wantPrefix := []uint32{2001, 3005, 2001}
	for i, w := range wantPrefix {
		if out.Main[i] != w {
			t.Fatalf("out.Main[%d] = %d, want %d (full prefix: %v)", i, out.Main[i], w, out.Main[:5])
		}
	}
	// Remaining cards must have exact counts (no extra copies of 2001 or 3005).
	origCounts := map[uint32]int{}
	outCounts := map[uint32]int{}
	for _, c := range orig.Main {
		origCounts[c]++
	}
	for _, c := range out.Main {
		outCounts[c]++
	}
	for code, cnt := range origCounts {
		if outCounts[code] != cnt {
			t.Fatalf("card %d count mismatch: got %d want %d", code, outCounts[code], cnt)
		}
	}

	// Verify shuffleRest=true still keeps the wanted prefix fixed at Main[0..2].
	shuf := PrepareDeckWithStartingHand(orig, wanted, true)
	for i, w := range wantPrefix {
		if shuf.Main[i] != w {
			t.Fatalf("shuffled out.Main[%d] = %d, want %d", i, shuf.Main[i], w)
		}
	}
}

func TestHandTestCustomStartingHandsBothPlayers(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skipf("ocgcore64.dll not available in test environment: %v", err)
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Skipf("card DB not available: %v", err)
	}
	names := data.ListDecks(root)
	if len(names) == 0 {
		t.Skip("no decks available")
	}
	deck, err := data.LoadDeck(filepath.Join(data.DeckDir(root), names[0]+".ydk"))
	if err != nil || len(deck.Main) < 20 {
		t.Skipf("failed loading test deck: %v", err)
	}

	// Pick cards from the back of the deck so they would NOT be drawn naturally under NoShuffle!
	n := len(deck.Main)
	wantP0 := []uint32{deck.Main[n-1], deck.Main[n-3], deck.Main[n-5]}
	wantP1 := []uint32{deck.Main[n-2], deck.Main[n-4]}

	sess, err := StartHandTestWithPracticeOptions(root, db, HandTestOptions{
		PlayerName:           "Tester",
		Deck:                 deck,
		StartLP:              8000,
		StartHand:            5,
		Rule:                 "MR5",
		NoShuffle:            false,
		PlayerStartingHand:   wantP0,
		OpponentStartingHand: wantP1,
		PeekOpponentHand:     true,
	}, nil)
	if err != nil {
		t.Fatalf("StartHandTestWithPracticeOptions: %v", err)
	}
	defer sess.Close()

	if len(sess.State.Hand[0]) < 5 {
		t.Fatalf("expected >=5 cards in player 0 hand, got %d", len(sess.State.Hand[0]))
	}
	if len(sess.State.Hand[1]) < 5 {
		t.Fatalf("expected >=5 cards in player 1 hand, got %d", len(sess.State.Hand[1]))
	}
	for i, w := range wantP0 {
		if sess.State.Hand[0][i].Code != w {
			t.Fatalf("P0 Hand[%d] = %d, want %d", i, sess.State.Hand[0][i].Code, w)
		}
	}
	for i, w := range wantP1 {
		if sess.State.Hand[1][i].Code != w {
			t.Fatalf("P1 Hand[%d] = %d, want %d (PeekOpponentHand should reveal code)", i, sess.State.Hand[1][i].Code, w)
		}
	}
}

func TestPeekAndTakeOverOpponentLive(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skipf("ocgcore64.dll not available in test environment: %v", err)
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Skipf("card DB not available: %v", err)
	}
	// The first local deck can contain hand traps that legitimately give
	// the opponent a chain prompt before the first Main Phase. Use normal
	// monsters so the first takeover decision really is on turn two.
	deck := &data.Deck{Name: "Practice"}
	for range 10 {
		deck.Main = append(deck.Main, 5053103, 91152256, 89631139, 46986414)
	}
	wantOpp := []uint32{46986414, 91152256}

	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:                "Practice Solo",
		DisableAutoSave:      true,
		NoShuffle:            true,
		PlayerName:           "Tester",
		PlayerDeck:           deck,
		BotDeck:              deck,
		Format:               "ocg",
		StartLP:              8000,
		GoFirstMode:          "first",
		BotEngine:            "builtin",
		AsyncPump:            false,
		PaceScale:            0,
		OpponentStartingHand: wantOpp,
		PeekOpponentHand:     false,
		TakeOverOpponent:     false,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()

	// 1. Initially Peek is OFF -> opponent hand must be masked (Code == 0).
	if len(sess.State.Hand[1]) == 0 {
		t.Fatalf("expected opponent hand cards")
	}
	for i, c := range sess.State.Hand[1] {
		if c.Code != 0 {
			t.Fatalf("expected opponent hand[%d] masked when Peek is OFF, got code=%d", i, c.Code)
		}
	}

	// 2. Toggle Peek ON -> opponent hand immediately reveals exact custom cards!
	sess.SetPeekOpponentHand(true)
	for i, w := range wantOpp {
		if sess.State.Hand[1][i].Code != w {
			t.Fatalf("after SetPeekOpponentHand(true), Opp Hand[%d] = %d, want %d", i, sess.State.Hand[1][i].Code, w)
		}
	}

	// 3. Toggle Peek OFF -> opponent hand masks back to 0!
	sess.SetPeekOpponentHand(false)
	for i, c := range sess.State.Hand[1] {
		if c.Code != 0 {
			t.Fatalf("after SetPeekOpponentHand(false), expected Opp Hand[%d] masked, got %d", i, c.Code)
		}
	}

	// 4. Enable Take Over Opponent and end Turn 1 -> Turn 2 opponent prompt must pause for human!
	sess.SetTakeOverOpponent(true)
	for guard := 0; guard < 8 && sess.State.ActivePrompt.Kind == PromptSelectChain && sess.State.ActivePrompt.Player == sess.State.LocalPlayer; guard++ {
		sess.SendInt(-1)
	}
	if sess.State.ActivePrompt.Kind != PromptIdleCmd || sess.State.ActivePrompt.Player != sess.State.LocalPlayer {
		t.Fatalf("expected Turn 1 local IdleCmd, got kind=%v player=%d", sess.State.ActivePrompt.Kind, sess.State.ActivePrompt.Player)
	}
	sess.SendInt(7) // End Turn 1

	if !sess.ControllingOpponent() || sess.State.Turn != 2 || sess.State.TurnPlayer == sess.State.LocalPlayer {
		t.Fatalf("expected ControllingOpponent()==true on Turn 2, got prompt=%+v turn=%d turnPlayer=%d",
			sess.State.ActivePrompt.Kind, sess.State.Turn, sess.State.TurnPlayer)
	}
	// Under TakeOverOpponent, opponent hand is also visible!
	for i, w := range wantOpp {
		if sess.State.Hand[1][i].Code != w {
			t.Fatalf("under TakeOverOpponent, Opp Hand[%d] = %d, want %d", i, sess.State.Hand[1][i].Code, w)
		}
	}

	// 5. Return control to AI mid-opponent-prompt -> AI takes over immediately without stalling!
	sess.SetTakeOverOpponent(false)
	if sess.ControllingOpponent() {
		t.Fatalf("expected ControllingOpponent()==false after returning control to AI")
	}
	if sess.State.Winner < 0 && sess.State.ActivePrompt.Kind == PromptNone {
		t.Fatalf("expected duel to advance to next player prompt or end after returning control to AI")
	}
}
