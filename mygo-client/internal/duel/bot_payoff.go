package duel

import (
	"encoding/binary"

	"edopromod/mygo-client/internal/data"
)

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

	ryzealPlasmaHole       = 33787730
	unchainedEscape        = 53417695
	mathmechInduction      = 14393464
	mathmechSuperfactorial = 87804365
	malissMirror           = 93453053
	malissMTP07            = 94722358

	goblinScrounging     = 12152769
	goblinDuggCharger    = 24079759
	goblinGrandBreakout  = 29111045
	goblinClatterSploder = 51473858
	goblinGoneWild       = 55320758
	goblinMeanMerciless  = 64257161
	goblinGrandEntrance  = 90711610

	unchainedYama     = 24269961
	unchainedAruha    = 26236560
	unchainedSarama   = 31588572
	unchainedSharvara = 41165831
	unchainedRakea    = 53624265
	unchainedRage     = 67680512

	exosisterReturnia  = 197042
	exosisterSophia    = 5352328
	exosisterGibrine   = 5530780
	exosisterElis      = 16474916
	exosisterMartha    = 37343995
	exosisterAsophiel  = 41524885
	exosisterMikailis  = 42741437
	exosisterStella    = 43863925
	exosisterMagnifica = 59242457
	exosisterVadis     = 77891946
	exosisterKaspitell = 78135071
	exosisterIrene     = 79858629
	exosisterCarpediv  = 30802207

	starRyzeal         = 84433129
	mediusThePure      = 97556336
	elfnotePowerPatron = 12375297
	artmagePowerPatron = 23829452
	doomzPowerPatron   = 81650695
	powerBond          = 37630732
	cyberDragonCore    = 23893227
	cyberdarkRealm     = 64753988
	cyberdarkChimera   = 5370235
	cyberDragonSieger  = 46724542
	skyStrikerAzalea   = 98462037
	cyberEndDragon     = 1546123
	cyberTwinDragon    = 74157028
	chimeratechRampage = 84058253
	yangZingBixi       = 2095764
	yangZingJiaotu     = 25935625
	yangZingSuanni     = 30106950
	yangZingPulao      = 35089369
	yangZingZefraniu   = 58990362
	yangZingChiwen     = 61488417
	yangZingBian       = 66500065
)

// Check the resources our side must supply for a Trap's interruption.
// Opposing targets can arrive next turn. The core still decides legality.
func botTrapSupported(st *DuelState, me int, code uint32) bool {
	if st.DB == nil || me < 0 || me > 1 {
		return true
	}
	id := botPrint(st, code)
	var set uint16
	switch id {
	case ryzealPlasmaHole:
		set = 0x1be
	case unchainedEscape:
		set = 0x130
	case mathmechInduction, mathmechSuperfactorial:
		set = 0x132
	case malissMirror:
		set = 0x1bf
	default:
		return true
	}
	matches := func(fc *FieldCard) bool {
		c := botCard(st, fc.Code)
		if c == nil || !c.IsMonster() || id == ryzealPlasmaHole && !c.IsXyz() {
			return false
		}
		for _, sc := range c.SetcodeList() {
			if sc&0xfff == set { // Includes sub-archetypes such as Unchained Soul.
				return true
			}
		}
		return false
	}
	if id == mathmechSuperfactorial {
		// Even the smallest Mathmech Extra Deck summon needs two names.
		var first uint32
		for _, fc := range st.Grave[me] {
			if fc == nil || fc.NotProperlySummoned || !matches(fc) {
				continue
			}
			name := botPrint(st, fc.Code)
			if first != 0 && first != name {
				return true
			}
			first = name
		}
		return false
	}
	for _, fc := range st.MZone[me] {
		if fc.IsFaceUp() && matches(fc) {
			return true
		}
	}
	if id == malissMirror {
		for _, fc := range st.Hand[me] {
			// A masked CPU hand cannot rule out a legal banish.
			if fc == nil || fc.Code == 0 || matches(fc) {
				return true
			}
		}
	}
	return false
}

