package duel

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
)

// EdopbotComboLine matches edopbot's data/combo_book.json line schema.
type EdopbotComboLine struct {
	RequiredCards []uint32 `json:"required_cards,omitempty"`
	Actions       []string `json:"actions"`
	EndboardScore float64  `json:"endboard_score"`
	Hits          int      `json:"hits"`
}

// EdopbotComboBook matches edopbot's data/combo_book.json top-level schema.
type EdopbotComboBook struct {
	Version     int                `json:"version"`
	GeneratedAt string             `json:"generated_at,omitempty"`
	DeckName    string             `json:"deck_name,omitempty"`
	HandsSample int                `json:"hands_sampled,omitempty"`
	Lines       []EdopbotComboLine `json:"lines"`
}

// ComboBookCompileOptions configures trainmymat-style Turn-1 opening book compilation.
type ComboBookCompileOptions struct {
	DeckName      string
	Core          CoreKind
	Hands         int
	MaxRuns       int
	HandTimeout   time.Duration
	RiposteWeight float64  // Weight in [0, 1] for opponent hand-trap confirmation (trainmymat _confirmer)
	RiposteTrap   uint32   // Defaults to Ash Blossom (14558127) when RiposteWeight > 0
	RipostePool   []uint32 // Rotate one interruption per sampled hand when provided.
	MaxLines      int
	Seed          int64
}

// LoadEdopbotComboBook reads an edopbot combo_book.json file from disk.
func LoadEdopbotComboBook(path string) (*EdopbotComboBook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cb EdopbotComboBook
	if err := json.Unmarshal(raw, &cb); err != nil {
		return nil, fmt.Errorf("parse combo_book %q: %w", path, err)
	}
	if cb.Version <= 0 {
		cb.Version = 1
	}
	return &cb, nil
}

