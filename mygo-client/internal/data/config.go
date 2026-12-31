package data

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	LayoutArena      = "arena"
	LayoutMinimalist = "minimalist"
	LayoutOmega      = "omega"
	LayoutClassic    = "classic"

	MatTintOff    = "off"
	MatTintTeal   = "teal"
	MatTintIndigo = "indigo"
	MatTintRose   = "rose"

	OutlineSoft    = "soft"
	OutlineDefault = "default"
	OutlineBold    = "bold"
)

var CPULevels = []string{"Fast", "Standard", "Strong", "Master", "Tournament"}
var CPUStyles = []string{"Adaptive", "Aggressive", "Defensive", "Control", "Combo", "Competitive"}

// SystemConfig reads and updates config/system.conf while preserving unknown keys and comments.
type SystemConfig struct {
	Path                string
	Nickname            string
	LastDeck            string
	LastServer          string
	OnlineCore          string // "ygopro" (Fluorohydride/YGOPro)
	OnlineCPULevel      string
	OnlineCPUStyle      string
	PreferOCGArt        bool
	CardArtStyle        CardArtStyle
	CardArtQuality      CardArtQuality
	Language            string
	UILanguage          string
	EnableSound         bool
	EnableMusic         bool
	SoundVolume         float64
	MusicVolume         float64
	VSync               bool
	ShowFPS             bool
	AutoChain           bool
	NoCheckDeck         bool
	NoShuffleDeck       bool
	HidePasscodes       bool
	AddCardNames        bool
	AutoSaveReplay      bool
	AutoSaveReplayLimit int
	ReplaySaveFormat    string // "yrpX" (Stream) or "yrp3d" (Neos / MDPro3)
	AutoUpdateBot       bool
	Field3D             bool
	DuelLayout          string
	PlaymatTint         string
	FieldDimming        int
	ZoneOutline         string
	FanHands            bool
	ShowFieldIcons      bool
	FieldSpellBackdrop  bool
	DuelPace            string // "slow", "normal", "fast", "turbo"
	DisplayFullscreen   bool
	DisplayResolution   string
	CustomBG            string
	CustomCover         string
	CustomCoverP2       string
	CustomPlaymat       string
	CustomPlaymatP2     string
	DisableAutoPlaymat  bool
	ActiveAssetPack     string
	PlayerAvatar        string
	// Client Quick Settings
	ShowScopeLabels    bool
	HideArchetypes     bool
	FilterBotsByMR     bool
	UIScale            int
	HideHandsInReplays bool
	HideNamesInReplays bool
	IgnoreDeckLimits   bool
	NoCheckUpdates     bool
	ConfirmClearDeck   bool
	// Duel Quick Settings
	MuteOpponents         bool
	MuteSpectators        bool
	QuickAnimations       bool
	NoAnimations          bool
	KeepFieldAspect       bool
	KeepCardAspect        bool
	AlignPhaseRight       bool
	HideChainButtons      bool
	AutoChainOrder        bool
	DrawDottedLines       bool
	AutoMonsterPlace      bool
	RandomizePlace        bool
	AutoSTPlace           bool
	FakeDelay             bool
	AutoRPS               bool
	StartDuelChainMode    string   // "auto", "off", "on", "smart"
	AutoResetChainOn      bool     // reset Chain ON back to default after a window/phase
	MouseHoldChain        bool     // hold RMB to suppress chains, MMB/Side to force chains
	AutoPickBlindFacedown bool     // auto-pick blind random face-down card prompts
	AutoSkipSingleTarget  bool     // auto-confirm mandatory 1-target card/tribute prompts
	SelfChainBlacklist    []uint32 // card passcodes that auto-pass when chaining to own effects
	CNSearchStandard      string   // "all", "nw", "official", "md"
	ShowCNToolsInEnglish  bool     // show CN tri-standard search pills & subtitles even in English UI
	OBSOverlayEnabled     bool     // enable local 127.0.0.1 OBS Browser-Source overlay
	OBSOverlayPort        int      // loopback port for OBS overlay (default 47321)
	StreamingMode         bool     // replace displayed player names with lore-friendly aliases (Playmaker / Challenger)
	SuppressHeavyFX       bool     // zero-clutter speed mode: skip heavy cut-in/stomp duel animations
	DistinctExtraSleeve   bool     // visually distinguish Extra Deck sleeve tint/border from Main Deck
	BossCardCode          uint32   // global custom boss ace passcode that triggers climax BGM on summon
	rawLines              []string
	keyToLineIdx          map[string]int
}

