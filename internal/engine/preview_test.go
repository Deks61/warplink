package engine

import (
	"runtime"
	"testing"
)

func TestCapturePreviewJPEGAndGPU(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only GDI preview test")
	}
	gpu, res := PrimaryGPUAndMode()
	t.Logf("Primary display: gpu=%q res=%q", gpu, res)

	data, err := CaptureScreenPreviewJPEG(480, 270)
	if err != nil {
		t.Skipf("headless/locked desktop session without GDI screen: %v", err)
	}
	if len(data) < 512 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatalf("expected valid JPEG magic FF D8 (>512B), got len=%d magic=%x", len(data), data[:min(4, len(data))])
	}
}
