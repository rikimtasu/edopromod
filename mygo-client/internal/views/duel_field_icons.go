package views

import (
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) showFieldIcons() bool {
	return a.SetShowFieldIcons == nil || a.SetShowFieldIcons.Get()
}

func (a *App) renderFieldIconsSwitch() {
	ui.Switch(a.SetShowFieldIcons, "").Label(a.T("duel.show_field_icons")).OnChange(a.saveSettings)
}

// screenLinkMarkers returns a Link Monster's 8-directional marker bitmask oriented in
// screen space (rotating Opponent Link markers 180 degrees so arrows point to the exact
// visual zones on screen).
func screenLinkMarkers(markers uint32, con int) uint32 {
	if con != 1 {
		return markers
	}
	var rot uint32
	if markers&data.LinkTL != 0 {
		rot |= data.LinkBR
	}
	if markers&data.LinkT != 0 {
		rot |= data.LinkB
	}
	if markers&data.LinkTR != 0 {
		rot |= data.LinkBL
	}
	if markers&data.LinkL != 0 {
		rot |= data.LinkR
	}
	if markers&data.LinkR != 0 {
		rot |= data.LinkL
	}
	if markers&data.LinkBL != 0 {
		rot |= data.LinkTR
	}
	if markers&data.LinkB != 0 {
		rot |= data.LinkT
	}
	if markers&data.LinkBR != 0 {
		rot |= data.LinkTL
	}
	return rot
}

type gridCoord struct {
	col int // -2..+2 for M0..M4, -1 for Left EMZ, +1 for Right EMZ
	row int // -1=Opp Mon, 0=EMZ, +1=Player Mon
}

func monsterGridCoord(con, seq int) (gridCoord, bool) {
	if seq == 5 {
		if con == 0 {
			return gridCoord{col: -1, row: 0}, true // Left EMZ
		}
		return gridCoord{col: 1, row: 0}, true // Opp Left EMZ = screen Right EMZ
	}
	if seq == 6 {
		if con == 0 {
			return gridCoord{col: 1, row: 0}, true // Right EMZ
		}
		return gridCoord{col: -1, row: 0}, true // Opp Right EMZ = screen Left EMZ
	}
	if seq < 0 || seq > 4 {
		return gridCoord{}, false
	}
	if con == 0 {
		return gridCoord{col: seq - 2, row: 1}, true
	}
	return gridCoord{col: (4 - seq) - 2, row: -1}, true
}

func gridCoordToMonsterZones(gc gridCoord) []duel.ZoneRef {
	switch gc.row {
	case 1:
		seq := gc.col + 2
		if seq >= 0 && seq <= 4 {
			return []duel.ZoneRef{{Con: 0, Loc: duel.LocMZone, Seq: seq}}
		}
	case -1:
		seq := 4 - (gc.col + 2)
		if seq >= 0 && seq <= 4 {
			return []duel.ZoneRef{{Con: 1, Loc: duel.LocMZone, Seq: seq}}
		}
	case 0:
		if gc.col == -1 {
			return []duel.ZoneRef{
				{Con: 0, Loc: duel.LocMZone, Seq: 5},
				{Con: 1, Loc: duel.LocMZone, Seq: 6},
			}
		}
		if gc.col == 1 {
			return []duel.ZoneRef{
				{Con: 0, Loc: duel.LocMZone, Seq: 6},
				{Con: 1, Loc: duel.LocMZone, Seq: 5},
			}
		}
	}
	return nil
}

// computeLinkedMonsterZones returns the set of Monster Zones currently pointed to
// by any face-up Link Monster on either side of the board.
func computeLinkedMonsterZones(st *duel.DuelState) map[duel.ZoneRef]bool {
	out := make(map[duel.ZoneRef]bool)
	if st == nil || st.DB == nil {
		return out
	}
	dirs := []struct {
		bit  uint32
		dCol int
		dRow int
	}{
		{data.LinkTL, -1, -1},
		{data.LinkT, 0, -1},
		{data.LinkTR, 1, -1},
		{data.LinkL, -1, 0},
		{data.LinkR, 1, 0},
		{data.LinkBL, -1, 1},
		{data.LinkB, 0, 1},
		{data.LinkBR, 1, 1},
	}
	for con := 0; con < 2; con++ {
		for seq := 0; seq < 7; seq++ {
			fc := st.MZone[con][seq]
			if fc == nil || !fc.IsFaceUp() || fc.Code == 0 {
				continue
			}
			meta := st.DB.Cards[fc.Code]
			if meta == nil || !meta.IsLink() {
				continue
			}
			markers := screenLinkMarkers(meta.LinkMarkers(), con)
			if markers == 0 {
				continue
			}
			origin, ok := monsterGridCoord(con, seq)
			if !ok {
				continue
			}
			for _, d := range dirs {
				if markers&d.bit == 0 {
					continue
				}
				target := gridCoord{col: origin.col + d.dCol, row: origin.row + d.dRow}
				for _, z := range gridCoordToMonsterZones(target) {
					out[z] = true
				}
			}
		}
	}
	return out
}

