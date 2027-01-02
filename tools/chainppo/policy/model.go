// Package policy evaluates the binary chain policy without a training runtime.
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
	Version = "CHPPO001"
)

type Observation [Inputs]float32

// Weights stores row-major matrices, with input units along the first axis.
type Weights struct {
	W1         [Inputs * Hidden]float32
	B1         [Hidden]float32
	W2         [Hidden * Last]float32
	B2         [Last]float32
	Actor      [Last]float32
	ActorBias  [1]float32
	Critic     [Last]float32
	CriticBias [1]float32
}

func (w *Weights) Params() [][]float32 {
	return [][]float32{w.W1[:], w.B1[:], w.W2[:], w.B2[:], w.Actor[:], w.ActorBias[:], w.Critic[:], w.CriticBias[:]}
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
	return 1 / (1 + math.Exp(-float64(max(-12, min(12, a))))), 1 / (1 + math.Exp(-float64(v)))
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
	if string(magic[:]) != Version {
		return nil, errors.New("incompatible chain policy version")
	}
	w := new(Weights)
	if err := binary.Read(in, binary.LittleEndian, w); err != nil {
		return nil, err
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
