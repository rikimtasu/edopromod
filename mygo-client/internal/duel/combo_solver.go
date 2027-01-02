package duel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
)

type ComboGoal string

const (
	ComboBoard        ComboGoal = "board"
	ComboInteractions ComboGoal = "interruptions"
	ComboResources    ComboGoal = "resources"
	ComboShortest     ComboGoal = "shortest"
	ComboWin          ComboGoal = "win"
)

type ComboOptions struct {
	Goal     ComboGoal
	Targets  []uint32 // require these face-up cards, respecting multiplicity
	HandTrap uint32   // zero: pass optional opponent responses
	Deep     bool
	Sample   bool
}

type ComboLine struct {
	Guide                     data.DeckComboGuide
	Score, Hand, Interactions int
	Won, Interrupted          bool
	summoned                  []uint32 // includes effect summons that didn't need a player decision
	path                      []comboChoice
	indices                   []int // wire prompt before each visible decision
}

// Fork returns the first visible decision where two lines diverge.
func (l ComboLine) Fork(other ComboLine) int {
	for i := 0; i < min(len(l.indices), len(other.indices)); i++ {
		a, b := l.path[l.indices[i]], other.path[other.indices[i]]
		if l.indices[i] != other.indices[i] || a.prompt != b.prompt || !slices.Equal(a.response, b.response) {
			return i
		}
	}
	return min(len(l.indices), len(other.indices))
}

type ComboResult struct {
	Lines                               []ComboLine
	Opening                             []uint32
	Runs, Merged, Rejected              int
	Limited                             bool
	Elapsed                             time.Duration
	Samples, Hits, TotalScore           int
	WithStarter, WithExtender, Retained ComboRate
	Goal                                ComboGoal
	Targets                             []uint32
	Trap                                uint32
	Baseline                            *ComboLine
	setup                               handTestSnapshot
	source                              *data.Deck
	trapPlayed, replayMismatch          bool
}

type ComboRate struct{ Hits, Hands int }

func (c *ComboRate) count(present, hit bool) {
	if present {
		c.Hands++
		if hit {
			c.Hits++
		}
	}
}

type comboSearch struct {
	byStarter bool                                                         // Solo compares routes that may converge after different first plays.
	rank      func(*DuelState) int                                         // optional Solo evaluation of a resolved position
	resume    func(context.Context, *DuelState, DuelEngine) (string, bool) // leave the core at a verified live decision
	prefer    []string                                                     // previously successful idle actions, only for branch ordering
	root      string
	opts      ComboOptions
	result    *ComboResult
	seen      map[string]int
	queue     [][]comboChoice
	limit     int
	follow    []comboChoice // exact baseline until the first legal interruption
}

// SolveCombos always starts at the deal, never the live board. Each worker owns
// its core and state; the session lock is only held to take the snapshot.
func (s *Session) SolveCombos(ctx context.Context, opts ComboOptions) (*ComboResult, error) {
	s.mu.Lock()
	if s.Mode != "handtest" || s.closed || s.handTestInit == nil {
		s.mu.Unlock()
		return nil, errors.New("combo search requires a local Hand Test")
	}
	init, root := *s.handTestInit, s.Root
	s.mu.Unlock()
	start := time.Now()
	source := init.deal1
	if opts.HandTrap != 0 {
		if init.db == nil || init.db.Cards[opts.HandTrap] == nil {
			return nil, fmt.Errorf("missing hand trap #%d", opts.HandTrap)
		}
		init.injectedOpp = []uint32{opts.HandTrap}
		init.deal1 = PrepareDeckWithStartingHandForce(init.baseDeal1, init.injectedOpp, false, true)
	}
	limit, timeout := 100, 4*time.Second
	if opts.Deep {
		limit, timeout = 500, 18*time.Second
	}
	r, err := searchOpening(ctx, root, init, opts, limit, timeout)
	if err != nil {
		return nil, err
	}
	r.source = source
	r.Goal, r.Targets = opts.Goal, slices.Clone(opts.Targets)
	if opts.HandTrap != 0 {
		baseline := init
		baseline.deal1 = source
		pass := opts
		pass.HandTrap = 0
		plain, err := searchOpening(ctx, root, baseline, pass, limit, timeout)
		if err != nil {
			return nil, err
		}
		r.Trap = opts.HandTrap
		if len(plain.Lines) > 0 {
			r.Baseline = &plain.Lines[0]
		}
	}
	if opts.Sample {
		roles := data.LoadDeckRoles(root, init.deckName)
		// Equal per-hand budgets. Count a hit only when a qualifying line
		// improves on passing, reaches the requested board, or wins.
		for i := 0; i < 10; i++ {
			init.deal0 = ShuffleDeckMain(init.deal0)
			init.randomizeSeed()
			sample, err := searchOpening(ctx, root, init, opts, 16, time.Second)
			if err != nil {
				return nil, err
			}
			r.Samples++
			hit := len(sample.Lines) > 0
			if hit {
				r.Hits++
				r.TotalScore += sample.Lines[0].Score
			}
			summary := data.ComputeDeckRoleSummary(&data.Deck{Main: sample.Opening}, init.db, roles)
			r.WithStarter.count(summary.Starters > 0, hit)
			r.WithExtender.count(summary.Extenders > 0, hit)
			if opts.HandTrap != 0 {
				// Use the very same shuffled order and random seed for both arms.
				pass, baseline := opts, init
				pass.HandTrap, baseline.deal1 = 0, source
				plain, err := searchOpening(ctx, root, baseline, pass, 16, time.Second)
				if err != nil {
					return nil, err
				}
				r.Retained.count(len(plain.Lines) > 0, hit)
			}
		}
	}
	r.Elapsed = time.Since(start)
	return r, nil
}

