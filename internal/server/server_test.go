package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/local/warplink/internal/protocol"
)

type testClient struct {
	ws        *websocket.Conn
	pub       ed25519.PublicKey
	priv      ed25519.PrivateKey
	ownerHash string
	deviceID  string
}

func dialAuthClient(t *testing.T, wsURL, name, ownerToken string, hostReady bool, badSig bool) (*testClient, error) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}

	_, data, err := ws.Read(ctx)
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	ch, err := protocol.DecodePayload[protocol.AuthChallenge](env)
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	nonce, _ := hex.DecodeString(ch.Nonce)
	sig := ed25519.Sign(priv, nonce)
	if badSig {
		sig[0] ^= 0xFF
	}

	ownerHash := ""
	if ownerToken != "" {
		sum := sha256.Sum256([]byte("warplink-owner:" + ownerToken))
		ownerHash = hex.EncodeToString(sum[:])
	}

	respBytes, err := protocol.Encode(protocol.TypeAuthResponse, protocol.AuthResponse{
		DeviceName:   name,
		PublicKey:    base64.StdEncoding.EncodeToString(pub),
		Signature:    base64.StdEncoding.EncodeToString(sig),
		OwnerHash:    ownerHash,
		HostReady:    hostReady,
		HostBasePort: 47989,
		EngineName:   "apollo",
	})
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	if err := ws.Write(ctx, websocket.MessageText, respBytes); err != nil {
		_ = ws.CloseNow()
		return nil, err
	}

	_, reply, err := ws.Read(ctx)
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	var renv protocol.Envelope
	if err := json.Unmarshal(reply, &renv); err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	if renv.Type == protocol.TypeError {
		em, _ := protocol.DecodePayload[protocol.ErrorMsg](renv)
		_ = ws.CloseNow()
		return nil, &protoErr{code: em.Code, msg: em.Message}
	}
	okMsg, _ := protocol.DecodePayload[protocol.AuthOK](renv)
	return &testClient{
		ws:        ws,
		pub:       pub,
		priv:      priv,
		ownerHash: ownerHash,
		deviceID:  okMsg.DeviceID,
	}, nil
}

type protoErr struct{ code, msg string }

func (e *protoErr) Error() string { return e.code + ": " + e.msg }

func (c *testClient) send(t *testing.T, msgType string, payload any) {
	t.Helper()
	b, err := protocol.Encode(msgType, payload)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.ws.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("ws write %s: %v", msgType, err)
	}
}

func (c *testClient) readType(t *testing.T, want string) protocol.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := c.ws.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			t.Fatalf("bad json: %v", err)
		}
		if env.Type == want {
			return env
		}
	}
}

