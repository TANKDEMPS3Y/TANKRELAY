package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const CountryFile = "country-accounts.json"

// CountryAssignments is shared by the relay and the offline account remover.
// Only the relay changes ownership, under the runtime and configuration locks.
type CountryAssignments struct {
	Version   int                 `json:"version"`
	Countries map[string][]string `json:"countries"`
}

func (a CountryAssignments) Validate() error {
	if a.Version != 1 || a.Countries == nil {
		return errors.New("invalid country account schema; refusing shared-account fallback")
	}
	owners := make(map[string]string)
	for code, ids := range a.Countries {
		if len(code) != 2 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return fmt.Errorf("invalid country code %q", code)
		}
		for _, id := range ids {
			if validID(id) != nil || strings.TrimSpace(id) != id || strings.ContainsAny(id, ",\t\r\n") {
				return fmt.Errorf("invalid account ID in country %s", code)
			}
			if previous, ok := owners[id]; ok {
				return fmt.Errorf("account %s is assigned more than once (%s, %s)", id, previous, code)
			}
			owners[id] = code
		}
	}
	return nil
}

func ReadCountryAssignments(dir string) (CountryAssignments, error) {
	var a CountryAssignments
	data, err := os.ReadFile(filepath.Join(dir, CountryFile))
	if err != nil {
		return a, err
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return a, fmt.Errorf("read country accounts: %w", err)
	}
	return a, a.Validate()
}

// CheckUnassigned runs before deleting a stored sign-in. A legacy relay with
// active countries needs to migrate before ownership can be determined.
func CheckUnassigned(dir, id string) error {
	a, err := ReadCountryAssignments(dir)
	if errors.Is(err, os.ErrNotExist) {
		state, err := os.ReadFile(filepath.Join(dir, "enabled-countries"))
		if errors.Is(err, os.ErrNotExist) || err == nil && strings.TrimSpace(string(state)) == "" {
			return nil
		}
		return errors.New("cannot determine legacy ownership; start TANK Relay to migrate accounts first")
	}
	if err != nil {
		return err
	}
	for code, ids := range a.Countries {
		if slices.Contains(ids, id) {
			return fmt.Errorf("account belongs to %s; release it in Country Manager before deleting it", code)
		}
	}
	return nil
}
