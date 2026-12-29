package audio

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// SFX names matching EDOPro's sound/ directory.
const (
	SFXActivate      = "activate"
	SFXAddCounter    = "addcounter"
	SFXAttack        = "attack"
	SFXChat          = "chatmessage"
	SFXCoinFlip      = "coinflip"
	SFXDamage        = "damage"
	SFXDestroyed     = "destroyed"
	SFXDiceRoll      = "diceroll"
	SFXDraw          = "draw"
	SFXEquip         = "equip"
	SFXFlip          = "flip"
	SFXGainLP        = "gainlp"
	SFXNextTurn      = "nextturn"
	SFXPhase         = "phase"
	SFXPlayerEnter   = "playerenter"
	SFXRemoveCounter = "removecounter"
	SFXSet           = "set"
	SFXShuffle       = "shuffle"
	SFXSpecialSummon = "specialsummon"
	SFXSummon        = "summon"

	// Granular Master Duel-style SFX hooks (automatically fall back to standard EDOPro SFX if absent).
	SFXSummonFusion   = "summon_fusion"
	SFXSummonSynchro  = "summon_synchro"
	SFXSummonXyz      = "summon_xyz"
	SFXSummonLink     = "summon_link"
	SFXSummonRitual   = "summon_ritual"
	SFXSummonPendulum = "summon_pendulum"
	SFXSummonBoss     = "summon_boss"
	SFXChain          = "chain"
	SFXChainHigh      = "chain_high"
	SFXChainResolve   = "chain_resolve"
	SFXNegate         = "negate"
	SFXLethal         = "lethal"
	SFXBanished       = "banished"
	SFXDirectAttack   = "directattack"
)

// sfxFallbackChain maps granular Master Duel-style SFX keys to standard EDOPro SFX
// so users without a custom pack still hear crisp sound effects with zero silence.
var sfxFallbackChain = map[string]string{
	SFXSummonFusion:   SFXSpecialSummon,
	SFXSummonSynchro:  SFXSpecialSummon,
	SFXSummonXyz:      SFXSpecialSummon,
	SFXSummonLink:     SFXSpecialSummon,
	SFXSummonRitual:   SFXSpecialSummon,
	SFXSummonPendulum: SFXSpecialSummon,
	SFXSummonBoss:     SFXSpecialSummon,
	SFXChainHigh:      SFXChain,
	SFXChainResolve:   SFXChain,
	SFXChain:          SFXActivate,
	SFXNegate:         SFXActivate,
	SFXLethal:         SFXDamage,
	SFXBanished:       SFXDestroyed,
	SFXDirectAttack:   SFXAttack,
}

// sfxRelativeGain balances subtle frequent foley (draw/set/shuffle/phase) below
// high-impact hero cues (Extra Deck summons, negates, lethal blows) so the mix stays
// crisp and non-fatiguing over long duels.
func sfxRelativeGain(key string) float64 {
	switch key {
	case SFXDraw, SFXSet, SFXFlip, SFXShuffle, SFXPhase, SFXAddCounter, SFXRemoveCounter, SFXChat:
		return 0.68
	case SFXSummon, SFXActivate, SFXChain, SFXChainResolve, SFXGainLP, SFXEquip, SFXNextTurn, SFXCoinFlip, SFXDiceRoll, SFXPlayerEnter:
		return 0.85
	default:
		return 1.0
	}
}

// isHeroDuckSFX reports whether an SFX should subtly duck BGM (~-4.5 dB for ~400ms)
// so dramatic summons, negates, and final blows cut cleanly through orchestral music.
func isHeroDuckSFX(key string) bool {
	switch key {
	case SFXSummonFusion, SFXSummonSynchro, SFXSummonXyz, SFXSummonLink,
		SFXSummonRitual, SFXSummonPendulum, SFXSummonBoss,
		SFXNegate, SFXLethal, SFXChainHigh, SFXDirectAttack:
		return true
	default:
		return false
	}
}

// BGMCategory names matching EDOPro's sound/BGM/ subdirectories.
type BGMCategory string

const (
	BGMNone         BGMCategory = ""
	BGMMenu         BGMCategory = "menu"
	BGMDeck         BGMCategory = "deck"
	BGMDuel         BGMCategory = "duel"
	BGMAdvantage    BGMCategory = "advantage"
	BGMDisadvantage BGMCategory = "disadvantage"
	BGMWin          BGMCategory = "win"
	BGMLose         BGMCategory = "lose"
	BGMCustom       BGMCategory = "custom"
)

// Config controls initial sound and music volume/enable flags.
type Config struct {
	EnableSound bool
	EnableMusic bool
	SoundVolume float64 // 0..1
	MusicVolume float64 // 0..1
}

type sfxVoice struct {
	samples []int16
	pos     int
	gain    float64
}

// Engine is a pure-Go, zero-CGO software-mixed audio engine playing looping BGM,
// custom SE/BGM overrides, BGM Jukebox playlists, and polyphonic SFX through a single oto/v3 hardware stream.
type Engine struct {
	root     string
	headless bool

	mu          sync.Mutex
	enableSound bool
	enableMusic bool
	soundVol    float64
	musicVol    float64
	muted       bool
	paused      bool
	closed      bool
	started     bool

	custom       CustomAudioConfig
	assetPackDir string
	packSFXGain  float64
	packBGMGain  float64
	defaultSFX   map[string]string
	sfxFiles    map[string]string
	bgmFiles    map[BGMCategory][]string
	sfxCache    map[string][]int16
	bgmCache    map[string][]int16
	bgmOrder    []string // LRU order (oldest first, capped at maxBGMCacheTracks)
	sfxLoading   map[string]bool
	lastSFXAt    map[string]time.Time
	jukeboxList  []BGMTrack
	voicePacks   []VoicePack
	lastVoiceAt  time.Time

	currentCat      BGMCategory
	currentTrack    string
	bgmGen          uint64
	bgmSamples      []int16
	bgmPos          int
	bgmStream       bgmStream
	bgmStreamBuf    []int16
	bgmStreamPos    int
	bgmTotalFrames  int64
	bgmPlayedFrames int64
	bgmLoop         bool
	bgmStreaming    bool // true while background stream open/decoder is initializing
	bgmFadeIn       int  // remaining fade-in frames
	bgmFadeTotal    int  // total frames in active fade-in envelope
	bgmDuckHold     int  // remaining frames holding BGM duck on hero SFX
	bgmDuckGain     float64

	voices []sfxVoice

	ctx    *oto.Context
	player *oto.Player
}

const (
	// Hardware audio buffer duration and per-player ring buffer size tuned for
	// low-latency SFX without underrun dropouts on Windows WinMM/WASAPI.
	hardwareBufferDuration = 40 * time.Millisecond
	playerBufferBytes      = 8192 // 2048 stereo int16 frames (~46.4ms at 44.1kHz)
)

// NewEngine creates and starts the pure-Go audio engine rooted at EDOProMod's runtime directory.
func NewEngine(root string, cfg Config) *Engine {
	e := newBaseEngine(root, cfg, false)
	go e.startHardware()
	// SFX are decoded on demand (and preloaded when entering a duel) to keep startup RAM lean.
	return e
}

