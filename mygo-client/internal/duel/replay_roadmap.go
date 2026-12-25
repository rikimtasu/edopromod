package duel

import (
	"encoding/binary"
	"fmt"

	"edopromod/mygo-client/internal/data"
)

// ReplayComboStep represents a single key combo action inside a replay turn roadmap.
type ReplayComboStep struct {
	StepNo    int
	Turn      int
	Player    int    // 0 or 1
	Phase     string // "DP", "SP", "M1", "BP", "M2", "EP"
	Kind      string // "summon", "spsummon", "activate", "damage", "set"
	CardCode  uint32
	CardName  string
	ChainLink int // >0 when part of a chain
	Amount    int // LP damage amount when Kind == "damage"
	PktIdx    int // 1-based packet index for SeekToPacket
}

// ReplayTurnRoadmap summarizes one turn's combo sequence for the Replay Combo Roadmap View.
type ReplayTurnRoadmap struct {
	Turn        int
	TurnPlayer  int
	Steps       []ReplayComboStep
	SummonCount int
	ChainCount  int
	PeakChain   int
	DamageDealt [2]int
	KeyCards    []uint32 // unique boss/combo cards summoned or activated this turn
}

func shortPhaseLabel(ph uint16) string {
	switch ph {
	case PhaseDraw:
		return "DP"
	case PhaseStandby:
		return "SP"
	case PhaseMain1:
		return "M1"
	case PhaseBattleSt, PhaseBattle, PhaseDamage, PhaseDamageCal, PhaseBattleEnd:
		return "BP"
	case PhaseMain2:
		return "M2"
	case PhaseEnd:
		return "EP"
	default:
		return "M1"
	}
}

// BuildReplayComboRoadmap parses a replay packet stream into a turn-by-turn combo roadmap
// with exact packet indices so clicking any node jumps directly to that step in the replay.
func BuildReplayComboRoadmap(packets []RawPacket, db *data.CardDB) []ReplayTurnRoadmap {
	if len(packets) == 0 {
		return nil
	}
	cardName := func(code uint32) string {
		if code == 0 {
			return "Card"
		}
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		return fmt.Sprintf("#%d", code)
	}

	var turns []ReplayTurnRoadmap
	var cur *ReplayTurnRoadmap
	seenKey := map[uint32]bool{}
	phase := "M1"
	chainDepth := 0
	stepNo := 0
	bottom := 0

	ensureTurn := func(tp int) {
		if cur == nil {
			turns = append(turns, ReplayTurnRoadmap{Turn: 1, TurnPlayer: tp})
			cur = &turns[len(turns)-1]
			seenKey = map[uint32]bool{}
		}
	}
	addKeyCard := func(code uint32) {
		if code == 0 || cur == nil || seenKey[code] {
			return
		}
		seenKey[code] = true
		if len(cur.KeyCards) < 8 {
			cur.KeyCards = append(cur.KeyCards, code)
		}
	}

	for i, pkt := range packets {
		switch pkt.Type {
		case MsgStart:
			bottom, _, _ = replayStart(pkt.Data)
		case MsgNewTurn:
			tp := 0
			if len(pkt.Data) >= 1 {
				tp = (int(pkt.Data[0]) & 1) ^ bottom
			}
			turns = append(turns, ReplayTurnRoadmap{
				Turn:       len(turns) + 1,
				TurnPlayer: tp,
			})
			cur = &turns[len(turns)-1]
			seenKey = map[uint32]bool{}
			phase = "DP"
			chainDepth = 0
			stepNo = 0

		case MsgNewPhase:
			if len(pkt.Data) >= 2 {
				phase = shortPhaseLabel(binary.LittleEndian.Uint16(pkt.Data[0:2]))
			}

		case MsgSummoning, MsgFlipSummoning:
			if len(pkt.Data) >= 5 {
				ensureTurn(0)
				code := binary.LittleEndian.Uint32(pkt.Data[0:4])
				p := (int(pkt.Data[4]) & 1) ^ bottom
				stepNo++
				cur.SummonCount++
				addKeyCard(code)
				cur.Steps = append(cur.Steps, ReplayComboStep{
					StepNo:   stepNo,
					Turn:     cur.Turn,
					Player:   p,
					Phase:    phase,
					Kind:     "summon",
					CardCode: code,
					CardName: cardName(code),
					PktIdx:   i + 1,
				})
			}

		case MsgSpSummoning:
			if len(pkt.Data) >= 5 {
				ensureTurn(0)
				code := binary.LittleEndian.Uint32(pkt.Data[0:4])
				p := (int(pkt.Data[4]) & 1) ^ bottom
				stepNo++
				cur.SummonCount++
				addKeyCard(code)
				cur.Steps = append(cur.Steps, ReplayComboStep{
					StepNo:   stepNo,
					Turn:     cur.Turn,
					Player:   p,
					Phase:    phase,
					Kind:     "spsummon",
					CardCode: code,
					CardName: cardName(code),
					PktIdx:   i + 1,
				})
			}

		case MsgChaining:
			if len(pkt.Data) >= 5 {
				ensureTurn(0)
				code := binary.LittleEndian.Uint32(pkt.Data[0:4])
				p := (int(pkt.Data[4]) & 1) ^ bottom
				chainDepth++
				cur.ChainCount++
				if chainDepth > cur.PeakChain {
					cur.PeakChain = chainDepth
				}
				stepNo++
				addKeyCard(code)
				cur.Steps = append(cur.Steps, ReplayComboStep{
					StepNo:    stepNo,
					Turn:      cur.Turn,
					Player:    p,
					Phase:     phase,
					Kind:      "activate",
					CardCode:  code,
					CardName:  cardName(code),
					ChainLink: chainDepth,
					PktIdx:    i + 1,
				})
			}

		case MsgChainEnd:
			chainDepth = 0

		case MsgDamage:
			if len(pkt.Data) >= 5 {
				ensureTurn(0)
				victim := (int(pkt.Data[0]) & 1) ^ bottom
				amt := int(binary.LittleEndian.Uint32(pkt.Data[1:5]))
				cur.DamageDealt[1-victim] += amt
				if amt >= 1500 {
					stepNo++
					cur.Steps = append(cur.Steps, ReplayComboStep{
						StepNo:   stepNo,
						Turn:     cur.Turn,
						Player:   1 - victim,
						Phase:    phase,
						Kind:     "damage",
						CardName: fmt.Sprintf("-%d LP", amt),
						Amount:   amt,
						PktIdx:   i + 1,
					})
				}
			}
		}
	}
	return turns
}

// ReplayComboRoadmap returns the structured turn-by-turn combo roadmap for the currently loaded replay.
func (s *Session) ReplayComboRoadmap() []ReplayTurnRoadmap {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ReplayFile == nil {
		return nil
	}
	var db *data.CardDB
	if s.State != nil {
		db = s.State.DB
	}
	return BuildReplayComboRoadmap(s.ReplayFile.Packets, db)
}
