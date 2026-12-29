package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

var sidePlanIDSeq atomic.Uint64

// SideMatchupPlan defines a saved Going 1st / Going 2nd siding swap plan for a specific matchup.
type SideMatchupPlan struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	GoFirst bool     `json:"go_first"`
	SideOut []uint32 `json:"side_out"`
	SideIn  []uint32 `json:"side_in"`
	Notes   string   `json:"notes,omitempty"`
}

// SidePlanStore maps deckName -> list of matchup side plans, persisted in config/side_plans.json.
type SidePlanStore struct {
	Decks map[string][]SideMatchupPlan `json:"decks"`
}

func sidePlansPath(root string) string {
	return filepath.Join(root, "config", "side_plans.json")
}

// LoadSidePlans reads saved Side Deck matchup plans from config/side_plans.json.
func LoadSidePlans(root string) *SidePlanStore {
	st := &SidePlanStore{Decks: map[string][]SideMatchupPlan{}}
	raw, err := os.ReadFile(sidePlansPath(root))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(raw, st)
	if st.Decks == nil {
		st.Decks = map[string][]SideMatchupPlan{}
	}
	return st
}

// SaveSidePlans persists Side Deck matchup plans to config/side_plans.json.
func SaveSidePlans(root string, st *SidePlanStore) error {
	if st == nil {
		st = &SidePlanStore{Decks: map[string][]SideMatchupPlan{}}
	}
	p := sidePlansPath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, raw, 0o644)
}

func (s *SidePlanStore) PlansForDeck(deckName string) []SideMatchupPlan {
	if s == nil || deckName == "" {
		return nil
	}
	return s.Decks[deckName]
}

func (s *SidePlanStore) UpsertPlan(deckName string, plan SideMatchupPlan) {
	if s == nil || deckName == "" {
		return
	}
	if s.Decks == nil {
		s.Decks = map[string][]SideMatchupPlan{}
	}
	plan.Name = strings.TrimSpace(plan.Name)
	if plan.Name == "" {
		plan.Name = "Matchup Plan"
	}
	list := s.Decks[deckName]
	if plan.ID == "" {
		base := SanitizeDeckName(plan.Name)
		for {
			cand := fmt.Sprintf("sp_%d_%s", sidePlanIDSeq.Add(1), base)
			dup := false
			for i := range list {
				if list[i].ID == cand {
					dup = true
					break
				}
			}
			if !dup {
				plan.ID = cand
				break
			}
		}
	}
	for i := range list {
		if list[i].ID == plan.ID {
			list[i] = plan
			s.Decks[deckName] = list
			return
		}
	}
	s.Decks[deckName] = append(list, plan)
}

func (s *SidePlanStore) DeletePlan(deckName, planID string) {
	if s == nil || deckName == "" {
		return
	}
	list := s.Decks[deckName]
	out := list[:0]
	for _, p := range list {
		if p.ID != planID {
			out = append(out, p)
		}
	}
	s.Decks[deckName] = out
}

// ApplySidePlan performs a validated 1-to-1 swap of SideOut (from Main/Extra) and SideIn (from Side).
// Returns the number of cards swapped or an error if counts mismatch or a card is missing.
func ApplySidePlan(d *Deck, db *CardDB, plan SideMatchupPlan) (int, error) {
	if d == nil {
		return 0, fmt.Errorf("no active deck")
	}
	if len(plan.SideOut) == 0 || len(plan.SideIn) == 0 {
		return 0, fmt.Errorf("plan has no cards to swap")
	}
	if len(plan.SideOut) != len(plan.SideIn) {
		return 0, fmt.Errorf("side-out (%d) and side-in (%d) counts must match", len(plan.SideOut), len(plan.SideIn))
	}

	// Work on copies first so partial failures never corrupt the deck.
	mainCopy := append([]uint32(nil), d.Main...)
	extraCopy := append([]uint32(nil), d.Extra...)
	sideCopy := append([]uint32(nil), d.Side...)

	removeOne := func(slice *[]uint32, code uint32) bool {
		arr := *slice
		for i, c := range arr {
			if c == code {
				*slice = append(arr[:i], arr[i+1:]...)
				return true
			}
		}
		return false
	}

	for _, outCode := range plan.SideOut {
		if !removeOne(&mainCopy, outCode) && !removeOne(&extraCopy, outCode) {
			return 0, fmt.Errorf("card %d not found in Main/Extra deck", outCode)
		}
	}
	for _, inCode := range plan.SideIn {
		if !removeOne(&sideCopy, inCode) {
			return 0, fmt.Errorf("card %d not found in Side deck", inCode)
		}
	}

	// Place SideOut into Side, and SideIn into Main or Extra depending on card type.
	sideCopy = append(sideCopy, plan.SideOut...)
	for _, inCode := range plan.SideIn {
		isExtra := false
		if db != nil {
			if c := db.Cards[inCode]; c != nil && c.IsExtra() {
				isExtra = true
			}
		}
		if isExtra {
			extraCopy = append(extraCopy, inCode)
		} else {
			mainCopy = append(mainCopy, inCode)
		}
	}

	d.Main = mainCopy
	d.Extra = extraCopy
	d.Side = sideCopy
	return len(plan.SideIn), nil
}
