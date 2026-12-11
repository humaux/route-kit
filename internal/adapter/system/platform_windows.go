//go:build windows

package system

import (
	"github.com/humaux/route-kit/internal/adapter/system/windows"
	"github.com/humaux/route-kit/internal/port"
)

func New() port.SystemAdapter {
	return windows.New()
}

func NewLocationReader() port.LocationReader {
	return windows.New()
}
func NewClaudeProcessChecker() port.ProcessChecker {
	return windows.New()
}

func NewClaudeCredentialStore() port.CredentialStore {
	return nil
}
