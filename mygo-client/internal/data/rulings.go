package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	DefaultYGOResourcesBaseURL = "https://db.ygoresources.com"
	KonamiCardFAQURLFmt        = "https://www.db.yugioh-card.com/yugiohdb/faq_search.action?ope=4&cid=%d"
	KonamiQAURLFmt             = "https://www.db.yugioh-card.com/yugiohdb/faq_search.action?fid=%d&ope=5&request_locale=ja"
	RulingSourceLabel          = "Konami Official Card Database via YGOResources"

	rulingIndexTTL        = 24 * time.Hour
	rulingEntryTTL        = 10 * time.Minute
	rulingMaxConcurrency  = 6
	rulingDefaultMaxQAs   = 6
	rulingHTTPTimeout     = 6 * time.Second
	rulingMaxResponseSize = 8 << 20
)

var cardTokenRe = regexp.MustCompile(`<<\s*(\d+)\s*>>`)

// RulingCardRef identifies a card referenced by an official ruling or Q&A.
type RulingCardRef struct {
	CID      int
	Name     string
	Passcode uint32
}

// RulingFAQEntry is a single bullet point in a card's official OCG FAQ notes.
type RulingFAQEntry struct {
	TextEN string
	TextJA string
}

// Display returns the localized FAQ bullet text with clean fallback.
func (e RulingFAQEntry) Display(lang string) string {
	if IsJapaneseLang(lang) {
		if s := strings.TrimSpace(e.TextJA); s != "" {
			return s
		}
		return strings.TrimSpace(e.TextEN)
	}
	if s := strings.TrimSpace(e.TextEN); s != "" {
		return s
	}
	return strings.TrimSpace(e.TextJA)
}

// RulingFAQGroup groups official FAQ notes by effect index ("0"=general, "1"=①, etc.).
type RulingFAQGroup struct {
	EffectKey string
	Entries   []RulingFAQEntry
}

// RulingQA represents a single official Konami Q&A entry retrieved via YGOResources.
type RulingQA struct {
	ID             int
	Title          string
	Question       string
	Answer         string
	Date           string
	Tags           []string
	CardCIDs       []int
	MentionedCards []RulingCardRef
	OfficialURL    string
	MirrorURL      string
	Locale         string // "en" or "ja"
}

// CardRulings aggregates live official OCG FAQ notes and Q&As for a single card.
type CardRulings struct {
	Passcode     uint32
	CID          int
	CardName     string
	OfficialURL  string
	MirrorURL    string
	SourceLabel  string
	FAQDateEN    string
	FAQDateJA    string
	FAQGroups    []RulingFAQGroup
	QAIndex      []int
	TotalQACount int
	QAs          []RulingQA
	FetchedAt    time.Time
	Warnings     []string
}

// InteractionRulings aggregates official Q&As that specifically cover two cards together.
type InteractionRulings struct {
	CardA             RulingCardRef
	CardB             RulingCardRef
	Strategy          string // "exact_card_intersection" or "no_direct_intersection"
	IntersectionCount int
	QAs               []RulingQA
	SourceLabel       string
	FetchedAt         time.Time
	Warnings          []string
}

// CardQAIndexEntry holds the official Q&A IDs listed for one card CID.
type CardQAIndexEntry struct {
	CID   int
	QAIDs []int
}

// QASelectionResult is the output of SelectRelevantQAIDs.
type QASelectionResult struct {
	IDs                  []int
	Strategy             string
	CandidatePoolSize    int
	IntersectionPoolSize int
}

