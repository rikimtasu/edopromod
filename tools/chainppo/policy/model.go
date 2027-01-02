// Package policy evaluates chain, card-selection and sequencing policies
// without a training runtime.
package policy

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/rand/v2"
)

const (
	Inputs = 128
	Hidden = 64
	Last   = 32
	// Bump for any change to features, normalization, architecture or wire layout.
	LegacyVersion = "CHPPO001"
	Version       = "CHPPO002"
	MaxChoices    = 8
	Features      = 48
	Threats       = 4
)

type Observation [Inputs]float32

// Base is the exact v1 binary layout. Matrices store input units by row.
type Base struct {
	W1         [Inputs * Hidden]float32
	B1         [Hidden]float32
	W2         [Hidden * Last]float32
	B2         [Last]float32
	Actor      [Last]float32
	ActorBias  [1]float32
	Critic     [Last]float32
	CriticBias [1]float32
}

type Weights struct {
	Base
	Expanded bool
	Hand     [Last * Threats]float32
	HandBias [Threats]float32
	Rank     [(Last + Threats) * Features]float32
	RankBias [Features]float32
}

// Expand preserves the chain policy and board value. The new action scores
// initially follow the tactical priors provided by the arena.
func (w *Weights) Expand() {
	if w.Expanded {
		return
	}
	w.Expanded = true
	w.HandBias = [Threats]float32{-1, -1.5, -2, -1.5}
}

func (w *Weights) Params() [][]float32 {
	return [][]float32{w.W1[:], w.B1[:], w.W2[:], w.B2[:], w.Actor[:], w.ActorBias[:], w.Critic[:], w.CriticBias[:], w.Hand[:], w.HandBias[:], w.Rank[:], w.RankBias[:]}
}

func New(rng *rand.Rand) *Weights {
	w := new(Weights)
	initLayer := func(m []float32, in, out int, gain float64) {
		scale := gain * math.Sqrt(6/float64(in+out))
		for i := range m {
			m[i] = float32((2*rng.Float64() - 1) * scale)
		}
	}
	initLayer(w.W1[:], Inputs, Hidden, 1)
	initLayer(w.W2[:], Hidden, Last, 1)
	initLayer(w.Actor[:], Last, 1, 0.01)
	initLayer(w.Critic[:], Last, 1, 1)
	return w
}

func dense(x, matrix, bias, y []float32) {
	copy(y, bias)
	for i, v := range x {
		for j := range y {
			y[j] += v * matrix[i*len(y)+j]
		}
	}
	for i, v := range y {
		y[i] = float32(math.Tanh(float64(v)))
	}
}

// Predict returns the probability of activating and the expected game score.
func (w *Weights) Predict(x *Observation) (float64, float64) {
	p := w.Evaluate(x)
	return p.Activate, p.Value
}

// Action contains only information available at the decision. The arena
// retains the corresponding wire response separately.
type Action struct {
	Features [Features]float32
	Prior    float32
}

type Prediction struct {
	Activate, Value float64
	Hand            [Threats]float32
	rank            [Features]float32
}

func (w *Weights) Evaluate(x *Observation) Prediction {
	var h [Hidden]float32
	var z [Last]float32
	dense(x[:], w.W1[:], w.B1[:], h[:])
	dense(h[:], w.W2[:], w.B2[:], z[:])
	a, v := w.ActorBias[0], w.CriticBias[0]
	for i, y := range z {
		a += y * w.Actor[i]
		v += y * w.Critic[i]
	}
	// Keep both Bernoulli outcomes representable, matching the training graph.
	p := Prediction{Activate: 1 / (1 + math.Exp(-float64(max(-12, min(12, a))))), Value: 1 / (1 + math.Exp(-float64(v)))}
	if !w.Expanded {
		return p
	}
	var context [Last + Threats]float32
	copy(context[:], z[:])
	for j, b := range w.HandBias {
		for i, y := range z {
			b += y * w.Hand[i*Threats+j]
		}
		p.Hand[j] = float32(1 / (1 + math.Exp(-float64(b))))
		context[Last+j] = p.Hand[j]
	}
	p.rank = w.RankBias
	for i, y := range context {
		for j := range p.rank {
			p.rank[j] += y * w.Rank[i*Features+j]
		}
	}
	return p
}

// Distribution returns a categorical policy over the exact offered list.
// Slots after len(actions) have zero probability.
func (p *Prediction) Distribution(actions []Action) [MaxChoices]float64 {
	var prob [MaxChoices]float64
	var total float64
	for i, a := range actions {
		s := a.Prior
		for j, v := range a.Features {
			s += p.rank[j] * v
		}
		prob[i] = math.Exp(float64(max(-12, min(12, s))))
		total += prob[i]
	}
	for i := range actions {
		prob[i] /= total
	}
	return prob
}

func (w *Weights) Valid() bool {
	for _, p := range w.Params() {
		for _, v := range p {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return false
			}
		}
	}
	return true
}

func (w *Weights) Write(out io.Writer) error {
	if !w.Valid() {
		return errors.New("non-finite policy weights")
	}
	if !w.Expanded {
		if _, err := io.WriteString(out, LegacyVersion); err != nil {
			return err
		}
		return binary.Write(out, binary.LittleEndian, &w.Base)
	}
	if _, err := io.WriteString(out, Version); err != nil {
		return err
	}
	return binary.Write(out, binary.LittleEndian, w)
}

func Read(in io.Reader) (*Weights, error) {
	var magic [len(Version)]byte
	if _, err := io.ReadFull(in, magic[:]); err != nil {
		return nil, err
	}
	w := new(Weights)
	var dest any = w
	switch string(magic[:]) {
	case LegacyVersion:
		dest = &w.Base
	case Version:
	default:
		return nil, errors.New("incompatible chain policy version")
	}
	if err := binary.Read(in, binary.LittleEndian, dest); err != nil {
		return nil, err
	}
	if string(magic[:]) == Version && !w.Expanded {
		return nil, errors.New("missing v2 policy heads")
	}
	// A trainer checkpoint has the same feature version but extra state. It
	// must never be interpreted as an exported inference network.
	var extra [1]byte
	if _, err := io.ReadFull(in, extra[:]); err != io.EOF {
		return nil, errors.New("expected a standalone policy file")
	}
	if !w.Valid() {
		return nil, errors.New("non-finite policy weights")
	}
	return w, nil
}
