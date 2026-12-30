package data

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func buildTestArchetypeDB() *CardDB {
	db := &CardDB{
		Cards: map[uint32]*Card{
			// Generic staples
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect, Setcode: 0x0199},
			23434538: {ID: 23434538, Name: "Maxx \"C\"", Type: TypeMonster | TypeEffect, Setcode: 0x0001},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", Type: TypeTrap},
			29301450: {ID: 29301450, Name: "S:P Little Knight", Type: TypeMonster | TypeLink | TypeEffect},
			// Snake-Eye engine
			100001: {ID: 100001, Name: "Snake-Eye Ash", Type: TypeMonster | TypeEffect, Setcode: 0x019c},
			100002: {ID: 100002, Name: "Snake-Eye Poplar", Type: TypeMonster | TypeEffect, Setcode: 0x019c},
			100003: {ID: 100003, Name: "Snake-Eyes Flamberge Dragon", Type: TypeMonster | TypeEffect, Setcode: 0x019c},
			// Fiendsmith engine
			200001: {ID: 200001, Name: "Fiendsmith Engraver", Type: TypeMonster | TypeEffect, Setcode: 0x01b0},
			200002: {ID: 200002, Name: "Fiendsmith's Tract", Type: TypeSpell, Setcode: 0x01b0},
			200003: {ID: 200003, Name: "Fiendsmith's Requiem", Type: TypeMonster | TypeLink | TypeEffect, Setcode: 0x01b0},
			// Generic meta-setname ("Number") vs specific archetype ("Galaxy-Eyes")
			300001: {ID: 300001, Name: "Number 90: Galaxy-Eyes Photon Lord", Type: TypeMonster | TypeXyz | TypeEffect, Setcode: 0x0048 | (0x107b << 16)},
			300002: {ID: 300002, Name: "Galaxy-Eyes Photon Dragon", Type: TypeMonster | TypeEffect, Setcode: 0x107b},
		},
		Setnames: map[uint16]string{
			0x0199: "Ghost Girl",
			0x0001: "C",
			0x019c: "Snake-Eye",
			0x01b0: "Fiendsmith",
			0x0048: "Number",
			0x107b: "Galaxy-Eyes",
		},
	}
	return db
}

func TestDetectOpponentArchetype(t *testing.T) {
	db := buildTestArchetypeDB()

	// 1. Only generic staples -> Unknown
	staplesOnly := map[uint32]int{
		14558127: 2,
		23434538: 1,
		10045474: 1,
		29301450: 1,
	}
	if got := DetectOpponentArchetype(db, staplesOnly); got != "Unknown" {
		t.Fatalf("staples only: got %q, want %q", got, "Unknown")
	}

	// 2. Single primary archetype mixed with staples -> Snake-Eye
	snakeEye := map[uint32]int{
		14558127: 1,
		23434538: 1,
		100001:   2,
		100002:   1,
	}
	if got := DetectOpponentArchetype(db, snakeEye); got != "Snake-Eye" {
		t.Fatalf("single archetype: got %q, want %q", got, "Snake-Eye")
	}

	// 3. Hybrid engine (Snake-Eye + Fiendsmith) -> "A / B"
	hybrid := map[uint32]int{
		100001: 1,
		100002: 1,
		200001: 1,
		200002: 1,
		200003: 1,
	}
	gotHybrid := DetectOpponentArchetype(db, hybrid)
	if !strings.Contains(gotHybrid, "Fiendsmith") || !strings.Contains(gotHybrid, "Snake-Eye") || !strings.Contains(gotHybrid, " / ") {
		t.Fatalf("hybrid archetype: got %q, want both Fiendsmith and Snake-Eye separated by ' / '", gotHybrid)
	}

	// 4. Generic meta-setname ("Number") down-weighted below specific archetype ("Galaxy-Eyes")
	galaxy := map[uint32]int{
		300001: 1,
		300002: 1,
	}
	if got := DetectOpponentArchetype(db, galaxy); got != "Galaxy-Eyes" {
		t.Fatalf("generic meta down-weight: got %q, want %q", got, "Galaxy-Eyes")
	}
}

