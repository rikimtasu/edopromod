package audio

import (
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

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
)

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
}

// Engine is a pure-Go, zero-CGO software-mixed audio engine playing looping BGM and
// polyphonic SFX through a single oto/v3 hardware stream.
type Engine struct {
	root     string
	headless bool

	mu           sync.Mutex
	enableSound  bool
	enableMusic  bool
	soundVol     float64
	musicVol     float64
	muted        bool
	closed       bool
	started      bool

	bgmFiles   map[BGMCategory][]string
	sfxFiles   map[string]string
	sfxCache   map[string][]int16
	bgmCache   map[string][]int16
	sfxLoading map[string]bool

	currentCat   BGMCategory
	currentTrack string
	bgmSamples   []int16
	bgmPos       int
	bgmLoop      bool
	bgmFadeIn    int // remaining fade-in frames

	voices []sfxVoice

	ctx    *oto.Context
	player *oto.Player
}

// NewEngine creates and starts the pure-Go audio engine rooted at EDOProMod's runtime directory.
func NewEngine(root string, cfg Config) *Engine {
	e := newBaseEngine(root, cfg, false)
	go e.startHardware()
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
		soundVol:    clampUnit(cfg.SoundVolume),
		musicVol:    clampUnit(cfg.MusicVolume),
		bgmFiles:    make(map[BGMCategory][]string),
		sfxFiles:    make(map[string]string),
		sfxCache:    make(map[string][]int16),
		bgmCache:    make(map[string][]int16),
		sfxLoading:  make(map[string]bool),
	}
	e.scanAssets()
	return e
}

func (e *Engine) startHardware() {
	if e.headless {
		return
	}
	op := &oto.NewContextOptions{
		SampleRate:   TargetSampleRate,
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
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
	e.player.Play()
	e.started = true
	e.mu.Unlock()
}

func (e *Engine) scanAssets() {
	soundDir := filepath.Join(e.root, "sound")
	if entries, err := os.ReadDir(soundDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ent.Name()))
			if ext != ".wav" && ext != ".mp3" {
				continue
			}
			base := strings.ToLower(strings.TrimSuffix(ent.Name(), ext))
			e.sfxFiles[base] = filepath.Join(soundDir, ent.Name())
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
			if ext == ".mp3" || ext == ".wav" {
				list = append(list, filepath.Join(dir, ent.Name()))
			}
		}
		sort.Strings(list)
		if len(list) > 0 {
			e.bgmFiles[cat] = list
		}
	}
}

// SFXCount reports how many sound effects were discovered on disk.
func (e *Engine) SFXCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.sfxFiles)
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

