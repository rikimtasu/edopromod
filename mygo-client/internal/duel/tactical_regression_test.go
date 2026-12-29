package duel

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

type tacticalRegressionSuite struct {
	SchemaVersion int                        `json:"schema_version"`
	Description   string                     `json:"description"`
	Cards         map[uint32]tacticalCardDef `json:"cards"`
	Cases         []tacticalRegressionCase   `json:"cases"`
}

type tacticalCardDef struct {
	Name      string   `json:"name"`
	TypeFlags []string `json:"type_flags"`
	ATK       int32    `json:"atk"`
	DEF       int32    `json:"def"`
	Level     uint32   `json:"level"`
	DescEN    string   `json:"desc_en"`
}

type tacticalRegressionCase struct {
	ID           string             `json:"id"`
	Category     string             `json:"category"`
	Role         string             `json:"role"`
	SourceReplay string             `json:"source_replay"`
	Note         string             `json:"note"`
	State        tacticalStateSpec  `json:"state"`
	Prompt       tacticalPromptSpec `json:"prompt"`
	Expect       tacticalExpectSpec `json:"expect"`
}

type tacticalFieldCardSpec struct {
	Seq      int    `json:"seq"`
	Code     uint32 `json:"code"`
	ATK      int32  `json:"atk"`
	DEF      int32  `json:"def"`
	Pos      string `json:"pos"`
	Disabled bool   `json:"disabled"`
}

type tacticalChainLinkSpec struct {
	LinkNo  int    `json:"link_no"`
	Code    uint32 `json:"code"`
	Con     int    `json:"con"`
	Loc     string `json:"loc"`
	Seq     int    `json:"seq"`
	Negated bool   `json:"negated"`
	Solved  bool   `json:"solved"`
}

type tacticalStateSpec struct {
	Turn       int                        `json:"turn"`
	Phase      string                     `json:"phase"`
	TurnPlayer int                        `json:"turn_player"`
	CompatMode bool                       `json:"compat_mode"`
	LP         [2]int                     `json:"lp"`
	MZone      [2][]tacticalFieldCardSpec `json:"mzone"`
	SZone      [2][]tacticalFieldCardSpec `json:"szone"`
	Hand       [2][]uint32                `json:"hand"`
	ChainStack []tacticalChainLinkSpec    `json:"chain_stack"`
}

type tacticalActionSpec struct {
	Category int    `json:"category"`
	Index    int    `json:"index"`
	Code     uint32 `json:"code"`
	Loc      string `json:"loc"`
	Seq      int    `json:"seq"`
}

type tacticalCardChoiceSpec struct {
	Index int    `json:"index"`
	Code  uint32 `json:"code"`
	Con   int    `json:"con"`
	Loc   string `json:"loc"`
	Seq   int    `json:"seq"`
}

type tacticalPromptSpec struct {
	Kind       string                   `json:"kind"`
	Player     int                      `json:"player"`
	SelectHint uint64                   `json:"select_hint"`
	EffectCode uint32                   `json:"effect_code"`
	Title      string                   `json:"title"`
	Min        int                      `json:"min"`
	Max        int                      `json:"max"`
	CanBP      bool                     `json:"can_bp"`
	CanEP      bool                     `json:"can_ep"`
	Cancelable bool                     `json:"cancelable"`
	Forced     bool                     `json:"forced"`
	Actions    []tacticalActionSpec     `json:"actions"`
	Cards      []tacticalCardChoiceSpec `json:"cards"`
}

type tacticalMatchSpec struct {
	YesNo          *bool  `json:"yes_no"`
	ActionCategory *int   `json:"action_category"`
	ActionIndex    *int   `json:"action_index"`
	CardIndex      *int   `json:"card_index"`
	CardID         uint32 `json:"card_id"`
}

type tacticalExpectSpec struct {
	Mode  string              `json:"mode"` // "prefer" or "avoid"
	Match []tacticalMatchSpec `json:"match"`
}

