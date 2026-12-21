package data

import (
	"image"
	"image/color"
	"math"
)

// WarpPlaymat3D projects a flat playmat image onto an EDOPro-style 3D tilted perspective
// duel table trapezoid with bilinear filtering, projective depth foreshortening, subtle
// horizon depth shading, and a 3D front table edge bevel.
func WarpPlaymat3D(src image.Image, outW, outH int) *image.RGBA {
	if outW < 64 {
		outW = 960
	}
	if outH < 64 {
		outH = 600
	}
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	if src == nil {
		return dst
	}

	sb := src.Bounds()
	sw := sb.Dx()
	sh := sb.Dy()
	if sw <= 0 || sh <= 0 {
		return dst
	}

	// Copy source into fast NRGBA/RGBA buffer for quick bilinear sampling.
	srcRGBA := image.NewRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			srcRGBA.Set(x, y, src.At(sb.Min.X+x, sb.Min.Y+y))
		}
	}

	topY := float64(outH) * 0.025
	botY := float64(outH) * 0.960
	lipH := math.Max(5, float64(outH)*0.022)
	topInset := float64(outW) * 0.115
	botInset := float64(outW) * 0.012
	const perspK = 1.48 // projective depth foreshortening matching oppBack(0.80)->pBack(1.06)

	sampleBilinear := func(u, v float64) (uint8, uint8, uint8, uint8) {
		fx := u * float64(sw-1)
		fy := v * float64(sh-1)
		if fx < 0 {
			fx = 0
		}
		if fy < 0 {
			fy = 0
		}
		x0 := int(fx)
		y0 := int(fy)
		x1 := x0 + 1
		y1 := y0 + 1
		if x1 >= sw {
			x1 = sw - 1
		}
		if y1 >= sh {
			y1 = sh - 1
		}
		dx := fx - float64(x0)
		dy := fy - float64(y0)

		i00 := y0*srcRGBA.Stride + x0*4
		i10 := y0*srcRGBA.Stride + x1*4
		i01 := y1*srcRGBA.Stride + x0*4
		i11 := y1*srcRGBA.Stride + x1*4

		lerpCh := func(off int) uint8 {
			c00 := float64(srcRGBA.Pix[i00+off])
			c10 := float64(srcRGBA.Pix[i10+off])
			c01 := float64(srcRGBA.Pix[i01+off])
			c11 := float64(srcRGBA.Pix[i11+off])
			top := c00*(1-dx) + c10*dx
			bot := c01*(1-dx) + c11*dx
			val := top*(1-dy) + bot*dy
			if val < 0 {
				return 0
			}
			if val > 255 {
				return 255
			}
			return uint8(val + 0.5)
		}
		return lerpCh(0), lerpCh(1), lerpCh(2), lerpCh(3)
	}

	for y := 0; y < outH; y++ {
		yf := float64(y)
		if yf < topY || yf > botY+lipH {
			continue
		}

		// Front 3D tabletop thickness lip below botY
		if yf > botY {
			tLip := (yf - botY) / lipH
			leftX := botInset + tLip*4
			rightX := float64(outW) - botInset - tLip*4
			shade := uint8(math.Round(34*(1-tLip) + 14*tLip))
			for x := int(math.Floor(leftX)); x <= int(math.Ceil(rightX)); x++ {
				if x >= 0 && x < outW {
					dst.SetRGBA(x, y, color.RGBA{shade, shade + 6, shade + 16, 235})
				}
			}
			continue
		}

		t := (yf - topY) / (botY - topY) // 0 at far horizon, 1 at near edge
		// Projective V coordinate (far rows compress toward horizon)
		v := (t * perspK) / (1.0 + t*(perspK-1.0))
		leftX := topInset + (botInset-topInset)*t
		rightX := float64(outW) - leftX
		span := rightX - leftX
		if span <= 1 {
			continue
		}

		// Subtle horizon depth darkening (0.76 at far edge -> 1.00 near player)
		depthShade := 0.76 + 0.24*t
		xStart := int(math.Floor(leftX))
		xEnd := int(math.Ceil(rightX))
		if xStart < 0 {
			xStart = 0
		}
		if xEnd >= outW {
			xEnd = outW - 1
		}

		for x := xStart; x <= xEnd; x++ {
			u := (float64(x) - leftX) / span
			if u < 0 || u > 1 {
				continue
			}

			// Subtle outer frame border around the 3D mat
			edgeDistX := math.Min(float64(x)-leftX, rightX-float64(x))
			edgeDistY := math.Min(yf-topY, botY-yf)
			if edgeDistX < 1.8 || edgeDistY < 1.8 {
				dst.SetRGBA(x, y, color.RGBA{120, 170, 198, 120})
				continue
			}

			r, g, b, a := sampleBilinear(u, v)
			// Keep playmat slightly dimmed so cards & glowing zone borders stay crisp
			scale := depthShade * 0.88
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(r) * scale),
				G: uint8(float64(g) * scale),
				B: uint8(float64(b) * scale),
				A: a,
			})
		}
	}

	return dst
}

// RenderDefaultPlaymat3D generates a sleek EDOPro-style dark 3D tilted duel mat texture
// used when 3D Field mode is active and no custom playmat image is configured.
func RenderDefaultPlaymat3D(outW, outH int) *image.RGBA {
	base := image.NewRGBA(image.Rect(0, 0, 512, 320))
	cx, cy := 256.0, 160.0
	for y := 0; y < 320; y++ {
		for x := 0; x < 512; x++ {
			dx := (float64(x) - cx) / 256.0
			dy := (float64(y) - cy) / 160.0
			dist := math.Sqrt(dx*dx + dy*dy)
			// Subtle radial arena slate surface
			glow := math.Max(0, 1.0-dist*0.72)
			r := uint8(24 + glow*16)
			g := uint8(30 + glow*22)
			b := uint8(44 + glow*30)

			// Center duel line & subtle emblem ring
			if math.Abs(float64(y)-cy) < 1.8 {
				r, g, b = 96, 152, 178
			} else if math.Abs(dist-0.28) < 0.012 {
				r, g, b = 72, 118, 146
			}
			base.SetRGBA(x, y, color.RGBA{r, g, b, 235})
		}
	}
	return WarpPlaymat3D(base, outW, outH)
}
