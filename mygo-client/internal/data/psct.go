package data

import (
	"regexp"
	"strings"
	"unicode"
)

// Link marker bitmask constants matching YGOPro/EDOPro (stored in Card.DEF for Link Monsters).
const (
	LinkBL uint32 = 0x001 // Bottom-Left
	LinkB  uint32 = 0x002 // Bottom
	LinkBR uint32 = 0x004 // Bottom-Right
	LinkL  uint32 = 0x008 // Left
	LinkR  uint32 = 0x020 // Right
	LinkTL uint32 = 0x040 // Top-Left
	LinkT  uint32 = 0x080 // Top
	LinkTR uint32 = 0x100 // Top-Right
)

// LinkMarkers returns the 9-bit Link arrow bitmask for Link monsters (0 otherwise).
func (c *Card) LinkMarkers() uint32 {
	if c == nil || !c.IsLink() || c.DEF < 0 {
		return 0
	}
	return uint32(c.DEF)
}

// FindByName returns the first card matching name (case-insensitive) across active, English, or Japanese names.
func (db *CardDB) FindByName(name string) *Card {
	if db == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(name))
	if q == "" {
		return nil
	}
	db.searchMu.Lock()
	if db.exactNameIndex == nil || db.exactNameLen != len(db.Sorted) {
		idx := make(map[string]*Card, len(db.Sorted)*2)
		for _, c := range db.Sorted {
			if c == nil {
				continue
			}
			for _, raw := range [3]string{c.Name, c.NameEN, c.NameJA} {
				if raw == "" {
					continue
				}
				k := strings.ToLower(raw)
				if _, exists := idx[k]; !exists {
					idx[k] = c
				}
			}
		}
		db.exactNameIndex = idx
		db.exactNameLen = len(db.Sorted)
	}
	found := db.exactNameIndex[q]
	db.searchMu.Unlock()
	return found
}

// ArchetypeCardCount returns how many cards in the database belong to the named archetype.
func (db *CardDB) ArchetypeCardCount(archName string) int {
	if db == nil || archName == "" {
		return 0
	}
	key := strings.ToLower(strings.TrimSpace(archName))
	if key == "" {
		return 0
	}
	db.searchMu.Lock()
	if db.archCountCache != nil && db.archCountLen == len(db.Sorted) {
		if cnt, ok := db.archCountCache[key]; ok {
			db.searchMu.Unlock()
			return cnt
		}
	}
	db.searchMu.Unlock()

	var codes []uint16
	for code, name := range db.Setnames {
		if strings.EqualFold(name, archName) {
			codes = append(codes, code)
		}
	}
	count := 0
	if len(codes) > 0 {
		for _, c := range db.Sorted {
			if c.Setcode == 0 {
				continue
			}
			matched := false
			for shift := 0; shift < 64 && !matched; shift += 16 {
				part := uint16((c.Setcode >> shift) & 0xffff)
				if part == 0 {
					continue
				}
				for _, want := range codes {
					if part == want || (want <= 0x0fff && (part&0x0fff) == want) {
						matched = true
						break
					}
				}
			}
			if matched {
				count++
			}
		}
	}

	db.searchMu.Lock()
	if db.archCountCache == nil || db.archCountLen != len(db.Sorted) {
		db.archCountCache = make(map[string]int, 128)
		db.archCountLen = len(db.Sorted)
	}
	db.archCountCache[key] = count
	db.searchMu.Unlock()
	return count
}

// PSCTBlockKind classifies a parsed segment of card text.
type PSCTBlockKind int

const (
	BlockEffect PSCTBlockKind = iota
	BlockMaterials
	BlockSummonCond
	BlockFlavor
	BlockRestriction
)

// PSCTBlock represents a single structured effect, material requirement, or clause block.
type PSCTBlock struct {
	Kind       PSCTBlockKind
	Number     string   // Circled numeral "①", "②", etc. when applicable
	Badges     []string // e.g. "Quick", "HOPT", "SOPT", "Restriction", "Materials", "Summon Cond."
	Condition  string   // Activation condition / timing (before ':')
	Cost       string   // Cost / targeting at activation (between ':' and ';')
	Resolution string   // Resolution effect (after ';', or full sentence)
	Bullets    []string // Modal bullet options ('●' / '•')
	Raw        string
}

