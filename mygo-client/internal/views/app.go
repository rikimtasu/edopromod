package views

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type NavTab string

const (
	TabServers  NavTab = "servers"
	TabSolo     NavTab = "solo"
	TabDeck     NavTab = "deck"
	TabReplays  NavTab = "replays"
	TabDuel     NavTab = "duel"
	TabSettings NavTab = "settings"
)

// DuelLaunchConfig describes a native duel session (Solo Bot, Online/SrvPro, Hand Test, Puzzle, or Replay).
type DuelLaunchConfig struct {
	Mode         string // "solo", "online", "handtest", "puzzle", "replay"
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
	StartHand    int
	MasterRule   string
	GoFirstMode  string // "rps", "first", "second"
	NoShuffle    bool
	Puzzle       data.PuzzleEntry
	ReplayPath   string
}

// App holds all shared reactive state for the EDOProMod MyGo client.
type App struct {
	Root     string
	Config   *data.SystemConfig
	Art      *data.ArtCache
	Audio    *audio.Engine
	DeckOpt  *deckopt.Runner
	Dispatch func(func())

	ActiveTab  *ui.Signal[NavTab]
	ToastMsg   *ui.Signal[string]
	DBReady    *ui.Signal[bool]
	AudioMuted *ui.Signal[bool]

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

	// Host Room Modal
	HostOpen      *ui.Signal[bool]
	HostMode      *ui.Signal[string]
	HostRule      *ui.Signal[string]
	HostLP        *ui.Signal[string]
	HostHand      *ui.Signal[string]
	HostDraw      *ui.Signal[string]
	HostTime      *ui.Signal[string]
	HostNoCheck   *ui.Signal[bool]
	HostNoShuffle *ui.Signal[bool]
	HostPass      *ui.Signal[string]

	// Direct IP:Port Connect modal (Vanilla LAN / Custom Server)
	DirectOpen   *ui.Signal[bool]
	DirectHost   *ui.Signal[string]
	DirectPort   *ui.Signal[string]
	DirectPass   *ui.Signal[string]
	DirectCompat *ui.Signal[bool]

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
	SearchSubtype   *ui.Signal[string]
	SearchAttr      *ui.Signal[string]
	SearchRace      *ui.Signal[string]
	SearchLimit     *ui.Signal[string]
	SearchLevel     *ui.Signal[string]
	SearchScale     *ui.Signal[string]
	SearchATKMin    *ui.Signal[string]
	SearchATKMax    *ui.Signal[string]
	SearchDEFMin     *ui.Signal[string]
	SearchDEFMax     *ui.Signal[string]
	SearchLinkMask   *ui.Signal[uint32]
	SearchEffectMask *ui.Signal[uint32]
	EffectFilterOpen *ui.Signal[bool]
	FiltersOpen      *ui.Signal[bool]
	SearchSort       *ui.Signal[string]
	SearchResults    *ui.Signal[[]*data.Card]
	DeckDirty        *ui.Signal[bool]

	// Hand Test Settings Dialog (Vanilla EDOPro parity)
	HandTestOpen      *ui.Signal[bool]
	HandTestHand      *ui.Signal[string]
	HandTestLP        *ui.Signal[string]
	HandTestRule      *ui.Signal[string]
	HandTestNoShuffle *ui.Signal[bool]

	// Deck File Dialogs
	SaveAsOpen     *ui.Signal[bool]
	SaveAsName     *ui.Signal[string]
	RenameOpen     *ui.Signal[bool]
	RenameName     *ui.Signal[string]
	DeleteDeckOpen *ui.Signal[bool]

	// YDKE / Deck Import-Export Dialog
	YDKEOpen     *ui.Signal[bool]
	YDKEInput    *ui.Signal[string]
	YDKESaveName *ui.Signal[string]
	YDKEError    *ui.Signal[string]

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

	// Solo Bot Duel & Puzzles Config
	SoloSubMode      *ui.Signal[string] // "Bot Duel" or "Puzzles"
	SoloPlayerDeck   *ui.Signal[string]
	SoloBotMode      *ui.Signal[string]
	SoloBotDeck      *ui.Signal[string]
	SoloBotArchetype *ui.Signal[string]
	SoloFormat       *ui.Signal[string]
	SoloStartLP      *ui.Signal[string]
	SoloTurnOrder    *ui.Signal[string]
	SoloStatus       *ui.Signal[string]
	Puzzles          *ui.Signal[[]data.PuzzleEntry]
	PuzzleCategories *ui.Signal[[]string]
	PuzzleCategory   *ui.Signal[string]
	PuzzleQuery      *ui.Signal[string]
	SelectedPuzzle   *ui.Signal[*data.PuzzleEntry]

	// Replays
	Replays          *ui.Signal[[]duel.ReplayEntry]
	SelectedReplay   *ui.Signal[string]
	ReplayRenameOpen *ui.Signal[bool]
	ReplayRenameName *ui.Signal[string]

	// Settings & Repositories
	SetNickname       *ui.Signal[string]
	SetLanguage       *ui.Signal[string]
	Languages         *ui.Signal[[]string]
	SetPreferOCG      *ui.Signal[bool]
	SetEnableSound    *ui.Signal[bool]
	SetEnableMusic    *ui.Signal[bool]
	SetSoundVol       *ui.Signal[float64]
	SetMusicVol       *ui.Signal[float64]
	SetVSync          *ui.Signal[bool]
	SetShowFPS        *ui.Signal[bool]
	SetAutoChain      *ui.Signal[bool]
	SetNoCheckDeck    *ui.Signal[bool]
	SetNoShuffle      *ui.Signal[bool]
	SetHidePasscodes  *ui.Signal[bool]
	SetAddCardNames   *ui.Signal[bool]
	SetAutoSaveReplay *ui.Signal[bool]
	SetCustomBG       *ui.Signal[string]
	SetCustomCover    *ui.Signal[string]
	Repos             *ui.Signal[[]data.RepoInfo]
	ReposSyncing      *ui.Signal[bool]

	// BGM Jukebox & Audio Customizer state
	JukeboxOpen   *ui.Signal[bool]
	JukeboxFilter *ui.Signal[string]
	AudioCustTab  *ui.Signal[string]
	AudioRev      *ui.Signal[int]

	// Live FPS tracker (for ShowFPS overlay)
	fpsFrames int
	fpsLast   time.Time
	fpsValue  int

	// Responsive compact-mode sub-view state (<720px)
	DeckMobilePane  *ui.Signal[string] // "deck", "search", "inspect"
	DuelMobileSheet *ui.Signal[bool]
	ReposStatus       *ui.Signal[string]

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

	audioCfg := audio.Config{
		EnableSound: cfg.EnableSound,
		EnableMusic: cfg.EnableMusic,
		SoundVolume: cfg.SoundVolume,
		MusicVolume: cfg.MusicVolume,
	}
	var eng *audio.Engine
	if dispatch == nil {
		eng = audio.NewHeadlessEngine(root, audioCfg)
	} else {
		eng = audio.NewEngine(root, audioCfg)
	}

	a := &App{
		Root:     root,
		Config:   cfg,
		Art:      data.NewArtCache(root, cfg.PreferOCGArt, dispatch),
		Audio:    eng,
		DeckOpt:  deckopt.NewRunner(root),
		Dispatch: dispatch,

		ActiveTab:  ui.NewSignal(TabDeck),
		ToastMsg:   ui.NewSignal(""),
		DBReady:    ui.NewSignal(false),
		AudioMuted: ui.NewSignal(false),

		Servers:         newSliceSignal(servers),
		SelectedServer:  ui.NewSignal(0),
		Rooms:           newSliceSignal(data.SrvProPresets()),
		RoomFilter:      ui.NewSignal(""),
		RoomsLoading:    ui.NewSignal(false),
		CustomRoomPass:  ui.NewSignal("M#"),
		ShowStartedRoom: ui.NewSignal(true),

		HostOpen:      ui.NewSignal(false),
		HostMode:      ui.NewSignal("Match (Bo3)"),
		HostRule:      ui.NewSignal("MR5"),
		HostLP:        ui.NewSignal("8000"),
		HostHand:      ui.NewSignal("5"),
		HostDraw:      ui.NewSignal("1"),
		HostTime:      ui.NewSignal("180"),
		HostNoCheck:   ui.NewSignal(false),
		HostNoShuffle: ui.NewSignal(false),
		HostPass:      ui.NewSignal(""),

		DirectOpen:   ui.NewSignal(false),
		DirectHost:   ui.NewSignal("127.0.0.1"),
		DirectPort:   ui.NewSignal("7911"),
		DirectPass:   ui.NewSignal(""),
		DirectCompat: ui.NewSignal(false),

		DeckNames:       newSliceSignal(deckNames),
		SelectedDeck:    ui.NewSignal(defaultDeck),
		CurrentDeck:     ui.NewSignal(&data.Deck{Name: defaultDeck}),
		DeckVersion:     ui.NewSignal(0),
		BanlistNames:    newSliceSignal([]string{"N/A (Unlimited)"}),
		SelectedBanlist: ui.NewSignal("N/A (Unlimited)"),
		InspectedCard:   ui.NewSignal[*data.Card](nil),
		SearchQuery:     ui.NewSignal(""),
		SearchCategory:  ui.NewSignal("All"),
		SearchSubtype:   ui.NewSignal("All Type"),
		SearchAttr:      ui.NewSignal("All Attr"),
		SearchRace:      ui.NewSignal("All Race"),
		SearchLimit:     ui.NewSignal("All Limit"),
		SearchLevel:     ui.NewSignal(""),
		SearchScale:     ui.NewSignal(""),
		SearchATKMin:    ui.NewSignal(""),
		SearchATKMax:    ui.NewSignal(""),
		SearchDEFMin:      ui.NewSignal(""),
		SearchDEFMax:      ui.NewSignal(""),
		SearchLinkMask:    ui.NewSignal[uint32](0),
		SearchEffectMask:  ui.NewSignal[uint32](0),
		EffectFilterOpen:  ui.NewSignal(false),
		FiltersOpen:       ui.NewSignal(false),
		SearchSort:        ui.NewSignal("Name"),
		SearchResults:     newSliceSignal([]*data.Card{}),
		DeckDirty:         ui.NewSignal(false),
		HandTestOpen:      ui.NewSignal(false),
		HandTestHand:      ui.NewSignal("5"),
		HandTestLP:        ui.NewSignal("8000"),
		HandTestRule:      ui.NewSignal("MR5"),
		HandTestNoShuffle: ui.NewSignal(cfg.NoShuffleDeck),

		SaveAsOpen:     ui.NewSignal(false),
		SaveAsName:     ui.NewSignal(""),
		RenameOpen:     ui.NewSignal(false),
		RenameName:     ui.NewSignal(""),
		DeleteDeckOpen: ui.NewSignal(false),

		YDKEOpen:     ui.NewSignal(false),
		YDKEInput:    ui.NewSignal(""),
		YDKESaveName: ui.NewSignal(""),
		YDKEError:    ui.NewSignal(""),

		DeckAIOpen:      ui.NewSignal(false),
		DeckAIQuery:     ui.NewSignal("Blue-Eyes"),
		DeckAIFormat:    ui.NewSignal("ocg"),
		DeckAIMainSize:  ui.NewSignal("40"),
		DeckAISimHands:  ui.NewSignal("32"),
		DeckAIGA:        ui.NewSignal(true),
		DeckAIRunning:   ui.NewSignal(false),
		DeckAIReport:    ui.NewSignal(""),
		DeckAIArchetype: newSliceSignal([]string{"Blue-Eyes", "Dark Magician", "Sky Striker", "Branded", "Cyber Dragon", "Endymion"}),

		SoloSubMode:      ui.NewSignal("Bot Duel"),
		SoloPlayerDeck:   ui.NewSignal(defaultDeck),
		SoloBotMode:      ui.NewSignal("Deck File"),
		SoloBotDeck:      ui.NewSignal(botDeck),
		SoloBotArchetype: ui.NewSignal("Blue-Eyes"),
		SoloFormat:       ui.NewSignal("ocg"),
		SoloStartLP:      ui.NewSignal("8000"),
		SoloTurnOrder:    ui.NewSignal("Go First"),
		SoloStatus:       ui.NewSignal(""),
		Puzzles:          newSliceSignal([]data.PuzzleEntry{}),
		PuzzleCategories: newSliceSignal([]string{"All"}),
		PuzzleCategory:   ui.NewSignal("All"),
		PuzzleQuery:      ui.NewSignal(""),
		SelectedPuzzle:   ui.NewSignal[*data.PuzzleEntry](nil),

		Replays:          newSliceSignal(duel.ListReplays(root)),
		SelectedReplay:   ui.NewSignal(""),
		ReplayRenameOpen: ui.NewSignal(false),
		ReplayRenameName: ui.NewSignal(""),

		SetNickname:       ui.NewSignal(cfg.Nickname),
		SetLanguage:       ui.NewSignal(cfg.Language),
		Languages:         newSliceSignal(data.ListLanguages(root)),
		SetPreferOCG:      ui.NewSignal(cfg.PreferOCGArt),
		SetEnableSound:    ui.NewSignal(cfg.EnableSound),
		SetEnableMusic:    ui.NewSignal(cfg.EnableMusic),
		SetSoundVol:       ui.NewSignal(cfg.SoundVolume),
		SetMusicVol:       ui.NewSignal(cfg.MusicVolume),
		SetVSync:          ui.NewSignal(cfg.VSync),
		SetShowFPS:        ui.NewSignal(cfg.ShowFPS),
		SetAutoChain:      ui.NewSignal(cfg.AutoChain),
		SetNoCheckDeck:    ui.NewSignal(cfg.NoCheckDeck),
		SetNoShuffle:      ui.NewSignal(cfg.NoShuffleDeck),
		SetHidePasscodes:  ui.NewSignal(cfg.HidePasscodes),
		SetAddCardNames:   ui.NewSignal(cfg.AddCardNames),
		SetAutoSaveReplay: ui.NewSignal(cfg.AutoSaveReplay),
		SetCustomBG:       ui.NewSignal(cfg.CustomBG),
		SetCustomCover:    ui.NewSignal(cfg.CustomCover),
		Repos:             newSliceSignal(data.LoadRepos(root)),
		ReposSyncing:      ui.NewSignal(false),
		ReposStatus:       ui.NewSignal(""),

		JukeboxOpen:   ui.NewSignal(false),
		JukeboxFilter: ui.NewSignal(""),
		AudioCustTab:  ui.NewSignal("bgm"),
		AudioRev:      ui.NewSignal(0),
		fpsLast:       time.Now(),

		DeckMobilePane:  ui.NewSignal("deck"),
		DuelMobileSheet: ui.NewSignal(false),

		DuelActive:  ui.NewSignal(false),
		DuelSummary: ui.NewSignal(""),
	}
	if cfg.CustomBG != "" {
		a.Art.SetCustomBackground(cfg.CustomBG)
	}
	if cfg.CustomCover != "" {
		a.Art.SetCustomCardBack(cfg.CustomCover)
	}

	if defaultDeck != "" {
		a.loadDeckByName(defaultDeck)
	}
	if dispatch != nil && a.Audio != nil {
		a.Audio.PlayBGM(audio.BGMDeck)
	}
	return a
}

