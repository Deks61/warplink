package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/conn"
	"github.com/coder/websocket"
	"github.com/local/warplink/internal/protocol"
)

type RouteMode string

const (
	RouteConnecting RouteMode = "connecting"
	RouteP2PDirect  RouteMode = "p2p_direct"
	RouteUDPRelay   RouteMode = "udp_relay"
	RouteWSSRelay   RouteMode = "wss_relay"
	RouteOffline    RouteMode = "offline"
)

const (
	p2pSilentTimeout = 3500 * time.Millisecond
	punchInterval    = 400 * time.Millisecond
	relayRegInterval = 12 * time.Second
)

type MagicBindConfig struct {
	SessionID      uint32
	RelayTokenHex  string
	RelayUDPAddr   string
	WSSFallbackURL string
	DisableP2P     bool // if true, never punch or promote direct UDP (forces relay fallback)
	DisableUDP     bool // if true, bypass UDP entirely and use WSS fallback relay
	PreferRelay    bool // if true, skip P2P hole-punching and stay on relay
}

type BindStats struct {
	RouteMode RouteMode `json:"route_mode"`
	PeerAddr  string    `json:"peer_addr"`
	RTTMs     float64   `json:"rtt_ms"`
	TxBytes   uint64    `json:"tx_bytes"`
	RxBytes   uint64    `json:"rx_bytes"`
	ViaRadmin bool      `json:"via_radmin"`
}

type BindDebugInfo struct {
	Stats           BindStats `json:"stats"`
	LocalCandidates []string  `json:"local_candidates"`
	PeerCandidates  []string  `json:"peer_candidates"`
}

// magicEndpoint is a stable logical endpoint so WireGuard never drops its session
// when MagicBind seamlessly switches between P2P Direct, UDP Relay, and WSS Relay.
type magicEndpoint struct {
	id   string
	addr netip.Addr
}

func (e *magicEndpoint) ClearSrc()           {}
func (e *magicEndpoint) SrcToString() string { return "" }
func (e *magicEndpoint) DstToString() string { return e.id }
func (e *magicEndpoint) DstToBytes() []byte  { return []byte(e.id) }
func (e *magicEndpoint) DstIP() netip.Addr   { return e.addr }
func (e *magicEndpoint) SrcIP() netip.Addr   { return netip.Addr{} }

