package data

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// BootstrapSources configures the upstream URLs used by auto-sync on launch.
// Defaults point to official Project Ignis & MyCard repositories; override in tests.
type BootstrapSources struct {
	IgnisDistBase     string
	BabelCDBBase      string
	DeltaBagooskaZip  string
	LFListsZip        string
	EDOProScriptsZip  string // separate v11 scripts for puzzles and EDOPro mode
	PuzzlesZip        string
	YGOProCDBURL      string
	YGOProStringsURL  string
	JapaneseCDBURL    string
	ChineseCDBURL     string
	ChineseStringsURL string
	DeltaRawBase      string
}

// DefaultBootstrapSources returns the official upstream asset URLs.
func DefaultBootstrapSources() BootstrapSources {
	jaURL := "https://raw.githubusercontent.com/mycard/ygopro-database/master/locales/ja-JP/cards.cdb"
	enURL := strings.Replace(jaURL, "ja-JP", "en-US", 1)
	enStrURL := strings.Replace(enURL, "cards.cdb", "strings.conf", 1)
	zhURL := strings.Replace(jaURL, "ja-JP", "zh-CN", 1)
	zhStrURL := strings.Replace(zhURL, "cards.cdb", "strings.conf", 1)
	return BootstrapSources{
		IgnisDistBase:     "https://raw.githubusercontent.com/ProjectIgnis/Distribution/master/",
		BabelCDBBase:      "https://raw.githubusercontent.com/ProjectIgnis/BabelCDB/master/",
		DeltaBagooskaZip:  "https://codeload.github.com/ProjectIgnis/DeltaBagooska/zip/refs/heads/master",
		LFListsZip:        "https://codeload.github.com/ProjectIgnis/LFLists/zip/refs/heads/master",
		EDOProScriptsZip:  "https://codeload.github.com/ProjectIgnis/CardScripts/zip/refs/heads/master",
		PuzzlesZip:        "https://codeload.github.com/ProjectIgnis/Puzzles/zip/refs/heads/master",
		YGOProCDBURL:      enURL,
		YGOProStringsURL:  enStrURL,
		JapaneseCDBURL:    jaURL,
		ChineseCDBURL:     zhURL,
		ChineseStringsURL: zhStrURL,
		DeltaRawBase:      "https://raw.githubusercontent.com/ProjectIgnis/DeltaBagooska/master/",
	}
}

// BootstrapOptions controls startup auto-sync behavior and stage callbacks.
type BootstrapOptions struct {
	Force         bool
	Cooldown      time.Duration
	Client        *http.Client
	Sources       BootstrapSources
	OnProgress    func(status string)
	OnDBReady     func()
	OnExtrasReady func()
	OnAudioReady  func()
}

// BootstrapResult summarizes what was downloaded or updated during a sync pass.
type BootstrapResult struct {
	Skipped    bool
	Downloaded int
	Failed     int
	FirstErr   error
}

var babelCDBNames = []string{
	"cards.cdb",
	"cards-rush.cdb",
	"cards-skills.cdb",
	"cards-unofficial.cdb",
	"goat-entries.cdb",
}

var officialSFXNames = []string{
	"activate.wav", "addcounter.wav", "attack.wav", "chatmessage.wav", "coinflip.wav",
	"damage.wav", "destroyed.wav", "diceroll.wav", "draw.wav", "equip.wav",
	"flip.wav", "gainlp.wav", "nextturn.wav", "phase.wav", "playerenter.wav",
	"removecounter.wav", "set.wav", "shuffle.wav", "specialsummon.wav", "summon.wav",
}

type defaultBGMItem struct {
	Dir      string
	Filename string
}

