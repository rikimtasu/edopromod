package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Nordic Midnight Color Palette
var (
	BgCanvas       = s.Hex("#0F131A")
	BgSidebar      = s.Hex("#131822")
	BgSurface      = s.Hex("#181E2A")
	BgSurfaceAlt   = s.Hex("#1D2534")
	BgElevated     = s.Hex("#1F2736")
	BgInput        = s.Hex("#121720")
	BgHover        = s.Hex("#263044")
	BgActive       = s.RGBA(136, 192, 208, 0.16)
	BorderSubtle   = s.Hex("#263042")
	BorderDefault  = s.Hex("#313E56")
	BorderStrong   = s.Hex("#394761")
	TextPrimary    = s.Hex("#F2F5FA")
	TextSecondary  = s.Hex("#C7D1E2")
	TextMuted      = s.Hex("#8896AE")
	TextDim        = s.Hex("#63728C")
	FrostCyan      = s.Hex("#88C0D0")
	FrostBlue      = s.Hex("#81A1C1")
	FrostDeep      = s.Hex("#5E81AC")
	AuroraMint     = s.Hex("#A3BE8C")
	AuroraGold     = s.Hex("#EBCB8B")
	AuroraOrange   = s.Hex("#D08770")
	AuroraRed      = s.Hex("#BF616A")
	AuroraPurple   = s.Hex("#B48EAD")

	// Semantic Aliases
	AccentFrost  = FrostCyan
	AccentBlue   = FrostBlue
	AccentMint   = AuroraMint
	Green        = AuroraMint
	Yellow       = AuroraGold
	Orange       = AuroraOrange
	Red          = AuroraRed
	Purple       = AuroraPurple
	CardPendulum = FramePendulum

	// Card Frame Semantic Colors
	FrameNormal   = s.Hex("#E6C77A")
	FrameEffect   = s.Hex("#E09145")
	FrameRitual   = s.Hex("#66AEF0")
	FrameFusion   = s.Hex("#A66DD4")
	FrameSynchro  = s.Hex("#E2EAF5")
	FrameXyz      = s.Hex("#D4B254")
	FrameLink     = s.Hex("#4894F2")
	FramePendulum = s.Hex("#38CEBA")
	FrameSpell    = s.Hex("#2EC0A0")
	FrameTrap     = s.Hex("#D65E9A")
)

// NordicTheme builds the custom high-contrast Nordic Polar Night GPU theme for MyGo.
func NordicTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = BgCanvas
	t.Surface = BgSurface
	t.SurfaceHover = BgHover
	t.SurfacePressed = s.Hex("#2E3A52")
	t.Border = BorderSubtle
	t.Text = TextPrimary
	t.TextMuted = TextMuted
	t.Accent = FrostCyan
	t.AccentHover = s.Hex("#9CD0DF")
	t.AccentPressed = FrostDeep
	t.AccentText = s.Hex("#0F131A")
	t.InactiveAccent = s.Hex("#4C566A")
	t.Danger = AuroraRed
	t.Warning = AuroraGold
	t.Success = AuroraMint
	t.Selection = s.RGBA(136, 192, 208, 0.30)
	t.Focus = s.RGBA(136, 192, 208, 0.55)
	t.Scrollbar = s.RGBA(148, 168, 200, 0.30)
	t.Radius = 8
	t.FontSize = 13
	t.Spacing = 4
	return t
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
)
