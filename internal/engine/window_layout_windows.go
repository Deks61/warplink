//go:build windows

package engine

import (
	"context"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wlUser32                     = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = wlUser32.NewProc("EnumWindows")
	procIsWindowVisible          = wlUser32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = wlUser32.NewProc("GetWindowThreadProcessId")
	procSetWindowPosWL           = wlUser32.NewProc("SetWindowPos")
	procGetWindowRectWL          = wlUser32.NewProc("GetWindowRect")
)

const (
	swpNoZOrderWL   = 0x0004
	swpNoActivateWL = 0x0010
	swpShowWindowWL = 0x0040
)

type wlRect struct {
	Left, Top, Right, Bottom int32
}

// FindMainWindowByPID finds the largest visible top-level window belonging to pid.
func FindMainWindowByPID(pid int) uintptr {
	if pid <= 0 {
		return 0
	}
	var bestHWND uintptr
	var bestArea int64

	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var wp uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
		if int(wp) != pid {
			return 1
		}
		var rc wlRect
		if r, _, _ := procGetWindowRectWL.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r == 0 {
			return 1
		}
		w := int64(rc.Right - rc.Left)
		h := int64(rc.Bottom - rc.Top)
		if w < 160 || h < 120 {
			return 1
		}
		if w*h > bestArea {
			bestArea = w * h
			bestHWND = hwnd
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return bestHWND
}

// PlaceMoonlightWindow waits for pid's visible Moonlight window (up to 8s) and lays it out
// across guest monitors (or side-by-side on a single monitor when totalStreams > 1).
func PlaceMoonlightWindow(ctx context.Context, pid int, streamIdx int, totalStreams int, guestDisplays []DisplayInfo) (uintptr, bool) {
	deadline := time.Now().Add(8 * time.Second)
	var hwnd uintptr
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return 0, false
		}
		hwnd = FindMainWindowByPID(pid)
		if hwnd != 0 {
			break
		}
		select {
		case <-ctx.Done():
			return 0, false
		case <-time.After(150 * time.Millisecond):
		}
	}
	if hwnd == 0 {
		return 0, false
	}

	if totalStreams > 1 {
		var x, y, w, h int
		if len(guestDisplays) >= 2 && streamIdx < len(guestDisplays) {
			d := guestDisplays[streamIdx]
			x, y, w, h = d.PosX, d.PosY, d.Width, d.Height
		} else {
			base := DisplayInfo{PosX: 0, PosY: 0, Width: 1920, Height: 1080}
			if len(guestDisplays) > 0 {
				base = guestDisplays[0]
				for _, d := range guestDisplays {
					if d.Primary {
						base = d
						break
					}
				}
			}
			cols := totalStreams
			if cols > 2 {
				cols = 2
			}
			cellW := base.Width / cols
			col := streamIdx % cols
			x = base.PosX + col*cellW
			y = base.PosY + 40
			w = cellW
			h = base.Height - 80
			if h < 480 {
				h = base.Height
			}
		}
		if w > 0 && h > 0 {
			procSetWindowPosWL.Call(
				hwnd, 0,
				uintptr(int32(x)), uintptr(int32(y)),
				uintptr(int32(w)), uintptr(int32(h)),
				swpNoZOrderWL|swpNoActivateWL|swpShowWindowWL,
			)
		}
	}
	return hwnd, true
}
