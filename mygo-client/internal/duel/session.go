package duel

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

type cachedBotDeck struct {
	Deck *data.Deck
	Path string
}

var (
	botDeckCacheMu sync.RWMutex
	botDeckCache   = map[string]cachedBotDeck{}
)

// ClearBotDeckCache evicts cached auto-built bot decks and in-memory learned combo state (e.g. after an EDOPBot sidecar update).
func ClearBotDeckCache() {
	botDeckCacheMu.Lock()
	botDeckCache = map[string]cachedBotDeck{}
	botDeckCacheMu.Unlock()
	ClearLearnedComboCache()
}

func botDeckCacheKey(archetype, format string, core CoreKind, list *data.Banlist, casual bool) string {
	var hash uint32
	if list != nil {
		hash = list.Hash
	}
	casualTag := ""
	if casual {
		casualTag = "|casual"
	}
	return fmt.Sprintf("%s|%s|%s|%08x%s", strings.ToLower(strings.TrimSpace(archetype)), strings.ToLower(strings.TrimSpace(format)), core, hash, casualTag)
}

func writeTempBotDeck(key string, deck *data.Deck) string {
	if deck == nil || len(deck.Main) == 0 {
		return ""
	}
	dir := filepath.Join(os.TempDir(), "edopromod_bot_decks")
	_ = os.MkdirAll(dir, 0o755)
	name := data.SanitizeDeckName(strings.ReplaceAll(key, "|", "_"))
	if name == "" {
		name = "bot_deck"
	}
	dest := filepath.Join(dir, name+".ydk")
	cp := deck.Clone()
	cp.Path = dest
	if err := data.SaveDeck(cp); err != nil {
		return ""
	}
	return dest
}

// Session manages Solo Bot Duels, Online/SrvPro TCP Duels, Deck Hand Tests, Lua Puzzles, and .yrpX Replays.
type Session struct {
	mu                   sync.Mutex
	Root                 string
	Mode                 string   // "solo", "online", "handtest", "puzzle", "replay"
	CoreKind             CoreKind // engine or server protocol used for this duel
	hostedRoom           *roomProcess
	HostedPort           int
	State                *DuelState
	native               DuelEngine
	botBridge            *BotBridge
	playerBotBridge      *BotBridge // EDOPBot sidecar driving LocalPlayer in CPU vs CPU mode
	botThinkMs           int
	botReadyCh           chan struct{}
	botPending           bool
	lastOppPromptPkt     RawPacket
	lastOppPromptPlayer  int
	pumpContinues        int
	botSidecarResponses  int
	botTactics           botTactics
	openingCompared      bool
	openingCheck         OpeningCheck
	recovery             *openingHistory
	recoveryMatches      int
	recoveryPlans        int
	botFallbackResponses int
	botRetryRecoveries   int
	botSidecarTimeouts   int
	botBattleOverrides   int
	botLatenciesMs       []float64
	asyncPump            bool
	pumping              bool
	stopCh               chan struct{}
	paceScale            float64 // 0 = instant (headless/tests); >0 = live step-by-step action pacing multiplier
	openingDone          bool    // true once initial Turn-1 opening hands are dealt
	AutoPilot            bool    // Live CPU Take Over mode: AI automatically plays LocalPlayer's prompts (online & solo)
	onlineBotStep        int     // per-phase loop guard counter for online AutoPilot
	onlineRetries        int     // consecutive MsgRetry counter to auto-pause online AutoPilot if server rejects moves
	netCli               *NetClient
	chatOut              chan ChatMessage
	disconnected         bool
	closed               bool
	onChange             func()

	// Chain prompt policy: "auto", "on", "smart", "off", plus Random Delay Chain, Hold A/S/Mouse, Auto-Reset, Blind Auto-Pick & Auto-Place
	ChainMode             string
	StartDuelChainMode    string               // initial ChainMode applied on MsgStart ("", "auto", "off", "on", "smart")
	AutoResetChainOn      bool                 // auto-reset ChainMode from "on" back to default after a chain window/phase
	MouseHoldChain        bool                 // hold RMB to suppress chains, MMB/Side to force/bluff chains
	AutoPickBlindFacedown bool                 // auto-resolve blind random face-down PromptSelectCard prompts
	AutoSkipSingleTarget  bool                 // auto-confirm mandatory 1-target card/tribute prompts
	AutoMonsterPlace      bool                 // auto-place Monster cards on MsgSelectPlace
	AutoSTPlace           bool                 // auto-place Spell/Trap cards on MsgSelectPlace
	RandomizePlace        bool                 // randomize legal open zones when auto-placing
	DelayChain            bool                 // randomized 0.5–2.5s anti-tell delay on auto-declined chain windows
	chainHoldOverride     string               // optional programmatic/UI hold override ("", "force", "suppress")
	chainHoldSuppressed   bool                 // true while typing in chat input so A/S don't misfire
	delayChainFn          func() time.Duration // optional test hook; defaults to RandomChainDelay

	// Replay recording (all local & online game packets)
	replaySaveMu        sync.Mutex
	Recorded            []RawPacket
	openingShuffle      *openingShuffle
	secondOpening       []uint32 // pending seat 1 draw if seat 0 opens Exodia
	ServerReplay        []byte
	AutoSaveReplay      bool
	AutoSaveReplayLimit int
	ReplaySaveFormat    string // "yrpX" or "yrp3d"
	LastSavedReplayPath string
	autoSaved           bool
	lastAutoSavePath    string

	// Captured solo opening deal for YgoMaster-style "Retry Exact Same Hand"
	dealtPlayer     *data.Deck
	dealtBot        *data.Deck
	dealtPlayerTeam uint8
	dealtStartHand  int

	// Replay playback state
	ReplayFile    *ReplayFile
	ReplayIdx     int
	ReplayPaused  bool
	ReplaySpeed   int // 0=0.5x, 1=1x, 15=1.5x, 2=2x, 4=4x
	ReplaySwapped bool
	replayStop    chan struct{}

	// Online Waiting Room & Side Decking state
	Lobby                LobbyState
	ActiveDeck           *data.Deck
	BaseDeck             *data.Deck // Game 1 deck snapshot for 1-click Reset Side
	AutoReady            bool
	autoReadySent        bool
	autoStartSent        bool
	reconnectCfg         *OnlineReconnectConfig
	reconnectPhase       ReconnectPhase
	reconnectAttempt     int
	autoReconnectRunning bool
	reconnectFactory     func(cfg OnlineReconnectConfig) (*NetClient, func(*NetClient))

	// Hand Test deterministic undo replay state
	handTestInit    *handTestSnapshot
	handTestHistory []handTestStep
}

type handTestSnapshot struct {
	seed        [32]byte
	coreKind    CoreKind
	db          *data.CardDB
	flags       uint64
	startLP     int
	startHand   int
	playerName  string
	deckName    string
	deal0       *data.Deck
	deal1       *data.Deck
	baseDeal1   *data.Deck
	injectedOpp []uint32
}

type handTestStep struct {
	resp   []byte
	isUser bool
}

// SoloOptions configures a local Solo Bot Duel (EDOPBot sidecar or built-in fallback AI).
type SoloOptions struct {
	Title                string
	PlayerName           string
	PlayerDeck           *data.Deck
	BotDeck              *data.Deck
	BotDeckPath          string
	BotArchetype         string
	Format               string
	Banlist              *data.Banlist // nil for unrestricted practice
	DisableAutoSave      bool
	AutoSaveReplayLimit  int
	ReplaySaveFormat     string // "yrpX" or "yrp3d"
	StartLP              int
	StartHand            int
	GoFirstMode          string // "first", "second", "rps"
	NoShuffle            bool
	Core                 CoreKind // defaults to Fluorohydride
	BotEngine            string   // "edopbot" (default) or "builtin"
	BotThinkMs           int      // sidecar search budget in milliseconds
	BotStyle             string
	BotExplain           bool
	PreviousResponses    SoloResponses
	BotTraceDir          string   // optional EDOPBot -trace-dir for per-decision JSONL traces
	PlayerBotTraceDir    string   // optional separate CPU vs CPU candidate traces
	AsyncPump            bool     // true when caller has a thread-safe UI dispatcher
	PaceScale            float64  // 0 = instant (tests); >0 = step-by-step action pacing multiplier
	PlayerStartingHand   []uint32 // optional card codes guaranteed at top of player's deck
	OpponentStartingHand []uint32 // optional card codes guaranteed at top of opponent's deck
	InjectOpponentHand   bool     // inject missing opponent starting hand cards (e.g., handtrap presets)
	PeekOpponentHand     bool     // start with visual opponent hand peek enabled
	TakeOverOpponent     bool     // start with manual opponent takeover enabled
	DualControl          bool     // 左右互搏: control both Player 1 and Player 2 manually
	PassOnlyWall         bool     // 木桩: opponent passively passes turns without interrupting
	CPUvsCPU             bool     // Watch CPU vs CPU (EDOPBot vs EDOPBot with built-in AI fallback)
	CasualAI             bool     // Staple-Trimmed Casual AI: strip competitive handtraps/floodgates from AI deck
}

// HandTestOptions configures a solitaire Hand Test session with optional practice overrides.
type HandTestOptions struct {
	Core                 CoreKind
	PlayerName           string
	Deck                 *data.Deck
	OpponentDeck         *data.Deck // defaults to Deck when nil
	StartLP              int
	StartHand            int
	Rule                 string
	NoShuffle            bool
	PlayerStartingHand   []uint32
	OpponentStartingHand []uint32
	InjectOpponentHand   bool
	PeekOpponentHand     bool
	TakeOverOpponent     bool
}

// PrepareDeckWithStartingHand returns a cloned deck where cards matching wanted (up to the
// copies actually present in deck.Main) are placed at the front of Main so ocgcore draws them
// first in the opening hand. Remaining cards are optionally Fisher-Yates shuffled.
func PrepareDeckWithStartingHand(deck *data.Deck, wanted []uint32, shuffleRest bool) *data.Deck {
	if deck == nil {
		return nil
	}
	if len(wanted) == 0 {
		if shuffleRest {
			return ShuffleDeckMain(deck)
		}
		return deck.Clone()
	}
	remaining := append([]uint32(nil), deck.Main...)
	picked := make([]uint32, 0, len(wanted))
	for _, want := range wanted {
		if want == 0 {
			continue
		}
		for i, code := range remaining {
			if code == want {
				picked = append(picked, code)
				remaining = append(remaining[:i], remaining[i+1:]...)
				break
			}
		}
	}
	if shuffleRest && len(remaining) > 1 {
		tmp := &data.Deck{Main: remaining}
		remaining = ShuffleDeckMain(tmp).Main
	}
	out := deck.Clone()
	out.Main = make([]uint32, 0, len(picked)+len(remaining))
	out.Main = append(out.Main, picked...)
	out.Main = append(out.Main, remaining...)
	return out
}

func localSoloTeams(goFirstMode string, rpsBit uint8) (playerTeam, opponentTeam uint8) {
	if goFirstMode == "second" || (goFirstMode == "rps" && rpsBit&1 != 0) {
		return 1, 0
	}
	return 0, 1
}

const (
	DuelPaceSlow   = "slow"
	DuelPaceNormal = "normal"
	DuelPaceFast   = "fast"
	DuelPaceTurbo  = "turbo"
)

// PaceScaleForMode converts a persisted duel pace mode ("slow", "normal", "fast", "turbo")
// into a step-by-step action delay multiplier.
func PaceScaleForMode(mode string) float64 {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case DuelPaceSlow:
		return 1.45
	case DuelPaceFast:
		return 0.45
	case DuelPaceTurbo:
		return 0.08
	default:
		return 1.0
	}
}

// SetPaceScale updates the live step-by-step action pacing multiplier (0 = instant).
func (s *Session) SetPaceScale(scale float64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if scale < 0 {
		scale = 0
	}
	s.paceScale = scale
	s.mu.Unlock()
}

// PaceScale returns the current step-by-step action pacing multiplier.
func (s *Session) PaceScale() float64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	v := s.paceScale
	s.mu.Unlock()
	return v
}

// SetAsyncPump toggles background goroutine pumping for local ocgcore sessions.
func (s *Session) SetAsyncPump(async bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.asyncPump = async
	s.mu.Unlock()
}

// IsPumping reports whether a local duel step loop is currently running.
func (s *Session) IsPumping() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	v := s.pumping
	s.mu.Unlock()
	return v
}

// StartLocalSolo boots a full MR5 local duel directly on ocgcore.dll with a tactical AI opponent.
func StartLocalSolo(
	root string,
	db *data.CardDB,
	runner *deckopt.Runner,
	title, playerName string,
	playerDeck, botDeck *data.Deck,
	botArchetype, format string,
	startLP int,
	goFirst string,
	onChange func(),
) (*Session, error) {
	return StartLocalSoloWithOptions(root, db, runner, SoloOptions{
		Title:        title,
		PlayerName:   playerName,
		PlayerDeck:   playerDeck,
		BotDeck:      botDeck,
		BotArchetype: botArchetype,
		Format:       format,
		StartLP:      startLP,
		GoFirstMode:  goFirst,
		BotEngine:    "edopbot",
		BotThinkMs:   400,
	}, onChange)
}

// SoloFormatDuelRules maps a Solo Duel format preset (ocg, tcg, md, goat, edison) to
// its Master Rule (duelFlags, forbiddenTypes, duelRule).
func SoloFormatDuelRules(format string) (uint64, uint32, uint8) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "goat":
		f, forb := data.HostMasterRuleFlags("GOAT")
		return f, forb, 1
	case "edison":
		f, forb := data.HostMasterRuleFlags("Edison")
		return f, forb, 1
	case "rush":
		f, forb := data.HostMasterRuleFlags("Rush")
		return f, forb, 6
	default:
		return DUEL_MODE_MR5, 0, 5
	}
}

