package data

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SystemConfig reads and updates config/system.conf while preserving unknown keys and comments.
type SystemConfig struct {
	Path               string
	Nickname           string
	LastDeck           string
	LastServer         string
	PreferOCGArt       bool
	Language           string
	UILanguage         string
	EnableSound        bool
	EnableMusic        bool
	SoundVolume        float64
	MusicVolume        float64
	VSync              bool
	ShowFPS            bool
	AutoChain          bool
	NoCheckDeck        bool
	NoShuffleDeck      bool
	HidePasscodes      bool
	AddCardNames       bool
	AutoSaveReplay     bool
	AutoUpdateBot      bool
	Field3D            bool
	FieldSpellBackdrop bool
	DuelPace           string // "slow", "normal", "fast"
	DisplayFullscreen  bool
	DisplayResolution  string
	CustomBG           string
	CustomCover        string
	CustomPlaymat      string
	PlayerAvatar       string
	rawLines           []string
	keyToLineIdx       map[string]int
}

func LoadSystemConfig(root string) *SystemConfig {
	cfg := &SystemConfig{
		Path:               filepath.Join(root, "config", "system.conf"),
		Nickname:           "Player",
		LastDeck:           "",
		LastServer:         "[SRVPRO] MyCard / SrvPro OCG (Casual)",
		PreferOCGArt:       true,
		Language:           "English",
		UILanguage:         "en",
		EnableSound:        true,
		EnableMusic:        true,
		SoundVolume:        0.8,
		MusicVolume:        0.6,
		VSync:              true,
		ShowFPS:            true,
		AutoSaveReplay:     true,
		AutoUpdateBot:      true,
		Field3D:            true,
		DisplayFullscreen:  true,
		DisplayResolution:  DefaultDisplayMode(),
		FieldSpellBackdrop: false,
		DuelPace:           "normal",
		keyToLineIdx:       make(map[string]int),
	}

	f, err := os.Open(cfg.Path)
	if err != nil {
		return cfg
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		idx := len(cfg.rawLines)
		cfg.rawLines = append(cfg.rawLines, line)

		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		eq := strings.IndexByte(trim, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(trim[:eq])
		v := strings.TrimSpace(trim[eq+1:])
		cfg.keyToLineIdx[k] = idx

		switch k {
		case "nickname":
			if v != "" {
				cfg.Nickname = v
			}
		case "lastdeck":
			cfg.LastDeck = v
		case "lastServer":
			cfg.LastServer = v
		case "prefer_ocg_art":
			cfg.PreferOCGArt = v == "1" || strings.EqualFold(v, "true")
		case "locale":
			if v != "" {
				cfg.Language = v
			}
		case "ui_language":
			if v != "" {
				cfg.UILanguage = v
			}
		case "enable_sound":
			cfg.EnableSound = v != "0"
		case "enable_music":
			cfg.EnableMusic = v != "0"
		case "sound_volume":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f > 1 {
					f /= 100.0
				}
				cfg.SoundVolume = clamp01(f)
			}
		case "music_volume":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f > 1 {
					f /= 100.0
				}
				cfg.MusicVolume = clamp01(f)
			}
		case "vsync":
			cfg.VSync = v != "0"
		case "show_fps":
			cfg.ShowFPS = v != "0"
		case "autochain":
			cfg.AutoChain = v != "0"
		case "noCheckDeckContent":
			cfg.NoCheckDeck = v != "0"
		case "noShuffleDeck":
			cfg.NoShuffleDeck = v != "0"
		case "hide_passcodes":
			cfg.HidePasscodes = v != "0"
		case "add_card_names":
			cfg.AddCardNames = v != "0"
		case "auto_save_replay":
			cfg.AutoSaveReplay = v != "0"
		case "auto_update_bot":
			cfg.AutoUpdateBot = v != "0"
		case "field_3d":
			cfg.Field3D = v != "0"
		case "field_spell_backdrop":
			cfg.FieldSpellBackdrop = v != "0"
		case "duel_pace":
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "slow", "normal", "fast":
				cfg.DuelPace = strings.ToLower(strings.TrimSpace(v))
			}
		case "display_fullscreen":
			cfg.DisplayFullscreen = v != "0"
		case "display_resolution":
			cfg.DisplayResolution = strings.TrimSpace(v)
		case "custom_bg":
			cfg.CustomBG = v
		case "custom_cover":
			cfg.CustomCover = v
		case "custom_playmat":
			cfg.CustomPlaymat = v
		case "player_avatar":
			cfg.PlayerAvatar = v
		}
	}
	return cfg
}

func (c *SystemConfig) Save() error {
	if c.keyToLineIdx == nil {
		c.keyToLineIdx = make(map[string]int)
	}
	set := func(k, v string) {
		line := k + " = " + v
		if idx, ok := c.keyToLineIdx[k]; ok && idx < len(c.rawLines) {
			c.rawLines[idx] = line
		} else {
			c.keyToLineIdx[k] = len(c.rawLines)
			c.rawLines = append(c.rawLines, line)
		}
	}
	b2s := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}

	set("nickname", c.Nickname)
	set("lastdeck", c.LastDeck)
	set("lastServer", c.LastServer)
	set("prefer_ocg_art", b2s(c.PreferOCGArt))
	set("locale", c.Language)
	set("ui_language", c.UILanguage)
	set("enable_sound", b2s(c.EnableSound))
	set("enable_music", b2s(c.EnableMusic))
	set("sound_volume", strconv.Itoa(int(c.SoundVolume*100+0.5)))
	set("music_volume", strconv.Itoa(int(c.MusicVolume*100+0.5)))
	set("vsync", b2s(c.VSync))
	set("show_fps", b2s(c.ShowFPS))
	set("autochain", b2s(c.AutoChain))
	set("noCheckDeckContent", b2s(c.NoCheckDeck))
	set("noShuffleDeck", b2s(c.NoShuffleDeck))
	set("hide_passcodes", b2s(c.HidePasscodes))
	set("add_card_names", b2s(c.AddCardNames))
	set("auto_save_replay", b2s(c.AutoSaveReplay))
	set("auto_update_bot", b2s(c.AutoUpdateBot))
	set("field_3d", b2s(c.Field3D))
	set("field_spell_backdrop", b2s(c.FieldSpellBackdrop))
	set("duel_pace", c.DuelPace)
	set("display_fullscreen", b2s(c.DisplayFullscreen))
	set("display_resolution", c.DisplayResolution)
	set("custom_bg", c.CustomBG)
	set("custom_cover", c.CustomCover)
	set("custom_playmat", c.CustomPlaymat)
	set("player_avatar", c.PlayerAvatar)

	if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(c.Path, []byte(strings.Join(c.rawLines, "\n")+"\n"), 0o644)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
