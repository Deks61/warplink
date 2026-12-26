package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/local/warplink/internal/protocol"
)

type Config struct {
	HTTPAddr            string
	UDPAddr             string
	PublicHost          string
	PublicUDPPort       int
	PublicScheme        string // "ws" or "wss"
	AuthSecret          string
	RoomTTL             time.Duration
	ApprovalTimeout     time.Duration
	MaxBadJoins         int
	Logger              *slog.Logger
	FriendPingHandler    http.HandlerFunc
	FriendInviteHandler  http.HandlerFunc
	FriendKnockHandler   http.HandlerFunc
	FriendPreviewHandler http.HandlerFunc
}

type peerConn struct {
	id           string
	deviceName   string
	ownerHash    string
	pubKey       ed25519.PublicKey
	gpu          string
	engineName   string
	hostReady    bool
	hostBasePort int
	remoteIP     string

	ws      *websocket.Conn
	writeMu sync.Mutex
	closed  bool
}

func (p *peerConn) send(ctx context.Context, msgType string, payload any) error {
	data, err := protocol.Encode(msgType, payload)
	if err != nil {
		return err
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if p.closed {
		return net.ErrClosed
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return p.ws.Write(wctx, websocket.MessageText, data)
}

type room struct {
	code            string
	hostID          string
	preset          protocol.PermissionPreset
	hostBasePort    int
	appName         string
	maxGuests       int
	requireApproval bool
	expiresAt       time.Time
	guestCount      int
}

type pendingJoin struct {
	id          string
	roomNorm    string
	roomCode    string
	hostID      string
	clientID    string
	clientName  string
	preset      protocol.PermissionPreset
	basePort    int
	appName     string
	clientWGPub string
	clientCands []string
	timer       *time.Timer
}

type activeSession struct {
	id         uint32
	roomCode   string
	isPersonal bool
	hostID     string
	clientID   string
	preset     protocol.PermissionPreset
	createdAt  time.Time
}

type rateEntry struct {
	badCount int
	resetAt  time.Time
}

// SignalingServer coordinates authentication, personal device directories,
// invite rooms, candidate exchange, pairing PIN forwarding, and session lifecycle.
type SignalingServer struct {
	cfg    Config
	logger *slog.Logger
	relay  *RelayServer

	mu           sync.RWMutex
	peers        map[string]*peerConn          // deviceID -> peerConn
	owners       map[string]map[string]bool    // ownerHash -> set of deviceID
	rooms        map[string]*room              // normalized 6-digit code -> room
	sessions     map[uint32]*activeSession     // sessionID -> activeSession
	peerSess     map[string]map[uint32]bool    // deviceID -> set of sessionIDs
	pendingJoins map[string]*pendingJoin       // pendingID -> pendingJoin
	rateLimits   map[string]*rateEntry         // remoteIP -> bad room join attempts
}

func NewSignalingServer(cfg Config) (*SignalingServer, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.RoomTTL <= 0 {
		cfg.RoomTTL = 2 * time.Hour
	}
	if cfg.ApprovalTimeout <= 0 {
		cfg.ApprovalTimeout = 45 * time.Second
	}
	if cfg.MaxBadJoins <= 0 {
		cfg.MaxBadJoins = 8
	}
	if cfg.PublicScheme == "" {
		cfg.PublicScheme = "wss"
	}
	if cfg.PublicUDPPort == 0 {
		cfg.PublicUDPPort = 51820
	}

	var secret []byte
	if cfg.AuthSecret != "" {
		h := sha256.Sum256([]byte(cfg.AuthSecret))
		secret = h[:]
	} else {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return nil, err
		}
	}

	return &SignalingServer{
		cfg:          cfg,
		logger:       cfg.Logger,
		relay:        NewRelayServer(secret, cfg.Logger),
		peers:        make(map[string]*peerConn),
		owners:       make(map[string]map[string]bool),
		rooms:        make(map[string]*room),
		sessions:     make(map[uint32]*activeSession),
		peerSess:     make(map[string]map[uint32]bool),
		pendingJoins: make(map[string]*pendingJoin),
		rateLimits:   make(map[string]*rateEntry),
	}, nil
}

func (s *SignalingServer) Relay() *RelayServer {
	return s.relay
}

func (s *SignalingServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/relay/ws", s.relay.HandleWSSRelay)
	if s.cfg.FriendPingHandler != nil {
		mux.HandleFunc("/api/friend/ping", s.cfg.FriendPingHandler)
	}
	if s.cfg.FriendInviteHandler != nil {
		mux.HandleFunc("/api/friend/invite", s.cfg.FriendInviteHandler)
	}
	if s.cfg.FriendKnockHandler != nil {
		mux.HandleFunc("/api/friend/knock", s.cfg.FriendKnockHandler)
	}
	if s.cfg.FriendPreviewHandler != nil {
		mux.HandleFunc("/api/friend/preview", s.cfg.FriendPreviewHandler)
	}
	return mux
}

func (s *SignalingServer) StartUDP(addr string) (*net.UDPAddr, error) {
	ua, err := s.relay.StartUDP(addr)
	if err != nil {
		return nil, err
	}
	if s.cfg.PublicUDPPort == 0 || addr == ":0" || strings.HasSuffix(addr, ":0") {
		s.cfg.PublicUDPPort = ua.Port
	}
	return ua, nil
}

func (s *SignalingServer) Close() error {
	return s.relay.Close()
}

func (s *SignalingServer) SetPublicHost(host string) {
	s.mu.Lock()
	s.cfg.PublicHost = strings.TrimSpace(host)
	s.mu.Unlock()
}

func (s *SignalingServer) publicUDPAddr() string {
	s.mu.RLock()
	host := s.cfg.PublicHost
	port := s.cfg.PublicUDPPort
	s.mu.RUnlock()
	if host == "" {
		if ua := s.relay.UDPAddr(); ua != nil {
			return ua.String()
		}
		host = "127.0.0.1"
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func (s *SignalingServer) publicWSSRelayURL(sessionID uint32, role, tokenHex string) string {
	s.mu.RLock()
	host := s.cfg.PublicHost
	scheme := s.cfg.PublicScheme
	s.mu.RUnlock()
	if host == "" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("%s://%s/relay/ws?session=%d&role=%s&token=%s",
		scheme, host, sessionID, role, tokenHex)
}

func (s *SignalingServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	udpFwd, wssFwd, bytesFwd, relaySess := s.relay.Stats()
	s.mu.RLock()
	peers := len(s.peers)
	rooms := len(s.rooms)
	sessions := len(s.sessions)
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"peers":          peers,
		"rooms":          rooms,
		"sessions":       sessions,
		"relay_sessions": relaySess,
		"udp_fwd":        udpFwd,
		"wss_fwd":        wssFwd,
		"bytes_fwd":      bytesFwd,
		"udp_addr":       s.publicUDPAddr(),
	})
}

func (s *SignalingServer) handleWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	ws.SetReadLimit(64 * 1024)
	defer ws.Close(websocket.StatusNormalClosure, "bye")

	ctx := r.Context()
	peer, err := s.authenticate(ctx, ws, clientIP(r))
	if err != nil {
		s.sendErrorWS(ctx, ws, "auth_failed", err.Error())
		return
	}

	s.registerPeer(peer)
	defer s.unregisterPeer(peer)

	if err := peer.send(ctx, protocol.TypeAuthOK, protocol.AuthOK{
		DeviceID:   peer.id,
		UDPAddr:    s.publicUDPAddr(),
		ServerTime: time.Now().Unix(),
	}); err != nil {
		return
	}
	s.broadcastHostList(peer.ownerHash)

	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			_ = peer.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "bad_json", Message: err.Error()})
			continue
		}
		s.dispatch(ctx, peer, env)
	}
}

