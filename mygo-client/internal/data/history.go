package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

var matchRecordIDSeq uint64

const maxMatchHistoryRecords = 500

// MatchRecord stores one completed Solo Bot or Online duel outcome.
type MatchRecord struct {
	ID         string    `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	Mode       string    `json:"mode"` // "solo" or "online"
	DeckName   string    `json:"deck_name"`
	Opponent   string    `json:"opponent"`
	WentFirst  bool      `json:"went_first"`
	Won        bool      `json:"won"`
	Turns      int       `json:"turns"`
	FinalLP0   int       `json:"final_lp0"` // Local player's ending LP
	FinalLP1   int       `json:"final_lp1"` // Opponent's ending LP
	ReplayPath string    `json:"replay_path,omitempty"`
}

// OverallMatchStats aggregates performance across all recorded matches.
type OverallMatchStats struct {
	Total         int
	Wins          int
	Losses        int
	WinRate       float64
	FirstTotal    int
	FirstWins     int
	FirstWinRate  float64
	SecondTotal   int
	SecondWins    int
	SecondWinRate float64
	Streak        int // >0 = current win streak, <0 = current loss streak
}

// DeckMatchStats aggregates win-rate and Going 1st/2nd performance for one deck.
type DeckMatchStats struct {
	DeckName      string
	Total         int
	Wins          int
	Losses        int
	WinRate       float64
	FirstTotal    int
	FirstWins     int
	FirstWinRate  float64
	SecondTotal   int
	SecondWins    int
	SecondWinRate float64
	AvgTurns      float64
	LastPlayed    time.Time
}

// MatchHistoryPath returns the JSON storage path under <root>/config/match_history.json.
func MatchHistoryPath(root string) string {
	return filepath.Join(root, "config", "match_history.json")
}

// LoadMatchHistory loads all recorded matches sorted newest-first.
func LoadMatchHistory(root string) []MatchRecord {
	raw, err := os.ReadFile(MatchHistoryPath(root))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var records []MatchRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil
	}
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].Timestamp.After(records[j].Timestamp)
	})
	return records
}

// SaveMatchHistory persists match records to disk (capped to the most recent 500 entries).
func SaveMatchHistory(root string, records []MatchRecord) error {
	path := MatchHistoryPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	sorted := append([]MatchRecord(nil), records...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Timestamp.After(sorted[j].Timestamp)
	})
	if len(sorted) > maxMatchHistoryRecords {
		sorted = sorted[:maxMatchHistoryRecords]
	}
	raw, err := json.MarshalIndent(sorted, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// AppendMatchRecord adds a new match record, saves it, and returns the updated newest-first slice.
func AppendMatchRecord(root string, rec MatchRecord) ([]MatchRecord, error) {
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now()
	}
	if strings.TrimSpace(rec.ID) == "" {
		rec.ID = fmt.Sprintf("m-%d-%d", rec.Timestamp.UnixNano(), atomic.AddUint64(&matchRecordIDSeq, 1))
	}
	if strings.TrimSpace(rec.DeckName) == "" {
		rec.DeckName = "Unnamed Deck"
	}
	if strings.TrimSpace(rec.Opponent) == "" {
		if rec.Mode == "solo" {
			rec.Opponent = "EDOPBot"
		} else {
			rec.Opponent = "Opponent"
		}
	}
	if rec.Turns < 1 {
		rec.Turns = 1
	}

	existing := LoadMatchHistory(root)
	updated := make([]MatchRecord, 0, len(existing)+1)
	updated = append(updated, rec)
	updated = append(updated, existing...)
	if len(updated) > maxMatchHistoryRecords {
		updated = updated[:maxMatchHistoryRecords]
	}
	if err := SaveMatchHistory(root, updated); err != nil {
		return updated, err
	}
	return updated, nil
}

// DeleteMatchRecord removes a single match record by ID and persists the remainder.
func DeleteMatchRecord(root, id string) ([]MatchRecord, error) {
	existing := LoadMatchHistory(root)
	updated := make([]MatchRecord, 0, len(existing))
	for _, r := range existing {
		if r.ID != id {
			updated = append(updated, r)
		}
	}
	return updated, SaveMatchHistory(root, updated)
}

// ClearMatchHistory removes all recorded matches.
func ClearMatchHistory(root string) error {
	return SaveMatchHistory(root, []MatchRecord{})
}

// ComputeMatchStats aggregates overall and per-deck win-rate & turn-order stats.
func ComputeMatchStats(records []MatchRecord) (OverallMatchStats, []DeckMatchStats) {
	var overall OverallMatchStats
	if len(records) == 0 {
		return overall, nil
	}

	// Ensure newest-first for streak calculation.
	sorted := append([]MatchRecord(nil), records...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Timestamp.After(sorted[j].Timestamp)
	})

	// Current streak from newest match backwards
	firstOutcome := sorted[0].Won
	streakCount := 0
	for _, r := range sorted {
		if r.Won == firstOutcome {
			streakCount++
		} else {
			break
		}
	}
	if firstOutcome {
		overall.Streak = streakCount
	} else {
		overall.Streak = -streakCount
	}

	type acc struct {
		stats     DeckMatchStats
		turnTotal int
	}
	byDeck := map[string]*acc{}

	for _, r := range sorted {
		overall.Total++
		if r.Won {
			overall.Wins++
		} else {
			overall.Losses++
		}
		if r.WentFirst {
			overall.FirstTotal++
			if r.Won {
				overall.FirstWins++
			}
		} else {
			overall.SecondTotal++
			if r.Won {
				overall.SecondWins++
			}
		}

		name := strings.TrimSpace(r.DeckName)
		if name == "" {
			name = "Unnamed Deck"
		}
		a, ok := byDeck[name]
		if !ok {
			a = &acc{stats: DeckMatchStats{DeckName: name}}
			byDeck[name] = a
		}
		a.stats.Total++
		a.turnTotal += r.Turns
		if r.Won {
			a.stats.Wins++
		} else {
			a.stats.Losses++
		}
		if r.WentFirst {
			a.stats.FirstTotal++
			if r.Won {
				a.stats.FirstWins++
			}
		} else {
			a.stats.SecondTotal++
			if r.Won {
				a.stats.SecondWins++
			}
		}
		if r.Timestamp.After(a.stats.LastPlayed) {
			a.stats.LastPlayed = r.Timestamp
		}
	}

	overall.WinRate = pct(overall.Wins, overall.Total)
	overall.FirstWinRate = pct(overall.FirstWins, overall.FirstTotal)
	overall.SecondWinRate = pct(overall.SecondWins, overall.SecondTotal)

	decks := make([]DeckMatchStats, 0, len(byDeck))
	for _, a := range byDeck {
		st := a.stats
		st.WinRate = pct(st.Wins, st.Total)
		st.FirstWinRate = pct(st.FirstWins, st.FirstTotal)
		st.SecondWinRate = pct(st.SecondWins, st.SecondTotal)
		if st.Total > 0 {
			st.AvgTurns = float64(a.turnTotal) / float64(st.Total)
		}
		decks = append(decks, st)
	}
	sort.Slice(decks, func(i, j int) bool {
		if decks[i].Total != decks[j].Total {
			return decks[i].Total > decks[j].Total
		}
		if decks[i].WinRate != decks[j].WinRate {
			return decks[i].WinRate > decks[j].WinRate
		}
		return decks[i].LastPlayed.After(decks[j].LastPlayed)
	})
	return overall, decks
}

func pct(num, den int) float64 {
	if den <= 0 {
		return 0
	}
	return float64(num) * 100.0 / float64(den)
}

// MatchupMatchStats aggregates win-rate and Going 1st/2nd splits against a specific opponent.
type MatchupMatchStats struct {
	Opponent      string
	Total         int
	Wins          int
	Losses        int
	WinRate       float64
	FirstTotal    int
	FirstWins     int
	FirstWinRate  float64
	SecondTotal   int
	SecondWins    int
	SecondWinRate float64
	AvgTurns      float64
	LastPlayed    time.Time
}

// ComputeMatchupStats groups match records by opponent (optionally filtered to a single deckName).
func ComputeMatchupStats(records []MatchRecord, deckFilter string) []MatchupMatchStats {
	filter := strings.TrimSpace(deckFilter)
	type acc struct {
		stats     MatchupMatchStats
		turnTotal int
	}
	byOpp := map[string]*acc{}
	for _, r := range records {
		if filter != "" && !strings.EqualFold(strings.TrimSpace(r.DeckName), filter) {
			continue
		}
		opp := strings.TrimSpace(r.Opponent)
		if opp == "" {
			opp = "Opponent"
		}
		a, ok := byOpp[opp]
		if !ok {
			a = &acc{stats: MatchupMatchStats{Opponent: opp}}
			byOpp[opp] = a
		}
		a.stats.Total++
		a.turnTotal += r.Turns
		if r.Won {
			a.stats.Wins++
		} else {
			a.stats.Losses++
		}
		if r.WentFirst {
			a.stats.FirstTotal++
			if r.Won {
				a.stats.FirstWins++
			}
		} else {
			a.stats.SecondTotal++
			if r.Won {
				a.stats.SecondWins++
			}
		}
		if r.Timestamp.After(a.stats.LastPlayed) {
			a.stats.LastPlayed = r.Timestamp
		}
	}

	out := make([]MatchupMatchStats, 0, len(byOpp))
	for _, a := range byOpp {
		st := a.stats
		st.WinRate = pct(st.Wins, st.Total)
		st.FirstWinRate = pct(st.FirstWins, st.FirstTotal)
		st.SecondWinRate = pct(st.SecondWins, st.SecondTotal)
		if st.Total > 0 {
			st.AvgTurns = float64(a.turnTotal) / float64(st.Total)
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		if out[i].WinRate != out[j].WinRate {
			return out[i].WinRate > out[j].WinRate
		}
		return out[i].LastPlayed.After(out[j].LastPlayed)
	})
	return out
}
