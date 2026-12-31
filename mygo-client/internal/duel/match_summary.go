package duel

import (
	"fmt"
	"sort"
	"time"
)

// PlayerMatchStats summarizes one player's activity across a duel.
type PlayerMatchStats struct {
	Name          string
	FinalLP       int
	LowestLP      int
	HighestLP     int
	Summons       int
	Chains        int
	Negates       int
	Attacks       int
	Draws         int
	DamageDealt   int
	GraveCount    int
	BanishedCount int
	DeckLeft      int
	HandLeft      int
	ExtraLeft     int
	TotalActions  int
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

// MatchSummary holds post-duel metrics, head-to-head stats, played duration, and MVP card breakdown.
type MatchSummary struct {
	Winner        int // -1=ongoing, 0=You, 1=Opponent, 2=Draw
	WinReason     int
	WinReasonText string
	TotalTurns    int
	Duration      time.Duration
	StartLP       int
	MaxChain      int
	Players       [2]PlayerMatchStats
	MVP           *MVPCardStat
	TopCards      []MVPCardStat
	Highlights    []string
}

// WinReasonLabel converts a YGOPro MSG_WIN reason code into a readable label.
func WinReasonLabel(reason int) string {
	switch reason {
	case 0x00:
		return "Surrender"
	case 0x01:
		return "LP Reduced to 0"
	case 0x02:
		return "Deck Out"
	case 0x03:
		return "Time Limit"
	case 0x04:
		return "Connection Lost"
	case 0x10:
		return "Exodia the Forbidden One"
	case 0x11:
		return "Final Countdown"
	case 0x12:
		return "Vennominaga"
	case 0x13:
		return "Horakhty"
	case 0x14:
		return "Exodius"
	case 0x15:
		return "Destiny Board"
	case 0x16:
		return "Last Turn"
	case 0x17:
		return "Number 88: Gimmick Puppet"
	case 0x18:
		return "Number C88: Disaster Leo"
	case 0x19:
		return "Jackpot 7"
	case 0x1a:
		return "Relay Soul"
	case 0x1b:
		return "Ghostrick Angel of Mischief"
	case 0x1c:
		return "Phantasm Spiral Assault"
	case 0x1d:
		return "F.A. Winners"
	case 0x1e:
		return "Flying Elephant"
	case 0x1f:
		return "Exodia, the Legendary Defender"
	case 0x20:
		return "True Exodia"
	case 0x21:
		return "Number iC1000: Numerounius Numerounia"
	case 0x22:
		return "Musical Sumo Dice Games"
	case 0x23:
		return "Summer Schoolwork Successful!"
	case 0x30:
		return "Creator of Miracles"
	case 0x51:
		return "Evil 1"
	case 0x52:
		return "Number iC1000: Numerounius Numerounia"
	case 0x53:
		return "Zero Gate of the Void"
	case 0x54:
		return "Deuce"
	case 0x55:
		return "Action Field"
	case 0x56:
		return "Deck Masters"
	case 0x57:
		return "Draw of Fate"
	case 0x58:
		return "Musical Sumo Dice Games"
	case 0x59:
		return "Summer Schoolwork Successful!"
	default:
		if reason >= 0x10 {
			return fmt.Sprintf("Special Victory (0x%02X)", reason)
		}
		return "Duel Complete"
	}
}

// FormatMatchDuration formats a duel duration as MM:SS (or H:MM:SS for long duels).
func FormatMatchDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// ComputeMatchSummary aggregates DuelState logs and LP history into a post-duel summary and MVP ranking.
func ComputeMatchSummary(st *DuelState, useJA bool) *MatchSummary {
	sum := &MatchSummary{
		Winner: -1,
	}
	if st == nil {
		return sum
	}
	sum.Winner = st.Winner
	sum.WinReason = st.WinReason
	if st.Winner >= 0 {
		sum.WinReasonText = WinReasonLabel(st.WinReason)
	}
	sum.TotalTurns = st.Turn
	if sum.TotalTurns < 1 {
		sum.TotalTurns = 1
	}
	if !st.IsReplay && !st.StartTime.IsZero() {
		end := st.EndTime
		if end.IsZero() {
			end = time.Now()
		}
		if d := end.Sub(st.StartTime); d > 0 {
			sum.Duration = d
		}
	}
	startLP := st.StartLP
	if startLP <= 0 {
		startLP = 8000
	}
	sum.StartLP = startLP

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
			Name:          name,
			FinalLP:       st.LP[p],
			LowestLP:      startLP,
			HighestLP:     startLP,
			GraveCount:    len(st.Grave[p]),
			BanishedCount: len(st.Removed[p]),
			DeckLeft:      st.DeckCount[p],
			HandLeft:      len(st.Hand[p]),
			ExtraLeft:     st.ExtraCount[p],
		}
		if st.LP[p] < sum.Players[p].LowestLP {
			sum.Players[p].LowestLP = st.LP[p]
		}
		if st.LP[p] > sum.Players[p].HighestLP {
			sum.Players[p].HighestLP = st.LP[p]
		}
	}

	// Compute damage dealt and LP extremes from LP history.
	prev0, prev1 := startLP, startLP
	for _, snap := range st.LPHistory {
		if !snap.NonDamage && snap.LP1 < prev1 {
			sum.Players[0].DamageDealt += prev1 - snap.LP1
		}
		if !snap.NonDamage && snap.LP0 < prev0 {
			sum.Players[1].DamageDealt += prev0 - snap.LP0
		}
		if snap.LP0 < sum.Players[0].LowestLP {
			sum.Players[0].LowestLP = snap.LP0
		}
		if snap.LP0 > sum.Players[0].HighestLP {
			sum.Players[0].HighestLP = snap.LP0
		}
		if snap.LP1 < sum.Players[1].LowestLP {
			sum.Players[1].LowestLP = snap.LP1
		}
		if snap.LP1 > sum.Players[1].HighestLP {
			sum.Players[1].HighestLP = snap.LP1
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
				if useJA && c.NameJA != "" {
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
		if e.Kind == LogChain && e.Text != "" {
			var cl int
			if n, _ := fmt.Sscanf(e.Text, "CL%d", &cl); n == 1 && cl > sum.MaxChain {
				sum.MaxChain = cl
			}
		}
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
		case LogNegate, LogAttackNegated:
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
		case LogDraw:
			sum.Players[p].Draws += max(1, e.DrawCount)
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
		if all[i].Code != all[j].Code {
			return all[i].Code < all[j].Code
		}
		return all[i].Player < all[j].Player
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

		// Remaining top cards (up to 4 runners-up).
		for i, c := range all {
			if i == mvpIdx {
				continue
			}
			sum.TopCards = append(sum.TopCards, c)
			if len(sum.TopCards) >= 4 {
				break
			}
		}
	}

	// Build concrete match highlights so the post-duel summary explains what actually happened.
	biggestHit := 0
	biggestHitTurn := 0
	biggestHitPlayer := -1
	p0, p1 := startLP, startLP
	for _, snap := range st.LPHistory {
		if d := p1 - snap.LP1; !snap.NonDamage && d > biggestHit {
			biggestHit = d
			biggestHitTurn = snap.Turn
			biggestHitPlayer = 0
		}
		if d := p0 - snap.LP0; !snap.NonDamage && d > biggestHit {
			biggestHit = d
			biggestHitTurn = snap.Turn
			biggestHitPlayer = 1
		}
		p0, p1 = snap.LP0, snap.LP1
	}
	if biggestHit > 0 && biggestHitPlayer >= 0 {
		sum.Highlights = append(sum.Highlights, fmt.Sprintf("Biggest LP swing: %s dealt %d damage on Turn %d", sum.Players[biggestHitPlayer].Name, biggestHit, maxIntLocal(biggestHitTurn, 1)))
	}
	if sum.MaxChain >= 2 {
		sum.Highlights = append(sum.Highlights, fmt.Sprintf("Longest chain reached CL%d (%d total effects activated)", sum.MaxChain, sum.Players[0].Chains+sum.Players[1].Chains))
	}
	if sum.Players[0].Negates+sum.Players[1].Negates > 0 {
		sum.Highlights = append(sum.Highlights, fmt.Sprintf("Interactions negated: %s %d · %s %d", sum.Players[0].Name, sum.Players[0].Negates, sum.Players[1].Name, sum.Players[1].Negates))
	}
	for i := len(st.LogEntries) - 1; sum.Winner >= 0 && i >= 0; i-- {
		e := st.LogEntries[i]
		if (e.Kind == LogAttack || e.Kind == LogChain || e.Kind == LogSummon) && e.Text != "" {
			sum.Highlights = append(sum.Highlights, fmt.Sprintf("Deciding play (T%d): %s", maxIntLocal(e.Turn, 1), e.Text))
			break
		}
	}

	return sum
}

func maxIntLocal(a, b int) int {
	if a > b {
		return a
	}
	return b
}
