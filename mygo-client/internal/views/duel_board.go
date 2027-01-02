package views

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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

// hoverTargetState is a comparable value-type signal payload so hovering the same prompt card
// never triggers redundant rebuilds or pointer-identity churn.
type hoverTargetState struct {
	Active bool
	Choice duel.CardChoice
}

// dragHoverState is a comparable value-type signal payload for board drag-hover targets.
type dragHoverState struct {
	Active bool
	Zone   duel.ZoneRef
}

// DuelController attaches a full vanilla-parity Duel Board & ocgcore/TCP/Replay/Puzzle session to App.
type DuelController struct {
	App              *App
	Session          *duel.Session
	startSeq         atomic.Uint64
	LastConfig       DuelLaunchConfig
	Version          *ui.Signal[int]
	SelectedCard     *ui.Signal[*duel.FieldCard]
	HoveredCard      *ui.Signal[*duel.FieldCard]
	MenuCardKey      *ui.Signal[string] // "con:loc:seq" of card currently showing action buttons
	ConfirmSurrender *ui.Signal[bool]

	// Drag-to-field state & drop-target auto-placement
	DraggingCard        *ui.Signal[*duelCardDrag]
	DragHoverZone       *ui.Signal[dragHoverState]
	PendingDropZone     *duel.ZoneRef
	PendingAttackTarget *duel.ZoneRef
	lastRightClick      time.Time
	lastPromptKey       time.Time

	// Live effect activation source, hovered/peeked target preview, & on-demand center phase bar
	ActivatingSource   *duel.ZoneRef
	ActivatingCode     uint32
	HoverTargetChoice  *ui.Signal[hoverTargetState]
	HoverChainLink     *ui.Signal[int]
	HandtrapDrawerOpen *ui.Signal[bool]
	solver             *solverPanel
	PromptPeekBoard    *ui.Signal[bool]
	PhaseBarOpen       *ui.Signal[bool]
	lastPromptKind     duel.PromptKind
	lastPromptSeq      uint64
	promptAppearedAt   time.Time
	lastPhase          uint16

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
	LogFilter       *ui.Signal[string] // "all", "battle", "chain", "summon", "lp"
	ChatInput       *ui.Signal[string]
	historyRecorded bool
	linkedZones     map[duel.ZoneRef]bool

	// Chain mode UI signal ("auto", "on", "smart", "off"), Random Delay Chain, Auto-Place, Hold A/S/Mouse/Touch badge & local practice controls
	ChainMode         *ui.Signal[string]
	DelayChain        *ui.Signal[bool]
	AutoPlace         *ui.Signal[bool]
	TouchHoldOverride *ui.Signal[string]
	ChainHoldBadge    *ui.Signal[string]
	holdWatchStop     chan struct{}
	PeekOppHand       *ui.Signal[bool]
	TakeOverOpp       *ui.Signal[bool]
	AutoPilot         *ui.Signal[bool]

	// Announce Card search input + multi-bit Announce mask + Counter allocation map + Sort order + Multi-zone Place selection
	AnnounceQuery  *ui.Signal[string]
	AnnounceMask   uint64
	CounterAlloc   map[int]int
	SortOrder      []int
	SelectedPlaces []duel.PlaceChoice

	// Shadowverse: Worlds Beyond GPU VFX engine
	FX           *DuelFX
	zoneElements map[duel.ZoneRef]ui.Element
	ReplayVis    *ui.Signal[int]

	// Save Replay, Save Puzzle, Quick Lobby Deck Edit & In-Match Settings modals
	SaveReplayOpen   *ui.Signal[bool]
	SaveReplayName   *ui.Signal[string]
	SaveReplayFormat *ui.Signal[string]
	ReplayDecksOpen  *ui.Signal[bool]
	replayDecksPath  string
	replayDecksCache []duel.ExtractedReplayDeck
	SavePuzzleOpen   *ui.Signal[bool]
	SavePuzzleName   *ui.Signal[string]
	SavePuzzleDesc   *ui.Signal[string]
	QuickDeckOpen    *ui.Signal[bool]
	QuickDeckQuery   *ui.Signal[string]
	QuickDeckDraft   *data.Deck
	LobbyDeckName    *ui.Signal[string]
	SettingsOpen     *ui.Signal[bool]

	// Per-duel one-shot triggers (Custom Boss BGM, Auto RPS & Auto Go 1st/2nd)
	bossBGMPlayed atomic.Bool
	autoRPSSent   bool
	autoTPApplied bool
}

// AttachDuelController wires the native GPU Duel Board into the App shell.
func AttachDuelController(app *App) *DuelController {
	defaultReplayFmt := data.NormalizeReplaySaveFormat("")
	if app != nil && app.Config != nil {
		defaultReplayFmt = data.NormalizeReplaySaveFormat(app.Config.ReplaySaveFormat)
	}
	dc := &DuelController{
		App:                app,
		Version:            ui.NewSignal(0),
		SelectedCard:       ui.NewSignal[*duel.FieldCard](nil),
		HoveredCard:        ui.NewSignal[*duel.FieldCard](nil),
		MenuCardKey:        ui.NewSignal(""),
		ConfirmSurrender:   ui.NewSignal(false),
		DraggingCard:       ui.NewSignal[*duelCardDrag](nil),
		DragHoverZone:      ui.NewSignal(dragHoverState{}),
		HoverTargetChoice:  ui.NewSignal(hoverTargetState{}),
		HoverChainLink:     ui.NewSignal(0),
		HandtrapDrawerOpen: ui.NewSignal(false),
		PromptPeekBoard:    ui.NewSignal(false),
		PhaseBarOpen:       ui.NewSignal(false),
		PileModalOpen:      ui.NewSignal(false),
		PileModalTitle:     ui.NewSignal(""),
		PileModalCards:     newSliceSignal([]*duel.FieldCard{}),
		PilePlayer:         ui.NewSignal(0),
		PileZone:           ui.NewSignal(duel.PileZoneGrave),
		PileQuery:          ui.NewSignal(""),
		PileType:           ui.NewSignal("ALL"),
		RailTab:            ui.NewSignal("info"),
		TrackerTab:         ui.NewSignal("my"),
		LogFilter:          ui.NewSignal("all"),
		ChatInput:          ui.NewSignal(""),
		ChainMode:          ui.NewSignal("auto"),
		DelayChain:         ui.NewSignal(app != nil && app.SetFakeDelay != nil && app.SetFakeDelay.Get()),
		AutoPlace:          ui.NewSignal(app != nil && ((app.SetAutoMonsterPlace != nil && app.SetAutoMonsterPlace.Get()) || (app.SetAutoSTPlace != nil && app.SetAutoSTPlace.Get()))),
		TouchHoldOverride:  ui.NewSignal(""),
		ChainHoldBadge:     ui.NewSignal(""),
		PeekOppHand:        ui.NewSignal(false),
		TakeOverOpp:        ui.NewSignal(false),
		AutoPilot:          ui.NewSignal(false),
		AnnounceQuery:      ui.NewSignal(""),
		CounterAlloc:       map[int]int{},
		FX:                 NewDuelFX(app.Art),
		ReplayVis:          ui.NewSignal(duel.ReplayVisAll),
		SaveReplayOpen:     ui.NewSignal(false),
		SaveReplayName:     ui.NewSignal(""),
		SaveReplayFormat:   ui.NewSignal(defaultReplayFmt),
		ReplayDecksOpen:    ui.NewSignal(false),
		SavePuzzleOpen:     ui.NewSignal(false),
		SavePuzzleName:     ui.NewSignal(""),
		SavePuzzleDesc:     ui.NewSignal("Win this turn from the captured board state."),
		QuickDeckOpen:      ui.NewSignal(false),
		QuickDeckQuery:     ui.NewSignal(""),
		LobbyDeckName:      ui.NewSignal(""),
		SettingsOpen:       ui.NewSignal(false),
	}
	dc.FX.SetLangProvider(func() string { return app.SetUILang.Peek() })
	dc.FX.SetPaceProvider(func() float64 { return app.effectiveDuelPaceScale(app.SetDuelPace.Peek()) })
	dc.FX.SetSuppressHeavyProvider(func() bool { return app != nil && app.SetSuppressHeavyFX != nil && app.SetSuppressHeavyFX.Peek() })
	dc.FX.SetNoAnimationsProvider(func() bool { return app != nil && app.SetNoAnimations != nil && app.SetNoAnimations.Peek() })
	app.DuelViewFunc = func(_ *App) {
		dc.Render()
	}
	app.OnLaunchDuel = func(cfg DuelLaunchConfig) {
		dc.Start(cfg)
	}
	app.OnOpenDuelSettings = func() {
		dc.SettingsOpen.Set(true)
	}
	app.OnSurrenderDuel = func() {
		if dc.Session == nil {
			return
		}
		if dc.isSpectating() {
			dc.Leave()
			return
		}
		dc.ConfirmSurrender.Set(true)
	}
	app.CanRetrySameHand = func() bool {
		if dc.Session == nil {
			return false
		}
		_, _, _, _, ok := dc.Session.SoloDealtDeal()
		return ok
	}
	app.OnRetrySameHand = func() {
		dc.retrySameSoloHand()
	}
	app.OnExitDuel = func(goHome bool) {
		dc.Leave()
		if goHome {
			dc.App.SwitchTab(TabHome)
		}
	}
	app.IsDuelUnfinished = func() bool {
		if dc.Session == nil || dc.Session.State == nil || dc.isSpectating() {
			return false
		}
		m := dc.Session.Mode
		return m != "replay" && m != "handtest" && m != "puzzle" && dc.Session.State.Winner < 0
	}
	app.onReplaySettingsChange = func() { dc.applyReplaySettings(dc.Session) }
	app.OnSettingsSaved = func() {
		if dc.Session == nil || app.Config == nil {
			return
		}
		dc.Session.SetDelayChain(app.Config.FakeDelay)
		dc.Session.SetAutoResetChainOn(app.Config.AutoResetChainOn)
		dc.Session.SetMouseHoldChain(app.Config.MouseHoldChain)
		dc.Session.SetAutoPickBlindFacedown(app.Config.AutoPickBlindFacedown)
		dc.Session.SetAutoSkipSingleTarget(app.Config.AutoSkipSingleTarget)
		dc.Session.SetSelfChainBlacklist(app.Config.SelfChainBlacklist)
		dc.Session.SetAutoPlace(app.Config.AutoMonsterPlace, app.Config.AutoSTPlace, app.Config.RandomizePlace)
		dc.DelayChain.Set(app.Config.FakeDelay)
		dc.AutoPlace.Set(app.Config.AutoMonsterPlace || app.Config.AutoSTPlace)
	}
	return dc
}

func (dc *DuelController) isSpectating() bool {
	return dc != nil && dc.Session != nil && dc.Session.Mode == "online" && dc.Session.Lobby.SelfSlot == 7
}

func (dc *DuelController) bump() {
	dc.App.uiDo(func() {
		if dc.Session != nil && dc.Session.State != nil {
			st := dc.Session.State
			// Reset transient prompt UI state cleanly outside render whenever prompt/phase transitions.
			if st.PromptSeq != dc.lastPromptSeq {
				dc.lastPromptSeq = st.PromptSeq
				if st.ActivePrompt.Kind != duel.PromptNone {
					dc.promptAppearedAt = time.Now()
				}
			}
			if st.ActivePrompt.Kind != dc.lastPromptKind || st.Phase != dc.lastPhase {
				dc.lastPromptKind = st.ActivePrompt.Kind
				dc.lastPhase = st.Phase
				dc.HoverTargetChoice.Set(hoverTargetState{})
				dc.HoverChainLink.Set(0)
				dc.PromptPeekBoard.Set(false)
				dc.PhaseBarOpen.Set(false)
				dc.CounterAlloc = map[int]int{}
				dc.SortOrder = nil
				if st.ActivePrompt.Kind != duel.PromptSelectPlace {
					dc.SelectedPlaces = nil
				}
				if st.ActivePrompt.Kind != duel.PromptRPS {
					dc.autoRPSSent = false
				}
				if st.ActivePrompt.Kind == duel.PromptRPS && !dc.autoRPSSent && dc.App != nil && dc.App.SetAutoRPS != nil && dc.App.SetAutoRPS.Peek() {
					dc.autoRPSSent = true
					sess := dc.Session
					go sess.SendRPS(duel.RandomRPS())
				}
				if st.ActivePrompt.Kind == duel.PromptSelectTP && !dc.autoTPApplied && dc.App != nil && dc.App.DeckOrganizer != nil {
					dn := ""
					if dc.Session.ActiveDeck != nil && dc.Session.ActiveDeck.Name != "" {
						dn = dc.Session.ActiveDeck.Name
					} else if d := dc.App.CurrentDeck.Peek(); d != nil {
						dn = d.Name
					}
					if org := dc.App.DeckOrganizer.Peek(); org != nil && dn != "" {
						if pref := data.NormalizeGoFirstPref(org.GetMeta(dn).GoFirstPref); pref != "" {
							dc.autoTPApplied = true
							goFirst := pref == "first"
							dc.Session.SendTP(goFirst)
							dc.App.ShowToast("Auto-selected " + data.GoFirstPrefLabel(pref) + " (deck default)")
						}
					}
				}
			}
			if len(st.ChainStack) == 0 && (st.ActivePrompt.Kind == duel.PromptNone || st.ActivePrompt.Kind == duel.PromptIdleCmd || st.ActivePrompt.Kind == duel.PromptBattleCmd) {
				dc.ActivatingCode = 0
				dc.ActivatingSource = nil
			}
			if dc.AutoPilot != nil && dc.AutoPilot.Get() != st.AutoPilot {
				dc.AutoPilot.Set(st.AutoPilot)
			}
		}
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
			inLiveDuel := isLockedMode && st.Winner < 0
			dc.App.DuelActive.Set(inLiveDuel)
			dc.App.DuelSummary.Set(st.LastBanner)
			deckName := dc.App.SelectedDeck.Get()
			if dc.LastConfig.PlayerDeck != nil && dc.LastConfig.PlayerDeck.Name != "" {
				deckName = dc.LastConfig.PlayerDeck.Name
			}
			oppArchetype := data.DetectOpponentArchetype(dc.App.DB, st.OpponentObservedCards())
			dc.App.SetLiveDuelMeta(inLiveDuel, deckName, st.PlayerNames[1], oppArchetype)
			if inLiveDuel {
				var locks []string
				for _, lk := range st.ActiveTurnLocks {
					if lk.Label != "" {
						locks = append(locks, lk.Label)
					}
				}
				dc.App.SetLiveDuelScoreboard(&data.OBSLiveDuel{
					PlayerName:        st.PlayerNames[0],
					OpponentName:      st.PlayerNames[1],
					OpponentArchetype: oppArchetype,
					LP0:               st.LP[0],
					LP1:               st.LP[1],
					Turn:              st.Turn,
					TurnPlayer:        st.TurnPlayer,
					Phase:             st.PhaseLabel(),
					ChainCount:        len(st.ChainStack),
					ActiveLocks:       locks,
					LastAction:        st.CurrentAction.Text,
				}, dc.LastConfig.PlayerDeck)
			} else {
				dc.App.SetLiveDuelScoreboard(nil, dc.LastConfig.PlayerDeck)
			}
			if dc.Session.Mode == "puzzle" && st.Winner == 0 && !dc.historyRecorded {
				dc.historyRecorded = true
				dc.App.MarkPuzzleSolved(dc.LastConfig.Puzzle.Path, dc.LastConfig.Puzzle.Name)
			} else if isLockedMode && (st.Winner == 0 || st.Winner == 1) && !dc.historyRecorded {
				dc.historyRecorded = true
				if dc.App.Audio != nil {
					if st.Winner == 0 {
						dc.App.Audio.PlayVoiceEvent(audio.VoiceWin, 0)
					} else {
						dc.App.Audio.PlayVoiceEvent(audio.VoiceLose, 0)
					}
				}
				if dc.LastConfig.TowerFloor > 0 && st.Winner == 0 {
					if prog, err := data.RecordPvETowerClear(dc.App.Root, dc.LastConfig.TowerFloor, st.Turn); err == nil {
						p := prog
						dc.App.TowerProgress.Set(&p)
						dc.App.ShowToast(fmt.Sprintf("PvE Tower Floor %d Cleared!", dc.LastConfig.TowerFloor))
					}
				}
				dc.App.RecordMatch(data.MatchRecord{
					Timestamp:         time.Now(),
					Mode:              dc.Session.Mode,
					DeckName:          deckName,
					Opponent:          st.PlayerNames[1],
					OpponentArchetype: oppArchetype,
					WentFirst:         st.LocalPlayer == 0,
					CoinKnown:         st.CoinKnown,
					WonCoin:           st.WonCoin,
					Won:               st.Winner == 0,
					Turns:             st.Turn,
					FinalLP0:          st.LP[0],
					FinalLP1:          st.LP[1],
					ReplayPath:        dc.Session.LastSavedReplayPath,
				})
			}
		}
	})
}

func (dc *DuelController) rememberZoneElement(con int, loc uint32, seq int, el ui.Element) {
	if dc.zoneElements == nil || loc == 0 {
		return
	}
	dc.zoneElements[zoneAnchorRef(con, loc, seq)] = el
}

func zoneAnchorRef(con int, loc uint32, seq int) duel.ZoneRef {
	loc &^= duel.LocOverlay
	switch loc {
	case duel.LocDeck, duel.LocGrave, duel.LocRemoved, duel.LocExtra:
		seq = -1
	}
	return duel.ZoneRef{Con: con, Loc: loc, Seq: seq}
}

// windowZoneAnchors resolves the centers of the live field controls through
// the UI engine's actual ancestor poses, including the table's 3D perspective.
func (dc *DuelController) windowZoneAnchors() map[duel.ZoneRef]ui.Point {
	if len(dc.zoneElements) == 0 {
		return nil
	}
	anchors := make(map[duel.ZoneRef]ui.Point, len(dc.zoneElements))
	for ref, el := range dc.zoneElements {
		layout := el.LayoutBounds()
		if layout.W <= 0 || layout.H <= 0 {
			continue
		}
		x, y := el.LocalToWindow(layout.W*0.5, layout.H*0.5)
		anchors[ref] = ui.Point{X: x, Y: y}
	}
	return anchors
}

func (dc *DuelController) applyReplaySettings(sess *duel.Session) {
	if sess == nil || (sess.Mode != "solo" && sess.Mode != "online") {
		return
	}
	a := dc.App
	sess.SetReplayConfig(a.Root, a.SetAutoSaveReplay.Get(), a.autoSaveReplayLimit(), a.SetReplaySaveFormat.Get())
}

func (dc *DuelController) wireSessionAudio(sess *duel.Session) {
	if sess == nil || sess.State == nil {
		return
	}
	dc.applyReplaySettings(sess)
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
	dc.bossBGMPlayed.Store(false)
	dc.autoRPSSent = false
	dc.autoTPApplied = false
	sess.State.OnVisual = func(ev duel.VisualEvent) {
		noAnim := dc.App != nil && dc.App.SetNoAnimations != nil && dc.App.SetNoAnimations.Peek()
		suppress := dc.App != nil && dc.App.SetSuppressHeavyFX != nil && dc.App.SetSuppressHeavyFX.Peek()
		if dc.FX != nil && !noAnim {
			if !suppress || (ev.Kind != duel.VisualSummon && ev.Kind != duel.VisualSpSummon && ev.Kind != duel.VisualAttack && ev.Kind != duel.VisualBattle && ev.Kind != duel.VisualDamage && ev.Kind != duel.VisualTurn) {
				dc.FX.Push(ev)
			}
		}
		if !dc.bossBGMPlayed.Load() && ev.Code != 0 && (ev.Kind == duel.VisualSummon || ev.Kind == duel.VisualSpSummon || ev.Kind == duel.VisualFlipSummon) {
			code := ev.Code
			dc.App.uiDo(func() {
				if !dc.bossBGMPlayed.Load() {
					dc.tryTriggerBossBGM(sess, code)
				}
			})
		}
		if dc.App != nil && dc.App.Audio != nil {
			switch ev.Kind {
			case duel.VisualSummon, duel.VisualFlipSummon:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceSummon, ev.Code)
			case duel.VisualSpSummon:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceSpSummon, ev.Code)
			case duel.VisualAttack:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceAttack, ev.Code)
			case duel.VisualChain:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceChain, ev.Code)
			case duel.VisualDamage:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceDamage, ev.Code)
			case duel.VisualDraw:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceDraw, ev.Code)
			case duel.VisualTurn:
				dc.App.Audio.PlayVoiceEvent(audio.VoiceTurnStart, 0)
			}
		}
	}
	if dc.App != nil && sess.Mode != "replay" {
		paceMode := dc.App.SetDuelPace.Get()
		if dc.LastConfig.PaceOverride != "" {
			paceMode = dc.LastConfig.PaceOverride
		}
		sess.SetPaceScale(dc.App.effectiveDuelPaceScale(paceMode))
		delayOn := dc.App.SetFakeDelay != nil && dc.App.SetFakeDelay.Get()
		sess.SetDelayChain(delayOn)
		dc.DelayChain.Set(delayOn)
		startChain := duel.ChainModeAuto
		if dc.App.SetStartDuelChainMode != nil {
			startChain = sess.SetStartDuelChainMode(dc.App.SetStartDuelChainMode.Get())
		}
		dc.ChainMode.Set(startChain)
		if dc.App.SetAutoResetChainOn != nil {
			sess.SetAutoResetChainOn(dc.App.SetAutoResetChainOn.Get())
		}
		if dc.App.SetMouseHoldChain != nil {
			sess.SetMouseHoldChain(dc.App.SetMouseHoldChain.Get())
		}
		if dc.App.SetAutoPickBlindFacedown != nil {
			sess.SetAutoPickBlindFacedown(dc.App.SetAutoPickBlindFacedown.Get())
		}
		if dc.App.SetAutoSkipSingleTarget != nil {
			sess.SetAutoSkipSingleTarget(dc.App.SetAutoSkipSingleTarget.Get())
		}
		if dc.App.SetSelfChainBlacklist != nil {
			sess.SetSelfChainBlacklist(dc.App.SetSelfChainBlacklist.Get())
		}
		autoM := dc.App.SetAutoMonsterPlace != nil && dc.App.SetAutoMonsterPlace.Get()
		autoST := dc.App.SetAutoSTPlace != nil && dc.App.SetAutoSTPlace.Get()
		randP := dc.App.SetRandomizePlace != nil && dc.App.SetRandomizePlace.Get()
		sess.SetAutoPlace(autoM, autoST, randP)
		dc.AutoPlace.Set(autoM || autoST)
		dc.TouchHoldOverride.Set("")
		if (sess.Mode == "handtest" || sess.Mode == "puzzle") && dc.App.Dispatch != nil {
			sess.SetAsyncPump(true)
		}
		dc.startHoldWatcher(sess)
	}
}

func (dc *DuelController) stopHoldWatcher() {
	if dc.holdWatchStop != nil {
		close(dc.holdWatchStop)
		dc.holdWatchStop = nil
	}
	if dc.ChainHoldBadge != nil {
		dc.ChainHoldBadge.Set("")
	}
}

func (dc *DuelController) startHoldWatcher(sess *duel.Session) {
	dc.stopHoldWatcher()
	if sess == nil || dc.App == nil || dc.App.Dispatch == nil {
		return
	}
	stop := make(chan struct{})
	dc.holdWatchStop = stop
	dispatch := dc.App.Dispatch
	var pending atomic.Bool
	// Even Signal.Get registers dependencies on MyGo's active UI effect.
	// Reading it on the ticker thread can corrupt the board during a rebuild.
	poll := func() {
		defer pending.Store(false)
		if dc.holdWatchStop != stop || dc.Session != sess {
			return // queued before leaving or restarting the duel
		}
		inputBusy := dc.ChatInput.Get() != "" || dc.AnnounceQuery.Get() != "" || dc.PileQuery.Get() != "" || dc.SaveReplayOpen.Get() || dc.SavePuzzleOpen.Get()
		sess.SetChainHoldInputPaused(inputBusy)
		if nextHold := sess.ActiveChainHold(); dc.ChainHoldBadge.Get() != nextHold {
			dc.ChainHoldBadge.Set(nextHold)
		}
		if nextMode := sess.GetChainMode(); dc.ChainMode.Get() != nextMode {
			dc.ChainMode.Set(nextMode)
		}
	}
	go func() {
		ticker := time.NewTicker(60 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if pending.CompareAndSwap(false, true) {
					dispatch(poll)
				}
			}
		}
	}()
}

func (dc *DuelController) Start(cfg DuelLaunchConfig) {
	dc.resetSolver()
	if dc.App != nil && dc.App.Audio != nil {
		// Pre-warm duel SFX lazily when entering a duel instead of on app launch (~5 MB RAM saved at idle).
		go dc.App.Audio.PreloadSFX()
	}
	cfg.Core = dc.App.coreForDuel(cfg)
	if dc.App != nil {
		dc.App.SetActiveReplayMode(cfg.Mode == "replay")
	}
	seq := dc.startSeq.Add(1)
	dc.stopHoldWatcher()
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
	dc.ChatInput.Set("")
	dc.App.DuelMobileSheet.Set(false)
	dc.MenuCardKey.Set("")
	dc.SelectedCard.Set(nil)
	dc.DraggingCard.Set(nil)
	dc.DragHoverZone.Set(dragHoverState{})
	dc.HoverTargetChoice.Set(hoverTargetState{})
	dc.HoverChainLink.Set(0)
	dc.HandtrapDrawerOpen.Set(false)
	dc.PromptPeekBoard.Set(false)
	dc.PhaseBarOpen.Set(false)
	dc.lastPromptKind = duel.PromptNone
	dc.lastPromptSeq = 0
	dc.promptAppearedAt = time.Time{}
	dc.lastPhase = 0
	dc.ActivatingSource = nil
	dc.ActivatingCode = 0
	dc.PendingDropZone = nil
	dc.PendingAttackTarget = nil
	dc.ConfirmSurrender.Set(false)
	dc.PileModalOpen.Set(false)
	dc.SaveReplayOpen.Set(false)
	dc.QuickDeckOpen.Set(false)
	dc.QuickDeckQuery.Set("")
	dc.QuickDeckDraft = nil
	dc.SettingsOpen.Set(false)
	dc.AnnounceQuery.Set("")
	dc.AnnounceMask = 0
	dc.CounterAlloc = map[int]int{}
	dc.SortOrder = nil
	dc.ChainMode.Set("auto")
	dc.PeekOppHand.Set(cfg.PeekOpponentHand)
	dc.TakeOverOpp.Set(cfg.TakeOverOpponent)
	dc.AutoPilot.Set(cfg.CPUvsCPU)
	if dc.ReplayVis != nil {
		dc.ReplayVis.Set(duel.ReplayVisAll)
	}

	db := dc.App.GetDBForProfile(cfg.Core.DBProfile())
	pDeck := cfg.PlayerDeck
	if pDeck == nil || len(pDeck.Main) == 0 {
		if names := data.ListDecks(dc.App.Root); len(names) > 0 {
			pDeck, _ = data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), names[0]+".ydk"))
		}
	}

	switch cfg.Mode {
	case "replay":
		var sess *duel.Session
		var err error
		if cfg.ReplayPreview != nil {
			sess, err = cfg.ReplayPreview.StartPlayback(dc.App.Root, db, dc.bump, dc.App.Dispatch)
		} else {
			sess, err = duel.StartReplayWithDispatch(dc.App.Root, db, cfg.ReplayPath, dc.bump, dc.App.Dispatch)
		}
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
		if cfg.ReplaySeekPkt > 0 {
			sess.ReplayJumpTo(cfg.ReplaySeekPkt)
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
		sess, err := duel.StartHandTestWithPracticeOptions(
			dc.App.Root, db, duel.HandTestOptions{
				Core:                 cfg.Core,
				PlayerName:           cfg.PlayerName,
				Deck:                 pDeck,
				StartLP:              cfg.StartLP,
				StartHand:            cfg.StartHand,
				Rule:                 cfg.MasterRule,
				NoShuffle:            cfg.NoShuffle,
				PlayerStartingHand:   cfg.PlayerStartingHand,
				OpponentStartingHand: cfg.OpponentStartingHand,
				InjectOpponentHand:   cfg.InjectOpponentHand,
				PeekOpponentHand:     cfg.PeekOpponentHand,
				TakeOverOpponent:     cfg.TakeOverOpponent,
			}, dc.bump,
		)
		if err != nil {
			dc.App.DuelActive.Set(false)
			dc.App.ShowToast("Test Hand error: " + err.Error())
			dc.App.SwitchTab(TabDeck)
			return
		}
		dc.Session = sess
		dc.solver = newSolverPanel(dc.App, sess, cfg)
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
		connect := func() {
			var sess *duel.Session
			var err error
			if cfg.LocalRoom != nil {
				sess, err = duel.StartHostedRoom(dc.App.Root, db, *cfg.LocalRoom, cfg.PlayerName, pDeck, dc.bump, dc.App.Dispatch)
			} else {
				sess, err = duel.StartOnlineWithDispatch(
					db, cfg.Title, cfg.Host, cfg.Port, cfg.GameID, cfg.Pass,
					cfg.IsSrvPro, cfg.PlayerName, pDeck,
					dc.bump,
					dc.App.Dispatch,
					cfg.CreateRoom,
					cfg.SrvProVersion,
				)
				if err == nil && sess != nil && cfg.QuickMatch != nil && cfg.QuickMatch.AutoReady {
					sess.SetAutoReady(true)
				}
			}
			dc.App.uiDo(func() {
				if dc.startSeq.Load() != seq || err != nil {
					if sess != nil {
						sess.Close()
					}
					if dc.startSeq.Load() == seq {
						dc.App.DuelActive.Set(false)
						dc.App.SwitchTab(TabServers)
						dc.App.ShowToast("Connection failed: " + err.Error())
					}
					return
				}
				dc.Session = sess
				sess.SetOnlineCPU(dc.App.Config.OnlineCPULevel, dc.App.Config.OnlineCPUStyle)
				dc.wireSessionAudio(sess)
				dc.bump()
			})
		}
		if dc.App.Dispatch != nil {
			go connect()
		} else {
			connect()
		}
		return
	}

	// Local Solo uses the selected core and EDOPBot or the built-in fallback.
	var botDeck *data.Deck
	if cfg.BotDeck != nil {
		botDeck = cfg.BotDeck.Clone()
	} else if cfg.BotMode == "deck" && cfg.BotDeckPath != "" {
		botDeck, _ = data.LoadDeck(cfg.BotDeckPath)
	}
	soloOpts := duel.SoloOptions{
		Title:                cfg.Title,
		PlayerName:           cfg.PlayerName,
		PlayerDeck:           pDeck,
		BotDeck:              botDeck,
		BotDeckPath:          cfg.BotDeckPath,
		BotArchetype:         cfg.BotArchetype,
		Format:               cfg.Format,
		Banlist:              cfg.Banlist,
		DisableAutoSave:      !dc.App.SetAutoSaveReplay.Get(),
		AutoSaveReplayLimit:  dc.App.autoSaveReplayLimit(),
		ReplaySaveFormat:     data.NormalizeReplaySaveFormat(dc.App.SetReplaySaveFormat.Get()),
		StartLP:              cfg.StartLP,
		StartHand:            cfg.StartHand,
		GoFirstMode:          cfg.GoFirstMode,
		NoShuffle:            cfg.NoShuffle,
		Core:                 cfg.Core,
		BotEngine:            cfg.BotEngine,
		BotThinkMs:           cfg.BotThinkMs,
		BotStyle:             cfg.BotStyle,
		BotExplain:           cfg.BotExplain,
		PreviousResponses:    cfg.soloResponses,
		AsyncPump:            dc.App.Dispatch != nil,
		PaceScale:            dc.App.effectiveDuelPaceScale(dc.App.SetDuelPace.Get()),
		PlayerStartingHand:   cfg.PlayerStartingHand,
		OpponentStartingHand: cfg.OpponentStartingHand,
		InjectOpponentHand:   cfg.InjectOpponentHand,
		PeekOpponentHand:     cfg.PeekOpponentHand,
		TakeOverOpponent:     cfg.TakeOverOpponent,
		DualControl:          cfg.DualControl,
		PassOnlyWall:         cfg.PassOnlyWall,
		CPUvsCPU:             cfg.CPUvsCPU,
		CasualAI:             cfg.CasualAI,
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
			dc.App.SwitchTab(TabSolo)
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
			for _, hc := range sess.State.Hand[0] {
				dc.App.Art.Get(hc.Code)
			}
		}
		dc.bump()
	}

	// Start duel BGM immediately so music plays with zero wait during EDOPBot startup.
	if dc.App.Audio != nil {
		dc.App.Audio.PlayBGM(audio.BGMDuel)
	}
	// Even when going first, a hand trap can make the opening pump wait for
	// EDOPBot. Keep that wait and any profile indexing off the UI thread.
	if dc.App.Dispatch != nil {
		dc.App.SoloStatus.Set("Preparing duel…")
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

func (dc *DuelController) retrySameSoloHand() {
	if dc.Session == nil {
		return
	}
	pDeal, bDeal, goFirst, startHand, ok := dc.Session.SoloDealtDeal()
	if !ok {
		return
	}
	retryCfg := dc.LastConfig
	retryCfg.Mode = "solo"
	retryCfg.PlayerDeck = pDeal
	retryCfg.BotMode = "deck"
	retryCfg.BotDeck = bDeal
	retryCfg.BotDeckPath = ""
	retryCfg.BotArchetype = ""
	retryCfg.RandomOpponent = false
	retryCfg.GoFirstMode = goFirst
	retryCfg.StartHand = startHand
	retryCfg.NoShuffle = true
	retryCfg.PlayerStartingHand = nil
	retryCfg.OpponentStartingHand = nil
	retryCfg.InjectOpponentHand = false
	dc.Start(retryCfg)
	if dc.App != nil {
		dc.App.ShowToast("Retrying exact same opening hand & deck order")
	}
}

func (dc *DuelController) Leave() {
	dc.startSeq.Add(1)
	dc.stopHoldWatcher()
	dc.resetSolver()
	mode := dc.LastConfig.Mode
	dc.ChatInput.Set("")
	dc.App.SoloStatus.Set("")
	if dc.Session != nil {
		mode = dc.Session.Mode
		dc.Session.Close()
		dc.Session = nil
	}
	if dc.App != nil {
		dc.App.SetActiveReplayMode(false)
	}
	dc.ConfirmSurrender.Set(false)
	dc.PileModalOpen.Set(false)
	dc.SaveReplayOpen.Set(false)
	dc.SelectedPlaces = nil
	dc.DraggingCard.Set(nil)
	dc.DragHoverZone.Set(dragHoverState{})
	dc.HoverTargetChoice.Set(hoverTargetState{})
	dc.HoverChainLink.Set(0)
	dc.HandtrapDrawerOpen.Set(false)
	dc.PromptPeekBoard.Set(false)
	dc.PhaseBarOpen.Set(false)
	dc.lastPromptKind = duel.PromptNone
	dc.lastPromptSeq = 0
	dc.promptAppearedAt = time.Time{}
	dc.lastPhase = 0
	dc.ActivatingSource = nil
	dc.ActivatingCode = 0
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
		dc.App.RefreshRooms()
	default:
		dc.App.SwitchTab(TabSolo)
	}
	dc.bump()
}