// statDeltaColor returns Emerald when buffed, Crimson when debuffed, or baseCol when unchanged.
func statDeltaColor(current, original int32, baseCol s.Color) s.Color {
	if original < 0 {
		return baseCol
	}
	if current > original {
		return s.Hex("#4ADE80")
	}
	if current < original {
		return s.Hex("#F87171")
	}
	return baseCol
}

func paintArenaSky(p *ui.Painter, r ui.Rect) {
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.44},
		Stops: []ui.GradientStop{
			{Color: s.RGBA(39, 139, 194, 0.80), At: 0},
			{Color: s.RGBA(20, 59, 102, 0.76), At: 0.56},
			{Color: s.RGBA(3, 6, 17, 0.94), At: 1},
		},
	}, 0)
	// Fixed positions keep the sky still during hover and layout updates.
	for i := 1; i <= 42; i++ {
		x := r.X + r.W*float32(i*317%997)/997
		y := r.Y + r.H*float32(i*i*43%991)/991
		if i%7 == 0 {
			paintDiamond(p, x, y, 1.9, s.RGBA(253, 219, 152, 0.64))
		} else {
			p.Fill(ui.Rect{X: x, Y: y, W: 1.5, H: 1.5}, s.RGBA(173, 215, 255, 0.44), 0)
		}
	}
}

// Keep the gold inlay in the open spaces either side of the extra monster zones.
func paintArenaMeridian(p *ui.Painter, r ui.Rect) {
	cx, cy := r.X+r.W/2, r.Y+r.H*0.496
	unit := r.W / 812
	gold := s.Hex("#F4CE88")
	blue := s.Hex("#83DFFF")
	for _, side := range []float32{-1, 1} {
		x := cx + side*228*unit
		for _, dir := range []float32{-1, 1} {
			p.Line(x+dir*18*unit, cy, x+dir*54*unit, cy, 1.4, gold.Alpha(0.7))
			paintDiamond(p, x+dir*42*unit, cy, 2.6*unit, gold)
		}
		p.StrokePath(circlePath(x, cy, 19*unit), 1, blue.Alpha(0.32))
		p.StrokePath(polygonPath(x, cy, 16*unit, 4, 0), 1.3, gold.Alpha(0.74))
		paintDiamond(p, x, cy, 6*unit, blue.Alpha(0.86))
	}
	p.StrokePath(circlePath(cx, cy, 45*unit), 1, gold.Alpha(0.38))
	p.StrokePath(circlePath(cx, cy, 41*unit), 1, blue.Alpha(0.35))
}

