package data

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	DefaultClientReleaseAPI = "https://api.github.com/repos/rikimtasu/edopromod/releases/latest"
	ClientVersion           = "v0.1.38"
	maxClientUpdateBytes    = int64(1024 * 1024 * 1024)
)

type ClientUpdateFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type ClientUpdateManifest struct {
	Schema      int                `json:"schema"`
	Version     string             `json:"version"`
	Platform    string             `json:"platform"`
	Package     string             `json:"package"`
	PackageSHA  string             `json:"package_sha256"`
	PackageSize int64              `json:"package_size"`
	Files       []ClientUpdateFile `json:"files"`
	Delete      []string           `json:"delete"`
}

type ClientReleaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type ClientRelease struct {
	TagName string               `json:"tag_name"`
	Assets  []ClientReleaseAsset `json:"assets"`
}

type ClientUpdateCheck struct {
	Version  string
	Manifest *ClientUpdateManifest
	Release  *ClientRelease
	AssetURL string
}

type pendingClientUpdate struct {
	Version string   `json:"version"`
	Files   []string `json:"files"`
	Delete  []string `json:"delete"`
}

func clientUpdatePlatform() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

func InstalledClientVersion(root string) string {
	version := ClientVersion
	if raw, err := os.ReadFile(filepath.Join(root, "client-version.txt")); err == nil {
		stored := strings.TrimSpace(string(raw))
		if CompareSemver(stored, version) > 0 {
			version = stored
		}
	}
	return version
}

func deriveWebReleaseLatestURL(apiURL string) string {
	// Convert "...api.github.com/repos/<owner>/<repo>/releases/latest"
	// into "...github.com/<owner>/<repo>/releases/latest".
	const apiSeg = "api.github.com/repos/"
	idx := strings.Index(apiURL, apiSeg)
	if idx < 0 {
		return ""
	}
	return apiURL[:idx] + "github.com/" + apiURL[idx+len(apiSeg):]
}

func CheckClientUpdate(ctx context.Context, currentVersion string, client *http.Client) (ClientUpdateCheck, error) {
	return checkClientUpdate(ctx, currentVersion, DefaultClientReleaseAPI, deriveWebReleaseLatestURL(DefaultClientReleaseAPI), client)
}

func checkClientUpdate(ctx context.Context, currentVersion, apiURL, webLatestURL string, client *http.Client) (ClientUpdateCheck, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	url := strings.TrimSpace(apiURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ClientUpdateCheck{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "EDOProMod-Client-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return ClientUpdateCheck{}, fmt.Errorf("check latest client release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// GitHub's unauthenticated REST API is rate-limited (60 req/hr per IP -> HTTP 403/429).
		// Fall back to GitHub's web release endpoints which are not subject to the REST API limit.
		if webLatestURL != "" && (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) {
			if fallback, fbErr := checkClientUpdateViaWeb(ctx, currentVersion, webLatestURL, client); fbErr == nil {
				return fallback, nil
			}
		}
		return ClientUpdateCheck{}, fmt.Errorf("check latest client release: HTTP %s", resp.Status)
	}
	var release ClientRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return ClientUpdateCheck{}, fmt.Errorf("decode client release: %w", err)
	}
	if CompareSemver(release.TagName, currentVersion) <= 0 {
		return ClientUpdateCheck{Version: release.TagName, Release: &release}, nil
	}
	manifestName := "client-update-" + clientUpdatePlatform() + ".json"
	for _, asset := range release.Assets {
		if asset.Name != manifestName {
			continue
		}
		manifest, err := fetchClientManifest(ctx, client, asset.URL)
		if err != nil {
			return ClientUpdateCheck{}, err
		}
		if manifest.Schema != 1 || manifest.Version != release.TagName || manifest.Platform != clientUpdatePlatform() {
			return ClientUpdateCheck{}, fmt.Errorf("client update manifest does not match release %s and platform %s", release.TagName, clientUpdatePlatform())
		}
		for _, packageAsset := range release.Assets {
			if packageAsset.Name == manifest.Package {
				return ClientUpdateCheck{Version: release.TagName, Manifest: manifest, Release: &release, AssetURL: packageAsset.URL}, nil
			}
		}
		return ClientUpdateCheck{}, fmt.Errorf("release %s has a manifest but no %s package", release.TagName, manifest.Package)
	}
	return ClientUpdateCheck{Version: release.TagName, Release: &release}, nil
}

