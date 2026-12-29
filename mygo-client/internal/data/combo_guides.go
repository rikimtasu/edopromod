package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ComboGuideStep mirrors a replay roadmap step for persistent deck-attached combo guides.
type ComboGuideStep struct {
	Turn      int    `json:"turn"`
	Player    int    `json:"player"`
	Phase     string `json:"phase"`
	Kind      string `json:"kind"` // "summon", "spsummon", "activate", "damage"
	CardCode  uint32 `json:"card_code"`
	CardName  string `json:"card_name"`
	ChainLink int    `json:"chain_link,omitempty"`
	Amount    int    `json:"amount,omitempty"`
}

// DeckComboGuide stores a recorded combo line attached to a deck (e.g., from Pass-Only Wall or Hand Test).
type DeckComboGuide struct {
	ID           string           `json:"id"`
	DeckName     string           `json:"deck_name"`
	Title        string           `json:"title"`
	StartingHand []uint32         `json:"starting_hand,omitempty"`
	Endboard     []uint32         `json:"endboard,omitempty"`
	Steps        []ComboGuideStep `json:"steps"`
	CreatedAt    string           `json:"created_at"`
}

// ComboGuideStore persists per-deck combo guides in config/combo_guides.json.
type ComboGuideStore struct {
	Decks map[string][]DeckComboGuide `json:"decks"`
}

func comboGuidesPath(root string) string {
	return filepath.Join(root, "config", "combo_guides.json")
}

// LoadComboGuides loads saved combo guides from config/combo_guides.json.
func LoadComboGuides(root string) *ComboGuideStore {
	st := &ComboGuideStore{Decks: map[string][]DeckComboGuide{}}
	raw, err := os.ReadFile(comboGuidesPath(root))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(raw, st)
	if st.Decks == nil {
		st.Decks = map[string][]DeckComboGuide{}
	}
	return st
}

// SaveComboGuides persists saved combo guides to config/combo_guides.json.
func SaveComboGuides(root string, st *ComboGuideStore) error {
	if st == nil {
		st = &ComboGuideStore{Decks: map[string][]DeckComboGuide{}}
	}
	p := comboGuidesPath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, raw, 0o644)
}

func (s *ComboGuideStore) GuidesForDeck(deckName string) []DeckComboGuide {
	if s == nil || deckName == "" {
		return nil
	}
	return s.Decks[deckName]
}

func (s *ComboGuideStore) AddGuide(guide DeckComboGuide) DeckComboGuide {
	if s == nil {
		return guide
	}
	if s.Decks == nil {
		s.Decks = map[string][]DeckComboGuide{}
	}
	guide.DeckName = strings.TrimSpace(guide.DeckName)
	if guide.DeckName == "" {
		guide.DeckName = "General"
	}
	guide.Title = strings.TrimSpace(guide.Title)
	if guide.Title == "" {
		guide.Title = "Combo Line " + time.Now().Format("01-02 15:04")
	}
	if guide.ID == "" {
		guide.ID = fmt.Sprintf("cg_%d", time.Now().UnixNano())
	}
	if guide.CreatedAt == "" {
		guide.CreatedAt = time.Now().Format("2006-01-02 15:04")
	}
	s.Decks[guide.DeckName] = append([]DeckComboGuide{guide}, s.Decks[guide.DeckName]...)
	return guide
}

func (s *ComboGuideStore) DeleteGuide(deckName, id string) {
	if s == nil || deckName == "" {
		return
	}
	list := s.Decks[deckName]
	out := list[:0]
	for _, g := range list {
		if g.ID != id {
			out = append(out, g)
		}
	}
	s.Decks[deckName] = out
}
