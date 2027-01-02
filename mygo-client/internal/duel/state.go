package duel

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
)

// Core location / position / phase / MSG constants matching ocgapi_constants.h.
const (
	LocDeck    uint32 = 0x01
	LocHand    uint32 = 0x02
	LocMZone   uint32 = 0x04
	LocSZone   uint32 = 0x08
	LocGrave   uint32 = 0x10
	LocRemoved uint32 = 0x20
	LocExtra   uint32 = 0x40
	LocOverlay uint32 = 0x80

	PosFaceUpAttack    uint32 = 0x1
	PosFaceDownAttack  uint32 = 0x2
	PosFaceUpDefense   uint32 = 0x4
	PosFaceDownDefense uint32 = 0x8
	PosFaceUp          uint32 = PosFaceUpAttack | PosFaceUpDefense
	PosFaceDown        uint32 = PosFaceDownAttack | PosFaceDownDefense
	PosDefense         uint32 = PosFaceUpDefense | PosFaceDownDefense

	PhaseDraw      uint16 = 0x01
	PhaseStandby   uint16 = 0x02
	PhaseMain1     uint16 = 0x04
	PhaseBattleSt  uint16 = 0x08
	PhaseBattle    uint16 = 0x10
	PhaseDamage    uint16 = 0x20
	PhaseDamageCal uint16 = 0x40
	PhaseBattleEnd uint16 = 0x80
	PhaseMain2     uint16 = 0x100
	PhaseEnd       uint16 = 0x200

	// ocgcore move/summon reason bitmasks (ocgapi_constants.h).
	ReasonDestroy  uint32 = 0x1
	ReasonRelease  uint32 = 0x2
	ReasonMaterial uint32 = 0x8
	ReasonSummon   uint32 = 0x10
	ReasonBattle   uint32 = 0x20
	ReasonEffect   uint32 = 0x40
	ReasonCost     uint32 = 0x80
	ReasonSpSummon uint32 = 0x800
	ReasonFusion   uint32 = 0x40000
	ReasonSynchro  uint32 = 0x80000
	ReasonRitual   uint32 = 0x100000
	ReasonXyz      uint32 = 0x200000
	ReasonLink     uint32 = 0x10000000

	MsgRetry             uint8 = 1
	MsgHint              uint8 = 2
	MsgWaiting           uint8 = 3
	MsgStart             uint8 = 4
	MsgWin               uint8 = 5
	MsgUpdateData        uint8 = 6
	MsgUpdateCard        uint8 = 7
	MsgSelectBattleCmd   uint8 = 10
	MsgSelectIdleCmd     uint8 = 11
	MsgSelectEffectYN    uint8 = 12
	MsgSelectYesNo       uint8 = 13
	MsgSelectOption      uint8 = 14
	MsgSelectCard        uint8 = 15
	MsgSelectChain       uint8 = 16
	MsgSelectPlace       uint8 = 18
	MsgSelectPosition    uint8 = 19
	MsgSelectTribute     uint8 = 20
	MsgSortChain         uint8 = 21
	MsgSelectCounter     uint8 = 22
	MsgSelectSum         uint8 = 23
	MsgSelectDisfield    uint8 = 24
	MsgSortCard          uint8 = 25
	MsgSelectUnselect    uint8 = 26
	MsgConfirmDeckTop    uint8 = 30
	MsgConfirmCards      uint8 = 31
	MsgShuffleDeck       uint8 = 32
	MsgShuffleHand       uint8 = 33
	MsgSwapGraveDeck     uint8 = 35
	MsgShuffleSetCard    uint8 = 36
	MsgShuffleExtra      uint8 = 39
	MsgNewTurn           uint8 = 40
	MsgNewPhase          uint8 = 41
	MsgConfirmExtraTop   uint8 = 42
	MsgMove              uint8 = 50
	MsgPosChange         uint8 = 53
	MsgSet               uint8 = 54
	MsgSwap              uint8 = 55
	MsgFieldDisabled     uint8 = 56
	MsgSummoning         uint8 = 60
	MsgSummoned          uint8 = 61
	MsgSpSummoning       uint8 = 62
	MsgSpSummoned        uint8 = 63
	MsgFlipSummoning     uint8 = 64
	MsgChaining          uint8 = 70
	MsgChained           uint8 = 71
	MsgChainSolving      uint8 = 72
	MsgChainSolved       uint8 = 73
	MsgChainEnd          uint8 = 74
	MsgChainNegated      uint8 = 75
	MsgChainDisabled     uint8 = 76
	MsgCardSelected      uint8 = 80
	MsgRandomSelected    uint8 = 81
	MsgBecomeTarget      uint8 = 83
	MsgDraw              uint8 = 90
	MsgDamage            uint8 = 91
	MsgRecover           uint8 = 92
	MsgEquip             uint8 = 93
	MsgLPUpdate          uint8 = 94
	MsgUnequip           uint8 = 95
	MsgCardTarget        uint8 = 96
	MsgCancelTarget      uint8 = 97
	MsgPayLPCost         uint8 = 100
	MsgAddCounter        uint8 = 101
	MsgRemoveCounter     uint8 = 102
	MsgAttack            uint8 = 110
	MsgBattle            uint8 = 111
	MsgAttackDisabled    uint8 = 112
	MsgMissedEffect      uint8 = 120
	MsgTossCoin          uint8 = 130
	MsgTossDice          uint8 = 131
	MsgRockPaperScissors uint8 = 132
	MsgHandRes           uint8 = 133
	MsgAnnounceRace      uint8 = 140
	MsgAnnounceAttrib    uint8 = 141
	MsgAnnounceCard      uint8 = 142
	MsgAnnounceNumber    uint8 = 143
	MsgTagSwap           uint8 = 161
	MsgReloadField       uint8 = 162
	MsgAIName            uint8 = 163
	MsgShowHint          uint8 = 164
	MsgRemoveCards       uint8 = 190
)

// ocgcore card status bitmask constants (matching ocgapi_constants.h / card.h).
const (
	StatusDisabled     uint32 = 0x0001
	StatusReviveLimit  uint32 = 0x0004
	StatusProcComplete uint32 = 0x0008
	StatusSummonTurn   uint32 = 0x0100
	StatusPublic       uint32 = 0x0400
)

// FieldCard represents a single card instance on the duel field or in a zone.
type FieldCard struct {
	Code                uint32
	Con                 int
	Loc                 uint32
	Seq                 int
	Pos                 uint32
	ATK                 int32
	DEF                 int32
	Level               uint32
	Counters            int
	Overlays            []uint32
	Status              uint32
	Disabled            bool
	Public              bool
	NotProperlySummoned bool
	FlippedFromSet      bool
}

// ApplyStatusFlags derives user-facing Disabled, Public, and NotProperlySummoned flags from Status & CardDB.
func (fc *FieldCard) ApplyStatusFlags(db *data.CardDB) {
	if fc == nil {
		return
	}
	if fc.Status&StatusDisabled != 0 {
		fc.Disabled = true
	}
	if fc.Status&StatusPublic != 0 {
		fc.Public = true
	}
	fc.NotProperlySummoned = false
	if fc.Loc&(LocGrave|LocRemoved) != 0 && fc.Status&StatusProcComplete == 0 {
		if fc.Status&StatusReviveLimit != 0 {
			fc.NotProperlySummoned = true
		} else if db != nil && fc.Code != 0 {
			if c := db.Cards[fc.Code]; c != nil && (c.IsExtra() || (c.Type&data.TypeRitual != 0 && c.IsMonster())) {
				if fc.Status != 0 {
					fc.NotProperlySummoned = true
				}
			}
		}
	}
}

// ZoneRef identifies a specific card zone on the duel field (in local perspective).
type ZoneRef struct {
	Con int
	Loc uint32
	Seq int
}

// ChainLink tracks an active effect on the chain stack.
type ChainLink struct {
	LinkNo   int
	Code     uint32
	Con      int
	Loc      uint32
	Seq      int
	Name     string
	Desc     uint64
	DescText string
	FromSet  bool
	Solving  bool
	Solved   bool
	Negated  bool
	Targets  []ZoneRef
}

// ChatMessage stores a line in the duel chat log.
type ChatMessage struct {
	Sender  string
	Text    string
	Failed  bool
	localAt time.Time
}

func (c *FieldCard) IsFaceUp() bool  { return c != nil && c.Pos&PosFaceUp != 0 }
func (c *FieldCard) IsDefense() bool { return c != nil && c.Pos&PosDefense != 0 }

type PromptKind int

const (
	PromptNone PromptKind = iota
	PromptIdleCmd
	PromptBattleCmd
	PromptSelectCard
	PromptSelectChain
	PromptSelectPlace
	PromptSelectPosition
	PromptSelectYesNo
	PromptSelectEffectYN
	PromptSelectOption
	PromptSelectTribute
	PromptSelectUnselect
	PromptSelectSum
	PromptSelectCounter
	PromptAnnounceRace
	PromptAnnounceAttrib
	PromptAnnounceNumber
	PromptAnnounceCard
	PromptSortCard
	PromptSortChain
	PromptRPS
	PromptSelectTP
	PromptGameOver
)

// VisualEventKind identifies a GPU duel animation event (Shadowverse: Worlds Beyond style).
type VisualEventKind int

const (
	VisualSummon VisualEventKind = iota + 1
	VisualSpSummon
	VisualFlipSummon
	VisualAttack
	VisualChain
	VisualTarget
	VisualDraw
	VisualMove
	VisualDestroy
	VisualDamage
	VisualRecover
	VisualTurn
	VisualPhase
	VisualWin
	VisualBattle
	VisualAttackDisabled
	VisualPosChange
)

// VisualEvent carries structured animation metadata from DuelState to the GPU VFX layer.
type VisualEvent struct {
	Kind     VisualEventKind
	Code     uint32
	CardName string
	CardType uint32
	ATK      int32
	FromCon  int
	FromLoc  uint32
	FromSeq  int
	FromPos  uint32
	ToCon    int
	ToLoc    uint32
	ToSeq    int
	ToPos    uint32
	Amount   int
	LinkNo   int
	Turn     int
	Title    string
	SubTitle string
}

// LiveAction represents the most recent visible duel event for the non-blocking action spotlight.
type LiveAction struct {
	Seq      int
	Turn     int
	Phase    string
	Kind     LogKind
	Player   int
	CardCode uint32
	Text     string
	At       time.Time
}

type ActionOption struct {
	Direct   bool // Attack can bypass monsters, as reported by the core.
	Category int  // 0=Summon, 1=SpSummon, 2=Repos, 3=MSet, 4=SSet, 5=Activate, 6=ToBP, 7=ToEP, 8=Attack
	Index    int
	Code     uint32
	Con      int
	Loc      uint32
	Seq      int
	Desc     uint64
	Label    string
}

type CardChoice struct {
	Index      int
	Code       uint32
	Con        int
	Loc        uint32
	Seq        int
	Pos        uint32
	Desc       uint64
	DescText   string
	ClientMode uint8  // EFFECT_CLIENT_MODE_NORMAL(0), RESOLVE(1), RESET(2)
	Value      uint32 // sum level or counter count
	Value2     uint32 // secondary sum value (e.g. Link rating / dual level)
	Selected   bool   // for SelectUnselect / SelectSum must-select
	actorCode  uint32 // unmasked code for the acting player's own hidden zones (never shown to local UI)
}

func (c CardChoice) effectiveCode() uint32 {
	if c.Code != 0 {
		return c.Code
	}
	return c.actorCode
}

type Prompt struct {
	OpeningRPS      bool   // Lobby hand result, distinct from an in-duel core response.
	SelectHint      uint64 // HINT_SELECTMSG before localization
	Kind            PromptKind
	Player          int // raw engine player (0 or 1)
	Title           string
	Cancelable      bool
	Finishable      bool
	Forced          bool
	SpeCount        uint8 // SelectChain timing hint count (0 = no special timing, 0x7f = trigger selection)
	Min             int
	Max             int
	MustCount       int    // SelectSum must-select card count
	TargetSum       uint32 // SelectSum target value or Counter target count
	SumMode         uint8  // SelectSum mode: 0 = exact, 1 = at least
	AvailMask       uint64 // AnnounceRace / AnnounceAttrib bitmask
	AnnounceOpcodes []uint64
	Actions         []ActionOption
	CanBP           bool
	CanM2           bool
	CanEP           bool
	CanShuffle      bool
	Cards           []CardChoice
	PlaceMask       uint32 // bit=1 means selectable!
	IsDisfield      bool   // true for MSG_SELECT_DISFIELD (zone lock/target, never auto-placed)
	PosMask         uint8
	Options         []uint64
	OptionLabels    []string
	EffectCode      uint32
	EffectLoc       uint32 // origin of a SelectEffectYN offer
}

// Replay card visibility modes (YgoMaster-style Fog-of-War POV switcher).
const (
	ReplayVisAll = 0 // Reveal both players' hands and face-down cards
	ReplayVisP1  = 1 // Player 1 (bottom) POV: hide Player 2's hand and face-down cards
	ReplayVisP2  = 2 // Player 2 (top) POV: hide Player 1's hand and face-down cards
)

// DuelState holds the complete, renderable state of an active Yu-Gi-Oh! duel.
type DuelState struct {
	DB                    *data.CardDB
	IRCache               *CardIRCache  // lazy Lua Card-IR static analysis cache (nil in pure synthetic tests)
	Belief                *BeliefEngine // fair hidden-info Bayesian handtrap & archetype threat tracker
	TurnSummons           [2]int        // cumulative summons per player in current turn (for Nibiru belief & tactics)
	botReads              botMoveHistory
	Title                 string
	PlayerNames           [2]string
	LocalPlayer           int // which raw team (0 or 1) is the bottom player ("You")
	IsOnline              bool
	IsReplay              bool // Keep the full history for seekable replay statistics.
	RevealAll             bool // true only in Replay/Spectator modes; false in live duels to enforce hidden information
	ReplaySwapPerspective bool // true when user clicked Swap View in replay playback (flips bottom/top player)
	ReplayVisibility      int  // ReplayVisAll, ReplayVisP1, or ReplayVisP2 (effective when IsReplay is true)
	PeekOpponentHand      bool // Practice/Solo Millennium Eye: visually show opponent's hand & face-down cards without revealing to ocgcore
	TakeOverOpponent      bool // Practice mode: manually control opponent prompts (reveals opponent private hand/field/extra)
	DualControl           bool // Practice mode: 左右互搏 (manual control of both P1 and P2)
	PassOnlyWall          bool // Practice mode: 木桩 (opponent only passes/declines optional chains)
	CPUvsCPU              bool // Solo mode: watch CPU vs CPU (EDOPBot vs EDOPBot / built-in AI)
	AutoPilot             bool // Live CPU Take Over mode (online/solo): AI automatically plays local player's prompts
	CompatMode            bool
	DuelFlags             uint64
	IsSrvPro              bool
	SrvProVersion         uint16
	NetRTTMs              int    // latest smoothed online round-trip latency in ms (0 = unknown)
	NetJitterMs           int    // latest RFC 3550 smoothed network jitter in ms
	NetQuality            string // "good", "fair", "poor", "stalled", or ""
	NetTransport          string // "TCP", "WS", or "WSS"
	NetStalled            bool   // true when the online link stopped responding past stall threshold
	NetStallSec           int    // seconds since last server packet while stalled
	Disconnected          bool   // true when the online connection dropped or failed
	DisconnectReason      string // classified reason ("timeout", "heartbeat", "server_closed", "auth", "network", etc.)
	CanAutoReconnect      bool   // true when the disconnect is transient and safe for bounded auto-reconnect
	Reconnecting          bool   // true while auto-reconnect backoff is in progress
	ReconnectAttempt      int    // 1-based current reconnect attempt
	ReconnectMax          int    // max auto-reconnect attempts
	BotThinking           bool   // true while local CPU/EDOPBot is actively computing a move
	BotThinkLabel         string // human-readable CPU status label (e.g. "EDOPBot is thinking...")
	BotLastMs             int    // most recent CPU sidecar response latency in ms

	LP            [2]int
	StartLP       int
	Turn          int
	TurnPlayer    int // mapped to local (0=You, 1=Opponent)
	Phase         uint16
	DamageSubStep DamageSubStep // granular Damage Step window for Battle Phase HUD
	Winner        int           // -1=ongoing, 0=You, 1=Opponent, 2=Draw
	WinReason     int
	StartTime     time.Time
	EndTime       time.Time

	MZone              [2][7]*FieldCard // 0..4 MMZ, 5..6 EMZ
	SZone              [2][8]*FieldCard // 0..4 STZ, 5 Field, 6..7 Pendulum
	Hand               [2][]*FieldCard
	Grave              [2][]*FieldCard
	Removed            [2][]*FieldCard
	Extra              [2][]*FieldCard
	DeckCount          [2]int
	ExtraCount         [2]int
	ReplayMissingSetup bool // old recordings can omit the starting deck sizes

	ActivePrompt      Prompt
	LastPrompt        Prompt
	PromptSeq         uint64
	SelectedIdxs      map[int]bool
	ChainStack        []ChainLink
	HintBanner        string
	HintSelectMsg     string
	selectHintID      uint64
	NeedsSync         bool
	Log               []string
	LogEntries        []LogEntry
	CurrentAction     LiveAction
	LastVisual        VisualEventKind
	LPHistory         []LPSnapshot
	Chat              []ChatMessage
	LastBanner        string
	DisabledZones     uint32            // bitmask matching MsgFieldDisabled (local player mapped)
	TargetedZones     map[string]bool   // active chain target highlights ("con:loc:seq")
	ConfirmedZones    map[string]bool   // opponent zones explicitly revealed to local player via MSG_CONFIRM_CARDS
	KnownZoneCards    map[string]uint32 // legally public card identities remembered on Set/Hand zones until shuffled
	RevealedTitle     string            // non-blocking card confirm/reveal banner
	RevealedCards     []uint32          // card codes shown by MSG_CONFIRM_*
	OpponentSeen      map[uint32]int    // historical peak/seen opponent card codes for Deck Tracker
	UsedThisTurn      map[uint32]int    // card activations fired this turn (HOPT aid; reset each turn)
	ActiveTurnLocks   []TurnLock        // lingering turn restrictions & invisible turn effects reset each turn
	ImpermColumns     [5]bool           // local visual columns 0..4 negated by Infinite Impermanence this turn
	LastNegateBanner  string            // transient source-of-negation ping shown on duel field
	LastNegateAt      time.Time         // timestamp for LastNegateBanner fadeout
	LastDiceResults   []int             // transient dice roll results shown on duel field
	PairedDiceResults []int             // first player's roll when the core sends two consecutive rolls
	previousWasDice   bool
	LastDicePlayer    int       // 0=local, 1=opponent
	LastDiceAt        time.Time // timestamp for LastDiceResults display
	LastCoinResults   []bool    // transient coin toss results (true=Heads, false=Tails)
	LastCoinPlayer    int       // 0=local, 1=opponent
	LastCoinAt        time.Time // timestamp for LastCoinResults display
	// Separate clocks preserve simultaneous shuffles across coalesced updates.
	DeckShuffledAt     [2]time.Time
	ExtraShuffledAt    [2]time.Time
	HandShuffledAt     [2]time.Time
	MutedPromptCodes   map[uint32]bool // card codes auto-passed for optional chains this turn
	SelfChainBlacklist map[uint32]bool // card codes auto-passed when chaining to own chain links
	TurnTimer          [2]int          // seconds remaining per player from STOC_TIME_LIMIT
	CoinKnown          bool            // true when an RPS/coin flip occurred for this duel
	WonCoin            bool            // true when the local player won RPS/coin flip

	pendingMaterials    []LogMaterial
	pendingSummonMethod string
	activeAttackValid   bool
	activeAttackAtt     ZoneRef
	activeAttackDef     ZoneRef // Loc == 0 for a direct attack

	// OnAudio is an optional callback triggered for duel SFX and BGM mood cues.
	OnAudio func(sfx, bgmHint string)
	// OnVisual is an optional callback triggered for GPU duel animations.
	OnVisual func(ev VisualEvent)
}

