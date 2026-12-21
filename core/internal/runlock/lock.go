// Package runlock provides nonblocking, process-scoped advisory file locks.
package runlock

import (
	"errors"
	"fmt"
	"os"
)

var ErrBusy = errors.New("another process holds the lock")

// Acquire locks a persistent, private file without truncating it. Closing the
// returned file releases the lock; the kernel also releases it on process exit.
// Never unlink a lock file: another process may already have opened its inode.
func Acquire(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("lock path is not a regular file: %s", path)
	}
	if err == nil {
		err = lock(f)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
