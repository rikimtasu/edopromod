//go:build !windows

package data

import (
	"os"
	"path/filepath"
)

func detectPlatformSteamRootsAndGames() (steamRoots []string, directGames []string) {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		steamRoots = append(steamRoots,
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, "Library", "Application Support", "Steam"),
		)
	}
	return steamRoots, nil
}
