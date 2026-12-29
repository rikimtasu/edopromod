package data

import (
	"bytes"
	"container/list"
	"context"
	"fmt"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
)

// CardArtStyle controls the unified artwork source across all views,
// field backdrops, lightboxes, and deck PNG exports.
type CardArtStyle string

const (
	ArtStyleOCG CardArtStyle = "ocg" // OCG (Japanese) card frame & artwork
	ArtStyleTCG CardArtStyle = "tcg" // TCG (English) card frame & artwork
)

// AllCardArtStyles returns the selectable unified card art styles in UI order.
func AllCardArtStyles() []CardArtStyle {
	return []CardArtStyle{
		ArtStyleOCG,
		ArtStyleTCG,
	}
}

// ParseCardArtStyle normalizes a persisted or user-supplied art style string to OCG or TCG.
func ParseCardArtStyle(raw string) CardArtStyle {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == string(ArtStyleTCG) || strings.HasPrefix(s, "tcg") || strings.Contains(s, "english"):
		return ArtStyleTCG
	default:
		return ArtStyleOCG
	}
}

// ResolveCardArtStyle resolves a CardArtStyle to a concrete style (OCG or TCG).
func ResolveCardArtStyle(style CardArtStyle, _ string) CardArtStyle {
	return ParseCardArtStyle(string(style))
}

// CardArtStyleLabel returns a human-readable UI label for a CardArtStyle.
func CardArtStyleLabel(style CardArtStyle) string {
	switch ParseCardArtStyle(string(style)) {
	case ArtStyleTCG:
		return "TCG (English)"
	default:
		return "OCG (Japanese)"
	}
}

// CardArtStyleLabels returns display labels matching AllCardArtStyles().
func CardArtStyleLabels() []string {
	styles := AllCardArtStyles()
	out := make([]string, len(styles))
	for i, st := range styles {
		out[i] = CardArtStyleLabel(st)
	}
	return out
}

// CardArtQuality controls whether automatic and bulk card art downloads fetch
// standard-definition (SD, default) or high-definition (HD, opt-in) images.
type CardArtQuality string

const (
	ArtQualitySD CardArtQuality = "sd" // Standard-definition card art (default)
	ArtQualityHD CardArtQuality = "hd" // High-definition card art (opt-in)
)

// ParseCardArtQuality normalizes a persisted or user-supplied card art quality string.
func ParseCardArtQuality(raw string) CardArtQuality {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case string(ArtQualityHD), "high", "1", "true":
		return ArtQualityHD
	default:
		return ArtQualitySD
	}
}

// AllCardArtQualities returns the selectable card art download qualities in UI order.
func AllCardArtQualities() []CardArtQuality {
	return []CardArtQuality{ArtQualitySD, ArtQualityHD}
}

const (
	defaultArtCacheCap      = 160      // hard entry cap (full 60+15+15 deck + search viewport + duel board)
	defaultArtCacheMaxBytes = 64 << 20 // 64 MB RGBA budget (~160 crisp 261x380 thumbnails; CPU pixels released after GPU upload)
	maxFullCardCap          = 12       // crisp HD previews in lightbox / duel portrait / showcase
	maxFullArtCap           = 6
	maxFieldArtCap          = 4
	maxCutInArtCap          = 4
	maxCardBitmapSide       = 380  // ~261x380 for sharp deck/board thumbnails across 1080p/1440p/HiDPI
	maxFullCardSide         = 1024 // full native 680x986 OCG HD & sharp 703x1024 TCG HD previews
	maxFullArtSide          = 640  // crisp lightbox illustration / field spell backdrop
	maxCutInArtSide         = 512
	maxBackgroundSide       = 960 // ~960x540 (~2.0 MB RGBA vs 10.5 MB unscaled 1080p+raw)
	artFailedRetryTTL       = 60 * time.Second
	artBumpDebounce         = 65 * time.Millisecond
	artPixelReleaseDelay    = 2000 * time.Millisecond
	maxThumbQueueLen        = 96
)

// newArtHTTPClient returns a high-concurrency pooled HTTP/2 client so bulk OCG/TCG art downloads
// reuse persistent TLS connections instead of handshaking per card under http.DefaultTransport's
// MaxIdleConnsPerHost=2 limit.
func newArtHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   4 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          128,
			MaxIdleConnsPerHost:   64,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   4 * time.Second,
			ResponseHeaderTimeout: 6 * time.Second,
			ExpectContinueTimeout: time.Second,
			ForceAttemptHTTP2:     true,
		},
	}
}

