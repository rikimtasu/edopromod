package duel

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestPentanomialBinMapping(t *testing.T) {
	cases := []struct {
		s0, s1 float64
		want   int
	}{
		{0.0, 0.0, PentaLL},
		{0.0, 0.5, PentaLD},
		{0.5, 0.0, PentaLD},
		{1.0, 0.0, PentaWL},
		{0.0, 1.0, PentaWL},
		{0.5, 0.5, PentaWL},
		{1.0, 0.5, PentaWD},
		{0.5, 1.0, PentaWD},
		{1.0, 1.0, PentaWW},
	}
	for _, tc := range cases {
		if got := PentanomialBin(tc.s0, tc.s1); got != tc.want {
			t.Fatalf("PentanomialBin(%.1f, %.1f) = %d, want %d", tc.s0, tc.s1, got, tc.want)
		}
	}
}

func TestComputePentanomialLLRProperties(t *testing.T) {
	// 1. Symmetric 50% empirical score under H0=0, H1=20 must yield negative LLR (favors H0 over +20 Elo).
	sym := PentanomialCounts{10, 0, 20, 0, 10}
	llrSym := ComputePentanomialLLR(sym, 0.0, 20.0)
	if llrSym >= 0 {
		t.Fatalf("expected negative LLR for exact 50%% score under [0, 20] Elo, got %.6f", llrSym)
	}

	// 2. Exact symmetric hypotheses [-20, +20] on exact 50% data must yield LLR == 0.
	llrZero := ComputePentanomialLLR(sym, -20.0, 20.0)
	if math.Abs(llrZero) > 1e-9 {
		t.Fatalf("expected LLR == 0 for symmetric 50%% data under [-20, +20], got %.12f", llrZero)
	}

	// 3. Lower variance (more WL splits instead of LL+WW) gives sharper LLR magnitude for the same mean!
	lowVar := PentanomialCounts{2, 0, 36, 0, 2}
	llrLowVar := ComputePentanomialLLR(lowVar, 0.0, 20.0)
	if llrLowVar >= llrSym {
		t.Fatalf("expected lower-variance pentanomial distribution to have stronger negative LLR: lowVar=%.6f, highVar=%.6f", llrLowVar, llrSym)
	}

	// 4. Strong winner (all WW) uses Jeffreys smoothing safely and produces large positive LLR.
	allWW := PentanomialCounts{0, 0, 0, 0, 25}
	llrWW := ComputePentanomialLLR(allWW, 0.0, 20.0)
	if llrWW <= 0 || math.IsNaN(llrWW) || math.IsInf(llrWW, 0) {
		t.Fatalf("expected finite positive LLR for all-WW, got %v", llrWW)
	}
}

