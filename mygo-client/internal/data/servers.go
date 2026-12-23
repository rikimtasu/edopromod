package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ServerConfig mirrors entries in config/configs.json.
type ServerConfig struct {
	Name             string `json:"name"`
	Address          string `json:"address"`
	DuelPort         int    `json:"duelport"`
	RoomAddress      string `json:"roomaddress"`
	RoomListProtocol string `json:"roomlistprotocol"`
	RoomListPort     int    `json:"roomlistport"`
	Protocol         string `json:"protocol"`            // "srvpro" or "edopro"
	Transport        string `json:"transport,omitempty"` // "tcp" (default), "ws", or "wss"
	SrvProVersion    uint16 `json:"srvpro_version"`
	RoomListType     string `json:"roomlist_type"` // "preset_only", "http_srvpro", "mycard_watch", or ""
	PinnedTop        bool   `json:"pinned_top"`

	// Runtime status (populated by ProbeAll)
	PingMs int  `json:"-"`
	Online bool `json:"-"`
}

func (s ServerConfig) DisplayName() string {
	tag := "[EDOPRO]"
	if strings.EqualFold(s.Protocol, "srvpro") {
		if s.IsWebSocket() {
			tag = "[SRVPRO WS]"
		} else {
			tag = "[SRVPRO]"
		}
	}
	return tag + " " + s.Name
}

func (s ServerConfig) IsSrvPro() bool {
	return strings.EqualFold(s.Protocol, "srvpro")
}

// IsWebSocket reports whether this server uses ws:// or wss:// transport.
func (s ServerConfig) IsWebSocket() bool {
	t := strings.ToLower(strings.TrimSpace(s.Transport))
	if t == "ws" || t == "wss" {
		return true
	}
	a := strings.ToLower(strings.TrimSpace(s.Address))
	return strings.HasPrefix(a, "ws://") || strings.HasPrefix(a, "wss://")
}

// ConnectHost returns the host or ws(s):// URL to pass into duel.StartOnline.
func (s ServerConfig) ConnectHost() string {
	addr := strings.TrimSpace(s.Address)
	lower := strings.ToLower(addr)
	if strings.HasPrefix(lower, "ws://") || strings.HasPrefix(lower, "wss://") {
		return addr
	}
	t := strings.ToLower(strings.TrimSpace(s.Transport))
	if t == "ws" || t == "wss" {
		if s.DuelPort > 0 {
			return fmt.Sprintf("%s://%s:%d", t, addr, s.DuelPort)
		}
		return fmt.Sprintf("%s://%s", t, addr)
	}
	return addr
}

// ProbeAddress returns a host:port string suitable for TCP latency probing.
func (s ServerConfig) ProbeAddress() string {
	addr := strings.TrimSpace(s.Address)
	lower := strings.ToLower(addr)
	if strings.HasPrefix(lower, "ws://") || strings.HasPrefix(lower, "wss://") {
		if u, err := url.Parse(addr); err == nil && u.Host != "" {
			if _, _, splitErr := net.SplitHostPort(u.Host); splitErr == nil {
				return u.Host
			}
			port := s.DuelPort
			if port <= 0 {
				if strings.HasPrefix(lower, "wss://") {
					port = 443
				} else {
					port = 80
				}
			}
			return net.JoinHostPort(u.Host, fmt.Sprintf("%d", port))
		}
	}
	return net.JoinHostPort(addr, fmt.Sprintf("%d", s.DuelPort))
}

// RoomInfo represents a live lobby room or SrvPro quick-join room.
type RoomInfo struct {
	ID           string
	NumericID    uint32
	Name         string
	Pass         string
	AllowedCards string
	AllowedRule  int // raw EDOPro rule index (0=OCG, 1=TCG, 2=OCG/TCG, 3=Prerelease, 4=Anything goes)
	Mode         string
	Team1        int
	Team2        int
	BestOf       int
	IsRelay      bool
	Rule         string
	Banlist      string
	BanlistHash  uint32
	Players      string
	Notes        string
	Status       string // "Open", "Started", "Quick-Join"
	Locked       bool
	Started      bool
	IsCustom     bool // non-standard MR5 / LP / deck sizes / no_check / no_shuffle (matches vanilla room coloring)
	IsPreset     bool
}

