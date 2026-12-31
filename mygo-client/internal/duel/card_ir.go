package duel

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// CardEffectIR holds Layer-2/3 static analysis for a single CreateEffect/Clone..RegisterEffect block
// parsed from a card's Lua script (c<code>.lua).
type CardEffectIR struct {
	EffectID string
	// FreeExtension requires a resolved summon operation with no visible cost or lock.
	FreeExtension   bool
	EffectTypes     []string
	EventCodes      []string
	LockCodes       []string
	Ranges          []string
	Categories      []string
	TargetSelf      bool
	TargetOpp       bool
	BattleCondition bool
	HasHOPT         bool
	HasOPD          bool
	CostActions     []string
	OpActions       []string
	CostTags        []string
}

// CardIR holds language-independent static intermediate representation extracted
// lazily from a Yu-Gi-Oh! card's Lua script (c<code>.lua).
// Combines 3-layer Card-IR static extraction with trainmymat-combo-solver's
// zone-aware interruption, floodgate (verrou), and stranded-handtrap analysis.
type CardIR struct {
	Code                  uint32
	HasScript             bool
	ParseConfidence       string // "full", "partial", "fallback"
	EffectTypes           []string
	Categories            []string
	TriggerEvents         []string
	ActivateLocations     []string
	Locks                 []string
	TurnLockLabels        []string // Human-readable HUD lock labels inferred from Lua locks
	BridgeTags            []string
	Effects               []CardEffectIR
	IsHandtrap            bool
	HandQuickMonster      bool
	HandQuickSpSummons    bool
	CanActFromHand        bool
	HasHOPT               bool
	HasOPD                bool
	MaxLPCost             int
	PaysHalfLP            bool
	HasSelfNegateRisk     bool
	HasOppOnlyNegate      bool
	HasBackrowOnlyRemoval bool
	HasMonsterOnlyRemoval bool
	HasOpponentOnlyLock   bool
}

// ScriptLoader returns raw Lua source for a card passcode.
type ScriptLoader func(code uint32) (string, bool)

// CardIRCache lazily parses and caches CardIR records for card passcodes.
type CardIRCache struct {
	mu      sync.RWMutex
	loader  ScriptLoader
	entries map[uint32]*CardIR
	misses  map[uint32]bool
}

var (
	defaultIRCacheMu sync.RWMutex
	defaultIRCaches  = map[string]*CardIRCache{}

	irScriptDirMu    sync.RWMutex
	irScriptDirIndex = map[string]map[string]string{}
)

var irScriptSubfolders = []string{"", "official", "pre-release", "unofficial", "pre-errata", "rush"}

// NewCardIRCache constructs a thread-safe lazy CardIR cache backed by loader.
func NewCardIRCache(loader ScriptLoader) *CardIRCache {
	return &CardIRCache{
		loader:  loader,
		entries: make(map[uint32]*CardIR, 128),
		misses:  make(map[uint32]bool, 64),
	}
}

// DefaultCardIRCache returns a shared, process-wide lazy CardIRCache for root.
func DefaultCardIRCache(root string) *CardIRCache {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil
	}
	clean := filepath.Clean(root)
	defaultIRCacheMu.RLock()
	if c, ok := defaultIRCaches[clean]; ok {
		defaultIRCacheMu.RUnlock()
		return c
	}
	defaultIRCacheMu.RUnlock()

	created := NewCardIRCache(NewDirScriptLoader(clean))
	defaultIRCacheMu.Lock()
	if existing, ok := defaultIRCaches[clean]; ok {
		defaultIRCacheMu.Unlock()
		return existing
	}
	defaultIRCaches[clean] = created
	defaultIRCacheMu.Unlock()
	return created
}

func resolveIRScriptDirs(root string) []string {
	var dirs []string
	seen := map[string]bool{}
	addDir := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		if st, err := os.Stat(clean); err == nil && st.IsDir() {
			seen[clean] = true
			dirs = append(dirs, clean)
		}
	}
	// Fluorohydride/YGOPro script directories only.
	addDir(filepath.Join(root, "profiles", "ygopro", "script"))
	addDir(filepath.Join(root, "ygopro-scripts"))
	addDir(filepath.Join(root, "script-ygopro"))
	return dirs
}

func getIRScriptDirIndex(base string) map[string]string {
	irScriptDirMu.RLock()
	idx, ok := irScriptDirIndex[base]
	irScriptDirMu.RUnlock()
	if ok {
		return idx
	}
	built := make(map[string]string, 2048)
	for _, sub := range irScriptSubfolders {
		dir := base
		if sub != "" {
			dir = filepath.Join(base, sub)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if !strings.HasSuffix(name, ".lua") {
				continue
			}
			if _, exists := built[name]; !exists {
				built[name] = filepath.Join(dir, name)
			}
		}
	}
	irScriptDirMu.Lock()
	if existing, exists := irScriptDirIndex[base]; exists {
		irScriptDirMu.Unlock()
		return existing
	}
	irScriptDirIndex[base] = built
	irScriptDirMu.Unlock()
	return built
}

// NewDirScriptLoader builds a ScriptLoader that locates c<code>.lua under root's script directories.
func NewDirScriptLoader(root string) ScriptLoader {
	dirs := resolveIRScriptDirs(root)
	if len(dirs) == 0 {
		return nil
	}
	return func(code uint32) (string, bool) {
		if code == 0 {
			return "", false
		}
		fname := fmt.Sprintf("c%d.lua", code)
		for _, base := range dirs {
			idx := getIRScriptDirIndex(base)
			if fullPath, ok := idx[fname]; ok {
				raw, err := os.ReadFile(fullPath)
				if err == nil && len(raw) > 0 {
					return string(raw), true
				}
			}
		}
		return "", false
	}
}

// Get returns the cached CardIR for code, lazily loading and parsing its Lua script on first miss.
func (c *CardIRCache) Get(code uint32) *CardIR {
	if c == nil || code == 0 || c.loader == nil {
		return nil
	}
	c.mu.RLock()
	if ir, ok := c.entries[code]; ok {
		c.mu.RUnlock()
		return ir
	}
	if c.misses[code] {
		c.mu.RUnlock()
		return nil
	}
	c.mu.RUnlock()

	src, ok := c.loader(code)
	if !ok || strings.TrimSpace(src) == "" {
		c.mu.Lock()
		c.misses[code] = true
		c.mu.Unlock()
		return nil
	}
	ir := ParseCardIRFromLua(code, src)
	c.mu.Lock()
	c.entries[code] = ir
	c.mu.Unlock()
	return ir
}

