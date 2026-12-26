//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const wmMouseMove = 0x0200

type rect struct {
	Left, Top, Right, Bottom int32
}

var (
	tcUser32          = windows.NewLazySystemDLL("user32.dll")
	procFindWindowExW = tcUser32.NewProc("FindWindowExW")
	procGetClientRect = tcUser32.NewProc("GetClientRect")
	procSendMessageW  = tcUser32.NewProc("SendMessageW")
)

func findWindowEx(parent, after uintptr, className string) uintptr {
	cls, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowExW.Call(parent, after, uintptr(unsafe.Pointer(cls)), 0)
	return h
}

// sweepGhostTrayIcons sends a gentle WM_MOUSEMOVE sweep over classic Win10 ToolbarWindow32
// notification areas so Explorer prunes dead icons. On Windows 11 22H2+ (XAML taskbar),
// SysPager->ToolbarWindow32 is empty/absent so this safely becomes a no-op.
func sweepGhostTrayIcons() {
	sweep := func(hwnd uintptr) {
		if hwnd == 0 {
			return
		}
		var rc rect
		if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r == 0 {
			return
		}
		for y := rc.Top; y < rc.Bottom; y += 8 {
			for x := rc.Left; x < rc.Right; x += 8 {
				lparam := uintptr(uint16(x)) | (uintptr(uint16(y)) << 16)
				procSendMessageW.Call(hwnd, wmMouseMove, 0, lparam)
			}
		}
	}

	if tray := findWindowEx(0, 0, "Shell_TrayWnd"); tray != 0 {
		if notify := findWindowEx(tray, 0, "TrayNotifyWnd"); notify != 0 {
			if pager := findWindowEx(notify, 0, "SysPager"); pager != 0 {
				sweep(findWindowEx(pager, 0, "ToolbarWindow32"))
			}
		}
	}
	if ov := findWindowEx(0, 0, "NotifyIconOverflowWindow"); ov != 0 {
		sweep(findWindowEx(ov, 0, "ToolbarWindow32"))
	}
}