// StartLocalSoloWithOptions boots a local Solo Duel using edopbot.exe (with automatic fallback to built-in AI).
func StartLocalSoloWithOptions(
	root string,
	db *data.CardDB,
	runner *deckopt.Runner,
	opts SoloOptions,
	onChange func(),
) (*Session, error) {
	coreKind := NormalizeCoreKind(opts.Core)
	if err := data.ValidateDeckFormatMatch("Player", opts.PlayerDeck, db, opts.Format); err != nil {
		return nil, err
	}
	if err := CheckSoloBanlist("Player", opts.PlayerDeck, db, opts.Banlist); err != nil {
		return nil, err
	}
	if _, err := LoadYGOProCore(root); err != nil {
		return nil, err
	}
	if opts.StartLP <= 0 {
		opts.StartLP = 8000
	}
	startHand := opts.StartHand
	if startHand <= 0 {
		if strings.EqualFold(strings.TrimSpace(opts.Format), "rush") {
			startHand = 4
		} else {
			startHand = 5
		}
	}
	if startHand > 7 {
		startHand = 7
	}
	if opts.BotThinkMs <= 0 {
		opts.BotThinkMs = 400
	}
	playerDeck := opts.PlayerDeck
	botDeck := opts.BotDeck
	botDeckPath := strings.TrimSpace(opts.BotDeckPath)
	botArch := strings.TrimSpace(opts.BotArchetype)
	isRushSolo := strings.EqualFold(strings.TrimSpace(opts.Format), "rush")
	cacheKey := botDeckCacheKey(botArch, opts.Format, coreKind, opts.Banlist, opts.CasualAI)
	if botDeck == nil && botDeckPath != "" {
		if loaded, lErr := data.LoadDeck(botDeckPath); lErr == nil && loaded != nil && len(loaded.Main) > 0 {
			botDeck = loaded
		}
	}
	if isRushSolo && botDeck == nil {
		playerName := ""
		if playerDeck != nil {
			playerName = playerDeck.Name
		}
		botDeck = data.DefaultRushBotDeck(playerName)
		botArch = ""
	}
	if botDeck != nil {
		if err := data.ValidateMatchupDecks(playerDeck, botDeck, db, opts.Format); err != nil {
			return nil, err
		}
	}
	// Reuse cached auto-built bot decks across rematches/restarts for instant startup.
	if !isRushSolo && botDeck == nil && botArch != "" {
		botDeckCacheMu.RLock()
		cached, ok := botDeckCache[cacheKey]
		botDeckCacheMu.RUnlock()
		if ok && cached.Deck != nil && len(cached.Deck.Main) > 0 {
			botDeck = cached.Deck.Clone()
			if cached.Path != "" {
				if _, stErr := os.Stat(cached.Path); stErr == nil {
					botDeckPath = cached.Path
					botArch = ""
				}
			}
		}
	}

	if opts.DualControl {
		opts.TakeOverOpponent = true
		opts.PeekOpponentHand = true
		opts.BotEngine = "builtin"
	}
	if opts.PassOnlyWall {
		opts.BotEngine = "builtin"
	}
	// When CasualAI (staple-trimmed) is requested with an archetype auto-build (e.g., PvE Tower F1-F3),
	// pre-build via deckopt so TrimCompetitiveStaples actually runs BEFORE EDOPBot loads the deck.
	if opts.CasualAI && botDeck == nil && botArch != "" {
		r := runner
		if r == nil && root != "" {
			r = deckopt.NewRunner(root)
		}
		if r != nil && r.Available() {
			var casualListDir string
			if opts.Banlist != nil {
				if dir, err := os.MkdirTemp("", "edopromod-casual-list-*"); err == nil {
					if writeSoloBanlist(dir, opts.Format, opts.Banlist) == nil {
						casualListDir = dir
					}
					defer os.RemoveAll(dir)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			res := r.Run(ctx, deckopt.Request{
				Action:     deckopt.ActionAutoBuild,
				Query:      botArch,
				LflistsDir: casualListDir,
				Format:     opts.Format,
				MainSize:   40,
				SideSize:   0,
				SimHands:   8,
			})
			cancel()
			if res.Success && res.OutputDeck != nil && len(res.OutputDeck.Main) > 0 {
				botDeck = res.OutputDeck
				botArch = ""
			}
		}
	}
	if opts.CasualAI && botDeck != nil && len(botDeck.Main) > 0 {
		trimmed, removed := TrimCompetitiveStaplesWithBanlist(botDeck, db, opts.Banlist)
		if removed > 0 && trimmed != nil {
			botDeck = trimmed
			if p := writeTempBotDeck("casual_"+cacheKey, botDeck); p != "" {
				botDeckPath = p
				botArch = ""
				botDeckCacheMu.Lock()
				botDeckCache[cacheKey] = cachedBotDeck{Deck: botDeck.Clone(), Path: p}
				botDeckCacheMu.Unlock()
			}
		}
	}
	// When opponent handtraps are injected (e.g. Hand-Trap Sparring or Solo Practice presets),
	// ensure EDOPBot receives a decklist that already includes the injected cards.
	if opts.InjectOpponentHand && len(opts.OpponentStartingHand) > 0 {
		if botDeck == nil && botArch == "" && playerDeck != nil && len(playerDeck.Main) > 0 {
			botDeck = playerDeck.Clone()
		}
		if botDeck != nil && len(botDeck.Main) > 0 {
			injectedPreview := PrepareDeckWithStartingHandForce(botDeck, opts.OpponentStartingHand, false, true)
			if p := writeTempBotDeck("solo_injected_bot", injectedPreview); p != "" {
				botDeckPath = p
				botArch = ""
			}
		}
	}

	playerDisplayName := opts.PlayerName
	botDisplayName := "EDOPBot"
	useEDOPBot := opts.BotEngine != "builtin" && !isRushSolo
	if opts.CPUvsCPU {
		if useEDOPBot {
			playerDisplayName = "EDOPBot P1"
			botDisplayName = "EDOPBot P2"
		} else {
			playerDisplayName = "CPU P1"
			botDisplayName = "CPU P2"
		}
	} else if opts.DualControl {
		botDisplayName = "Player 2 (Dual-Control)"
	} else if opts.PassOnlyWall {
		botDisplayName = "Practice Wall (Pass-Only)"
	} else if !useEDOPBot {
		botDisplayName = "CPU"
	} else if opts.CasualAI {
		botDisplayName = "EDOPBot (Casual)"
	}
	st := NewDuelState(db, opts.Title, playerDisplayName, botDisplayName, opts.StartLP)
	st.SetScriptRoot(root)

	// Decide Random once, before starting either CPU. A sidecar's turn-order
	// preference or a failed startup must not change the host's draw.
	var rpsBit uint8
	if opts.GoFirstMode == "rps" {
		rpsBit = uint8(rand.IntN(2))
	}
	playerTeam, botTeam := localSoloTeams(opts.GoFirstMode, rpsBit)
	opponentOrder, playerOrder := "first", "second"
	if playerTeam == 1 {
		opponentOrder, playerOrder = "second", "first"
	}
	// Fast path: when human goes first and we already have both decks, boot ocgcore immediately (~15ms)
	// and connect EDOPBot concurrently in the background while Turn 1 renders!
	canInstantAsyncBot := useEDOPBot &&
		!opts.CPUvsCPU &&
		opts.AsyncPump &&
		playerTeam == 0 &&
		botDeck != nil && len(botDeck.Main) > 0

	flags, forbiddenTypes, duelRule := SoloFormatDuelRules(opts.Format)
	hasCustomHands := len(opts.PlayerStartingHand) > 0 || len(opts.OpponentStartingHand) > 0
	if opts.NoShuffle || hasCustomHands {
		flags |= DUEL_PSEUDO_SHUFFLE
	}
	st.DuelFlags = flags
	st.PeekOpponentHand = opts.PeekOpponentHand
	st.TakeOverOpponent = opts.TakeOverOpponent
	st.DualControl = opts.DualControl
	st.PassOnlyWall = opts.PassOnlyWall
	st.CPUvsCPU = opts.CPUvsCPU
	st.botReads.responses = opts.PreviousResponses
	st.AutoPilot = opts.CPUvsCPU

	var listDir string
	botFormat := opts.Format
	// Whenever a pre-loaded in-memory botDeck has no on-disk path (e.g. Retry Same Hand going second),
	// write it to a temp .ydk before launching EDOPBot synchronously so BuildEdopbotArgs never falls
	// back to `-autobuild Blue-Eyes` and overwrites botDeck.
	if botDeck != nil && len(botDeck.Main) > 0 && botDeckPath == "" && botArch == "" {
		if p := writeTempBotDeck("solo_active_bot", botDeck); p != "" {
			botDeckPath = p
			botFormat = "none"
		}
	}
	if opts.Banlist != nil && botArch == "" {
		// A file deck is checked locally; don't also impose the bot's
		// bundled list for a different release of the same format.
		botFormat = "none"
	}
	if opts.Banlist != nil && botArch != "" {
		dir, err := os.MkdirTemp("", "edopromod-solo-list-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		if err := writeSoloBanlist(dir, opts.Format, opts.Banlist); err != nil {
			return nil, err
		}
		listDir = dir
	}
	var bridge *BotBridge
	if useEDOPBot && !canInstantAsyncBot {
		var logMu sync.Mutex
		var lastBotLog string
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		b, bErr := StartBotBridge(ctx, BotBridgeConfig{
			Root:           root,
			Core:           coreKind,
			DB:             db,
			Runner:         runner,
			PlayerName:     opts.PlayerName,
			BotDeck:        botDeck,
			BotDeckPath:    botDeckPath,
			BotArchetype:   botArch,
			LflistsDir:     listDir,
			Format:         botFormat,
			StartLP:        opts.StartLP,
			StartHand:      startHand,
			GoFirstMode:    opponentOrder,
			NoShuffle:      opts.NoShuffle,
			DuelFlags:      flags,
			ForbiddenTypes: forbiddenTypes,
			DuelRule:       duelRule,
			ThinkMs:        opts.BotThinkMs,
			TraceDir:       opts.BotTraceDir,
			OnLog: func(line string) {
				logMu.Lock()
				lastBotLog = line
				logMu.Unlock()
			},
		})
		cancel()
		if bErr == nil && b != nil {
			bridge = b
			if (botDeck == nil || botArch != "") && b.BotDeck != nil && len(b.BotDeck.Main) > 0 {
				botDeck = b.BotDeck
				if botArch != "" {
					p := writeTempBotDeck(cacheKey, botDeck)
					botDeckCacheMu.Lock()
					botDeckCache[cacheKey] = cachedBotDeck{Deck: botDeck.Clone(), Path: p}
					botDeckCacheMu.Unlock()
				}
			}
			if b.BotName != "" {
				st.PlayerNames[1] = b.BotName
			}
		} else if bErr != nil {
			logMu.Lock()
			detail := lastBotLog
			logMu.Unlock()
			if detail != "" {
				st.AddLog("EDOPBot unavailable (" + detail + ") — using built-in AI")
			} else {
				st.AddLog("EDOPBot unavailable (" + bErr.Error() + ") — using built-in AI")
			}
		}
	}

	var playerBridge *BotBridge
	if opts.CPUvsCPU && useEDOPBot {
		playerTraceDir:=opts.PlayerBotTraceDir
		if playerTraceDir=="" {playerTraceDir=opts.BotTraceDir}
		pDeckPath := writeTempBotDeck("solo_cpu_p1", playerDeck)
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		pb, pbErr := StartBotBridge(ctx, BotBridgeConfig{
			Root:           root,
			Core:           coreKind,
			DB:             db,
			Runner:         runner,
			PlayerName:     botDisplayName,
			BotDeck:        playerDeck,
			BotDeckPath:    pDeckPath,
			Format:         "none",
			StartLP:        opts.StartLP,
			StartHand:      startHand,
			GoFirstMode:    playerOrder,
			NoShuffle:      opts.NoShuffle,
			DuelFlags:      flags,
			ForbiddenTypes: forbiddenTypes,
			DuelRule:       duelRule,
			ThinkMs:        opts.BotThinkMs,
			TraceDir:       playerTraceDir,
		})
		cancel()
		if pbErr == nil && pb != nil {
			playerBridge = pb
		} else if pbErr != nil {
			st.AddLog("EDOPBot P1 unavailable (" + pbErr.Error() + ") — using built-in AI")
		}
	}

	// Fallback AI Auto-Build via deckopt.exe if edopbot didn't supply a deck
	if botDeck == nil && botArch != "" && runner != nil && runner.Available() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res := runner.Run(ctx, deckopt.Request{
			Action:     deckopt.ActionAutoBuild,
			Query:      botArch,
			LflistsDir: listDir,
			Format:     opts.Format,
			MainSize:   40,
			SideSize:   0,
			SimHands:   8,
		})
		cancel()
		if res.Success && res.OutputDeck != nil {
			botDeck = res.OutputDeck
			p := writeTempBotDeck(cacheKey, botDeck)
			botDeckCacheMu.Lock()
			botDeckCache[cacheKey] = cachedBotDeck{Deck: botDeck.Clone(), Path: p}
			botDeckCacheMu.Unlock()
		}
	}
	if botDeck == nil && botArch != "" {
		if bridge != nil {
			bridge.Close()
		}
		if playerBridge != nil {
			playerBridge.Close()
		}
		return nil, fmt.Errorf("could not build a deck for %q; try another archetype or select a deck file", botArch)
	}
	if botDeck == nil {
		botDeck = playerDeck.Clone()
	}

	// Check the actual opponent deck after sidecar generation, casual edits,
	// and any injected practice cards. Never silently trim a saved deck.
	if opts.Banlist != nil {
		checkDeck := botDeck
		if opts.InjectOpponentHand {
			checkDeck = PrepareDeckWithStartingHandForce(botDeck, opts.OpponentStartingHand, false, true)
		}
		if err := CheckSoloBanlist("Opponent", checkDeck, db, opts.Banlist); err != nil {
			if opts.BotArchetype != "" {
				botDeckCacheMu.Lock()
				delete(botDeckCache, cacheKey)
				botDeckCacheMu.Unlock()
			}
			bridge.Close()
			playerBridge.Close()
			return nil, err
		}
	}
	nd, err := NewLocalDuelEngine(coreKind, root, db, flags, uint32(opts.StartLP), uint32(startHand), 1, func(msg string) {
		st.AddLog("[core] " + msg)
	})
	if err != nil {
		if bridge != nil {
			bridge.Close()
		}
		if playerBridge != nil {
			playerBridge.Close()
		}
		return nil, err
	}
	st.CompatMode = nd.CompatMode()

	st.LocalPlayer = int(playerTeam)
	st.DeckCount[0] = len(playerDeck.Main)
	st.ExtraCount[0] = len(playerDeck.Extra)
	st.DeckCount[1] = len(botDeck.Main)
	st.ExtraCount[1] = len(botDeck.Extra)

	// Shuffle main decks host-side before loading into ygopro-core (unless NoShuffle is checked).
	// When custom starting hands are specified, matched cards are placed at Main[0..] while remaining cards still shuffle.
	var shuffle *openingShuffle
	var dealPlayer, dealBot *data.Deck
	if !hasCustomHands && !opts.NoShuffle {
		shuffle = newOpeningShuffle(playerTeam, playerDeck, botDeck)
		dealPlayer, dealBot = playerDeck.Clone(), botDeck.Clone()
		dealPlayer.Main = shuffle.Teams[playerTeam].Dealt
		dealBot.Main = shuffle.Teams[botTeam].Dealt
	} else {
		dealPlayer = PrepareDeckWithStartingHand(playerDeck, opts.PlayerStartingHand, !opts.NoShuffle)
		dealBot = PrepareDeckWithStartingHandForce(botDeck, opts.OpponentStartingHand, !opts.NoShuffle, opts.InjectOpponentHand)
	}
	nd.AddDeck(playerTeam, dealPlayer)
	nd.AddDeck(botTeam, dealBot)

	var deck0, extra0, deck1, extra1 uint16
	if playerTeam == 0 {
		deck0, extra0 = uint16(len(dealPlayer.Main)), uint16(len(dealPlayer.Extra))
		deck1, extra1 = uint16(len(dealBot.Main)), uint16(len(dealBot.Extra))
	} else {
		deck0, extra0 = uint16(len(dealBot.Main)), uint16(len(dealBot.Extra))
		deck1, extra1 = uint16(len(dealPlayer.Main)), uint16(len(dealPlayer.Extra))
	}
	if bridge != nil {
		bridge.BotTeam = botTeam
		bridge.PlayerTeam = playerTeam
		_ = bridge.SendStartMsg(uint32(opts.StartLP), deck0, extra0, deck1, extra1)
		_ = bridge.SendUpdateData(botTeam, uint8(LocExtra), nd.QueryLocationRaw(botTeam, LocExtra, DefaultBotQueryFlags))
	}
	if playerBridge != nil {
		playerBridge.BotTeam = playerTeam
		playerBridge.PlayerTeam = botTeam
		_ = playerBridge.SendStartMsg(uint32(opts.StartLP), deck0, extra0, deck1, extra1)
		_ = playerBridge.SendUpdateData(playerTeam, uint8(LocExtra), nd.QueryLocationRaw(playerTeam, LocExtra, DefaultBotQueryFlags))
	}

	nd.Start()

	if !opts.NoShuffle {
		now := time.Now()
		st.DeckShuffledAt = [2]time.Time{now, now}
	}
	sess := &Session{
		Root:                root,
		Mode:                "solo",
		openingShuffle:      shuffle,
		Recorded:            []RawPacket{{Type: MsgStart, Data: startPayload(playerTeam, nd.CompatMode(), duelRule, uint32(opts.StartLP), deck0, extra0, deck1, extra1)}},
		CoreKind:            coreKind,
		State:               st,
		native:              nd,
		botBridge:           bridge,
		playerBotBridge:     playerBridge,
		botThinkMs:          opts.BotThinkMs,
		botTactics:          newBotTactics(ResolveEdopbotPaths(root, runner).ChokePointsPath, opts),
		asyncPump:           opts.AsyncPump,
		stopCh:              make(chan struct{}),
		paceScale:           opts.PaceScale,
		AutoPilot:           opts.CPUvsCPU,
		onChange:            onChange,
		ChainMode:           "auto",
		AutoSaveReplay:      !opts.DisableAutoSave,
		AutoSaveReplayLimit: opts.AutoSaveReplayLimit,
		ReplaySaveFormat:    data.NormalizeReplaySaveFormat(opts.ReplaySaveFormat),
		ActiveDeck:          playerDeck.Clone(),
		dealtPlayer:         dealPlayer.Clone(),
		dealtBot:            dealBot.Clone(),
		dealtPlayerTeam:     playerTeam,
		dealtStartHand:      startHand,
	}
	sess.botTactics.openings, _ = readBotOpenings(root)
	sess.botTactics.cpuExtra = sess.dealtBot.Extra
	first, second := dealPlayer.Main, dealBot.Main
	if playerTeam == 1 {
		first, second = second, first
	}
	if exodiaOpening(first) && len(second) >= 5 {
		sess.secondOpening = append([]uint32(nil), second[:5]...)
	}
	if canInstantAsyncBot {
		sess.botPending = true
		sess.botReadyCh = make(chan struct{})
		asyncDeckPath := botDeckPath
		if asyncDeckPath == "" {
			asyncDeckPath = writeTempBotDeck("solo_active_bot", botDeck)
		}
		// Keep exact deck parity with ocgcore by passing -format none when using the pre-loaded deck file.
		botCfg := BotBridgeConfig{
			Root:           root,
			Core:           coreKind,
			DB:             db,
			Runner:         runner,
			PlayerName:     opts.PlayerName,
			BotDeck:        botDeck,
			BotDeckPath:    asyncDeckPath,
			Format:         "none",
			StartLP:        opts.StartLP,
			StartHand:      startHand,
			GoFirstMode:    "first",
			NoShuffle:      opts.NoShuffle,
			DuelFlags:      flags,
			ForbiddenTypes: forbiddenTypes,
			DuelRule:       duelRule,
			ThinkMs:        opts.BotThinkMs,
			TraceDir:       opts.BotTraceDir,
		}
		// Start EDOPBot process FIRST so it boots concurrently while ocgcore deals Turn 1
		// (and never deadlocks if Turn 1 Draw/Standby triggers a bot prompt).
		go sess.attachBotBridgeAsync(botCfg, uint32(opts.StartLP), uint16(len(dealPlayer.Main)), uint16(len(dealPlayer.Extra)), uint16(len(dealBot.Main)), uint16(len(dealBot.Extra)))
		sess.pumpLocal()
		return sess, nil
	}
	if (bridge != nil || playerBridge != nil || opts.CPUvsCPU || playerTeam == 1) && sess.asyncPump {
		go sess.pumpLocal()
	} else {
		sess.pumpLocal()
	}
	return sess, nil
}

// StartHandTestWithOptions runs a solitaire opening-hand test on the default core.
func StartHandTestWithOptions(
	root string,
	db *data.CardDB,
	playerName string,
	deck *data.Deck,
	startLP, startHand int,
	rule string,
	noShuffle bool,
	onChange func(),
) (*Session, error) {
	return StartHandTestWithCore(CoreYGOPro, root, db, playerName, deck, startLP, startHand, rule, noShuffle, onChange)
}

// StartHandTestWithCore launches a solitaire hand test on Fluorohydride ygopro-core.
func StartHandTestWithCore(
	coreKind CoreKind,
	root string,
	db *data.CardDB,
	playerName string,
	deck *data.Deck,
	startLP, startHand int,
	rule string,
	noShuffle bool,
	onChange func(),
) (*Session, error) {
	return StartHandTestWithPracticeOptions(root, db, HandTestOptions{
		Core:       coreKind,
		PlayerName: playerName,
		Deck:       deck,
		StartLP:    startLP,
		StartHand:  startHand,
		Rule:       rule,
		NoShuffle:  noShuffle,
	}, onChange)
}

// StartHandTestWithPracticeOptions launches a solitaire hand test with optional custom starting hands
// for both sides and optional peek/takeover practice flags.
func StartHandTestWithPracticeOptions(
	root string,
	db *data.CardDB,
	opts HandTestOptions,
	onChange func(),
) (*Session, error) {
	deck := opts.Deck
	if deck == nil || len(deck.Main) == 0 {
		return nil, fmt.Errorf("deck is empty")
	}
	oppDeck := opts.OpponentDeck
	if oppDeck == nil || len(oppDeck.Main) == 0 {
		oppDeck = deck
	}
	coreKind := NormalizeCoreKind(opts.Core)
	flags := DUEL_MODE_MR5
	switch opts.Rule {
	case "MR4":
		flags = DUEL_MODE_MR4
	case "MR3":
		flags = DUEL_MODE_MR3
	}
	// Always use DUEL_PSEUDO_SHUFFLE for Hand Test because deal0/deal1 are already shuffled host-side
	// via crypto/rand when !opts.NoShuffle, enabling 100% deterministic Undo Last Action replay.
	flags |= DUEL_PSEUDO_SHUFFLE
	startLP := opts.StartLP
	if startLP <= 0 {
		startLP = 8000
	}
	startHand := opts.StartHand
	if startHand <= 0 || startHand > 15 {
		startHand = 5
	}
	init := &handTestSnapshot{
		coreKind: coreKind, db: db, flags: flags, startLP: startLP, startHand: startHand,
		playerName: opts.PlayerName, deckName: deck.Name,
		deal0: PrepareDeckWithStartingHand(deck, opts.PlayerStartingHand, !opts.NoShuffle),
		deal1: PrepareDeckWithStartingHandForce(oppDeck, opts.OpponentStartingHand, !opts.NoShuffle, opts.InjectOpponentHand),
	}
	init.baseDeal1 = init.deal1.Clone()
	init.randomizeSeed()
	st, nd, err := init.start(root, opts.PeekOpponentHand, opts.TakeOverOpponent)
	if err != nil {
		return nil, err
	}

	sess := &Session{
		Root:       root,
		Mode:       "handtest",
		CoreKind:   coreKind,
		State:      st,
		native:     nd,
		stopCh:     make(chan struct{}),
		onChange:   onChange,
		ChainMode:  "auto",
		ActiveDeck: deck.Clone(),
		handTestInit: init,
	}
	st.AddLog(fmt.Sprintf("Test Hand · %s (%d cards)", deck.Name, startHand))
	if !opts.NoShuffle {
		now := time.Now()
		st.DeckShuffledAt = [2]time.Time{now, now}
	}
	sess.pumpLocal()
	return sess, nil
}

func StartHandTest(
	root string,
	db *data.CardDB,
	playerName string,
	deck *data.Deck,
	noShuffle bool,
	onChange func(),
) (*Session, error) {
	return StartHandTestWithOptions(root, db, playerName, deck, 8000, 5, "MR5", noShuffle, onChange)
}

// StartPuzzle launches a YGOPro .lua Duel Puzzle natively on Fluorohydride ygopro-core.
func StartPuzzle(
	root string,
	db *data.CardDB,
	playerName string,
	puzzle data.PuzzleEntry,
	onChange func(),
) (*Session, error) {
	core, err := LoadYGOProCore(root)
	if err != nil {
		return nil, err
	}
	st := NewDuelState(db, "Puzzle · "+puzzle.Name, playerName, "Puzzle AI", 8000)
	st.SetScriptRoot(root)
	st.CompatMode = true
	if puzzle.Description != "" {
		st.HintBanner = puzzle.Description
	}
	nd, err := core.NewPuzzleDuel(root, db, puzzle.Path, func(msg string) {
		st.AddLog("[puzzle] " + msg)
	})
	if err != nil {
		return nil, err
	}
	st.LocalPlayer = 0
	nd.Start()

	sess := &Session{
		Root:      root,
		Mode:      "puzzle",
		CoreKind:  CoreYGOPro,
		State:     st,
		native:    nd,
		stopCh:    make(chan struct{}),
		onChange:  onChange,
		ChainMode: "auto",
	}
	st.AddLog("Loaded Puzzle: " + puzzle.Name)
	sess.pumpLocal()
	return sess, nil
}

// StartReplay opens and plays back a .yrpX, .yrp (YRP1), .yrp2 (YRP2), or .yrp3d replay file.
func StartReplay(
	root string,
	db *data.CardDB,
	replayPath string,
	onChange func(),
) (*Session, error) {
	return StartReplayWithDispatch(root, db, replayPath, onChange, nil)
}

// StartReplayWithDispatch serializes automatic playback with the UI's manual
// steps, seeks and stats rendering. Headless callers can omit the dispatcher.
func StartReplayWithDispatch(root string, db *data.CardDB, replayPath string, onChange func(), dispatch func(func())) (*Session, error) {
	rf, err := LoadReplay(replayPath)
	if err != nil {
		return nil, err
	}
	return rf.StartPlayback(root, db, onChange, dispatch)
}

// ReplayPreview uses the same event filtering and player mapping as a saved
// replay, without creating a file or replacing the previous _LastReplay.
func (s *Session) ReplayPreview() (*ReplayFile, error) {
	s.mu.Lock()
	players, title := s.State.PlayerNames, s.State.Title
	packets := append([]RawPacket(nil), s.Recorded...)
	raw := append([]byte(nil), s.ServerReplay...)
	s.mu.Unlock()
	if len(raw) == 0 {
		raw = encodeYRPX(players[0], players[1], packets)
	}
	rf, err := parseReplayBytes("", raw)
	if err != nil {
		return nil, err
	}
	rf.Name = title
	return rf, nil
}

// EnsureSimulatedPackets synthesizes the packet stream for seed+decks+responses replays
// (.yrp YRP1 and .yrp2 YRP2 via Fluorohydride ocgcore_ygopro64.dll) when not yet populated.
func (rf *ReplayFile) EnsureSimulatedPackets(root string, db *data.CardDB) error {
	if rf == nil || len(rf.Packets) > 0 || (!rf.IsYRP1 && !rf.IsYRP2) || len(rf.Decks) < 2 {
		return nil
	}
	pkts, turns, err := simulateLegacyReplay(root, db, rf)
	if err != nil {
		kind := "YRP1"
		if rf.IsYRP2 {
			kind = "YRP2"
		}
		return fmt.Errorf("%s simulation failed: %w", kind, err)
	}
	if len(pkts) > 0 {
		rf.Packets = pkts
		rf.TurnCount = turns
	}
	return nil
}

// StartPlayback plays an already loaded recording, including unsaved previews.
func (rf *ReplayFile) StartPlayback(root string, db *data.CardDB, onChange func(), dispatch func(func())) (*Session, error) {
	// Synthesize YRP1/YRP2 packet stream natively on Fluorohydride ocgcore_ygopro64.dll so legacy replays play with full VFX!
	if err := rf.EnsureSimulatedPackets(root, db); err != nil {
		return nil, err
	}
	p0, p1 := "Player 1", "Player 2"
	if len(rf.Players) >= 1 && rf.Players[0] != "" {
		p0 = rf.Players[0]
	}
	if len(rf.Players) >= 2 && rf.Players[1] != "" {
		p1 = rf.Players[1]
	}
	st := rf.newState(db, "Replay · "+rf.Name, p0, p1)
	sess := &Session{
		Root:         root,
		Mode:         "replay",
		CoreKind:     ServerCore(rf.IsCompatStream),
		State:        st,
		onChange:     onChange,
		ReplayFile:   rf,
		ReplayIdx:    0,
		ReplayPaused: false,
		ReplaySpeed:  1,
		replayStop:   make(chan struct{}),
	}
	st.AddLog(fmt.Sprintf("Loaded Replay %s (%d events, %d turns)", rf.Name, len(rf.Packets), rf.TurnCount))
	// Step initial setup packets (Start + opening draws) immediately so board renders populated!
	sess.stepReplaySetupLocked()
	go sess.replayLoop(sess.replayStop, dispatch)
	return sess, nil
}

// YRP1 stores cards in the order they were inserted into the core. AddDeck
// expects a top-first deck and iterates it backwards, so adapt a copy.
func legacyReplayDeck(d ReplayDeck) *data.Deck {
	deck := &data.Deck{Main: slices.Clone(d.Main), Extra: slices.Clone(d.Extra)}
	slices.Reverse(deck.Main)
	slices.Reverse(deck.Extra)
	return deck
}

// simulateLegacyReplay replays a seed+decks+responses file (.yrp YRP1 or .yrp2 YRP2
// natively on Fluorohydride ocgcore_ygopro64.dll).
func simulateLegacyReplay(root string, db *data.CardDB, rf *ReplayFile) ([]RawPacket, int, error) {
	if rf != nil && rf.IsYRP2 {
		return simulateYRP2(root, db, rf)
	}
	return simulateYRP1(root, db, rf)
}

// simulateYRP2 replays a Fluorohydride YGOPro2 extended replay (magic "yrp2", 80-byte header)
// natively on profiles/ygopro/ocgcore_ygopro64.dll.
func simulateYRP2(root string, db *data.CardDB, rf *ReplayFile) ([]RawPacket, int, error) {
	ycore, err := LoadYGOProCore(root)
	if err != nil {
		return nil, 0, err
	}
	simDB := db
	if ygoDB, yErr := data.LoadCardDBWithProfile(root, "", data.DBProfileYGOPro); yErr == nil && ygoDB != nil {
		simDB = ygoDB
	}
	opts := uint32(rf.DuelFlags)
	if opts == 0 {
		opts = ygoDefaultDuelOptions
	}
	yd, err := ycore.NewDuelWithSeeds(root, simDB, rf.SeedV2, opts, rf.StartLP, rf.StartHand, rf.DrawCount, nil)
	if err != nil {
		return nil, 0, err
	}
	defer yd.Close()

	d0 := legacyReplayDeck(rf.Decks[0])
	d1 := legacyReplayDeck(rf.Decks[1])
	yd.AddDeck(0, d0)
	yd.AddDeck(1, d1)
	yd.Start()

	rule := uint8((opts >> 16) & 0xff)
	if rule == 0 {
		rule = 5
	}
	rf.IsCompatStream = true
	packets := []RawPacket{{Type: MsgStart, Data: startPayload(0, true, rule, rf.StartLP, uint16(len(d0.Main)), uint16(len(d0.Extra)), uint16(len(d1.Main)), uint16(len(d1.Extra)))}}
	respIdx := 0
	turns := 0
	for sinceResponse := 0; ; sinceResponse++ {
		if sinceResponse > 4096 {
			return nil, 0, fmt.Errorf("yrp2 replay stopped progressing after response %d", respIdx)
		}
		status := yd.Process()
		msgs := yd.PopMessages()
		hasPrompt := false
		for _, m := range msgs {
			if m.Type == MsgRetry {
				return nil, 0, fmt.Errorf("ygopro core rejected yrp2 replay response %d on turn %d", respIdx, turns)
			}
			if replayPrompt(m.Type) {
				hasPrompt = true
				continue
			}
			if m.Type == MsgNewTurn {
				turns++
			}
			packets = append(packets, RawPacket{Type: m.Type, Data: append([]byte(nil), m.Data...)})
		}
		if status == OCG_DUEL_STATUS_END {
			break
		}
		// Fluorohydride ygopro-core can return PROCESSOR_WAITING alongside informational
		// packets such as MSG_CONFIRM_CARDS; only feed a recorded response on actual prompts.
		if status == OCG_DUEL_STATUS_AWAITING && hasPrompt {
			if respIdx >= len(rf.Responses) {
				break
			}
			yd.SetResponse(rf.Responses[respIdx])
			respIdx++
			sinceResponse = 0
		}
	}
	return packets, turns, nil
}

// simulateYRP1 replays a legacy .yrp seed+decks+responses file natively on Fluorohydride ocgcore_ygopro64.dll.
func simulateYRP1(root string, db *data.CardDB, rf *ReplayFile) ([]RawPacket, int, error) {
	ycore, err := LoadYGOProCore(root)
	if err != nil {
		return nil, 0, err
	}
	opts := uint32(rf.DuelFlags)
	if opts == 0 {
		opts = ygoDefaultDuelOptions
	}
	yd, err := ycore.NewDuelWithLegacySeed(root, db, uint32(rf.Seed[0]), opts, rf.StartLP, rf.StartHand, rf.DrawCount, nil)
	if err != nil {
		return nil, 0, err
	}
	defer yd.Close()

	d0 := legacyReplayDeck(rf.Decks[0])
	d1 := legacyReplayDeck(rf.Decks[1])
	yd.AddDeck(0, d0)
	yd.AddDeck(1, d1)
	yd.Start()

	rule := uint8((opts >> 16) & 0xff)
	if rule == 0 {
		rule = 5
	}
	rf.IsCompatStream = true
	packets := []RawPacket{{Type: MsgStart, Data: startPayload(0, true, rule, rf.StartLP, uint16(len(d0.Main)), uint16(len(d0.Extra)), uint16(len(d1.Main)), uint16(len(d1.Extra)))}}
	respIdx := 0
	turns := 0
	// A single long duel can take thousands of process calls. Bound a
	// stalled core between responses instead of cutting off the whole game.
	for sinceResponse := 0; ; sinceResponse++ {
		if sinceResponse > 4096 {
			return nil, 0, fmt.Errorf("replay stopped progressing after response %d", respIdx)
		}
		status := yd.Process()
		msgs := yd.PopMessages()
		hasPrompt := false
		for _, m := range msgs {
			if m.Type == MsgRetry {
				return nil, 0, fmt.Errorf("duel core rejected replay response %d on turn %d", respIdx, turns)
			}
			if replayPrompt(m.Type) {
				hasPrompt = true
				continue
			}
			if m.Type == MsgNewTurn {
				turns++
			}
			packets = append(packets, RawPacket{Type: m.Type, Data: append([]byte(nil), m.Data...)})
		}
		if status == OCG_DUEL_STATUS_END {
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING && hasPrompt {
			if respIdx >= len(rf.Responses) {
				break
			}
			yd.SetResponse(rf.Responses[respIdx])
			respIdx++
			sinceResponse = 0
		}
	}
	return packets, turns, nil
}

func (s *Session) applyNextReplayPacket() uint8 {
	p := s.ReplayFile.Packets[s.ReplayIdx]
	s.ReplayIdx++
	s.State.ApplyMessage(p.Type, p.Data, s.ReplayFile.IsCompatStream)
	if s.ReplayIdx == len(s.ReplayFile.Packets) && s.State.Winner < 0 {
		// A recording can stop before the server announces a winner.
		s.State.LastBanner = "Replay finished without a recorded result"
		s.State.ActivePrompt = Prompt{Kind: PromptGameOver, Title: s.State.LastBanner}
	}
	return p.Type
}

// Seeking reconstructs state instantly. Short-lived notifications from
// earlier turns shouldn't appear as events at the destination.
func (s *Session) clearReplayNotices() {
	s.State.LastNegateAt = time.Time{}
	s.State.LastDiceAt = time.Time{}
	s.State.LastCoinAt = time.Time{}
}

func (s *Session) stepReplaySetupLocked() {
	if s.ReplayFile == nil {
		return
	}
	// Open on the dealt hands. The number of zone updates varies by server.
	for s.ReplayIdx < len(s.ReplayFile.Packets) {
		switch s.ReplayFile.Packets[s.ReplayIdx].Type {
		case MsgStart, MsgDraw, MsgUpdateData, MsgUpdateCard, MsgHint, MsgWaiting:
			s.applyNextReplayPacket()
		case MsgNewTurn:
			s.applyNextReplayPacket()
			return
		default:
			return
		}
	}
}

func (s *Session) replayLoop(stop <-chan struct{}, dispatch func(func())) {
	for {
		s.mu.Lock()
		if s.closed || s.ReplayFile == nil {
			s.mu.Unlock()
			return
		}
		idx := s.ReplayIdx
		paused := s.ReplayPaused
		spd := s.ReplaySpeed
		done := s.ReplayIdx >= len(s.ReplayFile.Packets)
		s.mu.Unlock()

		delay := 650 * time.Millisecond
		switch spd {
		case 0:
			delay = 1300 * time.Millisecond // 0.5x slow motion
		case 15:
			delay = 430 * time.Millisecond // 1.5x (neos-ts preset)
		case 2:
			delay = 325 * time.Millisecond
		case 4:
			delay = 160 * time.Millisecond
		}
		select {
		case <-stop:
			return
		case <-time.After(delay):
		}
		if paused || done {
			continue
		}
		if dispatch == nil {
			s.replayStep(idx)
			continue
		}
		advanced := make(chan struct{})
		dispatch(func() { defer close(advanced); s.replayStep(idx) })
		select {
		case <-stop:
			return
		case <-advanced:
		}
	}
}

// ReplayStep advances one meaningful event in replay playback mode.
func (s *Session) ReplayStep() {
	s.replayStep(-1)
}

func (s *Session) replayStep(expectedIdx int) {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil || s.ReplayIdx >= len(s.ReplayFile.Packets) || (expectedIdx >= 0 && (s.ReplayPaused || expectedIdx != s.ReplayIdx)) {
		s.mu.Unlock()
		return
	}
	// Apply packets until a visible game state update occurs
	for steps := 0; steps < 6 && s.ReplayIdx < len(s.ReplayFile.Packets); steps++ {
		kind := s.applyNextReplayPacket()
		if kind == MsgMove || kind == MsgDraw || kind == MsgNewPhase || kind == MsgNewTurn ||
			kind == MsgSummoning || kind == MsgSpSummoning || kind == MsgAttack || kind == MsgDamage ||
			kind == MsgChaining || kind == MsgWin || kind == MsgRecover || kind == MsgLPUpdate || kind == MsgPayLPCost {
			break
		}
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (s *Session) ReplayTogglePause() {
	s.mu.Lock()
	s.ReplayPaused = !s.ReplayPaused
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ReplaySetSpeed sets replay speed (0 = 0.5x, 1 = 1x, 15 = 1.5x, 2 = 2x, 4 = 4x).
func (s *Session) ReplaySetSpeed(mult int) {
	if mult != 0 && mult != 1 && mult != 15 && mult != 2 && mult != 4 {
		mult = 1
	}
	s.mu.Lock()
	s.ReplaySpeed = mult
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ReplayEnded reports whether replay playback has reached the final recorded packet.
func (s *Session) ReplayEnded() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ReplayFile != nil && s.ReplayIdx >= len(s.ReplayFile.Packets)
}

func isReplayKeyframeMsg(kind uint8) bool {
	switch kind {
	case MsgMove, MsgDraw, MsgNewPhase, MsgNewTurn,
		MsgSummoning, MsgSpSummoning, MsgFlipSummoning,
		MsgAttack, MsgDamage, MsgChaining, MsgWin,
		MsgRecover, MsgLPUpdate, MsgPayLPCost:
		return true
	default:
		return false
	}
}

// ReplayStepPrev rewinds replay playback by one meaningful event/keyframe (neos-ts style Step Backward).
func (s *Session) ReplayStepPrev() {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil || s.ReplayIdx <= 1 {
		s.mu.Unlock()
		return
	}
	targetIdx := 0
	foundCur := false
	for i := s.ReplayIdx - 1; i >= 0; i-- {
		if isReplayKeyframeMsg(s.ReplayFile.Packets[i].Type) {
			if !foundCur {
				foundCur = true
				continue
			}
			targetIdx = i + 1
			break
		}
	}
	s.ReplayPaused = true
	s.mu.Unlock()
	s.ReplayJumpTo(targetIdx)
}

// ReplaySwapView flips the bottom/top player perspective live during replay playback (neos-ts style Swap View).
func (s *Session) ReplaySwapView() bool {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil || s.State == nil {
		sw := s.ReplaySwapped
		s.mu.Unlock()
		return sw
	}
	s.ReplaySwapped = !s.ReplaySwapped
	swapped := s.ReplaySwapped
	targetIdx := s.ReplayIdx
	origAudio := s.State.OnAudio
	origVisual := s.State.OnVisual
	origVis := s.State.ReplayVisibility
	p0, p1 := "", ""
	if len(s.ReplayFile.Players) > 0 {
		p0 = s.ReplayFile.Players[0]
	}
	if len(s.ReplayFile.Players) > 1 {
		p1 = s.ReplayFile.Players[1]
	}
	if p0 == "" {
		p0 = "Player 1"
	}
	if p1 == "" {
		p1 = "Player 2"
	}
	if swapped {
		p0, p1 = p1, p0
	}
	st := s.ReplayFile.newState(s.State.DB, s.State.Title, p0, p1)
	st.ReplayVisibility = origVis
	st.ReplaySwapPerspective = swapped
	if swapped {
		st.LocalPlayer = 1
	}
	s.State = st
	s.ReplayIdx = 0
	total := len(s.ReplayFile.Packets)
	if targetIdx == 0 {
		s.stepReplaySetupLocked()
	} else {
		for s.ReplayIdx < targetIdx && s.ReplayIdx < total {
			s.applyNextReplayPacket()
		}
	}
	s.State.OnAudio = origAudio
	s.State.OnVisual = origVisual
	s.clearReplayNotices()
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return swapped
}

// ReplayStepTurn advances replay playback directly to the start of the next turn.
func (s *Session) ReplayStepTurn() {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil || s.ReplayIdx >= len(s.ReplayFile.Packets) {
		s.mu.Unlock()
		return
	}
	origAudio := s.State.OnAudio
	origVisual := s.State.OnVisual
	s.State.OnAudio = nil
	s.State.OnVisual = nil
	for s.ReplayIdx < len(s.ReplayFile.Packets) {
		kind := s.applyNextReplayPacket()
		if kind == MsgNewTurn || kind == MsgWin {
			break
		}
	}
	s.State.OnAudio = origAudio
	s.State.OnVisual = origVisual
	s.clearReplayNotices()
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ReplayTurnMarker locates a turn boundary inside a loaded replay stream.
type ReplayTurnMarker struct {
	Turn   int
	PktIdx int // packet index right after MsgNewTurn
	Player int // displayed turn player (0 = bottom, 1 = top)
}

// ReplayTurnMarkers returns all turn boundaries in the active replay for clickable timeline scrubbing.
func (s *Session) ReplayTurnMarkers() []ReplayTurnMarker {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ReplayFile == nil {
		return nil
	}
	var out []ReplayTurnMarker
	turn := 0
	bottom := 0
	if s.ReplaySwapped {
		bottom = 1
	}
	for i, p := range s.ReplayFile.Packets {
		if p.Type == MsgStart {
			b, _, _ := replayStart(p.Data)
			if s.ReplaySwapped {
				b ^= 1
			}
			bottom = b
		}
		if p.Type == MsgNewTurn {
			turn++
			pl := 0
			if len(p.Data) > 0 {
				pl = (int(p.Data[0]) & 1) ^ bottom
			}
			out = append(out, ReplayTurnMarker{
				Turn:   turn,
				PktIdx: i + 1,
				Player: pl,
			})
		}
	}
	return out
}

// ReplayJumpTo seeks replay playback directly to any packet index (0..len(Packets)), rewinding cleanly if needed.
func (s *Session) ReplayJumpTo(targetIdx int) {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil {
		s.mu.Unlock()
		return
	}
	total := len(s.ReplayFile.Packets)
	if targetIdx < 0 {
		targetIdx = 0
	}
	if targetIdx > total {
		targetIdx = total
	}
	origAudio := s.State.OnAudio
	origVisual := s.State.OnVisual
	origVis := s.State.ReplayVisibility
	swapped := s.ReplaySwapped
	if targetIdx < s.ReplayIdx {
		p0, p1 := s.State.PlayerNames[0], s.State.PlayerNames[1]
		st := s.ReplayFile.newState(s.State.DB, s.State.Title, p0, p1)
		st.ReplayVisibility = origVis
		st.ReplaySwapPerspective = swapped
		if swapped {
			st.LocalPlayer = 1
		}
		s.State = st
		s.ReplayIdx = 0
	} else {
		s.State.OnAudio = nil
		s.State.OnVisual = nil
	}
	if targetIdx == 0 {
		s.stepReplaySetupLocked()
	} else {
		for s.ReplayIdx < targetIdx && s.ReplayIdx < total {
			s.applyNextReplayPacket()
		}
	}
	s.State.OnAudio = origAudio
	s.State.OnVisual = origVisual
	s.clearReplayNotices()
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ReplayRewindTurn rewinds replay playback to the start of the previous turn.
func (s *Session) ReplayRewindTurn() {
	s.mu.Lock()
	if s.closed || s.ReplayFile == nil {
		s.mu.Unlock()
		return
	}
	// Find the start of the previous turn before current ReplayIdx.
	targetIdx := 0
	seenTurns := 0
	for i := s.ReplayIdx - 1; i >= 0; i-- {
		if s.ReplayFile.Packets[i].Type == MsgNewTurn {
			seenTurns++
			if seenTurns >= 2 {
				targetIdx = i + 1
				break
			}
		}
	}
	s.mu.Unlock()
	s.ReplayJumpTo(targetIdx)
}

// ReplayJumpToTurn jumps replay playback directly to the start of the given 1-based turn number.
func (s *Session) ReplayJumpToTurn(turn int) {
	markers := s.ReplayTurnMarkers()
	for _, m := range markers {
		if m.Turn == turn {
			s.ReplayJumpTo(m.PktIdx)
			return
		}
	}
}

// ReplayPacketsSnapshot returns a copy of the replay or recorded packet stream and title.
func (s *Session) ReplayPacketsSnapshot() ([]RawPacket, string) {
	if s == nil {
		return nil, ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	title := ""
	if s.State != nil {
		title = s.State.Title
	}
	if s.ReplayFile != nil && len(s.ReplayFile.Packets) > 0 {
		out := make([]RawPacket, len(s.ReplayFile.Packets))
		copy(out, s.ReplayFile.Packets)
		return out, title
	}
	if len(s.Recorded) > 0 {
		out := make([]RawPacket, len(s.Recorded))
		copy(out, s.Recorded)
		return out, title
	}
	return nil, title
}

func (s *Session) ReplayRestart() {
	s.mu.Lock()
	if s.ReplayFile == nil {
		s.mu.Unlock()
		return
	}
	origAudio := s.State.OnAudio
	origVisual := s.State.OnVisual
	origVis := s.State.ReplayVisibility
	swapped := s.ReplaySwapped
	st := s.ReplayFile.newState(s.State.DB, s.State.Title, s.State.PlayerNames[0], s.State.PlayerNames[1])
	st.ReplayVisibility = origVis
	st.ReplaySwapPerspective = swapped
	if swapped {
		st.LocalPlayer = 1
	}
	st.OnAudio = origAudio
	st.OnVisual = origVisual
	s.State = st
	s.ReplayIdx = 0
	s.ReplayPaused = false
	s.stepReplaySetupLocked()
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// An opening win can be a complete replay in as few as four packets.
func (s *Session) hasReplayLocked() bool {
	return len(s.ServerReplay) > 0 || len(s.Recorded) > 4 || (len(s.Recorded) > 0 && s.Recorded[len(s.Recorded)-1].Type == MsgWin)
}

func (s *Session) HasReplay() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasReplayLocked()
}

// SaveReplay writes the recorded duel packet stream using the session's configured format ("yrpX" or "yrp3d").
func (s *Session) SaveReplay(name string) (string, error) {
	s.mu.Lock()
	format := s.ReplaySaveFormat
	s.mu.Unlock()
	return s.SaveReplayWithFormat(name, format)
}

// SaveReplayWithFormat writes the recorded duel packet stream in the requested format ("yrpX" or "yrp3d").
func (s *Session) SaveReplayWithFormat(name, format string) (string, error) {
	s.mu.Lock()
	root := s.Root
	p0, p1 := s.State.PlayerNames[0], s.State.PlayerNames[1]
	pkts := append([]RawPacket(nil), s.Recorded...)
	serverReplay := append([]byte(nil), s.ServerReplay...)
	var shuffle *openingShuffle
	if s.State.Winner >= 0 || s.closed {
		shuffle = s.openingShuffle
	}
	s.mu.Unlock()

	if len(pkts) == 0 && len(serverReplay) == 0 {
		return "", fmt.Errorf("no duel events recorded")
	}
	clean := data.SanitizeDeckName(name)
	if clean == "" {
		clean = "Duel_" + time.Now().Format("20060102_150405")
	}
	normFmt := data.NormalizeReplaySaveFormat(format)
	if normFmt == "yrp3d" && len(pkts) > 0 {
		dest := filepath.Join(ReplayDir(root), clean+".yrp3d")
		if err := saveYRP3D(dest, pkts, shuffle); err != nil {
			return "", err
		}
		s.mu.Lock()
		s.LastSavedReplayPath = dest
		s.mu.Unlock()
		return dest, nil
	}
	dest := filepath.Join(ReplayDir(root), clean+".yrpX")
	if len(serverReplay) > 0 {
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return "", err
		}
		if err := writeReplay(dest, serverReplay, nil); err != nil {
			return "", err
		}
	} else {
		if err := saveYRPX(dest, p0, p1, pkts, shuffle); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	s.LastSavedReplayPath = dest
	s.mu.Unlock()
	return dest, nil
}

type queuedGameMsg struct {
	msgType    uint8
	payload    []byte
	compat     bool
	catchingUp bool
}

// isCoalescibleOnlineMsg identifies non-interactive bulk state-sync opcodes that
// can be applied together in a single UI lock/render pass when queued in a burst.
func isCoalescibleOnlineMsg(msgType uint8) bool {
	switch msgType {
	case MsgUpdateData, MsgUpdateCard,
		MsgShuffleDeck, MsgShuffleHand, MsgShuffleExtra, MsgShuffleSetCard,
		MsgWaiting, MsgFieldDisabled, MsgReloadField, MsgSwapGraveDeck:
		return true
	default:
		return false
	}
}

// scaleOnlinePaceForBacklog accelerates visual pacing whenever unread game
// messages are already queued behind the current one so the client never falls
// seconds behind live server time during fast combo bursts.
func scaleOnlinePaceForBacklog(base time.Duration, backlog int) time.Duration {
	if base <= 0 {
		return 0
	}
	switch {
	case backlog >= 6:
		return 0
	case backlog >= 2:
		return base / 4
	case backlog == 1:
		return base / 2
	default:
		return base
	}
}

// StartOnline connects to a live YGOPro / MyCard / SrvPro TCP or WebSocket server.
func StartOnline(
	db *data.CardDB,
	title, host string,
	port int,
	gameID uint32,
	pass string,
	isSrvPro bool,
	playerName string,
	playerDeck *data.Deck,
	onChange func(),
	createRoom *data.RoomPreset,
	srvProVersion uint16,
) (*Session, error) {
	return StartOnlineWithDispatch(
		db, title, host, port, gameID, pass,
		isSrvPro, playerName, playerDeck,
		onChange, nil, createRoom, srvProVersion,
	)
}

// StartOnlineWithDispatch connects to a live YGOPro / MyCard / SrvPro server and, when uiDispatch
// is provided, serializes all DuelState and LobbyState mutations onto the UI thread so live
// rendering and nested dynamic views never race with incoming network packets.
func StartOnlineWithDispatch(
	db *data.CardDB,
	title, host string,
	port int,
	gameID uint32,
	pass string,
	isSrvPro bool,
	playerName string,
	playerDeck *data.Deck,
	onChange func(),
	uiDispatch func(func()),
	createRoom *data.RoomPreset,
	srvProVersion uint16,
) (*Session, error) {
	root := data.ResolveRuntimeRoot()
	st := NewDuelState(db, title, playerName, "Online Opponent", 8000)
	st.SetScriptRoot(root)
	st.IsOnline = true
	st.CompatMode = isSrvPro
	st.IsSrvPro = isSrvPro
	if isSrvPro {
		if srvProVersion == 0 {
			srvProVersion = SrvProClientVersion
		}
		st.SrvProVersion = srvProVersion
	}
	st.LastBanner = fmt.Sprintf("Connecting to %s:%d...", host, port)

	sess := &Session{
		Root:       root,
		Mode:       "online",
		botTactics: newBotTactics(ResolveEdopbotPaths(root, nil).ChokePointsPath, SoloOptions{BotThinkMs: 400, BotStyle: "Adaptive"}),
		CoreKind:   ServerCore(isSrvPro),
		chatOut:    make(chan ChatMessage, 16),
		State:      st,
		stopCh:     make(chan struct{}),
		onChange:   onChange,
		ChainMode:  "auto",
		ActiveDeck: playerDeck.Clone(),
		BaseDeck:   playerDeck.Clone(),
		Lobby: LobbyState{
			InLobby:    true,
			StatusText: fmt.Sprintf("Connecting to %s:%d...", host, port),
		},
		reconnectCfg: &OnlineReconnectConfig{
			Host:          host,
			Port:          port,
			GameID:        gameID,
			Pass:          pass,
			IsSrvPro:      isSrvPro,
			SrvProVersion: srvProVersion,
			PlayerName:    playerName,
			InitialDeck:   playerDeck.Clone(),
			MaxAttempts:   3,
			BaseBackoff:   1500 * time.Millisecond,
		},
	}
	sess.botTactics.openings, _ = readBotOpenings(root)
	TraceOnline(sess.Root, "StartOnline host=%s:%d gameID=%d srvpro=%v", host, port, gameID, isSrvPro)

	sessStopCh := sess.stopCh
	runOnUI := func(fn func()) {
		safeRun := func() {
			defer func() {
				if r := recover(); r != nil {
					LogCrash(sess.Root, fmt.Sprintf("online runOnUI host=%s:%d", host, port), r)
				}
			}()
			fn()
		}
		if uiDispatch == nil {
			safeRun()
			return
		}
		done := make(chan struct{})
		uiDispatch(func() {
			defer close(done)
			safeRun()
		})
		select {
		case <-done:
		case <-sessStopCh:
		}
	}

	// Opening RPS precedes MSG_START. Consume the result once, so later
	// games in a match don't inherit a win from the turn-order prompt.
	var playedRPS, wonRPS bool
	gameMsgCh := make(chan queuedGameMsg, 1024)
	buildNetClient := func(ncfg OnlineReconnectConfig, roomCreate *data.RoomPreset, deck *data.Deck) *NetClient {
		var c *NetClient
		c = &NetClient{
			Root:          sess.Root,
			Host:          ncfg.Host,
			Port:          ncfg.Port,
			GameID:        ncfg.GameID,
			Pass:          ncfg.Pass,
			IsSrvPro:      ncfg.IsSrvPro,
			SrvProVersion: ncfg.SrvProVersion,
			Name:          ncfg.PlayerName,
			Deck:          deck,
			DB:            db,
			CreateRoom:    roomCreate,
			OnRTT: func(rttMs int, transport string) {
				sess.mu.Lock()
				if sess.netCli != c {
					sess.mu.Unlock()
					return
				}
				st.NetRTTMs = rttMs
				if transport != "" {
					st.NetTransport = transport
				}
				st.NetQuality = NetQuality(rttMs, st.NetStalled)
				sess.mu.Unlock()
				if onChange != nil {
					onChange()
				}
			},
			OnNetHealth: func(rttMs, jitterMs int, quality, transport string) {
				sess.mu.Lock()
				if sess.netCli != c {
					sess.mu.Unlock()
					return
				}
				if rttMs > 0 {
					st.NetRTTMs = rttMs
				}
				st.NetJitterMs = jitterMs
				if quality != "" {
					st.NetQuality = quality
				}
			if transport != "" {
				st.NetTransport = transport
			}
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnStall: func(stalled bool, stallSec int) {
			sess.mu.Lock()
			st.NetStalled = stalled
			st.NetStallSec = stallSec
			st.NetQuality = NetQuality(st.NetRTTMs, stalled)
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
		},
		OnStatus: func(status string) {
			runOnUI(func() {
				sess.mu.Lock()
				st.LastBanner = status
				sess.Lobby.StatusText = status
				st.AddLog(status)
				sess.mu.Unlock()
			})
			if onChange != nil {
				onChange()
			}
		},
		OnLobby: func(fn func(*LobbyState)) {
			var triggerReady, triggerStart bool
			runOnUI(func() {
				sess.mu.Lock()
				fn(&sess.Lobby)
				if sess.Lobby.DuelFlags != 0 {
					st.DuelFlags = sess.Lobby.DuelFlags
				}
				if sess.Lobby.InLobby || sess.Lobby.RematchPending {
					sess.BaseDeck = nil
				}
				syncOnlinePlayerNames(st, &sess.Lobby, playerName)
				// Clear previous game's GameOver prompt when transitioning into Bo-3 Side Decking or next-game DuelStart.
				if sess.Lobby.SideDecking || sess.Lobby.WaitingSide || (!sess.Lobby.MatchEnded && sess.Lobby.StatusText == "Duel Started!") {
					if st.ActivePrompt.Kind == PromptGameOver {
						st.ActivePrompt = Prompt{Kind: PromptNone}
					}
					st.Winner = -1
				}
				if sess.AutoReady {
					if sess.Lobby.DeckError != "" || !sess.Lobby.InLobby {
						sess.autoReadySent = false
						sess.autoStartSent = false
					} else if !sess.Lobby.WaitingSide && !sess.Lobby.SideDecking {
						slot := sess.Lobby.SelfSlot
						if slot >= 0 && slot < len(sess.Lobby.Ready) && !sess.Lobby.Ready[slot] && !sess.autoReadySent {
							sess.autoReadySent = true
							triggerReady = true
						}
						if sess.Lobby.IsHost && !sess.autoStartSent {
							seated, readyCnt := 0, 0
							limit := sess.Lobby.PlayerCount
							if limit <= 0 || limit > len(sess.Lobby.Players) {
								limit = 2
							}
							for i := 0; i < limit; i++ {
								if sess.Lobby.Players[i] != "" {
									seated++
									if sess.Lobby.Ready[i] {
										readyCnt++
									}
								}
							}
							if seated >= 2 && readyCnt == seated {
								sess.autoStartSent = true
								triggerStart = true
							}
						}
					}
				}
				sess.mu.Unlock()
			})
			if triggerReady {
				go sess.LobbySetReady(true)
			}
			if triggerStart {
				go sess.LobbyStartDuel()
			}
			if onChange != nil {
				onChange()
			}
		},
		OnPlayerJoin: func() {
			runOnUI(func() {
				sess.mu.Lock()
				st.emitAudio("playerenter", "")
				sess.mu.Unlock()
			})
		},
		OnTeammateSurrender: func() {
			runOnUI(func() {
				sess.mu.Lock()
				st.LastBanner = "Teammate requested surrender — surrender too to end the duel."
				st.AddLogEvent(LogSystem, 0, 0, st.LastBanner)
				sess.mu.Unlock()
			})
			if onChange != nil {
				onChange()
			}
		},
		OnTimeLimit: func(player uint8, leftSec int) bool {
			// Update timer directly under sess.mu without blocking readLoop on UI dispatch
			// so CTOSTimeConfirmAsync fires immediately even during heavy UI rendering.
			sess.mu.Lock()
			p := st.mapPlayer(player)
			st.TurnTimer[p] = leftSec
			isObserver := sess.Lobby.SelfSlot == 7
			sess.mu.Unlock()
			if onChange != nil {
				onChange()
			}
			return p == 0 && !isObserver
		},
		OnChat: func(sender, text string) {
			runOnUI(func() {
				sess.mu.Lock()
				sess.receiveChat(sender, text, playerName)
				sess.mu.Unlock()
			})
			if onChange != nil {
				onChange()
			}
		},
		OnSelectHand: func() {
			var autoCli *NetClient
			var stopCh chan struct{}
			runOnUI(func() {
				sess.mu.Lock()
				playedRPS, wonRPS = true, false
				if sess.AutoPilot && !sess.closed && sess.netCli != nil {
					st.ActivePrompt = Prompt{Kind: PromptNone}
					st.AddLog("CPU Take Over: choosing RPS")
					autoCli = sess.netCli
					stopCh = sess.stopCh
				} else {
					st.ActivePrompt = Prompt{Kind: PromptRPS, OpeningRPS: true, Player: st.LocalPlayer, Title: "Rock · Paper · Scissors"}
				}
				sess.mu.Unlock()
			})
			if autoCli != nil {
				go func(cli *NetClient, stop chan struct{}) {
					if sleepPaced(300*time.Millisecond, stop) {
						_ = c.SendHandResultAsync(RandomRPS())
					}
				}(autoCli, stopCh)
			}
			if onChange != nil {
				onChange()
			}
		},
		OnHandResult: func(local, opponent uint8) {
			runOnUI(func() {
				sess.mu.Lock()
				defer sess.mu.Unlock()
				st.logRPS(local, opponent)
				if playedRPS {
					playedRPS = local != opponent
					wonRPS = local == opponent%3+1
				}
			})
			if onChange != nil {
				onChange()
			}
		},
		OnSelectTP: func() {
			var autoCli *NetClient
			var stopCh chan struct{}
			runOnUI(func() {
				sess.mu.Lock()
				st.Winner = -1
				wonRPS = playedRPS // Some servers omit STOC_HAND_RESULT.
				if sess.AutoPilot && !sess.closed && sess.netCli != nil {
					st.ActivePrompt = Prompt{Kind: PromptNone}
					st.AddLog("CPU Take Over: going first")
					autoCli = sess.netCli
					stopCh = sess.stopCh
				} else {
					title := "Choose turn order:"
					if wonRPS {
						title = "You won RPS! Choose turn order:"
					}
					if sess.Lobby.IsMatch && sess.Lobby.MatchGame > 1 {
						title = fmt.Sprintf("Choose turn order for Game %d:", sess.Lobby.MatchGame)
					}
					st.ActivePrompt = Prompt{Kind: PromptSelectTP, Player: st.LocalPlayer, Title: title}
				}
				sess.mu.Unlock()
			})
			if autoCli != nil {
				go func(cli *NetClient, stop chan struct{}) {
					if sleepPaced(300*time.Millisecond, stop) {
						_ = c.SendTPResultAsync(true)
					}
				}(autoCli, stopCh)
			}
			if onChange != nil {
				onChange()
			}
		},
		OnError: func(err error) {
			sess.mu.Lock()
			isCurrent := sess.netCli == c
			sess.mu.Unlock()
			if !isCurrent {
				return
			}
			runOnUI(func() {
				sess.InterruptOnlineTransport(err)
			})
		},
		OnServerReplay: func(payload []byte) {
			var (
				doSave      bool
				root        string
				p0, p1      string
				pkts        []RawPacket
				srvCopy     []byte
				limit       int
				saveFmt     string
				existingOut string
			)
			runOnUI(func() {
				sess.mu.Lock()
				sess.ServerReplay = append([]byte(nil), payload...)
				if sess.AutoSaveReplay && sess.Root != "" && len(sess.ServerReplay) > 0 {
					doSave = true
					root = sess.Root
					p0, p1 = sess.State.PlayerNames[0], sess.State.PlayerNames[1]
					pkts = append([]RawPacket(nil), sess.Recorded...)
					srvCopy = append([]byte(nil), sess.ServerReplay...)
					limit = sess.AutoSaveReplayLimit
					saveFmt = sess.ReplaySaveFormat
					existingOut = sess.lastAutoSavePath
					sess.autoSaved = true
				}
				sess.mu.Unlock()
			})
			if doSave {
				go func() {
					sess.replaySaveMu.Lock()
					defer sess.replaySaveMu.Unlock()
					sess.mu.Lock()
					if sess.lastAutoSavePath != "" {
						existingOut = sess.lastAutoSavePath
					}
					sess.mu.Unlock()
					if dest, err := AutoSaveDuelReplayWithFormat(root, p0, p1, pkts, srvCopy, nil, "online", limit, existingOut, saveFmt); err == nil {
						sess.mu.Lock()
						sess.LastSavedReplayPath = dest
						sess.lastAutoSavePath = dest
						sess.mu.Unlock()
					}
				}()
			}
		},
		OnGameMsg: func(msgType uint8, payload []byte, compat bool) {
			sess.mu.Lock()
			isCurrent := sess.netCli == c
			if isCurrent && sess.reconnectPhase == ReconnectResuming {
				sess.reconnectPhase = ReconnectIdle
				st.LastBanner = ""
			}
			sess.mu.Unlock()
			if !isCurrent {
				return
			}
			// Enqueue immediately so NetClient.readLoop never blocks on UI dispatch
			// or visual pacing sleeps (keeping STOC_TIME_LIMIT, chat, and WS pings instant).
			item := queuedGameMsg{
				msgType:    msgType,
				payload:    append([]byte(nil), payload...),
				compat:     compat,
				catchingUp: c.catchingUp.Load(),
			}
			select {
			case gameMsgCh <- item:
			case <-sessStopCh:
			}
		},
		}
		return c
	}
	sess.reconnectFactory = func(rcfg OnlineReconnectConfig) (*NetClient, func(*NetClient)) {
		// Always pass InitialDeck (G1 deck) and nil CreateRoom when reclaiming an active seat.
		cand := buildNetClient(rcfg, nil, rcfg.InitialDeck.Clone())
		return cand, func(swapped *NetClient) {
			go sess.writeChat(swapped, runOnUI)
		}
	}
	cli := buildNetClient(*sess.reconnectCfg, createRoom, sess.ActiveDeck)
	sess.netCli = cli
	if err := cli.Connect(); err != nil {
		reason, human, canAuto := ClassifyNetError(err)
		st.LastBanner = "Connection failed: " + human
		sess.disconnected = true
		st.Disconnected = true
		st.DisconnectReason = reason
		st.CanAutoReconnect = canAuto
		st.AddLog(st.LastBanner)
		return sess, err
	}
	sess.mu.Lock()
	st.NetRTTMs = cli.RTTMs()
	st.NetJitterMs = cli.JitterMs()
	st.NetQuality = NetQuality(st.NetRTTMs, false)
	st.NetTransport = cli.Transport()
	sess.mu.Unlock()
	go sess.runOnlinePresentation(gameMsgCh, runOnUI, &playedRPS, &wonRPS)
	go sess.writeChat(cli, runOnUI)
	return sess, nil
}

// runOnlinePresentation consumes STOC_GAME_MSG packets off the network reader thread,
// coalescing bursts of non-interactive bulk updates into a single UI pass and
// dynamically accelerating visual pacing when packets queue up behind live server state.
func (sess *Session) runOnlinePresentation(
	gameMsgCh <-chan queuedGameMsg,
	runOnUI func(func()),
	playedRPS, wonRPS *bool,
) {
	st := sess.State
	onChange := sess.onChange
	stopCh := sess.stopCh

	for {
		var first queuedGameMsg
		select {
		case <-stopCh:
			return
		case first = <-gameMsgCh:
		}

		// Coalesce consecutive non-interactive bulk state updates into one UI pass.
		if isCoalescibleOnlineMsg(first.msgType) {
			batch := make([]queuedGameMsg, 1, 16)
			batch[0] = first
			for len(batch) < 16 {
				select {
				case next := <-gameMsgCh:
					if isCoalescibleOnlineMsg(next.msgType) {
						batch = append(batch, next)
						continue
					}
					// Apply the coalesced batch first, then process `next` normally.
					if !sess.applyOnlineCoalescedBatch(batch, runOnUI) {
						return
					}
					if onChange != nil {
						onChange()
					}
					batch = nil
					first = next
				default:
					goto flushBatch
				}
				break
			}
		flushBatch:
			if len(batch) > 0 {
				if !sess.applyOnlineCoalescedBatch(batch, runOnUI) {
					return
				}
				if onChange != nil {
					onChange()
				}
				continue
			}
		}

		msgType := first.msgType
		payload := first.payload
		compat := first.compat

		var (
			autoResp   []byte
			autoCli    *NetClient
			chainDelay time.Duration
			bluffHold  bool
			paceDelay  time.Duration
			closed     bool
		)
		runOnUI(func() {
			sess.mu.Lock()
			defer sess.mu.Unlock()
			defer func() {
				if r := recover(); r != nil {
					preview := payload
					if len(preview) > 64 {
						preview = preview[:64]
					}
					LogCrash(sess.Root, fmt.Sprintf("online OnGameMsg msgType=%d compat=%v len=%d hex=%x", msgType, compat, len(payload), preview), r)
					st.LastBanner = fmt.Sprintf("Recovered from packet error (msg %d)", msgType)
					st.AddLog(fmt.Sprintf("Recovered from packet panic (msg %d): %v", msgType, r))
				}
			}()
			if sess.closed {
				closed = true
				return
			}
			st.CompatMode = compat
			st.LastVisual = 0
			preview := payload
			if len(preview) > 24 {
				preview = preview[:24]
			}
			TraceOnline(sess.Root, "GameMsg msg=%d compat=%v slot=%d len=%d hex=%x", msgType, compat, sess.Lobby.SelfSlot, len(payload), preview)
			sess.Recorded = append(sess.Recorded, RawPacket{Type: msgType, Data: append([]byte(nil), payload...)})
			needs, _ := st.ApplyMessage(msgType, payload, compat)
			if msgType == MsgStart {
				sess.Recorded = []RawPacket{{Type: msgType, Data: append([]byte(nil), payload...)}}
				sess.ServerReplay = nil
				sess.openingDone = false
				sess.onlineBotStep = 0
				sess.onlineRetries = 0
				sess.autoSaved = false
				sess.lastAutoSavePath = ""
				st.CoinKnown, st.WonCoin = *playedRPS, *wonRPS
				*playedRPS, *wonRPS = false, false
				if sess.StartDuelChainMode != "" {
					sess.ChainMode = NormalizeChainMode(sess.StartDuelChainMode)
				}
			}
			if msgType == MsgWin && sess.Lobby.IsMatch && (st.Winner == 0 || st.Winner == 1) {
				sess.Lobby.MatchScore[st.Winner]++
			}
			if msgType == MsgWin && sess.AutoSaveReplay && sess.Root != "" && !sess.autoSaved && sess.hasReplayLocked() {
				sess.autoSaved = true
				saveRoot := sess.Root
				saveP0, saveP1 := st.PlayerNames[0], st.PlayerNames[1]
				savePkts := append([]RawPacket(nil), sess.Recorded...)
				saveSrv := append([]byte(nil), sess.ServerReplay...)
				saveLimit := sess.AutoSaveReplayLimit
				saveFmt := sess.ReplaySaveFormat
				go func() {
					sess.replaySaveMu.Lock()
					defer sess.replaySaveMu.Unlock()
					sess.mu.Lock()
					existingOut := sess.lastAutoSavePath
					sess.mu.Unlock()
					if dest, err := AutoSaveDuelReplayWithFormat(saveRoot, saveP0, saveP1, savePkts, saveSrv, nil, "online", saveLimit, existingOut, saveFmt); err == nil {
						sess.mu.Lock()
						sess.LastSavedReplayPath = dest
						sess.lastAutoSavePath = dest
						sess.mu.Unlock()
					}
				}()
			}
			if msgType == MsgNewTurn || msgType == MsgNewPhase {
				sess.onlineBotStep = 0
				sess.onlineRetries = 0
			}
			if msgType == MsgRetry {
				sess.onlineRetries++
			} else if needs {
				sess.onlineRetries = 0
			}
			if msgType == MsgNewPhase || msgType == MsgChainEnd {
				sess.maybeAutoResetChainOnLocked()
			}
			if msgType == MsgNewTurn && st.Turn >= 1 {
				sess.openingDone = true
			}
			if sess.Lobby.SelfSlot == 7 {
				return
			}
			// Auto-confirm single-option MSG_SELECT_POSITION.
			if st.ActivePrompt.Kind == PromptSelectPosition && bits.OnesCount8(st.ActivePrompt.PosMask) == 1 {
				posVal := uint32(st.ActivePrompt.PosMask)
				st.ActivePrompt = Prompt{Kind: PromptNone}
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], posVal)
				autoResp = b[:]
				autoCli = sess.netCli
				return
			}
			// Auto-pick blind random face-down cards (e.g. Bingo Machine, Go!!!).
			if idxs, ok := PickBlindFacedownIndices(sess.AutoPickBlindFacedown, st); ok {
				st.ActivePrompt = Prompt{Kind: PromptNone}
				st.AddLogEvent(LogSystem, 0, 0, "Auto-picked blind face-down card(s)")
				autoResp = encodeCardSelection(idxs, st.CompatMode)
				autoCli = sess.netCli
				return
			}
			// 1-Target Auto-Skip: auto-confirm mandatory prompts with exact 1 legal target set.
			if idxs, ok := PickSingleTargetAutoSkip(sess.AutoSkipSingleTarget, st); ok {
				st.ActivePrompt = Prompt{Kind: PromptNone}
				autoResp = encodeCardSelection(idxs, st.CompatMode)
				autoCli = sess.netCli
				return
			}
			// Auto-place Monster / Spell & Trap cards when Auto-Placement is enabled.
			if choices, ok := PickAutoPlaceChoices(sess.AutoMonsterPlace, sess.AutoSTPlace, sess.RandomizePlace, st); ok {
				st.ActivePrompt = Prompt{Kind: PromptNone}
				autoResp = encodePlaceResponse(st.LocalPlayer, choices)
				autoCli = sess.netCli
				return
			}
			// Auto-decline optional chains under active ChainMode + Hold A/S/Mouse overrides, per-card mute, or self-chain blacklist
			holdMode := sess.activeChainHoldLocked()
			effMode := EffectiveChainMode(sess.ChainMode, holdMode)
			if ShouldAutoDeclineChain(effMode, st) || ShouldAutoPassMutedCard(st, st.MutedPromptCodes) || ShouldAutoPassSelfChain(st, st.SelfChainBlacklist) {
				if holdMode == ChainHoldForce && len(st.ActivePrompt.Cards) == 0 && (st.TurnTimer[0] == 0 || st.TurnTimer[0] > 15) {
					bluffHold = true
				} else if ShouldApplyDelayChain(sess.DelayChain, holdMode, st) {
					chainDelay = sess.nextChainDelayLocked()
				}
				st.ActivePrompt = Prompt{Kind: PromptNone}
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], ^uint32(0))
				autoResp = b[:]
				autoCli = sess.netCli
				return
			}
			// Online CPU Take Over (AutoPilot): let the local AI answer server prompts automatically for live testing.
			if sess.AutoPilot && st.ActivePrompt.Kind != PromptNone && st.ActivePrompt.Kind != PromptGameOver && !st.ActivePrompt.OpeningRPS && st.ActivePrompt.Kind != PromptSelectTP {
				if sess.onlineRetries >= 3 {
					sess.AutoPilot = false
					st.AutoPilot = false
					sess.onlineRetries = 0
					st.LastBanner = "CPU Take Over paused (server rejected move) — pick manually"
					st.AddLog(st.LastBanner)
					return
				}
				resp, panicked := sess.onlineBotResponseLocked()
				if panicked {
					sess.AutoPilot = false
					st.AutoPilot = false
					st.LastBanner = "CPU Take Over paused after error — pick manually"
					st.AddLog(st.LastBanner)
					return
				}
				sess.onlineBotStep++
				st.LastPrompt = st.ActivePrompt
				st.ActivePrompt = Prompt{Kind: PromptNone}
				autoResp = resp
				autoCli = sess.netCli
				if sess.paceScale > 0 {
					chainDelay = time.Duration(float64(280*time.Millisecond) * sess.paceScale)
					if chainDelay > 650*time.Millisecond {
						chainDelay = 650 * time.Millisecond
					}
				}
				return
			}
			if sess.openingDone && !first.catchingUp && sess.paceScale > 0 && !needs && st.ActivePrompt.Kind == PromptNone {
				base := packetActionDelay(RawPacket{Type: msgType, Data: payload}, nil, st)
				if base > 0 {
					// Online duels use slightly brisker pacing (0.72x, capped at 900ms) and adaptively
					// speed up when unread packets are already queued behind this one.
					rawPace := time.Duration(float64(base) * sess.paceScale * 0.72)
					if rawPace > 900*time.Millisecond {
						rawPace = 900 * time.Millisecond
					}
					paceDelay = scaleOnlinePaceForBacklog(rawPace, len(gameMsgCh))
				}
			}
		})
		if closed {
			return
		}
		if autoResp != nil {
			if bluffHold {
				// Hold A bluff: pause priority while A remains held (capped at 3.5s for safety).
				deadline := time.Now().Add(3500 * time.Millisecond)
				for time.Now().Before(deadline) && sess.ActiveChainHold() == ChainHoldForce {
					if !sleepPaced(50*time.Millisecond, stopCh) {
						return
					}
				}
			} else if chainDelay > 0 {
				if !sleepPaced(chainDelay, stopCh) {
					return
				}
			}
			if autoCli != nil {
				_ = autoCli.SendResponseAsync(autoResp)
			}
			if onChange != nil {
				onChange()
			}
			continue
		}
		if onChange != nil {
			onChange()
		}
		if paceDelay > 0 {
			if !sleepPaced(paceDelay, stopCh) {
				return
			}
		}
	}
}

func (sess *Session) applyOnlineCoalescedBatch(batch []queuedGameMsg, runOnUI func(func())) bool {
	st := sess.State
	ok := true
	runOnUI(func() {
		sess.mu.Lock()
		defer sess.mu.Unlock()
		if sess.closed {
			ok = false
			return
		}
		for _, item := range batch {
			func() {
				defer func() {
					if r := recover(); r != nil {
						LogCrash(sess.Root, fmt.Sprintf("online batch OnGameMsg msgType=%d compat=%v len=%d", item.msgType, item.compat, len(item.payload)), r)
					}
				}()
				st.CompatMode = item.compat
				st.LastVisual = 0
				sess.Recorded = append(sess.Recorded, RawPacket{Type: item.msgType, Data: append([]byte(nil), item.payload...)})
				_, _ = st.ApplyMessage(item.msgType, item.payload, item.compat)
			}()
		}
	})
	return ok
}

// IsDisconnected reports whether an online session's transport has dropped.
func (s *Session) IsDisconnected() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disconnected
}

// SetDelayChain toggles YGO Omega-style randomized 0.5–2.5s anti-tell chain delay.
func (s *Session) SetDelayChain(on bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.DelayChain = on
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// GetDelayChain reports whether Random Delay Chain is enabled.
func (s *Session) GetDelayChain() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.DelayChain
}

// GetChainMode returns the currently active base ChainMode ("auto", "on", "smart", "off").
func (s *Session) GetChainMode() string {
	if s == nil {
		return ChainModeAuto
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return NormalizeChainMode(s.ChainMode)
}

// SetStartDuelChainMode configures the default ChainMode applied when a duel starts.
func (s *Session) SetStartDuelChainMode(mode string) string {
	if s == nil {
		return ChainModeAuto
	}
	norm := NormalizeChainMode(mode)
	s.mu.Lock()
	s.StartDuelChainMode = norm
	if s.State == nil || s.State.Turn <= 1 {
		s.ChainMode = norm
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return norm
}

// SetAutoResetChainOn toggles automatic reset from Chain ON back to default after a chain window/phase.
func (s *Session) SetAutoResetChainOn(on bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.AutoResetChainOn = on
	s.mu.Unlock()
	return on
}

// SetMouseHoldChain toggles Right/Middle Mouse Button chain hold overrides on desktop.
func (s *Session) SetMouseHoldChain(on bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.MouseHoldChain = on
	s.mu.Unlock()
	return on
}

// SetAutoPickBlindFacedown toggles automatic random selection for blind face-down card prompts.
func (s *Session) SetAutoPickBlindFacedown(on bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.AutoPickBlindFacedown = on
	s.mu.Unlock()
	return on
}

// SetAutoSkipSingleTarget toggles automatic selection when a non-cancelable target prompt has only 1 legal card.
func (s *Session) SetAutoSkipSingleTarget(on bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.AutoSkipSingleTarget = on
	s.mu.Unlock()
	return on
}

// SetSelfChainBlacklist replaces the per-card self-chain blacklist on the active DuelState.
func (s *Session) SetSelfChainBlacklist(codes []uint32) {
	if s == nil || s.State == nil {
		return
	}
	s.mu.Lock()
	m := make(map[uint32]bool, len(codes))
	for _, c := range codes {
		if c != 0 {
			m[c] = true
		}
	}
	s.State.SelfChainBlacklist = m
	s.mu.Unlock()
}

// SetAutoPlace configures automatic Monster and Spell/Trap zone placement.
func (s *Session) SetAutoPlace(monster, st, randomize bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.AutoMonsterPlace = monster
	s.AutoSTPlace = st
	s.RandomizePlace = randomize
	s.mu.Unlock()
}

// GetAutoPlace returns the current AutoMonsterPlace, AutoSTPlace, and RandomizePlace flags.
func (s *Session) GetAutoPlace() (monster, st, randomize bool) {
	if s == nil {
		return false, false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.AutoMonsterPlace, s.AutoSTPlace, s.RandomizePlace
}

func (s *Session) maybeAutoResetChainOnLocked() {
	if s == nil || !s.AutoResetChainOn {
		return
	}
	if NormalizeChainMode(s.ChainMode) == ChainModeOn {
		s.ChainMode = AutoResetTargetChainMode(s.StartDuelChainMode)
	}
}

// SetChainHoldMode sets an explicit Hold A/S/Touch override ("", "force", "suppress").
func (s *Session) SetChainHoldMode(mode string) string {
	if s == nil {
		return ChainHoldNone
	}
	norm := NormalizeChainHoldMode(mode)
	s.mu.Lock()
	s.chainHoldOverride = norm
	s.mu.Unlock()
	return norm
}

// SetChainHoldInputPaused disables physical A/S/Mouse polling while typing in chat/search inputs.
func (s *Session) SetChainHoldInputPaused(paused bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.chainHoldSuppressed = paused
	s.mu.Unlock()
}

func (s *Session) activeChainHoldLocked() string {
	if s == nil {
		return ChainHoldNone
	}
	if s.chainHoldOverride != ChainHoldNone {
		return s.chainHoldOverride
	}
	if s.chainHoldSuppressed {
		return ChainHoldNone
	}
	return PollPhysicalChainHoldWithMouse(s.MouseHoldChain)
}

// ActiveChainHold reports the currently active temporary chain hold ("", "force", or "suppress").
func (s *Session) ActiveChainHold() string {
	if s == nil {
		return ChainHoldNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeChainHoldLocked()
}

func (s *Session) nextChainDelayLocked() time.Duration {
	if s != nil && s.delayChainFn != nil {
		return s.delayChainFn()
	}
	return RandomChainDelay()
}

// SupportsPracticeControls reports whether live Peek/Take Over Opponent practice controls are allowed.
func (s *Session) SupportsPracticeControls() bool {
	if s == nil {
		return false
	}
	return s.Mode == "solo" || s.Mode == "handtest"
}

// SoloBotTelemetry summarizes live Solo bot bridge responsiveness, fallbacks, retries, and battle-guard overrides.
type SoloBotTelemetry struct {
	OpeningCheck          OpeningCheck      `json:"opening_check"`
	RecoverySearches      int               `json:"recovery_searches"`
	RecoveryMatches       int               `json:"recovery_matches"`
	RecoveryPlans         int               `json:"recovery_plans"`
	ConfirmedRecoveries   int               `json:"confirmed_recoveries"`
	Core                  CoreKind          `json:"core"`
	ThinkMs               int               `json:"think_ms"`
	SidecarResponses      int               `json:"sidecar_responses"`
	FallbackResponses     int               `json:"fallback_responses"`
	RetryRecoveries       int               `json:"retry_recoveries"`
	SidecarTimeouts       int               `json:"sidecar_timeouts"`
	BattleReviewOverrides int               `json:"battle_review_overrides"`
	TacticalOverrides     int               `json:"tactical_overrides"`
	BotAlive              bool              `json:"bot_alive"`
	Latency               BotLatencySummary `json:"latency"`
}

// BotTelemetry returns a snapshot of live Solo bot bridge metrics for this session.
func (s *Session) BotTelemetry() SoloBotTelemetry {
	if s == nil {
		return SoloBotTelemetry{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var searches, confirmed int
	if s.recovery != nil {
		searches, confirmed = s.recovery.attempts, len(s.recovery.confirmed)
	}
	return SoloBotTelemetry{
		OpeningCheck:          s.openingCheck,
		RecoverySearches:      searches,
		RecoveryMatches:       s.recoveryMatches,
		RecoveryPlans:         s.recoveryPlans,
		ConfirmedRecoveries:   confirmed,
		Core:                  s.CoreKind,
		ThinkMs:               s.botThinkMs,
		SidecarResponses:      s.botSidecarResponses,
		TacticalOverrides:     s.botTactics.changes,
		FallbackResponses:     s.botFallbackResponses,
		RetryRecoveries:       s.botRetryRecoveries,
		SidecarTimeouts:       s.botSidecarTimeouts,
		BattleReviewOverrides: s.botBattleOverrides,
		BotAlive:              s.botBridge != nil && !s.botBridge.IsClosed(),
		Latency:               ComputeLatencySummary(s.botLatenciesMs),
	}
}

// SoloDealtDeal returns cloned dealt deck orders and turn order for this local Solo duel
// so the player can immediately retry the exact same opening hand and top-of-deck draws.
func (s *Session) SoloDealtDeal() (playerDeck, botDeck *data.Deck, goFirstMode string, startHand int, ok bool) {
	if s == nil {
		return nil, nil, "", 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Mode != "solo" || s.dealtPlayer == nil || s.dealtBot == nil {
		return nil, nil, "", 0, false
	}
	goFirst := "first"
	if s.dealtPlayerTeam == 1 {
		goFirst = "second"
	}
	sh := s.dealtStartHand
	if sh <= 0 {
		sh = 5
	}
	return s.dealtPlayer.Clone(), s.dealtBot.Clone(), goFirst, sh, true
}

// ReplayVisibility reports the active replay card-visibility mode (ReplayVisAll/P1/P2).
func (s *Session) ReplayVisibility() int {
	if s == nil {
		return ReplayVisAll
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.State == nil {
		return ReplayVisAll
	}
	return s.State.ReplayVisibility
}

// SetReplayVisibility switches replay Fog-of-War POV (ReplayVisAll, ReplayVisP1, ReplayVisP2).
func (s *Session) SetReplayVisibility(vis int) int {
	if s == nil {
		return ReplayVisAll
	}
	if vis != ReplayVisP1 && vis != ReplayVisP2 {
		vis = ReplayVisAll
	}
	s.mu.Lock()
	if s.closed || s.State == nil || !s.State.IsReplay {
		s.mu.Unlock()
		return ReplayVisAll
	}
	s.State.ReplayVisibility = vis
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return vis
}

// PeekOpponentHand reports whether visual opponent hand peek (Millennium Eye) is enabled.
func (s *Session) PeekOpponentHand() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.State != nil && s.State.PeekOpponentHand
}

// SetPeekOpponentHand toggles visual opponent hand visibility in local Solo/Hand Test duels
// without sending any reveal message to ocgcore.
func (s *Session) SetPeekOpponentHand(on bool) bool {
	if !s.SupportsPracticeControls() {
		return false
	}
	s.mu.Lock()
	if s.closed || s.State == nil {
		s.mu.Unlock()
		return false
	}
	s.State.PeekOpponentHand = on
	if s.native != nil {
		s.native.SyncFromCore(s.State)
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// TakeOverOpponent reports whether manual opponent control is enabled.
func (s *Session) TakeOverOpponent() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.State != nil && s.State.TakeOverOpponent
}

// ControllingOpponent reports whether the user is currently answering an opponent prompt.
func (s *Session) ControllingOpponent() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.State != nil && s.State.ControllingOpponent()
}

// SetTakeOverOpponent toggles manual opponent control in local Solo/Hand Test duels.
// Turning it off while an opponent prompt is active immediately hands control back to the AI.
func (s *Session) SetTakeOverOpponent(on bool) bool {
	if !s.SupportsPracticeControls() {
		return false
	}
	s.mu.Lock()
	if s.closed || s.State == nil {
		s.mu.Unlock()
		return false
	}
	s.State.TakeOverOpponent = on
	if s.native != nil {
		s.native.SyncFromCore(s.State)
	}
	// If turning off takeover while paused on an opponent prompt, hand that prompt back to AI now.
	handBack := !on && s.native != nil && !s.pumping &&
		s.State.ActivePrompt.Kind != PromptNone &&
		s.State.ActivePrompt.Player != s.State.LocalPlayer
	if handBack {
		// If EDOPBot is alive and we saved the suppressed opponent prompt packet, hand it back to EDOPBot.
		if s.Mode != "handtest" && !s.State.PassOnlyWall && s.botBridge != nil && !s.botBridge.IsClosed() && s.lastOppPromptPkt.Type != 0 {
			bridge := s.botBridge
			savedPkt := s.lastOppPromptPkt
			savedPlayer := s.lastOppPromptPlayer
			s.lastOppPromptPkt = RawPacket{}
			s.forwardToBridgeLocked(bridge, savedPkt, true, savedPlayer)
			s.State.LastPrompt = s.State.ActivePrompt
			s.State.LastBanner = "EDOPBot is thinking..."
			s.pumping = true
			cb := s.onChange
			thinkMs := s.botThinkMs
			asyncBot := s.asyncPump
			s.mu.Unlock()
			if cb != nil {
				cb()
			}
			finishHandBack := func() {
				waitTimeout := 15 * time.Second
				if scaled := time.Duration(thinkMs) * 8 * time.Millisecond; scaled > waitTimeout {
					waitTimeout = scaled
				}
				if waitTimeout > 35*time.Second {
					waitTimeout = 35 * time.Second
				}
				botResp, err := bridge.WaitResponse(waitTimeout)
				if err != nil {
					bridge.Close()
				}
				s.mu.Lock()
				if s.closed || s.native == nil {
					s.pumping = false
					s.mu.Unlock()
					return
				}
				resp := botResp
				if err != nil {
					resp = computeBotResponse(s.State, 0)
				}
				s.State.LastBanner = ""
				s.State.ActivePrompt = Prompt{Kind: PromptNone}
				s.State.SelectedIdxs = map[int]bool{}
				s.native.SetResponse(resp)
				s.pumping = false
				s.mu.Unlock()
				if asyncBot {
					go s.pumpLocal()
				} else {
					s.pumpLocal()
				}
			}
			if asyncBot {
				go finishHandBack()
			} else {
				finishHandBack()
			}
			return false
		}
		var resp []byte
		if s.Mode == "handtest" || s.State.PassOnlyWall {
			resp = computePassDummyResponse(s.State)
		} else {
			resp = computeBotResponse(s.State, 0)
		}
		s.lastOppPromptPkt = RawPacket{}
		s.State.LastPrompt = s.State.ActivePrompt
		s.State.ActivePrompt = Prompt{Kind: PromptNone}
		s.State.SelectedIdxs = map[int]bool{}
		s.recordHandTestAutoLocked(resp)
		s.native.SetResponse(resp)
		asyncBot := s.asyncPump
		s.mu.Unlock()
		if asyncBot {
			go s.pumpLocal()
		} else {
			s.pumpLocal()
		}
		return false
	}
	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// IsAutoPilot reports whether CPU Take Over (Auto-Pilot) is currently driving the local player's prompts.
func (s *Session) IsAutoPilot() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.AutoPilot
}

// SetAutoPilot toggles live CPU Take Over mode for the local player in Online, Solo, or Hand Test duels.
// Turning it ON while a prompt is already active immediately computes and sends the AI's response.
func (s *Session) SetAutoPilot(on bool) bool {
	s.mu.Lock()
	if s.closed || s.State == nil || (s.Mode != "online" && s.Mode != "solo" && s.Mode != "handtest") {
		s.mu.Unlock()
		return false
	}
	s.AutoPilot = on
	s.State.AutoPilot = on
	if on {
		s.State.AddLog("CPU Take Over enabled")
	} else {
		s.State.AddLog("CPU Take Over disabled — manual control")
	}

	// If turning AutoPilot ON while an online prompt is already waiting, answer it right away.
	if on && s.Mode == "online" && s.netCli != nil && s.State.ActivePrompt.Kind != PromptNone && s.State.ActivePrompt.Kind != PromptGameOver {
		cli := s.netCli
		kind := s.State.ActivePrompt.Kind
		openingRPS := s.State.ActivePrompt.OpeningRPS
		var resp []byte
		if openingRPS || kind == PromptSelectTP {
			s.State.ActivePrompt = Prompt{Kind: PromptNone}
		} else {
			var panicked bool
			resp, panicked = s.onlineBotResponseLocked()
			if panicked {
				s.AutoPilot = false
				s.State.AutoPilot = false
				s.mu.Unlock()
				return false
			}
			s.onlineBotStep++
			s.State.LastPrompt = s.State.ActivePrompt
			s.State.ActivePrompt = Prompt{Kind: PromptNone}
			s.State.SelectedIdxs = map[int]bool{}
		}
		cb := s.onChange
		s.mu.Unlock()
		go func() {
			defer func() {
				if r := recover(); r != nil {
					appendCrashLog(s.Root, fmt.Sprintf("SetAutoPilot goroutine panic: %v\n%s", r, debug.Stack()))
				}
			}()
			switch {
			case openingRPS:
				_ = cli.SendHandResultAsync(RandomRPS())
			case kind == PromptSelectTP:
				_ = cli.SendTPResultAsync(true)
			default:
				if resp != nil {
					_ = cli.SendResponseAsync(resp)
				}
			}
			if cb != nil {
				cb()
			}
		}()
		return true
	}

	// If turning AutoPilot ON in a local duel while paused on LocalPlayer's prompt, hand control to AI immediately.
	if on && s.native != nil && !s.pumping && s.State.ActivePrompt.Kind != PromptNone && s.State.ActivePrompt.Player == s.State.LocalPlayer {
		resp := computeBotResponse(s.State, 0)
		s.State.LastPrompt = s.State.ActivePrompt
		s.State.ActivePrompt = Prompt{Kind: PromptNone}
		s.State.SelectedIdxs = map[int]bool{}
		s.recordHandTestAutoLocked(resp)
		s.native.SetResponse(resp)
		asyncBot := s.asyncPump
		s.mu.Unlock()
		if asyncBot {
			go s.pumpLocal()
		} else {
			s.pumpLocal()
		}
		return true
	}

	cb := s.onChange
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	return on
}

// SendInt sends a 32-bit integer response (IdleCmd, BattleCmd, YesNo, EffectYN, Option, Position, Chain).
func (s *Session) SendInt(val int32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(val))
	s.SendBytes(b[:])
}

// SendBytes sends raw response bytes to ocgcore.dll or the online server.
func (s *Session) SendBytes(resp []byte) {
	s.mu.Lock()
	s.sendBytesLocked(resp)
}

// sendBytesLocked consumes the prompt and releases s.mu before pumping or writing.
func (s *Session) sendBytesLocked(resp []byte) {
	if s.closed || (s.native != nil && s.pumping) {
		s.mu.Unlock()
		return
	}
	prevKind := s.State.ActivePrompt.Kind
	if s.native == nil && prevKind == PromptNone {
		// Prevent duplicate CTOS_RESPONSE packets from rapid double-clicks / hotkeys.
		s.mu.Unlock()
		return
	}
	if prevKind != PromptNone {
		s.State.LastPrompt = s.State.ActivePrompt
	}
	if prevKind == PromptSelectChain {
		s.maybeAutoResetChainOnLocked()
	}
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.State.SelectedIdxs = map[int]bool{}
	s.pumpContinues = 0
	s.lastOppPromptPkt = RawPacket{}
	if s.native != nil {
		if s.Mode == "handtest" {
			s.handTestHistory = append(s.handTestHistory, handTestStep{resp: append([]byte(nil), resp...), isUser: true})
		}
		s.native.SetResponse(resp)
		asyncBot := s.asyncPump
		s.mu.Unlock()
		if asyncBot {
			go s.pumpLocal()
		} else {
			s.pumpLocal()
		}
		return
	}
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		if err := cli.SendResponseAsync(resp); err != nil {
			s.mu.Lock()
			if !s.closed {
				s.disconnected = true
				s.State.Disconnected = true
				if s.State.ActivePrompt.Kind == PromptNone && s.State.LastPrompt.Kind != PromptNone {
					s.State.ActivePrompt = s.State.LastPrompt
				}
				s.State.LastBanner = "Disconnected: " + err.Error()
				s.State.AddLog("Network send error: " + err.Error())
			}
			s.mu.Unlock()
		}
	}
	if s.onChange != nil {
		s.onChange()
	}
}

func encodeCardSelection(indices []int, compat bool) []byte {
	if compat {
		buf := make([]byte, 1+len(indices))
		buf[0] = uint8(len(indices))
		for i, idx := range indices {
			buf[1+i] = uint8(idx)
		}
		return buf
	}
	// Native ocgcore v11 format: [type=0:i32][count:u32][idx:u32...]
	buf := make([]byte, 8+4*len(indices))
	binary.LittleEndian.PutUint32(buf[0:4], 0)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(indices)))
	for i, idx := range indices {
		binary.LittleEndian.PutUint32(buf[8+i*4:], uint32(idx))
	}
	return buf
}

// SendCardSelection encodes selected card indices in YGOPro/SrvPro wire format.
func (s *Session) SendCardSelection(indices []int, cancel bool) {
	if cancel {
		s.SendInt(-1)
		return
	}
	s.mu.Lock()
	compat := s.State.CompatMode
	s.mu.Unlock()
	s.SendBytes(encodeCardSelection(indices, compat))
}

// PlaceChoice represents one board zone picked for MSG_SELECT_PLACE / MSG_SELECT_DISFIELD.
type PlaceChoice struct {
	Con int
	Loc uint32
	Seq int
}

// encodePlaceResponse encodes one or more board zones into ocgcore's 3-byte-per-zone wire format.
func encodePlaceResponse(localPlayer int, choices []PlaceChoice) []byte {
	buf := make([]byte, 0, len(choices)*3)
	for _, ch := range choices {
		rawP := uint8(localPlayer)
		if ch.Con == 1 {
			rawP ^= 1
		}
		buf = append(buf, rawP, uint8(ch.Loc), uint8(ch.Seq))
	}
	return buf
}

// SendPlaceSelection sends a single 3-byte [player, loc, seq] response for MSG_SELECT_PLACE.
func (s *Session) SendPlaceSelection(con int, loc uint32, seq int) {
	s.SendPlaceSelections([]PlaceChoice{{Con: con, Loc: loc, Seq: seq}})
}

// SendPlaceSelections sends one or more 3-byte [player, loc, seq] tuples for MSG_SELECT_PLACE / MSG_SELECT_DISFIELD.
func (s *Session) SendPlaceSelections(choices []PlaceChoice) {
	if len(choices) == 0 {
		return
	}
	s.mu.Lock()
	localPlayer := s.State.LocalPlayer
	s.mu.Unlock()
	s.SendBytes(encodePlaceResponse(localPlayer, choices))
}

// encodeUnselectResponse encodes MSG_SELECT_UNSELECT_CARD response for native ocgcore v11 or SrvPro compat.
// Native ocgcore expects {int32(1), int32(idx)} (8 bytes); compat expects {uint8(1), uint8(idx)}.
func encodeUnselectResponse(idx int, finish bool, compat bool) []byte {
	if finish {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], ^uint32(0)) // int32(-1)
		return b[:]
	}
	if compat {
		return []byte{1, uint8(idx)}
	}
	var b [8]byte
	binary.LittleEndian.PutUint32(b[0:4], 1)
	binary.LittleEndian.PutUint32(b[4:8], uint32(idx))
	return b[:]
}

// SendUnselectCard toggles a card index (or finishes with finish=true) for MSG_SELECT_UNSELECT_CARD.
func (s *Session) SendUnselectCard(idx int, finish bool) {
	s.mu.Lock()
	compat := s.State.CompatMode
	s.mu.Unlock()
	s.SendBytes(encodeUnselectResponse(idx, finish, compat))
}

// encodeSumResponse encodes MSG_SELECT_SUM optional card indices for native ocgcore v11 or SrvPro compat.
// Native ocgcore parses only optional card indices (must_select_cards are implicitly included by the engine).
// Classic YGOPro/SrvPro compat prefixes mustCount dummy zero bytes before optional indices.
func encodeSumResponse(mustCount int, optIndices []int, compat bool) []byte {
	sorted := append([]int(nil), optIndices...)
	sort.Ints(sorted)
	if compat {
		if mustCount < 0 {
			mustCount = 0
		}
		buf := make([]byte, 1+mustCount+len(sorted))
		buf[0] = uint8(mustCount + len(sorted))
		for i := 0; i < mustCount; i++ {
			buf[1+i] = uint8(i)
		}
		for i, idx := range sorted {
			// select_with_sum_limit rejects optional indices >= len(select_cards);
			// the leading must-card placeholders exist only to fill the total count.
			buf[1+mustCount+i] = uint8(idx)
		}
		return buf
	}
	buf := make([]byte, 8+4*len(sorted))
	binary.LittleEndian.PutUint32(buf[0:4], 0)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(sorted)))
	for i, idx := range sorted {
		binary.LittleEndian.PutUint32(buf[8+i*4:], uint32(idx))
	}
	return buf
}

// SendSumSelection sends optional material indices for MSG_SELECT_SUM.
func (s *Session) SendSumSelection(mustCount int, optIndices []int) {
	s.mu.Lock()
	compat := s.State.CompatMode
	s.mu.Unlock()
	s.SendBytes(encodeSumResponse(mustCount, optIndices, compat))
}

// SendAnnounceRace encodes a declared monster-type bitmask (32-bit for YGOPro/SrvPro compat, 64-bit for extended).
func (s *Session) SendAnnounceRace(mask uint64) {
	s.mu.Lock()
	compat := s.State.CompatMode
	s.mu.Unlock()
	if compat {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(mask))
		s.SendBytes(b[:])
		return
	}
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], mask)
	s.SendBytes(b[:])
}

