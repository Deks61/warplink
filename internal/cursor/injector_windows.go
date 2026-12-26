//go:build windows

package cursor

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	inputMouse = 0

	mouseEventFMove        = 0x0001
	mouseEventFLeftDown    = 0x0002
	mouseEventFLeftUp      = 0x0004
	mouseEventFRightDown   = 0x0008
	mouseEventFRightUp     = 0x0010
	mouseEventFMiddleDown  = 0x0020
	mouseEventFMiddleUp    = 0x0040
	mouseEventFXDown       = 0x0080
	mouseEventFXUp         = 0x0100
	mouseEventFWheel       = 0x0800
	mouseEventFHWheel      = 0x1000
	mouseEventFVirtualDesk = 0x4000
	mouseEventFAbsolute    = 0x8000

	xButton1 = 0x0001
	xButton2 = 0x0002

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	whMouseLL     = 14
	llmhfInjected = 0x01

	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmMouseWheel  = 0x020A
	wmXButtonDown = 0x020B
	wmXButtonUp   = 0x020C
	wmMouseHWheel = 0x020E

	wmQuit = 0x0012

	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	// Unique tag written to MOUSEINPUT.dwExtraInfo so our own hook ignores injected events.
	warpLinkExtraInfo uintptr = 0x574C4352494E4A32
)

var (
	injUser32                       = windows.NewLazySystemDLL("user32.dll")
	injKernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procSendInput                   = injUser32.NewProc("SendInput")
	procGetSystemMetrics            = injUser32.NewProc("GetSystemMetrics")
	procSetWindowsHookExW           = injUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx         = injUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx              = injUser32.NewProc("CallNextHookEx")
	procGetMessageW                 = injUser32.NewProc("GetMessageW")
	procPostThreadMessageW          = injUser32.NewProc("PostThreadMessageW")
	procSetProcessDpiAwarenessCtx   = injUser32.NewProc("SetProcessDpiAwarenessContext")
	procGetCurrentThreadId          = injKernel32.NewProc("GetCurrentThreadId")
)

