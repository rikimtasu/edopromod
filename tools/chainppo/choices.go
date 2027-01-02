package main

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"math"
	"slices"

	"edopbot/chainppo/policy"
	"edopbot/internal/carddb"
	"edopbot/internal/protocol"
	"edopbot/internal/search"
	"edopbot/internal/state"
)

// Multi-label targets: a hand trap, a negate, a starter and a board breaker.
// An incompletely observed private hand is not a negative training example.
func handTargets(hand []state.CardInstance, lookup *search.CardLookup) ([policy.Threats]float32, bool) {
	var labels [policy.Threats]float32
	roles := [policy.Threats]carddb.RoleMask{carddb.RoleHandTrap, carddb.RoleNegate | carddb.RoleOmniNegate, carddb.RoleStarter, carddb.RoleBoardBreaker}
	for _, card := range hand {
		cd := lookup.Get(card.Code)
		if cd == nil {
			return [policy.Threats]float32{}, false
		}
		for j, role := range roles {
			if cd.RoleMask.Has(role) {
				labels[j] = 1
			}
		}
	}
	return labels, true
}

type candidate struct {
	features  policy.Action
	response  []byte
	score     float64
	preferred bool
}

// The protocol masks all opponent selection codes. Resolve public field and
// graveyard cards from the acting player's view only. Keep private codes blank.
func targetCode(st *state.BoardState, me uint8, c protocol.SelectCardItem) uint32 {
	loc := c.Loc
	if loc.Controller == me {
		return c.Code
	}
	if loc.Controller > 1 {
		return 0
	}
	ps := &st.Players[loc.Controller]
	var card *state.CardInstance
	i := int(loc.Sequence)
	switch uint32(loc.Location) {
	case protocol.LocationMZone:
		if i < len(ps.MZone) {
			card = ps.MZone[i]
		}
	case protocol.LocationSZone:
		if i < len(ps.SZone) {
			card = ps.SZone[i]
		}
	case protocol.LocationGrave:
		if i < len(ps.Grave) {
			return ps.Grave[i].Code
		}
	case protocol.LocationRemoved:
		if i < len(ps.Removed) {
			card = &ps.Removed[i]
		}
	}
	if card != nil && card.Position&protocol.PosFaceUp != 0 {
		return card.Code
	}
	return 0
}

func describe(st *state.BoardState, lookup *search.CardLookup, me uint8, kind int, code uint32, desc uint64, loc protocol.LocInfo) policy.Action {
	var a policy.Action
	f := a.Features[:]
	effect(f[:32], lookup, code, desc, loc.Location)
	f[32+kind] = 1 // normal, special, activation, target
	if loc.Controller != me {
		f[36] = 1
	}
	if loc.Position&protocol.PosFaceUp != 0 {
		f[37] = 1
	}
	if uint32(loc.Location)&protocol.LocationOnField != 0 {
		f[38] = float32(min(loc.Sequence, 7)) / 7
	}
	if st.ActivatedThisTurn[code] > 0 {
		f[39] = 1
	}
	if cd := lookup.Get(code); cd != nil {
		f[40] = float32(cd.ATK) / 4000
		f[41] = float32(cd.DEF) / 4000
		f[42] = float32(cd.Level) / 12
		for j := 0; j < 3; j++ {
			if cd.Type&(1<<j) != 0 {
				f[43+j] = 1
			}
		}
	}
	return a
}

