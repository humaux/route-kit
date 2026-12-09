package stun

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestParseXORMappedAddressIPv4(t *testing.T) {
	txID := [12]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	ip := netip.MustParseAddr("198.51.100.42").As4()
	var cookie [4]byte
	binary.BigEndian.PutUint32(cookie[:], magicCookie)

	resp := make([]byte, 32)
	binary.BigEndian.PutUint16(resp[0:2], bindingSuccessType)
	binary.BigEndian.PutUint16(resp[2:4], 12)
	binary.BigEndian.PutUint32(resp[4:8], magicCookie)
	copy(resp[8:20], txID[:])
	binary.BigEndian.PutUint16(resp[20:22], attrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], 8)
	resp[25] = familyIPv4
	for i := 0; i < 4; i++ {
		resp[28+i] = ip[i] ^ cookie[i]
	}

	got, err := ParseXORMappedAddress(resp, txID)
	if err != nil {
		t.Fatalf("ParseXORMappedAddress: %v", err)
	}
	if got.String() != "198.51.100.42" {
		t.Fatalf("got %s, want 198.51.100.42", got)
	}
}

func TestParseXORMappedAddressIPv6(t *testing.T) {
	txID := [12]byte{0xaa, 0xbb, 0xcc, 0xdd, 1, 2, 3, 4, 5, 6, 7, 8}
	ip := netip.MustParseAddr("2001:db8:abcd::1").As16()
	var mask [16]byte
	binary.BigEndian.PutUint32(mask[0:4], magicCookie)
	copy(mask[4:16], txID[:])

	resp := make([]byte, 44)
	binary.BigEndian.PutUint16(resp[0:2], bindingSuccessType)
	binary.BigEndian.PutUint16(resp[2:4], 24)
	binary.BigEndian.PutUint32(resp[4:8], magicCookie)
	copy(resp[8:20], txID[:])
	binary.BigEndian.PutUint16(resp[20:22], attrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], 20)
	resp[25] = familyIPv6
	for i := 0; i < 16; i++ {
		resp[28+i] = ip[i] ^ mask[i]
	}

	got, err := ParseXORMappedAddress(resp, txID)
	if err != nil {
		t.Fatalf("ParseXORMappedAddress: %v", err)
	}
	if got.String() != "2001:db8:abcd::1" {
		t.Fatalf("got %s, want 2001:db8:abcd::1", got)
	}
}

func TestParseXORMappedAddressRejectsMismatch(t *testing.T) {
	txID := [12]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	bad := BuildBindingRequest([12]byte{9, 9, 9})
	if _, err := ParseXORMappedAddress(bad, txID); err == nil {
		t.Fatalf("expected error for non-success message")
	}
}