// isValidImageHeader verifies an image payload using header-only image.DecodeConfig
// (zero pixel buffer allocation, ~2us vs 5-15ms and 1-4MB RGBA decode).
func isValidImageHeader(raw []byte) bool {
	if len(raw) < 64 {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && cfg.Width >= 16 && cfg.Height >= 16
}

// A framed preview and an illustration of the same card can be visible at once.
type cardArtKey struct {
	id    uint32
	style CardArtStyle
}

type pendingPixelRelease struct {
	bm      weak.Pointer[ui.Bitmap]
	path    string
	maxSide int
	readyAt time.Time
}

type thumbJob struct {
	id       uint32
	key      cardArtKey
	framed   bool
	allowNet bool
	gen      uint64
}

// ArtCache asynchronously loads & caches card artwork bitmaps using a unified CardArtStyle
// pipeline across overlays, local folders, CDN fallbacks, full-art crops, and field backdrops.
type ArtCache struct {
	root           string
	preferOCG      bool
	artStyle       CardArtStyle
	effectiveStyle CardArtStyle
	artQuality     CardArtQuality
	cardLang       string
	allowNetwork   bool
	client         *http.Client
	defaultClient  *http.Client

	mu               sync.Mutex
	cacheGen         uint64
	maxEntries       int
	maxBytes         int64
	curBytes         int64
	bitmaps          map[cardArtKey]*ui.Bitmap
	lruOrder         *list.List
	lruNodes         map[cardArtKey]*list.Element
	textures         map[string]*ui.Bitmap
	fieldArt         map[uint32]*ui.Bitmap
	fullCard         map[cardArtKey]*ui.Bitmap
	fullCardInflight map[cardArtKey]bool
	fullArt          map[uint32]*ui.Bitmap
	cutInArt         map[uint32]*ui.Bitmap
	activePackDir    string
	fullArtInflight  map[uint32]bool
	inflight         map[cardArtKey]bool
	failed           map[cardArtKey]time.Time
	cardBack         *ui.Bitmap
	defaultCardBack  *ui.Bitmap
	cardBackP2       *ui.Bitmap
	extraCardBack    *ui.Bitmap
	customCardBack   bool
	customCardBackP2 bool
	customBG         *ui.Bitmap
	customPlaymat    *ui.Bitmap
	customPlaymat3D  *ui.Bitmap
	playmatOverride  bool
	defaultPlaymat3D *ui.Bitmap
	playerAvatar     *ui.Bitmap
	bumpPending      bool
	bumpTimer        *time.Timer
	fullBumpPending  bool
	fullBumpTimer    *time.Timer
	pendingRelease   []pendingPixelRelease
	releaseTimer     *time.Timer
	thumbQueue       []thumbJob
	thumbWorkers     int
	maxThumbWorkers  int

	// Version bumps whenever decoded thumbnail bitmaps arrive so reactive views refresh smoothly.
	Version *ui.Signal[int]
	// FullVersion bumps when full-resolution lightbox/showcase/full-art bitmaps arrive,
	// avoiding re-evaluating 100+ deck/search thumbnails when a single full-res preview loads.
	FullVersion *ui.Signal[int]
	// BGVersion bumps only when custom background or cache clear changes, avoiding full-shell redraws per card.
	BGVersion        *ui.Signal[int]
	dispatch         func(func())
	fallbackResolver func(uint32) uint32
	sem              chan struct{}
	fullSem          chan struct{}
}

// NewArtCache initializes a card art cache rooted at the EDOProMod asset root.
func NewArtCache(root string, preferOCG bool, dispatch func(func())) *ArtCache {
	style := ArtStyleTCG
	if preferOCG {
		style = ArtStyleOCG
	}
	return NewArtCacheWithStyle(root, style, "English", dispatch)
}

// NewArtCacheWithStyle initializes a card art cache with an explicit unified CardArtStyle.
func NewArtCacheWithStyle(root string, style CardArtStyle, cardLang string, dispatch func(func())) *ArtCache {
	normStyle := ParseCardArtStyle(string(style))
	eff := ResolveCardArtStyle(normStyle, cardLang)
	defaultHTTP := newArtHTTPClient()
	thumbWorkers := runtime.NumCPU() / 2
	if thumbWorkers < 2 {
		thumbWorkers = 2
	}
	if thumbWorkers > 4 {
		thumbWorkers = 4
	}
	ac := &ArtCache{
		root:             root,
		preferOCG:        eff == ArtStyleOCG,
		artStyle:         normStyle,
		effectiveStyle:   eff,
		artQuality:       ArtQualitySD,
		cardLang:         cardLang,
		allowNetwork:     true,
		client:           defaultHTTP,
		defaultClient:    defaultHTTP,
		maxEntries:       defaultArtCacheCap,
		maxBytes:         defaultArtCacheMaxBytes,
		bitmaps:          make(map[cardArtKey]*ui.Bitmap, defaultArtCacheCap),
		lruOrder:         list.New(),
		lruNodes:         make(map[cardArtKey]*list.Element, defaultArtCacheCap),
		textures:         make(map[string]*ui.Bitmap, 16),
		fieldArt:         make(map[uint32]*ui.Bitmap, maxFieldArtCap),
		fullCard:         make(map[cardArtKey]*ui.Bitmap, maxFullCardCap),
		fullCardInflight: make(map[cardArtKey]bool),
		fullArt:          make(map[uint32]*ui.Bitmap, maxFullArtCap),
		cutInArt:         make(map[uint32]*ui.Bitmap, maxCutInArtCap),
		fullArtInflight:  make(map[uint32]bool),
		inflight:         make(map[cardArtKey]bool),
		failed:           make(map[cardArtKey]time.Time),
		cardBack:         makeCardBackBitmap(),
		extraCardBack:    makeExtraCardBackBitmap(),
		maxThumbWorkers:  thumbWorkers,
		Version:          ui.NewSignal(0),
		FullVersion:      ui.NewSignal(0),
		BGVersion:        ui.NewSignal(0),
		dispatch:         dispatch,
		sem:              make(chan struct{}, 4),
		fullSem:          make(chan struct{}, 2),
	}
	ac.defaultCardBack = ac.cardBack
	loadDefaults := func() {
		// Load custom cover if present
		for _, cand := range []string{
			filepath.Join(root, "textures", "cover.jpg"),
			filepath.Join(root, "textures", "cover.png"),
		} {
			if raw, err := os.ReadFile(cand); err == nil {
				if bm, err := decodeBitmapScaled(raw, maxCardBitmapSide); err == nil {
					ac.mu.Lock()
					ac.defaultCardBack = bm
					if !ac.customCardBack {
						ac.cardBack = bm
					}
					ac.mu.Unlock()
					ac.schedulePixelRelease(bm, cand, maxCardBitmapSide)
					if dispatch != nil {
						ac.scheduleBumpVersion()
					}
					break
				}
			}
		}
		// Load secondary Extra Deck sleeve (cover2) if present
		for _, cand := range []string{
			filepath.Join(root, "textures", "cover2.jpg"),
			filepath.Join(root, "textures", "cover2.png"),
		} {
			if raw, err := os.ReadFile(cand); err == nil {
				if bm, err := decodeBitmapScaled(raw, maxCardBitmapSide); err == nil {
					ac.mu.Lock()
					ac.extraCardBack = bm
					ac.mu.Unlock()
					ac.schedulePixelRelease(bm, cand, maxCardBitmapSide)
					if dispatch != nil {
						ac.scheduleBumpVersion()
					}
					break
				}
			}
		}
		// Auto-load default custom playmat from textures/ if present.
		// Intentionally skip legacy field.png/field2.png which contain baked-in zone outlines
		// that conflict with our interactive 7-column duel board.
		for _, cand := range []string{
			filepath.Join(root, "textures", "playmat.png"),
			filepath.Join(root, "textures", "playmat.jpg"),
		} {
			if ac.loadPlaymat(cand, true) {
				break
			}
		}
	}
	if dispatch != nil {
		// Avoid blocking cold window launch on cover/playmat PNG decoding (~90ms+).
		go loadDefaults()
	} else {
		loadDefaults()
	}
	return ac
}

// SetMaxEntries adjusts the LRU capacity of cached card artwork bitmaps (minimum 16).
func (ac *ArtCache) SetMaxEntries(n int) {
	if n < 16 {
		n = 16
	}
	ac.mu.Lock()
	ac.maxEntries = n
	ac.evictOverflowLocked()
	ac.mu.Unlock()
}

// Len returns the current number of cached card bitmaps.
func (ac *ArtCache) Len() int {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return len(ac.bitmaps)
}

// CacheBytes returns the approximate resident RGBA byte footprint of cached card bitmaps.
func (ac *ArtCache) CacheBytes() int64 {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.curBytes
}

func bitmapMemBytes(bm *ui.Bitmap) int64 {
	if bm == nil {
		return 0
	}
	w, h := bm.Size()
	if w <= 0 || h <= 0 {
		return 4096
	}
	return int64(w) * int64(h) * 4
}

func (ac *ArtCache) putBitmapLocked(key cardArtKey, bm *ui.Bitmap) {
	if old, ok := ac.bitmaps[key]; ok {
		ac.curBytes -= bitmapMemBytes(old)
	}
	ac.bitmaps[key] = bm
	ac.curBytes += bitmapMemBytes(bm)
	if ac.curBytes < 0 {
		ac.curBytes = 0
	}
	delete(ac.failed, key)
	if el, ok := ac.lruNodes[key]; ok {
		ac.lruOrder.MoveToFront(el)
	} else {
		ac.lruNodes[key] = ac.lruOrder.PushFront(key)
	}
	ac.evictOverflowLocked()
}

func (ac *ArtCache) removeBitmapLocked(key cardArtKey) {
	if el := ac.lruNodes[key]; el != nil {
		ac.lruOrder.Remove(el)
		delete(ac.lruNodes, key)
		if old, ok := ac.bitmaps[key]; ok {
			ac.curBytes -= bitmapMemBytes(old)
			if ac.curBytes < 0 {
				ac.curBytes = 0
			}
			delete(ac.bitmaps, key)
		}
	}
	delete(ac.failed, key)
}

func (ac *ArtCache) evictOverflowLocked() {
	capN := ac.maxEntries
	if capN <= 0 {
		capN = defaultArtCacheCap
	}
	maxB := ac.maxBytes
	if maxB <= 0 {
		maxB = defaultArtCacheMaxBytes
	}
	for len(ac.bitmaps) > capN || (ac.curBytes > maxB && len(ac.bitmaps) > 1) {
		back := ac.lruOrder.Back()
		if back == nil {
			break
		}
		ac.removeBitmapLocked(back.Value.(cardArtKey))
	}
}

func (ac *ArtCache) isFailedRecentlyLocked(key cardArtKey, now time.Time) bool {
	ts, ok := ac.failed[key]
	if !ok {
		return false
	}
	if now.Sub(ts) >= artFailedRetryTTL {
		delete(ac.failed, key)
		return false
	}
	return true
}

// ArtStyle returns the configured CardArtStyle (which may be ArtStyleAuto).
func (ac *ArtCache) ArtStyle() CardArtStyle {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.artStyle
}

// EffectiveStyle returns the resolved concrete CardArtStyle currently driving all art display.
func (ac *ArtCache) EffectiveStyle() CardArtStyle {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if ac.effectiveStyle == "" {
		if ac.preferOCG {
			return ArtStyleOCG
		}
		return ArtStyleTCG
	}
	return ac.effectiveStyle
}

// ArtQuality returns the active card art download quality (SD by default, HD when opted in).
func (ac *ArtCache) ArtQuality() CardArtQuality {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ParseCardArtQuality(string(ac.artQuality))
}

// SetArtQuality updates the download quality for future auto-downloads and bulk downloads.
func (ac *ArtCache) SetArtQuality(q CardArtQuality) {
	norm := ParseCardArtQuality(string(q))
	ac.mu.Lock()
	ac.artQuality = norm
	ac.mu.Unlock()
}

// SetFallbackResolver registers a callback that returns a canonical fallback card ID
// (e.g. base alias for synthetic alt-arts, or released passcode for superseded beta cards)
// when a card's own ID has no artwork on public CDNs.
func (ac *ArtCache) SetFallbackResolver(fn func(uint32) uint32) {
	ac.mu.Lock()
	ac.fallbackResolver = fn
	ac.mu.Unlock()
}

func (ac *ArtCache) resolveArtFallbackID(id uint32) uint32 {
	ac.mu.Lock()
	fn := ac.fallbackResolver
	ac.mu.Unlock()
	if fn == nil || id == 0 {
		return 0
	}
	fb := fn(id)
	if fb == 0 || fb == id {
		return 0
	}
	return fb
}

// SetArtStyle updates the unified CardArtStyle (OCG or TCG),
// invalidating all cached card, field, and full-art bitmaps if the effective style changed.
func (ac *ArtCache) SetArtStyle(style CardArtStyle, cardLang string) {
	normStyle := ParseCardArtStyle(string(style))
	eff := ResolveCardArtStyle(normStyle, cardLang)
	ac.mu.Lock()
	changed := ac.artStyle != normStyle || ac.effectiveStyle != eff || ac.cardLang != cardLang
	effChanged := ac.effectiveStyle != eff
	ac.artStyle = normStyle
	ac.effectiveStyle = eff
	ac.cardLang = cardLang
	ac.preferOCG = eff == ArtStyleOCG
	if effChanged {
		ac.cacheGen++
		clear(ac.bitmaps)
		ac.curBytes = 0
		clear(ac.inflight)
		ac.thumbQueue = ac.thumbQueue[:0]
		ac.fieldArt = make(map[uint32]*ui.Bitmap)
		ac.fullCard = make(map[cardArtKey]*ui.Bitmap, maxFullCardCap)
		ac.fullCardInflight = make(map[cardArtKey]bool)
		ac.fullArt = make(map[uint32]*ui.Bitmap)
		ac.fullArtInflight = make(map[uint32]bool)
		ac.lruOrder.Init()
		clear(ac.lruNodes)
		clear(ac.failed)
	}
	ac.mu.Unlock()
	if changed {
		ac.bumpFullVersion()
		ac.bumpVersion()
	}
}

func (ac *ArtCache) SetPreferOCG(prefer bool) {
	ac.mu.Lock()
	lang := ac.cardLang
	ac.mu.Unlock()
	if prefer {
		ac.SetArtStyle(ArtStyleOCG, lang)
	} else {
		ac.SetArtStyle(ArtStyleTCG, lang)
	}
}

// FieldArt lazily loads and caches local field-spell backdrop art across mod overlays,
// pics/ocg/field/, pics/field/, and neos-assets/fields/ following the unified art style.
func (ac *ArtCache) FieldArt(code uint32) *ui.Bitmap {
	if code == 0 {
		return nil
	}

	ac.mu.Lock()
	if bm, ok := ac.fieldArt[code]; ok {
		ac.mu.Unlock()
		return bm
	}
	effStyle := ac.effectiveStyle
	ac.mu.Unlock()

	preferOCG := effStyle == ArtStyleOCG
	var paths []string
	appendRoot := func(base string) {
		ocgPaths := []string{
			filepath.Join(base, "pics", "ocg", "field", fmt.Sprintf("%d.png", code)),
			filepath.Join(base, "pics", "ocg", "field", fmt.Sprintf("%d.jpg", code)),
			filepath.Join(base, "pics", "ocg", "field", fmt.Sprintf("%d.webp", code)),
		}
		stdPaths := []string{
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.png", code)),
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.jpg", code)),
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.webp", code)),
		}
		if preferOCG {
			paths = append(paths, ocgPaths...)
			paths = append(paths, stdPaths...)
		} else {
			paths = append(paths, stdPaths...)
			paths = append(paths, ocgPaths...)
		}
		paths = append(paths, filepath.Join(base, "neos-assets", "fields", fmt.Sprintf("%d.webp", code)))
	}
	for _, ov := range EnabledOverlayDirs(ac.root) {
		appendRoot(ov)
	}
	appendRoot(ac.root)

	var bm *ui.Bitmap
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if decoded, err := decodeBitmapScaled(raw, maxFullArtSide); err == nil {
			bm = decoded
			ac.schedulePixelRelease(decoded, path, maxFullArtSide)
			break
		}
	}
	// Some art packs only ship illustrations, without a separate field image.
	if bm == nil {
		bm = ac.loadLocalFullArt(code)
	}

	ac.mu.Lock()
	if ac.effectiveStyle != effStyle {
		ac.mu.Unlock()
		return ac.FieldArt(code)
	}
	if cached, ok := ac.fieldArt[code]; ok {
		bm = cached
	} else {
		if len(ac.fieldArt) >= maxFieldArtCap {
			clear(ac.fieldArt)
		}
		ac.fieldArt[code] = bm
	}
	ac.mu.Unlock()
	return bm
}