// checkClientUpdateViaWeb checks for the latest release using GitHub's non-API web routes
// (/releases/latest/download/client-update-<platform>.json and /releases/latest tag redirect),
// avoiding unauthenticated api.github.com HTTP 403 rate limits.
func checkClientUpdateViaWeb(ctx context.Context, currentVersion, webLatestURL string, client *http.Client) (ClientUpdateCheck, error) {
	base := strings.TrimRight(strings.TrimSpace(webLatestURL), "/")
	platform := clientUpdatePlatform()
	manifestURL := base + "/download/client-update-" + platform + ".json"

	if manifest, err := fetchClientManifest(ctx, client, manifestURL); err == nil {
		if manifest.Schema != 1 || strings.TrimSpace(manifest.Version) == "" || manifest.Platform != platform {
			return ClientUpdateCheck{}, fmt.Errorf("client update manifest does not match platform %s", platform)
		}
		rel := &ClientRelease{TagName: manifest.Version}
		if CompareSemver(manifest.Version, currentVersion) <= 0 {
			return ClientUpdateCheck{Version: manifest.Version, Release: rel}, nil
		}
		if strings.TrimSpace(manifest.Package) == "" {
			return ClientUpdateCheck{Version: manifest.Version, Release: rel}, nil
		}
		pkgURL := base + "/download/" + manifest.Package
		return ClientUpdateCheck{
			Version:  manifest.Version,
			Manifest: manifest,
			Release:  rel,
			AssetURL: pkgURL,
		}, nil
	}

	// Fallback when the latest release does not attach an incremental manifest JSON:
	// resolve /releases/latest redirect to /releases/tag/<tag>.
	noRedirectClient := *client
	noRedirectClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, base, nil)
	if err != nil {
		return ClientUpdateCheck{}, err
	}
	req.Header.Set("User-Agent", "EDOProMod-Client-Updater")
	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return ClientUpdateCheck{}, err
	}
	defer resp.Body.Close()

	loc := resp.Header.Get("Location")
	if loc == "" && resp.Request != nil && resp.Request.URL != nil {
		loc = resp.Request.URL.String()
	}
	if tag := extractTagFromReleaseURL(loc); tag != "" {
		return ClientUpdateCheck{
			Version: tag,
			Release: &ClientRelease{TagName: tag},
		}, nil
	}
	return ClientUpdateCheck{}, fmt.Errorf("resolve latest release tag: HTTP %s", resp.Status)
}

func extractTagFromReleaseURL(raw string) string {
	const marker = "/releases/tag/"
	idx := strings.Index(raw, marker)
	if idx < 0 {
		return ""
	}
	tag := raw[idx+len(marker):]
	if q := strings.IndexAny(tag, "?#/"); q >= 0 {
		tag = tag[:q]
	}
	return strings.TrimSpace(tag)
}

func fetchClientManifest(ctx context.Context, client *http.Client, url string) (*ClientUpdateManifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "EDOProMod-Client-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download client update manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download client update manifest: HTTP %s", resp.Status)
	}
	var manifest ClientUpdateManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decode client update manifest: %w", err)
	}
	return &manifest, nil
}

