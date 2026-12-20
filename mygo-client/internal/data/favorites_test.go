package data

import "testing"

func TestFavoriteCardsPersistence(t *testing.T) {
	root := t.TempDir()

	if favs := LoadFavorites(root); len(favs) != 0 {
		t.Fatalf("expected empty favorites initially, got %d", len(favs))
	}

	on, favs, err := ToggleFavorite(root, 14558127) // Ash Blossom
	if err != nil || !on || !favs[14558127] {
		t.Fatalf("ToggleFavorite on failed: on=%v err=%v", on, err)
	}
	_, _, err = ToggleFavorite(root, 23434538) // Maxx C
	if err != nil {
		t.Fatalf("ToggleFavorite 2nd card failed: %v", err)
	}

	loaded := LoadFavorites(root)
	if len(loaded) != 2 || !loaded[14558127] || !loaded[23434538] {
		t.Fatalf("reloaded favorites mismatch: %+v", loaded)
	}

	off, favs, err := ToggleFavorite(root, 14558127)
	if err != nil || off || favs[14558127] || len(favs) != 1 {
		t.Fatalf("ToggleFavorite off failed: off=%v len=%d err=%v", off, len(favs), err)
	}
}