// NormalizeOnlineCore normalizes the online server core preference to "ygopro".
func NormalizeOnlineCore(raw string) string {
	return "ygopro"
}

// NormalizeReplaySaveFormat normalizes a replay save format string to "yrpX" or "yrp3d".
func NormalizeReplaySaveFormat(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, ".")
	if s == "yrp3d" || strings.Contains(s, "yrp3d") || strings.Contains(s, "neos") || strings.Contains(s, "mdpro3") {
		return "yrp3d"
	}
	return "yrpX"
}

// ReplaySaveFormatLabel returns the human-readable UI label for a replay save format.
func ReplaySaveFormatLabel(raw string) string {
	if NormalizeReplaySaveFormat(raw) == "yrp3d" {
		return ".yrp3d (Neos / MDPro3)"
	}
	return ".yrpX (Stream)"
}

func LoadSystemConfig(root string) *SystemConfig {
	cfg := &SystemConfig{
		Path:                  filepath.Join(root, "config", "system.conf"),
		Nickname:              "Player",
		LastDeck:              "",
		LastServer:            "[SRVPRO] MyCard / SrvPro OCG (Casual)",
		OnlineCore:            "ygopro",
		OnlineCPULevel:        "Standard",
		OnlineCPUStyle:        "Adaptive",
		PreferOCGArt:          true,
		CardArtStyle:          ArtStyleOCG,
		CardArtQuality:        ArtQualitySD,
		Language:              "English",
		UILanguage:            "en",
		EnableSound:           true,
		EnableMusic:           true,
		SoundVolume:           0.8,
		MusicVolume:           0.6,
		VSync:                 true,
		ShowFPS:               true,
		AutoSaveReplay:        true,
		AutoSaveReplayLimit:   50,
		ReplaySaveFormat:      "yrpX",
		AutoUpdateBot:         true,
		Field3D:               true,
		DuelLayout:            LayoutArena,
		PlaymatTint:           MatTintOff,
		ZoneOutline:           OutlineDefault,
		ShowFieldIcons:        true,
		DisplayFullscreen:     true,
		DisplayResolution:     DefaultDisplayMode(),
		FieldSpellBackdrop:    false,
		DuelPace:              "normal",
		ShowScopeLabels:       true,
		FilterBotsByMR:        true,
		UIScale:               100,
		ConfirmClearDeck:      true,
		StartDuelChainMode:    "auto",
		AutoPickBlindFacedown: true,
		AutoSkipSingleTarget:  true,
		CNSearchStandard:      "all",
		OBSOverlayEnabled:     false,
		OBSOverlayPort:        47321,
		StreamingMode:         false,
		SuppressHeavyFX:       false,
		DistinctExtraSleeve:   false,
		BossCardCode:          0,
		keyToLineIdx:          make(map[string]int),
	}

	f, err := os.Open(cfg.Path)
	if err != nil {
		return cfg
	}
	defer f.Close()

	var preferOCGExplicit bool
	var artStyleExplicit bool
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
		case "online_core":
			cfg.OnlineCore = NormalizeOnlineCore(v)
		case "online_cpu_level":
			if slices.Contains(CPULevels, v) {
				cfg.OnlineCPULevel = v
			}
		case "online_cpu_style":
			if slices.Contains(CPUStyles, v) {
				cfg.OnlineCPUStyle = v
			}
		case "prefer_ocg_art":
			cfg.PreferOCGArt = v == "1" || strings.EqualFold(v, "true")
			preferOCGExplicit = true
		case "card_art_style":
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "auto") {
				artStyleExplicit = false
			} else {
				cfg.CardArtStyle = ParseCardArtStyle(v)
				artStyleExplicit = true
			}
		case "card_art_quality":
			cfg.CardArtQuality = ParseCardArtQuality(v)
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
				if f > 2.0 {
					f /= 100.0
				}
				cfg.SoundVolume = clampVol(f)
			}
		case "music_volume":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f > 2.0 {
					f /= 100.0
				}
				cfg.MusicVolume = clampVol(f)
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
		case "auto_save_replay_limit":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				cfg.AutoSaveReplayLimit = n
			}
		case "replay_save_format":
			cfg.ReplaySaveFormat = NormalizeReplaySaveFormat(v)
		case "auto_update_bot":
			cfg.AutoUpdateBot = v != "0"
		case "field_3d":
			cfg.Field3D = v != "0"
		case "duel_layout":
			switch layout := strings.ToLower(strings.TrimSpace(v)); layout {
			case LayoutArena, LayoutMinimalist, LayoutOmega, LayoutClassic:
				cfg.DuelLayout = layout
			}
		case "playmat_tint":
			switch tint := strings.ToLower(v); tint {
			case MatTintOff, MatTintTeal, MatTintIndigo, MatTintRose:
				cfg.PlaymatTint = tint
			}
		case "field_dimming":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 75 && n%25 == 0 {
				cfg.FieldDimming = n
			}
		case "zone_outline":
			switch outline := strings.ToLower(v); outline {
			case OutlineSoft, OutlineDefault, OutlineBold:
				cfg.ZoneOutline = outline
			}
		case "fan_hands":
			cfg.FanHands = v == "1"
		case "show_field_icons":
			cfg.ShowFieldIcons = v != "0"
		case "field_spell_backdrop":
			cfg.FieldSpellBackdrop = v != "0"
		case "duel_pace":
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "slow", "normal", "fast", "turbo":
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
		case "custom_cover_p2":
			cfg.CustomCoverP2 = v
		case "custom_playmat":
			cfg.CustomPlaymat = v
		case "custom_playmat_p2":
			cfg.CustomPlaymatP2 = v
		case "disable_auto_playmat":
			cfg.DisableAutoPlaymat = v == "1"
		case "active_asset_pack":
			cfg.ActiveAssetPack = v
		case "player_avatar":
			cfg.PlayerAvatar = v
		case "show_scope_labels":
			cfg.ShowScopeLabels = v != "0"
		case "hide_archetypes":
			cfg.HideArchetypes = v != "0"
		case "filter_bots_by_mr":
			cfg.FilterBotsByMR = v != "0"
		case "ui_scale":
			if n, err := strconv.Atoi(v); err == nil && n >= 75 && n <= 150 {
				cfg.UIScale = n
			}
		case "hide_hands_in_replays":
			cfg.HideHandsInReplays = v != "0"
		case "hide_names_in_replays":
			cfg.HideNamesInReplays = v != "0"
		case "ignore_deck_limits":
			cfg.IgnoreDeckLimits = v != "0"
		case "no_check_updates":
			cfg.NoCheckUpdates = v != "0"
		case "confirm_clear_deck":
			cfg.ConfirmClearDeck = v != "0"
		case "mute_opponents":
			cfg.MuteOpponents = v != "0"
		case "mute_spectators":
			cfg.MuteSpectators = v != "0"
		case "quick_animations":
			cfg.QuickAnimations = v != "0"
		case "no_animations":
			cfg.NoAnimations = v == "1" || strings.EqualFold(v, "true")
		case "keep_field_aspect":
			cfg.KeepFieldAspect = v != "0"
		case "keep_card_aspect":
			cfg.KeepCardAspect = v != "0"
		case "align_phase_right":
			cfg.AlignPhaseRight = v != "0"
		case "hide_chain_buttons":
			cfg.HideChainButtons = v != "0"
		case "auto_chain_order":
			cfg.AutoChainOrder = v != "0"
		case "draw_dotted_lines":
			cfg.DrawDottedLines = v != "0"
		case "auto_monster_place":
			cfg.AutoMonsterPlace = v != "0"
		case "randomize_place":
			cfg.RandomizePlace = v != "0"
		case "auto_st_place":
			cfg.AutoSTPlace = v != "0"
		case "fake_delay":
			cfg.FakeDelay = v != "0"
		case "auto_rps":
			cfg.AutoRPS = v != "0"
		case "start_duel_chain_mode":
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "auto", "off", "on", "smart":
				cfg.StartDuelChainMode = strings.ToLower(strings.TrimSpace(v))
			}
		case "auto_reset_chain_on":
			cfg.AutoResetChainOn = v != "0"
		case "mouse_hold_chain":
			cfg.MouseHoldChain = v != "0"
		case "auto_pick_blind_facedown":
			cfg.AutoPickBlindFacedown = v != "0"
		case "auto_skip_single_target":
			cfg.AutoSkipSingleTarget = v != "0"
		case "self_chain_blacklist":
			cfg.SelfChainBlacklist = ParsePasscodeList(v)
		case "cn_search_standard":
			cfg.CNSearchStandard = NormalizeCNStandard(v)
		case "show_cn_tools_in_english":
			cfg.ShowCNToolsInEnglish = v == "1" || strings.EqualFold(v, "true")
		case "obs_overlay_enabled":
			cfg.OBSOverlayEnabled = v == "1" || strings.EqualFold(v, "true")
		case "obs_overlay_port":
			if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p >= 1024 && p <= 65535 {
				cfg.OBSOverlayPort = p
			}
		case "streaming_mode":
			cfg.StreamingMode = v == "1" || strings.EqualFold(v, "true")
		case "suppress_heavy_fx":
			cfg.SuppressHeavyFX = v == "1" || strings.EqualFold(v, "true")
		case "distinct_extra_sleeve":
			cfg.DistinctExtraSleeve = v != "0" && !strings.EqualFold(v, "false")
		case "boss_card_code":
			if id, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32); err == nil {
				cfg.BossCardCode = uint32(id)
			}
		}
	}
	if !artStyleExplicit && preferOCGExplicit {
		if cfg.PreferOCGArt {
			cfg.CardArtStyle = ArtStyleOCG
		} else {
			cfg.CardArtStyle = ArtStyleTCG
		}
	}
	cfg.CardArtStyle = ParseCardArtStyle(string(cfg.CardArtStyle))
	cfg.CardArtQuality = ParseCardArtQuality(string(cfg.CardArtQuality))
	cfg.PreferOCGArt = cfg.EffectiveArtStyle() == ArtStyleOCG
	return cfg
}

