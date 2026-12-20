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
	"sort"
	"time"
)

// CardViolation represents a banlist / copy-limit violation for one canonical card.
type CardViolation struct {
	CardID uint32
	Name   string
	Count  int
	Limit  int
}

// DeckValidation summarizes deck-size and banlist legality checks.
type DeckValidation struct {
	Legal          bool
	MainCount      int
	ExtraCount     int
	SideCount      int
	SizeIssues     []string
	CardViolations []CardViolation
}

// IssueCount returns the total number of size + banlist violations.
func (v *DeckValidation) IssueCount() int {
	if v == nil {
		return 0
	}
	return len(v.SizeIssues) + len(v.CardViolations)
}

// ValidateDeck checks Main (40-60), Extra (<=15), Side (<=15), zone placement,
// disallowed Token/Skill/unknown cards, and combined copy limits against bl.
func ValidateDeck(d *Deck, db *CardDB, bl *Banlist) *DeckValidation {
	res := &DeckValidation{Legal: false}
	if d == nil {
		res.SizeIssues = append(res.SizeIssues, "No deck loaded")
		return res
	}
	res.MainCount = len(d.Main)
	res.ExtraCount = len(d.Extra)
	res.SideCount = len(d.Side)

	if res.MainCount < 40 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Main %d/40", res.MainCount))
	} else if res.MainCount > 60 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Main %d/60", res.MainCount))
	}
	if res.ExtraCount > 15 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Extra %d/15", res.ExtraCount))
	}
	if res.SideCount > 15 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Side %d/15", res.SideCount))
	}

	const typeSkill uint32 = 0x8000000
	hasDB := db != nil && len(db.Cards) > 0

	type cardBucket struct {
		sampleID uint32
		name     string
		count    int
		limit    int
	}
	counts := make(map[uint32]*cardBucket, len(d.Main)+len(d.Extra)+len(d.Side))
	extraInMain := 0
	mainInExtra := 0

	tally := func(ids []uint32, zone string) {
		for _, id := range ids {
			canon := id
			name := fmt.Sprintf("#%d", id)
			lim := 3
			if hasDB {
				c := db.Cards[id]
				if c == nil {
					name = fmt.Sprintf("Unknown card #%d", id)
					lim = 0
				} else {
					canon = c.CanonicalID()
					if c.Name != "" {
						name = c.Name
					}
					if c.Type&TypeToken != 0 {
						name = name + " (Token)"
						lim = 0
					} else if c.Type&typeSkill != 0 {
						name = name + " (Skill)"
						lim = 0
					} else {
						if zone == "main" && c.IsExtra() {
							extraInMain++
						} else if zone == "extra" && !c.IsExtra() {
							mainInExtra++
						}
						if bl != nil {
							lim = bl.LimitOf(c)
						}
					}
				}
			}
			b, ok := counts[canon]
			if !ok {
				b = &cardBucket{sampleID: id, name: name, limit: lim}
				counts[canon] = b
			} else if lim < b.limit {
				b.limit = lim
			}
			b.count++
		}
	}
	tally(d.Main, "main")
	tally(d.Extra, "extra")
	tally(d.Side, "side")

	if extraInMain > 0 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("%d Extra Deck card(s) in Main Deck", extraInMain))
	}
	if mainInExtra > 0 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("%d Main Deck card(s) in Extra Deck", mainInExtra))
	}

	for _, b := range counts {
		if b.count > b.limit {
			res.CardViolations = append(res.CardViolations, CardViolation{
				CardID: b.sampleID,
				Name:   b.name,
				Count:  b.count,
				Limit:  b.limit,
			})
		}
	}

	sort.Slice(res.CardViolations, func(i, j int) bool {
		if res.CardViolations[i].Limit != res.CardViolations[j].Limit {
			return res.CardViolations[i].Limit < res.CardViolations[j].Limit
		}
		return res.CardViolations[i].Name < res.CardViolations[j].Name
	})

	res.Legal = len(res.SizeIssues) == 0 && len(res.CardViolations) == 0
	return res
}

