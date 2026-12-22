package data

import (
	"fmt"
	"sort"
)

// SmallWorldBridge represents a valid Small World (Reveal -> Bridge -> Target) path.
type SmallWorldBridge struct {
	RevealID    uint32
	RevealName  string
	BridgeID    uint32
	BridgeName  string
	TargetID    uint32
	TargetName  string
	RevealTrait string // The single trait shared by Reveal and Bridge
	TargetTrait string // The single trait shared by Bridge and Target
}

// SmallWorldSummary summarizes all valid Small World monster bridges in a Main Deck.
type SmallWorldSummary struct {
	MonsterCount int
	TotalPaths   int
	Bridges      []SmallWorldBridge
	TopBridges   []SmallWorldBridge // capped & sorted by utility for UI display
}

// smallWorldSharedTrait returns (traitLabel, true) iff monsters a and b share
// EXACTLY ONE of {Type/Race, Attribute, Level, ATK, DEF}.
// Per OCG/TCG rulings, "?" ATK or DEF (negative in cards.cdb) never matches anything.
func smallWorldSharedTrait(a, b *Card) (string, bool) {
	if a == nil || b == nil {
		return "", false
	}
	matches := 0
	trait := ""

	if a.Race != 0 && a.Race == b.Race {
		matches++
		trait = a.RaceName()
	}
	if a.Attribute != 0 && a.Attribute == b.Attribute {
		matches++
		trait = a.AttributeName()
	}
	if a.Level() > 0 && a.Level() == b.Level() {
		matches++
		trait = fmt.Sprintf("Lv %d", a.Level())
	}
	if a.ATK >= 0 && b.ATK >= 0 && a.ATK == b.ATK {
		matches++
		trait = fmt.Sprintf("ATK %d", a.ATK)
	}
	if a.DEF >= 0 && b.DEF >= 0 && a.DEF == b.DEF {
		matches++
		trait = fmt.Sprintf("DEF %d", a.DEF)
	}
	if matches != 1 {
		return "", false
	}
	return trait, true
}

// ComputeSmallWorldBridges computes all valid Small World (Reveal -> Bridge -> Target)
// monster paths in the deck's Main Deck.
func ComputeSmallWorldBridges(d *Deck, db *CardDB) SmallWorldSummary {
	var out SmallWorldSummary
	if d == nil || db == nil || len(d.Main) == 0 {
		return out
	}

	seen := make(map[uint32]bool, len(d.Main))
	monsters := make([]*Card, 0, len(d.Main))
	for _, cid := range d.Main {
		if seen[cid] {
			continue
		}
		seen[cid] = true
		c := db.Cards[cid]
		if c == nil || !c.IsMonster() || c.IsExtra() {
			continue
		}
		monsters = append(monsters, c)
	}
	sort.Slice(monsters, func(i, j int) bool {
		return monsters[i].Name < monsters[j].Name
	})
	out.MonsterCount = len(monsters)
	if len(monsters) < 2 {
		return out
	}

	// Precompute pairwise exact-1 matches.
	n := len(monsters)
	edge := make([][]string, n)
	for i := 0; i < n; i++ {
		edge[i] = make([]string, n)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if tr, ok := smallWorldSharedTrait(monsters[i], monsters[j]); ok {
				edge[i][j] = tr
				edge[j][i] = tr
			}
		}
	}

	// Count bridge connectivity so the most versatile bridges surface first.
	bridgeReach := make(map[uint32]int, n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i == j || edge[i][j] == "" {
				continue
			}
			for k := 0; k < n; k++ {
				if k == j || k == i || edge[j][k] == "" {
					continue
				}
				bridgeReach[monsters[j].ID]++
				out.Bridges = append(out.Bridges, SmallWorldBridge{
					RevealID:    monsters[i].ID,
					RevealName:  monsters[i].Name,
					BridgeID:    monsters[j].ID,
					BridgeName:  monsters[j].Name,
					TargetID:    monsters[k].ID,
					TargetName:  monsters[k].Name,
					RevealTrait: edge[i][j],
					TargetTrait: edge[j][k],
				})
			}
		}
	}
	out.TotalPaths = len(out.Bridges)

	sorted := append([]SmallWorldBridge(nil), out.Bridges...)
	sort.Slice(sorted, func(i, j int) bool {
		ri, rj := bridgeReach[sorted[i].BridgeID], bridgeReach[sorted[j].BridgeID]
		if ri != rj {
			return ri > rj
		}
		if sorted[i].RevealName != sorted[j].RevealName {
			return sorted[i].RevealName < sorted[j].RevealName
		}
		if sorted[i].BridgeName != sorted[j].BridgeName {
			return sorted[i].BridgeName < sorted[j].BridgeName
		}
		return sorted[i].TargetName < sorted[j].TargetName
	})
	if len(sorted) > 24 {
		out.TopBridges = sorted[:24]
	} else {
		out.TopBridges = sorted
	}
	return out
}