func (s *SignalingServer) authenticate(ctx context.Context, ws *websocket.Conn, remoteIP string) (*peerConn, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	challengeBytes, err := protocol.Encode(protocol.TypeAuthChallenge, protocol.AuthChallenge{
		Nonce: hex.EncodeToString(nonce[:]),
	})
	if err != nil {
		return nil, err
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = ws.Write(wctx, websocket.MessageText, challengeBytes)
	cancel()
	if err != nil {
		return nil, err
	}

	rctx, rcancel := context.WithTimeout(ctx, 10*time.Second)
	_, data, err := ws.Read(rctx)
	rcancel()
	if err != nil {
		return nil, err
	}

	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("invalid auth envelope: %w", err)
	}
	if env.Type != protocol.TypeAuthResponse {
		return nil, fmt.Errorf("expected %s, got %s", protocol.TypeAuthResponse, env.Type)
	}

	resp, err := protocol.DecodePayload[protocol.AuthResponse](env)
	if err != nil {
		return nil, err
	}
	pubBytes, err := base64.StdEncoding.DecodeString(resp.PublicKey)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid ed25519 public key")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(resp.Signature)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return nil, fmt.Errorf("invalid ed25519 signature")
	}
	pub := ed25519.PublicKey(pubBytes)
	if !ed25519.Verify(pub, nonce[:], sigBytes) {
		return nil, fmt.Errorf("signature verification failed")
	}

	// Derive canonical deviceID from public key hash so clients cannot spoof IDs.
	h := sha256.Sum256(pubBytes)
	deviceID := hex.EncodeToString(h[:12])
	name := strings.TrimSpace(resp.DeviceName)
	if name == "" {
		name = "PC-" + deviceID[:6]
	}
	basePort := resp.HostBasePort
	if basePort < 1029 || basePort > 65500 {
		basePort = 47989
	}

	return &peerConn{
		id:           deviceID,
		deviceName:   name,
		ownerHash:    strings.TrimSpace(resp.OwnerHash),
		pubKey:       pub,
		gpu:          resp.GPU,
		engineName:   resp.EngineName,
		hostReady:    resp.HostReady,
		hostBasePort: basePort,
		remoteIP:     remoteIP,
		ws:           ws,
	}, nil
}

