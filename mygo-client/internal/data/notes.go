package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

var matchupIDSeq uint64

func nextMatchupID() string {
	return fmt.Sprintf("mu-%d-%d", time.Now().UnixNano(), atomic.AddUint64(&matchupIDSeq, 1))
}

// MatchupNote stores going 1st/2nd plans and side-decking swaps against a specific opponent archetype.
type MatchupNote struct {
	ID           string   `json:"id"`
	Opponent     string   `json:"opponent"`
	Going1st     string   `json:"going_1st"`
	Going2nd     string   `json:"going_2nd"`
	SideIn       string   `json:"side_in"`
	SideOut      string   `json:"side_out"`
	SideInCards  []uint32 `json:"side_in_cards,omitempty"`
	SideOutCards []uint32 `json:"side_out_cards,omitempty"`
}

// DeckNotes stores general combo/strategy notes and per-matchup side-deck guides for one deck.
type DeckNotes struct {
	DeckName     string        `json:"deck_name"`
	GeneralNotes string        `json:"general_notes"`
	Matchups     []MatchupNote `json:"matchups"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// DeckNotesPath returns the JSON storage path under <root>/config/deck_notes.json.
func DeckNotesPath(root string) string {
	return filepath.Join(root, "config", "deck_notes.json")
}

// LoadAllDeckNotes reads the map of deckName -> DeckNotes from disk.
func LoadAllDeckNotes(root string) map[string]DeckNotes {
	raw, err := os.ReadFile(DeckNotesPath(root))
	if err != nil || len(raw) == 0 {
		return map[string]DeckNotes{}
	}
	var all map[string]DeckNotes
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		return map[string]DeckNotes{}
	}
	return all
}

// GetDeckNotes returns saved notes for a specific deck (or an empty DeckNotes struct).
func GetDeckNotes(root, deckName string) DeckNotes {
	key := strings.TrimSpace(deckName)
	all := LoadAllDeckNotes(root)
	if n, ok := all[key]; ok {
		if n.DeckName == "" {
			n.DeckName = key
		}
		return n
	}
	return DeckNotes{DeckName: key}
}

// SaveDeckNotes persists updated notes for one deck.
func SaveDeckNotes(root string, notes DeckNotes) error {
	key := strings.TrimSpace(notes.DeckName)
	if key == "" {
		return fmt.Errorf("deck name is required")
	}
	notes.DeckName = key
	notes.UpdatedAt = time.Now()
	for i := range notes.Matchups {
		if strings.TrimSpace(notes.Matchups[i].ID) == "" {
			notes.Matchups[i].ID = nextMatchupID()
		}
	}
	all := LoadAllDeckNotes(root)
	all[key] = notes
	return writeAllDeckNotes(root, all)
}

// AddMatchupNote appends a matchup entry to a deck's notes and saves it.
func AddMatchupNote(root, deckName string, mu MatchupNote) (DeckNotes, error) {
	n := GetDeckNotes(root, deckName)
	if strings.TrimSpace(mu.ID) == "" {
		mu.ID = nextMatchupID()
	}
	mu.Opponent = strings.TrimSpace(mu.Opponent)
	if mu.Opponent == "" {
		return n, fmt.Errorf("opponent deck name is required")
	}
	n.Matchups = append(n.Matchups, mu)
	return n, SaveDeckNotes(root, n)
}

// DeleteMatchupNote removes one matchup entry by ID and saves the deck notes.
func DeleteMatchupNote(root, deckName, matchupID string) (DeckNotes, error) {
	n := GetDeckNotes(root, deckName)
	out := make([]MatchupNote, 0, len(n.Matchups))
	for _, m := range n.Matchups {
		if m.ID != matchupID {
			out = append(out, m)
		}
	}
	n.Matchups = out
	return n, SaveDeckNotes(root, n)
}

func writeAllDeckNotes(root string, all map[string]DeckNotes) error {
	path := DeckNotesPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}

// SidePlanResult summarizes the outcome of applying a MatchupNote's side-decking swaps.
type SidePlanResult struct {
	SwappedIn  int
	SwappedOut int
	Warnings   []string
}

// FormatSideCardSummary renders a list of card IDs as "3x Card Name, 2x Other Card".
func FormatSideCardSummary(ids []uint32, db *CardDB) string {
	if len(ids) == 0 {
		return ""
	}
	counts := make(map[uint32]int, len(ids))
	var order []uint32
	for _, id := range ids {
		if counts[id] == 0 {
			order = append(order, id)
		}
		counts[id]++
	}
	parts := make([]string, 0, len(order))
	for _, id := range order {
		name := fmt.Sprintf("#%d", id)
		if db != nil {
			if c := db.Cards[id]; c != nil && c.Name != "" {
				name = c.Name
			}
		}
		if counts[id] > 1 {
			parts = append(parts, fmt.Sprintf("%dx %s", counts[id], name))
		} else {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

// ParseSideSpecText parses free-text side instructions like "3x Ash Blossom, 2 Nibiru"
// against an available card pool (Main+Extra or Side) using case-insensitive substring matching.
func ParseSideSpecText(text string, pool []uint32, db *CardDB) []uint32 {
	text = strings.TrimSpace(text)
	if text == "" || len(pool) == 0 || db == nil {
		return nil
	}
	avail := make(map[uint32]int, len(pool))
	var uniquePool []uint32
	for _, id := range pool {
		if avail[id] == 0 {
			uniquePool = append(uniquePool, id)
		}
		avail[id]++
	}

	rawTokens := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	})
	var result []uint32
	for _, tok := range rawTokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		tok = strings.TrimLeft(tok, "+- ")
		qty := 1
		fields := strings.Fields(tok)
		namePart := tok
		if len(fields) >= 2 {
			first := strings.ToLower(fields[0])
			numStr := strings.Trim(first, "x×")
			if n, err := parsePositiveInt(numStr); err == nil && n > 0 && n <= 3 {
				qty = n
				namePart = strings.TrimSpace(strings.Join(fields[1:], " "))
			}
		}
		needle := strings.ToLower(strings.TrimSpace(namePart))
		if needle == "" {
			continue
		}
		var matched uint32
		for _, id := range uniquePool {
			if avail[id] <= 0 {
				continue
			}
			c := db.Cards[id]
			if c == nil {
				continue
			}
			if strings.EqualFold(c.Name, needle) {
				matched = id
				break
			}
		}
		if matched == 0 {
			for _, id := range uniquePool {
				if avail[id] <= 0 {
					continue
				}
				c := db.Cards[id]
				if c == nil {
					continue
				}
				if strings.Contains(strings.ToLower(c.Name), needle) {
					matched = id
					break
				}
			}
		}
		if matched == 0 {
			continue
		}
		take := qty
		if take > avail[matched] {
			take = avail[matched]
		}
		for i := 0; i < take; i++ {
			result = append(result, matched)
		}
		avail[matched] -= take
	}
	return result
}

func parsePositiveInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("not a digit")
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, nil
}

// ApplyMatchupSidePlan swaps cards in-place between Main/Extra and Side Deck according to
// a MatchupNote's structured SideInCards/SideOutCards (falling back to parsing SideIn/SideOut text).
func ApplyMatchupSidePlan(deck *Deck, plan MatchupNote, db *CardDB) SidePlanResult {
	var res SidePlanResult
	if deck == nil {
		res.Warnings = append(res.Warnings, "no active deck")
		return res
	}

	mainExtra := make([]uint32, 0, len(deck.Main)+len(deck.Extra))
	mainExtra = append(mainExtra, deck.Main...)
	mainExtra = append(mainExtra, deck.Extra...)

	wantOut := plan.SideOutCards
	if len(wantOut) == 0 && strings.TrimSpace(plan.SideOut) != "" {
		wantOut = ParseSideSpecText(plan.SideOut, mainExtra, db)
	}
	wantIn := plan.SideInCards
	if len(wantIn) == 0 && strings.TrimSpace(plan.SideIn) != "" {
		wantIn = ParseSideSpecText(plan.SideIn, deck.Side, db)
	}

	removeOne := func(slice []uint32, target uint32) ([]uint32, bool) {
		for i, id := range slice {
			if id == target {
				return append(slice[:i], slice[i+1:]...), true
			}
		}
		return slice, false
	}

	var movedOut []uint32
	for _, cid := range wantOut {
		if updated, ok := removeOne(deck.Main, cid); ok {
			deck.Main = updated
			movedOut = append(movedOut, cid)
			res.SwappedOut++
		} else if updated, ok := removeOne(deck.Extra, cid); ok {
			deck.Extra = updated
			movedOut = append(movedOut, cid)
			res.SwappedOut++
		} else {
			res.Warnings = append(res.Warnings, fmt.Sprintf("missing from Main/Extra: %d", cid))
		}
	}

	var movedIn []uint32
	for _, cid := range wantIn {
		if updated, ok := removeOne(deck.Side, cid); ok {
			deck.Side = updated
			movedIn = append(movedIn, cid)
			res.SwappedIn++
		} else {
			res.Warnings = append(res.Warnings, fmt.Sprintf("missing from Side: %d", cid))
		}
	}

	deck.Side = append(deck.Side, movedOut...)
	for _, cid := range movedIn {
		if db != nil {
			if c := db.Cards[cid]; c != nil && c.IsExtra() {
				deck.Extra = append(deck.Extra, cid)
				continue
			}
		}
		deck.Main = append(deck.Main, cid)
	}

	if res.SwappedIn != res.SwappedOut {
		res.Warnings = append(res.Warnings, fmt.Sprintf("uneven swap (+%d in / -%d out)", res.SwappedIn, res.SwappedOut))
	}
	return res
}
