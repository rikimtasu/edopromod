package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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

// 4-Tier Neos-Inspired Cosmic-Navy Surface Ladder & Dual Signal-Cyan / Imperial-Gold Accents
var (
	ColorCanvas        = s.Hex("#080F1C") // Tier 0: deep neos-ts cosmic navy ground (--void)
	ColorTopBar        = s.Hex("#0B1629") // Top frosted navigation chrome
	ColorSurface       = s.Hex("#11233D")
	ColorSurfaceRaised = s.Hex("#1B3656")
	ColorSurfaceHover  = s.Hex("#285173")
	ColorBorder        = s.RGBA(165, 220, 255, 0.16) // Neos ice-cyan glass hairline (--rim subtle)
	ColorInk           = s.Hex("#EDF6FF")            // Crisp ice-white primary text (--ink-light)
	ColorAccent        = s.Hex("#FFDA82")
	ColorAccentBright  = s.Hex("#FFE6A6")
	ColorAccentDeep    = s.Hex("#D4A147") // Pressed deep Neos Gold
	ColorSecondary     = s.Hex("#73E1FF") // Neos Signal Cyan interactive/online accent (--signal)
)

// Refined dark-mode semantic palette harmonized with cosmic navy glass
var (
	CatMauve    = s.Hex("#C6A5F5")
	CatBlue     = s.Hex("#63B3FF")
	CatSapphire = s.Hex("#58C4F6")
	CatSky      = s.Hex("#73E1FF") // neos-ts --signal
	CatTeal     = s.Hex("#4ED4BE")
	CatGreen    = s.Hex("#54D292")
	CatYellow   = s.Hex("#FFDA82") // neos-ts --gold
	CatPeach    = s.Hex("#FFAB99") // neos-ts --warning
	CatRed      = s.Hex("#ED7186") // neos-ts opponent rose
	CatPink     = s.Hex("#EE9AC8")
	CatLavender = s.Hex("#A5B6FF")
)

// Derived opacity, text contrast & neos-ts frosted-glass elevation roles
var (
	InkSecondary  = s.Hex("#B8D0EC") // Crisp cool-blue secondary copy (--muted)
	InkMuted      = s.Hex("#98B5D2")
	AccentSubtle  = s.RGBA(255, 218, 130, 0.15) // Soft warm Neos Gold tint
	AccentGlow    = s.RGBA(255, 218, 130, 0.08) // Ambient hero glow
	AccentBorder  = s.RGBA(255, 218, 130, 0.45) // Refined gold border highlight
	BlueSubtle    = s.RGBA(115, 225, 255, 0.14) // Soft Neos signal-cyan tint
	BlueBorder    = s.RGBA(115, 225, 255, 0.42) // Luminous cyan rim highlight
	ScrimOverlay  = s.RGBA(5, 10, 22, 0.80)     // Deep cosmic modal backdrop scrim
	StatusEmerald = CatGreen                    // Online / ready / solved / victory
	StatusCrimson = CatRed                      // Offline / error / defeat

	// Dedicated neos-ts frosted-glass tokens
	NeosGlass      = s.RGBA(9, 22, 47, 0.84)
	WorkspaceGlass = s.RGBA(13, 30, 54, 0.92)
	NeosFieldGlass = s.RGBA(10, 23, 44, 0.86)    // --field-glass
	NeosRim        = s.RGBA(165, 220, 255, 0.28) // --rim
	NeosRimTop     = s.RGBA(219, 248, 255, 0.46) // top glass reflection edge (#dbf8ff80)
	NeosBtnTint    = s.RGBA(169, 229, 255, 0.10) // icon-button glass pill tint (#a9e5ff12)
	NeosSignal     = CatSky                      // #73E1FF
	NeosGold       = CatYellow                   // #FFDA82
	NeosRose       = CatRed                      // #ED7186
)

// Semantic aliases
var (
	BgCanvas     = ColorCanvas
	BgInput      = s.Hex("#0B1729")
	BgPanel      = ColorSurface
	BgSurface    = ColorSurface
	BgElevated   = ColorSurfaceRaised
	BgHover      = ColorSurfaceHover
	BgGlass      = NeosGlass
	BgGlassDeep  = NeosFieldGlass
	CardPendulum = CatTeal

	BorderSubtle  = s.RGBA(165, 220, 255, 0.09) // Whisper-quiet ice-cyan inner dividers
	BorderDefault = ColorBorder
	BorderStrong  = s.RGBA(165, 220, 255, 0.30) // Focused controls & switches
	BorderGold    = AccentBorder

	AccentMint  = CatGreen
	AccentFrost = CatSky

	TextPrimary   = ColorInk
	TextSecondary = InkSecondary
	TextMuted     = InkMuted
	TextDim       = s.Hex("#5B7494")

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
		From:  s.Hex("#11243E"),
		To:    s.Hex("#0A1629"),
		Angle: 180,
		Oklab: true,
	}
	HeroCardGradient = ui.LinearGradient{
		From:  s.Hex("#162E4D"),
		To:    s.Hex("#0C1A30"),
		Angle: 128,
		Oklab: true,
	}
	ElevatedCardGradient = ui.LinearGradient{
		From:  s.Hex("#152A44"),
		To:    s.Hex("#0E1D33"),
		Angle: 180,
		Oklab: true,
	}
	ModalCardShadow = s.BoxShadow{Y: 16, Blur: 38, Spread: 2, Color: s.RGBA(2, 6, 18, 0.74)}
	SoftCardShadow  = s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(2, 8, 22, 0.44)}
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
	t.SurfacePressed = s.Hex("#1A3550")
	t.Border = s.RGBA(165, 220, 255, 0.22)
	t.BorderStrong = s.RGBA(165, 220, 255, 0.40)
	t.Text = ColorInk
	t.TextMuted = InkMuted
	t.Accent = ColorAccent
	t.AccentHover = ColorAccentBright
	t.AccentPressed = ColorAccentDeep
	t.AccentText = s.Hex("#0B111A")
	t.InactiveAccent = s.Hex("#6C88A8")
	t.Danger = StatusCrimson
	t.Warning = CatPeach
	t.Success = StatusEmerald
	t.Selection = s.RGBA(115, 225, 255, 0.24)
	t.Focus = NeosSignal.Alpha(0.75)
	t.Scrollbar = s.RGBA(157, 212, 237, 0.36)
	t.Radius = 8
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

var IconLaunch = makeIcon(`<path d="M5 19 19 5M5 5h14v14"/>`)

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
