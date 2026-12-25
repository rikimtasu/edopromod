package theme

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Language-specific UI font families plus tabular monospace family for numeric readouts.
const (
	UIFontEN     = "Inter"
	UIFontZH     = "HarmonyOS Sans SC"
	UIFontJA     = "Noto Sans JP"
	UIFontMono   = "JetBrains Mono"
	UIFontFamily = UIFontEN
)

//go:embed fonts/Inter-Medium.ttf
var interMedium []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBold []byte

//go:embed fonts/JetBrainsMono-Medium.ttf
var jetBrainsMonoMedium []byte

var (
	fontsMu         sync.Mutex
	enFontLoaded    bool
	enRegularLoaded bool
	monoFontLoaded  bool
	zhFontLoaded    bool
	jaFontLoaded    bool
)

// RegisterFonts registers the embedded English Inter (Medium + SemiBold) and JetBrains Mono fonts.
func RegisterFonts() {
	RegisterFontsForRoot("")
}

// RegisterFontsForRoot registers Inter (Regular/Medium/SemiBold), JetBrains Mono,
// HarmonyOS Sans SC, and Noto Sans JP from embedded assets and <root>/fonts/.
func RegisterFontsForRoot(root string) {
	fontsMu.Lock()
	defer fontsMu.Unlock()

	if !enFontLoaded {
		loadedAny := false
		if len(interMedium) > 0 {
			if err := ui.RegisterFont(interMedium, UIFontEN); err == nil {
				loadedAny = true
			}
		}
		if len(interSemiBold) > 0 {
			if err := ui.RegisterFont(interSemiBold, UIFontEN); err == nil {
				loadedAny = true
			}
		}
		enFontLoaded = loadedAny
	}

	if !monoFontLoaded && len(jetBrainsMonoMedium) > 0 {
		if err := ui.RegisterFont(jetBrainsMonoMedium, UIFontMono); err == nil {
			monoFontLoaded = true
		}
	}

	var dirs []string
	if root != "" {
		dirs = append(dirs, filepath.Join(root, "fonts"))
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "fonts"))
	}
	dirs = append(dirs, "fonts", filepath.Join("..", "fonts"))

	loadFirst := func(family string, names []string) bool {
		for _, dir := range dirs {
			for _, name := range names {
				p := filepath.Join(dir, name)
				raw, err := os.ReadFile(p)
				if err != nil || len(raw) == 0 {
					continue
				}
				if err := ui.RegisterFont(raw, family); err == nil {
					return true
				}
			}
		}
		return false
	}

	if !enRegularLoaded {
		enRegularLoaded = loadFirst(UIFontEN, []string{
			"Inter-Regular.ttf",
		})
	}

	if !zhFontLoaded {
		zhFontLoaded = loadFirst(UIFontZH, []string{
			"HarmonyOS_Sans_SC_Medium.ttf",
			"HarmonyOSSansSC-Medium.ttf",
			"HarmonyOS_Sans_Medium.ttf",
		})
	}
	if !jaFontLoaded {
		jaFontLoaded = loadFirst(UIFontJA, []string{
			"NotoSansCJKjp-Medium.otf",
			"NotoSansJP-Medium.ttf",
			"NotoSansJP-Medium.otf",
			"NotoSansJP-Regular.otf",
			"BIZUDPGothic-Regular.ttf",
		})
	}
}

// FontForLanguage returns the UI font family matching the active language:
// HarmonyOS Sans SC for Chinese, Noto Sans JP for Japanese, and Inter for English.
func FontForLanguage(lang string) string {
	fontsMu.Lock()
	hasZH := zhFontLoaded
	hasJA := jaFontLoaded
	fontsMu.Unlock()

	low := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(low, "zh") || strings.Contains(low, "(zh") || strings.Contains(low, "chinese") || strings.Contains(low, "中文"):
		if hasZH {
			return UIFontZH
		}
	case strings.HasPrefix(low, "ja") || strings.Contains(low, "(ja") || strings.Contains(low, "japanese") || strings.Contains(low, "日本"):
		if hasJA {
			return UIFontJA
		}
	}
	return UIFontEN
}
