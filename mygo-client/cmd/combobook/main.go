package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/duel"
)

func resolveCoreRoot(explicit string, core duel.CoreKind) string {
	if s := strings.TrimSpace(explicit); s != "" {
		if abs, err := filepath.Abs(s); err == nil {
			return abs
		}
		return s
	}
	for _, cand := range []string{
		filepath.Join("..", "build", "gframe"),
		"build/gframe",
		filepath.Join("..", "runtime"),
		"runtime",
		data.ResolveRuntimeRoot(),
	} {
		if cand == "" {
			continue
		}
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		if core == duel.CoreYGOPro && duel.HasYGOProCore(abs) {
			return abs
		}
		if _, err := os.Stat(filepath.Join(abs, "ocgcore64.dll")); err == nil {
			return abs
		}
	}
	return data.ResolveRuntimeRoot()
}

func main() {
	var (
		rootFlag    = flag.String("root", "", "Path to EDOProMod runtime/gframe root (auto-detected if empty)")
		coreFlag    = flag.String("core", "ygopro", "Simulation core: ygopro or edopro")
		archesFlag  = flag.String("archetypes", "Blue-Eyes,Sky Striker,Maliss,Labrynth,Ryzeal,Branded", "Comma-separated meta archetypes to auto-build and compile")
		decksFlag   = flag.String("decks", "", "Optional comma-separated .ydk paths or glob directory")
		handsFlag   = flag.Int("hands", 16, "Sampled opening hands per deck")
		runsFlag    = flag.Int("max-runs", 48, "Max state-merged search branches per hand")
		timeoutFlag = flag.Duration("hand-timeout", 1800*time.Millisecond, "Per-hand search timeout")
		riposteFlag = flag.Float64("riposte", 0.35, "Hand-trap confirmation weight in [0, 1] (0 disables)")
		maxLines    = flag.Int("max-lines", 600, "Max total lines retained in output combo_book.json")
		seedFlag    = flag.Int64("seed", 20261230, "Deterministic RNG seed")
		mergeFlag   = flag.String("merge", "", "Existing combo_book.json to upgrade to dual-dialect and merge with")
		outFlag     = flag.String("out", "", "Output combo_book.json path")
	)
	flag.Parse()

	core := duel.NormalizeCoreKind(duel.CoreKind(*coreFlag))
	root := resolveCoreRoot(*rootFlag, core)
	if *outFlag == "" {
		fmt.Fprintln(os.Stderr, "error: -out <path/to/combo_book.json> is required")
		os.Exit(2)
	}

	db, err := data.LoadCardDBWithProfile(root, "en", core.DBProfile())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading card DB from %s: %v\n", root, err)
		os.Exit(1)
	}

	var book *duel.EdopbotComboBook
	if mp := strings.TrimSpace(*mergeFlag); mp != "" {
		existing, err := duel.LoadEdopbotComboBook(mp)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not read -merge %s: %v\n", mp, err)
		} else {
			before := len(existing.Lines)
			book = duel.MergeEdopbotComboBooks(existing, nil, 0)
			fmt.Printf("Loaded %s: %d lines -> %d dual-dialect lines\n", mp, before, len(book.Lines))
		}
	}

	type targetDeck struct {
		name string
		deck *data.Deck
	}
	var targets []targetDeck

	for _, rawPath := range strings.Split(*decksFlag, ",") {
		p := strings.TrimSpace(rawPath)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping missing deck path %s\n", p)
			continue
		}
		if info.IsDir() {
			ents, _ := os.ReadDir(p)
			for _, ent := range ents {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".ydk") {
					full := filepath.Join(p, ent.Name())
					if d, lErr := data.LoadDeck(full); lErr == nil && d != nil && len(d.Main) >= 40 {
						targets = append(targets, targetDeck{name: strings.TrimSuffix(ent.Name(), filepath.Ext(ent.Name())), deck: d})
					}
				}
			}
		} else if d, lErr := data.LoadDeck(p); lErr == nil && d != nil && len(d.Main) >= 40 {
			targets = append(targets, targetDeck{name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), deck: d})
		}
	}

	runner := deckopt.NewRunner(root)
	if runner == nil || !runner.Available() {
		if repoRoot, err := filepath.Abs(".."); err == nil {
			if r2 := deckopt.NewRunner(repoRoot); r2 != nil && r2.Available() {
				runner = r2
			}
		}
	}
	for _, part := range strings.Split(*archesFlag, ",") {
		arch := strings.TrimSpace(part)
		if arch == "" {
			continue
		}
		if runner == nil || !runner.Available() {
			fmt.Fprintf(os.Stderr, "warning: deckopt unavailable; cannot auto-build %s\n", arch)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res := runner.Run(ctx, deckopt.Request{
			EDOPro:   core == duel.CoreEDOPro,
			Action:   deckopt.ActionAutoBuild,
			Query:    arch,
			Format:   "ocg",
			MainSize: 40,
			SideSize: 0,
			SimHands: 4,
		})
		cancel()
		if !res.Success || res.OutputDeck == nil || len(res.OutputDeck.Main) < 40 {
			fmt.Fprintf(os.Stderr, "warning: failed auto-building %s: %s\n", arch, res.Report)
			continue
		}
		res.OutputDeck.Name = arch
		targets = append(targets, targetDeck{name: arch, deck: res.OutputDeck})
	}

	ctx := context.Background()
	for i, td := range targets {
		start := time.Now()
		cb, err := duel.CompileDeckComboBook(ctx, root, db, td.deck, duel.ComboBookCompileOptions{
			DeckName:      td.name,
			Core:          core,
			Hands:         *handsFlag,
			MaxRuns:       *runsFlag,
			HandTimeout:   *timeoutFlag,
			RiposteWeight: *riposteFlag,
			Seed:          *seedFlag + int64(i)*7919,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "[%s] compile error: %v\n", td.name, err)
			continue
		}
		fmt.Printf("[%s] %d hands -> %d dual-dialect lines (%.1fs)\n", td.name, *handsFlag, len(cb.Lines), time.Since(start).Seconds())
		book = duel.MergeEdopbotComboBooks(book, cb, *maxLines)
	}

	if book == nil {
		fmt.Fprintln(os.Stderr, "error: no combo lines produced")
		os.Exit(1)
	}
	if err := duel.SaveEdopbotComboBook(*outFlag, book); err != nil {
		fmt.Fprintf(os.Stderr, "error saving %s: %v\n", *outFlag, err)
		os.Exit(1)
	}
	fmt.Printf("Saved %d total dual-dialect lines (%d sampled hands) -> %s\n", len(book.Lines), book.HandsSample, *outFlag)
}
