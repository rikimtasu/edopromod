package duel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	coreAPI       = "https://api.github.com/repos/Fluorohydride/ygopro-core/actions/"
	scriptHead    = "https://api.github.com/repos/Fluorohydride/ygopro-scripts/commits/master"
	scriptArchive = "https://codeload.github.com/Fluorohydride/ygopro-scripts/zip/"
	profileDLL    = "ocgcore_ygopro64.dll"
)

// A running core or hosted match must keep one consistent script tree. Check
// for updates off the UI thread, installing before first use or next launch.
var profileSync sync.Mutex

type profileSource struct {
	ctx    context.Context
	client *http.Client
	dir    string
}

func (s profileSource) get(url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "EDOProMod-Fluorohydride")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", req.URL.Host, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("download exceeds %d bytes", limit)
	}
	return b, nil
}

func (s profileSource) metadata(url string, dest any) error {
	b, err := s.get(url, 1<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dest)
}

func currentRevision(path, rev string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(b)) == rev
}

func validRevision(rev string) bool {
	_, err := hex.DecodeString(rev)
	return len(rev) == 40 && err == nil
}

func (s profileSource) stageCore() error {
	var runs struct {
		Runs []struct {
			ID                int64
			SHA               string `json:"head_sha"`
			Event, Conclusion string
			Branch            string `json:"head_branch"`
		} `json:"workflow_runs"`
	}
	if err := s.metadata(coreAPI+"workflows/build.yml/runs?branch=master&event=push&status=success&per_page=1", &runs); err != nil {
		return err
	}
	if len(runs.Runs) == 0 {
		return errors.New("no successful master build")
	}
	r := runs.Runs[0]
	if r.ID <= 0 || !validRevision(r.SHA) || r.Event != "push" || r.Branch != "master" || r.Conclusion != "success" {
		return errors.New("unexpected build metadata")
	}
	if stat, err := os.Stat(filepath.Join(s.dir, profileDLL)); err == nil && stat.Size() > 0 && currentRevision(filepath.Join(s.dir, "core.revision"), r.SHA) {
		return nil
	}
	if currentRevision(filepath.Join(s.dir, "core.pending", "revision"), r.SHA) {
		return nil
	}
	var artifacts struct {
		Artifacts []struct {
			ID           int64
			Name, Digest string
			Expired      bool
		}
	}
	if err := s.metadata(fmt.Sprintf("%sruns/%d/artifacts", coreAPI, r.ID), &artifacts); err != nil {
		return err
	}
	for _, a := range artifacts.Artifacts {
		if a.Expired || a.Name != "ocgcore-windows" || a.ID <= 0 {
			continue
		}
		// Public Actions downloads normally require a GitHub login. Trust only
		// the exact archive digest supplied by GitHub for the selected push.
		url := fmt.Sprintf("https://nightly.link/Fluorohydride/ygopro-core/actions/artifacts/%d.zip", a.ID)
		b, err := s.get(url, 32<<20)
		if err != nil {
			return err
		}
		if a.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(b)) {
			return errors.New("GitHub artifact checksum mismatch")
		}
		archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return err
		}
		f, err := archive.Open("x64/Release/ocgcore.dll")
		if err != nil {
			return err
		}
		defer f.Close()
		dll, err := io.ReadAll(io.LimitReader(f, 32<<20))
		if err != nil {
			return err
		}
		image, err := pe.NewFile(bytes.NewReader(dll))
		if err != nil || len(dll) >= 32<<20 || image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || image.Characteristics&pe.IMAGE_FILE_DLL == 0 {
			return errors.New("invalid Windows x64 core")
		}
		stage, err := os.MkdirTemp(s.dir, "core-download-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		path := filepath.Join(stage, profileDLL)
		if err = os.WriteFile(path, dll, 0644); err != nil {
			return err
		}
		if err = checkCoreExports(path); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(stage, "revision"), []byte(r.SHA), 0644); err != nil {
			return err
		}
		dest := filepath.Join(s.dir, "core.pending")
		_ = os.RemoveAll(dest)
		return os.Rename(stage, dest)
	}
	return errors.New("Windows build expired or unavailable")
}

