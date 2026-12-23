package data

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type exportFontSet struct {
	title font.Face
	sec   font.Face
	body  font.Face
	badge font.Face
	small font.Face
	close func()
}

func loadExportFonts(root string) *exportFontSet {
	candidates := []string{
		filepath.Join(root, "fonts", "BIZUDPGothic-Regular.ttf"),
		filepath.Join(root, "fonts", "Inter-SemiBold.ttf"),
		filepath.Join(root, "fonts", "Inter-Regular.ttf"),
		filepath.Join(root, "..", "fonts", "BIZUDPGothic-Regular.ttf"),
		filepath.Join(root, "..", "fonts", "Inter-Regular.ttf"),
	}
	var ttfBytes []byte
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
			ttfBytes = b
			break
		}
	}
	if len(ttfBytes) > 0 {
		if parsed, err := opentype.Parse(ttfBytes); err == nil {
			mk := func(sz float64) font.Face {
				f, err := opentype.NewFace(parsed, &opentype.FaceOptions{
					Size:    sz,
					DPI:     96,
					Hinting: font.HintingFull,
				})
				if err != nil {
					return basicfont.Face7x13
				}
				return f
			}
			fs := &exportFontSet{
				title: mk(22),
				sec:   mk(13),
				body:  mk(11.5),
				badge: mk(11),
				small: mk(10),
			}
			fs.close = func() {
				for _, f := range []font.Face{fs.title, fs.sec, fs.body, fs.badge, fs.small} {
					if c, ok := f.(interface{ Close() error }); ok && f != basicfont.Face7x13 {
						_ = c.Close()
					}
				}
			}
			return fs
		}
	}
	return &exportFontSet{
		title: basicfont.Face7x13,
		sec:   basicfont.Face7x13,
		body:  basicfont.Face7x13,
		badge: basicfont.Face7x13,
		small: basicfont.Face7x13,
		close: func() {},
	}
}

func drawText(dst *image.RGBA, f font.Face, x, y int, col color.RGBA, text string) {
	if text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: f,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

func measureText(f font.Face, text string) int {
	return font.MeasureString(f, text).Ceil()
}

func truncateTextToWidth(f font.Face, text string, maxW int) string {
	if maxW <= 0 || measureText(f, text) <= maxW {
		return text
	}
	runes := []rune(text)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		cand := string(runes) + "…"
		if measureText(f, cand) <= maxW {
			return cand
		}
	}
	return "…"
}

func drawPill(dst *image.RGBA, f font.Face, x, y int, text string, bg, border, fg color.RGBA) int {
	tw := measureText(f, text)
	padX := 10
	h := 24
	w := tw + padX*2
	r := image.Rect(x, y, x+w, y+h)
	fillRect(dst, r, bg)
	strokeRect(dst, r, border)
	ascent := f.Metrics().Ascent.Ceil()
	descent := f.Metrics().Descent.Ceil()
	baseline := y + (h+ascent-descent)/2
	drawText(dst, f, x+padX, baseline, fg, text)
	return w
}

