package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/local/warplink/internal/auth"
)

type StreamOptions struct {
	HostAddr string
	BasePort int
	AppName  string
	Preset   auth.StreamPreset
}

// MoonlightRunner launches portable moonlight-qt with cmd.Dir set to the runtime
// folder so QDir::currentPath()/portable.dat enables portable INI storage.
type MoonlightRunner struct {
	runtimeDir string
	exePath    string

	mu        sync.Mutex
	activeCmd *exec.Cmd
}

func NewMoonlightRunner(runtimeDir string) *MoonlightRunner {
	return &MoonlightRunner{
		runtimeDir: runtimeDir,
		exePath:    filepath.Join(runtimeDir, "Moonlight.exe"),
	}
}

func (m *MoonlightRunner) ExePath() string {
	return m.exePath
}

func (m *MoonlightRunner) RuntimeDir() string {
	return m.runtimeDir
}

func (m *MoonlightRunner) IsInstalled() bool {
	_, err := os.Stat(m.exePath)
	return err == nil
}

func (m *MoonlightRunner) EnsurePortableMarker() error {
	if err := os.MkdirAll(m.runtimeDir, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(m.runtimeDir, "portable.dat")
	if _, err := os.Stat(marker); err == nil {
		return nil
	}
	return os.WriteFile(marker, nil, 0o644)
}

func BuildPairArgs(hostAddr string, basePort int, pin string) ([]string, error) {
	if len(pin) != 4 {
		return nil, fmt.Errorf("pin must be exactly 4 digits, got %q", pin)
	}
	for i := 0; i < 4; i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return nil, fmt.Errorf("pin must contain only digits, got %q", pin)
		}
	}
	target := formatTarget(hostAddr, basePort)
	return []string{"pair", "--pin", pin, target}, nil
}

func BuildStreamArgs(opts StreamOptions) []string {
	args := []string{"stream"}
	p := opts.Preset

	if res := strings.TrimSpace(p.Resolution); res != "" {
		switch res {
		case "1280x720":
			args = append(args, "--720")
		case "1920x1080":
			args = append(args, "--1080")
		case "2560x1440":
			args = append(args, "--1440")
		case "3840x2160":
			args = append(args, "--4K")
		default:
			args = append(args, "--resolution", res)
		}
	}
	if p.FPS >= 10 && p.FPS <= 480 {
		args = append(args, "--fps", strconv.Itoa(p.FPS))
	}
	if p.BitrateKbps >= 500 {
		args = append(args, "--bitrate", strconv.Itoa(p.BitrateKbps))
	}
	if p.VideoCodec != "" && p.VideoCodec != "auto" {
		args = append(args, "--video-codec", p.VideoCodec)
	} else {
		args = append(args, "--video-codec", "auto")
	}
	if p.DisplayMode != "" {
		args = append(args, "--display-mode", p.DisplayMode)
	}
	if p.AudioConfig != "" {
		args = append(args, "--audio-config", p.AudioConfig)
	}
	// Keep Moonlight UDP packet size safely below our 1360 B AmneziaWG netstack MTU.
	args = append(args, "--packet-size", "1200")
	args = append(args, "--quit-after")
	// Keep host speakers/headphones active (Parsec-like co-op/screen-share) so Apollo
	// does not switch Windows default audio to Steam Streaming Speakers and mute the host.
	args = append(args, "--audio-on-host")

	if p.MultiController {
		args = append(args, "--multi-controller")
	} else {
		args = append(args, "--no-multi-controller")
	}
	if p.PerformanceOverlay {
		args = append(args, "--performance-overlay")
	} else {
		args = append(args, "--no-performance-overlay")
	}
	if p.AbsoluteMouse {
		args = append(args, "--absolute-mouse")
	} else {
		args = append(args, "--no-absolute-mouse")
	}
	if p.HDR {
		args = append(args, "--hdr")
	} else {
		args = append(args, "--no-hdr")
	}

	appName := strings.TrimSpace(opts.AppName)
	if appName == "" {
		appName = "Desktop"
	}
	args = append(args, formatTarget(opts.HostAddr, opts.BasePort), appName)
	return args
}

func (m *MoonlightRunner) NewPairCmd(ctx context.Context, hostAddr string, basePort int, pin string) (*exec.Cmd, error) {
	args, err := BuildPairArgs(hostAddr, basePort, pin)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, m.exePath, args...)
	cmd.Dir = m.runtimeDir
	hideConsole(cmd)
	return cmd, nil
}

// IsPaired checks whether Moonlight is already paired with hostAddr:basePort
// by running `Moonlight.exe list <target>` silently. Returns true on exit 0.
func (m *MoonlightRunner) IsPaired(ctx context.Context, hostAddr string, basePort int) bool {
	if !m.IsInstalled() {
		return false
	}
	if err := m.EnsurePortableMarker(); err != nil {
		return false
	}
	lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(lctx, m.exePath, "list", formatTarget(hostAddr, basePort))
	cmd.Dir = m.runtimeDir
	hideConsole(cmd)
	return cmd.Run() == nil
}

func (m *MoonlightRunner) Pair(ctx context.Context, hostAddr string, basePort int, pin string) error {
	if !m.IsInstalled() {
		return fmt.Errorf("Moonlight.exe not found at %s", m.exePath)
	}
	if err := m.EnsurePortableMarker(); err != nil {
		return err
	}
	cmd, err := m.NewPairCmd(ctx, hostAddr, basePort, pin)
	if err != nil {
		return err
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("moonlight pair failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *MoonlightRunner) StartStream(ctx context.Context, opts StreamOptions) (*exec.Cmd, error) {
	if !m.IsInstalled() {
		return nil, fmt.Errorf("Moonlight.exe not found at %s", m.exePath)
	}
	if err := m.EnsurePortableMarker(); err != nil {
		return nil, err
	}
	args := BuildStreamArgs(opts)
	cmd := exec.CommandContext(ctx, m.exePath, args...)
	cmd.Dir = m.runtimeDir
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start Moonlight: %w", err)
	}

	m.mu.Lock()
	m.activeCmd = cmd
	m.mu.Unlock()
	return cmd, nil
}

func (m *MoonlightRunner) StopStream() {
	m.mu.Lock()
	cmd := m.activeCmd
	m.activeCmd = nil
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func formatTarget(hostAddr string, basePort int) string {
	if basePort <= 0 || basePort == 47989 {
		return hostAddr
	}
	return fmt.Sprintf("%s:%d", hostAddr, basePort)
}