// Vanilla EDOPro duel flag & forbidden type bitmasks (matching gframe/ocgapi_constants.h).
const (
	duelUseTrapsInNewChain     uint64 = 0x04
	duel6StepBattleStep        uint64 = 0x08
	duelPseudoShuffle          uint64 = 0x10
	duelTriggerPrivateKnow     uint64 = 0x20
	duelRelay                  uint64 = 0x80
	duelOCGObsoleteIgnition    uint64 = 0x100
	duel1stTurnDraw            uint64 = 0x200
	duel1FaceUpField           uint64 = 0x400
	duelPZone                  uint64 = 0x800
	duelSeparatePZone          uint64 = 0x1000
	duelEMZone                 uint64 = 0x2000
	duelFSXMMZone              uint64 = 0x4000
	duelTrapMonstersNotUseZone uint64 = 0x8000
	duelReturnToDeckTriggers   uint64 = 0x10000
	duelTriggerOnlyInLoc       uint64 = 0x20000
	duelSpSummonOnceOldNegate  uint64 = 0x40000
	duelCannotSummonOathOld    uint64 = 0x80000
	duelNoStandbyPhase         uint64 = 0x100000
	duelNoMainPhase2           uint64 = 0x200000
	duel3ColumnsField          uint64 = 0x400000
	duelDrawUntil5             uint64 = 0x800000
	duelNoHandLimit            uint64 = 0x1000000
	duelUnlimitedSummons       uint64 = 0x2000000
	duelInvertedQuickPriority  uint64 = 0x4000000
	duelEquipNotSentMissingTgt uint64 = 0x8000000
	duel0ATKDestroyed          uint64 = 0x10000000
	duelStoreAttackReplays     uint64 = 0x20000000
	duelSingleChainDamageSub   uint64 = 0x40000000
	duelCanReposNonSumPlayer   uint64 = 0x80000000
	duelTCGSegocNonPublic      uint64 = 0x100000000
	duelTCGSegocFirstTrigger   uint64 = 0x200000000
	duelTCGFastEffectIgnition  uint64 = 0x400000000
	duelExtraDeckRitual        uint64 = 0x800000000
	duelNormalSummonFaceUpDef  uint64 = 0x1000000000

	duelModeSpeed = duel3ColumnsField | duelNoMainPhase2 | duelTrapMonstersNotUseZone | duelTriggerOnlyInLoc
	duelModeRush  = duel3ColumnsField | duelNoMainPhase2 | duelNoStandbyPhase | duel1stTurnDraw |
		duelInvertedQuickPriority | duelDrawUntil5 | duelNoHandLimit | duelUnlimitedSummons |
		duelTrapMonstersNotUseZone | duelTriggerOnlyInLoc | duelExtraDeckRitual
	duelModeMR1  = duelOCGObsoleteIgnition | duel1stTurnDraw | duel1FaceUpField | duelSpSummonOnceOldNegate | duelReturnToDeckTriggers | duelCannotSummonOathOld
	duelModeGOAT = duelModeMR1 | duelTCGFastEffectIgnition | duelUseTrapsInNewChain | duel6StepBattleStep |
		duelTriggerPrivateKnow | duelEquipNotSentMissingTgt | duel0ATKDestroyed | duelStoreAttackReplays |
		duelSingleChainDamageSub | duelCanReposNonSumPlayer | duelTCGSegocNonPublic | duelTCGSegocFirstTrigger
	duelModeMR2 = duel1stTurnDraw | duel1FaceUpField | duelSpSummonOnceOldNegate | duelReturnToDeckTriggers | duelCannotSummonOathOld
	duelModeMR3 = duelPZone | duelSeparatePZone | duelSpSummonOnceOldNegate | duelReturnToDeckTriggers | duelCannotSummonOathOld
	duelModeMR4 = duelPZone | duelEMZone | duelSpSummonOnceOldNegate | duelReturnToDeckTriggers | duelCannotSummonOathOld
	duelModeMR5 = duelPZone | duelEMZone | duelFSXMMZone | duelTrapMonstersNotUseZone | duelTriggerOnlyInLoc

	duelModeMR1Forb uint32 = TypeXyz | TypePendulum | TypeLink
	duelModeMR2Forb uint32 = TypePendulum | TypeLink
	duelModeMR3Forb uint32 = TypeLink
	duelModeMR4Forb uint32 = 0
	duelModeMR5Forb uint32 = 0
)