// NewHeadlessEngine creates an Engine that scans and decodes real assets without opening an OS audio device.
func NewHeadlessEngine(root string, cfg Config) *Engine {
	return newBaseEngine(root, cfg, true)
}

func newBaseEngine(root string, cfg Config, headless bool) *Engine {
	e := &Engine{
		root:        root,
		headless:    headless,
		enableSound: cfg.EnableSound,
		enableMusic: cfg.EnableMusic,
		soundVol:    clampVolume(cfg.SoundVolume),
		musicVol:    clampVolume(cfg.MusicVolume),
		packSFXGain: 1.0,
		packBGMGain: 1.0,
		custom:      loadCustomConfig(root),
		defaultSFX:  make(map[string]string),
		sfxFiles:    make(map[string]string),
		bgmFiles:    make(map[BGMCategory][]string),
		sfxCache:    make(map[string][]int16),
		bgmCache:    make(map[string][]int16),
		sfxLoading:  make(map[string]bool),
		lastSFXAt:   make(map[string]time.Time),
		bgmDuckGain: 1.0,
	}
	e.scanAssetsLocked()
	e.applyCustomOverridesLocked()
	return e
}

// PreloadSFX decodes all discovered SFX files into memory so first-time triggers
// enqueue immediately without waiting on disk I/O or audio decoding.
func (e *Engine) PreloadSFX() {
	if e == nil {
		return
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	pending := make(map[string]string, len(e.sfxFiles))
	for k, p := range e.sfxFiles {
		if _, cached := e.sfxCache[k]; !cached && p != "" {
			pending[k] = p
		}
	}
	e.mu.Unlock()

	for key, path := range pending {
		e.mu.Lock()
		closed := e.closed
		_, cached := e.sfxCache[key]
		curPath := e.sfxFiles[key]
		e.mu.Unlock()
		if closed {
			return
		}
		if cached || curPath != path {
			continue
		}
		pcm, err := DecodeFile(path)
		if err != nil || len(pcm) == 0 {
			continue
		}
		pcm = normalizeSFXLevel(trimSFXLeadingSilence(pcm))
		e.mu.Lock()
		if !e.closed && e.sfxFiles[key] == path {
			if _, exists := e.sfxCache[key]; !exists {
				e.sfxCache[key] = pcm
			}
		}
		e.mu.Unlock()
	}
}

// RescanAssets refreshes sound/ and sound/BGM/ discovery after runtime assets finish downloading.
// If music is enabled and nothing is currently playing, starts the requested fallback BGM category.
func (e *Engine) RescanAssets(fallbackCat BGMCategory) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.scanAssetsLocked()
	e.applyCustomOverridesLocked()
	e.rebuildJukeboxListLocked()
	shouldStart := e.enableMusic && e.bgmStream == nil && len(e.bgmSamples) == 0 && e.currentTrack == "" && fallbackCat != BGMNone
	e.mu.Unlock()
	if shouldStart {
		e.PlayBGM(fallbackCat)
	}
}

func (e *Engine) startHardware() {
	if e.headless {
		return
	}
	op := &oto.NewContextOptions{
		SampleRate:   TargetSampleRate,
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
		BufferSize:   hardwareBufferDuration,
	}
	ctx, readyChan, err := oto.NewContext(op)
	if err != nil {
		return
	}
	<-readyChan

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.ctx = ctx
	e.player = ctx.NewPlayer(&mixerReader{e: e})
	e.player.SetBufferSize(playerBufferBytes)
	e.player.Play()
	e.started = true
	e.mu.Unlock()
}

func (e *Engine) scanAssetsLocked() {
	e.defaultSFX = make(map[string]string)
	e.bgmFiles = make(map[BGMCategory][]string)
	soundDir := filepath.Join(e.root, "sound")
	if entries, err := os.ReadDir(soundDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			ext := filepath.Ext(ent.Name())
			if !IsSupportedAudioExt(ext) {
				continue
			}
			base := strings.ToLower(strings.TrimSuffix(ent.Name(), ext))
			e.defaultSFX[base] = filepath.Join(soundDir, ent.Name())
		}
	}

	cats := []BGMCategory{BGMMenu, BGMDeck, BGMDuel, BGMAdvantage, BGMDisadvantage, BGMWin, BGMLose}
	for _, cat := range cats {
		dir := filepath.Join(soundDir, "BGM", string(cat))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var list []string
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ent.Name()))
			if IsSupportedAudioExt(ext) {
				list = append(list, filepath.Join(dir, ent.Name()))
			}
		}
		sort.Strings(list)
		if len(list) > 0 {
			e.bgmFiles[cat] = list
		}
	}

	// Also discover any top-level custom tracks dropped directly into sound/BGM/
	bgmRoot := filepath.Join(soundDir, "BGM")
	if entries, err := os.ReadDir(bgmRoot); err == nil {
		var customList []string
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ent.Name()))
			if IsSupportedAudioExt(ext) {
				customList = append(customList, filepath.Join(bgmRoot, ent.Name()))
			}
		}
		sort.Strings(customList)
		if len(customList) > 0 {
			e.bgmFiles[BGMCustom] = customList
		}
	}

	// Scan modular mod overlay sound directories (<root>/mods/*/sound/) for SFX and BGM overrides
	if modEntries, err := os.ReadDir(filepath.Join(e.root, "mods")); err == nil {
		for _, m := range modEntries {
			if !m.IsDir() || strings.HasPrefix(m.Name(), ".") {
				continue
			}
			mSound := filepath.Join(e.root, "mods", m.Name(), "sound")
			if entries, err := os.ReadDir(mSound); err == nil {
				for _, ent := range entries {
					if ent.IsDir() {
						continue
					}
					ext := filepath.Ext(ent.Name())
					if !IsSupportedAudioExt(ext) {
						continue
					}
					base := strings.ToLower(strings.TrimSuffix(ent.Name(), ext))
					e.defaultSFX[base] = filepath.Join(mSound, ent.Name())
				}
			}
			for _, cat := range cats {
				dir := filepath.Join(mSound, "BGM", string(cat))
				if entries, err := os.ReadDir(dir); err == nil {
					var list []string
					for _, ent := range entries {
						if !ent.IsDir() && IsSupportedAudioExt(strings.ToLower(filepath.Ext(ent.Name()))) {
							list = append(list, filepath.Join(dir, ent.Name()))
						}
					}
					if len(list) > 0 {
						sort.Strings(list)
						e.bgmFiles[cat] = append(list, e.bgmFiles[cat]...)
					}
				}
			}
		}
	}

	// Scan active lightweight Asset Pack directory (<packDir>/sound/) at highest default priority
	if e.assetPackDir != "" {
		pSound := filepath.Join(e.assetPackDir, "sound")
		if entries, err := os.ReadDir(pSound); err == nil {
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				ext := filepath.Ext(ent.Name())
				if !IsSupportedAudioExt(ext) {
					continue
				}
				base := strings.ToLower(strings.TrimSuffix(ent.Name(), ext))
				e.defaultSFX[base] = filepath.Join(pSound, ent.Name())
			}
		}
		for _, cat := range cats {
			dir := filepath.Join(pSound, "BGM", string(cat))
			if entries, err := os.ReadDir(dir); err == nil {
				var list []string
				for _, ent := range entries {
					if !ent.IsDir() && IsSupportedAudioExt(strings.ToLower(filepath.Ext(ent.Name()))) {
						list = append(list, filepath.Join(dir, ent.Name()))
					}
				}
				if len(list) > 0 {
					sort.Strings(list)
					// Pack BGM takes precedence for that category when present
					e.bgmFiles[cat] = list
				}
			}
		}
	}

	// Discover modular voicepacks under sound/voices/ and mods/*/sound/voices/
	e.voicePacks = DiscoverVoicePacks(e.root)
}

