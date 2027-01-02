package main

import (
	"fmt"

	"edopbot/chainppo/policy"
)

type diagnostics struct {
	chains, targets, combos, changed, labels int
	valueError, handError                    float64
	positives                                [policy.Threats]int
}

func (q *diagnostics) record(d *decision, score float64) {
	switch d.choice.Kind {
	case "target":
		q.targets++
	case "combo":
		q.combos++
	default:
		q.chains++
	}
	if d.choice.Picked != 0 {
		q.changed++
	}
	q.valueError += (d.value - score) * (d.value - score)
	if d.choice.Labelled {
		q.labels++
		for j, y := range d.choice.Labels {
			err := float64(d.choice.Forecast[j] - y)
			q.handError += err * err
			q.positives[j] += int(y)
		}
	}
}

func (q diagnostics) summary() string {
	return fmt.Sprintf("chain=%d target=%d combo=%d changed=%d value_error=%.5f labels=%d hand_brier=%.5f positives=%v", q.chains, q.targets, q.combos, q.changed, q.valueError/float64(max(1, q.chains+q.targets+q.combos)), q.labels, q.handError/float64(max(1, q.labels*policy.Threats)), q.positives)
}
