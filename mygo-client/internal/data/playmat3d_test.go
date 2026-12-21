package data

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestWarpPlaymat3DProducesTrapezoid(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			src.SetRGBA(x, y, color.RGBA{120, 180, 220, 255})
		}
	}
	out := WarpPlaymat3D(src, 320, 200)
	if out.Bounds().Dx() != 320 || out.Bounds().Dy() != 200 {
		t.Fatalf("unexpected bounds: %v", out.Bounds())
	}
	// Top-left corner outside trapezoid must remain transparent.
	if out.RGBAAt(2, 2).A != 0 {
		t.Fatalf("expected transparent corner outside 3D trapezoid, got alpha=%d", out.RGBAAt(2, 2).A)
	}
	// Center of mat must be opaque.
	if out.RGBAAt(160, 100).A == 0 {
		t.Fatal("expected opaque center pixel inside 3D playmat")
	}
	// Bottom edge should be wider than top edge.
	if out.RGBAAt(12, 180).A == 0 {
		t.Fatal("expected bottom-left near edge of trapezoid to be opaque")
	}
	if out.RGBAAt(12, 12).A != 0 {
		t.Fatal("expected top-left far inset outside trapezoid to be transparent")
	}
}

func TestRenderDefaultPlaymat3D(t *testing.T) {
	out := RenderDefaultPlaymat3D(320, 200)
	if out.RGBAAt(160, 100).A == 0 {
		t.Fatal("expected default 3D playmat center to be opaque")
	}
}

func TestArtCacheDoesNotAutoLoadLegacyFieldPNG(t *testing.T) {
	root := t.TempDir()
	texDir := filepath.Join(root, "textures")
	if err := os.MkdirAll(texDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write a valid PNG at textures/field.png — NewArtCache must NOT auto-load it as custom playmat.
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	f, err := os.Create(filepath.Join(texDir, "field.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img)
	_ = f.Close()

	ac := NewArtCache(root, false, nil)
	if ac.Playmat() != nil {
		t.Fatal("expected legacy field.png not to auto-load as custom playmat")
	}
}
