//go:build windows

package cursor

import (
	"encoding/binary"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/local/warplink/internal/engine"
	"golang.org/x/sys/windows"
)

const (
	spriteW  = 220
	spriteH  = 96
	hotspotX = 32
	hotspotY = 32

	rippleDuration = 350 * time.Millisecond
	inactivityHide = 5 * time.Second
	trailTTL       = 1800 * time.Millisecond
)

var (
	ovUser32                = windows.NewLazySystemDLL("user32.dll")
	ovGdi32                 = windows.NewLazySystemDLL("gdi32.dll")
	ovKernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procGetModuleHandleW    = ovKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW    = ovUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = ovUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = ovUser32.NewProc("DestroyWindow")
	procDefWindowProcW      = ovUser32.NewProc("DefWindowProcW")
	procPeekMessageW        = ovUser32.NewProc("PeekMessageW")
	procTranslateMessage    = ovUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = ovUser32.NewProc("DispatchMessageW")
	procShowWindow          = ovUser32.NewProc("ShowWindow")
	procSetWindowPos        = ovUser32.NewProc("SetWindowPos")
	procUpdateLayeredWindow = ovUser32.NewProc("UpdateLayeredWindow")
	procOvGetDC             = ovUser32.NewProc("GetDC")
	procOvReleaseDC         = ovUser32.NewProc("ReleaseDC")
	procOvCreateCompatDC    = ovGdi32.NewProc("CreateCompatibleDC")
	procOvDeleteDC          = ovGdi32.NewProc("DeleteDC")
	procOvSelectObject      = ovGdi32.NewProc("SelectObject")
	procOvDeleteObject      = ovGdi32.NewProc("DeleteObject")
	procCreateDIBSection    = ovGdi32.NewProc("CreateDIBSection")
)

const (
	wsPopup           = 0x80000000
	wsExTopmost       = 0x00000008
	wsExTransparent   = 0x00000020
	wsExToolWindow    = 0x00000080
	wsExLayered       = 0x00080000
	wsExNoActivate    = 0x08000000
	swHide            = 0
	swShowNA          = 8
	hwndTopmost       = ^uintptr(0) // (HWND)-1
	swpNoSize         = 0x0001
	swpNoActivate     = 0x0010
	swpNoRedraw       = 0x0008
	swpShowWindow     = 0x0040
	pmRemove          = 0x0001
	ulwAlpha          = 0x00000002
	acSrcOver         = 0x00
	acSrcAlpha        = 0x01
	dibRGBColors      = 0
)