// SendCounterSelection sends per-card counter removal counts for MSG_SELECT_COUNTER.
func (s *Session) SendCounterSelection(counts []uint16) {
	buf := make([]byte, len(counts)*2)
	for i, c := range counts {
		binary.LittleEndian.PutUint16(buf[i*2:], c)
	}
	s.SendBytes(buf)
}

// encodeSortResponse converts a pick-order slice (pickOrder[rank] = cardIdx) into ocgcore's
// per-card rank map (resp[cardIdx] = rank). Passing autoOrder=true returns int32(-1).
func encodeSortResponse(pickOrder []int, autoOrder bool) []byte {
	if autoOrder || len(pickOrder) == 0 {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], ^uint32(0)) // int32(-1), byte 0 is 0xff
		return b[:]
	}
	n := len(pickOrder)
	buf := make([]byte, n)
	seen := make([]bool, n)
	for rank, cardIdx := range pickOrder {
		if cardIdx < 0 || cardIdx >= n || seen[cardIdx] {
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], ^uint32(0))
			return b[:]
		}
		seen[cardIdx] = true
		buf[cardIdx] = uint8(rank)
	}
	return buf
}

// SendSortSelection sends a card/chain order for MSG_SORT_CARD / MSG_SORT_CHAIN.
// pickOrder lists card indices from top/first (#1) to bottom/last (#N).
// Passing autoOrder=true sends the vanilla -1 auto-sort sentinel.
func (s *Session) SendSortSelection(pickOrder []int, autoOrder bool) {
	s.SendBytes(encodeSortResponse(pickOrder, autoOrder))
}

