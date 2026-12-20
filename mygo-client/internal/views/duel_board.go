package views

import (
	"fmt"
	"path/filepath"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DuelController attaches a live Phase 2 Duel Board & ocgcore/TCP session to App.
type DuelController struct {
	App          *App
	Session      *duel.Session
	Version      *ui.Signal[int]
	SelectedCard *ui.Signal[*duel.FieldCard]
	MenuCardKey  *ui.Signal[string] // "con:loc:seq" of card currently showing action buttons
}

// AttachDuelController wires the native GPU Duel Board into the Phase 1 App shell.
func AttachDuelController(app *App) *DuelController {
	dc := &DuelController{
		App:          app,
		Version:      ui.NewSignal(0),
		SelectedCard: ui.NewSignal[*duel.FieldCard](nil),
		MenuCardKey:  ui.NewSignal(""),
	}
	app.DuelViewFunc = func(_ *App) {
		dc.Render()
	}
	app.OnLaunchDuel = func(cfg DuelLaunchConfig) {
		dc.Start(cfg)
	}
	return dc
}

func (dc *DuelController) bump() {
	dc.App.uiDo(func() {
		dc.Version.Set(dc.Version.Get() + 1)
		if dc.Session != nil && dc.Session.State != nil {
			dc.App.DuelActive.Set(dc.Session.State.Winner < 0)
			dc.App.DuelSummary.Set(dc.Session.State.LastBanner)
		}
	})
}

func (dc *DuelController) Start(cfg DuelLaunchConfig) {
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	dc.MenuCardKey.Set("")
	dc.SelectedCard.Set(nil)

	db := dc.App.GetDB()
	pDeck := cfg.PlayerDeck
	if pDeck == nil || len(pDeck.Main) == 0 {
		if names := data.ListDecks(dc.App.Root); len(names) > 0 {
			pDeck, _ = data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), names[0]+".ydk"))
		}
	}

	if cfg.Mode == "online" {
		sess, err := duel.StartOnline(
			db, cfg.Title, cfg.Host, cfg.Port, cfg.Pass,
			cfg.IsSrvPro, cfg.PlayerName, pDeck,
			dc.bump,
		)
		dc.Session = sess
		if err != nil {
			dc.App.ShowToast("Online connect error: " + err.Error())
		}
		dc.bump()
		return
	}

	// Local Native Solo Bot Duel via ocgcore.dll!
	var botDeck *data.Deck
	if cfg.BotMode == "deck" && cfg.BotDeckPath != "" {
		botDeck, _ = data.LoadDeck(cfg.BotDeckPath)
	}
	sess, err := duel.StartLocalSolo(
		dc.App.Root, db, dc.App.DeckOpt,
		cfg.Title, cfg.PlayerName,
		pDeck, botDeck, cfg.BotArchetype, cfg.Format,
		cfg.StartLP, cfg.GoFirstMode,
		dc.bump,
	)
	if err != nil {
		dc.App.ShowToast("Failed starting Solo Duel: " + err.Error())
		dc.App.SoloStatus.Set("Error: " + err.Error())
		return
	}
	dc.Session = sess
	dc.App.SoloStatus.Set("Active: " + cfg.Title)
	dc.App.DuelActive.Set(true)
	if len(sess.State.Hand[0]) > 0 {
		dc.SelectedCard.Set(sess.State.Hand[0][0])
	}
	dc.bump()
}

func (dc *DuelController) Leave() {
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	dc.App.DuelActive.Set(false)
	dc.App.ActiveTab.Set(TabSolo)
	dc.bump()
}

func (dc *DuelController) Render() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			_ = dc.Version.Get()
			_ = dc.App.Art.Version.Get()
			if dc.Session == nil || dc.Session.State == nil {
				dc.App.renderDuelPlaceholder()
				return
			}
			st := dc.Session.State

			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Direction(s.Stacked),
				s.Background(theme.BgCanvas),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
					// 1. Top Duel HUD (LP Bars + Turn/Phase Strip + Controls)
					dc.renderTopHUD(st)

					// 2. Main Area: Playmat + Right Inspector/Log Rail
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
						dc.renderArenaPlaymat(st)
						dc.renderDuelSideRail(st)
					})
				})

				// 3. Interactive Modal Overlays (Select Card / Chain / YesNo / Position / GameOver)
				dc.renderPromptOverlay(st)
			})
		})
	})
}

