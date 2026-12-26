package cursor

import (
	"sync"
	"time"
)

const (
	hostPriorityCooldown = 150 * time.Millisecond
	dragWatchdogTimeout  = 3 * time.Second
	eventDedupWindow     = 64
)

// InjectorBackend abstracts low-level OS cursor read/write so arbitration,
// smart drag lock, deduplication, and release logic are unit-testable.
type InjectorBackend interface {
	GetCursorPos() (x, y int, ok bool)
	VirtualScreen() (left, top, width, height int)
	SendClickOrWheel(absX, absY, savedX, savedY int, eventType, button uint8, wheelDelta int16)
	SendMove(absX, absY int)
	SendButton(absX, absY int, button uint8, down bool)
}

type eventDedup struct {
	ids  [eventDedupWindow]uint32
	pos  int
	seen map[uint32]struct{}
}

func (d *eventDedup) accept(id uint32) bool {
	if id == 0 {
		return true
	}
	if d.seen == nil {
		d.seen = make(map[uint32]struct{}, eventDedupWindow)
	}
	if _, exists := d.seen[id]; exists {
		return false
	}
	old := d.ids[d.pos]
	if old != 0 {
		delete(d.seen, old)
	}
	d.ids[d.pos] = id
	d.seen[id] = struct{}{}
	d.pos = (d.pos + 1) % eventDedupWindow
	return true
}

// InputInjector turns remote guest WLCR v2 mouse events into real OS input on the host
// while keeping the host's own cursor untouched during guest hover and preserving
// host priority whenever the host touches their physical mouse.
type InputInjector struct {
	mu      sync.Mutex
	backend InjectorBackend
	nowFn   func() time.Time

	lastHostInputAt time.Time
	hostButtonsMask uint8

	dragSessionID uint32
	dragButtons   uint8
	dragSavedX    int
	dragSavedY    int
	dragLastX     int
	dragLastY     int
	dragLastAt    time.Time

	dedups map[uint32]*eventDedup
	stopCh chan struct{}
	wg     sync.WaitGroup
	closed bool
}

func newInputInjectorWithBackend(backend InjectorBackend, nowFn func() time.Time) *InputInjector {
	if nowFn == nil {
		nowFn = time.Now
	}
	inj := &InputInjector{
		backend: backend,
		nowFn:   nowFn,
		dedups:  make(map[uint32]*eventDedup),
		stopCh:  make(chan struct{}),
	}
	return inj
}

func (i *InputInjector) startWatchdog() {
	i.wg.Add(1)
	go func() {
		defer i.wg.Done()
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-i.stopCh:
				return
			case <-t.C:
				i.CheckWatchdog()
			}
		}
	}()
}

// NotifyHostInput records real hardware mouse activity from the host's physical mouse.
func (i *InputInjector) NotifyHostInput(buttonsMask uint8, isClickOrMove bool) {
	var release []uint8
	var rx, ry, sx, sy int
	shouldRestore := false

	i.mu.Lock()
	if isClickOrMove {
		i.lastHostInputAt = i.nowFn()
	}
	i.hostButtonsMask = buttonsMask
	// If host clicks or drags while guest holds a drag lock, immediately yield to host.
	if i.dragSessionID != 0 && (buttonsMask != 0 || isClickOrMove) {
		release = maskToButtons(i.dragButtons)
		rx, ry = i.dragLastX, i.dragLastY
		sx, sy = i.dragSavedX, i.dragSavedY
		i.dragSessionID = 0
		i.dragButtons = 0
		// Do NOT snap cursor away if host just physically moved/clicked!
		shouldRestore = false
	}
	i.mu.Unlock()

	if len(release) > 0 && i.backend != nil {
		for _, btn := range release {
			i.backend.SendButton(rx, ry, btn, false)
		}
		if shouldRestore {
			i.backend.SendMove(sx, sy)
		}
	}
}

func (i *InputInjector) hostHasPriorityLocked(now time.Time) bool {
	if i.hostButtonsMask != 0 {
		return true
	}
	if !i.lastHostInputAt.IsZero() && now.Sub(i.lastHostInputAt) < hostPriorityCooldown {
		return true
	}
	return false
}

