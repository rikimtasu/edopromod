package data

import (
	"strconv"
	"strings"
)

// BuiltinEnglishAliases maps card passcodes to common English competitive shorthand,
// nicknames, and community abbreviations for instant Deck Studio lookup.
var BuiltinEnglishAliases = map[uint32][]string{
	14558127: {"ash", "ash blossom", "forehead"},
	23434538: {"maxx c", "maxxc", "roach"},
	42141493: {"fuwalos", "charmy", "mulcharmy"},
	84192580: {"purulia", "charmy", "mulcharmy"},
	10045474: {"imperm", "inf imp", "impermanence"},
	27204311: {"nib", "nibiru", "rock"},
	94145021: {"droll", "droll and lock"},
	97268402: {"veiler", "effect veiler"},
	24224830: {"called by", "cbtg", "finger"},
	65681983: {"crossout", "designator"},
	25311006: {"ttt", "talents", "triple tactics"},
	54366836: {"thrust", "triple tactics thrust"},
	24299458: {"droplet", "forbidden droplet"},
	54693926: {"drnm", "dark ruler"},
	15693423: {"evenly", "evenly matched"},
	18144506: {"hfd", "feather duster", "duster"},
	14532163: {"lstorm", "lightning storm"},
	48130397: {"super poly", "spoly"},
	91800273: {"shifter", "dshifter", "d shifter"},
	38814750: {"gamma", "psyframe gamma"},
	59438930: {"ogre", "ghost ogre"},
	73642296: {"belle", "ghost belle"},
	52038441: {"mourner", "ghost mourner"},
	99177923: {"crow", "dd crow", "d.d. crow"},
	84211599: {"prosp", "prosperity", "pot of p"},
	35261759: {"desires", "pot of desires"},
	49238328: {"extrav", "extravagance"},
	29301450: {"sp", "s:p", "little knight"},
	65741786: {"ip", "i:p", "masquerena"},
	84815190: {"baronne", "barone", "fleur"},
	4280258:  {"apo", "apollousa", "appo"},
	86066372: {"accesscode", "ac talker"},
	90448279: {"zeus", "aa-zeus", "gundam"},
	93039339: {"typhon", "ty-phon"},
	54498517: {"promethean", "princess"},
	70491413: {"amblowhale", "whale"},
	33854624: {"magnamhut", "bystial"},
	6637331:  {"druiswurm", "bystial"},
	44362883: {"brafu", "branded fusion"},
	44146295: {"mirrorjade", "mj"},
	37818794: {"dragoon", "red-eyes dragoon"},
	70369116: {"verte", "anaconda"},
	32731036: {"fenrir", "kash fenrir"},
	68304193: {"unicorn", "kash unicorn"},
	48626373: {"ariseheart", "arise-heart"},
	8512558:  {"paidra", "tenpai"},
	42160203: {"chundra", "tenpai"},
	92819092: {"kitkallos", "kit"},
	90809975: {"toad", "toadally"},
	60764609: {"engraver", "fiendsmith"},
	2463794:  {"requiem", "fiendsmith"},
	82135803: {"desirae", "fiendsmith"},
	18027138: {"poplar", "snake-eye"},
	26194151: {"flamberge", "snake-eye"},
	85103922: {"diabellstar", "witch"},
	80845034: {"bonfire"},
}

// IntComparison represents an inline numeric operator (e.g. atk>=2500, lv:4).
type IntComparison struct {
	Active bool
	Op     string // "=", ">=", "<=", ">", "<"
	Val    int
}

func (ic IntComparison) Match(v int) bool {
	if !ic.Active {
		return true
	}
	switch ic.Op {
	case ">=":
		return v >= ic.Val
	case "<=":
		return v <= ic.Val
	case ">":
		return v > ic.Val
	case "<":
		return v < ic.Val
	default:
		return v == ic.Val
	}
}

