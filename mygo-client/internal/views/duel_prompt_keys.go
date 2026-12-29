package views

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (dc *DuelController) hasBlockingDuelModal() bool {
	if dc == nil {
		return true
	}
	if dc.PileModalOpen != nil && dc.PileModalOpen.Peek() {
		return true
	}
	if dc.SaveReplayOpen != nil && dc.SaveReplayOpen.Peek() {
		return true
	}
	if dc.ReplayDecksOpen != nil && dc.ReplayDecksOpen.Peek() {
		return true
	}
	if dc.SavePuzzleOpen != nil && dc.SavePuzzleOpen.Peek() {
		return true
	}
	if dc.SettingsOpen != nil && dc.SettingsOpen.Peek() {
		return true
	}
	if dc.ConfirmSurrender != nil && dc.ConfirmSurrender.Peek() {
		return true
	}
	if dc.QuickDeckOpen != nil && dc.QuickDeckOpen.Peek() {
		return true
	}
	if dc.App != nil {
		if dc.App.ArtLightboxOpen != nil && dc.App.ArtLightboxOpen.Peek() {
			return true
		}
		if dc.App.ArtLightboxFullScreen != nil && dc.App.ArtLightboxFullScreen.Peek() {
			return true
		}
		if dc.App.EscMenuOpen != nil && dc.App.EscMenuOpen.Peek() {
			return true
		}
		if dc.App.FullSettingsOpen != nil && dc.App.FullSettingsOpen.Peek() {
			return true
		}
		if dc.App.JukeboxOpen != nil && dc.App.JukeboxOpen.Peek() {
			return true
		}
		if dc.App.ShortcutsOpen != nil && dc.App.ShortcutsOpen.Peek() {
			return true
		}
	}
	return false
}

// canHandlePromptShortcut returns the active DuelState when a live interactive
// prompt is on screen and keyboard shortcuts should safely control it.
func (dc *DuelController) canHandlePromptShortcut() (*duel.DuelState, bool) {
	if dc == nil || dc.Session == nil || dc.Session.State == nil {
		return nil, false
	}
	if dc.Session.Mode == "replay" {
		return nil, false
	}
	if dc.Session.Lobby.InLobby || dc.Session.Lobby.SideDecking {
		return nil, false
	}
	if dc.hasBlockingDuelModal() {
		return nil, false
	}
	if dc.PromptPeekBoard != nil && dc.PromptPeekBoard.Peek() {
		return nil, false
	}
	st := dc.Session.State
	if st.Winner >= 0 {
		return nil, false
	}
	switch st.ActivePrompt.Kind {
	case duel.PromptNone, duel.PromptIdleCmd, duel.PromptBattleCmd, duel.PromptGameOver, duel.PromptAnnounceCard:
		return nil, false
	}
	return st, true
}

func (dc *DuelController) debouncePromptKey() bool {
	now := time.Now()
	if now.Sub(dc.lastPromptKey) < 90*time.Millisecond {
		return false
	}
	dc.lastPromptKey = now
	return true
}

