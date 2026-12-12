//go:build darwin || linux

package claudeclean

import (
	"os"
	"syscall"
)

func currentUID() int {
	return os.Getuid()
}

func scratchOwnedByCurrentUser(_ string, info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st != nil && st.Uid == uint32(currentUID())
}