// PSCTConjunction represents a PSCT timing/causality conjunction detected in the card text.
type PSCTConjunction struct {
	Key    string // "and_if_you_do", "then", "also", "also_after_that"
	Phrase string // e.g. ", and if you do,"
}

// CardMention represents a quoted card or archetype name referenced inside the effect text.
type CardMention struct {
	Name        string
	CardID      uint32 // Non-zero when resolved to an exact card in CardDB
	IsArchetype bool
}

// CardAnalysis holds the compiled PSCT breakdown, tactical roles, conjunctions, and entity mentions.
type CardAnalysis struct {
	PendulumBlocks []PSCTBlock
	MainBlocks     []PSCTBlock
	Roles          []string
	Conjunctions   []PSCTConjunction
	Mentions       []CardMention
	HasQuick       bool
	HasHOPT        bool
}

var (
	reCircledNum   = regexp.MustCompile(`([①②③④⑤⑥⑦⑧⑨⑩])`)
	reQuotedEN     = regexp.MustCompile(`"([^"\n]{2,64})"`)
	reQuotedJA     = regexp.MustCompile(`「([^」\n]{1,48})」`)
	reBulletPrefix = regexp.MustCompile(`^\s*[●•・]\s*`)
)

// AnalyzeCard parses a Card into structured PSCT blocks, tactical roles, conjunctions, and mentions.
func AnalyzeCard(c *Card, db *CardDB) *CardAnalysis {
	res := &CardAnalysis{}
	if c == nil {
		return res
	}

	pend, mainText := c.SplitDescription()
	if pend != "" {
		res.PendulumBlocks = parseEffectSection(pend, false, false)
	}
	isFlavor := c.IsMonster() && (c.Type&TypeNormal != 0) && (c.Type&TypeEffect == 0)
	if mainText != "" {
		res.MainBlocks = parseEffectSection(mainText, c.IsExtra(), isFlavor)
	}

	// Roll up card-level quick / HOPT flags from blocks
	for _, b := range append(append([]PSCTBlock(nil), res.PendulumBlocks...), res.MainBlocks...) {
		for _, badge := range b.Badges {
			if badge == "Quick" {
				res.HasQuick = true
			}
			if badge == "HOPT" {
				res.HasHOPT = true
			}
		}
	}

	// Use English text when available for consistent role/conjunction analysis even in Japanese display mode.
	analysisText := c.DescEN
	if strings.TrimSpace(analysisText) == "" {
		analysisText = c.Desc
	}
	res.Conjunctions = detectConjunctions(analysisText)
	res.Roles = inferTacticalRoles(c, analysisText, res.HasQuick)
	res.Mentions = extractMentions(c, db)
	return res
}

func parseEffectSection(text string, isExtra bool, isFlavor bool) []PSCTBlock {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
	if text == "" {
		return nil
	}
	if isFlavor {
		return []PSCTBlock{{
			Kind:       BlockFlavor,
			Resolution: text,
			Raw:        text,
		}}
	}

	var blocks []PSCTBlock
	lines := strings.Split(text, "\n")

	// Extract Extra Deck summoning materials if first line is a material recipe.
	startIdx := 0
	if isExtra && len(lines) > 0 {
		first := strings.TrimSpace(lines[0])
		if isMaterialLine(first) {
			blocks = append(blocks, PSCTBlock{
				Kind:       BlockMaterials,
				Badges:     []string{"Materials"},
				Resolution: first,
				Raw:        first,
			})
			startIdx = 1
		}
	}

	remaining := strings.TrimSpace(strings.Join(lines[startIdx:], "\n"))
	if remaining == "" {
		return blocks
	}

	// Check if text uses OCG circled numerals (①, ②, ③...)
	if reCircledNum.MatchString(remaining) {
		blocks = append(blocks, parseOCGNumberedBlocks(remaining)...)
		return blocks
	}

	// Split English/standard text into paragraphs/sentences while keeping modal bullets attached.
	rawChunks := splitEnglishEffectChunks(remaining)
	effIdx := 0
	circled := []string{"①", "②", "③", "④", "⑤", "⑥", "⑦", "⑧", "⑨", "⑩"}

	for _, chunk := range rawChunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		blk := parseSingleChunk(chunk)
		if blk.Kind == BlockEffect && len(rawChunks) > 1 {
			if effIdx < len(circled) {
				blk.Number = circled[effIdx]
			}
			effIdx++
		}
		blocks = append(blocks, blk)
	}

	// If there was only 1 effect block and no materials/other blocks, clear redundant numeral.
	if effIdx <= 1 {
		for i := range blocks {
			if blocks[i].Kind == BlockEffect {
				blocks[i].Number = ""
			}
		}
	}

	return blocks
}

