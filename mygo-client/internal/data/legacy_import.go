package data

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	legacyMaxDeckBytes   = 256 * 1024       // 256 KiB cap for .ydk files
	legacyMaxReplayBytes = 16 * 1024 * 1024 // 16 MiB cap for replay files
)

// LegacyImportEntry describes a single deck or replay file queued for import from YGOPro / MyCard.
type LegacyImportEntry struct {
	SrcPath  string
	RelName  string
	Size     int64
	SHA256   string
	IsReplay bool
}

// LegacyImportPlan holds the deduplicated preview of a YGOPro / MyCard folder scan.
type LegacyImportPlan struct {
	SourceDir        string
	NewDecks         []LegacyImportEntry
	NewReplays       []LegacyImportEntry
	DuplicateDecks   int
	DuplicateReplays int
	SkippedInvalid   int
}

// LegacyImportResult summarizes the outcome of ImportLegacyYGOPro.
type LegacyImportResult struct {
	DecksImported     int
	ReplaysImported   int
	DuplicatesSkipped int
	Failed            int
}

// DetectYGOProPaths searches standard MyCard / YGOPro / EDOPro install locations
// and returns existing directories containing importable decks or replays.
func DetectYGOProPaths() []string {
	var candidates []string
	add := func(p string) {
		if strings.TrimSpace(p) != "" {
			candidates = append(candidates, filepath.Clean(p))
		}
	}

	if appData := os.Getenv("APPDATA"); appData != "" {
		add(filepath.Join(appData, "MyCardLibrary", "ygopro"))
		add(filepath.Join(appData, "MyCardLibrary", "ygopro2"))
		add(filepath.Join(appData, "MyCardLibrary", "YGOPro"))
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		add(filepath.Join(localApp, "MyCardLibrary", "ygopro"))
		add(filepath.Join(localApp, "MyCardLibrary", "ygopro2"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, "Documents", "MyCardLibrary", "ygopro"))
		add(filepath.Join(home, "Desktop", "YGOPro"))
		add(filepath.Join(home, "ProjectIgnis"))
	}
	for _, drive := range []string{"C:", "D:", "E:"} {
		add(filepath.Join(drive+string(os.PathSeparator), "MyCardLibrary", "ygopro"))
		add(filepath.Join(drive+string(os.PathSeparator), "MyCardLibrary", "ygopro2"))
		add(filepath.Join(drive+string(os.PathSeparator), "ProjectIgnis"))
		add(filepath.Join(drive+string(os.PathSeparator), "YGOPro"))
	}

	seen := make(map[string]bool, len(candidates))
	var found []string
	for _, dir := range candidates {
		key := strings.ToLower(dir)
		if seen[key] {
			continue
		}
		seen[key] = true
		if hasLegacyYGOProData(dir) {
			found = append(found, dir)
		}
	}
	return found
}

func hasLegacyYGOProData(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	for _, sub := range []string{"deck", "replay"} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if sub == "deck" && ext == ".ydk" {
				return true
			}
			if sub == "replay" && isLegacyReplayExt(ext) {
				return true
			}
		}
	}
	return false
}

func isLegacyReplayExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".yrp", ".yrpx", ".yrp3d":
		return true
	default:
		return false
	}
}

func hashFileBounded(path string, maxBytes int64) (string, int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", 0, errors.New("not a regular file")
	}
	if info.Size() <= 0 || info.Size() > maxBytes {
		return "", 0, errors.New("file empty or exceeds size limit")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	if int64(len(raw)) > maxBytes {
		return "", 0, errors.New("file exceeds size limit")
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), int64(len(raw)), nil
}

func collectExistingHashes(dir string, matchExt func(string) bool, maxBytes int64) map[string]bool {
	hashes := make(map[string]bool)
	if dir == "" {
		return hashes
	}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !matchExt(filepath.Ext(d.Name())) {
			return nil
		}
		if h, _, err := hashFileBounded(path, maxBytes); err == nil {
			hashes[h] = true
		}
		return nil
	})
	return hashes
}

