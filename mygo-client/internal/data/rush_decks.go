package data

import (
	"os"
	"path/filepath"
	"strings"
)

// RushStarterDeck describes a curated, ready-to-play 40-card Rush Duel starter deck
// using verified ProjectIgnis/BabelCDB cards-rush.cdb passcodes (1 Legend Monster,
// 1 Legend Spell, and 1 Legend Trap each).
type RushStarterDeck struct {
	Name string
	Main []uint32
}

func repeatIDs(pairs [][2]uint32) []uint32 {
	out := make([]uint32, 0, 40)
	for _, p := range pairs {
		for i := uint32(0); i < p[1]; i++ {
			out = append(out, p[0])
		}
	}
	return out
}

// RushStarterDecks returns the curated built-in Rush Duel starter decks.
func RushStarterDecks() []RushStarterDeck {
	return []RushStarterDeck{
		{
			Name: "[Rush Starter] Sevens Road Spellcasters",
			Main: repeatIDs([][2]uint32{
				{160301001, 3}, // Sevens Road Magician
				{160401001, 3}, // Sevens Road Witch
				{160408001, 2}, // Sevens Road Warlock
				{160002016, 3}, // Sevens Road Mage
				{160006014, 2}, // Sevens Road Wiz
				{160002000, 1}, // Dark Magician (Rush) [LEGEND]
				{160301005, 3}, // Dark Sorcerer
				{160003001, 3}, // Light Sorcerer
				{160301006, 3}, // Mystic Dealer
				{160301008, 3}, // Spell Archer
				{160001018, 3}, // Whispering Fairy
				{160003014, 2}, // Sparkhearts Girl
				{160301010, 2}, // Straynge Cat
				{160204049, 1}, // Graceful Charity (Rush) [LEGEND]
				{160001038, 2}, // Recovery Force
				{160301012, 2}, // Magical Stream
				{160001041, 1}, // Hammer Crush
				{160014065, 1}, // Negate Attack (Rush) [LEGEND]
			}),
		},
		{
			Name: "[Rush Starter] Dragias Dragons",
			Main: repeatIDs([][2]uint32{
				{160302001, 3}, // Multistrike Dragon Dragias
				{160001026, 2}, // Dragonic Slayer
				{160002022, 2}, // Piercing Dragon Bunker Strike
				{160001000, 1}, // Blue-Eyes White Dragon (Rush) [LEGEND]
				{160302003, 3}, // Fire Guardian
				{160302002, 2}, // Gravity Press Dragon
				{160003022, 2}, // Clear Ice Dragon
				{160302005, 3}, // Dragorite
				{160302006, 3}, // Twin Edge Dragon
				{160302007, 3}, // Dragon's Sage
				{160302008, 3}, // Dragon Bat
				{160302009, 3}, // Phoenix Dragon
				{160302010, 2}, // Draco the Tiny
				{160417004, 1}, // Monster Reborn (Rush) [LEGEND]
				{160302011, 2}, // Dragonic Pressure
				{160001041, 2}, // Hammer Crush
				{160302013, 2}, // Dragon Encounter
				{160202019, 1}, // Trap Hole (Rush) [LEGEND]
			}),
		},
		{
			Name: "[Rush Starter] Maximum Overlord",
			Main: repeatIDs([][2]uint32{
				{160202010, 3}, // Yggdrago the Sky Emperor [L]
				{160202011, 3}, // Yggdrago the Sky Emperor
				{160202012, 3}, // Yggdrago the Sky Emperor [R]
				{160004021, 3}, // Wyrm Excavator the Heavy Cavalry Draco [L]
				{160004022, 3}, // Wyrm Excavator the Heavy Cavalry Draco
				{160004023, 3}, // Wyrm Excavator the Heavy Cavalry Draco [R]
				{160008001, 3}, // Dark Femtron
				{160202014, 3}, // Femtron
				{160202015, 3}, // Attron
				{160202016, 3}, // Zeptron
				{160301006, 3}, // Mystic Dealer
				{160006053, 2}, // Talismanic Seal Array
				{160001041, 2}, // Hammer Crush
				{160204049, 1}, // Graceful Charity (Rush) [LEGEND]
				{160436005, 1}, // Widespread Ruin (Rush) [LEGEND]
				{160001000, 1}, // Blue-Eyes White Dragon (Rush) [LEGEND]
			}),
		},
	}
}

// DefaultRushBotDeck returns a curated Rush starter Deck to oppose playerDeckName in Solo Rush.
func DefaultRushBotDeck(playerDeckName string) *Deck {
	starters := RushStarterDecks()
	low := strings.ToLower(strings.TrimSpace(playerDeckName))
	pick := starters[1] // Dragias Dragons default rival
	if strings.Contains(low, "dragias") || strings.Contains(low, "dragon") {
		pick = starters[2] // Maximum Overlord
	} else if strings.Contains(low, "maximum") || strings.Contains(low, "yggdrago") {
		pick = starters[0] // Sevens Road Spellcasters
	}
	return &Deck{
		Name: pick.Name,
		Main: append([]uint32(nil), pick.Main...),
	}
}

// EnsureRushStarterDecks writes any missing curated Rush Duel starter .ydk files into <root>/deck/.
// Existing decks with the same filename are left untouched. Returns how many new files were written.
func EnsureRushStarterDecks(root string) (int, error) {
	if strings.TrimSpace(root) == "" {
		return 0, nil
	}
	dir := DeckDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	written := 0
	for _, sd := range RushStarterDecks() {
		dest := filepath.Join(dir, sd.Name+".ydk")
		if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
			continue
		}
		d := &Deck{
			Name: sd.Name,
			Path: dest,
			Main: append([]uint32(nil), sd.Main...),
		}
		if err := SaveDeck(d); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}