func isMaterialLine(line string) bool {
	if line == "" || len(line) > 140 {
		return false
	}
	if strings.Contains(line, ":") || strings.Contains(line, ";") || strings.Contains(line, "。") {
		return false
	}
	low := strings.ToLower(line)
	if strings.Contains(line, "+") || strings.Contains(line, "＋") || strings.Contains(line, "×") {
		return true
	}
	if strings.HasPrefix(low, "2 ") || strings.HasPrefix(low, "3 ") || strings.HasPrefix(low, "2+") || strings.HasPrefix(low, "3+") ||
		strings.Contains(low, "level ") && strings.Contains(low, "monster") {
		return true
	}
	if strings.Contains(line, "モンスター") && (strings.Contains(line, "体") || strings.Contains(line, "×")) {
		return true
	}
	return false
}

func parseOCGNumberedBlocks(text string) []PSCTBlock {
	locs := reCircledNum.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return []PSCTBlock{parseSingleChunk(text)}
	}
	var blocks []PSCTBlock

	// Preamble before ① (often HOPT declaration or summoning condition)
	preamble := strings.TrimSpace(text[:locs[0][0]])
	if preamble != "" {
		blk := parseSingleChunk(preamble)
		blocks = append(blocks, blk)
	}

	for i, loc := range locs {
		num := text[loc[0]:loc[1]]
		end := len(text)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := strings.TrimSpace(strings.TrimPrefix(text[loc[1]:end], "："))
		body = strings.TrimSpace(strings.TrimPrefix(body, ":"))
		blk := parseSingleChunk(body)
		blk.Number = num
		blocks = append(blocks, blk)
	}
	return blocks
}

// splitEnglishEffectChunks breaks English card text into logical effect/restriction chunks,
// keeping modal bullet lines (●) attached to their parent effect.
func splitEnglishEffectChunks(text string) []string {
	lines := strings.Split(text, "\n")
	var chunks []string
	var cur strings.Builder

	flush := func() {
		s := strings.TrimSpace(cur.String())
		if s != "" {
			chunks = append(chunks, s)
		}
		cur.Reset()
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			flush()
			continue
		}
		if reBulletPrefix.MatchString(line) {
			if cur.Len() > 0 {
				cur.WriteString("\n")
			}
			cur.WriteString(line)
			continue
		}
		// If current buffer already has bullet lines and this is a new non-bullet line, start a new chunk.
		if cur.Len() > 0 && strings.Contains(cur.String(), "\n●") || strings.Contains(cur.String(), "\n•") {
			flush()
		}
		// Split multi-sentence paragraphs into separate effect chunks when a sentence is a standalone clause.
		sentences := splitSentencesRespectingQuotes(line)
		for _, sent := range sentences {
			sent = strings.TrimSpace(sent)
			if sent == "" {
				continue
			}
			// Keep short continuation sentences like "You can only use..." as their own restriction/HOPT chunk,
			// or keep "Negate that effect..." attached to the preceding activated effect.
			if cur.Len() > 0 && !isContinuationSentence(sent) {
				flush()
			}
			if cur.Len() > 0 {
				cur.WriteString(" ")
			}
			cur.WriteString(sent)
		}
	}
	flush()
	return chunks
}

