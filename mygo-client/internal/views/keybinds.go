package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func bindingToMygo(kb data.KeyBinding) (ui.Modifiers, ui.Key) {
	var mod ui.Modifiers
	if kb.Ctrl {
		mod |= ui.Cmd
	}
	if kb.Shift {
		mod |= ui.Shift
	}
	if kb.Alt {
		mod |= ui.Alt
	}
	return mod, keyNameToMygo(kb.Key)
}

func keyNameToMygo(name string) ui.Key {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "A":
		return ui.KeyA
	case "B":
		return ui.KeyB
	case "C":
		return ui.KeyC
	case "D":
		return ui.KeyD
	case "E":
		return ui.KeyE
	case "F":
		return ui.KeyF
	case "G":
		return ui.KeyG
	case "H":
		return ui.KeyH
	case "I":
		return ui.KeyI
	case "J":
		return ui.KeyJ
	case "K":
		return ui.KeyK
	case "L":
		return ui.KeyL
	case "M":
		return ui.KeyM
	case "N":
		return ui.KeyN
	case "O":
		return ui.KeyO
	case "P":
		return ui.KeyP
	case "Q":
		return ui.KeyQ
	case "R":
		return ui.KeyR
	case "S":
		return ui.KeyS
	case "T":
		return ui.KeyT
	case "U":
		return ui.KeyU
	case "V":
		return ui.KeyV
	case "W":
		return ui.KeyW
	case "X":
		return ui.KeyX
	case "Y":
		return ui.KeyY
	case "Z":
		return ui.KeyZ
	case "0":
		return ui.Key0
	case "1":
		return ui.Key1
	case "2":
		return ui.Key2
	case "3":
		return ui.Key3
	case "4":
		return ui.Key4
	case "5":
		return ui.Key5
	case "6":
		return ui.Key6
	case "7":
		return ui.Key7
	case "8":
		return ui.Key8
	case "9":
		return ui.Key9
	case "F1":
		return ui.KeyF1
	case "F2":
		return ui.KeyF2
	case "F3":
		return ui.KeyF3
	case "F4":
		return ui.KeyF4
	case "F5":
		return ui.KeyF5
	case "F6":
		return ui.KeyF6
	case "F7":
		return ui.KeyF7
	case "F8":
		return ui.KeyF8
	case "F9":
		return ui.KeyF9
	case "F10":
		return ui.KeyF10
	case "F11":
		return ui.KeyF11
	case "F12":
		return ui.KeyF12
	case "SPACE":
		return ui.KeySpace
	case "LEFT":
		return ui.KeyLeft
	case "RIGHT":
		return ui.KeyRight
	case "UP":
		return ui.KeyUp
	case "DOWN":
		return ui.KeyDown
	case "TAB":
		return ui.KeyTab
	case "ENTER":
		return ui.KeyEnter
	case "BACKSPACE":
		return ui.KeyBackspace
	case "ESCAPE", "ESC":
		return ui.KeyEscape
	default:
		return 0
	}
}

// bindShortcut registers a mygo ui.Shortcut using the user's current keybind for action.
func (a *App) bindShortcut(action data.KeybindAction, fn func()) {
	store := a.Keybinds.Get()
	if store == nil {
		return
	}
	mod, key := bindingToMygo(store.Get(action))
	if key == 0 {
		return
	}
	ui.Shortcut(mod, key, fn)
}

// keybindLabel returns the formatted shortcut string for action (e.g. "Space").
func (a *App) keybindLabel(action data.KeybindAction) string {
	if a == nil || a.Keybinds == nil {
		return ""
	}
	store := a.Keybinds.Get()
	if store == nil {
		return ""
	}
	return store.Get(action).Format()
}

func (a *App) startEditingKeybind(action data.KeybindAction) {
	store := a.Keybinds.Get()
	if store == nil {
		return
	}
	cur := store.Get(action)
	a.KeybindEditCtrl.Set(cur.Ctrl)
	a.KeybindEditShift.Set(cur.Shift)
	a.KeybindEditAlt.Set(cur.Alt)
	a.KeybindEditKey.Set(cur.Key)
	a.KeybindEditing.Set(string(action))
}

func (a *App) applyEditedKeybind(action data.KeybindAction) {
	store := a.Keybinds.Get()
	if store == nil {
		return
	}
	kb := data.KeyBinding{
		Ctrl:  a.KeybindEditCtrl.Get(),
		Shift: a.KeybindEditShift.Get(),
		Alt:   a.KeybindEditAlt.Get(),
		Key:   a.KeybindEditKey.Get(),
	}
	store.Set(action, kb)
	_ = store.Save()
	a.Keybinds.Set(store)
	a.KeybindEditing.Set("")
	a.ShowToast(a.T("shortcuts.saved"))
}

func (a *App) resetSingleKeybind(action data.KeybindAction) {
	store := a.Keybinds.Get()
	if store == nil {
		return
	}
	store.Reset(action)
	_ = store.Save()
	a.Keybinds.Set(store)
	if a.KeybindEditing.Get() == string(action) {
		a.KeybindEditing.Set("")
	}
}

func (a *App) resetAllKeybinds() {
	store := a.Keybinds.Get()
	if store == nil {
		return
	}
	store.ResetAll()
	_ = store.Save()
	a.Keybinds.Set(store)
	a.KeybindEditing.Set("")
	a.ShowToast(a.T("shortcuts.reset_done"))
}