type wndClassExW struct {
	CBSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CBClsExtra    int32
	CBWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	MenuName      *uint16
	ClassName     *uint16
	HIconSm       uintptr
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type winSize struct {
	CX int32
	CY int32
}

type blendFunction struct {
	BlendOp             uint8
	BlendFlags          uint8
	SourceConstantAlpha uint8
	AlphaFormat         uint8
}

type guestState struct {
	id         string
	name       string
	colorHex   string
	r, g, b    uint8
	seq        SeqTracker
	visible    bool
	absX, absY int
	lastSeen   time.Time
	lastDrawAt time.Time
	lastDrawX  int
	lastDrawY  int
	hasDrawPt  bool
	rippleAt   time.Time
	dirtySpr   bool
	dirtyPos   bool
	removed    bool
}

type trailSeg struct {
	x1, y1    int
	x2, y2    int
	r, g, b   uint8
	createdAt time.Time
}

type guestWin struct {
	hwnd       uintptr
	memDC      uintptr
	bmp        uintptr
	oldBmp     uintptr
	pixels     []byte
	shown      bool
	lastName   string
	lastColor  string
	lastRipple bool
}

// OverlayManager renders per-guest native Win32 layered cursor windows + a lazy
// laser-trail overlay. NO WDA_EXCLUDEFROMCAPTURE is set so DWM/Apollo captures
// them directly into the video stream (visible to both host and guest).
type OverlayManager struct {
	mu      sync.Mutex
	guests  map[string]*guestState
	trails  []trailSeg
	stopCh  chan struct{}
	doneCh  chan struct{}
	started bool
	closed  bool
}

func NewOverlayManager() *OverlayManager {
	om := &OverlayManager{
		guests: make(map[string]*guestState),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	om.start()
	return om
}

func (om *OverlayManager) start() {
	om.mu.Lock()
	if om.started || om.closed {
		om.mu.Unlock()
		return
	}
	om.started = true
	om.mu.Unlock()

	go om.uiThread()
}

func (om *OverlayManager) UpdateGuest(guestID, guestName, colorHex string, pkt Packet, displays []engine.DisplayInfo) {
	if guestID == "" {
		return
	}
	now := time.Now()
	om.mu.Lock()
	defer om.mu.Unlock()
	if om.closed {
		return
	}
	gs := om.guests[guestID]
	if gs == nil {
		if colorHex == "" {
			colorHex = GuestColorForIndex(len(om.guests))
		}
		r, g, b := ParseHexColor(colorHex)
		gs = &guestState{
			id:       guestID,
			name:     strings.TrimSpace(guestName),
			colorHex: colorHex,
			r:        r,
			g:        g,
			b:        b,
			dirtySpr: true,
		}
		om.guests[guestID] = gs
	}
	if !gs.seq.Accept(pkt.Seq) && pkt.Seq != 0 {
		return
	}
	if guestName != "" && guestName != gs.name {
		gs.name = strings.TrimSpace(guestName)
		gs.dirtySpr = true
	}
	if colorHex != "" && colorHex != gs.colorHex {
		gs.colorHex = colorHex
		gs.r, gs.g, gs.b = ParseHexColor(colorHex)
		gs.dirtySpr = true
	}
	if pkt.Flags&FlagHide != 0 || pkt.Flags&FlagVisible == 0 {
		gs.visible = false
		gs.hasDrawPt = false
		gs.dirtyPos = true
		return
	}

	// Find target display by DisplayIdx (fallback to primary).
	var target engine.DisplayInfo
	found := false
	for _, d := range displays {
		if d.Index == int(pkt.DisplayIdx) {
			target = d
			found = true
			break
		}
	}
	if !found && len(displays) > 0 {
		target = displays[0]
		for _, d := range displays {
			if d.Primary {
				target = d
				break
			}
		}
		found = true
	}
	if !found {
		target = engine.DisplayInfo{Width: 1920, Height: 1080}
	}

	absX, absY := ProjectToDesktop(pkt.NX, pkt.NY, target)
	gs.absX = absX
	gs.absY = absY
	gs.visible = true
	gs.lastSeen = now
	gs.dirtyPos = true

	if pkt.Flags&FlagClickPulse != 0 {
		gs.rippleAt = now
		gs.dirtySpr = true
	}
	if pkt.Flags&FlagDrawing != 0 {
		if gs.hasDrawPt && now.Sub(gs.lastDrawAt) < 250*time.Millisecond {
			dx := absX - gs.lastDrawX
			dy := absY - gs.lastDrawY
			if dx*dx+dy*dy >= 4 {
				om.trails = append(om.trails, trailSeg{
					x1:        gs.lastDrawX,
					y1:        gs.lastDrawY,
					x2:        absX,
					y2:        absY,
					r:         gs.r,
					g:         gs.g,
					b:         gs.b,
					createdAt: now,
				})
				if len(om.trails) > 800 {
					om.trails = om.trails[len(om.trails)-800:]
				}
			}
		}
		gs.lastDrawX = absX
		gs.lastDrawY = absY
		gs.lastDrawAt = now
		gs.hasDrawPt = true
	} else {
		gs.hasDrawPt = false
	}
}

func (om *OverlayManager) RemoveGuest(guestID string) {
	om.mu.Lock()
	if gs := om.guests[guestID]; gs != nil {
		gs.removed = true
		gs.visible = false
	}
	om.mu.Unlock()
}

func (om *OverlayManager) Close() {
	om.mu.Lock()
	if om.closed {
		om.mu.Unlock()
		return
	}
	om.closed = true
	close(om.stopCh)
	om.mu.Unlock()
	<-om.doneCh
}

var (
	ovClassOnce sync.Once
	ovClassPtr  *uint16
	ovHInstance uintptr
)

func ensureOverlayClass() {
	ovClassOnce.Do(func() {
		ovHInstance, _, _ = procGetModuleHandleW.Call(0)
		name, _ := windows.UTF16PtrFromString("WarpLinkCursorOverlay")
		ovClassPtr = name
		wc := wndClassExW{
			CBSize:      uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc: syscall.NewCallback(func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
				r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
				return r
			}),
			HInstance: ovHInstance,
			ClassName: ovClassPtr,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func createLayeredWin(w, h int) (hwnd, memDC, bmp, oldBmp uintptr, pixels []byte) {
	exStyle := uintptr(wsExLayered | wsExTransparent | wsExTopmost | wsExNoActivate | wsExToolWindow)
	hwnd, _, _ = procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(ovClassPtr)),
		0,
		wsPopup,
		0, 0, uintptr(w), uintptr(h),
		0, 0, ovHInstance, 0,
	)
	if hwnd == 0 {
		return 0, 0, 0, 0, nil
	}
	screenDC, _, _ := procOvGetDC.Call(0)
	memDC, _, _ = procOvCreateCompatDC.Call(screenDC)
	procOvReleaseDC.Call(0, screenDC)

	var bih [40]byte
	binary.LittleEndian.PutUint32(bih[0:4], 40)
	binary.LittleEndian.PutUint32(bih[4:8], uint32(w))
	binary.LittleEndian.PutUint32(bih[8:12], uint32(-h)) // top-down DIB
	binary.LittleEndian.PutUint16(bih[12:14], 1)
	binary.LittleEndian.PutUint16(bih[14:16], 32)

	var ppvBits uintptr
	bmp, _, _ = procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bih[0])),
		dibRGBColors,
		uintptr(unsafe.Pointer(&ppvBits)),
		0, 0,
	)
	if bmp == 0 || ppvBits == 0 {
		if memDC != 0 {
			procOvDeleteDC.Call(memDC)
		}
		procDestroyWindow.Call(hwnd)
		return 0, 0, 0, 0, nil
	}
	oldBmp, _, _ = procOvSelectObject.Call(memDC, bmp)
	pixels = unsafe.Slice((*byte)(unsafe.Pointer(ppvBits)), w*h*4)
	return hwnd, memDC, bmp, oldBmp, pixels
}

