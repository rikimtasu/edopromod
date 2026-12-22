package duel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

type mockDuelEngine struct {
	compat    bool
	statuses  []int
	batches   [][]RawPacket
	step      int
	responses [][]byte
	intResps  []int32
	syncCalls int
	closed    bool
}

var _ DuelEngine = (*mockDuelEngine)(nil)

func (m *mockDuelEngine) AddDeck(uint8, *data.Deck)                     {}
func (m *mockDuelEngine) Start()                                        {}
func (m *mockDuelEngine) LoadScriptBytes([]byte, string) bool           { return true }
func (m *mockDuelEngine) QueryLocationRaw(uint8, uint32, uint32) []byte { return nil }
func (m *mockDuelEngine) CompatMode() bool                              { return m.compat }
func (m *mockDuelEngine) SyncFromCore(*DuelState)                       { m.syncCalls++ }
func (m *mockDuelEngine) Close()                                        { m.closed = true }

func (m *mockDuelEngine) Process() int {
	if m.step >= len(m.statuses) {
		return OCG_DUEL_STATUS_END
	}
	return m.statuses[m.step]
}

func (m *mockDuelEngine) PopMessages() []RawPacket {
	if m.step >= len(m.batches) {
		m.step++
		return nil
	}
	out := m.batches[m.step]
	m.step++
	return out
}

func (m *mockDuelEngine) SetResponse(resp []byte) {
	m.responses = append(m.responses, append([]byte(nil), resp...))
}

func (m *mockDuelEngine) SetResponseInt(v int32) {
	m.intResps = append(m.intResps, v)
}

func TestSessionPumpLocalUsesDuelEngineCompatMode(t *testing.T) {
	// Classic YGOPro/Fluorohydride compat MSG_SELECT_UNSELECT_CARD:
	// player=0, finishable=0, cancelable=1, min=1, max=1,
	// selectCount=1 (code=14558127, con=0, loc=LocHand, seq:u8=2, pos=PosFaceUpAttack),
	// unselectCount=0.
	var payload []byte
	payload = append(payload, 0, 0, 1, 1, 1) // player, finishable, cancelable, min, max
	payload = append(payload, 1)             // selectCount (u8 in compat mode)
	var codeBuf [4]byte
	binary.LittleEndian.PutUint32(codeBuf[:], 14558127)
	payload = append(payload, codeBuf[:]...)
	payload = append(payload, 0, byte(LocHand), 2, byte(PosFaceUpAttack)) // compat loc (seq is u8)
	payload = append(payload, 0)                                          // unselectCount (u8 in compat mode)

	eng := &mockDuelEngine{
		compat:   true,
		statuses: []int{OCG_DUEL_STATUS_AWAITING, OCG_DUEL_STATUS_END},
		batches: [][]RawPacket{
			{{Type: MsgSelectUnselect, Data: payload}},
		},
	}

	st := NewDuelState(makeTestDB(), "Fluorohydride Local", "You", "Bot", 8000)
	sess := &Session{
		Mode:   "solo",
		State:  st,
		native: eng,
		stopCh: make(chan struct{}),
	}

	sess.pumpLocal()

	if !sess.State.CompatMode {
		t.Fatal("expected Session.State.CompatMode to reflect DuelEngine.CompatMode() == true")
	}
	if sess.State.ActivePrompt.Kind != PromptSelectUnselect {
		t.Fatalf("ActivePrompt.Kind = %v, want PromptSelectUnselect", sess.State.ActivePrompt.Kind)
	}
	if len(sess.State.ActivePrompt.Cards) != 1 || sess.State.ActivePrompt.Cards[0].Code != 14558127 {
		t.Fatalf("unexpected decoded compat prompt cards: %+v", sess.State.ActivePrompt.Cards)
	}

	// Sending a response must encode in compat format ({1, 0}) rather than EDOPro 8-byte int32s.
	sess.SendUnselectCard(0, false)
	if len(eng.responses) != 1 {
		t.Fatalf("recorded responses = %d, want 1", len(eng.responses))
	}
	if want := []byte{1, 0}; !bytes.Equal(eng.responses[0], want) {
		t.Fatalf("compat unselect response = %v, want %v", eng.responses[0], want)
	}

	sess.Close()
	if !eng.closed {
		t.Fatal("expected Session.Close() to close the underlying DuelEngine")
	}
	if sess.native != nil {
		t.Fatal("expected Session.Close() to clear Session.native")
	}
}
