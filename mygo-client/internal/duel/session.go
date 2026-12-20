package duel

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"path/filepath"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

// Session manages Solo Bot Duels, Online/SrvPro TCP Duels, Deck Hand Tests, Lua Puzzles, and .yrpX Replays.
type Session struct {
	mu       sync.Mutex
	Root     string
	Mode     string // "solo", "online", "handtest", "puzzle", "replay"
	State    *DuelState
	native   *NativeDuel
	netCli   *NetClient
	closed   bool
	onChange func()

	// Chain prompt policy: "auto", "on", "off"
	ChainMode string

	// Replay recording (all local & online game packets)
	Recorded       []RawPacket
	AutoSaveReplay bool

	// Replay playback state
	ReplayFile   *ReplayFile
	ReplayIdx    int
	ReplayPaused bool
	ReplaySpeed  int // 1, 2, 4
	replayStop   chan struct{}

	// Online Waiting Room & Side Decking state
	Lobby       LobbyState
	ActiveDeck  *data.Deck
}

// StartLocalSolo boots a full MR5 local duel directly on ocgcore.dll with a tactical AI opponent!
func StartLocalSolo(
	root string,
	db *data.CardDB,
	runner *deckopt.Runner,
	title, playerName string,
	playerDeck, botDeck *data.Deck,
	botArchetype, format string,
	startLP int,
	goFirst string,
	onChange func(),
) (*Session, error) {
	core, err := LoadOCGCore(root)
	if err != nil {
		return nil, err
	}

	// If AI Auto-Build bot deck requested and no deck loaded, build one via deckopt.exe
	if botDeck == nil && botArchetype != "" && runner != nil && runner.Available() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res := runner.Run(ctx, deckopt.Request{
			Action:   deckopt.ActionAutoBuild,
			Query:    botArchetype,
			Format:   format,
			MainSize: 40,
			SideSize: 0,
			SimHands: 8,
		})
		cancel()
		if res.Success && res.OutputDeck != nil {
			botDeck = res.OutputDeck
		}
	}
	if botDeck == nil {
		botDeck = playerDeck.Clone()
	}

	st := NewDuelState(db, title, playerName, "EDOPBot", startLP)
	nd, err := core.NewDuel(root, db, uint32(startLP), func(msg string) {
		st.AddLog("[core] " + msg)
	})
	if err != nil {
		return nil, err
	}

	// Assign team 0/1 based on GoFirst preference
	playerTeam := uint8(0)
	botTeam := uint8(1)
	if goFirst == "second" {
		playerTeam = 1
		botTeam = 0
	}
	st.LocalPlayer = int(playerTeam)
	st.DeckCount[0] = len(playerDeck.Main)
	st.ExtraCount[0] = len(playerDeck.Extra)
	st.DeckCount[1] = len(botDeck.Main)
	st.ExtraCount[1] = len(botDeck.Extra)

	nd.AddDeck(playerTeam, playerDeck)
	nd.AddDeck(botTeam, botDeck)
	nd.Start()

	sess := &Session{
		Root:           root,
		Mode:           "solo",
		State:          st,
		native:         nd,
		onChange:       onChange,
		ChainMode:      "auto",
		AutoSaveReplay: true,
	}
	st.AddLog(fmt.Sprintf("Loaded ocgcore.dll · %s (%d/%d) vs EDOPBot (%d/%d)",
		playerDeck.Name, len(playerDeck.Main), len(playerDeck.Extra),
		len(botDeck.Main), len(botDeck.Extra)))
	sess.pumpLocal()
	return sess, nil
}

