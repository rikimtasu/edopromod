package duel

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type profileTransport func(string) []byte

func (f profileTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b := f(r.URL.String())
	if b == nil {
		return nil, fmt.Errorf("unexpected download %s", r.URL)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func TestProfileChecksMasterAndRequiresArtifactDigest(t *testing.T) {
	dir := t.TempDir()
	revision := strings.Repeat("a", 40)
	source := profileSource{dir: dir, ctx: t.Context()}
	requested := false
	source.client = &http.Client{Transport: profileTransport(func(url string) []byte {
		switch url {
		case coreAPI + "workflows/build.yml/runs?branch=master&event=push&status=success&per_page=1":
			return fmt.Appendf(nil, `{"workflow_runs":[{"id":123,"head_sha":"%s","head_branch":"master","event":"push","conclusion":"success"}]}`, revision)
		case coreAPI + "runs/123/artifacts":
			return []byte(`{"artifacts":[{"id":7,"name":"ocgcore-windows","digest":"sha256:bad"}]}`)
		case "https://nightly.link/Fluorohydride/ygopro-core/actions/artifacts/7.zip":
			requested = true
			return []byte("unexpected archive")
		}
		return nil
	})}
	dll := filepath.Join(dir, profileDLL)
	if err := os.WriteFile(dll, []byte("installed"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := source.stageCore(); err == nil || !strings.Contains(err.Error(), "checksum") || !requested {
		t.Fatalf("checksum: %v", err)
	}
	if !currentRevision(dll, "installed") {
		t.Fatal("failed update changed installed core")
	}
	if err := os.WriteFile(filepath.Join(dir, "core.revision"), []byte(revision), 0644); err != nil {
		t.Fatal(err)
	}
	requested = false
	if err := source.stageCore(); err != nil || requested {
		t.Fatalf("re-downloaded unchanged core: %v", err)
	}
}

func TestProfileScriptUpdateRejectsIncompleteAndEscapingFiles(t *testing.T) {
	for _, tc := range []struct {
		extra string
		valid bool
	}{{"c33396948.lua", true}, {"irrelevant.lua", false}, {"../escape.lua", false}} {
		dir := t.TempDir()
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, name := range []string{"constant.lua", "utility.lua", "procedure.lua", tc.extra} {
			w, err := z.Create("ygopro-scripts-master/" + name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte("-- fixture")); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		rev := strings.Repeat("b", 40)
		client := &http.Client{Transport: profileTransport(func(url string) []byte {
			switch url {
			case scriptHead:
				return fmt.Appendf(nil, `{"sha":"%s"}`, rev)
			case scriptArchive + rev:
				return b.Bytes()
			}
			return nil
		})}
		source := profileSource{t.Context(), client, dir}
		err := source.stageScripts()
		if (err == nil) != tc.valid || validScriptTree(filepath.Join(dir, "script.pending")) != tc.valid {
			t.Fatalf("%q: %v", tc.extra, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "escape.lua")); !os.IsNotExist(err) {
			t.Fatal("script escaped staged directory")
		}
	}
}

func TestFluorohydrideScriptSyncIsIndependent(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "profiles", "ygopro")
	ignis := filepath.Join(root, "script", "constant.lua")
	if err := os.MkdirAll(filepath.Dir(ignis), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ignis, []byte("EDOPro"), 0644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"constant.lua", "utility.lua", "procedure.lua", "c33396948.lua"} {
		w, err := z.Create("ygopro-scripts-master/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("-- YGOPro")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var downloads, coreChecks int
	rev := strings.Repeat("a", 40)
	client := &http.Client{Transport: profileTransport(func(url string) []byte {
		switch url {
		case scriptHead:
			return fmt.Appendf(nil, `{"sha":"%s"}`, rev)
		case scriptArchive + rev:
			downloads++
			return buf.Bytes()
		default:
			coreChecks++
			return nil // Core checks are unavailable, scripts should still update.
		}
	})}
	// Simulate a profile already in use, then restart with network checks off.
	ygoCoreMu.Lock()
	prev := ygoCoreInst
	ygoCoreInst = &YGOProCore{}
	ygoCoreMu.Unlock()
	t.Cleanup(func() {
		ygoCoreMu.Lock()
		ygoCoreInst = prev
		ygoCoreMu.Unlock()
	})
	status, err := SyncFluorohydrideScripts(t.Context(), root, client)
	if err != nil || !strings.Contains(status, "restart") || coreChecks != 0 || downloads != 1 {
		t.Fatalf("manual sync: %q, %v, core checks=%d, downloads=%d", status, err, coreChecks, downloads)
	}
	ygoCoreMu.Lock()
	ygoCoreInst = nil
	ygoCoreMu.Unlock()
	if err := ApplyPendingFluorohydride(root); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(profile, "script", ".revision")
	if !currentRevision(marker, rev) {
		t.Fatal("manual update did not activate offline")
	}
	if _, err := SyncFluorohydrideScripts(t.Context(), root, client); err != nil || downloads != 1 || coreChecks != 0 {
		t.Fatalf("unchanged manual sync: %v, downloads=%d, core checks=%d", err, downloads, coreChecks)
	}
	rev = strings.Repeat("b", 40)
	status, err = SyncFluorohydride(t.Context(), root, client)
	if err == nil || !strings.Contains(err.Error(), "core:") || !strings.Contains(status, "scripts up to date") || !currentRevision(marker, rev) {
		t.Fatalf("automatic sync with unavailable core: %q, %v", status, err)
	}
	if readFileTrim(ignis) != "EDOPro" || readFileTrim(filepath.Join(profile, "script", "constant.lua")) != "-- YGOPro" {
		t.Fatal("script trees were mixed")
	}
}

func TestApplyProfileSwapAndBackup(t *testing.T) {
	dir := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	installScripts := func(target, marker string) {
		for _, name := range []string{"constant.lua", "utility.lua", "procedure.lua", "c33396948.lua"} {
			write(filepath.Join(target, name), marker)
		}
	}
	installScripts(filepath.Join(dir, "script"), "bundled")
	rev1, rev2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	write(filepath.Join(dir, "core.pending", profileDLL), "core-1")
	write(filepath.Join(dir, "core.pending", "revision"), rev1)
	installScripts(filepath.Join(dir, "script.pending"), "update-1")
	write(filepath.Join(dir, "script.pending", ".revision"), rev1)
	if err := applyCoreFiles(dir); err != nil {
		t.Fatal(err)
	}
	if err := applyScriptFiles(dir); err != nil {
		t.Fatal(err)
	}
	if got := read(filepath.Join(dir, profileDLL)); got != "core-1" {
		t.Fatalf("core not installed: %q", got)
	}
	if got := read(filepath.Join(dir, "core.revision")); got != rev1 {
		t.Fatalf("core.revision = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "core.pending")); !os.IsNotExist(err) {
		t.Fatal("core.pending was not removed")
	}
	if got := read(filepath.Join(dir, "script", "constant.lua")); got != "update-1" {
		t.Fatalf("scripts not installed: %q", got)
	}
	if got := read(filepath.Join(dir, "script", ".revision")); got != rev1 {
		t.Fatalf("script revision = %q", got)
	}
	if got := read(filepath.Join(dir, "script.before-sync", "constant.lua")); got != "bundled" {
		t.Fatalf("original scripts not preserved: %q", got)
	}

	installScripts(filepath.Join(dir, "script.pending"), "update-2")
	write(filepath.Join(dir, "script.pending", ".revision"), rev2)
	if err := applyScriptFiles(dir); err != nil {
		t.Fatal(err)
	}
	if got := read(filepath.Join(dir, "script", "constant.lua")); got != "update-2" {
		t.Fatalf("second scripts update not installed: %q", got)
	}
	if got := read(filepath.Join(dir, "script.before-sync", "constant.lua")); got != "bundled" {
		t.Fatalf("original backup changed unexpectedly: %q", got)
	}
	if got := read(filepath.Join(dir, "script.previous", "constant.lua")); got != "update-1" {
		t.Fatalf("previous managed scripts not kept: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "script.pending")); !os.IsNotExist(err) {
		t.Fatal("script.pending was not consumed")
	}
}

func TestSyncFluorohydrideDownloadsIntoFreshProfile(t *testing.T) {
	if os.Getenv("EDOPROMOD_TEST_LIVE_SYNC") != "1" {
		t.Skip("set EDOPROMOD_TEST_LIVE_SYNC=1 to exercise GitHub downloads")
	}
	root := t.TempDir()
	status, err := SyncFluorohydride(t.Context(), root, nil)
	if err != nil {
		t.Fatalf("sync failed: %v (%s)", err, status)
	}
	profile := filepath.Join(root, "profiles", "ygopro")
	if err := checkCoreExports(filepath.Join(profile, profileDLL)); err != nil {
		t.Fatalf("downloaded DLL invalid: %v", err)
	}
	if !validScriptTree(filepath.Join(profile, "script")) || !validRevision(readFileTrim(filepath.Join(profile, "core.revision"))) || !validRevision(readFileTrim(filepath.Join(profile, "script", ".revision"))) {
		t.Fatalf("profile incomplete after sync: %s", status)
	}
	if _, err := os.Stat(filepath.Join(profile, "script.pending")); !os.IsNotExist(err) {
		t.Fatal("script.pending was not applied")
	}
}

func readFileTrim(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func TestCheckCoreExportsDoesNotLockStagedDLL(t *testing.T) {
	installed := "../../../build/gframe/profiles/ygopro/" + profileDLL
	if _, err := os.Stat(installed); err != nil {
		t.Skip("build the Fluorohydride profile to test the PE export validator")
	}
	dir := t.TempDir()
	stage := filepath.Join(dir, "core-download-test")
	if err := os.Mkdir(stage, 0755); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(stage, profileDLL)
	if err := os.WriteFile(path, body, 0644); err != nil {
		t.Fatal(err)
	}
	if err := checkCoreExports(path); err != nil {
		t.Fatalf("built Fluorohydride DLL rejected: %v", err)
	}
	// The updater renames its staging directory after validating the DLL.
	if err := os.Rename(stage, filepath.Join(dir, "core.pending")); err != nil {
		t.Fatalf("validator left the staged DLL locked: %v", err)
	}
	bad := filepath.Join(dir, "bad.dll")
	if err := os.WriteFile(bad, body[:min(4096, len(body))], 0644); err != nil {
		t.Fatal(err)
	}
	if err := checkCoreExports(bad); err == nil {
		t.Fatal("truncated DLL was accepted")
	}
}