var officialDefaultBGMs = []defaultBGMItem{
	{"sound/BGM/menu", "Chad_Crouch_Barefoot.mp3"},
	{"sound/BGM/deck", "Chad_Crouch_Bon_Journe.mp3"},
	{"sound/BGM/duel", "Chad_Crouch_Algorithms.mp3"},
	{"sound/BGM/advantage", "Ketsa_Mission_Ready.mp3"},
	{"sound/BGM/disadvantage", "Mid-Air_Machine_Underneath_the_World.mp3"},
	{"sound/BGM/win", "Steve_Combs_Small_Victory.mp3"},
	{"sound/BGM/lose", "littlerobotsoundfactory_jingle-lose.wav"},
}

type starterDeckItem struct {
	Filename string
	URLPath  string
}

var officialStarterDecks = []starterDeckItem{
	{"[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk", "deck/%5BTactical-Try%20Deck%5D%20Decisive%20Strike%20Cyber%20Dragon.ydk"},
	{"[Tactical-Try Deck] Eldlich the Conqueror.ydk", "deck/%5BTactical-Try%20Deck%5D%20Eldlich%20the%20Conqueror.ydk"},
	{"[Tactical-Try Deck] Exorcist Angels Exosister.ydk", "deck/%5BTactical-Try%20Deck%5D%20Exorcist%20Angels%20Exosister.ydk"},
}

// NeedsInitialBootstrap reports whether essential Yu-Gi-Oh! runtime assets (cards.cdb, strings.conf,
// banlists, or core Lua card scripts) are missing from root.
func NeedsInitialBootstrap(root string) bool {
	if !nonEmptyFile(filepath.Join(root, "expansions", "cards.cdb")) {
		return true
	}
	if !nonEmptyFile(filepath.Join(root, "config", "strings.conf")) {
		return true
	}
	if !nonEmptyFile(filepath.Join(root, "script", "constant.lua")) {
		return true
	}
	lflists, _ := filepath.Glob(filepath.Join(root, "repositories", "lflists", "*.lflist.conf"))
	if len(lflists) == 0 {
		altLists, _ := filepath.Glob(filepath.Join(root, "lflists", "*.lflist.conf"))
		if len(altLists) == 0 {
			return true
		}
	}
	return false
}

// ShouldBackgroundSync reports whether startup auto-sync should run (either because essential
// assets are missing or the last successful sync is older than cooldown).
func ShouldBackgroundSync(root string, cooldown time.Duration) bool {
	if NeedsInitialBootstrap(root) {
		return true
	}
	if cooldown <= 0 {
		cooldown = 6 * time.Hour
	}
	st, err := os.Stat(filepath.Join(root, "config", ".last_sync"))
	if err != nil {
		return true
	}
	return time.Since(st.ModTime()) >= cooldown
}

