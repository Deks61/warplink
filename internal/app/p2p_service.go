package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/local/warplink/internal/p2p"
	"github.com/local/warplink/internal/tunnel"
)

type p2pState struct {
	hub           *p2p.Hub
	httpSrv       *http.Server
	tunSrv        *http.Server
	peerURL       string
	myURL         string
	tunClient     *http.Client
	autoClipboard bool
	isHost        bool
}

func (s *WarpLinkService) initP2PHub() {
	home, _ := os.UserHomeDir()
	dlDir := filepath.Join(home, "Downloads", "WarpLink")
	s.p2p.hub = p2p.NewHub(dlDir, p2p.Callbacks{
		OnClipboard: func(kind, text string, _ []byte) {
			s.emitEvent("app:clipboard", map[string]any{
				"kind": kind,
				"text": text,
			})
			label := "Скриншот"
			if kind == "text" {
				label = "Текст"
			}
			s.log("info", "P2P буфер получен: "+label)
		},
		OnFileOffer: func(offer p2p.FileOffer) {
			s.emitEvent("app:file_offer", offer)
			s.log("info", fmt.Sprintf("Входящий файл от %s: %s (%.1f МБ)", offer.SenderName, offer.Name, float64(offer.Size)/(1024*1024)))
		},
		OnProgress: func(p p2p.TransferProgress) {
			s.emitEvent("app:transfer", p)
			if p.Status == "done" && p.Direction == "recv" {
				s.log("info", "Файл сохранён: "+p.SavedPath)
			}
		},
	})
}

func (s *WarpLinkService) startP2PListener(token string, isHost bool, node *tunnel.WgNode) {
	s.stopP2PListeners()
	if s.p2p.hub == nil {
		s.initP2PHub()
	}
	s.p2p.hub.SetToken(token)

	myTunIP := tunnel.TunnelClientIP
	peerTunIP := tunnel.TunnelHostIP
	if isHost {
		myTunIP = tunnel.TunnelHostIP
		peerTunIP = tunnel.TunnelClientIP
	}

	s.mu.Lock()
	s.p2p.isHost = isHost
	s.p2p.myURL = fmt.Sprintf("http://%s:%d", myTunIP, p2p.DefaultP2PPort)
	s.p2p.peerURL = fmt.Sprintf("http://%s:%d", peerTunIP, p2p.DefaultP2PPort)
	if node != nil && node.Net() != nil {
		tnet := node.Net()
		s.p2p.tunClient = &http.Client{
			Timeout: 30 * time.Minute,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
					ap, err := netip.ParseAddrPort(addr)
					if err != nil {
						return nil, err
					}
					return tnet.DialContextTCPAddrPort(ctx, ap)
				},
			},
		}
		if ln, err := tnet.ListenTCPAddrPort(netip.AddrPortFrom(netip.MustParseAddr(myTunIP), p2p.DefaultP2PPort)); err == nil {
			srv := &http.Server{Handler: s.p2p.hub.Handler(), ReadHeaderTimeout: 10 * time.Second}
			s.p2p.tunSrv = srv
			go func() { _ = srv.Serve(ln) }()
		}
	}
	// Also bind direct Radmin/LAN port 8081 when free (best-effort).
	if ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p2p.DefaultP2PPort)); err == nil {
		srv := &http.Server{Handler: s.p2p.hub.Handler(), ReadHeaderTimeout: 10 * time.Second}
		s.p2p.httpSrv = srv
		go func() { _ = srv.Serve(ln) }()
	}
	s.mu.Unlock()
}

func (s *WarpLinkService) stopP2PListeners() {
	s.mu.Lock()
	hSrv := s.p2p.httpSrv
	tSrv := s.p2p.tunSrv
	s.p2p.httpSrv = nil
	s.p2p.tunSrv = nil
	s.p2p.peerURL = ""
	s.p2p.myURL = ""
	s.p2p.tunClient = nil
	s.mu.Unlock()
	if hSrv != nil {
		_ = hSrv.Close()
	}
	if tSrv != nil {
		_ = tSrv.Close()
	}
}