func TestPentanomialSPRTAcceptH1AndH0AndFreeze(t *testing.T) {
	// Strong candidate accepts H1 and freezes status.
	cfg := SPRTConfig{
		Elo0:     0.0,
		Elo1:     20.0,
		Alpha:    0.05,
		Beta:     0.05,
		MinPairs: 10,
	}
	sprtH1, err := NewPentanomialSPRT(cfg)
	if err != nil {
		t.Fatalf("NewPentanomialSPRT: %v", err)
	}
	var snap SPRTResult
	stoppedAt := -1
	for i := 0; i < 60; i++ {
		snap = sprtH1.RecordPair(1.0, 1.0)
		if snap.Status == SPRTAcceptH1 {
			stoppedAt = i + 1
			break
		}
	}
	if stoppedAt < 10 || snap.Status != SPRTAcceptH1 {
		t.Fatalf("expected H1_ACCEPTED at >=10 pairs, got status=%s at %d (LLR=%.3f)", snap.Status, stoppedAt, snap.LLR)
	}
	// Recording an extra pair after stop counts as overrun without mutating frozen pairs.
	over := sprtH1.RecordPair(0.0, 0.0)
	if over.Status != SPRTAcceptH1 || over.Pairs != stoppedAt || over.OverrunPairs != 1 {
		t.Fatalf("expected frozen H1 decision with overrun=1, got %+v", over)
	}

	// Equal / inferior candidate accepts H0 under [0, 30] Elo.
	cfgH0 := SPRTConfig{
		Elo0:     0.0,
		Elo1:     30.0,
		Alpha:    0.05,
		Beta:     0.05,
		MinPairs: 10,
	}
	sprtH0, err := NewPentanomialSPRT(cfgH0)
	if err != nil {
		t.Fatalf("NewPentanomialSPRT: %v", err)
	}
	for i := 0; i < 400; i++ {
		// Alternate seat wins (1-0 then 0-1 -> WL splits) with occasional LL to clearly sit <= 0 Elo.
		if i%5 == 0 {
			snap = sprtH0.RecordPair(0.0, 0.0)
		} else {
			snap = sprtH0.RecordPair(1.0, 0.0)
		}
		if snap.Status == SPRTAcceptH0 {
			break
		}
	}
	if snap.Status != SPRTAcceptH0 {
		t.Fatalf("expected H0_ACCEPTED, got %s (LLR=%.3f, pairs=%d)", snap.Status, snap.LLR, snap.Pairs)
	}
	if !strings.Contains(snap.FormatLine(0, 30), "H0_ACCEPTED") {
		t.Fatalf("unexpected FormatLine: %s", snap.FormatLine(0, 30))
	}
}