// MagicBind implements amneziawg-go's conn.Bind over a single UDP socket plus
// an optional WSS binary relay fallback.
type MagicBind struct {
	cfg      MagicBindConfig
	relayTok []byte

	mu             sync.RWMutex
	udpConn        *net.UDPConn
	relayUDPAddr   *net.UDPAddr
	relayRegAcked  bool
	candidates          []*net.UDPAddr
	lastLocalCandidates []string
	activeP2P           *net.UDPAddr
	activeP2PRTT   time.Duration
	openedAt       time.Time
	lastP2PRecv    time.Time
	lastRelayRecv  time.Time
	lastProbeAllAt time.Time
	wsConn         *websocket.Conn
	wsWriteMu      sync.Mutex
	wsActive       bool
	wsConnecting   bool
	stunRespCh     chan string
	rfcStunRespCh  chan string
	expectedNonce  [4]byte
	rfcStunTxID    [12]byte
	pendingPunches map[string]time.Time // nonce hex -> sent time

	txBytes  atomic.Uint64
	rxBytes  atomic.Uint64
	rttMicro atomic.Int64
	route    atomic.Value // RouteMode
	closed   atomic.Bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewMagicBind(cfg MagicBindConfig) (*MagicBind, error) {
	var tok []byte
	if cfg.RelayTokenHex != "" {
		var err error
		tok, err = hex.DecodeString(cfg.RelayTokenHex)
		if err != nil || len(tok) != 32 {
			return nil, fmt.Errorf("invalid relay token hex (need 32 bytes)")
		}
	}
	var relayUA *net.UDPAddr
	if cfg.RelayUDPAddr != "" {
		var err error
		relayUA, err = net.ResolveUDPAddr("udp4", cfg.RelayUDPAddr)
		if err != nil {
			return nil, fmt.Errorf("resolve relay udp %q: %w", cfg.RelayUDPAddr, err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	mb := &MagicBind{
		cfg:            cfg,
		relayTok:       tok,
		relayUDPAddr:   relayUA,
		stunRespCh:     make(chan string, 4),
		rfcStunRespCh:  make(chan string, 8),
		pendingPunches: make(map[string]time.Time),
		ctx:            ctx,
		cancel:         cancel,
	}
	mb.route.Store(RouteConnecting)
	return mb, nil
}

func (mb *MagicBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	// Per wireguard-go/amneziawg-go conn.Bind contract, Open may be called again
	// after Close (e.g. during IpcSet listen_port updates or device.Up).
	mb.closed.Store(false)
	mb.mu.Lock()
	ctx, cancel := context.WithCancel(context.Background())
	mb.ctx = ctx
	mb.cancel = cancel
	mb.openedAt = time.Now()
	mb.mu.Unlock()

	var actualPort uint16
	if !mb.cfg.DisableUDP {
		pc, err := net.ListenUDP("udp4", &net.UDPAddr{Port: int(port)})
		if err != nil {
			return nil, 0, err
		}
		_ = pc.SetReadBuffer(4 * 1024 * 1024)
		_ = pc.SetWriteBuffer(4 * 1024 * 1024)
		mb.mu.Lock()
		mb.udpConn = pc
		mb.mu.Unlock()
		actualPort = uint16(pc.LocalAddr().(*net.UDPAddr).Port)

		if mb.relayUDPAddr != nil && len(mb.relayTok) == 32 && mb.cfg.SessionID != 0 {
			mb.sendRelayRegister()
			mb.route.Store(RouteUDPRelay)
		}
	} else {
		// Immediately open WSS relay when UDP is disabled.
		if err := mb.ensureWSS(ctx); err != nil {
			return nil, 0, fmt.Errorf("disable-udp wss relay connect failed: %w", err)
		}
		actualPort = 0
	}

	mb.wg.Add(1)
	go mb.maintainLoop(ctx)

	fns := []conn.ReceiveFunc{mb.receiveUDP}
	if mb.cfg.WSSFallbackURL != "" {
		fns = append(fns, mb.receiveWSS)
	}
	return fns, actualPort, nil
}

func (mb *MagicBind) Close() error {
	mb.closed.Store(true)
	mb.route.Store(RouteOffline)

	mb.mu.Lock()
	cancel := mb.cancel
	pc := mb.udpConn
	ws := mb.wsConn
	mb.udpConn = nil
	mb.wsConn = nil
	mb.wsActive = false
	mb.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if pc != nil {
		_ = pc.Close()
	}
	if ws != nil {
		_ = ws.CloseNow()
	}
	mb.wg.Wait()
	return nil
}

func (mb *MagicBind) SetMark(mark uint32) error { return nil }
func (mb *MagicBind) BatchSize() int            { return 1 }

func (mb *MagicBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	return &magicEndpoint{
		id:   s,
		addr: netip.MustParseAddr("127.0.0.1"),
	}, nil
}

// LocalCandidates returns LAN candidates plus reflexive WAN address discovered via server mini-STUN.
func (mb *MagicBind) LocalCandidates(ctx context.Context) []string {
	if mb.cfg.DisableUDP {
		return nil
	}
	mb.mu.RLock()
	pc := mb.udpConn
	relayUA := mb.relayUDPAddr
	mb.mu.RUnlock()
	if pc == nil {
		return nil
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port

	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}

	// Discover direct public WAN endpoint (RFC 5389 STUN) and signaling mini-STUN in parallel,
	// both directly from mb.udpConn so our NAT keeps the exact same port mapping.
	var (
		wanAddr  string
		miniAddr string
		wg       sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		if refl, err := mb.queryPublicSTUN(ctx, DefaultPublicSTUNServers); err == nil {
			wanAddr = refl
		}
	}()
	if relayUA != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if refl, err := mb.queryMiniSTUN(ctx, relayUA); err == nil {
				miniAddr = refl
			}
		}()
	}
	wg.Wait()

	// Priority order: Direct WAN (non-Radmin) -> mini-STUN -> LAN (non-Radmin) -> Radmin 26.x -> loopback.
	if wanAddr != "" {
		add(wanAddr)
	}
	if miniAddr != "" && !strings.HasPrefix(miniAddr, "26.") {
		add(miniAddr)
	}

	var lanAddrs, radminAddrs, loopAddrs []string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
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
			cand := fmt.Sprintf("%s:%d", ip4.String(), port)
			if ip4.IsLoopback() {
				loopAddrs = append(loopAddrs, fmt.Sprintf("127.0.0.1:%d", port))
			} else if ip4[0] == 26 {
				radminAddrs = append(radminAddrs, cand)
			} else {
				lanAddrs = append(lanAddrs, cand)
			}
		}
	}
	for _, c := range lanAddrs {
		add(c)
	}
	if miniAddr != "" && strings.HasPrefix(miniAddr, "26.") {
		add(miniAddr)
	}
	for _, c := range radminAddrs {
		add(c)
	}
	for _, c := range loopAddrs {
		add(c)
	}
	mb.mu.Lock()
	mb.lastLocalCandidates = append([]string(nil), out...)
	mb.mu.Unlock()
	return out
}