// summonSFXForCard maps Special Summon card types and bosses to granular Master Duel-style
// SFX keys (audio.Engine automatically falls back to specialsummon/summon when absent).
func summonSFXForCard(base string, msgType uint8, cardType uint32, atk int32) string {
	if msgType != MsgSpSummoning {
		return base
	}
	switch {
	case cardType&data.TypeFusion != 0:
		return "summon_fusion"
	case cardType&data.TypeSynchro != 0:
		return "summon_synchro"
	case cardType&data.TypeXyz != 0:
		return "summon_xyz"
	case cardType&data.TypeLink != 0:
		return "summon_link"
	case cardType&data.TypeRitual != 0:
		return "summon_ritual"
	case cardType&data.TypePendulum != 0:
		return "summon_pendulum"
	case atk >= 2500:
		return "summon_boss"
	default:
		return base
	}
}

func (s *DuelState) emitAudio(sfx, bgmHint string) {
	if s.OnAudio != nil {
		s.OnAudio(sfx, bgmHint)
	}
}

func (s *DuelState) emitVisual(ev VisualEvent) {
	s.LastVisual = ev.Kind
	if s.OnVisual != nil {
		s.OnVisual(ev)
	}
}

// IsCardVisibleToLocal reports whether the local player (0) is legally allowed to know
// the identity of a card at (con, loc, seq, pos) under Yu-Gi-Oh! hidden-information rules
// (or local practice-mode Millennium Eye / takeover / replay POV overrides).
func (s *DuelState) IsCardVisibleToLocal(con int, loc uint32, seq int, pos uint32) bool {
	if s == nil {
		return true
	}
	baseLoc := loc &^ LocOverlay
	if s.IsReplay {
		switch s.ReplayVisibility {
		case ReplayVisP1:
			if con == 0 {
				return true
			}
		case ReplayVisP2:
			if con == 1 {
				return true
			}
		default:
			if s.RevealAll {
				return true
			}
		}
	} else {
		if s.RevealAll || con == 0 {
			return true
		}
		if !s.IsOnline && con == 1 {
			if (s.TakeOverOpponent || s.PeekOpponentHand) && baseLoc != LocDeck {
				return true
			}
		}
	}
	switch baseLoc {
	case LocGrave:
		return true
	case LocDeck:
		return false
	case LocMZone, LocSZone, LocRemoved, LocExtra, LocHand:
		if pos&PosFaceUp != 0 {
			return true
		}
		if s.ConfirmedZones != nil && s.ConfirmedZones[fmt.Sprintf("%d:%d:%d", con, baseLoc, seq)] {
			return true
		}
		return false
	default:
		// Location 0 (virtual/limbo card code selection) is public by definition.
		return baseLoc == 0
	}
}

// OpponentObservedCards returns a merged map of card code -> count observed from the opponent
// across OpponentSeen and all currently visible opponent zones (Field, GY, Banished, Extra, Hand).
func (s *DuelState) OpponentObservedCards() map[uint32]int {
	if s == nil {
		return nil
	}
	out := make(map[uint32]int, len(s.OpponentSeen)+16)
	for code, cnt := range s.OpponentSeen {
		if code != 0 && cnt > 0 {
			out[code] = cnt
		}
	}
	live := make(map[uint32]int, 16)
	addCard := func(fc *FieldCard, loc uint32, seq int) {
		if fc == nil || fc.Code == 0 {
			return
		}
		if !s.IsCardVisibleToLocal(1, loc, seq, fc.Pos) {
			return
		}
		live[fc.Code]++
		for _, ov := range fc.Overlays {
			if ov != 0 {
				live[ov]++
			}
		}
	}
	for seq, fc := range s.MZone[1] {
		addCard(fc, LocMZone, seq)
	}
	for seq, fc := range s.SZone[1] {
		addCard(fc, LocSZone, seq)
	}
	for seq, fc := range s.Grave[1] {
		addCard(fc, LocGrave, seq)
	}
	for seq, fc := range s.Removed[1] {
		addCard(fc, LocRemoved, seq)
	}
	for seq, fc := range s.Extra[1] {
		addCard(fc, LocExtra, seq)
	}
	for seq, fc := range s.Hand[1] {
		addCard(fc, LocHand, seq)
	}
	for code, cnt := range live {
		if cnt > out[code] {
			out[code] = cnt
		}
	}
	return out
}

// ControllingOpponent reports whether the active prompt currently belongs to the opponent under manual takeover.
func (s *DuelState) ControllingOpponent() bool {
	return s != nil && !s.IsOnline && s.TakeOverOpponent && s.ActivePrompt.Kind != PromptNone && s.ActivePrompt.Player != s.LocalPlayer
}

// MaskHiddenOpponentCard clears private card identity & stats when an opponent card is hidden.
// Attached Xyz Materials on a face-down monster in LocMZone remain attached per OCG/TCG rules.
func (s *DuelState) MaskHiddenOpponentCard(fc *FieldCard) {
	if s == nil || fc == nil || s.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
		return
	}
	fc.Code = 0
	fc.ATK = 0
	fc.DEF = 0
	fc.Level = 0
	fc.Counters = 0
	if (fc.Loc &^ LocOverlay) != LocMZone {
		fc.Overlays = nil
	}
	fc.Status = 0
	fc.Disabled = false
	fc.Public = false
	fc.NotProperlySummoned = false
}

// recordOpponentSeen remembers an opponent card code observed via reveal, chain, or zone movement.
func (s *DuelState) recordOpponentSeen(code uint32, minCount int) {
	if code == 0 {
		return
	}
	if minCount < 1 {
		minCount = 1
	}
	if s.OpponentSeen == nil {
		s.OpponentSeen = make(map[uint32]int)
	}
	if minCount > s.OpponentSeen[code] {
		s.OpponentSeen[code] = minCount
	}
}

// IsCardTargeted reports whether the card at (con, loc, seq) is currently targeted in the active chain.
func (s *DuelState) IsCardTargeted(con int, loc uint32, seq int) bool {
	if len(s.TargetedZones) == 0 {
		return false
	}
	return s.TargetedZones[fmt.Sprintf("%d:%d:%d", con, loc, seq)]
}

// ZoneShortLabel returns a concise human-readable zone tag for logs and prompt badges.
func ZoneShortLabel(loc uint32) string {
	if loc&LocOverlay != 0 {
		return "Xyz Mat"
	}
	switch loc {
	case LocMZone:
		return "Monster"
	case LocSZone:
		return "S/T"
	case LocHand:
		return "Hand"
	case LocGrave:
		return "GY"
	case LocRemoved:
		return "Banished"
	case LocDeck:
		return "Deck"
	case LocExtra:
		return "Extra"
	default:
		return ""
	}
}

// IsThreeColumnField reports whether the duel uses a 3-column Speed / Rush Duel board (zones 1..3).
func (s *DuelState) IsThreeColumnField() bool {
	return s != nil && s.DuelFlags&data.DuelFlag3Columns() != 0
}

// IsRushDuel reports whether the duel uses Rush Duel rules (draw until 5 / unlimited normal summons).
func (s *DuelState) IsRushDuel() bool {
	return s != nil && s.DuelFlags&(data.DuelFlagDrawUntil5()|data.DuelFlagUnlimitedSummons()) != 0
}

// HasEMZone reports whether Extra Monster Zones should be rendered on the duel mat.
func (s *DuelState) HasEMZone() bool {
	if s == nil {
		return true
	}
	if s.IsThreeColumnField() && s.DuelFlags&data.DuelFlagEMZone() == 0 {
		return false
	}
	return true
}

// HasExtraDeckRitual reports whether Ritual Monsters belong in the Extra Deck under the active duel flags.
func (s *DuelState) HasExtraDeckRitual() bool {
	return s != nil && s.DuelFlags&data.DuelFlagExtraDeckRitual() != 0
}

// IsZoneDisabled reports whether (con, loc, seq) is blocked by MSG_FIELD_DISABLED.
func (s *DuelState) IsZoneDisabled(con int, loc uint32, seq int) bool {
	if s.DisabledZones == 0 || con < 0 || con > 1 {
		return false
	}
	base := con * 16
	switch loc {
	case LocMZone:
		if seq >= 0 && seq <= 6 {
			return (s.DisabledZones & (1 << uint(base+seq))) != 0
		}
	case LocSZone:
		if seq >= 0 && seq <= 7 {
			return (s.DisabledZones & (1 << uint(base+8+seq))) != 0
		}
	}
	return false
}

func (s *DuelState) lpMoodHint() string {
	if s.Winner >= 0 {
		return ""
	}
	diff := s.LP[0] - s.LP[1]
	if diff >= 3000 || (s.LP[1] > 0 && s.LP[1] <= 2000 && s.LP[0] > s.LP[1]) {
		return "advantage"
	}
	if diff <= -3000 || (s.LP[0] > 0 && s.LP[0] <= 2000 && s.LP[1] > s.LP[0]) {
		return "disadvantage"
	}
	return "duel"
}

func NewDuelState(db *data.CardDB, title, p0Name, p1Name string, startLP int) *DuelState {
	if startLP <= 0 {
		startLP = 8000
	}
	if p0Name == "" {
		p0Name = "Player"
	}
	if p1Name == "" {
		p1Name = "EDOPBot"
	}
	return &DuelState{
		DB:           db,
		Title:        title,
		PlayerNames:  [2]string{p0Name, p1Name},
		LP:           [2]int{startLP, startLP},
		StartLP:      startLP,
		Winner:       -1,
		SelectedIdxs: map[int]bool{},
		LastBanner:   "Duel Initializing...",
	}
}

func (s *DuelState) SetCardIRCache(cache *CardIRCache) {
	if s == nil {
		return
	}
	s.IRCache = cache
}

func (s *DuelState) SetScriptRoot(root string) {
	if s == nil || strings.TrimSpace(root) == "" {
		return
	}
	s.IRCache = DefaultCardIRCache(root)
}

func (s *DuelState) CardIR(code uint32) *CardIR {
	if s == nil || s.IRCache == nil || code == 0 {
		return nil
	}
	return s.IRCache.Get(code)
}

// BeliefEngine returns the duel's lazy-initialized fair Bayesian handtrap belief tracker.
func (s *DuelState) BeliefEngine() *BeliefEngine {
	if s == nil {
		return nil
	}
	if s.Belief == nil {
		s.Belief = NewBeliefEngine(s.DB, s.IRCache)
	}
	return s.Belief
}

func (s *DuelState) mapPlayer(raw uint8) int {
	if int(raw)&1 == s.LocalPlayer {
		return 0
	}
	return 1
}

func (s *DuelState) cardName(code uint32) string {
	if code == 0 {
		return "Face-down Card"
	}
	if s.DB != nil {
		if c := s.DB.Cards[code]; c != nil && c.Name != "" {
			return c.Name
		}
	}
	return fmt.Sprintf("Card #%d", code)
}

func (s *DuelState) ResolveDesc(desc uint64) string {
	if s.DB == nil || desc == 0 {
		return ""
	}
	return s.DB.ResolveDesc(desc)
}

func (s *DuelState) ResolveDescForCard(code uint32, desc uint64) string {
	if s.DB == nil || desc == 0 {
		return ""
	}
	return s.DB.ResolveDescForCard(code, desc)
}

func locationDisplayName(loc uint32) string {
	switch {
	case loc&LocHand != 0:
		return "Hand"
	case loc&LocMZone != 0:
		return "Monster Zone"
	case loc&LocSZone != 0:
		return "Spell/Trap Zone"
	case loc&LocGrave != 0:
		return "Graveyard"
	case loc&LocRemoved != 0:
		return "Banished"
	case loc&LocExtra != 0:
		return "Extra Deck"
	case loc&LocDeck != 0:
		return "Deck"
	case loc&LocOverlay != 0:
		return "Xyz Material"
	default:
		return ""
	}
}

// formatPromptDesc replaces strings.conf C-style %ls / %s / %d placeholders with readable card & zone names.
func formatPromptDesc(tmpl, cardName, locName string) string {
	out := strings.TrimSpace(tmpl)
	if out == "" {
		return ""
	}
	replacements := []string{}
	if cardName != "" {
		replacements = append(replacements, cardName)
	}
	if locName != "" {
		replacements = append(replacements, locName)
	}
	for _, val := range replacements {
		if strings.Contains(out, "%ls") {
			out = strings.Replace(out, "%ls", val, 1)
		} else if strings.Contains(out, "%s") {
			out = strings.Replace(out, "%s", val, 1)
		}
	}
	// Clean up any leftover unreplaced placeholders
	out = strings.ReplaceAll(out, " from [%ls]", "")
	out = strings.ReplaceAll(out, " in [%ls]", "")
	out = strings.ReplaceAll(out, "[%ls]", "")
	out = strings.ReplaceAll(out, "\"%ls\"", "this card")
	out = strings.ReplaceAll(out, "%ls", "")
	return strings.TrimSpace(out)
}

func (s *DuelState) consumeSelectHint(fallback string) string {
	s.selectHintID = 0
	if s.HintSelectMsg != "" {
		msg := s.HintSelectMsg
		s.HintSelectMsg = ""
		return msg
	}
	return fallback
}

func (s *DuelState) fillStats(fc *FieldCard) {
	if fc == nil || fc.Code == 0 || s.DB == nil {
		return
	}
	if c := s.DB.Cards[fc.Code]; c != nil {
		fc.ATK = c.ATK
		fc.DEF = c.DEF
		fc.Level = c.Level()
	}
}

// LogKind categorizes structured duel play-log events for filtering & badge coloring.
type LogKind string

const (
	LogSystem        LogKind = "system"
	LogTurn          LogKind = "turn"
	LogPhase         LogKind = "phase"
	LogDraw          LogKind = "draw"
	LogSummon        LogKind = "summon"
	LogChain         LogKind = "chain"
	LogChainDetail   LogKind = "chain_detail" // targets and resolution, not new activations
	LogNegate        LogKind = "negate"
	LogAttack        LogKind = "attack"
	LogAttackNegated LogKind = "attack_negated"
	LogLP            LogKind = "lp"
	LogMove          LogKind = "move"
)

// LPSnapshot records both players' Life Points at a duel milestone for the LP Graph.
type LPSnapshot struct {
	Turn      int
	Phase     string
	LP0       int
	LP1       int
	Note      string
	NonDamage bool // setup, payments and explicit LP resets
}

// RecordLP appends an LP snapshot (deduplicating identical consecutive LP values unless forced by a note).
func (s *DuelState) RecordLP(note string) {
	s.recordLP(note, false)
}

func (s *DuelState) recordLP(note string, nonDamage bool) {
	if n := len(s.LPHistory); n > 0 {
		last := s.LPHistory[n-1]
		if last.LP0 == s.LP[0] && last.LP1 == s.LP[1] && last.Turn == s.Turn && note == "" {
			return
		}
	}
	s.LPHistory = append(s.LPHistory, LPSnapshot{
		NonDamage: nonDamage,
		Turn:      s.Turn,
		Phase:     s.PhaseLabel(),
		LP0:       s.LP[0],
		LP1:       s.LP[1],
		Note:      note,
	})
	if !s.IsReplay && len(s.LPHistory) > 200 {
		s.LPHistory = s.LPHistory[len(s.LPHistory)-200:]
	}
}

// PeakLP returns the highest LP seen across the duel (minimum StartLP or 8000) for graph Y-axis scaling.
func (s *DuelState) PeakLP() int {
	peak := s.StartLP
	if peak < 8000 {
		peak = 8000
	}
	for _, h := range s.LPHistory {
		if h.LP0 > peak {
			peak = h.LP0
		}
		if h.LP1 > peak {
			peak = h.LP1
		}
	}
	if s.LP[0] > peak {
		peak = s.LP[0]
	}
	if s.LP[1] > peak {
		peak = s.LP[1]
	}
	return peak
}

// DamageSubStep tracks the active timing window inside the Battle Phase Damage Step.
type DamageSubStep int

const (
	DamageSubNone DamageSubStep = iota
	DamageSubStart
	DamageSubBeforeCalc
	DamageSubCalc
	DamageSubAfterCalc
	DamageSubEnd
)

// LogMaterial records one material card nested underneath a Fusion, Synchro, Xyz, Link, Ritual, or Tribute Summon.
type LogMaterial struct {
	Code uint32
	Name string
}

// LogAttackTarget captures only what was visible at declaration. Looking up
// the zone later could reveal a hidden card or point to a different monster.
type LogAttackTarget struct {
	AttackerName string
	Player       int
	Code         uint32
	Name         string
}

// LogEntry stores one structured duel play-log event with optional clickable card reference and nested summon materials.
type LogEntry struct {
	Turn         int
	Phase        string
	Kind         LogKind
	Player       int    // -1 = neutral/system, 0 = You, 1 = Opponent
	CardCode     uint32 // 0 if no specific card
	DrawCount    int    // one draw event may contain several cards
	Text         string
	SummonMethod string        // Optional: Fusion, Synchro, Xyz, Link, Ritual, Tribute
	Materials    []LogMaterial // Optional nested material cards used for this summon
	Target       *LogAttackTarget
}