func (ac *ArtCache) SetAllowNetwork(allow bool) {
	ac.mu.Lock()
	ac.allowNetwork = allow
	ac.mu.Unlock()
}

// GetFullArt returns full/cropped card illustration artwork for the lightbox Full Art tab.
// It checks mod overlays + local pics/art/, pics/cropped/, pics/field/, and neos-assets/art/ first,
// and falls back to cropping the illustration box directly from the resolved card image.
func (ac *ArtCache) GetFullArt(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	ac.mu.Lock()
	if bm, ok := ac.fullArt[id]; ok && bm != nil {
		ac.mu.Unlock()
		return bm
	}
	effStyle := ac.effectiveStyle
	allowNet := ac.allowNetwork
	gen := ac.cacheGen
	alreadyInflight := ac.fullArtInflight[id]
	if !alreadyInflight {
		ac.fullArtInflight[id] = true
	}
	ac.mu.Unlock()

	if !alreadyInflight {
		go func() {
			ac.fullSem <- struct{}{}
			defer func() { <-ac.fullSem }()

			bm := ac.loadFullArtBitmap(id, effStyle, allowNet)

			ac.mu.Lock()
			if ac.cacheGen == gen {
				delete(ac.fullArtInflight, id)
				if bm != nil && ac.effectiveStyle == effStyle {
					if len(ac.fullArt) >= maxFullArtCap {
						clear(ac.fullArt)
					}
					ac.fullArt[id] = bm
				}
			}
			ac.mu.Unlock()

			if bm != nil {
				ac.scheduleBumpFullVersion()
			}
		}()
	}

	return ac.GetFullCard(id)
}

func (ac *ArtCache) loadFullArtBitmap(id uint32, style CardArtStyle, allowNet bool) *ui.Bitmap {
	if bm := ac.loadLocalFullArt(id); bm != nil {
		return bm
	}
	cropStyle := ParseCardArtStyle(string(style))
	if bm := ac.cropLocalCardArt(id, cropStyle); bm != nil {
		return bm
	}
	if allowNet {
		quality := ac.ArtQuality()
		if raw, _ := ac.downloadRawAndSaveWithQuality(id, cropStyle, quality); len(raw) >= 64 {
			if bm := cropCardIllustrationBytes(raw); bm != nil {
				return bm
			}
		}
	}
	return nil
}

func isFullArtDest(dest string) bool {
	if dest == "" {
		return false
	}
	clean := filepath.ToSlash(dest)
	return strings.Contains(clean, "/pics/art/") || strings.Contains(clean, "/pics/cropped/")
}

func resolveFullArtPaths(root string, id uint32) []string {
	var paths []string
	appendRoot := func(base string) {
		paths = append(paths,
			filepath.Join(base, "pics", "art", fmt.Sprintf("%d.jpg", id)),
			filepath.Join(base, "pics", "art", fmt.Sprintf("%d.png", id)),
			filepath.Join(base, "pics", "art", fmt.Sprintf("%d.webp", id)),
			filepath.Join(base, "pics", "cropped", fmt.Sprintf("%d.jpg", id)),
			filepath.Join(base, "pics", "cropped", fmt.Sprintf("%d.png", id)),
			filepath.Join(base, "pics", "cropped", fmt.Sprintf("%d.webp", id)),
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.jpg", id)),
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.png", id)),
			filepath.Join(base, "pics", "field", fmt.Sprintf("%d.webp", id)),
			filepath.Join(base, "neos-assets", "art", fmt.Sprintf("%d.webp", id)),
		)
	}
	for _, ov := range EnabledOverlayDirs(root) {
		appendRoot(ov)
	}
	appendRoot(root)
	return paths
}

func (ac *ArtCache) loadLocalFullArt(id uint32) *ui.Bitmap {
	for _, p := range resolveFullArtPaths(ac.root, id) {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 64 {
			continue
		}
		if bm, err := decodeBitmapScaled(raw, maxFullArtSide); err == nil {
			ac.schedulePixelRelease(bm, p, maxFullArtSide)
			return bm
		}
	}
	return nil
}

func (ac *ArtCache) cropLocalCardArt(id uint32, style CardArtStyle) *ui.Bitmap {
	for _, p := range ResolveLocalArtPaths(ac.root, id, style) {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 64 {
			continue
		}
		if bm := cropCardIllustrationBytes(raw); bm != nil {
			return bm
		}
	}
	return nil
}

func cropCardIllustrationImage(img image.Image) image.Image {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 64 || h < 64 {
		return nil
	}
	x0 := b.Min.X + int(float64(w)*0.115)
	x1 := b.Min.X + int(float64(w)*0.885)
	y0 := b.Min.Y + int(float64(h)*0.180)
	y1 := b.Min.Y + int(float64(h)*0.705)
	rect := image.Rect(x0, y0, x1, y1)
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			dst.Set(x-rect.Min.X, y-rect.Min.Y, img.At(x, y))
		}
	}
	return dst
}

func cropCardIllustrationBytes(raw []byte) *ui.Bitmap {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	cropped := cropCardIllustrationImage(img)
	if cropped == nil {
		return nil
	}
	return ui.NewBitmap(cropped)
}

func (ac *ArtCache) CardBack() *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.cardBack
}

// CardBackForPlayer returns the card sleeve back image for player con (0 = local, 1 = opponent).
// When the opponent has a dedicated custom sleeve set, that sleeve is used; otherwise the opponent
// uses the default card back so customizing only your own sleeve keeps both decks distinct.
func (ac *ArtCache) CardBackForPlayer(con int) *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if con == 1 {
		if ac.customCardBackP2 && ac.cardBackP2 != nil {
			return ac.cardBackP2
		}
		if ac.defaultCardBack != nil {
			return ac.defaultCardBack
		}
	}
	return ac.cardBack
}

// ExtraCardBack returns the dedicated Extra Deck sleeve bitmap (textures/cover2.* or
// procedural royal-violet sleeve), or the user's custom card back when overridden,
// along with whether a user custom card back override is active.
func (ac *ArtCache) ExtraCardBack() (*ui.Bitmap, bool) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	if ac.customCardBack || ac.extraCardBack == nil {
		return ac.cardBack, ac.customCardBack
	}
	return ac.extraCardBack, false
}

// SetCustomPlayerAvatar loads a user-selected image for the local player's duel HUD.
// Passing an empty path clears the custom avatar.
func (ac *ArtCache) SetCustomPlayerAvatar(path string) bool {
	if path == "" {
		ac.mu.Lock()
		ac.playerAvatar = nil
		ac.mu.Unlock()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapScaled(raw, maxCardBitmapSide)
	if err != nil {
		return false
	}
	ac.schedulePixelRelease(bm, path, maxCardBitmapSide)
	ac.mu.Lock()
	ac.playerAvatar = bm
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// PlayerAvatar returns the custom local player avatar, or nil when none is selected.
func (ac *ArtCache) PlayerAvatar() *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.playerAvatar
}

// CustomBackground reports the image that actually decoded, independent of
// whether a saved path still exists on this machine.
func (ac *ArtCache) CustomBackground() *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.customBG
}

