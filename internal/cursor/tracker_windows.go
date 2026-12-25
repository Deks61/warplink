//go:build windows

package cursor

import (
	"math"
	"sync"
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
	trkUser32                     = windows.NewLazySystemDLL("user32.dll")
	procGetCursorPos              = trkUser32.NewProc("GetCursorPos")
	procWindowFromPoint           = trkUser32.NewProc("WindowFromPoint")
	procGetAncestor               = trkUser32.NewProc("GetAncestor")
	procGetWindowThreadProcessId  = trkUser32.NewProc("GetWindowThreadProcessId")
	procScreenToClient            = trkUser32.NewProc("ScreenToClient")
	procGetClientRect             = trkUser32.NewProc("GetClientRect")
	procGetAsyncKeyState          = trkUser32.NewProc("GetAsyncKeyState")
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

// Tracker polls GetCursorPos + GetAsyncKeyState at 60Hz (zero WH_MOUSE_LL hook risk)
// and emits compact 24-byte cursor Packets whenever the guest cursor hovers over a
// tracked Moonlight window.
type Tracker struct {
	mu      sync.Mutex
	enabled bool
	windows []TrackedWindow
	sendFn  func(Packet)
	stopCh  chan struct{}
	wg      sync.WaitGroup
	started bool
	closed  bool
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

func (t *Tracker) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	close(t.stopCh)
	t.mu.Unlock()
	t.wg.Wait()
}

func (t *Tracker) loop() {
	defer t.wg.Done()
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()

	var (
		seq          uint32
		lastSent     time.Time
		lastNX       float32
		lastNY       float32
		lastDisp     uint8
		wasInside    bool
		prevLMB      bool
		lmbDownAt    time.Time
	)

	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
			t.mu.Lock()
			enabled := t.enabled
			ws := t.windows
			fn := t.sendFn
			t.mu.Unlock()

			if !enabled || len(ws) == 0 || fn == nil {
				if wasInside && fn != nil {
					seq++
					fn(Packet{
						Version:     ProtoVersion,
						DisplayIdx:  lastDisp,
						Flags:       FlagHide,
						Seq:         seq,
						TimestampMs: uint32(time.Now().UnixMilli()),
					})
				}
				wasInside = false
				prevLMB = false
				continue
			}

			var pt winPoint
			if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
				continue
			}
			// Pack POINT (two int32) into one uint64 for x64 ABI WindowFromPoint(POINT).
			packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
			hwnd, _, _ := procWindowFromPoint.Call(packed)
			if hwnd == 0 {
				if wasInside {
					seq++
					fn(Packet{
						Version:     ProtoVersion,
						DisplayIdx:  lastDisp,
						Flags:       FlagHide,
						Seq:         seq,
						TimestampMs: uint32(time.Now().UnixMilli()),
					})
					wasInside = false
				}
				prevLMB = false
				continue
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
				if wasInside {
					seq++
					fn(Packet{
						Version:     ProtoVersion,
						DisplayIdx:  lastDisp,
						Flags:       FlagHide,
						Seq:         seq,
						TimestampMs: uint32(time.Now().UnixMilli()),
					})
					wasInside = false
				}
				prevLMB = false
				continue
			}

			targetHwnd := rootHwnd
			if matched.HWND != 0 {
				targetHwnd = matched.HWND
			}
			clientPt := pt
			procScreenToClient.Call(targetHwnd, uintptr(unsafe.Pointer(&clientPt)))
			var rc winRect
			procGetClientRect.Call(targetHwnd, uintptr(unsafe.Pointer(&rc)))
			cw := int(rc.Right - rc.Left)
			ch := int(rc.Bottom - rc.Top)

			nx, ny, inside := MapClientPointToNormalized(int(clientPt.X), int(clientPt.Y), cw, ch, matched.StreamW, matched.StreamH)
			if !inside {
				if wasInside {
					seq++
					fn(Packet{
						Version:     ProtoVersion,
						DisplayIdx:  lastDisp,
						Flags:       FlagHide,
						Seq:         seq,
						TimestampMs: uint32(time.Now().UnixMilli()),
					})
					wasInside = false
				}
				prevLMB = false
				continue
			}

			now := time.Now()
			keyState, _, _ := procGetAsyncKeyState.Call(vkLButton)
			nowLMB := (int16(keyState) & -32768) != 0

			flags := FlagVisible
			if nowLMB && !prevLMB {
				flags |= FlagClickPulse
				lmbDownAt = now
			} else if nowLMB && now.Sub(lmbDownAt) >= 180*time.Millisecond {
				flags |= FlagDrawing
			}
			prevLMB = nowLMB

			moved := !wasInside ||
				matched.DisplayIdx != lastDisp ||
				math.Abs(float64(nx-lastNX)) > 0.0008 ||
				math.Abs(float64(ny-lastNY)) > 0.0008
			urgent := (flags & (FlagClickPulse | FlagDrawing)) != 0
			heartbeat := now.Sub(lastSent) >= 250*time.Millisecond

			if moved || urgent || heartbeat {
				seq++
				fn(Packet{
					Version:     ProtoVersion,
					DisplayIdx:  matched.DisplayIdx,
					Flags:       flags,
					Seq:         seq,
					NX:          nx,
					NY:          ny,
					TimestampMs: uint32(now.UnixMilli()),
				})
				lastNX = nx
				lastNY = ny
				lastDisp = matched.DisplayIdx
				lastSent = now
				wasInside = true
			}
		}
	}
}
