package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLanguageFontRegistration(t *testing.T) {
	RegisterFonts()
	if got := FontForLanguage("en"); got != UIFontEN {
		t.Fatalf("FontForLanguage(en) = %q, want %q", got, UIFontEN)
	}

	installedRoot := `D:\Video_Game\Stand Alone Games\EDOProMod`
	if _, err := os.Stat(filepath.Join(installedRoot, "fonts", "HarmonyOS_Sans_SC_Medium.ttf")); err == nil {
		RegisterFontsForRoot(installedRoot)
		if got := FontForLanguage("zh"); got != UIFontZH {
			t.Fatalf("FontForLanguage(zh) = %q, want %q", got, UIFontZH)
		}
		if got := FontForLanguage("Chinese (zh-CN)"); got != UIFontZH {
			t.Fatalf("FontForLanguage(Chinese (zh-CN)) = %q, want %q", got, UIFontZH)
		}
		if got := FontForLanguage("ja"); got != UIFontJA {
			t.Fatalf("FontForLanguage(ja) = %q, want %q", got, UIFontJA)
		}
		if got := FontForLanguage("Japanese (ja)"); got != UIFontJA {
			t.Fatalf("FontForLanguage(Japanese (ja)) = %q, want %q", got, UIFontJA)
		}
	}
}
