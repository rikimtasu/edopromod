package duel

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"maps"
	"os"
	"slices"

	"edopromod/mygo-client/internal/data"
)

// PracticeHint uses the local policy without sending a response or consuming
// recovery/redirect state. Never request a second response from a live sidecar.
func (s *Session) PracticeHint() string {
	if s == nil || (s.Mode != "solo" && s.Mode != "handtest") {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.State == nil || s.closed || s.pumping || s.AutoPilot {
		return ""
	}
	p := s.State.ActivePrompt
	if p.Player != s.State.LocalPlayer || (p.Kind != PromptIdleCmd && p.Kind != PromptBattleCmd) {
		return ""
	}
	st := *s.State
	coach := s.botTactics
	coach.log = false
	if s.Mode == "handtest" {
		coach.level = 400
	}
	st.botReads.turn[0].redirected = maps.Clone(st.botReads.turn[0].redirected)
	resp := computeBotResponse(&st, 0)
	if p.Kind == PromptIdleCmd {
		resp = coach.review(&st, reviewBotIdle(&st, resp))
	}
	if len(resp) != 4 {
		return ""
	}
	cmd := binary.LittleEndian.Uint32(resp)
	for _, a := range p.Actions {
		wire := idleWire(a)
		if p.Kind == PromptBattleCmd {
			wire = uint32(a.Index << 16)
			if a.Category == 8 {
				wire++
			}
		}
		if wire == cmd && a.Con == 0 {
			return a.Label + " · " + st.cardName(a.Code)
		}
	}
	switch {
	case p.Kind == PromptIdleCmd && cmd == 6 && p.CanBP:
		return "Battle Phase"
	case p.Kind == PromptBattleCmd && cmd == 2 && p.CanM2:
		return "Main Phase 2"
	case p.CanEP && ((p.Kind == PromptBattleCmd && cmd == 3) || (p.Kind == PromptIdleCmd && cmd == 7)):
		return "End Phase"
	}
	return ""
}

// Use the same card-specific timing data as the sidecar. Never invent a
// response to a prompt: the indices below come from the current offer.
type botChoke struct {
	Best  []uint32 `json:"best_hand_traps"`
	Avoid []uint32 `json:"avoid_hand_traps"`
	Must  bool     `json:"must_interrupt"`
	Bait  bool     `json:"hold_bait"`
}

type botTactics struct {
	openings      [][]uint32
	cpuExtra      []uint32 // the Solo opponent's own list; its face-down cards are masked in the UI
	chokes        map[uint32]botChoke
	style         string
	level         int
	log           bool
	changes       int
	extensions    [2]int // reviewed Main Phase commands, by seat
	boardChanges  [2]int
	breakthroughs [2]int
	blockerSetups [2]int
	openingSteps  int
	route         []string // idle action keys only; never replay simulated response bytes
	routeAt       interruptionStamp
	replanned     bool
}

// Use the current Extra Deck when visible. The non-local CPU can also plan
// around its starting list, but must still receive the actual summon offer.
func (t *botTactics) hasExtra(st *DuelState, me int, code uint32) bool {
	masked := false
	for _, fc := range st.Extra[me] {
		if fc == nil || fc.Code == 0 {
			masked = true
		} else if botPrint(st, fc.Code) == code {
			return true
		}
	}
	return me == 1 && masked && slices.Contains(t.cpuExtra, code)
}

func newBotTactics(path string, opts SoloOptions) botTactics {
	t := botTactics{style: opts.BotStyle, level: opts.BotThinkMs, log: opts.BotExplain}
	var doc struct {
		Cards map[uint32]botChoke `json:"cards"`
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &doc) == nil {
		t.chokes = doc.Cards
	}
	return t
}

// CPULevelValue is the tactical threshold and, for Solo's EDOPBot, the
// search budget in milliseconds. Online play has no sidecar wait.
func CPULevelValue(level string) int {
	switch level {
	case "Fast":
		return 100
	case "Strong":
		return 1200
	case "Master":
		return 2400
	case "Tournament":
		return 3200
	default:
		return 400
	}
}

// SetOnlineCPU changes the local player's next automatic decision.
func (s *Session) SetOnlineCPU(level, style string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Mode != "online" || s.closed {
		return
	}
	s.botTactics.level = CPULevelValue(level)
	s.botTactics.style = style
}

// Count and explain a reviewed command once even when several checks apply.
func (t *botTactics) decide(st *DuelState, original []byte, reviewCommand bool) []byte {
	resp := original
	var reason string
	if !st.IsRushDuel() {
		var next []byte
		var why string
		combo := t.style == "Combo" && t.level >= 400
		switch st.ActivePrompt.Kind {
		case PromptSelectCard:
			next, why = malissSelection(st, original)
			if why == "" && !st.IsOnline {
				next, why = subtractionTarget(st, original)
			}
			if why == "" && reviewCommand && !st.IsOnline {
				next, why = t.payoffTarget(st, original)
			}
		case PromptBattleCmd:
			if combo {
				next, why = transcodeAttack(st, original)
			}
		}
		if why != "" {
			t.changes++
			if t.log {
				st.AddLog("CPU · " + why)
			}
			return next
		}
	}
	if reviewCommand {
		switch st.ActivePrompt.Kind {
		case PromptSelectCard:
			resp = reviewBotInterruptTarget(st, resp)
			reason = "Changed the target to address a live threat."
		case PromptSelectChain:
			resp = reviewBotChain(st, resp)
			reason = "Adjusted the response to the current chain and expected follow-up."
		case PromptIdleCmd:
			// Check a proposed pass before routine end-of-turn sets or position changes.
			if len(resp) == 4 && binary.LittleEndian.Uint32(resp) == 7 {
				if next := t.review(st, resp); !bytes.Equal(next, resp) {
					return next
				}
			}
			resp = reviewBotIdle(st, resp)
			reason = "Adjusted the Main Phase play to preserve resources or avoid a poor battle."
		}
	}
	final := t.review(st, resp)
	if bytes.Equal(final, resp) && !bytes.Equal(original, resp) {
		t.changes++
		if t.log {
			st.AddLog("CPU · " + reason)
		}
	}
	return final
}

func (t *botTactics) review(st *DuelState, resp []byte) []byte {
	if len(resp) != 4 || st == nil || st.IsRushDuel() || st.ActivePrompt.Player < 0 || st.ActivePrompt.Player > 1 {
		return resp
	}
	me := st.mapPlayer(uint8(st.ActivePrompt.Player))
	raw := binary.LittleEndian.Uint32(resp)
	var result uint32
	var reason string
	switch st.ActivePrompt.Kind {
	case PromptSelectPosition:
		// Nibiru's controller chooses the position of both monsters.
		const primalBeingToken = 27204312
		p := st.ActivePrompt
		if !st.IsOnline && st.TurnPlayer != me && raw == PosFaceUpAttack && p.EffectCode == primalBeingToken &&
			uint32(p.PosMask)&PosFaceUp == PosFaceUp && botResolvingLink(st, me).Code == CardNibiru {
			result, reason = PosFaceUpDefense, "Give the opponent the Primal Being Token in Defense Position."
		}
	case PromptSelectYesNo:
		if !st.IsOnline {
			result, reason = payoffResolutionYesNo(st, me, raw)
		}
	case PromptSelectEffectYN:
		p := st.ActivePrompt
		switch {
		case !st.IsOnline && raw == 1 && p.EffectCode == skyStrikerAzalea && p.EffectLoc == LocMZone && (st.Phase == PhaseMain1 || st.Phase == PhaseMain2):
			if n, _ := botFieldMonsterSummary(st, 1-me); n == 0 && botFieldSTCount(st, 1-me) == 0 {
				result, reason = 0, "Decline Azalea's destruction when only friendly cards are available."
			}
		case !st.IsOnline && raw == 1 && st.TurnPlayer == me && p.EffectCode == ignisterAchichi && p.EffectLoc == LocGrave:
			result, reason = 0, "Keep the attacking Cyberse monster instead of destroying it with Achichi."
		default:
			result, reason = malissTrigger(st, me, raw)
		}
	case PromptSelectChain:
		result, reason = t.chain(st, me, raw)
	case PromptIdleCmd:
		result, reason = t.idle(st, me, raw)
	}
	if reason == "" || raw == result {
		return resp
	}
	if st.ActivePrompt.Kind == PromptIdleCmd && result != 7 && result != 6 {
		turn := &st.botReads.turn[me]
		for _, a := range st.ActivePrompt.Actions {
			if idleWire(a) != result {
				continue
			}
			if turn.redirected[a.redirectKey()] {
				return resp
			}
			if turn.redirected == nil {
				turn.redirected = make(map[botRedirect]bool)
			}
			turn.redirected[a.redirectKey()] = true
			break
		}
	}
	t.changes++
	if t.log {
		st.AddLog("CPU · " + st.PlayerNames[me] + ": " + reason)
	}
	return binary.LittleEndian.AppendUint32(nil, result)
}

func (t *botTactics) chain(st *DuelState, me int, raw uint32) (uint32, string) {
	p := st.ActivePrompt
	const pass = ^uint32(0)
	if !p.Cancelable || p.Forced || (raw != pass && raw >= uint32(len(p.Cards))) {
		return raw, ""
	}
	if raw == pass && len(st.ChainStack) == 0 && lethalAttack(st, me) {
		for i, c := range p.Cards {
			if c.Con == me && c.ClientMode == 0 && battleStop(st, c.Code, c.Loc) {
				return uint32(i), "Stop an attack that would take the last LP."
			}
		}
	}
	if p.SpeCount == 0x7f {
		return raw, ""
	}
	if raw == pass && !st.IsOnline && len(st.ChainStack) > 0 {
		top := st.ChainStack[len(st.ChainStack)-1]
		if top.Con == 1-me && !top.Negated && !top.Solving && !top.Solved {
			topID := botPrint(st, top.Code)
			isBackrowWipe := topID == 18144506 || topID == 18144507 || topID == 19613556
			if !isBackrowWipe && topID == 14532163 {
				hasAtkMonster := false
				for _, fc := range st.MZone[me] {
					if fc != nil && fc.IsFaceUp() && !fc.IsDefense() {
						hasAtkMonster = true
						break
					}
				}
				isBackrowWipe = !hasAtkMonster
			}
			isOppGYMove := predictBotOpponentMove(st, 1-me)&fromGraveOrBanished != 0 || botGhostBelleCanStop(st, top) ||
				topID == 60394026 || topID == cardCalledBy || topID == 14025912 || topID == 45852939 || topID == 80801743
			for i, c := range p.Cards {
				if c.Con != me || c.Loc != LocSZone || c.ClientMode != 0 {
					continue
				}
				cid := botPrint(st, c.Code)
				if isOppGYMove && cid == exosisterVadis {
					return uint32(i), "Chain Exosister Vadis before the opponent moves a card from the Graveyard."
				}
				if isBackrowWipe {
					switch cid {
					case exosisterVadis, 5380979, 92714517, 80801743, malissMTP07, 20726052, 74577599, 54807656:
						return uint32(i), "Chain the Set Trap before backrow destruction resolves."
					}
				}
			}
		}
	}
	if raw != pass && !st.IsOnline {
		ch := p.Cards[raw]
		if holdDetonator(st, me, ch) {
			return pass, "Save Detonator's material until there is an opposing card worth destroying."
		}
		if holdUnchainedEscape(st, me, ch) {
			return pass, "Save Escape of the Unchained until the opponent commits a card that remains on the field."
		}
		if st.TurnPlayer != me && (st.Phase == PhaseDraw || st.Phase == PhaseStandby) && len(st.ChainStack) == 0 &&
			ch.Con == me && ch.Loc == LocSZone && ch.ClientMode == 0 && botPrint(st, ch.Code) == goblinGrandBreakout {
			ownM, ownMax := botFieldMonsterSummary(st, me)
			if ownM == 1 && ownMax >= 1800 {
				return pass, "Keep the established boss monster instead of tributing it blindly in the opponent's Draw/Standby Phase."
			}
		}
	}
	if raw != pass && !st.IsOnline && t.level >= 400 && p.Cards[raw].Code == cardMulcharmyMeowls {
		if i := openingFuwalos(st, me, p.Cards[raw]); i >= 0 {
			return uint32(i), "Choose Fuwalos while the opponent has no monsters in the Graveyard or banished."
		}
	}
	if len(st.ChainStack) != 1 {
		return raw, ""
	}
	top := st.ChainStack[0]
	if top.Con != 1-me || top.Negated || top.Solving || top.Solved || top.Code == 0 {
		return raw, ""
	}
	rule := t.chokes[botPrint(st, top.Code)]
	// A card's graveyard follow-up need not be its engine effect.
	if top.Loc != LocMZone && top.Loc != LocSZone && top.Loc != LocHand {
		return raw, ""
	}
	if raw != pass {
		c := p.Cards[raw]
		follow := t.chokes[botPrint(st, st.botReads.revealed[top.Con])]
		if rule.Bait && c.Con == me && c.ClientMode == 0 && c.Code == CardAshBlossom && follow.Must && slices.Contains(follow.Best, CardAshBlossom) && st.TurnPlayer == top.Con {
			return pass, "Save Ash Blossom for the publicly revealed follow-up."
		}
		if c.Con != me || c.ClientMode != 0 || !slices.Contains(rule.Avoid, c.Code) {
			return raw, ""
		}
	} else if !rule.Must {
		watchSearches := t.style == "Control" || t.style == "Competitive" || t.level >= 3200
		if !watchSearches || rule.Bait || st.botReads.game[top.Con].searches < 2 || predictBotOpponentMove(st, top.Con)&addFromDeck == 0 {
			return raw, ""
		}
	}
	for _, code := range rule.Best {
		for i, c := range p.Cards {
			if c.Con != me || c.Code != code || c.ClientMode != 0 || st.botReads.turn[me].activated[code] {
				continue
			}
			switch code {
			case CardAshBlossom:
				// The core offering Ash directly after this link confirms its timing.
				if c.Loc != LocHand {
					continue
				}
			case CardEffectVeiler, CardImpermanence:
				if !botLiveFieldSource(st, top) {
					continue
				}
				// With several targets the offer alone doesn't prove this one is legal.
				if n, _ := botFieldMonsterSummary(st, top.Con); n != 1 {
					continue
				}
			default:
				continue
			}
			return uint32(i), "Interrupt the engine effect of " + st.cardName(top.Code) + "."
		}
	}
	return raw, ""
}

func idleWire(a ActionOption) uint32 { return uint32(a.Index<<16 | a.Category) }

func botCard(st *DuelState, code uint32) *data.Card {
	if st.DB == nil {
		return nil
	}
	return st.DB.Cards[code]
}

func (t *botTactics) starter(st *DuelState, me int, a ActionOption) bool {
	if a.Con != me || a.Code == 0 || st.botReads.turn[me].activated[a.Code] || isKeepInHandHandtrap(a.Code) {
		return false
	}
	if a.Category == 0 && a.Loc == LocHand {
		c := botCard(st, a.Code)
		return c != nil && c.Level() <= 4 && botCardHasNormalSummonValue(st, c)
	}
	if a.Category != 5 || (a.Loc != LocHand && a.Loc != LocMZone && a.Loc != LocSZone) {
		return false
	}
	if a.Loc == LocMZone {
		fc := st.getCard(me, LocMZone, a.Seq)
		if !fc.IsFaceUp() || fc.Disabled || fc.Code != a.Code {
			return false
		}
	}
	if t.chokes[botPrint(st, a.Code)].Must {
		return true
	}
	ir := st.CardIR(a.Code)
	return ir.HasCategory("SEARCH") || ir.HasOpAction("SEARCH_DECK") || botEffectMove(st, a.Code, "")&addFromDeck != 0
}

func (t *botTactics) idle(st *DuelState, me int, raw uint32) (uint32, string) {
	p := st.ActivePrompt
	if st.TurnPlayer != me || len(st.ChainStack) != 0 || (st.Phase != PhaseMain1 && st.Phase != PhaseMain2) {
		return raw, ""
	}
	var chosen ActionOption
	for _, a := range p.Actions {
		if a.Con == me && idleWire(a) == raw {
			chosen = a
			break
		}
	}
	ending := raw == 7 && p.CanEP
	if !ending && chosen.Code == 0 {
		return raw, ""
	}
	own, _ := botFieldMonsterSummary(st, me)
	turn := &st.botReads.turn[me]
	opp := 1 - me
	if cmd, reason := t.pressure(st, me, chosen, ending); reason != "" {
		return cmd, reason
	}
	if t.replanned && len(t.route) > 0 && t.canReplan() && !st.botReads.turn[opp].maxxC {
		if a, ok := t.takeRoute(st, me); ok {
			if idleWire(a) != raw {
				t.boardChanges[me]++
			}
			return idleWire(a), "Resume with " + st.cardName(a.Code) + " after checking the changed board."
		}
	}
	if !st.IsOnline && len(t.route) == 0 {
		if cmd, why := cyberseCommit(st, me, chosen); why != "" {
			return cmd, why
		}
		if t.level >= 400 && !ending {
			if cmd, why := traptrixCommit(st, me, chosen); why != "" {
				return cmd, why
			}
			if cmd, why := t.yangZingCommit(st, me, chosen); why != "" {
				return cmd, why
			}
		}
	}
	if t.style == "Combo" && t.level >= 400 && !st.botReads.turn[opp].maxxC {
		if a, ok := t.nextBoardPlay(st, me, chosen, ending); ok {
			if idleWire(a) != raw {
				t.boardChanges[me]++
			}
			return idleWire(a), "Choose " + st.cardName(a.Code) + " after comparing damage, interruptions and follow-up."
		}
		if a, ok := extensionBeforeCommit(st, me, chosen, ending); ok {
			t.extensions[me]++
			return idleWire(a), "Use " + st.cardName(a.Code) + " while its Special Summon effect is available."
		}
	}
	// A failed starter is a reason to try a different line, never to loop on
	// the same effect. Consume the recovery window once, even after a cancel.
	if turn.negated != 0 && (ending || chosen.Code == turn.negated) && own <= 1 && !st.botReads.turn[opp].maxxC {
		for _, a := range p.Actions {
			if a.Code != turn.negated && t.starter(st, me, a) {
				turn.negated = 0
				return idleWire(a), "Try another starter after the previous effect was negated."
			}
		}
	}
	if ending {
		if !st.IsOnline && !st.botReads.turn[opp].maxxC && !st.botReads.turn[opp].fuwalos && t.level >= 400 {
			for _, a := range p.Actions {
				if a.Con != me || turn.redirected[a.redirectKey()] {
					continue
				}
				id := botPrint(st, a.Code)
				if a.Category == 5 && a.Loc == LocMZone &&
					(id == exosisterMikailis || id == exosisterKaspitell || id == exosisterSophia || id == exosisterStella || id == chimeratechRampage) {
					return idleWire(a), "Use the live monster payoff effect before ending the turn."
				}
				if a.Category == 5 && a.Loc == LocHand && id == exosisterCarpediv && botFieldSTCount(st, me) < 4 {
					return idleWire(a), "Establish Exosister Carpedivem before ending the turn."
				}
				if st.Turn == 1 && a.Category == 1 && a.Loc == LocExtra && id == exosisterMagnifica {
					return idleWire(a), "Overlay into Exosisters Magnifica for opponent-turn interruption."
				}
			}
		}
		if !st.botReads.turn[opp].maxxC && t.level >= 400 && own <= 1 {
			if a, ok := t.learnedContinuation(st, me); ok {
				return idleWire(a), "Continue a learned opening using a currently available effect."
			}
		}
		if own == 0 && !st.botReads.turn[opp].maxxC && (t.level >= 1200 || t.style == "Combo" || t.style == "Competitive") {
			if a, ok := t.opening(st, me); ok {
				return idleWire(a), "Use an available engine starter before passing an empty field."
			}
		}
		return raw, ""
	}
	if !st.IsOnline {
		if t.level >= 400 && keepMulcharmyLive(st, me, chosen) {
			return 7, "Leave the field empty for Mulcharmy while the Trap lacks its required monsters."
		}
		if a, why := payoffBeforeCommit(st, me, chosen); why != "" {
			return idleWire(a), why
		}
		if t.level >= 400 && chosen.Category == 1 && chosen.Loc == LocExtra && chosen.Code == skyStrikerAzalea {
			if cmd, why := t.powerBondBeforeAzalea(st, me); why != "" {
				return cmd, why
			}
		}
	}
	if chosen.Category == 1 && chosen.Loc == LocExtra && own == 1 {
		if c := botCard(st, chosen.Code); c != nil && c.IsLink() && c.Level() == 1 {
			for _, a := range p.Actions {
				if a.Category == 5 && a.Loc == LocMZone && t.starter(st, me, a) {
					return idleWire(a), "Use the starter before spending it as Link material."
				}
			}
		}
	}
	if t.level >= 400 && own <= 1 && t.starter(st, me, chosen) && !t.chokes[chosen.Code].Bait && chosen.Code != 70368879 &&
		!st.botReads.turn[opp].activated[CardAshBlossom] && (len(st.Hand[opp]) > 0 || st.botReads.revealed[opp] == CardAshBlossom) {
		for _, a := range p.Actions {
			if a.Con != me || a.Category != 5 || a.Loc != LocHand || a.Code == chosen.Code || turn.activated[a.Code] {
				continue
			}
			// Upstart gives the opponent LP and Prosperity halves damage. Never spend lethal/battle damage on bait.
			if a.Code == 84211599 && st.Turn > 1 && p.CanBP {
				continue
			}
			if (a.Code == 70368879 && st.Turn == 1 && st.DeckCount[me] > 1) ||
				(t.chokes[a.Code].Bait && t.chokes[chosen.Code].Must) {
				return idleWire(a), "Lead with a lower-cost effect to draw out a possible interruption."
			}
		}
	}
	if t.level >= 400 && own == 0 && chosen.Loc == LocHand {
		if a, ok := t.opening(st, me); ok {
			first, next := botPrint(st, a.Code), botPrint(st, chosen.Code)
			switch {
			case first == 30336082 && next == 39931513:
				return idleWire(a), "Establish Sangen Summoning before Paidra."
			case first == 62962630 && next == 44362883 && !st.botReads.turn[opp].maxxC:
				return idleWire(a), "Resolve Aluber's search before using Branded Fusion."
			case first == 63166095 && chosen.Category == 0:
				return idleWire(a), "Use Engage while the Main Monster Zones are empty."
			case chosen.Category == 0 && !t.starter(st, me, chosen) && !isKeepInHandHandtrap(chosen.Code):
				return idleWire(a), "Develop the deck's engine before committing the Normal Summon."
			}
		}
	}
	return raw, ""
}
