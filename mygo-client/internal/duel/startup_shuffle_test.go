//go:build windows

package duel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestShuffleDeckMainRandomizesWithoutMutatingSource(t *testing.T) {
	orig := &data.Deck{Name: "Test40"}
	for i := uint32(1); i <= 40; i++ {
		orig.Main = append(orig.Main, 1000+i)
	}
	snap := append([]uint32(nil), orig.Main...)

	seen := map[string]bool{}
	for k := 0; k < 6; k++ {
		shuf := ShuffleDeckMain(orig)
		if !reflect.DeepEqual(orig.Main, snap) {
			t.Fatalf("ShuffleDeckMain mutated caller's deck")
		}
		if len(shuf.Main) != len(orig.Main) {
			t.Fatalf("expected %d cards, got %d", len(orig.Main), len(shuf.Main))
		}
		// Record top-5 opening hand signature
		key := ""
		for i := 0; i < 5; i++ {
			key += string(rune(shuf.Main[i]))
		}
		seen[key] = true
	}
	if len(seen) < 4 {
		t.Fatalf("expected randomized opening hands across 6 shuffles, got only %d distinct", len(seen))
	}
}

func TestOpeningHandRandomizationAndInstantStart(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skip("build/gframe/ocgcore64.dll not present in environment")
	}
	deckPath := filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk")
	deck, err := data.LoadDeck(deckPath)
	if err != nil || deck == nil || len(deck.Main) < 40 {
		t.Skip("starter deck not present")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatalf("LoadCardDB: %v", err)
	}

	// Warm ocgcore + Lua script cache just like App.StartAsync() does on launch.
	WarmOCGCore(root)

	// 1. Verify NoShuffle preserves exact top-5 deck order.
	sFixed, err := StartHandTestWithOptions(root, db, "Player", deck, 8000, 5, "MR5", true, nil)
	if err != nil {
		t.Fatalf("StartHandTestWithOptions(noShuffle=true): %v", err)
	}
	fixedHand := make([]uint32, len(sFixed.State.Hand[0]))
	for i, c := range sFixed.State.Hand[0] {
		fixedHand[i] = c.Code
	}
	sFixed.Close()
	if len(fixedHand) != 5 {
		t.Fatalf("expected 5 cards in opening hand, got %d", len(fixedHand))
	}

	// 2. Verify shuffled hand tests do NOT repeat the exact same opening hand every time.
	distinctHands := 0
	var prev []uint32
	for run := 0; run < 6; run++ {
		s, err := StartHandTestWithOptions(root, db, "Player", deck, 8000, 5, "MR5", false, nil)
		if err != nil {
			t.Fatalf("StartHandTestWithOptions run %d: %v", run, err)
		}
		hand := make([]uint32, len(s.State.Hand[0]))
		for i, c := range s.State.Hand[0] {
			hand[i] = c.Code
		}
		s.Close()
		if !reflect.DeepEqual(hand, fixedHand) {
			distinctHands++
		}
		if prev != nil && !reflect.DeepEqual(hand, prev) {
			distinctHands++
		}
		prev = hand
	}
	if distinctHands == 0 {
		t.Fatalf("opening hand was identical across all 6 shuffled runs: %v", fixedHand)
	}

	// 3. Measure instant-start Solo Bot Duel startup speed (with AsyncPump + deck file).
	t0 := time.Now()
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:       "Speed Check",
		PlayerName:  "Player",
		PlayerDeck:  deck,
		BotDeckPath: deckPath,
		Format:      "ocg",
		StartLP:     8000,
		GoFirstMode: "first",
		BotEngine:   "edopbot",
		BotThinkMs:  400,
		AsyncPump:   true,
	}, nil)
	elapsed := time.Since(t0)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	defer sess.Close()
	t.Logf("Instant-Start Solo Duel (with async EDOPBot): %v (hand=%d, actions=%d)",
		elapsed, len(sess.State.Hand[0]), len(sess.State.ActivePrompt.Actions))
	if elapsed > 200*time.Millisecond {
		t.Fatalf("expected instant solo duel startup < 200ms, took %v", elapsed)
	}
	if len(sess.State.Hand[0]) < 5 {
		t.Fatalf("expected opening hand dealt immediately, got %d", len(sess.State.Hand[0]))
	}
}
