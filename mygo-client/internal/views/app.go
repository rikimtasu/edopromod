package views

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type NavTab string

const (
	TabHome     NavTab = "home"
	TabServers  NavTab = "servers"
	TabSolo     NavTab = "solo"
	TabDeck     NavTab = "deck"
	TabReplays  NavTab = "replays"
	TabDuel     NavTab = "duel"
	TabSettings NavTab = "settings"
)

// DuelLaunchConfig describes a native duel session (Solo Bot, Online/SrvPro, Hand Test, Puzzle, or Replay).
type DuelLaunchConfig struct {
	OpenComboSolver      bool
	Mode                 string // "solo", "online", "handtest", "puzzle", "replay"
	Title                string
	Host                 string
	Port                 int
	GameID               uint32 // EDOPro roomid when joining an existing EDOPro room
	Pass                 string
	IsSrvPro             bool
	SrvProVersion        uint16
	CreateRoom           *data.RoomPreset
	QuickMatch           *data.MatchmakingRequest
	LocalRoom            *duel.HostedRoomOptions
	PlayerName           string
	PlayerDeck           *data.Deck
	BotMode              string // "deck" or "autobuild"
	BotDeck              *data.Deck
	BotDeckPath          string
	BotArchetype         string
	RandomOpponent       bool   // Solo: roll a random opponent deck/rival on each start & Play Again
	BotEngine            string // "edopbot" or "builtin"
	BotThinkMs           int
	BotStyle             string
	BotExplain           bool
	SoloWins             [2]int
	soloMatchStart       *DuelLaunchConfig // restore original lists and practice options on Play Again
	Format               string
	Banlist              *data.Banlist
	StartLP              int
	StartHand            int
	MasterRule           string
	GoFirstMode          string // "rps", "first", "second"
	NoShuffle            bool
	PaceOverride         string        // Optional session-only pace override (e.g. duel.DuelPaceTurbo for Hand Test)
	Core                 duel.CoreKind // empty local requests use the selected Solo core
	PlayerStartingHand   []uint32      // Practice: guaranteed opening hand cards for player
	OpponentStartingHand []uint32      // Practice: guaranteed opening hand cards for opponent
	InjectOpponentHand   bool          // Practice: inject missing handtrap staples into opponent's top-of-deck
	PeekOpponentHand     bool          // Practice: start with visual opponent hand peek
	TakeOverOpponent     bool          // Practice: start with manual opponent takeover
	DualControl          bool          // Practice: 左右互搏 (control both P1 and P2)
	PassOnlyWall         bool          // Practice: 木桩 (passive pass-only opponent)
	CPUvsCPU             bool          // Solo: watch CPU vs CPU (EDOPBot vs EDOPBot)
	CasualAI             bool          // Staple-Trimmed Casual AI
	TowerFloor           int           // >0 when challenging a PvE Tower floor
	Puzzle               data.PuzzleEntry
	ReplayPath           string
	ReplayPreview        *duel.ReplayFile
	ReplaySeekPkt        int // optional initial packet index when opening a replay from Roadmap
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
	SyncBanner *ui.Signal[string]
	DBReady    *ui.Signal[bool]
	AudioMuted *ui.Signal[bool]

	DisplayFullscreen *ui.Signal[bool]
	DisplayResolution *ui.Signal[string]
	DisplayModes      []string
	ApplyDisplay      func(fullscreen bool, resolution string) error
	Exit              func()

	mu        sync.RWMutex
	DB        *data.CardDB
	YGOProDB  *data.CardDB
	ygoLang   string
	dbRequest uint64

	// Servers & Rooms
	Servers           *ui.Signal[[]data.ServerConfig]
	SelectedServer    *ui.Signal[int]
	OnlineCore        *ui.Signal[string]
	Rooms             *ui.Signal[[]data.RoomInfo]
	RoomFilter        *ui.Signal[string]
	RoomAllowedFilter *ui.Signal[string]
	RoomBanlistFilter *ui.Signal[string]
	RoomRelayOnly     *ui.Signal[bool]
	RoomsLoading      *ui.Signal[bool]
	RoomSource        *ui.Signal[string]
	RoomError         *ui.Signal[string]
	RoomFiltersOpen   *ui.Signal[bool]
	roomRequest       uint64
	cancelRooms       context.CancelFunc
	roomCache         map[string]cachedRoomList
	CustomRoomPass    *ui.Signal[string]
	ShowStartedRoom   *ui.Signal[bool]
	ShowLockedRoom    *ui.Signal[bool]

	// Quick Matchmaking (Server selection + Ping range + Auto-Ready)
	QuickMatchFormat    *ui.Signal[string]
	QuickMatchMode      *ui.Signal[string]
	QuickMatchServer    *ui.Signal[string]
	QuickMatchMaxPing   *ui.Signal[int]
	QuickMatchSearching *ui.Signal[bool]
	QuickMatchStatus    *ui.Signal[string]
	cancelQuickMatch    context.CancelFunc
	quickMatchSeq       uint64
	LockedRoomOpen      *ui.Signal[bool]
	LockedRoomPass      *ui.Signal[string]
	LockedRoomTarget    *ui.Signal[*data.RoomInfo]

	// Host Room Modal
	HostOpen           *ui.Signal[bool]
	HostTarget         *ui.Signal[string]
	LocalRoomBanlist   *ui.Signal[string]
	LocalRoomMode      *ui.Signal[string]
	HostTab            *ui.Signal[string]
	HostPresets        *ui.Signal[[]data.RoomPreset]
	HostPresetName     *ui.Signal[string]
	HostBanlist        *ui.Signal[string]
	HostAllowedCards   *ui.Signal[string]
	HostMode           *ui.Signal[string]
	lastHostMode       string
	HostRule           *ui.Signal[string]
	lastHostRule       string
	HostLP             *ui.Signal[string]
	HostHand           *ui.Signal[string]
	HostDraw           *ui.Signal[string]
	HostTime           *ui.Signal[string]
	HostTeam1          *ui.Signal[string]
	HostTeam2          *ui.Signal[string]
	HostBestOf         *ui.Signal[string]
	HostRelay          *ui.Signal[bool]
	HostTCGSegoc       *ui.Signal[bool]
	HostNoCheck        *ui.Signal[bool]
	HostNoCheckSize    *ui.Signal[bool]
	HostNoShuffle      *ui.Signal[bool]
	HostMainMin        *ui.Signal[string]
	HostMainMax        *ui.Signal[string]
	HostExtraMin       *ui.Signal[string]
	HostExtraMax       *ui.Signal[string]
	HostSideMin        *ui.Signal[string]
	HostSideMax        *ui.Signal[string]
	HostNotes          *ui.Signal[string]
	HostPass           *ui.Signal[string]
	HostPort           *ui.Signal[string]
	HostCustomFlags    *ui.Signal[uint64]
	HostForbiddenTypes *ui.Signal[uint32]
	HostExtraRules     *ui.Signal[uint16]
	HostExtraRulesOpen *ui.Signal[bool]

	// Direct IP:Port Connect modal (Vanilla LAN / Custom Server)
	DirectOpen         *ui.Signal[bool]
	DirectHost         *ui.Signal[string]
	DirectStore        *ui.Signal[data.DirectServerStore]
	DirectBookmarkName *ui.Signal[string]
	DirectPort         *ui.Signal[string]
	DirectPass         *ui.Signal[string]
	DirectCompat       *ui.Signal[bool]

	// Deck Studio
	DeckNames            *ui.Signal[[]string]
	SelectedDeck         *ui.Signal[string]
	CurrentDeck          *ui.Signal[*data.Deck]
	deckSwitchOpen       *ui.Signal[bool]
	pendingDeckName      string
	DeckVersion          *ui.Signal[int]
	BanlistNames         *ui.Signal[[]string]
	SelectedBanlist      *ui.Signal[string]
	InspectedCard        *ui.Signal[*data.Card]
	InspectorPSCT        *ui.Signal[bool]
	DeckCanUndo          *ui.Signal[bool]
	DeckCanRedo          *ui.Signal[bool]
	deckUndoStack        []deckSnapshot
	deckRedoStack        []deckSnapshot
	OddsOpen             *ui.Signal[bool]
	OddsSubTab           *ui.Signal[string]
	ComboExprInput       *ui.Signal[string]
	ComboOptTarget       *ui.Signal[int]
	ComboOptDraw         *ui.Signal[int]
	ComboOptResult       *ui.Signal[*data.RatioOptimizeReport]
	OppHTDeckSize        *ui.Signal[int]
	OppHTHandSize        *ui.Signal[int]
	OppHTCounts          *ui.Signal[map[string]int]
	OppHTChokes          *ui.Signal[map[string]bool]
	ReasoningMonOverride *ui.Signal[int]
	OddsCustomCopies     *ui.Signal[int]
	OddsCustomMin        *ui.Signal[int]
	ComboStarterCopies   *ui.Signal[int]
	ComboStarterMin      *ui.Signal[int]
	ComboExtenderCopies  *ui.Signal[int]
	ComboExtenderMin     *ui.Signal[int]
	ComboHandtrapCopies  *ui.Signal[int]
	ComboHandtrapMin     *ui.Signal[int]
	ComboGarnetCopies    *ui.Signal[int]
	ComboGarnetMax       *ui.Signal[int]
	OddsSampleHand       *ui.Signal[[]uint32]
	oddsSampleDeck       []uint32
	DeckRolesVersion     *ui.Signal[int]
	ShortcutsOpen        *ui.Signal[bool]
	NotesOpen            *ui.Signal[bool]
	NotesDeckName        *ui.Signal[string]
	NotesGeneral         *ui.Signal[string]
	NotesMatchups        *ui.Signal[[]data.MatchupNote]
	NoteNewOpp           *ui.Signal[string]
	NoteNewFirst         *ui.Signal[string]
	NoteNewSecond        *ui.Signal[string]
	NoteNewSideIn        *ui.Signal[string]
	NoteNewSideOut       *ui.Signal[string]
	NoteNewSideInCards   *ui.Signal[[]uint32]
	NoteNewSideOutCards  *ui.Signal[[]uint32]
	HistoryDeckFilter    *ui.Signal[string]
	DiffOpen             *ui.Signal[bool]
	DiffTargetDeck       *ui.Signal[string]
	BanlistDiffOpen      *ui.Signal[bool]
	BanlistDiffOld       *ui.Signal[string]
	BanlistDiffNew       *ui.Signal[string]
	BanlistDiffQuery     *ui.Signal[string]
	BanlistDiffOnlyDeck  *ui.Signal[bool]
	Keybinds             *ui.Signal[*data.KeybindStore]
	KeybindEditing       *ui.Signal[string]
	KeybindEditCtrl      *ui.Signal[bool]
	KeybindEditShift     *ui.Signal[bool]
	KeybindEditAlt       *ui.Signal[bool]
	KeybindEditKey       *ui.Signal[string]
	SnapshotsOpen        *ui.Signal[bool]
	DeckSnapshots        *ui.Signal[[]data.DeckSnapshot]
	SelectedSnapPath     *ui.Signal[string]
	SnapLabelInput       *ui.Signal[string]
	DeckOrganizer        *ui.Signal[*data.DeckOrganizer]
	DeckOrgOpen          *ui.Signal[bool]
	DeckOrgFolder        *ui.Signal[string]
	DeckOrgTag           *ui.Signal[string]
	DeckOrgQuery         *ui.Signal[string]
	DeckOrgPinnedOnly    *ui.Signal[bool]
	DeckOrgNewFolder     *ui.Signal[string]
	DeckOrgNewTag        *ui.Signal[string]
	DeckOrgEditDeck      *ui.Signal[string]
	FavoriteCards        *ui.Signal[map[uint32]bool]
	SearchFavOnly        *ui.Signal[bool]
	ActiveSearchPreset   *ui.Signal[string]
	SearchQuery          *ui.Signal[string]
	SearchCategory       *ui.Signal[string]
	SearchSubtype        *ui.Signal[string]
	SearchAttr           *ui.Signal[string]
	SearchRace           *ui.Signal[string]
	SearchLimit          *ui.Signal[string]
	SearchLevel          *ui.Signal[string]
	SearchScale          *ui.Signal[string]
	SearchATKMin         *ui.Signal[string]
	SearchATKMax         *ui.Signal[string]
	SearchDEFMin         *ui.Signal[string]
	SearchDEFMax         *ui.Signal[string]
	SearchLinkMask       *ui.Signal[uint32]
	SearchEffectMask     *ui.Signal[uint32]
	EffectFilterOpen     *ui.Signal[bool]
	FiltersOpen          *ui.Signal[bool]
	DeckToolsOpen        *ui.Signal[bool]
	InspectorDossierOpen *ui.Signal[bool]
	SearchSort           *ui.Signal[string]
	SearchResults        *ui.Signal[[]*data.Card]
	SearchGridRows       *ui.Signal[[][]*data.Card]
	DeckDirty            *ui.Signal[bool]

	// Hand Test Settings Dialog (Vanilla EDOPro parity + Custom Starting Hand)
	HandTestOpen        *ui.Signal[bool]
	HandTestHand        *ui.Signal[string]
	HandTestLP          *ui.Signal[string]
	HandTestRule        *ui.Signal[string]
	HandTestNoShuffle   *ui.Signal[bool]
	HandTestTurbo       *ui.Signal[bool]
	HandTestAutoOpp     *ui.Signal[bool]
	HandTestStartFilter *ui.Signal[string]
	HandTestStartHand   *ui.Signal[[]uint32]
	HandTestOppHand     *ui.Signal[[]uint32]

	// Deck File Dialogs
	SaveAsOpen     *ui.Signal[bool]
	SaveAsName     *ui.Signal[string]
	RenameOpen     *ui.Signal[bool]
	RenameName     *ui.Signal[string]
	DeleteDeckOpen *ui.Signal[bool]

	// YDKE / Deck Import-Export Dialog
	YDKEOpen         *ui.Signal[bool]
	DeckExportFormat *ui.Signal[string]
	YDKEInput        *ui.Signal[string]
	YDKESaveName     *ui.Signal[string]
	YDKEError        *ui.Signal[string]

	// Deck AI Dialog
	DeckAIOpen      *ui.Signal[bool]
	DeckAIQuery     *ui.Signal[string]
	DeckAICombo     *ui.Signal[[]string]
	DeckAIFormat    *ui.Signal[string]
	DeckAIMainSize  *ui.Signal[string]
	DeckAISideSize  *ui.Signal[string]
	DeckAISimHands  *ui.Signal[string]
	DeckAIOppHTRate *ui.Signal[string]
	DeckAIGA        *ui.Signal[bool]
	DeckAIRunning   *ui.Signal[bool]
	DeckAIReport    *ui.Signal[string]
	DeckAIArchetype *ui.Signal[[]string]

	// Solo Bot Duel & Puzzles Config
	SoloSubMode         *ui.Signal[string] // "Bot Duel" or "Puzzles"
	SoloCore            *ui.Signal[string]
	SoloBanlist         *ui.Signal[string]
	SoloPlayerDeck      *ui.Signal[string]
	SoloBotEngine       *ui.Signal[string] // "EDOPBot" or "Built-in AI"
	SoloBotDifficulty   *ui.Signal[string]
	SoloBotStyle        *ui.Signal[string]
	SoloBotExplain      *ui.Signal[bool]
	SoloBotMode         *ui.Signal[string]
	SoloBotDeck         *ui.Signal[string]
	SoloBotArchetype    *ui.Signal[string]
	SoloMetaRival       *ui.Signal[string]
	SoloFormat          *ui.Signal[string]
	SoloStartLP         *ui.Signal[string]
	SoloStartHand       *ui.Signal[string]
	SoloTurnOrder       *ui.Signal[string]
	SoloCustomHandsOpen *ui.Signal[bool]
	SoloPlayerStartHand *ui.Signal[[]uint32]
	SoloBotStartHand    *ui.Signal[[]uint32]
	SoloInjectOppHand   *ui.Signal[bool]
	SoloPeekOppHand     *ui.Signal[bool]
	SoloTakeOverOpp     *ui.Signal[bool]
	SoloStatus          *ui.Signal[string]
	soloBuild           *ui.Signal[*soloBuildJob]
	soloApproved        *soloApprovedDeck
	Puzzles             *ui.Signal[[]data.PuzzleEntry]
	PuzzleCategories    *ui.Signal[[]string]
	PuzzleCategory      *ui.Signal[string]
	PuzzleQuery         *ui.Signal[string]
	SelectedPuzzle      *ui.Signal[*data.PuzzleEntry]
	SolvedPuzzles       *ui.Signal[map[string]bool]
	HideSolvedPuzzles   *ui.Signal[bool]

	// Replays, Match History & Video Export
	Replays          *ui.Signal[[]duel.ReplayEntry]
	ReplaysSubTab    *ui.Signal[string] // "replays" or "history"
	SelectedReplay   *ui.Signal[string]
	ReplayRenameOpen *ui.Signal[bool]
	ReplayRenameName *ui.Signal[string]
	ReplayMeta       *ui.Signal[*data.ReplayMetaStore]
	ReplayQuery      *ui.Signal[string]
	ReplayStarOnly   *ui.Signal[bool]
	ReplayTagFilter  *ui.Signal[string]
	ReplayNewTag     *ui.Signal[string]
	MatchHistory     *ui.Signal[[]data.MatchRecord]
	VideoExportOpen  *ui.Signal[bool]
	VideoContainer   *ui.Signal[string] // "mp4" or "mkv"
	VideoCodec       *ui.Signal[string] // "x264", "hevc", "svt-av1-essential"
	VideoRes         *ui.Signal[string] // "720p" or "1080p"
	VideoFPS         *ui.Signal[string] // "30" or "60"
	VideoQuality     *ui.Signal[string] // "fast", "balanced", "high"
	VideoExporting   *ui.Signal[bool]
	VideoProgress    *ui.Signal[string]
	VideoProgressPct *ui.Signal[float64]

	// Settings & Repositories
	SetNickname            *ui.Signal[string]
	SetUILang              *ui.Signal[string]
	SetLanguage            *ui.Signal[string]
	Languages              *ui.Signal[[]string]
	SetPreferOCG           *ui.Signal[bool]
	SetCardArtStyle        *ui.Signal[string]
	SetCardArtQuality      *ui.Signal[string]
	ArtDownloadRunning     *ui.Signal[bool]
	ArtDownloadStatus      *ui.Signal[string]
	ArtDownloadScope       *ui.Signal[string]
	ArtDownloadedCount     *ui.Signal[int]
	artDownloadMu          sync.Mutex
	artDownloadCancel      context.CancelFunc
	SetEnableSound         *ui.Signal[bool]
	SetEnableMusic         *ui.Signal[bool]
	SetSoundVol            *ui.Signal[float64]
	SetMusicVol            *ui.Signal[float64]
	SetVSync               *ui.Signal[bool]
	SetShowFPS             *ui.Signal[bool]
	SetAutoChain           *ui.Signal[bool]
	SetNoCheckDeck         *ui.Signal[bool]
	SetNoShuffle           *ui.Signal[bool]
	SetHidePasscodes       *ui.Signal[bool]
	SetAddCardNames        *ui.Signal[bool]
	SetAutoSaveReplay      *ui.Signal[bool]
	SetAutoSaveReplayLimit *ui.Signal[string]
	SetReplaySaveFormat    *ui.Signal[string]
	onReplaySettingsChange func()
	SetAutoUpdateBot       *ui.Signal[bool]
	SetField3D             *ui.Signal[bool]
	SetDuelLayout          *ui.Signal[string]
	SetFanHands            *ui.Signal[bool]
	SetShowFieldIcons      *ui.Signal[bool]
	SetFieldSpellBackdrop  *ui.Signal[bool]
	SetDuelPace            *ui.Signal[string]
	SetCustomBG            *ui.Signal[string]
	SetCustomCover         *ui.Signal[string]
	SetCustomCoverP2       *ui.Signal[string]
	SetCustomPlaymat       *ui.Signal[string]
	SetCustomPlaymatP2     *ui.Signal[string]
	SetActiveAssetPack     *ui.Signal[string]
	PackImportPath         *ui.Signal[string]
	PackImportStatus       *ui.Signal[string]
	LegacyImportPath       *ui.Signal[string]
	LegacyImportStatus     *ui.Signal[string]
	LegacyImportDecks      *ui.Signal[bool]
	LegacyImportReplays    *ui.Signal[bool]
	PackImportSFX          *ui.Signal[bool]
	PackImportBGM          *ui.Signal[bool]
	PackImportFields       *ui.Signal[bool]
	PackImportSleeves      *ui.Signal[bool]
	PackImportCutIns       *ui.Signal[bool]
	AssetPacksVersion      *ui.Signal[int]
	SetPlayerAvatar        *ui.Signal[string]
	// EDOPro Quick Settings: Client
	SetShowScopeLabels    *ui.Signal[bool]
	SetHideArchetypes     *ui.Signal[bool]
	SetFilterBotsByMR     *ui.Signal[bool]
	SetUIScale            *ui.Signal[string]
	SetHideHandsInReplays *ui.Signal[bool]
	SetHideNamesInReplays *ui.Signal[bool]
	activeReplayMode      bool
	SetIgnoreDeckLimits   *ui.Signal[bool]
	SetNoCheckUpdates     *ui.Signal[bool]
	SetConfirmClearDeck   *ui.Signal[bool]
	DeckClearConfirmOpen  *ui.Signal[bool]
	// EDOPro Quick Settings: Duel
	SetMuteOpponents         *ui.Signal[bool]
	SetMuteSpectators        *ui.Signal[bool]
	SetQuickAnimations       *ui.Signal[bool]
	SetNoAnimations          *ui.Signal[bool]
	SetTopdownField          *ui.Signal[bool]
	SetKeepFieldAspect       *ui.Signal[bool]
	SetKeepCardAspect        *ui.Signal[bool]
	SetAlignPhaseRight       *ui.Signal[bool]
	SetHideChainButtons      *ui.Signal[bool]
	SetAutoChainOrder        *ui.Signal[bool]
	SetDrawDottedLines       *ui.Signal[bool]
	SetAutoMonsterPlace      *ui.Signal[bool]
	SetRandomizePlace        *ui.Signal[bool]
	SetAutoSTPlace           *ui.Signal[bool]
	SetFakeDelay             *ui.Signal[bool]
	SetAutoRPS               *ui.Signal[bool]
	SetStartDuelChainMode    *ui.Signal[string]
	SetAutoResetChainOn      *ui.Signal[bool]
	SetMouseHoldChain        *ui.Signal[bool]
	SetAutoPickBlindFacedown *ui.Signal[bool]
	SetAutoSkipSingleTarget  *ui.Signal[bool]
	SetSelfChainBlacklist    *ui.Signal[[]uint32]
	SearchCNStandard         *ui.Signal[string]
	SoloCasualAI             *ui.Signal[bool]
	TowerProgress            *ui.Signal[*data.PvETowerProgress]
	StressReport             *ui.Signal[*data.BatchHandtrapStressReport]
	StressGoSecond           *ui.Signal[bool]
	MillTargets              *ui.Signal[int]
	MillCount                *ui.Signal[int]
	VoicePackSelected        *ui.Signal[string]
	ModOverlaysRev           *ui.Signal[int]
	ReplayRoadmapOpen        *ui.Signal[bool]
	SetShowCNToolsInEnglish  *ui.Signal[bool]
	SidePlansOpen            *ui.Signal[bool]
	SidePlansRev             *ui.Signal[int]
	SidePlanDraftName        *ui.Signal[string]
	SidePlanDraftGoFirst     *ui.Signal[bool]
	SidePlanDraftOut         *ui.Signal[[]uint32]
	SidePlanDraftIn          *ui.Signal[[]uint32]
	ComboGuidesOpen          *ui.Signal[bool]
	ComboGuidesRev           *ui.Signal[int]
	DeckRolesRev             *ui.Signal[int]
	DeckAICasual             *ui.Signal[bool]
	DeckAIConstraint         *ui.Signal[string]
	DeckAIHybridRank         *ui.Signal[int]
	DeckAIPending            *ui.Signal[*data.Deck]
	DeckAIPendingName        *ui.Signal[string]
	DeckAIDiff               *ui.Signal[*data.DeckBuildDiffReport]
	deckCheck                *ui.Signal[deckCheckState]
	cancelDeckCheck          context.CancelFunc
	SetOBSOverlayEnabled     *ui.Signal[bool]
	SetOBSOverlayPort        *ui.Signal[string]
	SetStreamingMode         *ui.Signal[bool]
	SetSuppressHeavyFX       *ui.Signal[bool]
	SetDistinctExtraSleeve   *ui.Signal[bool]
	SetBossCardCode          *ui.Signal[uint32]
	InspectorReader          *ui.Signal[bool]
	FavSubTab                *ui.Signal[string]
	OBSOverlayStatus         *ui.Signal[string]
	SessionStartedAt         *ui.Signal[time.Time]
	LiveOpponent             *ui.Signal[string]
	LiveOpponentArchetype    *ui.Signal[string]
	OBSOverlay               *data.OBSOverlayServer
	obsMu                    sync.RWMutex
	obsRecords               []data.MatchRecord
	obsSessionStart          time.Time
	obsActiveDeck            string
	obsInDuel                bool
	obsLiveOpp               string
	obsLiveOppArch           string
	obsLiveDuel              *data.OBSLiveDuel
	obsDecklist              *data.OBSDecklist
	obsStreamingMode         bool
	BotVersion               *ui.Signal[string]
	BotLatestVersion         *ui.Signal[string]
	BotInstalledOK           *ui.Signal[bool]
	BotUpdating              *ui.Signal[bool]
	BotUpdateStatus          *ui.Signal[string]
	ClientUpdating           *ui.Signal[bool]
	ClientUpdateStatus       *ui.Signal[string]
	ClientUpdateAvailable    *ui.Signal[bool]
	clientUpdate             *data.ClientUpdateCheck
	Repos                    *ui.Signal[[]data.RepoInfo]
	ReposSyncing             *ui.Signal[bool]

	// BGM Jukebox & Audio Customizer state
	JukeboxOpen   *ui.Signal[bool]
	JukeboxFilter *ui.Signal[string]
	JukeboxQuery  *ui.Signal[string]
	AudioCustTab  *ui.Signal[string]
	AudioRev      *ui.Signal[int]

	// Live local clock & global Card Art Lightbox state
	ClockText             *ui.Signal[string]
	ArtLightboxOpen       *ui.Signal[bool]
	ArtLightboxCode       *ui.Signal[uint32]
	ArtLightboxFullArt    *ui.Signal[bool]
	ArtLightboxZoom       *ui.Signal[bool]
	ArtLightboxFullScreen *ui.Signal[bool]

	// Live FPS tracker (for ShowFPS overlay)
	fpsFrames int
	fpsLast   time.Time
	fpsValue  int

	// Responsive compact-mode sub-view state (<720px)
	DeckMobilePane  *ui.Signal[string] // "deck", "search", "inspect"
	DuelMobileSheet *ui.Signal[bool]
	ReposStatus     *ui.Signal[string]
	YGOProStatus    *ui.Signal[string]
	YGOProSyncing   *ui.Signal[bool]

	// Global ESC System / Pause Menu
	EscMenuOpen        *ui.Signal[bool]
	FullSettingsOpen   *ui.Signal[bool]
	OnOpenDuelSettings func()
	OnSurrenderDuel    func()
	OnRetrySameHand    func()
	CanRetrySameHand   func() bool
	OnExitDuel         func(goHome bool)
	IsDuelUnfinished   func() bool

	// Phase 2 Duel Board hook
	DuelViewFunc    func(a *App)
	OnLaunchDuel    func(cfg DuelLaunchConfig)
	OnSettingsSaved func()
	DuelActive      *ui.Signal[bool]
	DuelSummary     *ui.Signal[string]
}

