package duel

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"edopromod/mygo-client/internal/data"
)

// ComboStep captures a single meaningful combo action extracted from a replay packet stream.
type ComboStep struct {
	Index    int
	Turn     int
	Phase    string
	Player   int
	Action   string // "Normal Summon", "Special Summon", "Activate", "Set", "Flip Summon"
	CardCode uint32
	CardName string
	Detail   string
}

// ComboGuide holds a structured step-by-step combo breakdown and end-board summary.
type ComboGuide struct {
	Title       string
	PlayerNames [2]string
	TotalTurns  int
	Steps       []ComboStep
	EndBoardP0  []FieldCard
	EndBoardP1  []FieldCard
	EndHandP0   []FieldCard
	EndGraveP0  []FieldCard
}

// ExtractComboGuide replays a packet stream offline to extract key combo plays and the resulting end board.
func ExtractComboGuide(db *data.CardDB, pkts []RawPacket, title string) *ComboGuide {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Duel Combo Guide"
	}
	st := NewDuelState(db, cleanTitle, "Player 1", "Player 2", 8000)
	st.RevealAll = true
	st.CompatMode = replayCompat(pkts)

	g := &ComboGuide{
		Title:       cleanTitle,
		PlayerNames: [2]string{"Player 1", "Player 2"},
	}

	cardName := func(code uint32) string {
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		if code == 0 {
			return "Unknown Card"
		}
		return fmt.Sprintf("Card #%d", code)
	}

	addStep := func(player int, action string, code uint32, detail string) {
		if code == 0 {
			return
		}
		// Deduplicate immediate identical adjacent steps (e.g., Summoning + Summoned)
		if n := len(g.Steps); n > 0 {
			prev := g.Steps[n-1]
			if prev.Turn == st.Turn && prev.Player == player && prev.Action == action && prev.CardCode == code {
				return
			}
		}
		g.Steps = append(g.Steps, ComboStep{
			Index:    len(g.Steps) + 1,
			Turn:     st.Turn,
			Phase:    comboPhaseName(st.Phase),
			Player:   player,
			Action:   action,
			CardCode: code,
			CardName: cardName(code),
			Detail:   detail,
		})
	}

	for _, p := range pkts {
		// Inspect key combo messages before/after applying to DuelState
		switch p.Type {
		case MsgSummoning:
			if len(p.Data) >= 6 {
				r := &byteReader{b: p.Data}
				code := r.u32()
				con := st.mapPlayer(r.u8())
				addStep(con, "Normal Summon", code, "")
			}
		case MsgSpSummoning:
			if len(p.Data) >= 6 {
				r := &byteReader{b: p.Data}
				code := r.u32()
				con := st.mapPlayer(r.u8())
				addStep(con, "Special Summon", code, "")
			}
		case MsgFlipSummoning:
			if len(p.Data) >= 6 {
				r := &byteReader{b: p.Data}
				code := r.u32()
				con := st.mapPlayer(r.u8())
				addStep(con, "Flip Summon", code, "")
			}
		case MsgChaining:
			if len(p.Data) >= 10 {
				r := &byteReader{b: p.Data}
				code := r.u32()
				con := st.mapPlayer(r.u8())
				loc := uint32(r.u8())
				locLabel := ""
				switch loc {
				case LocHand:
					locLabel = "from Hand"
				case LocGrave:
					locLabel = "from GY"
				case LocRemoved:
					locLabel = "from Banished"
				case LocExtra:
					locLabel = "from Extra Deck"
				case LocMZone, LocSZone:
					locLabel = "on Field"
				}
				addStep(con, "Activate", code, locLabel)
			}
		case MsgSet:
			if len(p.Data) >= 6 {
				r := &byteReader{b: p.Data}
				code := r.u32()
				con := st.mapPlayer(r.u8())
				if code != 0 {
					addStep(con, "Set", code, "")
				}
			}
		}
		st.ApplyMessage(p.Type, p.Data, st.CompatMode)
	}

	g.TotalTurns = st.Turn
	g.PlayerNames = st.PlayerNames
	for _, fc := range st.MZone[0] {
		if fc != nil && fc.Code != 0 {
			g.EndBoardP0 = append(g.EndBoardP0, *fc)
		}
	}
	for _, fc := range st.SZone[0] {
		if fc != nil && fc.Code != 0 {
			g.EndBoardP0 = append(g.EndBoardP0, *fc)
		}
	}
	for _, fc := range st.MZone[1] {
		if fc != nil && fc.Code != 0 {
			g.EndBoardP1 = append(g.EndBoardP1, *fc)
		}
	}
	for _, fc := range st.SZone[1] {
		if fc != nil && fc.Code != 0 {
			g.EndBoardP1 = append(g.EndBoardP1, *fc)
		}
	}
	for _, fc := range st.Hand[0] {
		if fc != nil && fc.Code != 0 {
			g.EndHandP0 = append(g.EndHandP0, *fc)
		}
	}
	for _, fc := range st.Grave[0] {
		if fc != nil && fc.Code != 0 {
			g.EndGraveP0 = append(g.EndGraveP0, *fc)
		}
	}
	return g
}

