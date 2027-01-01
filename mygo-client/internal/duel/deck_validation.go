package duel

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
)

// Fixed Main/Extra lists from the README benchmark, in file order. The benchmark
// uses single games (no siding). Keep it usable without a sibling edopbot checkout.
var summonPool = []data.Deck{
	{Name: "Synchro / Swordsoul", // ice-windbot/Decks/AI_Swordsoul.ydk
		Main: []uint32{27204311, 87052196, 87052196, 23431858, 93490856, 93490856, 93490856, 56495147, 56495147, 56495147,
			20001443, 20001443, 20001443, 55273560, 55273560, 55273560, 14558127, 14558127, 14558127, 23434538,
			23434538, 23434538, 97268402, 97268402, 97268402, 98159737, 35261759, 35261759, 56465981, 56465981,
			56465981, 93850690, 24224830, 24224830, 65681983, 10045474, 10045474, 10045474, 14821890, 14821890},
		Extra: []uint32{42632209, 60465049, 96633955, 84815190, 47710198, 9464441, 5041348, 69248256, 69248256, 83755611, 43202238, 78917791, 32519092, 32519092, 32519092}},
	{Name: "Xyz / Exosister", // [Tactical-Try Deck] Exorcist Angels Exosister.ydk
		Main: []uint32{37343995, 37343995, 37343995, 16474916, 16474916, 16474916, 43863925, 43863925, 79858629, 5352328,
			5352328, 16889337, 16889337, 67972302, 67972302, 27204311, 91800273, 59438930, 14558127, 14558127,
			42141493, 42141493, 77913594, 77913594, 77913594, 4408198, 30802207, 25311006, 35269904, 24224830,
			24299458, 65681983, 77891946, 77891946, 197042, 197042, 41420027, 41420027, 10045474, 10045474},
		Extra: []uint32{59242457, 59242457, 42741437, 42741437, 42741437, 78135071, 78135071, 5530780, 41524885, 90448279}},
	{Name: "Pendulum / Zefra", // ice-windbot/Decks/AI_Zefra.ydk
		Main: []uint32{49036338, 29432356, 29432356, 29432356, 3611830, 76794549, 5560911, 96227613, 96227613, 27354732,
			58990362, 58990362, 58990362, 20773176, 22617205, 69610326, 14785765, 95401059, 31314549, 96223501,
			52159691, 21495657, 21495657, 57777714, 92559258, 92559258, 92559258, 38814750, 38814750, 38814750,
			72291078, 23434538, 23434538, 23434538, 94693857, 9742784, 19580308, 11609969, 61488417, 2295440,
			23581825, 38943357, 38943357, 38943357, 41620959, 41620959, 41620959, 73628505, 74580251, 74580251,
			74580251, 81439173, 24224830, 24224830, 46372010, 32354768, 32354768, 32354768, 35561352, 57831349},
		Extra: []uint32{27548199, 74586817, 80696379, 33158448, 65536818, 79606837, 88581108, 96157835, 73347079, 74997493, 44097050, 24094258, 50588353, 36429703, 41999284}},
	{Name: "Link / Cyberse Combo", // edopbot/decks/rivals/Cyberse Combo (OCG).ydk
		Main: []uint32{2347477, 14146794, 14146794, 14146794, 14558127, 14558127, 15808381, 16020923, 16020923, 16360142,
			23434538, 27182739, 36521307, 36521307, 41306080, 41306080, 42141493, 42141493, 42141493, 42429678,
			53577438, 66192538, 71278040, 71278040, 71278040, 78751195, 88413677, 89743495, 97268402, 97268402,
			97268402, 14025912, 79015062, 79015062, 79015062, 10045474, 10045474, 14393464, 87804365, 87804365},
		Extra: []uint32{24842059, 24842059, 30342076, 30342076, 42632209, 42632209, 45462149, 46947713, 46947713, 52698008, 61668670, 64211118, 64211118, 98978921, 98978921}},
}

func benchDeal(deck *data.Deck, seed, seat uint64) *data.Deck {
	d := deck.Clone()
	d.Path = ""
	rng := rand.New(rand.NewPCG(seed, seat))
	rng.Shuffle(len(d.Main), func(i, j int) { d.Main[i], d.Main[j] = d.Main[j], d.Main[i] })
	return d
}

// ValidateAutoBuild plays the exact candidate in both seats against each fixed
// reference list. Only the candidate is subject to the editor's current banlist.
func ValidateAutoBuild(ctx context.Context, root string, db *data.CardDB, bl *data.Banlist, candidate *data.Deck, progress func(string)) (string, error) {
	profile, err := validationProfile(root, db, bl, candidate)
	if err != nil {
		return "", err
	}
	var audit openingAudit
	return validateCandidate(ctx, root, profile, candidate, progress, &audit)
}

var errWinless = errors.New("no wins in the live pool; revise the build")

