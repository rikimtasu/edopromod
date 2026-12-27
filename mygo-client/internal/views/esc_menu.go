package views

import (
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// closeAnyOverlayModal closes any currently open top-level dialog outside of EscMenuOpen.
// Returns true if a modal was closed.
func (a *App) closeAnyOverlayModal() bool {
	modals := []*ui.Signal[bool]{
		a.DeckAIOpen,
		a.YDKEOpen,
		a.SaveAsOpen,
		a.RenameOpen,
		a.DeleteDeckOpen,
		a.DeckClearConfirmOpen,
		a.HandTestOpen,
		a.OddsOpen,
		a.SidePlansOpen,
		a.ComboGuidesOpen,
		a.ShortcutsOpen,
		a.EffectFilterOpen,
		a.HostOpen,
		a.DirectOpen,
		a.LockedRoomOpen,
		a.ReplayRenameOpen,
		a.VideoExportOpen,
		a.ReplayRoadmapOpen,
		a.NotesOpen,
		a.DiffOpen,
		a.BanlistDiffOpen,
		a.DeckOrgOpen,
		a.SnapshotsOpen,
		a.JukeboxOpen,
		a.FullSettingsOpen,
	}
	closed := false
	if (a.ArtLightboxOpen != nil && a.ArtLightboxOpen.Get()) || (a.ArtLightboxCode != nil && a.ArtLightboxCode.Get() != 0) {
		a.CloseCardArtLightbox()
		closed = true
	}
	for _, m := range modals {
		if m != nil && m.Get() {
			m.Set(false)
			closed = true
		}
	}
	return closed
}

// handleGlobalEscape handles Escape presses outside the active duel board.
func (a *App) handleGlobalEscape() {
	if a.ActiveTab.Get() == TabDuel && a.DuelActive.Get() {
		// DuelController's own Escape handler manages duel modals, targeting cancel, and EscMenuOpen.
		return
	}
	if a.EscMenuOpen.Get() {
		a.EscMenuOpen.Set(false)
		return
	}
	if a.closeAnyOverlayModal() {
		return
	}
	a.EscMenuOpen.Set(true)
}

func (a *App) renderEscMenuModal() {
	ui.Dialog(a.EscMenuOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(340),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(12),
			s.Padding(20),
			s.Gap(10),
			s.Align(s.Stretch),
		)

		inMatch := a.ActiveTab.Get() == TabDuel && a.DuelActive.Get()
		unfinished := inMatch && a.IsDuelUnfinished != nil && a.IsDuelUnfinished()

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			title := "Menu"
			if inMatch {
				title = "Match Paused"
			}
			ui.Text(title).Style(
				s.FontSize(17),
				s.FontWeight(s.Bold),
				s.TextColor(theme.MillenniumGoldBright),
			)
			ui.Text("ESC").Style(
				s.FontSize(10.5),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.InkMuted),
				s.Background(theme.BgElevated),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(4),
				s.Padding(2, 6),
			)
		})

		ui.Divider()

		ui.PrimaryButton("Resume").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
			a.EscMenuOpen.Set(false)
		})

		ui.Button("Settings").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
			a.EscMenuOpen.Set(false)
			if inMatch && a.FullSettingsOpen != nil {
				a.FullSettingsOpen.Set(true)
				return
			}
			a.SwitchTab(TabSettings)
		})

		if inMatch && a.OnOpenDuelSettings != nil {
			ui.Button("Quick Match Settings").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
				a.EscMenuOpen.Set(false)
				a.OnOpenDuelSettings()
			})
		}

		if inMatch {
			if a.CanRetrySameHand != nil && a.CanRetrySameHand() && a.OnRetrySameHand != nil {
				ui.Button("Retry Same Hand").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
					a.EscMenuOpen.Set(false)
					a.OnRetrySameHand()
				})
			}
			if unfinished && a.OnSurrenderDuel != nil {
				ui.Button("Surrender Match").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
					a.EscMenuOpen.Set(false)
					a.OnSurrenderDuel()
				})
			}
			ui.Button("Exit Match").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
				a.EscMenuOpen.Set(false)
				if a.OnExitDuel != nil {
					a.OnExitDuel(false)
				} else {
					a.DuelActive.Set(false)
					a.SwitchTab(TabHome)
				}
			})
		}

		if a.ActiveTab.Get() != TabHome || inMatch {
			ui.Button("Return to Main Menu").Style(s.Width(s.Fill), s.Padding(8, 14)).OnClick(func() {
				a.EscMenuOpen.Set(false)
				if inMatch && a.OnExitDuel != nil {
					a.OnExitDuel(true)
					return
				}
				a.SwitchTab(TabHome)
			})
		}

		if a.Exit != nil {
			ui.Divider()
			ui.Button("Exit Game").Style(
				s.Width(s.Fill),
				s.Padding(8, 14),
				s.TextColor(theme.StatusCrimson),
				s.BorderColor(theme.StatusCrimson.Alpha(0.45)),
			).OnClick(func() {
				a.EscMenuOpen.Set(false)
				a.Exit()
			})
		}
	})
}

func (a *App) renderFullSettingsModal() {
	if a.FullSettingsOpen == nil {
		return
	}
	ui.Dialog(a.FullSettingsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(s.Fill),
			s.MaxWidth(1040),
			s.Height(760),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(12),
			s.Padding(16),
			s.Gap(10),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Shrink(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(theme.IconSettings).Style(s.Width(16), s.Height(16), s.TextColor(theme.MillenniumGoldBright))
				ui.Text(a.T("nav.settings")).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			})
			ui.Button("×").Style(s.Padding(2, 10), s.FontSize(14)).OnClick(func() {
				a.FullSettingsOpen.Set(false)
			})
		})

		ui.Divider()

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			a.renderSettings()
		})
	})
}
