package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	FolderAll     = "All"
	FolderUnfiled = "__unfiled__"
)

// DefaultPresetTags are 1-click starter tags offered in the Deck Organizer UI.
var DefaultPresetTags = []string{
	"OCG", "TCG", "Combo", "Control", "Midrange", "Going 2nd", "Casual", "Testing",
}

// DeckMeta stores virtual folder, tags, pin status, key card, turn-order preference, and custom boss BGM for a single deck.
type DeckMeta struct {
	Folder       string   `json:"folder,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Pinned       bool     `json:"pinned,omitempty"`
	KeyCard      uint32   `json:"key_card,omitempty"`
	GoFirstPref  string   `json:"go_first_pref,omitempty"` // "", "ask", "first", "second"
	BossCardCode uint32   `json:"boss_card_code,omitempty"`
	BossBGMPath  string   `json:"boss_bgm_path,omitempty"`
}

// DeckOrganizer persists virtual folders and tags for decks without moving .ydk files.
type DeckOrganizer struct {
	Folders []string            `json:"folders,omitempty"`
	Decks   map[string]DeckMeta `json:"decks,omitempty"`
}

// DeckOrganizerPath returns <root>/config/deck_organizer.json.
func DeckOrganizerPath(root string) string {
	return filepath.Join(root, "config", "deck_organizer.json")
}

// NewDeckOrganizer returns an initialized empty organizer.
func NewDeckOrganizer() *DeckOrganizer {
	return &DeckOrganizer{
		Folders: []string{"Tournament", "Casual", "Testing"},
		Decks:   map[string]DeckMeta{},
	}
}

// LoadDeckOrganizer reads deck organization metadata from disk, returning defaults if missing.
func LoadDeckOrganizer(root string) *DeckOrganizer {
	raw, err := os.ReadFile(DeckOrganizerPath(root))
	if err != nil || len(raw) == 0 {
		return NewDeckOrganizer()
	}
	var org DeckOrganizer
	if err := json.Unmarshal(raw, &org); err != nil {
		return NewDeckOrganizer()
	}
	if org.Decks == nil {
		org.Decks = map[string]DeckMeta{}
	}
	org.normalize()
	return &org
}

// SaveDeckOrganizer persists deck organization metadata to disk.
func SaveDeckOrganizer(root string, org *DeckOrganizer) error {
	if org == nil {
		org = NewDeckOrganizer()
	}
	org.normalize()
	path := DeckOrganizerPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(org, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}

func (o *DeckOrganizer) normalize() {
	if o.Decks == nil {
		o.Decks = map[string]DeckMeta{}
	}
	seenFolder := map[string]bool{}
	cleanFolders := make([]string, 0, len(o.Folders))
	for _, f := range o.Folders {
		f = strings.TrimSpace(f)
		if f == "" || strings.EqualFold(f, FolderAll) || f == FolderUnfiled {
			continue
		}
		lk := strings.ToLower(f)
		if !seenFolder[lk] {
			seenFolder[lk] = true
			cleanFolders = append(cleanFolders, f)
		}
	}
	for name, meta := range o.Decks {
		meta.Folder = strings.TrimSpace(meta.Folder)
		if meta.Folder != "" {
			lk := strings.ToLower(meta.Folder)
			if !seenFolder[lk] {
				seenFolder[lk] = true
				cleanFolders = append(cleanFolders, meta.Folder)
			}
		}
		meta.Tags = dedupeSortTags(meta.Tags)
		meta.GoFirstPref = NormalizeGoFirstPref(meta.GoFirstPref)
		meta.BossBGMPath = strings.TrimSpace(meta.BossBGMPath)
		if meta.Folder == "" && len(meta.Tags) == 0 && !meta.Pinned && meta.KeyCard == 0 &&
			meta.GoFirstPref == "" && meta.BossCardCode == 0 && meta.BossBGMPath == "" {
			delete(o.Decks, name)
		} else {
			o.Decks[name] = meta
		}
	}
	sort.Slice(cleanFolders, func(i, j int) bool {
		return strings.ToLower(cleanFolders[i]) < strings.ToLower(cleanFolders[j])
	})
	o.Folders = cleanFolders
}

func dedupeSortTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		lk := strings.ToLower(t)
		if !seen[lk] {
			seen[lk] = true
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// GetMeta returns metadata for a deck name.
func (o *DeckOrganizer) GetMeta(deckName string) DeckMeta {
	if o == nil || o.Decks == nil {
		return DeckMeta{}
	}
	return o.Decks[deckName]
}

// AddFolder adds a new custom folder if not already present. Returns true if added.
func (o *DeckOrganizer) AddFolder(folder string) bool {
	folder = strings.TrimSpace(folder)
	if o == nil || folder == "" || strings.EqualFold(folder, FolderAll) || folder == FolderUnfiled {
		return false
	}
	for _, f := range o.Folders {
		if strings.EqualFold(f, folder) {
			return false
		}
	}
	o.Folders = append(o.Folders, folder)
	o.normalize()
	return true
}

// DeleteFolder removes a folder and moves any decks inside it back to Unfiled (without deleting .ydk files).
func (o *DeckOrganizer) DeleteFolder(folder string) {
	if o == nil || folder == "" {
		return
	}
	filtered := make([]string, 0, len(o.Folders))
	for _, f := range o.Folders {
		if !strings.EqualFold(f, folder) {
			filtered = append(filtered, f)
		}
	}
	o.Folders = filtered
	for name, meta := range o.Decks {
		if strings.EqualFold(meta.Folder, folder) {
			meta.Folder = ""
			o.Decks[name] = meta
		}
	}
	o.normalize()
}

// SetFolder assigns a deck to a folder (empty string or FolderUnfiled moves it to Unfiled).
func (o *DeckOrganizer) SetFolder(deckName, folder string) {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return
	}
	folder = strings.TrimSpace(folder)
	if folder == FolderUnfiled || strings.EqualFold(folder, FolderAll) {
		folder = ""
	}
	meta := o.GetMeta(deckName)
	meta.Folder = folder
	o.Decks[deckName] = meta
	if folder != "" {
		o.AddFolder(folder)
	}
	o.normalize()
}

// ToggleTag adds or removes a tag on a deck. Returns true if the tag is now present.
func (o *DeckOrganizer) ToggleTag(deckName, tag string) bool {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return false
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return false
	}
	meta := o.GetMeta(deckName)
	foundIdx := -1
	for i, t := range meta.Tags {
		if strings.EqualFold(t, tag) {
			foundIdx = i
			break
		}
	}
	added := false
	if foundIdx >= 0 {
		meta.Tags = append(meta.Tags[:foundIdx], meta.Tags[foundIdx+1:]...)
	} else {
		meta.Tags = append(meta.Tags, tag)
		added = true
	}
	o.Decks[deckName] = meta
	o.normalize()
	return added
}

// TogglePin toggles the pinned/favorite status of a deck and returns the new state.
func (o *DeckOrganizer) TogglePin(deckName string) bool {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return false
	}
	meta := o.GetMeta(deckName)
	meta.Pinned = !meta.Pinned
	o.Decks[deckName] = meta
	o.normalize()
	return meta.Pinned
}

// SetKeyCard assigns or clears (when cardID == 0) the featured key card for a deck.
func (o *DeckOrganizer) SetKeyCard(deckName string, cardID uint32) {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return
	}
	meta := o.GetMeta(deckName)
	meta.KeyCard = cardID
	o.Decks[deckName] = meta
	o.normalize()
}

// ToggleKeyCard sets cardID as the deck's key card, or clears it if it is already set.
// Returns true if cardID is now the deck's key card.
func (o *DeckOrganizer) ToggleKeyCard(deckName string, cardID uint32) bool {
	if o == nil || strings.TrimSpace(deckName) == "" || cardID == 0 {
		return false
	}
	meta := o.GetMeta(deckName)
	if meta.KeyCard == cardID {
		meta.KeyCard = 0
	} else {
		meta.KeyCard = cardID
	}
	o.Decks[deckName] = meta
	o.normalize()
	return meta.KeyCard == cardID
}

// NormalizeGoFirstPref normalizes a per-deck turn-order preference to "" (Ask), "first", or "second".
func NormalizeGoFirstPref(pref string) string {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "first", "1st", "go1st":
		return "first"
	case "second", "2nd", "go2nd":
		return "second"
	default:
		return ""
	}
}

// GoFirstPrefLabel returns a compact UI label for a deck's turn-order preference.
func GoFirstPrefLabel(pref string) string {
	switch NormalizeGoFirstPref(pref) {
	case "first":
		return "Go 1st"
	case "second":
		return "Go 2nd"
	default:
		return "Ask"
	}
}

// SetGoFirstPref stores the default turn-order preference ("", "first", or "second") for a deck.
func (o *DeckOrganizer) SetGoFirstPref(deckName, pref string) {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return
	}
	meta := o.GetMeta(deckName)
	meta.GoFirstPref = NormalizeGoFirstPref(pref)
	o.Decks[deckName] = meta
	o.normalize()
}

// CycleGoFirstPref cycles a deck's turn-order preference: Ask -> Go 1st -> Go 2nd -> Ask.
func (o *DeckOrganizer) CycleGoFirstPref(deckName string) string {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return ""
	}
	cur := NormalizeGoFirstPref(o.GetMeta(deckName).GoFirstPref)
	next := "first"
	switch cur {
	case "first":
		next = "second"
	case "second":
		next = ""
	}
	o.SetGoFirstPref(deckName, next)
	return next
}

// SetBossBGM configures the designated Boss Monster card code and custom BGM track path for a deck.
func (o *DeckOrganizer) SetBossBGM(deckName string, cardCode uint32, bgmPath string) {
	if o == nil || strings.TrimSpace(deckName) == "" {
		return
	}
	meta := o.GetMeta(deckName)
	meta.BossCardCode = cardCode
	meta.BossBGMPath = strings.TrimSpace(bgmPath)
	o.Decks[deckName] = meta
	o.normalize()
}

// RenameDeck transfers folder/tag/pin metadata when a deck is renamed.
func (o *DeckOrganizer) RenameDeck(oldName, newName string) {
	if o == nil || oldName == "" || newName == "" || oldName == newName {
		return
	}
	if meta, ok := o.Decks[oldName]; ok {
		delete(o.Decks, oldName)
		o.Decks[newName] = meta
		o.normalize()
	}
}

// DeleteDeck removes metadata for a deleted deck.
func (o *DeckOrganizer) DeleteDeck(deckName string) {
	if o == nil || deckName == "" {
		return
	}
	delete(o.Decks, deckName)
}

// AllFolders returns all sorted unique folder names.
func (o *DeckOrganizer) AllFolders() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.Folders))
	copy(out, o.Folders)
	return out
}

// AllTags returns all sorted unique tags currently applied to at least one deck.
func (o *DeckOrganizer) AllTags() []string {
	if o == nil || len(o.Decks) == 0 {
		return nil
	}
	var all []string
	for _, m := range o.Decks {
		all = append(all, m.Tags...)
	}
	return dedupeSortTags(all)
}

// CountInFolder returns how many of the given deck names belong to the specified folder
// (supports FolderAll, FolderUnfiled, or an exact folder name).
func (o *DeckOrganizer) CountInFolder(deckNames []string, folder string) int {
	if folder == "" || folder == FolderAll {
		return len(deckNames)
	}
	cnt := 0
	for _, name := range deckNames {
		f := o.GetMeta(name).Folder
		if folder == FolderUnfiled {
			if f == "" {
				cnt++
			}
		} else if strings.EqualFold(f, folder) {
			cnt++
		}
	}
	return cnt
}

// FilterDecks filters deckNames by folder, tag, search query, and pinnedOnly,
// sorting pinned decks first and then alphabetically.
func (o *DeckOrganizer) FilterDecks(deckNames []string, folderFilter, tagFilter, query string, pinnedOnly bool) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]string, 0, len(deckNames))
	for _, name := range deckNames {
		meta := o.GetMeta(name)
		if pinnedOnly && !meta.Pinned {
			continue
		}
		if folderFilter != "" && folderFilter != FolderAll {
			if folderFilter == FolderUnfiled {
				if meta.Folder != "" {
					continue
				}
			} else if !strings.EqualFold(meta.Folder, folderFilter) {
				continue
			}
		}
		if tagFilter != "" && tagFilter != FolderAll {
			hasTag := false
			for _, t := range meta.Tags {
				if strings.EqualFold(t, tagFilter) {
					hasTag = true
					break
				}
			}
			if !hasTag {
				continue
			}
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(name), q) ||
				strings.Contains(strings.ToLower(meta.Folder), q)
			if !matched {
				for _, t := range meta.Tags {
					if strings.Contains(strings.ToLower(t), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool {
		pi := o.GetMeta(out[i]).Pinned
		pj := o.GetMeta(out[j]).Pinned
		if pi != pj {
			return pi
		}
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}
