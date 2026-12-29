package duel

import (
	"encoding/binary"

	"edopromod/mygo-client/internal/data"
)

// YGOPro / ocgcore OPCODE constants for MSG_ANNOUNCE_CARD filter evaluation.
const (
	opcodeAdd         uint64 = 0x40000000
	opcodeSub         uint64 = 0x40000001
	opcodeMul         uint64 = 0x40000002
	opcodeDiv         uint64 = 0x40000003
	opcodeAnd         uint64 = 0x40000004
	opcodeOr          uint64 = 0x40000005
	opcodeNeg         uint64 = 0x40000006
	opcodeNot         uint64 = 0x40000007
	opcodeIsCode      uint64 = 0x40000100
	opcodeIsSetcard   uint64 = 0x40000101
	opcodeIsType      uint64 = 0x40000102
	opcodeIsRace      uint64 = 0x40000103
	opcodeIsAttribute uint64 = 0x40000104
)

// MatchesAnnounceFilter evaluates an ocgcore MSG_ANNOUNCE_CARD postfix opcode program against a card.
// Always excludes Tokens and non-declarable alias/hidden cards when opcodes are empty.
func MatchesAnnounceFilter(c *data.Card, opcodes []uint64) bool {
	if c == nil || c.Name == "" || c.Type&data.TypeToken != 0 {
		return false
	}
	if len(opcodes) == 0 {
		return true
	}
	var stackBuf [32]int64
	stack := stackBuf[:0]
	for _, op := range opcodes {
		switch op {
		case opcodeAdd:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			stack = append(stack, a+b)
		case opcodeSub:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			stack = append(stack, a-b)
		case opcodeMul:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			stack = append(stack, a*b)
		case opcodeDiv:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			if b == 0 {
				stack = append(stack, 0)
			} else {
				stack = append(stack, a/b)
			}
		case opcodeAnd:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			if a != 0 && b != 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeOr:
			var b, a int64
			if n := len(stack); n > 0 {
				b = stack[n-1]
				stack = stack[:n-1]
			}
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			if a != 0 || b != 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeNeg:
			var a int64
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			stack = append(stack, -a)
		case opcodeNot:
			var a int64
			if n := len(stack); n > 0 {
				a = stack[n-1]
				stack = stack[:n-1]
			}
			if a == 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeIsCode:
			var v int64
			if n := len(stack); n > 0 {
				v = stack[n-1]
				stack = stack[:n-1]
			}
			target := uint32(v)
			if c.ID == target || (c.Alias != 0 && c.Alias == target) {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeIsSetcard:
			var v int64
			if n := len(stack); n > 0 {
				v = stack[n-1]
				stack = stack[:n-1]
			}
			target := uint16(v)
			matched := false
			scAll := c.Setcode
			for i := 0; i < 4; i++ {
				sc := uint16(scAll & 0xffff)
				if sc != 0 && (sc&0xfff) == (target&0xfff) && (sc&target) == target {
					matched = true
					break
				}
				scAll >>= 16
			}
			if matched {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeIsType:
			var v int64
			if n := len(stack); n > 0 {
				v = stack[n-1]
				stack = stack[:n-1]
			}
			if c.Type&uint32(v) != 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeIsRace:
			var v int64
			if n := len(stack); n > 0 {
				v = stack[n-1]
				stack = stack[:n-1]
			}
			if c.Race&uint32(v) != 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		case opcodeIsAttribute:
			var v int64
			if n := len(stack); n > 0 {
				v = stack[n-1]
				stack = stack[:n-1]
			}
			if c.Attribute&uint32(v) != 0 {
				stack = append(stack, 1)
			} else {
				stack = append(stack, 0)
			}
		default:
			stack = append(stack, int64(op))
		}
	}
	return len(stack) > 0 && stack[len(stack)-1] != 0
}

// IsValidSumSelection validates a MSG_SELECT_SUM choice against TargetSum, SumMode (0=exact, 1=at-least),
// Min/Max counts, must-select cards, and dual-value materials (Value / Value2, e.g., Link ratings or variable levels).
func IsValidSumSelection(pr Prompt, selected map[int]bool) bool {
	if pr.Kind != PromptSelectSum {
		return false
	}
	var chosen []CardChoice
	optPicked := 0
	for _, ch := range pr.Cards {
		if ch.Selected {
			// Must-select cards are always included.
			chosen = append(chosen, ch)
			continue
		}
		if selected[ch.Index] {
			chosen = append(chosen, ch)
			optPicked++
		}
	}
	if pr.SumMode == 0 {
		if pr.Min > 0 && optPicked < pr.Min {
			return false
		}
		if pr.Max > 0 && optPicked > pr.Max {
			return false
		}
	}
	if len(chosen) == 0 {
		return false
	}
	if pr.SumMode == 1 {
		// Match ocgcore/playerop.cpp SelectSum (max == 0 / "at least", e.g., Ritual Summon):
		// max possible sum must reach TargetSum, and dropping the smallest material must fall below TargetSum.
		var sumMin, sumMax uint32
		minSingle := ^uint32(0)
		for _, ch := range chosen {
			o1 := ch.Value
			if o1 == 0 {
				o1 = 1
			}
			o2 := ch.Value2
			ms := o1
			if o2 > 0 && o2 < o1 {
				ms = o2
			}
			mx := o1
			if o2 > o1 {
				mx = o2
			}
			sumMin += ms
			sumMax += mx
			if ms < minSingle {
				minSingle = ms
			}
		}
		if sumMax < pr.TargetSum {
			return false
		}
		if minSingle <= sumMin && sumMin-minSingle >= pr.TargetSum {
			return false
		}
		return true
	}
	return canReachSum(chosen, 0, 0, pr.TargetSum, pr.SumMode)
}

func canReachSum(cards []CardChoice, idx int, acc uint32, target uint32, mode uint8) bool {
	if idx == len(cards) {
		if mode == 0 {
			return acc == target
		}
		// mode == 1 ("at least"): sum >= target, and removing any single chosen optional card would drop below target
		// (basic check: acc >= target is sufficient for UI gating; ocgcore validates minimality).
		return acc >= target
	}
	v1 := cards[idx].Value
	if v1 == 0 {
		v1 = 1
	}
	if canReachSum(cards, idx+1, acc+v1, target, mode) {
		return true
	}
	v2 := cards[idx].Value2
	if v2 > 0 && v2 != v1 {
		if canReachSum(cards, idx+1, acc+v2, target, mode) {
			return true
		}
	}
	return false
}

// applyUpdateData decodes MSG_UPDATE_DATA for both native EDOPro (TLV) and SrvPro compat (bitfield) formats.
func (s *DuelState) applyUpdateData(player int, loc uint32, payload []byte, compat bool) {
	if player < 0 || player > 1 || len(payload) == 0 {
		return
	}
	var cards []*FieldCard
	if compat {
		cards = s.parseCompatQueryList(player, loc, payload)
	} else {
		// Native location queries include a 32-bit stream length. Individual
		// MSG_UPDATE_CARD packets and already unwrapped TLVs have no prefix.
		if len(payload) >= 4 && int(binary.LittleEndian.Uint32(payload)) == len(payload)-4 {
			payload = payload[4:]
		}
		cards = s.parseNativeTLVList(player, loc, payload)
	}
	if len(cards) == 0 {
		return
	}
	switch loc {
	case LocDeck:
		s.DeckCount[player] = len(cards)
	case LocMZone:
		for i := range s.MZone[player] {
			if i >= len(cards) {
				break
			}
			fc := cards[i]
			if fc == nil || (fc.Code == 0 && fc.Pos == 0) {
				s.MZone[player][i] = nil
				continue
			}
			if s.MZone[player][i] != nil {
				s.mergeAndSanitizeCard(s.MZone[player][i], fc)
			} else {
				s.sanitizeUpdatedCard(fc)
				s.MZone[player][i] = fc
			}
		}
	case LocSZone:
		for i := range s.SZone[player] {
			if i >= len(cards) {
				break
			}
			fc := cards[i]
			if fc == nil || (fc.Code == 0 && fc.Pos == 0) {
				s.SZone[player][i] = nil
				continue
			}
			if s.SZone[player][i] != nil {
				s.mergeAndSanitizeCard(s.SZone[player][i], fc)
			} else {
				s.sanitizeUpdatedCard(fc)
				s.SZone[player][i] = fc
			}
		}
	case LocHand:
		s.syncPileFromUpdate(player, LocHand, &s.Hand[player], cards)
	case LocGrave:
		s.syncPileFromUpdate(player, LocGrave, &s.Grave[player], cards)
	case LocRemoved:
		s.syncPileFromUpdate(player, LocRemoved, &s.Removed[player], cards)
	case LocExtra:
		s.syncPileFromUpdate(player, LocExtra, &s.Extra[player], cards)
		if len(s.Extra[player]) > 0 {
			s.ExtraCount[player] = len(s.Extra[player])
		}
	}
}

func (s *DuelState) syncPileFromUpdate(player int, loc uint32, pile *[]*FieldCard, cards []*FieldCard) {
	outIdx := 0
	for _, fc := range cards {
		if fc == nil {
			continue
		}
		if outIdx < len(*pile) {
			if (*pile)[outIdx] != nil {
				(*pile)[outIdx].Seq = outIdx
				s.mergeAndSanitizeCard((*pile)[outIdx], fc)
				outIdx++
				continue
			}
			if fc.Pos == 0 {
				if loc == LocGrave || (player == 0 && loc == LocHand) {
					fc.Pos = PosFaceUpAttack
				} else {
					fc.Pos = PosFaceDownAttack
				}
			}
			fc.Seq = outIdx
			s.sanitizeUpdatedCard(fc)
			(*pile)[outIdx] = fc
			outIdx++
		} else if fc.Code != 0 || fc.Pos != 0 || player == 1 {
			if fc.Pos == 0 {
				if loc == LocGrave || (player == 0 && loc == LocHand) {
					fc.Pos = PosFaceUpAttack
				} else {
					fc.Pos = PosFaceDownAttack
				}
			}
			fc.Seq = outIdx
			s.sanitizeUpdatedCard(fc)
			*pile = append(*pile, fc)
			outIdx++
		}
	}
	if outIdx < len(*pile) {
		*pile = (*pile)[:outIdx]
	}
}

// applyUpdateCard decodes MSG_UPDATE_CARD for a single card slot.
func (s *DuelState) applyUpdateCard(player int, loc uint32, seq int, payload []byte, compat bool) {
	if player < 0 || player > 1 || len(payload) == 0 {
		return
	}
	var fc *FieldCard
	if compat {
		fc, _ = s.parseCompatQueryCard(player, loc, seq, payload)
	} else {
		fc, _ = s.parseNativeTLVCard(player, loc, seq, payload)
	}
	if fc == nil {
		return
	}
	if existing := s.getCard(player, loc, seq); existing != nil {
		s.mergeAndSanitizeCard(existing, fc)
	} else if loc == LocMZone && seq >= 0 && seq < len(s.MZone[player]) && (fc.Code != 0 || fc.Pos != 0) {
		s.sanitizeUpdatedCard(fc)
		s.MZone[player][seq] = fc
	} else if loc == LocSZone && seq >= 0 && seq < len(s.SZone[player]) && (fc.Code != 0 || fc.Pos != 0) {
		s.sanitizeUpdatedCard(fc)
		s.SZone[player][seq] = fc
	}
}

func (s *DuelState) sanitizeUpdatedCard(fc *FieldCard) {
	if fc == nil {
		return
	}
	if !s.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
		s.MaskHiddenOpponentCard(fc)
		return
	}
	if fc.Code != 0 && (fc.ATK == -2 || fc.DEF == -2 || fc.Level == 0) {
		origATK, origDEF, origLv := fc.ATK, fc.DEF, fc.Level
		s.fillStats(fc)
		if origATK != -2 {
			fc.ATK = origATK
		}
		if origDEF != -2 {
			fc.DEF = origDEF
		}
		if origLv != 0 {
			fc.Level = origLv
		}
	}
	if fc.ATK == -2 {
		fc.ATK = 0
	}
	if fc.DEF == -2 {
		fc.DEF = 0
	}
	if fc.Counters < 0 {
		fc.Counters = 0
	}
}

func (s *DuelState) mergeAndSanitizeCard(dst, src *FieldCard) {
	if dst == nil || src == nil {
		return
	}
	if src.Pos != 0 {
		dst.Pos = src.Pos
	}
	if !s.IsCardVisibleToLocal(dst.Con, dst.Loc, dst.Seq, dst.Pos) {
		s.MaskHiddenOpponentCard(dst)
		return
	}
	if src.Code != 0 {
		prevCode := dst.Code
		dst.Code = src.Code
		if prevCode != src.Code {
			s.fillStats(dst)
		}
	}
	if src.Level != 0 {
		dst.Level = src.Level
	}
	if src.ATK != -2 {
		dst.ATK = src.ATK
	}
	if src.DEF != -2 {
		dst.DEF = src.DEF
	}
	if src.Overlays != nil {
		dst.Overlays = src.Overlays
	}
	if src.Counters >= 0 {
		dst.Counters = src.Counters
	}
}

func (s *DuelState) parseNativeTLVList(player int, loc uint32, buf []byte) []*FieldCard {
	var res []*FieldCard
	pos := 0
	seq := 0
	for pos < len(buf) {
		fc, consumed := s.parseNativeTLVCard(player, loc, seq, buf[pos:])
		if consumed <= 0 {
			break
		}
		res = append(res, fc)
		pos += consumed
		seq++
	}
	return res
}

func (s *DuelState) parseNativeTLVCard(player int, loc uint32, seq int, buf []byte) (*FieldCard, int) {
	const (
		qCode     uint32 = 0x1
		qPosition uint32 = 0x2
		qLevel    uint32 = 0x10
		qRank     uint32 = 0x20
		qAttack   uint32 = 0x100
		qDefense  uint32 = 0x200
		qOverlay  uint32 = 0x10000
		qCounters uint32 = 0x20000
		qEnd      uint32 = 0x80000000
	)
	if len(buf) < 2 {
		return nil, len(buf)
	}
	pos := 0
	chunkLen := int(binary.LittleEndian.Uint16(buf[pos : pos+2]))
	pos += 2
	if chunkLen == 0 {
		return nil, pos
	}
	fc := &FieldCard{Con: player, Loc: loc, Seq: seq, ATK: -2, DEF: -2, Counters: -1}
	for {
		if chunkLen < 4 || pos+chunkLen > len(buf) {
			return fc, len(buf)
		}
		tag := binary.LittleEndian.Uint32(buf[pos : pos+4])
		dataBuf := buf[pos+4 : pos+chunkLen]
		pos += chunkLen
		if tag == qEnd {
			break
		}
		switch tag {
		case qCode:
			if len(dataBuf) >= 4 {
				fc.Code = binary.LittleEndian.Uint32(dataBuf[0:4])
			}
		case qPosition:
			if len(dataBuf) >= 4 {
				fc.Pos = binary.LittleEndian.Uint32(dataBuf[0:4])
			}
		case qLevel:
			if len(dataBuf) >= 4 {
				if lv := binary.LittleEndian.Uint32(dataBuf[0:4]); lv > 0 {
					fc.Level = lv
				}
			}
		case qRank:
			if len(dataBuf) >= 4 {
				if rk := binary.LittleEndian.Uint32(dataBuf[0:4]); rk > 0 {
					fc.Level = rk
				}
			}
		case qAttack:
			if len(dataBuf) >= 4 {
				fc.ATK = int32(binary.LittleEndian.Uint32(dataBuf[0:4]))
			}
		case qDefense:
			if len(dataBuf) >= 4 {
				fc.DEF = int32(binary.LittleEndian.Uint32(dataBuf[0:4]))
			}
		case qOverlay:
			if len(dataBuf) >= 4 {
				rawCount := binary.LittleEndian.Uint32(dataBuf[0:4])
				maxCount := uint32((len(dataBuf) - 4) / 4)
				if rawCount > maxCount {
					rawCount = maxCount
				}
				oc := int(rawCount)
				ov := make([]uint32, 0, oc)
				for oi := 0; oi < oc; oi++ {
					ov = append(ov, binary.LittleEndian.Uint32(dataBuf[4+oi*4:]))
				}
				fc.Overlays = ov
			}
		case qCounters:
			if len(dataBuf) >= 4 {
				rawCount := binary.LittleEndian.Uint32(dataBuf[0:4])
				maxCount := uint32((len(dataBuf) - 4) / 4)
				if rawCount > maxCount {
					rawCount = maxCount
				}
				cc := int(rawCount)
				total := 0
				for ci := 0; ci < cc; ci++ {
					v := binary.LittleEndian.Uint32(dataBuf[4+ci*4:])
					total += int(v >> 16)
				}
				fc.Counters = total
			}
		}
		if pos+2 > len(buf) {
			break
		}
		chunkLen = int(binary.LittleEndian.Uint16(buf[pos : pos+2]))
		pos += 2
	}
	return fc, pos
}

func (s *DuelState) parseCompatQueryList(player int, loc uint32, buf []byte) []*FieldCard {
	var res []*FieldCard
	pos := 0
	seq := 0
	for pos+4 <= len(buf) {
		fc, consumed := s.parseCompatQueryCard(player, loc, seq, buf[pos:])
		if consumed <= 0 {
			break
		}
		res = append(res, fc)
		pos += consumed
		seq++
	}
	return res
}

// parseCompatQueryCard decodes classic YGOPro / SrvPro query blocks: [len:u32][flags:u32][fields...].
func (s *DuelState) parseCompatQueryCard(player int, loc uint32, seq int, buf []byte) (*FieldCard, int) {
	if len(buf) < 4 {
		return nil, len(buf)
	}
	blockLen := int(binary.LittleEndian.Uint32(buf[0:4]))
	if blockLen <= 4 {
		return nil, 4
	}
	if blockLen > len(buf) {
		blockLen = len(buf)
	}
	if blockLen < 8 {
		return nil, blockLen
	}
	flags := binary.LittleEndian.Uint32(buf[4:8])
	r := &byteReader{b: buf[8:blockLen]}
	fc := &FieldCard{Con: player, Loc: loc, Seq: seq, ATK: -2, DEF: -2, Counters: -1}

	if flags&0x1 != 0 { // QUERY_CODE
		fc.Code = r.u32()
	}
	if flags&0x2 != 0 { // QUERY_POSITION
		packed := r.u32()
		fc.Pos = (packed >> 24) & 0xff
	}
	if flags&0x4 != 0 { // QUERY_ALIAS
		_ = r.u32()
	}
	if flags&0x8 != 0 { // QUERY_TYPE
		_ = r.u32()
	}
	if flags&0x10 != 0 { // QUERY_LEVEL
		if lv := r.u32(); lv > 0 {
			fc.Level = lv
		}
	}
	if flags&0x20 != 0 { // QUERY_RANK
		if rk := r.u32(); rk > 0 {
			fc.Level = rk
		}
	}
	if flags&0x40 != 0 { // QUERY_ATTRIBUTE
		_ = r.u32()
	}
	if flags&0x80 != 0 { // QUERY_RACE
		_ = r.u32()
	}
	if flags&0x100 != 0 { // QUERY_ATTACK
		fc.ATK = int32(r.u32())
	}
	if flags&0x200 != 0 { // QUERY_DEFENSE
		fc.DEF = int32(r.u32())
	}
	if flags&0x400 != 0 { // QUERY_BASE_ATTACK
		_ = r.u32()
	}
	if flags&0x800 != 0 { // QUERY_BASE_DEFENSE
		_ = r.u32()
	}
	if flags&0x1000 != 0 { // QUERY_REASON
		_ = r.u32()
	}
	if flags&0x2000 != 0 { // QUERY_REASON_CARD
		_ = r.u32()
	}
	if flags&0x4000 != 0 { // QUERY_EQUIP_CARD
		_ = r.u32()
	}
	if flags&0x8000 != 0 { // QUERY_TARGET_CARD
		rawCount := r.u32()
		if maxCount := uint32(r.rem() / 4); rawCount > maxCount {
			rawCount = maxCount
		}
		for i := uint32(0); i < rawCount; i++ {
			_ = r.u32()
		}
	}
	if flags&0x10000 != 0 { // QUERY_OVERLAY_CARD
		rawCount := r.u32()
		if maxCount := uint32(r.rem() / 4); rawCount > maxCount {
			rawCount = maxCount
		}
		oc := int(rawCount)
		ov := make([]uint32, 0, oc)
		for i := 0; i < oc; i++ {
			ov = append(ov, r.u32())
		}
		fc.Overlays = ov
	}
	if flags&0x20000 != 0 { // QUERY_COUNTERS
		rawCount := r.u32()
		if maxCount := uint32(r.rem() / 4); rawCount > maxCount {
			rawCount = maxCount
		}
		total := 0
		for i := uint32(0); i < rawCount; i++ {
			v := r.u32()
			total += int(v >> 16)
		}
		fc.Counters = total
	}
	if flags&0x40000 != 0 { // QUERY_OWNER
		_ = r.u32()
	}
	if flags&0x80000 != 0 { // QUERY_STATUS (YGOPro bit)
		fc.Status = r.u32()
	}
	if flags&0x100000 != 0 { // QUERY_IS_DISABLED
		fc.Disabled = r.u32() != 0
	}
	if flags&0x200000 != 0 { // QUERY_IS_PUBLIC (YGOPro) / QUERY_STATUS (EDOPro)
		if v := r.u32(); v != 0 {
			if fc.Status == 0 && v > 1 {
				fc.Status = v
			} else {
				fc.Public = true
			}
		}
	}
	if flags&0x400000 != 0 { // QUERY_LSCALE / QUERY_IS_PUBLIC
		if r.rem() >= 4 {
			if v := r.u32(); v == 1 {
				fc.Public = true
			}
		}
	}
	return fc, blockLen
}