// handlePromptAccept accepts/activates/confirms the currently active duel prompt
// via keyboard (default Space or Enter) without requiring mouse movement.
func (dc *DuelController) handlePromptAccept() bool {
	st, ok := dc.canHandlePromptShortcut()
	if !ok || !dc.debouncePromptKey() {
		return false
	}
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptSelectYesNo, duel.PromptSelectEffectYN:
		if pr.EffectCode != 0 {
			dc.ActivatingCode = pr.EffectCode
		}
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.Session.SendInt(1)
		return true

	case duel.PromptSelectChain:
		if len(pr.Cards) == 0 {
			return false
		}
		c := pr.Cards[0]
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.ActivatingCode = c.Code
		dc.ActivatingSource = &duel.ZoneRef{Con: c.Con, Loc: c.Loc &^ duel.LocOverlay, Seq: c.Seq}
		dc.selectChoiceIfVisible(st, c)
		dc.Session.SendInt(int32(c.Index))
		return true

	case duel.PromptSelectCard, duel.PromptSelectTribute:
		isTribute := pr.Kind == duel.PromptSelectTribute
		pickedTotal := 0
		for _, ch := range pr.Cards {
			if st.SelectedIdxs[ch.Index] {
				if isTribute && ch.Value > 1 {
					pickedTotal += int(ch.Value)
				} else {
					pickedTotal++
				}
			}
		}
		if pickedTotal >= pr.Min && (len(st.SelectedIdxs) <= pr.Max || pr.Max <= 0) {
			var idxs []int
			for k := range st.SelectedIdxs {
				idxs = append(idxs, k)
			}
			sort.Ints(idxs)
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.Session.SendCardSelection(idxs, false)
			return true
		}
		// Convenience: if there is only 1 legal card and 1 is required, confirm it in one press.
		if !isTribute && pr.Min == 1 && pr.Max == 1 && len(pr.Cards) == 1 {
			c := pr.Cards[0]
			dc.selectChoiceIfVisible(st, c)
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.Session.SendCardSelection([]int{c.Index}, false)
			return true
		}
		return false

	case duel.PromptSelectUnselect:
		if pr.Finishable {
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.Session.SendUnselectCard(0, true)
			return true
		}
		return false

	case duel.PromptSelectSum:
		if duel.IsValidSumSelection(pr, st.SelectedIdxs) {
			var optIdxs []int
			for _, ch := range pr.Cards {
				if !ch.Selected && st.SelectedIdxs[ch.Index] {
					optIdxs = append(optIdxs, ch.Index)
				}
			}
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.Session.SendSumSelection(pr.MustCount, optIdxs)
			return true
		}
		return false

	case duel.PromptSelectCounter:
		used := 0
		for _, v := range dc.CounterAlloc {
			used += v
		}
		if uint32(used) == pr.TargetSum {
			counts := make([]uint16, len(pr.Cards))
			for i, ch := range pr.Cards {
				counts[i] = uint16(dc.CounterAlloc[ch.Index])
			}
			dc.CounterAlloc = map[int]int{}
			dc.Session.SendCounterSelection(counts)
			return true
		}
		return false

	case duel.PromptSortCard, duel.PromptSortChain:
		if len(dc.SortOrder) == len(pr.Cards) && len(pr.Cards) > 0 {
			ord := append([]int(nil), dc.SortOrder...)
			dc.SortOrder = nil
			dc.Session.SendSortSelection(ord, false)
			return true
		}
		if len(dc.SortOrder) == 0 && len(pr.Cards) > 0 {
			dc.Session.SendSortSelection(nil, true)
			return true
		}
		return false

	case duel.PromptSelectOption:
		if len(pr.Options) == 1 {
			dc.Session.SendInt(0)
			return true
		}
		return false

	case duel.PromptSelectPosition:
		legal := legalPositionsForMask(uint32(pr.PosMask))
		if len(legal) == 1 {
			dc.Session.SendInt(int32(legal[0]))
			return true
		}
		return false

	case duel.PromptSelectTP:
		dc.Session.SendTP(true)
		return true
	}
	return false
}

// handlePromptDecline declines/cancels the currently active cancelable duel prompt
// via keyboard (default Backspace), matching right-click behavior.
func (dc *DuelController) handlePromptDecline() bool {
	st, ok := dc.canHandlePromptShortcut()
	if !ok || !dc.debouncePromptKey() {
		return false
	}
	dc.handleRightClickCancel(st)
	return true
}

// handlePromptNumberPick selects the 1-indexed choice (1..9) in multi-choice prompts
// such as Chain activation, Effect Option, Position, RPS, Turn Order, or Card selection.
func (dc *DuelController) handlePromptNumberPick(num int) bool {
	if num < 1 || num > 9 {
		return false
	}
	st, ok := dc.canHandlePromptShortcut()
	if !ok || !dc.debouncePromptKey() {
		return false
	}
	idx := num - 1
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptSelectChain:
		if idx >= len(pr.Cards) {
			return false
		}
		c := pr.Cards[idx]
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.ActivatingCode = c.Code
		dc.ActivatingSource = &duel.ZoneRef{Con: c.Con, Loc: c.Loc &^ duel.LocOverlay, Seq: c.Seq}
		dc.selectChoiceIfVisible(st, c)
		dc.Session.SendInt(int32(c.Index))
		return true

	case duel.PromptSelectOption:
		if idx >= len(pr.Options) {
			return false
		}
		dc.Session.SendInt(int32(idx))
		return true

	case duel.PromptSelectPosition:
		legal := legalPositionsForMask(uint32(pr.PosMask))
		if idx >= len(legal) {
			return false
		}
		dc.Session.SendInt(int32(legal[idx]))
		return true

	case duel.PromptRPS:
		rpsVals := []uint8{2, 3, 1} // 1=Rock, 2=Paper, 3=Scissors
		if idx >= len(rpsVals) {
			return false
		}
		dc.Session.SendRPS(rpsVals[idx])
		return true

	case duel.PromptSelectTP:
		if idx == 0 {
			dc.Session.SendTP(true)
			return true
		}
		if idx == 1 {
			dc.Session.SendTP(false)
			return true
		}
		return false

	case duel.PromptSelectCard, duel.PromptSelectTribute:
		choices := stablePromptChoices(pr.Cards)
		if idx >= len(choices) {
			return false
		}
		isTribute := pr.Kind == duel.PromptSelectTribute
		c := choices[idx]
		dc.selectChoiceIfVisible(st, c)
		if st.SelectedIdxs[c.Index] {
			delete(st.SelectedIdxs, c.Index)
		} else if len(st.SelectedIdxs) < pr.Max || pr.Max <= 0 {
			st.SelectedIdxs[c.Index] = true
		}
		if !isTribute && pr.Min == 1 && pr.Max == 1 && len(st.SelectedIdxs) == 1 {
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.Session.SendCardSelection([]int{c.Index}, false)
			return true
		}
		dc.bump()
		return true

	case duel.PromptSelectUnselect:
		if idx >= len(pr.Cards) {
			return false
		}
		c := pr.Cards[idx]
		dc.selectChoiceIfVisible(st, c)
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.Session.SendUnselectCard(c.Index, false)
		return true
	}
	return false
}

