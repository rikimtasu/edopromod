package duel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestComboChoices(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, Actions: []ActionOption{
		{Category: 0, Index: 0, Code: 1, Loc: LocHand}, {Category: 0, Index: 1, Code: 1, Loc: LocHand, Seq: 1},
		{Category: 5, Index: 2, Code: 2, Loc: LocHand}, {Category: 5, Index: 3, Code: 2, Loc: LocHand, Desc: 100},
	}}
	choices := comboChoices(st, 0, nil)
	if len(choices) != 3 || !slices.Equal(choices[0].response, comboInt(2<<16|5)) {
		t.Fatalf("idle options %+v", choices)
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Player: 1, Cards: []CardChoice{{Code: 42}, {Code: CardAshBlossom, Index: 1}}}
	if !slices.Equal(comboChoices(st, 0, nil)[0].response, comboInt(-1)) || !slices.Equal(comboChoices(st, CardAshBlossom, nil)[0].response, comboInt(1)) {
		t.Fatal("wrong opponent response")
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, Min: 2, Max: 2, Cards: []CardChoice{{Code: 1}, {Code: 2, Index: 1}, {Code: 3, Index: 2}}}
	for _, compat := range []bool{true, false} {
		st.CompatMode = compat
		picks := comboChoices(st, 0, nil)
		if len(picks) != 3 || !slices.Equal(picks[0].response, encodeCardSelection([]int{0, 1}, compat)) {
			t.Fatalf("card choices %+v", picks)
		}
	}
}

func TestComboPositionAndGoals(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	st.MZone[0][0] = &FieldCard{Code: 123, Loc: LocMZone, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{Code: 123, Loc: LocMZone, Pos: PosFaceDownDefense}
	if comboTargetsMet(st, []uint32{123, 123}) || !comboTargetsMet(st, []uint32{123}) {
		t.Fatal("face-up target counts")
	}
	key := comboPosition(st, nil)
	used := []comboChoice{{step: data.ComboGuideStep{Kind: "activate", CardCode: 123}}}
	if key == comboPosition(st, used) {
		t.Fatal("merged used effect")
	}
	st.LP[0]--
	if key == comboPosition(st, nil) {
		t.Fatal("merged different LP")
	}
	st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return "", false })
	st.IRCache.Put(&CardIR{Code: 123, HasScript: true, Categories: []string{"NEGATE"}})
	if comboValue(st, ComboOptions{Goal: ComboInteractions}).Interactions != 1 {
		t.Fatal("expected one potential interruption")
	}
	st.MZone[0][0].Disabled = true
	if comboValue(st, ComboOptions{}).Interactions != 0 {
		t.Fatal("disabled interruption")
	}
}

func TestComboMaterialChoices(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	st.ActivePrompt = Prompt{Kind: PromptSelectSum, TargetSum: 8, Min: 1, Max: 2, MustCount: 1, Cards: []CardChoice{
		{Code: 123, Selected: true, Value: 3}, {Code: 1, Value: 5}, {Code: 2, Index: 1, Value: 3}, {Code: 3, Index: 2, Value: 2},
	}}
	for _, compat := range []bool{false, true} {
		st.CompatMode = compat
		choices := comboChoices(st, 0, nil)
		if len(choices) != 2 || !slices.Equal(choices[0].response, encodeSumResponse(1, []int{0}, compat)) || !slices.Equal(choices[1].response, encodeSumResponse(1, []int{1, 2}, compat)) {
			t.Fatalf("sum choices: %+v", choices)
		}
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectTribute, Min: 2, Max: 1, Cards: []CardChoice{{Code: 123, Value: 2}}}
	if len(comboChoices(st, 0, nil)) != 1 {
		t.Fatal("missed double tribute")
	}
}

