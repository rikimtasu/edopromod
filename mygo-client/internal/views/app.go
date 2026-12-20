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
	TabServers  NavTab = "servers"
	TabSolo     NavTab = "solo"
	TabDeck     NavTab = "deck"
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

	ActiveTab *ui.Signal[NavTab]
	ToastMsg  *ui.Signal[string]
	DBReady   *ui.Signal[bool]

	mu sync.RWMutex
	DB *data.CardDB

	// Servers & Rooms
	Servers         *ui.Signal[[]data.ServerConfig]
	SelectedServer  *ui.Signal[int]
	Rooms           *ui.Signal[[]data.RoomInfo]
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
	SoloBotMode      *ui.Signal[string]
	SoloBotDeck      *ui.Signal[string]
	SoloBotArchetype *ui.Signal[string]
	SoloFormat       *ui.Signal[string]
	SoloStartLP      *ui.Signal[string]
	SoloTurnOrder    *ui.Signal[string]
	SoloStatus       *ui.Signal[string]

	// Settings
	SetNickname    *ui.Signal[string]
	SetPreferOCG   *ui.Signal[bool]
	SetEnableSound *ui.Signal[bool]
	SetEnableMusic *ui.Signal[bool]
	SetSoundVol    *ui.Signal[float64]
	SetMusicVol    *ui.Signal[float64]
	SetVSync       *ui.Signal[bool]
	SetShowFPS     *ui.Signal[bool]
	SetAutoChain   *ui.Signal[bool]
	SetNoCheckDeck *ui.Signal[bool]

	// Phase 2 Duel Board hook
	DuelViewFunc func(a *App)
	OnLaunchDuel func(cfg DuelLaunchConfig)
	DuelActive   *ui.Signal[bool]
	DuelSummary  *ui.Signal[string]
}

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

		ActiveTab: ui.NewSignal(TabDeck),
		ToastMsg:  ui.NewSignal(""),
		DBReady:   ui.NewSignal(false),

		Servers:         newSliceSignal(servers),
		SelectedServer:  ui.NewSignal(0),
		Rooms:           newSliceSignal(data.SrvProPresets()),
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
		DeckAIReport:    ui.NewSignal(""),
		DeckAIArchetype: newSliceSignal([]string{"Blue-Eyes", "Dark Magician", "Sky Striker", "Branded", "Cyber Dragon", "Endymion"}),

		SoloPlayerDeck:   ui.NewSignal(defaultDeck),
		SoloBotMode:      ui.NewSignal("Deck File"),
		SoloBotDeck:      ui.NewSignal(botDeck),
		SoloBotArchetype: ui.NewSignal("Blue-Eyes"),
		SoloFormat:       ui.NewSignal("ocg"),
		SoloStartLP:      ui.NewSignal("8000"),
		SoloTurnOrder:    ui.NewSignal("Go First"),
		SoloStatus:       ui.NewSignal(""),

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
		DuelSummary: ui.NewSignal(""),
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

func (a *App) ShowToast(msg string) {
	a.ToastMsg.Set(msg)
	go func(expected string) {
		time.Sleep(3000 * time.Millisecond)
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

func (a *App) LoadSync() {
	db, err := data.LoadCardDB(a.Root)
	if err == nil && db != nil {
		a.mu.Lock()
		a.DB = db
		a.mu.Unlock()
		a.applyLoadedDB(db)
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

func (a *App) StartAsync() {
	go func() {
		db, err := data.LoadCardDB(a.Root)
		if err != nil || db == nil {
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
	if len(db.BanlistNames) > 0 {
		a.BanlistNames.Set(db.BanlistNames)
		a.SelectedBanlist.Set(db.BanlistNames[0])
	}
	if len(db.AllSetnames) > 0 {
		a.DeckAIArchetype.Set(db.AllSetnames)
	}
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
		rooms, _, err := data.FetchRooms(ctx, srv)
		a.uiDo(func() {
			a.RoomsLoading.Set(false)
			if err != nil {
				a.Rooms.Set(nil)
				a.ShowToast(fmt.Sprintf("Rooms error: %v", err))
				return
			}
			a.Rooms.Set(rooms)
		})
	}()
}

func (a *App) LaunchDuel(cfg DuelLaunchConfig) {
	if a.OnLaunchDuel != nil {
		a.OnLaunchDuel(cfg)
	}
	a.ActiveTab.Set(TabDuel)
}

// View renders a full-width native shell: single 42px top tab bar + unobstructed viewport.
func (a *App) View() {
	ui.Current().SetTheme(theme.NordicTheme())

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(theme.BgCanvas),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Gap(0),
		).Children(func() {
			// Single slim 42px top navigation bar (no left sidebar stealing width!)
			a.renderTopBar()

			// Full-width content viewport
			ui.Box().Style(
				s.Grow(1),
				s.Width(s.Fill),
				s.MinHeight(0),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.Dynamic(func() {
					switch a.ActiveTab.Get() {
					case TabServers:
						a.renderServers()
					case TabSolo:
						a.renderSolo()
					case TabDeck:
						a.renderDeckEditor()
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

		a.renderDeckAIModal()
		a.renderSaveAsModal()
		a.renderToast()
	})
}

func (a *App) renderTopBar() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(42),
		s.Shrink(0),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(0, 14),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Height(s.Fill)).Children(func() {
			ui.Text("EDOPROMOD").Style(
				s.FontSize(12.5),
				s.FontWeight(s.Bold),
				s.TextColor(theme.TextMuted),
				s.Padding(0, 14, 0, 2),
			)
			a.topTab(TabServers, "Servers")
			a.topTab(TabSolo, "Solo")
			a.topTab(TabDeck, "Decks")
			ui.Dynamic(func() {
				if a.DuelActive.Get() || a.ActiveTab.Get() == TabDuel {
					a.topTab(TabDuel, "Duel")
				}
			})
		})

		a.topTab(TabSettings, "Settings")
	})
}

func (a *App) topTab(tab NavTab, label string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		fg := theme.TextMuted
		borderB := theme.BgSidebar
		if active {
			fg = theme.TextPrimary
			borderB = theme.AccentFrost
		}
		ui.Box().Style(
			s.Height(s.Fill),
			s.Padding(0, 12),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(0, 0, 2, 0),
			s.BorderColor(borderB),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.BgSurface)),
		).OnClick(func() {
			a.ActiveTab.Set(tab)
		}).Children(func() {
			ui.Text(label).Style(
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.TextColor(fg),
			)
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
			s.Right(16),
			s.Bottom(16),
			s.Background(theme.BgElevated),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderStrong),
			s.Radius(6),
			s.Padding(8, 14),
		).Children(func() {
			ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(theme.TextPrimary))
		})
	})
}

func (a *App) renderDuelPlaceholder() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(12),
	).Children(func() {
		ui.Text("No active duel").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.PrimaryButton("Solo Duel").OnClick(func() { a.ActiveTab.Set(TabSolo) })
			ui.Button("Servers").OnClick(func() { a.ActiveTab.Set(TabServers) })
		})
	})
}

func newSliceSignal[T any](v []T) *ui.Signal[[]T] {
	return ui.NewSignalFunc(v, func(_, _ []T) bool { return false })
}
