package views

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// duelCardDrag carries the source card metadata while dragging a card onto the duel field.
type duelCardDrag struct {
	Con     int
	Loc     uint32
	Seq     int
	Code    uint32
	Actions []duel.ActionOption
}

// DuelController attaches a full vanilla-parity Duel Board & ocgcore/TCP/Replay/Puzzle session to App.
type DuelController struct {
	App              *App
	Session          *duel.Session
	startSeq         atomic.Uint64
	LastConfig       DuelLaunchConfig
	Version          *ui.Signal[int]
	SelectedCard     *ui.Signal[*duel.FieldCard]
	MenuCardKey      *ui.Signal[string] // "con:loc:seq" of card currently showing action buttons
	ConfirmSurrender *ui.Signal[bool]

	// Drag-to-field state & drop-target auto-placement
	DraggingCard        *ui.Signal[*duelCardDrag]
	DragHoverZone       *ui.Signal[*duel.ZoneRef]
	PendingDropZone     *duel.ZoneRef
	PendingAttackTarget *duel.ZoneRef
	lastRightClick      time.Time

	// Pile viewer & quick-search drawer (GY / Banished / Extra)
	PileModalOpen  *ui.Signal[bool]
	PileModalTitle *ui.Signal[string]
	PileModalCards *ui.Signal[[]*duel.FieldCard]
	PilePlayer     *ui.Signal[int]
	PileZone       *ui.Signal[duel.PileZone]
	PileQuery      *ui.Signal[string]
	PileType       *ui.Signal[string]

	// Side rail tab ("log", "lp", "tracker", or "chat"), log filter, + chat input
	RailTab         *ui.Signal[string]
	TrackerTab      *ui.Signal[string] // "my" or "opp"
	LogFilter       *ui.Signal[string] // "all", "chain", "summon", "lp"
	ChatInput       *ui.Signal[string]
	historyRecorded bool

	// Chain mode UI signal ("auto", "on", "off")
	ChainMode *ui.Signal[string]

	// Announce Card search input + multi-bit Announce mask + Counter allocation map + Sort order + Multi-zone Place selection
	AnnounceQuery  *ui.Signal[string]
	AnnounceMask   uint64
	CounterAlloc   map[int]int
	SortOrder      []int
	SelectedPlaces []duel.PlaceChoice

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
		DraggingCard:     ui.NewSignal[*duelCardDrag](nil),
		DragHoverZone:    ui.NewSignal[*duel.ZoneRef](nil),
		PileModalOpen:    ui.NewSignal(false),
		PileModalTitle:   ui.NewSignal(""),
		PileModalCards:   newSliceSignal([]*duel.FieldCard{}),
		PilePlayer:       ui.NewSignal(0),
		PileZone:         ui.NewSignal(duel.PileZoneGrave),
		PileQuery:        ui.NewSignal(""),
		PileType:         ui.NewSignal("ALL"),
		RailTab:          ui.NewSignal("log"),
		TrackerTab:       ui.NewSignal("my"),
		LogFilter:        ui.NewSignal("all"),
		ChatInput:        ui.NewSignal(""),
		ChainMode:        ui.NewSignal("auto"),
		AnnounceQuery:    ui.NewSignal(""),
		CounterAlloc:     map[int]int{},
		FX:               NewDuelFX(app.Art),
		SaveReplayOpen:   ui.NewSignal(false),
		SaveReplayName:   ui.NewSignal(""),
	}
	dc.FX.SetLangProvider(func() string { return app.SetUILang.Get() })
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
			st := dc.Session.State
			// Auto-place into the exact slot where the player dropped a dragged card.
			if dc.PendingDropZone != nil {
				pz := dc.PendingDropZone
				switch st.ActivePrompt.Kind {
				case duel.PromptSelectPlace:
					dc.PendingDropZone = nil
					if st.ActivePrompt.Min <= 1 && st.IsZoneSelectable(pz.Con, pz.Loc, pz.Seq) {
						dc.Session.SendPlaceSelection(pz.Con, pz.Loc, pz.Seq)
						return
					}
				case duel.PromptSelectPosition, duel.PromptSelectTribute, duel.PromptSelectCard, duel.PromptSelectSum:
					// Keep pending zone through intermediate summon position / material prompts.
				default:
					dc.PendingDropZone = nil
				}
			}
			// Auto-select the exact opponent monster when dragging an attacker onto it in Battle Phase.
			if dc.PendingAttackTarget != nil {
				pt := dc.PendingAttackTarget
				switch st.ActivePrompt.Kind {
				case duel.PromptSelectCard:
					dc.PendingAttackTarget = nil
					if st.ActivePrompt.Min == 1 && st.ActivePrompt.Max == 1 {
						for _, ch := range st.ActivePrompt.Cards {
							if ch.Con == pt.Con && ch.Loc == pt.Loc && ch.Seq == pt.Seq {
								dc.Session.SendCardSelection([]int{ch.Index}, false)
								return
							}
						}
					}
				default:
					dc.PendingAttackTarget = nil
				}
			}
			isLockedMode := dc.Session.Mode == "solo" || dc.Session.Mode == "online"
			dc.App.DuelActive.Set(isLockedMode && st.Winner < 0)
			dc.App.DuelSummary.Set(st.LastBanner)
			if dc.Session.Mode == "puzzle" && st.Winner == 0 && !dc.historyRecorded {
				dc.historyRecorded = true
				dc.App.MarkPuzzleSolved(dc.LastConfig.Puzzle.Path, dc.LastConfig.Puzzle.Name)
			} else if isLockedMode && (st.Winner == 0 || st.Winner == 1) && !dc.historyRecorded {
				dc.historyRecorded = true
				deckName := dc.App.SelectedDeck.Get()
				if dc.LastConfig.PlayerDeck != nil && dc.LastConfig.PlayerDeck.Name != "" {
					deckName = dc.LastConfig.PlayerDeck.Name
				}
				dc.App.RecordMatch(data.MatchRecord{
					Timestamp:  time.Now(),
					Mode:       dc.Session.Mode,
					DeckName:   deckName,
					Opponent:   st.PlayerNames[1],
					WentFirst:  st.LocalPlayer == 0,
					Won:        st.Winner == 0,
					Turns:      st.Turn,
					FinalLP0:   st.LP[0],
					FinalLP1:   st.LP[1],
					ReplayPath: dc.Session.LastSavedReplayPath,
				})
			}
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
	seq := dc.startSeq.Add(1)
	if dc.Session != nil {
		dc.Session.Close()
		dc.Session = nil
	}
	if dc.FX != nil {
		dc.FX.Clear()
	}
	dc.LastConfig = cfg
	dc.historyRecorded = false
	dc.LogFilter.Set("all")
	dc.MenuCardKey.Set("")
	dc.SelectedCard.Set(nil)
	dc.DraggingCard.Set(nil)
	dc.DragHoverZone.Set(nil)
	dc.PendingDropZone = nil
	dc.PendingAttackTarget = nil
	dc.ConfirmSurrender.Set(false)
	dc.PileModalOpen.Set(false)
	dc.SaveReplayOpen.Set(false)
	dc.AnnounceQuery.Set("")
	dc.AnnounceMask = 0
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
			db, cfg.Title, cfg.Host, cfg.Port, cfg.GameID, cfg.Pass,
			cfg.IsSrvPro, cfg.PlayerName, pDeck,
			dc.bump,
			cfg.CreateRoom,
			cfg.SrvProVersion,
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

	// Default: Local Native Solo Bot Duel via ocgcore64.dll + EDOPBot sidecar (or built-in AI fallback).
	var botDeck *data.Deck
	if cfg.BotMode == "deck" && cfg.BotDeckPath != "" {
		botDeck, _ = data.LoadDeck(cfg.BotDeckPath)
	}
	soloOpts := duel.SoloOptions{
		Title:        cfg.Title,
		PlayerName:   cfg.PlayerName,
		PlayerDeck:   pDeck,
		BotDeck:      botDeck,
		BotDeckPath:  cfg.BotDeckPath,
		BotArchetype: cfg.BotArchetype,
		Format:       cfg.Format,
		StartLP:      cfg.StartLP,
		GoFirstMode:  cfg.GoFirstMode,
		NoShuffle:    cfg.NoShuffle,
		BotEngine:    cfg.BotEngine,
		BotThinkMs:   cfg.BotThinkMs,
		AsyncPump:    dc.App.Dispatch != nil,
	}

	attachSolo := func(sess *duel.Session, err error) {
		if dc.startSeq.Load() != seq {
			if sess != nil {
				sess.Close()
			}
			return
		}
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

	// Start duel BGM immediately so music plays with zero wait during EDOPBot startup.
	if dc.App.Audio != nil {
		dc.App.Audio.PlayBGM(audio.BGMDuel)
	}
	// Launch EDOPBot asynchronously so sidecar startup & -autobuild never freeze the UI thread.
	if cfg.BotEngine != "builtin" && dc.App.Dispatch != nil {
		dc.App.SoloStatus.Set("Starting EDOPBot...")
		go func() {
			sess, err := duel.StartLocalSoloWithOptions(dc.App.Root, db, dc.App.DeckOpt, soloOpts, dc.bump)
			dc.App.Dispatch(func() {
				attachSolo(sess, err)
			})
		}()
		return
	}
	sess, err := duel.StartLocalSoloWithOptions(dc.App.Root, db, dc.App.DeckOpt, soloOpts, dc.bump)
	attachSolo(sess, err)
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
	dc.SelectedPlaces = nil
	dc.DraggingCard.Set(nil)
	dc.DragHoverZone.Set(nil)
	dc.PendingDropZone = nil
	dc.PendingAttackTarget = nil
	dc.SortOrder = nil
	dc.CounterAlloc = map[int]int{}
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
	ui.Dynamic(func() {
		dc.App.bindShortcut(data.ActionDuelChainCycle, func() {
			if dc.Session != nil && dc.Session.Mode != "replay" {
				dc.ChainMode.Set(dc.Session.CycleChainMode())
			}
		})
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
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if dc.PileModalOpen.Get() || dc.SaveReplayOpen.Get() {
			dc.PileModalOpen.Set(false)
			dc.SaveReplayOpen.Set(false)
			return
		}
		if dc.Session != nil && dc.Session.State != nil {
			dc.handleRightClickCancel(dc.Session.State)
		}
	})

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
			).OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerPress && e.Button == 1 {
					dc.handleRightClickCancel(st)
				}
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
					compact := dc.App.isCompact()
					// 1. Top Duel HUD (LP Bars + Turn/Phase Strip + Mode Controls)
					dc.renderTopHUD(st, compact)

					// 2. Main Area: Playmat + Right Inspector/Log/Chat Rail (desktop) OR Full-Width Playmat (390px)
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
						dc.renderArenaPlaymat(st, compact)
						if !compact {
							dc.renderDuelSideRail(st, false)
						}
					})
				})

				// 2.5. Compact-mode toggleable Inspector/Log sheet (390px)
				ui.Dynamic(func() {
					if !dc.App.isCompact() || !dc.App.DuelMobileSheet.Get() {
						return
					}
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Background(theme.ScrimOverlay),
						s.Padding(theme.Sp3),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Column().Style(
							s.Width(s.Fill), s.Height(s.Fill), s.MaxHeight(680),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
							s.Radius(8), s.Overflow(s.Clip),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(theme.Sp2, theme.Sp3),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Align(s.Center), s.Justify(s.SpaceBetween),
							).Children(func() {
								ui.Text("Card & Duel Log").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								ui.Button("Close").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									dc.App.DuelMobileSheet.Set(false)
								})
							})
							dc.renderDuelSideRail(st, true)
						})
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

