package data

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math/bits"
)

// DecodeUnityTexture2D decodes Unity Texture2D pixel bytes (BC7=25, DXT1=10, DXT5=12, RGBA32=4)
// into a standard top-down *image.RGBA (applying Unity's vertical Y-flip).
func DecodeUnityTexture2D(w, h, format int, src []byte) (*image.RGBA, error) {
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, fmt.Errorf("invalid texture dimensions %dx%d", w, h)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	switch format {
	case 4: // RGBA32
		if len(src) < w*h*4 {
			return nil, fmt.Errorf("truncated RGBA32 data")
		}
		for y := 0; y < h; y++ {
			dstY := h - 1 - y
			row := src[y*w*4 : (y+1)*w*4]
			copy(img.Pix[dstY*img.Stride:dstY*img.Stride+w*4], row)
		}
		return img, nil

	case 10: // DXT1 / BC1
		bw, bh := (w+3)/4, (h+3)/4
		if len(src) < bw*bh*8 {
			return nil, fmt.Errorf("truncated DXT1 data")
		}
		var block [16]color.RGBA
		for by := 0; by < bh; by++ {
			for bx := 0; bx < bw; bx++ {
				off := (by*bw + bx) * 8
				decodeBC1Block(src[off:off+8], &block)
				blitFlippedBlock(img, w, h, bx*4, by*4, &block)
			}
		}
		return img, nil

	case 12: // DXT5 / BC3
		bw, bh := (w+3)/4, (h+3)/4
		if len(src) < bw*bh*16 {
			return nil, fmt.Errorf("truncated DXT5 data")
		}
		var block [16]color.RGBA
		for by := 0; by < bh; by++ {
			for bx := 0; bx < bw; bx++ {
				off := (by*bw + bx) * 16
				decodeBC3Block(src[off:off+16], &block)
				blitFlippedBlock(img, w, h, bx*4, by*4, &block)
			}
		}
		return img, nil

	case 25: // BC7 / BPTC
		bw, bh := (w+3)/4, (h+3)/4
		if len(src) < bw*bh*16 {
			return nil, fmt.Errorf("truncated BC7 data")
		}
		var block [16]color.RGBA
		for by := 0; by < bh; by++ {
			for bx := 0; bx < bw; bx++ {
				off := (by*bw + bx) * 16
				decodeBC7Block(src[off:off+16], &block)
				blitFlippedBlock(img, w, h, bx*4, by*4, &block)
			}
		}
		return img, nil

	default:
		return nil, fmt.Errorf("unsupported Unity TextureFormat %d", format)
	}
}

func blitFlippedBlock(img *image.RGBA, w, h, bx, by int, block *[16]color.RGBA) {
	for py := 0; py < 4; py++ {
		sy := by + py
		if sy >= h {
			continue
		}
		dy := h - 1 - sy
		for px := 0; px < 4; px++ {
			sx := bx + px
			if sx >= w {
				continue
			}
			img.SetRGBA(sx, dy, block[py*4+px])
		}
	}
}

func rgb565(v uint16) color.RGBA {
	r := uint8((v >> 11) & 0x1F)
	g := uint8((v >> 5) & 0x3F)
	b := uint8(v & 0x1F)
	return color.RGBA{
		R: (r << 3) | (r >> 2),
		G: (g << 2) | (g >> 4),
		B: (b << 3) | (b >> 2),
		A: 255,
	}
}

func decodeBC1Block(src []byte, out *[16]color.RGBA) {
	c0 := binary.LittleEndian.Uint16(src[0:2])
	c1 := binary.LittleEndian.Uint16(src[2:4])
	var pal [4]color.RGBA
	pal[0] = rgb565(c0)
	pal[1] = rgb565(c1)
	if c0 > c1 {
		pal[2] = color.RGBA{
			R: uint8((2*int(pal[0].R) + int(pal[1].R) + 1) / 3),
			G: uint8((2*int(pal[0].G) + int(pal[1].G) + 1) / 3),
			B: uint8((2*int(pal[0].B) + int(pal[1].B) + 1) / 3),
			A: 255,
		}
		pal[3] = color.RGBA{
			R: uint8((int(pal[0].R) + 2*int(pal[1].R) + 1) / 3),
			G: uint8((int(pal[0].G) + 2*int(pal[1].G) + 1) / 3),
			B: uint8((int(pal[0].B) + 2*int(pal[1].B) + 1) / 3),
			A: 255,
		}
	} else {
		pal[2] = color.RGBA{
			R: uint8((int(pal[0].R) + int(pal[1].R)) / 2),
			G: uint8((int(pal[0].G) + int(pal[1].G)) / 2),
			B: uint8((int(pal[0].B) + int(pal[1].B)) / 2),
			A: 255,
		}
		pal[3] = color.RGBA{0, 0, 0, 0}
	}
	idx := binary.LittleEndian.Uint32(src[4:8])
	for i := 0; i < 16; i++ {
		out[i] = pal[(idx>>(2*i))&3]
	}
}