func NewApp(root string, dispatch func(func())) *App {
	cfg := data.LoadSystemConfig(root)
	displayModes := data.DisplayModes()
	defaultDisplay := "1280x720"
	if len(displayModes) > 0 {
		defaultDisplay = displayModes[0]
	}
	if strings.TrimSpace(cfg.DisplayResolution) == "" {
		cfg.DisplayResolution = defaultDisplay
	}
	if len(displayModes) > 0 {
		valid := false
		for _, mode := range displayModes {
			if mode == cfg.DisplayResolution {
				valid = true
				break
			}
		}
		if !valid {
			cfg.DisplayResolution = defaultDisplay
		}
	}
	servers := data.LoadServers(root)
	var initialRooms []data.RoomInfo
	var roomCode, roomSource string
	if len(servers) > 0 {
		roomCode = data.DefaultRoomCodeForServer(servers[0])
		if servers[0].IsSrvPro() {
			initialRooms = data.PresetsForServer(servers[0])
			roomSource = "Quick-join presets"
		}
	}
	deckNames := data.ListDecks(root)

	defaultDeck := cfg.LastDeck
	if len(deckNames) == 0 {
		defaultDeck = ""
	} else if defaultDeck == "" {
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

	botMeta, _, botOK := data.LoadInstalledBotVersion(root)
	var initialReplays []duel.ReplayEntry
	var initialRepos []data.RepoInfo
	if dispatch == nil {
		initialReplays = duel.ListReplays(root)
		initialRepos = data.LoadRepos(root)
	}
	botVer := botMeta.Version
	if botVer == "" && botOK {
		botVer = "bundled"
	}

	a := &App{
		Root:     root,
		Config:   cfg,
		Art:      data.NewArtCacheWithStyle(root, cfg.CardArtStyle, cfg.Language, dispatch),
		Audio:    eng,
		DeckOpt:  deckopt.NewRunner(root),
		Dispatch: dispatch,

		ActiveTab:         ui.NewSignal(TabHome),
		ToastMsg:          ui.NewSignalFunc("", nil), // repeated messages restart the display timer
		SyncBanner:        ui.NewSignal(""),
		DBReady:           ui.NewSignal(false),
		AudioMuted:        ui.NewSignal(false),
		DisplayFullscreen: ui.NewSignal(cfg.DisplayFullscreen),
		DisplayResolution: ui.NewSignal(cfg.DisplayResolution),
		DisplayModes:      displayModes,

		Servers:           newSliceSignal(servers),
		SelectedServer:    ui.NewSignal(0),
		OnlineCore:        ui.NewSignal(onlineCoreLabel(cfg.OnlineCore)),
		Rooms:             newSliceSignal(initialRooms),
		RoomFilter:        ui.NewSignal(""),
		RoomAllowedFilter: ui.NewSignal("All Cards"),
		RoomBanlistFilter: ui.NewSignal("All Banlists"),
		RoomRelayOnly:     ui.NewSignal(false),
		RoomsLoading:      ui.NewSignal(false),
		CustomRoomPass:    ui.NewSignal(roomCode),
		RoomSource:        ui.NewSignal(roomSource),
		RoomError:         ui.NewSignal(""),
		RoomFiltersOpen:   ui.NewSignal(false),
		ShowStartedRoom:   ui.NewSignal(false),
		ShowLockedRoom:    ui.NewSignal(false),
		LockedRoomOpen:    ui.NewSignal(false),
		LockedRoomPass:    ui.NewSignal(""),
		LockedRoomTarget:  ui.NewSignal[*data.RoomInfo](nil),

		HostOpen:           ui.NewSignal(false),
		HostTarget:         ui.NewSignal(hostThisPC),
		LocalRoomBanlist:   ui.NewSignal(data.January2027OCG),
		LocalRoomMode:      ui.NewSignal("Match (Bo3)"),
		HostTab:            ui.NewSignal("duel"),
		HostPresets:        newSliceSignal(data.AllRoomPresets(root)),
		HostPresetName:     ui.NewSignal(""),
		HostBanlist:        ui.NewSignal("N/A (Unlimited)"),
		HostAllowedCards:   ui.NewSignal("OCG/TCG"),
		HostMode:           ui.NewSignal("Match (Bo3)"),
		lastHostMode:       "Match (Bo3)",
		HostRule:           ui.NewSignal("MR5"),
		lastHostRule:       "MR5",
		HostLP:             ui.NewSignal("8000"),
		HostHand:           ui.NewSignal("5"),
		HostDraw:           ui.NewSignal("1"),
		HostTime:           ui.NewSignal("180"),
		HostTeam1:          ui.NewSignal("1"),
		HostTeam2:          ui.NewSignal("1"),
		HostBestOf:         ui.NewSignal("3"),
		HostRelay:          ui.NewSignal(false),
		HostTCGSegoc:       ui.NewSignal(false),
		HostNoCheck:        ui.NewSignal(false),
		HostNoCheckSize:    ui.NewSignal(false),
		HostNoShuffle:      ui.NewSignal(false),
		HostMainMin:        ui.NewSignal("40"),
		HostMainMax:        ui.NewSignal("60"),
		HostExtraMin:       ui.NewSignal("0"),
		HostExtraMax:       ui.NewSignal("15"),
		HostSideMin:        ui.NewSignal("0"),
		HostSideMax:        ui.NewSignal("15"),
		HostNotes:          ui.NewSignal(""),
		HostPass:           ui.NewSignal(""),
		HostPort:           ui.NewSignal("7911"),
		HostCustomFlags:    ui.NewSignal[uint64](0x2E800),
		HostForbiddenTypes: ui.NewSignal[uint32](0),
		HostExtraRules:     ui.NewSignal[uint16](0),
		HostExtraRulesOpen: ui.NewSignal(false),

		DirectOpen:         ui.NewSignal(false),
		DirectHost:         ui.NewSignal("127.0.0.1"),
		DirectStore:        ui.NewSignalFunc(data.LoadDirectServers(root), func(_, _ data.DirectServerStore) bool { return false }),
		DirectBookmarkName: ui.NewSignal(""),
		DirectPort:         ui.NewSignal("7911"),
		DirectPass:         ui.NewSignal(""),
		DirectCompat:       ui.NewSignal(true),

		DeckNames:            newSliceSignal(deckNames),
		SelectedDeck:         ui.NewSignal(defaultDeck),
		CurrentDeck:          ui.NewSignal(&data.Deck{Name: defaultDeck}),
		deckSwitchOpen:       ui.NewSignal(false),
		DeckVersion:          ui.NewSignal(0),
		BanlistNames:         newSliceSignal([]string{"N/A (Unlimited)"}),
		SelectedBanlist:      ui.NewSignal("N/A (Unlimited)"),
		InspectedCard:        ui.NewSignal[*data.Card](nil),
		InspectorPSCT:        ui.NewSignal(true),
		DeckCanUndo:          ui.NewSignal(false),
		DeckCanRedo:          ui.NewSignal(false),
		OddsOpen:             ui.NewSignal(false),
		OddsSubTab:           ui.NewSignal("overview"),
		ComboExprInput:       ui.NewSignal("Starter >= 1 && Garnet == 0"),
		ComboOptTarget:       ui.NewSignal(85),
		ComboOptDraw:         ui.NewSignal(5),
		ComboOptResult:       ui.NewSignalFunc[*data.RatioOptimizeReport](nil, func(_, _ *data.RatioOptimizeReport) bool { return false }),
		OppHTDeckSize:        ui.NewSignal(40),
		OppHTHandSize:        ui.NewSignal(5),
		OppHTCounts:          ui.NewSignalFunc(defaultOppHTCountMap(), func(_, _ map[string]int) bool { return false }),
		OppHTChokes:          ui.NewSignalFunc(defaultOppHTChokeMap(), func(_, _ map[string]bool) bool { return false }),
		ReasoningMonOverride: ui.NewSignal(-1),
		OddsCustomCopies:     ui.NewSignal(12),
		OddsCustomMin:        ui.NewSignal(1),
		ComboStarterCopies:   ui.NewSignal(12),
		ComboStarterMin:      ui.NewSignal(1),
		ComboExtenderCopies:  ui.NewSignal(6),
		ComboExtenderMin:     ui.NewSignal(1),
		ComboHandtrapCopies:  ui.NewSignal(12),
		ComboHandtrapMin:     ui.NewSignal(1),
		ComboGarnetCopies:    ui.NewSignal(2),
		ComboGarnetMax:       ui.NewSignal(0),
		OddsSampleHand:       newSliceSignal([]uint32(nil)),
		DeckRolesVersion:     ui.NewSignal(0),
		ShortcutsOpen:        ui.NewSignal(false),
		NotesOpen:            ui.NewSignal(false),
		NotesDeckName:        ui.NewSignal(""),
		NotesGeneral:         ui.NewSignal(""),
		NotesMatchups:        newSliceSignal([]data.MatchupNote{}),
		NoteNewOpp:           ui.NewSignal(""),
		NoteNewFirst:         ui.NewSignal(""),
		NoteNewSecond:        ui.NewSignal(""),
		NoteNewSideIn:        ui.NewSignal(""),
		NoteNewSideOut:       ui.NewSignal(""),
		NoteNewSideInCards:   newSliceSignal([]uint32{}),
		NoteNewSideOutCards:  newSliceSignal([]uint32{}),
		HistoryDeckFilter:    ui.NewSignal(""),
		DiffOpen:             ui.NewSignal(false),
		DiffTargetDeck:       ui.NewSignal(""),
		BanlistDiffOpen:      ui.NewSignal(false),
		BanlistDiffOld:       ui.NewSignal(""),
		BanlistDiffNew:       ui.NewSignal(""),
		BanlistDiffQuery:     ui.NewSignal(""),
		BanlistDiffOnlyDeck:  ui.NewSignal(false),
		Keybinds:             ui.NewSignalFunc(data.LoadKeybindStore(root), func(_, _ *data.KeybindStore) bool { return false }),
		KeybindEditing:       ui.NewSignal(""),
		KeybindEditCtrl:      ui.NewSignal(false),
		KeybindEditShift:     ui.NewSignal(false),
		KeybindEditAlt:       ui.NewSignal(false),
		KeybindEditKey:       ui.NewSignal("A"),
		SnapshotsOpen:        ui.NewSignal(false),
		DeckSnapshots:        newSliceSignal([]data.DeckSnapshot{}),
		SelectedSnapPath:     ui.NewSignal(""),
		SnapLabelInput:       ui.NewSignal(""),
		DeckOrganizer:        ui.NewSignalFunc(data.LoadDeckOrganizer(root), func(_, _ *data.DeckOrganizer) bool { return false }),
		DeckOrgOpen:          ui.NewSignal(false),
		DeckOrgFolder:        ui.NewSignal(data.FolderAll),
		DeckOrgTag:           ui.NewSignal(data.FolderAll),
		DeckOrgQuery:         ui.NewSignal(""),
		DeckOrgPinnedOnly:    ui.NewSignal(false),
		DeckOrgNewFolder:     ui.NewSignal(""),
		DeckOrgNewTag:        ui.NewSignal(""),
		DeckOrgEditDeck:      ui.NewSignal(""),
		FavoriteCards:        ui.NewSignalFunc(data.LoadFavorites(root), func(_, _ map[uint32]bool) bool { return false }),
		SearchFavOnly:        ui.NewSignal(false),
		ActiveSearchPreset:   ui.NewSignal(""),
		SearchQuery:          ui.NewSignal(""),
		SearchCategory:       ui.NewSignal("All"),
		SearchSubtype:        ui.NewSignal("All Type"),
		SearchAttr:           ui.NewSignal("All Attr"),
		SearchRace:           ui.NewSignal("All Race"),
		SearchLimit:          ui.NewSignal("All Limit"),
		SearchLevel:          ui.NewSignal(""),
		SearchScale:          ui.NewSignal(""),
		SearchATKMin:         ui.NewSignal(""),
		SearchATKMax:         ui.NewSignal(""),
		SearchDEFMin:         ui.NewSignal(""),
		SearchDEFMax:         ui.NewSignal(""),
		SearchLinkMask:       ui.NewSignal[uint32](0),
		SearchEffectMask:     ui.NewSignal[uint32](0),
		EffectFilterOpen:     ui.NewSignal(false),
		FiltersOpen:          ui.NewSignal(false),
		DeckToolsOpen:        ui.NewSignal(false),
		InspectorDossierOpen: ui.NewSignal(false),
		SearchSort:           ui.NewSignal("Name"),
		SearchResults:        newSliceSignal([]*data.Card{}),
		SearchGridRows:       newSliceSignal([][]*data.Card{}),
		DeckDirty:            ui.NewSignal(false),
		HandTestOpen:         ui.NewSignal(false),
		HandTestHand:         ui.NewSignal("5"),
		HandTestLP:           ui.NewSignal("8000"),
		HandTestRule:         ui.NewSignal("MR5"),
		HandTestNoShuffle:    ui.NewSignal(cfg.NoShuffleDeck),
		HandTestTurbo:        ui.NewSignal(true),
		HandTestAutoOpp:      ui.NewSignal(true),
		HandTestStartFilter:  ui.NewSignal(""),
		HandTestStartHand:    newSliceSignal([]uint32{}),
		HandTestOppHand:      newSliceSignal([]uint32{}),

		SaveAsOpen:     ui.NewSignal(false),
		SaveAsName:     ui.NewSignal(""),
		RenameOpen:     ui.NewSignal(false),
		RenameName:     ui.NewSignal(""),
		DeleteDeckOpen: ui.NewSignal(false),

		YDKEOpen:         ui.NewSignal(false),
		DeckExportFormat: ui.NewSignal(data.DeckExportDiscord),
		YDKEInput:        ui.NewSignal(""),
		YDKESaveName:     ui.NewSignal(""),
		YDKEError:        ui.NewSignal(""),

		DeckAIOpen:      ui.NewSignal(false),
		DeckAIQuery:     ui.NewSignal("Blue-Eyes"),
		DeckAICombo:     newSliceSignal([]string{}),
		DeckAIFormat:    ui.NewSignal("ocg"),
		DeckAIMainSize:  ui.NewSignal("40"),
		DeckAISideSize:  ui.NewSignal("15"),
		DeckAISimHands:  ui.NewSignal("32"),
		DeckAIOppHTRate: ui.NewSignal("0%"),
		DeckAIGA:        ui.NewSignal(true),
		DeckAIRunning:   ui.NewSignal(false),
		DeckAIReport:    ui.NewSignal(""),
		DeckAIArchetype: newSliceSignal([]string{"Blue-Eyes", "Dark Magician", "Sky Striker", "Branded", "Cyber Dragon", "Endymion"}),

		SoloSubMode:         ui.NewSignal("Bot Duel"),
		SoloCore:            ui.NewSignal(soloCoreYGO),
		SoloBanlist:         ui.NewSignal(soloUnlimited),
		SoloPlayerDeck:      ui.NewSignal(defaultDeck),
		SoloBotEngine:       ui.NewSignal(defaultSoloBotEngine(root)),
		SoloBotDifficulty:   ui.NewSignal("Standard (400ms)"),
		SoloBotStyle:        ui.NewSignal("Adaptive"),
		SoloBotExplain:      ui.NewSignal(false),
		SoloBotMode:         ui.NewSignal("Deck File"),
		SoloBotDeck:         ui.NewSignal(botDeck),
		SoloBotArchetype:    ui.NewSignal("Blue-Eyes"),
		SoloMetaRival:       ui.NewSignal("Maliss (Auto-Build)"),
		SoloFormat:          ui.NewSignal("ocg"),
		SoloStartLP:         ui.NewSignal("8000"),
		SoloStartHand:       ui.NewSignal("5"),
		SoloTurnOrder:       ui.NewSignal("Go First"),
		SoloCustomHandsOpen: ui.NewSignal(false),
		SoloPlayerStartHand: newSliceSignal([]uint32{}),
		SoloBotStartHand:    newSliceSignal([]uint32{}),
		SoloInjectOppHand:   ui.NewSignal(true),
		SoloPeekOppHand:     ui.NewSignal(false),
		SoloTakeOverOpp:     ui.NewSignal(false),
		SoloStatus:          ui.NewSignal(""),
		soloBuild:           ui.NewSignal[*soloBuildJob](nil),
		Puzzles:             newSliceSignal([]data.PuzzleEntry{}),
		PuzzleCategories:    newSliceSignal([]string{"All"}),
		PuzzleCategory:      ui.NewSignal("All"),
		PuzzleQuery:         ui.NewSignal(""),
		SelectedPuzzle:      ui.NewSignal[*data.PuzzleEntry](nil),
		SolvedPuzzles:       ui.NewSignalFunc(data.LoadSolvedPuzzles(root), func(_, _ map[string]bool) bool { return false }),
		HideSolvedPuzzles:   ui.NewSignal(false),

		Replays:             newSliceSignal(initialReplays),
		QuickMatchFormat:    ui.NewSignal(data.MatchFormatOCG),
		QuickMatchMode:      ui.NewSignal(data.MatchModeBo3),
		QuickMatchServer:    ui.NewSignal(data.MatchServerAny),
		QuickMatchMaxPing:   ui.NewSignal(0),
		QuickMatchSearching: ui.NewSignal(false),
		QuickMatchStatus:    ui.NewSignal(""),
		ReplaysSubTab:       ui.NewSignal("replays"),
		SelectedReplay:      ui.NewSignal(""),
		ReplayRenameOpen:    ui.NewSignal(false),
		ReplayRenameName:    ui.NewSignal(""),
		ReplayMeta:          ui.NewSignalFunc(data.LoadReplayMeta(root), func(_, _ *data.ReplayMetaStore) bool { return false }),
		ReplayQuery:         ui.NewSignal(""),
		ReplayStarOnly:      ui.NewSignal(false),
		ReplayTagFilter:     ui.NewSignal(data.FolderAll),
		ReplayNewTag:        ui.NewSignal(""),
		MatchHistory:        newSliceSignal(data.LoadMatchHistory(root)),
		VideoExportOpen:     ui.NewSignal(false),
		VideoContainer:      ui.NewSignal("mp4"),
		VideoCodec:          ui.NewSignal("x264"),
		VideoRes:            ui.NewSignal("720p"),
		VideoFPS:            ui.NewSignal("30"),
		VideoQuality:        ui.NewSignal("balanced"),
		VideoExporting:      ui.NewSignal(false),
		VideoProgress:       ui.NewSignal(""),
		VideoProgressPct:    ui.NewSignal(0.0),

		SetNickname:              ui.NewSignal(cfg.Nickname),
		SetUILang:                ui.NewSignal(i18n.LabelFor(cfg.UILanguage)),
		SetLanguage:              ui.NewSignal(cfg.Language),
		Languages:                newSliceSignal(data.ListLanguages(root)),
		SetPreferOCG:             ui.NewSignal(cfg.PreferOCGArt),
		SetCardArtStyle:          ui.NewSignal(data.CardArtStyleLabel(cfg.CardArtStyle)),
		SetCardArtQuality:        ui.NewSignal(string(data.ParseCardArtQuality(string(cfg.CardArtQuality)))),
		ArtDownloadRunning:       ui.NewSignal(false),
		ArtDownloadStatus:        ui.NewSignal(""),
		ArtDownloadScope:         ui.NewSignal("all"),
		ArtDownloadedCount:       ui.NewSignal(0),
		SetEnableSound:           ui.NewSignal(cfg.EnableSound),
		SetEnableMusic:           ui.NewSignal(cfg.EnableMusic),
		SetSoundVol:              ui.NewSignal(cfg.SoundVolume),
		SetMusicVol:              ui.NewSignal(cfg.MusicVolume),
		SetVSync:                 ui.NewSignal(cfg.VSync),
		SetShowFPS:               ui.NewSignal(cfg.ShowFPS),
		SetAutoChain:             ui.NewSignal(cfg.AutoChain),
		SetNoCheckDeck:           ui.NewSignal(cfg.NoCheckDeck),
		SetNoShuffle:             ui.NewSignal(cfg.NoShuffleDeck),
		SetHidePasscodes:         ui.NewSignal(cfg.HidePasscodes),
		SetAddCardNames:          ui.NewSignal(cfg.AddCardNames),
		SetAutoSaveReplay:        ui.NewSignal(cfg.AutoSaveReplay),
		SetAutoSaveReplayLimit:   ui.NewSignal(formatAutoSaveReplayLimit(cfg.AutoSaveReplayLimit)),
		SetReplaySaveFormat:      ui.NewSignal(data.ReplaySaveFormatLabel(cfg.ReplaySaveFormat)),
		SetAutoUpdateBot:         ui.NewSignal(cfg.AutoUpdateBot),
		SetField3D:               ui.NewSignal(cfg.Field3D),
		SetDuelLayout:            ui.NewSignal(cfg.DuelLayout),
		SetFanHands:              ui.NewSignal(cfg.FanHands),
		SetShowFieldIcons:        ui.NewSignal(cfg.ShowFieldIcons),
		SetFieldSpellBackdrop:    ui.NewSignal(cfg.FieldSpellBackdrop),
		SetDuelPace:              ui.NewSignal(cfg.DuelPace),
		SetCustomBG:              ui.NewSignal(cfg.CustomBG),
		SetCustomCover:           ui.NewSignal(cfg.CustomCover),
		SetCustomCoverP2:         ui.NewSignal(cfg.CustomCoverP2),
		SetCustomPlaymat:         ui.NewSignal(cfg.CustomPlaymat),
		SetCustomPlaymatP2:       ui.NewSignal(cfg.CustomPlaymatP2),
		SetActiveAssetPack:       ui.NewSignal(cfg.ActiveAssetPack),
		PackImportPath:           ui.NewSignal(""),
		PackImportStatus:         ui.NewSignal(""),
		LegacyImportPath:         ui.NewSignal(""),
		LegacyImportStatus:       ui.NewSignal(""),
		LegacyImportDecks:        ui.NewSignal(true),
		LegacyImportReplays:      ui.NewSignal(true),
		PackImportSFX:            ui.NewSignal(true),
		PackImportBGM:            ui.NewSignal(true),
		PackImportFields:         ui.NewSignal(true),
		PackImportSleeves:        ui.NewSignal(true),
		PackImportCutIns:         ui.NewSignal(true),
		AssetPacksVersion:        ui.NewSignal(0),
		SetPlayerAvatar:          ui.NewSignal(cfg.PlayerAvatar),
		SetShowScopeLabels:       ui.NewSignal(cfg.ShowScopeLabels),
		SetHideArchetypes:        ui.NewSignal(cfg.HideArchetypes),
		SetFilterBotsByMR:        ui.NewSignal(cfg.FilterBotsByMR),
		SetUIScale:               ui.NewSignal(fmt.Sprintf("%d", cfg.UIScale)),
		SetHideHandsInReplays:    ui.NewSignal(cfg.HideHandsInReplays),
		SetHideNamesInReplays:    ui.NewSignal(cfg.HideNamesInReplays),
		SetIgnoreDeckLimits:      ui.NewSignal(cfg.IgnoreDeckLimits),
		SetNoCheckUpdates:        ui.NewSignal(cfg.NoCheckUpdates),
		SetConfirmClearDeck:      ui.NewSignal(cfg.ConfirmClearDeck),
		DeckClearConfirmOpen:     ui.NewSignal(false),
		SetMuteOpponents:         ui.NewSignal(cfg.MuteOpponents),
		SetMuteSpectators:        ui.NewSignal(cfg.MuteSpectators),
		SetQuickAnimations:       ui.NewSignal(cfg.QuickAnimations),
		SetNoAnimations:          ui.NewSignal(cfg.NoAnimations),
		SetTopdownField:          ui.NewSignal(!cfg.Field3D),
		SetKeepFieldAspect:       ui.NewSignal(cfg.KeepFieldAspect),
		SetKeepCardAspect:        ui.NewSignal(cfg.KeepCardAspect),
		SetAlignPhaseRight:       ui.NewSignal(cfg.AlignPhaseRight),
		SetHideChainButtons:      ui.NewSignal(cfg.HideChainButtons),
		SetAutoChainOrder:        ui.NewSignal(cfg.AutoChainOrder),
		SetDrawDottedLines:       ui.NewSignal(cfg.DrawDottedLines),
		SetAutoMonsterPlace:      ui.NewSignal(cfg.AutoMonsterPlace),
		SetRandomizePlace:        ui.NewSignal(cfg.RandomizePlace),
		SetAutoSTPlace:           ui.NewSignal(cfg.AutoSTPlace),
		SetFakeDelay:             ui.NewSignal(cfg.FakeDelay),
		SetAutoRPS:               ui.NewSignal(cfg.AutoRPS),
		SetStartDuelChainMode:    ui.NewSignal(cfg.StartDuelChainMode),
		SetAutoResetChainOn:      ui.NewSignal(cfg.AutoResetChainOn),
		SetMouseHoldChain:        ui.NewSignal(cfg.MouseHoldChain),
		SetAutoPickBlindFacedown: ui.NewSignal(cfg.AutoPickBlindFacedown),
		SetAutoSkipSingleTarget:  ui.NewSignal(cfg.AutoSkipSingleTarget),
		SetSelfChainBlacklist:    newSliceSignal(cfg.SelfChainBlacklist),
		SearchCNStandard:         ui.NewSignal(data.NormalizeCNStandard(cfg.CNSearchStandard)),
		SoloCasualAI:             ui.NewSignal(false),
		TowerProgress: func() *ui.Signal[*data.PvETowerProgress] {
			p := data.LoadPvETowerProgress(root)
			return ui.NewSignal(&p)
		}(),
		StressReport:            ui.NewSignal[*data.BatchHandtrapStressReport](nil),
		StressGoSecond:          ui.NewSignal(false),
		MillTargets:             ui.NewSignal(10),
		MillCount:               ui.NewSignal(5),
		VoicePackSelected:       ui.NewSignal(eng.ActiveVoicePack()),
		ModOverlaysRev:          ui.NewSignal(0),
		ReplayRoadmapOpen:       ui.NewSignal(false),
		SetShowCNToolsInEnglish: ui.NewSignal(cfg.ShowCNToolsInEnglish),
		SidePlansOpen:           ui.NewSignal(false),
		SidePlansRev:            ui.NewSignal(0),
		SidePlanDraftName:       ui.NewSignal(""),
		SidePlanDraftGoFirst:    ui.NewSignal(true),
		SidePlanDraftOut:        newSliceSignal[uint32](nil),
		SidePlanDraftIn:         newSliceSignal[uint32](nil),
		ComboGuidesOpen:         ui.NewSignal(false),
		ComboGuidesRev:          ui.NewSignal(0),
		DeckRolesRev:            ui.NewSignal(0),
		DeckAICasual:            ui.NewSignal(false),
		DeckAIConstraint:        ui.NewSignal(string(data.ConstraintNone)),
		DeckAIHybridRank:        ui.NewSignal(0),
		EscMenuOpen:             ui.NewSignal(false),
		FullSettingsOpen:        ui.NewSignal(false),
		DeckAIPending:           ui.NewSignal[*data.Deck](nil),
		DeckAIPendingName:       ui.NewSignal(""),
		DeckAIDiff:              ui.NewSignal[*data.DeckBuildDiffReport](nil),
		deckCheck:               ui.NewSignal(deckCheckState{}),
		SetOBSOverlayEnabled:    ui.NewSignal(cfg.OBSOverlayEnabled),
		SetOBSOverlayPort:       ui.NewSignal(fmt.Sprintf("%d", cfg.OBSOverlayPort)),
		SetStreamingMode:        ui.NewSignal(cfg.StreamingMode),
		SetSuppressHeavyFX:      ui.NewSignal(cfg.SuppressHeavyFX),
		SetDistinctExtraSleeve:  ui.NewSignal(cfg.DistinctExtraSleeve),
		SetBossCardCode:         ui.NewSignal(cfg.BossCardCode),
		InspectorReader:         ui.NewSignal(false),
		FavSubTab:               ui.NewSignal("all"),
		OBSOverlayStatus:        ui.NewSignal("Stopped"),
		SessionStartedAt:        ui.NewSignal(time.Now()),
		LiveOpponent:            ui.NewSignal(""),
		LiveOpponentArchetype:   ui.NewSignal(""),
		BotVersion:              ui.NewSignal(botVer),
		BotLatestVersion:        ui.NewSignal(""),
		BotInstalledOK:          ui.NewSignal(botOK),
		BotUpdating:             ui.NewSignal(false),
		BotUpdateStatus:         ui.NewSignal(""),
		ClientUpdating:          ui.NewSignal(false),
		ClientUpdateStatus:      ui.NewSignal(""),
		ClientUpdateAvailable:   ui.NewSignal(false),
		Repos:                   newSliceSignal(initialRepos),
		ReposSyncing:            ui.NewSignal(false),
		ReposStatus:             ui.NewSignal(""),
		YGOProStatus:            ui.NewSignal(""),
		YGOProSyncing:           ui.NewSignal(false),

		JukeboxOpen:           ui.NewSignal(false),
		JukeboxFilter:         ui.NewSignal(""),
		JukeboxQuery:          ui.NewSignal(""),
		AudioCustTab:          ui.NewSignal("bgm"),
		AudioRev:              ui.NewSignal(0),
		ClockText:             ui.NewSignal(time.Now().Format("15:04")),
		ArtLightboxOpen:       ui.NewSignal(false),
		ArtLightboxCode:       ui.NewSignal[uint32](0),
		ArtLightboxFullArt:    ui.NewSignal(false),
		ArtLightboxZoom:       ui.NewSignal(false),
		ArtLightboxFullScreen: ui.NewSignal(false),
		fpsLast:               time.Now(),

		DeckMobilePane:  ui.NewSignal("deck"),
		DuelMobileSheet: ui.NewSignal(false),

		DuelActive:  ui.NewSignal(false),
		DuelSummary: ui.NewSignal(""),
	}
	a.Art.SetArtQuality(cfg.CardArtQuality)
	applyVisualAssets := func(cfg data.SystemConfig) {
		if cfg.CustomBG != "" {
			a.Art.SetCustomBackground(cfg.CustomBG)
		}
		if cfg.CustomCover != "" {
			a.Art.SetCustomCardBack(cfg.CustomCover)
		}
		if cfg.CustomCoverP2 != "" {
			a.Art.SetCustomCardBackP2(cfg.CustomCoverP2)
		}
		if cfg.CustomPlaymat != "" || cfg.CustomPlaymatP2 != "" {
			if !a.Art.SetSplitPlaymat(cfg.CustomPlaymat, cfg.CustomPlaymatP2) && cfg.CustomPlaymat != "" && cfg.CustomPlaymatP2 != "" {
				// An image may have been moved since the last run.
				if !a.Art.SetCustomPlaymat(cfg.CustomPlaymat) {
					a.Art.SetCustomPlaymat(cfg.CustomPlaymatP2)
				}
			}
		} else if cfg.DisableAutoPlaymat {
			a.Art.SetCustomPlaymat("")
		}
		if cfg.ActiveAssetPack != "" {
			if pack, ok := data.FindAssetPack(root, cfg.ActiveAssetPack); ok {
				if a.Audio != nil {
					a.Audio.SetAssetPack(pack.Dir)
				}
				a.Art.SetAssetPackDir(pack.Dir)
				if cfg.CustomPlaymat == "" && cfg.CustomPlaymatP2 == "" {
					if pack.HasSplitField() {
						a.Art.SetSplitPlaymat(pack.FieldP1Path, pack.FieldP2Path)
					} else if pack.PlaymatPath != "" {
						a.Art.SetCustomPlaymat(pack.PlaymatPath)
					}
				}
				if cfg.CustomCover == "" && pack.SleevePath != "" {
					a.Art.SetCustomCardBack(pack.SleevePath)
				}
				if cfg.CustomCoverP2 == "" && pack.SleevePath != "" {
					a.Art.SetCustomCardBackP2(pack.SleevePath)
				}
			}
		}
		if cfg.PlayerAvatar != "" {
			a.Art.SetCustomPlayerAvatar(cfg.PlayerAvatar)
		}
	}
	if dispatch != nil {
		// Decode custom backgrounds, playmats, sleeves, and avatars off the launch path
		// so the native window opens immediately.
		go applyVisualAssets(*cfg)
	} else {
		applyVisualAssets(*cfg)
	}

	if defaultDeck != "" {
		// Initial selection is part of loading the profile. Opening the app
		// should not rewrite system.conf before the user changes anything.
		cfg.LastDeck = defaultDeck
		a.loadDeckByName(defaultDeck)
	}
	a.OBSOverlay = data.NewOBSOverlayServer(a.buildOBSSnapshot)
	a.syncOBSCache()
	if dispatch != nil && cfg.OBSOverlayEnabled {
		a.SyncOBSOverlay()
	}
	if dispatch != nil {
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			last := time.Now().Format("15:04")
			for range ticker.C {
				cur := time.Now().Format("15:04")
				if cur != last {
					last = cur
					a.uiDo(func() {
						a.ClockText.Set(cur)
					})
				}
			}
		}()
	}
	return a
}

