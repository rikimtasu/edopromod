package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopbot/chainppo/policy"
	"edopbot/internal/carddb"
	"edopbot/internal/protocol"
	"edopbot/internal/search"
	"edopbot/internal/state"
)

func TestV1CheckpointExpansion(t *testing.T) {
	old := struct {
		Seed, Round uint64
		Model       policy.Base
		Steps       uint64
		M, V        policy.Base
		History     [6]policy.Base
	}{Seed: 123, Round: 400, Model: initial(12).Base, Steps: 30000, M: initial(13).Base, V: initial(14).Base}
	old.History[3] = initial(15).Base
	buf := bytes.NewBufferString(policy.LegacyVersion)
	if err := binary.Write(buf, binary.LittleEndian, &old); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "old.ckpt")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Seed != 123 || c.Round != 400 || c.Model.Expanded || c.Model.Base != old.Model || c.Optimizer.Steps != old.Steps || c.Optimizer.M.Base != old.M || c.Optimizer.V.Base != old.V || c.History[3].Base != old.History[3] {
		t.Fatal("legacy state lost")
	}
	var x policy.Observation
	x[63] = 1
	a, v := c.Model.Predict(&x)
	c.Model.Expand()
	aa, vv := c.Model.Predict(&x)
	if a != aa || v != vv {
		t.Fatal("expansion changed the starting policy")
	}
}

func TestLabelsAreNotActorInputs(t *testing.T) {
	tr, err := newTrainer("cpu")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.close()
	w, rows := mixedBatch(17)
	m, grad, err := tr.batch(w, rows, true)
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		rows[i].choice.Labels = [4]float32{1, 1, 1, 1}
	}
	m2, grad2, err := tr.batch(w, rows, true)
	if err != nil {
		t.Fatal(err)
	}
	if m != m2 || grad.Actor != grad2.Actor || grad.Rank != grad2.Rank || grad.Critic != grad2.Critic {
		t.Fatal("private labels affected the sampled policy or critic")
	}
	if grad.HandBias == grad2.HandBias {
		t.Fatal("auxiliary loss ignored labels")
	}
}

func TestGreedyEvaluation(t *testing.T) {
	w := initial(4)
	w.Expand()
	w.ActorBias[0] = -5
	var x policy.Observation
	if sample(w, x, nil).activate {
		t.Fatal("expected chain pass")
	}
	choices := []policy.Action{{Prior: -3}, {Prior: 1}, {Prior: 2}}
	d := sampleMenu(w, x, "combo", choices, nil)
	if d.choice.Picked != 2 {
		t.Fatal("missed highest-scoring legal play")
	}
}

func TestTargetsRespectSlotsAndVisibility(t *testing.T) {
	st := state.NewBoardState()
	st.Players[1].Grave = []state.CardInstance{{Code: 100}, {Code: 101}}
	p := &protocol.SelectCardPrompt{Min: 1, Max: 1}
	for i := 0; i < 2; i++ {
		p.Cards = append(p.Cards, protocol.SelectCardItem{Loc: protocol.LocInfo{Controller: 1, Location: uint8(protocol.LocationGrave), Sequence: uint32(i)}})
	}
	primary := protocol.EncodeCardListResponse([]uint32{1})
	kind, list := candidates(st, p, nil, primary)
	if kind != "target" || len(list) != 2 || !bytes.Equal(list[0].response, primary) || p.Cards[0].Code != 0 {
		t.Fatalf("targets: %+v", list)
	}
	for i := range p.Cards {
		p.Cards[i].Loc.Location = uint8(protocol.LocationMZone)
		st.Players[1].MZone[i] = &state.CardInstance{Position: protocol.PosFaceDownDefense, Code: 200}
	}
	_, list = candidates(st, p, nil, primary)
	if len(list) != 2 {
		t.Fatal("distinct field locations collapsed")
	}
	p.Cards[0].Code = 999
	st.Players[1].MZone[0].Code = 123456
	_, after := candidates(st, p, nil, primary)
	if len(after) != 2 || list[1].features != after[1].features {
		t.Fatal("face-down identity leaked")
	}
	p.Cancelable = true
	if _, list := candidates(st, p, nil, primary); len(list) != 0 {
		t.Fatal("took over cancelable prompt")
	}
	p.Cancelable = false
	p.Max = 2
	if _, list := candidates(st, p, nil, primary); len(list) != 0 {
		t.Fatal("took over multi-select")
	}
}

func TestSequencingKeepsTacticalChoiceAndBounds(t *testing.T) {
	st := state.NewBoardState()
	st.Phase = protocol.PhaseMain1
	p := &protocol.SelectIdleCmdPrompt{CanEP: true}
	for i := 0; i < 14; i++ {
		p.Summonable = append(p.Summonable, protocol.IdleCard{Code: uint32(500 + i), Location: uint8(protocol.LocationHand)})
	}
	first := protocol.EncodeCmdResponse(0, 13)
	kind, list := candidates(st, p, nil, first)
	if kind != "combo" || len(list) != policy.MaxChoices || !bytes.Equal(list[0].response, first) {
		t.Fatalf("sequencing: %s, %d choices", kind, len(list))
	}
	if _, list := candidates(st, p, nil, protocol.EncodeCmdResponse(7, 0)); len(list) != 0 {
		t.Fatal("took over tactical phase change")
	}
}

