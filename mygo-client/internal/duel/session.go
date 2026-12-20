package duel

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

// Session manages either a local native ocgcore.dll Solo Bot Duel OR an Online/SrvPro TCP Duel.
type Session struct {
	mu       sync.Mutex
	State    *DuelState
	native   *NativeDuel
	netCli   *NetClient
	closed   bool
	onChange func()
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
		State:    st,
		native:   nd,
		onChange: onChange,
	}
	st.AddLog(fmt.Sprintf("Loaded ocgcore.dll · %s (%d/%d) vs EDOPBot (%d/%d)",
		playerDeck.Name, len(playerDeck.Main), len(playerDeck.Extra),
		len(botDeck.Main), len(botDeck.Extra)))
	sess.pumpLocal()
	return sess, nil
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
		State:    st,
		onChange: onChange,
	}

	cli := &NetClient{
		Host:     host,
		Port:     port,
		Pass:     pass,
		IsSrvPro: isSrvPro,
		Name:     playerName,
		Deck:     playerDeck,
		OnStatus: func(status string) {
			sess.mu.Lock()
			st.LastBanner = status
			st.AddLog(status)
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
			st.ApplyMessage(msgType, payload, compat)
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
	if s.native != nil {
		s.native.Close()
		s.native = nil
	}
	if s.netCli != nil {
		s.netCli.Close()
		s.netCli = nil
	}
	s.mu.Unlock()
}

// pumpLocal steps ocgcore.dll until either the human player (LocalPlayer) has a prompt or the duel ends!
// Any prompt targeting the Bot is answered automatically by our tactical MR5 AI.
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
			needs, rp := s.State.ApplyMessage(pkt.Type, pkt.Data, false)
			if needs {
				pendingPrompt = true
				promptPlayer = rp
			}
		}

		if status == OCG_DUEL_STATUS_END || s.State.Winner >= 0 {
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING && pendingPrompt {
			if promptPlayer == s.State.LocalPlayer {
				// Human's turn to respond!
				break
			}
			// Bot's turn to respond: compute tactical AI move and keep stepping!
			resp := computeBotResponse(s.State)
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
	}
	return intResp(0)
}
