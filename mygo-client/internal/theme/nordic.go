package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Obsidian & Millennium Gold — Yu-Gi-Oh! Duelist Palette
var (
	BgCanvas      = s.Hex("#090C14")
	BgSidebar     = s.Hex("#0E1320")
	BgSurface     = s.Hex("#141B2B")
	BgSurfaceAlt  = s.Hex("#1A2338")
	BgElevated    = s.Hex("#1F2A42")
	BgInput       = s.Hex("#0B101B")
	BgHover       = s.Hex("#25324E")
	BgActive      = s.RGBA(229, 188, 97, 0.16)
	BgGlass       = s.RGBA(14, 19, 32, 0.84)
	BgGlassDeep   = s.RGBA(10, 14, 24, 0.90)
	BorderSubtle  = s.Hex("#252F45")
	BorderDefault = s.Hex("#32405D")
	BorderStrong  = s.Hex("#47587A")
	BorderGold    = s.RGBA(229, 188, 97, 0.45)
	BorderGoldHi  = s.Hex("#E5BC61")

	TextPrimary   = s.Hex("#F4F1EA")
	TextSecondary = s.Hex("#CDD4E4")
	TextMuted     = s.Hex("#8B97B0")
	TextDim       = s.Hex("#63708B")

	// Signature Millennium Gold & Duelist Energy
	MillenniumGold       = s.Hex("#E5BC61")
	MillenniumGoldBright = s.Hex("#F7DB8E")
	MillenniumGoldDim    = s.Hex("#A17E34")
	MillenniumAmber      = s.Hex("#D98C3E")
	DuelCyan             = s.Hex("#58C7EA")
	DuelBlue             = s.Hex("#4B8EE8")
	DuelCrimson          = s.Hex("#E25464")
	DuelViolet           = s.Hex("#A472F0")
	DuelEmerald          = s.Hex("#4EC99B")

	// Backwards-compatible Semantic Aliases
	FrostCyan    = DuelCyan
	FrostBlue    = DuelBlue
	FrostDeep    = s.Hex("#3D6AB0")
	AuroraMint   = DuelEmerald
	AuroraGold   = MillenniumGold
	AuroraOrange = MillenniumAmber
	AuroraRed    = DuelCrimson
	AuroraPurple = DuelViolet

	AccentFrost  = DuelCyan
	AccentBlue   = DuelBlue
	AccentMint   = DuelEmerald
	Green        = DuelEmerald
	Yellow       = MillenniumGold
	Orange       = MillenniumAmber
	Red          = DuelCrimson
	Purple       = DuelViolet
	CardPendulum = FramePendulum

	// Authentic Yu-Gi-Oh! Card Frame Semantic Colors
	FrameNormal   = s.Hex("#E8C87A")
	FrameEffect   = s.Hex("#E59246")
	FrameRitual   = s.Hex("#64B0F5")
	FrameFusion   = s.Hex("#AD70DE")
	FrameSynchro  = s.Hex("#E8EFFA")
	FrameXyz      = s.Hex("#D9B555")
	FrameLink     = s.Hex("#4695F5")
	FramePendulum = s.Hex("#36D1BC")
	FrameSpell    = s.Hex("#2CC4A2")
	FrameTrap     = s.Hex("#DB5E9C")
)

// NordicTheme builds the Obsidian & Millennium Gold GPU theme for MyGo.
func NordicTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = BgCanvas
	t.Surface = BgSurface
	t.SurfaceHover = BgHover
	t.SurfacePressed = s.Hex("#2C3B5C")
	t.Border = BorderSubtle
	t.Text = TextPrimary
	t.TextMuted = TextMuted
	t.Accent = MillenniumGold
	t.AccentHover = MillenniumGoldBright
	t.AccentPressed = MillenniumGoldDim
	t.AccentText = s.Hex("#0B0E17")
	t.InactiveAccent = s.Hex("#4A5670")
	t.Danger = DuelCrimson
	t.Warning = MillenniumAmber
	t.Success = DuelEmerald
	t.Selection = s.RGBA(229, 188, 97, 0.30)
	t.Focus = s.RGBA(229, 188, 97, 0.60)
	t.Scrollbar = s.RGBA(229, 188, 97, 0.28)
	t.Radius = 7
	t.FontSize = 13
	t.Spacing = 4
	return t
}

// PaintMillenniumEmblem paints an iconic inverted golden Millennium Pyramid geometric mark.
func PaintMillenniumEmblem(p *ui.Painter, r ui.Rect) {
	cx := r.X + r.W*0.5
	topY := r.Y + r.H*0.14
	botY := r.Y + r.H*0.88
	leftX := r.X + r.W*0.10
	rightX := r.X + r.W*0.90

	// Subtle warm golden aura behind the emblem
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.45},
		Radius: 0.6,
		Stops: []ui.GradientStop{
			{At: 0, Color: s.RGBA(247, 219, 142, 0.28)},
			{At: 1, Color: s.RGBA(229, 188, 97, 0.0)},
		},
	}, r.W*0.5)

	// Outer inverted pyramid
	p.StrokePolyline([][2]float32{
		{leftX, topY},
		{rightX, topY},
		{cx, botY},
		{leftX, topY},
	}, 1.8, MillenniumGoldBright)

	// Inner Millennium Eye diamond motif
	eyeY := r.Y + r.H*0.40
	eyeHalfW := r.W * 0.19
	eyeHalfH := r.H * 0.10
	p.StrokePolyline([][2]float32{
		{cx - eyeHalfW, eyeY},
		{cx, eyeY - eyeHalfH},
		{cx + eyeHalfW, eyeY},
		{cx, eyeY + eyeHalfH},
		{cx - eyeHalfW, eyeY},
	}, 1.3, MillenniumGold)
	p.Fill(ui.Rect{X: cx - 1.8, Y: eyeY - 1.8, W: 3.6, H: 3.6}, MillenniumGoldBright, 1.8)
	p.Line(cx, eyeY+eyeHalfH, cx, botY-r.H*0.14, 1.2, MillenniumGold)
}

// CardFrameColor returns the accent color matching a Yu-Gi-Oh! card's type flags.
func CardFrameColor(cardType uint32) s.Color {
	const (
		typeSpell    = 0x2
		typeTrap     = 0x4
		typeEffect   = 0x20
		typeFusion   = 0x40
		typeRitual   = 0x80
		typeSynchro  = 0x2000
		typeXyz      = 0x800000
		typePendulum = 0x1000000
		typeLink     = 0x4000000
	)
	switch {
	case cardType&typeFusion != 0:
		return FrameFusion
	case cardType&typeSynchro != 0:
		return FrameSynchro
	case cardType&typeXyz != 0:
		return FrameXyz
	case cardType&typeLink != 0:
		return FrameLink
	case cardType&typeRitual != 0:
		return FrameRitual
	case cardType&typeSpell != 0:
		return FrameSpell
	case cardType&typeTrap != 0:
		return FrameTrap
	case cardType&typePendulum != 0:
		return FramePendulum
	case cardType&typeEffect != 0:
		return FrameEffect
	default:
		return FrameNormal
	}
}

func makeIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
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
)
