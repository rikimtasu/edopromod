package deckopt

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"edopromod/mygo-client/internal/data"
)

type Action string

const (
	ActionAnalyze           Action = "analyze"
	ActionOptimize          Action = "optimize"
	ActionAutoBuild         Action = "autobuild"
	ActionAutoBuildFromDeck Action = "autobuild_from_deck"
	ActionBrew              Action = "brew"
	ActionUpdateMeta        Action = "update_meta"
)

type Request struct {
	Action     Action
	Query      string
	Format     string // "ocg", "tcg", "md", "none"
	MainSize   int
	SideSize   int
	SimHands   int
	OppHTRate  float64
	Gens       int
	OptimizeGA bool
	InputDeck  *data.Deck
}

type Result struct {
	Success           bool
	Report            string
	OutputDeck        *data.Deck
	SuggestedDeckName string
}

type Runner struct {
	mu         sync.RWMutex
	Root       string
	DeckOptExe string
	EdopBotExe string
	IndexerExe string
}

func NewRunner(root string) *Runner {
	r := &Runner{Root: root}
	r.RefreshPaths()
	return r
}

// RefreshPaths re-discovers sidecar binary paths after an in-place bot update.
func (r *Runner) RefreshPaths() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.DeckOptExe = data.FindSidecarBinary(r.Root, "deckopt")
	r.EdopBotExe = data.FindSidecarBinary(r.Root, "edopbot")
	r.IndexerExe = data.FindSidecarBinary(r.Root, "indexer")
}

func (r *Runner) paths() (deckOpt, edopBot, indexer string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.DeckOptExe, r.EdopBotExe, r.IndexerExe
}

func (r *Runner) Available() bool {
	deckOpt, _, _ := r.paths()
	return deckOpt != ""
}

func (r *Runner) cdbPath() string {
	return filepath.Join(r.Root, "expansions", "cards.cdb")
}