func (s *DuelState) AddLog(line string) {
	s.AddLogEvent(LogSystem, -1, 0, line)
}

func (s *DuelState) AddLogEvent(kind LogKind, player int, cardCode uint32, text string) {
	s.addLogEntry(LogEntry{
		Turn:     s.Turn,
		Phase:    s.PhaseLabel(),
		Kind:     kind,
		Player:   player,
		CardCode: cardCode,
		Text:     text,
	})
}

func (s *DuelState) addSummonLogEvent(player int, cardCode uint32, text, method string, materials []LogMaterial) {
	var mats []LogMaterial
	if len(materials) > 0 {
		mats = make([]LogMaterial, len(materials))
		copy(mats, materials)
	}
	s.addLogEntry(LogEntry{
		Turn:         s.Turn,
		Phase:        s.PhaseLabel(),
		Kind:         LogSummon,
		Player:       player,
		CardCode:     cardCode,
		Text:         text,
		SummonMethod: method,
		Materials:    mats,
	})
}

func (s *DuelState) addLogEntry(entry LogEntry) {
	s.Log = append(s.Log, entry.Text)
	if len(s.Log) > 200 {
		s.Log = s.Log[len(s.Log)-200:]
	}
	s.LogEntries = append(s.LogEntries, entry)
	if !s.IsReplay && len(s.LogEntries) > 200 {
		s.LogEntries = s.LogEntries[len(s.LogEntries)-200:]
	}
	if entry.Kind != LogSystem && entry.Text != "" {
		s.CurrentAction = LiveAction{
			Seq:      s.CurrentAction.Seq + 1,
			Turn:     entry.Turn,
			Phase:    entry.Phase,
			Kind:     entry.Kind,
			Player:   entry.Player,
			CardCode: entry.CardCode,
			Text:     entry.Text,
			At:       time.Now(),
		}
	}
}

func knownZoneKey(con int, loc uint32, seq int) string {
	return fmt.Sprintf("%d:%d:%d", con, loc&^LocOverlay, seq)
}

// SetKnownZoneCard records a legally public card identity on a tracked zone (Set field slot or Hand slot).
func (s *DuelState) SetKnownZoneCard(con int, loc uint32, seq int, code uint32) {
	if s == nil || code == 0 {
		return
	}
	baseLoc := loc &^ LocOverlay
	if baseLoc != LocMZone && baseLoc != LocSZone && baseLoc != LocHand {
		return
	}
	if s.KnownZoneCards == nil {
		s.KnownZoneCards = make(map[string]uint32)
	}
	s.KnownZoneCards[knownZoneKey(con, baseLoc, seq)] = code
}

// KnownZoneCard returns the legally remembered card code for a face-down or hand slot, or 0 if unknown.
func (s *DuelState) KnownZoneCard(con int, loc uint32, seq int) uint32 {
	if s == nil || s.KnownZoneCards == nil {
		return 0
	}
	return s.KnownZoneCards[knownZoneKey(con, loc, seq)]
}

// ClearKnownZoneCard removes any remembered card identity for a specific zone.
func (s *DuelState) ClearKnownZoneCard(con int, loc uint32, seq int) {
	if s == nil || s.KnownZoneCards == nil {
		return
	}
	delete(s.KnownZoneCards, knownZoneKey(con, loc, seq))
}

// ClearKnownLocCards removes all remembered card identities in a player's location (e.g., on Hand/Set shuffle).
func (s *DuelState) ClearKnownLocCards(con int, loc uint32) {
	if s == nil || s.KnownZoneCards == nil {
		return
	}
	prefix := fmt.Sprintf("%d:%d:", con, loc&^LocOverlay)
	for k := range s.KnownZoneCards {
		if strings.HasPrefix(k, prefix) {
			delete(s.KnownZoneCards, k)
		}
	}
}

// clearConfirmedLoc removes ConfirmedZones entries only for a specific player's location.
func (s *DuelState) clearConfirmedLoc(con int, loc uint32) {
	if s == nil || s.ConfirmedZones == nil {
		return
	}
	prefix := fmt.Sprintf("%d:%d:", con, loc&^LocOverlay)
	for k := range s.ConfirmedZones {
		if strings.HasPrefix(k, prefix) {
			delete(s.ConfirmedZones, k)
		}
	}
}

// shiftKnownHandIndices keeps remembered hand slots aligned when a card is removed from Hand[con] at removedSeq.
func (s *DuelState) shiftKnownHandIndices(con int, removedSeq int) {
	if s == nil || s.KnownZoneCards == nil {
		return
	}
	prefix := fmt.Sprintf("%d:%d:", con, LocHand)
	updated := make(map[string]uint32)
	for k, code := range s.KnownZoneCards {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		var seq int
		if _, err := fmt.Sscanf(strings.TrimPrefix(k, prefix), "%d", &seq); err != nil {
			delete(s.KnownZoneCards, k)
			continue
		}
		delete(s.KnownZoneCards, k)
		if seq == removedSeq {
			continue
		}
		if seq > removedSeq {
			seq--
		}
		updated[knownZoneKey(con, LocHand, seq)] = code
	}
	for k, code := range updated {
		s.KnownZoneCards[k] = code
	}
}

// IsBattlePhase reports whether the duel is currently in any Battle Phase or Damage Step window.
func (s *DuelState) IsBattlePhase() bool {
	if s == nil {
		return false
	}
	switch s.Phase {
	case PhaseBattleSt, PhaseBattle, PhaseDamage, PhaseDamageCal, PhaseBattleEnd:
		return true
	default:
		return false
	}
}

// BattleSubPhaseLabel returns crisp short and full labels for the active Battle Phase / Damage Step window.
func (s *DuelState) BattleSubPhaseLabel() (short, full string) {
	if s == nil {
		return "", ""
	}
	switch s.Phase {
	case PhaseBattleSt:
		return "START", "Start of Battle Phase"
	case PhaseBattle:
		return "B-STEP", "Battle Step"
	case PhaseDamage:
		switch s.DamageSubStep {
		case DamageSubBeforeCalc:
			return "PRE-CAL", "Before Damage Calc"
		case DamageSubAfterCalc:
			return "POST-CAL", "After Damage Calc"
		case DamageSubEnd:
			return "DMG END", "End of Damage Step"
		default:
			return "DMG ST", "Start of Damage Step"
		}
	case PhaseDamageCal:
		return "DMG CAL", "Damage Calculation"
	case PhaseBattleEnd:
		return "B-END", "End of Battle Phase"
	default:
		return "", ""
	}
}

func (s *DuelState) PhaseLabel() string {
	switch s.Phase {
	case PhaseDraw:
		return "DP"
	case PhaseStandby:
		return "SP"
	case PhaseMain1:
		return "M1"
	case PhaseBattleSt, PhaseBattle, PhaseDamage, PhaseDamageCal, PhaseBattleEnd:
		return "BP"
	case PhaseMain2:
		return "M2"
	case PhaseEnd:
		return "EP"
	default:
		return "M1"
	}
}

func (s *DuelState) PhaseFullName() string {
	switch s.Phase {
	case PhaseDraw:
		return "Draw Phase"
	case PhaseStandby:
		return "Standby Phase"
	case PhaseMain1:
		return "Main Phase 1"
	case PhaseBattleSt, PhaseBattle, PhaseDamage, PhaseDamageCal, PhaseBattleEnd:
		if _, full := s.BattleSubPhaseLabel(); full != "" {
			return full
		}
		return "Battle Phase"
	case PhaseMain2:
		return "Main Phase 2"
	case PhaseEnd:
		return "End Phase"
	default:
		return "Standby"
	}
}

func summonMethodFromReason(reason uint32) string {
	switch {
	case reason&ReasonLink != 0:
		return "Link"
	case reason&ReasonSynchro != 0:
		return "Synchro"
	case reason&ReasonXyz != 0:
		return "Xyz"
	case reason&ReasonFusion != 0:
		return "Fusion"
	case reason&ReasonRitual != 0:
		return "Ritual"
	case reason&ReasonRelease != 0:
		return "Tribute"
	default:
		return ""
	}
}

func (s *DuelState) inferSummonMethod(cardCode uint32, fallback string) string {
	if fallback != "" {
		return fallback
	}
	if s.DB == nil || cardCode == 0 {
		return ""
	}
	c := s.DB.Cards[cardCode]
	if c == nil {
		return ""
	}
	switch {
	case c.IsLink():
		return "Link"
	case c.Type&data.TypeSynchro != 0:
		return "Synchro"
	case c.Type&data.TypeXyz != 0:
		return "Xyz"
	case c.Type&data.TypeFusion != 0:
		return "Fusion"
	case c.Type&data.TypeRitual != 0:
		return "Ritual"
	default:
		return ""
	}
}

// ActionsForCard returns all currently available Idle/Battle actions for a specific card location.
func (s *DuelState) ActionsForCard(con int, loc uint32, seq int) []ActionOption {
	if s.ActivePrompt.Kind != PromptIdleCmd && s.ActivePrompt.Kind != PromptBattleCmd {
		return nil
	}
	var out []ActionOption
	for _, a := range s.ActivePrompt.Actions {
		if a.Con == con && a.Loc == loc && a.Seq == seq {
			out = append(out, a)
		}
	}
	return out
}

// ActionsForLoc returns all currently available Idle/Battle actions for any card inside a zone
// (used for GY / Extra Deck / Banished quick activation badges and drawer buttons).
func (s *DuelState) ActionsForLoc(con int, loc uint32) []ActionOption {
	if s.ActivePrompt.Kind != PromptIdleCmd && s.ActivePrompt.Kind != PromptBattleCmd {
		return nil
	}
	var out []ActionOption
	for _, a := range s.ActivePrompt.Actions {
		if a.Con == con && a.Loc == loc {
			out = append(out, a)
		}
	}
	return out
}

// ChoiceForSlot returns the first active prompt card choice matching (con, loc, seq), if any.
func (s *DuelState) ChoiceForSlot(con int, loc uint32, seq int) (CardChoice, bool) {
	choices := s.ChoicesForSlot(con, loc, seq)
	if len(choices) == 0 {
		return CardChoice{}, false
	}
	return choices[0], true
}

// ChoicesForSlot returns all active prompt card choices matching (con, loc, seq)
// (e.g., multiple effects on one card or multiple Xyz Overlay materials under one monster).
func (s *DuelState) ChoicesForSlot(con int, loc uint32, seq int) []CardChoice {
	switch s.ActivePrompt.Kind {
	case PromptSelectCard, PromptSelectTribute, PromptSelectUnselect, PromptSelectSum, PromptSelectChain:
		var out []CardChoice
		for _, ch := range s.ActivePrompt.Cards {
			if ch.Con == con && (ch.Loc&^LocOverlay) == loc && ch.Seq == seq {
				out = append(out, ch)
			}
		}
		return out
	}
	return nil
}

// IsZoneSelectable reports whether bit for (con, loc, seq) is selectable during MSG_SELECT_PLACE.
func (s *DuelState) IsZoneSelectable(con int, loc uint32, seq int) bool {
	if s.ActivePrompt.Kind != PromptSelectPlace {
		return false
	}
	bit := zoneBit(con, loc, seq)
	if bit < 0 {
		return false
	}
	return (s.ActivePrompt.PlaceMask & (1 << uint(bit))) != 0
}

func zoneBit(con int, loc uint32, seq int) int {
	base := 0
	if con == 1 {
		base = 16
	}
	switch loc {
	case LocMZone:
		if seq >= 0 && seq <= 6 {
			return base + seq
		}
	case LocSZone:
		if seq >= 0 && seq <= 7 {
			return base + 8 + seq
		}
	}
	return -1
}

type byteReader struct {
	b   []byte
	off int
}

func (r *byteReader) rem() int { return len(r.b) - r.off }

// probeIdleCmdTail validates whether the remainder of a non-compat MSG_SELECT_IDLECMD
// starting at the reposition entries matches either 7-byte (u8 seq, v11 ocgcore) or
// 10-byte (u32 seq, widened) reposition layout with exact frame end and 0/1 flags.
func probeIdleCmdTail(rest []byte, reposCnt int, reposWideSeq bool) bool {
	entrySize := 7
	if reposWideSeq {
		entrySize = 10
	}
	if reposCnt < 0 || reposCnt > len(rest)/entrySize {
		return false
	}
	off := reposCnt * entrySize
	// 3: Monster Set (10 bytes/entry), 4: Spell/Trap Set (10 bytes/entry), 5: Activate (19 bytes/entry).
	for _, elemSize := range [3]int{10, 10, 19} {
		if off+4 > len(rest) {
			return false
		}
		cnt := int(binary.LittleEndian.Uint32(rest[off : off+4]))
		off += 4
		if cnt < 0 || cnt > (len(rest)-off)/elemSize {
			return false
		}
		off += cnt * elemSize
	}
	if off+3 != len(rest) {
		return false
	}
	return rest[off] <= 1 && rest[off+1] <= 1 && rest[off+2] <= 1
}
func (r *byteReader) u8() uint8 {
	if r.off >= len(r.b) {
		return 0
	}
	v := r.b[r.off]
	r.off++
	return v
}
func (r *byteReader) u16() uint16 {
	if r.off+2 > len(r.b) {
		r.off = len(r.b)
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.off:])
	r.off += 2
	return v
}
func (r *byteReader) u32() uint32 {
	if r.off+4 > len(r.b) {
		r.off = len(r.b)
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.off:])
	r.off += 4
	return v
}
func (r *byteReader) u64() uint64 {
	if r.off+8 > len(r.b) {
		r.off = len(r.b)
		return 0
	}
	v := binary.LittleEndian.Uint64(r.b[r.off:])
	r.off += 8
	return v
}
func (r *byteReader) count(compat bool) int {
	var count uint64
	if compat {
		count = uint64(r.u8())
	} else {
		count = uint64(r.u32())
	}
	// Every decoded item consumes at least one byte. Bound malformed wire
	// counts by the remaining packet so a bad server cannot force long loops.
	if remaining := len(r.b) - r.off; count > uint64(remaining) {
		return remaining
	}
	return int(count)
}
func (r *byteReader) seq(compat bool) int {
	if compat {
		return int(r.u8())
	}
	return int(r.u32())
}
func (r *byteReader) desc(compat bool) uint64 {
	if compat {
		return uint64(r.u32())
	}
	return r.u64()
}

type wireLoc struct {
	con uint8
	loc uint8
	seq uint32
	pos uint32
}

func (r *byteReader) readLoc(compat bool) wireLoc {
	var wl wireLoc
	wl.con = r.u8()
	wl.loc = r.u8()
	if compat {
		wl.seq = uint32(r.u8())
		wl.pos = uint32(r.u8())
	} else {
		wl.seq = r.u32()
		wl.pos = r.u32()
	}
	return wl
}

