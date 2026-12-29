package duel

import (
	"encoding/binary"
	"fmt"
	"sort"

	"edopromod/mygo-client/internal/data"
)

const (
	// ReasonRule matches OCGCore REASON_RULE (0x400) for pure game-rule card movements.
	ReasonRule uint32 = 0x400
	// MsgFlipSummoned matches OCGCore MSG_FLIPSUMMONED (65).
	MsgFlipSummoned uint8 = 65
)

// ReplayHandtrapHit represents a potential meta handtrap choke point detected in a replay.
// Inspired by kiraqjx/ygo-combo's replayHandtraps.ts, generalized to work directly on
// EDOPro/YGOPro RawPacket streams for both players with chain-blocking ("Dodged") awareness.
type ReplayHandtrapHit struct {
	ID         string // "ash", "dominus-impulse", "imperm", "ghost-belle", "ghost-ogre", "droll", "nibiru"
	Name       string // human-readable handtrap name
	CardCode   uint32 // passcode of the handtrap (for art/badges)
	Player     int    // 0 or 1: player whose play could be hit by the opponent's handtrap
	Step       int    // 1-based action step index
	Turn       int    // 1-based turn number
	Phase      uint16 // duel phase bitmask (PhaseMain1, PhaseMain2, etc.)
	PktIdx     int    // 1-based packet index for SeekToPacket
	SourceCode uint32 // card being negated/interrupted
	SourceName string
	Trigger    string // concise description of what triggered the window
	Effect     string // consequence if the handtrap resolves
	Scope      string // "instant" or "rest-of-turn"
	Dodged     bool   // true when chain-blocked by a later self-stacked CL
	DodgeNote  string // e.g. "Chain-blocked: CL1 sealed by CL2"
}

// ReplayCardFlow represents a directed card-to-card movement edge attributed to its
// triggering source card (via active solving chain, pre-chain cost, or pre-summon material).
// Inspired by kiraqjx/ygo-combo's replayFlows.ts.
type ReplayCardFlow struct {
	Player     int    // 0 or 1
	SourceCode uint32 // card that caused the move (activator / summoned monster)
	SourceName string
	TargetCode uint32 // card that was moved
	TargetName string
	FromLoc    uint32 // source OCG location bitmask
	ToLoc      uint32 // destination OCG location bitmask
	FromLabel  string // "Deck", "Hand", "Field", "GY", "Banished", "Extra"
	ToLabel    string
	Count      int
}

// ReplayAuditReport bundles handtrap choke-points and card-flow attribution for a replay.
type ReplayAuditReport struct {
	Hits  []ReplayHandtrapHit
	Flows []ReplayCardFlow
}

type handtrapMeta struct {
	id   string
	name string
	code uint32
}

var replayHandtrapCatalog = struct {
	ash     handtrapMeta
	impulse handtrapMeta
	imperm  handtrapMeta
	belle   handtrapMeta
	ogre    handtrapMeta
	droll   handtrapMeta
	nibiru  handtrapMeta
}{
	ash:     handtrapMeta{id: "ash", name: "Ash Blossom", code: 14558127},
	impulse: handtrapMeta{id: "dominus-impulse", name: "Dominus Impulse", code: 40366667},
	imperm:  handtrapMeta{id: "imperm", name: "Imperm / Veiler", code: 10045474},
	belle:   handtrapMeta{id: "ghost-belle", name: "Ghost Belle", code: 73642296},
	ogre:    handtrapMeta{id: "ghost-ogre", name: "Ghost Ogre", code: 59438930},
	droll:   handtrapMeta{id: "droll", name: "Droll & Lock Bird", code: 94145021},
	nibiru:  handtrapMeta{id: "nibiru", name: "Nibiru (5th Summon)", code: 27204311},
}

// FlowZoneLabel converts an OCG location bitmask to a concise zone label.
func FlowZoneLabel(loc uint32) string {
	base := loc &^ LocOverlay
	switch {
	case base&LocDeck != 0:
		return "Deck"
	case base&LocHand != 0:
		return "Hand"
	case base&LocMZone != 0:
		return "MZone"
	case base&LocSZone != 0:
		return "S/T"
	case base&LocGrave != 0:
		return "GY"
	case base&LocRemoved != 0:
		return "Banished"
	case base&LocExtra != 0:
		return "Extra"
	default:
		return ""
	}
}

