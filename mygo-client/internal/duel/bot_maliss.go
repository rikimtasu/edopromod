package duel

import (
	"bytes"
	"slices"
)

const (
	malissDormouse    = 32061192
	malissRabbit      = 69272449
	malissCat         = 96676583
	malissHare        = 20938824
	malissUnderground = 68337209
	malissTB11        = 57111661
	malissBinder      = 95454996
	malissCrypter     = 21848500
)

func malissReturnCost(code uint32) int {
	switch code {
	case malissDormouse, malissRabbit, malissCat:
		return 300
	case malissBinder, malissCrypter, 68059897: // Red Ransom
		return 900
	}
	return 0
}

func malissFuel(st *DuelState, me int) bool {
	for _, fc := range st.Removed[me] {
		if fc.IsFaceUp() {
			if c := botCard(st, fc.Code); c != nil && slices.Contains(c.SetcodeList(), uint16(0x1bf)) {
				return true
			}
		}
	}
	return false
}

// Re-evaluate the next step from the core's offers after every resolution.
// A field ignition can still be live after the same card revived or triggered.
func malissContinuation(st *DuelState, me int, chosen ActionOption, ending bool) (uint32, string) {
	link := botCard(st, chosen.Code)
	if !ending && (chosen.Category != 1 || chosen.Loc != LocExtra || link == nil || !link.IsLink() || botMonsterNegate(st, chosen.Code)) {
		return 0, ""
	}
	turn := &st.botReads.turn[me]
	var binder, crypter, trap, hare ActionOption
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || turn.redirected[a.redirectKey()] {
			continue
		}
		id := botPrint(st, a.Code)
		if a.Category == 1 && a.Loc == LocExtra {
			switch id {
			case malissBinder:
				binder = a
			case malissCrypter:
				crypter = a
			}
		}
		if a.Category != 5 {
			continue
		}
		switch a.Loc {
		case LocMZone:
			fc := st.getCard(me, LocMZone, a.Seq)
			if !fc.IsFaceUp() || fc.Disabled || fc.Code != a.Code {
				continue
			}
			if id == malissBinder {
				return idleWire(a), "Set a Maliss Trap with White Binder before spending it as material."
			}
			if id == malissDormouse && st.LP[me] > 300 {
				return idleWire(a), "Use Dormouse to find a returning monster before linking."
			}
		case LocSZone:
			if id == malissTB11 && !turn.activated[a.Code] {
				trap = a
			}
		case LocHand:
			if id == malissHare && !turn.activated[a.Code] {
				hare = a
			}
		}
	}
	foes, _ := botFieldMonsterSummary(st, 1-me)
	if !ending && (link.Level() > 3 || (foes > 0 && botCardDescHas(link, "banish"))) {
		return 0, ""
	}
	if crypter.Code != 0 && malissFuel(st, me) && (foes > 0 || botFieldSTCount(st, 1-me) > 0 || binder.Code == 0) {
		return idleWire(crypter), "Use a banished Maliss card to enable Hearts Crypter's removal."
	}
	if binder.Code != 0 {
		return idleWire(binder), "Link into White Binder for graveyard banishment and a Trap."
	}
	if crypter.Code != 0 || st.LP[me] <= 300 {
		return 0, ""
	}
	// TB-11 can add a third body if the monster banished for its cost can return.
	for _, fc := range st.MZone[me] {
		if !fc.IsFaceUp() {
			continue
		}
		id := botPrint(st, fc.Code)
		if malissReturnCost(id) == 300 && !turn.banishedEffect[id] && trap.Code != 0 {
			return idleWire(trap), "Extend with TB-11 while a Maliss monster can still return."
		}
	}
	if hare.Code != 0 {
		for _, fc := range st.Grave[me] {
			if fc != nil && malissReturnCost(botPrint(st, fc.Code)) == 300 {
				return idleWire(hare), "Extend with March Hare using a Maliss monster in the GY."
			}
		}
	}
	return 0, ""
}

func malissTrigger(st *DuelState, me int, raw uint32) (uint32, string) {
	p := st.ActivePrompt
	if raw > 1 {
		return raw, ""
	}
	id := botPrint(st, p.EffectCode)
	if p.EffectLoc == LocRemoved {
		if cost := malissReturnCost(id); cost != 0 {
			if st.LP[me] <= cost {
				return 0, "Avoid spending the last LP on a return effect."
			}
			if st.TurnPlayer == me && !st.botReads.turn[1-me].maxxC && (st.Phase == PhaseMain1 || st.Phase == PhaseMain2) {
				return 1, "Bring back the banished Maliss monster for the next Link Summon."
			}
		}
	}
	if p.EffectLoc == LocMZone && id == malissRabbit {
		return 1, "Set a Maliss Trap with White Rabbit."
	}
	return raw, ""
}

// Only redirect a recognized, single-card response. A cancel, multi-target
// selection or an unknown encoding belongs to the original policy.
func malissSelection(st *DuelState, resp []byte) ([]byte, string) {
	p := st.ActivePrompt
	if p.Min != 1 || p.Max != 1 || len(p.Cards) < 2 || p.Player < 0 || p.Player > 1 {
		return resp, ""
	}
	me := st.mapPlayer(uint8(p.Player))
	if st.TurnPlayer != me || st.botReads.turn[1-me].maxxC {
		return resp, ""
	}
	var source uint32
	for _, link := range st.ChainStack {
		if !link.Negated && !link.Solved && link.Con == me && (link.Solving || link.Code == malissTB11) {
			source = botPrint(st, link.Code)
		}
	}
	set := p.SelectHint == 510 && source == malissRabbit
	banish := p.SelectHint == 503 && (source == malissDormouse || source == malissUnderground || source == malissHare || source == malissTB11)
	if !set && !banish || st.LP[me] <= 300 {
		return resp, ""
	}
	best, selected, score := -1, -1, 0
	for _, ch := range p.Cards {
		if ch.Con != me || source == malissTB11 && ch.Loc != LocMZone {
			return resp, ""
		}
		if bytes.Equal(resp, encodeCardSelection([]int{ch.Index}, st.CompatMode)) {
			selected = ch.Index
		}
		id := botPrint(st, ch.effectiveCode())
		value := 0
		if set && id == malissTB11 && !st.botReads.turn[me].activated[id] {
			value = 1
		}
		if banish && !st.botReads.turn[me].banishedEffect[id] {
			switch id {
			case malissRabbit:
				value = 3
			case malissDormouse:
				value = 2
			case malissCat:
				value = 1
			}
			if value > 0 && ch.Loc != LocHand {
				value += 3
			}
		}
		if value > score {
			best, score = ch.Index, value
		}
	}
	if best < 0 || selected < 0 || selected == best {
		return resp, ""
	}
	return encodeCardSelection([]int{best}, st.CompatMode), "Choose a Maliss target that can extend the current line."
}