func (s *SignalingServer) registerPeer(p *peerConn) {
	s.mu.Lock()
	if old, ok := s.peers[p.id]; ok {
		old.writeMu.Lock()
		old.closed = true
		old.writeMu.Unlock()
		_ = old.ws.Close(websocket.StatusPolicyViolation, "replaced by new connection")
	}
	s.peers[p.id] = p
	if p.ownerHash != "" {
		if s.owners[p.ownerHash] == nil {
			s.owners[p.ownerHash] = make(map[string]bool)
		}
		s.owners[p.ownerHash][p.id] = true
	}
	s.mu.Unlock()
	s.logger.Info("peer connected", "id", p.id, "name", p.deviceName, "host_ready", p.hostReady)
}

func (s *SignalingServer) unregisterPeer(p *peerConn) {
	p.writeMu.Lock()
	p.closed = true
	p.writeMu.Unlock()

	var notifyPeers []struct {
		peer    *peerConn
		sessID  uint32
		reason  string
	}
	var closedRooms []string

	s.mu.Lock()
	if cur, ok := s.peers[p.id]; ok && cur == p {
		delete(s.peers, p.id)
		if p.ownerHash != "" {
			if set := s.owners[p.ownerHash]; set != nil {
				delete(set, p.id)
				if len(set) == 0 {
					delete(s.owners, p.ownerHash)
				}
			}
		}
	}

	// Close rooms hosted by this peer.
	for code, rm := range s.rooms {
		if rm.hostID == p.id {
			delete(s.rooms, code)
			closedRooms = append(closedRooms, code)
		}
	}

	// Cancel pending approval requests involving this peer.
	for pid, pj := range s.pendingJoins {
		if pj.hostID == p.id || pj.clientID == p.id {
			if pj.timer != nil {
				pj.timer.Stop()
			}
			delete(s.pendingJoins, pid)
			if pj.hostID == p.id {
				if cli := s.peers[pj.clientID]; cli != nil {
					go func(c *peerConn) {
						_ = c.send(context.Background(), protocol.TypeError, protocol.ErrorMsg{
							Code:    "host_offline",
							Message: "host went offline while waiting for approval",
						})
					}(cli)
				}
			}
		}
	}

	// Tear down active sessions involving this peer.
	if sids := s.peerSess[p.id]; sids != nil {
		for sid := range sids {
			if sess, ok := s.sessions[sid]; ok {
				otherID := sess.clientID
				if otherID == p.id {
					otherID = sess.hostID
				}
				if other, ok := s.peers[otherID]; ok {
					notifyPeers = append(notifyPeers, struct {
						peer   *peerConn
						sessID uint32
						reason string
					}{other, sid, "peer disconnected"})
				}
				if otherSet := s.peerSess[otherID]; otherSet != nil {
					delete(otherSet, sid)
				}
				delete(s.sessions, sid)
				s.relay.DeleteSession(sid)
			}
		}
		delete(s.peerSess, p.id)
	}
	s.mu.Unlock()

	for _, n := range notifyPeers {
		_ = n.peer.send(context.Background(), protocol.TypePeerLeft, protocol.PeerLeft{
			SessionID: n.sessID,
			PeerID:    p.id,
			Reason:    n.reason,
		})
	}
	if len(closedRooms) > 0 {
		s.logger.Debug("closed host rooms on disconnect", "peer", p.id, "rooms", len(closedRooms))
	}
	if p.ownerHash != "" {
		s.broadcastHostList(p.ownerHash)
	}
	s.logger.Info("peer disconnected", "id", p.id)
}

