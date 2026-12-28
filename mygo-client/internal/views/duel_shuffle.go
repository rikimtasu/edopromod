package views

import (
	"math"
	"time"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"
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
	back      *ui.Bitmap
	count     int
	distinct  bool
	direction float32
	shuffled  time.Time
}

func (dc *DuelController) deckStack(st *duel.DuelState, player int, extra bool, count int) deckStack {
	a := dc.App
	d := deckStack{back: a.Art.CardBack(), count: count, direction: 1}
	d.distinct = extra && a.SetDistinctExtraSleeve != nil && a.SetDistinctExtraSleeve.Get()
	if extra != (player == 1) {
		d.direction = -1
	}
	if st != nil && count > 1 && !a.noAnimations() {
		d.shuffled = st.DeckShuffledAt[player]
		if extra {
			d.shuffled = st.ExtraShuffledAt[player]
		}
	}
	return d
}

func (d deckStack) paint(p *ui.Painter, r ui.Rect) {
	// Leave the lower band clear for the stationary count badge.
	u := min32(r.W/76, r.H/94)
	h := 59 * u
	w := h * 59 / 86
	depth := min32(13, float32(math.Sqrt(float64(d.count-1)))*2.1) * u
	face := ui.Rect{X: r.X + (r.W-w)/2 - depth*.22*d.direction, Y: r.Y + 4*u, W: w, H: h}
	shadow := face
	shadow.X += depth*.44*d.direction + 2*u
	shadow.Y += depth + 3*u
	p.Fill(shadow, s.RGBA(0, 0, 0, .67), 3*u)
	progress := shuffleProgress(p, d.shuffled)
	if progress >= 1 {
		d.packet(p, face, depth)
		return
	}
	// Two alternating cuts reunite exactly at the resting position.
	split := float32(math.Sin(float64(progress) * 2 * math.Pi))
	lift := split * split
	low := face
	low.X += depth*.22*d.direction - split*9*u
	low.Y += depth*.5 + lift*2*u
	face.X += split * 12 * u
	face.Y -= lift * 2 * u
	d.packet(p, low, depth*.5)
	p.Transform(rotateAround(face.X+w/2, face.Y+h/2, split*.085), func() { d.packet(p, face, depth*.5) })
}

func (d deckStack) packet(p *ui.Painter, face ui.Rect, depth float32) {
	ink := theme.NeosGold
	if d.distinct {
		ink = theme.CatLavender
	}
	// Alternate paper and sleeve edges, with a darker side face. Bound the
	// layer count by visible depth, even for unusually large decks.
	layers := min(d.count-1, int(math.Ceil(float64(depth))))
	for i := layers; i > 0; i-- {
		z := depth * float32(i) / float32(layers)
		edge := face
		edge.X += z * .44 * d.direction
		edge.Y += z
		c := s.Hex("#36445F")
		if i%2 == 0 {
			c = s.Hex("#B8C7D9")
		}
		p.Fill(edge, c, 2)
		x := edge.X
		if d.direction > 0 {
			x += edge.W - 2
		}
		p.Fill(ui.Rect{X: x, Y: edge.Y, W: 2, H: edge.H}, s.RGBA(8, 12, 30, .52), 1)
	}
	p.Image(d.back, face, ui.Cover)
	if d.distinct {
		p.Fill(face, s.RGBA(56, 84, 210, .30), 2)
	}
	p.Border(face, ink.Alpha(.85), 1, 2)
	p.Line(face.X+2, face.Y+1, face.X+face.W-2, face.Y+1, 1, theme.NeosRimTop)
}