// HandlePacket processes a validated WLCR packet from an authorized interactive guest.
func (i *InputInjector) HandlePacket(sessionID uint32, absX, absY int, pkt Packet) {
	if i == nil || i.backend == nil {
		return
	}
	now := i.nowFn()

	i.mu.Lock()
	defer i.mu.Unlock()

	if pkt.Flags&FlagHide != 0 {
		i.releaseSessionLocked(sessionID, true)
		return
	}

	// Host always wins during active hardware mouse activity.
	if i.hostHasPriorityLocked(now) {
		if i.dragSessionID == sessionID {
			i.releaseSessionLocked(sessionID, false)
		}
		return
	}

	switch pkt.EventType {
	case EventMove:
		if i.dragSessionID == sessionID {
			if pkt.ButtonsMask == 0 {
				// Recovered from a dropped ButtonUp UDP packet!
				i.releaseSessionLocked(sessionID, true)
				return
			}
			i.dragLastX = absX
			i.dragLastY = absY
			i.dragLastAt = now
			i.backend.SendMove(absX, absY)
		}
		// Plain hover (no drag lock): intentionally DO NOT touch OS cursor!

	case EventButtonDown:
		if pkt.EventID != 0 {
			dd := i.dedupFor(sessionID)
			if !dd.accept(pkt.EventID) {
				return
			}
		}
		if pkt.Button == BtnNone {
			return
		}
		// Ignore a second guest trying to steal an active drag lock.
		if i.dragSessionID != 0 && i.dragSessionID != sessionID {
			return
		}
		if i.dragSessionID == 0 {
			sx, sy, ok := i.backend.GetCursorPos()
			if !ok {
				sx, sy = absX, absY
			}
			i.dragSavedX = sx
			i.dragSavedY = sy
			i.dragSessionID = sessionID
		}
		i.dragButtons |= ButtonMaskBit(pkt.Button)
		i.dragLastX = absX
		i.dragLastY = absY
		i.dragLastAt = now
		i.backend.SendButton(absX, absY, pkt.Button, true)

	case EventButtonUp:
		if pkt.EventID != 0 {
			dd := i.dedupFor(sessionID)
			if !dd.accept(pkt.EventID) {
				return
			}
		}
		if pkt.Button == BtnNone {
			return
		}
		if i.dragSessionID == sessionID {
			i.backend.SendButton(absX, absY, pkt.Button, false)
			i.dragButtons &^= ButtonMaskBit(pkt.Button)
			i.dragButtons &= pkt.ButtonsMask
			i.dragLastX = absX
			i.dragLastY = absY
			i.dragLastAt = now
			if i.dragButtons == 0 {
				sx, sy := i.dragSavedX, i.dragSavedY
				i.dragSessionID = 0
				i.backend.SendMove(sx, sy)
			}
		} else if i.dragSessionID == 0 {
			// Standalone button-up (e.g., missed down packet): atomic tap-up with restore.
			sx, sy, ok := i.backend.GetCursorPos()
			if !ok {
				sx, sy = absX, absY
			}
			i.backend.SendClickOrWheel(absX, absY, sx, sy, EventButtonUp, pkt.Button, 0)
		}

	case EventWheelV, EventWheelH:
		if pkt.EventID != 0 {
			dd := i.dedupFor(sessionID)
			if !dd.accept(pkt.EventID) {
				return
			}
		}
		if pkt.WheelDelta == 0 {
			return
		}
		if i.dragSessionID != 0 && i.dragSessionID != sessionID {
			return
		}
		if i.dragSessionID == sessionID {
			i.backend.SendClickOrWheel(absX, absY, absX, absY, pkt.EventType, BtnNone, pkt.WheelDelta)
			i.dragLastAt = now
			return
		}
		sx, sy, ok := i.backend.GetCursorPos()
		if !ok {
			sx, sy = absX, absY
		}
		i.backend.SendClickOrWheel(absX, absY, sx, sy, pkt.EventType, BtnNone, pkt.WheelDelta)
	}
}

func (i *InputInjector) CheckWatchdog() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.dragSessionID == 0 {
		return
	}
	if i.nowFn().Sub(i.dragLastAt) >= dragWatchdogTimeout {
		i.releaseSessionLocked(i.dragSessionID, true)
	}
}

func (i *InputInjector) ReleaseSession(sessionID uint32) {
	if i == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	delete(i.dedups, sessionID)
	i.releaseSessionLocked(sessionID, true)
}

func (i *InputInjector) ReleaseAll() {
	if i == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.dedups = make(map[uint32]*eventDedup)
	if i.dragSessionID != 0 {
		i.releaseSessionLocked(i.dragSessionID, true)
	}
}

func (i *InputInjector) releaseSessionLocked(sessionID uint32, restore bool) {
	if i.dragSessionID != sessionID || sessionID == 0 {
		return
	}
	btns := maskToButtons(i.dragButtons)
	rx, ry := i.dragLastX, i.dragLastY
	sx, sy := i.dragSavedX, i.dragSavedY
	i.dragSessionID = 0
	i.dragButtons = 0

	if i.backend != nil {
		for _, btn := range btns {
			i.backend.SendButton(rx, ry, btn, false)
		}
		if restore {
			i.backend.SendMove(sx, sy)
		}
	}
}

func (i *InputInjector) dedupFor(sessionID uint32) *eventDedup {
	dd, ok := i.dedups[sessionID]
	if !ok {
		dd = &eventDedup{}
		i.dedups[sessionID] = dd
	}
	return dd
}

func maskToButtons(mask uint8) []uint8 {
	var out []uint8
	if mask&MaskLeft != 0 {
		out = append(out, BtnLeft)
	}
	if mask&MaskRight != 0 {
		out = append(out, BtnRight)
	}
	if mask&MaskMiddle != 0 {
		out = append(out, BtnMiddle)
	}
	if mask&MaskX1 != 0 {
		out = append(out, BtnX1)
	}
	if mask&MaskX2 != 0 {
		out = append(out, BtnX2)
	}
	return out
}