// FormatEDOProRule decodes an EDOPro room's (duel_flag, forbidden_types) into the exact vanilla EDOPro Rule column string
// (MR 1..5, TCG MR 1..5, GOAT, Rush, Speed, Custom) and returns the numeric master rule (1..5, or 6 for non-MR).
func FormatEDOProRule(duelFlag uint64, forbidden uint32) (string, int) {
	if duelFlag == 0 {
		return "MR 5", 5
	}
	clean := duelFlag &^ (duelRelay | duelTCGSegocNonPublic | duelPseudoShuffle)
	rule := 6
	switch clean {
	case duelModeMR1:
		if forbidden == duelModeMR1Forb {
			rule = 1
		}
	case duelModeMR2:
		if forbidden == duelModeMR2Forb {
			rule = 2
		}
	case duelModeMR3:
		if forbidden == duelModeMR3Forb {
			rule = 3
		}
	case duelModeMR4:
		if forbidden == duelModeMR4Forb {
			rule = 4
		}
	case duelModeMR5:
		if forbidden == duelModeMR5Forb {
			rule = 5
		}
	}
	if rule == 6 {
		noRelay := duelFlag &^ (duelRelay | duelPseudoShuffle)
		switch noRelay {
		case duelModeGOAT:
			return "GOAT", 6
		case duelModeRush:
			return "Rush", 6
		case duelModeSpeed:
			return "Speed", 6
		default:
			return "Custom", 6
		}
	}
	prefix := ""
	if duelFlag&duelTCGSegocNonPublic != 0 {
		prefix = "TCG "
	}
	return fmt.Sprintf("%sMR %d", prefix, rule), rule
}

// FormatAllowedCards maps EDOPro's room.rule integer to vanilla strings.conf !system (1900 + rule).
func FormatAllowedCards(rule int) string {
	switch rule {
	case 0:
		return "OCG"
	case 1:
		return "TCG"
	case 2, 5:
		return "OCG/TCG"
	case 3:
		return "Prerelease"
	case 4:
		return "Anything goes"
	case 10:
		return "Speed"
	case 11:
		return "Rush"
	case 12:
		return "Legend"
	default:
		return "OCG/TCG"
	}
}

// AllowedCardsOptions returns the vanilla EDOPro Allowed Cards options for room creation.
func AllowedCardsOptions() []string {
	return []string{"OCG/TCG", "OCG", "TCG", "Prerelease", "Anything goes", "Speed", "Rush", "Legend"}
}

// AllowedCardsToRule converts a human-readable Allowed Cards label to EDOPro's HostInfo.rule byte.
func AllowedCardsToRule(allowed string) uint8 {
	switch strings.TrimSpace(allowed) {
	case "OCG":
		return 0
	case "TCG":
		return 1
	case "Prerelease":
		return 3
	case "Anything goes":
		return 4
	case "Speed":
		return 10
	case "Rush":
		return 11
	case "Legend":
		return 12
	default:
		return 5 // OCG/TCG
	}
}

// MasterRuleOptions returns all selectable Master Rule & alternate format presets for room creation.
func MasterRuleOptions() []string {
	return []string{"MR5", "TCG MR5", "MR4", "MR3", "MR2", "MR1", "Edison", "GOAT", "Speed", "Rush", "Custom"}
}

// CustomDuelRule describes a single EDOPro Custom Rule bitmask checkbox.
type CustomDuelRule struct {
	Mask  uint64
	Label string
}

