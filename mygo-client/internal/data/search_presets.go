package data

// SearchPreset defines a 1-click card pool filter preset for the Deck Editor.
type SearchPreset struct {
	ID         string
	I18nKey    string
	Category   string // "All", "Monster", "Extra", "Spell", "Trap"
	Subtype    string // "All Type", "Link", "Xyz", "Tuner", "Effect", ...
	Level      string // "", "2", "4", ...
	Query      string
	EffectMask uint32
}

// BuiltInSearchPresets returns curated 1-click Yu-Gi-Oh! deckbuilding filter presets.
func BuiltInSearchPresets() []SearchPreset {
	return []SearchPreset{
		{
			ID:       "link2",
			I18nKey:  "preset.link2",
			Category: "Extra",
			Subtype:  "Link",
			Level:    "2",
		},
		{
			ID:       "rank4",
			I18nKey:  "preset.rank4",
			Category: "Extra",
			Subtype:  "Xyz",
			Level:    "4",
		},
		{
			ID:       "tuners",
			I18nKey:  "preset.tuners",
			Category: "Monster",
			Subtype:  "Tuner",
		},
		{
			ID:         "searchers",
			I18nKey:    "preset.searchers",
			Category:   "All",
			Subtype:    "All Type",
			EffectMask: 0x200, // CATEGORY_SEARCH
		},
		{
			ID:         "negates",
			I18nKey:    "preset.negates",
			Category:   "All",
			Subtype:    "All Type",
			EffectMask: 0x80000000 | 0x20000000, // CATEGORY_NEGATE | CATEGORY_DISABLE
		},
		{
			ID:         "removal",
			I18nKey:    "preset.removal",
			Category:   "All",
			Subtype:    "All Type",
			EffectMask: 0x2, // CATEGORY_DESTROY (Monster)
		},
		{
			ID:         "draw",
			I18nKey:    "preset.draw",
			Category:   "All",
			Subtype:    "All Type",
			EffectMask: 0x100, // CATEGORY_DRAW
		},
		{
			ID:       "quick_fx",
			I18nKey:  "preset.quick_fx",
			Category: "Monster",
			Subtype:  "Effect",
			Query:    "Quick Effect",
		},
	}
}

// FindSearchPreset returns the preset with the given ID, if any.
func FindSearchPreset(id string) (SearchPreset, bool) {
	for _, p := range BuiltInSearchPresets() {
		if p.ID == id {
			return p, true
		}
	}
	return SearchPreset{}, false
}