// isCompact reports whether the active window width is in narrow/mobile layout (<720px).
func (a *App) isCompact() bool {
	return ui.Current().Size().Get().Width < 720
}

// T resolves a UI localization key in the currently selected UI language.
func (a *App) T(key string) string {
	return i18n.T(a.SetUILang.Get(), key)
}

// Tf formats a localized UI string with fmt.Sprintf arguments.
func (a *App) Tf(key string, args ...any) string {
	return i18n.Tf(a.SetUILang.Get(), key, args...)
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
}

func (a *App) GetDB() *data.CardDB {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.DB
}

// GetDBForProfile returns the CardDB for the requested simulator profile (EDOPro or YGOPro/SrvPro).
// The YGOPro loader uses the shared base cards.cdb if no private profile is installed.
func (a *App) GetDBForProfile(profile data.DBProfile) *data.CardDB {
	return a.dbForLanguage(profile, a.SetLanguage.Get())
}

// Background room requests take their language from the UI before starting.
func (a *App) dbForLanguage(profile data.DBProfile, lang string) *data.CardDB {
	if data.NormalizeDBProfile(profile) != data.DBProfileYGOPro {
		return a.GetDB()
	}
	a.mu.RLock()
	base, ydb, cachedLang := a.DB, a.YGOProDB, a.ygoLang
	a.mu.RUnlock()
	if ydb != nil && (cachedLang == "" || cachedLang == lang) {
		return ydb
	}
	loaded, err := data.LoadCardDBWithProfile(a.Root, lang, data.DBProfileYGOPro)
	if err != nil || loaded == nil {
		return nil
	}
	a.mu.Lock()
	if a.DB == base && a.YGOProDB == ydb {
		a.YGOProDB, a.ygoLang = loaded, lang
	}
	a.mu.Unlock()
	return loaded
}

