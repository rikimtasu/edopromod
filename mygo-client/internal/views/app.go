package views

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type NavTab string

const (
	TabHome     NavTab = "home"
	TabServers  NavTab = "servers"
	TabDeck     NavTab = "deck"
	TabSolo     NavTab = "solo"
	TabDuel     NavTab = "duel"
	TabSettings NavTab = "settings"
)

// DuelLaunchConfig describes a native duel session (Solo Bot or Online/SrvPro).
type DuelLaunchConfig struct {
	Mode         string // "solo" or "online"
	Title        string
	Host         string
	Port         int
	Pass         string
	IsSrvPro     bool
	PlayerName   string
	PlayerDeck   *data.Deck
	BotMode      string // "deck" or "autobuild"
	BotDeckPath  string
	BotArchetype string
	Format       string
	StartLP      int
	GoFirstMode  string // "rps", "first", "second"
}

// App holds all shared reactive state for the EDOProMod MyGo client.
type App struct {
	Root     string
	Config   *data.SystemConfig
	Art      *data.ArtCache
	DeckOpt  *deckopt.Runner
	Dispatch func(func())

	// Navigation & Global
	ActiveTab *ui.Signal[NavTab]
	StatusMsg *ui.Signal[string]
	ToastMsg  *ui.Signal[string]
	DBReady   *ui.Signal[bool]
	DBSummary *ui.Signal[string]

	// Card Database (set once loaded)
	mu sync.RWMutex
	DB *data.CardDB

	// Servers & Rooms
	Servers         *ui.Signal[[]data.ServerConfig]
	SelectedServer  *ui.Signal[int]
	Rooms           *ui.Signal[[]data.RoomInfo]
	RoomStatus      *ui.Signal[string]
	RoomFilter      *ui.Signal[string]
	RoomsLoading    *ui.Signal[bool]
	CustomRoomPass  *ui.Signal[string]
	ShowStartedRoom *ui.Signal[bool]

	// Deck Studio
	DeckNames       *ui.Signal[[]string]
	SelectedDeck    *ui.Signal[string]
	CurrentDeck     *ui.Signal[*data.Deck]
	DeckVersion     *ui.Signal[int]
	BanlistNames    *ui.Signal[[]string]
	SelectedBanlist *ui.Signal[string]
	InspectedCard   *ui.Signal[*data.Card]
	SearchQuery     *ui.Signal[string]
	SearchCategory  *ui.Signal[string]
	SearchSort      *ui.Signal[string]
	SearchResults   *ui.Signal[[]*data.Card]
	DeckDirty       *ui.Signal[bool]

	// Save As Dialog
	SaveAsOpen *ui.Signal[bool]
	SaveAsName *ui.Signal[string]

	// Deck AI Dialog
	DeckAIOpen      *ui.Signal[bool]
	DeckAIQuery     *ui.Signal[string]
	DeckAIFormat    *ui.Signal[string]
	DeckAIMainSize  *ui.Signal[string]
	DeckAISimHands  *ui.Signal[string]
	DeckAIGA        *ui.Signal[bool]
	DeckAIRunning   *ui.Signal[bool]
	DeckAIReport    *ui.Signal[string]
	DeckAIArchetype *ui.Signal[[]string]

	// Solo Bot Duel Config
	SoloPlayerDeck   *ui.Signal[string]
	SoloBotMode      *ui.Signal[string] // "AI Auto-Build" or "Deck File"
	SoloBotDeck      *ui.Signal[string]
	SoloBotArchetype *ui.Signal[string]
	SoloFormat       *ui.Signal[string]
	SoloStartLP      *ui.Signal[string]
	SoloTurnOrder    *ui.Signal[string]
	SoloStatus       *ui.Signal[string]

	// Settings
	SetNickname     *ui.Signal[string]
	SetPreferOCG    *ui.Signal[bool]
	SetEnableSound  *ui.Signal[bool]
	SetEnableMusic  *ui.Signal[bool]
	SetSoundVol     *ui.Signal[float64]
	SetMusicVol     *ui.Signal[float64]
	SetVSync        *ui.Signal[bool]
	SetShowFPS      *ui.Signal[bool]
	SetAutoChain    *ui.Signal[bool]
	SetNoCheckDeck  *ui.Signal[bool]

	// Phase 2 Duel Board hook (optional; wired when Phase 2 duel controller is attached)
	DuelViewFunc func(a *App)
	OnLaunchDuel func(cfg DuelLaunchConfig)
	DuelActive   *ui.Signal[bool]
	DuelSummary  *ui.Signal[string]
}

