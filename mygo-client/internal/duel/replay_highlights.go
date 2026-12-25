package duel

import (
	"encoding/binary"
	"fmt"

	"edopromod/mygo-client/internal/data"
)

// ReplayHighlight marks a high-signal moment inside a replay stream for one-click jumping.
type ReplayHighlight struct {
	Kind   string // "chain", "boss", "damage", "otk"
	Turn   int
	PktIdx int
	Label  string
}

// ExtractReplayHighlights scans a replay's packet stream and auto-bookmarks key moments:
// big chains (CL >= 4), boss summons (ATK >= 3000 or high-level Extra Deck), huge LP hits (>= 4000),
// and lethal/OTK finishes.
func ExtractReplayHighlights(packets []RawPacket, db *data.CardDB) []ReplayHighlight {
	if len(packets) == 0 {
		return nil
	}
	var out []ReplayHighlight
	turn := 0
	chainDepth := 0
	chainPeakPkt := 0
	lp := [2]int{8000, 8000}
	initial := lp
	turnDmg := [2]int{}
	bossCount := 0
	lastBossTurn := -1

	flushChain := func() {
		if chainDepth >= 4 && chainPeakPkt > 0 {
			out = append(out, ReplayHighlight{
				Kind:   "chain",
				Turn:   max1(turn),
				PktIdx: chainPeakPkt,
				Label:  fmt.Sprintf("T%d · Chain %d", max1(turn), chainDepth),
			})
		}
		chainDepth = 0
		chainPeakPkt = 0
	}

	for i, pkt := range packets {
		switch pkt.Type {
		case MsgStart:
			if _, opening, ok := replayStart(pkt.Data); ok {
				lp, initial = opening, opening
			}
		case MsgLPUpdate:
			if len(pkt.Data) >= 5 {
				lp[int(pkt.Data[0])&1] = int(binary.LittleEndian.Uint32(pkt.Data[1:]))
			}
		case MsgNewTurn:
			flushChain()
			turn++
			turnDmg = [2]int{}
		case MsgChaining:
			chainDepth++
			chainPeakPkt = i + 1
		case MsgChainEnd:
			flushChain()
		case MsgSpSummoning, MsgSummoning:
			if len(pkt.Data) >= 4 && db != nil && bossCount < 4 && turn != lastBossTurn {
				code := binary.LittleEndian.Uint32(pkt.Data[0:4])
				if c := db.Cards[code]; c != nil {
					if c.ATK >= 3000 || (c.IsExtra() && c.Level() >= 8) {
						name := c.Name
						if len(name) > 16 {
							name = name[:15] + "…"
						}
						out = append(out, ReplayHighlight{
							Kind:   "boss",
							Turn:   max1(turn),
							PktIdx: i + 1,
							Label:  fmt.Sprintf("T%d · %s", max1(turn), name),
						})
						bossCount++
						lastBossTurn = turn
					}
				}
			}
		case MsgDamage:
			if len(pkt.Data) >= 5 {
				p := int(pkt.Data[0]) & 1
				amt := int(binary.LittleEndian.Uint32(pkt.Data[1:5]))
				lp[p] -= amt
				if lp[p] < 0 {
					lp[p] = 0
				}
				turnDmg[p] += amt
				if lp[p] == 0 {
					tag := "Lethal"
					if turnDmg[p] >= initial[p] || turn <= 2 {
						tag = "OTK"
					}
					out = append(out, ReplayHighlight{
						Kind:   "otk",
						Turn:   max1(turn),
						PktIdx: i + 1,
						Label:  fmt.Sprintf("T%d · %s", max1(turn), tag),
					})
				} else if amt >= 4000 {
					out = append(out, ReplayHighlight{
						Kind:   "damage",
						Turn:   max1(turn),
						PktIdx: i + 1,
						Label:  fmt.Sprintf("T%d · -%d LP", max1(turn), amt),
					})
				}
			}
		case MsgPayLPCost:
			if len(pkt.Data) >= 5 {
				p := int(pkt.Data[0]) & 1
				amt := int(binary.LittleEndian.Uint32(pkt.Data[1:5]))
				lp[p] -= amt
				if lp[p] < 0 {
					lp[p] = 0
				}
			}
		case MsgRecover:
			if len(pkt.Data) >= 5 {
				p := int(pkt.Data[0]) & 1
				amt := int(binary.LittleEndian.Uint32(pkt.Data[1:5]))
				lp[p] += amt
			}
		}
	}
	flushChain()

	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func max1(v int) int {
	if v < 1 {
		return 1
	}
	return v
}

// ReplayHighlights returns auto-bookmarked highlight moments for the currently loaded replay.
func (s *Session) ReplayHighlights() []ReplayHighlight {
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
	return ExtractReplayHighlights(s.ReplayFile.Packets, db)
}
