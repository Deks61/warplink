package tunnel

import (
	"encoding/binary"
	"fmt"
	"net"
)

const (
	stunBindingRequest  uint16 = 0x0001
	stunBindingResponse uint16 = 0x0101
	stunMagicCookie     uint32 = 0x2112A442
	stunAttrMappedAddr  uint16 = 0x0001
	stunAttrXorMapped   uint16 = 0x0020
	stunHeaderSize             = 20
)

// DefaultPublicSTUNServers are fast, verified IPv4 STUN endpoints queried in parallel
// directly from MagicBind's UDP socket so the NAT preserves the exact WireGuard mapping.
// (stun.cloudflare.com & stun.sipgate.net bypass common Russian ISP blocks on Google STUN.)
var DefaultPublicSTUNServers = []string{
	"stun.cloudflare.com:3478",
	"stun.sipgate.net:3478",
	"stun.nextcloud.com:443",
	"stun.l.google.com:19302",
}

// BuildSTUNBindingRequest encodes a 20-byte RFC 5389 Binding Request.
func BuildSTUNBindingRequest(txID [12]byte) [stunHeaderSize]byte {
	var b [stunHeaderSize]byte
	binary.BigEndian.PutUint16(b[0:2], stunBindingRequest)
	binary.BigEndian.PutUint16(b[2:4], 0)
	binary.BigEndian.PutUint32(b[4:8], stunMagicCookie)
	copy(b[8:20], txID[:])
	return b
}

// IsSTUNBindingResponse returns true if raw begins with an RFC 5389 Binding Response header.
func IsSTUNBindingResponse(raw []byte) bool {
	if len(raw) < stunHeaderSize {
		return false
	}
	return binary.BigEndian.Uint16(raw[0:2]) == stunBindingResponse &&
		binary.BigEndian.Uint32(raw[4:8]) == stunMagicCookie
}

// ParseSTUNBindingResponse extracts the transaction ID and reflexive IPv4 "ip:port".
// Prefers XOR-MAPPED-ADDRESS (0x0020) and falls back to MAPPED-ADDRESS (0x0001).
func ParseSTUNBindingResponse(raw []byte) (txID [12]byte, addr string, ok bool) {
	if !IsSTUNBindingResponse(raw) {
		return txID, "", false
	}
	copy(txID[:], raw[8:20])
	msgLen := int(binary.BigEndian.Uint16(raw[2:4]))
	end := stunHeaderSize + msgLen
	if end > len(raw) {
		end = len(raw)
	}

	var fallback string
	for off := stunHeaderSize; off+4 <= end; {
		attrType := binary.BigEndian.Uint16(raw[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(raw[off+2 : off+4]))
		valStart := off + 4
		valEnd := valStart + attrLen
		if valEnd > end {
			break
		}
		val := raw[valStart:valEnd]
		switch attrType {
		case stunAttrXorMapped:
			if len(val) >= 8 && val[1] == 0x01 {
				port := binary.BigEndian.Uint16(val[2:4]) ^ uint16(stunMagicCookie>>16)
				ipInt := binary.BigEndian.Uint32(val[4:8]) ^ stunMagicCookie
				ip := net.IPv4(byte(ipInt>>24), byte(ipInt>>16), byte(ipInt>>8), byte(ipInt))
				return txID, fmt.Sprintf("%s:%d", ip.String(), port), true
			}
		case stunAttrMappedAddr:
			if fallback == "" && len(val) >= 8 && val[1] == 0x01 {
				port := binary.BigEndian.Uint16(val[2:4])
				ip := net.IPv4(val[4], val[5], val[6], val[7])
				fallback = fmt.Sprintf("%s:%d", ip.String(), port)
			}
		}
		padded := (attrLen + 3) &^ 3
		off = valStart + padded
	}
	if fallback != "" {
		return txID, fallback, true
	}
	return txID, "", false
}

// IsRadminAddr reports whether ua lies in Radmin VPN's 26.0.0.0/8 virtual range.
func IsRadminAddr(ua *net.UDPAddr) bool {
	if ua == nil || ua.IP == nil {
		return false
	}
	ip4 := ua.IP.To4()
	return ip4 != nil && ip4[0] == 26
}
