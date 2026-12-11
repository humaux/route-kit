//go:build linux

package system

import (
	"github.com/humaux/route-kit/internal/adapter/system/linux"
	"github.com/humaux/route-kit/internal/port"
)

func New() port.SystemAdapter {
	return linux.New()
}

func NewLocationReader() port.LocationReader {
	return linux.New()
}
func NewClaudeProcessChecker() port.ProcessChecker {
	return linux.New()
}

func NewClaudeCredentialStore() port.CredentialStore {
	return nil
}