// renderPileModal is implemented in duel_pile_drawer.go (Live GY / Banished / Extra Quick-Search Drawer).

func (dc *DuelController) renderTopHUD(st *duel.DuelState, compact bool) {
	mode := dc.Session.Mode
	if compact {
		// Compact 2-row flat mobile Duel HUD (390px) — zero clipping
		ui.Column().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Background(theme.ColorSurface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(theme.Sp2, theme.Sp2),
			s.Gap(theme.Sp2),
		).Children(func() {
			// Row 1: Player LP | Turn/Phase | Opponent LP
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				dc.renderLPBlock(st.PlayerNames[0], st.LP[0], st.StartLP, theme.ColorAccent, theme.ColorAccent, false, st.TurnPlayer == 0, true)
				turnNum := maxInt(st.Turn, 1)
				ui.Column().Style(s.Align(s.Center), s.Shrink(0), s.Gap(2)).Children(func() {
					ui.Text(fmt.Sprintf("T%d", turnNum)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Text(st.PhaseLabel()).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				})
				dc.renderLPBlock(st.PlayerNames[1], st.LP[1], st.StartLP, theme.ColorInk, theme.ColorInk, true, st.TurnPlayer == 1, true)
			})
			// Row 2: Phase advance + Log + Jukebox + Mute + Surrender/Exit
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
					if mode == "replay" {
						dc.renderReplayControls()
					} else {
						if st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanBP {
							ui.Button("BP").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
								dc.MenuCardKey.Set("")
								dc.Session.SendInt(6)
							})
						}
						if (st.ActivePrompt.Kind == duel.PromptIdleCmd && st.ActivePrompt.CanEP) ||
							(st.ActivePrompt.Kind == duel.PromptBattleCmd && st.ActivePrompt.CanEP) {
							ui.PrimaryButton("EP").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
								dc.MenuCardKey.Set("")
								if st.ActivePrompt.Kind == duel.PromptBattleCmd {
									dc.Session.SendInt(3)
								} else {
									dc.Session.SendInt(7)
								}
							})
						}
						ui.Button(dc.App.T("duel.log")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
							dc.App.DuelMobileSheet.Set(!dc.App.DuelMobileSheet.Get())
						})
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
					ui.Dynamic(func() {
						lbl3D := "3D"
						if !dc.App.SetField3D.Get() {
							lbl3D = "2D"
						}
						ui.Button(lbl3D).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
							dc.App.SetField3D.Set(!dc.App.SetField3D.Get())
							dc.App.saveSettings()
							dc.bump()
						})
					})
					ui.Button("Mat").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						go func() {
							if p, ok := data.PickImageFile("Select Custom Playmat", filepath.Join(dc.App.Root, "textures")); ok && p != "" {
								if dc.App.Art.SetCustomPlaymat(p) {
									dc.App.uiDo(func() {
										dc.App.SetCustomPlaymat.Set(p)
										dc.App.saveSettings()
										dc.bump()
									})
								}
							}
						}()
					})
					ui.Button(dc.App.T("nav.jukebox")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						dc.App.JukeboxOpen.Set(!dc.App.JukeboxOpen.Get())
					})
					if mode == "handtest" {
						ui.Button("Reset Hand").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
							cfg := dc.LastConfig
							dc.Start(cfg)
						})
					}
					if mode == "handtest" || mode == "puzzle" || mode == "replay" {
						ui.PrimaryButton(dc.App.T("duel.exit")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() { dc.Leave() })
					} else if st.Winner < 0 {
						ui.Button(dc.App.T("duel.surrender")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
							dc.ConfirmSurrender.Set(true)
						})
					} else {
						ui.PrimaryButton(dc.App.T("duel.leave")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() { dc.Leave() })
					}
				})
			})
		})
		return
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(56),
		s.Shrink(0),
		s.Background(theme.ColorSurface),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Padding(theme.Sp1, theme.Sp4),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.Sp3),
	).Children(func() {
		// Player 1 LP Gauge (flat Millennium Gold)
		dc.renderLPBlock(st.PlayerNames[0], st.LP[0], st.StartLP, theme.ColorAccent, theme.ColorAccent, false, st.TurnPlayer == 0, false)

		// Center Controls: Replay playback bar OR Turn + Phase Rail
		if mode == "replay" {
			dc.renderReplayControls()
		} else {
			dc.renderTurnPhaseRail(st)
		}

		// Right Controls: Opponent LP + Chain Mode + Mute + Mode Action
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
			dc.renderLPBlock(st.PlayerNames[1], st.LP[1], st.StartLP, theme.ColorInk, theme.ColorInk, true, st.TurnPlayer == 1, false)

			// Duel Chain Speed & Auto-Response Presets (Auto | On | Smart | Off)
			if mode != "replay" {
				ui.Dynamic(func() {
					_ = dc.App.SetUILang.Get()
					cm := dc.ChainMode.Get()
					if dc.App.isCompact() {
						lbl := dc.App.T("duel.chain_auto")
						col := theme.TextSecondary
						switch cm {
						case duel.ChainModeOn:
							lbl = dc.App.T("duel.chain_on")
							col = theme.MillenniumGoldBright
						case duel.ChainModeSmart:
							lbl = dc.App.T("duel.chain_smart")
							col = s.Hex("#3FA982")
						case duel.ChainModeOff:
							lbl = dc.App.T("duel.chain_off")
							col = s.Hex("#E06666")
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
						return
					}

					presets := []struct {
						id    string
						label string
						col   s.Color
					}{
						{duel.ChainModeAuto, dc.App.T("duel.chain_short_auto"), theme.ColorInk},
						{duel.ChainModeOn, dc.App.T("duel.chain_short_on"), theme.ColorAccent},
						{duel.ChainModeSmart, dc.App.T("duel.chain_short_smart"), s.Hex("#3FA982")},
						{duel.ChainModeOff, dc.App.T("duel.chain_short_off"), s.Hex("#E06666")},
					}
					ui.Row().Style(
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(2, 3),
						s.Gap(2),
						s.Align(s.Center),
					).Children(func() {
						for _, pr := range presets {
							item := pr
							active := cm == item.id
							bg := theme.ColorCanvas
							fg := theme.InkMuted
							bc := theme.ColorCanvas
							if active {
								bg = theme.ColorSurface
								fg = item.col
								bc = item.col
							}
							ui.Box().Style(
								s.Padding(3, 7),
								s.Radius(4),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								if dc.Session != nil {
									dc.ChainMode.Set(dc.Session.SetChainMode(item.id))
								}
							}).Children(func() {
								ui.Text(item.label).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(fg))
							})
						}
					})
				})
				ui.Dynamic(func() {
					lbl3D := "3D Field"
					if !dc.App.SetField3D.Get() {
						lbl3D = "2D Field"
					}
					ui.Button(lbl3D).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						dc.App.SetField3D.Set(!dc.App.SetField3D.Get())
						dc.App.saveSettings()
						dc.bump()
					})
				})
				ui.Button("Playmat").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
					go func() {
						if p, ok := data.PickImageFile("Select Custom Playmat", filepath.Join(dc.App.Root, "textures")); ok && p != "" {
							if dc.App.Art.SetCustomPlaymat(p) {
								dc.App.uiDo(func() {
									dc.App.SetCustomPlaymat.Set(p)
									dc.App.saveSettings()
									dc.bump()
								})
							}
						}
					}()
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

			// Quick GY / Banished / Extra Search Drawer button
			ui.Button(dc.App.T("pile.drawer_btn")).Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
				dc.openLivePile(0, duel.PileZoneGrave)
			})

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
				ui.Button(dc.App.T("duel.reset_hand")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
					dc.Start(dc.LastConfig)
				})
				ui.PrimaryButton(dc.App.T("nav.decks")).Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			case "puzzle":
				ui.Button(dc.App.T("duel.restart")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
					dc.Start(dc.LastConfig)
				})
				ui.Button(dc.App.T("duel.exit")).Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			case "replay":
				ui.PrimaryButton(dc.App.T("duel.exit")).Style(s.Padding(5, 11), s.FontSize(11.5)).OnClick(func() {
					dc.Leave()
				})
			default:
				if st.Winner < 0 {
					ui.Button(dc.App.T("duel.surrender")).Style(s.Padding(5, 11), s.FontSize(11.5)).OnClick(func() {
						dc.ConfirmSurrender.Set(true)
					})
				} else {
					ui.PrimaryButton(dc.App.T("duel.leave_duel")).Style(s.Padding(5, 12), s.FontSize(11.5)).OnClick(func() {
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
	playLbl := "⏸ " + dc.App.T("duel.pause")
	if sess.ReplayPaused {
		playLbl = "▶ " + dc.App.T("duel.play")
	}
	total := len(sess.ReplayFile.Packets)
	pct := float32(0)
	if total > 0 {
		pct = float32(sess.ReplayIdx) / float32(total)
		if pct > 1 {
			pct = 1
		}
	}
	ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Button("⏮").Style(s.Padding(4, 7), s.FontSize(11)).OnClick(func() {
				sess.ReplayRewindTurn()
			}).KeyShortcuts(0, ui.KeyLeft)
			ui.PrimaryButton(playLbl).Style(s.Padding(4, 10), s.FontSize(11)).OnClick(func() {
				sess.ReplayTogglePause()
			}).KeyShortcuts(0, ui.KeySpace)
			ui.Button(dc.App.T("duel.step")+" ⏭").Style(s.Padding(4, 8), s.FontSize(11)).OnClick(func() {
				sess.ReplayStep()
			}).KeyShortcuts(0, ui.KeyRight)
			ui.Button("⏩").Style(s.Padding(4, 7), s.FontSize(11)).OnClick(func() {
				sess.ReplayStepTurn()
			})
			if sess.ReplayFile != nil && len(sess.ReplayFile.Decks) > 0 && len(sess.ReplayFile.Decks[0].Main) > 0 {
				ui.Button("Practice Deck").Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
					rd := sess.ReplayFile.Decks[0]
					pDeck := &data.Deck{
						Name:  sess.ReplayFile.Name + " (P1)",
						Main:  append([]uint32(nil), rd.Main...),
						Extra: append([]uint32(nil), rd.Extra...),
					}
					dc.Start(DuelLaunchConfig{
						Mode:       "handtest",
						PlayerDeck: pDeck,
						StartLP:    int(sess.ReplayFile.StartLP),
						StartHand:  int(sess.ReplayFile.StartHand),
						MasterRule: "MR5",
					})
				})
			}
			speeds := []struct {
				val int
				lbl string
			}{{0, "0.5x"}, {1, "1x"}, {2, "2x"}, {4, "4x"}}
			for _, sp := range speeds {
				spd := sp.val
				if sess.ReplaySpeed == spd {
					ui.PrimaryButton(sp.lbl).Style(s.Padding(4, 7), s.FontSize(10.5)).OnClick(func() { sess.ReplaySetSpeed(spd) })
				} else {
					ui.Button(sp.lbl).Style(s.Padding(4, 7), s.FontSize(10.5)).OnClick(func() { sess.ReplaySetSpeed(spd) })
				}
			}
			ui.Button(dc.App.T("duel.restart")).Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
				sess.ReplayRestart()
			})
		})
		// Interactive Timeline Scrubber + Clickable Turn Markers
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			// 20-segment clickable scrubber bar (180px wide)
			ui.Row().Style(s.Width(180), s.Height(8), s.Radius(4), s.Background(theme.ColorCanvas), s.Overflow(s.Clip), s.Gap(0)).Children(func() {
				const segs = 20
				for i := 0; i < segs; i++ {
					segIdx := i
					filled := float32(segIdx+1)/float32(segs) <= pct || (segIdx == 0 && pct > 0)
					bg := theme.ColorCanvas
					if filled {
						bg = theme.ColorAccent
					}
					ui.Box().Style(
						s.Grow(1), s.Height(8), s.Background(bg),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.MillenniumGoldBright)),
					).OnClick(func() {
						if total > 0 {
							target := (segIdx * total) / segs
							if segIdx == segs-1 {
								target = total
							}
							sess.ReplayJumpTo(target)
						}
					})
				}
			})
			turnNum := 1
			if sess.State != nil && sess.State.Turn > 0 {
				turnNum = sess.State.Turn
			}
			ui.Text(fmt.Sprintf("%s · %d/%d", dc.App.Tf("duel.turn_fmt", turnNum), sess.ReplayIdx, total)).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
		})
		// Clickable Turn Marker chips (T1, T2, T3...)
		markers := sess.ReplayTurnMarkers()
		if len(markers) > 1 {
			curTurn := 1
			if sess.State != nil && sess.State.Turn > 0 {
				curTurn = sess.State.Turn
			}
			// Show up to 12 turn pills centered around the current turn
			startM := 0
			if len(markers) > 12 {
				startM = curTurn - 6
				if startM < 0 {
					startM = 0
				}
				if startM+12 > len(markers) {
					startM = len(markers) - 12
				}
			}
			endM := startM + 12
			if endM > len(markers) {
				endM = len(markers)
			}
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(3)).Children(func() {
				for _, m := range markers[startM:endM] {
					mk := m
					active := mk.Turn == curTurn
					bg := theme.ColorCanvas
					border := theme.ColorBorder
					fg := theme.InkMuted
					if active {
						bg = theme.AccentSubtle
						border = theme.ColorAccent
						fg = theme.ColorAccent
					} else if mk.Player == 0 {
						border = s.Hex("#3FA982").Alpha(0.55)
					} else {
						border = s.Hex("#E06666").Alpha(0.55)
					}
					ui.Box().Style(
						s.Padding(1, 5), s.Radius(4),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						sess.ReplayJumpTo(mk.PktIdx)
					}).Children(func() {
						ui.Text(fmt.Sprintf("T%d", mk.Turn)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg))
					})
				}
			})
		}
	})
}

