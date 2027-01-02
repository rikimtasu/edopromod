package duel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// Store the exact prompt alongside its wire response. The same index can mean a
// different card after a shuffle or a script update.
type comboChoice struct {
	prompt   string
	response []byte
	idleKey  string
	step     data.ComboGuideStep
}

func comboInt(n int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(n)) }

func canonicalIdleActionKey(a ActionOption) string {
	if a.Category < 0 || a.Category > 5 {
		return ""
	}
	seq := 0
	if a.Loc == LocMZone || a.Loc == LocSZone {
		seq = a.Seq
	}
	if a.Category == 5 {
		return fmt.Sprintf("idle:5:%d:%d:%d:%d", a.Code, a.Loc, seq, a.Desc)
	}
	return fmt.Sprintf("idle:%d:%d:%d:%d:0", a.Category, a.Code, a.Loc, seq)
}

func isComboTurn1WastedHandtrap(st *DuelState, code uint32) bool {
	if code == 0 {
		return false
	}
	if isKeepInHandHandtrap(code) || isLingeringDrawHandtrapCode(code) {
		return true
	}
	isMonster := true
	if st != nil && st.DB != nil {
		if card := st.DB.Cards[code]; card != nil {
			isMonster = card.IsMonster()
		}
	}
	if st != nil {
		if ir := st.CardIR(code); ir != nil && ir.IsWastedOnField(isMonster) {
			return true
		}
	}
	return false
}

// Explore strategic choices. Use the existing local bot for placement, position,
// sort, counter and announcement prompts. The core validates every reply.
func comboChoices(st *DuelState, trap uint32, targets []uint32) []comboChoice {
	return rankedComboChoices(st, trap, targets, false)
}

