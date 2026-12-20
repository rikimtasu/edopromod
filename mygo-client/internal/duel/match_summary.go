package duel

import (
	"fmt"
	"sort"
)

// PlayerMatchStats summarizes one player's activity across a duel.
type PlayerMatchStats struct {
	Name         string
	FinalLP      int
	Summons      int
	Chains       int
	Negates      int
	Attacks      int
	DamageDealt  int
	TotalActions int
}

// MVPCardStat tracks per-card activity and impact score during a duel.
type MVPCardStat struct {
	Code    uint32
	Name    string
	Player  int // 0=You, 1=Opponent
	Summons int
	Chains  int
	Negates int
	Attacks int
	Score   int
}

// MatchSummary holds post-duel metrics, head-to-head stats, and MVP card breakdown.
type MatchSummary struct {
	Winner     int // -1=ongoing, 0=You, 1=Opponent, 2=Draw
	TotalTurns int
	Players    [2]PlayerMatchStats
	MVP        *MVPCardStat
	TopCards   []MVPCardStat
}

// ComputeMatchSummary aggregates DuelState logs and LP history into a post-duel summary and MVP ranking.
func ComputeMatchSummary(st *DuelState, preferOCG bool) *MatchSummary {
	sum := &MatchSummary{
		Winner: -1,
	}
	if st == nil {
		return sum
	}
	sum.Winner = st.Winner
	sum.TotalTurns = st.Turn
	if sum.TotalTurns < 1 {
		sum.TotalTurns = 1
	}
	for p := 0; p < 2; p++ {
		name := st.PlayerNames[p]
		if name == "" {
			if p == 0 {
				name = "You"
			} else {
				name = "Opponent"
			}
		}
		sum.Players[p] = PlayerMatchStats{
			Name:    name,
			FinalLP: st.LP[p],
		}
	}

	// Compute damage dealt from LP history drops.
	startLP := st.StartLP
	if startLP <= 0 {
		startLP = 8000
	}
	prev0, prev1 := startLP, startLP
	for _, snap := range st.LPHistory {
		if snap.LP1 < prev1 {
			sum.Players[0].DamageDealt += prev1 - snap.LP1
		}
		if snap.LP0 < prev0 {
			sum.Players[1].DamageDealt += prev0 - snap.LP0
		}
		prev0, prev1 = snap.LP0, snap.LP1
	}
	// Fallback if LPHistory was empty but final LP dropped.
	if len(st.LPHistory) == 0 {
		if st.LP[1] < startLP {
			sum.Players[0].DamageDealt = startLP - st.LP[1]
		}
		if st.LP[0] < startLP {
			sum.Players[1].DamageDealt = startLP - st.LP[0]
		}
	}

	type cardKey struct {
		player int
		code   uint32
	}
	cardMap := make(map[cardKey]*MVPCardStat)
	getCard := func(player int, code uint32) *MVPCardStat {
		k := cardKey{player: player, code: code}
		if existing, ok := cardMap[k]; ok {
			return existing
		}
		name := fmt.Sprintf("#%d", code)
		if st.DB != nil {
			if c := st.DB.Cards[code]; c != nil {
				if preferOCG && c.NameJA != "" {
					name = c.NameJA
				} else if c.Name != "" {
					name = c.Name
				} else if c.NameJA != "" {
					name = c.NameJA
				}
			}
		}
		cs := &MVPCardStat{Code: code, Name: name, Player: player}
		cardMap[k] = cs
		return cs
	}

	for _, e := range st.LogEntries {
		p := e.Player
		if p < 0 || p > 1 {
			continue
		}
		switch e.Kind {
		case LogSummon:
			sum.Players[p].Summons++
			sum.Players[p].TotalActions++
			if e.CardCode != 0 {
				cs := getCard(p, e.CardCode)
				cs.Summons++
				cs.Score += 2
			}
		case LogChain:
			sum.Players[p].Chains++
			sum.Players[p].TotalActions++
			if e.CardCode != 0 {
				cs := getCard(p, e.CardCode)
				cs.Chains++
				cs.Score += 2
			}
		case LogNegate:
			sum.Players[p].Negates++
			sum.Players[p].TotalActions++
			if e.CardCode != 0 {
				cs := getCard(p, e.CardCode)
				cs.Negates++
				cs.Score += 4
			}
		case LogAttack:
			sum.Players[p].Attacks++
			sum.Players[p].TotalActions++
			if e.CardCode != 0 {
				cs := getCard(p, e.CardCode)
				cs.Attacks++
				cs.Score += 3
			}
		}
	}

	all := make([]MVPCardStat, 0, len(cardMap))
	for _, cs := range cardMap {
		all = append(all, *cs)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Score != all[j].Score {
			return all[i].Score > all[j].Score
		}
		ti := all[i].Summons + all[i].Chains + all[i].Negates + all[i].Attacks
		tj := all[j].Summons + all[j].Chains + all[j].Negates + all[j].Attacks
		if ti != tj {
			return ti > tj
		}
		return all[i].Code < all[j].Code
	})

	// Pick MVP: prefer the winner's top-scoring card if available, otherwise highest overall.
	if len(all) > 0 {
		mvpIdx := 0
		if sum.Winner == 0 || sum.Winner == 1 {
			for i := range all {
				if all[i].Player == sum.Winner {
					mvpIdx = i
					break
				}
			}
		}
		chosen := all[mvpIdx]
		sum.MVP = &chosen

		// Remaining top cards (up to 3 runners-up).
		for i, c := range all {
			if i == mvpIdx {
				continue
			}
			sum.TopCards = append(sum.TopCards, c)
			if len(sum.TopCards) >= 3 {
				break
			}
		}
	}

	return sum
}