// isCompact reports whether the active window width is in narrow/mobile layout (<720px).
func (a *App) isCompact() bool {
	return ui.Current().Size().Get().Width < 720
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
	db, err := data.LoadCardDBWithLang(a.Root, a.SetLanguage.Get())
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
	a.RefreshPuzzles()
	a.RefreshReplays()
	a.Repos.Set(data.LoadRepos(a.Root))
	srvs := a.Servers.Get()
	for i := range srvs {
		srvs[i].Online = true
		srvs[i].PingMs = 38 + i*29
	}
	a.Servers.Set(srvs)
}

func (a *App) StartAsync() {
	go func() {
		db, err := data.LoadCardDBWithLang(a.Root, a.Config.Language)
		if err != nil || db == nil {
			return
		}
		a.mu.Lock()
		a.DB = db
		a.mu.Unlock()

		arches := a.DeckOpt.ListMergedArchetypes(db, a.DeckAIFormat.Get())
		puzzles := data.ListPuzzles(a.Root)
		replays := duel.ListReplays(a.Root)
		repos := data.LoadRepos(a.Root)
		a.uiDo(func() {
			a.applyLoadedDB(db)
			if len(arches) > 0 {
				a.DeckAIArchetype.Set(arches)
			}
			a.applyPuzzles(puzzles)
			a.Replays.Set(replays)
			a.Repos.Set(repos)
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

// ReloadDBAsync reloads cards.cdb, banlists, and language packs in the background (after repo sync or language switch).
func (a *App) ReloadDBAsync(lang string) {
	go func() {
		db, err := data.LoadCardDBWithLang(a.Root, lang)
		if err != nil || db == nil {
			return
		}
		a.mu.Lock()
		a.DB = db
		a.mu.Unlock()
		puzzles := data.ListPuzzles(a.Root)
		a.uiDo(func() {
			a.applyLoadedDB(db)
			a.applyPuzzles(puzzles)
			a.ShowToast(fmt.Sprintf("Loaded %d cards (%s)", len(db.Cards), lang))
		})
	}()
}

func (a *App) RefreshPuzzles() {
	a.applyPuzzles(data.ListPuzzles(a.Root))
}

func (a *App) applyPuzzles(list []data.PuzzleEntry) {
	a.Puzzles.Set(list)
	cats := []string{"All"}
	seen := map[string]bool{"All": true}
	for _, p := range list {
		if !seen[p.Category] {
			seen[p.Category] = true
			cats = append(cats, p.Category)
		}
	}
	a.PuzzleCategories.Set(cats)
	if a.SelectedPuzzle.Get() == nil && len(list) > 0 {
		first := list[0]
		a.SelectedPuzzle.Set(&first)
	}
}

func (a *App) RefreshReplays() {
	list := duel.ListReplays(a.Root)
	a.Replays.Set(list)
	if a.SelectedReplay.Get() == "" && len(list) > 0 {
		a.SelectedReplay.Set(list[0].Path)
	}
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
	parseOptInt := func(raw string) int {
		s := strings.TrimSpace(raw)
		if s == "" {
			return -1
		}
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 {
			return -1
		}
		return v
	}
	cat := a.SearchCategory.Get()
	if sub := a.SearchSubtype.Get(); sub != "" && sub != "All" && sub != "All Type" {
		cat = sub
	}
	attr := a.SearchAttr.Get()
	if attr == "All Attr" {
		attr = "All"
	}
	race := a.SearchRace.Get()
	if race == "All Race" {
		race = "All"
	}
	limOnly := -1
	switch a.SearchLimit.Get() {
	case "Forbidden":
		limOnly = 0
	case "Limited":
		limOnly = 1
	case "Semi-Limited":
		limOnly = 2
	case "Unlimited":
		limOnly = 3
	}
	res := db.Filter(data.SearchFilter{
		Query:     a.SearchQuery.Get(),
		Category:  cat,
		Attribute: attr,
		Race:      race,
		Level:     parseOptInt(a.SearchLevel.Get()),
		Scale:     parseOptInt(a.SearchScale.Get()),
		ATKMin:    parseOptInt(a.SearchATKMin.Get()),
		ATKMax:    parseOptInt(a.SearchATKMax.Get()),
		DEFMin:    parseOptInt(a.SearchDEFMin.Get()),
		DEFMax:    parseOptInt(a.SearchDEFMax.Get()),
		SortBy:      a.SearchSort.Get(),
		Banlist:     db.BanlistByName(a.SelectedBanlist.Get()),
		LimitOnly:   limOnly,
		LinkMarkers: a.SearchLinkMask.Get(),
		EffectMask:  a.SearchEffectMask.Get(),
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

// SwitchTab changes screens, enforcing the active-duel navigation lock and updating contextual BGM.
func (a *App) SwitchTab(tab NavTab) {
	if a.DuelActive.Get() && tab != TabDuel {
		a.ShowToast("Duel in progress — surrender to leave")
		return
	}
	a.ActiveTab.Set(tab)
	a.syncTabBGM(tab)
}

func (a *App) syncTabBGM(tab NavTab) {
	if a.Audio == nil {
		return
	}
	switch tab {
	case TabDeck:
		a.Audio.PlayBGM(audio.BGMDeck)
	case TabDuel:
		a.Audio.PlayBGM(audio.BGMDuel)
	default:
		a.Audio.PlayBGM(audio.BGMMenu)
	}
}

func (a *App) ToggleMute() {
	muted := !a.AudioMuted.Get()
	a.AudioMuted.Set(muted)
	if a.Audio != nil {
		a.Audio.SetMuted(muted)
	}
}

func (a *App) LaunchDuel(cfg DuelLaunchConfig) {
	// Lock navigation during live Solo/Online duels; Hand Test, Puzzles, and Replays remain cleanly exitable.
	lockNav := cfg.Mode == "solo" || cfg.Mode == "online"
	a.DuelActive.Set(lockNav)
	a.ActiveTab.Set(TabDuel)
	if a.Audio != nil {
		a.Audio.PlayBGM(audio.BGMDuel)
	}
	if a.OnLaunchDuel != nil {
		a.OnLaunchDuel(cfg)
	}
}

// View renders the Yu-Gi-Oh! native GPU shell. During an active duel, navigation is locked
// and the top bar hides so the Duel Arena commands 100% of the window.
func (a *App) View() {
	ui.Current().SetTheme(theme.NordicTheme())

	// Live audio settings effect: volume sliders and mute switches take effect instantly.
	ui.Effect(func() {
		enS := a.SetEnableSound.Get()
		enM := a.SetEnableMusic.Get()
		volS := a.SetSoundVol.Get()
		volM := a.SetMusicVol.Get()
		muted := a.AudioMuted.Get()
		if a.Audio != nil {
			a.Audio.ApplySettings(enS, enM, volS, volM)
			a.Audio.SetMuted(muted)
		}
	})

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(theme.ColorCanvas),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Gap(0),
		).Children(func() {
			// Lock navigation during an active duel by hiding the top tab bar completely.
			ui.Dynamic(func() {
				if a.ActiveTab.Get() == TabDuel && (a.DuelActive.Get() || a.DuelViewFunc != nil) {
					return
				}
				a.renderTopBar()
			})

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
					case TabReplays:
						a.renderReplays()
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
		a.renderYDKEModal()
		a.renderSaveAsModal()
		a.renderRenameDeckModal()
		a.renderDeleteDeckModal()
		a.renderHandTestSettingsModal()
		a.renderEffectFilterModal()
		a.renderHostRoomModal()
		a.renderDirectConnectModal()
		a.renderReplayRenameModal()
		a.renderJukeboxModal()
		a.renderToast()
		a.renderFPSOverlay()
	})
}

func (a *App) renderTopBar() {
	ui.Dynamic(func() {
		compact := a.isCompact()
		if compact {
			// Two-tier flat mobile header (390px): Row 1 brand + utility icons, Row 2 full-width nav strip
			ui.Column().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Background(theme.ColorSurface),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.ColorBorder),
				s.Gap(0),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(40),
					s.Padding(0, theme.Sp3),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(20), s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
							theme.PaintMillenniumEmblem(p, r)
						})
						ui.Text("EDOPROMOD").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
						a.renderUtilityIcon(theme.IconMusic, theme.ColorAccent, func() {
							a.JukeboxOpen.Set(!a.JukeboxOpen.Get())
						})
						ui.Dynamic(func() {
							ic := theme.IconVolume
							col := theme.ColorAccent
							if a.AudioMuted.Get() {
								ic = theme.IconMuted
								col = theme.InkMuted
							}
							a.renderUtilityIcon(ic, col, func() { a.ToggleMute() })
						})
						ui.Dynamic(func() {
							col := theme.InkSecondary
							if a.ActiveTab.Get() == TabSettings {
								col = theme.ColorAccent
							}
							a.renderUtilityIcon(theme.IconSettings, col, func() { a.SwitchTab(TabSettings) })
						})
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Gap(0)).Children(func() {
					a.compactNavTab(TabServers, "Servers")
					a.compactNavTab(TabSolo, "Solo")
					a.compactNavTab(TabDeck, "Decks")
					a.compactNavTab(TabReplays, "Replays")
				})
			})
			return
		}

		// Desktop single-row 48px flat header
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(48),
			s.Shrink(0),
			s.Background(theme.ColorSurface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(0, theme.Sp4),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1), s.Height(s.Fill)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Padding(0, theme.Sp4, 0, 0)).Children(func() {
					ui.Box().Style(s.Width(20), s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
						theme.PaintMillenniumEmblem(p, r)
					})
					ui.Text("EDOPROMOD").Style(
						s.FontSize(theme.TypeMD),
						s.FontWeight(s.Bold),
						s.TextColor(theme.ColorAccent),
					)
				})
				a.topTab(TabServers, "Servers")
				a.topTab(TabSolo, "Solo")
				a.topTab(TabDeck, "Decks")
				a.topTab(TabReplays, "Replays")
				ui.Dynamic(func() {
					if a.DuelActive.Get() || a.ActiveTab.Get() == TabDuel {
						a.topTab(TabDuel, "Duel")
					}
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Height(s.Fill)).Children(func() {
				ui.Box().Style(
					s.Padding(theme.Sp1, theme.Sp2),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.ColorBorder)),
				).OnClick(func() {
					a.JukeboxOpen.Set(!a.JukeboxOpen.Get())
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
						ui.Icon(theme.IconMusic).Style(s.Width(16), s.Height(16), s.TextColor(theme.ColorAccent))
						ui.Text("Jukebox").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
					})
				})
				ui.Dynamic(func() {
					ic := theme.IconVolume
					col := theme.ColorAccent
					if a.AudioMuted.Get() {
						ic = theme.IconMuted
						col = theme.InkMuted
					}
					a.renderUtilityIcon(ic, col, func() { a.ToggleMute() })
				})
				a.topTab(TabSettings, "Settings")
			})
		})
	})
}