// Parse once. Painter.Icon caches the mask for each rendered size, including
// the mirrored Pendulum silhouettes; tints can change without rebuilding it.
func fieldGlyph(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="currentColor" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

const scaleGlyph = `
	<path d="M17 12 51 32 17 52 23 32Z" opacity=".23"/>
	<path d="M17 12 51 32 17 52 23 32Z" fill="none" stroke="currentColor" stroke-width="3"/>
	<path d="M18 13 32 32 50 32Z" opacity=".85"/><path d="M18 51 32 32 50 32Z" opacity=".35"/>
	<path d="M8 17 Q1 32 8 47 M27 7 Q46 5 56 23 M27 57 Q46 59 56 41" fill="none" stroke="currentColor" stroke-width="2.5" opacity=".66"/>
	<path d="M7 25 11 32 7 39 3 32Z"/>`

var (
	pendulumRight   = fieldGlyph(scaleGlyph)
	pendulumLeft    = fieldGlyph(`<g transform="translate(64 0) scale(-1 1)">` + scaleGlyph + `</g>`)
	fieldSpellGlyph = fieldGlyph(`
		<path d="M7 37 A25 25 0 1 1 57 37" fill="none" stroke="currentColor" stroke-width="3" opacity=".72"/>
		<circle cx="41" cy="21" r="5.5"/>
		<path d="M5 45 25 18 38 36 45 28 59 45Z" opacity=".22"/>
		<path d="M5 45 25 18 44 45 M35 40 45 28 59 45 M5 45 H59 M15 52 H49 M26 58 H38" stroke="currentColor" stroke-width="3.3" fill="none"/>
		<path d="M13 35 25 18 35 32 26 29 22 34 20 31Z"/>`)
	linkGlyph = fieldGlyph(`
		<path d="M23 7 H41 L57 23 V41 L41 57 H23 L7 41 V23Z" stroke="currentColor" stroke-width="2.4" fill="none" opacity=".52"/>
		<path d="M25 30 20 35 A7 7 0 0 0 30 45 L36 39 Q40 35 37 30 M39 34 44 29 A7 7 0 0 0 34 19 L28 25 Q24 29 27 34" stroke="currentColor" stroke-width="4.6" fill="none"/>
		<path d="M32 1 38 8 26 8Z M32 63 38 56 26 56Z M1 32 8 26 8 38Z M63 32 56 26 56 38Z"/>
		<path d="M10 10 19 11 11 19Z M54 10 45 11 53 19Z M10 54 19 53 11 45Z M54 54 45 53 53 45Z" opacity=".8"/>`)
	monsterGlyph = fieldGlyph(`
		<path d="M7 7 24 20 32 14 40 20 57 7 51 28 44 34 46 46 36 55 36 39 47 31 34 34 32 30 30 34 17 31 28 39 28 55 18 46 20 34 13 28Z"/>
		<path d="M32 4 38 14 32 10 26 14Z M32 37 34 55 32 60 30 55Z"/>`)
	spellTrapGlyph = fieldGlyph(`
		<path d="M7 20 Q17 18 32 26 Q47 18 57 20 V49 Q44 48 32 55 Q20 48 7 49Z" opacity=".20"/>
		<path d="M20 20 Q14 18 7 19 V47 Q21 46 32 53 Q43 46 57 47 V19 Q50 18 44 20 M32 32 V53 M14 28 23 31 M50 28 41 31 M14 36 23 39 M50 36 41 39" fill="none" stroke="currentColor" stroke-width="3.5"/>
		<path d="M32 2 36 13 46 16 36 20 32 30 28 20 18 16 28 13Z"/>`)
	graveGlyph = fieldGlyph(`
		<path d="M14 49 V24 A18 18 0 0 1 50 24 V49Z" opacity=".18"/>
		<path d="M14 48 V24 A18 18 0 0 1 50 24 V48 M9 48 H55 M5 56 H59 M32 17 V38 M23 25 H41" fill="none" stroke="currentColor" stroke-width="4.5"/>`)
	banishedGlyph = fieldGlyph(`
		<path d="M9 42 A25 25 0 0 1 42 9 M55 22 A25 25 0 0 1 22 55" fill="none" stroke="currentColor" stroke-width="4.5"/>
		<path d="M18 34 A14 14 0 0 1 34 18 M46 30 A14 14 0 0 1 30 46" fill="none" stroke="currentColor" stroke-width="3.5" opacity=".62"/>
		<path d="M4 60 28 28 60 4 36 36Z"/>`)
	deckGlyph = fieldGlyph(`<path d="M7 22 32 9 57 22 32 35Z M7 32 32 45 57 32 M7 42 32 55 57 42" fill="none" stroke="currentColor" stroke-width="4"/>`)
)

func pendulumSymbol(con, seq int) (*ui.SVG, s.Color) {
	// Color follows the controller's scale; the tip always points into the field.
	blue := seq == 0 || seq == 6
	glyph := pendulumLeft
	if blue == (con == 0) {
		glyph = pendulumRight
	}
	if blue {
		return glyph, s.Hex("#57CEFF")
	}
	return glyph, s.Hex("#FF7585")
}

func paintLayoutSlot(p *ui.Painter, r ui.Rect, layout string, con int, loc uint32, seq int, label string, field3D, linked, showIcons bool) {
	if layout == data.LayoutArena || linked {
		paintZoneCorners(p, r, loc, field3D, linked)
	}
	if !showIcons {
		return
	}
	size := min32(r.W, r.H)
	if size < 16 {
		return
	}
	var icon *ui.SVG
	var tint s.Color
	scale := float32(0.56)
	switch {
	case linked || label == "EMZ":
		icon, tint = linkGlyph, s.Hex("#6AD9FF").Alpha(0.82)
		if layout == data.LayoutClassic {
			tint = s.Hex("#CEB1FF")
		}
		if linked {
			tint = s.Hex("#9FF5FF")
		}
		if layout != data.LayoutArena && layout != data.LayoutMinimalist {
			p.Fill(r, tint.Alpha(0.09), 6)
		}
		scale = 0.61
	case label == "FLD":
		icon, tint = fieldSpellGlyph, s.Hex("#68EBC3").Alpha(0.90)
	case loc == duel.LocSZone && (seq == 0 || seq == 4 || seq == 6 || seq == 7):
		icon, tint = pendulumSymbol(con, seq)
	case loc == duel.LocMZone:
		icon, tint, scale = monsterGlyph, s.RGBA(244, 211, 155, 0.32), 0.36
	case loc == duel.LocSZone:
		icon, tint, scale = spellTrapGlyph, s.RGBA(158, 204, 255, 0.35), 0.38
	default:
		return
	}
	if layout == data.LayoutMinimalist && !linked {
		scale *= 0.64
		tint = s.RGBA(200, 214, 222, 0.32)
		if label == "FLD" || label == "EMZ" || icon == pendulumLeft || icon == pendulumRight {
			tint = fieldAccent(layout, con).Alpha(0.58)
		}
	} else if layout == data.LayoutArena && !linked {
		scale *= .72
		tint = tint.Alpha(.3)
	} else if (icon == monsterGlyph || icon == spellTrapGlyph) && layout != data.LayoutArena {
		tint = fieldAccent(layout, con).Alpha(0.25)
	}
	d := size * scale
	p.Icon(icon, ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + (r.H-d)/2, W: d, H: d}, tint)
}