// BootstrapRuntimeAssets downloads missing or updated card databases, banlists, Lua card scripts,
// puzzles, starter decks, Japanese database overlay, SFX, and default BGM tracks using pure Go HTTP.
// No external git or curl binary is required.
func BootstrapRuntimeAssets(ctx context.Context, root string, opts BootstrapOptions) BootstrapResult {
	if !opts.Force && !ShouldBackgroundSync(root, opts.Cooldown) {
		return BootstrapResult{Skipped: true}
	}
	src := opts.Sources
	if src.BabelCDBBase == "" {
		src = DefaultBootstrapSources()
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	progress := func(msg string) {
		if opts.OnProgress != nil {
			opts.OnProgress(msg)
		}
	}

	ensureRuntimeDirs(root)

	var downloaded atomic.Int64
	var failed atomic.Int64
	var errMu sync.Mutex
	var firstErr error
	recordErr := func(err error) {
		if err == nil {
			return
		}
		failed.Add(1)
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	// =========================================================================
	// STAGE 1: Critical Card DB, DeltaBagooska, LFLists, Strings, Starter Decks
	// =========================================================================
	stage1Updated := false
	progress("Syncing card databases & banlists...")

	type dlTask struct {
		label         string
		urls          []string
		dest          string
		etagPath      string
		onlyIfMissing bool
	}

	var stage1Files []dlTask
	if !nonEmptyFile(filepath.Join(root, "config", "strings.conf")) {
		stage1Files = append(stage1Files, dlTask{
			label: "strings.conf",
			urls:  []string{src.IgnisDistBase + "config/strings.conf", src.DeltaRawBase + "strings.conf"},
			dest:  filepath.Join(root, "config", "strings.conf"),
		})
	}
	if !nonEmptyFile(filepath.Join(root, "config", "mappings.json")) {
		stage1Files = append(stage1Files, dlTask{
			label: "mappings.json",
			urls:  []string{src.DeltaRawBase + "mappings.json"},
			dest:  filepath.Join(root, "config", "mappings.json"),
		})
	}
	for _, name := range babelCDBNames {
		stage1Files = append(stage1Files, dlTask{
			label:    name,
			urls:     []string{src.BabelCDBBase + name},
			dest:     filepath.Join(root, "expansions", name),
			etagPath: filepath.Join(root, "expansions", "."+name+".etag"),
		})
	}
	if src.YGOProCDBURL != "" {
		stage1Files = append(stage1Files, dlTask{
			label:    "ygopro/cards.cdb",
			urls:     []string{src.YGOProCDBURL},
			dest:     filepath.Join(root, "profiles", "ygopro", "cards.cdb"),
			etagPath: filepath.Join(root, "profiles", "ygopro", ".cards.cdb.etag"),
		})
	}
	if src.YGOProStringsURL != "" {
		stage1Files = append(stage1Files, dlTask{
			label:    "ygopro/strings.conf",
			urls:     []string{src.YGOProStringsURL},
			dest:     filepath.Join(root, "profiles", "ygopro", "config", "strings.conf"),
			etagPath: filepath.Join(root, "profiles", "ygopro", "config", ".strings.conf.etag"),
		})
	}
	if !hasAnyFileWithExt(filepath.Join(root, "deck"), ".ydk") {
		for _, dk := range officialStarterDecks {
			stage1Files = append(stage1Files, dlTask{
				label:         dk.Filename,
				urls:          []string{src.IgnisDistBase + dk.URLPath},
				dest:          filepath.Join(root, "deck", dk.Filename),
				onlyIfMissing: true,
			})
		}
	}
	_, _ = EnsureRushStarterDecks(root)

	var stage1Mu sync.Mutex
	runParallel(ctx, 4, len(stage1Files), func(i int) {
		t := stage1Files[i]
		if t.onlyIfMissing && nonEmptyFile(t.dest) {
			return
		}
		var updated bool
		var lastErr error
		for _, u := range t.urls {
			if u == "" {
				continue
			}
			upd, err := downloadFileWithEtag(ctx, client, u, t.dest, t.etagPath)
			if err == nil {
				updated = upd
				lastErr = nil
				break
			}
			lastErr = err
		}
		if lastErr != nil {
			recordErr(fmt.Errorf("%s: %w", t.label, lastErr))
			return
		}
		if updated {
			downloaded.Add(1)
			stage1Mu.Lock()
			stage1Updated = true
			stage1Mu.Unlock()
		}
	})

	// Sync DeltaBagooska & LFLists archives in parallel (ETag cached)
	var repoWg sync.WaitGroup
	syncArchive := func(label, url, destDir, etagFile string, forceIfMissing string, onUpdated func()) {
		if url == "" {
			return
		}
		repoWg.Add(1)
		go func() {
			defer repoWg.Done()
			needExtract := forceIfMissing != "" && !nonEmptyFile(forceIfMissing)
			if forceIfMissing == "" {
				// Check if directory is empty
				entries, err := os.ReadDir(destDir)
				needExtract = err != nil || len(entries) == 0
			}
			upd, err := syncZipRepo(ctx, client, url, destDir, etagFile, needExtract)
			if err != nil {
				recordErr(fmt.Errorf("%s: %w", label, err))
				return
			}
			if upd {
				downloaded.Add(1)
				if onUpdated != nil {
					onUpdated()
				}
			}
		}()
	}

	syncArchive("DeltaBagooska", src.DeltaBagooskaZip,
		filepath.Join(root, "repositories", "delta-bagooska"),
		filepath.Join(root, "repositories", ".delta-bagooska.etag"),
		"", func() {
			stage1Mu.Lock()
			stage1Updated = true
			stage1Mu.Unlock()
		})
	syncArchive("LFLists", src.LFListsZip,
		filepath.Join(root, "repositories", "lflists"),
		filepath.Join(root, "repositories", ".lflists.etag"),
		"", func() {
			stage1Mu.Lock()
			stage1Updated = true
			stage1Mu.Unlock()
		})
	repoWg.Wait()

	if (stage1Updated || opts.Force) && opts.OnDBReady != nil {
		opts.OnDBReady()
	}

	// =========================================================================
	// STAGE 2: CardScripts, Puzzles, Japanese Card Database Overlay
	// =========================================================================
	stage2Updated := false
	progress("Syncing card scripts, puzzles & JP database...")

	var stage2Mu sync.Mutex
	var stage2Wg sync.WaitGroup

	if src.EDOProScriptsZip != "" {
		stage2Wg.Add(1)
		go func() {
			defer stage2Wg.Done()
			need := !nonEmptyFile(filepath.Join(root, "script", "constant.lua"))
			upd, err := syncZipRepo(ctx, client, src.EDOProScriptsZip,
				filepath.Join(root, "script"),
				filepath.Join(root, "script", ".cardscripts.etag"),
				need)
			if err != nil {
				recordErr(fmt.Errorf("CardScripts: %w", err))
				return
			}
			if upd {
				downloaded.Add(1)
				stage2Mu.Lock()
				stage2Updated = true
				stage2Mu.Unlock()
			}
		}()
	}
	if src.PuzzlesZip != "" {
		stage2Wg.Add(1)
		go func() {
			defer stage2Wg.Done()
			entries, err := os.ReadDir(filepath.Join(root, "puzzles", "Canon collection"))
			need := err != nil || len(entries) == 0
			upd, err := syncZipRepo(ctx, client, src.PuzzlesZip,
				filepath.Join(root, "puzzles", "Canon collection"),
				filepath.Join(root, "puzzles", ".canon_puzzles.etag"),
				need)
			if err != nil {
				recordErr(fmt.Errorf("Puzzles: %w", err))
				return
			}
			if upd {
				downloaded.Add(1)
				stage2Mu.Lock()
				stage2Updated = true
				stage2Mu.Unlock()
			}
		}()
	}
	if src.JapaneseCDBURL != "" {
		stage2Wg.Add(1)
		go func() {
			defer stage2Wg.Done()
			jaDest := filepath.Join(root, "config", "languages", "ja", "cards.cdb")
			jaEtag := filepath.Join(root, "config", "languages", "ja", ".cards.cdb.etag")
			upd, err := downloadFileWithEtag(ctx, client, src.JapaneseCDBURL, jaDest, jaEtag)
			if err != nil {
				recordErr(fmt.Errorf("Japanese DB: %w", err))
				return
			}
			if upd {
				downloaded.Add(1)
				stage2Mu.Lock()
				stage2Updated = true
				stage2Mu.Unlock()
			}
		}()
	}
	if src.ChineseCDBURL != "" {
		stage2Wg.Add(1)
		go func() {
			defer stage2Wg.Done()
			zhDest := filepath.Join(root, "config", "languages", "zh-CN", "cards.cdb")
			zhEtag := filepath.Join(root, "config", "languages", "zh-CN", ".cards.cdb.etag")
			upd, err := downloadFileWithEtag(ctx, client, src.ChineseCDBURL, zhDest, zhEtag)
			if err != nil {
				recordErr(fmt.Errorf("Chinese DB: %w", err))
				return
			}
			if upd {
				downloaded.Add(1)
				stage2Mu.Lock()
				stage2Updated = true
				stage2Mu.Unlock()
			}
		}()
	}
	if src.ChineseStringsURL != "" {
		stage2Wg.Add(1)
		go func() {
			defer stage2Wg.Done()
			zhStrDest := filepath.Join(root, "config", "languages", "zh-CN", "strings.conf")
			zhStrEtag := filepath.Join(root, "config", "languages", "zh-CN", ".strings.conf.etag")
			upd, err := downloadFileWithEtag(ctx, client, src.ChineseStringsURL, zhStrDest, zhStrEtag)
			if err != nil {
				recordErr(fmt.Errorf("Chinese strings: %w", err))
				return
			}
			if upd {
				downloaded.Add(1)
				stage2Mu.Lock()
				stage2Updated = true
				stage2Mu.Unlock()
			}
		}()
	}
	stage2Wg.Wait()

	if stage2Updated && opts.OnExtrasReady != nil {
		opts.OnExtrasReady()
	}

	// =========================================================================
	// STAGE 3: Missing SFX & Default BGM (never overwrites custom user music)
	// =========================================================================
	var audioTasks []dlTask
	for _, sfx := range officialSFXNames {
		dest := filepath.Join(root, "sound", sfx)
		if !nonEmptyFile(dest) {
			audioTasks = append(audioTasks, dlTask{
				label:         sfx,
				urls:          []string{src.IgnisDistBase + "sound/" + sfx},
				dest:          dest,
				onlyIfMissing: true,
			})
		}
	}
	for _, bgm := range officialDefaultBGMs {
		dirPath := filepath.Join(root, filepath.FromSlash(bgm.Dir))
		if !hasAnyAudioFile(dirPath) {
			audioTasks = append(audioTasks, dlTask{
				label:         bgm.Filename,
				urls:          []string{src.IgnisDistBase + bgm.Dir + "/" + bgm.Filename},
				dest:          filepath.Join(dirPath, bgm.Filename),
				onlyIfMissing: true,
			})
		}
	}

	if len(audioTasks) > 0 {
		progress(fmt.Sprintf("Downloading duel audio (%d files)...", len(audioTasks)))
		audioDownloaded := false
		var audioMu sync.Mutex
		runParallel(ctx, 4, len(audioTasks), func(i int) {
			t := audioTasks[i]
			if len(t.urls) == 0 || t.urls[0] == "" {
				return
			}
			upd, err := downloadFileWithEtag(ctx, client, t.urls[0], t.dest, "")
			if err != nil {
				recordErr(fmt.Errorf("%s: %w", t.label, err))
				return
			}
			if upd {
				downloaded.Add(1)
				audioMu.Lock()
				audioDownloaded = true
				audioMu.Unlock()
			}
		})
		if audioDownloaded && opts.OnAudioReady != nil {
			opts.OnAudioReady()
		}
	}

	// Record sync timestamp only when critical assets are now present.
	if !NeedsInitialBootstrap(root) {
		_ = os.WriteFile(filepath.Join(root, "config", ".last_sync"), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
	}

	return BootstrapResult{
		Downloaded: int(downloaded.Load()),
		Failed:     int(failed.Load()),
		FirstErr:   firstErr,
	}
}

func ensureRuntimeDirs(root string) {
	dirs := []string{
		"config",
		"config/languages/ja",
		"config/languages/zh-CN",
		"expansions",
		"profiles/ygopro/config",
		"script",
		"sound",
		"sound/BGM/menu",
		"sound/BGM/deck",
		"sound/BGM/duel",
		"sound/BGM/advantage",
		"sound/BGM/disadvantage",
		"sound/BGM/win",
		"sound/BGM/lose",
		"deck",
		"replay",
		"pics",
		"pics/field",
		"pics/ocg",
		"puzzles",
		"puzzles/Canon collection",
		"repositories",
		"repositories/delta-bagooska",
		"repositories/lflists",
	}
	for _, rel := range dirs {
		_ = os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755)
	}
}

func nonEmptyFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
}

func hasAnyFileWithExt(dir, ext string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if !ent.IsDir() && strings.EqualFold(filepath.Ext(ent.Name()), ext) {
			return true
		}
	}
	return false
}