// renderShortcutsModal displays the interactive Keyboard Shortcuts & Keybind Remapper (F1).
func (a *App) renderShortcutsModal() {
	ui.Dialog(a.ShortcutsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(640),
			s.MaxHeight(700),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(8),
			s.Padding(18),
			s.Gap(12),
		)

		ui.Dynamic(func() {
			_ = a.SetUILang.Get()
			store := a.Keybinds.Get()
			editing := a.KeybindEditing.Get()

			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Text(a.T("shortcuts.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("shortcuts.reset_all")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.resetAllKeybinds()
					})
					ui.Button(a.T("common.close")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.KeybindEditing.Set("")
						a.ShortcutsOpen.Set(false)
					}).KeyShortcuts(0, ui.KeyEscape)
				})
			})

			// Scrollable groups
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MaxHeight(580)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					a.renderRemappableGroup(a.T("shortcuts.deck_studio"), "deck", store, editing)
					a.renderRemappableGroup(a.T("shortcuts.duel_board"), "duel", store, editing)
					a.renderRemappableGroup(a.T("shortcuts.global"), "global", store, editing)
				})
			})
		})
	})
}

func (a *App) renderRemappableGroup(heading, group string, store *data.KeybindStore, editing string) {
	defs := data.DefaultKeybindDefs()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(10),
		s.Gap(6),
	).Children(func() {
		ui.Text(heading).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
		for _, d := range defs {
			if d.Group != group {
				continue
			}
			def := d
			kb := store.Get(def.ID)
			customized := store.IsCustomized(def.ID)
			isEditing := editing == string(def.ID)

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(a.T(def.LabelKey)).Style(s.FontSize(12), s.TextColor(theme.ColorInk), s.SingleLine(true))
					if customized {
						renderSmallPill(a.T("shortcuts.customized"), s.Hex("#3FA982"), s.Hex("#3FA982").Alpha(0.14), s.Hex("#3FA982").Alpha(0.55))
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(func() {
					pillCol := theme.ColorAccent
					if customized {
						pillCol = s.Hex("#3FA982")
					}
					renderSmallPill(kb.Format(), pillCol, theme.ColorSurface, pillCol.Alpha(0.6))
					if customized {
						ui.Button("↺").Style(s.Padding(2, 6), s.FontSize(10.5)).OnClick(func() {
							a.resetSingleKeybind(def.ID)
						})
					}
					if isEditing {
						ui.Button(a.T("common.cancel")).Style(s.Padding(2, 8), s.FontSize(10.5)).OnClick(func() {
							a.KeybindEditing.Set("")
						})
					} else {
						ui.Button(a.T("shortcuts.edit")).Style(s.Padding(2, 8), s.FontSize(10.5)).OnClick(func() {
							a.startEditingKeybind(def.ID)
						})
					}
				})
			})

			if isEditing {
				a.renderKeybindInlineEditor(def, store)
			}
		}
	})
}

func (a *App) renderKeybindInlineEditor(def data.KeybindActionDef, store *data.KeybindStore) {
	ui.Dynamic(func() {
		ctrl := a.KeybindEditCtrl.Get()
		shift := a.KeybindEditShift.Get()
		alt := a.KeybindEditAlt.Get()
		key := a.KeybindEditKey.Get()
		candidate := data.KeyBinding{Ctrl: ctrl, Shift: shift, Alt: alt, Key: key}
		conflict := store.FindConflict(def.ID, candidate)

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorAccent),
			s.Radius(6),
			s.Padding(8),
			s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				renderModToggle("Ctrl", ctrl, func() { a.KeybindEditCtrl.Set(!a.KeybindEditCtrl.Get()) })
				renderModToggle("Shift", shift, func() { a.KeybindEditShift.Set(!a.KeybindEditShift.Get()) })
				renderModToggle("Alt", alt, func() { a.KeybindEditAlt.Set(!a.KeybindEditAlt.Get()) })
				ui.Select(a.KeybindEditKey, data.ValidKeyNames()).Style(s.Width(100))
				ui.PrimaryButton(a.T("shortcuts.apply")).Style(s.Padding(4, 10), s.FontSize(11)).OnClick(func() {
					a.applyEditedKeybind(def.ID)
				})
			})
			if conflict != "" {
				conflictLbl := string(conflict)
				for _, d := range data.DefaultKeybindDefs() {
					if d.ID == conflict {
						conflictLbl = a.T(d.LabelKey)
						break
					}
				}
				ui.Text(fmt.Sprintf("⚠ %s: %s", a.T("shortcuts.conflict"), conflictLbl)).Style(
					s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#E06666")),
				)
			}
		})
	})
}

func renderModToggle(label string, active bool, onClick func()) {
	attrs := []s.Attr{
		s.Padding(3, 8),
		s.FontSize(11),
		s.Radius(4),
		s.BorderWidth(1),
	}
	if active {
		attrs = append(attrs, s.Background(theme.ColorAccent), s.BorderColor(theme.ColorAccent), s.TextColor(theme.ColorCanvas), s.FontWeight(s.Bold))
	} else {
		attrs = append(attrs, s.Background(theme.ColorCanvas), s.BorderColor(theme.ColorBorder), s.TextColor(theme.ColorInk))
	}
	ui.Button(label).Style(attrs...).OnClick(onClick)
}
