package data

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RepoInfo mirrors a Project Ignis repository entry from config/configs.json.
type RepoInfo struct {
	Name         string `json:"repo_name"`
	URL          string `json:"url"`
	RepoPath     string `json:"repo_path"`
	ShouldUpdate bool   `json:"should_update"`
	IsLanguage   bool   `json:"is_language"`
	Language     string `json:"language"`

	// Runtime status populated by LoadRepos
	AbsPath   string `json:"-"`
	Installed bool   `json:"-"`
	Commit    string `json:"-"`
	Status    string `json:"-"`
}

type configsRepoWrapper struct {
	Repos []RepoInfo `json:"repos"`
}

// LoadRepos loads configured Project Ignis repositories from config/configs.json and inspects their local git status.
func LoadRepos(root string) []RepoInfo {
	raw, err := os.ReadFile(filepath.Join(root, "config", "configs.json"))
	if err != nil {
		return nil
	}
	var wrap configsRepoWrapper
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil
	}
	for i := range wrap.Repos {
		r := &wrap.Repos[i]
		rel := strings.TrimPrefix(r.RepoPath, "./")
		r.AbsPath = filepath.Join(root, filepath.FromSlash(rel))
		if st, err := os.Stat(r.AbsPath); err == nil && st.IsDir() {
			r.Installed = true
			r.Commit = readGitShortHash(r.AbsPath)
			if r.Commit != "" {
				r.Status = "Ready (" + r.Commit + ")"
			} else {
				r.Status = "Installed"
			}
		} else {
			r.Status = "Not cloned"
		}
	}
	return wrap.Repos
}

func readGitShortHash(dir string) string {
	headBytes, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(headBytes))
	if strings.HasPrefix(head, "ref:") {
		ref := strings.TrimSpace(strings.TrimPrefix(head, "ref:"))
		refBytes, err := os.ReadFile(filepath.Join(dir, ".git", filepath.FromSlash(ref)))
		if err != nil {
			return ""
		}
		head = strings.TrimSpace(string(refBytes))
	}
	if len(head) >= 7 {
		return head[:7]
	}
	return head
}

// SyncRepo pulls latest updates (or performs a shallow clone / pure-Go GitHub zip sync) for a Project Ignis repo.
func SyncRepo(ctx context.Context, r RepoInfo) (string, error) {
	if r.URL == "" || r.AbsPath == "" {
		return "", fmt.Errorf("invalid repository entry")
	}
	// If already a git checkout and git is available, pull fast-forward.
	if st, err := os.Stat(filepath.Join(r.AbsPath, ".git")); err == nil && st.IsDir() {
		if _, gitErr := exec.LookPath("git"); gitErr == nil {
			cmd := exec.CommandContext(ctx, "git", "-C", r.AbsPath, "pull", "--ff-only")
			out, err := cmd.CombinedOutput()
			msg := strings.TrimSpace(string(out))
			if err != nil {
				return msg, fmt.Errorf("git pull failed: %v (%s)", err, msg)
			}
			if msg == "" || strings.Contains(strings.ToLower(msg), "already up to date") {
				return "Up to date (" + readGitShortHash(r.AbsPath) + ")", nil
			}
			return "Updated (" + readGitShortHash(r.AbsPath) + ")", nil
		}
	}
	// Pure-Go HTTP archive sync for GitHub URLs (works even when git is not installed).
	if zipURL := githubArchiveURL(r.URL); zipURL != "" {
		etagFile := filepath.Join(filepath.Dir(r.AbsPath), "."+filepath.Base(r.AbsPath)+".etag")
		entries, err := os.ReadDir(r.AbsPath)
		needExtract := err != nil || len(entries) == 0
		cli := &http.Client{Timeout: 3 * time.Minute}
		upd, err := syncZipRepo(ctx, cli, zipURL, r.AbsPath, etagFile, needExtract)
		if err == nil {
			if upd {
				return "Synced via HTTPS archive", nil
			}
			return "Up to date", nil
		}
		// Fall through to git clone if archive URL failed (e.g., non-master default branch).
	}
	if err := os.MkdirAll(filepath.Dir(r.AbsPath), 0o755); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", r.URL, r.AbsPath)
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		return msg, fmt.Errorf("git clone failed: %v (%s)", err, msg)
	}
	return "Cloned (" + readGitShortHash(r.AbsPath) + ")", nil
}

func githubArchiveURL(repoURL string) string {
	u := strings.TrimSuffix(strings.TrimSpace(repoURL), "/")
	u = strings.TrimSuffix(u, ".git")
	const prefix = "https://github.com/"
	if !strings.HasPrefix(u, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(u, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return fmt.Sprintf("https://codeload.github.com/%s/%s/zip/refs/heads/master", parts[0], parts[1])
}
