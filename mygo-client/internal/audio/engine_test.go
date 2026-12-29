package audio

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Keep the mixer tests independent of downloaded assets and the player's
// jukebox preferences, which these tests modify.
func audioTestRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sound := filepath.Join(root, "sound")
	wav := makeTinyTestWAV(4096)
	for _, cat := range []BGMCategory{BGMMenu, BGMDeck, BGMDuel, BGMWin, BGMLose} {
		dir := filepath.Join(sound, "BGM", string(cat))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, string(cat)+".wav"), wav, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(sound, "Summon.WAV"), wav, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAudioEngineDiscoveryAndMixing(t *testing.T) {
	root := audioTestRoot(t)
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

	// Let the effect finish so only music contributes to the next buffer.
	eng.MixPCM(make([]byte, 4096*4))
	eng.PlayBGM(BGMMenu)
	if eng.CurrentBGM() != BGMMenu {
		t.Fatalf("expected current BGM %q, got %q", BGMMenu, eng.CurrentBGM())
	}
	big := make([]byte, 44100*2)
	eng.MixPCM(big)
	if peakPCM(big) == 0 {
		t.Fatalf("expected non-zero PCM signal from BGMMenu track")
	}

	// Verify master mute zeroes output immediately
	eng.SetMuted(true)
	eng.MixPCM(buf)
	if peakPCM(buf) != 0 {
		t.Fatalf("expected silence when muted, got peak=%d", peakPCM(buf))
	}
}

func TestAudioFormatsJukeboxAndCustomization(t *testing.T) {
	// Verify multi-format extensions (.wav, .mp3, .ogg, .flac, .aiff)
	for _, ext := range []string{".wav", ".mp3", ".ogg", ".flac", ".aiff", ".aif"} {
		if !IsSupportedAudioExt(ext) {
			t.Fatalf("expected %s to be supported", ext)
		}
	}

	root := audioTestRoot(t)
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: true,
		SoundVolume: 0.8,
		MusicVolume: 0.7,
	})
	defer eng.Close()

	tracks := eng.ListAllBGMTracks()
	if len(tracks) < 2 {
		t.Fatalf("expected >=2 tracks in Jukebox library, got %d", len(tracks))
	}

	// Test Jukebox playback controls: PlayTrack, Next, Prev, Pause, Lock mode
	eng.PlayTrack(tracks[0].Path, tracks[0].Category)
	st0 := eng.PlaybackStatus()
	if st0.Title == "" || st0.Format == "" {
		t.Fatalf("expected populated Jukebox status, got %+v", st0)
	}

	eng.PlayNextTrack()
	st1 := eng.PlaybackStatus()
	if st1.Path == st0.Path {
		t.Fatalf("expected PlayNextTrack to advance track from %s", st0.Path)
	}

	eng.PlayPrevTrack()
	stBack := eng.PlaybackStatus()
	if stBack.Path != st0.Path {
		t.Fatalf("expected PlayPrevTrack to return to %s, got %s", st0.Path, stBack.Path)
	}

	if !eng.TogglePauseBGM() || !eng.PlaybackStatus().Paused {
		t.Fatalf("expected TogglePauseBGM to pause playback")
	}
	eng.TogglePauseBGM()

	// Lock mode should ignore contextual PlayBGM transitions
	eng.SetJukeboxMode(JukeboxLock)
	lockedPath := eng.PlaybackStatus().Path
	eng.PlayBGM(BGMWin)
	if eng.PlaybackStatus().Path != lockedPath {
		t.Fatalf("expected JukeboxLock to preserve track %s, switched to %s", lockedPath, eng.PlaybackStatus().Path)
	}
	eng.SetJukeboxMode(JukeboxAuto)
}

func TestJukeboxSeekAndStateAssignment(t *testing.T) {
	root := audioTestRoot(t)
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: true,
		SoundVolume: 0.8,
		MusicVolume: 0.7,
	})
	defer eng.Close()

	tracks := eng.ListAllBGMTracks()
	if len(tracks) == 0 {
		t.Fatalf("expected at least 1 BGM track")
	}
	tr := tracks[0]
	eng.PlayTrack(tr.Path, tr.Category)

	// Seek to midpoint and verify stereo alignment + progress reporting
	eng.SeekBGM(0.5)
	st := eng.PlaybackStatus()
	if st.Progress < 0.45 || st.Progress > 0.55 {
		t.Fatalf("expected progress near 0.5 after SeekBGM(0.5), got %.3f", st.Progress)
	}
	eng.SeekBGM(-1.0)
	if got := eng.PlaybackStatus().Progress; got != 0 {
		t.Fatalf("expected progress 0 after negative seek, got %.3f", got)
	}

	// Verify 1-click state BGM override assignment & clearing
	if err := eng.SetCustomBGM(BGMDuel, tr.Path); err != nil {
		t.Fatalf("SetCustomBGM failed: %v", err)
	}
	if !eng.IsTrackAssignedTo(BGMDuel, tr.Path) {
		t.Fatalf("expected track to be assigned to BGMDuel")
	}
	if err := eng.ClearCustomBGM(BGMDuel); err != nil {
		t.Fatalf("ClearCustomBGM failed: %v", err)
	}
	if eng.IsTrackAssignedTo(BGMDuel, tr.Path) {
		t.Fatalf("expected BGMDuel override to be cleared")
	}
}

