package data

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AssetPack describes a lightweight, drop-in visual + audio theme pack under <root>/packs/<id>/.
// A typical Master Duel-style 2D/audio pack is ~30–180 MB (instead of 25–30 GB of 3D Unity bundles).
type AssetPack struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source,omitempty"`
	Dir         string `json:"-"`

	PlaymatPath string `json:"-"`
	FieldP1Path string `json:"-"`
	FieldP2Path string `json:"-"`
	SleevePath  string `json:"-"`

	SFXCount   int   `json:"-"`
	BGMCount   int   `json:"-"`
	CutInCount int   `json:"-"`
	SizeBytes  int64 `json:"-"`
}

// HasPlaymat reports whether this pack provides either a full playmat or split P1/P2 half-fields.
func (p AssetPack) HasPlaymat() bool {
	return p.PlaymatPath != "" || p.FieldP1Path != "" || p.FieldP2Path != ""
}

// HasSplitField reports whether this pack provides separate player and opponent half-fields.
func (p AssetPack) HasSplitField() bool {
	return p.FieldP1Path != "" && p.FieldP2Path != ""
}

// SummaryLine returns a concise human-readable inventory for the Settings UI.
func (p AssetPack) SummaryLine() string {
	var parts []string
	if p.SFXCount > 0 {
		parts = append(parts, fmt.Sprintf("%d SFX", p.SFXCount))
	}
	if p.BGMCount > 0 {
		parts = append(parts, fmt.Sprintf("%d BGM", p.BGMCount))
	}
	if p.HasSplitField() {
		parts = append(parts, "Split Field")
	} else if p.HasPlaymat() {
		parts = append(parts, "Playfield")
	}
	if p.SleevePath != "" {
		parts = append(parts, "Sleeve")
	}
	if p.CutInCount > 0 {
		parts = append(parts, fmt.Sprintf("%d Cut-ins", p.CutInCount))
	}
	if p.SizeBytes > 0 {
		parts = append(parts, FormatByteSize(p.SizeBytes))
	}
	if len(parts) == 0 {
		return "Empty pack"
	}
	return strings.Join(parts, " · ")
}

type packManifest struct {
	Name        string  `json:"name,omitempty"`
	Description string  `json:"description,omitempty"`
	Source      string  `json:"source,omitempty"`
	Playmat     string  `json:"playmat,omitempty"`
	FieldP1     string  `json:"field_p1,omitempty"`
	FieldP2     string  `json:"field_p2,omitempty"`
	Sleeve      string  `json:"sleeve,omitempty"`
	SFXGain     float64 `json:"sfx_gain,omitempty"`
	BGMGain     float64 `json:"bgm_gain,omitempty"`
}

// PacksRoot returns <root>/packs.
func PacksRoot(root string) string {
	return filepath.Join(root, "packs")
}

// FindAssetPack looks up an installed pack by ID (case-insensitive).
func FindAssetPack(root, id string) (AssetPack, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AssetPack{}, false
	}
	for _, p := range DiscoverAssetPacks(root) {
		if strings.EqualFold(p.ID, id) {
			return p, true
		}
	}
	return AssetPack{}, false
}

// DiscoverAssetPacks scans <root>/packs/* for drop-in lightweight theme/audio/cut-in packs.
func DiscoverAssetPacks(root string) []AssetPack {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	entries, err := os.ReadDir(PacksRoot(root))
	if err != nil {
		return nil
	}
	var packs []AssetPack
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		dir := filepath.Join(PacksRoot(root), ent.Name())
		packs = append(packs, scanAssetPackDir(ent.Name(), dir))
	}
	sort.Slice(packs, func(i, j int) bool {
		return strings.ToLower(packs[i].Name) < strings.ToLower(packs[j].Name)
	})
	return packs
}

