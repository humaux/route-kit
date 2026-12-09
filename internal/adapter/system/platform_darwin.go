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