func (a *App) LoadSync() {
	db, err := data.LoadCardDBWithLang(a.Root, a.SetLanguage.Get())
	if err == nil && db != nil {
		a.applyLoadedDB(db)
		a.RunSearch()
		if d := a.CurrentDeck.Get(); d != nil {
			if org := a.DeckOrganizer.Get(); org != nil {
				if keyID := org.GetMeta(d.Name).KeyCard; keyID != 0 {
					a.Art.GetSync(keyID)
				}
			}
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
}

func (a *App) syncYGOPro(scriptsOnly bool) {
	if a.YGOProSyncing.Get() {
		return
	}
	a.YGOProSyncing.Set(true)
	syncProfile := duel.SyncFluorohydride
	if scriptsOnly {
		syncProfile = duel.SyncFluorohydrideScripts
		a.YGOProStatus.Set("Checking Fluorohydride card scripts…")
	} else {
		a.YGOProStatus.Set("Checking Fluorohydride core and card scripts…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		status, err := syncProfile(ctx, a.Root, nil)
		if err != nil {
			if status == "" {
				status = "Fluorohydride update"
			}
			status += " · " + err.Error()
		}
		repos := data.LoadRepos(a.Root)
		a.uiDo(func() {
			a.YGOProSyncing.Set(false)
			a.YGOProStatus.Set(status)
			a.Repos.Set(repos)
		})
	}()
}

func (a *App) StartAsync() {
	if a.Audio != nil {
		go a.Audio.PlayBGM(audio.BGMMenu)
	}
	// Check the profile before preloading a DLL that Windows would then lock.
	if !a.Config.NoCheckUpdates {
		a.syncYGOPro(false)
	} else if err := duel.ApplyPendingFluorohydride(a.Root); err != nil {
		a.YGOProStatus.Set("Fluorohydride update: " + err.Error())
	}
	// Textures (bg_menu.png, Playmat3D) are loaded lazily on demand when their views render.

	lang, format := a.SetLanguage.Get(), a.DeckAIFormat.Get()
	go func() {
		a.reloadLocalState(lang, format)
		// Tighten Go heap target after initial startup allocations finish so cold launch stays fast
		// while idle RAM remains compact.
		if os.Getenv("GOGC") == "" {
			debug.SetGCPercent(60)
		}
		// Auto-sync card databases, banlists, Lua scripts, puzzles, starter decks, and audio on launch.
		if data.ShouldBackgroundSync(a.Root, 6*time.Hour) {
			a.runAutoBootstrap(false, lang, format)
		}
		// Independently check & update the built-in EDOPBot sidecars without updating the main app.
		if data.ShouldAutoCheckBot(a.Root, 6*time.Hour) {
			a.uiDo(func() {
				if a.Config.AutoUpdateBot || !a.BotInstalledOK.Get() {
					a.startBotUpdate(false)
				}
			})
		}
	}()

	a.RefreshRooms()
	servers := slices.Clone(a.Servers.Get())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		probed := data.ProbeServers(ctx, servers)
		a.uiDo(func() {
			// Merge probed ping/status by server key so concurrent edits or per-server refreshes aren't clobbered.
			cur := append([]data.ServerConfig(nil), a.Servers.Get()...)
			byKey := make(map[string]data.ServerConfig, len(probed))
			for _, p := range probed {
				byKey[p.ProbeAddress()+"|"+p.Name] = p
			}
			for i := range cur {
				if p, ok := byKey[cur[i].ProbeAddress()+"|"+cur[i].Name]; ok {
					cur[i].Online = p.Online
					cur[i].PingMs = p.PingMs
				}
			}
			a.Servers.Set(cur)
		})
	}()
}

// reloadLocalState reloads CardDB, archetypes, decks, puzzles, replays, languages, and repo metadata from disk.
func (a *App) reloadLocalState(lang, format string) {
	db, err := data.LoadCardDBWithLang(a.Root, lang)
	if err != nil || db == nil {
		return
	}
	// Immediately make the card database, banlists, and deck showcase interactive on the UI thread
	// before slower background scans (450+ puzzle .lua files, deckopt.exe archetype listing, etc.).
	a.uiDo(func() {
		if current := a.SetLanguage.Get(); current != lang {
			// An asset sync can finish after a language change. Use the new
			// assets with the current translation instead of switching back.
			a.ReloadDBAsync(current)
			return
		}
		a.applyLoadedDB(db)
	})

	// Load lightweight metadata in parallel with heavier puzzle/archetype scans.
	go func() {
		replays := duel.ListReplays(a.Root)
		repos := data.LoadRepos(a.Root)
		decks := data.ListDecks(a.Root)
		langs := data.ListLanguages(a.Root)
		a.uiDo(func() {
			a.applyReplays(replays)
			a.Repos.Set(repos)
			a.Languages.Set(langs)
			if len(decks) > 0 {
				a.DeckNames.Set(decks)
				if cur := a.CurrentDeck.Get(); !a.DeckDirty.Get() && (cur == nil || cur.Path == "") {
					pick := decks[0]
					if a.Config != nil && a.Config.LastDeck != "" {
						for _, dn := range decks {
							if dn == a.Config.LastDeck {
								pick = dn
								break
							}
						}
					}
					a.loadDeckByName(pick)
				}
			}
		})
	}()

	go func() {
		puzzles := data.ListPuzzles(a.Root)
		a.uiDo(func() {
			a.applyPuzzles(puzzles)
		})
	}()

	go func() {
		arches := a.DeckOpt.ListMergedArchetypes(db, format)
		if len(arches) > 0 {
			a.uiDo(func() {
				if a.GetDB() == db && a.DeckAIFormat.Get() == format {
					a.DeckAIArchetype.Set(arches)
				}
			})
		}
	}()

	data.ReleaseUnusedMemory()
}

// runAutoBootstrap downloads missing or updated databases, scripts, banlists, puzzles, starter decks, and audio.
func (a *App) runAutoBootstrap(force bool, lang, format string) {
	a.uiDo(func() {
		a.ReposSyncing.Set(true)
		a.SyncBanner.Set("Syncing card databases & assets...")
		a.ReposStatus.Set("Syncing card databases & assets...")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	res := data.BootstrapRuntimeAssets(ctx, a.Root, data.BootstrapOptions{
		Force:    force,
		Cooldown: 6 * time.Hour,
		OnProgress: func(status string) {
			a.uiDo(func() {
				a.SyncBanner.Set(status)
				a.ReposStatus.Set(status)
			})
		},
		OnDBReady:     func() { a.reloadLocalState(lang, format) },
		OnExtrasReady: func() { a.reloadLocalState(lang, format) },
		OnAudioReady: func() {
			if a.Audio != nil {
				a.Audio.RescanAssets(audio.BGMDeck)
			}
		},
	})

	updatedRepos := data.LoadRepos(a.Root)
	a.uiDo(func() {
		cardCount := 0
		if db := a.GetDB(); db != nil {
			cardCount = len(db.Cards)
		}
		a.Repos.Set(updatedRepos)
		a.ReposSyncing.Set(false)
		a.SyncBanner.Set("")
		switch {
		case res.Skipped:
			a.ReposStatus.Set("Up to date")
		case res.Downloaded > 0 && res.Failed == 0:
			msg := fmt.Sprintf("Synced %d asset(s) · %d cards ready", res.Downloaded, cardCount)
			a.ReposStatus.Set(msg)
			a.ShowToast(msg)
		case res.Downloaded > 0 && res.Failed > 0:
			msg := fmt.Sprintf("Synced %d asset(s) (%d failed) · %d cards ready", res.Downloaded, res.Failed, cardCount)
			a.ReposStatus.Set(msg)
			a.ShowToast(msg)
		case res.Failed > 0 && res.FirstErr != nil:
			msg := "Auto-sync offline/partial: " + res.FirstErr.Error()
			a.ReposStatus.Set(msg)
			if cardCount == 0 {
				a.ShowToast("Card DB sync failed — check internet or Settings → Repositories")
			}
		default:
			a.ReposStatus.Set("All databases up to date")
			if force {
				a.ShowToast("All card databases & assets are up to date")
			}
		}
	})
}

// UpdateBotNow triggers a manual check & in-place update of EDOPBot from rikimtasu/edopbot.
func (a *App) UpdateBotNow() {
	a.startBotUpdate(true)
}

func (a *App) CheckClientUpdateNow() {
	if a.ClientUpdating.Get() {
		return
	}
	a.ClientUpdating.Set(true)
	a.ClientUpdateStatus.Set("Checking for client updates…")
	a.ClientUpdateAvailable.Set(false)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		currentVersion := data.InstalledClientVersion(a.Root)
		check, err := data.CheckClientUpdate(ctx, currentVersion, nil)
		a.uiDo(func() {
			a.ClientUpdating.Set(false)
			if err != nil {
				a.ClientUpdateStatus.Set("Client update check failed: " + err.Error())
				a.clientUpdate = nil
				return
			}
			if check.Manifest == nil && check.Version != "" && data.CompareSemver(check.Version, currentVersion) > 0 {
				a.ClientUpdateStatus.Set("A newer release is available, but its incremental update package has not been published yet.")
				a.clientUpdate = nil
				return
			}
			if check.Manifest == nil {
				a.ClientUpdateStatus.Set("Client is up to date · " + currentVersion)
				a.clientUpdate = nil
				return
			}
			a.clientUpdate = &check
			a.ClientUpdateAvailable.Set(true)
			a.ClientUpdateStatus.Set("Update available · " + check.Version)
		})
	}()
}

func (a *App) InstallClientUpdateNow() {
	if a.ClientUpdating.Get() || a.clientUpdate == nil || a.DuelActive.Get() || a.DeckAIRunning.Get() {
		return
	}
	check := *a.clientUpdate
	a.ClientUpdating.Set(true)
	a.ClientUpdateStatus.Set("Downloading and verifying client update…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		updated, err := data.DownloadClientUpdate(ctx, a.Root, check, nil)
		a.uiDo(func() {
			a.ClientUpdating.Set(false)
			if err != nil {
				a.ClientUpdateStatus.Set("Client update failed: " + err.Error())
				a.ShowToast("Client update failed")
				return
			}
			a.ClientUpdateAvailable.Set(false)
			a.clientUpdate = nil
			a.ClientUpdateStatus.Set(fmt.Sprintf("Installed %d updated file(s). Restart the client to finish.", updated))
			a.ShowToast("Client update staged · restart to finish")
		})
	}()
}

func (a *App) startBotUpdate(manual bool) {
	if a.BotUpdating.Get() {
		return
	}
	if a.DuelActive.Get() || a.DeckAIRunning.Get() {
		if manual {
			msg := a.T("settings.bot_busy")
			a.BotUpdateStatus.Set(msg)
			a.ShowToast(msg)
		}
		return
	}

	a.BotUpdating.Set(true)
	if manual {
		a.BotUpdateStatus.Set("Checking latest EDOPBot release...")
	}
	go a.runBotUpdate(manual, a.DeckAIFormat.Get())
}

// runBotUpdate checks rikimtasu/edopbot GitHub Releases and updates only the built-in bot sidecars in place.
func (a *App) runBotUpdate(manual bool, format string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	res, err := data.UpdateBotToLatest(ctx, a.Root, data.BotUpdateOptions{
		IgnoreCooldown: manual,
		Cooldown:       6 * time.Hour,
		OnProgress: func(status string) {
			a.uiDo(func() {
				a.BotUpdateStatus.Set(status)
				if strings.HasPrefix(status, "Downloading") || strings.HasPrefix(status, "Installing") {
					a.SyncBanner.Set(status)
				}
			})
		},
	})

	if a.DeckOpt != nil {
		a.DeckOpt.RefreshPaths()
	}
	if res.Updated {
		duel.ClearBotDeckCache()
	}
	meta, _, botOK := data.LoadInstalledBotVersion(a.Root)
	ver := meta.Version
	if ver == "" && botOK {
		ver = "bundled"
	}

	var refreshedArches []string
	if res.Updated && a.DeckOpt != nil {
		if db := a.GetDB(); db != nil {
			refreshedArches = a.DeckOpt.ListMergedArchetypes(db, format)
		}
	}

	a.uiDo(func() {
		a.BotUpdating.Set(false)
		a.BotInstalledOK.Set(botOK)
		a.BotVersion.Set(ver)
		if res.Release != nil && res.Release.TagName != "" {
			a.BotLatestVersion.Set(res.Release.TagName)
		}
		if strings.Contains(a.SyncBanner.Get(), "EDOPBot") {
			a.SyncBanner.Set("")
		}
		if len(refreshedArches) > 0 && a.DeckAIFormat.Get() == format {
			a.DeckAIArchetype.Set(refreshedArches)
		}
		if err != nil {
			if manual {
				msg := "Bot update failed: " + err.Error()
				a.BotUpdateStatus.Set(msg)
				a.ShowToast(msg)
			} else {
				a.BotUpdateStatus.Set("")
			}
			return
		}
		if res.Updated {
			if botOK && a.SoloBotEngine.Get() == "Built-in AI" {
				a.SoloBotEngine.Set("EDOPBot")
			}
			msg := a.Tf("settings.bot_updated", res.CurrentVersion)
			a.BotUpdateStatus.Set(msg)
			a.ShowToast(msg)
			return
		}
		if manual {
			shownVer := ver
			if shownVer == "" {
				shownVer = a.T("settings.bot_bundled")
			}
			msg := a.Tf("settings.bot_up_to_date", shownVer)
			a.BotUpdateStatus.Set(msg)
			a.ShowToast(msg)
		} else {
			a.BotUpdateStatus.Set("")
		}
	})
}

// ReloadDBAsync reloads cards.cdb, banlists, and language packs in the background (after repo sync or language switch).
func (a *App) ReloadDBAsync(lang string) {
	a.dbRequest++
	request := a.dbRequest
	go func() {
		db, err := data.LoadCardDBWithLang(a.Root, lang)
		if err != nil || db == nil {
			return
		}
		data.ReleaseUnusedMemory()
		puzzles := data.ListPuzzles(a.Root)
		a.uiDo(func() {
			if request != a.dbRequest {
				return
			}
			a.applyLoadedDB(db)
			a.applyPuzzles(puzzles)
			a.ShowToast(a.Tf("settings.loaded_cards", len(db.Cards), lang))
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
	if !seen[a.PuzzleCategory.Get()] {
		a.PuzzleCategory.Set("All")
	}
	if len(list) == 0 {
		a.SelectedPuzzle.Set(nil)
		return
	}
	if selected := a.SelectedPuzzle.Get(); selected != nil {
		for i := range list {
			if list[i].Path == selected.Path {
				a.SelectedPuzzle.Set(&list[i])
				return
			}
		}
	}
	a.SelectedPuzzle.Set(&list[0])
}

func (a *App) MarkPuzzleSolved(path, name string) {
	newlySolved, updated, err := data.MarkPuzzleSolved(a.Root, path)
	if err != nil {
		return
	}
	a.uiDo(func() {
		a.SolvedPuzzles.Set(updated)
		if newlySolved {
			label := name
			if label == "" {
				label = path
			}
			a.ShowToast(a.Tf("solo.puzzle_cleared", label))
		}
	})
}

func (a *App) RefreshReplays() {
	a.applyReplays(duel.ListReplays(a.Root))
}

func (a *App) applyReplays(list []duel.ReplayEntry) {
	selected := a.SelectedReplay.Get()
	if len(list) == 0 {
		selected = ""
	} else if !slices.ContainsFunc(list, func(r duel.ReplayEntry) bool { return r.Path == selected }) {
		selected = list[0].Path
	}
	a.Replays.Set(list)
	a.SelectedReplay.Set(selected)
}

func (a *App) applyLoadedDB(db *data.CardDB) {
	// Publish the database and its dependent UI state together. Discard
	// in-flight language changes and reload the alternate profile on demand.
	a.dbRequest++
	a.mu.Lock()
	a.DB = db
	a.YGOProDB, a.ygoLang = nil, ""
	a.mu.Unlock()
	if a.Art != nil && db != nil {
		a.Art.SetFallbackResolver(db.ArtFallbackID)
	}
	initial := !a.DBReady.Get()
	a.DBReady.Set(true)
	if len(db.BanlistNames) > 0 {
		a.BanlistNames.Set(db.BanlistNames)
		if cur := a.SelectedBanlist.Get(); !slices.Contains(db.BanlistNames, cur) || (initial && cur == "N/A (Unlimited)") {
			a.SelectedBanlist.Set(db.BanlistNames[0])
		}
		if cur := a.HostBanlist.Get(); cur == "" || (initial && cur == "N/A (Unlimited)") {
			a.HostBanlist.Set(db.BanlistNames[0])
		}
	}
	if curRooms := a.Rooms.Get(); len(curRooms) > 0 {
		needsResolve := false
		for _, rm := range curRooms {
			if !rm.IsPreset && (rm.Banlist == "" || rm.Banlist == "???" || rm.Banlist == "Standard") {
				needsResolve = true
				break
			}
		}
		if needsResolve {
			// Use an already-loaded DB on the UI thread instead of triggering a synchronous cold
			// YGOPro SQLite load during startup.
			resolveDB := db
			if srv, ok := a.selectedServerConfig(); ok && a.onlineCoreKind(srv.IsSrvPro()).DBProfile() == data.DBProfileYGOPro {
				a.mu.RLock()
				if a.YGOProDB != nil {
					resolveDB = a.YGOProDB
				}
				a.mu.RUnlock()
			}
			a.Rooms.Set(data.ResolveRoomBanlists(curRooms, resolveDB))
		}
	}
	if len(db.AllSetnames) > 0 {
		a.DeckAIArchetype.Set(db.AllSetnames)
	}
	// The startup deck may have been opened before the card database arrived.
	db.ResolveDeckIDs(a.CurrentDeck.Get())
	if cur := a.InspectedCard.Get(); cur != nil {
		if refreshed := db.Cards[cur.ID]; refreshed != nil {
			a.InspectedCard.Set(refreshed)
		}
	} else {
		if d := a.CurrentDeck.Get(); d != nil && len(d.Main) > 0 {
			if c := db.Cards[d.Main[0]]; c != nil {
				a.InspectedCard.Set(c)
			}
		}
		if a.InspectedCard.Get() == nil && len(db.Sorted) > 0 {
			a.InspectedCard.Set(db.Sorted[0])
		}
	}
	// Defer initial deck-catalog search (and trigram index build) until Deck Editor is opened
	// so startup/home/duel sessions skip allocating the ~20 MB search index unnecessarily.
	if a.ActiveTab.Get() == TabDeck {
		a.RunSearch()
	}
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
}

func (a *App) persistLastDeck(name string) {
	if a.Config == nil || a.Config.LastDeck == name {
		return
	}
	a.Config.LastDeck = name
	_ = a.Config.Save()
}

// requestDeckSwitch is shared by the picker and organizer. Keep the current
// selection until the new file loads and the player agrees to discard edits.
func (a *App) requestDeckSwitch(name string) {
	if name == "" {
		return
	}
	if cur := a.CurrentDeck.Get(); cur != nil {
		if cur.Name == name {
			return
		}
		if a.DeckDirty.Get() {
			a.SelectedDeck.Set(cur.Name)
			a.pendingDeckName = name
			a.deckSwitchOpen.Set(true)
			return
		}
	}
	a.loadDeckByName(name)
}

func (a *App) loadDeckByName(name string) {
	if name == "" {
		return
	}
	path := filepath.Join(data.DeckDir(a.Root), name+".ydk")
	d, err := data.LoadDeck(path)
	if err != nil {
		if cur := a.CurrentDeck.Get(); cur != nil {
			a.SelectedDeck.Set(cur.Name)
		}
		a.ShowToast(a.Tf("common.load_failed", err.Error()))
		return
	}
	a.clearDeckHistory()
	a.DeckDirty.Set(false)
	a.GetDB().ResolveDeckIDs(d)
	a.setCurrentDeck(d)
	if db := a.GetDB(); db != nil && len(d.Main) > 0 {
		if c := db.Cards[d.Main[0]]; c != nil {
			a.InspectedCard.Set(c)
		}
	}
}

func (a *App) setCurrentDeck(d *data.Deck) {
	a.CurrentDeck.Set(d)
	a.SelectedDeck.Set(d.Name)
	a.SoloPlayerDeck.Set(d.Name)
	a.persistLastDeck(d.Name)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
}

func (a *App) RefreshDeckList(selectName string) {
	names := data.ListDecks(a.Root)
	a.DeckNames.Set(names)
	if selectName != "" && !a.DeckDirty.Get() {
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
		Query:       a.SearchQuery.Get(),
		Category:    cat,
		Attribute:   attr,
		Race:        race,
		Level:       parseOptInt(a.SearchLevel.Get()),
		Scale:       parseOptInt(a.SearchScale.Get()),
		ATKMin:      parseOptInt(a.SearchATKMin.Get()),
		ATKMax:      parseOptInt(a.SearchATKMax.Get()),
		DEFMin:      parseOptInt(a.SearchDEFMin.Get()),
		DEFMax:      parseOptInt(a.SearchDEFMax.Get()),
		SortBy:      a.SearchSort.Get(),
		Banlist:     db.BanlistByName(a.SelectedBanlist.Get()),
		LimitOnly:   limOnly,
		LinkMarkers: a.SearchLinkMask.Get(),
		EffectMask:  a.SearchEffectMask.Get(),
		CNStandard:  a.SearchCNStandard.Get(),
	}, 400)
	if a.SearchFavOnly.Get() {
		favs := a.FavoriteCards.Get()
		subTab := "all"
		if a.FavSubTab != nil {
			subTab = a.FavSubTab.Get()
		}
		favRes := make([]*data.Card, 0, len(favs))
		for _, c := range res {
			if !favs[c.ID] {
				continue
			}
			switch subTab {
			case "handtrap":
				if data.InferDefaultCardRole(c, db) != data.RoleHandtrap {
					continue
				}
			case "breaker":
				if data.InferDefaultCardRole(c, db) != data.RoleBoardbreaker {
					continue
				}
			case "starter":
				if data.InferDefaultCardRole(c, db) != data.RoleStarter {
					continue
				}
			case "extra":
				if !c.IsExtra() {
					continue
				}
			}
			favRes = append(favRes, c)
		}
		res = favRes
	}
	a.SearchResults.Set(res)
	gridRows := make([][]*data.Card, 0, (len(res)+poolColumns-1)/poolColumns)
	for i := 0; i < len(res); i += poolColumns {
		end := min(i+poolColumns, len(res))
		gridRows = append(gridRows, res[i:end])
	}
	a.SearchGridRows.Set(gridRows)
}

// Manual refresh also rechecks the selected duel service. Preset lists
// are local data and can load even when the server is unreachable.
func (a *App) refreshSelectedServer() {
	a.RefreshRooms()
	srv, ok := a.selectedServerConfig()
	if !ok {
		return
	}
	request, idx := a.roomRequest, a.SelectedServer.Get()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		result := data.ProbeServers(ctx, []data.ServerConfig{srv})[0]
		a.uiDo(func() {
			if a.roomRequest != request || a.SelectedServer.Get() != idx {
				return
			}
			srvs := append([]data.ServerConfig(nil), a.Servers.Get()...)
			if idx < len(srvs) {
				srvs[idx] = result
				a.Servers.Set(srvs)
			}
		})
	}()
}

type cachedRoomList struct {
	rooms     []data.RoomInfo
	source    string
	fetchedAt time.Time
}

func (a *App) RefreshRooms() {
	// Only the newest request owns the displayed rooms, including when the
	// user switches back to the original server before a response arrives.
	a.roomRequest++
	request := a.roomRequest
	if a.cancelRooms != nil {
		a.cancelRooms()
	}
	a.RoomError.Set("")
	srv, ok := a.selectedServerConfig()
	if !ok {
		a.Rooms.Set(nil)
		a.RoomSource.Set("")
		a.RoomsLoading.Set(false)
		return
	}
	// Stale-while-revalidate: immediately display cached rooms (up to 15s old) when switching
	// servers while refreshing in the background, eliminating blank-list flicker.
	profile, lang := a.onlineCoreKind(srv.IsSrvPro()).DBProfile(), a.SetLanguage.Get()
	cacheKey := fmt.Sprintf("%s|%s:%d|%s|%s", srv.Name, srv.RoomAddress, srv.RoomListPort, profile, lang)
	if a.roomCache != nil {
		if entry, hit := a.roomCache[cacheKey]; hit && time.Since(entry.fetchedAt) < 15*time.Second {
			a.Rooms.Set(entry.rooms)
			a.RoomSource.Set(entry.source)
		} else {
			a.Rooms.Set(nil)
			a.RoomSource.Set("")
		}
	} else {
		a.Rooms.Set(nil)
		a.RoomSource.Set("")
	}
	a.RoomsLoading.Set(true)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	a.cancelRooms = cancel
	needDB := !srv.IsSrvPro() || srv.RoomListPort > 0
	go func() {
		defer cancel()
		var db *data.CardDB
		if needDB {
			db = a.dbForLanguage(profile, lang)
		}
		rooms, source, err := data.FetchRooms(ctx, srv, db)
		a.uiDo(func() {
			if request != a.roomRequest {
				return
			}
			a.cancelRooms = nil
			a.RoomsLoading.Set(false)
			if err != nil {
				a.RoomError.Set(err.Error())
				return
			}
			if a.roomCache == nil {
				a.roomCache = make(map[string]cachedRoomList, 8)
			}
			a.roomCache[cacheKey] = cachedRoomList{
				rooms:     rooms,
				source:    source,
				fetchedAt: time.Now(),
			}
			a.RoomSource.Set(source)
			a.Rooms.Set(rooms)
		})
	}()
}

// SwitchTab changes screens, enforcing the active-duel navigation lock and updating contextual BGM.
func (a *App) SwitchTab(tab NavTab) {
	if a.DuelActive.Get() && tab != TabDuel {
		a.ShowToast(a.T("common.duel_lock"))
		return
	}
	a.ActiveTab.Set(tab)
	if tab == TabDeck && len(a.SearchResults.Get()) == 0 && a.GetDB() != nil {
		a.RunSearch()
	}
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

func (a *App) ReloadMatchHistory() {
	records := data.LoadMatchHistory(a.Root)
	a.MatchHistory.Set(records)
	a.syncOBSCache()
}

func (a *App) RecordMatch(rec data.MatchRecord) {
	updated, err := data.AppendMatchRecord(a.Root, rec)
	if err == nil {
		a.obsMu.Lock()
		a.obsRecords = append([]data.MatchRecord(nil), updated...)
		a.obsInDuel = false
		a.obsLiveDuel = nil
		a.obsMu.Unlock()
		a.uiDo(func() {
			a.MatchHistory.Set(updated)
			a.RefreshReplays()
			a.syncOBSCache()
		})
	}
}

func (a *App) ResetSessionStats() {
	now := time.Now()
	a.SessionStartedAt.Set(now)
	a.syncOBSCache()
	a.ShowToast("Session stats reset")
}

func (a *App) SetLiveDuelMeta(inDuel bool, deckName, opponent, oppArchetype string) {
	a.obsMu.Lock()
	a.obsInDuel = inDuel
	if strings.TrimSpace(deckName) != "" {
		a.obsActiveDeck = deckName
	}
	a.obsLiveOpp = opponent
	a.obsLiveOppArch = oppArchetype
	if !inDuel {
		a.obsLiveDuel = nil
	}
	a.obsMu.Unlock()
	if a.LiveOpponent != nil && a.LiveOpponent.Get() != opponent {
		a.LiveOpponent.Set(opponent)
	}
	if a.LiveOpponentArchetype != nil && a.LiveOpponentArchetype.Get() != oppArchetype {
		a.LiveOpponentArchetype.Set(oppArchetype)
	}
}

func (a *App) SetLiveDuelScoreboard(live *data.OBSLiveDuel, deck *data.Deck) {
	var dl *data.OBSDecklist
	if deck != nil {
		dl = data.BuildOBSDecklist(deck, a.GetDB())
	}
	a.obsMu.Lock()
	a.obsLiveDuel = live
	if dl != nil {
		a.obsDecklist = dl
	}
	a.obsMu.Unlock()
}

func (a *App) syncOBSCache() {
	var recs []data.MatchRecord
	if a.MatchHistory != nil {
		recs = append([]data.MatchRecord(nil), a.MatchHistory.Get()...)
	}
	var sessStart time.Time
	if a.SessionStartedAt != nil {
		sessStart = a.SessionStartedAt.Get()
	}
	var deck string
	if a.SelectedDeck != nil {
		deck = a.SelectedDeck.Get()
	}
	var inDuel bool
	if a.DuelActive != nil {
		inDuel = a.DuelActive.Get()
	}
	var dl *data.OBSDecklist
	if a.CurrentDeck != nil {
		if cur := a.CurrentDeck.Get(); cur != nil {
			dl = data.BuildOBSDecklist(cur, a.GetDB())
		}
	}
	var streaming bool
	if a.SetStreamingMode != nil {
		streaming = a.SetStreamingMode.Get()
	}
	a.obsMu.Lock()
	a.obsRecords = recs
	a.obsSessionStart = sessStart
	if deck != "" {
		a.obsActiveDeck = deck
	}
	a.obsInDuel = inDuel
	if dl != nil {
		a.obsDecklist = dl
	}
	a.obsStreamingMode = streaming
	a.obsMu.Unlock()
}

func (a *App) IsHideReplayNames() bool {
	return a != nil && a.SetHideNamesInReplays != nil && a.SetHideNamesInReplays.Get()
}

func (a *App) SetActiveReplayMode(active bool) {
	if a == nil {
		return
	}
	a.activeReplayMode = active
}

func (a *App) isActiveReplay() bool {
	return a != nil && a.activeReplayMode
}

func (a *App) DisplayPlayerName(realName string, isOpponent bool) string {
	streaming := a != nil && a.SetStreamingMode != nil && a.SetStreamingMode.Get()
	hideReplayNames := a.IsHideReplayNames() && a.isActiveReplay()
	return data.DisplayReplayPlayerName(realName, isOpponent, streaming, hideReplayNames)
}

func (a *App) buildOBSSnapshot() data.OBSOverlaySnapshot {
	a.obsMu.RLock()
	recs := append([]data.MatchRecord(nil), a.obsRecords...)
	sessStart := a.obsSessionStart
	deck := a.obsActiveDeck
	inDuel := a.obsInDuel
	opp := a.obsLiveOpp
	oppArch := a.obsLiveOppArch
	streaming := a.obsStreamingMode
	var liveCopy *data.OBSLiveDuel
	if a.obsLiveDuel != nil {
		cp := *a.obsLiveDuel
		cp.ActiveLocks = append([]string(nil), a.obsLiveDuel.ActiveLocks...)
		if streaming {
			cp.PlayerName = data.StreamingLocalAlias
			cp.OpponentName = data.StreamingOpponentAlias
		}
		liveCopy = &cp
	}
	dl := a.obsDecklist
	a.obsMu.RUnlock()
	if streaming {
		opp = data.StreamingOpponentAlias
	}
	snap := data.BuildOBSSnapshot(recs, sessStart, deck, inDuel, opp, oppArch)
	if streaming {
		for i := range snap.RecentMatches {
			snap.RecentMatches[i].Opponent = data.StreamingOpponentAlias
		}
	}
	snap.LiveDuel = liveCopy
	snap.Decklist = dl
	return snap
}

func (a *App) SyncOBSOverlay() {
	if a.OBSOverlay == nil {
		return
	}
	a.syncOBSCache()
	if !a.Config.OBSOverlayEnabled {
		_ = a.OBSOverlay.Stop()
		if a.OBSOverlayStatus != nil {
			a.OBSOverlayStatus.Set("Stopped")
		}
		return
	}
	port := a.Config.OBSOverlayPort
	if port < 1024 || port > 65535 {
		port = data.DefaultOBSOverlayPort
	}
	if err := a.OBSOverlay.Start(port); err != nil {
		if a.OBSOverlayStatus != nil {
			a.OBSOverlayStatus.Set("Error: " + err.Error())
		}
		return
	}
	if a.OBSOverlayStatus != nil {
		a.OBSOverlayStatus.Set("Running · " + a.OBSOverlay.URL())
	}
}

func (a *App) coreForDuel(cfg DuelLaunchConfig) duel.CoreKind {
	switch cfg.Mode {
	case "online":
		if cfg.Core != "" {
			return duel.NormalizeCoreKind(cfg.Core)
		}
		if cfg.LocalRoom != nil {
			return duel.CoreYGOPro
		}
		return a.onlineCoreKind(cfg.IsSrvPro)
	case "puzzle", "replay":
		// Puzzle scripts and legacy replay simulation require the v11 API.
		return duel.CoreEDOPro
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Format), "rush") {
		// Rush Duel flags & card scripts require the EDOPro v11 core.
		return duel.CoreEDOPro
	}
	if cfg.Core != "" {
		return duel.NormalizeCoreKind(cfg.Core)
	}
	return a.soloCoreKind()
}

func (a *App) LaunchDuel(cfg DuelLaunchConfig) {
	if a.cancelQuickMatch != nil {
		a.cancelQuickMatchSearch()
	}
	cfg.Core = a.coreForDuel(cfg)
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

func (a *App) activeFontLang() string {
	uiCode := i18n.NormalizeCode(a.SetUILang.Get())
	if uiCode == "zh" || uiCode == "ja" {
		return uiCode
	}
	cardLang := a.SetLanguage.Get()
	if data.IsChineseLang(cardLang) {
		return "zh"
	}
	if data.IsJapaneseLang(cardLang) {
		return "ja"
	}
	return "en"
}

// View renders the Yu-Gi-Oh! native GPU shell. During an active duel, navigation is locked
// and the top bar hides so the Duel Arena commands 100% of the window.
func (a *App) View() {
	theme.RegisterFontsForRoot(a.Root)
	lastFontLang := ui.Untrack(a.activeFontLang)
	ui.Current().SetTheme(theme.NordicThemeForLanguage(lastFontLang))

	// Live font switching when UI language or card language changes (Inter / HarmonyOS Sans SC / Noto Sans JP Medium).
	ui.Effect(func() {
		fontLang := a.activeFontLang()
		if fontLang != lastFontLang {
			lastFontLang = fontLang
			ui.Current().SetTheme(theme.NordicThemeForLanguage(fontLang))
		}
	})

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

	// Persist player nickname immediately whenever edited (Servers bar or Settings) so it survives exit.
	ui.Effect(func() {
		nick := strings.TrimSpace(a.SetNickname.Get())
		if a.Config != nil && nick != "" && a.Config.Nickname != nick {
			a.Config.Nickname = nick
			_ = a.Config.Save()
		}
	})

	// Persist online YGO core selection whenever changed on the Online Servers view.
	lastOnlineCore := onlineCoreConfigKey(a.OnlineCore.Peek())
	ui.Effect(func() {
		key := onlineCoreConfigKey(a.OnlineCore.Get())
		if key == lastOnlineCore {
			return
		}
		lastOnlineCore = key
		if a.Config != nil && a.Config.OnlineCore != key {
			a.Config.OnlineCore = key
			_ = a.Config.Save()
		}
	})

	// Persist UI language selection immediately when switched, and sync card database language
	// to the matching installed pack (English / Chinese (zh-CN) / Japanese (ja)) when the user switches UI language.
	lastUILangCode := i18n.NormalizeCode(a.SetUILang.Peek())
	ui.Effect(func() {
		code := i18n.NormalizeCode(a.SetUILang.Get())
		if a.Config != nil && a.Config.UILanguage != code {
			a.Config.UILanguage = code
			_ = a.Config.Save()
		}
		if code != lastUILangCode {
			lastUILangCode = code
			var wantCardLang string
			switch code {
			case "zh":
				wantCardLang = "Chinese (zh-CN)"
			case "ja":
				wantCardLang = "Japanese (ja)"
			default:
				wantCardLang = "English"
			}
			avail := a.Languages.Get()
			if len(avail) == 0 {
				avail = data.ListLanguages(a.Root)
			}
			for _, opt := range avail {
				if opt == wantCardLang {
					if a.SetLanguage.Get() != wantCardLang {
						a.SetLanguage.Set(wantCardLang)
					}
					break
				}
			}
		}
	})

	// Reload card database immediately whenever Card Language changes (either from Settings or UI language sync).
	lastCardLang := a.SetLanguage.Peek()
	ui.Effect(func() {
		lang := a.SetLanguage.Get()
		if lang == "" || lang == lastCardLang {
			return
		}
		lastCardLang = lang
		if a.Config != nil && a.Config.Language != lang {
			a.Config.Language = lang
			_ = a.Config.Save()
		}
		a.ReloadDBAsync(lang)
		a.ShowToast(a.Tf("settings.reloading_cards", lang))
	})

	// Apply Card Art Style immediately if changed via signal anywhere in the UI.
	lastArtStyle := data.ParseCardArtStyle(a.SetCardArtStyle.Peek())
	ui.Effect(func() {
		st := data.ParseCardArtStyle(a.SetCardArtStyle.Get())
		if st == lastArtStyle {
			return
		}
		lastArtStyle = st
		lang := a.SetLanguage.Get()
		if a.Config != nil && a.Config.CardArtStyle != st {
			a.Config.CardArtStyle = st
			a.Config.PreferOCGArt = st == data.ArtStyleOCG
			_ = a.Config.Save()
		}
		if a.Art != nil && a.Art.EffectiveStyle() != st {
			a.Art.SetArtStyle(st, lang)
		}
	})

	// Persist built-in bot auto-update toggle immediately when switched.
	ui.Effect(func() {
		autoBot := a.SetAutoUpdateBot.Get()
		if a.Config != nil && a.Config.AutoUpdateBot != autoBot {
			a.Config.AutoUpdateBot = autoBot
			_ = a.Config.Save()
		}
	})

	// Persist Solo deck selection immediately so it survives restarts and updates.
	ui.Effect(func() {
		if deckName := a.SoloPlayerDeck.Get(); deckName != "" {
			a.persistLastDeck(deckName)
		}
	})

	type displaySettings struct {
		fullscreen bool
		resolution string
	}
	ui.Watch(func() displaySettings {
		return displaySettings{a.DisplayFullscreen.Get(), a.DisplayResolution.Get()}
	}, func(next, _ displaySettings) {
		cfg := a.Config
		if cfg == nil || (cfg.DisplayFullscreen == next.fullscreen && cfg.DisplayResolution == next.resolution) {
			return
		}
		if a.ApplyDisplay != nil {
			if err := a.ApplyDisplay(next.fullscreen, next.resolution); err != nil {
				a.DisplayFullscreen.Set(cfg.DisplayFullscreen)
				a.DisplayResolution.Set(cfg.DisplayResolution)
				a.ShowToast("Display setting error: " + err.Error())
				return
			}
		}
		cfg.DisplayFullscreen, cfg.DisplayResolution = next.fullscreen, next.resolution
		if err := cfg.Save(); err != nil {
			a.ShowToast(a.Tf("common.save_failed", err.Error()))
		}
	})

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Background(theme.ColorCanvas),
	).Children(func() {
		renderCaptureFrames()
		ui.Dynamic(func() {
			tab := a.ActiveTab.Get()
			if tab == TabDuel {
				return
			}
			if a.Art != nil && a.Art.BGVersion != nil {
				_ = a.Art.BGVersion.Get()
			}
			if bm := a.Art.CustomBackground(); bm != nil {
				ui.Image(bm).Fit(ui.Cover).IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.28))
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
			ui.Dynamic(func() {
				if a.showNavigation() && useRail() {
					a.renderRail()
				}
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0)).Children(func() {
				ui.Dynamic(func() {
					if !a.showNavigation() {
						return
					}
					if useRail() {
						a.renderPageHeader()
					} else {
						a.renderTopBar()
					}
				})

				ui.Box().Style(
					s.Grow(1),
					s.Width(s.Fill),
					s.MinHeight(0),
					s.Overflow(s.Clip),
				).Children(func() {
					ui.Dynamic(func() {
						_ = a.SetUILang.Get()
						switch a.ActiveTab.Get() {
						case TabHome:
							a.renderHome()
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
		})

		ui.Dynamic(func() {
			a.bindShortcut(data.ActionGlobalShortcuts, func() {
				a.ShortcutsOpen.Set(!a.ShortcutsOpen.Get())
			})
		})
		ui.Shortcut(0, ui.KeyEscape, func() {
			a.handleGlobalEscape()
		})

		a.renderDeckAIModal()
		a.renderYDKEModal()
		a.renderSaveAsModal()
		a.renderRenameDeckModal()
		a.renderDeleteDeckModal()
		a.renderDeckSwitchModal()
		a.renderClearDeckConfirmModal()
		a.renderHandTestSettingsModal()
		a.renderConsistencyModal()
		a.renderSidePlansModal()
		a.renderComboGuidesModal()
		a.renderShortcutsModal()
		a.renderEffectFilterModal()
		a.renderHostRoomModal()
		a.renderDirectConnectModal()
		a.renderLockedRoomModal()
		a.renderReplayRenameModal()
		a.renderVideoExportModal()
		a.renderDeckNotesModal()
		a.renderDeckDiffModal()
		a.renderBanlistDiffModal()
		a.renderDeckOrganizerModal()
		a.renderDeckSnapshotsModal()
		a.renderJukeboxModal()
		a.renderCardArtLightbox()
		a.renderEscMenuModal()
		a.renderFullSettingsModal()
		a.renderSyncBanner()
		a.renderToast()
		a.renderFPSOverlay()
	})
}

func (a *App) renderTopBar() {
	ui.Dynamic(func() {
		width := ui.Current().Size().Get().Width
		if width < 1000 {
			// Reserve a separate row for navigation when the utilities would crowd the tabs.
			ui.Column().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Background(theme.WorkspaceGlass),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.NeosRim),
				s.Gap(0),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(40),
					s.Padding(0, theme.Sp3),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.BorderSubtle),
				).Children(func() {
					ui.ButtonBase().Label("EDOPROMOD").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.Sp2), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.SwitchTab(TabHome)
					}).Children(func() {
						ui.Box().Style(s.Width(20), s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
							theme.PaintMillenniumEmblem(p, r)
						})
						ui.Text("EDOPROMOD").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					})
					a.renderHeaderUtilities(width)
				})

				ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Gap(0)).Children(func() {
					a.renderNavTabs(true)
				})
			})
			return
		}

		// Keep the workspace at full height on laptops by collapsing utility labels first.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(50),
			s.Shrink(0),
			ui.GradientFill(&theme.TopBarGradient),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.NeosRim),
			s.Padding(0, theme.Sp4),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(s.Fill)).Children(func() {
				ui.ButtonBase().Label("EDOPROMOD").Style(
					s.Direction(s.Horizontal),
					s.Align(s.Center),
					s.Gap(theme.Sp2),
					s.Padding(theme.Sp1, theme.Sp2),
					s.Radius(7),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.ColorSurfaceHover)),
				).OnClick(func() {
					a.SwitchTab(TabHome)
				}).Children(func() {
					ui.Box().Style(
						s.Width(28),
						s.Height(28),
						s.Radius(7),
						s.Background(theme.AccentSubtle),
						s.BorderWidth(1),
						s.BorderColor(theme.AccentBorder),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Box().Style(s.Width(18), s.Height(18)).Draw(func(p *ui.Painter, r ui.Rect) {
							theme.PaintMillenniumEmblem(p, r)
						})
					})
					ui.Text("EDOPROMOD").Style(
						s.FontSize(14.5),
						s.FontWeight(s.Bold),
						s.LetterSpacing(0.8),
						s.TextColor(theme.ColorInk),
					)
				})
				ui.Box().Style(s.Width(1), s.Height(20), s.Background(theme.BorderSubtle), s.Margin(0, theme.Sp2))
				a.renderNavTabs(false)
			})
			a.renderHeaderUtilities(width)
		})
	})
}

