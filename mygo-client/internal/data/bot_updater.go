package data

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBotRepo is the upstream repository for the built-in EDOPBot sidecars.
	DefaultBotRepo = "https://github.com/rikimtasu/edopbot"
	// DefaultBotLatestReleaseAPI returns the latest GitHub release metadata for EDOPBot.
	DefaultBotLatestReleaseAPI = "https://api.github.com/repos/rikimtasu/edopbot/releases/latest"
)

// NeedsCardIndexRebuild reports whether indexPath is missing, corrupt/tiny, or older
// than the active cards.cdb or script revision markers.
func NeedsCardIndexRebuild(indexPath, cdbPath, scriptsDir string) bool {
	return NeedsCardIndexRebuildWithIndexer(indexPath, cdbPath, scriptsDir, "")
}

// NeedsCardIndexRebuildWithIndexer also triggers a rebuild when the indexer binary itself
// was updated more recently than indexPath (e.g., after an EDOPBot sidecar upgrade).
func NeedsCardIndexRebuildWithIndexer(indexPath, cdbPath, scriptsDir, indexerExe string) bool {
	if strings.TrimSpace(indexPath) == "" {
		return false
	}
	idxInfo, err := os.Stat(indexPath)
	if err != nil || idxInfo.IsDir() || idxInfo.Size() < 4096 {
		return true
	}
	idxMod := idxInfo.ModTime()
	if strings.TrimSpace(indexerExe) != "" {
		if st, err := os.Stat(indexerExe); err == nil && !st.IsDir() && st.ModTime().After(idxMod) {
			return true
		}
	}
	if strings.TrimSpace(cdbPath) != "" {
		if st, err := os.Stat(cdbPath); err == nil && !st.IsDir() && st.ModTime().After(idxMod) {
			return true
		}
	}
	if strings.TrimSpace(scriptsDir) != "" {
		for _, marker := range []string{".revision", "VERSION", "constant.lua"} {
			if st, err := os.Stat(filepath.Join(scriptsDir, marker)); err == nil && !st.IsDir() && st.ModTime().After(idxMod) {
				return true
			}
		}
	}
	return false
}

// BotVersionMeta records the installed EDOPBot sidecar version independently of the main app version.
type BotVersionMeta struct {
	Version     string `json:"version"`
	Repo        string `json:"repo"`
	PublishedAt string `json:"published_at,omitempty"`
	AssetName   string `json:"asset_name,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// BotReleaseAsset describes a downloadable GitHub release asset for EDOPBot.
type BotReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest,omitempty"`
}

// BotReleaseInfo mirrors the relevant fields of GitHub's /releases/latest JSON payload.
type BotReleaseInfo struct {
	TagName     string            `json:"tag_name"`
	Name        string            `json:"name"`
	PublishedAt string            `json:"published_at"`
	HTMLURL     string            `json:"html_url"`
	Body        string            `json:"body"`
	Assets      []BotReleaseAsset `json:"assets"`
}

// BotUpdateOptions configures checking or updating the built-in EDOPBot sidecars.
type BotUpdateOptions struct {
	ReleaseAPIURL  string
	GOOS           string
	GOARCH         string
	IgnoreCooldown bool
	ForceReinstall bool
	Cooldown       time.Duration
	Client         *http.Client
	OnProgress     func(status string)
}

// BotCheckResult reports the installed bot version alongside the latest upstream release.
type BotCheckResult struct {
	Installed       BotVersionMeta
	InstalledOK     bool
	Latest          *BotReleaseInfo
	UpdateAvailable bool
	NotModified     bool
	SidecarDir      string
}

// BotUpdateResult summarizes a bot update pass.
type BotUpdateResult struct {
	Skipped         bool
	Updated         bool
	PreviousVersion string
	CurrentVersion  string
	SidecarDir      string
	FilesUpdated    []string
	Release         *BotReleaseInfo
}

func botBinaryNames(goos string) []string {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos == "windows" {
		return []string{"edopbot.exe", "deckopt.exe", "indexer.exe"}
	}
	return []string{"edopbot", "deckopt", "indexer"}
}

