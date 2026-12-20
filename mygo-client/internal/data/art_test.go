package data

import (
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
