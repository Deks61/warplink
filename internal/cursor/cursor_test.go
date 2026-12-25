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
