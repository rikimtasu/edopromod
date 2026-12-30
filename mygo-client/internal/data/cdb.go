package data

import (
	"bufio"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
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
	TypeMaximum    uint32 = 0x8000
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

	// Scope / OT flags (EDOPro / BabelCDB)
	ScopeRush   uint32 = 0x200
	ScopeLegend uint32 = 0x400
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

type cardDNACache struct {
	vec      [dnaDimCount]float64
	lockAttr uint32
	lockRace uint32
}

// Card holds merged datas + texts row from cards.cdb.
type Card struct {
	ID              uint32
	OT              uint32
	Alias           uint32
	Setcode         uint64
	Type            uint32
	ATK             int32
	DEF             int32
	LevelRaw        uint32
	Race            uint32
	Attribute       uint32
	Category        uint32
	Name            string
	NameEN          string
	NameJA          string
	NameZH          string
	NameCNNw        string
	NameCNOfficial  string
	NameCNMD        string
	CNAliases       []string
	ENAliases       []string
	Desc            string
	DescEN          string
	DescJA          string
	DescZH          string
	Strings         []string // compact slice trimmed to last non-empty str1..str16 (nil if none)
	SearchFold      string
	foldedNames     []string
	foldedAliases   []string
	nameWords       []string
	searchMetaInit  bool
	dna              *cardDNACache
	defaultRoleState uint32
}

// IsJapaneseLang reports whether a card language selector value refers to Japanese.
func IsJapaneseLang(lang string) bool {
	low := strings.ToLower(strings.TrimSpace(lang))
	return strings.HasPrefix(low, "ja") || strings.Contains(low, "(ja)") || strings.Contains(low, "japanese")
}

// IsChineseLang reports whether a card language selector value refers to Chinese (zh-CN / zh-TW / zh).
func IsChineseLang(lang string) bool {
	low := strings.ToLower(strings.TrimSpace(lang))
	return strings.HasPrefix(low, "zh") || strings.Contains(low, "(zh") || strings.Contains(low, "chinese") || strings.Contains(low, "中文")
}

// DisplayName returns the best localized card name for the selected card language.
func (c *Card) DisplayName(lang string) string {
	if c == nil {
		return ""
	}
	if IsJapaneseLang(lang) && c.NameJA != "" {
		return c.NameJA
	}
	if IsChineseLang(lang) {
		if c.NameZH != "" {
			return c.NameZH
		}
		if c.NameCNNw != "" {
			return c.NameCNNw
		}
	}
	if c.Name != "" {
		return c.Name
	}
	if c.NameEN != "" {
		return c.NameEN
	}
	if c.NameJA != "" {
		return c.NameJA
	}
	return c.NameZH
}

// DisplayDesc returns the best localized card effect/flavor text for the selected card language.
func (c *Card) DisplayDesc(lang string) string {
	if c == nil {
		return ""
	}
	if IsJapaneseLang(lang) && c.DescJA != "" {
		return c.DescJA
	}
	if IsChineseLang(lang) && c.DescZH != "" {
		return c.DescZH
	}
	if c.Desc != "" {
		return c.Desc
	}
	if c.DescEN != "" {
		return c.DescEN
	}
	if c.DescJA != "" {
		return c.DescJA
	}
	return c.DescZH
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
	if c.Type&TypeMaximum != 0 {
		out = append(out, "Maximum")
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

// IsRush reports whether the card belongs to Rush Duel (OT bit 0x200 or 160xxxxxx passcode).
func (c *Card) IsRush() bool {
	return c != nil && (c.OT&ScopeRush != 0 || (c.ID >= 160_000_000 && c.ID < 170_000_000))
}

// IsLegend reports whether the card is a Rush Duel Legend card (OT bit 0x400).
func (c *Card) IsLegend() bool {
	return c != nil && c.OT&ScopeLegend != 0
}

// IsMaximum reports whether the card is a Rush Duel Maximum Monster piece (Type bit 0x8000).
func (c *Card) IsMaximum() bool {
	return c != nil && c.Type&TypeMaximum != 0
}

// MaximumPart returns "L" (left), "R" (right), "C" (center) for a Rush Duel Maximum Monster, or "".
func (c *Card) MaximumPart() string {
	if !c.IsMaximum() {
		return ""
	}
	name := strings.TrimSpace(c.NameEN)
	if name == "" {
		name = strings.TrimSpace(c.Name)
	}
	switch {
	case strings.HasSuffix(name, "[L]") || strings.HasSuffix(name, "［L］"):
		return "L"
	case strings.HasSuffix(name, "[R]") || strings.HasSuffix(name, "［R］"):
		return "R"
	default:
		return "C"
	}
}

// MaximumFamily returns the canonical trio name shared by [L], Center, and [R] pieces of a Maximum Monster.
func (c *Card) MaximumFamily() string {
	if !c.IsMaximum() {
		return ""
	}
	name := strings.TrimSpace(c.NameEN)
	if name == "" {
		name = strings.TrimSpace(c.Name)
	}
	for _, suf := range []string{" [L]", " [R]", "[L]", "[R]", "［L］", "［R］"} {
		if strings.HasSuffix(name, suf) {
			return strings.TrimSpace(strings.TrimSuffix(name, suf))
		}
	}
	return name
}

// ScopeLabel returns OCG / TCG / OCG·TCG / Rush / Prerelease tag.
func (c *Card) ScopeLabel() string {
	if c.IsRush() {
		return "Rush"
	}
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

// Keep the January list available offline and outside auto-synced repositories.
//
// Fluorohydride/ygopro@56eb95597c, lflist.conf, section !2027.1.
//
//go:embed ocg-202701.lflist.conf
var ocgJanuary2027 string

const January2027OCG = "2027.01 OCG"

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

// HasYGOProProfileDB reports whether profiles/ygopro or the bundled mycard/ygopro-database
// provides YGOPro .cdb or lflist.conf files.
func HasYGOProProfileDB(root string) bool {
	ygoDir := filepath.Join(root, "profiles", "ygopro")
	for _, pat := range []string{
		filepath.Join(ygoDir, "*.cdb"),
		filepath.Join(ygoDir, "expansions", "*.cdb"),
		filepath.Join(ygoDir, "lflist.conf"),
		filepath.Join(ygoDir, "expansions", "lflist.conf"),
		filepath.Join(ygoDir, "lflists", "*.conf"),
		filepath.Join(root, "config", "languages", "ja", "locales", "en-US", "cards.cdb"),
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

	searchMu       sync.Mutex
	searchFoldLen  int
	trigramOff     map[uint32]uint64   // 3-byte SearchFold trigram -> (offset<<32 | length) into trigramData
	trigramData    []uint16            // compact flat pointer-free uint16 CSR postings arena (half RAM of uint32)
	nameWordIndex  map[string][]uint16 // unique lowercase name word -> sorted indices into Sorted
	nameWordsByLen map[int][]string    // word length -> deduplicated words across all cards
	setcodeCards   map[uint16][]*Card  // setcode -> cards in Sorted having that setcode
	indexBuiltLen  int
	altArtIndex    map[uint32][]*Card // canonical ID -> [base, alt1, alt2, ...]
	altArtBuiltLen int
	exactNameIndex map[string]*Card   // lowercase Name/NameEN/NameJA -> first Card in Sorted
	exactNameLen   int
	archCountCache map[string]int     // lowercase archetype name -> card count in Sorted
	archCountLen   int

	localIDs        map[uint32]uint32 // missing deck ID -> playable local ID
	passcodes       map[uint32]uint32 // temporary local ID -> printed passcode
	artFallbackMu   sync.Mutex
	releasedByName  map[string]uint32 // lowercase card name -> lowest released passcode (<100000000)
	releasedBuiltOn int
}

// ArtFallbackID returns a canonical card passcode to use for card art when id itself
// has no artwork on public CDNs (e.g. ProjectIgnis synthetic alt-art IDs or superseded
// prerelease-*.cdb beta IDs). Returns 0 when no safe fallback exists.
func (db *CardDB) ArtFallbackID(id uint32) uint32 {
	if db == nil || id == 0 {
		return 0
	}
	if passcode := db.passcodes[id]; passcode != 0 {
		return passcode
	}
	c := db.Cards[id]
	if c == nil {
		return 0
	}
	const betaIDThreshold uint32 = 100000000

	// 1. Canonical alias fallback for alternate arts and pre-release-to-released alias pairs.
	//    Avoids falling back on unrelated name-condition cards (e.g. Harpie Lady 1 -> Harpie Lady)
	//    by requiring either a small alt-art offset (<=20), beta ID (>=1e8), or identical card name.
	if c.Alias != 0 && c.Alias != id {
		var diff uint32
		if id > c.Alias {
			diff = id - c.Alias
		} else {
			diff = c.Alias - id
		}
		sameName := false
		if base := db.Cards[c.Alias]; base != nil {
			sameName = strings.TrimSpace(c.Name) != "" && strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(base.Name))
		}
		if diff <= 20 || id >= betaIDThreshold || sameName {
			// If alias itself is a superseded beta ID that has a released match, resolve one hop further.
			if c.Alias >= betaIDThreshold {
				if rel := db.findReleasedIDByName(c); rel != 0 && rel != id {
					return rel
				}
			}
			return c.Alias
		}
	}

	// 2. Superseded pre-release beta IDs (>= 100000000) whose card already has a released passcode.
	if id >= betaIDThreshold {
		if rel := db.findReleasedIDByName(c); rel != 0 && rel != id {
			return rel
		}
	}
	return 0
}

func (db *CardDB) findReleasedIDByName(c *Card) uint32 {
	if db == nil || c == nil {
		return 0
	}
	const betaIDThreshold uint32 = 100000000
	db.artFallbackMu.Lock()
	if db.releasedByName == nil || db.releasedBuiltOn != len(db.Cards) {
		idx := make(map[string]uint32, len(db.Cards))
		for cid, card := range db.Cards {
			if card == nil || cid == 0 || cid >= betaIDThreshold || card.Type&TypeToken != 0 {
				continue
			}
			for _, rawName := range []string{card.Name, card.NameEN} {
				key := strings.ToLower(strings.TrimSpace(rawName))
				if key == "" {
					continue
				}
				prev, exists := idx[key]
				if !exists {
					idx[key] = cid
					continue
				}
				prevCard := db.Cards[prev]
				// Prefer non-aliased canonical passcode, then smaller ID for stability.
				prevAliased := prevCard != nil && prevCard.Alias != 0
				curAliased := card.Alias != 0
				if (prevAliased && !curAliased) || (prevAliased == curAliased && cid < prev) {
					idx[key] = cid
				}
			}
		}
		db.releasedByName = idx
		db.releasedBuiltOn = len(db.Cards)
	}
	idx := db.releasedByName
	db.artFallbackMu.Unlock()

	for _, rawName := range []string{c.Name, c.NameEN} {
		key := strings.ToLower(strings.TrimSpace(rawName))
		if key == "" {
			continue
		}
		if rel := idx[key]; rel != 0 {
			return rel
		}
	}
	return 0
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
		if strIdx >= 0 && strIdx < len(c.Strings) {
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
	IncludeRush bool   // true to include Rush Duel cards in non-"Rush" category searches
	CNStandard  string // "all" (default), "nw", "official", "md"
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
		case "zh-cn", "zh":
			out = append(out, "Chinese (zh-CN)")
		case "zh-tw":
			out = append(out, "Chinese Traditional (zh-TW)")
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
		if !IsJapaneseLang(lang) && !IsChineseLang(lang) {
			// Restore English YGOPro !system and !setname strings when profiles/ygopro/strings.conf
			// comes from the upstream Chinese ygopro-room repo; prefer ETag-synced profiles/ygopro/config/strings.conf last.
			db.loadStrings(filepath.Join(root, "config", "languages", "ja", "locales", "en-US", "strings.conf"))
			db.loadStrings(filepath.Join(ygoDir, "config", "strings.conf"))
		} else {
			db.loadStrings(filepath.Join(ygoDir, "config", "strings.conf"))
		}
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
		// Prefer the bundled mycard/ygopro-database English CDB when profiles/ygopro has no .cdb yet
		// so Fluorohydride scripts get matching YGOPro setcodes (e.g. Yummy 0x1ca) and str1..str16 tables.
		if len(cdbFiles) == 0 {
			addIfNew(filepath.Join(root, "config", "languages", "ja", "locales", "en-US", "cards.cdb"))
		}
		// Graceful fallback to base cards.cdb only when no YGOPro CDB is installed anywhere.
		if len(cdbFiles) == 0 {
			addIfNew(filepath.Join(root, "expansions", "cards.cdb"))
		}
	} else {
		baseCDB := filepath.Join(root, "expansions", "cards.cdb")
		if fileExists(baseCDB) {
			cdbFiles = append(cdbFiles, baseCDB)
		}
		rushCDB := filepath.Join(root, "expansions", "cards-rush.cdb")
		if fileExists(rushCDB) {
			cdbFiles = append(cdbFiles, rushCDB)
		}
		if delta, err := filepath.Glob(filepath.Join(root, "repositories", "delta-bagooska", "*.cdb")); err == nil {
			sort.Strings(delta)
			for _, p := range delta {
				low := strings.ToLower(filepath.Base(p))
				if strings.Contains(low, "skill") || strings.Contains(low, "unofficial") {
					continue
				}
				cdbFiles = append(cdbFiles, p)
			}
		}
	}
	// 3. Prepare optional Japanese and Chinese language overlay files and read them
	// in parallel with the primary .cdb files to cut cold CardDB startup latency nearly in half.
	wantJA := IsJapaneseLang(lang)
	wantZH := IsChineseLang(lang)
	var jaFiles []string
	jaCDB := filepath.Join(root, "config", "languages", "ja", "cards.cdb")
	if fileExists(jaCDB) {
		jaFiles = append(jaFiles, jaCDB)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "config", "languages", "ja", "locales", "ja-JP", "*.cdb")); err == nil {
		sort.Strings(matches)
		jaFiles = append(jaFiles, matches...)
	}

	var zhFiles []string
	for _, cand := range []string{
		filepath.Join(root, "config", "languages", "zh-CN", "cards.cdb"),
		filepath.Join(root, "config", "languages", "zh", "cards.cdb"),
	} {
		if fileExists(cand) {
			zhFiles = append(zhFiles, cand)
		}
	}
	if matches, err := filepath.Glob(filepath.Join(root, "config", "languages", "zh-CN", "locales", "zh-CN", "*.cdb")); err == nil {
		sort.Strings(matches)
		zhFiles = append(zhFiles, matches...)
	}

	var (
		jaNames, jaDescs map[uint32]string
		zhNames, zhDescs map[uint32]string
		overlayWG        sync.WaitGroup
	)
	if len(jaFiles) > 0 {
		overlayWG.Add(1)
		go func() {
			defer overlayWG.Done()
			jaNames, jaDescs = readCDBOverlayFiles(jaFiles, wantJA)
		}()
	}
	if len(zhFiles) > 0 {
		overlayWG.Add(1)
		go func() {
			defer overlayWG.Done()
			zhNames, zhDescs = readCDBOverlayFiles(zhFiles, wantZH)
		}()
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

	overlayWG.Wait()
	if profile == DBProfileEDOPro {
		db.loadDeckIDs(jaNames)
	}
	// The printed passcode may also be the only key in the language files.
	for local, passcode := range db.passcodes {
		c := db.Cards[local]
		c.NameJA, c.DescJA = jaNames[passcode], jaDescs[passcode]
		c.NameZH, c.DescZH = zhNames[passcode], zhDescs[passcode]
		if wantJA || wantZH {
			c.Name, c.Desc = c.DisplayName(lang), c.DisplayDesc(lang)
		}
	}
	for id, name := range jaNames {
		if c, ok := db.Cards[id]; ok {
			c.NameJA = name
		}
	}
	for id, desc := range jaDescs {
		if c, ok := db.Cards[id]; ok {
			c.DescJA = desc
		}
	}
	for id, name := range zhNames {
		if c, ok := db.Cards[id]; ok {
			c.NameZH = name
		}
	}
	for id, desc := range zhDescs {
		if c, ok := db.Cards[id]; ok {
			c.DescZH = desc
		}
	}

	if wantJA {
		db.loadStrings(filepath.Join(root, "config", "languages", "ja", "strings.conf"))
		for _, jf := range jaFiles {
			_ = db.loadCDBTextOverlay(jf)
		}
	} else if wantZH {
		db.loadStrings(filepath.Join(root, "config", "languages", "zh-CN", "strings.conf"))
		for _, zf := range zhFiles {
			_ = db.loadCDBTextOverlay(zf)
		}
	}

	// 3b. Enrich with Tri-Standard Chinese names (NW / Official CN / MD) & English shorthand aliases
	db.loadTriStandardCNNames(root)
	db.loadEnglishAliases()

	// 4. Build sorted slice (defer SearchFold string concatenation and BuildSearchIndex()
	// until first text search so startup & duel-only sessions stay ultra-lean in RAM).
	db.Sorted = make([]*Card, 0, len(db.Cards))
	for _, c := range db.Cards {
		if c.Type&TypeToken != 0 {
			continue
		}
		if c.Name == "" {
			continue
		}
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
	// Preserve the installed profile's list order and use the bundled section offline.
	if db.FindBanlist(January2027OCG) == nil {
		db.parseBanlists(bufio.NewScanner(strings.NewReader(ocgJanuary2027)))
	}
	naList := &Banlist{Name: "N/A (Unlimited)", Hash: 0, Limits: map[uint32]int{}}
	db.Banlists = append(db.Banlists, naList)
	db.BanlistNames = append(db.BanlistNames, naList.Name)
	db.BanlistsByHash[0] = naList

	return db, nil
}

func readCDBOverlayFiles(paths []string, loadDesc bool) (names map[uint32]string, descs map[uint32]string) {
	names = make(map[uint32]string, 16000)
	if loadDesc {
		descs = make(map[uint32]string, 16000)
	}
	for _, path := range paths {
		conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
		if err != nil {
			continue
		}
		if !loadDesc {
			rows, err := conn.Query(`SELECT id, COALESCE(name, '') FROM texts`)
			if err == nil {
				for rows.Next() {
					var id uint32
					var name string
					if err := rows.Scan(&id, &name); err == nil && name != "" {
						names[id] = name
					}
				}
				rows.Close()
			}
		} else {
			rows, err := conn.Query(`SELECT id, COALESCE(name, ''), COALESCE(desc, '') FROM texts`)
			if err == nil {
				for rows.Next() {
					var id uint32
					var name, desc string
					if err := rows.Scan(&id, &name, &desc); err == nil {
						if name != "" {
							names[id] = name
						}
						if desc != "" {
							descs[id] = desc
						}
					}
				}
				rows.Close()
			}
		}
		conn.Close()
	}
	return names, descs
}

func (db *CardDB) loadCDBOverlay(path, targetLang string, loadDesc bool) error {
	conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return err
	}
	defer conn.Close()

	if !loadDesc {
		rows, err := conn.Query(`SELECT id, COALESCE(name, '') FROM texts`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uint32
			var name string
			if err := rows.Scan(&id, &name); err == nil && name != "" {
				if c, ok := db.Cards[id]; ok {
					switch targetLang {
					case "ja":
						c.NameJA = name
					case "zh":
						c.NameZH = name
					}
				}
			}
		}
		return nil
	}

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
				switch targetLang {
				case "ja":
					if name != "" {
						c.NameJA = name
					}
					if desc != "" {
						c.DescJA = desc
					}
				case "zh":
					if name != "" {
						c.NameZH = name
					}
					if desc != "" {
						c.DescZH = desc
					}
				}
			}
		}
	}
	return nil
}

func (db *CardDB) loadCDBTextOverlay(path string) error {
	conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return err
	}
	defer conn.Close()

	hasStrCols := true
	rows, err := conn.Query(`
		SELECT id, COALESCE(name, ''), COALESCE(desc, ''),
		       COALESCE(str1, ''), COALESCE(str2, ''), COALESCE(str3, ''), COALESCE(str4, ''),
		       COALESCE(str5, ''), COALESCE(str6, ''), COALESCE(str7, ''), COALESCE(str8, ''),
		       COALESCE(str9, ''), COALESCE(str10, ''), COALESCE(str11, ''), COALESCE(str12, ''),
		       COALESCE(str13, ''), COALESCE(str14, ''), COALESCE(str15, ''), COALESCE(str16, '')
		FROM texts
	`)
	if err != nil {
		hasStrCols = false
		rows, err = conn.Query(`SELECT id, COALESCE(name, ''), COALESCE(desc, '') FROM texts`)
		if err != nil {
			return err
		}
	}
	defer rows.Close()

	for rows.Next() {
		var id uint32
		var name, desc string
		var strs [16]string
		var scanErr error
		if hasStrCols {
			scanErr = rows.Scan(
				&id, &name, &desc,
				&strs[0], &strs[1], &strs[2], &strs[3],
				&strs[4], &strs[5], &strs[6], &strs[7],
				&strs[8], &strs[9], &strs[10], &strs[11],
				&strs[12], &strs[13], &strs[14], &strs[15],
			)
		} else {
			scanErr = rows.Scan(&id, &name, &desc)
		}
		if scanErr != nil {
			continue
		}
		existing, ok := db.Cards[id]
		if !ok || existing == nil {
			continue
		}
		if name != "" {
			existing.Name = name
		}
		if desc != "" {
			existing.Desc = desc
		}
		if hasStrCols {
			lastNonEmpty := -1
			for i := 15; i >= 0; i-- {
				if strs[i] != "" {
					lastNonEmpty = i
					break
				}
			}
			if lastNonEmpty >= 0 {
				if len(existing.Strings) <= lastNonEmpty {
					grown := make([]string, lastNonEmpty+1)
					copy(grown, existing.Strings)
					existing.Strings = grown
				}
				for i := 0; i <= lastNonEmpty; i++ {
					if strs[i] != "" {
						existing.Strings[i] = strs[i]
					}
				}
			}
		}
	}
	return nil
}