// CustomDuelRules returns all 32 EDOPro custom game rule checkboxes in vanilla order.
func CustomDuelRules() []CustomDuelRule {
	return []CustomDuelRule{
		{duelOCGObsoleteIgnition, "OCG Ignition Priority"},
		{duel1stTurnDraw, "First turn draw"},
		{duel1FaceUpField, "1 Field Spell"},
		{duelPZone, "Pendulum Zones"},
		{duelSeparatePZone, "Separate Pendulum Zones"},
		{duelEMZone, "Extra Monster Zones"},
		{duelFSXMMZone, "Fusion Synchro Xyz summonable anywhere"},
		{duelTrapMonstersNotUseZone, "Trap Monsters don't occupy Spell/Trap Zone"},
		{duelReturnToDeckTriggers, "Effects activate face-down in the Main and Extra Decks"},
		{duelTriggerOnlyInLoc, "Trigger Effects only activate in the correct location"},
		{duelSpSummonOnceOldNegate, "Negated summons count for OPT restrictions"},
		{duelCannotSummonOathOld, "Negated summons count for activation restrictions"},
		{duelNoStandbyPhase, "No Standby Phase"},
		{duelNoMainPhase2, "No Main Phase 2"},
		{duel3ColumnsField, "Three-column field"},
		{duelDrawUntil5, "Normal draw until 5 in hand"},
		{duelNoHandLimit, "Unlimited hand size"},
		{duelUnlimitedSummons, "Unlimited Normal Summons"},
		{duelInvertedQuickPriority, "Inverted Quick Priority"},
		{duelUseTrapsInNewChain, "Traps must wait resolving"},
		{duel6StepBattleStep, "6 substeps Battle Step"},
		{duelTriggerPrivateKnow, "Trigger even if private knowledge"},
		{duelEquipNotSentMissingTgt, "To-be equip cards not destroyed on target miss"},
		{duel0ATKDestroyed, "0 ATK vs 0 ATK destroys both monsters"},
		{duelStoreAttackReplays, "Store attack replays"},
		{duelSingleChainDamageSub, "Only 1 Chain in damage substep"},
		{duelCanReposNonSumPlayer, "Can change position if summoned by your opponent"},
		{duelTCGSegocNonPublic, "TCG SEGOC"},
		{duelTCGSegocFirstTrigger, "SEGOC: First triggered effect first in chain"},
		{duelTCGFastEffectIgnition, "GOAT Ignition Priority"},
		{duelExtraDeckRitual, "Rituals placed in the Extra Deck"},
		{duelNormalSummonFaceUpDef, "Normal Summon in face-up Defense position"},
	}
}

// CardTypeFilter describes a single EDOPro Card Type filter checkbox.
type CardTypeFilter struct {
	Mask  uint32
	Label string
}

// CardTypeFilters returns all 5 EDOPro forbidden Extra Deck card type filters.
func CardTypeFilters() []CardTypeFilter {
	return []CardTypeFilter{
		{TypeFusion, "No Fusion"},
		{TypeSynchro, "No Synchro"},
		{TypeXyz, "No Xyz"},
		{TypePendulum, "No Pendulum"},
		{TypeLink, "No Link"},
	}
}

// ExtraRuleOption describes an EDOPro HostInfo extra_rules bitmask toggle.
type ExtraRuleOption struct {
	Mask  uint16
	Label string
}

// ExtraRuleOptions returns EDOPro Extra Rules toggles.
func ExtraRuleOptions() []ExtraRuleOption {
	return []ExtraRuleOption{
		{0x0001, "Sealed Duel"},
		{0x0002, "Booster Draft"},
		{0x0004, "Concentration Duel"},
		{0x0008, "Dimension Duel"},
		{0x0010, "Turbo Duel (Speed World)"},
		{0x0020, "Command Duel"},
		{0x0040, "Skill Cards"},
		{0x0080, "Deck Master"},
		{0x0100, "Action Duel"},
	}
}

// HostMasterRuleFlags maps a Host Room Master Rule / format selection to (duelFlags, forbiddenTypes).
func HostMasterRuleFlags(rule string) (uint64, uint32) {
	const (
		compatMR5 uint64 = 0x2E800
		compatMR4 uint64 = 0x26800
		compatMR3 uint64 = 0x20800
	)
	switch strings.TrimSpace(rule) {
	case "TCG MR5":
		return compatMR5 | duelTCGSegocNonPublic, 0
	case "MR4":
		return compatMR4, 0
	case "MR3":
		return compatMR3, duelModeMR3Forb
	case "MR2":
		return duelModeMR2, duelModeMR2Forb
	case "MR1":
		return duelModeMR1, duelModeMR1Forb
	case "Edison":
		return duelModeMR1 | duelTCGSegocNonPublic, duelModeMR1Forb
	case "GOAT":
		return duelModeGOAT, duelModeMR1Forb
	case "Speed":
		return duelModeSpeed, 0
	case "Rush":
		return duelModeRush, 0
	default:
		return compatMR5, 0
	}
}