// ApplySettings updates enable flags and volume levels in real time.
func (e *Engine) ApplySettings(enableSound, enableMusic bool, soundVol, musicVol float64) {
	e.mu.Lock()
	e.enableSound = enableSound
	e.enableMusic = enableMusic
	e.soundVol = clampUnit(soundVol)
	e.musicVol = clampUnit(musicVol)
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
	if pcm, ok := e.sfxCache[key]; ok {
		e.enqueueVoiceLocked(pcm)
		e.mu.Unlock()
		return
	}
	path, ok := e.sfxFiles[key]
	if !ok || e.sfxLoading[key] {
		e.mu.Unlock()
		return
	}
	e.sfxLoading[key] = true
	e.mu.Unlock()

	decodeAndPlay := func() {
		pcm, err := DecodeFile(path)
		e.mu.Lock()
		delete(e.sfxLoading, key)
		if err == nil && len(pcm) > 0 {
			e.sfxCache[key] = pcm
			if e.enableSound && !e.muted && !e.closed {
				e.enqueueVoiceLocked(pcm)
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

func (e *Engine) enqueueVoiceLocked(pcm []int16) {
	if len(e.voices) >= 16 {
		e.voices = e.voices[1:]
	}
	e.voices = append(e.voices, sfxVoice{samples: pcm, pos: 0})
}

// PlayBGM transitions the background music to the requested category.
// If the category is already playing, this is a no-op.
func (e *Engine) PlayBGM(cat BGMCategory) {
	if e == nil {
		return
	}
	e.mu.Lock()
	if e.closed || cat == e.currentCat {
		e.mu.Unlock()
		return
	}
	if cat == BGMNone {
		e.currentCat = BGMNone
		e.currentTrack = ""
		e.bgmSamples = nil
		e.bgmPos = 0
		e.mu.Unlock()
		return
	}
	files := e.bgmFiles[cat]
	if len(files) == 0 {
		// Fall back to duel/menu track if a specific mood folder is empty
		if cat == BGMAdvantage || cat == BGMDisadvantage {
			files = e.bgmFiles[BGMDuel]
		}
	}
	if len(files) == 0 {
		e.currentCat = cat
		e.mu.Unlock()
		return
	}

	chosen := files[0]
	if len(files) > 1 {
		chosen = files[rand.Intn(len(files))]
	}
	loop := cat != BGMLose
	e.currentCat = cat
	e.currentTrack = chosen

	if pcm, ok := e.bgmCache[chosen]; ok {
		e.bgmSamples = pcm
		e.bgmPos = 0
		e.bgmLoop = loop
		e.bgmFadeIn = TargetSampleRate / 4 // 250ms smooth fade-in
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()

	loadBGM := func() {
		pcm, err := DecodeFile(chosen)
		if err != nil || len(pcm) == 0 {
			return
		}
		e.mu.Lock()
		e.bgmCache[chosen] = pcm
		if e.currentTrack == chosen && !e.closed {
			e.bgmSamples = pcm
			e.bgmPos = 0
			e.bgmLoop = loop
			e.bgmFadeIn = TargetSampleRate / 4
		}
		e.mu.Unlock()
	}

	if e.headless {
		loadBGM()
	} else {
		go loadBGM()
	}
}

// Close shuts down the audio stream cleanly.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.closed = true
	p := e.player
	e.player = nil
	e.mu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

// MixPCM fills dst with interleaved stereo 16-bit LE PCM bytes (exposed for deterministic tests).
func (e *Engine) MixPCM(dst []byte) int {
	frames := len(dst) / 4
	if frames == 0 {
		return 0
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.closed || e.muted {
		for i := range dst {
			dst[i] = 0
		}
		return frames * 4
	}

	bgmGain := 0.0
	if e.enableMusic && len(e.bgmSamples) >= 2 {
		bgmGain = e.musicVol * 0.55 // keep headroom for SFX punch
	}
	sfxGain := 0.0
	if e.enableSound {
		sfxGain = e.soundVol * 0.85
	}

	const fadeFrames = TargetSampleRate / 4

	for i := 0; i < frames; i++ {
		var mixL, mixR int32

		if bgmGain > 0 && len(e.bgmSamples) >= 2 {
			if e.bgmPos+1 >= len(e.bgmSamples) {
				if e.bgmLoop {
					e.bgmPos = 0
				} else {
					e.bgmSamples = nil
				}
			}
			if len(e.bgmSamples) >= 2 {
				g := bgmGain
				if e.bgmFadeIn > 0 {
					progress := float64(fadeFrames-e.bgmFadeIn) / float64(fadeFrames)
					if progress < 0 {
						progress = 0
					}
					g *= progress
					e.bgmFadeIn--
				}
				mixL += int32(float64(e.bgmSamples[e.bgmPos]) * g)
				mixR += int32(float64(e.bgmSamples[e.bgmPos+1]) * g)
				e.bgmPos += 2
			}
		}

		if sfxGain > 0 && len(e.voices) > 0 {
			for vi := 0; vi < len(e.voices); {
				v := &e.voices[vi]
				if v.pos+1 >= len(v.samples) {
					e.voices[vi] = e.voices[len(e.voices)-1]
					e.voices = e.voices[:len(e.voices)-1]
					continue
				}
				mixL += int32(float64(v.samples[v.pos]) * sfxGain)
				mixR += int32(float64(v.samples[v.pos+1]) * sfxGain)
				v.pos += 2
				vi++
			}
		}

		binary.LittleEndian.PutUint16(dst[i*4:], uint16(clamp16(mixL)))
		binary.LittleEndian.PutUint16(dst[i*4+2:], uint16(clamp16(mixR)))
	}

	return frames * 4
}

type mixerReader struct {
	e *Engine
}

func (m *mixerReader) Read(p []byte) (int, error) {
	// Ensure 4-byte frame alignment
	n := (len(p) / 4) * 4
	if n == 0 {
		return 0, nil
	}
	return m.e.MixPCM(p[:n]), nil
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
