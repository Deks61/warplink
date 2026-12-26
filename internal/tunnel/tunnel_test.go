package tunnel

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/conn"
	"github.com/local/warplink/internal/protocol"
	"github.com/local/warplink/internal/server"
)

func TestRewriteServerInfoXML(t *testing.T) {
	src := `<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>GamingPC</hostname><LocalIP>192.168.1.44</LocalIP><ExternalIP>95.165.10.20</ExternalIP><HttpsPort>48095</HttpsPort><PairStatus>1</PairStatus></root>`
	got := string(RewriteServerInfoXML([]byte(src), "127.0.0.2"))
	if !strings.Contains(got, "<LocalIP>127.0.0.2</LocalIP>") {
		t.Fatalf("LocalIP not rewritten: %s", got)
	}
	if !strings.Contains(got, "<ExternalIP>127.0.0.2</ExternalIP>") {
		t.Fatalf("ExternalIP not rewritten: %s", got)
	}
	if !strings.Contains(got, "<HttpsPort>48095</HttpsPort>") {
		t.Fatalf("HttpsPort should be preserved: %s", got)
	}
}

func runTunnelScenario(t *testing.T, name string, disableP2P, disableUDP bool, wantRoute RouteMode) {
	t.Helper()

	sig, err := server.NewSignalingServer(server.Config{
		PublicHost:   "127.0.0.1",
		PublicScheme: "ws",
		AuthSecret:   "e2e-tunnel-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	ua, err := sig.StartUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sig.Close()

	httpSrv := httptest.NewServer(sig.Handler())
	defer httpSrv.Close()
	wsBase := "ws" + strings.TrimPrefix(httpSrv.URL, "http")

	sid, hostTok, cliTok := sig.Relay().CreateSession()
	obfs, err := protocol.GenerateObfsConfig()
	if err != nil {
		t.Fatal(err)
	}
	hostKP, _ := GenerateWGKeyPair()
	cliKP, _ := GenerateWGKeyPair()

	basePort := 49100
	if disableP2P {
		basePort = 49200
	}
	if disableUDP {
		basePort = 49300
	}

	// Start fake local host HTTP (/serverinfo) and UDP echo (Video port basePort+9) on 127.0.0.1.
	httpLn, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", basePort))
	if err != nil {
		t.Fatalf("listen fake host http: %v", err)
	}
	defer httpLn.Close()
	xmlBody := fmt.Sprintf(`<root status_code="200"><LocalIP>192.168.0.99</LocalIP><ExternalIP>1.2.3.4</ExternalIP><HttpsPort>%d</HttpsPort></root>`, basePort-5)
	fakeHTTP := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(xmlBody))
		}),
	}
	go fakeHTTP.Serve(httpLn)
	defer fakeHTTP.Close()

	udpEchoConn, err := net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", basePort+9))
	if err != nil {
		t.Fatalf("listen fake host udp: %v", err)
	}
	defer udpEchoConn.Close()
	var echoCount atomic.Int64
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, rerr := udpEchoConn.ReadFrom(buf)
			if rerr != nil {
				return
			}
			echoCount.Add(1)
			_, _ = udpEchoConn.WriteTo(buf[:n], addr)
		}
	}()

	hostNode, err := NewWgNode(WgNodeConfig{
		LocalTunIP: TunnelHostIP,
		MTU:        TunnelMTU,
		KeyPair:    hostKP,
		PeerPubHex: cliKP.PublicHex,
		Obfs:       obfs,
		Bind: MagicBindConfig{
			SessionID:      sid,
			RelayTokenHex:  hostTok,
			RelayUDPAddr:   ua.String(),
			WSSFallbackURL: fmt.Sprintf("%s/relay/ws?session=%d&role=host&token=%s", wsBase, sid, hostTok),
			DisableP2P:     disableP2P,
			DisableUDP:     disableUDP,
		},
	})
	if err != nil {
		t.Fatalf("%s host node: %v", name, err)
	}
	defer hostNode.Close()

	cliNode, err := NewWgNode(WgNodeConfig{
		LocalTunIP: TunnelClientIP,
		MTU:        TunnelMTU,
		KeyPair:    cliKP,
		PeerPubHex: hostKP.PublicHex,
		Obfs:       obfs,
		Bind: MagicBindConfig{
			SessionID:      sid,
			RelayTokenHex:  cliTok,
			RelayUDPAddr:   ua.String(),
			WSSFallbackURL: fmt.Sprintf("%s/relay/ws?session=%d&role=client&token=%s", wsBase, sid, cliTok),
			DisableP2P:     disableP2P,
			DisableUDP:     disableUDP,
		},
	})
	if err != nil {
		t.Fatalf("%s client node: %v", name, err)
	}
	defer cliNode.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Exchange candidates for P2P hole-punching.
	if !disableP2P && !disableUDP {
		hCands := hostNode.LocalCandidates(ctx)
		cCands := cliNode.LocalCandidates(ctx)
		if len(hCands) == 0 || len(cCands) == 0 {
			t.Fatalf("%s: expected candidates host=%v client=%v", name, hCands, cCands)
		}
		hostNode.SetPeerCandidates(cCands)
		cliNode.SetPeerCandidates(hCands)
	}

	// Start host forwarder & client proxy.
	hf, err := StartHostForwarder(ctx, hostNode.Net(), netip.MustParseAddr(TunnelHostIP), basePort, "127.0.0.1")
	if err != nil {
		t.Fatalf("%s host forwarder: %v", name, err)
	}
	defer hf.Close()

	cp, err := StartClientProxy(ctx, cliNode.Net(), netip.MustParseAddr(TunnelHostIP), basePort, "127.0.0.2")
	if err != nil {
		t.Fatalf("%s client proxy: %v", name, err)
	}
	defer cp.Close()

	// Give relay registration / P2P punch a brief head start.
	time.Sleep(450 * time.Millisecond)

	// 1. Verify TCP HTTP /serverinfo roundtrip + XML IP rewriting + Content-Length.
	httpCli := &http.Client{Timeout: 8 * time.Second}
	var resp *http.Response
	for attempt := 0; attempt < 5; attempt++ {
		resp, err = httpCli.Get(fmt.Sprintf("http://%s:%d/serverinfo", cp.LocalIP(), basePort))
		if err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("%s /serverinfo request failed: %v", name, err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if cl := resp.Header.Get("Content-Length"); cl != strconv.Itoa(len(body)) {
		t.Fatalf("%s Content-Length mismatch: header=%s actual=%d", name, cl, len(body))
	}
	if !strings.Contains(string(body), "<LocalIP>127.0.0.2</LocalIP>") ||
		!strings.Contains(string(body), "<ExternalIP>127.0.0.2</ExternalIP>") ||
		!strings.Contains(string(body), fmt.Sprintf("<HttpsPort>%d</HttpsPort>", basePort-5)) {
		t.Fatalf("%s unexpected /serverinfo body: %s", name, string(body))
	}

	// 2. Verify UDP 1200 B packets (Moonlight video packet size) end-to-end.
	cliUDP, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.ParseIP(cp.LocalIP()), Port: basePort + 9})
	if err != nil {
		t.Fatal(err)
	}
	defer cliUDP.Close()

	const totalPkts = 100
	const pktSize = 1200
	var recvCount atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rbuf := make([]byte, 2048)
		for i := 0; i < totalPkts; i++ {
			_ = cliUDP.SetReadDeadline(time.Now().Add(4 * time.Second))
			rn, err := cliUDP.Read(rbuf)
			if err != nil {
				return
			}
			if rn == pktSize && bytes.HasPrefix(rbuf[:rn], []byte("WLVID")) {
				recvCount.Add(1)
			}
		}
	}()

	payload := make([]byte, pktSize)
	copy(payload[:5], "WLVID")
	for i := 0; i < totalPkts; i++ {
		payload[5] = byte(i)
		_, _ = cliUDP.Write(payload)
		if disableUDP {
			time.Sleep(2 * time.Millisecond)
		} else {
			time.Sleep(500 * time.Microsecond) // ~19 Mbps realistic stream pacing
		}
	}
	wg.Wait()

	if got := recvCount.Load(); got < 90 {
		t.Fatalf("%s expected >=90/%d 1200B UDP packets echoed, got %d (host saw %d)", name, totalPkts, got, echoCount.Load())
	}

	stats := cliNode.Stats()
	t.Logf("%s OK: route=%s peer=%s rtt=%.2fms tx=%dB rx=%dB udp_echo=%d/%d",
		name, stats.RouteMode, stats.PeerAddr, stats.RTTMs, stats.TxBytes, stats.RxBytes, recvCount.Load(), totalPkts)

	if wantRoute != "" && stats.RouteMode != wantRoute {
		t.Fatalf("%s expected route %s, got %s", name, wantRoute, stats.RouteMode)
	}
}