// SelectRelevantQAIDs selects the most relevant official Q&A IDs across one or more cards.
// Adapted from Duel Compass's selectRelevantQaIds intersection ranking strategy:
//   - Single card: newest official Q&As (descending ID) up to maxCandidates.
//   - Multiple cards: exact intersection of all cards' qaIndex sets (descending ID),
//     never fabricating unrelated rulings when no direct intersection exists.
func SelectRelevantQAIDs(entries []CardQAIndexEntry, maxCandidates int) QASelectionResult {
	if maxCandidates <= 0 {
		maxCandidates = rulingDefaultMaxQAs
	}
	clean := make([]CardQAIndexEntry, 0, len(entries))
	for _, e := range entries {
		if e.CID <= 0 || len(e.QAIDs) == 0 {
			continue
		}
		clean = append(clean, CardQAIndexEntry{
			CID:   e.CID,
			QAIDs: uniqueSortedDescInts(e.QAIDs),
		})
	}
	if len(clean) == 0 {
		return QASelectionResult{Strategy: "no_card_qa_indexes"}
	}
	if len(clean) == 1 {
		pool := clean[0].QAIDs
		out := pool
		if len(out) > maxCandidates {
			out = out[:maxCandidates]
		}
		return QASelectionResult{
			IDs:               out,
			Strategy:          "bounded_single_card_qa_index",
			CandidatePoolSize: len(pool),
		}
	}

	counts := make(map[int]int, 64)
	for _, e := range clean {
		for _, qaID := range e.QAIDs {
			counts[qaID]++
		}
	}
	needed := len(clean)
	var intersect []int
	for qaID, cnt := range counts {
		if cnt == needed {
			intersect = append(intersect, qaID)
		}
	}
	sort.Slice(intersect, func(i, j int) bool { return intersect[i] > intersect[j] })
	if len(intersect) == 0 {
		return QASelectionResult{
			Strategy:             "no_direct_intersection",
			CandidatePoolSize:    len(counts),
			IntersectionPoolSize: 0,
		}
	}
	out := intersect
	if len(out) > maxCandidates {
		out = out[:maxCandidates]
	}
	return QASelectionResult{
		IDs:                  out,
		Strategy:             "exact_card_intersection",
		CandidatePoolSize:    len(counts),
		IntersectionPoolSize: len(intersect),
	}
}

func uniqueSortedDescInts(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

// NormalizeRulingName folds case, whitespace, and CJK/Latin punctuation for reliable
// card-name to Konami CID matching (adapted from Duel Compass ruling-evidence.mjs).
func NormalizeRulingName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		// Fold full-width ASCII variants (FF01..FF5E) to standard ASCII.
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

type ygoResourcesCardPayload struct {
	CardID   int                               `json:"cardId"`
	CardData map[string]ygoResourcesCardLocale `json:"cardData"`
	FAQData  *ygoResourcesFAQData              `json:"faqData"`
	QAIndex  []int                             `json:"qaIndex"`
}

type ygoResourcesCardLocale struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type ygoResourcesFAQData struct {
	Entries map[string][]map[string]string `json:"entries"`
	Meta    map[string]struct {
		Date string `json:"date"`
	} `json:"meta"`
}

type ygoResourcesQAPayload struct {
	Cards  []int                           `json:"cards"`
	Tags   []string                        `json:"tags"`
	QAData map[string]ygoResourcesQALocale `json:"qaData"`
}

type ygoResourcesQALocale struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	ThisSrc  struct {
		Date string `json:"date"`
	} `json:"thisSrc"`
}

type cachedCardPayload struct {
	payload   *ygoResourcesCardPayload
	fetchedAt time.Time
}

type cachedQAPayload struct {
	payload   *ygoResourcesQAPayload
	fetchedAt time.Time
}

type rulingInflightCall struct {
	done     chan struct{}
	err      error
	canceled bool
}

// RulingClient fetches and caches live Official OCG Rulings and Q&As from YGOResources.
type RulingClient struct {
	baseURL  string
	cacheDir string
	client   *http.Client

	mu            sync.Mutex
	nameIdxEN     map[string][]int
	cidToNameEN   map[int]string
	idxENLoadedAt time.Time
	nameIdxJA     map[string][]int
	cidToNameJA   map[int]string
	idxJALoadedAt time.Time

	cardCache map[int]*cachedCardPayload
	qaCache   map[int]*cachedQAPayload
	inflight  map[string]*rulingInflightCall
}

// NewRulingClient creates a RulingClient rooted at the EDOProMod asset root.
func NewRulingClient(root string) *RulingClient {
	cacheDir := ""
	if strings.TrimSpace(root) != "" {
		cacheDir = filepath.Join(root, "cache", "rulings")
	}
	return &RulingClient{
		baseURL:   DefaultYGOResourcesBaseURL,
		cacheDir:  cacheDir,
		client:    &http.Client{Timeout: rulingHTTPTimeout},
		cardCache: make(map[int]*cachedCardPayload),
		qaCache:   make(map[int]*cachedQAPayload),
		inflight:  make(map[string]*rulingInflightCall),
	}
}

