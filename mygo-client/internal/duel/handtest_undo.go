package duel

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"slices"
)

func (s *Session) recordHandTestAutoLocked(resp []byte) {
	if s.Mode == "handtest" {
		s.handTestHistory = append(s.handTestHistory, handTestStep{resp: append([]byte(nil), resp...), isUser: false})
	}
}

func (s *Session) recordHandTestAutoIntLocked(val int32) {
	if s.Mode == "handtest" {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(val))
		s.handTestHistory = append(s.handTestHistory, handTestStep{resp: b[:], isUser: false})
	}
}

// CanUndoHandTest reports whether the current Hand Test session has at least one user action to undo.
func (s *Session) CanUndoHandTest() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.Mode != "handtest" || s.handTestInit == nil {
		return false
	}
	for _, st := range s.handTestHistory {
		if st.isUser {
			return true
		}
	}
	return false
}

// HandTestUndoCount returns the number of user actions currently recorded in Hand Test undo history.
func (s *Session) HandTestUndoCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Mode != "handtest" {
		return 0
	}
	n := 0
	for _, st := range s.handTestHistory {
		if st.isUser {
			n++
		}
	}
	return n
}

// CanRestoreHandTestOpening reports whether the Hand Test session has actions or injected opponent cards
// that can be reset back to the exact initial Turn 1 opening hand.
func (s *Session) CanRestoreHandTestOpening() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.Mode != "handtest" || s.handTestInit == nil {
		return false
	}
	if len(s.handTestInit.injectedOpp) > 0 {
		return true
	}
	for _, st := range s.handTestHistory {
		if st.isUser {
			return true
		}
	}
	return false
}

// HandTestInjectedCount returns how many practice handtraps/cards have been injected into the opponent's hand.
func (s *Session) HandTestInjectedCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Mode != "handtest" || s.handTestInit == nil {
		return 0
	}
	return len(s.handTestInit.injectedOpp)
}

func (init *handTestSnapshot) randomizeSeed() { rand.Read(init.seed[:]) }

func (s *Session) HandTestOpening() []uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handTestInit == nil {
		return nil
	}
	return s.handTestInit.opening()
}

func (init *handTestSnapshot) opening() []uint32 {
	return slices.Clone(init.deal0.Main[:min(init.startHand, len(init.deal0.Main))])
}

// Rewinding or switching branches also replaces the packet history used by
// Save Combo. Keep the new history private until replay has succeeded.
type handTestRecording struct {
	DuelEngine
	packets []RawPacket
}

func (r *handTestRecording) PopMessages() []RawPacket {
	pkts := r.DuelEngine.PopMessages()
	for _, pkt := range pkts {
		r.packets = append(r.packets, RawPacket{Type: pkt.Type, Data: slices.Clone(pkt.Data)})
	}
	return pkts
}

// Deck order alone cannot reproduce dice, coin tosses or random selections.
func (init *handTestSnapshot) start(root string, peekOpp, takeOverOpp bool) (*DuelState, DuelEngine, error) {
	st := NewDuelState(init.db, "Test Hand · "+init.deckName, init.playerName, "Training Dummy", init.startLP)
	st.SetScriptRoot(root)
	st.DuelFlags = init.flags
	st.PeekOpponentHand = peekOpp
	st.TakeOverOpponent = takeOverOpp
	log := func(msg string) { st.AddLog("[core] " + msg) }
	lp, hand := uint32(init.startLP), uint32(init.startHand)
	var nd DuelEngine
	var err error
	if NormalizeCoreKind(init.coreKind) == CoreYGOPro {
		core, loadErr := LoadYGOProCore(root)
		if loadErr != nil {
			return nil, nil, loadErr
		}
		var seed [ygoSeedCount]uint32
		for i := range seed {
			seed[i] = binary.LittleEndian.Uint32(init.seed[4*i:])
		}
		nd, err = core.NewDuelWithSeeds(root, init.db, seed, ygoDuelOptionsFromFlags(init.flags), lp, hand, 1, log)
	} else {
		core, loadErr := LoadOCGCore(root)
		if loadErr != nil {
			return nil, nil, loadErr
		}
		var seed [4]uint64
		for i := range seed {
			seed[i] = binary.LittleEndian.Uint64(init.seed[8*i:])
		}
		nd, err = core.NewDuelWithSeed(root, init.db, seed, init.flags, lp, hand, 1, log)
	}
	if err != nil {
		return nil, nil, err
	}
	st.CompatMode = nd.CompatMode()
	st.LocalPlayer = 0
	st.DeckCount[0] = len(init.deal0.Main)
	st.ExtraCount[0] = len(init.deal0.Extra)
	st.DeckCount[1] = len(init.deal1.Main)
	st.ExtraCount[1] = len(init.deal1.Extra)
	nd.AddDeck(0, init.deal0.Clone())
	nd.AddDeck(1, init.deal1.Clone())
	nd.Start()
	return st, nd, nil
}