func (mb *MagicBind) queryPublicSTUN(ctx context.Context, servers []string) (string, error) {
	if len(servers) == 0 {
		return "", errors.New("no stun servers configured")
	}
	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return "", err
	}
	mb.mu.Lock()
	pc := mb.udpConn
	mb.rfcStunTxID = txID
	mb.mu.Unlock()
	if pc == nil {
		return "", net.ErrClosed
	}

	// Drain stale STUN replies.
	for {
		select {
		case <-mb.rfcStunRespCh:
		default:
			goto sendSTUN
		}
	}
sendSTUN:
	req := BuildSTUNBindingRequest(txID)
	for _, srv := range servers {
		srv := srv
		go func() {
			ua, err := net.ResolveUDPAddr("udp4", srv)
			if err != nil {
				return
			}
			_, _ = pc.WriteToUDP(req[:], ua)
		}()
	}

	waitCtx, cancel := context.WithTimeout(ctx, 1100*time.Millisecond)
	defer cancel()
	select {
	case addr := <-mb.rfcStunRespCh:
		return addr, nil
	case <-waitCtx.Done():
		return "", waitCtx.Err()
	}
}

func (mb *MagicBind) queryMiniSTUN(ctx context.Context, serverAddr *net.UDPAddr) (string, error) {
	var nonce [4]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	mb.mu.Lock()
	pc := mb.udpConn
	mb.expectedNonce = nonce
	mb.mu.Unlock()
	if pc == nil {
		return "", net.ErrClosed
	}

	// Drain stale responses.
	for {
		select {
		case <-mb.stunRespCh:
		default:
			goto send
		}
	}
send:
	var pkt [12]byte
	copy(pkt[:8], protocol.UDPMagicSTUNProbe)
	copy(pkt[8:12], nonce[:])
	if _, err := pc.WriteToUDP(pkt[:], serverAddr); err != nil {
		return "", err
	}

	waitCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	select {
	case addr := <-mb.stunRespCh:
		return addr, nil
	case <-waitCtx.Done():
		return "", waitCtx.Err()
	}
}

func (mb *MagicBind) SetPeerCandidates(cands []string) {
	if mb.cfg.DisableP2P || mb.cfg.PreferRelay || mb.cfg.DisableUDP {
		return
	}
	parsed := make([]*net.UDPAddr, 0, len(cands))
	seen := make(map[string]bool)
	for _, c := range cands {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		ua, err := net.ResolveUDPAddr("udp4", c)
		if err != nil {
			continue
		}
		seen[c] = true
		parsed = append(parsed, ua)
	}
	mb.mu.Lock()
	mb.candidates = parsed
	mb.mu.Unlock()

	// Kick off an immediate punch burst.
	mb.sendPunches()
}

