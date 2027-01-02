package main

import (
	"context"
	"encoding/gob"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"edopbot/chainppo/policy"
)

// The classic DLL serializes core calls and uses process-wide callbacks. Each
// worker owns a separate DLL; only the parent updates and saves the network.
type rolloutWorker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	enc *gob.Encoder
	dec *gob.Decoder
}

type rolloutPool struct {
	workers []rolloutWorker
	decks   int
}

type match struct {
	Seed             uint64
	First, Second    int
	Frozen, Snapshot int
}

type request struct {
	Current *policy.Weights
	Past    *[6]policy.Weights
	Matches []match
}

type trainingRow struct {
	X                              policy.Observation
	Active                         bool
	LogP, Value, Advantage, Target float64
	Choice                         choiceData
}

type response struct {
	Completed int
	Rows      []trainingRow
}

type deckRecord struct {
	wins, losses, draws    int
	activations, decisions int
}

// A complete pair uses the candidate in seat 0, then in seat 1. A mirror
// contributes two results to the same deck, one from each starting position.
func recordPair(records []deckRecord, m match, pair [2]game) {
	for seat, id := range [2]int{m.First, m.Second} {
		g, r := pair[seat], &records[id]
		switch reward(g.winner, uint8(seat)) {
		case 1:
			r.wins++
		case 0:
			r.losses++
		default:
			r.draws++
		}
		for _, d := range g.paths[seat] {
			if d.choice.Kind != "" {
				continue
			}
			r.decisions++
			if d.activate {
				r.activations++
			}
		}
	}
}

func rosterFiles(root, folder string) ([]string, error) {
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(root, folder)
	}
	dir, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	var files []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".ydk") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) < 2 {
		return nil, fmt.Errorf("need at least two YDKs under %s", dir)
	}
	return files, nil
}

func startPool(ctx context.Context, o options) (*rolloutPool, error) {
	if o.workers < 1 || o.workers > o.games || o.workers > 32 {
		return nil, fmt.Errorf("worker count must be between 1 and min(games,32)")
	}
	files, err := rosterFiles(o.root, o.roster)
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	p := &rolloutPool{decks: len(files)}
	fmt.Printf("Roster: %d decks, %d workers\n", len(files), o.workers)
	for i, name := range files {
		fmt.Printf("deck=%d %s\n", i, filepath.Base(name))
	}
	for range o.workers {
		cmd := exec.CommandContext(ctx, exe, "-root", o.root, "-game-timeout", o.timeout.String())
		cmd.Env = append(os.Environ(), "CHAINPPO_WORKER=1", "GOMAXPROCS=1")
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			p.close()
			return nil, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			in.Close()
			p.close()
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			in.Close()
			out.Close()
			p.close()
			return nil, err
		}
		w := rolloutWorker{cmd, in, gob.NewEncoder(in), gob.NewDecoder(out)}
		p.workers = append(p.workers, w)
		if err = w.enc.Encode(files); err != nil {
			p.close()
			return nil, err
		}
	}
	return p, nil
}

func (p *rolloutPool) close() {
	for _, w := range p.workers {
		w.in.Close()
	}
	for _, w := range p.workers {
		w.cmd.Wait()
	}
}

// Each complete cycle visits all n*n ordered matchups (including mirrors).
// The order is independent of process scheduling and survives round resumes.
func schedule(seed, round uint64, n, count int, rng *rand.Rand) []match {
	cycle := uint64(n * n)
	batch := make([]match, count)
	var order []int
	for i := range batch {
		index := round*uint64(count) + uint64(i)
		if i == 0 || index%cycle == 0 {
			order = rand.New(rand.NewPCG(seed^0xacc1, index/cycle)).Perm(n * n)
		}
		pair := order[index%cycle]
		m := match{Seed: rng.Uint64(), First: pair / n, Second: pair % n, Frozen: -1}
		if round > 0 && rng.IntN(4) == 0 {
			m.Frozen = rng.IntN(2)
			m.Snapshot = rng.IntN(int(min(round, 6)))
		}
		batch[i] = m
	}
	return batch
}

func (p *rolloutPool) collect(ctx context.Context, c *checkpoint, count int, rng *rand.Rand) ([]decision, int, error) {
	jobs := schedule(c.Seed, c.Round, p.decks, count, rng)
	n := len(p.workers)
	replies := make([]response, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i, w := range p.workers {
		wg.Go(func() {
			part := jobs[i*count/n : (i+1)*count/n]
			if err := w.enc.Encode(request{&c.Model, &c.History, part}); err != nil {
				errs[i] = err
				return
			}
			if err := w.dec.Decode(&replies[i]); err != nil {
				errs[i] = err
				return
			}
			if replies[i].Completed != len(part) {
				errs[i] = fmt.Errorf("completed %d/%d games", replies[i].Completed, len(part))
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var rows []decision
	for i, reply := range replies {
		if errs[i] != nil {
			return nil, 0, fmt.Errorf("worker %d: %w", i, errs[i])
		}
		for _, r := range reply.Rows {
			rows = append(rows, decision{r.X, r.Active, r.LogP, r.Value, r.Advantage, r.Target, r.Choice})
		}
	}
	historical := 0
	for _, m := range jobs {
		if m.Frozen >= 0 {
			historical++
		}
	}
	return rows, historical, nil
}

func serveRollouts(o options) error {
	dec, enc := gob.NewDecoder(os.Stdin), gob.NewEncoder(os.Stdout)
	var names []string
	if err := dec.Decode(&names); err != nil {
		return err
	}
	a, err := openArena(o.root, names)
	if err != nil {
		return err
	}
	defer a.env.Close()
	for {
		var req request
		if err := dec.Decode(&req); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		var reply response
		for _, m := range req.Matches {
			a.decks[0], a.decks[1] = a.roster[m.First], a.roster[m.Second]
			models := [2]*policy.Weights{req.Current, req.Current}
			if m.Frozen >= 0 {
				models[m.Frozen] = &req.Past[m.Snapshot]
			}
			// Replace an incomplete game with a fresh deal of the same matchup.
			for attempt := 0; ; attempt++ {
				ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
				g, err := a.play(ctx, m.Seed+uint64(attempt), false, models)
				cancel()
				if err != nil {
					fmt.Fprintf(os.Stderr, "discard decks=%d/%d seed=%d: %v\n", m.First, m.Second, m.Seed+uint64(attempt), err)
					if attempt >= 7 {
						return fmt.Errorf("too many incomplete duels: %w", err)
					}
					continue
				}
				for _, r := range g.learnerRows(nil, m.Frozen) {
					reply.Rows = append(reply.Rows, trainingRow{r.x, r.activate, r.logp, r.value, r.advantage, r.target, r.choice})
				}
				reply.Completed++
				break
			}
		}
		if err := enc.Encode(reply); err != nil {
			return err
		}
	}
}
