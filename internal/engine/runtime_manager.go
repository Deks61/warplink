package engine

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type RuntimeStatus struct {
	MoonlightInstalled bool   `json:"moonlight_installed"`
	MoonlightPath      string `json:"moonlight_path"`
	ApolloInstalled    bool   `json:"apollo_installed"`
	ApolloPath         string `json:"apollo_path"`
	SunshineInstalled  bool   `json:"sunshine_installed"`
	SunshinePath       string `json:"sunshine_path"`
	ActiveHostEngine   string `json:"active_host_engine"` // "apollo" | "sunshine" | ""
	ActiveHostPath     string `json:"active_host_path"`
	ViGEmBusInstalled  bool   `json:"vigembus_installed"`
	SudoVDAInstalled   bool   `json:"sudovda_installed"`
	RuntimeDir         string `json:"runtime_dir"`
}

type ProgressFunc func(component string, percent int, message string)

type RuntimeManager struct {
	baseDir      string
	moonlightDir string
	sunshineDir  string
	downloadsDir string
	httpClient   *http.Client
}

func NewRuntimeManager(baseDir string) *RuntimeManager {
	return &RuntimeManager{
		baseDir:      baseDir,
		moonlightDir: filepath.Join(baseDir, "runtime", "moonlight"),
		sunshineDir:  filepath.Join(baseDir, "runtime", "sunshine"),
		downloadsDir: filepath.Join(baseDir, "runtime", "downloads"),
		httpClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}
}

func (rm *RuntimeManager) MoonlightDir() string { return rm.moonlightDir }
func (rm *RuntimeManager) HostDir() string      { return filepath.Join(rm.baseDir, "host") }

func (rm *RuntimeManager) Detect(preferredMode string) RuntimeStatus {
	st := RuntimeStatus{
		RuntimeDir: filepath.Join(rm.baseDir, "runtime"),
	}

	mlExe := filepath.Join(rm.moonlightDir, "Moonlight.exe")
	if fileExists(mlExe) {
		st.MoonlightInstalled = true
		st.MoonlightPath = mlExe
	}

	// Apollo search paths
	apolloCandidates := []string{
		`C:\Program Files\Apollo\sunshine.exe`,
		`C:\Program Files\Apollo\apollo.exe`,
		filepath.Join(rm.baseDir, "runtime", "apollo", "sunshine.exe"),
	}
	for _, c := range apolloCandidates {
		if fileExists(c) {
			st.ApolloInstalled = true
			st.ApolloPath = c
			break
		}
	}

	// Sunshine search paths (portable first, then system)
	sunshineCandidates := []string{
		filepath.Join(rm.sunshineDir, "sunshine.exe"),
		filepath.Join(rm.sunshineDir, "Sunshine", "sunshine.exe"),
		`C:\Program Files\Sunshine\sunshine.exe`,
	}
	for _, c := range sunshineCandidates {
		if fileExists(c) {
			st.SunshineInstalled = true
			st.SunshinePath = c
			break
		}
	}

	switch preferredMode {
	case "sunshine":
		if st.SunshineInstalled {
			st.ActiveHostEngine = "sunshine"
			st.ActiveHostPath = st.SunshinePath
		} else if st.ApolloInstalled {
			st.ActiveHostEngine = "apollo"
			st.ActiveHostPath = st.ApolloPath
		}
	default: // "auto" or "apollo"
		if st.ApolloInstalled {
			st.ActiveHostEngine = "apollo"
			st.ActiveHostPath = st.ApolloPath
		} else if st.SunshineInstalled {
			st.ActiveHostEngine = "sunshine"
			st.ActiveHostPath = st.SunshinePath
		}
	}

	st.ViGEmBusInstalled = detectDriver("ViGEmBus")
	st.SudoVDAInstalled = detectDriver("SudoVDA")
	return st
}

