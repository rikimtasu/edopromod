package duel

import "encoding/binary"

const winExodia = 0x10

func exodiaPiece(code uint32) uint8 {
	switch code {
	case 33396948:
		return 1
	case 8124921:
		return 2
	case 44519536:
		return 4
	case 70903634:
		return 8
	case 7902349:
		return 16
	}
	return 0
}

func exodiaOpening(cards []uint32) bool {
	if len(cards) < 5 {
		return false
	}
	var pieces uint8
	for _, code := range cards[:5] {
		pieces |= exodiaPiece(code)
	}
	return pieces == 31
}

// Both local cores process their starting draws in seat order. The first
// EVENT_TO_HAND can end the game before the second deal. OCG FAQ 11348
// evaluates both starting hands together and awards a draw if both qualify.
// Normalize only an actual opening Exodia win, before recording or displaying
// it. Never infer a win from a partial hand or change a server/replay result.
func (s *Session) finishOpeningDeal(pkts []RawPacket) []RawPacket {
	if s.secondOpening == nil || s.State.Turn != 0 || s.Mode != "solo" {
		return pkts
	}
	for i, p := range pkts {
		switch p.Type {
		case MsgNewTurn:
			s.secondOpening = nil
			return pkts
		case MsgDraw:
			if len(p.Data) > 0 && p.Data[0] == 1 {
				s.secondOpening = nil
				return pkts
			}
		case MsgWin:
			hand := s.secondOpening
			s.secondOpening = nil
			if len(p.Data) != 2 || p.Data[0] != 0 || p.Data[1] != winExodia {
				return pkts
			}
			// Use the exact order already submitted to the core. MSG_DRAW is
			// masked for the opposing seat by the normal dispatch path.
			draw := []byte{1, 5}
			if !s.State.CompatMode {
				draw = append(draw, 0, 0, 0)
			}
			for _, code := range hand {
				draw = binary.LittleEndian.AppendUint32(draw, code)
				if !s.State.CompatMode {
					draw = binary.LittleEndian.AppendUint32(draw, PosFaceDownAttack)
				}
			}
			if exodiaOpening(hand) {
				pkts[i].Data = []byte{2, winExodia}
			}
			pkts = append(pkts, RawPacket{})
			copy(pkts[i+1:], pkts[i:])
			pkts[i] = RawPacket{Type: MsgDraw, Data: draw}
			return pkts
		}
	}
	return pkts
}