func TestTunnelE2E_P2PDirect(t *testing.T) {
	runTunnelScenario(t, "P2PDirect", false, false, RouteP2PDirect)
}

func TestTunnelE2E_UDPRelayFallback(t *testing.T) {
	runTunnelScenario(t, "UDPRelayFallback", true, false, RouteUDPRelay)
}

func TestTunnelE2E_WSSRelayFallback(t *testing.T) {
	runTunnelScenario(t, "WSSRelayFallback", true, true, RouteWSSRelay)
}

func TestSTUNBindingCodec(t *testing.T) {
	var txID [12]byte
	for i := range txID {
		txID[i] = byte(i + 1)
	}
	req := BuildSTUNBindingRequest(txID)
	if binary.BigEndian.Uint16(req[0:2]) != stunBindingRequest || binary.BigEndian.Uint32(req[4:8]) != stunMagicCookie {
		t.Fatalf("unexpected STUN request header: %x", req[:])
	}

	// Craft RFC 5389 Binding Response with XOR-MAPPED-ADDRESS for 95.32.27.42:2803
	var resp [32]byte
	binary.BigEndian.PutUint16(resp[0:2], stunBindingResponse)
	binary.BigEndian.PutUint16(resp[2:4], 12)
	binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
	copy(resp[8:20], txID[:])
	binary.BigEndian.PutUint16(resp[20:22], stunAttrXorMapped)
	binary.BigEndian.PutUint16(resp[22:24], 8)
	resp[25] = 0x01 // IPv4
	binary.BigEndian.PutUint16(resp[26:28], uint16(2803)^uint16(stunMagicCookie>>16))
	ipInt := uint32(95)<<24 | uint32(32)<<16 | uint32(27)<<8 | uint32(42)
	binary.BigEndian.PutUint32(resp[28:32], ipInt^stunMagicCookie)

	gotTx, gotAddr, ok := ParseSTUNBindingResponse(resp[:])
	if !ok || gotTx != txID || gotAddr != "95.32.27.42:2803" {
		t.Fatalf("XOR-MAPPED-ADDRESS parse mismatch: ok=%v tx=%x addr=%q", ok, gotTx, gotAddr)
	}

	// Fallback to MAPPED-ADDRESS (0x0001)
	binary.BigEndian.PutUint16(resp[20:22], stunAttrMappedAddr)
	binary.BigEndian.PutUint16(resp[26:28], 4567)
	resp[28], resp[29], resp[30], resp[31] = 203, 0, 113, 7
	_, gotAddr2, ok2 := ParseSTUNBindingResponse(resp[:])
	if !ok2 || gotAddr2 != "203.0.113.7:4567" {
		t.Fatalf("MAPPED-ADDRESS parse mismatch: ok=%v addr=%q", ok2, gotAddr2)
	}
}

