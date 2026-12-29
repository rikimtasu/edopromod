package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxRecentDirectServers = 8

// DirectServerEntry represents a saved bookmark or recently joined Direct IP / LAN server.
type DirectServerEntry struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Pass     string `json:"pass,omitempty"`
	IsSrvPro bool   `json:"is_srvpro,omitempty"`
	LastUsed int64  `json:"last_used,omitempty"`
}

// DirectServerStore persists Direct IP / LAN bookmarks and recent connection history.
type DirectServerStore struct {
	Bookmarks []DirectServerEntry `json:"bookmarks,omitempty"`
	Recents   []DirectServerEntry `json:"recents,omitempty"`
}

// DirectServersPath returns <root>/config/direct_servers.json.
func DirectServersPath(root string) string {
	return filepath.Join(root, "config", "direct_servers.json")
}

// FormatDirectAddr formats host and port cleanly (e.g., "127.0.0.1:7911").
func FormatDirectAddr(host string, port int) string {
	h := strings.TrimSpace(host)
	if h == "" {
		h = "127.0.0.1"
	}
	if port <= 0 {
		port = 7911
	}
	return fmt.Sprintf("%s:%d", h, port)
}

func normalizeDirectEntry(e DirectServerEntry) DirectServerEntry {
	e.Host = strings.TrimSpace(e.Host)
	if e.Host == "" {
		e.Host = "127.0.0.1"
	}
	if e.Port <= 0 {
		e.Port = 7911
	}
	e.Pass = strings.TrimSpace(e.Pass)
	e.Name = strings.TrimSpace(e.Name)
	if e.Name == "" {
		e.Name = FormatDirectAddr(e.Host, e.Port)
	}
	return e
}

// LoadDirectServers loads bookmarks and recent direct connections from disk.
func LoadDirectServers(root string) DirectServerStore {
	raw, err := os.ReadFile(DirectServersPath(root))
	if err != nil || len(raw) == 0 {
		return DirectServerStore{}
	}
	var st DirectServerStore
	if err := json.Unmarshal(raw, &st); err != nil {
		return DirectServerStore{}
	}
	return st
}

func writeDirectServers(root string, st DirectServerStore) error {
	path := DirectServersPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}

// SaveDirectBookmark upserts a named bookmark, persists to disk, and returns the updated store.
func SaveDirectBookmark(root string, entry DirectServerEntry) (DirectServerStore, error) {
	entry = normalizeDirectEntry(entry)
	entry.LastUsed = time.Now().Unix()
	st := LoadDirectServers(root)

	replaced := false
	for i := range st.Bookmarks {
		if strings.EqualFold(st.Bookmarks[i].Name, entry.Name) {
			st.Bookmarks[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		st.Bookmarks = append(st.Bookmarks, entry)
	}
	sort.Slice(st.Bookmarks, func(i, j int) bool {
		return strings.ToLower(st.Bookmarks[i].Name) < strings.ToLower(st.Bookmarks[j].Name)
	})
	return st, writeDirectServers(root, st)
}

// DeleteDirectBookmark removes a bookmark by name.
func DeleteDirectBookmark(root, name string) (DirectServerStore, error) {
	st := LoadDirectServers(root)
	filtered := make([]DirectServerEntry, 0, len(st.Bookmarks))
	for _, b := range st.Bookmarks {
		if !strings.EqualFold(b.Name, name) {
			filtered = append(filtered, b)
		}
	}
	st.Bookmarks = filtered
	return st, writeDirectServers(root, st)
}

// RecordRecentDirectServer prepends a connection to Recents (deduplicated, capped at 8).
func RecordRecentDirectServer(root string, entry DirectServerEntry) (DirectServerStore, error) {
	entry = normalizeDirectEntry(entry)
	entry.LastUsed = time.Now().Unix()
	st := LoadDirectServers(root)

	out := make([]DirectServerEntry, 0, maxRecentDirectServers)
	out = append(out, entry)
	for _, r := range st.Recents {
		if strings.EqualFold(r.Host, entry.Host) && r.Port == entry.Port && r.Pass == entry.Pass {
			continue
		}
		out = append(out, r)
		if len(out) >= maxRecentDirectServers {
			break
		}
	}
	st.Recents = out
	return st, writeDirectServers(root, st)
}

// ClearRecentDirectServers empties the recent connections list while preserving bookmarks.
func ClearRecentDirectServers(root string) (DirectServerStore, error) {
	st := LoadDirectServers(root)
	st.Recents = nil
	return st, writeDirectServers(root, st)
}
