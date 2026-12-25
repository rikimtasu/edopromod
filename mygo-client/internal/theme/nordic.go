package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// =============================================================================
// OBSIDIAN & IMPERIAL GOLD DESIGN SYSTEM
// 4-Tier Surface Elevation · Whisper-Quiet Hairlines · Cohesive Game Prestige
// Harmonizes UI chrome with Yu-Gi-Oh! card art, amber vortex backdrops & 3D arena
// =============================================================================

// Spacing scale (strict 4px base grid)
const (
	Sp1 float32 = 4
	Sp2 float32 = 8
	Sp3 float32 = 12
	Sp4 float32 = 16
	Sp5 float32 = 24
	Sp6 float32 = 32
)

// Type scale (crisp multi-weight hierarchy — calibrated to prevent control clipping)
const (
	TypeXS float32 = 12   // micro counters, tags, metadata
	TypeSM float32 = 13.5 // compact labels, secondary row text, toolbar actions
	TypeMD float32 = 15   // body copy, inputs, primary buttons, table rows
	TypeLG float32 = 19   // page/section headers, modal titles, card titles
	TypeXL float32 = 26   // hero headings, display LP counters, result banners
)

// 4-Tier Obsidian-Midnight Surface Ladder & Signature Imperial Gold Accent
var (
	ColorCanvas        = s.Hex("#0B0E16")             // Tier 0: deep midnight obsidian ground
	ColorTopBar        = s.Hex("#0E131D")             // Top navigation bar chrome
	ColorSurface       = s.Hex("#131926")             // Tier 1: primary panels, sidebars, cards
	ColorSurfaceRaised = s.Hex("#1A2233")             // Tier 2: controls, inputs, buttons, sub-cards
	ColorSurfaceHover  = s.Hex("#232E44")             // Tier 3: interactive hover & active state
	ColorBorder        = s.RGBA(255, 255, 255, 0.095) // Subtle structural hairline (no wireframe cages)
	ColorInk           = s.Hex("#EDF1FA")             // Soft high-legibility primary off-white
	ColorAccent        = s.Hex("#E6B95C")             // Imperial Millennium Gold primary CTA accent
	ColorAccentBright  = s.Hex("#F4CD7A")             // Highlight / hover gold
	ColorAccentDeep    = s.Hex("#C8983C")             // Pressed / deep bronze gold
	ColorSecondary     = s.Hex("#58ACF4")             // Astral Blue secondary info/online accent
)

// Refined dark-mode semantic palette (desaturated ~12% for zero optical vibration)
var (
	CatMauve    = s.Hex("#B088F2")
	CatBlue     = s.Hex("#5CA2F2")
	CatSapphire = s.Hex("#56B2E8")
	CatSky      = s.Hex("#54C5E8")
	CatTeal     = s.Hex("#4DC7B2")
	CatGreen    = s.Hex("#52C98A")
	CatYellow   = s.Hex("#F0C972")
	CatPeach    = s.Hex("#EE9D64")
	CatRed      = s.Hex("#EE6D7A")
	CatPink     = s.Hex("#E598C8")
	CatLavender = s.Hex("#93A8F8")
)

// Derived opacity, text contrast & elevation roles
var (
	InkSecondary  = s.Hex("#AAB5CD")           // Crisp secondary copy
	InkMuted      = s.Hex("#6E7B96")           // Truly muted labels & metadata so headings pop
	AccentSubtle  = s.RGBA(230, 185, 92, 0.14) // Soft warm golden tint
	AccentGlow    = s.RGBA(230, 185, 92, 0.07) // Ambient hero glow
	AccentBorder  = s.RGBA(230, 185, 92, 0.42) // Refined gold border highlight
	BlueSubtle    = s.RGBA(92, 162, 242, 0.14) // Soft astral blue tint
	BlueBorder    = s.RGBA(92, 162, 242, 0.38) // Astral blue border
	ScrimOverlay  = s.RGBA(5, 7, 12, 0.80)     // Deep cinematic modal backdrop scrim
	StatusEmerald = CatGreen                   // Online / ready / solved / victory
	StatusCrimson = CatRed                     // Offline / error / defeat
)

