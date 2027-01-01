package duel

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestRecordedEngines(t *testing.T) {
	root := t.TempDir()
	book := &EdopbotComboBook{Lines: []EdopbotComboLine{{Actions: []string{
		"idle:0:1:2:0:0", "idle:5:1:4:0:0", "idle:3:4:2:0:0", "malformed", "idle:5:2:2:0:0", "idle:1:3:64:0:0",
	}}}}
	if err := SaveEdopbotComboBook(filepath.Join(root, "config", "combo_book.json"), book); err != nil {
		t.Fatal(err)
	}
	db := &data.CardDB{Cards: map[uint32]*data.Card{1: {ID: 1}, 2: {ID: 2}, 3: {ID: 3, Type: data.TypeMonster | data.TypeXyz}, 4: {ID: 4}}}
	lines := recordedEngines(root, db, &data.Deck{Main: []uint32{1}})
	if len(lines) != 1 || !slices.Equal(lines[0], []uint32{1, 2, 3}) {
		t.Fatalf("unexpected package %v", lines)
	}
}

func TestPackageMustWorkTogetherAndSurviveUnforcedDeals(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{}}
	for id := uint32(1); id <= 12; id++ {
		db.Cards[id] = &data.Card{ID: id}
	}
	d := &data.Deck{Main: []uint32{1, 2, 3, 4, 5, 6, 7, 8}, Extra: []uint32{9, 9}}
	trial := d.Clone()
	trial.Main[2], trial.Main[0], trial.Extra[1] = 10, 11, 12
	choice := data.ComboBuild{Deck: trial, Slots: []int{2, 0}, Payoff: 12}
	for _, scenario := range []string{"co-play", "unused partner", "missing payoff", "weaker unforced", "replay failure"} {
		t.Run(scenario, func(t *testing.T) {
			var control []uint32
			unforced := 0
			out, report, err := compareComboBuilds(t.Context(), db, d, []data.ComboBuild{choice}, nil, nil, func(snap handTestSnapshot) (*ComboResult, error) {
				seed := binary.LittleEndian.Uint64(snap.seed[:])
				line := ComboLine{Interactions: 1}
				if snap.deal0.Extra[1] == 9 {
					control = slices.Clone(snap.deal0.Main)
				} else if seed >= 3001 {
					unforced++
					if scenario == "weaker unforced" {
						line.Interactions = 0
					}
				} else if seed >= 2001 {
					if !slices.Equal(control[:2], []uint32{3, 1}) || !slices.Equal(snap.deal0.Main[:2], []uint32{10, 11}) || !slices.Equal(control[2:], snap.deal0.Main[2:]) {
						t.Fatalf("unpaired deals: %v, %v", control, snap.deal0.Main)
					}
					if scenario == "replay failure" {
						return &ComboResult{Runs: 1, Rejected: 1}, nil
					}
					line.Interactions = 2
					line.Guide.Steps = []data.ComboGuideStep{{Kind: "activate", CardCode: 10}}
					if scenario != "unused partner" {
						line.summoned = append(line.summoned, 11)
					}
					if scenario != "missing payoff" {
						line.summoned = append(line.summoned, 12)
					}
				}
				return &ComboResult{Runs: 1, Lines: []ComboLine{line}}, nil
			})
			if err != nil || (out != d) != (scenario == "co-play") || (out != d && (unforced != 6 || out.Fingerprint() != trial.Fingerprint())) {
				t.Fatalf("unforced=%d err=%v %s", unforced, err, report)
			}
		})
	}
}