func (mb *MagicBind) Stats() BindStats {
	mode, _ := mb.route.Load().(RouteMode)
	if mode == "" {
		mode = RouteConnecting
	}
	mb.mu.RLock()
	peer := ""
	viaRadmin := false
	if mode == RouteP2PDirect && mb.activeP2P != nil {
		peer = mb.activeP2P.String()
		viaRadmin = IsRadminAddr(mb.activeP2P)
	} else if mode == RouteUDPRelay && mb.relayUDPAddr != nil {
		peer = mb.relayUDPAddr.String() + " (relay)"
	} else if mode == RouteWSSRelay {
		peer = "wss-relay"
	}
	mb.mu.RUnlock()

	return BindStats{
		RouteMode: mode,
		PeerAddr:  peer,
		RTTMs:     float64(mb.rttMicro.Load()) / 1000.0,
		TxBytes:   mb.txBytes.Load(),
		RxBytes:   mb.rxBytes.Load(),
		ViaRadmin: viaRadmin,
	}
}

func (mb *MagicBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	if mb.closed.Load() {
		return net.ErrClosed
	}

	mb.mu.RLock()
	pc := mb.udpConn
	p2p := mb.activeP2P
	lastP2P := mb.lastP2PRecv
	relayUA := mb.relayUDPAddr
	wsActive := mb.wsActive
	ws := mb.wsConn
	mb.mu.RUnlock()

	useP2P := !mb.cfg.DisableUDP && !mb.cfg.DisableP2P && !mb.cfg.PreferRelay && p2p != nil && time.Since(lastP2P) < p2pSilentTimeout
	useUDPRelay := !mb.cfg.DisableUDP && relayUA != nil && mb.cfg.SessionID != 0
	useWSS := wsActive && ws != nil

	for _, b := range bufs {
		if len(b) == 0 {
			continue
		}
		if useP2P && pc != nil {
			n, err := pc.WriteToUDP(b, p2p)
			if err == nil {
				mb.txBytes.Add(uint64(n))
				mb.route.Store(RouteP2PDirect)
				continue
			}
		}
		if useUDPRelay && pc != nil {
			frame := make([]byte, 4+len(b))
			binary.BigEndian.PutUint32(frame[:4], mb.cfg.SessionID)
			copy(frame[4:], b)
			n, err := pc.WriteToUDP(frame, relayUA)
			if err == nil {
				mb.txBytes.Add(uint64(n))
				if mb.route.Load() != RouteP2PDirect {
					mb.route.Store(RouteUDPRelay)
				}
				continue
			}
		}
		if useWSS {
			if err := mb.writeWSS(b); err == nil {
				mb.txBytes.Add(uint64(len(b)))
				mb.route.Store(RouteWSSRelay)
				continue
			}
		}
	}
	return nil
}

