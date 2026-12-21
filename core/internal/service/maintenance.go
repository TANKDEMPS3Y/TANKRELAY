package service

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
)

// LockAccountRuntime excludes offline account maintenance from the TANK manager
// lifetime, including its zero-country mode. It never stops running proxies.
func LockAccountRuntime(paths DataPaths) (*os.File, error) {
	f, err := runlock.Acquire(filepath.Join(paths.Dir, ".tank-accounts.lock"))
	if err != nil {
		return nil, fmt.Errorf("account storage is unavailable for exclusive use (stop tank-relay-proxy.service before offline account maintenance): %w", err)
	}
	return f, nil
}
