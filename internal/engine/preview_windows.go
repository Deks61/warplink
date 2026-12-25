//go:build windows

package engine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	prevUser32            = windows.NewLazySystemDLL("user32.dll")
	prevGdi32             = windows.NewLazySystemDLL("gdi32.dll")
	procGetDC             = prevUser32.NewProc("GetDC")
	procReleaseDC         = prevUser32.NewProc("ReleaseDC")
	procGetSystemMetrics  = prevUser32.NewProc("GetSystemMetrics")
	procCreateCompatDC    = prevGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC          = prevGdi32.NewProc("DeleteDC")
	procCreateCompatBmp   = prevGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject      = prevGdi32.NewProc("SelectObject")
	procDeleteObject      = prevGdi32.NewProc("DeleteObject")
	procSetStretchBltMode = prevGdi32.NewProc("SetStretchBltMode")
	procStretchBlt        = prevGdi32.NewProc("StretchBlt")
	procGetDIBits         = prevGdi32.NewProc("GetDIBits")
)

const (
	smCXScreen = 0
	smCYScreen = 1
	srcCopy    = 0x00CC0020
	halftone   = 4
	dibRGBCols = 0
)

// PrimaryGPUAndMode returns a human-friendly GPU label and current resolution/refresh rate
// from the primary Windows display adapter (e.g. "RTX 4070", "1440p 120Hz").
func PrimaryGPUAndMode() (string, string) {
	displays := ListDisplays()
	if len(displays) == 0 {
		return "", ""
	}
	chosen := displays[0]
	for _, d := range displays {
		if d.Primary {
			chosen = d
			break
		}
	}
	gpu := chosen.GPU
	if gpu == "" {
		gpu = shortenGPUName(chosen.Name)
	}
	res := strings.ReplaceAll(chosen.Resolution, " @ ", " ")
	return gpu, res
}

func shortenGPUName(raw string) string {
	s := strings.TrimSpace(raw)
	for _, pref := range []string{
		"NVIDIA GeForce ",
		"AMD Radeon ",
		"Intel(R) ",
		"Intel ",
	} {
		if strings.HasPrefix(s, pref) {
			s = strings.TrimSpace(strings.TrimPrefix(s, pref))
			break
		}
	}
	return s
}

// CaptureScreenPreviewJPEG captures the primary monitor via Win32 GDI StretchBlt
// downsampled to maxW x maxH (typically 480x270) and encodes it as a compact JPEG.
func CaptureScreenPreviewJPEG(maxW, maxH int) ([]byte, error) {
	sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
	return CaptureDisplayPreviewJPEG(DisplayInfo{
		PosX:   0,
		PosY:   0,
		Width:  int(sw),
		Height: int(sh),
	}, maxW, maxH)
}

// CaptureDisplayPreviewJPEG captures a specific monitor rectangle via Win32 GDI StretchBlt
// downsampled to targetW x targetH and encodes it as a compact JPEG.
func CaptureDisplayPreviewJPEG(d DisplayInfo, targetW, targetH int) ([]byte, error) {
	if targetW <= 0 {
		targetW = 480
	}
	if targetH <= 0 {
		targetH = 270
	}
	srcW, srcH := d.Width, d.Height
	srcX, srcY := d.PosX, d.PosY
	if srcW <= 0 || srcH <= 0 {
		sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
		sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
		srcX, srcY, srcW, srcH = 0, 0, int(sw), int(sh)
	}
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("screen metrics unavailable")
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC(0) failed")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hBmp, _, _ := procCreateCompatBmp.Call(hdcScreen, uintptr(targetW), uintptr(targetH))
	if hBmp == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBmp)
	defer procSelectObject.Call(hdcMem, oldObj)

	procSetStretchBltMode.Call(hdcMem, halftone)
	ok, _, _ := procStretchBlt.Call(
		hdcMem, 0, 0, uintptr(targetW), uintptr(targetH),
		hdcScreen, uintptr(int32(srcX)), uintptr(int32(srcY)), uintptr(srcW), uintptr(srcH),
		srcCopy,
	)
	if ok == 0 {
		return nil, fmt.Errorf("StretchBlt failed")
	}

	// BITMAPINFOHEADER (40 bytes) — negative height for top-down 32bpp BGRA.
	var bih [40]byte
	binary.LittleEndian.PutUint32(bih[0:4], 40)
	binary.LittleEndian.PutUint32(bih[4:8], uint32(targetW))
	binary.LittleEndian.PutUint32(bih[8:12], uint32(-targetH))
	binary.LittleEndian.PutUint16(bih[12:14], 1)
	binary.LittleEndian.PutUint16(bih[14:16], 32)

	bgra := make([]byte, targetW*targetH*4)
	lines, _, _ := procGetDIBits.Call(
		hdcMem,
		hBmp,
		0,
		uintptr(targetH),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bih[0])),
		dibRGBCols,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits failed")
	}

	img := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	for i := 0; i < len(bgra); i += 4 {
		img.Pix[i] = bgra[i+2]   // R
		img.Pix[i+1] = bgra[i+1] // G
		img.Pix[i+2] = bgra[i]   // B
		img.Pix[i+3] = 255       // A
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 68}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
