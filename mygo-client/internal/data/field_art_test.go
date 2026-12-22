package data

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeFieldArtFixture(t *testing.T, path string, width, height int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.SetRGBA(width/2, height/2, color.RGBA{R: 210, G: 140, B: 70, A: 255})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFieldArtPrefersOCGAndCachesTheDecodedBitmap(t *testing.T) {
	root := t.TempDir()
	writeFieldArtFixture(t, filepath.Join(root, "pics", "field", "42.png"), 12, 18)
	writeFieldArtFixture(t, filepath.Join(root, "pics", "ocg", "field", "42.png"), 24, 36)

	ac := NewArtCache(root, true, nil)
	first := ac.FieldArt(42)
	if first == nil {
		t.Fatal("FieldArt returned nil for a local OCG field image")
	}
	if w, h := first.Size(); w != 24 || h != 36 {
		t.Fatalf("FieldArt size = %dx%d, want preferred OCG 24x36", w, h)
	}
	if got := ac.FieldArt(42); got != first {
		t.Fatal("FieldArt did not return its cached bitmap")
	}
}

func TestFieldArtFallsBackToStandardArtAndCachesMissingResults(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pics", "field"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pics", "field", "84.png"), []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFieldArtFixture(t, filepath.Join(root, "pics", "field", "84.jpg"), 20, 28)
	ac := NewArtCache(root, true, nil)
	if got := ac.FieldArt(84); got == nil {
		t.Fatal("FieldArt did not fall back to standard field art")
	}
	if got := ac.FieldArt(0); got != nil {
		t.Fatal("FieldArt(0) must not load an image")
	}
	if got := ac.FieldArt(85); got != nil {
		t.Fatal("FieldArt returned artwork for a missing code")
	}
}

func TestFieldArtPreferenceChangeReloadsThePreferredAsset(t *testing.T) {
	root := t.TempDir()
	writeFieldArtFixture(t, filepath.Join(root, "pics", "field", "99.png"), 12, 18)
	writeFieldArtFixture(t, filepath.Join(root, "pics", "ocg", "field", "99.png"), 24, 36)
	ac := NewArtCache(root, true, nil)
	if w, h := ac.FieldArt(99).Size(); w != 24 || h != 36 {
		t.Fatalf("preferred OCG size = %dx%d, want 24x36", w, h)
	}
	ac.SetPreferOCG(false)
	if w, h := ac.FieldArt(99).Size(); w != 12 || h != 18 {
		t.Fatalf("standard art size after preference change = %dx%d, want 12x18", w, h)
	}
}

func TestFieldArtLoadsNeosWebPFallback(t *testing.T) {
	root := t.TempDir()
	// Minimal valid 1x1 lossless WebP (VP8L).
	minimalWebP := []byte{
		'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00,
		'W', 'E', 'B', 'P', 'V', 'P', '8', 'L',
		0x0e, 0x00, 0x00, 0x00,
		0x2f, 0x00, 0x00, 0x00, 0x10, 0x07, 0x10, 0x11,
		0x11, 0x88, 0x88, 0xfe, 0x07, 0x00,
	}
	neosDir := filepath.Join(root, "neos-assets", "fields")
	if err := os.MkdirAll(neosDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(neosDir, "777.webp"), minimalWebP, 0o644); err != nil {
		t.Fatal(err)
	}
	ac := NewArtCache(root, true, nil)
	bm := ac.FieldArt(777)
	if bm == nil {
		t.Fatal("FieldArt returned nil for neos-assets/fields/777.webp")
	}
	if w, h := bm.Size(); w != 1 || h != 1 {
		t.Fatalf("WebP FieldArt size = %dx%d, want 1x1", w, h)
	}
}
