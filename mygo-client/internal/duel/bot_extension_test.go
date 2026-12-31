package duel

import (
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

const summonScript = `
function s.initial_effect(c)
 local e1=Effect.CreateEffect(c)
 e1:SetCategory(CATEGORY_SPECIAL_SUMMON)
 e1:SetType(EFFECT_TYPE_IGNITION)
 e1:SetRange(LOCATION_MZONE)
 e1:SetOperation(s.op)
 c:RegisterEffect(e1)
end
function s.op(e,tp,eg,ep,ev,re,r,rp)
 Duel.SpecialSummon(g,0,tp,tp,false,false,POS_FACEUP)
end`

func TestExtensionBeforeMaterials(t *testing.T) {
	for _, kind := range []uint32{data.TypeLink, data.TypeXyz, data.TypeSynchro} {
		material := ActionOption{Category: 5, Loc: LocMZone, Code: 11, Seq: 2, Index: 4, Con: 1}
		boss := ActionOption{Category: 1, Loc: LocExtra, Code: 22, Index: 2, Con: 1}
		st, coach := tacticalDuel(material, boss)
		st.ActivePrompt.Player, st.TurnPlayer = 1, 1
		st.MZone[1][2] = &FieldCard{Code: 11, Pos: PosFaceUpAttack}
		st.MZone[1][3] = &FieldCard{Code: 12, Pos: PosFaceUpAttack}
		st.DB.Cards[11] = &data.Card{ID: 11, Type: data.TypeMonster}
		st.DB.Cards[22] = &data.Card{ID: 22, Type: data.TypeMonster | kind, LevelRaw: 2}
		st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return summonScript, true })
		checkTactic(t, coach, st, idleWire(boss), idleWire(boss))
		coach.style = "Combo"
		st.botReads.turn[0].maxxC = true
		checkTactic(t, coach, st, idleWire(boss), idleWire(boss))
		st.botReads.turn[0].maxxC = false
		st.TurnSummons[1] = 4
		checkTactic(t, coach, st, idleWire(boss), idleWire(boss))
		st.TurnSummons[1] = 2
		st.MZone[1][2].Disabled = true
		checkTactic(t, coach, st, idleWire(boss), idleWire(boss))
		st.MZone[1][2].Disabled = false
		checkTactic(t, coach, st, idleWire(boss), idleWire(material))
		checkTactic(t, coach, st, idleWire(boss), idleWire(boss))
		if coach.extensions != [2]int{0, 1} {
			t.Fatalf("unexpected overrides: %v", coach.extensions)
		}
	}
}

func TestRejectRiskyExtensions(t *testing.T) {
	for _, change := range [][2]string{
		{"e1:SetOperation", "e1:SetCost(s.cost)\n e1:SetOperation"},
		{"Duel.SpecialSummon", "Duel.PayLPCost(tp,1000)\n Duel.SpecialSummon"},
		{"Duel.SpecialSummon", "e2:SetCode(EFFECT_CANNOT_SPECIAL_SUMMON)\n Duel.SpecialSummon"},
		{"tp,tp", "tp,1-tp"},
		{"s.op)", "s.unknown)"},
		{"c:RegisterEffect(e1)", "c:RegisterEffect(e1)\n local e2=e1:Clone()\n c:RegisterEffect(e2)"},
	} {
		st, _ := tacticalDuel()
		st.MZone[0][0] = &FieldCard{Code: 11, Pos: PosFaceUpAttack}
		st.DB.Cards[11] = &data.Card{ID: 11, Type: data.TypeMonster}
		st.IRCache = NewCardIRCache(func(uint32) (string, bool) { return strings.Replace(summonScript, change[0], change[1], 1), true })
		if freeSummonOffer(st, 0, ActionOption{Code: 11, Category: 5, Loc: LocMZone}) {
			t.Errorf("accepted %s", change[1])
		}
	}
}

func TestInstalledExtensionScripts(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	if !HasYGOProCore(root) {
		t.Skip("local Fluorohydride core unavailable")
	}
	st, _ := tacticalDuel()
	st.SetScriptRoot(root)
	for _, tc := range []struct {
		code, loc uint32
		want      bool
	}{
		{41306080, LocHand, true}, {41306080, LocMZone, false}, // Hiyari @Ignister
		{78751195, LocHand, true},  // Doshin @Ignister
		{53251824, LocMZone, true}, // Raidraptor - Vanishing Lanius
		{61668670, LocMZone, true}, // G Golem Crystal Heart
		{27182739, LocHand, false}, // Mathmech Sigma restricts Extra Deck summons
	} {
		st.DB.Cards[tc.code] = &data.Card{ID: tc.code, Type: data.TypeMonster}
		st.MZone[0][0] = &FieldCard{Code: tc.code, Pos: PosFaceUpAttack}
		if got := freeSummonOffer(st, 0, ActionOption{Category: 5, Code: tc.code, Loc: tc.loc}); got != tc.want {
			t.Errorf("%d loc %d: got %t, script: %+v", tc.code, tc.loc, got, st.CardIR(tc.code))
		}
	}
}