func (dc *DuelController) renderTurnPhaseRail(st *duel.DuelState) {
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		turnNum := st.Turn
		if turnNum == 0 {
			turnNum = 1
		}
		turnTxt := dc.App.Tf("duel.turn_fmt", turnNum)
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

func (dc *DuelController) renderLPBlock(name string, lp, startLP int, c1, _ s.Color, alignRight, isActiveTurn, compact bool) {
	pct := float32(lp) / float32(maxInt(startLP, 1))
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	frameBorder := theme.ColorBorder
	if isActiveTurn {
		frameBorder = theme.ColorAccent
	}
	blockW := s.Width(200)
	lpSize := theme.TypeLG
	padV, padH := theme.Sp1, theme.Sp2
	if compact {
		blockW = s.Grow(1)
		lpSize = theme.TypeMD
	}
	ui.Column().Style(
		blockW,
		s.MinWidth(0),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(frameBorder),
		s.Radius(6),
		s.Padding(padV, padH),
		s.Gap(theme.Sp1),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
			if alignRight {
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(lpSize), s.FontWeight(s.Bold), s.TextColor(c1), s.Shrink(0))
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.SingleLine(true), s.TextAlign(s.End))
			} else {
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%d", lp)).Style(s.FontSize(lpSize), s.FontWeight(s.Bold), s.TextColor(c1), s.Shrink(0))
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(2.5)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, theme.ColorBorder, 2.5)
			if pct > 0 {
				fillW := r.W * pct
				fr := ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}
				if alignRight {
					fr.X = r.X + (r.W - fillW)
				}
				p.Fill(fr, c1, 2.5)
			}
		})
	})
}