// DuelFlagRelay returns the EDOPro DUEL_RELAY bitmask.
func DuelFlagRelay() uint64 { return duelRelay }

// DuelFlagTCGSegoc returns the EDOPro DUEL_TCG_SEGOC_NONPUBLIC bitmask.
func DuelFlagTCGSegoc() uint64 { return duelTCGSegocNonPublic }

type configsFile struct {
	Servers []ServerConfig `json:"servers"`
}

// LoadServers parses config/configs.json and sorts pinned_top servers first.
func LoadServers(root string) []ServerConfig {
	p := filepath.Join(root, "config", "configs.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return defaultServers()
	}
	var cf configsFile
	if err := json.Unmarshal(raw, &cf); err != nil || len(cf.Servers) == 0 {
		return defaultServers()
	}
	sort.SliceStable(cf.Servers, func(i, j int) bool {
		if cf.Servers[i].PinnedTop != cf.Servers[j].PinnedTop {
			return cf.Servers[i].PinnedTop
		}
		return false
	})
	return cf.Servers
}

func defaultServers() []ServerConfig {
	return []ServerConfig{
		{
			Name:             "MyCard / SrvPro OCG (Casual)",
			Address:          "s1.ygo233.com",
			DuelPort:         233,
			RoomAddress:      "s1.ygo233.com",
			RoomListProtocol: "http",
			RoomListPort:     23333,
			Protocol:         "srvpro",
			RoomListType:     "preset_only",
			PinnedTop:        true,
		},
		{
			Name:         "KoishiPro OCG / AI (7210)",
			Address:      "koishi.momobako.com",
			DuelPort:     7210,
			Protocol:     "srvpro",
			RoomListType: "preset_only",
			PinnedTop:    true,
		},
		{
			Name:         "KoishiPro Neos WS (7211)",
			Address:      "koishi.momobako.com",
			DuelPort:     7211,
			Protocol:     "srvpro",
			Transport:    "wss",
			RoomListType: "preset_only",
			PinnedTop:    true,
		},
		{
			Name:             "EU Central (Casual)",
			Address:          "eu.projectignis.org",
			DuelPort:         7912,
			RoomAddress:      "eu.projectignis.org",
			RoomListProtocol: "http",
			RoomListPort:     7923,
			Protocol:         "edopro",
		},
	}
}

// ProbeServers concurrently checks TCP latency to all servers with a 2.5s timeout.
func ProbeServers(ctx context.Context, servers []ServerConfig) []ServerConfig {
	out := make([]ServerConfig, len(servers))
	copy(out, servers)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			addr := out[idx].ProbeAddress()
			start := time.Now()
			d := net.Dialer{Timeout: 2500 * time.Millisecond}
			conn, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				out[idx].Online = false
				out[idx].PingMs = -1
				return
			}
			conn.Close()
			out[idx].Online = true
			out[idx].PingMs = int(time.Since(start).Milliseconds())
		}(i)
	}
	wg.Wait()
	return out
}

// SrvProPresets returns standard MyCard / SrvPro quick-join room presets.
func SrvProPresets() []RoomInfo {
	return []RoomInfo{
		{
			ID:           "M#",
			Name:         "M#",
			Pass:         "M#",
			AllowedCards: "OCG/TCG",
			AllowedRule:  2,
			Mode:         "[1vs1] (best of 3)",
			Team1:        1,
			Team2:        1,
			BestOf:       3,
			Rule:         "MR 5",
			Banlist:      "OCG Latest",
			Players:      "M#",
			Notes:        "SrvPro Match (Best of 3, MR 5, 8000 LP)",
			Status:       "Open",
			IsPreset:     true,
		},
		{
			ID:           "S#",
			Name:         "S#",
			Pass:         "S#",
			AllowedCards: "OCG/TCG",
			AllowedRule:  2,
			Mode:         "[1vs1]",
			Team1:        1,
			Team2:        1,
			BestOf:       1,
			Rule:         "MR 5",
			Banlist:      "OCG Latest",
			Players:      "S#",
			Notes:        "SrvPro Single Duel (MR 5, 8000 LP)",
			Status:       "Open",
			IsPreset:     true,
		},
		{
			ID:           "T#",
			Name:         "T#",
			Pass:         "T#",
			AllowedCards: "OCG/TCG",
			AllowedRule:  2,
			Mode:         "[2vs2]",
			Team1:        2,
			Team2:        2,
			BestOf:       1,
			Rule:         "MR 5",
			Banlist:      "OCG Latest",
			Players:      "T#",
			Notes:        "SrvPro 2v2 Tag Duel (MR 5)",
			Status:       "Open",
			IsPreset:     true,
		},
		{
			ID:           "AI#",
			Name:         "AI#",
			Pass:         "AI#",
			AllowedCards: "OCG/TCG",
			AllowedRule:  2,
			Mode:         "[1vs1]",
			Team1:        1,
			Team2:        1,
			BestOf:       1,
			Rule:         "MR 5",
			Banlist:      "OCG Latest",
			Players:      "AI#",
			Notes:        "SrvPro Server AI Duel",
			Status:       "Open",
			IsPreset:     true,
		},
	}
}

