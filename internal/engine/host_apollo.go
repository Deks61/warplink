package engine

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/local/warplink/internal/protocol"
)

// Apollo permission bit flags (ClassicOldSong/Apollo src/crypto.h).
const (
	ApolloPermInputController uint32 = 0x00000100
	ApolloPermInputTouch      uint32 = 0x00000200
	ApolloPermInputPen        uint32 = 0x00000400
	ApolloPermInputMouse      uint32 = 0x00000800
	ApolloPermInputKbd        uint32 = 0x00001000
	ApolloPermClipboardSet    uint32 = 0x00010000
	ApolloPermClipboardRead   uint32 = 0x00020000
	ApolloPermFileUpload      uint32 = 0x00040000
	ApolloPermFileDownload    uint32 = 0x00080000
	ApolloPermServerCmd       uint32 = 0x00100000
	ApolloPermList            uint32 = 0x01000000
	ApolloPermView            uint32 = 0x02000000
	ApolloPermLaunch          uint32 = 0x04000000
)

func ApolloPermMaskForGuest(p protocol.GuestPermissions) uint32 {
	mask := ApolloPermList | ApolloPermView | ApolloPermLaunch
	if p.Gamepad {
		mask |= ApolloPermInputController
	}
	if p.Mouse {
		mask |= ApolloPermInputMouse | ApolloPermInputTouch | ApolloPermInputPen
	}
	if p.Keyboard {
		mask |= ApolloPermInputKbd | ApolloPermClipboardSet | ApolloPermClipboardRead
	}
	return mask
}

func ApolloPermMaskForPreset(preset protocol.PermissionPreset) uint32 {
	return ApolloPermMaskForGuest(protocol.PermissionsForPreset(preset))
}

type HostConfigOptions struct {
	BasePort        int
	HostDir         string
	CredentialsFile string
	AdminUser       string
	AdminPass       string
	AppName         string
	PacketSize      int
	OutputName      string
	InstanceName    string
}

// GenerateSunshineConfig renders an isolated Apollo/Sunshine configuration
// with all writable state, certs, apps, and logs redirected to opts.HostDir
// so Apollo never fails with Permission Denied in C:\Program Files\Apollo\config.
func GenerateSunshineConfig(opts HostConfigOptions) string {
	basePort := opts.BasePort
	if basePort < 1029 || basePort > 65500 {
		basePort = 48200
	}
	hostDir := opts.HostDir
	if hostDir == "" {
		hostDir = "."
	}
	credFile := opts.CredentialsFile
	if credFile == "" {
		credFile = filepath.Join(hostDir, "sunshine_creds.json")
	}
	stateFile := filepath.Join(hostDir, "sunshine_state.json")
	appsFile := filepath.Join(hostDir, "apps.json")
	pkeyFile := filepath.Join(hostDir, "cakey.pem")
	certFile := filepath.Join(hostDir, "cacert.pem")
	logFile := filepath.Join(hostDir, "sunshine.log")

	var b strings.Builder
	fmt.Fprintf(&b, "port = %d\n", basePort)
	fmt.Fprintf(&b, "address_family = ipv4\n")
	fmt.Fprintf(&b, "origin_web_ui_allowed = pc\n")
	fmt.Fprintf(&b, "upnp = disabled\n")
	fmt.Fprintf(&b, "enable_discovery = disabled\n")
	fmt.Fprintf(&b, "system_tray = disabled\n")
	fmt.Fprintf(&b, "install_steam_audio_drivers = disabled\n")
	fmt.Fprintf(&b, "keep_sink_default = disabled\n")
	fmt.Fprintf(&b, "mouse = enabled\n")
	fmt.Fprintf(&b, "keyboard = enabled\n")
	fmt.Fprintf(&b, "gamepad = enabled\n")
	fmt.Fprintf(&b, "min_log_level = info\n")
	fmt.Fprintf(&b, "credentials_file = %s\n", filepath.ToSlash(credFile))
	fmt.Fprintf(&b, "file_state = %s\n", filepath.ToSlash(stateFile))
	fmt.Fprintf(&b, "file_apps = %s\n", filepath.ToSlash(appsFile))
	fmt.Fprintf(&b, "pkey = %s\n", filepath.ToSlash(pkeyFile))
	fmt.Fprintf(&b, "cert = %s\n", filepath.ToSlash(certFile))
	fmt.Fprintf(&b, "log_path = %s\n", filepath.ToSlash(logFile))
	if out := strings.TrimSpace(opts.OutputName); out != "" {
		fmt.Fprintf(&b, "output_name = %s\n", out)
	}
	if inst := strings.TrimSpace(opts.InstanceName); inst != "" {
		fmt.Fprintf(&b, "sunshine_name = %s\n", inst)
	}
	return b.String()
}

