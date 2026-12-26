package duel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestHostedYGOProMatch(t *testing.T) {
	root, _ := filepath.Abs("../../../build/gframe")
	if _, err := os.Stat(filepath.Join(root, "profiles", "ygopro", "ygopro-room.exe")); err != nil {
		t.Skip("build the Fluorohydride profile to test hosting")
	}
	if os.Getenv("EDOPROMOD_TEST_LIVE_PROFILE") == "1" {
		status, err := SyncFluorohydride(t.Context(), root, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(status)
	}
	db, err := data.LoadCardDBWithProfile(root, "English", data.DBProfileYGOPro)
	if err != nil {
		t.Fatal(err)
	}
	deck := &data.Deck{Name: "Test"}
	for _, card := range db.Sorted {
		if card.OT&1 != 0 && card.Type == data.TypeMonster|data.TypeNormal && card.Level() <= 4 && card.Alias == 0 && db.FindBanlist(data.January2027OCG).LimitOf(card) == 3 {
			deck.Main = append(deck.Main, card.ID)
			if len(deck.Main) == 40 {
				break
			}
		}
	}
	if len(deck.Main) != 40 {
		t.Fatal("test database lacks normal monsters")
	}
	wake := make(chan struct{}, 1)
	changed := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	wait := func(s *Session, label string, ready func() bool) {
		t.Helper()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			s.mu.Lock()
			ok := ready()
			s.mu.Unlock()
			if ok {
				return
			}
			select {
			case <-wake:
			case <-timer.C:
				s.mu.Lock()
				defer s.mu.Unlock()
				t.Fatalf("%s: lobby=%+v, banner=%s, prompt=%d", label, s.Lobby, s.State.LastBanner, s.State.ActivePrompt.Kind)
			}
		}
	}
	options := HostedRoomOptions{Password: "Game42", Banlist: data.January2027OCG}
	host, err := StartHostedRoom(root, db, options, "Alice", deck, changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	wait(host, "owner", func() bool { return host.Lobby.IsHost && host.Lobby.IsMatch })
	wrong, err := StartOnline(db, "wrong pass", "127.0.0.1", host.HostedPort, 0, "wrong", true, "Test", deck, changed, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	wait(wrong, "wrong password", func() bool {
		return strings.Contains(wrong.State.LastBanner, "password") || strings.Contains(wrong.Lobby.StatusText, "password")
	})
	wrong.Close()
	bad := deck.Clone()
	bad.Main[0] = 94145021 // Droll & Lock Bird: forbidden starting January 2027
	guest, err := StartOnline(db, "guest", "127.0.0.1", host.HostedPort, 0, options.Password, true, "Bob", bad, changed, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()
	wait(guest, "guest", func() bool { return guest.Lobby.SelfSlot == 1 })
	wait(guest, "forbidden card rejection", func() bool { return guest.Lobby.DeckErrorCard == 94145021 })
	guest.LobbyUpdateDeck(deck)
	wait(host, "both ready", func() bool { return host.Lobby.Ready[0] && host.Lobby.Ready[1] })
	host.LobbyStartDuel()
	wait(host, "host RPS", func() bool { return host.State.ActivePrompt.Kind == PromptRPS })
	wait(guest, "guest RPS", func() bool { return guest.State.ActivePrompt.Kind == PromptRPS })
	host.SendRPS(2)
	guest.SendRPS(1)
	wait(host, "choose order", func() bool { return host.State.ActivePrompt.Kind == PromptSelectTP })
	host.SendTP(true)
	wait(host, "main phase", func() bool { return host.State.ActivePrompt.Kind == PromptIdleCmd })
	guest.Surrender()
	wait(host, "side decking", func() bool { return host.Lobby.SideDecking })
	wait(guest, "guest side decking", func() bool { return guest.Lobby.SideDecking })
	host.LobbyUpdateDeck(deck)
	guest.LobbyUpdateDeck(deck)
	wait(guest, "game two choice", func() bool { return guest.State.ActivePrompt.Kind == PromptSelectTP })
	guest.SendTP(true)
	wait(guest, "game two", func() bool { return guest.State.ActivePrompt.Kind == PromptIdleCmd })
	guest.Surrender()
	wait(host, "match end", func() bool { return host.Lobby.MatchEnded })
}
