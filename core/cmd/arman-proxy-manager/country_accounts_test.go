package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	coreproxy "github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/serverlist"
)

func TestExclusiveCountryLifecycle(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string) string {
		acc, _, err := store.Add(name+"@example.invalid", &fxa.SavedTokens{AccessToken: "fixture", RefreshToken: "refresh"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return acc.ID
	}
	a, b, c := add("a"), add("b"), add("c")
	cfg := config.Default()
	cfg.Accounts.Order = []config.AccountRef{{ID: c, Enabled: false}}
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	run := func(action, code, ids string, ok bool) string {
		t.Helper()
		var out bytes.Buffer
		err := runCountryAccounts(dir, "", action, code, ids, &out)
		if (err == nil) != ok {
			t.Fatalf("%s %s %q: %v, want success %v", action, code, ids, err, ok)
		}
		return out.String()
	}
	run("enable", "US", "", false)
	run("enable", "US", c, false)
	run("enable", "de", a, true)
	run("enable", "DE", a, true)
	run("assign", "US", b+","+a, false)
	run("enable", "US", a, false)
	run("assign", "DE", b+","+b, false)
	if got := run("free", "", "", true); !strings.HasPrefix(got, b+"\t") || strings.Count(got, "\n") != 1 {
		t.Fatalf("free = %q", got)
	}
	run("assign", "DE", b, true)
	run("unassign", "DE", a+","+b, false)
	run("unassign", "DE", a, true)
	run("unassign", "DE", b, false)
	run("enable", "US", a, true)
	if got, err := loadEnabledCountries(filepath.Join(dir, "enabled-countries")); err != nil || !slices.Equal(got, []string{"DE", "US"}) {
		t.Fatalf("countries %v: %v", got, err)
	}
	run("disable", "DE", "", true)
	if err := store.Remove(b); err == nil {
		t.Fatal("reserved account could be removed")
	}
	run("assign", "US", b, false)
	run("enable", "DE", "", true)
	run("disable", "ALL", "", true)
	run("unassign", "DE", b, true)
	if err := accounts.CheckUnassigned(dir, b); err != nil {
		t.Fatal(err)
	}
	run("assign", "US", b, true)
	if got := run("assigned", "US", "", true); !strings.HasPrefix(got, a+"\t") || strings.Count(got, "\n") != 2 {
		t.Fatalf("assigned = %q", got)
	}
}

func TestCountrySelectionCannotBypassOwnership(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runManagerSelection(ctx, dir, "", "", []string{"DE"}, false, false); err == nil || !strings.Contains(err.Error(), "dedicated") {
		t.Fatalf("unowned selection: %v", err)
	}
	path := filepath.Join(dir, "enabled-countries")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unowned country was persisted")
	}
	if err := os.WriteFile(path, []byte("DE,US\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runManagerSelection(ctx, dir, "", "", nil, true, false); err != nil {
		t.Fatal(err)
	}
	if got, err := loadEnabledCountries(path); err != nil || len(got) != 0 {
		t.Fatalf("restored unowned countries: %v %v", got, err)
	}
	bad := []byte(`{"version":1,"countries":{"DE":["a"],"US":["a"]}}`)
	if err := os.WriteFile(filepath.Join(dir, accounts.CountryFile), bad, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runCountryAccounts(dir, "", "enable", "FR", "a", os.Stdout); err == nil {
		t.Fatal("duplicate ownership accepted")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, accounts.CountryFile)); !bytes.Equal(got, bad) {
		t.Fatal("damaged assignments were reset")
	}
}

func TestLegacyCountryAccountMigrationNeverSharesAnAccount(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(email string) accounts.Account {
		t.Helper()
		acc, _, err := store.Add(email, &fxa.SavedTokens{
			AccessToken: "access", RefreshToken: "refresh", ObtainedAt: time.Now(), ExpiresIn: 3600,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return acc
	}
	a, b, c := add("a@example.invalid"), add("b@example.invalid"), add("c@example.invalid")
	assignments, err := ensureCountryAssignments(dir, []string{a.ID, b.ID, c.ID}, []string{"DE", "US"})
	if err != nil {
		t.Fatal(err)
	}
	if got := assignments.Countries["DE"]; !slices.Equal(got, []string{a.ID, c.ID}) {
		t.Fatalf("DE assignment = %v, want %v", got, []string{a.ID, c.ID})
	}
	if got := assignments.Countries["US"]; !slices.Equal(got, []string{b.ID}) {
		t.Fatalf("US assignment = %v, want %v", got, []string{b.ID})
	}
	if owner := assignments.owner(a.ID); owner != "DE" {
		t.Fatalf("account %s owner = %q, want DE", a.ID, owner)
	}
	if owner := assignments.owner(b.ID); owner != "US" {
		t.Fatalf("account %s owner = %q, want US", b.ID, owner)
	}
	if err := assignments.change(store, "assign", "US", []string{a.ID}); err == nil {
		t.Fatal("an account assigned to DE was accepted for US")
	}
}

func TestCountryPoolsContainOnlyTheirDedicatedAccounts(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(email string) accounts.Account {
		t.Helper()
		acc, _, err := store.Add(email, &fxa.SavedTokens{
			AccessToken: "access", RefreshToken: "refresh", ObtainedAt: time.Now(), ExpiresIn: 3600,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return acc
	}
	de, us := add("de@example.invalid"), add("us@example.invalid")
	m := &manager{
		store: store,
		assignments: &countryAssignments{Version: 1, Countries: map[string][]string{
			"DE": {de.ID},
			"US": {us.ID},
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	seen := make(map[string][]string)
	m.startFn = func(_ context.Context, _ string, _ config.Config, pool *coreproxy.AccountPool, _ []serverlist.Country, code string, _ int) (*countryRuntime, error) {
		mu.Lock()
		for _, acc := range pool.Accounts() {
			seen[code] = append(seen[code], acc.ID)
		}
		mu.Unlock()
		return nil, errors.New("stop fixture")
	}
	if err := m.start(ctx, dir, config.Default(), []string{de.ID, us.ID}, nil, []string{"DE", "US"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ready := len(seen["DE"]) > 0 && len(seen["US"]) > 0
		mu.Unlock()
		if ready {
			break
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	deSeen, usSeen := append([]string(nil), seen["DE"]...), append([]string(nil), seen["US"]...)
	mu.Unlock()
	if !slices.Equal(deSeen, []string{de.ID}) || !slices.Equal(usSeen, []string{us.ID}) {
		t.Fatalf("country pools leaked accounts: DE=%v US=%v", deSeen, usSeen)
	}
}

func TestCountryAccountCommandPersistsExclusiveAssignment(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := store.Add("de@example.invalid", &fxa.SavedTokens{
		AccessToken: "access", RefreshToken: "refresh", ObtainedAt: time.Now(), ExpiresIn: 3600,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "enabled-countries"), []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCountryAccounts(dir, "", "assign", "DE", acc.ID, os.Stdout); err != nil {
		t.Fatal(err)
	}
	assignments, err := readCountryAssignments(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(assignments.Countries["DE"], []string{acc.ID}) {
		t.Fatalf("saved assignment = %v", assignments.Countries["DE"])
	}
}