func (dc *DuelController) renderTopHUD(st *duel.DuelState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(62),
		s.Shrink(0),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(8, 16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
	).Children(func() {
		// Player 1 LP Bar
		dc.renderLPBlock(st.PlayerNames[0], st.LP[0], st.StartLP, theme.AccentFrost, theme.AccentMint, false)

		// Center Turn + Phase Pill Strip
		ui.Row().Style(
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderDefault),
			s.Radius(10),
			s.Padding(5, 10),
			s.Align(s.Center),
			s.Gap(6),
		).Children(func() {
			turnTxt := fmt.Sprintf("T%d", st.Turn)
			if st.Turn == 0 {
				turnTxt = "T1"
			}
			turnColor := theme.AccentFrost
			if st.TurnPlayer == 1 {
				turnColor = theme.Orange
			}
			pill(turnTxt, theme.BgCanvas, turnColor)

			phases := []struct {
				label string
				match bool
				click func()
				can   bool
			}{
				{"DP", st.Phase == duel.PhaseDraw, nil, false},
				{"SP", st.Phase == duel.PhaseStandby, nil, false},
				{"M1", st.Phase == duel.PhaseMain1, nil, false},
				{"BP", st.Phase == duel.PhaseBattleSt || st.Phase == duel.PhaseBattle || st.Phase == duel.PhaseDamage, func() {
					if st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanBP {
						dc.MenuCardKey.Set("")
						dc.Session.SendInt(6)
					}
				}, st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanBP},
				{"M2", st.Phase == duel.PhaseMain2, func() {
					if st.ActivePrompt.Kind == duel.PromptBattleCmd && st.ActivePrompt.CanM2 {
						dc.MenuCardKey.Set("")
						dc.Session.SendInt(2)
					}
				}, st.ActivePrompt.Kind == duel.PromptBattleCmd && st.ActivePrompt.CanM2},
				{"EP", st.Phase == duel.PhaseEnd, func() {
					if st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanEP {
						dc.MenuCardKey.Set("")
						dc.Session.SendInt(7)
					} else if st.ActivePrompt.Kind == duel.PromptBattleCmd && st.ActivePrompt.CanEP {
						dc.MenuCardKey.Set("")
						dc.Session.SendInt(3)
					}
				}, (st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanEP) ||
					(st.ActivePrompt.Kind == duel.PromptBattleCmd && st.ActivePrompt.CanEP)},
			}
			for _, ph := range phases {
				p := ph
				bg := theme.BgElevated
				fg := theme.TextDim
				border := theme.BgElevated
				if p.match {
					bg = theme.AccentFrost
					fg = theme.BgCanvas
					border = theme.AccentFrost
				} else if p.can {
					bg = theme.BgSurfaceAlt
					fg = theme.TextPrimary
					border = theme.AccentMint
				}
				el := ui.Box().Style(
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(6),
					s.Padding(4, 9),
					s.Cursor(s.CursorPointer),
				)
				if p.can && p.click != nil {
					el.OnClick(p.click)
				}
				el.Children(func() {
					ui.Text(p.label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
				})
			}
		})

		// Opponent LP + Surrender / Exit
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			dc.renderLPBlock(st.PlayerNames[1], st.LP[1], st.StartLP, theme.Red, theme.Orange, true)
			ui.Button("Surrender").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
				dc.Session.Surrender()
			})
			ui.Button("Exit").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
				dc.Leave()
			})
		})
	})
}

