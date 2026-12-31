package duel

import (
	"encoding/binary"
	"fmt"
	"math"

	"edopromod/mygo-client/internal/data"
)

// SPRTStatus represents the sequential hypothesis test decision state.
type SPRTStatus string

const (
	SPRTContinue SPRTStatus = "CONTINUE"
	SPRTAcceptH1 SPRTStatus = "H1_ACCEPTED"
	SPRTAcceptH0 SPRTStatus = "H0_ACCEPTED"
)

// Pentanomial bin indices for a Duplicate-Deal CRN pair (two seat-swapped games on the same seed).
const (
	PentaLL = 0 // 0.00 avg score (Loss + Loss)
	PentaLD = 1 // 0.25 avg score (Loss + Draw)
	PentaWL = 2 // 0.50 avg score (Win + Loss or Draw + Draw)
	PentaWD = 3 // 0.75 avg score (Win + Draw)
	PentaWW = 4 // 1.00 avg score (Win + Win)
)

var pentaPairScores = [5]float64{0.0, 0.25, 0.5, 0.75, 1.0}

// PentanomialCounts holds pair counts for (LL, LD, WL/DD, WD, WW).
type PentanomialCounts [5]int

// Total returns the total number of completed Duplicate-Deal pairs.
func (p PentanomialCounts) Total() int {
	return p[0] + p[1] + p[2] + p[3] + p[4]
}

// WinRate returns the empirical per-game expected score in [0, 1].
func (p PentanomialCounts) WinRate() float64 {
	n := p.Total()
	if n <= 0 {
		return 0.5
	}
	sum := 0.0
	for i, c := range p {
		sum += pentaPairScores[i] * float64(c)
	}
	return sum / float64(n)
}

// SPRTConfig configures a Pentanomial Generalized SPRT (Stockfish Fishtest standard).
type SPRTConfig struct {
	Elo0          float64 // Null hypothesis Elo (default 0.0)
	Elo1          float64 // Alternative hypothesis Elo (default 20.0)
	Alpha         float64 // Type-I error probability (default 0.05)
	Beta          float64 // Type-II error probability (default 0.05)
	MinPairs      int     // Minimum pairs before stopping when BlockSize == 1 (default 10)
	BlockSize     int     // Group-sequential block size in pairs (default 1)
	MinBlocks     int     // Minimum completed blocks before stopping (default 1)
	BoundOverride float64 // Optional >0 symmetric override for +/- LLR bounds
}

// DefaultSPRTConfig returns standard Fishtest-style Pentanomial GSPRT parameters.
func DefaultSPRTConfig() SPRTConfig {
	return SPRTConfig{
		Elo0:      0.0,
		Elo1:      20.0,
		Alpha:     0.05,
		Beta:      0.05,
		MinPairs:  10,
		BlockSize: 1,
		MinBlocks: 1,
	}
}

func (c SPRTConfig) withDefaults() SPRTConfig {
	if c.Elo0 == 0 && c.Elo1 == 0 {
		c.Elo1 = 20.0
	}
	if c.Alpha == 0 {
		c.Alpha = 0.05
	}
	if c.Beta == 0 {
		c.Beta = 0.05
	}
	if c.MinPairs == 0 {
		c.MinPairs = 10
	}
	if c.BlockSize == 0 {
		c.BlockSize = 1
	}
	if c.MinBlocks == 0 {
		c.MinBlocks = 1
	}
	return c
}

// Validate checks SPRTConfig invariants.
func (c SPRTConfig) Validate() error {
	if c.Elo1 <= c.Elo0 {
		return fmt.Errorf("elo1 (%.2f) must be strictly greater than elo0 (%.2f)", c.Elo1, c.Elo0)
	}
	if !(c.Alpha > 0 && c.Alpha < 0.5 && c.Beta > 0 && c.Beta < 0.5) {
		return fmt.Errorf("alpha (%.4f) and beta (%.4f) must be in (0, 0.5)", c.Alpha, c.Beta)
	}
	if c.MinPairs < 1 {
		return fmt.Errorf("min_pairs (%d) must be >= 1", c.MinPairs)
	}
	if c.BlockSize < 1 {
		return fmt.Errorf("block_size (%d) must be >= 1", c.BlockSize)
	}
	if c.MinBlocks < 1 {
		return fmt.Errorf("min_blocks (%d) must be >= 1", c.MinBlocks)
	}
	if c.BoundOverride < 0 {
		return fmt.Errorf("bound_override (%.4f) must be >= 0", c.BoundOverride)
	}
	return nil
}