func TestLowLatencyBufferConfigAndPreloadSFX(t *testing.T) {
	if hardwareBufferDuration <= 0 || hardwareBufferDuration > 50*time.Millisecond {
		t.Fatalf("hardwareBufferDuration = %v, want in (0, 50ms]", hardwareBufferDuration)
	}
	if playerBufferBytes <= 0 || playerBufferBytes%4 != 0 || playerBufferBytes > 8192 {
		t.Fatalf("playerBufferBytes = %d, want 4-byte aligned in (0, 8192]", playerBufferBytes)
	}

	root := audioTestRoot(t)
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: false,
		SoundVolume: 0.8,
	})
	defer eng.Close()

	eng.PreloadSFX()
	eng.mu.Lock()
	cached := len(eng.sfxCache)
	total := len(eng.sfxFiles)
	eng.mu.Unlock()
	if total == 0 || cached != total {
		t.Fatalf("PreloadSFX cached %d/%d SFX files", cached, total)
	}
}

func TestWinAndLoseBGMDoesNotLoopInAutoMode(t *testing.T) {
	root := audioTestRoot(t)
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: true,
		SoundVolume: 0.8,
		MusicVolume: 0.7,
	})
	defer eng.Close()

	tracks := eng.ListAllBGMTracks()
	if len(tracks) == 0 {
		t.Fatal("expected at least 1 BGM track")
	}
	sample := tracks[0].Path

	eng.PlayTrack(sample, BGMDuel)
	eng.mu.Lock()
	duelLoop := eng.bgmLoop
	eng.mu.Unlock()
	if !duelLoop {
		t.Fatal("expected BGMDuel to loop in Auto mode")
	}

	eng.PlayTrack(sample, BGMWin)
	eng.mu.Lock()
	winLoop := eng.bgmLoop
	eng.mu.Unlock()
	if winLoop {
		t.Fatal("expected BGMWin fanfare NOT to loop in Auto mode")
	}

	eng.PlayTrack(sample, BGMLose)
	eng.mu.Lock()
	loseLoop := eng.bgmLoop
	eng.mu.Unlock()
	if loseLoop {
		t.Fatal("expected BGMLose fanfare NOT to loop in Auto mode")
	}
}

type failingSeekStream struct {
	pcm    []int16
	pos    int
	closed bool
}

func (f *failingSeekStream) ReadChunk(maxSamples int) ([]int16, bool, error) {
	if f.pos+1 >= len(f.pcm) {
		return nil, true, nil
	}
	end := f.pos + maxSamples
	if end > len(f.pcm) {
		end = len(f.pcm) &^ 1
	}
	out := f.pcm[f.pos:end]
	f.pos = end
	return out, f.pos+1 >= len(f.pcm), nil
}

func (f *failingSeekStream) SeekFraction(float64) (int64, error) {
	return 0, os.ErrInvalid
}

func (f *failingSeekStream) TotalFrames() int64 { return int64(len(f.pcm) / 2) }
func (f *failingSeekStream) Close() error       { f.closed = true; return nil }

func TestBGMContinuityOnMoodFallbackAndLoopRecovery(t *testing.T) {
	root := audioTestRoot(t)
	eng := NewHeadlessEngine(root, Config{
		EnableSound: true,
		EnableMusic: true,
		SoundVolume: 0.8,
		MusicVolume: 0.7,
	})
	defer eng.Close()

	// Start duel BGM and advance playback halfway.
	eng.PlayBGM(BGMDuel)
	eng.MixPCM(make([]byte, 2048*4))
	before := eng.PlaybackStatus()
	if before.ElapsedSec <= 0 {
		t.Fatalf("expected ElapsedSec > 0 after mixing, got %v", before.ElapsedSec)
	}

	// No advantage/disadvantage directory exists in audioTestRoot: switching mood must
	// keep the active duel stream playing uninterrupted without resetting progress.
	eng.PlayBGM(BGMAdvantage)
	afterAdv := eng.PlaybackStatus()
	if afterAdv.Path != before.Path || afterAdv.ElapsedSec < before.ElapsedSec {
		t.Fatalf("expected uninterrupted BGM on advantage fallback: before=%+v after=%+v", before, afterAdv)
	}
	eng.PlayBGM(BGMDuel)
	afterDuel := eng.PlaybackStatus()
	if afterDuel.Path != before.Path || afterDuel.ElapsedSec < afterAdv.ElapsedSec {
		t.Fatalf("expected uninterrupted BGM returning to duel: before=%+v after=%+v", afterAdv, afterDuel)
	}

	// A looping stream whose SeekFraction(0) fails at EOF must reopen cleanly instead of going silent.
	eng.mu.Lock()
	eng.closeBGMStreamLocked()
	eng.bgmStream = &failingSeekStream{pcm: []int16{4000, 4000, 4000, 4000}}
	eng.bgmLoop = true
	eng.mu.Unlock()

	eng.MixPCM(make([]byte, 64))
	out := make([]byte, 4096)
	eng.MixPCM(out)
	if peakPCM(out) == 0 {
		t.Fatal("expected BGM to recover via reopen after SeekFraction failure instead of going silent")
	}

	// After a non-looping win jingle finishes, calling PlayBGM(BGMWin) or PlayBGM(BGMDuel)
	// must restart audio instead of treating currentTrack != "" as still active.
	eng.PlayBGM(BGMWin)
	eng.MixPCM(make([]byte, 6000*4)) // exhaust 4096-frame jingle
	eng.PlayBGM(BGMWin)
	outWin := make([]byte, 4096)
	eng.MixPCM(outWin)
	if peakPCM(outWin) == 0 {
		t.Fatal("expected PlayBGM to restart track after previous non-looping track ended")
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
