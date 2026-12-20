package i18n

import "testing"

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