// Put injects a pre-parsed CardIR entry directly into the cache (useful for tests or overrides).
func (c *CardIRCache) Put(ir *CardIR) {
	if c == nil || ir == nil || ir.Code == 0 {
		return
	}
	c.mu.Lock()
	c.entries[ir.Code] = ir
	delete(c.misses, ir.Code)
	c.mu.Unlock()
}

var (
	irEffectTypeTokens = [...]struct {
		tok   string
		label string
	}{
		{"EFFECT_TYPE_IGNITION", "IGNITION"},
		{"EFFECT_TYPE_QUICK_O", "QUICK_O"},
		{"EFFECT_TYPE_QUICK_F", "QUICK_F"},
		{"EFFECT_TYPE_TRIGGER_O", "TRIGGER_O"},
		{"EFFECT_TYPE_TRIGGER_F", "TRIGGER_F"},
		{"EFFECT_TYPE_CONTINUOUS", "CONTINUOUS"},
		{"EFFECT_TYPE_ACTIVATE", "ACTIVATE"},
		{"EFFECT_TYPE_FIELD", "FIELD"},
		{"EFFECT_TYPE_SINGLE", "SINGLE"},
	}

	irLockTokens = [...]struct {
		tok   string
		label string
	}{
		{"EFFECT_CANNOT_SPECIAL_SUMMON", "CANNOT_SPECIAL_SUMMON"},
		{"EFFECT_CANNOT_SUMMON", "CANNOT_SUMMON"},
		{"EFFECT_CANNOT_ATTACK", "CANNOT_ATTACK"},
		{"EFFECT_CANNOT_ACTIVATE", "CANNOT_ACTIVATE"},
		{"EFFECT_CANNOT_DRAW", "CANNOT_DRAW"},
		{"EFFECT_CANNOT_BP", "CANNOT_BP"},
		{"EFFECT_CANNOT_SSET", "CANNOT_SSET"},
		{"EFFECT_CANNOT_TO_HAND", "CANNOT_TO_HAND"},
		{"EFFECT_DISABLE", "DISABLE"},
		{"EFFECT_DISABLE_EFFECT", "DISABLE_EFFECT"},
	}

	irClassicHandtraps = map[uint32]bool{
		14558127: true, // Ash Blossom & Joyous Spring
		23434538: true, // Maxx "C"
		97268402: true, // Effect Veiler
		27204311: true, // Nibiru, the Primal Being
		59438930: true, // Ghost Ogre & Snow Rabbit
		10045474: true, // Infinite Impermanence
		73642296: true, // Ghost Belle & Haunted Mansion
		94145021: true, // Droll & Lock Bird
		42141493: true, // Mulcharmy Fuwalos
		84192580: true, // Mulcharmy Purulia
		87126721: true, // Mulcharmy Meowls
		91800273: true, // Dimension Shifter
		40366667: true, // Dominus Impulse
		97045737: true, // Dominus Purge
	}

	irCategoryRE     = regexp.MustCompile(`\bCATEGORY_([A-Z0-9_]+)\b`)
	irRangeCallRE    = regexp.MustCompile(`SetRange\s*\(([^)]*)\)`)
	irLocRE          = regexp.MustCompile(`\b(LOCATION_(?:HAND|MZONE|MMZONE|EMZONE|SZONE|STZONE|PZONE|GRAVE|REMOVED|FZONE|DECK|EXTRA|ONFIELD))\b`)
	irSetCodeCallRE  = regexp.MustCompile(`SetCode\s*\(([^)]*)\)`)
	irSetTypeCallRE  = regexp.MustCompile(`SetType\s*\(([^)]*)\)`)
	irSetCatCallRE   = regexp.MustCompile(`SetCategory\s*\(([^)]*)\)`)
	irTargetRangeRE  = regexp.MustCompile(`SetTargetRange\s*\(\s*([^,)]+)\s*,\s*([^)]+)\)`)
	irBattleCondRE   = regexp.MustCompile(`Attack|Battle|PHASE_DAMAGE`)
	irEventRE        = regexp.MustCompile(`\b(EVENT_[A-Z0-9_]+)\b`)
	irHOPTRE         = regexp.MustCompile(`SetCountLimit\s*\([^)]*,\s*(?:id\b|c\d+\b|\d{4,}\b|\{[^}]*\bid\b)`)
	irCreateEffectRE = regexp.MustCompile(`(?:local\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:Effect\.CreateEffect\s*\(|([A-Za-z_][A-Za-z0-9_]*):Clone\s*\()`)
	irFuncHeaderRE   = regexp.MustCompile(`^\s*(?:local\s+)?function\s+([A-Za-z_][A-Za-z0-9_.:]*)\s*\(`)
	irOpenBlockRE    = regexp.MustCompile(`\b(?:function|if|for|while|repeat)\b`)
	irCloseBlockRE   = regexp.MustCompile(`\b(?:end|until)\b`)
	irStringLitRE    = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	irLPCostRE       = regexp.MustCompile(`(?:Duel\.PayLPCost|Duel\.CheckLPCost)\s*\([^,]+,\s*([0-9]+)\s*\)`)
	irHalfLPRE       = regexp.MustCompile(`(?:Duel\.PayLPCost|Duel\.CheckLPCost)\s*\([^,]+,[^)]*Duel\.GetLP\s*\([^)]*\)\s*/\s*2`)
	irSetterFnRE     = map[string]*regexp.Regexp{
		"SetCondition": regexp.MustCompile(`SetCondition\s*\(\s*([A-Za-z_][A-Za-z0-9_.]*)\s*\)`),
		"SetCost":      regexp.MustCompile(`SetCost\s*\(\s*([A-Za-z_][A-Za-z0-9_.]*)\s*\)`),
		"SetTarget":    regexp.MustCompile(`SetTarget\s*\(\s*([A-Za-z_][A-Za-z0-9_.]*)\s*\)`),
		"SetOperation": regexp.MustCompile(`SetOperation\s*\(\s*([A-Za-z_][A-Za-z0-9_.]*)\s*\)`),
	}
	irAttrTokens = [...]struct {
		tok   string
		label string
	}{
		{"ATTRIBUTE_DARK", "DARK Lock"},
		{"ATTRIBUTE_LIGHT", "LIGHT Lock"},
		{"ATTRIBUTE_FIRE", "FIRE Lock"},
		{"ATTRIBUTE_WATER", "WATER Lock"},
		{"ATTRIBUTE_EARTH", "EARTH Lock"},
		{"ATTRIBUTE_WIND", "WIND Lock"},
		{"ATTRIBUTE_DIVINE", "DIVINE Lock"},
	}
	irRaceTokens = [...]struct {
		tok   string
		label string
	}{
		{"RACE_CYBERSE", "Cyberse Lock"},
		{"RACE_FIEND", "Fiend Lock"},
		{"RACE_DRAGON", "Dragon Lock"},
		{"RACE_ZOMBIE", "Zombie Lock"},
		{"RACE_SPELLCASTER", "Spellcaster Lock"},
		{"RACE_WARRIOR", "Warrior Lock"},
		{"RACE_MACHINE", "Machine Lock"},
		{"RACE_INSECT", "Insect Lock"},
		{"RACE_PLANT", "Plant Lock"},
		{"RACE_FAIRY", "Fairy Lock"},
		{"RACE_BEASTWARRIOR", "Beast-Warrior Lock"},
		{"RACE_WINGEDBEAST", "Winged Beast Lock"},
		{"RACE_BEAST", "Beast Lock"},
		{"RACE_PSYCHIC", "Psychic Lock"},
		{"RACE_ROCK", "Rock Lock"},
		{"RACE_DINOSAUR", "Dinosaur Lock"},
		{"RACE_THUNDER", "Thunder Lock"},
		{"RACE_PYRO", "Pyro Lock"},
		{"RACE_AQUA", "Aqua Lock"},
		{"RACE_FISH", "Fish Lock"},
		{"RACE_SEASERPENT", "Sea Serpent Lock"},
		{"RACE_REPTILE", "Reptile Lock"},
		{"RACE_WYRM", "Wyrm Lock"},
		{"RACE_ILLUSION", "Illusion Lock"},
	}
	irExtraTypeTokens = [...]struct {
		tok   string
		label string
	}{
		{"TYPE_FUSION", "Fusion Only (ED)"},
		{"TYPE_SYNCHRO", "Synchro Only (ED)"},
		{"TYPE_XYZ", "Xyz Only (ED)"},
		{"TYPE_LINK", "Link Only (ED)"},
	}
)

