package data

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// SyncRepo pulls latest updates (or performs a shallow clone if not yet present) for a Project Ignis repo.
func SyncRepo(ctx context.Context, r RepoInfo) (string, error) {
	if r.URL == "" || r.AbsPath == "" {
		return "", fmt.Errorf("invalid repository entry")
	}
	if st, err := os.Stat(filepath.Join(r.AbsPath, ".git")); err == nil && st.IsDir() {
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
