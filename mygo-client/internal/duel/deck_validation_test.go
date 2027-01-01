package duel

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestSummonPoolAcceptance(t *testing.T) {
	for _, scenario := range []string{"one win", "winless", "incomplete", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			games := 0
			var first SoloOptions
			_, err := playSummonPool(ctx, &summonPool[0], 1, nil, func(ctx context.Context, _ int, o SoloOptions) (int, error) {
				games++
				if games%2 == 1 {
					first = o
				} else if first.GoFirstMode != "first" || o.GoFirstMode != "second" || !slices.Equal(first.PlayerDeck.Main, o.PlayerDeck.Main) || !slices.Equal(first.BotDeck.Main, o.BotDeck.Main) {
					t.Error("expected paired seats with the same deals")
				}
				if scenario == "cancel" {
					cancel()
				}
				if scenario == "incomplete" && games == 8 {
					return -1, nil
				}
				if games == 1 && scenario != "winless" {
					return 0, nil
				}
				return 1, nil
			})
			if scenario == "cancel" {
				if games != 1 || !errors.Is(err, context.Canceled) {
					t.Fatalf("cancel: games=%d, %v", games, err)
				}
			} else if games != 8 || (err == nil) != (scenario == "one win") {
				t.Fatalf("games=%d, err=%v", games, err)
			}
		})
	}
}

func TestSummonPoolOverlap(t *testing.T) {
	// The first duel can only finish once another duel has started.
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	second := make(chan struct{})
	report, err := playSummonPool(ctx, &summonPool[0], 2, nil, func(ctx context.Context, _ int, o SoloOptions) (int, error) {
		if o.BotDeck.Name == summonPool[0].Name {
			if o.GoFirstMode == "second" {
				close(second)
				return 1, nil
			}
			select {
			case <-second:
				return 0, nil
			case <-ctx.Done():
				return -1, ctx.Err()
			}
		}
		return 2, nil
	})
	if err != nil || !strings.HasPrefix(report, "1/8 · Synchro / Swordsoul · going first: win\n2/8 · Synchro / Swordsoul · going second: loss\n") || !strings.HasSuffix(report, "1–1–6") {
		t.Fatalf("expected overlapping duels and ordered results: %v\n%s", err, report)
	}
}

func TestLiveAutoBuildPool(t *testing.T) {
	root := os.Getenv("EDOPROMOD_LIVE_BUILD_ROOT")
	if root == "" {
		t.Skip("requires local core and EDOPBot")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := data.PickBanlistForMatchFormat(db, data.MatchFormatOCG)
	bl := db.FindBanlist(name)
	for _, query := range []string{"Exosister", "Blue-Eyes"} {
		t.Run(query, func(t *testing.T) {
			checkLiveAutoBuild(t, root, db, bl, query)
		})
	}
}

func checkLiveAutoBuild(t *testing.T, root string, db *data.CardDB, bl *data.Banlist, query string) {
	d, report := data.AutoBuildArchetypeNativeWithOCGMeta(query, db, bl, 40, 15, false)
	t.Log(report)
	t.Log(data.BuildReadiness(d, db))
	before := d.Fingerprint()
	approved, result, err := ValidateAndRepair(t.Context(), root, db, bl, d, data.BuildPolicy{}, func(msg string) { t.Log(msg) })
	t.Log(result)
	if !strings.Contains(result, "Combo selection") || before != d.Fingerprint() {
		t.Fatal("missing selection report or modified preview")
	}
	// The live search is time-limited. Assert the gate against the actual
	// outcomes, independently of whether this particular deck wins a game.
	final, original, repaired := strings.Cut(result, "Original candidate:\n")
	if approved != nil && !repaired && (approved.Fingerprint() != before) != (strings.Contains(result, "Swapped one copy") || strings.Contains(result, "Selected package:")) {
		t.Fatal("approved deck does not match the reported changes")
	}
	if repaired && (strings.Count(original, ": loss\n")+strings.Count(original, ": draw\n") != 8 || strings.Contains(original, ": win\n")) {
		t.Fatal("rebuild did not follow a completed winless run")
	}
	if !strings.Contains(final, "Fixed openings:") {
		t.Fatal("missing combo execution report")
	}
	wins := strings.Count(final, ": win\n")
	completed := wins + strings.Count(final, ": loss\n") + strings.Count(final, ": draw\n")
	if completed != 8 || (err == nil) != (wins > 0) || (approved != nil) != (wins > 0) {
		t.Fatalf("completed=%d wins=%d validation error=%v", completed, wins, err)
	}
	if err != nil {
		t.Logf("Candidate rejected: %v", err)
	}
}
