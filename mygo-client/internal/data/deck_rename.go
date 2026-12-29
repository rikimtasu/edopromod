package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Metadata is keyed by the deck's filename. Validate every affected store
// before moving the deck, and keep the original bytes for rollback.
func renameDeckFiles(root, oldName, newName string) (err error) {
	oldPath := filepath.Join(DeckDir(root), oldName+".ydk")
	newPath := filepath.Join(DeckDir(root), newName+".ydk")
	if oldPath == newPath {
		_, err = os.Stat(oldPath)
		return err
	}
	type edit struct {
		path          string
		before, after []byte
	}
	var edits []edit
	for _, path := range []string{DeckOrganizerPath(root), DeckNotesPath(root), DeckRolesPath(root), sidePlansPath(root), comboGuidesPath(root)} {
		before, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		after, err := renameDeckEntry(root, path, before, oldName, newName)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if after != nil {
			edits = append(edits, edit{path, before, after})
		}
	}
	if err := RenameFile(oldPath, newPath); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, RenameFile(newPath, oldPath))
		}
	}()
	for _, e := range edits {
		if err := writeFileAtomic(e.path, e.after, 0o644); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, writeFileAtomic(e.path, e.before, 0o644))
			}
		}()
	}
	oldDir := DeckSnapshotDir(root, oldName)
	if _, err := os.Stat(oldDir); os.IsNotExist(err) {
		return nil
	}
	return RenameFile(oldDir, DeckSnapshotDir(root, newName))
}

// Keep unrelated entries and unknown fields intact. Notes and combo guides
// also carry the deck name inside their individual records.
func renameDeckEntry(root, path string, raw []byte, oldName, newName string) ([]byte, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	entries := document
	nested := path != DeckNotesPath(root) && path != DeckRolesPath(root)
	if nested {
		if document["decks"] == nil {
			return nil, nil
		}
		entries = nil
		if err := json.Unmarshal(document["decks"], &entries); err != nil {
			return nil, err
		}
	}
	entry, ok := entries[oldName]
	if !ok {
		return nil, nil
	}
	if _, exists := entries[newName]; exists {
		return nil, fmt.Errorf("%q already has saved data", newName)
	}
	var err error
	switch path {
	case DeckNotesPath(root):
		var note DeckNotes
		if err := json.Unmarshal(entry, &note); err != nil {
			return nil, err
		}
		note.DeckName = newName
		entry, err = json.Marshal(note)
	case comboGuidesPath(root):
		var guides []DeckComboGuide
		if err := json.Unmarshal(entry, &guides); err != nil {
			return nil, err
		}
		for i := range guides {
			guides[i].DeckName = newName
		}
		entry, err = json.Marshal(guides)
	}
	if err != nil {
		return nil, err
	}
	delete(entries, oldName)
	entries[newName] = entry
	if nested {
		document["decks"], err = json.Marshal(entries)
		if err != nil {
			return nil, err
		}
	}
	return json.MarshalIndent(document, "", "  ")
}

func deleteDeckMetadata(root, name string) {
	for _, path := range []string{DeckOrganizerPath(root), DeckNotesPath(root), DeckRolesPath(root), sidePlansPath(root), comboGuidesPath(root)} {
		before, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var document map[string]json.RawMessage
		if err := json.Unmarshal(before, &document); err != nil {
			continue
		}
		entries := document
		nested := path != DeckNotesPath(root) && path != DeckRolesPath(root)
		if nested {
			if document["decks"] == nil {
				continue
			}
			entries = nil
			if err := json.Unmarshal(document["decks"], &entries); err != nil {
				continue
			}
		}
		if _, ok := entries[name]; !ok {
			continue
		}
		delete(entries, name)
		if nested {
			rawEntries, err := json.Marshal(entries)
			if err != nil {
				continue
			}
			document["decks"] = rawEntries
		}
		if after, err := json.MarshalIndent(document, "", "  "); err == nil {
			_ = writeFileAtomic(path, after, 0o644)
		}
	}
}