func destroyLayeredWin(hwnd, memDC, bmp, oldBmp uintptr) {
	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}
	if memDC != 0 && oldBmp != 0 {
		procOvSelectObject.Call(memDC, oldBmp)
	}
	if bmp != 0 {
		procOvDeleteObject.Call(bmp)
	}
	if memDC != 0 {
		procOvDeleteDC.Call(memDC)
	}
}

func pushLayered(hwnd, memDC uintptr, x, y, w, h int) {
	dst := winPoint{X: int32(x), Y: int32(y)}
	sz := winSize{CX: int32(w), CY: int32(h)}
	src := winPoint{X: 0, Y: 0}
	bf := blendFunction{BlendOp: acSrcOver, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	procUpdateLayeredWindow.Call(
		hwnd, 0,
		uintptr(unsafe.Pointer(&dst)),
		uintptr(unsafe.Pointer(&sz)),
		memDC,
		uintptr(unsafe.Pointer(&src)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func (om *OverlayManager) uiThread() {
	defer close(om.doneCh)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ensureOverlayClass()
	wins := make(map[string]*guestWin)

	var (
		trailHWND   uintptr
		trailDC     uintptr
		trailBmp    uintptr
		trailOldBmp uintptr
		trailPix    []byte
		trailX      int
		trailY      int
		trailW      int
		trailH      int
		trailShown  bool
	)

	defer func() {
		for _, gw := range wins {
			destroyLayeredWin(gw.hwnd, gw.memDC, gw.bmp, gw.oldBmp)
		}
		if trailHWND != 0 {
			destroyLayeredWin(trailHWND, trailDC, trailBmp, trailOldBmp)
		}
	}()

	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()

	for {
		// Drain Win32 message queue so DWM/OS stay responsive.
		var msg winMsg
		for {
			r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}

		select {
		case <-om.stopCh:
			return
		case <-ticker.C:
		}

		now := time.Now()
		om.mu.Lock()
		// Snapshot active trails and prune expired.
		alive := om.trails[:0]
		for _, s := range om.trails {
			if now.Sub(s.createdAt) < trailTTL {
				alive = append(alive, s)
			}
		}
		om.trails = alive
		hasTrails := len(om.trails) > 0
		var trailCopy []trailSeg
		if hasTrails {
			trailCopy = make([]trailSeg, len(om.trails))
			copy(trailCopy, om.trails)
		}

		// Snapshot guests and prune removed.
		type snapGuest struct {
			id       string
			name     string
			colorHex string
			r, g, b  uint8
			visible  bool
			absX     int
			absY     int
			rippleAt time.Time
			dirtySpr bool
			dirtyPos bool
			removed  bool
		}
		var list []snapGuest
		for id, gs := range om.guests {
			if gs.visible && now.Sub(gs.lastSeen) > inactivityHide {
				gs.visible = false
				gs.dirtyPos = true
			}
			list = append(list, snapGuest{
				id:       id,
				name:     gs.name,
				colorHex: gs.colorHex,
				r:        gs.r,
				g:        gs.g,
				b:        gs.b,
				visible:  gs.visible,
				absX:     gs.absX,
				absY:     gs.absY,
				rippleAt: gs.rippleAt,
				dirtySpr: gs.dirtySpr,
				dirtyPos: gs.dirtyPos,
				removed:  gs.removed,
			})
			gs.dirtySpr = false
			gs.dirtyPos = false
			if gs.removed {
				delete(om.guests, id)
			}
		}
		om.mu.Unlock()

		// Update cursor windows.
		for _, sg := range list {
			if sg.removed {
				if gw := wins[sg.id]; gw != nil {
					destroyLayeredWin(gw.hwnd, gw.memDC, gw.bmp, gw.oldBmp)
					delete(wins, sg.id)
				}
				continue
			}
			gw := wins[sg.id]
			if gw == nil && sg.visible {
				h, dc, bmp, old, pix := createLayeredWin(spriteW, spriteH)
				if h == 0 {
					continue
				}
				gw = &guestWin{hwnd: h, memDC: dc, bmp: bmp, oldBmp: old, pixels: pix}
				wins[sg.id] = gw
				sg.dirtySpr = true
			}
			if gw == nil {
				continue
			}
			if !sg.visible {
				if gw.shown {
					procShowWindow.Call(gw.hwnd, swHide)
					gw.shown = false
				}
				continue
			}

			rippleAge := now.Sub(sg.rippleAt)
			rippleActive := !sg.rippleAt.IsZero() && rippleAge >= 0 && rippleAge < rippleDuration
			needRender := sg.dirtySpr || gw.lastName != sg.name || gw.lastColor != sg.colorHex || rippleActive || gw.lastRipple

			wx := sg.absX - hotspotX
			wy := sg.absY - hotspotY

			if needRender {
				progress := -1.0
				if rippleActive {
					progress = float64(rippleAge) / float64(rippleDuration)
				}
				renderCursorSprite(gw.pixels, spriteW, spriteH, sg.r, sg.g, sg.b, sg.name, progress)
				pushLayered(gw.hwnd, gw.memDC, wx, wy, spriteW, spriteH)
				gw.lastName = sg.name
				gw.lastColor = sg.colorHex
				gw.lastRipple = rippleActive
				if !gw.shown {
					procShowWindow.Call(gw.hwnd, swShowNA)
					gw.shown = true
				}
				procSetWindowPos.Call(gw.hwnd, hwndTopmost, uintptr(int32(wx)), uintptr(int32(wy)), 0, 0, swpNoSize|swpNoActivate|swpNoRedraw)
			} else if sg.dirtyPos || !gw.shown {
				if !gw.shown {
					procShowWindow.Call(gw.hwnd, swShowNA)
					gw.shown = true
				}
				// Zero-CPU move: no bitmap redraw needed!
				procSetWindowPos.Call(gw.hwnd, hwndTopmost, uintptr(int32(wx)), uintptr(int32(wy)), 0, 0, swpNoSize|swpNoActivate|swpNoRedraw)
			}
		}

		// Update lazy laser-trail overlay.
		if hasTrails {
			vx, vy, vw, vh := engine.VirtualDesktopBounds()
			if vw <= 0 || vh <= 0 {
				vx, vy, vw, vh = 0, 0, 1920, 1080
			}
			// Guard against absurdly huge multi-monitor allocations.
			if vw > 4096 {
				vw = 4096
			}
			if vh > 2160 {
				vh = 2160
			}
			if trailHWND == 0 || trailW != vw || trailH != vh || trailX != vx || trailY != vy {
				if trailHWND != 0 {
					destroyLayeredWin(trailHWND, trailDC, trailBmp, trailOldBmp)
					trailShown = false
				}
				trailHWND, trailDC, trailBmp, trailOldBmp, trailPix = createLayeredWin(vw, vh)
				trailX, trailY, trailW, trailH = vx, vy, vw, vh
			}
			if trailHWND != 0 {
				clear(trailPix)
				for _, seg := range trailCopy {
					age := now.Sub(seg.createdAt)
					if age >= trailTTL {
						continue
					}
					alpha := uint8(230.0 * (1.0 - float64(age)/float64(trailTTL)))
					drawThickLine(trailPix, trailW, trailH, seg.x1-trailX, seg.y1-trailY, seg.x2-trailX, seg.y2-trailY, 3, seg.r, seg.g, seg.b, alpha)
				}
				pushLayered(trailHWND, trailDC, trailX, trailY, trailW, trailH)
				if !trailShown {
					procShowWindow.Call(trailHWND, swShowNA)
					trailShown = true
				}
			}
		} else if trailShown && trailHWND != 0 {
			procShowWindow.Call(trailHWND, swHide)
			trailShown = false
		}
	}
}

func renderCursorSprite(buf []byte, w, h int, r, g, b uint8, name string, rippleProgress float64) {
	clear(buf)

	// 1. Expanding click-pulse ring around (hotspotX, hotspotY).
	if rippleProgress >= 0 && rippleProgress < 1 {
		rad := 6.0 + rippleProgress*24.0
		alpha := uint8(210.0 * (1.0 - rippleProgress))
		drawRing(buf, w, h, hotspotX, hotspotY, rad, 2.2, r, g, b, alpha)
	}

	// 2. Crisp arrow cursor (filled polygon with dark outline), tip at (hotspotX, hotspotY).
	ox, oy := float64(hotspotX), float64(hotspotY)
	arrow := [][2]float64{
		{ox, oy},
		{ox, oy + 20},
		{ox + 5.5, oy + 15.5},
		{ox + 9.5, oy + 23.5},
		{ox + 12.8, oy + 22},
		{ox + 8.8, oy + 14},
		{ox + 15, oy + 14},
	}
	// Outer dark halo
	fillPolygon(buf, w, h, arrow, 1.3, 14, 16, 20, 235)
	// Inner guest-colored arrow
	fillPolygon(buf, w, h, arrow, 0, r, g, b, 255)

	// 3. Rounded nickname pill below-right of cursor tip.
	label := strings.TrimSpace(name)
	if label == "" {
		label = "ГОСТЬ"
	}
	runes := []rune(label)
	if len(runes) > 14 {
		label = string(runes[:14])
	}
	scale := 1
	tw := textPixelWidth(label, scale)
	padX, padY := 7, 5
	px, py := hotspotX+16, hotspotY+20
	pw, ph := tw+padX*2, 7*scale+padY*2
	if px+pw >= w-2 {
		pw = w - 2 - px
	}
	if pw > 12 {
		drawRoundedRect(buf, w, h, px, py, pw, ph, 6, 18, 21, 28, 238)
		drawRoundedRectBorder(buf, w, h, px, py, pw, ph, 6, r, g, b, 215)
		drawBitmapText(buf, w, h, label, px+padX, py+padY, scale, 240, 244, 250, 255)
	}
}

func drawRing(buf []byte, w, h, cx, cy int, radius, thickness float64, r, g, b, a uint8) {
	minX := int(math.Floor(float64(cx) - radius - thickness - 1))
	maxX := int(math.Ceil(float64(cx) + radius + thickness + 1))
	minY := int(math.Floor(float64(cy) - radius - thickness - 1))
	maxY := int(math.Ceil(float64(cy) + radius + thickness + 1))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x-cx), float64(y-cy))
			edge := math.Abs(d - radius)
			if edge <= thickness {
				aa := 1.0 - edge/thickness
				blendPremulBGRA(buf, w, h, x, y, r, g, b, uint8(float64(a)*aa))
			}
		}
	}
}

