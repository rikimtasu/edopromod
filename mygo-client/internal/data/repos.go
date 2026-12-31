package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// RepoInfo mirrors a configured asset repository entry from config/configs.json.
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

// LoadRepos loads configured repositories from config/configs.json and merges config/user_configs.json if present.
func LoadRepos(root string) []RepoInfo {
	var repos []RepoInfo
	if raw, err := os.ReadFile(filepath.Join(root, "config", "configs.json")); err == nil {
		var wrap configsRepoWrapper
		if err := json.Unmarshal(raw, &wrap); err == nil {
			repos = append(repos, wrap.Repos...)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(root, "config", "user_configs.json")); err == nil {
		var uwrap configsRepoWrapper
		if err := json.Unmarshal(raw, &uwrap); err == nil && len(uwrap.Repos) > 0 {
			seen := make(map[string]int, len(repos))
			for i, r := range repos {
				key := strings.ToLower(strings.TrimSpace(r.URL))
				if key == "" {
					key = strings.ToLower(strings.TrimSpace(r.RepoPath))
				}
				if key != "" {
					seen[key] = i
				}
			}
			for _, ur := range uwrap.Repos {
				key := strings.ToLower(strings.TrimSpace(ur.URL))
				if key == "" {
					key = strings.ToLower(strings.TrimSpace(ur.RepoPath))
				}
				if key == "" {
					continue
				}
				if idx, ok := seen[key]; ok {
					repos[idx] = ur
				} else {
					seen[key] = len(repos)
					repos = append(repos, ur)
				}
			}
		}
	}
	wrap := configsRepoWrapper{}
	for _, r := range repos {
		lowURL := strings.ToLower(strings.TrimSpace(r.URL))
		lowPath := strings.ToLower(strings.TrimSpace(r.RepoPath))
		if strings.Contains(lowURL, "projectignis") || strings.Contains(lowPath, "delta-bagooska") || strings.Contains(lowPath, "canon collection") {
			continue
		}
		wrap.Repos = append(wrap.Repos, r)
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
	profile := filepath.Join(root, "profiles", "ygopro")
	if st, err := os.Stat(profile); err != nil || !st.IsDir() {
		return wrap.Repos
	}
	var defaults []RepoInfo
	for _, part := range []struct{ name, path, revision string }{
		{"ygopro-core", "ocgcore_ygopro64.dll", "core.revision"},
		{"ygopro-scripts", "script/constant.lua", "script/.revision"},
	} {
		r := RepoInfo{Name: "Fluorohydride/" + part.name, RepoPath: "profiles/ygopro/" + part.path, ShouldUpdate: true, Status: "Missing"}
		r.URL = "https://github.com/" + r.Name
		r.AbsPath = filepath.Join(root, r.RepoPath)
		if nonEmptyFile(r.AbsPath) {
			r.Installed = true
			r.Status = "Installed"
			if b, err := os.ReadFile(filepath.Join(profile, part.revision)); err == nil && len(b) >= 8 {
				r.Commit = string(b[:8])
				r.Status = "Ready (" + r.Commit + ")"
			}
		}
		defaults = append(defaults, r)
	}
	return append(defaults, wrap.Repos...)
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