// NewApp creates the reactive application model. Call LoadSync() (in tests) or StartAsync() (in GUI).
func NewApp(root string, dispatch func(func())) *App {
	cfg := data.LoadSystemConfig(root)
	servers := data.LoadServers(root)
	deckNames := data.ListDecks(root)

	defaultDeck := cfg.LastDeck
	if defaultDeck == "" && len(deckNames) > 0 {
		defaultDeck = deckNames[0]
	}
	if defaultDeck != "" {
		found := false
		for _, dn := range deckNames {
			if dn == defaultDeck {
				found = true
				break
			}
		}
		if !found && len(deckNames) > 0 {
			defaultDeck = deckNames[0]
		}
	}

	botDeck := defaultDeck
	if len(deckNames) > 1 {
		for _, dn := range deckNames {
			if dn != defaultDeck {
				botDeck = dn
				break
			}
		}
	}

	a := &App{
		Root:     root,
		Config:   cfg,
		Art:      data.NewArtCache(root, cfg.PreferOCGArt, dispatch),
		DeckOpt:  deckopt.NewRunner(root),
		Dispatch: dispatch,

		ActiveTab: ui.NewSignal(TabHome),
		StatusMsg: ui.NewSignal("Ready"),
		ToastMsg:  ui.NewSignal(""),
		DBReady:   ui.NewSignal(false),
		DBSummary: ui.NewSignal("Loading card database..."),

		Servers:         newSliceSignal(servers),
		SelectedServer:  ui.NewSignal(0),
		Rooms:           newSliceSignal(data.SrvProPresets()),
		RoomStatus:      ui.NewSignal("SrvPro Quick-Join Rooms"),
		RoomFilter:      ui.NewSignal(""),
		RoomsLoading:    ui.NewSignal(false),
		CustomRoomPass:  ui.NewSignal("M#"),
		ShowStartedRoom: ui.NewSignal(true),

		DeckNames:       newSliceSignal(deckNames),
		SelectedDeck:    ui.NewSignal(defaultDeck),
		CurrentDeck:     ui.NewSignal(&data.Deck{Name: defaultDeck}),
		DeckVersion:     ui.NewSignal(0),
		BanlistNames:    newSliceSignal([]string{"N/A (Unlimited)"}),
		SelectedBanlist: ui.NewSignal("N/A (Unlimited)"),
		InspectedCard:   ui.NewSignal[*data.Card](nil),
		SearchQuery:     ui.NewSignal(""),
		SearchCategory:  ui.NewSignal("All"),
		SearchSort:      ui.NewSignal("Name"),
		SearchResults:   newSliceSignal([]*data.Card{}),
		DeckDirty:       ui.NewSignal(false),

		SaveAsOpen: ui.NewSignal(false),
		SaveAsName: ui.NewSignal(""),

		DeckAIOpen:      ui.NewSignal(false),
		DeckAIQuery:     ui.NewSignal("Blue-Eyes"),
		DeckAIFormat:    ui.NewSignal("ocg"),
		DeckAIMainSize:  ui.NewSignal("40"),
		DeckAISimHands:  ui.NewSignal("32"),
		DeckAIGA:        ui.NewSignal(true),
		DeckAIRunning:   ui.NewSignal(false),
		DeckAIReport:    ui.NewSignal("Select any archetype or meta deck above, then click Auto-Build, Optimize, Analyze, or Brew Hybrid."),
		DeckAIArchetype: newSliceSignal([]string{"Blue-Eyes", "Dark Magician", "Sky Striker", "Branded", "Cyber Dragon", "Endymion"}),

		SoloPlayerDeck:   ui.NewSignal(defaultDeck),
		SoloBotMode:      ui.NewSignal("Deck File"),
		SoloBotDeck:      ui.NewSignal(botDeck),
		SoloBotArchetype: ui.NewSignal("Blue-Eyes"),
		SoloFormat:       ui.NewSignal("ocg"),
		SoloStartLP:      ui.NewSignal("8000"),
		SoloTurnOrder:    ui.NewSignal("Go First"),
		SoloStatus:       ui.NewSignal("Ready to launch local Solo Bot Duel"),

		SetNickname:    ui.NewSignal(cfg.Nickname),
		SetPreferOCG:   ui.NewSignal(cfg.PreferOCGArt),
		SetEnableSound: ui.NewSignal(cfg.EnableSound),
		SetEnableMusic: ui.NewSignal(cfg.EnableMusic),
		SetSoundVol:    ui.NewSignal(cfg.SoundVolume),
		SetMusicVol:    ui.NewSignal(cfg.MusicVolume),
		SetVSync:       ui.NewSignal(cfg.VSync),
		SetShowFPS:     ui.NewSignal(cfg.ShowFPS),
		SetAutoChain:   ui.NewSignal(cfg.AutoChain),
		SetNoCheckDeck: ui.NewSignal(cfg.NoCheckDeck),

		DuelActive:  ui.NewSignal(false),
		DuelSummary: ui.NewSignal("No active duel"),
	}

	if defaultDeck != "" {
		a.loadDeckByName(defaultDeck)
	}

	return a
}

