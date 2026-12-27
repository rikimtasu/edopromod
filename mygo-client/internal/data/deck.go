package data

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Deck represents a standard YGOPro/EDOPro .ydk deck.
type Deck struct {
	Name  string
	Path  string
	Main  []uint32
	Extra []uint32
	Side  []uint32
}

// DeckDir returns the deck directory under root.
func DeckDir(root string) string {
	return filepath.Join(root, "deck")
}

// ListDecks returns all .ydk deck names (without extension) sorted alphabetically.
func ListDecks(root string) []string {
	dir := DeckDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".ydk") {
			names = append(names, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return names
}

// LoadDeck reads a .ydk file from disk.
func LoadDeck(path string) (*Deck, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	d := &Deck{
		Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Path: path,
	}
	section := "main"
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "#main"):
			section = "main"
		case strings.HasPrefix(line, "#extra"):
			section = "extra"
		case strings.HasPrefix(line, "!side"):
			section = "side"
		case strings.HasPrefix(line, "#"):
			continue
		default:
			id, err := strconv.ParseUint(line, 10, 32)
			if err != nil || id == 0 {
				continue
			}
			switch section {
			case "main":
				d.Main = append(d.Main, uint32(id))
			case "extra":
				d.Extra = append(d.Extra, uint32(id))
			case "side":
				d.Side = append(d.Side, uint32(id))
			}
		}
	}
	return d, sc.Err()
}

// SaveDeck writes a Deck back to disk in standard .ydk format.
func SaveDeck(d *Deck) error {
	return SaveDeckWithOptions(d, nil, false)
}

