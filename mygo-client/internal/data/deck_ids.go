package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Scripts can occasionally use temporary IDs when tournament lists and
// the Japanese database have already switched to printed passcodes. Keep the
// playable ID in the editor and use the passcode for artwork and sharing.
func (db *CardDB) loadDeckIDs(jaNames map[uint32]string) {
	db.localIDs = make(map[uint32]uint32)
	db.passcodes = make(map[uint32]uint32)
	// Once a release lands, previously saved decks can contain the old ID.
	for _, path := range []string{
		filepath.Join(db.Root, "profiles", "ygopro", "mappings.json"),
		filepath.Join(db.Root, "config", "mappings.json"),
	} {
		var data struct{ Mappings [][2]uint32 }
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &data) != nil {
			continue
		}
		for _, pair := range data.Mappings {
			old, released := pair[0], pair[1]
			if isSyntheticCardID(old) && released != 0 && !isSyntheticCardID(released) && db.Cards[old] == nil && db.Cards[released] != nil {
				db.localIDs[old] = released
			}
		}
	}
	// Cover TCG exclusives, missing/ambiguous Japanese titles and artwork
	// variants. Never replace a native ID or trust a reused temporary ID.
	for _, pair := range ygoprodeckFallbacks {
		c := db.Cards[pair.local]
		if db.Cards[pair.external] != nil || c == nil || c.NameEN != pair.name {
			continue
		}
		db.localIDs[pair.external] = pair.local
		if isSyntheticCardID(pair.local) {
			db.passcodes[pair.local] = pair.external
		}
	}
	if len(jaNames) == 0 {
		return
	}
	// Before mappings.json catches up, require an exact, one-to-one match
	// between the Japanese title in the Lua header and the language overlay.
	byName := make(map[string]uint32)
	for id, c := range db.Cards {
		if c.OT&0x100 == 0 || !isSyntheticCardID(id) || c.IsRush() || c.Type&TypeToken != 0 {
			continue
		}
		if name := prereleaseScriptName(db.Root, id); name != "" {
			addUniqueID(byName, name, id)
		}
	}
	released := make(map[string]uint32)
	for id, name := range jaNames {
		if byName[name] != 0 && id != 0 && !isSyntheticCardID(id) {
			addUniqueID(released, name, id)
		}
	}
	for name, id := range released {
		local := byName[name]
		if id != 0 && db.Cards[id] == nil && db.localIDs[id] == 0 && db.passcodes[local] == 0 {
			db.localIDs[id] = local
			db.passcodes[local] = id
		}
	}
}

func prereleaseScriptName(root string, id uint32) string {
	file := fmt.Sprintf("c%d.lua", id)
	for _, p := range []string{
		filepath.Join(root, "profiles", "ygopro", "script", file),
		filepath.Join(root, "profiles", "ygopro", "script", "pre-release", file),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		line, _, _ := strings.Cut(string(raw), "\n")
		if name, ok := strings.CutPrefix(strings.TrimPrefix(line, "\uFEFF"), "--"); ok {
			return strings.TrimSpace(name)
		}
		break
	}
	return ""
}

func addUniqueID(ids map[string]uint32, name string, id uint32) {
	if _, exists := ids[name]; exists {
		id = 0 // Ambiguous, including multiple printings of the same name.
	}
	ids[name] = id
}

// ResolveDeckIDs translates only IDs absent from the active database. Leave
// truly unknown cards in their original slots for validation and round trips.
func (db *CardDB) ResolveDeckIDs(d *Deck) {
	if db != nil {
		d.remapIDs(db.localIDs)
	}
}

func (db *CardDB) localID(id uint32) uint32 {
	if local := db.localIDs[id]; local != 0 {
		return local
	}
	return id
}

func (d *Deck) remapIDs(ids map[uint32]uint32) {
	if d == nil || len(ids) == 0 {
		return
	}
	for _, section := range [][]uint32{d.Main, d.Extra, d.Side} {
		for i, id := range section {
			if mapped := ids[id]; mapped != 0 {
				section[i] = mapped
			}
		}
	}
}
