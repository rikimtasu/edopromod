package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// FavoritesPath returns the JSON storage path under <root>/config/favorite_cards.json.
func FavoritesPath(root string) string {
	return filepath.Join(root, "config", "favorite_cards.json")
}

// LoadFavorites loads the user's starred/staple card codes as a lookup set.
func LoadFavorites(root string) map[uint32]bool {
	out := map[uint32]bool{}
	raw, err := os.ReadFile(FavoritesPath(root))
	if err != nil || len(raw) == 0 {
		return out
	}
	var codes []uint32
	if err := json.Unmarshal(raw, &codes); err != nil {
		return out
	}
	for _, c := range codes {
		if c > 0 {
			out[c] = true
		}
	}
	return out
}

// SaveFavorites persists the starred/staple card codes sorted ascending.
func SaveFavorites(root string, favs map[uint32]bool) error {
	path := FavoritesPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	codes := make([]uint32, 0, len(favs))
	for c, ok := range favs {
		if ok && c > 0 {
			codes = append(codes, c)
		}
	}
	sort.Slice(codes, func(i, j int) bool { return codes[i] < codes[j] })
	raw, err := json.MarshalIndent(codes, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}

// ToggleFavorite flips a card's favorite/staple status, saves it, and returns (isNowFavorite, updatedSet, err).
func ToggleFavorite(root string, code uint32) (bool, map[uint32]bool, error) {
	favs := LoadFavorites(root)
	if code == 0 {
		return false, favs, nil
	}
	nowFav := !favs[code]
	if nowFav {
		favs[code] = true
	} else {
		delete(favs, code)
	}
	return nowFav, favs, SaveFavorites(root, favs)
}
