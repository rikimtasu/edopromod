package main

import (
	"context"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRosterFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "deck", "rivals"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.YDK", "rivals/two deck.ydk", "rivals/info.txt"} {
		if err := os.WriteFile(filepath.Join(root, "deck", name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := rosterFiles(root, "deck")
	if err != nil || len(files) != 2 || filepath.Base(files[0]) != "one.YDK" || filepath.Base(files[1]) != "two deck.ydk" {
		t.Fatalf("found %v: %v", files, err)
	}
	if _, err := rosterFiles(root, filepath.Join(root, "deck", "rivals")); err == nil {
		t.Fatal("accepted a single-deck roster")
	}
}

func TestRosterPairUsesCandidateSeat(t *testing.T) {
	var records [2]deckRecord
	games := [2]game{{winner: 1}, {winner: 1}}
	games[0].paths[0] = []decision{{activate: true}}
	games[1].paths[1] = []decision{{}, {activate: true}}
	recordPair(records[:], match{First: 1, Second: 0}, games)
	if records[1] != (deckRecord{losses: 1, decisions: 1, activations: 1}) || records[0] != (deckRecord{wins: 1, decisions: 2, activations: 1}) {
		t.Fatalf("wrong seat: %+v", records)
	}
	games[0].winner = 2
	recordPair(records[:], match{First: 0, Second: 0}, games)
	if records[0] != (deckRecord{wins: 2, draws: 1, decisions: 5, activations: 3}) {
		t.Fatalf("wrong mirror: %+v", records[0])
	}
}

// Run the actual executable: the standard Go test binary has its own flags
// and can't serve as an arena subprocess.
func TestNativeRoster(t *testing.T) {
	root := os.Getenv("CHAINPPO_TEST_ROOT")
	if root == "" {
		t.Skip("set CHAINPPO_TEST_ROOT to an indexed EDOProMod runtime")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "chainppo.exe")
	if output, err := exec.CommandContext(ctx, "go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	// Use a tiny fixed roster even if the user has other custom decks installed.
	roster := filepath.Join(dir, "decks")
	if err := os.Mkdir(roster, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Tactical-Try Deck] Exorcist Angels Exosister.ydk", "[Tactical-Try Deck] Eldlich the Conqueror.ydk"} {
		data, err := os.ReadFile(filepath.Join(root, "deck", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(roster, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(ctx, exe, "-root", root, "-roster", roster, "-workers", "2", "-out", dir, "-rounds", "2", "-games", "4", "-eval-pairs", "4", "-expand")
	output, err := cmd.CombinedOutput()
	if err != nil || strings.Count(string(output), "games=4/4") != 2 || strings.Count(string(output), "pairs=4/4") != 2 {
		t.Fatalf("run: %v\n%s", err, output)
	}
	t.Logf("%s", output)
	trained, err := load(filepath.Join(dir, "round-0002.ckpt"))
	if err != nil {
		t.Fatal(err)
	}
	if trained.Round != 2 || trained.Model.Actor == initial(trained.Seed).Actor {
		t.Fatal("missing multi-deck policy update")
	}
	if !trained.Model.Expanded || trained.Model.Hand == initial(0).Hand || trained.Model.Rank == initial(0).Rank {
		t.Fatal("workers did not train ranking and hand prediction")
	}
}

func TestRosterSchedule(t *testing.T) {
	const decks, games, rounds = 11, 250, 400
	const seed = 27010201
	counts := [decks * decks]int{}
	seen := map[uint64]bool{}
	var historical int
	for round := uint64(0); round < rounds; round++ {
		makeRound := func() []match { return schedule(seed, round, decks, games, rand.New(rand.NewPCG(seed, round+1))) }
		batch := makeRound()
		if len(batch) != games || !slices.Equal(batch, makeRound()) {
			t.Fatalf("round %d: resume changed the schedule", round)
		}
		for _, m := range batch {
			if seen[m.Seed] {
				t.Fatalf("repeated deal seed %d", m.Seed)
			}
			seen[m.Seed] = true
			counts[m.First*decks+m.Second]++
			if m.Frozen >= 0 {
				if m.Frozen > 1 || m.Snapshot < 0 || uint64(m.Snapshot) >= min(round, 6) {
					t.Fatalf("round %d invalid historical seat: %+v", round, m)
				}
				historical++
			}
		}
	}
	lo, hi := slices.Min(counts[:]), slices.Max(counts[:])
	if hi-lo > 1 || lo == 0 || historical == 0 {
		t.Fatalf("imbalanced roster %v historical=%d", counts, historical)
	}
	t.Logf("%d deals, %d ordered matchups, %d–%d games each, %d historical opponents", len(seen), len(counts), lo, hi, historical)
}