func scanAssetPackDir(id, dir string) AssetPack {
	pack := AssetPack{
		ID:   id,
		Name: humanizePackName(id),
		Dir:  dir,
	}
	var mf packManifest
	if raw, err := os.ReadFile(filepath.Join(dir, "pack.json")); err == nil {
		if json.Unmarshal(raw, &mf) == nil {
			if strings.TrimSpace(mf.Name) != "" {
				pack.Name = strings.TrimSpace(mf.Name)
			}
			pack.Description = strings.TrimSpace(mf.Description)
			pack.Source = strings.TrimSpace(mf.Source)
		}
	}

	resolveImage := func(explicit string, candidates ...string) string {
		if explicit != "" {
			p := explicit
			if !filepath.IsAbs(p) {
				p = filepath.Join(dir, p)
			}
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		for _, base := range candidates {
			for _, ext := range []string{".webp", ".png", ".jpg", ".jpeg"} {
				p := filepath.Join(dir, base+ext)
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
		return ""
	}

	pack.PlaymatPath = resolveImage(mf.Playmat, "textures/playmat", "textures/field", "playmat")
	pack.FieldP1Path = resolveImage(mf.FieldP1, "textures/field_p1", "textures/mat_p1", "field_p1")
	pack.FieldP2Path = resolveImage(mf.FieldP2, "textures/field_p2", "textures/mat_p2", "field_p2")
	pack.SleevePath = resolveImage(mf.Sleeve, "textures/sleeve", "textures/cover", "sleeve")

	// Count audio, cut-ins, and total lightweight size.
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			pack.SizeBytes += info.Size()
		}
		rel, _ := filepath.Rel(dir, path)
		relSlash := strings.ToLower(filepath.ToSlash(rel))
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if isSupportedPackAudioExt(ext) {
			if strings.HasPrefix(relSlash, "sound/bgm/") {
				pack.BGMCount++
			} else if strings.HasPrefix(relSlash, "sound/") && !strings.Contains(strings.TrimPrefix(relSlash, "sound/"), "/") {
				pack.SFXCount++
			}
		} else if isSupportedPackImageExt(ext) {
			if strings.HasPrefix(relSlash, "textures/cutins/") || strings.HasPrefix(relSlash, "cutins/") {
				pack.CutInCount++
			}
		}
		return nil
	})
	return pack
}

func humanizePackName(id string) string {
	s := strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(id))
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	if len(words) == 0 {
		return id
	}
	return strings.Join(words, " ")
}

func FormatByteSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func isSupportedPackAudioExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".ogg", ".mp3", ".wav", ".flac", ".aiff", ".aif":
		return true
	default:
		return false
	}
}

func isSupportedPackImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".webp", ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}

// MasterDuelInstallInfo summarizes a detected local Steam Master Duel installation
// or extracted asset folder for the zero-bloat selective importer.
type MasterDuelInstallInfo struct {
	Found           bool
	Path            string
	HasLocalData    bool
	LocalDataPath   string
	LooseAudioCount int
	LooseImageCount int
	WEMCount        int
	PackedBundleCnt int
	HasVGMStream    bool
	HasFFmpeg       bool
}

