// Command compare plays paired games between two EDOPBot search
// revisions. Build with build.ps1; the reference package is supplied at build time.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	old "edopbot/compare/reference"
	"edopbot/internal/botrunner"
	"edopbot/internal/deckbuilder"
	"edopbot/internal/ocgcore"
	"edopbot/internal/protocol"
	"edopbot/internal/search"
	"edopbot/internal/state"
)

type contest struct {
	env      *ocgcore.Env
	pool     *ocgcore.WorkerPool
	budget   time.Duration
	current  *search.CardLookup
	previous *old.CardLookup
}

// The actor has its own filtered board. The controller only switches which
// policy is called. The engine seed and both deck orders stay fixed.
func (c contest) play(cfg ocgcore.DuelConfig, decks [2]*deckbuilder.Deck, actor int, visits *[2]int) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second+360*c.budget)
	defer cancel()
	d, err := c.env.NewDuel(cfg)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	dialect := d.ProtocolDialect()
	current := search.NewEngine(c.pool, c.current, search.Config{ThinkBudget: c.budget})
	previous := old.NewEngine(c.pool, c.previous, old.Config{ThinkBudget: c.budget})
	curView := &search.LiveContext{SelfMainDeck: decks[actor].Main, SelfExtraDeck: decks[actor].Extra}
	oldView := &old.LiveContext{SelfMainDeck: decks[1-actor].Main, SelfExtraDeck: decks[1-actor].Extra}
	boards := [2]*state.BoardState{state.NewBoardState(), state.NewBoardState()}
	guards := [2]*botrunner.IdleCycleDetector{botrunner.NewIdleCycleDetector(), botrunner.NewIdleCycleDetector()}
	for seat, b := range boards {
		b.SelfPlayer = uint8(seat)
		for j := range decks {
			b.Players[j].LP = int32(cfg.LP[j])
			b.Players[j].DeckCount = len(cfg.MainDeck[j])
		}
	}
	for range 5000 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		res, err := d.Step()
		if err != nil {
			return 0, err
		}
		if res.Status == ocgcore.StatusError || res.Status == ocgcore.StatusRetry {
			return 0, fmt.Errorf("core status %d", res.Status)
		}
		frames, err := protocol.SplitCoreBatch(res.Messages)
		if err != nil {
			return 0, err
		}
		var p protocol.Prompt
		for _, m := range frames {
			switch {
			case m.Type == protocol.MsgWin:
				if len(m.Body) < 2 || m.Body[0] > 2 {
					return 0, fmt.Errorf("invalid outcome")
				}
				if m.Body[0] == 2 {
					return 0, nil
				}
				if int(m.Body[0]) == actor {
					return 1, nil
				}
				return -1, nil
			case m.Type == protocol.MsgRetry:
				return 0, fmt.Errorf("rejected command")
			case protocol.IsPromptMsgType(m.Type):
				p, err = protocol.DecodePromptWithDialect(m, dialect)
				if err != nil {
					return 0, err
				}
				protocol.MaskSelection(p)
			default:
				for seat, b := range boards {
					if visible, ok := protocol.ViewerMessageWithDialect(m, byte(seat), dialect); ok {
						b.ApplyMsgWithDialect(visible, dialect)
						if seat == actor {
							current.BeliefTracker().ObserveProtocolMsg(visible, dialect, b, byte(seat), c.current)
						} else {
							previous.BeliefTracker().ObserveProtocolMsg(visible, dialect, b, byte(seat), c.previous)
						}
					}
				}
			}
		}
		if p == nil && res.Status == ocgcore.StatusContinue {
			continue
		}
		if p == nil || p.Player() > 1 || res.Status == ocgcore.StatusEnd {
			return 0, fmt.Errorf("no prompt or result after message %d", res.LastMsgType)
		}
		side := int(p.Player())
		b := boards[side]
		var resp []byte
		if side == actor {
			r, err := current.ChooseAction(ctx, b, p, nil, nil, curView)
			if err != nil {
				return 0, err
			}
			resp = r.Response
			visits[0] += r.Simulations
		} else {
			r, err := previous.ChooseAction(ctx, b, p, nil, nil, oldView)
			if err != nil {
				return 0, err
			}
			resp = r.Response
			visits[1] += r.Simulations
		}
		if len(resp) == 0 {
			return 0, fmt.Errorf("empty response for %d", p.MsgType())
		}
		if idle, ok := p.(*protocol.SelectIdleCmdPrompt); ok {
			if alt, replace := guards[side].Check(b, idle, resp); replace {
				resp = alt
			}
		}
		if err := d.Respond(resp); err != nil {
			return 0, err
		}
		if ch, ok := p.(*protocol.SelectChainPrompt); !ok || len(ch.Chains) > 0 {
			botrunner.RecordDecision(b, p, resp, c.current)
		}
	}
	return 0, fmt.Errorf("step limit")
}

type result struct {
	Simulations [2]int    `json:"simulations"` // current, previous across the two games
	Seed        uint64    `json:"seed"`
	Decks       [2]string `json:"decks"`
	Outcomes    [2]int    `json:"outcomes"` // +1 win, 0 draw, -1 loss for the new engine, first then second
	Error       string    `json:"error,omitempty"`
}

