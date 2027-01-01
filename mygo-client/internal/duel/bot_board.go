package duel

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"edopromod/mygo-client/internal/data"
)

// Only the acting seat's opening hand and deck contents are known. Replace
// future draws with a reproducible sample independent of the actual order.
func (s *Session) boardOpeningLocked() *handTestSnapshot {
	st := s.State
	if s.openingCompared || s.Mode != "solo" || !s.botTactics.canReplan() || st.PassOnlyWall || st.TakeOverOpponent ||
		st.IsRushDuel() || st.Turn != 1 || st.Phase != PhaseMain1 || st.ActivePrompt.Kind != PromptIdleCmd || st.ActivePrompt.Player != 0 {
		return nil
	}
	s.openingCompared = true
	me := st.mapPlayer(0)
	d := s.dealtPlayer
	if me == 1 {
		d = s.dealtBot
	}
	n := s.dealtStartHand
	if d == nil || n <= 0 || n > len(d.Main) || len(st.Hand[me]) != n || st.TurnSummons[me] != 0 || len(st.UsedThisTurn) != 0 || len(st.Grave[me]) != 0 || len(st.Removed[me]) != 0 {
		return nil
	}
	deck := d.Clone()
	unknown := deck.Main[n:]
	slices.Sort(unknown)
	rng := rand.New(rand.NewPCG(17, 47))
	rng.Shuffle(len(unknown), func(i, j int) { unknown[i], unknown[j] = unknown[j], unknown[i] })
	dummy := &data.Deck{}
	for range max(40, n) {
		dummy.Main = append(dummy.Main, 89631139)
	}
	return &handTestSnapshot{db: st.DB, coreKind: CoreYGOPro, flags: st.DuelFlags | DUEL_PSEUDO_SHUFFLE, startLP: st.StartLP, startHand: n, deal0: deck, deal1: dummy}
}

// The sidecar is already thinking. Limit this independent search to the
// opening window and retain only routes that reached an actual idle prompt.
func compareOpenings(root string, init handTestSnapshot, deadline time.Time) []string {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	r := &ComboResult{setup: init, Opening: init.opening()}
	q := comboSearch{root: root, result: r, seen: map[string]int{}, queue: [][]comboChoice{nil}, limit: 10,
		rank: func(st *DuelState) int { return boardValue(st, 0) }}
	if err := q.run(ctx); err != nil {
		return nil
	}
	if len(r.Lines) == 0 || !r.Lines[0].Won && (r.Runs < 2 || r.Lines[0].Interactions == 0) {
		return nil
	}
	var keys []string
	for _, c := range r.Lines[0].path {
		if c.idleKey != "" {
			keys = append(keys, c.idleKey)
		}
	}
	return keys
}

// Use zone-specific effects. A monster's graveyard negate contributes only
// after it has actually reached the graveyard.
func boardValue(st *DuelState, me int) int {
	value := 0
	seen := map[uint32]bool{}
	for _, z := range []struct {
		loc   uint32
		cards []*FieldCard
	}{
		{LocMZone, st.MZone[me][:]}, {LocSZone, st.SZone[me][:]}, {LocHand, st.Hand[me]}, {LocGrave, st.Grave[me]},
	} {
		for _, fc := range z.cards {
			if fc == nil {
				continue
			}
			if z.loc == LocHand {
				value += 6
			}
			if z.loc == LocMZone && fc.IsFaceUp() {
				value += 3 + int(max(fc.ATK, 0))/500
			}
			if fc.Code == 0 || fc.Disabled || z.loc == LocMZone && !fc.IsFaceUp() {
				continue
			}
			id := botPrint(st, fc.Code)
			if seen[id] {
				continue
			}
			c := botCard(st, fc.Code)
			if c == nil {
				continue
			}
			ir := st.CardIR(fc.Code)
			strength := ir.InterruptForce(z.loc, !fc.IsFaceUp(), c.IsTrap(), c.Type&data.TypeQuickPlay != 0)
			strength = max(strength, ir.FloodgateForce(z.loc, !fc.IsFaceUp()))
			if z.loc == LocMZone && botMonsterNegate(st, fc.Code) {
				strength = 1
			}
			if strength > 0 {
				seen[id] = true
				value += int(32 * strength)
			} else if z.loc == LocHand && (botCardHasNormalSummonValue(st, c) || ir.HasOpAction("SEARCH_DECK")) {
				seen[id] = true
				value += 6
			}
		}
	}
	if st.Phase == PhaseMain1 && st.ActivePrompt.CanBP {
		plan := projectedBattle(st, me)
		if plan.Lethal {
			return value + 10000
		}
		value += plan.TotalDamage / 100
	}
	if st.LP[me] > 0 && projectedBattle(st, 1-me).Lethal {
		value -= 1000
	}
	return value
}

func smallLink(st *DuelState, a ActionOption) bool {
	c := botCard(st, a.Code)
	return a.Category == 1 && a.Loc == LocExtra && c != nil && c.IsLink() && c.Level() == 1 && !botCardHasSummonValue(st, a.Code)
}

func (t *botTactics) takeRoute(st *DuelState, me int) (ActionOption, bool) {
	if len(t.route) == 0 {
		return ActionOption{}, false
	}
	if st.Turn == 1 && st.Phase == PhaseMain1 && t.routeAt == interruptionAt(st, me) {
		if a, ok := routeOffer(st, me, t.route[0]); ok {
			t.route = t.route[1:]
			return a, true
		}
	}
	t.route = nil
	return ActionOption{}, false
}

func (t *botTactics) nextBoardPlay(st *DuelState, me int, chosen ActionOption, ending bool) (ActionOption, bool) {
	turn := &st.botReads.turn[me]
	if a, ok := t.takeRoute(st, me); ok {
		return a, true
	}
	if ending || chosen.Category != 1 || chosen.Loc != LocExtra || botMonsterNegate(st, chosen.Code) {
		return ActionOption{}, false
	}
	// With only one monster, conventional Link-1 offers consume the same
	// material. Never assume which subset a larger summon would consume.
	seq := -1
	for i, fc := range st.MZone[me] {
		if fc == nil {
			continue
		}
		if seq >= 0 || !fc.IsFaceUp() {
			return ActionOption{}, false
		}
		seq = i
	}
	if seq < 0 {
		return ActionOption{}, false
	}
	if !smallLink(st, chosen) {
		return ActionOption{}, false
	}
	var best ActionOption
	bestScore, threshold := -100000, 100000
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || a.Category != 1 || a.Loc != LocExtra || turn.redirected[a.redirectKey()] {
			continue
		}
		c := botCard(st, a.Code)
		if c == nil || !c.IsLink() || c.Level() != 1 || c.ATK < 0 {
			continue
		}
		trial := *st
		trial.MZone[me][seq] = &FieldCard{Code: a.Code, Con: me, Loc: LocMZone, Seq: seq, Pos: PosFaceUpAttack, ATK: c.ATK}
		score := boardValue(&trial, me)
		if a.Code == chosen.Code {
			threshold = score + 5
		}
		if score > bestScore {
			best, bestScore = a, score
		}
	}
	return best, bestScore > threshold
}