// NewRulingClientWithOptions creates a RulingClient with a custom base URL and HTTP client (for tests).
func NewRulingClientWithOptions(baseURL, cacheDir string, httpClient *http.Client) *RulingClient {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultYGOResourcesBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: rulingHTTPTimeout}
	}
	return &RulingClient{
		baseURL:   strings.TrimRight(baseURL, "/"),
		cacheDir:  cacheDir,
		client:    httpClient,
		cardCache: make(map[int]*cachedCardPayload),
		qaCache:   make(map[int]*cachedQAPayload),
		inflight:  make(map[string]*rulingInflightCall),
	}
}

// FetchCardRulings retrieves official OCG FAQ notes and Q&As for a local Card.
func (rc *RulingClient) FetchCardRulings(ctx context.Context, db *CardDB, card *Card, lang string, maxQAs int) (*CardRulings, error) {
	if rc == nil {
		return nil, errors.New("ruling client not initialized")
	}
	if card == nil {
		return nil, errors.New("no card selected")
	}
	if maxQAs <= 0 {
		maxQAs = rulingDefaultMaxQAs
	}

	cid, err := rc.ResolveCardCID(ctx, db, card)
	if err != nil {
		return nil, err
	}

	payload, err := rc.fetchCardPayload(ctx, cid)
	if err != nil {
		return nil, err
	}

	nameEN, nameJA := rc.snapshotCIDNames()
	dbByNormName := buildDBNormNameMap(db)

	cardName := card.DisplayName(lang)
	if cardName == "" {
		cardName = card.Name
	}

	out := &CardRulings{
		Passcode:     card.ID,
		CID:          cid,
		CardName:     cardName,
		OfficialURL:  fmt.Sprintf(KonamiCardFAQURLFmt, cid),
		MirrorURL:    fmt.Sprintf("%s/data/card/%d", rc.baseURL, cid),
		SourceLabel:  RulingSourceLabel,
		QAIndex:      uniqueSortedDescInts(payload.QAIndex),
		TotalQACount: len(uniqueSortedDescInts(payload.QAIndex)),
		FetchedAt:    time.Now(),
	}

	if payload.FAQData != nil {
		if m, ok := payload.FAQData.Meta["en"]; ok {
			out.FAQDateEN = m.Date
		}
		if m, ok := payload.FAQData.Meta["ja"]; ok {
			out.FAQDateJA = m.Date
		}
		keys := make([]string, 0, len(payload.FAQData.Entries))
		for k := range payload.FAQData.Entries {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			ai, erri := strconv.Atoi(keys[i])
			aj, errj := strconv.Atoi(keys[j])
			if erri == nil && errj == nil {
				return ai < aj
			}
			return keys[i] < keys[j]
		})
		for _, k := range keys {
			rawEntries := payload.FAQData.Entries[k]
			if len(rawEntries) == 0 {
				continue
			}
			grp := RulingFAQGroup{EffectKey: k}
			for _, row := range rawEntries {
				enText, _ := rc.replaceCardTokens(row["en"], "en", nameEN, nameJA, dbByNormName)
				jaText, _ := rc.replaceCardTokens(row["ja"], "ja", nameEN, nameJA, dbByNormName)
				if strings.TrimSpace(enText) == "" && strings.TrimSpace(jaText) == "" {
					continue
				}
				grp.Entries = append(grp.Entries, RulingFAQEntry{
					TextEN: strings.TrimSpace(enText),
					TextJA: strings.TrimSpace(jaText),
				})
			}
			if len(grp.Entries) > 0 {
				out.FAQGroups = append(out.FAQGroups, grp)
			}
		}
	}

	sel := SelectRelevantQAIDs([]CardQAIndexEntry{{CID: cid, QAIDs: out.QAIndex}}, maxQAs)
	if len(sel.IDs) > 0 {
		qas, warns := rc.fetchQAsConcurrent(ctx, sel.IDs, lang, nameEN, nameJA, dbByNormName)
		out.QAs = qas
		out.Warnings = append(out.Warnings, warns...)
	}

	return out, nil
}

