package duel

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
)

const (
	// ComboLearnerVersion invalidates stale learned deck entries when solver rules change
	// (analogous to VERSION_DU_BOT in trainmymat-combo-solver/solver/bot/savoir.py).
	ComboLearnerVersion = 1

	maxCachedLearnedDecks   = 64
	maxActiveComboBookLines = 900
)

// LearnedDeckCombos stores discovered Turn-1 combo lines for a specific deck multiset signature.
type LearnedDeckCombos struct {
	Signature    string             `json:"signature"`
	DeckName     string             `json:"deck_name,omitempty"`
	Tier         string             `json:"tier"` // "quick" or "deep"
	HandsSampled int                `json:"hands_sampled"`
	UpdatedAt    string             `json:"updated_at"`
	Lines        []EdopbotComboLine `json:"lines"`
	Recoveries   []recoveryLine     `json:"recoveries,omitempty"`
}

// LearnedComboCache persists discovered combos across deck switches and client restarts.
type LearnedComboCache struct {
	Version int                          `json:"version"`
	Decks   map[string]LearnedDeckCombos `json:"decks"`
}

var (
	comboLearnerMu   sync.Mutex
	comboCachesByDir = map[string]*LearnedComboCache{}
	// Empty priority means every line fitted. A fresh process must rebuild
	// the runtime book once, even if an older dual-dialect file exists.
	activeBookPriority = map[string]string{}
	comboInFlightQuick = map[string]chan struct{}{}
	comboInFlightDeep  = map[string]bool{}
	comboBgWG          sync.WaitGroup
	comboBgSem         = make(chan struct{}, 1)
)

// DeckComboSignature computes an order-independent SHA-256 fingerprint of a deck's
// Main + Extra card multisets so switching decks or editing ratios triggers fresh combo discovery,
// while shuffling or re-sorting the same list hits the cache immediately.
func DeckComboSignature(deck *data.Deck) string {
	if deck == nil || len(deck.Main) == 0 {
		return ""
	}
	main := slices.Clone(deck.Main)
	extra := slices.Clone(deck.Extra)
	slices.Sort(main)
	slices.Sort(extra)

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "v%d|m:", ComboLearnerVersion)
	for _, code := range main {
		_, _ = fmt.Fprintf(h, "%d,", code)
	}
	_, _ = h.Write([]byte("|e:"))
	for _, code := range extra {
		_, _ = fmt.Fprintf(h, "%d,", code)
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:16])
}

func comboSignatureSeed(sig string) int64 {
	if len(sig) >= 16 {
		if raw, err := hex.DecodeString(sig[:16]); err == nil && len(raw) == 8 {
			v := int64(binary.LittleEndian.Uint64(raw))
			if v != 0 {
				return v
			}
		}
	}
	return 20261230
}

func canDiscoverDeckCombos(root string, core CoreKind, db *data.CardDB, deck *data.Deck) bool {
	root = strings.TrimSpace(root)
	if root == "" || db == nil || deck == nil || len(deck.Main) < 40 {
		return false
	}
	if data.HasRushCards(deck, db) {
		return false
	}
	return HasYGOProCore(root)
}

func learnedComboConfigDir(root, baseBookPath string) string {
	if envDir := strings.TrimSpace(os.Getenv("EDOPROMOD_COMBO_CACHE_DIR")); envDir != "" {
		return filepath.Clean(envDir)
	}
	if strings.TrimSpace(root) != "" {
		return filepath.Join(filepath.Clean(root), "config")
	}
	if strings.TrimSpace(baseBookPath) != "" {
		return filepath.Dir(filepath.Clean(baseBookPath))
	}
	return ""
}

func loadLearnedComboCacheLocked(cfgDir string) *LearnedComboCache {
	clean := filepath.Clean(cfgDir)
	if cached, ok := comboCachesByDir[clean]; ok && cached != nil {
		return cached
	}
	cachePath := filepath.Join(clean, "learned_combo_cache.json")
	out := &LearnedComboCache{
		Version: ComboLearnerVersion,
		Decks:   make(map[string]LearnedDeckCombos),
	}
	if raw, err := os.ReadFile(cachePath); err == nil && len(raw) > 0 {
		var parsed LearnedComboCache
		if jErr := json.Unmarshal(raw, &parsed); jErr == nil && parsed.Version == ComboLearnerVersion && parsed.Decks != nil {
			out.Decks = parsed.Decks
		}
	}
	comboCachesByDir[clean] = out
	return out
}

