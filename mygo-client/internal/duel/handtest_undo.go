package duel

import (
	"encoding/binary"
	"fmt"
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

	init := s.handTestInit
	targetSteps := append([]handTestStep(nil), s.handTestHistory[:lastUserIdx]...)
	prevPeek := s.State.PeekOpponentHand
	prevTakeOver := s.State.TakeOverOpponent
	prevOnAudio := s.State.OnAudio
	prevOnVisual := s.State.OnVisual

	st := NewDuelState(init.db, "Test Hand · "+init.deckName, init.playerName, "Training Dummy", init.startLP)
	st.DuelFlags = init.flags
	st.PeekOpponentHand = prevPeek
	st.TakeOverOpponent = prevTakeOver
	nd, err := NewLocalDuelEngine(init.coreKind, s.Root, init.db, init.flags, uint32(init.startLP), uint32(init.startHand), 1, func(msg string) {
		st.AddLog("[core] " + msg)
	})
	if err != nil {
		s.mu.Unlock()
		return false, err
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

	// Fast-forward replay through all recorded responses prior to the undone user action.
	stepIdx := 0
	for guard := 0; guard < 1200; guard++ {
		status := nd.Process()
		pkts := nd.PopMessages()
		pendingPrompt := false
		for _, pkt := range pkts {
			needs, _ := st.ApplyMessage(pkt.Type, pkt.Data, st.CompatMode)
			if needs {
				pendingPrompt = true
			}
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
	st.OnAudio = prevOnAudio
	st.OnVisual = prevOnVisual
	st.AddLog(fmt.Sprintf("Undid last action (step %d)", len(targetSteps)))

	oldNative := s.native
	s.native = nd
	s.State = st
	s.handTestHistory = targetSteps
	cb := s.onChange
	s.mu.Unlock()

	if oldNative != nil {
		oldNative.Close()
	}
	if cb != nil {
		cb()
	}
	return true, nil
}
