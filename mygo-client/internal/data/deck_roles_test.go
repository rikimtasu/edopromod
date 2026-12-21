package data

import (
	"math"
	"testing"
)

func TestDeckRolesSaveAndLoad(t *testing.T) {
	tmp := t.TempDir()
	in := map[uint32]CardRole{
		14558127: RoleHandtrap,
		89631139: RoleGarnet,
		10000001: RoleStarter,
	}
	if err := SaveDeckRoles(tmp, "TestDeck", in); err != nil {
		t.Fatalf("SaveDeckRoles: %v", err)
	}
	got := LoadDeckRoles(tmp, "TestDeck")
	if len(got) != 3 {
		t.Fatalf("expected 3 roles, got %d", len(got))
	}
	if got[14558127] != RoleHandtrap || got[89631139] != RoleGarnet || got[10000001] != RoleStarter {
		t.Fatalf("unexpected roles: %+v", got)
	}
}

func TestMultivariateComboProbMatchesUnivariate(t *testing.T) {
	// 40-card deck with 12 Starters, 28 Other: P(>=1 Starter in 5) must match HypergeomAtLeast(40, 12, 5, 1).
	groups := map[CardRole]int{
		RoleStarter: 12,
	}
	got := MultivariateComboProb(40, groups, 5, []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
	})
	want := HypergeomAtLeast(40, 12, 5, 1)
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("MultivariateComboProb=%.10f want=%.10f", got, want)
	}
}

func TestMultivariateComboProbJointConstraints(t *testing.T) {
	// Small exact test: 10-card deck: 3 Starters, 2 Garnets, 5 Other. Draw 2 cards.
	// Total hands = C(10,2) = 45.
	// Valid hands with >=1 Starter AND 0 Garnets:
	// - 1 Starter + 1 Other: C(3,1)*C(5,1) = 15
	// - 2 Starters + 0 Other: C(3,2)*C(5,0) = 3
	// Total valid = 18 -> 18/45 = 0.4
	groups := map[CardRole]int{
		RoleStarter: 3,
		RoleGarnet:  2,
	}
	got := MultivariateComboProb(10, groups, 2, []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
		{Role: RoleGarnet, Min: 0, Max: 0},
	})
	want := 18.0 / 45.0
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("joint prob=%.10f want=%.10f", got, want)
	}
}

func TestComputeMultivariateReport(t *testing.T) {
	deck := &Deck{
		Name: "ComboTest",
		Main: []uint32{
			1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4, // 12 starters
			5, 5, 5, 6, 6, 6, // 6 extenders
			7, 7, 7, 8, 8, 8, 9, 9, 9, // 9 handtraps
			10, 10, 10, // 3 breakers
			11, 12, // 2 garnets
			13, 13, 13, 14, 14, 14, 15, 15, // 8 other
		},
	}
	overrides := map[uint32]CardRole{
		1: RoleStarter, 2: RoleStarter, 3: RoleStarter, 4: RoleStarter,
		5: RoleExtender, 6: RoleExtender,
		7: RoleHandtrap, 8: RoleHandtrap, 9: RoleHandtrap,
		10: RoleBoardbreaker,
		11: RoleGarnet, 12: RoleGarnet,
	}
	rep := ComputeMultivariateReport(deck, nil, overrides)
	if rep.MainCount != 40 {
		t.Fatalf("MainCount=%d want 40", rep.MainCount)
	}
	if rep.RoleCounts[RoleStarter] != 12 || rep.RoleCounts[RoleGarnet] != 2 {
		t.Fatalf("unexpected RoleCounts: %+v", rep.RoleCounts)
	}
	if len(rep.Combos) != 6 {
		t.Fatalf("expected 6 combo metrics, got %d", len(rep.Combos))
	}
	for _, c := range rep.Combos {
		if c.First < 0 || c.First > 1 || c.Second < 0 || c.Second > 1 {
			t.Fatalf("out-of-range prob for %s: first=%v second=%v", c.Key, c.First, c.Second)
		}
	}
}