func (mb *MagicBind) receiveUDP(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
	mb.mu.RLock()
	ctx := mb.ctx
	pc := mb.udpConn
	relayUA := mb.relayUDPAddr
	mb.mu.RUnlock()

	if mb.cfg.DisableUDP {
		<-ctx.Done()
		return 0, net.ErrClosed
	}
	if pc == nil {
		return 0, net.ErrClosed
	}

	var raw [2048]byte
	for {
		n, remote, err := pc.ReadFromUDP(raw[:])
		if err != nil {
			if mb.closed.Load() || errors.Is(err, net.ErrClosed) {
				return 0, net.ErrClosed
			}
			continue
		}
		if n == 0 {
			continue
		}
		pkt := raw[:n]

		// 0. Public RFC 5389 STUN Binding Response
		if IsSTUNBindingResponse(pkt) {
			if txID, addr, ok := ParseSTUNBindingResponse(pkt); ok {
				mb.mu.RLock()
				exp := mb.rfcStunTxID
				mb.mu.RUnlock()
				if txID == exp {
					select {
					case mb.rfcStunRespCh <- addr:
					default:
					}
				}
			}
			continue
		}

		// 1. Mini-STUN response
		if n >= 12 && string(pkt[:8]) == protocol.UDPMagicSTUNResp {
			mb.mu.RLock()
			exp := mb.expectedNonce
			mb.mu.RUnlock()
			if bytes.Equal(pkt[8:12], exp[:]) {
				select {
				case mb.stunRespCh <- string(pkt[12:n]):
				default:
				}
			}
			continue
		}

		// 2. Relay registration ACK
		if n == 12 && string(pkt[:8]) == protocol.UDPMagicRelayOK {
			mb.mu.Lock()
			mb.relayRegAcked = true
			mb.mu.Unlock()
			continue
		}

		// 3. Direct P2P punch packet -> reply pong, learn symmetric NAT port, & upgrade route
		if n == 16 && string(pkt[:8]) == protocol.UDPMagicPunch {
			sid := binary.BigEndian.Uint32(pkt[8:12])
			if sid == mb.cfg.SessionID && !mb.cfg.DisableP2P && !mb.cfg.PreferRelay {
				var pong [16]byte
				copy(pong[:8], protocol.UDPMagicPong)
				copy(pong[8:16], pkt[8:16])
				_, _ = pc.WriteToUDP(pong[:], remote)
				mb.learnCandidate(remote)
				mb.mu.RLock()
				cur := mb.activeP2P
				mb.mu.RUnlock()
				mb.promoteP2P(remote)
				// If a non-Radmin packet arrives while we were on Radmin, immediately
				// probe back to measure RTT on the real punched NAT port.
				if !IsRadminAddr(remote) && (cur == nil || IsRadminAddr(cur)) {
					mb.sendSinglePunch(remote)
				}
			}
			continue
		}

		// 4. Direct P2P pong packet -> measure RTT & smartly promote faster/non-Radmin candidate
		if n == 16 && string(pkt[:8]) == protocol.UDPMagicPong {
			sid := binary.BigEndian.Uint32(pkt[8:12])
			if sid == mb.cfg.SessionID && !mb.cfg.DisableP2P && !mb.cfg.PreferRelay {
				nonceHex := hex.EncodeToString(pkt[12:16])
				var measuredRTT time.Duration
				var hasRTT bool
				mb.mu.Lock()
				if sentAt, ok := mb.pendingPunches[nonceHex]; ok {
					measuredRTT = time.Since(sentAt)
					hasRTT = true
					delete(mb.pendingPunches, nonceHex)
				}
				mb.mu.Unlock()
				mb.promoteP2PWithRTT(remote, measuredRTT, hasRTT)
			}
			continue
		}

		// 5. Traffic arriving from VPS UDP Relay: strip 4-byte SessionID header.
		if relayUA != nil && udpAddrEqual(remote, relayUA) {
			if n <= 4 {
				continue
			}
			sid := binary.BigEndian.Uint32(pkt[:4])
			if sid != mb.cfg.SessionID {
				continue
			}
			payload := pkt[4:n]
			if len(payload) > len(packets[0]) {
				continue
			}
			copy(packets[0], payload)
			sizes[0] = len(payload)
			eps[0] = &magicEndpoint{id: "warplink-peer", addr: netip.MustParseAddr("127.0.0.1")}
			mb.rxBytes.Add(uint64(len(payload)))
			mb.mu.Lock()
			mb.lastRelayRecv = time.Now()
			mb.mu.Unlock()
			if mb.route.Load() != RouteP2PDirect {
				mb.route.Store(RouteUDPRelay)
			}
			return 1, nil
		}

		// 6. Direct P2P AmneziaWG packet.
		if mb.cfg.DisableP2P || mb.cfg.PreferRelay {
			continue
		}
		if len(pkt) > len(packets[0]) {
			continue
		}
		mb.promoteP2P(remote)
		copy(packets[0], pkt)
		sizes[0] = len(pkt)
		eps[0] = &magicEndpoint{id: "warplink-peer", addr: netip.MustParseAddr("127.0.0.1")}
		mb.rxBytes.Add(uint64(len(pkt)))
		return 1, nil
	}
}

