package views

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestOnlineCPUSettings(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	sess := &duel.Session{Mode: "online", State: duel.NewDuelState(nil, "", "A", "B", 8000)}
	dc := &DuelController{App: a, Session: sess}
	tr := ui.NewTester(dc.renderOnlineCPUSettings, 480, 520)
	defer tr.Close()
	tr.Frame()
	for _, label := range []string{"Standard", "Tournament", "Adaptive", "Control"} {
		if err := tr.Click(label); err != nil {
			t.Fatalf("click %q: %v (%v)", label, err, tr.Texts())
		}
		tr.Advance(250 * time.Millisecond)
	}
	saved := data.LoadSystemConfig(a.Root)
	if saved.OnlineCPULevel != "Tournament" || saved.OnlineCPUStyle != "Control" {
		t.Fatalf("saved CPU: %s/%s", saved.OnlineCPULevel, saved.OnlineCPUStyle)
	}
	if a.SoloBotDifficulty.Get() != "Standard (400ms)" || a.SoloBotStyle.Get() != "Adaptive" || sess.IsAutoPilot() {
		t.Fatal("online settings changed Solo or enabled CPU Auto")
	}
	sess.Lobby.SelfSlot = 7
	observer := ui.NewTester(dc.renderOnlineCPUSettings, 480, 520)
	defer observer.Close()
	observer.Frame()
	if observer.HasText(a.T("duel.cpu_level")) {
		t.Fatal("spectator was shown player CPU settings")
	}
}

func TestServerDirectEntryAndFailedJoin(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.ActiveTab.Set(TabServers)
	a.DirectOpen.Set(true)
	a.SetNickname.Set("Alice")
	a.DirectHost.Set("127.0.0.1")
	a.DirectPort.Set("65536")
	a.connectDirectEntry(a.currentDirectEntry(""))
	if !a.DirectOpen.Get() || a.DuelActive.Get() {
		t.Fatal("invalid port launched a connection")
	}
	var cfg DuelLaunchConfig
	a.OnLaunchDuel = func(c DuelLaunchConfig) { cfg = c }
	a.DirectPort.Set("7911")
	a.connectDirectEntry(a.currentDirectEntry(""))
	if cfg.PlayerName != "Alice" || cfg.Host != "127.0.0.1" || cfg.Port != 7911 {
		t.Fatalf("wrong direct settings: %+v", cfg)
	}
	dc := AttachDuelController(a)
	// Port 0 cannot accept a duel. Verify the real dial error returns
	// control to the server browser instead of leaving an empty duel.
	cfg.Port = 0
	a.LaunchDuel(cfg)
	if dc.Session != nil || a.ActiveTab.Get() != TabServers || a.DuelActive.Get() {
		t.Fatal("failed join left the client in a duel")
	}
}

func TestLobbyAndDuelChatDraft(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	dc := AttachDuelController(a)
	st := duel.NewDuelState(nil, "Chat", "Alice", "Bob", 8000)
	dc.Session = &duel.Session{Mode: "online", State: st, Lobby: duel.LobbyState{InLobby: true, PlayerCount: 2}}
	tr := ui.NewTester(dc.Render, 390, 844)
	defer tr.Close()
	dc.ChatInput.Set("Keep this message")
	tr.Frame()
	if err := tr.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if dc.ChatInput.Get() != "Keep this message" || len(st.Chat) > 0 {
		t.Fatal("disconnected message was lost or shown as sent")
	}
	dc.Session.Lobby.InLobby = false
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Resize(1280, 800)
	tr.Frame()
	if !tr.HasExactText("Keep this message") {
		t.Fatal("draft missing after leaving lobby")
	}
}