// SaveEdopbotComboBook writes an EdopbotComboBook to disk as formatted JSON.
func SaveEdopbotComboBook(path string, cb *EdopbotComboBook) error {
	if cb == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cb, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// IdleActionKeys returns the canonical Main Phase 1 idle action keys ("idle:<cat>:<code>:<loc>:<seq>:<desc>")
// recorded along a solved ComboLine.
func (l ComboLine) IdleActionKeys() []string {
	var keys []string
	for _, c := range l.path {
		if c.idleKey != "" && c.step.Player == 0 {
			keys = append(keys, c.idleKey)
		}
	}
	return keys
}

// ConvertIdleKeyDialect translates an "idle:5:<code>:<loc>:<seq>:<desc>" activation key between
// EDOPro 64-bit card string descriptors ((cardID << 20) | idx) and Classic YGOPro / Fluorohydride
// 32-bit card string descriptors ((cardID << 4) | idx). System string IDs (< 65536, e.g. 0 or 1160)
// and non-activation idle keys are preserved unchanged.
func ConvertIdleKeyDialect(key string, toYGOPro bool) string {
	if !strings.HasPrefix(key, "idle:5:") {
		return key
	}
	parts := strings.Split(key, ":")
	if len(parts) != 6 {
		return key
	}
	code64, err1 := strconv.ParseUint(parts[2], 10, 32)
	desc64, err2 := strconv.ParseUint(parts[5], 10, 64)
	if err1 != nil || err2 != nil || desc64 < 65536 {
		return key
	}
	if toYGOPro {
		// EDOPro 64-bit card string ID: (cardID << 20) | idx (where idx in 0..15).
		if desc64 >= (1<<20) && (desc64>>20) >= 1000 {
			cardID := desc64 >> 20
			idx := desc64 & 0xFFFFF
			if idx < 16 {
				ygoproDesc := (cardID << 4) | idx
				return fmt.Sprintf("idle:5:%s:%s:%s:%d", parts[2], parts[3], parts[4], ygoproDesc)
			}
		}
		return key
	}
	// Classic YGOPro 32-bit card string ID: (cardID << 4) | idx -> EDOPro 64-bit (cardID << 20) | idx.
	if desc64 < (1 << 20) {
		// Small passcode (< 65536, e.g. 2511 Labrynth Cooclock -> 40176).
		cardID := desc64 >> 4
		idx := desc64 & 0xF
		if cardID > 0 && (cardID == code64 || cardID >= 1000) {
			edoproDesc := (cardID << 20) | idx
			return fmt.Sprintf("idle:5:%s:%s:%s:%d", parts[2], parts[3], parts[4], edoproDesc)
		}
		return key
	}
	// Standard passcode (>= 65536) in 32-bit YGOPro fits below (100000000 << 4) = 1.6e9,
	// whereas EDOPro 64-bit for any passcode >= 2000 is >= (2000 << 20) = 2.097e9.
	if desc64 < (100000000<<4) && ((desc64>>4) == code64 || (desc64>>20) < 1600) {
		cardID := desc64 >> 4
		idx := desc64 & 0xF
		if cardID >= 1000 {
			edoproDesc := (cardID << 20) | idx
			return fmt.Sprintf("idle:5:%s:%s:%s:%d", parts[2], parts[3], parts[4], edoproDesc)
		}
	}
	return key
}

// ExpandComboLineDualDialect emits both EDOPro (64-bit desc) and Classic YGOPro (32-bit desc)
// variants of a ComboLine when any idle:5 action carries a card-specific string descriptor,
// ensuring edopbot's exact-string ComboBook lookup matches under both -protocol edopro and -protocol ygopro.
func ExpandComboLineDualDialect(line EdopbotComboLine) []EdopbotComboLine {
	if len(line.Actions) == 0 {
		return nil
	}
	edoActions := make([]string, len(line.Actions))
	ygoActions := make([]string, len(line.Actions))
	differs := false
	for i, act := range line.Actions {
		edoActions[i] = ConvertIdleKeyDialect(act, false)
		ygoActions[i] = ConvertIdleKeyDialect(act, true)
		if edoActions[i] != ygoActions[i] {
			differs = true
		}
	}
	edoLine := EdopbotComboLine{
		RequiredCards: slices.Clone(line.RequiredCards),
		Actions:       edoActions,
		EndboardScore: line.EndboardScore,
		Hits:          max(1, line.Hits),
	}
	if !differs {
		return []EdopbotComboLine{edoLine}
	}
	ygoLine := EdopbotComboLine{
		RequiredCards: slices.Clone(line.RequiredCards),
		Actions:       ygoActions,
		EndboardScore: line.EndboardScore,
		Hits:          max(1, line.Hits),
	}
	return []EdopbotComboLine{edoLine, ygoLine}
}

// MergeEdopbotComboBooks merges lines from src into dst, expanding every line to support both
// EDOPro and Fluorohydride/YGOPro dialects, deduplicating identical action sequences,
// intersecting minimal required starter subsets, and sorting by EndboardScore then Hits.
func MergeEdopbotComboBooks(dst, src *EdopbotComboBook, maxLines int) *EdopbotComboBook {
	var allSrc []EdopbotComboLine
	hands := 0
	var names []string
	addName := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			n := strings.TrimSpace(part)
			if n != "" && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	if dst != nil {
		hands += dst.HandsSample
		addName(dst.DeckName)
		// Preserve existing book lines as-is without force-translating legacy pre-v1.18 lines across dialects.
		allSrc = append(allSrc, dst.Lines...)
	}
	if src != nil {
		hands += src.HandsSample
		addName(src.DeckName)
		for _, l := range src.Lines {
			allSrc = append(allSrc, ExpandComboLineDualDialect(l)...)
		}
	}

	bySig := make(map[string]EdopbotComboLine, len(allSrc))
	for _, l := range allSrc {
		if len(l.Actions) < 2 || l.EndboardScore < 5.0 {
			continue
		}
		sig := strings.Join(l.Actions, ">")
		if existing, ok := bySig[sig]; ok {
			if l.EndboardScore > existing.EndboardScore {
				existing.EndboardScore = l.EndboardScore
			}
			existing.Hits += max(1, l.Hits)
			existing.RequiredCards = intersectStarterMultiset(existing.RequiredCards, l.RequiredCards, l.Actions)
			bySig[sig] = existing
		} else {
			l.RequiredCards = minimalPlayedHandCards(l.RequiredCards, l.Actions)
			if l.Hits <= 0 {
				l.Hits = 1
			}
			bySig[sig] = l
		}
	}

	merged := make([]EdopbotComboLine, 0, len(bySig))
	for _, l := range bySig {
		merged = append(merged, l)
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].EndboardScore != merged[j].EndboardScore {
			return merged[i].EndboardScore > merged[j].EndboardScore
		}
		if merged[i].Hits != merged[j].Hits {
			return merged[i].Hits > merged[j].Hits
		}
		return strings.Join(merged[i].Actions, ">") < strings.Join(merged[j].Actions, ">")
	})
	if maxLines > 0 && len(merged) > maxLines {
		merged = merged[:maxLines]
	}

	return &EdopbotComboBook{
		Version:     1,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		DeckName:    strings.Join(names, ", "),
		HandsSample: hands,
		Lines:       merged,
	}
}

