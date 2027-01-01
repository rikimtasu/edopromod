package data

import (
	"slices"
	"strings"
	"testing"
)

func TestMatchupCoverageAndPlans(t *testing.T) {
	db := strategyFixture()
	d := &Deck{Main: []uint32{1, 2, 14558127, 14558127}}
	for id := uint32(100); id < 112; id++ {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeNormal, LevelRaw: 7}
		d.Main = append(d.Main, id, id, id)
	}
	db.Cards[14558127] = &Card{ID: 14558127, Type: TypeMonster | TypeEffect}
	for _, group := range sideMatchups {
		for _, id := range group.answers {
			db.Cards[id] = &Card{ID: id, Type: TypeSpell}
		}
	}
	bl := &Banlist{Limits: map[uint32]int{27204311: 0, 18144506: 1}}
	coverSideMatchups(d, db, bl, 8, []catalogCard{{ID: 8267140, Copies: 1, Rate: 80}})
	if slices.Contains(d.Side, 27204311) || d.CountCopies(db, 8267140) != 1 || !ValidateDeck(d, db, bl).Legal {
		t.Fatalf("illegal or ignored catalog preference: %v", d.Side)
	}
	before := d.Fingerprint()
	plans := AutoGenerateSidePlans(d, db, map[uint32]CardRole{14558127: RoleHandtrap, 1: RoleStarter, 2: RoleBoardbreaker})
	var matched int
	for _, plan := range plans {
		if !strings.HasPrefix(plan.ID, "auto_vs_") {
			continue
		}
		matched++
		trial := d.Clone()
		if _, err := ApplySidePlan(trial, db, plan); err != nil || !ValidateDeck(trial, db, bl).Legal || len(trial.Main) != 40 || CheckBuildTargets(trial, db) != nil || slices.Contains(plan.SideOut, 2) {
			t.Fatalf("unsafe swap %+v: %v", plan, err)
		}
	}
	if matched != len(sideMatchups) || before != d.Fingerprint() {
		t.Fatalf("unexpected generated plans: %+v", plans)
	}
}

func TestSideCoverageAvoidsConflictingShifter(t *testing.T) {
	db := strategyFixture()
	db.Cards[91800273] = &Card{ID: 91800273, Type: TypeMonster | TypeEffect}
	d := &Deck{Main: []uint32{8, 8, 8, 8, 8, 8}, Side: []uint32{4}}
	fillSideStaples(d, db, nil, 15)
	if !slices.Equal(d.Side, []uint32{4}) {
		t.Fatalf("unexpected Shifter recommendation in a GY deck: %v", d.Side)
	}
}
