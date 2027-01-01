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
	for _, q := range []string{"Exosister", "Blue-Eyes", "Swordsoul", "Exodia", "Azamina", "Raise Moon", "Enneacraft"} {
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

func TestComboBuildSelection(t *testing.T) {
	root := os.Getenv("EDOPROMOD_STRENGTH_ROOT")
	if root == "" {
		t.Skip("requires local database and YGOPro core")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := data.PickBanlistForMatchFormat(db, data.MatchFormatOCG)
	bl := db.FindBanlist(name)
	for _, q := range []string{
		"Exosister", "Blue-Eyes", "Swordsoul", "Exodia", "Azamina", "Labrynth", "Traptrix", "HERO",
		"White Forest + Azamina", "Enneacraft", "Raise Moon", "Blackwing", "Odd-Eyes", "Cyber Dragon", "Branded",
		"Salamangreat", "Unchained", "Purrely", "Zefra", "Dark Magician", "Swordsoul + Tenyi",
	} {
		t.Run(q, func(t *testing.T) {
			d, msg := data.AutoBuildArchetypeNativeWithOCGMeta(q, db, bl, 40, 15, false)
			if !data.ValidateDeck(d, db, bl).Legal {
				t.Fatal(msg)
			}
			before := d.Fingerprint()
			choices := data.ComboBuildChoices(d, db, bl, data.BuildPolicy{}, recordedEngines(root, db, d))
			for _, choice := range choices {
				var pieces []string
				for _, i := range choice.Slots {
					pieces = append(pieces, db.Cards[choice.Deck.Main[i]].DisplayName("en"))
				}
				if choice.Payoff != 0 {
					pieces = append(pieces, db.Cards[choice.Payoff].DisplayName("en"))
				}
				t.Log("Testing", strings.Join(pieces, " + "))
			}
			selected, report, err := selectComboBuild(t.Context(), root, db, d, choices, nil)
			t.Log(report)
			if err != nil || d.Fingerprint() != before || !data.ValidateDeck(selected, db, bl).Legal || data.CheckBuildTargets(selected, db) != nil {
				t.Fatalf("invalid selection: %v", err)
			}
		})
	}
}

// A controlled weak list isolates the package: Stella brings out Elis and
// both become Xyz materials. No single-card edit can access this Extra Deck.
func TestComboPackageWithCore(t *testing.T) {
	root := os.Getenv("EDOPROMOD_STRENGTH_ROOT")
	if root == "" {
		t.Skip("requires local database and YGOPro core")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	const stella, elis = 43863925, 16474916
	d := &data.Deck{Name: "Package control", Main: []uint32{stella}}
	for _, c := range db.Sorted {
		if c.IsMonster() && c.Type == data.TypeMonster|data.TypeNormal && c.Level() >= 7 && !c.IsRush() && d.CountCopies(db, c.ID) == 0 {
			d.Main = append(d.Main, c.ID, c.ID, c.ID)
			if len(d.Main) == 40 {
				break
			}
		}
	}
	choices := data.ComboBuildChoices(d, db, nil, data.BuildPolicy{}, nil)
	if len(choices) == 0 {
		t.Fatal("missing package")
	}
	selected, report, err := selectComboBuild(t.Context(), root, db, d, choices, nil)
	t.Log(report)
	if err != nil || selected == d || len(selected.Extra) != 1 || selected.CountCopies(db, elis) != 1 || !data.ValidateDeck(selected, db, nil).Legal {
		t.Fatalf("expected a demonstrated package, got %v: %v", selected, err)
	}
}