func parseTacticalTypeFlags(flags []string) uint32 {
	var out uint32
	for _, f := range flags {
		switch strings.ToLower(f) {
		case "monster":
			out |= data.TypeMonster
		case "spell":
			out |= data.TypeSpell
		case "trap":
			out |= data.TypeTrap
		case "normal":
			out |= data.TypeNormal
		case "effect":
			out |= data.TypeEffect
		case "fusion":
			out |= data.TypeFusion
		case "ritual":
			out |= data.TypeRitual
		case "synchro":
			out |= data.TypeSynchro
		case "xyz":
			out |= data.TypeXyz
		case "link":
			out |= data.TypeLink
		case "quickplay":
			out |= data.TypeQuickPlay
		case "continuous":
			out |= data.TypeContinuous
		case "equip":
			out |= data.TypeEquip
		case "field":
			out |= data.TypeField
		case "counter":
			out |= data.TypeCounter
		}
	}
	return out
}

func parseTacticalPhase(s string) uint16 {
	switch strings.ToUpper(s) {
	case "DP", "DRAW":
		return PhaseDraw
	case "SP", "STANDBY":
		return PhaseStandby
	case "M1", "MAIN1":
		return PhaseMain1
	case "BP", "BATTLE":
		return PhaseBattle
	case "M2", "MAIN2":
		return PhaseMain2
	case "EP", "END":
		return PhaseEnd
	default:
		return PhaseMain1
	}
}

func parseTacticalLoc(s string) uint32 {
	switch strings.ToLower(s) {
	case "deck":
		return LocDeck
	case "hand":
		return LocHand
	case "mzone":
		return LocMZone
	case "szone":
		return LocSZone
	case "grave", "gy":
		return LocGrave
	case "removed", "banished":
		return LocRemoved
	case "extra":
		return LocExtra
	default:
		return LocMZone
	}
}

func parseTacticalPos(s string) uint32 {
	switch strings.ToLower(s) {
	case "faceup_atk":
		return PosFaceUpAttack
	case "facedown_atk":
		return PosFaceDownAttack
	case "faceup_def":
		return PosFaceUpDefense
	case "facedown_def":
		return PosFaceDownDefense
	default:
		return PosFaceUpAttack
	}
}

func parseTacticalPromptKind(t *testing.T, s string) PromptKind {
	t.Helper()
	switch strings.ToLower(s) {
	case "idle_cmd":
		return PromptIdleCmd
	case "select_card":
		return PromptSelectCard
	case "select_chain":
		return PromptSelectChain
	case "select_yes_no":
		return PromptSelectYesNo
	case "select_effect_yn":
		return PromptSelectEffectYN
	default:
		t.Fatalf("unknown prompt kind %q", s)
		return PromptNone
	}
}

func buildTacticalCardDB(cards map[uint32]tacticalCardDef) *data.CardDB {
	db := &data.CardDB{Cards: make(map[uint32]*data.Card, len(cards))}
	for id, def := range cards {
		db.Cards[id] = &data.Card{
			ID:     id,
			Name:   def.Name,
			Type:   parseTacticalTypeFlags(def.TypeFlags),
			ATK:    def.ATK,
			DEF:    def.DEF,
			LevelRaw: def.Level,
			DescEN: def.DescEN,
		}
	}
	return db
}