// SetAssetPack switches the active lightweight asset pack audio overlay ("" = default audio)
// and hot-reloads SFX/BGM without restarting the client.
func (e *Engine) SetAssetPack(packDir string) {
	if e == nil {
		return
	}
	dir := strings.TrimSpace(packDir)
	sfxGain, bgmGain := readPackAudioGains(dir)
	e.mu.Lock()
	e.assetPackDir = dir
	e.packSFXGain = sfxGain
	e.packBGMGain = bgmGain
	curCat := e.currentCat
	e.scanAssetsLocked()
	e.applyCustomOverridesLocked()
	hadCachedSFX := len(e.sfxCache) > 0
	e.sfxCache = map[string][]int16{}
	e.sfxLoading = map[string]bool{}
	e.bgmCache = map[string][]int16{}
	e.bgmOrder = nil
	e.closeBGMStreamLocked()
	e.bgmSamples = nil
	e.bgmPos = 0
	e.currentTrack = ""
	headless := e.headless
	e.mu.Unlock()
	if !headless && hadCachedSFX {
		go e.PreloadSFX()
	}
	if curCat != BGMNone {
		e.PlayBGM(curCat)
	}
}

func readPackAudioGains(packDir string) (sfxGain, bgmGain float64) {
	sfxGain, bgmGain = 1.0, 1.0
	if packDir == "" {
		return sfxGain, bgmGain
	}
	raw, err := os.ReadFile(filepath.Join(packDir, "pack.json"))
	if err != nil {
		return sfxGain, bgmGain
	}
	var mf struct {
		SFXGain float64 `json:"sfx_gain"`
		BGMGain float64 `json:"bgm_gain"`
	}
	if json.Unmarshal(raw, &mf) != nil {
		return sfxGain, bgmGain
	}
	if mf.SFXGain >= 0.25 && mf.SFXGain <= 2.5 {
		sfxGain = mf.SFXGain
	}
	if mf.BGMGain >= 0.25 && mf.BGMGain <= 2.5 {
		bgmGain = mf.BGMGain
	}
	return sfxGain, bgmGain
}

// normalizeSFXLevel brings quiet SFX clips (such as Master Duel's -13 dBFS damage/draw/shuffle
// clips) up toward a consistent -1.5 dBFS peak without clipping or boosting silence.
func normalizeSFXLevel(pcm []int16) []int16 {
	if len(pcm) == 0 {
		return pcm
	}
	var peak int32
	for _, s := range pcm {
		v := int32(s)
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	// Ignore near-silent clips (< -44 dBFS) and already-loud clips (>= -2 dBFS).
	if peak < 200 || peak >= 26000 {
		return pcm
	}
	const targetPeak = 27500.0 // ~ -1.5 dBFS
	gain := targetPeak / float64(peak)
	if gain > 4.5 {
		gain = 4.5 // cap at +13 dB
	}
	out := make([]int16, len(pcm))
	for i, s := range pcm {
		out[i] = clamp16(int32(math.Round(float64(s) * gain)))
	}
	return out
}

// trimSFXLeadingSilence strips dead leading silence (common in Unity Timeline SFX clips,
// e.g. 50–255ms in Master Duel) while keeping a 3ms attack pre-roll so sound effects
// trigger crisply on frame 1 with zero click/pop.
func trimSFXLeadingSilence(pcm []int16) []int16 {
	frames := len(pcm) / 2
	if frames < 512 {
		return pcm
	}
	scanFrames := frames
	if scanFrames > TargetSampleRate*2 {
		scanFrames = TargetSampleRate * 2
	}
	var peak int32
	for f := 0; f < scanFrames; f++ {
		l := int32(pcm[f*2])
		if l < 0 {
			l = -l
		}
		r := int32(pcm[f*2+1])
		if r < 0 {
			r = -r
		}
		if l > peak {
			peak = l
		}
		if r > peak {
			peak = r
		}
	}
	if peak < 128 {
		return pcm
	}
	thresh := peak / 25 // ~ -28 dB relative to peak
	if thresh < 96 {
		thresh = 96
	}
	maxTrimFrames := (TargetSampleRate * 600) / 1000 // never trim more than 600ms
	if maxTrimFrames > frames-256 {
		maxTrimFrames = frames - 256
	}
	firstActive := 0
	for f := 0; f < maxTrimFrames; f++ {
		l := int32(pcm[f*2])
		if l < 0 {
			l = -l
		}
		r := int32(pcm[f*2+1])
		if r < 0 {
			r = -r
		}
		if l >= thresh || r >= thresh {
			firstActive = f
			break
		}
	}
	const preRollFrames = 132 // ~3ms at 44.1kHz
	if firstActive <= preRollFrames+88 {
		return pcm
	}
	trimFrames := firstActive - preRollFrames
	out := make([]int16, (frames-trimFrames)*2)
	copy(out, pcm[trimFrames*2:])
	return out
}

// Rescan reloads base sound assets, enabled mod overlay audio, and modular voicepacks.
func (e *Engine) Rescan() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.scanAssetsLocked()
	e.applyCustomOverridesLocked()
	hadCachedSFX := len(e.sfxCache) > 0
	e.sfxCache = map[string][]int16{}
	headless := e.headless
	e.mu.Unlock()
	if !headless && hadCachedSFX {
		go e.PreloadSFX()
	}
}

func (e *Engine) applyCustomOverridesLocked() {
	e.sfxFiles = make(map[string]string, len(e.defaultSFX))
	for k, v := range e.defaultSFX {
		e.sfxFiles[k] = v
	}
	for k, p := range e.custom.SFXOverrides {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				e.sfxFiles[strings.ToLower(k)] = p
			}
		}
	}
	e.rebuildJukeboxListLocked()
}

func (e *Engine) rebuildJukeboxListLocked() {
	seen := map[string]bool{}
	var tracks []BGMTrack
	addTrack := func(path string, cat BGMCategory, custom bool) {
		if path == "" {
			return
		}
		clean := filepath.Clean(path)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if _, err := os.Stat(clean); err != nil {
			return
		}
		seen[key] = true
		tracks = append(tracks, BGMTrack{
			Title:    trackDisplayTitle(clean),
			Path:     clean,
			Category: cat,
			Format:   FormatTag(clean),
			Custom:   custom,
		})
	}

	for _, p := range e.custom.JukeboxTracks {
		addTrack(p, BGMCustom, true)
	}
	for _, item := range AllBGMCatalog {
		if ov := e.custom.BGMOverrides[item.Cat]; ov != "" {
			addTrack(ov, item.Cat, true)
		}
		for _, p := range e.bgmFiles[item.Cat] {
			addTrack(p, item.Cat, false)
		}
	}
	for _, p := range e.bgmFiles[BGMCustom] {
		addTrack(p, BGMCustom, true)
	}
	e.jukeboxList = tracks
}