// The arrow tips sit on the card edges. The dark outline separates them from
// high-contrast artwork and the notch makes the direction visible at small sizes.
func paintCardLinkArrows(p *ui.Painter, r ui.Rect, markers uint32) {
	if markers == 0 || r.W < 18 || r.H < 24 {
		return
	}
	length := clampFloat(min32(r.W, r.H)*0.17, 5, 12)
	for _, dir := range []struct {
		bit  uint32
		x, y float32
	}{
		{data.LinkTL, -1, -1}, {data.LinkT, 0, -1}, {data.LinkTR, 1, -1},
		{data.LinkL, -1, 0}, {data.LinkR, 1, 0},
		{data.LinkBL, -1, 1}, {data.LinkB, 0, 1}, {data.LinkBR, 1, 1},
	} {
		if markers&dir.bit == 0 {
			continue
		}
		x, y := r.X+(1+dir.x)*r.W/2, r.Y+(1+dir.y)*r.H/2
		dx, dy := dir.x*length, dir.y*length
		if dx != 0 && dy != 0 {
			dx *= 0.78
			dy *= 0.78
		}
		var arrow ui.Path
		arrow.MoveTo(x, y).LineTo(x-dx+dy*0.78, y-dy-dx*0.78).LineTo(x-dx*0.67, y-dy*0.67).LineTo(x-dx-dy*0.78, y-dy+dx*0.78).Close()
		p.StrokePath(&arrow, 3, s.RGBA(3, 11, 31, 0.97))
		p.FillPath(&arrow, s.Hex("#20C9FF"))
		p.StrokePath(&arrow, 1, s.Hex("#E0FBFF"))
	}
}

func paintZoneCorners(p *ui.Painter, r ui.Rect, loc uint32, field3D, linked bool) {
	inset := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
	if inset.W <= 12 || inset.H <= 12 {
		return
	}
	cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5

	frameCol := s.RGBA(153, 201, 238, 0.45)
	if loc == duel.LocMZone {
		frameCol = s.RGBA(153, 232, 255, 0.72)
	}
	bLen, weight := min32(inset.W, inset.H)*0.2, float32(1.4)
	if linked {
		frameCol = s.Hex("#54DFFF")
		bLen, weight = bLen*2, 2.5
		p.Border(inset, frameCol.Alpha(0.62), 1, 2)
	}
	for _, dx := range []float32{-1, 1} {
		for _, dy := range []float32{-1, 1} {
			if !linked && dx == dy {
				continue
			}
			x, y := cx+dx*inset.W/2, cy+dy*inset.H/2
			var corner ui.Path
			corner.MoveTo(x-dx*bLen, y).LineTo(x, y).LineTo(x, y-dy*bLen)
			p.StrokePath(&corner, weight, frameCol)
		}
	}
}
