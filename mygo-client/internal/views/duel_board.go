package views

import (
	"fmt"
	"path/filepath"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DuelController attaches a live Phase 2 Duel Board & ocgcore/TCP session to App.
type DuelController struct {
	App              *App
	Session          *duel.Session
	Version          *ui.Signal[int]
	SelectedCard     *ui.Signal[*duel.FieldCard]
	MenuCardKey      *ui.Signal[string] // "con:loc:seq" of card currently showing action buttons
	ConfirmSurrender *ui.Signal[bool]
}

// AttachDuelController wires the native GPU Duel Board into the Phase 1 App shell.
func AttachDuelController(app *App) *DuelController {
	dc := &DuelController{
		App:              app,
		Version:          ui.NewSignal(0),
		SelectedCard:     ui.NewSignal[*duel.FieldCard](nil),
		MenuCardKey:      ui.NewSignal(""),
		ConfirmSurrender: ui.NewSignal(false),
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

func (dc *DuelController) wireSessionAudio(sess *duel.Session) {
	if sess == nil || sess.State == nil || dc.App == nil || dc.App.Audio == nil {
		return
	}
	sess.State.OnAudio = func(sfx, bgmHint string) {
		if sfx != "" {
			dc.App.Audio.PlaySFX(sfx)
		}
		if bgmHint != "" {
			dc.App.Audio.PlayBGM(audio.BGMCategory(bgmHint))
		}
	}
}

func (dc *DuelController) Start(cfg DuelLaunchConfig) {
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	dc.MenuCardKey.Set("")
	dc.SelectedCard.Set(nil)
	dc.ConfirmSurrender.Set(false)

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
		dc.wireSessionAudio(sess)
		if err != nil {
			dc.App.DuelActive.Set(false)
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
		dc.App.DuelActive.Set(false)
		dc.App.ShowToast("Failed starting Solo Duel: " + err.Error())
		dc.App.SoloStatus.Set("Error: " + err.Error())
		return
	}
	dc.Session = sess
	dc.wireSessionAudio(sess)
	dc.App.SoloStatus.Set("Active: " + cfg.Title)
	dc.App.DuelActive.Set(true)
	if dc.App.Audio != nil {
		dc.App.Audio.PlayBGM(audio.BGMDuel)
		dc.App.Audio.PlaySFX(audio.SFXDraw)
	}
	if len(sess.State.Hand[0]) > 0 {
		dc.SelectedCard.Set(sess.State.Hand[0][0])
	}
	dc.bump()
}

func (dc *DuelController) Leave() {
	dc.ConfirmSurrender.Set(false)
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	dc.App.DuelActive.Set(false)
	dc.App.SwitchTab(TabSolo)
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

				// 4. Surrender confirmation modal (prevents accidental forfeit during locked duel)
				dc.renderSurrenderConfirm()
			})
		})
	})
}

func (dc *DuelController) renderSurrenderConfirm() {
	ui.Dialog(dc.ConfirmSurrender, func(panel ui.Element) {
		panel.Style(
			s.Width(360),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(20),
			s.Gap(14),
			s.Align(s.Center),
		)
		ui.Text("Surrender Duel?").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Button("Cancel").Style(s.Padding(7, 16)).OnClick(func() {
				dc.ConfirmSurrender.Set(false)
			})
			ui.PrimaryButton("Surrender").Style(s.Padding(7, 18)).OnClick(func() {
				dc.ConfirmSurrender.Set(false)
				if dc.Session != nil {
					dc.Session.Surrender()
				}
			})
		})
	})
}

