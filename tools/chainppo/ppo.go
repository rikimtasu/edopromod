package main

import (
	"fmt"
	"math"
	"math/rand/v2"

	"edopbot/chainppo/policy"
	"github.com/gomlx/compute"
	cudabackend "github.com/gomlx/compute-cuda"
	"github.com/gomlx/compute/gobackend"
	"github.com/gomlx/gomlx/core/autodiff"
	g "github.com/gomlx/gomlx/core/graph"
	"github.com/gomlx/gomlx/core/tensors"
)

const defaultBatchSize = 128

type decision struct {
	x                 policy.Observation
	activate          bool
	logp, value       float64
	advantage, target float64
	choice            choiceData
}

// On chain rows Actions is nil and the original Bernoulli policy applies.
// Labels are attached AFTER sampling and never enter the policy inputs.
type choiceData struct {
	Kind             string
	Actions          []policy.Action
	Picked           int
	Labels, Forecast [policy.Threats]float32
	Labelled         bool
}

func sample(w *policy.Weights, x policy.Observation, rng *rand.Rand) decision {
	pred := w.Evaluate(&x)
	p := pred.Activate
	activate := p >= .5
	if rng != nil {
		activate = rng.Float64() < p
	}
	d := decision{x: x, value: pred.Value, activate: activate, choice: choiceData{Forecast: pred.Hand}}
	if !d.activate {
		p = 1 - p
	}
	d.logp = math.Log(p)
	return d
}

