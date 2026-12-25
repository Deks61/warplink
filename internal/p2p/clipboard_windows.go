//go:build windows

package p2p

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cbUser32              = windows.NewLazySystemDLL("user32.dll")
	cbKernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard     = cbUser32.NewProc("OpenClipboard")
	procCloseClipboard    = cbUser32.NewProc("CloseClipboard")
	procEmptyClipboard    = cbUser32.NewProc("EmptyClipboard")
	procGetClipboardData  = cbUser32.NewProc("GetClipboardData")
	procSetClipboardData  = cbUser32.NewProc("SetClipboardData")
	procIsClipboardFmt    = cbUser32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc       = cbKernel32.NewProc("GlobalAlloc")
	procGlobalLock        = cbKernel32.NewProc("GlobalLock")
	procGlobalUnlock      = cbKernel32.NewProc("GlobalUnlock")
	procGlobalSize        = cbKernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	cfDIB         = 8
	gmemMoveable  = 0x0002
)

func ReadClipboardText() (string, error) {
	if r, _, _ := procIsClipboardFmt.Call(cfUnicodeText); r == 0 {
		return "", nil
	}
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return "", fmt.Errorf("clipboard busy")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 {
		return "", nil
	}
	n := int(size / 2)
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), n)
	return syscall.UTF16ToString(u16), nil
}

func WriteClipboardText(text string) error {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return fmt.Errorf("clipboard busy")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	byteLen := uintptr(len(u16) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return fmt.Errorf("GlobalLock failed")
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	procGlobalUnlock.Call(hMem)
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		return fmt.Errorf("SetClipboardData failed")
	}
	return nil
}

// ReadClipboardPNG extracts a CF_DIB bitmap from the Windows clipboard and encodes it as PNG.
func ReadClipboardPNG() ([]byte, error) {
	if r, _, _ := procIsClipboardFmt.Call(cfDIB); r == 0 {
		return nil, nil
	}
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return nil, fmt.Errorf("clipboard busy")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfDIB)
	if h == 0 {
		return nil, nil
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return nil, nil
	}
	defer procGlobalUnlock.Call(h)
	sz, _, _ := procGlobalSize.Call(h)
	if sz < 40 {
		return nil, nil
	}
	dib := make([]byte, sz)
	copy(dib, unsafe.Slice((*byte)(unsafe.Pointer(ptr)), sz))
	return dibToPNG(dib)
}

func WriteClipboardPNG(pngData []byte) error {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return err
	}
	dib := pngImageToDIB(img)
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return fmt.Errorf("clipboard busy")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(dib)))
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return fmt.Errorf("GlobalLock failed")
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(ptr)), len(dib)), dib)
	procGlobalUnlock.Call(hMem)
	if r, _, _ := procSetClipboardData.Call(cfDIB, hMem); r == 0 {
		return fmt.Errorf("SetClipboardData(CF_DIB) failed")
	}
	return nil
}

func dibToPNG(dib []byte) ([]byte, error) {
	headerSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	w := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	hRaw := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bpp := int(binary.LittleEndian.Uint16(dib[14:16]))
	if w <= 0 || hRaw == 0 || (bpp != 24 && bpp != 32) {
		return nil, fmt.Errorf("unsupported DIB format: %dx%d %dbpp", w, hRaw, bpp)
	}
	topDown := hRaw < 0
	h := hRaw
	if topDown {
		h = -h
	}
	stride := ((w*bpp + 31) / 32) * 4
	pixOff := headerSize
	if pixOff+stride*h > len(dib) {
		return nil, fmt.Errorf("truncated DIB data")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcY := y
		if !topDown {
			srcY = h - 1 - y
		}
		row := dib[pixOff+srcY*stride:]
		for x := 0; x < w; x++ {
			off := x * (bpp / 8)
			b := row[off]
			g := row[off+1]
			r := row[off+2]
			a := byte(255)
			if bpp == 32 && row[off+3] != 0 {
				a = row[off+3]
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: a})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func pngImageToDIB(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	stride := w * 4
	dib := make([]byte, 40+stride*h)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(h))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	binary.LittleEndian.PutUint32(dib[20:24], uint32(stride*h))
	for y := 0; y < h; y++ {
		dstY := h - 1 - y
		rowOff := 40 + dstY*stride
		for x := 0; x < w; x++ {
			c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
			off := rowOff + x*4
			dib[off] = c.B
			dib[off+1] = c.G
			dib[off+2] = c.R
			dib[off+3] = c.A
		}
	}
	return dib
}
