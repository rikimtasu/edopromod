package duel

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
)

const (
	comboSlotHands  = 8
	comboSlotBudget = 12 * time.Second
)

// Use only cards actually summoned or activated in a recorded line. The
// active book includes learned lines; a clean install only has the base book.
func recordedEngines(root string, db *data.CardDB, d *data.Deck) [][]uint32 {
	var lines [][]uint32
	for _, file := range []string{"active_combo_book.json", "combo_book.json"} {
		book, err := LoadEdopbotComboBook(filepath.Join(root, "config", file))
		if err != nil || len(book.Lines) == 0 {
			continue
		}
		for _, line := range book.Lines {
			var ids []uint32
			var payoff uint32
			for _, action := range line.Actions {
				parts := strings.Split(action, ":")
				if len(parts) != 6 || parts[0] != "idle" || (parts[1] != "0" && parts[1] != "1" && parts[1] != "5") {
					continue
				}
				code, err := strconv.ParseUint(parts[2], 10, 32)
				c := db.Cards[uint32(code)]
				if err != nil || c == nil {
					continue
				}
				if c.IsExtra() {
					if parts[1] == "1" && d.CountCopies(db, c.ID) == 0 {
						payoff = c.ID
					}
				} else if !slices.Contains(ids, c.ID) {
					ids = append(ids, c.ID)
				}
			}
			if payoff != 0 {
				ids = append(ids, payoff)
			}
			if len(ids) >= 2 && len(ids) <= 4 {
				lines = append(lines, ids)
			}
		}
		break
	}
	return lines
}

type slotResult struct {
	boards, multiple, wins int
	better, worse          int
	example                string
	proofs                 [][2]openingProof
}

// A set trap may look interactive even if its activation condition is unmet.
// Require a legal activation or summon of the replacement in the better line.
func playedInCombo(line ComboLine, id uint32) bool {
	if slices.Contains(line.summoned, id) {
		return true
	}
	for _, step := range line.Guide.Steps {
		if step.Player == 0 && step.CardCode == id && (step.Kind == "activate" || step.Kind == "summon" || step.Kind == "spsummon") {
			return true
		}
	}
	return false
}

// Cap the value of a big board. A single spectacular opening must not
// outweigh several hands that lost their only interaction.
func (r *slotResult) record(line ComboLine) int {
	if !usefulBoard(line) {
		return 0
	}
	r.boards++
	if line.Won || line.Interactions >= 2 {
		r.multiple++
		if line.Won {
			r.wins++
			return 3
		}
		return 2
	}
	return 1
}

func (r slotResult) beats(base, best slotResult) bool {
	if r.better-r.worse < 2 || r.boards < base.boards || r.wins < base.wins {
		return false
	}
	if r.wins != best.wins {
		return r.wins > best.wins
	}
	if r.boards != best.boards {
		return r.boards > best.boards
	}
	return r.multiple > best.multiple
}

// Move physical slots (not card IDs) to the front, then shuffle the remaining
// positions identically. A nil list gives an unforced whole-deck comparison.
func slotDeal(d *data.Deck, slots []int, seed uint64) *data.Deck {
	deal := d.Clone()
	slots = slices.Clone(slots)
	for i, slot := range slots {
		deal.Main[i], deal.Main[slot] = deal.Main[slot], deal.Main[i]
		if j := slices.Index(slots[i+1:], i); j >= 0 {
			slots[i+1+j] = slot
		}
	}
	tail := deal.Main[len(slots):]
	rand.New(rand.NewPCG(seed, 0)).Shuffle(len(tail), func(i, j int) { tail[i], tail[j] = tail[j], tail[i] })
	return deal
}

func selectComboBuild(ctx context.Context, root string, db *data.CardDB, d *data.Deck, choices []data.ComboBuild, progress func(string)) (*data.Deck, string, error) {
	if len(choices) == 0 {
		return d, "Combo selection: no eligible duplicate slot or replacement.", nil
	}
	work, cancel := context.WithTimeout(ctx, comboSlotBudget)
	defer cancel()
	replay := func(p openingProof, trap uint32) (*ComboResult, error) {
		return searchContinuation(work, root, p.snap, ComboOptions{Goal: ComboInteractions, HandTrap: trap}, 4, time.Second, p.line.path)
	}
	selected, report, err := compareComboBuilds(work, db, d, choices, progress, replay, func(snap handTestSnapshot) (*ComboResult, error) {
		return searchOpening(work, root, snap, ComboOptions{Goal: ComboInteractions}, 6, comboSlotBudget)
	})
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if work.Err() == context.DeadlineExceeded {
		return d, "Combo selection: time limit reached; kept the original deck.", nil
	}
	return selected, report, err
}