func hasAnyAudioFile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(ent.Name())) {
		case ".mp3", ".ogg", ".wav", ".flac", ".aif", ".aiff":
			return true
		}
	}
	return false
}

func runParallel(ctx context.Context, workers, total int, fn func(i int)) {
	if total <= 0 {
		return
	}
	if workers > total {
		workers = total
	}
	if workers < 1 {
		workers = 1
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				idx := int(next.Add(1) - 1)
				if idx >= total {
					return
				}
				fn(idx)
			}
		}()
	}
	wg.Wait()
}

// downloadFileWithEtag downloads url to dest atomically using ETag caching when etagPath is non-empty.
// Returns updated=true when new content was written, updated=false on HTTP 304 Not Modified.
func downloadFileWithEtag(ctx context.Context, client *http.Client, url, dest, etagPath string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "EDOProMod/0.1")
	if etagPath != "" && nonEmptyFile(dest) {
		if raw, err := os.ReadFile(etagPath); err == nil {
			if tag := strings.TrimSpace(string(raw)); tag != "" {
				req.Header.Set("If-None-Match", tag)
			}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	tmpPath := dest + ".part"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return false, err
	}
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return false, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return false, closeErr
	}
	if n == 0 {
		_ = os.Remove(tmpPath)
		return false, fmt.Errorf("empty response from %s", url)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		// On Windows, os.Rename over an existing read-only/locked file can fail; retry after remove.
		_ = os.Remove(dest)
		if err2 := os.Rename(tmpPath, dest); err2 != nil {
			_ = os.Remove(tmpPath)
			return false, err2
		}
	}
	if etagPath != "" {
		if tag := strings.TrimSpace(resp.Header.Get("ETag")); tag != "" {
			_ = os.WriteFile(etagPath, []byte(tag+"\n"), 0o644)
		}
	}
	return true, nil
}