func DownloadClientUpdate(ctx context.Context, root string, check ClientUpdateCheck, client *http.Client) (int, error) {
	if check.Manifest == nil || check.AssetURL == "" {
		return 0, fmt.Errorf("release %s does not publish an incremental update package", check.Version)
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, check.AssetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "EDOProMod-Client-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("download client update package: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download client update package: HTTP %s", resp.Status)
	}
	limit := check.Manifest.PackageSize
	if limit <= 0 || limit > maxClientUpdateBytes {
		return 0, fmt.Errorf("invalid update package size %d", limit)
	}
	archiveBytes, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return 0, fmt.Errorf("read client update package: %w", err)
	}
	if int64(len(archiveBytes)) != limit {
		return 0, fmt.Errorf("client update package size mismatch")
	}
	if !hashMatches(archiveBytes, check.Manifest.PackageSHA) {
		return 0, fmt.Errorf("client update package checksum mismatch")
	}

	files := make(map[string]ClientUpdateFile, len(check.Manifest.Files))
	var expandedTotal int64
	for _, file := range check.Manifest.Files {
		_, err := safeClientUpdatePath(root, file.Path)
		if err != nil {
			return 0, err
		}
		if file.Size < 0 || file.Size > maxClientUpdateBytes || len(file.SHA256) != 64 {
			return 0, fmt.Errorf("invalid update metadata for %s", file.Path)
		}
		if expandedTotal > maxClientUpdateBytes-file.Size {
			return 0, fmt.Errorf("client update expands beyond the supported size")
		}
		expandedTotal += file.Size
		relative := filepath.ToSlash(filepath.Clean(filepath.FromSlash(file.Path)))
		if _, duplicate := files[relative]; duplicate {
			return 0, fmt.Errorf("duplicate update manifest path %q", file.Path)
		}
		files[relative] = file
	}
	deletions := make([]string, 0, len(check.Manifest.Delete))
	for _, name := range check.Manifest.Delete {
		_, err := safeClientUpdatePath(root, name)
		if err != nil {
			return 0, err
		}
		relative := filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
		if _, conflict := files[relative]; conflict {
			return 0, fmt.Errorf("update manifest both changes and deletes %q", name)
		}
		deletions = append(deletions, filepath.ToSlash(filepath.Clean(filepath.FromSlash(name))))
	}
	archive, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		return 0, fmt.Errorf("open client update package: %w", err)
	}
	tmpRoot, err := os.MkdirTemp(root, ".client-update-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tmpRoot)
	seen := make(map[string]bool, len(files))
	for _, entry := range archive.File {
		name := filepath.ToSlash(filepath.Clean(filepath.FromSlash(entry.Name)))
		meta, ok := files[name]
		if !ok || seen[name] || entry.FileInfo().IsDir() {
			return 0, fmt.Errorf("unexpected or duplicate update file %q", entry.Name)
		}
		if entry.UncompressedSize64 != uint64(meta.Size) {
			return 0, fmt.Errorf("update file size mismatch for %s", name)
		}
		src, err := entry.Open()
		if err != nil {
			return 0, err
		}
		data, readErr := io.ReadAll(io.LimitReader(src, meta.Size+1))
		closeErr := src.Close()
		if readErr != nil {
			return 0, readErr
		}
		if closeErr != nil {
			return 0, closeErr
		}
		if int64(len(data)) != meta.Size || !hashMatches(data, meta.SHA256) {
			return 0, fmt.Errorf("update file checksum mismatch for %s", name)
		}
		stagedPath := filepath.Join(tmpRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(stagedPath), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(stagedPath, data, 0o755); err != nil {
			return 0, err
		}
		seen[name] = true
	}
	if len(seen) != len(files) {
		return 0, fmt.Errorf("update package is missing manifest files")
	}
	fileNames := make([]string, 0, len(files))
	for name := range files {
		fileNames = append(fileNames, name)
	}
	pending := pendingClientUpdate{Version: check.Version, Files: fileNames, Delete: deletions}
	metadata, err := json.Marshal(pending)
	if err != nil {
		return 0, err
	}
	pendingRoot := filepath.Join(root, ".client-update-pending")
	pendingMarker := filepath.Join(root, ".client-update-pending.json")
	if err := os.RemoveAll(pendingRoot); err != nil {
		return 0, err
	}
	if err := os.Remove(pendingMarker); err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	if err := os.Rename(tmpRoot, pendingRoot); err != nil {
		return 0, fmt.Errorf("stage client update: %w", err)
	}
	if err := os.WriteFile(pendingMarker, metadata, 0o600); err != nil {
		_ = os.RemoveAll(pendingRoot)
		return 0, fmt.Errorf("write staged update metadata: %w", err)
	}
	return len(fileNames) + len(deletions), nil
}

func safeClientUpdatePath(root, relative string) (string, error) {
	relative = strings.ReplaceAll(relative, "\\", "/")
	if relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, ":") {
		return "", fmt.Errorf("unsafe update path %q", relative)
	}
	cleanRel := filepath.Clean(filepath.FromSlash(relative))
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe update path %q", relative)
	}
	first := strings.ToLower(strings.Split(filepath.ToSlash(cleanRel), "/")[0])
	if first == ".client-update-pending" || first == ".client-update-pending.json" || first == "client-version.txt" || first == "client-update-error.txt" {
		return "", fmt.Errorf("update path uses a reserved client updater path")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(rootAbs, cleanRel)
	rel, err := filepath.Rel(rootAbs, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("update path escapes install root")
	}
	return full, nil
}

func hashMatches(data []byte, expected string) bool {
	expected = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(expected)), "sha256:")
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) == expected
}

func executablePath() string {
	path, _ := os.Executable()
	return path
}

