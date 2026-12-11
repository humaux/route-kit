//go:build darwin

package system

import (
	"github.com/humaux/route-kit/internal/adapter/system/darwin"
	"github.com/humaux/route-kit/internal/port"
)

func New() port.SystemAdapter {
	return darwin.New()
}

func NewLocationReader() port.LocationReader {
	return darwin.New()
}
func NewClaudeProcessChecker() port.ProcessChecker {
	return darwin.New()
}

func NewClaudeCredentialStore() port.CredentialStore {
	return darwin.New()
}
