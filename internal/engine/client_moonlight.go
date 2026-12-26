package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/local/warplink/internal/auth"
)

type StreamOptions struct {
	HostAddr            string
	BasePort            int
	AppName             string
	Preset              auth.StreamPreset
	ForceAbsoluteMouse  bool
	DisplayModeOverride string
}

// ActiveMoonlightStream tracks one running Moonlight.exe window (supports multi-monitor).
type ActiveMoonlightStream struct {
	DisplayID  string
	DisplayIdx uint8
	Cmd        *exec.Cmd
	PID        int
	BasePort   int
	LocalIP    string
	StreamW    int
	StreamH    int
}

// MoonlightRunner launches portable moonlight-qt with cmd.Dir set to the runtime
// folder so QDir::currentPath()/portable.dat enables portable INI storage.
type MoonlightRunner struct {
	runtimeDir string
	exePath    string

	pairMu  sync.Mutex
	mu      sync.Mutex
	streams map[string]*ActiveMoonlightStream
}

func NewMoonlightRunner(runtimeDir string) *MoonlightRunner {
	return &MoonlightRunner{
		runtimeDir: runtimeDir,
		exePath:    filepath.Join(runtimeDir, "Moonlight.exe"),
		streams:    make(map[string]*ActiveMoonlightStream),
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
	if dm := strings.TrimSpace(opts.DisplayModeOverride); dm != "" {
		args = append(args, "--display-mode", dm)
	} else if p.DisplayMode != "" {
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
	if opts.ForceAbsoluteMouse || p.AbsoluteMouse {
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

// PortableINIPath returns the QSettings INI path used by portable moonlight-qt.
func (m *MoonlightRunner) PortableINIPath() string {
	return filepath.Join(m.runtimeDir, "Moonlight Game Streaming Project", "Moonlight.ini")
}

// PruneStaleHosts cleans stale or duplicate entries from the [hosts] section of
// Moonlight.ini (e.g. old UUIDs on 127.0.0.2, mDNS-discovered 26.x.x.x entries, or
// empty-cert entries) while keeping [General] (client cert/key) and any valid paired
// entry matching activeUUID intact.
func (m *MoonlightRunner) PruneStaleHosts(localIP, activeUUID string) error {
	m.pairMu.Lock()
	defer m.pairMu.Unlock()
	iniPath := m.PortableINIPath()
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var out []string
	inHosts := false
	type hostEntry struct {
		idx   int
		lines []string
		props map[string]string
	}
	entries := make(map[int]*hostEntry)
	var otherHostLines []string

	flushHosts := func() {
		if len(entries) == 0 && len(otherHostLines) == 0 {
			return
		}
		ids := make([]int, 0, len(entries))
		for id := range entries {
			ids = append(ids, id)
		}
		sort.Ints(ids)

		kept := make([]*hostEntry, 0, len(ids))
		seenActive := false
		for _, id := range ids {
			e := entries[id]
			uuid := strings.TrimSpace(e.props["uuid"])
			manAddr := strings.TrimSpace(e.props["manualaddress"])
			locAddr := strings.TrimSpace(e.props["localaddress"])
			srvCert := strings.TrimSpace(e.props["srvcert"])
			emptyCert := srvCert == "" || strings.Contains(srvCert, `BEGIN CERTIFICATE-----\n-----END CERTIFICATE`)

			isActive := activeUUID != "" && strings.EqualFold(uuid, activeUUID)
			if isActive {
				if seenActive {
					continue
				}
				seenActive = true
				kept = append(kept, e)
				continue
			}

			// Drop entries colliding with our loopback proxy, Radmin mDNS duplicates, or unpaired ghosts.
			if emptyCert || (localIP != "" && manAddr == localIP) || strings.HasPrefix(locAddr, "26.") {
				continue
			}
			kept = append(kept, e)
		}

		for _, ol := range otherHostLines {
			if strings.HasPrefix(ol, "size=") {
				continue
			}
			out = append(out, ol)
		}
		for newIdx, e := range kept {
			prefix := strconv.Itoa(newIdx+1) + `\`
			oldPrefix := strconv.Itoa(e.idx) + `\`
			for _, l := range e.lines {
				out = append(out, prefix+strings.TrimPrefix(l, oldPrefix))
			}
		}
		out = append(out, fmt.Sprintf("size=%d", len(kept)))
		entries = make(map[int]*hostEntry)
		otherHostLines = nil
	}

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") {
			if inHosts {
				flushHosts()
				inHosts = false
			}
			out = append(out, line)
			if strings.EqualFold(trim, "[hosts]") {
				inHosts = true
			}
			continue
		}
		if !inHosts {
			out = append(out, line)
			continue
		}
		if trim == "" {
			continue
		}
		if slash := strings.IndexByte(line, '\\'); slash > 0 {
			if idx, convErr := strconv.Atoi(line[:slash]); convErr == nil && idx > 0 {
				e := entries[idx]
				if e == nil {
					e = &hostEntry{idx: idx, props: make(map[string]string)}
					entries[idx] = e
				}
				e.lines = append(e.lines, line)
				rest := line[slash+1:]
				if eq := strings.IndexByte(rest, '='); eq > 0 {
					e.props[strings.ToLower(rest[:eq])] = rest[eq+1:]
				}
				continue
			}
		}
		otherHostLines = append(otherHostLines, line)
	}
	if inHosts {
		flushHosts()
	}

	newContent := strings.Join(out, "\n")
	if newContent == strings.ReplaceAll(string(raw), "\r\n", "\n") {
		return nil
	}
	return os.WriteFile(iniPath, []byte(newContent), 0o644)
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
	m.pairMu.Lock()
	defer m.pairMu.Unlock()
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

func parseResolutionWH(res string) (int, int) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(res)), "x")
	if len(parts) != 2 {
		return 1920, 1080
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 1920, 1080
	}
	return w, h
}

// StartStream starts the primary Moonlight window (kept for single-monitor callers).
func (m *MoonlightRunner) StartStream(ctx context.Context, opts StreamOptions) (*exec.Cmd, error) {
	_, cmd, err := m.startStreamInternal(ctx, "primary", 0, opts)
	return cmd, err
}

// StartStreamForDisplay starts a Moonlight window tracked under displayID and returns its PID.
func (m *MoonlightRunner) StartStreamForDisplay(ctx context.Context, displayID string, displayIdx uint8, opts StreamOptions) (int, error) {
	pid, _, err := m.startStreamInternal(ctx, displayID, displayIdx, opts)
	return pid, err
}

func (m *MoonlightRunner) startStreamInternal(ctx context.Context, displayID string, displayIdx uint8, opts StreamOptions) (int, *exec.Cmd, error) {
	if !m.IsInstalled() {
		return 0, nil, fmt.Errorf("Moonlight.exe not found at %s", m.exePath)
	}
	if err := m.EnsurePortableMarker(); err != nil {
		return 0, nil, err
	}
	if displayID == "" {
		displayID = "primary"
	}
	// Replace any existing process for the same displayID.
	m.StopStreamForDisplay(displayID)

	args := BuildStreamArgs(opts)
	cmd := exec.CommandContext(ctx, m.exePath, args...)
	cmd.Dir = m.runtimeDir
	if err := cmd.Start(); err != nil {
		return 0, nil, fmt.Errorf("failed to start Moonlight: %w", err)
	}
	_ = AssignPIDToJob(cmd.Process.Pid)
	sw, sh := parseResolutionWH(opts.Preset.Resolution)
	st := &ActiveMoonlightStream{
		DisplayID:  displayID,
		DisplayIdx: displayIdx,
		Cmd:        cmd,
		PID:        cmd.Process.Pid,
		BasePort:   opts.BasePort,
		LocalIP:    opts.HostAddr,
		StreamW:    sw,
		StreamH:    sh,
	}

	m.mu.Lock()
	if m.streams == nil {
		m.streams = make(map[string]*ActiveMoonlightStream)
	}
	m.streams[displayID] = st
	m.mu.Unlock()

	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		if cur := m.streams[displayID]; cur == st {
			delete(m.streams, displayID)
		}
		m.mu.Unlock()
	}()
	return st.PID, cmd, nil
}

func (m *MoonlightRunner) StopStreamForDisplay(displayID string) {
	m.mu.Lock()
	st := m.streams[displayID]
	delete(m.streams, displayID)
	m.mu.Unlock()
	if st != nil && st.Cmd != nil && st.Cmd.Process != nil {
		_ = st.Cmd.Process.Kill()
	}
}

func (m *MoonlightRunner) StopAllStreams() {
	m.mu.Lock()
	var procs []*exec.Cmd
	for id, st := range m.streams {
		if st != nil && st.Cmd != nil {
			procs = append(procs, st.Cmd)
		}
		delete(m.streams, id)
	}
	m.mu.Unlock()
	for _, cmd := range procs {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

func (m *MoonlightRunner) ActiveStreams() []*ActiveMoonlightStream {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*ActiveMoonlightStream, 0, len(m.streams))
	for _, st := range m.streams {
		cp := *st
		out = append(out, &cp)
	}
	return out
}

func (m *MoonlightRunner) StopStream() {
	m.StopAllStreams()
}

func formatTarget(hostAddr string, basePort int) string {
	if basePort <= 0 || basePort == 47989 {
		return hostAddr
	}
	return fmt.Sprintf("%s:%d", hostAddr, basePort)
}
