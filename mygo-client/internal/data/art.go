package data

import (
	"bytes"
	"container/list"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	defaultArtCacheCap = 512
	artFailedRetryTTL  = 60 * time.Second
	artBumpDebounce    = 32 * time.Millisecond
)

// ArtCache asynchronously loads & caches card artwork bitmaps from ./pics/ocg/ and ./pics/,
// with LRU eviction, debounced UI redraw batching, failed-lookup TTL, and optional HTTP download.
type ArtCache struct {
	root         string
	preferOCG    bool
	allowNetwork bool
	client       *http.Client

	mu               sync.Mutex
	maxEntries       int
	bitmaps          map[uint32]*ui.Bitmap
	lruOrder         *list.List
	lruNodes         map[uint32]*list.Element
	textures         map[string]*ui.Bitmap
	fieldArt         map[uint32]*ui.Bitmap
	fullArt          map[uint32]*ui.Bitmap
	fullArtInflight  map[uint32]bool
	inflight         map[uint32]bool
	failed           map[uint32]time.Time
	cardBack         *ui.Bitmap
	customBG         *ui.Bitmap
	customPlaymat    *ui.Bitmap
	customPlaymat3D  *ui.Bitmap
	defaultPlaymat3D *ui.Bitmap
	playerAvatar     *ui.Bitmap
	bumpPending      bool
	bumpTimer        *time.Timer

	// Version bumps whenever decoded bitmaps arrive so reactive views refresh smoothly.
	Version  *ui.Signal[int]
	dispatch func(func())
	sem      chan struct{}
}