// LoadInstalledBotVersion inspects the active EDOPBot sidecar directory and version metadata.
func LoadInstalledBotVersion(root string) (BotVersionMeta, string, bool) {
	sidecarDir := ResolveBotSidecarDir(root)
	ok := true
	for _, bin := range botBinaryNames(runtime.GOOS) {
		if !nonEmptyFile(filepath.Join(sidecarDir, bin)) {
			ok = false
			break
		}
	}
	meta := BotVersionMeta{Repo: DefaultBotRepo}
	if raw, err := os.ReadFile(filepath.Join(sidecarDir, "version.json")); err == nil {
		var parsed BotVersionMeta
		if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &parsed) == nil {
			meta = parsed
			if meta.Repo == "" {
				meta.Repo = DefaultBotRepo
			}
		}
	}
	return meta, sidecarDir, ok
}

// ShouldAutoCheckBot reports whether startup background bot checking should run.
func ShouldAutoCheckBot(root string, cooldown time.Duration) bool {
	_, sidecarDir, ok := LoadInstalledBotVersion(root)
	if !ok {
		return true
	}
	if cooldown <= 0 {
		cooldown = 6 * time.Hour
	}
	st, err := os.Stat(filepath.Join(sidecarDir, ".last_bot_check"))
	if err != nil {
		return true
	}
	return time.Since(st.ModTime()) >= cooldown
}

