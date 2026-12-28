package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// IsRawMasterDuelInstall reports whether dir looks like a Steam Yu-Gi-Oh! Master Duel
// installation containing masterduel_Data/resources.resource or LocalData/<uid>/0000.
func IsRawMasterDuelInstall(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "masterduel_Data", "resources.resource")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "masterduel_Data", "data.unity3d")); err == nil {
		return true
	}
	if len(findMasterDuelLocalDataBundles(dir)) > 0 {
		return true
	}
	return false
}

// curatedMasterDuelCoreSFX maps edopromod SFX keys to exact built-in Master Duel AudioClip names
// stored inside masterduel_Data/data.unity3d -> masterduel_Data/resources.resource.
var curatedMasterDuelCoreSFX = []struct {
	sfxKey   string
	clipName string
}{
	{"summon", "SE_LAND_NORMAL_MIDDLE"},
	{"specialsummon", "SE_LAND_NORMAL_HIGH"},
	{"summon_fusion", "SE_LAND_FUSION_HIGH"},
	{"summon_synchro", "SE_LAND_SYNCHRO_HIGH"},
	{"summon_xyz", "SE_LAND_XYZ_HIGH"},
	{"summon_link", "SE_LAND_LINK_HIGH"},
	{"summon_ritual", "SE_LAND_RITUAL_HIGH"},
	{"summon_pendulum", "SE_LAND_PENDULUM_HIGH"},
	{"summon_boss", "SE_MONSTER_CUTIN_LIGHT"},
	{"activate", "SE_DUELCHAIN_01"},
	{"chain", "SE_DUELCHAIN_STACK01_2nd"},
	{"chain_high", "SE_DUELCHAIN_STACK01_4th"},
	{"chain_resolve", "SE_DUELCHAIN_RESOLVE01"},
	{"negate", "SE_EFFECT_INVALID"},
	{"attack", "SE_ATTACK_A_LIGHT_DEFAULT_01"},
	{"directattack", "SE_DIRECT_ATTACK_PLAYER"},
	{"damage", "SE_COST_DAMAGE"},
	{"lethal", "SE_CARD_FINISH_BREAK_01"},
	{"gainlp", "SE_LP_RECOVERY_PLAYER"},
	{"destroyed", "SE_CARDBREAK_01"},
	{"banished", "SE_EXCLUSION_ABSORB"},
	{"draw", "SE_CARD_DRAW_01"},
	{"set", "SE_LAND_MT_SET"},
	{"flip", "SE_DISP_DEFENS"},
	{"phase", "SE_PHASE_MAIN1"},
	{"nextturn", "SE_NEXT_TURN_PLAYER"},
	{"shuffle", "SE_CARD_DECK_CHECK"},
	{"equip", "SE_BUFF_ATTACK"},
	{"coinflip", "SE_COIN_DECIDE"},
	{"diceroll", "SE_DICE_ROLL"},
	{"addcounter", "SE_CARD_COUNTER"},
	{"removecounter", "SE_CARD_COUNTER"},
	{"playerenter", "SE_DUEL_ENTRY_VS"},
	{"chatmessage", "SE_POPUP"},
}

var curatedMasterDuelBuiltInBGM = []struct {
	cat      string
	clipName string
}{
	{"duel", "BGM_DUEL_NORMAL_03"},
	{"advantage", "BGM_DUEL_KEYCARD_03"},
	{"disadvantage", "BGM_DUEL_CLIMAX_03"},
	{"deck", "BGM_TUTORIAL_01"},
	{"win", "SE_DUEL_WIN"},
	{"lose", "SE_DUEL_LOSE"},
}

var curatedMasterDuelLocalDataBGM = []struct {
	cat       string
	assetPath string
}{
	{"menu", "Sound/AudioClip/BGM/BGM_MENU_01"},
	{"menu", "Sound/AudioClip/BGM/BGM_MENU_02"},
	{"duel", "Sound/AudioClip/BGM/BGM_DUEL_NORMAL_01"},
	{"duel", "Sound/AudioClip/BGM/BGM_DUEL_NORMAL_02"},
	{"duel", "Sound/AudioClip/BGM/BGM_DUEL_NORMAL_04"},
	{"duel", "Sound/AudioClip/BGM/BGM_DUEL_NORMAL_05"},
	{"advantage", "Sound/AudioClip/BGM/BGM_DUEL_KEYCARD_01"},
	{"advantage", "Sound/AudioClip/BGM/BGM_DUEL_KEYCARD_02"},
	{"advantage", "Sound/AudioClip/BGM/BGM_DUEL_KEYCARD_04"},
	{"disadvantage", "Sound/AudioClip/BGM/BGM_DUEL_CLIMAX_01"},
	{"disadvantage", "Sound/AudioClip/BGM/BGM_DUEL_CLIMAX_02"},
	{"disadvantage", "Sound/AudioClip/BGM/BGM_DUEL_CLIMAX_04"},
	{"deck", "Sound/AudioClip/BGM/BGM_SOLO_01"},
}