func (s *WarpLinkService) autoClipboardLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			enabled := s.p2p.autoClipboard
			peerURL := s.p2p.peerURL
			s.mu.RUnlock()
			if !enabled || peerURL == "" || s.p2p.hub == nil || s.p2p.hub.Token() == "" {
				continue
			}
			txt, err := p2p.ReadClipboardText()
			if err != nil || strings.TrimSpace(txt) == "" {
				continue
			}
			hash := p2p.ContentHash([]byte(txt))
			if s.p2p.hub.ShouldIgnoreClipboard(hash) {
				continue
			}
			_ = s.SendClipboard()
		}
	}
}

func (s *WarpLinkService) SetAutoClipboard(enabled bool) {
	s.mu.Lock()
	s.p2p.autoClipboard = enabled
	s.mu.Unlock()
	s.log("info", fmt.Sprintf("Авто-буфер обмена: %v", enabled))
}

func (s *WarpLinkService) SendClipboard() error {
	s.mu.RLock()
	peerURL := s.p2p.peerURL
	cli := s.p2p.tunClient
	s.mu.RUnlock()
	if peerURL == "" || s.p2p.hub == nil || s.p2p.hub.Token() == "" {
		return fmt.Errorf("нет активной P2P-сессии")
	}

	if txt, err := p2p.ReadClipboardText(); err == nil && txt != "" {
		return s.p2p.hub.PushClipboard(s.ctx, cli, peerURL, p2p.ClipboardPayload{
			Kind: "text",
			Text: txt,
			Hash: p2p.ContentHash([]byte(txt)),
		})
	}
	if pngBytes, err := p2p.ReadClipboardPNG(); err == nil && len(pngBytes) > 0 {
		return s.p2p.hub.PushClipboard(s.ctx, cli, peerURL, p2p.ClipboardPayload{
			Kind:   "png",
			Data64: base64.StdEncoding.EncodeToString(pngBytes),
			Hash:   p2p.ContentHash(pngBytes),
		})
	}
	return fmt.Errorf("буфер обмена пуст")
}

func (s *WarpLinkService) OfferFile(filePath string) (p2p.FileOffer, error) {
	s.mu.RLock()
	peerURL := s.p2p.peerURL
	myURL := s.p2p.myURL
	cli := s.p2p.tunClient
	s.mu.RUnlock()
	if peerURL == "" || s.p2p.hub == nil || s.p2p.hub.Token() == "" {
		return p2p.FileOffer{}, fmt.Errorf("нет активной P2P-сессии")
	}
	offer, err := s.p2p.hub.RegisterOutgoingFile(filePath, s.cfg.DeviceName)
	if err != nil {
		return p2p.FileOffer{}, err
	}
	if err := s.p2p.hub.SendFileOffer(s.ctx, cli, peerURL, offer, myURL); err != nil {
		return p2p.FileOffer{}, err
	}
	s.log("info", fmt.Sprintf("Отправлен оффер файла: %s (%.1f МБ)", offer.Name, float64(offer.Size)/(1024*1024)))
	return offer, nil
}

func (s *WarpLinkService) AcceptFileOffer(offerID string) (string, error) {
	s.mu.RLock()
	peerURL := s.p2p.peerURL
	cli := s.p2p.tunClient
	s.mu.RUnlock()
	if s.p2p.hub == nil {
		return "", fmt.Errorf("P2P модуль не готов")
	}
	return s.p2p.hub.DownloadAcceptedOffer(s.ctx, cli, offerID, peerURL)
}

func (s *WarpLinkService) RejectFileOffer(offerID string) {
	if s.p2p.hub != nil {
		s.p2p.hub.RejectIncomingOffer(offerID)
	}
}