// ParseCardIRFromLua statically extracts a 3-layer CardIR from a card's Lua script source.
func ParseCardIRFromLua(code uint32, luaText string) *CardIR {
	ir := &CardIR{
		Code:            code,
		HasScript:       true,
		ParseConfidence: "fallback",
	}
	if strings.TrimSpace(luaText) == "" {
		ir.HasScript = false
		return ir
	}

	// Layer 1: flat file-level tokens.
	effTypesSet := map[string]bool{}
	for _, et := range irEffectTypeTokens {
		if strings.Contains(luaText, et.tok) {
			effTypesSet[et.label] = true
		}
	}
	ir.EffectTypes = sortedKeys(effTypesSet)

	catsSet := map[string]bool{}
	for _, m := range irCategoryRE.FindAllStringSubmatch(luaText, -1) {
		if len(m) > 1 {
			catsSet[m[1]] = true
		}
	}
	ir.Categories = sortedKeys(catsSet)

	eventsSet := map[string]bool{}
	for _, m := range irSetCodeCallRE.FindAllStringSubmatch(luaText, -1) {
		if len(m) > 1 {
			for _, ev := range irEventRE.FindAllString(m[1], -1) {
				eventsSet[ev] = true
			}
		}
	}
	ir.TriggerEvents = sortedKeys(eventsSet)

	locsSet := map[string]bool{}
	for _, m := range irRangeCallRE.FindAllStringSubmatch(luaText, -1) {
		if len(m) > 1 {
			for _, loc := range irLocRE.FindAllString(m[1], -1) {
				locsSet[loc] = true
			}
		}
	}
	ir.ActivateLocations = sortedKeys(locsSet)

	ir.IsHandtrap = irClassicHandtraps[code] ||
		(locsSet["LOCATION_HAND"] && (effTypesSet["QUICK_O"] || effTypesSet["QUICK_F"] || eventsSet["EVENT_CHAINING"] || eventsSet["EVENT_FREE_CHAIN"]))
	ir.CanActFromHand = strings.Contains(luaText, "EFFECT_TRAP_ACT_IN_HAND") ||
		strings.Contains(luaText, "EFFECT_QP_ACT_IN_NTPHAND")
	ir.HasHOPT = irHOPTRE.MatchString(luaText)
	ir.HasOPD = strings.Contains(luaText, "EFFECT_COUNT_CODE_DUEL")

	locksSet := map[string]bool{}
	for _, lk := range irLockTokens {
		if strings.Contains(luaText, lk.tok) {
			locksSet[lk.label] = true
		}
	}
	ir.Locks = sortedKeys(locksSet)

	// LP cost extraction.
	if irHalfLPRE.MatchString(luaText) {
		ir.PaysHalfLP = true
	}
	for _, m := range irLPCostRE.FindAllStringSubmatch(luaText, -1) {
		if len(m) > 1 {
			if v, err := strconv.Atoi(m[1]); err == nil && v > ir.MaxLPCost {
				ir.MaxLPCost = v
			}
		}
	}

	// Bridge tags.
	bridgeSet := map[string]bool{}
	if eventsSet["EVENT_DESTROYED"] || catsSet["DESTROY"] {
		bridgeSet["DESTROY_TRIGGER"] = true
	}
	if locsSet["LOCATION_GRAVE"] && catsSet["SPECIAL_SUMMON"] {
		bridgeSet["GY_FLOATER"] = true
	}
	if (eventsSet["EVENT_REMOVE"] || locsSet["LOCATION_REMOVED"]) && (catsSet["SPECIAL_SUMMON"] || catsSet["TOHAND"] || catsSet["SEARCH"]) {
		bridgeSet["BANISH_FLOATER"] = true
	}
	if catsSet["SEARCH"] || catsSet["TOHAND"] {
		bridgeSet["DECK_SEARCHER"] = true
	}
	if catsSet["NEGATE"] || catsSet["DISABLE"] {
		bridgeSet["NEGATOR"] = true
	}
	if locksSet["CANNOT_SPECIAL_SUMMON"] {
		bridgeSet["EXTRA_DECK_LOCK"] = true
	}
	ir.BridgeTags = sortedKeys(bridgeSet)

	// Layer 2 & 3: extract Lua functions and CreateEffect..RegisterEffect blocks.
	funcs := extractLuaFunctions(luaText)
	effects, confidence := extractLuaEffectBlocks(luaText, funcs)
	ir.Effects = effects
	ir.ParseConfidence = confidence

	// Derived tactical flags (self-negate risk, removal scope, turn-lock HUD labels).
	ir.analyzeDerivedTactics(luaText, funcs)

	return ir
}