var navItems = []struct {
	tab  NavTab
	icon *ui.SVG
	key  string
}{
	{TabHome, theme.IconHome, "nav.home"},
	{TabServers, theme.IconGlobe, "nav.servers"},
	{TabSolo, theme.IconSwords, "nav.solo"},
	{TabDeck, theme.IconCards, "nav.decks"},
	{TabReplays, theme.IconPlay, "nav.replays"},
	{TabDuel, theme.IconSparkles, "nav.duel"},
}

func (a *App) renderNavTabs(stacked bool) {
	for _, item := range navItems {
		if item.tab == TabDuel && !a.DuelActive.Get() && a.ActiveTab.Get() != TabDuel {
			continue
		}
		if stacked {
			a.compactNavTab(item.tab, item.icon, a.T(item.key))
		} else {
			a.topTab(item.tab, item.icon, a.T(item.key))
		}
	}
}

func (a *App) renderHeaderUtilities(width float32) {
	iconsOnly := width < 1200
	ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1), s.Shrink(0)).Children(func() {
		a.renderInlineTopFPS()
		if width >= 350 {
			a.renderClockPill()
		}
		if !a.isCompact() {
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(theme.BorderSubtle), s.Margin(0, 2))
			ui.Select(a.SetUILang, i18n.Options()).Label(a.T("settings.ui_language")).Style(s.Width(112), s.MinWidth(0))
		}
		music := func() { a.JukeboxOpen.Set(!a.JukeboxOpen.Get()) }
		if iconsOnly {
			a.renderUtilityIcon(theme.IconMusic, a.T("nav.jukebox"), theme.ColorAccent, music)
		} else {
			ui.ButtonBase().Label(a.T("nav.jukebox")).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Height(32), s.Padding(0, 10), s.Radius(7),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover)),
			).OnClick(music).Children(func() {
				ui.Icon(theme.IconMusic).Style(s.Width(14), s.Height(14), s.TextColor(theme.ColorAccent))
				ui.Text(a.T("nav.jukebox")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Medium), s.TextColor(theme.InkSecondary))
			})
		}
		ui.Dynamic(func() {
			if a.AudioMuted.Get() {
				a.renderUtilityIcon(theme.IconMuted, a.T("jukebox.unmute"), theme.InkMuted, a.ToggleMute)
			} else {
				a.renderUtilityIcon(theme.IconVolume, a.T("jukebox.mute"), theme.InkSecondary, a.ToggleMute)
			}
		})
		if iconsOnly {
			ui.Dynamic(func() {
				col := theme.InkSecondary
				if a.ActiveTab.Get() == TabSettings {
					col = theme.ColorAccent
				}
				a.renderUtilityIcon(theme.IconSettings, a.T("nav.settings"), col, func() { a.SwitchTab(TabSettings) })
			})
		} else {
			a.topTab(TabSettings, theme.IconSettings, a.T("nav.settings"))
		}
		if a.Exit != nil {
			a.renderUtilityIcon(theme.IconExit, a.T("home.exit"), theme.StatusCrimson, a.Exit)
		}
	})
}

