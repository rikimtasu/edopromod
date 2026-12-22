package data

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"
)

// Card type bitmask constants matching YGOPro/EDOPro ocgcore/card_data.h.
const (
	TypeMonster    uint32 = 0x1
	TypeSpell      uint32 = 0x2
	TypeTrap       uint32 = 0x4
	TypeNormal     uint32 = 0x10
	TypeEffect     uint32 = 0x20
	TypeFusion     uint32 = 0x40
	TypeRitual     uint32 = 0x80
	TypeSpirit     uint32 = 0x200
	TypeUnion      uint32 = 0x400
	TypeGemini     uint32 = 0x800
	TypeTuner      uint32 = 0x1000
	TypeSynchro    uint32 = 0x2000
	TypeToken      uint32 = 0x4000
	TypeQuickPlay  uint32 = 0x10000
	TypeContinuous uint32 = 0x20000
	TypeEquip      uint32 = 0x40000
	TypeField      uint32 = 0x80000
	TypeCounter    uint32 = 0x100000
	TypeFlip       uint32 = 0x200000
	TypeToon       uint32 = 0x400000
	TypeXyz        uint32 = 0x800000
	TypePendulum   uint32 = 0x1000000
	TypeSpecialSum uint32 = 0x2000000
	TypeLink       uint32 = 0x4000000
)

// Attribute constants.
const (
	AttrEarth  uint32 = 0x01
	AttrWater  uint32 = 0x02
	AttrFire   uint32 = 0x04
	AttrWind   uint32 = 0x08
	AttrLight  uint32 = 0x10
	AttrDark   uint32 = 0x20
	AttrDivine uint32 = 0x40
)

// Card holds merged datas + texts row from cards.cdb.
type Card struct {
	ID         uint32
	OT         uint32
	Alias      uint32
	Setcode    uint64
	Type       uint32
	ATK        int32
	DEF        int32
	LevelRaw   uint32
	Race       uint32
	Attribute  uint32
	Category   uint32
	Name       string
	NameEN     string
	NameJA     string
	Desc       string
	DescEN     string
	DescJA     string
	Strings    [16]string
	SearchFold string
}

func (c *Card) IsMonster() bool  { return c.Type&TypeMonster != 0 }
func (c *Card) IsSpell() bool    { return c.Type&TypeSpell != 0 }
func (c *Card) IsTrap() bool     { return c.Type&TypeTrap != 0 }
func (c *Card) IsExtra() bool    { return c.Type&(TypeFusion|TypeSynchro|TypeXyz|TypeLink) != 0 }
func (c *Card) IsPendulum() bool { return c.Type&TypePendulum != 0 }
func (c *Card) IsLink() bool     { return c.Type&TypeLink != 0 }
func (c *Card) IsXyz() bool      { return c.Type&TypeXyz != 0 }
func (c *Card) Level() uint32    { return c.LevelRaw & 0xff }
func (c *Card) LScale() uint32   { return (c.LevelRaw >> 24) & 0xff }
func (c *Card) RScale() uint32   { return (c.LevelRaw >> 16) & 0xff }

func (c *Card) CanonicalID() uint32 {
	if c.Alias != 0 && (c.Alias < c.ID+20 && c.ID < c.Alias+20) {
		return c.Alias
	}
	if c.Alias != 0 {
		return c.Alias
	}
	return c.ID
}

// PrimaryKind returns a crisp short label like "Synchro", "Link", "Quick-Play", "Counter".
func (c *Card) PrimaryKind() string {
	switch {
	case c.Type&TypeLink != 0:
		return "Link"
	case c.Type&TypeXyz != 0:
		return "Xyz"
	case c.Type&TypeSynchro != 0:
		return "Synchro"
	case c.Type&TypeFusion != 0:
		return "Fusion"
	case c.Type&TypeRitual != 0 && c.IsMonster():
		return "Ritual"
	case c.IsPendulum():
		return "Pendulum"
	case c.IsMonster():
		if c.Type&TypeTuner != 0 {
			return "Tuner"
		}
		if c.Type&TypeEffect != 0 {
			return "Effect"
		}
		return "Normal"
	case c.IsSpell():
		switch {
		case c.Type&TypeQuickPlay != 0:
			return "Quick-Play Spell"
		case c.Type&TypeContinuous != 0:
			return "Continuous Spell"
		case c.Type&TypeEquip != 0:
			return "Equip Spell"
		case c.Type&TypeField != 0:
			return "Field Spell"
		case c.Type&TypeRitual != 0:
			return "Ritual Spell"
		default:
			return "Normal Spell"
		}
	case c.IsTrap():
		switch {
		case c.Type&TypeContinuous != 0:
			return "Continuous Trap"
		case c.Type&TypeCounter != 0:
			return "Counter Trap"
		default:
			return "Normal Trap"
		}
	default:
		return "Card"
	}
}

