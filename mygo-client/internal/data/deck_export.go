package data

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	DeckExportDiscord  = "discord"
	DeckExportMarkdown = "markdown"
	DeckExportText     = "text"
	DeckExportYDKE     = "ydke"
	DeckExportYDK      = "ydk"
)

type deckExportEntry struct {
	ID    uint32
	Name  string
	Count int
}

type groupedMainDeck struct {
	Monsters     []deckExportEntry
	MonsterCount int
	Spells       []deckExportEntry
	SpellCount   int
	Traps        []deckExportEntry
	TrapCount    int
}

func resolveCardName(id uint32, db *CardDB) string {
	if db != nil {
		if c := db.Cards[id]; c != nil && strings.TrimSpace(c.Name) != "" {
			return c.Name
		}
	}
	return fmt.Sprintf("Card #%d", id)
}

func aggregateDeckEntries(ids []uint32, db *CardDB) []deckExportEntry {
	counts := map[uint32]int{}
	for _, id := range ids {
		if id == 0 {
			continue
		}
		counts[id]++
	}
	out := make([]deckExportEntry, 0, len(counts))
	for id, cnt := range counts {
		out = append(out, deckExportEntry{
			ID:    id,
			Name:  resolveCardName(id, db),
			Count: cnt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func groupMainDeck(ids []uint32, db *CardDB) groupedMainDeck {
	var mIDs, sIDs, tIDs []uint32
	for _, id := range ids {
		if id == 0 {
			continue
		}
		var cardType uint32
		if db != nil {
			if c := db.Cards[id]; c != nil {
				cardType = c.Type
			}
		}
		switch {
		case cardType&TypeSpell != 0:
			sIDs = append(sIDs, id)
		case cardType&TypeTrap != 0:
			tIDs = append(tIDs, id)
		default:
			mIDs = append(mIDs, id)
		}
	}
	return groupedMainDeck{
		Monsters:     aggregateDeckEntries(mIDs, db),
		MonsterCount: len(mIDs),
		Spells:       aggregateDeckEntries(sIDs, db),
		SpellCount:   len(sIDs),
		Traps:        aggregateDeckEntries(tIDs, db),
		TrapCount:    len(tIDs),
	}
}

// ExportDeckMarkdown formats a deck as clean GitHub/Reddit/Notion Markdown with Monster/Spell/Trap grouping.
func ExportDeckMarkdown(d *Deck, db *CardDB) string {
	if d == nil {
		return ""
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = "Untitled Deck"
	}
	mainGrp := groupMainDeck(d.Main, db)
	extra := aggregateDeckEntries(d.Extra, db)
	side := aggregateDeckEntries(d.Side, db)

	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", name)
	fmt.Fprintf(&sb, "**Main Deck:** %d (%d Monsters · %d Spells · %d Traps) | **Extra Deck:** %d | **Side Deck:** %d\n\n",
		len(d.Main), mainGrp.MonsterCount, mainGrp.SpellCount, mainGrp.TrapCount, len(d.Extra), len(d.Side))

	writeGroup := func(title string, count int, entries []deckExportEntry) {
		if len(entries) == 0 {
			return
		}
		fmt.Fprintf(&sb, "### %s (%d)\n", title, count)
		for _, e := range entries {
			fmt.Fprintf(&sb, "- %dx %s\n", e.Count, e.Name)
		}
		sb.WriteByte('\n')
	}

	writeGroup("Monsters", mainGrp.MonsterCount, mainGrp.Monsters)
	writeGroup("Spells", mainGrp.SpellCount, mainGrp.Spells)
	writeGroup("Traps", mainGrp.TrapCount, mainGrp.Traps)
	writeGroup("Extra Deck", len(d.Extra), extra)
	writeGroup("Side Deck", len(d.Side), side)

	if ydke := exportSharedYDKE(d, db); ydke != "" {
		fmt.Fprintf(&sb, "**YDKE:** `%s`\n", ydke)
	}
	return strings.TrimRight(sb.String(), "\n")
}

// ExportDeckDiscord formats a deck for direct copy-paste into Discord channels.
func ExportDeckDiscord(d *Deck, db *CardDB) string {
	if d == nil {
		return ""
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = "Untitled Deck"
	}
	mainGrp := groupMainDeck(d.Main, db)
	extra := aggregateDeckEntries(d.Extra, db)
	side := aggregateDeckEntries(d.Side, db)

	var sb strings.Builder
	fmt.Fprintf(&sb, "**%s** — Main: **%d** (%dM / %dS / %dT) | Extra: **%d** | Side: **%d**\n",
		name, len(d.Main), mainGrp.MonsterCount, mainGrp.SpellCount, mainGrp.TrapCount, len(d.Extra), len(d.Side))

	writeSection := func(title string, count int, entries []deckExportEntry) {
		if len(entries) == 0 {
			return
		}
		fmt.Fprintf(&sb, "\n__**%s (%d)**__\n", title, count)
		for _, e := range entries {
			fmt.Fprintf(&sb, "%dx %s\n", e.Count, e.Name)
		}
	}

	writeSection("Monsters", mainGrp.MonsterCount, mainGrp.Monsters)
	writeSection("Spells", mainGrp.SpellCount, mainGrp.Spells)
	writeSection("Traps", mainGrp.TrapCount, mainGrp.Traps)
	writeSection("Extra Deck", len(d.Extra), extra)
	writeSection("Side Deck", len(d.Side), side)

	if ydke := exportSharedYDKE(d, db); ydke != "" {
		fmt.Fprintf(&sb, "\nYDKE: `%s`", ydke)
	}
	return strings.TrimSpace(sb.String())
}

// ExportDeckPlainText formats a grouped tournament-style plain-text decklist.
func ExportDeckPlainText(d *Deck, db *CardDB) string {
	if d == nil {
		return ""
	}
	name := strings.TrimSpace(d.Name)
	if name == "" {
		name = "Untitled Deck"
	}
	mainGrp := groupMainDeck(d.Main, db)
	extra := aggregateDeckEntries(d.Extra, db)
	side := aggregateDeckEntries(d.Side, db)

	var sb strings.Builder
	fmt.Fprintf(&sb, "%s (Main: %d | Extra: %d | Side: %d)\n", name, len(d.Main), len(d.Extra), len(d.Side))

	writeSection := func(title string, count int, entries []deckExportEntry) {
		if len(entries) == 0 {
			return
		}
		fmt.Fprintf(&sb, "\n[%s - %d]\n", title, count)
		for _, e := range entries {
			fmt.Fprintf(&sb, "%dx %s\n", e.Count, e.Name)
		}
	}

	writeSection("Monsters", mainGrp.MonsterCount, mainGrp.Monsters)
	writeSection("Spells", mainGrp.SpellCount, mainGrp.Spells)
	writeSection("Traps", mainGrp.TrapCount, mainGrp.Traps)
	writeSection("Extra Deck", len(d.Extra), extra)
	writeSection("Side Deck", len(d.Side), side)

	return strings.TrimSpace(sb.String())
}

func exportSharedYDKE(d *Deck, db *CardDB) string {
	if db != nil && len(db.passcodes) > 0 {
		d = d.Clone()
		d.remapIDs(db.passcodes)
	}
	return ExportYDKE(d)
}

// FormatDeckExport renders a deck in the requested format (discord, markdown, text, ydke, ydk).
func FormatDeckExport(d *Deck, db *CardDB, format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case DeckExportMarkdown:
		return ExportDeckMarkdown(d, db)
	case DeckExportDiscord:
		return ExportDeckDiscord(d, db)
	case DeckExportText:
		return ExportDeckPlainText(d, db)
	case DeckExportYDK:
		return ExportYDKText(d)
	default:
		return exportSharedYDKE(d, db)
	}
}

// SaveDeckExportFile writes the formatted decklist under <root>/deck/exports/ and returns the path.
func SaveDeckExportFile(root string, d *Deck, db *CardDB, format string) (string, error) {
	if d == nil {
		return "", fmt.Errorf("no active deck")
	}
	content := FormatDeckExport(d, db, format)
	if content == "" {
		return "", fmt.Errorf("deck export is empty")
	}
	base := SanitizeDeckName(d.Name)
	if base == "" {
		base = "untitled_deck"
	}
	ext := ".txt"
	switch strings.ToLower(strings.TrimSpace(format)) {
	case DeckExportMarkdown:
		ext = ".md"
	case DeckExportYDK:
		ext = ".ydk"
	}
	dir := filepath.Join(DeckDir(root), "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join(dir, base+ext)
	if err := os.WriteFile(outPath, []byte(content+"\n"), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}
