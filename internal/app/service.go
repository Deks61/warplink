package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/local/warplink/internal/audio"
	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/cursor"
	"github.com/local/warplink/internal/engine"
	"github.com/local/warplink/internal/protocol"
	"github.com/local/warplink/internal/server"
	"github.com/local/warplink/internal/tunnel"
)

type GuestInfo struct {
	SessionID    uint32                    `json:"session_id"`
	ClientID     string                    `json:"client_id"`
	ClientName   string                    `json:"client_name"`
	Preset       protocol.PermissionPreset `json:"preset"`
	Perms        protocol.GuestPermissions `json:"perms"`
	CanEditPerms bool                      `json:"can_edit_perms"`
	RouteMode    tunnel.RouteMode          `json:"route_mode"`
	RTTMs        float64                   `json:"rtt_ms"`
	ViaRadmin    bool                      `json:"via_radmin,omitempty"`
	TxMbps       float64                   `json:"tx_mbps"`
	RxMbps       float64                   `json:"rx_mbps"`
	Paired       bool                      `json:"paired"`
	ClientUUID   string                    `json:"client_uuid,omitempty"`
	CursorColor  string                    `json:"cursor_color,omitempty"`
}

type RoomState struct {
	Active       bool                      `json:"active"`
	RoomCode     string                    `json:"room_code"`
	InviteString string                    `json:"invite_string"`
	Preset       protocol.PermissionPreset `json:"preset"`
	ExpiresAt    int64                     `json:"expires_at"`
	Guests       []GuestInfo               `json:"guests"`
}

type LocalServerStatus struct {
	Running  bool   `json:"running"`
	PublicIP string `json:"public_ip"`
	IsRadmin bool   `json:"is_radmin"`
	ShareURL string `json:"share_url"`
	Error    string `json:"error,omitempty"`
}

type ClientSessionState struct {
	Active       bool             `json:"active"`
	SessionID    uint32           `json:"session_id"`
	Stage        string           `json:"stage"` // idle | connecting_tunnel | pairing | streaming | error
	HostName     string           `json:"host_name"`
	RoomCode     string           `json:"room_code,omitempty"`
	LocalProxyIP string           `json:"local_proxy_ip"`
	RouteMode    tunnel.RouteMode `json:"route_mode"`
	RTTMs        float64          `json:"rtt_ms"`
	ViaRadmin    bool             `json:"via_radmin,omitempty"`
	TxMbps       float64          `json:"tx_mbps"`
	RxMbps       float64          `json:"rx_mbps"`
	Error        string           `json:"error,omitempty"`
}

type ServerStatus struct {
	Connected bool   `json:"connected"`
	ServerURL string `json:"server_url"`
	PingMs    int64  `json:"ping_ms"`
	Error     string `json:"error,omitempty"`
}

type SettingsDTO struct {
	DeviceID       string            `json:"device_id"`
	DeviceName     string            `json:"device_name"`
	OwnerToken     string            `json:"owner_token"`
	ServerURL      string            `json:"server_url"`
	HostBasePort   int               `json:"host_base_port"`
	HostEngineMode string            `json:"host_engine_mode"`
	HostAppName       string            `json:"host_app_name"`
	PreferRelay       bool              `json:"prefer_relay"`
	EchoCancelDiscord bool              `json:"echo_cancel_discord"`
	SharePreview      bool              `json:"share_preview"`
	MinimizeToTray    bool              `json:"minimize_to_tray"`
	OverlayHotkey     string            `json:"overlay_hotkey"`
	Stream            auth.StreamPreset `json:"stream"`
}

type SetupProgressEvent struct {
	Component string `json:"component"`
	Percent   int    `json:"percent"`
	Message   string `json:"message"`
}