// FetchInteractionRulings finds official Konami Q&As that cover the exact interaction
// between cardA and cardB (via intersection of their official qaIndex lists).
func (rc *RulingClient) FetchInteractionRulings(ctx context.Context, db *CardDB, cardA, cardB *Card, lang string, maxQAs int) (*InteractionRulings, error) {
	if rc == nil {
		return nil, errors.New("ruling client not initialized")
	}
	if cardA == nil || cardB == nil {
		return nil, errors.New("two cards are required to check interaction rulings")
	}
	if maxQAs <= 0 {
		maxQAs = rulingDefaultMaxQAs
	}

	cidA, err := rc.ResolveCardCID(ctx, db, cardA)
	if err != nil {
		return nil, fmt.Errorf("could not resolve %s: %w", cardA.Name, err)
	}
	cidB, err := rc.ResolveCardCID(ctx, db, cardB)
	if err != nil {
		return nil, fmt.Errorf("could not resolve %s: %w", cardB.Name, err)
	}

	var payA, payB *ygoResourcesCardPayload
	var errA, errB error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		payA, errA = rc.fetchCardPayload(ctx, cidA)
	}()
	go func() {
		defer wg.Done()
		payB, errB = rc.fetchCardPayload(ctx, cidB)
	}()
	wg.Wait()
	if errA != nil {
		return nil, errA
	}
	if errB != nil {
		return nil, errB
	}

	sel := SelectRelevantQAIDs([]CardQAIndexEntry{
		{CID: cidA, QAIDs: payA.QAIndex},
		{CID: cidB, QAIDs: payB.QAIndex},
	}, maxQAs)

	nameEN, nameJA := rc.snapshotCIDNames()
	dbByNormName := buildDBNormNameMap(db)

	res := &InteractionRulings{
		CardA:             RulingCardRef{CID: cidA, Name: cardA.DisplayName(lang), Passcode: cardA.ID},
		CardB:             RulingCardRef{CID: cidB, Name: cardB.DisplayName(lang), Passcode: cardB.ID},
		Strategy:          sel.Strategy,
		IntersectionCount: sel.IntersectionPoolSize,
		SourceLabel:       RulingSourceLabel,
		FetchedAt:         time.Now(),
	}
	if len(sel.IDs) > 0 {
		qas, warns := rc.fetchQAsConcurrent(ctx, sel.IDs, lang, nameEN, nameJA, dbByNormName)
		res.QAs = qas
		res.Warnings = append(res.Warnings, warns...)
	}
	return res, nil
}

// ResolveCardCID maps a local cards.cdb Card to its official Konami Database CID.
func (rc *RulingClient) ResolveCardCID(ctx context.Context, db *CardDB, card *Card) (int, error) {
	if card == nil {
		return 0, errors.New("nil card")
	}

	// Collect candidate names (canonical print + current print, EN first then JA).
	var enNames, jaNames []string
	addUnique := func(dst *[]string, s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		for _, cur := range *dst {
			if cur == s {
				return
			}
		}
		*dst = append(*dst, s)
	}
	if db != nil && card.Alias != 0 {
		if base := db.Cards[card.CanonicalID()]; base != nil {
			addUnique(&enNames, base.NameEN)
			addUnique(&enNames, base.Name)
			addUnique(&jaNames, base.NameJA)
		}
	}
	addUnique(&enNames, card.NameEN)
	addUnique(&enNames, card.Name)
	addUnique(&jaNames, card.NameJA)

	if len(enNames) > 0 {
		if err := rc.ensureNameIndex(ctx, "en"); err == nil {
			rc.mu.Lock()
			for _, name := range enNames {
				if cids := rc.nameIdxEN[NormalizeRulingName(name)]; len(cids) > 0 {
					cid := cids[0]
					rc.mu.Unlock()
					return cid, nil
				}
			}
			rc.mu.Unlock()
		}
	}

	if len(jaNames) > 0 {
		if err := rc.ensureNameIndex(ctx, "ja"); err == nil {
			rc.mu.Lock()
			for _, name := range jaNames {
				if cids := rc.nameIdxJA[NormalizeRulingName(name)]; len(cids) > 0 {
					cid := cids[0]
					rc.mu.Unlock()
					return cid, nil
				}
			}
			rc.mu.Unlock()
		}
	}

	return 0, fmt.Errorf("no official Konami DB mapping found for %q", card.Name)
}