func (a *App) uiDo(fn func()) {
	if a.Dispatch != nil {
		a.Dispatch(fn)
	} else {
		fn()
	}
}

// ShowToast displays a brief non-intrusive status banner in the bottom-right corner.
func (a *App) ShowToast(msg string) {
	a.ToastMsg.Set(msg)
	go func(expected string) {
		time.Sleep(3500 * time.Millisecond)
		a.uiDo(func() {
			if a.ToastMsg.Get() == expected {
				a.ToastMsg.Set("")
			}
		})
	}(msg)
}

func (a *App) GetDB() *data.CardDB {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.DB
}

// LoadSync synchronously loads the card DB, initial search, archetypes, and initial deck art (ideal for headless visual tests).
func (a *App) LoadSync() {
	db, err := data.LoadCardDB(a.Root)
	if err == nil && db != nil {
		a.mu.Lock()
		a.DB = db
		a.mu.Unlock()
		a.applyLoadedDB(db)
		// Preload visible deck card arts synchronously from local disk
		if d := a.CurrentDeck.Get(); d != nil {
			for _, id := range d.Main {
				a.Art.GetSync(id)
			}
			for _, id := range d.Extra {
				a.Art.GetSync(id)
			}
			for _, id := range d.Side {
				a.Art.GetSync(id)
			}
		}
		for i, c := range a.SearchResults.Get() {
			if i >= 20 {
				break
			}
			a.Art.GetSync(c.ID)
		}
	}
	srvs := a.Servers.Get()
	for i := range srvs {
		srvs[i].Online = true
		srvs[i].PingMs = 38 + i*29
	}
	a.Servers.Set(srvs)
}

// StartAsync kicks off DB loading, server latency probing, and archetype loading on background goroutines
// so the GPU window opens in <80ms!
func (a *App) StartAsync() {
	go func() {
		db, err := data.LoadCardDB(a.Root)
		if err != nil || db == nil {
			a.uiDo(func() {
				a.DBSummary.Set("Card DB unavailable")
			})
			return
		}
		a.mu.Lock()
		a.DB = db
		a.mu.Unlock()

		arches := a.DeckOpt.ListMergedArchetypes(db, a.DeckAIFormat.Get())
		a.uiDo(func() {
			a.applyLoadedDB(db)
			if len(arches) > 0 {
				a.DeckAIArchetype.Set(arches)
			}
		})
	}()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		probed := data.ProbeServers(ctx, a.Servers.Get())
		a.uiDo(func() {
			a.Servers.Set(probed)
		})
		a.RefreshRooms()
	}()
}

func (a *App) applyLoadedDB(db *data.CardDB) {
	a.DBReady.Set(true)
	a.DBSummary.Set(fmt.Sprintf("%d cards · %d archetypes", len(db.Sorted), len(db.AllSetnames)))
	if len(db.BanlistNames) > 0 {
		a.BanlistNames.Set(db.BanlistNames)
		a.SelectedBanlist.Set(db.BanlistNames[0])
	}
	if len(db.AllSetnames) > 0 {
		a.DeckAIArchetype.Set(db.AllSetnames)
	}
	// Select first card in current deck or Endymion / first card in DB for inspection
	if a.InspectedCard.Get() == nil {
		if d := a.CurrentDeck.Get(); d != nil && len(d.Main) > 0 {
			if c := db.Cards[d.Main[0]]; c != nil {
				a.InspectedCard.Set(c)
			}
		}
		if a.InspectedCard.Get() == nil && len(db.Sorted) > 0 {
			a.InspectedCard.Set(db.Sorted[0])
		}
	}
	a.RunSearch()
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
}

func (a *App) loadDeckByName(name string) {
	if name == "" {
		return
	}
	path := filepath.Join(data.DeckDir(a.Root), name+".ydk")
	d, err := data.LoadDeck(path)
	if err != nil {
		return
	}
	a.CurrentDeck.Set(d)
	a.DeckDirty.Set(false)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	if db := a.GetDB(); db != nil && len(d.Main) > 0 {
		if c := db.Cards[d.Main[0]]; c != nil {
			a.InspectedCard.Set(c)
		}
	}
}

