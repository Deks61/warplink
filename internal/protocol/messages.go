package protocol

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
)

// Envelope is the top-level JSON message exchanged over WSS signaling.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func Encode(msgType string, payload any) ([]byte, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	return json.Marshal(Envelope{Type: msgType, Payload: raw})
}

func DecodePayload[T any](env Envelope) (T, error) {
	var out T
	if len(env.Payload) == 0 {
		return out, nil
	}
	err := json.Unmarshal(env.Payload, &out)
	return out, err
}

// Message types
const (
	TypeAuthChallenge       = "auth_challenge"
	TypeAuthResponse        = "auth_response"
	TypeAuthOK              = "auth_ok"
	TypeError               = "error"
	TypePing                = "ping"
	TypePong                = "pong"
	TypeHostStatusUpdate    = "host_status_update"
	TypeHostListUpdate      = "host_list_update"
	TypeConnectPersonalHost = "connect_personal_host"
	TypeCreateRoom          = "create_room"
	TypeRoomCreated         = "room_created"
	TypeCloseRoom           = "close_room"
	TypeRoomClosed          = "room_closed"
	TypeJoinRoom            = "join_room"
	TypeJoinRequest         = "join_request"
	TypeWaitingApproval     = "waiting_approval"
	TypeJoinDecision        = "join_decision"
	TypeRoomMatched         = "room_matched"
	TypePeerJoined          = "peer_joined"
	TypePeerLeft            = "peer_left"
	TypeUpdateCandidates    = "update_candidates"
	TypePairRequest         = "pair_request"
	TypePairReady           = "pair_ready"
	TypeKickGuest           = "kick_guest"
	TypeKicked              = "kicked"
	TypeChatMessage         = "chat_message"
	TypeDisplaysSync        = "displays_sync"
	TypeSwitchDisplay       = "switch_display"
	TypeCursorState         = "cursor_state"
)

type PermissionPreset string

const (
	PermViewOnly    PermissionPreset = "view_only"
	PermCoopGamepad PermissionPreset = "coop_gamepad"
	PermFullControl PermissionPreset = "full_control"
)

type GuestPermissions struct {
	Gamepad            bool `json:"gamepad"`
	Keyboard           bool `json:"keyboard"`
	Mouse              bool `json:"mouse"`
	VirtualCursor      bool `json:"virtual_cursor"`
	VirtualCursorClick bool `json:"virtual_cursor_click"`
}

func PermissionsForPreset(preset PermissionPreset) GuestPermissions {
	switch preset {
	case PermViewOnly:
		return GuestPermissions{Gamepad: false, Keyboard: false, Mouse: false, VirtualCursor: true, VirtualCursorClick: false}
	case PermCoopGamepad:
		return GuestPermissions{Gamepad: true, Keyboard: false, Mouse: false, VirtualCursor: true, VirtualCursorClick: false}
	case PermFullControl:
		// Full Control uses the dual interactive working cursor by default (host keeps their own cursor free).
		return GuestPermissions{Gamepad: true, Keyboard: true, Mouse: false, VirtualCursor: true, VirtualCursorClick: true}
	default:
		return GuestPermissions{Gamepad: true, Keyboard: false, Mouse: false, VirtualCursor: true, VirtualCursorClick: false}
	}
}

func PresetFromPermissions(p GuestPermissions) PermissionPreset {
	if p.Gamepad && p.Keyboard && (p.Mouse || p.VirtualCursorClick) {
		return PermFullControl
	}
	if p.Gamepad && !p.Keyboard && !p.Mouse && !p.VirtualCursorClick {
		return PermCoopGamepad
	}
	if !p.Gamepad && !p.Keyboard && !p.Mouse && !p.VirtualCursorClick {
		return PermViewOnly
	}
	return PermFullControl
}

func (p PermissionPreset) Valid() bool {
	switch p {
	case PermViewOnly, PermCoopGamepad, PermFullControl:
		return true
	default:
		return false
	}
}

type ErrorMsg struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AuthChallenge struct {
	Nonce string `json:"nonce"` // hex-encoded 32 random bytes
}