func checkCoreExports(path string) error {
	f, err := pe.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || f.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		return errors.New("not a Windows x64 DLL")
	}
	oh, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || len(oh.DataDirectory) <= pe.IMAGE_DIRECTORY_ENTRY_EXPORT {
		return errors.New("DLL has no export directory")
	}
	dir := oh.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT]
	if dir.VirtualAddress == 0 || dir.Size < 40 {
		return errors.New("DLL has no export directory")
	}
	header, err := peDirectoryBytes(f, dir.VirtualAddress)
	if err != nil || len(header) < 40 {
		return errors.New("DLL has an invalid export directory")
	}
	count := binary.LittleEndian.Uint32(header[24:28])
	namesRVA := binary.LittleEndian.Uint32(header[32:36])
	if count == 0 || count > 1<<20 {
		return errors.New("DLL has an invalid export name table")
	}
	table, err := peDirectoryBytes(f, namesRVA)
	if err != nil || uint64(len(table)) < uint64(count)*4 {
		return errors.New("DLL has an invalid export name table")
	}
	exports := make(map[string]bool, count)
	for i := uint32(0); i < count; i++ {
		rva := binary.LittleEndian.Uint32(table[i*4:])
		raw, err := peDirectoryBytes(f, rva)
		if err != nil {
			continue
		}
		if end := bytes.IndexByte(raw, 0); end >= 0 {
			raw = raw[:end]
		}
		exports[string(raw)] = true
	}
	for _, name := range []string{"set_script_reader", "set_card_reader", "set_message_handler", "create_duel_v2", "start_duel", "end_duel", "set_player_info", "get_message", "get_log_message", "process", "new_card", "query_field_card", "set_responsei", "set_responseb", "preload_script"} {
		if !exports[name] {
			return fmt.Errorf("DLL is missing export %s", name)
		}
	}
	return nil
}

// peDirectoryBytes maps an RVA to raw file bytes without loading the DLL.
// Loading a staged DLL would lock its directory on Windows and block the rename.
func peDirectoryBytes(f *pe.File, rva uint32) ([]byte, error) {
	for _, sec := range f.Sections {
		size := sec.VirtualSize
		if sec.Size > size {
			size = sec.Size
		}
		if rva < sec.VirtualAddress || uint64(rva-sec.VirtualAddress) >= uint64(size) {
			continue
		}
		data, err := sec.Data()
		if err != nil {
			return nil, err
		}
		off := uint64(rva - sec.VirtualAddress)
		if off >= uint64(len(data)) {
			return nil, errors.New("RVA lies outside section data")
		}
		return data[off:], nil
	}
	return nil, errors.New("RVA does not map to a section")
}

func (s profileSource) stageScripts() error {
	var commit struct{ SHA string }
	if err := s.metadata(scriptHead, &commit); err != nil {
		return err
	}
	if !validRevision(commit.SHA) {
		return errors.New("invalid script revision")
	}
	installed := filepath.Join(s.dir, "script")
	if validScriptTree(installed) && currentRevision(filepath.Join(installed, ".revision"), commit.SHA) {
		return nil
	}
	pending := filepath.Join(s.dir, "script.pending")
	if validScriptTree(pending) && currentRevision(filepath.Join(pending, ".revision"), commit.SHA) {
		return nil
	}
	b, err := s.get(scriptArchive+commit.SHA, 64<<20)
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(s.dir, "scripts-download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	var size uint64
	for _, entry := range archive.File {
		_, name, ok := strings.Cut(entry.Name, "/")
		if !ok || (!strings.HasSuffix(name, ".lua") && name != "LICENSE") {
			continue
		}
		if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) || !entry.Mode().IsRegular() || entry.UncompressedSize64 > 4<<20 {
			return fmt.Errorf("unexpected script entry %q", name)
		}
		f, err := entry.Open()
		if err != nil {
			return err
		}
		body, err := io.ReadAll(io.LimitReader(f, 4<<20+1))
		f.Close()
		if err != nil {
			return err
		}
		if len(body) > 4<<20 {
			return fmt.Errorf("script entry %q is too large", name)
		}
		size += uint64(len(body))
		if size > 256<<20 {
			return errors.New("script archive too large")
		}
		if err = os.WriteFile(filepath.Join(stage, name), body, 0644); err != nil {
			return err
		}
	}
	if !validScriptTree(stage) {
		return errors.New("incomplete card scripts")
	}
	if err = os.WriteFile(filepath.Join(stage, ".revision"), []byte(commit.SHA), 0644); err != nil {
		return err
	}
	if err := os.RemoveAll(pending); err != nil {
		return err
	}
	return os.Rename(stage, pending)
}

func validScriptTree(dir string) bool {
	for _, name := range []string{"constant.lua", "utility.lua", "procedure.lua", "c33396948.lua"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return false
		}
	}
	return true
}