func TestPentanomialSPRTBlockBoundaryAndMcNemar(t *testing.T) {
	cfg := SPRTConfig{
		Elo0:      0.0,
		Elo1:      50.0,
		Alpha:     0.05,
		Beta:      0.05,
		BlockSize: 5,
		MinBlocks: 2,
	}
	tr, err := NewPentanomialSPRT(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Record 10 pairs where Candidate wins Seat 0 every time and loses Seat 1 every time (strong first-player bias).
	var snap SPRTResult
	for i := 0; i < 10; i++ {
		snap = tr.RecordPair(1.0, 0.0)
	}
	if snap.Seat0OnlyWins != 10 || snap.Seat1OnlyWins != 0 {
		t.Fatalf("expected seat0_only=10 seat1_only=0, got %d / %d", snap.Seat0OnlyWins, snap.Seat1OnlyWins)
	}
	// Exact two-sided binomial p-value for (10, 0) = 2 * 2^-10 = 1/512 ~= 0.001953125
	if math.Abs(snap.McNemarPValue-(2.0/1024.0)) > 1e-9 {
		t.Fatalf("McNemar p-value = %.12f, want %.12f", snap.McNemarPValue, 2.0/1024.0)
	}
	if snap.CompletedBlocks != 2 {
		t.Fatalf("expected 2 completed blocks, got %d", snap.CompletedBlocks)
	}
}

func TestDuplicateDealCRNLiveCoreDeterminismAndSPRT(t *testing.T) {
	root := filepath.Join("..", "..", "..", "build", "gframe")
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skipf("ocgcore64.dll not present at %s: %v", root, err)
	}

	db, err := data.LoadCardDB(root)
	if err != nil || db == nil || len(db.Sorted) == 0 {
		t.Skipf("card database unavailable at %s: %v", root, err)
	}
	core, err := LoadOCGCore(root)
	if err != nil {
		t.Fatalf("LoadOCGCore: %v", err)
	}

	// Build a clean 40-card Level 4 Normal Monster beatdown deck guaranteed to exist in cards.cdb.
	var normalIDs []uint32
	for _, c := range db.Sorted {
		if c == nil {
			continue
		}
		if c.Type == (data.TypeMonster|data.TypeNormal) && c.Level() == 4 && c.ATK >= 1700 && c.ATK <= 2000 {
			normalIDs = append(normalIDs, c.ID)
			if len(normalIDs) >= 20 {
				break
			}
		}
	}
	if len(normalIDs) < 14 {
		t.Skip("not enough level-4 normal beaters in cards.cdb")
	}
	deck := &data.Deck{Main: make([]uint32, 0, 40)}
	for len(deck.Main) < 40 {
		for _, id := range normalIDs {
			deck.Main = append(deck.Main, id)
			if len(deck.Main) == 40 {
				break
			}
		}
	}

	seed := DeriveCRNPairSeed(20261229, 0)

	// 1. Verify Duplicate-Deal CRN pair: DefaultBotPolicy beats PassDummyPolicy in BOTH seats (WW -> bin 4).
	pair1 := RunDuplicateDealPair(DuplicateDealPairConfig{
		Root:     root,
		DB:       db,
		Core:     core,
		DeckA:    deck,
		DeckB:    deck,
		PolicyA:  DefaultBotPolicy,
		PolicyB:  PassDummyPolicy,
		Seed:     seed,
		MaxTurns: 30,
	})
	if pair1.Game1.Err != nil || pair1.Game2.Err != nil {
		t.Fatalf("unexpected game errors: g1=%v g2=%v", pair1.Game1.Err, pair1.Game2.Err)
	}
	if pair1.Bin != PentaWW || pair1.ScoreAsSeat0 != 1.0 || pair1.ScoreAsSeat1 != 1.0 {
		t.Fatalf("expected DefaultBotPolicy to sweep PassDummyPolicy (WW), got bin=%d s0=%.1f s1=%.1f (g1=%+v g2=%+v)",
			pair1.Bin, pair1.ScoreAsSeat0, pair1.ScoreAsSeat1, pair1.Game1, pair1.Game2)
	}

	// 2. Verify bit-exact CRN determinism: re-running with identical seed reproduces identical turns & LP.
	pair1Repeat := RunDuplicateDealPair(DuplicateDealPairConfig{
		Root:     root,
		DB:       db,
		Core:     core,
		DeckA:    deck,
		DeckB:    deck,
		PolicyA:  DefaultBotPolicy,
		PolicyB:  PassDummyPolicy,
		Seed:     seed,
		MaxTurns: 30,
	})
	if pair1Repeat.Game1.Winner != pair1.Game1.Winner ||
		pair1Repeat.Game1.Turns != pair1.Game1.Turns ||
		pair1Repeat.Game1.FinalLP != pair1.Game1.FinalLP ||
		pair1Repeat.Game2.Winner != pair1.Game2.Winner ||
		pair1Repeat.Game2.Turns != pair1.Game2.Turns ||
		pair1Repeat.Game2.FinalLP != pair1.Game2.FinalLP {
		t.Fatalf("CRN non-determinism detected: first=%+v repeat=%+v", pair1, pair1Repeat)
	}

	// 3. Verify RunSPRTMatch stops early on H1_ACCEPTED when Candidate sweeps Baseline.
	matchRes, err := RunSPRTMatch(SPRTMatchConfig{
		Root:     root,
		DB:       db,
		Core:     core,
		DeckA:    deck,
		DeckB:    deck,
		PolicyA:  DefaultBotPolicy,
		PolicyB:  PassDummyPolicy,
		BaseSeed: 20261229,
		MaxPairs: 25,
		MaxTurns: 30,
		SPRT: SPRTConfig{
			Elo0:          0.0,
			Elo1:          50.0,
			Alpha:         0.05,
			Beta:          0.05,
			MinPairs:      3,
			BoundOverride: 1.5,
		},
	})
	if err != nil {
		t.Fatalf("RunSPRTMatch: %v", err)
	}
	if matchRes.SPRT.Status != SPRTAcceptH1 {
		t.Fatalf("expected early H1_ACCEPTED, got %s", matchRes.SPRT.FormatLine(0, 50))
	}
	if len(matchRes.Pairs) >= 25 {
		t.Fatalf("expected early stopping before MaxPairs=25, played %d pairs", len(matchRes.Pairs))
	}
}