// ApplyMessage decodes an ocgcore / STOC_GAME_MSG packet and updates DuelState.
// Returns true if this packet is an interactive prompt requiring a response for rawPlayer.
func (s *DuelState) ApplyMessage(msgType uint8, data []byte, compat bool) (needsResponse bool, rawPlayer int) {
	defer func() {
		if needsResponse {
			s.PromptSeq++
		}
	}()
	r := &byteReader{b: data}
	pairedDice := s.previousWasDice && msgType == MsgTossDice
	s.previousWasDice = msgType == MsgTossDice
	switch msgType {
	case MsgRetry:
		s.LastBanner = "Invalid selection — please choose again"
		s.AddLogEvent(LogSystem, 0, 0, s.LastBanner)
		if s.LastPrompt.Kind != PromptNone {
			s.ActivePrompt = s.LastPrompt
			s.SelectedIdxs = map[int]bool{}
			return true, s.ActivePrompt.Player
		}

	case MsgWaiting:
		s.LastBanner = "Waiting for opponent..."

	case MsgHint:
		hintType := r.u8()
		player := s.mapPlayer(r.u8())
		val := r.desc(compat)
		switch hintType {
		case 2: // HINT_MESSAGE
			if txt := s.ResolveDesc(val); txt != "" {
				s.AddLogEvent(LogSystem, player, 0, txt)
			}
		case 3: // HINT_SELECTMSG
			s.selectHintID = val
			s.HintSelectMsg = s.ResolveDesc(val)
		case 4: // HINT_OPSELECTED
			if txt := s.ResolveDesc(val); txt != "" {
				s.AddLogEvent(LogSystem, player, 0, fmt.Sprintf("%s chose: %s", s.PlayerNames[player], txt))
			}
		case 6: // HINT_RACE
			if txt := formatRaceMask(val); txt != "" {
				s.AddLogEvent(LogSystem, player, 0, fmt.Sprintf("%s declared Type: %s", s.PlayerNames[player], txt))
			}
		case 7: // HINT_ATTRIB
			if txt := formatAttribMask(val); txt != "" {
				s.AddLogEvent(LogSystem, player, 0, fmt.Sprintf("%s declared Attribute: %s", s.PlayerNames[player], txt))
			}
		case 8: // HINT_CODE
			code := uint32(val)
			s.AddLogEvent(LogSystem, player, code, fmt.Sprintf("%s declared card: %s", s.PlayerNames[player], s.cardName(code)))
		case 9: // HINT_NUMBER
			s.AddLogEvent(LogSystem, player, 0, fmt.Sprintf("%s declared number: %d", s.PlayerNames[player], val))
		case 10: // HINT_CARD
			code := uint32(val)
			s.AddLogEvent(LogSystem, player, code, fmt.Sprintf("Effect hint: %s", s.cardName(code)))
		case 11: // HINT_ZONE
			mask := uint32(val)
			if s.isImpermanenceHint(player, mask) {
				for seq := 0; seq < 5; seq++ {
					if mask == (1 << (8 + seq)) {
						s.MarkImpermColumn(player, seq)
					}
				}
			}
		}

	case MsgUpdateData:
		if r.rem() >= 2 {
			p := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			s.applyUpdateData(p, loc, r.b[r.off:], compat)
		}

	case MsgUpdateCard:
		if r.rem() >= 3 {
			p := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := int(r.u8())
			s.applyUpdateCard(p, loc, seq, r.b[r.off:], compat)
		}

	case MsgStart:
		s.botReads = botMoveHistory{}
		s.ReplayMissingSetup = false
		pt := r.u8()
		if compat {
			_ = r.u8()
		}
		if pt&0xf != 0 {
			s.LocalPlayer = 1
		} else {
			s.LocalPlayer = 0
		}
		if s.ReplaySwapPerspective {
			s.LocalPlayer ^= 1
		}
		lp0 := int(r.u32())
		lp1 := int(r.u32())
		s.LP[s.mapPlayer(0)] = lp0
		s.LP[s.mapPlayer(1)] = lp1
		if s.LP[0] > 0 {
			s.StartLP = s.LP[0]
		}
		d0 := int(r.u16())
		e0 := int(r.u16())
		d1 := int(r.u16())
		e1 := int(r.u16())
		s.DeckCount[s.mapPlayer(0)] = d0
		s.ExtraCount[s.mapPlayer(0)] = e0
		s.DeckCount[s.mapPlayer(1)] = d1
		s.ExtraCount[s.mapPlayer(1)] = e1
		// Reset field zones and per-duel stats cleanly so rematches and Best-of-3 games start fresh.
		s.MZone = [2][7]*FieldCard{}
		s.SZone = [2][8]*FieldCard{}
		s.Hand = [2][]*FieldCard{}
		s.Grave = [2][]*FieldCard{}
		s.Removed = [2][]*FieldCard{}
		s.Extra = [2][]*FieldCard{}
		s.ChainStack = nil
		s.ActivePrompt = Prompt{Kind: PromptNone}
		s.SelectedIdxs = map[int]bool{}
		s.TargetedZones = nil
		s.ConfirmedZones = nil
		s.KnownZoneCards = nil
		s.DamageSubStep = DamageSubNone
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""
		s.activeAttackValid = false
		s.RevealedCards = nil
		s.RevealedTitle = ""
		s.OpponentSeen = nil
		s.UsedThisTurn = nil
		s.ActiveTurnLocks = nil
		s.MutedPromptCodes = nil
		s.LastDiceResults = nil
		s.PairedDiceResults = nil
		s.LastDiceAt = time.Time{}
		s.LastCoinResults = nil
		s.LastCoinAt = time.Time{}
		s.DeckShuffledAt = [2]time.Time{}
		s.ExtraShuffledAt = [2]time.Time{}
		s.HandShuffledAt = [2]time.Time{}
		s.LogEntries = nil
		s.Log = nil
		s.DisabledZones = 0
		s.LastPrompt = Prompt{Kind: PromptNone}
		s.HintBanner = ""
		s.HintSelectMsg = ""
		s.selectHintID = 0
		s.LastNegateBanner = ""
		s.LastNegateAt = time.Time{}
		s.ImpermColumns = [5]bool{}
		s.Turn = 0
		s.Winner = -1
		s.WinReason = 0
		s.StartTime = time.Now()
		s.EndTime = time.Time{}
		s.LastBanner = "Duel Start!"
		s.LPHistory = nil
		s.recordLP("Start", true)
		s.AddLogEvent(LogSystem, -1, 0, "Duel started! Starting LP: "+fmt.Sprintf("%d", s.StartLP))
		s.emitAudio("", "duel")

	case MsgWin:
		if len(data) < 2 || data[0] > 2 {
			return false, 0
		}
		s.activeAttackValid = false
		w := r.u8()
		reason := int(r.u8())
		s.WinReason = reason
		s.EndTime = time.Now()
		if w == 2 {
			s.Winner = 2
			s.LastBanner = "Draw!"
		} else {
			s.Winner = s.mapPlayer(w)
			if s.Winner == 0 {
				s.LastBanner = "VICTORY! You won the duel!"
			} else {
				s.LastBanner = "DEFEAT — " + s.PlayerNames[1] + " won the duel."
			}
		}
		if reason >= 0x10 {
			s.LastBanner += " · " + WinReasonLabel(reason)
		}
		s.ActivePrompt = Prompt{Kind: PromptGameOver, Title: s.LastBanner}
		s.RecordLP("End")
		s.AddLogEvent(LogSystem, s.Winner, 0, s.LastBanner)
		if s.Winner == 0 {
			s.emitAudio("", "win")
			s.emitVisual(VisualEvent{Kind: VisualWin, ToCon: 0, Title: "VICTORY", SubTitle: s.PlayerNames[0]})
		} else if s.Winner == 2 {
			s.emitAudio("", "lose")
			s.emitVisual(VisualEvent{Kind: VisualWin, ToCon: 2, Title: "DRAW", SubTitle: "Duel Ended in a Draw"})
		} else {
			s.emitAudio("", "lose")
			s.emitVisual(VisualEvent{Kind: VisualWin, ToCon: 1, Title: "DEFEAT", SubTitle: s.PlayerNames[1] + " Wins"})
		}

	case MsgNewTurn:
		p := r.u8()
		s.Turn++
		s.TurnPlayer = s.mapPlayer(p)
		s.Phase = PhaseDraw
		s.TurnSummons = [2]int{}
		s.botReads.revealed = [2]uint32{}
		s.botReads.turn = [2]botTurn{}
		s.activeAttackValid = false
		s.DamageSubStep = DamageSubNone
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""
		s.TargetedZones = nil
		s.ConfirmedZones = nil
		s.RevealedCards = nil
		s.RevealedTitle = ""
		s.UsedThisTurn = nil
		s.ActiveTurnLocks = nil
		s.ImpermColumns = [5]bool{}
		s.MutedPromptCodes = nil
		who := s.PlayerNames[s.TurnPlayer]
		s.LastBanner = fmt.Sprintf("Turn %d · %s", s.Turn, who)
		s.RecordLP(fmt.Sprintf("T%d", s.Turn))
		s.AddLogEvent(LogTurn, s.TurnPlayer, 0, fmt.Sprintf("Turn %d · %s", s.Turn, who))
		s.emitAudio("nextturn", "")
		title := fmt.Sprintf("TURN %d · YOUR TURN", s.Turn)
		if s.TurnPlayer == 1 {
			title = fmt.Sprintf("TURN %d · OPPONENT TURN", s.Turn)
		}
		s.emitVisual(VisualEvent{Kind: VisualTurn, ToCon: s.TurnPlayer, Turn: s.Turn, Title: title, SubTitle: who})

	case MsgNewPhase:
		prevPh := s.Phase
		prevSub := s.DamageSubStep
		ph := r.u16()
		s.Phase = ph
		s.activeAttackValid = false
		switch ph {
		case PhaseDamage:
			if prevPh == PhaseDamageCal || prevSub == DamageSubCalc {
				s.DamageSubStep = DamageSubAfterCalc
			} else if prevPh == PhaseDamage && prevSub == DamageSubStart {
				s.DamageSubStep = DamageSubBeforeCalc
			} else if prevPh == PhaseDamage && prevSub == DamageSubAfterCalc {
				s.DamageSubStep = DamageSubEnd
			} else {
				s.DamageSubStep = DamageSubStart
			}
		case PhaseDamageCal:
			s.DamageSubStep = DamageSubCalc
		default:
			s.DamageSubStep = DamageSubNone
		}
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""
		s.TargetedZones = nil
		s.ConfirmedZones = nil
		s.RevealedCards = nil
		s.RevealedTitle = ""
		s.LastBanner = fmt.Sprintf("Turn %d · %s", s.Turn, s.PhaseFullName())
		s.AddLogEvent(LogPhase, s.TurnPlayer, 0, s.PhaseFullName())
		s.emitAudio("phase", "")
		if ph == PhaseMain1 || ph == PhaseBattleSt || ph == PhaseMain2 || ph == PhaseEnd {
			s.emitVisual(VisualEvent{Kind: VisualPhase, ToCon: s.TurnPlayer, Title: s.PhaseFullName(), SubTitle: fmt.Sprintf("Turn %d", s.Turn)})
		}

	case MsgDraw:
		rawP := r.u8()
		p := s.mapPlayer(rawP)
		cnt := r.count(compat)
		if cnt > 0 && len(s.ChainStack) != 0 {
			s.botReads.observeMove(s.ChainStack, p, LocDeck, LocHand, ReasonEffect)
		}
		if s.Belief != nil && p == 1 && cnt > 0 {
			s.Belief.ObserveDraw(true, cnt)
		}
		var lastCode uint32
		for i := 0; i < cnt; i++ {
			code := r.u32()
			var drawPos uint32 = PosFaceUpAttack
			if !compat {
				drawPos = r.u32() // position (POS_FACEUP only if publicly revealed)
			} else {
				if code&0x80000000 == 0 && p == 1 {
					drawPos = PosFaceDownAttack
				}
				code &= 0x7fffffff
			}
			if p == 1 && !s.RevealAll && (drawPos&PosFaceUp == 0) {
				code = 0
				drawPos = PosFaceDownAttack
			}
			if code != 0 {
				lastCode = code
			}
			fc := &FieldCard{
				Code: code,
				Con:  p,
				Loc:  LocHand,
				Seq:  len(s.Hand[p]),
				Pos:  drawPos,
			}
			if p == 0 && fc.Pos == 0 {
				fc.Pos = PosFaceUpAttack
			}
			s.fillStats(fc)
			s.Hand[p] = append(s.Hand[p], fc)
			if s.DeckCount[p] > 0 {
				s.DeckCount[p]--
			}
		}
		if cnt > 0 {
			s.addLogEntry(LogEntry{Turn: s.Turn, Phase: s.PhaseLabel(), Kind: LogDraw, Player: p, CardCode: lastCode, DrawCount: cnt, Text: fmt.Sprintf("%s drew %d card(s)", s.PlayerNames[p], cnt)})
			s.emitAudio("draw", "")
			// The final hand slot can be hidden even when a previous draw was public.
			last := len(s.Hand[p]) - 1
			s.emitVisual(VisualEvent{
				Kind:    VisualDraw,
				Code:    s.Hand[p][last].Code,
				FromCon: p, FromLoc: LocDeck,
				ToCon: p, ToLoc: LocHand, ToSeq: last,
				Amount: cnt,
			})
		}

	case MsgMove:
		code := r.u32()
		prev := r.readLoc(compat)
		curr := r.readLoc(compat)
		reason := r.u32()
		pPrev := s.mapPlayer(prev.con)
		pCurr := s.mapPlayer(curr.con)
		prevBaseLoc := uint32(prev.loc) &^ LocOverlay
		currBaseLoc := uint32(curr.loc) &^ LocOverlay
		if uint32(prev.loc) == LocHand {
			// Even after a shuffle we know the revealed card is in hand, but
			// once any card leaves we cannot safely identify the remaining cards.
			s.botReads.revealed[pPrev] = 0
		}
		if pPrev == pCurr && len(s.ChainStack) != 0 {
			s.botReads.observeMove(s.ChainStack, pCurr, uint32(prev.loc), uint32(curr.loc), reason)
		}

		// Capture any legally known card identity from the source zone before removing/shifting.
		knownMoveCode := s.KnownZoneCard(pPrev, prevBaseLoc, int(prev.seq))
		if prevBaseLoc == LocHand {
			s.shiftKnownHandIndices(pPrev, int(prev.seq))
		} else if prevBaseLoc == LocMZone || prevBaseLoc == LocSZone {
			s.ClearKnownZoneCard(pPrev, prevBaseLoc, int(prev.seq))
			if uint32(prev.loc)&LocOverlay == 0 {
				s.botReads.clearEquipFromZone(pPrev, prevBaseLoc, int(prev.seq))
			}
		}

		var card *FieldCard
		if uint32(prev.loc)&LocOverlay != 0 {
			card = s.detachOverlay(pPrev, prevBaseLoc, int(prev.seq), int(prev.pos), code)
		} else {
			card = s.removeFrom(pPrev, uint32(prev.loc), int(prev.seq))
		}
		prevWasPublic := false
		if card != nil && card.Code != 0 && (prevBaseLoc == LocGrave || (prev.pos&PosFaceUp != 0 && (prevBaseLoc == LocMZone || prevBaseLoc == LocSZone || prevBaseLoc == LocRemoved || prevBaseLoc == LocExtra))) {
			prevWasPublic = true
			knownMoveCode = card.Code
		} else if code != 0 && (prevBaseLoc == LocGrave || (prev.pos&PosFaceUp != 0 && (prevBaseLoc == LocMZone || prevBaseLoc == LocSZone || prevBaseLoc == LocRemoved || prevBaseLoc == LocExtra))) {
			prevWasPublic = true
			knownMoveCode = code
		}
		if card == nil {
			card = &FieldCard{Code: code}
		}
		if code != 0 {
			card.Code = code
		}

		// Record summon materials for nested Duel Log display.
		isMaterialMove := (reason&ReasonMaterial != 0) || (reason&ReasonRelease != 0 && reason&ReasonSummon != 0)
		matCode := card.Code
		if matCode == 0 {
			matCode = code
		}
		if isMaterialMove && matCode != 0 {
			s.pendingMaterials = append(s.pendingMaterials, LogMaterial{Code: matCode, Name: s.cardName(matCode)})
			if m := summonMethodFromReason(reason); m != "" {
				s.pendingSummonMethod = m
			}
		}

		if uint32(curr.loc)&LocOverlay != 0 {
			s.attachOverlay(pCurr, currBaseLoc, int(curr.seq), card.Code)
			if !isMaterialMove && card.Code != 0 && (reason&ReasonXyz != 0) {
				s.pendingMaterials = append(s.pendingMaterials, LogMaterial{Code: card.Code, Name: s.cardName(card.Code)})
				s.pendingSummonMethod = "Xyz"
			}
			if uint32(prev.loc) != 0 {
				s.emitVisual(VisualEvent{
					Kind: VisualMove, Code: card.Code, CardName: s.cardName(card.Code),
					FromCon: pPrev, FromLoc: prevBaseLoc, FromSeq: int(prev.seq), FromPos: prev.pos,
					ToCon: pCurr, ToLoc: currBaseLoc, ToSeq: int(curr.seq), ToPos: curr.pos,
				})
			}
			break
		}
		card.Con = pCurr
		card.Loc = uint32(curr.loc)
		card.Seq = int(curr.seq)
		card.Pos = curr.pos
		if prevBaseLoc != LocSZone || currBaseLoc != LocSZone || (curr.pos&PosFaceDown != 0) {
			card.FlippedFromSet = false
		}
		if !s.IsCardVisibleToLocal(pCurr, uint32(curr.loc), int(curr.seq), curr.pos) {
			card.Code = 0
			card.ATK = 0
			card.DEF = 0
			card.Level = 0
			card.Counters = 0
			card.Overlays = nil
		} else {
			s.fillStats(card)
		}
		s.placeAt(pCurr, uint32(curr.loc), int(curr.seq), card)

		// Update Known-Card Zone Memory for legally public cards moving to hidden Set/Hand zones.
		if currBaseLoc == LocMZone || currBaseLoc == LocSZone {
			if curr.pos&PosFaceUp != 0 {
				s.ClearKnownZoneCard(pCurr, currBaseLoc, int(curr.seq))
			} else if pCurr == 1 && knownMoveCode != 0 {
				s.SetKnownZoneCard(pCurr, currBaseLoc, int(curr.seq), knownMoveCode)
			} else if pCurr == 1 {
				s.ClearKnownZoneCard(pCurr, currBaseLoc, int(curr.seq))
			}
		} else if currBaseLoc == LocHand && pCurr == 1 && (prevWasPublic || knownMoveCode != 0) {
			// Card was added to opponent's hand from a public zone (e.g. GY/field bounce) or carried known identity.
			handSeq := len(s.Hand[pCurr]) - 1
			if handSeq >= 0 {
				s.SetKnownZoneCard(pCurr, LocHand, handSeq, knownMoveCode)
			}
		}

		destroyedOnField := false
		if uint32(curr.loc) == LocMZone && card.IsFaceUp() && card.Code != 0 {
			s.AddLogEvent(LogMove, pCurr, card.Code, fmt.Sprintf("%s placed %s on field", s.PlayerNames[pCurr], s.cardName(card.Code)))
		} else if uint32(curr.loc) == LocGrave {
			if !isMaterialMove || matCode == 0 {
				s.AddLogEvent(LogMove, pCurr, card.Code, fmt.Sprintf("%s sent to GY", s.cardName(card.Code)))
			}
			// ReasonDestroy = 0x1
			if reason&ReasonDestroy != 0 && (uint32(prev.loc) == LocMZone || uint32(prev.loc) == LocSZone) {
				destroyedOnField = true
				s.emitAudio("destroyed", "")
				s.emitVisual(VisualEvent{
					Kind: VisualDestroy, Code: card.Code, CardName: s.cardName(card.Code),
					FromCon: pPrev, FromLoc: uint32(prev.loc), FromSeq: int(prev.seq),
					ToCon: pCurr, ToLoc: LocGrave,
				})
			}
		} else if uint32(curr.loc) == LocRemoved {
			if prevBaseLoc != LocRemoved {
				s.emitAudio("banished", "")
			}
			if !isMaterialMove || matCode == 0 {
				if card.Code != 0 {
					s.AddLogEvent(LogMove, pCurr, card.Code, fmt.Sprintf("%s banished", s.cardName(card.Code)))
				} else {
					s.AddLogEvent(LogMove, pCurr, 0, fmt.Sprintf("%s banished a card face-down", s.PlayerNames[pCurr]))
				}
			}
		}

		fromLoc := prevBaseLoc
		toLoc := currBaseLoc
		if fromLoc != 0 && toLoc != 0 && (fromLoc != toLoc || pPrev != pCurr || int(prev.seq) != int(curr.seq)) {
			if !destroyedOnField {
				visCode := card.Code
				visName := ""
				if visCode != 0 {
					visName = s.cardName(visCode)
				}
				s.emitVisual(VisualEvent{
					Kind: VisualMove, Code: visCode, CardName: visName,
					FromCon: pPrev, FromLoc: fromLoc, FromSeq: int(prev.seq), FromPos: prev.pos,
					ToCon: pCurr, ToLoc: toLoc, ToSeq: int(curr.seq), ToPos: curr.pos,
				})
			}
		}

	case MsgPosChange:
		code := r.u32()
		con := s.mapPlayer(r.u8())
		loc := uint32(r.u8())
		seq := int(r.u8())
		prevPos := uint32(r.u8())
		newPos := uint32(r.u8())
		if s.Phase == PhaseDamage && s.DamageSubStep == DamageSubStart && (prevPos&PosFaceDown != 0) && (newPos&PosFaceUp != 0) {
			s.DamageSubStep = DamageSubBeforeCalc
		}
		visCode := uint32(0)
		if fc := s.getCard(con, loc, seq); fc != nil {
			prevCode := fc.Code
			if prevCode == 0 {
				prevCode = code
			}
			if (prevPos&PosFaceUp != 0) && (newPos&PosFaceDown != 0) {
				fc.Counters = 0
				if loc == LocSZone {
					fc.FlippedFromSet = false
				}
				if con == 1 && prevCode != 0 {
					s.SetKnownZoneCard(con, loc, seq, prevCode)
				}
				// Preserve the public card art for the face-up -> face-down flip animation.
				visCode = prevCode
			} else if newPos&PosFaceUp != 0 {
				if loc == LocSZone && (prevPos&PosFaceDown != 0) {
					fc.FlippedFromSet = true
				}
				s.ClearKnownZoneCard(con, loc, seq)
			}
			fc.Pos = newPos
			if !s.IsCardVisibleToLocal(con, loc, seq, newPos) {
				s.MaskHiddenOpponentCard(fc)
			} else {
				if code != 0 {
					fc.Code = code
				}
				s.fillStats(fc)
				if visCode == 0 {
					visCode = fc.Code
				}
			}
		} else if newPos&PosFaceUp != 0 {
			visCode = code
		}
		s.emitAudio("flip", "")
		if prevPos != newPos && (loc == LocMZone || loc == LocSZone) {
			visName := ""
			if visCode != 0 {
				visName = s.cardName(visCode)
			}
			s.emitVisual(VisualEvent{
				Kind:     VisualPosChange,
				Code:     visCode,
				CardName: visName,
				FromCon:  con, FromLoc: loc, FromSeq: seq, FromPos: prevPos,
				ToCon: con, ToLoc: loc, ToSeq: seq, ToPos: newPos,
			})
		}

	case MsgSet:
		code := r.u32()
		wl := r.readLoc(compat)
		con := s.mapPlayer(wl.con)
		if fc := s.getCard(con, uint32(wl.loc), int(wl.seq)); fc != nil {
			fc.Pos = wl.pos
			if !s.IsCardVisibleToLocal(con, uint32(wl.loc), int(wl.seq), wl.pos) {
				s.MaskHiddenOpponentCard(fc)
			} else if code != 0 {
				fc.Code = code
			}
		}
		s.AddLogEvent(LogMove, con, 0, fmt.Sprintf("%s set a card", s.PlayerNames[con]))
		s.emitAudio("set", "")

	case MsgSummoning, MsgSpSummoning, MsgFlipSummoning:
		code := r.u32()
		wl := r.readLoc(compat)
		con := s.mapPlayer(wl.con)
		kind := "Normal Summoned"
		sfx := "summon"
		vKind := VisualSummon
		if msgType == MsgSpSummoning {
			kind = "Special Summoned"
			sfx = "specialsummon"
			vKind = VisualSpSummon
		} else if msgType == MsgFlipSummoning {
			kind = "Flip Summoned"
			sfx = "flip"
			vKind = VisualFlipSummon
		}
		if wl.pos&PosFaceDown != 0 && !s.IsCardVisibleToLocal(con, uint32(wl.loc), int(wl.seq), wl.pos) {
			code = 0
		}
		fc := s.getCard(con, uint32(wl.loc), int(wl.seq))
		if fc != nil {
			if wl.pos != 0 {
				fc.Pos = wl.pos
			} else if msgType == MsgFlipSummoning && !fc.IsFaceUp() {
				fc.Pos = PosFaceUpAttack
			}
			if fc.IsFaceUp() {
				s.ClearKnownZoneCard(con, uint32(wl.loc), int(wl.seq))
			}
			if code != 0 && s.IsCardVisibleToLocal(con, uint32(wl.loc), int(wl.seq), fc.Pos) {
				fc.Code = code
				s.fillStats(fc)
			}
		}
		if con == 1 && code != 0 {
			s.recordOpponentSeen(code, 1)
		}
		if con >= 0 && con <= 1 && msgType != MsgFlipSummoning {
			s.TurnSummons[con]++
			s.botReads.game[con].peakSummons = max(s.botReads.game[con].peakSummons, s.TurnSummons[con])
		}
		name := s.cardName(code)
		var cardType uint32
		var atk int32
		if s.DB != nil {
			if c := s.DB.Cards[code]; c != nil {
				cardType = c.Type
				atk = c.ATK
			}
		}
		mats := s.pendingMaterials
		method := s.pendingSummonMethod
		if len(mats) == 0 && msgType == MsgSpSummoning && fc != nil && len(fc.Overlays) > 0 {
			for _, ov := range fc.Overlays {
				if ov != 0 {
					mats = append(mats, LogMaterial{Code: ov, Name: s.cardName(ov)})
				}
			}
			if len(mats) > 0 && method == "" {
				method = "Xyz"
			}
		}
		if len(mats) > 0 {
			method = s.inferSummonMethod(code, method)
		}
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""
		s.addSummonLogEvent(con, code, fmt.Sprintf("%s %s %s", s.PlayerNames[con], kind, name), method, mats)
		s.emitAudio(summonSFXForCard(sfx, msgType, cardType, atk), "")
		s.emitVisual(VisualEvent{
			Kind: vKind, Code: code, CardName: name, CardType: cardType, ATK: atk,
			ToCon: con, ToLoc: uint32(wl.loc), ToSeq: int(wl.seq),
		})

	case MsgChaining:
		code := r.u32()
		wl := r.readLoc(compat)
		con := s.mapPlayer(wl.con)
		baseChainLoc := uint32(wl.loc) &^ LocOverlay
		fromSet := false
		if (baseChainLoc == LocMZone || baseChainLoc == LocSZone) && code != 0 {
			if fc := s.getCard(con, baseChainLoc, int(wl.seq)); fc != nil {
				if baseChainLoc == LocSZone && (!fc.IsFaceUp() || fc.FlippedFromSet) {
					fromSet = true
					fc.FlippedFromSet = true
				}
				if wl.pos&PosFaceUp != 0 || baseChainLoc == LocSZone {
					if !fc.IsFaceUp() {
						fc.Pos = PosFaceUpAttack
					}
					s.ClearKnownZoneCard(con, baseChainLoc, int(wl.seq))
					fc.Code = code
					s.fillStats(fc)
				}
			}
		}
		var chainDesc uint64
		if compat {
			if r.rem() >= 7 {
				_ = r.u8() // triggering controller
				_ = r.u8() // triggering location
				_ = r.u8() // triggering sequence
				chainDesc = r.desc(true)
			}
		} else {
			if r.rem() >= 14 {
				_ = r.u8()  // triggering controller
				_ = r.u8()  // triggering location
				_ = r.u32() // triggering sequence
				chainDesc = r.desc(false)
			}
		}
		descText := ""
		if chainDesc != 0 {
			descText = s.ResolveDescForCard(code, chainDesc)
			if descText == "" {
				descText = s.ResolveDesc(chainDesc)
			}
		}
		if con == 1 {
			s.recordOpponentSeen(code, 1)
		}
		if code != 0 {
			if s.UsedThisTurn == nil {
				s.UsedThisTurn = make(map[uint32]int)
			}
			s.UsedThisTurn[code]++
			s.botReads.turn[con].activate(code)
			if baseChainLoc == LocRemoved {
				turn := &s.botReads.turn[con]
				if turn.banishedEffect == nil {
					turn.banishedEffect = make(map[uint32]bool)
				}
				turn.banishedEffect[botPrint(s, code)] = true
			}
		}
		name := s.cardName(code)
		linkNo := len(s.ChainStack) + 1
		link := ChainLink{
			LinkNo:   linkNo,
			Code:     code,
			Con:      con,
			Loc:      uint32(wl.loc) &^ LocOverlay,
			Seq:      int(wl.seq),
			Name:     name,
			Desc:     chainDesc,
			DescText: descText,
			FromSet:  fromSet,
		}
		s.observeOpeningReply(link)
		s.ChainStack = append(s.ChainStack, link)
		s.AddLogEvent(LogChain, con, code, fmt.Sprintf("CL%d: %s activated %s", linkNo, s.PlayerNames[con], name))
		chainSFX := "activate"
		if linkNo >= 3 {
			chainSFX = "chain_high"
		} else if linkNo == 2 {
			chainSFX = "chain"
		}
		s.emitAudio(chainSFX, "")
		s.emitVisual(VisualEvent{
			Kind: VisualChain, Code: code, CardName: name, LinkNo: linkNo,
			ToCon: con, ToLoc: uint32(wl.loc), ToSeq: int(wl.seq),
		})

	case MsgChainSolving:
		s.botReads.resolving = 0
		cl := int(r.u8())
		var clCode uint32
		clPlayer := -1
		for i := range s.ChainStack {
			s.ChainStack[i].Solving = (s.ChainStack[i].LinkNo == cl)
			if s.ChainStack[i].LinkNo == cl {
				clCode = s.ChainStack[i].Code
				clPlayer = s.ChainStack[i].Con
			}
		}
		s.AddLogEvent(LogChainDetail, clPlayer, clCode, fmt.Sprintf("Resolving CL%d", cl))
		s.emitAudio("chain_resolve", "")

	case MsgChainSolved:
		cl := int(r.u8())
		for i := range s.ChainStack {
			if s.ChainStack[i].LinkNo == cl {
				s.botReads.finish(s.ChainStack[i])
				if link := s.ChainStack[i]; link.Solving && !link.Negated && link.Code != 0 {
					s.observeBotResolution(link)
				}
				s.ChainStack[i].Solving = false
				s.ChainStack[i].Solved = true
				if !s.ChainStack[i].Negated && s.ChainStack[i].Code != 0 {
					if s.ChainStack[i].Code == CardMaxxC && s.ChainStack[i].Loc == LocHand {
						s.botReads.turn[s.ChainStack[i].Con].maxxC = true
					}
					if s.ChainStack[i].Code == CardMulcharmyFuwa && s.ChainStack[i].Loc == LocHand {
						s.botReads.turn[s.ChainStack[i].Con].fuwalos = true
					}
					if botPrint(s, s.ChainStack[i].Code) == 60394026 {
						s.botReads.turn[s.ChainStack[i].Con].ryzealPluginLock = true
					}
					s.recordTurnLocks(s.ChainStack[i].Con, s.ChainStack[i].Code)
					// Track active Infinite Impermanence (10045474 / 10045475) column only when resolved after being Set on the field.
					if IsImpermanenceCode(s.ChainStack[i].Code) && s.ChainStack[i].Loc == LocSZone && s.ChainStack[i].Seq >= 0 && s.ChainStack[i].Seq < 5 && s.ChainStack[i].FromSet {
						s.MarkImpermColumn(s.ChainStack[i].Con, s.ChainStack[i].Seq)
					}
				}
			}
		}

	case MsgChainNegated, MsgChainDisabled:
		cl := int(r.u8())
		var clCode uint32
		clPlayer := -1
		var negatedName, negatorName string
		for i := range s.ChainStack {
			if s.ChainStack[i].LinkNo == cl {
				if !s.ChainStack[i].Negated {
					s.botReads.turn[s.ChainStack[i].Con].negations++
				}
				s.ChainStack[i].Negated = true
				s.botReads.turn[s.ChainStack[i].Con].negated = s.ChainStack[i].Code
				clCode = s.ChainStack[i].Code
				clPlayer = s.ChainStack[i].Con
				negatedName = s.ChainStack[i].Name
			}
			if s.ChainStack[i].LinkNo == cl+1 && !s.ChainStack[i].Negated {
				negatorName = s.ChainStack[i].Name
			}
		}
		if negatedName != "" {
			if negatorName != "" {
				s.LastNegateBanner = fmt.Sprintf("%s negated %s", negatorName, negatedName)
			} else {
				s.LastNegateBanner = fmt.Sprintf("%s negated!", negatedName)
			}
			s.LastNegateAt = time.Now()
		}
		s.AddLogEvent(LogNegate, clPlayer, clCode, fmt.Sprintf("CL%d negated!", cl))
		s.emitAudio("negate", "")

	case MsgChainEnd:
		if s.Belief != nil && len(s.ChainStack) > 0 {
			oppChained := false
			var myLastCode uint32
			var myLastLoc uint32
			for _, cl := range s.ChainStack {
				if cl.Con == 1 {
					oppChained = true
					s.Belief.ObserveTimingWindow(TimingWindowEvent{
						WindowPlayer:     1,
						PlayerActivated:  true,
						ActivatedCode:    cl.Code,
						HadOptionalChain: true,
						TurnSummonCount:  s.TurnSummons[0],
						Phase:            s.Phase,
					})
				} else if cl.Con == 0 {
					myLastCode = cl.Code
					myLastLoc = cl.Loc
				}
			}
			if !oppChained && myLastCode != 0 {
				s.Belief.ObserveNoResponseOpportunity(myLastCode, myLastLoc, s.TurnSummons[0], false)
			}
		}
		s.ChainStack = nil
		s.TargetedZones = nil
		s.ConfirmedZones = nil
		s.RevealedCards = nil
		s.RevealedTitle = ""
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""

	case MsgShuffleDeck:
		if len(data) > 0 {
			s.DeckShuffledAt[s.mapPlayer(r.u8())] = time.Now()
		}
		s.emitAudio("shuffle", "")

	case MsgShuffleHand:
		p := s.mapPlayer(r.u8())
		s.HandShuffledAt[p] = time.Now()
		cnt := r.count(compat)
		s.clearConfirmedLoc(p, LocHand)
		s.ClearKnownLocCards(p, LocHand)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			if i < len(s.Hand[p]) && s.Hand[p][i] != nil {
				fc := s.Hand[p][i]
				fc.Seq = i
				if p == 1 && !s.RevealAll {
					fc.Pos = PosFaceDownAttack
					s.MaskHiddenOpponentCard(fc)
				} else {
					fc.Code = code
					if fc.Pos == 0 {
						fc.Pos = PosFaceUpAttack
					}
					s.fillStats(fc)
				}
			}
		}
		s.NeedsSync = true
		s.emitAudio("shuffle", "")

	case MsgShuffleExtra:
		p := s.mapPlayer(r.u8())
		s.ExtraShuffledAt[p] = time.Now()
		cnt := r.count(compat)
		s.clearConfirmedLoc(p, LocExtra)
		readIdx := 0
		for i := range s.Extra[p] {
			fc := s.Extra[p][i]
			if fc == nil || fc.IsFaceUp() {
				continue
			}
			if readIdx >= cnt {
				break
			}
			code := r.u32()
			readIdx++
			if p == 1 && !s.RevealAll {
				s.MaskHiddenOpponentCard(fc)
			} else {
				fc.Code = code
				s.fillStats(fc)
			}
		}
		s.NeedsSync = true
		s.emitAudio("shuffle", "")

	case MsgShuffleSetCard:
		loc := uint32(r.u8())
		cnt := int(r.u8())
		if cnt > 0 && cnt <= 7 && (loc == LocMZone || loc == LocSZone) {
			prevCards := make([]*FieldCard, cnt)
			prevLocs := make([]wireLoc, cnt)
			for i := 0; i < cnt; i++ {
				wl := r.readLoc(compat)
				prevLocs[i] = wl
				p := s.mapPlayer(wl.con)
				s.ClearKnownZoneCard(p, loc, int(wl.seq))
				fc := s.getCard(p, loc, int(wl.seq))
				if fc != nil && !fc.IsFaceUp() {
					fc.Code = 0
				}
				prevCards[i] = fc
			}
			// Clear all source slots first so moving into an empty slot never leaves a ghost duplicate.
			for _, wl := range prevLocs {
				p := s.mapPlayer(wl.con)
				seq := int(wl.seq)
				switch loc {
				case LocMZone:
					if seq >= 0 && seq < len(s.MZone[p]) {
						s.MZone[p][seq] = nil
					}
				case LocSZone:
					if seq >= 0 && seq < len(s.SZone[p]) {
						s.SZone[p][seq] = nil
					}
				}
			}
			for i := 0; i < cnt; i++ {
				wl := r.readLoc(compat)
				if prevCards[i] == nil {
					continue
				}
				if wl.loc == 0 {
					// Card stayed in its previous slot if destination loc is 0.
					srcP := s.mapPlayer(prevLocs[i].con)
					srcSeq := int(prevLocs[i].seq)
					prevCards[i].Con = srcP
					prevCards[i].Seq = srcSeq
					s.placeAt(srcP, loc, srcSeq, prevCards[i])
					continue
				}
				p := s.mapPlayer(wl.con)
				dstSeq := int(wl.seq)
				s.ClearKnownZoneCard(p, loc, dstSeq)
				prevCards[i].Con = p
				prevCards[i].Seq = dstSeq
				s.placeAt(p, loc, dstSeq, prevCards[i])
			}
			s.emitAudio("shuffle", "")
			s.AddLogEvent(LogSystem, -1, 0, "Shuffled set cards on the field")
		}

	case MsgBecomeTarget, MsgCardSelected, MsgRandomSelected:
		if msgType == MsgRandomSelected {
			_ = r.u8() // selecting player
		}
		cnt := r.count(compat)
		if msgType == MsgBecomeTarget && s.TargetedZones == nil {
			s.TargetedZones = map[string]bool{}
		}
		// Identify active chain link (resolving link if solving, else latest link on stack) for target arrows.
		activeChainIdx := -1
		if len(s.ChainStack) > 0 {
			activeChainIdx = len(s.ChainStack) - 1
			for ci := range s.ChainStack {
				if s.ChainStack[ci].Solving {
					activeChainIdx = ci
					break
				}
			}
		}
		for i := 0; i < cnt; i++ {
			wl := r.readLoc(compat)
			p := s.mapPlayer(wl.con)
			loc := uint32(wl.loc) &^ LocOverlay
			seq := int(wl.seq)
			if msgType == MsgBecomeTarget {
				s.TargetedZones[fmt.Sprintf("%d:%d:%d", p, loc, seq)] = true
			}
			if activeChainIdx >= 0 && loc != 0 {
				cl := &s.ChainStack[activeChainIdx]
				if msgType == MsgBecomeTarget {
					dup := false
					for _, tg := range cl.Targets {
						if tg.Con == p && tg.Loc == loc && tg.Seq == seq {
							dup = true
							break
						}
					}
					if !dup {
						cl.Targets = append(cl.Targets, ZoneRef{Con: p, Loc: loc, Seq: seq})
					}
				}
				if cl.Loc != 0 {
					s.emitVisual(VisualEvent{
						Kind: VisualTarget, Code: cl.Code, CardName: cl.Name, LinkNo: cl.LinkNo,
						FromCon: cl.Con, FromLoc: cl.Loc, FromSeq: cl.Seq,
						ToCon: p, ToLoc: loc, ToSeq: seq,
					})
				}
			}
			fc := s.getCard(p, loc, seq)
			name := "face-down card"
			var code uint32
			if fc != nil && fc.Code != 0 && s.IsCardVisibleToLocal(fc.Con, fc.Loc, fc.Seq, fc.Pos) {
				code = fc.Code
				name = s.cardName(fc.Code)
			}
			verb := "Targeted"
			if msgType == MsgCardSelected {
				verb = "Selected"
			} else if msgType == MsgRandomSelected {
				verb = "Randomly selected"
			}
			zoneTag := ZoneShortLabel(loc)
			if zoneTag != "" {
				s.AddLogEvent(LogChainDetail, p, code, fmt.Sprintf("%s %s (%s · %s)", verb, name, s.PlayerNames[p], zoneTag))
			} else {
				s.AddLogEvent(LogChainDetail, p, code, fmt.Sprintf("%s %s", verb, name))
			}
		}

	case MsgEquip:
		src := r.readLoc(compat)
		dst := r.readLoc(compat)
		s.emitAudio("equip", "")
		pSrc := s.mapPlayer(src.con)
		pDst := s.mapPlayer(dst.con)
		if uint32(src.loc)&^LocOverlay == LocSZone {
			s.botReads.setEquip(pSrc, int(src.seq), ZoneRef{Con: pDst, Loc: uint32(dst.loc) &^ LocOverlay, Seq: int(dst.seq)})
		}
		eqCard := s.getCard(pSrc, uint32(src.loc), int(src.seq))
		tgCard := s.getCard(pDst, uint32(dst.loc), int(dst.seq))
		if eqCard != nil && tgCard != nil {
			s.AddLogEvent(LogMove, pSrc, eqCard.Code, fmt.Sprintf("%s equipped to %s", s.cardName(eqCard.Code), s.cardName(tgCard.Code)))
			s.emitVisual(VisualEvent{
				Kind: VisualTarget, Code: eqCard.Code, CardName: s.cardName(eqCard.Code),
				FromCon: pSrc, FromLoc: uint32(src.loc) &^ LocOverlay, FromSeq: int(src.seq),
				ToCon: pDst, ToLoc: uint32(dst.loc) &^ LocOverlay, ToSeq: int(dst.seq),
			})
		}

	case MsgUnequip:
		uLoc := r.readLoc(compat)
		if uint32(uLoc.loc)&^LocOverlay == LocSZone {
			s.botReads.setEquip(s.mapPlayer(uLoc.con), int(uLoc.seq), ZoneRef{})
		}

	case MsgCardTarget:
		src := r.readLoc(compat)
		dst := r.readLoc(compat)
		pSrc := s.mapPlayer(src.con)
		pDst := s.mapPlayer(dst.con)
		srcCard := s.getCard(pSrc, uint32(src.loc), int(src.seq))
		dstCard := s.getCard(pDst, uint32(dst.loc), int(dst.seq))
		if srcCard != nil && dstCard != nil {
			s.AddLogEvent(LogChainDetail, pSrc, srcCard.Code, fmt.Sprintf("%s continuously targets %s", s.cardName(srcCard.Code), s.cardName(dstCard.Code)))
			s.emitVisual(VisualEvent{
				Kind: VisualTarget, Code: srcCard.Code, CardName: s.cardName(srcCard.Code),
				FromCon: pSrc, FromLoc: uint32(src.loc) &^ LocOverlay, FromSeq: int(src.seq),
				ToCon: pDst, ToLoc: uint32(dst.loc) &^ LocOverlay, ToSeq: int(dst.seq),
			})
		}

	case MsgCancelTarget:
		_ = r.readLoc(compat)
		_ = r.readLoc(compat)

	case MsgAddCounter:
		_ = r.u16() // counter type
		con := s.mapPlayer(r.u8())
		loc := uint32(r.u8())
		seq := int(r.u8())
		cnt := int(r.u16())
		if fc := s.getCard(con, loc, seq); fc != nil {
			fc.Counters += cnt
		}
		s.emitAudio("addcounter", "")

	case MsgRemoveCounter:
		_ = r.u16()
		con := s.mapPlayer(r.u8())
		loc := uint32(r.u8())
		seq := int(r.u8())
		cnt := int(r.u16())
		if fc := s.getCard(con, loc, seq); fc != nil {
			fc.Counters -= cnt
			if fc.Counters < 0 {
				fc.Counters = 0
			}
		}
		s.emitAudio("removecounter", "")

	case MsgTossCoin:
		p := s.mapPlayer(r.u8())
		cnt := int(r.u8())
		if rem := r.rem(); cnt > rem {
			cnt = rem
		}
		if cnt > 64 {
			cnt = 64
		}
		res := make([]string, 0, cnt)
		bools := make([]bool, 0, cnt)
		for i := 0; i < cnt; i++ {
			isHeads := r.u8() != 0
			bools = append(bools, isHeads)
			if isHeads {
				res = append(res, "Heads")
			} else {
				res = append(res, "Tails")
			}
		}
		s.LastCoinResults = bools
		s.LastCoinPlayer = p
		s.LastCoinAt = time.Now()
		s.AddLog(fmt.Sprintf("%s tossed coin: %v", s.PlayerNames[p], res))
		s.emitAudio("coinflip", "")

	case MsgTossDice:
		p := s.mapPlayer(r.u8())
		cnt := int(r.u8())
		if rem := r.rem(); cnt > rem {
			cnt = rem
		}
		if cnt > 64 {
			cnt = 64
		}
		res := make([]int, 0, cnt)
		for i := 0; i < cnt; i++ {
			res = append(res, int(r.u8()))
		}
		s.PairedDiceResults = nil
		if pairedDice && p != s.LastDicePlayer && time.Since(s.LastDiceAt) < 2600*time.Millisecond {
			s.PairedDiceResults = s.LastDiceResults
			s.previousWasDice = false
		}
		s.LastDiceResults = res
		s.LastDicePlayer = p
		s.LastDiceAt = time.Now()
		s.AddLog(fmt.Sprintf("%s rolled dice: %v", s.PlayerNames[p], res))
		s.emitAudio("diceroll", "")

	case MsgAIName:
		nLen := int(r.u16())
		if nLen > 0 && r.off+nLen <= len(r.b) {
			name := string(r.b[r.off : r.off+nLen])
			r.off += nLen
			if name != "" {
				s.PlayerNames[1] = name
			}
		}

	case MsgShowHint:
		hLen := int(r.u16())
		if hLen > 0 && r.off+hLen <= len(r.b) {
			txt := string(r.b[r.off : r.off+hLen])
			r.off += hLen
			if txt != "" {
				s.HintBanner = txt
				s.AddLog("[Hint] " + txt)
			}
		}

	case MsgTagSwap:
		s.botReads = botMoveHistory{}
		if r.rem() < 9 {
			break
		}
		p := s.mapPlayer(r.u8())
		readTagCount := func() int {
			var v uint32
			if compat {
				v = uint32(r.u8())
			} else {
				v = r.u32()
			}
			if v > 255 {
				v = 255
			}
			return int(v)
		}
		mCount := readTagCount()
		eCount := readTagCount()
		pCount := readTagCount()
		hCount := readTagCount()
		_ = r.u32() // topcode of Main Deck
		s.DeckCount[p] = mCount
		s.ExtraCount[p] = eCount
		s.Hand[p] = make([]*FieldCard, hCount)
		for i := 0; i < hCount; i++ {
			var code, pos uint32
			if !compat {
				code = r.u32()
				pos = r.u32()
			} else {
				flag := r.u32()
				code = flag & 0x7fffffff
				if flag&0x80000000 != 0 {
					pos = PosFaceUpAttack
				} else {
					pos = PosFaceDownAttack
				}
			}
			if pos == 0 {
				if p == 0 || code != 0 {
					pos = PosFaceUpAttack
				} else {
					pos = PosFaceDownAttack
				}
			}
			s.Hand[p][i] = &FieldCard{Con: p, Loc: LocHand, Seq: i, Code: code, Pos: pos}
		}
		s.Extra[p] = make([]*FieldCard, eCount)
		for i := 0; i < eCount; i++ {
			var code, pos uint32
			if !compat {
				code = r.u32()
				pos = r.u32()
			} else {
				flag := r.u32()
				code = flag & 0x7fffffff
				if flag&0x80000000 != 0 {
					pos = PosFaceUpAttack
				} else {
					pos = PosFaceDownAttack
				}
			}
			if pCount > 0 && i >= eCount-pCount && pos&PosFaceUp == 0 {
				pos = PosFaceUpAttack
			}
			s.Extra[p][i] = &FieldCard{Con: p, Loc: LocExtra, Seq: i, Code: code, Pos: pos}
		}
		s.ClearKnownLocCards(p, LocHand)
		s.ClearKnownLocCards(p, LocExtra)
		s.AddLogEvent(LogSystem, p, 0, fmt.Sprintf("%s tagged in", s.PlayerNames[p]))

	case MsgReloadField:
		s.botReads = botMoveHistory{}
		s.ReplayMissingSetup = false
		s.KnownZoneCards = nil
		s.DamageSubStep = DamageSubNone
		s.pendingMaterials = nil
		s.pendingSummonMethod = ""
		s.ChainStack = nil
		s.TargetedZones = nil
		s.ConfirmedZones = nil
		readReloadCount := func() int {
			var v uint32
			if compat {
				v = uint32(r.u8())
			} else {
				v = r.u32()
			}
			if v > 255 {
				v = 255
			}
			return int(v)
		}
		if compat {
			_ = r.u8()
		} else {
			_ = r.u32()
		}
		for i := 0; i < 2; i++ {
			p := s.mapPlayer(uint8(i))
			s.LP[p] = int(r.u32())
			for seq := 0; seq < 7; seq++ {
				s.MZone[p][seq] = nil
				if r.u8() != 0 {
					pos := uint32(r.u8())
					xyz := readReloadCount()
					s.MZone[p][seq] = &FieldCard{Con: p, Loc: LocMZone, Seq: seq, Pos: pos, Overlays: make([]uint32, xyz)}
				}
			}
			for seq := 0; seq < 8; seq++ {
				s.SZone[p][seq] = nil
				if r.u8() != 0 {
					pos := uint32(r.u8())
					if !compat {
						_ = r.u32()
					}
					s.SZone[p][seq] = &FieldCard{Con: p, Loc: LocSZone, Seq: seq, Pos: pos}
				}
			}
			s.DeckCount[p] = readReloadCount()
			hCnt := readReloadCount()
			s.Hand[p] = make([]*FieldCard, hCnt)
			handPos := uint32(PosFaceUpAttack)
			if p == 1 {
				handPos = PosFaceDownAttack
			}
			for k := 0; k < hCnt; k++ {
				s.Hand[p][k] = &FieldCard{Con: p, Loc: LocHand, Seq: k, Pos: handPos}
			}
			gCnt := readReloadCount()
			s.Grave[p] = make([]*FieldCard, gCnt)
			for k := 0; k < gCnt; k++ {
				s.Grave[p][k] = &FieldCard{Con: p, Loc: LocGrave, Seq: k, Pos: PosFaceUpAttack}
			}
			rmCnt := readReloadCount()
			s.Removed[p] = make([]*FieldCard, rmCnt)
			for k := 0; k < rmCnt; k++ {
				s.Removed[p][k] = &FieldCard{Con: p, Loc: LocRemoved, Seq: k, Pos: PosFaceUpAttack}
			}
			exCnt := readReloadCount()
			s.ExtraCount[p] = exCnt
			s.Extra[p] = make([]*FieldCard, exCnt)
			for k := 0; k < exCnt; k++ {
				s.Extra[p][k] = &FieldCard{Con: p, Loc: LocExtra, Seq: k, Pos: PosFaceDownDefense}
			}
			_ = readReloadCount() // extra pendulum count
		}
		if s.LP[0] > s.StartLP {
			s.StartLP = s.LP[0]
		}
		if s.LP[1] > s.StartLP {
			s.StartLP = s.LP[1]
		}
		s.NeedsSync = true

	case MsgAttack:
		att := r.readLoc(compat)
		def := r.readLoc(compat)
		pAtt := s.mapPlayer(att.con)
		if uint32(att.loc) == LocMZone && int(att.seq) < len(s.botReads.turn[pAtt].attacked) {
			s.botReads.turn[pAtt].attacked[att.seq] = true
		}
		attCard := s.getCard(pAtt, uint32(att.loc), int(att.seq))
		attName := "Monster"
		var attCode uint32
		if attCard != nil && attCard.Code != 0 && s.IsCardVisibleToLocal(pAtt, uint32(att.loc), int(att.seq), attCard.Pos) {
			attCode = attCard.Code
			attName = s.cardName(attCard.Code)
		}
		toCon := 1 - pAtt
		toLoc := uint32(0)
		toSeq := 2
		if def.loc == 0 {
			s.AddLogEvent(LogAttack, pAtt, attCode, fmt.Sprintf("%s declares direct attack!", attName))
		} else {
			pDef := s.mapPlayer(def.con)
			toCon = pDef
			toLoc = uint32(def.loc)
			toSeq = int(def.seq)
			defCard := s.getCard(pDef, uint32(def.loc), int(def.seq))
			target := &LogAttackTarget{AttackerName: attName, Player: pDef, Name: "face-down monster"}
			if defCard != nil && defCard.Code != 0 && s.IsCardVisibleToLocal(pDef, toLoc, toSeq, defCard.Pos) {
				target.Code = defCard.Code
				target.Name = s.cardName(defCard.Code)
			}
			s.addLogEntry(LogEntry{Turn: s.Turn, Phase: s.PhaseLabel(), Kind: LogAttack, Player: pAtt,
				CardCode: attCode, Target: target, Text: fmt.Sprintf("%s attacks %s!", attName, target.Name)})
		}
		atkSFX := "attack"
		if def.loc == 0 {
			atkSFX = "directattack"
		}
		attRef := ZoneRef{Con: pAtt, Loc: uint32(att.loc), Seq: int(att.seq)}
		s.activeAttackDef = ZoneRef{Con: toCon, Loc: toLoc, Seq: toSeq}
		if !s.activeAttackValid || s.activeAttackAtt != attRef {
			s.activeAttackValid = true
			s.activeAttackAtt = attRef
			s.emitAudio(atkSFX, "")
		}
		s.emitVisual(VisualEvent{
			Kind: VisualAttack, Code: attCode, CardName: attName,
			FromCon: pAtt, FromLoc: uint32(att.loc), FromSeq: int(att.seq),
			ToCon: toCon, ToLoc: toLoc, ToSeq: toSeq,
		})

	case MsgBattle:
		s.activeAttackValid = false
		att := r.readLoc(compat)
		aATK := int32(r.u32())
		aDEF := int32(r.u32())
		_ = r.u8() // battle damaged flag
		def := r.readLoc(compat)
		dATK := int32(r.u32())
		dDEF := int32(r.u32())
		_ = r.u8() // battle damaged flag
		if s.Phase == PhaseDamage || s.Phase == PhaseDamageCal {
			s.DamageSubStep = DamageSubCalc
		}
		// MSG_ATTACK is a declaration. Only MSG_BATTLE confirms combat after
		// responses, with the final target and attack value (including redirects).
		from := s.mapPlayer(att.con)
		to := 1 - from
		if fc := s.getCard(from, uint32(att.loc), int(att.seq)); fc != nil {
			fc.ATK = aATK
			fc.DEF = aDEF
		}
		if def.loc != 0 {
			to = s.mapPlayer(def.con)
			if fc := s.getCard(to, uint32(def.loc), int(def.seq)); fc != nil {
				fc.ATK = dATK
				fc.DEF = dDEF
			}
		}
		s.emitVisual(VisualEvent{
			Kind: VisualBattle, ATK: aATK,
			FromCon: from, FromLoc: uint32(att.loc), FromSeq: int(att.seq),
			ToCon: to, ToLoc: uint32(def.loc), ToSeq: int(def.seq),
		})

	case MsgAttackDisabled:
		s.activeAttackValid = false
		s.LastBanner = "Attack negated!"
		s.AddLogEvent(LogAttackNegated, -1, 0, "Attack was negated!")
		s.emitAudio("negate", "")
		s.emitVisual(VisualEvent{Kind: VisualAttackDisabled, Title: s.LastBanner})

	case MsgMissedEffect:
		_ = r.readLoc(compat)
		code := r.u32()
		s.AddLogEvent(LogSystem, -1, code, fmt.Sprintf("%s missed the timing to activate", s.cardName(code)))

	case MsgHandRes:
		res := r.u8()
		h0, h1 := res&3, (res>>2)&3
		if s.LocalPlayer == 1 {
			h0, h1 = h1, h0
		}
		s.logRPS(h0, h1)

	case MsgRemoveCards:
		cnt := r.count(false)
		for i := 0; i < cnt; i++ {
			wl := r.readLoc(compat)
			p := s.mapPlayer(wl.con)
			if uint32(wl.loc)&LocOverlay != 0 {
				s.detachOverlay(p, uint32(wl.loc)&^LocOverlay, int(wl.seq), int(wl.pos), 0)
			} else {
				s.removeFrom(p, uint32(wl.loc), int(wl.seq))
			}
		}

	case MsgDamage:
		p := s.mapPlayer(r.u8())
		val := int(r.u32())
		if s.Phase == PhaseDamage && s.DamageSubStep == DamageSubAfterCalc {
			s.DamageSubStep = DamageSubEnd
		}
		s.LP[p] -= val
		if s.LP[p] < 0 {
			s.LP[p] = 0
		}
		note := fmt.Sprintf("%s -%d LP", s.PlayerNames[p], val)
		s.RecordLP(note)
		s.AddLogEvent(LogLP, p, 0, fmt.Sprintf("%s -%d LP (%d)", s.PlayerNames[p], val, s.LP[p]))
		dmgSFX := "damage"
		if s.LP[p] <= 0 && val > 0 {
			dmgSFX = "lethal"
		}
		s.emitAudio(dmgSFX, s.lpMoodHint())
		s.emitVisual(VisualEvent{Kind: VisualDamage, ToCon: p, Amount: val})

	case MsgRecover:
		p := s.mapPlayer(r.u8())
		val := int(r.u32())
		s.LP[p] += val
		note := fmt.Sprintf("%s +%d LP", s.PlayerNames[p], val)
		s.RecordLP(note)
		s.AddLogEvent(LogLP, p, 0, fmt.Sprintf("%s +%d LP (%d)", s.PlayerNames[p], val, s.LP[p]))
		s.emitAudio("gainlp", s.lpMoodHint())
		s.emitVisual(VisualEvent{Kind: VisualRecover, ToCon: p, Amount: val})

	case MsgPayLPCost:
		p := s.mapPlayer(r.u8())
		val := int(r.u32())
		s.LP[p] -= val
		if s.LP[p] < 0 {
			s.LP[p] = 0
		}
		note := fmt.Sprintf("%s paid %d LP", s.PlayerNames[p], val)
		s.recordLP(note, true)
		s.AddLogEvent(LogLP, p, 0, fmt.Sprintf("%s paid %d LP (%d)", s.PlayerNames[p], val, s.LP[p]))
		dmgSFX := "damage"
		if s.LP[p] <= 0 && val > 0 {
			dmgSFX = "lethal"
		}
		s.emitAudio(dmgSFX, s.lpMoodHint())
		s.emitVisual(VisualEvent{Kind: VisualDamage, ToCon: p, Amount: val})

	case MsgLPUpdate:
		p := s.mapPlayer(r.u8())
		s.LP[p] = int(r.u32())
		s.recordLP(fmt.Sprintf("%s LP=%d", s.PlayerNames[p], s.LP[p]), true)
		s.emitAudio("", s.lpMoodHint())

	case MsgSelectIdleCmd:
		s.activeAttackValid = false
		rp := int(r.u8())
		pr := Prompt{
			Kind:   PromptIdleCmd,
			Player: rp,
			Title:  "Main Phase — Click a highlighted card or advance phase",
		}
		// 0: Normal Summon
		cnt := r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 0, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Label: "Normal Summon",
			})
		}
		// 1: Special Summon
		cnt = r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 1, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Label: "Special Summon",
			})
		}
		// 2: Reposition
		cnt = r.count(compat)
		// v11 ocgcore writes a 7-byte reposition entry (u8 seq), while some widened
		// Extended streams use a 10-byte entry (u32 seq). Probe the remaining IdleCmd
		// frame length so both wire layouts align cleanly.
		reposWideSeq := !compat
		if !compat && cnt > 0 && r.off <= len(r.b) {
			if probeIdleCmdTail(r.b[r.off:], cnt, false) && !probeIdleCmdTail(r.b[r.off:], cnt, true) {
				reposWideSeq = false
			}
		}
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(!reposWideSeq)
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 2, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Label: "Change Position",
			})
		}
		// 3: Monster Set
		cnt = r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 3, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Label: "Set Monster",
			})
		}
		// 4: Spell/Trap Set
		cnt = r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 4, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Label: "Set Spell/Trap",
			})
		}
		// 5: Activate
		cnt = r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			desc := r.desc(compat)
			if !compat {
				_ = r.u8() // client mode flag
			} else {
				code &= 0x7fffffff
			}
			actLbl := "Activate Effect"
			if resolved := s.ResolveDesc(desc); resolved != "" {
				actLbl = resolved
			}
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 5, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Desc: desc, Label: actLbl,
			})
		}
		pr.CanBP = r.u8() != 0
		pr.CanEP = r.u8() != 0
		pr.CanShuffle = r.u8() != 0
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectBattleCmd:
		s.activeAttackValid = false
		rp := int(r.u8())
		pr := Prompt{
			Kind:   PromptBattleCmd,
			Player: rp,
			Title:  "Battle Phase — Click a monster to Attack or proceed to M2/EP",
		}
		// 0: Activatable
		cnt := r.count(compat)
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(compat)
			desc := r.desc(compat)
			if !compat {
				_ = r.u8()
			} else {
				code &= 0x7fffffff
			}
			actLbl := "Activate"
			if resolved := s.ResolveDesc(desc); resolved != "" {
				actLbl = resolved
			}
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 5, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Desc: desc, Label: actLbl,
			})
		}
		// 1: Attackable
		cnt = r.count(compat)
		// v11 writes an 8-byte entry. Some streams widen sequence to u32;
		// exactly two phase flags follow the last entry in either format.
		wideSeq := !compat && r.rem() == cnt*11+2
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := r.seq(!wideSeq)
			direct := r.u8() != 0
			pr.Actions = append(pr.Actions, ActionOption{
				Category: 8, Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Direct: direct, Label: "Attack",
			})
		}
		pr.CanM2 = r.u8() != 0
		pr.CanEP = r.u8() != 0
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectCard, MsgSelectTribute:
		rp := int(r.u8())
		cancelable := r.u8() != 0
		minSel := r.count(compat)
		maxSel := r.count(compat)
		cnt := r.count(compat)
		kind := PromptSelectCard
		fallbackTitle := fmt.Sprintf("Select %d–%d Card(s)", minSel, maxSel)
		if msgType == MsgSelectTribute {
			kind = PromptSelectTribute
			fallbackTitle = fmt.Sprintf("Select %d–%d Tribute(s)", minSel, maxSel)
		}
		hint := s.selectHintID
		title := s.consumeSelectHint(fallbackTitle)
		pr := Prompt{
			SelectHint: hint,
			Kind:       kind,
			Player:     rp,
			Title:      title,
			Cancelable: cancelable,
			Min:        minSel,
			Max:        maxSel,
		}
		actor := s.mapPlayer(uint8(rp))
		for i := 0; i < cnt; i++ {
			code := r.u32()
			if msgType == MsgSelectTribute {
				con := s.mapPlayer(r.u8())
				loc := uint32(r.u8())
				seq := r.seq(compat)
				relParam := uint32(r.u8()) // release value (e.g., 2 for Double Coston / Kaiser Sea Horse)
				if relParam == 0 {
					relParam = 1
				}
				var pos uint32
				if fc := s.getCard(con, loc, seq); fc != nil {
					pos = fc.Pos
				}
				var ownCode uint32
				if con == actor {
					ownCode = code
				}
				if !compat && !s.IsCardVisibleToLocal(con, loc, seq, pos) {
					code = 0
				}
				pr.Cards = append(pr.Cards, CardChoice{Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Pos: pos, Value: relParam, actorCode: ownCode})
			} else {
				wl := r.readLoc(compat)
				con := s.mapPlayer(wl.con)
				loc := uint32(wl.loc)
				seq := int(wl.seq)
				var ownCode uint32
				if con == actor {
					ownCode = code
				}
				if !compat && !s.IsCardVisibleToLocal(con, loc, seq, wl.pos) {
					code = 0
				}
				pr.Cards = append(pr.Cards, CardChoice{
					Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Pos: wl.pos, actorCode: ownCode,
				})
			}
		}
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectChain:
		if compat {
			pr, rp := s.parseCompatSelectChain(data)
			s.ActivePrompt = pr
			s.SelectedIdxs = map[int]bool{}
			return true, rp
		}
		rp := int(r.u8())
		speCount := r.u8()
		forced := r.u8() != 0
		_ = r.u32()
		_ = r.u32()
		cnt := r.count(false)
		pr := Prompt{
			Kind:       PromptSelectChain,
			Player:     rp,
			Title:      "Activate a card effect in Chain?",
			Cancelable: !forced,
			Forced:     forced,
			SpeCount:   speCount,
		}
		for i := 0; i < cnt; i++ {
			code := r.u32()
			wl := r.readLoc(false)
			desc := r.desc(false)
			clientMode := r.u8() // client mode
			pr.Cards = append(pr.Cards, CardChoice{
				Index: i, Code: code, Con: s.mapPlayer(wl.con), Loc: uint32(wl.loc), Seq: int(wl.seq), Pos: wl.pos, Desc: desc, DescText: s.ResolveDescForCard(code, desc), ClientMode: clientMode,
			})
		}
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectPlace, MsgSelectDisfield:
		rp := int(r.u8())
		minSel := int(r.u8())
		if minSel < 1 {
			minSel = 1
		}
		flag := r.u32()
		if s.mapPlayer(uint8(rp)) == 1 {
			flag = (flag << 16) | (flag >> 16)
		}
		s.ActivePrompt = Prompt{
			Kind:       PromptSelectPlace,
			Player:     rp,
			Title:      s.consumeSelectHint("Select a glowing Zone on the field"),
			Min:        minSel,
			Max:        minSel,
			PlaceMask:  ^flag,
			IsDisfield: msgType == MsgSelectDisfield,
		}
		return true, rp

	case MsgSelectPosition:
		rp := int(r.u8())
		code := r.u32()
		positions := r.u8()
		s.ActivePrompt = Prompt{
			Kind:       PromptSelectPosition,
			Player:     rp,
			Title:      "Choose Battle Position for " + s.cardName(code),
			EffectCode: code,
			PosMask:    positions,
		}
		return true, rp

	case MsgSelectYesNo:
		rp := int(r.u8())
		desc := r.desc(compat)
		title := formatPromptDesc(s.ResolveDesc(desc), "", "")
		if title == "" {
			title = fmt.Sprintf("Confirm Action? (Prompt #%d)", desc)
		}
		s.ActivePrompt = Prompt{
			Kind:    PromptSelectYesNo,
			Player:  rp,
			Title:   title,
			Options: []uint64{desc},
		}
		return true, rp

	case MsgSelectEffectYN:
		rp := int(r.u8())
		code := r.u32()
		wl := r.readLoc(compat)
		desc := r.desc(compat)
		cName := s.cardName(code)
		locName := locationDisplayName(uint32(wl.loc))
		resolved := formatPromptDesc(s.ResolveDescForCard(code, desc), cName, locName)
		title := fmt.Sprintf("Activate the effect of \"%s\"?", cName)
		if locName != "" {
			title = fmt.Sprintf("Activate the effect of \"%s\" in %s?", cName, locName)
		}
		if resolved != "" {
			if strings.Contains(strings.ToLower(resolved), strings.ToLower(cName)) {
				title = resolved
			} else if locName != "" {
				title = fmt.Sprintf("%s (%s) — %s", cName, locName, resolved)
			} else {
				title = fmt.Sprintf("%s — %s", cName, resolved)
			}
		}
		s.ActivePrompt = Prompt{
			Kind:       PromptSelectEffectYN,
			Player:     rp,
			Title:      title,
			EffectCode: code,
			EffectLoc:  uint32(wl.loc),
			Options:    []uint64{desc},
		}
		return true, rp

	case MsgSelectOption:
		rp := int(r.u8())
		cnt := int(r.u8())
		var opts []uint64
		var labels []string
		for i := 0; i < cnt; i++ {
			d := r.desc(compat)
			opts = append(opts, d)
			lbl := s.ResolveDesc(d)
			if lbl == "" {
				lbl = fmt.Sprintf("Option %d (Effect #%d)", i+1, d)
			}
			labels = append(labels, lbl)
		}
		s.ActivePrompt = Prompt{
			Kind:         PromptSelectOption,
			Player:       rp,
			Title:        s.consumeSelectHint("Select an Effect Option"),
			Options:      opts,
			OptionLabels: labels,
		}
		return true, rp

	case MsgSelectUnselect:
		rp := int(r.u8())
		finishable := r.u8() != 0
		cancelable := r.u8() != 0
		minSel := r.count(compat)
		maxSel := r.count(compat)
		cnt1 := r.count(compat)
		hint := s.selectHintID
		pr := Prompt{
			SelectHint: hint,
			Kind:       PromptSelectUnselect,
			Player:     rp,
			Title:      s.consumeSelectHint("Select or Unselect Card"),
			Cancelable: finishable || cancelable,
			Finishable: finishable,
			Min:        minSel,
			Max:        maxSel,
		}
		actor := s.mapPlayer(uint8(rp))
		for i := 0; i < cnt1; i++ {
			code := r.u32()
			wl := r.readLoc(compat)
			con := s.mapPlayer(wl.con)
			loc := uint32(wl.loc)
			seq := int(wl.seq)
			var ownCode uint32
			if con == actor {
				ownCode = code
			}
			if !compat && !s.IsCardVisibleToLocal(con, loc, seq, wl.pos) {
				code = 0
			}
			pr.Cards = append(pr.Cards, CardChoice{
				Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Pos: wl.pos, Selected: false, actorCode: ownCode,
			})
		}
		cnt2 := r.count(compat)
		for i := 0; i < cnt2; i++ {
			code := r.u32()
			wl := r.readLoc(compat)
			con := s.mapPlayer(wl.con)
			loc := uint32(wl.loc)
			seq := int(wl.seq)
			var ownCode uint32
			if con == actor {
				ownCode = code
			}
			if !compat && !s.IsCardVisibleToLocal(con, loc, seq, wl.pos) {
				code = 0
			}
			pr.Cards = append(pr.Cards, CardChoice{
				Index: cnt1 + i, Code: code, Con: con, Loc: loc, Seq: seq, Pos: wl.pos, Selected: true, actorCode: ownCode,
			})
		}
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectSum:
		var rp int
		var mode uint8
		if compat {
			if !s.IsSrvPro || s.SrvProVersion >= SrvProWireV1361 {
				mode = r.u8()
			}
			rp = int(r.u8())
		} else {
			rp = int(r.u8())
			mode = r.u8()
		}
		targetVal := r.u32()
		minSel := r.count(compat)
		maxSel := r.count(compat)
		mustCnt := r.count(compat)
		readSumLoc := func() wireLoc {
			if compat {
				// Classic YGOPro/SrvPro MSG_SELECT_SUM omits pos (con:u8, loc:u8, seq:u8).
				return wireLoc{con: r.u8(), loc: r.u8(), seq: uint32(r.u8())}
			}
			return r.readLoc(false)
		}
		defaultTitle := fmt.Sprintf("Select Material(s) totaling %d", targetVal)
		if mode != 0 {
			defaultTitle = fmt.Sprintf("Select Material(s) totaling at least %d", targetVal)
		}
		pr := Prompt{
			Kind:      PromptSelectSum,
			Player:    rp,
			Title:     s.consumeSelectHint(defaultTitle),
			Min:       minSel,
			Max:       maxSel,
			MustCount: mustCnt,
			TargetSum: targetVal,
			SumMode:   mode,
		}
		for i := 0; i < mustCnt; i++ {
			code := r.u32()
			wl := readSumLoc()
			val := r.u32()
			pr.Cards = append(pr.Cards, CardChoice{
				Index: -(i + 1), Code: code, Con: s.mapPlayer(wl.con), Loc: uint32(wl.loc), Seq: int(wl.seq),
				Value: val & 0xffff, Value2: (val >> 16) & 0xffff, Selected: true,
			})
		}
		optCnt := r.count(compat)
		for i := 0; i < optCnt; i++ {
			code := r.u32()
			wl := readSumLoc()
			val := r.u32()
			pr.Cards = append(pr.Cards, CardChoice{
				Index: i, Code: code, Con: s.mapPlayer(wl.con), Loc: uint32(wl.loc), Seq: int(wl.seq),
				Value: val & 0xffff, Value2: (val >> 16) & 0xffff, Selected: false,
			})
		}
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgSelectCounter:
		rp := int(r.u8())
		_ = r.u16() // counter type
		need := int(r.u16())
		cnt := r.count(compat)
		pr := Prompt{
			Kind:      PromptSelectCounter,
			Player:    rp,
			Title:     fmt.Sprintf("Remove %d Counter(s)", need),
			Min:       need,
			Max:       need,
			TargetSum: uint32(need),
		}
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			loc := uint32(r.u8())
			seq := int(r.u8())
			avail := uint32(r.u16())
			pr.Cards = append(pr.Cards, CardChoice{Index: i, Code: code, Con: con, Loc: loc, Seq: seq, Value: avail})
		}
		s.ActivePrompt = pr
		s.SelectedIdxs = map[int]bool{}
		return true, rp

	case MsgRockPaperScissors:
		rp := int(r.u8())
		s.ActivePrompt = Prompt{
			Kind:   PromptRPS,
			Player: rp,
			Title:  "Rock · Paper · Scissors",
		}
		return true, rp

	case MsgAnnounceRace:
		rp := int(r.u8())
		cnt := int(r.u8())
		var avail uint64
		if compat {
			avail = uint64(r.u32())
		} else if r.off+8 <= len(r.b) {
			avail = binary.LittleEndian.Uint64(r.b[r.off : r.off+8])
			r.off += 8
		}
		s.ActivePrompt = Prompt{
			Kind:      PromptAnnounceRace,
			Player:    rp,
			Title:     fmt.Sprintf("Declare %d Monster Type(s)", cnt),
			Min:       cnt,
			Max:       cnt,
			AvailMask: avail,
		}
		return true, rp

	case MsgAnnounceAttrib:
		rp := int(r.u8())
		cnt := int(r.u8())
		avail := uint64(r.u32())
		s.ActivePrompt = Prompt{
			Kind:      PromptAnnounceAttrib,
			Player:    rp,
			Title:     fmt.Sprintf("Declare %d Attribute(s)", cnt),
			Min:       cnt,
			Max:       cnt,
			AvailMask: avail,
		}
		return true, rp

	case MsgAnnounceNumber:
		rp := int(r.u8())
		cnt := int(r.u8())
		itemSz := 8
		if compat {
			itemSz = 4
		}
		if maxCnt := r.rem() / itemSz; cnt > maxCnt {
			cnt = maxCnt
		}
		var opts []uint64
		for i := 0; i < cnt; i++ {
			if compat {
				opts = append(opts, uint64(r.u32()))
			} else {
				opts = append(opts, r.desc(false))
			}
		}
		s.ActivePrompt = Prompt{
			Kind:    PromptAnnounceNumber,
			Player:  rp,
			Title:   "Declare a Number",
			Options: opts,
		}
		return true, rp

	case MsgAnnounceCard:
		rp := int(r.u8())
		cnt := int(r.u8())
		itemSz := 8
		if compat {
			itemSz = 4
		}
		if maxCnt := r.rem() / itemSz; cnt > maxCnt {
			cnt = maxCnt
		}
		var opcodes []uint64
		for i := 0; i < cnt; i++ {
			opcodes = append(opcodes, r.desc(compat))
		}
		s.ActivePrompt = Prompt{
			Kind:            PromptAnnounceCard,
			Player:          rp,
			Title:           s.consumeSelectHint("Declare a Card Name"),
			AnnounceOpcodes: opcodes,
		}
		return true, rp

	case MsgSortCard, MsgSortChain:
		rp := int(r.u8())
		cnt := r.count(compat)
		var cards []CardChoice
		for i := 0; i < cnt; i++ {
			code := r.u32()
			con := s.mapPlayer(r.u8())
			var loc uint32
			if compat {
				loc = uint32(r.u8())
			} else {
				loc = r.u32()
			}
			seq := r.seq(compat)
			cards = append(cards, CardChoice{Index: i, Code: code, Con: con, Loc: loc, Seq: seq})
		}
		kind := PromptSortCard
		title := "Order Cards (Top to Bottom)"
		if msgType == MsgSortChain {
			kind = PromptSortChain
			title = "Order Simultaneous Chain Links"
		}
		s.ActivePrompt = Prompt{
			Kind:   kind,
			Player: rp,
			Title:  title,
			Min:    cnt,
			Max:    cnt,
			Cards:  cards,
		}
		return true, rp

	case MsgConfirmCards, MsgConfirmDeckTop, MsgConfirmExtraTop:
		p := s.mapPlayer(r.u8())
		// Native ocgcore v11 (!compat) has NO skip_panel byte.
		// Compat mode has skip_panel unless talking to pre-0x1361 SrvPro.
		if msgType == MsgConfirmCards && compat && (!s.IsSrvPro || s.SrvProVersion >= SrvProWireV1361) {
			_ = r.u8() // skip_panel
		}
		cnt := r.count(compat)
		// MSG_CONFIRM_CARDS targets a specific viewer `p` (0=You, 1=Opponent).
		// In local solo duels, ocgcore emits opponent-only reveals too; never show them to the human!
		visibleToLocal := s.RevealAll || msgType != MsgConfirmCards || p == 0
		var revealed []uint32
		oppRevealCounts := map[uint32]int{}
		for i := 0; i < cnt; i++ {
			code := r.u32()
			cardCon := s.mapPlayer(r.u8())
			cardLoc := uint32(r.u8())
			cardSeq := r.seq(compat)
			// A reveal addressed to the bot may be invisible to the local UI.
			if msgType == MsgConfirmCards && cardCon != p && cardLoc == LocHand && code != 0 {
				s.botReads.revealed[cardCon] = code
			}
			if !visibleToLocal || code == 0 {
				continue
			}
			revealed = append(revealed, code)
			if cardCon == 1 {
				oppRevealCounts[code]++
				if cardLoc != 0 {
					baseCardLoc := cardLoc &^ LocOverlay
					if s.ConfirmedZones == nil {
						s.ConfirmedZones = make(map[string]bool)
					}
					s.ConfirmedZones[fmt.Sprintf("%d:%d:%d", cardCon, baseCardLoc, cardSeq)] = true
					if baseCardLoc == LocHand || baseCardLoc == LocMZone || baseCardLoc == LocSZone {
						s.SetKnownZoneCard(cardCon, baseCardLoc, cardSeq, code)
					}
				}
			}
		}
		if visibleToLocal {
			for code, seenCnt := range oppRevealCounts {
				s.recordOpponentSeen(code, seenCnt)
			}
			if len(revealed) > 0 {
				label := "Revealed Cards"
				if msgType == MsgConfirmDeckTop {
					label = fmt.Sprintf("%s Excavated Top of Deck", s.PlayerNames[p])
				} else if msgType == MsgConfirmExtraTop {
					label = fmt.Sprintf("%s Revealed Top of Extra Deck", s.PlayerNames[p])
				}
				s.RevealedTitle = label
				s.RevealedCards = revealed
				s.AddLogEvent(LogSystem, p, revealed[0], fmt.Sprintf("%s: %s (%d)", label, s.cardName(revealed[0]), len(revealed)))
			}
		}

	case MsgSwap:
		c1 := r.u32()
		l1 := r.readLoc(compat)
		c2 := r.u32()
		l2 := r.readLoc(compat)
		p1 := s.mapPlayer(l1.con)
		p2 := s.mapPlayer(l2.con)
		k1 := s.KnownZoneCard(p1, uint32(l1.loc), int(l1.seq))
		k2 := s.KnownZoneCard(p2, uint32(l2.loc), int(l2.seq))
		s.ClearKnownZoneCard(p1, uint32(l1.loc), int(l1.seq))
		s.ClearKnownZoneCard(p2, uint32(l2.loc), int(l2.seq))
		fc1 := s.getCard(p1, uint32(l1.loc), int(l1.seq))
		fc2 := s.getCard(p2, uint32(l2.loc), int(l2.seq))
		if fc1 != nil {
			fc1.Con, fc1.Loc, fc1.Seq, fc1.Pos = p2, uint32(l2.loc), int(l2.seq), l2.pos
			if !s.IsCardVisibleToLocal(fc1.Con, fc1.Loc, fc1.Seq, fc1.Pos) {
				s.MaskHiddenOpponentCard(fc1)
				if k1 != 0 {
					s.SetKnownZoneCard(p2, uint32(l2.loc), int(l2.seq), k1)
				}
			} else if c1 != 0 {
				fc1.Code = c1
			}
		}
		if fc2 != nil {
			fc2.Con, fc2.Loc, fc2.Seq, fc2.Pos = p1, uint32(l1.loc), int(l1.seq), l1.pos
			if !s.IsCardVisibleToLocal(fc2.Con, fc2.Loc, fc2.Seq, fc2.Pos) {
				s.MaskHiddenOpponentCard(fc2)
				if k2 != 0 {
					s.SetKnownZoneCard(p1, uint32(l1.loc), int(l1.seq), k2)
				}
			} else if c2 != 0 {
				fc2.Code = c2
			}
		}
		s.placeAt(p2, uint32(l2.loc), int(l2.seq), fc1)
		s.placeAt(p1, uint32(l1.loc), int(l1.seq), fc2)
		s.AddLog("Swapped card positions on the field")

	case MsgSwapGraveDeck:
		p := s.mapPlayer(r.u8())
		s.Grave[p] = nil
		s.NeedsSync = true
		s.AddLog(fmt.Sprintf("%s swapped Graveyard and Deck", s.PlayerNames[p]))

	case MsgFieldDisabled:
		rawMask := r.u32()
		if s.LocalPlayer == 1 {
			s.DisabledZones = ((rawMask & 0xffff) << 16) | ((rawMask >> 16) & 0xffff)
		} else {
			s.DisabledZones = rawMask
		}
	}

	return false, 0
}