// EffectiveArtStyle resolves CardArtStyle against the configured Card Language.
func (c *SystemConfig) EffectiveArtStyle() CardArtStyle {
	if c == nil {
		return ArtStyleOCG
	}
	return ResolveCardArtStyle(c.CardArtStyle, c.Language)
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
	c.OnlineCore = NormalizeOnlineCore(c.OnlineCore)
	set("online_core", c.OnlineCore)
	set("online_cpu_level", c.OnlineCPULevel)
	set("online_cpu_style", c.OnlineCPUStyle)
	c.CardArtStyle = ParseCardArtStyle(string(c.CardArtStyle))
	c.CardArtQuality = ParseCardArtQuality(string(c.CardArtQuality))
	c.PreferOCGArt = c.EffectiveArtStyle() == ArtStyleOCG
	set("prefer_ocg_art", b2s(c.PreferOCGArt))
	set("card_art_style", string(c.CardArtStyle))
	set("card_art_quality", string(c.CardArtQuality))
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
	set("auto_save_replay_limit", strconv.Itoa(c.AutoSaveReplayLimit))
	set("replay_save_format", NormalizeReplaySaveFormat(c.ReplaySaveFormat))
	set("auto_update_bot", b2s(c.AutoUpdateBot))
	set("field_3d", b2s(c.Field3D))
	set("duel_layout", c.DuelLayout)
	set("playmat_tint", c.PlaymatTint)
	set("field_dimming", strconv.Itoa(c.FieldDimming))
	set("zone_outline", c.ZoneOutline)
	set("fan_hands", b2s(c.FanHands))
	set("show_field_icons", b2s(c.ShowFieldIcons))
	set("field_spell_backdrop", b2s(c.FieldSpellBackdrop))
	set("duel_pace", c.DuelPace)
	set("display_fullscreen", b2s(c.DisplayFullscreen))
	set("display_resolution", c.DisplayResolution)
	set("custom_bg", c.CustomBG)
	set("custom_cover", c.CustomCover)
	set("custom_cover_p2", c.CustomCoverP2)
	set("custom_playmat", c.CustomPlaymat)
	set("custom_playmat_p2", c.CustomPlaymatP2)
	set("disable_auto_playmat", b2s(c.DisableAutoPlaymat))
	set("active_asset_pack", c.ActiveAssetPack)
	set("player_avatar", c.PlayerAvatar)
	set("show_scope_labels", b2s(c.ShowScopeLabels))
	set("hide_archetypes", b2s(c.HideArchetypes))
	set("filter_bots_by_mr", b2s(c.FilterBotsByMR))
	set("ui_scale", strconv.Itoa(c.UIScale))
	set("hide_hands_in_replays", b2s(c.HideHandsInReplays))
	set("hide_names_in_replays", b2s(c.HideNamesInReplays))
	set("ignore_deck_limits", b2s(c.IgnoreDeckLimits))
	set("no_check_updates", b2s(c.NoCheckUpdates))
	set("confirm_clear_deck", b2s(c.ConfirmClearDeck))
	set("mute_opponents", b2s(c.MuteOpponents))
	set("mute_spectators", b2s(c.MuteSpectators))
	set("quick_animations", b2s(c.QuickAnimations))
	set("no_animations", b2s(c.NoAnimations))
	set("keep_field_aspect", b2s(c.KeepFieldAspect))
	set("keep_card_aspect", b2s(c.KeepCardAspect))
	set("align_phase_right", b2s(c.AlignPhaseRight))
	set("hide_chain_buttons", b2s(c.HideChainButtons))
	set("auto_chain_order", b2s(c.AutoChainOrder))
	set("draw_dotted_lines", b2s(c.DrawDottedLines))
	set("auto_monster_place", b2s(c.AutoMonsterPlace))
	set("randomize_place", b2s(c.RandomizePlace))
	set("auto_st_place", b2s(c.AutoSTPlace))
	set("fake_delay", b2s(c.FakeDelay))
	set("auto_rps", b2s(c.AutoRPS))
	set("start_duel_chain_mode", c.StartDuelChainMode)
	set("auto_reset_chain_on", b2s(c.AutoResetChainOn))
	set("mouse_hold_chain", b2s(c.MouseHoldChain))
	set("auto_pick_blind_facedown", b2s(c.AutoPickBlindFacedown))
	set("auto_skip_single_target", b2s(c.AutoSkipSingleTarget))
	set("self_chain_blacklist", FormatPasscodeList(c.SelfChainBlacklist))
	set("cn_search_standard", NormalizeCNStandard(c.CNSearchStandard))
	set("show_cn_tools_in_english", b2s(c.ShowCNToolsInEnglish))
	set("obs_overlay_enabled", b2s(c.OBSOverlayEnabled))
	if c.OBSOverlayPort < 1024 || c.OBSOverlayPort > 65535 {
		c.OBSOverlayPort = 47321
	}
	set("obs_overlay_port", strconv.Itoa(c.OBSOverlayPort))
	set("streaming_mode", b2s(c.StreamingMode))
	set("suppress_heavy_fx", b2s(c.SuppressHeavyFX))
	set("distinct_extra_sleeve", b2s(c.DistinctExtraSleeve))
	set("boss_card_code", strconv.FormatUint(uint64(c.BossCardCode), 10))

	return writeFileAtomic(c.Path, []byte(strings.Join(c.rawLines, "\n")+"\n"), 0o644)
}

