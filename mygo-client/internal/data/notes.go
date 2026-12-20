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
	ID       string `json:"id"`
	Opponent string `json:"opponent"`
	Going1st string `json:"going_1st"`
	Going2nd string `json:"going_2nd"`
	SideIn   string `json:"side_in"`
	SideOut  string `json:"side_out"`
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
	return os.WriteFile(path, raw, 0o644)
}