func pointInPoly(x, y float64, poly [][2]float64) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if ((yi > y) != (yj > y)) && (x < (xj-xi)*(y-yi)/(yj-yi+1e-9)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func distToSegment(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	if dx == 0 && dy == 0 {
		return math.Hypot(px-x1, py-y1)
	}
	t := ((px-x1)*dx + (py-y1)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
}

func fillPolygon(buf []byte, w, h int, poly [][2]float64, expand float64, r, g, b, a uint8) {
	minX, minY := float64(w), float64(h)
	maxX, maxY := 0.0, 0.0
	for _, p := range poly {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	x0 := int(math.Floor(minX - expand - 1))
	x1 := int(math.Ceil(maxX + expand + 1))
	y0 := int(math.Floor(minY - expand - 1))
	y1 := int(math.Ceil(maxY + expand + 1))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if pointInPoly(fx, fy, poly) {
				blendPremulBGRA(buf, w, h, x, y, r, g, b, a)
				continue
			}
			if expand > 0 {
				minD := math.MaxFloat64
				for i := 0; i < len(poly); i++ {
					j := (i + 1) % len(poly)
					if d := distToSegment(fx, fy, poly[i][0], poly[i][1], poly[j][0], poly[j][1]); d < minD {
						minD = d
					}
				}
				if minD <= expand {
					aa := clampU8(float64(a) * (1.0 - math.Max(0, minD-expand+0.8)/0.8))
					blendPremulBGRA(buf, w, h, x, y, r, g, b, aa)
				}
			}
		}
	}
}

func roundedRectSDF(px, py, x, y, w, h, rad float64) float64 {
	cx := x + w/2
	cy := y + h/2
	qx := math.Abs(px-cx) - (w/2 - rad)
	qy := math.Abs(py-cy) - (h/2 - rad)
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	in := math.Min(math.Max(qx, qy), 0)
	return out + in - rad
}

func drawRoundedRect(buf []byte, bufW, bufH, x, y, rw, rh int, rad float64, r, g, b, a uint8) {
	for yy := y; yy < y+rh; yy++ {
		for xx := x; xx < x+rw; xx++ {
			if roundedRectSDF(float64(xx)+0.5, float64(yy)+0.5, float64(x), float64(y), float64(rw), float64(rh), rad) <= 0 {
				blendPremulBGRA(buf, bufW, bufH, xx, yy, r, g, b, a)
			}
		}
	}
}

func drawRoundedRectBorder(buf []byte, bufW, bufH, x, y, rw, rh int, rad float64, r, g, b, a uint8) {
	for yy := y; yy < y+rh; yy++ {
		for xx := x; xx < x+rw; xx++ {
			d := roundedRectSDF(float64(xx)+0.5, float64(yy)+0.5, float64(x), float64(y), float64(rw), float64(rh), rad)
			if d <= 0 && d >= -1.2 {
				blendPremulBGRA(buf, bufW, bufH, xx, yy, r, g, b, a)
			}
		}
	}
}

func drawThickLine(buf []byte, w, h, x1, y1, x2, y2 int, radius float64, r, g, b, a uint8) {
	minX := min(x1, x2) - int(radius) - 1
	maxX := max(x1, x2) + int(radius) + 1
	minY := min(y1, y2) - int(radius) - 1
	maxY := max(y1, y2) + int(radius) + 1
	if minX < 0 {
		minX = 0
	}
	if maxX >= w {
		maxX = w - 1
	}
	if minY < 0 {
		minY = 0
	}
	if maxY >= h {
		maxY = h - 1
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := distToSegment(float64(x), float64(y), float64(x1), float64(y1), float64(x2), float64(y2))
			if d <= radius {
				aa := 1.0
				if d > radius-1.0 {
					aa = radius - d
				}
				blendPremulBGRA(buf, w, h, x, y, r, g, b, uint8(float64(a)*aa))
			}
		}
	}
}
