package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFormatEDOProRuleMatchesVanilla(t *testing.T) {
	cases := []struct {
		name     string
		flag     uint64
		forb     uint32
		wantRule string
		wantNum  int
	}{
		{"MR5", 0x2e800, 0, "MR 5", 5},
		{"MR5 with Relay", 0x2e880, 0, "MR 5", 5},
		{"TCG MR5", 0x10002e800, 0, "TCG MR 5", 5},
		{"MR1", duelModeMR1, duelModeMR1Forb, "MR 1", 1},
		{"TCG MR2", 0x1000d0600, 0x5000000, "TCG MR 2", 2},
		{"MR3", duelModeMR3, duelModeMR3Forb, "MR 3", 3},
		{"MR4", duelModeMR4, duelModeMR4Forb, "MR 4", 4},
		{"GOAT", 0x7f80d072c, 0x5800000, "GOAT", 6},
		{"Rush", duelModeRush, 0, "Rush", 6},
		{"Speed", duelModeSpeed, 0, "Speed", 6},
		{"Custom", 0xd0000, 0x5000000, "Custom", 6},
	}
	for _, tc := range cases {
		gotRule, gotNum := FormatEDOProRule(tc.flag, tc.forb)
		if gotRule != tc.wantRule || gotNum != tc.wantNum {
			t.Errorf("%s: FormatEDOProRule(%#x, %#x) = (%q, %d), want (%q, %d)",
				tc.name, tc.flag, tc.forb, gotRule, gotNum, tc.wantRule, tc.wantNum)
		}
	}
}