func (dc *DuelController) Render() {
	ui.Dynamic(func() {
		_ = dc.Version.Get()
		dc.bindDuelModeShortcuts()
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if dc.App.ArtLightboxFullScreen != nil && dc.App.ArtLightboxFullScreen.Get() {
			dc.App.ArtLightboxFullScreen.Set(false)
			return
		}
		if dc.App.ArtLightboxOpen != nil && dc.App.ArtLightboxOpen.Get() {
			dc.App.CloseCardArtLightbox()
			return
		}
		if dc.App.FullSettingsOpen != nil && dc.App.FullSettingsOpen.Get() {
			dc.App.FullSettingsOpen.Set(false)
			return
		}
		if dc.PileModalOpen.Get() || dc.SaveReplayOpen.Get() || dc.ReplayDecksOpen.Get() || dc.SavePuzzleOpen.Get() || dc.SettingsOpen.Get() || dc.ConfirmSurrender.Get() || dc.QuickDeckOpen.Get() {
			dc.PileModalOpen.Set(false)
			dc.SaveReplayOpen.Set(false)
			dc.ReplayDecksOpen.Set(false)
			dc.SavePuzzleOpen.Set(false)
			dc.SettingsOpen.Set(false)
			dc.ConfirmSurrender.Set(false)
			dc.QuickDeckOpen.Set(false)
			return
		}
		if dc.MenuCardKey.Get() != "" {
			dc.MenuCardKey.Set("")
			return
		}
		if dc.App.EscMenuOpen.Get() {
			dc.App.EscMenuOpen.Set(false)
			return
		}
		if dc.PhaseBarOpen.Peek() {
			dc.PhaseBarOpen.Set(false)
			return
		}
		if dc.DraggingCard.Get() != nil || dc.PendingAttackTarget != nil || dc.PendingDropZone != nil {
			if dc.Session != nil && dc.Session.State != nil {
				dc.handleRightClickCancel(dc.Session.State)
			}
			return
		}
		dc.App.EscMenuOpen.Set(true)
	})

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			defer func() {
				if r := recover(); r != nil {
					root := ""
					if dc.App != nil {
						root = dc.App.Root
					}
					duel.LogCrash(root, "DuelController.Render", r)
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(theme.ColorCanvas)).Children(func() {
						ui.Text(fmt.Sprintf("Recovered from duel render error: %v", r)).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.TextPrimary))
					})
				}
			}()
			_ = dc.Version.Get()
			_ = dc.App.Art.Version.Get()
			if dc.Session == nil || dc.Session.State == nil {
				if dc.App.DuelActive.Get() {
					label := dc.App.T("duel.preparing")
					icon := theme.IconBot
					if dc.LastConfig.Mode == "online" {
						label = dc.App.T("duel.connecting")
						icon = theme.IconGlobe
					}
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16)).Children(func() {
						ui.Icon(icon).Style(s.Width(30), s.Height(30), s.TextColor(theme.ColorAccentBright))
						ui.Text(label).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Text(dc.LastConfig.Title).Style(s.FontSize(13), s.TextColor(theme.InkSecondary))
						ui.Button(dc.App.T("common.cancel")).OnClick(dc.Leave)
					})
					return
				}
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
					compact := compactDuel()
					// 1. Compact Mobile Top HUD (desktop uses floating translucent pills over a full-bleed arena)
					if compact {
						dc.renderTopHUD(st, true)
					}

					// 2. Main Area: Left Card & Chat Sidebar + Full-Bleed 3D Duel Arena with Floating HUD
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
						if !compact {
							dc.renderDuelSideRail(st, false)
						}
						dc.renderArenaPlaymat(st, compact)
					})

					// 3. Dedicated Bottom Replay Dock (full-width, zero clipping)
					if dc.Session.Mode == "replay" {
						dc.renderReplayBottomDock()
					}
				})

				// 2.5. Compact-mode toggleable Inspector/Log sheet (390px)
				ui.Dynamic(func() {
					if !compactDuel() || !dc.App.DuelMobileSheet.Get() {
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
								ui.Text(dc.App.T("duel.battle_log")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								ui.Button(dc.App.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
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

				// 5. Surrender Confirmation, Save Replay, Replay Decks, Save Puzzle & In-Match Settings Modals
				dc.renderSurrenderConfirm()
				dc.renderSaveReplayModal()
				dc.renderReplayDecksModal()
				dc.renderSavePuzzleModal()
				if dc.solver != nil {
					dc.renderSolver()
				}
				dc.renderDuelSettingsModal()
			})
		})
	})
}

func (dc *DuelController) rejoinOnlineRoom() {
	if dc == nil || dc.LastConfig.Mode != "online" {
		return
	}
	cfg := dc.LastConfig
	if dc.Session != nil {
		// Preserve any quick-edit or side-deck changes made during the session.
		if active := dc.Session.ActiveDeckClone(); active != nil && len(active.Main) > 0 {
			cfg.PlayerDeck = active
		}
		ls := dc.Session.LobbySnapshot()
		if !cfg.IsSrvPro && cfg.GameID == 0 && ls.RoomID != 0 {
			cfg.GameID = ls.RoomID
			cfg.CreateRoom = nil
		}
	}
	dc.Start(cfg)
}

func onlineRTTColor(rttMs int) s.Color {
	switch {
	case rttMs <= 0:
		return theme.TextDim
	case rttMs < 80:
		return theme.StatusEmerald
	case rttMs <= 160:
		return theme.MillenniumGold
	default:
		return theme.DuelCrimson
	}
}

func (dc *DuelController) renderOnlineNetHUD(st *duel.DuelState, compact bool) {
	if st == nil || !st.IsOnline {
		return
	}
	padV, padH := float32(3), float32(7)
	fontSz := float32(11)
	if compact {
		padV, padH = 4, 8
		fontSz = 11.5
	}
	if st.Reconnecting {
		lbl := fmt.Sprintf("Reconnecting %d/%d...", max(1, st.ReconnectAttempt), max(1, st.ReconnectMax))
		if compact {
			lbl = fmt.Sprintf("Reconn %d/%d", max(1, st.ReconnectAttempt), max(1, st.ReconnectMax))
		}
		ui.Box().Tooltip("Attempting to reclaim your live online duel seat...").Style(
			s.Padding(padV, padH), s.Radius(6),
			s.Background(theme.CatPeach.Alpha(0.20)),
			s.BorderWidth(1), s.BorderColor(theme.CatPeach.Alpha(0.80)),
		).Children(func() {
			ui.Text(lbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(theme.CatPeach))
		})
		return
	}
	if st.Disconnected {
		canInPlace := dc.Session != nil && dc.Session.CanReconnectMidDuel()
		tip := "Connection lost — click to rejoin the room."
		if canInPlace {
			tip = "Connection interrupted mid-duel — click to reclaim your live seat without resetting the board."
		} else if st.DisconnectReason != "" {
			tip = fmt.Sprintf("Disconnected (%s) — click to rejoin.", st.DisconnectReason)
		}
		ui.Box().Tooltip(tip).Style(
			s.Padding(padV, padH), s.Radius(6),
			s.Background(theme.DuelCrimson.Alpha(0.18)),
			s.BorderWidth(1), s.BorderColor(theme.DuelCrimson.Alpha(0.75)),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.DuelCrimson.Alpha(0.32))),
		).OnClick(func() {
			if dc.Session != nil && dc.Session.CanReconnectMidDuel() {
				sess := dc.Session
				go func() {
					if err := sess.ReconnectOnline(); err != nil && dc.App != nil {
						dc.App.ShowToast("Reconnect failed: " + err.Error())
					}
				}()
				return
			}
			dc.rejoinOnlineRoom()
		}).Children(func() {
			ui.Text(dc.App.T("duel.rejoin")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(theme.DuelCrimson))
		})
		return
	}
	if st.NetStalled {
		label := fmt.Sprintf("STALL %ds", max(1, st.NetStallSec))
		if !compact {
			label = fmt.Sprintf("Stalled %ds · Rejoin", max(1, st.NetStallSec))
		}
		ui.Box().Tooltip("No response from server — click to reconnect.").Style(
			s.Padding(padV, padH), s.Radius(6),
			s.Background(theme.CatPeach.Alpha(0.20)),
			s.BorderWidth(1), s.BorderColor(theme.CatPeach.Alpha(0.80)),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.CatPeach.Alpha(0.34))),
		).OnClick(func() {
			dc.rejoinOnlineRoom()
		}).Children(func() {
			ui.Text(label).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(theme.CatPeach))
		})
		return
	}
	if st.NetRTTMs <= 0 {
		return
	}
	col := onlineRTTColor(st.NetRTTMs)
	label := fmt.Sprintf("%dms", st.NetRTTMs)
	if !compact {
		if st.NetTransport == "WS" || st.NetTransport == "WSS" {
			label = fmt.Sprintf("%s %dms", st.NetTransport, st.NetRTTMs)
		}
		if st.NetJitterMs >= 4 {
			label += fmt.Sprintf(" ±%d", st.NetJitterMs)
		}
	}
	tip := fmt.Sprintf("Transport: %s · RTT: %dms · Jitter: ±%dms", st.NetTransport, st.NetRTTMs, st.NetJitterMs)
	ui.Row().Tooltip(tip).Style(
		s.Padding(padV, padH), s.Radius(6), s.Align(s.Center), s.Gap(5),
		s.Background(s.RGBA(18, 24, 40, 0.92)),
		s.BorderWidth(1), s.BorderColor(col.Alpha(0.65)),
	).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col))
		ui.Text(label).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(col))
	})
}

func (dc *DuelController) renderSurrenderConfirm() {
	ui.Dialog(dc.ConfirmSurrender, func(panel ui.Element) {
		styleDuelDialog(panel, 384)
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			duelDialogHeading(theme.IconExit, dc.App.T("duel.surrender_title"), theme.DuelCrimson)
		})
		ui.Text(dc.App.T("duel.surrender_body")).Style(s.FontSize(13), s.TextColor(theme.TextSecondary))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(10)).Children(func() {
			ui.Button(dc.App.T("duel.keep_playing")).Style(s.Padding(8, 14)).OnClick(func() {
				dc.ConfirmSurrender.Set(false)
			})
			ui.Button(dc.App.T("duel.surrender")).Style(s.Padding(8, 14), s.Background(theme.DuelCrimson.Alpha(0.16)), s.BorderColor(theme.DuelCrimson.Alpha(0.66)), s.TextColor(theme.DuelCrimson), s.Hover(s.Background(theme.DuelCrimson.Alpha(0.30)))).OnClick(func() {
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
		styleDuelDialog(panel, 440)
		curFmt := data.NormalizeReplaySaveFormat(dc.SaveReplayFormat.Get())
		extPill := "." + curFmt
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			duelDialogHeading(theme.IconSave, dc.App.T("duel.save_replay_title"), theme.ColorAccentBright)
			renderSmallPill(extPill, theme.DuelCyan, theme.DuelCyan.Alpha(0.1), theme.DuelCyan.Alpha(0.3))
		})
		ui.TextInput(dc.SaveReplayName).Placeholder(dc.App.T("duel.replay_filename")).Style(s.Width(s.Fill))
		// Format selector (.yrpX Stream vs .yrp3d Neos/MDPro3)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("Format").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				for _, opt := range []struct {
					id  string
					lbl string
				}{
					{"yrpX", ".yrpX (Stream)"},
					{"yrp3d", ".yrp3d (Neos / MDPro3)"},
				} {
					o := opt
					if curFmt == o.id {
						ui.PrimaryButton(o.lbl).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
							dc.SaveReplayFormat.Set(o.id)
						})
					} else {
						ui.Button(o.lbl).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
							dc.SaveReplayFormat.Set(o.id)
						})
					}
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(dc.App.T("common.cancel")).OnClick(func() { dc.SaveReplayOpen.Set(false) })
			ui.PrimaryButton(dc.App.T("common.save")).OnClick(func() {
				if dc.Session == nil {
					return
				}
				dest, err := dc.Session.SaveReplayWithFormat(dc.SaveReplayName.Get(), dc.SaveReplayFormat.Get())
				if err != nil {
					dc.App.ShowToast(dc.App.Tf("duel.toast_replay_save_err", err.Error()))
					return
				}
				dc.SaveReplayOpen.Set(false)
				dc.App.RefreshReplays()
				dc.App.ShowToast(dc.App.Tf("common.saved_fmt", filepath.Base(dest)))
			})
		})
	})
}

func (dc *DuelController) ensureReplayDecks() []duel.ExtractedReplayDeck {
	sess := dc.Session
	if sess == nil || sess.ReplayFile == nil {
		return nil
	}
	rf := sess.ReplayFile
	key := rf.Path
	if key == "" {
		key = rf.Name
	}
	if dc.replayDecksPath == key && len(dc.replayDecksCache) > 0 {
		return dc.replayDecksCache
	}
	dc.replayDecksPath = key
	dc.replayDecksCache = rf.ExtractDecks(dc.App.GetDB())
	return dc.replayDecksCache
}

func (dc *DuelController) renderReplayDecksModal() {
	ui.Dialog(dc.ReplayDecksOpen, func(panel ui.Element) {
		styleDuelDialog(panel, 600)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			duelDialogHeading(theme.IconCards, "Replay Decks", theme.ColorAccentBright)
			ui.Button(dc.App.T("common.close")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
				dc.ReplayDecksOpen.Set(false)
			})
		})
		sess := dc.Session
		if sess == nil || sess.ReplayFile == nil {
			ui.Text("No replay loaded.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
			return
		}
		rf := sess.ReplayFile
		decks := dc.ensureReplayDecks()
		if len(decks) == 0 {
			ui.Text("No deck cards could be extracted from this replay file.").Style(
				s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted),
			)
			return
		}
		oppSeat := rf.OpponentSeat(dc.App.replayLocalAliases()...)
		for _, rd := range decks {
			deckCopy := rd
			isOpp := deckCopy.Seat == oppSeat
			seatTag := "YOU"
			seatBg, seatFg := theme.AccentSubtle, theme.ColorAccentBright
			if isOpp {
				seatTag = "OPP"
				seatBg, seatFg = theme.DuelCrimson.Alpha(0.18), theme.DuelCrimson
			}
			sourceTag := "Full"
			srcBg, srcFg := theme.StatusEmerald.Alpha(0.18), theme.StatusEmerald
			if deckCopy.Partial {
				sourceTag = "Observed"
				srcBg, srcFg = theme.MillenniumGold.Alpha(0.18), theme.MillenniumGoldBright
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true),
				s.Padding(8, 10), s.Radius(6),
				s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
				s.Gap(8),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(160), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						renderSmallPill(seatTag, seatFg, seatBg, seatFg.Alpha(0.55))
						ui.Text(fmt.Sprintf("P%d · %s", deckCopy.Seat+1, dc.App.DisplayPlayerName(deckCopy.PlayerName, isOpp))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
						renderSmallPill(sourceTag, srcFg, srcBg, srcFg.Alpha(0.55))
					})
					ui.Text(fmt.Sprintf("Main: %d · Extra: %d", len(deckCopy.Main), len(deckCopy.Extra))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(5)).Children(func() {
					buildDeck := func() *data.Deck {
						prefix := fmt.Sprintf("%s_P%d", rf.Name, deckCopy.Seat+1)
						if isOpp {
							prefix = fmt.Sprintf("Opp_%s", deckCopy.PlayerName)
						}
						if deckCopy.Partial {
							prefix += "_observed"
						}
						return &data.Deck{
							Name:  data.SanitizeDeckName(prefix),
							Main:  append([]uint32(nil), deckCopy.Main...),
							Extra: append([]uint32(nil), deckCopy.Extra...),
						}
					}
					ui.PrimaryButton("Copy to Editor").Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
						saved, err := data.SaveDeckCopy(dc.App.Root, buildDeck(), dc.App.GetDB(), dc.App.SetAddCardNames.Get())
						if err != nil {
							dc.App.ShowToast("Save deck failed: " + err.Error())
							return
						}
						_ = data.WriteClipboard(data.ExportYDKE(saved))
						dc.ReplayDecksOpen.Set(false)
						dc.App.RefreshDeckList(saved.Name)
						if !dc.App.DeckDirty.Get() {
							dc.Leave()
							dc.App.SwitchTab(TabDeck)
						}
						dc.App.ShowToast("Copied deck: " + saved.Name + ".ydk (+ YDKE)")
					})
					ui.Button("Copy YDKE").Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
						ydke := data.ExportYDKE(buildDeck())
						if err := data.WriteClipboard(ydke); err != nil {
							dc.App.ShowToast("Copy YDKE failed: " + err.Error())
							return
						}
						dc.App.ShowToast("Copied YDKE for " + deckCopy.PlayerName)
					})
					ui.Button("Save .ydk").Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
						saved, err := data.SaveDeckCopy(dc.App.Root, buildDeck(), dc.App.GetDB(), dc.App.SetAddCardNames.Get())
						if err != nil {
							dc.App.ShowToast("Save deck failed: " + err.Error())
							return
						}
						dc.App.RefreshDeckList(saved.Name)
						dc.App.ShowToast("Saved deck: " + saved.Name + ".ydk")
					})
					if len(deckCopy.Main) > 0 {
						ui.Button(dc.App.T("duel.practice_deck")).Style(s.Padding(4, 8), s.FontSize(10.5)).OnClick(func() {
							pDeck := buildDeck()
							dc.ReplayDecksOpen.Set(false)
							dc.Start(DuelLaunchConfig{
								Mode:       "handtest",
								PlayerDeck: pDeck,
								StartLP:    int(rf.StartLP),
								StartHand:  int(rf.StartHand),
								MasterRule: "MR5",
							})
						})
					}
				})
			})
		}
	})
}

func (dc *DuelController) tryTriggerBossBGM(sess *duel.Session, summonedCode uint32) {
	if dc.App == nil || dc.App.Audio == nil || sess == nil {
		return
	}
	// 1. Check per-deck custom Boss BGM first
	if dc.App.DeckOrganizer != nil {
		deckName := ""
		if sess.ActiveDeck != nil && sess.ActiveDeck.Name != "" {
			deckName = sess.ActiveDeck.Name
		} else if d := dc.App.CurrentDeck.Get(); d != nil && d.Name != "" {
			deckName = d.Name
		}
		if deckName != "" {
			if org := dc.App.DeckOrganizer.Get(); org != nil {
				meta := org.GetMeta(deckName)
				if meta.BossCardCode != 0 && meta.BossBGMPath != "" && meta.BossCardCode == summonedCode {
					dc.bossBGMPlayed.Store(true)
					dc.App.Audio.PlayTrack(meta.BossBGMPath, audio.BGMCustom)
					trackName := strings.TrimSuffix(filepath.Base(meta.BossBGMPath), filepath.Ext(meta.BossBGMPath))
					dc.App.uiDo(func() {
						dc.App.ShowToast("♪ Boss Theme: " + trackName)
					})
					return
				}
			}
		}
	}
	// 2. Global Custom Boss Ace BGM trigger
	if dc.App.SetBossCardCode != nil && dc.App.SetBossCardCode.Get() != 0 && dc.App.SetBossCardCode.Get() == summonedCode {
		dc.bossBGMPlayed.Store(true)
		dc.App.Audio.PlayBGM(audio.BGMAdvantage)
		bossName := "Boss Ace"
		if db := dc.App.GetDB(); db != nil {
			if c := db.Cards[summonedCode]; c != nil && c.Name != "" {
				bossName = c.Name
			}
		}
		dc.App.uiDo(func() {
			dc.App.ShowToast("♪ Ace Summon Theme: " + bossName)
		})
	}
}

func (dc *DuelController) openSavePuzzleModal() {
	defName := "Custom_Puzzle_" + time.Now().Format("20060102_1504")
	if dc.Session != nil && dc.Session.State != nil && dc.Session.State.Title != "" {
		defName = data.SanitizeDeckName(dc.Session.State.Title) + "_T" + fmt.Sprintf("%d", dc.Session.State.Turn)
	}
	dc.SavePuzzleName.Set(defName)
	dc.SavePuzzleOpen.Set(true)
}

func (dc *DuelController) renderSavePuzzleModal() {
	ui.Dialog(dc.SavePuzzleOpen, func(panel ui.Element) {
		styleDuelDialog(panel, 440)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			duelDialogHeading(theme.IconCards, dc.App.T("duel.export_puzzle_title"), theme.ColorAccentBright)
			renderSmallPill(".lua", theme.DuelCyan, theme.DuelCyan.Alpha(0.1), theme.DuelCyan.Alpha(0.3))
		})
		ui.Text(dc.App.T("duel.export_puzzle_desc")).Style(s.FontSize(13), s.TextColor(theme.InkSecondary))
		ui.TextInput(dc.SavePuzzleName).Placeholder(dc.App.T("duel.puzzle_filename")).Style(s.Width(s.Fill))
		ui.TextInput(dc.SavePuzzleDesc).Placeholder(dc.App.T("duel.puzzle_desc_hint")).Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(dc.App.T("common.cancel")).OnClick(func() { dc.SavePuzzleOpen.Set(false) })
			ui.PrimaryButton(dc.App.T("duel.export_lua")).OnClick(func() {
				if dc.Session == nil || dc.Session.State == nil {
					return
				}
				luaSrc := duel.GeneratePuzzleLua(dc.Session.State, duel.PuzzleExportOptions{
					Title:                dc.SavePuzzleName.Get(),
					Description:          dc.SavePuzzleDesc.Get(),
					Author:               dc.App.SetNickname.Get(),
					AllowFirstTurnAttack: true,
					SimpleAI:             true,
					DuelRule:             5,
				})
				dest, err := duel.SavePuzzleLua(dc.App.Root, dc.SavePuzzleName.Get(), luaSrc)
				if err != nil {
					dc.App.ShowToast(dc.App.Tf("duel.toast_puzzle_export_err", err.Error()))
					return
				}
				dc.SavePuzzleOpen.Set(false)
				dc.App.Puzzles.Set(data.ListPuzzles(dc.App.Root))
				dc.App.ShowToast(dc.App.Tf("duel.toast_puzzle_saved", filepath.Base(dest)))
			})
		})
	})
}

func (dc *DuelController) renderDuelSettingsModal() {
	ui.Dialog(dc.SettingsOpen, func(panel ui.Element) {
		styleDuelDialog(panel, 496)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Shrink(0)).Children(func() {
			duelDialogHeading(theme.IconSettings, dc.App.T("duel.match_settings"), theme.ColorAccentBright)
			ui.Button("×").Style(s.Width(30), s.Height(30), s.FontSize(16)).OnClick(func() {
				dc.App.saveSettings()
				dc.SettingsOpen.Set(false)
			})
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(ui.Current().Size().Get().Height-160), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				dc.renderOnlineCPUSettings()
				matchSection(dc.App.T("duel.sec_field_cards"), func() {
					dc.App.renderDuelLayoutPicker()
					matchSettingRow(dc.App.T("duel.hand_arrangement"), dc.App.renderHandArrangement)
					matchSettingRow(dc.App.T("duel.perspective"), func() { dc.App.duelChoicePair(dc.App.SetField3D, dc.App.T("duel.field_2d"), dc.App.T("duel.field_3d")) })
					matchSettingRow(dc.App.T("duel.show_field_icons"), dc.App.renderFieldIconsSwitch)
					dc.App.renderFieldAppearance(matchSettingRow)
					matchSettingRow(dc.App.T("settings.show_fps"), dc.App.renderShowFPSSwitch)
					dc.App.matchToggle(dc.App.T("duel.field_spell_backdrop_3d"), dc.App.SetFieldSpellBackdrop, false)
					ui.Dynamic(func() {
						if !dc.App.SetFieldSpellBackdrop.Get() {
							return
						}
						_ = dc.App.Art.Version.Get()
						note := dc.App.T("duel.backdrop_active_note")
						if dc.App.Art.Playmat() != nil {
							note = dc.App.T("duel.backdrop_reset_mat_note")
						} else if !dc.App.SetField3D.Get() {
							note = dc.App.T("duel.backdrop_switch_3d_note")
						}
						ui.Text(note).Style(s.FontSize(11.5), s.TextColor(theme.TextSecondary))
					})
					matchSettingRow(dc.App.T("duel.custom_playmat"), func() { dc.App.renderFieldImagePicker(true) })
					matchSettingRow(dc.App.T("duel.menu_arena_bg"), func() { dc.App.renderFieldImagePicker(false) })
				})
				matchSection(dc.App.T("duel.sec_controls"), func() {
					matchSettingRow(dc.App.T("settings.auto_save_replay"), dc.App.renderReplayAutoSaveSwitch)
					matchSettingRow(dc.App.T("duel.duel_speed"), func() {
						ui.Dynamic(func() {
							pace := dc.App.SetDuelPace.Get()
							opts := []struct {
								id, lbl string
							}{
								{duel.DuelPaceSlow, dc.App.T("duel.pace_slow")},
								{duel.DuelPaceNormal, dc.App.T("duel.pace_normal")},
								{duel.DuelPaceFast, dc.App.T("duel.pace_fast")},
								{duel.DuelPaceTurbo, dc.App.T("duel.pace_turbo")},
							}
							for _, o := range opts {
								opt := o
								if pace == opt.id && !dc.App.noAnimations() {
									ui.PrimaryButton(opt.lbl).Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {})
								} else {
									ui.Button(opt.lbl).Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {
										if dc.App.SetNoAnimations != nil && dc.App.SetNoAnimations.Get() {
											dc.App.SetNoAnimations.Set(false)
										}
										dc.App.SetDuelPace.Set(opt.id)
										dc.App.saveSettings()
										if dc.Session != nil && dc.Session.Mode != "replay" {
											dc.Session.SetPaceScale(dc.App.effectiveDuelPaceScale(opt.id))
										}
									})
								}
							}
						})
					})

					matchSettingRow(dc.App.T("duel.no_animations"), func() {
						ui.Dynamic(func() {
							on := dc.App.noAnimations()
							text, fg, bg := dc.App.T("common.off"), theme.TextSecondary, theme.ColorSurfaceRaised
							if on {
								text, fg, bg = dc.App.T("common.on"), theme.DuelEmerald, theme.DuelEmerald.Alpha(0.13)
							}
							ui.Button(text).Style(s.Width(62), s.Padding(5, 8), s.FontSize(12), s.Radius(7), s.Background(bg), s.TextColor(fg), s.BorderColor(fg.Alpha(0.35)), s.Hover(s.BorderColor(fg))).OnClick(func() {
								next := !on
								if dc.App.SetNoAnimations != nil {
									dc.App.SetNoAnimations.Set(next)
								}
								dc.App.saveSettings()
								if next && dc.FX != nil {
									dc.FX.Clear()
								}
								if dc.Session != nil && dc.Session.Mode != "replay" {
									dc.Session.SetPaceScale(dc.App.effectiveDuelPaceScale(dc.App.SetDuelPace.Get()))
								}
								dc.bump()
							})
						})
					})

					dc.App.matchToggle(dc.App.T("duel.show_chain_buttons"), dc.App.SetHideChainButtons, true)
					dc.App.matchToggle(dc.App.T("duel.reduce_vfx"), dc.App.SetSuppressHeavyFX, false)
					dc.App.matchToggle(dc.App.T("duel.hide_player_names"), dc.App.SetStreamingMode, false)
				})

				matchSection(dc.App.T("duel.sec_audio_tools"), func() {
					matchSettingRow(dc.App.T("duel.sfx_volume"), func() {
						ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Slider(dc.App.SetSoundVol, 0, 1.5).Style(s.Grow(1), s.MinWidth(0))
							ui.Dynamic(func() {
								sv := dc.App.SetSoundVol.Get()
								if dc.App.Audio != nil {
									dc.App.Audio.ApplySettings(dc.App.SetEnableSound.Get(), dc.App.SetEnableMusic.Get(), sv, dc.App.SetMusicVol.Get())
								}
								ui.Text(fmt.Sprintf("%d%%", int(sv*100+0.5))).Style(s.Width(38), s.FontSize(11.5), s.TextColor(theme.TextSecondary))
							})
						})
					})
					matchSettingRow(dc.App.T("duel.music_volume"), func() {
						ui.Row().Style(s.Width(210), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Slider(dc.App.SetMusicVol, 0, 1.5).Style(s.Grow(1), s.MinWidth(0))
							ui.Dynamic(func() {
								mv := dc.App.SetMusicVol.Get()
								if dc.App.Audio != nil {
									dc.App.Audio.ApplySettings(dc.App.SetEnableSound.Get(), dc.App.SetEnableMusic.Get(), dc.App.SetSoundVol.Get(), mv)
								}
								ui.Text(fmt.Sprintf("%d%%", int(mv*100+0.5))).Style(s.Width(38), s.FontSize(11.5), s.TextColor(theme.TextSecondary))
							})
						})
					})
					matchSettingRow(dc.App.T("duel.sound_music"), func() {
						ui.Dynamic(func() {
							lbl := dc.App.T("jukebox.mute")
							if dc.App.AudioMuted.Get() {
								lbl = dc.App.T("jukebox.unmute")
							}
							ui.Button(lbl).Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
								dc.App.ToggleMute()
							})
						})
						ui.Button(dc.App.T("nav.jukebox")).Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
							dc.SettingsOpen.Set(false)
							dc.App.JukeboxOpen.Set(true)
						})
					})

					matchSettingRow(dc.App.T("duel.search_card_zones"), func() {
						ui.Button(dc.App.T("duel.open_zones")).Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
							dc.SettingsOpen.Set(false)
							dc.openLivePile(0, duel.PileZoneGrave)
						})
					})

				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(theme.Sp2), s.Shrink(0)).Children(func() {
			mode := ""
			if dc.Session != nil {
				mode = dc.Session.Mode
			}
			switch mode {
			case "handtest":
				ui.Button(dc.App.T("duel.return_deck_builder")).Style(s.Padding(6, 14), s.FontSize(12)).OnClick(func() {
					dc.SettingsOpen.Set(false)
					dc.Leave()
				})
			case "puzzle":
				ui.Button(dc.App.T("duel.exit_puzzle")).Style(s.Padding(6, 14), s.FontSize(12)).OnClick(func() {
					dc.SettingsOpen.Set(false)
					dc.Leave()
				})
			case "replay":
				ui.Button(dc.App.T("duel.exit_replay")).Style(s.Padding(6, 14), s.FontSize(12)).OnClick(func() {
					dc.SettingsOpen.Set(false)
					dc.Leave()
				})
			default:
				if dc.App != nil && dc.App.FullSettingsOpen != nil {
					ui.Button(dc.App.T("duel.full_settings")).Style(s.Padding(6, 14), s.FontSize(12)).OnClick(func() {
						dc.SettingsOpen.Set(false)
						dc.App.FullSettingsOpen.Set(true)
					})
				} else {
					ui.Box()
				}
			}
			ui.PrimaryButton(dc.App.T("common.done")).Style(s.Padding(6, 18), s.FontSize(12)).OnClick(func() {
				dc.App.saveSettings()
				dc.SettingsOpen.Set(false)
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
				dc.renderLPBlock(dc.App.DisplayPlayerName(st.PlayerNames[0], false), st.LP[0], st.StartLP, theme.DuelCyan, theme.DuelCyan, false, st.TurnPlayer == 0, true, mode != "replay")
				turnNum := maxInt(st.Turn, 1)
				ui.Column().Style(s.Align(s.Center), s.Shrink(0), s.Gap(2)).Children(func() {
					ui.Text(dc.App.Tf("duel.turn_fmt", turnNum)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(arenaTurnAccent(st.TurnPlayer)))
					phaseTxt := st.PhaseLabel()
					phaseCol := theme.ColorInk
					if subShort, _ := st.BattleSubPhaseLabel(); subShort != "" {
						phaseTxt = subShort
						if st.Phase == duel.PhaseDamage || st.Phase == duel.PhaseDamageCal {
							phaseCol = theme.DuelCrimson
						} else {
							phaseCol = theme.MillenniumGoldBright
						}
					}
					ui.Text(phaseTxt).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(phaseCol))
				})
				dc.renderLPBlock(dc.App.DisplayPlayerName(st.PlayerNames[1], true), st.LP[1], st.StartLP, theme.DuelCrimson, theme.DuelCrimson, true, st.TurnPlayer == 1, true, false)
			})
			// Row 2: Log and match controls. Phase actions live on the field.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
					if mode == "replay" {
						ui.Text(dc.App.T("duel.replay_badge")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(5, 8), s.Radius(6),
						s.Background(theme.AccentSubtle), s.BorderWidth(1), s.BorderColor(theme.ColorAccent.Alpha(0.48)),
						s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.ColorAccent))).OnClick(func() {
						dc.RailTab.Set("log")
						dc.App.DuelMobileSheet.Set(true)
					}).Children(func() {
						ui.Icon(theme.IconHistory).Style(s.Width(14), s.Height(14), s.TextColor(theme.MillenniumGoldBright))
						ui.Text(dc.App.T("duel.log")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
					dc.renderOnlineNetHUD(st, true)
					if st.TurnTimer[0] > 0 || st.TurnTimer[1] > 0 {
						sec := st.TurnTimer[st.TurnPlayer]
						tCol := theme.DuelCyan
						if sec > 0 && sec <= 30 {
							tCol = theme.DuelCrimson
						}
						ui.Box().Style(
							s.Padding(3, 6), s.Radius(6),
							s.Background(s.RGBA(18, 24, 40, 0.92)),
							s.BorderWidth(1), s.BorderColor(tCol),
						).Children(func() {
							ui.Text(fmt.Sprintf("%ds", sec)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(tCol))
						})
					}
					ui.Button(dc.App.T("nav.settings")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						dc.SettingsOpen.Set(true)
					})
					if mode == "handtest" {
						ui.Button(dc.App.T("duel.reset_hand")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
							cfg := dc.LastConfig
							dc.Start(cfg)
						})
					}
					if mode == "handtest" || mode == "puzzle" || mode == "replay" {
						ui.PrimaryButton(dc.App.T("duel.exit")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() { dc.Leave() })
					} else if st.Winner < 0 && !dc.isSpectating() {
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
		s.Height(60),
		s.Shrink(0),
		ui.GradientFill(&theme.TopBarGradient),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.NeosRim),
		s.Padding(theme.Sp1, theme.Sp4),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.Sp3),
	).Children(func() {
		// Balanced Matchup Cluster: P1 LP + Turn/Phase Rail + Opponent LP (no dead void between LP and Turn)
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
			dc.renderLPBlock(dc.App.DisplayPlayerName(st.PlayerNames[0], false), st.LP[0], st.StartLP, theme.NeosSignal, theme.NeosSignal, false, st.TurnPlayer == 0, false, mode != "replay")
			dc.renderTurnPhaseRail(st)
			dc.renderLPBlock(dc.App.DisplayPlayerName(st.PlayerNames[1], true), st.LP[1], st.StartLP, theme.NeosRose, theme.NeosRose, true, st.TurnPlayer == 1, false, false)
		})

		// Right Controls: Chain Mode + Turn Timer + Mute + Settings + Mode Action
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
			// Duel Chain Auto-Response Presets (Auto | On | Smart | Off)
			if mode != "replay" {
				ui.Dynamic(func() {
					if dc.App.SetHideChainButtons.Get() {
						return
					}
					_ = dc.App.SetUILang.Get()
					cm := dc.ChainMode.Get()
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
						dc.renderDelayChainAndHoldPill(true)
					})
				})
			}

			// Live CPU Take Over toggle (Online & Solo / CPU vs CPU)
			dc.renderAutoPilotToggle(true)

			// Practice mode toggles (Hand Test): Peek Opponent Hand / Take Over Opponent
			dc.renderPracticeHUDToggles(true)

			// Online Latency / Rejoin pill
			dc.renderOnlineNetHUD(st, true)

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

			// In-Match Settings Modal trigger (houses 3D/2D field, playmat, speed, jukebox, zones, chain HUD)
			ui.Row().Style(
				s.Padding(5, 9),
				s.Gap(5),
				s.Radius(6),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.BorderColor(theme.MillenniumGold)),
			).OnClick(func() {
				dc.SettingsOpen.Set(true)
			}).Children(func() {
				ui.Icon(theme.IconSettings).Style(s.Width(14), s.Height(14), s.TextColor(theme.MillenniumGoldBright))
				ui.Text(dc.App.T("nav.settings")).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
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
				if st.Winner < 0 && !dc.isSpectating() {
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

func (dc *DuelController) renderReplayBottomDock() {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Background(theme.ColorCanvas.Alpha(0.76)),
		s.Padding(6, 14, 8, 14),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.MaxWidth(1180),
			s.Background(theme.NeosFieldGlass),
			s.BorderWidth(1),
			s.BorderColor(theme.NeosRim),
			s.Radius(14),
			s.Padding(8, 12),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Shadow(theme.SoftCardShadow),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: theme.NeosSignal.Alpha(0.08), To: s.Transparent, Angle: 125}, 14)
			p.Line(r.X+16, r.Y+1, r.X+r.W-16, r.Y+1, 1.2, theme.NeosRimTop)
		}).Children(func() {
			dc.renderReplayControls()
		})
	})
}

