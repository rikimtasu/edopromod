package audio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// JukeboxMode controls how BGM transitions across screens and track completion.
type JukeboxMode string

const (
	JukeboxAuto    JukeboxMode = "auto"     // Follow screen & duel LP mood automatically
	JukeboxLock    JukeboxMode = "lock"     // Lock current track across all screens & duels
	JukeboxLoopOne JukeboxMode = "loop_one" // Loop the currently chosen track forever
	JukeboxShuffle JukeboxMode = "shuffle"  // Shuffle through the full Jukebox library
)

// CustomAudioConfig stores user SE overrides, BGM category overrides, custom Jukebox tracks, mode, and active voicepack.
type CustomAudioConfig struct {
	SFXOverrides  map[string]string      `json:"sfx_overrides"`
	BGMOverrides  map[BGMCategory]string `json:"bgm_overrides"`
	JukeboxTracks []string               `json:"jukebox_tracks"`
	JukeboxMode   JukeboxMode            `json:"jukebox_mode"`
	LockedTrack   string                 `json:"locked_track,omitempty"`
	VoicePack     string                 `json:"voice_pack,omitempty"`
}

// Clone returns a deep copy of CustomAudioConfig safe for concurrent serialization.
func (c CustomAudioConfig) Clone() CustomAudioConfig {
	out := c
	if c.SFXOverrides != nil {
		out.SFXOverrides = make(map[string]string, len(c.SFXOverrides))
		for k, v := range c.SFXOverrides {
			out.SFXOverrides[k] = v
		}
	}
	if c.BGMOverrides != nil {
		out.BGMOverrides = make(map[BGMCategory]string, len(c.BGMOverrides))
		for k, v := range c.BGMOverrides {
			out.BGMOverrides[k] = v
		}
	}
	if c.JukeboxTracks != nil {
		out.JukeboxTracks = make([]string, len(c.JukeboxTracks))
		copy(out.JukeboxTracks, c.JukeboxTracks)
	}
	return out
}

// SFXInfo describes one configurable sound effect event for the Settings UI.
type SFXInfo struct {
	Key        string
	Label      string
	ActivePath string
	CustomPath string
}

// BGMInfo describes one configurable BGM context category for the Settings UI.
type BGMInfo struct {
	Category   BGMCategory
	Label      string
	TrackCount int
	CustomPath string
}

// BGMTrack describes a single playable track in the BGM Jukebox.
type BGMTrack struct {
	Title    string
	Path     string
	Category BGMCategory
	Format   string
	Custom   bool
}

// JukeboxStatus snapshots live BGM playback state for the Jukebox UI.
type JukeboxStatus struct {
	Title       string
	Path        string
	Format      string
	Category    BGMCategory
	Mode        JukeboxMode
	Paused      bool
	ElapsedSec  float64
	DurationSec float64
	Progress    float32
}

var AllSFXCatalog = []struct {
	Key   string
	Label string
}{
	{SFXSummon, "Normal Summon"},
	{SFXSpecialSummon, "Special Summon"},
	{SFXSummonFusion, "Fusion Summon"},
	{SFXSummonSynchro, "Synchro Summon"},
	{SFXSummonXyz, "Xyz Summon"},
	{SFXSummonLink, "Link Summon"},
	{SFXSummonRitual, "Ritual Summon"},
	{SFXSummonPendulum, "Pendulum Summon"},
	{SFXSummonBoss, "Ace / Boss Summon"},
	{SFXActivate, "Activate Effect"},
	{SFXChain, "Chain Link"},
	{SFXChainHigh, "High Chain Link (CL3+)"},
	{SFXChainResolve, "Chain Resolve"},
	{SFXNegate, "Effect Negated"},
	{SFXAttack, "Attack Declaration"},
	{SFXDirectAttack, "Direct Attack"},
	{SFXDamage, "LP Damage"},
	{SFXLethal, "Lethal Final Blow"},
	{SFXGainLP, "LP Recovery"},
	{SFXDestroyed, "Card Destroyed"},
	{SFXBanished, "Card Banished"},
	{SFXDraw, "Card Draw"},
	{SFXSet, "Card Set"},
	{SFXFlip, "Flip / Position Change"},
	{SFXPhase, "Phase Change"},
	{SFXNextTurn, "New Turn"},
	{SFXShuffle, "Shuffle Deck / Hand"},
	{SFXEquip, "Equip Card"},
	{SFXCoinFlip, "Coin Toss"},
	{SFXDiceRoll, "Dice Roll"},
	{SFXAddCounter, "Add Counter"},
	{SFXRemoveCounter, "Remove Counter"},
	{SFXPlayerEnter, "Player Joined Room"},
	{SFXChat, "Chat Message"},
}

var AllBGMCatalog = []struct {
	Cat   BGMCategory
	Label string
}{
	{BGMMenu, "Main Menu & Lobby"},
	{BGMDeck, "Deck Studio"},
	{BGMDuel, "Duel (Standard)"},
	{BGMAdvantage, "Duel (Advantage)"},
	{BGMDisadvantage, "Duel (Disadvantage)"},
	{BGMWin, "Victory"},
	{BGMLose, "Defeat"},
}

func customConfigPath(root string) string {
	return filepath.Join(root, "config", "audio_custom.json")
}

func loadCustomConfig(root string) CustomAudioConfig {
	cfg := CustomAudioConfig{
		SFXOverrides: map[string]string{},
		BGMOverrides: map[BGMCategory]string{},
		JukeboxMode:  JukeboxAuto,
	}
	raw, err := os.ReadFile(customConfigPath(root))
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.SFXOverrides == nil {
		cfg.SFXOverrides = map[string]string{}
	}
	if cfg.BGMOverrides == nil {
		cfg.BGMOverrides = map[BGMCategory]string{}
	}
	if cfg.JukeboxMode == "" {
		cfg.JukeboxMode = JukeboxAuto
	}
	return cfg
}

var customConfigSaveMu sync.Mutex

func saveCustomConfig(root string, cfg CustomAudioConfig) error {
	p := customConfigPath(root)
	dir := filepath.Dir(p)
	_ = os.MkdirAll(dir, 0755)
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	customConfigSaveMu.Lock()
	defer customConfigSaveMu.Unlock()
	tmp, err := os.CreateTemp(dir, ".audio_custom-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, p); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func trackDisplayTitle(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	title := strings.TrimSuffix(base, ext)
	title = strings.ReplaceAll(title, "_", " ")
	if title == "" {
		return base
	}
	return title
}