// Semantic aliases
var (
	BgCanvas     = ColorCanvas
	BgInput      = s.Hex("#0E131E")
	BgPanel      = ColorSurface
	BgSurface    = ColorSurface
	BgElevated   = ColorSurfaceRaised
	BgHover      = ColorSurfaceHover
	BgGlass      = s.RGBA(15, 20, 31, 0.88)
	BgGlassDeep  = s.RGBA(19, 25, 38, 0.94)
	CardPendulum = CatTeal

	BorderSubtle  = s.RGBA(255, 255, 255, 0.055) // Whisper-quiet row & inner dividers
	BorderDefault = ColorBorder
	BorderStrong  = s.RGBA(255, 255, 255, 0.18) // Focused controls & switches
	BorderGold    = AccentBorder

	AccentMint  = CatGreen
	AccentFrost = CatSky

	TextPrimary   = ColorInk
	TextSecondary = InkSecondary
	TextMuted     = InkMuted
	TextDim       = s.Hex("#56627A")

	MillenniumGold       = ColorAccent
	MillenniumGoldBright = ColorAccentBright
	MillenniumAmber      = CatPeach

	DuelCyan    = CatSky
	DuelCrimson = CatRed
	DuelViolet  = CatMauve
	DuelEmerald = CatGreen

	FrostTeal  = CatTeal
	FrostBlue  = CatBlue
	FrostDeep  = CatSapphire
	FrostSlate = BorderStrong

	Red    = CatRed
	Orange = CatPeach
	Yellow = CatYellow
	Green  = CatGreen
	Purple = CatMauve
)

// Reusable package-level Oklab gradients (allocated once so mygo compares by pointer identity).
var (
	TopBarGradient = ui.LinearGradient{
		From:  s.Hex("#141B2A"),
		To:    s.Hex("#0D121C"),
		Angle: 180,
		Oklab: true,
	}
	HeroCardGradient = ui.LinearGradient{
		From:  s.Hex("#1A2336"),
		To:    s.Hex("#121826"),
		Angle: 135,
		Oklab: true,
	}
	ElevatedCardGradient = ui.LinearGradient{
		From:  s.Hex("#171F30"),
		To:    s.Hex("#121724"),
		Angle: 180,
		Oklab: true,
	}
	ModalCardShadow = s.BoxShadow{Y: 14, Blur: 36, Spread: 2, Color: s.RGBA(0, 0, 0, 0.68)}
	SoftCardShadow  = s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.36)}
)

// NordicTheme returns the active mygo UI theme using the default English Inter font.
func NordicTheme() *ui.Theme {
	return NordicThemeForLanguage("en")
}

// NordicThemeForLanguage returns the active mygo UI theme with multi-weight typography
// and 4-tier dark gaming surface elevation.
func NordicThemeForLanguage(lang string) *ui.Theme {
	RegisterFonts()
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = ColorCanvas
	// Controls (Button, Select, TextInput) sit one luminance tier above ColorSurface panels!
	t.Surface = ColorSurfaceRaised
	t.SurfaceHover = ColorSurfaceHover
	t.SurfacePressed = s.Hex("#2C3852")
	t.Border = s.RGBA(255, 255, 255, 0.11)
	t.BorderStrong = s.RGBA(255, 255, 255, 0.22)
	t.Text = ColorInk
	t.TextMuted = InkMuted
	t.Accent = ColorAccent
	t.AccentHover = ColorAccentBright
	t.AccentPressed = ColorAccentDeep
	t.AccentText = s.Hex("#120E06")
	t.InactiveAccent = s.Hex("#5E6880")
	t.Danger = StatusCrimson
	t.Warning = CatPeach
	t.Success = StatusEmerald
	t.Selection = s.RGBA(230, 185, 92, 0.26)
	t.Focus = ColorAccentBright.Alpha(0.60)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.20)
	t.Radius = 7
	t.FontSize = 14
	t.Font = FontForLanguage(lang)
	t.Spacing = Sp1
	return t
}

// CardFrameColor maps Yu-Gi-Oh! card frame types to accurate, readable dark-UI accents.
func CardFrameColor(cardType uint32) s.Color {
	const (
		typeSpell   = 0x2
		typeTrap    = 0x4
		typeNormal  = 0x10
		typeEffect  = 0x20
		typeFusion  = 0x40
		typeRitual  = 0x80
		typeSynchro = 0x2000
		typeXyz     = 0x800000
		typeLink    = 0x4000000
	)
	switch {
	case cardType&typeSpell != 0:
		return CatTeal
	case cardType&typeTrap != 0:
		return CatPink
	case cardType&typeFusion != 0:
		return CatMauve
	case cardType&typeSynchro != 0:
		return s.Hex("#DCE4F5")
	case cardType&typeXyz != 0:
		return s.Hex("#8B97B3")
	case cardType&typeLink != 0:
		return CatBlue
	case cardType&typeRitual != 0:
		return CatSapphire
	case cardType&typeEffect != 0:
		return CatPeach
	case cardType&typeNormal != 0:
		return CatYellow
	default:
		return BorderStrong
	}
}