// replayHandTestLocked fast-forwards through targetSteps. Caller must hold s.mu; this method unlocks it.
func (s *Session) replayHandTestLocked(targetSteps []handTestStep, peekOpp, takeOverOpp bool, logMsg string) (bool, error) {
	st, nd, err := s.handTestInit.start(s.Root, peekOpp, takeOverOpp)
	if err != nil {
		s.mu.Unlock()
		return false, err
	}
	stepIdx := 0
	recording := &handTestRecording{DuelEngine: nd}
	for guard := 0; guard < 1200; guard++ {
		status := nd.Process()
		pkts := recording.PopMessages()
		pendingPrompt := false
		sawRetry := false
		for _, pkt := range pkts {
			if pkt.Type == MsgRetry {
				sawRetry = true
			}
			needs, _ := st.ApplyMessage(pkt.Type, pkt.Data, st.CompatMode)
			if needs {
				pendingPrompt = true
			}
		}
		if sawRetry {
			if stepIdx > 0 {
				stepIdx--
			}
			break
		}
		if status == OCG_DUEL_STATUS_END {
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING || pendingPrompt {
			if stepIdx >= len(targetSteps) {
				break
			}
			st.ActivePrompt = Prompt{Kind: PromptNone}
			st.SelectedIdxs = map[int]bool{}
			nd.SetResponse(targetSteps[stepIdx].resp)
			stepIdx++
		}
	}
	nd.SyncFromCore(st)
	s.installHandTestLocked(st, recording, targetSteps[:stepIdx], logMsg)
	return true, nil
}

func (s *Session) installHandTestLocked(st *DuelState, recording *handTestRecording, steps []handTestStep, logMsg string) {
	st.OnAudio = s.State.OnAudio
	st.OnVisual = s.State.OnVisual
	if logMsg != "" {
		st.AddLog(logMsg)
	}

	oldNative := s.native
	s.native = recording.DuelEngine
	s.Recorded = recording.packets
	s.State = st
	s.handTestHistory = append([]handTestStep(nil), steps...)
	cb := s.onChange
	s.mu.Unlock()

	if oldNative != nil {
		oldNative.Close()
	}
	if cb != nil {
		cb()
	}
}

// UndoLastAction rewinds a Hand Test session by exactly one user decision by deterministically
// replaying the recorded response history on a fresh local core instance.
func (s *Session) UndoLastAction() (bool, error) {
	if s == nil {
		return false, nil
	}
	s.mu.Lock()
	if s.closed || s.Mode != "handtest" || s.handTestInit == nil || s.pumping {
		s.mu.Unlock()
		return false, nil
	}
	lastUserIdx := -1
	for i := len(s.handTestHistory) - 1; i >= 0; i-- {
		if s.handTestHistory[i].isUser {
			lastUserIdx = i
			break
		}
	}
	if lastUserIdx < 0 {
		s.mu.Unlock()
		return false, nil
	}

	targetSteps := append([]handTestStep(nil), s.handTestHistory[:lastUserIdx]...)
	return s.replayHandTestLocked(
		targetSteps,
		s.State.PeekOpponentHand,
		s.State.TakeOverOpponent,
		fmt.Sprintf("Undid last action (step %d)", len(targetSteps)),
	)
}

// RestoreHandTestOpening rewinds a Hand Test session back to Turn 1 with the exact original
// opening hand and deck order, clearing all actions and any mid-practice injected opponent cards.
func (s *Session) RestoreHandTestOpening() (bool, error) {
	if s == nil {
		return false, nil
	}
	s.mu.Lock()
	if s.closed || s.Mode != "handtest" || s.handTestInit == nil || s.pumping {
		s.mu.Unlock()
		return false, nil
	}
	if s.handTestInit.baseDeal1 != nil {
		s.handTestInit.deal1 = s.handTestInit.baseDeal1.Clone()
	}
	s.handTestInit.injectedOpp = nil
	return s.replayHandTestLocked(
		nil,
		s.State.PeekOpponentHand,
		s.State.TakeOverOpponent,
		"Restored exact opening hand",
	)
}

// InjectHandTestOpponentCard adds a practice card (e.g. a handtrap) into the opponent's opening hand
// during an active Hand Test session, enabling Peek & Take Over Opponent so the player can manually
// test playing through interruptions while preserving their own opening hand and deck order.
func (s *Session) InjectHandTestOpponentCard(code uint32) (bool, error) {
	if s == nil || code == 0 {
		return false, nil
	}
	s.mu.Lock()
	if s.closed || s.Mode != "handtest" || s.handTestInit == nil || s.pumping {
		s.mu.Unlock()
		return false, nil
	}
	init := s.handTestInit
	if init.baseDeal1 == nil {
		init.baseDeal1 = init.deal1.Clone()
	}
	maxInject := init.startHand
	if maxInject <= 0 {
		maxInject = 5
	}
	if len(init.injectedOpp) >= maxInject {
		s.mu.Unlock()
		return false, nil
	}
	init.injectedOpp = append(init.injectedOpp, code)
	init.deal1 = PrepareDeckWithStartingHandForce(init.baseDeal1, init.injectedOpp, false, true)
	cardLabel := fmt.Sprintf("#%d", code)
	if init.db != nil {
		if c := init.db.Cards[code]; c != nil && c.Name != "" {
			cardLabel = c.Name
		}
	}
	targetSteps := append([]handTestStep(nil), s.handTestHistory...)
	return s.replayHandTestLocked(
		targetSteps,
		true, // Reveal opponent hand so the injected card is visible
		true, // Take over opponent so the player chooses when to chain it
		fmt.Sprintf("Injected %s into opponent's hand", cardLabel),
	)
}
