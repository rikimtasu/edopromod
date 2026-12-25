package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/views"
	"github.com/egoist/mygo/ui"
)

// Offline visual fixtures: no public chat messages, live player names, or
// simulated latency measurements are included in the captures.
func TestOnlineSoloScreens(t *testing.T) {
	a := views.NewApp(data.ResolveRuntimeRoot(), nil)
	a.Art.SetAllowNetwork(false)
	a.LoadSync()
	a.SetShowFPS.Set(false)
	a.Servers.Set(data.LoadServers(a.Root))
	dc := views.AttachDuelController(a)
	out := filepath.Join("..", "build", "mygo_shots", "online-solo")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	tr := ui.NewTester(a.View, 1280, 800)
	defer tr.Close()
	shot := func(name string) { tr.Advance(220 * time.Millisecond); saveShot(t, tr, out, name+".png") }
	for _, tab := range []views.NavTab{views.TabServers, views.TabSolo} {
		a.ActiveTab.Set(tab)
		tr.Resize(1280, 800)
		shot(string(tab))
		tr.Resize(390, 844)
		shot(string(tab) + "-compact")
	}
	st := duel.NewDuelState(a.GetDB(), "Practice room", "Player", "Rival", 8000)
	st.IsOnline = true
	st.Phase, st.Turn = duel.PhaseMain1, 1
	dc.Session = &duel.Session{Mode: "online", State: st, Lobby: duel.LobbyState{InLobby: true, PlayerCount: 2, SelfSlot: 0, IsHost: true, Players: [6]string{"Player", "Rival"}, Ready: [6]bool{false, true}, StatusText: "Waiting for players", RoomID: 2345}}
	a.DuelActive.Set(true)
	a.ActiveTab.Set(views.TabDuel)
	for i := range 12 {
		st.Chat = append(st.Chat, duel.ChatMessage{Sender: "System", Text: fmt.Sprintf("Practice round %d", i+1)})
	}
	st.Chat = append(st.Chat, duel.ChatMessage{Sender: "Rival", Text: "Ready for a rematch?"}, duel.ChatMessage{Sender: "Player", Text: "Yes, let me switch decks first."}, duel.ChatMessage{Sender: "Rival", Text: "Good luck, have fun!"})
	dc.Version.Set(dc.Version.Get() + 1)
	for _, size := range []struct {
		w, h   float32
		suffix string
	}{{390, 844, "-compact"}, {1280, 800, ""}} {
		tr.Resize(size.w, size.h)
		shot("lobby" + size.suffix)
		if r, ok := tr.Find("Good luck, have fun!"); !ok || r.Y < 0 || r.Y+r.H > size.h {
			t.Errorf("latest chat entry out of view: %v", r)
		}
	}
	dc.Session.Lobby.InLobby = false
	dc.Version.Set(dc.Version.Get() + 1)
	shot("chat")
	if !tr.HasExactText("Good luck, have fun!") {
		t.Error("last message missing from duel chat")
	}
}