func TestCompareComboSlot(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{
		1: {ID: 1, Name: "Original"}, 2: {ID: 2, Name: "Extender"}, 3: {ID: 3, Name: "Trap"},
	}}
	d := &data.Deck{Main: []uint32{2, 3, 1, 1, 4, 5, 6, 7, 8, 9}, Extra: []uint32{10}, Side: []uint32{11}}
	before := d.Clone()
	var choices []data.ComboBuild
	for _, id := range []uint32{2, 3} {
		trial := d.Clone()
		trial.Main[2] = id
		choices = append(choices, data.ComboBuild{Deck: trial, Slots: []int{2}})
	}
	for _, tc := range []struct {
		name                      string
		improved, worse, rejected int
		change                    bool
	}{
		{"clearly better", 2, 0, 0, true},
		{"tie", 0, 0, 0, false},
		{"one lucky hand", 1, 0, 0, false},
		{"lost consistency", 4, 1, 0, false},
		{"inconclusive replays", 4, 0, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hand := 0
			var original, opponent []uint32
			var seed byte
			out, report, err := compareComboBuilds(t.Context(), db, d, choices, nil, nil, func(snap handTestSnapshot) (*ComboResult, error) {
				id := snap.deal0.Main[0]
				if id == 1 {
					hand++
					original, opponent, seed = slices.Clone(snap.deal0.Main), slices.Clone(snap.deal1.Main), snap.seed[0]
				} else if !slices.Equal(original[1:], snap.deal0.Main[1:]) || !slices.Equal(opponent, snap.deal1.Main) || seed != snap.seed[0] {
					t.Fatal("changed the supporting hand, draw order, opponent or seed")
				}
				kind, interactions := "activate", 1
				switch id {
				case 2:
					if hand <= tc.improved {
						interactions = 2
					} else if hand > comboSlotHands-tc.worse {
						interactions = 0
					}
				case 3:
					if hand > comboSlotHands-tc.rejected {
						return &ComboResult{Runs: 1, Rejected: 1}, nil
					}
					kind, interactions = "set", 3 // no confirmed activation
				}
				line := ComboLine{Interactions: interactions}
				line.Guide.Steps = []data.ComboGuideStep{{CardCode: id, Kind: kind, CardName: db.Cards[id].Name}}
				return &ComboResult{Runs: 1, Lines: []ComboLine{line}}, nil
			})
			if err != nil || hand != comboSlotHands || (out != d) != tc.change || !slices.Equal(d.Main, before.Main) {
				t.Fatalf("hands=%d err=%v: %s", hand, err, report)
			}
			if tc.change && (out.CountCopies(db, 1) != 1 || out.CountCopies(db, 2) != 2 || !strings.Contains(report, "activate Extender")) {
				t.Fatalf("wrong replacement: %v %s", out.Main, report)
			}
		})
	}
}

func TestComboSlotAbortsOnError(t *testing.T) {
	d := &data.Deck{Main: []uint32{1, 1, 2, 3, 4}}
	coreErr := errors.New("core failed")
	for _, want := range []error{coreErr, context.Canceled} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		out, _, err := compareComboBuilds(ctx, nil, d, []data.ComboBuild{{Deck: d, Slots: []int{0}}}, nil, nil, func(handTestSnapshot) (*ComboResult, error) {
			calls++
			if want == context.Canceled {
				cancel()
				return &ComboResult{Runs: 1}, nil
			}
			return nil, coreErr
		})
		cancel()
		if calls != 1 || out != nil || !errors.Is(err, want) {
			t.Fatalf("calls=%d deck=%v error=%v", calls, out, err)
		}
	}
}

func TestComboResilienceRequiresConfirmedRecovery(t *testing.T) {
	proofs := [][2]openingProof{{{line: ComboLine{Interactions: 1}}, {line: ComboLine{Interactions: 2}}}}
	for _, tc := range []struct {
		name string
		pass bool
	}{
		{"recovered", true}, {"no window", true}, {"unrelated line", false}, {"replay rejected", false}, {"fragile", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pass, report, err := checkResilience(t.Context(), proofs, func(p openingProof, trap uint32) (*ComboResult, error) {
				r := &ComboResult{Runs: 1}
				if p.line.Interactions == 1 || tc.name == "no window" {
					return r, nil
				}
				r.trapPlayed = true
				r.replayMismatch = tc.name == "replay rejected"
				if tc.name != "fragile" || trap != CardAshBlossom {
					r.Lines = []ComboLine{{Interrupted: tc.name != "unrelated line", Interactions: 1}}
				}
				return r, nil
			}, nil)
			if err != nil || pass != tc.pass || tc.name == "no window" && !strings.Contains(report, "0/0") {
				t.Fatalf("pass=%v err=%v %s", pass, err, report)
			}
		})
	}
}