func (a *App) renderUtilityIcon(icon *ui.SVG, label string, col s.Color, onClick func()) {
	ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(34),
		s.Height(34), s.Shrink(0),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.ColorSurfaceHover)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(col))
	})
}

func (a *App) compactNavTab(tab NavTab, icon *ui.SVG, label string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		fg := theme.InkSecondary
		borderB := s.Transparent
		bg := s.Transparent
		weight := s.Medium
		if active {
			fg = theme.NeosGold
			borderB = theme.NeosGold
			bg = theme.AccentSubtle
			weight = s.Semibold
		}
		ui.ButtonBase().Label(label).Style(
			s.Direction(s.Horizontal), s.Gap(6),
			s.Width(0),
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Background(bg),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(0, 0, 2, 0),
			s.BorderColor(borderB),
			s.Cursor(s.CursorPointer),
		).OnClick(func() {
			a.SwitchTab(tab)
		}).Children(func() {
			if ui.Current().Size().Get().Width >= 600 {
				ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(fg))
			}
			ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(weight), s.TextColor(fg), s.SingleLine(true))
		})
	})
}

func (a *App) topTab(tab NavTab, icon *ui.SVG, label string) {
	ui.Dynamic(func() {
		active := a.ActiveTab.Get() == tab
		fg := theme.InkSecondary
		iconCol := theme.InkMuted
		bg := s.Transparent
		borderCol := s.Transparent
		hoverBg := theme.ColorSurfaceHover
		weight := s.Medium
		if active {
			fg = theme.NeosGold
			iconCol = theme.NeosGold
			bg = theme.AccentSubtle
			borderCol = theme.AccentBorder
			hoverBg = theme.AccentSubtle
			weight = s.Semibold
		}
		pad := theme.Sp3
		if ui.Current().Size().Get().Width < 1200 {
			pad = 6
		}
		ui.ButtonBase().Label(label).Style(
			s.Height(34),
			s.Padding(0, pad),
			s.Radius(9),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(borderCol),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(hoverBg), s.BorderColor(theme.NeosSignal.Alpha(0.45))),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true}),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			if active {
				p.Line(r.X+10, r.Y+1, r.X+r.W-10, r.Y+1, 1.2, theme.NeosGold.Alpha(0.75))
			}
		}).OnClick(func() {
			a.SwitchTab(tab)
		}).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				if icon != nil {
					ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(iconCol))
				}
				ui.Text(label).Style(
					s.FontSize(14),
					s.FontWeight(weight),
					s.TextColor(fg),
				)
			})
		})
	})
}