type edoproRoomJSON struct {
	RoomID      json.RawMessage `json:"roomid"`
	RoomName    string          `json:"roomname"`
	RoomNotes   string          `json:"roomnotes"`
	RoomMode    int             `json:"roommode"`
	NeedPass    bool            `json:"needpass"`
	Team1       int             `json:"team1"`
	Team2       int             `json:"team2"`
	BestOf      int             `json:"best_of"`
	DuelFlag    uint64          `json:"duel_flag"`
	Forbidden   uint32          `json:"forbidden_types"`
	ExtraRules  int             `json:"extra_rules"`
	BanlistHash uint32          `json:"banlist_hash"`
	BanlistName string          `json:"banlist_name"`
	Rule        int             `json:"rule"`
	StartLP     int             `json:"start_lp"`
	StartHand   int             `json:"start_hand"`
	DrawCount   int             `json:"draw_count"`
	NoCheck     bool            `json:"no_check"`
	NoShuffle   bool            `json:"no_shuffle"`
	MainMin     int             `json:"main_min"`
	MainMax     int             `json:"main_max"`
	ExtraMin    int             `json:"extra_min"`
	ExtraMax    int             `json:"extra_max"`
	SideMin     int             `json:"side_min"`
	SideMax     int             `json:"side_max"`
	IsStarted   string          `json:"istart"`
	Users       []struct {
		Name string `json:"name"`
		Pos  int    `json:"pos"`
	} `json:"users"`
}

type edoproRoomListResp struct {
	Rooms []edoproRoomJSON `json:"rooms"`
}

type mycardWatchRoomJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Users []struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Position int    `json:"position"`
	} `json:"users"`
	Options struct {
		Mode    int `json:"mode"`
		Rule    int `json:"rule"`
		StartLP int `json:"start_lp"`
	} `json:"options"`
}

// ParseMyCardWatchJSON parses a MyCard live-watch room list (either a raw JSON array or
// a {"rooms":[...]} envelope) into RoomInfo rows suitable for spectating.
func ParseMyCardWatchJSON(raw []byte) ([]RoomInfo, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, nil
	}
	var items []mycardWatchRoomJSON
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, err
		}
	} else {
		var env struct {
			Rooms []mycardWatchRoomJSON `json:"rooms"`
			Data  []mycardWatchRoomJSON `json:"data"`
		}
		if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
			return nil, err
		}
		items = env.Rooms
		if len(items) == 0 {
			items = env.Data
		}
	}
	out := make([]RoomInfo, 0, len(items))
	for _, it := range items {
		id := strings.TrimSpace(it.ID)
		title := strings.TrimSpace(it.Title)
		if title == "" {
			title = id
		}
		if title == "" {
			continue
		}
		var names []string
		for _, u := range it.Users {
			nm := strings.TrimSpace(u.Username)
			if nm == "" {
				nm = strings.TrimSpace(u.Name)
			}
			if nm != "" {
				names = append(names, nm)
			}
		}
		mode := "[1vs1]"
		bestOf := 1
		switch it.Options.Mode {
		case 1:
			mode = "[1vs1] (best of 3)"
			bestOf = 3
		case 2:
			mode = "[2vs2]"
		}
		rule := "MR 5"
		if it.Options.Rule >= 1 && it.Options.Rule <= 5 {
			rule = fmt.Sprintf("MR %d", it.Options.Rule)
		}
		notes := "MyCard Live Duel (Watch)"
		if it.Options.StartLP > 0 && it.Options.StartLP != 8000 {
			notes = fmt.Sprintf("MyCard Live Duel (%d LP)", it.Options.StartLP)
		}
		out = append(out, RoomInfo{
			ID:           id,
			Name:         title,
			Pass:         id,
			AllowedCards: "OCG/TCG",
			AllowedRule:  2,
			Mode:         mode,
			Team1:        1,
			Team2:        1,
			BestOf:       bestOf,
			Rule:         rule,
			Players:      strings.Join(names, " vs "),
			Notes:        notes,
			Status:       "Started (Watch)",
			Started:      true,
		})
	}
	return out, nil
}