func minimalPlayedHandCards(openingHand []uint32, actions []string) []uint32 {
	if len(openingHand) == 0 {
		return nil
	}
	played := map[uint32]int{}
	for _, act := range actions {
		parts := strings.Split(act, ":")
		if len(parts) < 4 || parts[0] != "idle" {
			continue
		}
		code64, err1 := strconv.ParseUint(parts[2], 10, 32)
		loc64, err2 := strconv.ParseUint(parts[3], 10, 32)
		if err1 != nil || err2 != nil || code64 == 0 {
			continue
		}
		if uint32(loc64) == LocHand && played[uint32(code64)] == 0 {
			played[uint32(code64)] = 1
		}
	}
	if len(played) == 0 {
		out := slices.Clone(openingHand)
		slices.Sort(out)
		return out
	}
	handCounts := map[uint32]int{}
	for _, c := range openingHand {
		if c != 0 {
			handCounts[c]++
		}
	}
	var out []uint32
	for code, need := range played {
		take := min(need, handCounts[code])
		for i := 0; i < take; i++ {
			out = append(out, code)
		}
	}
	if len(out) == 0 {
		out = slices.Clone(openingHand)
	}
	slices.Sort(out)
	return out
}

func intersectStarterMultiset(a, b []uint32, actions []string) []uint32 {
	minA := minimalPlayedHandCards(a, actions)
	minB := minimalPlayedHandCards(b, actions)
	if len(minA) == 0 {
		return minB
	}
	if len(minB) == 0 {
		return minA
	}
	cntB := map[uint32]int{}
	for _, c := range minB {
		cntB[c]++
	}
	var out []uint32
	for _, c := range minA {
		if cntB[c] > 0 {
			out = append(out, c)
			cntB[c]--
		}
	}
	if len(out) == 0 {
		return minA
	}
	slices.Sort(out)
	return out
}

// Only credit a recovery to a line that followed the same sequence up to
// the interruption. The solver may find a completely different best opener.
func interruptedScore(keys []string, lines []ComboLine, trap uint32) (int, bool) {
	for _, line := range lines {
		if !line.Interrupted {
			continue
		}
		n := 0
		for _, c := range line.path {
			if c.step.Player == 1 && c.step.CardCode == trap {
				if n > 0 {
					return line.Score, true
				}
				break
			}
			if c.step.Player != 0 || c.idleKey == "" {
				continue
			}
			if n >= len(keys) || c.idleKey != keys[n] {
				break
			}
			n++
		}
	}
	return 0, false
}