func (rc *RulingClient) ensureNameIndex(ctx context.Context, locale string) (retErr error) {
	for {
		now := time.Now()
		rc.mu.Lock()
		if locale == "en" && len(rc.nameIdxEN) > 0 && now.Sub(rc.idxENLoadedAt) < rulingIndexTTL {
			rc.mu.Unlock()
			return nil
		}
		if locale == "ja" && len(rc.nameIdxJA) > 0 && now.Sub(rc.idxJALoadedAt) < rulingIndexTTL {
			rc.mu.Unlock()
			return nil
		}
		key := "idx:" + locale
		if call, ok := rc.inflight[key]; ok {
			rc.mu.Unlock()
			select {
			case <-call.done:
				if call.err != nil {
					if call.canceled && ctx.Err() == nil {
						continue
					}
					return call.err
				}
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		call := &rulingInflightCall{done: make(chan struct{})}
		rc.inflight[key] = call
		rc.mu.Unlock()

		defer func() {
			call.err = retErr
			call.canceled = retErr != nil && ctx.Err() != nil
			rc.mu.Lock()
			delete(rc.inflight, key)
			close(call.done)
			rc.mu.Unlock()
		}()
		break
	}

	var raw []byte
	var err error
	diskPath := ""
	if rc.cacheDir != "" {
		diskPath = filepath.Join(rc.cacheDir, fmt.Sprintf("idx_%s.json", locale))
		if info, statErr := os.Stat(diskPath); statErr == nil && time.Since(info.ModTime()) < rulingIndexTTL {
			if data, readErr := os.ReadFile(diskPath); readErr == nil && len(data) > 2 {
				raw = data
			}
		}
	}
	if len(raw) == 0 {
		raw, err = rc.httpGet(ctx, fmt.Sprintf("%s/data/idx/card/name/%s", rc.baseURL, locale))
		if err != nil {
			// Offline fallback: accept stale disk cache if present.
			if diskPath != "" {
				if data, readErr := os.ReadFile(diskPath); readErr == nil && len(data) > 2 {
					raw = data
					err = nil
				}
			}
		} else if diskPath != "" {
			_ = os.MkdirAll(rc.cacheDir, 0o755)
			_ = writeFileAtomic(diskPath, raw, 0o644)
		}
	}
	if err != nil {
		return err
	}

	var decoded map[string][]int
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return fmt.Errorf("parse %s name index: %w", locale, err)
	}

	normIdx := make(map[string][]int, len(decoded))
	cidToName := make(map[int]string, len(decoded))
	for name, cids := range decoded {
		if len(cids) == 0 {
			continue
		}
		nk := NormalizeRulingName(name)
		if nk != "" {
			if _, exists := normIdx[nk]; !exists {
				normIdx[nk] = cids
			}
		}
		for _, cid := range cids {
			if _, exists := cidToName[cid]; !exists {
				cidToName[cid] = name
			}
		}
	}

	rc.mu.Lock()
	if locale == "en" {
		rc.nameIdxEN = normIdx
		rc.cidToNameEN = cidToName
		rc.idxENLoadedAt = time.Now()
	} else {
		rc.nameIdxJA = normIdx
		rc.cidToNameJA = cidToName
		rc.idxJALoadedAt = time.Now()
	}
	rc.mu.Unlock()
	return nil
}

func (rc *RulingClient) fetchCardPayload(ctx context.Context, cid int) (*ygoResourcesCardPayload, error) {
	rc.mu.Lock()
	if entry, ok := rc.cardCache[cid]; ok && time.Since(entry.fetchedAt) < rulingEntryTTL {
		rc.mu.Unlock()
		return entry.payload, nil
	}
	rc.mu.Unlock()

	diskPath := ""
	if rc.cacheDir != "" {
		diskPath = filepath.Join(rc.cacheDir, fmt.Sprintf("card_%d.json", cid))
	}

	raw, err := rc.httpGet(ctx, fmt.Sprintf("%s/data/card/%d", rc.baseURL, cid))
	if err != nil {
		if diskPath != "" {
			if cached, readErr := os.ReadFile(diskPath); readErr == nil && len(cached) > 2 {
				raw = cached
				err = nil
			}
		}
	} else if diskPath != "" {
		_ = os.MkdirAll(rc.cacheDir, 0o755)
		_ = writeFileAtomic(diskPath, raw, 0o644)
	}
	if err != nil {
		return nil, err
	}

	var p ygoResourcesCardPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parse card rulings #%d: %w", cid, err)
	}
	if p.CardID == 0 {
		p.CardID = cid
	}

	rc.mu.Lock()
	rc.cardCache[cid] = &cachedCardPayload{payload: &p, fetchedAt: time.Now()}
	rc.mu.Unlock()
	return &p, nil
}

