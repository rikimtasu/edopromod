package theme

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Language-specific Medium-weight UI font families.
const (
	UIFontEN     = "Inter"
	UIFontZH     = "HarmonyOS Sans SC"
	UIFontJA     = "Noto Sans JP"
	UIFontFamily = UIFontEN
)

//go:embed fonts/Inter-Medium.ttf
var interMedium []byte

var (
	fontsMu      sync.Mutex
	enFontLoaded bool
	zhFontLoaded bool
	jaFontLoaded bool
)

// RegisterFonts registers the embedded English Inter Medium font.
func RegisterFonts() {
	RegisterFontsForRoot("")
}

// RegisterFontsForRoot registers Inter Medium (embedded) plus HarmonyOS Sans SC Medium
// and Noto Sans JP Medium from <root>/fonts/ (or executable-relative fonts/).
func RegisterFontsForRoot(root string) {
	fontsMu.Lock()
	defer fontsMu.Unlock()

	if !enFontLoaded && len(interMedium) > 0 {
		if err := ui.RegisterFont(interMedium, UIFontEN); err == nil {
			enFontLoaded = true
		}
	}

	var dirs []string
	if root != "" {
		dirs = append(dirs, filepath.Join(root, "fonts"))
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "fonts"))
	}
	dirs = append(dirs, "fonts")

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
		})
	}
}

// FontForLanguage returns the Medium-weight font family matching the active language:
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