func (a *App) renderUtilityIcon(icon *ui.SVG, col s.Color, onClick func()) {
	ui.Box().Style(
		s.Padding(theme.Sp1, theme.Sp2),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.ColorBorder)),
	).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(col))
	})
}

func (a *App) compactNavTab(tab NavTab, label string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		fg := theme.InkMuted
		borderB := theme.ColorSurface
		weight := s.Medium
		if active {
			fg = theme.ColorAccent
			borderB = theme.ColorAccent
			weight = s.Semibold
		}
		ui.Box().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(0, 0, 2, 0),
			s.BorderColor(borderB),
			s.Cursor(s.CursorPointer),
		).OnClick(func() {
			a.SwitchTab(tab)
		}).Children(func() {
			ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(weight), s.TextColor(fg), s.SingleLine(true))
		})
	})
}

func (a *App) topTab(tab NavTab, label string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		fg := theme.InkMuted
		borderB := theme.ColorSurface
		weight := s.Medium
		if active {
			fg = theme.ColorAccent
			borderB = theme.ColorAccent
			weight = s.Semibold
		}
		ui.Box().Style(
			s.Height(s.Fill),
			s.Padding(0, theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(0, 0, 2, 0),
			s.BorderColor(borderB),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.AccentSubtle)),
		).OnClick(func() {
			a.SwitchTab(tab)
		}).Children(func() {
			ui.Text(label).Style(
				s.FontSize(theme.TypeMD),
				s.FontWeight(weight),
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
			s.Right(theme.Sp4),
			s.Bottom(theme.Sp4),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorAccent),
			s.Radius(6),
			s.Padding(theme.Sp2, theme.Sp3),
		).Children(func() {
			ui.Text(msg).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccent))
		})
	})
}

