package views

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DuelController attaches a full vanilla-parity Duel Board & ocgcore/TCP/Replay/Puzzle session to App.
type DuelController struct {
	App              *App
	Session          *duel.Session
	LastConfig       DuelLaunchConfig
	Version          *ui.Signal[int]
	SelectedCard     *ui.Signal[*duel.FieldCard]
	MenuCardKey      *ui.Signal[string] // "con:loc:seq" of card currently showing action buttons
	ConfirmSurrender *ui.Signal[bool]

	// Pile viewer overlay (GY / Banished / Extra)
	PileModalOpen  *ui.Signal[bool]
	PileModalTitle *ui.Signal[string]
	PileModalCards *ui.Signal[[]*duel.FieldCard]

	// Side rail tab ("log" or "chat") + chat input
	RailTab   *ui.Signal[string]
	ChatInput *ui.Signal[string]

	// Chain mode UI signal ("auto", "on", "off")
	ChainMode *ui.Signal[string]

	// Announce Card search input + Counter allocation map + Sort order
	AnnounceQuery *ui.Signal[string]
	CounterAlloc  map[int]int
	SortOrder     []int

	// Shadowverse: Worlds Beyond GPU VFX engine
	FX *DuelFX

	// Save Replay modal
	SaveReplayOpen *ui.Signal[bool]
	SaveReplayName *ui.Signal[string]
}

// AttachDuelController wires the native GPU Duel Board into the App shell.
func AttachDuelController(app *App) *DuelController {
	dc := &DuelController{
		App:              app,
		Version:          ui.NewSignal(0),
		SelectedCard:     ui.NewSignal[*duel.FieldCard](nil),
		MenuCardKey:      ui.NewSignal(""),
		ConfirmSurrender: ui.NewSignal(false),
		PileModalOpen:    ui.NewSignal(false),
		PileModalTitle:   ui.NewSignal(""),
		PileModalCards:   newSliceSignal([]*duel.FieldCard{}),
		RailTab:          ui.NewSignal("log"),
		ChatInput:        ui.NewSignal(""),
		ChainMode:        ui.NewSignal("auto"),
		AnnounceQuery:    ui.NewSignal(""),
		CounterAlloc:     map[int]int{},
		FX:               NewDuelFX(app.Art),
		SaveReplayOpen:   ui.NewSignal(false),
		SaveReplayName:   ui.NewSignal(""),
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
			isLockedMode := dc.Session.Mode == "solo" || dc.Session.Mode == "online"
			dc.App.DuelActive.Set(isLockedMode && dc.Session.State.Winner < 0)
			dc.App.DuelSummary.Set(dc.Session.State.LastBanner)
		}
	})
}

func (dc *DuelController) wireSessionAudio(sess *duel.Session) {
	if sess == nil || sess.State == nil {
		return
	}
	if dc.App != nil && dc.App.Audio != nil {
		sess.State.OnAudio = func(sfx, bgmHint string) {
			if sfx != "" {
				dc.App.Audio.PlaySFX(sfx)
			}
			if bgmHint != "" {
				dc.App.Audio.PlayBGM(audio.BGMCategory(bgmHint))
			}
		}
	}
	if dc.FX != nil {
		sess.State.OnVisual = func(ev duel.VisualEvent) {
			dc.FX.Push(ev)
		}
	}
}

