package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLocalizationParityAndFallback(t *testing.T) {
	enKeys := catalog[LocaleEN]
	if len(enKeys) == 0 {
		t.Fatalf("expected English catalog to be populated")
	}

	for _, loc := range []string{LocaleJA, LocaleZH} {
		tbl := catalog[loc]
		for k := range enKeys {
			if v, ok := tbl[k]; !ok || v == "" {
				t.Errorf("locale %q missing translation for key %q", loc, k)
			}
		}
		for k := range tbl {
			if _, ok := enKeys[k]; !ok {
				t.Errorf("locale %q has extra key %q missing from English catalog", loc, k)
			}
		}
	}

	if got := NormalizeCode("日本語"); got != LocaleJA {
		t.Fatalf("NormalizeCode(日本語) = %q, want ja", got)
	}
	if got := NormalizeCode("简体中文"); got != LocaleZH {
		t.Fatalf("NormalizeCode(简体中文) = %q, want zh", got)
	}
	if got := NormalizeCode("English"); got != LocaleEN {
		t.Fatalf("NormalizeCode(English) = %q, want en", got)
	}
	if got := T("ja", "nav.decks"); got != "デッキ" {
		t.Fatalf("T(ja, nav.decks) = %q, want デッキ", got)
	}
	if got := T("zh", "nav.decks"); got != "卡组" {
		t.Fatalf("T(zh, nav.decks) = %q, want 卡组", got)
	}
	if got := T("ja", "unknown.key"); got != "unknown.key" {
		t.Fatalf("fallback for unknown key failed: got %q", got)
	}
}

func TestAllReferencedLocalizationKeysExist(t *testing.T) {
	re := regexp.MustCompile(`\.Tf?\("([a-z0-9_]+\.[a-z0-9_.]+)"[,)]`)
	internalRoot := filepath.Clean("..")
	seen := map[string]string{}

	err := filepath.WalkDir(internalRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			if len(m) > 1 {
				if _, ok := seen[m[1]]; !ok {
					seen[m[1]] = path
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
	if len(seen) == 0 {
		t.Fatalf("expected referenced localization keys in internal/")
	}

	for key, src := range seen {
		for _, loc := range []string{LocaleEN, LocaleJA, LocaleZH} {
			if v, ok := catalog[loc][key]; !ok || v == "" {
				t.Errorf("referenced key %q (from %s) missing in locale %q", key, src, loc)
			}
		}
	}
}