// FetchRooms queries live EDOPro JSON rooms, MyCard watch rooms, or returns SrvPro quick-join presets.
func FetchRooms(ctx context.Context, srv ServerConfig, db *CardDB) ([]RoomInfo, string, error) {
	if srv.IsSrvPro() && strings.EqualFold(srv.RoomListType, "preset_only") {
		label := "SrvPro Quick-Join Rooms (TCP Verified)"
		if srv.IsWebSocket() {
			label = "SrvPro Quick-Join Rooms (WebSocket)"
		}
		return SrvProPresets(), label, nil
	}
	if strings.EqualFold(srv.RoomListType, "mycard_watch") {
		proto := srv.RoomListProtocol
		if proto == "" {
			proto = "https"
		}
		host := srv.RoomAddress
		if host == "" {
			host = srv.Address
		}
		endpoint := fmt.Sprintf("%s://%s/rooms", proto, host)
		if srv.RoomListPort > 0 && !((proto == "https" && srv.RoomListPort == 443) || (proto == "http" && srv.RoomListPort == 80)) {
			endpoint = fmt.Sprintf("%s://%s:%d/rooms", proto, host, srv.RoomListPort)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err == nil {
			req.Header.Set("User-Agent", "EDOProMod-MyGo/1.0")
			client := &http.Client{Timeout: 5 * time.Second}
			if resp, rerr := client.Do(req); rerr == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					if body, berr := io.ReadAll(io.LimitReader(resp.Body, 4<<20)); berr == nil {
						if watchRooms, perr := ParseMyCardWatchJSON(body); perr == nil && len(watchRooms) > 0 {
							return watchRooms, fmt.Sprintf("MyCard Watch List (%d live duels)", len(watchRooms)), nil
						}
					}
				}
			}
		}
		return SrvProPresets(), "MyCard Watch List unreachable (SrvPro Quick-Join fallback)", nil
	}

	proto := srv.RoomListProtocol
	if proto == "" {
		proto = "http"
	}
	host := srv.RoomAddress
	if host == "" {
		host = srv.Address
	}
	port := srv.RoomListPort
	if port == 0 {
		port = srv.DuelPort
	}
	url := fmt.Sprintf("%s://%s:%d/api/getrooms", proto, host, port)
	if (proto == "https" && port == 443) || (proto == "http" && port == 80) {
		url = fmt.Sprintf("%s://%s/api/getrooms", proto, host)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		if srv.IsSrvPro() {
			return SrvProPresets(), "SrvPro Quick-Join Fallback", nil
		}
		return nil, "", err
	}
	req.Header.Set("User-Agent", "EDOProMod-MyGo/1.0")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if srv.IsSrvPro() {
			return SrvProPresets(), "SrvPro Quick-Join Fallback (HTTP unreachable)", nil
		}
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		if srv.IsSrvPro() {
			return SrvProPresets(), fmt.Sprintf("SrvPro Quick-Join Fallback (HTTP %d)", resp.StatusCode), nil
		}
		return nil, "", fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", err
	}

	var parsed edoproRoomListResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		if srv.IsSrvPro() {
			return SrvProPresets(), "SrvPro Quick-Join Fallback", nil
		}
		return nil, "", err
	}

	rooms := ParseEDOProRoomsJSON(parsed.Rooms, db)

	if len(rooms) == 0 && srv.IsSrvPro() {
		return SrvProPresets(), "SrvPro Quick-Join Rooms", nil
	}
	return rooms, fmt.Sprintf("%d live rooms", len(rooms)), nil
}

