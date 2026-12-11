//go:build windows

package claudeclean

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func sameVolume(a, b string) (bool, error) {
	va, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	vb, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(filepath.VolumeName(va), filepath.VolumeName(vb)), nil
}

func freeBytes(path string) (int64, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	root := filepath.VolumeName(abs) + `\`
	ptr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var free, total, avail uint64
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")
	ok, _, callErr := proc.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&free)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&avail)),
	)
	if ok == 0 {
		return 0, callErr
	}
	return int64(free), nil
}

func isCrossDevice(err error) bool {
	return err != nil
}