// StartHandTest launches a vanilla EDOPro Test Hand solitaire session directly on ocgcore64.dll.
// StartHandTestWithOptions runs a configurable solitaire opening-hand test on ocgcore64.dll.
func StartHandTestWithOptions(
	root string,
	db *data.CardDB,
	playerName string,
	deck *data.Deck,
	startLP, startHand int,
	rule string,
	noShuffle bool,
	onChange func(),
) (*Session, error) {
	if deck == nil || len(deck.Main) == 0 {
		return nil, fmt.Errorf("deck is empty")
	}
	core, err := LoadOCGCore(root)
	if err != nil {
		return nil, err
	}
	flags := DUEL_MODE_MR5
	switch rule {
	case "MR4":
		flags = DUEL_MODE_MR4
	case "MR3":
		flags = DUEL_MODE_MR3
	}
	if noShuffle {
		flags |= DUEL_PSEUDO_SHUFFLE
	}
	if startLP <= 0 {
		startLP = 8000
	}
	if startHand <= 0 || startHand > 15 {
		startHand = 5
	}
	st := NewDuelState(db, "Test Hand · "+deck.Name, playerName, "Training Dummy", startLP)
	nd, err := core.NewDuelWithOptions(root, db, flags, uint32(startLP), uint32(startHand), 1, func(msg string) {
		st.AddLog("[core] " + msg)
	})
	if err != nil {
		return nil, err
	}
	st.LocalPlayer = 0
	st.DeckCount[0] = len(deck.Main)
	st.ExtraCount[0] = len(deck.Extra)
	st.DeckCount[1] = len(deck.Main)
	st.ExtraCount[1] = len(deck.Extra)
	nd.AddDeck(0, deck)
	nd.AddDeck(1, deck)
	nd.Start()

	sess := &Session{
		Root:      root,
		Mode:      "handtest",
		State:     st,
		native:    nd,
		onChange:  onChange,
		ChainMode: "auto",
	}
	st.AddLog(fmt.Sprintf("Test Hand started · %s (%d/%d, %d cards)", deck.Name, len(deck.Main), len(deck.Extra), startHand))
	sess.pumpLocal()
	return sess, nil
}

func StartHandTest(
	root string,
	db *data.CardDB,
	playerName string,
	deck *data.Deck,
	noShuffle bool,
	onChange func(),
) (*Session, error) {
	return StartHandTestWithOptions(root, db, playerName, deck, 8000, 5, "MR5", noShuffle, onChange)
}

// StartPuzzle launches a vanilla EDOPro .lua Duel Puzzle natively on ocgcore64.dll!
func StartPuzzle(
	root string,
	db *data.CardDB,
	playerName string,
	puzzle data.PuzzleEntry,
	onChange func(),
) (*Session, error) {
	core, err := LoadOCGCore(root)
	if err != nil {
		return nil, err
	}
	st := NewDuelState(db, "Puzzle · "+puzzle.Name, playerName, "Puzzle AI", 8000)
	if puzzle.Description != "" {
		st.HintBanner = puzzle.Description
	}
	nd, err := core.NewPuzzleDuel(root, db, puzzle.Path, func(msg string) {
		st.AddLog("[puzzle] " + msg)
	})
	if err != nil {
		return nil, err
	}
	st.LocalPlayer = 0
	nd.Start()

	sess := &Session{
		Root:      root,
		Mode:      "puzzle",
		State:     st,
		native:    nd,
		onChange:  onChange,
		ChainMode: "auto",
	}
	st.AddLog("Loaded Puzzle: " + puzzle.Name)
	sess.pumpLocal()
	return sess, nil
}

// StartReplay opens and plays back a vanilla EDOPro .yrpX or legacy .yrp (YRP1) replay file!
func StartReplay(
	root string,
	db *data.CardDB,
	replayPath string,
	onChange func(),
) (*Session, error) {
	rf, err := LoadReplay(replayPath)
	if err != nil {
		return nil, err
	}
	// Synthesize YRP1 packet stream natively on ocgcore64.dll so legacy .yrp replays play with full VFX!
	if rf.IsYRP1 && len(rf.Packets) == 0 && len(rf.Decks) >= 2 {
		if pkts, turns, err := simulateYRP1(root, db, rf); err == nil && len(pkts) > 0 {
			rf.Packets = pkts
			rf.TurnCount = turns
		} else if err != nil {
			return nil, fmt.Errorf("YRP1 simulation failed: %w", err)
		}
	}
	p0, p1 := "Player 1", "Player 2"
	if len(rf.Players) >= 1 && rf.Players[0] != "" {
		p0 = rf.Players[0]
	}
	if len(rf.Players) >= 2 && rf.Players[1] != "" {
		p1 = rf.Players[1]
	}
	startLP := int(rf.StartLP)
	if startLP <= 0 {
		startLP = 8000
	}
	st := NewDuelState(db, "Replay · "+rf.Name, p0, p1, startLP)
	sess := &Session{
		Root:         root,
		Mode:         "replay",
		State:        st,
		onChange:     onChange,
		ReplayFile:   rf,
		ReplayIdx:    0,
		ReplayPaused: false,
		ReplaySpeed:  1,
		replayStop:   make(chan struct{}),
	}
	st.AddLog(fmt.Sprintf("Loaded Replay %s (%d events, %d turns)", rf.Name, len(rf.Packets), rf.TurnCount))
	// Step initial setup packets (Start + opening draws) immediately so board renders populated!
	sess.stepReplaySetupLocked()
	go sess.replayLoop()
	return sess, nil
}

