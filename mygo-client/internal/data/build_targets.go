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
	main, extra := strategyFor(d.Main, db, nil), strategyFor(d.Extra, db, nil)
	for _, source := range []*buildStrategy{main, extra} {
		for slot, c := range source.main {
			if c == nil {
				continue
			}
			text := strings.TrimSpace(cardLowerText(c))
			m := requiredDeckAction.FindStringSubmatch(text)
			if m == nil || strings.HasPrefix(text, "you can ") {
				continue
			}
			tail := text[len(m[0]):]
			if strings.HasPrefix(tail, " or ") || strings.HasPrefix(tail, ", or ") {
				continue
			}
			pool, zone := main, "Main Deck"
			if m[2] == "extra " {
				pool, zone = extra, "Extra Deck"
			}
			mask := pool.matching(strings.ReplaceAll(m[1], " or 1 ", " or "))
			if pool == source {
				mask &^= 1 << slot
			}
			if mask == 0 {
				return fmt.Errorf("%s needs %s in the %s", cardDisplayName(c), m[1], zone)
			}
		}
	}
	return nil
}