func extractLuaFunctions(luaText string) map[string]string {
	lines := strings.Split(luaText, "\n")
	funcs := make(map[string]string, 16)
	n := len(lines)
	for i := 0; i < n; {
		m := irFuncHeaderRE.FindStringSubmatch(lines[i])
		if len(m) < 2 {
			i++
			continue
		}
		fname := m[1]
		depth := 1
		var sb strings.Builder
		sb.WriteString(lines[i])
		sb.WriteByte('\n')
		i++
		for i < n && depth > 0 {
			raw := lines[i]
			stripped := raw
			if cIdx := strings.Index(stripped, "--"); cIdx >= 0 {
				stripped = stripped[:cIdx]
			}
			if strings.ContainsAny(stripped, `"'`) {
				stripped = irStringLitRE.ReplaceAllString(stripped, "")
			}
			depth += len(irOpenBlockRE.FindAllStringIndex(stripped, -1))
			depth -= len(irCloseBlockRE.FindAllStringIndex(stripped, -1))
			sb.WriteString(raw)
			sb.WriteByte('\n')
			i++
		}
		body := sb.String()
		funcs[fname] = body
		// Also alias s:foo <-> s.foo so SetOperation(s.foo) resolves either notation.
		if strings.Contains(fname, ":") {
			funcs[strings.ReplaceAll(fname, ":", ".")] = body
		}
	}
	return funcs
}

func extractLuaCostActions(body string) (actions []string, tags []string) {
	if body == "" {
		return nil, nil
	}
	actSet := map[string]bool{}
	tagSet := map[string]bool{}
	if strings.Contains(body, "Duel.SendtoGrave") {
		if strings.Contains(body, "LOCATION_DECK") {
			actSet["SEND_TO_GRAVE_FROM_DECK"] = true
			tagSet["GY_SETUP_COST"] = true
		}
		if strings.Contains(body, "LOCATION_HAND") {
			actSet["SEND_TO_GRAVE_FROM_HAND"] = true
			tagSet["GY_SETUP_COST"] = true
		}
		if strings.Contains(body, "LOCATION_ONFIELD") || strings.Contains(body, "LOCATION_MZONE") || strings.Contains(body, "LOCATION_SZONE") {
			actSet["SEND_TO_GRAVE_FROM_FIELD"] = true
		}
		if strings.Contains(body, "REASON_DISCARD") {
			actSet["DISCARD"] = true
		}
	}
	if strings.Contains(body, "REASON_DISCARD") {
		actSet["DISCARD"] = true
	}
	if strings.Contains(body, "DiscardHand") || strings.Contains(body, "DiscardDeck") {
		actSet["DISCARD"] = true
		if strings.Contains(body, "DiscardDeck") {
			tagSet["GY_SETUP_COST"] = true
		}
	}
	if strings.Contains(body, "Duel.Destroy") {
		actSet["DESTROY_HAND_OR_FIELD"] = true
		tagSet["DESTROY_SYNERGY_COST"] = true
	}
	if strings.Contains(body, "Duel.Release") {
		actSet["TRIBUTE"] = true
	}
	if strings.Contains(body, "Duel.Remove") {
		if strings.Contains(body, "LOCATION_GRAVE") {
			actSet["BANISH_FROM_GRAVE"] = true
		} else {
			actSet["BANISH"] = true
		}
	}
	if strings.Contains(body, "Duel.PayLPCost") || strings.Contains(body, "Duel.CheckLPCost") {
		actSet["PAY_LP"] = true
	}
	if strings.Contains(body, "RemoveOverlayCard") || strings.Contains(body, "CheckRemoveOverlayCard") {
		actSet["DETACH_XYZ"] = true
		tagSet["DETACH_COST"] = true
	}
	return sortedKeys(actSet), sortedKeys(tagSet)
}

func extractLuaOpActions(body string) []string {
	if body == "" {
		return nil
	}
	actSet := map[string]bool{}
	if strings.Contains(body, "Duel.SendtoHand") {
		if strings.Contains(body, "LOCATION_DECK") {
			actSet["SEARCH_DECK"] = true
		} else if strings.Contains(body, "LOCATION_ONFIELD") || strings.Contains(body, "LOCATION_MZONE") || strings.Contains(body, "LOCATION_SZONE") {
			actSet["BOUNCE"] = true
		} else {
			actSet["ADD_TO_HAND"] = true
		}
	}
	if strings.Contains(body, "Duel.SpecialSummon") {
		specific := false
		if strings.Contains(body, "LOCATION_DECK") {
			actSet["SPECIAL_SUMMON_FROM_DECK"] = true
			specific = true
		}
		if strings.Contains(body, "LOCATION_GRAVE") {
			actSet["SPECIAL_SUMMON_FROM_GRAVE"] = true
			specific = true
		}
		if strings.Contains(body, "LOCATION_HAND") {
			actSet["SPECIAL_SUMMON_FROM_HAND"] = true
			specific = true
		}
		if strings.Contains(body, "LOCATION_REMOVED") {
			actSet["SPECIAL_SUMMON_FROM_BANISHED"] = true
			specific = true
		}
		if !specific {
			actSet["SPECIAL_SUMMON"] = true
		}
	}
	if strings.Contains(body, "Duel.Destroy") {
		actSet["DESTROY"] = true
	}
	if strings.Contains(body, "Duel.SendtoGrave") {
		actSet["SEND_TO_GRAVE"] = true
	}
	if strings.Contains(body, "Duel.NegateActivation") {
		actSet["NEGATE_ACTIVATION"] = true
	}
	if strings.Contains(body, "Duel.NegateEffect") || strings.Contains(body, "Duel.NegateRelatedChain") || strings.Contains(body, "EFFECT_DISABLE") {
		actSet["NEGATE_EFFECT"] = true
	}
	if strings.Contains(body, "Duel.Draw") {
		actSet["DRAW"] = true
	}
	if strings.Contains(body, "Duel.Remove") {
		actSet["BANISH"] = true
	}
	if strings.Contains(body, "Duel.SSet") {
		actSet["SET_CARD"] = true
	}
	return sortedKeys(actSet)
}

// Match only a summon to the activating player's field. Treat unknown or
// mixed operations conservatively; the parser doesn't execute Lua helpers.
var irOwnSummon = regexp.MustCompile(`Duel\.SpecialSummon\s*\([^,]+,\s*0\s*,\s*tp\s*,\s*tp\s*,`)