// simulateYRP1 replays a legacy .yrp seed+decks+responses file natively on ocgcore64.dll.
func simulateYRP1(root string, db *data.CardDB, rf *ReplayFile) ([]RawPacket, int, error) {
	core, err := LoadOCGCore(root)
	if err != nil {
		return nil, 0, err
	}
	flags := rf.DuelFlags
	if flags == 0 {
		flags = DUEL_MODE_MR5
	}
	nd, err := core.NewDuelWithSeed(root, db, rf.Seed, flags, rf.StartLP, rf.StartHand, rf.DrawCount, nil)
	if err != nil {
		return nil, 0, err
	}
	defer nd.Close()

	d0 := &data.Deck{Main: rf.Decks[0].Main, Extra: rf.Decks[0].Extra}
	d1 := &data.Deck{Main: rf.Decks[1].Main, Extra: rf.Decks[1].Extra}
	nd.AddDeck(0, d0)
	nd.AddDeck(1, d1)
	nd.Start()

	var packets []RawPacket
	respIdx := 0
	turns := 0
	for iter := 0; iter < 500; iter++ {
		status := nd.Process()
		msgs := nd.PopMessages()
		for _, m := range msgs {
			if m.Type == MsgNewTurn {
				turns++
			}
			packets = append(packets, RawPacket{Type: m.Type, Data: append([]byte(nil), m.Data...)})
		}
		if status == OCG_DUEL_STATUS_END {
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING {
			if respIdx >= len(rf.Responses) {
				break
			}
			nd.SetResponse(rf.Responses[respIdx])
			respIdx++
		}
	}
	return packets, turns, nil
}

func (s *Session) stepReplaySetupLocked() {
	if s.ReplayFile == nil {
		return
	}
	for s.ReplayIdx < len(s.ReplayFile.Packets) && s.ReplayIdx < 12 {
		p := s.ReplayFile.Packets[s.ReplayIdx]
		s.ReplayIdx++
		s.State.ApplyMessage(p.Type, p.Data, false)
		if p.Type == MsgNewPhase && s.State.Phase == PhaseMain1 {
			break
		}
	}
}

func (s *Session) replayLoop() {
	for {
		s.mu.Lock()
		if s.closed || s.ReplayFile == nil {
			s.mu.Unlock()
			return
		}
		paused := s.ReplayPaused
		spd := s.ReplaySpeed
		if spd <= 0 {
			spd = 1
		}
		done := s.ReplayIdx >= len(s.ReplayFile.Packets)
		s.mu.Unlock()

		delay := time.Duration(650/spd) * time.Millisecond
		select {
		case <-s.replayStop:
			return
		case <-time.After(delay):
		}
		if paused || done {
			continue
		}
		s.ReplayStep()
	}
}

// ReplayStep advances one meaningful event in replay playback mode.
func (s *Session) ReplayStep() {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil || s.ReplayIdx >= len(s.ReplayFile.Packets) {
		s.mu.Unlock()
		return
	}
	// Apply packets until a visible game state update occurs
	for steps := 0; steps < 6 && s.ReplayIdx < len(s.ReplayFile.Packets); steps++ {
		p := s.ReplayFile.Packets[s.ReplayIdx]
		s.ReplayIdx++
		s.State.ApplyMessage(p.Type, p.Data, false)
		if p.Type == MsgMove || p.Type == MsgDraw || p.Type == MsgNewPhase || p.Type == MsgNewTurn ||
			p.Type == MsgSummoning || p.Type == MsgSpSummoning || p.Type == MsgAttack || p.Type == MsgDamage ||
			p.Type == MsgChaining || p.Type == MsgWin {
			break
		}
	}
	if s.ReplayIdx >= len(s.ReplayFile.Packets) && s.State.Winner < 0 {
		s.State.LastBanner = "Replay Finished"
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Session) ReplayTogglePause() {
	s.mu.Lock()
	s.ReplayPaused = !s.ReplayPaused
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Session) ReplaySetSpeed(mult int) {
	if mult != 1 && mult != 2 && mult != 4 {
		mult = 1
	}
	s.mu.Lock()
	s.ReplaySpeed = mult
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Session) ReplayRestart() {
	s.mu.Lock()
	if s.ReplayFile == nil {
		s.mu.Unlock()
		return
	}
	st := NewDuelState(s.State.DB, s.State.Title, s.State.PlayerNames[0], s.State.PlayerNames[1], 8000)
	st.OnAudio = s.State.OnAudio
	s.State = st
	s.ReplayIdx = 0
	s.ReplayPaused = false
	s.stepReplaySetupLocked()
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SaveReplay writes the recorded duel packet stream as a vanilla-compatible .yrpX file.
func (s *Session) SaveReplay(name string) (string, error) {
	s.mu.Lock()
	root := s.Root
	p0, p1 := s.State.PlayerNames[0], s.State.PlayerNames[1]
	pkts := append([]RawPacket(nil), s.Recorded...)
	s.mu.Unlock()

	if len(pkts) == 0 {
		return "", fmt.Errorf("no duel events recorded")
	}
	clean := data.SanitizeDeckName(name)
	if clean == "" {
		clean = "Duel_" + time.Now().Format("20060102_150405")
	}
	dest := filepath.Join(ReplayDir(root), clean+".yrpX")
	if err := SaveYRPX(dest, p0, p1, pkts); err != nil {
		return "", err
	}
	return dest, nil
}

// StartOnline connects to a live EDOPro or MyCard/SrvPro TCP server.
func StartOnline(
	db *data.CardDB,
	title, host string,
	port int,
	pass string,
	isSrvPro bool,
	playerName string,
	playerDeck *data.Deck,
	onChange func(),
) (*Session, error) {
	st := NewDuelState(db, title, playerName, "Online Opponent", 8000)
	st.IsOnline = true
	st.CompatMode = isSrvPro
	st.LastBanner = fmt.Sprintf("Connecting to %s:%d (%s)...", host, port, pass)

	sess := &Session{
		Mode:       "online",
		State:      st,
		onChange:   onChange,
		ChainMode:  "auto",
		ActiveDeck: playerDeck.Clone(),
		Lobby: LobbyState{
			InLobby:    true,
			StatusText: fmt.Sprintf("Connecting to %s:%d...", host, port),
		},
	}

	cli := &NetClient{
		Host:     host,
		Port:     port,
		Pass:     pass,
		IsSrvPro: isSrvPro,
		Name:     playerName,
		Deck:     sess.ActiveDeck,
		OnStatus: func(status string) {
			sess.mu.Lock()
			st.LastBanner = status
			sess.Lobby.StatusText = status
			st.AddLog(status)
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnLobby: func(fn func(*LobbyState)) {
			sess.mu.Lock()
			fn(&sess.Lobby)
			// Mirror lobby player names into DuelState names
			if sess.Lobby.Players[0] != "" {
				st.PlayerNames[0] = sess.Lobby.Players[0]
			}
			if sess.Lobby.Players[1] != "" {
				st.PlayerNames[1] = sess.Lobby.Players[1]
			}
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnPlayerJoin: func() {
			sess.mu.Lock()
			st.emitAudio("playerenter", "")
			sess.mu.Unlock()
		},
		OnTimeLimit: func(player uint8, leftSec int) {
			sess.mu.Lock()
			p := st.mapPlayer(player)
			st.TurnTimer[p] = leftSec
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnChat: func(sender, text string) {
			sess.mu.Lock()
			st.Chat = append(st.Chat, ChatMessage{Sender: sender, Text: text})
			if len(st.Chat) > 80 {
				st.Chat = st.Chat[len(st.Chat)-80:]
			}
			st.AddLog(fmt.Sprintf("[%s] %s", sender, text))
			st.emitAudio("chatmessage", "")
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnSelectHand: func() {
			sess.mu.Lock()
			st.ActivePrompt = Prompt{Kind: PromptRPS, Player: st.LocalPlayer, Title: "Rock · Paper · Scissors"}
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnSelectTP: func() {
			sess.mu.Lock()
			st.ActivePrompt = Prompt{Kind: PromptSelectTP, Player: st.LocalPlayer, Title: "You won RPS! Choose turn order:"}
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnError: func(err error) {
			sess.mu.Lock()
			st.LastBanner = "Disconnected: " + err.Error()
			st.AddLog("Network: " + err.Error())
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnGameMsg: func(msgType uint8, payload []byte, compat bool) {
			sess.mu.Lock()
			sess.Recorded = append(sess.Recorded, RawPacket{Type: msgType, Data: append([]byte(nil), payload...)})
			st.ApplyMessage(msgType, payload, compat)
			// Auto-decline optional chains if user set ChainMode == "off"
			if sess.ChainMode == "off" && st.ActivePrompt.Kind == PromptSelectChain && st.ActivePrompt.Cancelable {
				st.ActivePrompt = Prompt{Kind: PromptNone}
				cli := sess.netCli
				sess.mu.Unlock()
				if cli != nil {
					var b [4]byte
					binary.LittleEndian.PutUint32(b[:], ^uint32(0))
					_ = cli.SendResponse(b[:])
				}
				if onChange != nil {
					onChange()
				}
				return
			}
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
	}
	sess.netCli = cli
	if err := cli.Connect(); err != nil {
		st.LastBanner = "Connection failed: " + err.Error()
		st.AddLog(st.LastBanner)
		return sess, err
	}
	return sess, nil
}

// SendInt sends a 32-bit integer response (IdleCmd, BattleCmd, YesNo, EffectYN, Option, Position, Chain).
func (s *Session) SendInt(val int32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(val))
	s.SendBytes(b[:])
}

// SendBytes sends raw response bytes to ocgcore.dll or the online server.
func (s *Session) SendBytes(resp []byte) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.State.SelectedIdxs = map[int]bool{}
	if s.native != nil {
		s.native.SetResponse(resp)
		s.mu.Unlock()
		s.pumpLocal()
		return
	}
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendResponse(resp)
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// SendCardSelection encodes selected card indices in EDOPro/SrvPro wire format.
func (s *Session) SendCardSelection(indices []int, cancel bool) {
	if cancel {
		s.SendInt(-1)
		return
	}
	s.mu.Lock()
	compat := s.State.CompatMode
	s.mu.Unlock()

	if compat {
		buf := make([]byte, 1+len(indices))
		buf[0] = uint8(len(indices))
		for i, idx := range indices {
			buf[1+i] = uint8(idx)
		}
		s.SendBytes(buf)
		return
	}
	// Native ocgcore v11 format: [type=0:i32][count:u32][idx:u32...]
	buf := make([]byte, 8+4*len(indices))
	binary.LittleEndian.PutUint32(buf[0:4], 0)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(indices)))
	for i, idx := range indices {
		binary.LittleEndian.PutUint32(buf[8+i*4:], uint32(idx))
	}
	s.SendBytes(buf)
}

// SendPlaceSelection sends a 3-byte [player, loc, seq] response for MSG_SELECT_PLACE.
func (s *Session) SendPlaceSelection(con int, loc uint32, seq int) {
	s.mu.Lock()
	rawP := uint8(s.State.LocalPlayer)
	if con == 1 {
		rawP ^= 1
	}
	s.mu.Unlock()
	s.SendBytes([]byte{rawP, uint8(loc), uint8(seq)})
}

// SendUnselectCard toggles a card index (or finishes with cancel=true) for MSG_SELECT_UNSELECT_CARD.
func (s *Session) SendUnselectCard(idx int, finish bool) {
	if finish {
		s.SendInt(-1)
		return
	}
	s.SendCardSelection([]int{idx}, false)
}

// SendCounterSelection sends per-card counter removal counts for MSG_SELECT_COUNTER.
func (s *Session) SendCounterSelection(counts []uint16) {
	buf := make([]byte, len(counts)*2)
	for i, c := range counts {
		binary.LittleEndian.PutUint16(buf[i*2:], c)
	}
	s.SendBytes(buf)
}

// SendSortSelection sends a card/chain order for MSG_SORT_CARD / MSG_SORT_CHAIN.
// Passing autoOrder=true sends the vanilla 0xff auto-sort sentinel.
func (s *Session) SendSortSelection(order []int, autoOrder bool) {
	if autoOrder || len(order) == 0 {
		s.SendBytes([]byte{0xff})
		return
	}
	buf := make([]byte, len(order))
	for i, idx := range order {
		buf[i] = uint8(idx)
	}
	s.SendBytes(buf)
}

// SendRPS sends Rock (2) / Scissors (1) / Paper (3) for both online STOC_SELECT_HAND and native MSG_ROCK_PAPER_SCISSORS.
func (s *Session) SendRPS(choice uint8) {
	s.mu.Lock()
	cli := s.netCli
	isNative := s.native != nil
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.mu.Unlock()
	if isNative {
		s.SendInt(int32(choice))
		return
	}
	if cli != nil {
		_ = cli.SendHandResult(choice)
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// SendTP sends Go First (true) or Go Second (false) for online STOC_SELECT_TP.
func (s *Session) SendTP(goFirst bool) {
	s.mu.Lock()
	cli := s.netCli
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendTPResult(goFirst)
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// Lobby helpers for Online Waiting Room & Side Decking.
func (s *Session) LobbySetReady(ready bool) {
	s.mu.Lock()
	cli := s.netCli
	deck := s.ActiveDeck
	s.mu.Unlock()
	if cli == nil {
		return
	}
	if ready {
		if deck != nil {
			_ = cli.SendDeck(deck)
		}
		_ = cli.SendReady()
	} else {
		_ = cli.SendNotReady()
	}
}

func (s *Session) LobbyUpdateDeck(d *data.Deck) {
	if d == nil {
		return
	}
	s.mu.Lock()
	s.ActiveDeck = d.Clone()
	cli := s.netCli
	wasSide := s.Lobby.SideDecking
	if wasSide {
		s.Lobby.SideDecking = false
		s.Lobby.WaitingSide = true
	}
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendDeck(s.ActiveDeck)
	}
	if s.onChange != nil {
		s.onChange()
	}
}

func (s *Session) LobbyStartDuel() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendStart()
	}
}

func (s *Session) LobbyToDuelist() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendToDuelist()
	}
}

func (s *Session) LobbyToObserver() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendToObserver()
	}
}

func (s *Session) LobbyKick(slot uint8) {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendKick(slot)
	}
}

// SendChat sends a chat message in online duels (or logs locally in solo duels).
func (s *Session) SendChat(msg string) {
	if msg == "" {
		return
	}
	s.mu.Lock()
	cli := s.netCli
	s.State.Chat = append(s.State.Chat, ChatMessage{Sender: s.State.PlayerNames[0], Text: msg})
	if len(s.State.Chat) > 80 {
		s.State.Chat = s.State.Chat[len(s.State.Chat)-80:]
	}
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendChat(msg)
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// CycleChainMode switches between Auto -> Hold (On) -> Ignore (Off) like vanilla EDOPro!
func (s *Session) CycleChainMode() string {
	s.mu.Lock()
	switch s.ChainMode {
	case "auto":
		s.ChainMode = "on"
	case "on":
		s.ChainMode = "off"
	default:
		s.ChainMode = "auto"
	}
	m := s.ChainMode
	s.mu.Unlock()
	return m
}

func (s *Session) Surrender() {
	s.mu.Lock()
	if s.netCli != nil {
		_ = s.netCli.SendSurrender()
	}
	s.State.Winner = 1
	s.State.LastBanner = "You surrendered."
	s.State.ActivePrompt = Prompt{Kind: PromptGameOver, Title: "You surrendered."}
	s.State.AddLog("Player surrendered.")
	s.mu.Unlock()
	if s.onChange != nil {
		s.onChange()
	}
}

func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.replayStop != nil {
		close(s.replayStop)
		s.replayStop = nil
	}
	autoSave := s.AutoSaveReplay && s.Mode == "solo" && len(s.Recorded) > 4 && s.Root != ""
	root := s.Root
	p0, p1 := s.State.PlayerNames[0], s.State.PlayerNames[1]
	pkts := append([]RawPacket(nil), s.Recorded...)
	if s.native != nil {
		s.native.Close()
		s.native = nil
	}
	if s.netCli != nil {
		s.netCli.Close()
		s.netCli = nil
	}
	s.mu.Unlock()

	if autoSave {
		_ = SaveYRPX(filepath.Join(ReplayDir(root), "_LastReplay.yrpX"), p0, p1, pkts)
	}
}

// pumpLocal steps ocgcore.dll until either the human player (LocalPlayer) has a prompt or the duel ends!
// Any prompt targeting the Bot is answered automatically by our tactical MR5 AI (or passes in Hand Test).
func (s *Session) pumpLocal() {
	s.mu.Lock()
	if s.native == nil || s.closed {
		s.mu.Unlock()
		return
	}
	for steps := 0; steps < 400; steps++ {
		status := s.native.Process()
		pkts := s.native.PopMessages()

		var pendingPrompt bool
		var promptPlayer int
		for _, pkt := range pkts {
			s.Recorded = append(s.Recorded, RawPacket{Type: pkt.Type, Data: append([]byte(nil), pkt.Data...)})
			needs, rp := s.State.ApplyMessage(pkt.Type, pkt.Data, false)
			if needs {
				pendingPrompt = true
				promptPlayer = rp
			}
		}
		if s.State.NeedsSync {
			s.State.NeedsSync = false
			s.native.SyncFromCore(s.State)
		}

		if status == OCG_DUEL_STATUS_END || s.State.Winner >= 0 {
			if s.AutoSaveReplay && s.Mode == "solo" && s.Root != "" && len(s.Recorded) > 4 {
				_ = SaveYRPX(filepath.Join(ReplayDir(s.Root), "_LastReplay.yrpX"),
					s.State.PlayerNames[0], s.State.PlayerNames[1], s.Recorded)
			}
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING && pendingPrompt {
			if promptPlayer == s.State.LocalPlayer {
				// Auto-decline optional chains when user set ChainMode == "off"
				if s.ChainMode == "off" && s.State.ActivePrompt.Kind == PromptSelectChain && s.State.ActivePrompt.Cancelable {
					s.State.ActivePrompt = Prompt{Kind: PromptNone}
					s.native.SetResponseInt(-1)
					continue
				}
				// Sync live stats/counters before presenting prompt to player
				s.native.SyncFromCore(s.State)
				break
			}
			// Opponent AI response (in Hand Test mode, training dummy simply passes turns!)
			var resp []byte
			if s.Mode == "handtest" {
				resp = computePassDummyResponse(s.State)
			} else {
				resp = computeBotResponse(s.State)
			}
			s.State.ActivePrompt = Prompt{Kind: PromptNone}
			s.native.SetResponse(resp)
		}
		if status == OCG_DUEL_STATUS_AWAITING && !pendingPrompt {
			// Fallback safe response for uncommon sub-prompts
			s.native.SetResponseInt(0)
		}
	}
	cb := s.onChange
	s.mu.Unlock()

	if cb != nil {
		cb()
	}
}

func computePassDummyResponse(st *DuelState) []byte {
	var b [4]byte
	switch st.ActivePrompt.Kind {
	case PromptIdleCmd:
		binary.LittleEndian.PutUint32(b[:], 7) // End Phase immediately
		return b[:]
	case PromptBattleCmd:
		binary.LittleEndian.PutUint32(b[:], 3) // End Phase
		return b[:]
	case PromptSelectChain:
		binary.LittleEndian.PutUint32(b[:], ^uint32(0)) // Decline chain
		return b[:]
	case PromptSelectYesNo, PromptSelectEffectYN:
		binary.LittleEndian.PutUint32(b[:], 0)
		return b[:]
	default:
		return computeBotResponse(st)
	}
}

// computeBotResponse chooses strong legal MR5 moves for the local AI opponent.
func computeBotResponse(st *DuelState) []byte {
	pr := st.ActivePrompt
	intResp := func(v int32) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(v))
		return b[:]
	}

	switch pr.Kind {
	case PromptIdleCmd:
		// Priority: Special Summon > Normal Summon (highest ATK) > Activate > Set S/T > Battle Phase > End Phase
		bestIdx := -1
		bestCat := -1
		bestScore := int32(-1)
		for _, a := range pr.Actions {
			atk := int32(1000)
			if st.DB != nil {
				if c := st.DB.Cards[a.Code]; c != nil {
					atk = c.ATK
				}
			}
			score := atk
			switch a.Category {
			case 1: // SpSummon
				score += 5000
			case 0: // Normal Summon
				score += 4000
			case 5: // Activate
				score += 2500
			case 4: // Set Spell/Trap
				score += 1200
			case 3: // Set Monster
				score += 500
			default:
				continue
			}
			if score > bestScore {
				bestScore = score
				bestCat = a.Category
				bestIdx = a.Index
			}
		}
		if bestCat >= 0 {
			return intResp(int32((bestIdx << 16) | bestCat))
		}
		if pr.CanBP {
			return intResp(6) // Enter Battle Phase
		}
		return intResp(7) // End Phase

	case PromptBattleCmd:
		// Attack with first available attacker!
		for _, a := range pr.Actions {
			if a.Category == 8 { // Attack
				return intResp(int32((a.Index << 16) | 1))
			}
		}
		if pr.CanM2 {
			return intResp(2) // Main Phase 2
		}
		return intResp(3) // End Phase

	case PromptSelectChain:
		if pr.Forced && len(pr.Cards) > 0 {
			return intResp(0)
		}
		return intResp(-1) // Decline optional chains unless forced

	case PromptSelectYesNo, PromptSelectEffectYN:
		return intResp(1)

	case PromptSelectPosition:
		if pr.PosMask&uint8(PosFaceUpAttack) != 0 {
			return intResp(int32(PosFaceUpAttack))
		}
		if pr.PosMask&uint8(PosFaceUpDefense) != 0 {
			return intResp(int32(PosFaceUpDefense))
		}
		if pr.PosMask&uint8(PosFaceDownDefense) != 0 {
			return intResp(int32(PosFaceDownDefense))
		}
		return intResp(1)

	case PromptSelectPlace:
		// Pick first available bit in PlaceMask
		mask := pr.PlaceMask
		if mask != 0 {
			bit := bits.TrailingZeros32(mask)
			rawCon := uint8(st.LocalPlayer)
			if bit >= 16 {
				rawCon ^= 1
				bit -= 16
			}
			loc := uint8(LocMZone)
			seq := uint8(bit)
			if bit >= 8 {
				loc = uint8(LocSZone)
				seq = uint8(bit - 8)
			}
			return []byte{rawCon, loc, seq}
		}
		return []byte{uint8(pr.Player), uint8(LocMZone), 0}

	case PromptSelectCard, PromptSelectTribute:
		n := pr.Min
		if n <= 0 && pr.Cancelable {
			return intResp(-1)
		}
		if n > len(pr.Cards) {
			n = len(pr.Cards)
		}
		buf := make([]byte, 8+4*n)
		binary.LittleEndian.PutUint32(buf[0:4], 0)
		binary.LittleEndian.PutUint32(buf[4:8], uint32(n))
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint32(buf[8+i*4:], uint32(i))
		}
		return buf

	case PromptSelectOption:
		return intResp(0)

	case PromptSortCard, PromptSortChain:
		return []byte{0xff}
	}
	return intResp(0)
}
