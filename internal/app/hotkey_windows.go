//go:build windows

package app

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	hkUser32               = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey     = hkUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = hkUser32.NewProc("UnregisterHotKey")
	procGetMessageW        = hkUser32.NewProc("GetMessageW")
	procPostThreadMessageW = hkUser32.NewProc("PostThreadMessageW")
	procMessageBeep        = hkUser32.NewProc("MessageBeep")
)

const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modNoRepeat = 0x4000
	wmHotKey    = 0x0312
	wmQuit      = 0x0012

	vkZ   = 0x5A
	vkO   = 0x4F
	vkTab = 0x09

	hotKeyIDPanic   = 1
	hotKeyIDOverlay = 2
)

type winMSG struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

type hotkeyManager struct {
	mu       sync.Mutex
	threadID uint32
	started  bool
}

func beepWarning(critical bool) {
	code := uintptr(0x30) // MB_ICONEXCLAMATION
	if critical {
		code = 0x10 // MB_ICONHAND
	}
	_, _, _ = procMessageBeep.Call(code)
}

func (s *WarpLinkService) startGlobalHotkeys() {
	s.hotkeys.mu.Lock()
	if s.hotkeys.started {
		s.hotkeys.mu.Unlock()
		return
	}
	s.hotkeys.started = true
	s.hotkeys.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid := windows.GetCurrentThreadId()
		s.hotkeys.mu.Lock()
		s.hotkeys.threadID = tid
		s.hotkeys.mu.Unlock()

		// Register Ctrl+Alt+Z panic hotkey.
		ret, _, _ := procRegisterHotKey.Call(0, hotKeyIDPanic, modControl|modAlt|modNoRepeat, vkZ)
		if ret != 0 {
			s.log("info", "Хоткей паники Ctrl+Alt+Z активен")
		}
		defer procUnregisterHotKey.Call(0, hotKeyIDPanic)

		// Register overlay hotkey (default Ctrl+Shift+O, or Shift+Tab if configured).
		ovMod, ovVK := parseOverlayHotkey(s.cfg.OverlayHotkey)
		if r, _, _ := procRegisterHotKey.Call(0, hotKeyIDOverlay, ovMod|modNoRepeat, ovVK); r != 0 {
			defer procUnregisterHotKey.Call(0, hotKeyIDOverlay)
		}

		var msg winMSG
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if msg.Message == wmHotKey {
				switch msg.WParam {
				case hotKeyIDPanic:
					go s.onPanicHotkey()
				case hotKeyIDOverlay:
					go s.onOverlayHotkey()
				}
			}
		}

		s.hotkeys.mu.Lock()
		s.hotkeys.started = false
		s.hotkeys.threadID = 0
		s.hotkeys.mu.Unlock()
	}()
}

func (s *WarpLinkService) stopGlobalHotkeys() {
	s.hotkeys.mu.Lock()
	tid := s.hotkeys.threadID
	s.hotkeys.mu.Unlock()
	if tid != 0 {
		_, _, _ = procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
	}
}

func parseOverlayHotkey(spec string) (uintptr, uintptr) {
	switch spec {
	case "shift+tab", "Shift+Tab":
		return modShift, vkTab
	default:
		return modControl | modShift, vkO
	}
}