// LowerBound returns the H0 acceptance LLR threshold.
func (c SPRTConfig) LowerBound() float64 {
	if c.BoundOverride > 0 {
		return -c.BoundOverride
	}
	return math.Log(c.Beta / (1.0 - c.Alpha))
}

// UpperBound returns the H1 acceptance LLR threshold.
func (c SPRTConfig) UpperBound() float64 {
	if c.BoundOverride > 0 {
		return c.BoundOverride
	}
	return math.Log((1.0 - c.Beta) / c.Alpha)
}

// EffectiveMinBlocks returns the minimum completed blocks required before a stopping decision.
func (c SPRTConfig) EffectiveMinBlocks() int {
	if c.BlockSize > 1 {
		return c.MinBlocks
	}
	if c.MinPairs > c.MinBlocks {
		return c.MinPairs
	}
	return c.MinBlocks
}

// EloToScore converts a Logistic Elo difference to expected per-game score in (0, 1).
func EloToScore(elo float64) float64 {
	return 1.0 / (1.0 + math.Pow(10.0, -elo/400.0))
}

// ScoreToElo converts a per-game score in [0, 1] to Logistic Elo difference (clamped to avoid +/-Inf).
func ScoreToElo(score float64) float64 {
	s := score
	if s < 1e-4 {
		s = 1e-4
	} else if s > 1.0-1e-4 {
		s = 1.0 - 1e-4
	}
	return 400.0 * math.Log10(s/(1.0-s))
}

// PentanomialBin maps a Duplicate-Deal CRN pair's two game scores ({0, 0.5, 1}) to bin 0..4.
func PentanomialBin(scoreAsSeat0, scoreAsSeat1 float64) int {
	avg := 0.5 * (scoreAsSeat0 + scoreAsSeat1)
	bin := int(math.Round(avg * 4.0))
	if bin < 0 {
		return 0
	}
	if bin > 4 {
		return 4
	}
	return bin
}