// SFXCount reports how many sound effects were discovered on disk.
func (e *Engine) SFXCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.sfxFiles)
}

const maxBGMCacheTracks = 2

func (e *Engine) touchBGMCacheLocked(path string) {
	for i, p := range e.bgmOrder {
		if p == path {
			e.bgmOrder = append(e.bgmOrder[:i], e.bgmOrder[i+1:]...)
			break
		}
	}
	e.bgmOrder = append(e.bgmOrder, path)
}

func (e *Engine) putBGMCacheLocked(path string, pcm []int16) {
	e.bgmCache[path] = pcm
	e.touchBGMCacheLocked(path)
	for len(e.bgmCache) > maxBGMCacheTracks && len(e.bgmOrder) > 0 {
		evictIdx := -1
		for i, cand := range e.bgmOrder {
			if cand != e.currentTrack && cand != path {
				evictIdx = i
				break
			}
		}
		if evictIdx < 0 {
			break
		}
		evictKey := e.bgmOrder[evictIdx]
		e.bgmOrder = append(e.bgmOrder[:evictIdx], e.bgmOrder[evictIdx+1:]...)
		delete(e.bgmCache, evictKey)
	}
}

// BGMCacheSize reports how many decoded BGM tracks are currently resident in PCM memory.
func (e *Engine) BGMCacheSize() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.bgmCache)
}

// BGMCategoryCount reports how many BGM categories have playable tracks on disk.
func (e *Engine) BGMCategoryCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.bgmFiles)
}

// CurrentBGM returns the active BGM category.
func (e *Engine) CurrentBGM() BGMCategory {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.currentCat
}

// AllSFXEvents returns the full list of configurable SFX events and their active/custom paths.
func (e *Engine) AllSFXEvents() []SFXInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]SFXInfo, 0, len(AllSFXCatalog))
	for _, item := range AllSFXCatalog {
		out = append(out, SFXInfo{
			Key:        item.Key,
			Label:      item.Label,
			ActivePath: e.sfxFiles[item.Key],
			CustomPath: e.custom.SFXOverrides[item.Key],
		})
	}
	return out
}

// AllBGMCategories returns all BGM context categories with track counts and custom overrides.
func (e *Engine) AllBGMCategories() []BGMInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]BGMInfo, 0, len(AllBGMCatalog))
	for _, item := range AllBGMCatalog {
		out = append(out, BGMInfo{
			Category:   item.Cat,
			Label:      item.Label,
			TrackCount: len(e.bgmFiles[item.Cat]),
			CustomPath: e.custom.BGMOverrides[item.Cat],
		})
	}
	return out
}

// ListAllBGMTracks returns every playable track in the Jukebox library.
func (e *Engine) ListAllBGMTracks() []BGMTrack {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]BGMTrack, len(e.jukeboxList))
	copy(out, e.jukeboxList)
	return out
}

func (e *Engine) closeBGMStreamLocked() {
	if e.bgmStream != nil {
		_ = e.bgmStream.Close()
		e.bgmStream = nil
	}
	e.bgmStreamBuf = nil
	e.bgmStreamPos = 0
	e.bgmTotalFrames = 0
	e.bgmPlayedFrames = 0
}

// PlaybackStatus returns a snapshot of the currently playing BGM track and Jukebox controls.
func (e *Engine) PlaybackStatus() JukeboxStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := JukeboxStatus{
		Path:     e.currentTrack,
		Category: e.currentCat,
		Mode:     e.custom.JukeboxMode,
		Paused:   e.paused,
	}
	if e.currentTrack != "" {
		st.Title = trackDisplayTitle(e.currentTrack)
		st.Format = FormatTag(e.currentTrack)
	}
	if e.bgmStream != nil && e.bgmTotalFrames > 0 {
		totalFrames := float64(e.bgmTotalFrames)
		curFrames := float64(e.bgmPlayedFrames)
		st.DurationSec = totalFrames / float64(TargetSampleRate)
		st.ElapsedSec = curFrames / float64(TargetSampleRate)
		st.Progress = float32(curFrames / totalFrames)
		if st.Progress < 0 {
			st.Progress = 0
		} else if st.Progress > 1 {
			st.Progress = 1
		}
	} else if len(e.bgmSamples) >= 2 {
		totalFrames := float64(len(e.bgmSamples) / 2)
		curFrames := float64(e.bgmPos / 2)
		st.DurationSec = totalFrames / float64(TargetSampleRate)
		st.ElapsedSec = curFrames / float64(TargetSampleRate)
		if totalFrames > 0 {
			st.Progress = float32(curFrames / totalFrames)
			if st.Progress > 1 {
				st.Progress = 1
			}
		}
	}
	return st
}

