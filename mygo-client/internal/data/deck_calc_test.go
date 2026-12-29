package data

import (
	"encoding/base64"
	"math"
	"testing"
)

func makeTestCalcDeck() (*Deck, *CardDB, map[uint32]CardRole) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			69272449: {ID: 69272449, Name: "Maliss <P> White Rabbit", NameEN: "Maliss <P> White Rabbit", Type: TypeMonster | TypeEffect, ATK: 1200},
			96676583: {ID: 96676583, Name: "Maliss <P> Chessy Cat", NameEN: "Maliss <P> Chessy Cat", Type: TypeMonster | TypeEffect, ATK: 1500},
			68337209: {ID: 68337209, Name: "Maliss in Underground", NameEN: "Maliss in Underground", Type: TypeSpell | TypeField},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect | TypeTuner, ATK: 0},
			55144522: {ID: 55144522, Name: "Filler Spell", NameEN: "Filler Spell", Type: TypeSpell},
			99990001: {ID: 99990001, Name: "Engine Garnet", NameEN: "Engine Garnet", Type: TypeMonster | TypeNormal, ATK: 500},
			99990002: {ID: 99990002, Name: "Nommi Boss", NameEN: "Nommi Boss", Type: TypeMonster | TypeEffect, ATK: 3000, DescEN: "Cannot be Normal Summoned/Set. Must be Special Summoned."},
		},
	}
	d := &Deck{Name: "CalcTest"}
	// 2x White Rabbit (starter), 2x Chessy Cat (starter), 2x Underground (extender), 3x Ash (handtrap), 2x Garnet, 1x Nommi Boss, 28x Filler (split across 10 unique 3-ofs/1-ofs) = 40
	addN := func(id uint32, n int) {
		for i := 0; i < n; i++ {
			d.Main = append(d.Main, id)
		}
	}
	addN(69272449, 2)
	addN(96676583, 2)
	addN(68337209, 2)
	addN(14558127, 3)
	addN(99990001, 2)
	addN(99990002, 1)
	for k := 0; k < 9; k++ {
		fid := uint32(55144522 + k)
		if db.Cards[fid] == nil {
			db.Cards[fid] = &Card{ID: fid, Name: "Filler Spell", Type: TypeSpell}
		}
		addN(fid, 3)
	}
	addN(55144522+9, 1)
	db.Cards[55144522+9] = &Card{ID: 55144522 + 9, Name: "Filler OneOf", Type: TypeSpell}

	roles := map[uint32]CardRole{
		69272449: RoleStarter,
		96676583: RoleStarter,
		68337209: RoleExtender,
		14558127: RoleHandtrap,
		99990001: RoleGarnet,
	}
	return d, db, roles
}

func TestEvalComboExprExactMatchesHypergeom(t *testing.T) {
	d, db, roles := makeTestCalcDeck()

	// Single role check: Starter >= 1 (4 starters in 40) must match HypergeomAtLeast(40, 4, 5, 1) exactly.
	res, err := EvalComboExpr(d, db, roles, "Starter >= 1")
	if err != nil {
		t.Fatalf("EvalComboExpr failed: %v", err)
	}
	if !res.Exact {
		t.Fatal("expected exact evaluation for simple expression")
	}
	want5 := HypergeomAtLeast(40, 4, 5, 1)
	want6 := HypergeomAtLeast(40, 4, 6, 1)
	if math.Abs(res.FirstProb-want5) > 1e-9 || math.Abs(res.SecondProb-want6) > 1e-9 {
		t.Fatalf("got (%.6f, %.6f), want (%.6f, %.6f)", res.FirstProb, res.SecondProb, want5, want6)
	}

	// Card-name + arithmetic + boolean expression:
	// ("WhiteRabbit" + "ChessyCat" >= 1) && Garnet == 0
	// Must match exact multivariate probability for 4 starters >= 1 AND 2 garnets == 0.
	res2, err := EvalComboExpr(d, db, roles, "(WhiteRabbit + ChessyCat >= 1) && Garnet == 0")
	if err != nil {
		t.Fatalf("EvalComboExpr boolean failed: %v", err)
	}
	// Exact: P(0 garnet) - P(0 garnet && 0 starter) = (C(38,5) - C(34,5)) / C(40,5)
	wantClean := (nChooseK(38, 5) - nChooseK(34, 5)) / nChooseK(40, 5)
	if math.Abs(res2.FirstProb-wantClean) > 1e-9 {
		t.Fatalf("clean combo prob = %.6f, want %.6f", res2.FirstProb, wantClean)
	}
}

func TestOptimizeDeckRatiosKeepExpandTrim(t *testing.T) {
	d, db, roles := makeTestCalcDeck()
	// Add 2 extra fillers so deck is 42 cards -> Trim strategy is also eligible!
	d.Main = append(d.Main, 55144522+9, 55144522+9)

	opt, err := OptimizeDeckRatios(d, db, nil, roles, "WhiteRabbit >= 1 || ChessyCat >= 1", 5, 0.60)
	if err != nil {
		t.Fatalf("OptimizeDeckRatios failed: %v", err)
	}
	if len(opt.KeepPlans) == 0 {
		t.Fatal("expected at least one Keep-size swap plan")
	}
	if len(opt.ExpandPlans) == 0 {
		t.Fatal("expected at least one Expand plan")
	}
	if len(opt.TrimPlans) == 0 {
		t.Fatal("expected at least one Trim plan on 42-card deck")
	}
	if !opt.KeepPlans[0].IsBest || opt.KeepPlans[0].NewDeckSize != len(d.Main) {
		t.Fatalf("unexpected best KeepPlan: %+v", opt.KeepPlans[0])
	}
	if opt.KeepPlans[0].NewProb <= opt.CurrentRate {
		t.Fatalf("expected KeepPlan to improve rate: %f <= %f", opt.KeepPlans[0].NewProb, opt.CurrentRate)
	}

	// Verify ApplyRatioPlan preserves deck size on KeepPlan and increases copies accurately.
	applied := ApplyRatioPlan(d, opt.KeepPlans[0])
	if len(applied.Main) != len(d.Main) {
		t.Fatalf("applied KeepPlan changed deck size: %d != %d", len(applied.Main), len(d.Main))
	}
}

