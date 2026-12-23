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
	reAttrLock = regexp.MustCompile(`(?i)cannot\s+special\s+summon(?:\s+monsters)?(?:[^.]{0,80})?except\s+(dark|light|fire|water|earth|wind|divine)\s+monsters`)
	reEDLock   = regexp.MustCompile(`(?i)cannot\s+special\s+summon(?:\s+monsters)?\s+from\s+the\s+extra\s+deck(?:[^.]{0,60})?except\s+(fusion|synchro|xyz|link)\s+monsters`)
	reTypeLock = regexp.MustCompile(`(?i)cannot\s+special\s+summon(?:\s+monsters)?(?:[^.]{0,80})?except\s+(cyberse|fiend|dragon|zombie|spellcaster|warrior|machine|insect|plant|fairy|beast-warrior|winged\s+beast|beast|psychic|rock|dinosaur|thunder|pyro|aqua|fish|sea\s+serpent|reptile|wyrm|illusion)\s+monsters`)
	reNoSpSum  = regexp.MustCompile(`(?i)cannot\s+special\s+summon(?:\s+other)?\s+monsters(?:\s+for\s+the\s+rest\s+of\s+this\s+turn|\s+the\s+turn\s+you\s+activate)`)
	reNoNorm   = regexp.MustCompile(`(?i)cannot\s+normal\s+summon(?:/set)?(?:\s+the\s+turn|\s+for\s+the\s+rest\s+of\s+this\s+turn)`)
	reNoBP     = regexp.MustCompile(`(?i)cannot\s+conduct\s+your\s+battle\s+phase`)
	reNoDmg    = regexp.MustCompile(`(?i)opponent\s+takes\s+no(?:\s+further)?\s+(?:battle\s+)?damage`)
)

// ExtractTurnLocks inspects a card's description for lingering turn-long restrictions.
func ExtractTurnLocks(player int, card *data.Card) []TurnLock {
	if card == nil || strings.TrimSpace(card.Desc) == "" {
		return nil
	}
	desc := card.Desc
	var locks []TurnLock
	seen := map[string]bool{}
	add := func(label string) {
		if label == "" || seen[label] {
			return
		}
		seen[label] = true
		locks = append(locks, TurnLock{
			Player:     player,
			Label:      label,
			SourceCode: card.ID,
			SourceName: card.Name,
		})
	}

	// English PSCT patterns
	if m := reEDLock.FindStringSubmatch(desc); len(m) > 1 {
		add(titleWord(m[1]) + " Only (ED)")
	}
	if m := reAttrLock.FindStringSubmatch(desc); len(m) > 1 {
		add(strings.ToUpper(m[1]) + " Lock")
	}
	if m := reTypeLock.FindStringSubmatch(desc); len(m) > 1 {
		add(titleWord(m[1]) + " Lock")
	}
	if len(locks) == 0 && reNoSpSum.MatchString(desc) {
		add("No Sp. Summon")
	}
	if reNoNorm.MatchString(desc) {
		add("No Normal Summon")
	}
	if reNoBP.MatchString(desc) {
		add("No Battle Phase")
	}
	if reNoDmg.MatchString(desc) {
		add("No Opp Damage")
	}

	// Japanese OCG patterns
	jpAttrs := []struct {
		sub, lbl string
	}{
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
	}
	for _, jp := range jpAttrs {
		if strings.Contains(desc, jp.sub) {
			add(jp.lbl)
		}
	}

	return locks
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

// recordTurnLocks extracts any turn-long restrictions from card code and appends deduplicated
// entries to s.ActiveTurnLocks for player.
func (s *DuelState) recordTurnLocks(player int, code uint32) {
	if s == nil || s.DB == nil || code == 0 {
		return
	}
	card := s.DB.Cards[code]
	if card == nil {
		return
	}
	locks := ExtractTurnLocks(player, card)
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