func (dc *DuelController) renderReplayControls() {
	sess := dc.Session
	if sess == nil || sess.ReplayFile == nil {
		return
	}
	ended := sess.ReplayEnded()
	playLbl := "⏸ " + dc.App.T("duel.pause")
	if sess.ReplayPaused || ended {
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
	pillGroup := func(body func()) {
		ui.Row().Style(
			s.Align(s.Center), s.Gap(3), s.Padding(3, 6), s.Radius(10),
			s.Background(theme.NeosBtnTint), s.BorderWidth(1), s.BorderColor(theme.NeosRim.Alpha(0.65)),
		).Children(body)
	}

	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1160), s.Align(s.Center), s.Gap(6)).Children(func() {
		// Row 1: Neos-TS style grouped replay toolbar (Transport · View & Speed · Tools · Live Status)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.Center), s.Align(s.Center), s.Gap(6)).Children(func() {
			// Group 1: Transport (Restart, Prev Turn, Prev Step, Play/Pause, Next Step, Next Turn)
			pillGroup(func() {
				ui.Button("↻").Tooltip("Restart").Style(s.Padding(3, 7), s.FontSize(11.5)).OnClick(func() {
					sess.ReplayRestart()
				})
				ui.Button("«").Tooltip("Previous Turn").Style(s.Padding(3, 7), s.FontSize(12), s.FontWeight(s.Bold)).OnClick(func() {
					sess.ReplayRewindTurn()
				})
				ui.Button("‹").Tooltip("Previous Step").Style(s.Padding(3, 7), s.FontSize(12), s.FontWeight(s.Bold)).OnClick(func() {
					sess.ReplayStepPrev()
				})
				ui.PrimaryButton(playLbl).Style(s.Padding(3, 10), s.FontSize(11)).OnClick(func() {
					if ended {
						sess.ReplayRestart()
						return
					}
					sess.ReplayTogglePause()
				})
				ui.Button("›").Tooltip("Next Step").Style(s.Padding(3, 7), s.FontSize(12), s.FontWeight(s.Bold)).OnClick(func() {
					sess.ReplayStep()
				})
				ui.Button("»").Tooltip("Next Turn").Style(s.Padding(3, 7), s.FontSize(12), s.FontWeight(s.Bold)).OnClick(func() {
					sess.ReplayStepTurn()
				})
			})

			// Group 2: Perspective Swap + Hand Visibility + Speed (0.5x / 1x / 1.5x / 2x / 4x)
			pillGroup(func() {
				if sess.ReplaySwapped {
					ui.PrimaryButton("⇄ Swap").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
						sess.ReplaySwapView()
						dc.SelectedCard.Set(nil)
					})
				} else {
					ui.Button("⇄ Swap").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
						sess.ReplaySwapView()
						dc.SelectedCard.Set(nil)
					})
				}
				hideNamesNow := dc.App.IsHideReplayNames()
				if hideNamesNow {
					ui.PrimaryButton(dc.App.T("duel.replay_show_names")).Style(s.Padding(3, 8), s.FontSize(10)).OnClick(func() {
						if dc.App.SetHideNamesInReplays != nil {
							dc.App.SetHideNamesInReplays.Set(false)
							dc.App.saveReplaySettings()
							dc.bump()
						}
					})
				} else {
					ui.Button(dc.App.T("duel.replay_hide_names")).Style(s.Padding(3, 8), s.FontSize(10)).OnClick(func() {
						if dc.App.SetHideNamesInReplays != nil {
							dc.App.SetHideNamesInReplays.Set(true)
							dc.App.saveReplaySettings()
							dc.bump()
						}
					})
				}
				visNow := duel.ReplayVisAll
				if dc.ReplayVis != nil {
					visNow = dc.ReplayVis.Get()
				}
				visModes := []struct {
					val int
					lbl string
				}{
					{duel.ReplayVisAll, dc.App.T("duel.pov_all")},
					{duel.ReplayVisP1, "P1"},
					{duel.ReplayVisP2, "P2"},
				}
				for _, vm := range visModes {
					modeVal := vm.val
					if visNow == modeVal {
						ui.PrimaryButton(vm.lbl).Style(s.Padding(3, 6), s.FontSize(10)).OnClick(func() {
							got := sess.SetReplayVisibility(modeVal)
							if dc.ReplayVis != nil {
								dc.ReplayVis.Set(got)
							}
							dc.SelectedCard.Set(nil)
						})
					} else {
						ui.Button(vm.lbl).Style(s.Padding(3, 6), s.FontSize(10)).OnClick(func() {
							got := sess.SetReplayVisibility(modeVal)
							if dc.ReplayVis != nil {
								dc.ReplayVis.Set(got)
							}
							dc.SelectedCard.Set(nil)
						})
					}
				}
				speeds := []struct {
					val int
					lbl string
				}{{0, "0.5×"}, {1, "1×"}, {15, "1.5×"}, {2, "2×"}, {4, "4×"}}
				for _, sp := range speeds {
					spd := sp.val
					if sess.ReplaySpeed == spd {
						ui.PrimaryButton(sp.lbl).Style(s.Padding(3, 6), s.FontSize(10)).OnClick(func() { sess.ReplaySetSpeed(spd) })
					} else {
						ui.Button(sp.lbl).Style(s.Padding(3, 6), s.FontSize(10)).OnClick(func() { sess.ReplaySetSpeed(spd) })
					}
				}
			})

			// Group 3: Replay Tools (Decks, Play From Here, Combo Guide, Puzzle)
			pillGroup(func() {
				if sess.ReplayFile != nil {
					ui.Button("Decks").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
						dc.ensureReplayDecks()
						dc.ReplayDecksOpen.Set(true)
					})
				}
				ui.PrimaryButton(dc.App.T("duel.play_from_here")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					if sess.State == nil {
						return
					}
					if !sess.ReplayPaused {
						sess.ReplayTogglePause()
					}
					newSess, err := duel.StartTakeOverFromReplay(dc.App.Root, sess.State.DB, dc.App.SetNickname.Get(), sess.State, dc.bump)
					if err != nil {
						dc.App.ShowToast(dc.App.Tf("duel.toast_takeover_err", err.Error()))
						return
					}
					sess.Close()
					dc.Session = newSess
					if dc.App != nil {
						dc.App.SetActiveReplayMode(false)
					}
					dc.wireSessionAudio(newSess)
					dc.PeekOppHand.Set(true)
					dc.TakeOverOpp.Set(true)
					dc.App.ShowToast(dc.App.T("duel.toast_takeover_ok"))
					dc.bump()
				})
				ui.Button(dc.App.T("duel.combo_guide")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					if sess == nil || sess.State == nil {
						return
					}
					pkts, title := sess.ReplayPacketsSnapshot()
					artStyle := data.ParseCardArtStyle(dc.App.SetCardArtStyle.Get())
					artLookup := func(code uint32) string {
						for _, p := range data.ResolveLocalArtPaths(dc.App.Root, code, artStyle) {
							if _, err := os.Stat(p); err == nil {
								return p
							}
						}
						return ""
					}
					pngPath, _, err := duel.ExportComboGuideFiles(dc.App.Root, sess.State.DB, pkts, title, artLookup)
					if err != nil {
						dc.App.ShowToast(dc.App.Tf("duel.toast_combo_err", err.Error()))
						return
					}
					dc.App.ShowToast(dc.App.Tf("duel.toast_combo_ok", filepath.Base(pngPath)))
				})
				ui.Button(dc.App.T("duel.puzzle_lua")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					dc.openSavePuzzleModal()
				})
			})

			// Live Playback Status Pill (neos-ts style)
			if ended {
				renderSmallPill("ENDED", theme.DuelEmerald, theme.DuelEmerald.Alpha(0.14), theme.DuelEmerald.Alpha(0.4))
			} else if sess.ReplayPaused {
				renderSmallPill("PAUSED", theme.ColorAccent, theme.AccentSubtle, theme.ColorAccent.Alpha(0.4))
			} else {
				renderSmallPill("PLAYING", theme.DuelCyan, theme.DuelCyan.Alpha(0.12), theme.DuelCyan.Alpha(0.35))
			}
		})

		// Row 2: Interactive 32-segment Timeline Scrubber + Player-Color-Coded Turn Chips
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(
				s.Width(280), s.Height(8), s.Radius(4),
				s.Background(theme.ColorCanvas.Alpha(0.9)), s.BorderWidth(1), s.BorderColor(theme.NeosRim.Alpha(0.7)),
				s.Overflow(s.Clip), s.Gap(0),
			).Children(func() {
				const segs = 32
				for i := 0; i < segs; i++ {
					segIdx := i
					filled := float32(segIdx+1)/float32(segs) <= pct || (segIdx == 0 && pct > 0)
					bg := s.Transparent
					if filled {
						bg = theme.NeosSignal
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
			ui.Text(fmt.Sprintf("%s · %d/%d", dc.App.Tf("duel.turn_fmt", turnNum), sess.ReplayIdx, total)).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))

			// Clickable Turn Marker chips (up to 14 centered around current turn, color-coded by bottom/top player)
			markers := sess.ReplayTurnMarkers()
			if len(markers) > 1 {
				curTurn := 1
				if sess.State != nil && sess.State.Turn > 0 {
					curTurn = sess.State.Turn
				}
				startM := 0
				if len(markers) > 14 {
					startM = curTurn - 7
					if startM < 0 {
						startM = 0
					}
					if startM+14 > len(markers) {
						startM = len(markers) - 14
					}
				}
				endM := startM + 14
				if endM > len(markers) {
					endM = len(markers)
				}
				ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(3)).Children(func() {
					for _, m := range markers[startM:endM] {
						mk := m
						active := mk.Turn == curTurn
						isBottom := mk.Player == 0
						bg := theme.ColorCanvas
						fg := theme.InkMuted
						border := theme.DuelCrimson.Alpha(0.45)
						if isBottom {
							border = theme.DuelCyan.Alpha(0.45)
						}
						if active {
							if isBottom {
								bg = theme.DuelCyan.Alpha(0.18)
								fg = theme.DuelCyan
								border = theme.DuelCyan
							} else {
								bg = theme.DuelCrimson.Alpha(0.18)
								fg = theme.DuelCrimson
								border = theme.DuelCrimson
							}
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
		// Auto-bookmarked Replay Highlights (Chain >=4, Boss Summons, >=4000 LP hits, OTK/Lethal)
		highlights := sess.ReplayHighlights()
		if len(highlights) > 0 {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(4)).Children(func() {
				ui.Text(dc.App.T("duel.highlights_label")).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
				for _, h := range highlights {
					hl := h
					accent := theme.ColorAccent
					switch hl.Kind {
					case "otk":
						accent = theme.DuelCrimson
					case "chain":
						accent = s.Hex("#A855F7")
					case "boss":
						accent = theme.MillenniumGoldBright
					case "damage":
						accent = s.Hex("#F59E0B")
					}
					ui.Box().Style(
						s.Padding(1, 6), s.Radius(999),
						s.Background(accent.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.55)),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						sess.ReplayJumpTo(hl.PktIdx)
					}).Children(func() {
						ui.Text(hl.Label).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(accent))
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
			bg := theme.NeosFieldGlass
			fg := theme.TextDim
			border := theme.BorderSubtle
			if p.match {
				bg = theme.AccentSubtle
				fg = theme.NeosGold
				border = theme.NeosGold
			} else if p.can {
				bg = theme.BlueSubtle
				fg = theme.NeosSignal
				border = theme.NeosSignal.Alpha(0.75)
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
			} else if p.match && (st.ActivePrompt.Kind == duel.PromptIdleCmd || st.ActivePrompt.Kind == duel.PromptBattleCmd) {
				el.OnClick(func() {
					dc.PhaseBarOpen.Set(!dc.PhaseBarOpen.Peek())
				})
			}
			el.Children(func() {
				ui.Text(p.label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
			})
		}
	})
}

func (dc *DuelController) renderLPBlock(name string, lp, startLP int, c1, _ s.Color, alignRight, isActiveTurn, compact, isLocalPlayer bool) {
	_ = dc.App.SetPlayerAvatar.Get()
	avatar := dc.App.Art.PlayerAvatar()
	pct := float32(lp) / float32(maxInt(startLP, 1))
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	frameBorder := theme.ColorBorder
	if isActiveTurn {
		frameBorder = c1
	}
	sc := dc.duelScale()
	blockW := s.Width(216 * sc)
	lpSize := float32(20)
	padV, padH := theme.Sp1, theme.Sp2
	if compact {
		blockW = s.Grow(1)
		lpSize = theme.TypeMD
	}
	avatarSize := float32(24) * sc
	if compact {
		avatarSize = 19
	}
	renderAvatar := func() {
		if isLocalPlayer && avatar != nil {
			ui.Image(avatar).Fit(ui.Cover).Style(s.Width(avatarSize), s.Height(avatarSize), s.Radius(avatarSize/2), s.BorderWidth(1), s.BorderColor(frameBorder), s.Shrink(0))
		}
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
				renderAvatar()
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.SingleLine(true), s.TextAlign(s.End))
			} else {
				renderAvatar()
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

// duelScale computes a responsive desktop scale factor so the 3D field, hand, and left panel
// stay crisp at 1440x900 and scale up generously on 1920x1080 / 1440p monitors.
func (dc *DuelController) duelScale() float32 {
	sz := ui.Current().Size().Get()
	if sz.Width < 720 || sz.Height <= 0 {
		return 1.0
	}
	sw := sz.Width / 1220.0
	sh := sz.Height / 760.0
	sc := sw
	if sh < sc {
		sc = sh
	}
	if sc < 1.0 {
		sc = 1.0
	}
	if sc > 1.50 {
		sc = 1.50
	}
	return sc
}

// Below this width the inspector leaves too little room for both HUD groups.
func compactDuel() bool { return ui.Current().Size().Get().Width < 1024 }

func (dc *DuelController) renderArenaPlaymat(st *duel.DuelState, compact bool) {
	dc.zoneElements = make(map[duel.ZoneRef]ui.Element, 64)
	dc.linkedZones = computeLinkedMonsterZones(st)
	_ = dc.App.Art.Version.Get()
	field3D := dc.App.SetField3D.Get()
	layout := dc.duelRenderLayout()
	grid := gridForLayout(layout, compact, field3D)
	tint := dc.App.playmatTint()
	var dim float32
	if dc.App.SetFieldDimming != nil {
		dim = float32(dc.App.SetFieldDimming.Get()) / 100
	}
	showFieldSpellBackdrop := dc.App.SetFieldSpellBackdrop.Get()
	showIcons := dc.App.showFieldIcons()
	sz := ui.Current().Size().Get()
	arenaW, arenaH := sz.Width, sz.Height
	if !compact {
		arenaW -= dc.duelRailWidth()
	}
	if dc.Session.Mode == "replay" {
		arenaH -= 64
	}
	if compact {
		arenaH -= 100
	}
	sc := grid.scale(arenaW, arenaH)
	playerH, opponentH := duelHandHeights(arenaW, arenaH, sc, compact, field3D)
	if !compact && !field3D && (layout == data.LayoutOmega || layout == data.LayoutMinimalist) {
		opponentH = min32(arenaH*0.128, arenaH/2-grid.height/2*sc-12)
	}
	if !compact && layout == data.LayoutMinimalist {
		playerH = min32(playerH, arenaH*0.16)
	}

	slotGap := grid.gap * sc
	outerPadV, outerPadH := theme.Sp1, theme.Sp2
	tableW, tableH := grid.width*sc, grid.height*sc
	bridgeH, bridgeColW := grid.row*sc, grid.slot*sc
	if compact {
		outerPadV, outerPadH = theme.Sp1, theme.Sp1
	}

	ui.Box().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(s.Hex("#060D1C")),
		s.Overflow(s.Clip),
	).OnDragOver(func(v *duelCardDrag, over bool) {
		if !over {
			dc.DragHoverZone.Set(dragHoverState{})
		}
	}).OnDrop(func(v *duelCardDrag, _ ui.Point) {
		dc.handleCardDrop(st, v, nil)
	}).Children(func() {
		// User-selected artwork replaces the preset sky.
		if custom := dc.App.Art.CustomBackground(); custom != nil {
			ui.Image(custom).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.73))
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillRadialGradient(r, ui.RadialGradient{Stops: []ui.GradientStop{
					{Color: s.RGBA(4, 9, 20, 0.05), At: 0}, {Color: s.RGBA(4, 9, 20, 0.18), At: 0.72}, {Color: s.RGBA(4, 9, 20, 0.50), At: 1},
				}}, 0)
			})
		} else {
			if layout != data.LayoutMinimalist {
				if bgBM := dc.App.Art.Texture("bg.png"); bgBM != nil {
					opacity := float32(0.13)
					if layout == data.LayoutClassic {
						opacity = 0.58
					}
					ui.Image(bgBM).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(opacity))
				}
			}
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				paintLayoutBackground(p, r, layout)
			})
		}
		if dim > 0 {
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, dim)))
		}

		// Layer 1: Main Vertical Arena Stack (Opponent Hand -> True 3D Perspective Duel Table -> Action Ribbon & Player Hand)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(outerPadV, outerPadH),
			s.Gap(theme.Sp1),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			// Top Strip: Status banners (Chain Stack, Negate Ping, Lethal Pill) tucked cleanly below top floating HUD
			topStatusPad := float32(48)
			if compact {
				topStatusPad = 4
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(topStatusPad, 0, 0, 0), s.Align(s.Center), s.Gap(3), s.Shrink(0)).Children(func() {
				// Active Opponent Takeover indicator with one-click Return to AI
				if st.ControllingOpponent() {
					ui.Row().Style(
						s.Background(s.RGBA(68, 20, 28, 0.94)),
						s.BorderWidth(1.2),
						s.BorderColor(theme.DuelCrimson),
						s.Radius(12),
						s.Padding(2, 10),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						ui.Text(dc.App.T("duel.controlling_opp")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FFB3B3")), s.LetterSpacing(0.6))
						ui.Box().Style(
							s.Padding(1, 7), s.Radius(8),
							s.Background(s.RGBA(20, 26, 40, 0.92)),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 179, 179, 0.65)),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if dc.Session != nil {
								dc.TakeOverOpp.Set(dc.Session.SetTakeOverOpponent(false))
							}
						}).Children(func() {
							ui.Text(dc.App.T("duel.return_to_ai")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						})
					})
				}

				if dc.Session.Mode == "puzzle" && st.HintBanner != "" {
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

				// Live CPU/Opponent Thinking, Waiting, Turn Locks & Chain Hold indicators
				dc.renderArenaStatusStrip(st, compact)
			})

			// Center Stage: TRUE HARDWARE-ACCELERATED 3D PERSPECTIVE DUEL TABLE
			// Every zone, card, engraved tile, 3D deck stack, and GY socket lives on the SAME
			// GPU-projected 3D plane (Perspective + RotateX) so vertical lines converge naturally,
			// far zones foreshorten with depth, and pointer clicks/drags map 1:1 accurately!
			// Center it against the arena so changes to either hand strip cannot move the table.
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Bottom(0),
				s.Left(0),
				s.Right(0),
				s.Grow(1),
				s.Width(s.Fill),
				s.MinHeight(0),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				// Shared centered stage box so the Opponent Hand always hugs the top edge of the duel table
				// at every viewport resolution without colliding with the top HUD bar or shifting the table.
				ui.Box().Style(s.Width(tableW), s.Height(tableH), s.Direction(s.Stacked)).Children(func() {
					flatMat := dc.App.Art.Playmat()
					tableAttrs := []s.Attr{
						s.Width(tableW),
						s.Height(tableH),
						s.Direction(s.Stacked),
						s.Radius(10),
					}
					// Only clip the 3D perspective table when a custom playmat image needs rounded corners;
					// avoiding a full-table transformed rounded-rect clip cuts per-frame raster cost dramatically.
					if flatMat != nil {
						tableAttrs = append(tableAttrs, s.Overflow(s.Clip))
					}
					if field3D {
						tableAttrs = append(tableAttrs,
							s.Pose(s.Transform{
								Perspective: grid.perspective * sc,
								RotateX:     grid.tilt,
								OriginX:     s.Frac(0.5),
								OriginY:     s.Frac(0.50),
								Y:           grid.offset * sc,
							}),
						)
					} else {
						tableAttrs = append(tableAttrs, s.Pose(s.Transform{Y: grid.offset * sc}))
					}
					if layout == data.LayoutArena && field3D {
						// Paint the table drop shadow on the un-transformed stage wrapper so it uses
						// the fast axis-aligned shadow path instead of evaluating a 42px perspective-transformed blur every frame.
						ui.Box().IgnoreInput(true).Style(
							s.Position(s.Absolute),
							s.Left(8*sc), s.Right(8*sc),
							s.Top(grid.offset*sc+22*sc), s.Bottom(-grid.offset*sc+4*sc),
							s.Radius(14),
							s.Background(s.RGBA(0, 0, 0, 0.32)),
							s.Shadow(s.BoxShadow{Y: 14, Blur: 28, Spread: 2, Color: s.RGBA(0, 0, 0, 0.72)}),
						)
					}

					ui.Box().Style(tableAttrs...).Children(func() {
						// Custom playmats take precedence over active field spells.
						backdrop := fieldSpellBackdropArt{}
						if shouldRenderFieldSpellBackdrop(field3D, showFieldSpellBackdrop, flatMat != nil) {
							backdrop = dc.fieldSpellBackdrop(st)
						}
						if flatMat != nil {
							ui.Image(flatMat).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
							ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
								p.FillGradient(r, ui.LinearGradient{
									From:  s.RGBA(6, 8, 14, 0.42),
									To:    s.RGBA(6, 8, 14, 0.14),
									Angle: 180,
								}, 10)
								if layout == data.LayoutArena {
									paintDuelTableFrame(p, r, field3D)
								}
							})
						} else {
							ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
								if layout == data.LayoutArena {
									paintDefaultDuelTableSurface(p, r, field3D, showIcons, backdrop)
								} else {
									backdrop.draw(p, r)
									paintLayoutMat(p, r, layout)
								}
							})
						}

						// Keep artwork adjustments below the zones, card faces and action cues.
						if tint.A > 0 || dim > 0 {
							ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
								if tint.A > 0 {
									p.Fill(r, tint, 10)
								}
								if dim > 0 {
									p.Fill(r, s.RGBA(0, 0, 0, dim), 10)
								}
							})
						}

						// Table Layer B: Official 5 Rows x 7 Columns Master Rule Duel Grid (180-deg rotational symmetry)
						padTop, padBot, padSide := float32(10)*sc, float32(14)*sc, float32(14)*sc
						if !field3D {
							padBot = 10 * sc
						}
						if compact {
							padTop, padBot, padSide = 6*sc, 8*sc, 8*sc
						}
						ui.Column().Style(
							s.Width(s.Fill),
							s.Height(s.Fill),
							s.Padding(padTop, padSide, padBot, padSide),
							s.Gap(slotGap),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							threeCol := st.IsThreeColumnField()
							hasEMZ := st.HasEMZone()
							minSeq, maxSeq := 0, 4
							if threeCol {
								minSeq, maxSeq = 1, 3
							}
							// Row 1: Opponent Backrow (Deck | [MR3 P-R] | S4..S0 (or S3..S1 in Speed/Rush) | [MR3 P-L] | Extra Deck)
							oppHasMR3PZone := !threeCol && (st.SZone[1][6] != nil || st.SZone[1][7] != nil ||
								st.IsZoneSelectable(1, duel.LocSZone, 6) || st.IsZoneSelectable(1, duel.LocSZone, 7))
							ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(slotGap)).Children(func() {
								dc.renderPileZoneScaled(st, "DECK", st.DeckCount[1], nil, theme.MillenniumGoldBright, nil, 1, "", compact, sc, field3D)
								if oppHasMR3PZone {
									dc.renderBoardSlotScaled(st, 1, duel.LocSZone, 7, "P-R", compact, sc*0.86, field3D)
								}
								for seq := maxSeq; seq >= minSeq; seq-- {
									dc.renderBoardSlotScaled(st, 1, duel.LocSZone, seq, "S/T", compact, sc, field3D)
								}
								if oppHasMR3PZone {
									dc.renderBoardSlotScaled(st, 1, duel.LocSZone, 6, "P-L", compact, sc*0.86, field3D)
								}
								dc.renderPileZoneScaled(st, "EX", st.ExtraCount[1], topFaceUpCard(st.Extra[1]), theme.MillenniumGoldBright, st.Extra[1], 1, duel.PileZoneExtra, compact, sc, field3D)
							})

							// Row 2: Opponent Monster Row (GY | M4..M0 (or M3..M1 in Speed/Rush) | Field Spell)
							ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(slotGap)).Children(func() {
								dc.renderPileZoneScaled(st, "GY", len(st.Grave[1]), topCard(st.Grave[1]), theme.InkSecondary, st.Grave[1], 1, duel.PileZoneGrave, compact, sc, field3D)
								for seq := maxSeq; seq >= minSeq; seq-- {
									dc.renderBoardSlotScaled(st, 1, duel.LocMZone, seq, "MON", compact, sc, field3D)
								}
								dc.renderBoardSlotScaled(st, 1, duel.LocSZone, 5, "FLD", compact, sc, field3D)
							})

							// Row 3: Center EMZ Bridge (omits EMZ slots on 3-column Rush/Speed mats when DUEL_EMZONE is unset)
							ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(slotGap), s.Height(bridgeH)).Children(func() {
								dc.renderPileZoneScaled(st, "BAN", len(st.Removed[1]), topVisibleCard(st, st.Removed[1]), theme.InkMuted, st.Removed[1], 1, duel.PileZoneRemoved, compact, sc, field3D)
								if threeCol && !hasEMZ {
									ui.Box().Style(s.Width(bridgeColW), s.Height(bridgeH))
								} else {
									if !threeCol {
										ui.Box().Style(s.Width(bridgeColW), s.Height(bridgeH))
									}
									dc.renderEMZSlotScaled(st, true, compact, sc, field3D)
								}
								ui.Box().Style(s.Width(bridgeColW), s.Height(bridgeH), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									if st.ActivePrompt.Kind == duel.PromptSelectPlace {
										rem := st.ActivePrompt.Min - len(dc.SelectedPlaces)
										if rem < 1 {
											rem = 1
										}
										txt := "PLACE"
										if st.ActivePrompt.Min > 1 {
											txt = fmt.Sprintf("PLACE ×%d", rem)
										}
										ui.Column().Style(
											s.Background(s.RGBA(12, 16, 28, 0.94)),
											s.BorderWidth(1.5), s.BorderColor(theme.MillenniumGold),
											s.Radius(6), s.Padding(4, 8), s.Gap(4), s.Align(s.Center),
										).Children(func() {
											ui.Text(txt).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
											ui.Box().Style(
												s.Padding(2, 7), s.Radius(4),
												s.Background(theme.AccentSubtle), s.BorderWidth(1), s.BorderColor(theme.ColorAccent),
												s.Cursor(s.CursorPointer),
											).OnClick(func() {
												dc.autoPickPlace(st)
											}).Children(func() {
												ui.Text(dc.App.T("duel.chain_short_auto")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
											})
										})
									}
								})
								if threeCol && !hasEMZ {
									ui.Box().Style(s.Width(bridgeColW), s.Height(bridgeH))
								} else {
									dc.renderEMZSlotScaled(st, false, compact, sc, field3D)
									if !threeCol {
										ui.Box().Style(s.Width(bridgeColW), s.Height(bridgeH))
									}
								}
								dc.renderPileZoneScaled(st, "BAN", len(st.Removed[0]), topVisibleCard(st, st.Removed[0]), theme.ColorAccent, st.Removed[0], 0, duel.PileZoneRemoved, compact, sc, field3D)
							})

							// Row 4: Player Monster Row (Field Spell | M0..M4 (or M1..M3 in Speed/Rush) | GY)
							ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(slotGap)).Children(func() {
								dc.renderBoardSlotScaled(st, 0, duel.LocSZone, 5, "FLD", compact, sc, field3D)
								for seq := minSeq; seq <= maxSeq; seq++ {
									dc.renderBoardSlotScaled(st, 0, duel.LocMZone, seq, "MON", compact, sc, field3D)
								}
								dc.renderPileZoneScaled(st, "GY", len(st.Grave[0]), topCard(st.Grave[0]), theme.MillenniumGoldBright, st.Grave[0], 0, duel.PileZoneGrave, compact, sc, field3D)
							})

							// Row 5: Player Backrow (Extra Deck | [MR3 P-L] | S0..S4 (or S1..S3 in Speed/Rush) | [MR3 P-R] | Deck)
							myHasMR3PZone := !threeCol && (st.SZone[0][6] != nil || st.SZone[0][7] != nil ||
								st.IsZoneSelectable(0, duel.LocSZone, 6) || st.IsZoneSelectable(0, duel.LocSZone, 7))
							ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(slotGap)).Children(func() {
								dc.renderPileZoneScaled(st, "EX", st.ExtraCount[0], topFaceUpCard(st.Extra[0]), theme.MillenniumGoldBright, st.Extra[0], 0, duel.PileZoneExtra, compact, sc, field3D)
								if myHasMR3PZone {
									dc.renderBoardSlotScaled(st, 0, duel.LocSZone, 6, "P-L", compact, sc*0.86, field3D)
								}
								for seq := minSeq; seq <= maxSeq; seq++ {
									dc.renderBoardSlotScaled(st, 0, duel.LocSZone, seq, "S/T", compact, sc, field3D)
								}
								if myHasMR3PZone {
									dc.renderBoardSlotScaled(st, 0, duel.LocSZone, 7, "P-R", compact, sc*0.86, field3D)
								}
								dc.renderPileZoneScaled(st, "DECK", st.DeckCount[0], nil, theme.MillenniumGoldBright, nil, 0, "", compact, sc, field3D)
							})
						})
					})

					// Opponent Hand anchored directly to the top rim of the duel table (Classic layout)
					dc.renderOpponentHandOverlay(st, compact, sc, field3D, opponentH)
				})
			})

			// Bottom Strip: Quick-Activate GY/EX/BAN Bar + Action Ribbon + Upright Player Hand Fan tucked closely below Player Backrow
			playerHandShiftY := float32(-11) * sc
			if compact {
				playerHandShiftY = min32(-8, 205*sc+playerH-arenaH/2)
			}
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(3), s.Shrink(0), s.Y(playerHandShiftY)).Children(func() {
				dc.renderQuickPileActions(st)
				dc.renderActionRibbon(st, sc, arenaW)
				handW := arenaW
				if layout == data.LayoutArena && !compact {
					// Reserve both ends so the cards stay centered and clear of LP and the attack estimate.
					handW -= 2 * (dc.arenaLPWidth() + 14)
				}
				dc.renderPlayerHand(st, compact, sc, handW, playerH)
			})
		})

		// Life Points sit over the desktop field.
		if !compact {
			dc.renderFloatingArenaHUD(st)
		}

		if compact || layout == data.LayoutArena {
			dc.renderArenaPhase(st, grid, sc)
		} else {
			dc.renderRightTurnPhaseOrb(st, sc)
		}

		// Status, dice and hover details.
		dc.renderLiveActionSpotlight(st, compact)

		// Layer 3.5: Non-blocking Revealed Cards Banner (MSG_CONFIRM_CARDS / DECKTOP / EXTRATOP)
		if len(st.RevealedCards) > 0 {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(52),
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
		// Isolated ui.Dynamic so hovering target/chain cards repaints ONLY this leaf canvas without
		// tearing down or rebuilding the Prompt modal or clickable card buttons!
		if dc.FX != nil {
			ui.Dynamic(func() {
				_ = dc.HoverTargetChoice.Get()
				_ = dc.HoverChainLink.Get()
				_ = dc.DragHoverZone.Get()
				ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					var dragFrom, dragTo *duel.ZoneRef
					if d := dc.DraggingCard.Peek(); d != nil {
						dragFrom = &duel.ZoneRef{Con: d.Con, Loc: d.Loc, Seq: d.Seq}
						if dh := dc.DragHoverZone.Peek(); dh.Active {
							z := dh.Zone
							dragTo = &z
						}
					}
					previewTargets := dc.buildPreviewTargets(st)
					dc.FX.paintOverlay(p, r, st, dragFrom, dragTo, previewTargets, dc.windowZoneAnchors(), dc.zoneElements)
				})
			})
		}
	})
}

