package duel

import (
	"regexp"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// TurnLock represents a lingering turn-long restriction (e.g. DARK Lock, Link Only, No Battle Phase)
// inferred when a card's effect resolves during the current turn.
type TurnLock struct {
	Player     int    // 0 = local player, 1 = opponent
	Label      string // compact HUD pill label, e.g. "DARK Lock", "Link Only (ED)"
	SourceCode uint32
	SourceName string
}

var (
	reAttrLock = regexp.MustCompile(`cannot\s+special\s+summon(?:\s+monsters)?(?:[^.]{0,80})?except\s+(dark|light|fire|water|earth|wind|divine)\s+monsters`)
	reEDLock   = regexp.MustCompile(`cannot\s+special\s+summon(?:\s+monsters)?\s+from\s+the\s+extra\s+deck(?:[^.]{0,60})?except\s+(fusion|synchro|xyz|link)\s+monsters`)
	reTypeLock = regexp.MustCompile(`cannot\s+special\s+summon(?:\s+monsters)?(?:[^.]{0,80})?except\s+(cyberse|fiend|dragon|zombie|spellcaster|warrior|machine|insect|plant|fairy|beast-warrior|winged\s+beast|beast|psychic|rock|dinosaur|thunder|pyro|aqua|fish|sea\s+serpent|reptile|wyrm|illusion)\s+monsters`)
	reNoSpSum  = regexp.MustCompile(`cannot\s+special\s+summon(?:\s+other)?\s+monsters(?:\s+for\s+the\s+rest\s+of\s+this\s+turn|\s+the\s+turn\s+you\s+activate)`)
	reNoNorm   = regexp.MustCompile(`cannot\s+normal\s+summon(?:/set)?(?:\s+the\s+turn|\s+for\s+the\s+rest\s+of\s+this\s+turn)`)
	reNoBP     = regexp.MustCompile(`cannot\s+conduct\s+your\s+battle\s+phase`)
	reNoDmg    = regexp.MustCompile(`opponent\s+takes\s+no(?:\s+further)?\s+(?:battle\s+)?damage`)
)

var cjkTurnLockPatterns = [...]struct {
	sub, lbl string
}{
	// Japanese OCG patterns
	{"闇属性モンスターしか特殊召喚できない", "DARK Lock"},
	{"光属性モンスターしか特殊召喚できない", "LIGHT Lock"},
	{"炎属性モンスターしか特殊召喚できない", "FIRE Lock"},
	{"水属性モンスターしか特殊召喚できない", "WATER Lock"},
	{"地属性モンスターしか特殊召喚できない", "EARTH Lock"},
	{"風属性モンスターしか特殊召喚できない", "WIND Lock"},
	{"融合モンスターしかEXデッキから特殊召喚できない", "Fusion Only (ED)"},
	{"ＳモンスターしかEXデッキから特殊召喚できない", "Synchro Only (ED)"},
	{"ＸモンスターしかEXデッキから特殊召喚できない", "Xyz Only (ED)"},
	{"リンクモンスターしかEXデッキから特殊召喚できない", "Link Only (ED)"},
	{"バトルフェイズを行えない", "No Battle Phase"},
	{"通常召喚できない", "No Normal Summon"},
	{"ドローできない", "No Draw"},
	// Chinese OCG/MD patterns (Simplified & Traditional)
	{"只能特殊召唤暗属性", "DARK Lock"},
	{"只能特殊召喚暗屬性", "DARK Lock"},
	{"只能特殊召唤光属性", "LIGHT Lock"},
	{"只能特殊召喚光屬性", "LIGHT Lock"},
	{"只能特殊召唤炎属性", "FIRE Lock"},
	{"只能特殊召喚炎屬性", "FIRE Lock"},
	{"只能特殊召唤水属性", "WATER Lock"},
	{"只能特殊召喚水屬性", "WATER Lock"},
	{"只能特殊召唤地属性", "EARTH Lock"},
	{"只能特殊召喚地屬性", "EARTH Lock"},
	{"只能特殊召唤风属性", "WIND Lock"},
	{"只能特殊召喚風屬性", "WIND Lock"},
	{"只能从额外卡组特殊召唤融合", "Fusion Only (ED)"},
	{"只能从额外卡组特殊召唤同调", "Synchro Only (ED)"},
	{"只能从额外卡组特殊召唤超量", "Xyz Only (ED)"},
	{"只能从额外卡组特殊召唤连接", "Link Only (ED)"},
	{"不能进行战斗阶段", "No Battle Phase"},
	{"不能進行戰鬥階段", "No Battle Phase"},
}

var knownLingeringEffects = map[uint32]string{
	23434538: "Maxx \"C\" Active",
	42141493: "Mulcharmy Fuwalos",
	84192580: "Mulcharmy Purulia",
	87126721: "Mulcharmy Meowls",
	91800273: "Shifter (All -> Banish)",
	94145021: "Droll (No Adds)",
	34267821: "Lancea (No Banish)",
	54693926: "DRNM (0 Battle DMG)",
	24224830: "Called By (GY Negate)",
	65681983: "Crossout Negate",
	83326048: "D-Barrier Active",
	23002292: "Red Reboot (No Traps)",
	84211599: "Prosperity (Half DMG)",
	49238328: "Extravagance (No Draw)",
}

func hasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return true
		}
	}
	return false
}