func (rc *RulingClient) fetchQAPayload(ctx context.Context, qaID int) (*ygoResourcesQAPayload, error) {
	rc.mu.Lock()
	if entry, ok := rc.qaCache[qaID]; ok && time.Since(entry.fetchedAt) < rulingEntryTTL {
		rc.mu.Unlock()
		return entry.payload, nil
	}
	rc.mu.Unlock()

	diskPath := ""
	if rc.cacheDir != "" {
		diskPath = filepath.Join(rc.cacheDir, fmt.Sprintf("qa_%d.json", qaID))
	}

	raw, err := rc.httpGet(ctx, fmt.Sprintf("%s/data/qa/%d", rc.baseURL, qaID))
	if err != nil {
		if diskPath != "" {
			if cached, readErr := os.ReadFile(diskPath); readErr == nil && len(cached) > 2 {
				raw = cached
				err = nil
			}
		}
	} else if diskPath != "" {
		_ = os.MkdirAll(rc.cacheDir, 0o755)
		_ = writeFileAtomic(diskPath, raw, 0o644)
	}
	if err != nil {
		return nil, err
	}

	var p ygoResourcesQAPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parse qa #%d: %w", qaID, err)
	}

	rc.mu.Lock()
	rc.qaCache[qaID] = &cachedQAPayload{payload: &p, fetchedAt: time.Now()}
	rc.mu.Unlock()
	return &p, nil
}

func (rc *RulingClient) fetchQAsConcurrent(
	ctx context.Context,
	qaIDs []int,
	lang string,
	nameEN, nameJA map[int]string,
	dbByNormName map[string]uint32,
) ([]RulingQA, []string) {
	results := make([]*RulingQA, len(qaIDs))
	warns := make([]string, len(qaIDs))
	sem := make(chan struct{}, rulingMaxConcurrency)
	var wg sync.WaitGroup

	for i, qaID := range qaIDs {
		idx := i
		id := qaID
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			payload, err := rc.fetchQAPayload(ctx, id)
			if err != nil {
				warns[idx] = fmt.Sprintf("qa_%d_fetch_failed", id)
				return
			}
			qa := rc.normalizeQA(id, payload, lang, nameEN, nameJA, dbByNormName)
			if qa != nil {
				results[idx] = qa
			}
		}()
	}
	wg.Wait()

	out := make([]RulingQA, 0, len(qaIDs))
	for _, r := range results {
		if r != nil {
			out = append(out, *r)
		}
	}
	var cleanWarns []string
	for _, w := range warns {
		if w != "" {
			cleanWarns = append(cleanWarns, w)
		}
	}
	return out, cleanWarns
}

func (rc *RulingClient) normalizeQA(
	qaID int,
	payload *ygoResourcesQAPayload,
	lang string,
	nameEN, nameJA map[int]string,
	dbByNormName map[string]uint32,
) *RulingQA {
	if payload == nil || len(payload.QAData) == 0 {
		return nil
	}
	preferJA := IsJapaneseLang(lang)
	var chosen ygoResourcesQALocale
	chosenLocale := ""
	if preferJA {
		if v, ok := payload.QAData["ja"]; ok && (v.Question != "" || v.Answer != "") {
			chosen = v
			chosenLocale = "ja"
		} else if v, ok := payload.QAData["en"]; ok && (v.Question != "" || v.Answer != "") {
			chosen = v
			chosenLocale = "en"
		}
	} else {
		if v, ok := payload.QAData["en"]; ok && (v.Question != "" || v.Answer != "") {
			chosen = v
			chosenLocale = "en"
		} else if v, ok := payload.QAData["ja"]; ok && (v.Question != "" || v.Answer != "") {
			chosen = v
			chosenLocale = "ja"
		}
	}
	if chosenLocale == "" {
		for loc, v := range payload.QAData {
			if v.Question != "" || v.Answer != "" {
				chosen = v
				chosenLocale = loc
				break
			}
		}
	}
	if chosenLocale == "" {
		return nil
	}

	title, refsT := rc.replaceCardTokens(chosen.Title, chosenLocale, nameEN, nameJA, dbByNormName)
	question, refsQ := rc.replaceCardTokens(chosen.Question, chosenLocale, nameEN, nameJA, dbByNormName)
	answer, refsA := rc.replaceCardTokens(chosen.Answer, chosenLocale, nameEN, nameJA, dbByNormName)

	// Merge unique mentioned card references from text + payload.Cards.
	refMap := make(map[int]RulingCardRef, len(payload.Cards)+4)
	var refOrder []int
	addRef := func(ref RulingCardRef) {
		if ref.CID <= 0 {
			return
		}
		if _, exists := refMap[ref.CID]; exists {
			return
		}
		refMap[ref.CID] = ref
		refOrder = append(refOrder, ref.CID)
	}
	for _, r := range refsT {
		addRef(r)
	}
	for _, r := range refsQ {
		addRef(r)
	}
	for _, r := range refsA {
		addRef(r)
	}
	for _, cid := range payload.Cards {
		addRef(rc.lookupCardRef(cid, chosenLocale, nameEN, nameJA, dbByNormName))
	}
	refs := make([]RulingCardRef, 0, len(refOrder))
	for _, cid := range refOrder {
		refs = append(refs, refMap[cid])
	}

	tags := make([]string, 0, len(payload.Tags))
	for _, t := range payload.Tags {
		t = strings.TrimSpace(strings.TrimPrefix(t, "k:"))
		if t != "" {
			tags = append(tags, t)
		}
	}

	return &RulingQA{
		ID:             qaID,
		Title:          strings.TrimSpace(title),
		Question:       strings.TrimSpace(question),
		Answer:         strings.TrimSpace(answer),
		Date:           strings.TrimSpace(chosen.ThisSrc.Date),
		Tags:           tags,
		CardCIDs:       append([]int(nil), payload.Cards...),
		MentionedCards: refs,
		OfficialURL:    fmt.Sprintf(KonamiQAURLFmt, qaID),
		MirrorURL:      fmt.Sprintf("%s/data/qa/%d", rc.baseURL, qaID),
		Locale:         chosenLocale,
	}
}