// SetCustomBackground overrides the menu and arena background with a user-selected image (or clears it when path == "").
func (ac *ArtCache) SetCustomBackground(path string) bool {
	if path == "" {
		ac.mu.Lock()
		ac.customBG = nil
		ac.mu.Unlock()
		ac.bumpBGVersion()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapScaled(raw, maxBackgroundSide)
	if err != nil {
		return false
	}
	ac.schedulePixelRelease(bm, path, maxBackgroundSide)
	ac.mu.Lock()
	ac.customBG = bm
	ac.mu.Unlock()
	ac.bumpBGVersion()
	ac.bumpVersion()
	return true
}

// SetCustomCardBack overrides the card sleeve back image (or restores default when path == "").
func (ac *ArtCache) SetCustomCardBack(path string) bool {
	if path == "" {
		bm := makeCardBackBitmap()
		for _, cand := range []string{
			filepath.Join(ac.root, "textures", "cover.jpg"),
			filepath.Join(ac.root, "textures", "cover.png"),
		} {
			if raw, err := os.ReadFile(cand); err == nil {
				if dec, err := decodeBitmapScaled(raw, maxCardBitmapSide); err == nil {
					bm = dec
					break
				}
			}
		}
		ac.mu.Lock()
		ac.cardBack = bm
		ac.customCardBack = false
		ac.mu.Unlock()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapScaled(raw, maxCardBitmapSide)
	if err != nil {
		return false
	}
	ac.mu.Lock()
	ac.cardBack = bm
	ac.customCardBack = true
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// SetCustomCardBackP2 overrides the opponent's card sleeve back image (or restores default when path == "").
func (ac *ArtCache) SetCustomCardBackP2(path string) bool {
	if path == "" {
		ac.mu.Lock()
		ac.cardBackP2 = nil
		ac.customCardBackP2 = false
		ac.mu.Unlock()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapScaled(raw, maxCardBitmapSide)
	if err != nil {
		return false
	}
	ac.mu.Lock()
	ac.cardBackP2 = bm
	ac.customCardBackP2 = true
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// SetAssetPackDir points ArtCache at an active lightweight asset pack directory
// (<root>/packs/<name>/) for optional Ace Cut-In art and clears cached cut-in lookups.
func (ac *ArtCache) SetAssetPackDir(packDir string) {
	if ac == nil {
		return
	}
	ac.mu.Lock()
	ac.activePackDir = strings.TrimSpace(packDir)
	ac.cutInArt = make(map[uint32]*ui.Bitmap)
	ac.mu.Unlock()
	ac.bumpVersion()
}

// CutInArt lazily loads an optional lightweight 2D Ace Monster Cut-In artwork
// (transparent PNG/WebP or cropped JPG) from the active pack or textures/cutins/.
// Returns nil when no cut-in image is installed for code.
func (ac *ArtCache) CutInArt(code uint32) *ui.Bitmap {
	if ac == nil || code == 0 {
		return nil
	}
	ac.mu.Lock()
	if bm, ok := ac.cutInArt[code]; ok {
		ac.mu.Unlock()
		return bm
	}
	packDir := ac.activePackDir
	root := ac.root
	ac.mu.Unlock()

	codeStr := strconv.FormatUint(uint64(code), 10)
	dirs := make([]string, 0, 3)
	if packDir != "" {
		dirs = append(dirs,
			filepath.Join(packDir, "textures", "cutins"),
			filepath.Join(packDir, "cutins"),
		)
	}
	if root != "" {
		dirs = append(dirs, filepath.Join(root, "textures", "cutins"))
	}
	var loaded *ui.Bitmap
	for _, dir := range dirs {
		for _, ext := range []string{".webp", ".png", ".jpg", ".jpeg"} {
			p := filepath.Join(dir, codeStr+ext)
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if dec, err := decodeBitmapScaled(raw, maxCutInArtSide); err == nil {
				loaded = dec
				break
			}
		}
		if loaded != nil {
			break
		}
	}

	ac.mu.Lock()
	if len(ac.cutInArt) >= maxCutInArtCap {
		clear(ac.cutInArt)
	}
	ac.cutInArt[code] = loaded
	ac.mu.Unlock()
	return loaded
}

// SetCustomPlaymat loads a custom playmat image (PNG/JPG/WebP) and precomputes its 3D perspective projection.
func (ac *ArtCache) SetCustomPlaymat(path string) bool {
	return ac.loadPlaymat(path, false)
}

func (ac *ArtCache) loadPlaymat(path string, automatic bool) bool {
	if path == "" {
		ac.mu.Lock()
		ac.playmatOverride = true
		ac.customPlaymat = nil
		ac.customPlaymat3D = nil
		ac.mu.Unlock()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	flatBM, err := decodeBitmapScaled(raw, maxBackgroundSide)
	if err != nil {
		flatBM = ui.NewBitmap(img)
	}
	warped3D := ui.NewBitmap(WarpPlaymat3D(img, 720, 450))
	ac.mu.Lock()
	// The default texture may finish decoding after the configured playmat
	// or an explicit reset has already been applied during startup.
	if automatic && ac.playmatOverride {
		ac.mu.Unlock()
		return true
	}
	ac.playmatOverride = !automatic
	ac.customPlaymat = flatBM
	ac.customPlaymat3D = warped3D
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// SetSplitPlaymat composites Master Duel-style dual half-fields (player bottom half p1Path
// + opponent top half p2Path) with a smooth center seam before applying 3D perspective projection.
func (ac *ArtCache) SetSplitPlaymat(p1Path, p2Path string) bool {
	if p1Path == "" && p2Path == "" {
		return ac.SetCustomPlaymat("")
	}
	if p2Path == "" {
		return ac.SetCustomPlaymat(p1Path)
	}
	if p1Path == "" {
		return ac.SetCustomPlaymat(p2Path)
	}
	raw1, err1 := os.ReadFile(p1Path)
	raw2, err2 := os.ReadFile(p2Path)
	if err1 != nil || err2 != nil {
		return false
	}
	img1, _, err1 := image.Decode(bytes.NewReader(raw1))
	img2, _, err2 := image.Decode(bytes.NewReader(raw2))
	if err1 != nil || err2 != nil {
		return false
	}
	combined := CompositeSplitPlaymat(img1, img2, 720, 450)
	flatBM := ui.NewBitmap(combined)
	warped3D := ui.NewBitmap(WarpPlaymat3D(combined, 720, 450))
	ac.mu.Lock()
	ac.playmatOverride = true
	ac.customPlaymat = flatBM
	ac.customPlaymat3D = warped3D
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// CompositeSplitPlaymat blends an opponent top-half field (topImg) and player bottom-half
// field (bottomImg) into a single dstW x dstH RGBA image with a soft center seam.
func CompositeSplitPlaymat(bottomImg, topImg image.Image, dstW, dstH int) *image.RGBA {
	if dstW <= 0 {
		dstW = 960
	}
	if dstH <= 0 {
		dstH = 600
	}
	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	b1 := bottomImg.Bounds()
	b2 := topImg.Bounds()
	if b1.Dx() <= 0 || b1.Dy() <= 0 || b2.Dx() <= 0 || b2.Dy() <= 0 {
		return out
	}
	seamHalf := float64(dstH) * 0.045
	midY := float64(dstH) * 0.5
	sampleRGBA := func(src image.Image, sb image.Rectangle, u, v float64) (r, g, b, a float64) {
		sx := sb.Min.X + int(u*float64(sb.Dx()-1)+0.5)
		sy := sb.Min.Y + int(v*float64(sb.Dy()-1)+0.5)
		cr, cg, cb, ca := src.At(sx, sy).RGBA()
		return float64(cr >> 8), float64(cg >> 8), float64(cb >> 8), float64(ca >> 8)
	}
	for y := 0; y < dstH; y++ {
		v := float64(y) / float64(max(1, dstH-1))
		blend := (float64(y) - (midY - seamHalf)) / (2 * seamHalf)
		if blend < 0 {
			blend = 0
		} else if blend > 1 {
			blend = 1
		}
		blend = blend * blend * (3 - 2*blend)
		for x := 0; x < dstW; x++ {
			u := float64(x) / float64(max(1, dstW-1))
			r2, g2, b2c, a2 := sampleRGBA(topImg, b2, u, v)
			r1, g1, b1c, a1 := sampleRGBA(bottomImg, b1, u, v)
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(r2*(1-blend) + r1*blend + 0.5),
				G: uint8(g2*(1-blend) + g1*blend + 0.5),
				B: uint8(b2c*(1-blend) + b1c*blend + 0.5),
				A: uint8(a2*(1-blend) + a1*blend + 0.5),
			})
		}
	}
	return out
}

// Playmat returns the flat custom playmat bitmap, or nil when using the default table.
func (ac *ArtCache) Playmat() *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.customPlaymat
}

// Playmat3D returns the 3D perspective-warped custom playmat (or the default 3D EDOPro duel mat).
func (ac *ArtCache) Playmat3D() *ui.Bitmap {
	ac.mu.Lock()
	if ac.customPlaymat3D != nil {
		bm := ac.customPlaymat3D
		ac.mu.Unlock()
		return bm
	}
	if ac.defaultPlaymat3D == nil {
		ac.defaultPlaymat3D = ui.NewBitmap(RenderDefaultPlaymat3D(720, 450))
	}
	bm := ac.defaultPlaymat3D
	ac.mu.Unlock()
	return bm
}

// Texture lazily loads and caches a named texture from ./textures/ (e.g. "bg_menu.png", "bg.png").
func (ac *ArtCache) Texture(name string) *ui.Bitmap {
	ac.mu.Lock()
	if (name == "bg.png" || name == "bg_menu.png") && ac.customBG != nil {
		bm := ac.customBG
		ac.mu.Unlock()
		return bm
	}
	if bm, ok := ac.textures[name]; ok {
		ac.mu.Unlock()
		return bm
	}
	ac.mu.Unlock()

	texPath := ResolveOverlayPath(ac.root, "textures", name)
	raw, err := os.ReadFile(texPath)
	var decoded *ui.Bitmap
	if err == nil && len(raw) > 64 {
		decoded, _ = decodeBitmapScaled(raw, maxBackgroundSide)
		if decoded != nil {
			ac.schedulePixelRelease(decoded, texPath, maxBackgroundSide)
		}
	}
	ac.mu.Lock()
	// Keep only the active screen background texture resident (evict stale bg*.png peers).
	if strings.HasPrefix(strings.ToLower(name), "bg") {
		for k := range ac.textures {
			if k != name && strings.HasPrefix(strings.ToLower(k), "bg") {
				delete(ac.textures, k)
			}
		}
	}
	ac.textures[name] = decoded
	ac.mu.Unlock()
	return decoded
}

// GetSync loads a card bitmap synchronously from local disk using the unified CardArtStyle.
func (ac *ArtCache) GetSync(id uint32) *ui.Bitmap {
	return ac.getCard(id, false, false)
}

// Get returns the cached bitmap for card id, or returns the card back immediately while kicking
// off an async load (and optional HTTP download) in the background following the unified CardArtStyle.
func (ac *ArtCache) Get(id uint32) *ui.Bitmap {
	return ac.getCard(id, false, ac.dispatch != nil)
}

// GetFullCard returns a high-resolution (up to 1024px) framed card bitmap for the lightbox,
// card inspector, and home showcase so HD card art stays crisp instead of being blurred down
// to thumbnail resolution (320px). While the HD bitmap decodes asynchronously, it returns
// the cached thumbnail immediately so there is no flash to card back.
func (ac *ArtCache) GetFullCard(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	async := ac.dispatch != nil
	ac.mu.Lock()
	key := ac.cardKeyLocked(id, true)
	if bm := ac.fullCard[key]; bm != nil {
		ac.mu.Unlock()
		return bm
	}
	if async {
		if ac.fullCardInflight[key] || ac.isFailedRecentlyLocked(key, time.Now()) {
			ac.mu.Unlock()
			return ac.Get(id)
		}
		ac.fullCardInflight[key] = true
	}
	allowNet := async && ac.allowNetwork
	gen := ac.cacheGen
	ac.mu.Unlock()

	load := func() *ui.Bitmap {
		bm := ac.loadCardBitmapMaxSide(id, key.style, allowNet, maxFullCardSide)
		if bm == nil && !allowNet {
			if fb := ac.resolveArtFallbackID(id); fb != 0 {
				bm = ac.loadCardBitmapMaxSide(fb, key.style, false, maxFullCardSide)
			}
		}
		ac.mu.Lock()
		if ac.cacheGen == gen {
			if async {
				delete(ac.fullCardInflight, key)
			}
			if ac.cardKeyLocked(id, true) == key && bm != nil {
				if len(ac.fullCard) >= maxFullCardCap {
					clear(ac.fullCard)
				}
				ac.fullCard[key] = bm
			}
		}
		ac.mu.Unlock()
		return bm
	}
	if !async {
		if bm := load(); bm != nil {
			return bm
		}
		return ac.CardBack()
	}
	go func() {
		ac.fullSem <- struct{}{}
		defer func() { <-ac.fullSem }()
		if load() != nil {
			ac.scheduleBumpFullVersion()
		}
	}()
	return ac.Get(id)
}

func (ac *ArtCache) cardKeyLocked(id uint32, _ bool) cardArtKey {
	return cardArtKey{id, ac.effectiveStyle}
}

func (ac *ArtCache) getCard(id uint32, framed, async bool) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	ac.mu.Lock()
	key := ac.cardKeyLocked(id, framed)
	if bm := ac.bitmaps[key]; bm != nil {
		ac.lruOrder.MoveToFront(ac.lruNodes[key])
		ac.mu.Unlock()
		return bm
	}
	cb := ac.cardBack
	if async {
		if ac.inflight[key] || ac.isFailedRecentlyLocked(key, time.Now()) {
			ac.mu.Unlock()
			return cb
		}
		ac.inflight[key] = true
	}
	allowNet := async && ac.allowNetwork
	gen := ac.cacheGen
	if !async {
		ac.mu.Unlock()
		bm := ac.loadCardBitmap(id, key.style, allowNet)
		if bm == nil {
			if fb := ac.resolveArtFallbackID(id); fb != 0 {
				bm = ac.loadCardBitmap(fb, key.style, false)
			}
		}
		ac.mu.Lock()
		if ac.cacheGen == gen && ac.cardKeyLocked(id, framed) == key && bm != nil {
			ac.putBitmapLocked(key, bm)
		}
		ac.mu.Unlock()
		if bm != nil {
			return bm
		}
		return cb
	}
	ac.enqueueThumbLocked(thumbJob{id: id, key: key, framed: framed, allowNet: allowNet, gen: gen})
	ac.mu.Unlock()
	return cb
}

// enqueueThumbLocked pushes a thumbnail decode job onto a LIFO stack so the most recently
// requested visible cards (e.g. current scroll viewport) decode before scrolled-past cards.
func (ac *ArtCache) enqueueThumbLocked(job thumbJob) {
	ac.thumbQueue = append(ac.thumbQueue, job)
	if len(ac.thumbQueue) > maxThumbQueueLen {
		dropped := ac.thumbQueue[0]
		copy(ac.thumbQueue, ac.thumbQueue[1:])
		ac.thumbQueue = ac.thumbQueue[:len(ac.thumbQueue)-1]
		delete(ac.inflight, dropped.key)
	}
	maxW := ac.maxThumbWorkers
	if maxW <= 0 {
		maxW = 2
	}
	if ac.thumbWorkers < maxW {
		ac.thumbWorkers++
		go ac.runThumbWorker()
	}
}

func (ac *ArtCache) runThumbWorker() {
	for {
		ac.mu.Lock()
		n := len(ac.thumbQueue)
		if n == 0 {
			ac.thumbWorkers--
			ac.mu.Unlock()
			return
		}
		job := ac.thumbQueue[n-1]
		ac.thumbQueue = ac.thumbQueue[:n-1]
		// Skip stale jobs if the active art style switched or cache was cleared while queued.
		if ac.cacheGen != job.gen || ac.cardKeyLocked(job.id, job.framed) != job.key {
			if ac.cacheGen == job.gen {
				delete(ac.inflight, job.key)
			}
			ac.mu.Unlock()
			continue
		}
		ac.mu.Unlock()

		bm := ac.loadCardBitmap(job.id, job.key.style, job.allowNet)
		if bm == nil && !job.allowNet {
			if fb := ac.resolveArtFallbackID(job.id); fb != 0 {
				bm = ac.loadCardBitmap(fb, job.key.style, false)
			}
		}

		ac.mu.Lock()
		if ac.cacheGen != job.gen {
			ac.mu.Unlock()
			continue
		}
		delete(ac.inflight, job.key)
		if ac.cardKeyLocked(job.id, job.framed) == job.key {
			if bm != nil {
				ac.putBitmapLocked(job.key, bm)
			} else {
				ac.failed[job.key] = time.Now()
			}
		}
		ac.mu.Unlock()
		if bm != nil {
			ac.scheduleBumpVersion()
		}
	}
}

func (ac *ArtCache) loadCardBitmap(id uint32, style CardArtStyle, allowNet bool) *ui.Bitmap {
	return ac.loadCardBitmapMaxSide(id, style, allowNet, maxCardBitmapSide)
}

func (ac *ArtCache) loadCardBitmapMaxSide(id uint32, style CardArtStyle, allowNet bool, maxSide int) *ui.Bitmap {
	// Always check the active style's own folder first (pics/ocg/ for OCG, pics/ for TCG).
	if bm := ac.loadLocalPrimary(id, style, maxSide); bm != nil {
		return bm
	}
	// When online and the active style is missing locally, download it instead of immediately
	// displaying a cached file from the other style.
	if allowNet {
		if bm := ac.downloadAndSaveMaxSide(id, style, maxSide); bm != nil {
			return bm
		}
	}
	// Offline or download failed: gracefully fall back to any other local style folder.
	return ac.loadLocalMaxSide(id, style, maxSide)
}

// scheduleBumpVersion coalesces bursts of async art loads into a single redraw every 32ms.
func (ac *ArtCache) scheduleBumpVersion() {
	ac.mu.Lock()
	if ac.bumpPending {
		ac.mu.Unlock()
		return
	}
	ac.bumpPending = true
	ac.bumpTimer = time.AfterFunc(artBumpDebounce, func() {
		ac.mu.Lock()
		ac.bumpPending = false
		ac.bumpTimer = nil
		ac.mu.Unlock()
		ac.bumpVersion()
	})
	ac.mu.Unlock()
}

func (ac *ArtCache) bumpVersion() {
	if ac.dispatch != nil {
		ac.dispatch(func() {
			ac.Version.Set(ac.Version.Get() + 1)
		})
	} else {
		ac.Version.Set(ac.Version.Get() + 1)
	}
}

func (ac *ArtCache) scheduleBumpFullVersion() {
	ac.mu.Lock()
	if ac.fullBumpPending {
		ac.mu.Unlock()
		return
	}
	ac.fullBumpPending = true
	ac.fullBumpTimer = time.AfterFunc(24*time.Millisecond, func() {
		ac.mu.Lock()
		ac.fullBumpPending = false
		ac.fullBumpTimer = nil
		ac.mu.Unlock()
		ac.bumpFullVersion()
	})
	ac.mu.Unlock()
}

func (ac *ArtCache) bumpFullVersion() {
	if ac.FullVersion == nil {
		return
	}
	if ac.dispatch != nil {
		ac.dispatch(func() {
			ac.FullVersion.Set(ac.FullVersion.Get() + 1)
		})
	} else {
		ac.FullVersion.Set(ac.FullVersion.Get() + 1)
	}
}

func (ac *ArtCache) bumpBGVersion() {
	if ac.BGVersion == nil {
		return
	}
	if ac.dispatch != nil {
		ac.dispatch(func() {
			ac.BGVersion.Set(ac.BGVersion.Get() + 1)
		})
	} else {
		ac.BGVersion.Set(ac.BGVersion.Get() + 1)
	}
}

// ClearCache drops cached card art and textures so toggling a mod overlay takes effect immediately.
func (ac *ArtCache) ClearCache() {
	ac.mu.Lock()
	ac.cacheGen++
	clear(ac.bitmaps)
	ac.curBytes = 0
	clear(ac.inflight)
	ac.thumbQueue = ac.thumbQueue[:0]
	ac.textures = make(map[string]*ui.Bitmap, 16)
	ac.fieldArt = make(map[uint32]*ui.Bitmap)
	ac.fullCard = make(map[cardArtKey]*ui.Bitmap, maxFullCardCap)
	ac.fullCardInflight = make(map[cardArtKey]bool)
	ac.fullArt = make(map[uint32]*ui.Bitmap)
	ac.fullArtInflight = make(map[uint32]bool)
	ac.lruOrder.Init()
	clear(ac.lruNodes)
	clear(ac.failed)
	ac.mu.Unlock()
	ac.bumpBGVersion()
	ac.bumpFullVersion()
	ac.bumpVersion()
}

// ResolveLocalArtPaths returns the prioritized local file paths for card id under root
// for the given CardArtStyle, honoring enabled mod overlays first and cleanly separating
// OCG (pics/ocg/) and TCG (pics/).
func ResolveLocalArtPaths(root string, id uint32, style CardArtStyle) []string {
	if root == "" || id == 0 {
		return nil
	}
	style = ParseCardArtStyle(string(style))
	var out []string
	styleGroup := func(base string, st CardArtStyle) []string {
		switch st {
		case ArtStyleOCG:
			return []string{
				filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.webp", id)),
				filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.png", id)),
				filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.jpg", id)),
			}
		default: // ArtStyleTCG
			return []string{
				filepath.Join(base, "pics", fmt.Sprintf("%d.jpg", id)),
				filepath.Join(base, "pics", fmt.Sprintf("%d.png", id)),
				filepath.Join(base, "pics", fmt.Sprintf("%d.webp", id)),
			}
		}
	}

	order := []CardArtStyle{ArtStyleOCG, ArtStyleTCG}
	if style == ArtStyleTCG {
		order = []CardArtStyle{ArtStyleTCG, ArtStyleOCG}
	}

	appendRoot := func(base string) {
		for _, st := range order {
			out = append(out, styleGroup(base, st)...)
		}
	}
	for _, ov := range EnabledOverlayDirs(root) {
		appendRoot(ov)
	}
	appendRoot(root)
	return out
}

// DecodeCardArtImage decodes card art from local disk using the unified CardArtStyle
// (including mod overlays and WebP support). Used by ExportDeckPNGWithStyle so exported
// decklists match the in-app card display.
func DecodeCardArtImage(root string, id uint32, style CardArtStyle) image.Image {
	if root == "" || id == 0 {
		return nil
	}
	style = ParseCardArtStyle(string(style))
	for _, p := range ResolveLocalArtPaths(root, id, style) {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 64 {
			continue
		}
		if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil && img != nil {
			return img
		}
	}
	return nil
}

func (ac *ArtCache) loadLocalPrimary(id uint32, style CardArtStyle, maxSide int) *ui.Bitmap {
	normStyle := ParseCardArtStyle(string(style))
	var paths []string
	for _, ov := range EnabledOverlayDirs(ac.root) {
		paths = append(paths, primaryStyleArtPaths(ov, id, normStyle)...)
	}
	paths = append(paths, primaryStyleArtPaths(ac.root, id, normStyle)...)
	return ac.loadLocalFromPaths(paths, maxSide)
}

func (ac *ArtCache) loadLocal(id uint32, style CardArtStyle) *ui.Bitmap {
	return ac.loadLocalMaxSide(id, style, maxCardBitmapSide)
}

func (ac *ArtCache) loadLocalMaxSide(id uint32, style CardArtStyle, maxSide int) *ui.Bitmap {
	return ac.loadLocalFromPaths(ResolveLocalArtPaths(ac.root, id, style), maxSide)
}

func (ac *ArtCache) loadLocalFromPaths(paths []string, maxSide int) *ui.Bitmap {
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 128 {
			continue
		}
		if bm, err := decodeBitmapScaled(raw, maxSide); err == nil {
			// Only release CPU pixels for large full-res/backdrop bitmaps. Compact card thumbnails
			// stay resident (bounded by defaultArtCacheMaxBytes) because Deck/Search grids paint
			// their halved mipmap level while clicking a card into Inspector needs the base image;
			// releasing thumbnails caused synchronous HD disk re-decodes on the UI thread per click.
			if maxSide > maxCardBitmapSide {
				ac.schedulePixelRelease(bm, p, maxSide)
			}
			return bm
		}
	}
	return nil
}

type artDownloadTarget struct {
	url           string
	dest          string
	notFoundGroup string
}

// isSyntheticCardID reports whether id is outside official 8-digit Konami passcodes
// (e.g. EDOPro beta/prerelease 100xxxxxx/101xxxxxx, Rush 160xxxxxx, Skills 300xxxxxx).
// Momobako only indexes official passcodes and frequently stalls/404s on synthetic IDs.
func isSyntheticCardID(id uint32) bool {
	return id >= 100_000_000
}

// isRushCardID reports whether id uses the EDOPro Rush Duel passcode range (160xxxxxx).
func isRushCardID(id uint32) bool {
	return id >= 160_000_000 && id < 170_000_000
}

func (ac *ArtCache) downloadTargets(id uint32, style CardArtStyle) []artDownloadTarget {
	return ac.downloadTargetsFor(id, style, ac.ArtQuality())
}

func (ac *ArtCache) downloadTargetsFor(id uint32, style CardArtStyle, quality CardArtQuality) []artDownloadTarget {
	quality = ParseCardArtQuality(string(quality))
	normStyle := ParseCardArtStyle(string(style))

	// Standard-definition (SD) targets — lightweight defaults.
	// cdn.233.momobako.com/ygoimg/jp/ serves genuine Japanese OCG card art.
	jpWebpSD := artDownloadTarget{
		url:           fmt.Sprintf("https://cdn.233.momobako.com/ygoimg/jp/%d.webp!half", id),
		dest:          filepath.Join(ac.root, "pics", "ocg", fmt.Sprintf("%d.webp", id)),
		notFoundGroup: "jp",
	}
	tcgJpgSD := artDownloadTarget{
		url:           fmt.Sprintf("https://images.ygoprodeck.com/images/cards_small/%d.jpg", id),
		dest:          filepath.Join(ac.root, "pics", fmt.Sprintf("%d.jpg", id)),
		notFoundGroup: "tcg",
	}
	rushPngHD := artDownloadTarget{
		url:           fmt.Sprintf("https://raw.githubusercontent.com/Yoshi80/Rush-HD-Pictures/master/pics/%d.png", id),
		dest:          filepath.Join(ac.root, "pics", fmt.Sprintf("%d.png", id)),
		notFoundGroup: "rush",
	}

	if quality != ArtQualityHD {
		if isRushCardID(id) {
			return []artDownloadTarget{tcgJpgSD, rushPngHD}
		}
		if isSyntheticCardID(id) {
			return []artDownloadTarget{tcgJpgSD}
		}
		if normStyle == ArtStyleTCG {
			return []artDownloadTarget{tcgJpgSD, jpWebpSD}
		}
		return []artDownloadTarget{jpWebpSD, tcgJpgSD}
	}

	// High-definition (HD) targets — opt-in only, with SD fallbacks if an HD asset is absent.
	jpWebpHD := artDownloadTarget{
		url:           fmt.Sprintf("https://cdn.233.momobako.com/ygoimg/jp/%d.webp", id),
		dest:          filepath.Join(ac.root, "pics", "ocg", fmt.Sprintf("%d.webp", id)),
		notFoundGroup: "jp",
	}
	tcgJpgHD := artDownloadTarget{
		url:           fmt.Sprintf("https://images.ygoprodeck.com/images/cards/%d.jpg", id),
		dest:          filepath.Join(ac.root, "pics", fmt.Sprintf("%d.jpg", id)),
		notFoundGroup: "tcg",
	}

	if isRushCardID(id) {
		return []artDownloadTarget{rushPngHD, tcgJpgHD, tcgJpgSD}
	}
	if isSyntheticCardID(id) {
		return []artDownloadTarget{tcgJpgHD, tcgJpgSD}
	}
	if normStyle == ArtStyleTCG {
		return []artDownloadTarget{tcgJpgHD, tcgJpgSD, jpWebpHD, jpWebpSD}
	}
	return []artDownloadTarget{jpWebpHD, jpWebpSD, tcgJpgHD, tcgJpgSD}
}

func (ac *ArtCache) downloadRawAndSave(id uint32, style CardArtStyle) []byte {
	raw, _ := ac.downloadRawAndSaveWithQuality(id, style, ac.ArtQuality())
	return raw
}

func (ac *ArtCache) downloadRawAndSaveWithQuality(id uint32, style CardArtStyle, quality CardArtQuality) ([]byte, string) {
	return ac.downloadRawAndSaveCtx(context.Background(), id, style, quality, false)
}

func (ac *ArtCache) downloadRawAndSaveCtx(ctx context.Context, id uint32, style CardArtStyle, quality CardArtQuality, preferNetworkFallback bool) ([]byte, string) {
	return ac.downloadRawAndSaveWithClient(ctx, ac.client, id, style, quality, preferNetworkFallback, preferNetworkFallback)
}

func (ac *ArtCache) downloadRawAndSaveWithClient(ctx context.Context, client *http.Client, id uint32, style CardArtStyle, quality CardArtQuality, preferNetworkFallback bool, cleanSiblings bool) ([]byte, string) {
	if raw, dest := ac.fetchTargetsAndSave(ctx, client, id, ac.downloadTargetsFor(id, style, quality), cleanSiblings); len(raw) > 0 {
		return raw, dest
	}
	if ctx.Err() != nil {
		return nil, ""
	}
	fbID := ac.resolveArtFallbackID(id)
	if fbID == 0 {
		return nil, ""
	}
	// When not replacing (Download Missing / auto-download), reuse already-downloaded local art
	// for the fallback ID immediately to avoid redundant network requests.
	if !preferNetworkFallback {
		if raw, dest := ac.copyLocalFallbackArt(id, fbID, style); len(raw) > 0 {
			return raw, dest
		}
	}
	// Otherwise download the fallback ID's artwork and save it under id's destination path
	// (and also cache under fbID if missing locally).
	fbTargets := ac.downloadTargetsFor(fbID, style, quality)
	raw, fbDest := ac.fetchTargetsAndSave(ctx, client, fbID, fbTargets, cleanSiblings)
	if len(raw) == 0 {
		return nil, ""
	}
	ext := filepath.Ext(fbDest)
	if ext == "" {
		ext = ".jpg"
	}
	idDest := filepath.Join(filepath.Dir(fbDest), fmt.Sprintf("%d%s", id, ext))
	if idDest != fbDest {
		if err := os.MkdirAll(filepath.Dir(idDest), 0o755); err == nil {
			if err := writeFileAtomic(idDest, raw, 0o644); err == nil {
				if cleanSiblings {
					removeSiblingArtExts(idDest)
				}
				return raw, idDest
			}
		}
	}
	return raw, fbDest
}

func (ac *ArtCache) fetchTargetsAndSave(ctx context.Context, client *http.Client, _ uint32, targets []artDownloadTarget, cleanSiblings bool) ([]byte, string) {
	if client == nil {
		client = ac.client
	}
	var notFound map[string]bool
	for _, t := range targets {
		if t.notFoundGroup != "" && notFound[t.notFoundGroup] {
			continue
		}
		for attempt := 0; attempt < 2; attempt++ {
			if ctx.Err() != nil {
				return nil, ""
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url, nil)
			if err != nil {
				break
			}
			req.Header.Set("User-Agent", "EDOProMod-MyGo/1.0")
			resp, err := client.Do(req)
			if err != nil {
				if attempt == 0 && ctx.Err() == nil {
					select {
					case <-ctx.Done():
						return nil, ""
					case <-time.After(150 * time.Millisecond):
						continue
					}
				}
				break
			}
			// Drain & close body on non-200 so HTTP/1.1 keep-alive / HTTP/2 streams stay reusable.
			if resp.StatusCode != 200 {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				resp.Body.Close()
				if resp.StatusCode == http.StatusNotFound && t.notFoundGroup != "" {
					if notFound == nil {
						notFound = make(map[string]bool, 2)
					}
					notFound[t.notFoundGroup] = true
				}
				if attempt == 0 && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
					select {
					case <-ctx.Done():
						return nil, ""
					case <-time.After(150 * time.Millisecond):
						continue
					}
				}
				break
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
			resp.Body.Close()
			if err != nil || len(body) < 256 {
				if attempt == 0 && err != nil && ctx.Err() == nil {
					select {
					case <-ctx.Done():
						return nil, ""
					case <-time.After(150 * time.Millisecond):
						continue
					}
				}
				break
			}
			if !isValidImageHeader(body) {
				break
			}
			if err := writeFileAtomic(t.dest, body, 0o644); err != nil {
				if mkErr := os.MkdirAll(filepath.Dir(t.dest), 0o755); mkErr != nil {
					break
				}
				if err = writeFileAtomic(t.dest, body, 0o644); err != nil {
					break
				}
			}
			if cleanSiblings {
				removeSiblingArtExts(t.dest)
			}
			return body, t.dest
		}
	}
	return nil, ""
}

func (ac *ArtCache) copyLocalFallbackArt(id, fbID uint32, style CardArtStyle) ([]byte, string) {
	normStyle := ParseCardArtStyle(string(style))
	var paths []string
	// Only reuse local fallback art that matches the requested style so an alt-art or
	// superseded-beta fallback never copies another style's art into pics/ocg/ or pics/.
	for _, ov := range EnabledOverlayDirs(ac.root) {
		paths = append(paths, primaryStyleArtPaths(ov, fbID, normStyle)...)
	}
	paths = append(paths, primaryStyleArtPaths(ac.root, fbID, normStyle)...)
	for _, srcPath := range paths {
		raw, err := os.ReadFile(srcPath)
		if err != nil || len(raw) < 64 {
			continue
		}
		if !isValidImageHeader(raw) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(srcPath))
		if ext == "" {
			ext = ".jpg"
		}
		destDir := primaryArtDestDir(ac.root, normStyle)
		dest := filepath.Join(destDir, fmt.Sprintf("%d%s", id, ext))
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			continue
		}
		if err := writeFileAtomic(dest, raw, 0o644); err != nil {
			continue
		}
		removeSiblingArtExts(dest)
		return raw, dest
	}
	return nil, ""
}

func primaryArtDestDir(root string, style CardArtStyle) string {
	switch ParseCardArtStyle(string(style)) {
	case ArtStyleOCG:
		return filepath.Join(root, "pics", "ocg")
	default:
		return filepath.Join(root, "pics")
	}
}

// removeSiblingArtExts removes stale files for the same card ID with a different image extension
// in the same directory so replacing SD<->HD or JPG<->WebP takes effect immediately.
func removeSiblingArtExts(dest string) {
	dir := filepath.Dir(dest)
	ext := strings.ToLower(filepath.Ext(dest))
	stem := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	for _, other := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		if other == ext {
			continue
		}
		_ = os.Remove(filepath.Join(dir, stem+other))
	}
}