func (dc *DuelController) renderLPBlock(name string, lp, startLP int, c1, c2 s.Color, alignRight bool) {
	pct := float32(lp) / float32(maxInt(startLP, 1))
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	ui.Column().Style(s.Width(210), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			if alignRight {
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(c1))
				ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true))
			} else {
				ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(c1))
			}
		})
		// Custom GPU-painted gradient LP bar!
		ui.Box().Style(s.Width(s.Fill), s.Height(8), s.Radius(4)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, theme.BgElevated, 4)
			if pct > 0 {
				fillW := r.W * pct
				fr := ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}
				if alignRight {
					fr.X = r.X + (r.W - fillW)
				}
				p.FillGradient(fr, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{{At: 0, Color: c1}, {At: 1, Color: c2}},
				}, 4)
			}
		})
	})
}

func (dc *DuelController) renderArenaPlaymat(st *duel.DuelState) {
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Padding(10, 14),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		// Sleek GPU-painted Nordic Duel Arena backdrop with subtle center divider glow
		p.FillGradient(r, ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{At: 0, Color: s.Hex("#0D121B")},
				{At: 0.5, Color: s.Hex("#131B29")},
				{At: 1, Color: s.Hex("#0D121B")},
			},
		}, 0)
		midY := r.Y + r.H*0.47
		p.Line(r.X+24, midY, r.X+r.W-24, midY, 1.5, s.RGBA(136, 192, 208, 0.22))
	}).Children(func() {
		// Opponent Hand Strip (face-down sleek cards)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Height(46), s.Shrink(0)).Children(func() {
			pill(fmt.Sprintf("OPP HAND %d", len(st.Hand[1])), theme.Orange, theme.BgSurface)
			showN := len(st.Hand[1])
			if showN > 8 {
				showN = 8
			}
			for i := 0; i < showN; i++ {
				ui.Box().Style(
					s.Width(30), s.Height(42), s.Radius(4), s.Overflow(s.Clip),
					s.BorderWidth(1), s.BorderColor(theme.BorderDefault),
				).Children(func() {
					ui.Image(dc.App.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		})

		// Opponent Field: Backrow (Deck | S4..S0 | Field | GY)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			dc.renderPileZone("DECK", st.DeckCount[1], nil, theme.BorderDefault)
			for seq := 4; seq >= 0; seq-- {
				dc.renderBoardSlot(st, 1, duel.LocSZone, seq, "S/T")
			}
			dc.renderBoardSlot(st, 1, duel.LocSZone, 5, "FIELD")
		})

		// Opponent Monster Row (Extra | M4..M0 | GY)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			dc.renderPileZone("EXTRA", st.ExtraCount[1], nil, theme.Purple)
			for seq := 4; seq >= 0; seq-- {
				dc.renderBoardSlot(st, 1, duel.LocMZone, seq, "MON")
			}
			dc.renderPileZone("GY", len(st.Grave[1]), topCard(st.Grave[1]), theme.Orange)
		})

		// Center EMZ & Live Phase/Action Ribbon
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Height(86)).Children(func() {
			dc.renderPileZone("BAN", len(st.Removed[1]), topCard(st.Removed[1]), theme.TextDim)
			dc.renderBoardSlot(st, 0, duel.LocMZone, 5, "EMZ")
			// Center status pill
			ui.Column().Style(
				s.Width(284),
				s.Background(s.RGBA(18, 24, 36, 0.90)),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderDefault),
				s.Radius(10),
				s.Padding(8, 12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(4),
			).Children(func() {
				banner := st.LastBanner
				if st.ActivePrompt.Title != "" && st.ActivePrompt.Kind != duel.PromptNone {
					banner = st.ActivePrompt.Title
				}
				ui.Text(st.PhaseFullName()).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
				ui.Text(banner).Style(
					s.FontSize(11.5),
					s.FontWeight(s.Medium),
					s.TextColor(theme.TextPrimary),
					s.TextAlign(s.Center),
					s.MaxLines(2),
				)
			})
			dc.renderBoardSlot(st, 0, duel.LocMZone, 6, "EMZ")
			dc.renderPileZone("BAN", len(st.Removed[0]), topCard(st.Removed[0]), theme.AccentMint)
		})

		// Player Monster Row (Field | M0..M4 | GY)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			dc.renderBoardSlot(st, 0, duel.LocSZone, 5, "FIELD")
			for seq := 0; seq < 5; seq++ {
				dc.renderBoardSlot(st, 0, duel.LocMZone, seq, "MON")
			}
			dc.renderPileZone("GY", len(st.Grave[0]), topCard(st.Grave[0]), theme.AccentFrost)
		})

		// Player Backrow (Extra | S0..S4 | Deck)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			dc.renderPileZone("EXTRA", st.ExtraCount[0], nil, theme.Purple)
			for seq := 0; seq < 5; seq++ {
				dc.renderBoardSlot(st, 0, duel.LocSZone, seq, "S/T")
			}
			dc.renderPileZone("DECK", st.DeckCount[0], nil, theme.AccentFrost)
		})

		// Floating Action Bar for Selected Actionable Card (Zero clipped buttons!)
		dc.renderActionRibbon(st)

		// Player Hand Fan
		dc.renderPlayerHand(st)
	})
}