// Detonator's second effect destroys a field card. It does not negate a
// resolving Normal Spell, and its own monsters are legal targets too.
func holdEmptyFieldPop(st *DuelState, me int) bool {
	if len(st.ChainStack) == 0 {
		return false
	}
	opp := 1 - me
	top := st.ChainStack[len(st.ChainStack)-1]
	if top.Con != opp || top.Solved || top.Solving || top.Negated {
		return false
	}
	if n, _ := botFieldMonsterSummary(st, opp); n > 0 {
		return false
	}
	for seq, fc := range st.SZone[opp] {
		if fc == nil {
			continue
		}
		if !fc.IsFaceUp() || top.Loc != LocSZone || top.Seq != seq || top.Code != fc.Code || !isNonPersistentSpellOrTrap(st, fc.Code) {
			return false
		}
	}
	return true
}

func holdDetonator(st *DuelState, me int, ch CardChoice) bool {
	if ch.Code != ryzealDetonator || ch.Con != me || ch.Loc != LocMZone || ch.ClientMode != 0 ||
		(ch.Desc != ryzealDetonator<<4|1 && ch.Desc != ryzealDetonator<<20|1) {
		return false
	}
	return holdEmptyFieldPop(st, me)
}

func holdUnchainedEscape(st *DuelState, me int, ch CardChoice) bool {
	if botPrint(st, ch.Code) != unchainedEscape || ch.Con != me || ch.Loc != LocSZone || ch.ClientMode != 0 {
		return false
	}
	return holdEmptyFieldPop(st, me)
}

func botResolvingLink(st *DuelState, me int) ChainLink {
	for i := len(st.ChainStack) - 1; i >= 0; i-- {
		link := st.ChainStack[i]
		if link.Solving && !link.Solved {
			if link.Con == me && !link.Negated {
				return link
			}
			break
		}
	}
	return ChainLink{}
}

// Review optional yes/no sub-effects during resolution (e.g. Maliss MTP-07 banish
// on an empty opponent field, or Yama's optional self-pop with no Unchained floaters).
func payoffResolutionYesNo(st *DuelState, me int, raw uint32) (uint32, string) {
	solving := botResolvingLink(st, me)
	if raw != 1 || solving.Code == 0 {
		return raw, ""
	}
	switch botPrint(st, solving.Code) {
	case malissMTP07:
		opp := 1 - me
		oppM, _ := botFieldMonsterSummary(st, opp)
		if oppM == 0 && botFieldSTCount(st, opp) == 0 {
			turn := &st.botReads.turn[me]
			hasLiveMalissReturn := false
			for _, mc := range st.MZone[me] {
				if !mc.IsFaceUp() {
					continue
				}
				id := botPrint(st, mc.Code)
				if cost := malissReturnCost(id); cost > 0 && !turn.banishedEffect[id] && st.LP[me] > cost {
					hasLiveMalissReturn = true
					break
				}
			}
			if !hasLiveMalissReturn {
				return 0, "Skip MTP-07's optional banish when neither an opposing card nor a returning Maliss monster is available."
			}
		}
	case unchainedYama:
		if solving.Loc == LocGrave || solving.Loc == LocRemoved {
			turn := &st.botReads.turn[me]
			hasFloatTarget := false
			for _, sc := range st.SZone[me] {
				if sc != nil && sc.Code != 0 {
					if c := botCard(st, sc.Code); c != nil {
						for _, set := range c.SetcodeList() {
							if set&0xfff == 0x130 {
								hasFloatTarget = true
								break
							}
						}
					}
				}
			}
			if !hasFloatTarget {
				for _, mc := range st.MZone[me] {
					if mc == nil || mc.Code == 0 {
						continue
					}
					id := botPrint(st, mc.Code)
					if (id == unchainedAruha || id == unchainedRakea || id == unchainedSarama || id == 15094540) && !turn.activated[id] {
						hasFloatTarget = true
						break
					}
				}
			}
			if !hasFloatTarget {
				return 0, "Keep the revived Fiend on the field when no Unchained card benefits from destruction."
			}
		}
	}
	return raw, ""
}