// removeOtherStyleArtCopies removes old downloaded copies of id in other <root>/pics/ style folders
// after a successful Replace Downloaded Art write to dest, preventing duplicate disk bloat across styles.
func removeOtherStyleArtCopies(root string, id uint32, dest string) {
	if root == "" || id == 0 || dest == "" {
		return
	}
	destDir := filepath.Clean(filepath.Dir(dest))
	stem := strconv.FormatUint(uint64(id), 10)
	for _, dir := range localArtDirs(root) {
		if filepath.Clean(dir) == destDir {
			continue
		}
		for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
			_ = os.Remove(filepath.Join(dir, stem+ext))
		}
	}
}

func localArtDirs(base string) []string {
	return []string{
		filepath.Join(base, "pics"),
		filepath.Join(base, "pics", "ocg"),
		filepath.Join(base, "pics", "sc"),
		filepath.Join(base, "pics", "ygopro"),
		filepath.Join(base, "pics", "art"),
		filepath.Join(base, "pics", "cropped"),
	}
}

func (ac *ArtCache) downloadAndSave(id uint32, style CardArtStyle) *ui.Bitmap {
	return ac.downloadAndSaveMaxSide(id, style, maxCardBitmapSide)
}

func (ac *ArtCache) downloadAndSaveMaxSide(id uint32, style CardArtStyle, maxSide int) *ui.Bitmap {
	raw, dest := ac.downloadRawAndSaveWithQuality(id, style, ac.ArtQuality())
	if len(raw) == 0 {
		return nil
	}
	bm, err := decodeBitmapScaled(raw, maxSide)
	if err != nil {
		return nil
	}
	if maxSide > maxCardBitmapSide {
		ac.schedulePixelRelease(bm, dest, maxSide)
	}
	return bm
}

