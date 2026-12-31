package data

import (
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

// BootstrapSources configures the upstream Fluorohydride & MyCard YGOPro URLs used by auto-sync on launch.
type BootstrapSources struct {
	YGOProCDBURL      string
	YGOProStringsURL  string
	YGOProLFListURL   string
	YGOProSoundBase   string
	JapaneseCDBURL    string
	ChineseCDBURL     string
	ChineseStringsURL string
}

// DefaultBootstrapSources returns the official Fluorohydride/YGOPro & MyCard database URLs.
func DefaultBootstrapSources() BootstrapSources {
	jaURL := "https://raw.githubusercontent.com/mycard/ygopro-database/master/locales/ja-JP/cards.cdb"
	enURL := strings.Replace(jaURL, "ja-JP", "en-US", 1)
	enStrURL := strings.Replace(enURL, "cards.cdb", "strings.conf", 1)
	zhURL := strings.Replace(jaURL, "ja-JP", "zh-CN", 1)
	zhStrURL := strings.Replace(zhURL, "cards.cdb", "strings.conf", 1)
	return BootstrapSources{
		YGOProCDBURL:      enURL,
		YGOProStringsURL:  enStrURL,
		YGOProLFListURL:   "https://raw.githubusercontent.com/Fluorohydride/ygopro/master/lflist.conf",
		YGOProSoundBase:   "https://raw.githubusercontent.com/Fluorohydride/ygopro/master/sound/",
		JapaneseCDBURL:    jaURL,
		ChineseCDBURL:     zhURL,
		ChineseStringsURL: zhStrURL,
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

var officialSFXNames = []string{
	"activate.wav", "addcounter.wav", "attack.wav", "chatmessage.wav", "coinflip.wav",
	"damage.wav", "destroyed.wav", "diceroll.wav", "draw.wav", "equip.wav",
	"flip.wav", "gainlp.wav", "nextturn.wav", "phase.wav", "playerenter.wav",
	"removecounter.wav", "set.wav", "shuffle.wav", "specialsummon.wav", "summon.wav",
}

// NeedsInitialBootstrap reports whether essential Fluorohydride/YGOPro runtime assets
// (cards.cdb, strings.conf, or lflist.conf) are missing from root.
func NeedsInitialBootstrap(root string) bool {
	ygoDir := filepath.Join(root, "profiles", "ygopro")
	if !nonEmptyFile(filepath.Join(ygoDir, "cards.cdb")) &&
		!nonEmptyFile(filepath.Join(root, "config", "languages", "ja", "locales", "en-US", "cards.cdb")) {
		return true
	}
	if !nonEmptyFile(filepath.Join(ygoDir, "config", "strings.conf")) &&
		!nonEmptyFile(filepath.Join(ygoDir, "strings.conf")) &&
		!nonEmptyFile(filepath.Join(root, "config", "strings.conf")) {
		return true
	}
	if !nonEmptyFile(filepath.Join(ygoDir, "lflist.conf")) &&
		!nonEmptyFile(filepath.Join(root, "lflist.conf")) {
		lflists, _ := filepath.Glob(filepath.Join(ygoDir, "lflists", "*.conf"))
		if len(lflists) == 0 {
			altLists, _ := filepath.Glob(filepath.Join(root, "lflists", "*.conf"))
			if len(altLists) == 0 {
				return true
			}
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

// BootstrapRuntimeAssets downloads missing or updated Fluorohydride/YGOPro card databases,
// banlists, strings, language overlays, and SFX using pure Go HTTP.
// No external git or curl binary is required.
func BootstrapRuntimeAssets(ctx context.Context, root string, opts BootstrapOptions) BootstrapResult {
	if !opts.Force && !ShouldBackgroundSync(root, opts.Cooldown) {
		return BootstrapResult{Skipped: true}
	}
	src := opts.Sources
	if src.YGOProCDBURL == "" && src.YGOProStringsURL == "" && src.YGOProLFListURL == "" &&
		src.JapaneseCDBURL == "" && src.ChineseCDBURL == "" && src.YGOProSoundBase == "" {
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
	// STAGE 1: Critical YGOPro Card DB, Strings, and Fluorohydride LFList
	// =========================================================================
	stage1Updated := false
	progress("Syncing YGOPro card database & banlists...")

	type dlTask struct {
		label         string
		urls          []string
		dest          string
		etagPath      string
		onlyIfMissing bool
	}

	var stage1Files []dlTask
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
		if !nonEmptyFile(filepath.Join(root, "config", "strings.conf")) {
			stage1Files = append(stage1Files, dlTask{
				label:         "strings.conf",
				urls:          []string{src.YGOProStringsURL},
				dest:          filepath.Join(root, "config", "strings.conf"),
				onlyIfMissing: true,
			})
		}
	}
	if src.YGOProLFListURL != "" {
		stage1Files = append(stage1Files, dlTask{
			label:    "ygopro/lflist.conf",
			urls:     []string{src.YGOProLFListURL},
			dest:     filepath.Join(root, "profiles", "ygopro", "lflist.conf"),
			etagPath: filepath.Join(root, "profiles", "ygopro", ".lflist.conf.etag"),
		})
	}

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

	if (stage1Updated || opts.Force) && opts.OnDBReady != nil {
		opts.OnDBReady()
	}

	// =========================================================================
	// STAGE 2: Japanese & Chinese YGOPro Card Database Overlays
	// =========================================================================
	stage2Updated := false
	progress("Syncing JP & CN YGOPro card databases...")

	var stage2Mu sync.Mutex
	var stage2Wg sync.WaitGroup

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
	// STAGE 3: Missing YGOPro SFX (never overwrites custom user music/audio)
	// =========================================================================
	var audioTasks []dlTask
	if src.YGOProSoundBase != "" {
		for _, sfx := range officialSFXNames {
			dest := filepath.Join(root, "sound", sfx)
			if !nonEmptyFile(dest) {
				audioTasks = append(audioTasks, dlTask{
					label:         sfx,
					urls:          []string{src.YGOProSoundBase + sfx},
					dest:          dest,
					onlyIfMissing: true,
				})
			}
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
		"profiles/ygopro/config",
		"profiles/ygopro/script",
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
	}
	for _, rel := range dirs {
		_ = os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755)
	}
}

func nonEmptyFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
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