func auditCardName(db *data.CardDB, code uint32) string {
	if code == 0 {
		return "Card"
	}
	if db != nil {
		if c := db.Cards[code]; c != nil && c.Name != "" {
			return c.Name
		}
	}
	return fmt.Sprintf("#%d", code)
}

func isAuditEffectMove(reason uint32) bool {
	return reason&ReasonEffect != 0 && reason&(ReasonCost|ReasonRelease|ReasonMaterial) == 0
}

func isAuditMaterialMove(reason uint32) bool {
	return reason&(ReasonMaterial|ReasonRelease) != 0
}

// findSealedChainLinks detects self-stacked simultaneous trigger chains (CL1 -> CL2 by the
// same player with no opponent chain prompt in between), where the opponent cannot respond
// directly to CL1 ("chain blocking").
func findSealedChainLinks(packets []RawPacket, compat bool) map[string]int {
	sealed := map[string]int{}
	bottom := 0
	chainID := 0
	chainLen := 0
	lastPlayer := -1
	oppPrompted := false

	for _, pkt := range packets {
		switch pkt.Type {
		case MsgStart:
			bottom, _, _ = replayStart(pkt.Data)
		case MsgSelectChain:
			if len(pkt.Data) >= 1 {
				p := (int(pkt.Data[0]) & 1) ^ bottom
				if lastPlayer >= 0 && p != lastPlayer {
					oppPrompted = true
				}
			}
		case MsgChaining:
			r := &byteReader{b: pkt.Data}
			_ = r.u32() // code
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			if chainLen == 0 {
				chainID++
			}
			prevLen := chainLen
			chainLen++
			if prevLen > 0 && p == lastPlayer && !oppPrompted {
				sealed[fmt.Sprintf("%d:%d", chainID, prevLen)] = chainLen
			}
			lastPlayer = p
			oppPrompted = false
		case MsgChainEnd:
			chainLen = 0
			lastPlayer = -1
			oppPrompted = false
		}
	}
	return sealed
}