// CompileDeckComboBook discovers Turn-1 combo lines for deck using our trainmymat-inspired
// state-equivalence-merging explorer, floodgate/interruption/handtrap-retention evaluation,
// and optional opponent hand-trap riposte confirmation (_confirmer in trainmymat/solver/bot/recherche.py).
func CompileDeckComboBook(ctx context.Context, root string, db *data.CardDB, deck *data.Deck, opts ComboBookCompileOptions) (*EdopbotComboBook, error) {
	if deck == nil || len(deck.Main) < 5 {
		return nil, fmt.Errorf("compile combo book: deck requires at least 5 Main Deck cards")
	}
	core := NormalizeCoreKind(opts.Core)
	if opts.Hands <= 0 {
		opts.Hands = 20
	}
	if opts.MaxRuns <= 0 {
		opts.MaxRuns = 64
	}
	if opts.HandTimeout <= 0 {
		opts.HandTimeout = 2500 * time.Millisecond
	}
	if opts.Seed == 0 {
		opts.Seed = 20261230
	}
	if opts.RiposteWeight > 0 && opts.RiposteTrap == 0 {
		opts.RiposteTrap = CardAshBlossom
	}
	deckName := strings.TrimSpace(opts.DeckName)
	if deckName == "" {
		deckName = strings.TrimSpace(deck.Name)
	}
	if deckName == "" {
		deckName = "compiled"
	}

	flags, _, _ := SoloFormatDuelRules("ocg")
	dummyOpp := deck.Clone()
	if len(dummyOpp.Main) < 40 {
		for len(dummyOpp.Main) < 40 {
			dummyOpp.Main = append(dummyOpp.Main, deck.Main[len(dummyOpp.Main)%len(deck.Main)])
		}
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var rawLines []EdopbotComboLine

	for h := 0; h < opts.Hands && ctx.Err() == nil; h++ {
		deal0 := deck.Clone()
		rng.Shuffle(len(deal0.Main), func(i, j int) {
			deal0.Main[i], deal0.Main[j] = deal0.Main[j], deal0.Main[i]
		})
		var seed [32]byte
		for off := 0; off < 32; off += 8 {
			binary.LittleEndian.PutUint64(seed[off:off+8], rng.Uint64())
		}
		snap := handTestSnapshot{
			seed:      seed,
			coreKind:  core,
			db:        db,
			flags:     flags,
			startLP:   8000,
			startHand: 5,
			deckName:  deckName,
			deal0:     deal0,
			baseDeal1: dummyOpp.Clone(),
			deal1:     dummyOpp.Clone(),
		}

		res, err := searchOpening(ctx, root, snap, ComboOptions{Goal: ComboBoard}, opts.MaxRuns, opts.HandTimeout)
		if err != nil || res == nil || len(res.Lines) == 0 {
			continue
		}

		// Optional riposte confirmation (trainmymat _confirmer): evaluate against an injected hand trap
		// on the exact same deal & seed so lines resilient to interruption rank higher.
		var interrupted []ComboLine
		trap := opts.RiposteTrap
		if len(opts.RipostePool) > 0 {
			trap = opts.RipostePool[h%len(opts.RipostePool)]
		}
		if opts.RiposteWeight > 0 && db != nil && db.Cards[trap] != nil {
			trapSnap := snap
			trapSnap.injectedOpp = []uint32{trap}
			trapSnap.deal1 = PrepareDeckWithStartingHandForce(snap.baseDeal1, trapSnap.injectedOpp, false, true)
			if trapRes, tErr := searchOpening(ctx, root, trapSnap, ComboOptions{Goal: ComboBoard, HandTrap: trap}, max(16, opts.MaxRuns/2), opts.HandTimeout); tErr == nil && trapRes != nil {
				interrupted = trapRes.Lines
			}
		}

		// Record up to the top 2 distinct endboard lines from this opening hand.
		// Accept either >= 4 Main Phase idle actions, or 2-3 idle actions that resolved
		// multi-step search/summon sub-prompts (>= 4 visible decisions) to a >= 20.0 calibrated board,
		// so midrange/rogue decks learn real combos while trivial "Set 1 card + pass" lines are ignored.
		limit := min(2, len(res.Lines))
		for idx := 0; idx < limit; idx++ {
			line := res.Lines[idx]
			keys := line.IdleActionKeys()
			if len(keys) < 2 || (len(keys) < 4 && len(line.indices) < 4) {
				continue
			}
			rawScore := float64(line.Score)
			if score, ok := interruptedScore(keys, interrupted, trap); ok {
				w := math.Max(0, math.Min(1, opts.RiposteWeight))
				rawScore = (1-w)*rawScore + w*float64(score)
			}
			normScore := math.Round(math.Min(38.5, rawScore*0.44-0.12*float64(len(keys)))*100) / 100
			if normScore < 20.0 {
				continue
			}
			rawLines = append(rawLines, EdopbotComboLine{
				RequiredCards: minimalPlayedHandCards(res.Opening, keys),
				Actions:       keys,
				EndboardScore: normScore,
				Hits:          1,
			})
		}
	}

	compiled := &EdopbotComboBook{
		Version:     1,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		DeckName:    deckName,
		HandsSample: opts.Hands,
		Lines:       rawLines,
	}
	return MergeEdopbotComboBooks(nil, compiled, opts.MaxLines), nil
}
