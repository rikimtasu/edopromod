package audio

import (
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestAudioEngineDiscoveryAndMixing(t *testing.T) {
	root := filepath.Join("..", "..", "..", "build", "gframe")
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: true,
		SoundVolume: 0.8,
		MusicVolume: 0.7,
	})
	defer eng.Close()

	if eng.SFXCount() == 0 {
		t.Fatalf("expected SFX wav files in %s/sound, got 0", root)
	}
	if eng.BGMCategoryCount() < 5 {
		t.Fatalf("expected BGM categories in %s/sound/BGM, got %d", root, eng.BGMCategoryCount())
	}

	// Play real WAV SFX and verify mixer produces non-zero PCM
	eng.PlaySFX(SFXSummon)
	buf := make([]byte, 4096)
	n := eng.MixPCM(buf)
	if n != len(buf) {
		t.Fatalf("expected %d mixed bytes, got %d", len(buf), n)
	}
	if peakPCM(buf) == 0 {
		t.Fatalf("expected non-zero PCM signal from SFXSummon")
	}

	// Play real MP3 BGM (menu) and verify mixer produces non-zero PCM after fade-in starts
	eng.PlayBGM(BGMMenu)
	if eng.CurrentBGM() != BGMMenu {
		t.Fatalf("expected current BGM %q, got %q", BGMMenu, eng.CurrentBGM())
	}
	// Mix 0.5 seconds of audio so fade-in ramps past intro silence
	big := make([]byte, 44100*2)
	eng.MixPCM(big)
	if peakPCM(big) == 0 {
		// Some MP3 tracks have a short intro silence; advance a bit further
		for i := 0; i < 6 && peakPCM(big) == 0; i++ {
			eng.MixPCM(big)
		}
	}
	if peakPCM(big) == 0 {
		t.Fatalf("expected non-zero PCM signal from BGMMenu mp3 track")
	}

	// Verify master mute zeroes output immediately
	eng.SetMuted(true)
	eng.MixPCM(buf)
	if peakPCM(buf) != 0 {
		t.Fatalf("expected silence when muted, got peak=%d", peakPCM(buf))
	}
}

func peakPCM(buf []byte) int {
	peak := 0
	for i := 0; i+1 < len(buf); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(buf[i:])))
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	return peak
}