func validRPS(hand uint8) bool { return hand >= 1 && hand <= 3 }

// RandomRPS chooses uniformly among scissors (1), rock (2) and paper (3).
func RandomRPS() uint8 { return uint8(1 + rand.IntN(3)) }

func (s *DuelState) logRPS(local, opponent uint8) {
	if validRPS(local) && validRPS(opponent) {
		names := [...]string{"", "Scissors", "Rock", "Paper"}
		s.AddLogEvent(LogSystem, -1, 0, fmt.Sprintf("RPS: %s (%s) vs %s (%s)", s.PlayerNames[0], names[local], s.PlayerNames[1], names[opponent]))
	}
}

// SendRPS consumes a pending hand exactly once, even if auto-pick and a click race.
func (s *Session) SendRPS(choice uint8) {
	s.mu.Lock()
	if s.closed || !validRPS(choice) || s.State.ActivePrompt.Kind != PromptRPS {
		s.mu.Unlock()
		return
	}
	if !s.State.ActivePrompt.OpeningRPS {
		s.sendBytesLocked(binary.LittleEndian.AppendUint32(nil, uint32(choice)))
		return
	}
	cli := s.netCli
	prevPrompt := s.State.ActivePrompt
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.mu.Unlock()
	if cli != nil {
		if err := cli.SendHandResultAsync(choice); err != nil {
			s.mu.Lock()
			if !s.closed && s.State.ActivePrompt.Kind == PromptNone {
				s.State.ActivePrompt = prevPrompt
			}
			s.mu.Unlock()
		}
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// SendTP sends Go First (true) or Go Second (false) for online STOC_SELECT_TP.
func (s *Session) SendTP(goFirst bool) {
	s.mu.Lock()
	if s.closed || s.State == nil || s.State.ActivePrompt.Kind != PromptSelectTP {
		s.mu.Unlock()
		return
	}
	cli := s.netCli
	prevPrompt := s.State.ActivePrompt
	s.State.ActivePrompt = Prompt{Kind: PromptNone}
	s.mu.Unlock()
	if cli != nil {
		if err := cli.SendTPResultAsync(goFirst); err != nil {
			s.mu.Lock()
			if !s.closed && s.State.ActivePrompt.Kind == PromptNone {
				s.State.ActivePrompt = prevPrompt
			}
			s.mu.Unlock()
		}
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// SetOnlineConfig safely updates root and replay auto-save settings after online start.
func (s *Session) SetOnlineConfig(root string, autoSave bool, autoSaveLimit int) {
	s.SetOnlineConfigWithFormat(root, autoSave, autoSaveLimit, "yrpX")
}

// SetOnlineConfigWithFormat safely updates root, replay auto-save, and replay save format settings after online start.
func (s *Session) SetOnlineConfigWithFormat(root string, autoSave bool, autoSaveLimit int, replayFormat string) {
	s.SetReplayConfig(root, autoSave, autoSaveLimit, replayFormat)
}

// SetReplayConfig changes future automatic saves, including on duel close.
// The in-memory recording stays available for manual Save Replay.
func (s *Session) SetReplayConfig(root string, autoSave bool, autoSaveLimit int, replayFormat string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.Root = root
	s.AutoSaveReplay = autoSave
	s.AutoSaveReplayLimit = autoSaveLimit
	s.ReplaySaveFormat = data.NormalizeReplaySaveFormat(replayFormat)
	s.mu.Unlock()
}

// LobbySnapshot returns a thread-safe value copy of the current LobbyState for UI rendering.
func (s *Session) LobbySnapshot() LobbyState {
	if s == nil {
		return LobbyState{}
	}
	s.mu.Lock()
	ls := s.Lobby
	s.mu.Unlock()
	return ls
}

// ActiveDeckClone returns a thread-safe clone of the session's active deck.
func (s *Session) ActiveDeckClone() *data.Deck {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ActiveDeck == nil {
		return nil
	}
	return s.ActiveDeck.Clone()
}

// Lobby helpers for Online Waiting Room & Side Decking.
// SetAutoReady enables Quick Match auto-readying and host auto-starting in the lobby.
func (s *Session) SetAutoReady(on bool) {
	if s == nil {
		return
	}
	var triggerReady, triggerStart bool
	s.mu.Lock()
	s.AutoReady = on
	if on && s.Lobby.InLobby && !s.Lobby.WaitingSide && !s.Lobby.SideDecking && s.Lobby.DeckError == "" {
		slot := s.Lobby.SelfSlot
		if slot >= 0 && slot < len(s.Lobby.Ready) && !s.Lobby.Ready[slot] && !s.autoReadySent {
			s.autoReadySent = true
			triggerReady = true
		}
		if s.Lobby.IsHost && !s.autoStartSent {
			seated, readyCnt := 0, 0
			limit := s.Lobby.PlayerCount
			if limit <= 0 || limit > len(s.Lobby.Players) {
				limit = 2
			}
			for i := 0; i < limit; i++ {
				if s.Lobby.Players[i] != "" {
					seated++
					if s.Lobby.Ready[i] {
						readyCnt++
					}
				}
			}
			if seated >= 2 && readyCnt == seated {
				s.autoStartSent = true
				triggerStart = true
			}
		}
	}
	s.mu.Unlock()
	if triggerReady {
		s.LobbySetReady(true)
	}
	if triggerStart {
		s.LobbyStartDuel()
	}
}

func (s *Session) LobbySetReady(ready bool) {
	s.mu.Lock()
	cli := s.netCli
	var deck *data.Deck
	if s.ActiveDeck != nil {
		deck = s.ActiveDeck.Clone()
	}
	if ready {
		s.Lobby.DeckError = ""
		s.Lobby.DeckErrorCard = 0
	}
	s.mu.Unlock()
	if cli == nil {
		return
	}
	// Enqueue in strict FIFO order on NetClient's async write queue so rapid Ready/NotReady
	// clicks never reorder on the wire and never block the UI thread.
	if ready {
		if deck != nil {
			if err := cli.SendDeckAsync(deck); err != nil {
				return
			}
		}
		_ = cli.SendReadyAsync()
	} else {
		_ = cli.SendNotReadyAsync()
	}
}

func (s *Session) LobbyUpdateDeck(d *data.Deck) {
	if d == nil {
		return
	}
	cloned := d.Clone()
	s.mu.Lock()
	s.ActiveDeck = cloned
	s.Lobby.DeckError = ""
	s.Lobby.DeckErrorCard = 0
	cli := s.netCli
	wasSide := s.Lobby.SideDecking
	if wasSide {
		s.Lobby.SideDecking = false
		s.Lobby.WaitingSide = true
	}
	s.mu.Unlock()
	if cli != nil {
		if err := cli.SendDeckAsync(cloned); err != nil && wasSide {
			// Restore SideDecking state if deck validation or enqueue failed so player isn't stuck on WaitingSide.
			s.mu.Lock()
			if !s.closed {
				s.Lobby.WaitingSide = false
				s.Lobby.SideDecking = true
				s.Lobby.DeckError = err.Error()
			}
			s.mu.Unlock()
		}
	}
	if s.onChange != nil {
		s.onChange()
	}
}

// syncOnlinePlayerNames maps raw lobby seats (Players[0..5]) into perspective-relative
// DuelState.PlayerNames ([0]=bottom/local player, [1]=top/opponent) accounting for SelfSlot and team sizes.
func syncOnlinePlayerNames(st *DuelState, lobby *LobbyState, selfName string) {
	if st == nil || lobby == nil {
		return
	}
	joinTeam := func(names []string) string {
		var parts []string
		for _, n := range names {
			if trimmed := strings.TrimSpace(n); trimmed != "" {
				parts = append(parts, trimmed)
			}
		}
		return strings.Join(parts, " & ")
	}
	t1, t2 := lobby.TeamCounts()
	total := t1 + t2
	if total > len(lobby.Players) {
		total = len(lobby.Players)
	}
	team0 := joinTeam(lobby.Players[:t1])
	team1 := joinTeam(lobby.Players[t1:total])
	localIsTeam1 := lobby.SelfSlot >= t1 && lobby.SelfSlot < total
	if localIsTeam1 {
		if team1 != "" {
			st.PlayerNames[0] = team1
		} else if selfName != "" {
			st.PlayerNames[0] = selfName
		}
		if team0 != "" {
			st.PlayerNames[1] = team0
		} else {
			st.PlayerNames[1] = "Opponent"
		}
	} else {
		if team0 != "" {
			st.PlayerNames[0] = team0
		} else if lobby.SelfSlot >= 0 && lobby.SelfSlot < total && selfName != "" {
			st.PlayerNames[0] = selfName
		}
		if team1 != "" {
			st.PlayerNames[1] = team1
		} else {
			st.PlayerNames[1] = "Opponent"
		}
	}
}

func (s *Session) LobbyStartDuel() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendStartAsync()
	}
}

func (s *Session) LobbyRespondRematch(accept bool) {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		// Must run off the UI thread because SendRematchResponse calls updateLobby -> runOnUI.
		go func() { _ = cli.SendRematchResponse(accept) }()
	}
}

func (s *Session) LobbyToDuelist() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendToDuelistAsync()
	}
}