func decodeBC3Block(src []byte, out *[16]color.RGBA) {
	decodeBC1Block(src[8:16], out)
	a0, a1 := int(src[0]), int(src[1])
	var apal [8]uint8
	apal[0], apal[1] = uint8(a0), uint8(a1)
	if a0 > a1 {
		for i := 1; i <= 6; i++ {
			apal[i+1] = uint8(((7-i)*a0 + i*a1 + 3) / 7)
		}
	} else {
		for i := 1; i <= 4; i++ {
			apal[i+1] = uint8(((5-i)*a0 + i*a1 + 2) / 5)
		}
		apal[6] = 0
		apal[7] = 255
	}
	var abits uint64
	for i := 0; i < 6; i++ {
		abits |= uint64(src[2+i]) << (8 * i)
	}
	for i := 0; i < 16; i++ {
		out[i].A = apal[(abits>>(3*i))&7]
	}
}

// --- Pure-Go BC7 (BPTC) Block Decoder (Khronos BPTC Spec) ---

var (
	bc7Weights2 = [4]uint32{0, 21, 43, 64}
	bc7Weights3 = [8]uint32{0, 9, 18, 27, 37, 46, 55, 64}
	bc7Weights4 = [16]uint32{0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64}
)

var bc7Partition2 = [64 * 16]uint8{
	0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 1, 1, 1, 0, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 1, 0, 0, 1, 1, 0, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 1, 1, 1,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1,
	0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 1, 0, 1, 1, 1, 1, 0, 1, 1, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 1, 0, 0, 1, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 1,
	0, 0, 1, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 1, 1, 0, 1, 1, 0, 0, 1, 1, 0, 1, 1, 0, 0, 0, 0, 0, 1, 0, 1, 1, 1, 1, 1, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 1, 1, 1, 0, 0, 0, 1, 1, 0, 0, 0, 1, 1, 1, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 1, 0, 0,
	0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 1, 0, 1, 1, 0, 1, 0, 0, 1, 0, 1, 1, 0, 1, 0, 0, 0, 1, 1, 0, 0, 1, 1, 1, 1, 0, 0, 1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 0, 1, 0, 1, 1, 0, 1, 0, 1, 0, 1, 0, 0, 1, 1, 0, 1, 0, 0, 1, 0, 1, 1, 0, 1, 0, 0, 1, 0, 1, 0, 1, 1, 0, 1, 0, 1, 0, 1, 0, 0, 1, 0, 1,
	0, 1, 1, 1, 0, 0, 1, 1, 1, 1, 0, 0, 1, 1, 1, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0, 1, 1, 1, 1, 0, 1, 1, 1, 0, 0, 0, 1, 1, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 1, 1, 1, 0, 0, 1, 1, 0, 0, 0, 0, 1, 1, 0, 1, 1, 0, 0, 1, 1, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 0, 0,
	0, 1, 0, 0, 1, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 1, 0, 0, 1, 0, 0, 0, 1, 1, 0, 1, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 1, 1, 0, 1, 1, 0, 0, 1, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 1, 0, 0, 0, 1, 1, 0,
	0, 1, 1, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 1, 0, 0, 1, 1, 1, 0, 0, 1, 0, 1, 1, 1, 1, 1, 1, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 0, 1, 1, 1, 0, 0, 1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 1, 1, 0, 1, 1, 1,
}

