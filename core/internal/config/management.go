package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
	"github.com/armanlife/arman-vpn-client/core/internal/securefile"
)

// ReadForManagement reads existing settings without migration, recovery, or
// rewriting unknown fields. An absent file supplies defaults only in memory.
func ReadForManagement(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	return parseManagementConfig(data)
}

func parseManagementConfig(data []byte) (Config, error) {
	cfg := Default()
	if strings.TrimSpace(string(data)) == "null" {
		return Config{}, errors.New("config must be a JSON object")
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("reading config: %w", err)
	}
	if cfg.Version > CurrentVersion {
		return Config{}, fmt.Errorf("config version %d is newer than supported version %d", cfg.Version, CurrentVersion)
	}
	return cfg, cfg.Validate()
}

// LockManagement serializes manager startup and one-shot configuration updates.
// Account maintenance must take the runtime lock first, then this lock.
func LockManagement(path string) (*os.File, error) {
	return runlock.Acquire(filepath.Join(filepath.Dir(path), ".tank-config.lock"))
}

// SetPublicIP changes only public_ip, preserving unknown fields and account
// order. A malformed existing config is an error, never replaced by defaults.
func SetPublicIP(path, value string) error {
	value = strings.TrimSpace(value)
	if err := ValidatePublicIP(value); err != nil {
		return err
	}
	if value != "" {
		addr, _ := netip.ParseAddr(value)
		value = addr.Unmap().String()
	}
	return updateManagementConfig(path, func(raw map[string]json.RawMessage) error {
		data, err := json.Marshal(value)
		raw["public_ip"] = data
		return err
	})
}

// SetAccountOrderLocked preserves every other field, including unknown account
// fields. The caller must hold both runtime and management locks for the entire
// account removal transaction, including reading and computing the order.
func SetAccountOrderLocked(path string, order []AccountRef) error {
	return updateManagementConfigLocked(path, func(raw map[string]json.RawMessage) error {
		section := map[string]json.RawMessage{}
		if data, ok := raw["accounts"]; ok {
			if err := json.Unmarshal(data, &section); err != nil {
				return err
			}
		}
		if section == nil {
			section = map[string]json.RawMessage{}
		}
		data, err := json.Marshal(order)
		if err != nil {
			return err
		}
		section["order"] = data
		raw["accounts"], err = json.Marshal(section)
		return err
	})
}

func updateManagementConfig(path string, update func(map[string]json.RawMessage) error) error {
	lock, err := LockManagement(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	return updateManagementConfigLocked(path, update)
}

func updateManagementConfigLocked(path string, update func(map[string]json.RawMessage) error) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = json.Marshal(Default())
	}
	if err != nil {
		return err
	}
	// Validate before and after changing a field. Do not silently repair data.
	if _, err := parseManagementConfig(data); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if err := update(raw); err != nil {
		return err
	}
	data, err = json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if _, err := parseManagementConfig(data); err != nil {
		return err
	}
	return securefile.WritePrivate(path, append(data, '\n'))
}