func TestSignalingAuthAndRooms(t *testing.T) {
	sig, err := NewSignalingServer(Config{
		PublicHost:   "127.0.0.1",
		PublicScheme: "ws",
		AuthSecret:   "test-secret",
		MaxBadJoins:  3,
	})
	if err != nil {
		t.Fatal(err)
	}
	ua, err := sig.StartUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sig.Close()

	srv := httptest.NewServer(sig.Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	// 1. Invalid Ed25519 signature must be rejected.
	if _, err := dialAuthClient(t, wsURL, "Evil", "owner1", false, true); err == nil {
		t.Fatal("expected bad Ed25519 signature to fail")
	}

	// 2. Host + guest valid auth.
	host, err := dialAuthClient(t, wsURL, "HostPC", "owner1", true, false)
	if err != nil {
		t.Fatalf("host auth: %v", err)
	}
	defer host.ws.CloseNow()

	guest, err := dialAuthClient(t, wsURL, "FriendPC", "owner2", false, false)
	if err != nil {
		t.Fatalf("guest auth: %v", err)
	}
	defer guest.ws.CloseNow()

	// 3. Create room with coop_gamepad preset.
	host.send(t, protocol.TypeCreateRoom, protocol.CreateRoom{
		Preset:       protocol.PermCoopGamepad,
		HostBasePort: 48100,
	})
	rcEnv := host.readType(t, protocol.TypeRoomCreated)
	rc, _ := protocol.DecodePayload[protocol.RoomCreated](rcEnv)
	if len(protocol.NormalizeRoomCode(rc.RoomCode)) != 6 {
		t.Fatalf("expected 6-digit room code, got %q", rc.RoomCode)
	}

	// 4. Guest joins room -> both get matched with session & relay config pointing at ua.Port.
	guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{
		RoomCode:   rc.RoomCode,
		WGPubKey:   "guest-wg-pub",
		Candidates: []string{"127.0.0.1:40001"},
		ClientName: "Vasya",
	})
	pjEnv := host.readType(t, protocol.TypePeerJoined)
	pj, _ := protocol.DecodePayload[protocol.PeerJoined](pjEnv)
	rmEnv := guest.readType(t, protocol.TypeRoomMatched)
	rm, _ := protocol.DecodePayload[protocol.RoomMatched](rmEnv)

	if pj.SessionID == 0 || pj.SessionID != rm.SessionID {
		t.Fatalf("session mismatch: host=%d guest=%d", pj.SessionID, rm.SessionID)
	}
	if pj.Preset != protocol.PermCoopGamepad || rm.HostBasePort != 48100 {
		t.Fatalf("unexpected room params: preset=%s port=%d", pj.Preset, rm.HostBasePort)
	}
	if pj.Obfs.H1 == pj.Obfs.H2 || pj.Obfs.H1 <= 4 || pj.Obfs.S1+56 == pj.Obfs.S2 {
		t.Fatalf("invalid obfs params: %+v", pj.Obfs)
	}
	if !strings.HasSuffix(rm.Relay.UDPAddr, ":"+itoa(ua.Port)) {
		t.Fatalf("expected relay udp addr port %d, got %s", ua.Port, rm.Relay.UDPAddr)
	}

	// 4.5. Chat messages relay bidirectionally between host and guest.
	guest.send(t, protocol.TypeChatMessage, protocol.ChatMessage{
		SessionID:  rm.SessionID,
		SenderName: "Vasya",
		Text:       "Привет из чата!",
	})
	chatEnv := host.readType(t, protocol.TypeChatMessage)
	chatMsg, _ := protocol.DecodePayload[protocol.ChatMessage](chatEnv)
	if chatMsg.Text != "Привет из чата!" || chatMsg.SenderID != guest.deviceID {
		t.Fatalf("unexpected relayed chat msg: %+v", chatMsg)
	}

	host.send(t, protocol.TypeChatMessage, protocol.ChatMessage{
		SessionID:  pj.SessionID,
		SenderName: "AI",
		Text:       "Здарова, Vasya!",
		IsAI:       true,
	})
	replyEnv := guest.readType(t, protocol.TypeChatMessage)
	replyMsg, _ := protocol.DecodePayload[protocol.ChatMessage](replyEnv)
	if replyMsg.Text != "Здарова, Vasya!" || !replyMsg.IsAI {
		t.Fatalf("unexpected relayed AI reply: %+v", replyMsg)
	}

	// 5. Kick guest -> guest receives kicked event.
	host.send(t, protocol.TypeKickGuest, protocol.KickGuest{SessionID: pj.SessionID, Reason: "done playing"})
	kEnv := guest.readType(t, protocol.TypeKicked)
	km, _ := protocol.DecodePayload[protocol.Kicked](kEnv)
	if km.SessionID != pj.SessionID || km.Reason != "done playing" {
		t.Fatalf("unexpected kicked msg: %+v", km)
	}

	// 6. Rate limiting on bad room codes.
	for i := 0; i < 4; i++ {
		guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{RoomCode: "999-999"})
		errEnv := guest.readType(t, protocol.TypeError)
		em, _ := protocol.DecodePayload[protocol.ErrorMsg](errEnv)
		if i == 3 && em.Code != "rate_limited" {
			t.Fatalf("expected rate_limited on 4th bad attempt, got %s", em.Code)
		}
	}
}