func (a *App) RefreshDeckList(selectName string) {
	names := data.ListDecks(a.Root)
	a.DeckNames.Set(names)
	if selectName != "" {
		a.SelectedDeck.Set(selectName)
		a.loadDeckByName(selectName)
	}
}

func (a *App) RunSearch() {
	db := a.GetDB()
	if db == nil {
		return
	}
	res := db.Filter(data.SearchFilter{
		Query:     a.SearchQuery.Get(),
		Category:  a.SearchCategory.Get(),
		SortBy:    a.SearchSort.Get(),
		Banlist:   db.BanlistByName(a.SelectedBanlist.Get()),
		LimitOnly: -1,
	}, 400)
	a.SearchResults.Set(res)
}

func (a *App) RefreshRooms() {
	srvs := a.Servers.Get()
	idx := a.SelectedServer.Get()
	if idx < 0 || idx >= len(srvs) {
		return
	}
	srv := srvs[idx]
	a.uiDo(func() {
		a.RoomsLoading.Set(true)
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		rooms, status, err := data.FetchRooms(ctx, srv)
		a.uiDo(func() {
			a.RoomsLoading.Set(false)
			if err != nil {
				a.Rooms.Set(nil)
				a.RoomStatus.Set("Error: " + err.Error())
				return
			}
			a.Rooms.Set(rooms)
			a.RoomStatus.Set(status)
		})
	}()
}

// LaunchDuel invokes the attached Phase 2 Duel Board or switches to the Duel tab.
func (a *App) LaunchDuel(cfg DuelLaunchConfig) {
	if a.OnLaunchDuel != nil {
		a.OnLaunchDuel(cfg)
	}
	a.ActiveTab.Set(TabDuel)
}

// View renders the entire pure-Go GPU application shell.
func (a *App) View() {
	ui.Current().SetTheme(theme.NordicTheme())

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(theme.BgCanvas),
	).Children(func() {
		// Main horizontal layout: Sidebar Rail + Content Pane
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Gap(0),
		).Children(func() {
			a.renderSidebar()

			// Main viewport column
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(s.Fill),
				s.Background(theme.BgCanvas),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.Dynamic(func() {
					switch a.ActiveTab.Get() {
					case TabHome:
						a.renderHome()
					case TabServers:
						a.renderServers()
					case TabDeck:
						a.renderDeckEditor()
					case TabSolo:
						a.renderSolo()
					case TabDuel:
						if a.DuelViewFunc != nil {
							a.DuelViewFunc(a)
						} else {
							a.renderDuelPlaceholder()
						}
					case TabSettings:
						a.renderSettings()
					}
				})
			})
		})

		// Global overlays: Deck AI Modal, Save As Modal, Toast Banner
		a.renderDeckAIModal()
		a.renderSaveAsModal()
		a.renderToast()
	})
}

func (a *App) renderSidebar() {
	ui.Column().Style(
		s.Width(216),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(16, 12),
		s.Gap(4),
	).Children(func() {
		// Brand Mark
		ui.Row().Style(
			s.Align(s.Center),
			s.Gap(10),
			s.Padding(4, 8, 16, 8),
		).Children(func() {
			ui.Box().Style(
				s.Width(32),
				s.Height(32),
				s.Radius(8),
				s.Background(theme.AccentFrost),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(theme.IconSwords).Style(
					s.Width(18),
					s.Height(18),
					s.TextColor(theme.BgCanvas),
				)
			})
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.Text("EDOPROMOD").Style(
					s.FontSize(14),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
				ui.Text("MyGo GPU Edition").Style(
					s.FontSize(10.5),
					s.FontWeight(s.Medium),
					s.TextColor(theme.AccentFrost),
				)
			})
		})

		navSectionLabel("PLAY")
		a.navItem(TabHome, "Dashboard", theme.IconHome, "")
		a.navItem(TabServers, "Servers", theme.IconGlobe, "SrvPro")
		a.navItem(TabSolo, "Solo / Bot Duel", theme.IconBot, "")
		ui.Dynamic(func() {
			badge := ""
			if a.DuelActive.Get() {
				badge = "LIVE"
			}
			a.navItem(TabDuel, "Duel Board", theme.IconSwords, badge)
		})

		ui.Box().Style(s.Height(10))
		navSectionLabel("STUDIO")
		a.navItem(TabDeck, "Deck Studio", theme.IconLayers, "AI")
		a.navItem(TabSettings, "Settings", theme.IconSettings, "")

		ui.Spacer()

		// Live status card at bottom of rail
		ui.Column().Style(
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderSubtle),
			s.Radius(10),
			s.Padding(10, 12),
			s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().Style(
						s.Width(7),
						s.Height(7),
						s.Radius(4),
						s.Background(theme.Green),
					)
					ui.Text("Pure-Go GPU").Style(
						s.FontSize(11),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.TextPrimary),
					)
				})
				ui.Text("OCG/TCG").Style(
					s.FontSize(10),
					s.TextColor(theme.AccentFrost),
					s.FontWeight(s.Semibold),
				)
			})
			ui.Dynamic(func() {
				ui.Text(a.DBSummary.Get()).Style(
					s.FontSize(10.5),
					s.TextColor(theme.TextMuted),
					s.SingleLine(true),
				)
			})
		})
	})
}