// TypeBadges returns compact badges like ["Monster", "Pendulum", "Effect"].
func (c *Card) TypeBadges() []string {
	if c.IsSpell() {
		return []string{c.PrimaryKind()}
	}
	if c.IsTrap() {
		return []string{c.PrimaryKind()}
	}
	var out []string
	if c.Type&TypeFusion != 0 {
		out = append(out, "Fusion")
	}
	if c.Type&TypeSynchro != 0 {
		out = append(out, "Synchro")
	}
	if c.Type&TypeXyz != 0 {
		out = append(out, "Xyz")
	}
	if c.Type&TypeLink != 0 {
		out = append(out, "Link")
	}
	if c.Type&TypeRitual != 0 {
		out = append(out, "Ritual")
	}
	if c.Type&TypePendulum != 0 {
		out = append(out, "Pendulum")
	}
	if c.Type&TypeTuner != 0 {
		out = append(out, "Tuner")
	}
	if c.Type&TypeFlip != 0 {
		out = append(out, "Flip")
	}
	if c.Type&TypeSpirit != 0 {
		out = append(out, "Spirit")
	}
	if c.Type&TypeToon != 0 {
		out = append(out, "Toon")
	}
	if c.Type&TypeUnion != 0 {
		out = append(out, "Union")
	}
	if c.Type&TypeGemini != 0 {
		out = append(out, "Gemini")
	}
	if c.Type&TypeEffect != 0 {
		out = append(out, "Effect")
	} else if c.Type&TypeNormal != 0 {
		out = append(out, "Normal")
	}
	if len(out) == 0 {
		out = append(out, "Monster")
	}
	return out
}

func (c *Card) AttributeName() string {
	switch c.Attribute {
	case AttrEarth:
		return "EARTH"
	case AttrWater:
		return "WATER"
	case AttrFire:
		return "FIRE"
	case AttrWind:
		return "WIND"
	case AttrLight:
		return "LIGHT"
	case AttrDark:
		return "DARK"
	case AttrDivine:
		return "DIVINE"
	default:
		return ""
	}
}

func (c *Card) RaceName() string {
	switch c.Race {
	case 0x1:
		return "Warrior"
	case 0x2:
		return "Spellcaster"
	case 0x4:
		return "Fairy"
	case 0x8:
		return "Fiend"
	case 0x10:
		return "Zombie"
	case 0x20:
		return "Machine"
	case 0x40:
		return "Aqua"
	case 0x80:
		return "Pyro"
	case 0x100:
		return "Rock"
	case 0x200:
		return "Winged Beast"
	case 0x400:
		return "Plant"
	case 0x800:
		return "Insect"
	case 0x1000:
		return "Thunder"
	case 0x2000:
		return "Dragon"
	case 0x4000:
		return "Beast"
	case 0x8000:
		return "Beast-Warrior"
	case 0x10000:
		return "Dinosaur"
	case 0x20000:
		return "Fish"
	case 0x40000:
		return "Sea Serpent"
	case 0x80000:
		return "Reptile"
	case 0x100000:
		return "Psychic"
	case 0x200000:
		return "Divine-Beast"
	case 0x400000:
		return "Creator God"
	case 0x800000:
		return "Wyrm"
	case 0x1000000:
		return "Cyberse"
	case 0x2000000:
		return "Illusion"
	default:
		return ""
	}
}

func formatStat(v int32) string {
	if v < 0 {
		return "?"
	}
	return strconv.Itoa(int(v))
}

// StatSummary returns compact stat line like "★7  ATK 2800 / DEF 1700  Scale 8/8" or "LINK-4  ATK 3000".
func (c *Card) StatSummary() string {
	if !c.IsMonster() {
		return ""
	}
	var parts []string
	if c.IsLink() {
		parts = append(parts, fmt.Sprintf("LINK-%d", c.Level()))
		parts = append(parts, fmt.Sprintf("ATK %s", formatStat(c.ATK)))
	} else {
		prefix := "Lv"
		if c.IsXyz() {
			prefix = "Rk"
		}
		parts = append(parts, fmt.Sprintf("%s %d", prefix, c.Level()))
		parts = append(parts, fmt.Sprintf("ATK %s / DEF %s", formatStat(c.ATK), formatStat(c.DEF)))
		if c.IsPendulum() {
			parts = append(parts, fmt.Sprintf("Scale %d/%d", c.LScale(), c.RScale()))
		}
	}
	return strings.Join(parts, "  ·  ")
}

// CompactRowStats returns a compact secondary string for search list rows.
func (c *Card) CompactRowStats() string {
	if !c.IsMonster() {
		return c.PrimaryKind()
	}
	attr := c.AttributeName()
	race := c.RaceName()
	meta := strings.TrimSpace(attr + " " + race)
	if c.IsLink() {
		return fmt.Sprintf("%s  ·  LINK-%d  ·  ATK %s", meta, c.Level(), formatStat(c.ATK))
	}
	prefix := "★"
	if c.IsXyz() {
		prefix = "☆"
	}
	base := fmt.Sprintf("%s  ·  %s%d  ·  %s/%s", meta, prefix, c.Level(), formatStat(c.ATK), formatStat(c.DEF))
	if c.IsPendulum() {
		base += fmt.Sprintf("  ·  P%d", c.LScale())
	}
	return base
}