func (a *App) renderSyncBanner() {
	ui.Dynamic(func() {
		msg := a.SyncBanner.Get()
		if msg == "" {
			return
		}
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(theme.Sp4),
			s.Bottom(theme.Sp4),
			s.Background(theme.NeosFieldGlass),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(10),
			s.Padding(theme.Sp2, theme.Sp3),
			s.Shadow(theme.SoftCardShadow),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X+10, r.Y+1, r.X+r.W-10, r.Y+1, 1, theme.NeosRimTop.Alpha(0.55))
		}).Children(func() {
			ui.Text("⟳ "+msg).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
		})
	})
}

func toastSemanticColor(msg string) s.Color {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "fail") || strings.Contains(low, "error") || strings.Contains(low, "disconnect") ||
		strings.Contains(low, "invalid") || strings.Contains(low, "reject") || strings.Contains(low, "offline") ||
		strings.Contains(low, "cannot") || strings.Contains(low, "unable"):
		return theme.DuelCrimson
	case strings.Contains(low, "saved") || strings.Contains(low, "copied") || strings.Contains(low, "updated") ||
		strings.Contains(low, "installed") || strings.Contains(low, "restored") || strings.Contains(low, "complete") ||
		strings.Contains(low, "exported") || strings.Contains(low, "ready"):
		return theme.StatusEmerald
	default:
		return theme.ColorAccent
	}
}