type comboComparison struct {
	db       *data.CardDB
	progress func(string)
	search   func(handTestSnapshot) (*ComboResult, error)
}

func playedPackage(line ComboLine, choice data.ComboBuild) bool {
	for _, slot := range choice.Slots {
		if !playedInCombo(line, choice.Deck.Main[slot]) {
			return false
		}
	}
	return choice.Payoff == 0 || playedInCombo(line, choice.Payoff)
}

func (c comboComparison) run(ctx context.Context, label string, builds []data.ComboBuild, slots []int, firstSeed, hands int) ([]slotResult, int, error) {
	scores := make([]slotResult, len(builds))
	paired := 0
deals:
	for i := range hands {
		if c.progress != nil {
			c.progress(fmt.Sprintf("%s · hand %d/%d", label, i+1, hands))
		}
		seed := uint64(firstSeed + i)
		snap := handTestSnapshot{coreKind: CoreYGOPro, db: c.db, startLP: 8000, startHand: 5, playerName: "Candidate", deckName: builds[0].Deck.Name,
			flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, deal1: benchDeal(&summonPool[i%len(summonPool)], seed, 1)}
		// Hold the same traps even for the pass-only control. Adding a trap
		// after solving could change the prompts in the replayed prefix.
		snap.deal1 = PrepareDeckWithStartingHandForce(snap.deal1, validationTraps, false, true)
		binary.LittleEndian.PutUint64(snap.seed[:], seed)
		lines := make([]ComboLine, len(builds))
		dealsByBuild := make([]handTestSnapshot, len(builds))
		for j, build := range builds {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			snap.deal0 = slotDeal(build.Deck, slots, seed)
			dealsByBuild[j] = snap
			result, err := c.search(snap)
			if err != nil {
				return nil, 0, err
			}
			if result.Rejected == result.Runs {
				continue deals // never score a replay failure as a weak opening
			}
			if len(result.Lines) > 0 {
				lines[j] = result.Lines[0]
			}
		}
		paired++
		base := scores[0].record(lines[0])
		for j := 1; j < len(builds); j++ {
			score := scores[j].record(lines[j])
			if score > base && playedPackage(lines[j], builds[j]) {
				scores[j].better++
				if len(scores[j].proofs) < 2 {
					scores[j].proofs = append(scores[j].proofs, [2]openingProof{{dealsByBuild[0], lines[0]}, {dealsByBuild[j], lines[j]}})
				}
				if scores[j].example == "" {
					scores[j].example = lineNames(lines[j], false)
				}
			} else if score < base {
				scores[j].worse++
			}
		}
	}
	return scores, paired, nil
}

