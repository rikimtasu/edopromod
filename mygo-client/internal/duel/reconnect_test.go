package duel

import (
	"errors"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestReconnectResumableGuards(t *testing.T) {
	deck := &data.Deck{Name: "G1", Main: []uint32{14558127, 23434538}}
	makeSess := func() *Session {
		st := NewDuelState(nil, "Online", "P1", "P2", 8000)
		st.IsOnline = true
		st.Turn = 2
		return &Session{
			Mode:   "online",
			State:  st,
			stopCh: make(chan struct{}),
			Lobby:  LobbyState{InLobby: false, SelfSlot: 0},
			reconnectCfg: &OnlineReconnectConfig{
				Host:        "127.0.0.1",
				Port:        7911,
				PlayerName:  "P1",
				InitialDeck: deck.Clone(),
				MaxAttempts: 3,
				BaseBackoff: 10 * time.Millisecond,
			},
		}
	}

	s := makeSess()
	if !s.ResumableMidDuel() || !s.CanReconnectMidDuel() {
		t.Fatal("expected active 1v1 online duel to be resumable")
	}

	// Still in lobby -> not mid-duel resumable
	s.Lobby.InLobby = true
	if s.ResumableMidDuel() {
		t.Fatal("expected lobby session NOT to be mid-duel resumable")
	}
	s.Lobby.InLobby = false

	// Observer (SelfSlot == 7) -> not resumable
	s.Lobby.SelfSlot = 7
	if s.ResumableMidDuel() {
		t.Fatal("expected observer session NOT to be mid-duel resumable")
	}
	s.Lobby.SelfSlot = 0

	// Tag duel -> not resumable
	s.Lobby.IsTag = true
	if s.ResumableMidDuel() {
		t.Fatal("expected tag duel NOT to be mid-duel resumable")
	}
	s.Lobby.IsTag = false

	// Finished duel -> not resumable
	s.State.Winner = 0
	if s.ResumableMidDuel() {
		t.Fatal("expected finished duel NOT to be mid-duel resumable")
	}
}

func TestInterruptOnlineTransportPreservesStateAndExpiresPrompt(t *testing.T) {
	st := NewDuelState(nil, "Online", "P1", "P2", 8000)
	st.IsOnline = true
	st.Turn = 3
	st.LP = [2]int{6200, 4800}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Player: 0}
	st.AddLog("Turn 3 action")

	s := &Session{
		Mode:   "online",
		State:  st,
		stopCh: make(chan struct{}),
		Lobby:  LobbyState{InLobby: false},
		reconnectCfg: &OnlineReconnectConfig{
			Host:        "127.0.0.1",
			Port:        7911,
			PlayerName:  "P1",
			InitialDeck: &data.Deck{Main: []uint32{14558127}},
			MaxAttempts: 2,
			BaseBackoff: 5 * time.Second,
		},
	}

	// Auth error should NOT trigger auto-reconnect, but still expires stale prompt and preserves board state.
	s.InterruptOnlineTransport(errors.New("invalid password"))
	if !s.State.Disconnected || s.State.CanAutoReconnect {
		t.Fatalf("expected Disconnected=true, CanAutoReconnect=false, got %v/%v", s.State.Disconnected, s.State.CanAutoReconnect)
	}
	if s.State.ActivePrompt.Kind != PromptNone {
		t.Fatalf("expected stale ActivePrompt to be cleared on transport interrupt, got %v", s.State.ActivePrompt.Kind)
	}
	if s.State.LastPrompt.Kind != PromptSelectChain {
		t.Fatalf("expected stale prompt archived in LastPrompt, got %v", s.State.LastPrompt.Kind)
	}
	if s.State.Turn != 3 || s.State.LP[0] != 6200 || s.State.LP[1] != 4800 {
		t.Fatalf("expected DuelState preserved across transport drop, got turn=%d lp=%v", s.State.Turn, s.State.LP)
	}
	phase, _, _ := s.ReconnectPhaseSnapshot()
	if phase != ReconnectInterrupted {
		t.Fatalf("expected ReconnectInterrupted, got %v", phase)
	}
}

func TestReconnectOnlineInPlaceSwapUsesInitialDeckAndAbortsOldTransport(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var accepted atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 512)
				for {
					_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
					if _, rErr := c.Read(buf); rErr != nil {
						return
					}
				}
			}(conn)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	g1Deck := &data.Deck{Name: "G1", Main: []uint32{14558127, 23434538}}
	sidedDeck := &data.Deck{Name: "Sided", Main: []uint32{27204311}}

	st := NewDuelState(nil, "Online", "Playmaker", "Rival", 8000)
	st.IsOnline = true
	st.Turn = 4
	st.LP = [2]int{5500, 3200}

	var seenDeck *data.Deck
	var swapped atomic.Bool

	s := &Session{
		Mode:         "online",
		State:        st,
		stopCh:       make(chan struct{}),
		ActiveDeck:   sidedDeck,
		BaseDeck:     g1Deck.Clone(),
		disconnected: true,
		Lobby:        LobbyState{InLobby: false, RoomID: 42},
		reconnectCfg: &OnlineReconnectConfig{
			Host:        host,
			Port:        port,
			IsSrvPro:    true,
			PlayerName:  "Playmaker",
			InitialDeck: g1Deck.Clone(),
			MaxAttempts: 3,
			BaseBackoff: 10 * time.Millisecond,
		},
	}
	s.State.Disconnected = true
	s.reconnectFactory = func(cfg OnlineReconnectConfig) (*NetClient, func(*NetClient)) {
		seenDeck = cfg.InitialDeck.Clone()
		cand := &NetClient{
			Host:     cfg.Host,
			Port:     cfg.Port,
			IsSrvPro: cfg.IsSrvPro,
			Name:     cfg.PlayerName,
			Deck:     cfg.InitialDeck.Clone(),
		}
		return cand, func(_ *NetClient) {
			swapped.Store(true)
		}
	}

	if err := s.ReconnectOnline(); err != nil {
		t.Fatalf("ReconnectOnline failed: %v", err)
	}
	defer func() {
		if s.netCli != nil {
			s.netCli.Abort()
		}
	}()

	if accepted.Load() < 1 || !swapped.Load() {
		t.Fatalf("expected live TCP reconnect and swap callback, accepted=%d swapped=%v", accepted.Load(), swapped.Load())
	}
	if seenDeck == nil || len(seenDeck.Main) != 2 || seenDeck.Main[0] != 14558127 {
		t.Fatalf("expected reconnect to submit frozen G1 InitialDeck, got %+v", seenDeck)
	}
	if s.State.Disconnected || s.State.Reconnecting {
		t.Fatalf("expected Disconnected=false Reconnecting=false after swap, got %v/%v", s.State.Disconnected, s.State.Reconnecting)
	}
	if s.State.Turn != 4 || s.State.LP[0] != 5500 {
		t.Fatalf("expected in-place DuelState preserved after reconnect, got turn=%d lp=%v", s.State.Turn, s.State.LP)
	}
	phase, _, _ := s.ReconnectPhaseSnapshot()
	if phase != ReconnectResuming {
		t.Fatalf("expected ReconnectResuming immediately after swap, got %v", phase)
	}
}
