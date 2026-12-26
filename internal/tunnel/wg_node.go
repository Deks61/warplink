package tunnel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"sync"

	"github.com/amnezia-vpn/amneziawg-go/device"
	"github.com/amnezia-vpn/amneziawg-go/tun/netstack"
	"github.com/local/warplink/internal/protocol"
	"golang.org/x/crypto/curve25519"
)

const (
	TunnelHostIP   = "10.77.0.1"
	TunnelClientIP = "10.77.0.2"
	TunnelMTU      = 1360
)

type KeyPair struct {
	PrivateHex string
	PublicHex  string
}

// GenerateWGKeyPair creates a WireGuard Curve25519 keypair encoded as hex (UAPI format).
func GenerateWGKeyPair() (KeyPair, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return KeyPair{}, err
	}
	// Standard Curve25519 clamping.
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)
	return KeyPair{
		PrivateHex: hex.EncodeToString(priv[:]),
		PublicHex:  hex.EncodeToString(pub[:]),
	}, nil
}

type WgNodeConfig struct {
	LocalTunIP string // "10.77.0.1" or "10.77.0.2"
	MTU        int
	KeyPair    KeyPair
	PeerPubHex string
	Obfs       protocol.ObfsConfig
	Bind       MagicBindConfig
	Verbose    bool
}

// WgNode hosts an in-memory AmneziaWG + gVisor netstack instance running entirely
// in userspace without administrator privileges or virtual network adapters.
type WgNode struct {
	bind *MagicBind
	tnet *netstack.Net
	dev  *device.Device

	mu     sync.Mutex
	closed bool
}

func NewWgNode(cfg WgNodeConfig) (*WgNode, error) {
	if cfg.MTU <= 0 {
		cfg.MTU = TunnelMTU
	}
	if cfg.KeyPair.PrivateHex == "" {
		kp, err := GenerateWGKeyPair()
		if err != nil {
			return nil, err
		}
		cfg.KeyPair = kp
	}
	localIP, err := netip.ParseAddr(cfg.LocalTunIP)
	if err != nil {
		return nil, fmt.Errorf("invalid LocalTunIP %q: %w", cfg.LocalTunIP, err)
	}

	tunDev, tnet, err := netstack.CreateNetTUN([]netip.Addr{localIP}, nil, cfg.MTU)
	if err != nil {
		return nil, fmt.Errorf("create netstack tun: %w", err)
	}

	bind, err := NewMagicBind(cfg.Bind)
	if err != nil {
		_ = tunDev.Close()
		return nil, err
	}

	logLevel := device.LogLevelError
	if cfg.Verbose {
		logLevel = device.LogLevelVerbose
	}
	logger := device.NewLogger(logLevel, "warplink-awg: ")
	dev := device.NewDevice(tunDev, bind, logger)

	node := &WgNode{
		bind: bind,
		tnet: tnet,
		dev:  dev,
	}

	uapi := fmt.Sprintf(
		"private_key=%s\nlisten_port=0\njc=%d\njmin=%d\njmax=%d\ns1=%d\ns2=%d\nh1=%d\nh2=%d\nh3=%d\nh4=%d\n",
		cfg.KeyPair.PrivateHex,
		cfg.Obfs.Jc, cfg.Obfs.Jmin, cfg.Obfs.Jmax,
		cfg.Obfs.S1, cfg.Obfs.S2,
		cfg.Obfs.H1, cfg.Obfs.H2, cfg.Obfs.H3, cfg.Obfs.H4,
	)
	if cfg.PeerPubHex != "" {
		uapi += fmt.Sprintf(
			"public_key=%s\nendpoint=warplink-peer\nallowed_ip=0.0.0.0/0\npersistent_keepalive_interval=15\n",
			cfg.PeerPubHex,
		)
	}

	if err := dev.IpcSet(uapi); err != nil {
		node.Close()
		return nil, fmt.Errorf("amneziawg IpcSet failed: %w", err)
	}
	if err := dev.Up(); err != nil {
		node.Close()
		return nil, fmt.Errorf("amneziawg Up failed: %w", err)
	}
	return node, nil
}

func (n *WgNode) SetPeer(peerPubHex string) error {
	uapi := fmt.Sprintf(
		"public_key=%s\nendpoint=warplink-peer\nallowed_ip=0.0.0.0/0\npersistent_keepalive_interval=15\n",
		peerPubHex,
	)
	return n.dev.IpcSet(uapi)
}

func (n *WgNode) LocalCandidates(ctx context.Context) []string {
	return n.bind.LocalCandidates(ctx)
}

func (n *WgNode) SetPeerCandidates(cands []string) {
	n.bind.SetPeerCandidates(cands)
}

func (n *WgNode) Net() NetstackDialer {
	return netstackAdapter{n.tnet}
}

type netstackAdapter struct {
	n *netstack.Net
}

func (a netstackAdapter) DialContextTCPAddrPort(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	return a.n.DialContextTCPAddrPort(ctx, addr)
}

func (a netstackAdapter) ListenTCPAddrPort(addr netip.AddrPort) (net.Listener, error) {
	return a.n.ListenTCPAddrPort(addr)
}

func (a netstackAdapter) DialUDPAddrPort(laddr, raddr netip.AddrPort) (net.PacketConn, error) {
	return a.n.DialUDPAddrPort(laddr, raddr)
}

func (a netstackAdapter) ListenUDPAddrPort(laddr netip.AddrPort) (net.PacketConn, error) {
	return a.n.ListenUDPAddrPort(laddr)
}

func (n *WgNode) Stats() BindStats {
	return n.bind.Stats()
}

func (n *WgNode) DebugInfo() BindDebugInfo {
	return n.bind.DebugInfo()
}

func (n *WgNode) Close() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closed = true
	n.mu.Unlock()

	n.dev.Close()
	_ = n.bind.Close()
}