func TestSoloDeckSourceSelection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(data.DeckDir(root), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Player", "Other"} {
		if err := os.WriteFile(filepath.Join(data.DeckDir(root), name+".ydk"), []byte("#main\n89631139\n#extra\n!side\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(root, nil)
	a.SoloPlayerDeck.Set("Player")
	a.SoloBotDeck.Set("Other")
	var cfg DuelLaunchConfig
	a.OnLaunchDuel = func(c DuelLaunchConfig) { cfg = c }
	a.SoloBotArchetype.Set("Blue-Eyes")
	a.SoloMetaRival.Set("Maliss (Auto-Build)")
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{}}
	a.YGOProDB = a.DB
	a.SoloBotMode.Set("AI Auto-Build")
	next := queuedUI(t, a)
	a.startSoloDuel()
	next()()
	if cfg.Mode != "" || a.soloBuild.Get() != nil || !strings.Contains(a.SoloStatus.Get(), "rejected") {
		t.Fatal("unverified opponent launched or validation did not finish")
	}
	approved := &data.Deck{Name: "Approved", Main: []uint32{89631139}}
	a.soloApproved = &soloApprovedDeck{key: soloBuildKey{db: a.DB, archetype: "Blue-Eyes", format: "ocg"}, deck: approved}
	for _, tc := range []struct{ mode, arch string }{{"Deck File", ""}, {"AI Auto-Build", "Blue-Eyes"}, {"Meta Rival", "Maliss"}} {
		a.DuelActive.Set(false)
		cfg = DuelLaunchConfig{}
		a.SoloBotMode.Set(tc.mode)
		a.startSoloDuel()
		if tc.mode == "AI Auto-Build" {
			if cfg.Mode != "solo" || cfg.BotArchetype != "" || cfg.BotDeckPath != "" || cfg.BotDeck == nil || cfg.BotDeck == approved || cfg.BotDeck.Fingerprint() != approved.Fingerprint() {
				t.Errorf("expected a copy of the validated deck, got %+v", cfg.BotDeck)
			}
			continue
		}
		if cfg.Mode != "solo" || cfg.BotArchetype != tc.arch || (cfg.BotDeckPath != "") != (tc.arch == "") {
			t.Errorf("%s: got archetype %q, file %q", tc.mode, cfg.BotArchetype, cfg.BotDeckPath)
		}
	}
	a.DuelActive.Set(false)
	cfg = DuelLaunchConfig{}
	a.SoloBotMode.Set("Deck File")
	a.SoloBotDeck.Set("Missing")
	a.startSoloDuel()
	if cfg.Mode != "" || a.SoloStatus.Get() == "" {
		t.Error("missing opponent deck did not block launch")
	}
}

func TestSoloBuildCandidateProfiles(t *testing.T) {
	root := os.Getenv("EDOPROMOD_TEST_BUILD_ROOT")
	if root == "" {
		t.Skip("requires the local card databases")
	}
	for _, profile := range []data.DBProfile{data.DBProfileEDOPro, data.DBProfileYGOPro} {
		db, err := data.LoadCardDBWithProfile(root, "en", profile)
		if err != nil {
			t.Fatal(err)
		}
		for _, format := range []string{"ocg", "tcg", "md"} {
			key := soloBuildKey{db: db, format: format, archetype: "Blue-Eyes"}
			d, err := key.candidate(t.Context(), nil)
			if err != nil || !data.ValidateDeck(d, db, nil).Legal || len(d.Extra) != 15 {
				t.Errorf("%s/%s auto-build: %+v, %v", profile, format, d, err)
			}
		}
	}
}

func TestServerProfileAndSoloRouting(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root, nil)
	a.DB = &data.CardDB{Profile: data.DBProfileEDOPro, BanlistNames: []string{"Ignis"}}
	a.YGOProDB = &data.CardDB{Profile: data.DBProfileYGOPro, BanlistNames: []string{"Classic"}}
	a.Servers.Set([]data.ServerConfig{{Name: "EDO", Protocol: "edopro"}, {Name: "Srv", Protocol: "srvpro"}})
	var cfg DuelLaunchConfig
	a.OnLaunchDuel = func(c DuelLaunchConfig) { cfg = c }
	for _, tc := range []struct {
		idx  int
		core duel.CoreKind
		db   *data.CardDB
	}{{1, duel.CoreYGOPro, a.YGOProDB}, {0, duel.CoreEDOPro, a.DB}} {
		a.SelectedServer.Set(tc.idx)
		a.launchSelectedServerRoom(1, "", "test", nil)
		if cfg.Core != tc.core || a.serverDB() != tc.db || a.serverBanlists()[0] != tc.db.BanlistNames[0] {
			t.Fatalf("wrong server profile: %v, %v", cfg.Core, a.serverBanlists())
		}
	}
	profile := filepath.Join(root, "profiles", "ygopro")
	if err := os.MkdirAll(filepath.Join(profile, "script"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "ocgcore_ygopro64.dll"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if duel.HasYGOProCore(root) || a.SoloCore.Get() != soloCoreYGO {
		t.Fatal("missing scripts must be detected without silently changing the selected engine")
	}
	if err := os.WriteFile(filepath.Join(profile, "script", "constant.lua"), []byte("-- fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"ocg", "tcg", "md", "goat", "edison", ""} {
		a.SoloFormat.Set(format)
		for _, mode := range []string{"solo", "handtest"} {
			a.LaunchDuel(DuelLaunchConfig{Mode: mode, Format: format})
			if cfg.Core != duel.CoreYGOPro {
				t.Fatalf("%s %q: expected Fluorohydride, got %s", mode, format, cfg.Core)
			}
		}
	}
	a.SoloCore.Set(soloCoreEDO)
	a.SoloFormat.Set("ocg")
	if a.soloCoreKind() != duel.CoreEDOPro {
		t.Fatal("lost manual engine selection")
	}
	a.LaunchDuel(DuelLaunchConfig{Mode: "handtest"})
	if cfg.Core != duel.CoreEDOPro {
		t.Fatal("Test Hand ignored the manual override")
	}
	a.SoloCore.Set(soloCoreYGO)
	for _, mode := range []string{"puzzle", "replay"} {
		if a.coreForDuel(DuelLaunchConfig{Mode: mode}) != duel.CoreEDOPro {
			t.Fatalf("%s requires the EDOPro profile", mode)
		}
	}
}

func TestHostDefaultsToLocalJanuaryMatch(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	list := &data.Banlist{Name: data.January2027OCG}
	a.YGOProDB = &data.CardDB{Profile: data.DBProfileYGOPro, Banlists: []*data.Banlist{list}}
	a.Servers.Set([]data.ServerConfig{{Name: "Remote", Protocol: "edopro"}})
	a.SelectedServer.Set(0)
	if a.HostTarget.Get() != hostThisPC || !a.DirectCompat.Get() {
		t.Fatal("local YGOPro host and direct connect should be selected")
	}
	var cfg DuelLaunchConfig
	a.OnLaunchDuel = func(c DuelLaunchConfig) { cfg = c }
	a.startLocalRoom()
	if cfg.LocalRoom == nil || !cfg.IsSrvPro || cfg.Core != duel.CoreYGOPro || cfg.LocalRoom.Single || cfg.LocalRoom.Banlist != data.January2027OCG || cfg.LocalRoom.Port != 7911 || !cfg.LocalRoom.Public {
		t.Fatalf("unexpected local room configuration: %+v", cfg.LocalRoom)
	}
}

func TestSoloMatchUsesActualDealAndStopsAtTwoWins(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	if !duel.HasYGOProCore(root) {
		t.Skip("local Fluorohydride core unavailable")
	}
	db, err := data.LoadCardDBWithProfile(root, "en", duel.CoreYGOPro.DBProfile())
	if err != nil {
		t.Fatal(err)
	}
	player := &data.Deck{Main: []uint32{33396948, 8124921, 44519536, 70903634, 7902349}}
	bot := &data.Deck{Main: []uint32{duel.CardNibiru}, Side: []uint32{12580477}}
	for len(player.Main) < 40 {
		player.Main = append(player.Main, 89631139)
	}
	for len(bot.Main) < 40 {
		bot.Main = append(bot.Main, 89631139)
	}
	sess, err := duel.StartLocalSoloWithOptions(root, db, nil, duel.SoloOptions{
		PlayerDeck: player, BotDeck: bot, BotEngine: "builtin", Core: duel.CoreYGOPro, GoFirstMode: "first", NoShuffle: true, DisableAutoSave: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	dc := &DuelController{Session: sess, LastConfig: DuelLaunchConfig{Mode: "solo", RandomOpponent: true, BotArchetype: "random"}}
	next, _, ok := dc.nextSoloGame(sess.State)
	if !ok || next.SoloWins != [2]int{1, 0} || next.GoFirstMode != "second" || next.BotDeck.Main[0] != duel.CardNibiru || next.RandomOpponent || next.BotArchetype != "" {
		t.Fatalf("incorrect game two: %+v", next)
	}
	dc.LastConfig = next
	if done, _, ok := dc.nextSoloGame(sess.State); ok || done.SoloWins != [2]int{2, 0} {
		t.Fatal("match continued after two wins")
	}
}

func TestSoloBanlistBlocksEitherDeck(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(data.DeckDir(root), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"valid": "#main\n1\n", "banned": "#main\n1\n!side\n2\n", "limited": "#main\n1\n!side\n3\n"} {
		if err := os.WriteFile(filepath.Join(data.DeckDir(root), name+".ydk"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(root, nil)
	list := &data.Banlist{Name: data.January2027OCG, Limits: map[uint32]int{2: 0, 1: 1}}
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{1: {ID: 1}, 2: {ID: 2}, 3: {ID: 3, Alias: 1}}, Banlists: []*data.Banlist{list}}
	a.SoloCore.Set(soloCoreEDO)
	a.SoloBotMode.Set("Deck File")
	a.SoloBanlist.Set(list.Name)
	var launched *DuelLaunchConfig
	a.OnLaunchDuel = func(cfg DuelLaunchConfig) { launched = &cfg }
	for _, tc := range []struct{ player, bot string }{{"valid", "banned"}, {"limited", "valid"}} {
		a.SoloPlayerDeck.Set(tc.player)
		a.SoloBotDeck.Set(tc.bot)
		a.startSoloDuel()
		if launched != nil || a.SoloStatus.Get() == "" {
			t.Fatalf("accepted illegal %v", tc)
		}
	}
	a.SoloPlayerDeck.Set("valid")
	a.SoloBotDifficulty.Set("Tournament (3200ms)")
	a.SoloBotStyle.Set("Control")
	a.SoloBotExplain.Set(true)
	a.startSoloDuel()
	if launched == nil || launched.Banlist != list {
		t.Fatal("legal decks did not launch with selected list")
	}
	if launched.BotThinkMs != 3200 || launched.BotStyle != "Control" || !launched.BotExplain {
		t.Fatal("Solo did not forward CPU settings")
	}
	launched = nil
	a.SoloBanlist.Set(soloUnlimited)
	a.SoloBotDeck.Set("banned")
	a.startSoloDuel()
	if launched == nil || launched.Banlist != nil {
		t.Fatal("unrestricted practice should bypass list")
	}
}

func queuedUI(t *testing.T, a *App) func() func() {
	t.Helper()
	jobs := make(chan func(), 12)
	a.Dispatch = func(f func()) { jobs <- f }
	return func() func() {
		t.Helper()
		select {
		case f := <-jobs:
			return f
		case <-time.After(5 * time.Second):
			t.Fatal("background operation did not post to the UI")
			return nil
		}
	}
}

func TestQueuedQuickMatchCannotReplaceManualDuel(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Servers.Set([]data.ServerConfig{{Name: "Queue", Address: "127.0.0.1", Protocol: "srvpro", Online: true, PingMs: 10}})
	a.CurrentDeck.Set(&data.Deck{Main: make([]uint32, 40)})
	next := queuedUI(t, a)
	var launched []string
	a.OnLaunchDuel = func(cfg DuelLaunchConfig) { launched = append(launched, cfg.Mode) }
	a.startQuickMatch(&data.MatchmakingRequest{ServerName: "Queue"})
	a.SetUILang.Set("Japanese (ja)")
	status, join := next(), next()
	a.LaunchDuel(DuelLaunchConfig{Mode: "solo"})
	status()
	join()
	if len(launched) != 1 || launched[0] != "solo" || a.QuickMatchSearching.Get() || a.QuickMatchStatus.Get() != "" {
		t.Fatalf("late Quick Match interfered with the manual launch: %v", launched)
	}
}

func TestCardLanguageReloadPublishesOnlyLatestResultOnUI(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	initial := &data.CardDB{}
	a.DB = initial
	next := queuedUI(t, a)
	a.ReloadDBAsync("English")
	first := next()
	if a.GetDB() != initial {
		t.Error("the worker replaced the database before dispatching the UI update")
	}
	a.SetLanguage.Set("Japanese (ja)")
	a.ReloadDBAsync(a.SetLanguage.Get())
	next()()
	latest, toast := a.GetDB(), a.ToastMsg.Get()
	if latest == initial || !a.DBReady.Get() {
		t.Fatal("latest database was not installed")
	}
	first()
	if a.GetDB() != latest || a.ToastMsg.Get() != toast {
		t.Error("an older language load changed the new database or status")
	}
}

func TestRoomRefreshIgnoresLateResult(t *testing.T) {
	server := func(id int) data.ServerConfig {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/getrooms" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"rooms":[{"roomid":%d}]}`, id)
		}))
		t.Cleanup(s.Close)
		return data.ServerConfig{Address: "127.0.0.1", RoomListPort: s.Listener.Addr().(*net.TCPAddr).Port, Protocol: "edopro"}
	}
	a := NewApp(t.TempDir(), nil)
	a.Servers.Set([]data.ServerConfig{server(1), server(2)})
	next := queuedUI(t, a)
	a.RefreshRooms()
	// Deliver the first completed request last, even though cancellation
	// can no longer stop it from reaching the UI queue.
	late := next()
	a.SelectedServer.Set(1)
	a.RefreshRooms()
	next()()
	late()
	if rooms := a.Rooms.Get(); len(rooms) != 1 || rooms[0].NumericID != 2 || a.RoomsLoading.Get() {
		t.Fatalf("old response replaced selected server: %+v", rooms)
	}
}

func TestOnlineLobby3v3MoveSlotControls(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	dc := AttachDuelController(a)
	st := duel.NewDuelState(nil, "EU Central (Casual) · [3vs3]", "Player", "Opponent", 8000)
	dc.Session = &duel.Session{
		Mode:  "online",
		State: st,
		Lobby: duel.LobbyState{
			InLobby:     true,
			PlayerCount: 6,
			Team1:       3,
			Team2:       3,
			SelfSlot:    3,
			Players:     [6]string{"P1", "P2", "P3", "Player", "", "July"},
			Ready:       [6]bool{true, true, true, false, false, true},
			StatusText:  "Joined room — waiting in lobby",
		},
	}

	tr := ui.NewTester(dc.Render, 1280, 800)
	defer tr.Close()
	tr.Frame()

	if !tr.HasExactText("Move Slot") {
		t.Fatal("expected Move Slot button in 3vs3 lobby")
	}
	if !tr.HasExactText("Move Here") {
		t.Fatal("expected Move Here indicator on open P5 slot")
	}
	if !tr.HasExactText("TEAM 1") || !tr.HasExactText("TEAM 2") {
		t.Fatal("expected TEAM 1 and TEAM 2 labels in 3vs3 lobby")
	}

	// Clicking Move Slot or Move Here should not panic even without a live server.
	if err := tr.Click("Move Slot"); err != nil {
		t.Fatalf("click Move Slot failed: %v", err)
	}
	if err := tr.Click("Move Here"); err != nil {
		t.Fatalf("click Move Here failed: %v", err)
	}

	// When the player readies up, open slots should prompt to unready instead of showing Move Here.
	dc.Session.Lobby.Ready[3] = true
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()
	if tr.HasExactText("Move Here") {
		t.Fatal("Move Here should not be offered while player is ready")
	}
	if !tr.HasExactText("Unready first to move here") {
		t.Fatal("expected unready hint on open slot when player is ready")
	}
}

func TestRushDuelCoreRoutingAndThreeColumnBoardRender(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.Art.SetAllowNetwork(false)
	a.SoloCore.Set(soloCoreYGO)
	if got := a.coreForDuel(DuelLaunchConfig{Mode: "solo", Format: "rush"}); got != duel.CoreEDOPro {
		t.Fatalf("coreForDuel(rush) = %s, want EDOPro", got)
	}

	dc := AttachDuelController(a)
	flags, _ := data.HostMasterRuleFlags("Rush")
	st := duel.NewDuelState(nil, "Rush Duel", "Player", "CPU", 8000)
	st.DuelFlags = flags
	dc.Session = &duel.Session{Mode: "solo", State: st}

	tr := ui.NewTester(dc.Render, 1280, 800)
	defer tr.Close()
	tr.Frame()

	// 3-column Rush Duel mat renders without EMZ and without panicking.
	if st.HasEMZone() || !st.IsThreeColumnField() {
		t.Fatal("expected 3-column Rush mat without EMZ")
	}

	// Maximum Summon cut-in metadata & FX lifetime.
	_, tag, kindTag, isBoss := summonMeta(duel.VisualEvent{
		Kind:     duel.VisualSpSummon,
		CardType: data.TypeMonster | data.TypeEffect | data.TypeMaximum,
		ATK:      4000,
	}, "en")
	if tag != "MAXIMUM SUMMON" || kindTag != "maximum" || !isBoss {
		t.Fatalf("summonMeta(Maximum) = (%q, %q, %v)", tag, kindTag, isBoss)
	}
}

func TestOnlineCoreSelectorOverrideAndStartupLazyDB(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root, nil)
	a.DB = &data.CardDB{Profile: data.DBProfileEDOPro, BanlistNames: []string{"Ignis"}}
	a.YGOProDB = &data.CardDB{Profile: data.DBProfileYGOPro, BanlistNames: []string{"Classic"}}
	a.Servers.Set([]data.ServerConfig{
		{Name: "EDO", Protocol: "edopro"},
		{Name: "Srv", Protocol: "srvpro"},
	})

	var cfg DuelLaunchConfig
	a.OnLaunchDuel = func(c DuelLaunchConfig) { cfg = c }

	// Override to Fluorohydride (YGOPro) even when an EDOPro server is selected.
	a.SelectedServer.Set(0)
	a.OnlineCore.Set(onlineCoreYGO)
	a.launchSelectedServerRoom(1, "", "override-ygo", nil)
	if cfg.Core != duel.CoreYGOPro || a.serverDB() != a.YGOProDB || a.serverBanlists()[0] != "Classic" {
		t.Fatalf("expected YGOPro override on EDOPro server, got core=%v banlists=%v", cfg.Core, a.serverBanlists())
	}

	// Override to EDOPro (ocgcore64) even when a SrvPro server is selected.
	a.SelectedServer.Set(1)
	a.OnlineCore.Set(onlineCoreEDO)
	a.launchSelectedServerRoom(0, "M#123", "override-edo", nil)
	if cfg.Core != duel.CoreEDOPro || a.serverDB() != a.DB || a.serverBanlists()[0] != "Ignis" {
		t.Fatalf("expected EDOPro override on SrvPro server, got core=%v banlists=%v", cfg.Core, a.serverBanlists())
	}

	// Local hosted room (ygopro-room.exe) still uses CoreYGOPro regardless of remote override.
	a.YGOProDB.Banlists = []*data.Banlist{{Name: data.January2027OCG}}
	a.startLocalRoom()
	if cfg.Core != duel.CoreYGOPro || cfg.LocalRoom == nil {
		t.Fatalf("local hosted room must remain CoreYGOPro, got %+v", cfg)
	}

	// Persist online_core in system.conf and verify round-trip.
	a.Config.OnlineCore = onlineCoreConfigKey(onlineCoreEDO)
	if err := a.Config.Save(); err != nil {
		t.Fatalf("save config: %v", err)
	}
	reloaded := data.LoadSystemConfig(root)
	if reloaded.OnlineCore != "edopro" {
		t.Fatalf("reloaded OnlineCore = %q, want edopro", reloaded.OnlineCore)
	}

	// Startup regression guard: applyLoadedDB with SrvPro preset rooms must not trigger a synchronous YGOProDB load.
	a.OnlineCore.Set(onlineCoreAuto)
	a.SelectedServer.Set(1)
	a.YGOProDB = nil
	a.Rooms.Set([]data.RoomInfo{{IsPreset: true, Mode: "Match", Banlist: "Standard"}})
	a.applyLoadedDB(a.DB)
	if a.YGOProDB != nil {
		t.Fatal("applyLoadedDB unexpectedly loaded YGOProDB synchronously for SrvPro preset rooms")
	}
}

func TestSoloTowerAndQuickMatchBlockRushVsStandardOCGTCG(t *testing.T) {
	root := t.TempDir()
	if _, err := data.EnsureRushStarterDecks(root); err != nil {
		t.Fatal(err)
	}
	ocgMain := make([]uint32, 40)
	for i := range ocgMain {
		ocgMain[i] = 89631139
	}
	ocgDeck := &data.Deck{
		Name: "BlueEyes",
		Path: filepath.Join(data.DeckDir(root), "BlueEyes.ydk"),
		Main: ocgMain,
	}
	if err := data.SaveDeck(ocgDeck); err != nil {
		t.Fatal(err)
	}

	a := NewApp(root, nil)
	a.Art.SetAllowNetwork(false)
	launched := 0
	a.OnLaunchDuel = func(DuelLaunchConfig) { launched++ }

	// 1. Rush player deck cannot start an OCG Solo Duel.
	a.SoloFormat.Set("ocg")
	a.SoloPlayerDeck.Set("[Rush Starter] Sevens Road Spellcasters")
	a.SoloBotMode.Set("Deck File")
	a.SoloBotDeck.Set("BlueEyes")
	a.startSoloDuel()
	if launched != 0 || a.SoloStatus.Get() == "" {
		t.Fatalf("expected Rush vs OCG Solo Duel to be blocked (launched=%d status=%q)", launched, a.SoloStatus.Get())
	}

	// 2. OCG player deck cannot fight a Rush opponent deck in OCG Solo Duel.
	a.SoloPlayerDeck.Set("BlueEyes")
	a.SoloBotDeck.Set("[Rush Starter] Sevens Road Spellcasters")
	a.startSoloDuel()
	if launched != 0 || a.SoloStatus.Get() == "" {
		t.Fatalf("expected OCG vs Rush Solo Duel to be blocked (launched=%d status=%q)", launched, a.SoloStatus.Get())
	}

	// 3. Rush format rejects an OCG opponent deck file or OCG Meta Rival.
	a.SoloFormat.Set("rush")
	a.SoloPlayerDeck.Set("[Rush Starter] Sevens Road Spellcasters")
	a.SoloBotMode.Set("Deck File")
	a.SoloBotDeck.Set("BlueEyes")
	a.startSoloDuel()
	if launched != 0 || a.SoloStatus.Get() == "" {
		t.Fatalf("expected Rush format vs OCG Deck File to be blocked (launched=%d status=%q)", launched, a.SoloStatus.Get())
	}
	a.SoloBotMode.Set("Meta Rival")
	a.SoloMetaRival.Set("Blue-Eyes (Auto-Build)")
	a.startSoloDuel()
	if launched != 0 || a.SoloStatus.Get() == "" {
		t.Fatalf("expected Rush format vs OCG Meta Rival to be blocked (launched=%d status=%q)", launched, a.SoloStatus.Get())
	}

	// 4. Random opponent pool strictly separates Rush and OCG decks.
	a.SoloFormat.Set("rush")
	for i := 0; i < 15; i++ {
		p, arch, _, inline := a.pickRandomSoloOpponent()
		if arch != "" {
			t.Fatalf("Rush Random rolled OCG archetype %q", arch)
		}
		d := inline
		if d == nil && p != "" {
			d, _ = data.LoadDeck(p)
		}
		if d == nil || !data.IsRushDeck(d, nil) {
			t.Fatalf("Rush Random rolled non-Rush deck: path=%q deck=%+v", p, d)
		}
	}
	a.SoloFormat.Set("ocg")
	for i := 0; i < 25; i++ {
		p, _, _, inline := a.pickRandomSoloOpponent()
		if inline != nil && data.HasRushCards(inline, nil) {
			t.Fatal("OCG Random rolled Rush inline deck")
		}
		if p != "" {
			if d, err := data.LoadDeck(p); err == nil && data.HasRushCards(d, nil) {
				t.Fatalf("OCG Random rolled Rush deck %q", p)
			}
		}
	}

	// 5. Rush deck cannot enter OCG/TCG PvE Tower or Quick Match.
	a.SoloPlayerDeck.Set("[Rush Starter] Sevens Road Spellcasters")
	a.SoloFormat.Set("rush")
	a.launchPvETowerFloor(data.DefaultPvETowerFloors()[0])
	if launched != 0 {
		t.Fatal("expected Rush deck to be blocked from PvE Tower")
	}

	rushDeck, err := data.LoadDeck(filepath.Join(data.DeckDir(root), "[Rush Starter] Sevens Road Spellcasters.ydk"))
	if err != nil {
		t.Fatal(err)
	}
	a.CurrentDeck.Set(rushDeck)
	a.QuickMatchFormat.Set(data.MatchFormatOCG)
	a.startQuickMatch(nil)
	if a.QuickMatchSearching.Get() {
		t.Fatal("expected Rush deck to be blocked from OCG Quick Match")
	}

	// 6. Valid Rush vs Rush Solo Duel launches cleanly.
	a.SoloFormat.Set("rush")
	a.SoloPlayerDeck.Set("[Rush Starter] Sevens Road Spellcasters")
	a.SoloBotMode.Set("Deck File")
	a.SoloBotDeck.Set("[Rush Starter] Dragias Dragons")
	a.startSoloDuel()
	if launched != 1 {
		t.Fatalf("expected valid Rush vs Rush duel to launch, launched=%d status=%q", launched, a.SoloStatus.Get())
	}
}
