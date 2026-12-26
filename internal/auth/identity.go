package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type StreamPreset struct {
	Resolution         string `json:"resolution"`          // "1920x1080"
	FPS                int    `json:"fps"`                 // 60
	BitrateKbps        int    `json:"bitrate_kbps"`        // 25000
	VideoCodec         string `json:"video_codec"`         // "auto" | "H.264" | "HEVC" | "AV1"
	DisplayMode        string `json:"display_mode"`        // "fullscreen" | "borderless" | "windowed"
	AudioConfig        string `json:"audio_config"`        // "stereo" | "5.1-surround" | "7.1-surround"
	MultiController    bool   `json:"multi_controller"`
	PerformanceOverlay bool   `json:"performance_overlay"`
	AbsoluteMouse      bool   `json:"absolute_mouse"`
	HDR                bool   `json:"hdr"`
}

func DefaultStreamPreset() StreamPreset {
	return StreamPreset{
		Resolution:         "1920x1080",
		FPS:                60,
		BitrateKbps:        25000,
		VideoCodec:         "auto",
		DisplayMode:        "borderless",
		AudioConfig:        "stereo",
		MultiController:    true,
		PerformanceOverlay: false,
		AbsoluteMouse:      false,
		HDR:                false,
	}
}

type Config struct {
	DeviceName      string       `json:"device_name"`
	PrivateKeyB64   string       `json:"private_key_b64"`
	PublicKeyB64    string       `json:"public_key_b64"`
	OwnerToken      string       `json:"owner_token"` // shared secret linking user's own PCs
	ServerURL       string       `json:"server_url"`  // e.g. ws://127.0.0.1:8080/ws or wss://vps.example.com/ws
	HostBasePort    int          `json:"host_base_port"`
	HostEngineMode  string       `json:"host_engine_mode"` // "auto" | "apollo" | "sunshine"
	HostAppName     string       `json:"host_app_name"`    // default "Desktop"
	PreferRelay            bool         `json:"prefer_relay"`
	EchoCancelDiscord      bool         `json:"echo_cancel_discord"`
	EchoCancelConfigured   bool         `json:"echo_cancel_configured"`
	SharePreview           bool         `json:"share_preview"`
	SharePreviewConfigured bool         `json:"share_preview_configured"`
	MinimizeToTray         bool         `json:"minimize_to_tray"`
	OverlayHotkey          string       `json:"overlay_hotkey,omitempty"`
	Stream                 StreamPreset `json:"stream"`
	ApolloAdminUser string       `json:"apollo_admin_user"`
	ApolloAdminPass string       `json:"apollo_admin_pass"`
	configPath      string
}

func DefaultDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	dir := filepath.Join(base, "WarpLink")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func LoadOrCreate(path string) (*Config, error) {
	if path == "" {
		dir, err := DefaultDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(dir, "config.json")
	}

	if data, err := os.ReadFile(path); err == nil {
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		cfg.configPath = path
		if cfg.normalize() {
			_ = cfg.Save()
		}
		return &cfg, nil
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	var ownerBuf [16]byte
	if _, err := rand.Read(ownerBuf[:]); err != nil {
		return nil, err
	}
	var passBuf [16]byte
	if _, err := rand.Read(passBuf[:]); err != nil {
		return nil, err
	}
	hostName, _ := os.Hostname()
	if hostName == "" {
		hostName = "WarpLink-PC"
	}

	cfg := &Config{
		DeviceName:      hostName,
		PrivateKeyB64:   base64.StdEncoding.EncodeToString(priv),
		PublicKeyB64:    base64.StdEncoding.EncodeToString(pub),
		OwnerToken:      "wl-" + hex.EncodeToString(ownerBuf[:]),
		ServerURL:       "ws://127.0.0.1:8080/ws",
		HostBasePort:         48200,
		HostEngineMode:       "auto",
		HostAppName:          "Desktop",
		EchoCancelDiscord:      true,
		EchoCancelConfigured:   true,
		SharePreview:           true,
		SharePreviewConfigured: true,
		Stream:                 DefaultStreamPreset(),
		ApolloAdminUser: "warplink",
		ApolloAdminPass: hex.EncodeToString(passBuf[:]),
		configPath:      path,
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) normalize() bool {
	changed := false
	// Migrate legacy default 47989 -> 48200 so WarpLink never clashes with system ApolloService.
	if c.HostBasePort < 1029 || c.HostBasePort > 65500 || c.HostBasePort == 47989 {
		c.HostBasePort = 48200
		changed = true
	}
	if c.HostEngineMode == "" {
		c.HostEngineMode = "auto"
		changed = true
	}
	if c.HostAppName == "" {
		c.HostAppName = "Desktop"
		changed = true
	}
	if !c.EchoCancelConfigured {
		c.EchoCancelDiscord = true
		c.EchoCancelConfigured = true
		changed = true
	}
	if !c.SharePreviewConfigured {
		c.SharePreview = true
		c.SharePreviewConfigured = true
		changed = true
	}
	if c.OverlayHotkey == "" {
		c.OverlayHotkey = "ctrl+shift+o"
		changed = true
	}
	if c.Stream.Resolution == "" {
		c.Stream = DefaultStreamPreset()
		changed = true
	}
	if c.ApolloAdminUser == "" {
		c.ApolloAdminUser = "warplink"
		changed = true
	}
	if c.ApolloAdminPass == "" {
		var passBuf [16]byte
		_, _ = rand.Read(passBuf[:])
		c.ApolloAdminPass = hex.EncodeToString(passBuf[:])
		changed = true
	}
	if c.OwnerToken == "" {
		var ownerBuf [16]byte
		_, _ = rand.Read(ownerBuf[:])
		c.OwnerToken = "wl-" + hex.EncodeToString(ownerBuf[:])
		changed = true
	}
	if c.PrivateKeyB64 == "" || c.PublicKeyB64 == "" {
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		c.PrivateKeyB64 = base64.StdEncoding.EncodeToString(priv)
		c.PublicKeyB64 = base64.StdEncoding.EncodeToString(pub)
		changed = true
	}
	return changed
}

func (c *Config) Save() error {
	if err := os.MkdirAll(filepath.Dir(c.configPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.configPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.configPath)
}

func (c *Config) DeviceID() string {
	pubBytes, err := base64.StdEncoding.DecodeString(c.PublicKeyB64)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(pubBytes)
	return hex.EncodeToString(h[:12])
}

func (c *Config) OwnerHash() string {
	tok := strings.TrimSpace(c.OwnerToken)
	if tok == "" {
		return ""
	}
	h := sha256.Sum256([]byte("warplink-owner:" + tok))
	return hex.EncodeToString(h[:])
}

func (c *Config) SignHexNonce(nonceHex string) (string, error) {
	nonce, err := hex.DecodeString(nonceHex)
	if err != nil {
		return "", err
	}
	privBytes, err := base64.StdEncoding.DecodeString(c.PrivateKeyB64)
	if err != nil {
		return "", err
	}
	if len(privBytes) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("invalid private key length: %d", len(privBytes))
	}
	sig := ed25519.Sign(ed25519.PrivateKey(privBytes), nonce)
	return base64.StdEncoding.EncodeToString(sig), nil
}

func (c *Config) ConfigPath() string {
	return c.configPath
}