// mleLogLikelihood solves Michel Van den Bergh's exact discrete MLE:
// maximize sum_k eff_k * log(q_k) subject to sum_k q_k = 1 and sum_k q_k * a_k = mu.
func mleLogLikelihood(eff [5]float64, mu float64) float64 {
	total := 0.0
	minA := 2.0
	maxA := -1.0
	for i, c := range eff {
		if c > 0 {
			total += c
			if pentaPairScores[i] < minA {
				minA = pentaPairScores[i]
			}
			if pentaPairScores[i] > maxA {
				maxA = pentaPairScores[i]
			}
		}
	}
	if total <= 0 {
		return 0.0
	}

	// Dual f(lam) = sum_k eff_k * (a_k - mu) / (1 + lam * (a_k - mu))
	// Strictly decreasing on (-1 / (maxA - mu), 1 / (mu - minA)).
	const eps = 1e-12
	lo := -1.0/(maxA-mu) + eps
	hi := 1.0/(mu-minA) - eps
	for iter := 0; iter < 64; iter++ {
		mid := 0.5 * (lo + hi)
		acc := 0.0
		for i, c := range eff {
			if c > 0 {
				d := pentaPairScores[i] - mu
				acc += c * d / (1.0 + mid*d)
			}
		}
		if acc > 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	lam := 0.5 * (lo + hi)

	ll := 0.0
	for i, c := range eff {
		if c > 0 {
			qk := (c / total) / (1.0 + lam*(pentaPairScores[i]-mu))
			if qk < 1e-300 {
				qk = 1e-300
			}
			ll += c * math.Log(qk)
		}
	}
	return ll
}

// ComputePentanomialLLR computes the exact Pentanomial GSPRT log-likelihood ratio
// for (LL, LD, WL/DD, WD, WW) under H0: elo0 vs H1: elo1.
func ComputePentanomialLLR(penta PentanomialCounts, elo0, elo1 float64) float64 {
	if penta.Total() <= 0 {
		return 0.0
	}
	mu0 := EloToScore(elo0)
	mu1 := EloToScore(elo1)
	minMu := math.Min(mu0, mu1)
	maxMu := math.Max(mu0, mu1)

	var counts [5]float64
	minActive := 2.0
	maxActive := -1.0
	hasActive := false
	for i, c := range penta {
		counts[i] = float64(c)
		if c > 0 {
			hasActive = true
			if pentaPairScores[i] < minActive {
				minActive = pentaPairScores[i]
			}
			if pentaPairScores[i] > maxActive {
				maxActive = pentaPairScores[i]
			}
		}
	}

	// Apply identical Jeffreys +0.5 smoothing to BOTH hypotheses only when empirical support
	// does not strictly bracket [min(mu0, mu1), max(mu0, mu1)].
	eff := counts
	if !hasActive || minActive >= minMu || maxActive <= maxMu {
		for i := range eff {
			eff[i] += 0.5
		}
	}
	return mleLogLikelihood(eff, mu1) - mleLogLikelihood(eff, mu0)
}

func mcnemarExactTwoSided(b, c int) float64 {
	n := b + c
	if n <= 0 {
		return 1.0
	}
	k := b
	if c < k {
		k = c
	}
	lgN, _ := math.Lgamma(float64(n + 1))
	nLn2 := float64(n) * math.Ln2
	tail := 0.0
	for i := 0; i <= k; i++ {
		lgI, _ := math.Lgamma(float64(i + 1))
		lgNI, _ := math.Lgamma(float64(n - i + 1))
		tail += math.Exp(lgN - lgI - lgNI - nLn2)
	}
	p := 2.0 * tail
	if p > 1.0 {
		return 1.0
	}
	return p
}

// SPRTResult captures a snapshot of Pentanomial GSPRT statistics and diagnostics.
type SPRTResult struct {
	Pairs           int               `json:"pairs"`
	Games           int               `json:"games"`
	Pentanomial     PentanomialCounts `json:"pentanomial"`
	WinRate         float64           `json:"win_rate"`
	Elo             float64           `json:"elo"`
	EloCILow        float64           `json:"elo_ci_low"`
	EloCIHigh       float64           `json:"elo_ci_high"`
	LLR             float64           `json:"llr"`
	LowerBound      float64           `json:"lower_bound"`
	UpperBound      float64           `json:"upper_bound"`
	Status          SPRTStatus        `json:"status"`
	CompletedBlocks int               `json:"completed_blocks"`
	BlockSize       int               `json:"block_size"`
	OverrunPairs    int               `json:"overrun_pairs"`
	Seat0OnlyWins   int               `json:"seat0_only_wins"`
	Seat1OnlyWins   int               `json:"seat1_only_wins"`
	McNemarPValue   float64           `json:"mcnemar_p_value"`
}

// FormatLine formats a compact Stockfish-style SPRT summary line.
func (r SPRTResult) FormatLine(elo0, elo1 float64) string {
	return fmt.Sprintf(
		"SPRT[%.1f, %.1f] %s | pairs=%d games=%d penta=[%d,%d,%d,%d,%d] wr=%.2f%% elo=%+.1f [%.1f, %.1f] LLR=%.3f [%.3f, %.3f]",
		elo0, elo1, r.Status, r.Pairs, r.Games,
		r.Pentanomial[0], r.Pentanomial[1], r.Pentanomial[2], r.Pentanomial[3], r.Pentanomial[4],
		r.WinRate*100.0, r.Elo, r.EloCILow, r.EloCIHigh, r.LLR, r.LowerBound, r.UpperBound,
	)
}

// PentanomialSPRT tracks Duplicate-Deal CRN pairs and evaluates exact Pentanomial GSPRT stopping.
type PentanomialSPRT struct {
	cfg           SPRTConfig
	counts        PentanomialCounts
	pairs         int
	seat0OnlyWins int
	seat1OnlyWins int
	frozen        *SPRTResult
	overrunPairs  int
}

// NewPentanomialSPRT constructs a validated Pentanomial GSPRT tracker.
func NewPentanomialSPRT(cfg SPRTConfig) (*PentanomialSPRT, error) {
	cfg = cfg.withDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &PentanomialSPRT{cfg: cfg}, nil
}

// RecordPair records a single Duplicate-Deal CRN pair from Candidate's perspective:
// scoreAsSeat0 is Candidate's score in Game 1 (Candidate=Seat 0),
// scoreAsSeat1 is Candidate's score in Game 2 (Candidate=Seat 1, identical RNG seed).
func (s *PentanomialSPRT) RecordPair(scoreAsSeat0, scoreAsSeat1 float64) SPRTResult {
	if s.frozen != nil {
		s.overrunPairs++
		res := *s.frozen
		res.OverrunPairs = s.overrunPairs
		return res
	}

	bin := PentanomialBin(scoreAsSeat0, scoreAsSeat1)
	s.counts[bin]++
	s.pairs++

	// Track discordant split pairs for seat-order (going-first) asymmetry diagnostics.
	if scoreAsSeat0 > scoreAsSeat1 {
		s.seat0OnlyWins++
	} else if scoreAsSeat1 > scoreAsSeat0 {
		s.seat1OnlyWins++
	}

	snap := s.computeSnapshot(SPRTContinue)
	completedBlocks := s.pairs / s.cfg.BlockSize
	onBlockBoundary := s.pairs%s.cfg.BlockSize == 0
	if onBlockBoundary && completedBlocks >= s.cfg.EffectiveMinBlocks() {
		if snap.LLR >= s.cfg.UpperBound() {
			snap.Status = SPRTAcceptH1
			frozen := snap
			s.frozen = &frozen
		} else if snap.LLR <= s.cfg.LowerBound() {
			snap.Status = SPRTAcceptH0
			frozen := snap
			s.frozen = &frozen
		}
	}
	return snap
}

// Result returns the current (or frozen stopping) SPRT snapshot.
func (s *PentanomialSPRT) Result() SPRTResult {
	if s.frozen != nil {
		res := *s.frozen
		res.OverrunPairs = s.overrunPairs
		return res
	}
	return s.computeSnapshot(SPRTContinue)
}

func (s *PentanomialSPRT) computeSnapshot(status SPRTStatus) SPRTResult {
	n := s.pairs
	loBound := s.cfg.LowerBound()
	hiBound := s.cfg.UpperBound()
	completedBlocks := n / s.cfg.BlockSize
	if n == 0 {
		return SPRTResult{
			Pentanomial:     s.counts,
			WinRate:         0.5,
			Elo:             0.0,
			EloCILow:        -999.0,
			EloCIHigh:       999.0,
			LLR:             0.0,
			LowerBound:      loBound,
			UpperBound:      hiBound,
			Status:          status,
			CompletedBlocks: 0,
			BlockSize:       s.cfg.BlockSize,
			McNemarPValue:   1.0,
		}
	}
	mean := s.counts.WinRate()
	varSum := 0.0
	for i, c := range s.counts {
		d := pentaPairScores[i] - mean
		varSum += d * d * float64(c)
	}
	variance := varSum / float64(n)
	se := math.Sqrt(math.Max(1e-12, variance) / float64(n))
	wrLo := math.Max(1e-4, mean-1.96*se)
	wrHi := math.Min(1.0-1e-4, mean+1.96*se)
	llr := ComputePentanomialLLR(s.counts, s.cfg.Elo0, s.cfg.Elo1)
	return SPRTResult{
		Pairs:           n,
		Games:           n * 2,
		Pentanomial:     s.counts,
		WinRate:         mean,
		Elo:             ScoreToElo(mean),
		EloCILow:        ScoreToElo(wrLo),
		EloCIHigh:       ScoreToElo(wrHi),
		LLR:             llr,
		LowerBound:      loBound,
		UpperBound:      hiBound,
		Status:          status,
		CompletedBlocks: completedBlocks,
		BlockSize:       s.cfg.BlockSize,
		OverrunPairs:    s.overrunPairs,
		Seat0OnlyWins:   s.seat0OnlyWins,
		Seat1OnlyWins:   s.seat1OnlyWins,
		McNemarPValue:   mcnemarExactTwoSided(s.seat0OnlyWins, s.seat1OnlyWins),
	}
}

// BotPolicy decides an ocgcore response byte slice for st.ActivePrompt.
type BotPolicy func(st *DuelState, loopStep int) []byte

// DefaultBotPolicy uses EDOProMod's built-in AutoPilot / AI decision engine.
func DefaultBotPolicy(st *DuelState, loopStep int) []byte {
	return computeBotResponse(st, loopStep)
}

// PassDummyPolicy immediately ends phases and declines optional prompts (useful as a baseline/control).
func PassDummyPolicy(st *DuelState, _ int) []byte {
	return computePassDummyResponse(st)
}

// HeadlessGameConfig configures a single deterministic headless duel on Fluorohydride YGOProCore.
type HeadlessGameConfig struct {
	Root      string
	DB        *data.CardDB
	Core      *YGOProCore
	Deck0     *data.Deck
	Deck1     *data.Deck
	Policy0   BotPolicy
	Policy1   BotPolicy
	Seed      [4]uint64
	Flags     uint64
	StartLP   uint32
	StartHand uint32
	DrawCount uint32
	MaxSteps  int
	MaxTurns  int
}

// HeadlessGameResult summarizes the outcome of a headless native duel.
type HeadlessGameResult struct {
	Winner   int    // 0=Seat0, 1=Seat1, 2=Draw/Timeout
	Turns    int
	Steps    int
	FinalLP  [2]int
	TimedOut bool
	Err      error
}

func safeCallBotPolicy(policy BotPolicy, st *DuelState, loopStep int) (resp []byte, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	return policy(st, loopStep), false
}

func fallbackRetryResponse(st *DuelState) []byte {
	var b [4]byte
	switch st.ActivePrompt.Kind {
	case PromptIdleCmd:
		binary.LittleEndian.PutUint32(b[:], 7) // End Phase
		return b[:]
	case PromptBattleCmd:
		binary.LittleEndian.PutUint32(b[:], 3) // End Phase
		return b[:]
	case PromptSelectChain:
		binary.LittleEndian.PutUint32(b[:], ^uint32(0)) // Decline
		return b[:]
	case PromptSelectYesNo, PromptSelectEffectYN:
		return b[:] // 0 = No
	case PromptSelectUnselect:
		return encodeUnselectResponse(0, true, st.CompatMode)
	default:
		return computeBotResponse(st, 100)
	}
}

// RunHeadlessDuel executes one deterministic seeded duel directly on Fluorohydride ygopro-core.
func RunHeadlessDuel(cfg HeadlessGameConfig) HeadlessGameResult {
	if cfg.Core == nil {
		return HeadlessGameResult{Winner: 2, Err: fmt.Errorf("headless duel: nil YGOProCore")}
	}
	if cfg.Deck0 == nil || cfg.Deck1 == nil {
		return HeadlessGameResult{Winner: 2, Err: fmt.Errorf("headless duel: nil deck")}
	}
	policy0 := cfg.Policy0
	if policy0 == nil {
		policy0 = DefaultBotPolicy
	}
	policy1 := cfg.Policy1
	if policy1 == nil {
		policy1 = DefaultBotPolicy
	}
	flags := cfg.Flags
	if flags == 0 {
		flags = DUEL_MODE_MR5
	}
	startLP := cfg.StartLP
	if startLP == 0 {
		startLP = 8000
	}
	startHand := cfg.StartHand
	if startHand == 0 {
		startHand = 5
	}
	drawCount := cfg.DrawCount
	if drawCount == 0 {
		drawCount = 1
	}
	maxSteps := cfg.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 4000
	}
	maxTurns := cfg.MaxTurns
	if maxTurns <= 0 {
		maxTurns = 60
	}

	var seeds [ygoSeedCount]uint32
	for i := 0; i < 4; i++ {
		seeds[2*i] = uint32(cfg.Seed[i])
		seeds[2*i+1] = uint32(cfg.Seed[i] >> 32)
	}
	nd, err := cfg.Core.NewDuelWithSeeds(cfg.Root, cfg.DB, seeds, ygoDuelOptionsFromFlags(flags), startLP, startHand, drawCount, nil)
	if err != nil {
		return HeadlessGameResult{Winner: 2, Err: err}
	}
	defer nd.Close()

	nd.AddDeck(0, cfg.Deck0)
	nd.AddDeck(1, cfg.Deck1)
	nd.Start()

	st := NewDuelState(cfg.DB, "Headless CRN", "Seat0", "Seat1", int(startLP))
	st.LocalPlayer = 0
	st.CompatMode = true
	st.RevealAll = true

	retryStreak := 0
	turnStep := 0
	lastTurn := 0

	for step := 0; step < maxSteps; step++ {
		status := nd.Process()
		pkts := nd.PopMessages()
		hasPrompt := false
		sawRetry := false
		for _, m := range pkts {
			if m.Type == MsgRetry {
				sawRetry = true
			}
			isPrompt, _ := st.ApplyMessage(m.Type, m.Data, true)
			if isPrompt {
				hasPrompt = true
			}
		}

		if st.Turn != lastTurn {
			lastTurn = st.Turn
			turnStep = 0
		}

		if status == OCG_DUEL_STATUS_END || st.Winner >= 0 {
			w := st.Winner
			if w < 0 || w > 2 {
				w = 2
			}
			return HeadlessGameResult{
				Winner:  w,
				Turns:   st.Turn,
				Steps:   step + 1,
				FinalLP: st.LP,
			}
		}

		if st.Turn > maxTurns {
			return HeadlessGameResult{
				Winner:   2,
				Turns:    st.Turn,
				Steps:    step + 1,
				FinalLP:  st.LP,
				TimedOut: true,
			}
		}

		if status == OCG_DUEL_STATUS_AWAITING {
			if !hasPrompt && !sawRetry {
				nd.SetResponseInt(0)
				continue
			}
			if sawRetry {
				retryStreak++
			} else {
				retryStreak = 0
			}
			st.LastPrompt = st.ActivePrompt
			nd.SyncFromCore(st)
			var resp []byte
			if retryStreak >= 3 {
				resp = fallbackRetryResponse(st)
			} else {
				pol := policy0
				if st.ActivePrompt.Player == 1 {
					pol = policy1
				}
				var panicked bool
				resp, panicked = safeCallBotPolicy(pol, st, turnStep)
				if panicked {
					resp = fallbackRetryResponse(st)
				}
			}
			st.ActivePrompt = Prompt{Kind: PromptNone}
			turnStep++
			nd.SetResponse(resp)
		}
	}

	return HeadlessGameResult{
		Winner:   2,
		Turns:    st.Turn,
		Steps:    maxSteps,
		FinalLP:  st.LP,
		TimedOut: true,
	}
}

