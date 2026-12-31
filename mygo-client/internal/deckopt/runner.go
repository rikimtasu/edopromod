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
	"time"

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
	LflistsDir string // optional Solo-specific list directory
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
	indexMu    sync.Mutex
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

// Paths returns a consistent snapshot while a bot update refreshes the runner.
func (r *Runner) Paths() (deckOpt, edopBot, indexer string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.DeckOptExe, r.EdopBotExe, r.IndexerExe
}

func (r *Runner) Available() bool {
	deckOpt, _, _ := r.Paths()
	return deckOpt != ""
}

func (r *Runner) cdbPath() string {
	for _, cand := range []string{
		filepath.Join(r.Root, "profiles", "ygopro", "cards.cdb"),
		filepath.Join(r.Root, "config", "languages", "ja", "locales", "en-US", "cards.cdb"),
	} {
		if fileExists(cand) {
			return cand
		}
	}
	return filepath.Join(r.Root, "profiles", "ygopro", "cards.cdb")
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
		filepath.Join(r.Root, "profiles", "ygopro", "script"),
		filepath.Join(r.Root, "ygopro-scripts"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
	}
	return ""
}

func (r *Runner) lflistsDir() string {
	for _, cand := range []string{
		filepath.Join(r.Root, "profiles", "ygopro", "lflists"),
		filepath.Join(r.Root, "profiles", "ygopro"),
		filepath.Join(r.Root, "lflists"),
	} {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
	}
	return ""
}

func (r *Runner) indexPath() string {
	return filepath.Join(r.Root, "config", "card_index_ygopro.db")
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
	deckOptExe, _, _ := r.Paths()
	if deckOptExe != "" {
		args := []string{"-list-deck-types", "-format", nonEmpty(format, "ocg")}
		if lf := r.lflistsDir(); lf != "" {
			args = append(args, "-lflists", lf)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, deckOptExe, args...)
		cmd.Dir = r.Root
		data.ConfigureHiddenCmd(cmd)
		raw, err := cmd.CombinedOutput()
		cancel()
		if err == nil {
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
	deckOptExe, _, indexerExe := r.Paths()
	if deckOptExe == "" {
		return Result{Success: false, Report: "Error: deckopt.exe sidecar not found under ./runtime/sidecars/edopbot/"}
	}
	needsInput := req.Action == ActionAnalyze || req.Action == ActionOptimize || req.Action == ActionAutoBuildFromDeck
	if needsInput && req.InputDeck == nil {
		return Result{Report: "An input deck is required for " + string(req.Action)}
	}

	// A Solo opponent build can overlap a Deck Editor request. Keep all
	// intermediate files private to this invocation, including the index build.
	configDir := filepath.Join(r.Root, "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return Result{Report: "Cannot create config directory: " + err.Error()}
	}
	tmpDir, err := os.MkdirTemp(configDir, "deckopt-*")
	if err != nil {
		return Result{Report: "Cannot create deck optimizer workspace: " + err.Error()}
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, "input.ydk")
	outPath := filepath.Join(tmpDir, "output.ydk")
	if needsInput {
		tmp := req.InputDeck.Clone()
		tmp.Path = inPath
		if err := data.SaveDeck(tmp); err != nil {
			return Result{Report: "Cannot write input deck: " + err.Error()}
		}
	}

	// Ensure Fluorohydride/YGOPro card_index_ygopro.db exists
	idxPath, scripts, cdb := r.indexPath(), r.scriptsDir(), r.cdbPath()
	if scripts == "" || !fileExists(filepath.Join(scripts, "constant.lua")) {
		return Result{Report: "Fluorohydride scripts are missing. Sync repositories in Settings."}
	}
	r.indexMu.Lock()
	if data.NeedsCardIndexRebuildWithIndexer(idxPath, cdb, scripts, indexerExe) {
		if indexerExe != "" && scripts != "" && cdb != "" {
			tmpOut := filepath.Join(tmpDir, filepath.Base(idxPath))
			idxCmd := exec.CommandContext(ctx, indexerExe,
				"-cdb", cdb,
				"-scripts", scripts,
				"-out", tmpOut,
			)
			idxCmd.Dir = r.Root
			data.ConfigureHiddenCmd(idxCmd)
			if out, err := idxCmd.CombinedOutput(); err != nil {
				r.indexMu.Unlock()
				return Result{Report: fmt.Sprintf("Failed building %s: %v\n%s", filepath.Base(idxPath), err, out)}
			}
			if err := os.Rename(tmpOut, idxPath); err != nil {
				r.indexMu.Unlock()
				return Result{Success: false, Report: "Failed finalizing " + filepath.Base(idxPath) + ": " + err.Error()}
			}
		}
	}
	r.indexMu.Unlock()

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
		"-cdb", cdb,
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
	for _, st := range []string{
		filepath.Join(r.Root, "profiles", "ygopro", "config", "strings.conf"),
		filepath.Join(r.Root, "config", "strings.conf"),
	} {
		if fileExists(st) {
			args = append(args, "-strings-en", st)
			break
		}
	}
	if stJa := filepath.Join(r.Root, "config", "languages", "ja", "strings.conf"); fileExists(stJa) {
		args = append(args, "-strings-ja", stJa)
	}
	if scripts != "" {
		args = append(args, "-scripts", scripts)
	}
	if lf := nonEmpty(req.LflistsDir, r.lflistsDir()); lf != "" {
		args = append(args, "-lflists", lf)
	}

	var suggested string
	wantDeck := false
	brewDir := filepath.Join(tmpDir, "brew")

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
		if err := os.Mkdir(brewDir, 0o755); err != nil {
			return Result{Report: "Cannot create brew directory: " + err.Error()}
		}
		args = append(args, "-brew")
		if strings.TrimSpace(req.Query) != "" {
			args = append(args, "-brew-seed-card", strings.TrimSpace(req.Query))
		}
		args = append(args, "-brew-count", "3", "-brew-out", brewDir)
		if req.OptimizeGA {
			args = append(args, "-optimize")
		}
		wantDeck = true
		suggested = data.SanitizeDeckName(nonEmpty(strings.TrimSpace(req.Query), "AI") + " Brew")
	default:
		return Result{Report: "Unknown deck optimizer action: " + string(req.Action)}
	}

	cmd := exec.CommandContext(ctx, deckOptExe, args...)
	cmd.Dir = r.Root
	data.ConfigureHiddenCmd(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err = cmd.Run()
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
		d, err := data.LoadDeck(loadPath)
		if err != nil || len(d.Main) == 0 {
			res.Success = false
			if err != nil {
				res.Report += fmt.Sprintf("\nCould not read output deck: %v", err)
			} else {
				res.Report += "\nThe optimizer returned an empty main deck."
			}
			return res
		}
		d.Path = ""
		res.OutputDeck = d
	}
	return res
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
