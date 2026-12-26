package cursor

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/local/warplink/internal/engine"
)

func TestCursorPacketCodecAndSequence(t *testing.T) {
	in := Packet{
		Version:     ProtoVersion,
		DisplayIdx:  2,
		Flags:       FlagVisible | FlagClickPulse | FlagDrawing,
		Seq:         42,
		NX:          0.375,
		NY:          0.8125,
		TimestampMs: 1234567,
	}
	raw := EncodePacket(in)
	out, err := DecodePacket(raw[:])
	if err != nil {
		t.Fatalf("DecodePacket failed: %v", err)
	}
	if out != in {
		t.Fatalf("roundtrip mismatch: got %+v want %+v", out, in)
	}

	// Bad magic / length must fail.
	bad := raw
	bad[0] = 'X'
	if _, err := DecodePacket(bad[:]); err == nil {
		t.Fatal("expected error for invalid magic")
	}
	if _, err := DecodePacket(raw[:10]); err == nil {
		t.Fatal("expected error for short packet")
	}

	var st SeqTracker
	if !st.Accept(10) || !st.Accept(11) {
		t.Fatal("expected monotonic sequence to be accepted")
	}
	if st.Accept(11) || st.Accept(9) {
		t.Fatal("expected duplicate/older sequence to be rejected")
	}
	if !st.Accept(12) {
		t.Fatal("expected newer sequence to be accepted")
	}
}

func TestLetterboxMapping(t *testing.T) {
	// 16:9 inside exact 16:9 client area
	nx, ny, inside := MapClientPointToNormalized(960, 540, 1920, 1080, 1920, 1080)
	if !inside || math.Abs(float64(nx-0.5)) > 0.001 || math.Abs(float64(ny-0.5)) > 0.001 {
		t.Fatalf("16:9 exact failed: nx=%v ny=%v inside=%v", nx, ny, inside)
	}

	// 16:9 stream inside 21:9 ultrawide window (pillarbox) -> drawn area width = 1080 * 16/9 = 1920, drawX = (2560-1920)/2 = 320
	if _, _, in := MapClientPointToNormalized(100, 540, 2560, 1080, 1920, 1080); in {
		t.Fatal("expected left pillarbox bar to be outside video area")
	}
	nx, ny, inside = MapClientPointToNormalized(320, 0, 2560, 1080, 1920, 1080)
	if !inside || math.Abs(float64(nx)) > 0.001 || math.Abs(float64(ny)) > 0.001 {
		t.Fatalf("pillarbox origin failed: nx=%v ny=%v inside=%v", nx, ny, inside)
	}

	// 16:9 stream inside 4:3 window (letterbox) -> drawH = 1280 * 9/16 = 720, drawY = (960-720)/2 = 120
	if _, _, in := MapClientPointToNormalized(640, 50, 1280, 960, 1920, 1080); in {
		t.Fatal("expected top letterbox bar to be outside video area")
	}
	nx, ny, inside = MapClientPointToNormalized(640, 480, 1280, 960, 1920, 1080)
	if !inside || math.Abs(float64(nx-0.5)) > 0.001 || math.Abs(float64(ny-0.5)) > 0.001 {
		t.Fatalf("letterbox center failed: nx=%v ny=%v inside=%v", nx, ny, inside)
	}
}

func TestMultiMonitorCoordinateProjection(t *testing.T) {
	leftMon := engine.DisplayInfo{
		ID:     `\\.\DISPLAY2`,
		Index:  1,
		Width:  1920,
		Height: 1080,
		PosX:   -1920,
		PosY:   0,
	}
	ax, ay := ProjectToDesktop(0.5, 0.5, leftMon)
	if ax != -960 || ay != 540 {
		t.Fatalf("negative PosX projection wrong: got (%d,%d), want (-960,540)", ax, ay)
	}
	// Clamping out-of-range coordinates
	ax, ay = ProjectToDesktop(-0.2, 1.5, leftMon)
	if ax != -1920 || ay != 1080 {
		t.Fatalf("clamped projection wrong: got (%d,%d), want (-1920,1080)", ax, ay)
	}
}