func (s *DuelState) getCard(con int, loc uint32, seq int) *FieldCard {
	if con < 0 || con > 1 {
		return nil
	}
	switch loc {
	case LocMZone:
		if seq >= 0 && seq < len(s.MZone[con]) {
			return s.MZone[con][seq]
		}
	case LocSZone:
		if seq >= 0 && seq < len(s.SZone[con]) {
			return s.SZone[con][seq]
		}
	case LocHand:
		if seq >= 0 && seq < len(s.Hand[con]) {
			return s.Hand[con][seq]
		}
	case LocGrave:
		if seq >= 0 && seq < len(s.Grave[con]) {
			return s.Grave[con][seq]
		}
	case LocRemoved:
		if seq >= 0 && seq < len(s.Removed[con]) {
			return s.Removed[con][seq]
		}
	case LocExtra:
		if seq >= 0 && seq < len(s.Extra[con]) {
			return s.Extra[con][seq]
		}
	}
	return nil
}

func (s *DuelState) removeFrom(con int, loc uint32, seq int) *FieldCard {
	if con < 0 || con > 1 || loc == 0 {
		return nil
	}
	switch loc {
	case LocDeck:
		if s.DeckCount[con] > 0 {
			s.DeckCount[con]--
		}
		return nil
	case LocExtra:
		if s.ExtraCount[con] > 0 {
			s.ExtraCount[con]--
		}
		if seq >= 0 && seq < len(s.Extra[con]) {
			c := s.Extra[con][seq]
			s.Extra[con] = append(s.Extra[con][:seq], s.Extra[con][seq+1:]...)
			for i, ec := range s.Extra[con] {
				if ec != nil {
					ec.Seq = i
				}
			}
			return c
		}
		return nil
	case LocMZone:
		if seq >= 0 && seq < len(s.MZone[con]) {
			c := s.MZone[con][seq]
			s.MZone[con][seq] = nil
			return c
		}
	case LocSZone:
		if seq >= 0 && seq < len(s.SZone[con]) {
			c := s.SZone[con][seq]
			s.SZone[con][seq] = nil
			return c
		}
	case LocHand:
		if seq >= 0 && seq < len(s.Hand[con]) {
			c := s.Hand[con][seq]
			s.Hand[con] = append(s.Hand[con][:seq], s.Hand[con][seq+1:]...)
			for i, hc := range s.Hand[con] {
				if hc != nil {
					hc.Seq = i
				}
			}
			return c
		}
	case LocGrave:
		if seq >= 0 && seq < len(s.Grave[con]) {
			c := s.Grave[con][seq]
			s.Grave[con] = append(s.Grave[con][:seq], s.Grave[con][seq+1:]...)
			for i, gc := range s.Grave[con] {
				if gc != nil {
					gc.Seq = i
				}
			}
			return c
		}
	case LocRemoved:
		if seq >= 0 && seq < len(s.Removed[con]) {
			c := s.Removed[con][seq]
			s.Removed[con] = append(s.Removed[con][:seq], s.Removed[con][seq+1:]...)
			for i, rc := range s.Removed[con] {
				if rc != nil {
					rc.Seq = i
				}
			}
			return c
		}
	}
	return nil
}