// CheckLatestBotRelease queries GitHub Releases for the latest EDOPBot release using ETag caching.
func CheckLatestBotRelease(ctx context.Context, root string, opts BotUpdateOptions) (BotCheckResult, error) {
	installed, sidecarDir, installedOK := LoadInstalledBotVersion(root)
	res := BotCheckResult{
		Installed:   installed,
		InstalledOK: installedOK,
		SidecarDir:  sidecarDir,
	}

	apiURL := strings.TrimSpace(opts.ReleaseAPIURL)
	if apiURL == "" {
		apiURL = DefaultBotLatestReleaseAPI
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	etagPath := filepath.Join(sidecarDir, ".latest_release.etag")
	cachePath := filepath.Join(sidecarDir, ".latest_release_cache.json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "EDOProMod-BotUpdater/1.0")

	if !opts.ForceReinstall && nonEmptyFile(cachePath) {
		if rawEtag, err := os.ReadFile(etagPath); err == nil {
			if tag := strings.TrimSpace(string(rawEtag)); tag != "" {
				req.Header.Set("If-None-Match", tag)
			}
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()

	var rel BotReleaseInfo
	switch resp.StatusCode {
	case http.StatusNotModified:
		res.NotModified = true
		raw, err := os.ReadFile(cachePath)
		if err != nil {
			return res, fmt.Errorf("cached release metadata unreadable: %w", err)
		}
		if err := json.Unmarshal(raw, &rel); err != nil {
			return res, fmt.Errorf("cached release metadata invalid: %w", err)
		}
	case http.StatusOK:
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return res, err
		}
		if err := json.Unmarshal(body, &rel); err != nil {
			return res, fmt.Errorf("parse edopbot release JSON: %w", err)
		}
		if rel.TagName == "" {
			return res, fmt.Errorf("edopbot release missing tag_name")
		}
		_ = os.MkdirAll(sidecarDir, 0o755)
		_ = os.WriteFile(cachePath, body, 0o644)
		if etag := strings.TrimSpace(resp.Header.Get("ETag")); etag != "" {
			_ = os.WriteFile(etagPath, []byte(etag+"\n"), 0o644)
		}
	default:
		return res, fmt.Errorf("GitHub release check failed (HTTP %d)", resp.StatusCode)
	}

	_ = os.MkdirAll(sidecarDir, 0o755)
	_ = os.WriteFile(filepath.Join(sidecarDir, ".last_bot_check"), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)

	res.Latest = &rel
	res.UpdateAvailable = !installedOK || installed.Version == "" || CompareSemver(rel.TagName, installed.Version) > 0
	return res, nil
}

// UpdateBotToLatest downloads, verifies (SHA-256), and atomically installs the latest EDOPBot sidecars
// directly from https://github.com/rikimtasu/edopbot without changing the main EDOProMod application.
func UpdateBotToLatest(ctx context.Context, root string, opts BotUpdateOptions) (BotUpdateResult, error) {
	progress := func(msg string) {
		if opts.OnProgress != nil {
			opts.OnProgress(msg)
		}
	}

	installed, sidecarDir, installedOK := LoadInstalledBotVersion(root)
	if !opts.IgnoreCooldown && !opts.ForceReinstall && !ShouldAutoCheckBot(root, opts.Cooldown) {
		return BotUpdateResult{
			Skipped:         true,
			PreviousVersion: installed.Version,
			CurrentVersion:  installed.Version,
			SidecarDir:      sidecarDir,
		}, nil
	}

	progress("Checking latest EDOPBot release...")
	chk, err := CheckLatestBotRelease(ctx, root, opts)
	if err != nil {
		return BotUpdateResult{
			PreviousVersion: installed.Version,
			CurrentVersion:  installed.Version,
			SidecarDir:      sidecarDir,
		}, err
	}

	out := BotUpdateResult{
		PreviousVersion: chk.Installed.Version,
		CurrentVersion:  chk.Installed.Version,
		SidecarDir:      chk.SidecarDir,
		Release:         chk.Latest,
	}

	if chk.Latest == nil {
		return out, fmt.Errorf("no EDOPBot release found")
	}
	if !opts.ForceReinstall && !chk.UpdateAvailable {
		out.Skipped = true
		return out, nil
	}

	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	zipAsset, shaAsset := SelectPlatformBotAsset(chk.Latest.Assets, goos, goarch)
	if zipAsset == nil {
		return out, fmt.Errorf("release %s has no prebuilt archive for %s/%s", chk.Latest.TagName, goos, goarch)
	}

	dlClient := opts.Client
	if dlClient == nil {
		dlClient = &http.Client{Timeout: 5 * time.Minute}
	}

	// Resolve expected SHA-256 from GitHub release asset digest or .sha256 sidecar file.
	expectedSHA := parseSHA256Digest(zipAsset.Digest)
	if expectedSHA == "" && shaAsset != nil && shaAsset.BrowserDownloadURL != "" {
		fetched, serr := fetchExpectedSHA256(ctx, dlClient, shaAsset.BrowserDownloadURL)
		if serr != nil {
			return out, fmt.Errorf("fetch release checksum (%s): %w", shaAsset.Name, serr)
		}
		expectedSHA = fetched
	}

	if err := os.MkdirAll(chk.SidecarDir, 0o755); err != nil {
		return out, err
	}

	tmpZip, err := os.CreateTemp(chk.SidecarDir, ".edopbot-update-*.zip")
	if err != nil {
		return out, err
	}
	tmpZipPath := tmpZip.Name()
	defer os.Remove(tmpZipPath)

	progress(fmt.Sprintf("Downloading EDOPBot %s...", chk.Latest.TagName))
	actualSHA, err := downloadWithProgressAndSHA256(ctx, dlClient, zipAsset.BrowserDownloadURL, tmpZip, zipAsset.Size, func(done, total int64) {
		if total > 0 {
			progress(fmt.Sprintf("Downloading EDOPBot %s (%.1f / %.1f MB)...",
				chk.Latest.TagName, float64(done)/(1024*1024), float64(total)/(1024*1024)))
		} else {
			progress(fmt.Sprintf("Downloading EDOPBot %s (%.1f MB)...",
				chk.Latest.TagName, float64(done)/(1024*1024)))
		}
	})
	_ = tmpZip.Close()
	if err != nil {
		return out, fmt.Errorf("download %s: %w", zipAsset.Name, err)
	}

	if expectedSHA != "" && !strings.EqualFold(actualSHA, expectedSHA) {
		// Invalidate cached release metadata/ETag so the next retry fetches fresh asset digests.
		_ = os.Remove(filepath.Join(chk.SidecarDir, ".latest_release.etag"))
		_ = os.Remove(filepath.Join(chk.SidecarDir, ".latest_release_cache.json"))
		return out, fmt.Errorf("SHA-256 verification failed for %s (got %s, expected %s)", zipAsset.Name, actualSHA, expectedSHA)
	}

	progress(fmt.Sprintf("Installing EDOPBot %s...", chk.Latest.TagName))
	filesUpdated, err := installBotFromZip(tmpZipPath, root, chk.SidecarDir, goos)
	if err != nil {
		return out, fmt.Errorf("install EDOPBot %s: %w", chk.Latest.TagName, err)
	}

	meta := BotVersionMeta{
		Version:     chk.Latest.TagName,
		Repo:        DefaultBotRepo,
		PublishedAt: chk.Latest.PublishedAt,
		AssetName:   zipAsset.Name,
		SHA256:      actualSHA,
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	if metaBytes, merr := json.MarshalIndent(meta, "", "  "); merr == nil {
		_ = writeFileAtomic(filepath.Join(chk.SidecarDir, "version.json"), append(metaBytes, '\n'), 0o644)
	}

	out.Updated = true
	out.CurrentVersion = chk.Latest.TagName
	out.FilesUpdated = filesUpdated
	if !installedOK && out.PreviousVersion == "" {
		out.PreviousVersion = "none"
	}
	return out, nil
}

// SelectPlatformBotAsset finds the best .zip archive and optional .sha256 sidecar for goos/goarch.
func SelectPlatformBotAsset(assets []BotReleaseAsset, goos, goarch string) (*BotReleaseAsset, *BotReleaseAsset) {
	osAliases := []string{strings.ToLower(goos)}
	if strings.EqualFold(goos, "windows") {
		osAliases = append(osAliases, "win")
	} else if strings.EqualFold(goos, "darwin") {
		osAliases = append(osAliases, "macos", "osx")
	}

	archAliases := []string{strings.ToLower(goarch)}
	switch strings.ToLower(goarch) {
	case "amd64":
		archAliases = append(archAliases, "x86_64", "x64")
	case "arm64":
		archAliases = append(archAliases, "aarch64")
	}

	containsAny := func(s string, subs []string) bool {
		for _, sub := range subs {
			if sub != "" && strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}

	var bestZip *BotReleaseAsset
	for i := range assets {
		a := &assets[i]
		low := strings.ToLower(a.Name)
		if !strings.HasSuffix(low, ".zip") {
			continue
		}
		if containsAny(low, osAliases) && containsAny(low, archAliases) {
			bestZip = a
			break
		}
	}
	if bestZip == nil {
		return nil, nil
	}

	var shaAsset *BotReleaseAsset
	wantSHA := strings.ToLower(bestZip.Name + ".sha256")
	for i := range assets {
		a := &assets[i]
		if strings.ToLower(a.Name) == wantSHA {
			shaAsset = a
			break
		}
	}
	return bestZip, shaAsset
}

// CompareSemver compares two semantic version tags (e.g. "v1.8.0" vs "v1.7.2" or "v1.10.0").
// Returns 1 if a > b, -1 if a < b, and 0 if equal.
func CompareSemver(a, b string) int {
	pa, preA := parseSemver(a)
	pb, preB := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	if preA == preB {
		return 0
	}
	// Release without prerelease suffix sorts higher than prerelease (e.g. 1.8.0 > 1.8.0-rc1).
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	if preA > preB {
		return 1
	}
	return -1
}

func parseSemver(raw string) ([3]int, string) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if plus := strings.IndexByte(s, '+'); plus >= 0 {
		s = s[:plus]
	}
	var pre string
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		pre = s[dash+1:]
		s = s[:dash]
	}
	var nums [3]int
	parts := strings.Split(s, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil && n >= 0 {
			nums[i] = n
		}
	}
	return nums, pre
}

func parseSHA256Digest(digest string) string {
	d := strings.TrimSpace(digest)
	if strings.HasPrefix(strings.ToLower(d), "sha256:") {
		d = strings.TrimSpace(d[len("sha256:"):])
	}
	if len(d) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(d); err != nil {
		return ""
	}
	return strings.ToLower(d)
}

func fetchExpectedSHA256(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "EDOProMod-BotUpdater/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return "", fmt.Errorf("empty sha256 file")
	}
	sha := parseSHA256Digest(fields[0])
	if sha == "" {
		return "", fmt.Errorf("invalid sha256 format")
	}
	return sha, nil
}

func downloadWithProgressAndSHA256(
	ctx context.Context,
	client *http.Client,
	url string,
	dst io.Writer,
	expectedSize int64,
	onProgress func(done, total int64),
) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "EDOProMod-BotUpdater/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	total := expectedSize
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	hasher := sha256.New()
	mw := io.MultiWriter(dst, hasher)
	buf := make([]byte, 64*1024)
	var written int64
	lastReport := time.Now()

	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := mw.Write(buf[:n]); werr != nil {
				return "", werr
			}
			written += int64(n)
			if onProgress != nil && time.Since(lastReport) >= 150*time.Millisecond {
				onProgress(written, total)
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	if written == 0 {
		return "", fmt.Errorf("empty archive from %s", url)
	}
	if onProgress != nil {
		onProgress(written, total)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

type stagedBotFile struct {
	label   string
	tmpPath string
	dstPath string
	bakPath string
}

func installBotFromZip(zipPath, root, sidecarDir, goos string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	wantBins := make(map[string]bool)
	for _, b := range botBinaryNames(goos) {
		wantBins[strings.ToLower(b)] = true
	}

	if err := os.MkdirAll(sidecarDir, 0o755); err != nil {
		return nil, err
	}
	sidecarDataDir := filepath.Join(sidecarDir, "data")
	configDir := filepath.Join(root, "config")
	_ = os.MkdirAll(sidecarDataDir, 0o755)
	_ = os.MkdirAll(configDir, 0o755)

	var staged []stagedBotFile
	cleanupStaged := func() {
		for _, sf := range staged {
			_ = os.Remove(sf.tmpPath)
		}
	}

	foundBins := make(map[string]bool)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if strings.Contains(norm, "..") {
			continue
		}
		base := path.Base(norm)
		lowBase := strings.ToLower(base)

		// 1. Core sidecar executables: edopbot, deckopt, indexer
		if wantBins[lowBase] {
			dst := filepath.Join(sidecarDir, base)
			mode := os.FileMode(0o755)
			tmpPath, err := extractZipFileToTemp(f, sidecarDir, ".bot-new-"+base+"-*", mode)
			if err != nil {
				cleanupStaged()
				return nil, err
			}
			staged = append(staged, stagedBotFile{label: base, tmpPath: tmpPath, dstPath: dst})
			foundBins[lowBase] = true
			continue
		}

		// 2. Data JSON files (e.g. data/card_overrides.json, data/eval_weights.json,
		// data/replay_priors.json, data/search_config.json) loaded from config/ beside card_index.db.
		if isBotDataJSON(norm) {
			raw, err := readZipEntry(f)
			if err != nil {
				cleanupStaged()
				return nil, err
			}
			for _, dir := range []string{configDir, sidecarDataDir} {
				tmpPath, err := writeBytesToTemp(dir, ".bot-data-"+base+"-*", raw, 0o644)
				if err != nil {
					cleanupStaged()
					return nil, err
				}
				label := "data/" + base
				if dir == configDir {
					label = "config/" + base
				}
				staged = append(staged, stagedBotFile{
					label:   label,
					tmpPath: tmpPath,
					dstPath: filepath.Join(dir, base),
				})
			}
		}
	}

	// Ensure at least the primary edopbot binary was present in the archive.
	primaryBin := botBinaryNames(goos)[0]
	if !foundBins[strings.ToLower(primaryBin)] {
		cleanupStaged()
		return nil, fmt.Errorf("archive did not contain %s", primaryBin)
	}

	// Commit all staged files atomically with backup/rollback so a locked executable never leaves a half-install.
	var committed []stagedBotFile
	rollback := func() {
		for i := len(committed) - 1; i >= 0; i-- {
			sf := committed[i]
			_ = os.Remove(sf.dstPath)
			if sf.bakPath != "" {
				_ = os.Rename(sf.bakPath, sf.dstPath)
			}
		}
		cleanupStaged()
	}

	var updated []string
	for i := range staged {
		sf := &staged[i]
		if _, err := os.Stat(sf.dstPath); err == nil {
			bak := sf.dstPath + ".old"
			_ = os.Remove(bak)
			if err := os.Rename(sf.dstPath, bak); err != nil {
				rollback()
				return nil, fmt.Errorf("cannot replace %s (is a solo bot duel or Deck AI running?): %w", filepath.Base(sf.dstPath), err)
			}
			sf.bakPath = bak
		}
		if err := os.Rename(sf.tmpPath, sf.dstPath); err != nil {
			if sf.bakPath != "" {
				_ = os.Rename(sf.bakPath, sf.dstPath)
			}
			rollback()
			return nil, fmt.Errorf("install %s: %w", filepath.Base(sf.dstPath), err)
		}
		committed = append(committed, *sf)
		updated = append(updated, sf.label)
	}

	// Clean up backups after every file committed cleanly.
	for _, sf := range committed {
		if sf.bakPath != "" {
			_ = os.Remove(sf.bakPath)
		}
	}

	return updated, nil
}

func isBotDataJSON(normZipPath string) bool {
	low := strings.ToLower(normZipPath)
	if !strings.HasSuffix(low, ".json") {
		return false
	}
	return strings.HasPrefix(low, "data/") || strings.Contains(low, "/data/")
}

func extractZipFileToTemp(f *zip.File, dir, pattern string, perm os.FileMode) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, rc); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func readZipEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 32<<20))
}

func writeBytesToTemp(dir, pattern string, data []byte, perm os.FileMode) (string, error) {
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmpPath, err := writeBytesToTemp(filepath.Dir(dst), ".atomic-*", data, perm)
	if err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
