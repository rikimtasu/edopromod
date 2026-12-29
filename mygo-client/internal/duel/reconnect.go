package duel

import (
	"fmt"
	"time"

	"edopromod/mygo-client/internal/data"
)

// ReconnectPhase tracks the lifecycle of mid-duel online transport recovery.
// Inspired by srds-labs/SideraYGO's duel_reconnect.cpp: separates transport drops
// from duel termination, freezes G1 deck identity, and swaps in a fresh NetClient
// without sending CTOS_LEAVE_GAME or losing DuelState history.
type ReconnectPhase int

const (
	ReconnectIdle ReconnectPhase = iota
	ReconnectInterrupted
	ReconnectConnecting
	ReconnectResuming
	ReconnectFailed
)

func (p ReconnectPhase) String() string {
	switch p {
	case ReconnectInterrupted:
		return "interrupted"
	case ReconnectConnecting:
		return "connecting"
	case ReconnectResuming:
		return "resuming"
	case ReconnectFailed:
		return "failed"
	default:
		return "idle"
	}
}

// OnlineReconnectConfig captures the immutable room and Game-1 deck identity needed
// to reclaim an active online duel seat after a transport interruption.
type OnlineReconnectConfig struct {
	Host          string
	Port          int
	GameID        uint32
	Pass          string
	IsSrvPro      bool
	SrvProVersion uint16
	PlayerName    string
	InitialDeck   *data.Deck
	MaxAttempts   int
	BaseBackoff   time.Duration
}

// ResumableMidDuel reports whether this session is an active, unfinished 1v1 player duel
// eligible for non-destructive mid-duel transport reconnection (matching SideraYGO's resumable()).
func (s *Session) ResumableMidDuel() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumableMidDuelLocked()
}

func (s *Session) resumableMidDuelLocked() bool {
	if s.closed || s.Mode != "online" || s.State == nil || !s.State.IsOnline {
		return false
	}
	if s.Lobby.InLobby || s.Lobby.SelfSlot == 7 || s.Lobby.IsTag || s.Lobby.SideDecking {
		return false
	}
	if s.State.Turn <= 0 || s.State.Winner >= 0 {
		return false
	}
	if s.reconnectCfg == nil || s.reconnectCfg.Host == "" || s.reconnectCfg.Port <= 0 {
		return false
	}
	if s.reconnectCfg.InitialDeck == nil || len(s.reconnectCfg.InitialDeck.Main) == 0 {
		return false
	}
	return true
}

// CanReconnectMidDuel reports whether a new mid-duel reconnect attempt can be initiated now.
func (s *Session) CanReconnectMidDuel() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.canReconnectMidDuelLocked()
}

func (s *Session) canReconnectMidDuelLocked() bool {
	if !s.resumableMidDuelLocked() {
		return false
	}
	return s.reconnectPhase != ReconnectConnecting && s.reconnectPhase != ReconnectResuming
}