func (db *CardDB) loadCDB(path string, jaOnly bool) error {
	if jaOnly {
		return db.loadCDBOverlay(path, "ja", true)
	}
	conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return err
	}
	defer conn.Close()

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

	var slab []Card
	for rows.Next() {
		var c Card
		var setcode int64
		var strs [16]string
		var scanErr error
		if hasStrCols {
			scanErr = rows.Scan(
				&c.ID, &c.OT, &c.Alias, &setcode, &c.Type, &c.ATK, &c.DEF,
				&c.LevelRaw, &c.Race, &c.Attribute, &c.Category, &c.Name, &c.Desc,
				&strs[0], &strs[1], &strs[2], &strs[3],
				&strs[4], &strs[5], &strs[6], &strs[7],
				&strs[8], &strs[9], &strs[10], &strs[11],
				&strs[12], &strs[13], &strs[14], &strs[15],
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
		lastNonEmpty := -1
		if hasStrCols {
			for i := 15; i >= 0; i-- {
				if strs[i] != "" {
					lastNonEmpty = i
					break
				}
			}
		}
		c.Setcode = uint64(setcode)
		if existing, ok := db.Cards[c.ID]; ok {
			if c.Name != "" {
				existing.Name = c.Name
			}
			if c.Desc != "" {
				existing.Desc = c.Desc
			}
			if lastNonEmpty >= 0 {
				if len(existing.Strings) <= lastNonEmpty {
					grown := make([]string, lastNonEmpty+1)
					copy(grown, existing.Strings)
					existing.Strings = grown
				}
				for i := 0; i <= lastNonEmpty; i++ {
					if strs[i] != "" {
						existing.Strings[i] = strs[i]
					}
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
			if lastNonEmpty >= 0 {
				c.Strings = make([]string, lastNonEmpty+1)
				copy(c.Strings, strs[:lastNonEmpty+1])
			}
			if len(slab) == 0 {
				slab = make([]Card, 512)
			}
			slot := &slab[0]
			slab = slab[1:]
			*slot = c
			db.Cards[c.ID] = slot
		}
	}
	return nil
}

func readCDBNamesOnly(path string) (map[uint32]string, error) {
	conn, err := sql.Open("sqlite", path+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.Query(`SELECT id, COALESCE(name, '') FROM texts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uint32]string, 1024)
	for rows.Next() {
		var id uint32
		var name string
		if rows.Scan(&id, &name) == nil && name != "" {
			out[id] = name
		}
	}
	return out, nil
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
	db.parseBanlists(bufio.NewScanner(f))
}

func (db *CardDB) parseBanlists(sc *bufio.Scanner) {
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
		// Apply official limits to local scripts without changing the server hash.
		for local, passcode := range db.passcodes {
			if limit, ok := bl.Limits[passcode]; ok {
				if _, explicit := bl.Limits[local]; !explicit {
					bl.Limits[local] = limit
				}
			}
		}
		db.Banlists = append(db.Banlists, bl)
		db.BanlistNames = append(db.BanlistNames, bl.Name)
		db.BanlistsByHash[bl.Hash] = bl
	}

	var cur *Banlist
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "!") {
			commit(cur)
			name := strings.TrimSpace(strings.TrimPrefix(line, "!"))
			// YGOPro omits the OCG suffix. Keep saved selections and hosting
			// defaults valid with either an installed or embedded list.
			if name == "2027.1" {
				name = January2027OCG
			}
			if name != "" {
				cur = &Banlist{
					Name:   name,
					Hash:   0x7dfcee6a,
					Limits: make(map[uint32]int, 32),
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
		sp := strings.IndexAny(line, " \t")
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

// FindBanlist performs an exact lookup for callers enforcing a selected list.
func (db *CardDB) FindBanlist(name string) *Banlist {
	if db == nil {
		return nil
	}
	for _, b := range db.Banlists {
		if b.Name == name {
			return b
		}
	}
	return nil
}

func (db *CardDB) BanlistByName(name string) *Banlist {
	if b := db.FindBanlist(name); b != nil {
		return b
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

// EnsureSearchFold lazily populates c.SearchFold across db.Sorted on first text search.
func (db *CardDB) EnsureSearchFold() {
	if db == nil {
		return
	}
	db.searchMu.Lock()
	db.ensureSearchFoldLocked()
	db.searchMu.Unlock()
}

func (db *CardDB) ensureSearchFoldLocked() {
	n := len(db.Sorted)
	if db.searchFoldLen == n && n > 0 {
		return
	}
	parts := make([]string, 0, 12)
	for _, c := range db.Sorted {
		if c == nil || c.SearchFold != "" {
			continue
		}
		parts = parts[:0]
		parts = append(parts, c.Name)
		if c.NameEN != "" && c.NameEN != c.Name {
			parts = append(parts, c.NameEN)
		}
		if c.NameJA != "" && c.NameJA != c.Name {
			parts = append(parts, c.NameJA)
		}
		if c.NameZH != "" && c.NameZH != c.Name {
			parts = append(parts, c.NameZH)
		}
		for _, cn := range []string{c.NameCNNw, c.NameCNOfficial, c.NameCNMD} {
			if cn != "" {
				parts = append(parts, cn)
				if folded := FoldChineseQuery(cn); folded != strings.ToLower(cn) {
					parts = append(parts, folded)
				}
			}
		}
		for _, al := range c.CNAliases {
			if al != "" {
				parts = append(parts, FoldChineseQuery(al))
			}
		}
		for _, al := range c.ENAliases {
			if al != "" {
				parts = append(parts, strings.ToLower(al))
			}
		}
		parts = append(parts, c.Desc)
		if c.DescEN != "" && c.DescEN != c.Desc {
			parts = append(parts, c.DescEN)
		}
		parts = append(parts, strconv.FormatUint(uint64(c.ID), 10))
		parts = append(parts, db.ArchetypesOf(c)...)
		c.SearchFold = FoldChineseQuery(strings.Join(parts, " "))
	}
	db.searchFoldLen = n
}

// BuildSearchIndex builds the trigram and unique-word inverted indexes over db.Sorted
// for sub-millisecond substring and typo-tolerant fuzzy searches.
func (db *CardDB) BuildSearchIndex() {
	if db == nil {
		return
	}
	db.searchMu.Lock()
	defer db.searchMu.Unlock()
	db.buildSearchIndexLocked()
}

func (db *CardDB) buildSearchIndexLocked() {
	db.ensureSearchFoldLocked()
	n := len(db.Sorted)
	if n > 0xffff {
		// Safety guard for hypothetical >65535-card custom databases: fall back to linear scan.
		db.trigramOff = map[uint32]uint64{}
		db.trigramData = nil
		db.nameWordIndex = map[string][]uint16{}
		db.nameWordsByLen = map[int][]string{}
		db.indexBuiltLen = n
		return
	}
	counts := make(map[uint32]uint32, 32768)
	lastSeenTri := make(map[uint32]uint32, 32768)
	nameWords := make(map[string][]uint16, 8192)
	setcodeCards := make(map[uint16][]*Card, 1024)

	// Pass 1: count unique postings per trigram + build nameWord & setcode indexes.
	var totalPostings uint64
	for idx, c := range db.Sorted {
		if c == nil {
			continue
		}
		if !c.searchMetaInit {
			c.initSearchMeta()
		}
		if c.Setcode != 0 && c.Type&TypeToken == 0 {
			sc := c.Setcode
			for i := 0; i < 4; i++ {
				v := uint16(sc & 0xffff)
				if v != 0 {
					setcodeCards[v] = append(setcodeCards[v], c)
				}
				sc >>= 16
			}
		}
		stamp := uint32(idx + 1)
		pos := uint16(idx)
		s := c.SearchFold
		if len(s) >= 3 {
			for i := 0; i <= len(s)-3; i++ {
				key := uint32(s[i])<<16 | uint32(s[i+1])<<8 | uint32(s[i+2])
				if lastSeenTri[key] != stamp {
					lastSeenTri[key] = stamp
					counts[key]++
					totalPostings++
				}
			}
		}
		for _, w := range c.nameWords {
			list := nameWords[w]
			if len(list) == 0 || list[len(list)-1] != pos {
				nameWords[w] = append(list, pos)
			}
		}
	}

	// Pack all trigram postings into a single flat pointer-free uint16 CSR arena
	// (half the memory of uint32 and zero per-trigram slice overhead).
	// Reuse `counts` in-place as the write cursor to avoid allocating a second 32k-entry map.
	trigramData := make([]uint16, totalPostings)
	trigramOff := make(map[uint32]uint64, len(counts))
	var curOff uint32
	for key, cnt := range counts {
		trigramOff[key] = (uint64(curOff) << 32) | uint64(cnt)
		counts[key] = curOff
		curOff += cnt
	}
	clear(lastSeenTri)

	// Pass 2: populate flat trigramData in sorted card-index order.
	for idx, c := range db.Sorted {
		if c == nil {
			continue
		}
		s := c.SearchFold
		if len(s) < 3 {
			continue
		}
		stamp := uint32(idx + 1)
		pos := uint16(idx)
		for i := 0; i <= len(s)-3; i++ {
			key := uint32(s[i])<<16 | uint32(s[i+1])<<8 | uint32(s[i+2])
			if lastSeenTri[key] != stamp {
				lastSeenTri[key] = stamp
				w := counts[key]
				trigramData[w] = pos
				counts[key] = w + 1
			}
		}
	}

	wordsByLen := make(map[int][]string, 32)
	for w := range nameWords {
		wordsByLen[len(w)] = append(wordsByLen[len(w)], w)
	}

	db.trigramOff = trigramOff
	db.trigramData = trigramData
	db.nameWordIndex = nameWords
	db.nameWordsByLen = wordsByLen
	db.setcodeCards = setcodeCards
	db.indexBuiltLen = n
}

func (db *CardDB) trigramPosting(key uint32) []uint16 {
	packed, ok := db.trigramOff[key]
	if !ok {
		return nil
	}
	off := uint32(packed >> 32)
	cnt := uint32(packed)
	return db.trigramData[off : off+cnt : off+cnt]
}

func (db *CardDB) ensureSearchIndex() {
	db.searchMu.Lock()
	if db.trigramOff == nil || db.indexBuiltLen != len(db.Sorted) {
		db.buildSearchIndexLocked()
	}
	db.searchMu.Unlock()
}

func intersectPostingLists(a, b []uint16) []uint16 {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	out := make([]uint16, 0, len(a))
	if len(a)*8 < len(b) {
		lo := 0
		for _, v := range a {
			l, r := lo, len(b)
			for l < r {
				m := int(uint(l+r) >> 1)
				if b[m] < v {
					l = m + 1
				} else {
					r = m
				}
			}
			lo = l
			if lo >= len(b) {
				break
			}
			if b[lo] == v {
				out = append(out, v)
				lo++
			}
		}
		return out
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		va, vb := a[i], b[j]
		if va == vb {
			out = append(out, va)
			i++
			j++
		} else if va < vb {
			i++
		} else {
			j++
		}
	}
	return out
}

// trigramCandidates returns sorted indices into db.Sorted that contain the rarest 3-byte
// trigrams of every token with len >= 3. The second return value is false if no token has len >= 3.
func (db *CardDB) trigramCandidates(tokens []string) ([]uint16, bool) {
	if len(db.trigramData) == 0 {
		return nil, false
	}
	var lists [][]uint16
	for _, tok := range tokens {
		if len(tok) < 3 {
			continue
		}
		var best1, best2 []uint16
		best1Key := uint32(0xffffffff)
		for i := 0; i <= len(tok)-3; i++ {
			key := uint32(tok[i])<<16 | uint32(tok[i+1])<<8 | uint32(tok[i+2])
			pl := db.trigramPosting(key)
			if len(pl) == 0 {
				return nil, true
			}
			if best1 == nil || len(pl) < len(best1) {
				if best1 != nil && key != best1Key {
					best2 = best1
				}
				best1 = pl
				best1Key = key
			} else if key != best1Key && (best2 == nil || len(pl) < len(best2)) {
				best2 = pl
			}
		}
		if best1 != nil {
			lists = append(lists, best1)
		}
		if best2 != nil {
			lists = append(lists, best2)
		}
	}
	if len(lists) == 0 {
		return nil, false
	}
	sort.Slice(lists, func(i, j int) bool {
		return len(lists[i]) < len(lists[j])
	})
	cur := lists[0]
	for i := 1; i < len(lists) && len(cur) > 0; i++ {
		cur = intersectPostingLists(cur, lists[i])
	}
	return cur, true
}

// fuzzyCandidates gathers sorted indices into db.Sorted whose name words or SearchFold
// could fuzzy-match the longest query token, using the deduplicated nameWordsByLen index.
func (db *CardDB) fuzzyCandidates(tokens []string) []uint16 {
	if len(tokens) == 0 {
		return nil
	}
	pivot := tokens[0]
	for _, t := range tokens[1:] {
		if len(t) > len(pivot) {
			pivot = t
		}
	}
	maxDist := 1
	if len(pivot) >= 7 {
		maxDist = 2
	}
	minL := len(pivot) - maxDist
	if minL < 1 {
		minL = 1
	}
	maxL := len(pivot) + maxDist

	var matchedLists [][]uint16
	if exact, ok := db.trigramCandidates([]string{pivot}); ok && len(exact) > 0 {
		matchedLists = append(matchedLists, exact)
	}
	for l := minL; l <= maxL; l++ {
		for _, w := range db.nameWordsByLen[l] {
			if damerauLevenshtein(pivot, w, maxDist) <= maxDist {
				if pl := db.nameWordIndex[w]; len(pl) > 0 {
					matchedLists = append(matchedLists, pl)
				}
			}
		}
	}
	if len(matchedLists) == 0 {
		return nil
	}
	if len(matchedLists) == 1 {
		return matchedLists[0]
	}
	total := 0
	for _, pl := range matchedLists {
		total += len(pl)
	}
	seen := make(map[uint16]struct{}, total)
	out := make([]uint16, 0, total)
	for _, pl := range matchedLists {
		for _, idx := range pl {
			if _, ok := seen[idx]; !ok {
				seen[idx] = struct{}{}
				out = append(out, idx)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func matchesNonTextFilters(c *Card, f SearchFilter, ops ParsedSearchOperators) bool {
	rushBanlist := f.Banlist != nil && strings.Contains(strings.ToLower(f.Banlist.Name), "rush")
	if f.Category == "Rush" {
		if !c.IsRush() {
			return false
		}
	} else if !f.IncludeRush && !rushBanlist && c.IsRush() {
		return false
	}
	switch f.Category {
	case "Monster":
		if !c.IsMonster() || c.IsExtra() {
			return false
		}
	case "Extra":
		if !c.IsExtra() {
			return false
		}
	case "Spell":
		if !c.IsSpell() {
			return false
		}
	case "Trap":
		if !c.IsTrap() {
			return false
		}
	case "Normal":
		if !c.IsMonster() || c.Type&TypeNormal == 0 {
			return false
		}
	case "Effect":
		if !c.IsMonster() || c.Type&TypeEffect == 0 {
			return false
		}
	case "Fusion":
		if c.Type&TypeFusion == 0 {
			return false
		}
	case "Ritual":
		if c.Type&TypeRitual == 0 {
			return false
		}
	case "Synchro":
		if c.Type&TypeSynchro == 0 {
			return false
		}
	case "Xyz":
		if c.Type&TypeXyz == 0 {
			return false
		}
	case "Link":
		if c.Type&TypeLink == 0 {
			return false
		}
	case "Pendulum":
		if !c.IsPendulum() {
			return false
		}
	case "Tuner":
		if c.Type&TypeTuner == 0 {
			return false
		}
	}
	if f.Attribute != "" && f.Attribute != "All" {
		if c.AttributeName() != f.Attribute {
			return false
		}
	}
	if f.Race != "" && f.Race != "All" {
		if c.RaceName() != f.Race {
			return false
		}
	}
	if f.Level >= 0 {
		if !c.IsMonster() || int(c.Level()) != f.Level {
			return false
		}
	}
	if f.Scale >= 0 {
		if !c.IsPendulum() || int(c.LScale()) != f.Scale {
			return false
		}
	}
	if f.ATKMin >= 0 && (!c.IsMonster() || int(c.ATK) < f.ATKMin) {
		return false
	}
	if f.ATKMax >= 0 && (!c.IsMonster() || c.ATK < 0 || int(c.ATK) > f.ATKMax) {
		return false
	}
	if f.DEFMin >= 0 && (!c.IsMonster() || c.IsLink() || int(c.DEF) < f.DEFMin) {
		return false
	}
	if f.DEFMax >= 0 && (!c.IsMonster() || c.IsLink() || c.DEF < 0 || int(c.DEF) > f.DEFMax) {
		return false
	}
	if f.LimitOnly >= 0 && f.Banlist != nil {
		if f.Banlist.LimitOf(c) != f.LimitOnly {
			return false
		}
	}
	if f.LinkMarkers != 0 {
		if !c.IsLink() || (uint32(c.DEF)&f.LinkMarkers) != f.LinkMarkers {
			return false
		}
	}
	if f.EffectMask != 0 {
		if (c.Category & f.EffectMask) == 0 {
			return false
		}
	}
	if ops.HasAny() && !ops.Match(c) {
		return false
	}
	return true
}

// Filter searches the card pool instantaneously (sub-millisecond across 14,800+ cards).
func (db *CardDB) Filter(f SearchFilter, maxResults int) []*Card {
	if db == nil {
		return nil
	}
	cleanQ, ops := ParseSearchOperators(f.Query)
	q := FoldChineseQuery(cleanQ)
	cnStd := NormalizeCNStandard(f.CNStandard)
	var tokens []string
	canFuzzy := false
	if q != "" {
		tokens = strings.FieldsFunc(q, func(r rune) bool { return unicode.IsSpace(r) })
		canFuzzy = true
		for _, tok := range tokens {
			if len(tok) < 4 || hasCJK(tok) {
				canFuzzy = false
				break
			}
		}
	}
	qHasCJK := cnStd != CNStandardAll && hasCJK(q)

	sortCards := func(list []*Card) {
		if len(list) <= 1 {
			return
		}
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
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
	}

	if len(tokens) > 0 {
		db.ensureSearchIndex()
		var buckets [5][]*Card
		tryAddExact := func(c *Card) {
			if !matchesNonTextFilters(c, f, ops) {
				return
			}
			for _, tok := range tokens {
				if !strings.Contains(c.SearchFold, tok) {
					return
				}
			}
			if qHasCJK && !c.matchesCNStandard(q, cnStd) {
				return
			}
			rank := c.searchRank(q)
			buckets[rank] = append(buckets[rank], c)
		}

		if cands, indexed := db.trigramCandidates(tokens); indexed {
			for _, idx := range cands {
				tryAddExact(db.Sorted[idx])
			}
		} else {
			for _, c := range db.Sorted {
				tryAddExact(c)
			}
		}

		total := len(buckets[0]) + len(buckets[1]) + len(buckets[2]) + len(buckets[3]) + len(buckets[4])
		if total == 0 && canFuzzy {
			for _, idx := range db.fuzzyCandidates(tokens) {
				c := db.Sorted[idx]
				if !matchesNonTextFilters(c, f, ops) {
					continue
				}
				if len(tokens) > 1 && !fuzzyMatchCardName(c, tokens) {
					continue
				}
				if qHasCJK && !c.matchesCNStandard(q, cnStd) {
					continue
				}
				rank := c.searchRank(q)
				buckets[rank] = append(buckets[rank], c)
			}
			total = len(buckets[0]) + len(buckets[1]) + len(buckets[2]) + len(buckets[3]) + len(buckets[4])
		}

		capOut := total
		if maxResults > 0 && capOut > maxResults {
			capOut = maxResults
		}
		out := make([]*Card, 0, capOut)
		for r := 0; r < 5; r++ {
			b := buckets[r]
			if len(b) == 0 {
				continue
			}
			if f.SortBy != "" && f.SortBy != "Name" {
				sortCards(b)
			} else if !isSortedByName(b) {
				sortCards(b)
			}
			if maxResults > 0 && len(out)+len(b) >= maxResults {
				out = append(out, b[:maxResults-len(out)]...)
				break
			}
			out = append(out, b...)
		}
		return out
	}

	out := make([]*Card, 0, 256)
	for _, c := range db.Sorted {
		if !matchesNonTextFilters(c, f, ops) {
			continue
		}
		out = append(out, c)
	}
	if (f.SortBy != "" && f.SortBy != "Name") || !isSortedByName(out) {
		sortCards(out)
	}
	if maxResults > 0 && len(out) > maxResults {
		out = out[:maxResults]
	}
	return out
}

func isSortedByName(list []*Card) bool {
	for i := 1; i < len(list); i++ {
		if list[i-1].Name > list[i].Name {
			return false
		}
	}
	return true
}

func (c *Card) initSearchMeta() {
	if c == nil || c.searchMetaInit {
		return
	}
	c.searchMetaInit = true
	rawNames := [6]string{c.Name, c.NameEN, c.NameJA, c.NameCNNw, c.NameCNOfficial, c.NameCNMD}
	names := make([]string, 0, 4)
	for _, raw := range rawNames {
		if raw == "" {
			continue
		}
		n := FoldChineseQuery(raw)
		if n == "" {
			continue
		}
		dup := false
		for _, prev := range names {
			if prev == n {
				dup = true
				break
			}
		}
		if !dup {
			names = append(names, n)
		}
	}
	c.foldedNames = names

	if len(c.CNAliases) > 0 || len(c.ENAliases) > 0 {
		aliases := make([]string, 0, len(c.CNAliases)+len(c.ENAliases))
		for _, al := range c.CNAliases {
			if al != "" {
				aliases = append(aliases, FoldChineseQuery(al))
			}
		}
		for _, al := range c.ENAliases {
			if al != "" {
				aliases = append(aliases, strings.ToLower(al))
			}
		}
		c.foldedAliases = aliases
	}

	name := c.NameEN
	if name == "" {
		name = c.Name
	}
	if name != "" {
		rawWords := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
		if len(rawWords) > 0 {
			words := make([]string, 0, len(rawWords))
			for _, w := range rawWords {
				if len(w) >= 3 {
					words = append(words, w)
				}
			}
			c.nameWords = words
		}
	}
}

func (c *Card) searchRank(q string) int {
	if !c.searchMetaInit {
		c.initSearchMeta()
	}
	best := 4
	for _, n := range c.foldedNames {
		if n == q {
			return 0
		}
		if best > 1 && strings.HasPrefix(n, q) {
			best = 1
		} else if best > 2 && strings.Contains(n, q) {
			best = 2
		}
	}
	for _, n := range c.foldedAliases {
		if n == q {
			return 0
		}
		if best > 1 && strings.HasPrefix(n, q) {
			best = 1
		}
	}
	if best == 4 && strings.Contains(c.SearchFold, q) {
		best = 3
	}
	return best
}
