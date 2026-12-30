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
	DealSeed      uint64           `json:"deal_seed"`
	Archetype     string           `json:"archetype"`
	Mode          string           `json:"mode"`
	Round         int              `json:"round"`
	GoFirstMode   string           `json:"go_first_mode"`
	Winner        int              `json:"winner"` // 0=Player seat, 1=Bot seat, -1=Incomplete
	BotWon        bool             `json:"bot_won"`
	Turns         int              `json:"turns"`
	FinalLP       [2]int           `json:"final_lp"`
	WallSeconds   float64          `json:"wall_seconds"`
	Telemetry     SoloBotTelemetry `json:"telemetry"`
	RecordedRetry int              `json:"recorded_retries"`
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

// SoloBenchReport captures a full live 400ms Solo benchmark run for A/B comparison across EDOPBot releases.
type SoloBenchReport struct {
	Timestamp     string                      `json:"timestamp"`
	BotVersion    string                      `json:"bot_version"`
	Core          CoreKind                    `json:"core"`
	ThinkMs       int                         `json:"think_ms"`
	Mode          string                      `json:"mode"`
	TotalDuels    int                         `json:"total_duels"`
	Completed     int                         `json:"completed"`
	BotWins       int                         `json:"bot_wins"`
	WinRatePct    float64                     `json:"win_rate_pct"`
	WinCI95Pct    [2]float64                  `json:"win_ci95_pct"`
	BotFirstWins  int                         `json:"bot_first_wins"`
	BotFirstGames int                         `json:"bot_first_games"`
	BotSecWins    int                         `json:"bot_second_wins"`
	BotSecGames   int                         `json:"bot_second_games"`
	TotalRetries  int                         `json:"total_retries"`
	TotalTimeouts int                         `json:"total_timeouts"`
	TotalOverride int                         `json:"total_battle_overrides"`
	AllLatency    BotLatencySummary           `json:"all_latency"`
	ByArchetype   []SoloBenchArchetypeSummary `json:"by_archetype,omitempty"`
	Duels         []SoloBenchDuelResult       `json:"duels"`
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

func benchDeal(deck *data.Deck, seed, seat uint64) *data.Deck {
	d := deck.Clone()
	rng := rand.New(rand.NewPCG(seed, seat))
	rng.Shuffle(len(d.Main), func(i, j int) { d.Main[i], d.Main[j] = d.Main[j], d.Main[i] })
	return d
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
	db, err := data.LoadCardDB(root)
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

	botMeta, _, _ := data.LoadInstalledBotVersion(root)
	botVer := botMeta.Version
	if botVer == "" {
		botVer = "unknown"
	}

	report := SoloBenchReport{
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		BotVersion: botVer,
		Core:       CoreYGOPro,
		ThinkMs:    thinkMs,
		Mode:       mode,
	}
	var allLatencies []float64

	runner := deckopt.NewRunner(root)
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
				EDOPro:   false,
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

		for r := 1; r <= rounds; r++ {
			dealSeed := seed + uint64(r-1)
			for _, goFirst := range []string{"first", "second"} {
				name := fmt.Sprintf("%s_r%d_%s", strings.ReplaceAll(arch, " ", "_"), r, goFirst)
				t.Run(name, func(t *testing.T) {
					traceDir := ""
					if traceRoot != "" {
						traceDir = filepath.Join(traceRoot, name)
					}

					opts := SoloOptions{
						Title:           "Solo400Bench · " + name,
						PlayerName:      "BenchmarkP1",
						PlayerDeck:      benchDeal(mirrorDeck, dealSeed, 0),
						BotDeck:         benchDeal(mirrorDeck, dealSeed, 1),
						NoShuffle:       true,
						Core:            CoreYGOPro,
						BotEngine:       "edopbot",
						Format:          "ocg",
						GoFirstMode:     goFirst,
						StartLP:         8000,
						BotThinkMs:      thinkMs,
						BotTraceDir:     traceDir,
						CPUvsCPU:        mode == "cpu_vs_cpu",
						AsyncPump:       mode == "cpu_vs_cpu",
						DisableAutoSave: true,
					}

					start := time.Now()
					sess, err := StartLocalSoloWithOptions(root, db, nil, opts, nil)
					if err != nil {
						t.Fatalf("StartLocalSoloWithOptions failed: %v", err)
					}
					defer sess.Close()

					// If EDOPBot built an archetype deck on this run, mirror it on subsequent rounds via cache.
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
					recRetries := 0
					for _, pkt := range sess.Recorded {
						if pkt.Type == MsgRetry {
							recRetries++
						}
					}
					allLatencies = append(allLatencies, sess.botLatenciesMs...)
					sess.mu.Unlock()

					botWon := winner == 1
					res := SoloBenchDuelResult{
						DealSeed:      dealSeed,
						Archetype:     arch,
						Mode:          mode,
						Round:         r,
						GoFirstMode:   goFirst,
						Winner:        winner,
						BotWon:        botWon,
						Turns:         turns,
						FinalLP:       lp,
						WallSeconds:   math.Round(wall*100) / 100,
						Telemetry:     tel,
						RecordedRetry: recRetries,
					}
					report.Duels = append(report.Duels, res)
					report.TotalDuels++
					if winner >= 0 {
						report.Completed++
					}
					if botWon {
						report.BotWins++
					}
					if goFirst == "second" {
						report.BotFirstGames++
						if botWon {
							report.BotFirstWins++
						}
					} else {
						report.BotSecGames++
						if botWon {
							report.BotSecWins++
						}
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
	t.Logf("SUMMARY (%s @ %dms, %s): completed=%d/%d botWins=%d/%d (%.1f%%, 95%% Wilson CI [%.1f%%, %.1f%%]; bot1st=%d/%d bot2nd=%d/%d) latency[p50=%.1fms p95=%.1fms max=%.1fms mean=%.1fms] retries=%d timeouts=%d battleOverrides=%d",
		report.BotVersion, report.ThinkMs, report.Mode,
		report.Completed, report.TotalDuels, report.BotWins, report.TotalDuels,
		report.WinRatePct, report.WinCI95Pct[0], report.WinCI95Pct[1],
		report.BotFirstWins, report.BotFirstGames, report.BotSecWins, report.BotSecGames,
		report.AllLatency.P50Ms, report.AllLatency.P95Ms, report.AllLatency.MaxMs, report.AllLatency.MeanMs,
		report.TotalRetries, report.TotalTimeouts, report.TotalOverride)

	if outPath != "" {
		_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
		if raw, err := json.MarshalIndent(report, "", "  "); err == nil {
			if wErr := os.WriteFile(outPath, append(raw, '\n'), 0o644); wErr != nil {
				t.Errorf("failed writing benchmark report %s: %v", outPath, wErr)
			} else {
				t.Logf("Wrote benchmark report to %s", outPath)
			}
		}
	}
}