// ValidateAndRepair compares ratios before the first live pool. Only the
// selected list can pass, with one repair attempt after a completed winless run.
func ValidateAndRepair(ctx context.Context, root string, db *data.CardDB, bl *data.Banlist, candidate *data.Deck, policy data.BuildPolicy, progress func(string)) (*data.Deck, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	profile, err := validationProfile(root, db, bl, candidate)
	if err != nil {
		return nil, "", err
	}
	choices := data.ComboBuildChoices(candidate, db, bl, policy, recordedEngines(root, db, candidate))
	selected, comparison, err := selectComboBuild(ctx, root, profile, candidate, choices, progress)
	if err != nil {
		return nil, "", err
	}
	if selected != candidate {
		// A winless retry must not dismantle the package just demonstrated.
		policy.Keep = policy.Keep.Clone()
		for _, id := range selected.Main {
			copies := selected.CountCopies(db, id)
			if copies > candidate.CountCopies(db, id) {
				for policy.Keep.CountCopies(db, id) < copies {
					policy.Keep.Main = append(policy.Keep.Main, id)
				}
			}
		}
	}
	approved, report, err := validateWithRepair(ctx, db, bl, selected, policy, progress, func(d *data.Deck, a *openingAudit) (string, error) {
		if d != candidate {
			if _, err := validationProfile(root, db, bl, d); err != nil {
				return "", err
			}
		}
		return validateCandidate(ctx, root, profile, d, progress, a)
	})
	return approved, comparison + "\n" + report, err
}

func validateWithRepair(ctx context.Context, db *data.CardDB, bl *data.Banlist, candidate *data.Deck, policy data.BuildPolicy, progress func(string), validate func(*data.Deck, *openingAudit) (string, error)) (*data.Deck, string, error) {
	var audit openingAudit
	report, err := validate(candidate, &audit)
	if ctx.Err() != nil {
		return nil, report, ctx.Err()
	}
	if err == nil {
		return candidate, report, nil
	}
	if !errors.Is(err, errWinless) {
		return nil, report, err
	}
	if progress != nil {
		progress("Winless build · testing replacement cards")
	}
	next, changes := data.RepairBuild(candidate, db, bl, policy, audit.weakHands, audit.blockedBy)
	if next == nil {
		return nil, report + "\nNo suitable legal replacement found.", err
	}
	if ctx.Err() != nil {
		return nil, report, ctx.Err()
	}
	if progress != nil {
		progress("Rebuilt deck · validating again")
	}
	second, err := validate(next, &openingAudit{})
	report = "Rebuilt: " + strings.Join(changes, ", ") + "\n" + second + "\nOriginal candidate:\n" + report
	if ctx.Err() != nil {
		return nil, report, ctx.Err()
	}
	if err != nil {
		return nil, report, err
	}
	return next, report, nil
}

// CPU vs CPU starts both bots synchronously. Keep the shared index, config and
// temporary deck files exclusive until both handshakes have consumed them.
var validationStartup = make(chan struct{}, 1)