func compareComboBuilds(ctx context.Context, db *data.CardDB, d *data.Deck, choices []data.ComboBuild, progress func(string), replay replayProof, search func(handTestSnapshot) (*ComboResult, error)) (*data.Deck, string, error) {
	c := comboComparison{db, progress, search}
	builds := append([]data.ComboBuild{{Deck: d}}, choices...)
	slot := choices[0].Slots[0]
	scores, paired, err := c.run(ctx, "Combo selection", builds, []int{slot}, 1001, comboSlotHands)
	if err != nil {
		return nil, "", err
	}
	if paired < 6 {
		return d, fmt.Sprintf("Combo selection: only %d complete comparisons; kept the original deck.", paired), nil
	}
	best := 0
	var packages []int
	for i := 1; i < len(builds); i++ {
		choice := builds[i]
		if len(choice.Slots) > 1 || choice.Payoff != 0 {
			packages = append(packages, i)
		} else if scores[i].beats(scores[0], scores[best]) {
			best = i
		}
	}
	summary := fmt.Sprintf("Combo selection · %d paired hands · %s or its replacement drawn", paired, db.Cards[d.Main[slot]].DisplayName("en"))
	var stats strings.Builder
	stats.WriteString("\nHands reaching interaction or a win:")
	for i, build := range builds {
		label := "Original"
		if i != 0 {
			var names []string
			for _, pos := range build.Slots {
				names = append(names, db.Cards[build.Deck.Main[pos]].DisplayName("en"))
			}
			if build.Payoff != 0 {
				names = append(names, db.Cards[build.Payoff].DisplayName("en"))
			}
			label = strings.Join(names, " + ")
			if j := slices.Index(packages, i); j >= 0 {
				label = fmt.Sprintf("Package %d: %s", j+1, label)
			}
		}
		fmt.Fprintf(&stats, "\n%d/%d · %s", scores[i].boards, paired, label)
	}
	if best != 0 {
		pass, note, err := checkResilience(ctx, scores[best].proofs, replay, progress)
		if err != nil {
			return nil, "", err
		}
		stats.WriteString(note)
		if !pass {
			best = 0
		}
	}
	// A bundle must justify its extra slots against the best simpler list.
	// Require co-play in improving lines, then check independent unforced deals.
	for index, i := range packages {
		label := fmt.Sprintf("Package %d", index+1)
		if scores[i].boards < scores[best].boards || scores[i].wins < scores[best].wins {
			fmt.Fprintf(&stats, "\n%s: fewer successful openings or wins.", label)
			continue
		}
		pair := []data.ComboBuild{builds[best], builds[i]}
		together, n, err := c.run(ctx, label, pair, builds[i].Slots, 2001, 4)
		if err != nil {
			return nil, "", err
		}
		if n < 3 || !together[1].beats(together[0], together[0]) {
			fmt.Fprintf(&stats, "\n%s: %d complete pairs, %d stronger lines using all pieces, %d weaker lines.", label, n, together[1].better, together[1].worse)
			continue
		}
		open, m, err := c.run(ctx, "Checking full engine", pair, nil, 3001, 6)
		if err != nil {
			return nil, "", err
		}
		if m < 5 || open[1].boards < open[0].boards || open[1].wins < open[0].wins || open[1].multiple < open[0].multiple {
			fmt.Fprintf(&stats, "\n%s: unforced openings were weaker or inconclusive (%d/6 pairs completed).", label, m)
			continue
		}
		pass, note, err := checkResilience(ctx, together[1].proofs, replay, progress)
		if err != nil {
			return nil, "", err
		}
		stats.WriteString(note)
		if !pass {
			continue
		}
		return sortedBuild(builds[i], db), summary + "\n" + packageReport(db, d, builds[i], together, open, n, m) + stats.String(), nil
	}
	if best == 0 {
		return d, summary + "\nNo clear improvement; kept the original deck." + stats.String(), nil
	}
	out := sortedBuild(builds[best], db)
	summary += fmt.Sprintf("\nSwapped one copy for %s. Interaction or win: %d → %d; 2+ interactions or win: %d → %d.\nExample: %s",
		db.Cards[builds[best].Deck.Main[slot]].DisplayName("en"), scores[0].boards, scores[best].boards, scores[0].multiple, scores[best].multiple, scores[best].example)
	return out, summary + stats.String(), nil
}

func sortedBuild(choice data.ComboBuild, db *data.CardDB) *data.Deck {
	out := choice.Deck.Clone()
	out.SortDeck(db)
	return out
}

func packageReport(db *data.CardDB, d *data.Deck, choice data.ComboBuild, together, open []slotResult, n, m int) string {
	name := func(id uint32) string { return db.Cards[id].DisplayName("en") }
	var edits []string
	for _, slot := range choice.Slots {
		edits = append(edits, name(d.Main[slot])+" → "+name(choice.Deck.Main[slot]))
	}
	if choice.Payoff != 0 {
		change := "+ " + name(choice.Payoff)
		for i, id := range d.Extra {
			if choice.Deck.Extra[i] != id {
				change = name(id) + " → " + name(choice.Payoff)
			}
		}
		edits = append(edits, "Extra: "+change)
	}
	return fmt.Sprintf("Selected package: %s\nChance of drawing all Main pieces in five cards: %.2f%% → %.2f%%.\nPlayed together and improved %d/%d paired hands. Unforced interaction or win (%d hands): %d → %d.\nExample: %s",
		strings.Join(edits, "; "), 100*choice.JointDraw(d, db), 100*choice.JointDraw(choice.Deck, db),
		together[1].better, n, m, open[0].boards, open[1].boards, together[1].example)
}
