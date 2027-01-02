package main

import (
	"math"
	"math/rand/v2"
	"testing"

	"edopbot/chainppo/policy"
)

func TestSeatReturns(t *testing.T) {
	win := []decision{{value: .2}, {value: .4}}
	lose := []decision{{value: .6}}
	finish(win, 1)
	finish(lose, 0)
	if math.Abs(win[0].advantage-.794) > 1e-8 || win[1].target != 1 || lose[0].advantage != -.6 || lose[0].target != 0 {
		t.Fatal(win, lose)
	}
}

func TestPPOUpdate(t *testing.T) {
	tr, err := newTrainer("cpu")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.close()
	rng := rand.New(rand.NewPCG(3, 4))
	w := policy.New(rng)
	var x policy.Observation
	x[0], x[57] = .1, 1
	before, _ := w.Predict(&x)
	rows := make([]decision, defaultBatchSize+17)
	for i := range rows {
		rows[i] = sample(w, x, rng)
		reward := 0.0
		if rows[i].activate {
			reward = 1
		}
		finish(rows[i:i+1], reward)
	}
	opt := new(adam)
	m, err := tr.update(w, opt, rows, 3, .001, rng)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := w.Predict(&x)
	t.Logf("reward activation: probability %.5f -> %.5f; steps=%d KL=%.6f", before, after, opt.Steps, m.kl)
	if after <= before || opt.Steps != 6 || m.kl <= 0 || !w.Valid() {
		t.Fatal("policy failed to learn rewarded action")
	}
	if _, err := tr.update(w, opt, rows, 1, .001, rng); err == nil {
		t.Fatal("accepted stale rollout")
	}
}

func TestPPOClip(t *testing.T) {
	tr, err := newTrainer("cpu")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.close()
	// At p=.5, the ratio is 2 on the winning sample and .625 on the losing one.
	// Both fall beyond the improving boundary. The actor gradient must be zero.
	rows := []decision{{activate: true, logp: math.Log(.25), advantage: 1, target: .5}, {activate: false, logp: math.Log(.8), advantage: -1, target: .5}}
	m, grad, err := tr.batch(new(policy.Weights), rows, false)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(m.actor+.2) > 1e-5 || math.Abs(float64(grad.ActorBias[0])) > 1e-6 || math.Abs(m.entropy-math.Log(2)) > 1e-5 {
		t.Fatal(m, grad.ActorBias)
	}
}