func startValidationDuel(ctx context.Context, root string, db *data.CardDB, opts SoloOptions) (*Session, error) {
	select {
	case validationStartup <- struct{}{}:
		defer func() { <-validationStartup }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return StartLocalSoloWithOptions(root, db, nil, opts, nil)
}

func validationProfile(root string, db *data.CardDB, bl *data.Banlist, candidate *data.Deck) (*data.CardDB, error) {
	if db == nil || !data.ValidateDeck(candidate, db, bl).Legal || data.HasRushCards(candidate, db) {
		return nil, fmt.Errorf("requires a legal standard deck under the active banlist")
	}
	if err := data.CheckBuildTargets(candidate, db); err != nil {
		return nil, err
	}
	if !HasYGOProCore(root) {
		return nil, fmt.Errorf("install the YGOPro core to test this deck")
	}
	// The editor's banlist applies above. Use the database that matches the
	// actual core and both sidecars below: set codes differ across profiles.
	if db.Profile != data.DBProfileYGOPro {
		profile, err := data.LoadCardDBWithProfile(root, "en", data.DBProfileYGOPro)
		if err != nil {
			return nil, fmt.Errorf("load YGOPro validation profile: %w", err)
		}
		db = profile
		if !data.ValidateDeck(candidate, db, nil).Legal {
			return nil, fmt.Errorf("candidate is incompatible with the YGOPro validation profile")
		}
	}
	for i := range summonPool {
		if !data.ValidateDeck(&summonPool[i], db, nil).Legal {
			return nil, fmt.Errorf("check installed card data for %s", summonPool[i].Name)
		}
	}
	return db, nil
}

func validateCandidate(ctx context.Context, root string, db *data.CardDB, candidate *data.Deck, progress func(string), audit *openingAudit) (string, error) {
	var err error
	*audit, err = auditOpenings(ctx, root, db, candidate, progress)
	if err != nil {
		return "", err
	}
	// Each duel runs two EDOPBot processes alongside the local core.
	parallel := min(4, max(1, runtime.GOMAXPROCS(0)/3))
	losses := make([]string, 2*len(summonPool))
	result, err := playSummonPool(ctx, candidate, parallel, progress, func(ctx context.Context, index int, opts SoloOptions) (int, error) {
		if dir := os.Getenv("EDOPROMOD_BOT_TRACE_DIR"); dir != "" {
			// Both processes name their traces by start time to the second.
			// Give each seat its own directory even on a fast startup.
			match := filepath.Join(dir, data.SanitizeDeckName(candidate.Name), data.SanitizeDeckName(opts.BotDeck.Name), opts.GoFirstMode)
			opts.BotTraceDir = filepath.Join(match, "opponent")
			opts.PlayerBotTraceDir = filepath.Join(match, "candidate")
		}
		s, err := startValidationDuel(ctx, root, db, opts)
		if err != nil {
			return -1, err
		}
		defer s.Close()
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return -1, ctx.Err()
			case <-tick.C:
				s.mu.Lock()
				winner := s.State.Winner
				candidateClosed, opponentClosed := s.playerBotBridge.IsClosed(), s.botBridge.IsClosed()
				turn := s.State.Turn
				s.mu.Unlock()
				if candidateClosed || opponentClosed {
					t := s.BotTelemetry()
					return -1, fmt.Errorf("EDOPBot disconnected on turn %d (candidate: %t, opponent: %t, %d timeouts, %d retries)", turn, candidateClosed, opponentClosed, t.SidecarTimeouts, t.RetryRecoveries)
				}
				if winner >= 0 {
					t := s.BotTelemetry()
					if t.SidecarResponses == 0 || t.SidecarTimeouts != 0 || t.RetryRecoveries != 0 {
						return -1, fmt.Errorf("unreliable duel: %d bot responses, %d timeouts, %d retries", t.SidecarResponses, t.SidecarTimeouts, t.RetryRecoveries)
					}
					if winner == 1 {
						s.mu.Lock()
						packets, local, compat := s.Recorded, s.State.LocalPlayer, s.State.CompatMode
						s.mu.Unlock()
						losses[index] = opts.BotDeck.Name + " (" + opts.GoFirstMode + "): " + classifyBuildLoss(db, packets, local, compat)
					}
					return winner, nil // State maps the local candidate to 0 in both seats.
				}
			}
		}
	})
	result += "\n" + audit.summary()
	for _, loss := range losses {
		if loss != "" {
			result += "\n" + loss
		}
	}
	return result, err
}

func playSummonPool(ctx context.Context, candidate *data.Deck, parallel int, progress func(string), play func(context.Context, int, SoloOptions) (int, error)) (string, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	labels := make([]string, 2*len(summonPool))
	winners := make([]int, len(labels))
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	// Schedule in report order and publish progress from this goroutine only.
	for i := range labels {
		winners[i] = -1
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		opp := &summonPool[i/2]
		seat := [...]string{"first", "second"}[i%2]
		seed := uint64(i/2 + 1)
		label := fmt.Sprintf("%d/%d · %s · going %s", i+1, len(labels), opp.Name, seat)
		labels[i] = label
		if progress != nil {
			progress(label)
		}
		wg.Go(func() {
			defer func() { <-slots }()
			game, cancel := context.WithTimeout(ctx, 150*time.Second)
			defer cancel()
			winner, err := play(game, i, SoloOptions{
				Title: "Deck validation", PlayerName: "Candidate", PlayerDeck: benchDeal(candidate, seed, 0), BotDeck: benchDeal(opp, seed, 1),
				NoShuffle: true, Core: CoreYGOPro, BotEngine: "edopbot", Format: "ocg", GoFirstMode: seat,
				StartLP: 8000, BotThinkMs: 100, CPUvsCPU: true, AsyncPump: true, DisableAutoSave: true,
			})
			if err == nil {
				err = game.Err()
			}
			if err == nil && (winner < 0 || winner > 2) {
				err = errors.New("incomplete duel")
			}
			if err != nil {
				stop(fmt.Errorf("%s: %w", label, err))
				return
			}
			winners[i] = winner
		})
	}
	wg.Wait()
	var report strings.Builder
	wins, draws, games := 0, 0, 0
	for i, winner := range winners {
		if labels[i] == "" || winner < 0 {
			continue
		}
		switch winner {
		case 0:
			wins++
		case 2:
			draws++
		}
		games++
		fmt.Fprintf(&report, "%s: %s\n", labels[i], [...]string{"win", "loss", "draw"}[winner])
	}
	if err := context.Cause(ctx); err != nil {
		return report.String(), err
	}
	fmt.Fprintf(&report, "Live validation (W–L–D): %d–%d–%d", wins, games-wins-draws, draws)
	if wins == 0 {
		return report.String(), errWinless
	}
	return report.String(), nil
}