func run() error {
	root := flag.String("root", "", "indexed EDOProMod runtime")
	seed := flag.Uint64("seed", 1, "independent schedule seed")
	repeat := flag.Int("cycles", 1, "complete cycles of the ordered matchups")
	focus := flag.String("focus", "", "comma-separated deck name fragments; keep matchups involving any of these decks")
	budget := flag.Duration("think", 0, "equal search budget per player (0 uses tactical scoring only)")
	workers := flag.Int("workers", 2, "simulation workers shared by both players when search is enabled")
	part := flag.Int("part", 0, "zero-based schedule partition")
	parts := flag.Int("parts", 1, "number of processes sharing a schedule")
	flag.Parse()
	if *root == "" || *repeat < 1 {
		return fmt.Errorf("supply -root and positive -cycles")
	}
	if *budget < 0 || *workers < 1 || *parts < 1 || *part < 0 || *part >= *parts {
		return fmt.Errorf("invalid think budget, worker count or partition")
	}
	matches := func(name string) bool {
		if *focus == "" {
			return true
		}
		for _, s := range strings.Split(*focus, ",") {
			if term := strings.TrimSpace(s); term != "" && strings.Contains(strings.ToLower(name), strings.ToLower(term)) {
				return true
			}
		}
		return false
	}
	var decks []*deckbuilder.Deck
	err := filepath.WalkDir(filepath.Join(*root, "deck"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(path), ".ydk") {
			return nil
		}
		deck, err := deckbuilder.LoadYDK(path)
		if err != nil {
			return err
		}
		if len(deck.Main) < 40 || len(deck.Main) > 60 || len(deck.Extra) > 15 {
			return fmt.Errorf("invalid deck: %s", path)
		}
		decks = append(decks, deck)
		return nil
	})
	if err != nil {
		return err
	}
	if len(decks) == 0 {
		return fmt.Errorf("no decks")
	}
	index := filepath.Join(*root, "config", "card_index_ygopro.db")
	if _, err = os.Stat(index); err != nil {
		return err
	}
	var c contest
	c.current, err = search.LoadCardLookup(index)
	if err != nil {
		return err
	}
	c.previous, err = old.LoadCardLookup(index)
	if err != nil {
		return err
	}
	core := filepath.Join(*root, "profiles", "ygopro")
	c.env, err = ocgcore.NewEnvWithOptions(filepath.Join(core, "cards.cdb"), filepath.Join(core, "script"), ocgcore.EnvOptions{Core: ocgcore.CoreYGOPro, CoreDLLPath: filepath.Join(core, "ocgcore_ygopro64.dll")})
	if err != nil {
		return err
	}
	defer c.env.Close()
	c.budget = *budget
	if c.budget > 0 {
		c.pool, err = ocgcore.NewWorkerPool(c.env, *workers)
		if err != nil {
			return err
		}
		defer c.pool.Close()
	}
	enc := json.NewEncoder(os.Stdout)
	var won, lost, draw, excluded, indexInSchedule int
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rng := rand.New(rand.NewPCG(*seed, 0))
	for range *repeat {
		for _, first := range decks {
			for _, second := range decks {
				r := result{Seed: rng.Uint64(), Decks: [2]string{first.Name, second.Name}}
				if !matches(first.Name) && !matches(second.Name) {
					continue
				}
				indexInSchedule++
				if (indexInSchedule-1)%*parts != *part {
					continue
				}
				roster := [2]*deckbuilder.Deck{first, second}
				deal := rand.New(rand.NewPCG(r.Seed, 0))
				cfg := ocgcore.DuelConfig{LP: [2]uint32{8000, 8000}, StartHand: [2]uint32{5, 5}, DrawCount: [2]uint32{1, 1}, Flags: protocol.DuelModeMR5}
				for i, d := range roster {
					cfg.Seed[i*2], cfg.Seed[i*2+1] = deal.Uint64(), deal.Uint64()
					cfg.MainDeck[i] = deckbuilder.ShuffledMain(d.Main, cfg.Seed[i*2], cfg.Seed[i*2+1])
					cfg.ExtraDeck[i] = d.Extra
				}
				for seat := range 2 {
					r.Outcomes[seat], err = c.play(cfg, roster, seat, &r.Simulations)
					if err != nil {
						r.Error = err.Error()
						break
					}
				}
				if err := enc.Encode(r); err != nil {
					return err
				}
				if r.Error != "" {
					excluded++
					continue
				}
				for _, v := range r.Outcomes {
					switch v {
					case 1:
						won++
					case -1:
						lost++
					default:
						draw++
					}
				}
			}
		}
	}
	fmt.Fprintf(os.Stderr, "decks=%d seed=%d W/L/D=%d/%d/%d incomplete_pairs=%d\n", len(decks), *seed, won, lost, draw, excluded)
	if won+lost+draw == 0 {
		return fmt.Errorf("no complete pairs")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
