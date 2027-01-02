package duel

import (
	"context"
	"slices"

	"edopromod/mygo-client/internal/data"
)

// canRespond is a timing preference. comboChoices still requires the core to
// offer this exact card before the simulated opponent can activate it.
func (r openingReply) canRespond(st *DuelState) bool {
	p := st.ActivePrompt
	if r.card == 0 || p.Player != 1 || p.Kind != PromptSelectChain || p.Forced || p.SpeCount == 0x7f || len(st.ChainStack) == 0 {
		return false
	}
	top := st.ChainStack[len(st.ChainStack)-1]
	if top.Con != 0 || top.Negated || top.Solving || top.Solved || (r.late && st.botReads.turn[0].activations < 2) {
		return false
	}
	switch r.card {
	case CardAshBlossom:
		return true
	case CardEffectVeiler, CardImpermanence:
		return botLiveFieldSource(st, top)
	}
	return false
}

// Only consult already loaded lines. A cache miss or a concurrent background
// save must not stall an opening search on a short deadline.
func cachedOpeningRecoveries(root string, deck *data.Deck) []recoveryLine {
	sig := DeckComboSignature(deck)
	if !comboLearnerMu.TryLock() {
		return nil
	}
	defer comboLearnerMu.Unlock()
	cache := comboCachesByDir[learnedComboConfigDir(root, "")]
	if cache == nil {
		return nil
	}
	return slices.Clone(cache.Decks[sig].Recoveries)
}

type openingTrial struct {
	reply      openingReply
	recoveries []recoveryLine
	fired      bool
}

func (t *openingTrial) prior(prefix []comboChoice) []string {
	keys := ComboLine{path: prefix}.IdleActionKeys()
	for _, line := range t.recoveries {
		if len(line.Responses) == 1 && line.Responses[0] == (publicResponse{After: len(keys), Code: t.reply.card}) && slices.Equal(line.Prefix, keys) {
			return line.Actions
		}
	}
	return nil
}

// Stop replaying recorded choices once disrupted. Use a single legal
// continuation in the same isolated duel, with no additional search forks.
// Only an actual endable Main Phase board can supply a nonterminal score.
func (t *openingTrial) continueAfterReply(ctx context.Context, st *DuelState, engine DuelEngine, prefix []comboChoice) (int, bool) {
	prior := t.prior(prefix)
	var played []comboChoice
	best, scored := 0, false
	for range 48 {
		if _, ok := nextComboPrompt(ctx, st, engine); !ok || ctx.Err() != nil || st.Turn > 1 {
			return 0, false
		}
		if st.Winner >= 0 {
			if st.Winner == 0 {
				return 100000, true
			}
			if st.Winner == 1 {
				return -100000, true
			}
			return 0, true
		}
		p := st.ActivePrompt
		idle := p.Player == 0 && p.Kind == PromptIdleCmd
		if idle {
			engine.SyncFromCore(st)
			if !st.botReads.turn[1].activated[t.reply.card] {
				return 0, false
			}
			if p.CanEP {
				score := boardValue(st, 0)
				if !scored || score > best {
					best, scored = score, true
				}
			}
			if len(played) >= 4 {
				return best, scored
			}
		}
		options := rankedComboChoices(st, t.reply.card, nil, true)
		if len(options) == 0 {
			return best, scored && idle
		}
		if idle {
			preferContinuation(options, played, prior)
			played = append(played, options[0])
		}
		sendComboChoice(st, engine, options[0])
	}
	return 0, false
}
