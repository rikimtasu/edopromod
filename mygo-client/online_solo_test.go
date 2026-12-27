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
	for _, tab := range []views.NavTab{views.TabHome, views.TabServers, views.TabSolo, views.TabReplays} {
		a.ActiveTab.Set(tab)
		tr.Resize(1280, 800)
		shot(string(tab))
		if tab == views.TabServers {
			a.HostOpen.Set(true)
			shot("host-ygo")
			if !tr.HasExactText(data.January2027OCG) || !tr.HasExactText("Match (Bo3)") || !tr.HasExactText("This PC · Fluorohydride (YGOPro)") {
				t.Error("missing default match options")
			}
			tr.Resize(390, 844)
			shot("host-ygo-compact")
			if r, ok := tr.Find(a.T("host.create_room")); !ok || r.Y+r.H > 844 || r.X+r.W > 390 {
				t.Errorf("host button clipped: %v", r)
			}
			a.HostOpen.Set(false)
		}
		if tab == views.TabSolo {
			if !tr.HasExactText("Fluorohydride (YGOPro)") {
				t.Error("default core missing from Solo selector")
			}
			if err := tr.Click("N/A (Unlimited)"); err != nil {
				t.Fatal(err)
			}
			tr.Frame()
			if err := tr.Click(data.January2027OCG); err != nil {
				t.Fatal(err)
			}
			shot("solo-january")
			if a.SoloBanlist.Get() != data.January2027OCG {
				t.Fatal("banlist dropdown failed")
			}
		}
		tr.Resize(390, 844)
		shot(string(tab) + "-compact")
		if tab == views.TabHome {
			for _, key := range []string{"home.online", "home.duel", "home.decks", "home.replays"} {
				r, ok := tr.Find(a.T(key))
				if !ok || r.X < 0 || r.X+r.W > 390 || r.Y+r.H > 844 {
					t.Errorf("compact %s out of view: %v", key, r)
				}
			}
			if err := tr.Click(a.T("home.duel")); err != nil || a.ActiveTab.Get() != views.TabSolo {
				t.Fatalf("Solo shortcut: %v, tab %v", err, a.ActiveTab.Get())
			}
		}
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
	tr.Resize(390, 844)
	a.SetAutoRPS.Set(false)
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptRPS, OpeningRPS: true, Title: "Rock · Paper · Scissors"}
	dc.Version.Set(dc.Version.Get() + 1)
	shot("rps-compact")
	for i, key := range []string{"duel.rock", "duel.paper", "duel.scissors"} {
		r, ok := tr.Find(fmt.Sprintf("[%d] %s", i+1, a.T(key)))
		if !ok || r.X < 0 || r.X+r.W > 390 || r.Y < 0 || r.Y+r.H > 844 {
			t.Errorf("RPS button %s: %v", key, r)
		}
	}
	st.ActivePrompt = duel.Prompt{}
	st.ApplyMessage(duel.MsgTossDice, []byte{1, 1, 6}, false)
	st.ApplyMessage(duel.MsgTossDice, []byte{0, 5, 1, 2, 3, 4, 5}, false)
	st.LastDiceAt = time.Now().Add(-time.Second)
	dc.Version.Set(dc.Version.Get() + 1)
	shot("dice-compact")
	if !tr.HasExactText("Rival rolled 6\nPlayer rolled 1, 2, 3, 4, 5") {
		t.Error("paired dice results missing")
	}
	st.LastDiceAt = time.Time{}
	st.Turn = 0
	st.ApplyMessage(duel.MsgWin, []byte{0, 0x10}, false)
	dc.Version.Set(dc.Version.Get() + 1)
	shot("exodia-compact")
	if r, ok := tr.Find("Exodia the Forbidden One"); !ok || r.X < 0 || r.X+r.W > 390 || r.Y < 0 || r.Y+r.H > 844 {
		t.Errorf("Exodia reason out of view: %v", r)
	}
	tr.Resize(1280, 800)
	shot("exodia")
}