func (rm *RuntimeManager) InstallMoonlightPortable(ctx context.Context, onProgress ProgressFunc) (string, error) {
	if onProgress != nil {
		onProgress("moonlight", 5, "Поиск последнего релиза Moonlight-qt...")
	}
	dlURL, err := rm.findLatestGitHubAsset(ctx, "moonlight-stream/moonlight-qt", func(name string) bool {
		low := strings.ToLower(name)
		return strings.Contains(low, "portable") && strings.Contains(low, "x64") && strings.HasSuffix(low, ".zip")
	})
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(rm.downloadsDir, 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(rm.downloadsDir, "MoonlightPortable-x64.zip")
	if err := rm.downloadFile(ctx, dlURL, zipPath, "moonlight", onProgress); err != nil {
		return "", err
	}

	if onProgress != nil {
		onProgress("moonlight", 88, "Распаковка Moonlight Portable...")
	}
	if err := extractZip(zipPath, rm.moonlightDir); err != nil {
		return "", err
	}
	runner := NewMoonlightRunner(rm.moonlightDir)
	if err := runner.EnsurePortableMarker(); err != nil {
		return "", err
	}
	_ = os.Remove(zipPath)
	if onProgress != nil {
		onProgress("moonlight", 100, "Moonlight Portable готов")
	}
	return runner.ExePath(), nil
}

func (rm *RuntimeManager) InstallSunshinePortable(ctx context.Context, onProgress ProgressFunc) (string, error) {
	if onProgress != nil {
		onProgress("sunshine", 5, "Поиск последнего релиза Sunshine Portable...")
	}
	dlURL, err := rm.findLatestGitHubAsset(ctx, "LizardByte/Sunshine", func(name string) bool {
		low := strings.ToLower(name)
		return strings.Contains(low, "windows") && strings.Contains(low, "portable") && strings.HasSuffix(low, ".zip")
	})
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(rm.downloadsDir, 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(rm.downloadsDir, "SunshinePortable.zip")
	if err := rm.downloadFile(ctx, dlURL, zipPath, "sunshine", onProgress); err != nil {
		return "", err
	}

	if onProgress != nil {
		onProgress("sunshine", 88, "Распаковка Sunshine Portable...")
	}
	if err := extractZip(zipPath, rm.sunshineDir); err != nil {
		return "", err
	}
	_ = os.Remove(zipPath)

	exe := filepath.Join(rm.sunshineDir, "sunshine.exe")
	if !fileExists(exe) {
		nested := filepath.Join(rm.sunshineDir, "Sunshine", "sunshine.exe")
		if fileExists(nested) {
			exe = nested
		}
	}
	if onProgress != nil {
		onProgress("sunshine", 100, "Sunshine Portable готов")
	}
	return exe, nil
}

// DownloadAndLaunchApollo downloads the latest Apollo Windows installer (.exe) and starts it.
func (rm *RuntimeManager) DownloadAndLaunchApollo(ctx context.Context, onProgress ProgressFunc) (string, error) {
	if onProgress != nil {
		onProgress("apollo", 5, "Поиск последнего релиза Apollo...")
	}
	dlURL, err := rm.findLatestGitHubAsset(ctx, "ClassicOldSong/Apollo", func(name string) bool {
		low := strings.ToLower(name)
		return strings.HasSuffix(low, ".exe") && strings.Contains(low, "apollo")
	})
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(rm.downloadsDir, 0o755); err != nil {
		return "", err
	}
	installerPath := filepath.Join(rm.downloadsDir, "ApolloInstaller.exe")
	if err := rm.downloadFile(ctx, dlURL, installerPath, "apollo", onProgress); err != nil {
		return "", err
	}

	if onProgress != nil {
		onProgress("apollo", 98, "Запуск установщика Apollo (требуется UAC)...")
	}
	cmd := exec.Command("cmd", "/c", "start", "", installerPath)
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		return installerPath, fmt.Errorf("failed to launch installer %s: %w", installerPath, err)
	}
	if onProgress != nil {
		onProgress("apollo", 100, "Установщик Apollo запущен — завершите установку")
	}
	return installerPath, nil
}

func (rm *RuntimeManager) findLatestGitHubAsset(ctx context.Context, repo string, match func(string) bool) (string, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WarpLink/0.1")

	resp, err := rm.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github API %s returned HTTP %d", repo, resp.StatusCode)
	}

	var rel struct {
		Assets []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", err
	}
	for _, a := range rel.Assets {
		if match(a.Name) {
			return a.BrowserDownloadURL, nil
		}
	}
	return "", fmt.Errorf("matching asset not found in %s latest release", repo)
}

func (rm *RuntimeManager) downloadFile(ctx context.Context, url, dstPath, component string, onProgress ProgressFunc) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "WarpLink/0.1")

	resp, err := rm.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed HTTP %d for %s", resp.StatusCode, url)
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			if onProgress != nil && total > 0 {
				pct := 10 + int((written*75)/total)
				if pct != lastPct {
					lastPct = pct
					onProgress(component, pct, fmt.Sprintf("Загрузка: %.1f / %.1f МБ", float64(written)/(1024*1024), float64(total)/(1024*1024)))
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	return nil
}

func extractZip(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	cleanDst := filepath.Clean(dst) + string(os.PathSeparator)
	for _, f := range r.File {
		target := filepath.Join(dst, f.Name)
		// Guard against Zip Slip path traversal.
		if !strings.HasPrefix(filepath.Clean(target), cleanDst) && filepath.Clean(target) != filepath.Clean(dst) {
			return fmt.Errorf("illegal path in zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, f.Mode()); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