func (dc *DuelController) cycleDuelPace() {
	if dc.App == nil {
		return
	}
	next := duel.DuelPaceSlow
	switch dc.App.SetDuelPace.Get() {
	case duel.DuelPaceNormal:
		next = duel.DuelPaceSlow
	case duel.DuelPaceSlow:
		next = duel.DuelPaceFast
	case duel.DuelPaceFast:
		next = duel.DuelPaceTurbo
	default:
		next = duel.DuelPaceNormal
	}
	dc.App.SetDuelPace.Set(next)
	dc.App.saveSettings()
	if dc.Session != nil && dc.Session.Mode != "replay" {
		dc.Session.SetPaceScale(dc.App.effectiveDuelPaceScale(next))
	}
	dc.bump()
}

// Short-lived status messages and hover details. DuelFX owns card previews so
// later log entries cannot interrupt the animation of a summon or activation.
func (dc *DuelController) renderLiveActionSpotlight(st *duel.DuelState, _ bool) {
	if st == nil || st.Winner >= 0 {
		return
	}

	noAnim := dc.App != nil && dc.App.noAnimations()
	suppressFX := noAnim || (dc.App != nil && dc.App.SetSuppressHeavyFX != nil && dc.App.SetSuppressHeavyFX.Get())

	// 1.5. Live LIFO Chain Stack Overlay (click any link to inspect card)
	dc.renderChainStackHUD(st)

	// 2. Transient Negate Ping
	if st.LastNegateBanner != "" && time.Since(st.LastNegateAt) < 4*time.Second {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(16),
		).Children(func() {
			ui.Box().IgnoreInput(true).Style(
				s.Background(s.RGBA(110, 18, 28, 0.94)),
				s.BorderWidth(1.5),
				s.BorderColor(theme.DuelCrimson),
				s.Radius(8),
				s.Padding(5, 12),
			).Children(func() {
				ui.Text("⛔ "+st.LastNegateBanner).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FFD6DC")))
			})
		})
	}

	// 2.5. Transient Dice Roll Visual Overlay (animated 6-sided dice pips, click-through)
	const diceDur = 2600 * time.Millisecond
	if !noAnim && len(st.LastDiceResults) > 0 && !st.LastDiceAt.IsZero() && time.Since(st.LastDiceAt) < diceDur {
		diceVals := append([]int(nil), st.LastDiceResults...)
		diceAt := st.LastDiceAt
		roller := dc.App.DisplayPlayerName(st.PlayerNames[st.LastDicePlayer], st.LastDicePlayer == 1)
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			elapsed := time.Since(diceAt)
			if elapsed >= diceDur {
				return
			}
			t := float32(elapsed) / float32(diceDur)
			alpha := float32(1.0)
			scale := float32(1.0)
			if !suppressFX {
				if t < 0.12 {
					k := t / 0.12
					scale = 0.72 + 0.32*k
					alpha = k
				} else if t < 0.20 {
					k := (t - 0.12) / 0.08
					scale = 1.04 - 0.04*k
				} else if t > 0.82 {
					k := (t - 0.82) / 0.18
					alpha = 1.0 - k
				}
			} else if t > 0.85 {
				alpha = 1.0 - (t-0.85)/0.15
			}
			// Leave room for the border and the 4% animation overshoot.
			step := min(float32(80), max(float32(1), (r.W*0.94-44)/float32(len(diceVals))))
			dieSize, gap := step*0.825, step*0.175
			totalW := float32(len(diceVals))*dieSize + float32(maxInt(0, len(diceVals)-1))*gap
			panelW := totalW + 44
			if panelW < 220 {
				panelW = 220
			}
			panelH := float32(126)
			cx, cy := r.X+r.W*0.5, r.Y+r.H*0.44
			panelR := ui.Rect{X: cx - panelW*0.5, Y: cy - panelH*0.5, W: panelW, H: panelH}
			p.Transform(scaleAround(cx, cy, scale), func() {
				p.Fill(panelR, s.RGBA(12, 16, 28, 0.92*alpha), 12)
				p.Border(panelR, theme.MillenniumGoldBright.Alpha(0.85*alpha), 2, 12)
				startX := cx - totalW*0.5
				dieY := panelR.Y + 36
				rolling := !suppressFX && elapsed < 420*time.Millisecond
				for i, v := range diceVals {
					face := v
					if rolling {
						face = int((elapsed.Milliseconds()/60+int64(i*2+1))%6) + 1
					}
					dr := ui.Rect{X: startX + float32(i)*(dieSize+gap), Y: dieY, W: dieSize, H: dieSize}
					if face >= 1 && face <= 6 {
						paintSixSidedDie(p, dr, face, alpha)
					}
				}
			})
			p.AnimationFrame()
		})
		// Crisp header & numeric readout layered over the painted dice card
		label := diceLabel(roller, diceVals)
		if len(st.PairedDiceResults) > 0 {
			other := 1 - st.LastDicePlayer
			label = diceLabel(dc.App.DisplayPlayerName(st.PlayerNames[other], other == 1), st.PairedDiceResults) + "\n" + label
		}
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Y(-104),
		).Children(func() {
			ui.Box().Style(
				s.Background(s.RGBA(12, 16, 28, 0.92)),
				s.BorderWidth(1),
				s.BorderColor(theme.MillenniumGold.Alpha(0.8)),
				s.Radius(6),
				s.Padding(3, 12),
			).Children(func() {
				ui.Text(label).Style(
					s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright),
				)
			})
		})
	}

	// 2.6. Transient Coin Toss Visual Overlay (click-through)
	const coinDur = 2400 * time.Millisecond
	if !noAnim && len(st.LastCoinResults) > 0 && !st.LastCoinAt.IsZero() && time.Since(st.LastCoinAt) < coinDur {
		coins := append([]bool(nil), st.LastCoinResults...)
		roller := dc.App.DisplayPlayerName(st.PlayerNames[st.LastCoinPlayer], st.LastCoinPlayer == 1)
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Background(s.RGBA(12, 16, 28, 0.92)),
				s.BorderWidth(1.5),
				s.BorderColor(theme.MillenniumGoldBright),
				s.Radius(10),
				s.Padding(10, 18),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				ui.Text(roller+" Coin Toss").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
				ui.Row().Style(s.Gap(8), s.Justify(s.Center)).Children(func() {
					for _, heads := range coins {
						lbl := "TAILS"
						bg := s.RGBA(55, 64, 84, 0.95)
						bd := s.Hex("#B8C4DC")
						if heads {
							lbl = "HEADS"
							bg = s.RGBA(130, 96, 24, 0.95)
							bd = theme.MillenniumGoldBright
						}
						ui.Box().Style(
							s.Width(54), s.Height(54), s.Radius(27),
							s.Background(bg), s.BorderWidth(2), s.BorderColor(bd),
							s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						})
					}
				})
			})
		})
	}

	// 3. Lightweight On-Hover Card Tooltip + Live Combat Math Preview (100% click-through)
	if dc.HoveredCard != nil {
		ui.Dynamic(func() {
			hc := dc.HoveredCard.Get()
			if hc == nil || (hc.Code == 0 && !(hc.Con == 1 && hc.Loc == duel.LocMZone)) {
				return
			}
			// Live Battle Phase Combat Math Preview when an attacker is selected or dragged onto an opponent monster.
			var combatBadge string
			combatCol := theme.MillenniumGoldBright
			if st.ActivePrompt.Kind == duel.PromptBattleCmd && hc.Con == 1 && hc.Loc == duel.LocMZone {
				var attCard *duel.FieldCard
				if drag := dc.DraggingCard.Peek(); drag != nil && drag.Con == 0 && drag.Loc == duel.LocMZone && drag.Seq >= 0 && drag.Seq < len(st.MZone[0]) {
					for _, a := range drag.Actions {
						if a.Category == 8 {
							attCard = st.MZone[0][drag.Seq]
							break
						}
					}
				}
				if attCard == nil {
					if att, ok := selectedAttackAction(st, dc.MenuCardKey.Peek()); ok {
						attCard = st.MZone[0][att.Seq]
					}
				}
				if attCard != nil {
					combatBadge, combatCol = formatBattlePreviewBadge(attCard, hc, st.LP[1])
				}
			}
			if hc.Code == 0 && combatBadge == "" {
				return
			}
			lang := ""
			if dc.App != nil {
				lang = dc.App.SetLanguage.Get()
			}
			name := ""
			meta := ""
			if hc.Code != 0 {
				name = fmt.Sprintf("Card #%d", hc.Code)
				if db := dc.App.GetDB(); db != nil {
					if c := db.Cards[hc.Code]; c != nil {
						if dn := c.DisplayName(lang); dn != "" {
							name = dn
						}
						if c.IsMonster() {
							atk, def := hc.ATK, hc.DEF
							if hc.Loc == duel.LocHand && atk == 0 && def == 0 {
								atk, def = c.ATK, c.DEF
							}
							var statTxt string
							if c.IsLink() {
								statTxt = fmt.Sprintf("ATK %d · LINK-%d", atk, c.Level())
							} else {
								lv := hc.Level
								if lv == 0 {
									lv = c.Level()
								}
								statTxt = fmt.Sprintf("★%d · %d/%d", lv, atk, def)
							}
							meta = fmt.Sprintf("%s · %s/%s", statTxt, c.RaceName(), c.AttributeName())
						} else {
							meta = c.PrimaryKind()
						}
					}
				}
			}
			topOffset := float32(62)
			if len(st.RevealedCards) > 0 {
				topOffset = 132
			}
			ui.Box().IgnoreInput(true).Style(
				s.Position(s.Absolute),
				s.Top(topOffset), s.Left(0), s.Right(0),
				s.Align(s.Center),
			).Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					if combatBadge != "" {
						ui.Box().Style(
							s.Background(s.RGBA(12, 16, 28, 0.96)),
							s.BorderWidth(1.5), s.BorderColor(combatCol),
							s.Radius(8), s.Padding(4, 12),
							s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.7)}),
						).Children(func() {
							ui.Text(combatBadge).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(combatCol), s.SingleLine(true))
						})
					}
					if name != "" {
						ui.Row().Style(
							s.Background(s.RGBA(10, 14, 24, 0.88)),
							s.BorderWidth(1),
							s.BorderColor(theme.MillenniumGold.Alpha(0.65)),
							s.Radius(7),
							s.Padding(4, 10),
							s.Gap(8),
							s.Align(s.Center),
							s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: s.RGBA(0, 0, 0, 0.65)}),
						).Children(func() {
							ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
							if meta != "" {
								ui.Text(meta).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.Font(theme.UIFontMono), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
							}
						})
					}
				})
			})
		})
	}
}

// formatBattlePreviewBadge formats a crisp Combat Math Preview badge using duel.PreviewBattleDamage.
func formatBattlePreviewBadge(attacker, defender *duel.FieldCard, oppLP int) (string, s.Color) {
	if attacker == nil {
		return "", theme.MillenniumGoldBright
	}
	if defender != nil && !defender.IsFaceUp() {
		return fmt.Sprintf("⚔ ATK %d vs SET (?)", attacker.ATK), theme.MillenniumGoldBright
	}
	pv := duel.PreviewBattleDamage(attacker, defender)
	switch {
	case oppLP > 0 && pv.OppDamage >= oppLP:
		return fmt.Sprintf("★ LETHAL · -%d OPP", pv.OppDamage), theme.StatusEmerald
	case pv.OppDamage > 0 && pv.DestroyDefender:
		return fmt.Sprintf("⚔ WIN · -%d OPP", pv.OppDamage), theme.StatusEmerald
	case pv.OppDamage > 0:
		return fmt.Sprintf("⚔ HIT · -%d OPP", pv.OppDamage), theme.StatusEmerald
	case pv.DestroyDefender && !pv.DestroyAttacker:
		return "⚔ CLEAR DEF", theme.DuelCyan
	case pv.DestroyDefender && pv.DestroyAttacker:
		return "⚔ CRASH (BOTH)", theme.CatPeach
	case pv.SelfDamage > 0 && pv.DestroyAttacker:
		return fmt.Sprintf("⚔ LOSE · -%d YOU", pv.SelfDamage), theme.DuelCrimson
	case pv.SelfDamage > 0:
		return fmt.Sprintf("⚔ BLOCKED · -%d YOU", pv.SelfDamage), theme.DuelCrimson
	default:
		return "⚔ BLOCKED (0 DMG)", theme.TextSecondary
	}
}

// renderArenaStatusStrip surfaces live CPU/Opponent thinking, active turn locks, and chain hold status.
func (dc *DuelController) renderArenaStatusStrip(st *duel.DuelState, compact bool) {
	if st == nil || st.Winner >= 0 {
		return
	}
	ui.Row().PassThrough(true).Style(s.Align(s.Center), s.Justify(s.Center), s.Wrap(true), s.Gap(5)).Children(func() {
		// 1. CPU / Opponent Thinking or Waiting Indicator
		var statusTxt string
		statusCol := theme.DuelCyan
		if st.BotThinking {
			statusTxt = st.BotThinkLabel
			if statusTxt == "" {
				statusTxt = "EDOPBot is thinking..."
			}
			if st.BotLastMs > 0 && !compact {
				statusTxt = fmt.Sprintf("%s (%dms)", statusTxt, st.BotLastMs)
			}
			statusCol = theme.MillenniumGoldBright
		} else if st.ActivePrompt.Kind == duel.PromptNone {
			if strings.HasPrefix(st.LastBanner, "Invalid selection") {
				statusTxt = st.LastBanner
				statusCol = theme.CatPeach
			} else if st.LastBanner == "Waiting for opponent..." || (st.IsOnline && st.TurnPlayer == 1 && !st.Disconnected) {
				statusTxt = "Waiting for opponent..."
				statusCol = theme.DuelCyan
			} else if st.AutoPilot {
				statusTxt = "CPU Auto-Pilot active"
				statusCol = theme.MillenniumGoldBright
			}
		}
		if statusTxt != "" {
			ui.Row().IgnoreInput(true).Style(
				s.Background(s.RGBA(12, 18, 32, 0.92)),
				s.BorderWidth(1), s.BorderColor(statusCol.Alpha(0.65)),
				s.Radius(10), s.Padding(2, 10), s.Align(s.Center), s.Gap(6),
			).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(statusCol))
				ui.Text(statusTxt).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(statusCol), s.SingleLine(true))
			})
		}

		// 2. Active Chain Hold Override Badge (Force / Suppress / Bluff)
		if dc.ChainHoldBadge != nil {
			ui.Dynamic(func() {
				badge := strings.TrimSpace(dc.ChainHoldBadge.Get())
				if badge == "" {
					return
				}
				col := theme.DuelEmerald
				if strings.Contains(strings.ToUpper(badge), "OFF") || strings.Contains(strings.ToUpper(badge), "SKIP") {
					col = theme.DuelCrimson
				}
				ui.Box().IgnoreInput(true).Style(
					s.Background(col.Alpha(0.18)),
					s.BorderWidth(1), s.BorderColor(col.Alpha(0.8)),
					s.Radius(10), s.Padding(2, 9),
				).Children(func() {
					ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(col), s.SingleLine(true))
				})
			})
		}

		// 3. Active Turn Locks (e.g. DARK Lock, Link Only, Extra Deck Lock)
		for _, lock := range st.ActiveTurnLocks {
			lbl := strings.TrimSpace(lock.Label)
			if lbl == "" {
				continue
			}
			ui.Box().IgnoreInput(true).Style(
				s.Background(s.RGBA(58, 22, 34, 0.92)),
				s.BorderWidth(1), s.BorderColor(theme.CatPeach.Alpha(0.75)),
				s.Radius(10), s.Padding(2, 9),
			).Children(func() {
				ui.Text("🔒 "+lbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.CatPeach), s.SingleLine(true))
			})
		}
	})
}

// renderChainStackHUD renders a compact, click-to-inspect LIFO Chain Stack card list whenever a chain is active.
func (dc *DuelController) renderChainStackHUD(st *duel.DuelState) {
	if st == nil || len(st.ChainStack) == 0 {
		return
	}
	lang := ""
	if dc.App != nil {
		lang = dc.App.SetLanguage.Get()
	}
	db := dc.App.GetDB()
	compact := dc.App != nil && dc.App.isCompact()
	topPos := float32(66)
	if compact {
		topPos = 8
	}
	ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute),
		s.Top(topPos), s.Right(14),
		s.MaxWidth(248),
	).Children(func() {
		ui.Column().Style(
			s.Background(s.RGBA(10, 14, 24, 0.93)),
			s.BorderWidth(1), s.BorderColor(theme.BorderGold),
			s.Radius(10), s.Padding(6, 8), s.Gap(4),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.65)}),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				ui.Text(fmt.Sprintf("CHAIN STACK (%d)", len(st.ChainStack))).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.LetterSpacing(0.6))
				ui.Text("LIFO").Style(s.FontSize(9), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(theme.InkMuted))
			})
			// Render top-down in LIFO resolution order (highest CL resolves first).
			for i := len(st.ChainStack) - 1; i >= 0; i-- {
				cl := st.ChainStack[i]
				ownerCol := theme.DuelCyan
				if cl.Con == 1 {
					ownerCol = theme.DuelCrimson
				}
				name := fmt.Sprintf("Card #%d", cl.Code)
				if db != nil && cl.Code != 0 {
					if c := db.Cards[cl.Code]; c != nil {
						if dn := c.DisplayName(lang); dn != "" {
							name = dn
						}
					}
				}
				statusIcon := ""
				statusLbl := ""
				statusCol := theme.InkMuted
				rowBg := s.RGBA(20, 26, 40, 0.85)
				rowBd := ownerCol.Alpha(0.55)
				if cl.Negated {
					statusIcon = "✗"
					statusLbl = "NEGATED"
					statusCol = theme.DuelCrimson
					rowBg = s.RGBA(56, 16, 24, 0.82)
					rowBd = theme.DuelCrimson
				} else if cl.Solving {
					statusIcon = "▶"
					statusLbl = "SOLVING"
					statusCol = theme.MillenniumGoldBright
					rowBg = s.RGBA(52, 40, 14, 0.90)
					rowBd = theme.MillenniumGoldBright
				} else if cl.Solved {
					statusIcon = "✓"
					statusLbl = "DONE"
					statusCol = theme.StatusEmerald
					rowBg = s.RGBA(14, 22, 32, 0.60)
					rowBd = theme.ColorBorder
				}
				linkNo := cl.LinkNo
				linkCode := cl.Code
				linkCon, linkLoc, linkSeq := cl.Con, cl.Loc, cl.Seq
				linkDesc := strings.TrimSpace(cl.DescText)
				lookupChainCard := func() *duel.FieldCard {
					if linkCode == 0 {
						return nil
					}
					if linkCon >= 0 && linkCon <= 1 {
						if linkLoc == duel.LocMZone && linkSeq >= 0 && linkSeq < len(st.MZone[linkCon]) && st.MZone[linkCon][linkSeq] != nil {
							return st.MZone[linkCon][linkSeq]
						}
						if linkLoc == duel.LocSZone && linkSeq >= 0 && linkSeq < len(st.SZone[linkCon]) && st.SZone[linkCon][linkSeq] != nil {
							return st.SZone[linkCon][linkSeq]
						}
					}
					return &duel.FieldCard{Code: linkCode, Con: linkCon, Loc: linkLoc, Seq: linkSeq}
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
					s.Padding(4, 6), s.Radius(6),
					s.Background(rowBg), s.BorderWidth(1), s.BorderColor(rowBd),
					s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
				).OnHover(func(in bool) {
					if in {
						if dc.HoverChainLink != nil {
							dc.HoverChainLink.Set(linkNo)
						}
						if fc := lookupChainCard(); fc != nil {
							dc.SelectedCard.Set(fc)
							if dc.HoveredCard != nil {
								dc.HoveredCard.Set(fc)
							}
						}
					} else {
						if dc.HoverChainLink != nil && dc.HoverChainLink.Peek() == linkNo {
							dc.HoverChainLink.Set(0)
						}
						if dc.HoveredCard != nil {
							if cur := dc.HoveredCard.Peek(); cur != nil && cur.Code == linkCode {
								dc.HoveredCard.Set(nil)
							}
						}
					}
				}).OnClick(func() {
					if fc := lookupChainCard(); fc != nil {
						dc.SelectedCard.Set(fc)
					}
				}).Children(func() {
					ui.Box().Style(
						s.Padding(1, 5), s.Radius(4),
						s.Background(ownerCol.Alpha(0.22)), s.BorderWidth(1), s.BorderColor(ownerCol),
						s.Shrink(0),
					).Children(func() {
						ui.Text(fmt.Sprintf("CL%d", cl.LinkNo)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(ownerCol))
					})
					if linkCode != 0 && dc.App != nil && dc.App.Art != nil {
						ui.Image(dc.App.Art.Get(linkCode)).Fit(ui.Cover).Style(s.Width(20), s.Height(28), s.Radius(2), s.Shrink(0))
					}
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(name).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
						if linkDesc != "" {
							ui.Text(linkDesc).Style(s.FontSize(8.5), s.TextColor(theme.InkSecondary), s.SingleLine(true))
						}
						if statusLbl != "" {
							ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
								if statusIcon != "" {
									ui.Text(statusIcon).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(statusCol))
								}
								ui.Text(statusLbl).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(statusCol), s.SingleLine(true))
							})
						}
					})
				})
			}
		})
	})
}

var defaultTableSurfaceOnce sync.Once
var defaultTableSurfaceBM *ui.Bitmap

func defaultDuelTableSurfaceBitmap() *ui.Bitmap {
	defaultTableSurfaceOnce.Do(func() {
		const w, h = 256, 192
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		type stop struct {
			at      float64
			r, g, b float64
		}
		vStops := []stop{
			{0.00, 0x15, 0x1C, 0x34},
			{0.41, 0x25, 0x38, 0x54},
			{0.50, 0x11, 0x22, 0x35},
			{0.59, 0x22, 0x40, 0x59},
			{1.00, 0x10, 0x20, 0x37},
		}
		sampleV := func(t float64) (float64, float64, float64) {
			for i := 0; i+1 < len(vStops); i++ {
				a, b := vStops[i], vStops[i+1]
				if t <= b.at {
					u := (t - a.at) / (b.at - a.at)
					return a.r + (b.r-a.r)*u, a.g + (b.g-a.g)*u, a.b + (b.b-a.b)*u
				}
			}
			last := vStops[len(vStops)-1]
			return last.r, last.g, last.b
		}
		clampByte := func(v float64) uint8 {
			if v <= 0 {
				return 0
			}
			if v >= 255 {
				return 255
			}
			return uint8(v + 0.5)
		}
		for y := 0; y < h; y++ {
			ty := float64(y) / float64(h-1)
			br, bg, bb := sampleV(ty)
			dy := (ty - 0.5) * 2.0
			for x := 0; x < w; x++ {
				tx := float64(x) / float64(w-1)
				dx := (tx - 0.5) * 2.0
				d := math.Hypot(dx, dy)
				if d > 1 {
					d = 1
				}
				var rr, rg, rb, ra float64
				if d <= 0.52 {
					u := d / 0.52
					rr = 67 + (35-67)*u
					rg = 167 + (100-167)*u
					rb = 212 + (155-212)*u
					ra = 0.30 + (0.10-0.30)*u
				} else {
					u := (d - 0.52) / 0.48
					rr = 35 + (3-35)*u
					rg = 100 + (8-100)*u
					rb = 155 + (22-155)*u
					ra = 0.10 + (0.60-0.10)*u
				}
				fr := br*(1-ra) + rr*ra
				fg := bg*(1-ra) + rg*ra
				fb := bb*(1-ra) + rb*ra
				img.SetRGBA(x, y, color.RGBA{R: clampByte(fr), G: clampByte(fg), B: clampByte(fb), A: 255})
			}
		}
		defaultTableSurfaceBM = ui.NewBitmap(img)
	})
	return defaultTableSurfaceBM
}

// paintDefaultDuelTableSurface renders an ornate carved stone-and-gold 3D arena tabletop
// that is projected by the GPU perspective matrix along with every zone and card on the board.
func paintDefaultDuelTableSurface(p *ui.Painter, r ui.Rect, field3D, showIcons bool, backdrop fieldSpellBackdropArt) {
	// Pre-baked gradient texture collapses two full-table perspective-transformed gradient passes into one.
	p.Image(defaultDuelTableSurfaceBitmap(), r, ui.Cover)
	backdrop.draw(p, r)

	if showIcons {
		paintArenaMeridian(p, r)
	}
	paintDuelTableFrame(p, r, field3D)
}

func paintRectEdges(p *ui.Painter, r ui.Rect, w float32, col s.Color) {
	p.Line(r.X, r.Y, r.X+r.W, r.Y, w, col)
	p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y+r.H, w, col)
	p.Line(r.X, r.Y, r.X, r.Y+r.H, w, col)
	p.Line(r.X+r.W, r.Y, r.X+r.W, r.Y+r.H, w, col)
}

