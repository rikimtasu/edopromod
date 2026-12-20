package data

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const maxSnapshotsPerDeck = 25

// DeckSnapshot describes a saved historical .ydk snapshot for a deck.
type DeckSnapshot struct {
	ID         string
	Path       string
	Label      string
	CreatedAt  time.Time
	MainCount  int
	ExtraCount int
	SideCount  int
}

// DeckSnapshotDir returns <root>/deck/.snapshots/<sanitized_deck_name>.
func DeckSnapshotDir(root, deckName string) string {
	safe := SanitizeDeckName(deckName)
	if safe == "" {
		safe = "untitled"
	}
	return filepath.Join(DeckDir(root), ".snapshots", safe)
}

func decksEqualIDs(a, b *Deck) bool {
	if a == nil || b == nil {
		return false
	}
	return slices.Equal(a.Main, b.Main) && slices.Equal(a.Extra, b.Extra) && slices.Equal(a.Side, b.Side)
}

// CreateDeckSnapshot saves a versioned .ydk backup for d.
// When force is false, skips creating a duplicate if the newest snapshot has identical cards.
// Returns (snapshot, created, err).
func CreateDeckSnapshot(root string, d *Deck, label string, force bool) (*DeckSnapshot, bool, error) {
	if d == nil || (len(d.Main) == 0 && len(d.Extra) == 0 && len(d.Side) == 0) {
		return nil, false, nil
	}
	dir := DeckSnapshotDir(root, d.Name)
	if !force {
		existing := ListDeckSnapshots(root, d.Name)
		if len(existing) > 0 {
			if latest, err := LoadDeck(existing[0].Path); err == nil && decksEqualIDs(latest, d) {
				return nil, false, nil
			}
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}

	now := time.Now()
	cleanLabel := SanitizeDeckName(label)
	stamp := now.Format("20060102_150405")
	fileBase := stamp
	if cleanLabel != "" {
		fileBase = stamp + "_" + cleanLabel
	}
	outPath := filepath.Join(dir, fileBase+".ydk")
	// Avoid same-second filename collision
	for idx := 1; idx < 100; idx++ {
		if _, err := os.Stat(outPath); os.IsNotExist(err) {
			break
		}
		outPath = filepath.Join(dir, fmt.Sprintf("%s_%02d.ydk", fileBase, idx))
	}

	copyDeck := &Deck{
		Name:  d.Name,
		Path:  outPath,
		Main:  append([]uint32(nil), d.Main...),
		Extra: append([]uint32(nil), d.Extra...),
		Side:  append([]uint32(nil), d.Side...),
	}
	if err := SaveDeck(copyDeck); err != nil {
		return nil, false, err
	}

	pruneOldSnapshots(root, d.Name, maxSnapshotsPerDeck)

	snap := &DeckSnapshot{
		ID:         filepath.Base(outPath),
		Path:       outPath,
		Label:      cleanLabel,
		CreatedAt:  now,
		MainCount:  len(d.Main),
		ExtraCount: len(d.Extra),
		SideCount:  len(d.Side),
	}
	return snap, true, nil
}

func pruneOldSnapshots(root, deckName string, keep int) {
	list := ListDeckSnapshots(root, deckName)
	if len(list) <= keep {
		return
	}
	for _, old := range list[keep:] {
		_ = os.Remove(old.Path)
	}
}

// ListDeckSnapshots returns all saved snapshots for a deck sorted newest-first.
func ListDeckSnapshots(root, deckName string) []DeckSnapshot {
	dir := DeckSnapshotDir(root, deckName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]DeckSnapshot, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".ydk") {
			continue
		}
		fullPath := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		label := ""
		created := info.ModTime()
		if len(base) >= 15 {
			if ts, err := time.ParseInLocation("20060102_150405", base[:15], time.Local); err == nil {
				created = ts
				if len(base) > 16 && base[15] == '_' {
					label = base[16:]
				}
			}
		}
		d, err := LoadDeck(fullPath)
		if err != nil {
			continue
		}
		out = append(out, DeckSnapshot{
			ID:         e.Name(),
			Path:       fullPath,
			Label:      label,
			CreatedAt:  created,
			MainCount:  len(d.Main),
			ExtraCount: len(d.Extra),
			SideCount:  len(d.Side),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// DeleteDeckSnapshot deletes a single snapshot file.
func DeleteDeckSnapshot(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return os.Remove(path)
}
