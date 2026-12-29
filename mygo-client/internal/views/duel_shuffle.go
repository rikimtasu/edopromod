package views

import (
	"math"
	"time"

	"edopromod/mygo-client/internal/duel"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const shuffleDuration = 620 * time.Millisecond

func (dc *DuelController) renderHandArt(card *duel.FieldCard, visible bool, start time.Time, idx, count int) {
	back := dc.App.Art.CardBack()
	face := back
	if visible && card != nil {
		face = dc.App.Art.Get(card.Code)
	}
	if start.IsZero() || count < 2 || dc.App.noAnimations() || ui.Current().Now().Sub(start) >= shuffleDuration {
		ui.Image(face).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		return
	}
	ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		progress := shuffleProgress(p, start)
		if progress >= 1 {
			p.Image(face, r, ui.Cover)
			return
		}
		// Turn each sleeve over in a short wave. Use only the back until the
		// reveal, even when the hand has already received its new order.
		t := clamp01(progress*1.25 - .25*float32(idx)/float32(count-1))
		w := r.W * float32(math.Abs(math.Cos(float64(t)*2*math.Pi)))
		r.X += (r.W - w) / 2
		r.W = max(1, w)
		bm := back
		if t >= .75 {
			bm = face
		}
		p.ImageRegion(bm, ui.Rect{}, r)
	})
}

// Event times survive field rebuilds. Stop requesting frames when the cards settle.
func shuffleProgress(p *ui.Painter, start time.Time) float32 {
	if start.IsZero() || p.ReduceMotion() {
		return 1
	}
	elapsed := p.Now().Sub(start)
	if elapsed < 0 || elapsed >= shuffleDuration {
		return 1
	}
	p.AnimationFrame()
	return float32(elapsed) / float32(shuffleDuration)
}

type deckStack struct {
	face       *ui.Bitmap
	count      int
	extra      bool
	distinct   bool
	customTint bool
	faceUp     bool
	field3D    bool
	player     int
	tilt       float32
	inward     float32 // +1 on left column (inner wall on right), -1 on right column (inner wall on left)
	shuffled   time.Time
}

func (dc *DuelController) deckStack(st *duel.DuelState, player int, extra bool, count int, topFace *ui.Bitmap, field3D bool, tilt float32) deckStack {
	a := dc.App
	inward := float32(-1)
	if (player == 1) != extra {
		inward = 1
	}
	distinct := extra && a.SetDistinctExtraSleeve != nil && a.SetDistinctExtraSleeve.Get()
	face := a.Art.CardBack()
	var customTint, faceUp bool
	if topFace != nil {
		face = topFace
		faceUp = true
	} else if distinct {
		face, customTint = a.Art.ExtraCardBack()
	}
	d := deckStack{
		face:       face,
		count:      count,
		extra:      extra,
		distinct:   distinct,
		customTint: customTint,
		faceUp:     faceUp,
		field3D:    field3D,
		player:     player,
		tilt:       tilt,
		inward:     inward,
	}
	if st != nil && count > 1 && !a.noAnimations() {
		d.shuffled = st.DeckShuffledAt[player]
		if extra {
			d.shuffled = st.ExtraShuffledAt[player]
		}
	}
	return d
}

func (d deckStack) thicknessUnits() float32 {
	if d.count <= 1 {
		return 1.0
	}
	extraCards := min(d.count-1, 60)
	first40 := min(extraCards, 39)
	above40 := max(0, extraCards-39)
	return 1.15 + float32(first40)*0.33 + float32(above40)*0.17
}

func (d deckStack) metrics(w, h float32) (cardW, cardH, dx, dy, baseY, u float32) {
	u = min32(w/76, h/94)
	cardH = min32(h*0.80, (w*0.68)*86.0/59.0)
	cardW = cardH * 59.0 / 86.0

	rawDepth := d.thicknessUnits() * u
	if d.field3D {
		tiltScale := float32(1.0)
		shear := float32(0.14)
		if d.tilt > 16 {
			t := min32(1, (d.tilt-12)/18)
			tiltScale = 1.0 + 0.16*t
			shear = 0.14 + 0.09*t
		}
		if d.player == 1 {
			tiltScale *= 1.05
		}
		dy = rawDepth * tiltScale
		dx = dy * shear * d.inward
	} else {
		dy = rawDepth * 0.54
		dx = dy * 0.11 * d.inward
	}
	baseY = h - 4.2*u - cardH
	return
}