func (dc *DuelController) Start(cfg DuelLaunchConfig) {
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	if dc.FX != nil {
		dc.FX.Clear()
	}
	dc.LastConfig = cfg
	dc.MenuCardKey.Set("")
	dc.SelectedCard.Set(nil)
	dc.ConfirmSurrender.Set(false)
	dc.PileModalOpen.Set(false)
	dc.SaveReplayOpen.Set(false)
	dc.AnnounceQuery.Set("")
	dc.CounterAlloc = map[int]int{}
	dc.SortOrder = nil
	dc.ChainMode.Set("auto")

	db := dc.App.GetDB()
	pDeck := cfg.PlayerDeck
	if pDeck == nil || len(pDeck.Main) == 0 {
		if names := data.ListDecks(dc.App.Root); len(names) > 0 {
			pDeck, _ = data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), names[0]+".ydk"))
		}
	}

	switch cfg.Mode {
	case "replay":
		sess, err := duel.StartReplay(dc.App.Root, db, cfg.ReplayPath, dc.bump)
		if err != nil {
			dc.App.DuelActive.Set(false)
			dc.App.ShowToast("Replay error: " + err.Error())
			dc.App.SwitchTab(TabReplays)
			return
		}
		dc.Session = sess
		dc.wireSessionAudio(sess)
		dc.App.DuelActive.Set(false)
		if dc.App.Audio != nil {
			dc.App.Audio.PlayBGM(audio.BGMDuel)
		}
		dc.bump()
		return

	case "puzzle":
		sess, err := duel.StartPuzzle(dc.App.Root, db, cfg.PlayerName, cfg.Puzzle, dc.bump)
		if err != nil {
			dc.App.DuelActive.Set(false)
			dc.App.ShowToast("Puzzle error: " + err.Error())
			dc.App.SwitchTab(TabSolo)
			return
		}
		dc.Session = sess
		dc.wireSessionAudio(sess)
		dc.App.DuelActive.Set(false)
		if dc.App.Audio != nil {
			dc.App.Audio.PlayBGM(audio.BGMDuel)
		}
		if len(sess.State.Hand[0]) > 0 {
			dc.SelectedCard.Set(sess.State.Hand[0][0])
		}
		dc.bump()
		return

	case "handtest":
		sess, err := duel.StartHandTestWithOptions(
			dc.App.Root, db, cfg.PlayerName, pDeck,
			cfg.StartLP, cfg.StartHand, cfg.MasterRule, cfg.NoShuffle, dc.bump,
		)
		if err != nil {
			dc.App.DuelActive.Set(false)
			dc.App.ShowToast("Test Hand error: " + err.Error())
			dc.App.SwitchTab(TabDeck)
			return
		}
		dc.Session = sess
		dc.wireSessionAudio(sess)
		dc.App.DuelActive.Set(false)
		if dc.App.Audio != nil {
			dc.App.Audio.PlayBGM(audio.BGMDuel)
			dc.App.Audio.PlaySFX(audio.SFXDraw)
		}
		if len(sess.State.Hand[0]) > 0 {
			dc.SelectedCard.Set(sess.State.Hand[0][0])
		}
		dc.bump()
		return

	case "online":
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

	// Default: Local Native Solo Bot Duel via ocgcore64.dll!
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
	sess.AutoSaveReplay = dc.App.SetAutoSaveReplay.Get()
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
	mode := ""
	if dc.Session != nil {
		mode = dc.Session.Mode
		dc.Session.Close()
		dc.Session = nil
	}
	dc.ConfirmSurrender.Set(false)
	dc.PileModalOpen.Set(false)
	dc.SaveReplayOpen.Set(false)
	dc.App.DuelActive.Set(false)
	dc.App.RefreshReplays()

	switch mode {
	case "handtest":
		dc.App.SwitchTab(TabDeck)
	case "replay":
		dc.App.SwitchTab(TabReplays)
	case "online":
		dc.App.SwitchTab(TabServers)
	default:
		dc.App.SwitchTab(TabSolo)
	}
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
					// 1. Top Duel HUD (LP Bars + Turn/Phase Strip + Mode Controls)
					dc.renderTopHUD(st)

					// 2. Main Area: Playmat + Right Inspector/Log/Chat Rail
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
						dc.renderArenaPlaymat(st)
						dc.renderDuelSideRail(st)
					})
				})

				// 3. Interactive Prompt Overlays
				dc.renderPromptOverlay(st)

				// 3.5. Online Waiting Room & Bo3 Side Decking Overlay
				dc.renderOnlineLobbyOverlay(st)

				// 4. Pile Viewer Modal (GY / Banished / Extra)
				dc.renderPileModal()

				// 5. Surrender Confirmation & Save Replay Modals
				dc.renderSurrenderConfirm()
				dc.renderSaveReplayModal()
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

func (dc *DuelController) renderSaveReplayModal() {
	ui.Dialog(dc.SaveReplayOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(380),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(18),
			s.Gap(12),
		)
		ui.Text("Save Replay (.yrpX)").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
		ui.TextInput(dc.SaveReplayName).Placeholder("Replay filename").Style(s.Width(s.Fill))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Cancel").OnClick(func() { dc.SaveReplayOpen.Set(false) })
			ui.PrimaryButton("Save").OnClick(func() {
				if dc.Session == nil {
					return
				}
				dest, err := dc.Session.SaveReplay(dc.SaveReplayName.Get())
				if err != nil {
					dc.App.ShowToast("Replay save failed: " + err.Error())
					return
				}
				dc.SaveReplayOpen.Set(false)
				dc.App.RefreshReplays()
				dc.App.ShowToast("Saved " + filepath.Base(dest))
			})
		})
	})
}

