//go:build windows

package data

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const masterDuelSteamAppID = "1449850"

// detectPlatformSteamRootsAndGames reads the Windows Registry for Steam's actual
// install directory (on any drive) and Steam App 1449850's exact InstallLocation.
func detectPlatformSteamRootsAndGames() (steamRoots []string, directGames []string) {
	readRegStr := func(root registry.Key, subkey, valueName string) string {
		k, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer k.Close()
		s, _, err := k.GetStringValue(valueName)
		if err != nil {
			return ""
		}
		s = strings.TrimSpace(strings.Trim(s, `"`))
		if s == "" {
			return ""
		}
		return filepath.Clean(filepath.FromSlash(s))
	}

	// Direct Uninstall entry for Yu-Gi-Oh! Master Duel (Steam AppID 1449850)
	for _, sub := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App ` + masterDuelSteamAppID,
		`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\Steam App ` + masterDuelSteamAppID,
	} {
		if loc := readRegStr(registry.LOCAL_MACHINE, sub, "InstallLocation"); loc != "" {
			directGames = append(directGames, loc)
		}
	}

	// Steam client root paths from HKCU and HKLM (covers Steam installed on D:, G:, etc.)
	if p := readRegStr(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"); p != "" {
		steamRoots = append(steamRoots, p)
	}
	if p := readRegStr(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"); p != "" {
		steamRoots = append(steamRoots, p)
	}
	if p := readRegStr(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"); p != "" {
		steamRoots = append(steamRoots, p)
	}
	return steamRoots, directGames
}