type LogEntry struct {
	TS      string `json:"ts"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type AppSnapshot struct {
	Server      ServerStatus         `json:"server"`
	LocalServer LocalServerStatus    `json:"local_server"`
	Hosting     bool                 `json:"hosting"`
	HostEngine  string               `json:"host_engine"`
	HostError   string               `json:"host_error,omitempty"`
	MyHosts     []protocol.HostInfo  `json:"my_hosts"`
	Room        RoomState            `json:"room"`
	Client      ClientSessionState     `json:"client"`
	EchoCancel     audio.EchoCancelStatus `json:"echo_cancel"`
	Runtime        engine.RuntimeStatus         `json:"runtime"`
	Settings       SettingsDTO                  `json:"settings"`
	SelfGPU        string                       `json:"self_gpu,omitempty"`
	SelfResolution string                       `json:"self_resolution,omitempty"`
	AllDisplays    []engine.DisplayInfo         `json:"all_displays,omitempty"`
	SelectedDisplays []string                   `json:"selected_display_ids,omitempty"`
	ActiveStreams  []protocol.DisplayStreamSpec `json:"active_display_streams,omitempty"`
	GuestCanSwitch bool                         `json:"guest_can_switch_display"`
	RemoteDisplays []protocol.DisplayMeta       `json:"remote_displays,omitempty"`
	RemoteActiveIDs []string                    `json:"remote_active_display_ids,omitempty"`
	RemoteCanSwitch bool                        `json:"remote_guest_can_switch"`
	ClientCursorMode string                     `json:"client_cursor_mode,omitempty"` // off | virtual | real
	ClientCursorColor string                    `json:"client_cursor_color,omitempty"`
}

type hostSession struct {
	id              uint32
	clientID        string
	clientName      string
	cursorColor     string
	preset          protocol.PermissionPreset
	perms           protocol.GuestPermissions
	node            *tunnel.WgNode
	forwarder       *tunnel.HostForwarder
	extraForwarders map[string]*tunnel.HostForwarder
	cursorConn      net.PacketConn
	paired          bool
	clientUUID      string
	lastTx          uint64
	lastRx          uint64
	lastSample      time.Time
	txMbps          float64
	rxMbps          float64
	loggedDirectWAN bool
}

type clientSession struct {
	id           uint32
	hostName     string
	roomCode     string
	basePort     int
	appName      string
	stage        string
	errMsg       string
	keyPair      tunnel.KeyPair
	node         *tunnel.WgNode
	proxy        *tunnel.ClientProxy
	extraProxies map[string]*tunnel.ClientProxy
	cursorConn   net.PacketConn
	trackedHWNDs map[int]cursor.TrackedWindow
	peerReady    chan protocol.UpdateCandidates
	pairDone     chan protocol.PairReady
	ctx          context.Context
	cancel       context.CancelFunc
	lastTx       uint64
	lastRx       uint64
	lastSample   time.Time
	txMbps       float64
	rxMbps       float64
	localIP      string
	loggedDirect bool
}

type EventEmitter func(name string, data any)

// WarpLinkService is the Wails v3 bound service backing the desktop UI.
type WarpLinkService struct {
	cfg       *auth.Config
	rt         *engine.RuntimeManager
	moonlight  *engine.MoonlightRunner
	echoCancel *audio.EchoCanceller
	emit       EventEmitter

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu            sync.RWMutex
	pingMu        sync.Mutex
	ws            *websocket.Conn
	wsWriteMu     sync.Mutex
	serverOK      bool
	connectedURL  string
	tempServerURL string
	serverPingMs  int64
	serverErr    string
	reconnectCh  chan struct{}
	myHosts      []protocol.HostInfo

	hostProc       *engine.HostProcess
	hosting        bool
	hostEngine     string
	hostActivePort int
	hostErr        string
	lastLeakKey    string

	roomActive    bool
	roomCode      string
	roomGen       uint64
	roomPreset    protocol.PermissionPreset
	roomExpiresAt int64
	hostSessions  map[uint32]*hostSession
	peerMap       map[string]string // clientID -> Apollo client UUID

	cliSess    *clientSession
	lastLogMu  sync.Mutex
	lastPingAt time.Time

	localSrv        *server.SignalingServer
	localHTTP       *http.Server
	localSrvRunning bool
	localSrvIP      string
	localSrvRadmin  bool
	localSrvErr     string

	chatMessages []protocol.ChatMessage
	chatSeq      uint64
	chatWaiters  map[chan protocol.ChatMessage]struct{}
	bridgeHTTP   *http.Server

	githubAPIBase    string
	changelogCache   []ReleaseEntry
	changelogSource  string
	changelogCacheAt time.Time

	friends          []Friend
	friendLive       map[string]FriendLiveStatus
	pendingKnocks    map[string]FriendKnockPayload
	pendingApprovals map[string]protocol.JoinRequest
	invitedDeviceIDs map[string]protocol.PermissionPreset
	hotkeys          hotkeyManager
	lastPanicAt      time.Time
	overlay          overlayState
	p2p              p2pState
	previewCache     []byte
	previewCacheAt   time.Time

	selectedDisplays      []string
	guestCanSwitchDisplay bool
	secondaryHosts        map[string]*engine.HostProcess
	cursorOverlay         *cursor.OverlayManager
	cursorInjector        *cursor.InputInjector
	cursorTracker         *cursor.Tracker
	cursorState           protocol.CursorStateMsg
	remoteDisplays        []protocol.DisplayMeta
	remoteActiveStreams   []protocol.DisplayStreamSpec
	guestCanSwitchRemote  bool
}

func NewWarpLinkService(cfg *auth.Config, baseDir string) *WarpLinkService {
	rt := engine.NewRuntimeManager(baseDir)
	ctx, cancel := context.WithCancel(context.Background())
	s := &WarpLinkService{
		cfg:              cfg,
		rt:               rt,
		moonlight:        engine.NewMoonlightRunner(rt.MoonlightDir()),
		echoCancel:       audio.NewEchoCanceller(rt.HostDir()),
		ctx:              ctx,
		cancel:           cancel,
		reconnectCh:      make(chan struct{}, 1),
		hostSessions:     make(map[uint32]*hostSession),
		peerMap:          make(map[string]string),
		chatWaiters:      make(map[chan protocol.ChatMessage]struct{}),
		friendLive:       make(map[string]FriendLiveStatus),
		pendingKnocks:    make(map[string]FriendKnockPayload),
		pendingApprovals:      make(map[string]protocol.JoinRequest),
		invitedDeviceIDs:      make(map[string]protocol.PermissionPreset),
		guestCanSwitchDisplay: true,
		secondaryHosts:        make(map[string]*engine.HostProcess),
	}
	s.loadPeerMap()
	s.loadFriends()
	s.initP2PHub()
	return s
}

func (s *WarpLinkService) peerMapPath() string {
	return filepath.Join(s.rt.HostDir(), "peer_map.json")
}

func (s *WarpLinkService) loadPeerMap() {
	data, err := os.ReadFile(s.peerMapPath())
	if err != nil {
		return
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err == nil && m != nil {
		s.peerMap = m
	}
}

func (s *WarpLinkService) savePeerMapLocked() {
	_ = os.MkdirAll(s.rt.HostDir(), 0o700)
	b, err := json.MarshalIndent(s.peerMap, "", "  ")
	if err == nil {
		_ = os.WriteFile(s.peerMapPath(), b, 0o600)
	}
}

func (s *WarpLinkService) reconcileEchoCancel() {
	s.mu.RLock()
	enabled := s.cfg.EchoCancelDiscord
	wantActive := enabled && s.hosting && len(s.hostSessions) > 0
	s.mu.RUnlock()

	if wantActive {
		if err := s.echoCancel.Start(); err != nil {
			s.log("warn", "Подавление эха Discord не запустилось: "+err.Error())
		} else {
			st := s.echoCancel.Status(true)
			s.log("info", fmt.Sprintf("Подавление эха Discord активно (%s → %s)", st.VirtualDeviceName, st.RealDeviceName))
		}
	} else {
		s.echoCancel.Stop()
	}
}

func (s *WarpLinkService) SetEmitter(fn EventEmitter) {
	s.mu.Lock()
	s.emit = fn
	s.mu.Unlock()
}

func (s *WarpLinkService) Start() {
	s.startLocalBridge()
	s.startGlobalHotkeys()
	s.wg.Add(4)
	go s.serverLoop()
	go s.statsLoop()
	go s.friendsPingLoop()
	go s.autoClipboardLoop()
	// Softly spin up local Radmin listener so friends see online status & can invite/knock immediately
	// without overriding the configured/active signaling ServerURL.
	go func() {
		if _, err := s.startLocalServer(false); err != nil {
			s.log("warn", "Фоновый Radmin-узел не запустился: "+err.Error())
		}
	}()
}

func (s *WarpLinkService) Shutdown() {
	s.cancel()
	s.stopCursorTracker()
	s.stopP2PListeners()
	s.stopGlobalHotkeys()
	s.stopLocalBridge()
	s.DisconnectClient()
	s.StopHosting()
	s.StopLocalServer()
	s.mu.Lock()
	om := s.cursorOverlay
	s.cursorOverlay = nil
	inj := s.cursorInjector
	s.cursorInjector = nil
	ws := s.ws
	s.ws = nil
	s.mu.Unlock()
	if inj != nil {
		inj.Close()
	}
	if om != nil {
		om.Close()
	}
	if ws != nil {
		_ = ws.CloseNow()
	}
	engine.KillOrphanWarpLinkApollo(s.rt.HostDir())
	engine.CloseProcessJob()
	s.wg.Wait()
}

func (s *WarpLinkService) MinimizeToTray() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.MinimizeToTray
}

func (s *WarpLinkService) emitEvent(name string, data any) {
	s.mu.RLock()
	fn := s.emit
	s.mu.RUnlock()
	if fn != nil {
		fn(name, data)
	}
}

func (s *WarpLinkService) log(level, msg string) {
	s.lastLogMu.Lock()
	entry := LogEntry{
		TS:      time.Now().Format("15:04:05"),
		Level:   level,
		Message: msg,
	}
	s.lastLogMu.Unlock()
	s.emitEvent("app:log", entry)
}

func (s *WarpLinkService) IsHostingActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hosting
}

// --- Public Wails-bound methods ---

func (s *WarpLinkService) GetSnapshot() AppSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	st := s.rt.Detect(s.cfg.HostEngineMode)
	myID := s.cfg.DeviceID()
	hosts := make([]protocol.HostInfo, 0, len(s.myHosts))
	for _, h := range s.myHosts {
		if h.DeviceID != myID {
			hosts = append(hosts, h)
		}
	}

	guests := make([]GuestInfo, 0, len(s.hostSessions))
	canEdit := s.hostEngine == "apollo"
	for _, hs := range s.hostSessions {
		var bs tunnel.BindStats
		if hs.node != nil {
			bs = hs.node.Stats()
		}
		guests = append(guests, GuestInfo{
			SessionID:    hs.id,
			ClientID:     hs.clientID,
			ClientName:   hs.clientName,
			Preset:       hs.preset,
			Perms:        hs.perms,
			CanEditPerms: canEdit,
			RouteMode:    bs.RouteMode,
			RTTMs:        bs.RTTMs,
			ViaRadmin:    bs.ViaRadmin,
			TxMbps:       hs.txMbps,
			RxMbps:       hs.rxMbps,
			Paired:       hs.paired,
			ClientUUID:   hs.clientUUID,
			CursorColor:  hs.cursorColor,
		})
	}

	cliState := ClientSessionState{Stage: "idle", RouteMode: tunnel.RouteOffline}
	if s.cliSess != nil {
		var bs tunnel.BindStats
		if s.cliSess.node != nil {
			bs = s.cliSess.node.Stats()
		} else {
			bs.RouteMode = tunnel.RouteConnecting
		}
		cliState = ClientSessionState{
			Active:       true,
			SessionID:    s.cliSess.id,
			Stage:        s.cliSess.stage,
			HostName:     s.cliSess.hostName,
			RoomCode:     s.cliSess.roomCode,
			LocalProxyIP: s.cliSess.localIP,
			RouteMode:    bs.RouteMode,
			RTTMs:        bs.RTTMs,
			ViaRadmin:    bs.ViaRadmin,
			TxMbps:       s.cliSess.txMbps,
			RxMbps:       s.cliSess.rxMbps,
			Error:        s.cliSess.errMsg,
		}
	}

	detectedIP, detectedRadmin := detectRadminOrLANIP()
	localIP := s.localSrvIP
	localRadmin := s.localSrvRadmin
	if localIP == "" {
		localIP = detectedIP
		localRadmin = detectedRadmin
	}
	shareURL := ""
	if localIP != "" {
		shareURL = fmt.Sprintf("ws://%s:8080/ws", localIP)
	}
	inviteStr := s.roomCode
	if s.roomActive && s.localSrvRunning && s.connectedURL == "ws://127.0.0.1:8080/ws" && localIP != "" && localIP != "127.0.0.1" {
		inviteStr = fmt.Sprintf("%s#%s", localIP, s.roomCode)
	}

	remoteActiveIDs := make([]string, 0, len(s.remoteActiveStreams))
	for _, sp := range s.remoteActiveStreams {
		remoteActiveIDs = append(remoteActiveIDs, sp.DisplayID)
	}
	cursorMode := "off"
	if s.cursorState.RealMouse {
		cursorMode = "real"
	} else if s.cursorState.Enabled {
		cursorMode = "virtual"
	}
	gpuLabel, resLabel := engine.PrimaryGPUAndMode()

	return AppSnapshot{
		Server: ServerStatus{
			Connected: s.serverOK,
			ServerURL: s.cfg.ServerURL,
			PingMs:    s.serverPingMs,
			Error:     s.serverErr,
		},
		LocalServer: LocalServerStatus{
			Running:  s.localSrvRunning,
			PublicIP: localIP,
			IsRadmin: localRadmin,
			ShareURL: shareURL,
			Error:    s.localSrvErr,
		},
		Hosting:    s.hosting,
		HostEngine: s.hostEngine,
		HostError:  s.hostErr,
		MyHosts:    hosts,
		Room: RoomState{
			Active:       s.roomActive,
			RoomCode:     s.roomCode,
			InviteString: inviteStr,
			Preset:       s.roomPreset,
			ExpiresAt:    s.roomExpiresAt,
			Guests:       guests,
		},
		Client:         cliState,
		EchoCancel:     s.echoCancel.Status(s.cfg.EchoCancelDiscord),
		Runtime:           st,
		Settings:          s.settingsDTO(),
		SelfGPU:           gpuLabel,
		SelfResolution:    resLabel,
		AllDisplays:       engine.ListDisplays(),
		SelectedDisplays:  s.defaultSelectedDisplaysLocked(),
		ActiveStreams:     s.activeDisplaySpecsLocked(),
		GuestCanSwitch:    s.guestCanSwitchDisplay,
		RemoteDisplays:    s.remoteDisplays,
		RemoteActiveIDs:   remoteActiveIDs,
		RemoteCanSwitch:   s.guestCanSwitchRemote,
		ClientCursorMode:  cursorMode,
		ClientCursorColor: s.cursorState.ColorHex,
	}
}

func (s *WarpLinkService) settingsDTO() SettingsDTO {
	return SettingsDTO{
		DeviceID:          s.cfg.DeviceID(),
		DeviceName:        s.cfg.DeviceName,
		OwnerToken:        s.cfg.OwnerToken,
		ServerURL:         s.cfg.ServerURL,
		HostBasePort:      s.cfg.HostBasePort,
		HostEngineMode:    s.cfg.HostEngineMode,
		HostAppName:       s.cfg.HostAppName,
		PreferRelay:       s.cfg.PreferRelay,
		EchoCancelDiscord: s.cfg.EchoCancelDiscord,
		SharePreview:      s.cfg.SharePreview,
		MinimizeToTray:    s.cfg.MinimizeToTray,
		OverlayHotkey:     s.cfg.OverlayHotkey,
		Stream:            s.cfg.Stream,
	}
}

func (s *WarpLinkService) GetSettings() SettingsDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settingsDTO()
}

func (s *WarpLinkService) SaveSettings(dto SettingsDTO) (SettingsDTO, error) {
	s.mu.Lock()
	serverChanged := strings.TrimSpace(dto.ServerURL) != s.cfg.ServerURL
	ownerChanged := strings.TrimSpace(dto.OwnerToken) != s.cfg.OwnerToken

	if v := strings.TrimSpace(dto.DeviceName); v != "" {
		s.cfg.DeviceName = v
	}
	if v := strings.TrimSpace(dto.ServerURL); v != "" {
		s.cfg.ServerURL = v
	}
	if v := strings.TrimSpace(dto.OwnerToken); v != "" {
		s.cfg.OwnerToken = v
	}
	if dto.HostBasePort >= 1029 && dto.HostBasePort <= 65500 {
		s.cfg.HostBasePort = dto.HostBasePort
	}
	if dto.HostEngineMode != "" {
		s.cfg.HostEngineMode = dto.HostEngineMode
	}
	if dto.HostAppName != "" {
		s.cfg.HostAppName = dto.HostAppName
	}
	s.cfg.PreferRelay = dto.PreferRelay
	s.cfg.EchoCancelDiscord = dto.EchoCancelDiscord
	s.cfg.EchoCancelConfigured = true
	s.cfg.SharePreview = dto.SharePreview
	s.cfg.SharePreviewConfigured = true
	s.cfg.MinimizeToTray = dto.MinimizeToTray
	if dto.OverlayHotkey != "" {
		s.cfg.OverlayHotkey = dto.OverlayHotkey
	}
	if dto.Stream.Resolution != "" {
		s.cfg.Stream = dto.Stream
	}
	err := s.cfg.Save()
	out := s.settingsDTO()
	s.mu.Unlock()
	if err != nil {
		return out, err
	}
	s.reconcileEchoCancel()
	s.log("info", "Настройки сохранены")
	if serverChanged || ownerChanged {
		s.ReconnectServer()
	}
	s.emitSnapshot()
	return out, nil
}

func (s *WarpLinkService) RegenerateOwnerToken() (string, error) {
	s.mu.Lock()
	s.cfg.OwnerToken = ""
	if err := s.cfg.Save(); err != nil {
		s.mu.Unlock()
		return "", err
	}
	tok := s.cfg.OwnerToken
	s.mu.Unlock()
	// Reload via LoadOrCreate to generate a fresh random token cleanly.
	cfg, err := auth.LoadOrCreate(s.cfg.ConfigPath())
	if err != nil {
		return tok, err
	}
	s.mu.Lock()
	s.cfg = cfg
	newTok := cfg.OwnerToken
	s.mu.Unlock()
	s.ReconnectServer()
	s.emitSnapshot()
	return newTok, nil
}

func (s *WarpLinkService) ReconnectServer() {
	s.mu.Lock()
	s.serverOK = false
	s.connectedURL = ""
	ws := s.ws
	s.ws = nil
	s.mu.Unlock()
	if ws != nil {
		_ = ws.CloseNow()
	}
	select {
	case s.reconnectCh <- struct{}{}:
	default:
	}
}

func (s *WarpLinkService) waitForServerURL(targetURL string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		s.mu.RLock()
		ok := s.serverOK && s.connectedURL == targetURL
		s.mu.RUnlock()
		if ok {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (s *WarpLinkService) TestServerPing(serverURL string) (int64, error) {
	healthURL := strings.TrimSpace(serverURL)
	healthURL = strings.TrimSuffix(healthURL, "/ws")
	healthURL = strings.Replace(healthURL, "wss://", "https://", 1)
	healthURL = strings.Replace(healthURL, "ws://", "http://", 1)
	healthURL += "/health"

	cli := &http.Client{Timeout: 5 * time.Second}
	start := time.Now()
	resp, err := cli.Get(healthURL)
	if err != nil {
		return -1, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return -1, fmt.Errorf("сервер ответил HTTP %d", resp.StatusCode)
	}
	return time.Since(start).Milliseconds(), nil
}

func (s *WarpLinkService) RefreshRuntime() engine.RuntimeStatus {
	st := s.rt.Detect(s.cfg.HostEngineMode)
	s.emitSnapshot()
	return st
}

func (s *WarpLinkService) InstallMoonlight() (string, error) {
	path, err := s.rt.InstallMoonlightPortable(s.ctx, func(comp string, pct int, msg string) {
		s.emitEvent("setup:progress", SetupProgressEvent{Component: comp, Percent: pct, Message: msg})
	})
	if err != nil {
		s.log("error", "Ошибка установки Moonlight: "+err.Error())
		return "", err
	}
	s.log("info", "Moonlight Portable установлен: "+path)
	s.emitSnapshot()
	return path, nil
}

func (s *WarpLinkService) InstallSunshinePortable() (string, error) {
	path, err := s.rt.InstallSunshinePortable(s.ctx, func(comp string, pct int, msg string) {
		s.emitEvent("setup:progress", SetupProgressEvent{Component: comp, Percent: pct, Message: msg})
	})
	if err != nil {
		s.log("error", "Ошибка установки Sunshine Portable: "+err.Error())
		return "", err
	}
	s.log("info", "Sunshine Portable установлен: "+path)
	s.emitSnapshot()
	return path, nil
}

func (s *WarpLinkService) InstallApollo() (string, error) {
	path, err := s.rt.DownloadAndLaunchApollo(s.ctx, func(comp string, pct int, msg string) {
		s.emitEvent("setup:progress", SetupProgressEvent{Component: comp, Percent: pct, Message: msg})
	})
	if err != nil {
		s.log("error", "Ошибка загрузки Apollo: "+err.Error())
		return "", err
	}
	s.log("info", "Установщик Apollo запущен: "+path)
	s.emitSnapshot()
	return path, nil
}

func (s *WarpLinkService) StartHosting() error {
	s.mu.RLock()
	if s.hosting {
		s.mu.RUnlock()
		return nil
	}
	mode := s.cfg.HostEngineMode
	basePort := s.cfg.HostBasePort
	adminUser := s.cfg.ApolloAdminUser
	adminPass := s.cfg.ApolloAdminPass
	appName := s.cfg.HostAppName
	s.mu.RUnlock()

	rt := s.rt.Detect(mode)
	if rt.ActiveHostEngine == "" || rt.ActiveHostPath == "" {
		err := fmt.Errorf("не найден Apollo или Sunshine — установите на вкладке «Рантайм»")
		s.mu.Lock()
		s.hostErr = err.Error()
		s.mu.Unlock()
		s.emitSnapshot()
		return err
	}

	basePort = tunnel.PickFreeHostBasePort(basePort)

	s.mu.RLock()
	sel := s.defaultSelectedDisplaysLocked()
	s.mu.RUnlock()
	primaryOut := ""
	if len(sel) > 0 {
		primaryOut = sel[0]
	}

	s.log("info", fmt.Sprintf("Запуск хоста %s на порту %d...", rt.ActiveHostEngine, basePort))
	proc := engine.NewHostProcess(rt.ActiveHostPath, rt.ActiveHostEngine, s.rt.HostDir(), engine.HostConfigOptions{
		BasePort:   basePort,
		AdminUser:  adminUser,
		AdminPass:  adminPass,
		AppName:    appName,
		PacketSize: 1200,
		OutputName: primaryOut,
	})
	if err := proc.Start(s.ctx); err != nil {
		s.mu.Lock()
		s.hostErr = err.Error()
		s.mu.Unlock()
		s.log("error", "Не удалось запустить хост: "+err.Error())
		s.emitSnapshot()
		return err
	}

	s.mu.Lock()
	s.hostProc = proc
	s.hosting = true
	s.hostEngine = rt.ActiveHostEngine
	s.hostActivePort = basePort
	s.hostErr = ""
	s.mu.Unlock()

	_ = s.sendWS(protocol.TypeHostStatusUpdate, protocol.HostStatusUpdate{
		HostReady:    true,
		HostBasePort: basePort,
		EngineName:   rt.ActiveHostEngine,
		DeviceName:   s.cfg.DeviceName,
	})
	s.log("info", "Хостинг активен ("+rt.ActiveHostEngine+")")
	s.emitSnapshot()
	return nil
}

func (s *WarpLinkService) StopHosting() {
	s.mu.Lock()
	proc := s.hostProc
	s.hostProc = nil
	s.hosting = false
	s.hostEngine = ""
	roomCode := s.roomCode
	s.roomActive = false
	s.roomCode = ""
	s.invitedDeviceIDs = make(map[string]protocol.PermissionPreset)
	sessions := s.hostSessions
	s.hostSessions = make(map[uint32]*hostSession)
	inj := s.cursorInjector
	s.mu.Unlock()

	if inj != nil {
		inj.ReleaseAll()
	}

	if roomCode != "" {
		_ = s.sendWS(protocol.TypeCloseRoom, protocol.CloseRoom{RoomCode: roomCode})
	}
	for _, hs := range sessions {
		_ = s.sendWS(protocol.TypeKickGuest, protocol.KickGuest{SessionID: hs.id, Reason: "хост остановлен"})
		s.closeHostSessionResources(hs)
	}
	s.stopSecondaryHosts()
	if proc != nil {
		proc.Stop()
	}
	s.reconcileEchoCancel()
	_ = s.sendWS(protocol.TypeHostStatusUpdate, protocol.HostStatusUpdate{
		HostReady:    false,
		HostBasePort: s.cfg.HostBasePort,
	})
	s.emitSnapshot()
}

func (s *WarpLinkService) StartLocalServer() (string, error) {
	return s.startLocalServer(true)
}

func (s *WarpLinkService) startLocalServer(switchClient bool) (string, error) {
	const localURL = "ws://127.0.0.1:8080/ws"
	s.mu.Lock()
	if s.localSrvRunning {
		ip := s.localSrvIP
		needSwitch := switchClient && (s.cfg.ServerURL != localURL || s.connectedURL != localURL || !s.serverOK)
		if needSwitch {
			s.cfg.ServerURL = localURL
			_ = s.cfg.Save()
		}
		s.mu.Unlock()
		if needSwitch {
			s.ReconnectServer()
			s.waitForServerURL(localURL, 5*time.Second)
		}
		return ip, nil
	}
	s.mu.Unlock()

	pubIP, isRadmin := detectRadminOrLANIP()
	sig, err := server.NewSignalingServer(server.Config{
		HTTPAddr:            ":8080",
		UDPAddr:             ":51820",
		PublicHost:          pubIP,
		PublicUDPPort:       51820,
		PublicScheme:        "ws",
		FriendPingHandler:    s.handleFriendPingHTTP,
		FriendInviteHandler:  s.handleFriendInviteHTTP,
		FriendKnockHandler:   s.handleFriendKnockHTTP,
		FriendPreviewHandler: s.handleFriendPreviewHTTP,
	})
	if err != nil {
		return "", err
	}
	udpWarn := ""
	if _, err := sig.StartUDP(":51820"); err != nil {
		udpWarn = "Порт 51820/UDP занят: " + err.Error() + " (друзья работают, но P2P-релей через этот ПК недоступен)"
		s.log("warn", udpWarn)
	}

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		_ = sig.Close()
		s.mu.Lock()
		s.localSrvErr = "Порт 8080/TCP занят: " + err.Error()
		s.mu.Unlock()
		s.emitSnapshot()
		return "", fmt.Errorf("не удалось открыть TCP 8080: %w", err)
	}

	httpSrv := &http.Server{
		Handler:           sig.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = httpSrv.Serve(ln)
	}()

	s.mu.Lock()
	s.localSrv = sig
	s.localHTTP = httpSrv
	s.localSrvRunning = true
	s.localSrvIP = pubIP
	s.localSrvRadmin = isRadmin
	s.localSrvErr = udpWarn
	if switchClient {
		s.cfg.ServerURL = "ws://127.0.0.1:8080/ws"
		_ = s.cfg.Save()
	}
	s.mu.Unlock()

	if switchClient {
		s.ReconnectServer()
		// Wait up to 5s for local client to authenticate against embedded server.
		s.waitForServerURL(localURL, 5*time.Second)
	}

	kind := "LAN"
	if isRadmin {
		kind = "Radmin VPN"
	}
	s.log("info", fmt.Sprintf("Встроенный сервер запущен (%s: %s:8080)", kind, pubIP))
	s.emitSnapshot()
	return pubIP, nil
}

func (s *WarpLinkService) StopLocalServer() {
	s.mu.Lock()
	srv := s.localSrv
	httpSrv := s.localHTTP
	s.localSrv = nil
	s.localHTTP = nil
	s.localSrvRunning = false
	s.localSrvErr = ""
	s.mu.Unlock()

	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = httpSrv.Shutdown(ctx)
		cancel()
	}
	if srv != nil {
		_ = srv.Close()
	}
	s.emitSnapshot()
}

// detectRadminOrLANIP prefers Radmin VPN's 26.0.0.0/8 virtual adapter,
// skipping virtual hypervisor adapters (WSL/Hyper-V/Docker/VirtualBox/VMware),
// then falls back to a private LAN IPv4 address, then 127.0.0.1.
func detectRadminOrLANIP() (string, bool) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1", false
	}
	var lanFallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		nameLow := strings.ToLower(iface.Name)
		isVirtual := strings.Contains(nameLow, "vethernet") ||
			strings.Contains(nameLow, "wsl") ||
			strings.Contains(nameLow, "hyper-v") ||
			strings.Contains(nameLow, "docker") ||
			strings.Contains(nameLow, "virtualbox") ||
			strings.Contains(nameLow, "vmware") ||
			strings.Contains(nameLow, "vbox") ||
			strings.Contains(nameLow, "teredo")
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			// Radmin VPN uses 26.0.0.0/8.
			if ip4[0] == 26 {
				return ip4.String(), true
			}
			if !isVirtual && lanFallback == "" && (ip4[0] == 192 && ip4[1] == 168 || ip4[0] == 10 || (ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31)) {
				lanFallback = ip4.String()
			}
		}
	}
	if lanFallback != "" {
		return lanFallback, false
	}
	return "127.0.0.1", false
}

func (s *WarpLinkService) CreateRoom(preset protocol.PermissionPreset, appName string) (string, error) {
	const localURL = "ws://127.0.0.1:8080/ws"
	// If no external wss:// VPS is connected (or ServerURL still points to a friend's Radmin/LAN IP),
	// automatically spin up or switch back to our own embedded Radmin/LAN server!
	s.mu.RLock()
	srvOK := s.serverOK
	curURL := s.cfg.ServerURL
	connURL := s.connectedURL
	hadTemp := s.tempServerURL != ""
	s.mu.RUnlock()
	if hadTemp {
		s.mu.Lock()
		s.tempServerURL = ""
		s.mu.Unlock()
	}
	isExternalVPS := strings.HasPrefix(strings.ToLower(curURL), "wss://")
	if !isExternalVPS && (!srvOK || connURL != localURL || hadTemp) {
		if _, err := s.StartLocalServer(); err != nil {
			return "", fmt.Errorf("нет связи с VPS и не удалось запустить локальный сервер: %w", err)
		}
		if !s.waitForServerURL(localURL, 5*time.Second) {
			return "", fmt.Errorf("не удалось подключиться к встроенному серверу %s", localURL)
		}
	} else if !srvOK {
		if _, err := s.StartLocalServer(); err != nil {
			return "", fmt.Errorf("нет связи с VPS и не удалось запустить локальный сервер: %w", err)
		}
	}

	if !s.IsHostingActive() {
		if err := s.StartHosting(); err != nil {
			return "", err
		}
	}
	if !preset.Valid() {
		preset = protocol.PermCoopGamepad
	}
	if appName == "" {
		appName = s.cfg.HostAppName
	}

	s.mu.Lock()
	oldCode := s.roomCode
	s.roomActive = false
	s.roomCode = ""
	prevGen := s.roomGen
	activePort := s.hostActivePort
	if activePort < 1029 {
		activePort = s.cfg.HostBasePort
	}
	s.mu.Unlock()

	if oldCode != "" {
		_ = s.sendWS(protocol.TypeCloseRoom, protocol.CloseRoom{RoomCode: oldCode})
	}

	reqApproval := true
	err := s.sendWS(protocol.TypeCreateRoom, protocol.CreateRoom{
		Preset:          preset,
		HostBasePort:    activePort,
		AppName:         appName,
		RequireApproval: &reqApproval,
	})
	if err != nil {
		return "", fmt.Errorf("нет связи с сервером сигналинга: %w", err)
	}
	// Wait briefly for a fresh room_created event to update state.
	for i := 0; i < 40; i++ {
		s.mu.RLock()
		active, code, gen := s.roomActive, s.roomCode, s.roomGen
		s.mu.RUnlock()
		if gen > prevGen && active && code != "" {
			return code, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", fmt.Errorf("таймаут создания комнаты")
}

func (s *WarpLinkService) CloseRoom() error {
	s.mu.Lock()
	code := s.roomCode
	s.roomActive = false
	s.roomCode = ""
	s.invitedDeviceIDs = make(map[string]protocol.PermissionPreset)
	s.mu.Unlock()
	if code != "" {
		_ = s.sendWS(protocol.TypeCloseRoom, protocol.CloseRoom{RoomCode: code})
	}
	s.emitSnapshot()
	return nil
}

func (s *WarpLinkService) KickGuest(sessionID uint32) error {
	s.mu.Lock()
	hs := s.hostSessions[sessionID]
	delete(s.hostSessions, sessionID)
	proc := s.hostProc
	s.mu.Unlock()

	_ = s.sendWS(protocol.TypeKickGuest, protocol.KickGuest{SessionID: sessionID, Reason: "отключён хостом"})
	if hs != nil {
		s.closeHostSessionResources(hs)
		if proc != nil && hs.clientUUID != "" {
			_ = proc.API().UnpairClient(s.ctx, hs.clientUUID)
		}
		s.log("info", "Гость отключён: "+hs.clientName)
	}
	s.reconcileEchoCancel()
	s.emitSnapshot()
	return nil
}

// SetEchoCancelDiscord toggles built-in Parsec-style Discord echo cancellation at runtime.
func (s *WarpLinkService) SetEchoCancelDiscord(enabled bool) error {
	s.mu.Lock()
	s.cfg.EchoCancelDiscord = enabled
	s.cfg.EchoCancelConfigured = true
	err := s.cfg.Save()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.reconcileEchoCancel()
	s.emitSnapshot()
	return nil
}

// SetRoomPreset updates the default permission preset for subsequent guests without closing the room.
func (s *WarpLinkService) SetRoomPreset(preset protocol.PermissionPreset) error {
	if !preset.Valid() {
		return fmt.Errorf("неизвестный пресет прав: %s", preset)
	}
	s.mu.Lock()
	s.roomPreset = preset
	s.mu.Unlock()
	s.emitSnapshot()
	return nil
}

// UpdateGuestPermissions updates a connected guest's Gamepad/Keyboard/Mouse permissions LIVE
// during an active Apollo streaming session without disconnecting or restarting the stream.
func (s *WarpLinkService) UpdateGuestPermissions(sessionID uint32, perms protocol.GuestPermissions) error {
	s.mu.Lock()
	hs := s.hostSessions[sessionID]
	proc := s.hostProc
	if hs == nil {
		s.mu.Unlock()
		return fmt.Errorf("сессия гостя не найдена")
	}
	hs.perms = normalizeGuestPerms(hs.perms, perms)
	hs.preset = protocol.PresetFromPermissions(hs.perms)
	perms = hs.perms
	knownUUID := hs.clientUUID
	if knownUUID == "" {
		knownUUID = s.peerMap[hs.clientID]
	}
	clientID := hs.clientID
	clientName := hs.clientName
	s.mu.Unlock()

	// Always push virtual-cursor state immediately even before Apollo responds.
	s.pushCursorStateToGuest(sessionID)
	if !perms.VirtualCursor || perms.Mouse {
		s.mu.RLock()
		om := s.cursorOverlay
		inj := s.cursorInjector
		s.mu.RUnlock()
		if om != nil {
			om.RemoveGuest(fmt.Sprintf("%d", sessionID))
		}
		if inj != nil {
			inj.ReleaseSession(sessionID)
		}
	} else if !perms.VirtualCursorClick {
		s.mu.RLock()
		inj := s.cursorInjector
		s.mu.RUnlock()
		if inj != nil {
			inj.ReleaseSession(sessionID)
		}
	}

	if proc == nil {
		s.emitSnapshot()
		return fmt.Errorf("хост-движок не запущен")
	}

	api := proc.API()
	clients, err := api.ListClients(s.ctx)
	if err != nil {
		s.emitSnapshot()
		return fmt.Errorf("не удалось получить список клиентов Apollo: %w", err)
	}
	matched, ok := s.matchApolloClientLockedCheck(clients, knownUUID, clientName, sessionID)
	if !ok {
		s.emitSnapshot()
		return fmt.Errorf("клиент %s ещё не определился в Apollo — подожди пару секунд", clientName)
	}

	mask := engine.ApolloPermMaskForGuest(perms)
	applied, err := api.UpdateClientPermissions(s.ctx, matched, mask)
	if err != nil {
		s.emitSnapshot()
		return fmt.Errorf("ошибка обновления прав Apollo: %w", err)
	}
	if !applied {
		s.emitSnapshot()
		return fmt.Errorf("живое изменение прав доступно только на Apollo (не Sunshine)")
	}

	s.mu.Lock()
	if cur := s.hostSessions[sessionID]; cur != nil {
		cur.clientUUID = matched.UUID
		cur.paired = true
	}
	if clientID != "" && matched.UUID != "" {
		s.peerMap[clientID] = matched.UUID
		s.savePeerMapLocked()
	}
	s.mu.Unlock()

	s.log("info", fmt.Sprintf("Права %s: 🎮%s ⌨️%s 🖱️%s", clientName, boolMark(perms.Gamepad), boolMark(perms.Keyboard), boolMark(perms.Mouse)))
	s.emitSnapshot()
	return nil
}

func boolMark(v bool) string {
	if v {
		return "✓"
	}
	return "✕"
}

func (s *WarpLinkService) matchApolloClientLockedCheck(clients []engine.PairedClient, knownUUID, clientName string, sessionID uint32) (engine.PairedClient, bool) {
	if knownUUID != "" {
		for _, c := range clients {
			if c.UUID == knownUUID {
				return c, true
			}
		}
	}
	s.mu.RLock()
	usedUUIDs := make(map[string]bool)
	for sid, hs := range s.hostSessions {
		if sid != sessionID && hs.clientUUID != "" {
			usedUUIDs[hs.clientUUID] = true
		}
	}
	s.mu.RUnlock()

	var connectedUnclaimed []engine.PairedClient
	for _, c := range clients {
		if c.Connected && !usedUUIDs[c.UUID] {
			if strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(clientName)) {
				return c, true
			}
			connectedUnclaimed = append(connectedUnclaimed, c)
		}
	}
	if len(connectedUnclaimed) == 1 {
		return connectedUnclaimed[0], true
	}
	for _, c := range clients {
		if !usedUUIDs[c.UUID] && strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(clientName)) {
			return c, true
		}
	}
	return engine.PairedClient{}, false
}

func (s *WarpLinkService) syncGuestApolloPermissions(sessionID uint32) {
	s.mu.RLock()
	hs := s.hostSessions[sessionID]
	proc := s.hostProc
	if hs == nil || proc == nil {
		s.mu.RUnlock()
		return
	}
	knownUUID := hs.clientUUID
	if knownUUID == "" {
		knownUUID = s.peerMap[hs.clientID]
	}
	clientName := hs.clientName
	clientID := hs.clientID
	perms := hs.perms
	s.mu.RUnlock()

	api := proc.API()
	if knownUUID != "" {
		if clients, err := api.ListClients(s.ctx); err == nil {
			for _, c := range clients {
				if c.UUID == knownUUID {
					if applied, _ := api.UpdateClientPermissions(s.ctx, c, engine.ApolloPermMaskForGuest(perms)); applied {
						s.mu.Lock()
						if cur := s.hostSessions[sessionID]; cur != nil {
							cur.paired = true
							cur.clientUUID = c.UUID
						}
						s.mu.Unlock()
						s.log("info", fmt.Sprintf("Применены права для %s (🎮%s ⌨️%s 🖱️%s)", clientName, boolMark(perms.Gamepad), boolMark(perms.Keyboard), boolMark(perms.Mouse)))
						s.emitSnapshot()
						return
					}
				}
			}
		}
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(600 * time.Millisecond):
		}
		s.mu.RLock()
		hs = s.hostSessions[sessionID]
		proc = s.hostProc
		if hs == nil || proc == nil {
			s.mu.RUnlock()
			return
		}
		knownUUID = hs.clientUUID
		perms = hs.perms
		s.mu.RUnlock()

		clients, err := proc.API().ListClients(s.ctx)
		if err != nil {
			continue
		}
		matched, ok := s.matchApolloClientLockedCheck(clients, knownUUID, clientName, sessionID)
		if !ok {
			continue
		}
		if !matched.Connected && knownUUID == "" {
			continue
		}
		applied, err := proc.API().UpdateClientPermissions(s.ctx, matched, engine.ApolloPermMaskForGuest(perms))
		if err == nil && applied {
			s.mu.Lock()
			if cur := s.hostSessions[sessionID]; cur != nil {
				cur.paired = true
				cur.clientUUID = matched.UUID
			}
			if clientID != "" {
				s.peerMap[clientID] = matched.UUID
				s.savePeerMapLocked()
			}
			s.mu.Unlock()
			s.log("info", fmt.Sprintf("Применены права для %s (🎮%s ⌨️%s 🖱️%s)", clientName, boolMark(perms.Gamepad), boolMark(perms.Keyboard), boolMark(perms.Mouse)))
			s.emitSnapshot()
			return
		}
	}
}

func (s *WarpLinkService) ConnectPersonalHost(deviceID string) error {
	if !s.moonlight.IsInstalled() {
		return fmt.Errorf("Moonlight Portable не установлен — перейдите на вкладку «Рантайм»")
	}
	s.DisconnectClient()

	kp, err := tunnel.GenerateWGKeyPair()
	if err != nil {
		return err
	}
	s.mu.Lock()
	ctx, cancel := context.WithCancel(s.ctx)
	s.cliSess = &clientSession{
		hostName:   deviceID,
		stage:      "connecting_tunnel",
		keyPair:    kp,
		peerReady:  make(chan protocol.UpdateCandidates, 4),
		pairDone:   make(chan protocol.PairReady, 2),
		ctx:        ctx,
		cancel:     cancel,
		lastSample: time.Now(),
	}
	s.mu.Unlock()
	s.emitSnapshot()

	err = s.sendWS(protocol.TypeConnectPersonalHost, protocol.ConnectPersonalHost{
		TargetDeviceID: deviceID,
		WGPubKey:       kp.PublicHex,
		ClientName:     s.cfg.DeviceName,
	})
	if err != nil {
		s.setClientError(err.Error())
		return err
	}
	return nil
}

// JoinRoom accepts either a plain 6-digit code ("749-281") or a 1-click Radmin/LAN
// invite string ("26.142.15.88#749-281" or "26.142.15.88:8080#749-281") which
// automatically switches the signaling server before joining.
func (s *WarpLinkService) JoinRoom(roomInput string) error {
	if !s.moonlight.IsInstalled() {
		return fmt.Errorf("Moonlight Portable не установлен — перейдите на вкладку «Рантайм»")
	}

	raw := strings.TrimSpace(roomInput)
	hostPart := ""
	codePart := raw
	if idx := strings.Index(raw, "#"); idx != -1 {
		hostPart = strings.TrimSpace(raw[:idx])
		codePart = strings.TrimSpace(raw[idx+1:])
	}

	norm := protocol.NormalizeRoomCode(codePart)
	if len(norm) != 6 {
		return fmt.Errorf("код комнаты должен содержать 6 цифр (или формат 26.x.x.x#123-456)")
	}

	// Tear down any previous client session FIRST so DisconnectClient() cannot wipe
	// the new tempServerURL we are about to connect to.
	s.DisconnectClient()

	if hostPart != "" {
		targetURL := hostPart
		if !strings.HasPrefix(targetURL, "ws://") && !strings.HasPrefix(targetURL, "wss://") {
			if !strings.Contains(targetURL, ":") {
				targetURL += ":8080"
			}
			targetURL = "ws://" + targetURL + "/ws"
		}
		s.mu.Lock()
		changed := s.tempServerURL != targetURL || s.connectedURL != targetURL || !s.serverOK
		s.tempServerURL = targetURL
		s.mu.Unlock()
		if changed {
			s.log("info", "Подключение к серверу друга: "+targetURL)
			s.ReconnectServer()
			if !s.waitForServerURL(targetURL, 6*time.Second) {
				s.mu.Lock()
				s.tempServerURL = ""
				s.mu.Unlock()
				s.ReconnectServer()
				return fmt.Errorf("не удалось достучаться до %s — проверь Radmin VPN и брандмауэр у друга", targetURL)
			}
		}
	}

	kp, err := tunnel.GenerateWGKeyPair()
	if err != nil {
		return err
	}
	s.mu.Lock()
	ctx, cancel := context.WithCancel(s.ctx)
	s.cliSess = &clientSession{
		roomCode:   protocol.FormatRoomCode(norm),
		hostName:   "Комната " + protocol.FormatRoomCode(norm),
		stage:      "connecting_tunnel",
		keyPair:    kp,
		peerReady:  make(chan protocol.UpdateCandidates, 4),
		pairDone:   make(chan protocol.PairReady, 2),
		ctx:        ctx,
		cancel:     cancel,
		lastSample: time.Now(),
	}
	s.mu.Unlock()
	s.emitSnapshot()

	err = s.sendWS(protocol.TypeJoinRoom, protocol.JoinRoom{
		RoomCode:   norm,
		WGPubKey:   kp.PublicHex,
		ClientName: s.cfg.DeviceName,
	})
	if err != nil {
		s.setClientError(err.Error())
		return err
	}
	return nil
}

func (s *WarpLinkService) DisconnectClient() {
	s.stopCursorTracker()
	s.moonlight.StopAllStreams()
	s.stopP2PListeners()
	s.mu.Lock()
	cs := s.cliSess
	s.cliSess = nil
	hadTemp := s.tempServerURL != ""
	s.tempServerURL = ""
	s.cursorState = protocol.CursorStateMsg{}
	s.remoteDisplays = nil
	s.remoteActiveStreams = nil
	s.guestCanSwitchRemote = false
	s.mu.Unlock()
	if cs != nil {
		if cs.cancel != nil {
			cs.cancel()
		}
		if cs.cursorConn != nil {
			_ = cs.cursorConn.Close()
		}
		for _, p := range cs.extraProxies {
			if p != nil {
				_ = p.Close()
			}
		}
		if cs.proxy != nil {
			_ = cs.proxy.Close()
		}
		if cs.node != nil {
			cs.node.Close()
		}
	}
	if hadTemp {
		s.ReconnectServer()
	}
	s.emitSnapshot()
}

func (s *WarpLinkService) setClientError(msg string) {
	s.mu.Lock()
	if s.cliSess != nil {
		s.cliSess.stage = "error"
		s.cliSess.errMsg = msg
	}
	s.mu.Unlock()
	s.log("error", msg)
	s.emitSnapshot()
}

// --- Signaling loop ---

func (s *WarpLinkService) sendWS(msgType string, payload any) error {
	s.mu.RLock()
	ws := s.ws
	s.mu.RUnlock()
	if ws == nil {
		return fmt.Errorf("not connected to signaling server")
	}
	data, err := protocol.Encode(msgType, payload)
	if err != nil {
		return err
	}
	s.wsWriteMu.Lock()
	defer s.wsWriteMu.Unlock()
	wctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	return ws.Write(wctx, websocket.MessageText, data)
}

func (s *WarpLinkService) emitSnapshot() {
	s.emitEvent("app:snapshot", s.GetSnapshot())
}

func (s *WarpLinkService) serverLoop() {
	defer s.wg.Done()
	for {
		if s.ctx.Err() != nil {
			return
		}
		err := s.runServerSession()
		s.mu.Lock()
		s.serverOK = false
		s.connectedURL = ""
		s.ws = nil
		s.roomActive = false
		s.roomCode = ""
		if err != nil && s.ctx.Err() == nil {
			s.serverErr = err.Error()
		}
		s.mu.Unlock()
		s.emitSnapshot()

		select {
		case <-s.ctx.Done():
			return
		case <-s.reconnectCh:
		case <-time.After(4 * time.Second):
		}
	}
}

func (s *WarpLinkService) runServerSession() error {
	s.mu.RLock()
	url := s.tempServerURL
	if url == "" {
		url = s.cfg.ServerURL
	}
	s.mu.RUnlock()
	if url == "" {
		return fmt.Errorf("не указан адрес сервера сигналинга")
	}

	dctx, cancel := context.WithTimeout(s.ctx, 6*time.Second)
	ws, _, err := websocket.Dial(dctx, url, nil)
	cancel()
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 * 1024)

	// Step 1: Read challenge
	rctx, rcancel := context.WithTimeout(s.ctx, 6*time.Second)
	_, data, err := ws.Read(rctx)
	rcancel()
	if err != nil {
		return err
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Type != protocol.TypeAuthChallenge {
		return fmt.Errorf("ожидался auth_challenge от сервера")
	}
	ch, err := protocol.DecodePayload[protocol.AuthChallenge](env)
	if err != nil {
		return err
	}
	sig, err := s.cfg.SignHexNonce(ch.Nonce)
	if err != nil {
		return err
	}
	respBytes, err := protocol.Encode(protocol.TypeAuthResponse, protocol.AuthResponse{
		DeviceID:     s.cfg.DeviceID(),
		DeviceName:   s.cfg.DeviceName,
		PublicKey:    s.cfg.PublicKeyB64,
		Signature:    sig,
		OwnerHash:    s.cfg.OwnerHash(),
		HostReady:    s.IsHostingActive(),
		HostBasePort: s.cfg.HostBasePort,
		EngineName:   s.hostEngine,
	})
	if err != nil {
		return err
	}
	wctx, wcancel := context.WithTimeout(s.ctx, 5*time.Second)
	err = ws.Write(wctx, websocket.MessageText, respBytes)
	wcancel()
	if err != nil {
		return err
	}

	// Step 2: Read AuthOK
	actx, acancel := context.WithTimeout(s.ctx, 6*time.Second)
	_, reply, err := ws.Read(actx)
	acancel()
	if err != nil {
		return err
	}
	var aenv protocol.Envelope
	if err := json.Unmarshal(reply, &aenv); err != nil {
		return err
	}
	if aenv.Type == protocol.TypeError {
		em, _ := protocol.DecodePayload[protocol.ErrorMsg](aenv)
		return fmt.Errorf("auth error: %s", em.Message)
	}
	if aenv.Type != protocol.TypeAuthOK {
		return fmt.Errorf("unexpected auth response: %s", aenv.Type)
	}

	s.mu.Lock()
	s.ws = ws
	s.serverOK = true
	s.connectedURL = url
	s.serverErr = ""
	s.lastPingAt = time.Now()
	s.mu.Unlock()
	s.emitSnapshot()
	_ = s.sendWS(protocol.TypePing, nil)

	for {
		typ, msg, err := ws.Read(s.ctx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			continue
		}
		var e protocol.Envelope
		if err := json.Unmarshal(msg, &e); err != nil {
			continue
		}
		s.handleSignal(e)
	}
}

func (s *WarpLinkService) handleSignal(env protocol.Envelope) {
	switch env.Type {
	case protocol.TypePong:
		s.mu.Lock()
		if !s.lastPingAt.IsZero() {
			s.serverPingMs = time.Since(s.lastPingAt).Milliseconds()
		}
		s.mu.Unlock()

	case protocol.TypeHostListUpdate:
		upd, _ := protocol.DecodePayload[protocol.HostListUpdate](env)
		s.mu.Lock()
		s.myHosts = upd.Hosts
		s.mu.Unlock()
		s.emitSnapshot()

	case protocol.TypeRoomCreated:
		rc, _ := protocol.DecodePayload[protocol.RoomCreated](env)
		s.mu.Lock()
		s.roomActive = true
		s.roomCode = rc.RoomCode
		s.roomGen++
		s.roomPreset = rc.Preset
		s.roomExpiresAt = rc.ExpiresAt
		s.mu.Unlock()
		s.log("info", "Комната создана: "+rc.RoomCode)
		s.emitSnapshot()

	case protocol.TypeRoomClosed:
		s.mu.Lock()
		s.roomActive = false
		s.roomCode = ""
		s.mu.Unlock()
		s.emitSnapshot()

	case protocol.TypeJoinRequest:
		jr, _ := protocol.DecodePayload[protocol.JoinRequest](env)
		if trusted, preset := s.isTrustedFriend(jr.ClientID); trusted {
			_ = s.sendWS(protocol.TypeJoinDecision, protocol.JoinDecision{
				PendingID: jr.PendingID,
				Approved:  true,
				Preset:    preset,
			})
			s.log("info", fmt.Sprintf("Доверенный друг %s подключён автоматически (%s)", jr.ClientName, preset))
		} else {
			s.mu.Lock()
			s.pendingApprovals[jr.PendingID] = jr
			s.mu.Unlock()
			s.emitEvent("app:join_request", jr)
			s.log("info", fmt.Sprintf("Запрос на вход от %s — ждёт твоего одобрения", jr.ClientName))
		}

	case protocol.TypeWaitingApproval:
		wa, _ := protocol.DecodePayload[protocol.WaitingApproval](env)
		s.mu.Lock()
		if s.cliSess != nil {
			s.cliSess.stage = "waiting_approval"
			s.cliSess.hostName = wa.HostName
		}
		s.mu.Unlock()
		s.emitSnapshot()

	case protocol.TypePeerJoined:
		pj, _ := protocol.DecodePayload[protocol.PeerJoined](env)
		go s.handleHostPeerJoined(pj)

	case protocol.TypeRoomMatched:
		rm, _ := protocol.DecodePayload[protocol.RoomMatched](env)
		go s.handleClientRoomMatched(rm)

	case protocol.TypeUpdateCandidates:
		uc, _ := protocol.DecodePayload[protocol.UpdateCandidates](env)
		s.mu.RLock()
		hs := s.hostSessions[uc.SessionID]
		cs := s.cliSess
		s.mu.RUnlock()
		if hs != nil && hs.node != nil {
			if uc.WGPubKey != "" {
				_ = hs.node.SetPeer(uc.WGPubKey)
			}
			s.log("info", fmt.Sprintf("Кандидаты гостя %s: %v", hs.clientName, uc.Candidates))
			hs.node.SetPeerCandidates(uc.Candidates)
		} else if cs != nil && cs.id == uc.SessionID {
			s.log("info", fmt.Sprintf("Кандидаты хоста: %v", uc.Candidates))
			select {
			case cs.peerReady <- uc:
			default:
			}
		}

	case protocol.TypePairRequest:
		pr, _ := protocol.DecodePayload[protocol.PairRequest](env)
		go s.handleHostPairRequest(pr)

	case protocol.TypePairReady:
		pr, _ := protocol.DecodePayload[protocol.PairReady](env)
		s.mu.RLock()
		cs := s.cliSess
		s.mu.RUnlock()
		if cs != nil && cs.id == pr.SessionID {
			select {
			case cs.pairDone <- pr:
			default:
			}
		}

	case protocol.TypePeerLeft:
		pl, _ := protocol.DecodePayload[protocol.PeerLeft](env)
		s.mu.Lock()
		hs := s.hostSessions[pl.SessionID]
		delete(s.hostSessions, pl.SessionID)
		isCli := s.cliSess != nil && s.cliSess.id == pl.SessionID
		s.mu.Unlock()
		if hs != nil {
			s.closeHostSessionResources(hs)
			s.log("info", "Гость вышел: "+hs.clientName)
		}
		if isCli {
			s.DisconnectClient()
			s.log("warn", "Хост отключился: "+pl.Reason)
		}
		s.reconcileEchoCancel()
		s.emitSnapshot()

	case protocol.TypeKicked:
		k, _ := protocol.DecodePayload[protocol.Kicked](env)
		s.DisconnectClient()
		s.log("warn", "Вы отключены хостом: "+k.Reason)

	case protocol.TypeChatMessage:
		cm, _ := protocol.DecodePayload[protocol.ChatMessage](env)
		s.handleIncomingChat(cm)

	case protocol.TypeDisplaysSync:
		dm, _ := protocol.DecodePayload[protocol.DisplaysSyncMsg](env)
		s.handleIncomingDisplaysSync(dm)

	case protocol.TypeSwitchDisplay:
		sd, _ := protocol.DecodePayload[protocol.SwitchDisplayMsg](env)
		go s.handleIncomingSwitchDisplay(sd)

	case protocol.TypeCursorState:
		csMsg, _ := protocol.DecodePayload[protocol.CursorStateMsg](env)
		s.handleIncomingCursorState(csMsg)

	case protocol.TypeError:
		em, _ := protocol.DecodePayload[protocol.ErrorMsg](env)
		s.log("error", "Сервер: "+em.Message)
		s.mu.RLock()
		hasPendingCli := s.cliSess != nil && s.cliSess.id == 0 && (s.cliSess.stage == "connecting_tunnel" || s.cliSess.stage == "waiting_approval")
		s.mu.RUnlock()
		if hasPendingCli {
			s.setClientError(em.Message)
		}
	}
}

func (s *WarpLinkService) handleHostPeerJoined(pj protocol.PeerJoined) {
	if !s.IsHostingActive() {
		if err := s.StartHosting(); err != nil {
			_ = s.sendWS(protocol.TypeKickGuest, protocol.KickGuest{SessionID: pj.SessionID, Reason: err.Error()})
			return
		}
	}
	kp, err := tunnel.GenerateWGKeyPair()
	if err != nil {
		return
	}

	node, err := tunnel.NewWgNode(tunnel.WgNodeConfig{
		LocalTunIP: tunnel.TunnelHostIP,
		MTU:        tunnel.TunnelMTU,
		KeyPair:    kp,
		PeerPubHex: pj.ClientWGPub,
		Obfs:       pj.Obfs,
		Bind: tunnel.MagicBindConfig{
			SessionID:      pj.SessionID,
			RelayTokenHex:  pj.Relay.RelayToken,
			RelayUDPAddr:   pj.Relay.UDPAddr,
			WSSFallbackURL: pj.Relay.WSSFallbackURL,
			PreferRelay:    s.cfg.PreferRelay,
		},
	})
	if err != nil {
		s.log("error", "Ошибка запуска туннеля хоста: "+err.Error())
		return
	}

	basePort := pj.HostBasePort
	if basePort < 1029 {
		basePort = s.cfg.HostBasePort
	}
	fwd, err := tunnel.StartHostForwarder(s.ctx, node.Net(), netip.MustParseAddr(tunnel.TunnelHostIP), basePort, "127.0.0.1")
	if err != nil {
		node.Close()
		s.log("error", "Ошибка HostForwarder: "+err.Error())
		return
	}

	cands := node.LocalCandidates(s.ctx)
	s.log("info", fmt.Sprintf("Локальные кандидаты хоста: %v", cands))
	node.SetPeerCandidates(pj.Candidates)

	s.mu.Lock()
	knownUUID := s.peerMap[pj.ClientID]
	guestColor := cursor.GuestColorForIndex(len(s.hostSessions))
	hs := &hostSession{
		id:              pj.SessionID,
		clientID:        pj.ClientID,
		clientName:      pj.ClientName,
		cursorColor:     guestColor,
		preset:          pj.Preset,
		perms:           protocol.PermissionsForPreset(pj.Preset),
		clientUUID:      knownUUID,
		node:            node,
		forwarder:       fwd,
		extraForwarders: make(map[string]*tunnel.HostForwarder),
		lastSample:      time.Now(),
	}
	s.hostSessions[pj.SessionID] = hs
	specs := s.activeDisplaySpecsLocked()
	s.mu.Unlock()

	_ = s.sendWS(protocol.TypeUpdateCandidates, protocol.UpdateCandidates{
		SessionID:  pj.SessionID,
		WGPubKey:   kp.PublicHex,
		Candidates: cands,
	})
	s.startHostCursorUDP(hs)
	s.syncForwardersForSession(hs, specs)
	s.pushCursorStateToGuest(pj.SessionID)
	s.sendDisplaysSyncTo(pj.SessionID, false)
	go s.syncGuestApolloPermissions(pj.SessionID)
	go s.reconcileEchoCancel()
	if pj.P2PToken != "" {
		go s.startP2PListener(pj.P2PToken, true, node)
	}
	s.log("info", fmt.Sprintf("Подключается: %s (%s)", pj.ClientName, pj.Preset))
	s.emitSnapshot()
}

func (s *WarpLinkService) handleHostPairRequest(pr protocol.PairRequest) {
	s.mu.RLock()
	hs := s.hostSessions[pr.SessionID]
	proc := s.hostProc
	s.mu.RUnlock()
	if hs == nil || proc == nil {
		_ = s.sendWS(protocol.TypePairReady, protocol.PairReady{
			SessionID: pr.SessionID,
			OK:        false,
			Error:     "host engine not ready",
		})
		return
	}

	api := proc.API()
	before, _ := api.ListClients(s.ctx)
	beforeSet := make(map[string]bool, len(before))
	for _, c := range before {
		beforeSet[c.UUID] = true
	}

	if err := api.SubmitPINWithRetry(s.ctx, pr.PIN, pr.ClientName, 16*time.Second); err != nil {
		s.log("error", "Ошибка авто-спаривания (PIN): "+err.Error())
		_ = s.sendWS(protocol.TypePairReady, protocol.PairReady{
			SessionID: pr.SessionID,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}

	// Locate newly paired (or connected) client UUID and apply full guest permissions.
	var matched engine.PairedClient
	var found bool
	for i := 0; i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		after, err := api.ListClients(s.ctx)
		if err != nil {
			continue
		}
		for _, c := range after {
			if !beforeSet[c.UUID] {
				matched = c
				found = true
				break
			}
		}
		if !found {
			matched, found = s.matchApolloClientLockedCheck(after, hs.clientUUID, pr.ClientName, pr.SessionID)
		}
		if found {
			break
		}
	}
	if found {
		s.mu.RLock()
		perms := hs.perms
		if cur := s.hostSessions[pr.SessionID]; cur != nil {
			perms = cur.perms
		}
		s.mu.RUnlock()
		_, _ = api.UpdateClientPermissions(s.ctx, matched, engine.ApolloPermMaskForGuest(perms))
	}

	s.mu.Lock()
	if cur := s.hostSessions[pr.SessionID]; cur != nil {
		cur.paired = true
		if found {
			cur.clientUUID = matched.UUID
		}
	}
	if found && hs.clientID != "" {
		s.peerMap[hs.clientID] = matched.UUID
		s.savePeerMapLocked()
	}
	s.mu.Unlock()

	_ = s.sendWS(protocol.TypePairReady, protocol.PairReady{
		SessionID:  pr.SessionID,
		OK:         true,
		AppName:    s.cfg.HostAppName,
		ClientUUID: matched.UUID,
	})
	s.log("info", "Авто-спаривание выполнено для "+pr.ClientName)
	s.emitSnapshot()
}

func (s *WarpLinkService) handleClientRoomMatched(rm protocol.RoomMatched) {
	s.mu.Lock()
	cs := s.cliSess
	if cs == nil {
		s.mu.Unlock()
		return
	}
	cs.id = rm.SessionID
	cs.hostName = rm.HostName
	cs.basePort = rm.HostBasePort
	cs.appName = rm.AppName
	if cs.appName == "" {
		cs.appName = "Desktop"
	}
	cs.stage = "connecting_tunnel"
	kp := cs.keyPair
	s.mu.Unlock()
	s.emitSnapshot()

	if kp.PrivateHex == "" {
		var err error
		kp, err = tunnel.GenerateWGKeyPair()
		if err != nil {
			s.setClientError(err.Error())
			return
		}
	}

	node, err := tunnel.NewWgNode(tunnel.WgNodeConfig{
		LocalTunIP: tunnel.TunnelClientIP,
		MTU:        tunnel.TunnelMTU,
		KeyPair:    kp,
		PeerPubHex: rm.HostWGPub,
		Obfs:       rm.Obfs,
		Bind: tunnel.MagicBindConfig{
			SessionID:      rm.SessionID,
			RelayTokenHex:  rm.Relay.RelayToken,
			RelayUDPAddr:   rm.Relay.UDPAddr,
			WSSFallbackURL: rm.Relay.WSSFallbackURL,
			PreferRelay:    s.cfg.PreferRelay,
		},
	})
	if err != nil {
		s.setClientError("Ошибка запуска туннеля: " + err.Error())
		return
	}

	cands := node.LocalCandidates(s.ctx)
	s.log("info", fmt.Sprintf("Локальные кандидаты клиента: %v", cands))
	_ = s.sendWS(protocol.TypeUpdateCandidates, protocol.UpdateCandidates{
		SessionID:  rm.SessionID,
		WGPubKey:   kp.PublicHex,
		Candidates: cands,
	})

	s.mu.Lock()
	if s.cliSess != cs {
		s.mu.Unlock()
		node.Close()
		return
	}
	cs.node = node
	s.mu.Unlock()

	if rm.P2PToken != "" {
		go s.startP2PListener(rm.P2PToken, false, node)
	}

	// Wait for host WG public key & candidates.
	if rm.HostWGPub == "" {
		select {
		case uc := <-cs.peerReady:
			if uc.WGPubKey != "" {
				if err := node.SetPeer(uc.WGPubKey); err != nil {
					s.setClientError("SetPeer failed: " + err.Error())
					return
				}
			}
			node.SetPeerCandidates(uc.Candidates)
		case <-time.After(12 * time.Second):
			s.setClientError("Таймаут ответа от хоста")
			return
		}
	} else {
		node.SetPeerCandidates(rm.Candidates)
	}

	proxy, err := tunnel.StartClientProxy(s.ctx, node.Net(), netip.MustParseAddr(tunnel.TunnelHostIP), rm.HostBasePort, "")
	if err != nil {
		s.setClientError("Ошибка локального прокси: " + err.Error())
		return
	}

	s.mu.Lock()
	if s.cliSess != cs {
		s.mu.Unlock()
		_ = proxy.Close()
		node.Close()
		return
	}
	cs.proxy = proxy
	cs.localIP = proxy.LocalIP()
	cs.stage = "pairing"
	csCtx := cs.ctx
	s.mu.Unlock()
	if csCtx == nil {
		csCtx = s.ctx
	}
	s.emitSnapshot()

	// Wait for AmneziaWG tunnel HTTP /serverinfo before starting pairing.
	hostUniqueID, err := waitForTunnelHTTP(csCtx, proxy.LocalIP(), rm.HostBasePort, 12*time.Second)
	if err != nil {
		if csCtx.Err() != nil {
			return
		}
		s.setClientError("Туннель не ответил (/serverinfo): " + err.Error())
		return
	}

	// Prune stale/duplicate hosts in Moonlight.ini so Moonlight never confuses old UUIDs or Radmin mDNS entries.
	_ = s.moonlight.PruneStaleHosts(proxy.LocalIP(), hostUniqueID)

	// Skip pairing completely if Moonlight is already paired with this host.
	// This avoids re-triggering Apollo's browser popup (https://localhost:<port+1>/pin#PIN)
	// on every reconnect and starts streaming immediately.
	if s.moonlight.IsPaired(csCtx, proxy.LocalIP(), rm.HostBasePort) {
		s.log("info", "Хост уже спарен, пропускаю pairing и запускаю стрим...")
	} else {
		// Zero-touch auto-pairing: run Moonlight pair --pin and send PIN via signaling in parallel.
		// The host retries POST /api/pin until Moonlight opens its pairing handshake.
		pin := random4DigitPIN()
		pairCtx, pairCancel := context.WithTimeout(csCtx, 20*time.Second)
		defer pairCancel()

		pairErrCh := make(chan error, 1)
		go func() {
			pairErrCh <- s.moonlight.Pair(pairCtx, proxy.LocalIP(), rm.HostBasePort, pin)
		}()

		select {
		case <-csCtx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}
		_ = s.sendWS(protocol.TypePairRequest, protocol.PairRequest{
			SessionID:  rm.SessionID,
			PIN:        pin,
			ClientName: s.cfg.DeviceName,
		})

		// Wait for Moonlight pair result OR host PairReady{OK:true}.
		// Moonlight-qt 6.2 CLI `pair` may stay in its Qt event loop after pairchallenge completes,
		// so once the host confirms PairReady{OK:true} (new client saved in Apollo), we give Moonlight
		// a brief grace period to flush Moonlight.ini, then cancel the pair process and start streaming.
		var pairErr error
		var hostConfirmed bool
		var gotPairResult bool
		for !gotPairResult {
			select {
			case <-csCtx.Done():
				return
			case pr := <-cs.pairDone:
				if pr.OK {
					hostConfirmed = true
					s.log("info", "Хост подтвердил авто-спаривание, запускаю стрим...")
					select {
					case err := <-pairErrCh:
						pairErr = err
					case <-time.After(1200 * time.Millisecond):
						pairCancel()
					case <-csCtx.Done():
						return
					}
					gotPairResult = true
				} else {
					s.log("warn", "Хост не смог подтвердить PIN: "+pr.Error)
				}
			case err := <-pairErrCh:
				pairErr = err
				gotPairResult = true
			case <-pairCtx.Done():
				pairErr = fmt.Errorf("таймаут авто-спаривания (20с)")
				gotPairResult = true
			}
		}

		if pairErr != nil && !hostConfirmed {
			low := strings.ToLower(pairErr.Error())
			alreadyPaired := strings.Contains(low, "already paired") || strings.Contains(low, "уже")
			if !alreadyPaired {
				s.setClientError("Авто-спаривание не удалось: " + pairErr.Error())
				return
			}
			s.log("info", "Хост уже спарен, запускаю стрим...")
		}
	}

	s.mu.Lock()
	if s.cliSess != cs {
		s.mu.Unlock()
		return
	}
	cs.stage = "streaming"
	remoteStreams := append([]protocol.DisplayStreamSpec(nil), s.remoteActiveStreams...)
	forceAbs := s.cursorState.Enabled && !s.cursorState.RealMouse
	s.mu.Unlock()
	s.emitSnapshot()
	s.log("info", fmt.Sprintf("Запуск Moonlight -> %s:%d (%s)", proxy.LocalIP(), rm.HostBasePort, cs.appName))

	dmOverride := ""
	if len(remoteStreams) > 1 {
		dmOverride = "windowed"
	}
	primDispIdx := uint8(0)
	primW, primH := 1920, 1080
	if len(remoteStreams) > 0 {
		primDispIdx = uint8(remoteStreams[0].Index)
		if remoteStreams[0].Width > 0 && remoteStreams[0].Height > 0 {
			primW, primH = remoteStreams[0].Width, remoteStreams[0].Height
		}
	}
	pid, err := s.moonlight.StartStreamForDisplay(csCtx, "primary", primDispIdx, engine.StreamOptions{
		HostAddr:            proxy.LocalIP(),
		BasePort:            rm.HostBasePort,
		AppName:             cs.appName,
		Preset:              s.cfg.Stream,
		ForceAbsoluteMouse:  forceAbs,
		DisplayModeOverride: dmOverride,
	})
	if err != nil {
		s.setClientError(err.Error())
		return
	}

	s.startClientCursorUDP(cs)
	guestDisplays := engine.ListDisplays()
	totalStreams := 1
	if len(remoteStreams) > 1 {
		totalStreams = len(remoteStreams)
	}
	go s.placeAndTrackMoonlight(csCtx, cs, pid, 0, totalStreams, primDispIdx, primW, primH, guestDisplays)
	if len(remoteStreams) > 1 {
		go s.reconcileClientStreams(cs, remoteStreams, false)
	}
	go func() {
		// Wait until all moonlight windows exit before tearing down client session.
		for {
			select {
			case <-csCtx.Done():
				return
			case <-time.After(1 * time.Second):
			}
			if len(s.moonlight.ActiveStreams()) == 0 {
				s.mu.Lock()
				same := s.cliSess == cs
				s.mu.Unlock()
				if same {
					s.DisconnectClient()
					s.log("info", "Сессия стриминга завершена")
				}
				return
			}
		}
	}()
}

func (s *WarpLinkService) statsLoop() {
	defer s.wg.Done()
	t := time.NewTicker(1 * time.Second)
	pingTicker := time.NewTicker(10 * time.Second)
	defer t.Stop()
	defer pingTicker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-pingTicker.C:
			s.mu.Lock()
			ok := s.serverOK
			if ok {
				s.lastPingAt = time.Now()
			}
			s.mu.Unlock()
			if ok {
				_ = s.sendWS(protocol.TypePing, nil)
			}
		case <-t.C:
			now := time.Now()
			changed := false
			var logMsgs []string
			var warnMsgs []string
			s.mu.Lock()
			isHosting := s.hosting
			echoEnabled := s.cfg.EchoCancelDiscord
			prevLeak := s.lastLeakKey
			for _, hs := range s.hostSessions {
				if hs.node == nil {
					continue
				}
				bs := hs.node.Stats()
				if bs.RouteMode == tunnel.RouteP2PDirect && !bs.ViaRadmin && !hs.loggedDirectWAN {
					hs.loggedDirectWAN = true
					logMsgs = append(logMsgs, fmt.Sprintf("Прямой WAN UDP пробит для %s (%.0f мс) — стрим идёт в обход Radmin!", hs.clientName, bs.RTTMs))
				}
				dt := now.Sub(hs.lastSample).Seconds()
				if dt > 0.2 {
					hs.txMbps = float64(bs.TxBytes-hs.lastTx) * 8 / (dt * 1_000_000)
					hs.rxMbps = float64(bs.RxBytes-hs.lastRx) * 8 / (dt * 1_000_000)
					hs.lastTx = bs.TxBytes
					hs.lastRx = bs.RxBytes
					hs.lastSample = now
					changed = true
				}
			}
			if s.cliSess != nil && s.cliSess.node != nil {
				bs := s.cliSess.node.Stats()
				if bs.RouteMode == tunnel.RouteP2PDirect && !bs.ViaRadmin && !s.cliSess.loggedDirect {
					s.cliSess.loggedDirect = true
					logMsgs = append(logMsgs, fmt.Sprintf("Прямой WAN UDP пробит (%.0f мс) — стрим идёт в обход Radmin!", bs.RTTMs))
				}
				dt := now.Sub(s.cliSess.lastSample).Seconds()
				if dt > 0.2 {
					s.cliSess.txMbps = float64(bs.TxBytes-s.cliSess.lastTx) * 8 / (dt * 1_000_000)
					s.cliSess.rxMbps = float64(bs.RxBytes-s.cliSess.lastRx) * 8 / (dt * 1_000_000)
					s.cliSess.lastTx = bs.TxBytes
					s.cliSess.lastRx = bs.RxBytes
					s.cliSess.lastSample = now
					changed = true
				}
			}
			s.mu.Unlock()
			if isHosting && echoEnabled {
				ec := s.echoCancel.Status(true)
				leakKey := strings.Join(ec.LeakApps, ",")
				if leakKey != prevLeak {
					s.mu.Lock()
					s.lastLeakKey = leakKey
					s.mu.Unlock()
					changed = true
					if len(ec.LeakApps) > 0 {
						realName := ec.RealDeviceName
						if realName == "" {
							realName = "Динамики/наушники"
						}
						warnMsgs = append(warnMsgs, fmt.Sprintf("%s обошёл системный pin и играет в %s — выбери в %s → Голос и видео → Вывод: %s (вместо Default)", strings.Join(ec.LeakApps, ", "), ec.VirtualDeviceName, ec.LeakApps[0], realName))
					}
				}
			} else if prevLeak != "" {
				s.mu.Lock()
				s.lastLeakKey = ""
				s.mu.Unlock()
				changed = true
			}
			for _, m := range logMsgs {
				s.log("info", m)
			}
			for _, m := range warnMsgs {
				s.log("warn", m)
			}
			if changed {
				s.emitSnapshot()
			}
		}
	}
}

var reServerUniqueID = regexp.MustCompile(`(?i)<uniqueid>([^<]+)</uniqueid>`)

func waitForTunnelHTTP(ctx context.Context, host string, port int, timeout time.Duration) (string, error) {
	target := fmt.Sprintf("http://%s:%d/serverinfo", host, port)
	cli := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", err
		}
		resp, err := cli.Do(req)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var uid string
				if m := reServerUniqueID.FindSubmatch(body); len(m) == 2 {
					uid = strings.TrimSpace(string(m[1]))
				}
				return uid, nil
			}
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return "", lastErr
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func random4DigitPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "4821"
	}
	return fmt.Sprintf("%04d", n.Int64())
}