// LobbyMoveSteps returns how many CTOS_HS_TODUELIST packets are required to move from
// the player's current lobby position into targetSlot following standard YGOPro
// slot-cycling semantics (lowest empty slot for observers; next empty slot wrapping
// modulo PlayerCount for unready duelists in rooms with >2 slots). Returns 0 if the
// move is not currently possible.
func LobbyMoveSteps(lb LobbyState, targetSlot int) int {
	slotCount := lb.PlayerCount
	if slotCount <= 0 {
		slotCount = 2
	}
	if slotCount > len(lb.Players) {
		slotCount = len(lb.Players)
	}
	if targetSlot < 0 || targetSlot >= slotCount || lb.Players[targetSlot] != "" {
		return 0
	}
	if lb.SelfSlot == 7 {
		firstOpen := -1
		for i := 0; i < slotCount; i++ {
			if lb.Players[i] == "" {
				firstOpen = i
				break
			}
		}
		if firstOpen < 0 {
			return 0
		}
		if slotCount <= 2 || targetSlot == firstOpen {
			return 1
		}
		steps := 1
		for i := firstOpen + 1; i <= targetSlot; i++ {
			if lb.Players[i] == "" {
				steps++
			}
		}
		return steps
	}
	if lb.SelfSlot < 0 || lb.SelfSlot >= slotCount || slotCount <= 2 || lb.Ready[lb.SelfSlot] || targetSlot == lb.SelfSlot {
		return 0
	}
	steps := 0
	cur := lb.SelfSlot
	for i := 0; i < slotCount; i++ {
		cur = (cur + 1) % slotCount
		if lb.Players[cur] == "" {
			steps++
			if cur == targetSlot {
				return steps
			}
		}
	}
	return 0
}

// LobbyMoveToSlot sends the required CTOS_HS_TODUELIST packet(s) in strict FIFO order
// to move the local player into targetSlot.
func (s *Session) LobbyMoveToSlot(targetSlot int) {
	s.mu.Lock()
	cli := s.netCli
	steps := LobbyMoveSteps(s.Lobby, targetSlot)
	s.mu.Unlock()
	if cli == nil || steps <= 0 {
		return
	}
	for i := 0; i < steps; i++ {
		if err := cli.SendToDuelistAsync(); err != nil {
			return
		}
	}
}

func (s *Session) LobbyToObserver() {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendToObserverAsync()
	}
}

func (s *Session) LobbyKick(slot uint8) {
	s.mu.Lock()
	cli := s.netCli
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendKickAsync(slot)
	}
}

func (s *Session) appendChat(m ChatMessage) {
	s.State.Chat = append(s.State.Chat, m)
	if len(s.State.Chat) > 80 {
		s.State.Chat = s.State.Chat[len(s.State.Chat)-80:]
	}
}

// Some servers echo the sender's own chat and others do not. Reconcile
// each echo once, without discarding matching messages from other players.
func (s *Session) receiveChat(sender, text, self string) {
	for i, name := range s.Lobby.Players {
		if sender == fmt.Sprintf("P%d", i) {
			if i == s.Lobby.SelfSlot {
				sender = self
			} else if name != "" {
				sender = name
			}
			break
		}
	}
	if sender == self {
		for i := range s.State.Chat {
			m := &s.State.Chat[i]
			if !m.localAt.IsZero() && !m.Failed && m.Text == text && time.Since(m.localAt) < 15*time.Second {
				m.localAt = time.Time{}
				return
			}
		}
	}
	s.appendChat(ChatMessage{Sender: sender, Text: text})
	s.State.AddLog(fmt.Sprintf("[%s] %s", sender, text))
	s.State.emitAudio("chatmessage", "")
}

// Serialize chat writes off the UI thread, in the order the user sent them.
func (s *Session) writeChat(cli *NetClient, runOnUI func(func())) {
	for {
		select {
		case <-s.stopCh:
			return
		case m := <-s.chatOut:
			if err := cli.SendChat(m.Text); err == nil {
				continue
			}
			runOnUI(func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				for i := range s.State.Chat {
					if s.State.Chat[i].localAt == m.localAt {
						s.State.Chat[i].Failed = true
						break
					}
				}
			})
			if s.onChange != nil {
				s.onChange()
			}
		}
	}
}

func (s *Session) SendChat(msg string) error {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return nil
	}
	if err := validateChat(msg); err != nil {
		return err
	}
	s.mu.Lock()
	if s.closed || s.disconnected || s.State == nil || (s.Mode == "online" && s.netCli == nil) {
		s.mu.Unlock()
		return fmt.Errorf("Chat is disconnected. Rejoin the room to send messages.")
	}
	m := ChatMessage{Sender: s.State.PlayerNames[0], Text: msg, localAt: time.Now()}
	if s.Mode == "online" {
		m.Sender = s.netCli.Name
		select {
		case s.chatOut <- m:
		default:
			s.mu.Unlock()
			return fmt.Errorf("Chat is busy. Try sending again shortly.")
		}
	}
	s.appendChat(m)
	s.mu.Unlock()
	if s.onChange != nil {
		s.onChange()
	}
	return nil
}

// SetChainMode sets the active duel chain preset (auto, on, smart, off).
func (s *Session) SetChainMode(mode string) string {
	s.mu.Lock()
	s.ChainMode = NormalizeChainMode(mode)
	m := s.ChainMode
	s.mu.Unlock()
	return m
}

// CycleChainMode switches between Auto -> On -> Smart -> Off.
func (s *Session) CycleChainMode() string {
	s.mu.Lock()
	s.ChainMode = NextChainMode(s.ChainMode)
	m := s.ChainMode
	s.mu.Unlock()
	return m
}

func (s *Session) Surrender() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed || s.State == nil {
		s.mu.Unlock()
		return
	}
	if s.Mode == "online" && s.Lobby.SelfSlot == 7 {
		s.mu.Unlock()
		return
	}
	cli := s.netCli
	isOnlineTeam := s.Mode == "online" && (s.Lobby.IsTag || s.Lobby.Team1 > 1 || s.Lobby.Team2 > 1)
	if isOnlineTeam {
		// In Tag/Relay online duels, CTOSSurrender requests surrender from your teammate;
		// keep the active prompt intact until the server finishes the duel.
		s.State.LastBanner = "Surrender requested..."
		s.State.AddLog("Requested team surrender.")
	} else {
		s.State.Winner = 1
		s.State.LastBanner = "You surrendered."
		s.State.ActivePrompt = Prompt{Kind: PromptGameOver, Title: "You surrendered."}
		s.State.AddLog("Player surrendered.")
	}
	cb := s.onChange
	s.mu.Unlock()
	if cli != nil {
		_ = cli.SendSurrenderAsync()
	}
	if cb != nil {
		cb()
	}
}

func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.stopCh != nil {
		close(s.stopCh)
	}
	if s.replayStop != nil {
		close(s.replayStop)
		s.replayStop = nil
	}
	autoSave := s.AutoSaveReplay && (s.Mode == "solo" || s.Mode == "online") && !s.autoSaved && s.hasReplayLocked() && s.Root != ""
	if autoSave {
		s.autoSaved = true
	}
	root := s.Root
	mode := s.Mode
	autoLimit := s.AutoSaveReplayLimit
	saveFmt := s.ReplaySaveFormat
	p0, p1 := s.State.PlayerNames[0], s.State.PlayerNames[1]
	pkts := append([]RawPacket(nil), s.Recorded...)
	serverReplay := append([]byte(nil), s.ServerReplay...)
	shuffle := s.openingShuffle
	bridge := s.botBridge
	s.botBridge = nil
	pBridge := s.playerBotBridge
	s.playerBotBridge = nil
	if s.native != nil {
		s.native.Close()
		s.native = nil
	}
	netCli := s.netCli
	s.netCli = nil
	room := s.hostedRoom
	s.hostedRoom = nil
	var learned []recoveryLine
	var signature string
	if s.recovery != nil {
		learned, signature = s.recovery.confirmed, s.recovery.signature
	}
	s.mu.Unlock()
	if len(learned) != 0 {
		saveRecoveries(root, signature, learned)
	}
	if room != nil {
		go room.close()
	}
	if netCli != nil {
		go netCli.Close()
	}

	if bridge != nil || pBridge != nil || autoSave {
		go func() {
			if bridge != nil {
				bridge.Close()
			}
			if pBridge != nil {
				pBridge.Close()
			}
			if autoSave {
				_, _ = AutoSaveDuelReplayWithFormat(root, p0, p1, pkts, serverReplay, shuffle, mode, autoLimit, "", saveFmt)
			}
		}()
	}
}

// attachBotBridgeAsync boots EDOPBot in the background after an instant-start ocgcore Turn 1
// and replays all recorded game packets so EDOPBot is 100% synced before Turn 2.
func (s *Session) attachBotBridgeAsync(cfg BotBridgeConfig, startLP uint32, deck0, extra0, deck1, extra1 uint16) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	stopDone := make(chan struct{})
	go func() {
		select {
		case <-s.stopCh:
			cancel()
		case <-stopDone:
		}
	}()
	bridge, err := StartBotBridge(ctx, cfg)
	close(stopDone)
	cancel()

	s.mu.Lock()
	if s.closed || s.native == nil || s.State.Winner >= 0 {
		s.botPending = false
		if s.botReadyCh != nil {
			close(s.botReadyCh)
			s.botReadyCh = nil
		}
		s.mu.Unlock()
		if bridge != nil {
			bridge.Close()
		}
		return
	}
	if err != nil || bridge == nil {
		s.botPending = false
		if s.botReadyCh != nil {
			close(s.botReadyCh)
			s.botReadyCh = nil
		}
		s.mu.Unlock()
		return
	}

	s.botBridge = bridge
	s.botPending = false
	if bridge.BotName != "" {
		s.State.PlayerNames[1] = bridge.BotName
	}
	botTeam := bridge.BotTeam
	_ = bridge.SendStartMsg(startLP, deck0, extra0, deck1, extra1)
	_ = bridge.SendUpdateData(botTeam, uint8(LocExtra), s.native.QueryLocationRaw(botTeam, LocExtra, DefaultBotQueryFlags))
	for _, pkt := range s.Recorded {
		s.forwardRecordedToBotLocked(bridge, pkt)
	}
	for _, t := range []uint8{0, 1} {
		s.sendZoneUpdateToBotLocked(bridge, t, LocMZone)
		s.sendZoneUpdateToBotLocked(bridge, t, LocSZone)
		s.sendZoneUpdateToBotLocked(bridge, t, LocGrave)
		s.sendZoneUpdateToBotLocked(bridge, t, LocRemoved)
	}
	s.sendZoneUpdateToBotLocked(bridge, botTeam, LocHand)
	s.sendZoneUpdateToBotLocked(bridge, botTeam, LocExtra)
	if s.botReadyCh != nil {
		close(s.botReadyCh)
		s.botReadyCh = nil
	}
	s.mu.Unlock()
}

func (s *Session) sendZoneUpdateToBotLocked(b *BotBridge, t uint8, loc uint32) {
	if b == nil || b.IsClosed() || s.native == nil {
		return
	}
	raw := s.native.QueryLocationRaw(t, loc, DefaultBotQueryFlags)
	if len(raw) == 0 {
		return
	}
	if t != b.BotTeam {
		raw = maskUpdateDataForOpponent(raw, loc, s.CoreKind)
	}
	_ = b.SendUpdateData(t, uint8(loc), raw)
}

