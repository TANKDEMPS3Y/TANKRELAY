package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/logx"
	"github.com/armanlife/arman-vpn-client/core/internal/securefile"
	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

// Ownership survives disabling a country. Only an explicit unassign frees an
// account. Account priority and the active account are local to each country.
type countryAssignments accounts.CountryAssignments

func (a countryAssignments) validateCodes() error {
	for code := range a.Countries {
		if fixedPort(code) == 0 {
			return fmt.Errorf("unknown country %q in account assignments", code)
		}
	}
	return nil
}

func (a countryAssignments) owner(id string) string {
	for code, ids := range a.Countries {
		if slices.Contains(ids, id) {
			return code
		}
	}
	return ""
}

func readCountryAssignments(dir string) (countryAssignments, error) {
	data, err := accounts.ReadCountryAssignments(dir)
	if err != nil {
		return countryAssignments{}, err
	}
	a := countryAssignments(data)
	return a, a.validateCodes()
}

func (a countryAssignments) save(dir string) error {
	if err := accounts.CountryAssignments(a).Validate(); err != nil {
		return err
	}
	if err := a.validateCodes(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return securefile.WritePrivate(filepath.Join(dir, accounts.CountryFile), append(data, '\n'))
}

// Called with the runtime and management locks held. Legacy shared accounts
// are distributed once, in configured priority order, across the OLD enabled
// countries. A country left without an account stays closed. Later imports
// remain free until selected explicitly; an existing/broken file is never reset.
func ensureCountryAssignments(dir string, order, legacyCountries []string) (countryAssignments, error) {
	a, err := readCountryAssignments(dir)
	if !errors.Is(err, os.ErrNotExist) {
		return a, err
	}
	a = legacyAssignments(order, legacyCountries)
	if err := a.save(dir); err != nil {
		return a, err
	}
	if len(legacyCountries) > 0 {
		logx.Info("migrated legacy shared accounts to exclusive country ownership; review with tankrelay country-manager")
	}
	return a, nil
}

func legacyAssignments(order, codes []string) countryAssignments {
	a := countryAssignments{Version: 1, Countries: make(map[string][]string)}
	if len(codes) > 0 {
		for i, id := range order {
			code := codes[i%len(codes)]
			a.Countries[code] = append(a.Countries[code], id)
		}
	}
	return a
}

func (a countryAssignments) enabledOrder(code string, enabled []string) []string {
	var order []string
	for _, id := range a.Countries[code] {
		if slices.Contains(enabled, id) {
			order = append(order, id)
		}
	}
	return order
}

func parseAccountIDs(value string) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	var ids []string
	for _, raw := range strings.Split(value, ",") {
		id := strings.TrimSpace(raw)
		if id == "" || slices.Contains(ids, id) {
			return nil, errors.New("account IDs must be nonempty and unique")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// change validates the entire request before touching ownership in memory.
func (a countryAssignments) change(store *accounts.Store, action, code string, ids []string) error {
	if err := validateCountryCodes([]string{code}); err != nil {
		return err
	}
	if len(ids) == 0 {
		return errors.New("select at least one account ID")
	}
	for _, id := range ids {
		owner := a.owner(id)
		switch action {
		case "assign":
			if _, err := store.Get(id); err != nil {
				return fmt.Errorf("unknown account %s: %w", id, err)
			}
			if owner != "" && owner != code {
				return fmt.Errorf("account %s belongs to %s; unassign it there first", id, owner)
			}
		case "unassign":
			if owner != code {
				return fmt.Errorf("account %s does not belong to %s", id, code)
			}
		default:
			return fmt.Errorf("unknown ownership action %s", action)
		}
	}
	for _, id := range ids {
		if action == "assign" && !slices.Contains(a.Countries[code], id) {
			a.Countries[code] = append(a.Countries[code], id)
		} else if action == "unassign" {
			a.Countries[code] = slices.DeleteFunc(a.Countries[code], func(existing string) bool { return existing == id })
		}
	}
	return nil
}

// One-shot commands used by the server menu. Mutations require the manager to
// be stopped, so no old controller can keep spending a reassigned account's
// pass. Reads work while it runs; neither path fetches credentials or tokens.
func runCountryAccounts(dir, configDir, action, code, idValue string, out io.Writer) error {
	switch action {
	case "list", "free", "assigned", "assign", "unassign", "enable", "disable":
	default:
		return fmt.Errorf("unknown country-accounts command %q", action)
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if action != "list" && action != "free" && !(action == "disable" && code == "ALL") {
		if err := validateCountryCodes([]string{code}); err != nil {
			return err
		}
	}
	ids, err := parseAccountIDs(idValue)
	if err != nil {
		return err
	}
	if len(ids) > 0 && action != "assign" && action != "unassign" && action != "enable" {
		return errors.New("-account-ids is only valid with assign, unassign or enable")
	}
	if dir == "" {
		dir = filepath.Join(".", "user-data")
	}
	paths, err := service.ResolveDataPathsWithConfig(dir, configDir)
	if err != nil {
		return err
	}
	mutating := action == "assign" || action == "unassign" || action == "enable" || action == "disable"
	if mutating {
		// The manager holds this lock for its whole lifetime. Taking it here
		// makes direct invocations fail closed too; the shell menu stops the
		// service before invoking this command and starts it again afterwards.
		runtimeLock, err := service.LockAccountRuntime(paths)
		if err != nil {
			return err
		}
		defer runtimeLock.Close()
	}
	lock, err := config.LockManagement(paths.Config)
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg, err := config.ReadForManagement(paths.Config)
	if err != nil {
		return err
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		return err
	}
	list, err := store.List()
	if err != nil {
		return err
	}
	enabled, _ := service.ReconcileAccountOrder(&cfg, list)
	codes, err := loadEnabledCountries(filepath.Join(paths.Dir, "enabled-countries"))
	if err != nil {
		return err
	}
	var a countryAssignments
	if mutating {
		a, err = ensureCountryAssignments(paths.Dir, enabled, codes)
	} else {
		a, err = readCountryAssignments(paths.Dir)
		if errors.Is(err, os.ErrNotExist) {
			a, err = legacyAssignments(enabled, codes), nil
		}
	}
	if err != nil {
		return err
	}
	if action == "assign" || action == "enable" {
		for _, id := range ids {
			if !slices.Contains(enabled, id) {
				return fmt.Errorf("account %s is missing or disabled", id)
			}
		}
	}
	switch action {
	case "assign", "unassign":
		if err := a.change(store, action, code, ids); err != nil {
			return err
		}
		if slices.Contains(codes, code) && len(a.enabledOrder(code, enabled)) == 0 {
			return fmt.Errorf("%s needs at least one enabled dedicated account; assign a replacement or disable %s first", code, code)
		}
		return a.save(paths.Dir)
	case "enable":
		if len(ids) > 0 {
			if err := a.change(store, "assign", code, ids); err != nil {
				return err
			}
		}
		if len(a.enabledOrder(code, enabled)) == 0 {
			return fmt.Errorf("%s needs at least one enabled dedicated account", code)
		}
		// Ownership is committed first: a crash can reserve an account, never
		// enable an unowned/shared one.
		if err := a.save(paths.Dir); err != nil {
			return err
		}
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	case "disable":
		if code == "ALL" {
			codes = nil
		} else {
			codes = slices.DeleteFunc(codes, func(existing string) bool { return existing == code })
		}
	default:
		if action == "assigned" {
			// Preserve failover priority; allow stale IDs to be released too.
			byID := make(map[string]accounts.Account, len(list))
			for _, acc := range list {
				byID[acc.ID] = acc
			}
			list = nil
			for _, id := range a.Countries[code] {
				acc, ok := byID[id]
				if !ok {
					acc = accounts.Account{ID: id, Status: "missing"}
				}
				list = append(list, acc)
			}
		}
		for _, acc := range list {
			owner := a.owner(acc.ID)
			active := slices.Contains(enabled, acc.ID)
			if action == "free" && (owner != "" || !active) {
				continue
			}
			if owner == "" {
				owner = "free"
			}
			// Stable, headerless TSV for the shell's numbered selector.
			clean := func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}
			if strings.ContainsAny(acc.ID, ",\t\r\n") || strings.IndexFunc(acc.ID, unicode.IsControl) >= 0 {
				return errors.New("invalid account ID in store")
			}
			if _, err := fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%t\n", acc.ID, strings.Map(clean, acc.Name()), owner, strings.Map(clean, string(acc.Status)), active); err != nil {
				return err
			}
		}
		return nil
	}
	return securefile.WritePrivate(filepath.Join(paths.Dir, "enabled-countries"), []byte(strings.Join(codes, ",")+"\n"))
}
