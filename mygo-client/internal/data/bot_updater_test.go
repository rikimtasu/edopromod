package data

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makeBotReleaseZip(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for rel, content := range files {
		w, err := zw.Create(rel)
		if err != nil {
			t.Fatalf("zip create %s: %v", rel, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", rel, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.8.0", "v1.7.2", 1},
		{"v1.10.0", "v1.8.0", 1},
		{"v1.8.0", "1.8.0", 0},
		{"v1.7.2", "v1.8.0", -1},
		{"v2.0.0", "v1.99.99", 1},
		{"v1.8.0", "v1.8.0-rc1", 1},
		{"v1.8.0-rc1", "v1.8.0", -1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestBundledBotVersionWithBOM(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sidecars", "edopbot")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range botBinaryNames("") {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "version.json"), []byte("\ufeff"+`{"version":"v1.13.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if info, _, ok := LoadInstalledBotVersion(root); !ok || info.Version != "v1.13.0" {
		t.Fatalf("version read as %+v", info)
	}
}

func TestSelectPlatformBotAsset(t *testing.T) {
	assets := []BotReleaseAsset{
		{Name: "edopbot-v1.8.0-windows-amd64.zip", BrowserDownloadURL: "https://example/win.zip"},
		{Name: "edopbot-v1.8.0-windows-amd64.zip.sha256", BrowserDownloadURL: "https://example/win.zip.sha256"},
		{Name: "edopbot-v1.8.0-linux-amd64.zip", BrowserDownloadURL: "https://example/linux.zip"},
	}
	z, s := SelectPlatformBotAsset(assets, "windows", "amd64")
	if z == nil || z.Name != "edopbot-v1.8.0-windows-amd64.zip" {
		t.Fatalf("expected windows zip asset, got %+v", z)
	}
	if s == nil || s.Name != "edopbot-v1.8.0-windows-amd64.zip.sha256" {
		t.Fatalf("expected windows sha256 asset, got %+v", s)
	}
	if z2, _ := SelectPlatformBotAsset(assets, "darwin", "arm64"); z2 != nil {
		t.Fatalf("expected nil for unavailable platform, got %+v", z2)
	}
}

func TestUpdateBotToLatestInstallUpgradeAndVerify(t *testing.T) {
	zipV17, shaV17 := makeBotReleaseZip(t, map[string]string{
		"edopbot.exe":              "edopbot-binary-v1.7.2",
		"deckopt.exe":              "deckopt-binary-v1.7.2",
		"indexer.exe":              "indexer-binary-v1.7.2",
		"edopgui.exe":              "should-not-be-extracted",
		"data/card_overrides.json": `{"version":1,"cards":{"1":{"name":"v17"}}}`,
	})
	zipV18, shaV18 := makeBotReleaseZip(t, map[string]string{
		"edopbot.exe":              "edopbot-binary-v1.8.0",
		"deckopt.exe":              "deckopt-binary-v1.8.0",
		"indexer.exe":              "indexer-binary-v1.8.0",
		"data/card_overrides.json": `{"version":1,"cards":{"1":{"name":"v18"}}}`,
	})

	var currentTag atomic.Value
	currentTag.Store("v1.7.2")
	var apiHits, etag304Hits, zipDownloads atomic.Int64
	var corruptSHA atomic.Bool

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tag := currentTag.Load().(string)
		zipBytes, zipSHA := zipV17, shaV17
		if tag == "v1.8.0" {
			zipBytes, zipSHA = zipV18, shaV18
		}
		assetName := "edopbot-" + tag + "-windows-amd64.zip"

		switch r.URL.Path {
		case "/releases/latest":
			apiHits.Add(1)
			etag := `"rel-` + tag + `"`
			if r.Header.Get("If-None-Match") == etag {
				etag304Hits.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			digest := "sha256:" + zipSHA
			if corruptSHA.Load() {
				digest = "sha256:" + strings.Repeat("0", 64)
			}
			rel := BotReleaseInfo{
				TagName:     tag,
				Name:        "EDOPBot " + tag,
				PublishedAt: "2026-12-21T03:13:21Z",
				Assets: []BotReleaseAsset{
					{
						Name:               assetName,
						BrowserDownloadURL: srv.URL + "/download/" + assetName,
						Size:               int64(len(zipBytes)),
						Digest:             digest,
					},
					{
						Name:               assetName + ".sha256",
						BrowserDownloadURL: srv.URL + "/download/" + assetName + ".sha256",
					},
				},
			}
			_ = json.NewEncoder(w).Encode(rel)
		case "/download/" + assetName:
			zipDownloads.Add(1)
			_, _ = w.Write(zipBytes)
		case "/download/" + assetName + ".sha256":
			_, _ = w.Write([]byte(zipSHA + "  " + assetName + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	opts := BotUpdateOptions{
		ReleaseAPIURL: srv.URL + "/releases/latest",
		GOOS:          "windows",
		GOARCH:        "amd64",
		Client:        srv.Client(),
	}

	// 1. Fresh install downloads v1.7.2 and extracts only sidecar binaries + data JSON.
	res, err := UpdateBotToLatest(context.Background(), root, opts)
	if err != nil {
		t.Fatalf("initial bot update failed: %v", err)
	}
	if !res.Updated || res.CurrentVersion != "v1.7.2" {
		t.Fatalf("unexpected initial update result: %+v", res)
	}
	sidecarDir := filepath.Join(root, "sidecars", "edopbot")
	if got, _ := os.ReadFile(filepath.Join(sidecarDir, "edopbot.exe")); string(got) != "edopbot-binary-v1.7.2" {
		t.Fatalf("unexpected edopbot.exe content: %q", string(got))
	}
	if _, err := os.Stat(filepath.Join(sidecarDir, "edopgui.exe")); err == nil {
		t.Fatalf("edopgui.exe should not be extracted into sidecars")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "config", "card_overrides.json")); !strings.Contains(string(got), "v17") {
		t.Fatalf("expected config/card_overrides.json from v1.7.2, got %q", string(got))
	}

	// 2. Check within cooldown skips immediately; CheckLatestBotRelease with ETag hits 304.
	resSkip, err := UpdateBotToLatest(context.Background(), root, BotUpdateOptions{
		ReleaseAPIURL: opts.ReleaseAPIURL,
		GOOS:          "windows",
		GOARCH:        "amd64",
		Cooldown:      6 * time.Hour,
		Client:        srv.Client(),
	})
	if err != nil || !resSkip.Skipped {
		t.Fatalf("expected cooldown skip, got res=%+v err=%v", resSkip, err)
	}
	chk304, err := CheckLatestBotRelease(context.Background(), root, opts)
	if err != nil || !chk304.NotModified || chk304.UpdateAvailable {
		t.Fatalf("expected 304 Not Modified and no update available, got chk=%+v err=%v", chk304, err)
	}
	if etag304Hits.Load() != 1 {
		t.Fatalf("expected 1 ETag 304 hit, got %d", etag304Hits.Load())
	}

	// 3. Upstream publishes v1.8.0 with a corrupted digest -> must fail SHA-256 check and preserve v1.7.2!
	currentTag.Store("v1.8.0")
	corruptSHA.Store(true)
	_, err = UpdateBotToLatest(context.Background(), root, BotUpdateOptions{
		ReleaseAPIURL:  opts.ReleaseAPIURL,
		GOOS:           "windows",
		GOARCH:         "amd64",
		IgnoreCooldown: true,
		Client:         srv.Client(),
	})
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 error on mismatch, got %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(sidecarDir, "edopbot.exe")); string(got) != "edopbot-binary-v1.7.2" {
		t.Fatalf("existing v1.7.2 binary should remain untouched after SHA mismatch, got %q", string(got))
	}

	// 4. Valid v1.8.0 digest -> atomically upgrades in place without touching main app.
	corruptSHA.Store(false)
	resUp, err := UpdateBotToLatest(context.Background(), root, BotUpdateOptions{
		ReleaseAPIURL:  opts.ReleaseAPIURL,
		GOOS:           "windows",
		GOARCH:         "amd64",
		IgnoreCooldown: true,
		Client:         srv.Client(),
	})
	if err != nil {
		t.Fatalf("upgrade to v1.8.0 failed: %v", err)
	}
	if !resUp.Updated || resUp.PreviousVersion != "v1.7.2" || resUp.CurrentVersion != "v1.8.0" {
		t.Fatalf("unexpected upgrade result: %+v", resUp)
	}
	if got, _ := os.ReadFile(filepath.Join(sidecarDir, "edopbot.exe")); string(got) != "edopbot-binary-v1.8.0" {
		t.Fatalf("expected upgraded v1.8.0 edopbot.exe, got %q", string(got))
	}
	if got, _ := os.ReadFile(filepath.Join(root, "config", "card_overrides.json")); !strings.Contains(string(got), "v18") {
		t.Fatalf("expected upgraded config/card_overrides.json, got %q", string(got))
	}
	meta, _, ok := LoadInstalledBotVersion(root)
	if !ok || meta.Version != "v1.8.0" {
		t.Fatalf("expected LoadInstalledBotVersion to report v1.8.0 (ok=true), got meta=%+v ok=%v", meta, ok)
	}

	// 5. Manual update check when already at latest v1.8.0 skips re-download cleanly.
	dlBefore := zipDownloads.Load()
	resUpToDate, err := UpdateBotToLatest(context.Background(), root, BotUpdateOptions{
		ReleaseAPIURL:  opts.ReleaseAPIURL,
		GOOS:           "windows",
		GOARCH:         "amd64",
		IgnoreCooldown: true,
		Client:         srv.Client(),
	})
	if err != nil || !resUpToDate.Skipped || resUpToDate.CurrentVersion != "v1.8.0" {
		t.Fatalf("expected manual check at latest version to skip download, got res=%+v err=%v", resUpToDate, err)
	}
	if zipDownloads.Load() != dlBefore {
		t.Fatalf("expected zero zip re-downloads when already up to date")
	}
}

func TestNeedsCardIndexRebuild(t *testing.T) {
	tmp := t.TempDir()
	idx := filepath.Join(tmp, "card_index_ygopro.db")
	cdb := filepath.Join(tmp, "cards.cdb")
	scrDir := filepath.Join(tmp, "script")
	if err := os.MkdirAll(scrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rev := filepath.Join(scrDir, ".revision")

	// Missing index requires rebuild.
	if !NeedsCardIndexRebuild(idx, cdb, scrDir) {
		t.Fatal("expected rebuild when index is missing")
	}

	// Undersized index requires rebuild.
	if err := os.WriteFile(idx, []byte("tiny"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !NeedsCardIndexRebuild(idx, cdb, scrDir) {
		t.Fatal("expected rebuild when index is tiny")
	}

	// Valid index newer than CDB and script revision does not need rebuild.
	oldTime := time.Now().Add(-2 * time.Hour)
	midTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()
	if err := os.WriteFile(cdb, make([]byte, 128), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rev, []byte("rev1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idx, make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(cdb, oldTime, oldTime)
	_ = os.Chtimes(rev, oldTime, oldTime)
	_ = os.Chtimes(idx, midTime, midTime)
	if NeedsCardIndexRebuild(idx, cdb, scrDir) {
		t.Fatal("expected up-to-date index not to rebuild")
	}

	// Updated CDB triggers rebuild.
	_ = os.Chtimes(cdb, newTime, newTime)
	if !NeedsCardIndexRebuild(idx, cdb, scrDir) {
		t.Fatal("expected newer CDB to trigger rebuild")
	}

	// Updated script revision triggers rebuild even when CDB is older.
	_ = os.Chtimes(cdb, oldTime, oldTime)
	_ = os.Chtimes(rev, newTime, newTime)
	if !NeedsCardIndexRebuild(idx, cdb, scrDir) {
		t.Fatal("expected newer script .revision to trigger rebuild")
	}

	// Updated indexer binary triggers rebuild even when CDB and scripts are older.
	indexer := filepath.Join(tmp, "indexer.exe")
	if err := os.WriteFile(indexer, make([]byte, 64), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(rev, oldTime, oldTime)
	_ = os.Chtimes(indexer, oldTime, oldTime)
	if NeedsCardIndexRebuildWithIndexer(idx, cdb, scrDir, indexer) {
		t.Fatal("expected up-to-date index with older indexer not to rebuild")
	}
	_ = os.Chtimes(indexer, newTime, newTime)
	if !NeedsCardIndexRebuildWithIndexer(idx, cdb, scrDir, indexer) {
		t.Fatal("expected newer indexer.exe to trigger rebuild")
	}
}