func (a *App) renderToast() {
	ui.Dynamic(func() {
		msg := a.ToastMsg.Get()
		if msg == "" {
			return
		}
		ui.OnCleanup(ui.Current().After(3*time.Second, func() { a.ToastMsg.Set("") }))
		col := toastSemanticColor(msg)
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(64),
			s.Right(theme.Sp4),
		).Children(func() {
			ui.Row().Style(
				s.Background(theme.NeosFieldGlass),
				s.BorderWidth(1),
				s.BorderColor(col.Alpha(0.75)),
				s.Radius(10),
				s.Padding(theme.Sp2, theme.Sp3),
				s.Align(s.Center),
				s.Gap(8),
				s.Shadow(theme.ModalCardShadow),
				s.Enter(s.Opacity(0), s.Y(-8), s.Scale(0.96)),
				s.Exit(s.Opacity(0), s.Y(-6), s.Scale(0.96)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X+10, r.Y+1, r.X+r.W-10, r.Y+1, 1, theme.NeosRimTop.Alpha(0.55))
			}).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col), s.Shrink(0))
				ui.Text(msg).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(col))
			})
		})
	})
}

func (a *App) renderInlineTopFPS() {
	ui.Dynamic(func() {
		if !a.SetShowFPS.Get() || a.isCompact() {
			return
		}
		ui.Box().IgnoreInput(true).Style(
			s.Width(52),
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
			lbl := "60 FPS"
			if a.fpsValue > 0 {
				lbl = fmt.Sprintf("%d FPS", a.fpsValue)
			}
			l := p.ShapeText(lbl, s.Of(s.Font(theme.UIFontMono), s.FontSize(11), s.FontWeight(s.Medium)), 0)
			p.Text(l, r.X+(r.W-l.Width)*0.5, r.Y+(r.H-l.Height)*0.5, theme.InkMuted)
		})
	})
}

func (a *App) renderFPSOverlay() {
	ui.Dynamic(func() {
		inDuel := a.ActiveTab.Get() == TabDuel && (a.DuelActive.Get() || a.DuelViewFunc != nil)
		if !inDuel || !a.SetShowFPS.Get() || compactDuel() {
			return
		}
		top := float32(44)
		if a.duelLayout() != data.LayoutArena {
			top = 72
		}
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute),
			s.Right(theme.Sp2),
			s.Top(top),
			s.Width(58),
			s.Height(18),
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
			lbl := "60 FPS"
			if a.fpsValue > 0 {
				lbl = fmt.Sprintf("%d FPS", a.fpsValue)
			}
			p.Fill(r, theme.NeosFieldGlass, 5)
			p.Border(r, theme.NeosRim.Alpha(0.65), 1, 5)
			l := p.ShapeText(lbl, s.Of(s.Font(theme.UIFontMono), s.FontSize(10.5), s.FontWeight(s.Semibold)), 0)
			p.Text(l, r.X+(r.W-l.Width)*0.5, r.Y+(r.H-l.Height)*0.5, theme.InkSecondary)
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
		ui.Text(a.T("duel.no_active")).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.PrimaryButton(a.T("duel.solo_duel")).OnClick(func() { a.SwitchTab(TabSolo) })
			ui.Button(a.T("nav.servers")).OnClick(func() { a.SwitchTab(TabServers) })
		})
	})
}

func (a *App) noAnimations() bool {
	return a != nil && a.SetNoAnimations != nil && a.SetNoAnimations.Get()
}

func (a *App) effectiveDuelPaceScale(paceMode string) float64 {
	if a.noAnimations() {
		return 0
	}
	return duel.PaceScaleForMode(paceMode)
}

func newSliceSignal[T any](v []T) *ui.Signal[[]T] {
	return ui.NewSignalFunc(v, func(_, _ []T) bool { return false })
}