func (s *DuelState) placeAt(con int, loc uint32, seq int, card *FieldCard) {
	if con < 0 || con > 1 || card == nil || loc == 0 {
		return
	}
	switch loc {
	case LocDeck:
		s.DeckCount[con]++
	case LocExtra:
		s.ExtraCount[con]++
		s.Extra[con] = append(s.Extra[con], card)
	case LocMZone:
		if seq >= 0 && seq < len(s.MZone[con]) {
			s.MZone[con][seq] = card
		}
	case LocSZone:
		if seq >= 0 && seq < len(s.SZone[con]) {
			s.SZone[con][seq] = card
		}
	case LocHand:
		card.Seq = len(s.Hand[con])
		s.Hand[con] = append(s.Hand[con], card)
	case LocGrave:
		card.Seq = len(s.Grave[con])
		s.Grave[con] = append(s.Grave[con], card)
	case LocRemoved:
		card.Seq = len(s.Removed[con])
		s.Removed[con] = append(s.Removed[con], card)
	}
}

func (s *DuelState) getOverlayHost(con int, baseLoc uint32, seq int) *FieldCard {
	if con < 0 || con > 1 || seq < 0 {
		return nil
	}
	if baseLoc == LocSZone {
		if seq < len(s.SZone[con]) {
			return s.SZone[con][seq]
		}
		return nil
	}
	if seq < len(s.MZone[con]) {
		return s.MZone[con][seq]
	}
	return nil
}

