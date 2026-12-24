package views

import (
	"math"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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

// paintZoneEmblem renders crisp engraved vector iconography for empty duel field zones
// (Blue/Red Pendulum scales, Field compass rose, EMZ Link hexagon, and minimalist MON/S/T geometry).
func paintZoneEmblem(p *ui.Painter, r ui.Rect, con int, loc uint32, seq int, label string, field3D, linked bool) {
	inset := ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}
	if inset.W <= 12 || inset.H <= 12 {
		return
	}
	cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5

	// Outer engraved bevel border
	frameCol := s.RGBA(218, 182, 112, 0.22)
	if !field3D {
		frameCol = s.RGBA(218, 182, 112, 0.14)
	}
	if linked {
		frameCol = s.RGBA(56, 189, 248, 0.62)
	}
	p.Border(inset, frameCol, 1.0, 2)

	// Linked-Zone glowing corner brackets on empty MMZs pointed to by a Link Monster
	if linked {
		bLen := min32(inset.W, inset.H) * 0.22
		linkCol := s.Hex("#38BDF8").Alpha(0.88)
		x0, y0 := inset.X+1, inset.Y+1
		x1, y1 := inset.X+inset.W-1, inset.Y+inset.H-1
		p.Line(x0, y0, x0+bLen, y0, 2.0, linkCol)
		p.Line(x0, y0, x0, y0+bLen, 2.0, linkCol)
		p.Line(x1, y0, x1-bLen, y0, 2.0, linkCol)
		p.Line(x1, y0, x1, y0+bLen, 2.0, linkCol)
		p.Line(x0, y1, x0+bLen, y1, 2.0, linkCol)
		p.Line(x0, y1, x0, y1-bLen, 2.0, linkCol)
		p.Line(x1, y1, x1-bLen, y1, 2.0, linkCol)
		p.Line(x1, y1, x1, y1-bLen, 2.0, linkCol)
	}

	// 1. Pendulum Scale Zones: Blue diamond on S0/S6, Red diamond on S4/S7
	if loc == duel.LocSZone && (seq == 0 || seq == 4 || seq == 6 || seq == 7) {
		isLeftBlue := seq == 0 || seq == 6
		col := s.Hex("#38BDF8") // Blue Scale
		if !isLeftBlue {
			col = s.Hex("#F87171") // Red Scale
		}
		rad := min32(inset.W, inset.H) * 0.28
		var crystal ui.Path
		crystal.MoveTo(cx, cy-rad*1.15)
		crystal.LineTo(cx+rad*0.78, cy)
		crystal.LineTo(cx, cy+rad*1.15)
		crystal.LineTo(cx-rad*0.78, cy)
		crystal.Close()
		p.FillPath(&crystal, col.Alpha(0.12))
		p.StrokePath(&crystal, 1.5, col.Alpha(0.72))
		// Inner facet line
		p.Line(cx, cy-rad*0.68, cx, cy+rad*0.68, 1.0, col.Alpha(0.45))
		p.Line(cx-rad*0.44, cy, cx+rad*0.44, cy, 1.0, col.Alpha(0.45))
		return
	}

	// 2. Field Spell Zone: Compass Rose / 4-Point Star
	if label == "FLD" {
		col := s.Hex("#D4AF5F")
		if con == 0 {
			col = s.Hex("#34D399")
		}
		rad := min32(inset.W, inset.H) * 0.30
		p.StrokePath(circlePath(cx, cy, rad*0.72), 1.2, col.Alpha(0.45))
		var star ui.Path
		for i := 0; i < 8; i++ {
			ang := float64(i) * (math.Pi / 4.0)
			rLen := rad * 0.40
			if i%2 == 0 {
				rLen = rad * 1.05
			}
			x := cx + float32(math.Cos(ang))*rLen
			y := cy + float32(math.Sin(ang))*rLen
			if i == 0 {
				star.MoveTo(x, y)
			} else {
				star.LineTo(x, y)
			}
		}
		star.Close()
		p.FillPath(&star, col.Alpha(0.14))
		p.StrokePath(&star, 1.3, col.Alpha(0.68))
		return
	}

	// 3. Extra Monster Zone: Hexagonal Link Circuit Emblem
	if label == "EMZ" {
		col := s.Hex("#38BDF8")
		rad := min32(inset.W, inset.H) * 0.33
		p.StrokePath(polygonPath(cx, cy, rad, 6, math.Pi/6), 1.5, col.Alpha(0.62))
		p.StrokePath(polygonPath(cx, cy, rad*0.58, 6, math.Pi/6), 1.0, s.Hex("#E5BC61").Alpha(0.45))
		// Top & bottom link chevrons
		p.Line(cx-rad*0.28, cy-rad*0.20, cx, cy-rad*0.44, 1.3, col.Alpha(0.70))
		p.Line(cx+rad*0.28, cy-rad*0.20, cx, cy-rad*0.44, 1.3, col.Alpha(0.70))
		p.Line(cx-rad*0.28, cy+rad*0.20, cx, cy+rad*0.44, 1.3, col.Alpha(0.70))
		p.Line(cx+rad*0.28, cy+rad*0.20, cx, cy+rad*0.44, 1.3, col.Alpha(0.70))
		return
	}

	// 4. Main Monster Zone & Regular S/T Zone: Subtle engraved diamond motif
	dx, dy := inset.W*0.30, inset.H*0.30
	var dia ui.Path
	dia.MoveTo(cx, cy-dy)
	dia.LineTo(cx+dx, cy)
	dia.LineTo(cx, cy+dy)
	dia.LineTo(cx-dx, cy)
	dia.Close()
	diaCol := s.RGBA(218, 182, 112, 0.24)
	if loc == duel.LocSZone {
		diaCol = s.RGBA(96, 184, 212, 0.24)
	}
	if linked {
		diaCol = s.Hex("#38BDF8").Alpha(0.55)
	}
	p.StrokePath(&dia, 1.1, diaCol)
	if loc == duel.LocMZone {
		// Inner mini-diamond for Monster Zones to distinguish from S/T at a glance
		var inner ui.Path
		inner.MoveTo(cx, cy-dy*0.48)
		inner.LineTo(cx+dx*0.48, cy)
		inner.LineTo(cx, cy+dy*0.48)
		inner.LineTo(cx-dx*0.48, cy)
		inner.Close()
		p.StrokePath(&inner, 0.9, diaCol.Alpha(0.70))
	}
}

