//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	swRestore = 9
)

var (
	siUser32                = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW         = siUser32.NewProc("FindWindowW")
	procShowWindow          = siUser32.NewProc("ShowWindow")
	procSetForegroundWindow = siUser32.NewProc("SetForegroundWindow")
)

var singleInstanceMutex windows.Handle

// acquireSingleInstance creates a per-user named mutex so double-launching WarpLink
// restores the existing window instead of spawning duplicate tray icons and processes.
func acquireSingleInstance() bool {
	name, err := windows.UTF16PtrFromString(`Local\WarpLinkDesktopSingleInstance`)
	if err != nil {
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		focusExistingWarpLinkWindow()
		return false
	}
	if err != nil {
		return true
	}
	singleInstanceMutex = h
	return true
}

func releaseSingleInstance() {
	if singleInstanceMutex != 0 {
		_ = windows.CloseHandle(singleInstanceMutex)
		singleInstanceMutex = 0
	}
}

func focusExistingWarpLinkWindow() {
	title, err := windows.UTF16PtrFromString("WarpLink")
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd != 0 {
		procShowWindow.Call(hwnd, swRestore)
		procSetForegroundWindow.Call(hwnd)
	}
}