// The packaged sidecar can predate EDOPBot's target preferences. Only revise
// a recognized one-card reply to an effect currently resolving for this seat.
func (t *botTactics) payoffTarget(st *DuelState, resp []byte) ([]byte, string) {
	p := st.ActivePrompt
	if p.Kind != PromptSelectCard || p.Player < 0 || p.Player > 1 || p.Cancelable || p.Min != 1 || p.Max != 1 || len(p.Cards) < 2 {
		return resp, ""
	}
	me := st.mapPlayer(uint8(p.Player))
	source := botResolvingLink(st, me)
	const sendToGrave, addToHand, specialSummon = 504, 506, 509
	sourceID := botPrint(st, source.Code)
	allowedHint := p.SelectHint == specialSummon ||
		sourceID == 60394026 ||
		sourceID == mediusThePure ||
		(sourceID == terahertz && p.SelectHint == sendToGrave) ||
		(p.SelectHint == addToHand && (sourceID == goblinGrandEntrance || sourceID == goblinDuggCharger || sourceID == swordRyzeal || sourceID == cyberDragonCore))
	if source.Code == 0 || !allowedHint {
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
	turn := &st.botReads.turn[me]
	pickFirstOffered := func(loc uint32, reason string, prefs ...uint32) ([]byte, string, bool) {
		for _, pref := range prefs {
			for i := range p.Cards {
				c := &p.Cards[i]
				if (loc == 0 || c.Loc == loc) && botPrint(st, c.effectiveCode()) == pref {
					if botPrint(st, code) == pref && (loc == 0 || selected.Loc == loc) {
						return resp, "", true
					}
					return encodeCardSelection([]int{c.Index}, st.CompatMode), reason, true
				}
			}
		}
		return nil, "", false
	}
	switch sourceID {
	case cyberDragonCore:
		if p.SelectHint == addToHand && source.Loc == LocMZone && selected.Loc == LocDeck &&
			st.TurnPlayer == me && st.Turn > 1 && st.Phase == PhaseMain1 &&
			!turn.activated[cyberdarkRealm] && !turn.activated[cyberdarkChimera] &&
			(t.hasExtra(st, me, cyberTwinDragon) || t.hasExtra(st, me, chimeratechRampage)) {
			want, zone = cyberdarkRealm, LocDeck
			why = "Find Cyberdark Realm to summon Chimera and search for Power Bond."
		}
	case yangZingSuanni, yangZingBian:
		// Both destruction triggers summon in Defense Position.
		if c := botCard(st, code); source.Loc == LocGrave && selected.Loc == LocDeck && c != nil && c.DEF == 0 {
			if out, r, ok := pickFirstOffered(LocDeck, "Summon a Yang Zing defender with a follow-up effect.", yangZingJiaotu, yangZingBixi, yangZingPulao); ok {
				return out, r
			}
		}
	case yangZingJiaotu:
		// The field effect asks for 0 ATK and 0 DEF separately. The
		// Graveyard trigger instead summons one attacker.
		if source.Loc == LocMZone && st.TurnPlayer == me && selected.Loc == LocDeck && t.hasExtra(st, me, psychicEndPunisher) {
			if out, r, ok := pickFirstOffered(LocDeck, "Pair Zefraniu and Bi'an with Jiaotu for a Level 11 Synchro Summon.", yangZingZefraniu, yangZingBian); ok {
				return out, r
			}
		}
	case mediusThePure:
		if selected.Loc == LocDeck && st.Turn == 1 {
			var synchros, xyzs, fusions int
			for _, ex := range st.Extra[me] {
				if ex == nil {
					continue
				}
				c := botCard(st, ex.Code)
				if c == nil {
					continue
				}
				if c.Type&data.TypeSynchro != 0 {
					synchros++
				} else if c.IsXyz() {
					xyzs++
				} else if c.Type&data.TypeFusion != 0 {
					fusions++
				}
			}
			var wantPatron uint32
			switch {
			case synchros > xyzs && synchros > fusions && !turn.activated[elfnotePowerPatron]:
				wantPatron = elfnotePowerPatron
			case xyzs > synchros && xyzs > fusions && !turn.activated[doomzPowerPatron]:
				wantPatron = doomzPowerPatron
			case fusions > synchros && fusions > xyzs && !turn.activated[artmagePowerPatron]:
				wantPatron = artmagePowerPatron
			}
			if wantPatron != 0 {
				if out, r, ok := pickFirstOffered(LocDeck, "Match the Turn-1 Power Patron's Extra Deck lock to our Extra Deck.", wantPatron); ok {
					return out, r
				}
			}
		}
	case swordRyzeal:
		if p.SelectHint == addToHand {
			var prefs []uint32
			if !turn.activated[extRyzeal] {
				prefs = append(prefs, extRyzeal)
			}
			if turn.activated[iceRyzeal] && !turn.activated[starRyzeal] {
				prefs = append(prefs, starRyzeal)
			}
			if !turn.activated[iceRyzeal] {
				prefs = append(prefs, iceRyzeal)
			}
			if out, r, ok := pickFirstOffered(LocDeck, "Search an unspent Ryzeal extender instead of a duplicate HOPT copy.", prefs...); ok {
				return out, r
			}
		}
	case powerBond:
		if p.SelectHint == specialSummon && selected.Loc == LocExtra && botPrint(st, code) == cyberEndDragon && st.Turn > 1 {
			_, oppMax := botFieldMonsterSummary(st, 1-me)
			if oppMax < 5600 {
				var prefs []uint32
				if botFieldSTCount(st, 1-me) > 0 {
					prefs = append(prefs, chimeratechRampage, cyberTwinDragon)
				} else {
					prefs = append(prefs, cyberTwinDragon, chimeratechRampage)
				}
				if out, r, ok := pickFirstOffered(LocExtra, "Prefer multi-attack Power Bond Fusion over single-attack Cyber End Dragon.", prefs...); ok {
					return out, r
				}
			}
		}
	case goblinGrandEntrance:
		if p.SelectHint == addToHand && botPrint(st, code) == goblinScrounging {
			var prefs []uint32
			if !turn.activated[goblinGoneWild] {
				prefs = append(prefs, goblinGoneWild)
			}
			if !turn.activated[goblinMeanMerciless] {
				prefs = append(prefs, goblinMeanMerciless)
			}
			if !turn.activated[goblinDuggCharger] {
				prefs = append(prefs, goblinDuggCharger)
			}
			prefs = append(prefs, goblinClatterSploder)
			if out, r, ok := pickFirstOffered(LocDeck, "Search an active Goblin Biker starter instead of Scrounging Goblin.", prefs...); ok {
				return out, r
			}
		}
	case goblinDuggCharger:
		if p.SelectHint == addToHand {
			var prefs []uint32
			if !turn.activated[goblinGrandEntrance] {
				prefs = append(prefs, goblinGrandEntrance)
			}
			if !turn.activated[goblinGrandBreakout] {
				prefs = append(prefs, goblinGrandBreakout)
			}
			if out, r, ok := pickFirstOffered(LocDeck, "Search Goblin Biker Grand Entrance for follow-up extension.", prefs...); ok {
				return out, r
			}
		}
	case goblinGoneWild, goblinGrandBreakout:
		if p.SelectHint == specialSummon && botPrint(st, code) == goblinScrounging {
			// Ensure we keep 2 Fiend bodies available for Unchained Soul Lord of Yama before summoning Warrior-Type Dugg Charger.
			fiendsOnField := 0
			for _, mc := range st.MZone[me] {
				if mc.IsFaceUp() {
					if c := botCard(st, mc.Code); c != nil && c.Race == 8 {
						fiendsOnField++
					}
				}
			}
			yamaReady := turn.activated[unchainedYama] || fiendsOnField >= 2
			var prefs []uint32
			if yamaReady && !turn.activated[goblinDuggCharger] {
				prefs = append(prefs, goblinDuggCharger)
			}
			if !turn.activated[goblinMeanMerciless] {
				prefs = append(prefs, goblinMeanMerciless) // Fiend-Type for Yama + hand summon!
			}
			if !turn.activated[goblinGoneWild] {
				prefs = append(prefs, goblinGoneWild) // Fiend-Type!
			}
			if !turn.activated[goblinDuggCharger] {
				prefs = append(prefs, goblinDuggCharger)
			}
			if !turn.activated[goblinClatterSploder] {
				prefs = append(prefs, goblinClatterSploder)
			}
			if out, r, ok := pickFirstOffered(LocDeck, "Special Summon an engine Goblin Biker instead of Scrounging Goblin.", prefs...); ok {
				return out, r
			}
		}
	case unchainedYama:
		if p.SelectHint == specialSummon && botPrint(st, code) == goblinScrounging {
			if out, r, ok := pickFirstOffered(LocGrave, "Revive an Unchained Fiend from the GY for disruption or floating value.",
				unchainedRage, unchainedSharvara, unchainedSarama, unchainedAruha, unchainedRakea); ok {
				return out, r
			}
		}
	case exosisterMartha, exosisterElis, exosisterStella, exosisterSophia, exosisterIrene:
		// Mikailis's Quick-Effect banish requires it to have been Xyz Summoned THIS turn.
		// Only diversify once Mikailis has already activated this turn.
		if p.SelectHint == specialSummon && selected.Loc == LocExtra && botPrint(st, code) == exosisterMikailis && turn.activated[exosisterMikailis] {
			var prefs []uint32
			if st.TurnPlayer == me {
				if !turn.activated[exosisterKaspitell] {
					prefs = append(prefs, exosisterKaspitell)
				}
				prefs = append(prefs, exosisterGibrine, exosisterAsophiel)
			} else {
				prefs = append(prefs, exosisterGibrine, exosisterAsophiel, exosisterKaspitell)
			}
			if out, r, ok := pickFirstOffered(LocExtra, "Diversify Exosister Xyz summons once Mikailis already activated this turn.", prefs...); ok {
				return out, r
			}
		}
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
	case 26236560, 31588572, 53624265, unchainedEscape, 54807656: // Twins, Escape or Wailing
		want, zone = 41165831, LocDeck
		why = "Summon Sharvara from the Deck to keep a follow-up when it goes to the Graveyard."
	case 80801743: // Abominable Chamber
		want, zone = 41165831, LocGrave
		why = "Revive Sharvara and keep the hand available."
	case 60394026: // Ryzeal Plugin's Rank 4 selection has no dedicated hint.
		saturated := false
		for _, fc := range st.MZone[me] {
			if fc.IsFaceUp() && botPrint(st, fc.Code) == ryzealDetonator && len(fc.Overlays) >= 2 {
				saturated = true
				break
			}
		}
		if !saturated {
			want, zone = ryzealDetonator, LocMZone
			why = "Give Ryzeal Detonator material for another interruption."
		}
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
			if chosen.Code == iceRyzeal && chosen.Loc == LocHand && a.Code == iceRyzeal && a.Category == 0 && a.Loc == LocHand && !st.botReads.turn[me].activated[iceRyzeal] && !st.botReads.turn[1-me].fuwalos {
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
			case a.Code == cyberdarkChimera && extra:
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

// Even when Power Bond isn't live yet, an offer to set it confirms the
// CPU has it. Sieger counts as Cyber Dragon on the field and Core in the
// Graveyard supplies the second material after Chimera's search.
func (t *botTactics) powerBondBeforeAzalea(st *DuelState, me int) (uint32, string) {
	p := st.ActivePrompt
	// Reserve enough LP for the End Phase damage even if the Fusion
	// Summon produces Cyber End Dragon and battle fails to finish the duel.
	if !p.CanBP || st.Phase != PhaseMain1 || st.LP[me] <= 4000 ||
		(!t.hasExtra(st, me, cyberTwinDragon) && !t.hasExtra(st, me, chimeratechRampage)) {
		return 0, ""
	}
	turn := &st.botReads.turn[me]
	var sieger ActionOption
	var canSetBond bool
	for _, a := range p.Actions {
		if a.Con != me || turn.redirected[a.redirectKey()] {
			continue
		}
		switch {
		case a.Code == powerBond && a.Loc == LocHand && a.Category == 5:
			return idleWire(a), "Use Power Bond before spending its Fusion Materials on Azalea."
		case a.Code == powerBond && a.Loc == LocHand && a.Category == 4:
			canSetBond = true
		case a.Code == cyberDragonSieger && a.Loc == LocExtra && a.Category == 1:
			sieger = a
		}
	}
	if !canSetBond || sieger.Code == 0 || !turn.activated[cyberdarkChimera] || turn.negated == cyberdarkChimera ||
		turn.activated[powerBond] || st.botReads.turn[1-me].maxxC || st.botReads.turn[1-me].fuwalos {
		return 0, ""
	}
	var core, chimera bool
	for _, fc := range st.MZone[me] {
		if fc.IsFaceUp() {
			core = core || fc.Code == cyberDragonCore
			chimera = chimera || fc.Code == cyberdarkChimera
		}
	}
	if core && chimera {
		return idleWire(sieger), "Summon Sieger so Power Bond can fuse it with Cyber Dragon Core in the Graveyard."
	}
	return 0, ""
}