func safeExtensionOperation(target, operation string, actions map[string]bool) bool {
	if len(actions) != 1 || !irOwnSummon.MatchString(operation) {
		return false
	}
	for _, token := range []string{"EFFECT_CANNOT_", "Duel.RegisterEffect", "Duel.PayLPCost", "Duel.Damage", "Duel.Release", "Duel.Discard", "Duel.SendtoDeck", "Duel.SendtoExtra", "REASON_COST", "Duel.SkipPhase"} {
		if strings.Contains(operation, token) || strings.Contains(target, token) {
			return false
		}
	}
	return true
}

func extractLuaEffectBlocks(luaText string, funcs map[string]string) ([]CardEffectIR, string) {
	matches := irCreateEffectRE.FindAllStringSubmatchIndex(luaText, -1)
	if len(matches) == 0 {
		return nil, "fallback"
	}
	effects := make([]CardEffectIR, 0, len(matches))
	byVar := make(map[string]CardEffectIR, len(matches))
	seenIDs := map[string]bool{}
	anyFull := false
	anyPartial := false

	for idx, loc := range matches {
		start := loc[0]
		varName := luaText[loc[2]:loc[3]]
		cloneSrc := ""
		if loc[4] >= 0 && loc[5] >= 0 {
			cloneSrc = luaText[loc[4]:loc[5]]
		}
		end := len(luaText)
		if idx+1 < len(matches) {
			end = matches[idx+1][0]
		}
		slice := luaText[start:end]
		regRe := regexp.MustCompile(`RegisterEffect\s*\(\s*` + regexp.QuoteMeta(varName) + `\b[^)]*\)`)
		block := slice
		if rm := regRe.FindStringIndex(slice); rm != nil {
			block = slice[:rm[1]]
		} else if len(block) > 1500 {
			block = block[:1500]
		}

		var base CardEffectIR
		isClone := false
		if cloneSrc != "" {
			if prev, ok := byVar[cloneSrc]; ok {
				base = prev
				isClone = true
			}
		}

		eid := varName
		if seenIDs[eid] {
			eid = fmt.Sprintf("%s_%d", varName, idx+1)
		}
		seenIDs[eid] = true

		effTypes := map[string]bool{}
		if isClone && !irSetTypeCallRE.MatchString(block) {
			for _, t := range base.EffectTypes {
				effTypes[t] = true
			}
		} else {
			for _, et := range irEffectTypeTokens {
				if strings.Contains(block, et.tok) {
					effTypes[et.label] = true
				}
			}
		}

		evCodes := map[string]bool{}
		lockCodes := map[string]bool{}
		setCodeMatches := irSetCodeCallRE.FindAllStringSubmatch(block, -1)
		if isClone && len(setCodeMatches) == 0 {
			for _, ev := range base.EventCodes {
				evCodes[ev] = true
			}
			for _, lk := range base.LockCodes {
				lockCodes[lk] = true
			}
		} else {
			for _, cm := range setCodeMatches {
				if len(cm) > 1 {
					for _, ev := range irEventRE.FindAllString(cm[1], -1) {
						evCodes[ev] = true
					}
					for _, lk := range irLockTokens {
						if strings.Contains(cm[1], lk.tok) {
							lockCodes[lk.label] = true
						}
					}
				}
			}
		}

		ranges := map[string]bool{}
		rangeMatches := irRangeCallRE.FindAllStringSubmatch(block, -1)
		if isClone && len(rangeMatches) == 0 {
			for _, r := range base.Ranges {
				ranges[r] = true
			}
		} else {
			for _, rm := range rangeMatches {
				if len(rm) > 1 {
					for _, l := range irLocRE.FindAllString(rm[1], -1) {
						ranges[l] = true
					}
				}
			}
		}

		cats := map[string]bool{}
		if isClone && !irSetCatCallRE.MatchString(block) {
			for _, c := range base.Categories {
				cats[c] = true
			}
		} else {
			for _, cm := range irCategoryRE.FindAllStringSubmatch(block, -1) {
				if len(cm) > 1 {
					cats[cm[1]] = true
				}
			}
		}

		targetSelf, targetOpp := base.TargetSelf, base.TargetOpp
		if tr := irTargetRangeRE.FindStringSubmatch(block); len(tr) >= 3 {
			sArg := strings.TrimSpace(tr[1])
			oArg := strings.TrimSpace(tr[2])
			targetSelf = sArg != "" && sArg != "0"
			targetOpp = oArg != "" && oArg != "0"
		}

		hasHOPT := (isClone && base.HasHOPT) || irHOPTRE.MatchString(block)
		hasOPD := (isClone && base.HasOPD) || strings.Contains(block, "EFFECT_COUNT_CODE_DUEL")

		hadFnRef := false
		resolvedAny := false
		resolveFn := func(setter string) (string, bool) {
			re := irSetterFnRE[setter]
			if re == nil {
				return "", false
			}
			m := re.FindStringSubmatch(block)
			if len(m) < 2 {
				return "", false
			}
			hadFnRef = true
			if body, ok := funcs[m[1]]; ok {
				resolvedAny = true
				return body, true
			}
			return m[1], true
		}

		battleCond := isClone && base.BattleCondition
		if condBody, hasCond := resolveFn("SetCondition"); hasCond {
			battleCond = irBattleCondRE.MatchString(condBody)
		} else if strings.Contains(block, "SetCondition") {
			battleCond = irBattleCondRE.MatchString(block)
		}

		var costActions, costTags []string
		if costBody, hasCost := resolveFn("SetCost"); hasCost {
			costActions, costTags = extractLuaCostActions(costBody)
		} else if isClone {
			costActions, costTags = base.CostActions, base.CostTags
		}

		opSet := map[string]bool{}
		tgBody, hasTg := resolveFn("SetTarget")
		opBody, hasOp := resolveFn("SetOperation")
		if !hasTg && !hasOp && isClone {
			for _, a := range base.OpActions {
				opSet[a] = true
			}
		} else {
			for _, a := range extractLuaOpActions(tgBody) {
				opSet[a] = true
			}
			for _, a := range extractLuaOpActions(opBody) {
				opSet[a] = true
			}
		}

		if opBody != "" || (!hadFnRef && (len(effTypes) > 0 || len(cats) > 0)) {
			anyFull = true
		} else if resolvedAny || len(effTypes) > 0 || len(cats) > 0 {
			anyPartial = true
		}

		eff := CardEffectIR{
			EffectID:        eid,
			FreeExtension:   !isClone && effTypes["IGNITION"] && cats["SPECIAL_SUMMON"] && !strings.Contains(block, "SetCost") && safeExtensionOperation(tgBody, opBody, opSet),
			EffectTypes:     sortedKeys(effTypes),
			EventCodes:      sortedKeys(evCodes),
			LockCodes:       sortedKeys(lockCodes),
			Ranges:          sortedKeys(ranges),
			Categories:      sortedKeys(cats),
			TargetSelf:      targetSelf,
			TargetOpp:       targetOpp,
			BattleCondition: battleCond,
			HasHOPT:         hasHOPT,
			HasOPD:          hasOPD,
			CostActions:     costActions,
			OpActions:       sortedKeys(opSet),
			CostTags:        costTags,
		}
		byVar[varName] = eff
		effects = append(effects, eff)
	}

	conf := "fallback"
	if anyFull {
		conf = "full"
	} else if anyPartial {
		conf = "partial"
	}
	return effects, conf
}

