//go:build windows

package engine

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type DisplayInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Primary    bool   `json:"primary"`
	Resolution string `json:"resolution"`
}

var (
	dispUser32              = windows.NewLazySystemDLL("user32.dll")
	procEnumDisplayDevicesW = dispUser32.NewProc("EnumDisplayDevicesW")
	procEnumDisplaySettings = dispUser32.NewProc("EnumDisplaySettingsW")
)

const (
	displayDeviceAttachedToDesktop = 0x00000001
	displayDevicePrimaryDevice     = 0x00000004
	enumCurrentSettings            = ^uint32(0) // -1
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
		label := syscall.UTF16ToString(dd.DeviceString[:])
		primary := dd.StateFlags&displayDevicePrimaryDevice != 0

		res := ""
		var dm winDevModeW
		dm.Size = uint16(unsafe.Sizeof(dm))
		if dr, _, _ := procEnumDisplaySettings.Call(uintptr(unsafe.Pointer(&dd.DeviceName[0])), uintptr(enumCurrentSettings), uintptr(unsafe.Pointer(&dm))); dr != 0 {
			res = fmt.Sprintf("%dx%d @ %dHz", dm.PelsWidth, dm.PelsHeight, dm.DisplayFreq)
		}
		if label == "" {
			label = devName
		}
		out = append(out, DisplayInfo{
			ID:         devName,
			Name:       label,
			Primary:    primary,
			Resolution: res,
		})
	}
	return out
}