// Keep the exact wire responses, including distinct duplicate field slots.
// A phase change, set, forced selection or unsupported command stays tactical.
func candidates(st *state.BoardState, p protocol.Prompt, lookup *search.CardLookup, primary []byte) (string, []candidate) {
	var list []candidate
	var kind string
	add := func(a policy.Action, resp []byte) {
		preferred := bytes.Equal(resp, primary)
		score := 0.0
		if lookup != nil {
			score = search.ScorePromptAction(p, resp, st, lookup)
		}
		a.Features[46] = float32(math.Tanh(score / 10))
		if preferred {
			a.Features[47] = 1
		}
		list = append(list, candidate{a, resp, score, preferred})
	}
	switch q := p.(type) {
	case *protocol.SelectCardPrompt:
		if q.Min != 1 || q.Max != 1 || q.Cancelable || len(q.Cards) < 2 {
			return "", nil
		}
		kind = "target"
		// Apply the same visibility rules to the scorer and deduplication key.
		// Otherwise every masked graveyard target can collapse to one entry.
		view := *q
		view.Cards = slices.Clone(q.Cards)
		for i, c := range view.Cards {
			view.Cards[i].Code = targetCode(st, q.PlayerID, c)
		}
		p = &view
		for i, c := range view.Cards {
			add(describe(st, lookup, q.PlayerID, 3, c.Code, 0, c.Loc), protocol.EncodeCardListResponse([]uint32{uint32(i)}))
		}
	case *protocol.SelectIdleCmdPrompt:
		if st.Phase != protocol.PhaseMain1 && st.Phase != protocol.PhaseMain2 {
			return "", nil
		}
		kind = "combo"
		offers, err := search.LegalResponsesForSearch(q, st, lookup)
		if err != nil {
			return "", nil
		}
		for _, resp := range offers {
			if len(resp) != 4 {
				continue
			}
			cmd, idx := binary.LittleEndian.Uint16(resp), int(binary.LittleEndian.Uint16(resp[2:]))
			var item protocol.IdleCard
			var desc uint64
			var slot int
			switch cmd {
			case 0:
				item = q.Summonable[idx]
			case 1:
				item = q.SpSummonable[idx]
				slot = 1
			case 5:
				c := q.Activatables[idx]
				if c.ClientMode != 0 {
					continue
				}
				item = protocol.IdleCard{Code: c.Code, Controller: c.Controller, Location: c.Location, Sequence: c.Sequence}
				slot, desc = 2, c.Desc
			default:
				continue
			}
			loc := protocol.LocInfo{Controller: item.Controller, Location: item.Location, Sequence: item.Sequence}
			add(describe(st, lookup, q.PlayerID, slot, item.Code, desc, loc), resp)
		}
	default:
		return "", nil
	}
	// Only refine the bot's decision if its proposal is among the supported
	// choices. The first slot always represents that proposal.
	slices.SortStableFunc(list, func(a, b candidate) int {
		if a.preferred != b.preferred {
			if a.preferred {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.score, a.score)
	})
	if len(list) < 2 || !list[0].preferred {
		return "", nil
	}
	seen := make(map[string]bool)
	out := list[:0]
	for _, c := range list {
		key := search.CanonicalActionKey(p, c.response)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
		if len(out) == policy.MaxChoices {
			break
		}
	}
	if len(out) < 2 {
		return "", nil
	}
	// Start with 80% mass on EDOPBot's proposal regardless of menu width.
	out[0].features.Prior = float32(math.Log(4 * float64(len(out)-1)))
	return kind, out
}

func (s *seat) rank(p protocol.Prompt, lookup *search.CardLookup, primary []byte) (*decision, []byte) {
	kind, list := candidates(s.board, p, lookup, primary)
	if len(list) < 2 {
		return nil, primary
	}
	x := boardObservation(s.board, p.Player(), lookup, s.engine.BeliefTracker())
	if kind == "target" {
		x[53] = -1
		hint := s.board.LastSelectHint[p.Player()]
		if hint >= 500 && hint < 532 {
			x[64+int(hint-500)] = 1
		}
	} else {
		x[55] = -1
		copy(x[64:96], list[0].features.Features[:32])
	}
	actions := make([]policy.Action, len(list))
	for i, c := range list {
		actions[i] = c.features
	}
	d := sampleMenu(s.model, x, kind, actions, s.rng)
	return &d, list[d.choice.Picked].response
}
