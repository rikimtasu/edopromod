package data

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makeTestZip(t *testing.T, topDir string, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for rel, content := range files {
		w, err := zw.Create(topDir + "/" + rel)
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
	return buf.Bytes()
}

func TestBootstrapRuntimeAssetsAndEtagCaching(t *testing.T) {
	deltaZip := makeTestZip(t, "DeltaBagooska-master", map[string]string{
		"strings.conf":  "!system 500 Select card\n",
		"script/c1.lua": "-- delta script\n",
	})
	lflistZip := makeTestZip(t, "LFLists-master", map[string]string{
		"0TCG.lflist.conf": "![2026.01 TCG]\n89631139 3\n",
	})
	scriptsZip := makeTestZip(t, "CardScripts-master", map[string]string{
		"constant.lua": "TYPE_MONSTER = 0x1\n",
		"utility.lua":  "Auxiliary = {}\n",
	})
	puzzlesZip := makeTestZip(t, "Puzzles-master", map[string]string{
		"01-Basics/intro.lua": "-- puzzle\n",
	})

	var etagHits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		etag := `"v1-` + r.URL.Path + `"`
		if r.Header.Get("If-None-Match") == etag {
			etagHits.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		switch {
		case strings.HasPrefix(r.URL.Path, "/babel/"):
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-cdb"))
		case r.URL.Path == "/delta.zip":
			_, _ = w.Write(deltaZip)
		case r.URL.Path == "/lflists.zip":
			_, _ = w.Write(lflistZip)
		case r.URL.Path == "/scripts.zip":
			_, _ = w.Write(scriptsZip)
		case r.URL.Path == "/puzzles.zip":
			_, _ = w.Write(puzzlesZip)
		case r.URL.Path == "/ja/cards.cdb":
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-ja"))
		case r.URL.Path == "/ygopro/cards.cdb":
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-ygopro-en"))
		case r.URL.Path == "/ygopro/strings.conf":
			_, _ = w.Write([]byte("!system 1 Normal Summon\n!setname 0x1ca Yummy\n"))
		case strings.HasPrefix(r.URL.Path, "/dist/"):
			_, _ = w.Write([]byte("dummy-asset-" + r.URL.Path))
		case strings.HasPrefix(r.URL.Path, "/delta-raw/"):
			_, _ = w.Write([]byte(`{"mappings":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	defaults := DefaultBootstrapSources()
	if !strings.HasSuffix(defaults.YGOProCDBURL, "/locales/en-US/cards.cdb") {
		t.Fatalf("unexpected default YGOProCDBURL: %q", defaults.YGOProCDBURL)
	}
	if !strings.HasSuffix(defaults.YGOProStringsURL, "/locales/en-US/strings.conf") {
		t.Fatalf("unexpected default YGOProStringsURL: %q", defaults.YGOProStringsURL)
	}

	root := t.TempDir()
	if !NeedsInitialBootstrap(root) {
		t.Fatalf("expected empty dir to need initial bootstrap")
	}

	sources := BootstrapSources{
		IgnisDistBase:    srv.URL + "/dist/",
		BabelCDBBase:     srv.URL + "/babel/",
		DeltaBagooskaZip: srv.URL + "/delta.zip",
		LFListsZip:       srv.URL + "/lflists.zip",
		EDOProScriptsZip: srv.URL + "/scripts.zip",
		PuzzlesZip:       srv.URL + "/puzzles.zip",
		YGOProCDBURL:     srv.URL + "/ygopro/cards.cdb",
		YGOProStringsURL: srv.URL + "/ygopro/strings.conf",
		JapaneseCDBURL:   srv.URL + "/ja/cards.cdb",
		DeltaRawBase:     srv.URL + "/delta-raw/",
	}

	var dbReady, extrasReady, audioReady atomic.Bool
	res := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Client:        srv.Client(),
		Sources:       sources,
		OnDBReady:     func() { dbReady.Store(true) },
		OnExtrasReady: func() { extrasReady.Store(true) },
		OnAudioReady:  func() { audioReady.Store(true) },
	})
	if res.Skipped || res.Failed != 0 || res.Downloaded == 0 {
		t.Fatalf("unexpected initial bootstrap result: %+v", res)
	}
	if !dbReady.Load() || !extrasReady.Load() || !audioReady.Load() {
		t.Fatalf("expected all stage callbacks to fire (db=%v extras=%v audio=%v)", dbReady.Load(), extrasReady.Load(), audioReady.Load())
	}
	if NeedsInitialBootstrap(root) {
		t.Fatalf("expected NeedsInitialBootstrap to be false after successful bootstrap")
	}

	// Verify key files exist in expected runtime locations.
	mustExist := []string{
		"expansions/cards.cdb",
		"profiles/ygopro/cards.cdb",
		"profiles/ygopro/.cards.cdb.etag",
		"profiles/ygopro/config/strings.conf",
		"profiles/ygopro/config/.strings.conf.etag",
		"config/strings.conf",
		"config/mappings.json",
		"config/languages/ja/cards.cdb",
		"repositories/delta-bagooska/script/c1.lua",
		"repositories/lflists/0TCG.lflist.conf",
		"script/constant.lua",
		"puzzles/Canon collection/01-Basics/intro.lua",
		"sound/summon.wav",
		"sound/BGM/deck/Chad_Crouch_Bon_Journe.mp3",
		"deck/[Tactical-Try Deck] Eldlich the Conqueror.ydk",
	}
	for _, rel := range mustExist {
		if !nonEmptyFile(filepath.Join(root, filepath.FromSlash(rel))) {
			t.Fatalf("expected bootstrapped file to exist: %s", rel)
		}
	}

	// Second launch within cooldown should skip immediately.
	res2 := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Cooldown: 6 * time.Hour,
		Client:   srv.Client(),
		Sources:  sources,
	})
	if !res2.Skipped {
		t.Fatalf("expected second bootstrap within cooldown to be skipped, got %+v", res2)
	}

	// Forced re-sync should hit ETag 304 Not Modified with zero re-downloads.
	res3 := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Force:   true,
		Client:  srv.Client(),
		Sources: sources,
	})
	if res3.Skipped || res3.Failed != 0 || res3.Downloaded != 0 {
		t.Fatalf("expected forced ETag re-sync to get 304 for all assets, got %+v", res3)
	}
	if etagHits.Load() < 10 {
		t.Fatalf("expected >= 10 ETag 304 hits, got %d", etagHits.Load())
	}

	// Custom user BGM in a scene folder must never be overwritten or supplemented.
	customDir := filepath.Join(root, "sound", "BGM", "duel")
	_ = os.Remove(filepath.Join(customDir, "Chad_Crouch_Algorithms.mp3"))
	customTrack := filepath.Join(customDir, "my_custom_theme.ogg")
	if err := os.WriteFile(customTrack, []byte("custom-ogg"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Force:   true,
		Client:  srv.Client(),
		Sources: sources,
	})
	if nonEmptyFile(filepath.Join(customDir, "Chad_Crouch_Algorithms.mp3")) {
		t.Fatalf("bootstrap should not download default BGM when user custom track exists")
	}
}