// ParsedSearchOperators captures structured inline filters extracted from the search bar.
type ParsedSearchOperators struct {
	ATK      IntComparison
	DEF      IntComparison
	Level    IntComparison
	Scale    IntComparison
	TypeMask uint32
	Attr     string
	Race     string
}

func (op ParsedSearchOperators) HasAny() bool {
	return op.ATK.Active || op.DEF.Active || op.Level.Active || op.Scale.Active ||
		op.TypeMask != 0 || op.Attr != "" || op.Race != ""
}

func (op ParsedSearchOperators) Match(c *Card) bool {
	if c == nil {
		return false
	}
	if op.ATK.Active {
		if !c.IsMonster() || c.ATK < 0 || !op.ATK.Match(int(c.ATK)) {
			return false
		}
	}
	if op.DEF.Active {
		if !c.IsMonster() || c.IsLink() || c.DEF < 0 || !op.DEF.Match(int(c.DEF)) {
			return false
		}
	}
	if op.Level.Active {
		if !c.IsMonster() || !op.Level.Match(int(c.Level())) {
			return false
		}
	}
	if op.Scale.Active {
		if !c.IsPendulum() || !op.Scale.Match(int(c.LScale())) {
			return false
		}
	}
	if op.TypeMask != 0 && (c.Type&op.TypeMask) != op.TypeMask {
		return false
	}
	if op.Attr != "" && !strings.EqualFold(c.AttributeName(), op.Attr) {
		return false
	}
	if op.Race != "" && !strings.Contains(strings.ToLower(c.RaceName()), op.Race) {
		return false
	}
	return true
}

func parseIntComp(raw string) (IntComparison, bool) {
	op := "="
	numStr := raw
	switch {
	case strings.HasPrefix(raw, ">="):
		op = ">="
		numStr = raw[2:]
	case strings.HasPrefix(raw, "<="):
		op = "<="
		numStr = raw[2:]
	case strings.HasPrefix(raw, ">"):
		op = ">"
		numStr = raw[1:]
	case strings.HasPrefix(raw, "<"):
		op = "<"
		numStr = raw[1:]
	case strings.HasPrefix(raw, "="), strings.HasPrefix(raw, ":"):
		op = "="
		numStr = raw[1:]
	default:
		return IntComparison{}, false
	}
	v, err := strconv.Atoi(strings.TrimSpace(numStr))
	if err != nil {
		return IntComparison{}, false
	}
	return IntComparison{Active: true, Op: op, Val: v}, true
}

// ParseSearchOperators extracts inline operators (atk>=2500, lv:4, type:tuner, attr:dark, race:dragon)
// from a search query and returns the remaining free-text query plus the parsed operators.
func ParseSearchOperators(raw string) (string, ParsedSearchOperators) {
	var ops ParsedSearchOperators
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", ops
	}
	var rest []string
	for _, tok := range fields {
		low := strings.ToLower(tok)
		consumed := false
		switch {
		case strings.HasPrefix(low, "atk"):
			if ic, ok := parseIntComp(low[3:]); ok {
				ops.ATK = ic
				consumed = true
			}
		case strings.HasPrefix(low, "def"):
			if ic, ok := parseIntComp(low[3:]); ok {
				ops.DEF = ic
				consumed = true
			}
		case strings.HasPrefix(low, "lv"):
			if ic, ok := parseIntComp(low[2:]); ok {
				ops.Level = ic
				consumed = true
			}
		case strings.HasPrefix(low, "level"):
			if ic, ok := parseIntComp(low[5:]); ok {
				ops.Level = ic
				consumed = true
			}
		case strings.HasPrefix(low, "rank"):
			if ic, ok := parseIntComp(low[4:]); ok {
				ops.Level = ic
				ops.TypeMask |= TypeXyz
				consumed = true
			}
		case strings.HasPrefix(low, "link"):
			if ic, ok := parseIntComp(low[4:]); ok {
				ops.Level = ic
				ops.TypeMask |= TypeLink
				consumed = true
			}
		case strings.HasPrefix(low, "scale"):
			if ic, ok := parseIntComp(low[5:]); ok {
				ops.Scale = ic
				consumed = true
			}
		case strings.HasPrefix(low, "type:") || strings.HasPrefix(low, "type="):
			val := low[5:]
			if m := parseTypeKeyword(val); m != 0 {
				ops.TypeMask |= m
				consumed = true
			}
		case strings.HasPrefix(low, "attr:") || strings.HasPrefix(low, "attr="):
			val := strings.TrimSpace(low[5:])
			if val != "" {
				ops.Attr = val
				consumed = true
			}
		case strings.HasPrefix(low, "race:") || strings.HasPrefix(low, "race="):
			val := strings.TrimSpace(low[5:])
			if val != "" {
				ops.Race = val
				consumed = true
			}
		}
		if !consumed {
			rest = append(rest, tok)
		}
	}
	return strings.Join(rest, " "), ops
}