func isContinuationSentence(sent string) bool {
	low := strings.ToLower(strings.TrimSpace(sent))
	// Standalone HOPT / SOPT / activation limit / summon condition / new activated clause starts a new block.
	if strings.HasPrefix(low, "you can only use ") ||
		strings.HasPrefix(low, "you can only activate ") ||
		strings.HasPrefix(low, "you can only apply ") ||
		strings.HasPrefix(low, "must be ") ||
		strings.HasPrefix(low, "must first be ") ||
		strings.HasPrefix(low, "cannot be normal summoned") ||
		strings.HasPrefix(low, "once per turn") ||
		strings.HasPrefix(low, "if ") ||
		strings.HasPrefix(low, "when ") ||
		strings.HasPrefix(low, "during ") ||
		strings.HasPrefix(low, "while ") ||
		strings.HasPrefix(low, "at the start ") ||
		strings.HasPrefix(low, "at the end ") ||
		strings.HasPrefix(low, "(quick effect)") ||
		strings.HasPrefix(low, "you can ") {
		return false
	}
	// If it contains its own PSCT colon or semicolon outside quotes, it's a new activated effect.
	if findTopLevelChar(sent, ':') >= 0 || findTopLevelChar(sent, ';') >= 0 {
		return false
	}
	// Otherwise it's likely a follow-up resolution sentence (e.g. "Negate that effect.", "Destroy it.").
	return true
}

func splitSentencesRespectingQuotes(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	parenDepth := 0
	runes := []rune(s)

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '"' {
			inQuote = !inQuote
		} else if !inQuote {
			if r == '(' {
				parenDepth++
			} else if r == ')' && parenDepth > 0 {
				parenDepth--
			}
		}
		cur.WriteRune(r)
		if !inQuote && parenDepth == 0 && r == '.' {
			// Check if followed by space + uppercase letter or end of string
			if i+1 == len(runes) {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
			} else if i+2 < len(runes) && runes[i+1] == ' ' && (unicode.IsUpper(runes[i+2]) || runes[i+2] == '(' || runes[i+2] == '"') {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
				i++ // skip space
			}
		}
	}
	if rem := strings.TrimSpace(cur.String()); rem != "" {
		out = append(out, rem)
	}
	return out
}

func parseSingleChunk(chunk string) PSCTBlock {
	blk := PSCTBlock{
		Kind: BlockEffect,
		Raw:  chunk,
	}

	// Separate modal bullet lines if present
	lines := strings.Split(chunk, "\n")
	var headLines []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if reBulletPrefix.MatchString(t) {
			blk.Bullets = append(blk.Bullets, strings.TrimSpace(reBulletPrefix.ReplaceAllString(t, "")))
		} else {
			headLines = append(headLines, t)
		}
	}
	head := strings.TrimSpace(strings.Join(headLines, " "))
	low := strings.ToLower(head)

	// Classify special block kinds
	if isSummonCondition(low, head) {
		blk.Kind = BlockSummonCond
		blk.Badges = appendUnique(blk.Badges, "Summon Cond.")
	} else if isStandaloneHOPT(low, head) {
		blk.Kind = BlockRestriction
		blk.Badges = appendUnique(blk.Badges, "HOPT")
	} else if isRestrictionClause(low, head) && findTopLevelChar(head, ':') < 0 && findTopLevelChar(head, ';') < 0 {
		blk.Kind = BlockRestriction
		blk.Badges = appendUnique(blk.Badges, "Restriction")
	}

	// Detect inline badges
	if strings.Contains(low, "(quick effect)") ||
		strings.Contains(low, "during either player's turn") ||
		strings.Contains(head, "相手ターンでも発動できる") ||
		strings.Contains(head, "誘発即時") {
		blk.Badges = appendUnique(blk.Badges, "Quick")
	}
	if strings.Contains(low, "you can only use ") ||
		strings.Contains(low, "you can only activate ") ||
		strings.Contains(low, "you can only apply ") ||
		strings.Contains(head, "１ターンに１度しか使用できない") ||
		strings.Contains(head, "1ターンに1度しか使用できない") ||
		strings.Contains(head, "１ターンに１枚しか発動できない") ||
		strings.Contains(head, "一回合只能使用") {
		blk.Badges = appendUnique(blk.Badges, "HOPT")
	} else if strings.Contains(low, "once per turn") ||
		strings.Contains(head, "１ターンに１度") ||
		strings.Contains(head, "1ターンに1度") {
		blk.Badges = appendUnique(blk.Badges, "SOPT")
	}
	if isRestrictionClause(low, head) && blk.Kind == BlockEffect {
		blk.Badges = appendUnique(blk.Badges, "Restriction")
	}

	// Parse Condition (:) / Cost (;) / Resolution
	if blk.Kind == BlockEffect {
		cond, cost, res := splitPSCTClauses(head)
		blk.Condition = cond
		blk.Cost = cost
		blk.Resolution = res
	} else {
		blk.Resolution = head
	}
	return blk
}

