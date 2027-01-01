package duel

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestRuntimeBookNormalizesLegacyAndLearnedLines(t *testing.T) {
	base := EdopbotComboLine{Actions: []string{"idle:5:25661743:2:0:26908287827968", "idle:0:97556336:2:0:0"}, RequiredCards: []uint32{25661743}, Hits: 2, EndboardScore: 28}
	lines := runtimeComboLines(ExpandComboLineDualDialect(base))
	if len(lines) != 1 || lines[0].Hits != 2 || lines[0].Actions[0] != "idle:5:25661743:2:0:410587888" || base.Actions[0] != "idle:5:25661743:2:0:26908287827968" {
		t.Fatalf("bad runtime normalization: %+v", lines)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "combo_book.json")
	if err := SaveEdopbotComboBook(path, &EdopbotComboBook{Lines: []EdopbotComboLine{base}}); err != nil {
		t.Fatal(err)
	}
	cache := &LearnedComboCache{Decks: map[string]LearnedDeckCombos{"deck": {Lines: ExpandComboLineDualDialect(base)}}}
	comboLearnerMu.Lock()
	active, err := writeActiveComboBookLocked(dir, path, "deck", cache)
	comboLearnerMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	book, err := LoadEdopbotComboBook(active)
	if err != nil || len(book.Lines) != 1 || book.Lines[0].Hits != 4 || !slices.Equal(book.Lines[0].Actions, lines[0].Actions) {
		t.Fatalf("bad active book: %+v %v", book, err)
	}
}

func TestDeckComboSignatureOrderIndependenceAndDeckSwitch(t *testing.T) {
	deckA := &data.Deck{
		Name:  "DeckA",
		Main:  []uint32{32807846, 40044918, 89943723, 14558127},
		Extra: []uint32{84815190, 24842059},
	}
	deckAShuffled := &data.Deck{
		Name:  "DeckA (Renamed/Shuffled)",
		Main:  []uint32{14558127, 89943723, 32807846, 40044918},
		Extra: []uint32{24842059, 84815190},
	}
	deckB := &data.Deck{
		Name:  "DeckB",
		Main:  []uint32{32807846, 40044918, 89943723, 97268402},
		Extra: []uint32{84815190, 24842059},
	}

	sigA1 := DeckComboSignature(deckA)
	sigA2 := DeckComboSignature(deckAShuffled)
	sigB := DeckComboSignature(deckB)
	if sigA1 == "" || sigA1 != sigA2 {
		t.Fatalf("expected shuffled identical decklist to share signature: %q vs %q", sigA1, sigA2)
	}
	if sigA1 == sigB {
		t.Fatalf("expected modified decklist to trigger new signature, both got %q", sigA1)
	}
	if DeckComboSignature(nil) != "" || DeckComboSignature(&data.Deck{}) != "" {
		t.Fatal("expected empty signature for nil/empty deck")
	}
}