func (mb *MagicBind) receiveWSS(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
	for {
		mb.mu.RLock()
		ctx := mb.ctx
		ws := mb.wsConn
		active := mb.wsActive
		mb.mu.RUnlock()
		if mb.closed.Load() || ctx.Err() != nil {
			return 0, net.ErrClosed
		}

		if !active || ws == nil {
			select {
			case <-ctx.Done():
				return 0, net.ErrClosed
			case <-time.After(150 * time.Millisecond):
			}
			continue
		}

		typ, data, err := ws.Read(ctx)
		if err != nil {
			if mb.closed.Load() || ctx.Err() != nil {
				return 0, net.ErrClosed
			}
			mb.mu.Lock()
			if mb.wsConn == ws {
				mb.wsActive = false
				mb.wsConn = nil
			}
			mb.mu.Unlock()
			_ = ws.CloseNow()
			continue
		}
		if typ != websocket.MessageBinary || len(data) == 0 || len(data) > len(packets[0]) {
			continue
		}
		copy(packets[0], data)
		sizes[0] = len(data)
		eps[0] = &magicEndpoint{id: "warplink-peer", addr: netip.MustParseAddr("127.0.0.1")}
		mb.rxBytes.Add(uint64(len(data)))
		if mb.cfg.DisableUDP || mb.route.Load() != RouteP2PDirect {
			mb.route.Store(RouteWSSRelay)
		}
		return 1, nil
	}
}

func (mb *MagicBind) ensureWSS(ctx context.Context) error {
	if mb.cfg.WSSFallbackURL == "" {
		return fmt.Errorf("no wss fallback url configured")
	}
	mb.mu.Lock()
	if mb.wsActive && mb.wsConn != nil {
		mb.mu.Unlock()
		return nil
	}
	if mb.wsConnecting {
		mb.mu.Unlock()
		return nil
	}
	mb.wsConnecting = true
	mb.mu.Unlock()

	defer func() {
		mb.mu.Lock()
		mb.wsConnecting = false
		mb.mu.Unlock()
	}()

	dctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(dctx, mb.cfg.WSSFallbackURL, nil)
	if err != nil {
		return err
	}
	ws.SetReadLimit(2048 + 64)

	mb.mu.Lock()
	if mb.closed.Load() {
		mb.mu.Unlock()
		_ = ws.CloseNow()
		return net.ErrClosed
	}
	mb.wsConn = ws
	mb.wsActive = true
	mb.mu.Unlock()

	if mb.cfg.DisableUDP {
		mb.route.Store(RouteWSSRelay)
	}
	return nil
}

func (mb *MagicBind) writeWSS(data []byte) error {
	mb.mu.RLock()
	ctx := mb.ctx
	ws := mb.wsConn
	active := mb.wsActive
	mb.mu.RUnlock()
	if !active || ws == nil {
		return net.ErrClosed
	}
	mb.wsWriteMu.Lock()
	defer mb.wsWriteMu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return ws.Write(wctx, websocket.MessageBinary, data)
}

func (mb *MagicBind) promoteP2P(addr *net.UDPAddr) {
	mb.promoteP2PWithRTT(addr, 0, false)
}

func (mb *MagicBind) promoteP2PWithRTT(addr *net.UDPAddr, rtt time.Duration, hasRTT bool) {
	addrCopy := &net.UDPAddr{
		IP:   append(net.IP(nil), addr.IP...),
		Port: addr.Port,
		Zone: addr.Zone,
	}
	now := time.Now()
	mb.mu.Lock()
	cur := mb.activeP2P
	silent := now.Sub(mb.lastP2PRecv) >= p2pSilentTimeout
	switch {
	case cur == nil || silent:
		mb.activeP2P = addrCopy
		mb.lastP2PRecv = now
		if hasRTT {
			mb.activeP2PRTT = rtt
			mb.rttMicro.Store(rtt.Microseconds())
		}
	case udpAddrEqual(cur, addrCopy):
		mb.lastP2PRecv = now
		if hasRTT {
			mb.activeP2PRTT = rtt
			mb.rttMicro.Store(rtt.Microseconds())
		}
	default:
		// A different candidate replied: only switch if it beats the current route.
		curIsRadmin := IsRadminAddr(cur)
		newIsRadmin := IsRadminAddr(addrCopy)
		shouldPromote := false
		if hasRTT {
			if curIsRadmin && !newIsRadmin && (mb.activeP2PRTT == 0 || rtt < mb.activeP2PRTT || mb.activeP2PRTT > 40*time.Millisecond) {
				shouldPromote = true
			} else if curIsRadmin == newIsRadmin && mb.activeP2PRTT > 0 && rtt+15*time.Millisecond < mb.activeP2PRTT && float64(rtt) < float64(mb.activeP2PRTT)*0.75 {
				shouldPromote = true
			}
		} else if curIsRadmin && !newIsRadmin && (mb.activeP2PRTT == 0 || mb.activeP2PRTT > 40*time.Millisecond) {
			// Opportunistically upgrade from slow/unmeasured Radmin when direct non-Radmin packets arrive.
			shouldPromote = true
		}
		if shouldPromote {
			mb.activeP2P = addrCopy
			mb.lastP2PRecv = now
			if hasRTT {
				mb.activeP2PRTT = rtt
				mb.rttMicro.Store(rtt.Microseconds())
			}
		}
	}
	mb.mu.Unlock()
	mb.route.Store(RouteP2PDirect)
}