var bc7Partition3 = [64 * 16]uint8{
	0, 0, 1, 1, 0, 0, 1, 1, 0, 2, 2, 1, 2, 2, 2, 2, 0, 0, 0, 1, 0, 0, 1, 1, 2, 2, 1, 1, 2, 2, 2, 1, 0, 0, 0, 0, 2, 0, 0, 1, 2, 2, 1, 1, 2, 2, 1, 1, 0, 2, 2, 2, 0, 0, 2, 2, 0, 0, 1, 1, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2, 2, 1, 1, 2, 2, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 2, 2, 0, 0, 2, 2, 0, 0, 2, 2, 0, 0, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1,
	0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 0, 0, 1, 2, 0, 0, 1, 2, 0, 0, 1, 2, 0, 0, 1, 2, 0, 1, 1, 2, 0, 1, 1, 2, 0, 1, 1, 2, 0, 1, 1, 2, 0, 1, 2, 2, 0, 1, 2, 2, 0, 1, 2, 2, 0, 1, 2, 2, 0, 0, 1, 1, 0, 1, 1, 2, 1, 1, 2, 2, 1, 2, 2, 2, 0, 0, 1, 1, 2, 0, 0, 1, 2, 2, 0, 0, 2, 2, 2, 0,
	0, 0, 0, 1, 0, 0, 1, 1, 0, 1, 1, 2, 1, 1, 2, 2, 0, 1, 1, 1, 0, 0, 1, 1, 2, 0, 0, 1, 2, 2, 0, 0, 0, 0, 0, 0, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1, 2, 2, 0, 0, 2, 2, 0, 0, 2, 2, 0, 0, 2, 2, 1, 1, 1, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0, 2, 2, 2, 0, 2, 2, 2, 0, 0, 0, 1, 0, 0, 0, 1, 2, 2, 2, 1, 2, 2, 2, 1, 0, 0, 0, 0, 0, 0, 1, 1, 0, 1, 2, 2, 0, 1, 2, 2, 0, 0, 0, 0, 1, 1, 0, 0, 2, 2, 1, 0, 2, 2, 1, 0,
	0, 1, 2, 2, 0, 1, 2, 2, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 1, 2, 0, 0, 1, 2, 1, 1, 2, 2, 2, 2, 2, 2, 0, 1, 1, 0, 1, 2, 2, 1, 1, 2, 2, 1, 0, 1, 1, 0, 0, 0, 0, 0, 0, 1, 1, 0, 1, 2, 2, 1, 1, 2, 2, 1, 0, 0, 2, 2, 1, 1, 0, 2, 1, 1, 0, 2, 0, 0, 2, 2, 0, 1, 1, 0, 0, 1, 1, 0, 2, 0, 0, 2, 2, 2, 2, 2, 0, 0, 1, 1, 0, 1, 2, 2, 0, 1, 2, 2, 0, 0, 1, 1, 0, 0, 0, 0, 2, 0, 0, 0, 2, 2, 1, 1, 2, 2, 2, 1,
	0, 0, 0, 0, 0, 0, 0, 2, 1, 1, 2, 2, 1, 2, 2, 2, 0, 2, 2, 2, 0, 0, 2, 2, 0, 0, 1, 2, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 2, 0, 0, 2, 2, 0, 2, 2, 2, 0, 1, 2, 0, 0, 1, 2, 0, 0, 1, 2, 0, 0, 1, 2, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 0, 0, 0, 0, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 0, 1, 2, 0, 2, 0, 1, 2, 1, 2, 0, 1, 0, 1, 2, 0, 0, 0, 1, 1, 2, 2, 0, 0, 1, 1, 2, 2, 0, 0, 1, 1,
	0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 0, 0, 0, 0, 1, 1, 0, 1, 0, 1, 0, 1, 0, 1, 2, 2, 2, 2, 2, 2, 2, 2, 0, 0, 0, 0, 0, 0, 0, 0, 2, 1, 2, 1, 2, 1, 2, 1, 0, 0, 2, 2, 1, 1, 2, 2, 0, 0, 2, 2, 1, 1, 2, 2, 0, 0, 2, 2, 0, 0, 1, 1, 0, 0, 2, 2, 0, 0, 1, 1, 0, 2, 2, 0, 1, 2, 2, 1, 0, 2, 2, 0, 1, 2, 2, 1, 0, 1, 0, 1, 2, 2, 2, 2, 2, 2, 2, 2, 0, 1, 0, 1, 0, 0, 0, 0, 2, 1, 2, 1, 2, 1, 2, 1, 2, 1, 2, 1,
	0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 2, 2, 2, 2, 0, 2, 2, 2, 0, 1, 1, 1, 0, 2, 2, 2, 0, 1, 1, 1, 0, 0, 0, 2, 1, 1, 1, 2, 0, 0, 0, 2, 1, 1, 1, 2, 0, 0, 0, 0, 2, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1, 2, 0, 2, 2, 2, 0, 1, 1, 1, 0, 1, 1, 1, 0, 2, 2, 2, 0, 0, 0, 2, 1, 1, 1, 2, 1, 1, 1, 2, 0, 0, 0, 2, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 2, 2, 2, 2, 0, 0, 0, 0, 0, 0, 0, 0, 2, 1, 1, 2, 2, 1, 1, 2,
	0, 1, 1, 0, 0, 1, 1, 0, 2, 2, 2, 2, 2, 2, 2, 2, 0, 0, 2, 2, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 2, 2, 0, 0, 2, 2, 1, 1, 2, 2, 1, 1, 2, 2, 0, 0, 2, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 1, 1, 2, 0, 0, 0, 2, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 1, 0, 2, 2, 2, 1, 2, 2, 2, 0, 2, 2, 2, 1, 2, 2, 2, 0, 1, 0, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 0, 1, 1, 1, 2, 0, 1, 1, 2, 2, 0, 1, 2, 2, 2, 0,
}