func (s *SignalingServer) broadcastHostList(ownerHash string) {
	if ownerHash == "" {
		return
	}
	s.mu.RLock()
	idSet := s.owners[ownerHash]
	var targets []*peerConn
	hosts := make([]protocol.HostInfo, 0, len(idSet))
	for id := range idSet {
		if p, ok := s.peers[id]; ok {
			targets = append(targets, p)
			hosts = append(hosts, protocol.HostInfo{
				DeviceID:     p.id,
				DeviceName:   p.deviceName,
				GPU:          p.gpu,
				Online:       true,
				HostReady:    p.hostReady,
				HostBasePort: p.hostBasePort,
				EngineName:   p.engineName,
			})
		}
	}
	s.mu.RUnlock()

	sort.Slice(hosts, func(i, j int) bool {
		return hosts[i].DeviceName < hosts[j].DeviceName
	})

	msg := protocol.HostListUpdate{Hosts: hosts}
	for _, t := range targets {
		_ = t.send(context.Background(), protocol.TypeHostListUpdate, msg)
	}
}

func (s *SignalingServer) dispatch(ctx context.Context, p *peerConn, env protocol.Envelope) {
	switch env.Type {
	case protocol.TypePing:
		_ = p.send(ctx, protocol.TypePong, map[string]int64{"t": time.Now().UnixMilli()})
	case protocol.TypeHostStatusUpdate:
		s.handleHostStatusUpdate(p, env)
	case protocol.TypeCreateRoom:
		s.handleCreateRoom(ctx, p, env)
	case protocol.TypeCloseRoom:
		s.handleCloseRoom(ctx, p, env)
	case protocol.TypeJoinRoom:
		s.handleJoinRoom(ctx, p, env)
	case protocol.TypeJoinDecision:
		s.handleJoinDecision(ctx, p, env)
	case protocol.TypeConnectPersonalHost:
		s.handleConnectPersonal(ctx, p, env)
	case protocol.TypeUpdateCandidates:
		s.handleUpdateCandidates(ctx, p, env)
	case protocol.TypePairRequest:
		s.handlePairRequest(ctx, p, env)
	case protocol.TypePairReady:
		s.handlePairReady(ctx, p, env)
	case protocol.TypeKickGuest:
		s.handleKickGuest(ctx, p, env)
	case protocol.TypeChatMessage:
		s.handleChatMessage(ctx, p, env)
	case protocol.TypeDisplaysSync:
		s.handleSessionRelay(ctx, p, env, protocol.TypeDisplaysSync, true)
	case protocol.TypeSwitchDisplay:
		s.handleSessionRelay(ctx, p, env, protocol.TypeSwitchDisplay, false)
	case protocol.TypeCursorState:
		s.handleSessionRelay(ctx, p, env, protocol.TypeCursorState, true)
	default:
		_ = p.send(ctx, protocol.TypeError, protocol.ErrorMsg{
			Code:    "unknown_type",
			Message: "unknown message type: " + env.Type,
		})
	}
}

func (s *SignalingServer) handleHostStatusUpdate(p *peerConn, env protocol.Envelope) {
	upd, err := protocol.DecodePayload[protocol.HostStatusUpdate](env)
	if err != nil {
		return
	}
	s.mu.Lock()
	p.hostReady = upd.HostReady
	if upd.HostBasePort >= 1029 && upd.HostBasePort <= 65500 {
		p.hostBasePort = upd.HostBasePort
	}
	if upd.GPU != "" {
		p.gpu = upd.GPU
	}
	if upd.EngineName != "" {
		p.engineName = upd.EngineName
	}
	if upd.DeviceName != "" {
		p.deviceName = upd.DeviceName
	}
	owner := p.ownerHash
	s.mu.Unlock()
	s.broadcastHostList(owner)
}

