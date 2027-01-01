package duel

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
)

var validationTraps = []uint32{CardAshBlossom, CardImpermanence, CardDrollLockBird, CardNibiru}

type openingAudit struct {
	boards, fired, recovered int
	weakHands                [][]uint32
	blockedBy                []uint32
	details                  []string
}

func (a openingAudit) summary() string {
	return fmt.Sprintf("Fixed openings: %d/%d reached interaction or a win. Recovery after activation: %d/%d.\n%s",
		a.boards, len(summonPool), a.recovered, a.fired, strings.Join(a.details, "\n"))
}

func usefulBoard(line ComboLine) bool { return line.Won || line.Interactions > 0 }

func lineNames(line ComboLine, afterTrap bool) string {
	var actions []string
	for _, step := range line.Guide.Steps {
		if step.Player == 1 {
			afterTrap = false
			continue
		}
		if afterTrap || step.CardCode == 0 {
			continue
		}
		actions = append(actions, step.Kind+" "+step.CardName)
		if len(actions) == 3 {
			break
		}
	}
	if len(actions) == 0 {
		return "board retained"
	}
	return strings.Join(actions, " → ")
}

// Use the same four ordered candidate deals as the live pool. The sparring
// opponent holds all four traps in every arm, including the pass-only control.
func auditOpenings(ctx context.Context, root string, db *data.CardDB, d *data.Deck, progress func(string)) (openingAudit, error) {
	var audit openingAudit
	for _, id := range validationTraps {
		if db.Cards[id] == nil {
			return audit, fmt.Errorf("missing sparring card #%d", id)
		}
	}
	for i := range summonPool {
		if err := ctx.Err(); err != nil {
			return audit, err
		}
		if progress != nil {
			progress(fmt.Sprintf("Opening %d/%d · checking combos and recovery", i+1, len(summonPool)))
		}
		seed := uint64(i + 1)
		snap := handTestSnapshot{coreKind: CoreYGOPro, db: db, startLP: 8000, startHand: 5, playerName: "Candidate", deckName: d.Name,
			flags: DUEL_MODE_MR5 | DUEL_PSEUDO_SHUFFLE, deal0: benchDeal(d, seed, 0),
			deal1: PrepareDeckWithStartingHandForce(&summonPool[i], validationTraps, false, true)}
		binary.LittleEndian.PutUint64(snap.seed[:], seed)
		opts := ComboOptions{Goal: ComboInteractions}
		plain, err := searchOpening(ctx, root, snap, opts, 12, 1500*time.Millisecond)
		if err != nil {
			return audit, err
		}
		label := fmt.Sprintf("Hand %d", i+1)
		if len(plain.Lines) == 0 || !usefulBoard(plain.Lines[0]) {
			why := "board without interaction"
			if len(plain.Lines) == 0 {
				why = "no improving sequence found"
				if plain.Rejected == plain.Runs {
					why = "inconclusive core replay"
				} else if data.ComputeDeckRoleSummary(&data.Deck{Main: plain.Opening}, db, nil).Starters == 0 {
					why = "no starter or improving sequence found"
				}
			}
			if plain.Rejected != plain.Runs {
				audit.weakHands = append(audit.weakHands, plain.Opening)
			}
			audit.details = append(audit.details, label+": "+why)
			continue
		}
		best := plain.Lines[0]
		audit.boards++
		audit.details = append(audit.details, fmt.Sprintf("%s: %s (%d interactions)", label, lineNames(best, false), best.Interactions))
		for _, trap := range validationTraps {
			opts.HandTrap = trap
			r, err := searchContinuation(ctx, root, snap, opts, 8, time.Second, best.path)
			if err != nil {
				return audit, err
			}
			name := db.Cards[trap].DisplayName("en")
			if r.replayMismatch || r.Rejected == r.Runs || (!r.trapPlayed && r.Limited) {
				audit.details = append(audit.details, "  "+name+": inconclusive replay")
				continue
			}
			if !r.trapPlayed {
				continue
			}
			audit.fired++
			if len(r.Lines) > 0 && r.Lines[0].Interrupted && usefulBoard(r.Lines[0]) {
				audit.recovered++
				audit.details = append(audit.details, "  "+name+": "+lineNames(r.Lines[0], true))
				continue
			}
			audit.blockedBy = append(audit.blockedBy, trap)
			// Try a new starter order separately. Dodging the disruption is
			// useful advice, but is not a recovery of the failed sequence.
			alt, err := searchOpening(ctx, root, snap, opts, 8, time.Second)
			if err != nil {
				return audit, err
			}
			note := "no recovery found"
			if len(alt.Lines) > 0 && usefulBoard(alt.Lines[0]) && !slices.Equal(best.IdleActionKeys(), alt.Lines[0].IdleActionKeys()) {
				note += "; alternate sequence: " + lineNames(alt.Lines[0], false)
			}
			audit.details = append(audit.details, "  "+name+": "+note)
		}
	}
	return audit, nil
}

// Classify observed first-turn outcomes, without inferring hidden cards or
// claiming that any one opposing activation caused the eventual loss.
func classifyBuildLoss(db *data.CardDB, packets []RawPacket, local int, compat bool) string {
	st := NewDuelState(db, "Validation", "Candidate", "Opponent", 8000)
	st.SetScriptRoot(db.Root)
	st.LocalPlayer, st.CompatMode = local, compat
	started, responded := false, false
	for _, p := range packets {
		if started && p.Type == MsgNewTurn {
			break
		}
		st.ApplyMessage(p.Type, p.Data, compat)
		if p.Type == MsgNewTurn && st.TurnPlayer == 0 {
			started = true
		}
		if started && p.Type == MsgChaining && len(st.ChainStack) > 0 && st.ChainStack[len(st.ChainStack)-1].Con == 1 {
			responded = true
		}
	}
	if !started {
		return "lost before first turn"
	}
	board := comboValue(st, ComboOptions{})
	switch {
	case board.Interactions > 0:
		return "established interaction; lost later"
	case responded:
		return "opponent responded; no interaction established"
	case len(board.Guide.Endboard) == 0:
		return "empty first board"
	default:
		return "first board without interaction"
	}
}
