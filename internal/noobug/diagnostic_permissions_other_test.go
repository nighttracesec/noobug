//go:build !linux && !windows

package noobug

import "os"

func makeUnreadableFixture(path string) error { return os.Chmod(path, 0000) }
