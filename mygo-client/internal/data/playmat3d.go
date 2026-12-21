package data

import (
	"image"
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

	// Copy source into fast RGBA buffer (zero interface calls when already *image.RGBA / *image.NRGBA).
	var srcRGBA *image.RGBA
	if existing, ok := src.(*image.RGBA); ok && sb.Min.X == 0 && sb.Min.Y == 0 {
		srcRGBA = existing
	} else {
		srcRGBA = image.NewRGBA(image.Rect(0, 0, sw, sh))
		switch s := src.(type) {
		case *image.NRGBA:
			for y := 0; y < sh; y++ {
				srcOff := (y+sb.Min.Y-s.Rect.Min.Y)*s.Stride + (sb.Min.X-s.Rect.Min.X)*4
				dstOff := y * srcRGBA.Stride
				copy(srcRGBA.Pix[dstOff:dstOff+sw*4], s.Pix[srcOff:srcOff+sw*4])
			}
		default:
			for y := 0; y < sh; y++ {
				dstOff := y * srcRGBA.Stride
				for x := 0; x < sw; x++ {
					r, g, b, a := src.At(sb.Min.X+x, sb.Min.Y+y).RGBA()
					srcRGBA.Pix[dstOff] = uint8(r >> 8)
					srcRGBA.Pix[dstOff+1] = uint8(g >> 8)
					srcRGBA.Pix[dstOff+2] = uint8(b >> 8)
					srcRGBA.Pix[dstOff+3] = uint8(a >> 8)
					dstOff += 4
				}
			}
		}
	}

	topY := float64(outH) * 0.025
	botY := float64(outH) * 0.960
	lipH := math.Max(5, float64(outH)*0.022)
	topInset := float64(outW) * 0.115
	botInset := float64(outW) * 0.012
	const perspK = 1.48 // projective depth foreshortening matching oppBack(0.80)->pBack(1.06)

	sPix := srcRGBA.Pix
	sStride := srcRGBA.Stride
	dPix := dst.Pix
	dStride := dst.Stride
	swMax := sw - 1
	shMax := sh - 1
	swF := float64(swMax)
	shF := float64(shMax)

	for y := 0; y < outH; y++ {
		yf := float64(y)
		if yf < topY || yf > botY+lipH {
			continue
		}
		rowOff := y * dStride

		// Front 3D tabletop thickness lip below botY
		if yf > botY {
			tLip := (yf - botY) / lipH
			leftX := botInset + tLip*4
			rightX := float64(outW) - botInset - tLip*4
			shade := uint8(math.Round(34*(1-tLip) + 14*tLip))
			x0 := int(math.Floor(leftX))
			x1 := int(math.Ceil(rightX))
			if x0 < 0 {
				x0 = 0
			}
			if x1 >= outW {
				x1 = outW - 1
			}
			for x := x0; x <= x1; x++ {
				off := rowOff + x*4
				dPix[off] = shade
				dPix[off+1] = shade + 6
				dPix[off+2] = shade + 16
				dPix[off+3] = 235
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

		fy := v * shF
		if fy < 0 {
			fy = 0
		}
		y0 := int(fy)
		y1 := y0 + 1
		if y1 > shMax {
			y1 = shMax
		}
		dy := fy - float64(y0)
		idy := 1.0 - dy
		sRow0 := y0 * sStride
		sRow1 := y1 * sStride

		// Subtle horizon depth darkening (0.76 at far edge -> 1.00 near player)
		scale := (0.76 + 0.24*t) * 0.88
		xStart := int(math.Floor(leftX))
		xEnd := int(math.Ceil(rightX))
		if xStart < 0 {
			xStart = 0
		}
		if xEnd >= outW {
			xEnd = outW - 1
		}
		invSpan := 1.0 / span
		edgeY := math.Min(yf-topY, botY-yf)

		for x := xStart; x <= xEnd; x++ {
			xf := float64(x)
			u := (xf - leftX) * invSpan
			if u < 0 || u > 1 {
				continue
			}
			off := rowOff + x*4

			// Subtle outer frame border around the 3D mat
			edgeX := math.Min(xf-leftX, rightX-xf)
			if edgeX < 1.8 || edgeY < 1.8 {
				dPix[off] = 120
				dPix[off+1] = 170
				dPix[off+2] = 198
				dPix[off+3] = 120
				continue
			}

			fx := u * swF
			x0 := int(fx)
			x1 := x0 + 1
			if x1 > swMax {
				x1 = swMax
			}
			dx := fx - float64(x0)
			idx := 1.0 - dx

			w00 := idx * idy
			w10 := dx * idy
			w01 := idx * dy
			w11 := dx * dy

			i00 := sRow0 + x0*4
			i10 := sRow0 + x1*4
			i01 := sRow1 + x0*4
			i11 := sRow1 + x1*4

			r := float64(sPix[i00])*w00 + float64(sPix[i10])*w10 + float64(sPix[i01])*w01 + float64(sPix[i11])*w11
			g := float64(sPix[i00+1])*w00 + float64(sPix[i10+1])*w10 + float64(sPix[i01+1])*w01 + float64(sPix[i11+1])*w11
			b := float64(sPix[i00+2])*w00 + float64(sPix[i10+2])*w10 + float64(sPix[i01+2])*w01 + float64(sPix[i11+2])*w11
			a := float64(sPix[i00+3])*w00 + float64(sPix[i10+3])*w10 + float64(sPix[i01+3])*w01 + float64(sPix[i11+3])*w11

			dPix[off] = uint8(r * scale)
			dPix[off+1] = uint8(g * scale)
			dPix[off+2] = uint8(b * scale)
			dPix[off+3] = uint8(a + 0.5)
		}
	}

	return dst
}

// RenderDefaultPlaymat3D generates a sleek EDOPro-style dark 3D tilted duel mat texture
// used when 3D Field mode is active and no custom playmat image is configured.
func RenderDefaultPlaymat3D(outW, outH int) *image.RGBA {
	base := image.NewRGBA(image.Rect(0, 0, 512, 320))
	pix := base.Pix
	stride := base.Stride
	cx, cy := 256.0, 160.0
	for y := 0; y < 320; y++ {
		dy := (float64(y) - cy) / 160.0
		dy2 := dy * dy
		onCenterLine := math.Abs(float64(y)-cy) < 1.8
		rowOff := y * stride
		for x := 0; x < 512; x++ {
			dx := (float64(x) - cx) / 256.0
			dist := math.Sqrt(dx*dx + dy2)
			// Subtle radial arena slate surface
			glow := math.Max(0, 1.0-dist*0.72)
			r := uint8(24 + glow*16)
			g := uint8(30 + glow*22)
			b := uint8(44 + glow*30)

			// Center duel line & subtle emblem ring
			if onCenterLine {
				r, g, b = 96, 152, 178
			} else if math.Abs(dist-0.28) < 0.012 {
				r, g, b = 72, 118, 146
			}
			off := rowOff + x*4
			pix[off] = r
			pix[off+1] = g
			pix[off+2] = b
			pix[off+3] = 235
		}
	}
	return WarpPlaymat3D(base, outW, outH)
}
