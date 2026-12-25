package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// GameStreamPorts returns the TCP and UDP ports derived from Sunshine/Apollo basePort.
// Offsets strictly match Sunshine/Apollo src/network.cpp, nvhttp.cpp, rtsp.h, stream.h:
//   TCP: HTTP (0), HTTPS (-5), RTSP (+21)
//   UDP: Video (+9), Control (+10), Audio (+11)
func GameStreamPorts(basePort int) (tcpPorts []int, udpPorts []int) {
	if basePort < 1029 || basePort > 65500 {
		basePort = 47989
	}
	tcpPorts = []int{basePort, basePort - 5, basePort + 21}
	udpPorts = []int{basePort + 9, basePort + 10, basePort + 11}
	return tcpPorts, udpPorts
}

// NetstackDialer is implemented by *netstack.Net (and mock networks in unit tests).
type NetstackDialer interface {
	DialContextTCPAddrPort(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	ListenTCPAddrPort(addr netip.AddrPort) (net.Listener, error)
	DialUDPAddrPort(laddr, raddr netip.AddrPort) (net.PacketConn, error)
	ListenUDPAddrPort(laddr netip.AddrPort) (net.PacketConn, error)
}

var (
	reLocalIP    = regexp.MustCompile(`(?i)<LocalIP>[^<]*</LocalIP>`)
	reExternalIP = regexp.MustCompile(`(?i)<ExternalIP>[^<]*</ExternalIP>`)
)

// RewriteServerInfoXML replaces <LocalIP> and <ExternalIP> with the client's local
// loopback proxy address while preserving <HttpsPort> and all other XML fields.
func RewriteServerInfoXML(body []byte, targetIP string) []byte {
	out := reLocalIP.ReplaceAll(body, []byte("<LocalIP>"+targetIP+"</LocalIP>"))
	out = reExternalIP.ReplaceAll(out, []byte("<ExternalIP>"+targetIP+"</ExternalIP>"))
	return out
}

// ClientProxy binds a dedicated loopback IP (127.0.0.2..254) on the exact same
// GameStream ports as the remote host and forwards traffic into the AmneziaWG netstack.
type ClientProxy struct {
	localIP  string
	hostTun  netip.Addr
	basePort int
	tnet     NetstackDialer

	tcpListeners []net.Listener
	udpConns     []net.PacketConn
	connMu       sync.Mutex
	activeConns  map[net.Conn]struct{}
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	closed       atomic.Bool
}

// PickFreeLoopback finds an available 127.0.0.2..254 address for the given ports.
func PickFreeLoopback(basePort int) (string, error) {
	tcpPorts, udpPorts := GameStreamPorts(basePort)
	for hostOctet := 2; hostOctet <= 254; hostOctet++ {
		ip := fmt.Sprintf("127.0.0.%d", hostOctet)
		if canBindAll(ip, tcpPorts, udpPorts) {
			return ip, nil
		}
	}
	return "", fmt.Errorf("порт %d занят на этом ПК (обычно фоновой службой ApolloService) — останови ApolloService или попроси друга обновиться до v0.1.1 (порт 48200)", basePort)
}

// PickFreeHostBasePort finds a free basePort (starting from preferred, stepping +50)
// whose TCP (0, -5, +1, +21) and UDP (+9..+11) ports are all available on 0.0.0.0.
func PickFreeHostBasePort(preferred int) int {
	return PickFreeHostBasePortExcluding(preferred, nil)
}

// PickFreeHostBasePortExcluding finds a free basePort whose entire family [port-5..port+21]
// does not overlap with any port in used and can bind cleanly on 0.0.0.0.
func PickFreeHostBasePortExcluding(preferred int, used []int) int {
	if preferred < 1029 || preferred > 65000 {
		preferred = 48200
	}
	overlaps := func(p int) bool {
		for _, u := range used {
			d := p - u
			if d < 0 {
				d = -d
			}
			if d < 40 {
				return true
			}
		}
		return false
	}
	for port := preferred; port <= 65000; port += 50 {
		if overlaps(port) {
			continue
		}
		tcpPorts, udpPorts := GameStreamPorts(port)
		tcpPorts = append(tcpPorts, port+1) // Web UI / REST API port
		if canBindAll("0.0.0.0", tcpPorts, udpPorts) {
			return port
		}
	}
	return preferred
}

func canBindAll(ip string, tcpPorts, udpPorts []int) bool {
	var ls []net.Listener
	var pcs []net.PacketConn
	defer func() {
		for _, l := range ls {
			_ = l.Close()
		}
		for _, pc := range pcs {
			_ = pc.Close()
		}
	}()
	for _, p := range tcpPorts {
		l, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", ip, p))
		if err != nil {
			return false
		}
		ls = append(ls, l)
	}
	for _, p := range udpPorts {
		pc, err := net.ListenPacket("udp4", fmt.Sprintf("%s:%d", ip, p))
		if err != nil {
			return false
		}
		pcs = append(pcs, pc)
	}
	return true
}

func StartClientProxy(parentCtx context.Context, tnet NetstackDialer, hostTunIP netip.Addr, basePort int, preferredLocalIP string) (*ClientProxy, error) {
	localIP := preferredLocalIP
	if localIP == "" {
		var err error
		localIP, err = PickFreeLoopback(basePort)
		if err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithCancel(parentCtx)
	cp := &ClientProxy{
		localIP:     localIP,
		hostTun:     hostTunIP,
		basePort:    basePort,
		tnet:        tnet,
		activeConns: make(map[net.Conn]struct{}),
		ctx:         ctx,
		cancel:      cancel,
	}

	tcpPorts, udpPorts := GameStreamPorts(basePort)
	for _, port := range tcpPorts {
		l, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", localIP, port))
		if err != nil {
			_ = cp.Close()
			return nil, fmt.Errorf("bind client tcp %s:%d: %w", localIP, port, err)
		}
		cp.tcpListeners = append(cp.tcpListeners, l)
		rewriteHTTP := (port == basePort)
		cp.wg.Add(1)
		go cp.acceptTCPLoop(l, port, rewriteHTTP)
	}

	for _, port := range udpPorts {
		pc, err := net.ListenPacket("udp4", fmt.Sprintf("%s:%d", localIP, port))
		if err != nil {
			_ = cp.Close()
			return nil, fmt.Errorf("bind client udp %s:%d: %w", localIP, port, err)
		}
		cp.udpConns = append(cp.udpConns, pc)
		cp.wg.Add(1)
		go cp.forwardUDPLoop(pc, port)
	}
	return cp, nil
}

func (cp *ClientProxy) LocalIP() string { return cp.localIP }
func (cp *ClientProxy) BasePort() int   { return cp.basePort }

func (cp *ClientProxy) Close() error {
	if !cp.closed.CompareAndSwap(false, true) {
		return nil
	}
	cp.cancel()
	for _, l := range cp.tcpListeners {
		_ = l.Close()
	}
	for _, pc := range cp.udpConns {
		_ = pc.Close()
	}
	cp.connMu.Lock()
	for c := range cp.activeConns {
		_ = c.Close()
	}
	cp.connMu.Unlock()
	cp.wg.Wait()
	return nil
}

func (cp *ClientProxy) trackConn(c net.Conn) {
	cp.connMu.Lock()
	cp.activeConns[c] = struct{}{}
	if cp.closed.Load() {
		_ = c.Close()
	}
	cp.connMu.Unlock()
}

func (cp *ClientProxy) untrackConn(c net.Conn) {
	cp.connMu.Lock()
	delete(cp.activeConns, c)
	cp.connMu.Unlock()
}

func (cp *ClientProxy) acceptTCPLoop(l net.Listener, port int, rewriteHTTP bool) {
	defer cp.wg.Done()
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		cp.wg.Add(1)
		go func(c net.Conn) {
			defer cp.wg.Done()
			cp.trackConn(c)
			defer func() {
				cp.untrackConn(c)
				_ = c.Close()
			}()
			dctx, cancel := context.WithTimeout(cp.ctx, 8*time.Second)
			remote, err := cp.tnet.DialContextTCPAddrPort(dctx, netip.AddrPortFrom(cp.hostTun, uint16(port)))
			cancel()
			if err != nil {
				return
			}
			cp.trackConn(remote)
			defer func() {
				cp.untrackConn(remote)
				_ = remote.Close()
			}()
			if rewriteHTTP {
				cp.proxyHTTPWithRewrite(c, remote)
				return
			}
			pipeBidirectional(c, remote)
		}(conn)
	}
}

func (cp *ClientProxy) proxyHTTPWithRewrite(client, upstream net.Conn) {
	cReader := bufio.NewReader(client)
	uReader := bufio.NewReader(upstream)

	for {
		req, err := http.ReadRequest(cReader)
		if err != nil {
			return
		}
		isServerInfo := strings.HasPrefix(strings.ToLower(req.URL.Path), "/serverinfo")
		if err := req.Write(upstream); err != nil {
			_ = req.Body.Close()
			return
		}
		_ = req.Body.Close()

		resp, err := http.ReadResponse(uReader, req)
		if err != nil {
			return
		}
		if isServerInfo && resp.StatusCode == http.StatusOK && resp.Body != nil {
			body, rerr := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			_ = resp.Body.Close()
			if rerr != nil {
				return
			}
			rewritten := RewriteServerInfoXML(body, cp.localIP)
			resp.Body = io.NopCloser(bytes.NewReader(rewritten))
			resp.ContentLength = int64(len(rewritten))
			resp.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
			resp.Header.Del("Transfer-Encoding")
		}
		if err := resp.Write(client); err != nil {
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
			return
		}
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
		if resp.Close || req.Close {
			return
		}
	}
}

func (cp *ClientProxy) forwardUDPLoop(localPC net.PacketConn, port int) {
	defer cp.wg.Done()
	type udpSession struct {
		tunPC   net.PacketConn
		lastUse atomic.Int64
	}
	var (
		mu       sync.Mutex
		sessions = make(map[string]*udpSession)
	)
	defer func() {
		mu.Lock()
		for _, s := range sessions {
			_ = s.tunPC.Close()
		}
		mu.Unlock()
	}()

	buf := make([]byte, 2048)
	raddr := netip.AddrPortFrom(cp.hostTun, uint16(port))
	for {
		n, srcAddr, err := localPC.ReadFrom(buf)
		if err != nil {
			return
		}
		key := srcAddr.String()
		mu.Lock()
		sess := sessions[key]
		if sess == nil {
			tunPC, err := cp.tnet.DialUDPAddrPort(netip.AddrPort{}, raddr)
			if err != nil {
				mu.Unlock()
				continue
			}
			sess = &udpSession{tunPC: tunPC}
			sess.lastUse.Store(time.Now().Unix())
			sessions[key] = sess

			cp.wg.Add(1)
			go func(retAddr net.Addr, s *udpSession) {
				defer cp.wg.Done()
				rbuf := make([]byte, 2048)
				for {
					rn, _, rerr := s.tunPC.ReadFrom(rbuf)
					if rerr != nil {
						return
					}
					s.lastUse.Store(time.Now().Unix())
					_, _ = localPC.WriteTo(rbuf[:rn], retAddr)
				}
			}(srcAddr, sess)
		}
		mu.Unlock()

		sess.lastUse.Store(time.Now().Unix())
		_, _ = sess.tunPC.WriteTo(buf[:n], net.UDPAddrFromAddrPort(raddr))
	}
}

// HostForwarder listens on the AmneziaWG netstack and forwards GameStream traffic
// to local Apollo/Sunshine on 127.0.0.1:<port>.
type HostForwarder struct {
	targetIP string
	tunIP    netip.Addr
	basePort int
	tnet     NetstackDialer

	tcpListeners []net.Listener
	udpConns     []net.PacketConn
	connMu       sync.Mutex
	activeConns  map[net.Conn]struct{}
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	closed       atomic.Bool
}

func StartHostForwarder(parentCtx context.Context, tnet NetstackDialer, tunIP netip.Addr, basePort int, targetIP string) (*HostForwarder, error) {
	if targetIP == "" {
		targetIP = "127.0.0.1"
	}
	ctx, cancel := context.WithCancel(parentCtx)
	hf := &HostForwarder{
		targetIP:    targetIP,
		tunIP:       tunIP,
		basePort:    basePort,
		tnet:        tnet,
		activeConns: make(map[net.Conn]struct{}),
		ctx:         ctx,
		cancel:      cancel,
	}

	tcpPorts, udpPorts := GameStreamPorts(basePort)
	for _, port := range tcpPorts {
		l, err := tnet.ListenTCPAddrPort(netip.AddrPortFrom(tunIP, uint16(port)))
		if err != nil {
			_ = hf.Close()
			return nil, fmt.Errorf("listen netstack tcp %s:%d: %w", tunIP, port, err)
		}
		hf.tcpListeners = append(hf.tcpListeners, l)
		hf.wg.Add(1)
		go hf.acceptTCPLoop(l, port)
	}

	for _, port := range udpPorts {
		pc, err := tnet.ListenUDPAddrPort(netip.AddrPortFrom(tunIP, uint16(port)))
		if err != nil {
			_ = hf.Close()
			return nil, fmt.Errorf("listen netstack udp %s:%d: %w", tunIP, port, err)
		}
		hf.udpConns = append(hf.udpConns, pc)
		hf.wg.Add(1)
		go hf.forwardUDPLoop(pc, port)
	}
	return hf, nil
}

func (hf *HostForwarder) Close() error {
	if !hf.closed.CompareAndSwap(false, true) {
		return nil
	}
	hf.cancel()
	for _, l := range hf.tcpListeners {
		_ = l.Close()
	}
	for _, pc := range hf.udpConns {
		_ = pc.Close()
	}
	hf.connMu.Lock()
	for c := range hf.activeConns {
		_ = c.Close()
	}
	hf.connMu.Unlock()
	hf.wg.Wait()
	return nil
}

func (hf *HostForwarder) trackConn(c net.Conn) {
	hf.connMu.Lock()
	hf.activeConns[c] = struct{}{}
	if hf.closed.Load() {
		_ = c.Close()
	}
	hf.connMu.Unlock()
}

func (hf *HostForwarder) untrackConn(c net.Conn) {
	hf.connMu.Lock()
	delete(hf.activeConns, c)
	hf.connMu.Unlock()
}

func (hf *HostForwarder) acceptTCPLoop(l net.Listener, port int) {
	defer hf.wg.Done()
	dst := fmt.Sprintf("%s:%d", hf.targetIP, port)
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		hf.wg.Add(1)
		go func(c net.Conn) {
			defer hf.wg.Done()
			hf.trackConn(c)
			defer func() {
				hf.untrackConn(c)
				_ = c.Close()
			}()
			d := net.Dialer{Timeout: 5 * time.Second}
			local, err := d.DialContext(hf.ctx, "tcp4", dst)
			if err != nil {
				return
			}
			hf.trackConn(local)
			defer func() {
				hf.untrackConn(local)
				_ = local.Close()
			}()
			pipeBidirectional(c, local)
		}(conn)
	}
}