// ParsePasscodeList parses a comma-separated list of card passcodes into a deduplicated slice.
func ParsePasscodeList(raw string) []uint32 {
	seen := map[uint32]bool{}
	var out []uint32
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		if id, err := strconv.ParseUint(s, 10, 32); err == nil && id > 0 && !seen[uint32(id)] {
			seen[uint32(id)] = true
			out = append(out, uint32(id))
		}
	}
	return out
}

// FormatPasscodeList formats card passcodes as a comma-separated string for system.conf.
func FormatPasscodeList(codes []uint32) string {
	if len(codes) == 0 {
		return ""
	}
	parts := make([]string, 0, len(codes))
	for _, c := range codes {
		if c > 0 {
			parts = append(parts, strconv.FormatUint(uint64(c), 10))
		}
	}
	return strings.Join(parts, ",")
}

const (
	StreamingLocalAlias    = "Playmaker"
	StreamingOpponentAlias = "Challenger"
	ReplayPlayer1Alias     = "Player 1"
	ReplayPlayer2Alias     = "Player 2"
)

// DisplayPlayerName returns a lore-friendly generic alias when StreamingMode is enabled.
func DisplayPlayerName(realName string, isOpponent, streamingMode bool) string {
	return DisplayReplayPlayerName(realName, isOpponent, streamingMode, false)
}

// DisplayReplayPlayerName masks player names when StreamingMode is enabled or when
// HideNamesInReplays is enabled during replay viewing.
func DisplayReplayPlayerName(realName string, isOpponent, streamingMode, hideReplayNames bool) string {
	if streamingMode {
		if isOpponent {
			return StreamingOpponentAlias
		}
		return StreamingLocalAlias
	}
	if hideReplayNames {
		if isOpponent {
			return ReplayPlayer2Alias
		}
		return ReplayPlayer1Alias
	}
	return realName
}

func clampVol(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1.5 {
		return 1.5
	}
	return v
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