func primaryStyleArtPaths(base string, id uint32, style CardArtStyle) []string {
	switch ParseCardArtStyle(string(style)) {
	case ArtStyleOCG:
		return []string{
			filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.webp", id)),
			filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.png", id)),
			filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.jpg", id)),
		}
	default: // ArtStyleTCG
		return []string{
			filepath.Join(base, "pics", fmt.Sprintf("%d.jpg", id)),
			filepath.Join(base, "pics", fmt.Sprintf("%d.png", id)),
			filepath.Join(base, "pics", fmt.Sprintf("%d.webp", id)),
		}
	}
}

// HasLocalArtForStyle reports whether card id already has a local image file for the given concrete style.
func HasLocalArtForStyle(root string, id uint32, style CardArtStyle) bool {
	if root == "" || id == 0 {
		return false
	}
	checkBase := func(base string) bool {
		for _, p := range primaryStyleArtPaths(base, id, style) {
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() >= 64 {
				return true
			}
		}
		return false
	}
	for _, ov := range EnabledOverlayDirs(root) {
		if checkBase(ov) {
			return true
		}
	}
	return checkBase(root)
}

// HasAnyLocalArt reports whether card id already has any local card art file under pics/ or an enabled overlay.
func HasAnyLocalArt(root string, id uint32) bool {
	if root == "" || id == 0 {
		return false
	}
	stem := strconv.FormatUint(uint64(id), 10)
	checkBase := func(base string) bool {
		for _, dir := range localArtDirs(base) {
			for _, ext := range []string{".webp", ".jpg", ".jpeg", ".png"} {
				if st, err := os.Stat(filepath.Join(dir, stem+ext)); err == nil && !st.IsDir() && st.Size() >= 64 {
					return true
				}
			}
		}
		return false
	}
	for _, ov := range EnabledOverlayDirs(root) {
		if checkBase(ov) {
			return true
		}
	}
	return checkBase(root)
}

