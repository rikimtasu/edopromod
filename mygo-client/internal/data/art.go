package data

import (
	"bytes"
	"fmt"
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

// ArtCache asynchronously loads & caches card artwork bitmaps from ./pics/ocg/ and ./pics/,
// with optional background HTTP download for missing art.
type ArtCache struct {
	root         string
	preferOCG    bool
	allowNetwork bool
	client       *http.Client

	mu       sync.RWMutex
	bitmaps  map[uint32]*ui.Bitmap
	textures map[string]*ui.Bitmap
	inflight map[uint32]bool
	failed   map[uint32]bool
	cardBack *ui.Bitmap
	customBG *ui.Bitmap

	// Version bumps whenever a new bitmap finishes decoding so reactive views refresh smoothly.
	Version  *ui.Signal[int]
	dispatch func(func())
	sem      chan struct{}
}

// NewArtCache initializes a card art cache rooted at the EDOProMod asset root.
func NewArtCache(root string, preferOCG bool, dispatch func(func())) *ArtCache {
	ac := &ArtCache{
		root:         root,
		preferOCG:    preferOCG,
		allowNetwork: true,
		client:       &http.Client{Timeout: 8 * time.Second},
		bitmaps:      make(map[uint32]*ui.Bitmap, 512),
		textures:     make(map[string]*ui.Bitmap, 16),
		inflight:     make(map[uint32]bool),
		failed:       make(map[uint32]bool),
		cardBack:     makeCardBackBitmap(),
		Version:      ui.NewSignal(0),
		dispatch:     dispatch,
		sem:          make(chan struct{}, 6),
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
	return ac
}

func (ac *ArtCache) SetPreferOCG(prefer bool) {
	ac.mu.Lock()
	changed := ac.preferOCG != prefer
	ac.preferOCG = prefer
	if changed {
		ac.bitmaps = make(map[uint32]*ui.Bitmap, 512)
		ac.failed = make(map[uint32]bool)
	}
	ac.mu.Unlock()
	if changed {
		ac.bumpVersion()
	}
}

func (ac *ArtCache) SetAllowNetwork(allow bool) {
	ac.mu.Lock()
	ac.allowNetwork = allow
	ac.mu.Unlock()
}

func (ac *ArtCache) CardBack() *ui.Bitmap {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	return ac.cardBack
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

// Texture lazily loads and caches a named texture from ./textures/ (e.g. "bg_menu.png", "bg.png").
func (ac *ArtCache) Texture(name string) *ui.Bitmap {
	ac.mu.RLock()
	if (name == "bg.png" || name == "bg_menu.png") && ac.customBG != nil {
		bm := ac.customBG
		ac.mu.RUnlock()
		return bm
	}
	if bm, ok := ac.textures[name]; ok {
		ac.mu.RUnlock()
		return bm
	}
	ac.mu.RUnlock()

	raw, err := os.ReadFile(filepath.Join(ac.root, "textures", name))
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
		return ac.cardBack
	}
	ac.mu.RLock()
	if bm, ok := ac.bitmaps[id]; ok {
		ac.mu.RUnlock()
		return bm
	}
	preferOCG := ac.preferOCG
	ac.mu.RUnlock()

	if bm := ac.loadLocal(id, preferOCG); bm != nil {
		ac.mu.Lock()
		ac.bitmaps[id] = bm
		ac.mu.Unlock()
		return bm
	}
	return ac.cardBack
}

// Get returns the cached bitmap for card id, or returns the card back immediately while kicking
// off an async load (and optional HTTP download) in the background.
func (ac *ArtCache) Get(id uint32) *ui.Bitmap {
	if id == 0 {
		return ac.cardBack
	}
	if ac.dispatch == nil {
		return ac.GetSync(id)
	}
	ac.mu.RLock()
	if bm, ok := ac.bitmaps[id]; ok {
		ac.mu.RUnlock()
		return bm
	}
	if ac.inflight[id] || ac.failed[id] {
		ac.mu.RUnlock()
		return ac.cardBack
	}
	preferOCG := ac.preferOCG
	allowNet := ac.allowNetwork
	ac.mu.RUnlock()

	ac.mu.Lock()
	if bm, ok := ac.bitmaps[id]; ok {
		ac.mu.Unlock()
		return bm
	}
	if ac.inflight[id] || ac.failed[id] {
		ac.mu.Unlock()
		return ac.cardBack
	}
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
			ac.bitmaps[id] = bm
		} else {
			ac.failed[id] = true
		}
		ac.mu.Unlock()

		if bm != nil {
			ac.bumpVersion()
		}
	}()

	return ac.cardBack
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

func (ac *ArtCache) localPaths(id uint32, preferOCG bool) []string {
	ocgJpg := filepath.Join(ac.root, "pics", "ocg", fmt.Sprintf("%d.jpg", id))
	ocgPng := filepath.Join(ac.root, "pics", "ocg", fmt.Sprintf("%d.png", id))
	stdJpg := filepath.Join(ac.root, "pics", fmt.Sprintf("%d.jpg", id))
	stdPng := filepath.Join(ac.root, "pics", fmt.Sprintf("%d.png", id))
	if preferOCG {
		return []string{ocgJpg, ocgPng, stdJpg, stdPng}
	}
	return []string{stdJpg, stdPng, ocgJpg, ocgPng}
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