func (a *App) renderFPSOverlay() {
	ui.Dynamic(func() {
		if !a.SetShowFPS.Get() || a.isCompact() {
			return
		}
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Right(theme.Sp2),
			s.Bottom(theme.Sp1),
			s.Width(64),
			s.Height(20),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			if now.IsZero() {
				now = time.Now()
			}
			a.fpsFrames++
			elapsed := now.Sub(a.fpsLast)
			if elapsed >= 500*time.Millisecond {
				if elapsed > 0 {
					a.fpsValue = int(float64(a.fpsFrames)/elapsed.Seconds() + 0.5)
				}
				a.fpsFrames = 0
				a.fpsLast = now
			}
			lbl := "FPS: 60"
			if a.fpsValue > 0 {
				lbl = fmt.Sprintf("FPS: %d", a.fpsValue)
			}
			p.Fill(r, theme.ColorSurface, 4)
			l := p.ShapeText(lbl, s.Of(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold)), 0)
			p.Text(l, r.X+(r.W-l.Width)*0.5, r.Y+(r.H-l.Height)*0.5, theme.InkMuted)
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
			ui.PrimaryButton("Solo Duel").OnClick(func() { a.SwitchTab(TabSolo) })
			ui.Button("Servers").OnClick(func() { a.SwitchTab(TabServers) })
		})
	})
}

func newSliceSignal[T any](v []T) *ui.Signal[[]T] {
	return ui.NewSignalFunc(v, func(_, _ []T) bool { return false })
}
