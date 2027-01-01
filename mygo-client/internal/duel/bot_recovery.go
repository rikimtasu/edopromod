package duel

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A route planned after an interruption can still be played. Only a *new*
// response or negation invalidates it, even if the same card fires twice.
type interruptionStamp struct {
	responses int
	negations int
}

func interruptionAt(st *DuelState, me int) interruptionStamp {
	opp := st.botReads.turn[1-me]
	return interruptionStamp{max(opp.activations, len(opp.activated)), st.botReads.turn[me].negations}
}

func (t *botTactics) canReplan() bool {
	return t.level >= 400 && (t.style == "Combo" || t.style == "Adaptive" || t.style == "Competitive")
}

func routeOffer(st *DuelState, me int, key string) (ActionOption, bool) {
	turn := &st.botReads.turn[me]
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || a.Code == 0 || turn.redirected[a.redirectKey()] || canonicalIdleActionKey(a) != key {
			continue
		}
		if a.Category == 5 && (a.Code == turn.negated || a.Loc == LocHand && isKeepInHandHandtrap(a.Code)) {
			continue
		}
		return a, true
	}
	return ActionOption{}, false
}

// Store the CPU's own idle choices and the timing of public opposing effects.
// Never record the opponent's prompt, hand, draw order or selection indices.
type publicResponse struct {
	After int    `json:"after"`
	Code  uint32 `json:"code"`
}

type recoveryLine struct {
	Prefix    []string         `json:"prefix"`
	Responses []publicResponse `json:"responses,omitempty"`
	Actions   []string         `json:"actions"`
}

type openingHistory struct {
	start     handTestSnapshot
	signature string
	actions   []string
	responses []publicResponse
	decisions []openingDecision
	checked   interruptionStamp
	attempts  int
	pending   *recoveryLine
	before    int
	confirmed []recoveryLine
}

type recoverySearch struct {
	start     handTestSnapshot
	line      recoveryLine
	position  string
	hand      []uint32
	stamp     interruptionStamp
	decisions []openingDecision
	matched   bool
}

// Some UI perspectives mask the CPU's cards. Only use known cards from the
// acting seat; never substitute the actual deck order to fill in a blank.
func knownOpeningHand(st *DuelState, me int) []uint32 {
	var ids []uint32
	for _, card := range st.Hand[me] {
		if card != nil && card.Code != 0 {
			ids = append(ids, card.Code)
		}
	}
	slices.Sort(ids)
	return ids
}

func (r *recoverySearch) matches(st *DuelState, me int) bool {
	if interruptionAt(st, me) != r.stamp || recoveryPosition(st, me) != r.position {
		return false
	}
	// Compare multisets, including duplicate copies, even if the order of
	// cards in hand changed after a search.
	remaining := r.hand
	for _, id := range knownOpeningHand(st, me) {
		if len(remaining) > 0 && remaining[0] == id {
			remaining = remaining[1:]
		}
	}
	return len(remaining) == 0
}

// Transient CPU decisions between idle offers. Only the isolated simulation
// consumes these responses, and only against the identical prompt. For deck
// searches the same card may have a different index in the sampled order.
type openingDecision struct {
	after    int
	kind     PromptKind
	prompt   string
	response []byte
	selected uint32
}

func (d openingDecision) resolve(st *DuelState, prompt string) []byte {
	if d.prompt == prompt {
		return d.response
	}
	p := st.ActivePrompt
	if d.selected != 0 && p.Kind == PromptSelectCard && p.Min == 1 && p.Max == 1 {
		for _, card := range p.Cards {
			if card.Con == 0 && card.Loc == LocDeck && card.effectiveCode() == d.selected {
				return encodeCardSelection([]int{card.Index}, st.CompatMode)
			}
		}
	}
	return nil
}