func TestBanlistHashAndParseEDOProRoomsJSON(t *testing.T) {
	// Build a temp lflist.conf with a known card entry and verify hash resolution matches vanilla EDOPro
	dir := t.TempDir()
	lfPath := filepath.Join(dir, "test.lflist.conf")
	content := "# test\n!2026.10 TCG\n89631139 1 -- Blue-Eyes\n14558127 2\n!2005.4 GOAT\n$whitelist\n89631139 3\n"
	if err := os.WriteFile(lfPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	db := &CardDB{BanlistsByHash: make(map[uint32]*Banlist)}
	db.loadBanlistFile(lfPath)
	if len(db.Banlists) != 2 {
		t.Fatalf("expected 2 banlists, got %d", len(db.Banlists))
	}
	tcgHash := db.Banlists[0].Hash
	goatHash := db.Banlists[1].Hash
	if tcgHash == 0 || goatHash == 0 || tcgHash == goatHash {
		t.Fatalf("expected distinct non-zero hashes, got tcg=%d goat=%d", tcgHash, goatHash)
	}
	if !db.Banlists[1].Whitelist {
		t.Fatalf("expected GOAT banlist to have Whitelist=true")
	}
	if got := db.BanlistNameByHash(tcgHash); got != "2026.10 TCG" {
		t.Fatalf("BanlistNameByHash(tcg) = %q, want 2026.10 TCG", got)
	}
	if got := db.BanlistNameByHash(0); got != "N/A" {
		t.Fatalf("BanlistNameByHash(0) = %q, want N/A", got)
	}
	if got := db.BanlistNameByHash(0xdeadbeef); got != "???" {
		t.Fatalf("BanlistNameByHash(unknown) = %q, want ???", got)
	}

	raw := []edoproRoomJSON{
		{
			RoomID:      json.RawMessage("1"),
			Rule:        2,
			Team1:       1,
			Team2:       1,
			BestOf:      3,
			DuelFlag:    0x2e800,
			BanlistHash: tcgHash,
			StartLP:     8000,
			StartHand:   5,
			DrawCount:   1,
			MainMin:     40,
			MainMax:     60,
			ExtraMax:    15,
			SideMax:     15,
			IsStarted:   "waiting",
			RoomNotes:   "Bolt",
			Users: []struct {
				Name string `json:"name"`
				Pos  int    `json:"pos"`
			}{{Name: "Whate"}},
		},
		{
			RoomID:      json.RawMessage("34"),
			Rule:        4,
			Team1:       2,
			Team2:       2,
			BestOf:      1,
			DuelFlag:    0x2e880, // MR5 + Relay
			BanlistHash: 0,
			NeedPass:    true,
			IsStarted:   "waiting",
			RoomNotes:   "Character deck",
			Users: []struct {
				Name string `json:"name"`
				Pos  int    `json:"pos"`
			}{{Name: "Mai Valentine"}, {Name: "seto kaiba"}},
		},
		{
			RoomID:      json.RawMessage("19"),
			Rule:        4,
			Team1:       1,
			Team2:       1,
			BestOf:      3,
			DuelFlag:    0x7f80d072c, // GOAT
			Forbidden:   0x5800000,
			BanlistHash: goatHash,
			IsStarted:   "start",
			Users: []struct {
				Name string `json:"name"`
				Pos  int    `json:"pos"`
			}{{Name: "BestNoob"}},
		},
	}

	rooms := ParseEDOProRoomsJSON(raw, db)
	if len(rooms) != 3 {
		t.Fatalf("expected 3 rooms, got %d", len(rooms))
	}
	// Room 1: Open standard MR 5 Bo3 TCG
	if rooms[0].NumericID != 1 || rooms[0].AllowedCards != "OCG/TCG" || rooms[0].Mode != "[1vs1] (best of 3)" ||
		rooms[0].Rule != "MR 5" || rooms[0].Banlist != "2026.10 TCG" || rooms[0].IsCustom || rooms[0].Status != "Open" {
		t.Fatalf("unexpected room[0]: %+v", rooms[0])
	}
	// Room 2: Open 2vs2 Relay Locked N/A
	if rooms[1].NumericID != 34 || rooms[1].Mode != "[2vs2] (Relay)" || !rooms[1].IsRelay || !rooms[1].Locked ||
		rooms[1].Banlist != "N/A" || rooms[1].Players != "Mai Valentine, seto kaiba" {
		t.Fatalf("unexpected room[1]: %+v", rooms[1])
	}
	// Room 3: Started GOAT custom room sorted after open rooms
	if rooms[2].NumericID != 19 || rooms[2].Rule != "GOAT" || rooms[2].Banlist != "2005.4 GOAT" ||
		!rooms[2].Started || !rooms[2].IsCustom || rooms[2].Status != "Started" {
		t.Fatalf("unexpected room[2]: %+v", rooms[2])
	}
}

func TestWebSocketServerConfigAndMyCardWatchParser(t *testing.T) {
	wsSrv := ServerConfig{
		Name:      "KoishiPro Neos WS (7211)",
		Address:   "localhost",
		DuelPort:  7211,
		Protocol:  "srvpro",
		Transport: "wss",
	}
	if !wsSrv.IsWebSocket() {
		t.Fatal("expected IsWebSocket() == true")
	}
	if got := wsSrv.DisplayName(); got != "[SRVPRO WS] KoishiPro Neos WS (7211)" {
		t.Fatalf("DisplayName = %q", got)
	}
	wantHost := "wss" + "://localhost:7211"
	if got := wsSrv.ConnectHost(); got != wantHost {
		t.Fatalf("ConnectHost = %q, want %q", got, wantHost)
	}
	if got := wsSrv.ProbeAddress(); got != "localhost:7211" {
		t.Fatalf("ProbeAddress = %q, want localhost:7211", got)
	}

	raw := []byte(`[
		{
			"id": "M#1234",
			"title": "Ladder Match",
			"users": [{"username": "Yugi"}, {"username": "Kaiba"}],
			"options": {"mode": 1, "rule": 5, "start_lp": 8000}
		}
	]`)
	rooms, err := ParseMyCardWatchJSON(raw)
	if err != nil {
		t.Fatalf("ParseMyCardWatchJSON: %v", err)
	}
	if len(rooms) != 1 || rooms[0].Pass != "M#1234" || rooms[0].Players != "Yugi vs Kaiba" || rooms[0].BestOf != 3 || !rooms[0].Started {
		t.Fatalf("unexpected watch room: %+v", rooms)
	}
}