func (ir *CardIR) analyzeDerivedTactics(luaText string, funcs map[string]string) {
	// 1. Self-negate risk vs opponent-only negate.
	hasNegateOp := ir.HasCategory("NEGATE") || ir.HasOpAction("NEGATE_ACTIVATION") || ir.HasOpAction("NEGATE_EFFECT")
	if hasNegateOp {
		// Check whether every negate condition explicitly restricts to opponent (ep~=tp / rp~=tp / 1-tp).
		oppOnly := strings.Contains(luaText, "ep~=tp") ||
			strings.Contains(luaText, "rp~=tp") ||
			strings.Contains(luaText, "ep ~= tp") ||
			strings.Contains(luaText, "rp ~= tp") ||
			strings.Contains(luaText, "tp~=ep") ||
			strings.Contains(luaText, "tp~=rp") ||
			strings.Contains(luaText, "Duel.GetChainInfo(ev,CHAININFO_TRIGGERING_PLAYER)~=tp")
		ir.HasOppOnlyNegate = oppOnly
		if !oppOnly && (ir.HasCategory("NEGATE") || ir.HasOpAction("NEGATE_ACTIVATION") || ir.HasTriggerEvent("EVENT_CHAINING")) {
			ir.HasSelfNegateRisk = true
		}
	}

	// 2. Backrow-only vs Monster-only removal detection.
	hasRemoval := ir.HasCategory("DESTROY") || ir.HasCategory("REMOVE") || ir.HasCategory("TOHAND") || ir.HasOpAction("DESTROY") || ir.HasOpAction("BANISH") || ir.HasOpAction("BOUNCE")
	hasValueCat := ir.HasCategory("SPECIAL_SUMMON") || ir.HasCategory("SEARCH") || ir.HasCategory("DRAW")
	if hasRemoval && !hasValueCat {
		mentionsST := strings.Contains(luaText, "IsSpellTrap") ||
			strings.Contains(luaText, "TYPE_SPELL+TYPE_TRAP") ||
			strings.Contains(luaText, "TYPE_SPELL|TYPE_TRAP") ||
			(strings.Contains(luaText, "LOCATION_SZONE") && !strings.Contains(luaText, "LOCATION_MZONE") && !strings.Contains(luaText, "LOCATION_ONFIELD"))
		mentionsMon := strings.Contains(luaText, "IsMonster") ||
			strings.Contains(luaText, "TYPE_MONSTER") ||
			(strings.Contains(luaText, "LOCATION_MZONE") && !strings.Contains(luaText, "LOCATION_SZONE") && !strings.Contains(luaText, "LOCATION_ONFIELD"))
		mentionsDeckOrGY := strings.Contains(luaText, "LOCATION_DECK") || strings.Contains(luaText, "LOCATION_GRAVE")
		if mentionsST && !mentionsMon && !mentionsDeckOrGY {
			ir.HasBackrowOnlyRemoval = true
		}
		if mentionsMon && !mentionsST && !mentionsDeckOrGY {
			ir.HasMonsterOnlyRemoval = true
		}
	}

	// 3. Turn-lock HUD labels inferred from Lua EFFECT_CANNOT_* blocks.
	var lockLabels []string
	addLock := func(lbl string) {
		if lbl == "" {
			return
		}
		for _, cur := range lockLabels {
			if cur == lbl {
				return
			}
		}
		lockLabels = append(lockLabels, lbl)
	}

	// Only classify lingering player-applied locks (SetTargetRange(1,0) or RegisterEffect on tp)
	// vs pure floodgate locks applied to opponent (SetTargetRange(0,1)).
	hasSelfTargetRange := strings.Contains(luaText, "SetTargetRange(1,0)") || strings.Contains(luaText, "SetTargetRange(1, 0)")
	hasOppTargetRange := strings.Contains(luaText, "SetTargetRange(0,1)") || strings.Contains(luaText, "SetTargetRange(0, 1)")
	if hasOppTargetRange && !hasSelfTargetRange {
		ir.HasOpponentOnlyLock = true
	}

	if ir.HasLock("CANNOT_SPECIAL_SUMMON") && !ir.HasOpponentOnlyLock {
		// Inspect lock target/limit functions for attribute, race, or extra deck type restrictions.
		lockContext := luaText
		for name, body := range funcs {
			lowName := strings.ToLower(name)
			if strings.Contains(lowName, "splimit") || strings.Contains(lowName, "sumlimit") || strings.Contains(lowName, "limit") {
				lockContext += "\n" + body
			}
		}
		foundSpecific := false
		if strings.Contains(lockContext, "LOCATION_EXTRA") {
			for _, et := range irExtraTypeTokens {
				if strings.Contains(lockContext, et.tok) {
					addLock(et.label)
					foundSpecific = true
				}
			}
		}
		for _, at := range irAttrTokens {
			if strings.Contains(lockContext, at.tok) {
				addLock(at.label)
				foundSpecific = true
			}
		}
		for _, rt := range irRaceTokens {
			if strings.Contains(lockContext, rt.tok) {
				addLock(rt.label)
				foundSpecific = true
			}
		}
		if !foundSpecific {
			addLock("No Sp. Summon")
		}
	}
	if ir.HasLock("CANNOT_SUMMON") && !ir.HasOpponentOnlyLock && !ir.HasLock("CANNOT_SPECIAL_SUMMON") {
		addLock("No Normal Summon")
	}
	if ir.HasLock("CANNOT_BP") && !ir.HasOpponentOnlyLock {
		addLock("No Battle Phase")
	}
	if ir.HasLock("CANNOT_DRAW") && !ir.HasOpponentOnlyLock {
		addLock("No Draw")
	}
	ir.TurnLockLabels = lockLabels

	// 4. Hand-quick monster & self-summon classification (trainmymat interruptions.py: handtrap / s_invoque).
	for _, e := range ir.Effects {
		if !effectMatchesLocation(e.Ranges, LocHand) {
			continue
		}
		isQuick := sliceContainsStr(e.EffectTypes, "QUICK_O") || sliceContainsStr(e.EffectTypes, "QUICK_F")
		if !isQuick {
			continue
		}
		ir.HandQuickMonster = true
		ir.IsHandtrap = true
		if sliceContainsStr(e.Categories, "SPECIAL_SUMMON") || sliceContainsStr(e.OpActions, "SPECIAL_SUMMON") {
			ir.HandQuickSpSummons = true
		}
	}
}