func (dc *DuelController) renderBoardSlot(st *duel.DuelState, con int, loc uint32, seq int, label string) {
	var card *duel.FieldCard
	if loc == duel.LocMZone && seq < len(st.MZone[con]) {
		card = st.MZone[con][seq]
	} else if loc == duel.LocSZone && seq < len(st.SZone[con]) {
		card = st.SZone[con][seq]
	}
	actions := st.ActionsForCard(con, loc, seq)
	selectablePlace := st.IsZoneSelectable(con, loc, seq)

	border := theme.BorderSubtle
	bg := s.RGBA(20, 27, 40, 0.72)
	if selectablePlace {
		border = theme.AccentMint
		bg = s.RGBA(163, 190, 140, 0.22)
	} else if len(actions) > 0 {
		border = theme.AccentFrost
		bg = s.RGBA(136, 192, 208, 0.16)
	} else if card != nil {
		border = theme.BorderDefault
	}

	key := fmt.Sprintf("%d:%d:%d", con, loc, seq)
	el := ui.Box().Style(
		s.Width(86),
		s.Height(86),
		s.Radius(8),
		s.Background(bg),
		s.BorderWidth(1.5),
		s.BorderColor(border),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.AccentFrost)),
	).OnClick(func() {
		if selectablePlace {
			dc.Session.SendPlaceSelection(con, loc, seq)
			return
		}
		if card != nil {
			dc.SelectedCard.Set(card)
		}
		if len(actions) > 0 {
			if dc.MenuCardKey.Get() == key {
				dc.MenuCardKey.Set("")
			} else {
				dc.MenuCardKey.Set(key)
			}
		} else {
			dc.MenuCardKey.Set("")
		}
	})

	el.Children(func() {
		if card == nil {
			txt := label
			fg := theme.TextDim
			if selectablePlace {
				txt = "PLACE"
				fg = theme.AccentMint
			}
			ui.Text(txt).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg))
			return
		}

		bm := dc.App.Art.CardBack()
		if card.IsFaceUp() && card.Code != 0 {
			bm = dc.App.Art.Get(card.Code)
		}
		// Defense position uses horizontal card framing; Attack uses vertical card framing
		w, h := float32(54), float32(78)
		if card.IsDefense() {
			w, h = 76, 52
		}
		ui.Box().Style(s.Width(w), s.Height(h), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})

		// Crisp ATK/DEF stat pill overlay on face-up monsters
		if loc == duel.LocMZone && card.IsFaceUp() && card.Code != 0 {
			statStr := fmt.Sprintf("%d/%d", card.ATK, card.DEF)
			statColor := theme.AccentFrost
			if card.IsDefense() {
				statColor = theme.Yellow
			}
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Bottom(2),
				s.Background(s.RGBA(12, 16, 24, 0.88)),
				s.Radius(4),
				s.Padding(1, 5),
			).Children(func() {
				ui.Text(statStr).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(statColor), s.SingleLine(true))
			})
		}

		if len(actions) > 0 {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(3),
				s.Right(3),
				s.Width(8),
				s.Height(8),
				s.Radius(4),
				s.Background(theme.AccentFrost),
			)
		}
	})
}