func (s *SignalingServer) handleCreateRoom(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.CreateRoom](env)
	if err != nil {
		_ = p.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "bad_payload", Message: err.Error()})
		return
	}
	if !req.Preset.Valid() {
		req.Preset = protocol.PermCoopGamepad
	}
	if req.MaxGuests <= 0 {
		req.MaxGuests = 4
	}
	if req.AppName == "" {
		req.AppName = "Desktop"
	}
	basePort := req.HostBasePort
	if basePort < 1029 || basePort > 65500 {
		basePort = p.hostBasePort
	}

	s.mu.Lock()
	var code string
	for i := 0; i < 16; i++ {
		c, err := protocol.GenerateRoomCode()
		if err != nil {
			s.mu.Unlock()
			return
		}
		norm := protocol.NormalizeRoomCode(c)
		if _, exists := s.rooms[norm]; !exists {
			code = norm
			break
		}
	}
	if code == "" {
		s.mu.Unlock()
		_ = p.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "room_limit", Message: "failed to allocate room code"})
		return
	}
	exp := time.Now().Add(s.cfg.RoomTTL)
	reqApproval := false
	if req.RequireApproval != nil {
		reqApproval = *req.RequireApproval
	}
	s.rooms[code] = &room{
		code:            code,
		hostID:          p.id,
		preset:          req.Preset,
		hostBasePort:    basePort,
		appName:         req.AppName,
		maxGuests:       req.MaxGuests,
		requireApproval: reqApproval,
		expiresAt:       exp,
	}
	s.mu.Unlock()

	_ = p.send(ctx, protocol.TypeRoomCreated, protocol.RoomCreated{
		RoomCode:  protocol.FormatRoomCode(code),
		Preset:    req.Preset,
		ExpiresAt: exp.Unix(),
	})
}

func (s *SignalingServer) handleCloseRoom(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.CloseRoom](env)
	if err != nil {
		return
	}
	norm := protocol.NormalizeRoomCode(req.RoomCode)
	s.mu.Lock()
	rm, ok := s.rooms[norm]
	if ok && rm.hostID == p.id {
		delete(s.rooms, norm)
	}
	s.mu.Unlock()
	if ok && rm.hostID == p.id {
		_ = p.send(ctx, protocol.TypeRoomClosed, protocol.RoomClosed{
			RoomCode: protocol.FormatRoomCode(norm),
			Reason:   "closed by host",
		})
	}
}

func (s *SignalingServer) checkRateLimit(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ent := s.rateLimits[ip]
	if ent == nil || now.After(ent.resetAt) {
		return true
	}
	return ent.badCount < s.cfg.MaxBadJoins
}

func (s *SignalingServer) recordBadJoin(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ent := s.rateLimits[ip]
	if ent == nil || now.After(ent.resetAt) {
		ent = &rateEntry{resetAt: now.Add(1 * time.Minute)}
		s.rateLimits[ip] = ent
	}
	ent.badCount++
}

func (s *SignalingServer) handleJoinRoom(ctx context.Context, client *peerConn, env protocol.Envelope) {
	if !s.checkRateLimit(client.remoteIP) {
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{
			Code:    "rate_limited",
			Message: "too many invalid room codes, try again in a minute",
		})
		return
	}

	req, err := protocol.DecodePayload[protocol.JoinRoom](env)
	if err != nil {
		return
	}
	norm := protocol.NormalizeRoomCode(req.RoomCode)
	if len(norm) != 6 {
		s.recordBadJoin(client.remoteIP)
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "invalid_code", Message: "room code must be 6 digits"})
		return
	}

	s.mu.Lock()
	rm, ok := s.rooms[norm]
	if !ok || time.Now().After(rm.expiresAt) {
		if ok {
			delete(s.rooms, norm)
		}
		s.mu.Unlock()
		s.recordBadJoin(client.remoteIP)
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "room_not_found", Message: "room not found or expired"})
		return
	}
	if rm.guestCount >= rm.maxGuests {
		s.mu.Unlock()
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "room_full", Message: "room is full"})
		return
	}
	host := s.peers[rm.hostID]
	if host == nil {
		delete(s.rooms, norm)
		s.mu.Unlock()
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "host_offline", Message: "host went offline"})
		return
	}
	if host.id == client.id {
		s.mu.Unlock()
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "self_join", Message: "cannot join your own room"})
		return
	}
	preset := rm.preset
	basePort := rm.hostBasePort
	appName := rm.appName
	requireApproval := rm.requireApproval
	if !requireApproval {
		rm.guestCount++
	}
	s.mu.Unlock()

	clientName := strings.TrimSpace(req.ClientName)
	if clientName == "" {
		clientName = client.deviceName
	}
	formatted := protocol.FormatRoomCode(norm)

	if requireApproval {
		var idBuf [8]byte
		_, _ = rand.Read(idBuf[:])
		pendingID := hex.EncodeToString(idBuf[:])

		timeout := s.cfg.ApprovalTimeout
		timer := time.AfterFunc(timeout, func() {
			s.expirePendingJoin(pendingID)
		})

		s.mu.Lock()
		s.pendingJoins[pendingID] = &pendingJoin{
			id:          pendingID,
			roomNorm:    norm,
			roomCode:    formatted,
			hostID:      host.id,
			clientID:    client.id,
			clientName:  clientName,
			preset:      preset,
			basePort:    basePort,
			appName:     appName,
			clientWGPub: req.WGPubKey,
			clientCands: req.Candidates,
			timer:       timer,
		}
		s.mu.Unlock()

		_ = client.send(ctx, protocol.TypeWaitingApproval, protocol.WaitingApproval{
			PendingID:  pendingID,
			RoomCode:   formatted,
			HostName:   host.deviceName,
			TimeoutSec: int(timeout.Seconds()),
		})
		remoteIP := client.remoteIP
		if hostOnly, _, err := net.SplitHostPort(remoteIP); err == nil && hostOnly != "" {
			remoteIP = hostOnly
		}
		_ = host.send(ctx, protocol.TypeJoinRequest, protocol.JoinRequest{
			PendingID:  pendingID,
			RoomCode:   formatted,
			ClientID:   client.id,
			ClientName: clientName,
			RemoteIP:   remoteIP,
			Preset:     preset,
		})
		return
	}

	s.establishSession(ctx, host, client, formatted, false, preset, basePort, appName, clientName, req.WGPubKey, req.Candidates)
}

