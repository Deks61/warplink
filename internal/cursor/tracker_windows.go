//go:build windows

package cursor

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type TrackedWindow struct {
	PID        int
	HWND       uintptr
	DisplayIdx uint8
	StreamW    int
	StreamH    int
}

var (
	trkUser32                    = windows.NewLazySystemDLL("user32.dll")
	procGetCursorPos             = trkUser32.NewProc("GetCursorPos")
	procWindowFromPoint          = trkUser32.NewProc("WindowFromPoint")
	procGetAncestor              = trkUser32.NewProc("GetAncestor")
	procGetWindowThreadProcessId = trkUser32.NewProc("GetWindowThreadProcessId")
	procScreenToClient           = trkUser32.NewProc("ScreenToClient")
	procGetClientRect            = trkUser32.NewProc("GetClientRect")
	procGetAsyncKeyState         = trkUser32.NewProc("GetAsyncKeyState")
)

const (
	gaRoot    = 2
	vkLButton = 0x01
)

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type rawMouseEvent struct {
	msg       uint32
	x         int32
	y         int32
	mouseData uint32
	tsMs      uint32
}

var (
	trackerHookActive atomic.Bool
	trackerHookCh     = make(chan rawMouseEvent, 256)
	trackerHookMu     sync.Mutex
	trackerHookRefCnt int
	trackerHookTID    uint32
	trackerHookReady  chan struct{}
	trackerHookDone   chan struct{}
	trackerHookCB     = syscall.NewCallback(trackerMouseLLProc)
)

func trackerMouseLLProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && lParam != 0 && trackerHookActive.Load() {
		info := (*winMSLLHookStruct)(unsafe.Pointer(lParam))
		if info.DwExtraInfo != warpLinkExtraInfo {
			ev := rawMouseEvent{
				msg:       uint32(wParam),
				x:         info.Pt.X,
				y:         info.Pt.Y,
				mouseData: info.MouseData,
				tsMs:      info.Time,
			}
			select {
			case trackerHookCh <- ev:
			default:
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func startTrackerHook() {
	trackerHookMu.Lock()
	defer trackerHookMu.Unlock()
	trackerHookRefCnt++
	if trackerHookRefCnt == 1 {
		trackerHookActive.Store(true)
		trackerHookReady = make(chan struct{})
		trackerHookDone = make(chan struct{})
		ready := trackerHookReady
		done := trackerHookDone
		go func() {
			defer close(done)
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			tid, _, _ := procGetCurrentThreadId.Call()
			trackerHookTID = uint32(tid)
			hook, _, _ := procSetWindowsHookExW.Call(whMouseLL, trackerHookCB, 0, 0)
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
}

func stopTrackerHook() {
	trackerHookMu.Lock()
	if trackerHookRefCnt > 0 {
		trackerHookRefCnt--
		if trackerHookRefCnt == 0 {
			trackerHookActive.Store(false)
			tid := trackerHookTID
			done := trackerHookDone
			trackerHookTID = 0
			if tid != 0 {
				procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
			}
			trackerHookMu.Unlock()
			if done != nil {
				<-done
			}
			return
		}
	}
	trackerHookMu.Unlock()
}

// Tracker captures mouse movement, buttons (LMB/RMB/MMB/X1/X2), and wheel events over
// tracked Moonlight windows via a non-blocking WH_MOUSE_LL hook + 60Hz fallback heartbeat.
type Tracker struct {
	mu          sync.Mutex
	enabled     bool
	interactive bool
	windows     []TrackedWindow
	sendFn      func(Packet)
	stopCh      chan struct{}
	wg          sync.WaitGroup
	started     bool
	closed      bool
}

func NewTracker(sendFn func(Packet)) *Tracker {
	return &Tracker{
		sendFn: sendFn,
		stopCh: make(chan struct{}),
	}
}

func (t *Tracker) Start() {
	t.mu.Lock()
	if t.started || t.closed {
		t.mu.Unlock()
		return
	}
	t.started = true
	t.mu.Unlock()

	ensurePerMonitorV2DPI()
	startTrackerHook()
	t.wg.Add(1)
	go t.loop()
}

func (t *Tracker) SetWindows(ws []TrackedWindow) {
	cp := make([]TrackedWindow, len(ws))
	copy(cp, ws)
	t.mu.Lock()
	t.windows = cp
	t.mu.Unlock()
}

func (t *Tracker) SetEnabled(enabled bool) {
	t.mu.Lock()
	was := t.enabled
	t.enabled = enabled
	fn := t.sendFn
	t.mu.Unlock()

	if was && !enabled && fn != nil {
		fn(Packet{
			Version:     ProtoVersion,
			Flags:       FlagHide,
			TimestampMs: uint32(time.Now().UnixMilli()),
		})
	}
}

func (t *Tracker) SetInteractive(interactive bool) {
	t.mu.Lock()
	t.interactive = interactive
	t.mu.Unlock()
}

func (t *Tracker) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	started := t.started
	close(t.stopCh)
	t.mu.Unlock()
	if started {
		stopTrackerHook()
	}
	t.wg.Wait()
}

func (t *Tracker) matchWindow(pt winPoint, ws []TrackedWindow) (*TrackedWindow, uintptr, float32, float32, bool) {
	packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	hwnd, _, _ := procWindowFromPoint.Call(packed)
	if hwnd == 0 {
		return nil, 0, 0, 0, false
	}
	rootHwnd, _, _ := procGetAncestor.Call(hwnd, gaRoot)
	if rootHwnd == 0 {
		rootHwnd = hwnd
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(rootHwnd, uintptr(unsafe.Pointer(&pid)))

	var matched *TrackedWindow
	for i := range ws {
		if ws[i].HWND != 0 && (ws[i].HWND == rootHwnd || ws[i].HWND == hwnd) {
			matched = &ws[i]
			break
		}
		if ws[i].PID > 0 && uint32(ws[i].PID) == pid {
			matched = &ws[i]
			break
		}
	}
	if matched == nil {
		return nil, 0, 0, 0, false
	}
	targetHwnd := rootHwnd
	if matched.HWND != 0 {
		targetHwnd = matched.HWND
	}
	nx, ny, inside := mapWindowPoint(pt, targetHwnd, matched.StreamW, matched.StreamH)
	if !inside {
		return matched, targetHwnd, 0, 0, false
	}
	return matched, targetHwnd, nx, ny, true
}

func mapWindowPoint(pt winPoint, targetHwnd uintptr, streamW, streamH int) (float32, float32, bool) {
	clientPt := pt
	procScreenToClient.Call(targetHwnd, uintptr(unsafe.Pointer(&clientPt)))
	var rc winRect
	procGetClientRect.Call(targetHwnd, uintptr(unsafe.Pointer(&rc)))
	cw := int(rc.Right - rc.Left)
	ch := int(rc.Bottom - rc.Top)
	return MapClientPointToNormalized(int(clientPt.X), int(clientPt.Y), cw, ch, streamW, streamH)
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (t *Tracker) loop() {
	defer t.wg.Done()
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()

	var (
		seq          uint32
		eventID      uint32
		lastSent     time.Time
		lastMoveSent time.Time
		lastNX       float32
		lastNY       float32
		lastDisp     uint8
		wasInside    bool
		buttonsMask  uint8
		dragHwnd     uintptr
		dragStreamW  int
		dragStreamH  int
		lmbDownAt    time.Time
	)

	sendHide := func(fn func(Packet)) {
		if wasInside && fn != nil {
			seq++
			fn(Packet{
				Version:     ProtoVersion,
				DisplayIdx:  lastDisp,
				Flags:       FlagHide,
				ButtonsMask: 0,
				Seq:         seq,
				TimestampMs: uint32(time.Now().UnixMilli()),
			})
		}
		wasInside = false
		buttonsMask = 0
		dragHwnd = 0
	}

	sendDiscrete := func(fn func(Packet), pkt Packet) {
		eventID++
		seq++
		pkt.Version = ProtoVersion
		pkt.Seq = seq
		pkt.EventID = eventID
		fn(pkt)
		// Send 1 duplicate 4ms later with the same EventID to guard against UDP drop.
		dup := pkt
		go func() {
			time.Sleep(4 * time.Millisecond)
			fn(dup)
		}()
	}

	for {
		select {
		case <-t.stopCh:
			return

		case ev := <-trackerHookCh:
			t.mu.Lock()
			enabled := t.enabled
			interactive := t.interactive
			ws := t.windows
			fn := t.sendFn
			t.mu.Unlock()
			if !enabled || len(ws) == 0 || fn == nil {
				continue
			}

			now := time.Now()
			pt := winPoint{X: ev.x, Y: ev.y}
			baseFlags := FlagVisible
			if interactive {
				baseFlags |= FlagInteractive
			}

			// Decode event type & button.
			var evType uint8
			var btn uint8
			var wheelDelta int16
			switch ev.msg {
			case wmMouseMove:
				evType = EventMove
			case wmLButtonDown:
				evType, btn = EventButtonDown, BtnLeft
			case wmLButtonUp:
				evType, btn = EventButtonUp, BtnLeft
			case wmRButtonDown:
				evType, btn = EventButtonDown, BtnRight
			case wmRButtonUp:
				evType, btn = EventButtonUp, BtnRight
			case wmMButtonDown:
				evType, btn = EventButtonDown, BtnMiddle
			case wmMButtonUp:
				evType, btn = EventButtonUp, BtnMiddle
			case wmXButtonDown:
				evType = EventButtonDown
				if (ev.mouseData >> 16) == xButton1 {
					btn = BtnX1
				} else {
					btn = BtnX2
				}
			case wmXButtonUp:
				evType = EventButtonUp
				if (ev.mouseData >> 16) == xButton1 {
					btn = BtnX1
				} else {
					btn = BtnX2
				}
			case wmMouseWheel:
				evType = EventWheelV
				wheelDelta = int16(ev.mouseData >> 16)
			case wmMouseHWheel:
				evType = EventWheelH
				wheelDelta = int16(ev.mouseData >> 16)
			default:
				continue
			}

			// Always honor ButtonUp if we started a drag inside Moonlight, even if cursor left the window.
			if evType == EventButtonUp && buttonsMask&ButtonMaskBit(btn) != 0 {
				nx, ny := lastNX, lastNY
				if dragHwnd != 0 {
					clientPt := pt
					procScreenToClient.Call(dragHwnd, uintptr(unsafe.Pointer(&clientPt)))
					var rc winRect
					procGetClientRect.Call(dragHwnd, uintptr(unsafe.Pointer(&rc)))
					cw := int(rc.Right - rc.Left)
					ch := int(rc.Bottom - rc.Top)
					if mx, my, ok := MapClientPointToNormalized(int(clientPt.X), int(clientPt.Y), cw, ch, dragStreamW, dragStreamH); ok {
						nx, ny = mx, my
					} else if cw > 0 && ch > 0 {
						nx = clamp01(float32(clientPt.X) / float32(cw))
						ny = clamp01(float32(clientPt.Y) / float32(ch))
					}
				}
				buttonsMask &^= ButtonMaskBit(btn)
				if buttonsMask == 0 {
					dragHwnd = 0
				}
				if interactive {
					sendDiscrete(fn, Packet{
						DisplayIdx:  lastDisp,
						Flags:       baseFlags,
						EventType:   EventButtonUp,
						NX:          nx,
						NY:          ny,
						TimestampMs: uint32(now.UnixMilli()),
						Button:      btn,
						ButtonsMask: buttonsMask,
					})
					lastSent = now
				}
				continue
			}

			matched, targetHwnd, nx, ny, inside := t.matchWindow(pt, ws)
			if !inside {
				// If dragging inside Moonlight and cursor briefly leaves client rect, clamp and keep moving.
				if interactive && buttonsMask != 0 && dragHwnd != 0 && evType == EventMove {
					if now.Sub(lastMoveSent) >= 16*time.Millisecond {
						clientPt := pt
						procScreenToClient.Call(dragHwnd, uintptr(unsafe.Pointer(&clientPt)))
						var rc winRect
						procGetClientRect.Call(dragHwnd, uintptr(unsafe.Pointer(&rc)))
						cw := int(rc.Right - rc.Left)
						ch := int(rc.Bottom - rc.Top)
						if cw > 0 && ch > 0 {
							nx = clamp01(float32(clientPt.X) / float32(cw))
							ny = clamp01(float32(clientPt.Y) / float32(ch))
							seq++
							fn(Packet{
								Version:     ProtoVersion,
								DisplayIdx:  lastDisp,
								Flags:       baseFlags,
								EventType:   EventMove,
								Seq:         seq,
								NX:          nx,
								NY:          ny,
								TimestampMs: uint32(now.UnixMilli()),
								ButtonsMask: buttonsMask,
							})
							lastNX, lastNY = nx, ny
							lastMoveSent, lastSent = now, now
						}
					}
				}
				continue
			}

			switch evType {
			case EventButtonDown:
				if btn == BtnLeft {
					lmbDownAt = now
				}
				flags := baseFlags
				if btn == BtnLeft {
					flags |= FlagClickPulse
				}
				if interactive {
					buttonsMask |= ButtonMaskBit(btn)
					dragHwnd = targetHwnd
					dragStreamW = matched.StreamW
					dragStreamH = matched.StreamH
					sendDiscrete(fn, Packet{
						DisplayIdx:  matched.DisplayIdx,
						Flags:       flags,
						EventType:   EventButtonDown,
						NX:          nx,
						NY:          ny,
						TimestampMs: uint32(now.UnixMilli()),
						Button:      btn,
						ButtonsMask: buttonsMask,
					})
				} else if btn == BtnLeft {
					buttonsMask |= MaskLeft
					seq++
					fn(Packet{
						Version:     ProtoVersion,
						DisplayIdx:  matched.DisplayIdx,
						Flags:       flags,
						EventType:   EventMove,
						Seq:         seq,
						NX:          nx,
						NY:          ny,
						TimestampMs: uint32(now.UnixMilli()),
					})
				}
				lastNX, lastNY, lastDisp = nx, ny, matched.DisplayIdx
				lastSent = now
				wasInside = true

			case EventWheelV, EventWheelH:
				if interactive && wheelDelta != 0 {
					sendDiscrete(fn, Packet{
						DisplayIdx:  matched.DisplayIdx,
						Flags:       baseFlags,
						EventType:   evType,
						NX:          nx,
						NY:          ny,
						TimestampMs: uint32(now.UnixMilli()),
						ButtonsMask: buttonsMask,
						WheelDelta:  wheelDelta,
					})
					lastNX, lastNY, lastDisp = nx, ny, matched.DisplayIdx
					lastSent = now
					wasInside = true
				}

			case EventMove:
				if now.Sub(lastMoveSent) < 16*time.Millisecond {
					continue
				}
				moved := !wasInside ||
					matched.DisplayIdx != lastDisp ||
					math.Abs(float64(nx-lastNX)) > 0.0008 ||
					math.Abs(float64(ny-lastNY)) > 0.0008
				if !moved {
					continue
				}
				flags := baseFlags
				if !interactive && (buttonsMask&MaskLeft != 0) && now.Sub(lmbDownAt) >= 180*time.Millisecond {
					flags |= FlagDrawing
				}
				seq++
				fn(Packet{
					Version:     ProtoVersion,
					DisplayIdx:  matched.DisplayIdx,
					Flags:       flags,
					EventType:   EventMove,
					Seq:         seq,
					NX:          nx,
					NY:          ny,
					TimestampMs: uint32(now.UnixMilli()),
					ButtonsMask: buttonsMask,
				})
				lastNX, lastNY, lastDisp = nx, ny, matched.DisplayIdx
				lastMoveSent, lastSent = now, now
				wasInside = true
			}

		case <-ticker.C:
			t.mu.Lock()
			enabled := t.enabled
			interactive := t.interactive
			ws := t.windows
			fn := t.sendFn
			t.mu.Unlock()

			if !enabled || len(ws) == 0 || fn == nil {
				sendHide(fn)
				continue
			}

			var pt winPoint
			if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
				continue
			}
			matched, _, nx, ny, inside := t.matchWindow(pt, ws)
			if !inside {
				if buttonsMask == 0 {
					sendHide(fn)
				}
				continue
			}

			now := time.Now()
			baseFlags := FlagVisible
			if interactive {
				baseFlags |= FlagInteractive
			}
			// Fallback polling for pointer-only mode and heartbeat for active guest cursor.
			if !interactive {
				keyState, _, _ := procGetAsyncKeyState.Call(vkLButton)
				nowLMB := (int16(keyState) & -32768) != 0
				if nowLMB && (buttonsMask&MaskLeft == 0) {
					buttonsMask |= MaskLeft
					lmbDownAt = now
					baseFlags |= FlagClickPulse
				} else if nowLMB && now.Sub(lmbDownAt) >= 180*time.Millisecond {
					baseFlags |= FlagDrawing
				} else if !nowLMB {
					buttonsMask &^= MaskLeft
				}
			}

			moved := !wasInside ||
				matched.DisplayIdx != lastDisp ||
				math.Abs(float64(nx-lastNX)) > 0.0008 ||
				math.Abs(float64(ny-lastNY)) > 0.0008
			urgent := (baseFlags & (FlagClickPulse | FlagDrawing)) != 0
			heartbeat := now.Sub(lastSent) >= 250*time.Millisecond
			if moved || urgent || heartbeat {
				seq++
				fn(Packet{
					Version:     ProtoVersion,
					DisplayIdx:  matched.DisplayIdx,
					Flags:       baseFlags,
					EventType:   EventMove,
					Seq:         seq,
					NX:          nx,
					NY:          ny,
					TimestampMs: uint32(now.UnixMilli()),
					ButtonsMask: buttonsMask,
				})
				lastNX, lastNY, lastDisp = nx, ny, matched.DisplayIdx
				lastSent = now
				wasInside = true
			}
		}
	}
}