// PaintMillenniumEmblem paints a faceted, prestigious golden Millennium Puzzle pyramid mark.
func PaintMillenniumEmblem(p *ui.Painter, r ui.Rect) {
	cx := r.X + r.W*0.5
	topY := r.Y + r.H*0.14
	botY := r.Y + r.H*0.90
	halfW := r.W * 0.44

	// Left lit golden facet
	var leftFacet ui.Path
	leftFacet.MoveTo(cx-halfW, topY)
	leftFacet.LineTo(cx, topY)
	leftFacet.LineTo(cx, botY)
	leftFacet.Close()
	p.FillPath(&leftFacet, ColorAccentBright.Alpha(0.32))

	// Right shaded bronze-gold facet
	var rightFacet ui.Path
	rightFacet.MoveTo(cx, topY)
	rightFacet.LineTo(cx+halfW, topY)
	rightFacet.LineTo(cx, botY)
	rightFacet.Close()
	p.FillPath(&rightFacet, ColorAccentDeep.Alpha(0.24))

	// Outer pyramid bevel outline
	var outer ui.Path
	outer.MoveTo(cx-halfW, topY)
	outer.LineTo(cx+halfW, topY)
	outer.LineTo(cx, botY)
	outer.Close()
	p.StrokePath(&outer, 1.5, ColorAccentBright)

	// Center ridge highlight
	p.Line(cx, topY, cx, botY, 0.9, ColorAccent.Alpha(0.45))

	// Eye of Anubis diamond & glowing pupil
	eyeY := r.Y + r.H*0.40
	eyeW := r.W * 0.17
	eyeH := eyeW * 0.60
	var eye ui.Path
	eye.MoveTo(cx-eyeW, eyeY)
	eye.LineTo(cx, eyeY-eyeH)
	eye.LineTo(cx+eyeW, eyeY)
	eye.LineTo(cx, eyeY+eyeH)
	eye.Close()
	p.FillPath(&eye, ColorCanvas.Alpha(0.85))
	p.StrokePath(&eye, 1.15, ColorAccentBright)
	p.Fill(ui.Rect{X: cx - 1.5, Y: eyeY - 1.5, W: 3, H: 3}, ColorAccentBright, 1.5)
}

func makeIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	IconHome         = makeIcon(`<path d="M3 10.5L12 3l9 7.5"/><path d="M5 9.5V20h14V9.5"/><path d="M9 20v-6h6v6"/>`)
	IconGlobe        = makeIcon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`)
	IconSwords       = makeIcon(`<path d="M14.5 17.5L3 6V3h3l11.5 11.5"/><path d="M13 19l6-6"/><path d="M16 16l4 4"/><path d="M19 21l2-2"/><path d="M9.5 17.5L21 6V3h-3L6.5 14.5"/>`)
	IconCards        = makeIcon(`<rect x="5" y="4" width="12" height="16" rx="2"/><path d="M9 2h10a2 2 0 0 1 2 2v14"/>`)
	IconLayers       = IconCards
	IconSparkles     = makeIcon(`<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z"/><path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z"/>`)
	IconSettings     = makeIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)
	IconSearch       = makeIcon(`<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.35-4.35"/>`)
	IconRefresh      = makeIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>`)
	IconPlay         = makeIcon(`<polygon points="6 4 20 12 6 20 6 4"/>`)
	IconSave         = makeIcon(`<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>`)
	IconBot          = makeIcon(`<rect x="3" y="8" width="18" height="12" rx="3"/><path d="M12 8V4"/><circle cx="12" cy="3" r="1"/><circle cx="9" cy="14" r="1.3"/><circle cx="15" cy="14" r="1.3"/>`)
	IconVolume       = makeIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a9.5 9.5 0 0 1 0 14"/>`)
	IconMuted        = makeIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="23" y1="9" x2="17" y2="15"/><line x1="17" y1="9" x2="23" y2="15"/>`)
	IconMusic        = makeIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	IconExit         = makeIcon(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/>`)
	IconSliders      = makeIcon(`<line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/>`)
	IconChevronDown  = makeIcon(`<polyline points="6 9 12 15 18 9"/>`)
	IconHistory      = makeIcon(`<path d="M3 11a9 9 0 1 1 2 7M3 5v6h6M12 7v5l3 2"/>`)
	IconChevronRight = makeIcon(`<polyline points="9 6 15 12 9 18"/>`)
	IconChevronUp    = makeIcon(`<polyline points="18 15 12 9 6 15"/>`)
	IconTrophy       = makeIcon(`<path d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6"/><path d="M18 9h1.5a2.5 2.5 0 0 0 0-5H18"/><path d="M4 22h16"/><path d="M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22"/><path d="M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22"/><path d="M18 2H6v7a6 6 0 0 0 12 0V2Z"/>`)
	IconFolder       = makeIcon(`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`)
)