func navSectionLabel(title string) {
	ui.Text(title).Style(
		s.FontSize(10),
		s.FontWeight(s.Bold),
		s.TextColor(theme.TextDim),
		s.Padding(6, 10, 4, 10),
	)
}

func (a *App) navItem(tab NavTab, label string, icon *ui.SVG, badge string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		bg := theme.BgSidebar
		fg := theme.TextSecondary
		iconColor := theme.TextMuted
		borderC := theme.BgSidebar
		if active {
			bg = theme.BgSurfaceAlt
			fg = theme.TextPrimary
			iconColor = theme.AccentFrost
			borderC = theme.BorderDefault
		}

		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(10),
			s.Padding(9, 10),
			s.Radius(8),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(borderC),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.BgHover)),
		).OnClick(func() {
			a.ActiveTab.Set(tab)
		}).Children(func() {
			if active {
				ui.Box().Style(
					s.Width(3),
					s.Height(16),
					s.Radius(2),
					s.Background(theme.AccentFrost),
				)
			} else {
				ui.Box().Style(s.Width(3), s.Height(16))
			}
			ui.Icon(icon).Style(
				s.Width(16),
				s.Height(16),
				s.TextColor(iconColor),
			)
			ui.Text(label).Style(
				s.Grow(1),
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.TextColor(fg),
				s.SingleLine(true),
			)
			if badge != "" {
				pillBg := theme.BgElevated
				pillFg := theme.AccentFrost
				if badge == "LIVE" {
					pillBg = theme.Green
					pillFg = theme.BgCanvas
				}
				ui.Text(badge).Style(
					s.FontSize(9.5),
					s.FontWeight(s.Bold),
					s.TextColor(pillFg),
					s.Background(pillBg),
					s.Radius(4),
					s.Padding(2, 6),
				)
			}
		})
	})
}

func (a *App) renderToast() {
	ui.Dynamic(func() {
		msg := a.ToastMsg.Get()
		if msg == "" {
			return
		}
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Right(20),
			s.Bottom(20),
			s.Background(theme.BgElevated),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentFrost),
			s.Radius(8),
			s.Padding(10, 16),
		).Children(func() {
			ui.Text(msg).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Medium),
				s.TextColor(theme.TextPrimary),
			)
		})
	})
}

func (a *App) renderDuelPlaceholder() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(14),
		s.Padding(32),
	).Children(func() {
		ui.Icon(theme.IconSwords).Style(s.Width(42), s.Height(42), s.TextColor(theme.AccentFrost))
		ui.Text("No Active Duel").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
		ui.Text("Launch a Solo Bot Duel or join an Online / SrvPro room to open the native GPU Duel Board.").Style(
			s.FontSize(13),
			s.TextColor(theme.TextMuted),
		)
		ui.Row().Style(s.Gap(10), s.Padding(8, 0, 0, 0)).Children(func() {
			ui.PrimaryButton("Solo Bot Duel").OnClick(func() { a.ActiveTab.Set(TabSolo) })
			ui.Button("Online Servers").OnClick(func() { a.ActiveTab.Set(TabServers) })
		})
	})
}

func newSliceSignal[T any](v []T) *ui.Signal[[]T] {
	return ui.NewSignalFunc(v, func(_, _ []T) bool { return false })
}

// pill is a crisp compact metadata chip used across all views.
func pill(label string, fg, bg s.Color) ui.Element {
	return ui.Box().Style(
		s.Background(bg),
		s.Radius(5),
		s.Padding(2, 7),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(11),
			s.FontWeight(s.Semibold),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
}