func (mb *MagicBind) learnCandidate(remote *net.UDPAddr) {
	if remote == nil || mb.cfg.DisableP2P || mb.cfg.PreferRelay {
		return
	}
	mb.mu.Lock()
	defer mb.mu.Unlock()
	for _, c := range mb.candidates {
		if udpAddrEqual(c, remote) {
			return
		}
	}
	if len(mb.candidates) >= 32 {
		return
	}
	cp := &net.UDPAddr{
		IP:   append(net.IP(nil), remote.IP...),
		Port: remote.Port,
		Zone: remote.Zone,
	}
	mb.candidates = append(mb.candidates, cp)
}

func (mb *MagicBind) sendSinglePunch(target *net.UDPAddr) {
	if target == nil || mb.cfg.DisableUDP || mb.cfg.DisableP2P || mb.cfg.PreferRelay {
		return
	}
	mb.mu.RLock()
	pc := mb.udpConn
	mb.mu.RUnlock()
	if pc == nil {
		return
	}
	var nonce [4]byte
	_, _ = rand.Read(nonce[:])
	nonceHex := hex.EncodeToString(nonce[:])

	var pkt [16]byte
	copy(pkt[:8], protocol.UDPMagicPunch)
	binary.BigEndian.PutUint32(pkt[8:12], mb.cfg.SessionID)
	copy(pkt[12:16], nonce[:])

	mb.mu.Lock()
	if len(mb.pendingPunches) > 32 {
		mb.pendingPunches = make(map[string]time.Time)
	}
	mb.pendingPunches[nonceHex] = time.Now()
	mb.mu.Unlock()

	_, _ = pc.WriteToUDP(pkt[:], target)
}

func (mb *MagicBind) DebugInfo() BindDebugInfo {
	st := mb.Stats()
	mb.mu.RLock()
	local := append([]string(nil), mb.lastLocalCandidates...)
	peers := make([]string, 0, len(mb.candidates))
	for _, c := range mb.candidates {
		peers = append(peers, c.String())
	}
	mb.mu.RUnlock()
	return BindDebugInfo{
		Stats:           st,
		LocalCandidates: local,
		PeerCandidates:  peers,
	}
}

func (mb *MagicBind) sendRelayRegister() {
	mb.mu.RLock()
	pc := mb.udpConn
	relayUA := mb.relayUDPAddr
	mb.mu.RUnlock()
	if pc == nil || relayUA == nil || len(mb.relayTok) != 32 || mb.cfg.SessionID == 0 {
		return
	}
	var pkt [44]byte
	copy(pkt[:8], protocol.UDPMagicRelayReg)
	binary.BigEndian.PutUint32(pkt[8:12], mb.cfg.SessionID)
	copy(pkt[12:44], mb.relayTok)
	_, _ = pc.WriteToUDP(pkt[:], relayUA)
}

