//go:build windows

package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ovUser32            = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW     = ovUser32.NewProc("FindWindowW")
	procGetWindowLongW  = ovUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongW  = ovUser32.NewProc("SetWindowLongPtrW")
	procSetWindowPos    = ovUser32.NewProc("SetWindowPos")
)

const (
	gwlExStyle       = ^uintptr(19) // -20 (GWL_EXSTYLE)
	wsExLayered      = 0x00080000
	wsExTransparent  = 0x00000020
	wsExTopMost      = 0x00000008
	wsExNoActivate   = 0x08000000
	wsExToolWindow   = 0x00000080
	hwndTopMost      = ^uintptr(0) // -1
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
)

// ApplyOverlayClickThrough sets Win32 extended window styles on the Wails HUD overlay
// window so mouse clicks pass straight through to games when interactive is false.
func ApplyOverlayClickThrough(windowTitle string, interactive bool) bool {
	titlePtr, err := windows.UTF16PtrFromString(windowTitle)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(titlePtr)))
	if hwnd == 0 {
		return false
	}
	exStyle, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyle)
	exStyle |= wsExLayered | wsExTopMost | wsExToolWindow
	if interactive {
		exStyle &^= wsExTransparent | wsExNoActivate
	} else {
		exStyle |= wsExTransparent | wsExNoActivate
	}
	procSetWindowLongW.Call(hwnd, gwlExStyle, exStyle)
	procSetWindowPos.Call(hwnd, hwndTopMost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
	return true
}