// ScopeLabel returns OCG / TCG / OCG·TCG / Prerelease tag.
func (c *Card) ScopeLabel() string {
	switch c.OT & 0x7 {
	case 1:
		return "OCG"
	case 2:
		return "TCG"
	case 3:
		return "OCG/TCG"
	case 4:
		return "Custom"
	default:
		if c.OT&0x100 != 0 {
			return "Prerelease"
		}
		return "OCG/TCG"
	}
}

// SplitDescription cleanly separates Pendulum Effect and Monster Effect without raw dashes/empty lines.
func (c *Card) SplitDescription() (pendulum string, main string) {
	desc := strings.ReplaceAll(c.Desc, "\r\n", "\n")
	desc = strings.ReplaceAll(desc, "\r", "\n")
	desc = strings.TrimSpace(desc)
	if !c.IsPendulum() {
		return "", desc
	}
	// Standard EDOPro pendulum separator: "[ Pendulum Effect ]" ... "----------------------------------------" ... "[ Monster Effect ]"
	lines := strings.Split(desc, "\n")
	var pendLines, monLines []string
	mode := 0 // 0=auto, 1=pend, 2=mon
	for _, raw := range lines {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if strings.HasPrefix(low, "[ pendulum effect") || strings.HasPrefix(low, "pendulum effect") || strings.Contains(t, "ペンデュラム効果") || strings.Contains(t, "灵摆效果") {
			mode = 1
			continue
		}
		if strings.HasPrefix(low, "[ monster effect") || strings.HasPrefix(low, "[ flavor text") || strings.HasPrefix(low, "monster effect") || strings.Contains(t, "モンスター効果") || strings.Contains(t, "怪兽效果") {
			mode = 2
			continue
		}
		if strings.Trim(t, "-─=—") == "" && len(t) >= 4 {
			if mode == 1 {
				mode = 2
			}
			continue
		}
		if mode == 1 {
			pendLines = append(pendLines, t)
		} else {
			monLines = append(monLines, t)
		}
	}
	if len(pendLines) > 0 || len(monLines) > 0 {
		return strings.Join(pendLines, "\n"), strings.Join(monLines, "\n")
	}
	return "", desc
}

// SetcodeList decodes the 4 packed 16-bit setcodes in Card.Setcode.
func (c *Card) SetcodeList() []uint16 {
	var out []uint16
	sc := c.Setcode
	for i := 0; i < 4; i++ {
		v := uint16(sc & 0xffff)
		if v != 0 {
			out = append(out, v)
		}
		sc >>= 16
	}
	return out
}

// Banlist represents a single section from *.lflist.conf.
type Banlist struct {
	Name      string
	Hash      uint32
	Whitelist bool
	Limits    map[uint32]int // cardID -> 0 (Forbidden), 1 (Limited), 2 (Semi-Limited), 3 (Unlimited/Whitelist)
}

func (b *Banlist) LimitOf(c *Card) int {
	if b == nil || c == nil {
		return 3
	}
	if v, ok := b.Limits[c.ID]; ok {
		return v
	}
	if c.Alias != 0 {
		if v, ok := b.Limits[c.Alias]; ok {
			return v
		}
	}
	if b.Whitelist {
		return 0
	}
	return 3
}

// DBProfile selects which simulator ecosystem's card databases and banlists to load.
type DBProfile string

const (
	DBProfileEDOPro DBProfile = "edopro"
	DBProfileYGOPro DBProfile = "ygopro"
)

// NormalizeDBProfile canonicalizes a DBProfile string, defaulting to DBProfileEDOPro.
func NormalizeDBProfile(p DBProfile) DBProfile {
	switch strings.ToLower(strings.TrimSpace(string(p))) {
	case "ygopro", "srvpro", "fluorohydride":
		return DBProfileYGOPro
	default:
		return DBProfileEDOPro
	}
}