func (s *Session) forwardRecordedToBotLocked(b *BotBridge, pkt RawPacket) {
	if b == nil || b.IsClosed() {
		return
	}
	botTeam := b.BotTeam
	// The bot already received its own START. The recorded one is for
	// the player's perspective. Live prompts are forwarded on demand.
	switch pkt.Type {
	case MsgStart, MsgSelectIdleCmd, MsgSelectBattleCmd, MsgSelectChain, MsgSelectCard, MsgSelectTribute,
		MsgSelectPosition, MsgSelectEffectYN, MsgSelectYesNo, MsgSelectOption, MsgSelectPlace,
		MsgSelectDisfield, MsgSelectUnselect, MsgSelectSum, MsgSelectCounter,
		MsgAnnounceRace, MsgAnnounceAttrib, MsgAnnounceCard, MsgAnnounceNumber,
		MsgSortCard, MsgSortChain, MsgRockPaperScissors, MsgRetry:
		return
	}
	s.sendFilteredGameMsgToBotLocked(b, pkt, botTeam)
}

func (s *Session) sendFilteredGameMsgToBotLocked(b *BotBridge, pkt RawPacket, botTeam uint8) {
	switch pkt.Type {
	case MsgHint:
		if len(pkt.Data) >= 2 {
			ht := pkt.Data[0]
			if (ht == 1 || ht == 2 || ht == 3 || ht == 5) && pkt.Data[1] != botTeam {
				return
			}
		}
	case MsgConfirmCards:
		if len(pkt.Data) >= 1 && pkt.Data[0] != botTeam {
			return
		}
	case MsgDraw:
		if len(pkt.Data) >= 2 && pkt.Data[0] != botTeam {
			_ = b.SendGameMsg(pkt.Type, maskDrawForOpponentCore(pkt.Data, s.CoreKind))
			return
		}
	case MsgShuffleHand:
		if len(pkt.Data) >= 2 && pkt.Data[0] != botTeam {
			_ = b.SendGameMsg(pkt.Type, maskShuffleHandForOpponentCore(pkt.Data, s.CoreKind))
			return
		}
	case MsgSet:
		if len(pkt.Data) >= 5 && pkt.Data[4] != botTeam {
			_ = b.SendGameMsg(pkt.Type, maskSetForOpponent(pkt.Data, botTeam))
			return
		}
	case MsgMove:
		_ = b.SendGameMsg(pkt.Type, maskMoveForOpponentCore(pkt.Data, botTeam, s.CoreKind))
		return
	}
	_ = b.SendGameMsg(pkt.Type, pkt.Data)
}

// pumpLocal steps ocgcore.dll until either the human player (LocalPlayer) has a prompt or the duel ends!
// Any prompt targeting the Bot is answered automatically by our tactical MR5 AI (or passes in Hand Test).
func (s *Session) forwardToBotLocked(pkt RawPacket, isPrompt bool, promptPlayer int) {
	s.forwardToBridgeLocked(s.botBridge, pkt, isPrompt, promptPlayer)
	s.forwardToBridgeLocked(s.playerBotBridge, pkt, isPrompt, promptPlayer)
}

func (s *Session) forwardToBridgeLocked(b *BotBridge, pkt RawPacket, isPrompt bool, promptPlayer int) {
	if b == nil || b.IsClosed() || s.native == nil {
		return
	}
	// Never forward MsgRetry to the sidecar: pumpLocal recovers immediately via built-in AI,
	// and forwarding MsgRetry would cause the sidecar to enqueue an extra CTOS_RESPONSE.
	if pkt.Type == MsgRetry {
		return
	}
	botTeam := b.BotTeam
	// Refresh board zones before key decision/turn packets, mirroring GenericDuel::BeforeParsing.
	switch pkt.Type {
	case MsgSelectIdleCmd, MsgSelectBattleCmd, MsgSelectChain, MsgSelectCard, MsgSelectTribute, MsgSelectUnselect, MsgSelectSum:
		if promptPlayer == int(botTeam) {
			for _, t := range []uint8{0, 1} {
				s.sendZoneUpdateToBotLocked(b, t, LocMZone)
				s.sendZoneUpdateToBotLocked(b, t, LocSZone)
				s.sendZoneUpdateToBotLocked(b, t, LocGrave)
				s.sendZoneUpdateToBotLocked(b, t, LocRemoved)
			}
			s.sendZoneUpdateToBotLocked(b, botTeam, LocHand)
			s.sendZoneUpdateToBotLocked(b, botTeam, LocExtra)
		}
	case MsgNewTurn, MsgSelectPlace, MsgSelectDisfield, MsgSelectEffectYN, MsgSelectYesNo, MsgSelectPosition:
		if pkt.Type == MsgNewTurn || promptPlayer == int(botTeam) {
			for _, t := range []uint8{0, 1} {
				s.sendZoneUpdateToBotLocked(b, t, LocMZone)
				s.sendZoneUpdateToBotLocked(b, t, LocSZone)
			}
			s.sendZoneUpdateToBotLocked(b, botTeam, LocHand)
		}
	}

	// Only send interactive prompts to a bridge when they target its team and it is currently active.
	if isPrompt {
		if promptPlayer != int(botTeam) {
			return
		}
		if b == s.botBridge && s.State.TakeOverOpponent {
			s.lastOppPromptPkt = RawPacket{Type: pkt.Type, Data: append([]byte(nil), pkt.Data...)}
			s.lastOppPromptPlayer = promptPlayer
			return
		}
		if b == s.playerBotBridge && !s.AutoPilot {
			return
		}
	}
	s.sendFilteredGameMsgToBotLocked(b, pkt, botTeam)
}

// sleepPaced waits for d or returns false immediately if stopCh is closed.
func sleepPaced(d time.Duration, stopCh <-chan struct{}) bool {
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	if stopCh == nil {
		<-timer.C
		return true
	}
	select {
	case <-timer.C:
		return true
	case <-stopCh:
		return false
	}
}

// packetActionDelay returns the base readable display duration for a visible duel packet
// at PaceScale == 1.0 ("normal"). Prompt packets and internal/setup packets return 0.
func packetActionDelay(pkt RawPacket, nextPkt *RawPacket, st *DuelState) time.Duration {
	if st == nil || st.Winner >= 0 || st.Turn <= 0 {
		return 0
	}
	var base time.Duration
	switch pkt.Type {
	case MsgNewTurn:
		base = 950 * time.Millisecond
	case MsgNewPhase:
		switch st.Phase {
		case PhaseMain1, PhaseBattleSt, PhaseMain2, PhaseEnd:
			base = 650 * time.Millisecond
		case PhaseDraw, PhaseStandby:
			base = 420 * time.Millisecond
		default:
			base = 220 * time.Millisecond
		}
	case MsgSummoning, MsgSpSummoning, MsgFlipSummoning:
		base = 1150 * time.Millisecond
	case MsgChaining:
		base = 950 * time.Millisecond
	case MsgChainSolving:
		base = 850 * time.Millisecond
	case MsgChainNegated, MsgChainDisabled:
		base = 950 * time.Millisecond
	case MsgChainEnd:
		base = 350 * time.Millisecond
	case MsgBecomeTarget, MsgEquip, MsgCardTarget:
		base = 700 * time.Millisecond
	case MsgAttack:
		base = 1050 * time.Millisecond
	case MsgBattle:
		base = 880 * time.Millisecond
	case MsgAttackDisabled:
		base = 900 * time.Millisecond
	case MsgDamage, MsgRecover, MsgPayLPCost:
		base = 920 * time.Millisecond
	case MsgSet:
		base = 700 * time.Millisecond
	case MsgPosChange:
		base = 650 * time.Millisecond
	case MsgDraw:
		base = 620 * time.Millisecond
	case MsgMove:
		if st.LastVisual == VisualDestroy {
			base = 980 * time.Millisecond
		} else if st.LastVisual == VisualMove {
			// If immediately followed in the same ocgcore step by a Summon or Set packet,
			// keep the slide beat short so the Summon/Set slam follows seamlessly.
			if nextPkt != nil && (nextPkt.Type == MsgSummoning || nextPkt.Type == MsgSpSummoning || nextPkt.Type == MsgFlipSummoning || nextPkt.Type == MsgSet) {
				base = 220 * time.Millisecond
			} else {
				base = 640 * time.Millisecond
			}
		} else {
			return 0
		}
	case MsgConfirmCards, MsgConfirmDeckTop, MsgConfirmExtraTop:
		if len(st.RevealedCards) > 0 {
			base = 1250 * time.Millisecond
		}
	case MsgTossCoin, MsgTossDice:
		base = 850 * time.Millisecond
	case MsgAddCounter, MsgRemoveCounter, MsgSwap:
		base = 520 * time.Millisecond
	default:
		return 0
	}
	if base <= 0 {
		return 0
	}
	// Give opponent turns slightly extra breathing room so enemy combos never blur past.
	if st.TurnPlayer != st.LocalPlayer {
		base = time.Duration(float64(base) * 1.15)
	}
	return base
}

func isDeclineIntResponse(resp []byte) bool {
	if len(resp) != 4 {
		return false
	}
	return int32(binary.LittleEndian.Uint32(resp)) == -1
}

// flushAndPaceLocked syncs live board stats, releases s.mu, notifies the UI, waits for d
// (aborting immediately if s.stopCh closes), and re-acquires s.mu.
// Returns false if the session was closed while waiting (caller must return with s.mu unlocked).
func (s *Session) flushAndPaceLocked(d time.Duration) bool {
	if s.native != nil {
		s.State.NeedsSync = false
		s.native.SyncFromCore(s.State)
	}
	cb := s.onChange
	stopCh := s.stopCh
	s.mu.Unlock()
	if cb != nil {
		cb()
	}
	ok := sleepPaced(d, stopCh)
	s.mu.Lock()
	if !ok || s.closed || s.native == nil {
		s.pumping = false
		s.mu.Unlock()
		return false
	}
	return true
}

func (s *Session) pumpLocal() {
	s.mu.Lock()
	if s.native == nil || s.closed || s.pumping {
		s.mu.Unlock()
		return
	}
	s.pumping = true
	var attack botAttack
	hitHumanPrompt := false
	duelEnded := false
	for steps := 0; steps < 400; steps++ {
		status := s.native.Process()
		pkts := s.native.PopMessages()

		var pendingPrompt bool
		var promptPlayer int
		var sawRetry bool
		var lastPromptPkt RawPacket
		var hasPromptPkt bool
		compat := s.native.CompatMode()
		s.State.CompatMode = compat
		if s.secondOpening != nil {
			pkts = s.finishOpeningDeal(pkts)
		}
		for i, pkt := range pkts {
			s.Recorded = append(s.Recorded, RawPacket{Type: pkt.Type, Data: append([]byte(nil), pkt.Data...)})
			if pkt.Type == MsgRetry {
				sawRetry = true
			}
			s.State.LastVisual = 0
			needs, rp := s.State.ApplyMessage(pkt.Type, pkt.Data, compat)
			s.observeRecoveryLocked(pkt.Type)
			if pkt.Type == MsgStart && s.StartDuelChainMode != "" {
				s.ChainMode = NormalizeChainMode(s.StartDuelChainMode)
			}
			if pkt.Type == MsgNewTurn {
				s.pumpContinues = 0
			}
			if pkt.Type == MsgNewPhase || pkt.Type == MsgChainEnd {
				s.maybeAutoResetChainOnLocked()
			}
			s.forwardToBotLocked(pkt, needs, rp)
			if needs {
				pendingPrompt = true
				promptPlayer = rp
				lastPromptPkt = pkt
				hasPromptPkt = true
			}
			// If human goes second, enable step-by-step pacing as soon as Turn 1 begins for the opponent.
			if !s.openingDone && pkt.Type == MsgNewTurn && s.State.Turn >= 1 && s.State.TurnPlayer != s.State.LocalPlayer {
				s.openingDone = true
			}
			// Pace visible non-prompt duel events one-by-one so every summon, chain, move,
			// attack, damage, and phase change can be viewed clearly on the board.
			if s.openingDone && s.paceScale > 0 && !needs {
				var nextPkt *RawPacket
				if i+1 < len(pkts) {
					nextPkt = &pkts[i+1]
				}
				if base := packetActionDelay(pkt, nextPkt, s.State); base > 0 {
					scaled := time.Duration(float64(base) * s.paceScale)
					if scaled > 0 {
						if !s.flushAndPaceLocked(scaled) {
							return
						}
					}
				}
			}
		}
		if s.State.NeedsSync {
			s.State.NeedsSync = false
			s.native.SyncFromCore(s.State)
		}

		if status == OCG_DUEL_STATUS_END || s.State.Winner >= 0 {
			duelEnded = true
			if s.AutoSaveReplay && s.Mode == "solo" && !s.autoSaved && s.Root != "" && s.hasReplayLocked() {
				s.autoSaved = true
				if dest, err := AutoSaveDuelReplayWithFormat(s.Root, s.State.PlayerNames[0], s.State.PlayerNames[1], s.Recorded, nil, s.openingShuffle, "solo", s.AutoSaveReplayLimit, "", s.ReplaySaveFormat); err == nil {
					s.LastSavedReplayPath = dest
					s.lastAutoSavePath = dest
				}
			}
			break
		}
		if status == OCG_DUEL_STATUS_AWAITING && pendingPrompt {
			humanPrompt := (promptPlayer == s.State.LocalPlayer && !s.AutoPilot) ||
				(s.State.TakeOverOpponent && (s.Mode == "solo" || s.Mode == "handtest"))
			if humanPrompt {
				if promptPlayer == 0 {
					s.stopRecoveryLocked()
				}
				// The classic core also emits empty response windows for the
				// controlled opponent. There is no choice to show in either seat.
				if pr := s.State.ActivePrompt; pr.Kind == PromptSelectChain && pr.Cancelable && !pr.Forced && len(pr.Cards) == 0 {
					s.State.LastPrompt = pr
					s.State.ActivePrompt = Prompt{}
					s.recordHandTestAutoIntLocked(-1)
					s.native.SetResponseInt(-1)
					continue
				}
				// Auto-confirm single-option MSG_SELECT_POSITION.
				if s.State.ActivePrompt.Kind == PromptSelectPosition && bits.OnesCount8(s.State.ActivePrompt.PosMask) == 1 {
					posVal := int32(s.State.ActivePrompt.PosMask)
					s.State.LastPrompt = s.State.ActivePrompt
					s.State.ActivePrompt = Prompt{Kind: PromptNone}
					s.recordHandTestAutoIntLocked(posVal)
					s.native.SetResponseInt(posVal)
					continue
				}
				// Auto-pick blind random face-down cards (e.g. Bingo Machine, Go!!!).
				if promptPlayer == s.State.LocalPlayer {
					if idxs, ok := PickBlindFacedownIndices(s.AutoPickBlindFacedown, s.State); ok {
						s.State.LastPrompt = s.State.ActivePrompt
						s.State.ActivePrompt = Prompt{Kind: PromptNone}
						s.State.AddLogEvent(LogSystem, 0, 0, "Auto-picked blind face-down card(s)")
						resp := encodeCardSelection(idxs, s.State.CompatMode)
						s.recordHandTestAutoLocked(resp)
						s.native.SetResponse(resp)
						continue
					}
					// 1-Target Auto-Skip: auto-confirm mandatory prompts with exact 1 legal target set.
					if idxs, ok := PickSingleTargetAutoSkip(s.AutoSkipSingleTarget, s.State); ok {
						s.State.LastPrompt = s.State.ActivePrompt
						s.State.ActivePrompt = Prompt{Kind: PromptNone}
						resp := encodeCardSelection(idxs, s.State.CompatMode)
						s.recordHandTestAutoLocked(resp)
						s.native.SetResponse(resp)
						continue
					}
					// Auto-place Monster / Spell & Trap cards when Auto-Placement is enabled.
					if choices, ok := PickAutoPlaceChoices(s.AutoMonsterPlace, s.AutoSTPlace, s.RandomizePlace, s.State); ok {
						s.State.LastPrompt = s.State.ActivePrompt
						s.State.ActivePrompt = Prompt{Kind: PromptNone}
						resp := encodePlaceResponse(s.State.LocalPlayer, choices)
						s.recordHandTestAutoLocked(resp)
						s.native.SetResponse(resp)
						continue
					}
				}
				// Auto-decline optional chains under active ChainMode + Hold A/S/Mouse overrides, per-card mute, or self-chain blacklist
				// only for the local player's own prompts (never swallow opponent handtrap windows during takeover).
				holdMode := s.activeChainHoldLocked()
				effMode := EffectiveChainMode(s.ChainMode, holdMode)
				if promptPlayer == s.State.LocalPlayer && (ShouldAutoDeclineChain(effMode, s.State) || ShouldAutoPassMutedCard(s.State, s.State.MutedPromptCodes) || ShouldAutoPassSelfChain(s.State, s.State.SelfChainBlacklist)) {
					if s.openingDone && s.paceScale > 0 && ShouldApplyDelayChain(s.DelayChain, holdMode, s.State) {
						if !s.flushAndPaceLocked(s.nextChainDelayLocked()) {
							return
						}
					}
					s.State.LastPrompt = s.State.ActivePrompt
					s.State.ActivePrompt = Prompt{Kind: PromptNone}
					s.recordHandTestAutoIntLocked(-1)
					s.native.SetResponseInt(-1)
					continue
				}
				// Sync live stats/counters before presenting prompt to player
				s.native.SyncFromCore(s.State)
				hitHumanPrompt = true
				s.pumpContinues = 0
				break
			}
			// Opponent AI response: prefer live edopbot sidecar when active.
			// Preserve LastPrompt so any ocgcore MsgRetry restores the bot's prompt (never the human's).
			s.State.LastPrompt = s.State.ActivePrompt
			// If EDOPBot is still finishing async startup in the background:
			// decline optional Turn-1 DP/SP handtrap chains immediately so duel launch stays instant,
			// otherwise wait cleanly for EDOPBot to attach before taking its turn.
			if s.Mode != "handtest" && !sawRetry && s.botBridge == nil && s.botPending && s.botReadyCh != nil {
				if s.State.Turn <= 1 && s.State.TurnPlayer == s.State.LocalPlayer &&
					s.State.ActivePrompt.Kind == PromptSelectChain && !s.State.ActivePrompt.Forced &&
					!promptHasPriorityHandtrap(s.State.ActivePrompt) {
					s.State.ActivePrompt = Prompt{Kind: PromptNone}
					s.native.SetResponseInt(-1)
					continue
				}
				readyCh := s.botReadyCh
				stopCh := s.stopCh
				cb := s.onChange
				s.native.SyncFromCore(s.State)
				s.State.BotThinking = true
				s.State.BotThinkLabel = "EDOPBot is connecting..."
				s.State.LastBanner = "EDOPBot is connecting..."
				s.mu.Unlock()
				if cb != nil {
					cb()
				}
				select {
				case <-readyCh:
				case <-stopCh:
				case <-time.After(15 * time.Second):
				}
				s.mu.Lock()
				s.State.BotThinking = false
				s.State.BotThinkLabel = ""
				if s.closed || s.native == nil {
					s.pumping = false
					s.mu.Unlock()
					return
				}
				if s.botBridge != nil && !s.botBridge.IsClosed() && hasPromptPkt {
					s.forwardToBotLocked(lastPromptPkt, true, promptPlayer)
				}
			}
			var resp []byte
			fromSidecar := false
			thinkStart := time.Now()
			activeBridge := s.botBridge
			thinkLabel := "EDOPBot is thinking..."
			if promptPlayer == s.State.LocalPlayer {
				activeBridge = s.playerBotBridge
				if s.State.CPUvsCPU {
					thinkLabel = "EDOPBot P1 is thinking..."
				} else {
					thinkLabel = "CPU Auto-Pilot..."
				}
			} else if s.State.CPUvsCPU {
				thinkLabel = "EDOPBot P2 is thinking..."
			}
			if (s.Mode == "handtest" || s.State.PassOnlyWall) && promptPlayer != s.State.LocalPlayer {
				resp = computePassDummyResponse(s.State)
			} else if sawRetry {
				// If ocgcore rejected edopbot's previous move, flush any stray queued sidecar reply
				// and recover immediately with built-in AI.
				if activeBridge != nil {
					activeBridge.DrainResponses()
				}
				s.botRetryRecoveries++
				s.botFallbackResponses++
				resp = computeBotResponse(s.State, steps)
			} else if activeBridge != nil && !activeBridge.IsClosed() {
				bridge := activeBridge
				cb := s.onChange
				stopCh := s.stopCh
				waitTimeout := 15 * time.Second
				if scaled := time.Duration(s.botThinkMs) * 8 * time.Millisecond; scaled > waitTimeout {
					waitTimeout = scaled
				}
				if waitTimeout > 35*time.Second {
					waitTimeout = 35 * time.Second
				}
				s.native.SyncFromCore(s.State)
				opening := s.boardOpeningLocked()
				var reply openingReply
				if opening != nil {
					s.recovery = &openingHistory{start: *opening, signature: DeckComboSignature(opening.deal0)}
					if s.botTactics.style != "Combo" {
						opening = nil
					} else {
						reply = s.State.botReads.responses.last[s.State.mapPlayer(1)]
					}
				}
				recovery := s.recoveryLocked()
				if recovery != nil {
					thinkLabel = "Checking combo continuations…"
				}
				s.State.BotThinking = true
				s.State.BotThinkLabel = thinkLabel
				s.State.LastBanner = thinkLabel
				s.mu.Unlock()
				if cb != nil {
					cb()
				}
				var route []string
				var check OpeningCheck
				if opening != nil {
					route, check = compareOpenings(s.Root, *opening, reply, thinkStart.Add(80*time.Millisecond))
				} else if recovery != nil {
					route = recovery.solve(s.Root, thinkStart.Add(150*time.Millisecond))
				}
				botResp, err := bridge.WaitResponseWithStop(waitTimeout, stopCh)
				elapsedMs := float64(time.Since(thinkStart).Microseconds()) / 1000.0
				if err != nil {
					// Replies have no prompt ID. A late reply after timeout would
					// otherwise be applied to the next decision.
					bridge.Close()
				}
				s.mu.Lock()
				if opening != nil {
					s.openingCheck = check
					s.botTactics.route = route
					s.botTactics.openingSteps = len(route)
				}
				s.State.BotThinking = false
				s.State.BotThinkLabel = ""
				if s.closed || s.native == nil {
					s.pumping = false
					s.mu.Unlock()
					return
				}
				if recovery != nil && err == nil {
					s.installRecoveryLocked(recovery, route)
				}
				if check.Changed && s.botTactics.log {
					if check.Fired > 0 {
						s.State.AddLog("CPU · Changed the opening after testing both starters against a simulated " + s.State.cardName(check.Trap) + ".")
					} else {
						s.State.AddLog("CPU · Changed the opening after comparing both starters on another draw order.")
					}
				}
				if err != nil {
					s.botSidecarTimeouts++
					s.botFallbackResponses++
					resp = computeBotResponse(s.State, steps)
				} else {
					s.botSidecarResponses++
					s.botLatenciesMs = append(s.botLatenciesMs, elapsedMs)
					s.State.BotLastMs = int(elapsedMs + 0.5)
					resp = botResp
					fromSidecar = true
				}
			} else {
				s.botFallbackResponses++
				resp = computeBotResponse(s.State, steps)
			}
			if sawRetry {
				attack = botAttack{}
			} else if s.Mode == "solo" && !s.State.PassOnlyWall {
				reviewed := attack.review(s.State, resp, fromSidecar)
				if !bytes.Equal(reviewed, resp) {
					s.botBattleOverrides++
					if s.botTactics.log {
						s.State.AddLog("CPU · Adjusted battle order or target after checking damage and survival.")
					}
				}
				resp = s.botTactics.decide(s.State, reviewed, fromSidecar)
				s.recordOpeningChoiceLocked(lastPromptPkt, resp)
			}
			// Give a calm readable beat between bot decisions on opponent's turn (or when bot chains on our turn),
			// without adding delay when the bot simply declines an optional chain on the human's turn.
			if s.openingDone && s.paceScale > 0 && s.Mode != "handtest" && !s.State.PassOnlyWall && !sawRetry {
				isOppTurn := s.State.TurnPlayer != s.State.LocalPlayer
				isDeclinedChain := s.State.ActivePrompt.Kind == PromptSelectChain && isDeclineIntResponse(resp)
				if isOppTurn || !isDeclinedChain {
					minBeat := time.Duration(float64(340*time.Millisecond) * s.paceScale)
					if rem := minBeat - time.Since(thinkStart); rem > 15*time.Millisecond {
						if !s.flushAndPaceLocked(rem) {
							return
						}
					}
				}
			}
			s.State.LastBanner = ""
			s.State.ActivePrompt = Prompt{Kind: PromptNone}
			if s.Mode == "handtest" {
				s.handTestHistory = append(s.handTestHistory, handTestStep{resp: append([]byte(nil), resp...), isUser: false})
			}
			s.native.SetResponse(resp)
		}
		if status == OCG_DUEL_STATUS_AWAITING && !pendingPrompt {
			// Fallback safe response for uncommon sub-prompts
			if s.Mode == "handtest" {
				s.handTestHistory = append(s.handTestHistory, handTestStep{resp: []byte{0, 0, 0, 0}, isUser: false})
			}
			s.native.SetResponseInt(0)
		}
	}
	needsContinue := !hitHumanPrompt && !duelEnded && s.pumpContinues < 20
	continuePumping := !s.closed && s.native != nil && s.State.Winner < 0 && (s.State.CPUvsCPU || s.AutoPilot || needsContinue)
	if continuePumping && needsContinue && !s.State.CPUvsCPU && !s.AutoPilot {
		s.pumpContinues++
	}
	s.openingDone = true
	s.pumping = false
	cb := s.onChange
	asyncContinue := s.asyncPump || s.State.CPUvsCPU || s.AutoPilot
	s.mu.Unlock()

	if cb != nil {
		cb()
	}
	if continuePumping {
		if asyncContinue {
			go s.pumpLocal()
		} else {
			s.pumpLocal()
		}
	}
}

func computePassDummyResponse(st *DuelState) []byte {
	var b [4]byte
	switch st.ActivePrompt.Kind {
	case PromptIdleCmd:
		binary.LittleEndian.PutUint32(b[:], 7) // End Phase immediately
		return b[:]
	case PromptBattleCmd:
		binary.LittleEndian.PutUint32(b[:], 3) // End Phase
		return b[:]
	case PromptSelectChain:
		binary.LittleEndian.PutUint32(b[:], ^uint32(0)) // Decline chain
		return b[:]
	case PromptSelectYesNo, PromptSelectEffectYN:
		binary.LittleEndian.PutUint32(b[:], 0)
		return b[:]
	default:
		return computeBotResponse(st, 0)
	}
}

// rushMaximumHandAnalysis scans me's hand for Rush Duel Maximum Monster trios ([L], Center, [R]),
// returning families with all 3 parts ready (complete) and families with 2 of 3 parts held (partial).
func rushMaximumHandAnalysis(st *DuelState, me int) (complete map[string]bool, partial map[string]bool) {
	if st == nil || st.DB == nil || me < 0 || me >= len(st.Hand) {
		return nil, nil
	}
	parts := make(map[string]uint8)
	for _, hc := range st.Hand[me] {
		if hc == nil {
			continue
		}
		c := st.DB.Cards[hc.Code]
		if c == nil || !c.IsMaximum() {
			continue
		}
		fam := c.MaximumFamily()
		if fam == "" {
			continue
		}
		switch c.MaximumPart() {
		case "L":
			parts[fam] |= 1
		case "C":
			parts[fam] |= 2
		case "R":
			parts[fam] |= 4
		}
	}
	for fam, mask := range parts {
		switch mask {
		case 7:
			if complete == nil {
				complete = make(map[string]bool)
			}
			complete[fam] = true
		case 3, 5, 6:
			if partial == nil {
				partial = make(map[string]bool)
			}
			partial[fam] = true
		}
	}
	return complete, partial
}