var curatedMasterDuelLocalDataTextures = []struct {
	destRel    string
	assetPath  string
	isSleeve   bool
	isCutIn    bool
	trimOpaque bool
}{
	// Master Duel widescreen backdrop playmat + auto-trimmed dual Duel Fields + classic sleeve
	{"textures/playmat.png", "WallPaper/WallPaper0001/tcg/WallPaper0001_2", false, false, true},
	{"textures/field_p1.png", "Images/Field/HighEnd_HD/FieldIcon1090001", false, false, true},
	{"textures/field_p2.png", "Images/Field/HighEnd_HD/FieldIcon1090002", false, false, true},
	{"textures/sleeve.png", "Protector/tcg/0002/ProtectorIcon1070002", true, false, false},
	// Extra curated playfields & sleeves
	{"textures/md_field_03.png", "Images/Field/HighEnd_HD/FieldIcon1090003", false, false, true},
	{"textures/md_field_04.png", "Images/Field/HighEnd_HD/FieldIcon1090004", false, false, true},
	{"textures/md_wallpaper_02.png", "WallPaper/WallPaper0002/tcg/WallPaper0002_2", false, false, true},
	{"textures/md_sleeve_03.png", "Protector/tcg/0003/ProtectorIcon1070003", true, false, false},
	// Real Master Duel high-res transparent Ace Monster Cut-In (Blue-Eyes Chaos MAX Dragon)
	{"textures/cutins/55410871.png", "WallPaper/WallPaper0001/tcg/WallPaper0001_1", false, true, false},
}

// findMasterDuelLocalDataBundles locates LocalData/<uid>/0000 inside a Steam Master Duel install.
func findMasterDuelLocalDataBundles(mdDir string) []string {
	var roots []string
	ld := filepath.Join(mdDir, "LocalData")
	if entries, err := os.ReadDir(ld); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			cand := filepath.Join(ld, ent.Name(), "0000")
			if st, err := os.Stat(cand); err == nil && st.IsDir() {
				roots = append(roots, cand)
			}
		}
	}
	sa := filepath.Join(mdDir, "masterduel_Data", "StreamingAssets", "AssetBundle")
	if st, err := os.Stat(sa); err == nil && st.IsDir() {
		roots = append(roots, sa)
	}
	return roots
}