func (dc *DuelController) renderArenaPlaymat(st *duel.DuelState, compact bool) {
	_ = dc.App.Art.Version.Get()
	field3D := dc.App.SetField3D.Get()

	rowGap := theme.Sp2
	outerPadV, outerPadH := theme.Sp2, theme.Sp3
	bridgeH := float32(84)
	bridgeMidW := float32(296)
	if compact {
		rowGap = theme.Sp1
		outerPadV, outerPadH = theme.Sp1, theme.Sp1
		bridgeH = 58
		bridgeMidW = 148
	}

	oppBackScale := float32(1.0)
	oppMonScale := float32(1.0)
	emzScale := float32(1.0)
	pMonScale := float32(1.0)
	pBackScale := float32(1.0)
	if field3D {
		oppBackScale = 0.80
		oppMonScale = 0.88
		emzScale = 0.94
		pMonScale = 1.00
		pBackScale = 1.06
		bridgeH *= emzScale
		bridgeMidW *= emzScale
	}

	ui.Box().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(theme.ColorCanvas),
		s.Overflow(s.Clip),
	).OnDragOver(func(v *duelCardDrag, over bool) {
		if !over {
			dc.DragHoverZone.Set(nil)
		}
	}).OnDrop(func(v *duelCardDrag, _ ui.Point) {
		dc.handleCardDrop(st, v, nil)
	}).Children(func() {
		// Layer 0: Arena Background Texture (when configured)
		if bgBM := dc.App.Art.Texture("bg.png"); bgBM != nil {
			ui.Image(bgBM).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.28))
		}

		// Layer 1: Restored EDOPro 3D Perspective Duel Field / Custom Playmat
		// Tightly framed to the centered 7-column duel board so perspective edges align with the zones.
		if field3D {
			matW := float32(760)
			matTopPad, matBotPad := float32(56), float32(82)
			if compact {
				matW = 450
				matTopPad, matBotPad = 38, 62
			}
			if mat3D := dc.App.Art.Playmat3D(); mat3D != nil {
				ui.Box().IgnoreInput(true).Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Align(s.Center), s.Justify(s.Center),
					s.Padding(matTopPad, theme.Sp2, matBotPad, theme.Sp2),
				).Children(func() {
					ui.Box().IgnoreInput(true).Style(s.Width(matW), s.MaxWidth(s.Fill), s.Height(s.Fill)).Children(func() {
						ui.Image(mat3D).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				})
			}
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				boardW := matW
				if boardW > r.W-16 {
					boardW = r.W - 16
				}
				boardLeft := r.X + (r.W-boardW)*0.5
				boardRight := boardLeft + boardW
				topY := r.Y + matTopPad + (r.H-matTopPad-matBotPad)*0.025
				botY := r.Y + matTopPad + (r.H-matTopPad-matBotPad)*0.960
				topInset := boardW * 0.115
				botInset := boardW * 0.012
				railCol := theme.ColorAccent.Alpha(0.32)
				// Clean 3D perspective tabletop rails + center EMZ duel divider
				p.Line(boardLeft+topInset, topY, boardLeft+botInset, botY, 1.5, railCol)
				p.Line(boardRight-topInset, topY, boardRight-botInset, botY, 1.5, railCol)
				midY := topY + (botY-topY)*0.48
				midInset := topInset + (botInset-topInset)*0.48
				p.Line(boardLeft+midInset+4, midY, boardRight-midInset-4, midY, 1.6, theme.ColorAccent.Alpha(0.45))
			})
		} else {
			if flatMat := dc.App.Art.Playmat(); flatMat != nil {
				ui.Image(flatMat).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.58))
			}
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				midY := r.Y + r.H*0.465
				p.Line(r.X+16, midY, r.X+r.W-16, midY, 1, theme.ColorBorder)
			})
		}

		// Layer 2: Playable Duel Zones & Hand
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(outerPadV, outerPadH),
			s.Gap(rowGap),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			// Visual Chain Stack Overlay (clickable art thumbnails, CL badges, Resolving/Negated state)
			if len(st.ChainStack) > 0 {
				ui.Row().Style(
					s.Background(theme.ColorSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorAccent),
					s.Radius(6),
					s.Padding(theme.Sp1, theme.Sp2),
					s.Gap(theme.Sp2),
					s.Align(s.Center),
					s.Wrap(true),
				).Children(func() {
					ui.Text(dc.App.T("duel.chain_title")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					// Display in reverse resolution order (highest CL resolves first)
					for i := len(st.ChainStack) - 1; i >= 0; i-- {
						cl := st.ChainStack[i]
						clCol := theme.ColorAccent
						if cl.Con == 1 {
							clCol = psctCondColor
						}
						borderCol := theme.ColorBorder
						if cl.Solving {
							borderCol = theme.ColorAccent
						} else if cl.Negated {
							borderCol = psctQuickColor
						}
						bgCol := theme.ColorCanvas
						if cl.Solving {
							bgCol = theme.AccentSubtle
						}
						ui.Row().Style(
							s.Background(bgCol),
							s.BorderWidth(1),
							s.BorderColor(borderCol),
							s.Radius(4),
							s.Padding(2, 6),
							s.Gap(5),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if cl.Code != 0 {
								dc.SelectedCard.Set(&duel.FieldCard{Code: cl.Code, Con: cl.Con})
							}
						}).Children(func() {
							if cl.Code != 0 {
								ui.Image(dc.App.Art.Get(cl.Code)).Fit(ui.Cover).Style(s.Width(18), s.Height(26), s.Radius(2), s.Shrink(0))
							}
							ui.Text(fmt.Sprintf("CL%d", cl.LinkNo)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(clCol))
							ui.Text(cl.Name).Style(s.FontSize(10.5), s.TextColor(theme.ColorInk), s.MaxLines(1))
							if cl.Negated {
								renderSmallPill(dc.App.T("duel.chain_negated"), psctQuickColor, psctQuickColor.Alpha(0.16), psctQuickColor.Alpha(0.6))
							} else if cl.Solving {
								renderSmallPill(dc.App.T("duel.chain_resolving"), theme.ColorAccent, theme.AccentSubtle, theme.AccentBorder)
							} else if cl.Solved {
								renderSmallPill(dc.App.T("duel.chain_done"), theme.InkMuted, theme.ColorSurface, theme.ColorBorder)
							}
						})
					}
				})
			}

			// Live Lethal & Board ATK Pill (shown when player controls Attack-position monsters)
			if lethal := duel.ComputeBoardLethal(st); lethal.AttackerCount > 0 && st.LP[1] > 0 {
				lCol := theme.ColorAccent
				lLabel := fmt.Sprintf("ATK %d (%d) · -%d", lethal.TotalATK, lethal.AttackerCount, lethal.DamageShortage)
				if lethal.HasOpenLethal {
					lCol = s.Hex("#3FA982")
					lLabel = fmt.Sprintf("LETHAL %d ≥ %d", lethal.TotalATK, lethal.OppLP)
				} else if lethal.HasRawLethal {
					lCol = s.Hex("#E5BC61")
					lLabel = fmt.Sprintf("ATK %d ≥ %d (%d Blk)", lethal.TotalATK, lethal.OppLP, lethal.OppMonsters)
				}
				renderSmallPill(lLabel, lCol, lCol.Alpha(0.14), lCol.Alpha(0.5))
			} else if dc.Session.Mode == "puzzle" && st.HintBanner != "" {
				firstLine := strings.Split(st.HintBanner, "\n")[0]
				ui.Box().Style(
					s.Background(theme.ColorSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorAccent),
					s.Radius(6),
					s.Padding(theme.Sp1, theme.Sp3),
				).Children(func() {
					ui.Text(firstLine).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent), s.SingleLine(true))
				})
			}

			// Opponent Hand Strip
			oppCardW, oppCardH := float32(28), float32(40)
			if compact {
				oppCardW, oppCardH = 22, 32
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Sp1), s.Height(oppCardH+2), s.Shrink(0)).Children(func() {
				showN := len(st.Hand[1])
				if showN > 8 {
					showN = 8
				}
				for i := 0; i < showN; i++ {
					ui.Box().Style(
						s.Width(oppCardW), s.Height(oppCardH), s.Radius(3), s.Overflow(s.Clip),
						s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					).Children(func() {
						ui.Image(dc.App.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
				if len(st.Hand[1]) > 0 {
					ui.Text(fmt.Sprintf("%d", len(st.Hand[1]))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.Padding(0, 0, 0, theme.Sp1))
				}
			})

			// Opponent Backrow (Deck | S4..S0 | Field)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(rowGap*oppBackScale)).Children(func() {
				dc.renderPileZoneScaled("DECK", st.DeckCount[1], nil, theme.InkSecondary, nil, 1, "", compact, oppBackScale, field3D)
				for seq := 4; seq >= 0; seq-- {
					dc.renderBoardSlotScaled(st, 1, duel.LocSZone, seq, "S/T", compact, oppBackScale, field3D)
				}
				dc.renderBoardSlotScaled(st, 1, duel.LocSZone, 5, "FLD", compact, oppBackScale, field3D)
			})

			// Opponent Monster Row (Extra | M4..M0 | GY)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(rowGap*oppMonScale)).Children(func() {
				dc.renderPileZoneScaled("EX", st.ExtraCount[1], nil, theme.ColorAccent, st.Extra[1], 1, duel.PileZoneExtra, compact, oppMonScale, field3D)
				for seq := 4; seq >= 0; seq-- {
					dc.renderBoardSlotScaled(st, 1, duel.LocMZone, seq, "MON", compact, oppMonScale, field3D)
				}
				dc.renderPileZoneScaled("GY", len(st.Grave[1]), topCard(st.Grave[1]), theme.InkSecondary, st.Grave[1], 1, duel.PileZoneGrave, compact, oppMonScale, field3D)
			})

			// Center EMZ Bridge (Left EMZ = P0 M5 / Opp M6, Right EMZ = P0 M6 / Opp M5)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(rowGap*emzScale), s.Height(bridgeH)).Children(func() {
				dc.renderPileZoneScaled("BAN", len(st.Removed[1]), topCard(st.Removed[1]), theme.InkMuted, st.Removed[1], 1, duel.PileZoneRemoved, compact, emzScale, field3D)
				dc.renderEMZSlotScaled(st, true, compact, emzScale, field3D)
				ui.Box().Style(s.Width(bridgeMidW), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					if st.ActivePrompt.Kind == duel.PromptSelectPlace {
						rem := st.ActivePrompt.Min - len(dc.SelectedPlaces)
						if rem < 1 {
							rem = 1
						}
						txt := "Click a glowing PLACE zone"
						if st.ActivePrompt.Min > 1 {
							txt = fmt.Sprintf("Select %d PLACE zones", rem)
						}
						ui.Row().Style(
							s.Background(theme.ColorSurface),
							s.BorderWidth(1), s.BorderColor(theme.ColorAccent),
							s.Radius(6), s.Padding(3, 8), s.Gap(6), s.Align(s.Center),
						).Children(func() {
							ui.Text(txt).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Box().Style(
								s.Padding(2, 6), s.Radius(4),
								s.Background(theme.AccentSubtle), s.BorderWidth(1), s.BorderColor(theme.ColorAccent),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								dc.autoPickPlace(st)
							}).Children(func() {
								ui.Text("Auto").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							})
						})
					} else if len(dc.SelectedPlaces) > 0 {
						dc.SelectedPlaces = nil
					}
				})
				dc.renderEMZSlotScaled(st, false, compact, emzScale, field3D)
				dc.renderPileZoneScaled("BAN", len(st.Removed[0]), topCard(st.Removed[0]), theme.ColorAccent, st.Removed[0], 0, duel.PileZoneRemoved, compact, emzScale, field3D)
			})

			// Player Monster Row (Field | M0..M4 | GY)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(rowGap*pMonScale)).Children(func() {
				dc.renderBoardSlotScaled(st, 0, duel.LocSZone, 5, "FLD", compact, pMonScale, field3D)
				for seq := 0; seq < 5; seq++ {
					dc.renderBoardSlotScaled(st, 0, duel.LocMZone, seq, "MON", compact, pMonScale, field3D)
				}
				dc.renderPileZoneScaled("GY", len(st.Grave[0]), topCard(st.Grave[0]), theme.ColorAccent, st.Grave[0], 0, duel.PileZoneGrave, compact, pMonScale, field3D)
			})

			// Player Backrow (Extra | S0..S4 | Deck)
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(rowGap*pBackScale)).Children(func() {
				dc.renderPileZoneScaled("EX", st.ExtraCount[0], nil, theme.ColorAccent, st.Extra[0], 0, duel.PileZoneExtra, compact, pBackScale, field3D)
				for seq := 0; seq < 5; seq++ {
					dc.renderBoardSlotScaled(st, 0, duel.LocSZone, seq, "S/T", compact, pBackScale, field3D)
				}
				dc.renderPileZoneScaled("DECK", st.DeckCount[0], nil, theme.InkSecondary, nil, 0, "", compact, pBackScale, field3D)
			})

			// Floating Action Ribbon
			dc.renderActionRibbon(st)

			// Player Hand Fan
			dc.renderPlayerHand(st, compact)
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

		// Layer 4: Shadowverse: Worlds Beyond 60fps GPU VFX + Movement/Target/Drag Arrows (100% click-through)
		if dc.FX != nil {
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				var dragFrom, dragTo *duel.ZoneRef
				if d := dc.DraggingCard.Get(); d != nil {
					dragFrom = &duel.ZoneRef{Con: d.Con, Loc: d.Loc, Seq: d.Seq}
					dragTo = dc.DragHoverZone.Get()
				}
				dc.FX.PaintOverlay(p, r, st, dragFrom, dragTo)
			})
		}
	})
}

