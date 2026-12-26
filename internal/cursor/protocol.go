package cursor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/local/warplink/internal/engine"
)

const (
	CursorUDPPort = 8082
	PacketSizeV1  = 24
	PacketSizeV2  = 32
	PacketSize    = PacketSizeV2
	ProtoVersion1 = 1
	ProtoVersion  = 2

	FlagVisible     uint8 = 1 << 0
	FlagClickPulse  uint8 = 1 << 1
	FlagDrawing     uint8 = 1 << 2
	FlagHide        uint8 = 1 << 3
	FlagInteractive uint8 = 1 << 4

	EventMove       uint8 = 0
	EventButtonDown uint8 = 1
	EventButtonUp   uint8 = 2
	EventWheelV     uint8 = 3
	EventWheelH     uint8 = 4

	BtnNone   uint8 = 0
	BtnLeft   uint8 = 1
	BtnRight  uint8 = 2
	BtnMiddle uint8 = 3
	BtnX1     uint8 = 4
	BtnX2     uint8 = 5

	MaskLeft   uint8 = 1 << 0
	MaskRight  uint8 = 1 << 1
	MaskMiddle uint8 = 1 << 2
	MaskX1     uint8 = 1 << 3
	MaskX2     uint8 = 1 << 4
)

func ButtonMaskBit(btn uint8) uint8 {
	switch btn {
	case BtnLeft:
		return MaskLeft
	case BtnRight:
		return MaskRight
	case BtnMiddle:
		return MaskMiddle
	case BtnX1:
		return MaskX1
	case BtnX2:
		return MaskX2
	default:
		return 0
	}
}

var packetMagic = [4]byte{'W', 'L', 'C', 'R'}

// GuestPalette provides calm, high-contrast colors matching the v0.9.0 UI.
var GuestPalette = []string{
	"#4C82FB",
	"#3BA55D",
	"#E5A93B",
	"#C06EFF",
}

func GuestColorForIndex(idx int) string {
	if idx < 0 {
		idx = 0
	}
	return GuestPalette[idx%len(GuestPalette)]
}

func ParseHexColor(hex string) (r, g, b uint8) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 0x4C, 0x82, 0xFB
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0x4C, 0x82, 0xFB
	}
	return uint8((v >> 16) & 0xFF), uint8((v >> 8) & 0xFF), uint8(v & 0xFF)
}

// Packet is the UDP payload sent from guest cursor tracker to host overlay/injector.
// V2 packets are 32 bytes; DecodePacket remains backwards-compatible with 24-byte V1 packets.
type Packet struct {
	Version     uint8
	DisplayIdx  uint8
	Flags       uint8
	EventType   uint8
	Seq         uint32
	NX          float32
	NY          float32
	TimestampMs uint32
	Button      uint8
	ButtonsMask uint8
	WheelDelta  int16
	EventID     uint32
}

func EncodePacket(p Packet) [PacketSizeV2]byte {
	var b [PacketSizeV2]byte
	copy(b[0:4], packetMagic[:])
	ver := p.Version
	if ver == 0 {
		ver = ProtoVersion
	}
	b[4] = ver
	b[5] = p.DisplayIdx
	b[6] = p.Flags
	b[7] = p.EventType
	binary.LittleEndian.PutUint32(b[8:12], p.Seq)
	binary.LittleEndian.PutUint32(b[12:16], math.Float32bits(p.NX))
	binary.LittleEndian.PutUint32(b[16:20], math.Float32bits(p.NY))
	binary.LittleEndian.PutUint32(b[20:24], p.TimestampMs)
	b[24] = p.Button
	b[25] = p.ButtonsMask
	binary.LittleEndian.PutUint16(b[26:28], uint16(p.WheelDelta))
	binary.LittleEndian.PutUint32(b[28:32], p.EventID)
	return b
}