func pruneLearnedComboCacheLocked(cache *LearnedComboCache, keepSig string) {
	if cache == nil || len(cache.Decks) <= maxCachedLearnedDecks {
		return
	}
	type pair struct {
		sig string
		ts  string
	}
	items := make([]pair, 0, len(cache.Decks))
	for sig, entry := range cache.Decks {
		if sig == keepSig {
			continue
		}
		items = append(items, pair{sig: sig, ts: entry.UpdatedAt})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].ts < items[j].ts
	})
	removeCount := len(cache.Decks) - maxCachedLearnedDecks
	for i := 0; i < removeCount && i < len(items); i++ {
		delete(cache.Decks, items[i].sig)
	}
}

func writeJSONAtomic(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, wErr := tmp.Write(raw); wErr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return wErr
	}
	if cErr := tmp.Close(); cErr != nil {
		_ = os.Remove(tmpName)
		return cErr
	}
	if rErr := os.Rename(tmpName, path); rErr != nil {
		_ = os.Remove(tmpName)
		return rErr
	}
	return nil
}

func persistLearnedCacheAndActiveBookLocked(cfgDir, baseBookPath, prioritySig string, cache *LearnedComboCache) (string, error) {
	clean := filepath.Clean(cfgDir)
	pruneLearnedComboCacheLocked(cache, prioritySig)
	cachePath := filepath.Join(clean, "learned_combo_cache.json")
	if err := writeJSONAtomic(cachePath, cache); err != nil {
		return "", err
	}
	return writeActiveComboBookLocked(clean, baseBookPath, prioritySig, cache)
}

// EDOPBot compares the entire idle key, including the effect descriptor.
// Fold alternate encodings of each play before applying the runtime cap.
// A second encoding of a play isn't a second successful observation.
func runtimeComboLines(lines []EdopbotComboLine) []EdopbotComboLine {
	byKey := make(map[string]int, len(lines))
	var out []EdopbotComboLine
	for _, line := range lines {
		line.Actions = slices.Clone(line.Actions)
		for i, key := range line.Actions {
			line.Actions[i] = ConvertIdleKeyDialect(key, true)
		}
		key := strings.Join(line.Actions, ">")
		if i, exists := byKey[key]; exists {
			out[i].Hits = max(out[i].Hits, line.Hits)
			out[i].EndboardScore = max(out[i].EndboardScore, line.EndboardScore)
			continue
		}
		byKey[key] = len(out)
		out = append(out, line)
	}
	return out
}

func writeActiveComboBookLocked(cfgDir, baseBookPath, prioritySig string, cache *LearnedComboCache) (string, error) {
	var base *EdopbotComboBook
	if strings.TrimSpace(baseBookPath) != "" {
		if loaded, err := LoadEdopbotComboBook(baseBookPath); err == nil {
			base = loaded
		}
	}

	// Collect learned lines, ordering prioritySig first and most-recently-updated decks next.
	type deckItem struct {
		sig   string
		entry LearnedDeckCombos
	}
	var ordered []deckItem
	for sig, entry := range cache.Decks {
		if len(entry.Lines) == 0 {
			continue
		}
		ordered = append(ordered, deckItem{sig: sig, entry: entry})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if (ordered[i].sig == prioritySig) != (ordered[j].sig == prioritySig) {
			return ordered[i].sig == prioritySig
		}
		return ordered[i].entry.UpdatedAt > ordered[j].entry.UpdatedAt
	})

	combined := &EdopbotComboBook{Version: 1}
	if base != nil {
		combined.DeckName, combined.HandsSample = base.DeckName, base.HandsSample
		combined.Lines = runtimeComboLines(base.Lines)
	}
	var priorityLines []EdopbotComboLine
	for _, item := range ordered {
		lines := runtimeComboLines(item.entry.Lines)
		combined.DeckName += ", " + item.entry.DeckName
		combined.HandsSample += item.entry.HandsSampled
		combined.Lines = append(combined.Lines, lines...)
		if item.sig == prioritySig {
			priorityLines = lines
		}
	}
	// Merge once, passing the normalized book as the existing set so the
	// portable exporter's dual-dialect expansion does not run again.
	merged := MergeEdopbotComboBooks(combined, nil, 0)
	if len(merged.Lines) > maxActiveComboBookLines {
		// Guarantee the active deck's lines remain intact even when the global cap trims older entries.
		prioSigs := make(map[string]bool, len(priorityLines))
		for _, pl := range priorityLines {
			prioSigs[strings.Join(pl.Actions, ">")] = true
		}
		kept := make([]EdopbotComboLine, 0, maxActiveComboBookLines)
		for _, l := range merged.Lines {
			if prioSigs[strings.Join(l.Actions, ">")] {
				kept = append(kept, l)
			}
		}
		for _, l := range merged.Lines {
			if len(kept) >= maxActiveComboBookLines {
				break
			}
			if !prioSigs[strings.Join(l.Actions, ">")] {
				kept = append(kept, l)
			}
		}
		merged.Lines = kept[:min(len(kept), maxActiveComboBookLines)]
	} else {
		prioritySig = ""
	}

	activePath := filepath.Join(cfgDir, "active_combo_book.json")
	if err := writeJSONAtomic(activePath, merged); err != nil {
		return "", err
	}
	activeBookPriority[filepath.Clean(cfgDir)] = prioritySig
	return activePath, nil
}