// paintDuelTableFrame draws the metallic bronze/gold tabletop rim and thick 3D front bevel apron.
func paintDuelTableFrame(p *ui.Painter, r ui.Rect, field3D bool) {
	// Draw edges as 4 thin lines instead of full-table rounded-rect Borders so transformed
	// rasterization doesn't scan the empty interior of the 900x650 tabletop every frame.
	paintRectEdges(p, r, 2, s.RGBA(230, 193, 126, 0.84))
	innerR := ui.Rect{X: r.X + 7, Y: r.Y + 7, W: r.W - 14, H: r.H - 18}
	if !field3D {
		innerR.H = r.H - 14
	}
	paintRectEdges(p, innerR, 1.2, s.RGBA(228, 192, 118, 0.35))

	// Thick extruded 3D front table bevel lip along the bottom edge
	if field3D {
		lipH := min32(13, r.H*0.019)
		lipR := ui.Rect{X: r.X + 1, Y: r.Y + r.H - lipH, W: max32(0, r.W-2), H: lipH}
		p.FillGradient(lipR, ui.LinearGradient{
			From:  s.Hex("#405574"),
			To:    s.Hex("#080F20"),
			Angle: 180,
		}, 0)
		p.Line(r.X+2, r.Y+r.H-lipH, r.X+r.W-2, r.Y+r.H-lipH, 1.5, s.RGBA(236, 200, 126, 0.65))
	}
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
	el := dc.renderBoardSlotScaled(st, con, duel.LocMZone, seq, "EMZ", compact, scale, field3D)
	dc.rememberZoneElement(0, duel.LocMZone, pSeq, el)
	dc.rememberZoneElement(1, duel.LocMZone, oppSeq, el)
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

func (dc *DuelController) renderBoardSlotScaled(st *duel.DuelState, con int, loc uint32, seq int, label string, compact bool, scale float32, field3D bool) ui.Element {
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
	impermCol := st.IsColumnImpermed(con, loc, seq)
	targetedCard := card != nil && st.IsCardTargeted(con, loc, seq)
	slotChoices := st.ChoicesForSlot(con, loc, seq)
	isPromptChoice := len(slotChoices) > 0
	var promptChoice duel.CardChoice
	promptChoicePicked := false
	for _, sc := range slotChoices {
		if promptChoice.Code == 0 {
			promptChoice = sc
		}
		if sc.Selected || st.SelectedIdxs[sc.Index] {
			promptChoice = sc
			promptChoicePicked = true
			break
		}
	}
	if isPromptChoice && !promptChoicePicked {
		promptChoice = slotChoices[0]
	}
	drag := dc.DraggingCard.Get()
	dragValid := drag != nil && canDropOnSlot(st, drag, con, loc, seq, card != nil)
	hoverZone := dc.DragHoverZone.Get()
	dragHovered := dragValid && hoverZone.Active && hoverZone.Zone.Con == con && hoverZone.Zone.Loc == loc && hoverZone.Zone.Seq == seq

	border := theme.NeosRim
	bg := s.RGBA(6, 16, 34, 0.53)
	layout := dc.duelRenderLayout()
	showIcons := dc.App.showFieldIcons()
	grid := gridForLayout(layout, compact, field3D)
	radius := float32(1)
	if layout != data.LayoutArena {
		bg = s.RGBA(6, 8, 16, 0.68)
		border = fieldAccent(layout, con).Alpha(0.68)
		radius = 1
		if layout == data.LayoutMinimalist {
			radius = 5 * scale
			bg, border = s.RGBA(18, 22, 26, 0.38), s.RGBA(188, 200, 211, 0.27)
		} else if layout == data.LayoutOmega {
			radius = 12 * scale
			bg = fieldAccent(layout, con).Alpha(0.055)
		} else if layout == data.LayoutClassic && label != "FLD" && label != "EMZ" {
			border = fieldAccent(layout, con).Alpha(0.28)
			bg = s.RGBA(8, 10, 16, 0.30)
		}
	} else if label == "EMZ" {
		border = theme.BlueBorder
		bg = s.RGBA(9, 30, 51, 0.82)
	} else if loc == duel.LocSZone {
		bg = s.RGBA(6, 13, 30, 0.66)
	}
	bw := float32(1.2)
	if promptChoicePicked {
		border = theme.DuelEmerald
		bg = s.RGBA(20, 96, 68, 0.48)
		bw = 2.8
	} else if isPromptChoice {
		border = theme.DuelCyan
		bg = s.RGBA(24, 92, 120, 0.36)
		bw = 2.4
	} else if dragHovered {
		if con == 1 {
			border = theme.DuelCrimson
			bg = s.RGBA(110, 24, 38, 0.50)
		} else {
			border = theme.DuelEmerald
			bg = s.RGBA(18, 76, 54, 0.55)
		}
		bw = 2.5
	} else if dragValid {
		border = theme.DuelEmerald.Alpha(0.85)
		bg = s.RGBA(16, 56, 44, 0.34)
		bw = 1.8
	} else if disabledZone {
		border = theme.InkMuted
		bg = s.RGBA(12, 14, 20, 0.72)
	} else if placePickedIdx >= 0 {
		border = theme.DuelEmerald
		bg = s.RGBA(16, 68, 48, 0.52)
		bw = 2.2
	} else if targetedCard {
		border = theme.DuelCrimson
		bg = s.RGBA(128, 24, 40, 0.52)
		bw = 2.8
	} else if selectablePlace || len(actions) > 0 {
		border = theme.MillenniumGoldBright
		bg = s.RGBA(198, 152, 62, 0.24)
		bw = 2.2
	} else if impermCol {
		border = s.Hex("#B388FF")
		bg = s.RGBA(110, 62, 210, 0.28)
		bw = 2.2
	} else {
		if card != nil && layout == data.LayoutArena {
			border = theme.NeosRimTop
		} else if card != nil && layout != data.LayoutMinimalist {
			border = s.RGBA(224, 185, 110, 0.72)
		}
		border, bw = dc.App.zoneOutline(border, bw)
	}

	slotW, slotH := grid.slot*scale, grid.row*scale
	if label == "FLD" {
		slotW = grid.pile * scale
	}

	key := fmt.Sprintf("%d:%d:%d", con, loc, seq)
	el := ui.Box().Style(
		s.Width(slotW),
		s.Height(slotH),
		s.Radius(radius),
		s.Background(bg),
		s.BorderWidth(bw),
		s.BorderColor(border),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		if card != nil {
			return
		}
		linked := loc == duel.LocMZone && dc.linkedZones[duel.ZoneRef{Con: con, Loc: loc, Seq: seq}]
		if disabledZone || selectablePlace || impermCol {
			if linked {
				paintZoneCorners(p, r, loc, field3D, true)
			}
			return
		}
		paintLayoutSlot(p, r, layout, con, loc, seq, label, field3D, linked, showIcons)
	}).OnDragOver(func(v *duelCardDrag, over bool) {
		if over && canDropOnSlot(st, v, con, loc, seq, card != nil) {
			dc.DragHoverZone.Set(dragHoverState{Active: true, Zone: duel.ZoneRef{Con: con, Loc: loc, Seq: seq}})
		} else if !over {
			if cur := dc.DragHoverZone.Peek(); cur.Active && cur.Zone.Con == con && cur.Zone.Loc == loc && cur.Zone.Seq == seq {
				dc.DragHoverZone.Set(dragHoverState{})
			}
		}
	}).OnDrop(func(v *duelCardDrag, _ ui.Point) {
		dc.handleCardDrop(st, v, &duel.ZoneRef{Con: con, Loc: loc, Seq: seq})
	}).OnHover(func(in bool) {
		if dc.HoveredCard == nil {
			return
		}
		if in && card != nil && card.Code != 0 && st.IsCardVisibleToLocal(con, loc, seq, card.Pos) {
			dc.HoveredCard.Set(card)
		} else if !in {
			if cur := dc.HoveredCard.Peek(); cur == card {
				dc.HoveredCard.Set(nil)
			}
		}
	}).OnClick(func() {
		dc.PhaseBarOpen.Set(false)
		if selectablePlace {
			dc.handlePlaceClick(st, con, loc, seq)
			return
		}
		// In Battle Phase, click an opponent monster after selecting your attacker
		// to attack that exact target without requiring a drag gesture.
		if st.ActivePrompt.Kind == duel.PromptBattleCmd && con == 1 && loc == duel.LocMZone {
			if act, ok := selectedAttackAction(st, dc.MenuCardKey.Get()); ok {
				dc.PendingAttackTarget = &duel.ZoneRef{Con: con, Loc: loc, Seq: seq}
				dc.MenuCardKey.Set("")
				dc.executeAction(st, act)
				return
			}
		}
		// Allow clicking glowing target cards directly on the 3D field during target selection!
		if isPromptChoice {
			// When multiple effects or multiple Xyz Overlay materials share this same slot,
			// open the prompt choices view so the player picks the exact effect/material!
			if len(slotChoices) > 1 {
				dc.PromptPeekBoard.Set(false)
				return
			}
			dc.handleDirectFieldChoiceClick(st, promptChoice)
			return
		}
		if card != nil {
			dc.selectCardIfVisible(st, card)
		}
		if len(actions) > 0 {
			if dc.MenuCardKey.Get() == key {
				if len(actions) == 1 {
					dc.executeAction(st, actions[0])
					return
				}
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
				dc.DragHoverZone.Set(dragHoverState{})
			}
		})
	}

	el.Children(func() {
		if card == nil {
			txt := ""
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
			} else if impermCol {
				txt = "IMPERM"
				fg = s.Hex("#D8B4FE")
			}
			if txt != "" {
				ui.Text(txt).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg))
			}
			return
		}

		knownMemCode := uint32(0)
		peekGhostCode := uint32(0)
		if !card.IsFaceUp() {
			if card.Code != 0 && st.IsCardVisibleToLocal(con, loc, seq, card.Pos) &&
				((con == 1 && !st.IsOnline && (st.PeekOpponentHand || st.TakeOverOpponent)) || st.IsReplay) {
				peekGhostCode = card.Code
			} else if card.Code == 0 && (!st.IsReplay || st.ReplayVisibility == duel.ReplayVisAll) {
				knownMemCode = st.KnownZoneCard(con, loc, seq)
			}
		}
		bm := dc.App.Art.CardBackForPlayer(con)
		if card.IsFaceUp() && card.Code != 0 {
			bm = dc.App.Art.Get(card.Code)
		}
		isDefRotated := loc == duel.LocMZone && card.IsDefense()
		w, h := fieldCardSize(slotW, slotH, isDefRotated)
		cardLeft := (slotW - w) * 0.5
		cardTop := (slotH - h) * 0.5
		useSlotFade := st.Winner < 0 && dc.FX != nil && dc.FX.hasSlotTransition(con, loc, seq, card.Code)
		renderCardBody := func() {
			if useSlotFade {
				// Fade the stationary artwork in as the overlay flight, flip, or summon reaches the slot.
				// The zone continues to own input, metadata and target markers.
				code := card.Code
				ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					paintFadingCard(p, bm, r, dc.FX.slotOpacity(p, con, loc, seq, code))
				})
			} else {
				ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
			ghostCode := peekGhostCode
			ghostBorder := theme.MillenniumGoldBright.Alpha(0.90)
			ghostOpacity := float32(0.72)
			if ghostCode == 0 {
				ghostCode = knownMemCode
				ghostBorder = theme.DuelCyan.Alpha(0.85)
				ghostOpacity = 0.58
			}
			if ghostCode != 0 && !useSlotFade {
				// Millennium Eye / Replay Set preview or Known-Card Zone Memory ghost overlay inside the face-down back.
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Top(3), s.Left(3), s.Right(3), s.Bottom(3),
					s.Radius(2),
					s.Opacity(ghostOpacity),
					s.BorderWidth(1),
					s.BorderColor(ghostBorder),
				).Children(func() {
					ui.Image(dc.App.Art.Get(ghostCode)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		}
		cardShadow := s.BoxShadow{Y: 4, Blur: 8, Color: s.RGBA(0, 0, 0, 0.72)}
		if useSlotFade {
			// Overlay animation draws its own elevated shadow until handoff completes.
			cardShadow = s.BoxShadow{}
		}
		if isDefRotated {
			// Position at exact geometric center of the zone square so -90 deg rotation stays dead-center.
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(cardLeft),
				s.Top(cardTop),
				s.Width(w),
				s.Height(h),
				s.Radius(3),
				s.Rotate(-90),
				s.Shadow(cardShadow),
			).Children(renderCardBody)
		} else {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(cardLeft),
				s.Top(cardTop),
				s.Width(w),
				s.Height(h),
				s.Radius(3),
				s.Shadow(cardShadow),
			).Children(renderCardBody)
		}

		var cardMeta *data.Card
		if card.Code != 0 && st.DB != nil {
			cardMeta = st.DB.Cards[card.Code]
		}
		// On-board glowing directional Link Arrow pips around face-up Link Monsters (rotated 180 deg for Opponent)
		if loc == duel.LocMZone && card.IsFaceUp() && cardMeta != nil && cardMeta.IsLink() {
			markers := screenLinkMarkers(cardMeta.LinkMarkers(), con)
			if markers != 0 {
				// Reserve the bottom strip for Link rating and ATK.
				arrowH := min32(h, slotH-cardTop-19)
				ui.Box().IgnoreInput(true).Style(
					s.Position(s.Absolute),
					s.Left(cardLeft),
					s.Top(cardTop),
					s.Width(w),
					s.Height(arrowH),
				).Draw(func(p *ui.Painter, r ui.Rect) {
					paintCardLinkArrows(p, r, markers)
				})
			}
		}
		if loc == duel.LocMZone && card.IsFaceUp() && card.Code != 0 {
			statFont := float32(10.5)
			pipFont := float32(9)
			statPad, statGap := float32(5), float32(3)
			if slotW < 94 {
				statFont = clampFloat(slotW/7, 8, 10.5)
				statPad, statGap = 2, 1
			}
			baseATK := int32(-1)
			baseDEF := int32(-1)
			isLink := false
			isXyz := false
			var lvl uint32
			if cardMeta != nil {
				baseATK = cardMeta.ATK
				baseDEF = cardMeta.DEF
				isLink = cardMeta.IsLink()
				isXyz = cardMeta.IsXyz()
				lvl = cardMeta.Level()
			}
			if card.Level > 0 {
				lvl = card.Level
			}
			atkBase := s.Hex("#F8FAFC")
			defBase := s.Hex("#CBD5E1")
			if card.IsDefense() {
				atkBase = s.Hex("#94A3B8")
				defBase = s.Hex("#FDE68A")
			}
			atkCol := statDeltaColor(card.ATK, baseATK, atkBase)
			defCol := statDeltaColor(card.DEF, baseDEF, defBase)
			pillBorder := s.RGBA(212, 175, 95, 0.55)
			if isLink {
				pillBorder = s.RGBA(56, 189, 248, 0.72)
			} else if card.IsDefense() {
				pillBorder = s.RGBA(250, 204, 21, 0.65)
			}
			stats := ui.Row
			if slotW < 62 && !isLink {
				stats = ui.Column
			}
			stats().Style(
				s.Position(s.Absolute),
				s.Bottom(1),
				s.Left(1), s.Right(1), s.Justify(s.Center),
				s.Background(s.RGBA(8, 12, 22, 0.94)),
				s.BorderWidth(1),
				s.BorderColor(pillBorder),
				s.Radius(4),
				s.Padding(1, statPad),
				s.Align(s.Center),
				s.Gap(statGap),
			).Children(func() {
				if lvl > 0 && !compact && (slotW >= 100 || isLink) {
					pipTxt := fmt.Sprintf("★%d", lvl)
					pipCol := theme.MillenniumGoldBright
					if isLink {
						pipTxt = fmt.Sprintf("L%d", lvl)
						pipCol = s.Hex("#38BDF8")
					} else if isXyz {
						pipTxt = fmt.Sprintf("☆%d", lvl)
						pipCol = s.Hex("#D8B4FE")
					}
					ui.Text(pipTxt).Style(s.FontSize(pipFont), s.FontWeight(s.Bold), s.TextColor(pipCol), s.SingleLine(true))
				}
				ui.Text(fmt.Sprintf("%d", card.ATK)).Style(s.FontSize(statFont), s.FontWeight(s.Bold), s.TextColor(atkCol), s.SingleLine(true))
				if !isLink {
					if slotW >= 62 {
						ui.Text("/").Style(s.FontSize(statFont-1), s.TextColor(s.RGBA(148, 163, 184, 0.75)), s.SingleLine(true))
					}
					ui.Text(fmt.Sprintf("%d", card.DEF)).Style(s.FontSize(statFont), s.FontWeight(s.Bold), s.TextColor(defCol), s.SingleLine(true))
				}
			})
		} else if loc == duel.LocSZone && (seq == 0 || seq == 4 || seq == 6 || seq == 7) && card.IsFaceUp() && cardMeta != nil && cardMeta.IsPendulum() {
			glyph, bdCol := pendulumSymbol(con, seq)
			pScale := cardMeta.LScale()
			bgCol := s.RGBA(12, 43, 66, 0.94)
			if seq == 4 || seq == 7 {
				pScale = cardMeta.RScale()
				bgCol = s.RGBA(66, 18, 26, 0.94)
			}
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Bottom(2),
				s.Background(bgCol),
				s.BorderWidth(1),
				s.BorderColor(bdCol),
				s.Radius(4),
				s.Padding(1, 3), s.Align(s.Center), s.Gap(2),
			).Children(func() {
				if showIcons {
					ui.Icon(glyph).Style(s.Width(13), s.Height(13), s.TextColor(bdCol))
				}
				ui.Text(fmt.Sprint(pScale)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(bdCol), s.SingleLine(true))
			})
		}

		if label == "EMZ" && con == 1 {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(0), s.Right(0), s.Align(s.Center),
			).Children(func() {
				ui.Box().Style(
					s.Background(s.RGBA(120, 26, 38, 0.92)), s.Radius(4), s.Padding(1, 4),
				).Children(func() {
					ui.Text("OPP").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				})
			})
		}
		if targetedCard || promptChoicePicked {
			badgeTxt := "🎯 TARGET"
			badgeBg := s.RGBA(186, 26, 46, 0.96)
			if promptChoicePicked {
				badgeTxt = "✓ TARGET"
				badgeBg = s.RGBA(22, 128, 86, 0.96)
			}
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(2),
				s.Background(badgeBg), s.Radius(4), s.Padding(1, 5),
			).Children(func() {
				ui.Text(badgeTxt).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
			})
		} else if isPromptChoice {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(2), s.Left(2),
				s.Background(s.RGBA(24, 118, 156, 0.94)), s.Radius(4), s.Padding(1, 5),
			).Children(func() {
				ui.Text("PICK").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
			})
		}

		// Status micro-badges (Top-Left: NEG / REV / EYE / MEM)
		if !targetedCard && !promptChoicePicked && !isPromptChoice {
			if card.Disabled {
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(2), s.Left(2),
					s.Background(s.RGBA(185, 28, 28, 0.94)), s.Radius(4), s.Padding(1, 4),
				).Children(func() {
					ui.Text("NEG").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				})
			} else if card.Public && (card.Loc == duel.LocHand || card.Pos&duel.PosFaceDown != 0) {
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(2), s.Left(2),
					s.Background(s.RGBA(14, 116, 144, 0.94)), s.Radius(4), s.Padding(1, 4),
				).Children(func() {
					ui.Text("REV").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				})
			} else if peekGhostCode != 0 {
				badgeLbl := "EYE"
				badgeBg := s.RGBA(120, 86, 18, 0.94)
				badgeFg := theme.MillenniumGoldBright
				if st.IsReplay {
					badgeLbl = "SET"
					badgeBg = s.RGBA(30, 58, 96, 0.92)
					badgeFg = theme.TextPrimary
				}
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(2), s.Left(2),
					s.Background(badgeBg), s.Radius(4), s.Padding(1, 4),
				).Children(func() {
					ui.Text(badgeLbl).Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(badgeFg))
				})
			} else if knownMemCode != 0 {
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(2), s.Left(2),
					s.Background(s.RGBA(14, 116, 144, 0.94)), s.Radius(4), s.Padding(1, 4),
				).Children(func() {
					ui.Text("MEM").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				})
			}
		}
		// Non-overlapping Bottom-Left badge row (above stat bar) for Xyz Materials & Counters
		// so X:%d and C:%d never collide with Top-Left NEG or Top-Right Action pills.
		if len(card.Overlays) > 0 || card.Counters > 0 {
			badgeBottom := float32(20)
			if loc != duel.LocMZone {
				badgeBottom = 4
			}
			ui.Row().Style(
				s.Position(s.Absolute), s.Bottom(badgeBottom), s.Left(2), s.Gap(2), s.Align(s.Center),
			).Children(func() {
				if len(card.Overlays) > 0 {
					ui.Box().Style(
						s.Background(s.RGBA(36, 18, 68, 0.94)), s.BorderWidth(1), s.BorderColor(theme.DuelViolet),
						s.Radius(4), s.Padding(1, 4),
					).Children(func() {
						ui.Text(fmt.Sprintf("X:%d", len(card.Overlays))).Style(s.FontSize(8), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(s.Hex("#D8B4FE")))
					})
				}
				if card.Counters > 0 {
					ui.Box().Style(
						s.Background(s.RGBA(38, 28, 12, 0.94)), s.BorderWidth(1), s.BorderColor(theme.MillenniumGold.Alpha(0.75)),
						s.Radius(4), s.Padding(1, 4),
					).Children(func() {
						ui.Text(fmt.Sprintf("C:%d", card.Counters)).Style(s.FontSize(8), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(theme.MillenniumGoldBright))
					})
				}
			})
		}
		if impermCol {
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(2), s.Right(2),
				s.Background(s.RGBA(88, 42, 168, 0.92)), s.BorderWidth(1), s.BorderColor(s.Hex("#B388FF")),
				s.Radius(3), s.Padding(0, 4),
			).Children(func() {
				ui.Text("IMPERM").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
			})
		}
		if knownMemCode != 0 && !compact && st.DB != nil {
			if mc := st.DB.Cards[knownMemCode]; mc != nil && mc.Name != "" {
				memName := mc.Name
				if rs := []rune(memName); len(rs) > 12 {
					memName = string(rs[:11]) + "…"
				}
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Bottom(2),
					s.Background(s.RGBA(10, 22, 34, 0.92)),
					s.BorderWidth(1),
					s.BorderColor(theme.DuelCyan.Alpha(0.65)),
					s.Radius(4),
					s.Padding(1, 4),
				).Children(func() {
					ui.Text(memName).Style(s.FontSize(8), s.FontWeight(s.Semibold), s.TextColor(theme.DuelCyan), s.SingleLine(true))
				})
			}
		}

		if len(actions) > 0 {
			pillTxt := "⚡ ACT"
			pillBg := s.RGBA(218, 168, 46, 0.96)
			pillFg := s.Hex("#141008")
			switch actions[0].Category {
			case 8:
				pillTxt = "⚔ ATK"
				pillBg = s.RGBA(216, 62, 62, 0.96)
				pillFg = theme.TextPrimary
			case 0, 1:
				pillTxt = "★ PLAY"
			case 2:
				pillTxt = "↻ POS"
			}
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(2),
				s.Right(2),
				s.Radius(4),
				s.Padding(1, 5),
				s.Background(pillBg),
			).Children(func() {
				ui.Text(pillTxt).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(pillFg))
			})
		}
	})
	dc.rememberZoneElement(con, loc, seq, el)
	return el
}

func (dc *DuelController) renderPileZone(label string, count int, top *duel.FieldCard, accent s.Color, pile []*duel.FieldCard, player int, zone duel.PileZone, compact bool) {
	var st *duel.DuelState
	if dc.Session != nil {
		st = dc.Session.State
	}
	dc.renderPileZoneScaled(st, label, count, top, accent, pile, player, zone, compact, 1.0, false)
}

func (dc *DuelController) renderPileZoneScaled(st *duel.DuelState, label string, count int, top *duel.FieldCard, accent s.Color, pile []*duel.FieldCard, player int, zone duel.PileZone, compact bool, scale float32, field3D bool) {
	if scale <= 0 {
		scale = 1.0
	}
	layout := dc.duelRenderLayout()
	grid := gridForLayout(layout, compact, field3D)
	showIcons := dc.App.showFieldIcons()
	pw, ph := grid.pile*scale, grid.row*scale
	isRoundSocket := layout == data.LayoutOmega && (label == "GY" || label == "BAN")
	isDeck := label == "DECK" || label == "EX" || label == "EXTRA"
	isExtraDeck := isDeck && label != "DECK"
	hasArt := top != nil && top.Code != 0 && (st == nil || st.IsCardVisibleToLocal(top.Con, top.Loc, top.Seq, top.Pos))
	var stack deckStack
	if isDeck && count > 0 {
		var topFace *ui.Bitmap
		if hasArt {
			topFace = dc.App.Art.Get(top.Code)
		}
		stack = dc.deckStack(st, player, isExtraDeck, count, topFace, field3D, grid.tilt)
	}

	// Check if any card inside this GY / Extra / Banished pile has a live Activatable or Special Summon action!
	var pileActCount int
	if st != nil {
		switch zone {
		case duel.PileZoneGrave:
			pileActCount = len(st.ActionsForLoc(player, duel.LocGrave))
		case duel.PileZoneExtra:
			pileActCount = len(st.ActionsForLoc(player, duel.LocExtra))
		case duel.PileZoneRemoved:
			pileActCount = len(st.ActionsForLoc(player, duel.LocRemoved))
		default:
			if label == "DECK" {
				pileActCount = len(st.ActionsForLoc(player, duel.LocDeck))
			}
		}
	}

	var bg, borderCol s.Color
	var rad float32
	switch {
	case isRoundSocket:
		bg = s.RGBA(6, 15, 30, 0.92)
		accent = s.Hex("#FFE0A1")
		if label == "BAN" {
			accent = s.Hex("#C3B5FF")
		}
		borderCol = accent.Alpha(0.56)
		rad = minf(pw, ph) * 0.48
	case layout == data.LayoutArena:
		bg, borderCol, accent = theme.NeosFieldGlass, theme.NeosRim, theme.ColorInk
		if isDeck {
			bg = s.RGBA(6, 15, 30, 0.56)
			borderCol = theme.NeosRim.Alpha(0.22)
		}
		rad = 5
	case layout == data.LayoutMinimalist:
		bg, borderCol = s.RGBA(18, 22, 26, 0.38), s.RGBA(188, 200, 211, 0.27)
		accent, rad = fieldAccent(layout, player), 5*scale
	default:
		bg = s.RGBA(6, 9, 19, 0.75)
		borderCol = fieldAccent(layout, player).Alpha(0.60)
		if isDeck {
			bg = s.RGBA(5, 8, 17, 0.58)
			borderCol = fieldAccent(layout, player).Alpha(0.38)
		}
		if layout == data.LayoutOmega {
			accent = fieldAccent(layout, player)
		}
		rad = 2
	}
	borderWidth := float32(1.2)
	if isRoundSocket {
		borderWidth = 1.8
	}
	if pileActCount > 0 {
		borderCol, borderWidth = theme.MillenniumGoldBright, 3
	} else {
		borderCol, borderWidth = dc.App.zoneOutline(borderCol, borderWidth)
	}

	boxAttrs := []s.Attr{
		s.Width(pw),
		s.Height(ph),
		s.Radius(rad),
		s.Background(bg),
		s.BorderWidth(borderWidth),
		s.BorderColor(borderCol),
		s.Direction(s.Stacked),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
	}
	if !isDeck {
		boxAttrs = append(boxAttrs, s.Overflow(s.Clip))
	}

	el := ui.Box().Style(boxAttrs...).Draw(func(p *ui.Painter, r ui.Rect) {
		if isRoundSocket {
			// Concentric recessed 3D metallic ring well
			inner := ui.Rect{X: r.X + 7, Y: r.Y + 7, W: r.W - 14, H: r.H - 14}
			p.Border(inner, accent.Alpha(0.25), 1.0, minf(inner.W, inner.H)*0.48)
			p.FillRadialGradient(inner, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5},
				Stops: []ui.GradientStop{
					{Color: s.RGBA(8, 10, 16, 0.92), At: 0.0},
					{Color: s.RGBA(22, 37, 61, 0.65), At: 0.74},
					{Color: accent.Alpha(0.21), At: 1.0},
				},
			}, minf(inner.W, inner.H)*0.48)
			return
		}
		if isDeck {
			if layout == data.LayoutArena {
				paintZoneCorners(p, r, duel.LocSZone, field3D, false)
			}
			padInset := max32(4, min32(r.W, r.H)*0.08)
			well := ui.Rect{X: r.X + padInset, Y: r.Y + padInset, W: max32(4, r.W-padInset*2), H: max32(4, r.H-padInset*2)}
			p.Fill(well, s.RGBA(3, 7, 16, 0.34), max32(2, rad-1))
			if count > 0 {
				stack.paint(p, r)
			}
		}
	}).OnClick(func() {
		dc.PhaseBarOpen.Set(false)
		if top != nil {
			dc.selectCardIfVisible(st, top)
		}
		if zone != "" {
			dc.openLivePile(player, zone)
		} else if len(pile) > 0 {
			dc.openCustomPile(fmt.Sprintf("%s (%d)", label, len(pile)), pile)
		}
	}).Children(func() {
		if hasArt && !isDeck {
			ui.Image(dc.App.Art.Get(top.Code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.82))
		}
		if showIcons && count == 0 && isDeck {
			d := min32(pw, ph) * 0.44
			ui.Icon(deckGlyph).Style(s.Width(d), s.Height(d), s.Y(-ph*0.08), s.TextColor(accent.Alpha(0.62)))
		}
		if isDeck {
			pillRim := s.RGBA(232, 195, 116, 0.52)
			pillText := theme.ColorInk
			if layout == data.LayoutOmega {
				pillText = accent
			}
			padX := float32(5)
			padY := float32(1)
			fontSz := clampFloat(pw/7.4, 6.2, 10.0)
			if pw < 54 {
				padX = 2.5
				padY = 0.5
			}
			ui.Box().IgnoreInput(true).Style(
				s.Position(s.Absolute),
				s.Bottom(1.5),
				s.Left(0),
				s.Right(0),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Box().IgnoreInput(true).Style(
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.RGBA(7, 12, 22, 0.86)),
					s.BorderWidth(1),
					s.BorderColor(pillRim),
					s.Radius(4),
					s.Padding(padY, padX),
				).Children(func() {
					countText := fmt.Sprint(count)
					if st != nil && st.ReplayMissingSetup {
						countText = "?"
					}
					ui.Text(label+" "+countText).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(pillText), s.SingleLine(true))
				})
			})
		} else {
			countText := fmt.Sprintf("%d", count)
			if label == "BAN" && len(pile) > 0 {
				fd := 0
				for _, fc := range pile {
					if fc != nil && fc.Pos&duel.PosFaceDown != 0 {
						fd++
					}
				}
				if fd > 0 {
					countText = fmt.Sprintf("%d (%d↓)", count, fd)
				}
			}
			glyph, tint := graveGlyph, s.Hex("#FFD48B")
			if label == "BAN" {
				glyph, tint = banishedGlyph, s.Hex("#C0A5FF")
			}
			if layout == data.LayoutMinimalist {
				tint = accent
			}
			if showIcons && !hasArt {
				d := min32(pw, ph) * 0.40
				ui.Icon(glyph).Style(s.Width(d), s.Height(d), s.Y(-ph*0.115), s.TextColor(tint.Alpha(0.90)))
			}
			font := clampFloat(pw/7, 8, 13)
			if len(countText) > 3 {
				font = clampFloat(pw/9, 7, 11)
			}
			badge, gap, y := ui.Row, float32(3), ph*0.21
			if !showIcons {
				if !hasArt {
					y = 0
				}
				if pw < 58 && len(countText) > 3 {
					badge, gap = ui.Column, 0
				}
			}
			badge().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(gap), s.Y(y), s.Background(s.RGBA(6, 10, 20, 0.92)), s.Padding(1, 3), s.Radius(4)).Children(func() {
				if !showIcons || pw >= 58 || len(countText) <= 3 {
					ui.Text(label).Style(s.FontSize(font*0.86), s.FontWeight(s.Bold), s.TextColor(tint), s.SingleLine(true))
				}
				ui.Text(countText).Style(s.FontSize(font), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
			})
		}
		if pileActCount > 0 {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(3),
				s.Background(theme.MillenniumGoldBright),
				s.Radius(4),
				s.Padding(1, 6),
			).Children(func() {
				ui.Text(fmt.Sprintf("⚡ %d", pileActCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(s.Hex("#141008")))
			})
		}
	})
	loc := uint32(0)
	switch label {
	case "DECK":
		loc = duel.LocDeck
	case "EX", "EXTRA":
		loc = duel.LocExtra
	case "GY":
		loc = duel.LocGrave
	case "BAN":
		loc = duel.LocRemoved
	}
	if loc != 0 {
		dc.rememberZoneElement(player, loc, -1, el)
	}
}

func (dc *DuelController) renderFloatingArenaHUD(st *duel.DuelState) {
	mode := ""
	if dc.Session != nil {
		mode = dc.Session.Mode
	}
	turnNum := st.Turn
	if turnNum == 0 {
		turnNum = 1
	}
	layout := dc.duelRenderLayout()
	if layout == data.LayoutArena {
		dc.renderArenaLifePoints(st)
		dc.renderLethalSummary(st)
		return
	}
	playerColor, opponentColor := fieldAccent(layout, 0), fieldAccent(layout, 1)
	turnCol := playerColor
	if st.TurnPlayer == 1 {
		turnCol = opponentColor
	}
	ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute),
		s.Top(0), s.Left(0), s.Right(0),
		s.Padding(10, 14, 0, 14),
	).Children(func() {
		ui.Row().PassThrough(true).Style(
			s.Width(s.Fill),
			s.Align(s.Start),
			s.Justify(s.SpaceBetween),
			s.Gap(theme.Sp2),
		).Children(func() {
			score := ui.Row().PassThrough(true).Style(s.Shrink(0), s.Align(s.Center), s.Gap(6), s.Width(s.Fill), s.Justify(s.SpaceBetween))
			score.Children(func() {
				dc.renderFloatingLPPill(dc.App.DisplayPlayerName(st.PlayerNames[0], false), st.LP, 0, st.StartLP, playerColor, st.TurnPlayer == 0, mode != "replay")
				if layout == data.LayoutClassic {
					ui.Column().Style(
						s.MinWidth(46),
						s.Background(theme.NeosFieldGlass),
						s.BorderWidth(1.5),
						s.BorderColor(turnCol.Alpha(0.82)),
						s.Radius(10),
						s.Padding(4, 10),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shadow(theme.SoftCardShadow),
					).Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, ui.LinearGradient{From: turnCol.Alpha(0.18), To: s.Transparent, Angle: 150}, 10)
						p.Line(r.X+8, r.Y+1, r.X+r.W-8, r.Y+1, 1.2, theme.NeosRimTop)
					}).Children(func() {
						ui.Text("TURN").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary), s.LetterSpacing(0.8))
						ui.Text(fmt.Sprintf("%d", turnNum)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(turnCol), s.LineHeight(1.0))
					})
				}
				dc.renderFloatingLPPill(dc.App.DisplayPlayerName(st.PlayerNames[1], true), st.LP, 1, st.StartLP, opponentColor, st.TurnPlayer == 1, false)
			})
		})
	})
	dc.renderLethalSummary(st)
}

func (dc *DuelController) renderDuelSidebarControls(st *duel.DuelState) {
	mode := dc.Session.Mode
	ui.Row().Style(
		s.Shrink(0), s.MinWidth(0), s.Width(s.Fill), s.Wrap(true), s.Justify(s.Center),
		s.Align(s.Center),
		s.Gap(5),
		s.Background(theme.ColorCanvas.Alpha(0.72)),
		s.BorderWidth(1),
		s.BorderColor(theme.NeosRim.Alpha(0.72)),
		s.Radius(10),
		s.Padding(6, 8),
		s.Shadow(theme.SoftCardShadow),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X+10, r.Y+1, r.X+r.W-10, r.Y+1, 1, theme.NeosRimTop.Alpha(0.4))
	}).Children(func() {
		if mode != "replay" && dc.App != nil && dc.App.SetHideChainButtons != nil {
			ui.Dynamic(func() {
				if dc.App.SetHideChainButtons.Get() {
					return
				}
				_ = dc.App.SetUILang.Get()
				cm := dc.ChainMode.Get()
				// Clean 3-state chain control (Auto / On / Off); advanced timing toggles stay in Settings.
				presets := []struct {
					id    string
					label string
					tip   string
					col   s.Color
				}{
					{duel.ChainModeAuto, dc.App.T("duel.chain_short_auto"), "Auto Chain: prompt on key response windows", theme.ColorAccentBright},
					{duel.ChainModeOn, dc.App.T("duel.chain_short_on"), "Chain ON: prompt at every legal response window", theme.DuelEmerald},
					{duel.ChainModeOff, dc.App.T("duel.chain_short_off"), "Chain OFF: auto-pass optional chains (hold A to override)", theme.DuelCrimson},
				}
				ui.Row().Style(
					s.Background(s.RGBA(8, 10, 18, 0.84)),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(7),
					s.Padding(3, 5),
					s.Gap(4),
					s.Align(s.Center),
				).Children(func() {
					for _, pr := range presets {
						item := pr
						active := cm == item.id || (item.id == duel.ChainModeAuto && cm == duel.ChainModeSmart)
						bg := s.Transparent
						fg := theme.TextSecondary
						bc := s.Transparent
						if active {
							bg = item.col.Alpha(0.15)
							fg = item.col
							bc = item.col.Alpha(0.50)
						}
						ui.Box().Tooltip(item.tip).Style(
							s.Padding(4, 9),
							s.Radius(5),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Hover(s.BorderColor(item.col)),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if dc.Session != nil {
								dc.ChainMode.Set(dc.Session.SetChainMode(item.id))
							}
						}).Children(func() {
							ui.Text(item.label).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(fg))
						})
					}
				})
			})
		}

		// Live CPU Take Over toggle (Online & Solo / CPU vs CPU)
		dc.renderAutoPilotToggle(false)

		// Practice mode toggles (Hand Test): Peek Opponent Hand / Take Over Opponent
		dc.renderPracticeHUDToggles(false)

		// Online Latency / Rejoin pill
		dc.renderOnlineNetHUD(st, false)

		// Online Turn Timer readout (STOC_TIME_LIMIT)
		if st.TurnTimer[0] > 0 || st.TurnTimer[1] > 0 {
			sec := st.TurnTimer[st.TurnPlayer]
			tCol := theme.DuelCyan
			if sec > 0 && sec <= 30 {
				tCol = theme.DuelCrimson
			}
			ui.Box().Style(
				s.Padding(3, 7), s.Radius(6),
				s.Background(s.RGBA(18, 24, 40, 0.92)),
				s.BorderWidth(1), s.BorderColor(tCol),
			).Children(func() {
				ui.Text(fmt.Sprintf("%ds", sec)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tCol))
			})
		}

		// Quick Audio Mute toggle
		if dc.App != nil && dc.App.AudioMuted != nil {
			ui.Dynamic(func() {
				muted := dc.App.AudioMuted.Get()
				icon := theme.IconVolume
				icColor := theme.MillenniumGold
				if muted {
					icon = theme.IconMuted
					icColor = theme.TextDim
				}
				ui.Box().Style(
					s.Padding(6, 9),
					s.Radius(6),
					s.Background(s.RGBA(20, 25, 38, 0.88)),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.MillenniumGold)),
				).OnClick(func() {
					dc.App.ToggleMute()
				}).Children(func() {
					ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(icColor))
				})
			})
		}

		// In-Match Settings Modal button
		ui.Row().Style(
			s.Padding(5, 10),
			s.Gap(6),
			s.Radius(6),
			s.Background(s.RGBA(20, 25, 38, 0.88)),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderSubtle),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.BorderColor(theme.MillenniumGold)),
		).OnClick(func() {
			dc.SettingsOpen.Set(true)
		}).Children(func() {
			ui.Icon(theme.IconSettings).Style(s.Width(15), s.Height(15), s.TextColor(theme.MillenniumGoldBright))
			ui.Text(dc.App.T("nav.settings")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
		})

		// Mode Action (Surrender / Leave / Reset Hand / Exit)
		switch mode {
		case "handtest":
			ui.Button(dc.App.T("duel.reset_hand")).Style(s.Padding(5, 11), s.FontSize(12.5)).OnClick(func() {
				dc.Start(dc.LastConfig)
			})
			ui.PrimaryButton("← "+dc.App.T("nav.decks")).Style(s.Padding(5, 11), s.FontSize(12.5)).OnClick(func() {
				dc.Leave()
			})
		case "puzzle":
			ui.Button(dc.App.T("duel.restart")).Style(s.Padding(5, 11), s.FontSize(12.5)).OnClick(func() {
				dc.Start(dc.LastConfig)
			})
			ui.Button(dc.App.T("duel.exit")).Style(s.Padding(5, 11), s.FontSize(12.5)).OnClick(func() {
				dc.Leave()
			})
		case "replay":
			ui.PrimaryButton(dc.App.T("duel.exit")).Style(s.Padding(5, 12), s.FontSize(12.5)).OnClick(func() {
				dc.Leave()
			})
		default:
			if st.Winner < 0 && !dc.isSpectating() {
				ui.Button(dc.App.T("duel.surrender")).Style(s.Padding(5, 12), s.FontSize(12.5), s.TextColor(theme.DuelCrimson), s.Background(theme.DuelCrimson.Alpha(0.08)), s.BorderColor(theme.DuelCrimson.Alpha(0.30)), s.Hover(s.Background(theme.DuelCrimson.Alpha(0.18)))).OnClick(func() {
					dc.ConfirmSurrender.Set(true)
				})
			} else {
				ui.PrimaryButton(dc.App.T("duel.leave_duel")).Style(s.Padding(5, 12), s.FontSize(12.5)).OnClick(func() {
					dc.Leave()
				})
			}
		}
	})
}

