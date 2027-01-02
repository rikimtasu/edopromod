package duel

import "encoding/binary"

const (
	iceRyzeal          = 8633261
	extRyzeal          = 34022970
	swordRyzeal        = 35844557
	ryzealDetonator    = 34909328
	alembertian        = 85692042
	mathmechCircular   = 36521307
	mathmechSigma      = 27182739
	ignisterAchichi    = 15808381
	terahertz          = 64211118
	desavewurm         = 92422871
	codeTalkerInverted = 45462149
	crystalHeart       = 61668670
	linguriboh         = 24842059
	linkDecoder        = 30342076
)

// The packaged sidecar can predate EDOPBot's target preferences. Only revise
// a recognized one-card reply to an effect currently resolving for this seat.
func payoffTarget(st *DuelState, resp []byte) ([]byte, string) {
	p := st.ActivePrompt
	if p.Kind != PromptSelectCard || p.Player < 0 || p.Player > 1 || p.Cancelable || p.Min != 1 || p.Max != 1 || len(p.Cards) < 2 {
		return resp, ""
	}
	me := st.mapPlayer(uint8(p.Player))
	var source uint32
	for _, link := range st.ChainStack {
		if link.Solving && !link.Solved && !link.Negated && link.Con == me {
			source = link.Code
			break
		}
	}
	const sendToGrave, specialSummon = 504, 509
	if source == 0 || (p.SelectHint != specialSummon && source != 60394026 && !(source == terahertz && p.SelectHint == sendToGrave)) {
		return resp, ""
	}
	var index int
	switch {
	case st.CompatMode && len(resp) == 2 && resp[0] == 1:
		index = int(resp[1])
	case !st.CompatMode && len(resp) == 12 && binary.LittleEndian.Uint32(resp) == 0 && binary.LittleEndian.Uint32(resp[4:]) == 1:
		index = int(binary.LittleEndian.Uint32(resp[8:]))
	default:
		return resp, ""
	}
	var selected CardChoice
	for _, c := range p.Cards {
		if c.Con != me || c.Index < 0 || (st.CompatMode && c.Index > 255) {
			return resp, ""
		}
		if c.Index == index {
			selected = c
		}
	}
	code := selected.effectiveCode()
	if code == 0 {
		return resp, ""
	}
	var want, zone uint32
	var why string
	switch source {
	case terahertz:
		if p.SelectHint == sendToGrave {
			for _, fc := range st.Grave[me] {
				if fc != nil && fc.Code == desavewurm {
					return resp, ""
				}
			}
			want, zone = desavewurm, LocExtra
			why = "Send Desavewurm to the Graveyard to cover an opposing Spell or Trap."
		}
	case transcodeTalker:
		want, zone = cyberseWicckid, LocGrave
		why = "Revive Cyberse Wicckid to support Transcode Talker."
	case iceRyzeal:
		if st.Turn == 1 && st.TurnPlayer == me && !st.botReads.turn[me].activated[swordRyzeal] {
			want, zone = swordRyzeal, LocDeck
			why = "Bring out Sword Ryzeal to search for a follow-up before the Xyz Summon."
		}
	case 26236560, 31588572, 53624265, 53417695, 54807656: // Twins, Escape or Wailing
		want, zone = 41165831, LocDeck
		why = "Summon Sharvara from the Deck to keep a follow-up when it goes to the Graveyard."
	case 80801743: // Abominable Chamber
		want, zone = 41165831, LocGrave
		why = "Revive Sharvara and keep the hand available."
	case 60394026: // Ryzeal Plugin's Rank 4 selection has no dedicated hint.
		want, zone = ryzealDetonator, LocMZone
		why = "Give Ryzeal Detonator material for another interruption."
	case 45852939: // Eclipse Twins
		want, zone = ryzealDetonator, LocGrave
		why = "Revive Ryzeal Detonator with material."
	}
	var fromDeck *CardChoice
	for i := range p.Cards {
		c := &p.Cards[i]
		if want != 0 && c.Loc == zone && c.effectiveCode() == want {
			if code == want && selected.Loc == zone {
				return resp, ""
			}
			return encodeCardSelection([]int{c.Index}, st.CompatMode), why
		}
		if p.SelectHint == specialSummon && selected.Loc == LocHand && c.Loc == LocDeck && c.effectiveCode() == code {
			fromDeck = c
		}
	}
	if fromDeck != nil {
		return encodeCardSelection([]int{fromDeck.Index}, st.CompatMode), "Summon the same monster from the Deck and keep the hand copy."
	}
	return resp, ""
}