// TrimBanlistViolations removes excess copies above the active banlist limit (trimming Side first,
// then Extra, then Main) and returns how many cards were removed.
func TrimBanlistViolations(d *Deck, db *CardDB, bl *Banlist) int {
	if d == nil {
		return 0
	}
	canonAndLimit := func(id uint32) (uint32, int) {
		canon := id
		lim := 3
		if db != nil {
			if c := db.Cards[id]; c != nil {
				canon = c.CanonicalID()
				if bl != nil {
					lim = bl.LimitOf(c)
				}
			}
		}
		return canon, lim
	}

	seen := make(map[uint32]int)
	removed := 0
	filterSlice := func(in []uint32) []uint32 {
		out := make([]uint32, 0, len(in))
		for _, id := range in {
			canon, lim := canonAndLimit(id)
			if seen[canon] < lim {
				seen[canon]++
				out = append(out, id)
			} else {
				removed++
			}
		}
		return out
	}

	// Preserve Main & Extra first, then Side
	d.Main = filterSlice(d.Main)
	d.Extra = filterSlice(d.Extra)
	d.Side = filterSlice(d.Side)
	return removed
}

// ExportDeckPNG renders a crisp visual PNG grid of Main / Extra / Side decks using cached card art.
// If outPath is empty, writes to <root>/deck/exports/<deckName>_<timestamp>.png and returns the path.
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

	const (
		cols     = 10
		cardW    = 104
		cardH    = 152
		gap      = 8
		padOuter = 24
		padSec   = 14
		secGap   = 18
		hdrH     = 10
	)

	gridW := cols*cardW + (cols-1)*gap
	secW := gridW + padSec*2
	canvasW := secW + padOuter*2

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
		ids    []uint32
		accent color.RGBA
	}
	sections := []sectionSpec{
		{d.Main, color.RGBA{0xE5, 0xBC, 0x61, 0xFF}},  // Millennium Gold
		{d.Extra, color.RGBA{0x5B, 0x9B, 0xD5, 0xFF}}, // Extra Deck Blue
		{d.Side, color.RGBA{0x3F, 0xA9, 0x82, 0xFF}},  // Side Deck Emerald
	}

	totalH := padOuter * 2
	nonEmpty := 0
	for _, sec := range sections {
		if h := secHeight(len(sec.ids)); h > 0 {
			if nonEmpty > 0 {
				totalH += secGap
			}
			totalH += h
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		totalH = 220
	}

	dst := image.NewRGBA(image.Rect(0, 0, canvasW, totalH))
	bgCanvas := color.RGBA{0x0B, 0x0E, 0x14, 0xFF}
	bgSurface := color.RGBA{0x15, 0x1A, 0x24, 0xFF}
	colBorder := color.RGBA{0x2A, 0x32, 0x42, 0xFF}
	fillRect(dst, dst.Bounds(), bgCanvas)

	// Top gold accent hairline
	fillRect(dst, image.Rect(0, 0, canvasW, 4), color.RGBA{0xE5, 0xBC, 0x61, 0xFF})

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
			out = makePlaceholderCard(cardW, cardH)
		}
		scaledCache[id] = out
		return out
	}

	curY := padOuter
	for _, sec := range sections {
		sh := secHeight(len(sec.ids))
		if sh == 0 {
			continue
		}
		secRect := image.Rect(padOuter, curY, padOuter+secW, curY+sh)
		fillRect(dst, secRect, bgSurface)
		strokeRect(dst, secRect, colBorder)
		// Section top accent bar
		fillRect(dst, image.Rect(secRect.Min.X, secRect.Min.Y, secRect.Max.X, secRect.Min.Y+3), sec.accent)

		startX := secRect.Min.X + padSec
		startY := secRect.Min.Y + padSec + hdrH

		for i, cid := range sec.ids {
			r := i / cols
			c := i % cols
			x := startX + c*(cardW+gap)
			y := startY + r*(cardH+gap)
			cardImg := loadScaled(cid)
			draw.Draw(dst, image.Rect(x, y, x+cardW, y+cardH), cardImg, image.Point{}, draw.Src)

			// Overlay banlist badge dot if Forbidden / Limited / Semi-Limited
			if db != nil && bl != nil {
				if card := db.Cards[cid]; card != nil {
					if lim := bl.LimitOf(card); lim < 3 {
						badgeCol := color.RGBA{0xE5, 0xBC, 0x61, 0xFF}
						if lim == 0 {
							badgeCol = color.RGBA{0xE0, 0x52, 0x52, 0xFF}
						} else if lim == 1 {
							badgeCol = color.RGBA{0xE0, 0x8A, 0x3C, 0xFF}
						}
						fillRect(dst, image.Rect(x+4, y+4, x+20, y+20), badgeCol)
						strokeRect(dst, image.Rect(x+4, y+4, x+20, y+20), bgCanvas)
					}
				}
			}
		}

		curY += sh + secGap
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

func makePlaceholderCard(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, img.Bounds(), color.RGBA{0x1C, 0x22, 0x30, 0xFF})
	strokeRect(img, img.Bounds(), color.RGBA{0xE5, 0xBC, 0x61, 0x99})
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