type winMouseInput struct {
	DX          int32
	DY          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// winInput matches Win32 INPUT on amd64 (40 bytes: 4-byte Type + 4-byte pad + 32-byte MOUSEINPUT).
type winInput struct {
	Type uint32
	_    uint32
	Mi   winMouseInput
}

type winMSLLHookStruct struct {
	Pt          winPoint
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

var (
	dpiOnce             sync.Once
	activeHostInjPtr    atomic.Pointer[InputInjector]
	hostHookMu          sync.Mutex
	hostHookRefCount    int
	hostHookThreadID    uint32
	hostHookReady       chan struct{}
	hostHookDone        chan struct{}
	hostButtonsSnapshot atomic.Uint32
	hostHookCallback    = syscall.NewCallback(hostMouseLLProc)
)

func ensurePerMonitorV2DPI() {
	dpiOnce.Do(func() {
		if procSetProcessDpiAwarenessCtx.Find() == nil {
			procSetProcessDpiAwarenessCtx.Call(dpiAwarenessContextPerMonitorAwareV2)
		}
	})
}

func hostMouseLLProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && lParam != 0 {
		info := (*winMSLLHookStruct)(unsafe.Pointer(lParam))
		if info.Flags&llmhfInjected == 0 && info.DwExtraInfo != warpLinkExtraInfo {
			inj := activeHostInjPtr.Load()
			if inj != nil {
				mask := uint8(hostButtonsSnapshot.Load())
				isClickOrMove := false
				switch uint32(wParam) {
				case wmMouseMove:
					isClickOrMove = true
				case wmLButtonDown:
					mask |= MaskLeft
					isClickOrMove = true
				case wmLButtonUp:
					mask &^= MaskLeft
				case wmRButtonDown:
					mask |= MaskRight
					isClickOrMove = true
				case wmRButtonUp:
					mask &^= MaskRight
				case wmMButtonDown:
					mask |= MaskMiddle
					isClickOrMove = true
				case wmMButtonUp:
					mask &^= MaskMiddle
				case wmXButtonDown:
					if (info.MouseData >> 16) == xButton1 {
						mask |= MaskX1
					} else {
						mask |= MaskX2
					}
					isClickOrMove = true
				case wmXButtonUp:
					if (info.MouseData >> 16) == xButton1 {
						mask &^= MaskX1
					} else {
						mask &^= MaskX2
					}
				case wmMouseWheel, wmMouseHWheel:
					isClickOrMove = true
				}
				hostButtonsSnapshot.Store(uint32(mask))
				// Fast non-blocking notification (only acquires short mutex inside NotifyHostInput).
				// To guarantee WH_MOUSE_LL never stalls even momentarily under contention,
				// push to a non-blocking channel processed by the watchdog goroutine.
				select {
				case hostHookEvents <- hostHookEvent{mask: mask, active: isClickOrMove}:
				default:
				}
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

type hostHookEvent struct {
	mask   uint8
	active bool
}

var hostHookEvents = make(chan hostHookEvent, 256)

func startHostPriorityHook(inj *InputInjector) {
	activeHostInjPtr.Store(inj)
	hostHookMu.Lock()
	hostHookRefCount++
	if hostHookRefCount == 1 {
		hostButtonsSnapshot.Store(0)
		hostHookReady = make(chan struct{})
		hostHookDone = make(chan struct{})
		ready := hostHookReady
		done := hostHookDone
		go func() {
			defer close(done)
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			tid, _, _ := procGetCurrentThreadId.Call()
			hostHookThreadID = uint32(tid)
			hook, _, _ := procSetWindowsHookExW.Call(whMouseLL, hostHookCallback, 0, 0)
			close(ready)
			if hook == 0 {
				return
			}
			defer procUnhookWindowsHookEx.Call(hook)

			var msg winMsg
			for {
				r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
				if int32(r) <= 0 {
					break
				}
			}
		}()
		<-ready
	}
	hostHookMu.Unlock()

	inj.wg.Add(1)
	go func() {
		defer inj.wg.Done()
		for {
			select {
			case <-inj.stopCh:
				return
			case ev := <-hostHookEvents:
				inj.NotifyHostInput(ev.mask, ev.active)
			}
		}
	}()
}

func stopHostPriorityHook(inj *InputInjector) {
	if activeHostInjPtr.Load() == inj {
		activeHostInjPtr.Store(nil)
	}
	hostHookMu.Lock()
	if hostHookRefCount > 0 {
		hostHookRefCount--
		if hostHookRefCount == 0 && hostHookThreadID != 0 {
			tid := hostHookThreadID
			done := hostHookDone
			hostHookThreadID = 0
			procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
			hostHookMu.Unlock()
			if done != nil {
				<-done
			}
			return
		}
	}
	hostHookMu.Unlock()
}

type win32InjectorBackend struct{}

func (w win32InjectorBackend) GetCursorPos() (int, int, bool) {
	var pt winPoint
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return int(pt.X), int(pt.Y), r != 0
}

func (w win32InjectorBackend) VirtualScreen() (int, int, int, int) {
	l, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	t, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	wd, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	ht, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	return int(int32(l)), int(int32(t)), int(int32(wd)), int(int32(ht))
}

func makeMoveInput(dx, dy int32) winInput {
	return winInput{
		Type: inputMouse,
		Mi: winMouseInput{
			DX:          dx,
			DY:          dy,
			DwFlags:     mouseEventFMove | mouseEventFAbsolute | mouseEventFVirtualDesk,
			DwExtraInfo: warpLinkExtraInfo,
		},
	}
}

func buttonFlagsAndData(button uint8, down bool) (uint32, uint32) {
	switch button {
	case BtnLeft:
		if down {
			return mouseEventFLeftDown, 0
		}
		return mouseEventFLeftUp, 0
	case BtnRight:
		if down {
			return mouseEventFRightDown, 0
		}
		return mouseEventFRightUp, 0
	case BtnMiddle:
		if down {
			return mouseEventFMiddleDown, 0
		}
		return mouseEventFMiddleUp, 0
	case BtnX1:
		if down {
			return mouseEventFXDown, xButton1
		}
		return mouseEventFXUp, xButton1
	case BtnX2:
		if down {
			return mouseEventFXDown, xButton2
		}
		return mouseEventFXUp, xButton2
	default:
		return 0, 0
	}
}

func sendWinInputs(inputs []winInput) {
	if len(inputs) == 0 {
		return
	}
	procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
}

func (w win32InjectorBackend) SendMove(absX, absY int) {
	vl, vt, vw, vh := w.VirtualScreen()
	dx, dy := ToSendInputAbsolute(absX, absY, vl, vt, vw, vh)
	sendWinInputs([]winInput{makeMoveInput(dx, dy)})
}

func (w win32InjectorBackend) SendButton(absX, absY int, button uint8, down bool) {
	flags, data := buttonFlagsAndData(button, down)
	if flags == 0 {
		return
	}
	vl, vt, vw, vh := w.VirtualScreen()
	dx, dy := ToSendInputAbsolute(absX, absY, vl, vt, vw, vh)
	inputs := []winInput{
		makeMoveInput(dx, dy),
		{
			Type: inputMouse,
			Mi: winMouseInput{
				DX:          dx,
				DY:          dy,
				MouseData:   data,
				DwFlags:     flags | mouseEventFAbsolute | mouseEventFVirtualDesk,
				DwExtraInfo: warpLinkExtraInfo,
			},
		},
	}
	sendWinInputs(inputs)
}

func (w win32InjectorBackend) SendClickOrWheel(absX, absY, savedX, savedY int, eventType, button uint8, wheelDelta int16) {
	vl, vt, vw, vh := w.VirtualScreen()
	gx, gy := ToSendInputAbsolute(absX, absY, vl, vt, vw, vh)
	sx, sy := ToSendInputAbsolute(savedX, savedY, vl, vt, vw, vh)

	var action winInput
	switch eventType {
	case EventWheelV:
		action = winInput{
			Type: inputMouse,
			Mi: winMouseInput{
				MouseData:   uint32(int32(wheelDelta)),
				DwFlags:     mouseEventFWheel,
				DwExtraInfo: warpLinkExtraInfo,
			},
		}
	case EventWheelH:
		action = winInput{
			Type: inputMouse,
			Mi: winMouseInput{
				MouseData:   uint32(int32(wheelDelta)),
				DwFlags:     mouseEventFHWheel,
				DwExtraInfo: warpLinkExtraInfo,
			},
		}
	case EventButtonUp:
		flags, data := buttonFlagsAndData(button, false)
		if flags == 0 {
			return
		}
		action = winInput{
			Type: inputMouse,
			Mi: winMouseInput{
				DX:          gx,
				DY:          gy,
				MouseData:   data,
				DwFlags:     flags | mouseEventFAbsolute | mouseEventFVirtualDesk,
				DwExtraInfo: warpLinkExtraInfo,
			},
		}
	default:
		return
	}

	inputs := []winInput{
		makeMoveInput(gx, gy),
		action,
	}
	if absX != savedX || absY != savedY {
		inputs = append(inputs, makeMoveInput(sx, sy))
	}
	sendWinInputs(inputs)
}

// NewInputInjector creates a live Win32 dual-cursor InputInjector with PerMonitorV2 DPI
// awareness and a WH_MOUSE_LL host-priority arbiter.
func NewInputInjector() *InputInjector {
	ensurePerMonitorV2DPI()
	inj := newInputInjectorWithBackend(win32InjectorBackend{}, nil)
	inj.startWatchdog()
	startHostPriorityHook(inj)
	return inj
}

func (i *InputInjector) Close() {
	if i == nil {
		return
	}
	i.ReleaseAll()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	i.closed = true
	close(i.stopCh)
	i.mu.Unlock()
	stopHostPriorityHook(i)
	i.wg.Wait()
}