func (dc *DuelController) renderPileModal() {
	ui.Dialog(dc.PileModalOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(640),
			s.MaxHeight(540),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(18),
			s.Gap(12),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(dc.PileModalTitle.Get()).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			ui.Button("Close").OnClick(func() { dc.PileModalOpen.Set(false) })
		})
		cards := dc.PileModalCards.Get()
		if len(cards) == 0 {
			ui.Text("Empty zone").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(430)).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
				for _, fc := range cards {
					card := fc
					if card == nil {
						continue
					}
					bm := dc.App.Art.CardBack()
					if card.Code != 0 {
						bm = dc.App.Art.Get(card.Code)
					}
					ui.Box().Style(
						s.Width(76), s.Height(110), s.Radius(4), s.Overflow(s.Clip),
						s.BorderWidth(1), s.BorderColor(theme.BorderDefault),
						s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.MillenniumGold)),
					).OnClick(func() {
						dc.SelectedCard.Set(card)
						dc.PileModalOpen.Set(false)
					}).Children(func() {
						ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
			})
		})
	})
}

func (dc *DuelController) renderTopHUD(st *duel.DuelState) {
	mode := dc.Session.Mode
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(58),
		s.Shrink(0),
		s.Background(s.RGBA(11, 15, 26, 0.96)),
		s.BorderWidth(0, 0, 1.5, 0),
		s.BorderColor(s.RGBA(229, 188, 97, 0.32)),
		s.Padding(6, 16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		// Player 1 LP Gauge (Cyan → Millennium Gold)
		dc.renderLPBlock(st.PlayerNames[0], st.LP[0], st.StartLP, theme.DuelCyan, theme.MillenniumGold, false, st.TurnPlayer == 0)

		// Center Controls: Replay playback bar OR Turn + Phase Rail
		if mode == "replay" {
			dc.renderReplayControls()
		} else {
			dc.renderTurnPhaseRail(st)
		}

		// Right Controls: Opponent LP + Chain Mode + Mute + Mode Action
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			dc.renderLPBlock(st.PlayerNames[1], st.LP[1], st.StartLP, theme.DuelCrimson, theme.MillenniumAmber, true, st.TurnPlayer == 1)

			// Vanilla EDOPro Chain Mode toggle (Auto / On / Off)
			if mode != "replay" {
				ui.Dynamic(func() {
					cm := dc.ChainMode.Get()
					lbl := "Chain: Auto"
					col := theme.TextSecondary
					if cm == "on" {
						lbl = "Chain: On"
						col = theme.MillenniumGoldBright
					} else if cm == "off" {
						lbl = "Chain: Off"
						col = theme.TextDim
					}
					ui.Box().Style(
						s.Padding(5, 8),
						s.Radius(6),
						s.Background(theme.BgSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.BorderSubtle),
						s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(theme.MillenniumGold)),
					).OnClick(func() {
						if dc.Session != nil {
							dc.ChainMode.Set(dc.Session.CycleChainMode())
						}
					}).Children(func() {
						ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(col))
					})
				})
			}

			// Online Turn Timer readout (STOC_TIME_LIMIT)
			if st.TurnTimer[0] > 0 || st.TurnTimer[1] > 0 {
				sec := st.TurnTimer[st.TurnPlayer]
				tCol := theme.DuelCyan
				if sec > 0 && sec <= 30 {
					tCol = theme.DuelCrimson
				}
				ui.Box().Style(
					s.Padding(4, 8), s.Radius(6),
					s.Background(s.RGBA(18, 24, 40, 0.92)),
					s.BorderWidth(1), s.BorderColor(tCol),
				).Children(func() {
					ui.Text(fmt.Sprintf("%ds", sec)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(tCol))
				})
			}

			// Quick in-duel BGM Jukebox toggle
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
				dc.App.JukeboxOpen.Set(!dc.App.JukeboxOpen.Get())
			}).Children(func() {
				ui.Icon(theme.IconMusic).Style(s.Width(15), s.Height(15), s.TextColor(theme.MillenniumGoldBright))
			})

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

			switch mode {
			case "handtest":
				ui.Button("Reset Hand").Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
					dc.Start(dc.LastConfig)
				})
				ui.PrimaryButton("Deck").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			case "puzzle":
				ui.Button("Restart").Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
					dc.Start(dc.LastConfig)
				})
				ui.Button("Exit").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			case "replay":
				ui.PrimaryButton("Exit").Style(s.Padding(5, 11), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			default:
				if st.Winner < 0 {
					ui.Button("Surrender").Style(s.Padding(5, 11), s.FontSize(11.5)).OnClick(func() {
						dc.ConfirmSurrender.Set(true)
					})
				} else {
					ui.PrimaryButton("Leave Duel").Style(s.Padding(5, 12), s.FontSize(11.5)).OnClick(func() {
						dc.Leave()
					})
				}
			}
		})
	})
}