func (hf *HostForwarder) forwardUDPLoop(tunPC net.PacketConn, port int) {
	defer hf.wg.Done()
	dstAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", hf.targetIP, port))
	if err != nil {
		return
	}

	var (
		mu       sync.Mutex
		sessions = make(map[string]*net.UDPConn)
	)
	defer func() {
		mu.Lock()
		for _, c := range sessions {
			_ = c.Close()
		}
		mu.Unlock()
	}()

	buf := make([]byte, 2048)
	for {
		n, srcAddr, err := tunPC.ReadFrom(buf)
		if err != nil {
			return
		}
		key := srcAddr.String()
		mu.Lock()
		uc := sessions[key]
		if uc == nil {
			var derr error
			uc, derr = net.DialUDP("udp4", nil, dstAddr)
			if derr != nil {
				mu.Unlock()
				continue
			}
			sessions[key] = uc
			hf.wg.Add(1)
			go func(retAddr net.Addr, c *net.UDPConn) {
				defer hf.wg.Done()
				rbuf := make([]byte, 2048)
				for {
					rn, rerr := c.Read(rbuf)
					if rerr != nil {
						return
					}
					_, _ = tunPC.WriteTo(rbuf[:rn], retAddr)
				}
			}(srcAddr, uc)
		}
		mu.Unlock()

		_, _ = uc.Write(buf[:n])
	}
}

func pipeBidirectional(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(b, a)
		if tc, ok := b.(interface{ CloseWrite() error }); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(a, b)
		if tc, ok := a.(interface{ CloseWrite() error }); ok {
			_ = tc.CloseWrite()
		}
	}()
	wg.Wait()
}