// StartPendingClientUpdate hands a staged Windows delta to PowerShell before the UI starts.
// The helper waits for this process to exit, replaces changed files, then restarts the client.
func StartPendingClientUpdate(root string) (bool, error) {
	if runtime.GOOS != "windows" {
		return false, nil
	}
	exe := executablePath()
	if exe == "" {
		return false, nil
	}
	marker := filepath.Join(root, ".client-update-pending.json")
	pendingRoot := filepath.Join(root, ".client-update-pending")
	if !nonEmptyFile(marker) {
		return false, nil
	}
	script := `param([string]$Target, [string]$Root, [string]$Marker, [string]$Pending, [int]$WaitPid)
$ErrorActionPreference = 'Stop'
function Resolve-UpdatePath([string]$Base, [string]$Relative) {
  if ([IO.Path]::IsPathRooted($Relative) -or $Relative.Contains(':')) { throw "Unsafe update path" }
  $basePath = [IO.Path]::GetFullPath($Base).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
  $fullPath = [IO.Path]::GetFullPath((Join-Path $Base $Relative))
  if (-not $fullPath.StartsWith($basePath, [StringComparison]::OrdinalIgnoreCase)) { throw "Update path escapes install directory" }
  return $fullPath
}
try {
  Wait-Process -Id $WaitPid -ErrorAction SilentlyContinue
  $update = Get-Content -LiteralPath $Marker -Raw | ConvertFrom-Json
  $applied = @()
  $versionPath = Join-Path $Root 'client-version.txt'
  $hadVersion = Test-Path -LiteralPath $versionPath
  $oldVersion = if ($hadVersion) { [IO.File]::ReadAllText($versionPath) } else { '' }
  try {
    foreach ($relative in $update.files) {
      $destination = Resolve-UpdatePath $Root $relative
      $source = Resolve-UpdatePath $Pending $relative
      if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw "Staged file is missing" }
      $null = New-Item -ItemType Directory -Force -Path (Split-Path -Parent $destination)
      $backup = $destination + '.update-backup'
      if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force }
      $hadOriginal = Test-Path -LiteralPath $destination
      if ($hadOriginal) { Move-Item -LiteralPath $destination -Destination $backup }
      try { Move-Item -LiteralPath $source -Destination $destination }
      catch {
        if ($hadOriginal -and (Test-Path -LiteralPath $backup)) { Move-Item -LiteralPath $backup -Destination $destination }
        throw
      }
      $applied += [PSCustomObject]@{ Destination = $destination; Backup = $backup; HadOriginal = $hadOriginal }
    }
    foreach ($relative in $update.delete) {
      $destination = Resolve-UpdatePath $Root $relative
      if (Test-Path -LiteralPath $destination) {
        $backup = $destination + '.update-backup'
        if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force }
        Move-Item -LiteralPath $destination -Destination $backup
        $applied += [PSCustomObject]@{ Destination = $destination; Backup = $backup; HadOriginal = $true }
      }
    }
    [IO.File]::WriteAllText($versionPath, ($update.version + [Environment]::NewLine))
    foreach ($item in $applied) { if (Test-Path -LiteralPath $item.Backup) { Remove-Item -LiteralPath $item.Backup -Force -ErrorAction SilentlyContinue } }
    Remove-Item -LiteralPath $Pending -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $Marker -Force -ErrorAction SilentlyContinue
    Start-Process -FilePath $Target
  } catch {
    for ($i = $applied.Count - 1; $i -ge 0; $i--) {
      $item = $applied[$i]
      if (Test-Path -LiteralPath $item.Destination) { Remove-Item -LiteralPath $item.Destination -Force }
      if ($item.HadOriginal -and (Test-Path -LiteralPath $item.Backup)) { Move-Item -LiteralPath $item.Backup -Destination $item.Destination }
    }
    if ($hadVersion) { [IO.File]::WriteAllText($versionPath, $oldVersion) }
    elseif (Test-Path -LiteralPath $versionPath) { Remove-Item -LiteralPath $versionPath -Force }
    Set-Content -LiteralPath (Join-Path $Root 'client-update-error.txt') -Value $_.Exception.Message
    Move-Item -LiteralPath $Marker -Destination ($Marker + '.failed') -Force
    Start-Process -FilePath $Target
  }
} catch {
  Set-Content -LiteralPath (Join-Path $Root 'client-update-error.txt') -Value $_.Exception.Message
  if (Test-Path -LiteralPath $Marker) { Move-Item -LiteralPath $Marker -Destination ($Marker + '.failed') -Force }
  Start-Process -FilePath $Target
} finally { Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue }
`
	scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("edopromod-update-%d.ps1", os.Getpid()))
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return false, err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath, "-Target", exe, "-Root", root, "-Marker", marker, "-Pending", pendingRoot, "-WaitPid", fmt.Sprint(os.Getpid()))
	ConfigureHiddenCmd(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return false, err
	}
	return true, nil
}