// Compare in acting-seat order. Ignore the identities of concealed opposing
// cards, and compare all offered commands by effect key, not by wire index.
func recoveryPosition(st *DuelState, me int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d/%d/%d/%d/%t/%t", st.Turn, st.Phase, st.DeckCount[me], st.ExtraCount[me], st.ActivePrompt.CanEP, st.ActivePrompt.CanBP)
	for _, seat := range []int{me, 1 - me} {
		fmt.Fprintf(&b, "|%d/%d/%d", st.LP[seat], len(st.Hand[seat]), st.TurnSummons[seat])
		for _, zone := range [][]*FieldCard{st.MZone[seat][:], st.SZone[seat][:], st.Grave[seat], st.Removed[seat]} {
			b.WriteByte('|')
			for seq, fc := range zone {
				if fc == nil {
					continue
				}
				if seat != me && fc.Pos&PosFaceDown != 0 {
					fmt.Fprintf(&b, "%d:set;", seq)
					continue
				}
				fmt.Fprintf(&b, "%d:%d:%d:%t:%d:%d:%d:%v;", seq, fc.Code, fc.Pos, fc.Disabled, fc.ATK, fc.DEF, fc.Counters, fc.Overlays)
			}
		}
	}
	var offers []string
	for _, a := range st.ActivePrompt.Actions {
		if a.Con == me {
			offers = append(offers, canonicalIdleActionKey(a))
		}
	}
	slices.Sort(offers)
	b.WriteString(strings.Join(offers, ","))
	return b.String()
}

// Resolve the observed prefix in an isolated core. The sampled deck and
// default target choices may diverge; in that case discard the entire search.
func (r *recoverySearch) reach(ctx context.Context, st *DuelState, engine DuelEngine) (string, bool) {
	played, fired, decision := 0, 0, 0
	for range 96 {
		prompt, ok := nextComboPrompt(ctx, st, engine)
		if !ok || st.Winner >= 0 || st.Turn > 1 || ctx.Err() != nil {
			break
		}
		p := st.ActivePrompt
		if p.Player == 0 && p.Kind == PromptIdleCmd {
			if played == len(r.line.Prefix) {
				engine.SyncFromCore(st)
				ok := fired == len(r.line.Responses) && r.matches(st, 0)
				r.matched = r.matched || ok
				return prompt, ok
			}
			key := r.line.Prefix[played]
			idx := slices.IndexFunc(p.Actions, func(a ActionOption) bool { return a.Con == 0 && canonicalIdleActionKey(a) == key })
			if idx < 0 {
				break
			}
			sendComboChoice(st, engine, comboChoice{response: comboInt(int(idleWire(p.Actions[idx])))})
			played++
			continue
		}
		if p.Player == 0 {
			for decision < len(r.decisions) && r.decisions[decision].after < played {
				decision++
			}
			for decision < len(r.decisions) && r.decisions[decision].after == played && r.decisions[decision].kind != p.Kind {
				// Opposing pass windows can differ with a sampled hand. Don't
				// drop a later target or placement choice for an empty chain.
				if p.Kind == PromptSelectChain && len(p.Cards) == 0 {
					break
				}
				decision++
			}
			if decision < len(r.decisions) && r.decisions[decision].after == played && r.decisions[decision].kind == p.Kind {
				resp := r.decisions[decision].resolve(st, prompt)
				decision++
				if len(resp) != 0 {
					sendComboChoice(st, engine, comboChoice{response: resp})
					continue
				}
			}
		}
		var trap uint32
		if fired < len(r.line.Responses) && r.line.Responses[fired].After == played {
			trap = r.line.Responses[fired].Code
		}
		options := comboChoices(st, trap, nil)
		if len(options) == 0 {
			break
		}
		if p.Player == 1 && options[0].step.Kind == "activate" {
			if trap == 0 || options[0].step.CardCode != trap {
				break
			}
			fired++
		}
		sendComboChoice(st, engine, options[0])
	}
	return "", false
}

// A learned route only changes exploration order. Its first move and every
// continuation must still be offered by the core in this branch.
func preferContinuation(options, path []comboChoice, prior []string) {
	for _, step := range path {
		if step.idleKey != "" {
			if len(prior) == 0 || prior[0] != step.idleKey {
				return
			}
			prior = prior[1:]
		}
	}
	if len(prior) != 0 {
		for i, option := range options {
			if option.idleKey == prior[0] {
				options[i], options[0] = options[0], options[i]
				return
			}
		}
	}
}