func TestOverlayManagerLifecycle(t *testing.T) {
	om := NewOverlayManager()
	displays := []engine.DisplayInfo{
		{ID: `\\.\DISPLAY1`, Index: 0, Primary: true, Width: 1920, Height: 1080, PosX: 0, PosY: 0},
	}

	var wg sync.WaitGroup
	for g := 0; g < 3; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			id := "guest-" + string(rune('A'+idx))
			for i := 1; i <= 10; i++ {
				flags := FlagVisible
				if i == 3 {
					flags |= FlagClickPulse
				}
				if i >= 5 && i <= 8 {
					flags |= FlagDrawing
				}
				om.UpdateGuest(id, "MEGATRON", GuestColorForIndex(idx), Packet{
					Version:    ProtoVersion,
					DisplayIdx: 0,
					Flags:      flags,
					Seq:        uint32(i),
					NX:         float32(i) * 0.08,
					NY:         float32(i) * 0.05,
				}, displays)
				time.Sleep(5 * time.Millisecond)
			}
			om.RemoveGuest(id)
		}(g)
	}
	wg.Wait()
	time.Sleep(40 * time.Millisecond)
	om.Close()
}

func TestPacketV2CodecButtonsAndWheel(t *testing.T) {
	in := Packet{
		Version:     ProtoVersion,
		DisplayIdx:  1,
		Flags:       FlagVisible | FlagInteractive | FlagClickPulse,
		EventType:   EventWheelV,
		Seq:         77,
		NX:          0.25,
		NY:          0.75,
		TimestampMs: 987654,
		Button:      BtnRight,
		ButtonsMask: MaskLeft | MaskRight,
		WheelDelta:  -120,
		EventID:     1337,
	}
	raw := EncodePacket(in)
	if len(raw) != PacketSizeV2 {
		t.Fatalf("expected 32-byte v2 packet, got %d", len(raw))
	}
	out, err := DecodePacket(raw[:])
	if err != nil {
		t.Fatalf("DecodePacket v2 failed: %v", err)
	}
	if out != in {
		t.Fatalf("v2 roundtrip mismatch: got %+v want %+v", out, in)
	}

	// Backwards compatibility with legacy 24-byte V1 packets.
	v1 := raw[:PacketSizeV1]
	v1[4] = ProtoVersion1
	v1[7] = 0
	outV1, err := DecodePacket(v1)
	if err != nil {
		t.Fatalf("DecodePacket v1 failed: %v", err)
	}
	if outV1.Version != ProtoVersion1 || outV1.NX != in.NX || outV1.NY != in.NY || outV1.Seq != in.Seq {
		t.Fatalf("unexpected v1 decode: %+v", outV1)
	}
}

func TestToSendInputAbsoluteMultiMonitor(t *testing.T) {
	// Dual 1920x1080 monitors where left monitor starts at x=-1920.
	dx, dy := ToSendInputAbsolute(-1920, 0, -1920, 0, 3840, 1080)
	if dx != 8 || dy != 30 {
		t.Fatalf("left-top center-bias mismatch: got (%d,%d)", dx, dy)
	}
	// Right-bottom corner clamps cleanly to 65535.
	dx, dy = ToSendInputAbsolute(1919, 1079, -1920, 0, 3840, 1080)
	if dx < 65500 || dx > 65535 || dy < 65450 || dy > 65535 {
		t.Fatalf("right-bottom out of expected range: got (%d,%d)", dx, dy)
	}
	// Out-of-bounds clamp.
	dx, dy = ToSendInputAbsolute(-5000, 9999, -1920, 0, 3840, 1080)
	if dx != 0 || dy != 65535 {
		t.Fatalf("clamp mismatch: got (%d,%d), want (0,65535)", dx, dy)
	}
}

type fakeInjectorBackend struct {
	hostX, hostY int
	calls        []string
	lastWheel    int16
	lastSaved    [2]int
}

