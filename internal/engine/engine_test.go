package engine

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
	"testing"
	"time"

	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/protocol"
)

func TestApolloClientAndConfig(t *testing.T) {
	var (
		gotAuthUser string
		gotAuthPass string
		gotPin      string
		gotName     string
		unpaired    string
		appliedPerm uint32
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		gotAuthUser, gotAuthPass = u, p
		if !ok || u != "warplink" || p != "secret123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/pin":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotPin = body["pin"]
			gotName = body["name"]
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"named_certs": []map[string]any{
					{"uuid": "u-1", "name": "FriendPC", "perm": ApolloPermView | ApolloPermList},
				},
			})
		case "/api/clients/update":
			var body struct {
				UUID string `json:"uuid"`
				Perm uint32 `json:"perm"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			appliedPerm = body.Perm
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/unpair":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			unpaired = body["uuid"]
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	parsed, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(parsed.Port())
	cli := NewApolloClient(port-1, "warplink", "secret123")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := cli.WaitReady(ctx, 2*time.Second); err != nil {
		t.Fatalf("WaitReady: %v", err)
	}
	if err := cli.SubmitPIN(ctx, "4821", "FriendPC"); err != nil {
		t.Fatalf("SubmitPIN: %v", err)
	}
	if gotPin != "4821" || gotName != "FriendPC" || gotAuthUser != "warplink" || gotAuthPass != "secret123" {
		t.Fatalf("unexpected pin call: pin=%s name=%s user=%s pass=%s", gotPin, gotName, gotAuthUser, gotAuthPass)
	}

	clients, err := cli.ListClients(ctx)
	if err != nil || len(clients) != 1 || clients[0].UUID != "u-1" {
		t.Fatalf("ListClients: %+v err=%v", clients, err)
	}

	applied, err := cli.ApplyPermissions(ctx, "u-1", protocol.PermCoopGamepad)
	if err != nil || !applied {
		t.Fatalf("ApplyPermissions: applied=%v err=%v", applied, err)
	}
	wantMask := ApolloPermList | ApolloPermView | ApolloPermLaunch | ApolloPermInputController
	if appliedPerm != wantMask {
		t.Fatalf("perm mismatch: got %#x want %#x", appliedPerm, wantMask)
	}

	if err := cli.UnpairClient(ctx, "u-1"); err != nil || unpaired != "u-1" {
		t.Fatalf("UnpairClient: unpaired=%s err=%v", unpaired, err)
	}

	// Config generation check.
	conf := GenerateSunshineConfig(HostConfigOptions{
		BasePort: 48200,
		HostDir:  `C:\WarpLink\host`,
	})
	for _, want := range []string{"port = 48200", "origin_web_ui_allowed = pc", "upnp = disabled", "keep_sink_default = disabled", "file_state =", "file_apps =", "pkey =", "cert =", "log_path ="} {
		if !strings.Contains(conf, want) {
			t.Fatalf("config missing %q:\n%s", want, conf)
		}
	}
}

func TestMoonlightArgsAndPortableDir(t *testing.T) {
	tmp := t.TempDir()
	r := NewMoonlightRunner(tmp)
	if err := r.EnsurePortableMarker(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "portable.dat")); err != nil {
		t.Fatalf("portable.dat missing: %v", err)
	}

	cmd, err := r.NewPairCmd(context.Background(), "127.0.0.2", 48100, "4821")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != tmp {
		t.Fatalf("cmd.Dir must equal runtimeDir %q, got %q", tmp, cmd.Dir)
	}
	gotPair := strings.Join(cmd.Args[1:], " ")
	if gotPair != "pair --pin 4821 127.0.0.2:48100" {
		t.Fatalf("unexpected pair args: %s", gotPair)
	}

	if _, err := BuildPairArgs("127.0.0.2", 47989, "12a4"); err == nil {
		t.Fatal("expected non-digit pin error")
	}

	sargs := BuildStreamArgs(StreamOptions{
		HostAddr: "127.0.0.2",
		BasePort: 48100,
		AppName:  "Desktop",
		Preset: auth.StreamPreset{
			Resolution:      "1920x1080",
			FPS:             120,
			BitrateKbps:     40000,
			VideoCodec:      "HEVC",
			DisplayMode:     "borderless",
			AudioConfig:     "stereo",
			MultiController: true,
		},
	})
	joined := strings.Join(sargs, " ")
	for _, want := range []string{"stream", "--1080", "--fps 120", "--bitrate 40000", "--video-codec HEVC", "--packet-size 1200", "--quit-after", "--audio-on-host", "--multi-controller", "127.0.0.2:48100 Desktop"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("stream args missing %q: %s", want, joined)
		}
	}
}

func TestApolloClientSubmitPINRetryAndFlexPerm(t *testing.T) {
	var (
		pinAttempts int
		loggedIn    bool
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["username"] == "warplink" && body["password"] == "secret123" {
				http.SetCookie(w, &http.Cookie{Name: "auth", Value: "ok-token", Path: "/"})
				_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case "/api/pin":
			c, err := r.Cookie("auth")
			if err != nil || c.Value != "ok-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			loggedIn = true
			pinAttempts++
			if pinAttempts < 4 {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": false})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/list":
			c, err := r.Cookie("auth")
			if err != nil || c.Value != "ok-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"named_certs": []map[string]any{
					{"uuid": "u-str", "name": "FriendPC", "perm": "50331648"},
					{"uuid": "u-num", "name": "NumPC", "perm": 16777216},
					{"uuid": "u-empty", "name": "EmptyPC", "perm": ""},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	parsed, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(parsed.Port())
	cli := NewApolloClient(port-1, "warplink", "secret123")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Without prior Login(), /api/pin returns 401 -> auto-login -> retries 3x {"status":false} -> succeeds on 4th.
	if err := cli.SubmitPINWithRetry(ctx, "1234", "FriendPC", 4*time.Second); err != nil {
		t.Fatalf("SubmitPINWithRetry failed: %v", err)
	}
	if !loggedIn {
		t.Fatal("expected auto-login via /api/login cookie")
	}
	if pinAttempts != 4 {
		t.Fatalf("expected 4 pin attempts, got %d", pinAttempts)
	}

	clients, err := cli.ListClients(ctx)
	if err != nil {
		t.Fatalf("ListClients failed: %v", err)
	}
	if len(clients) != 3 {
		t.Fatalf("expected 3 clients, got %d", len(clients))
	}
	if uint32(clients[0].Perm) != 50331648 || uint32(clients[1].Perm) != 16777216 || uint32(clients[2].Perm) != 0 {
		t.Fatalf("unexpected parsed perms: %+v", clients)
	}
}

func TestApolloUpdateClientPreservesFieldsAndFullInputMask(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			http.SetCookie(w, &http.Cookie{Name: "auth", Value: "tok", Path: "/"})
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/update":
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	parsed, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(parsed.Port())
	cli := NewApolloClient(port-1, "warplink", "secret")
	ctx := context.Background()

	pc := PairedClient{
		UUID:                "uuid-friend",
		Name:                "MEGATRON3000",
		DisplayMode:         "1920x1080x60",
		AllowClientCommands: true,
	}
	mask := ApolloPermMaskForGuest(protocol.GuestPermissions{Gamepad: true, Keyboard: true, Mouse: true})
	applied, err := cli.UpdateClientPermissions(ctx, pc, mask)
	if err != nil || !applied {
		t.Fatalf("UpdateClientPermissions: applied=%v err=%v", applied, err)
	}
	if gotBody["name"] != "MEGATRON3000" {
		t.Fatalf("expected name preserved, got %v", gotBody["name"])
	}
	if gotBody["display_mode"] != "1920x1080x60" {
		t.Fatalf("expected display_mode preserved, got %v", gotBody["display_mode"])
	}
	wantAll := ApolloPermList | ApolloPermView | ApolloPermLaunch |
		ApolloPermInputController | ApolloPermInputMouse | ApolloPermInputTouch | ApolloPermInputPen |
		ApolloPermInputKbd | ApolloPermClipboardSet | ApolloPermClipboardRead
	if uint32(gotBody["perm"].(float64)) != wantAll {
		t.Fatalf("unexpected full_control mask: got %#x want %#x", uint32(gotBody["perm"].(float64)), wantAll)
	}

	conf := GenerateSunshineConfig(HostConfigOptions{BasePort: 48200, HostDir: `C:\WarpLink\host`})
	for _, want := range []string{"mouse = enabled", "keyboard = enabled", "gamepad = enabled"} {
		if !strings.Contains(conf, want) {
			t.Fatalf("sunshine.conf missing %q:\n%s", want, conf)
		}
	}
}

func TestMoonlightPruneStaleHosts(t *testing.T) {
	tmp := t.TempDir()
	r := NewMoonlightRunner(tmp)
	iniPath := r.PortableINIPath()
	if err := os.MkdirAll(filepath.Dir(iniPath), 0o755); err != nil {
		t.Fatal(err)
	}
	sample := `[General]
uniqueid=7f12b6179f001f89

[hosts]
1\hostname=MEGATRON3000
1\uuid=OLD-MDNS-UUID
1\localaddress=26.39.96.24
1\manualaddress=
1\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n)
2\hostname=MEGATRON3000
2\uuid=OLD-LOOPBACK-UUID
2\localaddress=127.0.0.2
2\manualaddress=127.0.0.2
2\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\nVALIDCERT\n-----END CERTIFICATE-----\n)
3\hostname=MEGATRON3000
3\uuid=ACTIVE-UUID
3\localaddress=127.0.0.2
3\manualaddress=127.0.0.2
3\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\nACTIVECERT\n-----END CERTIFICATE-----\n)
size=3
`
	if err := os.WriteFile(iniPath, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.PruneStaleHosts("127.0.0.2", "ACTIVE-UUID"); err != nil {
		t.Fatalf("PruneStaleHosts: %v", err)
	}
	gotBytes, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	if !strings.Contains(got, "uniqueid=7f12b6179f001f89") {
		t.Fatalf("[General] must be preserved:\n%s", got)
	}
	if strings.Contains(got, "OLD-MDNS-UUID") || strings.Contains(got, "OLD-LOOPBACK-UUID") {
		t.Fatalf("stale entries must be removed:\n%s", got)
	}
	if !strings.Contains(got, "1\\uuid=ACTIVE-UUID") || !strings.Contains(got, "size=1") {
		t.Fatalf("active entry must be kept and renumbered to 1 with size=1:\n%s", got)
	}
}

func TestLiveApolloHostStartIfInstalled(t *testing.T) {
	exe := `C:\Program Files\Apollo\sunshine.exe`
	if _, err := os.Stat(exe); err != nil {
		t.Skip("Apollo not installed locally")
	}
	hostDir := t.TempDir()
	hp := NewHostProcess(exe, "apollo", hostDir, HostConfigOptions{
		BasePort:  48350,
		AdminUser: "warplink",
		AdminPass: "livetestpass123",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	defer hp.Stop()

	if err := hp.Start(ctx); err != nil {
		t.Fatalf("live Apollo Start failed: %v", err)
	}
	clients, err := hp.API().ListClients(ctx)
	if err != nil {
		t.Fatalf("live Apollo ListClients failed: %v", err)
	}
	t.Logf("live Apollo 0.4.6 OK on port 48350! paired_clients=%d", len(clients))
}

func TestApolloVirtualDisplayStrictBooleanJSON(t *testing.T) {
	var rawBody []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			http.SetCookie(w, &http.Cookie{Name: "auth", Value: "tok", Path: "/"})
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case "/api/clients/update":
			buf := new(strings.Builder)
			var tmp [4096]byte
			n, _ := r.Body.Read(tmp[:])
			buf.Write(tmp[:n])
			rawBody = []byte(buf.String())
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	parsed, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(parsed.Port())
	cli := NewApolloClient(port-1, "warplink", "pw")

	ok, err := cli.SetClientVirtualDisplay(context.Background(), PairedClient{
		UUID: "uuid-vd",
		Name: "Friend",
		Perm: FlexUint32(ApolloPermView | ApolloPermLaunch),
	}, true)
	if err != nil || !ok {
		t.Fatalf("SetClientVirtualDisplay failed: ok=%v err=%v", ok, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawBody, &decoded); err != nil {
		t.Fatalf("invalid json sent: %s", string(rawBody))
	}
	val, exists := decoded["always_use_virtual_display"]
	if !exists {
		t.Fatalf("missing always_use_virtual_display in %s", string(rawBody))
	}
	b, isBool := val.(bool)
	if !isBool || !b {
		t.Fatalf("expected strict JSON boolean true, got %T (%v)", val, val)
	}
}

func TestGenerateSunshineConfigMultiDisplayOutputName(t *testing.T) {
	conf := GenerateSunshineConfig(HostConfigOptions{
		BasePort:     48250,
		HostDir:      `C:\WarpLink\host_d1`,
		OutputName:   `\\.\DISPLAY2`,
		InstanceName: "WarpLink Display 2",
	})
	for _, want := range []string{
		"port = 48250",
		`output_name = \\.\DISPLAY2`,
		"sunshine_name = WarpLink Display 2",
	} {
		if !strings.Contains(conf, want) {
			t.Fatalf("config missing %q:\n%s", want, conf)
		}
	}

	// Ensure VirtualCursor alone NEVER enables real mouse input in Apollo.
	vcMask := ApolloPermMaskForGuest(protocol.GuestPermissions{
		Gamepad:       true,
		Keyboard:      false,
		Mouse:         false,
		VirtualCursor: true,
	})
	if vcMask&ApolloPermInputMouse != 0 || vcMask&ApolloPermInputTouch != 0 || vcMask&ApolloPermInputPen != 0 {
		t.Fatalf("virtual cursor leaked real mouse bits: %#x", vcMask)
	}
	if vcMask&ApolloPermInputController == 0 {
		t.Fatalf("expected gamepad bit set: %#x", vcMask)
	}
}

func TestListDisplaysGeometry(t *testing.T) {
	ds := ListDisplays()
	if len(ds) == 0 {
		t.Skip("no displays attached")
	}
	d := ds[0]
	if d.Width <= 0 || d.Height <= 0 || d.ID == "" {
		t.Fatalf("invalid display geometry: %+v", d)
	}
	if _, _, vw, vh := VirtualDesktopBounds(); vw <= 0 || vh <= 0 {
		t.Fatalf("invalid virtual desktop bounds: w=%d h=%d", vw, vh)
	}
	t.Logf("Display 0: id=%s name=%q gpu=%q %dx%d@%dHz pos=(%d,%d)", d.ID, d.Name, d.GPU, d.Width, d.Height, d.RefreshHz, d.PosX, d.PosY)
}

func TestMoonlightMultiStreamArgsAndAbsoluteMouse(t *testing.T) {
	args := BuildStreamArgs(StreamOptions{
		HostAddr:            "127.0.0.3",
		BasePort:            48250,
		AppName:             "Desktop",
		ForceAbsoluteMouse:  true,
		DisplayModeOverride: "windowed",
		Preset: auth.StreamPreset{
			Resolution:    "1920x1080",
			FPS:           60,
			DisplayMode:   "borderless",
			AbsoluteMouse: false,
		},
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{"--absolute-mouse", "--display-mode windowed", "127.0.0.3:48250 Desktop"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args: %s", want, joined)
		}
	}
}

func TestHostConfigEnforcesNoTrayAndJobObject(t *testing.T) {
	conf := GenerateSunshineConfig(HostConfigOptions{
		BasePort: 48200,
		HostDir:  `C:\WarpLink\host`,
	})
	for _, want := range []string{
		"system_tray = disabled",
		"enable_discovery = disabled",
		"upnp = disabled",
		"install_steam_audio_drivers = disabled",
		"keep_sink_default = disabled",
	} {
		if !strings.Contains(conf, want) {
			t.Fatalf("expected %q in generated sunshine.conf:\n%s", want, conf)
		}
	}
	// Smoke test Job Object creation/close (no-op on non-Windows).
	CloseProcessJob()
	if err := AssignPIDToJob(0); err != nil {
		t.Fatalf("AssignPIDToJob(0) failed: %v", err)
	}
}