func (dc *DuelController) renderPileZone(label string, count int, top *duel.FieldCard, accent s.Color) {
	ui.Box().Style(
		s.Width(68),
		s.Height(86),
		s.Radius(8),
		s.Background(s.RGBA(18, 24, 36, 0.82)),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Overflow(s.Clip),
	).OnClick(func() {
		if top != nil {
			dc.SelectedCard.Set(top)
		}
	}).Children(func() {
		if top != nil && top.Code != 0 {
			ui.Image(dc.App.Art.Get(top.Code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.55))
		} else if count > 0 && (label == "DECK" || label == "EXTRA") {
			ui.Image(dc.App.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.50))
		}
		ui.Column().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.TextSecondary))
			ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(accent))
		})
	})
}

func (dc *DuelController) renderActionRibbon(st *duel.DuelState) {
	ui.Dynamic(func() {
		key := dc.MenuCardKey.Get()
		if key == "" {
			return
		}
		var con, seq int
		var loc uint32
		if _, err := fmt.Sscanf(key, "%d:%d:%d", &con, &loc, &seq); err != nil {
			return
		}
		actions := st.ActionsForCard(con, loc, seq)
		if len(actions) == 0 {
			return
		}

		ui.Row().Style(
			s.Background(theme.BgElevated),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentFrost),
			s.Radius(10),
			s.Padding(6, 10),
			s.Align(s.Center),
			s.Gap(8),
		).Children(func() {
			cardName := ""
			if dc.App.GetDB() != nil {
				if c := dc.App.GetDB().Cards[actions[0].Code]; c != nil {
					cardName = c.Name
				}
			}
			if cardName != "" {
				ui.Text(cardName).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
			}
			for _, act := range actions {
				a := act
				ui.PrimaryButton(a.Label).Style(s.Padding(5, 12), s.FontSize(11.5)).OnClick(func() {
					dc.MenuCardKey.Set("")
					if st.ActivePrompt.Kind == duel.PromptBattleCmd {
						cat := 0
						if a.Category == 8 {
							cat = 1 // Attack
						}
						dc.Session.SendInt(int32((a.Index << 16) | cat))
					} else {
						dc.Session.SendInt(int32((a.Index << 16) | a.Category))
					}
				})
			}
			ui.Button("Cancel").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
				dc.MenuCardKey.Set("")
			})
		})
	})
}

func (dc *DuelController) renderPlayerHand(st *duel.DuelState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(112),
		s.Shrink(0),
		s.Align(s.End),
		s.Justify(s.Center),
		s.Gap(8),
	).Children(func() {
		for i, hc := range st.Hand[0] {
			idx := i
			card := hc
			actions := st.ActionsForCard(0, duel.LocHand, idx)
			key := fmt.Sprintf("0:%d:%d", duel.LocHand, idx)
			selected := dc.MenuCardKey.Get() == key

			border := theme.BorderDefault
			h := float32(102)
			if selected {
				border = theme.AccentMint
				h = 110
			} else if len(actions) > 0 {
				border = theme.AccentFrost
				h = 108
			}

			ui.Box().Style(
				s.Width(72),
				s.Height(h),
				s.Radius(6),
				s.Overflow(s.Clip),
				s.BorderWidth(2),
				s.BorderColor(border),
				s.Direction(s.Stacked),
				s.Cursor(s.CursorPointer),
				s.Hover(s.BorderColor(theme.AccentMint)),
			).OnClick(func() {
				dc.SelectedCard.Set(card)
				if len(actions) > 0 {
					if dc.MenuCardKey.Get() == key {
						dc.MenuCardKey.Set("")
					} else {
						dc.MenuCardKey.Set(key)
					}
				} else {
					dc.MenuCardKey.Set("")
				}
			}).Children(func() {
				ui.Image(dc.App.Art.Get(card.Code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				if len(actions) > 0 {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Bottom(3),
						s.Left(3),
						s.Right(3),
						s.Background(s.RGBA(15, 19, 26, 0.88)),
						s.Radius(4),
						s.Padding(1, 4),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(shortActionLabel(actions[0].Label)).Style(
							s.FontSize(9),
							s.FontWeight(s.Bold),
							s.TextColor(theme.AccentFrost),
							s.SingleLine(true),
						)
					})
				}
			})
		}
	})
}

