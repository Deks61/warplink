//go:build windows

package cursor

import (
	"testing"
	"unsafe"
)

func TestWinInputStructSize(t *testing.T) {
	if sz := unsafe.Sizeof(winInput{}); sz != 40 {
		t.Fatalf("winInput size mismatch on amd64: got %d want 40", sz)
	}
}