func (r *recoverySearch) solve(root string, deadline time.Time) []string {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	if ctx.Err() != nil {
		return nil
	}
	init := r.start
	var traps []uint32
	for _, response := range r.line.Responses {
		traps = append(traps, response.Code)
	}
	init.deal1 = PrepareDeckWithStartingHandForce(init.deal1, traps, false, true)
	result := &ComboResult{setup: init, Opening: init.opening()}
	q := comboSearch{root: root, result: result, seen: map[string]int{}, queue: [][]comboChoice{nil}, limit: 8,
		resume: r.reach, opts: ComboOptions{Goal: ComboInteractions}, rank: func(st *DuelState) int {
			return boardValue(st, 0) + 50*recoveryThreats(st, 0)
		}}
	if entry, ok := LookupLearnedDeckCombos(root, init.deal0); ok {
		for _, prior := range entry.Recoveries {
			if slices.Equal(prior.Prefix, r.line.Prefix) && slices.Equal(prior.Responses, r.line.Responses) {
				q.prefer = prior.Actions
				break
			}
		}
	}
	if q.run(ctx) != nil {
		return nil
	}
	for _, line := range result.Lines {
		if keys := line.IdleActionKeys(); usefulBoard(line) && len(keys) > 0 {
			return keys
		}
	}
	return nil
}

func (s *Session) stopRecoveryLocked() {
	if h := s.recovery; h != nil {
		h.start = handTestSnapshot{}
		h.decisions = nil
		h.pending = nil
		s.botTactics.route = nil
	}
}

func (s *Session) observeRecoveryLocked(msg uint8) {
	h := s.recovery
	if h == nil || h.start.deal0 == nil {
		return
	}
	st := s.State
	if msg == MsgRetry || st.Turn > 1 || st.TakeOverOpponent || st.PassOnlyWall {
		s.stopRecoveryLocked()
		return
	}
	if msg == MsgChaining && len(st.ChainStack) != 0 {
		link := st.ChainStack[len(st.ChainStack)-1]
		if link.Con == st.mapPlayer(1) {
			h.responses = append(h.responses, publicResponse{len(h.actions), link.Code})
		}
	}
}

func (s *Session) recordOpeningChoiceLocked(packet RawPacket, resp []byte) {
	p := s.State.ActivePrompt
	h := s.recovery
	if h == nil || h.start.deal0 == nil || s.State.Turn != 1 || s.State.Phase != PhaseMain1 || p.Player != 0 || len(resp) == 0 {
		return
	}
	if p.Kind != PromptIdleCmd {
		if len(h.decisions) >= 96 || packet.Type == 0 || p.Kind == PromptSelectChain && len(p.Cards) == 0 {
			return
		}
		d := openingDecision{after: len(h.actions), kind: p.Kind, prompt: string([]byte{packet.Type}) + string(packet.Data), response: slices.Clone(resp)}
		if p.Kind == PromptSelectCard && p.Min == 1 && p.Max == 1 && s.State.CompatMode && len(resp) >= 2 && resp[0] == 1 {
			for _, card := range p.Cards {
				if card.Index == int(resp[1]) && card.Loc == LocDeck && card.Con == s.State.mapPlayer(0) {
					d.selected = card.effectiveCode()
				}
			}
		}
		h.decisions = append(h.decisions, d)
		return
	}
	if len(resp) != 4 {
		return
	}
	for _, a := range p.Actions {
		if idleWire(a) == binary.LittleEndian.Uint32(resp) && a.Con == s.State.mapPlayer(0) {
			h.actions = append(h.actions, canonicalIdleActionKey(a))
			return
		}
	}
}

func recoveryThreats(st *DuelState, me int) int {
	seen := map[uint32]bool{}
	for _, zone := range [][]*FieldCard{st.MZone[me][:], st.SZone[me][:], st.Grave[me]} {
		for _, fc := range zone {
			if fc == nil || fc.Code == 0 || fc.Disabled || fc.Loc != LocGrave && !fc.IsFaceUp() {
				continue
			}
			if fc.Loc == LocMZone && isComboTurn1WastedHandtrap(st, fc.Code) {
				continue
			}
			if fc.Loc == LocGrave && st.CardIR(fc.Code).InterruptForce(LocGrave, false, false, false) > 0 || fc.Loc != LocGrave && comboDisruption(st, fc) {
				seen[botPrint(st, fc.Code)] = true
			}
		}
	}
	return len(seen)
}

