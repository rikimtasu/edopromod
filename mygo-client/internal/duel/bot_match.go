package duel

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"edopromod/mygo-client/internal/data"
)

// SoloResponses follows the two players through a best-of-three, even if
// turn order changes. It is a value snapshot, never saved to the deck cache.
type SoloResponses struct {
	last [2]openingReply
}

type openingReply struct {
	card uint32
	late bool // played after the turn player's second or later activation
}

// Keep only direct, public responses. A passed window tells us nothing about
// whether the opponent chose to hold a particular card or even had a copy.
func (s *DuelState) observeOpeningReply(link ChainLink) {
	if s.IsOnline || s.Turn < 1 || s.Turn > 2 || s.Phase != PhaseMain1 || s.TurnPlayer < 0 || s.TurnPlayer > 1 || link.Con != 1-s.TurnPlayer || len(s.ChainStack) == 0 {
		return
	}
	previous := s.ChainStack[len(s.ChainStack)-1]
	if previous.Con != s.TurnPlayer || previous.Solving || previous.Solved || previous.Negated {
		return
	}
	code := botPrint(s, link.Code)
	switch code {
	case CardAshBlossom, CardImpermanence, CardEffectVeiler:
		s.botReads.responses.last[link.Con] = openingReply{card: code, late: s.botReads.turn[s.TurnPlayer].activations >= 2}
	}
}

// SoloResponseHistory is copied only by the Next game action.
func (s *DuelState) SoloResponseHistory() SoloResponses { return s.botReads.responses }

// Observations survive a turn boundary but never include a hand, deck list,
// unrevealed set card, or player name. Each seat gets its own opening.
type botGamePlan struct {
	opening                                      [8]uint32
	steps, searches, grave, backrow, peakSummons int
}

func (s *DuelState) observeBotResolution(link ChainLink) {
	plan := &s.botReads.game[link.Con]
	if link.Loc == LocGrave {
		plan.grave++
	}
	if link.Loc == LocSZone && link.FromSet {
		plan.backrow++
	}
	if s.botReads.resolving&addFromDeck != 0 {
		plan.searches++
	}
	if s.Turn > 2 || s.TurnPlayer != link.Con || s.Phase != PhaseMain1 || plan.steps == len(plan.opening) {
		return
	}
	if link.Loc != LocMZone && link.Loc != LocSZone && link.Loc != LocHand {
		return
	}
	if s.botReads.resolving&(addFromDeck|anySpecialSummon) == 0 {
		return
	}
	code := botPrint(s, link.Code)
	if code != 0 && !slices.Contains(plan.opening[:plan.steps], code) {
		plan.opening[plan.steps] = code
		plan.steps++
	}
}

func (s *DuelState) winningOpening() []uint32 {
	if s == nil || s.Winner < 0 || s.Winner > 1 {
		return nil
	}
	p := s.botReads.game[s.Winner]
	if p.steps < 2 {
		return nil
	}
	return p.opening[:p.steps]
}

func (s *DuelState) CanLearnOpening() bool { return len(s.winningOpening()) > 0 }

func readBotOpenings(root string) ([][]uint32, error) {
	b, err := os.ReadFile(filepath.Join(root, "config", "cpu_openings.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lines [][]uint32
	if err := json.Unmarshal(b, &lines); err != nil {
		return nil, err
	}
	return lines, nil
}

// LearnOpening is explicitly requested at the end of a replay or Solo game.
// Keep only the last 128 distinct successful sequences, most recent first.
func (s *DuelState) LearnOpening(root string) (int, error) {
	line := s.winningOpening()
	if len(line) < 2 {
		return 0, errors.New("no resolved opening to learn")
	}
	lines, err := readBotOpenings(root)
	if err != nil {
		return 0, err
	}
	lines = slices.DeleteFunc(lines, func(old []uint32) bool { return slices.Equal(line, old) })
	lines = append([][]uint32{line}, lines[:min(127, len(lines))]...)
	return len(line), writeJSONAtomic(filepath.Join(root, "config", "cpu_openings.json"), lines)
}

// Never replay saved command bytes or target indices. After a matching public
// prefix, only resume a currently offered, unspent starter on a premature pass.
func (t *botTactics) learnedContinuation(st *DuelState, me int) (ActionOption, bool) {
	p := st.botReads.game[me]
	if p.steps == 0 || st.Turn > 2 || st.Phase != PhaseMain1 {
		return ActionOption{}, false
	}
	for _, line := range t.openings {
		if len(line) <= p.steps || !slices.Equal(line[:p.steps], p.opening[:p.steps]) {
			continue
		}
		for _, a := range st.ActivePrompt.Actions {
			if botPrint(st, a.Code) == line[p.steps] && !st.botReads.turn[me].redirected[a.redirectKey()] && t.starter(st, me, a) {
				return a, true
			}
		}
	}
	return ActionOption{}, false
}

// Rank only recognized tech. Unknown cards, engine pieces and Extra Deck
// monsters stay in place; moving a card never changes the combined ratios.
func (p botGamePlan) sideValue(code uint32, first bool) (int, bool) {
	switch code {
	case CardNibiru:
		if p.peakSummons >= 5 {
			return 5, true
		}
	case CardDrollLockBird:
		if p.searches >= 2 {
			return 5, true
		}
	case cardDDCrow, 73642296:
		if p.grave >= 2 {
			return 5, true
		}
	case 18144506, 8267140, 5318639:
		if p.backrow >= 2 {
			return 5, true
		}
	case 12580477, 54693926, cardEvenlyMatched, 14532163:
		if !first {
			return 3, true
		}
	default:
		return 0, false
	}
	return 1, true
}

// SideForNextGame works on a copy of the CPU's own list, using only the
// other seat's public plays. It never edits a saved deck or the retry deal.
func (s *DuelState) SideForNextGame(deck *data.Deck, seat int, first bool) (*data.Deck, int) {
	d := deck.Clone()
	if s == nil || d == nil || seat < 0 || seat > 1 {
		return d, 0
	}
	plan := s.botReads.game[1-seat]
	swaps := 0
	for swaps < 3 {
		in, out, high, low := -1, -1, 1, 6
		for i, id := range d.Side {
			if v, ok := plan.sideValue(botPrint(s, id), first); ok && v > high {
				in, high = i, v
			}
		}
		for i, id := range d.Main {
			if v, ok := plan.sideValue(botPrint(s, id), first); ok && v < low {
				out, low = i, v
			}
		}
		if in < 0 || out < 0 || high <= low {
			break
		}
		d.Main[out], d.Side[in] = d.Side[in], d.Main[out]
		swaps++
	}
	return d, swaps
}