// --- Query Helpers on *CardIR ---

func sliceContainsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func (ir *CardIR) HasCategory(cat string) bool {
	return ir != nil && sliceContainsStr(ir.Categories, cat)
}

func (ir *CardIR) HasLock(lock string) bool {
	return ir != nil && sliceContainsStr(ir.Locks, lock)
}

func (ir *CardIR) HasTriggerEvent(ev string) bool {
	return ir != nil && sliceContainsStr(ir.TriggerEvents, ev)
}

func (ir *CardIR) HasEffectType(et string) bool {
	return ir != nil && sliceContainsStr(ir.EffectTypes, et)
}

func (ir *CardIR) HasActivateLocation(loc string) bool {
	return ir != nil && sliceContainsStr(ir.ActivateLocations, loc)
}

func (ir *CardIR) HasCostAction(act string) bool {
	if ir == nil {
		return false
	}
	for _, e := range ir.Effects {
		if sliceContainsStr(e.CostActions, act) {
			return true
		}
	}
	return false
}

func (ir *CardIR) HasOpAction(act string) bool {
	if ir == nil {
		return false
	}
	for _, e := range ir.Effects {
		if sliceContainsStr(e.OpActions, act) {
			return true
		}
	}
	return false
}

func (ir *CardIR) HasBeneficialCost() bool {
	if ir == nil {
		return false
	}
	for _, e := range ir.Effects {
		for _, tag := range e.CostTags {
			if tag == "GY_SETUP_COST" || tag == "DESTROY_SYNERGY_COST" {
				return true
			}
		}
	}
	return false
}

// HasSummonValue reports whether the card has an on-Special-Summon trigger or search/draw payoff.
func (ir *CardIR) HasSummonValue() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	return ir.HasTriggerEvent("EVENT_SPSUMMON_SUCCESS") ||
		ir.HasCategory("SEARCH") ||
		ir.HasOpAction("SEARCH_DECK")
}

// HasNormalSummonValue reports whether the card triggers on Normal Summon.
func (ir *CardIR) HasNormalSummonValue() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	return ir.HasTriggerEvent("EVENT_SUMMON_SUCCESS")
}

// HasBanishTrigger reports whether the card has an "if/when banished" trigger or banished-zone activation.
func (ir *CardIR) HasBanishTrigger() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	return ir.HasTriggerEvent("EVENT_REMOVE") || ir.HasActivateLocation("LOCATION_REMOVED")
}

// LocksFurtherSummons reports whether an Extra Deck monster imposes a total Normal+Special Summon lock.
func (ir *CardIR) LocksFurtherSummons(isExtra bool) bool {
	if ir == nil || !ir.HasScript || !isExtra || ir.HasOpponentOnlyLock {
		return false
	}
	return ir.HasLock("CANNOT_SUMMON") && ir.HasLock("CANNOT_SPECIAL_SUMMON")
}

// IsReactiveDisruption reports whether the card has negate/disable or quick on-field disruption.
func (ir *CardIR) IsReactiveDisruption(loc uint32) bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	if ir.HasCategory("NEGATE") || ir.HasCategory("DISABLE") || ir.HasOpAction("NEGATE_ACTIVATION") || ir.HasOpAction("NEGATE_EFFECT") {
		return true
	}
	if (loc == LocMZone || loc == LocSZone) && (ir.HasEffectType("QUICK_O") || ir.HasEffectType("QUICK_F") || ir.HasEffectType("ACTIVATE")) {
		return ir.HasCategory("DESTROY") || ir.HasCategory("REMOVE") || ir.HasCategory("TOHAND") || ir.HasCategory("TODECK") || ir.HasOpAction("DESTROY") || ir.HasOpAction("BANISH") || ir.HasOpAction("BOUNCE")
	}
	return false
}

// IsPositiveTrigger reports whether the card provides search/draw/summon/set/foolish value without being a negate.
func (ir *CardIR) IsPositiveTrigger() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	if ir.HasCategory("NEGATE") || ir.HasOpAction("NEGATE_ACTIVATION") {
		return false
	}
	return ir.HasCategory("SEARCH") ||
		ir.HasCategory("TOHAND") ||
		ir.HasCategory("DRAW") ||
		ir.HasCategory("SPECIAL_SUMMON") ||
		ir.HasCategory("TOGRAVE") ||
		ir.HasOpAction("SEARCH_DECK") ||
		ir.HasOpAction("DRAW") ||
		ir.HasOpAction("SET_CARD")
}

// IsBeneficialYesNo reports whether answering YES on an optional trigger is generally beneficial
// (search/draw/set/banish-revive/summon without being a reactive negate or pure removal).
func (ir *CardIR) IsBeneficialYesNo() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	if ir.HasCategory("NEGATE") || ir.HasOpAction("NEGATE_ACTIVATION") {
		return false
	}
	if ir.HasBanishTrigger() && (ir.HasCategory("SPECIAL_SUMMON") || ir.HasOpAction("SPECIAL_SUMMON") || ir.HasOpAction("SPECIAL_SUMMON_FROM_BANISHED")) {
		return true
	}
	if ir.HasCategory("SEARCH") || ir.HasCategory("DRAW") || ir.HasOpAction("SEARCH_DECK") || ir.HasOpAction("DRAW") || ir.HasOpAction("SET_CARD") {
		return true
	}
	if (ir.HasCategory("SPECIAL_SUMMON") || ir.HasOpAction("SPECIAL_SUMMON")) && !ir.HasCategory("DESTROY") {
		return true
	}
	return false
}

// HasLiveDisruptionOrFloodgate reports whether a face-up monster on the field threatens
// an interactive quick disruption or floodgate lock.
func (ir *CardIR) HasLiveDisruptionOrFloodgate() bool {
	if ir == nil || !ir.HasScript {
		return false
	}
	if ir.FloodgateForce(LocMZone, false) > 0 || ir.InterruptForce(LocMZone, false, false, false) > 0 {
		return true
	}
	if ir.HasCategory("NEGATE") || ir.HasCategory("DISABLE") || ir.HasOpAction("NEGATE_ACTIVATION") || ir.HasOpAction("NEGATE_EFFECT") {
		return true
	}
	if ir.HasEffectType("QUICK_O") || ir.HasEffectType("QUICK_F") {
		return true
	}
	if ir.HasLock("CANNOT_ACTIVATE") || ir.HasLock("CANNOT_SPECIAL_SUMMON") || ir.HasLock("CANNOT_SUMMON") {
		return true
	}
	return false
}