// DuplicateDealPairConfig configures one Common-Random-Numbers seat-swapped pair.
type DuplicateDealPairConfig struct {
	Root      string
	DB        *data.CardDB
	Core      *YGOProCore
	DeckA     *data.Deck // Candidate deck
	DeckB     *data.Deck // Baseline deck (defaults to DeckA if nil for pure policy A/B)
	PolicyA   BotPolicy  // Candidate policy
	PolicyB   BotPolicy  // Baseline policy
	Seed      [4]uint64  // Identical seed shared by both seat-swapped games
	Flags     uint64
	StartLP   uint32
	StartHand uint32
	DrawCount uint32
	MaxSteps  int
	MaxTurns  int
}

// DuplicateDealPairResult stores both seat-swapped games and Candidate's pentanomial outcome.
type DuplicateDealPairResult struct {
	Seed         [4]uint64
	Game1        HeadlessGameResult // Candidate = Seat 0, Baseline = Seat 1
	Game2        HeadlessGameResult // Baseline = Seat 0, Candidate = Seat 1
	ScoreAsSeat0 float64            // Candidate score in Game 1: 1.0 win, 0.5 draw, 0.0 loss
	ScoreAsSeat1 float64            // Candidate score in Game 2: 1.0 win, 0.5 draw, 0.0 loss
	Bin          int                // Pentanomial bin 0..4 (LL, LD, WL/DD, WD, WW)
}