func (rc *RulingClient) lookupCardRef(
	cid int,
	locale string,
	nameEN, nameJA map[int]string,
	dbByNormName map[string]uint32,
) RulingCardRef {
	name := ""
	if locale == "ja" {
		if s := nameJA[cid]; s != "" {
			name = s
		} else if s := nameEN[cid]; s != "" {
			name = s
		}
	} else {
		if s := nameEN[cid]; s != "" {
			name = s
		} else if s := nameJA[cid]; s != "" {
			name = s
		}
	}
	if name == "" {
		name = fmt.Sprintf("Card #%d", cid)
	}
	var passcode uint32
	if dbByNormName != nil {
		if en := nameEN[cid]; en != "" {
			passcode = dbByNormName[NormalizeRulingName(en)]
		}
		if passcode == 0 {
			if ja := nameJA[cid]; ja != "" {
				passcode = dbByNormName[NormalizeRulingName(ja)]
			}
		}
	}
	return RulingCardRef{CID: cid, Name: name, Passcode: passcode}
}

func (rc *RulingClient) replaceCardTokens(
	text, locale string,
	nameEN, nameJA map[int]string,
	dbByNormName map[string]uint32,
) (string, []RulingCardRef) {
	if text == "" {
		return "", nil
	}
	var refs []RulingCardRef
	seen := make(map[int]bool)
	replaced := cardTokenRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := cardTokenRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		cid, err := strconv.Atoi(sub[1])
		if err != nil || cid <= 0 {
			return match
		}
		ref := rc.lookupCardRef(cid, locale, nameEN, nameJA, dbByNormName)
		if !seen[cid] {
			seen[cid] = true
			refs = append(refs, ref)
		}
		return ref.Name
	})
	return replaced, refs
}

func (rc *RulingClient) snapshotCIDNames() (map[int]string, map[int]string) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.cidToNameEN, rc.cidToNameJA
}

func buildDBNormNameMap(db *CardDB) map[string]uint32 {
	if db == nil {
		return nil
	}
	out := make(map[string]uint32, len(db.Sorted)*2)
	for _, c := range db.Sorted {
		if c == nil || c.Alias != 0 {
			continue
		}
		if k := NormalizeRulingName(c.NameEN); k != "" {
			if _, ok := out[k]; !ok {
				out[k] = c.ID
			}
		}
		if k := NormalizeRulingName(c.Name); k != "" {
			if _, ok := out[k]; !ok {
				out[k] = c.ID
			}
		}
		if k := NormalizeRulingName(c.NameJA); k != "" {
			if _, ok := out[k]; !ok {
				out[k] = c.ID
			}
		}
	}
	return out
}

func (rc *RulingClient) httpGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "EDOProMod-MyGo/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := rc.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, rulingMaxResponseSize))
	if err != nil {
		return nil, err
	}
	return body, nil
}