// Preserve the empty Extra Monster Zone until Sigma has had a chance to
// return. Don't sacrifice both bodies of an established Transcode board for
// another copy of a spent effect or a smaller Link without a payoff.
func cyberseCommit(st *DuelState, me int, chosen ActionOption) (uint32, string) {
	if chosen.Category != 1 || chosen.Loc != LocExtra || st.botReads.turn[1-me].maxxC {
		return 0, ""
	}
	switch chosen.Code {
	case linguriboh, linkDecoder, cyberseWicckid, transcodeTalker, codeTalkerInverted, crystalHeart:
	default:
		return 0, ""
	}
	var circular, transcode, partner bool
	bodies := 0
	for _, fc := range st.MZone[me] {
		if !fc.IsFaceUp() {
			continue
		}
		bodies++
		if fc.Disabled {
			continue
		}
		switch fc.Code {
		case mathmechCircular:
			circular = true
		case transcodeTalker:
			transcode = true
		case cyberseWicckid, codeTalkerInverted, crystalHeart:
			partner = true
		}
	}
	turn := &st.botReads.turn[me]
	if circular && !turn.activated[mathmechSigma] {
		for _, a := range st.ActivePrompt.Actions {
			if a.Category == 5 && a.Con == me && a.Code == mathmechSigma && (a.Loc == LocGrave || a.Loc == LocHand) && !turn.redirected[a.redirectKey()] {
				return idleWire(a), "Use Sigma before the Extra Monster Zone fills to trigger Circular's search."
			}
		}
	}
	if bodies != 2 || !transcode || !partner || !turn.activated[transcodeTalker] {
		return 0, ""
	}
	if st.ActivePrompt.CanBP && botHasProfitableAttack(st, me) {
		return 6, "Attack with the revived Cyberse pair before using either as material."
	}
	if st.ActivePrompt.CanEP {
		if cmd, ok := bestBotPreEndIdleAction(st, st.ActivePrompt, me); ok {
			return cmd, "Set up defense while preserving the revived Cyberse pair."
		}
		return 7, "Keep Transcode Talker and its revived partner on the field."
	}
	return 0, ""
}

// Use a live board effect before spending the monster on a new summon.
// Earlier battle, recovery and combo-plan decisions take precedence.
func payoffBeforeCommit(st *DuelState, me int, chosen ActionOption) (ActionOption, string) {
	if st.Turn == 1 && chosen.Category == 1 && !st.botReads.turn[1-me].maxxC {
		for _, a := range st.ActivePrompt.Actions {
			if a.Con != me || st.botReads.turn[me].redirected[a.redirectKey()] {
				continue
			}
			if chosen.Code == iceRyzeal && chosen.Loc == LocHand && a.Code == iceRyzeal && a.Category == 0 && a.Loc == LocHand && !st.botReads.turn[me].activated[iceRyzeal] {
				return a, "Normal Summon Ice Ryzeal to summon from the Deck without sending a card as cost."
			}
			if chosen.Code == alembertian && chosen.Loc == LocExtra && a.Code == ryzealDetonator && a.Category == 1 && a.Loc == LocExtra {
				return a, "Keep an interruption available with Ryzeal Detonator."
			}
		}
	}
	extra := chosen.Category == 1 && chosen.Loc == LocExtra
	setup := chosen.Category == 5 && (chosen.Loc == LocHand || chosen.Loc == LocGrave)
	if !extra && !setup {
		return ActionOption{}, ""
	}
	var monster, faceUp, attack bool
	for _, fc := range st.MZone[1-me] {
		if fc == nil {
			continue
		}
		monster = true
		faceUp = faceUp || fc.Pos&PosFaceUp != 0
		attack = attack || fc.Pos&PosFaceUpAttack != 0
	}
	var typhon ActionOption
	canLock := extra && faceUp && (chosen.Code == 71607202 || chosen.Code == 73639099) && !st.botReads.turn[1-me].maxxC
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me {
			continue
		}
		switch {
		case a.Category == 0:
			canLock = false
		case a.Category == 1 && a.Loc == LocExtra && a.Code == 93039339:
			typhon = a
		case a.Category == 5 && a.Loc == LocMZone:
			canLock = false
			if st.botReads.turn[me].activated[a.Code] {
				continue
			}
			switch {
			case a.Code == 5370235 && extra:
				return a, "Search for Power Bond before using Cyberdark Chimera as material."
			case a.Code == 10443957 && extra && attack:
				return a, "Use Cyber Dragon Infinity while an opposing Attack Position monster is available."
			case a.Code == 93039339 && monster, a.Code == 86066372 && monster:
				return a, "Use " + st.cardName(a.Code) + " to clear the opposing board first."
			}
		}
	}
	if canLock && typhon.Code != 0 {
		return typhon, "Use TY-PHON to contest the board with no Normal Summon or monster effect waiting."
	}
	return ActionOption{}, ""
}