func sampleMenu(w *policy.Weights, x policy.Observation, kind string, actions []policy.Action, rng *rand.Rand) decision {
	p := w.Evaluate(&x)
	prob := p.Distribution(actions)
	i := 0
	if rng == nil {
		for j := range actions {
			if prob[j] > prob[i] {
				i = j
			}
		}
	} else {
		u := rng.Float64()
		for i < len(actions)-1 && u >= prob[i] {
			u -= prob[i]
			i++
		}
	}
	return decision{x: x, logp: math.Log(prob[i]), value: p.Value, choice: choiceData{Kind: kind, Actions: actions, Picked: i, Forecast: p.Hand}}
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
// advantage, value target, averaging mask, then the shared weights. The
// expanded graph also accepts action descriptions, masks and auxiliary labels.
func lossGraph(in []*g.Node) []*g.Node {
	batchSize := in[1].Shape().Dimensions[0]
	x := g.Reshape(in[0], batchSize, policy.Inputs)
	sign, old, adv, target, mask := in[1], in[2], in[3], in[4], in[5]
	w := in[6:14]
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
	rowEntropy := g.Sub(g.Log1p(g.Exp(logit)), g.Mul(logit, g.Sigmoid(logit)))
	var handLoss *g.Node
	if len(in) > 14 {
		w = in[6:18]
		const k, d, t = policy.MaxChoices, policy.Features, policy.Threats
		handLogits := linear(z, w[8], w[9], policy.Last, t)
		hand := g.Sigmoid(handLogits)
		context := g.Concatenate([]*g.Node{z, hand}, 1)
		rank := linear(context, w[10], w[11], policy.Last+t, d)
		actions := g.Reshape(in[18], batchSize, k, d)
		prior, allowed, picked := g.Reshape(in[19], batchSize, k), g.Reshape(in[20], batchSize, k), g.Reshape(in[21], batchSize, k)
		menuMask, labels, known := in[22], g.Reshape(in[23], batchSize, t), in[24]
		weights := g.BroadcastToDims(g.Reshape(rank, batchSize, 1, d), batchSize, k, d)
		scores := g.Add(prior, g.ReduceSum(g.Mul(actions, weights), 2))
		// Padding stays outside the softmax even when all legal logits are negative.
		logits := g.Add(g.ClipScalar(scores, -12, 12), g.MulScalar(g.OneMinus(allowed), -1e4))
		logProbs := g.LogSoftmax(logits, 1)
		selectRows := func(chain, menu *g.Node) *g.Node {
			return g.Add(g.Mul(g.OneMinus(menuMask), chain), g.Mul(menuMask, menu))
		}
		logp = selectRows(logp, g.ReduceSum(g.Mul(picked, logProbs), 1))
		rowEntropy = selectRows(rowEntropy, g.Neg(g.ReduceSum(g.Mul(g.Exp(logProbs), logProbs), 1)))
		// Only training targets have access to the other seat's hand.
		bce := g.Sub(g.Softplus(handLogits), g.Mul(labels, handLogits))
		handLoss = g.ReduceSum(g.Mul(g.Mul(mask, known), g.ReduceMean(bce, 1)))
	}
	ratio := g.Exp(g.Sub(logp, old))
	mean := func(n *g.Node) *g.Node { return g.ReduceSum(g.Mul(mask, n)) }
	actor := g.Neg(mean(g.Min(g.Mul(adv, ratio), g.Mul(adv, g.ClipScalar(ratio, 0.8, 1.2)))))
	critic := mean(g.Square(g.Sub(value, target)))
	entropy := mean(rowEntropy)
	loss := g.Sub(g.Add(actor, critic), g.MulScalar(entropy, 0.01))
	if handLoss != nil {
		loss = g.Add(loss, g.MulScalar(handLoss, .2))
	}
	return append([]*g.Node{actor, critic, entropy, logp, value}, autodiff.Gradient(loss, w...)...)
}

type trainer struct {
	backend compute.Backend
	exec    *g.Exec
	size    int
}

func newTrainer(name string) (*trainer, error) {
	var backend compute.Backend
	var err error
	switch name {
	case "", "cpu":
		backend, err = gobackend.New("")
	case "cuda":
		// TF32's shorter mantissa can change rollout probabilities when the
		// backend switches GEMM kernels for large minibatches.
		backend, err = cudabackend.New("notf32")
	default:
		return nil, fmt.Errorf("unknown training backend %q: use cpu or cuda", name)
	}
	if err != nil {
		return nil, fmt.Errorf("initialize %s training backend: %w", name, err)
	}
	exec, err := g.NewExec(backend, lossGraph)
	if err != nil {
		backend.Finalize()
		return nil, err
	}
	return &trainer{backend, exec, defaultBatchSize}, nil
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
	batchSize := t.size
	if len(rows) < 1 || len(rows) > batchSize {
		return m, nil, fmt.Errorf("invalid batch length %d for size %d", len(rows), batchSize)
	}
	x := make([]float32, batchSize*policy.Inputs)
	vector := func() []float32 { return make([]float32, batchSize) }
	sign, old, adv, target, mask := vector(), vector(), vector(), vector(), vector()
	for i := range rows {
		d := &rows[i]
		copy(x[i*policy.Inputs:], d.x[:])
		sign[i] = -1
		if d.activate {
			sign[i] = 1
		}
		old[i], adv[i], target[i], mask[i] = float32(d.logp), float32(d.advantage), float32(d.target), 1/float32(len(rows))
	}
	data := [][]float32{x, sign, old, adv, target, mask}
	params := w.Params()
	if !w.Expanded {
		params = params[:8]
	}
	data = append(data, params...)
	if w.Expanded {
		const k, d, t = policy.MaxChoices, policy.Features, policy.Threats
		actions := make([]float32, batchSize*k*d)
		prior, allowed, picked := make([]float32, batchSize*k), make([]float32, batchSize*k), make([]float32, batchSize*k)
		menuMask, known := vector(), vector()
		labels := make([]float32, batchSize*t)
		for i := range rows {
			c := &rows[i].choice
			if c.Labelled {
				known[i] = 1
				copy(labels[i*t:], c.Labels[:])
			}
			if len(c.Actions) == 0 {
				continue
			}
			if len(c.Actions) < 2 || len(c.Actions) > k || c.Picked < 0 || c.Picked >= len(c.Actions) {
				return m, nil, fmt.Errorf("invalid choice at row %d", i)
			}
			menuMask[i] = 1
			picked[i*k+c.Picked] = 1
			for j, a := range c.Actions {
				index := i*k + j
				copy(actions[index*d:], a.Features[:])
				prior[index] = a.Prior
				allowed[index] = 1
			}
		}
		data = append(data, actions, prior, allowed, picked, menuMask, labels, known)
	}
	// Copy contiguous buffers directly. Generic Go-slice conversion otherwise
	// visits every padded action feature with reflection on every update.
	args := make([]any, len(data))
	for i, buffer := range data {
		tensor := tensors.FromFlatDataAndDimensions(buffer, len(buffer))
		defer tensor.FinalizeAll()
		args[i] = tensor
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
	for i, p := range grad.Params()[:len(params)] {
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
	batchSize := t.size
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