// renderEMZSlot renders one shared Extra Monster Zone, mirroring opponent occupancy
// (Left EMZ = Player M5 / Opponent M6; Right EMZ = Player M6 / Opponent M5).
func (dc *DuelController) renderEMZSlot(st *duel.DuelState, leftSlot bool, compact bool) {
	dc.renderEMZSlotScaled(st, leftSlot, compact, 1.0, false)
}

func (dc *DuelController) renderEMZSlotScaled(st *duel.DuelState, leftSlot bool, compact bool, scale float32, field3D bool) {
	pSeq, oppSeq := 5, 6
	if !leftSlot {
		pSeq, oppSeq = 6, 5
	}
	con, seq := 0, pSeq
	// Show opponent's EMZ occupant if present; otherwise if opponent's EMZ bit is the selectable/disabled one, route clicks there.
	if st.MZone[1][oppSeq] != nil {
		con, seq = 1, oppSeq
	} else if st.MZone[0][pSeq] == nil {
		if !st.IsZoneSelectable(0, duel.LocMZone, pSeq) && st.IsZoneSelectable(1, duel.LocMZone, oppSeq) {
			con, seq = 1, oppSeq
		} else if !st.IsZoneDisabled(0, duel.LocMZone, pSeq) && st.IsZoneDisabled(1, duel.LocMZone, oppSeq) {
			con, seq = 1, oppSeq
		}
	}
	dc.renderBoardSlotScaled(st, con, duel.LocMZone, seq, "EMZ", compact, scale, field3D)
}

func (dc *DuelController) placePickIndex(con int, loc uint32, seq int) int {
	for i, ch := range dc.SelectedPlaces {
		if ch.Con == con && ch.Loc == loc && ch.Seq == seq {
			return i
		}
	}
	return -1
}

func (dc *DuelController) handlePlaceClick(st *duel.DuelState, con int, loc uint32, seq int) {
	need := st.ActivePrompt.Min
	if need <= 1 {
		dc.SelectedPlaces = nil
		dc.Session.SendPlaceSelection(con, loc, seq)
		return
	}
	if idx := dc.placePickIndex(con, loc, seq); idx >= 0 {
		dc.SelectedPlaces = append(dc.SelectedPlaces[:idx], dc.SelectedPlaces[idx+1:]...)
		dc.bump()
		return
	}
	dc.SelectedPlaces = append(dc.SelectedPlaces, duel.PlaceChoice{Con: con, Loc: loc, Seq: seq})
	if len(dc.SelectedPlaces) >= need {
		choices := append([]duel.PlaceChoice(nil), dc.SelectedPlaces[:need]...)
		dc.SelectedPlaces = nil
		dc.Session.SendPlaceSelections(choices)
		return
	}
	dc.bump()
}

func (dc *DuelController) autoPickPlace(st *duel.DuelState) {
	if st == nil || st.ActivePrompt.Kind != duel.PromptSelectPlace || dc.Session == nil {
		return
	}
	need := st.ActivePrompt.Min
	if need < 1 {
		need = 1
	}
	mask := st.ActivePrompt.PlaceMask
	var choices []duel.PlaceChoice
	// Prefer center-outward monster zones (2, 1, 3, 0, 4, 5, 6), then S/T zones.
	for _, con := range []int{0, 1} {
		base := 0
		if con == 1 {
			base = 16
		}
		for _, seq := range []int{2, 1, 3, 0, 4, 5, 6} {
			if len(choices) >= need {
				break
			}
			if mask&(1<<uint(base+seq)) != 0 {
				choices = append(choices, duel.PlaceChoice{Con: con, Loc: duel.LocMZone, Seq: seq})
			}
		}
		for seq := 0; seq < 8 && len(choices) < need; seq++ {
			if mask&(1<<uint(base+8+seq)) != 0 {
				choices = append(choices, duel.PlaceChoice{Con: con, Loc: duel.LocSZone, Seq: seq})
			}
		}
	}
	if len(choices) > 0 {
		dc.SelectedPlaces = nil
		dc.Session.SendPlaceSelections(choices)
	}
}

func (dc *DuelController) renderBoardSlot(st *duel.DuelState, con int, loc uint32, seq int, label string, compact bool) {
	dc.renderBoardSlotScaled(st, con, loc, seq, label, compact, 1.0, false)
}

func (dc *DuelController) renderBoardSlotScaled(st *duel.DuelState, con int, loc uint32, seq int, label string, compact bool, scale float32, field3D bool) {
	if scale <= 0 {
		scale = 1.0
	}
	var card *duel.FieldCard
	if loc == duel.LocMZone && seq < len(st.MZone[con]) {
		card = st.MZone[con][seq]
	} else if loc == duel.LocSZone && seq < len(st.SZone[con]) {
		card = st.SZone[con][seq]
	}
	actions := st.ActionsForCard(con, loc, seq)
	selectablePlace := st.IsZoneSelectable(con, loc, seq)
	placePickedIdx := -1
	if selectablePlace && st.ActivePrompt.Kind == duel.PromptSelectPlace {
		placePickedIdx = dc.placePickIndex(con, loc, seq)
	}
	disabledZone := st.IsZoneDisabled(con, loc, seq)
	targetedCard := card != nil && st.IsCardTargeted(con, loc, seq)
	drag := dc.DraggingCard.Get()
	dragValid := drag != nil && canDropOnSlot(st, drag, con, loc, seq, card != nil)
	hoverZone := dc.DragHoverZone.Get()
	dragHovered := dragValid && hoverZone != nil && hoverZone.Con == con && hoverZone.Loc == loc && hoverZone.Seq == seq

	border := theme.ColorBorder
	bg := theme.ColorSurface
	if field3D && card == nil {
		bg = theme.ColorSurface.Alpha(0.54)
		border = theme.ColorAccent.Alpha(0.32)
	}
	bw := float32(1)
	if dragHovered {
		if con == 1 {
			border = theme.DuelCrimson
			bg = s.RGBA(110, 24, 38, 0.45)
		} else {
			border = theme.DuelEmerald
			bg = s.RGBA(18, 76, 54, 0.48)
		}
		bw = 2.5
	} else if dragValid {
		border = theme.DuelEmerald.Alpha(0.75)
		bg = s.RGBA(16, 56, 44, 0.25)
		bw = 1.5
	} else if disabledZone {
		border = theme.InkMuted
		bg = theme.ColorCanvas
	} else if placePickedIdx >= 0 {
		border = theme.DuelEmerald
		bg = s.RGBA(16, 68, 48, 0.45)
		bw = 2
	} else if targetedCard {
		border = theme.DuelCrimson
		bg = s.RGBA(90, 22, 32, 0.35)
		bw = 2
	} else if selectablePlace || len(actions) > 0 {
		border = theme.ColorAccent
		bg = theme.AccentSubtle
		bw = 1.5
	} else if card != nil {
		border = theme.AccentBorder
	}

	slotW, slotH := float32(92)*scale, float32(90)*scale
	if label == "FLD" {
		slotW = 72 * scale // match DECK/EX/GY outer column width for exact 7-column alignment
	}
	if compact {
		slotW, slotH = 48*scale, 58*scale
		if label == "FLD" {
			slotW = 44 * scale
		}
	}

	key := fmt.Sprintf("%d:%d:%d", con, loc, seq)
	el := ui.Box().Style(
		s.Width(slotW),
		s.Height(slotH),
		s.Radius(6),
		s.Background(bg),
		s.BorderWidth(bw),
		s.BorderColor(border),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.ColorAccent)),
	).OnDragOver(func(v *duelCardDrag, over bool) {
		if over && canDropOnSlot(st, v, con, loc, seq, card != nil) {
			dc.DragHoverZone.Set(&duel.ZoneRef{Con: con, Loc: loc, Seq: seq})
		} else if !over {
			if cur := dc.DragHoverZone.Get(); cur != nil && cur.Con == con && cur.Loc == loc && cur.Seq == seq {
				dc.DragHoverZone.Set(nil)
			}
		}
	}).OnDrop(func(v *duelCardDrag, _ ui.Point) {
		dc.handleCardDrop(st, v, &duel.ZoneRef{Con: con, Loc: loc, Seq: seq})
	}).OnClick(func() {
		if selectablePlace {
			dc.handlePlaceClick(st, con, loc, seq)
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
	if con == 0 && card != nil && len(actions) > 0 {
		payload := &duelCardDrag{Con: con, Loc: loc, Seq: seq, Code: card.Code, Actions: actions}
		el.Drag(payload).OnDragging(func(dragging bool) {
			if dragging {
				dc.SelectedCard.Set(card)
				dc.DraggingCard.Set(payload)
			} else {
				dc.DraggingCard.Set(nil)
				dc.DragHoverZone.Set(nil)
			}
		})
	}

	el.Children(func() {
		if card == nil {
			txt := label
			fg := theme.TextDim
			if disabledZone {
				txt = "✕ LOCKED"
				fg = theme.DuelCrimson
			} else if placePickedIdx >= 0 {
				txt = fmt.Sprintf("✓ #%d", placePickedIdx+1)
				fg = theme.DuelEmerald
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
		w, h := float32(58), float32(82)
		if compact {
			w, h = 36, 52
		}
		if card.IsDefense() {
			if compact {
				w, h = 44, 32
			} else {
				w, h = 82, 56
			}
		}
		ui.Box().Style(s.Width(w), s.Height(h), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})

		var cardMeta *data.Card
		if card.Code != 0 && st.DB != nil {
			cardMeta = st.DB.Cards[card.Code]
		}
		if loc == duel.LocMZone && card.IsFaceUp() && card.Code != 0 {
			statStr := fmt.Sprintf("%d/%d", card.ATK, card.DEF)
			if cardMeta != nil && cardMeta.IsLink() {
				statStr = fmt.Sprintf("%d / L-%d", card.ATK, cardMeta.Level())
			}
			statColor := theme.DuelCyan
			if card.IsDefense() {
				statColor = theme.MillenniumGold
			}
			if cardMeta != nil && cardMeta.ATK >= 0 {
				if card.ATK > cardMeta.ATK || (!cardMeta.IsLink() && cardMeta.DEF >= 0 && card.DEF > cardMeta.DEF) {
					statColor = theme.DuelEmerald
				} else if card.ATK < cardMeta.ATK || (!cardMeta.IsLink() && cardMeta.DEF >= 0 && card.DEF < cardMeta.DEF) {
					statColor = theme.DuelCrimson
				}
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
		} else if loc == duel.LocSZone && (seq == 0 || seq == 4) && card.IsFaceUp() && cardMeta != nil && cardMeta.IsPendulum() {
			scale := cardMeta.LScale()
			if seq == 4 {
				scale = cardMeta.RScale()
			}
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Bottom(2),
				s.Background(s.RGBA(18, 42, 46, 0.92)),
				s.Radius(4),
				s.Padding(1, 5),
			).Children(func() {
				ui.Text(fmt.Sprintf("◇ %d", scale)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelCyan), s.SingleLine(true))
			})
		}

		if label == "EMZ" && con == 1 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Right(2),
				s.Background(s.RGBA(120, 26, 38, 0.92)), s.Radius(4), s.Padding(1, 4),
			).Children(func() {
				ui.Text("OPP").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
			})
		}
		if targetedCard {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(2),
				s.Background(s.RGBA(160, 24, 42, 0.95)), s.Radius(4), s.Padding(1, 4),
			).Children(func() {
				ui.Text("TGT").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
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

func (dc *DuelController) renderPileZone(label string, count int, top *duel.FieldCard, accent s.Color, pile []*duel.FieldCard, player int, zone duel.PileZone, compact bool) {
	dc.renderPileZoneScaled(label, count, top, accent, pile, player, zone, compact, 1.0, false)
}

func (dc *DuelController) renderPileZoneScaled(label string, count int, top *duel.FieldCard, accent s.Color, pile []*duel.FieldCard, player int, zone duel.PileZone, compact bool, scale float32, field3D bool) {
	if scale <= 0 {
		scale = 1.0
	}
	pw, ph := float32(72)*scale, float32(90)*scale
	if compact {
		pw, ph = 44*scale, 58*scale
	}
	bg := theme.ColorSurface
	if field3D {
		bg = theme.ColorSurface.Alpha(0.64)
	}
	ui.Box().Style(
		s.Width(pw),
		s.Height(ph),
		s.Radius(6),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.ColorAccent)),
	).OnClick(func() {
		if top != nil {
			dc.SelectedCard.Set(top)
		}
		if zone != "" {
			dc.openLivePile(player, zone)
		} else if len(pile) > 0 {
			dc.openCustomPile(fmt.Sprintf("%s (%d)", label, len(pile)), pile)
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
					dc.executeAction(st, a)
				})
			}
			ui.Button("Cancel").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
				dc.MenuCardKey.Set("")
			})
		})
	})
}