// ExportComboGuideMarkdown writes a clean, readable Markdown combo guide to destPath.
func ExportComboGuideMarkdown(g *ComboGuide, db *data.CardDB, destPath string) error {
	if g == nil {
		return fmt.Errorf("combo guide is nil")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	cardName := func(code uint32) string {
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		return fmt.Sprintf("Card #%d", code)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s\n\n", g.Title))
	b.WriteString(fmt.Sprintf("- **Players:** %s vs %s\n", g.PlayerNames[0], g.PlayerNames[1]))
	b.WriteString(fmt.Sprintf("- **Turns Recorded:** %d · **Total Steps:** %d\n\n", g.TotalTurns, len(g.Steps)))
	b.WriteString("## Step-by-Step Combo Line\n\n")
	curTurn := -1
	for _, s := range g.Steps {
		if s.Turn != curTurn {
			curTurn = s.Turn
			b.WriteString(fmt.Sprintf("### Turn %d\n\n", curTurn))
		}
		who := g.PlayerNames[0]
		if s.Player == 1 {
			who = g.PlayerNames[1]
		}
		detail := ""
		if s.Detail != "" {
			detail = " (" + s.Detail + ")"
		}
		b.WriteString(fmt.Sprintf("%d. **[%s · %s]** %s — **%s**%s\n", s.Index, who, s.Phase, s.Action, s.CardName, detail))
	}
	if len(g.EndBoardP0) > 0 {
		b.WriteString("\n## End Board (" + g.PlayerNames[0] + ")\n\n")
		for _, fc := range g.EndBoardP0 {
			b.WriteString(fmt.Sprintf("- **%s** (ATK %d / DEF %d)\n", cardName(fc.Code), fc.ATK, fc.DEF))
		}
	}
	if len(g.EndHandP0) > 0 {
		b.WriteString("\n## Follow-Up Hand (" + g.PlayerNames[0] + ")\n\n")
		for _, fc := range g.EndHandP0 {
			b.WriteString(fmt.Sprintf("- %s\n", cardName(fc.Code)))
		}
	}
	return os.WriteFile(destPath, []byte(b.String()), 0o644)
}

// ExportComboGuidePNG renders a visual step-by-step combo sheet PNG using pure Go
// with scaled card art thumbnails, numbered action pills, flow arrows, and an End Board strip.
func ExportComboGuidePNG(g *ComboGuide, db *data.CardDB, artLookup func(uint32) string, destPath string) error {
	if g == nil {
		return fmt.Errorf("combo guide is nil")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	const (
		cols      = 4
		cardW     = 240
		cardH     = 112
		gapX      = 22
		gapY      = 18
		padX      = 28
		headerH   = 78
		endBoardH = 148
		maxSteps  = 28
		thumbW    = 64
		thumbH    = 92
	)
	steps := g.Steps
	if len(steps) > maxSteps {
		steps = steps[:maxSteps]
	}
	rows := (len(steps) + cols - 1) / cols
	if rows < 1 {
		rows = 1
	}
	width := padX*2 + cols*cardW + (cols-1)*gapX
	height := headerH + rows*cardH + (rows-1)*gapY + 24 + endBoardH + 24

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bg := color.RGBA{12, 16, 26, 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	// Header banner
	cgFillRect(img, 0, 0, width, headerH, color.RGBA{20, 28, 46, 255})
	cgFillRect(img, 0, headerH-2, width, headerH, color.RGBA{56, 189, 248, 255})
	cgDrawText(img, padX, 30, truncateStr(g.Title, 82), color.RGBA{248, 250, 252, 255})
	sub := fmt.Sprintf("%s vs %s  |  Turns: %d  |  Steps: %d (showing %d)  |  mygo-client",
		g.PlayerNames[0], g.PlayerNames[1], g.TotalTurns, len(g.Steps), len(steps))
	cgDrawText(img, padX, 54, truncateStr(sub, 120), color.RGBA{148, 163, 184, 255})

	// Step cards
	for i, s := range steps {
		r := i / cols
		c := i % cols
		x := padX + c*(cardW+gapX)
		y := headerH + 16 + r*(cardH+gapY)

		cardBG := color.RGBA{22, 30, 48, 255}
		border := color.RGBA{51, 65, 85, 255}
		if s.Player == 1 {
			border = color.RGBA{239, 68, 68, 190}
		} else {
			border = color.RGBA{56, 189, 248, 190}
		}
		cgFillRect(img, x, y, x+cardW, y+cardH, cardBG)
		cgStrokeRect(img, x, y, x+cardW, y+cardH, border)

		// Card art thumbnail
		tx, ty := x+10, y+10
		drawCardArtThumb(img, tx, ty, thumbW, thumbH, s.CardCode, artLookup)

		// Step badge + metadata
		badgeCol := actionColor(s.Action)
		cgFillRect(img, x+82, y+10, x+cardW-10, y+28, badgeCol)
		cgDrawText(img, x+88, y+23, fmt.Sprintf("#%d T%d %s", s.Index, s.Turn, shortAction(s.Action)), color.RGBA{255, 255, 255, 255})

		// Card name (wrapped up to 2 lines)
		nameLines := wrapText(s.CardName, 20, 2)
		for li, ln := range nameLines {
			cgDrawText(img, x+82, y+48+li*16, ln, color.RGBA{241, 245, 249, 255})
		}
		meta := s.Phase
		if s.Detail != "" {
			meta += " · " + s.Detail
		}
		cgDrawText(img, x+82, y+96, truncateStr(meta, 21), color.RGBA{148, 163, 184, 255})

		// Flow arrow to next card in row
		if i+1 < len(steps) && c < cols-1 {
			ax := x + cardW + 4
			ay := y + cardH/2
			cgFillRect(img, ax, ay-1, ax+gapX-8, ay+2, color.RGBA{94, 234, 212, 220})
		}
	}

	// End Board footer strip
	ey := headerH + 16 + rows*cardH + (rows-1)*gapY + 14
	cgFillRect(img, padX, ey, width-padX, ey+endBoardH, color.RGBA{18, 25, 42, 255})
	cgStrokeRect(img, padX, ey, width-padX, ey+endBoardH, color.RGBA{99, 102, 241, 200})
	cgDrawText(img, padX+14, ey+22, fmt.Sprintf("END BOARD (%s) — %d cards on field  |  %d in hand  |  %d in GY",
		g.PlayerNames[0], len(g.EndBoardP0), len(g.EndHandP0), len(g.EndGraveP0)), color.RGBA{199, 210, 254, 255})

	maxEnd := (width - padX*2 - 28) / 86
	for i, fc := range g.EndBoardP0 {
		if i >= maxEnd {
			break
		}
		bx := padX + 14 + i*86
		by := ey + 34
		drawCardArtThumb(img, bx, by, 68, 96, fc.Code, artLookup)
		nm := ""
		if db != nil {
			if c := db.Cards[fc.Code]; c != nil {
				nm = c.Name
			}
		}
		if nm != "" {
			cgDrawText(img, bx, by+108, truncateStr(nm, 11), color.RGBA{226, 232, 240, 255})
		}
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// ExportComboGuideFiles exports both .md and .png combo guides into <root>/replays/combos/.
func ExportComboGuideFiles(root string, db *data.CardDB, pkts []RawPacket, title string, artLookup func(uint32) string) (pngPath, mdPath string, err error) {
	g := ExtractComboGuide(db, pkts, title)
	dir := filepath.Join(root, "replays", "combos")
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		return "", "", mkErr
	}
	base := data.SanitizeDeckName(title)
	if base == "" {
		base = "Combo_" + time.Now().Format("20060102_150405")
	}
	mdPath = filepath.Join(dir, base+".md")
	pngPath = filepath.Join(dir, base+".png")
	if err = ExportComboGuideMarkdown(g, db, mdPath); err != nil {
		return "", "", err
	}
	if err = ExportComboGuidePNG(g, db, artLookup, pngPath); err != nil {
		return "", mdPath, err
	}
	return pngPath, mdPath, nil
}

func actionColor(action string) color.RGBA {
	switch action {
	case "Normal Summon":
		return color.RGBA{217, 119, 6, 255}
	case "Special Summon":
		return color.RGBA{37, 99, 235, 255}
	case "Activate":
		return color.RGBA{124, 58, 237, 255}
	case "Set":
		return color.RGBA{71, 85, 105, 255}
	default:
		return color.RGBA{15, 118, 110, 255}
	}
}

func shortAction(action string) string {
	switch action {
	case "Normal Summon":
		return "NS"
	case "Special Summon":
		return "SS"
	case "Flip Summon":
		return "Flip"
	case "Activate":
		return "Act"
	default:
		return action
	}
}

func comboPhaseName(ph uint16) string {
	switch ph {
	case PhaseDraw:
		return "DP"
	case PhaseStandby:
		return "SP"
	case PhaseMain1:
		return "MP1"
	case PhaseBattleSt, PhaseBattle, PhaseDamage, PhaseDamageCal, PhaseBattleEnd:
		return "BP"
	case PhaseMain2:
		return "MP2"
	case PhaseEnd:
		return "EP"
	default:
		return "MP1"
	}
}

func cgFillRect(dst *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	draw.Draw(dst, image.Rect(x0, y0, x1, y1), &image.Uniform{col}, image.Point{}, draw.Src)
}

func cgStrokeRect(dst *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	cgFillRect(dst, x0, y0, x1, y0+1, col)
	cgFillRect(dst, x0, y1-1, x1, y1, col)
	cgFillRect(dst, x0, y0, x0+1, y1, col)
	cgFillRect(dst, x1-1, y0, x1, y1, col)
}

func cgDrawText(dst *image.RGBA, x, y int, s string, col color.RGBA) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}

func drawCardArtThumb(dst *image.RGBA, x, y, w, h int, code uint32, artLookup func(uint32) string) {
	cgFillRect(dst, x, y, x+w, y+h, color.RGBA{30, 41, 59, 255})
	cgStrokeRect(dst, x, y, x+w, y+h, color.RGBA{71, 85, 105, 255})
	if artLookup == nil || code == 0 {
		cgDrawText(dst, x+6, y+h/2, fmt.Sprintf("#%d", code%10000), color.RGBA{148, 163, 184, 255})
		return
	}
	artPath := artLookup(code)
	if artPath == "" {
		return
	}
	f, err := os.Open(artPath)
	if err != nil {
		return
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return
	}
	draw.CatmullRom.Scale(dst, image.Rect(x+1, y+1, x+w-1, y+h-1), src, src.Bounds(), draw.Over, nil)
}

func truncateStr(s string, maxChars int) string {
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	if maxChars <= 1 {
		return string(r[:maxChars])
	}
	return string(r[:maxChars-1]) + "…"
}

func wrapText(s string, maxChars, maxLines int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if len([]rune(cur))+1+len([]rune(w)) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
			if len(lines) == maxLines-1 {
				break
			}
		}
	}
	if cur != "" && len(lines) < maxLines {
		lines = append(lines, truncateStr(cur, maxChars))
	}
	return lines
}
