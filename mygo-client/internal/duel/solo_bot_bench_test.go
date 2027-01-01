package duel

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
)

func TestSyncSidecarDataToConfigSyncsEvalGBDT(t *testing.T) {
	root := t.TempDir()
	sidecarData := filepath.Join(root, "sidecars", "edopbot", "data")
	cfgDir := filepath.Join(root, "config")
	if err := os.MkdirAll(sidecarData, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"trees":[{"nodes":[]}]}`
	if err := os.WriteFile(filepath.Join(sidecarData, "eval_gbdt.json"), []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
	SyncSidecarDataToConfig(EdopbotPaths{
		BotExe:  filepath.Join(root, "sidecars", "edopbot", "edopbot.exe"),
		IndexDB: filepath.Join(cfgDir, "card_index_ygopro.db"),
	})
	got, err := os.ReadFile(filepath.Join(cfgDir, "eval_gbdt.json"))
	if err != nil {
		t.Fatalf("expected eval_gbdt.json synced to config/: %v", err)
	}
	if string(got) != want {
		t.Fatalf("synced eval_gbdt.json = %q, want %q", string(got), want)
	}
}

func TestBuildEdopbotArgsTraceAndReplayFlags(t *testing.T) {
	args := BuildEdopbotArgs("127.0.0.1", 7911, "pw", BotBridgeConfig{
		Core:        CoreYGOPro,
		BotDeckPath: "deck/Test.ydk",
		ThinkMs:     400,
		TraceDir:    "traces/solo400",
		ReplayDir:   "replays/solo400",
		Verbose:     true,
	}, EdopbotPaths{})
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-think 400ms",
		"-trace-dir traces/solo400",
		"-replay-dir replays/solo400",
		"-verbose",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args %q", want, joined)
		}
	}

	// Env var fallback when TraceDir is omitted.
	t.Setenv("EDOPROMOD_BOT_TRACE_DIR", "env_traces")
	envArgs := strings.Join(BuildEdopbotArgs("127.0.0.1", 7911, "pw", BotBridgeConfig{
		Core:        CoreYGOPro,
		BotDeckPath: "deck/Test.ydk",
		ThinkMs:     400,
	}, EdopbotPaths{}), " ")
	if !strings.Contains(envArgs, "-trace-dir env_traces") {
		t.Fatalf("expected env fallback -trace-dir env_traces in %q", envArgs)
	}
}

func TestComputeLatencySummaryAndSessionTelemetry(t *testing.T) {
	sum := ComputeLatencySummary([]float64{50, 100, 200, 400, 800})
	if sum.Count != 5 {
		t.Fatalf("count = %d, want 5", sum.Count)
	}
	if math.Abs(sum.MeanMs-310) > 1e-6 {
		t.Fatalf("mean = %.2f, want 310", sum.MeanMs)
	}
	if sum.P50Ms != 200 || sum.MaxMs != 800 {
		t.Fatalf("unexpected percentiles: %+v", sum)
	}

	sess := &Session{
		CoreKind:             CoreYGOPro,
		botThinkMs:           400,
		botSidecarResponses:  12,
		botFallbackResponses: 1,
		botRetryRecoveries:   0,
		botSidecarTimeouts:   0,
		botBattleOverrides:   2,
		botLatenciesMs:       []float64{120, 390, 410},
	}
	tel := sess.BotTelemetry()
	if tel.ThinkMs != 400 || tel.SidecarResponses != 12 || tel.BattleReviewOverrides != 2 || tel.Latency.P50Ms != 390 {
		t.Fatalf("unexpected telemetry: %+v", tel)
	}
}

// SoloBenchDuelResult records one live Solo duel executed through EDOProMod's full BotBridge + battle-guard stack.
type SoloBenchDuelResult struct {
	Opening       benchOpening      `json:"candidate_opening"`
	DealSeed      uint64            `json:"deal_seed"`
	Archetype     string            `json:"archetype"`
	Candidate     string            `json:"candidate,omitempty"`
	Opponent      string            `json:"opponent,omitempty"`
	Mode          string            `json:"mode"`
	Round         int               `json:"round"`
	GoFirstMode   string            `json:"go_first_mode"`
	Winner        int               `json:"winner"` // 0=candidate, 1=opponent, 2=draw, -1=incomplete
	Extensions    [2]int            `json:"extension_overrides"`
	BoardChanges  [2]int            `json:"board_overrides"`
	Breakthroughs [2]int            `json:"blocker_link_overrides"`
	BlockerSetups [2]int            `json:"blocker_setup_overrides"`
	TurnTwoDamage [2]int            `json:"turn_two_damage_taken"`
	OpeningSteps  int               `json:"planned_opening_steps"`
	OpponentTypes benchMonsterTypes `json:"opponent_special_summoning_card_types"`
	LinkMonsters  [2]map[uint32]int `json:"link_monster_special_summon_attempts"` // candidate, opponent; includes revivals
	OpponentDeck  string            `json:"opponent_deck"`
	CandidateWon  bool              `json:"candidate_won"`
	BotWon        bool              `json:"bot_won"`
	Turns         int               `json:"turns"`
	FinalLP       [2]int            `json:"final_lp"`
	WallSeconds   float64           `json:"wall_seconds"`
	Telemetry     SoloBotTelemetry  `json:"telemetry"`
	RecordedRetry int               `json:"recorded_retries"`
}

// SoloBenchArchetypeSummary aggregates paired going-first / going-second outcomes per deck.
type SoloBenchArchetypeSummary struct {
	Archetype  string     `json:"archetype"`
	Wins       int        `json:"wins"`
	Games      int        `json:"games"`
	FirstWins  int        `json:"first_wins"`
	FirstGames int        `json:"first_games"`
	SecWins    int        `json:"second_wins"`
	SecGames   int        `json:"second_games"`
	WinCI95Pct [2]float64 `json:"win_ci95_pct"`
}

// SoloBenchOpponentSummary aggregates the candidate's paired results against
// one opponent deck. First/second are relative to the candidate seat.
type SoloBenchOpponentSummary struct {
	Draws      int        `json:"draws"`
	Incomplete int        `json:"incomplete"`
	Opponent   string     `json:"opponent"`
	Wins       int        `json:"wins"`
	Games      int        `json:"games"`
	FirstWins  int        `json:"first_wins"`
	FirstGames int        `json:"first_games"`
	SecWins    int        `json:"second_wins"`
	SecGames   int        `json:"second_games"`
	WinCI95Pct [2]float64 `json:"win_ci95_pct"`
}

// SoloBenchReport captures a full live 400ms Solo benchmark run for A/B comparison across EDOPBot releases.
type SoloBenchReport struct {
	Style               string                      `json:"style,omitempty"`
	Seed                uint64                      `json:"seed"`
	BuildPool           bool                        `json:"build_pool"`
	Timestamp           string                      `json:"timestamp"`
	BotVersion          string                      `json:"bot_version"`
	Core                CoreKind                    `json:"core"`
	ThinkMs             int                         `json:"think_ms"`
	Mode                string                      `json:"mode"`
	TotalDuels          int                         `json:"total_duels"`
	Completed           int                         `json:"completed"`
	BotWins             int                         `json:"bot_wins"`
	WinRatePct          float64                     `json:"win_rate_pct"`
	WinCI95Pct          [2]float64                  `json:"win_ci95_pct"`
	BotFirstWins        int                         `json:"bot_first_wins"`
	BotFirstGames       int                         `json:"bot_first_games"`
	BotSecWins          int                         `json:"bot_second_wins"`
	BotSecGames         int                         `json:"bot_second_games"`
	CandidateWins       int                         `json:"candidate_wins"`
	CandidateWinRate    float64                     `json:"candidate_win_rate_pct"`
	CandidateWinCI95    [2]float64                  `json:"candidate_win_ci95_pct"`
	CandidateFirstWins  int                         `json:"candidate_first_wins"`
	CandidateFirstGames int                         `json:"candidate_first_games"`
	CandidateSecWins    int                         `json:"candidate_second_wins"`
	CandidateSecGames   int                         `json:"candidate_second_games"`
	TotalRetries        int                         `json:"total_retries"`
	TotalTimeouts       int                         `json:"total_timeouts"`
	TotalOverride       int                         `json:"total_battle_overrides"`
	AllLatency          BotLatencySummary           `json:"all_latency"`
	ByArchetype         []SoloBenchArchetypeSummary `json:"by_archetype,omitempty"`
	ByOpponent          []SoloBenchOpponentSummary  `json:"by_opponent,omitempty"`
	Duels               []SoloBenchDuelResult       `json:"duels"`
}

// Count what the local core observed on the candidate's first turn, including
// summons by effect. A planned action or a set card is not an activation.
type benchOpening struct {
	Hand         []uint32 `json:"initial_hand"`
	Reached      bool     `json:"reached"`
	Summons      int      `json:"summons"`
	ExtraSummons int      `json:"extra_summons"`
	Activations  int      `json:"activations"`
	Responses    int      `json:"opponent_activations"`
	Interactions int      `json:"estimated_interactions"`
}

func measureBenchOpening(db *data.CardDB, packets []RawPacket, local int, compat bool) benchOpening {
	st := NewDuelState(db, "Benchmark", "Candidate", "Opponent", 8000)
	st.SetScriptRoot(db.Root)
	st.LocalPlayer, st.CompatMode = local, compat
	var result benchOpening
	for _, pkt := range packets {
		if result.Reached && pkt.Type == MsgNewTurn {
			break
		}
		st.ApplyMessage(pkt.Type, pkt.Data, compat)
		if pkt.Type == MsgNewTurn && st.TurnPlayer == 0 {
			result.Reached = true
		}
		if !result.Reached || len(pkt.Data) < 5 {
			continue
		}
		r := byteReader{b: pkt.Data}
		switch pkt.Type {
		case MsgSummoning, MsgSpSummoning, MsgFlipSummoning:
			code := r.u32()
			if st.mapPlayer(r.u8()) == 0 {
				result.Summons++
				if card := db.Cards[code]; card != nil && card.IsExtra() {
					result.ExtraSummons++
				}
			}
		case MsgChaining:
			if len(st.ChainStack) > 0 && st.ChainStack[len(st.ChainStack)-1].Con == 0 {
				result.Activations++
			} else {
				result.Responses++
			}
		}
	}
	if result.Reached {
		result.Interactions = comboValue(st, ComboOptions{}).Interactions
	}
	return result
}

type soloBenchMatchup struct {
	CandidateLabel string
	CandidateDeck  *data.Deck
	OpponentLabel  string
	OpponentDeck   *data.Deck
}

// MSG_SPSUMMONING describes a card, not the summoning procedure. A revived
// Synchro still counts here; a hybrid card can contribute to two columns.
type benchMonsterTypes struct {
	Synchro  int `json:"synchro"`
	Xyz      int `json:"xyz"`
	Pendulum int `json:"pendulum"`
	Link     int `json:"link"`
}

func benchOpponentTypes(db *data.CardDB, packets []RawPacket, local int, compat bool) (counts benchMonsterTypes) {
	for _, pkt := range packets {
		if pkt.Type != MsgSpSummoning {
			continue
		}
		r := byteReader{b: pkt.Data}
		card := db.Cards[r.u32()]
		loc := r.readLoc(compat)
		if card == nil || int(loc.con) != 1-local || loc.pos&PosFaceDown != 0 {
			continue
		}
		if card.Type&data.TypeSynchro != 0 {
			counts.Synchro++
		}
		if card.IsXyz() {
			counts.Xyz++
		}
		if card.IsPendulum() {
			counts.Pendulum++
		}
		if card.IsLink() {
			counts.Link++
		}
	}
	return counts
}

// WilsonInterval95 returns the 95% Wilson score confidence interval (in percent),
// ported from trainmymat-combo-solver's outils/mesurer_bot.py (incertitude).
func WilsonInterval95(wins, total int) (lowPct, highPct float64) {
	if total <= 0 {
		return 0, 0
	}
	const z = 1.96
	n := float64(total)
	p := float64(wins) / n
	z2 := z * z
	denom := 1 + z2/n
	center := p + z2/(2*n)
	margin := z * math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	low := math.Max(0, 100*(center-margin)/denom)
	high := math.Min(100, 100*(center+margin)/denom)
	return math.Round(low*10) / 10, math.Round(high*10) / 10
}

// TestSoloBot400msBenchmark benchmarks EDOPBot at 400ms Standard Solo through EDOProMod's live BotBridge,
// hidden-info masking, and battle tactical review. Opt-in via EDOPROMOD_BENCH_SOLO_400MS=1.
func TestSoloBot400msBenchmark(t *testing.T) {
	if os.Getenv("EDOPROMOD_BENCH_SOLO_400MS") != "1" {
		t.Skip("set EDOPROMOD_BENCH_SOLO_400MS=1 to run the live 400ms Standard Solo benchmark")
	}

	root := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_ROOT"))
	if root == "" {
		for _, cand := range []string{
			filepath.Join("..", "..", "..", "build", "gframe"),
			filepath.Join("..", "..", "..", "runtime"),
		} {
			abs, err := filepath.Abs(cand)
			if err == nil && HasYGOProCore(abs) {
				root = abs
				break
			}
		}
	}
	if root == "" || !HasYGOProCore(root) {
		t.Fatal("missing Fluorohydride ygopro-core under build/gframe or runtime (set EDOPROMOD_BENCH_ROOT)")
	}
	if _, err := LoadYGOProCore(root); err != nil {
		t.Fatal(err)
	}
	db, err := data.LoadCardDBWithProfile(root, "en", data.DBProfileYGOPro)
	if err != nil {
		t.Fatal(err)
	}

	thinkMs := 400
	if raw := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_THINK_MS")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 50 {
			thinkMs = v
		}
	}
	rounds := 1
	if raw := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_ROUNDS")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 1 {
			rounds = v
		}
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_MODE")))
	if mode == "" {
		mode = "vs_builtin"
	}
	archesRaw := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_ARCHETYPES"))
	if archesRaw == "" {
		archesRaw = "Blue-Eyes,Sky Striker,Maliss,Labrynth"
	}
	var archetypes []string
	for _, part := range strings.Split(archesRaw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			archetypes = append(archetypes, s)
		}
	}
	deckPath := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_DECK"))
	if deckPath != "" {
		archetypes = []string{strings.TrimSuffix(filepath.Base(deckPath), filepath.Ext(deckPath))}
	}
	traceRoot := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_TRACE_DIR"))
	seed := uint64(1)
	if raw := os.Getenv("EDOPROMOD_BENCH_SEED"); raw != "" {
		seed, err = strconv.ParseUint(raw, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	outPath := strings.TrimSpace(os.Getenv("EDOPROMOD_BENCH_OUT"))
	opponentSpecs, err := ParseSoloBenchOpponentSpecs(os.Getenv("EDOPROMOD_BENCH_OPPONENT_DECKS"))
	if err != nil {
		t.Fatal(err)
	}
	if len(opponentSpecs) > 0 && deckPath == "" {
		t.Fatal("EDOPROMOD_BENCH_DECK is required when EDOPROMOD_BENCH_OPPONENT_DECKS is set")
	}

	botMeta, _, _ := data.LoadInstalledBotVersion(root)
	botVer := botMeta.Version
	if botVer == "" {
		botVer = "unknown"
	}

	buildPool := os.Getenv("EDOPROMOD_BENCH_BUILD_POOL") == "1"
	report := SoloBenchReport{
		Style: os.Getenv("EDOPROMOD_BENCH_STYLE"),
		Seed:  seed, BuildPool: buildPool,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		BotVersion: botVer,
		Core:       CoreYGOPro,
		ThinkMs:    thinkMs,
		Mode:       mode,
	}
	var allLatencies []float64

	runner := deckopt.NewRunner(root)
	var matchups []soloBenchMatchup
	if buildPool {
		if deckPath != "" || len(opponentSpecs) > 0 || mode != "cpu_vs_cpu" {
			t.Fatal("the build pool requires CPU vs CPU and archetype names only")
		}
		name, _ := data.PickBanlistForMatchFormat(db, data.MatchFormatOCG)
		bl := db.FindBanlist(name)
		for _, arch := range archetypes {
			candidate, msg := data.AutoBuildArchetypeNativeWithOCGMeta(arch, db, bl, 40, 15, false)
			if bl == nil || !data.ValidateDeck(candidate, db, bl).Legal {
				t.Fatalf("%s: %s", arch, msg)
			}
			for i := range summonPool {
				matchups = append(matchups, soloBenchMatchup{CandidateLabel: arch, CandidateDeck: candidate,
					OpponentLabel: data.SanitizeDeckName(summonPool[i].Name), OpponentDeck: &summonPool[i]})
			}
		}
	} else if len(opponentSpecs) > 0 {
		candidateDeck, loadErr := data.LoadDeck(deckPath)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		candidateLabel := candidateDeck.Name
		if len(candidateDeck.Main) < 40 || len(candidateDeck.Main) > 60 {
			t.Fatalf("candidate %s must have 40–60 main deck cards", candidateLabel)
		}
		for _, spec := range opponentSpecs {
			opponentDeck, loadErr := data.LoadDeck(spec.Path)
			if loadErr != nil {
				t.Fatalf("load opponent %s: %v", spec.Label, loadErr)
			}
			if len(opponentDeck.Main) < 40 || len(opponentDeck.Main) > 60 {
				t.Fatalf("opponent %s must have 40–60 main deck cards", spec.Label)
			}
			matchups = append(matchups, soloBenchMatchup{
				CandidateLabel: candidateLabel,
				CandidateDeck:  candidateDeck,
				OpponentLabel:  spec.Label,
				OpponentDeck:   opponentDeck,
			})
		}
	} else {
		for _, arch := range archetypes {
			// Resolve one decklist per archetype up front so paired going-first / going-second seats
			// play a true mirror on the exact same list.
			var mirrorDeck *data.Deck
			if deckPath != "" {
				mirrorDeck, err = data.LoadDeck(deckPath)
				if err != nil {
					t.Fatal(err)
				}
			} else if strings.EqualFold(arch, "Blue-Eyes") {
				if d, err := data.LoadDeck(filepath.Join(data.DeckDir(root), "Blue Eye.ydk")); err == nil && d != nil && len(d.Main) >= 40 {
					mirrorDeck = d
				}
			}
			if mirrorDeck == nil && runner != nil && runner.Available() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				res := runner.Run(ctx, deckopt.Request{
					Action:   deckopt.ActionAutoBuild,
					Query:    arch,
					Format:   "ocg",
					MainSize: 40,
					SideSize: 0,
					SimHands: 8,
				})
				cancel()
				if res.Success && res.OutputDeck != nil && len(res.OutputDeck.Main) >= 40 {
					mirrorDeck = res.OutputDeck
				}
			}
			if mirrorDeck == nil {
				t.Fatalf("could not load or auto-build mirror deck for %s", arch)
			}
			matchups = append(matchups, soloBenchMatchup{
				CandidateLabel: arch,
				CandidateDeck:  mirrorDeck,
				OpponentLabel:  arch,
				OpponentDeck:   mirrorDeck,
			})
		}
	}

	for idx, matchup := range matchups {
		// Repeat the same randomized schedule for each candidate. Keep both
		// seats paired, with independent deals across opponents and rounds.
		rng := rand.New(rand.NewPCG(seed, uint64(idx%len(summonPool))))
		for r := 1; r <= rounds; r++ {
			dealSeed := seed + uint64(r-1)
			if buildPool {
				dealSeed = rng.Uint64()
			}
			for _, goFirst := range []string{"first", "second"} {
				label := matchup.CandidateLabel
				if len(opponentSpecs) > 0 || buildPool {
					label += "_vs_" + matchup.OpponentLabel
				}
				name := fmt.Sprintf("%s_r%d_%s", strings.ReplaceAll(data.SanitizeDeckName(label), " ", "_"), r, goFirst)
				t.Run(name, func(t *testing.T) {
					traceDir, playerTraceDir := "", ""
					if traceRoot != "" {
						traceDir = filepath.Join(traceRoot, name, "opponent")
						playerTraceDir = filepath.Join(traceRoot, name, "candidate")
					}

					opts := SoloOptions{
						Title:             "Solo400Bench · " + name,
						PlayerName:        "BenchmarkP1",
						PlayerDeck:        benchDeal(matchup.CandidateDeck, dealSeed, 0),
						BotDeck:           benchDeal(matchup.OpponentDeck, dealSeed, 1),
						NoShuffle:         true,
						Core:              CoreYGOPro,
						BotEngine:         "edopbot",
						Format:            "ocg",
						GoFirstMode:       goFirst,
						StartLP:           8000,
						BotThinkMs:        thinkMs,
						BotStyle:          report.Style,
						BotTraceDir:       traceDir,
						PlayerBotTraceDir: playerTraceDir,
						CPUvsCPU:          mode == "cpu_vs_cpu",
						AsyncPump:         mode == "cpu_vs_cpu",
						DisableAutoSave:   true,
					}

					start := time.Now()
					sess, err := StartLocalSoloWithOptions(root, db, nil, opts, nil)
					if err != nil {
						t.Fatalf("StartLocalSoloWithOptions failed: %v", err)
					}
					defer sess.Close()

					if opts.CPUvsCPU && sess.playerBotBridge == nil {
						t.Fatal("candidate EDOPBot failed to start")
					}
					timeout := 150 * time.Second
					if thinkMs > 400 {
						timeout = 240 * time.Second
					}
					deadline := time.Now().Add(timeout)
					maxHumanSteps := 700
					steps := 0
					for {
						sess.mu.Lock()
						winner := sess.State.Winner
						prompt := sess.State.ActivePrompt
						local := sess.State.LocalPlayer
						pumping := sess.pumping
						sess.mu.Unlock()
						if winner >= 0 || time.Now().After(deadline) {
							break
						}
						if opts.CPUvsCPU || prompt.Kind == PromptNone || pumping || prompt.Player != local {
							time.Sleep(5 * time.Millisecond)
							continue
						}
						if steps >= maxHumanSteps {
							break
						}
						steps++
						sess.mu.Lock()
						resp := computeBotResponse(sess.State, 0)
						sess.mu.Unlock()
						sess.SendBytes(resp)
						time.Sleep(2 * time.Millisecond)
					}

					wall := time.Since(start).Seconds()
					tel := sess.BotTelemetry()
					sess.mu.Lock()
					winner := sess.State.Winner
					turns := sess.State.Turn
					lp := sess.State.LP
					extensions := sess.botTactics.extensions
					boardChanges := sess.botTactics.boardChanges
					breakthroughs := sess.botTactics.breakthroughs
					setups := sess.botTactics.blockerSetups
					openingSteps := sess.botTactics.openingSteps
					types := benchOpponentTypes(db, sess.Recorded, sess.State.LocalPlayer, sess.State.CompatMode)
					recRetries := 0
					links := [2]map[uint32]int{{}, {}}
					turn, damage := 0, [2]int{}
					for _, pkt := range sess.Recorded {
						if pkt.Type == MsgNewTurn {
							turn++
						}
						if turn == 2 && pkt.Type == MsgDamage {
							r := byteReader{b: pkt.Data}
							damage[sess.State.mapPlayer(r.u8())] += int(r.u32())
						}
						if pkt.Type == MsgSpSummoning {
							r := byteReader{b: pkt.Data}
							code := r.u32()
							loc := r.readLoc(sess.State.CompatMode)
							if c := db.Cards[code]; c != nil && c.IsLink() && loc.pos&PosFaceUp != 0 {
								links[sess.State.mapPlayer(loc.con)][code]++
							}
						}
						if pkt.Type == MsgRetry {
							recRetries++
						}
					}
					allLatencies = append(allLatencies, sess.botLatenciesMs...)
					packets, local, compat := sess.Recorded, sess.State.LocalPlayer, sess.State.CompatMode
					sess.mu.Unlock()

					opening := measureBenchOpening(db, packets, local, compat)
					opening.Hand = append([]uint32(nil), opts.PlayerDeck.Main[:5]...)
					res := SoloBenchDuelResult{
						Opening:       opening,
						Extensions:    extensions,
						BoardChanges:  boardChanges,
						Breakthroughs: breakthroughs,
						BlockerSetups: setups,
						TurnTwoDamage: damage,
						OpeningSteps:  openingSteps,
						LinkMonsters:  links,
						OpponentTypes: types,
						OpponentDeck:  matchup.OpponentDeck.Name,
						DealSeed:      dealSeed,
						Archetype:     matchup.OpponentLabel,
						Candidate:     matchup.CandidateLabel,
						Opponent:      matchup.OpponentLabel,
						Mode:          mode,
						Round:         r,
						GoFirstMode:   goFirst,
						Winner:        winner,
						Turns:         turns,
						FinalLP:       lp,
						WallSeconds:   math.Round(wall*100) / 100,
						Telemetry:     tel,
						RecordedRetry: recRetries,
					}
					report.record(res)
					if winner < 0 {
						t.Error("duel did not finish before the time or step limit")
					}
					report.TotalRetries += recRetries
					report.TotalTimeouts += tel.SidecarTimeouts
					report.TotalOverride += tel.BattleReviewOverrides

					t.Logf("[%s] winner=%d turns=%d lp=%v wall=%.1fs sidecar=%d p50=%.1fms p95=%.1fms max=%.1fms retries=%d timeouts=%d battleOverrides=%d tactics=%d fallback=%d seed=%d",
						name, winner, turns, lp, wall, tel.SidecarResponses,
						tel.Latency.P50Ms, tel.Latency.P95Ms, tel.Latency.MaxMs,
						recRetries, tel.SidecarTimeouts, tel.BattleReviewOverrides, tel.TacticalOverrides, tel.FallbackResponses, dealSeed)

					if !tel.BotAlive {
						t.Fatalf("EDOPBot bridge died before duel end")
					}
					if tel.SidecarResponses == 0 {
						t.Fatalf("EDOPBot sent 0 responses")
					}
					if recRetries > 0 {
						t.Fatalf("recorded %d MsgRetry packets", recRetries)
					}
					if tel.SidecarTimeouts > 0 {
						t.Fatalf("recorded %d sidecar timeouts", tel.SidecarTimeouts)
					}
				})
			}
		}
	}

	report.AllLatency = ComputeLatencySummary(allLatencies)
	report.summarize()
	report.logSummary(t)
	if outPath != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatal(err)
		}
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(outPath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("Wrote benchmark report to %s", outPath)
	}
}

func (report *SoloBenchReport) record(d SoloBenchDuelResult) {
	d.CandidateWon = d.Winner == 0
	d.BotWon = d.Winner == 1
	report.Duels = append(report.Duels, d)
	report.TotalDuels++
	if d.Winner >= 0 {
		report.Completed++
	}
	if d.BotWon {
		report.BotWins++
	}
	if d.GoFirstMode == "second" {
		report.BotFirstGames++
		if d.BotWon {
			report.BotFirstWins++
		}
	} else {
		report.BotSecGames++
		if d.BotWon {
			report.BotSecWins++
		}
	}
}

func (report *SoloBenchReport) summarize() {
	if report.TotalDuels > 0 {
		report.WinRatePct = math.Round(1000*float64(report.BotWins)/float64(report.TotalDuels)) / 10
		lo, hi := WilsonInterval95(report.BotWins, report.TotalDuels)
		report.WinCI95Pct = [2]float64{lo, hi}
	}
	archMap := map[string]*SoloBenchArchetypeSummary{}
	var archOrder []string
	for _, d := range report.Duels {
		s, ok := archMap[d.Archetype]
		if !ok {
			s = &SoloBenchArchetypeSummary{Archetype: d.Archetype}
			archMap[d.Archetype] = s
			archOrder = append(archOrder, d.Archetype)
		}
		s.Games++
		if d.BotWon {
			s.Wins++
		}
		if d.GoFirstMode == "second" {
			s.FirstGames++
			if d.BotWon {
				s.FirstWins++
			}
		} else {
			s.SecGames++
			if d.BotWon {
				s.SecWins++
			}
		}
	}
	for _, name := range archOrder {
		s := archMap[name]
		lo, hi := WilsonInterval95(s.Wins, s.Games)
		s.WinCI95Pct = [2]float64{lo, hi}
		report.ByArchetype = append(report.ByArchetype, *s)
	}
	opponentMap := map[string]*SoloBenchOpponentSummary{}
	var opponentOrder []string
	for _, d := range report.Duels {
		name := d.Opponent
		if name == "" {
			name = d.Archetype
		}
		s, ok := opponentMap[name]
		if !ok {
			s = &SoloBenchOpponentSummary{Opponent: name}
			opponentMap[name] = s
			opponentOrder = append(opponentOrder, name)
		}
		if d.Winner < 0 {
			s.Incomplete++
			continue
		}
		if d.Winner == 2 {
			s.Draws++
		}
		s.Games++
		if d.CandidateWon {
			s.Wins++
		}
		if d.GoFirstMode == "first" {
			s.FirstGames++
			if d.CandidateWon {
				s.FirstWins++
			}
		} else {
			s.SecGames++
			if d.CandidateWon {
				s.SecWins++
			}
		}
	}
	for _, name := range opponentOrder {
		s := opponentMap[name]
		report.CandidateWins += s.Wins
		report.CandidateFirstGames += s.FirstGames
		report.CandidateFirstWins += s.FirstWins
		report.CandidateSecGames += s.SecGames
		report.CandidateSecWins += s.SecWins
		lo, hi := WilsonInterval95(s.Wins, s.Games)
		s.WinCI95Pct = [2]float64{lo, hi}
		report.ByOpponent = append(report.ByOpponent, *s)
	}
	if report.Completed > 0 {
		report.CandidateWinRate = math.Round(1000*float64(report.CandidateWins)/float64(report.Completed)) / 10
		lo, hi := WilsonInterval95(report.CandidateWins, report.Completed)
		report.CandidateWinCI95 = [2]float64{lo, hi}
	}
}

func (report *SoloBenchReport) logSummary(t *testing.T) {
	t.Logf("SUMMARY (%s @ %dms, %s): completed=%d/%d botWins=%d/%d (%.1f%%, 95%% Wilson CI [%.1f%%, %.1f%%]; bot1st=%d/%d bot2nd=%d/%d) latency[p50=%.1fms p95=%.1fms max=%.1fms mean=%.1fms] retries=%d timeouts=%d battleOverrides=%d",
		report.BotVersion, report.ThinkMs, report.Mode,
		report.Completed, report.TotalDuels, report.BotWins, report.TotalDuels,
		report.WinRatePct, report.WinCI95Pct[0], report.WinCI95Pct[1],
		report.BotFirstWins, report.BotFirstGames, report.BotSecWins, report.BotSecGames,
		report.AllLatency.P50Ms, report.AllLatency.P95Ms, report.AllLatency.MaxMs, report.AllLatency.MeanMs,
		report.TotalRetries, report.TotalTimeouts, report.TotalOverride)
	if len(report.ByOpponent) > 0 {
		t.Logf("CANDIDATE SUMMARY (%s): wins=%d/%d (%.1f%%, 95%% Wilson CI [%.1f%%, %.1f%%]; first=%d/%d second=%d/%d)",
			report.Mode, report.CandidateWins, report.Completed,
			report.CandidateWinRate, report.CandidateWinCI95[0], report.CandidateWinCI95[1],
			report.CandidateFirstWins, report.CandidateFirstGames, report.CandidateSecWins, report.CandidateSecGames)
		for _, s := range report.ByOpponent {
			t.Logf("  vs %s: %d/%d (first=%d/%d second=%d/%d)", s.Opponent, s.Wins, s.Games, s.FirstWins, s.FirstGames, s.SecWins, s.SecGames)
		}
	}
}