func searchOpening(ctx context.Context, root string, init handTestSnapshot, opts ComboOptions, limit int, timeout time.Duration) (*ComboResult, error) {
	return searchContinuation(ctx, root, init, opts, limit, timeout, nil)
}

func searchContinuation(ctx context.Context, root string, init handTestSnapshot, opts ComboOptions, limit int, timeout time.Duration, follow []comboChoice) (*ComboResult, error) {
	work, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r := &ComboResult{setup: init, Opening: init.opening()}
	q := comboSearch{root: root, opts: opts, result: r, seen: map[string]int{}, queue: [][]comboChoice{nil}, limit: limit, follow: follow}
	if err := q.run(work); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r, nil
}

func (q *comboSearch) run(work context.Context) error {
	return q.runUntil(work, q.limit)
}

// Stop between complete branches without discarding the remaining queue.
func (q *comboSearch) runUntil(work context.Context, limit int) error {
	r := q.result
	for len(q.queue) > 0 && r.Runs < min(limit, q.limit) && work.Err() == nil {
		path := q.queue[0]
		q.queue = q.queue[1:]
		r.Runs++
		if err := q.walk(work, path); err != nil {
			return err
		}
	}
	r.Limited = r.Limited || (len(q.queue) > 0 && r.Runs >= q.limit) || work.Err() != nil
	return nil
}

// Run a preferred continuation in place, scheduling siblings in FIFO order.
// Only forks need fresh duels. Replaying a prefix never queues it again.
func (q *comboSearch) walk(ctx context.Context, prefix []comboChoice) error {
	r := q.result
	st, engine, err := r.setup.start(q.root, true, false)
	if err != nil {
		return err
	}
	defer engine.Close()
	path := slices.Clone(prefix)
	initial := -1
	for depth := 0; depth < 96; depth++ {
		next := nextComboPrompt
		if depth == 0 && q.resume != nil {
			next = q.resume
		}
		prompt, ok := next(ctx, st, engine)
		if ctx.Err() != nil {
			return nil
		}
		if !ok || st.Turn > 1 {
			r.Rejected++
			return nil
		}
		if st.Winner >= 0 {
			if depth >= len(prefix) && st.Winner == 0 {
				q.record(st, path, initial)
			}
			return nil
		}
		idle := st.ActivePrompt.Kind == PromptIdleCmd && st.ActivePrompt.Player == 0
		if idle && (depth >= len(prefix) || initial < 0) {
			engine.SyncFromCore(st)
			if initial < 0 {
				initial = comboValue(st, ComboOptions{}).Score
				if q.rank != nil {
					initial = q.rank(st)
				}
			}
		}
		if depth < len(prefix) {
			if prefix[depth].prompt != prompt {
				r.Rejected++
				return nil
			}
			sendComboChoice(st, engine, prefix[depth])
			continue
		}
		// A different opening line can dodge a trap. Only branch *after* the
		// opponent commits it, so a dodge is never counted as recovery.
		if len(q.follow) > 0 && !r.trapPlayed {
			if depth >= len(q.follow) {
				return nil
			}
			choice := q.follow[depth]
			if choice.prompt != prompt {
				r.replayMismatch = true
				return nil
			}
			if st.ActivePrompt.Player == 1 {
				options := comboChoices(st, q.opts.HandTrap, nil)
				if len(options) > 0 && options[0].step.CardCode == q.opts.HandTrap && options[0].step.Kind == "activate" {
					choice = options[0]
					choice.prompt = prompt
					r.trapPlayed = true
				}
			}
			path = append(path, choice)
			sendComboChoice(st, engine, choice)
			continue
		}
		if idle {
			key := comboPosition(st, path)
			if q.byStarter {
				key = firstIdleKey(path) + "|" + key
			}
			if old, found := q.seen[key]; found && old <= depth {
				r.Merged++
				return nil
			}
			q.seen[key] = depth
			if len(path) > 0 && st.ActivePrompt.CanEP {
				q.record(st, path, initial)
			}
		}
		options := rankedComboChoices(st, q.opts.HandTrap, q.opts.Targets, q.byStarter || q.resume != nil)
		if len(options) == 0 {
			return nil
		}
		if idle && len(q.prefer) > 0 {
			preferContinuation(options, path, q.prefer)
		}
		for i := range options {
			options[i].prompt = prompt
		}
		for _, alt := range options[1:] {
			if len(q.queue)+r.Runs >= q.limit {
				r.Limited = true
				break
			}
			q.queue = append(q.queue, append(slices.Clone(path), alt))
		}
		path = append(path, options[0])
		sendComboChoice(st, engine, options[0])
	}
	r.Limited = true
	return nil
}

