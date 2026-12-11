//go:build darwin || linux

package claudeclean

import "os"

func currentUID() int {
	return os.Getuid()
}
