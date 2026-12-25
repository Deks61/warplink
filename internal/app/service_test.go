package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/engine"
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
		_, _ = w.Write([]byte("<root status_code=\"200\"><uniqueid>HOST-UUID-123</uniqueid></root>"))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	uid, err := waitForTunnelHTTP(ctx, u.Hostname(), port, 2*time.Second)
	if err != nil {
		t.Fatalf("waitForTunnelHTTP failed: %v", err)
	}
	if uid != "HOST-UUID-123" {
		t.Fatalf("expected uid HOST-UUID-123, got %q", uid)
	}
	if hits.Load() < 3 {
		t.Fatalf("expected >= 3 polls, got %d", hits.Load())
	}
}

func TestGuestLivePermissionUpdateAndPeerMap(t *testing.T) {
	var lastPerm uint32
	var lastName string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			http.SetCookie(w, &http.Cookie{Name: "auth", Value: "tok", Path: "/"})
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"named_certs": []map[string]any{
					{"uuid": "apollo-uuid-99", "name": "MEGATRON3000", "perm": "50331648", "connected": true},
				},
			})
		case "/api/clients/update":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastName, _ = body["name"].(string)
			lastPerm = uint32(body["perm"].(float64))
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	dir := t.TempDir()
	cfg, err := auth.LoadOrCreate(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.HostBasePort = port - 1
	cfg.EchoCancelDiscord = false

	svc := NewWarpLinkService(cfg, dir)
	defer svc.cancel()

	// Point hostProc at mock Apollo TLS server (no actual binary started).
	hp := engine.NewHostProcess("", "apollo", svc.rt.HostDir(), engine.HostConfigOptions{
		BasePort:  port - 1,
		AdminUser: "warplink",
		AdminPass: "secret",
	})
	svc.mu.Lock()
	svc.hostProc = hp
	svc.hosting = true
	svc.hostEngine = "apollo"
	svc.hostSessions[42] = &hostSession{
		id:         42,
		clientID:   "client-abc",
		clientName: "MEGATRON3000",
		preset:     protocol.PermCoopGamepad,
		perms:      protocol.PermissionsForPreset(protocol.PermCoopGamepad),
	}
	svc.mu.Unlock()

	// Live toggle to full control (gamepad + keyboard + mouse) discovers UUID via connected=true!
	full := protocol.GuestPermissions{Gamepad: true, Keyboard: true, Mouse: true}
	if err := svc.UpdateGuestPermissions(42, full); err != nil {
		t.Fatalf("UpdateGuestPermissions full failed: %v", err)
	}
	if lastName != "MEGATRON3000" {
		t.Fatalf("expected name MEGATRON3000, got %q", lastName)
	}
	if lastPerm != engine.ApolloPermMaskForGuest(full) {
		t.Fatalf("mask mismatch: got %#x want %#x", lastPerm, engine.ApolloPermMaskForGuest(full))
	}

	// Verify peer_map.json was persisted on disk.
	pmBytes, err := os.ReadFile(svc.peerMapPath())
	if err != nil || !strings.Contains(string(pmBytes), "apollo-uuid-99") {
		t.Fatalf("expected peer_map.json to persist apollo-uuid-99, got %q err=%v", string(pmBytes), err)
	}

	// Live revoke keyboard & mouse (view + gamepad only).
	gp := protocol.GuestPermissions{Gamepad: true, Keyboard: false, Mouse: false}
	if err := svc.UpdateGuestPermissions(42, gp); err != nil {
		t.Fatalf("UpdateGuestPermissions gamepad failed: %v", err)
	}
	if lastPerm != engine.ApolloPermMaskForGuest(gp) {
		t.Fatalf("mask mismatch after revoke: got %#x want %#x", lastPerm, engine.ApolloPermMaskForGuest(gp))
	}
}

