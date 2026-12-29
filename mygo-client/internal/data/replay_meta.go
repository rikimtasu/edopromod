package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultReplayTags are 1-click match tags offered in the Replay Browser.
var DefaultReplayTags = []string{
	"Tournament", "Comeback", "Combo", "Misplay", "OTK", "Funny", "Study",
}

// ReplayMeta stores star bookmark, tags, and an optional short note for a single replay file.
type ReplayMeta struct {
	Starred bool     `json:"starred,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// ReplayMetaStore persists replay bookmarks and match tags under config/replay_meta.json.
type ReplayMetaStore struct {
	Items map[string]ReplayMeta `json:"items,omitempty"`
}

// ReplayMetaPath returns <root>/config/replay_meta.json.
func ReplayMetaPath(root string) string {
	return filepath.Join(root, "config", "replay_meta.json")
}

func normalizeReplayKey(pathOrName string) string {
	base := strings.TrimSpace(filepath.Base(pathOrName))
	return strings.ToLower(base)
}

// LoadReplayMeta loads replay bookmark and tag metadata from disk.
func LoadReplayMeta(root string) *ReplayMetaStore {
	st := &ReplayMetaStore{Items: map[string]ReplayMeta{}}
	raw, err := os.ReadFile(ReplayMetaPath(root))
	if err != nil || len(raw) == 0 {
		return st
	}
	if err := json.Unmarshal(raw, st); err != nil || st.Items == nil {
		return &ReplayMetaStore{Items: map[string]ReplayMeta{}}
	}
	st.normalize()
	return st
}

// SaveReplayMeta writes replay metadata to disk.
func SaveReplayMeta(root string, st *ReplayMetaStore) error {
	if st == nil {
		st = &ReplayMetaStore{Items: map[string]ReplayMeta{}}
	}
	st.normalize()
	path := ReplayMetaPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}

func (s *ReplayMetaStore) normalize() {
	if s.Items == nil {
		s.Items = map[string]ReplayMeta{}
	}
	clean := make(map[string]ReplayMeta, len(s.Items))
	for k, v := range s.Items {
		nk := normalizeReplayKey(k)
		if nk == "" {
			continue
		}
		v.Tags = dedupeSortTags(v.Tags)
		v.Note = strings.TrimSpace(v.Note)
		if !v.Starred && len(v.Tags) == 0 && v.Note == "" {
			continue
		}
		clean[nk] = v
	}
	s.Items = clean
}

// Get returns metadata for a replay path or filename.
func (s *ReplayMetaStore) Get(pathOrName string) ReplayMeta {
	if s == nil || s.Items == nil {
		return ReplayMeta{}
	}
	return s.Items[normalizeReplayKey(pathOrName)]
}

// ToggleStar toggles the bookmarked/starred state of a replay and returns the new state.
func (s *ReplayMetaStore) ToggleStar(pathOrName string) bool {
	if s == nil {
		return false
	}
	k := normalizeReplayKey(pathOrName)
	if k == "" {
		return false
	}
	m := s.Get(k)
	m.Starred = !m.Starred
	s.Items[k] = m
	s.normalize()
	return m.Starred
}

// ToggleTag adds or removes a tag on a replay. Returns true if the tag is now present.
func (s *ReplayMetaStore) ToggleTag(pathOrName, tag string) bool {
	if s == nil {
		return false
	}
	k := normalizeReplayKey(pathOrName)
	tag = strings.TrimSpace(tag)
	if k == "" || tag == "" {
		return false
	}
	m := s.Get(k)
	idx := -1
	for i, t := range m.Tags {
		if strings.EqualFold(t, tag) {
			idx = i
			break
		}
	}
	added := false
	if idx >= 0 {
		m.Tags = append(m.Tags[:idx], m.Tags[idx+1:]...)
	} else {
		m.Tags = append(m.Tags, tag)
		added = true
	}
	s.Items[k] = m
	s.normalize()
	return added
}

// Rename transfers bookmarks/tags when a replay file is renamed.
func (s *ReplayMetaStore) Rename(oldPath, newPath string) {
	if s == nil {
		return
	}
	okKey := normalizeReplayKey(oldPath)
	nkKey := normalizeReplayKey(newPath)
	if okKey == "" || nkKey == "" || okKey == nkKey {
		return
	}
	if m, ok := s.Items[okKey]; ok {
		delete(s.Items, okKey)
		s.Items[nkKey] = m
		s.normalize()
	}
}

// Delete removes metadata for a deleted replay.
func (s *ReplayMetaStore) Delete(pathOrName string) {
	if s == nil {
		return
	}
	delete(s.Items, normalizeReplayKey(pathOrName))
}

// AllTags returns all sorted unique tags currently applied across replays.
func (s *ReplayMetaStore) AllTags() []string {
	if s == nil || len(s.Items) == 0 {
		return nil
	}
	var all []string
	for _, m := range s.Items {
		all = append(all, m.Tags...)
	}
	out := dedupeSortTags(all)
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// Matches reports whether a replay matches the active starred, tag, and text filters.
func (s *ReplayMetaStore) Matches(pathOrName, displayName, tagFilter, query string, starredOnly bool) bool {
	m := s.Get(pathOrName)
	if starredOnly && !m.Starred {
		return false
	}
	if tagFilter != "" && tagFilter != FolderAll {
		found := false
		for _, t := range m.Tags {
			if strings.EqualFold(t, tagFilter) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q != "" {
		if strings.Contains(strings.ToLower(displayName), q) || strings.Contains(strings.ToLower(m.Note), q) {
			return true
		}
		for _, t := range m.Tags {
			if strings.Contains(strings.ToLower(t), q) {
				return true
			}
		}
		return false
	}
	return true
}
