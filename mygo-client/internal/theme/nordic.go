package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// =============================================================================
// STRICT DESIGN SYSTEM: 6 Spacing Tokens · 5 Type Tokens · 5 Color Tokens
// Zero gradients anywhere. All surfaces are flat with 1px structural hairlines.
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

// Type scale (5 crisp hierarchy steps — enlarged for effortless desktop readability)
const (
	TypeXS float32 = 12.5 // micro counters, tags, metadata
	TypeSM float32 = 14   // compact labels, secondary row text
	TypeMD float32 = 16   // body, inputs, buttons, table rows
	TypeLG float32 = 20   // page/section headers, modal titles, card titles
	TypeXL float32 = 28   // display LP counters, turn/result banners
)

// Catppuccin Mocha Color System (soothing pastels on low-glare deep slate)
// Ref: https://github.com/catppuccin/catppuccin
var (
	ColorCanvas  = s.Hex("#181825") // Mantle — cozy low-glare ground canvas
	ColorSurface = s.Hex("#1E1E2E") // Base — panels, rows, inputs, cards
	ColorBorder  = s.Hex("#45475A") // Surface1 — crisp structural hairlines
	ColorInk     = s.Hex("#CDD6F4") // Text — soft high-legibility foreground
	ColorAccent  = s.Hex("#CBA6F7") // Mauve — primary signature accent
)

// Extended Catppuccin Mocha pastel accents (easy on the eyes, colorful & distinct)
var (
	CatMauve    = s.Hex("#CBA6F7")
	CatBlue     = s.Hex("#89B4FA")
	CatSapphire = s.Hex("#74C7EC")
	CatSky      = s.Hex("#89DCEB")
	CatTeal     = s.Hex("#94E2D5")
	CatGreen    = s.Hex("#A6E3A1")
	CatYellow   = s.Hex("#F9E2AF")
	CatPeach    = s.Hex("#FAB387")
	CatRed      = s.Hex("#F38BA8")
	CatPink     = s.Hex("#F5C2E7")
	CatLavender = s.Hex("#B4BEFE")
)

// Derived opacity & elevation roles from Catppuccin Mocha
var (
	InkSecondary       = s.Hex("#BAC2DE") // Subtext1 — crisp secondary copy
	InkMuted           = s.Hex("#9399B2") // Overlay2 — readable muted labels
	AccentSubtle       = ColorAccent.Alpha(0.16)
	AccentBorder       = ColorAccent.Alpha(0.55)
	ScrimOverlay       = s.Hex("#11111B").Alpha(0.82) // Crust scrim
	ColorSurfaceHover  = s.Hex("#313244")             // Surface0 — hover elevation
	ColorSurfaceRaised = s.Hex("#262637")             // subtle raised card/pill surface
	StatusEmerald      = CatGreen                     // online / ready / solved / victory
	StatusCrimson      = CatRed                       // offline / error / defeat
)

// Semantic aliases mapped across Catppuccin Mocha pastels
var (
	BgCanvas     = ColorCanvas
	BgInput      = ColorCanvas
	BgPanel      = ColorSurface
	BgSurface    = ColorSurface
	BgElevated   = ColorSurfaceRaised
	BgHover      = ColorSurfaceHover
	BgGlass      = ColorCanvas
	BgGlassDeep  = ColorSurface
	CardPendulum = CatTeal

	BorderSubtle  = s.Hex("#313244") // Surface0
	BorderDefault = ColorBorder
	BorderStrong  = s.Hex("#585B70") // Surface2
	BorderGold    = CatYellow.Alpha(0.55)

	AccentMint  = CatGreen
	AccentFrost = CatSky

	TextPrimary   = ColorInk
	TextSecondary = InkSecondary
	TextMuted     = InkMuted
	TextDim       = InkMuted

	MillenniumGold       = CatYellow
	MillenniumGoldBright = CatYellow
	MillenniumAmber      = CatPeach

	DuelCyan    = CatSky
	DuelCrimson = CatRed
	DuelViolet  = CatMauve
	DuelEmerald = CatGreen

	FrostTeal  = CatTeal
	FrostBlue  = CatBlue
	FrostDeep  = CatSapphire
	FrostSlate = ColorBorder

	Red    = CatRed
	Orange = CatPeach
	Yellow = CatYellow
	Green  = CatGreen
	Purple = CatMauve
)

// NordicTheme returns the active mygo UI theme using the default English Medium font (Inter).
func NordicTheme() *ui.Theme {
	return NordicThemeForLanguage("en")
}