func TestComboSolverNative(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	for _, core := range []CoreKind{CoreEDOPro, CoreYGOPro} {
		t.Run(string(core), func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil || core == CoreYGOPro && FindYGOProCoreDLL(root) == "" {
				t.Skip("local core unavailable")
			}
			db, err := data.LoadCardDBWithProfile(root, "en", core.DBProfile())
			if err != nil {
				t.Fatal(err)
			}
			const pot, monster = 55144522, 69247929
			main := []uint32{pot, monster, 89631139, 89631139, 89631139}
			for len(main) < 40 {
				main = append(main, 89631139)
			}
			s, err := StartHandTestWithPracticeOptions(root, db, HandTestOptions{Core: core, Deck: &data.Deck{Name: "Test", Main: main}, NoShuffle: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			old := s.State
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := s.SolveCombos(ctx, ComboOptions{}); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel: %v", err)
			}
			for _, trap := range []uint32{0, CardAshBlossom} {
				r, err := s.SolveCombos(t.Context(), ComboOptions{HandTrap: trap, Targets: []uint32{monster}, Sample: trap != 0 && core == CoreYGOPro})
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("runs=%d merged=%d rejected=%d elapsed=%v", r.Runs, r.Merged, r.Rejected, r.Elapsed)
				if s.State != old || s.CanUndoHandTest() || !slices.Equal(r.Opening, main[:5]) {
					t.Fatal("solver mutated practice")
				}
				if len(r.Lines) == 0 {
					t.Fatalf("no results; opening prompt %+v", old.ActivePrompt)
				}
				l := r.Lines[0]
				t.Logf("%+v hand=%d", l.Guide, l.Hand)
				if !slices.Contains(l.Guide.Endboard, monster) {
					t.Fatal("missing monster")
				}
				if trap == 0 {
					if l.Hand != 5 {
						t.Fatal("failed to discover draw spell + summon")
					}
					idx := len(l.indices) - 1
					stamp := l.path[l.indices[idx]].prompt
					l.path[l.indices[idx]].prompt = "corrupt"
					if s.PracticeCombo(r, 0, idx) == nil || s.State != old {
						t.Fatal("accepted mismatched prompt")
					}
					l.path[l.indices[idx]].prompt = stamp
					if err := s.PracticeCombo(r, 0, idx); err != nil {
						t.Fatal(err)
					}
					if !s.CanUndoHandTest() {
						t.Fatal("missing practice history")
					}
					if ok, err := s.RestoreHandTestOpening(); err != nil || !ok {
						t.Fatalf("restore: %v", err)
					}
					old = s.State
				} else if l.Hand >= 5 || r.Baseline == nil || r.Baseline.Hand != 5 {
					t.Fatal("Ash did not stop draw")
				} else if core == CoreYGOPro && (r.Samples != 10 || r.Retained.Hits > r.Retained.Hands || r.Hits > r.Samples) {
					t.Fatal("invalid consistency results")
				}
			}
			// Reinforcement of the Army must select Stratos from the deck before
			// the summon is possible. Its on-summon effect can then fetch Neos.
			const rota, stratos, neos = 32807846, 40044918, 89943723
			cards := slices.Clone(main)
			cards[0], cards[1], cards[10], cards[11] = rota, 89631139, stratos, neos
			chain, err := StartHandTestWithPracticeOptions(root, db, HandTestOptions{Core: core, Deck: &data.Deck{Name: "Search", Main: cards}, NoShuffle: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer chain.Close()
			r, err := chain.SolveCombos(t.Context(), ComboOptions{Targets: []uint32{stratos}})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Lines) == 0 || r.Lines[0].Hand != 5 {
				t.Fatalf("missing search → summon → search: runs=%d rejected=%d lines=%+v", r.Runs, r.Rejected, r.Lines)
			}
			steps := r.Lines[0].Guide.Steps
			t.Logf("search line: %+v", steps)
			if err := chain.PracticeCombo(r, 0, len(steps)-1); err != nil {
				t.Fatal(err)
			}
			pkts, _ := chain.ReplayPacketsSnapshot()
			if !slices.Equal(chain.HandTestOpening(), cards[:5]) || !slices.ContainsFunc(pkts, func(pkt RawPacket) bool { return pkt.Type == MsgSummoning }) {
				t.Fatal("practice lost the deal or replay history")
			}
			if ok, err := chain.UndoLastAction(); err != nil || !ok || chain.State.ActivePrompt.Kind != PromptSelectOption {
				t.Fatalf("undo across reveal: prompt=%d err=%v", chain.State.ActivePrompt.Kind, err)
			}
			if err := s.PracticeCombo(r, 0, 0); err == nil {
				t.Fatal("accepted a line from another Hand Test")
			}
		})
	}
}