func (d deckStack) badgeBottom(w, h float32) float32 {
	if d.count <= 0 {
		return 3
	}
	_, _, _, dy, _, u := d.metrics(w, h)
	return 4.2*u + dy + 3.5*u
}

func (d deckStack) badgeOffsetX(w, h float32) float32 {
	if d.count <= 0 {
		return 0
	}
	_, _, dx, _, _, _ := d.metrics(w, h)
	return -dx * 0.5
}

func (d deckStack) paint(p *ui.Painter, r ui.Rect) {
	w, h, dx, dy, baseRelY, u := d.metrics(r.W, r.H)

	// Ground the base of the deck on the slot pad so adding/drawing cards raises or lowers
	// the top of the stack naturally while keeping the 3D card-stock edge fully visible.
	baseY := r.Y + baseRelY
	baseX := r.X + (r.W-w)*0.5 + dx*0.5
	face := ui.Rect{X: baseX - dx, Y: baseY - dy, W: w, H: h}

	progress := shuffleProgress(p, d.shuffled)
	if progress >= 1 {
		d.packet(p, face, dx, dy, u, false)
		return
	}

	// Keep shuffle cuts strictly inside horizontal slot bounds so adjacent zero-gap piles
	// never bleed pixels into neighbors, while allowing natural vertical lift above the pad.
	clipBox := ui.Rect{X: r.X + 0.5, Y: r.Y - 18*u, W: max32(1, r.W-1), H: r.H + 26*u}
	p.Clip(clipBox, 0, func() {
		split := float32(math.Sin(float64(progress) * 2 * math.Pi))
		lift := split * split
		low := ui.Rect{
			X: face.X + dx*0.5 - split*5.2*u,
			Y: face.Y + dy*0.5 + lift*1.6*u,
			W: w,
			H: h,
		}
		top := ui.Rect{
			X: face.X + split*6.2*u,
			Y: face.Y - lift*2.2*u,
			W: w,
			H: h,
		}
		d.packet(p, low, dx*0.5, dy*0.5, u, true)
		p.Transform(rotateAround(top.X+w*0.5, top.Y+h*0.5, split*0.072), func() {
			d.packet(p, top, dx*0.5, dy*0.5, u, true)
		})
	})
}

