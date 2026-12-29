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
	con := 0
	if card != nil {
		con = card.Con
	}
	back := dc.App.Art.CardBackForPlayer(con)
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
	back     *ui.Bitmap
	face     *ui.Bitmap
	count    int
	extra    bool
	faceUp   bool
	field3D  bool
	player   int
	tilt     float32
	inward   float32 // +1 on left column (inner wall on right), -1 on right column (inner wall on left)
	shuffled time.Time
}

func (dc *DuelController) deckStack(st *duel.DuelState, player int, extra bool, count int, topFace *ui.Bitmap, field3D bool, tilt float32) deckStack {
	a := dc.App
	inward := float32(-1)
	if (player == 1) != extra {
		inward = 1
	}
	back := a.Art.CardBackForPlayer(player)
	face := back
	var faceUp bool
	if topFace != nil {
		face = topFace
		faceUp = true
	}
	d := deckStack{
		back:    back,
		face:    face,
		count:   count,
		extra:   extra,
		faceUp:  faceUp,
		field3D: field3D,
		player:  player,
		tilt:    tilt,
		inward:  inward,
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
		return 0
	}
	extraCards := min(d.count-1, 60)
	first40 := min(extraCards, 39)
	above40 := max(0, extraCards-39)
	return 0.65 + float32(first40)*0.30 + float32(above40)*0.15
}

func (d deckStack) metrics(w, h float32) (cardW, cardH, dx, dy, baseY, u float32) {
	u = min32(w/76, h/94)
	cardH = min32(h*0.80, (w*0.72)*86.0/59.0)
	cardW = cardH * 59.0 / 86.0

	rawDepth := d.thicknessUnits() * u
	if d.field3D {
		tiltScale := float32(1.0)
		shear := float32(0.22)
		if d.tilt > 16 {
			t := min32(1, (d.tilt-12)/18)
			tiltScale = 1.0 + 0.14*t
			shear = 0.22 + 0.06*t
		}
		if d.player == 1 {
			tiltScale *= 1.04
		}
		dy = rawDepth * tiltScale
		dx = dy * shear * d.inward
	} else {
		dy = rawDepth * 0.56
		dx = dy * 0.18 * d.inward
	}
	baseY = h - 7.5*u - cardH
	return
}

func (d deckStack) paint(p *ui.Painter, r ui.Rect) {
	w, h, dx, dy, baseRelY, u := d.metrics(r.W, r.H)

	// Ground the base of the deck on the slot pad so adding/drawing cards raises or lowers
	// the top of the stack naturally, matching EDOPro's Z-stacked card layers.
	baseY := r.Y + baseRelY
	baseX := r.X + (r.W-w)*0.5 + dx*0.5
	face := ui.Rect{X: baseX - dx, Y: baseY - dy, W: w, H: h}

	progress := shuffleProgress(p, d.shuffled)
	if progress >= 1 {
		d.packet(p, face, dx, dy, u, false)
		return
	}

	// Keep horizontal split strictly inside the slot margin so adjacent zero-gap piles
	// never overlap without paying a transformed clip-mask pass on every animation frame.
	split := float32(math.Sin(float64(progress) * 2 * math.Pi))
	lift := split * split
	low := ui.Rect{
		X: face.X + dx*0.5 - split*4.4*u,
		Y: face.Y + dy*0.5 + lift*1.6*u,
		W: w,
		H: h,
	}
	top := ui.Rect{
		X: face.X + split*5.0*u,
		Y: face.Y - lift*2.2*u,
		W: w,
		H: h,
	}
	d.packet(p, low, dx*0.5, dy*0.5, u, true)
	p.Transform(rotateAround(top.X+w*0.5, top.Y+h*0.5, split*0.065), func() {
		d.packet(p, top, dx*0.5, dy*0.5, u, true)
	})
}

func (d deckStack) packet(p *ui.Painter, face ui.Rect, dx, dy, u float32, compactShadow bool) {
	base := ui.Rect{X: face.X + dx, Y: face.Y + dy, W: face.W, H: face.H}

	// Lightweight ground shadow (no per-frame Gaussian blur pass inside the 3D table).
	shOffX := dx*0.14 + 0.8*u
	shOffY := 2.2 * u
	shAlpha := float32(0.46)
	if compactShadow {
		shOffX = dx * 0.08
		shOffY = 1.4 * u
		shAlpha = 0.34
	}
	p.Fill(ui.Rect{X: base.X + shOffX, Y: base.Y + shOffY, W: base.W, H: base.H}, s.RGBA(0, 0, 0, shAlpha), 0)

	// Draw stacked card-back layers from bottom to top (just like EDOPro's Z-stacked card
	// meshes) as unclipped rectangular quads so there is zero per-layer clip-mask overhead.
	if d.count > 1 && (dy > 0.35 || float32(math.Abs(float64(dx))) > 0.2) {
		dist := float32(math.Hypot(float64(dx), float64(dy)))
		stepPx := max32(1.35*u, 1.1)
		maxLayers := 10
		if compactShadow {
			stepPx = max32(2.6*u, 2.0)
			maxLayers = 3
		}
		layers := int(math.Ceil(float64(dist/stepPx))) + 1
		if layers < 2 {
			layers = 2
		}
		if layers > d.count {
			layers = d.count
		}
		if layers > maxLayers {
			layers = maxLayers
		}
		body := d.back
		if body == nil {
			body = d.face
		}
		for i := 0; i < layers-1; i++ {
			t := float32(i) / float32(layers-1)
			lr := ui.Rect{
				X: base.X - dx*t,
				Y: base.Y - dy*t,
				W: face.W,
				H: face.H,
			}
			p.Image(body, lr, ui.Cover)
			if i == 0 {
				p.Fill(lr, s.RGBA(20, 10, 4, 0.24), 0)
			} else if !compactShadow && i%2 == 0 {
				p.Fill(lr, s.RGBA(20, 10, 4, 0.08*(1.0-t)+0.03), 0)
			}
		}
	}

	// Top card sleeve (or face-up Pendulum / Convulsion of Nature top card).
	p.Image(d.face, face, ui.Cover)
	p.Border(face, s.RGBA(0, 0, 0, 0.28), max32(0.8*u, 0.7), 0)
}