func isSummonCondition(low, raw string) bool {
	return strings.HasPrefix(low, "must be special summoned") ||
		strings.HasPrefix(low, "must first be special summoned") ||
		strings.HasPrefix(low, "cannot be normal summoned") ||
		strings.HasPrefix(low, "cannot be special summoned") ||
		strings.Contains(raw, "このカードは通常召喚できない") ||
		strings.Contains(raw, "このカードは特殊召喚できない")
}

func isStandaloneHOPT(low, raw string) bool {
	return strings.HasPrefix(low, "you can only use ") ||
		strings.HasPrefix(low, "you can only activate ") ||
		strings.HasPrefix(low, "you can only apply ") ||
		strings.HasPrefix(raw, "このカード名の") && (strings.Contains(raw, "１ターンに１度") || strings.Contains(raw, "1ターンに1度") || strings.Contains(raw, "１ターンに１枚"))
}

func isRestrictionClause(low, raw string) bool {
	return strings.Contains(low, "you cannot special summon") ||
		strings.Contains(low, "for the rest of this turn") ||
		strings.Contains(low, "cannot attack the turn") ||
		strings.Contains(low, "you cannot conduct your battle phase") ||
		strings.Contains(raw, "このターン、自分は") && strings.Contains(raw, "できない")
}

// splitPSCTClauses splits an activated effect into Condition (:), Cost/Target (;), and Resolution.
func splitPSCTClauses(s string) (cond, cost, res string) {
	colonIdx := findTopLevelChar(s, ':')
	semiIdx := findTopLevelChar(s, ';')

	// Ignore trailing colon that introduces modal bullets (e.g. "Activate 1 of these effects:")
	if colonIdx >= 0 && strings.TrimSpace(s[colonIdx+1:]) == "" {
		colonIdx = -1
	}

	if colonIdx >= 0 && semiIdx >= 0 && colonIdx < semiIdx {
		return strings.TrimSpace(s[:colonIdx]),
			strings.TrimSpace(s[colonIdx+1 : semiIdx]),
			strings.TrimSpace(s[semiIdx+1:])
	}
	if colonIdx >= 0 && (semiIdx < 0 || colonIdx < semiIdx) {
		return strings.TrimSpace(s[:colonIdx]),
			"",
			strings.TrimSpace(s[colonIdx+1:])
	}
	if semiIdx >= 0 {
		return "",
			strings.TrimSpace(s[:semiIdx]),
			strings.TrimSpace(s[semiIdx+1:])
	}

	// Japanese OCG heuristic: split trigger condition ending in "場合、" or "時に発動できる。"
	if idx := strings.Index(s, "場合、"); idx > 0 && idx < len(s)-len("場合、") {
		left := strings.TrimSpace(s[:idx+len("場合")])
		right := strings.TrimSpace(s[idx+len("場合、"):])
		if costIdx := strings.Index(right, "発動できる。"); costIdx > 0 && costIdx < len(right)-len("発動できる。") {
			return left,
				strings.TrimSpace(right[:costIdx+len("発動できる。")]),
				strings.TrimSpace(right[costIdx+len("発動できる。"):])
		}
		return left, "", right
	}

	return "", "", strings.TrimSpace(s)
}

// findTopLevelChar finds the first byte index of target outside quotes ("...") and parentheses (...).
func findTopLevelChar(s string, target rune) int {
	inQuote := false
	parenDepth := 0
	for i, r := range s {
		if r == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			if r == '(' {
				parenDepth++
				continue
			}
			if r == ')' && parenDepth > 0 {
				parenDepth--
				continue
			}
			if parenDepth == 0 && r == target {
				return i
			}
		}
	}
	return -1
}