func (dc *DuelController) renderTopHUD(st *duel.DuelState) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(58),
		s.Shrink(0),
		s.Background(s.RGBA(11, 15, 26, 0.96)),
		s.BorderWidth(0, 0, 1.5, 0),
		s.BorderColor(s.RGBA(229, 188, 97, 0.32)),
		s.Padding(6, 18),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
	).Children(func() {
		// Player 1 LP Gauge (Cyan → Millennium Gold)
		dc.renderLPBlock(st.PlayerNames[0], st.LP[0], st.StartLP, theme.DuelCyan, theme.MillenniumGold, false, st.TurnPlayer == 0)

		// Center Iconic Turn Emblem + Glowing Phase Rail
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			turnNum := st.Turn
			if turnNum == 0 {
				turnNum = 1
			}
			turnTxt := fmt.Sprintf("TURN %d", turnNum)
			turnBorder := theme.MillenniumGold
			turnText := theme.MillenniumGoldBright
			if st.TurnPlayer == 1 {
				turnBorder = theme.DuelCrimson
				turnText = theme.DuelCrimson
			}
			ui.Box().Style(
				s.Background(s.RGBA(18, 24, 40, 0.92)),
				s.BorderWidth(1.5),
				s.BorderColor(turnBorder),
				s.Radius(6),
				s.Padding(4, 10),
			).Children(func() {
				ui.Text(turnTxt).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(turnText))
			})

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
				bg := s.RGBA(15, 20, 34, 0.80)
				fg := theme.TextDim
				border := theme.BorderSubtle
				if p.match {
					bg = s.RGBA(229, 188, 97, 0.24)
					fg = theme.MillenniumGoldBright
					border = theme.MillenniumGold
				} else if p.can {
					bg = s.RGBA(78, 201, 155, 0.16)
					fg = theme.TextPrimary
					border = theme.DuelEmerald
				}
				el := ui.Box().Style(
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(6),
					s.Padding(5, 10),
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

		// Opponent LP Gauge + Audio Toggle + Surrender (or Return when duel finished)
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			dc.renderLPBlock(st.PlayerNames[1], st.LP[1], st.StartLP, theme.DuelCrimson, theme.MillenniumAmber, true, st.TurnPlayer == 1)

			// Quick in-duel Audio Mute toggle
			ui.Dynamic(func() {
				muted := dc.App.AudioMuted.Get()
				icon := theme.IconVolume
				icColor := theme.MillenniumGold
				if muted {
					icon = theme.IconMuted
					icColor = theme.TextDim
				}
				ui.Box().Style(
					s.Padding(6, 8),
					s.Radius(6),
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.MillenniumGold)),
				).OnClick(func() {
					dc.App.ToggleMute()
				}).Children(func() {
					ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(icColor))
				})
			})

			if st.Winner < 0 {
				ui.Button("Surrender").Style(s.Padding(5, 11), s.FontSize(11.5)).OnClick(func() {
					dc.ConfirmSurrender.Set(true)
				})
			} else {
				ui.PrimaryButton("Leave Duel").Style(s.Padding(5, 12), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			}
		})
	})
}

func (dc *DuelController) renderLPBlock(name string, lp, startLP int, c1, c2 s.Color, alignRight, isActiveTurn bool) {
	pct := float32(lp) / float32(maxInt(startLP, 1))
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	frameBorder := s.RGBA(50, 64, 93, 0.55)
	if isActiveTurn {
		frameBorder = theme.MillenniumGold
	}
	ui.Column().Style(
		s.Width(226),
		s.Background(s.RGBA(14, 19, 32, 0.85)),
		s.BorderWidth(1),
		s.BorderColor(frameBorder),
		s.Radius(7),
		s.Padding(5, 10),
		s.Gap(4),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			if alignRight {
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(c1))
				ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true))
			} else {
				ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(c1))
			}
		})
		// Metallic beveled LP energy gauge
		ui.Box().Style(s.Width(s.Fill), s.Height(7), s.Radius(3.5)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.Hex("#0B101C"), 3.5)
			if pct > 0 {
				fillW := r.W * pct
				fr := ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}
				if alignRight {
					fr.X = r.X + (r.W - fillW)
				}
				p.FillGradient(fr, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{{At: 0, Color: c1}, {At: 1, Color: c2}},
				}, 3.5)
			}
		})
	})
}