func (d deckStack) packet(p *ui.Painter, face ui.Rect, dx, dy, u float32, compactShadow bool) {
	cr := clampFloat(2.4*u, 1.5, 3.0)
	base := ui.Rect{X: face.X + dx, Y: face.Y + dy, W: face.W, H: face.H}

	// Soft Gaussian drop shadow + tight ambient occlusion on the deck cradle.
	blur := 5.8 * u
	spread := 0.3 * u
	if compactShadow {
		blur = 3.0 * u
		spread = 0
	}
	p.Shadow(base, cr, dx*0.2, 2.0*u, blur, spread, s.RGBA(0, 0, 0, 0.72))
	p.Shadow(base, cr, 0, 0.8*u, 1.8*u, 0, s.RGBA(0, 0, 0, 0.86))

	// Warm gilded-parchment & bronze sleeve strata for Main Deck; silver-amethyst for Distinct Extra Deck.
	rim := s.Hex("#E7BE72")
	rimTop := s.RGBA(255, 240, 206, 0.68)
	baseLip := s.Hex("#6B4B2A")
	frontTopShadow := s.Hex("#4B3D34")
	frontLit := s.Hex("#DFD4C3")
	frontMid := s.Hex("#AC9D8A")
	frontLow := s.Hex("#6D5F51")
	sideTop := s.Hex("#A89A88")
	sideMid := s.Hex("#6E5F50")
	sideLow := s.Hex("#382E28")
	if d.distinct {
		rim = s.Hex("#C5B2FF")
		rimTop = s.RGBA(238, 232, 255, 0.74)
		baseLip = s.Hex("#524385")
		frontTopShadow = s.Hex("#474168")
		frontLit = s.Hex("#DAD5F2")
		frontMid = s.Hex("#9E98C9")
		frontLow = s.Hex("#5E5888")
		sideTop = s.Hex("#9690C2")
		sideMid = s.Hex("#5C5686")
		sideLow = s.Hex("#2D294C")
	}

	// 3D card-stock prism walls (front bottom face + inner center-facing side face).
	if d.count > 1 && (dy > 0.75 || float32(math.Abs(float64(dx))) > 0.35) {
		p.Fill(base, baseLip, cr)

		tuck := cr * 0.45
		var frontWall ui.Path
		if dx < 0 {
			// Inner side wall is on the LEFT; share exact diagonal corner seam at bottom-left.
			seamTopX, seamTopY := face.X+tuck*0.8, face.Y+face.H-tuck*0.8
			seamBotX, seamBotY := base.X+tuck*0.8, base.Y+base.H-tuck*0.8

			var sideWall ui.Path
			sideWall.MoveTo(face.X+tuck, face.Y+tuck*0.75).
				LineTo(base.X, base.Y+cr*0.55).
				LineTo(base.X, base.Y+base.H-cr*0.55).
				LineTo(seamBotX, seamBotY).
				LineTo(seamTopX, seamTopY).
				Close()
			p.FillPathGradient(&sideWall, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: sideTop, At: 0.0},
					{Color: sideMid, At: 0.52},
					{Color: sideLow, At: 1.0},
				},
			})

			frontWall.MoveTo(seamTopX, seamTopY).
				LineTo(face.X+face.W-tuck*0.8, face.Y+face.H-tuck).
				LineTo(base.X+base.W-cr*0.55, base.Y+base.H).
				LineTo(base.X+cr*0.55, base.Y+base.H).
				LineTo(seamBotX, seamBotY).
				Close()
			p.FillPathGradient(&frontWall, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: frontTopShadow, At: 0.0},
					{Color: frontLit, At: 0.16},
					{Color: frontMid, At: 0.60},
					{Color: frontLow, At: 0.90},
					{Color: baseLip, At: 1.0},
				},
			})

			d.paintStrata(p, &frontWall, &sideWall, face, dx, dy, u, true)
			p.Line(seamTopX, seamTopY, seamBotX, seamBotY, max32(1.05*u, 0.9), s.RGBA(238, 246, 255, 0.50))

			var contour ui.Path
			contour.MoveTo(face.X+cr*0.3, face.Y+cr*0.6).
				LineTo(base.X, base.Y+cr*0.55).
				LineTo(base.X, base.Y+base.H-cr*0.55).
				LineTo(base.X+cr*0.55, base.Y+base.H).
				LineTo(base.X+base.W-cr*0.55, base.Y+base.H).
				LineTo(face.X+face.W-cr*0.3, face.Y+face.H-cr*0.6)
			p.StrokePath(&contour, max32(0.95*u, 0.8), s.RGBA(6, 10, 22, 0.72))
		} else {
			// Inner side wall is on the RIGHT; share exact diagonal corner seam at bottom-right.
			seamTopX, seamTopY := face.X+face.W-tuck*0.8, face.Y+face.H-tuck*0.8
			seamBotX, seamBotY := base.X+base.W-tuck*0.8, base.Y+base.H-tuck*0.8

			if dx > 0.35 {
				var sideWall ui.Path
				sideWall.MoveTo(face.X+face.W-tuck, face.Y+tuck*0.75).
					LineTo(base.X+base.W, base.Y+cr*0.55).
					LineTo(base.X+base.W, base.Y+base.H-cr*0.55).
					LineTo(seamBotX, seamBotY).
					LineTo(seamTopX, seamTopY).
					Close()
				p.FillPathGradient(&sideWall, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: sideTop, At: 0.0},
						{Color: sideMid, At: 0.52},
						{Color: sideLow, At: 1.0},
					},
				})
				frontWall.MoveTo(face.X+tuck*0.8, face.Y+face.H-tuck).
					LineTo(seamTopX, seamTopY).
					LineTo(seamBotX, seamBotY).
					LineTo(base.X+base.W-cr*0.55, base.Y+base.H).
					LineTo(base.X+cr*0.55, base.Y+base.H).
					Close()
				p.FillPathGradient(&frontWall, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: frontTopShadow, At: 0.0},
						{Color: frontLit, At: 0.16},
						{Color: frontMid, At: 0.60},
						{Color: frontLow, At: 0.90},
						{Color: baseLip, At: 1.0},
					},
				})
				d.paintStrata(p, &frontWall, &sideWall, face, dx, dy, u, false)
				p.Line(seamTopX, seamTopY, seamBotX, seamBotY, max32(1.05*u, 0.9), s.RGBA(238, 246, 255, 0.50))

				var contour ui.Path
				contour.MoveTo(face.X+cr*0.3, face.Y+face.H-cr*0.6).
					LineTo(base.X+cr*0.55, base.Y+base.H).
					LineTo(base.X+base.W-cr*0.55, base.Y+base.H).
					LineTo(base.X+base.W, base.Y+base.H-cr*0.55).
					LineTo(base.X+base.W, base.Y+cr*0.55).
					LineTo(face.X+face.W-cr*0.3, face.Y+cr*0.6)
				p.StrokePath(&contour, max32(0.95*u, 0.8), s.RGBA(6, 10, 22, 0.72))
			} else {
				frontWall.MoveTo(face.X+tuck*0.8, face.Y+face.H-tuck).
					LineTo(face.X+face.W-tuck*0.8, face.Y+face.H-tuck).
					LineTo(base.X+base.W-cr*0.55, base.Y+base.H).
					LineTo(base.X+cr*0.55, base.Y+base.H).
					Close()
				p.FillPathGradient(&frontWall, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: frontTopShadow, At: 0.0},
						{Color: frontLit, At: 0.16},
						{Color: frontMid, At: 0.60},
						{Color: frontLow, At: 0.90},
						{Color: baseLip, At: 1.0},
					},
				})
				d.paintStrata(p, &frontWall, nil, face, dx, dy, u, false)
			}
		}
	}

	// Crisp top-card overhang shadow onto the card-stock walls below.
	if d.count > 1 && dy > 1.2 {
		p.Shadow(face, cr, dx*0.08, 0.9*u, 1.6*u, 0, s.RGBA(6, 10, 22, 0.52))
	}

	// Top card sleeve / face-up card artwork + glossy protector sheen.
	p.Clip(face, cr, func() {
		p.Image(d.face, face, ui.Cover)
		if d.distinct && d.customTint && !d.faceUp {
			p.FillGradient(face, ui.LinearGradient{
				Angle: 145,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(126, 92, 240, 0.25), At: 0},
					{Color: s.RGBA(64, 44, 164, 0.20), At: 1},
				},
			}, 0)
		}
		p.FillGradient(face, ui.LinearGradient{
			Angle: 136,
			Stops: []ui.GradientStop{
				{Color: s.RGBA(255, 255, 255, 0.17), At: 0.0},
				{Color: s.RGBA(255, 255, 255, 0.04), At: 0.34},
				{Color: s.Transparent, At: 0.56},
				{Color: s.RGBA(0, 0, 0, 0.22), At: 1.0},
			},
		}, 0)
	})

	p.Border(face, rim.Alpha(0.92), max32(1.15*u, 1.0), cr)
	if face.W > 20 {
		inner := ui.Rect{X: face.X + 1.1, Y: face.Y + 1.1, W: face.W - 2.2, H: face.H - 2.2}
		p.Border(inner, s.RGBA(8, 12, 24, 0.40), 0.75, max32(cr-0.8, 0.6))
	}
	p.Line(face.X+cr, face.Y+0.8, face.X+face.W-cr, face.Y+0.8, 1.0, rimTop)
}

