package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/local/warplink/internal/protocol"
)

const (
	RoleHost   = "host"
	RoleClient = "client"

	maxUDPPacketSize   = 2048
	wssRelayQueueSize  = 128 // bounded queue: drop oldest video frame on backpressure
	relaySessionMaxAge = 6 * time.Hour
)

type relayPeer struct {
	udpAddr   *net.UDPAddr
	lastUDP   time.Time
	wsCh      chan []byte
	wsActive  bool
}

type relaySession struct {
	id         uint32
	hostToken  []byte
	cliToken   []byte
	createdAt  time.Time
	lastActive time.Time
	mu         sync.RWMutex
	host       relayPeer
	client     relayPeer
}

// RelayServer provides:
//   1. Mini-STUN reflexive UDP endpoint discovery ("WLSTUN01").
//   2. Zero-alloc UDP relay forwarding bound by 4-byte SessionID and HMAC token.
//   3. WSS binary fallback relay for networks that block UDP.
type RelayServer struct {
	secret []byte
	logger *slog.Logger

	udpConn *net.UDPConn
	bufPool sync.Pool

	mu       sync.RWMutex
	sessions map[uint32]*relaySession
	nextID   atomic.Uint32

	udpPacketsFwd atomic.Uint64
	wssPacketsFwd atomic.Uint64
	bytesFwd      atomic.Uint64

	closed atomic.Bool
	wg     sync.WaitGroup
}

func NewRelayServer(secret []byte, logger *slog.Logger) *RelayServer {
	if logger == nil {
		logger = slog.Default()
	}
	rs := &RelayServer{
		secret:   append([]byte(nil), secret...),
		logger:   logger,
		sessions: make(map[uint32]*relaySession),
		bufPool: sync.Pool{
			New: func() any {
				b := make([]byte, maxUDPPacketSize)
				return &b
			},
		},
	}
	rs.nextID.Store(1)
	return rs
}

// ComputeToken returns raw 32-byte HMAC-SHA256 bound to (sessionID, role).
func (r *RelayServer) ComputeToken(sessionID uint32, role string) []byte {
	mac := hmac.New(sha256.New, r.secret)
	var idBuf [4]byte
	binary.BigEndian.PutUint32(idBuf[:], sessionID)
	mac.Write(idBuf[:])
	mac.Write([]byte(":" + role))
	return mac.Sum(nil)
}

func (r *RelayServer) ComputeTokenHex(sessionID uint32, role string) string {
	return hex.EncodeToString(r.ComputeToken(sessionID, role))
}

func (r *RelayServer) CreateSession() (sessionID uint32, hostTokenHex string, clientTokenHex string) {
	id := r.nextID.Add(1)
	if id == 0 {
		id = r.nextID.Add(1)
	}
	now := time.Now()
	hostTok := r.ComputeToken(id, RoleHost)
	cliTok := r.ComputeToken(id, RoleClient)

	s := &relaySession{
		id:         id,
		hostToken:  hostTok,
		cliToken:   cliTok,
		createdAt:  now,
		lastActive: now,
	}

	r.mu.Lock()
	r.sessions[id] = s
	r.mu.Unlock()
	return id, hex.EncodeToString(hostTok), hex.EncodeToString(cliTok)
}

func (r *RelayServer) DeleteSession(sessionID uint32) {
	r.mu.Lock()
	s, ok := r.sessions[sessionID]
	delete(r.sessions, sessionID)
	r.mu.Unlock()
	if !ok {
		return
	}
	s.mu.Lock()
	if s.host.wsCh != nil {
		close(s.host.wsCh)
		s.host.wsCh = nil
		s.host.wsActive = false
	}
	if s.client.wsCh != nil {
		close(s.client.wsCh)
		s.client.wsCh = nil
		s.client.wsActive = false
	}
	s.mu.Unlock()
}

func (r *RelayServer) StartUDP(addr string) (*net.UDPAddr, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(4 * 1024 * 1024)
	_ = conn.SetWriteBuffer(4 * 1024 * 1024)
	r.udpConn = conn

	r.wg.Add(1)
	go r.readUDPLoop()
	return conn.LocalAddr().(*net.UDPAddr), nil
}

func (r *RelayServer) UDPAddr() *net.UDPAddr {
	if r.udpConn == nil {
		return nil
	}
	return r.udpConn.LocalAddr().(*net.UDPAddr)
}

func (r *RelayServer) Close() error {
	if !r.closed.CompareAndSwap(false, true) {
		return nil
	}
	var err error
	if r.udpConn != nil {
		err = r.udpConn.Close()
	}
	r.wg.Wait()

	r.mu.Lock()
	ids := make([]uint32, 0, len(r.sessions))
	for id := range r.sessions {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.DeleteSession(id)
	}
	return err
}

func (r *RelayServer) Stats() (udpFwd, wssFwd, bytesFwd uint64, sessions int) {
	r.mu.RLock()
	sessions = len(r.sessions)
	r.mu.RUnlock()
	return r.udpPacketsFwd.Load(), r.wssPacketsFwd.Load(), r.bytesFwd.Load(), sessions
}

