package data

import (
	"fmt"
	"sort"
	"strings"
)

const (
	MatchFormatOCG    = "OCG"
	MatchFormatTCG    = "TCG"
	MatchFormatOCGTCG = "OCG/TCG"
	MatchFormatGOAT   = "GOAT"
	MatchFormatEdison = "Edison"

	MatchModeBo3 = "Match (Bo3)"
	MatchModeBo1 = "Single (Bo1)"

	MatchServerAny = "Any Server"
)

// MatchmakingFormats returns the selectable Quick Match formats.
func MatchmakingFormats() []string {
	return []string{MatchFormatOCG, MatchFormatTCG, MatchFormatOCGTCG, MatchFormatGOAT, MatchFormatEdison}
}

// MatchmakingModes returns the selectable Quick Match modes.
func MatchmakingModes() []string {
	return []string{MatchModeBo3, MatchModeBo1}
}

// MatchmakingPingCaps returns supported maximum ping caps in milliseconds (0 = Any).
func MatchmakingPingCaps() []int {
	return []int{0, 80, 150, 250}
}

// MatchmakingRequest holds the user's Quick Match preferences.
type MatchmakingRequest struct {
	Format     string // OCG, TCG, OCG/TCG, GOAT, Edison
	Mode       string // Match (Bo3) or Single (Bo1)
	ServerName string // MatchServerAny (or "") for automatic selection, or exact ServerConfig.Name
	MaxPingMs  int    // 0 = any ping; >0 enforces PingMs <= MaxPingMs
	AutoReady  bool   // automatically ready up and auto-start when host + opponent ready
}

// Normalized returns a copy of req with defaults filled in.
func (r MatchmakingRequest) Normalized() MatchmakingRequest {
	out := r
	if strings.TrimSpace(out.Format) == "" {
		out.Format = MatchFormatOCG
	}
	if strings.TrimSpace(out.Mode) == "" {
		out.Mode = MatchModeBo3
	}
	if strings.TrimSpace(out.ServerName) == "" {
		out.ServerName = MatchServerAny
	}
	if out.MaxPingMs < 0 {
		out.MaxPingMs = 0
	}
	return out
}

// IsBo3 reports whether the request asks for a Best-of-3 match.
func (r MatchmakingRequest) IsBo3() bool {
	return !strings.Contains(strings.ToLower(r.Mode), "single") && !strings.Contains(strings.ToLower(r.Mode), "bo1")
}

// MatchmakingServerSuitability returns a priority tier (lower is better) for pairing
// a server with the requested format.
func MatchmakingServerSuitability(srv ServerConfig, format string) int {
	profile := srv.RoomCodeProfile()
	switch format {
	case MatchFormatGOAT, MatchFormatEdison:
		if !srv.IsSrvPro() || profile == "evolution" {
			return 0
		}
		return 2
	case MatchFormatTCG:
		if !srv.IsSrvPro() || profile == "evolution" {
			return 0
		}
		if profile == "ygo233" {
			return 1
		}
		return 2
	case MatchFormatOCG, MatchFormatOCGTCG:
		// EDOPro servers support live room browsing + auto-host, and ygo233 supports
		// native random matchmaking ("M" / "S"), so both are first-class.
		if !srv.IsSrvPro() || profile == "ygo233" {
			return 0
		}
		return 1
	default:
		return 0
	}
}

// FilterMatchmakingServers returns eligible online servers within the requested
// server selection and ping range, sorted by format compatibility and lowest ping.
// errCode is one of "", "server_not_found", "server_offline", "server_over_ping",
// "no_online_servers", or "no_servers_in_ping".
func FilterMatchmakingServers(servers []ServerConfig, req MatchmakingRequest) ([]ServerConfig, string) {
	req = req.Normalized()

	if req.ServerName != MatchServerAny {
		for _, srv := range servers {
			if strings.EqualFold(srv.Name, req.ServerName) {
				if !srv.Online || srv.PingMs < 0 {
					return nil, "server_offline"
				}
				if req.MaxPingMs > 0 && srv.PingMs > req.MaxPingMs {
					return nil, "server_over_ping"
				}
				return []ServerConfig{srv}, ""
			}
		}
		return nil, "server_not_found"
	}

	anyOnline := false
	candidates := make([]ServerConfig, 0, len(servers))
	for _, srv := range servers {
		if !srv.Online || srv.PingMs < 0 {
			continue
		}
		anyOnline = true
		if req.MaxPingMs > 0 && srv.PingMs > req.MaxPingMs {
			continue
		}
		candidates = append(candidates, srv)
	}
	if !anyOnline {
		return nil, "no_online_servers"
	}
	if len(candidates) == 0 {
		return nil, "no_servers_in_ping"
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		si := MatchmakingServerSuitability(candidates[i], req.Format)
		sj := MatchmakingServerSuitability(candidates[j], req.Format)
		if si != sj {
			return si < sj
		}
		return candidates[i].PingMs < candidates[j].PingMs
	})
	return candidates, ""
}

