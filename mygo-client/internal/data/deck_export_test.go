package data

import (
	"os"
	"strings"
	"testing"
)

func TestEnhancedDeckExportSuite(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect},
			24224830: {ID: 24224830, Name: "Called by the Grave", Type: TypeSpell},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", Type: TypeTrap},
			65741786: {ID: 65741786, Name: "I:P Masquerena", Type: TypeMonster | TypeLink},
			94145021: {ID: 94145021, Name: "Droll & Lock Bird", Type: TypeMonster | TypeEffect},
		},
	}
	d := &Deck{
		Name:  "Test Meta",
		Main:  []uint32{14558127, 14558127, 14558127, 24224830, 24224830, 10045474},
		Extra: []uint32{65741786},
		Side:  []uint32{94145021, 94145021},
	}

	md := FormatDeckExport(d, db, DeckExportMarkdown)
	for _, want := range []string{"# Test Meta", "### Monsters (3)", "- 3x Ash Blossom & Joyous Spring", "### Spells (2)", "- 2x Called by the Grave", "### Traps (1)", "### Extra Deck (1)", "### Side Deck (2)", "ydke://"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown export missing %q:\n%s", want, md)
		}
	}

	disc := FormatDeckExport(d, db, DeckExportDiscord)
	for _, want := range []string{"**Test Meta**", "__**Monsters (3)**__", "3x Ash Blossom & Joyous Spring", "__**Spells (2)**__", "YDKE: `ydke://"} {
		if !strings.Contains(disc, want) {
			t.Fatalf("discord export missing %q:\n%s", want, disc)
		}
	}

	txt := FormatDeckExport(d, db, DeckExportText)
	for _, want := range []string{"Test Meta (Main: 6 | Extra: 1 | Side: 2)", "[Monsters - 3]", "[Spells - 2]", "[Traps - 1]", "[Extra Deck - 1]", "[Side Deck - 2]"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("plain text export missing %q:\n%s", want, txt)
		}
	}

	// Verify SaveDeckExportFile writes .md file cleanly
	root := t.TempDir()
	savedPath, err := SaveDeckExportFile(root, d, db, DeckExportMarkdown)
	if err != nil {
		t.Fatalf("SaveDeckExportFile failed: %v", err)
	}
	if !strings.HasSuffix(savedPath, ".md") {
		t.Fatalf("expected .md extension, got %s", savedPath)
	}
	raw, err := os.ReadFile(savedPath)
	if err != nil || !strings.Contains(string(raw), "# Test Meta") {
		t.Fatalf("expected saved markdown file to contain deck header, err=%v", err)
	}
}
