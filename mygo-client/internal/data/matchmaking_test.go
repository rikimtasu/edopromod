package data

import (
	"strings"
	"testing"
)

func TestFilterMatchmakingServersHonorsSelectionAndPingCap(t *testing.T) {
	servers := []ServerConfig{
		{Name: "MyCard / SrvPro OCG (Casual)", Address: "s1.ygo233.com", Protocol: "srvpro", Online: true, PingMs: 140},
		{Name: "EU Central (Casual)", Address: "eu.projectignis.org", Protocol: "edopro", Online: true, PingMs: 65},
		{Name: "US East", Address: "us.projectignis.org", Protocol: "edopro", Online: true, PingMs: 210},
		{Name: "Offline Server", Address: "down.example", Protocol: "edopro", Online: false, PingMs: -1},
	}

	// Any Server + MaxPing 80ms should only return EU Central (65ms)
	got, errCode := FilterMatchmakingServers(servers, MatchmakingRequest{
		Format:     MatchFormatOCG,
		Mode:       MatchModeBo3,
		ServerName: MatchServerAny,
		MaxPingMs:  80,
	})
	if errCode != "" || len(got) != 1 || got[0].Name != "EU Central (Casual)" {
		t.Fatalf("got (%v, %q), want [EU Central (Casual)]", got, errCode)
	}

	// Any Server + MaxPing 40ms should report no_servers_in_ping
	if _, errCode := FilterMatchmakingServers(servers, MatchmakingRequest{
		Format:     MatchFormatOCG,
		ServerName: MatchServerAny,
		MaxPingMs:  40,
	}); errCode != "no_servers_in_ping" {
		t.Fatalf("expected no_servers_in_ping, got %q", errCode)
	}

	// Specific server over ping cap should report server_over_ping
	if _, errCode := FilterMatchmakingServers(servers, MatchmakingRequest{
		Format:     MatchFormatOCG,
		ServerName: "US East",
		MaxPingMs:  150,
	}); errCode != "server_over_ping" {
		t.Fatalf("expected server_over_ping, got %q", errCode)
	}

	// Specific offline server should report server_offline
	if _, errCode := FilterMatchmakingServers(servers, MatchmakingRequest{
		Format:     MatchFormatOCG,
		ServerName: "Offline Server",
	}); errCode != "server_offline" {
		t.Fatalf("expected server_offline, got %q", errCode)
	}

	// TCG format prefers Evolution over OCG-focused 233 even if 233 had lower ping
	serversTCG := []ServerConfig{
		{Name: "233", Address: "s1.ygo233.com", Protocol: "srvpro", Online: true, PingMs: 35},
		{Name: "Evolution", Address: "server.evolutionygo.com", Protocol: "srvpro", Online: true, PingMs: 90},
	}
	got, errCode = FilterMatchmakingServers(serversTCG, MatchmakingRequest{
		Format:     MatchFormatTCG,
		ServerName: MatchServerAny,
		MaxPingMs:  150,
	})
	if errCode != "" || len(got) != 2 || got[0].Name != "Evolution" {
		t.Fatalf("expected Evolution first for TCG, got (%v, %q)", got, errCode)
	}
}

func TestPickBestWaitingRoomPrefersOpenQuickMatch(t *testing.T) {
	rooms := []RoomInfo{
		{NumericID: 1, AllowedCards: "OCG", AllowedRule: 0, BestOf: 3, Rule: "MR 5", Banlist: "2026.01 OCG", Started: true, Players: "A vs B"},
		{NumericID: 2, AllowedCards: "OCG", AllowedRule: 0, BestOf: 3, Rule: "MR 5", Banlist: "2026.01 OCG", Locked: true, Players: "Host"},
		{NumericID: 3, AllowedCards: "TCG", AllowedRule: 1, BestOf: 3, Rule: "MR 5", Banlist: "2026.01 TCG", Players: "TCGPlayer"},
		{NumericID: 4, AllowedCards: "OCG", AllowedRule: 0, BestOf: 3, Rule: "MR 5", Banlist: "2026.01 OCG", Players: "NormalHost"},
		{NumericID: 5, AllowedCards: "OCG", AllowedRule: 0, BestOf: 3, Rule: "MR 5", Banlist: "2026.01 OCG", Players: "QMHost", Notes: "[QuickMatch] OCG · Match (Bo3)"},
	}

	pick, ok := PickBestWaitingRoom(rooms, MatchmakingRequest{
		Format: MatchFormatOCG,
		Mode:   MatchModeBo3,
	})
	if !ok || pick.NumericID != 5 {
		t.Fatalf("expected QuickMatch room #5, got (%+v, ok=%v)", pick, ok)
	}

	pickTCG, ok := PickBestWaitingRoom(rooms, MatchmakingRequest{
		Format: MatchFormatTCG,
		Mode:   MatchModeBo3,
	})
	if !ok || pickTCG.NumericID != 3 {
		t.Fatalf("expected TCG room #3, got (%+v, ok=%v)", pickTCG, ok)
	}

	if _, ok := PickBestWaitingRoom(rooms, MatchmakingRequest{
		Format: MatchFormatGOAT,
		Mode:   MatchModeBo1,
	}); ok {
		t.Fatalf("did not expect a GOAT room match")
	}
}

func TestBuildQuickMatchHostPresetAndSrvProQueuePassword(t *testing.T) {
	db := &CardDB{
		BanlistNames: []string{"2026.04 OCG", "2026.04 TCG", "GOAT (2005)"},
		Banlists: []*Banlist{
			{Name: "2026.04 OCG", Hash: 0x1111},
			{Name: "2026.04 TCG", Hash: 0x2222},
			{Name: "GOAT (2005)", Hash: 0x3333},
		},
	}

	preset := BuildQuickMatchHostPreset(MatchmakingRequest{
		Format: MatchFormatTCG,
		Mode:   MatchModeBo3,
	}, db)
	if preset.Banlist != "2026.04 TCG" || preset.BanlistHash != 0x2222 || preset.AllowedCards != "TCG" || !preset.TCGSegoc {
		t.Fatalf("unexpected TCG preset: %+v", preset)
	}
	if !strings.Contains(preset.Notes, "[QuickMatch]") {
		t.Fatalf("expected [QuickMatch] note, got %q", preset.Notes)
	}

	srv233 := ServerConfig{Address: "s1.ygo233.com", Protocol: "srvpro"}
	if pw := BuildSrvProQueuePassword(srv233, MatchmakingRequest{Format: MatchFormatOCG, Mode: MatchModeBo3}); pw != "M" {
		t.Fatalf("233 Bo3 password = %q, want M", pw)
	}
	if pw := BuildSrvProQueuePassword(srv233, MatchmakingRequest{Format: MatchFormatOCG, Mode: MatchModeBo1}); pw != "S" {
		t.Fatalf("233 Bo1 password = %q, want S", pw)
	}
}