func TestChatBridgeLongPollAndSend(t *testing.T) {
	dir := t.TempDir()
	cfg, err := auth.LoadOrCreate(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewWarpLinkService(cfg, dir)
	defer svc.cancel()

	ts := httptest.NewServer(svc.LocalBridgeHandler())
	defer ts.Close()

	// 1. Start long-poll waiting for an incoming peer message (only_peer=1).
	waitRes := make(chan []protocol.ChatMessage, 1)
	go func() {
		resp, err := http.Get(ts.URL + "/chat/wait?after=0&timeout=5&only_peer=1")
		if err != nil {
			waitRes <- nil
			return
		}
		defer resp.Body.Close()
		var out struct {
			Messages []protocol.ChatMessage `json:"messages"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		waitRes <- out.Messages
	}()

	time.Sleep(150 * time.Millisecond)

	// 2. Sending an AI message via POST /chat/send must NOT wake only_peer=1 waiter.
	sendResp, err := http.Post(ts.URL+"/chat/send", "application/json",
		strings.NewReader(`{"text":"Здарова из AI!","sender":"AI","is_ai":true}`))
	if err != nil {
		t.Fatalf("POST /chat/send failed: %v", err)
	}
	sendResp.Body.Close()
	if sendResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /chat/send, got %d", sendResp.StatusCode)
	}

	// 3. Incoming peer message MUST immediately wake the long-poll waiter.
	svc.handleIncomingChat(protocol.ChatMessage{
		SenderID:   "peer-megatron",
		SenderName: "MEGATRON3000",
		Text:       "Привет, как дела?",
	})

	select {
	case msgs := <-waitRes:
		if len(msgs) != 1 || msgs[0].Text != "Привет, как дела?" || msgs[0].SenderName != "MEGATRON3000" {
			t.Fatalf("unexpected long-poll result: %+v", msgs)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("long-poll /chat/wait timed out instead of waking on peer message")
	}

	// 4. GET /chat returns both AI and peer messages in order.
	allResp, err := http.Get(ts.URL + "/chat?after=0")
	if err != nil {
		t.Fatal(err)
	}
	defer allResp.Body.Close()
	var all struct {
		Messages []protocol.ChatMessage `json:"messages"`
	}
	_ = json.NewDecoder(allResp.Body).Decode(&all)
	if len(all.Messages) != 2 || !all.Messages[0].IsAI || all.Messages[1].SenderName != "MEGATRON3000" {
		t.Fatalf("unexpected full chat history: %+v", all.Messages)
	}
}

func TestGetChangelogFallbackAndCache(t *testing.T) {
	dir := t.TempDir()
	cfg, err := auth.LoadOrCreate(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewWarpLinkService(cfg, dir)
	defer svc.Shutdown()

	var hits int
	statusCode := http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if statusCode != http.StatusOK {
			w.WriteHeader(statusCode)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"tag_name":     AppVersion,
				"name":         "Test Current Release",
				"body":         "- Line 1\n- Line 2",
				"published_at": "2026-12-25T20:00:00Z",
				"html_url":     "https://github.com/Deks61/warplink/releases/tag/" + AppVersion,
			},
			{
				"tag_name":     "v0.3.2",
				"name":         "Prev Release",
				"body":         "- Old stuff",
				"published_at": "2026-12-24T12:00:00Z",
				"html_url":     "https://github.com/Deks61/warplink/releases/tag/v0.3.2",
			},
			{
				"tag_name": "v9.9.9",
				"name":     "Draft",
				"draft":    true,
			},
		})
	}))
	defer ts.Close()

	svc.githubAPIBase = ts.URL

	// 1. Fresh GitHub fetch returns 2 non-draft entries and marks IsCurrent.
	res1 := svc.GetChangelog()
	if res1.Source != "github" || len(res1.Releases) != 2 || hits != 1 {
		t.Fatalf("unexpected res1: source=%s len=%d hits=%d err=%s", res1.Source, len(res1.Releases), hits, res1.Error)
	}
	if !res1.Releases[0].IsCurrent || res1.Releases[0].PublishedAt != "2026-12-25" {
		t.Fatalf("expected current version marked and date trimmed, got %+v", res1.Releases[0])
	}

	// 2. Second call uses cache (no extra HTTP hit).
	res2 := svc.GetChangelog()
	if res2.Source != "github" || hits != 1 {
		t.Fatalf("expected cache hit, got source=%s hits=%d", res2.Source, hits)
	}

	// 3. Expire cache & simulate HTTP 403 rate-limit -> embedded fallback.
	svc.mu.Lock()
	svc.changelogCacheAt = time.Time{}
	svc.mu.Unlock()
	statusCode = http.StatusForbidden

	res3 := svc.GetChangelog()
	if res3.Source != "embedded" || len(res3.Releases) == 0 {
		t.Fatalf("expected embedded fallback on 403, got source=%s len=%d", res3.Source, len(res3.Releases))
	}
	if res3.Error == "" {
		t.Fatalf("expected error message explaining fallback on 403")
	}
}
