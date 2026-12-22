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