// AnalyzeReplayHandtraps inspects a replay packet stream and returns potential meta handtrap
// choke points (Ash, Dominus Impulse, Imperm/Veiler, Ghost Ogre, Ghost Belle, Droll, Nibiru),
// marking chain-blocked links as Dodged rather than dropping them.
func AnalyzeReplayHandtraps(packets []RawPacket, compat bool, db *data.CardDB) []ReplayHandtrapHit {
	if len(packets) == 0 {
		return nil
	}
	sealed := findSealedChainLinks(packets, compat)

	type chainAct struct {
		player  int
		code    uint32
		name    string
		step    int
		turn    int
		phase   uint16
		pktIdx  int
		chainID int
	}

	type pendingSummon struct {
		player int
		code   uint32
		name   string
		step   int
		turn   int
		phase  uint16
		pktIdx int
	}

	var hits []ReplayHandtrapHit
	seen := map[string]bool{}
	chainSource := map[int]chainAct{}
	faceUpSince := map[string]int{}

	bottom := 0
	turn := 0
	phase := uint16(PhaseMain1)
	chainID := 0
	chainLen := 0
	solving := 0
	step := 0
	var summons [2]int
	var drollSeen [2]bool
	var pending *pendingSummon

	spotKey := func(player int, loc uint32, seq uint32) string {
		base := loc &^ LocOverlay
		if base != LocMZone && base != LocSZone {
			return ""
		}
		return fmt.Sprintf("%d:%d:%d", player, base, seq)
	}
	markFaceUp := func(player int, loc uint32, seq uint32, pos uint32, pktIdx int) {
		k := spotKey(player, loc, seq)
		if k == "" {
			return
		}
		if pos&PosFaceDown != 0 {
			delete(faceUpSince, k)
			return
		}
		if _, exists := faceUpSince[k]; !exists {
			faceUpSince[k] = pktIdx
		}
	}
	isSettledFaceUp := func(player int, loc uint32, seq uint32, pktIdx int) bool {
		k := spotKey(player, loc, seq)
		if k == "" {
			return false
		}
		since, ok := faceUpSince[k]
		return ok && pktIdx-since >= 2
	}

	push := func(ht handtrapMeta, player, atStep, atTurn int, atPhase uint16, pktIdx int, srcCode uint32, srcName, trigger, effect, scope, linkKey string) {
		dedup := fmt.Sprintf("%s:%d:%d", ht.id, player, atStep)
		if seen[dedup] {
			return
		}
		seen[dedup] = true
		hit := ReplayHandtrapHit{
			ID:         ht.id,
			Name:       ht.name,
			CardCode:   ht.code,
			Player:     player,
			Step:       atStep,
			Turn:       atTurn,
			Phase:      atPhase,
			PktIdx:     pktIdx,
			SourceCode: srcCode,
			SourceName: srcName,
			Trigger:    trigger,
			Effect:     effect,
			Scope:      scope,
		}
		if linkKey != "" {
			if sealedBy, ok := sealed[linkKey]; ok {
				var cID, linkNo int
				_, _ = fmt.Sscanf(linkKey, "%d:%d", &cID, &linkNo)
				hit.Dodged = true
				hit.DodgeNote = fmt.Sprintf("Chain-blocked: CL%d sealed by CL%d", linkNo, sealedBy)
			}
		}
		hits = append(hits, hit)
	}

	maybeDroll := func(player, atStep, atTurn int, atPhase uint16, pktIdx int, srcCode uint32, srcName, targetName string) {
		if player < 0 || player > 1 || drollSeen[player] {
			return
		}
		if atPhase != PhaseMain1 && atPhase != PhaseMain2 {
			return
		}
		drollSeen[player] = true
		push(
			replayHandtrapCatalog.droll,
			player, atStep, atTurn, atPhase, pktIdx, srcCode, srcName,
			fmt.Sprintf("After %s added %s from Deck", srcName, targetName),
			"Locks both players out of adding cards from Deck to Hand for the rest of this turn",
			"rest-of-turn",
			"",
		)
	}

	for i, pkt := range packets {
		pktIdx := i + 1
		switch pkt.Type {
		case MsgStart:
			bottom, _, _ = replayStart(pkt.Data)
		case MsgNewTurn:
			turn++
			phase = PhaseDraw
			summons = [2]int{}
			drollSeen = [2]bool{}
			pending = nil
		case MsgNewPhase:
			if len(pkt.Data) >= 2 {
				phase = binary.LittleEndian.Uint16(pkt.Data[0:2])
			}
		case MsgSummoning, MsgSpSummoning, MsgFlipSummoning:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			if turn == 0 {
				turn = 1
			}
			step++
			pending = &pendingSummon{
				player: p,
				code:   code,
				name:   auditCardName(db, code),
				step:   step,
				turn:   turn,
				phase:  phase,
				pktIdx: pktIdx,
			}
			markFaceUp(p, uint32(wl.loc), wl.seq, wl.pos, pktIdx)
		case MsgSummoned, MsgSpSummoned, MsgFlipSummoned:
			if pending == nil {
				break
			}
			src := pending
			pending = nil
			if src.player < 0 || src.player > 1 {
				break
			}
			summons[src.player]++
			if summons[src.player] == 5 {
				push(
					replayHandtrapCatalog.nibiru,
					src.player, src.step, src.turn, src.phase, src.pktIdx, src.code, src.name,
					fmt.Sprintf("5th summon this turn: %s", src.name),
					"Tributes all face-up monsters on the field unless an active monster negate is already established",
					"instant",
					"",
				)
			}
		case MsgSet:
			r := &byteReader{b: pkt.Data}
			_ = r.u32()
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			step++
			delete(faceUpSince, spotKey(p, uint32(wl.loc), wl.seq))
		case MsgPosChange:
			if len(pkt.Data) >= 9 {
				r := &byteReader{b: pkt.Data}
				_ = r.u32() // code
				con := (int(r.u8()) & 1) ^ bottom
				loc := uint32(r.u8())
				seq := uint32(r.u8())
				_ = r.u8() // prevPos
				currPos := uint32(r.u8())
				markFaceUp(con, loc, seq, currPos, pktIdx)
			}
		case MsgChaining:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			if turn == 0 {
				turn = 1
			}
			step++
			if chainLen == 0 {
				chainID++
				chainSource = map[int]chainAct{}
			}
			chainLen++
			name := auditCardName(db, code)
			act := chainAct{
				player:  p,
				code:    code,
				name:    name,
				step:    step,
				turn:    turn,
				phase:   phase,
				pktIdx:  pktIdx,
				chainID: chainID,
			}
			chainSource[chainLen] = act
			linkKey := fmt.Sprintf("%d:%d", chainID, chainLen)
			baseLoc := uint32(wl.loc) &^ LocOverlay
			ogreAble := isSettledFaceUp(p, baseLoc, wl.seq, pktIdx)
			if baseLoc == LocMZone {
				push(
					replayHandtrapCatalog.imperm,
					p, step, turn, phase, pktIdx, code, name,
					fmt.Sprintf("On-field monster %s activated", name),
					fmt.Sprintf("Negates %s's on-field effects until end of turn", name),
					"instant",
					linkKey,
				)
				if ogreAble {
					push(
						replayHandtrapCatalog.ogre,
						p, step, turn, phase, pktIdx, code, name,
						fmt.Sprintf("Settled monster %s activated on field", name),
						fmt.Sprintf("Destroys %s on chain resolution", name),
						"instant",
						linkKey,
					)
				}
			} else if baseLoc == LocSZone && ogreAble {
				push(
					replayHandtrapCatalog.ogre,
					p, step, turn, phase, pktIdx, code, name,
					fmt.Sprintf("Settled face-up S/T %s activated", name),
					fmt.Sprintf("Destroys %s so continuous/field resolution fails", name),
					"instant",
					linkKey,
				)
			}
		case MsgChainSolving:
			if len(pkt.Data) >= 1 {
				solving = int(pkt.Data[0])
			}
		case MsgChainSolved, MsgChainNegated, MsgChainDisabled:
			if len(pkt.Data) >= 1 {
				cl := int(pkt.Data[0])
				delete(chainSource, cl)
				if solving == cl {
					solving = 0
				}
			}
		case MsgChainEnd:
			chainLen = 0
			solving = 0
			chainSource = map[int]chainAct{}
		case MsgMove:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			prev := r.readLoc(compat)
			curr := r.readLoc(compat)
			reason := r.u32()
			pPrev := (int(prev.con) & 1) ^ bottom
			pCurr := (int(curr.con) & 1) ^ bottom
			fromLoc := uint32(prev.loc) &^ LocOverlay
			toLoc := uint32(curr.loc) &^ LocOverlay

			if k := spotKey(pPrev, fromLoc, prev.seq); k != "" {
				delete(faceUpSince, k)
			}
			if toLoc == LocMZone || toLoc == LocSZone {
				markFaceUp(pCurr, toLoc, curr.seq, curr.pos, pktIdx)
			}

			act, hasAct := chainSource[solving]
			if !hasAct {
				break
			}
			linkKey := fmt.Sprintf("%d:%d", act.chainID, solving)
			targetName := auditCardName(db, code)
			effectMove := isAuditEffectMove(reason)

			// Ash Blossom & Droll windows (Deck -> Hand / GY / MZone by effect)
			if effectMove && fromLoc == LocDeck {
				switch toLoc {
				case LocHand:
					push(
						replayHandtrapCatalog.ash,
						act.player, act.step, act.turn, act.phase, act.pktIdx, act.code, act.name,
						fmt.Sprintf("%s searched %s from Deck", act.name, targetName),
						fmt.Sprintf("Negates %s's search for %s", act.name, targetName),
						"instant",
						linkKey,
					)
					maybeDroll(act.player, act.step, act.turn, act.phase, pktIdx, act.code, act.name, targetName)
				case LocGrave:
					if !isAuditMaterialMove(reason) {
						push(
							replayHandtrapCatalog.ash,
							act.player, act.step, act.turn, act.phase, act.pktIdx, act.code, act.name,
							fmt.Sprintf("%s sent %s from Deck to GY", act.name, targetName),
							fmt.Sprintf("Negates %s's foolish send of %s", act.name, targetName),
							"instant",
							linkKey,
						)
					}
				case LocMZone:
					push(
						replayHandtrapCatalog.ash,
						act.player, act.step, act.turn, act.phase, act.pktIdx, act.code, act.name,
						fmt.Sprintf("%s Special Summoned %s from Deck", act.name, targetName),
						fmt.Sprintf("Negates %s's Deck Special Summon of %s", act.name, targetName),
						"instant",
						linkKey,
					)
				}
			}

			// Dominus Impulse window (effect that Special Summons a monster from non-field)
			if toLoc == LocMZone && fromLoc != LocMZone && fromLoc != LocSZone {
				push(
					replayHandtrapCatalog.impulse,
					act.player, act.step, act.turn, act.phase, act.pktIdx, act.code, act.name,
					fmt.Sprintf("%s Special Summoned %s", act.name, targetName),
					fmt.Sprintf("Negates %s's effect that includes a Special Summon", act.name),
					"instant",
					linkKey,
				)
			}

			// Ghost Belle window (moving/banishing a card out of GY by effect)
			if effectMove && fromLoc == LocGrave && (toLoc == LocHand || toLoc == LocDeck || toLoc == LocMZone || toLoc == LocRemoved) {
				actionWord := "moved"
				switch toLoc {
				case LocHand:
					actionWord = "recovered"
				case LocDeck:
					actionWord = "shuffled back"
				case LocMZone:
					actionWord = "reborn"
				case LocRemoved:
					actionWord = "banished"
				}
				push(
					replayHandtrapCatalog.belle,
					act.player, act.step, act.turn, act.phase, act.pktIdx, act.code, act.name,
					fmt.Sprintf("%s %s %s from GY", act.name, actionWord, targetName),
					fmt.Sprintf("Negates %s's GY interaction on %s", act.name, targetName),
					"instant",
					linkKey,
				)
			}
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Turn != hits[j].Turn {
			return hits[i].Turn < hits[j].Turn
		}
		if hits[i].Step != hits[j].Step {
			return hits[i].Step < hits[j].Step
		}
		return hits[i].ID < hits[j].ID
	})
	return hits
}

