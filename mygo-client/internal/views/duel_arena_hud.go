package views

import (
	"time"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func arenaTurnAccent(player int) s.Color {
	if player == 1 {
		return theme.DuelCrimson
	}
	return theme.DuelCyan
}

func (dc *DuelController) arenaLPWidth() float32 {
	return 162 * dc.duelScale()
}

func (dc *DuelController) renderArenaLifePoints(st *duel.DuelState) {
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(12), s.Left(14)).Children(func() {
		dc.renderFloatingLPPill(dc.App.DisplayPlayerName(st.PlayerNames[1], true), st.LP, 1, st.StartLP, arenaTurnAccent(1), st.TurnPlayer == 1, false)
	})
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Bottom(14), s.Right(14)).Children(func() {
		dc.renderFloatingLPPill(dc.App.DisplayPlayerName(st.PlayerNames[0], false), st.LP, 0, st.StartLP, arenaTurnAccent(0), st.TurnPlayer == 0, dc.Session.Mode != "replay")
	})
}

type phaseCommand string

const (
	phaseBattle  phaseCommand = "duel.phase_battle"
	phaseMain2   phaseCommand = "duel.main_2"
	phaseEnd     phaseCommand = "duel.end_turn"
	phaseShuffle phaseCommand = "duel.shuffle"
)

// Translate a phase action using the current prompt. Idle and battle prompts
// use different response numbers, even when the displayed action is the same.
func (cmd phaseCommand) response(pr duel.Prompt) (int32, bool) {
	switch pr.Kind {
	case duel.PromptIdleCmd:
		switch cmd {
		case phaseBattle:
			return 6, pr.CanBP
		case phaseEnd:
			return 7, pr.CanEP
		case phaseShuffle:
			return 8, pr.CanShuffle
		}
	case duel.PromptBattleCmd:
		switch cmd {
		case phaseMain2:
			return 2, pr.CanM2
		case phaseEnd:
			return 3, pr.CanEP
		}
	}
	return 0, false
}

func (dc *DuelController) canAdvancePhase(st *duel.DuelState) bool {
	return st != nil && dc.Session != nil && dc.Session.State == st && dc.Session.Mode != "replay" &&
		!dc.isSpectating() && !dc.Session.Lobby.InLobby && !dc.Session.Lobby.SideDecking && st.Winner < 0
}

func (dc *DuelController) sendPhaseCommand(st *duel.DuelState, cmd phaseCommand) {
	if !dc.canAdvancePhase(st) {
		return
	}
	if value, ok := cmd.response(st.ActivePrompt); ok {
		dc.PhaseBarOpen.Set(false)
		dc.MenuCardKey.Set("")
		dc.Session.SendInt(value)
	}
}

func arenaPhaseKey(phase uint16) string {
	switch phase {
	case duel.PhaseDraw:
		return "duel.phase_draw"
	case duel.PhaseStandby:
		return "duel.phase_standby"
	case duel.PhaseBattleSt, duel.PhaseBattle, duel.PhaseDamage, duel.PhaseDamageCal, duel.PhaseBattleEnd:
		return string(phaseBattle)
	case duel.PhaseMain2:
		return string(phaseMain2)
	case duel.PhaseEnd:
		return "duel.phase_end"
	default:
		return "duel.phase_main_1"
	}
}

func (dc *DuelController) renderArenaPhase(st *duel.DuelState, grid duelGrid, scale float32) {
	if st.Winner >= 0 {
		return
	}
	alignRight := !grid.compact && dc.App.SetAlignPhaseRight.Get()
	if !alignRight && (st.ActivePrompt.Kind == duel.PromptSelectPlace ||
		(st.LastNegateBanner != "" && time.Since(st.LastNegateAt) < 4*time.Second)) {
		return
	}
	var commands []phaseCommand
	if dc.canAdvancePhase(st) {
		for _, cmd := range [...]phaseCommand{phaseBattle, phaseMain2, phaseEnd, phaseShuffle} {
			if _, ok := cmd.response(st.ActivePrompt); ok {
				commands = append(commands, cmd)
			}
		}
	}
	ui.Dynamic(func() {
		open := len(commands) > 0 && dc.PhaseBarOpen.Get()
		label := dc.App.T(arenaPhaseKey(st.Phase))
		accent := arenaTurnAccent(st.TurnPlayer)
		width := min32(122, grid.slot*scale-6)
		height := clampFloat(grid.row*scale*0.65, 40, 62)
		offset := (grid.offset - 2) * scale
		if grid.compact {
			offset = grid.offset * scale
		}
		align, justify, top := s.Center, s.Center, float32(0)
		menuOffset := height/2 + 28
		if alignRight {
			align, justify, top = s.Start, s.End, 12
			width, offset, menuOffset = 106, 0, height+6
		}
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(top), s.Bottom(0),
			s.Direction(s.Stacked), s.Align(align), s.Justify(justify), s.Padding(0, 14), s.Y(offset)).Children(func() {
			marker := ui.Column().IgnoreInput(true)
			if len(commands) > 0 {
				marker = ui.ButtonBase().Label(label).Expanded(open).Style(s.Direction(s.Vertical), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(accent.Mix(theme.ColorSurface, 0.74)), s.BorderColor(accent))).OnClick(func() {
					dc.PhaseBarOpen.Set(!open)
				})
			}
			marker.Style(s.Width(width), s.Height(height), s.Align(s.Center), s.Justify(s.Center), s.Gap(2),
				s.Radius(6), s.Background(s.Hex("#0B1624")), s.BorderWidth(2, 1, 1, 1), s.BorderColor(accent.Alpha(0.70)),
				s.Shadow(s.BoxShadow{Y: 3, Blur: 12, Color: accent.Alpha(0.22)})).Children(func() {
				if !grid.compact {
					turnTxt := dc.App.Tf("duel.turn_fmt", max(1, st.Turn))
					if width >= 104 {
						if st.TurnPlayer == 0 {
							turnTxt = "YOU · " + turnTxt
						} else {
							turnTxt = "OPP · " + turnTxt
						}
					}
					ui.Text(turnTxt).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent), s.SingleLine(true))
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
					display := label
					if grid.compact || width < 92 {
						display = st.PhaseLabel()
					}
					ui.Text(display).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					if len(commands) > 0 {
						icon := theme.IconChevronDown
						if open {
							icon = theme.IconChevronUp
						}
						ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(accent))
					}
				})
				if sub, _ := st.BattleSubPhaseLabel(); sub != "" && !grid.compact {
					ui.Text(sub).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent))
				}
			})
			if open {
				ui.Row().Style(s.MaxWidth(s.Fill), s.Y(menuOffset), s.Align(s.Center), s.Justify(s.Center), s.Wrap(true),
					s.Padding(6), s.Gap(4), s.Radius(8), s.Background(s.Hex("#0B1624")), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.65)),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.7)})).Children(func() {
					for _, cmd := range commands {
						button := ui.Button[string]
						if cmd == phaseEnd {
							button = ui.PrimaryButton[string]
						}
						button(dc.App.T(string(cmd))).Style(s.MinHeight(34), s.Padding(5, 10), s.FontSize(12)).OnClick(func() {
							dc.sendPhaseCommand(st, cmd)
						})
					}
				})
			}
		})
	})
}
