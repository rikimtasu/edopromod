// Command chainppo trains a binary activate/pass policy in the offline YGOPro arena.
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"edopbot/chainppo/policy"
)

type options struct {
	root, out, resume, weights   string
	decks                        [2]string
	seed, evalSeed               uint64
	rounds, games, epochs, pairs int
	lr                           float64
	timeout                      time.Duration
}

func main() {
	var o options
	flag.StringVar(&o.root, "root", "../../build/gframe", "EDOProMod runtime containing profiles/ygopro and config/card_index_ygopro.db")
	flag.StringVar(&o.decks[0], "deck-a", "deck/[Tactical-Try Deck] Exorcist Angels Exosister.ydk", "first YDK (absolute or relative to root)")
	flag.StringVar(&o.decks[1], "deck-b", "deck/[Tactical-Try Deck] Eldlich the Conqueror.ydk", "second YDK (absolute or relative to root)")
	flag.StringVar(&o.out, "out", "../../build/chainppo", "output directory for numbered checkpoints and inference weights")
	flag.StringVar(&o.resume, "resume", "", "checkpoint to continue (restores seed, optimizer and opponents)")
	flag.StringVar(&o.weights, "weights", "", "exported .bin for evaluation only; use the original -seed for the initial opponent")
	flag.Uint64Var(&o.seed, "seed", 270102, "initial weights and training RNG seed")
	flag.Uint64Var(&o.evalSeed, "eval-seed", 900001, "separate deal schedule for evaluation")
	flag.IntVar(&o.rounds, "rounds", 1, "additional PPO rounds; 0 for evaluation only")
	flag.IntVar(&o.games, "games", 8, "self-play games per round")
	flag.IntVar(&o.epochs, "epochs", 3, "minibatch passes per rollout")
	flag.Float64Var(&o.lr, "lr", 0.001, "Adam learning rate")
	flag.IntVar(&o.pairs, "eval-pairs", 0, "paired deals per opponent (initial policy and tactical EDOPBot)")
	flag.DurationVar(&o.timeout, "game-timeout", 20*time.Second, "time limit per duel")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, o); err != nil {
		fmt.Fprintln(os.Stderr, "chainppo:", err)
		os.Exit(1)
	}
}

type checkpoint struct {
	Seed, Round uint64
	Model       policy.Weights
	Optimizer   adam
	History     [6]policy.Weights
}

func initial(seed uint64) *policy.Weights { return policy.New(rand.New(rand.NewPCG(seed, 0))) }

func load(path string) (*checkpoint, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := new(checkpoint)
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var magic [len(policy.Version)]byte
	if _, err = io.ReadFull(f, magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:]) != policy.Version || info.Size() != int64(len(magic)+binary.Size(c)) {
		return nil, fmt.Errorf("invalid training checkpoint %q", path)
	}
	if err = binary.Read(f, binary.LittleEndian, c); err != nil {
		return nil, err
	}
	if !c.Model.Valid() || !c.Optimizer.M.Valid() || !c.Optimizer.V.Valid() {
		return nil, fmt.Errorf("non-finite checkpoint")
	}
	for i := range c.History {
		if !c.History[i].Valid() {
			return nil, fmt.Errorf("non-finite historical policy")
		}
	}
	return c, nil
}

func save(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".ppo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (c *checkpoint) save(dir string) error {
	name := filepath.Join(dir, fmt.Sprintf("round-%04d", c.Round))
	if err := save(name+".bin", c.Model.Write); err != nil {
		return err
	}
	return save(name+".ckpt", func(w io.Writer) error {
		if _, err := io.WriteString(w, policy.Version); err != nil {
			return err
		}
		return binary.Write(w, binary.LittleEndian, c)
	})
}

func reward(winner, seat uint8) float64 {
	if winner == 2 {
		return .5
	}
	if winner == seat {
		return 1
	}
	return 0
}

func (g game) learnerRows(dst []decision, frozen int) []decision {
	for seat, path := range g.paths {
		if seat == frozen {
			continue
		}
		finish(path, reward(g.winner, uint8(seat)))
		dst = append(dst, path...)
	}
	return dst
}

func trainRound(ctx context.Context, a *arena, tr *trainer, c *checkpoint, o options) error {
	start := time.Now()
	rng := rand.New(rand.NewPCG(c.Seed, c.Round+1))
	var rows []decision
	var completed, historical, activations int
	for i := 0; i < o.games; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		models := [2]*policy.Weights{&c.Model, &c.Model}
		frozen := -1
		if c.Round > 0 && rng.IntN(4) == 0 {
			frozen = rng.IntN(2)
			models[frozen] = &c.History[rng.IntN(int(min(c.Round, uint64(len(c.History)))))]
		}
		seed := rng.Uint64()
		gameCtx, cancel := context.WithTimeout(ctx, o.timeout)
		g, err := a.play(gameCtx, seed, i%2 == 1, models)
		cancel()
		if err != nil {
			fmt.Fprintf(os.Stderr, "discard round=%d game=%d seed=%d: %v\n", c.Round+1, i+1, seed, err)
			continue
		}
		completed++
		if frozen >= 0 {
			historical++
		}
		rows = g.learnerRows(rows, frozen)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if completed*2 < o.games {
		return fmt.Errorf("only %d/%d games completed; refusing biased update", completed, o.games)
	}
	for i := range rows {
		if rows[i].activate {
			activations++
		}
	}
	before := c.Model
	m, err := tr.update(&c.Model, &c.Optimizer, rows, o.epochs, o.lr, rng)
	if err != nil {
		return err
	}
	c.History[c.Round%uint64(len(c.History))] = before
	c.Round++
	if err := c.save(o.out); err != nil {
		return err
	}
	fmt.Printf("round=%d games=%d/%d historical=%d decisions=%d activated=%d steps=%d actor=%.5f value_mse=%.5f entropy=%.5f kl=%.6f elapsed=%s\n", c.Round, completed, o.games, historical, len(rows), activations, c.Optimizer.Steps, m.actor, m.critic, m.entropy, m.kl, time.Since(start).Round(time.Millisecond))
	return nil
}