// HasYGOProProfileDB reports whether profiles/ygopro contains any .cdb or lflist.conf files.
func HasYGOProProfileDB(root string) bool {
	ygoDir := filepath.Join(root, "profiles", "ygopro")
	for _, pat := range []string{
		filepath.Join(ygoDir, "*.cdb"),
		filepath.Join(ygoDir, "expansions", "*.cdb"),
		filepath.Join(ygoDir, "lflist.conf"),
		filepath.Join(ygoDir, "expansions", "lflist.conf"),
		filepath.Join(ygoDir, "lflists", "*.conf"),
	} {
		if matches, err := filepath.Glob(pat); err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}

// CardDB holds all loaded cards, archetype setnames, and banlists.
type CardDB struct {
	Root           string
	Profile        DBProfile
	Cards          map[uint32]*Card
	Sorted         []*Card
	Setnames       map[uint16]string
	AllSetnames    []string
	SystemStrs     map[int]string
	Banlists       []*Banlist
	BanlistNames   []string
	BanlistsByHash map[uint32]*Banlist
}

// ResolveDesc resolves an ocgcore / YGOPro effect or prompt description ID
// from strings.conf (!system) or cards.cdb (texts.str1..str16).
func (db *CardDB) ResolveDesc(desc uint64) string {
	if db == nil || desc == 0 {
		return ""
	}
	if desc < 10000 {
		if s := strings.TrimSpace(db.SystemStrs[int(desc)]); s != "" {
			return s
		}
		return ""
	}
	code := uint32(desc >> 4)
	strIdx := int(desc & 0xf)
	if c := db.Cards[code]; c != nil {
		if strIdx >= 0 && strIdx < 16 {
			if s := strings.TrimSpace(c.Strings[strIdx]); s != "" {
				return s
			}
		}
	}
	return ""
}

// SearchFilter controls full vanilla EDOPro deck editor card filtering.
type SearchFilter struct {
	Query       string
	Category    string // "All", "Monster", "Extra", "Spell", "Trap", "Normal", "Effect", "Fusion", "Ritual", "Synchro", "Xyz", "Pendulum", "Link", "Tuner"
	Attribute   string // "All", "DARK", "LIGHT", "FIRE", "WATER", "WIND", "EARTH", "DIVINE"
	Race        string // "All", "Dragon", "Spellcaster", ...
	Level       int    // -1=Any, >=0 exact Level/Rank/Link
	Scale       int    // -1=Any, >=0 exact Pendulum Scale
	ATKMin      int    // -1=Any
	ATKMax      int    // -1=Any
	DEFMin      int    // -1=Any
	DEFMax      int    // -1=Any
	SortBy      string // "Name", "ATK", "DEF", "Level", "ID"
	Banlist     *Banlist
	LimitOnly   int    // -1=All, 0=Forbidden, 1=Limited, 2=Semi-Limited, 3=Unlimited
	LinkMarkers uint32 // bitmask of required Link arrows (0=Any)
	EffectMask  uint32 // bitmask of required Effect Category bits (0=Any)
}

// EffectCategoryItem describes one YGOPro/EDOPro card effect category bit.
type EffectCategoryItem struct {
	Label string
	Mask  uint32
}

// AllEffectCategories returns the vanilla EDOPro Effect filter categories matching ocgcore CATEGORY_*.
func AllEffectCategories() []EffectCategoryItem {
	return []EffectCategoryItem{
		{"Destroy S/T", 0x1},
		{"Destroy Mon", 0x2},
		{"Banish", 0x4},
		{"Graveyard", 0x8},
		{"Return Hand", 0x10},
		{"Return Deck", 0x20},
		{"Destroy Hand", 0x40},
		{"Destroy Deck", 0x80},
		{"Draw", 0x100},
		{"Search", 0x200},
		{"Recovery", 0x400},
		{"Position", 0x800},
		{"Control", 0x1000},
		{"ATK/DEF", 0x2000},
		{"Piercing", 0x4000},
		{"Multi-Attack", 0x8000},
		{"Direct Attack", 0x20000},
		{"Special Summon", 0x40000},
		{"Token", 0x80000},
		{"Burn Damage", 0x400000},
		{"Heal LP", 0x800000},
		{"Negate", 0x80000000 | 0x20000000},
		{"Counter", 0x4000000},
		{"Fusion", 0x10000000},
	}
}

// AllAttributes returns the vanilla EDOPro attribute filter list.
func AllAttributes() []string {
	return []string{"All", "DARK", "LIGHT", "EARTH", "WATER", "FIRE", "WIND", "DIVINE"}
}

// AllRaces returns all 26 official Yu-Gi-Oh! monster types for filtering.
func AllRaces() []string {
	return []string{
		"All", "Warrior", "Spellcaster", "Fairy", "Fiend", "Zombie", "Machine",
		"Aqua", "Pyro", "Rock", "Winged Beast", "Plant", "Insect", "Thunder",
		"Dragon", "Beast", "Beast-Warrior", "Dinosaur", "Fish", "Sea Serpent",
		"Reptile", "Psychic", "Divine-Beast", "Creator God", "Wyrm", "Cyberse", "Illusion",
	}
}

// ListLanguages discovers available card database language packs under config/languages/.
func ListLanguages(root string) []string {
	out := []string{"English"}
	entries, err := os.ReadDir(filepath.Join(root, "config", "languages"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		code := strings.ToLower(e.Name())
		switch code {
		case "ja":
			out = append(out, "Japanese (ja)")
		default:
			out = append(out, e.Name())
		}
	}
	return out
}

// LoadCardDB loads cards.cdb, delta-bagooska overlays, Japanese names, strings.conf, and lflists.
func LoadCardDB(root string) (*CardDB, error) {
	return LoadCardDBWithLang(root, "English")
}

// LoadCardDBWithLang loads the default EDOPro card database and optionally applies a localized language overlay.
func LoadCardDBWithLang(root, lang string) (*CardDB, error) {
	return LoadCardDBWithProfile(root, lang, DBProfileEDOPro)
}

// LoadCardDBWithProfile loads either the EDOPro (delta-bagooska) or YGOPro/SrvPro (profiles/ygopro)
// card databases, strings, and banlists.
func LoadCardDBWithProfile(root, lang string, profile DBProfile) (*CardDB, error) {
	profile = NormalizeDBProfile(profile)
	db := &CardDB{
		Root:           root,
		Profile:        profile,
		Cards:          make(map[uint32]*Card, 16000),
		Setnames:       make(map[uint16]string, 800),
		SystemStrs:     make(map[int]string, 1024),
		BanlistsByHash: make(map[uint32]*Banlist, 64),
	}

	// 1. Parse strings.conf (!setname and !system)
	db.loadStrings(filepath.Join(root, "config", "strings.conf"))
	if profile == DBProfileYGOPro {
		ygoDir := filepath.Join(root, "profiles", "ygopro")
		db.loadStrings(filepath.Join(ygoDir, "strings.conf"))
		db.loadStrings(filepath.Join(ygoDir, "config", "strings.conf"))
	} else {
		if matches, err := filepath.Glob(filepath.Join(root, "repositories", "delta-bagooska", "strings.conf")); err == nil {
			for _, m := range matches {
				db.loadStrings(m)
			}
		}
	}

	// 2. Load profile-specific .cdb files (order matters: later overlays update earlier)
	var cdbFiles []string
	if profile == DBProfileYGOPro {
		ygoDir := filepath.Join(root, "profiles", "ygopro")
		seen := map[string]bool{}
		addIfNew := func(p string) {
			abs, _ := filepath.Abs(p)
			if !seen[abs] && fileExists(p) {
				seen[abs] = true
				cdbFiles = append(cdbFiles, p)
			}
		}
		addIfNew(filepath.Join(ygoDir, "cards.cdb"))
		for _, pat := range []string{
			filepath.Join(ygoDir, "*.cdb"),
			filepath.Join(ygoDir, "expansions", "*.cdb"),
		} {
			if matches, err := filepath.Glob(pat); err == nil {
				sort.Strings(matches)
				for _, m := range matches {
					addIfNew(m)
				}
			}
		}
		// Graceful fallback to base cards.cdb when profiles/ygopro has no .cdb yet.
		if len(cdbFiles) == 0 {
			addIfNew(filepath.Join(root, "expansions", "cards.cdb"))
		}
	} else {
		baseCDB := filepath.Join(root, "expansions", "cards.cdb")
		if fileExists(baseCDB) {
			cdbFiles = append(cdbFiles, baseCDB)
		}
		if delta, err := filepath.Glob(filepath.Join(root, "repositories", "delta-bagooska", "*.cdb")); err == nil {
			sort.Strings(delta)
			for _, p := range delta {
				low := strings.ToLower(filepath.Base(p))
				if strings.Contains(low, "rush") || strings.Contains(low, "skill") || strings.Contains(low, "unofficial") {
					continue
				}
				cdbFiles = append(cdbFiles, p)
			}
		}
	}
	for _, p := range cdbFiles {
		_ = db.loadCDB(p, false)
	}

	// Preserve English card names and card text before applying any language overlay,
	// so searching with English names/effect text still works when displaying Japanese (or other) cards.
	for _, c := range db.Cards {
		c.NameEN = c.Name
		c.DescEN = c.Desc
	}

	// 3. Overlay optional Japanese names & text from config/languages/ja/ for bidirectional JP/EN search (and display if selected)
	var jaFiles []string
	jaCDB := filepath.Join(root, "config", "languages", "ja", "cards.cdb")
	if fileExists(jaCDB) {
		jaFiles = append(jaFiles, jaCDB)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "config", "languages", "ja", "locales", "ja-JP", "*.cdb")); err == nil {
		sort.Strings(matches)
		jaFiles = append(jaFiles, matches...)
	}
	for _, jf := range jaFiles {
		_ = db.loadCDB(jf, true)
	}
	langLow := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(langLow, "ja") || strings.Contains(langLow, "(ja)") {
		for _, jf := range jaFiles {
			_ = db.loadCDB(jf, false)
		}
	}

	// 4. Build sorted slice & cross-language search fold strings (active display + English + Japanese name & text)
	db.Sorted = make([]*Card, 0, len(db.Cards))
	for _, c := range db.Cards {
		if c.Type&TypeToken != 0 {
			continue
		}
		if c.Name == "" {
			continue
		}
		var parts []string
		parts = append(parts, c.Name)
		if c.NameEN != "" && c.NameEN != c.Name {
			parts = append(parts, c.NameEN)
		}
		if c.NameJA != "" && c.NameJA != c.Name {
			parts = append(parts, c.NameJA)
		}
		parts = append(parts, c.Desc)
		if c.DescEN != "" && c.DescEN != c.Desc {
			parts = append(parts, c.DescEN)
		}
		if c.DescJA != "" && c.DescJA != c.Desc {
			parts = append(parts, c.DescJA)
		}
		parts = append(parts, strconv.FormatUint(uint64(c.ID), 10))
		parts = append(parts, db.ArchetypesOf(c)...)
		c.SearchFold = strings.ToLower(strings.Join(parts, " "))
		db.Sorted = append(db.Sorted, c)
	}
	sort.Slice(db.Sorted, func(i, j int) bool {
		return db.Sorted[i].Name < db.Sorted[j].Name
	})

	// 5. Sorted unique archetype names
	seenArch := make(map[string]struct{}, len(db.Setnames))
	for _, name := range db.Setnames {
		n := strings.TrimSpace(name)
		if n == "" {
			continue
		}
		if _, dup := seenArch[n]; !dup {
			seenArch[n] = struct{}{}
			db.AllSetnames = append(db.AllSetnames, n)
		}
	}
	sort.Slice(db.AllSetnames, func(i, j int) bool {
		return strings.ToLower(db.AllSetnames[i]) < strings.ToLower(db.AllSetnames[j])
	})

	// 6. Parse Banlists for the active profile
	if profile == DBProfileYGOPro {
		ygoDir := filepath.Join(root, "profiles", "ygopro")
		db.loadBanlistFile(filepath.Join(ygoDir, "expansions", "lflist.conf"))
		db.loadBanlistFile(filepath.Join(ygoDir, "lflist.conf"))
		db.loadBanlists(filepath.Join(ygoDir, "lflists"))
		if len(db.Banlists) == 0 {
			db.loadBanlistFile(filepath.Join(root, "lflist.conf"))
			db.loadBanlists(filepath.Join(root, "lflists"))
		}
	} else {
		db.loadBanlistFile(filepath.Join(root, "expansions", "lflist.conf"))
		db.loadBanlistFile(filepath.Join(root, "lflist.conf"))
		db.loadBanlists(filepath.Join(root, "repositories", "lflists"))
		db.loadBanlists(filepath.Join(root, "lflists"))
	}
	// Append "N/A (Unlimited)" option at the end with hash 0 (matching vanilla EDOPro N/A banlist)
	naList := &Banlist{Name: "N/A (Unlimited)", Hash: 0, Limits: map[uint32]int{}}
	db.Banlists = append(db.Banlists, naList)
	db.BanlistNames = append(db.BanlistNames, naList.Name)
	db.BanlistsByHash[0] = naList

	return db, nil
}

func (db *CardDB) loadCDB(path string, jaOnly bool) error {
	conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return err
	}
	defer conn.Close()

	if jaOnly {
		rows, err := conn.Query(`SELECT id, COALESCE(name, ''), COALESCE(desc, '') FROM texts`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var name, desc string
			if err := rows.Scan(&id, &name, &desc); err == nil {
				if c, ok := db.Cards[id]; ok {
					if name != "" {
						c.NameJA = name
					}
					if desc != "" {
						c.DescJA = desc
					}
				}
			}
		}
		return nil
	}

	hasStrCols := true
	rows, err := conn.Query(`
		SELECT d.id, d.ot, d.alias, d.setcode, d.type, d.atk, d.def, d.level, d.race, d.attribute, d.category,
		       COALESCE(t.name, ''), COALESCE(t.desc, ''),
		       COALESCE(t.str1, ''), COALESCE(t.str2, ''), COALESCE(t.str3, ''), COALESCE(t.str4, ''),
		       COALESCE(t.str5, ''), COALESCE(t.str6, ''), COALESCE(t.str7, ''), COALESCE(t.str8, ''),
		       COALESCE(t.str9, ''), COALESCE(t.str10, ''), COALESCE(t.str11, ''), COALESCE(t.str12, ''),
		       COALESCE(t.str13, ''), COALESCE(t.str14, ''), COALESCE(t.str15, ''), COALESCE(t.str16, '')
		FROM datas d
		LEFT JOIN texts t ON t.id = d.id
	`)
	if err != nil {
		// Fallback for minimal/custom CDB schemas whose texts table omits str1..str16.
		hasStrCols = false
		rows, err = conn.Query(`
			SELECT d.id, d.ot, d.alias, d.setcode, d.type, d.atk, d.def, d.level, d.race, d.attribute, d.category,
			       COALESCE(t.name, ''), COALESCE(t.desc, '')
			FROM datas d
			LEFT JOIN texts t ON t.id = d.id
		`)
		if err != nil {
			return err
		}
	}
	defer rows.Close()

	for rows.Next() {
		var c Card
		var setcode int64
		var scanErr error
		if hasStrCols {
			scanErr = rows.Scan(
				&c.ID, &c.OT, &c.Alias, &setcode, &c.Type, &c.ATK, &c.DEF,
				&c.LevelRaw, &c.Race, &c.Attribute, &c.Category, &c.Name, &c.Desc,
				&c.Strings[0], &c.Strings[1], &c.Strings[2], &c.Strings[3],
				&c.Strings[4], &c.Strings[5], &c.Strings[6], &c.Strings[7],
				&c.Strings[8], &c.Strings[9], &c.Strings[10], &c.Strings[11],
				&c.Strings[12], &c.Strings[13], &c.Strings[14], &c.Strings[15],
			)
		} else {
			scanErr = rows.Scan(
				&c.ID, &c.OT, &c.Alias, &setcode, &c.Type, &c.ATK, &c.DEF,
				&c.LevelRaw, &c.Race, &c.Attribute, &c.Category, &c.Name, &c.Desc,
			)
		}
		if scanErr != nil {
			continue
		}
		c.Setcode = uint64(setcode)
		if existing, ok := db.Cards[c.ID]; ok {
			if c.Name != "" {
				existing.Name = c.Name
			}
			if c.Desc != "" {
				existing.Desc = c.Desc
			}
			for i := 0; i < 16; i++ {
				if c.Strings[i] != "" {
					existing.Strings[i] = c.Strings[i]
				}
			}
			existing.OT = c.OT
			existing.Alias = c.Alias
			existing.Setcode = c.Setcode
			existing.Type = c.Type
			existing.ATK = c.ATK
			existing.DEF = c.DEF
			existing.LevelRaw = c.LevelRaw
			existing.Race = c.Race
			existing.Attribute = c.Attribute
			existing.Category = c.Category
		} else {
			cp := c
			db.Cards[c.ID] = &cp
		}
	}
	return nil
}