func (dc *DuelController) renderReplayControls() {
	sess := dc.Session
	if sess == nil || sess.ReplayFile == nil {
		return
	}
	playLbl := "Pause"
	if sess.ReplayPaused {
		playLbl = "Play"
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.PrimaryButton(playLbl).Style(s.Padding(5, 12), s.FontSize(11.5)).OnClick(func() {
			sess.ReplayTogglePause()
		})
		ui.Button("Step").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
			sess.ReplayStep()
		})
		for _, sp := range []int{1, 2, 4} {
			spd := sp
			lbl := fmt.Sprintf("%dx", spd)
			if sess.ReplaySpeed == spd {
				ui.PrimaryButton(lbl).Style(s.Padding(5, 8), s.FontSize(11)).OnClick(func() { sess.ReplaySetSpeed(spd) })
			} else {
				ui.Button(lbl).Style(s.Padding(5, 8), s.FontSize(11)).OnClick(func() { sess.ReplaySetSpeed(spd) })
			}
		}
		ui.Button("Restart").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
			sess.ReplayRestart()
		})
		ui.Text(fmt.Sprintf("%d/%d", sess.ReplayIdx, len(sess.ReplayFile.Packets))).Style(s.FontSize(11), s.TextColor(theme.TextMuted))
	})
}