var (
	steamVDFPathRe       = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	steamACFInstallDirRe = regexp.MustCompile(`"installdir"\s+"([^"]+)"`)
	mdHashedBundleRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}$`)
)

// parseSteamLibraryPaths extracts all Steam library folder paths from libraryfolders.vdf.
func parseSteamLibraryPaths(vdfContent string) []string {
	var out []string
	for _, m := range steamVDFPathRe.FindAllStringSubmatch(vdfContent, -1) {
		if len(m) > 1 {
			lib := strings.ReplaceAll(m[1], `\\`, `\`)
			lib = filepath.Clean(filepath.FromSlash(strings.TrimSpace(lib)))
			if lib != "" {
				out = append(out, lib)
			}
		}
	}
	return out
}

// parseSteamACFInstallDir extracts the "installdir" value from an appmanifest_*.acf file.
func parseSteamACFInstallDir(acfContent string) string {
	if m := steamACFInstallDirRe.FindStringSubmatch(acfContent); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// DetectSteamMasterDuelPaths discovers local Steam Master Duel (AppID 1449850) installations
// via Windows Registry (InstallLocation + SteamPath on any drive), Steam libraryfolders.vdf,
// appmanifest_1449850.acf, and standard fallback directories.
func DetectSteamMasterDuelPaths() []string {
	var found []string
	seenFound := map[string]bool{}
	addFound := func(cand string) {
		cand = filepath.Clean(filepath.FromSlash(strings.TrimSpace(cand)))
		if cand == "" {
			return
		}
		key := strings.ToLower(cand)
		if seenFound[key] {
			return
		}
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			seenFound[key] = true
			found = append(found, cand)
		}
	}

	steamRoots := make([]string, 0, 8)
	seenRoots := map[string]bool{}
	addRoot := func(p string) {
		p = filepath.Clean(filepath.FromSlash(strings.TrimSpace(p)))
		if p == "" || seenRoots[strings.ToLower(p)] {
			return
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			seenRoots[strings.ToLower(p)] = true
			steamRoots = append(steamRoots, p)
		}
	}

	// 1. Platform-specific detection (Windows Registry: Steam App 1449850 InstallLocation + SteamPath)
	regRoots, directGames := detectPlatformSteamRootsAndGames()
	for _, g := range directGames {
		addFound(g)
	}
	for _, r := range regRoots {
		addRoot(r)
	}

	// 2. Standard fallback Steam roots
	addRoot(`C:\Program Files (x86)\Steam`)
	addRoot(`C:\Program Files\Steam`)
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		addRoot(filepath.Join(localApp, "Steam"))
	}

	// 3. Parse libraryfolders.vdf (both steamapps/ and config/) to discover all Steam libraries
	libraryDirs := map[string]bool{}
	for _, root := range steamRoots {
		libraryDirs[filepath.Clean(root)] = true
		for _, vdfRel := range []string{
			filepath.Join("steamapps", "libraryfolders.vdf"),
			filepath.Join("config", "libraryfolders.vdf"),
		} {
			if raw, err := os.ReadFile(filepath.Join(root, vdfRel)); err == nil {
				for _, lib := range parseSteamLibraryPaths(string(raw)) {
					libraryDirs[lib] = true
				}
			}
		}
	}

	// 4. Resolve Master Duel inside every library via appmanifest_1449850.acf and known folder names
	folderNames := []string{
		"Yu-Gi-Oh!  Master Duel", // Steam's actual double-spaced directory name
		"Yu-Gi-Oh! Master Duel",
	}
	for lib := range libraryDirs {
		acfPath := filepath.Join(lib, "steamapps", "appmanifest_1449850.acf")
		if raw, err := os.ReadFile(acfPath); err == nil {
			if dirName := parseSteamACFInstallDir(string(raw)); dirName != "" {
				addFound(filepath.Join(lib, "steamapps", "common", dirName))
			}
		}
		for _, name := range folderNames {
			addFound(filepath.Join(lib, "steamapps", "common", name))
		}
	}
	sort.Strings(found)
	return found
}

// InspectMasterDuelInstall inspects a Steam Master Duel folder or extracted asset dump
// to check what lightweight assets are immediately importable vs packed in Unity/Wwise archives.
func InspectMasterDuelInstall(dir string) MasterDuelInstallInfo {
	info := MasterDuelInstallInfo{Path: strings.TrimSpace(dir)}
	if info.Path == "" {
		return info
	}
	st, err := os.Stat(info.Path)
	if err != nil || !st.IsDir() {
		return info
	}
	info.Found = true
	if _, err := exec.LookPath("vgmstream-cli"); err == nil {
		info.HasVGMStream = true
	}
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		info.HasFFmpeg = true
	}
	ld := filepath.Join(info.Path, "LocalData")
	if lds, err := os.Stat(ld); err == nil && lds.IsDir() {
		info.HasLocalData = true
		info.LocalDataPath = ld
	}

	// Fast bounded walk (up to 4000 entries) so inspecting a 25 GB Steam install stays instant.
	visited := 0
	_ = filepath.WalkDir(info.Path, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		visited++
		if visited > 4000 {
			return filepath.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch {
		case isSupportedPackAudioExt(ext):
			info.LooseAudioCount++
		case isSupportedPackImageExt(ext):
			info.LooseImageCount++
		case ext == ".wem":
			info.WEMCount++
		case ext == ".bundle" || ext == ".pck" || ext == ".bnk" || ext == ".assets" || ext == ".unity3d" || (ext == "" && mdHashedBundleRe.MatchString(d.Name())):
			info.PackedBundleCnt++
		}
		return nil
	})
	return info
}

// ImportPackOptions enforces lean anti-bloat limits when importing into <root>/packs/<packID>/.
type ImportPackOptions struct {
	DisplayName    string
	MaxBGMTracks   int   // default 16
	MaxCutIns      int   // default 120
	MaxFileBytes   int64 // default 12 MB per file (skips 3D bundles / videos / huge archives)
	TranscodeWEM   bool  // convert loose .wem files via vgmstream-cli or ffmpeg if installed
	IncludeBGM     bool
	IncludeSFX     bool
	IncludeFields  bool
	IncludeSleeves bool
	IncludeCutIns  bool
}

// DefaultImportPackOptions returns lean Master Duel import caps (~30–180 MB total instead of 30 GB).
func DefaultImportPackOptions() ImportPackOptions {
	return ImportPackOptions{
		MaxBGMTracks:   16,
		MaxCutIns:      120,
		MaxFileBytes:   12 << 20,
		TranscodeWEM:   true,
		IncludeBGM:     true,
		IncludeSFX:     true,
		IncludeFields:  true,
		IncludeSleeves: true,
		IncludeCutIns:  true,
	}
}

// HasAnyCategory reports whether at least one asset category is enabled for import.
func (o ImportPackOptions) HasAnyCategory() bool {
	return o.IncludeSFX || o.IncludeBGM || o.IncludeFields || o.IncludeSleeves || o.IncludeCutIns
}

// cleanUnselectedPackCategories removes previously imported files from any category
// unchecked in opts so re-importing e.g. "SFX + BGM only" leaves no stale playmats/sleeves.
func cleanUnselectedPackCategories(packDir string, opts ImportPackOptions) {
	if !opts.IncludeSFX {
		if entries, err := os.ReadDir(filepath.Join(packDir, "sound")); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					_ = os.Remove(filepath.Join(packDir, "sound", ent.Name()))
				}
			}
		}
	}
	if !opts.IncludeBGM {
		_ = os.RemoveAll(filepath.Join(packDir, "sound", "BGM"))
	}
	if !opts.IncludeCutIns {
		_ = os.RemoveAll(filepath.Join(packDir, "textures", "cutins"))
		_ = os.RemoveAll(filepath.Join(packDir, "cutins"))
	}
	if !opts.IncludeFields || !opts.IncludeSleeves {
		texDir := filepath.Join(packDir, "textures")
		if entries, err := os.ReadDir(texDir); err == nil {
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				lower := strings.ToLower(ent.Name())
				isSleeve := strings.HasPrefix(lower, "sleeve") || strings.HasPrefix(lower, "cover") || strings.Contains(lower, "sleeve")
				if isSleeve && !opts.IncludeSleeves {
					_ = os.Remove(filepath.Join(texDir, ent.Name()))
				} else if !isSleeve && !opts.IncludeFields {
					_ = os.Remove(filepath.Join(texDir, ent.Name()))
				}
			}
		}
	}
}

// ImportPackResult reports what was selectively imported and how much bloat was skipped.
type ImportPackResult struct {
	PackID       string
	PackDir      string
	SFXImported  int
	BGMImported  int
	FieldsCopied int
	SleevesFound int
	CutInsCopied int
	WEMConverted int
	SkippedBloat int
	TotalBytes   int64
}

var (
	numericPasscodeRe = regexp.MustCompile(`^(\d{4,10})$`)
	bloatExtensions   = map[string]bool{
		".bundle": true, ".assets": true, ".unity3d": true, ".ress": true,
		".pck": true, ".bnk": true, ".usm": true, ".mp4": true, ".mov": true,
		".avi": true, ".mkv": true, ".dll": true, ".exe": true, ".pak": true,
	}
)

// mapMasterDuelSFXKey normalizes common Master Duel / MDPro3 / YGOPro audio filenames
// to edopromod's canonical SFX event keys.
func mapMasterDuelSFXKey(stem string) string {
	s := strings.ToLower(strings.TrimSpace(stem))
	s = strings.TrimPrefix(s, "se_")
	s = strings.TrimPrefix(s, "sfx_")
	s = strings.TrimPrefix(s, "duel_")
	s = strings.ReplaceAll(s, "-", "_")

	direct := map[string]bool{
		"summon": true, "specialsummon": true, "activate": true, "set": true,
		"flip": true, "equip": true, "destroyed": true, "attack": true,
		"draw": true, "shuffle": true, "damage": true, "gainlp": true,
		"addcounter": true, "removecounter": true, "coinflip": true, "diceroll": true,
		"nextturn": true, "phase": true, "playerenter": true, "chatmessage": true,
		"summon_fusion": true, "summon_synchro": true, "summon_xyz": true,
		"summon_link": true, "summon_ritual": true, "summon_pendulum": true,
		"summon_boss": true, "chain": true, "chain_high": true, "negate": true, "lethal": true,
	}
	if direct[s] {
		return s
	}
	switch {
	case strings.Contains(s, "fusion"):
		return "summon_fusion"
	case strings.Contains(s, "synchro"):
		return "summon_synchro"
	case strings.Contains(s, "xyz") || strings.Contains(s, "overlay"):
		return "summon_xyz"
	case strings.Contains(s, "link") && strings.Contains(s, "summon"):
		return "summon_link"
	case strings.Contains(s, "ritual"):
		return "summon_ritual"
	case strings.Contains(s, "pendulum"):
		return "summon_pendulum"
	case strings.Contains(s, "boss") || strings.Contains(s, "ace") || strings.Contains(s, "cutin"):
		return "summon_boss"
	case strings.Contains(s, "special") && strings.Contains(s, "summon"):
		return "specialsummon"
	case strings.Contains(s, "summon"):
		return "summon"
	case strings.Contains(s, "chain_high") || strings.Contains(s, "chain3") || strings.Contains(s, "chain_3"):
		return "chain_high"
	case strings.Contains(s, "chain"):
		return "chain"
	case strings.Contains(s, "negate") || strings.Contains(s, "disable") || strings.Contains(s, "counter_trap"):
		return "negate"
	case strings.Contains(s, "lethal") || strings.Contains(s, "finish") || strings.Contains(s, "final_blow"):
		return "lethal"
	case strings.Contains(s, "direct") && strings.Contains(s, "attack"):
		return "attack"
	case strings.Contains(s, "attack"):
		return "attack"
	case strings.Contains(s, "damage") || strings.Contains(s, "lp_down") || strings.Contains(s, "lp_dec"):
		return "damage"
	case strings.Contains(s, "recover") || strings.Contains(s, "gain") || strings.Contains(s, "lp_up"):
		return "gainlp"
	case strings.Contains(s, "destroy") || strings.Contains(s, "break") || strings.Contains(s, "shatter"):
		return "destroyed"
	case strings.Contains(s, "draw"):
		return "draw"
	case strings.Contains(s, "shuffle"):
		return "shuffle"
	case strings.Contains(s, "activate") || strings.Contains(s, "trigger"):
		return "activate"
	case strings.Contains(s, "flip"):
		return "flip"
	case strings.Contains(s, "phase"):
		return "phase"
	case strings.Contains(s, "turn"):
		return "nextturn"
	case strings.Contains(s, "coin"):
		return "coinflip"
	case strings.Contains(s, "dice"):
		return "diceroll"
	case strings.Contains(s, "equip"):
		return "equip"
	case strings.Contains(s, "set_card") || s == "card_set":
		return "set"
	default:
		return ""
	}
}

func mapMasterDuelBGMCategory(relSlash, stem string) string {
	lower := strings.ToLower(relSlash + "/" + stem)
	switch {
	case strings.Contains(lower, "advantage") || strings.Contains(lower, "climax") || strings.Contains(lower, "keycard"):
		return "advantage"
	case strings.Contains(lower, "disadvantage") || strings.Contains(lower, "pinch") || strings.Contains(lower, "danger"):
		return "disadvantage"
	case strings.Contains(lower, "win") || strings.Contains(lower, "victory"):
		return "win"
	case strings.Contains(lower, "lose") || strings.Contains(lower, "defeat"):
		return "lose"
	case strings.Contains(lower, "deck") || strings.Contains(lower, "edit"):
		return "deck"
	case strings.Contains(lower, "menu") || strings.Contains(lower, "title") || strings.Contains(lower, "lobby") || strings.Contains(lower, "home"):
		return "menu"
	default:
		return "duel"
	}
}

// ImportAssetPackFromDir selectively imports lightweight SFX, BGM, 2D playfields, sleeves,
// and Ace Cut-ins from a local extracted Master Duel / MDPro3-Lite / custom pack directory
// into <root>/packs/<packID>/ while skipping 3D bundles, videos, and oversized archives.
func ImportAssetPackFromDir(root, srcDir, packID string, opts ImportPackOptions) (*ImportPackResult, error) {
	srcDir = strings.TrimSpace(srcDir)
	if srcDir == "" {
		return nil, fmt.Errorf("source directory is empty")
	}
	st, err := os.Stat(srcDir)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("source directory not found: %s", srcDir)
	}
	if !opts.HasAnyCategory() {
		return nil, fmt.Errorf("select at least one asset category to import")
	}
	// If pointed directly at a raw Steam Yu-Gi-Oh! Master Duel installation, run our
	// pure-Go selective UnityFS/FSB5/BC7 extractor (~55–75 MB instead of 30 GB)!
	if IsRawMasterDuelInstall(srcDir) {
		if strings.TrimSpace(packID) == "" {
			packID = "master-duel"
		}
		return ExtractMasterDuelLocalData(root, srcDir, packID, opts)
	}
	packID = sanitizePackID(packID)
	if packID == "" {
		packID = sanitizePackID(filepath.Base(srcDir))
	}
	if packID == "" {
		packID = "master-duel"
	}
	if opts.MaxBGMTracks <= 0 {
		opts.MaxBGMTracks = 16
	}
	if opts.MaxCutIns <= 0 {
		opts.MaxCutIns = 120
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = 12 << 20
	}

	packDir := filepath.Join(PacksRoot(root), packID)
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		return nil, err
	}
	cleanUnselectedPackCategories(packDir, opts)

	vgmBin, _ := exec.LookPath("vgmstream-cli")
	ffmpegBin, _ := exec.LookPath("ffmpeg")

	res := &ImportPackResult{
		PackID:  packID,
		PackDir: packDir,
	}
	seenSFX := map[string]bool{}

	err = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if bloatExtensions[ext] {
			res.SkippedBloat++
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		if info.Size() <= 0 || info.Size() > opts.MaxFileBytes {
			res.SkippedBloat++
			return nil
		}

		rel, _ := filepath.Rel(srcDir, path)
		relSlash := strings.ToLower(filepath.ToSlash(rel))
		stem := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		lowerStem := strings.ToLower(stem)

		// 1. Audio files (native .ogg/.mp3/.wav/.flac or optional .wem transcode)
		if isSupportedPackAudioExt(ext) || (ext == ".wem" && opts.TranscodeWEM && (vgmBin != "" || ffmpegBin != "")) {
			isBGM := strings.Contains(relSlash, "/bgm/") || strings.HasPrefix(relSlash, "bgm/") ||
				strings.HasPrefix(lowerStem, "bgm_") || info.Size() > 512*1024
			if isBGM {
				if !opts.IncludeBGM || res.BGMImported >= opts.MaxBGMTracks {
					return nil
				}
				cat := mapMasterDuelBGMCategory(relSlash, stem)
				destDir := filepath.Join(packDir, "sound", "BGM", cat)
				_ = os.MkdirAll(destDir, 0o755)
				n, conv, copyErr := importAudioFile(path, destDir, stem, ext, vgmBin, ffmpegBin)
				if copyErr == nil {
					res.BGMImported++
					res.TotalBytes += n
					if conv {
						res.WEMConverted++
					}
				}
				return nil
			}
			if !opts.IncludeSFX {
				return nil
			}
			sfxKey := mapMasterDuelSFXKey(stem)
			if sfxKey == "" || seenSFX[sfxKey] {
				return nil
			}
			destDir := filepath.Join(packDir, "sound")
			_ = os.MkdirAll(destDir, 0o755)
			n, conv, copyErr := importAudioFile(path, destDir, sfxKey, ext, vgmBin, ffmpegBin)
			if copyErr == nil {
				seenSFX[sfxKey] = true
				res.SFXImported++
				res.TotalBytes += n
				if conv {
					res.WEMConverted++
				}
			}
			return nil
		}

		// 2. Lightweight 2D textures: Playfields, Split Half-Fields, Sleeves, and Ace Cut-Ins
		if isSupportedPackImageExt(ext) {
			inCutInDir := strings.Contains(relSlash, "cutin") || strings.Contains(relSlash, "monster") || strings.Contains(relSlash, "ace")
			if opts.IncludeCutIns && inCutInDir && numericPasscodeRe.MatchString(stem) {
				if res.CutInsCopied >= opts.MaxCutIns {
					return nil
				}
				if _, parseErr := strconv.ParseUint(stem, 10, 32); parseErr == nil {
					destDir := filepath.Join(packDir, "textures", "cutins")
					_ = os.MkdirAll(destDir, 0o755)
					if n, copyErr := copyPackFile(path, filepath.Join(destDir, stem+ext)); copyErr == nil {
						res.CutInsCopied++
						res.TotalBytes += n
					}
				}
				return nil
			}
			if !opts.IncludeFields && !opts.IncludeSleeves {
				return nil
			}
			destDir := filepath.Join(packDir, "textures")
			var targetName string
			switch {
			case opts.IncludeFields && (lowerStem == "field_p1" || lowerStem == "mat_p1" || strings.Contains(lowerStem, "field_self") || strings.Contains(lowerStem, "playmat_p1")):
				targetName = "field_p1" + ext
			case opts.IncludeFields && (lowerStem == "field_p2" || lowerStem == "mat_p2" || strings.Contains(lowerStem, "field_opp") || strings.Contains(lowerStem, "playmat_p2")):
				targetName = "field_p2" + ext
			case opts.IncludeFields && (lowerStem == "playmat" || lowerStem == "field" || strings.HasPrefix(lowerStem, "mat_") || strings.Contains(lowerStem, "playfield")):
				if res.FieldsCopied == 0 {
					targetName = "playmat" + ext
				}
			case opts.IncludeSleeves && (lowerStem == "sleeve" || lowerStem == "cover" || strings.HasPrefix(lowerStem, "protector")):
				if res.SleevesFound == 0 {
					targetName = "sleeve" + ext
				}
			}
			if targetName != "" {
				_ = os.MkdirAll(destDir, 0o755)
				if n, copyErr := copyPackFile(path, filepath.Join(destDir, targetName)); copyErr == nil {
					res.TotalBytes += n
					if strings.HasPrefix(targetName, "sleeve") {
						res.SleevesFound++
					} else {
						res.FieldsCopied++
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	displayName := strings.TrimSpace(opts.DisplayName)
	if displayName == "" {
		displayName = humanizePackName(packID)
	}
	mf := packManifest{
		Name:        displayName,
		Description: fmt.Sprintf("Imported pack (%d SFX, %d BGM, %d fields, %d cut-ins)", res.SFXImported, res.BGMImported, res.FieldsCopied, res.CutInsCopied),
		Source:      srcDir,
	}
	if raw, mErr := json.MarshalIndent(mf, "", "  "); mErr == nil {
		_ = os.WriteFile(filepath.Join(packDir, "pack.json"), raw, 0o644)
	}
	return res, nil
}

func importAudioFile(srcPath, destDir, targetStem, ext, vgmBin, ffmpegBin string) (int64, bool, error) {
	if ext != ".wem" {
		n, err := copyPackFile(srcPath, filepath.Join(destDir, targetStem+ext))
		return n, false, err
	}
	// Prefer ffmpeg -> compressed .ogg (~10x smaller than WAV), else vgmstream-cli -> .wav.
	if ffmpegBin != "" {
		outPath := filepath.Join(destDir, targetStem+".ogg")
		cmd := exec.Command(ffmpegBin, "-y", "-v", "error", "-i", srcPath, "-c:a", "libvorbis", "-q:a", "4", outPath)
		ConfigureHiddenCmd(cmd)
		if err := cmd.Run(); err == nil {
			if st, statErr := os.Stat(outPath); statErr == nil && st.Size() > 0 {
				return st.Size(), true, nil
			}
		}
	}
	if vgmBin != "" {
		outPath := filepath.Join(destDir, targetStem+".wav")
		cmd := exec.Command(vgmBin, "-o", outPath, srcPath)
		ConfigureHiddenCmd(cmd)
		if err := cmd.Run(); err == nil {
			if st, statErr := os.Stat(outPath); statErr == nil && st.Size() > 0 {
				return st.Size(), true, nil
			}
		}
	}
	return 0, false, fmt.Errorf("cannot transcode .wem without ffmpeg or vgmstream-cli")
}

func copyPackFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return n, err
}

func sanitizePackID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