func collectLocalArtIDSet(root string, includeOverlays bool) map[uint32]struct{} {
	seen := make(map[uint32]struct{}, 512)
	if root == "" {
		return seen
	}
	scanBase := func(base string) {
		for _, dir := range localArtDirs(base) {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				ext := strings.ToLower(filepath.Ext(e.Name()))
				if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
					continue
				}
				stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
				id64, err := strconv.ParseUint(stem, 10, 32)
				if err != nil || id64 == 0 {
					continue
				}
				if info, err := e.Info(); err == nil && info.Size() < 64 {
					continue
				}
				seen[uint32(id64)] = struct{}{}
			}
		}
	}
	if includeOverlays {
		for _, ov := range EnabledOverlayDirs(root) {
			scanBase(ov)
		}
	}
	scanBase(root)
	return seen
}

// ListDownloadedArtIDs returns a sorted, deduplicated list of card passcodes that currently have
// downloaded card art files under <root>/pics/ (including ocg/, sc/, ygopro/, art/, and cropped/).
func ListDownloadedArtIDs(root string) []uint32 {
	seen := collectLocalArtIDSet(root, false)
	if len(seen) == 0 {
		return nil
	}
	out := make([]uint32, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// CountDownloadedArt returns the number of unique card passcodes with downloaded art under <root>/pics/.
func CountDownloadedArt(root string) int {
	return len(ListDownloadedArtIDs(root))
}

// ArtDownloadProgress reports live progress for a bulk card art download or replace job.
type ArtDownloadProgress struct {
	Total      int
	Completed  int
	Downloaded int
	Skipped    int
	Failed     int
}

// ArtDownloadResult summarizes the outcome of a bulk card art download or replace job.
type ArtDownloadResult struct {
	Total      int
	Downloaded int
	Skipped    int
	Failed     int
	Canceled   bool
}

func collectLocalArtIDSetForStyle(root string, style CardArtStyle, includeOverlays bool) map[uint32]struct{} {
	seen := make(map[uint32]struct{}, 512)
	if root == "" {
		return seen
	}
	normStyle := ParseCardArtStyle(string(style))
	scanBase := func(base string) {
		dir := primaryArtDestDir(base, normStyle)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
				continue
			}
			stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			id64, err := strconv.ParseUint(stem, 10, 32)
			if err != nil || id64 == 0 {
				continue
			}
			if info, err := e.Info(); err == nil && info.Size() < 64 {
				continue
			}
			seen[uint32(id64)] = struct{}{}
		}
	}
	if includeOverlays {
		for _, ov := range EnabledOverlayDirs(root) {
			scanBase(ov)
		}
	}
	scanBase(root)
	return seen
}

// CountDownloadedArtForStyle returns the number of unique card passcodes with downloaded art
// in the primary folder for style (pics/ocg/ for OCG, pics/ for TCG).
func CountDownloadedArtForStyle(root string, style CardArtStyle) int {
	return len(collectLocalArtIDSetForStyle(root, style, false))
}

func collectLocalArtFilePaths(root string) map[uint32][]string {
	files := make(map[uint32][]string, 512)
	if root == "" {
		return files
	}
	for _, dir := range localArtDirs(root) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
				continue
			}
			stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			id64, err := strconv.ParseUint(stem, 10, 32)
			if err != nil || id64 == 0 {
				continue
			}
			id := uint32(id64)
			files[id] = append(files[id], filepath.Join(dir, e.Name()))
		}
	}
	return files
}

