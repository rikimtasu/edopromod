package data

import "testing"

func TestExtractClauseKeywords(t *testing.T) {
	kws := ExtractClauseKeywords("Target 1 monster on the field; negate its effects and banish it.")
	if len(kws) != 3 {
		t.Fatalf("expected 3 keywords, got %+v", kws)
	}
	want := map[string]bool{"negate": true, "banish": true, "target": true}
	for _, kw := range kws {
		if !want[kw.Kind] {
			t.Fatalf("unexpected keyword %+v", kw)
		}
	}

	lockKws := ExtractClauseKeywords("You cannot Special Summon monsters from the Extra Deck, also this card is unaffected by other cards' effects.")
	foundLock, foundImmune := false, false
	for _, kw := range lockKws {
		if kw.Kind == "lock" {
			foundLock = true
		}
		if kw.Kind == "immune" {
			foundImmune = true
		}
	}
	if !foundLock || !foundImmune {
		t.Fatalf("expected lock + immune keywords, got %+v", lockKws)
	}

	jpKws := ExtractClauseKeywords("デッキから手札に加える。その後、相手フィールドのカード１枚を破壊する。")
	foundSearch, foundDestroy := false, false
	for _, kw := range jpKws {
		if kw.Kind == "search" {
			foundSearch = true
		}
		if kw.Kind == "destroy" {
			foundDestroy = true
		}
	}
	if !foundSearch || !foundDestroy {
		t.Fatalf("expected JP search + destroy keywords, got %+v", jpKws)
	}
}
