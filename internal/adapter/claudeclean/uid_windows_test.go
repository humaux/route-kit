//go:build windows

package claudeclean

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func ensureScratchFixtureOwner(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if scratchOwnedByCurrentUser(path, info) {
		return
	}
	// An elevated process can create files with a group as their default owner.
	// This fixture models a directory owned by the individual account.
	user, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	setOwner := syscall.NewLazyDLL("advapi32.dll").NewProc("SetNamedSecurityInfoW")
	code, _, _ := setOwner.Call(uintptr(unsafe.Pointer(name)), seFileObject, ownerSecurityInformation,
		uintptr(unsafe.Pointer(user)), 0, 0, 0)
	if code != 0 {
		t.Fatalf("setting owner of temporary scratch fixture: %v", syscall.Errno(code))
	}
}

func TestScratchRejectsForeignOrUnknownSID(t *testing.T) {
	user, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := syscall.StringToSid("S-1-0-0")
	if err != nil {
		t.Fatal(err)
	}
	if sameWindowsSID(foreign, user) || sameWindowsSID(nil, user) || sameWindowsSID(user, nil) {
		t.Fatal("accepted a foreign or unknown owner SID")
	}
}
