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

func makeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompositeSplitPlaymatAndArtCacheCutIn(t *testing.T) {
	topImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
	botImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			topImg.SetRGBA(x, y, color.RGBA{220, 20, 20, 255})
			botImg.SetRGBA(x, y, color.RGBA{20, 40, 220, 255})
		}
	}
	out := CompositeSplitPlaymat(botImg, topImg, 64, 64)
	topPx := out.RGBAAt(32, 4)
	botPx := out.RGBAAt(32, 60)
	midPx := out.RGBAAt(32, 32)
	if topPx.R < 200 || topPx.B > 40 {
		t.Fatalf("expected red opponent top half, got %+v", topPx)
	}
	if botPx.B < 200 || botPx.R > 40 {
		t.Fatalf("expected blue player bottom half, got %+v", botPx)
	}
	if midPx.R < 80 || midPx.B < 80 {
		t.Fatalf("expected smoothly blended center seam, got %+v", midPx)
	}

	root := t.TempDir()
	packDir := filepath.Join(root, "packs", "md-lite")
	cutDir := filepath.Join(packDir, "textures", "cutins")
	if err := os.MkdirAll(cutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cutDir, "89631139.png"), makeSolidPNG(t, 16, 16, color.RGBA{255, 255, 255, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	ac := NewArtCache(root, false, nil)
	if ac.CutInArt(89631139) != nil {
		t.Fatal("expected nil cut-in before activating pack")
	}
	ac.SetAssetPackDir(packDir)
	if bm := ac.CutInArt(89631139); bm == nil {
		t.Fatal("expected Blue-Eyes cut-in bitmap to load from active pack")
	}
	if ac.CutInArt(99999999) != nil {
		t.Fatal("expected nil for nonexistent cut-in")
	}
}

func TestImportAssetPackSelectiveSkipsBloatAndMapsNames(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "master_duel_extract")

	writeFile := func(rel string, body []byte) {
		p := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Lightweight audio, playfields, sleeve, and Ace cut-in
	writeFile("audio/SE_SUMMON_SYNCHRO.ogg", []byte("fake-ogg-synchro"))
	writeFile("audio/se_duel_draw.wav", []byte("fake-wav-draw"))
	writeFile("audio/SE_CHAIN_HIGH.ogg", []byte("fake-ogg-chain"))
	writeFile("BGM/BGM_DUEL_CLIMAX.mp3", []byte("fake-mp3-climax"))
	writeFile("fields/field_p1.png", makeSolidPNG(t, 8, 8, color.RGBA{20, 80, 200, 255}))
	writeFile("fields/field_p2.png", makeSolidPNG(t, 8, 8, color.RGBA{200, 40, 40, 255}))
	writeFile("sleeves/protector_gold.png", makeSolidPNG(t, 8, 8, color.RGBA{220, 180, 40, 255}))
	writeFile("cutins/89631139.png", makeSolidPNG(t, 8, 8, color.RGBA{255, 255, 255, 255}))

	// 3D Unity/Wwise bloat that must be skipped
	writeFile("LocalData/monster_3d.bundle", []byte("huge-3d-mesh"))
	writeFile("LocalData/intro.usm", []byte("movie-bloat"))
	writeFile("LocalData/voices.pck", []byte("wwise-archive"))

	opts := DefaultImportPackOptions()
	res, err := ImportAssetPackFromDir(root, src, "master-duel-lite", opts)
	if err != nil {
		t.Fatalf("ImportAssetPackFromDir failed: %v", err)
	}
	if res.SFXImported != 3 {
		t.Fatalf("SFXImported = %d, want 3", res.SFXImported)
	}
	if res.BGMImported != 1 {
		t.Fatalf("BGMImported = %d, want 1", res.BGMImported)
	}
	if res.FieldsCopied != 2 || res.SleevesFound != 1 || res.CutInsCopied != 1 {
		t.Fatalf("unexpected image counts: %+v", res)
	}
	if res.SkippedBloat != 3 {
		t.Fatalf("SkippedBloat = %d, want 3", res.SkippedBloat)
	}

	// Verify normalized destinations
	for _, rel := range []string{
		"sound/summon_synchro.ogg",
		"sound/draw.wav",
		"sound/chain_high.ogg",
		"sound/BGM/advantage/BGM_DUEL_CLIMAX.mp3",
		"textures/field_p1.png",
		"textures/field_p2.png",
		"textures/sleeve.png",
		"textures/cutins/89631139.png",
		"pack.json",
	} {
		if _, err := os.Stat(filepath.Join(res.PackDir, rel)); err != nil {
			t.Fatalf("expected imported file %s: %v", rel, err)
		}
	}

	packs := DiscoverAssetPacks(root)
	if len(packs) != 1 {
		t.Fatalf("DiscoverAssetPacks returned %d packs, want 1", len(packs))
	}
	pk := packs[0]
	if pk.ID != "master-duel-lite" || !pk.HasSplitField() || pk.SleevePath == "" || pk.SFXCount != 3 || pk.BGMCount != 1 || pk.CutInCount != 1 {
		t.Fatalf("unexpected discovered pack metadata: %+v", pk)
	}
}

func TestConfigPersistsAssetPackAndSplitPlaymat(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	cfg.ActiveAssetPack = "master-duel-lite"
	cfg.CustomPlaymat = "textures/p1.png"
	cfg.CustomPlaymatP2 = "textures/p2.png"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSystemConfig(root)
	if loaded.ActiveAssetPack != "master-duel-lite" || loaded.CustomPlaymatP2 != "textures/p2.png" {
		t.Fatalf("round-trip failed: pack=%q p2=%q", loaded.ActiveAssetPack, loaded.CustomPlaymatP2)
	}
}

func TestSteamVDFAndACFParsers(t *testing.T) {
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"G:\\Games\\Steam"
	}
	"1"
	{
		"path"		"D:\\Video_Game\\SteamLibrary"
	}
}`
	libs := parseSteamLibraryPaths(vdf)
	if len(libs) != 2 {
		t.Fatalf("expected 2 libraries, got %v", libs)
	}
	acf := `"AppState"
{
	"appid"		"1449850"
	"installdir"		"Yu-Gi-Oh!  Master Duel"
}`
	if got := parseSteamACFInstallDir(acf); got != "Yu-Gi-Oh!  Master Duel" {
		t.Fatalf("parseSteamACFInstallDir = %q, want Yu-Gi-Oh!  Master Duel", got)
	}
	if detected := DetectSteamMasterDuelPaths(); len(detected) > 0 {
		info := InspectMasterDuelInstall(detected[0])
		t.Logf("Detected local Steam Master Duel: %s (LocalData=%v, packedBundles=%d)", info.Path, info.HasLocalData, info.PackedBundleCnt)
	}
}