func TestComputeDuplicateBrickReportExactDP(t *testing.T) {
	// Small 6-card deck: [A, A, B, B, C, D], draw 5:
	// Impossible to draw 5 cards without at least one duplicate since only 4 unique cards exist -> 100%!
	dSmall := &Deck{Main: []uint32{1, 1, 2, 2, 3, 4}}
	rSmall := ComputeDuplicateBrickReport(dSmall, nil)
	if math.Abs(rSmall.AnyDupFirst-1.0) > 1e-9 {
		t.Fatalf("expected 100%% duplicate rate on 4 unique cards in draw 5, got %.6f", rSmall.AnyDupFirst)
	}

	// 40-card deck with all singletons -> 0% duplicate rate.
	dHighlander := &Deck{}
	for i := uint32(1); i <= 40; i++ {
		dHighlander.Main = append(dHighlander.Main, i)
	}
	rHigh := ComputeDuplicateBrickReport(dHighlander, nil)
	if rHigh.AnyDupFirst != 0 || rHigh.AnyDupSec != 0 || len(rHigh.Rows) != 0 {
		t.Fatalf("expected 0%% duplicate rate on singleton deck, got %+v", rHigh)
	}

	// 40-card deck with one 3-of + 37 singletons -> AnyDupFirst == HypergeomAtLeast(40, 3, 5, 2)
	dOne3 := &Deck{Main: []uint32{100, 100, 100}}
	for i := uint32(200); i < 237; i++ {
		dOne3.Main = append(dOne3.Main, i)
	}
	rOne3 := ComputeDuplicateBrickReport(dOne3, nil)
	want := HypergeomAtLeast(40, 3, 5, 2)
	if math.Abs(rOne3.AnyDupFirst-want) > 1e-9 {
		t.Fatalf("single 3-of AnyDupFirst = %.6f, want %.6f", rOne3.AnyDupFirst, want)
	}
}

func TestComputeInterruptionRiskAndReasoningOdds(t *testing.T) {
	traps := DefaultOpponentHandtraps()
	// Only search chokepoint enabled -> only 3x Ash Blossom active
	risk := ComputeInterruptionRisk(40, 5, traps, map[string]bool{"search": true})
	wantAsh := HypergeomAtLeast(40, 3, 5, 1)
	if risk.ActiveCopies != 3 || math.Abs(risk.InterruptProb-wantAsh) > 1e-9 {
		t.Fatalf("unexpected interruption risk: %+v (want %.6f)", risk, wantAsh)
	}

	// Reasoning / Monster Gate: 40-card deck with 3 summonable monsters -> 37 non-monsters
	// E[milled] = 37 / 4 = 9.25, E[excavated] = 38 / 4 = 9.50
	r := ComputeReasoningOdds(40, 3)
	if math.Abs(r.ExpectedMilled-9.25) > 1e-9 || math.Abs(r.ExpectedExcavated-9.50) > 1e-9 {
		t.Fatalf("unexpected Reasoning odds: %+v", r)
	}

	// CountNormalSummonableMonsters excludes "Cannot be Normal Summoned/Set" Nommi Boss.
	d, db, _ := makeTestCalcDeck()
	// Summonable monsters in test deck: 2x White Rabbit + 2x Chessy Cat + 3x Ash + 2x Garnet = 9 (excludes Nommi Boss)
	if got := CountNormalSummonableMonsters(d, db); got != 9 {
		t.Fatalf("CountNormalSummonableMonsters = %d, want 9", got)
	}
}

func TestImportYGOMobileURLAndBase64YDK(t *testing.T) {
	// YGOMobile URL
	urlStr := "ygo://deck?name=MyMaliss&main=69272449,96676583,68337209&extra=93039339&side=14558127"
	d1, fmt1, err := ImportDeckText(urlStr, nil)
	if err != nil {
		t.Fatalf("ImportDeckText(YGOMobile URL) failed: %v", err)
	}
	if fmt1 != "YGOMobile URL" || len(d1.Main) != 3 || len(d1.Extra) != 1 || len(d1.Side) != 1 {
		t.Fatalf("unexpected YGOMobile import: fmt=%q deck=%+v", fmt1, d1)
	}

	// Base64-encoded .ydk text
	ydk := "#created by test\n#main\n69272449\n96676583\n#extra\n93039339\n!side\n14558127\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(ydk))
	d2, fmt2, err := ImportDeckText(b64, nil)
	if err != nil {
		t.Fatalf("ImportDeckText(Base64 YDK) failed: %v", err)
	}
	if fmt2 != "Base64 YDK" || len(d2.Main) != 2 || len(d2.Extra) != 1 || len(d2.Side) != 1 {
		t.Fatalf("unexpected Base64 YDK import: fmt=%q deck=%+v", fmt2, d2)
	}
}
