package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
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

func TestStreamDecodeFileProgressiveWAV(t *testing.T) {
	// Verify StreamDecodeFile emits valid stereo PCM and Engine plays it with MixPCM.
	dir := t.TempDir()
	bgmDir := filepath.Join(dir, "sound", "BGM", "duel")
	if err := os.MkdirAll(bgmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wavPath := filepath.Join(bgmDir, "test_duel.wav")
	// Minimal 44100 Hz stereo 16-bit PCM WAV with 1024 stereo frames (4096 bytes)
	dataLen := 1024 * 4
	wav := make([]byte, 44+dataLen)
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(36+dataLen))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 2)
	binary.LittleEndian.PutUint32(wav[24:28], TargetSampleRate)
	binary.LittleEndian.PutUint32(wav[28:32], TargetSampleRate*4)
	binary.LittleEndian.PutUint16(wav[32:34], 4)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(dataLen))
	for i := 0; i < 1024*2; i++ {
		binary.LittleEndian.PutUint16(wav[44+i*2:], uint16(8000))
	}
	if err := os.WriteFile(wavPath, wav, 0o644); err != nil {
		t.Fatal(err)
	}

	var totalSamples int
	if err := StreamDecodeFile(wavPath, func(chunk []int16) bool {
		totalSamples += len(chunk)
		return true
	}); err != nil {
		t.Fatalf("StreamDecodeFile failed: %v", err)
	}
	if totalSamples != 2048 {
		t.Fatalf("expected 2048 stereo samples, got %d", totalSamples)
	}

	e := NewHeadlessEngine(dir, Config{EnableMusic: true, MusicVolume: 0.8})
	e.PlayBGM(BGMDuel)
	buf := make([]byte, 512)
	if n := e.MixPCM(buf); n != 512 {
		t.Fatalf("expected 512 mixed bytes, got %d", n)
	}
}

func TestBGMStreamsMP3WithoutFullPCMCache(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sound", "BGM", "menu")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Silent MPEG-1 Layer III frames: 128 kbps, 44.1 kHz, no padding.
	// 420 frames of 1152 samples give just under 11 seconds of stream.
	frame := make([]byte, 144*128000/44100)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x00})
	if err := os.WriteFile(filepath.Join(dir, "silence.mp3"), bytes.Repeat(frame, 420), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewHeadlessEngine(root, Config{EnableMusic: true, MusicVolume: 0.7})
	defer e.Close()

	e.PlayBGM(BGMMenu)
	if got := e.BGMCacheSize(); got != 0 {
		t.Fatalf("expected streaming MP3 BGM to keep BGMCacheSize()==0, got %d", got)
	}
	st := e.PlaybackStatus()
	if st.DurationSec <= 10 {
		t.Fatalf("expected valid streaming MP3 duration > 10s, got %.2fs", st.DurationSec)
	}
	// Mix across multiple chunks to verify chunk refill works cleanly.
	buf := make([]byte, 44100*4) // 1 second of stereo PCM
	if n := e.MixPCM(buf); n != len(buf) {
		t.Fatalf("expected %d mixed bytes, got %d", len(buf), n)
	}
	if st2 := e.PlaybackStatus(); st2.ElapsedSec < 0.9 {
		t.Fatalf("expected ElapsedSec >= 0.9s after mixing 1s, got %.3fs", st2.ElapsedSec)
	}
}