func nextComboPrompt(ctx context.Context, st *DuelState, engine DuelEngine) (string, bool) {
	for n := 0; n < 1200 && ctx.Err() == nil; n++ {
		status := engine.Process()
		var prompt string
		packets := engine.PopMessages()
		for _, pkt := range packets {
			if pkt.Type == MsgRetry {
				return "", false
			}
			if needs, _ := st.ApplyMessage(pkt.Type, pkt.Data, st.CompatMode); needs {
				prompt = string([]byte{pkt.Type}) + string(pkt.Data)
			}
		}
		if st.Winner >= 0 {
			return "", true
		}
		if status == OCG_DUEL_STATUS_END {
			return "", false
		}
		if prompt != "" {
			return prompt, true
		}
		if status == OCG_DUEL_STATUS_AWAITING {
			// After a reveal the wait may be empty or carry only the final
			// notification. Keep pumpLocal's acknowledgment in the recorded
			// steps so Practice and Undo stay aligned with the live duel.
			if st.CompatMode {
				if len(packets) == 0 {
					return "\x00", true
				}
				switch packets[len(packets)-1].Type {
				case MsgHint, MsgConfirmCards, MsgConfirmDeckTop, MsgConfirmExtraTop:
					return "\x00", true
				}
			}
			return "", false
		}
	}
	return "", false
}

func sendComboChoice(st *DuelState, engine DuelEngine, c comboChoice) {
	st.ActivePrompt = Prompt{}
	st.SelectedIdxs = map[int]bool{}
	engine.SetResponse(c.response)
}

// This is an approximate transposition key. Include activation history and
// available commands so used once-per-turn effects don't collapse into fresh ones.
func comboPosition(st *DuelState, path []comboChoice) string {
	var key strings.Builder
	fmt.Fprintf(&key, "%v/%v/%v/%v", st.LP, st.DeckCount, st.TurnSummons, st.ActivePrompt.Actions)
	for i := range 2 {
		for _, zone := range [][]*FieldCard{st.MZone[i][:], st.SZone[i][:], st.Hand[i], st.Grave[i], st.Removed[i], st.Extra[i]} {
			key.WriteByte('|')
			for _, fc := range zone {
				if fc != nil {
					fmt.Fprintf(&key, "%v", *fc)
				}
			}
		}
	}
	for _, c := range path {
		if c.step.Kind == "activate" || c.step.Kind == "yes" {
			fmt.Fprintf(&key, "/%d:%d", c.step.Player, c.step.CardCode)
		}
	}
	return key.String()
}