// PickBestWaitingRoom selects the best open, unlocked, unstarted waiting room
// matching req from an EDOPro room list.
func PickBestWaitingRoom(rooms []RoomInfo, req MatchmakingRequest) (RoomInfo, bool) {
	req = req.Normalized()
	wantBo3 := req.IsBo3()

	bestIdx := -1
	bestScore := -100000

	for i, rm := range rooms {
		if rm.Started || rm.Locked || rm.IsPreset || rm.IsRelay {
			continue
		}
		if rm.Team1 > 1 || rm.Team2 > 1 {
			continue
		}
		if !roomMatchesMode(rm, wantBo3) {
			continue
		}
		fmtScore, ok := roomMatchesFormat(rm, req.Format)
		if !ok {
			continue
		}

		score := fmtScore
		if strings.Contains(strings.ToLower(rm.Notes), "[quickmatch]") {
			score += 50
		}
		if strings.TrimSpace(rm.Players) != "" {
			score += 20
		}
		if rm.IsCustom {
			score -= 30
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return RoomInfo{}, false
	}
	return rooms[bestIdx], true
}

func roomMatchesMode(rm RoomInfo, wantBo3 bool) bool {
	if rm.BestOf > 0 {
		if wantBo3 {
			return rm.BestOf >= 3
		}
		return rm.BestOf == 1
	}
	m := strings.ToLower(rm.Mode)
	isBo3 := strings.Contains(m, "best of 3") || strings.Contains(m, "bo3") || strings.Contains(m, "match")
	if wantBo3 {
		return isBo3
	}
	return !isBo3 && !strings.Contains(m, "2vs2") && !strings.Contains(m, "tag")
}

func roomMatchesFormat(rm RoomInfo, format string) (int, bool) {
	ruleLow := strings.ToLower(rm.Rule)
	blLow := strings.ToLower(rm.Banlist)
	allowedLow := strings.ToLower(rm.AllowedCards)

	isGoat := strings.Contains(ruleLow, "goat") || strings.Contains(blLow, "goat")
	isEdison := strings.Contains(ruleLow, "edison") || strings.Contains(blLow, "edison")
	isStandardMR5 := !isGoat && !isEdison && (ruleLow == "" || strings.Contains(ruleLow, "5") || strings.Contains(ruleLow, "2020"))

	switch format {
	case MatchFormatGOAT:
		if isGoat {
			return 40, true
		}
		return 0, false
	case MatchFormatEdison:
		if isEdison {
			return 40, true
		}
		return 0, false
	case MatchFormatOCG:
		if !isStandardMR5 {
			return 0, false
		}
		if rm.AllowedRule == 0 || allowedLow == "ocg" {
			return 40, true
		}
		if strings.Contains(blLow, "ocg") && !strings.Contains(blLow, "tcg") {
			return 30, true
		}
		return 0, false
	case MatchFormatTCG:
		if !isStandardMR5 {
			return 0, false
		}
		if rm.AllowedRule == 1 || allowedLow == "tcg" {
			return 40, true
		}
		if strings.Contains(blLow, "tcg") && !strings.Contains(blLow, "ocg") {
			return 30, true
		}
		return 0, false
	case MatchFormatOCGTCG:
		if !isStandardMR5 {
			return 0, false
		}
		if rm.AllowedRule == 2 || strings.Contains(allowedLow, "ocg/tcg") {
			return 40, true
		}
		if rm.AllowedRule == 0 || rm.AllowedRule == 1 {
			return 15, true
		}
		return 0, false
	default:
		if isStandardMR5 {
			return 20, true
		}
		return 0, false
	}
}

// PickBanlistForMatchFormat selects the latest matching banlist name & hash from db.
func PickBanlistForMatchFormat(db *CardDB, format string) (string, uint32) {
	if db == nil || len(db.BanlistNames) == 0 {
		return "", 0
	}
	wantTokens := func(name string) bool {
		low := strings.ToLower(name)
		switch format {
		case MatchFormatGOAT:
			return strings.Contains(low, "goat")
		case MatchFormatEdison:
			return strings.Contains(low, "edison")
		case MatchFormatTCG:
			return strings.Contains(low, "tcg") && !strings.Contains(low, "genesys") && !strings.Contains(low, "speed") && !strings.Contains(low, "rush")
		case MatchFormatOCG, MatchFormatOCGTCG:
			return strings.Contains(low, "ocg") && !strings.Contains(low, "rush") && !strings.Contains(low, "speed")
		default:
			return false
		}
	}
	for _, name := range db.BanlistNames {
		if wantTokens(name) {
			if bl := db.FindBanlist(name); bl != nil {
				return bl.Name, bl.Hash
			}
		}
	}
	// Fallback to first non-empty banlist
	for _, name := range db.BanlistNames {
		if bl := db.FindBanlist(name); bl != nil {
			return bl.Name, bl.Hash
		}
	}
	return "", 0
}

// BuildQuickMatchHostPreset creates a clean public EDOPro RoomPreset for auto-hosting
// when no open waiting room matches the Quick Match request.
func BuildQuickMatchHostPreset(req MatchmakingRequest, db *CardDB) RoomPreset {
	req = req.Normalized()
	blName, blHash := PickBanlistForMatchFormat(db, req.Format)

	allowed := "OCG/TCG"
	rule := "Master Rule 5"
	tcgSegoc := false
	switch req.Format {
	case MatchFormatOCG:
		allowed = "OCG"
	case MatchFormatTCG:
		allowed = "TCG"
		tcgSegoc = true
	case MatchFormatOCGTCG:
		allowed = "OCG/TCG"
	case MatchFormatGOAT:
		allowed = "TCG"
		rule = "Master Rule 1"
	case MatchFormatEdison:
		allowed = "TCG"
		rule = "Master Rule 1"
		tcgSegoc = true
	}

	bestOf := "3"
	mode := "Match (Bo3)"
	if !req.IsBo3() {
		bestOf = "1"
		mode = "Single (Bo1)"
	}

	flags, forb := HostMasterRuleFlags(rule)
	if req.Format == MatchFormatGOAT {
		flags |= duelOCGObsoleteIgnition | duel1stTurnDraw | duel1FaceUpField
	} else if req.Format == MatchFormatEdison {
		flags |= duel1stTurnDraw | duel1FaceUpField | DuelFlagTCGSegoc()
	} else if tcgSegoc {
		flags |= DuelFlagTCGSegoc()
	}

	return RoomPreset{
		Name:           "QuickMatch",
		Banlist:        blName,
		BanlistHash:    blHash,
		AllowedCards:   allowed,
		Mode:           mode,
		Rule:           rule,
		LP:             "8000",
		Hand:           "5",
		Draw:           "1",
		Time:           "180",
		Team1:          "1",
		Team2:          "1",
		BestOf:         bestOf,
		TCGSegoc:       tcgSegoc,
		MainMin:        "40",
		MainMax:        "60",
		ExtraMin:       "0",
		ExtraMax:       "15",
		SideMin:        "0",
		SideMax:        "15",
		Notes:          fmt.Sprintf("[QuickMatch] %s · %s", req.Format, mode),
		UseCustomFlags: req.Format == MatchFormatGOAT || req.Format == MatchFormatEdison || tcgSegoc,
		CustomFlags:    flags,
		ForbiddenTypes: forb,
	}
}

// BuildSrvProQueuePassword returns the native matchmaking / room-code password
// for a SrvPro-compatible server.
func BuildSrvProQueuePassword(srv ServerConfig, req MatchmakingRequest) string {
	req = req.Normalized()
	profile := srv.RoomCodeProfile()
	bo3 := req.IsBo3()

	switch profile {
	case "ygo233":
		// 233 supports native server-side random matchmaking queues via "M" (Bo3) and "S" (Bo1).
		if req.Format == MatchFormatTCG {
			if bo3 {
				return "TO,M#"
			}
			return "TO#"
		}
		if bo3 {
			return "M"
		}
		return "S"
	case "evolution":
		switch req.Format {
		case MatchFormatGOAT:
			return "GOAT#"
		case MatchFormatEdison:
			return "EDISON#"
		case MatchFormatOCG:
			if bo3 {
				return "OCG,M#"
			}
			return "OCG,S#"
		case MatchFormatTCG:
			if bo3 {
				return "TCG,M#"
			}
			return "TCG,S#"
		default:
			if bo3 {
				return "M#"
			}
			return "S#"
		}
	default: // koishi / generic srvpro
		if bo3 {
			return "M#"
		}
		return "S#"
	}
}
