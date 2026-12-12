//go:build windows

package claudeclean

import (
	"os"
	"syscall"
	"unsafe"
)

const (
	seFileObject             = 1
	ownerSecurityInformation = 1
)

var getFileSecurityInfo = syscall.NewLazyDLL("advapi32.dll").NewProc("GetSecurityInfo")

func currentUID() int {
	return 0
}

func scratchOwnedByCurrentUser(path string, info os.FileInfo) bool {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := syscall.CreateFile(name, syscall.STANDARD_RIGHTS_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return false
	}
	dir := os.NewFile(uintptr(h), path)
	defer func() { _ = dir.Close() }()
	opened, err := dir.Stat()
	if err != nil || opened.Mode().Type() != os.ModeDir || !os.SameFile(info, opened) {
		return false
	}
	attrs, ok := opened.Sys().(*syscall.Win32FileAttributeData)
	if !ok || attrs == nil || attrs.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 || getFileSecurityInfo.Find() != nil {
		return false
	}
	var owner *syscall.SID
	var descriptor syscall.Handle
	code, _, _ := getFileSecurityInfo.Call(uintptr(h), seFileObject, ownerSecurityInformation,
		uintptr(unsafe.Pointer(&owner)), 0, 0, 0, uintptr(unsafe.Pointer(&descriptor)))
	if descriptor != 0 {
		defer func() { _, _ = syscall.LocalFree(descriptor) }()
	}
	if code != 0 || owner == nil {
		return false
	}
	user, err := currentUserSID()
	return err == nil && sameWindowsSID(owner, user)
}

func currentUserSID() (*syscall.SID, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return nil, err
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return user.User.Sid, nil
}

func sameWindowsSID(owner, user *syscall.SID) bool {
	if owner == nil || user == nil {
		return false
	}
	ownerText, err := owner.String()
	if err != nil {
		return false
	}
	userText, err := user.String()
	return err == nil && ownerText == userText
}