func comboValue(st *DuelState, opts ComboOptions) ComboLine {
	l := ComboLine{Hand: len(st.Hand[0]), Won: st.Winner == 0}
	l.Score = 3*l.Hand + len(st.Grave[0])/2

	type disruptKey struct {
		code     uint32
		loc      uint32
		facedown bool
	}
	seenDisrupt := map[disruptKey]bool{}
	seenFloodgate := map[uint32]bool{}
	var floodgateBonus float64

	for _, zone := range [][]*FieldCard{st.MZone[0][:], st.SZone[0][:]} {
		for _, fc := range zone {
			if fc == nil || fc.Code == 0 {
				continue
			}
			l.Guide.Endboard = append(l.Guide.Endboard, fc.Code)
			bodyPts := 0
			if fc.Loc == LocMZone && fc.IsFaceUp() {
				bodyPts = 8 + int(max(fc.ATK, fc.DEF, 0))/600
				if st.DB != nil {
					if card := st.DB.Cards[fc.Code]; card != nil && card.IsExtra() {
						bodyPts += 5
					}
				}
			} else if fc.IsFaceUp() {
				bodyPts = 5
			} else {
				bodyPts = 2
				if st.DB != nil {
					if card := st.DB.Cards[fc.Code]; card != nil && (card.IsTrap() || card.Type&data.TypeQuickPlay != 0) {
						bodyPts = 4
					}
				}
			}
			l.Score += bodyPts

			// trainmymat evaluation.py (_handtraps_perdues): on Turn 1, a hand-only handtrap
			// left stranded on MZone loses its interruption utility and shouldn't score as board presence.
			wastedHT := fc.Loc == LocMZone && st.Turn <= 1 && !slices.Contains(opts.Targets, fc.Code) && isComboTurn1WastedHandtrap(st, fc.Code)
			if wastedHT {
				l.Score -= bodyPts
			}

			dk := disruptKey{code: fc.Code, loc: fc.Loc, facedown: !fc.IsFaceUp()}
			if !wastedHT && !seenDisrupt[dk] && comboDisruption(st, fc) {
				seenDisrupt[dk] = true
				l.Interactions++
			}
			if fc.IsFaceUp() && !fc.Disabled && !seenFloodgate[fc.Code] {
				if ff := st.CardIR(fc.Code).FloodgateForce(fc.Loc, false); ff > 0 {
					seenFloodgate[fc.Code] = true
					floodgateBonus += 24 * ff
				}
			}
		}
	}
	// Also count deduplicated GY quick disruptions established during Turn 1 (e.g. Promethean / Rollback / Maliss traps),
	// matching trainmymat evaluation.py _total across MZONE/SZONE/GRAVE.
	for _, fc := range st.Grave[0] {
		if fc == nil || fc.Code == 0 {
			continue
		}
		dk := disruptKey{code: fc.Code, loc: LocGrave}
		if !seenDisrupt[dk] && st.CardIR(fc.Code).InterruptForce(LocGrave, false, false, false) > 0 {
			seenDisrupt[dk] = true
			l.Interactions++
		}
	}

	l.Score += 8*l.Interactions + int(math.Round(floodgateBonus))
	switch opts.Goal {
	case ComboResources:
		l.Score += 12 * l.Hand
	case ComboInteractions:
		l.Score += 50*l.Interactions + int(math.Round(floodgateBonus*1.5))
	case ComboWin:
		l.Score += (st.StartLP - st.LP[1]) / 100
	}
	if l.Won {
		l.Score += 100000
	}
	return l
}

func comboDisruption(st *DuelState, fc *FieldCard) bool {
	if fc == nil || fc.Disabled {
		return false
	}
	if fc.Loc == LocSZone && !botTrapSupported(st, fc.Con, fc.Code) {
		return false
	}
	if fc.Loc == LocMZone {
		switch botPrint(st, fc.Code) {
		case ryzealDetonator:
			return fc.IsFaceUp() && len(fc.Overlays) > 0
		case iceRyzeal, swordRyzeal, extRyzeal:
			// The Rank 4 restriction applies to their owner. These bodies
			// have no opposing-turn interruption of their own.
			return false
		}
	}
	var isTrap, isQP bool
	if st.DB != nil {
		if card := st.DB.Cards[fc.Code]; card != nil {
			isTrap = card.IsTrap()
			isQP = card.IsSpell() && card.Type&data.TypeQuickPlay != 0
		}
	}
	ir := st.CardIR(fc.Code)
	if ir != nil && ir.InterruptForce(fc.Loc, !fc.IsFaceUp(), isTrap, isQP) > 0 {
		return true
	}
	if fc.Loc == LocMZone {
		return fc.IsFaceUp() && ir.HasLiveDisruptionOrFloodgate()
	}
	if !fc.IsFaceUp() && st.DB != nil {
		if !isTrap && !isQP {
			return false
		}
	}
	return ir.IsReactiveDisruption(fc.Loc)
}

func comboTargetsMet(st *DuelState, targets []uint32) bool {
	left := slices.Clone(targets)
	for _, zone := range [][]*FieldCard{st.MZone[0][:], st.SZone[0][:]} {
		for _, fc := range zone {
			if fc.IsFaceUp() {
				if i := slices.Index(left, fc.Code); i >= 0 {
					left = slices.Delete(left, i, i+1)
				}
			}
		}
	}
	return len(left) == 0
}