// SaveDeckWithOptions writes a Deck to disk, optionally including "# Card Name" comments like vanilla EDOPro.
func SaveDeckWithOptions(d *Deck, db *CardDB, addNames bool) error {
	if d == nil || d.Path == "" {
		return fmt.Errorf("deck path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(d.Path), 0o755); err != nil {
		return err
	}
	var sb strings.Builder
	writeID := func(id uint32) {
		if addNames && db != nil {
			if c := db.Cards[id]; c != nil && c.Name != "" {
				sb.WriteString("# ")
				sb.WriteString(c.Name)
				sb.WriteByte('\n')
			}
		}
		sb.WriteString(strconv.FormatUint(uint64(id), 10))
		sb.WriteByte('\n')
	}
	sb.WriteString("#created by EDOProMod MyGo\n#main\n")
	for _, id := range d.Main {
		writeID(id)
	}
	sb.WriteString("#extra\n")
	for _, id := range d.Extra {
		writeID(id)
	}
	sb.WriteString("!side\n")
	for _, id := range d.Side {
		writeID(id)
	}
	return os.WriteFile(d.Path, []byte(sb.String()), 0o644)
}

// RenameDeck renames a .ydk file on disk and returns the new path.
func RenameDeck(root, oldName, newName string) (string, error) {
	clean := SanitizeDeckName(newName)
	if clean == "" {
		return "", fmt.Errorf("invalid deck name")
	}
	oldPath := filepath.Join(DeckDir(root), oldName+".ydk")
	newPath := filepath.Join(DeckDir(root), clean+".ydk")
	if strings.EqualFold(oldPath, newPath) {
		return newPath, nil
	}
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf("a deck named %q already exists", clean)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	return newPath, nil
}

// DeleteDeck removes a .ydk deck file from disk.
func DeleteDeck(root, name string) error {
	if name == "" {
		return fmt.Errorf("no deck selected")
	}
	return os.Remove(filepath.Join(DeckDir(root), name+".ydk"))
}

// Clone returns a deep copy of the deck.
func (d *Deck) Clone() *Deck {
	if d == nil {
		return &Deck{}
	}
	cp := &Deck{
		Name:  d.Name,
		Path:  d.Path,
		Main:  append([]uint32(nil), d.Main...),
		Extra: append([]uint32(nil), d.Extra...),
		Side:  append([]uint32(nil), d.Side...),
	}
	return cp
}

// CountCopies returns how many copies of a card (respecting Alias) exist across Main, Extra, and Side.
func (d *Deck) CountCopies(db *CardDB, id uint32) int {
	canon := id
	if db != nil {
		if c, ok := db.Cards[id]; ok {
			canon = c.CanonicalID()
		}
	}
	count := 0
	check := func(list []uint32) {
		for _, x := range list {
			xc := x
			if db != nil {
				if c, ok := db.Cards[x]; ok {
					xc = c.CanonicalID()
				}
			}
			if xc == canon {
				count++
			}
		}
	}
	check(d.Main)
	check(d.Extra)
	check(d.Side)
	return count
}

// AddCard adds a card to Main/Extra (or Side when toSide=true), respecting 3-copy and deck size limits.
func (d *Deck) AddCard(db *CardDB, id uint32, toSide bool) (string, bool) {
	if d.CountCopies(db, id) >= 3 {
		return "Maximum 3 copies reached", false
	}
	if toSide {
		if len(d.Side) >= 15 {
			return "Side Deck is full (15/15)", false
		}
		d.Side = append(d.Side, id)
		return "", true
	}
	isExtra := false
	if db != nil {
		if c, ok := db.Cards[id]; ok {
			isExtra = c.IsExtra()
		}
	}
	if isExtra {
		if len(d.Extra) >= 15 {
			return "Extra Deck is full (15/15)", false
		}
		d.Extra = append(d.Extra, id)
		return "", true
	}
	if len(d.Main) >= 60 {
		return "Main Deck is full (60/60)", false
	}
	d.Main = append(d.Main, id)
	return "", true
}

// RemoveAt removes the card at index idx from section ("main", "extra", "side").
func (d *Deck) RemoveAt(section string, idx int) bool {
	switch section {
	case "main":
		if idx >= 0 && idx < len(d.Main) {
			d.Main = append(d.Main[:idx], d.Main[idx+1:]...)
			return true
		}
	case "extra":
		if idx >= 0 && idx < len(d.Extra) {
			d.Extra = append(d.Extra[:idx], d.Extra[idx+1:]...)
			return true
		}
	case "side":
		if idx >= 0 && idx < len(d.Side) {
			d.Side = append(d.Side[:idx], d.Side[idx+1:]...)
			return true
		}
	}
	return false
}

// SortDeck sorts Main, Extra, and Side in classic YGOPro order (Monsters by Level/ATK -> Spells -> Traps).
func (d *Deck) SortDeck(db *CardDB) {
	if db == nil {
		return
	}
	rank := func(id uint32) (int, int, int, string) {
		c := db.Cards[id]
		if c == nil {
			return 9, 0, 0, ""
		}
		cat := 0
		switch {
		case c.Type&TypeFusion != 0:
			cat = 1
		case c.Type&TypeSynchro != 0:
			cat = 2
		case c.Type&TypeXyz != 0:
			cat = 3
		case c.Type&TypeLink != 0:
			cat = 4
		case c.IsMonster():
			cat = 0
		case c.IsSpell():
			cat = 5
		case c.IsTrap():
			cat = 6
		default:
			cat = 7
		}
		return cat, -int(c.Level()), -int(c.ATK), c.Name
	}
	sortSlice := func(s []uint32) {
		sort.SliceStable(s, func(i, j int) bool {
			c1, l1, a1, n1 := rank(s[i])
			c2, l2, a2, n2 := rank(s[j])
			if c1 != c2 {
				return c1 < c2
			}
			if l1 != l2 {
				return l1 < l2
			}
			if a1 != a2 {
				return a1 < a2
			}
			if n1 != n2 {
				return n1 < n2
			}
			return s[i] < s[j]
		})
	}
	sortSlice(d.Main)
	sortSlice(d.Extra)
	sortSlice(d.Side)
}

// Shuffle randomly shuffles the Main Deck.
func (d *Deck) Shuffle() {
	rand.Shuffle(len(d.Main), func(i, j int) {
		d.Main[i], d.Main[j] = d.Main[j], d.Main[i]
	})
}

// Counts returns Monster / Spell / Trap breakdown of the Main Deck.
func (d *Deck) MainBreakdown(db *CardDB) (monsters, spells, traps int) {
	if db == nil {
		return
	}
	for _, id := range d.Main {
		c := db.Cards[id]
		if c == nil {
			continue
		}
		switch {
		case c.IsMonster():
			monsters++
		case c.IsSpell():
			spells++
		case c.IsTrap():
			traps++
		}
	}
	return
}

// ExtraBreakdown returns Fusion / Synchro / Xyz / Link counts of Extra Deck.
func (d *Deck) ExtraBreakdown(db *CardDB) (fusion, synchro, xyz, link int) {
	if db == nil {
		return
	}
	for _, id := range d.Extra {
		c := db.Cards[id]
		if c == nil {
			continue
		}
		switch {
		case c.Type&TypeLink != 0:
			link++
		case c.Type&TypeXyz != 0:
			xyz++
		case c.Type&TypeSynchro != 0:
			synchro++
		case c.Type&TypeFusion != 0:
			fusion++
		}
	}
	return
}

// SanitizeDeckName cleans a proposed deck name for safe filesystem saving.
func SanitizeDeckName(raw string) string {
	var sb strings.Builder
	lastSpace := true
	for _, r := range raw {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
		case ' ', '\t', '\r', '\n':
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
		default:
			sb.WriteRune(r)
			lastSpace = false
		}
	}
	return strings.Trim(sb.String(), " .")
}

// Fingerprint returns an order-independent 20-character SHA-256 content fingerprint
// over sorted Main/Extra/Side card IDs (adapted from Duel Compass deckFingerprint).
// Card order is irrelevant; card multiplicity and section membership are preserved.
func (d *Deck) Fingerprint() string {
	if d == nil {
		return ""
	}
	sortCopy := func(in []uint32) []uint32 {
		out := make([]uint32, 0, len(in))
		for _, id := range in {
			if id != 0 {
				out = append(out, id)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	payload := struct {
		Main  []uint32 `json:"main"`
		Extra []uint32 `json:"extra"`
		Side  []uint32 `json:"side"`
	}{
		Main:  sortCopy(d.Main),
		Extra: sortCopy(d.Extra),
		Side:  sortCopy(d.Side),
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:20]
}

// ReplaceCardID replaces all occurrences of fromID with toID across Main, Extra, and Side,
// returning the total number of copies replaced. Useful for swapping alternate artworks in place.
func (d *Deck) ReplaceCardID(fromID, toID uint32) int {
	if d == nil || fromID == 0 || toID == 0 || fromID == toID {
		return 0
	}
	replaced := 0
	for i, id := range d.Main {
		if id == fromID {
			d.Main[i] = toID
			replaced++
		}
	}
	for i, id := range d.Extra {
		if id == fromID {
			d.Extra[i] = toID
			replaced++
		}
	}
	for i, id := range d.Side {
		if id == fromID {
			d.Side[i] = toID
			replaced++
		}
	}
	return replaced
}
