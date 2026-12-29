package data

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestArtCacheLRUAndFailedTTL(t *testing.T) {
	ac := NewArtCache(t.TempDir(), false, nil)
	ac.SetMaxEntries(16)

	bm := makeCardBackBitmap()
	key := func(id uint32) cardArtKey { return cardArtKey{id, ArtStyleTCG} }
	ac.mu.Lock()
	for id := uint32(1); id <= 20; id++ {
		ac.putBitmapLocked(key(id), bm)
	}
	ac.mu.Unlock()

	if got := ac.Len(); got != 16 {
		t.Fatalf("expected ArtCache LRU len=16, got %d", got)
	}
	ac.mu.Lock()
	_, hasOldest := ac.bitmaps[key(1)]
	_, hasNewest := ac.bitmaps[key(20)]
	ac.mu.Unlock()
	if hasOldest {
		t.Fatalf("expected oldest entry id=1 to be evicted")
	}
	if !hasNewest {
		t.Fatalf("expected newest entry id=20 to remain cached")
	}

	// Failed retry TTL should expire entries older than artFailedRetryTTL.
	now := time.Now()
	ac.mu.Lock()
	ac.failed[key(42)] = now.Add(-artFailedRetryTTL - time.Second)
	ac.failed[key(43)] = now
	expired := ac.isFailedRecentlyLocked(key(42), now)
	stillFresh := ac.isFailedRecentlyLocked(key(43), now)
	ac.mu.Unlock()
	if expired {
		t.Fatalf("expected expired failed entry 42 to be retryable")
	}
	if !stillFresh {
		t.Fatalf("expected recent failed entry 43 to stay suppressed")
	}
}

func TestCustomPlayerAvatarLoadsResetsAndKeepsLastValidImage(t *testing.T) {
	root := t.TempDir()
	avatarPath := filepath.Join(root, "avatar.png")
	avatar := image.NewRGBA(image.Rect(0, 0, 24, 24))
	avatar.SetRGBA(12, 12, color.RGBA{R: 40, G: 160, B: 220, A: 255})
	file, err := os.Create(avatarPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, avatar); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	ac := NewArtCache(root, false, nil)
	if !ac.SetCustomPlayerAvatar(avatarPath) {
		t.Fatal("SetCustomPlayerAvatar rejected a valid PNG")
	}
	loaded := ac.PlayerAvatar()
	if loaded == nil {
		t.Fatal("PlayerAvatar returned nil after loading a valid PNG")
	}
	if ac.SetCustomPlayerAvatar(filepath.Join(root, "missing.png")) {
		t.Fatal("SetCustomPlayerAvatar accepted a missing file")
	}
	if ac.PlayerAvatar() != loaded {
		t.Fatal("invalid avatar selection replaced the last valid avatar")
	}
	if !ac.SetCustomPlayerAvatar("") || ac.PlayerAvatar() != nil {
		t.Fatal("clearing the avatar did not restore the default state")
	}
}