// LookupLearnedDeckCombos returns the cached LearnedDeckCombos entry for deck under root, if any.
func LookupLearnedDeckCombos(root string, deck *data.Deck) (LearnedDeckCombos, bool) {
	sig := DeckComboSignature(deck)
	if sig == "" {
		return LearnedDeckCombos{}, false
	}
	cfgDir := learnedComboConfigDir(root, "")
	if cfgDir == "" {
		return LearnedDeckCombos{}, false
	}
	comboLearnerMu.Lock()
	defer comboLearnerMu.Unlock()
	cache := loadLearnedComboCacheLocked(cfgDir)
	entry, ok := cache.Decks[sig]
	return entry, ok
}

// Continuations are conditional on an earlier board. Keep them separate
// from the sidecar's opening book, where they would look like fresh starters.
func saveRecoveries(root, signature string, lines []recoveryLine) {
	dir := learnedComboConfigDir(root, "")
	if dir == "" || signature == "" {
		return
	}
	comboLearnerMu.Lock()
	defer comboLearnerMu.Unlock()
	cache := loadLearnedComboCacheLocked(dir)
	entry, ok := cache.Decks[signature]
	if !ok {
		return
	}
	for _, line := range lines {
		next := []recoveryLine{line}
		for _, old := range entry.Recoveries {
			if !slices.Equal(old.Prefix, line.Prefix) || !slices.Equal(old.Responses, line.Responses) {
				next = append(next, old)
			}
			if len(next) == 16 {
				break
			}
		}
		entry.Recoveries = next
	}
	cache.Decks[signature] = entry
	_ = writeJSONAtomic(filepath.Join(dir, "learned_combo_cache.json"), cache)
}

// ClearLearnedComboCache clears the in-memory learned combo cache (used by tests or resets).
func ClearLearnedComboCache() {
	comboLearnerMu.Lock()
	comboCachesByDir = map[string]*LearnedComboCache{}
	activeBookPriority = map[string]string{}
	comboLearnerMu.Unlock()
}