// NordicThemeForLanguage returns the active mygo UI theme with the Medium-weight font
// matching the language (HarmonyOS Sans SC for Chinese, Noto Sans JP for Japanese, Inter for English).
func NordicThemeForLanguage(lang string) *ui.Theme {
	RegisterFonts()
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = ColorCanvas
	t.Surface = ColorSurface
	t.SurfaceHover = ColorSurfaceHover
	t.SurfacePressed = ColorBorder
	t.Border = ColorBorder
	t.Text = ColorInk
	t.TextMuted = InkMuted
	t.Accent = ColorAccent
	t.AccentHover = CatLavender
	t.AccentPressed = s.Hex("#B48CE8")
	t.AccentText = s.Hex("#11111B")
	t.InactiveAccent = ColorBorder
	t.Danger = StatusCrimson
	t.Warning = CatPeach
	t.Success = StatusEmerald
	t.Selection = AccentSubtle
	t.Focus = CatLavender.Alpha(0.65)
	t.Scrollbar = s.Hex("#585B70")
	t.Radius = 6
	t.FontSize = TypeMD
	t.Font = FontForLanguage(lang)
	t.Spacing = Sp1
	return t
}

// CardFrameColor maps card categories to Catppuccin Mocha accents.
func CardFrameColor(cardType uint32) s.Color {
	const (
		typeFusion  = 0x40
		typeRitual  = 0x80
		typeSynchro = 0x2000
		typeXyz     = 0x800000
		typeLink    = 0x4000000
	)
	switch {
	case cardType&typeFusion != 0:
		return CatMauve
	case cardType&typeSynchro != 0:
		return ColorInk
	case cardType&typeXyz != 0:
		return CatLavender
	case cardType&typeLink != 0:
		return CatBlue
	case cardType&typeRitual != 0:
		return CatSapphire
	default:
		return ColorBorder
	}
}

// PaintMillenniumEmblem paints the flat geometric Millennium Pyramid mark (zero gradients).
func PaintMillenniumEmblem(p *ui.Painter, r ui.Rect) {
	cx := r.X + r.W*0.5
	topY := r.Y + r.H*0.12
	botY := r.Y + r.H*0.88
	halfW := r.W * 0.42

	p.Line(cx-halfW, topY, cx+halfW, topY, 1.5, ColorAccent)
	p.Line(cx-halfW, topY, cx, botY, 1.5, ColorAccent)
	p.Line(cx+halfW, topY, cx, botY, 1.5, ColorAccent)

	eyeY := r.Y + r.H*0.42
	eyeW := r.W * 0.16
	p.Line(cx-eyeW, eyeY, cx, eyeY-eyeW*0.55, 1.2, ColorAccent)
	p.Line(cx, eyeY-eyeW*0.55, cx+eyeW, eyeY, 1.2, ColorAccent)
	p.Line(cx-eyeW, eyeY, cx, eyeY+eyeW*0.55, 1.2, ColorAccent)
	p.Line(cx, eyeY+eyeW*0.55, cx+eyeW, eyeY, 1.2, ColorAccent)
	p.Fill(ui.Rect{X: cx - 1.5, Y: eyeY - 1.5, W: 3, H: 3}, ColorAccent, 1.5)
}

func makeIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	IconHome     = makeIcon(`<path d="M3 10.5L12 3l9 7.5"/><path d="M5 9.5V20h14V9.5"/><path d="M9 20v-6h6v6"/>`)
	IconGlobe    = makeIcon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`)
	IconSwords   = makeIcon(`<path d="M14.5 17.5L3 6V3h3l11.5 11.5"/><path d="M13 19l6-6"/><path d="M16 16l4 4"/><path d="M19 21l2-2"/><path d="M9.5 17.5L21 6V3h-3L6.5 14.5"/>`)
	IconCards    = makeIcon(`<rect x="5" y="4" width="12" height="16" rx="2"/><path d="M9 2h10a2 2 0 0 1 2 2v14"/>`)
	IconLayers   = IconCards
	IconSparkles = makeIcon(`<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z"/><path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z"/>`)
	IconSettings = makeIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)
	IconSearch   = makeIcon(`<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.35-4.35"/>`)
	IconRefresh  = makeIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>`)
	IconPlay     = makeIcon(`<polygon points="6 4 20 12 6 20 6 4"/>`)
	IconSave     = makeIcon(`<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>`)
	IconBot      = makeIcon(`<rect x="3" y="8" width="18" height="12" rx="3"/><path d="M12 8V4"/><circle cx="12" cy="3" r="1"/><circle cx="9" cy="14" r="1.3"/><circle cx="15" cy="14" r="1.3"/>`)
	IconVolume   = makeIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a9.5 9.5 0 0 1 0 14"/>`)
	IconMuted    = makeIcon(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="23" y1="9" x2="17" y2="15"/><line x1="17" y1="9" x2="23" y2="15"/>`)
	IconMusic    = makeIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	IconExit     = makeIcon(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/>`)
)