func (dc *DuelController) renderLethalSummary(st *duel.DuelState) {
	// Bottom-Left Floating Pill: Optional Board ATK / Lethal Summary (only shown when you have attackers)
	if lethal := duel.ComputeBoardLethal(st); lethal.AttackerCount > 0 && st.LP[1] > 0 {
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Bottom(0), s.Left(0),
			s.Padding(0, 0, 14, 14),
		).Children(func() {
			canAttackNow := st.TurnPlayer == 0 && st.Turn > 1
			lCol := theme.ColorAccentBright
			lLabel := fmt.Sprintf("%d short of lethal", lethal.DamageShortage)
			if !canAttackNow {
				lCol = theme.InkSecondary
				if st.Turn <= 1 {
					lLabel = "Turn 1 · No Battle"
				} else {
					lLabel = "Opponent's Turn"
				}
			} else if lethal.HasOpenLethal {
				lCol = theme.StatusEmerald
				lLabel = "Lethal on board"
			} else if lethal.HasRawLethal {
				lLabel = fmt.Sprintf("Blockers: %d", lethal.OppMonsters)
			}
			ui.Row().Style(
				s.Background(s.RGBA(8, 14, 26, 0.94)),
				s.BorderWidth(1),
				s.BorderColor(lCol.Alpha(0.42)),
				s.Radius(8), s.Gap(8), s.Align(s.Center),
				s.Padding(6, 9),
			).Children(func() {
				ui.Icon(theme.IconSwords).Style(s.Width(16), s.Height(16), s.TextColor(lCol))
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text(fmt.Sprintf("%d ATK  ·  ×%d", lethal.TotalATK, lethal.AttackerCount)).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(lCol))
					ui.Text(lLabel).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
				})
			})
		})
	}
}

func (dc *DuelController) renderDelayChainAndHoldPill(compact bool) {
	padV, padH := float32(4), float32(9)
	fontSz := float32(12.5)
	if compact {
		padV, padH = 3, 6
		fontSz = 10.5
	}
	// Random Delay Chain anti-tell toggle (0.5–2.5s)
	delayOn := dc.DelayChain.Get()
	dBg := s.Transparent
	dFg := theme.InkMuted
	dBc := s.Transparent
	if delayOn {
		dBg = theme.ColorSurface
		dFg = theme.DuelCyan
		dBc = theme.DuelCyan
	}
	ui.Box().Style(
		s.Padding(padV, padH),
		s.Radius(4),
		s.Background(dBg),
		s.BorderWidth(1),
		s.BorderColor(dBc),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		next := !delayOn
		if dc.Session != nil {
			next = dc.Session.SetDelayChain(next)
		}
		dc.DelayChain.Set(next)
		if dc.App != nil && dc.App.SetFakeDelay != nil {
			dc.App.SetFakeDelay.Set(next)
			if dc.App.Config != nil {
				dc.App.Config.FakeDelay = next
				_ = dc.App.Config.Save()
			}
		}
	}).Children(func() {
		ui.Text(dc.App.T("duel.delay")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(dFg))
	})

	// Auto vs Manual Card Placement quick toggle
	autoPlaceOn := dc.AutoPlace.Get()
	pBg, pFg, pBc := s.Transparent, theme.InkMuted, s.Transparent
	pLbl := "Man"
	if autoPlaceOn {
		pBg = theme.ColorSurface
		pFg = theme.DuelEmerald
		pBc = theme.DuelEmerald
		pLbl = "AutoPlace"
		if compact {
			pLbl = "AutoP"
		}
	}
	ui.Box().Style(
		s.Padding(padV, padH),
		s.Radius(4),
		s.Background(pBg),
		s.BorderWidth(1),
		s.BorderColor(pBc),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		next := !autoPlaceOn
		randP := dc.App != nil && dc.App.SetRandomizePlace != nil && dc.App.SetRandomizePlace.Get()
		if dc.Session != nil {
			dc.Session.SetAutoPlace(next, next, randP)
		}
		dc.AutoPlace.Set(next)
		if dc.App != nil {
			if dc.App.SetAutoMonsterPlace != nil {
				dc.App.SetAutoMonsterPlace.Set(next)
			}
			if dc.App.SetAutoSTPlace != nil {
				dc.App.SetAutoSTPlace.Set(next)
			}
			if dc.App.Config != nil {
				dc.App.Config.AutoMonsterPlace = next
				dc.App.Config.AutoSTPlace = next
				_ = dc.App.Config.Save()
			}
		}
	}).Children(func() {
		ui.Text(pLbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(pFg))
	})

	// Touch/Mouse Hold Chain Override pill (cycles None -> Bluff ON -> Hide OFF -> None) + live physical Hold A/S/RMB/MMB indicator
	ui.Dynamic(func() {
		touchHold := dc.TouchHoldOverride.Get()
		hold := dc.ChainHoldBadge.Get()
		lbl := dc.App.T("duel.hold")
		bg := s.Transparent
		fg := theme.InkMuted
		bc := s.Transparent
		if hold == duel.ChainHoldForce {
			lbl = "HOLD · BLUFF"
			bg = s.RGBA(92, 66, 16, 0.92)
			fg = theme.MillenniumGoldBright
			bc = theme.MillenniumGold
		} else if hold == duel.ChainHoldSuppress {
			lbl = "HOLD · HIDE"
			bg = s.RGBA(86, 22, 32, 0.92)
			fg = s.Hex("#FFB3B3")
			bc = theme.DuelCrimson
		}
		ui.Box().Style(
			s.Padding(padV, padH),
			s.Radius(4),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(bc),
			s.Cursor(s.CursorPointer),
		).OnClick(func() {
			next := duel.ChainHoldForce
			switch touchHold {
			case duel.ChainHoldForce:
				next = duel.ChainHoldSuppress
			case duel.ChainHoldSuppress:
				next = duel.ChainHoldNone
			}
			if dc.Session != nil {
				next = dc.Session.SetChainHoldMode(next)
			}
			dc.TouchHoldOverride.Set(next)
			dc.ChainHoldBadge.Set(next)
		}).Children(func() {
			ui.Text(lbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(fg))
		})
	})

	// Active Turn-Lock / Restriction Pills (e.g. DARK Lock, Link Only (ED), No Battle Phase)
	ui.Dynamic(func() {
		_ = dc.Version.Get()
		if dc.Session == nil || dc.Session.State == nil {
			return
		}
		st := dc.Session.State
		if len(st.ActiveTurnLocks) == 0 {
			return
		}
		for _, lk := range st.ActiveTurnLocks {
			lock := lk
			bg := s.RGBA(92, 54, 14, 0.92)
			fg := s.Hex("#FFD27A")
			bc := s.Hex("#E5A23B")
			lbl := "LOCK · " + lock.Label
			if lock.Player == 1 {
				bg = s.RGBA(74, 22, 32, 0.88)
				fg = s.Hex("#FFB3B3")
				bc = theme.DuelCrimson
				lbl = "OPP LOCK · " + lock.Label
			}
			ui.Box().Style(
				s.Padding(padV, padH),
				s.Radius(4),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bc),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				if lock.SourceCode != 0 {
					dc.SelectedCard.Set(&duel.FieldCard{
						Code: lock.SourceCode,
						Con:  lock.Player,
						Pos:  duel.PosFaceUpAttack,
					})
				}
			}).Children(func() {
				ui.Text(lbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(fg))
			})
		}
	})
}

func (dc *DuelController) renderAutoPilotToggle(compact bool) {
	if dc.Session == nil || dc.Session.State == nil {
		return
	}
	m := dc.Session.Mode
	if m != "online" && m != "solo" {
		return
	}
	// In online spectator mode (not seated as a player), hide CPU takeover.
	if m == "online" && (dc.isSpectating() || dc.Session.State.RevealAll) {
		return
	}
	isCPUvsCPU := dc.Session.State.CPUvsCPU
	ui.Dynamic(func() {
		on := dc.AutoPilot != nil && dc.AutoPilot.Get()
		padV, padH := float32(4), float32(9)
		fontSz := float32(12)
		if compact {
			padV, padH = 3, 7
			fontSz = 10.5
		}
		bg := s.RGBA(10, 13, 22, 0.88)
		fg := theme.InkMuted
		bc := theme.ColorBorder
		lbl := dc.App.T("duel.cpu_auto")
		if on {
			bg = s.RGBA(14, 48, 66, 0.94)
			fg = theme.DuelCyan
			bc = theme.DuelCyan
			if isCPUvsCPU {
				lbl = "CPU vs CPU"
			} else {
				lbl = "CPU ON"
			}
		} else if isCPUvsCPU {
			bg = s.RGBA(62, 46, 16, 0.92)
			fg = theme.MillenniumGold
			bc = theme.MillenniumGold
			lbl = "Manual"
		}
		ui.Box().Style(
			s.Padding(padV, padH),
			s.Radius(6),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(bc),
			s.Cursor(s.CursorPointer),
		).OnClick(func() {
			if dc.Session != nil {
				next := dc.Session.SetAutoPilot(!on)
				if dc.AutoPilot != nil {
					dc.AutoPilot.Set(next)
				}
			}
		}).Children(func() {
			ui.Text(lbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(fg))
		})
	})
}

func (dc *DuelController) renderPracticeHUDToggles(compact bool) {
	// Show full practice controls in Hand Test mode, and a compact Millennium Eye toggle in local Solo mode.
	if dc.Session == nil || !dc.Session.SupportsPracticeControls() {
		return
	}
	isHandTest := dc.Session.Mode == "handtest"
	isSolo := dc.Session.Mode == "solo"
	if !isHandTest && !isSolo {
		return
	}
	ui.Dynamic(func() {
		peekOn := dc.PeekOppHand.Get()
		takeOverOn := dc.TakeOverOpp.Get()
		htOpen := dc.HandtrapDrawerOpen != nil && dc.HandtrapDrawerOpen.Get()
		padV, padH := float32(4), float32(9)
		fontSz := float32(12.5)
		if compact {
			padV, padH = 3, 7
			fontSz = 10.5
		}
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Row().Style(
				s.Background(s.RGBA(8, 10, 18, 0.84)),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(7),
				s.Padding(3, 5),
				s.Gap(4),
				s.Wrap(true),
				s.Align(s.Center),
			).Children(func() {
				if !dc.AutoPilot.Get() {
					ui.Button(dc.App.T("solo.hint")).Style(s.Padding(padV, padH), s.FontSize(fontSz)).OnClick(func() {
						hint := dc.Session.PracticeHint()
						if hint == "" {
							hint = dc.App.T("solo.hint_wait")
						}
						dc.App.ShowToast(hint)
					})
				}
				// Millennium Eye toggle (reveals opponent hand & face-down cards in local Solo / Hand Test).
				peekBg := s.Transparent
				peekFg := theme.InkMuted
				peekBorder := s.Transparent
				if peekOn || takeOverOn {
					peekBg = s.RGBA(72, 54, 14, 0.92)
					peekFg = theme.MillenniumGoldBright
					peekBorder = theme.MillenniumGoldBright
				}
				ui.Box().Style(
					s.Padding(padV, padH),
					s.Radius(4),
					s.Background(peekBg),
					s.BorderWidth(1),
					s.BorderColor(peekBorder),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if dc.Session != nil {
						dc.PeekOppHand.Set(dc.Session.SetPeekOpponentHand(!peekOn))
					}
				}).Children(func() {
					ui.Text(dc.App.T("duel.eye_peek")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(peekFg))
				})

				if isHandTest {
					// Take Over Opponent toggle
					toBg := s.Transparent
					toFg := theme.InkMuted
					toBorder := s.Transparent
					toLabel := "Opp AI"
					if takeOverOn {
						toBg = s.RGBA(86, 22, 32, 0.92)
						toFg = s.Hex("#FFB3B3")
						toBorder = theme.DuelCrimson
						toLabel = "Take Over"
					}
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(toBg),
						s.BorderWidth(1),
						s.BorderColor(toBorder),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if dc.Session != nil {
							dc.TakeOverOpp.Set(dc.Session.SetTakeOverOpponent(!takeOverOn))
						}
					}).Children(func() {
						ui.Text(toLabel).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(toFg))
					})
				}

				// Hand Test 1-step Undo Last Action button
				if dc.Session != nil && dc.Session.Mode == "handtest" {
					_ = dc.Version.Get()
					canUndo := dc.Session.CanUndoHandTest()
					undoCount := dc.Session.HandTestUndoCount()
					uFg := theme.InkMuted
					uBc := s.Transparent
					if canUndo {
						uFg = theme.DuelCyan
						uBc = theme.DuelCyan
					}
					uLbl := dc.App.T("deck.undo")
					if undoCount > 0 {
						uLbl = fmt.Sprintf("%s (%d)", dc.App.T("deck.undo"), undoCount)
					}
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(s.Transparent),
						s.BorderWidth(1),
						s.BorderColor(uBc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if !canUndo || dc.Session == nil {
							return
						}
						undid, err := dc.Session.UndoLastAction()
						if err != nil {
							dc.App.ShowToast(dc.App.Tf("duel.toast_undo_err", err.Error()))
						} else if undid {
							dc.bump()
							dc.App.ShowToast(dc.App.T("duel.toast_undo_ok"))
						}
					}).Children(func() {
						ui.Text(uLbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(uFg))
					})

					// Restore exact Turn 1 opening hand & clear injected handtraps
					canRestore := dc.Session.CanRestoreHandTestOpening()
					rFg := theme.InkMuted
					rBc := s.Transparent
					if canRestore {
						rFg = theme.MillenniumGoldBright
						rBc = theme.BorderGold
					}
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(s.Transparent),
						s.BorderWidth(1),
						s.BorderColor(rBc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if !canRestore || dc.Session == nil {
							return
						}
						restored, err := dc.Session.RestoreHandTestOpening()
						if err != nil {
							dc.App.ShowToast(dc.App.Tf("duel.toast_undo_err", err.Error()))
						} else if restored {
							dc.bump()
							dc.App.ShowToast(dc.App.T("duel.toast_restore_opening_ok"))
						}
					}).Children(func() {
						ui.Text(dc.App.T("duel.restore_opening")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(rFg))
					})

					// Mid-practice opponent handtrap injection drawer toggle
					injCount := dc.Session.HandTestInjectedCount()
					htBg := s.Transparent
					htFg := theme.InkSecondary
					htBc := theme.ColorBorder
					if htOpen || injCount > 0 {
						htBg = s.RGBA(82, 24, 38, 0.88)
						htFg = s.Hex("#FFB8C6")
						htBc = theme.DuelCrimson
					}
					htLbl := dc.App.T("duel.add_handtrap")
					if injCount > 0 {
						htLbl = fmt.Sprintf("%s (%d)", htLbl, injCount)
					}
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(htBg),
						s.BorderWidth(1),
						s.BorderColor(htBc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if dc.HandtrapDrawerOpen != nil {
							dc.HandtrapDrawerOpen.Set(!htOpen)
						}
					}).Children(func() {
						ui.Text(htLbl).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(htFg))
					})
				}

				if isHandTest {
					if dc.solver != nil {
						ui.Button(dc.App.T("solver.title")).Style(s.Padding(padV, padH), s.FontSize(fontSz)).OnClick(func() { dc.solver.open.Set(true) })
					}
					// Export current board state as a runnable YGOPro .lua Duel Puzzle
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(s.Transparent),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						dc.openSavePuzzleModal()
					}).Children(func() {
						ui.Text(dc.App.T("duel.puzzle_lua")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					})
					// Save current combo line to the active deck's Combo Guides (great with Pass-Only Wall)
					ui.Box().Style(
						s.Padding(padV, padH),
						s.Radius(4),
						s.Background(s.Transparent),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						dc.saveCurrentDuelAsComboGuide()
					}).Children(func() {
						ui.Text(dc.App.T("duel.save_combo")).Style(s.FontSize(fontSz), s.FontWeight(s.Bold), s.TextColor(theme.StatusEmerald))
					})
				}
			})

			if isHandTest && htOpen && dc.Session != nil {
				type quickHT struct {
					label string
					code  uint32
				}
				staples := []quickHT{
					{"Ash", duel.CardAshBlossom},
					{"Maxx C", duel.CardMaxxC},
					{"Imperm", duel.CardImpermanence},
					{"Veiler", duel.CardEffectVeiler},
					{"Nibiru", duel.CardNibiru},
					{"Droll", duel.CardDrollLockBird},
					{"Ogre", duel.CardGhostOgre},
					{"Fuwalos", duel.CardMulcharmyFuwa},
				}
				ui.Row().Style(
					s.Background(s.RGBA(14, 12, 24, 0.92)),
					s.BorderWidth(1),
					s.BorderColor(theme.DuelCrimson.Alpha(0.75)),
					s.Radius(7),
					s.Padding(4, 6),
					s.Gap(4),
					s.Wrap(true),
					s.Align(s.Center),
				).Children(func() {
					ui.Text(dc.App.T("duel.inject_opp_hint")).Style(s.FontSize(fontSz-1), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					for _, ht := range staples {
						code := ht.code
						lbl := ht.label
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(4),
							s.Background(s.RGBA(54, 20, 32, 0.85)),
							s.BorderWidth(1),
							s.BorderColor(theme.DuelCrimson.Alpha(0.65)),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
						).OnClick(func() {
							if dc.Session == nil {
								return
							}
							ok, err := dc.Session.InjectHandTestOpponentCard(code)
							if err != nil {
								dc.App.ShowToast(dc.App.Tf("duel.toast_undo_err", err.Error()))
								return
							}
							if !ok {
								dc.App.ShowToast(dc.App.T("duel.toast_inject_full"))
								return
							}
							dc.PeekOppHand.Set(true)
							dc.TakeOverOpp.Set(true)
							dc.bump()
							dc.App.ShowToast(dc.App.Tf("duel.toast_inject_ok", lbl))
						}).Children(func() {
							ui.Text("+ "+lbl).Style(s.FontSize(fontSz-0.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FFD1DA")))
						})
					}
				})
			}
		})
	})
}

func (dc *DuelController) renderFloatingLPPill(name string, targetLP [2]int, playerIdx, startLP int, accent s.Color, isActiveTurn, isLocalPlayer bool) {
	var avatar *ui.Bitmap
	if dc.App != nil && dc.App.SetPlayerAvatar != nil {
		_ = dc.App.SetPlayerAvatar.Get()
		if dc.App.Art != nil {
			avatar = dc.App.Art.PlayerAvatar()
		}
	}
	suppress := (dc.App != nil && dc.App.noAnimations()) || (dc.App != nil && dc.App.SetSuppressHeavyFX != nil && dc.App.SetSuppressHeavyFX.Get())
	// Show the exact packet value in replays. Rolling from the previous
	// playhead position disagrees with the LP graph after a jump or pause.
	suppress = suppress || (dc.Session != nil && dc.Session.Mode == "replay")
	lowLP := targetLP[playerIdx] > 0 && targetLP[playerIdx] <= 2000
	borderCol := theme.NeosRim
	if lowLP {
		borderCol = theme.NeosRose.Alpha(0.90)
	} else if isActiveTurn {
		borderCol = accent
	}
	sc := dc.duelScale()
	avatarSize := float32(26) * sc
	denom := float32(maxInt(startLP, 1))
	width, lpSize := 196*sc, float32(20)
	isArena := dc.duelRenderLayout() == data.LayoutArena
	if isArena {
		width, lpSize = max32(dc.arenaLPWidth(), 188*sc), 22
	}
	fillGrad := theme.SimLPPlayerGradient
	borderGrad := theme.MetallicCyanBorder
	if playerIdx == 1 {
		fillGrad = theme.SimLPOppGradient
		borderGrad = theme.MetallicCrimsonBorder
	}
	if lowLP {
		borderGrad = theme.MetallicCrimsonBorder
	} else if isActiveTurn {
		borderGrad = theme.MetallicGoldBorder
	}
	cut := float32(11) * sc
	ui.Column().Style(
		s.Width(width),
		s.Background(s.Transparent),
		s.Padding(7, 12),
		s.Gap(4),
		s.Shadow(theme.SoftCardShadow),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		gradCol := accent
		if lowLP {
			gradCol = theme.DuelCrimson
		} else if isActiveTurn {
			gradCol = theme.ColorAccent
		}
		theme.PaintAsymPlaque(p, r, cut, fillGrad, borderGrad, gradCol)
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
				if isLocalPlayer && avatar != nil {
					ui.Image(avatar).Fit(ui.Cover).Style(s.Width(avatarSize), s.Height(avatarSize), s.Radius(3), s.BorderWidth(1), s.BorderColor(borderCol), s.Shrink(0))
				}
				if isActiveTurn {
					ui.Box().Style(s.Width(7), s.Height(7), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
						theme.PaintDiamondEmblem(p, r, theme.ColorAccentBright)
					})
				}
				ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
			})
			// Rolling LP readout with critically-damped interpolation + value-change bump tween
			ui.Box().Style(s.Width(74*sc), s.Height(24*sc), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
				dispLP := targetLP[playerIdx]
				rolling := false
				if dc.FX != nil && !suppress && !p.ReduceMotion() {
					now := p.Now()
					if now.IsZero() {
						now = time.Now()
					}
					d, rFlag := dc.FX.DisplayLP(targetLP, now)
					dispLP = d[playerIdx]
					rolling = rFlag
				}
				delta := dispLP - targetLP[playerIdx]
				textCol := accent
				if lowLP && !rolling {
					textCol = theme.DuelCrimson
				}
				if rolling && delta > 20 {
					textCol = theme.DuelCrimson
				} else if rolling && delta < -20 {
					textCol = theme.StatusEmerald
				}
				scale := lpBumpScale(delta)
				if suppress || p.ReduceMotion() {
					scale = 1.0
				}
				l := p.ShapeText(fmt.Sprintf("%d", dispLP), s.Of(s.Font(theme.UIFontMono), s.FontSize(lpSize), s.FontWeight(s.Bold)), 0)
				if l.Width > r.W {
					l = p.ShapeText(fmt.Sprintf("%d", dispLP), s.Of(s.Font(theme.UIFontMono), s.FontSize(lpSize*r.W/l.Width), s.FontWeight(s.Bold)), 0)
				}
				tx := r.X + r.W - l.Width
				ty := r.Y + (r.H-l.Height)*0.5
				draw := func() {
					// Crisp dark drop shadow behind LP digits for duel-disk contrast
					p.Text(l, tx+1, ty+1.5, s.RGBA(0, 0, 0, 0.85))
					p.Text(l, tx, ty, textCol)
				}
				if scale > 1.005 {
					p.Transform(scaleAround(tx+l.Width*0.5, ty+l.Height*0.5, scale), draw)
				} else {
					draw()
				}
				if rolling {
					p.AnimationFrame()
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(1)).Draw(func(p *ui.Painter, r ui.Rect) {
			dispLP := targetLP[playerIdx]
			rolling := false
			if dc.FX != nil && !suppress && !p.ReduceMotion() {
				now := p.Now()
				if now.IsZero() {
					now = time.Now()
				}
				d, rFlag := dc.FX.DisplayLP(targetLP, now)
				dispLP = d[playerIdx]
				rolling = rFlag
			}
			targetPct := clamp01(float32(targetLP[playerIdx]) / denom)
			dispPct := clamp01(float32(dispLP) / denom)
			p.Fill(r, s.RGBA(0, 0, 0, 0.55), 1)
			p.Border(r, s.RGBA(255, 255, 255, 0.12), 0.75, 1)
			// Trailing damage-ghost bar when rolling down from a hit
			if dispPct > targetPct+0.005 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * dispPct, H: r.H}, s.RGBA(255, 232, 168, 0.72), 2.5)
			}
			if fill := min32(targetPct, dispPct); fill > 0 {
				bar := ui.Rect{X: r.X, Y: r.Y, W: r.W * fill, H: r.H}
				barCol := accent
				if lowLP {
					barCol = theme.DuelCrimson
				}
				p.FillGradient(bar, ui.LinearGradient{From: barCol, To: barCol.Mix(theme.ColorInk, 0.4), Angle: 90}, 2.5)
			}
			for i := 1; i < 8; i++ {
				x := r.X + r.W*float32(i)/8
				p.Line(x, r.Y, x, r.Y+r.H, 1.5, s.RGBA(7, 12, 23, 0.60))
			}
			if rolling {
				p.AnimationFrame()
			}
		})
		if dc.Session != nil && dc.Session.State != nil && (playerIdx == 0 || playerIdx == 1) {
			st := dc.Session.State
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(1, 0, 0, 0)).Children(func() {
				zoneStat := func(lbl string, n int, col s.Color) {
					ui.Text(fmt.Sprintf("%s %d", lbl, n)).Style(
						s.Font(theme.UIFontMono), s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(col), s.SingleLine(true),
					)
				}
				zoneStat("H", len(st.Hand[playerIdx]), theme.ColorInk)
				zoneStat("D", st.DeckCount[playerIdx], theme.InkSecondary)
				zoneStat("EX", st.ExtraCount[playerIdx], theme.CatMauve)
				zoneStat("GY", len(st.Grave[playerIdx]), theme.NeosGold)
				if len(st.Removed[playerIdx]) > 0 {
					zoneStat("RM", len(st.Removed[playerIdx]), theme.NeosSignal)
				}
			})
		}
	})
}

// renderRightTurnPhaseOrb renders a Shadowverse: Worlds Beyond–inspired tactile circular
// Turn/Phase orb anchored to the right edge of the full-bleed arena.
func (dc *DuelController) renderRightTurnPhaseOrb(st *duel.DuelState, sc float32) {
	if dc.Session == nil || st.Winner >= 0 {
		return
	}
	pr := st.ActivePrompt
	// Keep the center clear while picking a zone placement or displaying a brief negate ping.
	alignRight := dc.App != nil && dc.App.SetAlignPhaseRight != nil && dc.App.SetAlignPhaseRight.Get()
	hasNegate := st.LastNegateBanner != "" && time.Since(st.LastNegateAt) < 4*time.Second
	if !alignRight && (pr.Kind == duel.PromptSelectPlace || hasNegate) {
		return
	}
	isPlayerCmd := dc.Session.Mode != "replay" && (pr.Kind == duel.PromptIdleCmd || pr.Kind == duel.PromptBattleCmd)
	canBP := pr.Kind == duel.PromptIdleCmd && pr.CanBP
	canM2 := pr.Kind == duel.PromptBattleCmd && pr.CanM2
	canEP := (pr.Kind == duel.PromptIdleCmd && pr.CanEP) || (pr.Kind == duel.PromptBattleCmd && pr.CanEP)
	canShuffle := pr.Kind == duel.PromptIdleCmd && pr.CanShuffle

	turnNum := st.Turn
	if turnNum == 0 {
		turnNum = 1
	}
	turnTxt := dc.App.Tf("duel.turn_fmt", turnNum)
	myTurn := st.TurnPlayer == 0

	orbBg := s.RGBA(34, 27, 15, 0.94)
	orbHover := s.RGBA(52, 41, 22, 0.98)
	orbBorder := theme.ColorAccentBright
	turnCaption := "YOUR TURN"
	turnBadgeCol := theme.MillenniumGoldBright
	if !myTurn {
		orbBg = s.RGBA(58, 18, 26, 0.92)
		orbHover = orbBg
		orbBorder = theme.DuelCrimson
		turnCaption = "OPP TURN"
		turnBadgeCol = theme.DuelCrimson
	}

	phases := []duelPhaseButton{
		{"DP", st.Phase == duel.PhaseDraw, false, nil},
		{"SP", st.Phase == duel.PhaseStandby, false, nil},
		{"M1", st.Phase == duel.PhaseMain1, false, nil},
		{"BP", st.IsBattlePhase(), canBP, func() {
			dc.MenuCardKey.Set("")
			dc.Session.SendInt(6)
		}},
		{"M2", st.Phase == duel.PhaseMain2, canM2, func() {
			dc.MenuCardKey.Set("")
			dc.Session.SendInt(2)
		}},
		{"EP", st.Phase == duel.PhaseEnd, canEP, func() {
			dc.MenuCardKey.Set("")
			if st.ActivePrompt.Kind == duel.PromptBattleCmd {
				dc.Session.SendInt(3)
			} else {
				dc.Session.SendInt(7)
			}
		}},
	}
	renderPhaseChip := func(idx int) {
		p := phases[idx]
		bg := s.Transparent
		fg := theme.TextDim
		bc := s.Transparent
		if p.match {
			bg = s.RGBA(229, 188, 97, 0.30)
			fg = theme.MillenniumGoldBright
			bc = theme.MillenniumGold.Alpha(0.75)
		} else if p.can {
			bg = s.RGBA(78, 201, 155, 0.24)
			fg = theme.DuelEmerald
			bc = theme.DuelEmerald.Alpha(0.65)
		}
		el := ui.Box().Style(
			s.Padding(4, 7),
			s.Radius(5),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(bc),
		)
		if p.can && p.click != nil {
			el = el.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(s.RGBA(78, 201, 155, 0.38)))).OnClick(p.click)
		}
		el.Children(func() {
			ui.Text(p.lbl).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fg))
		})
	}

	if !alignRight {
		layout := dc.duelRenderLayout()
		grid := gridForLayout(layout, false, dc.App.SetField3D.Get())
		dc.renderLayoutPhases(st, layout, grid, sc, phases)
		return
	}

	// Right-aligned option (Settings -> Align phase buttons right): vertically centered on right edge.
	ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute),
		s.Right(0), s.Top(0), s.Bottom(0),
		s.Justify(s.Center),
		s.Padding(0, 16, 0, 0),
	).Children(func() {
		ui.Column().Style(s.Align(s.End), s.Gap(8)).Children(func() {
			// 1. Turn Badge + Phase Stepper Pill in one clean row
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(
					s.Background(s.RGBA(12, 16, 26, 0.88)),
					s.BorderWidth(1),
					s.BorderColor(turnBadgeCol.Alpha(0.75)),
					s.Radius(8),
					s.Padding(4, 10),
				).Children(func() {
					ui.Text(turnTxt).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(turnBadgeCol), s.LetterSpacing(0.5))
				})

				ui.Row().Style(
					s.Background(s.RGBA(12, 16, 26, 0.88)),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
					s.Radius(8),
					s.Padding(4, 6),
					s.Gap(4),
					s.Align(s.Center),
				).Children(func() {
					for i := range phases {
						renderPhaseChip(i)
					}
				})
			})

			// 1b. Detailed Battle Phase / Damage Step Sub-Phase Indicator
			if subShort, subFull := st.BattleSubPhaseLabel(); subShort != "" {
				isDmg := st.Phase == duel.PhaseDamage || st.Phase == duel.PhaseDamageCal
				subBorder := theme.MillenniumGold.Alpha(0.75)
				subBg := s.RGBA(26, 20, 14, 0.90)
				subTagCol := theme.MillenniumGoldBright
				if isDmg {
					subBorder = theme.DuelCrimson.Alpha(0.88)
					subBg = s.RGBA(44, 14, 20, 0.92)
					subTagCol = s.Hex("#FCA5A5")
				}
				ui.Row().Style(
					s.Background(subBg),
					s.BorderWidth(1),
					s.BorderColor(subBorder),
					s.Radius(8),
					s.Padding(4, 10),
					s.Gap(6),
					s.Align(s.Center),
				).Children(func() {
					ui.Text("⚔ "+subShort).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(subTagCol))
					ui.Text(subFull).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
				})
			}

			// 2. Legal Phase Transition Pills beside the Tactile Circular Turn/Phase Orb
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				if isPlayerCmd && (canBP || canM2 || canEP || canShuffle) {
					ui.Dynamic(func() {
						expanded := dc.PhaseBarOpen.Get()
						ui.Column().Style(s.Align(s.End), s.Gap(6)).Children(func() {
							if canBP {
								ui.Box().Style(
									s.Width(114),
									s.Padding(7, 12),
									s.Radius(16),
									s.Background(s.RGBA(186, 46, 54, 0.94)),
									s.BorderWidth(1),
									s.BorderColor(s.Hex("#F29298")),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(s.Hex("#C93A43"))),
									s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: s.RGBA(0, 0, 0, 0.55)}),
								).OnClick(func() {
									dc.PhaseBarOpen.Set(false)
									dc.MenuCardKey.Set("")
									dc.Session.SendInt(6)
								}).Children(func() {
									ui.Text("⚔ Battle").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
								})
							}
							if canM2 {
								ui.Box().Style(
									s.Width(114),
									s.Padding(7, 12),
									s.Radius(16),
									s.Background(s.RGBA(42, 92, 138, 0.94)),
									s.BorderWidth(1),
									s.BorderColor(theme.DuelCyan),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(s.Hex("#3576B0"))),
									s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: s.RGBA(0, 0, 0, 0.55)}),
								).OnClick(func() {
									dc.PhaseBarOpen.Set(false)
									dc.MenuCardKey.Set("")
									dc.Session.SendInt(2)
								}).Children(func() {
									ui.Text(dc.App.T("duel.main_2")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
								})
							}
							if canEP {
								ui.PrimaryButton(dc.App.T("duel.end_turn")).Style(s.Width(114), s.Padding(7, 12), s.Radius(16), s.FontSize(13), s.FontWeight(s.Bold)).OnClick(func() {
									dc.PhaseBarOpen.Set(false)
									dc.MenuCardKey.Set("")
									if st.ActivePrompt.Kind == duel.PromptBattleCmd {
										dc.Session.SendInt(3)
									} else {
										dc.Session.SendInt(7)
									}
								})
							}
							if canShuffle && expanded {
								ui.Button(dc.App.T("duel.shuffle")).Style(s.Width(114), s.Padding(5, 10), s.Radius(16), s.FontSize(12)).OnClick(func() {
									dc.PhaseBarOpen.Set(false)
									dc.MenuCardKey.Set("")
									dc.Session.SendInt(8)
								})
							}
						})
					})
				}

				orbEl := ui.Column().Style(
					s.Width(74),
					s.Height(74),
					s.Radius(37),
					s.Background(orbBg),
					s.BorderWidth(2),
					s.BorderColor(orbBorder),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Gap(2),
					s.Shadow(s.BoxShadow{Y: 5, Blur: 14, Color: s.RGBA(0, 0, 0, 0.72)}),
				)
				if isPlayerCmd && (canBP || canM2 || canEP || canShuffle) {
					orbEl = orbEl.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(orbHover), s.BorderColor(theme.MillenniumGoldBright))).OnClick(func() {
						dc.PhaseBarOpen.Set(!dc.PhaseBarOpen.Peek())
					})
				}
				orbEl.Children(func() {
					ui.Text(st.PhaseLabel()).Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text(turnCaption).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(orbBorder), s.LetterSpacing(0.4))
				})
			})
		})
	})
}

