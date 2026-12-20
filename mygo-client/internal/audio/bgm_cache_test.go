package audio

import (
	"fmt"
	"testing"
)

func TestBGMCacheLRUCap(t *testing.T) {
	e := NewHeadlessEngine(t.TempDir(), Config{EnableMusic: true, MusicVolume: 0.5})
	e.mu.Lock()
	e.currentTrack = "track_0.ogg"
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("track_%d.ogg", i)
		e.putBGMCacheLocked(name, []int16{1, 2, 3, 4})
	}
	_, hasPlaying := e.bgmCache["track_0.ogg"]
	_, hasEvicted := e.bgmCache["track_1.ogg"]
	_, hasNewest := e.bgmCache["track_9.ogg"]
	e.mu.Unlock()

	if got := e.BGMCacheSize(); got != maxBGMCacheTracks {
		t.Fatalf("expected BGMCacheSize=%d, got %d", maxBGMCacheTracks, got)
	}
	if !hasPlaying {
		t.Fatalf("expected currently playing track_0.ogg to be retained in bgmCache")
	}
	if hasEvicted {
		t.Fatalf("expected oldest non-playing track_1.ogg to be evicted")
	}
	if !hasNewest {
		t.Fatalf("expected newest track_9.ogg to remain in bgmCache")
	}
}