const botIdleStepLimit = 40

// computeBotResponse chooses strong legal MR5 moves for the local AI opponent.
func computeBotResponse(st *DuelState, loopStep int) []byte {
	pr := st.ActivePrompt
	intResp := func(v int32) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(v))
		return b[:]
	}

	switch pr.Kind {
	case PromptIdleCmd:
		// Guard against repeating optional loops in fallback builtin AI.
		me := st.mapPlayer(uint8(pr.Player))
		if loopStep > botIdleStepLimit {
			if pr.CanBP && botHasProfitableAttack(st, me) {
				return intResp(6)
			}
			return intResp(7)
		}
		myMonsterCount, maxMyATK := botFieldMonsterSummary(st, me)
		isRush := st.IsRushDuel()
		rushHasTributeBoss := false
		var rushMaxComplete, rushMaxPartial map[string]bool
		if isRush && st.DB != nil {
			rushMaxComplete, rushMaxPartial = rushMaximumHandAnalysis(st, me)
			for _, hc := range st.Hand[me] {
				if hc != nil {
					if c := st.DB.Cards[hc.Code]; c != nil && c.IsMonster() && c.Level() >= 5 && !rushMaxComplete[c.MaximumFamily()] {
						rushHasTributeBoss = true
						break
					}
				}
			}
		}
		opp := 1 - (me & 0x1)
		oppMonsterCount, _ := botFieldMonsterSummary(st, opp)
		oppSTCount := 0
		for _, sc := range st.SZone[opp] {
			if sc != nil {
				oppSTCount++
			}
		}
		// Pre-scan whether we have real proactive plays (non-handtrap Normal Summon, non-locking
		// Special Summon, or non-handtrap/non-Imperm/non-trap activation) so we sequence combos
		// before burning reactive traps/handtraps or summon-locking board breakers like TY-PHON.
		hasProactivePlay := false
		hasOwnStarterOrSummon := false
		useStarterBeforeLink := false
		for _, a := range pr.Actions {
			var c *data.Card
			if st.DB != nil {
				c = st.DB.Cards[a.Code]
			}
			switch a.Category {
			case 0: // Normal Summon
				if !isKeepInHandHandtrap(a.Code) {
					hasProactivePlay = true
					hasOwnStarterOrSummon = true
				}
			case 1: // SpSummon
				if !botCardLocksFurtherSummons(st, c) {
					hasProactivePlay = true
				}
			case 5: // Activate
				if isLingeringDrawHandtrapCode(a.Code) || isKeepInHandHandtrap(a.Code) || a.Code == 10045474 || a.Code == 27204311 || a.Code == cardCalledBy {
					continue
				}
				if !isRush && myMonsterCount == 1 && botHasUnusedStarter(st, me, a) {
					useStarterBeforeLink = true
				}
				hasProactivePlay = true
				if c == nil || !c.IsTrap() {
					hasOwnStarterOrSummon = true
				}
			}
		}
		// Priority: Starters/Searchers & strong Special Summons > Activate > Normal Summon > Reposition > Set S/T > Set Monster > Battle Phase > End Phase
		bestIdx := -1
		bestCat := -1
		bestScore := int32(-1)
		for _, a := range pr.Actions {
			atk := int32(1000)
			var card *data.Card
			if st.DB != nil {
				if c := st.DB.Cards[a.Code]; c != nil {
					card = c
					atk = c.ATK
				}
			}
			score := atk
			switch a.Category {
			case 1: // SpSummon
				if useStarterBeforeLink && a.Loc == LocExtra && card != nil && card.IsLink() && card.Level() == 1 {
					continue
				}
				// Avoid blindly linking a stronger sole monster into a low-ATK Link-1 (e.g. Link Decoder)
				// when it is a strict board downgrade with no search/extender text.
				if a.Loc == LocExtra && atk <= 500 && myMonsterCount == 1 && maxMyATK >= atk+1000 && !botCardHasSummonValue(st, a.Code) {
					continue
				}
				if botCardLocksFurtherSummons(st, card) {
					// Summon-locking board breakers (e.g. Super Starslayer TY-PHON - Sky Crisis)
					// should only be used as a last resort after combo/starter plays, and never
					// into an empty opponent monster board when we already have presence.
					if oppMonsterCount == 0 && myMonsterCount > 0 {
						continue
					}
					score = 2200 + atk/10
				} else if isRush && card != nil && card.IsMaximum() {
					// Always prioritize Maximum Summon when all 3 [L]/[C]/[R] pieces are assembled!
					score += 9200
				} else {
					score += 5000
					if botCardHasSummonValue(st, a.Code) {
						score += 450
					}
					if card != nil && card.IsExtra() && (botCardDescHas(card, "negate") || st.CardIR(a.Code).HasCategory("NEGATE")) {
						score += 600
						// Nibiru-aware 5th-summon sequencing: if we are at 4 summons this turn
						// and Bayesian belief still estimates meaningful Nibiru risk, prioritize
						// establishing a monster negate ON the 5th summon!
						if st.TurnSummons[me] == 4 && st.BeliefEngine().Prob(BeliefTagNibiru) >= 0.14 {
							score += 900
						}
					}
				}
			case 5: // Activate
				// Never burn opponent-turn draw handtraps (Maxx "C", Mulcharmies) or reactive-only
				// handtraps (Effect Veiler, Ghost Ogre, Nibiru) as idle Main Phase actions on our own turn.
				if isLingeringDrawHandtrapCode(a.Code) || isKeepInHandHandtrap(a.Code) || a.Code == 27204311 || a.Code == cardCalledBy {
					continue
				}
				// Don't waste Infinite Impermanence on our own Main Phase with no board/follow-up
				// or when opponent has no live disruption/floodgate to turn off; save/set it for opponent's turn.
				// Conversely, when opponent has a live negate/floodgate AND we have a proactive play,
				// lead with Imperm BEFORE committing our Normal Summon into their negate!
				if a.Code == 10045474 {
					if oppMonsterCount == 0 || (myMonsterCount == 0 && !hasProactivePlay) {
						continue
					}
					if !botOppHasLiveDisruptionOrFloodgate(st, opp) {
						continue
					}
					score += 6200
					break
				}
				score += 4800
				if a.Loc == LocHand || a.Loc == LocGrave {
					score += 400
				}
				if card != nil {
					// On our own turn, sequence Field/Normal Spells and monster effects ahead of
					// Traps (especially Traps that banish/tribute our sole body before we summon/climb).
					if card.IsTrap() {
						if hasOwnStarterOrSummon && myMonsterCount <= 1 && botCardDescHas(card, "banish 1 ") {
							score -= 2200
						} else {
							score -= 1400
						}
					}
					// Prioritize starters/searchers/draw spells before committing summons.
					actIR := st.CardIR(a.Code)
					if botCardDescHas(card, "add 1 ") || botCardDescHas(card, "draw 2") || botCardDescHas(card, "draw 1") || actIR.HasCategory("SEARCH") || actIR.HasCategory("DRAW") || actIR.HasOpAction("SEARCH_DECK") {
						score += 900
					}
					if botCardDescHas(card, "special summon") || actIR.HasCategory("SPECIAL_SUMMON") {
						score += 450
					}
					// Don't waste pure backrow removal on empty opponent S/T or pure monster wipes on empty opponent field.
					if (botCardIsBackrowWipe(a.Code) || (actIR != nil && actIR.HasBackrowOnlyRemoval)) && oppSTCount == 0 {
						continue
					}
					if (botCardIsMonsterWipe(a.Code) || (actIR != nil && actIR.HasMonsterOnlyRemoval)) && oppMonsterCount == 0 {
						continue
					}
				}
			case 0: // Normal Summon
				if isKeepInHandHandtrap(a.Code) {
					if myMonsterCount == 0 {
						continue
					}
					score = 800 + atk
				} else {
					score += 4000
					if botCardHasNormalSummonValue(st, card) {
						score += 900
					}
					if isRush && card != nil {
						fam := card.MaximumFamily()
						if fam != "" && rushMaxComplete[fam] {
							// Never waste a piece of a complete Maximum trio via individual Normal Summon.
							continue
						}
						if fam != "" && rushMaxPartial[fam] && myMonsterCount > 0 {
							// Hold 2-of-3 Maximum pieces when we already have board presence.
							score = 600 + atk/2
						} else if card.Level() >= 5 {
							// In Rush Duel (unlimited Normal Summons + draw until 5):
							// prioritize Tribute Summoning Level 5+ bosses when ready, or playing
							// Level 1-4 monsters as tribute fodder / board pressure.
							score += 1100
						} else if rushHasTributeBoss && myMonsterCount < 2 {
							score += 650
						}
					}
				}
			case 4: // Set Spell/Trap
				// Prefer setting Traps & Quick-Play Spells; avoid clogging S/T zones with dead Normal Spells
				// except in Rush Duel where emptying the hand lets you draw up to 5 cards next turn.
				if st.DB != nil {
					if c := st.DB.Cards[a.Code]; c != nil {
						if c.IsTrap() {
							score += 1800
						} else if c.IsSpell() && c.Type&data.TypeQuickPlay != 0 {
							score += 1500
						} else if isRush {
							score += 900
						} else {
							// Keep Normal/Continuous Spells in hand unless hand size would force discard.
							if len(st.Hand[me]) <= 6 {
								continue
							}
							score += 200
						}
					} else {
						score += 1200
					}
				} else {
					score += 1200
				}
			case 2: // Reposition (e.g. switch a Defense monster to Attack before Battle Phase)
				if !pr.CanBP {
					continue
				}
				fc := st.getCard(me, LocMZone, a.Seq)
				if fc == nil || !fc.IsDefense() {
					continue
				}
				monATK := botActionATK(st, a)
				opp := 1 - (me & 0x1)
				if monATK <= 0 || bestBattleRank(st, opp, monATK, false).outcome < clearMonster {
					continue
				}
				score = 2600 + monATK
			case 3: // Set Monster
				if isKeepInHandHandtrap(a.Code) {
					continue
				}
				if isRush && card != nil {
					fam := card.MaximumFamily()
					if fam != "" && rushMaxComplete[fam] {
						continue
					}
					if fam != "" && rushMaxPartial[fam] && myMonsterCount > 0 {
						continue
					}
				}
				score += 500
				if isRush && !pr.CanBP && card != nil && card.DEF > card.ATK && !rushHasTributeBoss {
					// On Turn 1 in Rush Duel, setting high-DEF low-level walls protects LP while cycling hand.
					score = 4100 + card.DEF
				}
			default:
				continue
			}
			if score > bestScore {
				bestScore = score
				bestCat = a.Category
				bestIdx = a.Index
			}
		}
		if bestCat >= 0 {
			return intResp(int32((bestIdx << 16) | bestCat))
		}
		if pr.CanBP && botHasProfitableAttack(st, me) {
			return intResp(6) // Enter Battle Phase
		}
		return intResp(7) // End Phase

	case PromptBattleCmd:
		return intResp(botBattleCommand(st))

	case PromptSelectChain:
		if pr.Forced && len(pr.Cards) > 0 {
			return intResp(0)
		}
		if idx := pickSmartChainIndex(st, pr); idx >= 0 {
			return intResp(int32(idx))
		}
		return intResp(-1)

	case PromptSelectYesNo, PromptSelectEffectYN:
		if decideBotYesNo(st, pr, loopStep) {
			return intResp(1)
		}
		return intResp(0)

	case PromptSelectPosition:
		wantDef := false
		posCode := pr.EffectCode
		if posCode == 0 && len(pr.Cards) > 0 {
			posCode = pr.Cards[0].effectiveCode()
		}
		if st.DB != nil && posCode != 0 {
			if c := st.DB.Cards[posCode]; c != nil && !c.IsLink() {
				if (c.ATK <= 500 && c.DEF > c.ATK) || (c.DEF >= c.ATK+500 && c.ATK < 1500) || (st.Turn == 1 && c.DEF >= c.ATK && c.ATK < 1800) {
					wantDef = true
				}
			}
		}
		if wantDef {
			if pr.PosMask&uint8(PosFaceUpDefense) != 0 {
				return intResp(int32(PosFaceUpDefense))
			}
			if pr.PosMask&uint8(PosFaceDownDefense) != 0 {
				return intResp(int32(PosFaceDownDefense))
			}
		}
		if pr.PosMask&uint8(PosFaceUpAttack) != 0 {
			return intResp(int32(PosFaceUpAttack))
		}
		if pr.PosMask&uint8(PosFaceUpDefense) != 0 {
			return intResp(int32(PosFaceUpDefense))
		}
		if pr.PosMask&uint8(PosFaceDownDefense) != 0 {
			return intResp(int32(PosFaceDownDefense))
		}
		return intResp(1)

	case PromptSelectPlace:
		// Pick pr.Min distinct available bits in PlaceMask using tactical zone priority:
		// center monster columns / non-Pendulum S/T columns, avoiding known Imperm columns.
		need := pr.Min
		if need < 1 {
			need = 1
		}
		choices := pickSmartBotPlaces(st, pr.PlaceMask, need)
		if len(choices) > 0 {
			return encodePlaceResponse(st.LocalPlayer, choices)
		}
		return []byte{uint8(pr.Player), uint8(LocMZone), 0}

	case PromptSelectCard, PromptSelectTribute:
		n := pr.Min
		if n <= 0 && pr.Cancelable {
			return intResp(-1)
		}
		if n < 0 {
			n = 0
		}
		if n > len(pr.Cards) {
			n = len(pr.Cards)
		}
		idxs := selectBotCardIndices(st, pr, n)
		return encodeCardSelection(idxs, st.CompatMode)

	case PromptSelectUnselect:
		if pr.Finishable {
			return encodeUnselectResponse(0, true, st.CompatMode)
		}
		if bestIdx, ok := pickBestBotUnselectIndex(st, pr); ok {
			return encodeUnselectResponse(bestIdx, false, st.CompatMode)
		}
		if pr.Cancelable {
			return encodeUnselectResponse(0, true, st.CompatMode)
		}
		if len(pr.Cards) > 0 {
			return encodeUnselectResponse(pr.Cards[0].Index, false, st.CompatMode)
		}
		return encodeUnselectResponse(0, true, st.CompatMode)

	case PromptSelectSum:
		if optIdxs := solveBotSelectSumSmart(st, pr); len(optIdxs) > 0 || pr.MustCount > 0 {
			return encodeSumResponse(pr.MustCount, optIdxs, st.CompatMode)
		}
		return intResp(0)

	case PromptSelectCounter:
		counts := make([]uint16, len(pr.Cards))
		rem := int(pr.TargetSum)
		for i, ch := range pr.Cards {
			if rem <= 0 {
				break
			}
			take := int(ch.Value)
			if take > rem {
				take = rem
			}
			counts[i] = uint16(take)
			rem -= take
		}
		buf := make([]byte, len(counts)*2)
		for i, c := range counts {
			binary.LittleEndian.PutUint16(buf[i*2:], c)
		}
		return buf

	case PromptAnnounceRace:
		mask := pickLowestBits(pr.AvailMask, pr.Min)
		if st.CompatMode {
			return intResp(int32(mask))
		}
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], mask)
		return b[:]

	case PromptAnnounceAttrib:
		mask := pickLowestBits(pr.AvailMask, pr.Min)
		return intResp(int32(mask))

	case PromptAnnounceCard:
		if st.DB != nil {
			for _, c := range st.DB.Sorted {
				if MatchesAnnounceFilter(c, pr.AnnounceOpcodes) {
					return intResp(int32(c.ID))
				}
			}
		}
		return intResp(0)

	case PromptRPS:
		return intResp(int32(RandomRPS()))

	case PromptSelectOption, PromptAnnounceNumber:
		return intResp(0)

	case PromptSortCard, PromptSortChain:
		return encodeSortResponse(nil, true)
	}
	return intResp(0)
}

func botFieldMonsterSummary(st *DuelState, con int) (count int, maxATK int32) {
	if st == nil || con < 0 || con > 1 {
		return 0, 0
	}
	for _, fc := range st.MZone[con] {
		if fc == nil {
			continue
		}
		count++
		if !fc.IsFaceUp() {
			continue // A set defender is a blocker, not a known ATK value.
		}
		atk := fc.ATK
		if atk <= 0 && st.DB != nil {
			if c := st.DB.Cards[fc.Code]; c != nil && c.ATK > atk {
				atk = c.ATK
			}
		}
		if atk > maxATK {
			maxATK = atk
		}
	}
	return count, maxATK
}

func botFieldSTCount(st *DuelState, con int) int {
	if st == nil || con < 0 || con > 1 {
		return 0
	}
	count := 0
	for _, fc := range st.SZone[con] {
		if fc != nil {
			count++
		}
	}
	return count
}

func botIsReactiveNegateCode(code uint32) bool {
	switch code {
	case 14558127, // Ash Blossom & Joyous Spring
		41420027, // Solemn Judgment
		40605147, // Solemn Strike
		65681983, // Crossout Designator
		73642296, // Ghost Belle & Haunted Mansion
		59438930, // Ghost Ogre & Snow Rabbit
		40366667, // Dominus Impulse
		97045737, // Dominus Purge
		97268402, // Effect Veiler
		10045474: // Infinite Impermanence
		return true
	}
	return false
}

func botIsSelfNegateRisk(st *DuelState, c *data.Card, code uint32) bool {
	if botIsReactiveNegateCode(code) {
		return true
	}
	if ir := st.CardIR(code); ir != nil && ir.HasScript {
		if ir.HasOppOnlyNegate {
			return false
		}
		if ir.HasSelfNegateRisk {
			return true
		}
	}
	if c == nil {
		return false
	}
	if botCardDescHas(c, "when your opponent activates") || botCardDescHas(c, "your opponent activates") {
		return false
	}
	return botCardDescHas(c, "negate the activation") ||
		botCardDescHas(c, "negate that effect") ||
		botCardDescHas(c, "negate the summon")
}

func botIsBeneficialYesNoCard(st *DuelState, c *data.Card, code uint32) bool {
	switch code {
	case 26202165, 504700178, // Sangan
		78010363,           // Witch of the Black Forest
		31560081,           // Magician of Faith
		8131171, 511000818: // Sinister Serpent
		return true
	}
	if ir := st.CardIR(code); ir != nil && ir.IsBeneficialYesNo() {
		return true
	}
	if c == nil {
		return false
	}
	if botCardDescHas(c, "negate") {
		return false
	}
	if botCardDescHas(c, "if this card is banished") && botCardDescHas(c, "special summon") {
		return true
	}
	return botCardDescHas(c, "add 1 ") ||
		botCardDescHas(c, "draw 1 ") ||
		botCardDescHas(c, "draw 2 ") ||
		botCardDescHas(c, "set 1 ") ||
		(botCardDescHas(c, "special summon") && !botCardDescHas(c, "destroy 1 monster") && !botCardDescHas(c, "destroy 1 spell/trap"))
}

func botIsBackrowOnlyRemoval(st *DuelState, c *data.Card, code uint32) bool {
	switch code {
	case 5318639, // Mystical Space Typhoon
		60082869, // Dust Tornado
		71413901, // Breaker the Magical Warrior
		4929256,  // Mobius the Frost Monarch
		8267140,  // Cosmic Cyclone
		43898403, // Twin Twisters
		89882100, // Night Beam
		18144506: // Harpie's Feather Duster
		return true
	}
	if ir := st.CardIR(code); ir != nil && ir.HasBackrowOnlyRemoval {
		return true
	}
	if c == nil {
		return false
	}
	hasST := botCardDescHas(c, "spell/trap") || botCardDescHas(c, "spell or trap")
	if !hasST || botCardDescHas(c, "monster") || botCardDescHas(c, "from your deck") || botCardDescHas(c, "from your gy") {
		return false
	}
	return botCardDescHas(c, "destroy") || botCardDescHas(c, "banish") || botCardDescHas(c, "return")
}

func botIsMonsterOnlyRemoval(st *DuelState, c *data.Card, code uint32) bool {
	switch code {
	case 51945556, // Zaborg the Thunder Monarch
		54652250, // Man-Eater Bug
		97169186, // Smashing Ground
		66788016, // Fissure
		79759861, // Tribute to the Doomed
		83555666: // Ring of Destruction
		return true
	}
	if ir := st.CardIR(code); ir != nil && ir.HasMonsterOnlyRemoval {
		return true
	}
	if c == nil {
		return false
	}
	if botCardDescHas(c, "spell/trap") || botCardDescHas(c, "special summon") || botCardDescHas(c, "add 1 ") || botCardDescHas(c, "your gy") || botCardDescHas(c, "your deck") {
		return false
	}
	hasMonsterTarget := botCardDescHas(c, "1 monster on the field") ||
		botCardDescHas(c, "1 face-up monster") ||
		botCardDescHas(c, "destroy 1 monster") ||
		botCardDescHas(c, "banish 1 monster")
	return hasMonsterTarget && (botCardDescHas(c, "destroy") || botCardDescHas(c, "banish"))
}

// botParseLPCostFromText extracts an explicit "pay <N> lp" / "paying <N> lp" integer cost from card or prompt text.
func botParseLPCostFromText(text string) int {
	low := strings.ToLower(text)
	search := low
	for {
		idx := strings.Index(search, "pay")
		if idx < 0 {
			return 0
		}
		after := search[idx+3:]
		var rest string
		if strings.HasPrefix(after, " ") {
			rest = after[1:]
		} else if strings.HasPrefix(after, "ing ") {
			rest = after[4:]
		} else {
			search = after
			continue
		}
		val := 0
		digits := 0
		for i := 0; i < len(rest); i++ {
			ch := rest[i]
			if ch >= '0' && ch <= '9' {
				val = val*10 + int(ch-'0')
				digits++
				continue
			}
			if ch == ',' && digits > 0 {
				continue
			}
			rest = rest[i:]
			break
		}
		if digits > 0 {
			trimmed := strings.TrimLeft(rest, " ")
			if strings.HasPrefix(trimmed, "lp") || strings.HasPrefix(trimmed, "life point") {
				return val
			}
		}
		search = after
	}
}

func botParseLPCost(st *DuelState, c *data.Card, code uint32, title string) int {
	if c != nil {
		if cost := botParseLPCostFromText(c.DescEN); cost > 0 {
			return cost
		}
		if cost := botParseLPCostFromText(c.Desc); cost > 0 {
			return cost
		}
	}
	if cost := botParseLPCostFromText(title); cost > 0 {
		return cost
	}
	if ir := st.CardIR(code); ir != nil && ir.MaxLPCost > 0 {
		return ir.MaxLPCost
	}
	return 0
}

// decideBotYesNo evaluates optional MSG_SELECT_EFFECTYN / MSG_SELECT_YESNO prompts with
// tactical guards against self-negation, self-popping on empty opponent boards, wasted
// own-turn handtraps, and fatal or critical LP burns while preserving combo/search triggers.
func decideBotYesNo(st *DuelState, pr Prompt, loopStep int) bool {
	// Prevent infinite optional-trigger loops when a card repeatedly prompts within one pump cycle.
	if loopStep > 80 {
		return false
	}
	if st == nil {
		return true
	}

	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)
	isOwnTurn := st.TurnPlayer == me
	myMonCount, myMaxATK := botFieldMonsterSummary(st, me)
	oppMonCount, oppMaxATK := botFieldMonsterSummary(st, opp)
	mySTCount := botFieldSTCount(st, me)
	oppSTCount := botFieldSTCount(st, opp)
	myLP := st.LP[me]
	oppLP := st.LP[opp]

	topIsMine := false
	topIsOpp := false
	if n := len(st.ChainStack); n > 0 {
		top := st.ChainStack[n-1]
		if !top.Negated && !top.Solved {
			topIsMine = top.Con == me
			topIsOpp = top.Con == opp
		}
	}

	code := pr.EffectCode
	if code == 0 && len(pr.Cards) > 0 {
		code = pr.Cards[0].effectiveCode()
	}
	if code == 0 && len(st.ChainStack) > 0 {
		if top := st.ChainStack[len(st.ChainStack)-1]; top.Con == me {
			code = top.Code
		}
	}
	var card *data.Card
	if st.DB != nil && code != 0 {
		card = st.DB.Cards[code]
	}

	// 1. Never negate our own live chain link.
	if topIsMine && botIsSelfNegateRisk(st, card, code) {
		return false
	}

	// 2. Reactive handtrap / opponent-turn timing guards.
	if isLingeringDrawHandtrapCode(code) {
		if isOwnTurn && !topIsOpp {
			return false
		}
		if !isOwnTurn && st.Phase == PhaseEnd {
			return false
		}
	}
	if code == 97268402 || code == 10045474 {
		if oppMonCount == 0 {
			return false
		}
		if isOwnTurn && !topIsOpp && !botOppHasLiveDisruptionOrFloodgate(st, opp) {
			return false
		}
	}
	if code == 27204311 && (isOwnTurn || oppMonCount == 0) {
		return false
	}

	// 3. LP cost & self-burn guards (checked before beneficial trigger fast-path).
	switch code {
	case 44656491: // Messenger of Peace (100 LP maintenance)
		if myLP <= 1000 || (myMaxATK >= 1500 && oppMonCount == 0) {
			return false
		}
	case 41420027: // Solemn Judgment (half LP)
		if (isOwnTurn && !topIsOpp) || (myLP <= 2000 && !topIsOpp) {
			return false
		}
	case 40605147: // Solemn Strike (1500 LP)
		if myLP <= 1500 || (isOwnTurn && !topIsOpp) {
			return false
		}
	case 83555666, 511000824, 511000825: // Ring of Destruction
		if myLP <= 2000 && oppLP > myLP {
			return false
		}
	}
	if lpCost := botParseLPCost(st, card, code, pr.Title); lpCost > 0 {
		if myLP <= lpCost {
			return false
		}
		if lpCost >= 800 && myLP-lpCost <= 1000 && oppLP > myLP {
			return false
		}
		if lpCost >= 2000 && myLP-lpCost <= 1000 {
			return false
		}
	}

	// 4. Beneficial search / draw / set / banish-revive triggers: always answer YES once safe.
	if botIsBeneficialYesNoCard(st, card, code) {
		return true
	}

	// 5. Board-aware self-pop / self-wipe guards.
	if code == 19613556 && (oppSTCount == 0 || oppSTCount < mySTCount) { // Heavy Storm
		return false
	}
	if (code == 53582587 || code == 53129443) && (oppMonCount == 0 || oppMonCount < myMonCount || (oppMonCount == myMonCount && myMaxATK > oppMaxATK)) {
		return false
	}
	if botIsBackrowOnlyRemoval(st, card, code) && oppSTCount == 0 {
		return false
	}
	if botIsMonsterOnlyRemoval(st, card, code) && oppMonCount == 0 && myMonCount > 0 {
		return false
	}

	// 6. Title-only fallback heuristics when prompt carries no card code.
	if code == 0 && pr.Title != "" {
		titleLow := strings.ToLower(pr.Title)
		if strings.Contains(titleLow, "destroy") && strings.Contains(titleLow, "spell/trap") && !strings.Contains(titleLow, "monster") && oppSTCount == 0 {
			return false
		}
		if strings.Contains(titleLow, "destroy") && strings.Contains(titleLow, "monster") && !strings.Contains(titleLow, "spell/trap") && oppMonCount == 0 && myMonCount > 0 {
			return false
		}
	}

	return true
}

func botCardHasSummonValue(st *DuelState, code uint32) bool {
	if st == nil {
		return false
	}
	if ir := st.CardIR(code); ir != nil && ir.HasSummonValue() {
		return true
	}
	if st.DB == nil {
		return false
	}
	c := st.DB.Cards[code]
	if c == nil {
		return false
	}
	low := strings.ToLower(c.DescEN)
	if low == "" {
		low = strings.ToLower(c.Desc)
	}
	return strings.Contains(low, "if this card is link summoned") ||
		strings.Contains(low, "if this card is special summoned") ||
		strings.Contains(low, "add 1 ")
}