var bc7Anchor2 = [64]uint8{
	15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15,
	15, 2, 8, 2, 2, 8, 8, 15, 2, 8, 2, 2, 8, 8, 2, 2,
	15, 15, 6, 8, 2, 8, 15, 15, 2, 8, 2, 2, 2, 15, 15, 6,
	6, 2, 6, 8, 15, 15, 2, 2, 15, 15, 15, 15, 15, 2, 2, 15,
}

var bc7Anchor3a = [64]uint8{
	3, 3, 15, 15, 8, 3, 15, 15, 8, 8, 6, 6, 6, 5, 3, 3,
	3, 3, 8, 15, 3, 3, 6, 10, 5, 8, 8, 6, 8, 5, 15, 15,
	8, 15, 3, 5, 6, 10, 8, 15, 15, 3, 15, 5, 15, 15, 15, 15,
	3, 15, 5, 5, 5, 8, 5, 10, 5, 10, 8, 13, 15, 12, 3, 3,
}

var bc7Anchor3b = [64]uint8{
	15, 8, 8, 3, 15, 15, 3, 8, 15, 15, 15, 15, 15, 15, 15, 8,
	15, 8, 15, 3, 15, 8, 15, 8, 3, 15, 6, 10, 15, 15, 10, 8,
	15, 3, 15, 10, 10, 8, 9, 10, 6, 15, 8, 15, 3, 6, 6, 8,
	15, 3, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 3, 15, 15, 8,
}

type bc7ModeDesc struct {
	subsets  int
	partBits int
	rotBits  int
	idxSel   bool
	rgbBits  int
	aBits    int
	epPBits  bool // unique p-bit per endpoint
	spPBits  bool // shared p-bit per subset
	idxBits  int
	idx2Bits int
}

var bc7Modes = [8]bc7ModeDesc{
	{subsets: 3, partBits: 4, rgbBits: 4, epPBits: true, idxBits: 3},
	{subsets: 2, partBits: 6, rgbBits: 6, spPBits: true, idxBits: 3},
	{subsets: 3, partBits: 6, rgbBits: 5, idxBits: 2},
	{subsets: 2, partBits: 6, rgbBits: 7, epPBits: true, idxBits: 2},
	{subsets: 1, rotBits: 2, idxSel: true, rgbBits: 5, aBits: 6, idxBits: 2, idx2Bits: 3},
	{subsets: 1, rotBits: 2, rgbBits: 7, aBits: 8, idxBits: 2, idx2Bits: 2},
	{subsets: 1, rgbBits: 7, aBits: 7, epPBits: true, idxBits: 4},
	{subsets: 2, partBits: 6, rgbBits: 5, aBits: 5, epPBits: true, idxBits: 2},
}

type bc7BitReader struct {
	lo, hi uint64
	pos    uint
}

func (r *bc7BitReader) read(n uint) uint32 {
	if n == 0 {
		return 0
	}
	var v uint64
	if r.pos < 64 {
		v = r.lo >> r.pos
		if r.pos+n > 64 {
			v |= r.hi << (64 - r.pos)
		}
	} else {
		v = r.hi >> (r.pos - 64)
	}
	r.pos += n
	return uint32(v & ((uint64(1) << n) - 1))
}

func bc7Unquantize(val uint32, nbits uint) uint32 {
	if nbits >= 8 {
		return val & 0xFF
	}
	return (val << (8 - nbits)) | (val >> (2*nbits - 8))
}

func bc7Interp(e0, e1, w uint32) uint8 {
	return uint8(((64-w)*e0 + w*e1 + 32) >> 6)
}