func (mb *MagicBind) sendPunches() {
	if mb.cfg.DisableUDP || mb.cfg.DisableP2P || mb.cfg.PreferRelay {
		return
	}
	now := time.Now()
	mb.mu.RLock()
	pc := mb.udpConn
	cands := append([]*net.UDPAddr(nil), mb.candidates...)
	active := mb.activeP2P
	openedAt := mb.openedAt
	lastP2P := mb.lastP2PRecv
	lastProbeAll := mb.lastProbeAllAt
	mb.mu.RUnlock()
	if pc == nil || (len(cands) == 0 && active == nil) {
		return
	}

	var nonce [4]byte
	_, _ = rand.Read(nonce[:])
	nonceHex := hex.EncodeToString(nonce[:])

	var pkt [16]byte
	copy(pkt[:8], protocol.UDPMagicPunch)
	binary.BigEndian.PutUint32(pkt[8:12], mb.cfg.SessionID)
	copy(pkt[12:16], nonce[:])

	mb.mu.Lock()
	if len(mb.pendingPunches) > 32 {
		mb.pendingPunches = make(map[string]time.Time)
	}
	mb.pendingPunches[nonceHex] = now
	mb.mu.Unlock()

	if active != nil {
		_, _ = pc.WriteToUDP(pkt[:], active)
	}

	// Probe all candidates when no active P2P route exists, or periodically keep probing
	// non-Radmin WAN/LAN candidates during early startup / whenever stuck on Radmin 26.x.
	needProbeAll := active == nil || now.Sub(lastP2P) >= p2pSilentTimeout
	if !needProbeAll {
		if now.Sub(openedAt) < 20*time.Second && now.Sub(lastProbeAll) >= 1500*time.Millisecond {
			needProbeAll = true
		} else if IsRadminAddr(active) && now.Sub(lastProbeAll) >= 8*time.Second {
			needProbeAll = true
		}
	}
	if needProbeAll {
		mb.mu.Lock()
		mb.lastProbeAllAt = now
		mb.mu.Unlock()
		for _, c := range cands {
			if active != nil && udpAddrEqual(active, c) {
				continue
			}
			// If we already have a working Radmin route, only probe non-Radmin candidates to upgrade.
			if active != nil && IsRadminAddr(active) && IsRadminAddr(c) {
				continue
			}
			_, _ = pc.WriteToUDP(pkt[:], c)
		}
	}
}

func (mb *MagicBind) maintainLoop(ctx context.Context) {
	defer mb.wg.Done()
	punchTicker := time.NewTicker(punchInterval)
	regTicker := time.NewTicker(relayRegInterval)
	defer punchTicker.Stop()
	defer regTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-punchTicker.C:
			if !mb.cfg.DisableUDP && !mb.cfg.DisableP2P && !mb.cfg.PreferRelay {
				mb.sendPunches()
			}
			// Fallback route accounting if P2P went silent.
			mb.mu.RLock()
			lastP2P := mb.lastP2PRecv
			wsAct := mb.wsActive
			mb.mu.RUnlock()
			if mb.route.Load() == RouteP2PDirect && time.Since(lastP2P) >= p2pSilentTimeout {
				if !mb.cfg.DisableUDP && mb.relayUDPAddr != nil {
					mb.route.Store(RouteUDPRelay)
				} else if wsAct {
					mb.route.Store(RouteWSSRelay)
				}
			}
			// If UDP relay never acked after startup, opportunistically bring up WSS fallback.
			if !mb.cfg.DisableUDP && mb.cfg.WSSFallbackURL != "" {
				mb.mu.RLock()
				acked := mb.relayRegAcked
				lastRel := mb.lastRelayRecv
				mb.mu.RUnlock()
				if !acked && time.Since(lastRel) > 4*time.Second && mb.route.Load() != RouteP2PDirect {
					go func() { _ = mb.ensureWSS(ctx) }()
				}
			}
		case <-regTicker.C:
			if !mb.cfg.DisableUDP {
				mb.sendRelayRegister()
			}
			if mb.cfg.DisableUDP && mb.cfg.WSSFallbackURL != "" {
				go func() { _ = mb.ensureWSS(ctx) }()
			}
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
	return bytes.Equal(a.IP.To16(), b.IP.To16()) || a.IP.Equal(b.IP)
}
