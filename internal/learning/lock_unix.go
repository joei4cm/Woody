//go:build unix

package learning

import (
	"os"

	"golang.org/x/sys/unix"
)

// The lock is released by closing f, including on process exit.
func lockFile(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK {
		return ErrStale
	}
	if err != nil {
		return ErrStore
	}
	return nil
}