func TestDetectOpponentArchetypeKeepsNearEvenHybrid(t *testing.T) {
	db := &CardDB{
		Cards:    make(map[uint32]*Card),
		Setnames: map[uint16]string{0x01ce: "Power Patron", 0x01d8: "Elfnote"},
	}
	seen := make(map[uint32]int)
	for i := uint32(1); i <= 9; i++ {
		db.Cards[i] = &Card{ID: i, Setcode: 0x01d8}
		seen[i] = 1
	}
	for i := uint32(20); i <= 23; i++ {
		db.Cards[i] = &Card{ID: i, Setcode: 0x01ce}
		seen[i] = 1
	}
	const shared = uint32(30)
	db.Cards[shared] = &Card{ID: shared, Setcode: 0x01d801ce}
	seen[shared] = 2

	if got := DetectOpponentArchetype(db, seen); got != "Elfnote / Power Patron" {
		t.Fatalf("near-even hybrid: got %q, want %q", got, "Elfnote / Power Patron")
	}
}

func TestSessionCoinStreakAndArchetypeStats(t *testing.T) {
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	records := []MatchRecord{
		{Timestamp: base.Add(4 * time.Hour), DeckName: "Tenpai", Opponent: "P4", OpponentArchetype: "Snake-Eye", WentFirst: false, CoinKnown: true, WonCoin: true, Won: true, Turns: 2},
		{Timestamp: base.Add(3 * time.Hour), DeckName: "Tenpai", Opponent: "P3", OpponentArchetype: "Snake-Eye", WentFirst: true, CoinKnown: true, WonCoin: true, Won: true, Turns: 3},
		{Timestamp: base.Add(2 * time.Hour), DeckName: "Tenpai", Opponent: "P2", OpponentArchetype: "Yubel", WentFirst: false, CoinKnown: true, WonCoin: false, Won: false, Turns: 4},
		{Timestamp: base.Add(1 * time.Hour), DeckName: "Tenpai", Opponent: "P1", OpponentArchetype: "Yubel", WentFirst: true, CoinKnown: false, WonCoin: false, Won: true, Turns: 5},
	}

	overall, _ := ComputeMatchStats(records)
	if overall.Total != 4 || overall.Wins != 3 || overall.Losses != 1 {
		t.Fatalf("unexpected overall W/L: %+v", overall)
	}
	if overall.CoinTotal != 3 || overall.CoinWins != 2 {
		t.Fatalf("unexpected coin stats: %d/%d", overall.CoinWins, overall.CoinTotal)
	}
	if overall.Streak != 2 || overall.BestStreak != 2 {
		t.Fatalf("unexpected streaks: cur=%d best=%d", overall.Streak, overall.BestStreak)
	}

	// Session filter since base + 2h30m should include only the latest 2 wins
	sessRecs := FilterMatchRecordsSince(records, base.Add(150*time.Minute))
	sessStats, _ := ComputeMatchStats(sessRecs)
	if sessStats.Total != 2 || sessStats.Wins != 2 || sessStats.CoinWins != 2 || sessStats.Streak != 2 {
		t.Fatalf("unexpected session stats: %+v", sessStats)
	}

	archStats := ComputeArchetypeStats(records, "Tenpai")
	if len(archStats) != 2 {
		t.Fatalf("expected 2 archetypes, got %d", len(archStats))
	}
	if archStats[0].Archetype != "Snake-Eye" || archStats[0].WinRate != 100 {
		t.Fatalf("expected Snake-Eye first with 100%% WR, got %+v", archStats[0])
	}
}

