package stun

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/humaux/route-kit/internal/adapter/geoip"
	"github.com/humaux/route-kit/internal/port"
)

const (
	magicCookie          uint32 = 0x2112A442
	bindingRequestType   uint16 = 0x0001
	bindingSuccessType   uint16 = 0x0101
	attrXORMappedAddress uint16 = 0x0020
	familyIPv4           byte   = 0x01
	familyIPv6           byte   = 0x02
	stunHeaderSize              = 20
)

var DefaultEndpoints = []string{
	"stun.l.google.com:19302",
	"stun.cloudflare.com:3478",
}

type Client struct {
	Timeout time.Duration
}

func New() *Client {
	return &Client{Timeout: 3 * time.Second}
}

func (c *Client) Probe(ctx context.Context, endpoints []string) []port.StunCandidate {
	if len(endpoints) == 0 {
		endpoints = DefaultEndpoints
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	out := make([]port.StunCandidate, 0, len(endpoints))
	for _, ep := range endpoints {
		ip, err := queryEndpoint(ctx, ep, timeout)
		if err != nil {
			out = append(out, port.StunCandidate{Endpoint: ep, Error: err.Error()})
			continue
		}
		out = append(out, port.StunCandidate{
			Endpoint: ep,
			IP:       ip.String(),
			Prefix:   geoip.RedactIP(ip.String()),
		})
	}
	return out
}

func BuildBindingRequest(txID [12]byte) []byte {
	buf := make([]byte, stunHeaderSize)
	binary.BigEndian.PutUint16(buf[0:2], bindingRequestType)
	binary.BigEndian.PutUint16(buf[2:4], 0)
	binary.BigEndian.PutUint32(buf[4:8], magicCookie)
	copy(buf[8:20], txID[:])
	return buf
}

func ParseXORMappedAddress(resp []byte, txID [12]byte) (netip.Addr, error) {
	if len(resp) < stunHeaderSize {
		return netip.Addr{}, errors.New("stun: response too short")
	}
	msgType := binary.BigEndian.Uint16(resp[0:2])
	if msgType != bindingSuccessType {
		return netip.Addr{}, fmt.Errorf("stun: unexpected message type 0x%04x", msgType)
	}
	msgLen := int(binary.BigEndian.Uint16(resp[2:4]))
	if stunHeaderSize+msgLen > len(resp) {
		return netip.Addr{}, errors.New("stun: truncated message")
	}
	if binary.BigEndian.Uint32(resp[4:8]) != magicCookie {
		return netip.Addr{}, errors.New("stun: invalid magic cookie")
	}
	for i := 0; i < 12; i++ {
		if resp[8+i] != txID[i] {
			return netip.Addr{}, errors.New("stun: transaction id mismatch")
		}
	}
	offset := stunHeaderSize
	end := stunHeaderSize + msgLen
	for offset+4 <= end {
		attrType := binary.BigEndian.Uint16(resp[offset : offset+2])
		attrLen := int(binary.BigEndian.Uint16(resp[offset+2 : offset+4]))
		valStart := offset + 4
		valEnd := valStart + attrLen
		if valEnd > end {
			return netip.Addr{}, errors.New("stun: truncated attribute")
		}
		if attrType == attrXORMappedAddress {
			return decodeXORAddr(resp[valStart:valEnd], txID)
		}
		padded := (attrLen + 3) &^ 3
		offset = valStart + padded
	}
	return netip.Addr{}, errors.New("stun: XOR-MAPPED-ADDRESS not found")
}

func decodeXORAddr(val []byte, txID [12]byte) (netip.Addr, error) {
	if len(val) < 4 {
		return netip.Addr{}, errors.New("stun: short XOR-MAPPED-ADDRESS")
	}
	family := val[1]
	switch family {
	case familyIPv4:
		if len(val) < 8 {
			return netip.Addr{}, errors.New("stun: short ipv4 XOR-MAPPED-ADDRESS")
		}
		var cookie [4]byte
		binary.BigEndian.PutUint32(cookie[:], magicCookie)
		var raw [4]byte
		for i := 0; i < 4; i++ {
			raw[i] = val[4+i] ^ cookie[i]
		}
		return netip.AddrFrom4(raw), nil
	case familyIPv6:
		if len(val) < 20 {
			return netip.Addr{}, errors.New("stun: short ipv6 XOR-MAPPED-ADDRESS")
		}
		var mask [16]byte
		binary.BigEndian.PutUint32(mask[0:4], magicCookie)
		copy(mask[4:16], txID[:])
		var raw [16]byte
		for i := 0; i < 16; i++ {
			raw[i] = val[4+i] ^ mask[i]
		}
		return netip.AddrFrom16(raw), nil
	default:
		return netip.Addr{}, fmt.Errorf("stun: unknown address family 0x%02x", family)
	}
}

func queryEndpoint(ctx context.Context, endpoint string, timeout time.Duration) (netip.Addr, error) {
	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return netip.Addr{}, err
	}
	req := BuildBindingRequest(txID)
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "udp", endpoint)
	if err != nil {
		return netip.Addr{}, err
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(req); err != nil {
		return netip.Addr{}, err
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		return netip.Addr{}, err
	}
	return ParseXORMappedAddress(buf[:n], txID)
}