func (db *CardDB) loadStrings(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "!setname ") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "!setname "))
			sp := strings.IndexAny(rest, " \t")
			if sp <= 0 {
				continue
			}
			codeStr := strings.TrimSpace(rest[:sp])
			name := strings.TrimSpace(rest[sp+1:])
			// Remove optional tab-separated aliases/notes
			if tab := strings.IndexByte(name, '\t'); tab >= 0 {
				name = strings.TrimSpace(name[:tab])
			}
			code, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(codeStr), "0x"), 16, 16)
			if err == nil && name != "" {
				db.Setnames[uint16(code)] = name
			}
		} else if strings.HasPrefix(line, "!system ") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "!system "))
			sp := strings.IndexAny(rest, " \t")
			if sp <= 0 {
				continue
			}
			id, err := strconv.Atoi(strings.TrimSpace(rest[:sp]))
			if err == nil {
				db.SystemStrs[id] = strings.TrimSpace(rest[sp+1:])
			}
		}
	}
}

func (db *CardDB) loadBanlists(dir string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.lflist.conf"))
	if err != nil {
		return
	}
	// Prefer OCG first, then TCG, then others.
	sort.Slice(files, func(i, j int) bool {
		bi := strings.ToLower(filepath.Base(files[i]))
		bj := strings.ToLower(filepath.Base(files[j]))
		rank := func(s string) int {
			switch {
			case strings.HasPrefix(s, "ocg"):
				return 0
			case strings.HasPrefix(s, "0tcg") || strings.HasPrefix(s, "tcg"):
				return 1
			case strings.HasPrefix(s, "world"):
				return 2
			case strings.HasPrefix(s, "goat"):
				return 3
			default:
				return 4
			}
		}
		ri, rj := rank(bi), rank(bj)
		if ri != rj {
			return ri < rj
		}
		return bi < bj
	})

	for _, file := range files {
		db.loadBanlistFile(file)
	}
}