func (dc *DuelController) renderDuelSideRail(st *duel.DuelState) {
	ui.Column().Style(
		s.Width(296),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(12),
		s.Gap(10),
	).Children(func() {
		// Card Inspector Card
		ui.Dynamic(func() {
			fc := dc.SelectedCard.Get()
			var card *data.Card
			if fc != nil && fc.Code != 0 && dc.App.GetDB() != nil {
				card = dc.App.GetDB().Cards[fc.Code]
			}
			if card == nil {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(180), s.Background(theme.BgSurface),
					s.BorderWidth(1), s.BorderColor(theme.BorderSubtle), s.Radius(10),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("Click any card on board or hand to inspect").Style(s.FontSize(11.5), s.TextColor(theme.TextMuted))
				})
				return
			}

			frameC := theme.CardFrameColor(card.Type)
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(10),
				s.Overflow(s.Clip),
				s.Gap(0),
			).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(frameC))
				ui.Column().Style(s.Padding(10), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
						ui.Image(dc.App.Art.Get(card.ID)).Fit(ui.Contain).Style(
							s.Width(76), s.Height(110), s.Radius(4), s.Shrink(0),
						)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(card.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary), s.MaxLines(2))
							if card.IsMonster() {
								ui.Text(card.AttributeName()+" · "+card.RaceName()).Style(s.FontSize(10.5), s.TextColor(theme.TextMuted))
								ui.Text(card.StatSummary()).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(theme.AccentFrost))
							} else {
								pill(card.PrimaryKind(), frameC, theme.BgElevated)
							}
						})
					})
					ui.ScrollView().Style(s.Width(s.Fill), s.Height(140)).Children(func() {
						_, eff := card.SplitDescription()
						ui.Text(eff).Style(s.FontSize(11), s.LineHeight(1.38), s.TextColor(theme.TextSecondary))
					})
				})
			})
		})

		// Duel Event Log
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("DUEL LOG").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
			pill(fmt.Sprintf("%d events", len(st.Log)), theme.TextMuted, theme.BgSurface)
		})

		ui.ScrollView().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderSubtle),
			s.Radius(10),
			s.Padding(10),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				start := 0
				if len(st.Log) > 35 {
					start = len(st.Log) - 35
				}
				for _, line := range st.Log[start:] {
					c := theme.TextSecondary
					if len(line) > 0 && line[0] == 0xe2 { // "── Turn ..."
						c = theme.AccentFrost
					}
					ui.Text(line).Style(s.FontSize(11), s.LineHeight(1.35), s.TextColor(c))
				}
			})
		})
	})
}