func (r *RelayServer) CleanupExpired(maxIdle time.Duration) int {
	now := time.Now()
	var expired []uint32
	r.mu.RLock()
	for id, s := range r.sessions {
		s.mu.RLock()
		last := s.lastActive
		s.mu.RUnlock()
		if now.Sub(last) > maxIdle || now.Sub(s.createdAt) > relaySessionMaxAge {
			expired = append(expired, id)
		}
	}
	r.mu.RUnlock()
	for _, id := range expired {
		r.DeleteSession(id)
	}
	return len(expired)
}

func (r *RelayServer) readUDPLoop() {
	defer r.wg.Done()
	bufPtr := r.bufPool.Get().(*[]byte)
	defer r.bufPool.Put(bufPtr)
	buf := *bufPtr

	for {
		n, remote, err := r.udpConn.ReadFromUDP(buf)
		if err != nil {
			if r.closed.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			r.logger.Debug("relay udp read error", "err", err)
			continue
		}
		if n < 8 {
			continue
		}
		pkt := buf[:n]

		// 1. Mini-STUN probe: "WLSTUN01" (8B) + nonce (4B)
		if n == 12 && string(pkt[:8]) == protocol.UDPMagicSTUNProbe {
			var resp [64]byte
			copy(resp[:8], protocol.UDPMagicSTUNResp)
			copy(resp[8:12], pkt[8:12])
			addrStr := remote.String()
			total := 12 + copy(resp[12:], addrStr)
			_, _ = r.udpConn.WriteToUDP(resp[:total], remote)
			continue
		}

		// 2. Relay registration: "WLREG001" (8B) + sessionID (4B) + token (32B)
		if n == 44 && string(pkt[:8]) == protocol.UDPMagicRelayReg {
			r.handleUDPRegister(pkt[8:], remote)
			continue
		}

		// 3. Fast-path relay forwarding: sessionID (4B) + payload
		r.handleUDPForward(pkt, remote)
	}
}

func (r *RelayServer) handleUDPRegister(body []byte, remote *net.UDPAddr) {
	sessionID := binary.BigEndian.Uint32(body[:4])
	token := body[4:36]

	r.mu.RLock()
	s := r.sessions[sessionID]
	r.mu.RUnlock()
	if s == nil {
		return
	}

	addrCopy := &net.UDPAddr{
		IP:   append(net.IP(nil), remote.IP...),
		Port: remote.Port,
		Zone: remote.Zone,
	}

	now := time.Now()
	s.mu.Lock()
	matched := false
	if hmac.Equal(token, s.hostToken) {
		s.host.udpAddr = addrCopy
		s.host.lastUDP = now
		s.lastActive = now
		matched = true
	} else if hmac.Equal(token, s.cliToken) {
		s.client.udpAddr = addrCopy
		s.client.lastUDP = now
		s.lastActive = now
		matched = true
	}
	s.mu.Unlock()

	if !matched {
		return
	}

	var ack [12]byte
	copy(ack[:8], protocol.UDPMagicRelayOK)
	binary.BigEndian.PutUint32(ack[8:12], sessionID)
	_, _ = r.udpConn.WriteToUDP(ack[:], remote)
}

func (r *RelayServer) handleUDPForward(pkt []byte, remote *net.UDPAddr) {
	sessionID := binary.BigEndian.Uint32(pkt[:4])
	if sessionID == 0 {
		return
	}

	r.mu.RLock()
	s := r.sessions[sessionID]
	r.mu.RUnlock()
	if s == nil {
		return
	}

	now := time.Now()
	var (
		dstUDP *net.UDPAddr
		dstWS  chan []byte
	)

	s.mu.Lock()
	fromHost := s.host.udpAddr != nil && udpAddrEqual(s.host.udpAddr, remote)
	fromClient := s.client.udpAddr != nil && udpAddrEqual(s.client.udpAddr, remote)
	if fromHost {
		s.host.lastUDP = now
		s.lastActive = now
		dstUDP = s.client.udpAddr
		if s.client.wsActive {
			dstWS = s.client.wsCh
		}
	} else if fromClient {
		s.client.lastUDP = now
		s.lastActive = now
		dstUDP = s.host.udpAddr
		if s.host.wsActive {
			dstWS = s.host.wsCh
		}
	}
	s.mu.Unlock()

	if !fromHost && !fromClient {
		return
	}

	if dstUDP != nil {
		if _, err := r.udpConn.WriteToUDP(pkt, dstUDP); err == nil {
			r.udpPacketsFwd.Add(1)
			r.bytesFwd.Add(uint64(len(pkt)))
		}
		return
	}

	// Cross-bridge UDP -> WSS if the peer fell back to WSS relay.
	if dstWS != nil {
		payload := make([]byte, len(pkt)-4)
		copy(payload, pkt[4:])
		if enqueueDropOldest(dstWS, payload) {
			r.wssPacketsFwd.Add(1)
			r.bytesFwd.Add(uint64(len(payload)))
		}
	}
}