func lookupMasterDuelBundle(bundleRoots []string, assetPath string) string {
	h := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(assetPath)))
	sub := h[:2]
	for _, r := range bundleRoots {
		cand := filepath.Join(r, sub, h)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

// ExtractMasterDuelLocalData selectively extracts ONLY curated Master Duel SFX, BGM,
// 2D playfields, and card sleeves directly from a local Steam Yu-Gi-Oh! Master Duel
// installation into <root>/packs/<packID>/ (~45–75 MB total, pure Go, zero external tools).
func ExtractMasterDuelLocalData(root, mdDir, packID string, opts ImportPackOptions) (*ImportPackResult, error) {
	mdDir = strings.TrimSpace(mdDir)
	if !IsRawMasterDuelInstall(mdDir) {
		return nil, fmt.Errorf("not a Steam Master Duel installation: %s", mdDir)
	}
	packID = sanitizePackID(packID)
	if packID == "" {
		packID = "master-duel"
	}
	if opts.MaxBGMTracks <= 0 {
		opts.MaxBGMTracks = 16
	}

	if !opts.HasAnyCategory() {
		return nil, fmt.Errorf("select at least one asset category to import")
	}
	packDir := filepath.Join(PacksRoot(root), packID)
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		return nil, err
	}
	cleanUnselectedPackCategories(packDir, opts)
	res := &ImportPackResult{
		PackID:  packID,
		PackDir: packDir,
	}

	// 1. Extract core Duel SFX + built-in BGM from masterduel_Data/data.unity3d + resources.resource
	d3dPath := filepath.Join(mdDir, "masterduel_Data", "data.unity3d")
	resPath := filepath.Join(mdDir, "masterduel_Data", "resources.resource")
	if opts.IncludeSFX || opts.IncludeBGM {
		if _, err1 := os.Stat(d3dPath); err1 == nil {
			if resFile, err2 := os.Open(resPath); err2 == nil {
				defer resFile.Close()
				if ra, err := ReadUnityFSNode(d3dPath, "resources.assets"); err == nil {
					clips := ParseUnityAudioClipsInAssets(ra, "resources.resource")
					byName := make(map[string]unityAudioClipRef, len(clips))
					for _, c := range clips {
						byName[c.Name] = c
					}

					writeClip := func(ref unityAudioClipRef, destPath string) (int64, error) {
						buf := make([]byte, ref.Size)
						if _, err := resFile.ReadAt(buf, int64(ref.Offset)); err != nil {
							return 0, err
						}
						ogg, err := FSB5ToOgg(buf)
						if err != nil {
							return 0, err
						}
						if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
							return 0, err
						}
						if err := os.WriteFile(destPath, ogg, 0o644); err != nil {
							return 0, err
						}
						return int64(len(ogg)), nil
					}

					if opts.IncludeSFX {
						for _, item := range curatedMasterDuelCoreSFX {
							ref, ok := byName[item.clipName]
							if !ok {
								continue
							}
							dest := filepath.Join(packDir, "sound", item.sfxKey+".ogg")
							if n, err := writeClip(ref, dest); err == nil {
								res.SFXImported++
								res.TotalBytes += n
							}
						}
					}
					if opts.IncludeBGM {
						for _, item := range curatedMasterDuelBuiltInBGM {
							if res.BGMImported >= opts.MaxBGMTracks {
								break
							}
							ref, ok := byName[item.clipName]
							if !ok {
								continue
							}
							dest := filepath.Join(packDir, "sound", "BGM", item.cat, item.clipName+".ogg")
							if n, err := writeClip(ref, dest); err == nil {
								res.BGMImported++
								res.TotalBytes += n
							}
						}
					}
				}
			}
		}
	}

	// 2. O(1) CRC32 selective lookup into LocalData/<uid>/0000 for curated BGM + Playfields + Sleeves
	bundleRoots := findMasterDuelLocalDataBundles(mdDir)
	if len(bundleRoots) > 0 {
		if opts.IncludeBGM {
			for _, item := range curatedMasterDuelLocalDataBGM {
				if res.BGMImported >= opts.MaxBGMTracks {
					break
				}
				bp := lookupMasterDuelBundle(bundleRoots, item.assetPath)
				if bp == "" {
					continue
				}
				nodes, err := UnpackUnityFSNodes(bp)
				if err != nil {
					continue
				}
				for _, nodeData := range nodes {
					if bytes.HasPrefix(nodeData, []byte("FSB5")) {
						ogg, err := FSB5ToOgg(nodeData)
						if err != nil {
							break
						}
						stem := filepath.Base(item.assetPath)
						dest := filepath.Join(packDir, "sound", "BGM", item.cat, stem+".ogg")
						_ = os.MkdirAll(filepath.Dir(dest), 0o755)
						if err := os.WriteFile(dest, ogg, 0o644); err == nil {
							res.BGMImported++
							res.TotalBytes += int64(len(ogg))
						}
						break
					}
				}
			}
		}

		if opts.IncludeFields || opts.IncludeSleeves || opts.IncludeCutIns {
			for _, item := range curatedMasterDuelLocalDataTextures {
				if item.isCutIn && !opts.IncludeCutIns {
					continue
				}
				if item.isSleeve && !opts.IncludeSleeves {
					continue
				}
				if !item.isCutIn && !item.isSleeve && !opts.IncludeFields {
					continue
				}
				bp := lookupMasterDuelBundle(bundleRoots, item.assetPath)
				if bp == "" {
					continue
				}
				nodes, err := UnpackUnityFSNodes(bp)
				if err != nil {
					continue
				}
				var cab, resS []byte
				for k, v := range nodes {
					if strings.HasSuffix(k, ".resS") {
						resS = v
					} else if !strings.HasSuffix(k, ".resource") {
						cab = v
					}
				}
				w, h, fmtID, pixels, ok := ParseUnityTexture2D(cab, resS)
				if !ok {
					continue
				}
				rgba, err := DecodeUnityTexture2D(w, h, fmtID, pixels)
				if err != nil {
					continue
				}
				if item.trimOpaque {
					rgba = trimTransparentMargins(rgba)
				}
				var pngBuf bytes.Buffer
				if err := png.Encode(&pngBuf, rgba); err != nil {
					continue
				}
				dest := filepath.Join(packDir, filepath.FromSlash(item.destRel))
				_ = os.MkdirAll(filepath.Dir(dest), 0o755)
				if err := os.WriteFile(dest, pngBuf.Bytes(), 0o644); err == nil {
					res.TotalBytes += int64(pngBuf.Len())
					switch {
					case item.isCutIn:
						res.CutInsCopied++
					case item.isSleeve:
						res.SleevesFound++
					default:
						res.FieldsCopied++
					}
				}
			}
		}
	}

	displayName := strings.TrimSpace(opts.DisplayName)
	if displayName == "" {
		displayName = "Master Duel"
	}
	mf := packManifest{
		Name:        displayName,
		Description: fmt.Sprintf("Extracted from Master Duel (%d SFX, %d BGM, %d fields, %d sleeves, %d cut-ins)", res.SFXImported, res.BGMImported, res.FieldsCopied, res.SleevesFound, res.CutInsCopied),
		Source:      mdDir,
		SFXGain:     1.25,
		BGMGain:     1.35,
	}
	if raw, err := json.MarshalIndent(mf, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(packDir, "pack.json"), raw, 0o644)
	}
	return res, nil
}

// trimTransparentMargins crops fully transparent outer padding from Master Duel
// FieldIcon textures so they fill the 3D playmat cleanly edge-to-edge.
func trimTransparentMargins(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if src.RGBAAt(x, y).A > 16 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX <= minX || maxY <= minY {
		return src
	}
	w, h := maxX-minX+1, maxY-minY+1
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := (minY+y)*src.Stride + minX*4
		dstOff := y * out.Stride
		copy(out.Pix[dstOff:dstOff+w*4], src.Pix[srcOff:srcOff+w*4])
	}
	return out
}