func TestMagicBindPromotesDirectWANOverSlowRadmin(t *testing.T) {
	mb, err := NewMagicBind(MagicBindConfig{SessionID: 1})
	if err != nil {
		t.Fatal(err)
	}
	radminAddr := &net.UDPAddr{IP: net.IPv4(26, 39, 96, 24), Port: 55555}
	directAddr := &net.UDPAddr{IP: net.IPv4(95, 32, 27, 42), Port: 2803}

	// Initially connected via Radmin at 153ms.
	mb.promoteP2PWithRTT(radminAddr, 153*time.Millisecond, true)
	st := mb.Stats()
	if st.RouteMode != RouteP2PDirect || !st.ViaRadmin || st.PeerAddr != "26.39.96.24:55555" {
		t.Fatalf("expected initial Radmin route, got %+v", st)
	}

	// Direct WAN responds at 12ms -> must promote seamlessly away from Radmin!
	mb.promoteP2PWithRTT(directAddr, 12*time.Millisecond, true)
	st2 := mb.Stats()
	if st2.RouteMode != RouteP2PDirect || st2.ViaRadmin || st2.PeerAddr != "95.32.27.42:2803" {
		t.Fatalf("expected promoted direct WAN route, got %+v", st2)
	}

	// Subsequent slow Radmin packet (even with RTT) must NOT downgrade back!
	mb.promoteP2PWithRTT(radminAddr, 140*time.Millisecond, true)
	st3 := mb.Stats()
	if st3.ViaRadmin || st3.PeerAddr != "95.32.27.42:2803" {
		t.Fatalf("must not downgrade from fast direct WAN back to slow Radmin, got %+v", st3)
	}
}