// Install only while the profile is idle. Loading the core also pins the
// script directory for hosted rooms until the process exits.
func applyProfile(dir string, install func(string) error) error {
	ygoCoreMu.Lock()
	defer ygoCoreMu.Unlock()
	if ygoCoreInst != nil {
		return nil
	}
	return install(dir)
}

func applyCoreFiles(dir string) error {
	core := filepath.Join(dir, "core.pending")
	if rev, err := os.ReadFile(filepath.Join(core, "revision")); err == nil && validRevision(string(rev)) {
		if err := os.Rename(filepath.Join(core, profileDLL), filepath.Join(dir, profileDLL)); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "core.revision"), rev, 0644); err != nil {
			return err
		}
		_ = os.RemoveAll(core)
	}
	return nil
}

// Keep any original unmanaged scripts and roll back a failed directory swap.
func applyScriptFiles(dir string) error {
	pending := filepath.Join(dir, "script.pending")
	if !validScriptTree(pending) {
		return nil
	}
	installed := filepath.Join(dir, "script")
	backup := filepath.Join(dir, "script.before-sync")
	_, revisionErr := os.Stat(filepath.Join(installed, ".revision"))
	_, beforeSyncErr := os.Stat(backup)
	if revisionErr == nil || beforeSyncErr == nil {
		// Keep any original unmanaged script.before-sync intact; rotate managed backups into script.previous.
		backup = filepath.Join(dir, "script.previous")
		if err := os.RemoveAll(backup); err != nil {
			return err
		}
	}
	if err := os.Rename(installed, backup); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(pending, installed); err != nil {
		_ = os.Rename(backup, installed)
		return err
	}
	// Refresh the derived deck-builder index on its next use.
	_ = os.Remove(filepath.Join(dir, "..", "..", "config", "card_index_ygopro.db"))
	return nil
}

// ApplyPendingFluorohydride finishes previously requested downloads on a
// subsequent launch, even if the user has disabled automatic network checks.
func ApplyPendingFluorohydride(root string) error {
	profileSync.Lock()
	defer profileSync.Unlock()
	dir := filepath.Join(root, "profiles", "ygopro")
	return errors.Join(applyProfile(dir, applyScriptFiles), applyProfile(dir, applyCoreFiles))
}

// SyncFluorohydride runs on launch independently of the six-hour database sync.
func SyncFluorohydride(ctx context.Context, root string, client *http.Client) (string, error) {
	return syncFluorohydride(ctx, root, client, true)
}

// SyncFluorohydrideScripts updates just the Lua tree, without touching the
// installed or pending core, card databases, or Project Ignis repositories.
func SyncFluorohydrideScripts(ctx context.Context, root string, client *http.Client) (string, error) {
	return syncFluorohydride(ctx, root, client, false)
}

func syncFluorohydride(ctx context.Context, root string, client *http.Client, includeCore bool) (string, error) {
	profileSync.Lock()
	defer profileSync.Unlock()
	dir := filepath.Join(root, "profiles", "ygopro")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	src := profileSource{ctx, client, dir}
	// A failed or slow core download must not prevent scripts from installing.
	syncPart := func(stage func() error, install func(string) error) error {
		if err := applyProfile(dir, install); err != nil {
			return err
		}
		if err := stage(); err != nil {
			return err
		}
		return applyProfile(dir, install)
	}
	var coreErr error
	var wg sync.WaitGroup
	if includeCore {
		wg.Go(func() { coreErr = syncPart(src.stageCore, applyCoreFiles) })
	}
	scriptErr := syncPart(src.stageScripts, applyScriptFiles)
	wg.Wait()
	if coreErr != nil {
		coreErr = fmt.Errorf("core: %w", coreErr)
	}
	if scriptErr != nil {
		scriptErr = fmt.Errorf("scripts: %w", scriptErr)
	}
	if scriptErr != nil {
		return "", errors.Join(coreErr, scriptErr)
	}
	if validScriptTree(filepath.Join(dir, "script.pending")) {
		return "Fluorohydride scripts ready · restart to apply", coreErr
	}
	if !includeCore || coreErr != nil {
		return "Fluorohydride scripts up to date", coreErr
	}
	if _, err := os.Stat(filepath.Join(dir, "core.pending")); err == nil {
		return "Fluorohydride core ready · restart to apply", nil
	}
	return "Fluorohydride core and scripts up to date", nil
}
