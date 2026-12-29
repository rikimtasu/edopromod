package data

import (
	"regexp"
	"sort"
	"strings"
)

// EffectDetail holds structured resolution of an ocgcore / YGOPro Stringid / desc ID
// mapped against a card's printed effect clauses (adapted from Duel Compass v1.1.1).
type EffectDetail struct {
	DescID       uint64
	StringIndex  int    // 0..15 or -1 if none
	EffectNumber int    // 1-based printed effect number (①=1, ②=2, ...) or 0 if unmapped
	Marker       string // "①", "②", ... or ""
	Text         string // Best resolved label (engine string or matched card effect clause)
	Confidence   string // "system", "text-match", "engine-string", "activation-order", "single-effect", "unmapped"
}

// NumberedEffect represents one numbered clause parsed from OCG/CJK card text (e.g. ①：...).
type NumberedEffect struct {
	Number int
	Marker string
	Text   string
}

var (
	circledMarkers   = []rune("①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯")
	numberedEffectRe = regexp.MustCompile(`([①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯])\s*[：:]`)
)

// AlternateArts returns all same-name / alternate-artwork prints associated with card,
// ordered deterministically with the canonical base card first followed by alternate IDs ascending.
func (db *CardDB) AlternateArts(card *Card) []*Card {
	if db == nil || card == nil {
		return nil
	}
	db.ensureAltArtIndex()
	canonID := db.canonicalGroupID(card)
	db.searchMu.Lock()
	group := db.altArtIndex[canonID]
	db.searchMu.Unlock()
	if len(group) == 0 {
		return []*Card{card}
	}
	out := make([]*Card, len(group))
	copy(out, group)
	return out
}

func (db *CardDB) canonicalGroupID(c *Card) uint32 {
	if c == nil {
		return 0
	}
	cur := c
	for depth := 0; depth < 4 && cur.Alias != 0; depth++ {
		next, ok := db.Cards[cur.Alias]
		if !ok || next == nil || next.ID == cur.ID {
			return cur.Alias
		}
		cur = next
	}
	return cur.ID
}

func (db *CardDB) ensureAltArtIndex() {
	if db == nil {
		return
	}
	db.searchMu.Lock()
	defer db.searchMu.Unlock()
	if db.altArtIndex != nil && db.altArtBuiltLen == len(db.Cards) {
		return
	}
	groups := make(map[uint32][]*Card, 256)
	for _, c := range db.Cards {
		if c == nil || c.ID == 0 {
			continue
		}
		// Skip Tokens (TypeToken = 0x4000) so unrelated tokens never clump together.
		if c.Type&0x4000 != 0 {
			continue
		}
		cid := db.canonicalGroupID(c)
		groups[cid] = append(groups[cid], c)
	}
	for cid, list := range groups {
		if len(list) <= 1 {
			delete(groups, cid)
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].ID == cid {
				return true
			}
			if list[j].ID == cid {
				return false
			}
			return list[i].ID < list[j].ID
		})
		groups[cid] = list
	}
	db.altArtIndex = groups
	db.altArtBuiltLen = len(db.Cards)
}

// ParseNumberedEffects extracts ①：/②：... numbered effect clauses from card text.
func ParseNumberedEffects(desc string) []NumberedEffect {
	if strings.TrimSpace(desc) == "" {
		return nil
	}
	locs := numberedEffectRe.FindAllStringSubmatchIndex(desc, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]NumberedEffect, 0, len(locs))
	for i, loc := range locs {
		marker := desc[loc[2]:loc[3]]
		bodyStart := loc[1]
		bodyEnd := len(desc)
		if i+1 < len(locs) {
			bodyEnd = locs[i+1][0]
		}
		body := strings.TrimSpace(desc[bodyStart:bodyEnd])
		num := circledMarkerNumber(marker)
		if num > 0 && body != "" {
			out = append(out, NumberedEffect{
				Number: num,
				Marker: marker,
				Text:   body,
			})
		}
	}
	return out
}

func circledMarkerNumber(marker string) int {
	for _, r := range marker {
		for idx, cm := range circledMarkers {
			if r == cm {
				return idx + 1
			}
		}
	}
	return 0
}