func (s *DuelState) attachOverlay(con int, baseLoc uint32, seq int, code uint32) {
	host := s.getOverlayHost(con, baseLoc, seq)
	if host == nil {
		return
	}
	host.Overlays = append(host.Overlays, code)
}

func (s *DuelState) detachOverlay(con int, baseLoc uint32, seq int, overlaySeq int, code uint32) *FieldCard {
	host := s.getOverlayHost(con, baseLoc, seq)
	if host == nil || len(host.Overlays) == 0 {
		return &FieldCard{Code: code}
	}
	idx := overlaySeq
	if idx < 0 || idx >= len(host.Overlays) {
		idx = len(host.Overlays) - 1
		if code != 0 {
			for i, ov := range host.Overlays {
				if ov == code {
					idx = i
					break
				}
			}
		}
	}
	removedCode := host.Overlays[idx]
	host.Overlays = append(host.Overlays[:idx], host.Overlays[idx+1:]...)
	if code == 0 {
		code = removedCode
	}
	return &FieldCard{Code: code}
}

func formatAttribMask(mask uint64) string {
	names := []struct {
		bit  uint64
		name string
	}{
		{0x01, "EARTH"}, {0x02, "WATER"}, {0x04, "FIRE"},
		{0x08, "WIND"}, {0x10, "LIGHT"}, {0x20, "DARK"}, {0x40, "DIVINE"},
	}
	var out []string
	for _, a := range names {
		if mask&a.bit != 0 {
			out = append(out, a.name)
		}
	}
	return strings.Join(out, " / ")
}