// Only learn a sequence actually sent to the live core, followed by a new
// interaction at a subsequent idle prompt. A simulated board is insufficient.
func (h *openingHistory) confirm(st *DuelState, me int, stamp interruptionStamp) {
	line := h.pending
	if line == nil {
		return
	}
	played := h.actions[len(line.Prefix):]
	if stamp != h.checked || len(played) > 8 {
		h.pending = nil
		return
	}
	if len(played) < len(line.Actions) && slices.Equal(played, line.Actions[:len(played)]) {
		return // the planned play still needs its payoff
	}
	// The sidecar can also recover independently. Learn the path actually
	// played, even when a proposed continuation was declined or unavailable.
	if len(played) > 0 && recoveryThreats(st, me) > h.before {
		line.Actions = slices.Clone(played)
		h.confirmed = append(h.confirmed, *line)
		h.pending = nil
	}
}

func (s *Session) recoveryLocked() *recoverySearch {
	st, t, h := s.State, &s.botTactics, s.recovery
	if h == nil || h.start.deal0 == nil || !t.canReplan() || s.Mode != "solo" || st.Turn != 1 || st.Phase != PhaseMain1 ||
		st.ActivePrompt.Kind != PromptIdleCmd || st.ActivePrompt.Player != 0 || st.TakeOverOpponent || len(st.ChainStack) != 0 {
		return nil
	}
	me := st.mapPlayer(0)
	stamp := interruptionAt(st, me)
	previous := len(h.confirmed)
	h.confirm(st, me, stamp)
	if t.log && len(h.confirmed) > previous {
		st.AddLog("CPU · Recorded a continuation that reached a new interaction.")
	}
	changed := stamp != h.checked
	if !changed && len(t.route) != 0 {
		_, offered := routeOffer(st, me, t.route[0])
		changed = !offered
	}
	// When the initial comparison ended at an intermediate board, allow
	// one extension search if the live core still offers an engine play.
	if !changed && h.attempts == 0 && t.openingSteps > 0 && len(t.route) == 0 && len(h.actions) == t.openingSteps {
		for _, a := range st.ActivePrompt.Actions {
			if a.Con == me && !st.botReads.turn[me].redirected[a.redirectKey()] &&
				(t.starter(st, me, a) || freeSummonOffer(st, me, a) || a.Category == 1 && botCardHasSummonValue(st, a.Code)) {
				changed = true
				break
			}
		}
	}
	if !changed {
		return nil
	}
	h.checked = stamp
	t.route, t.replanned, h.pending = nil, false, nil
	if h.attempts >= 2 || len(h.actions) == 0 || len(h.actions) > 24 || len(h.responses) > h.start.startHand ||
		st.botReads.turn[1-me].maxxC || len(st.ActivePrompt.Actions) == 0 {
		return nil
	}
	for _, response := range h.responses {
		if !slices.Contains(validationTraps, response.Code) && !slices.Contains([]uint32{CardEffectVeiler, 59438930, 73642296, 24508238}, response.Code) {
			return nil
		}
	}
	h.attempts++
	h.pending = &recoveryLine{Prefix: slices.Clone(h.actions), Responses: slices.Clone(h.responses)}
	h.before = recoveryThreats(st, me)
	return &recoverySearch{start: h.start, stamp: stamp, position: recoveryPosition(st, me), hand: knownOpeningHand(st, me),
		decisions: slices.Clone(h.decisions), line: *h.pending}
}

func (s *Session) installRecoveryLocked(job *recoverySearch, keys []string) {
	if job.matched {
		s.recoveryMatches++
	}
	st := s.State
	if s.botTactics.log && len(keys) == 0 {
		if job.matched {
			st.AddLog("CPU · No stronger continuation found within the search budget.")
		} else {
			st.AddLog("CPU · Could not reproduce this board. Keeping the live decision.")
		}
	}
	me := st.mapPlayer(0)
	if len(keys) == 0 || s.recovery == nil || st.ActivePrompt.Kind != PromptIdleCmd || st.ActivePrompt.Player != 0 ||
		st.TakeOverOpponent || !job.matches(st, me) {
		return
	}
	if _, ok := routeOffer(st, me, keys[0]); !ok {
		return
	}
	t := &s.botTactics
	t.route, t.replanned, t.routeAt = keys, true, job.stamp
	if s.recovery.pending != nil {
		s.recovery.pending.Actions = keys
	}
	s.recoveryPlans++
}