func botCardHasNormalSummonValue(st *DuelState, c *data.Card) bool {
	if c == nil {
		return false
	}
	if ir := st.CardIR(c.ID); ir != nil && ir.HasNormalSummonValue() {
		return true
	}
	return botCardDescHas(c, "if this card is normal or special summoned") ||
		botCardDescHas(c, "if this card is normal summoned") ||
		botCardDescHas(c, "when this card is normal summoned") ||
		botCardDescHas(c, "when this card is normal or special summoned")
}

func botCardLocksFurtherSummons(st *DuelState, c *data.Card) bool {
	if c == nil {
		return false
	}
	if c.ID == 93039339 { // Super Starslayer TY-PHON - Sky Crisis
		return true
	}
	if ir := st.CardIR(c.ID); ir != nil && ir.LocksFurtherSummons(c.IsExtra()) {
		return true
	}
	return c.IsExtra() && botCardDescHas(c, "cannot normal or special summon")
}

func botCardHasBanishTrigger(st *DuelState, code uint32) bool {
	if st == nil || code == 0 {
		return false
	}
	if ir := st.CardIR(code); ir != nil && ir.HasBanishTrigger() {
		return true
	}
	if st.DB == nil {
		return false
	}
	c := st.DB.Cards[code]
	if c == nil {
		return false
	}
	return botCardDescHas(c, "if this card is banished") ||
		botCardDescHas(c, "when this card is banished")
}

func botOppHasLiveDisruptionOrFloodgate(st *DuelState, opp int) bool {
	if st == nil || st.DB == nil || opp < 0 || opp > 1 {
		return false
	}
	for _, fc := range st.MZone[opp] {
		if fc == nil || !fc.IsFaceUp() || fc.Disabled || fc.Code == 0 {
			continue
		}
		if ir := st.CardIR(fc.Code); ir != nil && ir.HasLiveDisruptionOrFloodgate() {
			return true
		}
		c := st.DB.Cards[fc.Code]
		if c == nil {
			continue
		}
		if botCardDescHas(c, "negate") ||
			botCardDescHas(c, "cannot activate") ||
			botCardDescHas(c, "neither player can") ||
			botCardDescHas(c, "your opponent cannot") ||
			botCardDescHas(c, "(quick effect)") {
			return true
		}
	}
	return false
}

// botActiveChainTargetBonus strongly prioritizes an opponent's card that is currently
// resolving/activating on the ChainStack (non-negated, unsolved) so reactive negates
// like Effect Veiler and Infinite Impermanence target the active CL rather than an idle beater.
func botActiveChainTargetBonus(st *DuelState, opp int, ch CardChoice) int {
	if st == nil || len(st.ChainStack) == 0 || ch.Con != opp {
		return 0
	}
	chCode := ch.effectiveCode()
	for i := len(st.ChainStack) - 1; i >= 0; i-- {
		cl := st.ChainStack[i]
		if cl.Con != opp || cl.Negated || cl.Solved {
			continue
		}
		if cl.Loc == ch.Loc && cl.Seq == ch.Seq {
			return 12000 + i*500
		}
		if cl.Code != 0 && chCode != 0 && cl.Code == chCode && cl.Loc == ch.Loc {
			return 10000 + i*500
		}
	}
	return 0
}

func botActionATK(st *DuelState, a ActionOption) int32 {
	if st != nil && a.Loc == LocMZone && a.Con >= 0 && a.Con <= 1 && a.Seq >= 0 && a.Seq < len(st.MZone[a.Con]) {
		if fc := st.MZone[a.Con][a.Seq]; fc != nil && fc.ATK >= 0 {
			return fc.ATK
		}
	}
	if st != nil && st.DB != nil {
		if c := st.DB.Cards[a.Code]; c != nil && c.ATK >= 0 {
			return c.ATK
		}
	}
	return 0
}

func botHasProfitableAttack(st *DuelState, me int) bool {
	if st == nil || me < 0 || me > 1 {
		return false
	}
	opp := 1 - (me & 0x1)
	for _, fc := range st.MZone[me] {
		if fc == nil || !fc.IsFaceUp() || fc.IsDefense() {
			continue
		}
		atk := fc.ATK
		if atk <= 0 && st.DB != nil {
			if c := st.DB.Cards[fc.Code]; c != nil && c.ATK > 0 {
				atk = c.ATK
			}
		}
		if bestBattleRank(st, opp, atk, false).outcome >= trade {
			return true
		}
	}
	return false
}

func isKeepInHandHandtrap(code uint32) bool {
	switch code {
	case 97268402, // Effect Veiler
		23434538, // Maxx "C"
		14558127, // Ash Blossom & Joyous Spring
		94145021, // Droll & Lock Bird
		42141493, // Mulcharmy Fuwalos
		84192580, // Mulcharmy Purulia
		87126721, // Mulcharmy Meowls
		59438930, // Ghost Ogre & Snow Rabbit
		73642296, // Ghost Belle & Haunted Mansion
		52038441, // Ghost Mourner & Moonlit Chill
		60643553, // Ghost Sister & Spooky Dogwood
		91800273, // Dimension Shifter
		24508238: // D.D. Crow
		return true
	}
	return false
}

func isLingeringDrawHandtrapCode(code uint32) bool {
	return botDrawCoverage(code) != 0
}

func promptHasPriorityHandtrap(pr Prompt) bool {
	for _, ch := range pr.Cards {
		if isLingeringDrawHandtrapCode(ch.Code) || ch.Code == 91800273 || ch.Code == 14558127 {
			return true
		}
	}
	return false
}

// pickSmartChainIndex selects a high-value optional chain response (Maxx "C", Mulcharmies,
// Ash Blossom, Imperm, Veiler, Droll, Shifter, Nibiru, etc.) for the built-in AI / AutoPilot fallback.
func pickSmartChainIndex(st *DuelState, pr Prompt) int {
	if st == nil || len(pr.Cards) == 0 {
		return -1
	}
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)
	isOppTurn := st.TurnPlayer == opp
	topIsOpp := false
	topNegated := false
	topMentionsSS := false
	if n := len(st.ChainStack); n > 0 {
		top := st.ChainStack[n-1]
		if top.Con == opp {
			topIsOpp = true
			topNegated = top.Negated || top.Solved || top.Solving
			if st.DB != nil {
				if c := st.DB.Cards[top.Code]; c != nil {
					low := strings.ToLower(c.DescEN)
					if low == "" {
						low = strings.ToLower(c.Desc)
					}
					topMentionsSS = strings.Contains(low, "special summon")
				}
			}
		}
	}

	alreadyChained := func(code uint32) bool {
		return botAlreadyChained(st, me, code)
	}

	// Ash and similar responses must chain directly to the effect they stop.
	interrupt := -1
	if topIsOpp && !topNegated {
		top := st.ChainStack[len(st.ChainStack)-1]
		i, rank := bestBotInterrupt(st, pr, top)
		if i >= 0 {
			if pr.Cards[i].Code == CardAshBlossom {
				if alt := botSaveAshForSearch(st, pr, top); alt >= 0 {
					return alt
				}
			}
			threat := botChainThreat(st, me, top)
			if rank == directChainNegate || threat == priorityEffect && rank >= broadNegate {
				return i
			}
			if threat != minorEffect {
				interrupt = i
			}
		}
	}

	if i := predictedBotInterrupt(st, pr, me, -1); i >= 0 {
		return i
	}

	// 1. Lingering draw handtraps (Maxx "C", Mulcharmy Fuwalos/Purulia/Meowls):
	// fire immediately in response to opponent's Special Summon effect, or proactively
	// during opponent's Standby Phase / Main Phase 1 (never End Phase or own empty chain).
	for i, ch := range pr.Cards {
		if !isLingeringDrawHandtrapCode(ch.Code) || alreadyChained(ch.Code) || ch.ClientMode != 0 ||
			(st.DeckCount[me] > 0 && st.DeckCount[me] <= 18) {
			continue
		}
		if topIsOpp && (topMentionsSS || (isOppTurn && st.Phase != PhaseEnd)) {
			return i
		}
		if isOppTurn && (st.Phase == PhaseStandby || st.Phase == PhaseMain1) {
			return i
		}
	}

	if interrupt >= 0 {
		return interrupt
	}

	// 3. Proactive turn-wide floodgates / board wipes on opponent's turn (Dimension Shifter, Nibiru).
	if isOppTurn && st.Phase != PhaseEnd {
		oppMonCount, oppMaxATK := botFieldMonsterSummary(st, opp)
		oppTotalATK := int32(0)
		for _, fc := range st.MZone[opp] {
			if fc != nil && fc.IsFaceUp() && fc.ATK > 0 {
				oppTotalATK += fc.ATK
			}
		}
		for i, ch := range pr.Cards {
			if ch.Code == 91800273 && (st.Phase == PhaseStandby || st.Phase == PhaseMain1) && !alreadyChained(ch.Code) {
				return i
			}
			// Nibiru: wait for meaningful board presence (>=2 monsters, >=3000 combined ATK, or Battle transition)
			// instead of firing prematurely into a single weak body.
			if ch.Code == 27204311 && !alreadyChained(ch.Code) {
				if st.Phase == PhaseBattleSt || st.Phase == PhaseBattle ||
					(st.Phase == PhaseMain1 && (oppMonCount >= 2 || oppTotalATK >= 3000 || oppMaxATK >= 2500)) {
					return i
				}
			}
		}
	}

	// 4. Own-turn beneficial trigger/extender effects (avoid wasting reactive handtraps on own turn).
	if !isOppTurn && !topIsOpp {
		for i, ch := range pr.Cards {
			if alreadyChained(ch.Code) || isKeepInHandHandtrap(ch.Code) || ch.Code == 10045474 || ch.Code == 27204311 {
				continue
			}
			if ch.Loc == LocGrave || ch.Loc == LocRemoved || ch.Loc == LocHand || ch.Loc == LocMZone {
				if botCardIsPositiveTrigger(st, ch) {
					return i
				}
			}
		}
	}

	return -1
}

type botSelectIntent int

const (
	selectIntentNeutral botSelectIntent = iota
	selectIntentPositive
	selectIntentNegative
	selectIntentCost
	selectIntentAttackTarget
)

func classifyBotSelectHint(pr Prompt) botSelectIntent {
	if pr.Kind == PromptSelectTribute {
		return selectIntentCost
	}
	switch pr.SelectHint {
	case 549:
		// Attack target: prefer weakest defeatable monster rather than highest-ATK boss.
		return selectIntentAttackTarget
	case 502, 503, 504, 505, 507, 520, 530, 551, 573, 574, 575, 579:
		// Destroy, Banish, Send to GY, Return to Hand/Deck, Change Control, Opponent Card, Target, Negate
		return selectIntentNegative
	case 500, 501, 511, 512, 513, 519, 531, 532, 533:
		// Tribute, Discard, Fusion/Synchro/Xyz/Link Material, Detach
		return selectIntentCost
	case 506, 508, 509, 510, 518, 527, 529, 534:
		// Add to Hand, Normal/Special Summon, Set/Place, Equip, Own Card, Keep on Field
		return selectIntentPositive
	default:
		return selectIntentNeutral
	}
}

func botCardValueScore(st *DuelState, ch CardChoice) int {
	score := 500
	code := ch.effectiveCode()
	if ch.Loc == LocMZone && st != nil && ch.Con >= 0 && ch.Con <= 1 && ch.Seq >= 0 && ch.Seq < len(st.MZone[ch.Con]) {
		if fc := st.MZone[ch.Con][ch.Seq]; fc != nil && fc.IsFaceUp() {
			if fc.ATK > 0 {
				score += int(fc.ATK)
			}
		}
	}
	if st != nil && st.DB != nil && code != 0 {
		if c := st.DB.Cards[code]; c != nil {
			if c.ATK > 0 && score == 500 {
				score += int(c.ATK)
			}
			if c.IsExtra() {
				score += 1200
			}
			if isKeepInHandHandtrap(code) || code == 10045474 || code == 27204311 {
				score += 900
			}
			low := strings.ToLower(c.DescEN)
			if low == "" {
				low = strings.ToLower(c.Desc)
			}
			if strings.Contains(low, "negate") {
				score += 700
			}
			if strings.Contains(low, "add 1 ") || strings.Contains(low, "special summon") {
				score += 350
			}
		}
	}
	if ch.Loc == LocMZone {
		score += 400
	} else if ch.Loc == LocSZone {
		score += 250
	} else if ch.Loc == LocGrave {
		score -= 200
	}
	return score
}

func scoreBotCardChoice(st *DuelState, pr Prompt, ch CardChoice) int {
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)
	isOpp := ch.Con == opp
	val := botCardValueScore(st, ch)

	switch classifyBotSelectHint(pr) {
	case selectIntentAttackTarget:
		if !isOpp {
			return -10000 - val
		}
		if fc := st.getCard(opp, ch.Loc, ch.Seq); fc != nil {
			if !fc.IsFaceUp() {
				// Neutral probe score between weak face-up targets and huge face-up bosses.
				return 15000
			}
			stat := int(fc.ATK)
			if fc.IsDefense() {
				stat = int(fc.DEF)
				return 18000 - stat
			}
			// Prefer weaker Attack-position targets to maximize damage and avoid suicide.
			return 20000 - stat
		}
		return 15000 - val
	case selectIntentNegative:
		if isOpp {
			// Deprioritize already-negated opponent cards so removal/negates hit live threats.
			if ch.Loc == LocMZone || ch.Loc == LocSZone {
				if fc := st.getCard(opp, ch.Loc, ch.Seq); fc != nil && fc.Disabled {
					val -= 1400
				}
			}
			// Strongly prioritize an opponent card currently activating on the ChainStack
			// (e.g. Effect Veiler / Infinite Impermanence targeting CL1 Magician's Rod or Dark Magician of Destruction).
			val += botActiveChainTargetBonus(st, opp, ch)
			return 20000 + val
		}
		// Banishing our own card (HINTMSG_REMOVE = 503, e.g. Maliss in Underground / Chessy Cat / Gold Sarc):
		// prefer cards with beneficial banish triggers (e.g. Maliss monsters), favoring Deck/GY/Hand over Field.
		if pr.SelectHint == 503 && botCardHasBanishTrigger(st, ch.effectiveCode()) {
			locBonus := 0
			switch ch.Loc {
			case LocDeck:
				locBonus = 1200
			case LocGrave:
				locBonus = 900
			case LocHand:
				locBonus = 600
			}
			return 16000 + val + locBonus
		}
		// Forced to affect own card: sacrifice lowest-value card.
		return 10000 - val
	case selectIntentCost:
		if isOpp {
			// Kaiju / Super Poly / Unchained tribute opponent's threat!
			return 20000 + val
		}
		// Paying own cost: prefer banish-floaters (when banishing), GY-floating cards, and duplicate hand copies over bosses & handtraps.
		costAdj := 0
		code := ch.effectiveCode()
		if pr.SelectHint == 503 && botCardHasBanishTrigger(st, code) {
			costAdj += 2500
			if ch.Loc == LocDeck || ch.Loc == LocGrave || ch.Loc == LocHand {
				costAdj += 600
			}
		}
		if st != nil && st.DB != nil && code != 0 {
			if c := st.DB.Cards[code]; c != nil {
				if botCardDescHas(c, "if this card is sent to the gy") || botCardDescHas(c, "you can banish this card from your gy") {
					costAdj += 900
				}
			}
		}
		if ch.Loc == LocHand && st != nil && code != 0 {
			dupes := 0
			for _, hc := range st.Hand[me] {
				if hc != nil && hc.Code == code {
					dupes++
				}
			}
			if dupes >= 2 {
				costAdj += 450
			}
		}
		return 10000 - val + costAdj
	case selectIntentPositive:
		if !isOpp {
			return 20000 + val
		}
		return 10000 + val
	default:
		// Neutral hint: if mixed controllers on field, assume targeting opponent's threat
		// (strongly preferring any live opponent ChainStack card); otherwise prefer higher value.
		if isOpp && (ch.Loc == LocMZone || ch.Loc == LocSZone) {
			return 15000 + val + botActiveChainTargetBonus(st, opp, ch)
		}
		return val
	}
}

func selectBotCardIndices(st *DuelState, pr Prompt, n int) []int {
	if n <= 0 || len(pr.Cards) == 0 {
		return nil
	}
	if n == 1 {
		if index, ok := botInterruptTarget(st, pr); ok {
			return []int{index}
		}
	}
	if n >= len(pr.Cards) {
		idxs := make([]int, len(pr.Cards))
		for i := range pr.Cards {
			idxs[i] = pr.Cards[i].Index
		}
		return idxs
	}
	type rankedChoice struct {
		idx   int
		order int
		score int
	}
	ranked := make([]rankedChoice, len(pr.Cards))
	for i, ch := range pr.Cards {
		ranked[i] = rankedChoice{
			idx:   ch.Index,
			order: i,
			score: scoreBotCardChoice(st, pr, ch),
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].score > ranked[j].score
	})
	out := make([]int, n)
	for i := 0; i < n; i++ {
		out[i] = ranked[i].idx
	}
	return out
}

func pickBestBotUnselectIndex(st *DuelState, pr Prompt) (int, bool) {
	bestScore := -1 << 30
	bestIdx := 0
	found := false
	for _, ch := range pr.Cards {
		if ch.Selected {
			continue
		}
		sc := scoreBotCardChoice(st, pr, ch)
		if !found || sc > bestScore {
			bestScore = sc
			bestIdx = ch.Index
			found = true
		}
	}
	return bestIdx, found
}

func botCardIsReactiveDisruption(st *DuelState, ch CardChoice) bool {
	code := ch.effectiveCode()
	if st == nil || code == 0 {
		return false
	}
	if ir := st.CardIR(code); ir != nil && ir.IsReactiveDisruption(ch.Loc) {
		return true
	}
	if st.DB == nil {
		return false
	}
	c := st.DB.Cards[code]
	if c == nil {
		return false
	}
	low := strings.ToLower(c.DescEN)
	if low == "" {
		low = strings.ToLower(c.Desc)
	}
	if strings.Contains(low, "negate") {
		return true
	}
	if (ch.Loc == LocMZone || ch.Loc == LocSZone) &&
		(c.IsTrap() || (c.IsSpell() && c.Type&data.TypeQuickPlay != 0) || strings.Contains(low, "quick effect")) {
		return strings.Contains(low, "destroy") ||
			strings.Contains(low, "banish") ||
			strings.Contains(low, "return") ||
			strings.Contains(low, "send it to the gy")
	}
	return false
}

func botCardIsPositiveTrigger(st *DuelState, ch CardChoice) bool {
	code := ch.effectiveCode()
	if st == nil || code == 0 {
		return false
	}
	if ir := st.CardIR(code); ir != nil && ir.IsPositiveTrigger() {
		return true
	}
	if st.DB == nil {
		return false
	}
	c := st.DB.Cards[code]
	if c == nil {
		return false
	}
	low := strings.ToLower(c.DescEN)
	if low == "" {
		low = strings.ToLower(c.Desc)
	}
	if strings.Contains(low, "negate") {
		return false
	}
	return strings.Contains(low, "add 1 ") ||
		strings.Contains(low, "draw ") ||
		strings.Contains(low, "special summon") ||
		strings.Contains(low, "set 1 ") ||
		strings.Contains(low, "send 1 ")
}

// LogCrash appends a recovered panic and stack trace to <root>/client-crash.log.
func LogCrash(root, context string, panicVal any) {
	appendCrashLog(root, fmt.Sprintf("%s panic=%v\n%s", context, panicVal, debug.Stack()))
}

// TraceOnline appends a flushed diagnostic line to <root>/online-trace.log when EDOPROMOD_ONLINE_TRACE=1.
func TraceOnline(root, format string, args ...any) {
	if os.Getenv("EDOPROMOD_ONLINE_TRACE") != "1" {
		return
	}
	if root == "" {
		root = data.ResolveRuntimeRoot()
	}
	if root == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(root, "online-trace.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	_ = f.Close()
}

func appendCrashLog(root, msg string) {
	if root == "" {
		root = data.ResolveRuntimeRoot()
	}
	if root == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(root, "client-crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format(time.RFC3339), msg)
}

// Both pending and newly received prompts run under the session lock. Keep
// the tactical review inside the same panic guard as the initial decision.
func (s *Session) onlineBotResponseLocked() (resp []byte, panicked bool) {
	st := s.State
	if st == nil {
		return nil, true
	}
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			appendCrashLog(s.Root, fmt.Sprintf("AutoPilot computeBotResponse panic (prompt=%v): %v\n%s", st.ActivePrompt.Kind, r, debug.Stack()))
		}
	}()
	resp = computeBotResponse(st, s.onlineBotStep)
	if s.onlineRetries > 0 || st.IsRushDuel() || (st.ActivePrompt.Kind == PromptIdleCmd && s.onlineBotStep > botIdleStepLimit) {
		return resp, false
	}
	// Master and Tournament also double-check targets, chains and main-phase commands.
	return s.botTactics.decide(st, resp, s.botTactics.level >= 2400), false
}

func pickLowestBits(avail uint64, count int) uint64 {
	if count <= 0 {
		count = 1
	}
	var out uint64
	picked := 0
	for bit := uint(0); bit < 64 && picked < count; bit++ {
		if avail&(1<<bit) != 0 {
			out |= 1 << bit
			picked++
		}
	}
	return out
}

// solveBotSelectSumSmart picks the lowest-cost valid subset of optional cards for MSG_SELECT_SUM
// (e.g. preferring weak fodder/GY-floaters over Extra Deck bosses when Synchro/Ritual summoning).
func solveBotSelectSumSmart(st *DuelState, pr Prompt) []int {
	var optCards []CardChoice
	for _, ch := range pr.Cards {
		if !ch.Selected {
			optCards = append(optCards, ch)
		}
	}
	maxOpt := len(optCards)
	if maxOpt > 16 {
		maxOpt = 16
	}
	sel := make(map[int]bool, len(optCards))
	if IsValidSumSelection(pr, sel) {
		return nil
	}
	costPr := pr
	costPr.Kind = PromptSelectTribute
	cardCost := make([]int, maxOpt)
	for i := 0; i < maxOpt; i++ {
		// Higher scoreBotCardChoice under selectIntentCost = better sacrifice.
		cardCost[i] = scoreBotCardChoice(st, costPr, optCards[i])
	}

	var best []int
	bestScore := -1 << 30
	bestLen := 1 << 30
	found := false
	nodes := 0
	const maxNodes = 4096

	var chosenOpt []int
	var dfs func(pos int, curScore int)
	dfs = func(pos int, curScore int) {
		nodes++
		if nodes > maxNodes {
			return
		}
		if pr.SumMode == 0 && pr.Max > 0 && len(chosenOpt) > pr.Max {
			return
		}
		if (pr.SumMode == 1 || len(chosenOpt) >= pr.Min) && len(chosenOpt) > 0 && IsValidSumSelection(pr, sel) {
			// Prefer fewer materials first, then higher sacrifice score (cheaper fodder).
			if !found || len(chosenOpt) < bestLen || (len(chosenOpt) == bestLen && curScore > bestScore) {
				found = true
				bestLen = len(chosenOpt)
				bestScore = curScore
				best = append(best[:0], chosenOpt...)
			}
			return
		}
		if pos >= maxOpt {
			return
		}
		idx := optCards[pos].Index
		sel[idx] = true
		chosenOpt = append(chosenOpt, idx)
		dfs(pos+1, curScore+cardCost[pos])
		chosenOpt = chosenOpt[:len(chosenOpt)-1]
		delete(sel, idx)
		dfs(pos+1, curScore)
	}
	dfs(0, 0)
	if found {
		return best
	}
	return solveBotSelectSum(pr)
}

func botCardDescHas(c *data.Card, substr string) bool {
	if c == nil {
		return false
	}
	low := strings.ToLower(c.DescEN)
	if low == "" {
		low = strings.ToLower(c.Desc)
	}
	return strings.Contains(low, substr)
}

func botCardIsBackrowWipe(code uint32) bool {
	switch code {
	case 18144506, // Harpie's Feather Duster
		5318639,  // Mystical Space Typhoon
		8267140,  // Cosmic Cyclone
		43898403, // Twin Twisters
		19613556: // Heavy Storm
		return true
	}
	return false
}

func botCardIsMonsterWipe(code uint32) bool {
	switch code {
	case 12580477, // Raigeki
		53129443: // Dark Hole
		return true
	}
	return false
}

// pickSmartBotPlaces selects tactical monster / S&T zones avoiding known Infinite Impermanence
// columns and preserving Pendulum scale columns (SZone seq 0 and 4) when center columns are free.
func pickSmartBotPlaces(st *DuelState, placeMask uint32, need int) []PlaceChoice {
	type cand struct {
		choice PlaceChoice
		score  int
	}
	var cands []cand
	mask := placeMask
	for mask != 0 {
		bit := bits.TrailingZeros32(mask)
		mask &^= 1 << uint(bit)
		con := 0
		rel := bit
		if rel >= 16 {
			con = 1
			rel -= 16
		}
		loc := LocMZone
		seq := rel
		if rel >= 8 {
			loc = LocSZone
			seq = rel - 8
		}
		sc := 100
		if st != nil && st.ActivePrompt.IsDisfield {
			// A zone lock should target the other player when possible.
			// Keep mask order within each side, independent of placement bonuses.
			if con != st.mapPlayer(uint8(st.ActivePrompt.Player)) {
				sc++
			}
		} else if loc == LocSZone && seq >= 0 && seq < 5 {
			// Keep Pendulum scale zones (0 and 4) open when middle S/T zones (1, 2, 3) are free.
			switch seq {
			case 2:
				sc += 40
			case 1, 3:
				sc += 30
			default:
				sc += 5
			}
			// Avoid placing Spells/Traps in an Infinite Impermanence negated column.
			if st != nil {
				col := seq
				if con == 1 {
					col = 4 - seq
				}
				if col >= 0 && col < 5 && st.ImpermColumns[col] {
					sc -= 80
				}
			}
		} else if loc == LocMZone {
			switch seq {
			case 2:
				sc += 35
			case 1, 3:
				sc += 25
			case 5, 6: // EMZ
				sc += 20
			default:
				sc += 10
			}
		}
		cands = append(cands, cand{
			choice: PlaceChoice{Con: con, Loc: loc, Seq: seq},
			score:  sc,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		return cands[i].score > cands[j].score
	})
	out := make([]PlaceChoice, 0, need)
	for i := 0; i < len(cands) && len(out) < need; i++ {
		out = append(out, cands[i].choice)
	}
	return out
}

// solveBotSelectSum returns the optional card indices (0..optCnt-1) satisfying MSG_SELECT_SUM.
func solveBotSelectSum(pr Prompt) []int {
	var optCards []CardChoice
	for _, ch := range pr.Cards {
		if !ch.Selected {
			optCards = append(optCards, ch)
		}
	}
	// Try subsets of optional cards (bounded for speed).
	maxOpt := len(optCards)
	if maxOpt > 16 {
		maxOpt = 16
	}
	sel := make(map[int]bool, len(optCards))
	if IsValidSumSelection(pr, sel) {
		return nil
	}
	var chosenOpt []int
	var dfs func(pos int) bool
	dfs = func(pos int) bool {
		if pr.SumMode == 0 && pr.Max > 0 && len(chosenOpt) > pr.Max {
			return false
		}
		if (pr.SumMode == 1 || len(chosenOpt) >= pr.Min) && len(chosenOpt) > 0 && IsValidSumSelection(pr, sel) {
			return true
		}
		if pos >= maxOpt {
			return false
		}
		idx := optCards[pos].Index
		sel[idx] = true
		chosenOpt = append(chosenOpt, idx)
		if dfs(pos + 1) {
			return true
		}
		chosenOpt = chosenOpt[:len(chosenOpt)-1]
		delete(sel, idx)
		return dfs(pos + 1)
	}
	if dfs(0) {
		return append([]int(nil), chosenOpt...)
	}
	return nil
}