func (s *SignalingServer) expirePendingJoin(pendingID string) {
	s.mu.Lock()
	pj := s.pendingJoins[pendingID]
	if pj == nil {
		s.mu.Unlock()
		return
	}
	delete(s.pendingJoins, pendingID)
	cli := s.peers[pj.clientID]
	s.mu.Unlock()

	if cli != nil {
		_ = cli.send(context.Background(), protocol.TypeError, protocol.ErrorMsg{
			Code:    "join_denied",
			Message: "хост не ответил на запрос вовремя",
		})
	}
}

func (s *SignalingServer) handleJoinDecision(ctx context.Context, host *peerConn, env protocol.Envelope) {
	dec, err := protocol.DecodePayload[protocol.JoinDecision](env)
	if err != nil {
		return
	}
	s.mu.Lock()
	pj := s.pendingJoins[dec.PendingID]
	if pj == nil || pj.hostID != host.id {
		s.mu.Unlock()
		return
	}
	if pj.timer != nil {
		pj.timer.Stop()
	}
	delete(s.pendingJoins, dec.PendingID)
	cli := s.peers[pj.clientID]
	rm := s.rooms[pj.roomNorm]
	if dec.Approved {
		if rm == nil || time.Now().After(rm.expiresAt) || rm.guestCount >= rm.maxGuests {
			s.mu.Unlock()
			if cli != nil {
				_ = cli.send(ctx, protocol.TypeError, protocol.ErrorMsg{
					Code:    "room_full",
					Message: "комната закрыта или заполнена",
				})
			}
			return
		}
		rm.guestCount++
	}
	s.mu.Unlock()

	if cli == nil {
		return
	}
	if !dec.Approved {
		reason := strings.TrimSpace(dec.Reason)
		if reason == "" {
			reason = "хост отклонил запрос на подключение"
		}
		_ = cli.send(ctx, protocol.TypeError, protocol.ErrorMsg{
			Code:    "join_denied",
			Message: reason,
		})
		return
	}

	preset := pj.preset
	if dec.Preset.Valid() {
		preset = dec.Preset
	}
	s.establishSession(ctx, host, cli, pj.roomCode, false, preset, pj.basePort, pj.appName, pj.clientName, pj.clientWGPub, pj.clientCands)
}

func (s *SignalingServer) handleConnectPersonal(ctx context.Context, client *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.ConnectPersonalHost](env)
	if err != nil {
		return
	}
	if client.ownerHash == "" {
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "no_owner", Message: "device has no owner token"})
		return
	}

	s.mu.RLock()
	host := s.peers[req.TargetDeviceID]
	s.mu.RUnlock()
	if host == nil || host.ownerHash != client.ownerHash {
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "host_not_found", Message: "personal host not online"})
		return
	}
	if host.id == client.id {
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "self_connect", Message: "cannot connect to self"})
		return
	}
	clientName := strings.TrimSpace(req.ClientName)
	if clientName == "" {
		clientName = client.deviceName
	}
	s.establishSession(ctx, host, client, "", true, protocol.PermFullControl, host.hostBasePort, "Desktop", clientName, req.WGPubKey, req.Candidates)
}