type AuthResponse struct {
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	PublicKey    string `json:"public_key"` // base64 Ed25519 pubkey
	Signature    string `json:"signature"`  // base64 Ed25519 signature of nonce bytes
	OwnerHash    string `json:"owner_hash"` // SHA-256 hex of shared owner token
	GPU          string `json:"gpu,omitempty"`
	HostReady    bool   `json:"host_ready"`
	HostBasePort int    `json:"host_base_port"`
	EngineName   string `json:"engine_name,omitempty"`
}

type AuthOK struct {
	DeviceID   string `json:"device_id"`
	UDPAddr    string `json:"udp_addr"`
	ServerTime int64  `json:"server_time"`
}

type HostStatusUpdate struct {
	HostReady    bool   `json:"host_ready"`
	HostBasePort int    `json:"host_base_port"`
	GPU          string `json:"gpu,omitempty"`
	EngineName   string `json:"engine_name,omitempty"`
	DeviceName   string `json:"device_name,omitempty"`
}

type HostInfo struct {
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	GPU          string `json:"gpu,omitempty"`
	Online       bool   `json:"online"`
	HostReady    bool   `json:"host_ready"`
	HostBasePort int    `json:"host_base_port"`
	EngineName   string `json:"engine_name,omitempty"`
}

type HostListUpdate struct {
	Hosts []HostInfo `json:"hosts"`
}

// ObfsConfig defines AmneziaWG obfuscation parameters generated per session.
type ObfsConfig struct {
	Jc   int    `json:"jc"`
	Jmin int    `json:"jmin"`
	Jmax int    `json:"jmax"`
	S1   int    `json:"s1"`
	S2   int    `json:"s2"`
	H1   uint32 `json:"h1"`
	H2   uint32 `json:"h2"`
	H3   uint32 `json:"h3"`
	H4   uint32 `json:"h4"`
}

// GenerateObfsConfig returns safe randomized AmneziaWG parameters:
// - H1..H4 are distinct values > 4 (avoiding standard WireGuard types 1..4)
// - S1+56 != S2 (per AmneziaWG invariant: 148+S1 != 92+S2)
// - Small padding (S1/S2 <= 64, Jmax <= 80) to keep MTU safely inside 1360 B.
func GenerateObfsConfig() (ObfsConfig, error) {
	randRange := func(min, max int) (int, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
		if err != nil {
			return 0, err
		}
		return min + int(n.Int64()), nil
	}
	randU32 := func(used map[uint32]bool) (uint32, error) {
		var buf [4]byte
		for {
			if _, err := rand.Read(buf[:]); err != nil {
				return 0, err
			}
			v := binary.LittleEndian.Uint32(buf[:])
			if v > 100 && v < 0x7FFFFFFF && !used[v] {
				used[v] = true
				return v, nil
			}
		}
	}

	jc, err := randRange(3, 5)
	if err != nil {
		return ObfsConfig{}, err
	}
	jmin, err := randRange(24, 48)
	if err != nil {
		return ObfsConfig{}, err
	}
	jmax, err := randRange(jmin+8, 80)
	if err != nil {
		return ObfsConfig{}, err
	}
	s1, err := randRange(16, 48)
	if err != nil {
		return ObfsConfig{}, err
	}
	s2, err := randRange(16, 48)
	if err != nil {
		return ObfsConfig{}, err
	}
	if s1+56 == s2 {
		s2 += 4
	}

	used := make(map[uint32]bool, 4)
	h1, err := randU32(used)
	if err != nil {
		return ObfsConfig{}, err
	}
	h2, err := randU32(used)
	if err != nil {
		return ObfsConfig{}, err
	}
	h3, err := randU32(used)
	if err != nil {
		return ObfsConfig{}, err
	}
	h4, err := randU32(used)
	if err != nil {
		return ObfsConfig{}, err
	}

	return ObfsConfig{
		Jc:   jc,
		Jmin: jmin,
		Jmax: jmax,
		S1:   s1,
		S2:   s2,
		H1:   h1,
		H2:   h2,
		H3:   h3,
		H4:   h4,
	}, nil
}

type RelayConfig struct {
	SessionID      uint32 `json:"session_id"`
	RelayToken     string `json:"relay_token"` // hex HMAC-SHA256 bound to session+role
	UDPAddr        string `json:"udp_addr"`
	WSSFallbackURL string `json:"wss_fallback_url"`
	Role           string `json:"role"` // "host" or "client"
}