// loadBanlistFile parses one *.lflist.conf file and computes the exact vanilla EDOPro LFList hash
// (matching gframe/deck_manager.cpp LoadLFListSingle).
func (db *CardDB) loadBanlistFile(file string) {
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()

	if db.BanlistsByHash == nil {
		db.BanlistsByHash = make(map[uint32]*Banlist, 64)
	}

	commit := func(bl *Banlist) {
		if bl == nil || bl.Name == "" {
			return
		}
		if _, dup := db.BanlistsByHash[bl.Hash]; dup && bl.Hash != 0 {
			return
		}
		db.Banlists = append(db.Banlists, bl)
		db.BanlistNames = append(db.BanlistNames, bl.Name)
		db.BanlistsByHash[bl.Hash] = bl
	}

	sc := bufio.NewScanner(f)
	var cur *Banlist
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "!") {
			commit(cur)
			name := strings.TrimSpace(strings.TrimPrefix(line, "!"))
			if name != "" {
				cur = &Banlist{
					Name:   name,
					Hash:   0x7dfcee6a,
					Limits: make(map[uint32]int, 256),
				}
			} else {
				cur = nil
			}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "$whitelist") {
			cur.Whitelist = true
			continue
		}
		sp := strings.IndexByte(line, ' ')
		if sp <= 0 {
			continue
		}
		id64, err1 := strconv.ParseUint(strings.TrimSpace(line[:sp]), 10, 32)
		if err1 != nil || id64 == 0 {
			continue
		}
		rest := strings.TrimLeft(line[sp+1:], " \t")
		end := 0
		for end < len(rest) && ((rest[end] >= '0' && rest[end] <= '9') || (end == 0 && rest[end] == '-')) {
			end++
		}
		if end == 0 {
			continue
		}
		lim, err2 := strconv.Atoi(rest[:end])
		if err2 != nil {
			continue
		}
		code := uint32(id64)
		cur.Limits[code] = lim
		shiftL := uint(27+lim) & 31
		shiftR := uint(5-lim) & 31
		cur.Hash = cur.Hash ^ ((code << 18) | (code >> 14)) ^ ((code << shiftL) | (code >> shiftR))
	}
	commit(cur)
}