func DecodePacket(raw []byte) (Packet, error) {
	if len(raw) != PacketSizeV1 && len(raw) != PacketSizeV2 {
		return Packet{}, fmt.Errorf("invalid cursor packet size %d", len(raw))
	}
	if raw[0] != packetMagic[0] || raw[1] != packetMagic[1] || raw[2] != packetMagic[2] || raw[3] != packetMagic[3] {
		return Packet{}, errors.New("invalid cursor packet magic")
	}
	ver := raw[4]
	if ver != ProtoVersion1 && ver != ProtoVersion {
		return Packet{}, fmt.Errorf("unsupported cursor packet version %d", ver)
	}
	nx := math.Float32frombits(binary.LittleEndian.Uint32(raw[12:16]))
	ny := math.Float32frombits(binary.LittleEndian.Uint32(raw[16:20]))
	if math.IsNaN(float64(nx)) || math.IsNaN(float64(ny)) || math.IsInf(float64(nx), 0) || math.IsInf(float64(ny), 0) {
		return Packet{}, errors.New("invalid cursor coordinates")
	}
	p := Packet{
		Version:     ver,
		DisplayIdx:  raw[5],
		Flags:       raw[6],
		Seq:         binary.LittleEndian.Uint32(raw[8:12]),
		NX:          nx,
		NY:          ny,
		TimestampMs: binary.LittleEndian.Uint32(raw[20:24]),
	}
	if ver == ProtoVersion {
		if len(raw) < PacketSizeV2 {
			return Packet{}, fmt.Errorf("truncated v2 cursor packet size %d", len(raw))
		}
		p.EventType = raw[7]
		p.Button = raw[24]
		p.ButtonsMask = raw[25]
		p.WheelDelta = int16(binary.LittleEndian.Uint16(raw[26:28]))
		p.EventID = binary.LittleEndian.Uint32(raw[28:32])
	}
	return p, nil
}

// SeqTracker filters stale/out-of-order UDP packets per guest stream.
type SeqTracker struct {
	init bool
	last uint32
}

func (s *SeqTracker) Accept(seq uint32) bool {
	if !s.init {
		s.init = true
		s.last = seq
		return true
	}
	diff := int32(seq - s.last)
	if diff <= 0 {
		// Allow wrap-around / sender restart if way behind.
		if diff < -1000 {
			s.last = seq
			return true
		}
		return false
	}
	s.last = seq
	return true
}

// MapClientPointToNormalized maps a point inside the Moonlight window client area
// into normalized [0,1] video coordinates, accounting for letterbox/pillarbox black bars
// identically to Moonlight-Qt's StreamUtils::scaleSourceToDestinationSurface.
func MapClientPointToNormalized(ptX, ptY, clientW, clientH, streamW, streamH int) (nx, ny float32, inside bool) {
	if clientW <= 0 || clientH <= 0 {
		return 0, 0, false
	}
	if streamW <= 0 || streamH <= 0 {
		if ptX < 0 || ptY < 0 || ptX >= clientW || ptY >= clientH {
			return 0, 0, false
		}
		return float32(ptX) / float32(clientW), float32(ptY) / float32(clientH), true
	}

	clientAspect := float64(clientW) / float64(clientH)
	streamAspect := float64(streamW) / float64(streamH)

	var drawX, drawY, drawW, drawH float64
	if clientAspect > streamAspect {
		// Pillarbox (black bars left & right).
		drawH = float64(clientH)
		drawW = drawH * streamAspect
		drawX = (float64(clientW) - drawW) / 2.0
		drawY = 0
	} else {
		// Letterbox (black bars top & bottom).
		drawW = float64(clientW)
		drawH = drawW / streamAspect
		drawX = 0
		drawY = (float64(clientH) - drawH) / 2.0
	}

	if drawW <= 0 || drawH <= 0 {
		return 0, 0, false
	}
	rx := (float64(ptX) - drawX) / drawW
	ry := (float64(ptY) - drawY) / drawH
	if rx < 0 || rx > 1 || ry < 0 || ry > 1 {
		return 0, 0, false
	}
	return float32(rx), float32(ry), true
}

// ProjectToDesktop maps normalized [0,1] video coordinates onto the target host monitor,
// supporting arbitrary negative PosX/PosY multi-monitor layouts.
func ProjectToDesktop(nx, ny float32, d engine.DisplayInfo) (absX, absY int) {
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}
	w, h := d.Width, d.Height
	if w <= 0 {
		w = 1920
	}
	if h <= 0 {
		h = 1080
	}
	absX = d.PosX + int(math.Round(float64(nx)*float64(w)))
	absY = d.PosY + int(math.Round(float64(ny)*float64(h)))
	return absX, absY
}

// ToSendInputAbsolute maps virtual-desktop pixel coordinates (supporting negative vLeft/vTop)
// into SendInput's [0, 65535] coordinate space using center-pixel bias over 65536 buckets
// to avoid off-by-one drift across multi-monitor virtual desktops.
func ToSendInputAbsolute(absX, absY, vLeft, vTop, vWidth, vHeight int) (int32, int32) {
	if vWidth <= 0 {
		vWidth = 1920
	}
	if vHeight <= 0 {
		vHeight = 1080
	}
	dx := int32(((float64(absX-vLeft) + 0.5) * 65536.0) / float64(vWidth))
	dy := int32(((float64(absY-vTop) + 0.5) * 65536.0) / float64(vHeight))
	if dx < 0 {
		dx = 0
	} else if dx > 65535 {
		dx = 65535
	}
	if dy < 0 {
		dy = 0
	} else if dy > 65535 {
		dy = 65535
	}
	return dx, dy
}
