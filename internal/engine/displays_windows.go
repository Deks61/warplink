//go:build windows

package engine

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type DisplayInfo struct {
	ID         string `json:"id"`
	Index      int    `json:"index"`
	Name       string `json:"name"`
	GPU        string `json:"gpu,omitempty"`
	Primary    bool   `json:"primary"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PosX       int    `json:"pos_x"`
	PosY       int    `json:"pos_y"`
	RefreshHz  int    `json:"refresh_hz"`
	Resolution string `json:"resolution"`
}

var (
	dispUser32              = windows.NewLazySystemDLL("user32.dll")
	procEnumDisplayDevicesW = dispUser32.NewProc("EnumDisplayDevicesW")
	procEnumDisplaySettings = dispUser32.NewProc("EnumDisplaySettingsW")
	procDispSystemMetrics   = dispUser32.NewProc("GetSystemMetrics")
)

const (
	displayDeviceAttachedToDesktop = 0x00000001
	displayDevicePrimaryDevice     = 0x00000004
	enumCurrentSettings            = ^uint32(0) // -1

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

type winDisplayDeviceW struct {
	CB           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

type winDevModeW struct {
	DeviceName      [32]uint16
	SpecVersion     uint16
	DriverVersion   uint16
	Size            uint16
	DriverExtra     uint16
	Fields          uint32
	PosX            int32
	PosY            int32
	Orientation     uint32
	FixedOutput     uint32
	Color           int16
	Duplex          int16
	YRes            int16
	TTOption        int16
	Collate         int16
	FormName        [32]uint16
	LogPixels       uint16
	BitsPerPel      uint32
	PelsWidth       uint32
	PelsHeight      uint32
	DisplayFlags    uint32
	DisplayFreq     uint32
	ICMMethod       uint32
	ICMIntent       uint32
	MediaType       uint32
	DitherType      uint32
	Reserved1       uint32
	Reserved2       uint32
	PanningWidth    uint32
	PanningHeight   uint32
}

func ListDisplays() []DisplayInfo {
	var out []DisplayInfo
	dispIdx := 0
	for idx := uint32(0); idx < 16; idx++ {
		var dd winDisplayDeviceW
		dd.CB = uint32(unsafe.Sizeof(dd))
		r, _, _ := procEnumDisplayDevicesW.Call(0, uintptr(idx), uintptr(unsafe.Pointer(&dd)), 0)
		if r == 0 {
			break
		}
		if dd.StateFlags&displayDeviceAttachedToDesktop == 0 {
			continue
		}
		devName := syscall.UTF16ToString(dd.DeviceName[:])
		gpuRaw := syscall.UTF16ToString(dd.DeviceString[:])
		gpu := shortenGPUName(gpuRaw)
		primary := dd.StateFlags&displayDevicePrimaryDevice != 0

		label := ""
		var mon winDisplayDeviceW
		mon.CB = uint32(unsafe.Sizeof(mon))
		if mr, _, _ := procEnumDisplayDevicesW.Call(uintptr(unsafe.Pointer(&dd.DeviceName[0])), 0, uintptr(unsafe.Pointer(&mon)), 0); mr != 0 {
			monName := strings.TrimSpace(syscall.UTF16ToString(mon.DeviceString[:]))
			if monName != "" && !strings.EqualFold(monName, "Generic PnP Monitor") && !strings.EqualFold(monName, "Generic Non-PnP Monitor") && !strings.EqualFold(monName, "Универсальный монитор PnP") {
				label = monName
			}
		}
		if label == "" {
			if gpu != "" {
				label = fmt.Sprintf("Монитор %d (%s)", dispIdx+1, gpu)
			} else {
				label = fmt.Sprintf("Монитор %d", dispIdx+1)
			}
		}

		res := ""
		var w, h, posX, posY, hz int
		var dm winDevModeW
		dm.Size = uint16(unsafe.Sizeof(dm))
		if dr, _, _ := procEnumDisplaySettings.Call(uintptr(unsafe.Pointer(&dd.DeviceName[0])), uintptr(enumCurrentSettings), uintptr(unsafe.Pointer(&dm))); dr != 0 {
			w = int(dm.PelsWidth)
			h = int(dm.PelsHeight)
			posX = int(dm.PosX)
			posY = int(dm.PosY)
			hz = int(dm.DisplayFreq)
			res = fmt.Sprintf("%dx%d @ %dHz", dm.PelsWidth, dm.PelsHeight, dm.DisplayFreq)
		}
		out = append(out, DisplayInfo{
			ID:         devName,
			Index:      dispIdx,
			Name:       label,
			GPU:        gpu,
			Primary:    primary,
			Width:      w,
			Height:     h,
			PosX:       posX,
			PosY:       posY,
			RefreshHz:  hz,
			Resolution: res,
		})
		dispIdx++
	}
	return out
}

func FindDisplayByID(id string) (DisplayInfo, bool) {
	for _, d := range ListDisplays() {
		if strings.EqualFold(d.ID, id) {
			return d, true
		}
	}
	return DisplayInfo{}, false
}

// VirtualDesktopBounds returns the bounding rectangle across all attached monitors.
func VirtualDesktopBounds() (x, y, w, h int) {
	rx, _, _ := procDispSystemMetrics.Call(smXVirtualScreen)
	ry, _, _ := procDispSystemMetrics.Call(smYVirtualScreen)
	rw, _, _ := procDispSystemMetrics.Call(smCXVirtualScreen)
	rh, _, _ := procDispSystemMetrics.Call(smCYVirtualScreen)
	return int(int32(rx)), int(int32(ry)), int(int32(rw)), int(int32(rh))
}
