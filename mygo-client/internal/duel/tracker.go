package duel

import (
	"fmt"
	"sort"

	"edopromod/mygo-client/internal/data"
)

// TrackedDeckCard represents one unique card in the local player's Main Deck with live remaining count.
type TrackedDeckCard struct {
	CardID      uint32
	Name        string
	StartCopies int
	Remaining   int
	DrawProb    float64 // probability of drawing this card on the very next draw (0..1)
	Depleted    bool
}

// OpponentSeenCard represents one unique card observed from the opponent during the duel.
type OpponentSeenCard struct {
	CardID uint32
	Name   string
	Seen   int // highest copy count observed across zones/events
	Zone   string
}

// DeckTrackerSnapshot holds the live Remaining-Deck & Opponent-Seen state for the Duel HUD overlay.
type DeckTrackerSnapshot struct {
	RemainingTotal int
	StartTotal     int
	MyCards        []TrackedDeckCard
	OpponentCards  []OpponentSeenCard
	OpponentTotal  int
}

// ComputeDeckTracker computes the local player's remaining Main Deck cards (with live draw %)
// and all unique cards seen from the opponent so far in the active duel.
func ComputeDeckTracker(st *DuelState, startMain []uint32, db *data.CardDB) DeckTrackerSnapshot {
	var snap DeckTrackerSnapshot
	if st == nil {
		return snap
	}

	cardName := func(cid uint32) string {
		if db != nil {
			if c := db.Cards[cid]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		return fmt.Sprintf("#%d", cid)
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

		// Count cards currently out of the local player's Main Deck (Hand, MZone, SZone, Grave, Removed, Overlays).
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

		remTotal := 0
		rows := make([]TrackedDeckCard, 0, len(order))
		for _, cid := range order {
			sc := startCounts[cid]
			rem := sc - outCounts[cid]
			if rem < 0 {
				rem = 0
			}
			remTotal += rem
			rows = append(rows, TrackedDeckCard{
				CardID:      cid,
				Name:        cardName(cid),
				StartCopies: sc,
				Remaining:   rem,
				Depleted:    rem == 0,
			})
		}

		// Use live engine DeckCount if available and positive for accurate draw % denominator.
		denom := remTotal
		if st.DeckCount[0] > 0 {
			denom = st.DeckCount[0]
		}
		snap.RemainingTotal = denom
		for i := range rows {
			if denom > 0 && rows[i].Remaining > 0 {
				p := float64(rows[i].Remaining) / float64(denom)
				if p > 1 {
					p = 1
				}
				rows[i].DrawProb = p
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

	// 2. Opponent Seen Cards (live PUBLIC zones only + historical OpponentSeen map)
	liveOpp := make(map[uint32]int)
	liveZone := make(map[uint32]string)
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
		for _, ov := range fc.Overlays {
			if ov != 0 {
				liveOpp[ov]++
				if liveZone[ov] == "" {
					liveZone[ov] = "Xyz Mat"
				}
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
		oppRows = append(oppRows, OpponentSeenCard{
			CardID: cid,
			Name:   cardName(cid),
			Seen:   cnt,
			Zone:   z,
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