func (dc *DuelController) renderPromptOverlay(st *duel.DuelState) {
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptNone, duel.PromptIdleCmd, duel.PromptBattleCmd, duel.PromptSelectPlace:
		return
	}

	ui.Box().Style(
		s.Position(s.Absolute),
		s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
		s.Background(s.RGBA(8, 11, 18, 0.70)),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Column().Style(
			s.Width(540),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.AccentFrost),
			s.Radius(14),
			s.Padding(22),
			s.Gap(14),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(pr.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary), s.TextAlign(s.Center))

			switch pr.Kind {
			case duel.PromptSelectYesNo, duel.PromptSelectEffectYN:
				if pr.EffectCode != 0 {
					ui.Image(dc.App.Art.Get(pr.EffectCode)).Fit(ui.Contain).Style(s.Width(110), s.Height(160), s.Radius(6))
				}
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.PrimaryButton("Yes / Activate").Style(s.Padding(9, 20)).OnClick(func() { dc.Session.SendInt(1) })
					ui.Button("No / Decline").Style(s.Padding(9, 20)).OnClick(func() { dc.Session.SendInt(0) })
				})

			case duel.PromptSelectPosition:
				if pr.EffectCode != 0 {
					ui.Image(dc.App.Art.Get(pr.EffectCode)).Fit(ui.Contain).Style(s.Width(100), s.Height(145), s.Radius(6))
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					if pr.PosMask&uint8(duel.PosFaceUpAttack) != 0 {
						ui.PrimaryButton("Face-Up Attack").OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceUpAttack)) })
					}
					if pr.PosMask&uint8(duel.PosFaceUpDefense) != 0 {
						ui.Button("Face-Up Defense").OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceUpDefense)) })
					}
					if pr.PosMask&uint8(duel.PosFaceDownDefense) != 0 {
						ui.Button("Face-Down Defense").OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceDownDefense)) })
					}
				})

			case duel.PromptSelectOption:
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for i, opt := range pr.Options {
						idx := i
						ui.PrimaryButton(fmt.Sprintf("Option %d (Effect #%d)", idx+1, opt)).Style(s.Width(s.Fill)).OnClick(func() {
							dc.Session.SendInt(int32(idx))
						})
					}
				})

			case duel.PromptSelectChain:
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, ch := range pr.Cards {
						c := ch
						ui.Column().Style(
							s.Width(96), s.Background(theme.BgElevated), s.BorderWidth(1), s.BorderColor(theme.AccentFrost),
							s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.Session.SendInt(int32(c.Index))
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(74), s.Height(108), s.Radius(4))
							ui.Text("Activate").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
						})
					}
				})
				if pr.Cancelable {
					ui.Button("Decline Chain").OnClick(func() { dc.Session.SendInt(-1) })
				}

			case duel.PromptSelectCard, duel.PromptSelectTribute:
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, ch := range pr.Cards {
						c := ch
						picked := st.SelectedIdxs[c.Index]
						bCol := theme.BorderDefault
						if picked {
							bCol = theme.AccentMint
						}
						ui.Column().Style(
							s.Width(88), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
							s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if st.SelectedIdxs[c.Index] {
								delete(st.SelectedIdxs, c.Index)
							} else if len(st.SelectedIdxs) < pr.Max {
								st.SelectedIdxs[c.Index] = true
							}
							if pr.Min == 1 && pr.Max == 1 && len(st.SelectedIdxs) == 1 {
								dc.Session.SendCardSelection([]int{c.Index}, false)
								return
							}
							dc.bump()
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(72), s.Height(104), s.Radius(4))
						})
					}
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					if len(st.SelectedIdxs) >= pr.Min {
						ui.PrimaryButton(fmt.Sprintf("Confirm (%d/%d)", len(st.SelectedIdxs), pr.Max)).OnClick(func() {
							var idxs []int
							for k := range st.SelectedIdxs {
								idxs = append(idxs, k)
							}
							dc.Session.SendCardSelection(idxs, false)
						})
					}
					if pr.Cancelable {
						ui.Button("Cancel").OnClick(func() {
							dc.Session.SendCardSelection(nil, true)
						})
					}
				})

			case duel.PromptGameOver:
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.PrimaryButton("Back to Solo Studio").OnClick(func() { dc.Leave() })
					ui.Button("Deck Studio").OnClick(func() {
						dc.Leave()
						dc.App.ActiveTab.Set(TabDeck)
					})
				})
			}
		})
	})
}

func topCard(pile []*duel.FieldCard) *duel.FieldCard {
	if len(pile) == 0 {
		return nil
	}
	return pile[len(pile)-1]
}

func shortActionLabel(full string) string {
	switch full {
	case "Normal Summon":
		return "SUMMON"
	case "Special Summon":
		return "SP SUM"
	case "Set Monster":
		return "SET"
	case "Set Spell/Trap":
		return "SET"
	case "Activate Effect":
		return "ACTIVATE"
	default:
		return full
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
