package duel

import (
	"fmt"
	"sort"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// TrackedDeckCard represents one unique card in the local player's Main or Extra Deck with live remaining count.
type TrackedDeckCard struct {
	CardID       uint32
	Name         string
	StartCopies  int
	Remaining    int
	DrawProb     float64 // probability of drawing this card on the very next draw (0..1)
	Depleted     bool
	OPTKind      string // "HOPT", "HOPT-A", "SOPT", "OPD", or ""
	UsedThisTurn int
}

// OpponentSeenCard represents one unique card observed from the opponent during the duel.
type OpponentSeenCard struct {
	CardID        uint32
	Name          string
	Seen          int // highest copy count observed across zones/events
	Zone          string
	ZoneBreakdown string // e.g. "Field x1 · GY x2"
	OPTKind       string
	UsedThisTurn  int
}

// DeckTrackerSnapshot holds the expanded live 记牌器 (Remaining-Deck, Extra Deck, Draw Odds,
// OPT/Lock status, and Opponent-Seen) state for the Duel HUD overlay.
type DeckTrackerSnapshot struct {
	RemainingTotal int
	StartTotal     int
	MyCards        []TrackedDeckCard
	ExtraCards     []TrackedDeckCard
	ExtraRemaining int
	OpponentCards  []OpponentSeenCard
	OpponentTotal  int

	// Expanded 记牌器 live draw odds & zone counters
	RemMonsters  int
	RemSpells    int
	RemTraps     int
	RemHandTraps int
	MonsterProb  float64
	SpellProb    float64
	TrapProb     float64
	HandTrapProb float64
	ActiveLocks  []TurnLock
	OPTUsedCount int

	OppHandCount     int
	OppDeckCount     int
	OppExtraCount    int
	OppGYCount       int
	OppBanishedCount int
}

// ComputeDeckTracker computes the local player's remaining Main/Extra Deck cards (with live draw %,
// category odds, and OCG OPT/Lock status) and all unique cards seen from the opponent.
func ComputeDeckTracker(st *DuelState, startMain []uint32, db *data.CardDB) DeckTrackerSnapshot {
	return ComputeDeckTrackerFull(st, startMain, nil, db)
}

// ComputeDeckTrackerFull computes the full expanded 记牌器 snapshot including Extra Deck tracking.
func ComputeDeckTrackerFull(st *DuelState, startMain, startExtra []uint32, db *data.CardDB) DeckTrackerSnapshot {
	var snap DeckTrackerSnapshot
	if st == nil {
		return snap
	}

	snap.ActiveLocks = append([]TurnLock(nil), st.ActiveTurnLocks...)
	snap.OPTUsedCount = len(st.UsedThisTurn)
	snap.OppHandCount = len(st.Hand[1])
	snap.OppDeckCount = st.DeckCount[1]
	snap.OppExtraCount = st.ExtraCount[1]
	snap.OppGYCount = len(st.Grave[1])
	snap.OppBanishedCount = len(st.Removed[1])

	cardName := func(cid uint32) string {
		if db != nil {
			if c := db.Cards[cid]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		return fmt.Sprintf("#%d", cid)
	}
	cardOPT := func(cid uint32) string {
		if db != nil {
			return ExtractCardOPTKind(db.Cards[cid])
		}
		return ""
	}

	// Count cards currently out of the local player's Main/Extra Deck.
	outCounts := make(map[uint32]int)
	addCard := func(fc *FieldCard) {
		if fc == nil || fc.Code == 0 {
			return
		}
		outCounts[fc.Code]++
		for _, ov := range fc.Overlays {
			if ov != 0 {
				outCounts[ov]++
			}
		}
	}
	for _, fc := range st.Hand[0] {
		addCard(fc)
	}
	for _, fc := range st.MZone[0] {
		addCard(fc)
	}
	for _, fc := range st.SZone[0] {
		addCard(fc)
	}
	for _, fc := range st.Grave[0] {
		addCard(fc)
	}
	for _, fc := range st.Removed[0] {
		addCard(fc)
	}

	// 1. Local Player Remaining Main Deck
	if len(startMain) > 0 {
		startCounts := make(map[uint32]int, len(startMain))
		var order []uint32
		for _, cid := range startMain {
			if cid == 0 {
				continue
			}
			if startCounts[cid] == 0 {
				order = append(order, cid)
			}
			startCounts[cid]++
		}
		snap.StartTotal = len(startMain)

		remTotal := 0
		rows := make([]TrackedDeckCard, 0, len(order))
		for _, cid := range order {
			sc := startCounts[cid]
			rem := sc - outCounts[cid]
			if rem < 0 {
				rem = 0
			}
			remTotal += rem
			if rem > 0 && db != nil {
				if c := db.Cards[cid]; c != nil {
					switch {
					case c.IsMonster():
						snap.RemMonsters += rem
					case c.IsSpell():
						snap.RemSpells += rem
					case c.IsTrap():
						snap.RemTraps += rem
					}
					if IsCompetitiveStaple(cid) {
						snap.RemHandTraps += rem
					}
				}
			}
			rows = append(rows, TrackedDeckCard{
				CardID:       cid,
				Name:         cardName(cid),
				StartCopies:  sc,
				Remaining:    rem,
				Depleted:     rem == 0,
				OPTKind:      cardOPT(cid),
				UsedThisTurn: st.UsedThisTurn[cid],
			})
		}

		// Use live engine DeckCount if available and positive for accurate draw % denominator.
		denom := remTotal
		if st.DeckCount[0] > 0 {
			denom = st.DeckCount[0]
		}
		snap.RemainingTotal = denom
		if denom > 0 {
			snap.MonsterProb = clampProb(float64(snap.RemMonsters) / float64(denom))
			snap.SpellProb = clampProb(float64(snap.RemSpells) / float64(denom))
			snap.TrapProb = clampProb(float64(snap.RemTraps) / float64(denom))
			snap.HandTrapProb = clampProb(float64(snap.RemHandTraps) / float64(denom))
		}
		for i := range rows {
			if denom > 0 && rows[i].Remaining > 0 {
				rows[i].DrawProb = clampProb(float64(rows[i].Remaining) / float64(denom))
			}
		}

		// Sort: active cards first by remaining copies desc, then name; depleted cards at bottom.
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Depleted != rows[j].Depleted {
				return !rows[i].Depleted
			}
			if rows[i].Remaining != rows[j].Remaining {
				return rows[i].Remaining > rows[j].Remaining
			}
			return rows[i].Name < rows[j].Name
		})
		snap.MyCards = rows
	}

	// 1b. Local Player Remaining Extra Deck
	if len(startExtra) > 0 {
		exCounts := make(map[uint32]int, len(startExtra))
		var exOrder []uint32
		for _, cid := range startExtra {
			if cid == 0 {
				continue
			}
			if exCounts[cid] == 0 {
				exOrder = append(exOrder, cid)
			}
			exCounts[cid]++
		}
		exRows := make([]TrackedDeckCard, 0, len(exOrder))
		for _, cid := range exOrder {
			sc := exCounts[cid]
			rem := sc - outCounts[cid]
			if rem < 0 {
				rem = 0
			}
			snap.ExtraRemaining += rem
			exRows = append(exRows, TrackedDeckCard{
				CardID:       cid,
				Name:         cardName(cid),
				StartCopies:  sc,
				Remaining:    rem,
				Depleted:     rem == 0,
				OPTKind:      cardOPT(cid),
				UsedThisTurn: st.UsedThisTurn[cid],
			})
		}
		sort.Slice(exRows, func(i, j int) bool {
			if exRows[i].Depleted != exRows[j].Depleted {
				return !exRows[i].Depleted
			}
			return exRows[i].Name < exRows[j].Name
		})
		snap.ExtraCards = exRows
	}

	// 2. Opponent Seen Cards (live PUBLIC zones only + historical OpponentSeen map)
	liveOpp := make(map[uint32]int)
	liveZone := make(map[uint32]string)
	zoneMap := make(map[uint32]map[string]int)
	recordOpp := func(fc *FieldCard, zone string, alwaysPublic bool) {
		if fc == nil || fc.Code == 0 {
			return
		}
		if !alwaysPublic && !st.IsCardVisibleToLocal(1, fc.Loc, fc.Seq, fc.Pos) {
			return
		}
		liveOpp[fc.Code]++
		if liveZone[fc.Code] == "" {
			liveZone[fc.Code] = zone
		}
		if zoneMap[fc.Code] == nil {
			zoneMap[fc.Code] = map[string]int{}
		}
		zoneMap[fc.Code][zone]++
		for _, ov := range fc.Overlays {
			if ov != 0 {
				liveOpp[ov]++
				if liveZone[ov] == "" {
					liveZone[ov] = "Xyz Mat"
				}
				if zoneMap[ov] == nil {
					zoneMap[ov] = map[string]int{}
				}
				zoneMap[ov]["Xyz Mat"]++
			}
		}
	}
	for _, fc := range st.MZone[1] {
		recordOpp(fc, "Field", false)
	}
	for _, fc := range st.SZone[1] {
		recordOpp(fc, "S/T", false)
	}
	for _, fc := range st.Hand[1] {
		recordOpp(fc, "Hand", false)
	}
	for _, fc := range st.Grave[1] {
		recordOpp(fc, "GY", true)
	}
	for _, fc := range st.Removed[1] {
		recordOpp(fc, "Banished", false)
	}
	for _, fc := range st.Extra[1] {
		recordOpp(fc, "Extra", false)
	}

	merged := make(map[uint32]int, len(liveOpp)+len(st.OpponentSeen))
	for cid, cnt := range liveOpp {
		merged[cid] = cnt
	}
	for cid, cnt := range st.OpponentSeen {
		if cnt > merged[cid] {
			merged[cid] = cnt
		}
	}

	oppRows := make([]OpponentSeenCard, 0, len(merged))
	totalSeen := 0
	for cid, cnt := range merged {
		if cid == 0 || cnt <= 0 {
			continue
		}
		totalSeen += cnt
		z := liveZone[cid]
		if z == "" {
			z = "Seen"
		}
		var bParts []string
		for _, zk := range []string{"Field", "S/T", "Hand", "GY", "Banished", "Xyz Mat", "Extra"} {
			if n := zoneMap[cid][zk]; n > 0 {
				bParts = append(bParts, fmt.Sprintf("%s×%d", zk, n))
			}
		}
		oppRows = append(oppRows, OpponentSeenCard{
			CardID:        cid,
			Name:          cardName(cid),
			Seen:          cnt,
			Zone:          z,
			ZoneBreakdown: strings.Join(bParts, " · "),
			OPTKind:       cardOPT(cid),
			UsedThisTurn:  st.UsedThisTurn[cid],
		})
	}
	sort.Slice(oppRows, func(i, j int) bool {
		if oppRows[i].Seen != oppRows[j].Seen {
			return oppRows[i].Seen > oppRows[j].Seen
		}
		return oppRows[i].Name < oppRows[j].Name
	})
	snap.OpponentCards = oppRows
	snap.OpponentTotal = totalSeen
	return snap
}

func clampProb(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}