// HandleWSSRelay handles /relay/ws?session=<id>&role=<host|client>&token=<hex>.
func (r *RelayServer) HandleWSSRelay(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	sidStr := q.Get("session")
	role := q.Get("role")
	tokenHex := q.Get("token")

	sid64, err := strconv.ParseUint(sidStr, 10, 32)
	if err != nil || sid64 == 0 {
		http.Error(w, "invalid session", http.StatusBadRequest)
		return
	}
	if role != RoleHost && role != RoleClient {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}
	token, err := hex.DecodeString(tokenHex)
	if err != nil || len(token) != sha256.Size {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	sessionID := uint32(sid64)
	r.mu.RLock()
	s := r.sessions[sessionID]
	r.mu.RUnlock()
	if s == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var expected []byte
	if role == RoleHost {
		expected = s.hostToken
	} else {
		expected = s.cliToken
	}
	if !hmac.Equal(token, expected) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	ws, err := websocket.Accept(w, req, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	defer ws.Close(websocket.StatusNormalClosure, "relay closed")
	ws.SetReadLimit(maxUDPPacketSize + 64)

	outCh := make(chan []byte, wssRelayQueueSize)
	s.mu.Lock()
	if role == RoleHost {
		if s.host.wsCh != nil {
			close(s.host.wsCh)
		}
		s.host.wsCh = outCh
		s.host.wsActive = true
	} else {
		if s.client.wsCh != nil {
			close(s.client.wsCh)
		}
		s.client.wsCh = outCh
		s.client.wsActive = true
	}
	s.lastActive = time.Now()
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		if role == RoleHost && s.host.wsCh == outCh {
			s.host.wsActive = false
			s.host.wsCh = nil
			close(outCh)
		} else if role == RoleClient && s.client.wsCh == outCh {
			s.client.wsActive = false
			s.client.wsCh = nil
			close(outCh)
		}
		s.mu.Unlock()
	}()

	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()

	// Writer goroutine
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case data, ok := <-outCh:
				if !ok {
					return
				}
				wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
				err := ws.Write(wctx, websocket.MessageBinary, data)
				wcancel()
				if err != nil {
					return
				}
			}
		}
	}()

	// Reader loop
	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageBinary || len(data) == 0 || len(data) > maxUDPPacketSize-4 {
			continue
		}
		r.forwardFromWSS(s, role, data)
	}
}

func (r *RelayServer) forwardFromWSS(s *relaySession, role string, payload []byte) {
	now := time.Now()
	var (
		dstWS  chan []byte
		dstUDP *net.UDPAddr
	)
	s.mu.Lock()
	s.lastActive = now
	if role == RoleHost {
		if s.client.wsActive {
			dstWS = s.client.wsCh
		} else {
			dstUDP = s.client.udpAddr
		}
	} else {
		if s.host.wsActive {
			dstWS = s.host.wsCh
		} else {
			dstUDP = s.host.udpAddr
		}
	}
	s.mu.Unlock()

	if dstWS != nil {
		cp := make([]byte, len(payload))
		copy(cp, payload)
		if enqueueDropOldest(dstWS, cp) {
			r.wssPacketsFwd.Add(1)
			r.bytesFwd.Add(uint64(len(payload)))
		}
		return
	}

	if dstUDP != nil && r.udpConn != nil {
		frame := make([]byte, 4+len(payload))
		binary.BigEndian.PutUint32(frame[:4], s.id)
		copy(frame[4:], payload)
		if _, err := r.udpConn.WriteToUDP(frame, dstUDP); err == nil {
			r.udpPacketsFwd.Add(1)
			r.bytesFwd.Add(uint64(len(frame)))
		}
	}
}

func enqueueDropOldest(ch chan []byte, pkt []byte) (sent bool) {
	defer func() {
		if recover() != nil {
			sent = false
		}
	}()
	select {
	case ch <- pkt:
		return true
	default:
		// Drop oldest packet to prevent unbounded latency buildup on video streams.
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- pkt:
			return true
		default:
			return false
		}
	}
}

func udpAddrEqual(a, b *net.UDPAddr) bool {
	if a == nil || b == nil {
		return false
	}
	if a.Port != b.Port {
		return false
	}
	if bytes.Equal(a.IP.To16(), b.IP.To16()) {
		return true
	}
	return a.IP.Equal(b.IP)
}

func BuildUDPProbeResponse(nonce []byte, addr *net.UDPAddr) []byte {
	out := make([]byte, 0, 12+len(addr.String()))
	out = append(out, protocol.UDPMagicSTUNResp...)
	out = append(out, nonce...)
	out = append(out, addr.String()...)
	return out
}

func ParseRelayRegisterErr(err error) string {
	return fmt.Sprintf("relay error: %v", err)
}
