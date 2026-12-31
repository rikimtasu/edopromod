package data

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RenameFile checks for an existing destination before renaming a user file.
// Windows also reports the source as an existing file for a case-only change.
func RenameFile(oldPath, newPath string) error {
	oldInfo, err := os.Stat(oldPath)
	if err != nil {
		return err
	}
	if oldPath == newPath {
		return nil
	}
	if info, err := os.Stat(newPath); err == nil {
		if !strings.EqualFold(oldPath, newPath) || !os.SameFile(oldInfo, info) {
			return fmt.Errorf("%q already exists", filepath.Base(newPath))
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(oldPath, newPath)
}

// ResolveRuntimeRoot locates the YGOPro runtime asset root directory containing profiles/ygopro/, config/, deck/, pics/.
func ResolveRuntimeRoot() string {
	candidates := []string{
		".",
		"..",
		filepath.Join("..", "build", "gframe"),
		filepath.Join("build", "gframe"),
		filepath.Join("..", "runtime"),
		"runtime",
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append([]string{
			exeDir,
			filepath.Join(exeDir, "..", "build", "gframe"),
			filepath.Join(exeDir, "build", "gframe"),
		}, candidates...)
	}
	for _, dir := range candidates {
		abs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if fileExists(filepath.Join(abs, "profiles", "ygopro", "cards.cdb")) &&
			(fileExists(filepath.Join(abs, "profiles", "ygopro", "config", "strings.conf")) ||
				fileExists(filepath.Join(abs, "config", "strings.conf"))) {
			return abs
		}
	}
	// Fallback: any directory containing config/configs.json
	for _, dir := range candidates {
		abs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if fileExists(filepath.Join(abs, "config", "configs.json")) {
			return abs
		}
	}
	// Final fallback: prefer executable directory so standalone double-click launches keep assets beside the .exe.
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	cwd, _ := os.Getwd()
	return cwd
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// FindSidecarBinary locates an edopbot sidecar binary (deckopt.exe, edopbot.exe, indexer.exe).
func FindSidecarBinary(root, name string) string {
	names := []string{name}
	if filepath.Ext(name) == "" {
		names = []string{name + ".exe", name}
	}
	dirs := []string{
		filepath.Join(root, "sidecars", "edopbot"),
		filepath.Join(root, "runtime", "sidecars", "edopbot"),
		filepath.Join(root, "..", "runtime", "sidecars", "edopbot"),
		filepath.Join(root, "..", "..", "runtime", "sidecars", "edopbot"),
	}
	for _, d := range dirs {
		for _, n := range names {
			c := filepath.Join(d, n)
			if abs, err := filepath.Abs(c); err == nil && fileExists(abs) {
				return abs
			}
		}
	}
	return ""
}

// ResolveBotSidecarDir returns the directory where edopbot sidecar binaries live (or should be installed).
// It prefers an existing sidecars/edopbot folder under root, then any discovered sidecar directory,
// falling back to <root>/sidecars/edopbot so standalone updates always land beside the app.
func ResolveBotSidecarDir(root string) string {
	local := filepath.Join(root, "sidecars", "edopbot")
	if st, err := os.Stat(local); err == nil && st.IsDir() {
		if abs, err := filepath.Abs(local); err == nil {
			return abs
		}
		return local
	}
	for _, bin := range []string{"edopbot", "deckopt", "indexer"} {
		if found := FindSidecarBinary(root, bin); found != "" {
			return filepath.Dir(found)
		}
	}
	if abs, err := filepath.Abs(local); err == nil {
		return abs
	}
	return local
}