func TestOBSOverlayServerEndpointsAndLifecycle(t *testing.T) {
	now := time.Now()
	records := []MatchRecord{
		{Timestamp: now, DeckName: "Blue-Eyes", Opponent: "Rival", OpponentArchetype: "Snake-Eye / Fiendsmith", WentFirst: true, CoinKnown: true, WonCoin: true, Won: true, Turns: 3},
	}
	srv := NewOBSOverlayServer(func() OBSOverlaySnapshot {
		return BuildOBSSnapshot(records, now.Add(-time.Minute), "Blue-Eyes", true, "Rival", "Snake-Eye / Fiendsmith")
	})

	// Test /api/stats JSON via httptest
	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/stats status = %d, want 200", rec.Code)
	}
	var snap OBSOverlaySnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal /api/stats: %v", err)
	}
	if snap.ActiveDeck != "Blue-Eyes" || !snap.InDuel || snap.LiveOpponentArchetype != "Snake-Eye / Fiendsmith" {
		t.Fatalf("unexpected snapshot live meta: %+v", snap)
	}
	if snap.Session.Wins != 1 || snap.Session.CoinWins != 1 || snap.Session.BestStreak != 1 {
		t.Fatalf("unexpected snapshot session stats: %+v", snap.Session)
	}

	// Test /overlay HTML via httptest
	reqHTML := httptest.NewRequest(http.MethodGet, "/overlay", nil)
	recHTML := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("/overlay status = %d, want 200", recHTML.Code)
	}
	body := recHTML.Body.String()
	if !strings.Contains(body, "background: transparent") || !strings.Contains(body, "/api/stats") {
		t.Fatalf("/overlay HTML missing expected transparent background or /api/stats poll")
	}

	// Test loopback Start / Running / Stop lifecycle
	if err := srv.Start(47391); err != nil {
		t.Fatalf("Start(47391) failed: %v", err)
	}
	if !srv.Running() || srv.Port() != 47391 {
		t.Fatalf("expected running on 47391, got running=%v port=%d", srv.Running(), srv.Port())
	}
	if !strings.Contains(srv.URL(), "127.0.0.1:47391/overlay") {
		t.Fatalf("unexpected URL: %s", srv.URL())
	}
	if !strings.Contains(srv.LiveURL(), "127.0.0.1:47391/live") {
		t.Fatalf("unexpected LiveURL: %s", srv.LiveURL())
	}
	if !strings.Contains(srv.DeckURL(), "127.0.0.1:47391/deck") {
		t.Fatalf("unexpected DeckURL: %s", srv.DeckURL())
	}

	// Test /live and /deck HTML routes via httptest
	for _, path := range []string{"/live", "/deck"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, w.Code)
		}
		b := w.Body.String()
		if !strings.Contains(b, "background: transparent") || !strings.Contains(b, "/api/stats") {
			t.Fatalf("%s HTML missing expected transparent background or /api/stats poll", path)
		}
	}

	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if srv.Running() {
		t.Fatalf("expected server stopped after Stop()")
	}
}

func TestBuildOBSDecklist(t *testing.T) {
	db := buildTestArchetypeDB()
	deck := &Deck{
		Name:  "Snake-Eye Fiendsmith",
		Main:  []uint32{100001, 100001, 100001, 200002, 200002, 10045474},
		Extra: []uint32{29301450, 200003},
		Side:  []uint32{14558127, 14558127},
	}
	dl := BuildOBSDecklist(deck, db)
	if dl == nil {
		t.Fatalf("expected non-nil OBSDecklist")
	}
	if dl.MainCount != 6 || dl.ExtraCount != 2 || dl.SideCount != 2 {
		t.Fatalf("unexpected deck counts: %+v", dl)
	}
	if len(dl.Main) != 3 {
		t.Fatalf("expected 3 grouped main entries, got %d", len(dl.Main))
	}
	// Monsters sort first, then Spells, then Traps
	if dl.Main[0].Category != "monster" || dl.Main[0].Count != 3 {
		t.Fatalf("expected 3x monster first, got %+v", dl.Main[0])
	}
	if dl.Main[1].Category != "spell" || dl.Main[1].Count != 2 {
		t.Fatalf("expected 2x spell second, got %+v", dl.Main[1])
	}
	if dl.Main[2].Category != "trap" || dl.Main[2].Count != 1 {
		t.Fatalf("expected 1x trap third, got %+v", dl.Main[2])
	}
	if len(dl.Extra) != 2 || dl.Extra[0].Category != "extra" {
		t.Fatalf("unexpected extra deck entries: %+v", dl.Extra)
	}
}
