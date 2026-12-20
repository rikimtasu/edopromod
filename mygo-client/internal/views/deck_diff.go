package views

import (
	"fmt"
	"path/filepath"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openDeckDiff() {
	names := a.DeckNames.Get()
	cur := a.SelectedDeck.Get()
	target := a.DiffTargetDeck.Get()
	if target == "" || target == cur {
		for _, n := range names {
			if n != cur {
				target = n
				break
			}
		}
		if target == "" && len(names) > 0 {
			target = names[0]
		}
		a.DiffTargetDeck.Set(target)
	}
	a.DiffOpen.Set(true)
}

func (a *App) renderDeckDiffModal() {
	ui.Dynamic(func() {
		if !a.DiffOpen.Get() {
			return
		}
		_ = a.DeckVersion.Get()
		_ = a.Art.Version.Get()
		curDeck := a.CurrentDeck.Get()
		names := a.DeckNames.Get()
		targetName := a.DiffTargetDeck.Get()

		var targetDeck *data.Deck
		if targetName != "" {
			targetDeck, _ = data.LoadDeck(filepath.Join(data.DeckDir(a.Root), targetName+".ydk"))
		}
		diff := data.CompareDecks(curDeck, targetDeck, a.GetDB())

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(theme.ScrimOverlay),
			s.Padding(theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(660),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("diff.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.DiffOpen.Set(false)
					})
				})

				// Deck selector row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
					curName := diff.DeckAName
					if curName == "" {
						curName = a.SelectedDeck.Get()
					}
					ui.Text(curName+"  →  ").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					if len(names) > 0 {
						ui.Select(a.DiffTargetDeck, names).Style(s.MinWidth(200))
					}
					ui.Text(fmt.Sprintf("%d %s", diff.TotalChanges, a.T("diff.changes"))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})

				// Diff body
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						if targetDeck == nil {
							ui.Text(a.T("diff.select_target")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
							return
						}
						if diff.TotalChanges == 0 {
							ui.Text(a.T("diff.identical")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#3FA982")))
							return
						}
						a.renderDiffSection(a.T("deck.main"), diff.Main)
						a.renderDiffSection(a.T("deck.extra"), diff.Extra)
						a.renderDiffSection(a.T("deck.side"), diff.Side)
					})
				})
			})
		})
	})
}

func (a *App) renderDiffSection(title string, sec data.DeckDiffSection) {
	if len(sec.Added) == 0 && len(sec.Removed) == 0 && len(sec.Changed) == 0 {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(theme.Sp3),
		s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(title).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			ui.Text(fmt.Sprintf("+%d  -%d  ~%d  (=%d)", len(sec.Added), len(sec.Removed), len(sec.Changed), sec.Unchanged)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
		})
		for _, e := range sec.Added {
			a.renderDiffRow(e, fmt.Sprintf("+%d", e.CountB), s.Hex("#3FA982"))
		}
		for _, e := range sec.Changed {
			lbl := fmt.Sprintf("%d → %d", e.CountA, e.CountB)
			col := theme.ColorAccent
			if e.Delta > 0 {
				col = s.Hex("#3FA982")
			} else if e.Delta < 0 {
				col = s.Hex("#E06666")
			}
			a.renderDiffRow(e, lbl, col)
		}
		for _, e := range sec.Removed {
			a.renderDiffRow(e, fmt.Sprintf("-%d", e.CountA), s.Hex("#E06666"))
		}
	})
}

func (a *App) renderDiffRow(e data.DeckDiffEntry, badge string, col s.Color) {
	code := e.Code
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(3, 4),
		s.Radius(4),
		s.Align(s.Center),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.ColorSurface)),
	).OnClick(func() {
		if db := a.GetDB(); db != nil {
			if c := db.Cards[code]; c != nil {
				a.InspectedCard.Set(c)
			}
		}
	}).Children(func() {
		ui.Image(a.Art.Get(code)).Fit(ui.Cover).Style(s.Width(22), s.Height(32), s.Radius(2), s.Shrink(0))
		ui.Box().Style(
			s.Width(52), s.Padding(2, 4), s.Radius(4),
			s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(col),
			s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
		).Children(func() {
			ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(col))
		})
		ui.Text(e.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk), s.SingleLine(true))
	})
}