func (s *SignalingServer) establishSession(
	ctx context.Context,
	host, client *peerConn,
	roomCode string,
	isPersonal bool,
	preset protocol.PermissionPreset,
	basePort int,
	appName, clientName, clientWGPub string,
	clientCands []string,
) {
	obfs, err := protocol.GenerateObfsConfig()
	if err != nil {
		_ = client.send(ctx, protocol.TypeError, protocol.ErrorMsg{Code: "internal", Message: err.Error()})
		return
	}
	sessionID, hostTok, clientTok := s.relay.CreateSession()
	var p2pBuf [32]byte
	_, _ = rand.Read(p2pBuf[:])
	p2pToken := hex.EncodeToString(p2pBuf[:])

	s.mu.Lock()
	s.sessions[sessionID] = &activeSession{
		id:         sessionID,
		roomCode:   roomCode,
		isPersonal: isPersonal,
		hostID:     host.id,
		clientID:   client.id,
		preset:     preset,
		createdAt:  time.Now(),
	}
	if s.peerSess[host.id] == nil {
		s.peerSess[host.id] = make(map[uint32]bool)
	}
	if s.peerSess[client.id] == nil {
		s.peerSess[client.id] = make(map[uint32]bool)
	}
	s.peerSess[host.id][sessionID] = true
	s.peerSess[client.id][sessionID] = true
	s.mu.Unlock()

	udpAddr := s.publicUDPAddr()
	_ = host.send(ctx, protocol.TypePeerJoined, protocol.PeerJoined{
		SessionID:    sessionID,
		RoomCode:     roomCode,
		IsPersonal:   isPersonal,
		ClientID:     client.id,
		ClientName:   clientName,
		Preset:       preset,
		ClientWGPub:  clientWGPub,
		Candidates:   clientCands,
		Obfs:         obfs,
		HostBasePort: basePort,
		P2PToken:     p2pToken,
		Relay: protocol.RelayConfig{
			SessionID:      sessionID,
			RelayToken:     hostTok,
			UDPAddr:        udpAddr,
			WSSFallbackURL: s.publicWSSRelayURL(sessionID, RoleHost, hostTok),
			Role:           RoleHost,
		},
	})

	_ = client.send(ctx, protocol.TypeRoomMatched, protocol.RoomMatched{
		SessionID:    sessionID,
		RoomCode:     roomCode,
		IsPersonal:   isPersonal,
		HostID:       host.id,
		HostName:     host.deviceName,
		HostBasePort: basePort,
		AppName:      appName,
		Preset:       preset,
		Obfs:         obfs,
		P2PToken:     p2pToken,
		Relay: protocol.RelayConfig{
			SessionID:      sessionID,
			RelayToken:     clientTok,
			UDPAddr:        udpAddr,
			WSSFallbackURL: s.publicWSSRelayURL(sessionID, RoleClient, clientTok),
			Role:           RoleClient,
		},
	})
}

func (s *SignalingServer) lookupOtherPeer(senderID string, sessionID uint32) (*peerConn, *activeSession) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.sessions[sessionID]
	if sess == nil {
		return nil, nil
	}
	var otherID string
	switch senderID {
	case sess.hostID:
		otherID = sess.clientID
	case sess.clientID:
		otherID = sess.hostID
	default:
		return nil, nil
	}
	return s.peers[otherID], sess
}

func (s *SignalingServer) handleUpdateCandidates(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.UpdateCandidates](env)
	if err != nil {
		return
	}
	other, _ := s.lookupOtherPeer(p.id, req.SessionID)
	if other != nil {
		_ = other.send(ctx, protocol.TypeUpdateCandidates, req)
	}
}

func (s *SignalingServer) handlePairRequest(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.PairRequest](env)
	if err != nil {
		return
	}
	other, sess := s.lookupOtherPeer(p.id, req.SessionID)
	if other == nil || sess == nil || p.id != sess.clientID {
		return
	}
	_ = other.send(ctx, protocol.TypePairRequest, req)
}

func (s *SignalingServer) handlePairReady(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.PairReady](env)
	if err != nil {
		return
	}
	other, sess := s.lookupOtherPeer(p.id, req.SessionID)
	if other == nil || sess == nil || p.id != sess.hostID {
		return
	}
	_ = other.send(ctx, protocol.TypePairReady, req)
}