func formatRaceMask(mask uint64) string {
	races := []string{
		"Warrior", "Spellcaster", "Fairy", "Fiend", "Zombie", "Machine",
		"Aqua", "Pyro", "Rock", "Winged Beast", "Plant", "Insect",
		"Thunder", "Dragon", "Beast", "Beast-Warrior", "Dinosaur", "Fish",
		"Sea Serpent", "Reptile", "Psychic", "Divine-Beast", "Creator God",
		"Wyrm", "Cyberse", "Illusion",
	}
	var out []string
	for i, name := range races {
		if mask&(uint64(1)<<uint(i)) != 0 {
			out = append(out, name)
		}
	}
	return strings.Join(out, " / ")
}

func isValidClassicChainLoc(loc uint8) bool {
	base := loc &^ uint8(LocOverlay)
	return base != 0 && base <= uint8(LocExtra) && (base&(base-1)) == 0
}

// parseCompatSelectChain decodes classic YGOPro / SrvPro MSG_SELECT_CHAIN across all wire variants:
//   - Layout 1 (standard upstream Fluorohydride / YGOPro 233 / KoishiPro): 11B header [pid, cnt, spe, h0, h1] + cnt*(14B or 15B)
//   - Layout 2 (SrvPro 0x1351/0x1361 fork): 12B header [pid, spe, forced, h0, h1, cnt] + cnt*(12B/13B/14B/15B)
//   - Layout 3 (legacy pre-2020 Fluorohydride): 12B header [pid, cnt, spe, forced, h0, h1] + cnt*(12B/13B/14B/15B)
func (s *DuelState) parseCompatSelectChain(body []byte) (Prompt, int) {
	rp := 0
	if len(body) > 0 {
		rp = int(body[0])
	}
	makePrompt := func(speCount uint8, forced bool, cards []CardChoice) Prompt {
		return Prompt{
			Kind:       PromptSelectChain,
			Player:     rp,
			Title:      "Activate a card effect in Chain?",
			Cancelable: !forced,
			Forced:     forced,
			SpeCount:   speCount,
			Cards:      cards,
		}
	}
	if len(body) < 11 {
		return makePrompt(0, false, nil), rp
	}

	parseEntries := func(entries []byte, cnt int, entrySize int, headerForced bool) ([]CardChoice, bool, bool) {
		r := &byteReader{b: entries}
		cards := make([]CardChoice, 0, cnt)
		forcedAny := headerForced
		for i := 0; i < cnt; i++ {
			var clientMode uint8
			switch entrySize {
			case 12:
				// Legacy 12B: code(4), loc(4), desc(4)
			case 13:
				// Classic 13B: flag(1), code(4), loc(4), desc(4)
				clientMode = r.u8()
			case 14, 15:
				// Standard Fluorohydride 14B/15B: flag(1), forced(1), code(4), loc(4), desc(4)[, mode(1)]
				clientMode = r.u8()
				f := r.u8()
				if f > 1 {
					return nil, false, false
				}
				if f != 0 {
					forcedAny = true
				}
			default:
				return nil, false, false
			}
			code := r.u32()
			wl := r.readLoc(true)
			if wl.con > 1 || !isValidClassicChainLoc(wl.loc) {
				return nil, false, false
			}
			desc := r.desc(true)
			if entrySize == 15 {
				if mode := r.u8(); mode != 0 {
					clientMode = mode
				}
			}
			cards = append(cards, CardChoice{
				Index:      i,
				Code:       code,
				Con:        s.mapPlayer(wl.con),
				Loc:        uint32(wl.loc),
				Seq:        int(wl.seq),
				Pos:        wl.pos,
				Desc:       desc,
				DescText:   s.ResolveDescForCard(code, desc),
				ClientMode: clientMode,
			})
		}
		return cards, forcedAny, true
	}

	// 1. Standard upstream Fluorohydride / ygopro-core / YGOPro 233 SrvPro:
	//    [u8 pid][u8 cnt][u8 spe][u32 h0][u32 h1] (11 bytes) + cnt * (14 or 15 bytes)
	{
		cnt := int(body[1])
		spe := body[2]
		rem := len(body) - 11
		if cnt == 0 && rem == 0 {
			return makePrompt(spe, false, nil), rp
		}
		if cnt > 0 && (rem == cnt*14 || rem == cnt*15) {
			if cards, forcedAny, ok := parseEntries(body[11:], cnt, rem/cnt, false); ok {
				return makePrompt(spe, forcedAny, cards), rp
			}
		}
	}

	// 2. 12-byte header layout B (SrvPro 0x1351/0x1361 fork):
	//    [u8 pid][u8 spe][u8 forced][u32 h0][u32 h1][u8 cnt] (12 bytes) + cnt * (12/13/14/15 bytes)
	if len(body) >= 12 && body[2] <= 1 {
		spe := body[1]
		forced := body[2] != 0
		cnt := int(body[11])
		rem := len(body) - 12
		if cnt == 0 && rem == 0 {
			return makePrompt(spe, forced, nil), rp
		}
		if cnt > 0 && (rem == cnt*12 || rem == cnt*13 || rem == cnt*14 || rem == cnt*15) {
			if cards, forcedAny, ok := parseEntries(body[12:], cnt, rem/cnt, forced); ok {
				return makePrompt(spe, forcedAny, cards), rp
			}
		}
	}

	// 3. 12-byte legacy pre-2020 Fluorohydride header:
	//    [u8 pid][u8 cnt][u8 spe][u8 forced][u32 h0][u32 h1] (12 bytes) + cnt * (12/13/14/15 bytes)
	if len(body) >= 12 && body[3] <= 1 {
		cnt := int(body[1])
		spe := body[2]
		forced := body[3] != 0
		rem := len(body) - 12
		if cnt == 0 && rem == 0 {
			return makePrompt(spe, forced, nil), rp
		}
		if cnt > 0 && (rem == cnt*12 || rem == cnt*13 || rem == cnt*14 || rem == cnt*15) {
			if cards, forcedAny, ok := parseEntries(body[12:], cnt, rem/cnt, forced); ok {
				return makePrompt(spe, forcedAny, cards), rp
			}
		}
	}

	return makePrompt(0, false, nil), rp
}