func (dc *DuelController) renderArenaPlaymat(st *duel.DuelState) {
	ui.Box().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Overflow(s.Clip),
	).Children(func() {
		// Layer 1: Authentic Yu-Gi-Oh! arena hex texture at rich low-glare opacity
		if bg := dc.App.Art.Texture("bg.png"); bg != nil {
			ui.Image(bg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.30))
		}

		// Layer 2: Obsidian Duel Field scrim + Crimson/Cyan territory glow + Millennium center energy line
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{At: 0, Color: s.RGBA(24, 12, 22, 0.84)},
					{At: 0.45, Color: s.RGBA(11, 16, 29, 0.78)},
					{At: 0.55, Color: s.RGBA(11, 18, 32, 0.78)},
					{At: 1, Color: s.RGBA(9, 16, 30, 0.86)},
				},
			}, 0)
			// Center radial Millennium gold energy glow
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.46},
				Radius: 0.45,
				Stops: []ui.GradientStop{
					{At: 0, Color: s.RGBA(229, 188, 97, 0.14)},
					{At: 1, Color: s.RGBA(229, 188, 97, 0.0)},
				},
			}, 0)
			midY := r.Y + r.H*0.465
			p.Line(r.X+28, midY, r.X+r.W-28, midY, 1.5, s.RGBA(229, 188, 97, 0.35))
			// Subtle duel mat frame border lines
			p.Line(r.X+42, r.Y+54, r.X+r.W-42, r.Y+54, 1, s.RGBA(226, 84, 100, 0.22))
			p.Line(r.X+42, r.Y+r.H-122, r.X+r.W-42, r.Y+r.H-122, 1, s.RGBA(88, 199, 234, 0.24))
		})

		// Layer 3: Playable Duel Zones & Hand
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(10, 14),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
		// Opponent Hand Strip (face-down sleek cards)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Height(46), s.Shrink(0)).Children(func() {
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
			if len(st.Hand[1]) > 0 {
				ui.Text(fmt.Sprintf("%d", len(st.Hand[1]))).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.Padding(0, 0, 0, 4))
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

		// Center EMZ Bridge (unobstructed; shows prompt pill only when zone selection is active)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Height(86)).Children(func() {
			dc.renderPileZone("BAN", len(st.Removed[1]), topCard(st.Removed[1]), theme.TextDim)
			dc.renderBoardSlot(st, 0, duel.LocMZone, 5, "EMZ")
			ui.Box().Style(s.Width(296), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if st.ActivePrompt.Kind == duel.PromptSelectPlace {
					ui.Text("Select Zone").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.AccentMint))
				}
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

	// Territory-coded Yu-Gi-Oh! duel field zones (Opponent Crimson · EMZ Mystic Violet · Player Cyan · Playable Gold)
	border := s.RGBA(88, 199, 234, 0.34)
	bg := s.RGBA(12, 18, 32, 0.62)
	bw := float32(1)
	if label == "EMZ" {
		border = s.RGBA(164, 114, 240, 0.50)
		bg = s.RGBA(24, 16, 42, 0.58)
	} else if con == 1 {
		border = s.RGBA(226, 84, 100, 0.36)
		bg = s.RGBA(28, 14, 22, 0.58)
	}
	if selectablePlace {
		border = theme.DuelEmerald
		bg = s.RGBA(78, 201, 155, 0.24)
		bw = 2
	} else if len(actions) > 0 {
		border = theme.MillenniumGold
		bg = s.RGBA(229, 188, 97, 0.18)
		bw = 1.5
	} else if card != nil {
		border = s.RGBA(229, 188, 97, 0.45)
	}

	key := fmt.Sprintf("%d:%d:%d", con, loc, seq)
	el := ui.Box().Style(
		s.Width(94),
		s.Height(94),
		s.Radius(6),
		s.Background(bg),
		s.BorderWidth(bw),
		s.BorderColor(border),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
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
		w, h := float32(60), float32(86)
		if card.IsDefense() {
			w, h = 84, 58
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
				s.Background(theme.MillenniumGoldBright),
			)
		}
	})
}

func (dc *DuelController) renderPileZone(label string, count int, top *duel.FieldCard, accent s.Color) {
	ui.Box().Style(
		s.Width(72),
		s.Height(94),
		s.Radius(6),
		s.Background(s.RGBA(18, 24, 36, 0.55)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(55, 70, 96, 0.45)),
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
			s.Background(s.RGBA(14, 19, 32, 0.94)),
			s.BorderWidth(1.5),
			s.BorderColor(theme.MillenniumGold),
			s.Radius(10),
			s.Padding(6, 12),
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
				ui.Text(cardName).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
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
				border = theme.MillenniumGoldBright
				h = 112
			} else if len(actions) > 0 {
				border = theme.MillenniumGold
				h = 109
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
				s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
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
				return
			}

			frameC := theme.CardFrameColor(card.Type)
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
					ui.Image(dc.App.Art.Get(card.ID)).Fit(ui.Contain).Style(
						s.Width(80), s.Height(116), s.Radius(3), s.Shrink(0),
					)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(card.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary), s.MaxLines(2))
						if card.IsMonster() {
							ui.Text(card.AttributeName()+" · "+card.RaceName()).Style(s.FontSize(11), s.TextColor(frameC))
							ui.Text(card.StatSummary()).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
						} else {
							ui.Text(card.PrimaryKind()).Style(s.FontSize(11.5), s.TextColor(frameC))
						}
					})
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(140)).Children(func() {
					_, eff := card.SplitDescription()
					ui.Text(eff).Style(s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(theme.TextSecondary))
				})
			})
			ui.Divider()
		})

		// Duel Event Log
		ui.Text("LOG").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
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
					ui.PrimaryButton("Return to Lobby").OnClick(func() { dc.Leave() })
					ui.Button("Deck Studio").OnClick(func() {
						dc.Leave()
						dc.App.SwitchTab(TabDeck)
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
