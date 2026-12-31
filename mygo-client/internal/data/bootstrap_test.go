package data

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBootstrapRuntimeAssetsAndEtagCaching(t *testing.T) {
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
		case r.URL.Path == "/ygopro/cards.cdb":
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-ygopro-en"))
		case r.URL.Path == "/ygopro/strings.conf":
			_, _ = w.Write([]byte("!system 1 Normal Summon\n!setname 0x1ca Yummy\n"))
		case r.URL.Path == "/ygopro/lflist.conf":
			_, _ = w.Write([]byte("![2027.01 OCG]\n89631139 3\n"))
		case r.URL.Path == "/ja/cards.cdb":
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-ja"))
		case r.URL.Path == "/zh/cards.cdb":
			_, _ = w.Write([]byte("SQLite format 3\x00dummy-zh"))
		case r.URL.Path == "/zh/strings.conf":
			_, _ = w.Write([]byte("!system 1 通常召唤\n"))
		case strings.HasPrefix(r.URL.Path, "/sound/"):
			_, _ = w.Write([]byte("RIFFdummy-wav-" + r.URL.Path))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	defaults := DefaultBootstrapSources()
	if !strings.Contains(defaults.YGOProCDBURL, "mycard/ygopro-database") || !strings.Contains(defaults.YGOProLFListURL, "Fluorohydride/ygopro") {
		t.Fatalf("unexpected default bootstrap sources: %+v", defaults)
	}

	root := t.TempDir()
	if !NeedsInitialBootstrap(root) {
		t.Fatal("empty root must report NeedsInitialBootstrap == true")
	}

	src := BootstrapSources{
		YGOProCDBURL:      srv.URL + "/ygopro/cards.cdb",
		YGOProStringsURL:  srv.URL + "/ygopro/strings.conf",
		YGOProLFListURL:   srv.URL + "/ygopro/lflist.conf",
		YGOProSoundBase:   srv.URL + "/sound/",
		JapaneseCDBURL:    srv.URL + "/ja/cards.cdb",
		ChineseCDBURL:     srv.URL + "/zh/cards.cdb",
		ChineseStringsURL: srv.URL + "/zh/strings.conf",
	}

	var dbReady, extrasReady, audioReady atomic.Bool
	res := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Force:         true,
		Client:        srv.Client(),
		Sources:       src,
		OnDBReady:     func() { dbReady.Store(true) },
		OnExtrasReady: func() { extrasReady.Store(true) },
		OnAudioReady:  func() { audioReady.Store(true) },
	})
	if res.Failed != 0 {
		t.Fatalf("first bootstrap had %d failures (first=%v)", res.Failed, res.FirstErr)
	}
	if res.Downloaded == 0 {
		t.Fatal("expected downloaded assets on first bootstrap")
	}
	if !dbReady.Load() || !extrasReady.Load() || !audioReady.Load() {
		t.Fatalf("expected all stage callbacks: db=%v extras=%v audio=%v", dbReady.Load(), extrasReady.Load(), audioReady.Load())
	}
	if NeedsInitialBootstrap(root) {
		t.Fatal("NeedsInitialBootstrap should be false after first bootstrap")
	}

	for _, rel := range []string{
		"profiles/ygopro/cards.cdb",
		"profiles/ygopro/config/strings.conf",
		"profiles/ygopro/lflist.conf",
		"config/strings.conf",
		"config/languages/ja/cards.cdb",
		"config/languages/zh-CN/cards.cdb",
		"config/languages/zh-CN/strings.conf",
		"sound/summon.wav",
		"config/.last_sync",
	} {
		if !nonEmptyFile(filepath.Join(root, filepath.FromSlash(rel))) {
			t.Errorf("expected bootstrapped file %s to exist and be non-empty", rel)
		}
	}

	// Second pass with cooldown should skip without hitting the server.
	res2 := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Cooldown: time.Hour,
		Client:   srv.Client(),
		Sources:  src,
	})
	if !res2.Skipped {
		t.Fatal("expected second bootstrap within cooldown to be skipped")
	}

	// Forced pass should hit ETag 304 and download nothing new.
	res3 := BootstrapRuntimeAssets(context.Background(), root, BootstrapOptions{
		Force:   true,
		Client:  srv.Client(),
		Sources: src,
	})
	if res3.Failed != 0 {
		t.Fatalf("forced re-sync had %d failures (first=%v)", res3.Failed, res3.FirstErr)
	}
	if res3.Downloaded != 0 {
		t.Fatalf("expected 0 downloads on ETag 304 pass, got %d", res3.Downloaded)
	}
	if etagHits.Load() < 5 {
		t.Fatalf("expected at least 5 ETag 304 hits, got %d", etagHits.Load())
	}
}