func (dc *DuelController) renderPlayerHand(st *duel.DuelState, compact bool) {
	handRowH := float32(108)
	cardW := float32(72)
	baseH := float32(98)
	gap := theme.Sp2
	if compact {
		handRowH = 88
		cardW = 58
		baseH = 82
		gap = theme.Sp1
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(handRowH),
		s.Shrink(0),
		s.Align(s.End),
		s.Justify(s.Center),
		s.Gap(gap),
	).Children(func() {
		for i, hc := range st.Hand[0] {
			idx := i
			card := hc
			actions := st.ActionsForCard(0, duel.LocHand, idx)
			key := fmt.Sprintf("0:%d:%d", duel.LocHand, idx)
			selected := dc.MenuCardKey.Get() == key

			border := theme.ColorBorder
			h := baseH
			if selected {
				border = theme.ColorAccent
				h = baseH + 6
			} else if len(actions) > 0 {
				border = theme.ColorAccent
				h = baseH + 4
			}

			handEl := ui.Box().Style(
				s.Width(cardW),
				s.Height(h),
				s.Radius(4),
				s.Overflow(s.Clip),
				s.BorderWidth(1.5),
				s.BorderColor(border),
				s.Direction(s.Stacked),
				s.Cursor(s.CursorPointer),
				s.Hover(s.BorderColor(theme.ColorAccent)),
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
			})
			if len(actions) > 0 {
				payload := &duelCardDrag{Con: 0, Loc: duel.LocHand, Seq: idx, Code: card.Code, Actions: actions}
				handEl.Drag(payload).OnDragging(func(dragging bool) {
					if dragging {
						dc.SelectedCard.Set(card)
						dc.DraggingCard.Set(payload)
					} else {
						dc.DraggingCard.Set(nil)
						dc.DragHoverZone.Set(nil)
					}
				})
			}
			handEl.Children(func() {
				ui.Image(dc.App.Art.Get(card.Code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				if len(actions) > 0 {
					actLbl := shortActionLabel(actions[0].Label)
					if compact && len(actLbl) > 4 {
						switch actions[0].Label {
						case "Normal Summon", "Special Summon":
							actLbl = "PLAY"
						case "Activate Effect":
							actLbl = "ACT"
						}
					}
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Bottom(3),
						s.Left(2),
						s.Right(2),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorAccent),
						s.Radius(3),
						s.Padding(1, 2),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(actLbl).Style(
							s.FontSize(theme.TypeXS),
							s.FontWeight(s.Bold),
							s.TextColor(theme.ColorAccent),
							s.SingleLine(true),
						)
					})
				}
			})
		}
	})
}

