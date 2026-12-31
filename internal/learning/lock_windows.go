package learning

import (
	"os"

	"golang.org/x/sys/windows"
)

// The lock is released by closing f, including on process exit.
func lockFile(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if err == windows.ERROR_LOCK_VIOLATION {
		return ErrStale
	}
	if err != nil {
		return ErrStore
	}
	return nil
}