// bulkHTTPClients allocates a sharded pool of independent HTTP/2 transports for bulk downloads.
// Go's http.Transport multiplexes all HTTP/2 streams to a host over a single TCP connection, which
// bottlenecks on a single congestion window over high-RTT WAN links (e.g. momobako CDN). Sharding
// across 8-16 independent HTTP/2 transports multiplies bulk throughput by ~2.5-5x without triggering
// CDN throttling, while keeping custom test clients untouched.
func (ac *ArtCache) bulkHTTPClients(style CardArtStyle, quality CardArtQuality, workers int) ([]*http.Client, func()) {
	if ac.client != ac.defaultClient || workers <= 4 {
		return []*http.Client{ac.client}, func() {}
	}
	maxShards := 16
	if style == ArtStyleTCG {
		maxShards = 8
	}
	shards := workers / 5
	if shards < 2 {
		shards = 2
	}
	if shards > maxShards {
		shards = maxShards
	}
	clients := make([]*http.Client, shards)
	for i := range clients {
		clients[i] = newArtHTTPClient()
	}
	cleanup := func() {
		for _, c := range clients {
			if tr, ok := c.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
	}
	return clients, cleanup
}

// BulkDownloadArt downloads card art for ids using the active CardArtStyle and CardArtQuality.
// When replace is false, cards that already have local art for the active style are skipped.
// When replace is true, existing local art is re-downloaded and overwritten, and cached bitmaps are refreshed.
func (ac *ArtCache) BulkDownloadArt(ctx context.Context, ids []uint32, replace bool, workers int, onProgress func(ArtDownloadProgress)) ArtDownloadResult {
	if ac == nil || len(ids) == 0 {
		return ArtDownloadResult{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	effStyle := ac.EffectiveStyle()
	quality := ac.ArtQuality()
	if workers <= 0 {
		if effStyle == ArtStyleTCG {
			workers = 64
		} else if quality == ArtQualityHD {
			workers = 80
		} else {
			workers = 96
		}
	}
	if workers > 96 {
		workers = 96
	}

	// Deduplicate IDs while preserving order.
	seen := make(map[uint32]struct{}, len(ids))
	work := make([]uint32, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		work = append(work, id)
	}
	if len(work) == 0 {
		return ArtDownloadResult{}
	}

	total := len(work)

	// Pre-create all local art folders once so fallback writes never stall on per-card MkdirAll.
	for _, dir := range localArtDirs(ac.root) {
		_ = os.MkdirAll(dir, 0o755)
	}

	var existingLocal map[uint32]struct{}
	var existingFiles map[uint32][]string
	if !replace {
		// Pre-index cards already present in the active style's folder (pics/ocg/ for OCG,
		// pics/ for TCG) so switching to OCG and running Download Missing actually fetches
		// missing OCG art instead of skipping cards that only have TCG copies.
		existingLocal = collectLocalArtIDSetForStyle(ac.root, effStyle, true)
	} else {
		// Pre-index exact existing files across all style folders so replace only unlinks
		// actual stale files instead of issuing ~23 blind os.Remove syscalls per card.
		existingFiles = collectLocalArtFilePaths(ac.root)
	}

	clients, cleanupClients := ac.bulkHTTPClients(effStyle, quality, workers)
	defer cleanupClients()

	var completed atomic.Int64
	var downloaded atomic.Int64
	var skipped atomic.Int64
	var failed atomic.Int64
	var lastEmit atomic.Int64

	emit := func(force bool) {
		if onProgress == nil {
			return
		}
		now := time.Now().UnixNano()
		if !force {
			prev := lastEmit.Load()
			if now-prev < int64(120*time.Millisecond) {
				return
			}
			if !lastEmit.CompareAndSwap(prev, now) {
				return
			}
		} else {
			lastEmit.Store(now)
		}
		onProgress(ArtDownloadProgress{
			Total:      total,
			Completed:  int(completed.Load()),
			Downloaded: int(downloaded.Load()),
			Skipped:    int(skipped.Load()),
			Failed:     int(failed.Load()),
		})
	}
	emit(true)

	processOne := func(client *http.Client, id uint32) {
		if ctx.Err() != nil {
			return
		}
		if !replace {
			if _, present := existingLocal[id]; present {
				skipped.Add(1)
				completed.Add(1)
				emit(false)
				return
			}
		}
		raw, dest := ac.downloadRawAndSaveWithClient(ctx, client, id, effStyle, quality, replace, !replace)
		if ctx.Err() != nil {
			return
		}
		if len(raw) == 0 {
			failed.Add(1)
			completed.Add(1)
			emit(false)
			return
		}
		if replace && dest != "" {
			cleanDest := filepath.Clean(dest)
			for _, oldPath := range existingFiles[id] {
				if filepath.Clean(oldPath) != cleanDest {
					_ = os.Remove(oldPath)
				}
			}
		}
		downloaded.Add(1)
		completed.Add(1)

		// Avoid decoding unseen bulk-downloaded cards into RGBA bitmaps (saves gigabytes of GC churn
		// and keeps RAM flat); always evict any already-resident bitmap for id so newly downloaded
		// OCG/TCG art replaces stale fallback or previous-quality bitmaps immediately.
		ac.mu.Lock()
		key := cardArtKey{id, effStyle}
		delete(ac.failed, key)
		if ac.effectiveStyle == effStyle {
			delete(ac.fullArt, id)
			delete(ac.fullCard, key)
			ac.removeBitmapLocked(key)
		}
		ac.mu.Unlock()
		emit(false)
	}

	// Pre-warm each HTTP/2 shard in parallel with one card so each shard negotiates a single
	// persistent TLS+H2 connection before fanning out all workers across it.
	startIdx := 0
	if workers > 4 && len(work) > 1 {
		warmIDs := make([]uint32, 0, len(clients))
		for startIdx < len(work) && len(warmIDs) < len(clients) && ctx.Err() == nil {
			id := work[startIdx]
			startIdx++
			if !replace {
				if _, present := existingLocal[id]; present {
					skipped.Add(1)
					completed.Add(1)
					continue
				}
			}
			warmIDs = append(warmIDs, id)
		}
		if len(warmIDs) > 0 {
			var warmWG sync.WaitGroup
			for i, id := range warmIDs {
				c := clients[i%len(clients)]
				cid := id
				warmWG.Add(1)
				go func() {
					defer warmWG.Done()
					processOne(c, cid)
				}()
			}
			warmWG.Wait()
		}
	}

	jobs := make(chan uint32, workers*2)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		c := clients[i%len(clients)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				processOne(c, id)
			}
		}()
	}

enqueueLoop:
	for _, id := range work[startIdx:] {
		select {
		case <-ctx.Done():
			break enqueueLoop
		case jobs <- id:
		}
	}
	close(jobs)
	wg.Wait()

	emit(true)
	if downloaded.Load() > 0 {
		ac.bumpVersion()
		ReleaseUnusedMemory()
	}
	return ArtDownloadResult{
		Total:      total,
		Downloaded: int(downloaded.Load()),
		Skipped:    int(skipped.Load()),
		Failed:     int(failed.Load()),
		Canceled:   ctx.Err() != nil,
	}
}

// schedulePixelRelease drops CPU RGBA pixels (+ mipmaps) on the UI thread once the GPU
// renderer has had time to upload the texture, reclaiming nearly 100% of Go heap bitmap RAM
// without prematurely triggering synchronous main-thread re-decodes during burst loads.
func (ac *ArtCache) schedulePixelRelease(bm *ui.Bitmap, path string, maxSide int) {
	if ac == nil || ac.dispatch == nil || bm == nil || path == "" {
		return
	}
	readyAt := time.Now().Add(artPixelReleaseDelay)
	ac.mu.Lock()
	ac.pendingRelease = append(ac.pendingRelease, pendingPixelRelease{
		bm:      weak.Make(bm),
		path:    path,
		maxSide: maxSide,
		readyAt: readyAt,
	})
	if ac.releaseTimer == nil {
		ac.releaseTimer = time.AfterFunc(artPixelReleaseDelay, ac.flushPixelReleases)
	}
	ac.mu.Unlock()
}

func (ac *ArtCache) flushPixelReleases() {
	now := time.Now()
	ac.mu.Lock()
	var due []pendingPixelRelease
	var keep []pendingPixelRelease
	for _, item := range ac.pendingRelease {
		if !now.Before(item.readyAt) {
			due = append(due, item)
		} else {
			keep = append(keep, item)
		}
	}
	ac.pendingRelease = keep
	if len(keep) > 0 {
		wait := keep[0].readyAt.Sub(now)
		if wait < 100*time.Millisecond {
			wait = 100 * time.Millisecond
		}
		ac.releaseTimer = time.AfterFunc(wait, ac.flushPixelReleases)
	} else {
		ac.releaseTimer = nil
	}
	dispatch := ac.dispatch
	ac.mu.Unlock()
	if len(due) == 0 || dispatch == nil {
		return
	}
	dispatch(func() {
		for _, item := range due {
			bm := item.bm.Value()
			if bm == nil {
				continue
			}
			p := item.path
			ms := item.maxSide
			bm.ReleasePixelsWith(func() (image.Image, error) {
				raw, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				return decodeImageDownscaled(raw, ms)
			})
		}
	})
}

func decodeBitmapScaled(raw []byte, maxSide int) (*ui.Bitmap, error) {
	if maxSide > 0 {
		if img, err := decodeImageDownscaled(raw, maxSide); err == nil {
			return ui.NewBitmap(img), nil
		}
	}
	return decodeBitmapBytes(raw)
}

// decodeImageDownscaled decodes raw bytes and resamples with a proper 2-pass separable
// tent filter (golang.org/x/image/draw.BiLinear) plus subtle crispness enhancement for
// card thumbnails so deck/search tiles stay sharp without integer-box stepping artifacts.
func decodeImageDownscaled(raw []byte, maxSide int) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("empty image bounds")
	}
	if maxSide <= 0 || (sw <= maxSide && sh <= maxSide) {
		return img, nil
	}
	dw, dh := maxSide, maxSide
	if sw > sh {
		dh = max(sh*maxSide/sw, 1)
	} else {
		dw = max(sw*maxSide/sh, 1)
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.BiLinear.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	// Apply subtle unsharp crispness to downscaled card thumbnails so small card text & borders
	// remain sharp even after GPU/mipmap sampling.
	if maxSide <= maxCardBitmapSide && (sw*2 >= dw*3 || sh*2 >= dh*3) {
		sharpenThumbRGBA(out)
	}
	return out, nil
}

// sharpenThumbRGBA applies a fast, subtle 5-tap unsharp mask (~25% strength) in-place on a
// compact thumbnail RGBA image (~0.3ms for 261x380), keeping edges crisp without halo ringing.
func sharpenThumbRGBA(img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w < 3 || h < 3 {
		return
	}
	stride := img.Stride
	src := make([]byte, len(img.Pix))
	copy(src, img.Pix)
	dst := img.Pix
	for y := 1; y < h-1; y++ {
		row := y * stride
		up := row - stride
		dn := row + stride
		for x := 1; x < w-1; x++ {
			p := row + x*4
			pl := p - 4
			pr := p + 4
			pu := up + x*4
			pd := dn + x*4
			for c := 0; c < 3; c++ {
				center := int(src[p+c])
				lap := 4*center - int(src[pl+c]) - int(src[pr+c]) - int(src[pu+c]) - int(src[pd+c])
				v := center + (lap >> 4)
				if v < 0 {
					v = 0
				} else if v > 255 {
					v = 255
				}
				dst[p+c] = byte(v)
			}
		}
	}
}

func decodeBitmapBytes(raw []byte) (*ui.Bitmap, error) {
	if bm, err := ui.DecodeBitmap(raw); err == nil {
		return bm, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return ui.NewBitmap(img), nil
}

// makeCardBackBitmap renders a rich classic amber-mahogany vortex sleeve placeholder.
func makeCardBackBitmap() *ui.Bitmap {
	return makeSleeveBitmap(
		color.RGBA{182, 118, 66, 255}, // warm bronze-gold outer frame
		color.RGBA{58, 24, 14, 255},   // deep mahogany inner field
		color.RGBA{168, 72, 32, 255},  // radial vortex glow
		color.RGBA{22, 10, 8, 255},    // dark void center
	)
}

// makeExtraCardBackBitmap renders a royal-amethyst Extra Deck vortex sleeve placeholder.
func makeExtraCardBackBitmap() *ui.Bitmap {
	return makeSleeveBitmap(
		color.RGBA{176, 158, 224, 255}, // silver-lavender outer frame
		color.RGBA{46, 24, 68, 255},    // deep royal violet inner field
		color.RGBA{138, 78, 196, 255},  // radial amethyst glow
		color.RGBA{18, 10, 30, 255},    // dark void center
	)
}

func makeSleeveBitmap(frame, field, glow, core color.RGBA) *ui.Bitmap {
	const w, h = 118, 172
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	lerpU8 := func(a, b uint8, t float64) uint8 {
		if t <= 0 {
			return a
		}
		if t >= 1 {
			return b
		}
		return uint8(float64(a)*(1-t) + float64(b)*t + 0.5)
	}
	mix := func(a, b color.RGBA, t float64) color.RGBA {
		return color.RGBA{
			R: lerpU8(a.R, b.R, t),
			G: lerpU8(a.G, b.G, t),
			B: lerpU8(a.B, b.B, t),
			A: 255,
		}
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			edge := min(min(x, w-1-x), min(y, h-1-y))
			var c color.RGBA
			switch {
			case edge < 5:
				c = frame
			case edge == 5:
				c = mix(frame, core, 0.55)
			default:
				dx := (float64(x) - cx) / 27.0
				dy := (float64(y) - cy) / 44.0
				d := math.Sqrt(dx*dx + dy*dy)
				ang := math.Atan2(dy, dx)
				rays := 0.5 + 0.5*math.Cos(ang*10.0+d*1.8)
				switch {
				case d < 0.88:
					c = core
				case d < 0.98:
					c = mix(core, glow, (d-0.88)/0.10)
				default:
					falloff := math.Exp(-(d - 0.98) * 1.15)
					t := falloff * (0.58 + 0.42*rays)
					c = mix(field, glow, t)
					if edge < 11 {
						vignette := float64(11-edge) / 6.0 * 0.35
						c = mix(c, core, vignette)
					}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}