// AnalyzeReplayCardFlows attributes MSG_MOVE transitions to their triggering card via
// (1) currently solving chain link, (2) pre-chain REASON_COST, or (3) pre-summon
// REASON_MATERIAL / REASON_RELEASE, excluding pure rule movements and random draws.
func AnalyzeReplayCardFlows(packets []RawPacket, compat bool, db *data.CardDB) []ReplayCardFlow {
	if len(packets) == 0 {
		return nil
	}

	type pendingMove struct {
		player     int
		targetCode uint32
		fromLoc    uint32
		toLoc      uint32
	}
	type chainSrc struct {
		player int
		code   uint32
	}

	bucket := map[string]*ReplayCardFlow{}
	add := func(player int, srcCode, tgtCode, fromLoc, toLoc uint32) {
		if srcCode == 0 || tgtCode == 0 || srcCode == tgtCode {
			return
		}
		fromLbl := FlowZoneLabel(fromLoc)
		toLbl := FlowZoneLabel(toLoc)
		if fromLbl == "" || toLbl == "" || fromLbl == toLbl {
			return
		}
		key := fmt.Sprintf("%d:%d:%d:%s:%s", player, srcCode, tgtCode, fromLbl, toLbl)
		if existing, ok := bucket[key]; ok {
			existing.Count++
			return
		}
		bucket[key] = &ReplayCardFlow{
			Player:     player,
			SourceCode: srcCode,
			SourceName: auditCardName(db, srcCode),
			TargetCode: tgtCode,
			TargetName: auditCardName(db, tgtCode),
			FromLoc:    fromLoc,
			ToLoc:      toLoc,
			FromLabel:  fromLbl,
			ToLabel:    toLbl,
			Count:      1,
		}
	}

	bottom := 0
	chainSource := map[int]chainSrc{}
	chainLen := 0
	solving := 0
	var pendingCost []pendingMove
	var pendingMaterial []pendingMove

	for _, pkt := range packets {
		switch pkt.Type {
		case MsgStart:
			bottom, _, _ = replayStart(pkt.Data)
		case MsgChaining:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			if chainLen == 0 {
				chainSource = map[int]chainSrc{}
			}
			chainLen++
			chainSource[chainLen] = chainSrc{player: p, code: code}
			for _, mv := range pendingCost {
				if mv.player == p {
					add(p, code, mv.targetCode, mv.fromLoc, mv.toLoc)
				}
			}
			pendingCost = nil
			pendingMaterial = nil
		case MsgChainSolving:
			if len(pkt.Data) >= 1 {
				solving = int(pkt.Data[0])
			}
		case MsgChainSolved, MsgChainNegated, MsgChainDisabled:
			if len(pkt.Data) >= 1 {
				cl := int(pkt.Data[0])
				delete(chainSource, cl)
				if solving == cl {
					solving = 0
				}
			}
		case MsgChainEnd:
			chainLen = 0
			solving = 0
			chainSource = map[int]chainSrc{}
		case MsgSummoning, MsgSpSummoning, MsgFlipSummoning:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			wl := r.readLoc(compat)
			p := (int(wl.con) & 1) ^ bottom
			for _, mv := range pendingMaterial {
				if mv.player == p {
					add(p, code, mv.targetCode, mv.fromLoc, mv.toLoc)
				}
			}
			pendingCost = nil
			pendingMaterial = nil
		case MsgMove:
			r := &byteReader{b: pkt.Data}
			code := r.u32()
			prev := r.readLoc(compat)
			curr := r.readLoc(compat)
			reason := r.u32()
			pCurr := (int(curr.con) & 1) ^ bottom
			fromLoc := uint32(prev.loc) &^ LocOverlay
			toLoc := uint32(curr.loc) &^ LocOverlay
			if fromLoc == 0 || toLoc == 0 || fromLoc == toLoc {
				break
			}
			// Ignore pure game-rule movements (e.g. shuffle/reset/return to extra by rule).
			if reason&ReasonRule != 0 && reason&(ReasonEffect|ReasonCost) == 0 {
				break
			}
			if src, ok := chainSource[solving]; ok {
				add(src.player, src.code, code, fromLoc, toLoc)
				break
			}
			if reason&ReasonCost != 0 {
				pendingCost = append(pendingCost, pendingMove{
					player: pCurr, targetCode: code, fromLoc: fromLoc, toLoc: toLoc,
				})
				break
			}
			if reason&(ReasonMaterial|ReasonRelease) != 0 {
				pendingMaterial = append(pendingMaterial, pendingMove{
					player: pCurr, targetCode: code, fromLoc: fromLoc, toLoc: toLoc,
				})
			}
		}
	}

	out := make([]ReplayCardFlow, 0, len(bucket))
	for _, f := range bucket {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].SourceName != out[j].SourceName {
			return out[i].SourceName < out[j].SourceName
		}
		return out[i].TargetName < out[j].TargetName
	})
	return out
}

// BuildReplayAuditReport computes both Handtrap Choke-Points and Card-Flow Attribution for rf.
func BuildReplayAuditReport(rf *ReplayFile, db *data.CardDB) ReplayAuditReport {
	if rf == nil || len(rf.Packets) == 0 {
		return ReplayAuditReport{}
	}
	return ReplayAuditReport{
		Hits:  AnalyzeReplayHandtraps(rf.Packets, rf.IsCompatStream, db),
		Flows: AnalyzeReplayCardFlows(rf.Packets, rf.IsCompatStream, db),
	}
}