func parseTypeKeyword(val string) uint32 {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "monster":
		return TypeMonster
	case "spell":
		return TypeSpell
	case "trap":
		return TypeTrap
	case "normal":
		return TypeNormal
	case "effect":
		return TypeEffect
	case "fusion":
		return TypeFusion
	case "ritual":
		return TypeRitual
	case "synchro":
		return TypeSynchro
	case "xyz":
		return TypeXyz
	case "pendulum", "pend":
		return TypePendulum
	case "link":
		return TypeLink
	case "tuner":
		return TypeTuner
	case "quick", "quickplay", "quick-play":
		return TypeSpell | TypeQuickPlay
	case "continuous", "cont":
		return TypeContinuous
	case "counter":
		return TypeTrap | TypeCounter
	case "field":
		return TypeSpell | TypeField
	case "equip":
		return TypeSpell | TypeEquip
	case "flip":
		return TypeFlip
	default:
		return 0
	}
}

// damerauLevenshtein computes edit distance with adjacent transpositions, capped early at maxDist+1.
func damerauLevenshtein(a, b string, maxDist int) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	if la-lb > maxDist || lb-la > maxDist {
		return maxDist + 1
	}
	var stackPrev2, stackPrev, stackCurr [64]int
	var prev2, prev, curr []int
	if lb < 64 {
		prev2 = stackPrev2[:lb+1]
		prev = stackPrev[:lb+1]
		curr = stackCurr[:lb+1]
	} else {
		prev2 = make([]int, lb+1)
		prev = make([]int, lb+1)
		curr = make([]int, lb+1)
	}
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			v := del
			if ins < v {
				v = ins
			}
			if sub < v {
				v = sub
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				trans := prev2[j-2] + 1
				if trans < v {
					v = trans
				}
			}
			curr[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > maxDist {
			return maxDist + 1
		}
		prev2, prev, curr = prev, curr, prev2
	}
	return prev[lb]
}

// fuzzyMatchCardName returns true when every query token matches either a substring
// of SearchFold or is within a small typo edit distance of a word in the card's English/display name.
func fuzzyMatchCardName(c *Card, tokens []string) bool {
	if c == nil || len(tokens) == 0 {
		return false
	}
	if !c.searchMetaInit {
		c.initSearchMeta()
	}
	words := c.nameWords
	if len(words) == 0 {
		return false
	}
	for _, tok := range tokens {
		if strings.Contains(c.SearchFold, tok) {
			continue
		}
		if len(tok) < 4 || hasCJK(tok) {
			return false
		}
		maxDist := 1
		if len(tok) >= 7 {
			maxDist = 2
		}
		hit := false
		for _, w := range words {
			if damerauLevenshtein(tok, w, maxDist) <= maxDist {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

func (db *CardDB) loadEnglishAliases() {
	if db == nil {
		return
	}
	for code, aliases := range BuiltinEnglishAliases {
		if c, ok := db.Cards[code]; ok && c != nil {
			c.ENAliases = append(c.ENAliases, aliases...)
		}
	}
}