// ScanLegacyYGOPro inspects srcRoot for YGOPro/MyCard/EDOPro decks (.ydk) and replays (.yrp/.yrpX/.yrp3d),
// deduplicating by SHA-256 content hash against destRoot's existing deck/ and replay/ directories.
func ScanLegacyYGOPro(destRoot, srcRoot string) (*LegacyImportPlan, error) {
	srcRoot = strings.TrimSpace(srcRoot)
	if srcRoot == "" {
		return nil, errors.New("source folder is empty")
	}
	srcAbs, err := filepath.Abs(srcRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(srcAbs)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("folder not found: %s", srcRoot)
	}
	destAbs, _ := filepath.Abs(destRoot)
	if destAbs != "" && strings.EqualFold(srcAbs, destAbs) {
		return nil, errors.New("source folder is already the current client directory")
	}

	plan := &LegacyImportPlan{SourceDir: srcAbs}
	existingDecks := collectExistingHashes(filepath.Join(destRoot, "deck"), func(ext string) bool {
		return strings.EqualFold(ext, ".ydk")
	}, legacyMaxDeckBytes)
	existingReplays := collectExistingHashes(filepath.Join(destRoot, "replay"), isLegacyReplayExt, legacyMaxReplayBytes)

	scanArea := func(areaDir string, isReplay bool, matchExt func(string) bool, maxBytes int64, seen map[string]bool) {
		st, err := os.Stat(areaDir)
		if err != nil || !st.IsDir() {
			return
		}
		_ = filepath.WalkDir(areaDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || !matchExt(filepath.Ext(d.Name())) {
				return nil
			}
			rel, err := filepath.Rel(areaDir, path)
			if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
				plan.SkippedInvalid++
				return nil
			}
			hash, sz, err := hashFileBounded(path, maxBytes)
			if err != nil {
				plan.SkippedInvalid++
				return nil
			}
			if seen[hash] {
				if isReplay {
					plan.DuplicateReplays++
				} else {
					plan.DuplicateDecks++
				}
				return nil
			}
			seen[hash] = true
			entry := LegacyImportEntry{
				SrcPath:  path,
				RelName:  filepath.ToSlash(rel),
				Size:     sz,
				SHA256:   hash,
				IsReplay: isReplay,
			}
			if isReplay {
				plan.NewReplays = append(plan.NewReplays, entry)
			} else {
				plan.NewDecks = append(plan.NewDecks, entry)
			}
			return nil
		})
	}

	deckDir := filepath.Join(srcAbs, "deck")
	replayDir := filepath.Join(srcAbs, "replay")
	// Also support users pointing directly at a deck/ or replay/ folder.
	hasDeckSub := false
	if st, err := os.Stat(deckDir); err == nil && st.IsDir() {
		hasDeckSub = true
	}
	hasReplaySub := false
	if st, err := os.Stat(replayDir); err == nil && st.IsDir() {
		hasReplaySub = true
	}
	if hasDeckSub || hasReplaySub {
		if hasDeckSub {
			scanArea(deckDir, false, func(ext string) bool { return strings.EqualFold(ext, ".ydk") }, legacyMaxDeckBytes, existingDecks)
		}
		if hasReplaySub {
			scanArea(replayDir, true, isLegacyReplayExt, legacyMaxReplayBytes, existingReplays)
		}
	} else {
		scanArea(srcAbs, false, func(ext string) bool { return strings.EqualFold(ext, ".ydk") }, legacyMaxDeckBytes, existingDecks)
		scanArea(srcAbs, true, isLegacyReplayExt, legacyMaxReplayBytes, existingReplays)
	}

	sort.Slice(plan.NewDecks, func(i, j int) bool { return plan.NewDecks[i].RelName < plan.NewDecks[j].RelName })
	sort.Slice(plan.NewReplays, func(i, j int) bool { return plan.NewReplays[i].RelName < plan.NewReplays[j].RelName })
	return plan, nil
}

func uniqueDestPath(targetDir, relName string) string {
	cleanRel := filepath.FromSlash(strings.TrimLeft(filepath.ToSlash(filepath.Clean(relName)), "/"))
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "..") {
		cleanRel = filepath.Base(relName)
	}
	candidate := filepath.Join(targetDir, cleanRel)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(cleanRel)
	stem := strings.TrimSuffix(cleanRel, ext)
	for i := 1; i < 10000; i++ {
		suffix := "_imported"
		if i > 1 {
			suffix = fmt.Sprintf("_imported_%d", i)
		}
		next := filepath.Join(targetDir, stem+suffix+ext)
		if _, err := os.Stat(next); errors.Is(err, os.ErrNotExist) {
			return next
		}
	}
	return candidate
}

// ImportLegacyYGOPro copies deduplicated decks and/or replays from a scanned LegacyImportPlan
// into destRoot without modifying or removing source files.
func ImportLegacyYGOPro(destRoot string, plan *LegacyImportPlan, importDecks, importReplays bool) (*LegacyImportResult, error) {
	if plan == nil {
		return nil, errors.New("import plan is nil")
	}
	res := &LegacyImportResult{
		DuplicatesSkipped: plan.DuplicateDecks + plan.DuplicateReplays,
	}

	copyEntries := func(entries []LegacyImportEntry, targetSub string, maxBytes int64) int {
		if len(entries) == 0 {
			return 0
		}
		targetDir := filepath.Join(destRoot, targetSub)
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			res.Failed += len(entries)
			return 0
		}
		imported := 0
		for _, entry := range entries {
			raw, err := os.ReadFile(entry.SrcPath)
			if err != nil || len(raw) == 0 || int64(len(raw)) > maxBytes {
				res.Failed++
				continue
			}
			dst := uniqueDestPath(targetDir, entry.RelName)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				res.Failed++
				continue
			}
			if err := os.WriteFile(dst, raw, 0o644); err != nil {
				res.Failed++
				continue
			}
			imported++
		}
		return imported
	}

	if importDecks {
		res.DecksImported = copyEntries(plan.NewDecks, "deck", legacyMaxDeckBytes)
	}
	if importReplays {
		res.ReplaysImported = copyEntries(plan.NewReplays, "replay", legacyMaxReplayBytes)
	}
	return res, nil
}