func (q *comboSearch) record(st *DuelState, path []comboChoice, initial int) {
	if !comboTargetsMet(st, q.opts.Targets) {
		return
	}
	l := comboValue(st, q.opts)
	if q.rank != nil {
		l.Score = q.rank(st)
	}
	if q.opts.Goal == ComboWin && !l.Won {
		return
	}
	improved := l.Score > initial
	if q.rank == nil {
		improved = comboValue(st, ComboOptions{}).Score > initial
	}
	if !l.Won && len(q.opts.Targets) == 0 && !improved {
		return
	}
	r := q.result
	l.Guide.DeckName = r.setup.deckName
	l.Guide.StartingHand = slices.Clone(r.Opening)
	for i, c := range path {
		if c.step.Kind == "" {
			continue
		}
		l.Guide.Steps = append(l.Guide.Steps, c.step)
		l.indices = append(l.indices, i)
		if c.step.Player == 1 && c.step.CardCode == q.opts.HandTrap && q.opts.HandTrap != 0 {
			l.Interrupted = true
		}
	}
	if len(l.indices) == 0 {
		return
	}
	if q.opts.Goal == ComboInteractions {
		for _, event := range st.LogEntries {
			if event.Player == 0 && event.Kind == LogSummon && event.CardCode != 0 {
				l.summoned = append(l.summoned, event.CardCode)
			}
		}
	}
	l.path = slices.Clone(path)
	l.Guide.Title = fmt.Sprintf("Combo · %d decisions · %d pts", len(l.indices), l.Score)
	better := func(a, b ComboLine) int {
		if a.Won != b.Won {
			if a.Won {
				return -1
			}
			return 1
		}
		if q.opts.Goal == ComboShortest || a.Score == b.Score {
			if n := len(a.indices) - len(b.indices); n != 0 {
				return n
			}
		}
		// Match trainmymat COUT_D_UN_CHOIX: at nearly-equal score, prefer shorter lines.
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return len(a.indices) - len(b.indices)
	}
	// A hand trap may break one ordering but spare a different ordering
	// that reaches the same board. Keep both for Solo's paired trial.
	for i, old := range r.Lines {
		if q.byStarter {
			if firstIdleKey(l.path) != firstIdleKey(old.path) {
				continue
			}
		} else {
			if l.Won != old.Won || len(l.Guide.Endboard) != len(old.Guide.Endboard) {
				continue
			}
			a, b := slices.Clone(l.Guide.Endboard), slices.Clone(old.Guide.Endboard)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				continue
			}
		}
		if better(l, old) >= 0 {
			return
		}
		r.Lines = slices.Delete(r.Lines, i, i+1)
		break
	}
	r.Lines = append(r.Lines, l)
	slices.SortStableFunc(r.Lines, better)
	r.Lines = r.Lines[:min(5, len(r.Lines))]
}

// PracticeCombo restores the prompt BEFORE a displayed choice. Verify the entire
// prefix on a separate core before replacing the current practice session.
func (s *Session) PracticeCombo(r *ComboResult, line, step int) error {
	if r == nil || line < 0 || line >= len(r.Lines) || step < 0 || step >= len(r.Lines[line].indices) {
		return errors.New("invalid combo decision")
	}
	s.mu.Lock()
	if s.closed || s.pumping || s.Mode != "handtest" || s.handTestInit == nil || s.handTestInit.deal0 != r.setup.deal0 || (s.handTestInit.deal1 != r.source && s.handTestInit.deal1 != r.setup.deal1) {
		s.mu.Unlock()
		return errors.New("Hand Test changed; run the solver again")
	}
	init := r.setup
	st, engine, err := init.start(s.Root, s.State.PeekOpponentHand || r.Trap != 0, s.State.TakeOverOpponent || r.Trap != 0)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	l := r.Lines[line]
	recording := &handTestRecording{DuelEngine: engine}
	var history []handTestStep
	for i, c := range l.path[:l.indices[step]+1] {
		prompt, ok := nextComboPrompt(context.Background(), st, recording)
		if !ok || prompt != c.prompt {
			s.mu.Unlock()
			engine.Close()
			return fmt.Errorf("combo replay diverged at response %d", i+1)
		}
		if i == l.indices[step] {
			break
		}
		sendComboChoice(st, engine, c)
		history = append(history, handTestStep{resp: c.response, isUser: c.step.Kind != "" && c.step.Player == 0})
	}
	engine.SyncFromCore(st)
	s.handTestInit = &init
	s.installHandTestLocked(st, recording, history, fmt.Sprintf("Combo %d · decision %d", line+1, step+1))
	return nil
}