// FlexUint32 unmarshals a uint32 encoded as either a JSON number (50331648),
// a JSON string ("50331648" or ""), or null (as Apollo 0.4+ may emit strings).
type FlexUint32 uint32

func (f *FlexUint32) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		str = strings.TrimSpace(str)
		if str == "" {
			*f = 0
			return nil
		}
		var v uint64
		if _, err := fmt.Sscanf(str, "%d", &v); err != nil {
			return fmt.Errorf("invalid uint32 string %q: %w", str, err)
		}
		*f = FlexUint32(v)
		return nil
	}
	var v uint32
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*f = FlexUint32(v)
	return nil
}

type PairedClient struct {
	UUID                    string     `json:"uuid"`
	Name                    string     `json:"name"`
	Perm                    FlexUint32 `json:"perm,omitempty"`
	Connected               bool       `json:"connected,omitempty"`
	DisplayMode             string     `json:"display_mode,omitempty"`
	AllowClientCommands     bool       `json:"allow_client_commands,omitempty"`
	EnableLegacyOrdering    bool       `json:"enable_legacy_ordering,omitempty"`
	AlwaysUseVirtualDisplay bool       `json:"always_use_virtual_display,omitempty"`
}

// ApolloClient talks to Apollo/Sunshine local HTTPS REST API on 127.0.0.1:<basePort+1>.
type ApolloClient struct {
	baseURL    string
	user       string
	pass       string
	httpClient *http.Client
}

func NewApolloClient(basePort int, user, pass string) *ApolloClient {
	jar, _ := cookiejar.New(nil)
	return &ApolloClient{
		baseURL: fmt.Sprintf("https://127.0.0.1:%d", basePort+1),
		user:    user,
		pass:    pass,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
			Jar:     jar,
			Transport: &http.Transport{
				// Localhost self-signed certificate generated by Apollo/Sunshine.
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

// Login authenticates against Apollo 0.4+ cookie session endpoint (/api/login).
// Vanilla Sunshine uses Basic Auth (which is also sent on every request), so 404 is ignored.
func (a *ApolloClient) Login(ctx context.Context) error {
	if a.user == "" && a.pass == "" {
		return nil
	}
	code, respBody, err := a.doJSONRaw(ctx, http.MethodPost, "/api/login", map[string]string{
		"username": a.user,
		"password": a.pass,
	}, nil)
	if err != nil {
		return err
	}
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		return nil // vanilla Sunshine (Basic Auth only)
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("apollo login HTTP %d: %s", code, strings.TrimSpace(string(respBody)))
	}
	return nil
}

func (a *ApolloClient) doJSON(ctx context.Context, method, path string, body any, out any) (int, []byte, error) {
	code, respBody, err := a.doJSONRaw(ctx, method, path, body, out)
	if err == nil && code == http.StatusUnauthorized && path != "/api/login" {
		if lerr := a.Login(ctx); lerr == nil {
			return a.doJSONRaw(ctx, method, path, body, out)
		}
	}
	return code, respBody, err
}

func (a *ApolloClient) doJSONRaw(ctx context.Context, method, path string, body any, out any) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, rdr)
	if err != nil {
		return 0, nil, err
	}
	if a.user != "" || a.pass != "" {
		req.SetBasicAuth(a.user, a.pass)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if out != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return resp.StatusCode, respBody, err
		}
	}
	return resp.StatusCode, respBody, nil
}

func (a *ApolloClient) BaseURL() string {
	return a.baseURL
}