type CreateRoom struct {
	Preset          PermissionPreset `json:"preset"`
	MaxGuests       int              `json:"max_guests,omitempty"`
	HostBasePort    int              `json:"host_base_port"`
	AppName         string           `json:"app_name,omitempty"`
	RequireApproval *bool            `json:"require_approval,omitempty"`
}

type JoinRequest struct {
	PendingID  string           `json:"pending_id"`
	RoomCode   string           `json:"room_code"`
	ClientID   string           `json:"client_id"`
	ClientName string           `json:"client_name"`
	RemoteIP   string           `json:"remote_ip,omitempty"`
	Preset     PermissionPreset `json:"preset"`
}

type WaitingApproval struct {
	PendingID  string `json:"pending_id"`
	RoomCode   string `json:"room_code"`
	HostName   string `json:"host_name"`
	TimeoutSec int    `json:"timeout_sec"`
}

type JoinDecision struct {
	PendingID string           `json:"pending_id"`
	Approved  bool             `json:"approved"`
	Preset    PermissionPreset `json:"preset,omitempty"`
	Reason    string           `json:"reason,omitempty"`
}

type RoomCreated struct {
	RoomCode  string           `json:"room_code"`
	Preset    PermissionPreset `json:"preset"`
	ExpiresAt int64            `json:"expires_at"`
}

type CloseRoom struct {
	RoomCode string `json:"room_code"`
}

type RoomClosed struct {
	RoomCode string `json:"room_code"`
	Reason   string `json:"reason"`
}

type JoinRoom struct {
	RoomCode   string   `json:"room_code"`
	WGPubKey   string   `json:"wg_pub_key"`
	Candidates []string `json:"candidates"`
	ClientName string   `json:"client_name"`
}

type ConnectPersonalHost struct {
	TargetDeviceID string   `json:"target_device_id"`
	WGPubKey       string   `json:"wg_pub_key"`
	Candidates     []string `json:"candidates"`
	ClientName     string   `json:"client_name"`
}

type DisplayMeta struct {
	ID         string `json:"id"`
	Index      int    `json:"index"`
	Name       string `json:"name"`
	GPU        string `json:"gpu,omitempty"`
	Primary    bool   `json:"primary"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PosX       int    `json:"pos_x"`
	PosY       int    `json:"pos_y"`
	RefreshHz  int    `json:"refresh_hz"`
	Resolution string `json:"resolution"`
}

type DisplayStreamSpec struct {
	DisplayID string `json:"display_id"`
	Index     int    `json:"index"`
	Name      string `json:"name"`
	BasePort  int    `json:"base_port"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	PosX      int    `json:"pos_x"`
	PosY      int    `json:"pos_y"`
	Primary   bool   `json:"primary"`
	HasAudio  bool   `json:"has_audio"`
}

type DisplaysSyncMsg struct {
	SessionID        uint32              `json:"session_id,omitempty"`
	AllDisplays      []DisplayMeta       `json:"all_displays"`
	ActiveStreams    []DisplayStreamSpec `json:"active_streams"`
	GuestCanSwitch   bool                `json:"guest_can_switch"`
	ReconnectPrimary bool                `json:"reconnect_primary,omitempty"`
}

type SwitchDisplayMsg struct {
	SessionID  uint32   `json:"session_id,omitempty"`
	Mode       string   `json:"mode"` // "single" | "multi"
	DisplayIDs []string `json:"display_ids"`
}

type CursorStateMsg struct {
	SessionID   uint32 `json:"session_id,omitempty"`
	Enabled     bool   `json:"enabled"`
	Interactive bool   `json:"interactive"`
	RealMouse   bool   `json:"real_mouse"`
	ColorHex    string `json:"color_hex,omitempty"`
	GuestName   string `json:"guest_name,omitempty"`
}