func (s *SignalingServer) handleChatMessage(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.ChatMessage](env)
	if err != nil {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		return
	}
	if len(req.Text) > 4000 {
		req.Text = req.Text[:4000]
	}
	req.SenderID = p.id
	if strings.TrimSpace(req.SenderName) == "" {
		req.SenderName = p.deviceName
	}
	if req.TS == 0 {
		req.TS = time.Now().UnixMilli()
	}

	var recipients []*peerConn
	seen := make(map[string]bool)

	s.mu.RLock()
	if req.SessionID != 0 {
		if sess := s.sessions[req.SessionID]; sess != nil {
			var otherID string
			if p.id == sess.hostID {
				otherID = sess.clientID
			} else if p.id == sess.clientID {
				otherID = sess.hostID
			}
			if otherID != "" {
				if other := s.peers[otherID]; other != nil {
					recipients = append(recipients, other)
					seen[otherID] = true
				}
			}
		}
	}
	if len(recipients) == 0 {
		if sids := s.peerSess[p.id]; sids != nil {
			for sid := range sids {
				sess := s.sessions[sid]
				if sess == nil {
					continue
				}
				otherID := sess.clientID
				if otherID == p.id {
					otherID = sess.hostID
				}
				if !seen[otherID] {
					if other := s.peers[otherID]; other != nil {
						recipients = append(recipients, other)
						seen[otherID] = true
					}
				}
			}
		}
	}
	s.mu.RUnlock()

	for _, r := range recipients {
		_ = r.send(ctx, protocol.TypeChatMessage, req)
	}
}

func (s *SignalingServer) handleSessionRelay(ctx context.Context, p *peerConn, env protocol.Envelope, msgType string, hostOnly bool) {
	var meta struct {
		SessionID uint32 `json:"session_id"`
	}
	if len(env.Payload) > 0 {
		_ = json.Unmarshal(env.Payload, &meta)
	}
	var recipients []*peerConn
	seen := make(map[string]bool)

	s.mu.RLock()
	appendTarget := func(sess *activeSession) {
		if sess == nil {
			return
		}
		if hostOnly && sess.hostID != p.id {
			return
		}
		var otherID string
		if p.id == sess.hostID {
			otherID = sess.clientID
		} else if p.id == sess.clientID {
			otherID = sess.hostID
		}
		if otherID != "" && !seen[otherID] {
			if other := s.peers[otherID]; other != nil {
				recipients = append(recipients, other)
				seen[otherID] = true
			}
		}
	}

	if meta.SessionID != 0 {
		appendTarget(s.sessions[meta.SessionID])
	}
	if len(recipients) == 0 {
		if sids := s.peerSess[p.id]; sids != nil {
			for sid := range sids {
				appendTarget(s.sessions[sid])
			}
		}
	}
	s.mu.RUnlock()

	for _, r := range recipients {
		_ = r.send(ctx, msgType, env.Payload)
	}
}

func (s *SignalingServer) handleKickGuest(ctx context.Context, p *peerConn, env protocol.Envelope) {
	req, err := protocol.DecodePayload[protocol.KickGuest](env)
	if err != nil {
		return
	}
	s.mu.Lock()
	sess := s.sessions[req.SessionID]
	if sess == nil || sess.hostID != p.id {
		s.mu.Unlock()
		return
	}
	client := s.peers[sess.clientID]
	delete(s.sessions, req.SessionID)
	if set := s.peerSess[sess.hostID]; set != nil {
		delete(set, req.SessionID)
	}
	if set := s.peerSess[sess.clientID]; set != nil {
		delete(set, req.SessionID)
	}
	if sess.roomCode != "" {
		norm := protocol.NormalizeRoomCode(sess.roomCode)
		if rm := s.rooms[norm]; rm != nil && rm.guestCount > 0 {
			rm.guestCount--
		}
	}
	s.mu.Unlock()

	s.relay.DeleteSession(req.SessionID)

	reason := req.Reason
	if reason == "" {
		reason = "kicked by host"
	}
	if client != nil {
		_ = client.send(ctx, protocol.TypeKicked, protocol.Kicked{
			SessionID: req.SessionID,
			Reason:    reason,
		})
	}
}

func (s *SignalingServer) sendErrorWS(ctx context.Context, ws *websocket.Conn, code, msg string) {
	data, err := protocol.Encode(protocol.TypeError, protocol.ErrorMsg{Code: code, Message: msg})
	if err != nil {
		return
	}
	wctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = ws.Write(wctx, websocket.MessageText, data)
}

func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		parts := strings.Split(xf, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		return xr
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