// ExportDeckPNG renders a shareable infographic PNG of the deck:
// top header banner (deck name, banlist, legality, M/S/T & Extra breakdown),
// Main/Extra/Side visual card grids with section headers and numeric banlist badges,
// and a right-side grouped card list with copy counts and names.
func ExportDeckPNG(d *Deck, db *CardDB, bl *Banlist, root string, preferOCG bool, outPath string) (string, error) {
	if d == nil {
		return "", fmt.Errorf("deck is nil")
	}
	if outPath == "" {
		name := SanitizeDeckName(d.Name)
		if name == "" {
			name = "deck"
		}
		outDir := filepath.Join(DeckDir(root), "exports")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return "", err
		}
		outPath = filepath.Join(outDir, fmt.Sprintf("%s_%s.png", name, time.Now().Format("20060102_150405")))
	} else {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return "", err
		}
	}

	fonts := loadExportFonts(root)
	defer fonts.close()

	const (
		cols       = 10
		cardW      = 104
		cardH      = 152
		gap        = 8
		padOuter   = 24
		padSec     = 14
		secGap     = 16
		hdrH       = 32
		bannerH    = 96
		sidebarW   = 340
		colGap     = 18
		listRowH   = 22
		listSecHdr = 26
	)

	gridW := cols*cardW + (cols-1)*gap
	secW := gridW + padSec*2
	canvasW := padOuter*2 + secW + colGap + sidebarW

	// Compute deck breakdown stats & grouped list.
	var mainMon, mainSpl, mainTrp int
	for _, id := range d.Main {
		if db != nil {
			if c := db.Cards[id]; c != nil {
				switch {
				case c.IsSpell():
					mainSpl++
				case c.IsTrap():
					mainTrp++
				default:
					mainMon++
				}
				continue
			}
		}
		mainMon++
	}
	var exFus, exSyn, exXyz, exLnk int
	for _, id := range d.Extra {
		if db != nil {
			if c := db.Cards[id]; c != nil {
				switch {
				case c.Type&TypeLink != 0:
					exLnk++
				case c.Type&TypeXyz != 0:
					exXyz++
				case c.Type&TypeSynchro != 0:
					exSyn++
				case c.Type&TypeFusion != 0:
					exFus++
				}
			}
		}
	}
	grouped := BuildOBSDecklist(d, db)
	val := ValidateDeck(d, db, bl)

	formatExtraSummary := func() string {
		var parts []string
		if exFus > 0 {
			parts = append(parts, fmt.Sprintf("Fus %d", exFus))
		}
		if exSyn > 0 {
			parts = append(parts, fmt.Sprintf("Syn %d", exSyn))
		}
		if exXyz > 0 {
			parts = append(parts, fmt.Sprintf("Xyz %d", exXyz))
		}
		if exLnk > 0 {
			parts = append(parts, fmt.Sprintf("Lnk %d", exLnk))
		}
		return strings.Join(parts, " · ")
	}

	rowsFor := func(n int) int {
		if n <= 0 {
			return 0
		}
		return (n + cols - 1) / cols
	}
	secHeight := func(n int) int {
		r := rowsFor(n)
		if r == 0 {
			return 0
		}
		return padSec*2 + hdrH + r*cardH + (r-1)*gap
	}

	type sectionSpec struct {
		title   string
		subMeta string
		ids     []uint32
		accent  color.RGBA
	}
	mainSub := fmt.Sprintf("%d Monster · %d Spell · %d Trap", mainMon, mainSpl, mainTrp)
	extraSub := formatExtraSummary()
	sections := []sectionSpec{
		{fmt.Sprintf("MAIN DECK (%d)", len(d.Main)), mainSub, d.Main, color.RGBA{0xE5, 0xBC, 0x61, 0xFF}},
		{fmt.Sprintf("EXTRA DECK (%d)", len(d.Extra)), extraSub, d.Extra, color.RGBA{0x7C, 0x9C, 0xF5, 0xFF}},
		{fmt.Sprintf("SIDE DECK (%d)", len(d.Side)), fmt.Sprintf("%d unique", len(grouped.Side)), d.Side, color.RGBA{0x3F, 0xA9, 0x82, 0xFF}},
	}

	gridColH := 0
	nonEmpty := 0
	for _, sec := range sections {
		if h := secHeight(len(sec.ids)); h > 0 {
			if nonEmpty > 0 {
				gridColH += secGap
			}
			gridColH += h
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		gridColH = 220
	}

	// Calculate sidebar height needed to fit all grouped Main / Extra / Side entries.
	sidebarContentH := padSec * 2
	addListSec := func(n int) {
		if n > 0 {
			sidebarContentH += listSecHdr + n*listRowH + 8
		}
	}
	if grouped != nil {
		addListSec(len(grouped.Main))
		addListSec(len(grouped.Extra))
		addListSec(len(grouped.Side))
	}
	bodyH := gridColH
	if sidebarContentH > bodyH {
		bodyH = sidebarContentH
	}
	totalH := padOuter + bannerH + secGap + bodyH + padOuter

	// Palette
	bgCanvas := color.RGBA{0x0B, 0x0E, 0x14, 0xFF}
	bgSurface := color.RGBA{0x14, 0x19, 0x24, 0xFF}
	bgRowAlt := color.RGBA{0x1A, 0x21, 0x30, 0xFF}
	colBorder := color.RGBA{0x2A, 0x33, 0x45, 0xFF}
	colInk := color.RGBA{0xEE, 0xF3, 0xFA, 0xFF}
	colMuted := color.RGBA{0x94, 0xA3, 0xB8, 0xFF}
	colGold := color.RGBA{0xE5, 0xBC, 0x61, 0xFF}
	colMon := color.RGBA{0xF5, 0x9E, 0x0B, 0xFF}
	colSpl := color.RGBA{0x10, 0xB9, 0x81, 0xFF}
	colTrp := color.RGBA{0xEC, 0x48, 0x99, 0xFF}
	colExt := color.RGBA{0xA8, 0x55, 0xF7, 0xFF}
	colRed := color.RGBA{0xE0, 0x52, 0x52, 0xFF}
	colOrange := color.RGBA{0xE0, 0x8A, 0x3C, 0xFF}

	dst := image.NewRGBA(image.Rect(0, 0, canvasW, totalH))
	fillRect(dst, dst.Bounds(), bgCanvas)
	fillRect(dst, image.Rect(0, 0, canvasW, 4), colGold)

	// --- Top Header Banner ---
	bannerRect := image.Rect(padOuter, padOuter, canvasW-padOuter, padOuter+bannerH)
	fillRect(dst, bannerRect, bgSurface)
	strokeRect(dst, bannerRect, colBorder)
	fillRect(dst, image.Rect(bannerRect.Min.X, bannerRect.Min.Y, bannerRect.Min.X+5, bannerRect.Max.Y), colGold)

	deckTitle := strings.TrimSpace(d.Name)
	if deckTitle == "" {
		deckTitle = "Untitled Deck"
	}
	deckTitle = truncateTextToWidth(fonts.title, deckTitle, bannerRect.Dx()-360)
	drawText(dst, fonts.title, bannerRect.Min.X+20, bannerRect.Min.Y+36, colInk, deckTitle)

	// Right side of banner: Legal status pill + date/watermark
	statusTxt := "LEGAL"
	statusBg := color.RGBA{0x12, 0x35, 0x29, 0xFF}
	statusBorder := colSpl
	statusFg := color.RGBA{0x6E, 0xE7, 0xB7, 0xFF}
	if !val.Legal {
		statusTxt = fmt.Sprintf("%d ISSUES", val.IssueCount())
		statusBg = color.RGBA{0x3B, 0x17, 0x1D, 0xFF}
		statusBorder = colRed
		statusFg = color.RGBA{0xFC, 0xA5, 0xA5, 0xFF}
	}
	statusW := measureText(fonts.sec, statusTxt) + 20
	drawPill(dst, fonts.sec, bannerRect.Max.X-statusW-16, bannerRect.Min.Y+14, statusTxt, statusBg, statusBorder, statusFg)

	stamp := fmt.Sprintf("%s · EDOProMod %s", time.Now().Format("2006-01-02"), ClientVersion)
	stampW := measureText(fonts.small, stamp)
	drawText(dst, fonts.small, bannerRect.Max.X-stampW-16, bannerRect.Min.Y+76, colMuted, stamp)

	// Subtitle + breakdown pills inside banner (row 2)
	blName := "No Banlist"
	if bl != nil && strings.TrimSpace(bl.Name) != "" {
		blName = bl.Name
	}
	px := bannerRect.Min.X + 20
	py := bannerRect.Min.Y + 56
	px += drawPill(dst, fonts.badge, px, py, blName, bgRowAlt, colBorder, colInk) + 8
	px += drawPill(dst, fonts.badge, px, py, fmt.Sprintf("M %d · E %d · S %d", len(d.Main), len(d.Extra), len(d.Side)), bgRowAlt, colGold, colGold) + 8
	px += drawPill(dst, fonts.badge, px, py, fmt.Sprintf("Monster %d", mainMon), color.RGBA{0x2C, 0x21, 0x10, 0xFF}, colMon, colMon) + 6
	px += drawPill(dst, fonts.badge, px, py, fmt.Sprintf("Spell %d", mainSpl), color.RGBA{0x0F, 0x2B, 0x23, 0xFF}, colSpl, colSpl) + 6
	px += drawPill(dst, fonts.badge, px, py, fmt.Sprintf("Trap %d", mainTrp), color.RGBA{0x30, 0x14, 0x24, 0xFF}, colTrp, colTrp) + 6
	if extraSub != "" {
		drawPill(dst, fonts.badge, px, py, extraSub, color.RGBA{0x21, 0x17, 0x33, 0xFF}, colExt, color.RGBA{0xD8, 0xB4, 0xFE, 0xFF})
	}

	// Cache decoded+scaled card art per passcode so 3-ofs only decode once.
	scaledCache := make(map[uint32]*image.RGBA, 64)
	loadScaled := func(id uint32) *image.RGBA {
		if im, ok := scaledCache[id]; ok {
			return im
		}
		src := decodeCardArtFromDisk(root, id, preferOCG)
		var out *image.RGBA
		if src != nil {
			out = scaleImageBilinear(src, cardW, cardH)
		} else {
			label := fmt.Sprintf("#%d", id)
			if db != nil {
				if c := db.Cards[id]; c != nil && c.Name != "" {
					label = c.Name
				}
			}
			out = makePlaceholderCard(cardW, cardH, label, fonts.small)
		}
		scaledCache[id] = out
		return out
	}

	// --- Left Column: Main / Extra / Side Visual Grids ---
	curY := bannerRect.Max.Y + secGap
	for _, sec := range sections {
		sh := secHeight(len(sec.ids))
		if sh == 0 {
			continue
		}
		secRect := image.Rect(padOuter, curY, padOuter+secW, curY+sh)
		fillRect(dst, secRect, bgSurface)
		strokeRect(dst, secRect, colBorder)
		fillRect(dst, image.Rect(secRect.Min.X, secRect.Min.Y, secRect.Max.X, secRect.Min.Y+3), sec.accent)

		// Section header label + breakdown
		drawText(dst, fonts.sec, secRect.Min.X+padSec, secRect.Min.Y+padSec+15, sec.accent, sec.title)
		if sec.subMeta != "" {
			sw := measureText(fonts.small, sec.subMeta)
			drawText(dst, fonts.small, secRect.Max.X-padSec-sw, secRect.Min.Y+padSec+15, colMuted, sec.subMeta)
		}

		startX := secRect.Min.X + padSec
		startY := secRect.Min.Y + padSec + hdrH

		for i, cid := range sec.ids {
			r := i / cols
			c := i % cols
			x := startX + c*(cardW+gap)
			y := startY + r*(cardH+gap)
			cardImg := loadScaled(cid)
			draw.Draw(dst, image.Rect(x, y, x+cardW, y+cardH), cardImg, image.Point{}, draw.Src)

			// Numeric banlist badge (0 / 1 / 2)
			if db != nil && bl != nil {
				if card := db.Cards[cid]; card != nil {
					if lim := bl.LimitOf(card); lim < 3 {
						badgeCol := colGold
						if lim == 0 {
							badgeCol = colRed
						} else if lim == 1 {
							badgeCol = colOrange
						}
						bRect := image.Rect(x+4, y+4, x+24, y+24)
						fillRect(dst, bRect, badgeCol)
						strokeRect(dst, bRect, bgCanvas)
						limTxt := fmt.Sprintf("%d", lim)
						lw := measureText(fonts.badge, limTxt)
						drawText(dst, fonts.badge, bRect.Min.X+(20-lw)/2, bRect.Min.Y+15, bgCanvas, limTxt)
					}
				}
			}
		}

		curY += sh + secGap
	}

	// --- Right Column: Grouped Text Decklist Sidebar ---
	sideRect := image.Rect(padOuter+secW+colGap, bannerRect.Max.Y+secGap, canvasW-padOuter, bannerRect.Max.Y+secGap+bodyH)
	fillRect(dst, sideRect, bgSurface)
	strokeRect(dst, sideRect, colBorder)
	fillRect(dst, image.Rect(sideRect.Min.X, sideRect.Min.Y, sideRect.Max.X, sideRect.Min.Y+3), colGold)

	ly := sideRect.Min.Y + padSec
	renderListSection := func(title string, accent color.RGBA, items []OBSDeckCard) {
		if len(items) == 0 {
			return
		}
		drawText(dst, fonts.sec, sideRect.Min.X+padSec, ly+14, accent, title)
		ly += listSecHdr
		for idx, it := range items {
			rowR := image.Rect(sideRect.Min.X+padSec, ly, sideRect.Max.X-padSec, ly+listRowH-2)
			if idx%2 == 0 {
				fillRect(dst, rowR, bgRowAlt)
			}
			catCol := colMon
			switch it.Category {
			case "spell":
				catCol = colSpl
			case "trap":
				catCol = colTrp
			case "extra":
				catCol = colExt
			}
			fillRect(dst, image.Rect(rowR.Min.X, rowR.Min.Y, rowR.Min.X+3, rowR.Max.Y), catCol)
			cntTxt := fmt.Sprintf("%dx", it.Count)
			drawText(dst, fonts.badge, rowR.Min.X+9, rowR.Min.Y+14, colGold, cntTxt)
			nameX := rowR.Min.X + 34
			maxNameW := rowR.Max.X - nameX - 6
			nameTxt := truncateTextToWidth(fonts.body, it.Name, maxNameW)
			drawText(dst, fonts.body, nameX, rowR.Min.Y+14, colInk, nameTxt)
			ly += listRowH
		}
		ly += 8
	}

	if grouped != nil {
		renderListSection(fmt.Sprintf("MAIN DECK (%d)", grouped.MainCount), colGold, grouped.Main)
		renderListSection(fmt.Sprintf("EXTRA DECK (%d)", grouped.ExtraCount), colExt, grouped.Extra)
		renderListSection(fmt.Sprintf("SIDE DECK (%d)", grouped.SideCount), colSpl, grouped.Side)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := png.Encode(f, dst); err != nil {
		return "", err
	}
	return outPath, nil
}

func decodeCardArtFromDisk(root string, id uint32, preferOCG bool) image.Image {
	if root == "" || id == 0 {
		return nil
	}
	ocgJpg := filepath.Join(root, "pics", "ocg", fmt.Sprintf("%d.jpg", id))
	ocgPng := filepath.Join(root, "pics", "ocg", fmt.Sprintf("%d.png", id))
	stdJpg := filepath.Join(root, "pics", fmt.Sprintf("%d.jpg", id))
	stdPng := filepath.Join(root, "pics", fmt.Sprintf("%d.png", id))
	paths := []string{stdJpg, stdPng, ocgJpg, ocgPng}
	if preferOCG {
		paths = []string{ocgJpg, ocgPng, stdJpg, stdPng}
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err == nil && img != nil {
			return img
		}
	}
	return nil
}

func scaleImageBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	if sw <= 0 || sh <= 0 {
		return dst
	}
	for y := 0; y < dstH; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(dstH) - 0.5
		y0 := int(fy)
		if y0 < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := 0; x < dstW; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(dstW) - 0.5
			x0 := int(fx)
			if x0 < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			r00, g00, b00, a00 := src.At(sb.Min.X+x0, sb.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(sb.Min.X+x1, sb.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(sb.Min.X+x0, sb.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(sb.Min.X+x1, sb.Min.Y+y1).RGBA()

			blend := func(c00, c10, c01, c11 uint32) uint8 {
				top := float64(c00)*(1-wx) + float64(c10)*wx
				bot := float64(c01)*(1-wx) + float64(c11)*wx
				v := (top*(1-wy) + bot*wy) / 257.0
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v + 0.5)
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: blend(r00, r10, r01, r11),
				G: blend(g00, g10, g01, g11),
				B: blend(b00, b10, b01, b11),
				A: blend(a00, a10, a01, a11),
			})
		}
	}
	return dst
}

func makePlaceholderCard(w, h int, label string, f font.Face) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, img.Bounds(), color.RGBA{0x1C, 0x22, 0x30, 0xFF})
	strokeRect(img, img.Bounds(), color.RGBA{0xE5, 0xBC, 0x61, 0x99})
	if label != "" && f != nil {
		txt := truncateTextToWidth(f, label, w-12)
		tw := measureText(f, txt)
		drawText(img, f, (w-tw)/2, h/2+4, color.RGBA{0xCB, 0xD5, 0xE1, 0xFF}, txt)
	}
	return img
}

func fillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r.Intersect(dst.Bounds()), &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func strokeRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	fillRect(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fillRect(dst, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fillRect(dst, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fillRect(dst, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}
