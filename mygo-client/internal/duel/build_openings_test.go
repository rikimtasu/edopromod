package duel

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestRepairOnlyAfterWinlessPool(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{}}
	d := &data.Deck{}
	for id := uint32(1); id <= 20; id++ {
		db.Cards[id] = &data.Card{ID: id, Type: data.TypeMonster | data.TypeEffect, LevelRaw: 4}
		d.Main = append(d.Main, id, id)
	}
	const called = 24224830
	db.Cards[called] = &data.Card{ID: called, Name: "Called by the Grave", Type: data.TypeSpell}
	bl := &data.Banlist{Limits: map[uint32]int{called: 1}}
	original := d.Fingerprint()
	for _, tc := range []struct {
		name          string
		first, second error
		calls         int
		accept        bool
	}{
		{"already won", nil, nil, 1, true}, {"improved", errWinless, nil, 2, true}, {"winless twice", errWinless, errWinless, 2, false}, {"error", context.DeadlineExceeded, nil, 1, false}, {"cancel", context.Canceled, nil, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			approved, _, err := validateWithRepair(t.Context(), db, bl, d, data.BuildPolicy{Keep: &data.Deck{Main: []uint32{1, 1}}}, nil, func(trial *data.Deck, a *openingAudit) (string, error) {
				calls++
				if calls == 1 {
					a.weakHands = [][]uint32{{1, 2, 3}}
					a.blockedBy = []uint32{CardAshBlossom}
					return "first", tc.first
				}
				if trial.CountCopies(db, called) != 1 || trial.CountCopies(db, 1) != 2 || !data.ValidateDeck(trial, db, bl).Legal {
					t.Fatalf("bad rebuild %v", trial.Main)
				}
				return "second", tc.second
			})
			if calls != tc.calls || (approved != nil) != tc.accept || (err == nil) != tc.accept || d.Fingerprint() != original {
				t.Fatalf("calls=%d, approved=%v err=%v", calls, approved, err)
			}
		})
	}
	_, _, err := validateWithRepair(t.Context(), db, bl, d, data.BuildPolicy{Pure: true}, nil, func(trial *data.Deck, a *openingAudit) (string, error) {
		if trial != d {
			t.Fatal("unexpected pure rebuild without alternatives")
		}
		return "", errWinless
	})
	if !errors.Is(err, errWinless) {
		t.Fatal(err)
	}
}

func TestFixedOpeningReplaysUntilTrap(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if !HasYGOProCore(root) {
		t.Skip("requires local core")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	// Pot of Greed into an otherwise unplayable hand gives Ash a legal
	// window. Nibiru has no window, so this cannot count as recovery.
	deck := &data.Deck{Main: []uint32{55144522}}
	for len(deck.Main) < 40 {
		deck.Main = append(deck.Main, 89631139)
	}
	snap := handTestSnapshot{db: db, coreKind: CoreYGOPro, flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, startLP: 8000, startHand: 5, deal0: deck, deal1: PrepareDeckWithStartingHandForce(deck, validationTraps, false, true)}
	snap.seed[0] = 1
	base, err := searchOpening(t.Context(), root, snap, ComboOptions{}, 8, time.Second)
	if err != nil || len(base.Lines) == 0 {
		t.Fatalf("no baseline: %v", err)
	}
	for _, trap := range []uint32{CardAshBlossom, CardNibiru} {
		r, err := searchContinuation(t.Context(), root, snap, ComboOptions{HandTrap: trap}, 8, time.Second, base.Lines[0].path)
		if err != nil || !slices.Equal(base.Opening, r.Opening) || r.replayMismatch || r.trapPlayed != (trap == CardAshBlossom) {
			t.Fatalf("trap %d: err=%v result=%+v", trap, err, r)
		}
	}
}