// SetCustomSFX assigns a custom audio file for a specific duel sound effect event and persists it.
func (e *Engine) SetCustomSFX(event, path string) error {
	key := strings.ToLower(event)
	if _, err := os.Stat(path); err != nil {
		return err
	}
	e.mu.Lock()
	e.custom.SFXOverrides[key] = path
	delete(e.sfxCache, key)
	e.applyCustomOverridesLocked()
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// ClearCustomSFX resets a sound effect event back to the default asset.
func (e *Engine) ClearCustomSFX(event string) error {
	key := strings.ToLower(event)
	e.mu.Lock()
	delete(e.custom.SFXOverrides, key)
	delete(e.sfxCache, key)
	e.applyCustomOverridesLocked()
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// SetCustomBGM assigns a custom audio track for a specific BGM context category and persists it.
func (e *Engine) SetCustomBGM(cat BGMCategory, path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	e.mu.Lock()
	e.custom.BGMOverrides[cat] = path
	e.rebuildJukeboxListLocked()
	cfg := e.custom.Clone()
	shouldReload := e.currentCat == cat
	e.mu.Unlock()
	err := saveCustomConfig(e.root, cfg)
	if shouldReload {
		e.PlayTrack(path, cat)
	}
	return err
}

// ClearCustomBGM clears a custom override for a BGM context category.
func (e *Engine) ClearCustomBGM(cat BGMCategory) error {
	e.mu.Lock()
	delete(e.custom.BGMOverrides, cat)
	e.rebuildJukeboxListLocked()
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// AddJukeboxTrack adds a custom audio file into the Jukebox playlist and persists it.
func (e *Engine) AddJukeboxTrack(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	clean := filepath.Clean(path)
	e.mu.Lock()
	exists := false
	for _, p := range e.custom.JukeboxTracks {
		if strings.EqualFold(filepath.Clean(p), clean) {
			exists = true
			break
		}
	}
	if !exists {
		e.custom.JukeboxTracks = append(e.custom.JukeboxTracks, clean)
	}
	e.rebuildJukeboxListLocked()
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// RemoveJukeboxTrack removes a user-added track from the Jukebox playlist.
func (e *Engine) RemoveJukeboxTrack(path string) error {
	clean := filepath.Clean(path)
	e.mu.Lock()
	next := make([]string, 0, len(e.custom.JukeboxTracks))
	for _, p := range e.custom.JukeboxTracks {
		if !strings.EqualFold(filepath.Clean(p), clean) {
			next = append(next, p)
		}
	}
	e.custom.JukeboxTracks = next
	e.rebuildJukeboxListLocked()
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// SetJukeboxMode changes playback behavior ("auto", "lock", "loop_one", "shuffle") and persists it.
func (e *Engine) SetJukeboxMode(mode JukeboxMode) {
	e.mu.Lock()
	e.custom.JukeboxMode = mode
	if mode == JukeboxLoopOne || mode == JukeboxLock {
		e.bgmLoop = true
		if e.currentTrack != "" {
			e.custom.LockedTrack = e.currentTrack
		}
	} else {
		e.custom.LockedTrack = ""
		if mode == JukeboxShuffle {
			e.bgmLoop = false
		}
	}
	cfg := e.custom.Clone()
	e.mu.Unlock()
	_ = saveCustomConfig(e.root, cfg)
}

// StickTrack selects a single BGM track and locks playback to it across all screens, duels, and restarts.
func (e *Engine) StickTrack(path string, cat BGMCategory) {
	if e == nil || path == "" {
		return
	}
	clean := filepath.Clean(path)
	e.mu.Lock()
	e.custom.JukeboxMode = JukeboxLock
	e.custom.LockedTrack = clean
	e.bgmLoop = true
	cfg := e.custom.Clone()
	e.mu.Unlock()
	_ = saveCustomConfig(e.root, cfg)
	e.PlayTrack(clean, cat)
}

// TogglePauseBGM pauses or resumes background music playback without losing position.
func (e *Engine) TogglePauseBGM() bool {
	e.mu.Lock()
	e.paused = !e.paused
	p := e.paused
	e.mu.Unlock()
	return p
}

func (e *Engine) setBGMFadeLocked(frames int) {
	e.bgmFadeIn = frames
	e.bgmFadeTotal = frames
}

// SeekBGM jumps to a normalized position [0.0, 1.0] within the currently loaded BGM track.
func (e *Engine) SeekBGM(progress float32) {
	if e == nil {
		return
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	e.mu.Lock()
	if e.bgmStream != nil {
		if _, isFLAC := e.bgmStream.(*flacStream); isFLAC && e.currentTrack != "" {
			target := e.currentTrack
			gen := e.bgmGen
			e.mu.Unlock()
			staged, err := openBGMStream(target)
			if err != nil {
				return
			}
			newFrame, err := staged.SeekFraction(float64(progress))
			if err != nil {
				_ = staged.Close()
				return
			}
			firstChunk, _, _ := staged.ReadChunk(defaultStreamChunkSamps)
			var bufCopy []int16
			if len(firstChunk) > 0 {
				bufCopy = append([]int16(nil), firstChunk...)
			}
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.closed || e.bgmGen != gen {
				_ = staged.Close()
				return
			}
			e.closeBGMStreamLocked()
			e.bgmStream = staged
			e.bgmStreamBuf = bufCopy
			e.bgmStreamPos = 0
			e.bgmPlayedFrames = newFrame
			e.setBGMFadeLocked(TargetSampleRate / 20) // 50ms micro-fade to avoid clicks
			return
		}
		if newFrame, err := e.bgmStream.SeekFraction(float64(progress)); err == nil {
			e.bgmStreamBuf = nil
			e.bgmStreamPos = 0
			e.bgmPlayedFrames = newFrame
			e.setBGMFadeLocked(TargetSampleRate / 20) // 50ms micro-fade to avoid clicks
		}
		e.mu.Unlock()
		return
	}
	defer e.mu.Unlock()
	if len(e.bgmSamples) < 2 {
		return
	}
	pos := int(float64(len(e.bgmSamples)) * float64(progress))
	pos &^= 1 // keep stereo L/R channel alignment
	if pos >= len(e.bgmSamples) {
		pos = len(e.bgmSamples) - 2
	}
	if pos < 0 {
		pos = 0
	}
	e.bgmPos = pos
	e.setBGMFadeLocked(TargetSampleRate / 20) // 50ms micro-fade to avoid clicks
}

// IsTrackAssignedTo reports whether path is currently set as the custom BGM override for cat.
func (e *Engine) IsTrackAssignedTo(cat BGMCategory, path string) bool {
	if e == nil || path == "" {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	assigned := e.custom.BGMOverrides[cat]
	return assigned != "" && strings.EqualFold(filepath.Clean(assigned), filepath.Clean(path))
}

// PlayTrack loads and plays a specific audio file in the Jukebox immediately.
func (e *Engine) PlayTrack(path string, cat BGMCategory) {
	if e == nil || path == "" {
		return
	}
	cleanTarget := filepath.Clean(path)
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	loop := e.shouldLoopBGMLocked(cat)
	hasActive := e.bgmStream != nil || len(e.bgmSamples) >= 2 || e.bgmStreaming
	if strings.EqualFold(cleanTarget, e.currentTrack) && hasActive {
		e.currentCat = cat
		e.bgmLoop = loop
		e.paused = false
		var saveCfg *CustomAudioConfig
		if (e.custom.JukeboxMode == JukeboxLock || e.custom.JukeboxMode == JukeboxLoopOne) && !strings.EqualFold(e.custom.LockedTrack, e.currentTrack) {
			e.custom.LockedTrack = e.currentTrack
			cp := e.custom.Clone()
			saveCfg = &cp
		}
		e.mu.Unlock()
		if saveCfg != nil {
			_ = saveCustomConfig(e.root, *saveCfg)
		}
		return
	}
	e.currentCat = cat
	e.currentTrack = cleanTarget
	e.paused = false
	var saveCfg *CustomAudioConfig
	if (e.custom.JukeboxMode == JukeboxLock || e.custom.JukeboxMode == JukeboxLoopOne) && !strings.EqualFold(e.custom.LockedTrack, e.currentTrack) {
		e.custom.LockedTrack = e.currentTrack
		cp := e.custom.Clone()
		saveCfg = &cp
	}

	if pcm, ok := e.bgmCache[e.currentTrack]; ok {
		e.touchBGMCacheLocked(e.currentTrack)
		e.closeBGMStreamLocked()
		e.bgmGen++
		e.bgmSamples = pcm
		e.bgmPos = 0
		e.bgmLoop = loop
		e.bgmStreaming = false
		e.setBGMFadeLocked(TargetSampleRate / 12)
		e.mu.Unlock()
		if saveCfg != nil {
			_ = saveCustomConfig(e.root, *saveCfg)
		}
		return
	}
	target := e.currentTrack
	// Keep the currently playing BGM stream alive until the replacement stream is opened
	// and primed with its first chunk so track transitions never drop into silence.
	e.bgmGen++
	gen := e.bgmGen
	e.bgmStreaming = true
	e.mu.Unlock()
	if saveCfg != nil {
		_ = saveCustomConfig(e.root, *saveCfg)
	}

	openStream := func() {
		st, err := openBGMStream(target)
		if err != nil {
			e.mu.Lock()
			if e.bgmGen == gen {
				e.bgmStreaming = false
				if e.bgmStream == nil && len(e.bgmSamples) == 0 {
					e.currentTrack = ""
				}
			}
			e.mu.Unlock()
			return
		}
		firstChunk, _, _ := st.ReadChunk(defaultStreamChunkSamps)
		var bufCopy []int16
		if len(firstChunk) > 0 {
			bufCopy = append([]int16(nil), firstChunk...)
		}
		e.mu.Lock()
		if e.bgmGen != gen || e.closed {
			e.mu.Unlock()
			_ = st.Close()
			return
		}
		e.closeBGMStreamLocked()
		e.bgmSamples = nil
		e.bgmPos = 0
		e.bgmStream = st
		e.bgmStreamBuf = bufCopy
		e.bgmStreamPos = 0
		e.bgmTotalFrames = st.TotalFrames()
		e.bgmPlayedFrames = 0
		e.bgmLoop = e.shouldLoopBGMLocked(cat)
		e.bgmStreaming = false
		e.setBGMFadeLocked(TargetSampleRate / 12)
		e.mu.Unlock()
	}

	if e.headless {
		openStream()
	} else {
		go openStream()
	}
}

func (e *Engine) shouldLoopBGMLocked(cat BGMCategory) bool {
	loop := e.custom.JukeboxMode != JukeboxShuffle
	if (cat == BGMWin || cat == BGMLose) && e.custom.JukeboxMode == JukeboxAuto {
		loop = false
	}
	return loop
}

func (e *Engine) reopenLoopingStream(target string, cat BGMCategory, gen uint64) {
	if target == "" {
		return
	}
	st, err := openBGMStream(target)
	if err != nil {
		e.mu.Lock()
		if e.bgmGen == gen {
			e.bgmStreaming = false
			if e.bgmStream == nil && len(e.bgmSamples) == 0 {
				e.currentTrack = ""
			}
		}
		e.mu.Unlock()
		return
	}
	firstChunk, _, _ := st.ReadChunk(defaultStreamChunkSamps)
	var bufCopy []int16
	if len(firstChunk) > 0 {
		bufCopy = append([]int16(nil), firstChunk...)
	}
	e.mu.Lock()
	if e.closed || e.bgmGen != gen {
		e.mu.Unlock()
		_ = st.Close()
		return
	}
	e.closeBGMStreamLocked()
	e.bgmStream = st
	e.bgmStreamBuf = bufCopy
	e.bgmStreamPos = 0
	e.bgmTotalFrames = st.TotalFrames()
	e.bgmPlayedFrames = 0
	e.bgmLoop = e.shouldLoopBGMLocked(cat)
	e.bgmStreaming = false
	e.setBGMFadeLocked(TargetSampleRate / 30)
	e.mu.Unlock()
}

// PlayNextTrack advances to the next track in the Jukebox library (or random in Shuffle mode).
func (e *Engine) PlayNextTrack() {
	e.mu.Lock()
	list := e.jukeboxList
	cur := e.currentTrack
	mode := e.custom.JukeboxMode
	e.mu.Unlock()
	if len(list) == 0 {
		return
	}
	if mode == JukeboxShuffle && len(list) > 1 {
		pick := list[rand.Intn(len(list))]
		if strings.EqualFold(pick.Path, cur) {
			pick = list[(rand.Intn(len(list)-1)+1)%len(list)]
		}
		e.PlayTrack(pick.Path, pick.Category)
		return
	}
	idx := 0
	for i, tr := range list {
		if strings.EqualFold(tr.Path, cur) {
			idx = (i + 1) % len(list)
			break
		}
	}
	e.PlayTrack(list[idx].Path, list[idx].Category)
}

// PlayPrevTrack rewinds to the previous track in the Jukebox library.
func (e *Engine) PlayPrevTrack() {
	e.mu.Lock()
	list := e.jukeboxList
	cur := e.currentTrack
	e.mu.Unlock()
	if len(list) == 0 {
		return
	}
	idx := len(list) - 1
	for i, tr := range list {
		if strings.EqualFold(tr.Path, cur) {
			idx = (i - 1 + len(list)) % len(list)
			break
		}
	}
	e.PlayTrack(list[idx].Path, list[idx].Category)
}

// ApplySettings updates enable flags and volume levels in real time (0.0..1.5 = 0%..150%).
func (e *Engine) ApplySettings(enableSound, enableMusic bool, soundVol, musicVol float64) {
	e.mu.Lock()
	e.enableSound = enableSound
	e.enableMusic = enableMusic
	e.soundVol = clampVolume(soundVol)
	e.musicVol = clampVolume(musicVol)
	e.mu.Unlock()
}

// SetMuted toggles global master mute (for quick in-duel or top-bar mute button).
func (e *Engine) SetMuted(muted bool) {
	e.mu.Lock()
	e.muted = muted
	e.mu.Unlock()
}

// IsMuted reports whether global master mute is active.
func (e *Engine) IsMuted() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.muted
}

// PlaySFX plays a named sound effect (overlapping up to 16 simultaneous voices).
func (e *Engine) PlaySFX(name string) {
	if e == nil {
		return
	}
	key := strings.ToLower(name)
	e.mu.Lock()
	if !e.enableSound || e.muted || e.closed {
		e.mu.Unlock()
		return
	}
	origKey := key
	// Resolve granular Master Duel-style SFX keys through fallback chain when not installed.
	resolveKey := key
	var cachedPCM []int16
	var isCached bool
	var path string
	var found bool
	for depth := 0; depth < 4; depth++ {
		if pcm, ok := e.sfxCache[resolveKey]; ok {
			cachedPCM = pcm
			isCached = true
			found = true
			break
		}
		if p, ok := e.sfxFiles[resolveKey]; ok {
			path = p
			found = true
			break
		}
		next, hasFallback := sfxFallbackChain[resolveKey]
		if !hasFallback {
			break
		}
		resolveKey = next
	}
	if !found {
		e.mu.Unlock()
		return
	}
	// Coalesce identical rapid-fire SFX bursts on both the requested and resolved keys
	// so aliased events (e.g. directattack -> attack) or duplicate triggers never double-play.
	if !e.headless {
		window := 45 * time.Millisecond
		if origKey == SFXAttack || origKey == SFXDirectAttack || resolveKey == SFXAttack {
			window = 180 * time.Millisecond
		}
		now := time.Now()
		if prev, ok := e.lastSFXAt[resolveKey]; ok && now.Sub(prev) < window {
			e.mu.Unlock()
			return
		}
		if origKey != resolveKey {
			if prev, ok := e.lastSFXAt[origKey]; ok && now.Sub(prev) < window {
				e.mu.Unlock()
				return
			}
		}
		e.lastSFXAt[resolveKey] = now
		e.lastSFXAt[origKey] = now
	}
	if isCached {
		e.enqueueVoiceLocked(cachedPCM, origKey)
		e.mu.Unlock()
		return
	}
	if e.sfxLoading[resolveKey] {
		e.mu.Unlock()
		return
	}
	key = resolveKey
	e.sfxLoading[key] = true
	e.mu.Unlock()

	decodeAndPlay := func() {
		pcm, err := DecodeFile(path)
		if err == nil && len(pcm) > 0 {
			pcm = normalizeSFXLevel(trimSFXLeadingSilence(pcm))
		}
		e.mu.Lock()
		delete(e.sfxLoading, key)
		if err == nil && len(pcm) > 0 && !e.closed && e.sfxFiles[key] == path {
			e.sfxCache[key] = pcm
			if e.enableSound && !e.muted {
				e.enqueueVoiceLocked(pcm, origKey)
			}
		}
		e.mu.Unlock()
	}

	if e.headless {
		decodeAndPlay()
	} else {
		go decodeAndPlay()
	}
}

func (e *Engine) enqueueVoiceLocked(pcm []int16, key string) {
	if len(e.voices) >= 16 {
		e.voices = e.voices[1:]
	}
	e.voices = append(e.voices, sfxVoice{
		samples: pcm,
		pos:     0,
		gain:    sfxRelativeGain(key),
	})
	if isHeroDuckSFX(key) {
		e.bgmDuckHold = (TargetSampleRate * 380) / 1000 // hold duck ~380ms
		if e.bgmDuckGain > 0.58 {
			e.bgmDuckGain = 0.58
		}
	}
}

// PlayBGM transitions the background music to the requested category.
// In Jukebox Lock / Loop 1 / Shuffle mode with an active track, contextual switches are ignored so the user's track stays playing!
func (e *Engine) PlayBGM(cat BGMCategory) {
	if e == nil {
		return
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	// Respect Jukebox Lock / Loop One / Shuffle once a track is already playing
	if e.custom.JukeboxMode != JukeboxAuto && e.currentTrack != "" && cat != BGMNone {
		e.mu.Unlock()
		return
	}
	// On startup in Lock / Loop One mode, resume the persisted single BGM track automatically
	if (e.custom.JukeboxMode == JukeboxLock || e.custom.JukeboxMode == JukeboxLoopOne) && e.currentTrack == "" && cat != BGMNone && e.custom.LockedTrack != "" {
		if _, err := os.Stat(e.custom.LockedTrack); err == nil {
			locked := e.custom.LockedTrack
			e.mu.Unlock()
			e.PlayTrack(locked, cat)
			return
		}
	}
	hasActive := e.bgmStream != nil || len(e.bgmSamples) >= 2 || e.bgmStreaming
	if cat == e.currentCat && e.currentTrack != "" && hasActive {
		e.mu.Unlock()
		return
	}
	if cat == BGMNone {
		e.currentCat = BGMNone
		e.currentTrack = ""
		e.bgmGen++
		e.closeBGMStreamLocked()
		e.bgmSamples = nil
		e.bgmPos = 0
		e.bgmStreaming = false
		e.mu.Unlock()
		return
	}

	var chosen string
	if ov := e.custom.BGMOverrides[cat]; ov != "" {
		if _, err := os.Stat(ov); err == nil {
			chosen = ov
		}
	}
	if chosen == "" {
		files := e.bgmFiles[cat]
		isDuelFamily := e.currentCat == BGMDuel || e.currentCat == BGMAdvantage || e.currentCat == BGMDisadvantage
		if len(files) == 0 && (cat == BGMAdvantage || cat == BGMDisadvantage) {
			// No dedicated advantage/disadvantage tracks installed: keep the active duel BGM
			// playing uninterrupted instead of restarting or dropping into silence.
			if hasActive && isDuelFamily && e.currentTrack != "" {
				e.currentCat = cat
				e.mu.Unlock()
				return
			}
			files = e.bgmFiles[BGMDuel]
		}
		if cat == BGMDuel && hasActive && (e.currentCat == BGMAdvantage || e.currentCat == BGMDisadvantage) && e.currentTrack != "" {
			for _, f := range files {
				if strings.EqualFold(filepath.Clean(f), e.currentTrack) {
					e.currentCat = cat
					e.mu.Unlock()
					return
				}
			}
		}
		if len(files) == 0 {
			e.currentCat = cat
			e.mu.Unlock()
			return
		}
		chosen = files[0]
		if len(files) > 1 {
			chosen = files[rand.Intn(len(files))]
		}
	}
	e.mu.Unlock()
	e.PlayTrack(chosen, cat)
}

// Close shuts down the audio stream cleanly.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.closed = true
	e.closeBGMStreamLocked()
	p := e.player
	e.player = nil
	e.mu.Unlock()
	if p != nil {
		p.PauseAndStopReading()
	}
}

// MixPCM fills dst with interleaved stereo 16-bit LE PCM bytes (exposed for deterministic tests).
func (e *Engine) MixPCM(dst []byte) int {
	frames := len(dst) / 4
	if frames == 0 {
		return 0
	}

	var triggerNext bool
	var reopenPath string
	var reopenCat BGMCategory
	var reopenGen uint64
	e.mu.Lock()

	hasBGM := e.enableMusic && !e.paused && (e.bgmStream != nil || len(e.bgmSamples) >= 2)
	hasSFX := e.enableSound && len(e.voices) > 0
	if e.closed || e.muted || (!hasBGM && !hasSFX) {
		clear(dst[:frames*4])
		e.mu.Unlock()
		return frames * 4
	}

	bgmGain := 0.0
	if e.enableMusic && !e.paused && (e.bgmStream != nil || len(e.bgmSamples) >= 2) {
		pBGM := e.packBGMGain
		if pBGM <= 0 {
			pBGM = 1.0
		}
		bgmGain = e.musicVol * 0.72 * pBGM
	}
	sfxGain := 0.0
	if e.enableSound {
		pSFX := e.packSFXGain
		if pSFX <= 0 {
			pSFX = 1.0
		}
		sfxGain = e.soundVol * 1.00 * pSFX
	}

	const fadeFrames = TargetSampleRate / 12

	for i := 0; i < frames; i++ {
		var mixL, mixR int32

		if bgmGain > 0 && e.bgmStream != nil {
			if e.bgmStreamPos+1 >= len(e.bgmStreamBuf) {
				chunk, eof, err := e.bgmStream.ReadChunk(defaultStreamChunkSamps)
				if len(chunk) >= 2 {
					e.bgmStreamBuf = chunk
					e.bgmStreamPos = 0
				} else if eof || err != nil {
					if e.bgmLoop && (err == nil || e.bgmPlayedFrames > 0) {
						looped := false
						if err == nil {
							if _, sErr := e.bgmStream.SeekFraction(0); sErr == nil {
								e.bgmPlayedFrames = 0
								e.setBGMFadeLocked(TargetSampleRate / 30) // subtle 33ms anti-click on loop wrap
								chunk, _, _ = e.bgmStream.ReadChunk(defaultStreamChunkSamps)
								if len(chunk) >= 2 {
									e.bgmStreamBuf = chunk
									e.bgmStreamPos = 0
									looped = true
								}
							}
						}
						if !looped {
							// Recover cleanly by reopening the track instead of letting BGM die into silence.
							e.closeBGMStreamLocked()
							if e.currentTrack != "" && !e.bgmStreaming {
								reopenPath = e.currentTrack
								reopenCat = e.currentCat
								reopenGen = e.bgmGen
								e.bgmStreaming = true
							}
						}
					} else {
						e.closeBGMStreamLocked()
						if e.custom.JukeboxMode == JukeboxShuffle {
							triggerNext = true
						}
					}
				}
			}
			if e.bgmStream != nil && e.bgmStreamPos+1 < len(e.bgmStreamBuf) {
				if e.bgmDuckHold > 0 {
					e.bgmDuckHold--
				} else if e.bgmDuckGain < 1.0 {
					e.bgmDuckGain += 0.42 / float64((TargetSampleRate*420)/1000)
					if e.bgmDuckGain > 1.0 {
						e.bgmDuckGain = 1.0
					}
				}
				g := bgmGain * e.bgmDuckGain
				if e.bgmFadeIn > 0 {
					fadeTotal := e.bgmFadeTotal
					if fadeTotal <= 0 {
						fadeTotal = fadeFrames
					}
					progress := float64(fadeTotal-e.bgmFadeIn) / float64(fadeTotal)
					if progress < 0 {
						progress = 0
					}
					g *= progress
					e.bgmFadeIn--
				}
				mixL += int32(float64(e.bgmStreamBuf[e.bgmStreamPos]) * g)
				mixR += int32(float64(e.bgmStreamBuf[e.bgmStreamPos+1]) * g)
				e.bgmStreamPos += 2
				e.bgmPlayedFrames++
			}
		} else if bgmGain > 0 && len(e.bgmSamples) >= 2 {
			// Compute smooth stereo crossfade window (~350ms) when looping full tracks
			loopXfade := 0
			if e.bgmLoop && !e.bgmStreaming && len(e.bgmSamples) >= TargetSampleRate*4 {
				loopXfade = (TargetSampleRate / 3) * 2 // ~333ms stereo samples
				maxXfade := (len(e.bgmSamples) / 8) &^ 1
				if loopXfade > maxXfade {
					loopXfade = maxXfade
				}
			}
			if e.bgmPos+1 >= len(e.bgmSamples) {
				if e.bgmStreaming {
					// Background decoder is still appending PCM chunks; hold position briefly
				} else if e.bgmLoop {
					if loopXfade > 0 {
						// Head [0..loopXfade) was already crossfaded in during the tail
						e.bgmPos = loopXfade
					} else {
						e.bgmPos = 0
					}
				} else {
					e.bgmSamples = nil
					if e.custom.JukeboxMode == JukeboxShuffle {
						triggerNext = true
					}
				}
			}
			if len(e.bgmSamples) >= 2 && e.bgmPos+1 < len(e.bgmSamples) {
				// Smooth BGM ducking envelope recovery after hero SFX
				if e.bgmDuckHold > 0 {
					e.bgmDuckHold--
				} else if e.bgmDuckGain < 1.0 {
					e.bgmDuckGain += 0.42 / float64((TargetSampleRate*420)/1000)
					if e.bgmDuckGain > 1.0 {
						e.bgmDuckGain = 1.0
					}
				}
				g := bgmGain * e.bgmDuckGain
				if e.bgmFadeIn > 0 {
					fadeTotal := e.bgmFadeTotal
					if fadeTotal <= 0 {
						fadeTotal = fadeFrames
					}
					progress := float64(fadeTotal-e.bgmFadeIn) / float64(fadeTotal)
					if progress < 0 {
						progress = 0
					}
					g *= progress
					e.bgmFadeIn--
				}
				sL := float64(e.bgmSamples[e.bgmPos])
				sR := float64(e.bgmSamples[e.bgmPos+1])
				if loopXfade > 0 {
					rem := len(e.bgmSamples) - e.bgmPos
					if rem <= loopXfade {
						headPos := loopXfade - rem
						if headPos >= 0 && headPos+1 < len(e.bgmSamples) {
							t := float64(headPos) / float64(loopXfade)
							s := t * t * (3.0 - 2.0*t) // smoothstep S-curve
							sL = sL*(1.0-s) + float64(e.bgmSamples[headPos])*s
							sR = sR*(1.0-s) + float64(e.bgmSamples[headPos+1])*s
						}
					}
				}
				mixL += int32(sL * g)
				mixR += int32(sR * g)
				e.bgmPos += 2
			}
		}

		if sfxGain > 0 && len(e.voices) > 0 {
			polyScale := 1.0
			if len(e.voices) > 2 {
				polyScale = 1.0 / math.Sqrt(float64(len(e.voices))/2.0)
			}
			for vi := 0; vi < len(e.voices); {
				v := &e.voices[vi]
				if v.pos+1 >= len(v.samples) {
					e.voices[vi] = e.voices[len(e.voices)-1]
					e.voices = e.voices[:len(e.voices)-1]
					continue
				}
				vg := v.gain
				if vg <= 0 {
					vg = 1.0
				}
				g := sfxGain * vg * polyScale
				mixL += int32(float64(v.samples[v.pos]) * g)
				mixR += int32(float64(v.samples[v.pos+1]) * g)
				v.pos += 2
				vi++
			}
		}

		binary.LittleEndian.PutUint16(dst[i*4:], uint16(softClip16(mixL)))
		binary.LittleEndian.PutUint16(dst[i*4+2:], uint16(softClip16(mixR)))
	}
	e.mu.Unlock()

	if reopenPath != "" {
		if e.headless {
			e.reopenLoopingStream(reopenPath, reopenCat, reopenGen)
		} else {
			go e.reopenLoopingStream(reopenPath, reopenCat, reopenGen)
		}
	} else if triggerNext && !e.headless {
		go e.PlayNextTrack()
	}

	return frames * 4
}

type mixerReader struct {
	e *Engine
}

func (m *mixerReader) Read(p []byte) (int, error) {
	n := (len(p) / 4) * 4
	if n == 0 {
		return 0, nil
	}
	return m.e.MixPCM(p[:n]), nil
}

func clampVolume(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1.5 {
		return 1.5
	}
	return v
}

// softClip16 applies a smooth knee above ±28000 so boosted BGM + overlapping SFX
// stay full and punchy without harsh digital clipping.
func softClip16(x int32) int16 {
	const knee = 28000.0
	const ceiling = 32767.0
	ax := math.Abs(float64(x))
	if ax <= knee {
		return int16(x)
	}
	excess := (ax - knee) / (ceiling - knee)
	shaped := knee + (ceiling-knee)*math.Tanh(excess)
	if shaped > ceiling {
		shaped = ceiling
	}
	if x < 0 {
		return int16(-math.Round(shaped))
	}
	return int16(math.Round(shaped))
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