func TestHandLabels(t *testing.T) {
	lookup := &search.CardLookup{Cards: map[uint32]*carddb.CardRecord{1: {RoleMask: carddb.RoleStarter}, 2: {RoleMask: carddb.RoleNegate | carddb.RoleHandTrap}}}
	got, ok := handTargets([]state.CardInstance{{Code: 1}, {Code: 2}}, lookup)
	if !ok || got != [4]float32{1, 1, 1, 0} {
		t.Fatal(got, ok)
	}
	if _, ok := handTargets([]state.CardInstance{{Code: 0}}, lookup); ok {
		t.Fatal("unknown hand used as a training label")
	}
}

// Identical inputs exercise all policy heads, padding, and label masking on
// both backends, without relying on GPU and CPU duels following the same path.
func mixedBatch(n int) (*policy.Weights, []decision) {
	w := initial(104)
	w.Expand()
	r := rand.New(rand.NewPCG(521, 627))
	for i := range w.Rank {
		w.Rank[i] = (r.Float32() - .5) * .05
	}
	rows := make([]decision, n)
	for i := range rows {
		var x policy.Observation
		for j := range x {
			x[j] = r.Float32() - .5
		}
		if i%3 == 0 {
			rows[i] = sample(w, x, r)
		} else {
			choices := make([]policy.Action, 2+r.IntN(policy.MaxChoices-1))
			for j := range choices {
				choices[j].Features[j] = 1
				choices[j].Prior = float32(-j) * .3
			}
			rows[i] = sampleMenu(w, x, []string{"target", "combo"}[i%2], choices, r)
		}
		rows[i].choice.Labelled = i%7 != 0
		rows[i].choice.Labels[i%policy.Threats] = 1
		finish(rows[i:i+1], float64(i%2))
	}
	return w, rows
}

func TestExpandedHeadsAndExport(t *testing.T) {
	tr, err := newTrainer("cpu")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.close()
	w, rows := mixedBatch(83)
	before := *w
	var opt adam
	if _, err = tr.update(w, &opt, rows, 2, .001, rand.New(rand.NewPCG(12, 4))); err != nil {
		t.Fatal(err)
	}
	if w.Hand == before.Hand || w.Critic == before.Critic || w.Rank == before.Rank || w.Actor == before.Actor {
		t.Fatal("inactive head")
	}
	p := w.Evaluate(&rows[1].x)
	prob := p.Distribution(rows[1].choice.Actions)
	sum := 0.0
	for i, v := range prob {
		if i >= len(rows[1].choice.Actions) && v != 0 {
			t.Fatal("sampled padding")
		}
		sum += v
	}
	if math.Abs(sum-1) > 1e-6 {
		t.Fatal(sum)
	}
	var data bytes.Buffer
	if err = w.Write(&data); err != nil {
		t.Fatal(err)
	}
	reloaded, err := policy.Read(&data)
	if err != nil || *reloaded != *w {
		t.Fatalf("export mismatch: %v", err)
	}
	c := checkpoint{Seed: 2, Round: 8, Model: *w, Optimizer: opt}
	c.History[0] = before
	dir := t.TempDir()
	if err := c.save(dir); err != nil {
		t.Fatal(err)
	}
	restored, err := load(filepath.Join(dir, "round-0008.ckpt"))
	if err != nil || *restored != c {
		t.Fatalf("checkpoint mismatch: %v", err)
	}
}

func TestCUDAParity(t *testing.T) {
	if os.Getenv("CHAINPPO_TEST_CUDA") == "" {
		t.Skip("set CHAINPPO_TEST_CUDA=1 on an NVIDIA host")
	}
	cpu, err := newTrainer("cpu")
	if err != nil {
		t.Fatal(err)
	}
	defer cpu.close()
	gpu, err := newTrainer("cuda")
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.close()
	for _, n := range []int{128, 512, 1024} {
		w, rows := mixedBatch(n - 3)
		var reference *policy.Weights
		for _, tr := range []*trainer{cpu, gpu} {
			tr.size = n
			_, grad, err := tr.batch(w, rows, true)
			if err != nil {
				t.Fatal(err)
			}
			if reference == nil {
				reference = grad
			} else {
				var maxDiff float64
				for i, p := range grad.Params() {
					for j, v := range p {
						maxDiff = max(maxDiff, math.Abs(float64(v-reference.Params()[i][j])))
					}
				}
				t.Logf("batch=%d maximum gradient difference %.8g", n, maxDiff)
				if maxDiff > 2e-5 {
					t.Fatal("CPU/CUDA gradients diverged")
				}
			}
			start := time.Now()
			for range 20 {
				if _, _, err := tr.batch(w, rows, false); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("%s %s batch=%d: %v per warm forward/backward pass", tr.backend.Name(), tr.backend.DeviceDescription(0), n, time.Since(start)/20)
		}
	}
}