func (d deckStack) paintStrata(p *ui.Painter, frontWall, sideWall *ui.Path, face ui.Rect, dx, dy, u float32, leftSide bool) {
	step := max32(2.3*u, 2.1)
	lines := min(d.count-1, int(dy/step))
	if lines < 1 {
		return
	}
	p.ClipPath(frontWall, func() {
		for i := 1; i <= lines; i++ {
			t := float32(i) / float32(lines+1)
			y := face.Y + face.H + dy*t
			x0 := face.X + dx*t - 1
			x1 := face.X + face.W + dx*t + 1
			p.Line(x0, y, x1, y, 0.8, s.RGBA(18, 28, 46, 0.32))
			p.Line(x0, y+0.75, x1, y+0.75, 0.7, s.RGBA(255, 255, 255, 0.18))
		}
	})
	if sideWall != nil {
		p.ClipPath(sideWall, func() {
			edgeX := face.X + face.W
			if leftSide {
				edgeX = face.X
			}
			for i := 1; i <= lines; i++ {
				t := float32(i) / float32(lines+1)
				x := edgeX + dx*t
				y0 := face.Y + dy*t - 1
				y1 := face.Y + face.H + dy*t + 1
				p.Line(x, y0, x, y1, 0.8, s.RGBA(12, 18, 34, 0.34))
			}
		})
	}
}
