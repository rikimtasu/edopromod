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
	ID                string    `json:"id"`
	Timestamp         time.Time `json:"timestamp"`
	Mode              string    `json:"mode"` // "solo" or "online"
	DeckName          string    `json:"deck_name"`
	Opponent          string    `json:"opponent"`
	OpponentArchetype string    `json:"opponent_archetype,omitempty"`
	WentFirst         bool      `json:"went_first"`
	CoinKnown         bool      `json:"coin_known,omitempty"`
	WonCoin           bool      `json:"won_coin,omitempty"`
	Won               bool      `json:"won"`
	Turns             int       `json:"turns"`
	FinalLP0          int       `json:"final_lp0"` // Local player's ending LP
	FinalLP1          int       `json:"final_lp1"` // Opponent's ending LP
	ReplayPath        string    `json:"replay_path,omitempty"`
}

// OverallMatchStats aggregates performance across all recorded matches.
type OverallMatchStats struct {
	Total         int     `json:"total"`
	Wins          int     `json:"wins"`
	Losses        int     `json:"losses"`
	WinRate       float64 `json:"win_rate"`
	FirstTotal    int     `json:"first_total"`
	FirstWins     int     `json:"first_wins"`
	FirstWinRate  float64 `json:"first_win_rate"`
	SecondTotal   int     `json:"second_total"`
	SecondWins    int     `json:"second_wins"`
	SecondWinRate float64 `json:"second_win_rate"`
	CoinTotal     int     `json:"coin_total"`
	CoinWins      int     `json:"coin_wins"`
	CoinWinRate   float64 `json:"coin_win_rate"`
	Streak        int     `json:"streak"`      // >0 = current win streak, <0 = current loss streak
	BestStreak    int     `json:"best_streak"` // longest win streak in the set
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
	return writeFileAtomic(path, raw, 0o644)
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

	// Longest win streak across the sorted slice
	curWinRun := 0
	for _, r := range sorted {
		if r.Won {
			curWinRun++
			if curWinRun > overall.BestStreak {
				overall.BestStreak = curWinRun
			}
		} else {
			curWinRun = 0
		}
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
		if r.CoinKnown {
			overall.CoinTotal++
			if r.WonCoin {
				overall.CoinWins++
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
	overall.CoinWinRate = pct(overall.CoinWins, overall.CoinTotal)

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

// FilterMatchRecordsSince returns all match records whose timestamp is at or after since.
func FilterMatchRecordsSince(records []MatchRecord, since time.Time) []MatchRecord {
	if len(records) == 0 {
		return nil
	}
	if since.IsZero() {
		return append([]MatchRecord(nil), records...)
	}
	var out []MatchRecord
	for _, r := range records {
		if !r.Timestamp.Before(since) {
			out = append(out, r)
		}
	}
	return out
}

// ArchetypeMatchStats aggregates win-rate and Going 1st/2nd splits against a detected opponent archetype.
type ArchetypeMatchStats struct {
	Archetype     string    `json:"archetype"`
	Total         int       `json:"total"`
	Wins          int       `json:"wins"`
	Losses        int       `json:"losses"`
	WinRate       float64   `json:"win_rate"`
	FirstTotal    int       `json:"first_total"`
	FirstWins     int       `json:"first_wins"`
	FirstWinRate  float64   `json:"first_win_rate"`
	SecondTotal   int       `json:"second_total"`
	SecondWins    int       `json:"second_wins"`
	SecondWinRate float64   `json:"second_win_rate"`
	LastPlayed    time.Time `json:"last_played"`
}

// ComputeArchetypeStats groups match records by detected opponent archetype.
func ComputeArchetypeStats(records []MatchRecord, deckFilter string) []ArchetypeMatchStats {
	filter := strings.TrimSpace(deckFilter)
	byArch := map[string]*ArchetypeMatchStats{}
	for _, r := range records {
		if filter != "" && !strings.EqualFold(strings.TrimSpace(r.DeckName), filter) {
			continue
		}
		arch := strings.TrimSpace(r.OpponentArchetype)
		if arch == "" {
			arch = "Unknown"
		}
		st, ok := byArch[arch]
		if !ok {
			st = &ArchetypeMatchStats{Archetype: arch}
			byArch[arch] = st
		}
		st.Total++
		if r.Won {
			st.Wins++
		} else {
			st.Losses++
		}
		if r.WentFirst {
			st.FirstTotal++
			if r.Won {
				st.FirstWins++
			}
		} else {
			st.SecondTotal++
			if r.Won {
				st.SecondWins++
			}
		}
		if r.Timestamp.After(st.LastPlayed) {
			st.LastPlayed = r.Timestamp
		}
	}
	out := make([]ArchetypeMatchStats, 0, len(byArch))
	for _, st := range byArch {
		st.WinRate = pct(st.Wins, st.Total)
		st.FirstWinRate = pct(st.FirstWins, st.FirstTotal)
		st.SecondWinRate = pct(st.SecondWins, st.SecondTotal)
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		if (out[i].Archetype == "Unknown") != (out[j].Archetype == "Unknown") {
			return out[i].Archetype != "Unknown"
		}
		if out[i].WinRate != out[j].WinRate {
			return out[i].WinRate > out[j].WinRate
		}
		return out[i].LastPlayed.After(out[j].LastPlayed)
	})
	return out
}

// genericStapleCodes lists ubiquitous handtraps, board-breakers, and generic Extra Deck staples
// that should not skew opponent archetype detection.
var genericStapleCodes = map[uint32]bool{
	14558127: true, // Ash Blossom & Joyous Spring
	23434538: true, // Maxx "C"
	10045474: true, // Infinite Impermanence
	97268402: true, // Effect Veiler
	27204311: true, // Nibiru, the Primal Being
	24224830: true, // Called by the Grave
	65681983: true, // Crossout Designator
	94145021: true, // Droll & Lock Bird
	59438930: true, // Ghost Ogre & Snow Rabbit
	73642296: true, // Ghost Belle & Haunted Mansion
	52038441: true, // Ghost Mourner & Moonlit Chill
	60643553: true, // Ghost Sister & Spooky Dogwood
	25311006: true, // Triple Tactics Talent
	35269904: true, // Triple Tactics Thrust
	24299458: true, // Forbidden Droplet
	42141493: true, // Mulcharmy Fuwalos
	84192580: true, // Mulcharmy Purulia
	87126721: true, // Mulcharmy Meowls
	91800273: true, // Dimension Shifter
	15693423: true, // Evenly Matched
	84211599: true, // Pot of Prosperity
	49238328: true, // Pot of Extravagance
	35261759: true, // Pot of Desires
	48130397: true, // Super Polymerization
	18144506: true, // Harpie's Feather Duster
	14532163: true, // Lightning Storm
	29301450: true, // S:P Little Knight
	65741786: true, // I:P Masquerena
	86066372: true, // Accesscode Talker
	4280258:  true, // Apollousa, Bow of the Goddess
	84815190: true, // Baronne de Fleur
	90448279: true, // Divine Arsenal AA-ZEUS - Sky Thunder
	93039339: true, // Super Starslayer TY-PHON - Sky Crisis
	2857636:  true, // Knightmare Phoenix
	38342335: true, // Knightmare Unicorn
	75452921: true, // Knightmare Cerberus
	50588353: true, // Crystron Halqifibrax
	41999284: true, // Linkuriboh
	60303245: true, // Salamangreat Almiraj
}

// genericMetaArchetypes are overly broad card-category setnames that should be down-weighted
// compared to true deck archetypes.
var genericMetaArchetypes = map[string]bool{
	"number":         true,
	"c":              true,
	"chaos":          true,
	"fusion":         true,
	"polymerization": true,
	"xyz":            true,
	"synchro":        true,
	"pendulum":       true,
	"rank-up-magic":  true,
	"forbidden":      true,
	"hole":           true,
	"trap hole":      true,
	"solemn":         true,
	"pot":            true,
	"mulcharmy":      true,
	"ghost girl":     true,
}

// DetectOpponentArchetype infers the opponent's primary archetype (or "A / B" hybrid)
// from observed opponent card codes using CardDB setnames while filtering generic staples.
func DetectOpponentArchetype(db *CardDB, seen map[uint32]int) string {
	if db == nil || len(seen) == 0 {
		return "Unknown"
	}
	type scoreEntry struct {
		name     string
		score    float64
		distinct int
	}
	scores := map[string]*scoreEntry{}
	for code, count := range seen {
		if code == 0 || count <= 0 || genericStapleCodes[code] {
			continue
		}
		card := db.Cards[code]
		if card == nil {
			continue
		}
		archs := db.ArchetypesOf(card)
		if len(archs) == 0 {
			continue
		}
		// Weight distinct cards strongly; give modest credit to additional copies & Extra Deck bosses.
		extraCopies := count - 1
		if extraCopies > 2 {
			extraCopies = 2
		}
		baseWeight := 1.0 + 0.35*float64(extraCopies)
		if card.IsExtra() {
			baseWeight += 0.35
		}
		for _, arch := range archs {
			name := strings.TrimSpace(arch)
			if name == "" {
				continue
			}
			w := baseWeight
			if genericMetaArchetypes[strings.ToLower(name)] {
				w *= 0.25
			}
			e, ok := scores[name]
			if !ok {
				e = &scoreEntry{name: name}
				scores[name] = e
			}
			e.score += w
			e.distinct++
		}
	}
	if len(scores) == 0 {
		return "Unknown"
	}
	ranked := make([]scoreEntry, 0, len(scores))
	for _, e := range scores {
		ranked = append(ranked, *e)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].distinct != ranked[j].distinct {
			return ranked[i].distinct > ranked[j].distinct
		}
		return ranked[i].name < ranked[j].name
	})
	top := ranked[0]
	if top.score < 0.8 {
		return "Unknown"
	}
	if len(ranked) >= 2 {
		second := ranked[1]
		// Report a hybrid (e.g. "Snake-Eye / Fiendsmith") when the secondary engine is strong and distinct.
		if second.distinct >= 2 && second.score >= top.score*0.55 &&
			!genericMetaArchetypes[strings.ToLower(second.name)] &&
			!strings.Contains(strings.ToLower(top.name), strings.ToLower(second.name)) &&
			!strings.Contains(strings.ToLower(second.name), strings.ToLower(top.name)) {
			return top.name + " / " + second.name
		}
	}
	return top.name
}
