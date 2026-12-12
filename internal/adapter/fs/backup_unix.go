//go:build darwin || linux

package fs

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func syncBackupDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func checkBackupLinks(f *os.File, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return fmt.Errorf("backup: %s must have exactly one link", f.Name())
	}
	return nil
}
