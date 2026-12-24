package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/protocol"
	"github.com/local/warplink/internal/server"
)

func TestReconnectServerClearsConnectedURLSynchronously(t *testing.T) {
	dir := t.TempDir()
	cfg, err := auth.LoadOrCreate(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewWarpLinkService(cfg, dir)
	defer svc.cancel()

	oldURL := "ws://26.39.96.24:8080/ws"
	newURL := "ws://26.148.178.180:8080/ws"

	svc.mu.Lock()
	svc.serverOK = true
	svc.connectedURL = oldURL
	svc.cfg.ServerURL = newURL
	svc.mu.Unlock()

	// Calling waitForServerURL for the new URL must NOT succeed on the old connection.
	if svc.waitForServerURL(newURL, 150*time.Millisecond) {
		t.Fatal("waitForServerURL must not return true while connected to old URL")
	}

	// ReconnectServer must synchronously clear serverOK and connectedURL.
	svc.ReconnectServer()
	svc.mu.RLock()
	ok := svc.serverOK
	connURL := svc.connectedURL
	svc.mu.RUnlock()
	if ok || connURL != "" {
		t.Fatalf("expected ReconnectServer to clear serverOK/connectedURL, got ok=%v url=%q", ok, connURL)
	}

	// Also verify GetSnapshot does not emit a stale Radmin invite when connectedURL != local embedded URL.
	svc.mu.Lock()
	svc.localSrvRunning = true
	svc.localSrvIP = "26.148.178.180"
	svc.roomActive = true
	svc.roomCode = "189-809"
	svc.connectedURL = oldURL
	svc.mu.Unlock()

	snap := svc.GetSnapshot()
	if snap.Room.InviteString != "189-809" {
		t.Fatalf("expected plain room code when not connected to embedded local server, got %q", snap.Room.InviteString)
	}

	svc.mu.Lock()
	svc.connectedURL = "ws://127.0.0.1:8080/ws"
	svc.mu.Unlock()
	snap = svc.GetSnapshot()
	if snap.Room.InviteString != "26.148.178.180#189-809" {
		t.Fatalf("expected Radmin invite when connected to embedded local server, got %q", snap.Room.InviteString)
	}
}

func TestCreateRoomSwitchesFromFriendServerToLocal(t *testing.T) {
	// Skip if local port 8080/51820 is already occupied by a running WarpLink instance.
	dir := t.TempDir()
	cfg, err := auth.LoadOrCreate(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}

	// Spin up a mock "friend" signaling server on an ephemeral port.
	friendSig, err := server.NewSignalingServer(server.Config{
		PublicHost:   "127.0.0.1",
		PublicScheme: "ws",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer friendSig.Close()
	if _, err := friendSig.StartUDP("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	friendHTTP := httptest.NewServer(friendSig.Handler())
	defer friendHTTP.Close()
	friendURL := "ws" + strings.TrimPrefix(friendHTTP.URL, "http") + "/ws"

	cfg.ServerURL = friendURL
	svc := NewWarpLinkService(cfg, dir)
	svc.Start()
	defer svc.Shutdown()

	if !svc.waitForServerURL(friendURL, 4*time.Second) {
		t.Fatalf("failed to connect to mock friend server at %s", friendURL)
	}

	// Pretend hosting is already active so CreateRoom doesn't need Apollo/Sunshine binaries.
	svc.mu.Lock()
	svc.hosting = true
	svc.hostEngine = "mock"
	svc.hostActivePort = 48200
	svc.mu.Unlock()

	code, err := svc.CreateRoom(protocol.PermCoopGamepad, "Desktop")
	if err != nil {
		if strings.Contains(err.Error(), "8080") || strings.Contains(err.Error(), "51820") {
			t.Skipf("local embedded server ports busy: %v", err)
		}
		t.Fatalf("CreateRoom failed: %v", err)
	}
	if len(protocol.NormalizeRoomCode(code)) != 6 {
		t.Fatalf("unexpected room code: %q", code)
	}

	svc.mu.RLock()
	gotURL := svc.cfg.ServerURL
	gotConn := svc.connectedURL
	localRunning := svc.localSrvRunning
	svc.mu.RUnlock()

	if !localRunning {
		t.Fatal("expected CreateRoom to start embedded local server when previously connected to friend server")
	}
	if gotURL != "ws://127.0.0.1:8080/ws" || gotConn != "ws://127.0.0.1:8080/ws" {
		t.Fatalf("expected switch to embedded local server, got cfg=%q conn=%q", gotURL, gotConn)
	}
}

func TestWaitForTunnelHTTP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/serverinfo" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<root status_code=\"200\"></root>"))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := waitForTunnelHTTP(ctx, u.Hostname(), port, 2*time.Second); err != nil {
		t.Fatalf("waitForTunnelHTTP failed: %v", err)
	}
	if hits.Load() < 3 {
		t.Fatalf("expected >= 3 polls, got %d", hits.Load())
	}
}