// BanlistNameByHash resolves an EDOPro room's banlist_hash to its human-readable LFList name.
// Matches vanilla gframe/server_lobby.cpp (0 -> "N/A", unknown -> "???").
func (db *CardDB) BanlistNameByHash(hash uint32) string {
	if hash == 0 {
		return "N/A"
	}
	if db != nil && db.BanlistsByHash != nil {
		if bl := db.BanlistsByHash[hash]; bl != nil && bl.Name != "" {
			if bl.Name == "N/A (Unlimited)" {
				return "N/A"
			}
			return bl.Name
		}
	}
	return "???"
}

func (db *CardDB) BanlistByName(name string) *Banlist {
	for _, b := range db.Banlists {
		if b.Name == name {
			return b
		}
	}
	if len(db.Banlists) > 0 {
		return db.Banlists[0]
	}
	return nil
}

// ArchetypesOf resolves all setcodes on a card to human-readable archetype names.
func (db *CardDB) ArchetypesOf(c *Card) []string {
	if c == nil || c.Setcode == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]struct{}, 4)
	for _, sc := range c.SetcodeList() {
		name := db.Setnames[sc]
		if name == "" {
			name = db.Setnames[sc&0x0fff]
		}
		if name != "" {
			if _, ok := seen[name]; !ok {
				seen[name] = struct{}{}
				out = append(out, name)
			}
		}
	}
	return out
}