func TestMagicBindLearnsSymmetricNATRemotePort(t *testing.T) {
	hostMB, err := NewMagicBind(MagicBindConfig{SessionID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := hostMB.Open(0); err != nil {
		t.Fatal(err)
	}
	defer hostMB.Close()

	// Host starts on Radmin 26.x with no RTT measured yet.
	radminAddr := &net.UDPAddr{IP: net.IPv4(26, 39, 96, 24), Port: 55555}
	hostMB.promoteP2PWithRTT(radminAddr, 0, false)
	if !hostMB.Stats().ViaRadmin {
		t.Fatal("expected initial route via Radmin")
	}

	// Simulate a peer behind symmetric NAT punching from an unannounced direct port IP:Y.
	peerPC, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer peerPC.Close()
	hostPort := hostMB.udpConn.LocalAddr().(*net.UDPAddr).Port
	hostAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: hostPort}

	// Send WLPUNCH1 from peerPC to hostMB.
	var punch [16]byte
	copy(punch[:8], protocol.UDPMagicPunch)
	binary.BigEndian.PutUint32(punch[8:12], 42)
	punch[12], punch[13], punch[14], punch[15] = 1, 2, 3, 4
	_, err = peerPC.WriteToUDP(punch[:], hostAddr)
	if err != nil {
		t.Fatal(err)
	}

	// Host's receiveUDP goroutine must handle the punch, learn peerPC, and reply pong + reverse punch.
	done := make(chan struct{})
	go func() {
		defer close(done)
		bufs := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		eps := make([]conn.Endpoint, 1)
		_, _ = hostMB.receiveUDP(bufs, sizes, eps)
	}()

	var gotPong, gotReversePunch bool
	rbuf := make([]byte, 64)
	for i := 0; i < 4 && !(gotPong && gotReversePunch); i++ {
		_ = peerPC.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
		rn, _, rerr := peerPC.ReadFromUDP(rbuf)
		if rerr != nil {
			break
		}
		if rn == 16 && string(rbuf[:8]) == protocol.UDPMagicPong {
			gotPong = true
		}
		if rn == 16 && string(rbuf[:8]) == protocol.UDPMagicPunch {
			gotReversePunch = true
		}
	}
	_ = hostMB.Close()
	<-done

	if !gotPong || !gotReversePunch {
		t.Fatalf("expected host to send pong (%v) and reverse punch (%v) to learned port", gotPong, gotReversePunch)
	}
	di := hostMB.DebugInfo()
	if di.Stats.ViaRadmin {
		t.Fatalf("expected host to upgrade away from Radmin to learned direct port, got %+v", di.Stats)
	}
	wantPeer := peerPC.LocalAddr().String()
	found := false
	for _, c := range di.PeerCandidates {
		if c == wantPeer {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected %s learned in PeerCandidates, got %v", wantPeer, di.PeerCandidates)
	}
}