func effectMatchesLocation(ranges []string, loc uint32) bool {
	for _, r := range ranges {
		switch r {
		case "LOCATION_HAND":
			if loc == LocHand {
				return true
			}
		case "LOCATION_MZONE", "LOCATION_MMZONE", "LOCATION_EMZONE":
			if loc == LocMZone {
				return true
			}
		case "LOCATION_SZONE", "LOCATION_STZONE", "LOCATION_FZONE", "LOCATION_PZONE":
			if loc == LocSZone {
				return true
			}
		case "LOCATION_ONFIELD":
			if loc == LocMZone || loc == LocSZone {
				return true
			}
		case "LOCATION_GRAVE":
			if loc == LocGrave {
				return true
			}
		case "LOCATION_REMOVED":
			if loc == LocRemoved {
				return true
			}
		}
	}
	return false
}

func effectDisruptionStrength(e CardEffectIR) float64 {
	for _, c := range e.Categories {
		if c == "NEGATE" || c == "DISABLE" || c == "DISABLE_SUMMON" {
			return 1.0
		}
	}
	for _, op := range e.OpActions {
		if op == "NEGATE_ACTIVATION" || op == "NEGATE_EFFECT" {
			return 1.0
		}
	}
	if sliceContainsStr(e.Categories, "SEARCH") {
		return 0
	}
	for _, c := range e.Categories {
		if c == "DESTROY" || c == "REMOVE" || c == "TODECK" || c == "TOHAND" || c == "CONTROL" {
			return 0.5
		}
	}
	for _, op := range e.OpActions {
		if op == "DESTROY" || op == "BANISH" || op == "BOUNCE" {
			return 0.5
		}
	}
	return 0
}

// InterruptForce returns the opponent-turn disruption strength of a card in (loc, facedown),
// ported from trainmymat-combo-solver's solver/bot/interruptions.py:
//   - 1.0 (ANNULE): negate / disable / summon-negate
//   - 0.5 (GENE):   destroy / banish / bounce / spin / steal (non-search)
//   - 0.0:          cannot interrupt from this zone/position during the opponent's turn
//
// In particular, Traps and Quick-Play Spells without hand-activation clauses have force > 0
// when Set in LocSZone (facedown=true) and 0 while sitting unset in LocHand.
func (ir *CardIR) InterruptForce(loc uint32, facedown bool, isTrap, isQuickPlay bool) float64 {
	if ir == nil || !ir.HasScript {
		return 0
	}
	var best float64
	for _, e := range ir.Effects {
		strength := effectDisruptionStrength(e)
		if strength <= best {
			continue
		}
		isQuick := sliceContainsStr(e.EffectTypes, "QUICK_O") || sliceContainsStr(e.EffectTypes, "QUICK_F")
		isAct := sliceContainsStr(e.EffectTypes, "ACTIVATE")
		playable := false
		switch loc {
		case LocSZone:
			if facedown {
				// Set Trap or Set Quick-Play Spell activates on opponent's turn.
				if (isTrap || isQuickPlay) && (isAct || (isTrap && isQuick && effectMatchesLocation(e.Ranges, LocSZone))) {
					playable = true
				}
			} else if isQuick && effectMatchesLocation(e.Ranges, LocSZone) {
				playable = true
			}
		case LocMZone:
			if !facedown && isQuick && effectMatchesLocation(e.Ranges, LocMZone) {
				playable = true
			}
		case LocHand:
			if isQuick && effectMatchesLocation(e.Ranges, LocHand) {
				playable = true
			} else if isAct && (isTrap || isQuickPlay) && ir.CanActFromHand {
				playable = true
			}
		case LocGrave, LocRemoved:
			if isQuick && effectMatchesLocation(e.Ranges, loc) {
				playable = true
			}
		}
		if playable {
			best = strength
		}
	}
	return best
}

// FloodgateForce returns the continuous opponent-restricting lock strength of a face-up card
// in (loc, facedown), ported from trainmymat-combo-solver's verrous analysis:
//   - 1.0 (VERROU):         one-sided opponent lock (TargetRange(0, 1))
//   - 0.5 (VERROU_PARTAGE): symmetric / shared floodgate (TargetRange(1, 1))
//   - 0.0:                  face-down, battle-phase-only lock, or not a field floodgate
func (ir *CardIR) FloodgateForce(loc uint32, facedown bool) float64 {
	if ir == nil || !ir.HasScript || facedown || (loc != LocMZone && loc != LocSZone) {
		return 0
	}
	var best float64
	for _, e := range ir.Effects {
		if e.BattleCondition || !effectMatchesLocation(e.Ranges, loc) || !e.TargetOpp {
			continue
		}
		if sliceContainsStr(e.EffectTypes, "ACTIVATE") ||
			sliceContainsStr(e.EffectTypes, "IGNITION") ||
			sliceContainsStr(e.EffectTypes, "QUICK_O") ||
			sliceContainsStr(e.EffectTypes, "QUICK_F") ||
			sliceContainsStr(e.EffectTypes, "TRIGGER_O") ||
			sliceContainsStr(e.EffectTypes, "TRIGGER_F") {
			continue
		}
		hasFloodgateCode := false
		for _, lk := range e.LockCodes {
			switch lk {
			case "CANNOT_ACTIVATE", "CANNOT_SPECIAL_SUMMON", "CANNOT_SUMMON", "CANNOT_TO_HAND", "DISABLE", "DISABLE_EFFECT":
				hasFloodgateCode = true
			}
		}
		if !hasFloodgateCode {
			continue
		}
		force := 0.5
		if !e.TargetSelf {
			force = 1.0
		}
		if force > best {
			best = force
		}
	}
	return best
}

// IsWastedOnField reports whether a monster is a hand-only disruption that loses its
// interruption value when Normal Summoned or Set onto the field (perdue_sur_le_terrain in trainmymat).
func (ir *CardIR) IsWastedOnField(isMonster bool) bool {
	if !isMonster || ir == nil {
		return false
	}
	if ir.Code == 27204311 { // Nibiru Special Summons itself onto the field.
		return false
	}
	if !ir.HasScript {
		return irClassicHandtraps[ir.Code]
	}
	return (ir.HandQuickMonster || irClassicHandtraps[ir.Code]) && !ir.HandQuickSpSummons
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