func detectConjunctions(text string) []PSCTConjunction {
	low := strings.ToLower(text)
	var out []PSCTConjunction
	if strings.Contains(low, "and if you do") {
		out = append(out, PSCTConjunction{Key: "and_if_you_do", Phrase: ", and if you do,"})
	}
	if strings.Contains(low, ", then ") || strings.Contains(low, "; then ") {
		out = append(out, PSCTConjunction{Key: "then", Phrase: ", then"})
	}
	if strings.Contains(low, "also, after that") {
		out = append(out, PSCTConjunction{Key: "also_after_that", Phrase: ", also, after that"})
	} else if strings.Contains(low, ", also ") {
		out = append(out, PSCTConjunction{Key: "also", Phrase: ", also"})
	}
	return out
}

func inferTacticalRoles(c *Card, text string, hasQuick bool) []string {
	low := strings.ToLower(text)
	var roles []string
	isQuick := hasQuick || strings.Contains(low, "(quick effect)") || strings.Contains(low, "during either player's turn")

	if isQuick && (strings.Contains(low, "discard this card") || strings.Contains(low, "send this card from your hand") || strings.Contains(low, "from your hand")) {
		roles = appendUnique(roles, "Hand Trap")
	}
	if strings.Contains(low, "negate the activation") || strings.Contains(low, "negate that effect") || strings.Contains(low, "negate its effects") || strings.Contains(low, "negate the summon") || strings.Contains(low, "negate the effects") {
		roles = appendUnique(roles, "Negate")
	}
	if strings.Contains(low, "from your deck to your hand") || strings.Contains(low, "add 1 ") && strings.Contains(low, "to your hand") {
		roles = appendUnique(roles, "Search")
	}
	if strings.Contains(low, "draw 1 card") || strings.Contains(low, "draw 2 cards") || strings.Contains(low, "draw cards") {
		roles = appendUnique(roles, "Draw")
	}
	if strings.Contains(low, "destroy ") && (strings.Contains(low, "opponent controls") || strings.Contains(low, "on the field") || strings.Contains(low, "all monsters") || strings.Contains(low, "all spell")) {
		roles = appendUnique(roles, "Removal")
	}
	if strings.Contains(low, "banish ") {
		roles = appendUnique(roles, "Banish")
	}
	if strings.Contains(low, "return it to the hand") || strings.Contains(low, "return them to the hand") || strings.Contains(low, "shuffle it into the deck") || strings.Contains(low, "return to the hand") {
		roles = appendUnique(roles, "Bounce")
	}
	if strings.Contains(low, "special summon") {
		roles = appendUnique(roles, "Special Summon")
	}
	if strings.Contains(low, "from your deck to the gy") || strings.Contains(low, "from your deck to the graveyard") || strings.Contains(low, "excavate") {
		roles = appendUnique(roles, "GY Setup")
	}
	if strings.Contains(low, "cannot be destroyed") || strings.Contains(low, "unaffected by") || strings.Contains(low, "cannot be targeted") {
		roles = appendUnique(roles, "Protection")
	}
	if strings.Contains(low, "neither player can") || strings.Contains(low, "your opponent cannot") || strings.Contains(low, "negate the effects of all") {
		roles = appendUnique(roles, "Floodgate")
	}
	if len(roles) > 5 {
		roles = roles[:5]
	}
	return roles
}

func extractMentions(c *Card, db *CardDB) []CardMention {
	seen := make(map[string]bool)
	var out []CardMention

	addMention := func(raw string) {
		name := strings.TrimSpace(raw)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if seen[key] || strings.EqualFold(name, c.Name) || strings.EqualFold(name, c.NameEN) || strings.EqualFold(name, c.NameJA) {
			return
		}
		seen[key] = true
		m := CardMention{Name: name}
		if db != nil {
			if found := db.FindByName(name); found != nil {
				m.CardID = found.ID
			} else if db.ArchetypeCardCount(name) > 0 {
				m.IsArchetype = true
			}
		}
		out = append(out, m)
	}

	for _, match := range reQuotedEN.FindAllStringSubmatch(c.Desc, -1) {
		if len(match) > 1 {
			addMention(match[1])
		}
	}
	for _, match := range reQuotedJA.FindAllStringSubmatch(c.Desc, -1) {
		if len(match) > 1 {
			addMention(match[1])
		}
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func appendUnique(slice []string, v string) []string {
	for _, existing := range slice {
		if existing == v {
			return slice
		}
	}
	return append(slice, v)
}