func seatScore(winner int, mySeat int) float64 {
	if winner == mySeat {
		return 1.0
	}
	if winner == 1-mySeat {
		return 0.0
	}
	return 0.5
}

// RunDuplicateDealPair plays two games with identical decks & RNG seed, swapping Seat 0 and Seat 1.
func RunDuplicateDealPair(cfg DuplicateDealPairConfig) DuplicateDealPairResult {
	deckB := cfg.DeckB
	if deckB == nil {
		deckB = cfg.DeckA
	}
	g1 := RunHeadlessDuel(HeadlessGameConfig{
		Root:      cfg.Root,
		DB:        cfg.DB,
		Core:      cfg.Core,
		Deck0:     cfg.DeckA,
		Deck1:     deckB,
		Policy0:   cfg.PolicyA,
		Policy1:   cfg.PolicyB,
		Seed:      cfg.Seed,
		Flags:     cfg.Flags,
		StartLP:   cfg.StartLP,
		StartHand: cfg.StartHand,
		DrawCount: cfg.DrawCount,
		MaxSteps:  cfg.MaxSteps,
		MaxTurns:  cfg.MaxTurns,
	})
	g2 := RunHeadlessDuel(HeadlessGameConfig{
		Root:      cfg.Root,
		DB:        cfg.DB,
		Core:      cfg.Core,
		Deck0:     deckB,
		Deck1:     cfg.DeckA,
		Policy0:   cfg.PolicyB,
		Policy1:   cfg.PolicyA,
		Seed:      cfg.Seed,
		Flags:     cfg.Flags,
		StartLP:   cfg.StartLP,
		StartHand: cfg.StartHand,
		DrawCount: cfg.DrawCount,
		MaxSteps:  cfg.MaxSteps,
		MaxTurns:  cfg.MaxTurns,
	})
	s0 := seatScore(g1.Winner, 0)
	s1 := seatScore(g2.Winner, 1)
	return DuplicateDealPairResult{
		Seed:         cfg.Seed,
		Game1:        g1,
		Game2:        g2,
		ScoreAsSeat0: s0,
		ScoreAsSeat1: s1,
		Bin:          PentanomialBin(s0, s1),
	}
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// DeriveCRNPairSeed deterministically generates a 256-bit ocgcore seed for a given pair index.
func DeriveCRNPairSeed(baseSeed uint64, pairIdx int) [4]uint64 {
	s := baseSeed ^ uint64(pairIdx+1)*0x9e3779b97f4a7c15
	var out [4]uint64
	for i := 0; i < 4; i++ {
		s = splitMix64(s + uint64(i+1))
		if s == 0 {
			s = uint64(i + 1337)
		}
		out[i] = s
	}
	return out
}

// SPRTMatchConfig configures an end-to-end Duplicate-Deal CRN Pentanomial GSPRT A/B match.
type SPRTMatchConfig struct {
	Root      string
	DB        *data.CardDB
	Core      *YGOProCore
	DeckA     *data.Deck
	DeckB     *data.Deck
	PolicyA   BotPolicy
	PolicyB   BotPolicy
	SPRT      SPRTConfig
	BaseSeed  uint64
	MaxPairs  int
	Flags     uint64
	StartLP   uint32
	StartHand uint32
	DrawCount uint32
	MaxSteps  int
	MaxTurns  int
	OnPair    func(pairIdx int, pair DuplicateDealPairResult, snap SPRTResult)
}

// SPRTMatchResult summarizes a completed or early-stopped Duplicate-Deal CRN GSPRT match.
type SPRTMatchResult struct {
	SPRT  SPRTResult
	Pairs []DuplicateDealPairResult
}

// RunSPRTMatch runs Duplicate-Deal CRN pairs until Pentanomial GSPRT decides H1/H0 or MaxPairs is reached.
func RunSPRTMatch(cfg SPRTMatchConfig) (SPRTMatchResult, error) {
	tracker, err := NewPentanomialSPRT(cfg.SPRT)
	if err != nil {
		return SPRTMatchResult{}, err
	}
	maxPairs := cfg.MaxPairs
	if maxPairs <= 0 {
		maxPairs = 200
	}
	baseSeed := cfg.BaseSeed
	if baseSeed == 0 {
		baseSeed = 0x5EED2026C0DE0001
	}

	out := SPRTMatchResult{
		Pairs: make([]DuplicateDealPairResult, 0, maxPairs),
	}
	for i := 0; i < maxPairs; i++ {
		seed := DeriveCRNPairSeed(baseSeed, i)
		pair := RunDuplicateDealPair(DuplicateDealPairConfig{
			Root:      cfg.Root,
			DB:        cfg.DB,
			Core:      cfg.Core,
			DeckA:     cfg.DeckA,
			DeckB:     cfg.DeckB,
			PolicyA:   cfg.PolicyA,
			PolicyB:   cfg.PolicyB,
			Seed:      seed,
			Flags:     cfg.Flags,
			StartLP:   cfg.StartLP,
			StartHand: cfg.StartHand,
			DrawCount: cfg.DrawCount,
			MaxSteps:  cfg.MaxSteps,
			MaxTurns:  cfg.MaxTurns,
		})
		if pair.Game1.Err != nil {
			return out, fmt.Errorf("pair %d game 1: %w", i, pair.Game1.Err)
		}
		if pair.Game2.Err != nil {
			return out, fmt.Errorf("pair %d game 2: %w", i, pair.Game2.Err)
		}
		snap := tracker.RecordPair(pair.ScoreAsSeat0, pair.ScoreAsSeat1)
		out.Pairs = append(out.Pairs, pair)
		out.SPRT = snap
		if cfg.OnPair != nil {
			cfg.OnPair(i, pair, snap)
		}
		if snap.Status != SPRTContinue {
			break
		}
	}
	out.SPRT = tracker.Result()
	return out, nil
}