func (dc *DuelController) renderTurnPhaseRail(st *duel.DuelState) {
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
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
			s.Padding(4, 9),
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
				s.Padding(5, 9),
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
		s.Width(206),
		s.Background(s.RGBA(14, 19, 32, 0.85)),
		s.BorderWidth(1),
		s.BorderColor(frameBorder),
		s.Radius(7),
		s.Padding(5, 9),
		s.Gap(4),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			if alignRight {
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(16.5), s.FontWeight(s.Bold), s.TextColor(c1), s.Shrink(0))
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true), s.TextAlign(s.End))
			} else {
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(16.5), s.FontWeight(s.Bold), s.TextColor(c1), s.Shrink(0))
			}
		})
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
		// Layer 1: Authentic Yu-Gi-Oh! arena hex texture
		if bg := dc.App.Art.Texture("bg.png"); bg != nil {
			ui.Image(bg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.30))
		}

		// Layer 2: Obsidian Duel Field scrim + Crimson/Cyan territory glow + Millennium center line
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
			p.Line(r.X+42, r.Y+54, r.X+r.W-42, r.Y+54, 1, s.RGBA(226, 84, 100, 0.22))
			p.Line(r.X+42, r.Y+r.H-122, r.X+r.W-42, r.Y+r.H-122, 1, s.RGBA(88, 199, 234, 0.24))
		})

		// Layer 3: Playable Duel Zones & Hand
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(8, 14),
			s.Gap(7),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			// Puzzle Hint or Live Chain Stack strip
			if len(st.ChainStack) > 0 {
				ui.Row().Style(
					s.Background(s.RGBA(26, 18, 48, 0.92)),
					s.BorderWidth(1),
					s.BorderColor(theme.DuelViolet),
					s.Radius(8),
					s.Padding(4, 12),
					s.Gap(8),
					s.Align(s.Center),
				).Children(func() {
					ui.Text("CHAIN").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					for _, cl := range st.ChainStack {
						ui.Text(fmt.Sprintf("CL%d · %s", cl.LinkNo, cl.Name)).Style(s.FontSize(11), s.TextColor(theme.TextPrimary))
					}
				})
			} else if dc.Session.Mode == "puzzle" && st.HintBanner != "" {
				firstLine := strings.Split(st.HintBanner, "\n")[0]
				ui.Box().Style(
					s.Background(s.RGBA(18, 24, 40, 0.90)),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderGold),
					s.Radius(7),
					s.Padding(4, 12),
				).Children(func() {
					ui.Text(firstLine).Style(s.FontSize(11.5), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
				})
			}

			// Opponent Hand Strip
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Height(42), s.Shrink(0)).Children(func() {
				showN := len(st.Hand[1])
				if showN > 8 {
					showN = 8
				}
				for i := 0; i < showN; i++ {
					ui.Box().Style(
						s.Width(28), s.Height(40), s.Radius(3), s.Overflow(s.Clip),
						s.BorderWidth(1), s.BorderColor(theme.BorderDefault),
					).Children(func() {
						ui.Image(dc.App.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
				if len(st.Hand[1]) > 0 {
					ui.Text(fmt.Sprintf("%d", len(st.Hand[1]))).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.TextMuted), s.Padding(0, 0, 0, 4))
				}
			})

			// Opponent Backrow (Deck | S4..S0 | Field)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				dc.renderPileZone("DECK", st.DeckCount[1], nil, theme.BorderDefault, nil)
				for seq := 4; seq >= 0; seq-- {
					dc.renderBoardSlot(st, 1, duel.LocSZone, seq, "S/T")
				}
				dc.renderBoardSlot(st, 1, duel.LocSZone, 5, "FIELD")
			})

			// Opponent Monster Row (Extra | M4..M0 | GY)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				dc.renderPileZone("EXTRA", st.ExtraCount[1], nil, theme.Purple, st.Extra[1])
				for seq := 4; seq >= 0; seq-- {
					dc.renderBoardSlot(st, 1, duel.LocMZone, seq, "MON")
				}
				dc.renderPileZone("GY", len(st.Grave[1]), topCard(st.Grave[1]), theme.Orange, st.Grave[1])
			})

			// Center EMZ Bridge
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Height(86)).Children(func() {
				dc.renderPileZone("BAN", len(st.Removed[1]), topCard(st.Removed[1]), theme.TextDim, st.Removed[1])
				dc.renderBoardSlot(st, 0, duel.LocMZone, 5, "EMZ")
				ui.Box().Style(s.Width(296), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					if st.ActivePrompt.Kind == duel.PromptSelectPlace {
						ui.Text("Select Highlighted Zone").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.DuelEmerald))
					}
				})
				dc.renderBoardSlot(st, 0, duel.LocMZone, 6, "EMZ")
				dc.renderPileZone("BAN", len(st.Removed[0]), topCard(st.Removed[0]), theme.AccentMint, st.Removed[0])
			})

			// Player Monster Row (Field | M0..M4 | GY)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				dc.renderBoardSlot(st, 0, duel.LocSZone, 5, "FIELD")
				for seq := 0; seq < 5; seq++ {
					dc.renderBoardSlot(st, 0, duel.LocMZone, seq, "MON")
				}
				dc.renderPileZone("GY", len(st.Grave[0]), topCard(st.Grave[0]), theme.AccentFrost, st.Grave[0])
			})

			// Player Backrow (Extra | S0..S4 | Deck)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				dc.renderPileZone("EXTRA", st.ExtraCount[0], nil, theme.Purple, st.Extra[0])
				for seq := 0; seq < 5; seq++ {
					dc.renderBoardSlot(st, 0, duel.LocSZone, seq, "S/T")
				}
				dc.renderPileZone("DECK", st.DeckCount[0], nil, theme.AccentFrost, nil)
			})

			// Floating Action Ribbon
			dc.renderActionRibbon(st)

			// Player Hand Fan
			dc.renderPlayerHand(st)
		})

		// Layer 3.5: Non-blocking Revealed Cards Banner (MSG_CONFIRM_CARDS / DECKTOP / EXTRATOP)
		if len(st.RevealedCards) > 0 {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(46),
				s.Left(0),
				s.Right(0),
				s.Align(s.Center),
			).PassThrough(true).Children(func() {
				ui.Row().Style(
					s.Background(s.RGBA(12, 16, 28, 0.95)),
					s.BorderWidth(1.5),
					s.BorderColor(theme.MillenniumGold),
					s.Radius(10),
					s.Padding(8, 14),
					s.Gap(10),
					s.Align(s.Center),
				).Children(func() {
					ui.Text(st.RevealedTitle).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					for i, code := range st.RevealedCards {
						if i >= 6 {
							ui.Text(fmt.Sprintf("+%d", len(st.RevealedCards)-6)).Style(s.FontSize(11), s.TextColor(theme.TextMuted))
							break
						}
						cCode := code
						ui.Box().Style(
							s.Width(42), s.Height(60), s.Radius(4), s.Overflow(s.Clip),
							s.BorderWidth(1), s.BorderColor(theme.BorderGold), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: cCode})
						}).Children(func() {
							ui.Image(dc.App.Art.Get(cCode)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
						})
					}
					ui.Button("×").Style(s.Padding(2, 8), s.FontSize(12)).OnClick(func() {
						st.RevealedCards = nil
						st.RevealedTitle = ""
						dc.bump()
					})
				})
			})
		}

		// Layer 4: Shadowverse: Worlds Beyond 60fps GPU VFX Overlay (100% click-through)
		if dc.FX != nil {
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				dc.FX.Paint(p, r)
			})
		}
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
	disabledZone := st.IsZoneDisabled(con, loc, seq)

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
	if disabledZone {
		border = s.RGBA(226, 84, 100, 0.72)
		bg = s.RGBA(46, 12, 18, 0.72)
		bw = 1.5
	} else if selectablePlace {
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
		s.Height(92),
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
			if disabledZone {
				txt = "✕ LOCKED"
				fg = theme.DuelCrimson
			} else if selectablePlace {
				txt = "PLACE"
				fg = theme.DuelEmerald
			}
			ui.Text(txt).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg))
			return
		}

		bm := dc.App.Art.CardBack()
		if card.IsFaceUp() && card.Code != 0 {
			bm = dc.App.Art.Get(card.Code)
		}
		w, h := float32(60), float32(84)
		if card.IsDefense() {
			w, h = 84, 58
		}
		ui.Box().Style(s.Width(w), s.Height(h), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})

		if loc == duel.LocMZone && card.IsFaceUp() && card.Code != 0 {
			statStr := fmt.Sprintf("%d/%d", card.ATK, card.DEF)
			statColor := theme.DuelCyan
			if card.IsDefense() {
				statColor = theme.MillenniumGold
			}
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Bottom(2),
				s.Background(s.RGBA(10, 14, 24, 0.90)),
				s.Radius(4),
				s.Padding(1, 5),
			).Children(func() {
				ui.Text(statStr).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(statColor), s.SingleLine(true))
			})
		}

		// Overlay material & Counter badges
		if len(card.Overlays) > 0 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(2),
				s.Background(s.RGBA(32, 18, 56, 0.92)), s.Radius(4), s.Padding(1, 4),
			).Children(func() {
				ui.Text(fmt.Sprintf("X:%d", len(card.Overlays))).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelViolet))
			})
		} else if card.Counters > 0 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(2),
				s.Background(s.RGBA(38, 28, 12, 0.92)), s.Radius(4), s.Padding(1, 4),
			).Children(func() {
				ui.Text(fmt.Sprintf("C:%d", card.Counters)).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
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

func (dc *DuelController) renderPileZone(label string, count int, top *duel.FieldCard, accent s.Color, pile []*duel.FieldCard) {
	ui.Box().Style(
		s.Width(72),
		s.Height(92),
		s.Radius(6),
		s.Background(s.RGBA(18, 24, 36, 0.55)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(55, 70, 96, 0.45)),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.MillenniumGold)),
	).OnClick(func() {
		if top != nil {
			dc.SelectedCard.Set(top)
		}
		if len(pile) > 0 {
			dc.PileModalTitle.Set(fmt.Sprintf("%s (%d)", label, len(pile)))
			dc.PileModalCards.Set(pile)
			dc.PileModalOpen.Set(true)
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
		s.Height(110),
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
			h := float32(100)
			if selected {
				border = theme.MillenniumGoldBright
				h = 110
			} else if len(actions) > 0 {
				border = theme.MillenniumGold
				h = 107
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
							s.TextColor(theme.MillenniumGoldBright),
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
		s.Width(295),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.BgGlass),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(s.RGBA(229, 188, 97, 0.22)),
		s.Padding(12),
		s.Gap(10),
	).Children(func() {
		// Selected Card Inspector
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
							ui.Text(card.StatSummary()).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						} else {
							ui.Text(card.PrimaryKind()).Style(s.FontSize(11.5), s.TextColor(frameC))
						}
					})
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(130)).Children(func() {
					_, eff := card.SplitDescription()
					ui.Text(eff).Style(s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(theme.TextSecondary))
				})
				if fc != nil && len(fc.Overlays) > 0 {
					ovCodes := append([]uint32(nil), fc.Overlays...)
					ui.Button(fmt.Sprintf("Xyz Materials (%d)", len(ovCodes))).Style(s.Width(s.Fill), s.Padding(4, 8), s.FontSize(11)).OnClick(func() {
						var mats []*duel.FieldCard
						for i, c := range ovCodes {
							mats = append(mats, &duel.FieldCard{Code: c, Con: fc.Con, Loc: duel.LocOverlay, Seq: i, Pos: duel.PosFaceUpAttack})
						}
						dc.PileModalTitle.Set(fmt.Sprintf("Xyz Materials · %s", card.Name))
						dc.PileModalCards.Set(mats)
						dc.PileModalOpen.Set(true)
					})
				}
			})
			ui.Divider()
		})

		// Log / Chat Switcher
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			for _, tab := range []struct {
				id, label string
			}{{"log", "LOG"}, {"chat", "CHAT"}} {
				tb := tab
				ui.Dynamic(func() {
					active := dc.RailTab.Get() == tb.id
					col := theme.TextDim
					if active {
						col = theme.MillenniumGoldBright
					}
					ui.Text(tb.label).Style(
						s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(col), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						dc.RailTab.Set(tb.id)
					})
				})
			}
		})

		ui.Dynamic(func() {
			if dc.RailTab.Get() == "chat" {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.MinHeight(0)).Children(func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							if len(st.Chat) == 0 {
								ui.Text("No messages").Style(s.FontSize(11.5), s.TextColor(theme.TextDim))
								return
							}
							for _, m := range st.Chat {
								ui.Text(m.Sender+": "+m.Text).Style(s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(theme.TextPrimary))
							}
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.TextInput(dc.ChatInput).Placeholder("Chat...").Style(s.Grow(1))
						ui.Button("Send").Style(s.Padding(5, 10), s.FontSize(11)).OnClick(func() {
							txt := strings.TrimSpace(dc.ChatInput.Get())
							if txt != "" && dc.Session != nil {
								dc.ChatInput.Set("")
								dc.Session.SendChat(txt)
							}
						})
					})
				})
				return
			}

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
					start := 0
					if len(st.Log) > 40 {
						start = len(st.Log) - 40
					}
					for _, line := range st.Log[start:] {
						c := theme.TextSecondary
						if len(line) > 0 && line[0] == 0xe2 { // "── Turn ..."
							c = theme.MillenniumGold
						} else if strings.HasPrefix(line, "CL") {
							c = theme.DuelViolet
						}
						ui.Text(line).Style(s.FontSize(11), s.LineHeight(1.35), s.TextColor(c))
					}
				})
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
		s.Background(s.RGBA(8, 11, 18, 0.72)),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Column().Style(
			s.Width(560),
			s.MaxHeight(640),
			s.Background(theme.BgSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.MillenniumGold),
			s.Radius(12),
			s.Padding(22),
			s.Gap(14),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(pr.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.TextAlign(s.Center))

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
							s.Width(96), s.Background(theme.BgElevated), s.BorderWidth(1), s.BorderColor(theme.MillenniumGold),
							s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.Session.SendInt(int32(c.Index))
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(74), s.Height(108), s.Radius(4))
							ui.Text("Activate").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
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
							bCol = theme.DuelEmerald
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

			case duel.PromptSelectUnselect:
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, ch := range pr.Cards {
						c := ch
						bCol := theme.BorderDefault
						lbl := "Select"
						if c.Selected {
							bCol = theme.DuelEmerald
							lbl = "Selected"
						}
						ui.Column().Style(
							s.Width(88), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
							s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.Session.SendUnselectCard(c.Index, false)
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(72), s.Height(104), s.Radius(4))
							ui.Text(lbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(bCol))
						})
					}
				})
				if pr.Cancelable {
					ui.PrimaryButton("Finish / Cancel").OnClick(func() {
						dc.Session.SendUnselectCard(0, true)
					})
				}

			case duel.PromptSelectSum:
				curSum := uint32(0)
				for _, ch := range pr.Cards {
					if st.SelectedIdxs[ch.Index] {
						curSum += ch.Value
					}
				}
				ui.Text(fmt.Sprintf("Current Sum: %d / %d", curSum, pr.TargetSum)).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelCyan))
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, ch := range pr.Cards {
						c := ch
						picked := st.SelectedIdxs[c.Index]
						bCol := theme.BorderDefault
						if picked {
							bCol = theme.MillenniumGold
						}
						ui.Column().Style(
							s.Width(88), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
							s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if c.Selected {
								return // must-select material
							}
							if st.SelectedIdxs[c.Index] {
								delete(st.SelectedIdxs, c.Index)
							} else {
								st.SelectedIdxs[c.Index] = true
							}
							dc.bump()
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(72), s.Height(102), s.Radius(4))
							ui.Text(fmt.Sprintf("Lv %d", c.Value)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						})
					}
				})
				ui.PrimaryButton("Confirm Materials").OnClick(func() {
					var idxs []int
					for _, ch := range pr.Cards {
						if st.SelectedIdxs[ch.Index] {
							idxs = append(idxs, ch.Index)
						}
					}
					dc.Session.SendCardSelection(idxs, false)
				})

			case duel.PromptSelectCounter:
				used := 0
				for _, v := range dc.CounterAlloc {
					used += v
				}
				ui.Text(fmt.Sprintf("Removed: %d / %d", used, pr.TargetSum)).Style(s.FontSize(12.5), s.TextColor(theme.MillenniumGold))
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, ch := range pr.Cards {
						c := ch
						cur := dc.CounterAlloc[c.Index]
						ui.Column().Style(
							s.Width(92), s.Background(theme.BgElevated), s.BorderWidth(1.5), s.BorderColor(theme.BorderGold),
							s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if uint32(used) < pr.TargetSum && uint32(cur) < c.Value {
								dc.CounterAlloc[c.Index] = cur + 1
							} else {
								dc.CounterAlloc[c.Index] = 0
							}
							dc.bump()
						}).Children(func() {
							ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(72), s.Height(102), s.Radius(4))
							ui.Text(fmt.Sprintf("%d / %d", cur, c.Value)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						})
					}
				})
				if uint32(used) == pr.TargetSum {
					ui.PrimaryButton("Confirm Counters").OnClick(func() {
						counts := make([]uint16, len(pr.Cards))
						for i, ch := range pr.Cards {
							counts[i] = uint16(dc.CounterAlloc[ch.Index])
						}
						dc.CounterAlloc = map[int]int{}
						dc.Session.SendCounterSelection(counts)
					})
				}

			case duel.PromptRPS:
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.PrimaryButton("Rock").Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(2) })
					ui.PrimaryButton("Paper").Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(3) })
					ui.PrimaryButton("Scissors").Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(1) })
				})

			case duel.PromptSelectTP:
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.PrimaryButton("Go First").Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(true) })
					ui.Button("Go Second").Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(false) })
				})

			case duel.PromptAnnounceAttrib:
				attrs := []struct {
					bit  uint64
					name string
				}{
					{0x01, "EARTH"}, {0x02, "WATER"}, {0x04, "FIRE"},
					{0x08, "WIND"}, {0x10, "LIGHT"}, {0x20, "DARK"}, {0x40, "DIVINE"},
				}
				ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.Center)).Children(func() {
					for _, a := range attrs {
						if pr.AvailMask&a.bit == 0 {
							continue
						}
						bit := a.bit
						ui.PrimaryButton(a.name).OnClick(func() { dc.Session.SendInt(int32(bit)) })
					}
				})

			case duel.PromptAnnounceRace:
				races := data.AllRaces()[1:] // skip "All"
				ui.Row().Style(s.Wrap(true), s.Gap(6), s.Justify(s.Center)).Children(func() {
					for i, name := range races {
						bit := uint64(1) << uint(i)
						if pr.AvailMask&bit == 0 {
							continue
						}
						b := bit
						ui.Button(name).Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
							dc.Session.SendInt(int32(b))
						})
					}
				})

			case duel.PromptAnnounceNumber:
				ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.Center)).Children(func() {
					for i, num := range pr.Options {
						idx := i
						ui.PrimaryButton(fmt.Sprintf("%d", num)).Style(s.Padding(6, 14)).OnClick(func() {
							dc.Session.SendInt(int32(idx))
						})
					}
				})

			case duel.PromptAnnounceCard:
				ui.TextInput(dc.AnnounceQuery).Placeholder("Type card name...").Style(s.Width(s.Fill))
				ui.Dynamic(func() {
					db := dc.App.GetDB()
					if db == nil {
						return
					}
					matches := db.Filter(data.SearchFilter{Query: dc.AnnounceQuery.Get(), SortBy: "Name", LimitOnly: -1, Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1}, 12)
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(240)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							for _, c := range matches {
								card := c
								ui.Row().Style(
									s.Width(s.Fill), s.Padding(6, 10), s.Radius(6),
									s.Background(theme.BgElevated), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.BgHover)),
								).OnClick(func() {
									dc.AnnounceQuery.Set("")
									dc.Session.SendInt(int32(card.ID))
								}).Children(func() {
									ui.Text(card.Name).Style(s.FontSize(12.5), s.TextColor(theme.TextPrimary))
								})
							}
						})
					})
				})

			case duel.PromptSortCard, duel.PromptSortChain:
				ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
					for _, c := range pr.Cards {
						choice := c
						orderPos := -1
						for pos, idx := range dc.SortOrder {
							if idx == choice.Index {
								orderPos = pos + 1
								break
							}
						}
						border := theme.BorderSubtle
						if orderPos > 0 {
							border = theme.MillenniumGoldBright
						}
						ui.Column().Style(
							s.Width(104), s.Padding(6), s.Radius(8),
							s.Background(theme.BgElevated), s.BorderWidth(1.5), s.BorderColor(border),
							s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: choice.Code})
							if orderPos > 0 {
								next := dc.SortOrder[:0]
								for _, idx := range dc.SortOrder {
									if idx != choice.Index {
										next = append(next, idx)
									}
								}
								dc.SortOrder = next
							} else {
								dc.SortOrder = append(dc.SortOrder, choice.Index)
							}
							dc.bump()
						}).Children(func() {
							ui.Image(dc.App.Art.Get(choice.Code)).Fit(ui.Cover).Style(s.Width(72), s.Height(104), s.Radius(4))
							lbl := "Pick"
							if orderPos > 0 {
								lbl = fmt.Sprintf("#%d", orderPos)
							}
							ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						})
					}
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Button("Auto Order").OnClick(func() {
						dc.SortOrder = nil
						dc.Session.SendSortSelection(nil, true)
					})
					if len(dc.SortOrder) == len(pr.Cards) && len(pr.Cards) > 0 {
						ui.PrimaryButton("Confirm Order").OnClick(func() {
							ord := append([]int(nil), dc.SortOrder...)
							dc.SortOrder = nil
							dc.Session.SendSortSelection(ord, false)
						})
					}
				})

			case duel.PromptGameOver:
				ui.Row().Style(s.Gap(10)).Children(func() {
					if dc.Session != nil && len(dc.Session.Recorded) > 4 && dc.Session.Mode != "replay" {
						ui.Button("Save Replay").OnClick(func() {
							dc.SaveReplayName.Set("Duel_" + time.Now().Format("20060102_150405"))
							dc.SaveReplayOpen.Set(true)
						})
					}
					if dc.Session != nil && dc.Session.Mode == "puzzle" {
						ui.Button("Restart Puzzle").OnClick(func() { dc.Start(dc.LastConfig) })
					}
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