// renderQuickPileActions displays 1-click quick activation / Extra Deck summon pills right above the hand
// whenever cards in GY, Extra Deck, or Banished have legal effects or summons — huge QOL for combo decks!
func (dc *DuelController) renderQuickPileActions(st *duel.DuelState) {
	if st.ActivePrompt.Kind != duel.PromptIdleCmd && st.ActivePrompt.Kind != duel.PromptBattleCmd {
		return
	}
	var pileActs []duel.ActionOption
	for _, a := range st.ActivePrompt.Actions {
		if a.Con == 0 && (a.Loc == duel.LocGrave || a.Loc == duel.LocExtra || a.Loc == duel.LocRemoved || a.Loc == duel.LocDeck) {
			pileActs = append(pileActs, a)
		}
	}
	if len(pileActs) == 0 {
		return
	}
	db := dc.App.GetDB()
	maxShow := 6
	if len(pileActs) < maxShow {
		maxShow = len(pileActs)
	}
	ui.Row().Style(
		s.Wrap(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
	).Children(func() {
		for _, act := range pileActs[:maxShow] {
			a := act
			zTag := "GY"
			accent := theme.MillenniumGoldBright
			if a.Loc == duel.LocExtra {
				zTag = "EX"
				accent = theme.DuelCyan
			} else if a.Loc == duel.LocRemoved {
				zTag = "BAN"
				accent = theme.DuelViolet
			} else if a.Loc == duel.LocDeck {
				zTag = "DECK"
				accent = theme.DuelEmerald
			}
			cName := fmt.Sprintf("#%d", a.Code)
			if a.Code == 0 {
				cName = shortActionLabel(a.Label)
			}
			if db != nil {
				if c := db.Cards[a.Code]; c != nil && c.Name != "" {
					cName = c.Name
				}
			}
			if len([]rune(cName)) > 24 {
				cName = string([]rune(cName)[:23]) + "…"
			}
			verb := "⚡"
			if a.Category == 1 {
				verb = "★"
			}
			ui.Row().Style(
				s.Background(s.RGBA(18, 22, 34, 0.95)),
				s.BorderWidth(1.5),
				s.BorderColor(accent.Alpha(0.88)),
				s.Radius(9),
				s.Padding(6, 12),
				s.Gap(8),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(42, 36, 22, 0.96))),
			).OnHover(func(in bool) {
				if in && a.Code != 0 {
					dc.SelectedCard.Set(&duel.FieldCard{Code: a.Code, Con: a.Con, Loc: a.Loc, Seq: a.Seq})
				}
			}).OnClick(func() {
				dc.executeAction(st, a)
			}).Children(func() {
				if a.Code != 0 {
					ui.Image(dc.App.Art.Get(a.Code)).Fit(ui.Contain).Style(s.Width(26), s.Height(38), s.Radius(2), s.Shrink(0))
				}
				ui.Text(fmt.Sprintf("%s %s:", verb, zTag)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(accent))
				ui.Text(cName).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
			})
		}
		if len(pileActs) > maxShow {
			ui.Button(fmt.Sprintf("+%d more…", len(pileActs)-maxShow)).Style(s.Padding(6, 12), s.FontSize(13)).OnClick(func() {
				loc := pileActs[maxShow].Loc
				pz := duel.PileZoneGrave
				if loc == duel.LocExtra {
					pz = duel.PileZoneExtra
				} else if loc == duel.LocRemoved {
					pz = duel.PileZoneRemoved
				}
				dc.openLivePile(0, pz)
			})
		}
	})
}

func (dc *DuelController) renderActionRibbon(st *duel.DuelState, sc, arenaW float32) {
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
			s.MaxWidth(arenaW-24), s.Wrap(true), s.Justify(s.Center),
			s.MarginBottom(24*sc), // allow the selected card to lift without covering its actions
			s.Background(s.RGBA(14, 19, 32, 0.96)),
			s.BorderWidth(1.5),
			s.BorderColor(theme.MillenniumGoldBright),
			s.Radius(10),
			s.Padding(7, 14),
			s.Align(s.Center),
			s.Gap(10),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: s.RGBA(0, 0, 0, 0.7)}),
		).Children(func() {
			if actions[0].Code != 0 {
				ui.Image(dc.App.Art.Get(actions[0].Code)).Fit(ui.Cover).Style(s.Width(24), s.Height(34), s.Radius(3), s.Shrink(0))
			}
			cardName := ""
			if dc.App.GetDB() != nil {
				if c := dc.App.GetDB().Cards[actions[0].Code]; c != nil {
					cardName = c.Name
				}
			}
			if cardName != "" && arenaW >= 720 {
				ui.Text(cardName).Style(s.MaxWidth(220), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			}
			for _, act := range actions {
				a := act
				ui.PrimaryButton(a.Label).Style(s.Padding(6, 14), s.FontSize(12.5), s.FontWeight(s.Bold)).OnClick(func() {
					dc.executeAction(st, a)
				})
			}
			ui.Button(dc.App.T("common.cancel")).Style(s.Padding(6, 11), s.FontSize(12)).OnClick(func() {
				dc.MenuCardKey.Set("")
			})
		})
	})
}

// The table can be width-constrained on a tall screen. Size hands separately
// so both players still get readable cards in the space above and below it.
func duelHandHeights(w, h, sc float32, compact, field3D bool) (player, opponent float32) {
	if compact {
		return min32(w*0.255, h*0.165), min32(w*0.205, h*0.14)
	}
	farEdge := h/2 - 232*sc
	if !field3D {
		farEdge = h/2 - 268*sc
	}
	return min32(h*0.174, w*0.235), min32(h*0.122, max32(54, farEdge-70))
}

func (dc *DuelController) renderPlayerHand(st *duel.DuelState, compact bool, sc, arenaW, handRowH float32) {
	handCount := len(st.Hand[0])
	cardW := handRowH * (59.0 / 86.0)
	gap := float32(6)
	if compact {
		gap = theme.Sp1
	}
	// Only overlap when space runs out; keep the full card aspect ratio and
	// the actual element as the drop and animation anchor for each hand slot.
	stride := max32(12, min32(cardW+gap, (arenaW-cardW-28)/float32(maxInt(1, handCount-1))))
	ui.Box().Style(
		s.Direction(s.Stacked),
		s.Width(s.Fill),
		s.Height(handRowH),
		s.Shrink(0),
		s.Align(s.End),
		s.Justify(s.Center),
	).Children(func() {
		suppressFX := (dc.App != nil && dc.App.noAnimations()) || (dc.App != nil && dc.App.SetSuppressHeavyFX != nil && dc.App.SetSuppressHeavyFX.Get())
		fanHands := dc.App.SetFanHands != nil && dc.App.SetFanHands.Get()
		dragNow := dc.DraggingCard.Get()
		for i, hc := range st.Hand[0] {
			if hc == nil {
				continue
			}
			idx := i
			card := hc
			actions := st.ActionsForCard(0, duel.LocHand, idx)
			targetChoices := st.ChoicesForSlot(0, duel.LocHand, idx)
			key := fmt.Sprintf("0:%d:%d", duel.LocHand, idx)
			selected := dc.MenuCardKey.Get() == key
			isDraggingThis := dragNow != nil && dragNow.Con == 0 && dragNow.Loc == duel.LocHand && dragNow.Seq == idx

			border := theme.ColorBorder
			if selected || isDraggingThis || len(actions) > 0 || len(targetChoices) > 0 {
				border = theme.ColorAccent
			}

			arc, rot := handPose(fanHands, idx, handCount, compact)
			baseY, baseRot := arc*0.58*sc, rot*0.52
			baseScale := float32(1.0)
			baseShadow := s.BoxShadow{Y: 3, Blur: 7, Color: s.RGBA(0, 0, 0, 0.48)}
			if isDraggingThis && !suppressFX {
				baseY, baseRot = -16*sc, 0
				baseScale = 1.12
				baseShadow = s.BoxShadow{Y: 16, Blur: 24, Color: s.RGBA(0, 0, 0, 0.78)}
			} else if selected && !suppressFX {
				baseY, baseRot = -7*sc, 0
				baseScale = 1.04
				baseShadow = s.BoxShadow{Y: 9, Blur: 15, Color: s.RGBA(0, 0, 0, 0.66)}
			}

			handAttrs := []s.Attr{
				s.Width(cardW),
				s.Height(handRowH),
				s.Radius(4),
				s.Overflow(s.Clip),
				s.BorderWidth(1.5),
				s.BorderColor(border),
				s.Direction(s.Stacked),
				s.Cursor(s.CursorPointer),
				s.X((float32(idx) - float32(handCount-1)/2) * stride),
				s.Y(baseY),
				s.Rotate(baseRot),
				s.Scale(baseScale),
				s.Shadow(baseShadow),
			}
			if selected || isDraggingThis {
				handAttrs = append(handAttrs, s.ZIndex(1))
			}
			if suppressFX {
				handAttrs = append(handAttrs, s.Hover(s.ZIndex(2), s.BorderColor(theme.ColorAccent)))
			} else {
				handAttrs = append(handAttrs,
					s.Hover(
						s.ZIndex(2),
						s.BorderColor(theme.ColorAccentBright),
						s.Y(-15*sc),
						s.Rotate(0),
						s.Scale(1.10),
						s.Shadow(s.BoxShadow{Y: 11, Blur: 18, Color: s.RGBA(0, 0, 0, 0.72)}),
					),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 165 * time.Millisecond, Ease: easeSnappy}, Pose: true}),
				)
			}

			p0Visible := card.Code != 0 && (!st.IsReplay || st.IsCardVisibleToLocal(0, duel.LocHand, idx, card.Pos))
			handEl := ui.Box().Style(handAttrs...)
			if p0Visible {
				handEl.OnHover(func(in bool) {
					if in {
						dc.SelectedCard.Set(card)
						if dc.HoveredCard != nil {
							dc.HoveredCard.Set(card)
						}
					} else if dc.HoveredCard != nil && dc.HoveredCard.Peek() == card {
						dc.HoveredCard.Set(nil)
					}
				}).OnClick(func() {
					dc.PhaseBarOpen.Set(false)
					dc.SelectedCard.Set(card)
					if len(targetChoices) > 0 {
						if len(targetChoices) > 1 {
							dc.PromptPeekBoard.Set(false)
							return
						}
						dc.handleDirectFieldChoiceClick(st, targetChoices[0])
						return
					}
					if len(actions) > 0 {
						if dc.MenuCardKey.Get() == key {
							if len(actions) == 1 {
								dc.executeAction(st, actions[0])
								return
							}
							dc.MenuCardKey.Set("")
						} else {
							dc.MenuCardKey.Set(key)
						}
					} else {
						dc.MenuCardKey.Set("")
					}
				})
			}
			if len(actions) > 0 {
				payload := &duelCardDrag{Con: 0, Loc: duel.LocHand, Seq: idx, Code: card.Code, Actions: actions}
				handEl.Drag(payload).OnDragging(func(dragging bool) {
					if dragging {
						dc.SelectedCard.Set(card)
						dc.DraggingCard.Set(payload)
					} else {
						dc.DraggingCard.Set(nil)
						dc.DragHoverZone.Set(dragHoverState{})
					}
				})
			}
			handEl.Children(func() {
				dc.renderHandArt(card, p0Visible, st.HandShuffledAt[0], idx, handCount)
				if len(actions) > 0 {
					primaryAct := actions[0]
					for _, a := range actions {
						if a.Category == 5 || a.Category == 0 || a.Category == 1 {
							primaryAct = a
							break
						}
					}
					actLbl := shortActionLabel(primaryAct.Label)
					accent := theme.ColorAccentBright
					switch primaryAct.Category {
					case 1:
						accent = s.Hex("#D5BBFF")
					case 3, 4:
						accent = theme.DuelCyan
					case 5:
						accent = theme.DuelEmerald
					}
					if cardW < 73 && len(actLbl) > 4 {
						switch primaryAct.Label {
						case "Normal Summon", "Special Summon":
							actLbl = "PLAY"
						case "Activate Effect":
							actLbl = "ACT"
						}
					}
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Bottom(4),
						s.Left(4),
						s.Right(4),
						s.Background(s.RGBA(6, 11, 22, 0.96)),
						s.BorderWidth(1),
						s.BorderColor(accent.Alpha(0.66)),
						s.Radius(5),
						s.Padding(3, 2),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(actLbl).Style(
							s.FontSize(clampFloat(cardW/7, 8, 11)),
							s.FontWeight(s.Bold),
							s.LetterSpacing(0.4),
							s.TextColor(accent),
							s.SingleLine(true),
						)
					})
				}
			})
			dc.rememberZoneElement(0, duel.LocHand, idx, handEl)
		}
	})
}

func handPose(fan bool, index, count int, compact bool) (float32, float32) {
	if !fan {
		return 0, 0
	}
	return handFanPose(index, count, compact)
}

// handFanPose computes a subtle curved arc drop (Y) and fan angle (degrees)
// for a card at index inside a hand of count cards.
func handFanPose(index, count int, compact bool) (arcY float32, rotDeg float32) {
	if count <= 1 {
		return 0, 0
	}
	if index < 0 {
		index = 0
	}
	if index >= count {
		index = count - 1
	}
	mid := float32(count-1) * 0.5
	norm := (float32(index) - mid) / mid // [-1, +1]
	maxDrop := float32(9.0)
	maxAngle := clampFloat(float32(count)*1.4, 3.0, 9.0)
	if compact {
		maxDrop = 5.0
		maxAngle *= 0.65
	}
	arcY = norm * norm * maxDrop
	rotDeg = norm * maxAngle
	return arcY, rotDeg
}

// renderOpponentHandOverlay anchors the opponent's hand strip directly to the top rim
// of the duel table so it hugs Opponent Backrow (Classic layout) at every viewport size.
func (dc *DuelController) renderOpponentHandOverlay(st *duel.DuelState, compact bool, sc float32, field3D bool, oppCardH float32) {
	showN := min(8, len(st.Hand[1]))
	if showN == 0 {
		return
	}
	oppCardW := oppCardH * (59.0 / 86.0)
	fanHands := dc.App.SetFanHands != nil && dc.App.SetFanHands.Get()
	oppAnchorY := 23*sc - oppCardH
	layout := dc.duelRenderLayout()
	rowWidth := gridForLayout(layout, compact, field3D).width * sc
	if !compact && (layout == data.LayoutOmega || layout == data.LayoutMinimalist) {
		// Leave both corner life bars clear when overlapping a large hand.
		available := ui.Current().Size().Get().Width - dc.duelRailWidth() - 2*(178*dc.duelScale()+18)
		rowWidth = min32(rowWidth, available)
	}
	if !field3D {
		oppAnchorY = -(oppCardH + 2*sc)
	} else if (layout == data.LayoutArena || layout == data.LayoutMinimalist) && !compact {
		// Separate the opponent's hand from the far row of the shallower Arena.
		oppAnchorY -= 12 * sc
	} else if layout == data.LayoutClassic && !compact {
		oppAnchorY += 16 * sc
	}
	stride := min32(oppCardW+theme.Sp1, (rowWidth-oppCardW-60)/float32(max(1, showN-1)))
	ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Right(0),
		s.Align(s.Center),
		s.Y(oppAnchorY),
	).Children(func() {
		ui.Box().Style(s.Direction(s.Stacked), s.Align(s.Center), s.Justify(s.Center), s.Width(s.Fill), s.Height(oppCardH+2), s.Shrink(0)).PassThrough(true).Children(func() {
			for i := 0; i < showN; i++ {
				idx := i
				card := st.Hand[1][idx]
				visible := card != nil && card.Code != 0 && (!st.IsReplay || st.IsCardVisibleToLocal(1, duel.LocHand, idx, card.Pos))
				actions := st.ActionsForCard(1, duel.LocHand, idx)
				key := fmt.Sprintf("1:%d:%d", duel.LocHand, idx)
				selected := dc.MenuCardKey.Get() == key
				borderCol := s.RGBA(212, 175, 95, 0.55)
				bw := float32(1)
				if selected {
					borderCol = theme.DuelCyan
					bw = 2
				} else if len(actions) > 0 {
					borderCol = theme.MillenniumGoldBright
					bw = 1.8
				} else if visible {
					borderCol = s.RGBA(96, 200, 240, 0.72)
				}
				arc, rot := handPose(fanHands, idx, showN, compact)
				attrs := []s.Attr{
					s.Width(oppCardW), s.Height(oppCardH), s.Radius(3), s.Overflow(s.Clip),
					s.X((float32(idx) - float32(showN-1)/2) * stride),
					s.Y(-arc * 0.48 * sc), s.Rotate(-rot * 0.52),
					s.BorderWidth(bw), s.BorderColor(borderCol),
					s.Shadow(s.BoxShadow{Y: 3, Blur: 6, Color: s.RGBA(0, 0, 0, 0.6)}),
				}
				if visible || len(actions) > 0 {
					attrs = append(attrs, s.Cursor(s.CursorPointer), s.Hover(s.ZIndex(1), s.BorderColor(theme.MillenniumGoldBright)))
				}
				handEl := ui.Box().Style(attrs...)
				if visible {
					handEl.OnHover(func(in bool) {
						if in {
							dc.SelectedCard.Set(card)
						}
					}).OnClick(func() {
						dc.PhaseBarOpen.Set(false)
						dc.SelectedCard.Set(card)
						if len(actions) > 0 {
							if dc.MenuCardKey.Get() == key {
								if len(actions) == 1 {
									dc.executeAction(st, actions[0])
									return
								}
								dc.MenuCardKey.Set("")
							} else {
								dc.MenuCardKey.Set(key)
							}
						} else {
							dc.MenuCardKey.Set("")
						}
					})
				}
				handEl.Children(func() {
					dc.renderHandArt(card, visible, st.HandShuffledAt[1], idx, showN)
				})
				seqEnd := i + 1
				if i == showN-1 {
					seqEnd = len(st.Hand[1])
				}
				for seq := i; seq < seqEnd; seq++ {
					dc.rememberZoneElement(1, duel.LocHand, seq, handEl)
				}
			}
			ui.Box().IgnoreInput(true).Style(
				s.X((float32(showN-1)*stride+oppCardW)/2+18),
				s.Padding(2, 6), s.Radius(4),
				s.Background(s.RGBA(14, 18, 28, 0.85)),
				s.BorderWidth(1), s.BorderColor(s.RGBA(212, 175, 95, 0.45)),
			).Children(func() {
				ui.Text(fmt.Sprintf("%d", len(st.Hand[1]))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			})
		})
	})
}

type fieldImage struct {
	bm   *ui.Bitmap
	card bool
}

func (dc *DuelController) fieldImage(code uint32) fieldImage {
	if bm := dc.App.Art.FieldArt(code); bm != nil {
		return fieldImage{bm: bm}
	}
	// Use the same cached card the zone displays. Its async arrival bumps
	// Art.Version; never stretch a loading placeholder or card back over the mat.
	bm := dc.App.Art.Get(code)
	if bm == dc.App.Art.CardBack() {
		return fieldImage{}
	}
	return fieldImage{bm: bm, card: true}
}

func (img fieldImage) draw(p *ui.Painter, r ui.Rect) {
	if img.bm == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	w, h := img.bm.Size()
	src := ui.Rect{W: float32(w), H: float32(h)}
	if img.card {
		// The illustration occupies the middle square of a standard spell card.
		src = ui.Rect{X: src.W * 0.115, Y: src.H * 0.18, W: src.W * 0.77, H: src.H * 0.525}
	}
	// Crop to cover each half separately so a portrait image cannot bleed
	// over the other player's side, including on the projected table.
	fit := min32(src.W/r.W, src.H/r.H)
	src.X += (src.W - r.W*fit) / 2
	src.Y += (src.H - r.H*fit) / 2
	src.W, src.H = r.W*fit, r.H*fit
	p.ImageRegion(img.bm, src, r)
	p.Fill(r, s.RGBA(5, 10, 23, 0.19), 0)
}

type fieldSpellBackdropArt struct {
	full, opponent, local fieldImage
}

func (art fieldSpellBackdropArt) draw(p *ui.Painter, r ui.Rect) {
	if art.full.bm != nil {
		art.full.draw(p, r)
		return
	}
	middle := r.Y + r.H*0.5
	art.opponent.draw(p, ui.Rect{X: r.X, Y: r.Y, W: r.W, H: middle - r.Y})
	art.local.draw(p, ui.Rect{X: r.X, Y: middle, W: r.W, H: r.Y + r.H - middle})
}

func fieldSpellBackdropCodes(st *duel.DuelState) (local, opponent uint32) {
	if st == nil {
		return 0, 0
	}
	for con, card := range []*duel.FieldCard{st.SZone[0][5], st.SZone[1][5]} {
		if card == nil || !card.IsFaceUp() || card.Code == 0 {
			continue
		}
		if con == 0 {
			local = card.Code
		} else {
			opponent = card.Code
		}
	}
	return local, opponent
}

func shouldRenderFieldSpellBackdrop(field3D, enabled, customPlaymat bool) bool {
	return field3D && enabled && !customPlaymat
}

func (dc *DuelController) fieldSpellBackdrop(st *duel.DuelState) fieldSpellBackdropArt {
	if st == nil || dc.App == nil || dc.App.Art == nil {
		return fieldSpellBackdropArt{}
	}
	localCode, opponentCode := fieldSpellBackdropCodes(st)
	if localCode == 0 && opponentCode == 0 {
		return fieldSpellBackdropArt{}
	}

	if localCode == 0 || opponentCode == 0 || localCode == opponentCode {
		code := localCode
		if code == 0 {
			code = opponentCode
		}
		return fieldSpellBackdropArt{full: dc.fieldImage(code)}
	}
	return fieldSpellBackdropArt{
		opponent: dc.fieldImage(opponentCode),
		local:    dc.fieldImage(localCode),
	}
}

func (dc *DuelController) renderDuelSideRail(st *duel.DuelState, fullWidth bool) {
	sc := dc.duelScale()
	if fullWidth {
		sc = 1.0
	}
	railW := s.Width(dc.duelRailWidth())
	borderEdge := s.BorderWidth(0, 1, 0, 0)
	railRadius := s.Radius(0)
	if fullWidth {
		railW = s.Width(s.Fill)
		borderEdge = s.BorderWidth(0)
	}
	rail := ui.Column().Style(
		railW,
		s.MinHeight(0),
		s.Background(theme.NeosFieldGlass),
		borderEdge, railRadius, s.Overflow(s.Clip),
		s.BorderColor(theme.NeosRim),
		s.Padding(theme.Sp3),
		s.Gap(theme.Sp2),
	)
	if fullWidth {
		rail = rail.Style(s.Grow(1))
	} else {
		rail = rail.Style(s.Shrink(0), s.Height(s.Fill))
	}
	rail.Children(func() {
		// Keep the compact tabs above the preview, so changing tabs or
		// selecting a card never moves the controls under the pointer.
		preview := func() {
			if fullWidth && dc.RailTab.Get() != "log" {
				return
			}
			_ = dc.App.Art.Version.Get()
			fc := dc.SelectedCard.Get()
			var card *data.Card
			if fc != nil && fc.Code != 0 && dc.App.GetDB() != nil {
				card = dc.App.GetDB().Cards[fc.Code]
			}
			dc.renderDuelCardHero(card, sc)
		}
		if !fullWidth {
			ui.Dynamic(preview)
		}

		// 2. Classic Tab Bar: Card | Log | LP | Deck (Chat is pinned & always visible below on desktop)
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(4),
			s.Shrink(0),
			s.Background(theme.ColorCanvas.Alpha(0.78)),
			s.BorderWidth(1),
			s.BorderColor(theme.NeosRim.Alpha(0.68)),
			s.Radius(8),
			s.Padding(3),
		).Children(func() {
			tabs := []struct {
				id, label string
			}{
				{"info", "Card"},
				{"log", dc.App.T("duel.battle_log")},
				{"lp", "LP"},
				{"tracker", "Deck"},
			}
			if fullWidth {
				tabs[1].label = dc.App.T("duel.log")
				tabs = append(tabs, struct{ id, label string }{"chat", dc.App.T("duel.chat")})
			}
			for _, tab := range tabs {
				tb := tab
				ui.Dynamic(func() {
					cur := dc.RailTab.Get()
					if !fullWidth && cur == "chat" {
						cur = "info"
					}
					active := cur == tb.id
					grow := float32(1)
					if tb.id == "log" && !fullWidth {
						grow = 2.1
					}
					bg := s.Transparent
					fg := theme.TextSecondary
					bc := s.Transparent
					if active {
						bg = theme.ColorAccent.Alpha(0.16)
						fg = theme.MillenniumGoldBright
						bc = theme.AccentBorder.Alpha(0.65)
					}
					ui.Row().Style(
						s.Grow(grow), s.MinWidth(0),
						s.Padding(7, 2), s.Gap(4),
						s.Radius(5),
						s.Background(bg),
						s.BorderWidth(1), s.BorderColor(bc),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						dc.RailTab.Set(tb.id)
					}).Children(func() {
						if tb.id == "log" {
							ui.Icon(theme.IconHistory).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.Shrink(0))
						}
						ui.Text(tb.label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
					})
				})
			}
		})

		if fullWidth {
			ui.Dynamic(preview)
		}

		// 3. Active Tab Content (Card Info / Clean Play Log / LP Graph / Deck Tracker)
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				tab := dc.RailTab.Get()
				if tab != "log" {
					_ = dc.App.Art.Version.Get()
				}
				if !fullWidth && tab == "chat" {
					tab = "info"
				}
				switch tab {
				case "info":
					fc := dc.SelectedCard.Get()
					var card *data.Card
					if fc != nil && fc.Code != 0 && dc.App.GetDB() != nil {
						card = dc.App.GetDB().Cards[fc.Code]
					}
					if fullWidth && card != nil {
						dc.renderDuelCardInspector(card, fc)
					} else {
						dc.renderDuelCardInfoTab(card, fc)
					}
				case "tracker":
					dc.renderDeckTrackerTab(st)
				case "chat":
					dc.renderDuelChatBox(st, false)
				case "lp":
					dc.renderDuelLPGraph(st)
				default:
					dc.renderStructuredPlayLog(st)
				}
			})
		})

		// 4. Live Chat Dock at bottom of left sidebar — shown in Online matches (or when messages exist),
		// reclaiming 190px of prime vertical space for Card Info & Play Log during Solo / Hand Test / Puzzle / Replay!
		if !fullWidth && !dc.Session.Lobby.InLobby && ((dc.Session.Mode == "online") || len(st.Chat) > 0) {
			dc.renderDuelChatBox(st, true)
		}
		if !fullWidth {
			dc.renderDuelSidebarControls(st)
		}
	})
}

func (dc *DuelController) renderDuelChatBox(st *duel.DuelState, pinned bool) {
	boxAttrs := []s.Attr{
		s.Width(s.Fill),
		s.Gap(6),
		s.MinHeight(0),
	}
	if pinned {
		boxAttrs = append(boxAttrs,
			s.Height(190),
			s.Shrink(0),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(6),
			s.Padding(theme.Sp2),
		)
	} else {
		boxAttrs = append(boxAttrs, s.Grow(1))
	}
	ui.Column().Style(boxAttrs...).Children(func() {
		dc.renderChat(st, dc.App.T("duel.chat"))
	})
}

