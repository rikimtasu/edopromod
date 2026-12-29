package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// KeybindAction identifies a remappable client shortcut action.
type KeybindAction string

const (
	ActionDeckSave        KeybindAction = "deck.save"
	ActionDeckUndo        KeybindAction = "deck.undo"
	ActionDeckRedo        KeybindAction = "deck.redo"
	ActionDeckOdds        KeybindAction = "deck.odds"
	ActionDeckNotes       KeybindAction = "deck.notes"
	ActionDeckDiff        KeybindAction = "deck.diff"
	ActionDeckOrganizer   KeybindAction = "deck.organizer"
	ActionDeckSnapshots   KeybindAction = "deck.snapshots"
	ActionDeckBanlistDiff KeybindAction = "deck.banlist_diff"
	ActionDeckTestHand    KeybindAction = "deck.test_hand"
	ActionDeckExportPNG   KeybindAction = "deck.export_png"

	ActionDuelChainCycle    KeybindAction = "duel.chain_cycle"
	ActionDuelPromptAccept  KeybindAction = "duel.prompt_accept"
	ActionDuelPromptDecline KeybindAction = "duel.prompt_decline"
	ActionDuelReplayPlay    KeybindAction = "duel.replay_play"
	ActionDuelReplayStep    KeybindAction = "duel.replay_step"
	ActionDuelReplayRewind  KeybindAction = "duel.replay_rewind"

	ActionGlobalShortcuts KeybindAction = "global.shortcuts"
)

// KeyBinding represents a modifier + key chord.
type KeyBinding struct {
	Ctrl  bool   `json:"ctrl,omitempty"`
	Shift bool   `json:"shift,omitempty"`
	Alt   bool   `json:"alt,omitempty"`
	Key   string `json:"key"`
}

// Equals reports whether two bindings represent the same chord.
func (kb KeyBinding) Equals(other KeyBinding) bool {
	return kb.Ctrl == other.Ctrl &&
		kb.Shift == other.Shift &&
		kb.Alt == other.Alt &&
		strings.EqualFold(kb.Key, other.Key)
}

// Format returns a human-readable shortcut label such as "Ctrl + S" or "Space".
func (kb KeyBinding) Format() string {
	var parts []string
	if kb.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if kb.Shift {
		parts = append(parts, "Shift")
	}
	if kb.Alt {
		parts = append(parts, "Alt")
	}
	k := kb.Key
	switch strings.ToUpper(k) {
	case "LEFT":
		k = "←"
	case "RIGHT":
		k = "→"
	case "UP":
		k = "↑"
	case "DOWN":
		k = "↓"
	case "ESCAPE":
		k = "Esc"
	}
	if k != "" {
		parts = append(parts, k)
	}
	return strings.Join(parts, " + ")
}

// KeybindActionDef describes one customizable shortcut action.
type KeybindActionDef struct {
	ID       KeybindAction
	Group    string // "deck", "duel", "global"
	LabelKey string // i18n key
	Default  KeyBinding
}

// DefaultKeybindDefs returns all remappable actions in display order.
func DefaultKeybindDefs() []KeybindActionDef {
	return []KeybindActionDef{
		{ID: ActionDeckSave, Group: "deck", LabelKey: "common.save", Default: KeyBinding{Ctrl: true, Key: "S"}},
		{ID: ActionDeckUndo, Group: "deck", LabelKey: "deck.undo", Default: KeyBinding{Ctrl: true, Key: "Z"}},
		{ID: ActionDeckRedo, Group: "deck", LabelKey: "deck.redo", Default: KeyBinding{Ctrl: true, Key: "Y"}},
		{ID: ActionDeckOdds, Group: "deck", LabelKey: "odds.title", Default: KeyBinding{Ctrl: true, Key: "H"}},
		{ID: ActionDeckNotes, Group: "deck", LabelKey: "deck.notes", Default: KeyBinding{Ctrl: true, Key: "N"}},
		{ID: ActionDeckDiff, Group: "deck", LabelKey: "deck.diff", Default: KeyBinding{Ctrl: true, Key: "D"}},
		{ID: ActionDeckOrganizer, Group: "deck", LabelKey: "deck.organizer", Default: KeyBinding{Ctrl: true, Key: "O"}},
		{ID: ActionDeckSnapshots, Group: "deck", LabelKey: "deck.snapshots", Default: KeyBinding{Ctrl: true, Key: "B"}},
		{ID: ActionDeckBanlistDiff, Group: "deck", LabelKey: "banlist.diff_title", Default: KeyBinding{Ctrl: true, Key: "L"}},
		{ID: ActionDeckTestHand, Group: "deck", LabelKey: "deck.test_hand", Default: KeyBinding{Ctrl: true, Key: "T"}},
		{ID: ActionDeckExportPNG, Group: "deck", LabelKey: "deck.export_png", Default: KeyBinding{Ctrl: true, Key: "E"}},

		{ID: ActionDuelPromptAccept, Group: "duel", LabelKey: "shortcuts.prompt_accept", Default: KeyBinding{Key: "Space"}},
		{ID: ActionDuelPromptDecline, Group: "duel", LabelKey: "shortcuts.prompt_decline", Default: KeyBinding{Key: "Backspace"}},
		{ID: ActionDuelChainCycle, Group: "duel", LabelKey: "shortcuts.chain_cycle", Default: KeyBinding{Key: "C"}},
		{ID: ActionDuelReplayPlay, Group: "duel", LabelKey: "shortcuts.replay_play", Default: KeyBinding{Key: "Space"}},
		{ID: ActionDuelReplayStep, Group: "duel", LabelKey: "shortcuts.replay_step", Default: KeyBinding{Key: "Right"}},
		{ID: ActionDuelReplayRewind, Group: "duel", LabelKey: "shortcuts.replay_rewind", Default: KeyBinding{Key: "Left"}},

		{ID: ActionGlobalShortcuts, Group: "global", LabelKey: "shortcuts.title", Default: KeyBinding{Key: "F1"}},
	}
}

