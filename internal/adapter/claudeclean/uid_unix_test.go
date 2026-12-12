//go:build darwin || linux

package claudeclean

import (
	"os"
	"syscall"
	"testing"
)

func ensureScratchFixtureOwner(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !scratchOwnedByCurrentUser(path, info) {
		t.Fatal("temporary scratch fixture does not have the current UID")
	}
}

type scratchStatFixture struct {
	os.FileInfo
	stat any
}

func (f scratchStatFixture) Sys() any { return f.stat }

func TestScratchRejectsForeignOrUnknownUID(t *testing.T) {
	for _, stat := range []any{&syscall.Stat_t{Uid: uint32(os.Getuid()) + 1}, nil, (*syscall.Stat_t)(nil)} {
		if scratchOwnedByCurrentUser("", scratchStatFixture{stat: stat}) {
			t.Errorf("accepted foreign or unknown ownership: %+v", stat)
		}
	}
}
