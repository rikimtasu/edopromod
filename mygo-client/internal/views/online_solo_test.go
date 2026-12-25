package views

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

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
	for _, tc := range []struct{ mode, arch string }{{"Deck File", ""}, {"AI Auto-Build", "Blue-Eyes"}, {"Meta Rival", "Maliss"}} {
		a.DuelActive.Set(false)
		cfg = DuelLaunchConfig{}
		a.SoloBotMode.Set(tc.mode)
		a.startSoloDuel()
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
	jobs := make(chan func(), 12)
	a.Dispatch = func(f func()) { jobs <- f }
	next := func() func() {
		t.Helper()
		select {
		case f := <-jobs:
			return f
		case <-time.After(3 * time.Second):
			t.Fatal("room request did not finish")
			return nil
		}
	}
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
