package duel

import (
	"os"
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

const sampleMalissBanishLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_SPECIAL_SUMMON)
	e1:SetType(EFFECT_TYPE_SINGLE+EFFECT_TYPE_TRIGGER_O)
	e1:SetProperty(EFFECT_FLAG_DELAY)
	e1:SetCode(EVENT_REMOVE)
	e1:SetCountLimit(1,id)
	e1:SetCost(s.spcost)
	e1:SetOperation(s.spop)
	c:RegisterEffect(e1)
end
function s.spcost(e,tp,eg,ep,ev,re,r,rp,chk)
	if chk==0 then return Duel.CheckLPCost(tp,300) end
	Duel.PayLPCost(tp,300)
end
function s.spop(e,tp,eg,ep,ev,re,r,rp)
	Duel.SpecialSummon(e:GetHandler(),0,tp,tp,false,false,POS_FACEUP)
end
`

const sampleBrandedLockLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_SPECIAL_SUMMON+CATEGORY_FUSION_SUMMON)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_FREE_CHAIN)
	e1:SetCountLimit(1,id,EFFECT_COUNT_CODE_OATH)
	e1:SetOperation(s.activate)
	c:RegisterEffect(e1)
end
function s.activate(e,tp,eg,ep,ev,re,r,rp)
	local e1=Effect.CreateEffect(e:GetHandler())
	e1:SetType(EFFECT_TYPE_FIELD)
	e1:SetProperty(EFFECT_FLAG_PLAYER_TARGET)
	e1:SetCode(EFFECT_CANNOT_SPECIAL_SUMMON)
	e1:SetTargetRange(1,0)
	e1:SetTarget(s.splimit)
	Duel.RegisterEffect(e1,tp)
end
function s.splimit(e,c)
	return not c:IsType(TYPE_FUSION) and c:IsLocation(LOCATION_EXTRA)
end
`

const sampleSelfNegateLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_NEGATE+CATEGORY_DESTROY)
	e1:SetType(EFFECT_TYPE_QUICK_O)
	e1:SetCode(EVENT_CHAINING)
	e1:SetRange(LOCATION_MZONE)
	e1:SetCountLimit(1,id)
	e1:SetOperation(s.negop)
	c:RegisterEffect(e1)
end
function s.negop(e,tp,eg,ep,ev,re,r,rp)
	Duel.NegateActivation(ev)
end
`

const sampleOppOnlyNegateLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_NEGATE)
	e1:SetType(EFFECT_TYPE_QUICK_O)
	e1:SetCode(EVENT_CHAINING)
	e1:SetRange(LOCATION_HAND)
	e1:SetCondition(s.negcon)
	e1:SetOperation(s.negop)
	c:RegisterEffect(e1)
end
function s.negcon(e,tp,eg,ep,ev,re,r,rp)
	return ep~=tp and Duel.IsChainNegatable(ev)
end
function s.negop(e,tp,eg,ep,ev,re,r,rp)
	Duel.NegateActivation(ev)
end
`

const sampleBackrowPopLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_DESTROY)
	e1:SetType(EFFECT_TYPE_ACTIVATE)
	e1:SetCode(EVENT_FREE_CHAIN)
	e1:SetTarget(s.target)
	e1:SetOperation(s.activate)
	c:RegisterEffect(e1)
end
function s.target(e,tp,eg,ep,ev,re,r,rp,chk,chkc)
	return Duel.IsExistingTarget(Card.IsSpellTrap,tp,LOCATION_ONFIELD,LOCATION_ONFIELD,1,nil)
end
function s.activate(e,tp,eg,ep,ev,re,r,rp)
	Duel.Destroy(tc,REASON_EFFECT)
end
`

const sampleMonsterPopLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_DESTROY)
	e1:SetType(EFFECT_TYPE_SINGLE+EFFECT_TYPE_TRIGGER_F)
	e1:SetCode(EVENT_SUMMON_SUCCESS)
	e1:SetTarget(s.target)
	e1:SetOperation(s.op)
	c:RegisterEffect(e1)
end
function s.target(e,tp,eg,ep,ev,re,r,rp,chk)
	return Duel.IsExistingTarget(Card.IsMonster,tp,LOCATION_MZONE,LOCATION_MZONE,1,nil)
end
function s.op(e,tp,eg,ep,ev,re,r,rp)
	Duel.Destroy(tc,REASON_EFFECT)
end
`

const sampleBeneficialCostLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_TOHAND+CATEGORY_SEARCH)
	e1:SetType(EFFECT_TYPE_IGNITION)
	e1:SetRange(LOCATION_MZONE)
	e1:SetCountLimit(1,id,EFFECT_COUNT_CODE_DUEL)
	e1:SetCost(s.cost)
	e1:SetOperation(s.op)
	c:RegisterEffect(e1)
end
function s.cost(e,tp,eg,ep,ev,re,r,rp,chk)
	Duel.SendtoGrave(g,REASON_COST)
	-- sends from LOCATION_DECK as cost
	local x=LOCATION_DECK
end
function s.op(e,tp,eg,ep,ev,re,r,rp)
	Duel.SendtoHand(g,nil,REASON_EFFECT)
	local y=LOCATION_DECK
end
`

func TestParseCardIRFromLuaLayersAndTactics(t *testing.T) {
	maliss := ParseCardIRFromLua(900001, sampleMalissBanishLua)
	if !maliss.HasScript || maliss.ParseConfidence != "full" {
		t.Fatalf("expected full parse for maliss script, got hasScript=%v conf=%q", maliss.HasScript, maliss.ParseConfidence)
	}
	if !maliss.HasBanishTrigger() || !maliss.HasHOPT || maliss.MaxLPCost != 300 {
		t.Fatalf("unexpected maliss IR: banish=%v hopt=%v lp=%d", maliss.HasBanishTrigger(), maliss.HasHOPT, maliss.MaxLPCost)
	}
	if !maliss.HasCostAction("PAY_LP") || !maliss.HasOpAction("SPECIAL_SUMMON") || !maliss.IsBeneficialYesNo() {
		t.Fatalf("expected PAY_LP + SPECIAL_SUMMON + beneficial yes/no, got effects=%+v", maliss.Effects)
	}

	branded := ParseCardIRFromLua(900002, sampleBrandedLockLua)
	if !branded.HasLock("CANNOT_SPECIAL_SUMMON") {
		t.Fatalf("expected CANNOT_SPECIAL_SUMMON lock on branded sample, got %v", branded.Locks)
	}
	if len(branded.TurnLockLabels) != 1 || branded.TurnLockLabels[0] != "Fusion Only (ED)" {
		t.Fatalf("expected TurnLockLabels=[Fusion Only (ED)], got %v", branded.TurnLockLabels)
	}

	selfNeg := ParseCardIRFromLua(900003, sampleSelfNegateLua)
	if !selfNeg.HasSelfNegateRisk || selfNeg.HasOppOnlyNegate {
		t.Fatalf("expected HasSelfNegateRisk=true, HasOppOnlyNegate=false; got %v/%v", selfNeg.HasSelfNegateRisk, selfNeg.HasOppOnlyNegate)
	}

	oppNeg := ParseCardIRFromLua(900004, sampleOppOnlyNegateLua)
	if oppNeg.HasSelfNegateRisk || !oppNeg.HasOppOnlyNegate || !oppNeg.IsHandtrap {
		t.Fatalf("expected opp-only handtrap negate, got self=%v opp=%v ht=%v", oppNeg.HasSelfNegateRisk, oppNeg.HasOppOnlyNegate, oppNeg.IsHandtrap)
	}

	stPop := ParseCardIRFromLua(900005, sampleBackrowPopLua)
	if !stPop.HasBackrowOnlyRemoval || stPop.HasMonsterOnlyRemoval {
		t.Fatalf("expected backrow-only removal, got st=%v mon=%v", stPop.HasBackrowOnlyRemoval, stPop.HasMonsterOnlyRemoval)
	}

	monPop := ParseCardIRFromLua(900006, sampleMonsterPopLua)
	if !monPop.HasMonsterOnlyRemoval || monPop.HasBackrowOnlyRemoval || !monPop.HasNormalSummonValue() {
		t.Fatalf("expected monster-only removal + normal summon trigger, got mon=%v st=%v ns=%v", monPop.HasMonsterOnlyRemoval, monPop.HasBackrowOnlyRemoval, monPop.HasNormalSummonValue())
	}

	benCost := ParseCardIRFromLua(900007, sampleBeneficialCostLua)
	if !benCost.HasBeneficialCost() || !benCost.HasOPD || !benCost.HasOpAction("SEARCH_DECK") {
		t.Fatalf("expected beneficial cost + OPD + SEARCH_DECK, got ben=%v opd=%v effects=%+v", benCost.HasBeneficialCost(), benCost.HasOPD, benCost.Effects)
	}
}

func TestCardIRPowersUntranslatedAutoPilotAndTurnLocks(t *testing.T) {
	scripts := map[uint32]string{
		910001: sampleMalissBanishLua,
		910002: sampleBrandedLockLua,
		910003: sampleSelfNegateLua,
		910004: sampleBackrowPopLua,
		910005: sampleMonsterPopLua,
	}
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			// Intentionally untranslated (empty Desc/DescEN/DescJA) to prove Lua Card-IR carries the logic!
			910001: {ID: 910001, Name: "未翻译代码卡A", Type: data.TypeMonster | data.TypeEffect},
			910002: {ID: 910002, Name: "未翻译融合魔法", Type: data.TypeSpell},
			910003: {ID: 910003, Name: "未翻译康怪", Type: data.TypeMonster | data.TypeEffect},
			910004: {ID: 910004, Name: "未翻译旋风", Type: data.TypeSpell | data.TypeQuickPlay},
			910005: {ID: 910005, Name: "未翻译雷帝", Type: data.TypeMonster | data.TypeEffect},
		},
	}

	st := NewDuelState(db, "IR Test", "P1", "P2", 8000)
	st.SetCardIRCache(NewCardIRCache(func(code uint32) (string, bool) {
		s, ok := scripts[code]
		return s, ok
	}))

	// 1. Turn-Locks from Lua IR on untranslated card.
	st.recordTurnLocks(0, 910002)
	if len(st.ActiveTurnLocks) != 1 || st.ActiveTurnLocks[0].Label != "Fusion Only (ED)" {
		t.Fatalf("expected Fusion Only (ED) turn lock from Lua IR, got %+v", st.ActiveTurnLocks)
	}
	if opt := ExtractCardOPTKindWithIR(db.Cards[910001], st.CardIR(910001)); opt != "HOPT" {
		t.Fatalf("expected HOPT from Lua IR, got %q", opt)
	}

	// 2. AutoPilot YesNo guard: never self-negate own chain link on untranslated omni-negate.
	st.ChainStack = []ChainLink{{Con: 0, Code: 910001}}
	if decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910003}, 1) {
		t.Fatal("expected AutoPilot to decline self-negating own chain link via Lua Card-IR")
	}
	st.ChainStack = nil

	// 3. AutoPilot YesNo guard: accept Maliss banish revive at 8000 LP, decline at 300 LP (fatal LP cost from Lua!).
	if !decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910001}, 1) {
		t.Fatal("expected AutoPilot to accept untranslated banish-revive at 8000 LP via Lua Card-IR")
	}
	st.LP[0] = 300
	if decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910001}, 1) {
		t.Fatal("expected AutoPilot to decline fatal 300 LP cost parsed from Lua Card-IR")
	}
	st.LP[0] = 8000

	// 4. AutoPilot YesNo guard: decline backrow-only pop when opponent has 0 S/T, accept when opp has 1 S/T.
	if decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910004}, 1) {
		t.Fatal("expected AutoPilot to decline untranslated backrow-only pop with 0 opponent backrow")
	}
	st.SZone[1][0] = &FieldCard{Code: 10045474}
	if !decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910004}, 1) {
		t.Fatal("expected AutoPilot to accept untranslated backrow-only pop when opponent has backrow")
	}

	// 5. AutoPilot YesNo guard: decline monster-only pop when opponent has 0 monsters and we have 1.
	st.MZone[0][0] = &FieldCard{Code: 910005, ATK: 2400}
	if decideBotYesNo(st, Prompt{Kind: PromptSelectEffectYN, Player: 0, EffectCode: 910005}, 1) {
		t.Fatal("expected AutoPilot to decline untranslated monster-only pop when only own monster is on board")
	}
}

func TestLiveScriptDirCardIRSmoke(t *testing.T) {
	root := filepath.Join("..", "..", "..", "build", "gframe")
	if _, err := os.Stat(filepath.Join(root, "script")); err != nil {
		if _, err2 := os.Stat(filepath.Join(root, "repositories")); err2 != nil {
			t.Skip("no local build/gframe script directory available")
		}
	}
	cache := NewCardIRCache(NewDirScriptLoader(root))
	// Ash Blossom & Joyous Spring (14558127)
	if ir := cache.Get(14558127); ir != nil {
		if !ir.IsHandtrap || !ir.HasHOPT || (!ir.HasCategory("NEGATE") && !ir.HasCategory("DISABLE")) {
			t.Fatalf("unexpected live Ash IR: ht=%v hopt=%v cats=%v", ir.IsHandtrap, ir.HasHOPT, ir.Categories)
		}
	}
	// Super Starslayer TY-PHON - Sky Crisis (93039339)
	if ir := cache.Get(93039339); ir != nil {
		if !ir.LocksFurtherSummons(true) {
			t.Fatalf("expected live TY-PHON script to report LocksFurtherSummons, locks=%v", ir.Locks)
		}
	}
	// Branded Fusion (44362883)
	if ir := cache.Get(44362883); ir != nil {
		if !ir.HasLock("CANNOT_SPECIAL_SUMMON") {
			t.Fatalf("expected live Branded Fusion script to have CANNOT_SPECIAL_SUMMON, locks=%v", ir.Locks)
		}
		if ir.FloodgateForce(LocSZone, false) != 0 {
			t.Fatalf("lingering spell restriction must not look like an on-field floodgate")
		}
	}
}

func TestCardIRTrainMyMatInterruptionsAndFloodgates(t *testing.T) {
	const clonedFloodgateAndQuickLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetType(EFFECT_TYPE_FIELD)
	e1:SetRange(LOCATION_MZONE)
	e1:SetCode(EFFECT_CANNOT_ACTIVATE)
	e1:SetProperty(EFFECT_FLAG_PLAYER_TARGET)
	e1:SetTargetRange(0,1)
	c:RegisterEffect(e1)
	local e2=e1:Clone()
	e2:SetTargetRange(1,1)
	e2:SetCondition(s.btcon)
	c:RegisterEffect(e2)
	local e3=Effect.CreateEffect(c)
	e3:SetCategory(CATEGORY_DESTROY)
	e3:SetType(EFFECT_TYPE_QUICK_O)
	e3:SetCode(EVENT_FREE_CHAIN)
	e3:SetRange(LOCATION_MZONE)
	c:RegisterEffect(e3)
	local e4=e3:Clone()
	e4:SetCategory(CATEGORY_NEGATE)
	e4:SetRange(LOCATION_GRAVE)
	c:RegisterEffect(e4)
end
function s.btcon(e)
	return Duel.IsBattlePhase()
end
`
	ir := ParseCardIRFromLua(920001, clonedFloodgateAndQuickLua)
	if len(ir.Effects) != 4 {
		t.Fatalf("expected 4 effects including :Clone(), got %d", len(ir.Effects))
	}
	if got := ir.FloodgateForce(LocMZone, false); got != 1.0 {
		t.Fatalf("expected one-sided floodgate force 1.0, got %v", got)
	}
	if got := ir.FloodgateForce(LocMZone, true); got != 0 {
		t.Fatalf("face-down monster must have 0 floodgate force, got %v", got)
	}
	if got := ir.InterruptForce(LocMZone, false, false, false); got != 0.5 {
		t.Fatalf("expected MZone quick destroy force 0.5, got %v", got)
	}
	if got := ir.InterruptForce(LocGrave, false, false, false); got != 1.0 {
		t.Fatalf("expected cloned GY quick negate force 1.0, got %v", got)
	}

	// Set Trap vs Trap in hand (without EFFECT_TRAP_ACT_IN_HAND).
	trapPop := ParseCardIRFromLua(920002, sampleBackrowPopLua)
	if got := trapPop.InterruptForce(LocHand, false, true, false); got != 0 {
		t.Fatalf("normal trap without hand clause must have 0 hand interrupt force, got %v", got)
	}
	if got := trapPop.InterruptForce(LocSZone, true, true, false); got != 0.5 {
		t.Fatalf("set disruptive trap must have 0.5 interrupt force, got %v", got)
	}

	// Handtrap wasted on field vs self-summoning handtrap.
	oppNeg := ParseCardIRFromLua(920003, sampleOppOnlyNegateLua)
	if !oppNeg.IsWastedOnField(true) {
		t.Fatal("expected hand-only negate monster to report IsWastedOnField=true")
	}
	const selfSummonHTLua = `
local s,id=GetID()
function s.initial_effect(c)
	local e1=Effect.CreateEffect(c)
	e1:SetCategory(CATEGORY_SPECIAL_SUMMON+CATEGORY_DESTROY)
	e1:SetType(EFFECT_TYPE_QUICK_O)
	e1:SetCode(EVENT_FREE_CHAIN)
	e1:SetRange(LOCATION_HAND)
	c:RegisterEffect(e1)
end
`
	selfSp := ParseCardIRFromLua(920004, selfSummonHTLua)
	if !selfSp.IsHandtrap || selfSp.IsWastedOnField(true) {
		t.Fatalf("self-summoning handtrap must not report IsWastedOnField, ht=%v wasted=%v", selfSp.IsHandtrap, selfSp.IsWastedOnField(true))
	}
}
