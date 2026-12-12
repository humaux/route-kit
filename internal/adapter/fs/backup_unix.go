//go:build darwin || linux

package fs

import (
	"fmt"
	"os"
	"syscall"
)

func checkBackupLinks(f *os.File, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return fmt.Errorf("backup: %s must have exactly one link", f.Name())
	}
	return nil
}
