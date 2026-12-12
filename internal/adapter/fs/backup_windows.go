package fs

import (
	"fmt"
	"os"
	"syscall"
)

func checkBackupLinks(f *os.File, _ os.FileInfo) error {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return fmt.Errorf("backup: inspect %s: %w", f.Name(), err)
	}
	if info.NumberOfLinks != 1 || info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("backup: %s must be a regular file with exactly one link", f.Name())
	}
	return nil
}