func TestAutomaticComboDiscoveryOnDeckSwitchNative(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if !HasYGOProCore(root) {
		t.Skip("local Fluorohydride core unavailable under build/gframe")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}

	cacheDir := t.TempDir()
	t.Setenv("EDOPROMOD_COMBO_CACHE_DIR", cacheDir)
	ClearLearnedComboCache()
	defer func() {
		waitCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = WaitIdleComboLearner(waitCtx)
		cancel()
		ClearLearnedComboCache()
	}()

	baseBookPath := filepath.Join(cacheDir, "base_combo_book.json")
	if err := SaveEdopbotComboBook(baseBookPath, &EdopbotComboBook{
		Version:     1,
		DeckName:    "BaseSeed",
		HandsSample: 10,
		Lines: []EdopbotComboLine{
			{
				RequiredCards: []uint32{97556336},
				Actions:       []string{"idle:0:97556336:2:0:0", "idle:1:44508094:64:0:0"},
				EndboardScore: 30.0,
				Hits:          2,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Unseen Deck 1: Custom HERO Search + Draw combo deck (ROTA -> Stratos -> Neos + Pot of Greed).
	const (
		potOfGreed uint32 = 55144522
		rota       uint32 = 32807846
		stratos    uint32 = 40044918
		neos       uint32 = 89943723
		warwolf    uint32 = 69247929
	)
	deck1 := &data.Deck{Name: "Custom HERO Combo"}
	for i := 0; i < 12; i++ {
		deck1.Main = append(deck1.Main, rota, potOfGreed, stratos)
	}
	for len(deck1.Main) < 40 {
		deck1.Main = append(deck1.Main, neos)
	}

	var logs []string
	ctx := context.Background()
	activePath1 := EnsureDeckComboBook(ctx, root, CoreYGOPro, db, deck1, baseBookPath, func(msg string) {
		logs = append(logs, msg)
	})
	if activePath1 == baseBookPath {
		t.Fatalf("expected active_combo_book.json path, got baseBookPath %q", activePath1)
	}

	entry1, ok := LookupLearnedDeckCombos(root, deck1)
	if !ok || len(entry1.Lines) == 0 {
		t.Fatalf("expected Stage-1 combo lines discovered immediately for Deck 1, ok=%v entry=%+v", ok, entry1)
	}

	// Wait for Stage-2 background enrichment to upgrade Deck 1 from "quick" to "deep".
	waitCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := WaitIdleComboLearner(waitCtx); err != nil {
		cancel()
		t.Fatalf("WaitIdleComboLearner(Deck 1): %v", err)
	}
	cancel()

	entry1Deep, ok := LookupLearnedDeckCombos(root, deck1)
	if !ok || entry1Deep.Tier != "deep" || len(entry1Deep.Lines) == 0 {
		t.Fatalf("expected Deck 1 upgraded to deep tier, got ok=%v entry=%+v", ok, entry1Deep)
	}

	// Switch to Unseen Deck 2: Exosister local deck (or synthetic second combo deck if file absent).
	var deck2 *data.Deck
	exoPath := filepath.Join(root, "deck", "[Tactical-Try Deck] Exorcist Angels Exosister.ydk")
	if loaded, lErr := data.LoadDeck(exoPath); lErr == nil && loaded != nil && len(loaded.Main) >= 40 {
		loaded.Name = "Exosister Switch"
		deck2 = loaded
	} else {
		deck2 = &data.Deck{Name: "Custom Warwolf Draw"}
		for i := 0; i < 15; i++ {
			deck2.Main = append(deck2.Main, potOfGreed, warwolf)
		}
		for len(deck2.Main) < 40 {
			deck2.Main = append(deck2.Main, 89631139)
		}
	}

	activePath2 := EnsureDeckComboBook(ctx, root, CoreYGOPro, db, deck2, baseBookPath, func(msg string) {
		logs = append(logs, msg)
	})
	waitCtx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	if err := WaitIdleComboLearner(waitCtx2); err != nil {
		cancel2()
		t.Fatalf("WaitIdleComboLearner(Deck 2): %v", err)
	}
	cancel2()

	entry2, ok := LookupLearnedDeckCombos(root, deck2)
	if !ok || entry2.Tier != "deep" || len(entry2.Lines) == 0 {
		t.Fatalf("expected Deck 2 combos discovered on switch, ok=%v entry=%+v", ok, entry2)
	}

	// The runtime book combines base and learned lines in the YGOPro dialect.
	activeBook, err := LoadEdopbotComboBook(activePath2)
	if err != nil {
		t.Fatalf("LoadEdopbotComboBook(%s): %v", activePath2, err)
	}
	for _, wantName := range []string{"BaseSeed", deck1.Name, deck2.Name} {
		if !strings.Contains(activeBook.DeckName, wantName) {
			t.Fatalf("expected %q in merged active book DeckName %q", wantName, activeBook.DeckName)
		}
	}
	hasDeck1Action := slices.ContainsFunc(activeBook.Lines, func(l EdopbotComboLine) bool {
		return slices.Contains(l.RequiredCards, rota) || slices.Contains(l.RequiredCards, potOfGreed) || slices.Contains(l.RequiredCards, stratos)
	})
	if !hasDeck1Action {
		t.Fatalf("expected Deck 1 starter line in merged active_combo_book.json (%d lines)", len(activeBook.Lines))
	}

	// Switching BACK to a shuffled Deck 1 must hit cache instantaneously (< 50ms).
	shuffledDeck1 := deck1.Clone()
	slices.Reverse(shuffledDeck1.Main)
	hitStart := time.Now()
	hitPath := EnsureDeckComboBook(ctx, root, CoreYGOPro, db, shuffledDeck1, baseBookPath, nil)
	hitElapsed := time.Since(hitStart)
	if hitPath != activePath2 || hitElapsed > 100*time.Millisecond {
		t.Fatalf("expected instant cache hit on shuffled Deck 1 (<100ms), got path=%q elapsed=%v", hitPath, hitElapsed)
	}
	t.Logf("Deck1=%d lines, Deck2(%s)=%d lines, merged=%d lines, cache-hit=%v, logs=%v",
		len(entry1Deep.Lines), deck2.Name, len(entry2.Lines), len(activeBook.Lines), hitElapsed, logs)
}