// asciiContainsFold reports whether s contains lowerSub (which must be all lowercase ASCII)
// using case-insensitive ASCII matching with zero allocations.
func asciiContainsFold(s, lowerSub string) bool {
	n := len(lowerSub)
	if n == 0 {
		return true
	}
	if len(s) < n {
		return false
	}
	c0 := lowerSub[0]
	c0Up := c0
	if c0 >= 'a' && c0 <= 'z' {
		c0Up = c0 - 32
	}
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		b := s[i]
		if b != c0 && b != c0Up {
			continue
		}
		j := 1
		for ; j < n; j++ {
			sb := s[i+j]
			if sb >= 'A' && sb <= 'Z' {
				sb += 32
			}
			if sb != lowerSub[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

// ExtractTurnLocks inspects a card for lingering turn-long restrictions and invisible turn effects.
func ExtractTurnLocks(player int, card *data.Card) []TurnLock {
	if card == nil {
		return nil
	}
	var locks []TurnLock
	add := func(label string) {
		if label == "" {
			return
		}
		for i := range locks {
			if locks[i].Label == label {
				return
			}
		}
		locks = append(locks, TurnLock{
			Player:     player,
			Label:      label,
			SourceCode: card.ID,
			SourceName: card.Name,
		})
	}
	if lbl, ok := knownLingeringEffects[card.ID]; ok {
		add(lbl)
	}
	texts := [3]string{card.Desc, card.DescEN, card.DescJA}
	for _, desc := range texts {
		if desc == "" {
			continue
		}

		// English PSCT patterns (gated by zero-alloc ASCII fold pre-checks)
		hasCannot := asciiContainsFold(desc, "cannot")
		hasDamage := asciiContainsFold(desc, "damage")
		if hasCannot || hasDamage {
			low := strings.ToLower(desc)
			if hasCannot {
				if strings.Contains(low, "special") {
					if strings.Contains(low, "extra") {
						if m := reEDLock.FindStringSubmatch(low); len(m) > 1 {
							add(titleWord(m[1]) + " Only (ED)")
						}
					}
					if strings.Contains(low, "except") {
						if m := reAttrLock.FindStringSubmatch(low); len(m) > 1 {
							add(strings.ToUpper(m[1]) + " Lock")
						}
						if m := reTypeLock.FindStringSubmatch(low); len(m) > 1 {
							add(titleWord(m[1]) + " Lock")
						}
					}
					if len(locks) == 0 && reNoSpSum.MatchString(low) {
						add("No Sp. Summon")
					}
				}
				if strings.Contains(low, "normal") && reNoNorm.MatchString(low) {
					add("No Normal Summon")
				}
				if strings.Contains(low, "battle") && reNoBP.MatchString(low) {
					add("No Battle Phase")
				}
			}
			if hasDamage && strings.Contains(low, "opponent") && reNoDmg.MatchString(low) {
				add("No Opp Damage")
			}
		}

		// Japanese / Chinese OCG patterns (skipped completely for pure-ASCII text)
		if hasNonASCII(desc) {
			for i := range cjkTurnLockPatterns {
				if strings.Contains(desc, cjkTurnLockPatterns[i].sub) {
					add(cjkTurnLockPatterns[i].lbl)
				}
			}
			if strings.Contains(desc, "特殊召喚できない") && !strings.Contains(desc, "しか特殊召喚できない") && !strings.Contains(desc, "しかEXデッキから特殊召喚できない") {
				add("No Sp. Summon")
			}
		}
	}

	return locks
}

// ExtractTurnLocksWithIR combines card text extraction with language-independent Lua Card-IR
// lock analysis so untranslated OCG/JP/CN/custom cards accurately surface turn locks.
func ExtractTurnLocksWithIR(player int, card *data.Card, ir *CardIR) []TurnLock {
	locks := ExtractTurnLocks(player, card)
	if ir == nil || len(ir.TurnLockLabels) == 0 {
		return locks
	}
	code := ir.Code
	name := ""
	if card != nil {
		if card.ID != 0 {
			code = card.ID
		}
		name = card.Name
	}
	hasSpecificSpLock := false
	for _, lk := range locks {
		if strings.HasSuffix(lk.Label, " Lock") || strings.HasSuffix(lk.Label, " Only (ED)") {
			hasSpecificSpLock = true
			break
		}
	}
	for _, lbl := range ir.TurnLockLabels {
		if lbl == "" {
			continue
		}
		if lbl == "No Sp. Summon" && hasSpecificSpLock {
			continue
		}
		dup := false
		for _, existing := range locks {
			if existing.Label == lbl {
				dup = true
				break
			}
		}
		if !dup {
			locks = append(locks, TurnLock{
				Player:     player,
				Label:      lbl,
				SourceCode: code,
				SourceName: name,
			})
			if strings.HasSuffix(lbl, " Lock") || strings.HasSuffix(lbl, " Only (ED)") {
				hasSpecificSpLock = true
			}
		}
	}
	return locks
}

// ExtractCardOPTKindWithIR augments ExtractCardOPTKind with Lua SetCountLimit/EFFECT_COUNT_CODE_DUEL
// fallback when card text lacks an English/CJK OPT phrase.
func ExtractCardOPTKindWithIR(card *data.Card, ir *CardIR) string {
	if kind := ExtractCardOPTKind(card); kind != "" {
		return kind
	}
	if ir == nil || !ir.HasScript {
		return ""
	}
	if ir.HasOPD {
		return "OPD"
	}
	if ir.HasHOPT {
		return "HOPT"
	}
	return ""
}

// ExtractCardOPTKind inspects a card's EN/JA/CN text and returns its OCG OPT badge:
// "OPD" (Once Per Duel), "HOPT" (Hard Once Per Turn effect), "HOPT-A" (Hard Once Per Turn activation),
// "SOPT" (Soft Once Per Turn), or "" if unlimited.
func ExtractCardOPTKind(card *data.Card) string {
	if card == nil {
		return ""
	}
	texts := [3]string{card.Desc, card.DescEN, card.DescJA}
	for _, raw := range texts {
		if raw == "" {
			continue
		}
		nonASCII := hasNonASCII(raw)
		if asciiContainsFold(raw, "once per duel") || (nonASCII && (strings.Contains(raw, "デュエル中に1度") || strings.Contains(raw, "デュエル中に１度") || strings.Contains(raw, "决斗中只能") || strings.Contains(raw, "決鬥中只能"))) {
			return "OPD"
		}
		if asciiContainsFold(raw, "you can only activate 1 ") || (nonASCII && (strings.Contains(raw, "1ターンに1枚しか発動できない") || strings.Contains(raw, "１ターンに１枚しか発動できない") || strings.Contains(raw, "1回合只能发动1张"))) {
			return "HOPT-A"
		}
		if asciiContainsFold(raw, "you can only use ") &&
			(asciiContainsFold(raw, "you can only use each effect of") || asciiContainsFold(raw, "you can only use this effect of") || asciiContainsFold(raw, "you can only use 1 ")) {
			return "HOPT"
		}
		if nonASCII && (strings.Contains(raw, "1ターンに1度しか使用できない") || strings.Contains(raw, "１ターンに１度しか使用できない") || strings.Contains(raw, "1回合只能使用1次") || strings.Contains(raw, "1回合各能使用1次")) {
			return "HOPT"
		}
		if asciiContainsFold(raw, "once per turn") || (nonASCII && (strings.Contains(raw, "1ターンに1度") || strings.Contains(raw, "１ターンに１度") || strings.Contains(raw, "1回合1次"))) {
			return "SOPT"
		}
	}
	return ""
}

func titleWord(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// IsImpermanenceCode reports whether code is Infinite Impermanence (original or alternate artwork).
func IsImpermanenceCode(code uint32) bool {
	return code == 10045474 || code == 10045475
}

// isImpermanenceHint checks whether a HINT_ZONE (type 11) mask represents an active
// Infinite Impermanence column negation from a currently solving, unnegated chain link.
func (s *DuelState) isImpermanenceHint(player int, mask uint32) bool {
	if s == nil || player < 0 || player > 1 {
		return false
	}
	// Single S/T zone bit in bits 8..12 (0x100 .. 0x1000).
	if mask&0x1f00 == 0 || (mask&(mask-1)) != 0 {
		return false
	}
	for _, cl := range s.ChainStack {
		if cl.Solving && !cl.Negated && cl.Con == player && IsImpermanenceCode(cl.Code) {
			return true
		}
	}
	return false
}

// MarkImpermColumn marks the visual column (0..4) as negated by Infinite Impermanence for the turn.
func (s *DuelState) MarkImpermColumn(con int, seq int) {
	if s == nil || seq < 0 || seq >= 5 {
		return
	}
	col := seq
	if con == 1 {
		col = 4 - seq
	}
	s.ImpermColumns[col] = true
}

// IsColumnImpermed reports whether the given Main Monster or S/T zone sits in an active Imperm column.
func (s *DuelState) IsColumnImpermed(con int, loc uint32, seq int) bool {
	if s == nil || seq < 0 || seq >= 5 {
		return false
	}
	if loc != LocMZone && loc != LocSZone {
		return false
	}
	col := seq
	if con == 1 {
		col = 4 - seq
	}
	return s.ImpermColumns[col]
}

// recordTurnLocks extracts any turn-long restrictions from card code and appends deduplicated
// entries to s.ActiveTurnLocks for player.
func (s *DuelState) recordTurnLocks(player int, code uint32) {
	if s == nil || s.DB == nil || code == 0 {
		return
	}
	card := s.DB.Cards[code]
	ir := s.CardIR(code)
	if card == nil && ir == nil {
		return
	}
	locks := ExtractTurnLocksWithIR(player, card, ir)
	for _, lk := range locks {
		dup := false
		for _, existing := range s.ActiveTurnLocks {
			if existing.Player == lk.Player && existing.Label == lk.Label {
				dup = true
				break
			}
		}
		if !dup {
			s.ActiveTurnLocks = append(s.ActiveTurnLocks, lk)
		}
	}
}