func TestUnifiedCardArtStyleResolutionAndCacheInvalidation(t *testing.T) {
	styles := AllCardArtStyles()
	if len(styles) != 2 || styles[0] != ArtStyleOCG || styles[1] != ArtStyleTCG {
		t.Fatalf("AllCardArtStyles() = %v, want [ocg tcg]", styles)
	}
	if got := ParseCardArtStyle("OCG (Japanese)"); got != ArtStyleOCG {
		t.Fatalf("ParseCardArtStyle(OCG) = %q, want %q", got, ArtStyleOCG)
	}
	if got := ParseCardArtStyle("TCG (English)"); got != ArtStyleTCG {
		t.Fatalf("ParseCardArtStyle(TCG) = %q, want %q", got, ArtStyleTCG)
	}
	// Legacy/removed styles normalize cleanly to OCG instead of unknown modes.
	if got := ParseCardArtStyle("Full Artwork (Cropped)"); got != ArtStyleOCG {
		t.Fatalf("ParseCardArtStyle(legacy Artwork) = %q, want %q", got, ArtStyleOCG)
	}

	root := t.TempDir()
	writePNG := func(rel string, w, h int, c color.RGBA) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		f, err := os.Create(full)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}

	// Distinct dimensions let us verify which unified art style loaded cleanly.
	writePNG(filepath.Join("pics", "100.png"), 100, 145, color.RGBA{R: 20, G: 80, B: 200, A: 255})
	writePNG(filepath.Join("pics", "ocg", "100.png"), 110, 160, color.RGBA{R: 200, G: 40, B: 40, A: 255})

	ac := NewArtCacheWithStyle(root, ArtStyleTCG, "English", nil)
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected TCG art")
	} else if w, h := bm.Size(); w != 100 || h != 145 {
		t.Fatalf("TCG size = %dx%d, want 100x145", w, h)
	}

	// Switching to OCG invalidates cache and picks pics/ocg/100.png!
	ac.SetArtStyle(ArtStyleOCG, "English")
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected OCG art")
	} else if w, h := bm.Size(); w != 110 || h != 160 {
		t.Fatalf("OCG size = %dx%d, want 110x160", w, h)
	}

	// DecodeCardArtImage (used by ExportDeckPNGWithStyle) matches the exact same unified pipeline!
	if img := DecodeCardArtImage(root, 100, ArtStyleOCG); img == nil || img.Bounds().Dx() != 110 {
		t.Fatalf("DecodeCardArtImage(OCG) unexpected: %v", img)
	}
	if img := DecodeCardArtImage(root, 100, ArtStyleTCG); img == nil || img.Bounds().Dx() != 100 {
		t.Fatalf("DecodeCardArtImage(TCG) unexpected: %v", img)
	}
}

func TestFullCardLoadsCrispHDAlongsideCompactThumbnail(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pics", "ocg"), 0o755); err != nil {
		t.Fatal(err)
	}
	hdCard := makeTestPNGBytes(t, 680, 986, color.RGBA{R: 180, G: 50, B: 50, A: 255})
	if err := os.WriteFile(filepath.Join(root, "pics", "ocg", "100.png"), hdCard, 0o644); err != nil {
		t.Fatal(err)
	}
	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)
	ac.SetAllowNetwork(false)

	thumb := ac.GetSync(100)
	if tw, th := thumb.Size(); tw > maxCardBitmapSide || th > maxCardBitmapSide {
		t.Fatalf("thumbnail should be downscaled <= %dpx, got %dx%d", maxCardBitmapSide, tw, th)
	}
	full := ac.GetFullCard(100)
	if fw, fh := full.Size(); fw != 680 || fh != 986 {
		t.Fatalf("GetFullCard should preserve native 680x986 HD resolution, got %dx%d", fw, fh)
	}
}

func makeTestPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((int(c.R) + x*3) % 256),
				G: uint8((int(c.G) + y*5) % 256),
				B: uint8((int(c.B) + (x ^ y)) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCardArtQualitySDDefaultAndHDOptIn(t *testing.T) {
	root := t.TempDir()
	ac := NewArtCacheWithStyle(root, ArtStyleTCG, "English", nil)
	if got := ac.ArtQuality(); got != ArtQualitySD {
		t.Fatalf("default ArtQuality = %q, want %q", got, ArtQualitySD)
	}

	// In SD mode, targets must never hit HD URLs.
	for _, st := range []CardArtStyle{ArtStyleTCG, ArtStyleOCG} {
		targets := ac.downloadTargetsFor(89631139, st, ArtQualitySD)
		if len(targets) == 0 {
			t.Fatalf("SD targets empty for %q", st)
		}
		for _, tgt := range targets {
			if strings.Contains(tgt.url, "/images/cards/") || strings.Contains(tgt.url, "/images/cards_cropped/") {
				t.Fatalf("SD target for %q unexpectedly used HD ygoprodeck URL: %s", st, tgt.url)
			}
			if strings.Contains(tgt.url, "cdn.233.momobako.com") && !strings.HasSuffix(tgt.url, "!half") {
				t.Fatalf("SD target for %q unexpectedly used non-half momobako URL: %s", st, tgt.url)
			}
		}
	}

	// In HD mode, primary target must be HD for every style.
	if got := ac.downloadTargetsFor(89631139, ArtStyleTCG, ArtQualityHD)[0].url; !strings.Contains(got, "/images/cards/89631139.jpg") {
		t.Fatalf("HD TCG primary URL = %q, want /images/cards/", got)
	}
	if got := ac.downloadTargetsFor(89631139, ArtStyleOCG, ArtQualityHD)[0].url; got != "https://cdn.233.momobako.com/ygoimg/jp/89631139.webp" {
		t.Fatalf("HD OCG primary URL = %q", got)
	}
}

func TestBulkDownloadArtMissingAndReplace(t *testing.T) {
	root := t.TempDir()
	sdImg := makeTestPNGBytes(t, 80, 116, color.RGBA{R: 30, G: 90, B: 200, A: 255})
	hdImg := makeTestPNGBytes(t, 200, 290, color.RGBA{R: 220, G: 60, B: 40, A: 255})

	var mu sync.Mutex
	var requested []string

	ac := NewArtCacheWithStyle(root, ArtStyleTCG, "English", nil)
	ac.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			mu.Lock()
			requested = append(requested, req.URL.String())
			mu.Unlock()
			payload := sdImg
			if strings.Contains(req.URL.Path, "/images/cards/") || (strings.Contains(req.URL.Host, "momobako") && !strings.HasSuffix(req.URL.String(), "!half")) {
				payload = hdImg
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	// Pre-seed card 100 locally (SD) so Download Missing skips it and only fetches card 200.
	if err := os.MkdirAll(filepath.Join(root, "pics"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pics", "100.jpg"), sdImg, 0o644); err != nil {
		t.Fatal(err)
	}

	res := ac.BulkDownloadArt(context.Background(), []uint32{100, 200, 200}, false, 2, nil)
	if res.Total != 2 || res.Skipped != 1 || res.Downloaded != 1 || res.Failed != 0 {
		t.Fatalf("Download Missing result = %+v, want Total=2 Skipped=1 Downloaded=1 Failed=0", res)
	}
	if len(requested) != 1 || !strings.Contains(requested[0], "/images/cards_small/200.jpg") {
		t.Fatalf("unexpected SD requests: %v", requested)
	}

	// ListDownloadedArtIDs should discover both 100 and 200.
	ids := ListDownloadedArtIDs(root)
	if len(ids) != 2 || ids[0] != 100 || ids[1] != 200 {
		t.Fatalf("ListDownloadedArtIDs = %v, want [100 200]", ids)
	}

	// Switch to HD and run Replace Downloaded -> both 100 and 200 must be re-downloaded in HD and refreshed in cache.
	requested = nil
	ac.SetArtQuality(ArtQualityHD)
	rep := ac.BulkDownloadArt(context.Background(), ids, true, 2, nil)
	if rep.Total != 2 || rep.Downloaded != 2 || rep.Skipped != 0 || rep.Failed != 0 {
		t.Fatalf("Replace Downloaded result = %+v, want Total=2 Downloaded=2", rep)
	}
	for _, u := range requested {
		if !strings.Contains(u, "/images/cards/") {
			t.Fatalf("Replace in HD requested non-HD URL: %s", u)
		}
	}
	if bm := ac.GetSync(100); bm == nil {
		t.Fatal("expected replaced HD bitmap for 100")
	} else if w, h := bm.Size(); w != 200 || h != 290 {
		t.Fatalf("card 100 bitmap after HD replace = %dx%d, want 200x290", w, h)
	}

	// Verify style-specific Download Missing skips cards already present in the active style
	// (pics/ocg/100.jpg) while downloading cards that only exist in the other style (pics/200.jpg)
	// or are missing altogether (300), and evicts any stale cached fallback bitmap immediately.
	if err := os.MkdirAll(filepath.Join(root, "pics", "ocg"), 0o755); err != nil {
		t.Fatal(err)
	}
	staleJpg := filepath.Join(root, "pics", "ocg", "100.jpg")
	if err := os.WriteFile(staleJpg, sdImg, 0o644); err != nil {
		t.Fatal(err)
	}
	// Card 200 currently exists only in pics/200.jpg (TCG). Switching to OCG and running
	// Download Missing must skip 100 (already in pics/ocg/) and download BOTH 200 and 300 into pics/ocg/.
	requested = nil
	ac.SetArtStyle(ArtStyleOCG, "Japanese")
	crossMissing := ac.BulkDownloadArt(context.Background(), []uint32{100, 200, 300}, false, 2, nil)
	if crossMissing.Total != 3 || crossMissing.Skipped != 1 || crossMissing.Downloaded != 2 || crossMissing.Failed != 0 {
		t.Fatalf("OCG Download Missing = %+v, want Total=3 Skipped=1 Downloaded=2 Failed=0", crossMissing)
	}
	if len(requested) != 2 {
		t.Fatalf("expected 200 and 300 to be requested for OCG, got %v", requested)
	}
	if _, err := os.Stat(filepath.Join(root, "pics", "ocg", "200.webp")); err != nil {
		t.Fatalf("expected pics/ocg/200.webp to be downloaded: %v", err)
	}

	// Replace Downloaded in OCG writes pics/ocg/100.webp and removes stale pics/ocg/100.jpg and pics/100.jpg.
	_ = ac.BulkDownloadArt(context.Background(), []uint32{100}, true, 1, nil)
	if _, err := os.Stat(staleJpg); !os.IsNotExist(err) {
		t.Fatalf("expected stale sibling %s to be removed after writing .webp", staleJpg)
	}
	if _, err := os.Stat(filepath.Join(root, "pics", "100.jpg")); !os.IsNotExist(err) {
		t.Fatalf("expected old TCG copy pics/100.jpg to be removed after OCG replace")
	}
	if _, err := os.Stat(filepath.Join(root, "pics", "ocg", "100.webp")); err != nil {
		t.Fatalf("expected new pics/ocg/100.webp to exist: %v", err)
	}
}

func TestArtFallbackAliasAndReleasedBetaIDs(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			46986414:  {ID: 46986414, Name: "Dark Magician"},
			46986409:  {ID: 46986409, Alias: 46986414, Name: "Dark Magician"},
			91583378:  {ID: 91583378, Name: "Exodia the Obliterator"},
			100459001: {ID: 100459001, Name: "Exodia the Obliterator"},
			76812113:  {ID: 76812113, Name: "Harpie Lady"},
			91932350:  {ID: 91932350, Alias: 76812113, Name: "Harpie Lady 1"},
		},
	}

	if got := db.ArtFallbackID(46986409); got != 46986414 {
		t.Fatalf("alt-art fallback(46986409) = %d, want 46986414", got)
	}
	if got := db.ArtFallbackID(100459001); got != 91583378 {
		t.Fatalf("superseded beta fallback(100459001) = %d, want 91583378", got)
	}
	if got := db.ArtFallbackID(91932350); got != 0 {
		t.Fatalf("name-condition card Harpie Lady 1 must not fall back to Harpie Lady, got %d", got)
	}

	root := t.TempDir()
	sdImg := makeTestPNGBytes(t, 80, 116, color.RGBA{R: 40, G: 110, B: 210, A: 255})
	hdImg := makeTestPNGBytes(t, 200, 290, color.RGBA{R: 210, G: 70, B: 50, A: 255})

	// Seed 46986414 locally in SD.
	if err := os.MkdirAll(filepath.Join(root, "pics"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pics", "46986414.jpg"), sdImg, 0o644); err != nil {
		t.Fatal(err)
	}

	ac := NewArtCacheWithStyle(root, ArtStyleTCG, "English", nil)
	ac.SetFallbackResolver(db.ArtFallbackID)
	ac.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			u := req.URL.String()
			// Synthetic alt-art and beta IDs 404 on every CDN; canonical/released IDs succeed.
			if strings.Contains(u, "46986409") || strings.Contains(u, "100459001") {
				return &http.Response{
					StatusCode: 404,
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
				}, nil
			}
			payload := sdImg
			if strings.Contains(req.URL.Path, "/images/cards/") {
				payload = hdImg
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	// Download Missing for synthetic alt-art 46986409 + superseded beta 100459001 should BOTH succeed.
	res := ac.BulkDownloadArt(context.Background(), []uint32{46986409, 100459001}, false, 2, nil)
	if res.Downloaded != 2 || res.Failed != 0 {
		t.Fatalf("BulkDownloadArt with fallback = %+v, want Downloaded=2 Failed=0", res)
	}
	if _, err := os.Stat(filepath.Join(root, "pics", "46986409.jpg")); err != nil {
		t.Fatalf("expected fallback art saved for 46986409: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "pics", "100459001.jpg")); err != nil {
		t.Fatalf("expected fallback art saved for 100459001: %v", err)
	}

	// Replace Downloaded in HD mode must fetch 46986414 fresh in HD (200x290), not reuse stale SD file.
	ac.SetArtQuality(ArtQualityHD)
	rep := ac.BulkDownloadArt(context.Background(), []uint32{46986409}, true, 1, nil)
	if rep.Downloaded != 1 || rep.Failed != 0 {
		t.Fatalf("Replace Downloaded HD fallback = %+v, want Downloaded=1 Failed=0", rep)
	}
	if bm := ac.GetSync(46986409); bm == nil {
		t.Fatal("expected HD bitmap for 46986409")
	} else if w, h := bm.Size(); w != 200 || h != 290 {
		t.Fatalf("46986409 bitmap after HD replace = %dx%d, want 200x290", w, h)
	}
}

func TestBulkDownloadArtDoesNotBloatBitmapCacheAndPrewarmsH2(t *testing.T) {
	root := t.TempDir()
	sdImg := makeTestPNGBytes(t, 80, 116, color.RGBA{R: 50, G: 130, B: 210, A: 255})
	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)
	if ac.maxEntries > 160 {
		t.Fatalf("expected lean default ArtCache cap <= 160, got %d", ac.maxEntries)
	}
	ac.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(sdImg)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	ids := make([]uint32, 30)
	for i := range ids {
		ids[i] = uint32(10000 + i)
	}
	res := ac.BulkDownloadArt(context.Background(), ids, false, 48, nil)
	if res.Downloaded != 30 || res.Failed != 0 {
		t.Fatalf("expected 30 downloaded, got %+v", res)
	}
	// Bulk download must NOT decode/stuff unseen cards into in-memory RGBA bitmaps!
	if got := ac.Len(); got != 0 {
		t.Fatalf("expected ArtCache.Len() == 0 after background bulk download, got %d", got)
	}
	if !isValidImageHeader(sdImg) {
		t.Fatal("isValidImageHeader rejected valid PNG")
	}
	if isValidImageHeader([]byte("<html>404 not found</html>")) {
		t.Fatal("isValidImageHeader accepted non-image HTML payload")
	}
}

func TestArtCacheDownscalesOversizedCardsAndBoundsBytes(t *testing.T) {
	root := t.TempDir()
	hdImg := makeTestPNGBytes(t, 813, 1185, color.RGBA{R: 120, G: 80, B: 200, A: 255})
	picsDir := filepath.Join(root, "pics")
	if err := os.MkdirAll(picsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		if err := os.WriteFile(filepath.Join(picsDir, fmt.Sprintf("%d.png", 50000+i)), hdImg, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ac := NewArtCacheWithStyle(root, ArtStyleTCG, "English", nil)
	// Restrict byte budget to ~6 MB to verify byte-cap eviction kicks in well before maxEntries.
	ac.mu.Lock()
	ac.maxBytes = 6 << 20
	ac.mu.Unlock()

	for i := 0; i < 40; i++ {
		bm := ac.GetSync(uint32(50000 + i))
		if bm == nil {
			t.Fatalf("card %d returned nil bitmap", 50000+i)
		}
		w, h := bm.Size()
		if w > maxCardBitmapSide || h > maxCardBitmapSide {
			t.Fatalf("expected downscaled card bitmap <= %dpx, got %dx%d", maxCardBitmapSide, w, h)
		}
	}
	if got := ac.CacheBytes(); got > 6<<20 {
		t.Fatalf("expected ArtCache.CacheBytes() <= 6 MiB, got %d", got)
	}
	if got := ac.Len(); got >= 40 {
		t.Fatalf("expected byte-budget eviction to trim cache below 40 entries, got %d", got)
	}
}

func TestOCGArtNeverDownloadsChineseCDNsAndPrefersJapaneseWebP(t *testing.T) {
	root := t.TempDir()
	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)

	// Neither OCG nor TCG download chains may ever hit Chinese YGOPro/SC CDNs,
	// and /ygopro/pics/ must never appear in any target.
	for _, q := range []CardArtQuality{ArtQualitySD, ArtQualityHD} {
		for _, st := range AllCardArtStyles() {
			for _, tgt := range ac.downloadTargetsFor(89631139, st, q) {
				if strings.Contains(tgt.url, "/ygopro/pics/") ||
					strings.Contains(tgt.url, "/ygoimg/ygopro/") ||
					strings.Contains(tgt.url, "/ygoimg/sc/") {
					t.Fatalf("style=%q quality=%q unexpectedly included Chinese CDN URL %s", st, q, tgt.url)
				}
			}
		}
	}

	// HD OCG must try Japanese HD then Japanese SD before falling back to TCG English.
	hdOCG := ac.downloadTargetsFor(89631139, ArtStyleOCG, ArtQualityHD)
	if len(hdOCG) < 3 ||
		hdOCG[0].url != "https://cdn.233.momobako.com/ygoimg/jp/89631139.webp" ||
		hdOCG[1].url != "https://cdn.233.momobako.com/ygoimg/jp/89631139.webp!half" ||
		!strings.Contains(hdOCG[2].url, "images.ygoprodeck.com") {
		t.Fatalf("unexpected HD OCG fallback order: %+v", hdOCG)
	}

	// ResolveLocalArtPaths for OCG must prioritize pics/ocg/<id>.webp over legacy pics/ocg/<id>.jpg,
	// and only fall back to TCG (never Chinese pics/ygopro/ or pics/sc/).
	paths := ResolveLocalArtPaths(root, 89631139, ArtStyleOCG)
	if len(paths) < 4 || !strings.HasSuffix(filepath.ToSlash(paths[0]), "/pics/ocg/89631139.webp") {
		t.Fatalf("OCG local paths should check .webp first, got %v", paths[:min(4, len(paths))])
	}
	for _, p := range paths {
		slash := filepath.ToSlash(p)
		if strings.Contains(slash, "/pics/ygopro/") || strings.Contains(slash, "/pics/sc/") {
			t.Fatalf("OCG local paths should not include Chinese folders: %s", p)
		}
	}

	// Transient 503 on ygoimg/jp should retry Japanese once instead of immediately downgrading to TCG.
	jpImg := makeTestPNGBytes(t, 90, 130, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	tcgImg := makeTestPNGBytes(t, 80, 116, color.RGBA{R: 40, G: 80, B: 200, A: 255})
	var mu sync.Mutex
	jpCalls := 0
	tcgCalls := 0
	ac.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			mu.Lock()
			defer mu.Unlock()
			if strings.Contains(req.URL.Path, "/ygoimg/jp/") {
				jpCalls++
				if jpCalls == 1 {
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Body:       io.NopCloser(strings.NewReader("busy")),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(bytes.NewReader(jpImg)),
					Header:     make(http.Header),
				}, nil
			}
			tcgCalls++
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(tcgImg)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	raw, dest := ac.downloadRawAndSaveWithQuality(14558127, ArtStyleOCG, ArtQualitySD)
	if len(raw) == 0 || !strings.HasSuffix(filepath.ToSlash(dest), "/pics/ocg/14558127.webp") {
		t.Fatalf("expected retry to save Japanese OCG webp, got len=%d dest=%q", len(raw), dest)
	}
	if jpCalls != 2 || tcgCalls != 0 {
		t.Fatalf("expected 2 jp attempts and 0 tcg fallback attempts, got jp=%d tcg=%d", jpCalls, tcgCalls)
	}

	// Alt-art fallback in OCG mode must NOT copy a Chinese pics/ygopro/ image into pics/ocg/.
	if err := os.MkdirAll(filepath.Join(root, "pics", "ygopro"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pics", "ygopro", "46986414.webp"), tcgImg, 0o644); err != nil {
		t.Fatal(err)
	}
	if rawCopy, copyDest := ac.copyLocalFallbackArt(46986409, 46986414, ArtStyleOCG); len(rawCopy) != 0 || copyDest != "" {
		t.Fatalf("copyLocalFallbackArt(OCG) copied cross-style Chinese art: dest=%q", copyDest)
	}
}

func TestBulkDownloadOptimizationSyntheticIDsAndHD404ShortCircuit(t *testing.T) {
	root := t.TempDir()
	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)

	// Synthetic beta IDs (>= 100_000_000) must skip Momobako directly to avoid 12s timeouts.
	for _, q := range []CardArtQuality{ArtQualitySD, ArtQualityHD} {
		for _, tgt := range ac.downloadTargetsFor(100465001, ArtStyleOCG, q) {
			if strings.Contains(tgt.url, "momobako") {
				t.Fatalf("synthetic beta ID in OCG %q should skip momobako, got %s", q, tgt.url)
			}
		}
	}

	// Default bulk client pool shards across multiple HTTP/2 transports.
	shardsOCG, cleanOCG := ac.bulkHTTPClients(ArtStyleOCG, ArtQualitySD, 96)
	defer cleanOCG()
	if len(shardsOCG) != 16 {
		t.Fatalf("expected 16 OCG H2 shards, got %d", len(shardsOCG))
	}
	shardsTCG, cleanTCG := ac.bulkHTTPClients(ArtStyleTCG, ArtQualitySD, 64)
	defer cleanTCG()
	if len(shardsTCG) != 8 {
		t.Fatalf("expected 8 TCG H2 shards, got %d", len(shardsTCG))
	}

	// In HD mode, a definite 404 on jpWebpHD must skip jpWebpSD (!half) and move directly to TCG.
	tcgImg := makeTestPNGBytes(t, 80, 116, color.RGBA{R: 40, G: 80, B: 200, A: 255})
	var requested []string
	ac.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requested = append(requested, req.URL.String())
			if strings.Contains(req.URL.Host, "momobako") {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(tcgImg)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	raw, _ := ac.downloadRawAndSaveWithQuality(12345678, ArtStyleOCG, ArtQualityHD)
	if len(raw) == 0 {
		t.Fatal("expected TCG fallback after jp 404")
	}
	for _, u := range requested {
		if strings.HasSuffix(u, "!half") {
			t.Fatalf("HD 404 on jpWebpHD should short-circuit jpWebpSD, but requested %s", u)
		}
	}
}

func TestArtCacheHoldsFullDeckAndSearchViewportInHDWithoutThrashing(t *testing.T) {
	root := t.TempDir()
	ocgDir := filepath.Join(root, "pics", "ocg")
	if err := os.MkdirAll(ocgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hdImg := makeTestPNGBytes(t, 680, 986, color.RGBA{R: 160, G: 60, B: 80, A: 255})
	const visibleCards = 100 // Main + Extra + Side + Search Grid unique cards simultaneously
	for i := 0; i < visibleCards; i++ {
		if err := os.WriteFile(filepath.Join(ocgDir, fmt.Sprintf("%d.png", 70000+i)), hdImg, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)
	for i := 0; i < visibleCards; i++ {
		if bm := ac.GetSync(uint32(70000 + i)); bm == nil || bm == ac.CardBack() {
			t.Fatalf("card %d failed to load", 70000+i)
		}
	}
	if got := ac.Len(); got != visibleCards {
		t.Fatalf("expected all %d visible HD cards to stay cached without LRU thrashing, got %d", visibleCards, got)
	}
}

func TestArtCacheCrispThumbnailsAndNonPrematurePixelRelease(t *testing.T) {
	root := t.TempDir()
	ocgDir := filepath.Join(root, "pics", "ocg")
	if err := os.MkdirAll(ocgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hdImg := makeTestPNGBytes(t, 680, 986, color.RGBA{R: 150, G: 90, B: 190, A: 255})
	cardPath := filepath.Join(ocgDir, "80001.png")
	if err := os.WriteFile(cardPath, hdImg, 0o644); err != nil {
		t.Fatal(err)
	}

	ac := NewArtCacheWithStyle(root, ArtStyleOCG, "Japanese", nil)
	bgBefore := ac.BGVersion.Get()
	thumb := ac.GetSync(80001)
	if thumb == nil || thumb == ac.CardBack() {
		t.Fatal("failed to load thumbnail")
	}
	w, h := thumb.Size()
	if h != maxCardBitmapSide || w < 250 || w > maxCardBitmapSide {
		t.Fatalf("expected crisp thumbnail height=%d and width ~262, got %dx%d", maxCardBitmapSide, w, h)
	}
	if ac.BGVersion.Get() != bgBefore {
		t.Fatal("card thumbnail load must not bump BGVersion")
	}

	// Verify flushPixelReleases does not prematurely flush freshly queued items before readyAt.
	ac.dispatch = func(fn func()) { fn() }
	ac.schedulePixelRelease(thumb, cardPath, maxCardBitmapSide)
	ac.flushPixelReleases()
	ac.mu.Lock()
	remaining := len(ac.pendingRelease)
	if ac.releaseTimer != nil {
		ac.releaseTimer.Stop()
		ac.releaseTimer = nil
	}
	ac.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("expected freshly scheduled bitmap to remain pending until readyAt, remaining=%d", remaining)
	}
}
