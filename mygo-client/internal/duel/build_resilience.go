package duel

import (
	"context"
	"fmt"
)

type openingProof struct {
	snap handTestSnapshot
	line ComboLine
}

type replayProof func(openingProof, uint32) (*ComboResult, error)

// Replay the original prefix until the opponent can actually activate the
// chosen trap. A line that never gives the opponent a window stays useful,
// but it isn't a recovery. Compare only pairs with two conclusive results.
func checkResilience(ctx context.Context, proofs [][2]openingProof, replay replayProof, progress func(string)) (bool, string, error) {
	if replay == nil {
		return true, "", nil
	}
	var useful [2]int
	paired, fired, recovered := 0, 0, 0
	for i, pair := range proofs {
		if progress != nil {
			progress(fmt.Sprintf("Replaying interruptions · hand %d/%d", i+1, len(proofs)))
		}
	traps:
		for _, trap := range validationTraps {
			var held, triggered [2]bool
			for side, proof := range pair {
				if err := ctx.Err(); err != nil {
					return false, "", err
				}
				if !usefulBoard(proof.line) {
					continue
				}
				r, err := replay(proof, trap)
				if err != nil {
					return false, "", err
				}
				if r.replayMismatch || r.Rejected == r.Runs || !r.trapPlayed && r.Limited {
					continue traps
				}
				triggered[side] = r.trapPlayed
				held[side] = !r.trapPlayed || len(r.Lines) > 0 && r.Lines[0].Interrupted && usefulBoard(r.Lines[0])
			}
			paired++
			for side, ok := range held {
				if ok {
					useful[side]++
				}
			}
			if triggered[1] {
				fired++
				if held[1] {
					recovered++
				}
			}
		}
	}
	pass := paired >= len(validationTraps) && useful[1] >= useful[0] && (fired == 0 || recovered > 0)
	note := fmt.Sprintf("\nHand traps · %d complete pairs · interaction or win: %d → %d. Recovery after activation: %d/%d.", paired, useful[0], useful[1], recovered, fired)
	if !pass {
		note += " Change rejected: weaker or inconclusive recovery."
	}
	return pass, note, nil
}