// Keep both shuffled decks, the core seed and each seat's sampling stream
// fixed across each pair. Only the assignment of the two policies changes.
func evaluate(ctx context.Context, a *arena, w, opponent *policy.Weights, label string, o options) error {
	rng := rand.New(rand.NewPCG(o.evalSeed, 0xeeee))
	var wins, losses, draws, first, second, decisions, activations, completed int
	var wonPairs, splits, lostPairs int
	for i := 0; i < o.pairs; i++ {
		seed := rng.Uint64()
		var pair [2]game
		ok := true
		for seat := range pair {
			models := [2]*policy.Weights{opponent, opponent}
			models[seat] = w
			gameCtx, cancel := context.WithTimeout(ctx, o.timeout)
			g, err := a.play(gameCtx, seed, i%2 == 1, models)
			cancel()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "discard eval pair=%d seed=%d: %v\n", i+1, seed, err)
				ok = false
				break
			}
			pair[seat] = g
		}
		if !ok {
			continue
		}
		completed++
		var points float64
		for seat, g := range pair {
			score := reward(g.winner, uint8(seat))
			points += score
			switch score {
			case 1:
				wins++
				if seat == 0 {
					first++
				} else {
					second++
				}
			case .5:
				draws++
			default:
				losses++
			}
			decisions += len(g.paths[seat])
			for _, d := range g.paths[seat] {
				if d.activate {
					activations++
				}
			}
		}
		if points > 1 {
			wonPairs++
		} else if points < 1 {
			lostPairs++
		} else {
			splits++
		}
	}
	if completed == 0 {
		return fmt.Errorf("no complete evaluation pairs")
	}
	fmt.Printf("eval=%s pairs=%d/%d W-L-D=%d-%d-%d score=%.1f%% first_wins=%d second_wins=%d pairs_ahead/tied/behind=%d/%d/%d activated=%d/%d\n", label, completed, o.pairs, wins, losses, draws, 100*(float64(wins)+.5*float64(draws))/float64(2*completed), first, second, wonPairs, splits, lostPairs, activations, decisions)
	return nil
}

func run(ctx context.Context, o options) error {
	if o.rounds < 0 || o.games < 1 || o.pairs < 0 || o.epochs < 1 || o.timeout <= 0 || !finite(o.lr) || o.lr <= 0 || o.lr > 1 {
		return fmt.Errorf("invalid options: use -help; games, epochs and timeout must be positive, 0 < lr <= 1")
	}
	if o.weights != "" && (o.rounds != 0 || o.resume != "") {
		return fmt.Errorf("-weights requires -rounds 0 and cannot be combined with -resume")
	}
	if o.rounds == 0 && (o.pairs == 0 || (o.resume == "" && o.weights == "")) {
		return fmt.Errorf("evaluation only requires -eval-pairs and either -resume or -weights")
	}
	var c *checkpoint
	var err error
	switch {
	case o.resume != "":
		c, err = load(o.resume)
		if err != nil {
			return err
		}
	case o.weights != "":
		f, err := os.Open(o.weights)
		if err != nil {
			return err
		}
		w, err := policy.Read(f)
		f.Close()
		if err != nil {
			return err
		}
		c = &checkpoint{Seed: o.seed, Model: *w}
	default:
		c = &checkpoint{Seed: o.seed, Model: *initial(o.seed)}
	}
	if o.rounds > 0 {
		if err := os.MkdirAll(o.out, 0755); err != nil {
			return err
		}
	}
	a, err := openArena(o.root, o.decks)
	if err != nil {
		return err
	}
	defer a.env.Close()
	fmt.Printf("EDOPBot v1.21.0 / YGOPro: %s vs %s; seed=%d start_round=%d eval_seed=%d\n", a.decks[0].Name, a.decks[1].Name, c.Seed, c.Round, o.evalSeed)
	if o.rounds > 0 {
		tr, err := newTrainer()
		if err != nil {
			return err
		}
		defer tr.close()
		fmt.Printf("GoMLX CPU: epochs=%d batch=%d lr=%g output=%s\n", o.epochs, batchSize, o.lr, o.out)
		for i := 0; i < o.rounds; i++ {
			for _, ext := range []string{".bin", ".ckpt"} {
				path := filepath.Join(o.out, fmt.Sprintf("round-%04d%s", c.Round+1, ext))
				if _, err := os.Stat(path); err == nil {
					return fmt.Errorf("%s already exists: choose a new -out or -resume the latest checkpoint", path)
				} else if !os.IsNotExist(err) {
					return err
				}
			}
			if err := trainRound(ctx, a, tr, c, o); err != nil {
				return err
			}
		}
	}
	if o.pairs > 0 {
		if err := evaluate(ctx, a, &c.Model, initial(c.Seed), "initial", o); err != nil {
			return err
		}
		return evaluate(ctx, a, &c.Model, nil, "stock", o)
	}
	return nil
}