// paintSocketEmblem engraves a subtle Ankh (GY) or dimensional vortex (BAN) inside round pile sockets.
func paintSocketEmblem(p *ui.Painter, inner ui.Rect, label string) {
	cx, cy := inner.X+inner.W*0.5, inner.Y+inner.H*0.5
	rad := min32(inner.W, inner.H) * 0.34
	if rad < 6 {
		return
	}
	if label == "GY" {
		col := s.RGBA(212, 182, 120, 0.38)
		// Ankh loop + vertical stem + crossbar
		p.StrokePath(circlePath(cx, cy-rad*0.42, rad*0.32), 1.4, col)
		p.Line(cx, cy-rad*0.10, cx, cy+rad*0.86, 1.5, col)
		p.Line(cx-rad*0.48, cy+rad*0.14, cx+rad*0.48, cy+rad*0.14, 1.5, col)
		return
	}
	if label == "BAN" {
		col := s.RGBA(148, 163, 184, 0.36)
		p.StrokePath(circlePath(cx, cy, rad*0.72), 1.1, col)
		p.StrokePath(polygonPath(cx, cy, rad*0.92, 4, math.Pi/4), 1.1, col)
		p.StrokePath(polygonPath(cx, cy, rad*0.92, 4, 0), 1.0, col.Alpha(0.75))
	}
}

// paintCardLinkArrows draws glowing directional Link Arrow pips around a face-up Link Monster's card frame.
func paintCardLinkArrows(p *ui.Painter, r ui.Rect, screenMarkers uint32) {
	if screenMarkers == 0 || r.W < 18 || r.H < 24 {
		return
	}
	cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	sz := min32(r.W, r.H) * 0.14
	if sz < 4.5 {
		sz = 4.5
	}
	if sz > 9.0 {
		sz = 9.0
	}
	fillCol := s.Hex("#38BDF8")
	edgeCol := s.Hex("#E0F2FE")

	drawTri := func(ax, ay, bx, by, tx, ty float32) {
		var tri ui.Path
		tri.MoveTo(tx, ty).LineTo(ax, ay).LineTo(bx, by).Close()
		p.FillPath(&tri, fillCol.Alpha(0.95))
		p.StrokePath(&tri, 1.0, edgeCol.Alpha(0.92))
	}

	if screenMarkers&data.LinkT != 0 {
		drawTri(cx-sz*0.85, y0+sz*0.55, cx+sz*0.85, y0+sz*0.55, cx, y0-sz*0.45)
	}
	if screenMarkers&data.LinkB != 0 {
		drawTri(cx-sz*0.85, y1-sz*0.55, cx+sz*0.85, y1-sz*0.55, cx, y1+sz*0.45)
	}
	if screenMarkers&data.LinkL != 0 {
		drawTri(x0+sz*0.55, cy-sz*0.85, x0+sz*0.55, cy+sz*0.85, x0-sz*0.45, cy)
	}
	if screenMarkers&data.LinkR != 0 {
		drawTri(x1-sz*0.55, cy-sz*0.85, x1-sz*0.55, cy+sz*0.85, x1+sz*0.45, cy)
	}
	if screenMarkers&data.LinkTL != 0 {
		drawTri(x0+sz*1.05, y0+sz*0.10, x0+sz*0.10, y0+sz*1.05, x0-sz*0.28, y0-sz*0.28)
	}
	if screenMarkers&data.LinkTR != 0 {
		drawTri(x1-sz*1.05, y0+sz*0.10, x1-sz*0.10, y0+sz*1.05, x1+sz*0.28, y0-sz*0.28)
	}
	if screenMarkers&data.LinkBL != 0 {
		drawTri(x0+sz*1.05, y1-sz*0.10, x0+sz*0.10, y1-sz*1.05, x0-sz*0.28, y1+sz*0.28)
	}
	if screenMarkers&data.LinkBR != 0 {
		drawTri(x1-sz*1.05, y1-sz*0.10, x1-sz*0.10, y1-sz*1.05, x1+sz*0.28, y1+sz*0.28)
	}
}