// ParseEDOProRoomsJSON converts raw EDOPro /api/getrooms entries into display-ready RoomInfo rows
// matching vanilla gframe/server_lobby.cpp (rule, banlist hash lookup, relay flag, custom-room detection).
func ParseEDOProRoomsJSON(rawRooms []edoproRoomJSON, db *CardDB) []RoomInfo {
	rooms := make([]RoomInfo, 0, len(rawRooms))
	for _, r := range rawRooms {
		idStr := strings.Trim(string(r.RoomID), `"`)
		var numID uint32
		if n, err := fmt.Sscanf(idStr, "%d", &numID); err != nil || n != 1 {
			numID = 0
		}
		var players []string
		for _, u := range r.Users {
			if strings.TrimSpace(u.Name) != "" {
				players = append(players, u.Name)
			}
		}
		t1, t2 := r.Team1, r.Team2
		if t1 == 0 {
			t1 = 1
		}
		if t2 == 0 {
			t2 = 1
		}
		isRelay := (r.DuelFlag & duelRelay) != 0
		mode := fmt.Sprintf("[%dvs%d]", t1, t2)
		if r.BestOf > 1 {
			mode += fmt.Sprintf(" (best of %d)", r.BestOf)
		}
		if isRelay {
			mode += " (Relay)"
		}
		started := strings.EqualFold(r.IsStarted, "start") || strings.EqualFold(r.IsStarted, "true")
		status := "Open"
		if started {
			status = "Started"
		}
		ban := strings.TrimSpace(r.BanlistName)
		if ban == "" {
			if db != nil {
				ban = db.BanlistNameByHash(r.BanlistHash)
			} else if r.BanlistHash == 0 {
				ban = "N/A"
			} else {
				ban = "???"
			}
		}
		ruleStr, ruleNum := FormatEDOProRule(r.DuelFlag, r.Forbidden)
		allowed := FormatAllowedCards(r.Rule)

		// Vanilla EDOPro custom-room check (server_lobby.cpp:145)
		noShuffle := r.NoShuffle || (r.DuelFlag&duelPseudoShuffle) != 0
		normalSizes := (r.MainMin == 0 || r.MainMin == 40) &&
			(r.MainMax == 0 || r.MainMax == 60) &&
			r.ExtraMin == 0 &&
			(r.ExtraMax == 0 || r.ExtraMax == 15) &&
			r.SideMin == 0 &&
			(r.SideMax == 0 || r.SideMax == 15)
		normalLP := r.StartLP == 0 || r.StartLP == 8000
		normalHand := r.StartHand == 0 || r.StartHand == 5
		normalDraw := r.DrawCount == 0 || r.DrawCount == 1
		isNormal := ruleNum == 5 && !r.NoCheck && normalSizes && !noShuffle && normalLP && normalHand && normalDraw

		rooms = append(rooms, RoomInfo{
			ID:           idStr,
			NumericID:    numID,
			Name:         r.RoomName,
			Pass:         idStr,
			AllowedCards: allowed,
			AllowedRule:  r.Rule,
			Mode:         mode,
			Team1:        t1,
			Team2:        t2,
			BestOf:       r.BestOf,
			IsRelay:      isRelay,
			Rule:         ruleStr,
			Banlist:      ban,
			BanlistHash:  r.BanlistHash,
			Players:      strings.Join(players, ", "),
			Notes:        r.RoomNotes,
			Status:       status,
			Locked:       r.NeedPass,
			Started:      started,
			IsCustom:     !isNormal,
		})
	}

	// Open rooms first, then Started rooms (matching vanilla server_lobby.cpp:159-162)
	sort.SliceStable(rooms, func(i, j int) bool {
		if rooms[i].Started != rooms[j].Started {
			return !rooms[i].Started
		}
		return false
	})
	return rooms
}

// ResolveRoomBanlists re-resolves Banlist names against a freshly loaded CardDB (e.g., if rooms arrived before CardDB finished loading).
func ResolveRoomBanlists(rooms []RoomInfo, db *CardDB) []RoomInfo {
	if db == nil || len(rooms) == 0 {
		return rooms
	}
	out := make([]RoomInfo, len(rooms))
	copy(out, rooms)
	for i := range out {
		if out[i].IsPreset {
			continue
		}
		if out[i].Banlist == "" || out[i].Banlist == "???" || out[i].Banlist == "Standard" {
			out[i].Banlist = db.BanlistNameByHash(out[i].BanlistHash)
		}
	}
	return out
}
