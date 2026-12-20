package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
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
	Protocol         string `json:"protocol"`      // "srvpro" or "edopro"
	RoomListType     string `json:"roomlist_type"` // "preset_only", "http_srvpro", or ""
	PinnedTop        bool   `json:"pinned_top"`

	// Runtime status (populated by ProbeAll)
	PingMs int  `json:"-"`
	Online bool `json:"-"`
}

func (s ServerConfig) DisplayName() string {
	tag := "[EDOPRO]"
	if strings.EqualFold(s.Protocol, "srvpro") {
		tag = "[SRVPRO]"
	}
	return tag + " " + s.Name
}

func (s ServerConfig) IsSrvPro() bool {
	return strings.EqualFold(s.Protocol, "srvpro")
}

// RoomInfo represents a live lobby room or SrvPro quick-join room.
type RoomInfo struct {
	ID           string
	Name         string
	Pass         string
	AllowedCards string
	Mode         string
	Rule         string
	Banlist      string
	Players      string
	Notes        string
	Status       string // "Open", "Started", "Quick-Join"
	Locked       bool
	Started      bool
	IsPreset     bool
}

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
			addr := net.JoinHostPort(out[idx].Address, fmt.Sprintf("%d", out[idx].DuelPort))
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
			Mode:         "Match (Bo3)",
			Rule:         "MR5",
			Banlist:      "OCG Latest",
			Players:      "Auto Matchmaking",
			Notes:        "SrvPro Ranked / Match queue (M#)",
			Status:       "Quick-Join",
			IsPreset:     true,
		},
		{
			ID:           "S#",
			Name:         "S#",
			Pass:         "S#",
			AllowedCards: "OCG/TCG",
			Mode:         "Single (Bo1)",
			Rule:         "MR5",
			Banlist:      "OCG Latest",
			Players:      "Auto Matchmaking",
			Notes:        "SrvPro Casual Single queue (S#)",
			Status:       "Quick-Join",
			IsPreset:     true,
		},
		{
			ID:           "T#",
			Name:         "T#",
			Pass:         "T#",
			AllowedCards: "OCG/TCG",
			Mode:         "Tag (2v2)",
			Rule:         "MR5",
			Banlist:      "OCG Latest",
			Players:      "Auto Matchmaking",
			Notes:        "SrvPro Tag Duel queue (T#)",
			Status:       "Quick-Join",
			IsPreset:     true,
		},
		{
			ID:           "AI#",
			Name:         "AI#",
			Pass:         "AI#",
			AllowedCards: "OCG/TCG",
			Mode:         "Single vs Server AI",
			Rule:         "MR5",
			Banlist:      "OCG Latest",
			Players:      "SrvPro WindBot",
			Notes:        "Instant AI practice duel on server (AI#)",
			Status:       "Quick-Join",
			IsPreset:     true,
		},
	}
}

type edoproRoomJSON struct {
	RoomID       json.RawMessage `json:"roomid"`
	RoomName     string          `json:"roomname"`
	RoomNotes    string          `json:"roomnotes"`
	RoomMode     int             `json:"roommode"`
	NeedPass     bool            `json:"needpass"`
	Team1        int             `json:"team1"`
	Team2        int             `json:"team2"`
	BestOf       int             `json:"best_of"`
	DuelFlag     uint64          `json:"duel_flag"`
	Forbidden    int             `json:"forbidden_types"`
	BanlistHash  uint32          `json:"banlist_hash"`
	BanlistName  string          `json:"banlist_name"`
	Rule         int             `json:"rule"`
	StartLP      int             `json:"start_lp"`
	IsStarted    string          `json:"istart"`
	Users        []struct {
		Name string `json:"name"`
		Pos  int    `json:"pos"`
	} `json:"users"`
}

type edoproRoomListResp struct {
	Rooms []edoproRoomJSON `json:"rooms"`
}

// FetchRooms queries live EDOPro JSON rooms or returns SrvPro quick-join rooms (with automatic 403 fallback).
func FetchRooms(ctx context.Context, srv ServerConfig) ([]RoomInfo, string, error) {
	if srv.IsSrvPro() && strings.EqualFold(srv.RoomListType, "preset_only") {
		return SrvProPresets(), "SrvPro Quick-Join Rooms (TCP Verified)", nil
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

	rooms := make([]RoomInfo, 0, len(parsed.Rooms))
	for _, r := range parsed.Rooms {
		idStr := strings.Trim(string(r.RoomID), `"`)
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
		mode := fmt.Sprintf("%dv%d", t1, t2)
		if r.BestOf > 1 {
			mode += fmt.Sprintf(" (Bo%d)", r.BestOf)
		}
		started := strings.EqualFold(r.IsStarted, "start") || strings.EqualFold(r.IsStarted, "true")
		status := "Open"
		if started {
			status = "Started"
		}
		ban := r.BanlistName
		if ban == "" {
			ban = "Standard"
		}
		allowed := "OCG/TCG"
		switch r.Rule {
		case 0:
			allowed = "OCG"
		case 1:
			allowed = "TCG"
		case 2, 5:
			allowed = "OCG/TCG"
		case 3:
			allowed = "Prerelease"
		case 4:
			allowed = "Anything goes"
		}
		rooms = append(rooms, RoomInfo{
			ID:           idStr,
			Name:         r.RoomName,
			Pass:         idStr,
			AllowedCards: allowed,
			Mode:         mode,
			Rule:         "MR5",
			Banlist:      ban,
			Players:      strings.Join(players, ", "),
			Notes:        r.RoomNotes,
			Status:       status,
			Locked:       r.NeedPass,
			Started:      started,
		})
	}

	// Open rooms first
	sort.SliceStable(rooms, func(i, j int) bool {
		if rooms[i].Started != rooms[j].Started {
			return !rooms[i].Started
		}
		if rooms[i].Locked != rooms[j].Locked {
			return !rooms[i].Locked
		}
		return false
	})

	if len(rooms) == 0 && srv.IsSrvPro() {
		return SrvProPresets(), "SrvPro Quick-Join Rooms", nil
	}
	return rooms, fmt.Sprintf("%d live rooms", len(rooms)), nil
}
