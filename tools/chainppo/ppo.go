package main

import (
	"fmt"
	"math"
	"math/rand/v2"

	"edopbot/chainppo/policy"
	"github.com/gomlx/compute"
	"github.com/gomlx/compute/gobackend"
	"github.com/gomlx/gomlx/core/autodiff"
	g "github.com/gomlx/gomlx/core/graph"
	"github.com/gomlx/gomlx/core/tensors"
)

const batchSize = 128

type decision struct {
	x                 policy.Observation
	activate          bool
	logp, value       float64
	advantage, target float64
}

func sample(w *policy.Weights, x policy.Observation, rng *rand.Rand) decision {
	p, v := w.Predict(&x)
	d := decision{x: x, value: v, activate: rng.Float64() < p}
	if !d.activate {
		p = 1 - p
	}
	d.logp = math.Log(p)
	return d
}

// A trajectory contains a single seat in one finished duel. Only its final
// decision receives the game reward. gamma=1, lambda=0.99, terminal value=0.
func finish(path []decision, score float64) {
	next, adv := score, 0.0
	for i := len(path) - 1; i >= 0; i-- {
		d := &path[i]
		adv = next - d.value + 0.99*adv
		d.advantage = adv
		d.target = d.value + adv
		next = d.value
	}
}

func normalize(rows []decision) {
	var mean, variance float64
	for i := range rows {
		mean += rows[i].advantage
	}
	mean /= float64(len(rows))
	for i := range rows {
		d := rows[i].advantage - mean
		variance += d * d
	}
	if variance < 1e-12 {
		return
	}
	scale := math.Sqrt(variance/float64(len(rows)) + 1e-8)
	for i := range rows {
		rows[i].advantage = (rows[i].advantage - mean) / scale
	}
}

// Inputs: observations, action sign (+1 activate, -1 pass), old log-prob,
// advantage, value target, averaging mask, then the eight policy tensors.
func lossGraph(in []*g.Node) []*g.Node {
	x := g.Reshape(in[0], batchSize, policy.Inputs)
	sign, old, adv, target, mask := in[1], in[2], in[3], in[4], in[5]
	w := in[6:]
	linear := func(x, matrix, bias *g.Node, from, to int) *g.Node {
		y := g.MatMul(x, g.Reshape(matrix, from, to))
		return g.Add(y, g.BroadcastToDims(g.Reshape(bias, 1, to), batchSize, to))
	}
	h := g.Tanh(linear(x, w[0], w[1], policy.Inputs, policy.Hidden))
	z := g.Tanh(linear(h, w[2], w[3], policy.Hidden, policy.Last))
	head := func(i int) *g.Node { return g.Reshape(linear(z, w[i], w[i+1], policy.Last, 1), batchSize) }
	logit := g.ClipScalar(head(4), -12, 12)
	value := g.Sigmoid(head(6))
	logp := g.Neg(g.Log1p(g.Exp(g.Neg(g.Mul(sign, logit)))))
	ratio := g.Exp(g.Sub(logp, old))
	mean := func(n *g.Node) *g.Node { return g.ReduceSum(g.Mul(mask, n)) }
	actor := g.Neg(mean(g.Min(g.Mul(adv, ratio), g.Mul(adv, g.ClipScalar(ratio, 0.8, 1.2)))))
	critic := mean(g.Square(g.Sub(value, target)))
	entropy := mean(g.Sub(g.Log1p(g.Exp(logit)), g.Mul(logit, g.Sigmoid(logit))))
	loss := g.Sub(g.Add(actor, critic), g.MulScalar(entropy, 0.01))
	return append([]*g.Node{actor, critic, entropy, logp, value}, autodiff.Gradient(loss, w...)...)
}

type trainer struct {
	backend compute.Backend
	exec    *g.Exec
}

func newTrainer() (*trainer, error) {
	backend, err := gobackend.New("")
	if err != nil {
		return nil, err
	}
	exec, err := g.NewExec(backend, lossGraph)
	if err != nil {
		backend.Finalize()
		return nil, err
	}
	return &trainer{backend, exec}, nil
}

func (t *trainer) close() {
	t.exec.Finalize()
	t.backend.Finalize()
}

type metrics struct{ actor, critic, entropy, kl float64 }