func decodeBC7Block(src []byte, out *[16]color.RGBA) {
	if src[0] == 0 {
		for i := range out {
			out[i] = color.RGBA{0, 0, 0, 0}
		}
		return
	}
	mode := bits.TrailingZeros8(src[0])
	if mode > 7 {
		return
	}
	md := bc7Modes[mode]
	br := bc7BitReader{
		lo:  binary.LittleEndian.Uint64(src[0:8]),
		hi:  binary.LittleEndian.Uint64(src[8:16]),
		pos: uint(mode + 1),
	}

	part := int(br.read(uint(md.partBits)))
	rot := int(br.read(uint(md.rotBits)))
	idxMode := 0
	if md.idxSel {
		idxMode = int(br.read(1))
	}

	numEP := md.subsets * 2
	var ep [6][4]uint32 // R, G, B, A
	for ch := 0; ch < 3; ch++ {
		for i := 0; i < numEP; i++ {
			ep[i][ch] = br.read(uint(md.rgbBits))
		}
	}
	if md.aBits > 0 {
		for i := 0; i < numEP; i++ {
			ep[i][3] = br.read(uint(md.aBits))
		}
	} else {
		for i := 0; i < numEP; i++ {
			ep[i][3] = 255
		}
	}

	rgbPrec := uint(md.rgbBits)
	aPrec := uint(md.aBits)
	if md.epPBits {
		rgbPrec++
		if md.aBits > 0 {
			aPrec++
		}
		for i := 0; i < numEP; i++ {
			pbit := br.read(1)
			for ch := 0; ch < 3; ch++ {
				ep[i][ch] = (ep[i][ch] << 1) | pbit
			}
			if md.aBits > 0 {
				ep[i][3] = (ep[i][3] << 1) | pbit
			}
		}
	} else if md.spPBits {
		rgbPrec++
		for s := 0; s < md.subsets; s++ {
			pbit := br.read(1)
			for k := 0; k < 2; k++ {
				idx := s*2 + k
				for ch := 0; ch < 3; ch++ {
					ep[idx][ch] = (ep[idx][ch] << 1) | pbit
				}
			}
		}
	}

	for i := 0; i < numEP; i++ {
		for ch := 0; ch < 3; ch++ {
			ep[i][ch] = bc7Unquantize(ep[i][ch], rgbPrec)
		}
		if md.aBits > 0 {
			ep[i][3] = bc7Unquantize(ep[i][3], aPrec)
		}
	}

	isAnchor := func(i int) bool {
		if i == 0 {
			return true
		}
		if md.subsets == 2 {
			return i == int(bc7Anchor2[part])
		}
		if md.subsets == 3 {
			return i == int(bc7Anchor3a[part]) || i == int(bc7Anchor3b[part])
		}
		return false
	}

	var idx1 [16]uint32
	for i := 0; i < 16; i++ {
		nb := uint(md.idxBits)
		if isAnchor(i) {
			nb--
		}
		idx1[i] = br.read(nb)
	}

	var idx2 [16]uint32
	if md.idx2Bits > 0 {
		for i := 0; i < 16; i++ {
			nb := uint(md.idx2Bits)
			if i == 0 {
				nb--
			}
			idx2[i] = br.read(nb)
		}
	}

	weightFor := func(idx uint32, nbits int) uint32 {
		switch nbits {
		case 2:
			return bc7Weights2[idx&3]
		case 3:
			return bc7Weights3[idx&7]
		default:
			return bc7Weights4[idx&15]
		}
	}

	for i := 0; i < 16; i++ {
		sub := 0
		if md.subsets == 2 {
			sub = int(bc7Partition2[part*16+i])
		} else if md.subsets == 3 {
			sub = int(bc7Partition3[part*16+i])
		}
		e0, e1 := ep[sub*2], ep[sub*2+1]
		var wRGB, wA uint32
		if md.idx2Bits > 0 {
			if idxMode == 0 {
				wRGB = weightFor(idx1[i], md.idxBits)
				wA = weightFor(idx2[i], md.idx2Bits)
			} else {
				wRGB = weightFor(idx2[i], md.idx2Bits)
				wA = weightFor(idx1[i], md.idxBits)
			}
		} else {
			wRGB = weightFor(idx1[i], md.idxBits)
			wA = wRGB
		}
		r := bc7Interp(e0[0], e1[0], wRGB)
		g := bc7Interp(e0[1], e1[1], wRGB)
		b := bc7Interp(e0[2], e1[2], wRGB)
		a := bc7Interp(e0[3], e1[3], wA)
		switch rot {
		case 1:
			r, a = a, r
		case 2:
			g, a = a, g
		case 3:
			b, a = a, b
		}
		out[i] = color.RGBA{R: r, G: g, B: b, A: a}
	}
}
