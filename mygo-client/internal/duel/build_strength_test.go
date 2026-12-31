package duel

import (
	"errors"
	"os"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

// Benchmark the first candidate, without repair or selection on earlier results.
func TestLiveBuildStrength(t *testing.T) {
	root := os.Getenv("EDOPROMOD_STRENGTH_ROOT")
	if root == "" {
		t.Skip("requires the local benchmark runtime")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := data.PickBanlistForMatchFormat(db, data.MatchFormatOCG)
	bl := db.FindBanlist(name)
	for _, q := range []string{"Exosister", "Blue-Eyes", "Swordsoul"} {
		t.Run(q, func(t *testing.T) {
			d, msg := data.AutoBuildArchetypeNativeWithOCGMeta(q, db, bl, 40, 15, false)
			if !data.ValidateDeck(d, db, bl).Legal {
				t.Fatalf("%s: %s", name, msg)
			}
			for _, section := range [][]uint32{d.Main, d.Extra} {
				var cards []string
				for _, id := range section {
					cards = append(cards, db.Cards[id].DisplayName("en"))
				}
				t.Log(strings.Join(cards, ", "))
			}
			summary, _, _ := strings.Cut(data.BuildReadiness(d, db), "\nExtra Deck")
			t.Log(summary)
			report, err := ValidateAutoBuild(t.Context(), root, db, bl, d, nil)
			t.Log(report)
			if err != nil && !errors.Is(err, errWinless) {
				t.Fatal(err)
			}
		})
	}
}