func legalPositionsForMask(mask uint32) []uint32 {
	all := []uint32{
		duel.PosFaceUpAttack,
		duel.PosFaceDownAttack,
		duel.PosFaceUpDefense,
		duel.PosFaceDownDefense,
	}
	out := make([]uint32, 0, 4)
	for _, pos := range all {
		if mask&pos != 0 {
			out = append(out, pos)
		}
	}
	return out
}

func (dc *DuelController) bindDuelModeShortcuts() {
	if dc.App == nil {
		return
	}
	isReplay := dc.Session != nil && dc.Session.Mode == "replay"
	if isReplay {
		dc.App.bindShortcut(data.ActionDuelReplayPlay, func() {
			if dc.Session != nil && dc.Session.Mode == "replay" {
				dc.Session.ReplayTogglePause()
			}
		})
		dc.App.bindShortcut(data.ActionDuelReplayStep, func() {
			if dc.Session != nil && dc.Session.Mode == "replay" {
				dc.Session.ReplayStep()
			}
		})
		dc.App.bindShortcut(data.ActionDuelReplayRewind, func() {
			if dc.Session != nil && dc.Session.Mode == "replay" {
				dc.Session.ReplayRewindTurn()
			}
		})
		return
	}
	dc.App.bindShortcut(data.ActionDuelChainCycle, func() {
		if dc.Session != nil && dc.Session.Mode != "replay" {
			dc.ChainMode.Set(dc.Session.CycleChainMode())
		}
	})
	dc.bindDuelPromptShortcuts()
}

func (dc *DuelController) bindDuelPromptShortcuts() {
	if dc.App == nil {
		return
	}
	dc.App.bindShortcut(data.ActionDuelPromptAccept, func() {
		dc.handlePromptAccept()
	})
	dc.App.bindShortcut(data.ActionDuelPromptDecline, func() {
		dc.handlePromptDecline()
	})
	// Also allow Enter as a secondary accept/confirm key unless already bound to accept/decline.
	acceptLbl := strings.ToUpper(dc.App.keybindLabel(data.ActionDuelPromptAccept))
	declineLbl := strings.ToUpper(dc.App.keybindLabel(data.ActionDuelPromptDecline))
	if acceptLbl != "ENTER" && declineLbl != "ENTER" {
		ui.Shortcut(0, ui.KeyEnter, func() {
			dc.handlePromptAccept()
		})
	}
	numKeys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, k := range numKeys {
		n := i + 1
		ui.Shortcut(0, k, func() {
			dc.handlePromptNumberPick(n)
		})
	}
}

// formatButtonWithKeycap appends a compact shortcut badge label such as "Yes / Activate [Space]".
func formatButtonWithKeycap(label, keycap string) string {
	if keycap == "" {
		return label
	}
	return fmt.Sprintf("%s [%s]", label, keycap)
}

func renderKeycapBadge(label string, accent s.Color) {
	if label == "" {
		return
	}
	ui.Box().Style(
		s.Padding(1, 5),
		s.Radius(4),
		s.Background(s.RGBA(10, 14, 24, 0.88)),
		s.BorderWidth(1),
		s.BorderColor(accent.Alpha(0.65)),
		s.Shrink(0),
	).Children(func() {
		ui.Text(label).Style(s.Font(theme.UIFontMono), s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent))
	})
}
