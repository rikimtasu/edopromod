package audio

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func makeTinyTestWAV(samples int) []byte {
	dataBytes := samples * 4 // stereo int16
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 2) // stereo
	binary.LittleEndian.PutUint32(buf[24:28], TargetSampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], TargetSampleRate*4)
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	for i := 0; i < samples*2; i++ {
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(1200))
	}
	return buf
}

func TestGranularSFXFallbacksAndAssetPackHotSwap(t *testing.T) {
	root := t.TempDir()
	baseSound := filepath.Join(root, "sound")
	if err := os.MkdirAll(baseSound, 0o755); err != nil {
		t.Fatal(err)
	}
	baseWav := makeTinyTestWAV(64)
	for _, name := range []string{"specialsummon.wav", "activate.wav", "damage.wav"} {
		if err := os.WriteFile(filepath.Join(baseSound, name), baseWav, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	eng := NewHeadlessEngine(root, Config{EnableSound: true, EnableMusic: false, SoundVolume: 1})
	defer eng.Close()

	// Without a pack, granular Master Duel SFX keys must fall back cleanly to standard EDOPro SFX.
	eng.PlaySFX(SFXSummonSynchro)
	eng.PlaySFX(SFXChainHigh)
	eng.PlaySFX(SFXLethal)

	eng.mu.Lock()
	voiceCount := len(eng.voices)
	_, hasFallbackSummon := eng.sfxCache[SFXSpecialSummon]
	_, hasFallbackAct := eng.sfxCache[SFXActivate]
	_, hasFallbackDmg := eng.sfxCache[SFXDamage]
	eng.mu.Unlock()
	if voiceCount != 3 || !hasFallbackSummon || !hasFallbackAct || !hasFallbackDmg {
		t.Fatalf("expected 3 fallback SFX voices (got %d, cache summon=%v act=%v dmg=%v)", voiceCount, hasFallbackSummon, hasFallbackAct, hasFallbackDmg)
	}

	// Activate a lightweight pack providing a dedicated summon_synchro.wav.
	packDir := filepath.Join(root, "packs", "md-lite")
	packSound := filepath.Join(packDir, "sound")
	if err := os.MkdirAll(packSound, 0o755); err != nil {
		t.Fatal(err)
	}
	packWav := makeTinyTestWAV(128)
	if err := os.WriteFile(filepath.Join(packSound, "summon_synchro.wav"), packWav, 0o644); err != nil {
		t.Fatal(err)
	}

	eng.SetAssetPack(packDir)
	eng.PlaySFX(SFXSummonSynchro)

	eng.mu.Lock()
	pcm, hasPackSynchro := eng.sfxCache[SFXSummonSynchro]
	eng.mu.Unlock()
	if !hasPackSynchro || len(pcm) != 256 {
		t.Fatalf("expected pack summon_synchro.wav (256 stereo samples), got ok=%v len=%d", hasPackSynchro, len(pcm))
	}

	// Clearing the pack restores base fallback cleanly.
	eng.SetAssetPack("")
	eng.mu.Lock()
	_, stillPackFile := eng.sfxFiles[SFXSummonSynchro]
	eng.mu.Unlock()
	if stillPackFile {
		t.Fatal("expected summon_synchro pack file to be cleared after reverting to default pack")
	}
}