// Use a fixed graph shape even for the final partial minibatch. Padding
// receives zero weight in every loss, including the entropy bonus.
func (t *trainer) batch(w *policy.Weights, rows []decision, verify bool) (metrics, *policy.Weights, error) {
	var m metrics
	x := make([]float32, batchSize*policy.Inputs)
	var sign, old, adv, target, mask [batchSize]float32
	for i := range rows {
		d := &rows[i]
		copy(x[i*policy.Inputs:], d.x[:])
		sign[i] = -1
		if d.activate {
			sign[i] = 1
		}
		old[i], adv[i], target[i], mask[i] = float32(d.logp), float32(d.advantage), float32(d.target), 1/float32(len(rows))
	}
	args := []any{x, sign[:], old[:], adv[:], target[:], mask[:]}
	for _, p := range w.Params() {
		args = append(args, p)
	}
	out, err := t.exec.Call(args...)
	if err != nil {
		return m, nil, err
	}
	defer func() {
		for _, o := range out {
			o.FinalizeAll()
		}
	}()
	m.actor = float64(tensors.ToScalar[float32](out[0]))
	m.critic = float64(tensors.ToScalar[float32](out[1]))
	m.entropy = float64(tensors.ToScalar[float32](out[2]))
	logp, err := tensors.CopyFlatData[float32](out[3])
	if err != nil {
		return m, nil, err
	}
	value, err := tensors.CopyFlatData[float32](out[4])
	if err != nil {
		return m, nil, err
	}
	for i := range rows {
		delta := float64(logp[i]) - rows[i].logp
		if verify && (math.Abs(delta) > 1e-4 || math.Abs(float64(value[i])-rows[i].value) > 1e-4) {
			return m, nil, fmt.Errorf("policy mismatch at row %d: sampled logp/value %.6f/%.6f, graph %.6f/%.6f", i, rows[i].logp, rows[i].value, logp[i], value[i])
		}
		m.kl += (math.Expm1(delta) - delta) / float64(len(rows))
	}
	grad := new(policy.Weights)
	for i, p := range grad.Params() {
		if err := tensors.ConstFlatData(out[i+5], func(data []float32) { copy(p, data) }); err != nil {
			return m, nil, err
		}
	}
	if !grad.Valid() || !finite(m.actor+m.critic+m.entropy+m.kl) {
		return m, nil, fmt.Errorf("non-finite PPO loss or gradient")
	}
	return m, grad, nil
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// Keep Adam state in the checkpoint so resume uses the same bias correction.
type adam struct {
	Steps uint64
	M, V  policy.Weights
}

func (a *adam) step(w, grad *policy.Weights, lr float64) {
	a.Steps++
	step := float64(a.Steps)
	mScale, vScale := 1-math.Pow(.9, step), 1-math.Pow(.999, step)
	ms, vs, gs := a.M.Params(), a.V.Params(), grad.Params()
	var norm2 float64
	for _, p := range gs {
		for _, x := range p {
			norm2 += float64(x) * float64(x)
		}
	}
	scale := 1 / max(1, math.Sqrt(norm2))
	for i, p := range w.Params() {
		for j := range p {
			d := float64(gs[i][j]) * scale
			m := 0.9*float64(ms[i][j]) + 0.1*d
			v := 0.999*float64(vs[i][j]) + 0.001*d*d
			ms[i][j], vs[i][j] = float32(m), float32(v)
			p[j] -= float32(lr * (m / mScale) / (math.Sqrt(v/vScale) + 1e-8))
		}
	}
}

func (t *trainer) update(w *policy.Weights, opt *adam, rows []decision, epochs int, lr float64, rng *rand.Rand) (metrics, error) {
	var total metrics
	if len(rows) == 0 {
		return total, fmt.Errorf("no on-policy decisions; use more games or decks with optional effects")
	}
	normalize(rows)
	// Check every old log probability before the first parameter update.
	for i := 0; i < len(rows); i += batchSize {
		if _, _, err := t.batch(w, rows[i:min(i+batchSize, len(rows))], true); err != nil {
			return total, err
		}
	}
	for epoch := 0; epoch < epochs; epoch++ {
		rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
		for i := 0; i < len(rows); i += batchSize {
			part := rows[i:min(i+batchSize, len(rows))]
			m, grad, err := t.batch(w, part, false)
			if err != nil {
				return total, err
			}
			opt.step(w, grad, lr)
			f := float64(len(part)) / float64(len(rows)*epochs)
			total.actor += m.actor * f
			total.critic += m.critic * f
			total.entropy += m.entropy * f
			total.kl += m.kl * f
		}
	}
	return total, nil
}