func buildTacticalDuelState(t *testing.T, db *data.CardDB, tc tacticalRegressionCase) *DuelState {
	t.Helper()
	startLP := tc.State.LP[0]
	if startLP <= 0 {
		startLP = 8000
	}
	st := NewDuelState(db, tc.ID, "Playmaker", "Opponent", startLP)
	if tc.State.LP[0] > 0 {
		st.LP[0] = tc.State.LP[0]
	}
	if tc.State.LP[1] > 0 {
		st.LP[1] = tc.State.LP[1]
	}
	st.Turn = tc.State.Turn
	if st.Turn <= 0 {
		st.Turn = 1
	}
	st.Phase = parseTacticalPhase(tc.State.Phase)
	st.TurnPlayer = tc.State.TurnPlayer
	st.CompatMode = tc.State.CompatMode

	for p := 0; p < 2; p++ {
		for _, fc := range tc.State.MZone[p] {
			if fc.Seq < 0 || fc.Seq >= len(st.MZone[p]) {
				t.Fatalf("case %s: invalid mzone seq %d", tc.ID, fc.Seq)
			}
			st.MZone[p][fc.Seq] = &FieldCard{
				Code:     fc.Code,
				Con:      p,
				Loc:      LocMZone,
				Seq:      fc.Seq,
				Pos:      parseTacticalPos(fc.Pos),
				ATK:      fc.ATK,
				DEF:      fc.DEF,
				Disabled: fc.Disabled,
			}
		}
		for _, fc := range tc.State.SZone[p] {
			if fc.Seq < 0 || fc.Seq >= len(st.SZone[p]) {
				t.Fatalf("case %s: invalid szone seq %d", tc.ID, fc.Seq)
			}
			st.SZone[p][fc.Seq] = &FieldCard{
				Code:     fc.Code,
				Con:      p,
				Loc:      LocSZone,
				Seq:      fc.Seq,
				Pos:      parseTacticalPos(fc.Pos),
				Disabled: fc.Disabled,
			}
		}
		for i, code := range tc.State.Hand[p] {
			st.Hand[p] = append(st.Hand[p], &FieldCard{
				Code: code,
				Con:  p,
				Loc:  LocHand,
				Seq:  i,
			})
		}
	}

	for _, cl := range tc.State.ChainStack {
		name := ""
		if c := db.Cards[cl.Code]; c != nil {
			name = c.Name
		}
		st.ChainStack = append(st.ChainStack, ChainLink{
			LinkNo:  cl.LinkNo,
			Code:    cl.Code,
			Con:     cl.Con,
			Loc:     parseTacticalLoc(cl.Loc),
			Seq:     cl.Seq,
			Name:    name,
			Negated: cl.Negated,
			Solved:  cl.Solved,
		})
	}

	pr := Prompt{
		Kind:       parseTacticalPromptKind(t, tc.Prompt.Kind),
		Player:     tc.Prompt.Player,
		SelectHint: tc.Prompt.SelectHint,
		EffectCode: tc.Prompt.EffectCode,
		Title:      tc.Prompt.Title,
		Min:        tc.Prompt.Min,
		Max:        tc.Prompt.Max,
		CanBP:      tc.Prompt.CanBP,
		CanEP:      tc.Prompt.CanEP,
		Cancelable: tc.Prompt.Cancelable,
		Forced:     tc.Prompt.Forced,
	}
	for _, a := range tc.Prompt.Actions {
		pr.Actions = append(pr.Actions, ActionOption{
			Category: a.Category,
			Index:    a.Index,
			Code:     a.Code,
			Con:      tc.Prompt.Player,
			Loc:      parseTacticalLoc(a.Loc),
			Seq:      a.Seq,
		})
	}
	for _, ch := range tc.Prompt.Cards {
		pr.Cards = append(pr.Cards, CardChoice{
			Index: ch.Index,
			Code:  ch.Code,
			Con:   ch.Con,
			Loc:   parseTacticalLoc(ch.Loc),
			Seq:   ch.Seq,
		})
	}
	st.ActivePrompt = pr
	return st
}