func (dc *DuelController) renderPromptOverlay(st *duel.DuelState) {
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptNone, duel.PromptIdleCmd, duel.PromptBattleCmd, duel.PromptSelectPlace:
		return
	}

	isCardTargeting := pr.Kind == duel.PromptSelectCard ||
		pr.Kind == duel.PromptSelectTribute ||
		pr.Kind == duel.PromptSelectUnselect ||
		pr.Kind == duel.PromptSelectSum ||
		pr.Kind == duel.PromptSelectChain ||
		pr.Kind == duel.PromptSelectEffectYN

	// Isolated ui.Dynamic for Peek Mode so toggling Peek never rebuilds the entire 3D field.
	ui.Dynamic(func() {
		peeking := isCardTargeting && dc.PromptPeekBoard.Get()
		sz := ui.Current().Size().Get()
		// Keep choices over the field so the left inspector remains readable.
		leftPad := float32(16)
		if !compactDuel() && pr.Kind != duel.PromptGameOver {
			leftPad += dc.duelRailWidth()
		}

		// Keep the hand and target zones accessible while inspecting the board.
		if peeking {
			ui.Box().PassThrough(true).Style(
				s.Position(s.Absolute),
				s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Center),
				s.Justify(s.Start),
				s.Padding(12, 16, 0, leftPad),
			).Children(func() {
				ui.Row().Style(
					s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.Center),
					s.Background(s.RGBA(10, 14, 24, 0.96)),
					s.BorderWidth(1.5),
					ui.BorderGradient(&theme.MetallicGoldBorder),
					s.Radius(4),
					s.Padding(8, 16),
					s.Gap(12),
					s.Align(s.Center),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.82)}),
				).DrawOver(func(p *ui.Painter, r ui.Rect) {
					theme.PaintCornerBrackets(p, r, 8, 1.4, theme.ColorAccentBright)
				}).Children(func() {
					ui.Text(pr.Title).Style(s.MaxLines(2), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					ui.PrimaryButton(dc.App.T("duel.show_choices")).Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
						dc.PromptPeekBoard.Set(false)
					})
					if pr.Cancelable {
						ui.Button(dc.App.T("common.cancel")).Style(s.Padding(5, 10), s.FontSize(12)).OnClick(func() {
							dc.PromptPeekBoard.Set(false)
							dc.handleRightClickCancel(st)
						})
					}
				})
			})
			return
		}

		// Keep card/target selection prompts docked lower with a light backdrop so the 3D field
		// and live targeting arrows stay clearly visible above the modal!
		scrimAlpha := float32(0.70)
		justifyMode := s.Center
		padBot := float32(0)
		rightPad := float32(16)
		modalW := float32(600)
		modalMaxH := float32(540)
		if pr.Kind == duel.PromptGameOver {
			modalW = 760
			modalMaxH = 640
		} else if isCardTargeting {
			scrimAlpha = 0.22
			justifyMode = s.End
			padBot = 16
			modalW = 700
			if !compactDuel() && dc.duelRenderLayout() == data.LayoutArena {
				// Leave the near-side LP display visible during card decisions.
				rightPad += dc.arenaLPWidth() + 8
			}
		}

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
			s.Background(s.RGBA(8, 11, 18, scrimAlpha)),
			s.Align(s.Center),
			s.Justify(justifyMode),
			s.Padding(12, rightPad, padBot, leftPad),
		).OnPointer(func(e ui.PointerEvent) {
			if e.Kind == ui.PointerPress && e.Button == 1 {
				dc.handleRightClickCancel(st)
			}
		}).Children(func() {
			ui.Column().Style(
				s.Width(modalW),
				s.MaxWidth(s.Fill),
				s.MaxHeight(min32(modalMaxH, sz.Height-padBot-24)),
				s.Overflow(s.Clip),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1.5),
				ui.BorderGradient(&theme.MetallicGoldBorder),
				s.Radius(4),
				s.Padding(14, min32(18, sz.Width*0.032)),
				s.Gap(10),
				s.Align(s.Center),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.85)}),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintSimPanel(p, r, theme.ColorAccent)
			}).DrawOver(func(p *ui.Painter, r ui.Rect) {
				theme.PaintCornerBrackets(p, r, 10, 1.6, theme.ColorAccentBright)
			}).OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerPress && e.Button == 1 {
					dc.handleRightClickCancel(st)
				}
			}).Children(func() {
				// Prompt Header + Peek Field toggle (omitted for PromptGameOver, which renders its own hero header)
				if pr.Kind != duel.PromptGameOver {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Shrink(0)).Children(func() {
						duelDialogHeading(theme.IconCards, pr.Title, theme.ColorAccentBright)
						if isCardTargeting {
							ui.Button(dc.App.T("duel.peek_field")).Style(s.Padding(6, 10), s.FontSize(12), s.Shrink(0)).OnClick(func() {
								dc.PromptPeekBoard.Set(true)
							})
						}
					})
				}

				// Live "Activating [Card] → Targeting [Target · Exact Zone]" status bar (only for multi-choice target prompts)
				if isCardTargeting && pr.Kind != duel.PromptSelectChain && pr.Kind != duel.PromptSelectYesNo && pr.Kind != duel.PromptSelectEffectYN {
					dc.renderPromptTargetBanner(st)
				}

				switch pr.Kind {
				case duel.PromptSelectYesNo, duel.PromptSelectEffectYN:
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.Center), s.Gap(14)).Children(func() {
						if pr.EffectCode != 0 {
							ui.Box().Style(s.Cursor(s.CursorPointer), s.Shrink(0)).OnClick(func() {
								dc.SelectedCard.Set(&duel.FieldCard{Code: pr.EffectCode})
								dc.App.OpenCardArtLightbox(pr.EffectCode)
							}).Children(func() {
								w := min32(130, sz.Width*0.22)
								ui.Image(dc.App.Art.Get(pr.EffectCode)).Fit(ui.Contain).Style(s.Width(w), s.Height(w*86/59), s.Radius(6))
							})
							if db := dc.App.GetDB(); db != nil {
								if c := db.Cards[pr.EffectCode]; c != nil {
									lang := dc.App.SetLanguage.Get()
									descText := strings.TrimSpace(c.DisplayDesc(lang))
									ui.ScrollView().Style(
										s.Grow(1), s.MinWidth(0), s.MaxHeight(190),
										s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
										s.Radius(6), s.Padding(10, 12),
									).Children(func() {
										ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
											cName := c.DisplayName(lang)
											ui.Text(cName).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
											if descText != "" {
												ui.Text(descText).Style(s.FontSize(13), s.LineHeight(1.35), s.TextColor(theme.TextPrimary))
											}
										})
									})
								}
							}
						}
					})
					ui.Row().Style(s.Gap(10), s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.Center), s.Shrink(0)).Children(func() {
						acceptKey := dc.App.keybindLabel(data.ActionDuelPromptAccept)
						declineKey := dc.App.keybindLabel(data.ActionDuelPromptDecline)
						ui.PrimaryButton(formatButtonWithKeycap(dc.App.T("duel.yes_activate"), acceptKey)).Style(s.Padding(9, 22), s.FontSize(13)).OnClick(func() {
							if pr.EffectCode != 0 {
								dc.ActivatingCode = pr.EffectCode
							}
							dc.HoverTargetChoice.Set(hoverTargetState{})
							dc.Session.SendInt(1)
						})
						ui.Button(formatButtonWithKeycap(dc.App.T("duel.no_decline"), declineKey)).Style(s.Padding(9, 22), s.FontSize(13)).OnClick(func() {
							dc.HoverTargetChoice.Set(hoverTargetState{})
							dc.Session.SendInt(0)
						})
					})

				case duel.PromptSelectPosition:
					dc.renderPositionChoices(pr)

				case duel.PromptSelectOption:
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for i, opt := range pr.Options {
							idx := i
							lbl := fmt.Sprintf("Option %d (Effect #%d)", idx+1, opt)
							if i < len(pr.OptionLabels) && pr.OptionLabels[i] != "" {
								lbl = pr.OptionLabels[i]
							}
							if idx < 9 {
								lbl = fmt.Sprintf("[%d] %s", idx+1, lbl)
							}
							ui.PrimaryButton(lbl).Style(s.Width(s.Fill), s.Padding(8, 14), s.FontSize(13)).OnClick(func() {
								dc.Session.SendInt(int32(idx))
							})
						}
					})

				case duel.PromptSelectChain:
					acceptKey := dc.App.keybindLabel(data.ActionDuelPromptAccept)
					declineKey := dc.App.keybindLabel(data.ActionDuelPromptDecline)
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(310)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
							for idx, ch := range pr.Cards {
								c := ch
								keyHint := ""
								if idx == 0 && len(pr.Cards) == 1 && acceptKey != "" {
									keyHint = acceptKey
								} else if idx < 9 {
									keyHint = fmt.Sprintf("%d", idx+1)
								}
								lbl := "⚡ " + dc.App.T("duel.activate")
								if c.ClientMode == 1 {
									lbl = "Resolve"
								} else if c.ClientMode == 2 {
									lbl = "Reset"
								}
								if c.DescText != "" {
									lbl = c.DescText
								}
								zoneTag := formatChoiceBadge(c)
								cardName := dc.choiceCardName(st, c)
								ui.Column().Style(
									s.Width(134), s.Background(theme.BgElevated), s.BorderWidth(1.5), s.BorderColor(theme.MillenniumGold),
									s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer),
									s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
								).OnHover(func(in bool) {
									if in {
										dc.HoverTargetChoice.Set(hoverTargetState{Active: true, Choice: c})
										dc.selectChoiceIfVisible(st, c)
									} else if cur := dc.HoverTargetChoice.Peek(); cur.Active && cur.Choice.Index == c.Index {
										dc.HoverTargetChoice.Set(hoverTargetState{})
									}
								}).OnClick(func() {
									dc.HoverTargetChoice.Set(hoverTargetState{})
									dc.ActivatingCode = c.Code
									dc.ActivatingSource = &duel.ZoneRef{Con: c.Con, Loc: c.Loc &^ duel.LocOverlay, Seq: c.Seq}
									dc.selectChoiceIfVisible(st, c)
									dc.Session.SendInt(int32(c.Index))
								}).Children(func() {
									ui.Box().Style(s.Direction(s.Stacked)).Children(func() {
										ui.Image(dc.App.Art.Get(c.Code)).Fit(ui.Contain).Style(s.Width(84), s.Height(122), s.Radius(4))
										if keyHint != "" {
											ui.Box().Style(s.Position(s.Absolute), s.Top(3), s.Left(3)).Children(func() {
												renderKeycapBadge(keyHint, theme.MillenniumGoldBright)
											})
										}
									})
									ui.Text(cardName).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
									if zoneTag != "" {
										ui.Text(zoneTag).Style(s.FontSize(9.5), s.TextColor(theme.DuelCyan), s.SingleLine(true))
									}
									ui.Text(lbl).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
								})
							}
						})
					})
					if pr.Cancelable {
						ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Justify(s.Center), s.Gap(10)).Children(func() {
							ui.Button(formatButtonWithKeycap(dc.App.T("duel.decline_chain"), declineKey)).Style(s.Padding(6, 16), s.FontSize(12.5)).OnClick(func() {
								dc.HoverTargetChoice.Set(hoverTargetState{})
								dc.Session.SendInt(-1)
							})
							ui.Text(dc.App.Tf("duel.chain_key_hint", acceptKey, declineKey)).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
						})
					}

				case duel.PromptSelectCard, duel.PromptSelectTribute:
					acceptKey := dc.App.keybindLabel(data.ActionDuelPromptAccept)
					declineKey := dc.App.keybindLabel(data.ActionDuelPromptDecline)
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
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(300)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
							for tileIdx, ch := range stablePromptChoices(pr.Cards) {
								c := ch
								keyHint := ""
								if tileIdx < 9 {
									keyHint = fmt.Sprintf("%d", tileIdx+1)
								}
								picked := st.SelectedIdxs[c.Index]
								bCol := theme.BorderDefault
								if picked {
									bCol = theme.DuelEmerald
								}
								zoneTag := formatChoiceBadge(c)
								cardName := dc.choiceCardName(st, c)
								ui.Column().Style(
									s.Width(112), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
									s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
									s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
								).OnHover(func(in bool) {
									if in {
										dc.HoverTargetChoice.Set(hoverTargetState{Active: true, Choice: c})
										dc.selectChoiceIfVisible(st, c)
									} else if cur := dc.HoverTargetChoice.Peek(); cur.Active && cur.Choice.Index == c.Index {
										dc.HoverTargetChoice.Set(hoverTargetState{})
									}
								}).OnClick(func() {
									dc.selectChoiceIfVisible(st, c)
									if st.SelectedIdxs[c.Index] {
										delete(st.SelectedIdxs, c.Index)
									} else if len(st.SelectedIdxs) < pr.Max && (!isTribute || pickedTotal < pr.Max) {
										st.SelectedIdxs[c.Index] = true
									}
									if !isTribute && pr.Min == 1 && pr.Max == 1 && len(st.SelectedIdxs) == 1 {
										dc.HoverTargetChoice.Set(hoverTargetState{})
										dc.Session.SendCardSelection([]int{c.Index}, false)
										return
									}
									dc.bump()
								}).Children(func() {
									bm := dc.App.Art.CardBackForPlayer(c.Con)
									if c.Code != 0 && st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos) {
										bm = dc.App.Art.Get(c.Code)
									}
									ui.Box().Style(s.Direction(s.Stacked)).Children(func() {
										ui.Image(bm).Fit(ui.Contain).Style(s.Width(82), s.Height(118), s.Radius(4))
										if keyHint != "" {
											ui.Box().Style(s.Position(s.Absolute), s.Top(3), s.Left(3)).Children(func() {
												renderKeycapBadge(keyHint, theme.MillenniumGoldBright)
											})
										}
									})
									ui.Text(cardName).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
									if zoneTag != "" {
										tagCol := theme.DuelCyan
										if c.Con == 1 {
											tagCol = theme.DuelCrimson
										}
										ui.Text(zoneTag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(tagCol), s.SingleLine(true))
									}
									if isTribute && c.Value > 1 {
										ui.Text(fmt.Sprintf("Counts as %d", c.Value)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
									}
								})
							}
						})
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						if pickedTotal < pr.Min {
							ui.Box().Style(s.Padding(4, 10), s.Radius(6), s.Background(s.RGBA(56, 189, 248, 0.14)), s.BorderWidth(1), s.BorderColor(theme.DuelCyan)).Children(func() {
								ui.Text(fmt.Sprintf("Pick %d more (%d/%d)", pr.Min-pickedTotal, pickedTotal, pr.Min)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelCyan))
							})
						}
						if pickedTotal >= pr.Min && (len(st.SelectedIdxs) <= pr.Max || pr.Max <= 0) {
							ui.PrimaryButton(formatButtonWithKeycap(dc.App.Tf("duel.confirm_count", pickedTotal, pr.Max), acceptKey)).Style(s.Padding(7, 18), s.FontSize(13)).OnClick(func() {
								var idxs []int
								for k := range st.SelectedIdxs {
									idxs = append(idxs, k)
								}
								sort.Ints(idxs)
								dc.HoverTargetChoice.Set(hoverTargetState{})
								dc.Session.SendCardSelection(idxs, false)
							})
						}
						if pr.Cancelable {
							ui.Button(formatButtonWithKeycap(dc.App.T("common.cancel"), declineKey)).Style(s.Padding(7, 16), s.FontSize(12.5)).OnClick(func() {
								dc.HoverTargetChoice.Set(hoverTargetState{})
								dc.Session.SendCardSelection(nil, true)
							})
						}
					})

				case duel.PromptSelectUnselect:
					acceptKey := dc.App.keybindLabel(data.ActionDuelPromptAccept)
					declineKey := dc.App.keybindLabel(data.ActionDuelPromptDecline)
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(300)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Gap(10), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
							for tileIdx, ch := range pr.Cards {
								c := ch
								keyHint := ""
								if tileIdx < 9 {
									keyHint = fmt.Sprintf("%d", tileIdx+1)
								}
								bCol := theme.BorderDefault
								lbl := dc.App.T("duel.select")
								if c.Selected {
									bCol = theme.DuelEmerald
									lbl = dc.App.T("duel.selected")
								}
								zoneTag := formatChoiceBadge(c)
								cardName := dc.choiceCardName(st, c)
								ui.Column().Style(
									s.Width(112), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
									s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
									s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
								).OnHover(func(in bool) {
									if in {
										dc.HoverTargetChoice.Set(hoverTargetState{Active: true, Choice: c})
										dc.selectChoiceIfVisible(st, c)
									} else if cur := dc.HoverTargetChoice.Peek(); cur.Active && cur.Choice.Index == c.Index {
										dc.HoverTargetChoice.Set(hoverTargetState{})
									}
								}).OnClick(func() {
									dc.selectChoiceIfVisible(st, c)
									dc.HoverTargetChoice.Set(hoverTargetState{})
									dc.Session.SendUnselectCard(c.Index, false)
								}).Children(func() {
									bm := dc.App.Art.CardBackForPlayer(c.Con)
									if c.Code != 0 && st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos) {
										bm = dc.App.Art.Get(c.Code)
									}
									ui.Box().Style(s.Direction(s.Stacked)).Children(func() {
										ui.Image(bm).Fit(ui.Contain).Style(s.Width(82), s.Height(118), s.Radius(4))
										if keyHint != "" {
											ui.Box().Style(s.Position(s.Absolute), s.Top(3), s.Left(3)).Children(func() {
												renderKeycapBadge(keyHint, theme.MillenniumGoldBright)
											})
										}
									})
									ui.Text(cardName).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
									if zoneTag != "" {
										tagCol := theme.DuelCyan
										if c.Con == 1 {
											tagCol = theme.DuelCrimson
										}
										ui.Text(zoneTag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(tagCol), s.SingleLine(true))
									}
									ui.Text(lbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(bCol))
								})
							}
						})
					})
					if pr.Finishable {
						ui.PrimaryButton(formatButtonWithKeycap(dc.App.T("duel.finish_selection"), acceptKey)).Style(s.Padding(7, 18), s.FontSize(13)).OnClick(func() {
							dc.HoverTargetChoice.Set(hoverTargetState{})
							dc.Session.SendUnselectCard(0, true)
						})
					} else if pr.Cancelable {
						ui.Button(formatButtonWithKeycap(dc.App.T("common.cancel"), declineKey)).Style(s.Padding(7, 16), s.FontSize(12.5)).OnClick(func() {
							dc.HoverTargetChoice.Set(hoverTargetState{})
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
									s.Width(112), s.Background(theme.BgElevated), s.BorderWidth(2), s.BorderColor(bCol),
									s.Radius(8), s.Padding(6), s.Align(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
									s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
								).OnHover(func(in bool) {
									if in {
										dc.HoverTargetChoice.Set(hoverTargetState{Active: true, Choice: c})
										dc.selectChoiceIfVisible(st, c)
									} else if cur := dc.HoverTargetChoice.Peek(); cur.Active && cur.Choice.Index == c.Index {
										dc.HoverTargetChoice.Set(hoverTargetState{})
									}
								}).OnClick(func() {
									dc.selectChoiceIfVisible(st, c)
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
									bm := dc.App.Art.CardBackForPlayer(c.Con)
									if c.Code != 0 && st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos) {
										bm = dc.App.Art.Get(c.Code)
									}
									ui.Image(bm).Fit(ui.Contain).Style(s.Width(82), s.Height(118), s.Radius(4))
									ui.Text(cardName).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
									if zoneTag != "" {
										tagCol := theme.DuelCyan
										if c.Con == 1 {
											tagCol = theme.DuelCrimson
										}
										ui.Text(zoneTag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(tagCol), s.SingleLine(true))
									}
									ui.Text(valLbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.SingleLine(true))
								})
							}
						})
					})
					if validSum {
						ui.PrimaryButton(dc.App.T("duel.confirm_materials")).Style(s.Padding(7, 18), s.FontSize(13)).OnClick(func() {
							var optIdxs []int
							for _, ch := range pr.Cards {
								if !ch.Selected && st.SelectedIdxs[ch.Index] {
									optIdxs = append(optIdxs, ch.Index)
								}
							}
							dc.HoverTargetChoice.Set(hoverTargetState{})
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
					if dc.App.SetAutoRPS.Get() && dc.Session != nil {
						ui.Text(dc.App.T("duel.auto_rps")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
						break
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Wrap(true), s.Justify(s.Center)).Children(func() {
						for i, hand := range []struct {
							label string
							value uint8
						}{{"duel.rock", 2}, {"duel.paper", 3}, {"duel.scissors", 1}} {
							ui.Button(fmt.Sprintf("[%d] %s", i+1, dc.App.T(hand.label))).Style(s.Padding(10, 12), s.Grow(1)).OnClick(func() { dc.Session.SendRPS(hand.value) })
						}
					})

				case duel.PromptSelectTP:
					ui.Row().Style(s.Gap(12)).Children(func() {
						ui.PrimaryButton("[1] " + dc.App.T("duel.go_first")).Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(true) })
						ui.Button("[2] " + dc.App.T("duel.go_second")).Style(s.Padding(10, 24)).OnClick(func() { dc.Session.SendTP(false) })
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
						ui.PrimaryButton(dc.App.Tf("duel.confirm_count", pickedCnt, need)).OnClick(func() {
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
						ui.PrimaryButton(dc.App.Tf("duel.confirm_count", pickedCnt, need)).OnClick(func() {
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
						if len(queryTokens) > 0 {
							db.EnsureSearchFold()
						}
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
									lbl := dc.App.T("duel.pick")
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
					dc.renderCPUReview(st)
					if dc.Session != nil && dc.Session.Mode == "online" && dc.Session.Lobby.IsMatch && !dc.Session.Lobby.MatchEnded {
						ui.Text(fmt.Sprintf("Best-of-3 match in progress (%d – %d) — waiting for Side Decking...", dc.Session.Lobby.MatchScore[0], dc.Session.Lobby.MatchScore[1])).Style(
							s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent),
						)
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Justify(s.Center), s.Gap(10), s.Wrap(true),
						s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorder),
						s.Padding(10, 0, 0, 0), s.Shrink(0),
					).Children(func() {
						isSolo := dc.Session != nil && dc.Session.Mode == "solo"
						if dc.Session != nil && dc.Session.Mode == "replay" {
							ui.PrimaryButton(dc.App.T("duel.restart")).OnClick(dc.Session.ReplayRestart)
							ui.Button(dc.App.T("nav.replays")).OnClick(dc.Leave)
							return
						}
						if isSolo {
							ui.PrimaryButton(dc.App.T("duel.play_again")).OnClick(func() {
								next := dc.LastConfig
								if next.soloMatchStart != nil {
									next = *next.soloMatchStart
								}
								next.SoloWins = [2]int{}
								if next.RandomOpponent && dc.App != nil {
									p, arch, lbl, inlineDeck := dc.App.pickRandomSoloOpponentForFormat(next.Format)
									next.BotDeck = inlineDeck
									next.BotDeckPath = p
									next.BotArchetype = arch
									if inlineDeck != nil || p != "" {
										next.BotMode = "deck"
									} else {
										next.BotMode = "autobuild"
									}
									if lbl != "" && next.PlayerDeck != nil && next.PlayerDeck.Name != "" {
										next.Title = next.PlayerDeck.Name + " vs " + lbl
									}
								}
								dc.Start(next)
							})
							if _, _, _, _, canRetry := dc.Session.SoloDealtDeal(); canRetry {
								ui.Button(dc.App.T("esc.retry_same_hand")).OnClick(func() {
									dc.retrySameSoloHand()
								})
							}
							if dc.Session.LastSavedReplayPath != "" || dc.Session.HasReplay() {
								ui.Button(dc.App.T("duel.watch_replay")).OnClick(func() {
									rpPath := dc.Session.LastSavedReplayPath
									var preview *duel.ReplayFile
									if rpPath == "" {
										var err error
										preview, err = dc.Session.ReplayPreview()
										if err != nil {
											dc.App.ShowToast(dc.App.T("duel.toast_replay_unavailable"))
											return
										}
									}
									title := dc.LastConfig.Title
									if title == "" {
										title = "Last Solo Duel"
									}
									dc.Start(DuelLaunchConfig{
										Mode:          "replay",
										Title:         "Replay · " + title,
										ReplayPath:    rpPath,
										ReplayPreview: preview,
									})
								})
							}
						}
						if dc.Session != nil && dc.Session.HasReplay() && dc.Session.Mode != "replay" {
							ui.Button(dc.App.T("duel.save_replay")).OnClick(func() {
								dc.SaveReplayName.Set("Duel_" + time.Now().Format("20060102_150405"))
								dc.SaveReplayFormat.Set(data.NormalizeReplaySaveFormat(dc.App.SetReplaySaveFormat.Get()))
								dc.SaveReplayOpen.Set(true)
							})
						}
						if dc.Session != nil && dc.Session.Mode == "puzzle" {
							ui.Button(dc.App.T("duel.restart_puzzle")).OnClick(func() { dc.Start(dc.LastConfig) })
						}
						if dc.Session != nil && dc.Session.Mode == "online" && dc.LastConfig.QuickMatch != nil && (!dc.Session.Lobby.IsMatch || dc.Session.Lobby.MatchEnded) {
							qmReq := *dc.LastConfig.QuickMatch
							ui.PrimaryButton(dc.App.T("qm.next_match")).OnClick(func() {
								dc.Leave()
								dc.App.startQuickMatch(&qmReq)
							})
							ui.Button(dc.App.T("duel.return_lobby")).OnClick(func() { dc.Leave() })
						} else if isSolo {
							ui.Button(dc.App.T("duel.return_lobby")).OnClick(func() { dc.Leave() })
						} else {
							ui.PrimaryButton(dc.App.T("duel.return_lobby")).OnClick(func() { dc.Leave() })
						}
						ui.Button(dc.App.T("duel.deck_studio")).OnClick(func() {
							dc.Leave()
							dc.App.SwitchTab(TabDeck)
						})
					})
				}
			})
		})
	})
}

func topCard(pile []*duel.FieldCard) *duel.FieldCard {
	for i := len(pile) - 1; i >= 0; i-- {
		if pile[i] != nil {
			return pile[i]
		}
	}
	return nil
}

func topFaceUpCard(pile []*duel.FieldCard) *duel.FieldCard {
	for i := len(pile) - 1; i >= 0; i-- {
		if fc := pile[i]; fc != nil && fc.IsFaceUp() && fc.Code != 0 {
			return fc
		}
	}
	return nil
}

func topVisibleCard(st *duel.DuelState, pile []*duel.FieldCard) *duel.FieldCard {
	top := topCard(pile)
	if top == nil || top.Code == 0 {
		return nil
	}
	if st != nil && !st.IsCardVisibleToLocal(top.Con, top.Loc, top.Seq, top.Pos) {
		return nil
	}
	return top
}

func (dc *DuelController) selectCardIfVisible(st *duel.DuelState, fc *duel.FieldCard) {
	if fc == nil {
		return
	}
	if fc.Code == 0 {
		if st != nil && !fc.IsFaceUp() {
			if known := st.KnownZoneCard(fc.Con, fc.Loc, fc.Seq); known != 0 {
				dc.SelectedCard.Set(&duel.FieldCard{
					Code: known,
					Con:  fc.Con,
					Loc:  fc.Loc,
					Seq:  fc.Seq,
					Pos:  fc.Pos,
				})
			}
		}
		return
	}
	if st != nil && !st.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
		return
	}
	dc.SelectedCard.Set(fc)
}

func (dc *DuelController) selectChoiceIfVisible(st *duel.DuelState, c duel.CardChoice) {
	if c.Code == 0 {
		return
	}
	if st != nil && !st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos) {
		return
	}
	dc.SelectedCard.Set(&duel.FieldCard{Code: c.Code, Con: c.Con, Loc: c.Loc, Seq: c.Seq, Pos: c.Pos})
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
	who := "You"
	if c.Con == 1 {
		who = "Opp"
	}
	loc := c.Loc &^ duel.LocOverlay
	var slot string
	switch loc {
	case duel.LocMZone:
		if c.Seq == 5 {
			if c.Con == 1 {
				slot = "EMZ-R"
			} else {
				slot = "EMZ-L"
			}
		} else if c.Seq == 6 {
			if c.Con == 1 {
				slot = "EMZ-L"
			} else {
				slot = "EMZ-R"
			}
		} else {
			slot = fmt.Sprintf("M%d", c.Seq+1)
		}
	case duel.LocSZone:
		if c.Seq == 5 {
			slot = "Field"
		} else {
			slot = fmt.Sprintf("S%d", c.Seq+1)
		}
	default:
		slot = duel.ZoneShortLabel(loc)
	}
	if slot == "" {
		return ""
	}
	res := who + " · " + slot
	if c.Pos&duel.PosFaceDown != 0 && (loc == duel.LocMZone || loc == duel.LocSZone) {
		res += " (Set)"
	}
	return res
}

func (dc *DuelController) activeEffectSource(st *duel.DuelState) (uint32, *duel.ZoneRef) {
	if st != nil && len(st.ChainStack) > 0 {
		cl := st.ChainStack[len(st.ChainStack)-1]
		if !cl.Solved && cl.Code != 0 {
			var src *duel.ZoneRef
			if cl.Loc != 0 {
				src = &duel.ZoneRef{Con: cl.Con, Loc: cl.Loc &^ duel.LocOverlay, Seq: cl.Seq}
			}
			return cl.Code, src
		}
	}
	if st != nil && st.ActivePrompt.EffectCode != 0 {
		return st.ActivePrompt.EffectCode, dc.ActivatingSource
	}
	return dc.ActivatingCode, dc.ActivatingSource
}

func (dc *DuelController) renderPromptTargetBanner(st *duel.DuelState) {
	// Isolated ui.Dynamic so hovering choices updates ONLY this status line, never rebuilding the card grid!
	ui.Dynamic(func() {
		srcCode, _ := dc.activeEffectSource(st)
		hoverSt := dc.HoverTargetChoice.Get()
		var targetSummary string
		if hoverSt.Active {
			targetSummary = dc.choiceCardName(st, hoverSt.Choice)
			if z := formatChoiceBadge(hoverSt.Choice); z != "" {
				targetSummary += " (" + z + ")"
			}
		} else {
			var pickedNames []string
			for _, ch := range st.ActivePrompt.Cards {
				if ch.Selected || st.SelectedIdxs[ch.Index] {
					n := dc.choiceCardName(st, ch)
					if z := formatChoiceBadge(ch); z != "" {
						n += " [" + z + "]"
					}
					pickedNames = append(pickedNames, n)
				}
			}
			if len(pickedNames) > 0 {
				if len(pickedNames) > 2 {
					targetSummary = fmt.Sprintf("%s, %s +%d", pickedNames[0], pickedNames[1], len(pickedNames)-2)
				} else {
					targetSummary = strings.Join(pickedNames, ", ")
				}
			}
		}
		if srcCode == 0 && targetSummary == "" {
			return
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(s.RGBA(10, 14, 24, 0.92)),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorAccent.Alpha(0.55)),
			s.Radius(7),
			s.Padding(6, 10),
			s.Gap(10),
			s.Align(s.Center),
			s.Wrap(true),
		).Children(func() {
			if srcCode != 0 {
				srcName := fmt.Sprintf("#%d", srcCode)
				if st != nil && st.DB != nil {
					if c := st.DB.Cards[srcCode]; c != nil && c.Name != "" {
						srcName = c.Name
					}
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Image(dc.App.Art.Get(srcCode)).Fit(ui.Cover).Style(s.Width(22), s.Height(32), s.Radius(3), s.Shrink(0))
					ui.Text("⚡ "+srcName).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
				})
			}
			if targetSummary != "" {
				ui.Text("→ 🎯 "+targetSummary).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.DuelCyan))
			} else {
				ui.Text(dc.App.T("duel.hover_zone_hint")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
			}
		})
	})
}

func (dc *DuelController) buildPreviewTargets(st *duel.DuelState) []PreviewTargetArrow {
	if st == nil {
		return nil
	}
	var out []PreviewTargetArrow
	// Hovering any Chain Stack entry highlights its source -> target arrows immediately.
	if dc.HoverChainLink != nil {
		if hoverCL := dc.HoverChainLink.Peek(); hoverCL > 0 {
			for _, cl := range st.ChainStack {
				if cl.LinkNo == hoverCL && len(cl.Targets) > 0 {
					srcRef := &duel.ZoneRef{Con: cl.Con, Loc: cl.Loc &^ duel.LocOverlay, Seq: cl.Seq}
					for _, tgt := range cl.Targets {
						out = append(out, PreviewTargetArrow{
							From:    srcRef,
							To:      duel.ZoneRef{Con: tgt.Con, Loc: tgt.Loc &^ duel.LocOverlay, Seq: tgt.Seq},
							Label:   fmt.Sprintf("CL%d 🎯", cl.LinkNo),
							Primary: true,
						})
					}
					break
				}
			}
		}
	}
	pr := st.ActivePrompt
	switch pr.Kind {
	case duel.PromptSelectCard, duel.PromptSelectTribute, duel.PromptSelectUnselect, duel.PromptSelectSum, duel.PromptSelectChain:
	default:
		return out
	}
	_, src := dc.activeEffectSource(st)
	hoverSt := dc.HoverTargetChoice.Peek()
	if hoverSt.Active && hoverSt.Choice.Loc != 0 {
		h := hoverSt.Choice
		out = append(out, PreviewTargetArrow{
			From:    src,
			To:      duel.ZoneRef{Con: h.Con, Loc: h.Loc &^ duel.LocOverlay, Seq: h.Seq},
			Label:   "🎯 " + dc.choiceCardName(st, h),
			Primary: true,
		})
	}
	for _, ch := range pr.Cards {
		if !(ch.Selected || st.SelectedIdxs[ch.Index]) || ch.Loc == 0 {
			continue
		}
		if hoverSt.Active && hoverSt.Choice.Index == ch.Index {
			continue
		}
		out = append(out, PreviewTargetArrow{
			From:    src,
			To:      duel.ZoneRef{Con: ch.Con, Loc: ch.Loc &^ duel.LocOverlay, Seq: ch.Seq},
			Label:   "✓ " + dc.choiceCardName(st, ch),
			Primary: false,
		})
	}
	return out
}

func (dc *DuelController) formatTargetSummary(st *duel.DuelState, targets []duel.ZoneRef) string {
	var parts []string
	for i, tg := range targets {
		if i >= 2 {
			parts = append(parts, fmt.Sprintf("+%d", len(targets)-2))
			break
		}
		name := formatChoiceBadge(duel.CardChoice{Con: tg.Con, Loc: tg.Loc, Seq: tg.Seq})
		if st != nil {
			var fc *duel.FieldCard
			switch tg.Loc &^ duel.LocOverlay {
			case duel.LocMZone:
				if tg.Seq >= 0 && tg.Seq < len(st.MZone[tg.Con]) {
					fc = st.MZone[tg.Con][tg.Seq]
				}
			case duel.LocSZone:
				if tg.Seq >= 0 && tg.Seq < len(st.SZone[tg.Con]) {
					fc = st.SZone[tg.Con][tg.Seq]
				}
			}
			if fc != nil && fc.Code != 0 && st.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) && st.DB != nil {
				if c := st.DB.Cards[fc.Code]; c != nil && c.Name != "" {
					name = c.Name
				}
			}
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ", ")
}

func (dc *DuelController) handleDirectFieldChoiceClick(st *duel.DuelState, c duel.CardChoice) {
	if dc.Session == nil || st == nil {
		return
	}
	pr := st.ActivePrompt
	dc.selectChoiceIfVisible(st, c)
	switch pr.Kind {
	case duel.PromptSelectChain:
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.PromptPeekBoard.Set(false)
		dc.ActivatingCode = c.Code
		dc.ActivatingSource = &duel.ZoneRef{Con: c.Con, Loc: c.Loc &^ duel.LocOverlay, Seq: c.Seq}
		dc.Session.SendInt(int32(c.Index))
	case duel.PromptSelectUnselect:
		dc.HoverTargetChoice.Set(hoverTargetState{})
		dc.Session.SendUnselectCard(c.Index, false)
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
		if st.SelectedIdxs[c.Index] {
			delete(st.SelectedIdxs, c.Index)
		} else if len(st.SelectedIdxs) < pr.Max && (!isTribute || pickedTotal < pr.Max) {
			st.SelectedIdxs[c.Index] = true
		}
		if pr.Kind == duel.PromptSelectCard && pr.Min == 1 && pr.Max == 1 && len(st.SelectedIdxs) == 1 {
			dc.HoverTargetChoice.Set(hoverTargetState{})
			dc.PromptPeekBoard.Set(false)
			dc.Session.SendCardSelection([]int{c.Index}, false)
			return
		}
		dc.bump()
	case duel.PromptSelectSum:
		if c.Selected {
			return
		}
		if st.SelectedIdxs[c.Index] {
			delete(st.SelectedIdxs, c.Index)
		} else {
			st.SelectedIdxs[c.Index] = true
		}
		dc.bump()
	}
}

// stablePromptChoices gives each engine choice a fixed visual slot even if a
// prompt is rebuilt after the local selected-card set changes.
func stablePromptChoices(choices []duel.CardChoice) []duel.CardChoice {
	ordered := append([]duel.CardChoice(nil), choices...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Index < ordered[j].Index })
	return ordered
}

func selectedAttackAction(st *duel.DuelState, key string) (duel.ActionOption, bool) {
	if st == nil || st.ActivePrompt.Kind != duel.PromptBattleCmd || key == "" {
		return duel.ActionOption{}, false
	}
	var con, seq int
	var loc uint32
	if _, err := fmt.Sscanf(key, "%d:%d:%d", &con, &loc, &seq); err != nil || con != 0 || loc != duel.LocMZone || seq < 0 {
		return duel.ActionOption{}, false
	}
	for _, action := range st.ActionsForCard(con, loc, seq) {
		if action.Category == 8 {
			return action, true
		}
	}
	return duel.ActionOption{}, false
}

func (dc *DuelController) choiceCardName(st *duel.DuelState, c duel.CardChoice) string {
	if c.Code == 0 || (st != nil && !st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos)) {
		return "Face-Down Card"
	}
	if st != nil && st.DB != nil {
		if card := st.DB.Cards[c.Code]; card != nil && card.Name != "" {
			return card.Name
		}
	}
	return fmt.Sprintf("#%d", c.Code)
}

const rightClickPromptGuard = 120 * time.Millisecond

// shouldGuardRightClickPrompt prevents accidental right-click skipping of a newly appeared
// optional prompt during the first 120ms after it arrives.
func shouldGuardRightClickPrompt(now, appearedAt time.Time) bool {
	if appearedAt.IsZero() {
		return false
	}
	d := now.Sub(appearedAt)
	return d >= 0 && d < rightClickPromptGuard
}

// handleRightClickCancel cancels/declines the active cancelable prompt, action ribbon, pile drawer,
// or in-progress multi-zone pick on right-click (or Escape).
func (dc *DuelController) handleRightClickCancel(st *duel.DuelState) {
	now := time.Now()
	if now.Sub(dc.lastRightClick) < 50*time.Millisecond {
		return
	}
	dc.lastRightClick = now

	if dc.PhaseBarOpen.Peek() {
		dc.PhaseBarOpen.Set(false)
		return
	}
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
	if shouldGuardRightClickPrompt(now, dc.promptAppearedAt) {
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
	dc.PhaseBarOpen.Set(false)
	dc.MenuCardKey.Set("")
	dc.HoverTargetChoice.Set(hoverTargetState{})
	dc.ActivatingCode = a.Code
	dc.ActivatingSource = &duel.ZoneRef{Con: a.Con, Loc: a.Loc &^ duel.LocOverlay, Seq: a.Seq}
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
	dc.DragHoverZone.Set(dragHoverState{})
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

// paintSixSidedDie paints a crisp 6-sided ivory/gold die with standard pip layouts for faces 1..6.
func diceLabel(roller string, values []int) string {
	nums := make([]string, len(values))
	for i, v := range values {
		nums[i] = fmt.Sprint(v)
	}
	return roller + " rolled " + strings.Join(nums, ", ")
}

func paintSixSidedDie(p *ui.Painter, r ui.Rect, face int, alpha float32) {
	// Outer drop shadow + ivory die body + gold bevel border
	p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 4, W: r.W, H: r.H}, s.RGBA(0, 0, 0, 0.45*alpha), 12)
	p.FillGradient(r, ui.LinearGradient{
		From: s.RGBA(250, 246, 236, 0.98*alpha),
		To:   s.RGBA(218, 206, 184, 0.98*alpha),
	}, 12)
	p.Border(r, theme.MillenniumGoldBright.Alpha(0.95*alpha), 2, 12)

	// Pip grid positions in normalized coordinates (0.25, 0.50, 0.75)
	type pt struct{ x, y float32 }
	var pips []pt
	switch face {
	case 1:
		pips = []pt{{0.5, 0.5}}
	case 2:
		pips = []pt{{0.26, 0.26}, {0.74, 0.74}}
	case 3:
		pips = []pt{{0.26, 0.26}, {0.5, 0.5}, {0.74, 0.74}}
	case 4:
		pips = []pt{{0.26, 0.26}, {0.74, 0.26}, {0.26, 0.74}, {0.74, 0.74}}
	case 5:
		pips = []pt{{0.26, 0.26}, {0.74, 0.26}, {0.5, 0.5}, {0.26, 0.74}, {0.74, 0.74}}
	case 6:
		pips = []pt{{0.26, 0.24}, {0.74, 0.24}, {0.26, 0.5}, {0.74, 0.5}, {0.26, 0.76}, {0.74, 0.76}}
	}
	pipCol := s.RGBA(28, 32, 46, 0.96*alpha)
	if face == 1 {
		pipCol = s.RGBA(190, 36, 48, 0.98*alpha) // classic crimson center pip for 1
	}
	pipD := r.W * 0.175
	if face == 1 {
		pipD = r.W * 0.23
	}
	for _, pt := range pips {
		px := r.X + r.W*pt.x - pipD*0.5
		py := r.Y + r.H*pt.y - pipD*0.5
		p.Fill(ui.Rect{X: px, Y: py, W: pipD, H: pipD}, pipCol, pipD*0.5)
	}
}