func (dc *DuelController) renderDuelSideRail(st *duel.DuelState, fullWidth bool) {
	railW := s.Width(280)
	borderL := s.BorderWidth(0, 0, 0, 1)
	if fullWidth {
		railW = s.Width(s.Fill)
		borderL = s.BorderWidth(0)
	}
	ui.Column().Style(
		railW,
		s.Grow(func() float32 {
			if fullWidth {
				return 1
			}
			return 0
		}()),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.ColorSurface),
		borderL,
		s.BorderColor(theme.ColorBorder),
		s.Padding(theme.Sp3),
		s.Gap(theme.Sp3),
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

			dc.renderDuelCardInspector(card, fc)
			ui.Divider()
		})

		// Log / LP Graph / Chat Switcher
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			for _, tab := range []struct {
				id, label string
			}{
				{"log", dc.App.T("duel.log")},
				{"lp", dc.App.T("duel.lp_graph")},
				{"tracker", "Tracker"},
				{"chat", dc.App.T("duel.chat")},
			} {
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
			tab := dc.RailTab.Get()
			if tab == "tracker" {
				dc.renderDeckTrackerTab(st)
				return
			}
			if tab == "chat" {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.MinHeight(0)).Children(func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							if len(st.Chat) == 0 {
								ui.Text(dc.App.T("duel.no_messages")).Style(s.FontSize(11.5), s.TextColor(theme.TextDim))
								return
							}
							for _, m := range st.Chat {
								ui.Text(m.Sender+": "+m.Text).Style(s.FontSize(11.5), s.LineHeight(1.35), s.TextColor(theme.TextPrimary))
							}
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.TextInput(dc.ChatInput).Placeholder(dc.App.T("duel.chat_hint")).Style(s.Grow(1))
						ui.Button(dc.App.T("common.send")).Style(s.Padding(5, 10), s.FontSize(11)).OnClick(func() {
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
			if tab == "lp" {
				dc.renderDuelLPGraph(st)
				return
			}

			dc.renderStructuredPlayLog(st)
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
	).OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress && e.Button == 1 {
			dc.handleRightClickCancel(st)
		}
	}).Children(func() {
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
		).OnPointer(func(e ui.PointerEvent) {
			if e.Kind == ui.PointerPress && e.Button == 1 {
				dc.handleRightClickCancel(st)
			}
		}).Children(func() {
			ui.Text(pr.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.TextAlign(s.Center))

			switch pr.Kind {
			case duel.PromptSelectYesNo, duel.PromptSelectEffectYN:
				if pr.EffectCode != 0 {
					ui.Image(dc.App.Art.Get(pr.EffectCode)).Fit(ui.Contain).Style(s.Width(110), s.Height(160), s.Radius(6))
				}
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.PrimaryButton(dc.App.T("duel.yes_activate")).Style(s.Padding(9, 20)).OnClick(func() { dc.Session.SendInt(1) })
					ui.Button(dc.App.T("duel.no_decline")).Style(s.Padding(9, 20)).OnClick(func() { dc.Session.SendInt(0) })
				})

			case duel.PromptSelectPosition:
				if pr.EffectCode != 0 {
					ui.Image(dc.App.Art.Get(pr.EffectCode)).Fit(ui.Contain).Style(s.Width(100), s.Height(145), s.Radius(6))
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					if pr.PosMask&uint8(duel.PosFaceUpAttack) != 0 {
						ui.PrimaryButton(dc.App.T("duel.pos_atk")).OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceUpAttack)) })
					}
					if pr.PosMask&uint8(duel.PosFaceDownAttack) != 0 {
						ui.Button("Face-Down ATK").OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceDownAttack)) })
					}
					if pr.PosMask&uint8(duel.PosFaceUpDefense) != 0 {
						ui.Button(dc.App.T("duel.pos_def")).OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceUpDefense)) })
					}
					if pr.PosMask&uint8(duel.PosFaceDownDefense) != 0 {
						ui.Button(dc.App.T("duel.pos_set")).OnClick(func() { dc.Session.SendInt(int32(duel.PosFaceDownDefense)) })
					}
				})

			case duel.PromptSelectOption:
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for i, opt := range pr.Options {
						idx := i
						lbl := fmt.Sprintf("Option %d (Effect #%d)", idx+1, opt)
						if i < len(pr.OptionLabels) && pr.OptionLabels[i] != "" {
							lbl = pr.OptionLabels[i]
						}
						ui.PrimaryButton(lbl).Style(s.Width(s.Fill)).OnClick(func() {
							dc.Session.SendInt(int32(idx))
						})
					}
				})

			case duel.PromptSelectChain:
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(380)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
						for _, ch := range pr.Cards {
							c := ch
							lbl := "Activate"
							if c.DescText != "" {
								lbl = c.DescText
							}
							zoneTag := formatChoiceBadge(c)
							ui.Column().Style(
								s.Width(116), s.Background(theme.BgElevated), s.BorderWidth(1), s.BorderColor(theme.MillenniumGold),
								s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								dc.SelectedCard.Set(&duel.FieldCard{Code: c.Code, Con: c.Con, Loc: c.Loc, Seq: c.Seq})
								dc.Session.SendInt(int32(c.Index))
							}).Children(func() {
								ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(74), s.Height(108), s.Radius(4))
								if zoneTag != "" {
									ui.Text(zoneTag).Style(s.FontSize(9), s.TextColor(theme.TextMuted), s.SingleLine(true))
								}
								ui.Text(lbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
							})
						}
					})
				})
				if pr.Cancelable {
					ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Button("Decline Chain").OnClick(func() { dc.Session.SendInt(-1) })
						ui.Text("Right-click anywhere to decline").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					})
				}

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
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(380)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
						for _, ch := range pr.Cards {
							c := ch
							picked := st.SelectedIdxs[c.Index]
							bCol := theme.BorderDefault
							if picked {
								bCol = theme.DuelEmerald
							}
							zoneTag := formatChoiceBadge(c)
							cardName := dc.choiceCardName(st, c)
							ui.Column().Style(
								s.Width(96), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
								s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								if c.Code != 0 {
									dc.SelectedCard.Set(&duel.FieldCard{Code: c.Code, Con: c.Con, Loc: c.Loc, Seq: c.Seq})
								}
								if st.SelectedIdxs[c.Index] {
									delete(st.SelectedIdxs, c.Index)
								} else if len(st.SelectedIdxs) < pr.Max {
									st.SelectedIdxs[c.Index] = true
								}
								if !isTribute && pr.Min == 1 && pr.Max == 1 && len(st.SelectedIdxs) == 1 {
									dc.Session.SendCardSelection([]int{c.Index}, false)
									return
								}
								dc.bump()
							}).Children(func() {
								bm := dc.App.Art.CardBack()
								if c.Code != 0 {
									bm = dc.App.Art.Get(c.Code)
								}
								ui.Image(bm).Fit(ui.Contain).Style(s.Width(72), s.Height(104), s.Radius(4))
								ui.Text(cardName).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
								if zoneTag != "" {
									tagCol := theme.TextMuted
									if c.Con == 1 {
										tagCol = theme.DuelCrimson
									}
									ui.Text(zoneTag).Style(s.FontSize(8.5), s.TextColor(tagCol), s.SingleLine(true))
								}
								if isTribute && c.Value > 1 {
									ui.Text(fmt.Sprintf("Counts as %d", c.Value)).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
								}
							})
						}
					})
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					if pickedTotal >= pr.Min && (len(st.SelectedIdxs) <= pr.Max || pr.Max <= 0) {
						ui.PrimaryButton(fmt.Sprintf("Confirm (%d/%d)", pickedTotal, pr.Max)).OnClick(func() {
							var idxs []int
							for k := range st.SelectedIdxs {
								idxs = append(idxs, k)
							}
							sort.Ints(idxs)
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
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(380)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
						for _, ch := range pr.Cards {
							c := ch
							bCol := theme.BorderDefault
							lbl := dc.App.T("duel.select")
							if c.Selected {
								bCol = theme.DuelEmerald
								lbl = dc.App.T("duel.selected")
							}
							zoneTag := formatChoiceBadge(c)
							cardName := dc.choiceCardName(st, c)
							ui.Column().Style(
								s.Width(96), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
								s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								if c.Code != 0 {
									dc.SelectedCard.Set(&duel.FieldCard{Code: c.Code, Con: c.Con, Loc: c.Loc, Seq: c.Seq})
								}
								dc.Session.SendUnselectCard(c.Index, false)
							}).Children(func() {
								bm := dc.App.Art.CardBack()
								if c.Code != 0 {
									bm = dc.App.Art.Get(c.Code)
								}
								ui.Image(bm).Fit(ui.Contain).Style(s.Width(72), s.Height(104), s.Radius(4))
								ui.Text(cardName).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
								if zoneTag != "" {
									ui.Text(zoneTag).Style(s.FontSize(8.5), s.TextColor(theme.TextMuted), s.SingleLine(true))
								}
								ui.Text(lbl).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(bCol))
							})
						}
					})
				})
				if pr.Cancelable {
					ui.PrimaryButton(dc.App.T("duel.finish_cancel")).OnClick(func() {
						dc.Session.SendUnselectCard(0, true)
					})
				}

			case duel.PromptSelectSum:
				curSum := uint32(0)
				for _, ch := range pr.Cards {
					if ch.Selected || st.SelectedIdxs[ch.Index] {
						curSum += ch.Value
					}
				}
				validSum := duel.IsValidSumSelection(pr, st.SelectedIdxs)
				sumCol := theme.DuelCyan
				if validSum {
					sumCol = theme.DuelEmerald
				}
				modeHint := "="
				if pr.SumMode != 0 {
					modeHint = ">="
				}
				ui.Text(fmt.Sprintf("Current Sum: %d (need %s %d)", curSum, modeHint, pr.TargetSum)).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(sumCol))
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
						for _, ch := range pr.Cards {
							c := ch
							picked := c.Selected || st.SelectedIdxs[c.Index]
							bCol := theme.BorderDefault
							if c.Selected {
								bCol = theme.DuelEmerald
							} else if picked {
								bCol = theme.MillenniumGold
							}
							valLbl := fmt.Sprintf("Lv %d", c.Value)
							if c.Value2 > 0 && c.Value2 != c.Value {
								valLbl = fmt.Sprintf("Lv %d / %d", c.Value, c.Value2)
							}
							if c.Selected {
								valLbl += " · MUST"
							}
							zoneTag := formatChoiceBadge(c)
							cardName := dc.choiceCardName(st, c)
							ui.Column().Style(
								s.Width(96), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
								s.Radius(8), s.Padding(5), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								if c.Code != 0 {
									dc.SelectedCard.Set(&duel.FieldCard{Code: c.Code, Con: c.Con, Loc: c.Loc, Seq: c.Seq})
								}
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
								ui.Text(cardName).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
								if zoneTag != "" {
									ui.Text(zoneTag).Style(s.FontSize(8.5), s.TextColor(theme.TextMuted), s.SingleLine(true))
								}
								ui.Text(valLbl).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
							})
						}
					})
				})
				if validSum {
					ui.PrimaryButton(dc.App.T("duel.confirm_materials")).OnClick(func() {
						var optIdxs []int
						for _, ch := range pr.Cards {
							if !ch.Selected && st.SelectedIdxs[ch.Index] {
								optIdxs = append(optIdxs, ch.Index)
							}
						}
						dc.Session.SendSumSelection(pr.MustCount, optIdxs)
					})
				}

			case duel.PromptSelectCounter:
				used := 0
				for _, v := range dc.CounterAlloc {
					used += v
				}
				ui.Text(fmt.Sprintf("%d / %d", used, pr.TargetSum)).Style(s.FontSize(12.5), s.TextColor(theme.MillenniumGold))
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
					ui.PrimaryButton(dc.App.T("duel.confirm_counters")).OnClick(func() {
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
					ui.PrimaryButton(dc.App.T("duel.rock")).Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(2) })
					ui.PrimaryButton(dc.App.T("duel.paper")).Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(3) })
					ui.PrimaryButton(dc.App.T("duel.scissors")).Style(s.Padding(10, 22)).OnClick(func() { dc.Session.SendRPS(1) })
				})

			case duel.PromptSelectTP:
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.PrimaryButton(dc.App.T("duel.go_first")).Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(true) })
					ui.Button(dc.App.T("duel.go_second")).Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(false) })
				})

			case duel.PromptAnnounceAttrib:
				attrs := []struct {
					bit  uint64
					name string
				}{
					{0x01, "EARTH"}, {0x02, "WATER"}, {0x04, "FIRE"},
					{0x08, "WIND"}, {0x10, "LIGHT"}, {0x20, "DARK"}, {0x40, "DIVINE"},
				}
				need := pr.Min
				if need < 1 {
					need = 1
				}
				dc.AnnounceMask &= pr.AvailMask
				pickedCnt := popcount64(dc.AnnounceMask)
				ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.Center)).Children(func() {
					for _, a := range attrs {
						if pr.AvailMask&a.bit == 0 {
							continue
						}
						bit := a.bit
						isSel := dc.AnnounceMask&bit != 0
						click := func() {
							if need == 1 {
								dc.AnnounceMask = 0
								dc.Session.SendInt(int32(bit))
								return
							}
							if dc.AnnounceMask&bit != 0 {
								dc.AnnounceMask &^= bit
							} else if popcount64(dc.AnnounceMask) < need {
								dc.AnnounceMask |= bit
							}
							dc.bump()
						}
						if isSel || need == 1 {
							ui.PrimaryButton(a.name).OnClick(click)
						} else {
							ui.Button(a.name).OnClick(click)
						}
					}
				})
				if need > 1 && pickedCnt == need {
					ui.PrimaryButton(fmt.Sprintf("Confirm (%d/%d)", pickedCnt, need)).OnClick(func() {
						m := dc.AnnounceMask
						dc.AnnounceMask = 0
						dc.Session.SendInt(int32(m))
					})
				}

			case duel.PromptAnnounceRace:
				races := data.AllRaces()[1:] // skip "All"
				need := pr.Min
				if need < 1 {
					need = 1
				}
				dc.AnnounceMask &= pr.AvailMask
				pickedCnt := popcount64(dc.AnnounceMask)
				ui.Row().Style(s.Wrap(true), s.Gap(6), s.Justify(s.Center)).Children(func() {
					for i, name := range races {
						bit := uint64(1) << uint(i)
						if pr.AvailMask&bit == 0 {
							continue
						}
						b := bit
						isSel := dc.AnnounceMask&b != 0
						click := func() {
							if need == 1 {
								dc.AnnounceMask = 0
								dc.Session.SendAnnounceRace(b)
								return
							}
							if dc.AnnounceMask&b != 0 {
								dc.AnnounceMask &^= b
							} else if popcount64(dc.AnnounceMask) < need {
								dc.AnnounceMask |= b
							}
							dc.bump()
						}
						if isSel {
							ui.PrimaryButton(name).Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(click)
						} else {
							ui.Button(name).Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(click)
						}
					}
				})
				if need > 1 && pickedCnt == need {
					ui.PrimaryButton(fmt.Sprintf("Confirm (%d/%d)", pickedCnt, need)).OnClick(func() {
						m := dc.AnnounceMask
						dc.AnnounceMask = 0
						dc.Session.SendAnnounceRace(m)
					})
				}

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
				ui.TextInput(dc.AnnounceQuery).Placeholder(dc.App.T("duel.type_card_name")).Style(s.Width(s.Fill))
				ui.Dynamic(func() {
					db := dc.App.GetDB()
					if db == nil {
						return
					}
					queryTokens := strings.Fields(strings.ToLower(strings.TrimSpace(dc.AnnounceQuery.Get())))
					var matches []*data.Card
					for _, c := range db.Sorted {
						if !duel.MatchesAnnounceFilter(c, pr.AnnounceOpcodes) {
							continue
						}
						if len(queryTokens) > 0 {
							ok := true
							for _, tok := range queryTokens {
								if !strings.Contains(c.SearchFold, tok) {
									ok = false
									break
								}
							}
							if !ok {
								continue
							}
						}
						matches = append(matches, c)
						if len(matches) >= 30 {
							break
						}
					}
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
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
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
							cardName := dc.choiceCardName(st, choice)
							ui.Column().Style(
								s.Width(104), s.Padding(6), s.Radius(8),
								s.Background(theme.BgElevated), s.BorderWidth(1.5), s.BorderColor(border),
								s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								dc.SelectedCard.Set(&duel.FieldCard{Code: choice.Code, Con: choice.Con, Loc: choice.Loc, Seq: choice.Seq})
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
								ui.Text(cardName).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
								lbl := "Pick"
								if orderPos > 0 {
									lbl = fmt.Sprintf("#%d", orderPos)
								}
								ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
							})
						}
					})
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Button(dc.App.T("duel.auto_order")).OnClick(func() {
						dc.SortOrder = nil
						dc.Session.SendSortSelection(nil, true)
					})
					if len(dc.SortOrder) == len(pr.Cards) && len(pr.Cards) > 0 {
						ui.PrimaryButton(dc.App.T("duel.confirm_order")).OnClick(func() {
							ord := append([]int(nil), dc.SortOrder...)
							dc.SortOrder = nil
							dc.Session.SendSortSelection(ord, false)
						})
					}
				})

			case duel.PromptGameOver:
				dc.renderPostDuelSummary(st)
				ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
					if dc.Session != nil && (len(dc.Session.Recorded) > 4 || len(dc.Session.ServerReplay) > 0) && dc.Session.Mode != "replay" {
						ui.Button(dc.App.T("duel.save_replay")).OnClick(func() {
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

func popcount64(v uint64) int {
	n := 0
	for v != 0 {
		v &= v - 1
		n++
	}
	return n
}

func formatChoiceBadge(c duel.CardChoice) string {
	zone := duel.ZoneShortLabel(c.Loc)
	if zone == "" {
		return ""
	}
	who := "You"
	if c.Con == 1 {
		who = "Opp"
	}
	return who + " · " + zone
}

func (dc *DuelController) choiceCardName(st *duel.DuelState, c duel.CardChoice) string {
	if c.Code == 0 {
		return "Face-Down Card"
	}
	if st != nil && st.DB != nil {
		if card := st.DB.Cards[c.Code]; card != nil && card.Name != "" {
			return card.Name
		}
	}
	return fmt.Sprintf("#%d", c.Code)
}

// handleRightClickCancel cancels/declines the active cancelable prompt, action ribbon, pile drawer,
// or in-progress multi-zone pick on right-click (or Escape), matching vanilla EDOPro UX.
func (dc *DuelController) handleRightClickCancel(st *duel.DuelState) {
	now := time.Now()
	if now.Sub(dc.lastRightClick) < 50*time.Millisecond {
		return
	}
	dc.lastRightClick = now

	if dc.PileModalOpen.Get() {
		dc.PileModalOpen.Set(false)
		return
	}
	if dc.MenuCardKey.Get() != "" {
		dc.MenuCardKey.Set("")
		return
	}
	if dc.Session == nil || st == nil {
		return
	}
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptSelectChain:
		if pr.Cancelable {
			dc.Session.SendInt(-1)
		}
	case duel.PromptSelectEffectYN, duel.PromptSelectYesNo:
		dc.Session.SendInt(0)
	case duel.PromptSelectCard, duel.PromptSelectTribute:
		if pr.Cancelable {
			dc.Session.SendCardSelection(nil, true)
		}
	case duel.PromptSelectUnselect:
		if pr.Cancelable {
			dc.Session.SendUnselectCard(0, true)
		}
	case duel.PromptSelectPlace:
		if len(dc.SelectedPlaces) > 0 {
			dc.SelectedPlaces = dc.SelectedPlaces[:len(dc.SelectedPlaces)-1]
			dc.bump()
		}
	}
}

func (dc *DuelController) executeAction(st *duel.DuelState, a duel.ActionOption) {
	if dc.Session == nil || st == nil {
		return
	}
	dc.MenuCardKey.Set("")
	if st.ActivePrompt.Kind == duel.PromptBattleCmd {
		cat := 0
		if a.Category == 8 {
			cat = 1 // Attack
		}
		dc.Session.SendInt(int32((a.Index << 16) | cat))
		return
	}
	dc.Session.SendInt(int32((a.Index << 16) | a.Category))
}

func canDropOnSlot(st *duel.DuelState, drag *duelCardDrag, con int, loc uint32, seq int, occupied bool) bool {
	if st == nil || drag == nil || len(drag.Actions) == 0 {
		return false
	}
	hasCat := func(cats ...int) bool {
		for _, a := range drag.Actions {
			for _, c := range cats {
				if a.Category == c {
					return true
				}
			}
		}
		return false
	}
	// Battle Phase: drag your monster onto opponent's monster zone (or opponent side) to attack.
	if st.ActivePrompt.Kind == duel.PromptBattleCmd && hasCat(8) {
		return con == 1 && loc == duel.LocMZone
	}
	// Main Phase: dropping onto your own zones.
	if con != 0 {
		return false
	}
	if drag.Loc == loc && drag.Seq == seq {
		return false
	}
	if loc == duel.LocMZone {
		if occupied {
			return false
		}
		return hasCat(0, 1, 3, 5)
	}
	if loc == duel.LocSZone {
		if occupied {
			return false
		}
		return hasCat(4, 5)
	}
	return false
}

func (dc *DuelController) handleCardDrop(st *duel.DuelState, drag *duelCardDrag, target *duel.ZoneRef) {
	dc.DraggingCard.Set(nil)
	dc.DragHoverZone.Set(nil)
	if dc.Session == nil || st == nil || drag == nil {
		return
	}
	act, ok := pickActionForDrop(st, drag, target)
	if !ok {
		return
	}
	dc.PendingDropZone = nil
	dc.PendingAttackTarget = nil
	if target != nil {
		if st.ActivePrompt.Kind == duel.PromptBattleCmd && act.Category == 8 && target.Con == 1 && target.Loc == duel.LocMZone {
			cp := *target
			dc.PendingAttackTarget = &cp
		} else if target.Con == 0 && (target.Loc == duel.LocMZone || target.Loc == duel.LocSZone) {
			cp := *target
			dc.PendingDropZone = &cp
		}
	}
	dc.executeAction(st, act)
}

func pickActionForDrop(st *duel.DuelState, drag *duelCardDrag, target *duel.ZoneRef) (duel.ActionOption, bool) {
	if st == nil || drag == nil {
		return duel.ActionOption{}, false
	}
	actions := st.ActionsForCard(drag.Con, drag.Loc, drag.Seq)
	if len(actions) == 0 {
		return duel.ActionOption{}, false
	}
	findCat := func(cats ...int) (duel.ActionOption, bool) {
		for _, want := range cats {
			for _, a := range actions {
				if a.Category == want {
					return a, true
				}
			}
		}
		return duel.ActionOption{}, false
	}

	// Battle Phase drop: prioritize Attack when dragged to opponent side or general field.
	if st.ActivePrompt.Kind == duel.PromptBattleCmd {
		if target != nil && target.Con == 1 {
			if a, ok := findCat(8); ok {
				return a, true
			}
			return duel.ActionOption{}, false
		}
		if a, ok := findCat(8, 5); ok {
			return a, true
		}
		return actions[0], true
	}

	// Dropped directly onto a specific player zone
	if target != nil {
		if target.Con != 0 {
			return duel.ActionOption{}, false
		}
		if target.Loc == duel.LocMZone {
			if a, ok := findCat(0, 1, 3, 5, 2); ok {
				return a, true
			}
		} else if target.Loc == duel.LocSZone {
			if a, ok := findCat(5, 4); ok {
				return a, true
			}
		}
		return actions[0], true
	}

	// Dropped anywhere on the open playmat: execute primary play (Summon / SpSummon / Activate / Set / Repos).
	if a, ok := findCat(0, 1, 5, 8, 4, 3, 2); ok {
		return a, true
	}
	return actions[0], true
}
