package main

import (
	"bytes"
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopbot/chainppo/policy"
	"edopbot/internal/protocol"
	"edopbot/internal/state"
)

func TestOnlyOptionalSingleEffect(t *testing.T) {
	ch := protocol.ChainItem{Code: 14558127}
	for _, p := range []protocol.SelectChainPrompt{
		{}, {Forced: true, Chains: []protocol.ChainItem{ch}},
		{Chains: []protocol.ChainItem{ch, ch}}, {SpeCount: 0x7f, Chains: []protocol.ChainItem{ch}},
		{Chains: []protocol.ChainItem{{Code: 1, ClientMode: 1}}}, {Chains: []protocol.ChainItem{{}}},
	} {
		if eligible(&p) {
			t.Errorf("unexpected policy decision: %+v", p)
		}
	}
	if !eligible(&protocol.SelectChainPrompt{Chains: []protocol.ChainItem{ch}}) {
		t.Fatal("skipped optional effect")
	}
}

func TestPolicyVisibility(t *testing.T) {
	p := &protocol.SelectChainPrompt{Chains: []protocol.ChainItem{{Code: 14558127}}}
	b := state.NewBoardState()
	b.Players[1].Hand = []state.CardInstance{{Code: 100}}
	b.Players[1].SZone[0] = &state.CardInstance{Code: 400, Position: protocol.PosFaceDownDefense}
	before := observation(b, p, nil, nil)
	b.Players[1].Hand[0].Code = 200
	b.Players[1].SZone[0].Code = 500
	if before != observation(b, p, nil, nil) {
		t.Fatal("hidden card identity affected the observation")
	}
	b.CurrentChain = []state.ChainLink{{Code: 300, Controller: 1}}
	if before == observation(b, p, nil, nil) {
		t.Fatal("public chain was ignored")
	}
}

func TestLearnerOwnership(t *testing.T) {
	g := game{winner: 1, paths: [2][]decision{{{value: .3}}, {{value: .2}, {value: .4}}}}
	if rows := g.learnerRows(nil, 0); len(rows) != 2 || rows[1].target != 1 {
		t.Fatal("frozen seat contributed or wrong reward")
	}
	if rows := g.learnerRows(nil, -1); len(rows) != 3 || rows[0].target != 0 || rows[2].target != 1 {
		t.Fatal("seat rewards crossed")
	}
	g.winner = 2
	if rows := g.learnerRows(nil, 1); len(rows) != 1 || rows[0].target != .5 {
		t.Fatal("incorrect draw target")
	}
}

func TestCheckpointAndExport(t *testing.T) {
	dir := t.TempDir()
	c := &checkpoint{Round: 7, Seed: 42, Model: *initial(42)}
	c.History[1] = *initial(12)
	c.Optimizer.step(&c.Model, initial(89), .001)
	if err := c.save(dir); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "round-0007")
	loaded, err := load(base + ".ckpt")
	if err != nil {
		t.Fatal(err)
	}
	if *loaded != *c {
		t.Fatal("resume lost state")
	}
	data, err := os.ReadFile(base + ".bin")
	if err != nil {
		t.Fatal(err)
	}
	model, err := policy.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if *model != c.Model {
		t.Fatal("wrong inference weights")
	}
	if _, err := load(base + ".bin"); err == nil {
		t.Fatal("accepted inference file as training state")
	}
	if _, err := policy.Read(bytes.NewReader(data[:len(data)-1])); err == nil {
		t.Fatal("accepted truncated export")
	}
	data[0] ^= 1
	if _, err := policy.Read(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted wrong version")
	}
	// Verify identical Adam continuation after a round trip, including moments.
	grad := policy.New(rand.New(rand.NewPCG(44, 0)))
	c.Optimizer.step(&c.Model, grad, .001)
	loaded.Optimizer.step(&loaded.Model, grad, .001)
	if *loaded != *c {
		t.Fatal("divergent continuation")
	}
}

func TestNativeSelfPlay(t *testing.T) {
	root := os.Getenv("CHAINPPO_TEST_ROOT")
	if root == "" {
		t.Skip("set CHAINPPO_TEST_ROOT to an indexed EDOProMod runtime")
	}
	o := options{root: root, out: t.TempDir(), seed: 270102, rounds: 1, games: 4, epochs: 2, lr: .001, timeout: 20 * time.Second,
		decks: [2]string{"deck/[Tactical-Try Deck] Exorcist Angels Exosister.ydk", "deck/[Tactical-Try Deck] Eldlich the Conqueror.ydk"}}
	if err := run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	first, err := load(filepath.Join(o.out, "round-0001.ckpt"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Model.Actor == initial(o.seed).Actor || first.Model.Critic == initial(o.seed).Critic {
		t.Fatal("network heads did not update")
	}
	o.resume = filepath.Join(o.out, "round-0001.ckpt")
	o.pairs = 1
	if err := run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	next, err := load(filepath.Join(o.out, "round-0002.ckpt"))
	if err != nil {
		t.Fatal(err)
	}
	if next.Optimizer.Steps <= first.Optimizer.Steps || next.History[1] != first.Model {
		t.Fatal("missing optimizer or opponent progression")
	}
}