func matchesTacticalResponse(t *testing.T, st *DuelState, resp []byte, m tacticalMatchSpec) bool {
	t.Helper()
	switch st.ActivePrompt.Kind {
	case PromptSelectYesNo, PromptSelectEffectYN:
		if len(resp) < 4 || m.YesNo == nil {
			return false
		}
		got := binary.LittleEndian.Uint32(resp[:4]) != 0
		return got == *m.YesNo

	case PromptIdleCmd:
		if len(resp) < 4 {
			return false
		}
		val := binary.LittleEndian.Uint32(resp[:4])
		gotCat := int(val & 0xFFFF)
		gotIdx := int(val >> 16)
		if m.ActionCategory != nil && gotCat != *m.ActionCategory {
			return false
		}
		if m.ActionIndex != nil && gotIdx != *m.ActionIndex {
			return false
		}
		if m.CardID != 0 {
			found := false
			for _, a := range st.ActivePrompt.Actions {
				if a.Category == gotCat && a.Index == gotIdx && a.Code == m.CardID {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true

	case PromptSelectCard:
		var chosenIdx int
		if st.CompatMode {
			if len(resp) < 2 || resp[0] == 0 {
				return false
			}
			chosenIdx = int(resp[1])
		} else {
			if len(resp) < 12 || binary.LittleEndian.Uint32(resp[4:8]) == 0 {
				return false
			}
			chosenIdx = int(binary.LittleEndian.Uint32(resp[8:12]))
		}
		if m.CardIndex != nil && chosenIdx != *m.CardIndex {
			return false
		}
		if m.CardID != 0 {
			found := false
			for _, ch := range st.ActivePrompt.Cards {
				if ch.Index == chosenIdx && ch.effectiveCode() == m.CardID {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true

	case PromptSelectChain:
		if len(resp) < 4 {
			return false
		}
		gotIdx := int(int32(binary.LittleEndian.Uint32(resp[:4])))
		if m.CardIndex != nil && gotIdx != *m.CardIndex {
			return false
		}
		if m.CardID != 0 {
			if gotIdx < 0 || gotIdx >= len(st.ActivePrompt.Cards) {
				return false
			}
			if st.ActivePrompt.Cards[gotIdx].effectiveCode() != m.CardID {
				return false
			}
		}
		return true
	}
	return false
}

func TestTacticalRegressionSuite(t *testing.T) {
	path := filepath.Join("testdata", "tactical_regression_cases.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var suite tacticalRegressionSuite
	if err := json.Unmarshal(raw, &suite); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if suite.SchemaVersion != 1 {
		t.Fatalf("unexpected schema_version=%d, want 1", suite.SchemaVersion)
	}
	if len(suite.Cases) < 12 {
		t.Fatalf("expected at least 12 tactical regression cases, got %d", len(suite.Cases))
	}

	// Suite structural hygiene: unique IDs, both failure & control roles represented, valid modes.
	seenIDs := make(map[string]bool, len(suite.Cases))
	roleCounts := map[string]int{}
	for _, tc := range suite.Cases {
		if tc.ID == "" || seenIDs[tc.ID] {
			t.Fatalf("duplicate or empty case id %q", tc.ID)
		}
		seenIDs[tc.ID] = true
		roleCounts[tc.Role]++
		if tc.Expect.Mode != "prefer" && tc.Expect.Mode != "avoid" {
			t.Fatalf("case %s: invalid expect.mode %q", tc.ID, tc.Expect.Mode)
		}
		if len(tc.Expect.Match) == 0 {
			t.Fatalf("case %s: empty expect.match", tc.ID)
		}
	}
	if roleCounts["failure"] == 0 || roleCounts["control"] == 0 {
		t.Fatalf("suite must include both failure and control cases; got %v", roleCounts)
	}

	db := buildTacticalCardDB(suite.Cards)
	for _, tc := range suite.Cases {
		tc := tc
		t.Run(tc.ID, func(t *testing.T) {
			st := buildTacticalDuelState(t, db, tc)
			resp := computeBotResponse(st, 0)
			matchedAny := false
			for _, m := range tc.Expect.Match {
				if matchesTacticalResponse(t, st, resp, m) {
					matchedAny = true
					break
				}
			}
			switch tc.Expect.Mode {
			case "prefer":
				if !matchedAny {
					t.Fatalf("[%s/%s] expected response matching %+v, got raw bytes %v (%s)",
						tc.Category, tc.Role, tc.Expect.Match, resp, tc.Note)
				}
			case "avoid":
				if matchedAny {
					t.Fatalf("[%s/%s] response %v hit forbidden match %+v (%s)",
						tc.Category, tc.Role, resp, tc.Expect.Match, tc.Note)
				}
			}
		})
	}
}
