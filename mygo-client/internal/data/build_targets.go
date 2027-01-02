package data

import (
	"fmt"
	"regexp"
	"strings"
)

// Restrict hard failures to an obligatory Deck operation at the start of
// an effect or after its cost. Conditional follow-ups stay advisory.
var requiredDeckAction = regexp.MustCompile(`^(?:[^.;:\n]+;\s*)?(?:add|send|banish|special summon|set|place|reveal) (?:1 |a |an )?("[^"\n]+"(?: or (?:1 )?"[^"\n]+")*(?: (?:monster|card|spell/trap|spell|trap))?|level \d+(?: or (?:lower|higher))? (?:[a-z-]+ ){0,2}monster|(?:fusion|xyz|synchro|link) monster)(?: directly)? from your (main |extra |hand or )?deck\b`)

// CheckBuildTargets is for generated lists only. A missing engine piece
// does not make a manually constructed deck illegal under the game rules.
func CheckBuildTargets(d *Deck, db *CardDB) error {
	if d == nil || db == nil || len(d.Main) > 60 || len(d.Extra) > 15 {
		return nil
	}
	main := strategyFor(d.Main, db, nil)
	main.extra = main.analysis.strategyFor(d.Extra, db, nil)
	if missing := main.missingTargets(); len(missing) > 0 {
		m := missing[0]
		zone := "Main Deck"
		if m.extra {
			zone = "Extra Deck"
		}
		return fmt.Errorf("%s needs %s in the %s", cardDisplayName(m.source), m.spec, zone)
	}
	return nil
}

type buildTarget struct {
	source *Card
	spec   string
	extra  bool
}

func (a *buildAnalysis) requiredTarget(c *Card) buildTarget {
	if target, ok := a.required[c]; ok {
		return target
	}
	if a.required == nil {
		a.required = make(map[*Card]buildTarget)
	}
	var target buildTarget
	text := strings.TrimSpace(a.text(c))
	if m := requiredDeckAction.FindStringSubmatch(text); m != nil && !strings.HasPrefix(text, "you can ") {
		tail := text[len(m[0]):]
		if !strings.HasPrefix(tail, " or ") && !strings.HasPrefix(tail, ", or ") {
			target = buildTarget{source: c, spec: m[1], extra: m[2] == "extra "}
		}
	}
	a.required[c] = target
	return target
}

// The native builder selects its Extra Deck after tuning the Main Deck.
// A nil extra means it has not been chosen yet; an empty one is final.
func (s *buildStrategy) missingTargets() []buildTarget {
	var missing []buildTarget
	for _, source := range []*buildStrategy{s, s.extra} {
		if source == nil {
			continue
		}
		for slot, c := range source.main {
			if c == nil {
				continue
			}
			target := s.analysis.requiredTarget(c)
			if target.source == nil || target.extra && s.extra == nil {
				continue
			}
			pool := s
			if target.extra {
				pool = s.extra
			}
			mask := pool.matching(strings.ReplaceAll(target.spec, " or 1 ", " or "))
			if pool == source {
				mask &^= 1 << slot
			}
			if mask == 0 {
				missing = append(missing, target)
			}
		}
	}
	return missing
}
