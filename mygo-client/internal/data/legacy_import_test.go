package data

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestScanAndImportLegacyYGOProDedupAndCollision(t *testing.T) {
	destRoot := t.TempDir()
	srcRoot := t.TempDir()

	// Seed existing dest deck & replay
	if err := os.MkdirAll(filepath.Join(destRoot, "deck"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(destRoot, "replay"), 0o755); err != nil {
		t.Fatal(err)
	}
	existingDeck := []byte("#main\n89631139\n#extra\n!side\n")
	if err := os.WriteFile(filepath.Join(destRoot, "deck", "Existing.ydk"), existingDeck, 0o644); err != nil {
		t.Fatal(err)
	}
	existingReplay := []byte("ORIGINAL_REPLAY_CONTENT")
	if err := os.WriteFile(filepath.Join(destRoot, "replay", "Match1.yrp"), existingReplay, 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed source YGOPro folder:
	// - SameDeck.ydk (identical bytes to Existing.ydk -> should be skipped as duplicate)
	// - BrandNew.ydk (new deck)
	// - BrandNewCopy.ydk (identical bytes to BrandNew.ydk -> should be deduplicated within source)
	// - Match1.yrp (same filename as existing replay, different content -> should import as Match1_imported.yrp)
	// - NewGame.yrpX (new replay)
	if err := os.MkdirAll(filepath.Join(srcRoot, "deck"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcRoot, "replay"), 0o755); err != nil {
		t.Fatal(err)
	}
	brandNewDeck := []byte("#main\n46986414\n#extra\n!side\n")
	_ = os.WriteFile(filepath.Join(srcRoot, "deck", "SameDeck.ydk"), existingDeck, 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "deck", "BrandNew.ydk"), brandNewDeck, 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "deck", "BrandNewCopy.ydk"), brandNewDeck, 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "replay", "Match1.yrp"), []byte("DIFFERENT_REPLAY_BYTES"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "replay", "NewGame.yrpX"), []byte("YRPX_BYTES"), 0o644)

	// Self-directory guard
	if _, err := ScanLegacyYGOPro(destRoot, destRoot); err == nil {
		t.Fatal("expected error when scanning current client directory itself")
	}

	plan, err := ScanLegacyYGOPro(destRoot, srcRoot)
	if err != nil {
		t.Fatalf("ScanLegacyYGOPro failed: %v", err)
	}
	if len(plan.NewDecks) != 1 {
		t.Fatalf("expected 1 new deck, got %d (%+v)", len(plan.NewDecks), plan.NewDecks)
	}
	if plan.DuplicateDecks != 2 {
		t.Fatalf("expected 2 duplicate decks (1 existing + 1 intra-source), got %d", plan.DuplicateDecks)
	}
	if len(plan.NewReplays) != 2 {
		t.Fatalf("expected 2 new replays, got %d", len(plan.NewReplays))
	}

	res, err := ImportLegacyYGOPro(destRoot, plan, true, true)
	if err != nil {
		t.Fatalf("ImportLegacyYGOPro failed: %v", err)
	}
	if res.DecksImported != 1 || res.ReplaysImported != 2 || res.DuplicatesSkipped != 2 || res.Failed != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}

	// Verify existing Match1.yrp was NOT overwritten, and collision copy was created
	gotOrig, err := os.ReadFile(filepath.Join(destRoot, "replay", "Match1.yrp"))
	if err != nil || !bytes.Equal(gotOrig, existingReplay) {
		t.Fatalf("existing replay was modified: %q, err=%v", gotOrig, err)
	}
	gotColl, err := os.ReadFile(filepath.Join(destRoot, "replay", "Match1_imported.yrp"))
	if err != nil || string(gotColl) != "DIFFERENT_REPLAY_BYTES" {
		t.Fatalf("expected Match1_imported.yrp with imported content, got %q, err=%v", gotColl, err)
	}

	// Re-scanning after import should find 0 new items and skip all as duplicates
	plan2, err := ScanLegacyYGOPro(destRoot, srcRoot)
	if err != nil {
		t.Fatalf("second ScanLegacyYGOPro failed: %v", err)
	}
	if len(plan2.NewDecks) != 0 || len(plan2.NewReplays) != 0 {
		t.Fatalf("expected 0 new items on re-scan, got decks=%d replays=%d", len(plan2.NewDecks), len(plan2.NewReplays))
	}
}

func makeTestPNG(t *testing.T, path string, col color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCustomCoverP2ConfigAndArtCache(t *testing.T) {
	dir := t.TempDir()
	cfg := LoadSystemConfig(dir)
	cfg.CustomCover = filepath.Join(dir, "p1_sleeve.png")
	cfg.CustomCoverP2 = filepath.Join(dir, "p2_sleeve.png")
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save config failed: %v", err)
	}
	loaded := LoadSystemConfig(dir)
	if loaded.CustomCover != cfg.CustomCover || loaded.CustomCoverP2 != cfg.CustomCoverP2 {
		t.Fatalf("config sleeve round-trip mismatch: got p1=%q p2=%q", loaded.CustomCover, loaded.CustomCoverP2)
	}

	makeTestPNG(t, cfg.CustomCover, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	makeTestPNG(t, cfg.CustomCoverP2, color.RGBA{R: 220, G: 40, B: 80, A: 255})

	ac := NewArtCache(dir, false, nil)
	defaultBack := ac.CardBack()
	if ac.CardBackForPlayer(0) != defaultBack || ac.CardBackForPlayer(1) != defaultBack {
		t.Fatal("expected both players to use default card back initially")
	}

	if !ac.SetCustomCardBack(cfg.CustomCover) {
		t.Fatal("SetCustomCardBack failed")
	}
	p1Back := ac.CardBackForPlayer(0)
	if p1Back == defaultBack {
		t.Fatal("expected player 0 card back to update")
	}
	if ac.CardBackForPlayer(1) != defaultBack {
		t.Fatal("expected player 1 card back to remain default when only player 0 sleeve is set")
	}

	if !ac.SetCustomCardBackP2(cfg.CustomCoverP2) {
		t.Fatal("SetCustomCardBackP2 failed")
	}
	p2Back := ac.CardBackForPlayer(1)
	if p2Back == defaultBack || p2Back == p1Back {
		t.Fatal("expected player 1 card back to use distinct custom sleeve")
	}

	if !ac.SetCustomCardBackP2("") {
		t.Fatal("clearing SetCustomCardBackP2 failed")
	}
	if ac.CardBackForPlayer(1) != defaultBack {
		t.Fatal("expected player 1 card back to revert to default")
	}
}
