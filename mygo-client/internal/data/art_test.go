package data

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestArtCacheLRUAndFailedTTL(t *testing.T) {
	ac := NewArtCache(t.TempDir(), false, nil)
	ac.SetMaxEntries(16)

	bm := makeCardBackBitmap()
	ac.mu.Lock()
	for id := uint32(1); id <= 20; id++ {
		ac.putBitmapLocked(id, bm)
	}
	ac.mu.Unlock()

	if got := ac.Len(); got != 16 {
		t.Fatalf("expected ArtCache LRU len=16, got %d", got)
	}
	ac.mu.Lock()
	_, hasOldest := ac.bitmaps[1]
	_, hasNewest := ac.bitmaps[20]
	ac.mu.Unlock()
	if hasOldest {
		t.Fatalf("expected oldest entry id=1 to be evicted")
	}
	if !hasNewest {
		t.Fatalf("expected newest entry id=20 to remain cached")
	}

	// Failed retry TTL should expire entries older than artFailedRetryTTL.
	now := time.Now()
	ac.mu.Lock()
	ac.failed[42] = now.Add(-artFailedRetryTTL - time.Second)
	ac.failed[43] = now
	expired := ac.isFailedRecentlyLocked(42, now)
	stillFresh := ac.isFailedRecentlyLocked(43, now)
	ac.mu.Unlock()
	if expired {
		t.Fatalf("expected expired failed entry 42 to be retryable")
	}
	if !stillFresh {
		t.Fatalf("expected recent failed entry 43 to stay suppressed")
	}
}

func TestCustomPlayerAvatarLoadsResetsAndKeepsLastValidImage(t *testing.T) {
	root := t.TempDir()
	avatarPath := filepath.Join(root, "avatar.png")
	avatar := image.NewRGBA(image.Rect(0, 0, 24, 24))
	avatar.SetRGBA(12, 12, color.RGBA{R: 40, G: 160, B: 220, A: 255})
	file, err := os.Create(avatarPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, avatar); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	ac := NewArtCache(root, false, nil)
	if !ac.SetCustomPlayerAvatar(avatarPath) {
		t.Fatal("SetCustomPlayerAvatar rejected a valid PNG")
	}
	loaded := ac.PlayerAvatar()
	if loaded == nil {
		t.Fatal("PlayerAvatar returned nil after loading a valid PNG")
	}
	if ac.SetCustomPlayerAvatar(filepath.Join(root, "missing.png")) {
		t.Fatal("SetCustomPlayerAvatar accepted a missing file")
	}
	if ac.PlayerAvatar() != loaded {
		t.Fatal("invalid avatar selection replaced the last valid avatar")
	}
	if !ac.SetCustomPlayerAvatar("") || ac.PlayerAvatar() != nil {
		t.Fatal("clearing the avatar did not restore the default state")
	}
}

func TestUnifiedCardArtStyleResolutionAndCacheInvalidation(t *testing.T) {
	if got := ResolveCardArtStyle(ArtStyleAuto, "Japanese"); got != ArtStyleOCG {
		t.Fatalf("Auto + Japanese = %q, want %q", got, ArtStyleOCG)
	}
	if got := ResolveCardArtStyle(ArtStyleAuto, "Chinese (Simplified)"); got != ArtStyleSC {
		t.Fatalf("Auto + Chinese = %q, want %q", got, ArtStyleSC)
	}
	if got := ResolveCardArtStyle(ArtStyleAuto, "English"); got != ArtStyleTCG {
		t.Fatalf("Auto + English = %q, want %q", got, ArtStyleTCG)
	}
	if got := ParseCardArtStyle(CardArtStyleLabel(ArtStyleArtwork)); got != ArtStyleArtwork {
		t.Fatalf("ParseCardArtStyle(Artwork label) = %q, want %q", got, ArtStyleArtwork)
	}

	root := t.TempDir()
	writePNG := func(rel string, w, h int, c color.RGBA) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		f, err := os.Create(full)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}

	// Distinct dimensions let us verify which unified art style loaded cleanly.
	writePNG(filepath.Join("pics", "100.png"), 100, 145, color.RGBA{R: 20, G: 80, B: 200, A: 255})
	writePNG(filepath.Join("pics", "ocg", "100.png"), 110, 160, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	writePNG(filepath.Join("pics", "sc", "100.png"), 120, 175, color.RGBA{R: 40, G: 180, B: 60, A: 255})
	writePNG(filepath.Join("pics", "ygopro", "100.png"), 130, 190, color.RGBA{R: 180, G: 160, B: 40, A: 255})

	ac := NewArtCacheWithStyle(root, ArtStyleAuto, "English", nil)
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected TCG art in Auto+English")
	} else if w, h := bm.Size(); w != 100 || h != 145 {
		t.Fatalf("Auto+English size = %dx%d, want 100x145 (TCG)", w, h)
	}

	// Switching to SC invalidates cache and picks pics/sc/100.png!
	ac.SetArtStyle(ArtStyleSC, "English")
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected SC art")
	} else if w, h := bm.Size(); w != 120 || h != 175 {
		t.Fatalf("SC size = %dx%d, want 120x175", w, h)
	}

	// Switching to YGOPro picks pics/ygopro/100.png!
	ac.SetArtStyle(ArtStyleYGOPro, "English")
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected YGOPro art")
	} else if w, h := bm.Size(); w != 130 || h != 190 {
		t.Fatalf("YGOPro size = %dx%d, want 130x190", w, h)
	}

	// Switching to Full Artwork crops the illustration cleanly (and clears fullArt cache too)!
	ac.SetArtStyle(ArtStyleArtwork, "English")
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected cropped artwork in ArtStyleArtwork")
	} else if w, h := bm.Size(); w >= 110 || h >= 160 {
		t.Fatalf("ArtStyleArtwork should return cropped illustration smaller than full card, got %dx%d", w, h)
	}

	// DecodeCardArtImage (used by ExportDeckPNGWithStyle) matches the exact same unified pipeline!
	if img := DecodeCardArtImage(root, 100, ArtStyleSC); img == nil || img.Bounds().Dx() != 120 {
		t.Fatalf("DecodeCardArtImage(SC) unexpected: %v", img)
	}
	if img := DecodeCardArtImage(root, 100, ArtStyleArtwork); img == nil || img.Bounds().Dx() >= 110 {
		t.Fatalf("DecodeCardArtImage(Artwork) should crop illustration, got %v", img)
	}
}
