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

// OpeningCheck describes the synthetic comparison, never the live opponent's
// actual hand. Completed counts only trials that reached a scoreable position.
type OpeningCheck struct {
	Runs      int    `json:"runs"`
	Trap      uint32 `json:"simulated_trap"`
	Late      bool   `json:"late"`
	Completed int    `json:"completed"`
	Fired     int    `json:"fired"`
	Changed   bool   `json:"changed"`
}

// The sidecar is already thinking. Give the dummy the same card in the
// pass-only search and in both replays so the prompt sequence is comparable.
func compareOpenings(root string, init handTestSnapshot, reply openingReply, deadline time.Time) ([]string, OpeningCheck) {
	var check OpeningCheck
	start := time.Now()
	if !start.Before(deadline) {
		return nil, check
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	if reply.card == 0 {
		reply.card = CardAshBlossom
	}
	if init.db != nil && init.db.Cards[reply.card] != nil && init.startHand > 0 {
		init.deal1 = PrepareDeckWithStartingHandForce(init.deal1, []uint32{reply.card}, false, true)
	} else {
		reply = openingReply{}
	}
	r := &ComboResult{setup: init, Opening: init.opening()}
	q := comboSearch{root: root, result: r, seen: map[string]int{}, queue: [][]comboChoice{nil}, limit: 10, byStarter: true,
		rank: func(st *DuelState) int { return boardValue(st, 0) }}
	// Once we have two finalists, start another branch only if both replays
	// should still fit. Allow one extra branch for the continuations after a
	// hand trap, which can run past the end of the original lines.
	for len(q.queue) > 0 && r.Runs < q.limit-2 && ctx.Err() == nil {
		if err := q.runUntil(ctx, r.Runs+1); err != nil {
			return nil, check
		}
		if len(r.Lines) > 0 && r.Lines[0].Won {
			break
		}
		if openingChallenger(r.Lines) >= 0 && time.Until(deadline) <= 4*time.Since(start)/time.Duration(r.Runs) {
			break
		}
	}
	check.Runs = r.Runs
	best := 0
	if other := openingChallenger(r.Lines); other >= 0 && ctx.Err() == nil {
		alt := init
		alt.deal0 = init.deal0.Clone()
		unknown := alt.deal0.Main[init.startHand:]
		slices.Sort(unknown)
		rand.New(rand.NewPCG(97, 53)).Shuffle(len(unknown), func(i, j int) { unknown[i], unknown[j] = unknown[j], unknown[i] })
		if reply.card != 0 || !slices.Equal(unknown, init.deal0.Main[init.startHand:]) {
			check.Trap, check.Late = reply.card, reply.late
			trial := openingTrial{reply: reply, recoveries: cachedOpeningRecoveries(root, init.deal0)}
			best = pairedOpening(ctx, r.Lines, other, func(line ComboLine) (int, bool) {
				check.Runs++
				score, ok := trial.replay(ctx, root, alt, line)
				if ok && ctx.Err() == nil {
					check.Completed++
					if trial.fired {
						check.Fired++
					}
				}
				return score, ok
			})
			check.Changed = best != 0
		}
	}
	if check.Runs == r.Runs && (len(r.Lines) == 0 || !r.Lines[0].Won) {
		if q.run(ctx) != nil {
			return nil, check
		}
		check.Runs = r.Runs
	}
	if len(r.Lines) == 0 || !r.Lines[0].Won && (r.Runs < 2 || r.Lines[0].Interactions == 0) {
		return nil, check
	}
	// A hypothetical response is never queued as a live action. If the
	// opponent actually intervenes, normal recovery rechecks the live board.
	return r.Lines[best].IdleActionKeys(), check
}

func firstIdleKey(path []comboChoice) string {
	for _, c := range path {
		if c.idleKey != "" {
			return c.idleKey
		}
	}
	return ""
}

func openingChallenger(lines []ComboLine) int {
	if len(lines) < 2 || lines[0].Won || lines[0].Interactions == 0 {
		return -1
	}
	lead := firstIdleKey(lines[0].path)
	for i := 1; i < len(lines); i++ {
		if key := firstIdleKey(lines[i].path); lead != "" && key != "" && key != lead && lines[i].Interactions > 0 {
			return i
		}
	}
	return -1
}

// Average scores over the same two draw orders. Never count a failed replay
// as a bad score or use the first half of an interrupted comparison.
func pairedOpening(ctx context.Context, lines []ComboLine, other int, score func(ComboLine) (int, bool)) int {
	if ctx.Err() != nil {
		return 0
	}
	a, ok := score(lines[0])
	if !ok || ctx.Err() != nil {
		return 0
	}
	b, ok := score(lines[other])
	if !ok || ctx.Err() != nil {
		return 0
	}
	if lines[other].Score+b > lines[0].Score+a {
		return other
	}
	return 0
}

func (trial *openingTrial) replay(ctx context.Context, root string, init handTestSnapshot, line ComboLine) (int, bool) {
	trial.fired = false
	if ctx.Err() != nil {
		return 0, false
	}
	st, engine, err := init.start(root, false, false)
	if err != nil {
		return 0, false
	}
	defer engine.Close()
	for index, choice := range line.path {
		prompt, ok := nextComboPrompt(ctx, st, engine)
		if !ok || st.Winner >= 0 || st.Turn > 1 {
			return 0, false
		}
		if choice.prompt == prompt && trial.reply.canRespond(st) {
			options := comboChoices(st, trial.reply.card, nil)
			if len(options) > 0 && options[0].step.Kind == "activate" && options[0].step.CardCode == trial.reply.card {
				sendComboChoice(st, engine, options[0])
				trial.fired = true
				return trial.continueAfterReply(ctx, st, engine, line.path[:index])
			}
		}
		if choice.prompt != prompt {
			p := st.ActivePrompt
			switch {
			case choice.idleKey != "" && p.Player == 0 && p.Kind == PromptIdleCmd:
				a, ok := routeOffer(st, 0, choice.idleKey)
				if !ok {
					return 0, false
				}
				choice.response = comboInt(int(idleWire(a)))
			case choice.step.Player == 0 && choice.step.Kind == "select" && p.Player == 0 && len(choice.prompt) > 0 && choice.prompt[0] == MsgSelectCard:
				d := openingDecision{prompt: choice.prompt, selected: choice.step.CardCode}
				choice.response = d.resolve(st, prompt)
				if len(choice.response) == 0 {
					return 0, false
				}
			default:
				return 0, false
			}
		}
		sendComboChoice(st, engine, choice)
	}
	if _, ok := nextComboPrompt(ctx, st, engine); !ok || st.Turn != 1 || st.Winner >= 0 || st.ActivePrompt.Player != 0 || st.ActivePrompt.Kind != PromptIdleCmd || !st.ActivePrompt.CanEP {
		return 0, false
	}
	engine.SyncFromCore(st)
	return boardValue(st, 0), true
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
			if z.loc == LocSZone && !botTrapSupported(st, me, fc.Code) {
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
			if z.loc == LocMZone && id == ryzealDetonator {
				// Each destruction consumes a material. Don't count an empty
				// Detonator, and cap the bonus for repeat use.
				strength = 0.5 * float64(min(3, len(fc.Overlays)))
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
