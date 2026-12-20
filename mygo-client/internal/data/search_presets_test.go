package data

import "testing"

func TestBuiltInSearchPresets(t *testing.T) {
	presets := BuiltInSearchPresets()
	if len(presets) < 6 {
		t.Fatalf("expected >=6 search presets, got %d", len(presets))
	}
	seen := map[string]bool{}
	for _, p := range presets {
		if p.ID == "" || p.I18nKey == "" {
			t.Fatalf("invalid preset entry: %+v", p)
		}
		if seen[p.ID] {
			t.Fatalf("duplicate preset id: %s", p.ID)
		}
		seen[p.ID] = true
	}

	l2, ok := FindSearchPreset("link2")
	if !ok || l2.Subtype != "Link" || l2.Level != "2" {
		t.Fatalf("unexpected link2 preset: %+v (ok=%v)", l2, ok)
	}
	r4, ok := FindSearchPreset("rank4")
	if !ok || r4.Subtype != "Xyz" || r4.Level != "4" {
		t.Fatalf("unexpected rank4 preset: %+v (ok=%v)", r4, ok)
	}
	neg, ok := FindSearchPreset("negates")
	if !ok || neg.EffectMask == 0 {
		t.Fatalf("expected non-zero EffectMask for negates preset: %+v", neg)
	}
}