func (a *ApolloClient) WaitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		code, _, err := a.doJSON(ctx, http.MethodGet, "/api/clients/list", nil, nil)
		if err == nil && (code == http.StatusOK || code == http.StatusUnauthorized) {
			_ = a.Login(ctx)
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("apollo/sunshine API not ready at %s: %w", a.baseURL, err)
			}
			return fmt.Errorf("apollo/sunshine API returned HTTP %d at %s", code, a.baseURL)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func (a *ApolloClient) SubmitPIN(ctx context.Context, pin, clientName string) error {
	payload := map[string]string{
		"pin": pin,
	}
	if clientName != "" {
		payload["name"] = clientName
	}
	var resp struct {
		Status bool   `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	code, body, err := a.doJSON(ctx, http.MethodPost, "/api/pin", payload, &resp)
	if err != nil {
		return fmt.Errorf("submit pin failed: %w", err)
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("submit pin HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	if len(body) > 0 && strings.Contains(string(body), `"status":false`) {
		return fmt.Errorf("submit pin rejected: %s", strings.TrimSpace(string(body)))
	}
	return nil
}

// SubmitPINWithRetry polls POST /api/pin until Apollo/Sunshine accepts the PIN
// or timeout/ctx expires. Needed because Apollo 0.4+ rejects /api/pin with
// {"status":false} if Moonlight hasn't opened its pairing request yet.
func (a *ApolloClient) SubmitPINWithRetry(ctx context.Context, pin, clientName string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		if ctx.Err() != nil {
			if lastErr != nil {
				return fmt.Errorf("%w (last: %v)", ctx.Err(), lastErr)
			}
			return ctx.Err()
		}
		err := a.SubmitPIN(ctx, pin, clientName)
		if err == nil {
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (last: %v)", ctx.Err(), lastErr)
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func (a *ApolloClient) ListClients(ctx context.Context) ([]PairedClient, error) {
	var resp struct {
		NamedCerts []PairedClient `json:"named_certs"`
	}
	code, body, err := a.doJSON(ctx, http.MethodGet, "/api/clients/list", nil, &resp)
	if err != nil {
		return nil, err
	}
	if code < 200 || code >= 300 {
		return nil, fmt.Errorf("list clients HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	return resp.NamedCerts, nil
}

// UpdateClientPermissions sends a full client record to Apollo's /api/clients/update
// so existing fields (name, display_mode, command flags) are preserved instead of wiped.
// Apollo applies the new permission mask immediately to any active streaming session.
func (a *ApolloClient) UpdateClientPermissions(ctx context.Context, client PairedClient, mask uint32) (applied bool, err error) {
	name := strings.TrimSpace(client.Name)
	if name == "" {
		name = "WarpLink Guest"
	}
	payload := map[string]any{
		"uuid":                       client.UUID,
		"name":                       name,
		"display_mode":               client.DisplayMode,
		"allow_client_commands":      client.AllowClientCommands,
		"enable_legacy_ordering":     client.EnableLegacyOrdering,
		"always_use_virtual_display": client.AlwaysUseVirtualDisplay,
		"perm":                       mask,
	}
	var resp struct {
		Status bool   `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	code, body, err := a.doJSON(ctx, http.MethodPost, "/api/clients/update", payload, &resp)
	if err != nil {
		return false, err
	}
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		return false, nil
	}
	if code < 200 || code >= 300 {
		return false, fmt.Errorf("update client HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	if len(body) > 0 && strings.Contains(string(body), `"status":false`) {
		return false, fmt.Errorf("update client rejected: %s", strings.TrimSpace(string(body)))
	}
	return true, nil
}

// ApplyPermissions updates Apollo per-client permissions (returns false if host is vanilla Sunshine).
func (a *ApolloClient) ApplyPermissions(ctx context.Context, clientUUID string, preset protocol.PermissionPreset) (applied bool, err error) {
	client := PairedClient{UUID: clientUUID, Name: "WarpLink Guest"}
	if clients, err := a.ListClients(ctx); err == nil {
		for _, c := range clients {
			if c.UUID == clientUUID {
				client = c
				break
			}
		}
	}
	return a.UpdateClientPermissions(ctx, client, ApolloPermMaskForPreset(preset))
}

func (a *ApolloClient) UnpairClient(ctx context.Context, clientUUID string) error {
	payload := map[string]string{
		"uuid": clientUUID,
	}
	code, body, err := a.doJSON(ctx, http.MethodPost, "/api/clients/unpair", payload, nil)
	if err != nil {
		return err
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("unpair HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	return nil
}

// GetConfig returns Apollo's current configuration object from GET /api/config.
func (a *ApolloClient) GetConfig(ctx context.Context) (map[string]any, error) {
	var cfg map[string]any
	code, body, err := a.doJSON(ctx, http.MethodGet, "/api/config", nil, &cfg)
	if err != nil {
		return nil, err
	}
	if code < 200 || code >= 300 {
		return nil, fmt.Errorf("get config HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	if cfg == nil {
		cfg = make(map[string]any)
	}
	return cfg, nil
}

// SaveConfig posts a partial/full config patch to POST /api/config.
func (a *ApolloClient) SaveConfig(ctx context.Context, patch map[string]any) error {
	code, body, err := a.doJSON(ctx, http.MethodPost, "/api/config", patch, nil)
	if err != nil {
		return err
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("save config HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	return nil
}

// ResetDisplayPersistence clears Apollo's stored virtual display bindings.
func (a *ApolloClient) ResetDisplayPersistence(ctx context.Context) error {
	code, body, err := a.doJSON(ctx, http.MethodPost, "/api/reset-display-device-persistence", map[string]any{}, nil)
	if err != nil {
		return err
	}
	if code < 200 || code >= 300 {
		return fmt.Errorf("reset display persistence HTTP %d: %s", code, strings.TrimSpace(string(body)))
	}
	return nil
}

// SetClientVirtualDisplay updates always_use_virtual_display strictly as a JSON boolean
// (avoiding Apollo 0.4.6 issue #835 crash-loop caused by string "true"/"false").
func (a *ApolloClient) SetClientVirtualDisplay(ctx context.Context, client PairedClient, enabled bool) (bool, error) {
	client.AlwaysUseVirtualDisplay = enabled
	return a.UpdateClientPermissions(ctx, client, uint32(client.Perm))
}

// HostProcess manages an Apollo or Sunshine child process running with WarpLink's isolated config.
type HostProcess struct {
	exePath    string
	engineName string
	hostDir    string
	confPath   string
	opts       HostConfigOptions
	api        *ApolloClient

	mu      sync.Mutex
	cmd     *exec.Cmd
	doneCh  chan struct{}
	running bool
}

func NewHostProcess(exePath, engineName, hostDir string, opts HostConfigOptions) *HostProcess {
	opts.HostDir = hostDir
	return &HostProcess{
		exePath:    exePath,
		engineName: engineName,
		hostDir:    hostDir,
		confPath:   filepath.Join(hostDir, "sunshine.conf"),
		opts:       opts,
		api:        NewApolloClient(opts.BasePort, opts.AdminUser, opts.AdminPass),
	}
}

func (h *HostProcess) API() *ApolloClient {
	return h.api
}

func (h *HostProcess) EngineName() string {
	return h.engineName
}

func (h *HostProcess) IsRunning() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running
}

func (h *HostProcess) Start(ctx context.Context) error {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return nil
	}
	h.mu.Unlock()

	if err := os.MkdirAll(h.hostDir, 0o700); err != nil {
		return err
	}
	confText := GenerateSunshineConfig(h.opts)
	if err := os.WriteFile(h.confPath, []byte(confText), 0o600); err != nil {
		return err
	}

	// Ensure apps.json exists with at least a "Desktop" entry so Moonlight can stream immediately.
	appsFile := filepath.Join(h.hostDir, "apps.json")
	if _, err := os.Stat(appsFile); os.IsNotExist(err) {
		defaultApps := `{"env":{},"apps":[{"name":"Desktop","image-path":"desktop.png"}]}`
		_ = os.WriteFile(appsFile, []byte(defaultApps), 0o600)
	}

	// Initialize admin credentials on first run so WarpLink API client can authenticate.
	// Note: Apollo/Sunshine requires the config file path BEFORE --creds.
	credFile := h.opts.CredentialsFile
	if credFile == "" {
		credFile = filepath.Join(h.hostDir, "sunshine_creds.json")
	}
	if _, err := os.Stat(credFile); os.IsNotExist(err) {
		credCmd := exec.CommandContext(ctx, h.exePath, h.confPath, "--creds", h.opts.AdminUser, h.opts.AdminPass)
		credCmd.Dir = filepath.Dir(h.exePath)
		hideConsole(credCmd)
		_ = credCmd.Run()
	}

	cmd := exec.Command(h.exePath, h.confPath)
	cmd.Dir = filepath.Dir(h.exePath)
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s failed: %w", h.engineName, err)
	}
	_ = AssignPIDToJob(cmd.Process.Pid)

	done := make(chan struct{})
	h.mu.Lock()
	h.cmd = cmd
	h.doneCh = done
	h.running = true
	h.mu.Unlock()

	go func() {
		_ = cmd.Wait()
		close(done)
		h.mu.Lock()
		if h.cmd == cmd {
			h.running = false
			h.cmd = nil
			h.doneCh = nil
		}
		h.mu.Unlock()
	}()

	return h.api.WaitReady(ctx, 12*time.Second)
}

func (h *HostProcess) BasePort() int {
	return h.opts.BasePort
}

func (h *HostProcess) OutputName() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.opts.OutputName
}

// RestartWithOutput updates output_name in sunshine.conf and cleanly restarts the Apollo/Sunshine
// child process on the same hostDir and ports (preserving paired clients & certs).
func (h *HostProcess) RestartWithOutput(ctx context.Context, outputName string) error {
	h.Stop()
	// Give OS a brief moment to release TCP/UDP ports.
	time.Sleep(250 * time.Millisecond)
	h.mu.Lock()
	h.opts.OutputName = strings.TrimSpace(outputName)
	h.mu.Unlock()
	return h.Start(ctx)
}

func (h *HostProcess) Stop() {
	h.mu.Lock()
	cmd := h.cmd
	done := h.doneCh
	h.running = false
	h.cmd = nil
	h.doneCh = nil
	h.mu.Unlock()

	if cmd == nil || cmd.Process == nil {
		return
	}
	// Ask Apollo to cleanly close any active app/virtual display (SudoVDA) before exit.
	if h.api != nil {
		cctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		_, _, _ = h.api.doJSON(cctx, http.MethodPost, "/api/apps/close", nil, nil)
		cancel()
	}
	_ = cmd.Process.Kill()
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}