// Filter searches the card pool instantaneously (typically <3ms across 14,800+ cards).
func (db *CardDB) Filter(f SearchFilter, maxResults int) []*Card {
	if db == nil {
		return nil
	}
	q := strings.TrimSpace(strings.ToLower(f.Query))
	var tokens []string
	if q != "" {
		tokens = strings.FieldsFunc(q, func(r rune) bool { return unicode.IsSpace(r) })
	}

	out := make([]*Card, 0, 256)
	for _, c := range db.Sorted {
		switch f.Category {
		case "Monster":
			if !c.IsMonster() || c.IsExtra() {
				continue
			}
		case "Extra":
			if !c.IsExtra() {
				continue
			}
		case "Spell":
			if !c.IsSpell() {
				continue
			}
		case "Trap":
			if !c.IsTrap() {
				continue
			}
		case "Normal":
			if !c.IsMonster() || c.Type&TypeNormal == 0 {
				continue
			}
		case "Effect":
			if !c.IsMonster() || c.Type&TypeEffect == 0 {
				continue
			}
		case "Fusion":
			if c.Type&TypeFusion == 0 {
				continue
			}
		case "Ritual":
			if c.Type&TypeRitual == 0 {
				continue
			}
		case "Synchro":
			if c.Type&TypeSynchro == 0 {
				continue
			}
		case "Xyz":
			if c.Type&TypeXyz == 0 {
				continue
			}
		case "Link":
			if c.Type&TypeLink == 0 {
				continue
			}
		case "Pendulum":
			if !c.IsPendulum() {
				continue
			}
		case "Tuner":
			if c.Type&TypeTuner == 0 {
				continue
			}
		}

		if f.Attribute != "" && f.Attribute != "All" {
			if c.AttributeName() != f.Attribute {
				continue
			}
		}

		if f.Race != "" && f.Race != "All" {
			if c.RaceName() != f.Race {
				continue
			}
		}

		if f.Level >= 0 {
			if !c.IsMonster() || int(c.Level()) != f.Level {
				continue
			}
		}

		if f.Scale >= 0 {
			if !c.IsPendulum() || int(c.LScale()) != f.Scale {
				continue
			}
		}

		if f.ATKMin >= 0 && (!c.IsMonster() || int(c.ATK) < f.ATKMin) {
			continue
		}
		if f.ATKMax >= 0 && (!c.IsMonster() || c.ATK < 0 || int(c.ATK) > f.ATKMax) {
			continue
		}
		if f.DEFMin >= 0 && (!c.IsMonster() || c.IsLink() || int(c.DEF) < f.DEFMin) {
			continue
		}
		if f.DEFMax >= 0 && (!c.IsMonster() || c.IsLink() || c.DEF < 0 || int(c.DEF) > f.DEFMax) {
			continue
		}

		if f.LimitOnly >= 0 && f.Banlist != nil {
			if f.Banlist.LimitOf(c) != f.LimitOnly {
				continue
			}
		}

		if f.LinkMarkers != 0 {
			if !c.IsLink() || (uint32(c.DEF)&f.LinkMarkers) != f.LinkMarkers {
				continue
			}
		}

		if f.EffectMask != 0 {
			if (c.Category & f.EffectMask) == 0 {
				continue
			}
		}

		if len(tokens) > 0 {
			matched := true
			for _, tok := range tokens {
				if !strings.Contains(c.SearchFold, tok) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}

		out = append(out, c)
	}

	// Sort results: prioritize exact/prefix/substring name matches across active, English, and Japanese names.
	matchRank := func(c *Card) int {
		names := [3]string{c.Name, c.NameEN, c.NameJA}
		best := 3
		for _, raw := range names {
			if raw == "" {
				continue
			}
			n := strings.ToLower(raw)
			if n == q {
				return 0
			}
			if best > 1 && strings.HasPrefix(n, q) {
				best = 1
			} else if best > 2 && strings.Contains(n, q) {
				best = 2
			}
		}
		return best
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if q != "" {
			ra, rb := matchRank(a), matchRank(b)
			if ra != rb {
				return ra < rb
			}
		}
		switch f.SortBy {
		case "ATK":
			if a.ATK != b.ATK {
				return a.ATK > b.ATK
			}
		case "DEF":
			if a.DEF != b.DEF {
				return a.DEF > b.DEF
			}
		case "Level":
			if a.Level() != b.Level() {
				return a.Level() > b.Level()
			}
		case "ID":
			return a.ID > b.ID
		}
		return a.Name < b.Name
	})

	if maxResults > 0 && len(out) > maxResults {
		out = out[:maxResults]
	}
	return out
}
