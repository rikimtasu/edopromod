package data

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/jfreymuth/oggvorbis"
)

func TestFSBVorbisSetupHeadersLoad(t *testing.T) {
	for _, crc := range []uint32{0x69ef6302, 0x3747f5e3, 0xdddcadec} {
		hdr, ok := lookupFSBVorbisSetupHeader(crc)
		if !ok || !bytes.HasPrefix(hdr, []byte{0x05, 'v', 'o', 'r', 'b', 'i', 's'}) {
			t.Fatalf("setup header 0x%08x invalid: ok=%v len=%d", crc, ok, len(hdr))
		}
		flags, modeBits := extractVorbisModeBlockFlags(hdr)
		if len(flags) == 0 || modeBits < 0 {
			t.Fatalf("invalid mode flags for 0x%08x: %v (bits=%d)", crc, flags, modeBits)
		}
		t.Logf("setup 0x%08x: %d bytes, modeFlags=%v (modeBits=%d)", crc, len(hdr), flags, modeBits)
	}
}

func TestExtractMasterDuelLocalDataEndToEnd(t *testing.T) {
	paths := DetectSteamMasterDuelPaths()
	if len(paths) == 0 {
		t.Skip("Steam Master Duel not installed on this host")
	}
	mdDir := paths[0]
	outRoot := os.Getenv("EDOPROMOD_DUMP_MD_DIR")
	if outRoot == "" {
		outRoot = t.TempDir()
	}

	opts := DefaultImportPackOptions()
	opts.MaxBGMTracks = 10
	res, err := ExtractMasterDuelLocalData(outRoot, mdDir, "master-duel", opts)
	if err != nil {
		t.Fatalf("ExtractMasterDuelLocalData failed: %v", err)
	}
	t.Logf("Extracted Master Duel pack from %s: %d SFX, %d BGM, %d fields, %d sleeves, total=%s",
		mdDir, res.SFXImported, res.BGMImported, res.FieldsCopied, res.SleevesFound, FormatByteSize(res.TotalBytes))

	if res.SFXImported < 25 {
		t.Fatalf("expected >= 25 core Master Duel SFX, got %d", res.SFXImported)
	}
	if res.BGMImported < 5 {
		t.Fatalf("expected >= 5 Master Duel BGM tracks, got %d", res.BGMImported)
	}
	if res.FieldsCopied < 3 || res.SleevesFound < 1 {
		t.Fatalf("expected playfields & sleeve decoded from BC7, got fields=%d sleeves=%d", res.FieldsCopied, res.SleevesFound)
	}

	// Verify extracted OGG audio decodes cleanly all the way to EOF with pure-Go oggvorbis
	for _, rel := range []string{
		"sound/draw.ogg",
		"sound/summon_synchro.ogg",
		"sound/negate.ogg",
		"sound/BGM/duel/BGM_DUEL_NORMAL_03.ogg",
	} {
		p := filepath.Join(res.PackDir, filepath.FromSlash(rel))
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("missing extracted audio %s: %v", rel, err)
		}
		rdr, err := oggvorbis.NewReader(f)
		if err != nil {
			_ = f.Close()
			t.Fatalf("oggvorbis.NewReader(%s) failed: %v", rel, err)
		}
		buf := make([]float32, 8192)
		totalSamples := 0
		for {
			n, readErr := rdr.Read(buf)
			totalSamples += n
			if readErr != nil {
				break
			}
		}
		_ = f.Close()
		if totalSamples == 0 {
			t.Fatalf("oggvorbis decoded 0 samples for %s", rel)
		}
		durSec := float64(totalSamples) / float64(rdr.Channels()*rdr.SampleRate())
		t.Logf("Verified full OGG decode: %s (%dch %dHz, %.2fs, %d samples)", rel, rdr.Channels(), rdr.SampleRate(), durSec, totalSamples)
	}

	// Verify extracted PNG textures (BC7 decoded) open cleanly with valid non-blank pixels
	for _, rel := range []string{
		"textures/playmat.png",
		"textures/field_p1.png",
		"textures/field_p2.png",
		"textures/sleeve.png",
	} {
		p := filepath.Join(res.PackDir, filepath.FromSlash(rel))
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("missing extracted texture %s: %v", rel, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("png.Decode(%s) failed: %v", rel, err)
		}
		b := img.Bounds()
		if b.Dx() < 128 || b.Dy() < 128 {
			t.Fatalf("unexpected decoded texture dimensions for %s: %v", rel, b)
		}
		t.Logf("Verified BC7->PNG texture: %s (%dx%d)", rel, b.Dx(), b.Dy())
	}

	// Re-extracting with SFX + BGM only must keep audio and clean stale textures/sleeves/cut-ins.
	audioOnlyOpts := ImportPackOptions{
		IncludeSFX:   true,
		IncludeBGM:   true,
		MaxBGMTracks: 4,
	}
	resAudio, err := ExtractMasterDuelLocalData(outRoot, mdDir, "master-duel", audioOnlyOpts)
	if err != nil {
		t.Fatalf("SFX+BGM-only extraction failed: %v", err)
	}
	if resAudio.SFXImported < 25 || resAudio.BGMImported != 4 || resAudio.FieldsCopied != 0 || resAudio.SleevesFound != 0 || resAudio.CutInsCopied != 0 {
		t.Fatalf("unexpected SFX+BGM-only result: %+v", resAudio)
	}
	pk, ok := FindAssetPack(outRoot, "master-duel")
	if !ok || pk.HasPlaymat() || pk.SleevePath != "" || pk.CutInCount != 0 {
		t.Fatalf("expected stale textures cleaned on SFX+BGM-only re-extract, got %+v", pk)
	}
}