func (f *fakeInjectorBackend) GetCursorPos() (int, int, bool)          { return f.hostX, f.hostY, true }
func (f *fakeInjectorBackend) VirtualScreen() (int, int, int, int)     { return 0, 0, 1920, 1080 }
func (f *fakeInjectorBackend) SendMove(x, y int)                       { f.calls = append(f.calls, "move") }
func (f *fakeInjectorBackend) SendButton(x, y int, btn uint8, down bool) {
	if down {
		f.calls = append(f.calls, "down")
	} else {
		f.calls = append(f.calls, "up")
	}
}
func (f *fakeInjectorBackend) SendClickOrWheel(ax, ay, sx, sy int, evType, btn uint8, wheel int16) {
	f.calls = append(f.calls, "wheel")
	f.lastWheel = wheel
	f.lastSaved = [2]int{sx, sy}
}

func TestInjectorArbitrationAndDragLock(t *testing.T) {
	now := time.Now()
	fb := &fakeInjectorBackend{hostX: 100, hostY: 200}
	inj := newInputInjectorWithBackend(fb, func() time.Time { return now })

	// 1. Plain hover must NOT touch OS cursor.
	inj.HandlePacket(1, 500, 600, Packet{EventType: EventMove})
	if len(fb.calls) != 0 {
		t.Fatalf("hover must not inject OS input, got %v", fb.calls)
	}

	// 2. Duplicate EventID on wheel must execute exactly once and preserve saved host position.
	wPkt := Packet{EventType: EventWheelV, WheelDelta: -120, EventID: 10}
	inj.HandlePacket(1, 700, 400, wPkt)
	inj.HandlePacket(1, 700, 400, wPkt)
	if len(fb.calls) != 1 || fb.calls[0] != "wheel" || fb.lastWheel != -120 || fb.lastSaved != [2]int{100, 200} {
		t.Fatalf("wheel dedup/restore mismatch: calls=%v wheel=%d saved=%v", fb.calls, fb.lastWheel, fb.lastSaved)
	}

	// 3. Smart drag lock: hold LMB -> move -> move with ButtonsMask==0 recovers UP and restores host cursor.
	fb.calls = nil
	inj.HandlePacket(1, 300, 300, Packet{EventType: EventButtonDown, Button: BtnLeft, ButtonsMask: MaskLeft, EventID: 11})
	inj.HandlePacket(1, 350, 320, Packet{EventType: EventMove, ButtonsMask: MaskLeft})
	inj.HandlePacket(1, 360, 330, Packet{EventType: EventMove, ButtonsMask: 0})
	if len(fb.calls) != 4 || fb.calls[0] != "down" || fb.calls[1] != "move" || fb.calls[2] != "up" || fb.calls[3] != "move" {
		t.Fatalf("drag lock sequence mismatch: %v", fb.calls)
	}

	// 4. Host priority: real hardware mouse input pauses guest injection for 150ms.
	fb.calls = nil
	inj.NotifyHostInput(0, true)
	inj.HandlePacket(1, 400, 400, Packet{EventType: EventButtonDown, Button: BtnLeft, ButtonsMask: MaskLeft, EventID: 12})
	if len(fb.calls) != 0 {
		t.Fatalf("expected guest suppressed during host priority cooldown, got %v", fb.calls)
	}
	now = now.Add(200 * time.Millisecond)
	inj.HandlePacket(1, 400, 400, Packet{EventType: EventButtonDown, Button: BtnLeft, ButtonsMask: MaskLeft, EventID: 13})
	if len(fb.calls) != 1 || fb.calls[0] != "down" {
		t.Fatalf("expected guest allowed after cooldown, got %v", fb.calls)
	}
	inj.ReleaseSession(1)
	if len(fb.calls) != 3 || fb.calls[1] != "up" || fb.calls[2] != "move" {
		t.Fatalf("expected ReleaseSession to release button and restore cursor, got %v", fb.calls)
	}
}
