package data

import (
	"os"
	"path/filepath"
)

// ResolveRuntimeRoot locates the EDOProMod asset root directory containing expansions/, config/, deck/, pics/.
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
		if fileExists(filepath.Join(abs, "expansions", "cards.cdb")) &&
			fileExists(filepath.Join(abs, "config", "strings.conf")) {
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
