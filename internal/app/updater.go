package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// AppVersion can be overridden at build time via -ldflags "-X github.com/local/warplink/internal/app.AppVersion=v0.1.7".
var AppVersion = "v0.1.7"

const githubUpdateRepo = "Deks61/warplink"

type UpdateInfo struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	Available      bool   `json:"available"`
	DownloadURL    string `json:"download_url"`
	ReleaseURL     string `json:"release_url"`
	Notes          string `json:"notes"`
}

// CleanupOldExecutable removes leftover .old binary from a previous self-update.
func CleanupOldExecutable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
	_ = os.Remove(exe + ".new")
}

func (s *WarpLinkService) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{
		CurrentVersion: AppVersion,
		LatestVersion:  AppVersion,
	}

	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", githubUpdateRepo), nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WarpLink/"+AppVersion)

	cli := &http.Client{Timeout: 10 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return info, fmt.Errorf("не удалось проверить обновления: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("GitHub API вернул HTTP %d", resp.StatusCode)
	}

	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return info, err
	}

	info.LatestVersion = rel.TagName
	info.ReleaseURL = rel.HTMLURL
	info.Notes = rel.Body
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "warplink-desktop.exe") {
			info.DownloadURL = a.BrowserDownloadURL
			break
		}
	}
	if rel.TagName != "" && rel.TagName != AppVersion && info.DownloadURL != "" {
		info.Available = true
	}
	return info, nil
}

// ApplyUpdate downloads the latest warplink-desktop.exe, atomically swaps it in place
// using Windows rename semantics (cur -> cur.old, new -> cur), relaunches it, and exits.
func (s *WarpLinkService) ApplyUpdate() error {
	info, err := s.CheckUpdate()
	if err != nil {
		return err
	}
	if !info.Available || info.DownloadURL == "" {
		return fmt.Errorf("у тебя уже последняя версия (%s)", AppVersion)
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("не удалось определить путь к exe: %w", err)
	}
	newPath := exePath + ".new"
	oldPath := exePath + ".old"

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   5,
		Message:   fmt.Sprintf("Скачивание WarpLink %s...", info.LatestVersion),
	})

	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.DownloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "WarpLink/"+AppVersion)

	cli := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка загрузки обновления: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервер вернул HTTP %d при загрузке", resp.StatusCode)
	}

	out, err := os.Create(newPath)
	if err != nil {
		return fmt.Errorf("не удалось создать %s: %w", newPath, err)
	}

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1
	var header [2]byte
	headerRead := false

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if !headerRead && n >= 2 {
				header[0], header[1] = buf[0], buf[1]
				headerRead = true
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				_ = os.Remove(newPath)
				return werr
			}
			written += int64(n)
			if total > 0 {
				pct := 5 + int((written*85)/total)
				if pct != lastPct {
					lastPct = pct
					s.emitEvent("setup:progress", SetupProgressEvent{
						Component: "updater",
						Percent:   pct,
						Message:   fmt.Sprintf("Обновление %s: %.1f / %.1f МБ", info.LatestVersion, float64(written)/(1024*1024), float64(total)/(1024*1024)),
					})
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			_ = os.Remove(newPath)
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(newPath)
		return err
	}

	// Validate Windows PE ("MZ") magic and minimum size (> 1 MB).
	if written < 1024*1024 || header[0] != 'M' || header[1] != 'Z' {
		_ = os.Remove(newPath)
		return fmt.Errorf("скачанный файл повреждён (размер %d байт)", written)
	}

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   95,
		Message:   "Применение обновления и перезапуск...",
	})

	// Stop child processes cleanly before swapping exe.
	s.DisconnectClient()
	s.StopHosting()
	s.StopLocalServer()

	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("не удалось заменить текущий exe: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		// Rollback if swap failed.
		_ = os.Rename(oldPath, exePath)
		return fmt.Errorf("ошибка установки нового exe: %w", err)
	}

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   100,
		Message:   "Перезапуск WarpLink " + info.LatestVersion + "...",
	})

	cmd := exec.Command(exePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("обновление установлено, но не удалось перезапустить: %w", err)
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}()
	return nil
}