func effectClauseMatchesString(engineStr, effectText string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		var b strings.Builder
		b.Grow(len(s))
		for _, r := range s {
			switch r {
			case ' ', '\t', '\r', '\n', '「', '」', '『', '』', '"', '\'', '“', '”', '、', '。', ',', '.', ':', '：', ';', '；', '(', ')', '（', '）':
				continue
			default:
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	needle := norm(engineStr)
	hay := norm(effectText)
	if len([]rune(needle)) < 2 || hay == "" {
		return false
	}
	if strings.Contains(hay, needle) {
		return true
	}
	// Strip common CJK/EN activation prefixes from engine strN prompts.
	for _, pref := range []string{"发动", "適用", "适用", "选择", "選択", "把", "将", "activate", "use", "apply"} {
		trimmed := strings.TrimPrefix(needle, pref)
		if len([]rune(trimmed)) >= 2 && trimmed != needle && strings.Contains(hay, trimmed) {
			return true
		}
	}
	return false
}

func isActivatableNumberedEffect(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	// Trigger / Ignition / Quick effects in OCG Japanese/Chinese contain "：" (condition/cost separator)
	// or activation verbs; purely continuous effects without a colon are skipped first.
	return strings.ContainsAny(t, "：:") ||
		strings.Contains(t, "発動") ||
		strings.Contains(t, "发动") ||
		strings.Contains(t, "場合") ||
		strings.Contains(t, "场合") ||
		strings.Contains(t, "時") ||
		strings.Contains(t, "时")
}

// ResolveEffectDetail resolves an ocgcore / YGOPro desc ID for card code into structured
// effect details, accurately aligning engine Stringid indices with printed effect numbers
// (①②③) rather than blindly assuming strIndex == printed effect number.
func (db *CardDB) ResolveEffectDetail(code uint32, desc uint64) EffectDetail {
	if db == nil || desc == 0 {
		return EffectDetail{DescID: desc, StringIndex: -1, Confidence: "unmapped"}
	}
	if desc < 10000 {
		if txt := strings.TrimSpace(db.SystemStrs[int(desc)]); txt != "" {
			return EffectDetail{
				DescID:      desc,
				StringIndex: -1,
				Text:        txt,
				Confidence:  "system",
			}
		}
		return EffectDetail{DescID: desc, StringIndex: -1, Confidence: "unmapped"}
	}

	descCode := uint32(desc >> 4)
	strIdx := int(desc & 0xf)
	card := db.Cards[descCode]
	if card == nil && code != 0 {
		card = db.Cards[code]
	}
	if card == nil {
		return EffectDetail{DescID: desc, StringIndex: strIdx, Confidence: "unmapped"}
	}

	engineStr := ""
	if strIdx >= 0 && strIdx < len(card.Strings) {
		engineStr = strings.TrimSpace(card.Strings[strIdx])
	}

	// Collect numbered effects from whichever localized text has them (CJK/JA/ZH or Desc).
	var numbered []NumberedEffect
	for _, txt := range []string{card.Desc, card.DescJA, card.DescZH} {
		if ne := ParseNumberedEffects(txt); len(ne) > 0 {
			numbered = ne
			break
		}
	}

	// 1. Unique text-match between engine string and a printed numbered effect.
	if engineStr != "" && len(numbered) > 0 {
		var matched []NumberedEffect
		for _, ne := range numbered {
			if effectClauseMatchesString(engineStr, ne.Text) {
				matched = append(matched, ne)
			}
		}
		if len(matched) == 1 {
			m := matched[0]
			return EffectDetail{
				DescID:       desc,
				StringIndex:  strIdx,
				EffectNumber: m.Number,
				Marker:       m.Marker,
				Text:         engineStr,
				Confidence:   "text-match",
			}
		}
	}

	// 2. If engine string exists, keep it faithfully (never guess a misaligned effect number).
	if engineStr != "" {
		return EffectDetail{
			DescID:      desc,
			StringIndex: strIdx,
			Text:        engineStr,
			Confidence:  "engine-string",
		}
	}

	// 3. Engine strN is blank: fall back to activatable numbered effect order or single-effect text.
	if len(numbered) > 0 {
		var activatable []NumberedEffect
		for _, ne := range numbered {
			if isActivatableNumberedEffect(ne.Text) {
				activatable = append(activatable, ne)
			}
		}
		if strIdx >= 0 && strIdx < len(activatable) {
			m := activatable[strIdx]
			return EffectDetail{
				DescID:       desc,
				StringIndex:  strIdx,
				EffectNumber: m.Number,
				Marker:       m.Marker,
				Text:         truncateRunes(m.Text, 72),
				Confidence:   "activation-order",
			}
		}
		if len(numbered) == 1 {
			m := numbered[0]
			return EffectDetail{
				DescID:       desc,
				StringIndex:  strIdx,
				EffectNumber: m.Number,
				Marker:       m.Marker,
				Text:         truncateRunes(m.Text, 72),
				Confidence:   "single-effect",
			}
		}
	}

	// 4. English PSCT fallback when strN is empty: match against PSCT activated clauses.
	if strings.TrimSpace(card.Desc) != "" {
		analysis := AnalyzeCard(card, db)
		var effBlocks []PSCTBlock
		for _, blk := range analysis.MainBlocks {
			if blk.Kind == BlockEffect && (blk.Cost != "" || blk.Condition != "" || blk.Resolution != "") {
				effBlocks = append(effBlocks, blk)
			}
		}
		if strIdx >= 0 && strIdx < len(effBlocks) {
			txt := strings.TrimSpace(effBlocks[strIdx].Resolution)
			if txt == "" {
				txt = strings.TrimSpace(effBlocks[strIdx].Raw)
			}
			if txt != "" {
				return EffectDetail{
					DescID:       desc,
					StringIndex:  strIdx,
					EffectNumber: strIdx + 1,
					Text:         truncateRunes(txt, 72),
					Confidence:   "activation-order",
				}
			}
		} else if len(effBlocks) == 1 {
			txt := strings.TrimSpace(effBlocks[0].Resolution)
			if txt == "" {
				txt = strings.TrimSpace(effBlocks[0].Raw)
			}
			if txt != "" {
				return EffectDetail{
					DescID:       desc,
					StringIndex:  strIdx,
					EffectNumber: 1,
					Text:         truncateRunes(txt, 72),
					Confidence:   "single-effect",
				}
			}
		}
	}

	return EffectDetail{DescID: desc, StringIndex: strIdx, Confidence: "unmapped"}
}

// ResolveDescForCard returns the best human-readable effect prompt label for (code, desc),
// preserving exact cdb strings and prefixing uniquely matched ①②③ markers when helpful.
func (db *CardDB) ResolveDescForCard(code uint32, desc uint64) string {
	det := db.ResolveEffectDetail(code, desc)
	if det.Text == "" {
		return ""
	}
	if det.Marker != "" && !strings.HasPrefix(det.Text, det.Marker) {
		return det.Marker + " " + det.Text
	}
	return det.Text
}

func truncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}