func (r *Runner) jaCdbPath() string {
	p := filepath.Join(r.Root, "config", "languages", "ja", "cards.cdb")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func (r *Runner) scriptsDir() string {
	for _, cand := range []string{
		filepath.Join(r.Root, "repositories", "delta-bagooska", "script"),
		filepath.Join(r.Root, "script"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
	}
	return ""
}

func (r *Runner) lflistsDir() string {
	for _, cand := range []string{
		filepath.Join(r.Root, "repositories", "lflists"),
		filepath.Join(r.Root, "lflists"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
	}
	return ""
}

func (r *Runner) indexPath() string {
	return filepath.Join(r.Root, "config", "card_index.db")
}

// ListMergedArchetypes merges edopbot meta deck presets + all official strings.conf archetypes A-Z.
func (r *Runner) ListMergedArchetypes(db *data.CardDB, format string) []string {
	seen := make(map[string]struct{}, 900)
	var out []string
	add := func(name string) {
		n := strings.TrimSpace(name)
		if n == "" || strings.HasPrefix(n, "(") {
			return
		}
		key := strings.ToLower(n)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			out = append(out, n)
		}
	}

	// 1. Official deckopt meta presets
	deckOptExe, _, _ := r.paths()
	if deckOptExe != "" {
		args := []string{"-list-deck-types", "-format", nonEmpty(format, "ocg")}
		if lf := r.lflistsDir(); lf != "" {
			args = append(args, "-lflists", lf)
		}
		cmd := exec.Command(deckOptExe, args...)
		cmd.Dir = r.Root
		if raw, err := cmd.CombinedOutput(); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				dot := strings.Index(line, ". ")
				if dot <= 0 || dot > 8 {
					continue
				}
				prefix := strings.TrimSpace(line[:dot])
				if _, err := strconv.Atoi(prefix); err != nil {
					continue
				}
				rest := line[dot+2:]
				if idx := strings.Index(rest, "  "); idx >= 0 {
					rest = rest[:idx]
				}
				add(rest)
			}
		}
	}

	// 2. All official card database archetypes
	if db != nil {
		for _, arch := range db.AllSetnames {
			add(arch)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// Run executes deckopt.exe asynchronously (call in goroutine).
func (r *Runner) Run(ctx context.Context, req Request) Result {
	deckOptExe, _, indexerExe := r.paths()
	if deckOptExe == "" {
		return Result{Success: false, Report: "Error: deckopt.exe sidecar not found under ./runtime/sidecars/edopbot/"}
	}

	// Ensure card_index.db exists
	idxPath := r.indexPath()
	if st, err := os.Stat(idxPath); err != nil || st.Size() < 4096 {
		if indexerExe != "" && r.scriptsDir() != "" {
			idxCmd := exec.CommandContext(ctx, indexerExe,
				"-cdb", r.cdbPath(),
				"-scripts", r.scriptsDir(),
				"-out", idxPath,
			)
			idxCmd.Dir = r.Root
			if out, err := idxCmd.CombinedOutput(); err != nil {
				return Result{Success: false, Report: "Failed building card_index.db:\n" + string(out)}
			}
		}
	}

	tmpDir := filepath.Join(r.Root, "config", "deckopt_tmp")
	_ = os.MkdirAll(tmpDir, 0o755)
	inPath := filepath.Join(tmpDir, "input.ydk")
	outPath := filepath.Join(tmpDir, "output.ydk")
	_ = os.Remove(outPath)

	if req.InputDeck != nil {
		tmp := req.InputDeck.Clone()
		tmp.Path = inPath
		_ = data.SaveDeck(tmp)
	}

	mainSz := req.MainSize
	if mainSz < 40 || mainSz > 60 {
		mainSz = 40
	}
	sideSz := req.SideSize
	if sideSz < 0 || sideSz > 15 {
		sideSz = 15
	}
	simHands := req.SimHands
	if simHands <= 0 {
		simHands = 32
	}

	args := []string{
		"-index", idxPath,
		"-cdb", r.cdbPath(),
		"-format", nonEmpty(req.Format, "ocg"),
		"-sim-hands", strconv.Itoa(simHands),
		"-target-size", strconv.Itoa(mainSz),
		"-side-size", strconv.Itoa(sideSz),
	}
	if req.OppHTRate > 0 {
		args = append(args, "-opp-ht-rate", fmt.Sprintf("%.2f", req.OppHTRate))
	}
	if req.Gens > 0 {
		args = append(args, "-gens", strconv.Itoa(req.Gens))
	}
	if ja := r.jaCdbPath(); ja != "" {
		args = append(args, "-cdb-ja", ja)
	}
	if st := filepath.Join(r.Root, "config", "strings.conf"); fileExists(st) {
		args = append(args, "-strings-en", st)
	}
	if stJa := filepath.Join(r.Root, "config", "languages", "ja", "strings.conf"); fileExists(stJa) {
		args = append(args, "-strings-ja", stJa)
	}
	if sc := r.scriptsDir(); sc != "" {
		args = append(args, "-scripts", sc)
	}
	if lf := r.lflistsDir(); lf != "" {
		args = append(args, "-lflists", lf)
	}

	var suggested string
	wantDeck := false
	brewDir := filepath.Join(r.Root, "config", "deckopt_brew")

	switch req.Action {
	case ActionUpdateMeta:
		args = append(args, "-update-meta")
	case ActionAnalyze:
		args = append(args, "-deck", inPath)
	case ActionOptimize:
		args = append(args, "-deck", inPath, "-optimize", "-out", outPath)
		wantDeck = true
	case ActionAutoBuild:
		args = append(args, "-autobuild", req.Query)
		if req.OptimizeGA {
			args = append(args, "-optimize")
		}
		args = append(args, "-out", outPath)
		wantDeck = true
		suggested = data.SanitizeDeckName(req.Query)
		if suggested == "" {
			suggested = "AI Auto-Build"
		}
	case ActionAutoBuildFromDeck:
		args = append(args, "-deck", inPath, "-autobuild-from-deck")
		if req.OptimizeGA {
			args = append(args, "-optimize")
		}
		args = append(args, "-out", outPath)
		wantDeck = true
	case ActionBrew:
		_ = os.RemoveAll(brewDir)
		_ = os.MkdirAll(brewDir, 0o755)
		args = append(args, "-brew")
		if strings.TrimSpace(req.Query) != "" {
			args = append(args, "-brew-seed-card", strings.TrimSpace(req.Query))
		}
		args = append(args, "-brew-count", "3", "-brew-out", brewDir)
		if req.OptimizeGA {
			args = append(args, "-optimize")
		}
		wantDeck = true
		suggested = data.SanitizeDeckName(nonEmpty(strings.TrimSpace(req.Query)+" Brew", "AI Brew"))
	}

	cmd := exec.CommandContext(ctx, deckOptExe, args...)
	cmd.Dir = r.Root
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	report := strings.TrimSpace(buf.String())

	res := Result{
		Success:           err == nil,
		Report:            report,
		SuggestedDeckName: suggested,
	}
	if err != nil {
		if res.Report == "" {
			res.Report = err.Error()
		}
		return res
	}

	if wantDeck {
		loadPath := outPath
		if req.Action == ActionBrew {
			if entries, err := os.ReadDir(brewDir); err == nil {
				for _, e := range entries {
					if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".ydk") {
						loadPath = filepath.Join(brewDir, e.Name())
						if stem := data.SanitizeDeckName(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))); stem != "" {
							res.SuggestedDeckName = stem
						}
						break
					}
				}
			}
		}
		if d, err := data.LoadDeck(loadPath); err == nil {
			res.OutputDeck = d
		} else {
			res.Report += fmt.Sprintf("\n[Warning: could not read output deck: %v]", err)
		}
	}
	return res
}

// SpawnBotClient starts edopbot.exe connecting to host:port with the requested deck or autobuild archetype.
func (r *Runner) SpawnBotClient(ctx context.Context, host string, port int, pass, botName, deckPath, autobuildQuery, format string) (*exec.Cmd, error) {
	_, edopBotExe, _ := r.paths()
	if edopBotExe == "" {
		return nil, fmt.Errorf("edopbot.exe not found under ./runtime/sidecars/edopbot/")
	}
	args := []string{
		"-host", host,
		"-port", strconv.Itoa(port),
		"-name", nonEmpty(botName, "EDOPBot"),
	}
	if pass != "" {
		args = append(args, "-pass", pass)
	}
	if autobuildQuery != "" {
		args = append(args, "-autobuild", autobuildQuery, "-format", nonEmpty(format, "ocg"))
	} else if deckPath != "" {
		args = append(args, "-deck", deckPath, "-format", nonEmpty(format, "ocg"))
	} else {
		args = append(args, "-autobuild", "Blue-Eyes", "-format", nonEmpty(format, "ocg"))
	}
	args = append(args, "-cdb", r.cdbPath())
	if sc := r.scriptsDir(); sc != "" {
		args = append(args, "-scripts", sc)
	}
	if lf := r.lflistsDir(); lf != "" {
		args = append(args, "-lflists", lf)
	}
	if idx := r.indexPath(); fileExists(idx) {
		args = append(args, "-index", idx)
	}
	cmd := exec.CommandContext(ctx, edopBotExe, args...)
	cmd.Dir = r.Root
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