func TestRelaySTUNUDPAndWSS(t *testing.T) {
	sig, err := NewSignalingServer(Config{
		PublicHost:   "127.0.0.1",
		PublicScheme: "ws",
		AuthSecret:   "relay-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	ua, err := sig.StartUDP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sig.Close()

	srv := httptest.NewServer(sig.Handler())
	defer srv.Close()

	// Mini-STUN probe check.
	c1, err := net.DialUDP("udp4", nil, ua)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := net.DialUDP("udp4", nil, ua)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	probe := append([]byte(protocol.UDPMagicSTUNProbe), 1, 2, 3, 4)
	if _, err := c1.Write(probe); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := c1.Read(buf)
	if err != nil {
		t.Fatalf("stun resp: %v", err)
	}
	if string(buf[:8]) != protocol.UDPMagicSTUNResp || !bytes.Equal(buf[8:12], []byte{1, 2, 3, 4}) {
		t.Fatalf("unexpected stun resp: %q", string(buf[:n]))
	}
	if string(buf[12:n]) != c1.LocalAddr().String() {
		t.Fatalf("expected reflexive %s, got %s", c1.LocalAddr(), string(buf[12:n]))
	}

	// Register two sessions (ensure isolation).
	s1, hTok1Hex, cTok1Hex := sig.Relay().CreateSession()
	s2, _, _ := sig.Relay().CreateSession()
	hTok1, _ := hex.DecodeString(hTok1Hex)
	cTok1, _ := hex.DecodeString(cTok1Hex)

	reg := func(conn *net.UDPConn, sid uint32, tok []byte) {
		pkt := make([]byte, 44)
		copy(pkt[:8], protocol.UDPMagicRelayReg)
		binary.BigEndian.PutUint32(pkt[8:12], sid)
		copy(pkt[12:], tok)
		if _, err := conn.Write(pkt); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		rn, err := conn.Read(buf)
		if err != nil || rn != 12 || string(buf[:8]) != protocol.UDPMagicRelayOK {
			t.Fatalf("register failed: rn=%d err=%v", rn, err)
		}
	}
	reg(c1, s1, hTok1)
	reg(c2, s1, cTok1)

	// Send 1200 B payload from host (c1) -> client (c2) via UDP relay.
	payload := make([]byte, 1204)
	binary.BigEndian.PutUint32(payload[:4], s1)
	for i := 4; i < len(payload); i++ {
		payload[i] = byte(i % 251)
	}
	if _, err := c1.Write(payload); err != nil {
		t.Fatal(err)
	}
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	rn, err := c2.Read(buf)
	if err != nil {
		t.Fatalf("relay recv: %v", err)
	}
	if !bytes.Equal(buf[:rn], payload) {
		t.Fatalf("relay payload mismatch: got %d bytes", rn)
	}

	// Cross-session packet must be dropped.
	bad := append([]byte(nil), payload...)
	binary.BigEndian.PutUint32(bad[:4], s2)
	_, _ = c1.Write(bad)
	_ = c2.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if n, err := c2.Read(buf); err == nil {
		t.Fatalf("expected cross-session drop, received %d bytes", n)
	}

	// WSS fallback relay forwarding.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")
	wsHost, _, err := websocket.Dial(ctx, wsBase+"/relay/ws?session="+itoa(int(s1))+"&role=host&token="+hTok1Hex, nil)
	if err != nil {
		t.Fatalf("ws host relay dial: %v", err)
	}
	defer wsHost.CloseNow()
	wsCli, _, err := websocket.Dial(ctx, wsBase+"/relay/ws?session="+itoa(int(s1))+"&role=client&token="+cTok1Hex, nil)
	if err != nil {
		t.Fatalf("ws cli relay dial: %v", err)
	}
	defer wsCli.CloseNow()

	time.Sleep(50 * time.Millisecond)
	want := []byte("warplink-wss-fallback-1200bytes-" + strings.Repeat("x", 1168))
	if err := wsHost.Write(ctx, websocket.MessageBinary, want); err != nil {
		t.Fatalf("ws write: %v", err)
	}
	typ, got, err := wsCli.Read(ctx)
	if err != nil {
		t.Fatalf("ws read: %v", err)
	}
	if typ != websocket.MessageBinary || !bytes.Equal(got, want) {
		t.Fatalf("wss relay mismatch: typ=%v len=%d", typ, len(got))
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func TestSignalingApproveDenyAndTimeout(t *testing.T) {
	sig, err := NewSignalingServer(Config{
		PublicHost:      "127.0.0.1",
		PublicScheme:    "ws",
		AuthSecret:      "approve-secret",
		ApprovalTimeout: 180 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sig.StartUDP("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer sig.Close()
	srv := httptest.NewServer(sig.Handler())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	host, err := dialAuthClient(t, wsURL, "HostPC", "tok-h", true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer host.ws.CloseNow()
	guest, err := dialAuthClient(t, wsURL, "GuestPC", "tok-g", false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer guest.ws.CloseNow()

	reqApp := true
	host.send(t, protocol.TypeCreateRoom, protocol.CreateRoom{
		Preset:          protocol.PermCoopGamepad,
		HostBasePort:    48200,
		RequireApproval: &reqApp,
	})
	rcEnv := host.readType(t, protocol.TypeRoomCreated)
	rc, _ := protocol.DecodePayload[protocol.RoomCreated](rcEnv)

	// 1. Deny flow.
	guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{RoomCode: rc.RoomCode, ClientName: "GuestPC"})
	waEnv := guest.readType(t, protocol.TypeWaitingApproval)
	wa, _ := protocol.DecodePayload[protocol.WaitingApproval](waEnv)
	jrEnv := host.readType(t, protocol.TypeJoinRequest)
	jr, _ := protocol.DecodePayload[protocol.JoinRequest](jrEnv)
	if wa.PendingID != jr.PendingID {
		t.Fatalf("pendingID mismatch: %s vs %s", wa.PendingID, jr.PendingID)
	}
	host.send(t, protocol.TypeJoinDecision, protocol.JoinDecision{
		PendingID: jr.PendingID,
		Approved:  false,
		Reason:    "nope",
	})
	errEnv := guest.readType(t, protocol.TypeError)
	em, _ := protocol.DecodePayload[protocol.ErrorMsg](errEnv)
	if em.Code != "join_denied" {
		t.Fatalf("expected join_denied, got %+v", em)
	}

	// 2. Approve flow with upgraded preset (full_control).
	guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{RoomCode: rc.RoomCode, ClientName: "GuestPC"})
	_ = guest.readType(t, protocol.TypeWaitingApproval)
	jrEnv2 := host.readType(t, protocol.TypeJoinRequest)
	jr2, _ := protocol.DecodePayload[protocol.JoinRequest](jrEnv2)
	host.send(t, protocol.TypeJoinDecision, protocol.JoinDecision{
		PendingID: jr2.PendingID,
		Approved:  true,
		Preset:    protocol.PermFullControl,
	})
	pjEnv := host.readType(t, protocol.TypePeerJoined)
	pj, _ := protocol.DecodePayload[protocol.PeerJoined](pjEnv)
	rmEnv := guest.readType(t, protocol.TypeRoomMatched)
	rm, _ := protocol.DecodePayload[protocol.RoomMatched](rmEnv)
	if pj.Preset != protocol.PermFullControl || rm.Preset != protocol.PermFullControl {
		t.Fatalf("expected upgraded full_control preset, got host=%s guest=%s", pj.Preset, rm.Preset)
	}

	// 3. Timeout flow.
	guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{RoomCode: rc.RoomCode, ClientName: "GuestPC"})
	_ = guest.readType(t, protocol.TypeWaitingApproval)
	_ = host.readType(t, protocol.TypeJoinRequest)
	toEnv := guest.readType(t, protocol.TypeError)
	toMsg, _ := protocol.DecodePayload[protocol.ErrorMsg](toEnv)
	if toMsg.Code != "join_denied" {
		t.Fatalf("expected timeout join_denied, got %+v", toMsg)
	}
}

func TestSignalingDisplaysSyncAndCursorStateRelay(t *testing.T) {
	sig, err := NewSignalingServer(Config{
		PublicHost:   "127.0.0.1",
		PublicScheme: "ws",
		AuthSecret:   "relay-test-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sig.Close()
	ts := httptest.NewServer(sig.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	host, err := dialAuthClient(t, wsURL, "HostPC", "tok-disp-h", true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer host.ws.CloseNow()
	guest, err := dialAuthClient(t, wsURL, "GuestPC", "tok-disp-g", false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer guest.ws.CloseNow()

	reqApp := false
	host.send(t, protocol.TypeCreateRoom, protocol.CreateRoom{
		Preset:          protocol.PermCoopGamepad,
		HostBasePort:    48200,
		RequireApproval: &reqApp,
	})
	rcEnv := host.readType(t, protocol.TypeRoomCreated)
	rc, _ := protocol.DecodePayload[protocol.RoomCreated](rcEnv)

	guest.send(t, protocol.TypeJoinRoom, protocol.JoinRoom{RoomCode: rc.RoomCode, ClientName: "GuestPC"})
	pjEnv := host.readType(t, protocol.TypePeerJoined)
	pj, _ := protocol.DecodePayload[protocol.PeerJoined](pjEnv)
	_ = guest.readType(t, protocol.TypeRoomMatched)

	// Host -> Guest: DisplaysSync
	host.send(t, protocol.TypeDisplaysSync, protocol.DisplaysSyncMsg{
		SessionID:      pj.SessionID,
		GuestCanSwitch: true,
		AllDisplays: []protocol.DisplayMeta{
			{ID: `\\.\DISPLAY1`, Index: 0, Width: 1920, Height: 1080, Primary: true},
			{ID: `\\.\DISPLAY2`, Index: 1, Width: 2560, Height: 1440, PosX: 1920},
		},
	})
	dsEnv := guest.readType(t, protocol.TypeDisplaysSync)
	ds, _ := protocol.DecodePayload[protocol.DisplaysSyncMsg](dsEnv)
	if len(ds.AllDisplays) != 2 || !ds.GuestCanSwitch {
		t.Fatalf("unexpected displays_sync: %+v", ds)
	}

	// Host -> Guest: CursorState
	host.send(t, protocol.TypeCursorState, protocol.CursorStateMsg{
		SessionID: pj.SessionID,
		Enabled:   true,
		RealMouse: false,
		ColorHex:  "#4C82FB",
	})
	csEnv := guest.readType(t, protocol.TypeCursorState)
	cs, _ := protocol.DecodePayload[protocol.CursorStateMsg](csEnv)
	if !cs.Enabled || cs.RealMouse || cs.ColorHex != "#4C82FB" {
		t.Fatalf("unexpected cursor_state: %+v", cs)
	}

	// Guest -> Host: SwitchDisplay
	guest.send(t, protocol.TypeSwitchDisplay, protocol.SwitchDisplayMsg{
		SessionID:  pj.SessionID,
		Mode:       "single",
		DisplayIDs: []string{`\\.\DISPLAY2`},
	})
	sdEnv := host.readType(t, protocol.TypeSwitchDisplay)
	sd, _ := protocol.DecodePayload[protocol.SwitchDisplayMsg](sdEnv)
	if sd.Mode != "single" || len(sd.DisplayIDs) != 1 || sd.DisplayIDs[0] != `\\.\DISPLAY2` {
		t.Fatalf("unexpected switch_display: %+v", sd)
	}
}