// ValidKeyNames returns the ordered list of selectable key names for the remapper.
func ValidKeyNames() []string {
	keys := make([]string, 0, 54)
	for ch := 'A'; ch <= 'Z'; ch++ {
		keys = append(keys, string(ch))
	}
	for ch := '0'; ch <= '9'; ch++ {
		keys = append(keys, string(ch))
	}
	keys = append(keys,
		"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
		"Space", "Enter", "Backspace", "Left", "Right", "Up", "Down", "Tab", "Escape",
	)
	return keys
}

// KeybindStore persists user-customized keyboard shortcuts in config/keybinds.json.
type KeybindStore struct {
	Path      string                       `json:"-"`
	Overrides map[KeybindAction]KeyBinding `json:"overrides"`
}

func KeybindStorePath(root string) string {
	return filepath.Join(root, "config", "keybinds.json")
}

// LoadKeybindStore loads custom keybinds from disk, falling back to defaults if absent.
func LoadKeybindStore(root string) *KeybindStore {
	s := &KeybindStore{
		Path:      KeybindStorePath(root),
		Overrides: make(map[KeybindAction]KeyBinding),
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		return s
	}
	var loaded KeybindStore
	if err := json.Unmarshal(raw, &loaded); err == nil && loaded.Overrides != nil {
		for act, kb := range loaded.Overrides {
			if kb.Key != "" {
				s.Overrides[act] = kb
			}
		}
	}
	return s
}

// Save writes custom keybind overrides to disk.
func (s *KeybindStore) Save() error {
	if s.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.Path, raw, 0o644)
}

func defaultDefFor(action KeybindAction) (KeybindActionDef, bool) {
	for _, d := range DefaultKeybindDefs() {
		if d.ID == action {
			return d, true
		}
	}
	return KeybindActionDef{}, false
}

// Get returns the active binding for action (override if set, otherwise default).
func (s *KeybindStore) Get(action KeybindAction) KeyBinding {
	if s != nil && s.Overrides != nil {
		if kb, ok := s.Overrides[action]; ok && kb.Key != "" {
			return kb
		}
	}
	if d, ok := defaultDefFor(action); ok {
		return d.Default
	}
	return KeyBinding{}
}

// IsCustomized reports whether action differs from its built-in default.
func (s *KeybindStore) IsCustomized(action KeybindAction) bool {
	if s == nil || s.Overrides == nil {
		return false
	}
	kb, ok := s.Overrides[action]
	if !ok || kb.Key == "" {
		return false
	}
	if d, ok := defaultDefFor(action); ok {
		return !kb.Equals(d.Default)
	}
	return true
}

// FindConflict checks if another action in the same scope (or global scope) already uses kb.
func (s *KeybindStore) FindConflict(action KeybindAction, kb KeyBinding) KeybindAction {
	if kb.Key == "" {
		return ""
	}
	targetDef, ok := defaultDefFor(action)
	if !ok {
		return ""
	}
	for _, d := range DefaultKeybindDefs() {
		if d.ID == action {
			continue
		}
		// Deck and Duel shortcuts don't conflict with each other; Global conflicts with both.
		if d.Group != targetDef.Group && d.Group != "global" && targetDef.Group != "global" {
			continue
		}
		// Replay-only controls and live-duel controls never execute in the same mode.
		if d.Group == "duel" && targetDef.Group == "duel" {
			dReplay := strings.HasPrefix(string(d.ID), "duel.replay_")
			tReplay := strings.HasPrefix(string(targetDef.ID), "duel.replay_")
			if dReplay != tReplay {
				continue
			}
		}
		if s.Get(d.ID).Equals(kb) {
			return d.ID
		}
	}
	return ""
}

// Set assigns a new binding for action (clearing the override if it matches default).
func (s *KeybindStore) Set(action KeybindAction, kb KeyBinding) {
	if s.Overrides == nil {
		s.Overrides = make(map[KeybindAction]KeyBinding)
	}
	if d, ok := defaultDefFor(action); ok && kb.Equals(d.Default) {
		delete(s.Overrides, action)
		return
	}
	s.Overrides[action] = kb
}

// Reset restores a single action to its default keybind.
func (s *KeybindStore) Reset(action KeybindAction) {
	if s.Overrides != nil {
		delete(s.Overrides, action)
	}
}

// ResetAll restores all actions to their built-in defaults.
func (s *KeybindStore) ResetAll() {
	s.Overrides = make(map[KeybindAction]KeyBinding)
}