// Only Solo's private planner uses the opening priorities. Hand Test still
// explores the user's requested targets, even for unusual summon orders.
func rankedComboChoices(st *DuelState, trap uint32, targets []uint32, solo bool) []comboChoice {
	p := st.ActivePrompt
	const width = 10
	var out []comboChoice
	addWithKey := func(resp []byte, idleKey, kind string, code uint32, text string) {
		if len(resp) == 0 || len(out) >= width {
			return
		}
		for _, c := range out {
			if bytes.Equal(resp, c.response) {
				return
			}
		}
		if text == "" && code != 0 {
			text = st.cardName(code)
		}
		out = append(out, comboChoice{response: resp, idleKey: idleKey, step: data.ComboGuideStep{
			Turn: st.Turn, Player: p.Player, Phase: st.PhaseLabel(), Kind: kind, CardCode: code, CardName: text,
		}})
	}
	add := func(resp []byte, kind string, code uint32, text string) {
		addWithKey(resp, "", kind, code, text)
	}
	if p.Player == 1 {
		// A single reproducible sparring policy: fire the requested hand trap
		// at its first legal window. Never activate unrelated optional cards.
		switch p.Kind {
		case PromptSelectChain:
			for _, c := range p.Cards {
				if trap != 0 && c.effectiveCode() == trap {
					add(comboInt(c.Index), "activate", trap, "")
					return out
				}
			}
			if p.Forced && len(p.Cards) > 0 {
				add(comboInt(0), "activate", p.Cards[0].effectiveCode(), "")
			} else {
				add(comboInt(-1), "", 0, "")
			}
		case PromptSelectEffectYN, PromptSelectYesNo:
			if trap != 0 && p.EffectCode == trap {
				add(comboInt(1), "activate", trap, "")
			} else {
				add(comboInt(0), "", 0, "")
			}
		default:
			resp := computeBotResponse(st, 0)
			if trap != 0 {
				resp = reviewBotInterruptTarget(st, resp)
			}
			add(resp, "", 0, "")
		}
		return out
	}
	switch p.Kind {
	case PromptNone:
		add(comboInt(0), "", 0, "")
	case PromptIdleCmd:
		actions := slices.Clone(p.Actions)
		priorities := [6]int{3, 4, 0, 1, 2, 5}
		priority := func(a ActionOption) int {
			if a.Category < 0 || a.Category >= len(priorities) {
				return -1
			}
			if solo && st.Turn == 1 && a.Con == 0 && !st.botReads.turn[1].maxxC {
				switch {
				case a.Code == ryzealDetonator && a.Category == 1 && a.Loc == LocExtra:
					return 8
				case a.Code == iceRyzeal && a.Category == 0 && a.Loc == LocHand && !st.botReads.turn[0].activated[iceRyzeal]:
					return 7
				}
			}
			isTarget := slices.Contains(targets, a.Code)
			// Apply trainmymat Turn-1 handtrap retention (retenue):
			// never Set a handtrap monster on Turn 1, never waste reactive-only handtraps
			// as proactive activations on an empty Turn-1 board, and only Normal Summon a
			// hand-only handtrap after real starters/extenders.
			if st.Turn <= 1 && !isTarget {
				switch a.Category {
				case 3: // Set Monster
					if isComboTurn1WastedHandtrap(st, a.Code) {
						return -1
					}
					if ir := st.CardIR(a.Code); ir != nil && ir.IsHandtrap {
						return -1
					}
				case 0: // Normal Summon
					if isComboTurn1WastedHandtrap(st, a.Code) {
						return 0
					}
				case 4: // Set Spell/Trap
					if st.DB != nil {
						if card := st.DB.Cards[a.Code]; card != nil && card.IsSpell() && card.Type&data.TypeQuickPlay == 0 && len(st.Hand[0]) <= 6 {
							return -1
						}
					}
				case 5: // Activate
					if isLingeringDrawHandtrapCode(a.Code) || isKeepInHandHandtrap(a.Code) || a.Code == CardNibiru ||
						(a.Code == cardCalledBy && len(st.Grave[1]) == 0) ||
						(a.Code == CardImpermanence && len(st.ChainStack) == 0) {
						return -1
					}
				}
			}
			v := priorities[a.Category]
			if isTarget {
				v += 10
			}
			return v
		}
		slices.SortStableFunc(actions, func(a, b ActionOption) int { return priority(b) - priority(a) })
		seen := map[ActionOption]bool{}
		for _, a := range actions {
			if priority(a) < 0 {
				continue
			}
			key := a
			key.Index = 0
			if a.Loc == LocHand || a.Loc == LocExtra {
				key.Seq = 0
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			kind := [...]string{"summon", "spsummon", "position", "set", "set", "activate"}[a.Category]
			text := ""
			if a.Category == 5 && a.Desc != 0 && a.Label != "" && a.Label != "Activate Effect" {
				text = st.cardName(a.Code) + " · " + a.Label
			}
			addWithKey(comboInt(a.Index<<16|a.Category), canonicalIdleActionKey(a), kind, a.Code, text)
		}
	case PromptSelectEffectYN, PromptSelectYesNo:
		text := p.Title
		if p.EffectCode != 0 {
			text = st.cardName(p.EffectCode)
		}
		add(comboInt(1), "yes", p.EffectCode, text)
		add(comboInt(0), "no", p.EffectCode, text)
	case PromptSelectOption, PromptAnnounceNumber:
		for i := 0; i < max(len(p.Options), len(p.OptionLabels)); i++ {
			text := fmt.Sprintf("#%d", i+1)
			if i < len(p.OptionLabels) && p.OptionLabels[i] != "" {
				text = p.OptionLabels[i]
			}
			add(comboInt(i), "option", 0, text)
		}
	case PromptSelectChain:
		if !p.Forced {
			kind := ""
			if len(p.Cards) > 0 {
				kind = "pass"
			}
			add(comboInt(-1), kind, 0, "")
		}
		for _, c := range p.Cards {
			if solo && !p.Forced && st.TurnPlayer == 0 && isLingeringDrawHandtrapCode(c.effectiveCode()) {
				continue
			}
			add(comboInt(c.Index), "activate", c.effectiveCode(), "")
		}
	case PromptSelectUnselect:
		if p.Finishable {
			add(comboInt(-1), "finish", 0, "")
		}
		for _, c := range p.Cards {
			if !c.Selected {
				add(encodeUnselectResponse(c.Index, false, st.CompatMode), "select", c.effectiveCode(), "")
			}
		}
	case PromptSelectCard, PromptSelectTribute, PromptSelectSum:
		// Bound combinations while constructing them, even for whole-deck prompts.
		cards := slices.Clone(p.Cards)
		minPick, maxPick := max(1, p.Min), min(p.Max, len(cards))
		if p.Kind == PromptSelectSum {
			cards = slices.DeleteFunc(cards, func(c CardChoice) bool { return c.Selected })
			minPick = 0
			if p.Max == 0 || p.SumMode == 1 {
				maxPick = len(cards)
			}
		} else if p.Kind == PromptSelectTribute {
			// A single monster can count as two tributes.
			minPick = 1
		} else if p.Min == 0 {
			minPick = 0
		}
		rank := func(c CardChoice) int {
			if solo && p.Kind == PromptSelectCard && p.Min == 1 && p.Max == 1 && p.SelectHint == 509 && c.Con == 0 && c.Loc == LocDeck && c.effectiveCode() == swordRyzeal && !st.botReads.turn[0].activated[swordRyzeal] {
				for _, link := range st.ChainStack {
					if link.Con == 0 && link.Solving && !link.Negated && link.Code == iceRyzeal {
						return 1 << 27
					}
				}
			}
			if slices.Contains(targets, c.effectiveCode()) {
				return 1 << 28
			}
			return scoreBotCardChoice(st, p, c)
		}
		slices.SortStableFunc(cards, func(a, b CardChoice) int { return rank(b) - rank(a) })
		var picks []int
		var names []string
		selected := map[int]bool{}
		nodes, release := 0, 0
		var choose func(int, int)
		choose = func(start, count int) {
			nodes++
			if count == 0 {
				if p.Kind == PromptSelectTribute && release < p.Min {
					return
				}
				if p.Kind == PromptSelectSum {
					if IsValidSumSelection(p, selected) {
						add(encodeSumResponse(p.MustCount, picks, st.CompatMode), "select", 0, strings.Join(names, " + "))
					}
					return
				}
				if len(picks) == 0 {
					add(encodeCardSelection(nil, st.CompatMode), "skip", 0, "")
					return
				}
				var code uint32
				if len(picks) == 1 {
					code = p.Cards[picks[0]].effectiveCode()
				}
				add(encodeCardSelection(picks, st.CompatMode), "select", code, strings.Join(names, " + "))
				return
			}
			seen := map[uint32]bool{}
			for i := start; i <= len(cards)-count && len(out) < width && nodes < 4096; i++ {
				c := cards[i]
				code := c.effectiveCode()
				if c.Loc == LocDeck && code != 0 {
					if seen[code] {
						continue
					}
					seen[code] = true
				}
				picks = append(picks, c.Index)
				selected[c.Index] = true
				release += max(1, int(c.Value))
				names = append(names, st.cardName(code))
				choose(i+1, count-1)
				delete(selected, c.Index)
				release -= max(1, int(c.Value))
				picks = picks[:len(picks)-1]
				names = names[:len(names)-1]
			}
		}
		for n := minPick; n <= maxPick && len(out) < width && nodes < 4096; n++ {
			choose(0, n)
		}
		if len(out) == 0 && p.Kind == PromptSelectSum {
			add(computeBotResponse(st, 0), "", 0, "")
		}
	default:
		add(computeBotResponse(st, 0), "", 0, "")
	}
	return out
}
