package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"

	"edopbot/chainppo/policy"
	"edopbot/internal/botrunner"
	"edopbot/internal/carddb"
	"edopbot/internal/deckbuilder"
	"edopbot/internal/ocgcore"
	"edopbot/internal/protocol"
	"edopbot/internal/search"
	"edopbot/internal/state"
)

type arena struct {
	env    *ocgcore.Env
	lookup *search.CardLookup
	decks  [2]*deckbuilder.Deck
}

func openArena(root string, names [2]string) (*arena, error) {
	var a arena
	for i, name := range names {
		if !filepath.IsAbs(name) {
			name = filepath.Join(root, name)
		}
		d, err := deckbuilder.LoadYDK(name)
		if err != nil {
			return nil, err
		}
		if len(d.Main) < 40 || len(d.Main) > 60 || len(d.Extra) > 15 {
			return nil, fmt.Errorf("invalid deck size: %s", name)
		}
		a.decks[i] = d
	}
	core := filepath.Join(root, "profiles", "ygopro")
	index := filepath.Join(root, "config", "card_index_ygopro.db")
	// Avoid SQLite creating an empty database in a runtime without an index.
	if _, err := os.Stat(index); err != nil {
		return nil, err
	}
	lookup, err := search.LoadCardLookup(index)
	if err != nil {
		return nil, fmt.Errorf("load YGOPro index: %w", err)
	}
	a.lookup = lookup
	for _, d := range a.decks {
		for _, pile := range [][]uint32{d.Main, d.Extra} {
			for _, code := range pile {
				if lookup.Get(code) == nil {
					return nil, fmt.Errorf("card %d missing from YGOPro index", code)
				}
			}
		}
	}
	a.env, err = ocgcore.NewEnvWithOptions(filepath.Join(core, "cards.cdb"), filepath.Join(core, "script"), ocgcore.EnvOptions{
		Core: ocgcore.CoreYGOPro, CoreDLLPath: filepath.Join(core, "ocgcore_ygopro64.dll"),
	})
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func eligible(p *protocol.SelectChainPrompt) bool {
	return !p.Forced && p.SpeCount != 0x7f && len(p.Chains) == 1 && p.Chains[0].ClientMode == 0 && p.Chains[0].Code != 0
}

// Each of the two effect blocks describes a public card role, location, and
// a small categorical bucket for its particular effect, never a raw ID scalar.
func effect(dst []float32, lookup *search.CardLookup, code uint32, desc uint64, location uint8) {
	if cd := lookup.Get(code); cd != nil {
		for _, role := range carddb.AllRoles {
			if cd.RoleMask.Has(role.Mask) {
				dst[role.Index] = 1
			}
		}
	}
	for bit := 0; bit < 8; bit++ {
		if location&(1<<bit) != 0 {
			dst[12+bit] = 1
		}
	}
	if code != 0 {
		dst[20+(uint64(code)*31+desc)%12] = 1
	}
}

func observation(st *state.BoardState, p *protocol.SelectChainPrompt, lookup *search.CardLookup, belief *search.BeliefTracker) policy.Observation {
	var x policy.Observation
	base := search.ExtractVisibleGBDTFeatures(st, p.PlayerID, lookup, belief)
	for i, v := range base {
		x[i] = v / (1 + max(v, -v))
	}
	ch := p.Chains[0]
	flag := func(i int, b bool) {
		if b {
			x[i] = 1
		}
	}
	x[52] = float32(min(len(st.CurrentChain), 8)) / 8
	flag(53, p.SpeCount != 0)
	flag(54, st.PendingAttack)
	flag(55, st.ActivatedThisTurn[ch.Code] > 0)
	flag(56, st.OppNormalSummoned)
	x[57] = float32(min(st.OppExtraSummons, 8)) / 8
	x[58] = float32(min(st.OpponentInterruptionCount, 8)) / 8
	flag(59, st.LingeringDrawActive[1-p.PlayerID] > 0)
	for _, code := range st.OppKnownHand[1-p.PlayerID] {
		if cd := lookup.Get(code); cd != nil {
			flag(60, cd.RoleMask.Has(carddb.RoleStarter))
			flag(61, cd.RoleMask.Has(carddb.RoleHandTrap))
		}
	}
	effect(x[64:96], lookup, ch.Code, ch.Desc, ch.Loc.Location)
	if n := len(st.CurrentChain); n > 0 {
		top := st.CurrentChain[n-1]
		flag(62, top.Controller != p.PlayerID)
		flag(63, top.Negated)
		effect(x[96:], lookup, top.Code, top.Desc, top.Location)
	}
	return x
}

type seat struct {
	board  *state.BoardState
	engine *search.Engine
	live   *search.LiveContext
	guard  *botrunner.IdleCycleDetector
	model  *policy.Weights // nil selects unmodified EDOPBot
	rng    *rand.Rand
	path   []decision
}

func (s *seat) choose(ctx context.Context, p protocol.Prompt, lookup *search.CardLookup) ([]byte, error) {
	if ch, ok := p.(*protocol.SelectChainPrompt); ok {
		if len(ch.Chains) == 0 && !ch.Forced {
			return protocol.EncodeI32Response(-1), nil
		}
		if s.model != nil && eligible(ch) {
			d := sample(s.model, observation(s.board, ch, lookup, s.engine.BeliefTracker()), s.rng)
			s.path = append(s.path, d)
			if d.activate {
				return protocol.EncodeI32Response(0), nil
			}
			return protocol.EncodeI32Response(-1), nil
		}
	}
	res, err := s.engine.ChooseAction(ctx, s.board, p, nil, nil, s.live)
	if err != nil {
		return nil, err
	}
	if idle, ok := p.(*protocol.SelectIdleCmdPrompt); ok {
		if override, tripped := s.guard.Check(s.board, idle, res.Response); tripped {
			return override, nil
		}
	}
	return res.Response, nil
}

type game struct {
	winner uint8
	paths  [2][]decision
}

// A retry, timeout or end without a winner discards the whole trajectory:
// no rejected action or invented draw can contribute to the policy loss.
func (a *arena) play(ctx context.Context, seed uint64, swapDecks bool, models [2]*policy.Weights) (game, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	decks := a.decks
	if swapDecks {
		decks[0], decks[1] = decks[1], decks[0]
	}
	rng := rand.New(rand.NewPCG(seed, 0))
	cfg := ocgcore.DuelConfig{Flags: protocol.DuelModeMR5, LP: [2]uint32{8000, 8000}, StartHand: [2]uint32{5, 5}, DrawCount: [2]uint32{1, 1}}
	var seats [2]seat
	for i, d := range decks {
		cfg.Seed[2*i], cfg.Seed[2*i+1] = rng.Uint64(), rng.Uint64()
		cfg.MainDeck[i] = deckbuilder.ShuffledMain(d.Main, cfg.Seed[2*i], cfg.Seed[2*i+1])
		cfg.ExtraDeck[i] = d.Extra
		board := state.NewBoardState()
		board.SelfPlayer = uint8(i)
		for j := range decks {
			board.Players[j].LP = 8000
			board.Players[j].DeckCount = len(decks[j].Main)
		}
		// No simulation pool: non-policy prompts use EDOPBot's tactical rules.
		seats[i] = seat{
			board: board, engine: search.NewEngine(nil, a.lookup, search.Config{}),
			guard: botrunner.NewIdleCycleDetector(),
			live:  &search.LiveContext{SelfMainDeck: d.Main, SelfExtraDeck: d.Extra},
			model: models[i], rng: rand.New(rand.NewPCG(seed, uint64(i+1))),
		}
	}
	duel, err := a.env.NewDuel(cfg)
	if err != nil {
		return game{}, err
	}
	defer duel.Close()
	dialect := duel.ProtocolDialect()
	for step := 0; step < 5000; step++ {
		if err := ctx.Err(); err != nil {
			return game{}, err
		}
		result, err := duel.Step()
		if err != nil {
			return game{}, err
		}
		if result.Status == ocgcore.StatusRetry || result.Status == ocgcore.StatusError {
			return game{}, fmt.Errorf("core status %d on step %d", result.Status, step)
		}
		frames, err := protocol.SplitCoreBatch(result.Messages)
		if err != nil {
			return game{}, err
		}
		var p protocol.Prompt
		for _, f := range frames {
			switch {
			case f.Type == protocol.MsgRetry:
				return game{}, fmt.Errorf("core retry on step %d", step)
			case f.Type == protocol.MsgWin:
				if len(f.Body) < 2 || f.Body[0] > 2 {
					return game{}, fmt.Errorf("invalid result")
				}
				return game{winner: f.Body[0], paths: [2][]decision{seats[0].path, seats[1].path}}, nil
			case protocol.IsPromptMsgType(f.Type):
				p, err = protocol.DecodePromptWithDialect(f, dialect)
				if err != nil {
					return game{}, err
				}
				protocol.MaskSelection(p)
			default:
				for i := range seats {
					if visible, ok := protocol.ViewerMessageWithDialect(f, uint8(i), dialect); ok {
						s := &seats[i]
						s.board.ApplyMsgWithDialect(visible, dialect)
						s.engine.BeliefTracker().ObserveProtocolMsg(visible, dialect, s.board, uint8(i), a.lookup)
					}
				}
			}
		}
		// The classic core also queues PROCESSOR_WAIT after a display-only
		// hint. Advance without sending any response to that notification.
		if p == nil && (result.Status == ocgcore.StatusContinue ||
			(result.Status == ocgcore.StatusAwaiting && result.LastMsgType == protocol.MsgHint)) {
			continue
		}
		if p == nil || p.Player() > 1 || result.Status == ocgcore.StatusEnd {
			return game{}, fmt.Errorf("missing prompt or result on step %d (status=%d last_msg=%d frames=%d)", step, result.Status, result.LastMsgType, len(frames))
		}
		s := &seats[p.Player()]
		resp, err := s.choose(ctx, p, a.lookup)
		if err != nil {
			return game{}, err
		}
		if len(resp) == 0 {
			return game{}, fmt.Errorf("empty response to prompt %d", p.MsgType())
		}
		if err = duel.Respond(resp); err != nil {
			return game{}, err
		}
		if ch, ok := p.(*protocol.SelectChainPrompt); !ok || len(ch.Chains) != 0 {
			botrunner.RecordDecision(s.board, p, resp, a.lookup)
		}
	}
	return game{}, fmt.Errorf("duel exceeded 5000 steps")
}