// syncZipRepo downloads a GitHub zip archive (with ETag caching) and extracts it into destDir,
// stripping the archive's single top-level directory prefix (e.g. "CardScripts-master/").
func syncZipRepo(ctx context.Context, client *http.Client, zipURL, destDir, etagPath string, forceExtract bool) (bool, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, zipURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "EDOProMod/0.1")
	if etagPath != "" && !forceExtract {
		if raw, err := os.ReadFile(etagPath); err == nil {
			if tag := strings.TrimSpace(string(raw)); tag != "" {
				req.Header.Set("If-None-Match", tag)
			}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d from %s", resp.StatusCode, zipURL)
	}

	tmpZip, err := os.CreateTemp(filepath.Dir(destDir), ".sync-*.zip")
	if err != nil {
		return false, err
	}
	tmpZipPath := tmpZip.Name()
	defer os.Remove(tmpZipPath)

	if _, err := io.Copy(tmpZip, resp.Body); err != nil {
		_ = tmpZip.Close()
		return false, err
	}
	if err := tmpZip.Close(); err != nil {
		return false, err
	}

	if err := extractZipStripTopDir(tmpZipPath, destDir); err != nil {
		return false, err
	}
	if etagPath != "" {
		if tag := strings.TrimSpace(resp.Header.Get("ETag")); tag != "" {
			_ = os.MkdirAll(filepath.Dir(etagPath), 0o755)
			_ = os.WriteFile(etagPath, []byte(tag+"\n"), 0o644)
		}
	}
	return true, nil
}

func extractZipStripTopDir(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	destPrefix := absDest + string(os.PathSeparator)

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		slash := strings.IndexByte(name, '/')
		if slash < 0 || slash+1 >= len(name) {
			continue
		}
		rel := name[slash+1:]
		if rel == "" || strings.Contains(rel, "..") {
			continue
		}
		outPath := filepath.Join(absDest, filepath.FromSlash(rel))
		if !strings.HasPrefix(outPath, destPrefix) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