// NewArtCache initializes a card art cache rooted at the EDOProMod asset root.
func NewArtCache(root string, preferOCG bool, dispatch func(func())) *ArtCache {
	ac := &ArtCache{
		root:            root,
		preferOCG:       preferOCG,
		allowNetwork:    true,
		client:          &http.Client{Timeout: 8 * time.Second},
		maxEntries:      defaultArtCacheCap,
		bitmaps:         make(map[uint32]*ui.Bitmap, defaultArtCacheCap),
		lruOrder:        list.New(),
		lruNodes:        make(map[uint32]*list.Element, defaultArtCacheCap),
		textures:        make(map[string]*ui.Bitmap, 16),
		fieldArt:        make(map[uint32]*ui.Bitmap),
		fullArt:         make(map[uint32]*ui.Bitmap),
		fullArtInflight: make(map[uint32]bool),
		inflight:        make(map[uint32]bool),
		failed:          make(map[uint32]time.Time),
		cardBack:        makeCardBackBitmap(),
		Version:         ui.NewSignal(0),
		dispatch:        dispatch,
		sem:             make(chan struct{}, 6),
	}
	// Load custom cover if present
	for _, cand := range []string{
		filepath.Join(root, "textures", "cover.jpg"),
		filepath.Join(root, "textures", "cover.png"),
	} {
		if raw, err := os.ReadFile(cand); err == nil {
			if bm, err := decodeBitmapBytes(raw); err == nil {
				ac.cardBack = bm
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
		if ac.SetCustomPlaymat(cand) {
			break
		}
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

func (ac *ArtCache) putBitmapLocked(id uint32, bm *ui.Bitmap) {
	ac.bitmaps[id] = bm
	delete(ac.failed, id)
	if el, ok := ac.lruNodes[id]; ok {
		ac.lruOrder.MoveToFront(el)
	} else {
		ac.lruNodes[id] = ac.lruOrder.PushFront(id)
	}
	ac.evictOverflowLocked()
}

func (ac *ArtCache) getBitmapLocked(id uint32) (*ui.Bitmap, bool) {
	bm, ok := ac.bitmaps[id]
	if ok {
		if el, exists := ac.lruNodes[id]; exists {
			ac.lruOrder.MoveToFront(el)
		}
	}
	return bm, ok
}

func (ac *ArtCache) evictOverflowLocked() {
	capN := ac.maxEntries
	if capN <= 0 {
		capN = defaultArtCacheCap
	}
	for len(ac.bitmaps) > capN {
		back := ac.lruOrder.Back()
		if back == nil {
			break
		}
		evictID := back.Value.(uint32)
		ac.lruOrder.Remove(back)
		delete(ac.lruNodes, evictID)
		delete(ac.bitmaps, evictID)
	}
}

func (ac *ArtCache) isFailedRecentlyLocked(id uint32, now time.Time) bool {
	ts, ok := ac.failed[id]
	if !ok {
		return false
	}
	if now.Sub(ts) >= artFailedRetryTTL {
		delete(ac.failed, id)
		return false
	}
	return true
}

func (ac *ArtCache) SetPreferOCG(prefer bool) {
	ac.mu.Lock()
	changed := ac.preferOCG != prefer
	ac.preferOCG = prefer
	if changed {
		ac.bitmaps = make(map[uint32]*ui.Bitmap, ac.maxEntries)
		ac.fieldArt = make(map[uint32]*ui.Bitmap)
		ac.lruOrder.Init()
		ac.lruNodes = make(map[uint32]*list.Element, ac.maxEntries)
		ac.failed = make(map[uint32]time.Time)
	}
	ac.mu.Unlock()
	if changed {
		ac.bumpVersion()
	}
}

// FieldArt lazily loads and caches local field-spell backdrop art from pics/field/
// (and pics/ocg/field/ when OCG artwork is preferred). A nil result is cached too,
// keeping missing assets from causing repeated disk reads during duel redraws.
func (ac *ArtCache) FieldArt(code uint32) *ui.Bitmap {
	if code == 0 {
		return nil
	}

	ac.mu.Lock()
	if bm, ok := ac.fieldArt[code]; ok {
		ac.mu.Unlock()
		return bm
	}
	preferOCG := ac.preferOCG
	ac.mu.Unlock()

	neosWebP := filepath.Join(ac.root, "neos-assets", "fields", fmt.Sprintf("%d.webp", code))
	paths := []string{
		filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.png", code)),
		filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.jpg", code)),
		filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.webp", code)),
		filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.png", code)),
		filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.jpg", code)),
		filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.webp", code)),
		neosWebP,
	}
	if preferOCG {
		paths = []string{
			filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.png", code)),
			filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.jpg", code)),
			filepath.Join(ac.root, "pics", "ocg", "field", fmt.Sprintf("%d.webp", code)),
			filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.png", code)),
			filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.jpg", code)),
			filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.webp", code)),
			neosWebP,
		}
	}

	var bm *ui.Bitmap
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if decoded, err := decodeBitmapBytes(raw); err == nil {
			bm = decoded
			break
		}
	}
	// Some art packs only ship illustrations, without a separate field image.
	if bm == nil {
		bm = ac.loadLocalFullArt(code)
	}

	ac.mu.Lock()
	if ac.preferOCG != preferOCG {
		ac.mu.Unlock()
		return ac.FieldArt(code)
	}
	if cached, ok := ac.fieldArt[code]; ok {
		bm = cached
	} else {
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

// GetFullArt returns full/cropped card illustration artwork for the lightbox.
// It checks local pics/art/, pics/cropped/, pics/field/, and neos-assets/art/ first,
// and falls back to cropping the illustration box directly from the local card image.
func (ac *ArtCache) GetFullArt(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	ac.mu.Lock()
	if bm, ok := ac.fullArt[id]; ok && bm != nil {
		ac.mu.Unlock()
		return bm
	}
	preferOCG := ac.preferOCG
	alreadyInflight := ac.fullArtInflight[id]
	if !alreadyInflight {
		ac.fullArtInflight[id] = true
	}
	ac.mu.Unlock()

	if !alreadyInflight {
		go func() {
			ac.sem <- struct{}{}
			defer func() { <-ac.sem }()

			bm := ac.loadLocalFullArt(id)
			if bm == nil {
				bm = ac.cropLocalCardArt(id, preferOCG)
			}

			ac.mu.Lock()
			delete(ac.fullArtInflight, id)
			if bm != nil {
				ac.fullArt[id] = bm
			}
			ac.mu.Unlock()

			if bm != nil {
				ac.scheduleBumpVersion()
			}
		}()
	}

	return ac.Get(id)
}

func (ac *ArtCache) loadLocalFullArt(id uint32) *ui.Bitmap {
	paths := []string{
		filepath.Join(ac.root, "pics", "art", fmt.Sprintf("%d.jpg", id)),
		filepath.Join(ac.root, "pics", "art", fmt.Sprintf("%d.png", id)),
		filepath.Join(ac.root, "pics", "art", fmt.Sprintf("%d.webp", id)),
		filepath.Join(ac.root, "pics", "cropped", fmt.Sprintf("%d.jpg", id)),
		filepath.Join(ac.root, "pics", "cropped", fmt.Sprintf("%d.png", id)),
		filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.jpg", id)),
		filepath.Join(ac.root, "pics", "field", fmt.Sprintf("%d.png", id)),
		filepath.Join(ac.root, "neos-assets", "art", fmt.Sprintf("%d.webp", id)),
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 64 {
			continue
		}
		if bm, err := decodeBitmapBytes(raw); err == nil {
			return bm
		}
	}
	return nil
}

func (ac *ArtCache) cropLocalCardArt(id uint32, preferOCG bool) *ui.Bitmap {
	for _, p := range ac.localPaths(id, preferOCG) {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 64 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			continue
		}
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		if w < 64 || h < 64 {
			continue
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
		return ui.NewBitmap(dst)
	}
	return nil
}

func (ac *ArtCache) CardBack() *ui.Bitmap {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	return ac.cardBack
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
	bm, err := decodeBitmapBytes(raw)
	if err != nil {
		return false
	}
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
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapBytes(raw)
	if err != nil {
		return false
	}
	ac.mu.Lock()
	ac.customBG = bm
	ac.mu.Unlock()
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
				if dec, err := decodeBitmapBytes(raw); err == nil {
					bm = dec
					break
				}
			}
		}
		ac.mu.Lock()
		ac.cardBack = bm
		ac.mu.Unlock()
		ac.bumpVersion()
		return true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	bm, err := decodeBitmapBytes(raw)
	if err != nil {
		return false
	}
	ac.mu.Lock()
	ac.cardBack = bm
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
}

// SetCustomPlaymat loads a custom playmat image (PNG/JPG) and precomputes its 3D perspective projection.
func (ac *ArtCache) SetCustomPlaymat(path string) bool {
	if path == "" {
		ac.mu.Lock()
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
	flatBM := ui.NewBitmap(img)
	warped3D := ui.NewBitmap(WarpPlaymat3D(img, 960, 600))
	ac.mu.Lock()
	ac.customPlaymat = flatBM
	ac.customPlaymat3D = warped3D
	ac.mu.Unlock()
	ac.bumpVersion()
	return true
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
		ac.defaultPlaymat3D = ui.NewBitmap(RenderDefaultPlaymat3D(960, 600))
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

	raw, err := os.ReadFile(ResolveOverlayPath(ac.root, "textures", name))
	var decoded *ui.Bitmap
	if err == nil && len(raw) > 64 {
		decoded, _ = decodeBitmapBytes(raw)
	}
	ac.mu.Lock()
	ac.textures[name] = decoded
	ac.mu.Unlock()
	return decoded
}

// GetSync loads a card bitmap synchronously from local disk (useful for tests & preloading).
func (ac *ArtCache) GetSync(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	ac.mu.Lock()
	if bm, ok := ac.getBitmapLocked(id); ok {
		ac.mu.Unlock()
		return bm
	}
	preferOCG := ac.preferOCG
	cb := ac.cardBack
	ac.mu.Unlock()

	if bm := ac.loadLocal(id, preferOCG); bm != nil {
		ac.mu.Lock()
		ac.putBitmapLocked(id, bm)
		ac.mu.Unlock()
		return bm
	}
	return cb
}

// Get returns the cached bitmap for card id, or returns the card back immediately while kicking
// off an async load (and optional HTTP download) in the background.
func (ac *ArtCache) Get(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.CardBack()
	}
	if ac.dispatch == nil {
		return ac.GetSync(id)
	}
	now := time.Now()
	ac.mu.Lock()
	if bm, ok := ac.getBitmapLocked(id); ok {
		ac.mu.Unlock()
		return bm
	}
	cb := ac.cardBack
	if ac.inflight[id] || ac.isFailedRecentlyLocked(id, now) {
		ac.mu.Unlock()
		return cb
	}
	preferOCG := ac.preferOCG
	allowNet := ac.allowNetwork
	ac.inflight[id] = true
	ac.mu.Unlock()

	go func() {
		ac.sem <- struct{}{}
		defer func() { <-ac.sem }()

		bm := ac.loadLocal(id, preferOCG)
		if bm == nil && allowNet {
			bm = ac.downloadAndSave(id, preferOCG)
		}

		ac.mu.Lock()
		delete(ac.inflight, id)
		if bm != nil {
			ac.putBitmapLocked(id, bm)
		} else {
			ac.failed[id] = time.Now()
		}
		ac.mu.Unlock()

		if bm != nil {
			ac.scheduleBumpVersion()
		}
	}()

	return cb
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

// ClearCache drops cached card art and textures so toggling a mod overlay takes effect immediately.
func (ac *ArtCache) ClearCache() {
	ac.mu.Lock()
	ac.bitmaps = make(map[uint32]*ui.Bitmap, ac.maxEntries)
	ac.textures = make(map[string]*ui.Bitmap, 16)
	ac.fieldArt = make(map[uint32]*ui.Bitmap)
	ac.fullArt = make(map[uint32]*ui.Bitmap)
	ac.lruOrder.Init()
	ac.lruNodes = make(map[uint32]*list.Element, ac.maxEntries)
	ac.failed = make(map[uint32]time.Time)
	ac.mu.Unlock()
	ac.bumpVersion()
}

func (ac *ArtCache) localPaths(id uint32, preferOCG bool) []string {
	var out []string
	appendRoot := func(base string) {
		ocgJpg := filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.jpg", id))
		ocgPng := filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.png", id))
		ocgWebP := filepath.Join(base, "pics", "ocg", fmt.Sprintf("%d.webp", id))
		stdJpg := filepath.Join(base, "pics", fmt.Sprintf("%d.jpg", id))
		stdPng := filepath.Join(base, "pics", fmt.Sprintf("%d.png", id))
		stdWebP := filepath.Join(base, "pics", fmt.Sprintf("%d.webp", id))
		if preferOCG {
			out = append(out, ocgJpg, ocgPng, ocgWebP, stdJpg, stdPng, stdWebP)
		} else {
			out = append(out, stdJpg, stdPng, stdWebP, ocgJpg, ocgPng, ocgWebP)
		}
	}
	for _, ov := range EnabledOverlayDirs(ac.root) {
		appendRoot(ov)
	}
	appendRoot(ac.root)
	return out
}

func (ac *ArtCache) loadLocal(id uint32, preferOCG bool) *ui.Bitmap {
	for _, p := range ac.localPaths(id, preferOCG) {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) < 128 {
			continue
		}
		if bm, err := decodeBitmapBytes(raw); err == nil {
			return bm
		}
	}
	return nil
}

func (ac *ArtCache) downloadAndSave(id uint32, preferOCG bool) *ui.Bitmap {
	type target struct {
		url  string
		dest string
	}
	ocgT := target{
		url:  fmt.Sprintf("https://cdn.233.momobako.com/ygopro/pics/%d.jpg", id),
		dest: filepath.Join(ac.root, "pics", "ocg", fmt.Sprintf("%d.jpg", id)),
	}
	tcgT := target{
		url:  fmt.Sprintf("https://images.ygoprodeck.com/images/cards_small/%d.jpg", id),
		dest: filepath.Join(ac.root, "pics", fmt.Sprintf("%d.jpg", id)),
	}
	targets := []target{tcgT, ocgT}
	if preferOCG {
		targets = []target{ocgT, tcgT}
	}
	for _, t := range targets {
		req, err := http.NewRequest(http.MethodGet, t.url, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "EDOProMod-MyGo/1.0")
		resp, err := ac.client.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || len(body) < 256 {
			continue
		}
		bm, err := decodeBitmapBytes(body)
		if err != nil {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(t.dest), 0o755)
		_ = os.WriteFile(t.dest, body, 0o644)
		return bm
	}
	return nil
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

// makeCardBackBitmap renders a crisp Nordic dark card-back placeholder so missing art still looks sleek.
func makeCardBackBitmap() *ui.Bitmap {
	const w, h = 118, 172
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{22, 27, 38, 255}
	border := color.RGBA{67, 81, 108, 255}
	accent := color.RGBA{136, 192, 208, 255}
	inner := color.RGBA{30, 38, 54, 255}
	cx, cy := float64(w)/2, float64(h)/2

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := bg
			if x < 4 || x >= w-4 || y < 4 || y >= h-4 {
				c = border
			} else if x >= 10 && x < w-10 && y >= 10 && y < h-10 {
				c = inner
				dx := (float64(x) - cx) / 28.0
				dy := (float64(y) - cy) / 46.0
				d := dx*dx + dy*dy
				if d < 0.85 {
					c = color.RGBA{16, 20, 29, 255}
				} else if d < 1.05 {
					c = accent
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}