type PeerJoined struct {
	SessionID    uint32              `json:"session_id"`
	RoomCode     string              `json:"room_code,omitempty"`
	IsPersonal   bool                `json:"is_personal"`
	ClientID     string              `json:"client_id"`
	ClientName   string              `json:"client_name"`
	Preset       PermissionPreset    `json:"preset"`
	ClientWGPub  string              `json:"client_wg_pub"`
	Candidates   []string            `json:"candidates"`
	Obfs         ObfsConfig          `json:"obfs"`
	Relay        RelayConfig         `json:"relay"`
	HostBasePort int                 `json:"host_base_port"`
	P2PToken     string              `json:"p2p_token,omitempty"`
	HostDisplays []DisplayStreamSpec `json:"host_displays,omitempty"`
}

type RoomMatched struct {
	SessionID    uint32              `json:"session_id"`
	RoomCode     string              `json:"room_code,omitempty"`
	IsPersonal   bool                `json:"is_personal"`
	HostID       string              `json:"host_id"`
	HostName     string              `json:"host_name"`
	HostBasePort int                 `json:"host_base_port"`
	AppName      string              `json:"app_name"`
	Preset       PermissionPreset    `json:"preset"`
	HostWGPub    string              `json:"host_wg_pub"`
	Candidates   []string            `json:"candidates"`
	Obfs         ObfsConfig          `json:"obfs"`
	Relay        RelayConfig         `json:"relay"`
	P2PToken     string              `json:"p2p_token,omitempty"`
	HostDisplays []DisplayStreamSpec `json:"host_displays,omitempty"`
}

type UpdateCandidates struct {
	SessionID  uint32   `json:"session_id"`
	WGPubKey   string   `json:"wg_pub_key,omitempty"`
	Candidates []string `json:"candidates"`
}

type PairRequest struct {
	SessionID  uint32 `json:"session_id"`
	PIN        string `json:"pin"`
	ClientName string `json:"client_name"`
}

type PairReady struct {
	SessionID  uint32 `json:"session_id"`
	OK         bool   `json:"ok"`
	AppName    string `json:"app_name"`
	Error      string `json:"error,omitempty"`
	ClientUUID string `json:"client_uuid,omitempty"`
}

type PeerLeft struct {
	SessionID uint32 `json:"session_id"`
	PeerID    string `json:"peer_id"`
	Reason    string `json:"reason"`
}

type KickGuest struct {
	SessionID uint32 `json:"session_id"`
	Reason    string `json:"reason,omitempty"`
}

type Kicked struct {
	SessionID uint32 `json:"session_id"`
	Reason    string `json:"reason"`
}

type ChatMessage struct {
	ID         uint64 `json:"id"`
	SessionID  uint32 `json:"session_id,omitempty"`
	RoomCode   string `json:"room_code,omitempty"`
	SenderID   string `json:"sender_id,omitempty"`
	SenderName string `json:"sender_name"`
	Text       string `json:"text"`
	IsAI       bool   `json:"is_ai,omitempty"`
	TS         int64  `json:"ts"`
}

// UDP wire framing constants shared between server relay and client MagicBind.
const (
	UDPMagicSTUNProbe = "WLSTUN01" // 8 bytes + 4-byte nonce -> server replies UDPMagicSTUNResp + nonce + ip:port
	UDPMagicSTUNResp  = "WLSTUNOK" // 8 bytes + 4-byte nonce + UTF-8 ip:port
	UDPMagicRelayReg  = "WLREG001" // 8 bytes + 4-byte BE sessionID + 32-byte raw HMAC token
	UDPMagicRelayOK   = "WLREGOK1" // 8 bytes + 4-byte BE sessionID
	UDPMagicPunch     = "WLPUNCH1" // 8 bytes + 4-byte BE sessionID + 4-byte nonce
	UDPMagicPong      = "WLPONG01" // 8 bytes + 4-byte BE sessionID + 4-byte nonce
)

// FormatRoomCode formats a 6-digit string as XXX-XXX.
func FormatRoomCode(digits string) string {
	clean := NormalizeRoomCode(digits)
	if len(clean) == 6 {
		return clean[:3] + "-" + clean[3:]
	}
	return digits
}

// NormalizeRoomCode strips dashes and spaces from a room code.
func NormalizeRoomCode(code string) string {
	out := make([]byte, 0, len(code))
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c >= '0' && c <= '9' {
			out = append(out, c)
		}
	}
	return string(out)
}

func GenerateRoomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%03d-%03d", n.Int64()/1000, n.Int64()%1000), nil
}