// ReconnectPhaseSnapshot returns the current reconnect phase, attempt, and max attempts.
func (s *Session) ReconnectPhaseSnapshot() (phase ReconnectPhase, attempt, maxAttempts int) {
	if s == nil {
		return ReconnectIdle, 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	maxA := 3
	if s.reconnectCfg != nil && s.reconnectCfg.MaxAttempts > 0 {
		maxA = s.reconnectCfg.MaxAttempts
	}
	return s.reconnectPhase, s.reconnectAttempt, maxA
}

// InterruptOnlineTransport transitions an online session into an interrupted-transport state
// without ending the duel, clearing stale pending prompts while preserving DuelState, Turn,
// LP, Duel Log, and OpponentSeen history.
func (s *Session) InterruptOnlineTransport(err error) {
	if s == nil || s.State == nil {
		return
	}
	reason, human, canAuto := ClassifyNetError(err)
	errText := ""
	if err != nil {
		errText = err.Error()
	}

	var shouldAuto bool
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.disconnected = true
	s.State.Disconnected = true
	s.State.NetStalled = false
	s.State.NetStallSec = 0
	s.State.DisconnectReason = reason
	s.State.CanAutoReconnect = canAuto
	s.State.LastBanner = "Disconnected: " + human
	s.Lobby.StatusText = s.State.LastBanner
	// Expire any stale prompt so the user cannot submit a response against a dead socket.
	if s.State.ActivePrompt.Kind != PromptNone {
		s.State.LastPrompt = s.State.ActivePrompt
		s.State.ActivePrompt = Prompt{Kind: PromptNone}
	}
	if errText != "" {
		s.State.AddLog("Network (" + reason + "): " + errText)
	}
	s.reconnectPhase = ReconnectInterrupted
	shouldAuto = canAuto && s.resumableMidDuelLocked() && !s.autoReconnectRunning
	if shouldAuto {
		s.autoReconnectRunning = true
	}
	cb := s.onChange
	s.mu.Unlock()

	if cb != nil {
		cb()
	}
	if shouldAuto {
		go s.runAutoReconnectLoop()
	}
}

// ReconnectOnline opens a fresh NetClient using the frozen room credentials & G1 InitialDeck,
// swaps it in place without sending CTOS_LEAVE_GAME on the broken transport, and lets the
// server's MSG_START / MSG_RELOAD_FIELD stream resync the existing DuelState seamlessly.
func (s *Session) ReconnectOnline() error {
	if s == nil {
		return fmt.Errorf("session is nil")
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("session closed")
	}
	if !s.canReconnectMidDuelLocked() {
		s.mu.Unlock()
		return fmt.Errorf("session is not eligible for mid-duel reconnect")
	}
	cfg := *s.reconnectCfg
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	if !cfg.IsSrvPro && cfg.GameID == 0 && s.Lobby.RoomID != 0 {
		cfg.GameID = s.Lobby.RoomID
	}
	factory := s.reconnectFactory
	if factory == nil {
		s.mu.Unlock()
		return fmt.Errorf("reconnect transport factory unavailable")
	}
	s.reconnectPhase = ReconnectConnecting
	s.reconnectAttempt++
	attempt := s.reconnectAttempt
	s.State.Reconnecting = true
	s.State.ReconnectAttempt = attempt
	s.State.ReconnectMax = cfg.MaxAttempts
	s.State.LastBanner = fmt.Sprintf("Reconnecting (%d/%d)...", attempt, cfg.MaxAttempts)
	cb := s.onChange
	s.mu.Unlock()

	if cb != nil {
		cb()
	}

	candidate, onSwap := factory(cfg)
	if candidate == nil {
		s.markReconnectFailed(fmt.Errorf("failed to construct reconnect client"))
		return fmt.Errorf("failed to construct reconnect client")
	}
	if err := candidate.Connect(); err != nil {
		candidate.Abort()
		s.markReconnectFailed(err)
		return err
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		candidate.Abort()
		return fmt.Errorf("session closed during reconnect")
	}
	oldCli := s.netCli
	s.netCli = candidate
	s.disconnected = false
	s.reconnectPhase = ReconnectResuming
	s.reconnectAttempt = 0
	s.State.Disconnected = false
	s.State.Reconnecting = false
	s.State.ReconnectAttempt = 0
	s.State.DisconnectReason = ""
	s.State.NetStalled = false
	s.State.NetStallSec = 0
	s.State.NetRTTMs = candidate.RTTMs()
	s.State.NetJitterMs = candidate.JitterMs()
	s.State.NetQuality = NetQuality(s.State.NetRTTMs, false)
	s.State.NetTransport = candidate.Transport()
	s.State.LastBanner = "Reconnected — resyncing duel..."
	s.State.AddLog("Reconnected to online duel seat")
	cb = s.onChange
	s.mu.Unlock()

	// Abort the dead previous transport WITHOUT sending CTOS_LEAVE_GAME.
	if oldCli != nil {
		oldCli.Abort()
	}
	if onSwap != nil {
		onSwap(candidate)
	}
	if cb != nil {
		cb()
	}
	return nil
}

func (s *Session) markReconnectFailed(err error) {
	s.mu.Lock()
	if !s.closed && s.State != nil {
		s.reconnectPhase = ReconnectFailed
		s.State.Reconnecting = false
		s.State.Disconnected = true
		if err != nil {
			s.State.LastBanner = "Reconnect failed: " + err.Error()
			s.State.AddLog("Reconnect failed: " + err.Error())
		}
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Session) runAutoReconnectLoop() {
	defer func() {
		s.mu.Lock()
		s.autoReconnectRunning = false
		s.mu.Unlock()
	}()

	s.mu.Lock()
	maxAttempts := 3
	baseBackoff := 1500 * time.Millisecond
	if s.reconnectCfg != nil {
		if s.reconnectCfg.MaxAttempts > 0 {
			maxAttempts = s.reconnectCfg.MaxAttempts
		}
		if s.reconnectCfg.BaseBackoff > 0 {
			baseBackoff = s.reconnectCfg.BaseBackoff
		}
	}
	stopCh := s.stopCh
	s.mu.Unlock()

	delay := baseBackoff
	for i := 0; i < maxAttempts; i++ {
		timer := time.NewTimer(delay)
		select {
		case <-stopCh:
			timer.Stop()
			return
		case <-timer.C:
		}
		s.mu.Lock()
		stillNeed := !s.closed && s.disconnected && s.canReconnectMidDuelLocked()
		s.mu.Unlock()
		if !stillNeed {
			return
		}
		if err := s.ReconnectOnline(); err == nil {
			return
		}
		delay *= 2
		if delay > 8*time.Second {
			delay = 8 * time.Second
		}
	}
}