// WaitIdleComboLearner waits until all background combo-enrichment workers complete or ctx expires.
func WaitIdleComboLearner(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		comboBgWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// EnsureDeckComboBook automatically discovers and caches Turn-1 combo lines whenever EDOPBot
// switches to an unseen deck, returning the path to an active merged combo_book.json for -combo-book.
//
// Stage 1 runs a fast bounded discovery pass (<= 1.3s) on unseen decks so even the very first duel
// benefits immediately; Stage 2 enriches the deck in the background with deeper hands and riposte checks.
func EnsureDeckComboBook(
	ctx context.Context,
	root string,
	core CoreKind,
	db *data.CardDB,
	deck *data.Deck,
	baseBookPath string,
	onLog func(string),
) string {
	if !canDiscoverDeckCombos(root, core, db, deck) {
		return baseBookPath
	}
	sig := DeckComboSignature(deck)
	cfgDir := learnedComboConfigDir(root, baseBookPath)
	if sig == "" || cfgDir == "" {
		return baseBookPath
	}
	if baseBookPath == "" {
		p := ResolveEdopbotPaths(root, nil)
		baseBookPath = p.ComboBookPath
	}

	flightKey := filepath.Clean(cfgDir) + "|" + sig
	comboLearnerMu.Lock()
	cache := loadLearnedComboCacheLocked(cfgDir)
	if entry, ok := cache.Decks[sig]; ok {
		activePath := filepath.Join(filepath.Clean(cfgDir), "active_combo_book.json")
		priority, current := activeBookPriority[filepath.Clean(cfgDir)]
		if _, stErr := os.Stat(activePath); stErr != nil || !current || priority != "" && priority != sig {
			if p, wErr := writeActiveComboBookLocked(filepath.Clean(cfgDir), baseBookPath, sig, cache); wErr == nil {
				activePath = p
			} else {
				activePath = baseBookPath
			}
		}
		needDeep := entry.Tier != "deep"
		comboLearnerMu.Unlock()
		if needDeep {
			scheduleDeepDeckEnrichment(root, core, db, deck.Clone(), baseBookPath, onLog)
		}
		return activePath
	}
	if waitCh, busy := comboInFlightQuick[flightKey]; busy {
		comboLearnerMu.Unlock()
		select {
		case <-waitCh:
		case <-ctx.Done():
			return baseBookPath
		}
		comboLearnerMu.Lock()
		defer comboLearnerMu.Unlock()
		activePath := filepath.Join(filepath.Clean(cfgDir), "active_combo_book.json")
		if _, stErr := os.Stat(activePath); stErr == nil {
			return activePath
		}
		return baseBookPath
	}
	waitCh := make(chan struct{})
	comboInFlightQuick[flightKey] = waitCh
	comboLearnerMu.Unlock()

	defer func() {
		comboLearnerMu.Lock()
		delete(comboInFlightQuick, flightKey)
		close(waitCh)
		comboLearnerMu.Unlock()
	}()

	deckLabel := strings.TrimSpace(deck.Name)
	if deckLabel == "" {
		deckLabel = "custom-" + sig[:8]
	}

	// Stage 1: fast bounded discovery pass (<= 1.3s) so Game 1 gets opening lines immediately.
	quickBudget := 1300 * time.Millisecond
	if dl, ok := ctx.Deadline(); ok {
		if rem := time.Until(dl) - 4*time.Second; rem < quickBudget {
			quickBudget = rem
		}
	}
	var lines []EdopbotComboLine
	handsSampled := 0
	if quickBudget >= 250*time.Millisecond {
		quickCtx, cancel := context.WithTimeout(ctx, quickBudget)
		cb, err := CompileDeckComboBook(quickCtx, root, db, deck, ComboBookCompileOptions{
			DeckName:      deckLabel,
			Core:          core,
			Hands:         5,
			MaxRuns:       20,
			HandTimeout:   260 * time.Millisecond,
			RiposteWeight: 0,
			Seed:          comboSignatureSeed(sig),
		})
		cancel()
		if err == nil && cb != nil {
			lines = cb.Lines
			handsSampled = cb.HandsSample
		}
	}

	comboLearnerMu.Lock()
	cache = loadLearnedComboCacheLocked(cfgDir)
	entry := LearnedDeckCombos{
		Signature:    sig,
		DeckName:     deckLabel,
		Tier:         "quick",
		HandsSampled: handsSampled,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
		Lines:        lines,
	}
	// Don't overwrite if a deep worker finished concurrently.
	if existing, exists := cache.Decks[sig]; !exists || existing.Tier != "deep" {
		cache.Decks[sig] = entry
	}
	activePath, err := persistLearnedCacheAndActiveBookLocked(cfgDir, baseBookPath, sig, cache)
	comboLearnerMu.Unlock()

	if onLog != nil && len(lines) > 0 {
		onLog(fmt.Sprintf("[edopbot] Discovered %d Turn-1 combo lines for %s", len(lines), deckLabel))
	}

	// Stage 2: schedule deeper riposte-confirmed background discovery for rematches and future duels.
	scheduleDeepDeckEnrichment(root, core, db, deck.Clone(), baseBookPath, onLog)

	if err != nil || activePath == "" {
		return baseBookPath
	}
	return activePath
}

// PrewarmDeckCombosAsync triggers non-blocking background combo discovery as soon as a new deck
// is selected in the Solo UI or auto-built by edopbot.exe during handshake.
func PrewarmDeckCombosAsync(root string, core CoreKind, db *data.CardDB, deck *data.Deck) {
	if !canDiscoverDeckCombos(root, core, db, deck) {
		return
	}
	paths := ResolveEdopbotPaths(root, nil)
	scheduleDeepDeckEnrichment(root, core, db, deck.Clone(), paths.ComboBookPath, nil)
}

func scheduleDeepDeckEnrichment(
	root string,
	core CoreKind,
	db *data.CardDB,
	deck *data.Deck,
	baseBookPath string,
	onLog func(string),
) {
	if os.Getenv("EDOPROMOD_DISABLE_ASYNC_COMBO_LEARNER") == "1" {
		return
	}
	if !canDiscoverDeckCombos(root, core, db, deck) {
		return
	}
	sig := DeckComboSignature(deck)
	cfgDir := learnedComboConfigDir(root, baseBookPath)
	if sig == "" || cfgDir == "" {
		return
	}
	flightKey := filepath.Clean(cfgDir) + "|" + sig

	comboLearnerMu.Lock()
	cache := loadLearnedComboCacheLocked(cfgDir)
	if existing, ok := cache.Decks[sig]; ok && existing.Tier == "deep" {
		comboLearnerMu.Unlock()
		return
	}
	if comboInFlightDeep[flightKey] {
		comboLearnerMu.Unlock()
		return
	}
	comboInFlightDeep[flightKey] = true
	comboBgWG.Add(1)
	comboLearnerMu.Unlock()

	go func() {
		defer func() {
			comboLearnerMu.Lock()
			delete(comboInFlightDeep, flightKey)
			comboLearnerMu.Unlock()
			comboBgWG.Done()
		}()

		comboBgSem <- struct{}{}
		defer func() { <-comboBgSem }()

		comboLearnerMu.Lock()
		c := loadLearnedComboCacheLocked(cfgDir)
		if ex, ok := c.Decks[sig]; ok && ex.Tier == "deep" {
			comboLearnerMu.Unlock()
			return
		}
		prev := c.Decks[sig]
		comboLearnerMu.Unlock()

		deckLabel := strings.TrimSpace(deck.Name)
		if deckLabel == "" {
			deckLabel = "custom-" + sig[:8]
		}
		if baseBookPath == "" {
			baseBookPath = ResolveEdopbotPaths(root, nil).ComboBookPath
		}

		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		cb, err := CompileDeckComboBook(ctx, root, db, deck, ComboBookCompileOptions{
			DeckName:      deckLabel,
			Core:          core,
			Hands:         10,
			MaxRuns:       28,
			HandTimeout:   450 * time.Millisecond,
			RiposteWeight: 0.35,
			RipostePool:   []uint32{CardAshBlossom, CardImpermanence, CardEffectVeiler, CardNibiru},
			Seed:          comboSignatureSeed(sig) ^ 0x5bd1e995,
		})
		cancel()
		if err != nil || cb == nil {
			return
		}

		// Merge quick + deep lines for this deck so nothing discovered in Stage 1 is lost.
		// The portable merger expands incoming lines into both dialects.
		// Supply one observation per play, even if the compiler emitted both.
		cb.Lines = runtimeComboLines(cb.Lines)
		combined := MergeEdopbotComboBooks(
			&EdopbotComboBook{Version: 1, DeckName: deckLabel, HandsSample: prev.HandsSampled, Lines: prev.Lines},
			cb,
			64,
		)

		comboLearnerMu.Lock()
		c = loadLearnedComboCacheLocked(cfgDir)
		c.Decks[sig] = LearnedDeckCombos{
			Recoveries:   c.Decks[sig].Recoveries,
			Signature:    sig,
			DeckName:     deckLabel,
			Tier:         "deep",
			HandsSampled: combined.HandsSample,
			UpdatedAt:    time.Now().UTC().Format(time.RFC3339),
			Lines:        combined.Lines,
		}
		_, _ = persistLearnedCacheAndActiveBookLocked(cfgDir, baseBookPath, sig, c)
		comboLearnerMu.Unlock()

		if onLog != nil && len(combined.Lines) > len(prev.Lines) {
			onLog("[edopbot] Learned " + strconv.Itoa(len(combined.Lines)) + " deep combo lines for " + deckLabel)
		}
	}()
}
